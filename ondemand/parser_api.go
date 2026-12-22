package ondemand

import (
	"io"
	"os"
	"unsafe"

	"github.com/sleepingeight/sj"
	"github.com/sleepingeight/sj/internal/sjerr"
	"github.com/sleepingeight/sj/internal/stage1"
)

const minODCapacity = 32

const maxParserCapacity = int(min(
	uint64(1<<32-1),
	uint64(int(^uint(0)>>1)-sj.Padding),
))

// Allocate reserves parser buffers for an expected input size and sets the
// maximum nesting depth. A capacity hint above MaxCapacity is ignored and does
// not change the depth. Hints above the platform limit are ignored.
func (p *Parser) Allocate(capacity int, maxDepth int) {
	if capacity > p.MaxCapacity() || capacity > maxParserCapacity {
		return
	}
	if capacity > 0 {
		if cap(p.indexes) < capacity/4 {
			p.indexes = make([]uint32, 0, capacity/4)
		}
		if cap(p.padded) < capacity+sj.Padding {
			p.padded = make([]byte, 0, capacity+sj.Padding)
		}
		p.capacity = max(p.capacity, capacity)
	}
	if maxDepth > 0 {
		p.MaxDepth = maxDepth
	}
}

// Capacity returns the largest input size in bytes the parser has prepared
// for, excluding a leading UTF-8 BOM, or zero before use. Smaller inputs and
// allocation hints do not shrink this value.
func (p *Parser) Capacity() int { return p.capacity }

// MaxCapacity returns the input byte limit for automatic growth.
func (p *Parser) MaxCapacity() int {
	if p.maxCapacity == 0 {
		return maxParserCapacity
	}
	return p.maxCapacity
}

// SetMaxCapacity sets the limit for automatic growth, clamped to the supported
// range of 32 bytes through the platform limit. It does not shrink existing
// capacity.
func (p *Parser) SetMaxCapacity(capacity int) {
	p.maxCapacity = min(max(capacity, minODCapacity), maxParserCapacity)
}

func (p *Parser) prepareCapacity(n int) error {
	if n > p.capacity {
		if n > p.MaxCapacity() {
			return staticError(sjerr.CodeCapacity)
		}
		p.capacity = n
	}
	return nil
}

// MaxNestingDepth returns the effective nesting limit. A nonpositive MaxDepth
// selects the default limit.
func (p *Parser) MaxNestingDepth() int {
	if p.MaxDepth > 0 {
		return p.MaxDepth
	}
	return defaultMaxDepth
}

func stringBytesView(s string) []byte {
	if len(s) == 0 {
		return nil
	}
	return unsafe.Slice(unsafe.StringData(s), len(s))
}

func padInputContent(dst, src []byte) ([]byte, int) {
	n := len(src)
	need := n + sj.Padding
	if cap(dst) < need {
		dst = make([]byte, need)
	} else {
		dst = dst[:need]
	}
	copy(dst, src)
	return dst, n
}

func storePaddedSlice(s *[]byte, v []byte) {
	if unsafe.SliceData(*s) == unsafe.SliceData(v) {
		*(*int)(unsafe.Add(unsafe.Pointer(s), unsafe.Sizeof(uintptr(0)))) = len(v)
		return
	}
	*s = v
}

func storeIndexSlice(s *[]uint32, v []uint32) {
	if unsafe.SliceData(*s) == unsafe.SliceData(v) {
		h := unsafe.Pointer(s)
		*(*int)(unsafe.Add(h, unsafe.Sizeof(uintptr(0)))) = len(v)
		*(*int)(unsafe.Add(h, 2*unsafe.Sizeof(uintptr(0)))) = cap(v)
		return
	}
	*s = v
}

func removeUTF8BOM(b []byte, n int) ([]byte, int) {
	if n >= 3 && b[0] == 0xef && b[1] == 0xbb && b[2] == 0xbf {
		return b[3:], n - 3
	}
	return b, n
}

func (p *Parser) iterate(b []byte, allowIncomplete bool) (*Document, error) {
	b, n := removeUTF8BOM(b, len(b))
	if err := p.prepareCapacity(n); err != nil {
		return nil, err
	}
	padded, n := padInputContent(p.padded, b)
	storePaddedSlice(&p.padded, padded)
	if allowIncomplete {
		return p.iterateViewPadded(padded, n, true)
	}
	return p.iterateViewPadded(padded, n, false)
}

func (p *Parser) iterateViewPadded(b []byte, n int, allowIncomplete bool) (*Document, error) {
	idx, err := p.scanPaddedInto(b, n, &p.doc.doc, &p.doc.it, p.indexes, allowIncomplete)
	storeIndexSlice(&p.indexes, idx)
	if err != nil {
		return nil, err
	}
	return &p.doc.doc, nil
}

// scanPaddedInto runs stage 1 on b[:n] and resets doc and it to the resulting
// document. It returns the structural index slice for reuse by the caller.
func (p *Parser) scanPaddedInto(
	b []byte,
	n int,
	doc *Document,
	it *iterator,
	indexes []uint32,
	allowIncomplete bool,
) ([]uint32, error) {
	// A lone scalar needs no stage-1 scan: index it directly and cache
	// the parsed scalar for the accessors. Objects and arrays starting with
	// an object are left to the general scanner.
	if !allowIncomplete && n > 0 && b[0] != '{' && (b[0] != '[' || n <= 1 || b[1] != '{') {
		if idx, sc, ok := tryScalarIndex(indexes, b, n); ok {
			md := min(p.MaxNestingDepth(), int(depthMask))
			it.reset(b, n, idx, uint32(md))
			it.scalarKind = sc.kind &^ scalarRootFlag
			it.scalarVal = sc.val
			it.noBackslash = true
			setDocumentRoot(doc, it)
			return idx, nil
		}
	}
	indexes = stage1.SeedIndexScratch(indexes[:0], n)
	idx, res, err := stage1.ScanIndexesWithOptions(
		b,
		n,
		indexes,
		stage1.ScanOptions{ValidateUTF8: true, PadScratch: &p.padScratch},
	)
	if err != nil {
		if !allowIncomplete || sj.CodeOf(err) != sj.CodeUnclosedString || len(idx) == 0 {
			return idx, publicError(err)
		}
		if !res.UTF8OK {
			return idx, staticError(sjerr.CodeUTF8)
		}
		idx = append(idx, uint32(n), uint32(n))
	} else {
		if len(idx) <= 2 {
			return idx, errAt(sjerr.CodeEmpty, int64(n))
		}
		if !res.UTF8OK {
			return idx, staticError(sjerr.CodeUTF8)
		}
	}
	sawBackslash := res.SawBackslash
	md := min(p.MaxNestingDepth(), int(depthMask))
	it.reset(b, n, idx, uint32(md))
	it.noBackslash = !sawBackslash
	it.allowIncomplete = allowIncomplete
	setDocumentRoot(doc, it)
	return idx, nil
}

// Iterate runs stage 1 on b and returns a lazy document. Values are parsed on
// demand from a parser-owned padded copy, so b may be reused or modified after
// the call.
func (p *Parser) Iterate(b []byte) (*Document, error) {
	return p.iterate(b, false)
}

// IterateString runs stage 1 on s and returns a lazy document. The bytes are
// copied into the parser's padded buffer.
func (p *Parser) IterateString(s string) (*Document, error) {
	return p.Iterate(stringBytesView(s))
}

// IteratePadded parses a buffer returned by Pad or LoadFile without copying
// it. The input must contain exactly Padding trailing bytes. The returned
// document borrows b, which must remain unchanged while the document is used.
func (p *Parser) IteratePadded(b []byte) (*Document, error) {
	if len(b) < sj.Padding {
		return nil, staticError(sjerr.CodeInsufficientPadding)
	}
	b, n := removeUTF8BOM(b, len(b)-sj.Padding)
	if err := p.prepareCapacity(n); err != nil {
		return nil, err
	}
	return p.iterateViewPadded(b, n, false)
}

// IterateInto is Iterate into caller-reused document storage. Previously
// obtained values from doc are invalidated. A nil document uses the parser's
// own document storage. The document borrows the parser's padded input buffer,
// which later copy-in parser calls overwrite and a stage-1 failure may
// overwrite. On a capacity error the previous document is left unchanged.
func (p *Parser) IterateInto(doc *Document, b []byte) (*Document, error) {
	if doc == nil {
		return p.Iterate(b)
	}
	b, n := removeUTF8BOM(b, len(b))
	if err := p.prepareCapacity(n); err != nil {
		return nil, err
	}
	padded, n := padInputContent(p.padded, b)
	storePaddedSlice(&p.padded, padded)
	return p.iterateIntoDocument(doc, padded, n)
}

// IterateIntoPadded is IterateInto for a padded buffer, like IteratePadded.
// The document borrows b, which must remain unchanged while the document is
// used. Capacity, padding, and stage-1 failures leave the previous document
// unchanged.
func (p *Parser) IterateIntoPadded(doc *Document, b []byte) (*Document, error) {
	if doc == nil {
		return p.IteratePadded(b)
	}
	if len(b) < sj.Padding {
		return nil, staticError(sjerr.CodeInsufficientPadding)
	}
	b, n := removeUTF8BOM(b, len(b)-sj.Padding)
	if err := p.prepareCapacity(n); err != nil {
		return nil, err
	}
	return p.iterateIntoDocument(doc, b, n)
}

func (p *Parser) iterateIntoDocument(doc *Document, b []byte, n int) (*Document, error) {
	newDoc := doc.v.it == nil
	var it *iterator
	var target *Document
	if newDoc {
		it = new(iterator)
		target = &Document{v: Value{it: it, start: 0, depth: 1}}
	} else {
		it = doc.v.it
		target = doc
	}
	oldIdx := it.idx
	scratch := p.indexes
	if len(oldIdx) > 0 && unsafe.SliceData(scratch) == unsafe.SliceData(oldIdx) {
		// A previous parser-owned document shares this index backing.
		// Scan into fresh storage so a failure cannot corrupt it.
		scratch = nil
	}
	idx, err := p.scanPaddedInto(b, n, target, it, scratch, false)
	if err != nil {
		storeIndexSlice(&p.indexes, idx)
		return nil, err
	}
	if newDoc {
		doc.v = target.v
	}
	// Give the new index buffer to the document and recycle its previous
	// buffer as parser scratch. A later failed padded parse then cannot
	// overwrite the last successful document's indexes.
	p.indexes = oldIdx
	return doc, nil
}

// IterateView parses a view without copying it. The view must have sufficient
// padding, or enough trailing JSON whitespace to stand in for it. The returned
// document borrows the view bytes, which must remain unchanged while the
// document is used.
func (p *Parser) IterateView(v sj.PaddedView) (*Document, error) {
	if !v.HasSufficientPadding() {
		return nil, staticError(sjerr.CodeInsufficientPadding)
	}
	v.UseTrailingWhitespaceAsPadding()
	b, n := removeUTF8BOM(v.PaddedBytes(), v.Len())
	if err := p.prepareCapacity(n); err != nil {
		return nil, err
	}
	return p.iterateViewPadded(b, n, false)
}

// IterateAllowIncompleteJSON is Iterate but tolerates an unclosed final string
// or a truncated container. Accessors report errors when they reach incomplete
// data.
func (p *Parser) IterateAllowIncompleteJSON(b []byte) (*Document, error) {
	return p.iterate(b, true)
}

// Load reads path and returns a lazy document. The returned document borrows
// the parser's reusable file buffer, which the next Load call overwrites.
func (p *Parser) Load(path string) (*Document, error) {
	input, err := p.loadFile(path)
	if err != nil {
		return nil, err
	}
	return p.IteratePadded(input)
}

func (p *Parser) loadFile(path string) (out []byte, err error) {
	f, err := os.Open(path)
	if err != nil {
		return nil, errIO
	}
	defer func() {
		if closeErr := f.Close(); closeErr != nil && err == nil {
			out = nil
			err = errIO
		}
	}()
	info, err := f.Stat()
	if err != nil {
		return nil, errIO
	}
	if info.Mode().IsRegular() {
		size := info.Size()
		maxSize := int64(int(^uint(0)>>1) - sj.Padding)
		if size < 0 || size > maxSize {
			return nil, errIO
		}
		n := int(size)
		if cap(p.fileBuf) < n+sj.Padding {
			p.fileBuf = make([]byte, n+sj.Padding)
		} else {
			p.fileBuf = p.fileBuf[:n+sj.Padding]
		}
		buf := p.fileBuf
		if _, err := io.ReadFull(f, buf[:n]); err != nil {
			return nil, errIO
		}
		clear(buf[n:])
		return buf, nil
	}
	data, err := io.ReadAll(f)
	if err != nil {
		return nil, errIO
	}
	if cap(p.fileBuf) < len(data)+sj.Padding {
		p.fileBuf = make([]byte, len(data)+sj.Padding)
	} else {
		p.fileBuf = p.fileBuf[:len(data)+sj.Padding]
	}
	buf := p.fileBuf
	copy(buf, data)
	clear(buf[len(data):])
	return buf, nil
}
