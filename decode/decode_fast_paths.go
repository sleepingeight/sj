package decode

// Fast decoders for the built-in slice and map shapes that dominate real
// workloads. Each decoder writes typed storage directly. It does not route
// each element through reflect.Value or a map reflect.Value.SetMapIndex.

import (
	"encoding/json"
	"reflect"
	"strconv"
	"unsafe"

	"github.com/sleepingeight/sj"
)

// decodeEmptySliceBase gives zero-length decoded slices a non-nil data
// pointer. It matches the non-nil empty slices that the reflection path
// produces.
var decodeEmptySliceBase byte

var (
	typeSliceAny     = reflect.TypeFor[[]any]()
	typeSliceString  = reflect.TypeFor[[]string]()
	typeSliceBool    = reflect.TypeFor[[]bool]()
	typeSliceInt     = reflect.TypeFor[[]int]()
	typeSliceInt8    = reflect.TypeFor[[]int8]()
	typeSliceInt16   = reflect.TypeFor[[]int16]()
	typeSliceInt32   = reflect.TypeFor[[]int32]()
	typeSliceInt64   = reflect.TypeFor[[]int64]()
	typeSliceUint    = reflect.TypeFor[[]uint]()
	typeSliceUint8   = reflect.TypeFor[[]uint8]()
	typeSliceUint16  = reflect.TypeFor[[]uint16]()
	typeSliceUint32  = reflect.TypeFor[[]uint32]()
	typeSliceUint64  = reflect.TypeFor[[]uint64]()
	typeSliceFloat32 = reflect.TypeFor[[]float32]()
	typeSliceFloat64 = reflect.TypeFor[[]float64]()

	typeMapStringString = reflect.TypeFor[map[string]string]()
	typeMapInt64String  = reflect.TypeFor[map[int64]string]()
	typeMapUint64String = reflect.TypeFor[map[uint64]string]()
	typeMapUint64Uint64 = reflect.TypeFor[map[uint64][]uint64]()
)

// decodeTypedSliceAt decodes a slice of a built-in element type into a new
// typed backing allocation. It reports ok=false for any other slice type.
func decodeTypedSliceAt(
	it *iterator,
	pos int,
	typ reflect.Type,
	hdr *decodeSliceHeader,
	ctx *decodeContext,
) (int, bool, error) {
	switch typ {
	case typeSliceAny:
		next, err := decodeAnySliceAt(it, pos, hdr, ctx)
		return next, true, err
	case typeSliceString:
		next, err := decodeStringSliceAt(it, pos, hdr, ctx)
		return next, true, err
	case typeSliceInt:
		next, err := decodeSignedSliceAt[int](it, pos, hdr, ctx)
		return next, true, err
	case typeSliceInt8:
		next, err := decodeSignedSliceAt[int8](it, pos, hdr, ctx)
		return next, true, err
	case typeSliceInt16:
		next, err := decodeSignedSliceAt[int16](it, pos, hdr, ctx)
		return next, true, err
	case typeSliceInt32:
		next, err := decodeSignedSliceAt[int32](it, pos, hdr, ctx)
		return next, true, err
	case typeSliceInt64:
		next, err := decodeSignedSliceAt[int64](it, pos, hdr, ctx)
		return next, true, err
	case typeSliceUint:
		next, err := decodeUnsignedSliceAt[uint](it, pos, hdr, ctx)
		return next, true, err
	case typeSliceUint8:
		next, err := decodeUnsignedSliceAt[uint8](it, pos, hdr, ctx)
		return next, true, err
	case typeSliceUint16:
		next, err := decodeUnsignedSliceAt[uint16](it, pos, hdr, ctx)
		return next, true, err
	case typeSliceUint32:
		next, err := decodeUnsignedSliceAt[uint32](it, pos, hdr, ctx)
		return next, true, err
	case typeSliceUint64:
		next, err := decodeUnsignedSliceAt[uint64](it, pos, hdr, ctx)
		return next, true, err
	case typeSliceFloat64:
		next, err := decodeFloat64SliceAt(it, pos, hdr, ctx)
		return next, true, err
	case typeSliceFloat32:
		next, err := decodeFloat32SliceAt(it, pos, hdr, ctx)
		return next, true, err
	case typeSliceBool:
		next, err := decodeBoolSliceAt(it, pos, hdr, ctx)
		return next, true, err
	}
	return 0, false, nil
}

// decodeDirectStructSliceAt installs a decoded direct-struct slice into the
// slice header of the caller. Root positions keep the capacity estimate for
// the whole document and the specialized full-document decoders. Nested
// positions decode in one pass with a small initial capacity.
func decodeDirectStructSliceAt(
	it *iterator,
	pos int,
	sliceType reflect.Type,
	elemPlan *decodePlan,
	hdr *decodeSliceHeader,
	ctx *decodeContext,
) (int, error) {
	if it.byteAt(pos+1) == ']' {
		setDecodeSliceHeaderPtr(hdr, unsafe.Pointer(&decodeEmptySliceBase), 0, 0)
		return pos + 2, nil
	}
	capCount := 4
	if pos != 0 {
		// The syntax walk records the object-element count for each array
		// that starts with an object, so the decoder allocates one exact
		// backing for arrays of objects and never grows or copies it. A
		// position without a recorded count falls back to a bounded
		// structural-index walk.
		if n := it.arrayLenAt(pos); n > 0 {
			capCount = n
		} else if n, exact := it.countArrayHint(pos, 192); exact && n > 0 {
			capCount = n
		}
	}
	if pos == 0 {
		capCount = countDirectBraces(it.b[:it.n])
		if it.base == 0 && elemPlan.canonicalDirect {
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
		if elemPlan.allDirect && !elemPlan.hasDirectStr {
			if elemPlan.rawFloatFast && it.n > rawFloatMinInput {
				if decodeDirectFloatStructArrayRaw(it, sliceType, elemPlan, hdr) {
					return it.idxLen, nil
				}
			} else if decodeDirectStructArrayRaw(it, sliceType, elemPlan, hdr) {
				return it.idxLen, nil
			}
		}
	}
	return decodeDirectStructSliceGeneric(it, pos, sliceType, elemPlan, hdr, ctx, capCount)
}

func decodeSignedSliceAt[T ~int | ~int8 | ~int16 | ~int32 | ~int64](
	it *iterator,
	pos int,
	hdr *decodeSliceHeader,
	ctx *decodeContext,
) (int, error) {
	total := it.count()
	n := it.countArrayFast(pos)
	base := ctx.allocPointerFreeSlice(
		int(unsafe.Sizeof(T(0))),
		int(unsafe.Alignof(T(0))),
		n,
	)
	out := unsafe.Slice((*T)(base), n)
	bits := int(unsafe.Sizeof(T(0))) * 8
	p := pos + 1
	for i := range n {
		if it.byteAt(p) == 'n' {
			p++
			if p < total && it.byteAt(p) == ',' {
				p++
			}
			continue
		}
		v, next, err := it.int64At(p)
		if err != nil {
			return 0, err
		}
		if overflowIntBits(v, bits) {
			return 0, sj.ErrorAt(sj.CodeNumberOutOfRange, -1)
		}
		out[i] = T(v)
		p = next
		if p < total && it.byteAt(p) == ',' {
			p++
		}
	}
	if p >= total || it.byteAt(p) != ']' {
		return 0, errAt(sj.CodeSyntax, int64(it.at(p)))
	}
	setDecodeSliceHeaderPtr(hdr, base, n, n)
	return p + 1, nil
}

func decodeUnsignedSliceAt[T ~uint | ~uint8 | ~uint16 | ~uint32 | ~uint64](
	it *iterator,
	pos int,
	hdr *decodeSliceHeader,
	ctx *decodeContext,
) (int, error) {
	total := it.count()
	n := it.countArrayFast(pos)
	base := ctx.allocPointerFreeSlice(
		int(unsafe.Sizeof(T(0))),
		int(unsafe.Alignof(T(0))),
		n,
	)
	out := unsafe.Slice((*T)(base), n)
	bits := int(unsafe.Sizeof(T(0))) * 8
	p := pos + 1
	for i := range n {
		if it.byteAt(p) == 'n' {
			p++
			if p < total && it.byteAt(p) == ',' {
				p++
			}
			continue
		}
		v, next, err := it.uint64At(p)
		if err != nil {
			return 0, err
		}
		if overflowUintBits(v, bits) {
			return 0, sj.ErrorAt(sj.CodeNumberOutOfRange, -1)
		}
		out[i] = T(v)
		p = next
		if p < total && it.byteAt(p) == ',' {
			p++
		}
	}
	if p >= total || it.byteAt(p) != ']' {
		return 0, errAt(sj.CodeSyntax, int64(it.at(p)))
	}
	setDecodeSliceHeaderPtr(hdr, base, n, n)
	return p + 1, nil
}

func decodeFloat64SliceAt(
	it *iterator,
	pos int,
	hdr *decodeSliceHeader,
	ctx *decodeContext,
) (int, error) {
	total := it.count()
	n := it.countArrayFast(pos)
	base := ctx.allocPointerFreeSlice(8, 8, n)
	out := unsafe.Slice((*float64)(base), n)
	p := pos + 1
	for i := range n {
		if it.byteAt(p) == 'n' {
			p++
			if p < total && it.byteAt(p) == ',' {
				p++
			}
			continue
		}
		f, next, err := it.float64At(p)
		if err != nil {
			return 0, err
		}
		out[i] = f
		p = next
		if p < total && it.byteAt(p) == ',' {
			p++
		}
	}
	if p >= total || it.byteAt(p) != ']' {
		return 0, errAt(sj.CodeSyntax, int64(it.at(p)))
	}
	setDecodeSliceHeaderPtr(hdr, base, n, n)
	return p + 1, nil
}

func decodeFloat32SliceAt(
	it *iterator,
	pos int,
	hdr *decodeSliceHeader,
	ctx *decodeContext,
) (int, error) {
	total := it.count()
	n := it.countArrayFast(pos)
	base := ctx.allocPointerFreeSlice(4, 4, n)
	out := unsafe.Slice((*float32)(base), n)
	p := pos + 1
	for i := range n {
		if it.byteAt(p) == 'n' {
			p++
			if p < total && it.byteAt(p) == ',' {
				p++
			}
			continue
		}
		f, next, err := it.float64At(p)
		if err != nil {
			return 0, err
		}
		if f != 0 && (f > 3.4028234663852886e38 || f < -3.4028234663852886e38) {
			return 0, sj.ErrorAt(sj.CodeNumberOutOfRange, -1)
		}
		out[i] = float32(f)
		p = next
		if p < total && it.byteAt(p) == ',' {
			p++
		}
	}
	if p >= total || it.byteAt(p) != ']' {
		return 0, errAt(sj.CodeSyntax, int64(it.at(p)))
	}
	setDecodeSliceHeaderPtr(hdr, base, n, n)
	return p + 1, nil
}

func decodeBoolSliceAt(
	it *iterator,
	pos int,
	hdr *decodeSliceHeader,
	ctx *decodeContext,
) (int, error) {
	total := it.count()
	n := it.countArrayFast(pos)
	base := ctx.allocPointerFreeSlice(1, 1, n)
	out := unsafe.Slice((*bool)(base), n)
	p := pos + 1
	for i := range n {
		if it.byteAt(p) == 'n' {
			p++
			if p < total && it.byteAt(p) == ',' {
				p++
			}
			continue
		}
		v, next, err := it.boolAt(p)
		if err != nil {
			return 0, err
		}
		out[i] = v
		p = next
		if p < total && it.byteAt(p) == ',' {
			p++
		}
	}
	if p >= total || it.byteAt(p) != ']' {
		return 0, errAt(sj.CodeSyntax, int64(it.at(p)))
	}
	setDecodeSliceHeaderPtr(hdr, base, n, n)
	return p + 1, nil
}

func decodeStringSliceAt(
	it *iterator,
	pos int,
	hdr *decodeSliceHeader,
	ctx *decodeContext,
) (int, error) {
	total := it.count()
	n := it.countArrayFast(pos)
	out := make([]string, n)
	p := pos + 1
	for i := range n {
		if it.byteAt(p) == 'n' {
			p++
			if p < total && it.byteAt(p) == ',' {
				p++
			}
			continue
		}
		s, err := ctx.stringAt(it, p)
		if err != nil {
			return 0, err
		}
		out[i] = s
		p += 2
		if p < total && it.byteAt(p) == ',' {
			p++
		}
	}
	if p >= total || it.byteAt(p) != ']' {
		return 0, errAt(sj.CodeSyntax, int64(it.at(p)))
	}
	setDecodeSliceHeaderPtr(hdr, unsafe.Pointer(unsafe.SliceData(out)), n, n)
	return p + 1, nil
}

func decodeAnySliceAt(
	it *iterator,
	pos int,
	hdr *decodeSliceHeader,
	ctx *decodeContext,
) (int, error) {
	total := it.count()
	p := pos + 1
	if p >= total {
		return 0, errAt(sj.CodeIncomplete, int64(it.n))
	}
	if it.byteAt(p) == ']' {
		setDecodeSliceHeaderPtr(hdr, unsafe.Pointer(&decodeEmptySliceBase), 0, 0)
		return p + 1, nil
	}
	n := it.arrayLenAt(pos)
	if n <= 0 {
		n = 4
		if c, flat := it.countFlatArrayFast(pos); flat && c > n {
			n = c
		}
	}
	out := make([]any, 0, n)
	for {
		g, next, err := decodeGenericAt(it, p, ctx.jsonNumbers, ctx)
		if err != nil {
			return 0, err
		}
		out = append(out, g)
		p = next
		if p >= total {
			return 0, errAt(sj.CodeIncomplete, int64(it.n))
		}
		if it.byteAt(p) == ']' {
			setDecodeSliceHeaderPtr(
				hdr,
				unsafe.Pointer(unsafe.SliceData(out)),
				len(out),
				len(out),
			)
			return p + 1, nil
		}
		p++
		if p >= total {
			return 0, errAt(sj.CodeIncomplete, int64(it.n))
		}
	}
}

// decodeUint64SliceValue decodes an array token directly into a []uint64
// value for map elements.
func decodeUint64SliceValue(it *iterator, pos int, ctx *decodeContext) ([]uint64, int, error) {
	total := it.count()
	n := it.countArrayFast(pos)
	base := ctx.allocPointerFreeSlice(8, 8, n)
	out := unsafe.Slice((*uint64)(base), n)
	p := pos + 1
	for i := range n {
		if it.byteAt(p) == 'n' {
			p++
			if p < total && it.byteAt(p) == ',' {
				p++
			}
			continue
		}
		v, next, err := it.uint64At(p)
		if err != nil {
			return nil, 0, err
		}
		out[i] = v
		p = next
		if p < total && it.byteAt(p) == ',' {
			p++
		}
	}
	if p >= total || it.byteAt(p) != ']' {
		return nil, 0, errAt(sj.CodeSyntax, int64(it.at(p)))
	}
	return out, p + 1, nil
}

func parseMapInt64Key(kb []byte) (int64, error) {
	if len(kb) > 0 {
		if v, _, ok := parseInt64EndFast(kb, 0, len(kb)); ok {
			return v, nil
		}
	}
	v, err := strconv.ParseInt(bytesToStringView(kb), 10, 64)
	if err != nil {
		return 0, numberKeyError(err)
	}
	return v, nil
}

func parseMapUint64Key(kb []byte) (uint64, error) {
	if len(kb) > 0 {
		if v, _, ok := parseUint64EndFast(kb, 0, len(kb)); ok {
			return v, nil
		}
	}
	v, err := strconv.ParseUint(bytesToStringView(kb), 10, 64)
	if err != nil {
		return 0, numberKeyError(err)
	}
	return v, nil
}

// mapKeyBytesAt returns the unescaped member-name bytes at index pos. The
// result may alias the document or the iterator scratch buffer.
func mapKeyBytesAt(it *iterator, pos int) ([]byte, error) {
	start := it.at(pos) + 1
	end := it.at(pos + 1)
	kb := it.b[start:end]
	if !it.noBackslash && hasBackslash(kb) {
		return it.decodeStringBytesAt(pos)
	}
	return kb, nil
}

// decodeTypedMapAt decodes maps whose key and value types have direct
// decoders. It reports ok=false for any other map type.
func decodeTypedMapAt(
	it *iterator,
	pos int,
	typ reflect.Type,
	dst unsafe.Pointer,
	ctx *decodeContext,
) (int, bool, error) {
	switch typ {
	case typeMapStringString:
		next, err := decodeMapStringStringAt(it, pos, dst, ctx)
		return next, true, err
	case typeMapInt64String:
		next, err := decodeMapInt64StringAt(it, pos, dst, ctx)
		return next, true, err
	case typeMapUint64String:
		next, err := decodeMapUint64StringAt(it, pos, dst, ctx)
		return next, true, err
	case typeMapUint64Uint64:
		next, err := decodeMapUint64Uint64At(it, pos, dst, ctx)
		return next, true, err
	}
	return 0, false, nil
}

func decodeMapStringStringAt(
	it *iterator,
	pos int,
	dst unsafe.Pointer,
	ctx *decodeContext,
) (int, error) {
	total := it.count()
	p := pos + 1
	if p >= total {
		return 0, errAt(sj.CodeIncomplete, int64(it.n))
	}
	if it.byteAt(p) == '}' {
		setMapHeader[map[string]string](dst, map[string]string{})
		return p + 1, nil
	}
	n := it.objectLenAt(pos)
	if n == 0 {
		n = it.countFlatObjectHint(pos)
	}
	n = max(n, 4)
	out := make(map[string]string, n)
	for {
		key, err := ctx.stringAt(it, p)
		if err != nil {
			setMapHeader[map[string]string](dst, out)
			return 0, err
		}
		vp := p + 3
		if vp >= total {
			return 0, errAt(sj.CodeIncomplete, int64(it.n))
		}
		var next int
		if it.byteAt(vp) == 'n' {
			next = vp + 1
		} else {
			s, err := ctx.stringAt(it, vp)
			if err != nil {
				setMapHeader[map[string]string](dst, out)
				return 0, err
			}
			out[key] = s
			next = vp + 2
			p = next
			if p >= total {
				return 0, errAt(sj.CodeIncomplete, int64(it.n))
			}
			if it.byteAt(p) == '}' {
				setMapHeader[map[string]string](dst, out)
				return p + 1, nil
			}
			p++
			continue
		}
		out[key] = ""
		p = next
		if p >= total {
			return 0, errAt(sj.CodeIncomplete, int64(it.n))
		}
		if it.byteAt(p) == '}' {
			setMapHeader[map[string]string](dst, out)
			return p + 1, nil
		}
		p++
	}
}

func decodeMapInt64StringAt(
	it *iterator,
	pos int,
	dst unsafe.Pointer,
	ctx *decodeContext,
) (int, error) {
	total := it.count()
	p := pos + 1
	if p >= total {
		return 0, errAt(sj.CodeIncomplete, int64(it.n))
	}
	if it.byteAt(p) == '}' {
		setMapHeader[map[int64]string](dst, map[int64]string{})
		return p + 1, nil
	}
	n := it.objectLenAt(pos)
	if n == 0 {
		n = it.countFlatObjectHint(pos)
	}
	n = max(n, 4)
	out := make(map[int64]string, n)
	for {
		kb, err := mapKeyBytesAt(it, p)
		if err != nil {
			setMapHeader[map[int64]string](dst, out)
			return 0, err
		}
		key, err := parseMapInt64Key(kb)
		if err != nil {
			setMapHeader[map[int64]string](dst, out)
			return 0, err
		}
		vp := p + 3
		if vp >= total {
			return 0, errAt(sj.CodeIncomplete, int64(it.n))
		}
		var val string
		var next int
		if it.byteAt(vp) == 'n' {
			next = vp + 1
		} else {
			val, err = ctx.stringAt(it, vp)
			if err != nil {
				setMapHeader[map[int64]string](dst, out)
				return 0, err
			}
			next = vp + 2
		}
		out[key] = val
		p = next
		if p >= total {
			return 0, errAt(sj.CodeIncomplete, int64(it.n))
		}
		if it.byteAt(p) == '}' {
			setMapHeader[map[int64]string](dst, out)
			return p + 1, nil
		}
		p++
	}
}

func decodeMapUint64StringAt(
	it *iterator,
	pos int,
	dst unsafe.Pointer,
	ctx *decodeContext,
) (int, error) {
	total := it.count()
	p := pos + 1
	if p >= total {
		return 0, errAt(sj.CodeIncomplete, int64(it.n))
	}
	if it.byteAt(p) == '}' {
		setMapHeader[map[uint64]string](dst, map[uint64]string{})
		return p + 1, nil
	}
	n := it.objectLenAt(pos)
	if n == 0 {
		n = it.countFlatObjectHint(pos)
	}
	n = max(n, 4)
	out := make(map[uint64]string, n)
	for {
		kb, err := mapKeyBytesAt(it, p)
		if err != nil {
			setMapHeader[map[uint64]string](dst, out)
			return 0, err
		}
		key, err := parseMapUint64Key(kb)
		if err != nil {
			setMapHeader[map[uint64]string](dst, out)
			return 0, err
		}
		vp := p + 3
		if vp >= total {
			return 0, errAt(sj.CodeIncomplete, int64(it.n))
		}
		var val string
		var next int
		if it.byteAt(vp) == 'n' {
			next = vp + 1
		} else {
			val, err = ctx.stringAt(it, vp)
			if err != nil {
				setMapHeader[map[uint64]string](dst, out)
				return 0, err
			}
			next = vp + 2
		}
		out[key] = val
		p = next
		if p >= total {
			return 0, errAt(sj.CodeIncomplete, int64(it.n))
		}
		if it.byteAt(p) == '}' {
			setMapHeader[map[uint64]string](dst, out)
			return p + 1, nil
		}
		p++
	}
}

func decodeMapUint64Uint64At(
	it *iterator,
	pos int,
	dst unsafe.Pointer,
	ctx *decodeContext,
) (int, error) {
	total := it.count()
	p := pos + 1
	if p >= total {
		return 0, errAt(sj.CodeIncomplete, int64(it.n))
	}
	if it.byteAt(p) == '}' {
		setMapHeader[map[uint64][]uint64](dst, map[uint64][]uint64{})
		return p + 1, nil
	}
	out := make(map[uint64][]uint64, 4)
	for {
		kb, err := mapKeyBytesAt(it, p)
		if err != nil {
			setMapHeader[map[uint64][]uint64](dst, out)
			return 0, err
		}
		key, err := parseMapUint64Key(kb)
		if err != nil {
			setMapHeader[map[uint64][]uint64](dst, out)
			return 0, err
		}
		vp := p + 3
		if vp >= total {
			return 0, errAt(sj.CodeIncomplete, int64(it.n))
		}
		var val []uint64
		var next int
		if it.byteAt(vp) == 'n' {
			next = vp + 1
		} else {
			val, next, err = decodeUint64SliceValue(it, vp, ctx)
			if err != nil {
				setMapHeader[map[uint64][]uint64](dst, out)
				return 0, err
			}
		}
		out[key] = val
		p = next
		if p >= total {
			return 0, errAt(sj.CodeIncomplete, int64(it.n))
		}
		if it.byteAt(p) == '}' {
			setMapHeader[map[uint64][]uint64](dst, out)
			return p + 1, nil
		}
		p++
	}
}

func setMapHeader[M any](dst unsafe.Pointer, m M) {
	*(*M)(dst) = m
}

// decodeRootRawHook handles root targets that consume the raw JSON token
// directly, such as RawMessage, RawString, and json.Unmarshaler hooks. The
// caller already validated the whole document. The code therefore slices the
// token from src at the validated end bound and does not scan the root
// container again.
func decodeRootRawHook(v jsonValue, out any, src []byte, rootEnd int) (bool, error) {
	if len(src) == 0 || rootEnd <= 0 || rootEnd > len(src) {
		return false, nil
	}
	off := v.it.at(0)
	if off < 0 || off >= rootEnd {
		return false, nil
	}
	switch p := out.(type) {
	case *RawMessage:
		if p == nil {
			return false, nil
		}
		*p = append([]byte(nil), src[off:rootEnd]...)
		return true, nil
	case *RawString:
		if p == nil || src[off] != '"' {
			return false, nil
		}
		*p = append([]byte(nil), src[off:rootEnd]...)
		return true, nil
	}
	if u, ok := out.(json.Unmarshaler); ok {
		rv := reflect.ValueOf(out)
		if rv.Kind() != reflect.Pointer || rv.IsNil() {
			return false, nil
		}
		return true, u.UnmarshalJSON(src[off:rootEnd:rootEnd])
	}
	return false, nil
}
