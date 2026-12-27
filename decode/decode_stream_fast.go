package decode

// Direct stream decoder for JSON arrays of plain structs.
//
// The decoder applies this path when the element type is a struct with fields
// that all decode directly. These field types are bool, integer, float64, and
// string. No custom unmarshal hooks are involved. The decoder walks the chunk
// buffer of
// the reader with a byte cursor and does not build a structural index for
// each window. It decodes each element in place. If the buffer end cuts off
// an element, the code compacts and refills the buffer and tries again. If an
// element is larger than the buffer, or contains an unusual construct, the
// per-element parser path runs. Unusual constructs are an escaped key, a
// case-folded key, a nested value, or a malformed token. The parser path then
// preserves the exact error semantics.

import (
	"math"
	"math/bits"
	"reflect"
	"sync"
	"unsafe"

	"github.com/sleepingeight/sj"

	"github.com/sleepingeight/sj/internal/number"
	"github.com/sleepingeight/sj/internal/scan"
)

// streamFastField is one directly decodable field of a fast stream struct.
type streamFastField struct {
	nameWord uint64
	nameLen  int
	offset   uintptr
	kind     uint8
	bits     uint8
}

// Fast field kinds, independent of reflect.Kind so the hot switch is dense.
const (
	sfKindBool uint8 = iota
	sfKindInt
	sfKindUint
	sfKindFloat64
	sfKindString
)

// streamFastPlan is the cached plan for each element type for the direct
// stream decoder. It does not change after construction.
type streamFastPlan struct {
	fields     []streamFastField
	size       uintptr
	noPointers bool
}

// streamFastPlanCache maps reflect.Type to a *streamFastPlan, or to a typed
// nil pointer when the type is not eligible.
var streamFastPlanCache sync.Map

// streamFastPlanFor returns the direct stream plan for t, or nil when t must
// use the indexed stream decoder.
func streamFastPlanFor(t reflect.Type) *streamFastPlan {
	if v, ok := streamFastPlanCache.Load(t); ok {
		return v.(*streamFastPlan)
	}
	p := buildStreamFastPlan(t)
	actual, _ := streamFastPlanCache.LoadOrStore(t, p)
	return actual.(*streamFastPlan)
}

func buildStreamFastPlan(t reflect.Type) *streamFastPlan {
	if t.Kind() != reflect.Struct {
		return nil
	}
	tmpl := planTemplateFor(t)
	if tmpl.kind != reflect.Struct || tmpl.custom ||
		tmpl.isRawString || tmpl.isRawMessage || tmpl.hasPromoted {
		return nil
	}
	fields := tmpl.planFields()
	if len(fields) == 0 || len(fields) > maxDirectFields {
		return nil
	}
	sp := &streamFastPlan{
		fields:     make([]streamFastField, len(fields)),
		size:       tmpl.size,
		noPointers: tmpl.noPointers,
	}
	for i := range fields {
		f := &fields[i]
		if !f.direct || f.quoted || f.path != nil || !f.keySafe ||
			f.nameLen <= 0 || f.nameLen > 8 {
			return nil
		}
		var kind uint8
		switch f.kind {
		case reflect.Bool:
			kind = sfKindBool
		case reflect.Int, reflect.Int8, reflect.Int16, reflect.Int32, reflect.Int64:
			kind = sfKindInt
		case reflect.Uint, reflect.Uint8, reflect.Uint16, reflect.Uint32,
			reflect.Uint64, reflect.Uintptr:
			kind = sfKindUint
		case reflect.Float64:
			kind = sfKindFloat64
		case reflect.String:
			kind = sfKindString
		default:
			return nil
		}
		sp.fields[i] = streamFastField{
			nameWord: f.nameWord,
			nameLen:  f.nameLen,
			offset:   f.offset,
			kind:     kind,
			bits:     uint8(f.bits),
		}
	}
	return sp
}

// fastElemStatus reports how the direct element decoder handled an element.
type fastElemStatus uint8

const (
	fastElemOK fastElemStatus = iota
	fastElemIncomplete
	fastElemFallback
)

func fastByteAt(bp unsafe.Pointer, i int) byte {
	return *(*byte)(unsafe.Add(bp, uintptr(i)))
}

// fastKeyMatch compares the JSON key whose bytes start at keyPos against f.
// It reports the position of the closing quote, or -1 when the buffered key
// does not exactly match the field name.
func fastKeyMatch(bp unsafe.Pointer, keyPos, end int, f *streamFastField) int {
	q := keyPos + f.nameLen
	if q >= end || fastByteAt(bp, q) != '"' {
		return -1
	}
	w := number.LoadLittle64(unsafe.Add(bp, uintptr(keyPos))) & lowByteMask[f.nameLen]
	if w != f.nameWord {
		return -1
	}
	return q
}

// fastPrefixOK reports whether the available bytes starting at pos match a
// prefix of s.
func fastPrefixOK(bp unsafe.Pointer, pos, end int, s string) bool {
	for i := 0; i < len(s) && pos+i < end; i++ {
		if fastByteAt(bp, pos+i) != s[i] {
			return false
		}
	}
	return true
}

// fastSkipSpace skips JSON whitespace and refills the buffer as necessary. It
// returns io.EOF at a clean end of input.
func (d *Decoder) fastSkipSpace() error {
	for {
		if d.pos < d.end {
			i := d.pos
			for i < d.end && isJSONSpace(d.buf[i]) {
				i++
			}
			d.pos = i
			if i < d.end {
				return nil
			}
		}
		if d.rerr != nil {
			return d.rerr
		}
		d.pos = d.end
		d.fillChunkWindow()
		if d.pos >= d.end && d.rerr != nil {
			return d.rerr
		}
	}
}

// fastScanDigits scans a run of ASCII digits that starts at p, which points
// at '1'..'9'. It validates the following terminator and rejects runs longer
// than 19 digits. The magnitude arithmetic of the caller then cannot
// overflow.
func fastScanDigits(bp unsafe.Pointer, p, end int) (uint64, int, fastElemStatus) {
	var mag uint64
	digits := 0
	for {
		w := number.LoadLittle64(unsafe.Add(bp, uintptr(p)))
		non := number.MarkNonDigits(w)
		cnt := 8
		if non != 0 {
			cnt = bits.TrailingZeros64(non) >> 3
		}
		if cnt == 0 {
			return 0, 0, fastElemFallback
		}
		if p+cnt >= end {
			// The digits run to the end of the buffered window. A check of whether
			// the token continues needs another read. Padding is zeroed, so the
			// non-digit scan cannot stop past the end.
			return 0, 0, fastElemIncomplete
		}
		if digits+cnt > 19 {
			return 0, 0, fastElemFallback
		}
		mag = mag*number.Pow10Uint64[cnt] + number.Digits8SWAR(w<<(64-8*uint(cnt)))
		digits += cnt
		p += cnt
		if cnt < 8 {
			if !number.NumberTerminators[fastByteAt(bp, p)] {
				return 0, 0, fastElemFallback
			}
			return mag, p, fastElemOK
		}
	}
}

// fastScanInt decodes a JSON integer into int64 and validates syntax and the
// following terminator. Zero on success keeps the sign only for -0, which has
// value 0.
func fastScanInt(bp unsafe.Pointer, pos, end int) (int64, int, fastElemStatus) {
	p := pos
	neg := false
	c := fastByteAt(bp, p)
	if c == '-' {
		neg = true
		p++
		if p >= end {
			return 0, 0, fastElemIncomplete
		}
		c = fastByteAt(bp, p)
	}
	if c == '0' {
		p++
		if p >= end {
			return 0, 0, fastElemIncomplete
		}
		if !number.NumberTerminators[fastByteAt(bp, p)] {
			return 0, 0, fastElemFallback
		}
		return 0, p, fastElemOK
	}
	if c < '1' || c > '9' {
		return 0, 0, fastElemFallback
	}
	mag, p, st := fastScanDigits(bp, p, end)
	if st != fastElemOK {
		return 0, 0, st
	}
	if neg {
		if mag > 1<<63 {
			return 0, 0, fastElemFallback
		}
		if mag == 1<<63 {
			return math.MinInt64, p, fastElemOK
		}
		return -int64(mag), p, fastElemOK
	}
	if mag > math.MaxInt64 {
		return 0, 0, fastElemFallback
	}
	return int64(mag), p, fastElemOK
}

// fastScanUint decodes a JSON non-negative integer into uint64.
func fastScanUint(bp unsafe.Pointer, pos, end int) (uint64, int, fastElemStatus) {
	p := pos
	c := fastByteAt(bp, p)
	if c == '0' {
		p++
		if p >= end {
			return 0, 0, fastElemIncomplete
		}
		if !number.NumberTerminators[fastByteAt(bp, p)] {
			return 0, 0, fastElemFallback
		}
		return 0, p, fastElemOK
	}
	if c < '1' || c > '9' {
		return 0, 0, fastElemFallback
	}
	return fastScanDigits(bp, p, end)
}

// fastKeyCut reports whether the key starting at keyPos may be a truncated
// copy of f's name because the buffer ends before its closing quote.
func fastKeyCut(bp unsafe.Pointer, keyPos, end int, f *streamFastField) bool {
	if keyPos+f.nameLen < end {
		return false
	}
	n := min(end-keyPos, f.nameLen)
	mask := lowByteMask[n]
	w := number.LoadLittle64(unsafe.Add(bp, uintptr(keyPos))) & mask
	return w == f.nameWord&mask
}

// fastDecodeStructObject decodes one object element directly from b at pos
// and writes fields into dst as sp specifies. It never reports syntax errors
// itself. Anything unusual returns fastElemFallback. The parser path then
// produces the exact value or error.
func fastDecodeStructObject(
	b []byte,
	pos, end int,
	dst unsafe.Pointer,
	sp *streamFastPlan,
	arena []byte,
) (int, fastElemStatus, []byte) {
	bp := unsafe.Pointer(unsafe.SliceData(b))
	// b[pos] == '{'
	pos++
	if pos >= end {
		return 0, fastElemIncomplete, arena
	}
	if b[pos] <= ' ' {
		for pos < end && isJSONSpace(b[pos]) {
			pos++
		}
		if pos >= end {
			return 0, fastElemIncomplete, arena
		}
		if b[pos] != '}' && b[pos] != '"' {
			return 0, fastElemFallback, arena
		}
	}
	if b[pos] == '}' {
		return pos + 1, fastElemOK, arena
	}
	fields := sp.fields
	nf := len(fields)
	expect := 0
	for {
		if b[pos] != '"' {
			return 0, fastElemFallback, arena
		}
		keyPos := pos + 1
		field := -1
		if q := fastKeyMatch(bp, keyPos, end, &fields[expect]); q >= 0 {
			field = expect
			pos = q + 1
		} else {
			truncated := false
			for fi := range fields {
				if q := fastKeyMatch(bp, keyPos, end, &fields[fi]); q >= 0 {
					field = fi
					pos = q + 1
					break
				}
				if fastKeyCut(bp, keyPos, end, &fields[fi]) {
					truncated = true
				}
			}
			if field < 0 {
				if truncated {
					return 0, fastElemIncomplete, arena
				}
				return 0, fastElemFallback, arena
			}
		}
		if pos >= end {
			return 0, fastElemIncomplete, arena
		}
		if b[pos] != ':' {
			if b[pos] > ' ' {
				return 0, fastElemFallback, arena
			}
			for pos < end && isJSONSpace(b[pos]) {
				pos++
			}
			if pos >= end {
				return 0, fastElemIncomplete, arena
			}
			if b[pos] != ':' {
				return 0, fastElemFallback, arena
			}
		}
		pos++
		if pos >= end {
			return 0, fastElemIncomplete, arena
		}
		c := b[pos]
		if c <= ' ' {
			for pos < end && isJSONSpace(b[pos]) {
				pos++
			}
			if pos >= end {
				return 0, fastElemIncomplete, arena
			}
			c = b[pos]
		}
		f := &fields[field]
		fld := unsafe.Add(dst, f.offset)
		if c == 'n' {
			if end-pos < 4 {
				if !fastPrefixOK(bp, pos, end, "null") {
					return 0, fastElemFallback, arena
				}
				return 0, fastElemIncomplete, arena
			}
			if b[pos+1] != 'u' || b[pos+2] != 'l' || b[pos+3] != 'l' {
				return 0, fastElemFallback, arena
			}
			// encoding/json leaves a concrete field unchanged for null. The code
			// zeroed the element before decode, so skip the token.
			pos += 4
		} else {
			switch f.kind {
			case sfKindInt:
				v, next, st := fastScanInt(bp, pos, end)
				if st != fastElemOK {
					return 0, st, arena
				}
				if f.bits < 64 && overflowIntBits(v, int(f.bits)) {
					return 0, fastElemFallback, arena
				}
				if f.bits == 64 {
					*(*int64)(fld) = v
				} else {
					setDirectInt(fld, int(f.bits), v)
				}
				pos = next
			case sfKindUint:
				v, next, st := fastScanUint(bp, pos, end)
				if st != fastElemOK {
					return 0, st, arena
				}
				if f.bits < 64 && overflowUintBits(v, int(f.bits)) {
					return 0, fastElemFallback, arena
				}
				if f.bits == 64 {
					*(*uint64)(fld) = v
				} else {
					setDirectUint(fld, int(f.bits), v)
				}
				pos = next
			case sfKindFloat64:
				if c != '-' && (c < '0' || c > '9') {
					return 0, fastElemFallback, arena
				}
				fv, next, ok := parseFloat64EndFast(b, pos, end)
				if !ok {
					return 0, fastElemFallback, arena
				}
				if next >= end {
					return 0, fastElemIncomplete, arena
				}
				*(*float64)(fld) = fv
				pos = next
			case sfKindBool:
				switch c {
				case 't':
					if end-pos < 4 {
						if !fastPrefixOK(bp, pos, end, "true") {
							return 0, fastElemFallback, arena
						}
						return 0, fastElemIncomplete, arena
					}
					if b[pos+1] != 'r' || b[pos+2] != 'u' || b[pos+3] != 'e' {
						return 0, fastElemFallback, arena
					}
					*(*bool)(fld) = true
					pos += 4
				case 'f':
					if end-pos < 5 {
						if !fastPrefixOK(bp, pos, end, "false") {
							return 0, fastElemFallback, arena
						}
						return 0, fastElemIncomplete, arena
					}
					if b[pos+1] != 'a' || b[pos+2] != 'l' ||
						b[pos+3] != 's' || b[pos+4] != 'e' {
						return 0, fastElemFallback, arena
					}
					*(*bool)(fld) = false
					pos += 5
				default:
					return 0, fastElemFallback, arena
				}
			case sfKindString:
				if c != '"' {
					return 0, fastElemFallback, arena
				}
				q := pos + 1
				for {
					w := number.LoadLittle64(unsafe.Add(bp, uintptr(q)))
					m := scan.HasEscapeWord(w) | (w & 0x8080808080808080)
					if m != 0 {
						j := q + (bits.TrailingZeros64(m) >> 3)
						if j >= end {
							return 0, fastElemIncomplete, arena
						}
						if b[j] != '"' {
							// Escape, control byte, or non-ASCII: let the parser
							// handle the exact decode and validation.
							return 0, fastElemFallback, arena
						}
						base := len(arena)
						arena = append(arena, b[pos+1:j]...)
						*(*string)(fld) = bytesToStringView(arena[base:])
						pos = j + 1
						break
					}
					q += 8
				}
			default:
				return 0, fastElemFallback, arena
			}
		}
		if pos >= end {
			return 0, fastElemIncomplete, arena
		}
		if b[pos] <= ' ' {
			for pos < end && isJSONSpace(b[pos]) {
				pos++
			}
			if pos >= end {
				return 0, fastElemIncomplete, arena
			}
		}
		sep := b[pos]
		if sep == '}' {
			return pos + 1, fastElemOK, arena
		}
		if sep != ',' {
			return 0, fastElemFallback, arena
		}
		pos++
		if pos >= end {
			return 0, fastElemIncomplete, arena
		}
		if b[pos] <= ' ' {
			for pos < end && isJSONSpace(b[pos]) {
				pos++
			}
			if pos >= end {
				return 0, fastElemIncomplete, arena
			}
		}
		expect = field + 1
		if expect == nf {
			expect = 0
		}
	}
}

// decodeSliceStreamFast decodes a top-level JSON array into sv with direct
// chunk-buffer decoding. d.pos points just past the opening '['.
func (d *Decoder) decodeSliceStreamFast(sv reflect.Value, sp *streamFastPlan) error {
	if sv.Len() > 0 {
		sv.SetLen(0)
	}
	if err := d.fastSkipSpace(); err != nil {
		return streamIncomplete(err)
	}
	if d.buf[d.pos] == ']' {
		d.pos++
		return finishStreamSlice(sv, 0)
	}
	n := 0
	size := sp.size
	capN := sv.Cap()
	dataPtr := unsafe.Pointer(sv.UnsafePointer())
	var arena []byte
	for {
		elemStart := d.pos
		c := d.buf[elemStart]
		if c != '{' && c != 'n' {
			d.pos = elemStart
			if err := d.decodeFallbackElement(sv, false, false, c); err != nil {
				return err
			}
			n = sv.Len()
			dataPtr = unsafe.Pointer(sv.UnsafePointer())
			capN = sv.Cap()
		} else {
			var done bool
			for !done {
				if c == 'n' {
					avail := d.end - elemStart
					if avail >= 4 {
						if d.buf[elemStart+1] == 'u' &&
							d.buf[elemStart+2] == 'l' &&
							d.buf[elemStart+3] == 'l' {
							if n == capN {
								sv.Grow(1)
								capN = sv.Cap()
								dataPtr = unsafe.Pointer(sv.UnsafePointer())
							}
							sv.SetLen(n + 1)
							slot := unsafe.Add(dataPtr, uintptr(n)*size)
							if sp.noPointers {
								clear(unsafe.Slice((*byte)(slot), int(size)))
							} else {
								sv.Index(n).SetZero()
							}
							n++
							sv.SetLen(n)
							d.pos = elemStart + 4
							done = true
							break
						}
					} else if d.rerr == nil {
						bp := unsafe.Pointer(unsafe.SliceData(d.buf))
						if fastPrefixOK(bp, elemStart, d.end, "null") {
							d.pos = elemStart
							d.fillChunkWindow()
							elemStart = 0
							continue
						}
					}
					d.pos = elemStart
					if err := d.decodeFallbackElement(sv, false, false, c); err != nil {
						return err
					}
					n = sv.Len()
					dataPtr = unsafe.Pointer(sv.UnsafePointer())
					capN = sv.Cap()
					done = true
					break
				}
				if n == capN {
					sv.Grow(1)
					capN = sv.Cap()
					dataPtr = unsafe.Pointer(sv.UnsafePointer())
				}
				sv.SetLen(n + 1)
				slot := unsafe.Add(dataPtr, uintptr(n)*size)
				if sp.noPointers {
					clear(unsafe.Slice((*byte)(slot), int(size)))
				} else {
					sv.Index(n).SetZero()
				}
				arenaMark := len(arena)
				next, st, ar := fastDecodeStructObject(d.buf, elemStart, d.end, slot, sp, arena)
				arena = ar
				if st == fastElemOK {
					d.pos = next
					n++
					sv.SetLen(n)
					done = true
					break
				}
				sv.SetLen(n)
				arena = arena[:arenaMark]
				if st == fastElemIncomplete && d.rerr == nil &&
					(elemStart != 0 || d.end != streamReadSize) {
					d.pos = elemStart
					d.fillChunkWindow()
					elemStart = 0
					continue
				}
				d.pos = elemStart
				if err := d.decodeFallbackElement(sv, false, false, c); err != nil {
					return err
				}
				n = sv.Len()
				dataPtr = unsafe.Pointer(sv.UnsafePointer())
				capN = sv.Cap()
				done = true
			}
		}
		if err := d.fastSkipSpace(); err != nil {
			return streamIncomplete(err)
		}
		sep := d.buf[d.pos]
		if sep == ']' {
			d.pos++
			sv.SetLen(n)
			return finishStreamSlice(sv, n)
		}
		if sep != ',' {
			sv.SetLen(n)
			return sj.ErrorAt(sj.CodeSyntax, -1)
		}
		d.pos++
		if err := d.fastSkipSpace(); err != nil {
			return streamIncomplete(err)
		}
		if d.buf[d.pos] == ']' {
			sv.SetLen(n)
			return sj.ErrorAt(sj.CodeSyntax, -1)
		}
	}
}
