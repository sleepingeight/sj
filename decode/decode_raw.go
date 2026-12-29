package decode

// Raw-byte fast paths for root slices. A raw path returns ok=false for any
// unusual token or shape. The indexed decoder then produces the exact result
// and error.

import (
	"bytes"
	"encoding/binary"
	"math"
	"math/bits"
	"reflect"
	"unsafe"

	"github.com/sleepingeight/sj"

	"github.com/sleepingeight/sj/internal/number"
	"github.com/sleepingeight/sj/internal/scan"
)

var directOpenBracket = []byte{'['}

// directParseInt64Matrix parses a root matrix of nonnegative and negative
// int64 rows directly into one flat backing array. The capacity of each row
// slice is clamped to its length. An append to a row therefore cannot
// overwrite the next row.
func directParseInt64Matrix(b []byte) ([][]int64, bool) {
	if out, ok := directParseInt64MatrixCompact(b); ok {
		return out, true
	}
	return directParseInt64MatrixGeneral(b)
}

// directParseInt64MatrixCompact parses a compact root matrix of integers with
// no whitespace outside tokens. Unusual shapes return false. The general
// matrix parser then keeps the exact results and errors.
func directParseInt64MatrixCompact(b []byte) ([][]int64, bool) {
	n := len(b)
	if n < 2 || b[0] != '[' || b[n-1] != ']' {
		return nil, false
	}
	if n == 2 {
		return make([][]int64, 0), true
	}
	rowCount := bytes.Count(b, directOpenBracket) - 1
	if rowCount <= 0 {
		return nil, false
	}
	elemCount := bytes.Count(b, directComma) + 1
	rows := make([][]int64, 0, rowCount)
	flat := make([]int64, elemCount)
	ext := b[:cap(b)]
	i := 1
	flatLen := 0
	for {
		if i >= n || b[i] != '[' {
			return nil, false
		}
		i++
		if i >= n {
			return nil, false
		}
		rowStart := flatLen
		if b[i] == ']' {
			i++
		} else {
			for {
				if i >= n-1 {
					return nil, false
				}
				j := i
				neg := false
				if b[j] == '-' {
					neg = true
					j++
					if j >= n {
						return nil, false
					}
				}
				var mag uint64
				c := b[j]
				switch {
				case c == '0':

					j++
					if j < n && b[j] >= '0' && b[j] <= '9' {
						return nil, false
					}
				case c >= '1' && c <= '9':

					digits := 0
					for {
						if j+8 <= len(ext) {
							w := binary.LittleEndian.Uint64(ext[j : j+8])
							non := number.MarkNonDigits(w)
							cnt := 8
							if non != 0 {
								cnt = int(bits.TrailingZeros64(non) >> 3)
							}
							if cnt == 0 {
								break
							}
							if digits+cnt > 19 {
								return nil, false
							}
							mag = mag*number.Pow10Uint64[cnt] +
								number.Digits8SWAR(w<<(64-8*uint(cnt)))
							digits += cnt
							j += cnt
							if cnt < 8 {
								break
							}
							continue
						}
						if j >= n {
							break
						}
						d := b[j] - '0'
						if d > 9 {
							break
						}
						if digits == 19 {
							return nil, false
						}
						mag = mag*10 + uint64(d)
						digits++
						j++
					}
					if digits == 0 {
						return nil, false
					}
				default:

					return nil, false
				}
				if j >= n {
					return nil, false
				}
				delim := b[j]
				if delim != ',' && delim != ']' {
					return nil, false
				}
				var val int64
				if neg {
					if mag > 1<<63 {
						return nil, false
					}
					if mag == 1<<63 {
						val = math.MinInt64
					} else {
						val = -int64(mag)
					}
				} else {
					if mag > math.MaxInt64 {
						return nil, false
					}
					val = int64(mag)
				}
				if flatLen >= elemCount {
					return nil, false
				}
				flat[flatLen] = val
				flatLen++
				if delim == ',' {
					i = j + 1
					if i >= n-1 {
						return nil, false
					}
					continue
				}
				i = j + 1
				break
			}
		}
		rows = append(rows, flat[rowStart:flatLen:flatLen])
		if i >= n {
			return nil, false
		}
		if b[i] == ',' {
			i++
			if i >= n || b[i] != '[' {
				return nil, false
			}
			continue
		}
		if b[i] == ']' {
			if i != n-1 || flatLen != elemCount || len(rows) != rowCount {
				return nil, false
			}
			return rows, true
		}
		return nil, false
	}
}

func directParseInt64MatrixGeneral(b []byte) ([][]int64, bool) {
	n := len(b)
	i := 0
	for i < n && directWS(b[i]) {
		i++
	}
	if i >= n || b[i] != '[' {
		return nil, false
	}
	i++
	for i < n && directWS(b[i]) {
		i++
	}
	if i >= n {
		return nil, false
	}
	if b[i] == ']' {
		i++
		for i < n && directWS(b[i]) {
			i++
		}
		if i != n {
			return nil, false
		}
		return make([][]int64, 0), true
	}
	rowCount := bytes.Count(b, directOpenBracket)
	if rowCount > 0 {
		rowCount--
	}
	rows := make([][]int64, 0, rowCount)
	flat := make([]int64, 0, bytes.Count(b, directComma)+1)
	for {
		for i < n && directWS(b[i]) {
			i++
		}
		if i >= n || b[i] != '[' {
			return nil, false
		}
		i++
		for i < n && directWS(b[i]) {
			i++
		}
		if i >= n {
			return nil, false
		}
		rowStart := len(flat)
		if b[i] == ']' {
			i++
			rows = append(rows, flat[rowStart:rowStart:rowStart])
		} else {
			for {
				if i >= n {
					return nil, false
				}
				j := i
				neg := false
				if b[j] == '-' {
					neg = true
					j++
					if j >= n {
						return nil, false
					}
				}
				var mag uint64
				c := b[j]
				switch {
				case c == '0':

					j++
					if j < n && b[j] >= '0' && b[j] <= '9' {
						return nil, false
					}
				case c >= '1' && c <= '9':

					done := false
					if j+8 <= n {
						w := binary.LittleEndian.Uint64(b[j : j+8])
						if w&swarHighs == 0 {
							ge0 := ((w | swarHighs) - 0x3030303030303030) & swarHighs
							le9 := ^(w + 0x4646464646464646) & swarHighs
							nd := ^(ge0 & le9) & swarHighs
							cnt := 8
							if nd != 0 {
								cnt = bits.TrailingZeros64(nd) >> 3
							}
							if cnt > 0 && cnt < 8 {
								mask := lowByteMask[cnt]
								y := ((w & mask) - (0x3030303030303030 & mask)) << uint(64-8*cnt)
								mag = digits8Values(y)
								j += cnt
								done = true
							}
						}
					}
					if !done {
						digitStart := j
						for j < n {
							d := b[j] - '0'
							if d > 9 {
								break
							}
							mag = mag*10 + uint64(d)
							j++
						}
						if j-digitStart > 19 {
							return nil, false
						}
					}
				default:

					return nil, false
				}
				if j < n && !number.NumberTerminators[b[j]] {
					return nil, false
				}
				if neg {
					if mag > 1<<63 {
						return nil, false
					}
					if mag == 1<<63 {
						flat = append(flat, math.MinInt64)
					} else {
						flat = append(flat, -int64(mag))
					}
				} else {
					if mag > math.MaxInt64 {
						return nil, false
					}
					flat = append(flat, int64(mag))
				}
				i = j
				if i >= n {
					return nil, false
				}
				if b[i] == ',' {
					i++
					if i < n && directWS(b[i]) {
						for i < n && directWS(b[i]) {
							i++
						}
					}
					continue
				}
				if b[i] == ']' {
					i++
					break
				}
				if !directWS(b[i]) {
					return nil, false
				}
				for i < n && directWS(b[i]) {
					i++
				}
				if i >= n {
					return nil, false
				}
				if b[i] == ',' {
					i++
					if i < n && directWS(b[i]) {
						for i < n && directWS(b[i]) {
							i++
						}
					}
					continue
				}
				if b[i] == ']' {
					i++
					break
				}
				return nil, false
			}
			rowEnd := len(flat)
			rows = append(rows, flat[rowStart:rowEnd:rowEnd])
		}
		if i >= n {
			return nil, false
		}
		if b[i] == ',' {
			i++
			if i < n && directWS(b[i]) {
				for i < n && directWS(b[i]) {
					i++
				}
			}
			if i >= n || b[i] == ']' {
				return nil, false
			}
			continue
		}
		if b[i] == ']' {
			i++
			for i < n && directWS(b[i]) {
				i++
			}
			if i != n {
				return nil, false
			}
			return rows, true
		}
		if !directWS(b[i]) {
			return nil, false
		}
		for i < n && directWS(b[i]) {
			i++
		}
		if i >= n {
			return nil, false
		}
		if b[i] == ',' {
			i++
			if i < n && directWS(b[i]) {
				for i < n && directWS(b[i]) {
					i++
				}
			}
			if i >= n || b[i] == ']' {
				return nil, false
			}
			continue
		}
		if b[i] == ']' {
			i++
			for i < n && directWS(b[i]) {
				i++
			}
			if i != n {
				return nil, false
			}
			return rows, true
		}
		return nil, false
	}
}

var directOpenBrace = []byte{'{'}

// decodeDirectStructArrayRaw decodes a compact root array of direct-field
// structs straight from the input bytes and does not walk the structural
// index. It accepts only the canonical compact shape: no whitespace outside
// strings, unescaped ASCII keys and string bodies, and simple numeric, bool,
// and null values. Any other input, unknown or escaped key, or value shape
// returns false. The indexed decoder then produces the exact result and
// error.
const decodeSmallSliceArrayMax = 16

// decodeSliceHeader mirrors the three-word Go slice header. Direct decoders
// can then install a typed backing array and do not allocate an extra slice
// header through reflect.MakeSlice.
type decodeSliceHeader struct {
	data     unsafe.Pointer
	length   int
	capacity int
}

func setDecodeSliceHeader(rv reflect.Value, data unsafe.Pointer, length, capacity int) {
	setDecodeSliceHeaderPtr((*decodeSliceHeader)(rv.Addr().UnsafePointer()), data, length, capacity)
}

func setDecodeSliceHeaderPtr(h *decodeSliceHeader, data unsafe.Pointer, length, capacity int) {
	h.data = data
	h.length = length
	h.capacity = capacity
}

func (p *decodePlan) smallSliceArrayType(count int) reflect.Type {
	if count <= 0 || count > decodeSmallSliceArrayMax || p.t == nil {
		return nil
	}
	if t := p.smallArrayTypes[count]; t != nil {
		return t
	}
	t := reflect.ArrayOf(count, p.t)
	p.smallArrayTypes[count] = t
	return t
}

// countDirectBraces counts '{' bytes. Short arrays use a SWAR loop and avoid
// the bytes.Count call setup. Longer arrays use the standard library
// bytes.Count.
func countDirectBraces(b []byte) int {
	n := len(b)
	if n > 128 {
		return bytes.Count(b, directOpenBrace)
	}
	if n >= 56 && n <= tinyDocMax && cap(b) >= tinyDocPadLen {
		ext := b[:64]
		w0 := binary.LittleEndian.Uint64(ext[0:8])
		w1 := binary.LittleEndian.Uint64(ext[8:16])
		w2 := binary.LittleEndian.Uint64(ext[16:24])
		w3 := binary.LittleEndian.Uint64(ext[24:32])
		w4 := binary.LittleEndian.Uint64(ext[32:40])
		w5 := binary.LittleEndian.Uint64(ext[40:48])
		w6 := binary.LittleEndian.Uint64(ext[48:56])
		w7 := binary.LittleEndian.Uint64(ext[56:64])
		return bits.OnesCount64(scan.EqMaskBytes(w0, '{')) +
			bits.OnesCount64(scan.EqMaskBytes(w1, '{')) +
			bits.OnesCount64(scan.EqMaskBytes(w2, '{')) +
			bits.OnesCount64(scan.EqMaskBytes(w3, '{')) +
			bits.OnesCount64(scan.EqMaskBytes(w4, '{')) +
			bits.OnesCount64(scan.EqMaskBytes(w5, '{')) +
			bits.OnesCount64(scan.EqMaskBytes(w6, '{')) +
			bits.OnesCount64(scan.EqMaskBytes(w7, '{')&lowByteMask[n-56])
	}
	i := 0
	count := 0
	for ; i+32 <= n; i += 32 {
		w0 := binary.LittleEndian.Uint64(b[i : i+8])
		w1 := binary.LittleEndian.Uint64(b[i+8 : i+16])
		w2 := binary.LittleEndian.Uint64(b[i+16 : i+24])
		w3 := binary.LittleEndian.Uint64(b[i+24 : i+32])
		count += bits.OnesCount64(scan.EqMaskBytes(w0, '{')) +
			bits.OnesCount64(scan.EqMaskBytes(w1, '{')) +
			bits.OnesCount64(scan.EqMaskBytes(w2, '{')) +
			bits.OnesCount64(scan.EqMaskBytes(w3, '{'))
	}
	if i+16 <= n {
		w0 := binary.LittleEndian.Uint64(b[i : i+8])
		w1 := binary.LittleEndian.Uint64(b[i+8 : i+16])
		count += bits.OnesCount64(scan.EqMaskBytes(w0, '{')) +
			bits.OnesCount64(scan.EqMaskBytes(w1, '{'))
		i += 16
	}
	if i+8 <= n {
		w := binary.LittleEndian.Uint64(b[i : i+8])
		count += bits.OnesCount64(scan.EqMaskBytes(w, '{'))
		i += 8
	}
	if i < n && i+8 <= cap(b) {
		ext := b[:cap(b)]
		w := binary.LittleEndian.Uint64(ext[i : i+8])
		count += bits.OnesCount64(scan.EqMaskBytes(w, '{') & lowByteMask[n-i])
		return count
	}
	for ; i < n; i++ {
		if b[i] == '{' {
			count++
		}
	}
	return count
}

// copyDirectSlicePrefix copies the i decoded elements from oldBase to
// newBase. Pointer-free elements use a plain byte copy. Elements with
// pointers go through reflect.Copy, so the runtime write barrier runs for the
// copied pointer words. The two slice headers stay on the stack.
// reflect.NewAt does not allocate for them.
func copyDirectSlicePrefix(
	sliceType reflect.Type,
	newBase unsafe.Pointer,
	oldBase unsafe.Pointer,
	i int,
	elemPlan *decodePlan,
) {
	if i <= 0 {
		return
	}
	if elemPlan.noPointers {
		size := int(elemPlan.size) * i
		copy(unsafe.Slice((*byte)(newBase), size), unsafe.Slice((*byte)(oldBase), size))
		return
	}
	newHeader := decodeSliceHeader{data: newBase, length: i, capacity: i}
	oldHeader := decodeSliceHeader{data: oldBase, length: i, capacity: i}
	reflect.Copy(
		reflect.NewAt(sliceType, unsafe.Pointer(&newHeader)).Elem(),
		reflect.NewAt(sliceType, unsafe.Pointer(&oldHeader)).Elem(),
	)
}

func allocDecodeSliceBacking(
	sliceType reflect.Type,
	elemPlan *decodePlan,
	count int,
) unsafe.Pointer {
	// Pointer-free elements can use a plain byte allocation. The heap allocator
	// returns 8-byte aligned storage, which satisfies the alignment of every Go
	// value type. The GC never scans the backing because the declared element
	// type has no pointers. This skips the reflect.New and reflect.MakeSlice
	// call overhead on the repeated small-slice path.
	if elemPlan.noPointers && elemPlan.size > 0 && count > 0 {
		buf := make([]byte, int(elemPlan.size)*count)
		return unsafe.Pointer(unsafe.SliceData(buf))
	}
	if count == 1 && elemPlan.t != nil {
		return reflect.New(elemPlan.t).UnsafePointer()
	}
	if arrType := elemPlan.smallSliceArrayType(count); arrType != nil {
		return reflect.New(arrType).UnsafePointer()
	}
	out := reflect.MakeSlice(sliceType, count, count)
	return out.UnsafePointer()
}

// combinedArenaSize budgets pointer-free string bytes for a combined direct
// slice backing. The first element gets 32 bytes. A short-string copy and its
// word-at-a-time tail slack then fit in the arena of one element. Each more
// element adds 28 bytes.
func combinedArenaSize(count int) int {
	return 32 + (count-1)*28
}

// buildCombinedSliceArenaType creates the combined allocation type
// [count]Elem followed by the pointer-free byte tail from combinedArenaSize.
// The byte tail gives small struct arrays with strings one allocation for
// both the typed backing and the copied string bytes. Longer string data
// grows through the normal arena append path.
func (p *decodePlan) buildCombinedSliceArenaType(count int) reflect.Type {
	t := reflect.StructOf([]reflect.StructField{
		{Name: "Elems", Type: reflect.ArrayOf(count, p.t)},
		{Name: "Data", Type: reflect.ArrayOf(combinedArenaSize(count), reflect.TypeFor[byte]())},
	})
	p.combinedSliceArenaTypes[count] = t
	return t
}

// allocDecodeDirectSlice chooses the backing allocation for a direct struct
// slice. When combineArena is true and count is small, it allocates one typed
// object with a trailing byte tail. It returns the element backing start and
// an empty arena that views that tail. The returned backing pointer equals
// the allocation start, so the GC scans it with the combined struct pointer
// map.
func allocDecodeDirectSlice(
	elemPlan *decodePlan,
	sliceType reflect.Type,
	count int,
	combineArena bool,
	ctx *decodeContext,
) (unsafe.Pointer, []byte) {
	if combineArena && count > 0 && count <= decodeSmallSliceArrayMax && elemPlan.t != nil {
		combinedType := elemPlan.combinedSliceArenaTypes[count]
		if combinedType == nil {
			combinedType = elemPlan.buildCombinedSliceArenaType(count)
		}
		if combinedType != nil {
			base := reflect.New(combinedType).UnsafePointer()
			arenaLen := combinedArenaSize(count)
			arenaPtr := unsafe.Add(base, uintptr(count)*elemPlan.size)
			arena := unsafe.Slice((*byte)(arenaPtr), arenaLen)[:0]
			return base, arena
		}
	}
	if ctx != nil {
		if base := ctx.allocTypedBacking(elemPlan, count); base != nil {
			return base, nil
		}
	}
	return allocDecodeSliceBacking(sliceType, elemPlan, count), nil
}

func decodeDirectStructArrayRaw(
	it *iterator,
	sliceType reflect.Type,
	elemPlan *decodePlan,
	hdr *decodeSliceHeader,
) bool {
	b := it.b
	nn := it.n
	if nn <= 0 {
		return false
	}
	start := int(it.idx[0] - it.base)
	if start < 0 || start >= nn || b[start] != '[' {
		return false
	}
	fields := elemPlan.planFields()
	nfields := len(fields)
	if nfields == 0 || nfields > 8 {
		return false
	}
	capCount := countDirectBraces(b[:nn])
	var sliceBase unsafe.Pointer
	switch {
	case elemPlan.noPointers && elemPlan.size > 0 && capCount > 0:

		buf := make([]byte, int(elemPlan.size)*capCount)
		sliceBase = unsafe.Pointer(unsafe.SliceData(buf))
	case capCount == 1 && elemPlan.t != nil:

		sliceBase = reflect.New(elemPlan.t).UnsafePointer()
	default:

		sliceBase = allocDecodeSliceBacking(sliceType, elemPlan, capCount)
	}
	totalSize := elemPlan.size
	p := start + 1
	i := 0
	for {
		if p >= nn {
			return false
		}
		c := b[p]
		if c == ']' {
			p++
			break
		}
		if c != '{' {
			return false
		}
		if i >= capCount {
			return false
		}
		p++
		elemBase := unsafe.Add(sliceBase, uintptr(i)*totalSize)
		if p < nn && b[p] == '}' {
			p++
			i++
			continue
		}
		expectField := 0
		for {
			if p >= nn || b[p] != '"' {
				return false
			}
			ks := p + 1
			field := -1
			ef := &fields[expectField]
			if ef.keySafe {
				colon := ks + ef.nameLen
				if colon < nn && colon+1 < nn && b[colon] == '"' && b[colon+1] == ':' &&
					ks+8 <= len(b) {
					if binary.LittleEndian.Uint64(
						b[ks:ks+8],
					)&lowByteMask[ef.nameLen] == ef.nameWord {
						field = expectField
						p = colon + 2
					}
				}
			}
			if field < 0 {
				k := ks
				for {
					if k >= nn {
						return false
					}
					d := b[k]
					if d == '"' {
						break
					}
					if d == '\\' || d < 0x20 || d >= 0x80 || k-ks >= 8 {
						return false
					}
					k++
				}
				keyLen := k - ks
				p = k + 1
				if p >= nn || b[p] != ':' {
					return false
				}
				p++
				if p >= nn {
					return false
				}
				if ks+8 > len(b) {
					return false
				}
				kw := binary.LittleEndian.Uint64(b[ks:ks+8]) & lowByteMask[keyLen]
				if ef.nameLen == keyLen && ef.nameWord == kw {
					field = expectField
				} else {
					for fi := range fields {
						if fi != expectField && fields[fi].nameLen == keyLen &&
							fields[fi].nameWord == kw {
							field = fi
							break
						}
					}
				}
				if field < 0 {
					return false
				}
			} else if p >= nn {
				return false
			}
			expectField = field + 1
			if expectField == nfields {
				expectField = 0
			}
			fp := &fields[field]
			dst := unsafe.Add(elemBase, fp.offset)
			vc := b[p]
			if vc == 'n' {
				if p+4 > nn || b[p+1] != 'u' || b[p+2] != 'l' || b[p+3] != 'l' {
					return false
				}
				zeroDirectField(dst, fp)
				p += 4
			} else {
				switch fp.kind {
				case reflect.Float64:
					if vc != '-' && (vc < '0' || vc > '9') {
						return false
					}
					var f float64
					var next int
					var ok bool
					f, next, ok = parseFloatFast(b, p, nn)
					if !ok {
						return false
					}
					*(*float64)(dst) = f
					p = next
				case reflect.Bool:
					switch vc {
					case 't':
						if p+4 > nn || b[p+1] != 'r' || b[p+2] != 'u' || b[p+3] != 'e' {
							return false
						}
						*(*bool)(dst) = true
						p += 4
					case 'f':
						if p+5 > nn || b[p+1] != 'a' || b[p+2] != 'l' || b[p+3] != 's' ||
							b[p+4] != 'e' {
							return false
						}
						*(*bool)(dst) = false
						p += 5
					default:
						return false
					}
				case reflect.Int, reflect.Int8, reflect.Int16, reflect.Int32, reflect.Int64:
					if vc != '-' && (vc < '0' || vc > '9') {
						return false
					}
					v, next, ok := parseInt64EndFast(b, p, nn)
					if !ok || overflowIntBits(v, fp.bits) {
						return false
					}
					setDirectInt(dst, fp.bits, v)
					p = next
				case reflect.Uint,
					reflect.Uint8,
					reflect.Uint16,
					reflect.Uint32,
					reflect.Uint64,
					reflect.Uintptr:
					if vc < '0' || vc > '9' {
						return false
					}
					v, next, ok := parseUint64EndFast(b, p, nn)
					if !ok || overflowUintBits(v, fp.bits) {
						return false
					}
					setDirectUint(dst, fp.bits, v)
					p = next
				default:
					return false
				}
			}
			if p >= nn {
				return false
			}
			switch b[p] {
			case ',':
				p++
				if p >= nn || b[p] == '}' {
					return false
				}
			case '}':
				p++
				goto objectDone
			default:
				return false
			}
		}
	objectDone:
		i++
		if p >= nn {
			return false
		}
		switch b[p] {
		case ',':
			p++
			if p >= nn || b[p] == ']' {
				return false
			}
			continue
		case ']':
			p++
			goto arrayDone
		default:
			return false
		}
	}
arrayDone:
	for p < nn && directWS(b[p]) {
		p++
	}
	if p != nn {
		return false
	}
	setDecodeSliceHeaderPtr(hdr, sliceBase, i, capCount)
	return true
}

// decodeDirectFloatStructArrayRaw is the compact fast path for a root array
// of all-float64 structs with keys in canonical field order. Anything unusual
// returns false. The general raw and indexed decoders then preserve the
// exact results and errors.
func decodeDirectFloatStructArrayRaw(
	it *iterator,
	sliceType reflect.Type,
	elemPlan *decodePlan,
	hdr *decodeSliceHeader,
) bool {
	b := it.b
	nn := it.n
	if nn <= 0 {
		return false
	}
	start := int(it.idx[0] - it.base)
	if start < 0 || start >= nn || b[start] != '[' {
		return false
	}
	fields := elemPlan.planFields()
	nfields := len(fields)
	if nfields == 0 || nfields > 8 {
		return false
	}
	capCount := countDirectBraces(b[:nn])
	var sliceBase unsafe.Pointer
	switch {
	case elemPlan.noPointers && elemPlan.size > 0 && capCount > 0:

		buf := make([]byte, int(elemPlan.size)*capCount)
		sliceBase = unsafe.Pointer(unsafe.SliceData(buf))
	case capCount == 1 && elemPlan.t != nil:

		sliceBase = reflect.New(elemPlan.t).UnsafePointer()
	default:

		sliceBase = allocDecodeSliceBacking(sliceType, elemPlan, capCount)
	}
	totalSize := elemPlan.size
	p := start + 1
	i := 0
	for {
		if p >= nn {
			return false
		}
		c := b[p]
		if c == ']' {
			p++
			break
		}
		if c != '{' {
			return false
		}
		if i >= capCount {
			return false
		}
		p++
		elemBase := unsafe.Add(sliceBase, uintptr(i)*totalSize)
		if p < nn && b[p] == '}' {
			p++
			i++
			continue
		}
		expectField := 0
		for {
			if p >= nn || b[p] != '"' {
				return false
			}
			ks := p + 1
			ef := &fields[expectField]
			colon := ks + ef.nameLen
			if colon >= nn || colon+1 >= nn || b[colon] != '"' || b[colon+1] != ':' ||
				ks+8 > len(b) {
				return false
			}
			if binary.LittleEndian.Uint64(b[ks:ks+8])&lowByteMask[ef.nameLen] != ef.nameWord {
				return false
			}
			p = colon + 2
			expectField++
			if expectField == nfields {
				expectField = 0
			}
			dst := unsafe.Add(elemBase, ef.offset)
			if p >= nn {
				return false
			}
			vc := b[p]
			if vc == 'n' {
				if p+4 > nn || b[p+1] != 'u' || b[p+2] != 'l' || b[p+3] != 'l' {
					return false
				}
				*(*float64)(dst) = 0
				p += 4
			} else {
				if vc != '-' && (vc < '0' || vc > '9') {
					return false
				}
				var f float64
				var next int
				var ok bool
				f, next, ok = parseFloatFast(b, p, nn)
				if !ok {
					return false
				}
				*(*float64)(dst) = f
				p = next
			}
			if p >= nn {
				return false
			}
			switch b[p] {
			case ',':
				p++
				if p >= nn || b[p] == '}' {
					return false
				}
			case '}':
				p++
				goto objectDone
			default:
				return false
			}
		}
	objectDone:
		i++
		if p >= nn {
			return false
		}
		switch b[p] {
		case ',':
			p++
			if p >= nn || b[p] == ']' {
				return false
			}
			continue
		case ']':
			p++
			goto arrayDone
		default:
			return false
		}
	}
arrayDone:
	for p < nn && directWS(b[p]) {
		p++
	}
	if p != nn {
		return false
	}
	setDecodeSliceHeaderPtr(hdr, sliceBase, i, capCount)
	return true
}

func directIdxOffset(idxp unsafe.Pointer, base uint32, i int) int {
	return int(*(*uint32)(unsafe.Add(idxp, uintptr(i)*4)) - base)
}

func directByteAt(bp unsafe.Pointer, off int) byte {
	return *(*byte)(unsafe.Add(bp, uintptr(off)))
}

// decodeDirectStructCanonicalSlice decodes a root array of direct structs
// with objects that list every planned field once in declaration order. It
// uses the structural index to locate tokens. This avoids per-field structural
// checks and lets the string copy path run without a second scan of the
// input. Any other shape, field order, value form, or error returns ok=false.
// The generic indexed decoder then produces the exact result and error.
func decodeDirectStructCanonicalSlice(
	it *iterator,
	sliceType reflect.Type,
	elemPlan *decodePlan,
	hdr *decodeSliceHeader,
	ctx *decodeContext,
	capCount int,
) (int, bool) {
	fields := elemPlan.planFields()
	nfields := len(fields)
	if nfields == 0 || nfields > 8 || capCount <= 0 || it.base != 0 {
		return 0, false
	}
	b := it.b
	nn := it.n
	idx := it.idx
	total := len(idx) - 2
	if total <= 0 || len(b) == 0 || !elemPlan.canonicalDirect {
		return 0, false
	}
	needArena := elemPlan.hasDirectStr
	var sliceBase unsafe.Pointer
	var arena []byte
	if needArena && ctx.arena == nil && capCount <= decodeSmallSliceArrayMax {
		combinedType := elemPlan.combinedSliceArenaTypes[capCount]
		if combinedType == nil {
			combinedType = elemPlan.buildCombinedSliceArenaType(capCount)
		}
		sliceBase = reflect.New(combinedType).UnsafePointer()
		arenaLen := combinedArenaSize(capCount)
		arenaPtr := unsafe.Add(sliceBase, uintptr(capCount)*elemPlan.size)
		arena = unsafe.Slice((*byte)(arenaPtr), arenaLen)[:0]
	} else {
		sliceBase = allocDecodeSliceBacking(sliceType, elemPlan, capCount)
		arena = ctx.arena
		if needArena && arena == nil && ctx.arenaHint > 0 {
			arena = make([]byte, 0, ctx.arenaHint)
		}
	}
	idxp := unsafe.Pointer(&idx[0])
	bp := unsafe.Pointer(unsafe.SliceData(b))
	p := 1
	i := 0
	for {
		if p >= total {
			return 0, false
		}
		c := directByteAt(bp, directIdxOffset(idxp, 0, p))
		if c == ']' {
			p++
			break
		}
		if c != '{' || i >= capCount {
			return 0, false
		}
		p++
		elemBase := unsafe.Add(sliceBase, uintptr(i)*elemPlan.size)
		for j := range nfields {
			if j > 0 {
				if p >= total || directByteAt(bp, directIdxOffset(idxp, 0, p)) != ',' {
					return 0, false
				}
				p++
			}
			if p+3 >= total {
				return 0, false
			}
			kp := directIdxOffset(idxp, 0, p)
			if directByteAt(bp, kp) != '"' ||
				directByteAt(bp, directIdxOffset(idxp, 0, p+2)) != ':' {
				return 0, false
			}
			ef := &fields[j]
			rawStart := kp + 1
			if rawStart+8 > len(b) || rawStart+ef.nameLen >= nn ||
				directByteAt(bp, rawStart+ef.nameLen) != '"' {
				return 0, false
			}
			w := number.LoadLittle64(unsafe.Add(bp, uintptr(rawStart))) & lowByteMask[ef.nameLen]
			if ef.nameWord != w {
				return 0, false
			}
			valPos := p + 3
			valStart := directIdxOffset(idxp, 0, valPos)
			dst := unsafe.Add(elemBase, ef.offset)
			vc := directByteAt(bp, valStart)
			if vc == 'n' {
				if valStart+4 > nn || directByteAt(bp, valStart+1) != 'u' ||
					directByteAt(bp, valStart+2) != 'l' ||
					directByteAt(bp, valStart+3) != 'l' {
					return 0, false
				}
				zeroDirectField(dst, ef)
				p = valPos + 1
				continue
			}
			switch ef.kind {
			case reflect.Float64:
				if (vc != '-' && (vc < '0' || vc > '9')) || valStart+8 > len(b) {
					return 0, false
				}
				fw := number.LoadLittle64(unsafe.Add(bp, uintptr(valStart)))
				neg := false
				if byte(fw) == '-' {
					neg = true
					fw >>= 8
				}
				d := byte(fw) - '0'
				if d > 9 {
					return 0, false
				}
				fw >>= 8
				iv := uint64(d)
				if byte(fw) != '.' {
					if d == 0 {
						return 0, false
					}
					d = byte(fw) - '0'
					if d > 9 {
						return 0, false
					}
					iv = iv*10 + uint64(d)
					fw >>= 8
					if byte(fw) != '.' {
						d = byte(fw) - '0'
						if d > 9 {
							return 0, false
						}
						iv = iv*10 + uint64(d)
						fw >>= 8
						if byte(fw) != '.' {
							return 0, false
						}
					}
				}
				fw >>= 8
				d = byte(fw) - '0'
				if d > 9 {
					return 0, false
				}
				iv = iv*10 + uint64(d)
				fw >>= 8
				frac := uint64(1)
				if c := byte(fw); c >= '0' && c <= '9' {
					iv = iv*10 + uint64(c-'0')
					fw >>= 8
					frac = 2
				}
				if !number.NumberTerminators[byte(fw)] {
					return 0, false
				}
				f := float64(iv) / 10
				if frac == 2 {
					f = float64(iv) / 100
				}
				if neg {
					f = -f
				}
				*(*float64)(dst) = f
				p = valPos + 1
			case reflect.String:
				if vc != '"' || valPos+1 >= total {
					return 0, false
				}
				closing := directIdxOffset(idxp, 0, valPos+1)
				bodyStart := valStart + 1
				bodyLen := closing - bodyStart
				if bodyLen < 0 || bodyLen > 32 || bodyStart+bodyLen+8 > len(b) {
					return 0, false
				}
				base := len(arena)
				if cap(arena)-base < bodyLen+8 {
					return 0, false
				}
				ap := unsafe.Add(unsafe.Pointer(unsafe.SliceData(arena)), uintptr(base))
				switch {
				case bodyLen <= 8:
					word := number.LoadLittle64(unsafe.Add(bp, uintptr(bodyStart)))
					if scan.EqMaskBytes(word&lowByteMask[bodyLen], '\\') != 0 {
						return 0, false
					}
					number.PutLittle64(ap, word)
				case bodyLen <= 16:
					w0 := number.LoadLittle64(unsafe.Add(bp, uintptr(bodyStart)))
					w1 := number.LoadLittle64(unsafe.Add(bp, uintptr(bodyStart+8)))
					if scan.EqMaskBytes(w0, '\\')|
						scan.EqMaskBytes(w1&lowByteMask[bodyLen-8], '\\') != 0 {
						return 0, false
					}
					number.PutLittle64(ap, w0)
					number.PutLittle64(unsafe.Add(ap, 8), w1)
				case bodyLen <= 24:
					w0 := number.LoadLittle64(unsafe.Add(bp, uintptr(bodyStart)))
					w1 := number.LoadLittle64(unsafe.Add(bp, uintptr(bodyStart+8)))
					w2 := number.LoadLittle64(unsafe.Add(bp, uintptr(bodyStart+16)))
					if scan.EqMaskBytes(
						w0,
						'\\',
					)|scan.EqMaskBytes(
						w1,
						'\\',
					)|scan.EqMaskBytes(
						w2&lowByteMask[bodyLen-16],
						'\\',
					) != 0 {
						return 0, false
					}
					number.PutLittle64(ap, w0)
					number.PutLittle64(unsafe.Add(ap, 8), w1)
					number.PutLittle64(unsafe.Add(ap, 16), w2)
				default:
					w0 := number.LoadLittle64(unsafe.Add(bp, uintptr(bodyStart)))
					w1 := number.LoadLittle64(unsafe.Add(bp, uintptr(bodyStart+8)))
					w2 := number.LoadLittle64(unsafe.Add(bp, uintptr(bodyStart+16)))
					w3 := number.LoadLittle64(unsafe.Add(bp, uintptr(bodyStart+24)))
					if scan.EqMaskBytes(
						w0,
						'\\',
					)|scan.EqMaskBytes(
						w1,
						'\\',
					)|scan.EqMaskBytes(
						w2,
						'\\',
					)|scan.EqMaskBytes(
						w3&lowByteMask[bodyLen-24],
						'\\',
					) != 0 {
						return 0, false
					}
					number.PutLittle64(ap, w0)
					number.PutLittle64(unsafe.Add(ap, 8), w1)
					number.PutLittle64(unsafe.Add(ap, 16), w2)
					number.PutLittle64(unsafe.Add(ap, 24), w3)
				}
				arena = arena[:base+bodyLen]
				if bodyLen == 0 {
					*(*string)(dst) = ""
				} else {
					arena = it.fixUTF8Buf(arena, base)
					*(*string)(dst) = bytesToStringView(arena[base:])
				}
				p = valPos + 2
			default:
				return 0, false
			}
		}
		if p >= total || directByteAt(bp, directIdxOffset(idxp, 0, p)) != '}' {
			return 0, false
		}
		p++
		i++
		if p >= total {
			return 0, false
		}
		next := directByteAt(bp, directIdxOffset(idxp, 0, p))
		if next == ',' {
			p++
			if p >= total || directByteAt(bp, directIdxOffset(idxp, 0, p)) != '{' {
				return 0, false
			}
			continue
		}
		if next == ']' {
			p++
			break
		}
		return 0, false
	}
	if p != total || idx[p] != uint32(nn) {
		return 0, false
	}
	if needArena {
		ctx.arena = arena
	}
	setDecodeSliceHeaderPtr(hdr, sliceBase, i, capCount)
	return p, true
}

// decodeDirectStructSlice decodes a root array of direct-field structs. It
// uses the structural index for field positions and a brace-count capacity
// hint, not a separate count pass. The hint is a lower bound when null
// elements appear. In that case, the slice grows geometrically.
func decodeDirectStructSlice(
	it *iterator,
	pos int,
	sliceType reflect.Type,
	elemPlan *decodePlan,
	hdr *decodeSliceHeader,
	ctx *decodeContext,
) (int, error) {
	capCount := countDirectBraces(it.b[:it.n])
	if pos == 0 && it.base == 0 && elemPlan.canonicalDirect {
		if next, ok := decodeDirectStructCanonicalSlice(
			it,
			sliceType,
			elemPlan,
			hdr,
			ctx,
			capCount,
		); ok {
			return next, nil
		}
	}
	return decodeDirectStructSliceGeneric(it, pos, sliceType, elemPlan, hdr, ctx, capCount)
}

func decodeDirectStructSliceGeneric(
	it *iterator,
	pos int,
	sliceType reflect.Type,
	elemPlan *decodePlan,
	hdr *decodeSliceHeader,
	ctx *decodeContext,
	capCount int,
) (int, error) {
	fields := elemPlan.planFields()
	nfields := len(fields)
	inlineDirect := elemPlan.allDirect && nfields > 0
	needArena := inlineDirect && elemPlan.hasDirectStr
	combineArena := needArena && ctx.arena == nil
	sliceBase, arena := allocDecodeDirectSlice(elemPlan, sliceType, capCount, combineArena, ctx)
	if !needArena {
		arena = ctx.arena
	} else if arena == nil {
		arena = ctx.arena
		if arena == nil && ctx.arenaHint > 0 {
			arena = make([]byte, 0, ctx.arenaHint)
			ctx.arena = arena
		}
	}
	totalSize := elemPlan.size
	b := it.b
	idx := it.idx
	base := it.base
	total := it.count()
	nn := it.n
	idxp := unsafe.Pointer(&idx[0])
	bp := unsafe.Pointer(unsafe.SliceData(b))
	p := pos + 1
	i := 0
	for {
		if p >= total {
			return 0, errAt(sj.CodeIncomplete, int64(nn))
		}
		c := directByteAt(bp, directIdxOffset(idxp, base, p))
		if c == ']' {
			break
		}
		if c == ',' {
			p++
			if p < total && directByteAt(bp, directIdxOffset(idxp, base, p)) == ']' {
				break
			}
		}
		if p >= total {
			return 0, errAt(sj.CodeIncomplete, int64(nn))
		}
		if i >= capCount {
			newCap := max(capCount*2, 4)
			growBase := unsafe.Pointer(nil)
			if ctx != nil {
				// Grow inside the shared backing arena of the call, not with
				// reflect.MakeSlice. The code carves each growth of each direct
				// struct slice of this element type from one chunked allocation.
				// A document with hundreds of slices that grow then costs a
				// handful of allocations. It does not cost one MakeSlice and its
				// slice-header boxes per growth.
				growBase = ctx.allocTypedBacking(elemPlan, newCap)
			}
			if growBase != nil {
				copyDirectSlicePrefix(sliceType, growBase, sliceBase, i, elemPlan)
				sliceBase = growBase
				capCount = newCap
			} else {
				oldHeader := decodeSliceHeader{data: sliceBase, length: i, capacity: capCount}
				oldOut := reflect.NewAt(sliceType, unsafe.Pointer(&oldHeader)).Elem()
				newOut := reflect.MakeSlice(sliceType, newCap, newCap)
				if i > 0 {
					reflect.Copy(newOut.Slice(0, i), oldOut)
				}
				sliceBase = newOut.UnsafePointer()
				capCount = newCap
			}
		}
		if directByteAt(bp, directIdxOffset(idxp, base, p)) == 'n' {
			p++
			i++
			continue
		}
		elemBase := unsafe.Add(sliceBase, uintptr(i)*totalSize)
		if !inlineDirect {
			next, err := decodeStructPtrAt(it, p, elemBase, elemPlan, ctx)
			if err != nil {
				setDecodeSliceHeaderPtr(hdr, sliceBase, i, i)
				return 0, err
			}
			p = next
			i++
			continue
		}
		if directByteAt(bp, directIdxOffset(idxp, base, p)) != '{' {
			return 0, sj.ErrorAt(sj.CodeIncorrectType, -1)
		}
		p++
		expectField := 0
		for {
			if p >= total {
				return 0, errAt(sj.CodeIncomplete, int64(nn))
			}
			cp := directByteAt(bp, directIdxOffset(idxp, base, p))
			if cp == '}' {
				p++
				break
			}
			if cp == ',' {
				p++
				if p < total {
					cp = directByteAt(bp, directIdxOffset(idxp, base, p))
					if cp == '}' {
						p++
						break
					}
				}
			}
			if p >= total || cp != '"' {
				return 0, errAt(sj.CodeSyntax, int64(it.at(p)))
			}
			keyPos := p
			valPos := p + 3
			if valPos >= total {
				return 0, errAt(sj.CodeIncomplete, int64(nn))
			}
			if directByteAt(bp, directIdxOffset(idxp, base, p+2)) != ':' {
				return 0, errAt(sj.CodeSyntax, int64(it.at(p)))
			}
			rawStart := directIdxOffset(idxp, base, keyPos) + 1
			field := -1
			if nfields <= 8 && rawStart+8 <= len(b) {
				ef := &fields[expectField]
				if ef.nameLen <= 8 && rawStart+ef.nameLen < nn && b[rawStart+ef.nameLen] == '"' {
					w := binary.LittleEndian.Uint64(
						b[rawStart:rawStart+8],
					) & lowByteMask[ef.nameLen]
					if ef.nameWord == w {
						field = expectField
					}
				}
			}
			if field < 0 {
				rawEnd := directIdxOffset(idxp, base, keyPos+1)
				keyLen := rawEnd - rawStart
				keyBytes := b[rawStart:rawEnd]
				if nfields <= 8 && keyLen <= 8 && rawStart+8 <= len(b) {
					w := binary.LittleEndian.Uint64(b[rawStart:rawStart+8]) & lowByteMask[keyLen]
					if ef := &fields[expectField]; ef.nameLen == keyLen && ef.nameWord == w {
						field = expectField
					} else {
						for fi := range fields {
							if fi != expectField && fields[fi].nameLen == keyLen &&
								fields[fi].nameWord == w {
								field = fi
								break
							}
						}
					}
				} else if nfields <= 8 {
					for fi := range fields {
						if equalStringBytes(fields[fi].name, keyBytes) {
							field = fi
							break
						}
					}
				} else if fi := elemPlan.lookupField(keyBytes); fi >= 0 {
					field = fi
				}
				rawKey := true
				if field < 0 && !it.noBackslash && hasBackslash(keyBytes) {
					var err error
					keyBytes, err = it.decodeStringBytesAt(keyPos)
					if err != nil {
						return 0, err
					}
					rawKey = false
					if nfields <= 8 {
						for fi := range fields {
							if equalStringBytes(fields[fi].name, keyBytes) {
								field = fi
								break
							}
						}
					} else if fi := elemPlan.lookupField(keyBytes); fi >= 0 {
						field = fi
					}
				}
				if field < 0 && rawKey && keyLen <= 8 && rawStart+8 <= len(b) {
					w := binary.LittleEndian.Uint64(b[rawStart:rawStart+8]) & lowByteMask[keyLen]
					if fw, ok := foldedKeyWord(w, keyLen); ok {
						field = elemPlan.lookupFoldedWord(fw, keyLen)
						rawKey = false
					}
				}
				if field < 0 && rawKey {
					field = elemPlan.lookupFolded(keyBytes)
				}
			}
			if field < 0 {
				next, err := it.skipValue(valPos)
				if err != nil {
					return 0, err
				}
				p = next
				continue
			}
			expectField = field + 1
			if expectField == nfields {
				expectField = 0
			}
			fp := &fields[field]
			valStart := directIdxOffset(idxp, base, valPos)
			c := directByteAt(bp, valStart)
			dst := unsafe.Add(elemBase, fp.offset)
			if c == 'n' {
				if !ctx.jsonNumbers {
					zeroDirectField(dst, fp)
				}
				p = valPos + 1
				continue
			}
			switch fp.kind {
			case reflect.Float64:
				if c == '-' || (c >= '0' && c <= '9') {
					if f, ok := parseFloatVal(b, valStart, nn); ok {
						*(*float64)(dst) = f
						p = valPos + 1
						continue
					}
				}
			case reflect.String:
				if c == '"' {
					if valPos+1 < total {
						closing := directIdxOffset(idxp, base, valPos+1)
						bodyStart := valStart + 1
						bodyLen := closing - bodyStart
						if bodyLen >= 0 && bodyLen <= 32 && bodyStart+bodyLen+8 <= len(b) {
							base := len(arena)
							if cap(arena)-base >= bodyLen+8 {
								bp := unsafe.Add(
									unsafe.Pointer(unsafe.SliceData(b)),
									uintptr(bodyStart),
								)
								ap := unsafe.Add(
									unsafe.Pointer(unsafe.SliceData(arena)),
									uintptr(base),
								)
								hasBs := false
								off := 0
								for ; off+8 <= bodyLen; off += 8 {
									w := number.LoadLittle64(unsafe.Add(bp, uintptr(off)))
									if scan.EqMaskBytes(w, '\\') != 0 {
										hasBs = true
										break
									}
									number.PutLittle64(unsafe.Add(ap, uintptr(off)), w)
								}
								if !hasBs && off < bodyLen {
									rem := bodyLen - off
									w := number.LoadLittle64(unsafe.Add(bp, uintptr(off)))
									if scan.EqMaskBytes(w&lowByteMask[rem], '\\') != 0 {
										hasBs = true
									} else {
										number.PutLittle64(unsafe.Add(ap, uintptr(off)), w)
									}
								}
								if !hasBs {
									arena = arena[:base+bodyLen]
									arena = it.fixUTF8Buf(arena, base)
									*(*string)(dst) = bytesToStringView(arena[base:])
									p = valPos + 2
									continue
								}
							}
						}
					}
					ctx.arena = arena
					s, err := ctx.stringAt(it, valPos)
					if err != nil {
						return 0, err
					}
					arena = ctx.arena
					*(*string)(dst) = s
					p = valPos + 2
					continue
				}
			case reflect.Bool:
				if c == 't' || c == 'f' {
					bv, next, err := it.boolAt(valPos)
					if err != nil {
						return 0, err
					}
					*(*bool)(dst) = bv
					p = next
					continue
				}
			case reflect.Int, reflect.Int8, reflect.Int16, reflect.Int32, reflect.Int64:
				if c == '-' || (c >= '0' && c <= '9') {
					if v, ok := parseInt64Fast(
						b,
						valStart,
						nn,
					); ok &&
						!overflowIntBits(v, fp.bits) {
						setDirectInt(dst, fp.bits, v)
						p = valPos + 1
						continue
					}
				}
			}
			next, err := decodeDirectFieldAt(it, valPos, elemBase, fp, ctx)
			if err != nil {
				setDecodeSliceHeaderPtr(hdr, sliceBase, i, i)
				return 0, err
			}
			p = next
		}
		i++
	}
	if needArena {
		ctx.arena = arena
	}
	setDecodeSliceHeaderPtr(hdr, sliceBase, i, capCount)
	return p + 1, nil
}
