package decode

import (
	"encoding/binary"
	"io"
	"math/bits"
	"reflect"
	"slices"
	"sync"
	"unsafe"

	"github.com/sleepingeight/sj"
	"github.com/sleepingeight/sj/internal/scan"
)

const streamReadSize = 16 << 10

// Decoder reads JSON values from an io.Reader and decodes them into Go values
// with encoding/json-compatible semantics for untyped numbers and structs.
// It keeps a fixed-size read buffer and decodes top-level JSON arrays into
// slices as it reads. A very large array therefore needs no whole-document
// buffer and no element-sized scratch buffer in memory. A Decoder can be
// reused for consecutive values from the same reader. Each call to Decode
// reads the next JSON value.
type Decoder struct {
	r   io.Reader
	buf []byte
	pos int
	end int
	// rerr holds a read error, including io.EOF. The decoder reports it after
	// it consumes the buffered bytes.
	rerr    error
	stack   []byte
	scratch []byte
	plans   decodePlanStore
	parser  parser

	// Chunk stream state: one scan covers a window of elements. Each element
	// decodes from a zero-copy view of the paired structural indexes of the
	// chunk.
	bufGen     uint32
	scanIdx    []uint32
	padScratch [512]byte
	elemBuf    []byte

	// attempted records whether the last Decode put its whole value in scratch.
	// Callers can then classify the bytes of a failed value.
	attempted bool
}

// streamElemPad appends zero padding after a copied element. The parser and
// the value accessors can then read a word past the document end, as they can
// on a padded parser buffer.
var streamElemPad [sj.Padding]byte

// NewDecoder returns a Decoder that reads JSON values from r.
func NewDecoder(r io.Reader) *Decoder {
	// Keep spare bytes after the read window. The parser can then form a view
	// over an element and does not copy it into its own padded buffer.
	return &Decoder{r: r, buf: make([]byte, streamReadSize+sj.Padding)}
}

// Decode reads the next JSON value from the underlying reader and decodes it
// into v. v must be a non-nil pointer. Top-level arrays decoded into a slice
// are streamed element by element. Other values use the UnmarshalJSON
// semantics of the package. At a clean end of input, Decode returns io.EOF.
func (d *Decoder) Decode(v any) error {
	d.attempted = false
	if d.r == nil {
		return errIO
	}
	pv := reflect.ValueOf(v)
	if !pv.IsValid() || pv.Kind() != reflect.Pointer || pv.IsNil() {
		return sj.ErrorAt(sj.CodeIncorrectType, -1)
	}
	if err := d.skipSpace(); err != nil {
		return err
	}
	first, err := d.peekByte()
	if err != nil {
		return err
	}
	target := pv.Elem()
	if first == '[' && streamableSlice(target) {
		if elemType := target.Type().Elem(); elemType.Kind() == reflect.Struct {
			if sp := streamFastPlanFor(elemType); sp != nil {
				// Consume the opening '[' peeked by Decode.
				if _, err := d.nextByte(); err != nil {
					return streamIncomplete(err)
				}
				return d.decodeSliceStreamFast(target, sp)
			}
		}
		return d.decodeSliceStream(target)
	}
	d.pos++
	d.attempted = true
	d.scratch, err = d.readValue(d.scratch[:0], first)
	if err != nil {
		return err
	}
	return UnmarshalJSON(d.scratch, v)
}

// AttemptedValue returns the bytes that the most recent Decode call buffered
// for its value when it read that value as a whole. It also reports whether
// those bytes are available. The slice is valid until the next Decode call.
func (d *Decoder) AttemptedValue() ([]byte, bool) {
	if d == nil || !d.attempted {
		return nil, false
	}
	return d.scratch, true
}

// refill reads another chunk from the underlying reader. It reports a stored
// read error when the error occurs. It returns nil while a full or partial
// buffer is available.
func (d *Decoder) refill() error {
	if d.rerr != nil {
		return d.rerr
	}
	d.pos, d.end = 0, 0
	d.bufGen++
	for range 100 {
		n, err := d.r.Read(d.buf[:streamReadSize])
		if n > 0 {
			d.end = n
			clear(d.buf[n : n+sj.Padding])
			if err != nil {
				d.rerr = err
			}
			return nil
		}
		if err != nil {
			d.rerr = err
			return err
		}
	}
	d.rerr = io.ErrNoProgress
	return d.rerr
}

func (d *Decoder) nextByte() (byte, error) {
	if d.pos >= d.end {
		if err := d.refill(); err != nil {
			return 0, err
		}
	}
	c := d.buf[d.pos]
	d.pos++
	return c, nil
}

func (d *Decoder) peekByte() (byte, error) {
	if d.pos >= d.end {
		if err := d.refill(); err != nil {
			return 0, err
		}
	}
	return d.buf[d.pos], nil
}

// skipSpace advances past JSON whitespace. It returns io.EOF at a clean end
// of input.
func (d *Decoder) skipSpace() error {
	for {
		if d.pos < d.end {
			i := d.pos
			for i < d.end && isJSONSpace(d.buf[i]) {
				i++
			}
			d.pos = i
			if d.pos < d.end {
				return nil
			}
		}
		if err := d.refill(); err != nil {
			return err
		}
	}
}

// readValue reads one complete JSON value after the code consumed its first
// byte. It appends the raw bytes of the value to dst and leaves any delimiter
// after the value unread.
func (d *Decoder) readValue(dst []byte, first byte) ([]byte, error) {
	switch first {
	case '{', '[':
		return d.readContainer(dst, first)
	case '"':
		dst = append(dst, '"')
		return d.readStringBody(dst)
	default:
		return d.readAtom(dst, first)
	}
}

// readAtom copies a literal or number token up to the next delimiter.
func (d *Decoder) readAtom(dst []byte, first byte) ([]byte, error) {
	dst = append(dst, first)
	for {
		if d.pos < d.end {
			i := d.pos
			for i < d.end && !isAtomStop(d.buf[i]) {
				i++
			}
			dst = append(dst, d.buf[d.pos:i]...)
			d.pos = i
			if d.pos < d.end {
				return dst, nil
			}
		}
		if err := d.refill(); err != nil {
			if err == io.EOF {
				return dst, nil
			}
			return dst, err
		}
	}
}

// readStringBody copies the remainder of a string token up to and including
// its closing quote. The opening quote is already in dst.
func (d *Decoder) readStringBody(dst []byte) ([]byte, error) {
	for {
		if d.pos >= d.end {
			if err := d.refill(); err != nil {
				if err == io.EOF {
					return dst, sj.ErrorAt(sj.CodeUnclosedString, -1)
				}
				return dst, err
			}
		}
		i := d.pos
		for i < d.end {
			c := d.buf[i]
			if c == '"' || c == '\\' {
				break
			}
			i++
		}
		if i == d.end {
			dst = append(dst, d.buf[d.pos:i]...)
			d.pos = i
			continue
		}
		if d.buf[i] == '"' {
			dst = append(dst, d.buf[d.pos:i+1]...)
			d.pos = i + 1
			return dst, nil
		}
		dst = append(dst, d.buf[d.pos:i+1]...)
		d.pos = i + 1
		b, err := d.nextByte()
		if err != nil {
			if err == io.EOF {
				return dst, sj.ErrorAt(sj.CodeUnclosedString, -1)
			}
			return dst, err
		}
		dst = append(dst, b)
	}
}

// readContainer copies a complete object or array with nested values and
// strings. It stops after the matching closing bracket.
func (d *Decoder) readContainer(dst []byte, first byte) ([]byte, error) {
	dst = append(dst, first)
	d.stack = append(d.stack[:0], first)
	for len(d.stack) > 0 {
		if d.pos >= d.end {
			if err := d.refill(); err != nil {
				d.stack = d.stack[:0]
				if err == io.EOF {
					return dst, sj.ErrorAt(sj.CodeIncomplete, -1)
				}
				return dst, err
			}
		}
		i := d.pos
		for i < d.end {
			c := d.buf[i]
			if c == '"' || c == '{' || c == '[' || c == '}' || c == ']' {
				break
			}
			i++
		}
		if i > d.pos {
			dst = append(dst, d.buf[d.pos:i]...)
			d.pos = i
			continue
		}
		c := d.buf[d.pos]
		d.pos++
		dst = append(dst, c)
		switch c {
		case '"':
			var err error
			dst, err = d.readStringBody(dst)
			if err != nil {
				d.stack = d.stack[:0]
				return dst, err
			}
		case '{', '[':
			d.stack = append(d.stack, c)
		case '}', ']':
			open := d.stack[len(d.stack)-1]
			if (open == '{' && c != '}') || (open == '[' && c != ']') {
				d.stack = d.stack[:0]
				return dst, sj.ErrorAt(sj.CodeSyntax, -1)
			}
			d.stack = d.stack[:len(d.stack)-1]
		}
	}
	d.stack = d.stack[:0]
	return dst, nil
}

// streamableSlice reports whether the code can decode target as a JSON array
// element by element. Byte slices, types with custom unmarshal hooks, and
// non-slice targets use whole-value decoding.
func streamableSlice(target reflect.Value) bool {
	if target.Kind() != reflect.Slice {
		return false
	}
	t := target.Type()
	if t.Elem().Kind() == reflect.Uint8 {
		return false
	}
	pt := reflect.PointerTo(t)
	if pt.Implements(unmarshalJSONTy) {
		return false
	}
	return !t.Implements(unmarshalJSONTy)
}

// findContainerSpecial returns the offset of the first quote, brace, or
// bracket at or after i.
func findContainerSpecial(buf []byte, i int) int {
	n := len(buf)
	for i+8 <= n {
		v := binary.LittleEndian.Uint64(buf[i:])
		m := scan.EqMaskBytes(v, '"') |
			scan.EqMaskBytes(v, '{') |
			scan.EqMaskBytes(v, '[') |
			scan.EqMaskBytes(v, '}') |
			scan.EqMaskBytes(v, ']')
		if m != 0 {
			return i + (bits.TrailingZeros64(m) >> 3)
		}
		i += 8
	}
	for i < n {
		switch buf[i] {
		case '"', '{', '[', '}', ']':
			return i
		}
		i++
	}
	return n
}

// findStringSpecial returns the offset of the next quote or backslash at or
// after i.
func findStringSpecial(buf []byte, i int) int {
	n := len(buf)
	for i+8 <= n {
		v := binary.LittleEndian.Uint64(buf[i:])
		m := scan.EqMaskBytes(v, '"') | scan.EqMaskBytes(v, '\\')
		if m != 0 {
			return i + (bits.TrailingZeros64(m) >> 3)
		}
		i += 8
	}
	for i < n {
		if buf[i] == '"' || buf[i] == '\\' {
			return i
		}
		i++
	}
	return n
}

// scanStringInline returns the offset just past the closing quote of the
// string body that starts at i. It returns -1 when the closing quote is not
// buffered.
func scanStringInline(buf []byte, i int) int {
	n := len(buf)
	for {
		j := findStringSpecial(buf, i)
		if j >= n {
			return -1
		}
		if buf[j] == '"' {
			return j + 1
		}
		j++
		if j >= n {
			return -1
		}
		i = j + 1
	}
}

type inlineScan uint8

const (
	inlineMiss inlineScan = iota
	inlineOK
	inlineError
)

// scanInlineValue finds the end of the JSON value that starts at d.pos when
// the current read buffer holds the entire value. It does not change d.pos.
// inlineMiss reports that the value crosses the buffer window or the reader
// boundary and needs the incremental fallback.
func (d *Decoder) scanInlineValue() (int, inlineScan, error) {
	start := d.pos
	switch d.buf[start] {
	case '{', '[':
		end, err := d.scanContainerInline(start)
		if err != nil {
			return 0, inlineError, err
		}
		if end < 0 {
			return 0, inlineMiss, nil
		}
		return end, inlineOK, nil
	case '"':
		end := scanStringInline(d.buf[:d.end], start+1)
		if end < 0 {
			return 0, inlineMiss, nil
		}
		return end, inlineOK, nil
	default:
		i := start + 1
		for i < d.end && !isAtomStop(d.buf[i]) {
			i++
		}
		if i == d.end {
			return 0, inlineMiss, nil
		}
		return i, inlineOK, nil
	}
}

// scanContainerInline returns the offset just past the closing bracket of the
// container that starts at start. It returns -1 when the container is not
// fully buffered.
func (d *Decoder) scanContainerInline(start int) (int, error) {
	buf := d.buf[:d.end]
	n := len(buf)
	i := start + 1
	stack := d.stack[:0]
	stack = append(stack, buf[start])
	for len(stack) > 0 {
		i = findContainerSpecial(buf, i)
		if i >= n {
			d.stack = stack[:0]
			return -1, nil
		}
		c := buf[i]
		i++
		switch c {
		case '"':
			j := scanStringInline(buf, i)
			if j < 0 {
				d.stack = stack[:0]
				return -1, nil
			}
			i = j
		case '{', '[':
			stack = append(stack, c)
		case '}', ']':
			open := stack[len(stack)-1]
			if (open == '{' && c != '}') || (open == '[' && c != ']') {
				d.stack = stack[:0]
				return 0, sj.ErrorAt(sj.CodeSyntax, -1)
			}
			stack = stack[:len(stack)-1]
		}
	}
	d.stack = stack[:0]
	return i, nil
}

// iterateViewValue scans raw as one complete JSON value and does not copy it
// into the padded buffer of the parser. The caller must keep raw alive and
// stable until decode of the returned document finishes. raw must have at
// least sj.Padding accessible bytes after raw[n]. A padded slice with
// len(raw) == n+sj.Padding is therefore sufficient.
func (p *parser) iterateViewValue(raw []byte, n int) (jsonValue, error) {
	if n > p.capacity {
		if n > maxParserCapacity {
			return jsonValue{}, sj.ErrorAt(sj.CodeCapacity, -1)
		}
		p.capacity = n
	}
	idx, err := p.scanPaddedInto(raw, n, &p.it, p.indexes)
	storeIndexSlice(&p.indexes, idx)
	if err != nil {
		return jsonValue{}, err
	}
	return jsonValue{it: &p.it, start: 0, depth: 1}, nil
}

// streamChunkWindow bounds the scan window for streamed array elements. One
// scan covers many small elements. Per-element parsing then does not pay for
// its own scan call.
const streamChunkWindow = 16 << 10

// streamChunkCursor tracks progress through one scanned window.
type streamChunkCursor struct {
	gen         uint32
	scanStart   int
	scanLen     int
	realLen     int
	entry       int
	noBackslash bool
	utf8OK      bool
}

// streamChunkElement locates one complete container element within a scanned
// window.
type streamChunkElement struct {
	start      int
	end        int
	entryStart int
	entryEnd   int
	scanStart  int
}

// fillChunkWindow compacts unconsumed bytes to the front of the read buffer
// and reads until a full scan window or the reader error is available. The
// code calls it only when no chunk cursor is live, because a move of the
// bytes invalidates the offsets of the cursor.
func (d *Decoder) fillChunkWindow() {
	if d.rerr != nil || d.end-d.pos >= streamChunkWindow {
		return
	}
	n := d.end - d.pos
	if n > 0 && d.pos > 0 {
		copy(d.buf, d.buf[d.pos:d.end])
	}
	d.pos, d.end = 0, n
	noProgress := 0
	for d.end < streamReadSize && d.rerr == nil {
		rn, err := d.r.Read(d.buf[d.end:streamReadSize])
		if rn > 0 {
			noProgress = 0
			d.end += rn
			if err != nil {
				d.rerr = err
			}
			continue
		}
		if err != nil {
			d.rerr = err
			break
		}
		noProgress++
		if noProgress >= 100 {
			d.rerr = io.ErrNoProgress
			break
		}
	}
	// Views may read a word past the buffered bytes; keep that padding zero.
	clear(d.buf[d.end : d.end+sj.Padding])
	d.bufGen++
}

// scanChunkWindow scans a new window from d.pos into d.scanIdx and resets cs.
// It reports false when the chunk walker cannot use the window. The caller
// must then use per-element parsing.
func (d *Decoder) scanChunkWindow(cs *streamChunkCursor) bool {
	d.fillChunkWindow()
	pos := d.pos
	if pos >= d.end {
		cs.gen = 0
		return false
	}
	winLen := min(d.end-pos, streamChunkWindow)
	// Structure-dense JSON needs up to one index per input byte. Typical records
	// use less than half of that. Start from a typical size and let append grow
	// the scratch for pathological inputs. Do not keep a full worst-case index
	// slice sized to the window on each Decoder.
	need := winLen/2 + 64
	if cap(d.scanIdx) < need {
		d.scanIdx = make([]uint32, 0, need)
	}
	view := d.buf[pos : pos+winLen+sj.Padding]
	idx, res, err := scan.IndexesWithOptions(
		view,
		winLen,
		d.scanIdx[:0],
		scan.Options{
			ValidateUTF8:        true,
			PadScratch:          &d.padScratch,
			AllowUnclosedString: true,
		},
	)
	d.scanIdx = idx
	if err != nil {
		// The per-element path reports a syntax or UTF-8 error, including an
		// error that a window boundary causes when it splits a multi-byte
		// sequence. This path matches the error and offset of UnmarshalJSON.
		cs.gen = 0
		return false
	}
	realLen := len(idx)
	if !res.UnclosedString && realLen >= 2 {
		realLen -= 2
	}
	noBackslash := !res.SawBackslash
	*cs = streamChunkCursor{
		gen:         d.bufGen,
		scanStart:   pos,
		scanLen:     winLen,
		realLen:     realLen,
		entry:       0,
		noBackslash: noBackslash,
		utf8OK:      res.UTF8OK,
	}
	return true
}

// bindView points it at the whole scanned window. validateSyntaxWalk can then
// validate each element in place before decode.
func (d *Decoder) bindView(
	cs *streamChunkCursor,
	it *iterator,
	md uint32,
) {
	b := d.buf[cs.scanStart : cs.scanStart+cs.scanLen+sj.Padding]
	it.resetView(b, cs.scanLen, d.scanIdx[:cs.realLen], 0, md)
	it.noBackslash = cs.noBackslash
	it.fixUTF8 = !cs.utf8OK
}

// streamElementStatus reports how nextElement handled the next element.
type streamElementStatus uint8

const (
	// streamElemOK means the code located and validated the element.
	streamElemOK streamElementStatus = iota
	// streamElemRetry means the element runs past the scan window and may be
	// complete in a window that starts further along.
	streamElemRetry
	// streamElemFallback means the per-element path must decode or report it.
	streamElemFallback
)

// nextElement validates and locates the next complete top-level container
// element in the scanned window. validateSyntaxWalk returns the index just
// past the element, so location and validation share one traversal.
// Non-container elements and malformed elements report streamElemFallback.
// The caller then uses the per-element path, which reports the error. An
// element that the window end cuts off reports streamElemRetry.
func (cs *streamChunkCursor) nextElement(
	vit *iterator,
	idx []uint32,
	buf []byte,
	expect int,
) (streamChunkElement, streamElementStatus) {
	entry := cs.entry
	// Array separators sit between elements at depth zero; skip them.
	for entry < cs.realLen &&
		buf[cs.scanStart+int(idx[entry])] == ',' {
		entry++
	}
	if entry >= cs.realLen {
		return streamChunkElement{}, streamElemFallback
	}
	startPos := int(idx[entry])
	if cs.scanStart+startPos != expect {
		return streamChunkElement{}, streamElemFallback
	}
	if c := buf[expect]; c != '{' && c != '[' {
		return streamChunkElement{}, streamElemFallback
	}
	vit.quietErr = true
	endEntry, _, err := validateSyntaxWalk(vit, entry)
	vit.quietErr = false
	if err != nil || endEntry <= entry || endEntry > cs.realLen {
		return streamChunkElement{}, streamElemRetry
	}
	el := streamChunkElement{
		start:      expect,
		end:        cs.scanStart + int(idx[endEntry-1]) + 1,
		entryStart: entry,
		entryEnd:   endEntry,
		scanStart:  cs.scanStart,
	}
	cs.entry = endEntry
	return el, streamElemOK
}

// decodeChunkElement decodes one complete container element from the paired
// structural indexes of the chunk and does not copy or scan it again.
func (d *Decoder) decodeChunkElement(
	sv reflect.Value,
	cs *streamChunkCursor,
	el streamChunkElement,
	md uint32,
	structPlan *decodePlan,
) error {
	n := sv.Len()
	if n == sv.Cap() {
		sv.Grow(1)
	}
	sv.SetLen(n + 1)
	it := &d.parser.it
	b := d.buf[el.start : d.end+sj.Padding]
	paired := d.scanIdx[el.entryStart:el.entryEnd]
	it.resetView(b, el.end-el.start, paired, uint32(el.start-el.scanStart), md)
	it.noBackslash = cs.noBackslash
	it.fixUTF8 = !cs.utf8OK
	ctx := decodeContext{plans: &d.plans, jsonNumbers: true}
	if structPlan != nil && b[0] == '{' {
		// decodeStructAt would reach decodeStructPtrAt with the same plan. Skip
		// the reflect dispatch and the repeated plan lookup for object
		// elements. Pointer-free structs are cleared in place.
		base := unsafe.Add(sv.UnsafePointer(), uintptr(n)*structPlan.size)
		if structPlan.noPointers {
			if structPlan.size > 0 {
				clear(unsafe.Slice((*byte)(base), int(structPlan.size)))
			}
		} else {
			sv.Index(n).SetZero()
		}
		if _, err := decodeStructPtrAt(it, 0, base, structPlan, &ctx); err != nil {
			sv.SetLen(n)
			return err
		}
		return nil
	}
	elem := sv.Index(n)
	elem.SetZero()
	if _, err := decodeValueAt(it, 0, elem, &ctx); err != nil {
		sv.SetLen(n)
		return err
	}
	return nil
}

func streamIncomplete(err error) error {
	if err == io.EOF {
		return sj.ErrorAt(sj.CodeIncomplete, -1)
	}
	return err
}

// decodeSliceStream consumes a top-level JSON array from the reader into sv.
// It resets the destination length and decodes each element from its raw
// bytes, as encoding/json does.
func (d *Decoder) decodeSliceStream(sv reflect.Value) error {
	// Consume the opening '[' peeked by Decode.
	if _, err := d.nextByte(); err != nil {
		return streamIncomplete(err)
	}
	if sv.Len() > 0 {
		sv.SetLen(0)
	}
	elemType := sv.Type().Elem()
	info := streamTypeInfoFor(elemType)
	trivial, borrows := info.trivial, info.borrows
	var structPlan *decodePlan
	if !trivial && !borrows && elemType.Kind() == reflect.Struct {
		pc := decodeContext{plans: &d.plans}
		if p := pc.plan(elemType); p.kind == reflect.Struct && !p.custom {
			structPlan = p
		}
	}
	if err := d.skipSpace(); err != nil {
		return streamIncomplete(err)
	}
	c, err := d.peekByte()
	if err != nil {
		return streamIncomplete(err)
	}
	if c == ']' {
		d.pos++
		return finishStreamSlice(sv, 0)
	}
	useChunk := !trivial && !borrows
	md := uint32(min(defaultMaxDepth, int(depthMask)))
	var cs streamChunkCursor
	var vit iterator
	appended := 0
	stalledAt := -1
	for {
		decoded := false
		if useChunk {
			if cs.gen != d.bufGen || d.pos < cs.scanStart ||
				d.pos >= cs.scanStart+cs.scanLen {
				if d.scanChunkWindow(&cs) {
					d.bindView(&cs, &vit, md)
				}
			}
			if cs.gen == d.bufGen {
				el, st := cs.nextElement(&vit, d.scanIdx, d.buf, d.pos)
				switch st {
				case streamElemOK:
					if err := d.decodeChunkElement(sv, &cs, el, md, structPlan); err != nil {
						return err
					}
					d.pos = el.end
					decoded = true
					stalledAt = -1
				case streamElemRetry:
					cs.gen = 0
					// The element spans the end of the window. Compact the
					// buffered tail and scan again from its start, so the
					// element decodes on the chunk path. Use the fallback when a
					// retry at this position makes no progress.
					if d.pos > 0 && d.rerr == nil && stalledAt != d.pos {
						stalledAt = d.pos
						continue
					}
				default:
					cs.gen = 0
				}
			}
		}
		if !decoded {
			if err := d.decodeFallbackElement(sv, trivial, borrows, c); err != nil {
				return err
			}
			stalledAt = -1
		}
		appended++
		// Minified arrays put the comma directly after the element and the
		// next element directly after the comma. Skip the whitespace and
		// delimiter helpers on that common path.
		if d.pos+1 < d.end && d.buf[d.pos] == ',' &&
			!isJSONSpace(d.buf[d.pos+1]) && d.buf[d.pos+1] != ']' {
			d.pos++
			c = d.buf[d.pos]
			continue
		}
		if err := d.skipSpace(); err != nil {
			return streamIncomplete(err)
		}
		sep, err := d.peekByte()
		if err != nil {
			return streamIncomplete(err)
		}
		if sep == ']' {
			d.pos++
			return finishStreamSlice(sv, appended)
		}
		if sep != ',' {
			return sj.ErrorAt(sj.CodeSyntax, -1)
		}
		d.pos++
		if err := d.skipSpace(); err != nil {
			return streamIncomplete(err)
		}
		c, err = d.peekByte()
		if err != nil {
			return streamIncomplete(err)
		}
		if c == ']' {
			return sj.ErrorAt(sj.CodeSyntax, -1)
		}
	}
}

// decodeFallbackElement decodes the element that starts at d.pos when the
// chunk walker cannot serve it. Examples are tiny empty-struct targets,
// borrowed-raw targets, scalars, and elements that span the scan window or
// the buffer boundary.
func (d *Decoder) decodeFallbackElement(
	sv reflect.Value,
	trivial bool,
	borrows bool,
	first byte,
) error {
	end, scan, err := d.scanInlineValue()
	if err != nil {
		return err
	}
	var raw []byte
	if scan == inlineOK {
		raw = d.buf[d.pos:end]
		d.pos = end
	} else {
		d.pos++
		d.scratch = d.scratch[:0]
		raw, err = d.readValue(d.scratch, first)
		d.scratch = raw
		if err != nil {
			return err
		}
	}
	if borrows {
		padded := make([]byte, len(raw)+sj.Padding)
		copy(padded, raw)
		return d.appendParsedElement(sv, trivial, padded, len(raw))
	}
	d.elemBuf = append(d.elemBuf[:0], raw...)
	d.elemBuf = append(d.elemBuf, streamElemPad[:]...)
	return d.appendParsedElement(sv, trivial, d.elemBuf, len(raw))
}

// appendParsedElement parses one padded element with the parser and appends
// it to sv, preserving earlier elements if a later element fails.
func (d *Decoder) appendParsedElement(
	sv reflect.Value,
	trivial bool,
	padded []byte,
	n int,
) error {
	v, err := d.parser.iterateViewValue(padded, n)
	if err != nil {
		return err
	}
	if v.it == nil {
		return sj.ErrorAt(sj.CodeIncomplete, -1)
	}
	// Match the syntax validation of UnmarshalJSON for containers before
	// decode. Malformed elements, such as elements with a trailing comma, then
	// fail.
	if n > 0 && (padded[0] == '{' || padded[0] == '[') {
		if _, _, _, err := validateSyntaxRoot(v); err != nil {
			return err
		}
	}
	if trivial {
		t, err := v.it.valueTypeAt(v.start)
		if err != nil {
			return err
		}
		if t != jsonTypeNull && t != jsonTypeObject {
			return sj.ErrorAt(sj.CodeIncorrectType, -1)
		}
		nlen := sv.Len()
		if nlen == sv.Cap() {
			sv.Grow(1)
		}
		sv.SetLen(nlen + 1)
		return nil
	}
	nlen := sv.Len()
	if nlen == sv.Cap() {
		sv.Grow(1)
	}
	sv.SetLen(nlen + 1)
	elem := sv.Index(nlen)
	elem.SetZero()
	ctx := decodeContext{plans: &d.plans, jsonNumbers: true}
	if _, err := decodeValueAt(v.it, v.start, elem, &ctx); err != nil {
		sv.SetLen(nlen)
		return err
	}
	return nil
}

// finishStreamSlice matches UnmarshalJSON for an empty JSON array. A slice
// with no existing elements becomes a non-nil empty slice.
func finishStreamSlice(sv reflect.Value, appended int) error {
	if appended == 0 && sv.Len() == 0 {
		sv.Set(reflect.MakeSlice(sv.Type(), 0, 0))
	}
	return nil
}

// isTrivialEmptyStruct reports whether t is the zero-field empty struct type
// with no methods. Decoding any object or null into it then yields a zero
// element and does not invoke the reflection decoder.
func isTrivialEmptyStruct(t reflect.Type) bool {
	if t.Kind() != reflect.Struct || t.NumField() != 0 || t.Size() != 0 {
		return false
	}
	if t.NumMethod() != 0 {
		return false
	}
	return reflect.PointerTo(t).NumMethod() == 0
}

// streamTypeInfo caches the facts for each element type that select the
// streamed array strategy. They depend only on the element type.
type streamTypeInfo struct {
	trivial bool
	borrows bool
}

var streamTypeInfoCache sync.Map

// streamTypeInfoFor returns the cached stream strategy facts for element
// type t.
func streamTypeInfoFor(t reflect.Type) streamTypeInfo {
	if v, ok := streamTypeInfoCache.Load(t); ok {
		return v.(streamTypeInfo)
	}
	info := streamTypeInfo{trivial: isTrivialEmptyStruct(t)}
	if !info.trivial {
		info.borrows = typeBorrowsRaw(t)
	}
	actual, _ := streamTypeInfoCache.LoadOrStore(t, info)
	return actual.(streamTypeInfo)
}

// typeBorrowsRaw reports whether a decode into t can keep raw JSON bytes
// borrowed from the parser input. This behavior needs a per-element input
// buffer and not the reused parser scratch.
func typeBorrowsRaw(t reflect.Type) bool {
	return typeBorrowsRawSeen(t, nil)
}

func typeBorrowsRawSeen(t reflect.Type, seen []reflect.Type) bool {
	if slices.Contains(seen, t) {
		return false
	}
	seen = append(seen, t)
	if t == rawMsgType || t == rawStringType {
		return true
	}
	if t.Implements(unmarshalJSONTy) {
		return true
	}
	pt := reflect.PointerTo(t)
	if pt.Implements(unmarshalJSONTy) {
		return true
	}
	switch t.Kind() {
	case reflect.Pointer, reflect.Slice, reflect.Array:
		return typeBorrowsRawSeen(t.Elem(), seen)
	case reflect.Map:
		return typeBorrowsRawSeen(t.Elem(), seen)
	case reflect.Struct:
		for f := range t.Fields() {
			if f.PkgPath != "" {
				continue
			}
			if typeBorrowsRawSeen(f.Type, seen) {
				return true
			}
		}
	}
	return false
}
