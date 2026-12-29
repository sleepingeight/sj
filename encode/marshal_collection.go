package encode

import (
	"encoding"
	"reflect"
	"unsafe"

	"github.com/sleepingeight/sj/internal/number"
)

func (o *marshalOut) encSlice(base unsafe.Pointer, p *marshalPlan) {
	sh := *(*sliceHeader)(base)
	if sh.data == nil {
		o.writeNull()
		return
	}
	if p.sliceFast == sliceFastBytes {
		var b []byte
		if sh.len > 0 {
			b = unsafe.Slice((*byte)(sh.data), sh.len)
		}
		o.writeBase64(b)
		return
	}
	if p.sliceFast == sliceFastPrimitive {
		o.encPrimitiveSlice(sh, p)
		return
	}
	n := sh.len
	elemSize := p.sliceElemSize
	data := sh.data
	ep := p.elemPlan
	switch ep.op {
	case opStruct:
		if !ep.hasPath {
			if ep.maxBytes >= 0 {
				o.writeByte('[')
				for i := range n {
					o.encStructBounded(unsafe.Add(data, uintptr(i)*elemSize),
						ep, i > 0)
					if o.err != nil {
						return
					}
				}
				o.writeByte(']')
				return
			}
			o.writeByte('[')
			for i := range n {
				if i > 0 {
					o.writeByte(',')
				}
				o.encStruct(unsafe.Add(data, uintptr(i)*elemSize), ep, true)
				if o.err != nil {
					return
				}
			}
			o.writeByte(']')
			return
		}
	case opPointer:
		// Pointer to struct elements: read the pointer here instead of
		// running the generic plan dispatch for every element.
		e := ep.elemPlan
		if e.op == opStruct && !e.hasPath {
			o.writeByte('[')
			if e.maxBytes >= 0 {
				for i := range n {
					if i > 0 {
						o.writeByte(',')
					}
					ptr := *(*unsafe.Pointer)(unsafe.Add(data, uintptr(i)*elemSize))
					if ptr == nil {
						o.writeNull()
						continue
					}
					o.encStructBounded(ptr, e, true)
					if o.err != nil {
						return
					}
				}
			} else {
				for i := range n {
					if i > 0 {
						o.writeByte(',')
					}
					ptr := *(*unsafe.Pointer)(unsafe.Add(data, uintptr(i)*elemSize))
					if ptr == nil {
						o.writeNull()
						continue
					}
					o.encStruct(ptr, e, true)
					if o.err != nil {
						return
					}
				}
			}
			o.writeByte(']')
			return
		}
	}
	o.writeByte('[')
	for i := range n {
		if i > 0 {
			o.writeByte(',')
		}
		o.encPlan(p.elemPlan, unsafe.Add(data, uintptr(i)*elemSize), true)
		if o.err != nil {
			return
		}
	}
	o.writeByte(']')
}

func (o *marshalOut) encPrimitiveSlice(sh sliceHeader, p *marshalPlan) {
	n := sh.len
	if o.w != nil && n > 64 {
		// The stream path writes one element at a time so the buffer stays
		// bounded for very large slices.
		o.writeByte('[')
		for i := range n {
			if i > 0 {
				o.writeByte(',')
			}
			elem := unsafe.Add(sh.data, uintptr(i)*p.sliceElemSize)
			switch p.sliceElemKind {
			case reflect.Int:
				o.writeInt(int64(*(*int)(elem)))
			case reflect.Int8:
				o.writeInt(int64(*(*int8)(elem)))
			case reflect.Int16:
				o.writeInt(int64(*(*int16)(elem)))
			case reflect.Int32:
				o.writeInt(int64(*(*int32)(elem)))
			case reflect.Int64:
				o.writeInt(*(*int64)(elem))
			case reflect.Uint:
				o.writeUint(uint64(*(*uint)(elem)))
			case reflect.Uint8:
				o.writeUint(uint64(*(*uint8)(elem)))
			case reflect.Uint16:
				o.writeUint(uint64(*(*uint16)(elem)))
			case reflect.Uint32:
				o.writeUint(uint64(*(*uint32)(elem)))
			case reflect.Uint64:
				o.writeUint(*(*uint64)(elem))
			case reflect.Uintptr:
				o.writeUint(uint64(*(*uintptr)(elem)))
			case reflect.Float32:
				o.writeFloat32(*(*float32)(elem))
			case reflect.Float64:
				o.writeFloat64(*(*float64)(elem))
			case reflect.String:
				o.writeString(*(*string)(elem))
			case reflect.Bool:
				o.writeBool(*(*bool)(elem))
			}
			if o.err != nil {
				return
			}
		}
		o.writeByte(']')
		return
	}
	o.encPrimitiveSliceDirect(sh, p)
}

func (o *marshalOut) encPrimitiveSliceDirect(sh sliceHeader, p *marshalPlan) {
	n := sh.len
	var ptr unsafe.Pointer
	if n > 0 {
		ptr = sh.data
	}
	var out []byte
	var err error
	switch p.sliceElemKind {
	case reflect.Int:
		per := 12
		if unsafe.Sizeof(int(0)) == 8 {
			per = 21
		}
		out, err = marshalSignedSlice(o.buf, unsafe.Slice((*int)(ptr), n), per)
	case reflect.Int8:
		out, err = marshalSignedSlice(o.buf, unsafe.Slice((*int8)(ptr), n), 5)
	case reflect.Int16:
		out, err = marshalSignedSlice(o.buf, unsafe.Slice((*int16)(ptr), n), 7)
	case reflect.Int32:
		out, err = marshalSignedSlice(o.buf, unsafe.Slice((*int32)(ptr), n), 12)
	case reflect.Int64:
		out, err = marshalSignedSlice(o.buf, unsafe.Slice((*int64)(ptr), n), 21)
	case reflect.Uint:
		per := 11
		if unsafe.Sizeof(uint(0)) == 8 {
			per = 21
		}
		out, err = marshalUnsignedSlice(o.buf, unsafe.Slice((*uint)(ptr), n), per)
	case reflect.Uint8:
		out, err = marshalUnsignedSlice(o.buf, unsafe.Slice((*uint8)(ptr), n), 4)
	case reflect.Uint16:
		out, err = marshalUnsignedSlice(o.buf, unsafe.Slice((*uint16)(ptr), n), 6)
	case reflect.Uint32:
		out, err = marshalUnsignedSlice(o.buf, unsafe.Slice((*uint32)(ptr), n), 11)
	case reflect.Uint64:
		out, err = marshalUnsignedSlice(o.buf, unsafe.Slice((*uint64)(ptr), n), 21)
	case reflect.Uintptr:
		out, err = marshalUnsignedSlice(o.buf,
			unsafe.Slice((*uintptr)(ptr), n), 21)
	case reflect.Float32:
		out, err = marshalFloat32Slice(o.buf, unsafe.Slice((*float32)(ptr), n))
	case reflect.Float64:
		out, err = marshalFloat64Slice(o.buf, unsafe.Slice((*float64)(ptr), n))
	case reflect.String:
		if o.fastStrings {
			out, err = marshalStringSliceRaw(o.buf, unsafe.Slice((*string)(ptr), n))
		} else {
			out, err = marshalStringSlice(o.buf, unsafe.Slice((*string)(ptr), n), o.escapeHTML)
		}
	case reflect.Bool:
		out, err = marshalBoolSlice(o.buf, unsafe.Slice((*bool)(ptr), n))
	default:
		o.fail(errMarshalIncorrectType)
		return
	}
	o.buf = out
	if err != nil {
		o.fail(err)
	}
}

// encFloatArray writes a fixed-size float array with the bulk array kernel
// when the whole worst-case output fits in the current reserve. It reports
// false when the caller should use the element-by-element path.
func (o *marshalOut) encFloatArray(base unsafe.Pointer, p *marshalPlan,
	n int) bool {
	if n == 0 {
		return false
	}
	const per = 25
	need := 2 + n*per + number.FloatWriteSlack
	if o.w != nil && need > streamBufferSize {
		return false
	}
	if !o.ensureSlack(need) {
		return true
	}
	start := len(o.buf)
	dst := unsafe.Pointer(unsafe.SliceData(o.buf))
	var end int
	var bad *NonFiniteFloatError
	if p.arrayElemKind == reflect.Float64 {
		src := unsafe.Slice((*float64)(base), n)
		end, bad = writeFloat64ArrayAt(dst, start, src)
	} else {
		src := unsafe.Slice((*float32)(base), n)
		end, bad = writeFloat32ArrayAt(dst, start, src)
	}
	if bad != nil {
		o.fail(bad)
		return true
	}
	o.buf = o.buf[:end]
	return true
}

// writeScalar writes one primitive value of kind k at ptr.
func (o *marshalOut) writeScalar(k reflect.Kind, ptr unsafe.Pointer) {
	switch k {
	case reflect.Int:
		o.writeInt(int64(*(*int)(ptr)))
	case reflect.Int8:
		o.writeInt(int64(*(*int8)(ptr)))
	case reflect.Int16:
		o.writeInt(int64(*(*int16)(ptr)))
	case reflect.Int32:
		o.writeInt(int64(*(*int32)(ptr)))
	case reflect.Int64:
		o.writeInt(*(*int64)(ptr))
	case reflect.Uint:
		o.writeUint(uint64(*(*uint)(ptr)))
	case reflect.Uint8:
		o.writeUint(uint64(*(*uint8)(ptr)))
	case reflect.Uint16:
		o.writeUint(uint64(*(*uint16)(ptr)))
	case reflect.Uint32:
		o.writeUint(uint64(*(*uint32)(ptr)))
	case reflect.Uint64:
		o.writeUint(*(*uint64)(ptr))
	case reflect.Uintptr:
		o.writeUint(uint64(*(*uintptr)(ptr)))
	case reflect.Float32:
		o.writeFloat32(*(*float32)(ptr))
	case reflect.Float64:
		o.writeFloat64(*(*float64)(ptr))
	case reflect.String:
		o.writeString(*(*string)(ptr))
	case reflect.Bool:
		o.writeBool(*(*bool)(ptr))
	}
}

func (o *marshalOut) encArray(base unsafe.Pointer, p *marshalPlan, addrOK bool) {
	n := p.arrayLen
	if p.arrayFast && (p.arrayElemKind == reflect.Float64 ||
		p.arrayElemKind == reflect.Float32) {
		if o.encFloatArray(base, p, n) {
			return
		}
	}
	o.writeByte('[')
	if p.arrayFast {
		for i := range n {
			if i > 0 {
				o.writeByte(',')
			}
			o.writeScalar(p.arrayElemKind, unsafe.Add(base, uintptr(i)*p.arrayElemSize))
			if o.err != nil {
				return
			}
		}
		o.writeByte(']')
		return
	}
	for i := range n {
		if i > 0 {
			o.writeByte(',')
		}
		o.encPlan(p.elemPlan, unsafe.Add(base, uintptr(i)*p.arrayElemSize), addrOK)
		if o.err != nil {
			return
		}
	}
	o.writeByte(']')
}

func (o *marshalOut) encMap(base unsafe.Pointer, p *marshalPlan) {
	if !p.mapSupported {
		o.fail(errMarshalIncorrectType)
		return
	}
	rv := reflect.NewAt(p.typ, base).Elem()
	if rv.IsNil() {
		o.writeNull()
		return
	}
	n := rv.Len()
	o.writeByte('{')
	if n == 0 {
		o.writeByte('}')
		return
	}
	valOff := int((p.mapKeySize + 7) &^ 7)
	need := valOff + int(p.mapElemSize)
	need = max(need, 16)
	need = (need + 7) &^ 7
	baseOff := o.arenaOff
	mh := (*runtimeMapHeader)(*(*unsafe.Pointer)(base))
	if !o.sortMapKeys && o.encMapUnsorted(rv, p, mh) {
		return
	}
	if n == 1 || !o.sortMapKeys {
		kptr := o.mapScratch(need, baseOff)
		o.encMapEntries(rv, p, kptr, valOff)
		o.arenaOff = baseOff
		return
	}
	o.encMapSorted(rv, p, mh, valOff, need, baseOff)
}

// encMapUnsorted writes the entries of rv in collected slot order when the
// map layout is valid and the element plan runs no user code. It reports
// false before it writes any entry when the direct walk cannot run, and the
// caller then falls back to a MapRange walk.
func (o *marshalOut) encMapUnsorted(rv reflect.Value, p *marshalPlan,
	mh *runtimeMapHeader) bool {
	n := rv.Len()
	if p.mapKeyText || !typedMapKeyKind(p.mapKeyKind) || mh == nil ||
		int(mh.used) != n || mh.writing != 0 || !planPure(p.elemPlan) {
		return false
	}
	layout := mapLayoutFor(p.typ)
	if layout == nil {
		return false
	}
	var local [16]mapReflectEntry
	var entries []mapReflectEntry
	sortBase := o.keySortOff
	if n <= len(local) {
		entries = local[:n:n]
	} else {
		entries = o.mapReflectScratch(n)
	}
	keyBase := o.keyTextOff
	count := o.collectTypedMapSlots(mh, p, layout, entries)
	if count != n {
		o.keyTextOff = keyBase
		if n > len(local) {
			clear(entries)
			o.keySortOff = sortBase
		}
		return false
	}
	for i := range entries {
		e := &entries[i]
		if !o.writeMapKeyHot(e.key, i == 0) {
			o.writeMapKey(e.key, i == 0)
		}
		o.encPlan(p.elemPlan, e.vptr, false)
		if o.err != nil {
			break
		}
	}
	if o.err == nil {
		o.writeByte('}')
	}
	o.keyTextOff = keyBase
	if n > len(local) {
		clear(entries)
		o.keySortOff = sortBase
	}
	return true
}

// encMapSorted writes every entry of rv in resolved key order, as encoding/json
// does. The code copies each entry into its own arena slot. Thus the entries
// can replay after the sort and no reflect values stay alive. The caller wrote
// the '{' byte, and this function writes the '}' byte.
func (o *marshalOut) encMapSorted(rv reflect.Value, p *marshalPlan,
	mh *runtimeMapHeader, valOff, entrySize, baseOff int) {
	n := rv.Len()
	switch {
	case n <= 2:
		var local [2]mapReflectEntry
		o.encMapSortedInto(rv, p, mh, valOff, entrySize, baseOff, local[:n:n])
	case n <= 4:
		var local [4]mapReflectEntry
		o.encMapSortedInto(rv, p, mh, valOff, entrySize, baseOff, local[:n:n])
	case n <= 8:
		var local [8]mapReflectEntry
		o.encMapSortedInto(rv, p, mh, valOff, entrySize, baseOff, local[:n:n])
	case n <= 16:
		var local [16]mapReflectEntry
		o.encMapSortedInto(rv, p, mh, valOff, entrySize, baseOff, local[:n:n])
	default:
		sortBase := o.keySortOff
		entries := o.mapReflectScratch(n)
		o.encMapSortedInto(rv, p, mh, valOff, entrySize, baseOff, entries)
		clear(entries)
		o.keySortOff = sortBase
	}
}

// encMapSortedInto collects the entries of rv into entries and writes them in
// resolved key order. For maps with a string or integer key and a valid table
// layout, the code reads entries straight from the map slots. It does not copy
// keys and values through reflect. Other maps collect entries with MapRange.
func (o *marshalOut) encMapSortedInto(rv reflect.Value, p *marshalPlan,
	mh *runtimeMapHeader, valOff, entrySize, baseOff int,
	entries []mapReflectEntry) {
	n := rv.Len()
	keyBase := o.keyTextOff
	var slot unsafe.Pointer
	count := -1
	if !p.mapKeyText && typedMapKeyKind(p.mapKeyKind) && mh != nil &&
		int(mh.used) == n && mh.writing == 0 && planPure(p.elemPlan) {
		if layout := mapLayoutFor(p.typ); layout != nil {
			count = o.collectTypedMapSlots(mh, p, layout, entries)
		}
	}
	if count < 0 {
		if slot == nil {
			slot = o.mapScratch(n*entrySize, baseOff)
		}
		iter := rv.MapRange()
		count = 0
		for iter.Next() && count < n {
			kptr := unsafe.Add(slot, uintptr(count)*uintptr(entrySize))
			vptr := unsafe.Add(kptr, uintptr(valOff))
			keyVal := reflect.NewAt(p.mapKeyType, kptr).Elem()
			keyVal.SetIterKey(iter)
			text, ok := o.mapKeyText(p, kptr, keyVal)
			if !ok {
				break
			}
			valVal := reflect.NewAt(p.mapElemType, vptr).Elem()
			valVal.SetIterValue(iter)
			entries[count] = mapReflectEntry{key: text, vptr: vptr}
			count++
		}
	}
	if o.err != nil {
		o.keyTextOff = keyBase
		o.arenaOff = baseOff
		return
	}
	entries = entries[:count]
	if count != n {
		// The map changed during a read. Fall back to the iterator order and do not
		// write a partial object.
		if slot == nil {
			slot = o.mapScratch(n*entrySize, baseOff)
		}
		o.encMapEntries(rv, p, slot, valOff)
		o.keyTextOff = keyBase
		o.arenaOff = baseOff
		return
	}
	switch {
	case count <= smallMapSortLimit:
		insertReflectEntries(entries)
		for i := range entries {
			e := &entries[i]
			if !o.writeMapKeyHot(e.key, i == 0) {
				o.writeMapKey(e.key, i == 0)
			}
			o.encPlan(p.elemPlan, e.vptr, false)
			if o.err != nil {
				break
			}
		}
	case count <= packedKeyIndexMask:
		packedBase := o.packedOff
		var stack [16]uint64
		var recs []uint64
		if count <= len(stack) {
			recs = stack[:count:count]
		} else {
			recs = o.packedRecs(count)
		}
		p7 := count <= packed7Limit
		var mask uint64 = packedKeyIndexMask
		fillReflectRecs(entries, recs, p7)
		sortPackedRecords(recs)
		if p7 {
			mask = 0x3f
			fixPackedReflect7Ties(recs, entries)
		} else {
			fixPackedReflectTies(recs, entries)
		}
		for i, rec := range recs {
			e := &entries[rec&mask]
			if !o.writeMapKeyHot(e.key, i == 0) {
				o.writeMapKey(e.key, i == 0)
			}
			o.encPlan(p.elemPlan, e.vptr, false)
			if o.err != nil {
				break
			}
		}
		o.packedOff = packedBase
	default:
		sortReflectEntries(entries)
		for i := range entries {
			e := &entries[i]
			if !o.writeMapKeyHot(e.key, i == 0) {
				o.writeMapKey(e.key, i == 0)
			}
			o.encPlan(p.elemPlan, e.vptr, false)
			if o.err != nil {
				break
			}
		}
	}
	if o.err == nil {
		o.writeByte('}')
	}
	o.keyTextOff = keyBase
	o.arenaOff = baseOff
}

// mapScratch returns aligned scratch storage for one map entry. The arena is
// stack-like: nested maps bump arenaOff and restore it when they return. The
// fallback allocation happens only when a map type needs a very large value or
// when the slots run out in the middle of recursion.
func (o *marshalOut) mapScratch(need int, baseOff int) unsafe.Pointer {
	if o.arena == nil {
		size := max(need, 1024)
		o.arena = make([]byte, size)
		o.arenaOff = need
		return unsafe.Pointer(unsafe.SliceData(o.arena))
	}
	if baseOff+need <= len(o.arena) {
		o.arenaOff = baseOff + need
		return unsafe.Add(unsafe.Pointer(unsafe.SliceData(o.arena)), baseOff)
	}
	if baseOff == 0 && need > len(o.arena) {
		o.arena = make([]byte, need)
		o.arenaOff = need
		return unsafe.Pointer(unsafe.SliceData(o.arena))
	}
	scratch := make([]byte, need)
	o.arenaOff = baseOff + need
	return unsafe.Pointer(unsafe.SliceData(scratch))
}

func (o *marshalOut) encMapEntries(rv reflect.Value, p *marshalPlan,
	kptr unsafe.Pointer, valOff int) {
	vptr := unsafe.Add(kptr, valOff)
	keyVal := reflect.NewAt(p.mapKeyType, kptr).Elem()
	valVal := reflect.NewAt(p.mapElemType, vptr).Elem()
	iter := rv.MapRange()
	first := true
	for iter.Next() {
		if !first {
			o.writeByte(',')
		} else {
			first = false
		}
		keyVal.SetIterKey(iter)
		if !o.appendMapKey(kptr, p, keyVal) {
			return
		}
		valVal.SetIterValue(iter)
		o.encPlan(p.elemPlan, vptr, false)
		if o.err != nil {
			return
		}
	}
	o.writeByte('}')
}

func (o *marshalOut) appendMapKey(kptr unsafe.Pointer, p *marshalPlan, keyVal reflect.Value) bool {
	switch p.mapKeyKind {
	case reflect.String:
		o.writeString(*(*string)(kptr))
		o.writeByte(':')
		return o.err == nil
	case reflect.Int, reflect.Int8, reflect.Int16, reflect.Int32, reflect.Int64:
		if p.mapKeyText {
			return o.appendMapTextKey(keyVal)
		}
		if !o.reserve(27) {
			return false
		}
		o.buf = append(o.buf, '"')
		o.buf = number.AppendIntDecimal(o.buf, loadSigned(kptr, p.mapKeyKind))
		o.buf = append(o.buf, '"', ':')
		return true
	case reflect.Uint, reflect.Uint8, reflect.Uint16, reflect.Uint32,
		reflect.Uint64, reflect.Uintptr:
		if p.mapKeyText {
			return o.appendMapTextKey(keyVal)
		}
		if !o.reserve(27) {
			return false
		}
		o.buf = append(o.buf, '"')
		o.buf = number.AppendUintDecimal(o.buf, loadUnsigned(kptr, p.mapKeyKind))
		o.buf = append(o.buf, '"', ':')
		return true
	case reflect.Interface:
		s, ok := o.interfaceMapKeyText(keyVal)
		if !ok {
			return false
		}
		o.writeString(s)
		o.writeByte(':')
		return o.err == nil
	default:
		return o.appendMapTextKey(keyVal)
	}
}

func (o *marshalOut) appendMapTextKey(keyVal reflect.Value) bool {
	if keyVal.Kind() == reflect.Pointer && keyVal.IsNil() {
		o.writeString("")
		o.writeByte(':')
		return o.err == nil
	}
	tm, ok := reflect.TypeAssert[encoding.TextMarshaler](keyVal)
	if !ok {
		o.fail(errMarshalIncorrectType)
		return false
	}
	b, err := tm.MarshalText()
	if err != nil {
		o.fail(err)
		return false
	}
	o.writeJSONBytes(b)
	o.writeByte(':')
	return o.err == nil
}
