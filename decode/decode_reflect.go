package decode

import (
	"encoding/binary"
	"encoding/json"
	"fmt"
	"reflect"
	"slices"
	"unsafe"

	"github.com/sleepingeight/sj"

	"github.com/sleepingeight/sj/internal/scan"
)

func hasBackslash(b []byte) bool {
	return slices.Contains(b, byte('\\'))
}

func overflowIntBits(n int64, bits int) bool {
	if bits >= 64 {
		return false
	}
	limit := int64(1) << (bits - 1)
	return n < -limit || n > limit-1
}

func overflowUintBits(n uint64, bits int) bool {
	if bits >= 64 {
		return false
	}
	return n >= uint64(1)<<bits
}

// hookRaw returns the bytes that a json.Unmarshaler hook must receive for
// the raw token. Under UnmarshalJSON, src belongs to the caller. The hook
// therefore gets the corresponding caller-owned slice, exactly as in
// encoding/json. Other entry points keep borrowing the document buffer.
func (c *decodeContext) hookRaw(it *iterator, raw []byte) []byte {
	if c.src == nil || len(raw) == 0 || len(it.b) == 0 {
		if c.copyRaw {
			return append([]byte(nil), raw...)
		}
		return raw
	}
	base := uintptr(unsafe.Pointer(unsafe.SliceData(it.b)))
	p := uintptr(unsafe.Pointer(unsafe.SliceData(raw)))
	if p < base {
		return append([]byte(nil), raw...)
	}
	off := p - base
	n := uintptr(len(raw))
	if off+n > uintptr(len(c.src)) {
		return append([]byte(nil), raw...)
	}
	return c.src[off : off+n : off+n]
}

// decodeValueAt decodes the value at index pos into rv and returns the index
// position just past the value. The traversal visits each structural index
// once and needs no separate skip pass for container elements.
func decodeValueAt(it *iterator, pos int, rv reflect.Value, ctx *decodeContext) (int, error) {
	it.pos = pos
	plan := ctx.plan(rv.Type())
	if plan.custom && rv.CanAddr() {
		if u, ok := reflect.TypeAssert[json.Unmarshaler](rv.Addr()); ok {
			if ctx.strict {
				if err := validateSkippedTokens(it, pos); err != nil {
					return 0, err
				}
			}
			raw, err := (jsonValue{it: it, start: pos, depth: ctx.depth}).RawJSON()
			if err != nil {
				return 0, err
			}
			raw = ctx.hookRaw(it, raw)
			if err := u.UnmarshalJSON(raw); err != nil {
				return 0, err
			}
			return it.skipValue(pos)
		}
	}
	if plan.isRawString {
		if ctx.strict {
			if err := validateSkippedTokens(it, pos); err != nil {
				return 0, err
			}
		}
		raw, err := (jsonValue{it: it, start: pos, depth: ctx.depth}).Raw()
		if err != nil {
			return 0, err
		}
		if ctx.copyRaw {
			rv.SetBytes(append([]byte(nil), raw...))
		} else {
			rv.SetBytes([]byte(raw))
		}
		return it.skipValue(pos)
	}
	if plan.isRawMessage {
		if ctx.strict {
			if err := validateSkippedTokens(it, pos); err != nil {
				return 0, err
			}
		}
		raw, err := (jsonValue{it: it, start: pos, depth: ctx.depth}).RawJSON()
		if err != nil {
			return 0, err
		}
		if ctx.copyRaw {
			raw = append([]byte(nil), raw...)
		}
		rv.SetBytes(raw)
		return it.skipValue(pos)
	}
	t, err := it.valueTypeAt(pos)
	if err != nil {
		return 0, err
	}
	if t == jsonTypeNull {
		if !ctx.jsonNumbers {
			rv.SetZero()
			return pos + 1, nil
		}
		// For scalar, struct, and array targets, null is a no-op in
		// encoding/json. It clears only nil-able kinds. An interface that holds
		// a non-nil pointer to a pointer keeps the outer pointer and clears the
		// inner pointer. It does not clear the interface.
		switch rv.Kind() {
		case reflect.Interface:
			if !rv.IsNil() {
				if e := rv.Elem(); e.Kind() == reflect.Pointer && !e.IsNil() &&
					e.Elem().Kind() == reflect.Pointer {
					e.Elem().SetZero()
					return pos + 1, nil
				}
			}
			rv.SetZero()
		case reflect.Pointer, reflect.Map, reflect.Slice, reflect.UnsafePointer:
			rv.SetZero()
		}
		return pos + 1, nil
	}
	if plan.isNumber {
		return decodeJSONNumberAt(it, pos, rv, ctx)
	}
	switch plan.kind {
	case reflect.Pointer:
		// A non-nil pointer decodes into its existing target. The indirect rule
		// of encoding/json keeps the pointer and its aliases.
		if !rv.IsNil() {
			return decodeValueAt(it, pos, rv.Elem(), ctx)
		}
		elemType := rv.Type().Elem()
		elemPlan := ctx.plan(elemType)
		if ptr := ctx.allocTypedBacking(elemPlan, 1); ptr != nil {
			next, err := decodeValueAt(it, pos, reflect.NewAt(elemType, ptr).Elem(), ctx)
			if err != nil {
				return 0, err
			}
			*(*unsafe.Pointer)(rv.Addr().UnsafePointer()) = ptr
			return next, nil
		}
		pv := reflect.New(elemType)
		next, err := decodeValueAt(it, pos, pv.Elem(), ctx)
		if err != nil {
			return 0, err
		}
		*(*unsafe.Pointer)(rv.Addr().UnsafePointer()) = pv.UnsafePointer()
		return next, nil
	case reflect.Interface:
		// A non-nil interface that holds a non-nil pointer decodes into the
		// pointed-to value in place, as the indirect rule of encoding/json
		// does.
		if !rv.IsNil() {
			if e := rv.Elem(); e.Kind() == reflect.Pointer && !e.IsNil() {
				return decodeValueAt(it, pos, e.Elem(), ctx)
			}
		}
		if rv.Type().NumMethod() == 0 {
			g, next, err := decodeGenericAt(it, pos, ctx.jsonNumbers, ctx)
			if err != nil {
				return 0, err
			}
			if g == nil {
				*(*any)(rv.Addr().UnsafePointer()) = nil
			} else {
				*(*any)(rv.Addr().UnsafePointer()) = g
			}
			return next, nil
		}
		// encoding/json clears a non-empty interface that holds no non-nil
		// pointer and nothing else. It reports that the value cannot be assigned
		// to the interface.
		rv.SetZero()
		return 0, sj.ErrorAt(sj.CodeIncorrectType, -1)
	case reflect.String:
		s, err := ctx.stringAt(it, pos)
		if err != nil {
			return 0, err
		}
		rv.SetString(s)
		return pos + 2, nil
	case reflect.Bool:
		b, next, err := it.boolAt(pos)
		if err != nil {
			return 0, err
		}
		rv.SetBool(b)
		return next, nil
	case reflect.Int, reflect.Int8, reflect.Int16, reflect.Int32, reflect.Int64:
		n, next, err := it.int64At(pos)
		if err != nil {
			return 0, err
		}
		if rv.OverflowInt(n) {
			return 0, sj.ErrorAt(sj.CodeNumberOutOfRange, -1)
		}
		rv.SetInt(n)
		return next, nil
	case reflect.Uint,
		reflect.Uint8,
		reflect.Uint16,
		reflect.Uint32,
		reflect.Uint64,
		reflect.Uintptr:
		n, next, err := it.uint64At(pos)
		if err != nil {
			return 0, err
		}
		if rv.OverflowUint(n) {
			return 0, sj.ErrorAt(sj.CodeNumberOutOfRange, -1)
		}
		rv.SetUint(n)
		return next, nil
	case reflect.Float32, reflect.Float64:
		f, next, err := it.float64At(pos)
		if err != nil {
			return 0, err
		}
		if rv.OverflowFloat(f) {
			return 0, sj.ErrorAt(sj.CodeNumberOutOfRange, -1)
		}
		rv.SetFloat(f)
		return next, nil
	case reflect.Slice:
		if rv.Type().Elem().Kind() == reflect.Uint8 {
			return decodeByteSliceAt(it, pos, rv, ctx)
		}
		ctx.depth++
		next, err := decodeSliceAt(it, pos, rv, ctx)
		ctx.depth--
		return next, err
	case reflect.Map:
		if mapKeyKindOf(rv.Type().Key()) == mapKeyNone {
			return 0, sj.ErrorAt(sj.CodeIncorrectType, -1)
		}
		ctx.depth++
		next, err := decodeMapAt(it, pos, rv, ctx)
		ctx.depth--
		return next, err
	case reflect.Array:
		ctx.depth++
		next, err := decodeArrayAt(it, pos, rv, ctx)
		ctx.depth--
		return next, err
	case reflect.Struct:
		return decodeStructAt(it, pos, rv, ctx)
	}
	return 0, sj.ErrorAt(sj.CodeIncorrectType, -1)
}

// decodeArrayAt decodes a Go fixed array as encoding/json does. It decodes up
// to Len elements, discards extra JSON elements, and sets to zero any Go
// elements past the end of the JSON array.
func decodeArrayAt(it *iterator, pos int, rv reflect.Value, ctx *decodeContext) (int, error) {
	if pos >= it.count() || it.byteAt(pos) != '[' {
		return 0, sj.ErrorAt(sj.CodeIncorrectType, -1)
	}
	if pos+1 >= it.count() {
		return 0, errAt(sj.CodeIncomplete, int64(it.n))
	}
	n := rv.Len()
	p := pos + 1
	i := 0
	for {
		ok, err := arrayNextValuePos(it, &p)
		if err != nil {
			return 0, err
		}
		if !ok {
			break
		}
		var next int
		if i < n {
			next, err = decodeValueAt(it, p, rv.Index(i), ctx)
		} else {
			if ctx.strict {
				if err = validateSkippedTokens(it, p); err != nil {
					return 0, err
				}
			}
			next, err = it.skipValue(p)
		}
		if err != nil {
			return 0, err
		}
		p = next
		i++
	}
	for j := i; j < n; j++ {
		rv.Index(j).SetZero()
	}
	return p + 1, nil
}

func arrayNextValuePos(it *iterator, p *int) (bool, error) {
	count := it.count()
	if *p >= count {
		return false, errAt(sj.CodeIncomplete, int64(it.n))
	}
	if it.byteAt(*p) == ']' {
		return false, nil
	}
	if it.byteAt(*p) == ',' {
		*p++
		if *p < count && it.byteAt(*p) == ']' {
			return false, nil
		}
	}
	if *p >= count {
		return false, errAt(sj.CodeIncomplete, int64(it.n))
	}
	return true, nil
}

func decodeSliceAt(it *iterator, pos int, rv reflect.Value, ctx *decodeContext) (int, error) {
	if pos >= it.count() || it.byteAt(pos) != '[' {
		return 0, sj.ErrorAt(sj.CodeIncorrectType, -1)
	}
	if pos+1 >= it.count() {
		return 0, errAt(sj.CodeIncomplete, int64(it.n))
	}
	// UnmarshalJSON follows encoding/json container semantics. It resets the
	// slice target and truncates it to the decoded element count. From keeps
	// the behavior that appends into the existing slice.
	stdJSON := ctx.jsonNumbers
	elemType := rv.Type().Elem()
	elemPlan := ctx.plan(elemType)
	directStruct := elemPlan.kind == reflect.Struct && !elemPlan.custom && !elemPlan.isRawString &&
		!elemPlan.isRawMessage
	fresh := rv.Cap() == 0 && rv.Len() == 0
	if directStruct && (!stdJSON || fresh) {
		sliceType := rv.Type()
		hdr := (*decodeSliceHeader)(rv.Addr().UnsafePointer())
		next, err := decodeDirectStructSliceAt(it, pos, sliceType, elemPlan, hdr, ctx)
		if err != nil {
			return 0, err
		}
		return next, nil
	}
	if elemType.Kind() == reflect.Pointer && (!stdJSON || fresh) {
		ptrPlan := ctx.plan(elemType.Elem())
		if ptrPlan.kind == reflect.Struct && !ptrPlan.custom && !ptrPlan.isRawString &&
			!ptrPlan.isRawMessage {
			next, err := decodePointerStructSliceAt(it, pos, rv, ptrPlan, ctx)
			if err != nil {
				return 0, err
			}
			return next, nil
		}
	}
	if rv.Len() == 0 && (!stdJSON || fresh) {
		if nestedFloatSliceType(rv.Type()) {
			hdr := (*decodeSliceHeader)(rv.Addr().UnsafePointer())
			next, err := decodeNestedFloatSliceAt(it, pos, rv.Type(), hdr, ctx)
			if err != nil {
				return 0, err
			}
			return next, nil
		}
		if next, ok, err := decodeTypedSliceAt(
			it, pos, rv.Type(), (*decodeSliceHeader)(rv.Addr().UnsafePointer()), ctx,
		); ok {
			return next, err
		}
	}
	count, err := it.countArrayAt(pos)
	if err != nil {
		return 0, err
	}
	if count == 0 && pos+1 < it.count() && it.byteAt(pos+1) == ']' {
		// An empty array yields a non-nil empty slice. Setting the header
		// directly avoids the allocation that reflect.MakeSlice of a
		// zero-length slice makes.
		setDecodeSliceHeader(rv, unsafe.Pointer(&decodeEmptySliceBase), 0, 0)
		return pos + 2, nil
	}
	if stdJSON {
		// encoding/json resets the length and reuses the existing backing when
		// it has sufficient capacity. Existing elements are overwritten in
		// place. If capacity is not sufficient, the backing grows. The result
		// then truncates to the decoded count. An empty array always yields a
		// non-nil empty slice.
		oldLen := rv.Len()
		out := rv
		switch {
		case count == 0:
			out = reflect.MakeSlice(rv.Type(), 0, 0)
		case count <= rv.Cap():
			out = rv.Slice(0, count)
			for i := oldLen; i < count; i++ {
				out.Index(i).SetZero()
			}
		default:
			out = reflect.MakeSlice(rv.Type(), count, max(count, 2*rv.Cap()))
			reflect.Copy(out, rv)
		}
		p := pos + 1
		i := 0
		for {
			ok, err := arrayNextValuePos(it, &p)
			if err != nil {
				rv.Set(out.Slice(0, i))
				return 0, err
			}
			if !ok {
				break
			}
			if i >= count {
				rv.Set(out.Slice(0, i))
				return 0, errAt(sj.CodeSyntax, int64(it.at(p)))
			}
			next, err := decodeValueAt(it, p, out.Index(i), ctx)
			if err != nil {
				rv.Set(out.Slice(0, i))
				return 0, err
			}
			p = next
			i++
		}
		if i != count {
			rv.Set(out.Slice(0, i))
			return 0, errAt(sj.CodeSyntax, int64(it.at(p)))
		}
		rv.Set(out.Slice(0, count))
		return p + 1, nil
	}
	// The decode keeps the existing container. Elements append to a non-empty
	// slice, and elements decoded before an error stay there.
	oldLen := rv.Len()
	need := oldLen + count
	if oldLen == 0 && rv.Cap() == 0 && need > 0 && elemPlan.noPointers && elemPlan.size > 0 {
		// Pointer-free element backings come from the per-call byte pool. This
		// avoids one heap allocation per slice. The code installs the slice
		// header directly and shrinks it back to the decoded length on error.
		base := ctx.allocPointerFreeSlice(int(elemPlan.size), int(elemPlan.align), need)
		setDecodeSliceHeader(rv, base, need, need)
		p := pos + 1
		i := 0
		for {
			ok, err := arrayNextValuePos(it, &p)
			if err != nil {
				setDecodeSliceHeader(rv, base, i, need)
				return 0, err
			}
			if !ok {
				break
			}
			if i >= count {
				setDecodeSliceHeader(rv, base, i, need)
				return 0, errAt(sj.CodeSyntax, int64(it.at(p)))
			}
			next, err := decodeValueAt(it, p, rv.Index(i), ctx)
			if err != nil {
				setDecodeSliceHeader(rv, base, i, need)
				return 0, err
			}
			p = next
			i++
		}
		if i != count {
			setDecodeSliceHeader(rv, base, i, need)
			return 0, errAt(sj.CodeSyntax, int64(it.at(p)))
		}
		setDecodeSliceHeader(rv, base, i, need)
		return p + 1, nil
	}
	out := rv
	switch {
	case need == 0:
		out = reflect.MakeSlice(rv.Type(), 0, 0)
	case need <= rv.Cap():
		out = rv.Slice(0, need)
	default:
		out = reflect.MakeSlice(rv.Type(), need, max(need, 2*rv.Cap()))
		reflect.Copy(out, rv)
	}
	p := pos + 1
	i := 0
	for {
		ok, err := arrayNextValuePos(it, &p)
		if err != nil {
			rv.Set(out.Slice(0, oldLen+i))
			return 0, err
		}
		if !ok {
			break
		}
		if i >= count {
			rv.Set(out.Slice(0, oldLen+i))
			return 0, errAt(sj.CodeSyntax, int64(it.at(p)))
		}
		next, err := decodeValueAt(it, p, out.Index(oldLen+i), ctx)
		if err != nil {
			rv.Set(out.Slice(0, oldLen+i))
			return 0, err
		}
		p = next
		i++
	}
	if i != count {
		rv.Set(out.Slice(0, oldLen+i))
		return 0, errAt(sj.CodeSyntax, int64(it.at(p)))
	}
	rv.Set(out)
	return p + 1, nil
}

// decodePointerStructSliceAt decodes a JSON array into a slice of pointers to
// structs. The element values come from the per-call typed arena, so one
// chunk allocation backs many elements of one type and every pointer
// references a distinct struct. The interior pointers keep the chunk
// reachable after the call, so the elements stay valid.
func decodePointerStructSliceAt(
	it *iterator,
	pos int,
	rv reflect.Value,
	elemPlan *decodePlan,
	ctx *decodeContext,
) (int, error) {
	count, err := it.countArrayAt(pos)
	if err != nil {
		return 0, err
	}
	if count == 0 {
		// An empty array yields a non-nil empty slice without an allocation.
		if pos+1 < it.count() && it.byteAt(pos+1) == ']' {
			setDecodeSliceHeader(rv, unsafe.Pointer(&decodeEmptySliceBase), 0, 0)
			return pos + 2, nil
		}
		return 0, errAt(sj.CodeSyntax, int64(it.at(pos+1)))
	}
	// The pointer slots come from the per-call arena of the pointer type when
	// the arena can supply them, so a document with many small slices of
	// pointers to one struct type does not allocate a backing per slice.
	ptrPlan := ctx.plan(rv.Type().Elem())
	data := ctx.allocTypedBacking(ptrPlan, count)
	if data == nil {
		data = reflect.MakeSlice(rv.Type(), count, count).UnsafePointer()
	}
	slots := unsafe.Slice((*unsafe.Pointer)(data), count)
	base := ctx.allocTypedBacking(elemPlan, count)
	p := pos + 1
	i := 0
	for {
		ok, err := arrayNextValuePos(it, &p)
		if err != nil {
			setDecodeSliceHeader(rv, data, i, count)
			return 0, err
		}
		if !ok {
			break
		}
		if i >= count {
			setDecodeSliceHeader(rv, data, i, count)
			return 0, errAt(sj.CodeSyntax, int64(it.at(p)))
		}
		if it.byteAt(p) == 'n' {
			p++
			i++
			continue
		}
		var elemPtr unsafe.Pointer
		if base != nil {
			elemPtr = unsafe.Add(base, uintptr(i)*elemPlan.size)
		} else {
			elemPtr = reflect.New(elemPlan.t).UnsafePointer()
		}
		next, err := decodeStructPtrAt(it, p, elemPtr, elemPlan, ctx)
		if err != nil {
			setDecodeSliceHeader(rv, data, i, count)
			return 0, err
		}
		slots[i] = elemPtr
		p = next
		i++
	}
	if i != count {
		setDecodeSliceHeader(rv, data, i, count)
		return 0, errAt(sj.CodeSyntax, int64(it.at(p)))
	}
	setDecodeSliceHeader(rv, data, count, count)
	return p + 1, nil
}

func decodeMapAt(it *iterator, pos int, rv reflect.Value, ctx *decodeContext) (int, error) {
	if pos >= it.count() || it.byteAt(pos) != '{' {
		return 0, sj.ErrorAt(sj.CodeIncorrectType, -1)
	}
	if pos+1 >= it.count() {
		return 0, errAt(sj.CodeIncomplete, int64(it.n))
	}
	stdJSON := ctx.jsonNumbers
	if rv.IsNil() || !stdJSON {
		if next, ok, err := decodeTypedMapAt(
			it, pos, rv.Type(), rv.Addr().UnsafePointer(), ctx,
		); ok {
			return next, err
		}
	}
	// UnmarshalJSON merges into an existing non-nil map, as encoding/json
	// does. Decode and From replace the map with a new one.
	out := rv
	merge := stdJSON && !rv.IsNil()
	if !merge {
		out = reflect.MakeMapWithSize(rv.Type(), 8)
	}
	elem := reflect.New(rv.Type().Elem()).Elem()
	keyType := rv.Type().Key()
	keyKind := mapKeyKindOf(keyType)
	if keyKind == mapKeyNone {
		return 0, sj.ErrorAt(sj.CodeIncorrectType, -1)
	}
	p := pos + 1
	for {
		keyStart, valPos, more, err := objectNextFieldPos(it, &p)
		if err != nil {
			if !merge {
				rv.Set(out)
			}
			return 0, err
		}
		if !more {
			if !merge {
				rv.Set(out)
			}
			return p + 1, nil
		}
		keyBytes, err := it.decodeStringBytesAt(keyStart)
		if err != nil {
			if !merge {
				rv.Set(out)
			}
			return 0, err
		}
		if it.fixUTF8 {
			keyBytes = it.fixUTF8Bytes(keyBytes)
		}
		kv, err := mapKeyValueOf(keyType, keyKind, keyBytes)
		if err != nil {
			if !merge {
				rv.Set(out)
			}
			return 0, err
		}
		elem.SetZero()
		next, err := decodeValueAt(it, valPos, elem, ctx)
		if err != nil {
			if !merge {
				rv.Set(out)
			}
			return 0, err
		}
		out.SetMapIndex(kv, elem)
		p = next
	}
}

// objectNextFieldPos advances through object member indexes, as the
// Object.Next cursor checks do. It returns the key index position and the
// value index position.
func objectNextFieldPos(it *iterator, p *int) (int, int, bool, error) {
	count := it.count()
	if *p >= count {
		return -1, -1, false, errAt(sj.CodeIncomplete, int64(it.n))
	}
	if it.byteAt(*p) == '}' {
		return -1, -1, false, nil
	}
	if it.byteAt(*p) == ',' {
		*p++
		if *p < count && it.byteAt(*p) == '}' {
			return -1, -1, false, nil
		}
	}
	if *p >= count || it.byteAt(*p) != '"' {
		return -1, -1, false, errAt(sj.CodeSyntax, int64(it.at(*p)))
	}
	if *p+1 >= count {
		return -1, -1, false, errAt(sj.CodeIncomplete, int64(it.n))
	}
	keyPos := *p
	valPos := *p + 3
	if *p+2 >= count || valPos >= count {
		return -1, -1, false, errAt(sj.CodeIncomplete, int64(it.n))
	}
	if it.byteAt(*p+2) != ':' {
		return -1, -1, false, errAt(sj.CodeSyntax, int64(it.at(*p)))
	}
	return keyPos, valPos, true, nil
}

func decodeStructAt(it *iterator, pos int, rv reflect.Value, ctx *decodeContext) (int, error) {
	plan := ctx.plan(rv.Type())
	return decodeStructPtrAt(it, pos, rv.Addr().UnsafePointer(), plan, ctx)
}

// interfaceHoldsPointer reports whether the dynamic value of v is a pointer,
// including a typed nil pointer.
func interfaceHoldsPointer(v any) bool {
	return v != nil && reflect.ValueOf(v).Kind() == reflect.Pointer
}

func decodeStructPtrAt(
	it *iterator,
	pos int,
	base unsafe.Pointer,
	plan *decodePlan,
	ctx *decodeContext,
) (int, error) {
	saved := ctx.depth
	ctx.depth = saved + 1
	next, err := decodeStructPtrAtBody(it, pos, base, plan, ctx)
	ctx.depth = saved
	return next, err
}

func decodeStructPtrAtBody(
	it *iterator,
	pos int,
	base unsafe.Pointer,
	plan *decodePlan,
	ctx *decodeContext,
) (int, error) {
	b := it.b
	total := it.count()
	n := it.n
	fields := plan.planFields()
	nfields := len(fields)
	// Hoist the structural-index and byte-buffer bases. Each member in the
	// loop needs several index lookups. A call to it.byteAt or it.at for each
	// lookup reloads both slice headers and repeats the index range check.
	idxp := unsafe.Pointer(unsafe.SliceData(it.idx))
	bp := unsafe.Pointer(unsafe.SliceData(b))
	ibase := it.base
	if pos >= total || it.byteAt(pos) != '{' {
		return 0, sj.ErrorAt(sj.CodeIncorrectType, -1)
	}
	if pos+1 >= total {
		return 0, errAt(sj.CodeIncomplete, int64(n))
	}
	p := pos + 1
	expect := 0
	for {
		if p >= total {
			return 0, errAt(sj.CodeIncomplete, int64(n))
		}
		c := directByteAt(bp, directIdxOffset(idxp, ibase, p))
		if c == '}' {
			return p + 1, nil
		}
		if c == ',' {
			p++
			if p < total && directByteAt(bp, directIdxOffset(idxp, ibase, p)) == '}' {
				return p + 1, nil
			}
		}
		if p >= total || directByteAt(bp, directIdxOffset(idxp, ibase, p)) != '"' {
			return 0, errAt(sj.CodeSyntax, int64(it.at(p)))
		}
		keyPos := p
		valPos := p + 3
		if valPos >= total {
			return 0, errAt(sj.CodeIncomplete, int64(n))
		}
		if directByteAt(bp, directIdxOffset(idxp, ibase, p+2)) != ':' {
			return 0, errAt(sj.CodeSyntax, int64(it.at(p)))
		}
		rawStart := directIdxOffset(idxp, ibase, keyPos) + 1
		rawEnd := directIdxOffset(idxp, ibase, keyPos+1)
		keyLen := rawEnd - rawStart
		// One eight-byte load serves the expected-field check, the exact
		// field scan, and the ASCII folded scan of a key of up to eight bytes.
		haveWord := keyLen <= 8 && rawStart+8 <= len(b)
		var keyWord uint64
		if haveWord {
			keyWord = binary.LittleEndian.Uint64(b[rawStart:rawStart+8]) & lowByteMask[keyLen]
		}
		field := -1
		if expect < nfields {
			ef := &fields[expect]
			if ef.nameLen == keyLen {
				if haveWord {
					if ef.nameWord == keyWord {
						field = expect
					}
				} else if equalStringBytes(ef.name, b[rawStart:rawEnd]) {
					field = expect
				}
			}
		}
		if field < 0 {
			if nfields <= 8 && haveWord {
				for fi := range fields {
					if fields[fi].nameLen == keyLen && fields[fi].nameWord == keyWord {
						field = fi
						break
					}
				}
			} else {
				keyBytes := b[rawStart:rawEnd]
				if nfields <= 8 {
					for fi := range fields {
						if equalStringBytes(fields[fi].name, keyBytes) {
							field = fi
							break
						}
					}
				} else if haveWord {
					if fi := plan.lookupFieldWord(keyWord, keyLen); fi >= 0 {
						field = fi
					}
				} else if fi := plan.lookupField(keyBytes); fi >= 0 {
					field = fi
				}
			}
		}
		if field < 0 {
			keyBytes := b[rawStart:rawEnd]
			rawKey := true
			if !it.noBackslash && hasBackslash(keyBytes) {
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
				} else if fi := plan.lookupField(keyBytes); fi >= 0 {
					field = fi
				}
			}
			if field < 0 && rawKey && haveWord {
				if fw, ok := foldedKeyWord(keyWord, keyLen); ok {
					field = plan.lookupFoldedWord(fw, keyLen)
					keyBytes = nil
				}
			}
			if field < 0 && keyBytes != nil {
				field = plan.lookupFolded(keyBytes)
			}
		}
		if field < 0 {
			if ctx.strict {
				if err := validateSkippedTokens(it, valPos); err != nil {
					return 0, err
				}
			}
			next, err := it.skipValue(valPos)
			if err != nil {
				return 0, err
			}
			p = next
			continue
		}
		if field+1 < nfields {
			expect = field + 1
		} else {
			expect = 0
		}
		fp := &fields[field]
		if fp.path != nil {
			fieldVal, err := planPromotedFieldValue(plan, base, fp)
			if err != nil {
				return 0, err
			}
			var next int
			if fp.quoted {
				next, err = decodeQuotedValueAt(it, valPos, fieldVal, ctx)
			} else {
				next, err = decodeValueAt(it, valPos, fieldVal, ctx)
			}
			if err != nil {
				return 0, err
			}
			p = next
			continue
		}
		if fp.direct {
			valStart := directIdxOffset(idxp, ibase, valPos)
			c := b[valStart]
			dst := unsafe.Add(base, fp.offset)
			if c == 'n' {
				// encoding/json leaves concrete scalar fields unchanged for null.
				if !ctx.jsonNumbers {
					zeroDirectField(dst, fp)
				}
				p = valPos + 1
				continue
			}
			switch fp.kind {
			case reflect.Float64:
				if c == '-' || (c >= '0' && c <= '9') {
					if f, ok := parseFloatVal(b, valStart, n); ok {
						*(*float64)(dst) = f
						p = valPos + 1
						continue
					}
				}
			case reflect.String:
				if c == '"' {
					if valPos+1 < total {
						open := directIdxOffset(idxp, ibase, valPos)
						closing := directIdxOffset(idxp, ibase, valPos+1)
						bodyStart := open + 1
						bodyLen := closing - bodyStart
						if bodyLen >= 0 && bodyLen <= 32 && bodyStart+bodyLen+8 <= len(b) {
							if ctx.arena == nil && ctx.arenaHint > 0 {
								ctx.arena = make([]byte, 0, ctx.arenaHint)
							}
							base := len(ctx.arena)
							if cap(ctx.arena)-base >= bodyLen+8 {
								buf := ctx.arena[:base+bodyLen+8]
								hasBs := false
								for off := 0; off < bodyLen; off += 8 {
									w := binary.LittleEndian.Uint64(
										b[bodyStart+off : bodyStart+off+8],
									)
									mask := ^uint64(0)
									if rem := bodyLen - off; rem < 8 {
										mask = lowByteMask[rem]
									}
									if scan.EqMaskBytes(w&mask, '\\') != 0 {
										hasBs = true
										break
									}
									binary.LittleEndian.PutUint64(buf[base+off:base+off+8], w)
								}
								if !hasBs {
									ctx.arena = buf[:base+bodyLen]
									ctx.arena = it.fixUTF8Buf(ctx.arena, base)
									*(*string)(dst) = bytesToStringView(ctx.arena[base:])
									p = valPos + 2
									continue
								}
							}
						}
					}
					s, err := ctx.stringAt(it, valPos)
					if err != nil {
						return 0, err
					}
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
					if v, ok := parseInt64Fast(b, valStart, n); ok && !overflowIntBits(v, fp.bits) {
						setDirectInt(dst, fp.bits, v)
						p = valPos + 1
						continue
					}
				}
			case reflect.Uint, reflect.Uint8, reflect.Uint16, reflect.Uint32, reflect.Uint64,
				reflect.Uintptr:
				if c >= '0' && c <= '9' {
					v, _, ok := parseUint64EndFast(b, valStart, n)
					if ok && !overflowUintBits(v, fp.bits) {
						setDirectUint(dst, fp.bits, v)
						p = valPos + 1
						continue
					}
				}
			}
			next, err := decodeDirectFieldAt(it, valPos, base, fp, ctx)
			if err != nil {
				return 0, err
			}
			p = next
			continue
		}
		dst := unsafe.Add(base, fp.offset)
		if !fp.quoted && valPos < total {
			valStart := directIdxOffset(idxp, ibase, valPos)
			c := b[valStart]
			switch fp.kind {
			case reflect.Struct:
				if c == '{' {
					child := ctx.plan(fp.typ)
					if !child.custom && !child.isRawString && !child.isRawMessage {
						next, err := decodeStructPtrAt(it, valPos, dst, child, ctx)
						if err != nil {
							return 0, err
						}
						p = next
						continue
					}
				}
			case reflect.Pointer:
				if c == '{' && fp.ptrStruct {
					child := ctx.plan(fp.ptrElem)
					if !child.custom && !child.isRawString && !child.isRawMessage {
						if existing := *(*unsafe.Pointer)(dst); existing != nil {
							next, err := decodeStructPtrAt(it, valPos, existing, child, ctx)
							if err != nil {
								return 0, err
							}
							p = next
							continue
						}
						ptr := ctx.allocTypedBacking(child, 1)
						if ptr != nil {
							next, err := decodeStructPtrAt(it, valPos, ptr, child, ctx)
							if err != nil {
								return 0, err
							}
							*(*unsafe.Pointer)(dst) = ptr
							p = next
							continue
						}
					}
				}
			case reflect.Slice:
				if c == '[' && fp.elemFloatND {
					hdr := (*decodeSliceHeader)(dst)
					if hdr.length == 0 && hdr.capacity == 0 {
						ctx.depth++
						next, err := decodeNestedFloatSliceAt(it, valPos, fp.typ, hdr, ctx)
						ctx.depth--
						if err != nil {
							return 0, err
						}
						p = next
						continue
					}
				}
				if c == '[' && fp.elemStruct {
					child := ctx.plan(fp.sliceElem)
					hdr := (*decodeSliceHeader)(dst)
					if !child.custom && !child.isRawString && !child.isRawMessage &&
						(!ctx.jsonNumbers || (hdr.length == 0 && hdr.capacity == 0)) {
						ctx.depth++
						next, err := decodeDirectStructSliceAt(it, valPos, fp.typ, child, hdr, ctx)
						ctx.depth--
						if err != nil {
							return 0, err
						}
						p = next
						continue
					}
				}
				if c == '[' {
					hdr := (*decodeSliceHeader)(dst)
					if hdr.length == 0 && hdr.capacity == 0 {
						next, ok, err := decodeTypedSliceAt(it, valPos, fp.typ, hdr, ctx)
						if ok {
							if err != nil {
								return 0, err
							}
							p = next
							continue
						}
					}
				}
			case reflect.Map:
				if c == '{' && fp.mapKeyKind != mapKeyNone &&
					(*(*unsafe.Pointer)(dst) == nil || !ctx.jsonNumbers) {
					next, ok, err := decodeTypedMapAt(it, valPos, fp.typ, dst, ctx)
					if ok {
						if err != nil {
							return 0, err
						}
						p = next
						continue
					}
				}
			case reflect.Interface:
				if fp.emptyInterface && !interfaceHoldsPointer(*(*any)(dst)) {
					if c == 'n' {
						*(*any)(dst) = nil
						p = valPos + 1
						continue
					}
					g, next, err := decodeGenericAt(it, valPos, ctx.jsonNumbers, ctx)
					if err != nil {
						return 0, err
					}
					*(*any)(dst) = g
					p = next
					continue
				}
			}
		}
		fieldVal := reflect.NewAt(fp.typ, dst).Elem()
		var next int
		var err error
		if fp.quoted {
			next, err = decodeQuotedValueAt(it, valPos, fieldVal, ctx)
		} else {
			next, err = decodeValueAt(it, valPos, fieldVal, ctx)
		}
		if err != nil {
			return 0, err
		}
		p = next
	}
}

// planPromotedFieldValue resolves the destination of a field that an
// embedded struct promotes. It allocates nil embedded pointers as necessary.
func planPromotedFieldValue(
	plan *decodePlan,
	base unsafe.Pointer,
	fp *decodeFieldPlan,
) (reflect.Value, error) {
	rv := reflect.NewAt(plan.t, base).Elem()
	for _, ind := range fp.path {
		if rv.Kind() == reflect.Pointer {
			if rv.IsNil() {
				if !rv.CanSet() {
					return reflect.Value{}, fmt.Errorf(
						"json: cannot set embedded pointer to unexported struct: %v",
						rv.Type().Elem(),
					)
				}
				rv.Set(reflect.New(rv.Type().Elem()))
			}
			rv = rv.Elem()
		}
		rv = rv.Field(ind)
	}
	return rv, nil
}

func zeroDirectField(dst unsafe.Pointer, fp *decodeFieldPlan) {
	switch fp.kind {
	case reflect.Bool:
		*(*bool)(dst) = false
	case reflect.String:
		*(*string)(dst) = ""
	case reflect.Float64:
		*(*float64)(dst) = 0
	case reflect.Int, reflect.Int8, reflect.Int16, reflect.Int32, reflect.Int64:
		setDirectInt(dst, fp.bits, 0)
	case reflect.Uint,
		reflect.Uint8,
		reflect.Uint16,
		reflect.Uint32,
		reflect.Uint64,
		reflect.Uintptr:
		setDirectUint(dst, fp.bits, 0)
	}
}

func setDirectInt(dst unsafe.Pointer, bits int, n int64) {
	switch bits {
	case 8:
		*(*int8)(dst) = int8(n)
	case 16:
		*(*int16)(dst) = int16(n)
	case 32:
		*(*int32)(dst) = int32(n)
	default:
		*(*int64)(dst) = n
	}
}

func setDirectUint(dst unsafe.Pointer, bits int, n uint64) {
	switch bits {
	case 8:
		*(*uint8)(dst) = uint8(n)
	case 16:
		*(*uint16)(dst) = uint16(n)
	case 32:
		*(*uint32)(dst) = uint32(n)
	default:
		*(*uint64)(dst) = n
	}
}

func decodeDirectFieldAt(
	it *iterator,
	valPos int,
	base unsafe.Pointer,
	fp *decodeFieldPlan,
	ctx *decodeContext,
) (int, error) {
	if valPos >= it.count() {
		return 0, errAt(sj.CodeIncomplete, int64(it.n))
	}
	dst := unsafe.Add(base, fp.offset)
	if it.byteAt(valPos) == 'n' {
		if ctx == nil || !ctx.jsonNumbers {
			zeroDirectField(dst, fp)
		}
		return valPos + 1, nil
	}
	switch fp.kind {
	case reflect.Bool:
		b, next, err := it.boolAt(valPos)
		if err != nil {
			return 0, err
		}
		*(*bool)(dst) = b
		return next, nil
	case reflect.String:
		s, next, err := it.stringAt(valPos)
		if err != nil {
			return 0, err
		}
		*(*string)(dst) = s
		return next, nil
	case reflect.Float64:
		f, next, err := it.float64At(valPos)
		if err != nil {
			return 0, err
		}
		*(*float64)(dst) = f
		return next, nil
	case reflect.Int, reflect.Int8, reflect.Int16, reflect.Int32, reflect.Int64:
		n, next, err := it.int64At(valPos)
		if err != nil {
			return 0, err
		}
		if overflowIntBits(n, fp.bits) {
			return 0, sj.ErrorAt(sj.CodeNumberOutOfRange, -1)
		}
		setDirectInt(dst, fp.bits, n)
		return next, nil
	case reflect.Uint,
		reflect.Uint8,
		reflect.Uint16,
		reflect.Uint32,
		reflect.Uint64,
		reflect.Uintptr:
		n, next, err := it.uint64At(valPos)
		if err != nil {
			return 0, err
		}
		if overflowUintBits(n, fp.bits) {
			return 0, sj.ErrorAt(sj.CodeNumberOutOfRange, -1)
		}
		setDirectUint(dst, fp.bits, n)
		return next, nil
	}
	return 0, sj.ErrorAt(sj.CodeIncorrectType, -1)
}
