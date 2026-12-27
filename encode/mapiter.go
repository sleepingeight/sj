package encode

import (
	"math/bits"
	"reflect"
	"strconv"
	"sync"
	"unsafe"
)

// The runtime Swiss-table map layout in Go 1.27. When the code iterates a map
// with the range statement, the runtime initializes an iterator and draws two
// random seeds per map. That setup dominates encoding for data sets with many
// small map[string]any values. A direct walk of the groups produces the same
// entries without the per-map iterator setup. At startup the code checks the
// layout against real maps. On any mismatch, encoding falls back to range.

type runtimeTypePrefix struct {
	size       uintptr
	ptrBytes   uintptr
	hash       uint32
	tflag      uint8
	align      uint8
	fieldAlign uint8
	kind       uint8
	equal      uintptr
	gcData     unsafe.Pointer
	str        int32
	ptrToThis  int32
}

type runtimeMapTypeInfo struct {
	runtimeTypePrefix
	key        unsafe.Pointer
	elem       unsafe.Pointer
	group      unsafe.Pointer
	hasher     uintptr
	groupSize  uintptr
	keysOff    uintptr
	keyStride  uintptr
	elemsOff   uintptr
	elemStride uintptr
	elemOff    uintptr
	flags      uint32
}

type runtimeMapHeader struct {
	used              uint64
	seed              uintptr
	dirPtr            unsafe.Pointer
	dirLen            int
	globalDepth       uint8
	globalShift       uint8
	writing           uint8
	tombstonePossible bool
	clearSeq          uint64
}

type runtimeMapTable struct {
	used             uint16
	capacity         uint16
	growthLeft       uint16
	localDepth       uint8
	index            int
	groupsData       unsafe.Pointer
	groupsLengthMask uint64
}

type stringAnyMapLayout struct {
	groupSize  uintptr
	keysOff    uintptr
	keyStride  uintptr
	elemsOff   uintptr
	elemStride uintptr
}

type interfaceHeaderMirror struct {
	itab unsafe.Pointer
	data unsafe.Pointer
}

// mapLayoutInfo is the part of the runtime map type descriptor that a direct
// walk of a typed map needs. The runtime stores indirect keys and elements as
// a pointer to the key or to the element in the slot.
type mapLayoutInfo struct {
	groupSize    uintptr
	keysOff      uintptr
	keyStride    uintptr
	elemsOff     uintptr
	elemStride   uintptr
	indirectKey  bool
	indirectElem bool
}

// mapLayoutEntry wraps a cached map layout so the code can store an absent
// layout in a sync.Map without a nil value.
type mapLayoutEntry struct {
	info *mapLayoutInfo
}

var mapLayoutCache sync.Map // map[reflect.Type]mapLayoutEntry

// mapLayoutFor returns the Swiss-table layout of the concrete map type t, or
// nil when the direct walk does not apply to it.
func mapLayoutFor(t reflect.Type) *mapLayoutInfo {
	if v, ok := mapLayoutCache.Load(t); ok {
		return v.(mapLayoutEntry).info
	}
	info := buildMapLayout(t)
	mapLayoutCache.Store(t, mapLayoutEntry{info: info})
	return info
}

// buildMapLayout reads the runtime map type descriptor of t and checks that
// its group layout is usable. The direct walk shares the group constants that
// startup validates for map[string]any.
func buildMapLayout(t reflect.Type) *mapLayoutInfo {
	if !stringAnyMapFast || t.Kind() != reflect.Map {
		return nil
	}
	mt := (*runtimeMapTypeInfo)((*interfaceHeaderMirror)(unsafe.Pointer(&t)).data)
	if mt == nil || mt.kind != 21 /* Map */ || mt.groupSize < 8 ||
		mt.keyStride == 0 || mt.elemStride == 0 {
		return nil
	}
	indirectKey := mt.flags&(1<<2 /* MapIndirectKey */) != 0
	indirectElem := mt.flags&(1<<3 /* MapIndirectElem */) != 0
	keySlot := t.Key().Size()
	if indirectKey {
		keySlot = unsafe.Sizeof(uintptr(0))
	}
	elemSlot := t.Elem().Size()
	if indirectElem {
		elemSlot = unsafe.Sizeof(uintptr(0))
	}
	if mt.keysOff < 8 || mt.elemsOff < 8 || mt.keyStride < keySlot ||
		mt.elemStride < elemSlot ||
		mt.keysOff+7*mt.keyStride+keySlot > mt.groupSize ||
		mt.elemsOff+7*mt.elemStride+elemSlot > mt.groupSize {
		return nil
	}
	return &mapLayoutInfo{
		groupSize:    mt.groupSize,
		keysOff:      mt.keysOff,
		keyStride:    mt.keyStride,
		elemsOff:     mt.elemsOff,
		elemStride:   mt.elemStride,
		indirectKey:  indirectKey,
		indirectElem: indirectElem,
	}
}

// typedMapKeyKind reports whether the code can read keys of kind k straight
// from a map slot and resolve them to key text without reflection.
func typedMapKeyKind(k reflect.Kind) bool {
	switch k {
	case reflect.String,
		reflect.Int, reflect.Int8, reflect.Int16, reflect.Int32, reflect.Int64,
		reflect.Uint, reflect.Uint8, reflect.Uint16, reflect.Uint32,
		reflect.Uint64, reflect.Uintptr:
		return true
	}
	return false
}

// planPure reports whether the encoder can call user code while it encodes a
// value described by p. User code is a hook, a TextMarshaler, or an interface
// dispatch. When it cannot, a typed map may encode its values in place.
// Nothing can then mutate the map while the code writes its entries. An outer
// map frame needs no snapshot before the encoder writes the value.
func planPure(p *marshalPlan) bool {
	if p == nil {
		return false
	}
	switch p.pureState.Load() {
	case 1:
		return true
	case 2:
		return false
	}
	pure := planPureWalk(p, make(map[*marshalPlan]uint8))
	if pure {
		p.pureState.Store(1)
	} else {
		p.pureState.Store(2)
	}
	return pure
}

// planPureWalk resolves plan purity depth first. In the state map, 1 marks a
// plan on the current path, 2 marks a pure plan, and 3 marks an impure plan.
// A plan full of data fields with cycles and no hook is pure.
func planPureWalk(p *marshalPlan, state map[*marshalPlan]uint8) bool {
	if p == nil {
		return false
	}
	switch state[p] {
	case 1:
		return true
	case 2:
		return true
	case 3:
		return false
	}
	state[p] = 1
	if !planPureVisit(p, state) {
		state[p] = 3
		return false
	}
	state[p] = 2
	return true
}

// planPureVisit inspects the children of one plan.
func planPureVisit(p *marshalPlan, state map[*marshalPlan]uint8) bool {
	switch p.op {
	case opBool, opInt, opUint, opFloat32, opFloat64, opString, opRaw, opNumber:
		return true
	case opInterface, opHook, opText, opTime, opTimePtr:
		return false
	case opPointer, opSlice, opArray:
		return planPureWalk(p.elemPlan, state)
	case opStruct:
		for i := range p.fields {
			f := &p.fields[i]
			if f.omitZero && f.zeroMode != zeroModeReflect {
				return false
			}
			if !planPureWalk(f.plan, state) {
				return false
			}
		}
		return true
	case opMap:
		if p.mapKeyText {
			return false
		}
		switch p.mapKeyKind {
		case reflect.String,
			reflect.Int, reflect.Int8, reflect.Int16, reflect.Int32, reflect.Int64,
			reflect.Uint, reflect.Uint8, reflect.Uint16, reflect.Uint32,
			reflect.Uint64, reflect.Uintptr:
		default:
			return false
		}
		return planPureWalk(p.elemPlan, state)
	}
	return false
}

// stringAnyMapFast reports whether the direct group walk is safe for this
// build and maps to stringAnyMapInfo.
var stringAnyMapFast = false
var stringAnyMapInfo stringAnyMapLayout

// stringAnyMapStride32 reports whether stringAnyMapInfo matches the layout
// whose fixed offsets let the collector use shifts instead of multiplies.
var stringAnyMapStride32 = false

func init() {
	if unsafe.Sizeof(uintptr(0)) != 8 ||
		unsafe.Sizeof(runtimeMapHeader{}) != 48 ||
		unsafe.Sizeof(runtimeMapTable{}) != 32 {
		return
	}
	rt := reflect.TypeFor[map[string]any]()
	mt := (*runtimeMapTypeInfo)((*interfaceHeaderMirror)(unsafe.Pointer(&rt)).data)
	if mt == nil || mt.kind != 21 /* Map */ || mt.flags&(1<<2|1<<3) != 0 {
		return
	}
	if mt.groupSize < 8 || mt.keysOff >= mt.groupSize || mt.elemsOff >= mt.groupSize ||
		mt.keyStride < 16 || mt.elemStride < 16 {
		return
	}
	layout := stringAnyMapLayout{
		groupSize:  mt.groupSize,
		keysOff:    mt.keysOff,
		keyStride:  mt.keyStride,
		elemsOff:   mt.elemsOff,
		elemStride: mt.elemStride,
	}
	if !verifyStringAnyMapLayout(layout) {
		return
	}
	stringAnyMapInfo = layout
	stringAnyMapFast = true
	stringAnyMapStride32 = layout.keysOff == 8 && layout.keyStride == 32 &&
		layout.elemsOff == 24 && layout.elemStride == 32
}

func verifyStringAnyMapLayout(layout stringAnyMapLayout) (ok bool) {
	defer func() {
		if recover() != nil {
			ok = false
		}
	}()
	for _, n := range []int{1, 5, 9, 37, 130, 1500} {
		m := make(map[string]any, n)
		for i := range n {
			m[strconv.Itoa(i)] = i
		}
		if n%2 == 1 {
			removed := 0
			for k := range m {
				if removed < n/3 {
					delete(m, k)
					removed++
				}
			}
		}
		seen := make(map[string]any, len(m))
		if !walkStringAnyMap(m, layout, func(k string, v any) {
			seen[k] = v
		}) {
			return false
		}
		if len(seen) != len(m) {
			return false
		}
		for k, v := range m {
			if sv, found := seen[k]; !found || sv != v {
				return false
			}
		}
	}
	return true
}

// mapSlotEntry pairs one entry key with a snapshot of its value. The code can
// then write the entry after it orders the keys without a second read of map
// storage. A value hook may mutate the map while the encoder runs.
type mapSlotEntry struct {
	key string
	val any
}

// singleGroup returns the group pointer when the entries of x all live in one
// group, which lets the caller skip the table walk. It reports false for maps
// with a directory or a header that does not match len(x).
func singleStringAnyGroup(x map[string]any) (unsafe.Pointer, bool) {
	if !stringAnyMapFast || len(x) == 0 {
		return nil, false
	}
	mh := (*runtimeMapHeader)(*(*unsafe.Pointer)(unsafe.Pointer(&x)))
	if len(x) != int(mh.used) || mh.writing != 0 || mh.dirLen > 0 || mh.dirPtr == nil {
		return nil, false
	}
	return mh.dirPtr, true
}

// slotAddrAt reads the map slot address stored at addrs[idx]. The buffer
// holds raw addresses so writes into it need no write barrier. The map stays
// alive for the whole walk, so every address remains valid until the walk
// abandons the buffer.
func slotAddrAt(addrs []uintptr, idx uint64) unsafe.Pointer {
	return *(*unsafe.Pointer)(unsafe.Add(unsafe.Pointer(unsafe.SliceData(addrs)),
		uintptr(idx)*unsafe.Sizeof(uintptr(0))))
}

// collectStringAnyAddrs fills dst with pointers to the key slots of the
// entries of x. It fills recs with their packed order records and returns
// the count of entries that it recorded. It applies to the stride-32 layout
// whose value sits sixteen bytes above its key. A count that differs from
// len(dst) tells the caller to fall back to a range loop.
func collectStringAnyAddrs(x map[string]any, dst []uintptr,
	recs []uint64, p7 bool) int {
	if !stringAnyMapStride32 || len(x) == 0 {
		return 0
	}
	mh := (*runtimeMapHeader)(*(*unsafe.Pointer)(unsafe.Pointer(&x)))
	if len(x) != int(mh.used) || mh.writing != 0 {
		return 0
	}
	layout := stringAnyMapInfo
	limit := len(dst)
	if recs != nil {
		limit = min(limit, len(recs))
	}
	count := 0
	if mh.dirLen <= 0 {
		if mh.dirPtr == nil {
			return 0
		}
		return collectStringAnyAddrGroup(mh.dirPtr, dst, recs, p7, count, limit)
	}
	var lastTab unsafe.Pointer
	for di := 0; di < mh.dirLen && count < limit; di++ {
		tptr := *(*unsafe.Pointer)(unsafe.Add(mh.dirPtr,
			uintptr(di)*unsafe.Sizeof(uintptr(0))))
		if tptr == nil {
			return 0
		}
		if tptr == lastTab {
			continue
		}
		lastTab = tptr
		tab := (*runtimeMapTable)(tptr)
		for gi := uint64(0); ; gi++ {
			count = collectStringAnyAddrGroup(
				unsafe.Add(tab.groupsData, uintptr(gi)*layout.groupSize),
				dst, recs, p7, count, limit)
			if gi == tab.groupsLengthMask || count == limit {
				break
			}
		}
	}
	return count
}

// collectStringAnyAddrGroup records pointers to the occupied key slots of one
// group in dst and their packed order records in recs, and returns the new
// count. It stops at limit so a layout mismatch can never write past the
// caller's slices.
func collectStringAnyAddrGroup(g unsafe.Pointer, dst []uintptr,
	recs []uint64, p7 bool, count, limit int) int {
	occupied := ^(*(*uint64)(g)) & 0x8080808080808080
	if p7 {
		for occupied != 0 && count < limit {
			slot := uintptr(bits.TrailingZeros64(occupied) >> 3)
			occupied &= occupied - 1
			slotPtr := unsafe.Add(g, 8+slot<<5)
			dst[count] = uintptr(slotPtr)
			if recs != nil {
				k := *(*string)(slotPtr)
				var p uint64
				switch {
				case len(k) >= 8:
					p = loadBE64(k, 0)
				case len(k) >= 4:
					p = keyPrefix8Mid(k)
				default:
					p = keyPrefix8Low(k)
				}
				recs[count] = (p>>2)&packed7KeyMask | uint64(count)
			}
			count++
		}
		return count
	}
	for occupied != 0 && count < limit {
		slot := uintptr(bits.TrailingZeros64(occupied) >> 3)
		occupied &= occupied - 1
		slotPtr := unsafe.Add(g, 8+slot<<5)
		dst[count] = uintptr(slotPtr)
		if recs != nil {
			k := *(*string)(slotPtr)
			recs[count] = packMapKey(k, count)
		}
		count++
	}
	return count
}

func walkStringAnyMap(x map[string]any, layout stringAnyMapLayout, yield func(string, any)) bool {
	if len(x) == 0 {
		return true
	}
	if len(x) != int((*runtimeMapHeader)(*(*unsafe.Pointer)(unsafe.Pointer(&x))).used) {
		return false
	}
	mh := (*runtimeMapHeader)(*(*unsafe.Pointer)(unsafe.Pointer(&x)))
	if mh.dirLen <= 0 {
		walkStringAnyGroup(mh.dirPtr, layout, yield)
		return true
	}
	var lastTab unsafe.Pointer
	for di := 0; di < mh.dirLen; di++ {
		tptr := *(*unsafe.Pointer)(unsafe.Add(mh.dirPtr, uintptr(di)*unsafe.Sizeof(uintptr(0))))
		if tptr == nil {
			return false
		}
		if tptr == lastTab {
			continue
		}
		lastTab = tptr
		tab := (*runtimeMapTable)(tptr)
		groups := tab.groupsData
		mask := tab.groupsLengthMask
		for gi := uint64(0); ; gi++ {
			walkStringAnyGroup(unsafe.Add(groups, uintptr(gi)*layout.groupSize), layout, yield)
			if gi == mask {
				break
			}
		}
	}
	return true
}

func walkStringAnyGroup(g unsafe.Pointer, layout stringAnyMapLayout, yield func(string, any)) {
	ctrls := *(*uint64)(g)
	occupied := ^ctrls & 0x8080808080808080
	for occupied != 0 {
		slot := uintptr(bits.TrailingZeros64(occupied) >> 3)
		occupied &= occupied - 1
		key := *(*string)(unsafe.Add(g, layout.keysOff+slot*layout.keyStride))
		elem := *(*any)(unsafe.Add(g, layout.elemsOff+slot*layout.elemStride))
		yield(key, elem)
	}
}

// collectTypedMapSlots fills dst with the entries of the typed map whose
// header is mh and returns how many it recorded. The code reads keys straight
// from the table slots and formats integer keys onto the key text stack of the
// encoder. Values stay in place in their map slots, and the caller may do this
// only for plans that run no user code. A count that differs from len(dst)
// tells the caller to fall back to a range loop.
func (o *marshalOut) collectTypedMapSlots(mh *runtimeMapHeader,
	p *marshalPlan, layout *mapLayoutInfo, dst []mapReflectEntry) int {
	if mh.dirLen <= 0 {
		if mh.dirPtr == nil {
			return 0
		}
		return o.collectTypedMapGroup(mh.dirPtr, p, layout, dst, 0)
	}
	count := 0
	var lastTab unsafe.Pointer
	for di := 0; di < mh.dirLen && count < len(dst); di++ {
		tptr := *(*unsafe.Pointer)(unsafe.Add(mh.dirPtr,
			uintptr(di)*unsafe.Sizeof(uintptr(0))))
		if tptr == nil {
			return 0
		}
		if tptr == lastTab {
			continue
		}
		lastTab = tptr
		tab := (*runtimeMapTable)(tptr)
		for gi := uint64(0); ; gi++ {
			count = o.collectTypedMapGroup(
				unsafe.Add(tab.groupsData, uintptr(gi)*layout.groupSize),
				p, layout, dst, count)
			if gi == tab.groupsLengthMask || count == len(dst) {
				break
			}
		}
	}
	return count
}

// collectTypedMapGroup records the occupied slots of one group in dst and
// returns the new count. It stops at len(dst) so a layout mismatch can never
// write past the caller's slice.
func (o *marshalOut) collectTypedMapGroup(g unsafe.Pointer,
	p *marshalPlan, layout *mapLayoutInfo, dst []mapReflectEntry,
	count int) int {
	ctrls := *(*uint64)(g)
	occupied := ^ctrls & 0x8080808080808080
	for occupied != 0 && count < len(dst) {
		slot := uintptr(bits.TrailingZeros64(occupied) >> 3)
		occupied &= occupied - 1
		kptr, vptr := mapSlotAddrs(g, layout, slot)
		var text string
		switch p.mapKeyKind {
		case reflect.String:
			text = *(*string)(kptr)
		case reflect.Int, reflect.Int8, reflect.Int16, reflect.Int32,
			reflect.Int64:
			text = o.intKeyText(loadSigned(kptr, p.mapKeyKind))
		default:
			text = o.uintKeyText(loadUnsigned(kptr, p.mapKeyKind))
		}
		dst[count] = mapReflectEntry{key: text, vptr: vptr}
		count++
	}
	return count
}

// mapSlotAddrs returns the key and value pointers of one table slot. When
// the runtime stores a key or value indirectly, the slot holds a pointer to
// the key or value.
func mapSlotAddrs(g unsafe.Pointer, layout *mapLayoutInfo,
	slot uintptr) (kptr, vptr unsafe.Pointer) {
	kptr = unsafe.Add(g, layout.keysOff+slot*layout.keyStride)
	if layout.indirectKey {
		kptr = *(*unsafe.Pointer)(kptr)
	}
	vptr = unsafe.Add(g, layout.elemsOff+slot*layout.elemStride)
	if layout.indirectElem {
		vptr = *(*unsafe.Pointer)(vptr)
	}
	return kptr, vptr
}
