package encode

import (
	"encoding"
	"io"
	"math/bits"
	"reflect"
	"runtime"
	"slices"
	"sync"
	"time"
	"unsafe"
)

type sliceHeader struct {
	data unsafe.Pointer
	len  int
	cap  int
}

type efaceHeader struct {
	typ  unsafe.Pointer
	data unsafe.Pointer
}

// The code caches runtime type descriptors for the dynamic types that JSON
// decode produces. A direct compare of the eface type word avoids the
// interface type switch that the encoder would do for each dynamic value.
var (
	efaceStringType       = efaceTypeOf("")
	efaceFloat64Type      = efaceTypeOf(float64(0))
	efaceBoolType         = efaceTypeOf(false)
	efaceStringAnyMapType = efaceTypeOf(map[string]any(nil))
	efaceAnySliceType     = efaceTypeOf([]any(nil))
)

func efaceTypeOf(v any) unsafe.Pointer {
	return (*efaceHeader)(unsafe.Pointer(&v)).typ
}

// marshalOut is the shared output sink for the unsafe plan encoder. When w is
// nil, the encoder accumulates the output in buf, as Marshal does. Otherwise
// it flushes the buffer to w as a bounded streaming encoder.
type marshalOut struct {
	buf         []byte
	w           io.Writer
	err         error
	escapeHTML  bool
	sortMapKeys bool
	fastStrings bool
	rawVerbatim bool
	arena       []byte
	arenaOff    int

	// Order scratch: the encoder marks entries of nested maps on the same stacks
	// so a parent keeps its entries while it encodes a child map.
	anySort     []mapAnyEntry
	anySortOff  int
	slotSort    []mapSlotEntry
	slotSortOff int
	mapAddrs    []uintptr
	mapAddrsOff int
	mapFrames   []anySlotFrame
	// unsnappedFrames counts active map frames that have not taken their
	// snapshot yet, so beforeUserCode stays O(1) when all are snapshotted.
	unsnappedFrames int
	keySort         []mapReflectEntry
	keySortOff      int
	packed          []uint64
	packedOff       int
	keyText         []byte
	keyTextOff      int
}

func (o *marshalOut) fail(err error) {
	if o.err == nil {
		o.err = err
	}
}

func (o *marshalOut) flushLocked() bool {
	if len(o.buf) == 0 {
		return true
	}
	b := o.buf
	o.buf = o.buf[:0]
	err := writeAll(o.w, b)
	if cap(o.buf) > 4*streamBufferSize {
		o.buf = make([]byte, 0, streamBufferSize)
	}
	if err != nil {
		o.err = err
		return false
	}
	return true
}

// ensureSlack is the inline capacity check for a write of n bytes. The slow
// path is grow, which flushes or grows the buffer. It reports false when the
// write cannot continue because the encoder state already failed.
func (o *marshalOut) ensureSlack(n int) bool {
	if cap(o.buf)-len(o.buf) >= n {
		return true
	}
	return o.grow(n)
}

// reserve reports whether n spare bytes are available. If not, it grows or
// flushes through grow.
func (o *marshalOut) reserve(n int) bool {
	if o.err != nil {
		return false
	}
	if cap(o.buf)-len(o.buf) >= n {
		return true
	}
	return o.grow(n)
}

// grow is the slow path for reserve: it flushes a streaming buffer when the
// write would cross the buffer bound and otherwise grows capacity.
//
//go:noinline
func (o *marshalOut) grow(n int) bool {
	if o.err != nil {
		return false
	}
	if o.w != nil {
		if !o.flushLocked() {
			return false
		}
		if cap(o.buf)-len(o.buf) < n {
			target := max(cap(o.buf)*2, 256, len(o.buf)+n)
			o.buf = slices.Grow(o.buf, target-len(o.buf))
		}
		return true
	}
	o.buf = growBytes(o.buf, n)
	return true
}

func (o *marshalOut) writeByte(c byte) {
	if len(o.buf) == cap(o.buf) {
		o.writeByteSlow(c)
		return
	}
	o.buf = append(o.buf, c)
}

func (o *marshalOut) writeByteSlow(c byte) {
	if !o.reserve(1) {
		return
	}
	o.buf = append(o.buf, c)
}

func (o *marshalOut) writeAny(v any) {
	if o.err != nil {
		return
	}
	switch x := v.(type) {
	case nil:
		o.writeNull()
	case string:
		o.writeString(x)
	case float64:
		o.writeFloat64(x)
	case bool:
		o.writeBool(x)
	case map[string]any:
		o.encStringAnyMap(x)
	case []any:
		o.encAnySlice(x)
	case []byte:
		if x == nil {
			o.writeNull()
			return
		}
		o.writeBase64(x)
	case int:
		o.writeInt(int64(x))
	case int64:
		o.writeInt(x)
	case uint64:
		o.writeUint(x)
	default:
		o.writeValueAny(v)
	}
}

// encStringAnyMap writes a map[string]any with its keys in sorted order.
// It orders maps whose runtime storage the code can walk through their
// runtime slots. Keys and values then stay in place where the sort needs no
// copies. Maps that need the range fallback collect entries on heap scratch.
func (o *marshalOut) encStringAnyMap(x map[string]any) {
	if x == nil {
		o.writeNull()
		return
	}
	n := len(x)
	if n == 0 {
		o.writeByte('{')
		o.writeByte('}')
		return
	}
	if !o.sortMapKeys {
		o.encStringAnyMapUnsorted(x, n)
		return
	}
	if stringAnyMapFast && n <= 0xffff {
		if g, ok := singleStringAnyGroup(x); ok {
			if n <= 2 {
				if o.encStringAnyGroupPair(g, n) {
					return
				}
			} else if n <= 8 {
				if o.encStringAnyGroupSmall(g, n) {
					return
				}
			}
		}
		if o.encStringAnyMapSlots(x, n) {
			return
		}
	}
	o.encStringAnyMapRange(x, n)
}

// encStringAnyMapUnsorted writes a map[string]any in Go map iteration order
// without a sort. Small single-group maps and larger maps with a valid layout
// read their slots directly, so no runtime map iterator starts. Maps that
// reject the direct walk use a range loop.
func (o *marshalOut) encStringAnyMapUnsorted(x map[string]any, n int) {
	if stringAnyMapFast && n <= 0xffff {
		if g, ok := singleStringAnyGroup(x); ok && n <= 8 {
			if o.encStringAnyMapGroupUnsorted(g, n) {
				return
			}
		}
		if o.encStringAnyMapSlotsUnsorted(x, n) {
			return
		}
	}
	o.writeByte('{')
	first := true
	for k, vv := range x {
		if !o.writeMapKeyHot(k, first) {
			o.writeMapKey(k, first)
		}
		first = false
		o.encAnyMapValue(vv)
		if o.err != nil {
			break
		}
	}
	if o.err == nil {
		o.writeByte('}')
	}
}

// encStringAnyMapGroupUnsorted writes a single-group map of up to eight
// entries in slot order. It copies keys and values before it encodes them, so
// hooks cannot invalidate slot pointers. It reports false before it writes
// anything when the group does not hold exactly n entries.
func (o *marshalOut) encStringAnyMapGroupUnsorted(g unsafe.Pointer, n int) bool {
	occupied := ^(*(*uint64)(g)) & swarHighs
	if bits.OnesCount64(occupied) != n {
		return false
	}
	layout := stringAnyMapInfo
	var keys [8]string
	var vals [8]any
	i := 0
	for occupied != 0 {
		slot := uintptr(bits.TrailingZeros64(occupied) >> 3)
		occupied &= occupied - 1
		keys[i] = *(*string)(unsafe.Add(g, layout.keysOff+slot*layout.keyStride))
		vals[i] = *(*any)(unsafe.Add(g, layout.elemsOff+slot*layout.elemStride))
		i++
	}
	o.writeByte('{')
	for i := range n {
		if !o.writeMapKeyHot(keys[i], i == 0) {
			o.writeMapKey(keys[i], i == 0)
		}
		o.encAnyMapValue(vals[i])
		if o.err != nil {
			break
		}
	}
	if o.err == nil {
		o.writeByte('}')
	}
	return true
}

// encStringAnyMapSlotsUnsorted collects the entries of a map[string]any with
// a valid layout into scratch in slot order and writes them without a sort.
// The code copies every entry before it encodes the entry, which protects
// against hooks that mutate the map. It reports false before it writes
// anything when the direct walk is not reliable.
func (o *marshalOut) encStringAnyMapSlotsUnsorted(x map[string]any, n int) bool {
	if !stringAnyMapFast {
		return false
	}
	var stackAddrs [64]uintptr
	var addrs []uintptr
	addrBase := o.mapAddrsOff
	if n <= len(stackAddrs) {
		addrs = stackAddrs[:n:n]
	} else {
		addrs = o.mapAddrScratch(n)
	}
	if collectStringAnyAddrs(x, addrs, nil, false) != n {
		o.mapAddrsOff = addrBase
		return false
	}
	fi := o.pushAnyFrameUnsorted(x, n)
	o.writeByte('{')
	for i := range n {
		var key string
		var val any
		if o.mapFrames[fi].snapped {
			e := &o.mapFrames[fi].snap[i]
			key, val = e.key, e.val
		} else {
			slotPtr := slotAddrAt(addrs, uint64(i))
			key = *(*string)(slotPtr)
			val = *(*any)(unsafe.Add(slotPtr, 16))
		}
		if !o.writeMapKeyHot(key, i == 0) {
			o.writeMapKey(key, i == 0)
		}
		o.encAnyMapValue(val)
		if o.err != nil {
			break
		}
	}
	if o.err == nil {
		o.writeByte('}')
	}
	o.popAnyFrame(fi)
	o.mapAddrsOff = addrBase
	runtime.KeepAlive(x)
	return true
}

// encStringAnyGroupPair writes a one-entry or two-entry map whose entries
// live in the single group g. It reports false when the group does not hold
// exactly n entries, which leaves the output untouched for the fallback.
func (o *marshalOut) encStringAnyGroupPair(g unsafe.Pointer,
	n int) bool {
	occupied := ^(*(*uint64)(g)) & 0x8080808080808080
	layout := stringAnyMapInfo
	slot0 := uintptr(bits.TrailingZeros64(occupied) >> 3)
	occupied &= occupied - 1
	if n == 1 {
		if occupied != 0 {
			return false
		}
		k := *(*string)(unsafe.Add(g, layout.keysOff+slot0*layout.keyStride))
		o.writeByte('{')
		if !o.writeMapKeyHot(k, true) {
			o.writeMapKey(k, true)
		}
		o.encAnyMapValue(*(*any)(unsafe.Add(g, layout.elemsOff+slot0*layout.elemStride)))
		if o.err == nil {
			o.writeByte('}')
		}
		return true
	}
	if occupied == 0 {
		return false
	}
	slot1 := uintptr(bits.TrailingZeros64(occupied) >> 3)
	occupied &= occupied - 1
	if occupied != 0 {
		return false
	}
	k0 := *(*string)(unsafe.Add(g, layout.keysOff+slot0*layout.keyStride))
	k1 := *(*string)(unsafe.Add(g, layout.keysOff+slot1*layout.keyStride))
	v0 := *(*any)(unsafe.Add(g, layout.elemsOff+slot0*layout.elemStride))
	v1 := *(*any)(unsafe.Add(g, layout.elemsOff+slot1*layout.elemStride))
	if keyLess(k1, k0) {
		k0, k1 = k1, k0
		v0, v1 = v1, v0
	}
	o.writeByte('{')
	if !o.writeMapKeyHot(k0, true) {
		o.writeMapKey(k0, true)
	}
	o.encAnyMapValue(v0)
	if o.err != nil {
		return true
	}
	if !o.writeMapKeyHot(k1, false) {
		o.writeMapKey(k1, false)
	}
	o.encAnyMapValue(v1)
	if o.err == nil {
		o.writeByte('}')
	}
	return true
}

// encStringAnyGroupSmall writes a map of three to eight entries that live in
// the single group g. It reports false when the group does not hold exactly n
// entries, which leaves the output untouched for the fallback.
func (o *marshalOut) encStringAnyGroupSmall(g unsafe.Pointer,
	n int) bool {
	occupied := ^(*(*uint64)(g)) & 0x8080808080808080
	if bits.OnesCount64(occupied) != n {
		return false
	}
	var recs [8]uint64
	smallGroupRecs(g, &recs, occupied)
	layout := stringAnyMapInfo
	var keys [8]string
	var vals [8]any
	if stringAnyMapStride32 {
		for i := range n {
			off := uintptr(recs[i]&7) << 5
			keys[i] = *(*string)(unsafe.Add(g, 8+off))
			vals[i] = *(*any)(unsafe.Add(g, 24+off))
		}
	} else {
		for i := range n {
			slot := uintptr(recs[i] & 7)
			keys[i] = *(*string)(unsafe.Add(g,
				layout.keysOff+slot*layout.keyStride))
			vals[i] = *(*any)(unsafe.Add(g,
				layout.elemsOff+slot*layout.elemStride))
		}
	}
	o.writeByte('{')
	for i := range n {
		k := keys[i]
		if !o.writeMapKeyHot(k, i == 0) {
			o.writeMapKey(k, i == 0)
		}
		o.encAnyMapValue(vals[i])
		if o.err != nil {
			break
		}
	}
	if o.err == nil {
		o.writeByte('}')
	}
	return true
}

// encStringAnyMapSlots writes the map entries that the slot pointers refer to,
// in key order. It reports false before it writes anything when the walk is
// not reliable or the map layout is not the stride-32 layout.
func (o *marshalOut) encStringAnyMapSlots(x map[string]any, n int) bool {
	if !stringAnyMapStride32 {
		return false
	}
	// Small and medium maps keep their slot pointers on the stack, where
	// pointer stores need no write barrier while the collector runs.
	var stackAddrs [64]uintptr
	var addrs []uintptr
	addrBase := o.mapAddrsOff
	if n <= len(stackAddrs) {
		addrs = stackAddrs[:n:n]
	} else {
		addrs = o.mapAddrScratch(n)
	}
	packedBase := o.packedOff
	var stack [16]uint64
	var recs []uint64
	if n <= len(stack) {
		recs = stack[:n:n]
	} else {
		recs = o.packedRecs(n)
	}
	p7 := n <= packed7Limit
	if collectStringAnyAddrs(x, addrs, recs, p7) != n {
		o.packedOff = packedBase
		o.mapAddrsOff = addrBase
		return false
	}
	var mask uint64 = packedKeyIndexMask
	if p7 {
		mask = 0x3f
		sortPackedAddr7(recs, addrs)
	} else {
		sortPackedRecords(recs)
		fixPackedAddrTies(recs, addrs)
	}
	fi := o.pushAnyFrame(x, n)
	o.writeByte('{')
	for i, rec := range recs {
		var key string
		var val any
		if o.mapFrames[fi].snapped {
			e := &o.mapFrames[fi].snap[i]
			key, val = e.key, e.val
		} else {
			slotPtr := slotAddrAt(addrs, rec&mask)
			key = *(*string)(slotPtr)
			val = *(*any)(unsafe.Add(slotPtr, 16))
		}
		if !o.writeMapKeyHot(key, i == 0) {
			o.writeMapKey(key, i == 0)
		}
		o.encAnyMapValue(val)
		if o.err != nil {
			break
		}
	}
	if o.err == nil {
		o.writeByte('}')
	}
	o.popAnyFrame(fi)
	o.packedOff = packedBase
	o.mapAddrsOff = addrBase
	runtime.KeepAlive(x)
	return true
}

// encStringAnyMapRange writes x from entries that a range loop collects and
// sorts by key text.
func (o *marshalOut) encStringAnyMapRange(x map[string]any, n int) {
	nEnt := 0
	base := o.anySortOff
	entries := o.mapAnyScratch(n)
	for k, vv := range x {
		if nEnt == n {
			break
		}
		entries[nEnt] = mapAnyEntry{key: k, val: vv}
		nEnt++
	}
	entries = entries[:nEnt]
	sortAnyEntries(entries)
	o.writeByte('{')
	for i := range entries {
		e := &entries[i]
		if !o.writeMapKeyHot(e.key, i == 0) {
			o.writeMapKey(e.key, i == 0)
		}
		o.encAnyMapValue(e.val)
		if o.err != nil {
			break
		}
	}
	if o.err == nil {
		o.writeByte('}')
	}
	clear(entries)
	o.anySortOff = base
}

func (o *marshalOut) encAnyMapValue(vv any) {
	hdr := (*efaceHeader)(unsafe.Pointer(&vv))
	switch hdr.typ {
	case nil:
		o.writeNull()
	case efaceStringType:
		o.writeString(*(*string)(hdr.data))
	case efaceFloat64Type:
		o.writeFloat64(*(*float64)(hdr.data))
	case efaceStringAnyMapType:
		o.encStringAnyMap(*(*map[string]any)(unsafe.Pointer(&hdr.data)))
	case efaceAnySliceType:
		o.encAnySlice(*(*[]any)(hdr.data))
	case efaceBoolType:
		o.writeBool(*(*bool)(hdr.data))
	default:
		o.writeAny(vv)
	}
}

func (o *marshalOut) encAnySlice(x []any) {
	if x == nil {
		o.writeNull()
		return
	}
	o.writeByte('[')
	for i, e := range x {
		if i > 0 {
			o.writeByte(',')
		}
		switch w := e.(type) {
		case string:
			o.writeString(w)
		case float64:
			o.writeFloat64(w)
		case map[string]any:
			o.encStringAnyMap(w)
		case []any:
			o.encAnySlice(w)
		case bool:
			o.writeBool(w)
		case nil:
			o.writeNull()
		default:
			o.writeAny(e)
		}
		if o.err != nil {
			return
		}
	}
	o.writeByte(']')
}

// writeValueAny encodes a dynamic value through its cached plan and does not
// box it into reflect.Value methods.
func (o *marshalOut) writeValueAny(v any) {
	o.writeValueTyped(v, reflect.TypeOf(v))
}

// writeValueTyped encodes v whose dynamic type is typ.
func (o *marshalOut) writeValueTyped(v any, typ reflect.Type) {
	p := marshalPlanFor(typ)
	if len(o.mapFrames) != 0 && !planPure(p) {
		o.beforeUserCode()
	}
	hdr := (*efaceHeader)(unsafe.Pointer(&v))
	if p.kind == reflect.Pointer {
		if hdr.data == nil {
			o.writeNull()
			return
		}
		if p.op == opPointer {
			o.encPlan(p.elemPlan, hdr.data, true)
			return
		}
		o.encPtrPlan(p, hdr.data)
		return
	}
	if p.direct {
		word := hdr.data
		o.encPlan(p, unsafe.Pointer(&word), false)
		return
	}
	o.encPlan(p, hdr.data, false)
}

func (o *marshalOut) encIface(p *marshalPlan, base unsafe.Pointer) {
	if p.ifaceNonEmpty {
		o.encNonEmptyIface(p, base)
		return
	}
	hdr := (*efaceHeader)(base)
	switch hdr.typ {
	case nil:
		o.writeNull()
	case efaceStringType:
		o.writeString(*(*string)(hdr.data))
	case efaceFloat64Type:
		o.writeFloat64(*(*float64)(hdr.data))
	case efaceStringAnyMapType:
		o.encStringAnyMap(*(*map[string]any)(unsafe.Pointer(&hdr.data)))
	case efaceAnySliceType:
		o.encAnySlice(*(*[]any)(hdr.data))
	case efaceBoolType:
		o.writeBool(*(*bool)(hdr.data))
	default:
		o.writeValueAny(*(*any)(base))
	}
}

// encNonEmptyIface encodes an interface value whose static type has methods.
// Its first word is an itab. The encoder recovers the dynamic value through
// reflect and encodes it through the same dynamic dispatch as any.
func (o *marshalOut) encNonEmptyIface(p *marshalPlan, base unsafe.Pointer) {
	rv := reflect.NewAt(p.typ, base).Elem()
	if rv.IsNil() {
		o.writeNull()
		return
	}
	o.writeValueAny(rv.Interface())
}

func (o *marshalOut) encPlan(p *marshalPlan, base unsafe.Pointer, addrOK bool) {
	// A hook or text marshaler that declines the value falls through to the
	// structural op of the plan, which reuses the same dispatch switch.
	op := p.op
	for {
		switch op {
		case opString:
			o.writeString(*(*string)(base))
		case opBool:
			o.writeBool(*(*bool)(base))
		case opInt:
			o.writeInt(loadSigned(base, p.kind))
		case opUint:
			o.writeUint(loadUnsigned(base, p.kind))
		case opFloat64:
			o.writeFloat64(*(*float64)(base))
		case opFloat32:
			o.writeFloat32(*(*float32)(base))
		case opStruct:
			o.encStruct(base, p, addrOK)
		case opSlice:
			o.encSlice(base, p)
		case opArray:
			o.encArray(base, p, addrOK)
		case opMap:
			o.encMap(base, p)
		case opPointer:
			ptr := *(*unsafe.Pointer)(base)
			if ptr == nil {
				o.writeNull()
				return
			}
			o.encPlan(p.elemPlan, ptr, true)
		case opInterface:
			o.encIface(p, base)
		case opRaw:
			sh := *(*sliceHeader)(base)
			if sh.data == nil {
				o.writeNull()
				return
			}
			o.writeRawJSON(unsafe.Slice((*byte)(sh.data), sh.len))
		case opNumber:
			o.writeNumberLiteral(*(*string)(base))
		case opTime:
			o.writeTime(*(*time.Time)(base))
		case opTimePtr:
			ptr := *(*unsafe.Pointer)(base)
			if ptr == nil {
				o.writeNull()
				return
			}
			o.writeTime(*(*time.Time)(ptr))
		case opHook:
			if p.kind == reflect.Pointer && *(*unsafe.Pointer)(base) == nil {
				o.writeNull()
				return
			}
			if o.encHook(p, base, addrOK) {
				return
			}
			op = p.baseOp
			continue
		case opText:
			if p.kind == reflect.Pointer && *(*unsafe.Pointer)(base) == nil {
				o.writeNull()
				return
			}
			if o.encText(p, base, addrOK) {
				return
			}
			op = p.baseOp
			continue
		default:
			o.fail(errMarshalIncorrectType)
		}
		return
	}
}

// encPtrPlan encodes a non-nil pointer whose plan needs a hook or time path.
// It passes the pointed-to value directly so no pointer-sized wrapper escapes
// to the heap.
func (o *marshalOut) encPtrPlan(p *marshalPlan, ptr unsafe.Pointer) {
	switch p.op {
	case opTimePtr:
		o.writeTime(*(*time.Time)(ptr))
	case opHook:
		if o.encHookPtr(p, ptr) {
			return
		}
		o.encPlan(p.elemPlan, ptr, true)
	case opText:
		if o.encTextPtr(p, ptr) {
			return
		}
		o.encPlan(p.elemPlan, ptr, true)
	default:
		word := ptr
		o.encPlan(p, unsafe.Pointer(&word), true)
	}
}

// encHookPtr calls a marshal hook on the value pointed to by ptr.
func (o *marshalOut) encHookPtr(p *marshalPlan, ptr unsafe.Pointer) bool {
	rv := reflect.NewAt(p.elemPlan.typ, ptr)
	if p.valueRaw || p.valueJSON {
		if b, ok, err := hookOfValue(rv, p.valueRaw, p.valueJSON); ok {
			if err != nil {
				o.fail(err)
				return true
			}
			o.writeRawJSON(b)
			return true
		}
	}
	return false
}

// encTextPtr calls encoding.TextMarshaler on the value pointed to by ptr.
func (o *marshalOut) encTextPtr(p *marshalPlan, ptr unsafe.Pointer) bool {
	rv := reflect.NewAt(p.elemPlan.typ, ptr)
	if p.valueText {
		if tm, ok := reflect.TypeAssert[encoding.TextMarshaler](rv); ok {
			b, err := tm.MarshalText()
			if err != nil {
				o.fail(err)
				return true
			}
			o.writeJSONBytes(b)
			return true
		}
	}
	return false
}

func (o *marshalOut) encHook(p *marshalPlan, base unsafe.Pointer, addrOK bool) bool {
	if p.kind == reflect.Pointer {
		ptr := *(*unsafe.Pointer)(base)
		rv := reflect.NewAt(p.elemPlan.typ, ptr)
		if p.valueRaw || p.valueJSON {
			if b, ok, err := hookOfValue(rv,
				p.valueRaw, p.valueJSON); ok {
				if err != nil {
					o.fail(err)
					return true
				}
				o.writeRawJSON(b)
				return true
			}
		}
		return false
	}
	rv := reflect.NewAt(p.typ, base).Elem()
	if p.valueRaw || p.valueJSON || (p.addrRaw || p.addrJSON) && addrOK {
		target := rv.Addr()
		if b, ok, err := hookOfValue(target,
			p.valueRaw || p.addrRaw, p.valueJSON || p.addrJSON); ok {
			if err != nil {
				o.fail(err)
				return true
			}
			o.writeRawJSON(b)
			return true
		}
	}
	return false
}

func (o *marshalOut) encText(p *marshalPlan, base unsafe.Pointer, addrOK bool) bool {
	if p.kind == reflect.Pointer {
		ptr := *(*unsafe.Pointer)(base)
		rv := reflect.NewAt(p.elemPlan.typ, ptr)
		if p.valueText {
			if tm, ok := reflect.TypeAssert[encoding.TextMarshaler](rv); ok {
				b, err := tm.MarshalText()
				if err != nil {
					o.fail(err)
					return true
				}
				o.writeJSONBytes(b)
				return true
			}
		}
		return false
	}
	rv := reflect.NewAt(p.typ, base).Elem()
	if p.valueText || (p.addrText && addrOK) {
		if tm, ok := reflect.TypeAssert[encoding.TextMarshaler](rv.Addr()); ok {
			b, err := tm.MarshalText()
			if err != nil {
				o.fail(err)
				return true
			}
			o.writeJSONBytes(b)
			return true
		}
	}
	return false
}

// marshalOutPool recycles the encoder state of a Marshal call: its output
// buffer and its map scratch arena. Marshal returns an exact-sized copy of the
// result.
var marshalOutPool = sync.Pool{
	New: func() any {
		return &marshalOut{
			buf:   make([]byte, 0, 512),
			arena: make([]byte, 0, 1024),
		}
	},
}

const marshalPoolMaxCap = 8 << 20

func getMarshalOut(fast bool) *marshalOut {
	o := marshalOutPool.Get().(*marshalOut)
	o.buf = o.buf[:0]
	o.w = nil
	o.err = nil
	o.escapeHTML = !fast
	o.sortMapKeys = !fast
	o.fastStrings = fast
	o.rawVerbatim = fast
	o.arenaOff = 0
	o.anySortOff = 0
	o.slotSortOff = 0
	o.mapAddrsOff = 0
	o.keySortOff = 0
	o.packedOff = 0
	o.keyTextOff = 0
	o.unsnappedFrames = 0
	return o
}

func putMarshalOut(o *marshalOut) {
	if cap(o.buf) > marshalPoolMaxCap {
		o.buf = nil
	}
	o.buf = o.buf[:0]
	o.w = nil
	o.err = nil
	o.arena = o.arena[:cap(o.arena)]
	o.anySort = o.anySort[:cap(o.anySort)]
	o.slotSort = o.slotSort[:cap(o.slotSort)]
	o.mapAddrs = o.mapAddrs[:cap(o.mapAddrs)]
	o.mapFrames = o.mapFrames[:0]
	o.unsnappedFrames = 0
	o.keySort = o.keySort[:cap(o.keySort)]
	o.packed = o.packed[:cap(o.packed)]
	o.keyText = o.keyText[:cap(o.keyText)]
	marshalOutPool.Put(o)
}

// marshalPooled encodes v into a recycled scratch buffer and returns a
// right-sized copy of the result.
func marshalPooled(v any, fast bool) ([]byte, error) {
	o := getMarshalOut(fast)
	o.marshalValue(v)
	if o.err != nil {
		err := o.err
		putMarshalOut(o)
		return nil, err
	}
	res := make([]byte, len(o.buf))
	copy(res, o.buf)
	putMarshalOut(o)
	return res, nil
}

// marshalValue writes the encoding of v into o.buf. Typed slices with a
// specialised writer bypass the plan walk. Pointers, structs, and arrays go
// directly through the plan so no chained type switch runs first.
func (o *marshalOut) marshalValue(v any) {
	if v == nil {
		o.writeNull()
		return
	}
	typ := reflect.TypeOf(v)
	switch typ.Kind() {
	case reflect.Pointer, reflect.Struct, reflect.Array:
		o.writeValueTyped(v, typ)
		return
	case reflect.Map:
		o.writeAny(v)
		return
	}
	switch x := v.(type) {
	case []uint16:
		if x == nil {
			o.buf = append(o.buf, "null"...)
			return
		}
		o.sliceOut(marshalUnsigned16Slice(o.buf, x))
		return
	case []int64:
		if x == nil {
			o.buf = append(o.buf, "null"...)
			return
		}
		o.sliceOut(marshalSignedSlice(o.buf, x, 21))
		return
	case []uint64:
		if x == nil {
			o.buf = append(o.buf, "null"...)
			return
		}
		o.sliceOut(marshalUnsignedSlice(o.buf, x, 21))
		return
	case []int32:
		if x == nil {
			o.buf = append(o.buf, "null"...)
			return
		}
		o.sliceOut(marshalSignedSlice(o.buf, x, 12))
		return
	case []int16:
		if x == nil {
			o.buf = append(o.buf, "null"...)
			return
		}
		o.sliceOut(marshalSignedSlice(o.buf, x, 7))
		return
	case []int8:
		if x == nil {
			o.buf = append(o.buf, "null"...)
			return
		}
		o.sliceOut(marshalSignedSlice(o.buf, x, 5))
		return
	case []int:
		if x == nil {
			o.buf = append(o.buf, "null"...)
			return
		}
		if unsafe.Sizeof(int(0)) == 8 {
			o.sliceOut(marshalSignedSlice(o.buf, x, 21))
		} else {
			o.sliceOut(marshalSignedSlice(o.buf, x, 12))
		}
		return
	case []uint32:
		if x == nil {
			o.buf = append(o.buf, "null"...)
			return
		}
		o.sliceOut(marshalUnsignedSlice(o.buf, x, 11))
		return
	case []uint:
		if x == nil {
			o.buf = append(o.buf, "null"...)
			return
		}
		if unsafe.Sizeof(uint(0)) == 8 {
			o.sliceOut(marshalUnsignedSlice(o.buf, x, 21))
		} else {
			o.sliceOut(marshalUnsignedSlice(o.buf, x, 11))
		}
		return
	case []uintptr:
		if x == nil {
			o.buf = append(o.buf, "null"...)
			return
		}
		o.sliceOut(marshalUnsignedSlice(o.buf, x, 21))
		return
	case []float64:
		if x == nil {
			o.buf = append(o.buf, "null"...)
			return
		}
		o.sliceOut(marshalFloat64Slice(o.buf, x))
		return
	case []float32:
		if x == nil {
			o.buf = append(o.buf, "null"...)
			return
		}
		o.sliceOut(marshalFloat32Slice(o.buf, x))
		return
	case []string:
		if x == nil {
			o.buf = append(o.buf, "null"...)
			return
		}
		if o.fastStrings {
			o.sliceOut(marshalStringSliceRaw(o.buf, x))
		} else {
			o.sliceOut(marshalStringSlice(o.buf, x, o.escapeHTML))
		}
		return
	case []bool:
		if x == nil {
			o.buf = append(o.buf, "null"...)
			return
		}
		o.sliceOut(marshalBoolSlice(o.buf, x))
		return
	case []byte:
		if x == nil {
			o.buf = append(o.buf, "null"...)
			return
		}
		o.buf = appendBase64(o.buf, x)
		return
	}
	o.writeAny(v)
}

// sliceOut installs the result of a specialised slice writer on o.
func (o *marshalOut) sliceOut(out []byte, err error) {
	o.buf = out
	if err != nil {
		o.fail(err)
	}
}
