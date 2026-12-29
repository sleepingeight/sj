package encode

import (
	"encoding"
	"encoding/binary"
	"math/bits"
	"reflect"
	"slices"
	"unsafe"

	"github.com/sleepingeight/sj/internal/number"
)

// mapAnyEntry pairs a string map key with its value while the encoder writes
// a map[string]any in key order.
type mapAnyEntry struct {
	key string
	val any
}

// mapReflectEntry pairs the resolved key text of a typed map entry with the
// scratch slot that holds its raw key and value bytes.
type mapReflectEntry struct {
	key  string
	vptr unsafe.Pointer
}

const (
	// smallMapSortLimit is the entry count where insertion sort costs less than
	// the generic sort.
	smallMapSortLimit = 12
	// insertSortLimit is the entry count where insertion sort of packed order
	// records beats the generic sort.
	insertSortLimit = 64
	// packedKeyIndexMask selects the entry index that a packed order record holds;
	// the bits above it hold the key prefix.
	packedKeyIndexMask = 0xffff
	// packedKeyMask selects the key prefix that a packed order record holds.
	packedKeyMask = uint64(0xffffffffffff0000)
	// packed7Limit is the largest entry count that fits the six index bits of a
	// compact seven-byte-prefix order record.
	packed7Limit = 64
	// packed7KeyMask selects the seven-byte key prefix that a compact order
	// record holds.
	packed7KeyMask = ^uint64(0x3f)
)

// compareShort orders two byte strings by their bytes. It compares four bytes
// at a time when both strings are long enough. It compares single bytes
// otherwise, so short keys never reach the runtime string compare.
func compareShort(a, b string) int {
	la, lb := len(a), len(b)
	m := min(la, lb)
	i := 0
	for ; i+8 <= m; i += 8 {
		wa := loadBE64(a, i)
		wb := loadBE64(b, i)
		if wa != wb {
			if wa < wb {
				return -1
			}
			return 1
		}
	}
	if i+4 <= m {
		wa := loadBE32(a, i)
		wb := loadBE32(b, i)
		if wa != wb {
			if wa < wb {
				return -1
			}
			return 1
		}
		i += 4
	}
	for ; i < m; i++ {
		ca, cb := a[i], b[i]
		if ca != cb {
			if ca < cb {
				return -1
			}
			return 1
		}
	}
	if la < lb {
		return -1
	}
	if la > lb {
		return 1
	}
	return 0
}

// keyLess orders map keys the way encoding/json does: by the bytes of the
// resolved key text. For keys of eight bytes or more, the code compares eight
// bytes at a time and then compares the rest.
func keyLess(a, b string) bool {
	if len(a) >= 8 && len(b) >= 8 {
		wa := loadBE64(a, 0)
		wb := loadBE64(b, 0)
		if wa != wb {
			return wa < wb
		}
		return compareShort(a[8:], b[8:]) < 0
	}
	return compareShort(a, b) < 0
}

// keyLessAfter6 orders two keys that share their first six key-prefix bytes.
// It resumes the comparison at byte six, eight bytes at a time when both keys
// are long enough. It compares the suffixes after byte six otherwise.
func keyLessAfter6(a, b string) bool {
	if len(a) >= 14 && len(b) >= 14 {
		wa := loadBE64(a, 6)
		wb := loadBE64(b, 6)
		if wa != wb {
			return wa < wb
		}
		return compareShort(a[14:], b[14:]) < 0
	}
	if len(a) >= 6 && len(b) >= 6 {
		return compareShort(a[6:], b[6:]) < 0
	}
	return compareShort(a, b) < 0
}

// loadBE64 reads eight bytes of s at off in big-endian order. The caller
// guarantees len(s) >= off+8.
func loadBE64(s string, off int) uint64 {
	b := unsafe.Slice((*byte)(unsafe.Add(unsafe.Pointer(unsafe.StringData(s)), off)), 8)
	return binary.BigEndian.Uint64(b)
}

// loadBE32 reads four bytes of s at off in big-endian order.
func loadBE32(s string, off int) uint32 {
	b := unsafe.Slice((*byte)(unsafe.Add(unsafe.Pointer(unsafe.StringData(s)), off)), 4)
	return binary.BigEndian.Uint32(b)
}

// loadBE16 reads two bytes of s at off in big-endian order.
func loadBE16(s string, off int) uint16 {
	b := unsafe.Slice((*byte)(unsafe.Add(unsafe.Pointer(unsafe.StringData(s)), off)), 2)
	return binary.BigEndian.Uint16(b)
}

// compareKeyText orders map keys the way encoding/json does: by the bytes of
// the resolved key text.
func compareKeyText(a, b string) int {
	if len(a) >= 8 && len(b) >= 8 {
		wa := loadBE64(a, 0)
		wb := loadBE64(b, 0)
		if wa < wb {
			return -1
		}
		if wa > wb {
			return 1
		}
		return compareShort(a[8:], b[8:])
	}
	return compareShort(a, b)
}

// keyPrefix8 returns the first eight bytes of s in big-endian order, zero
// padded. A prefix compare agrees with a full key compare whenever the
// prefixes differ; equal prefixes fall back to the full keys.
func keyPrefix8(s string) uint64 {
	if len(s) >= 8 {
		return loadBE64(s, 0)
	}
	if len(s) >= 4 {
		return keyPrefix8Mid(s)
	}
	return keyPrefix8Low(s)
}

// keyPrefix8Mid returns the zero-padded big-endian prefix of a key whose
// length is between four and seven bytes.
func keyPrefix8Mid(s string) uint64 {
	l := len(s)
	w := uint64(loadBE32(s, 0)) << 32
	if l == 4 {
		return w
	}
	return w | uint64(loadBE32(s, l-4)<<(uint(8-l)*8))
}

// keyPrefix8Low returns the zero-padded big-endian prefix of a key shorter
// than four bytes.
func keyPrefix8Low(s string) uint64 {
	switch len(s) {
	case 3:
		return uint64(s[0])<<56 | uint64(s[1])<<48 | uint64(s[2])<<40
	case 2:
		return uint64(loadBE16(s, 0)) << 48
	case 1:
		return uint64(s[0]) << 56
	}
	return 0
}

// keyPrefix6 packs the first six bytes of a key in big-endian order above the
// low index bits and pads with zeros. Prefix order agrees with key byte order
// whenever prefixes differ; equal prefixes fall back to the full key text.
func keyPrefix6(s string) uint64 {
	switch {
	case len(s) >= 8:
		return loadBE64(s, 0) & packedKeyMask
	case len(s) >= 4:
		p := uint64(loadBE32(s, 0)) << 32
		if len(s) >= 6 {
			p |= uint64(loadBE16(s, 4)) << 16
		} else if len(s) == 5 {
			p |= uint64(s[4]) << 24
		}
		return p
	case len(s) == 3:
		return uint64(s[0])<<56 | uint64(s[1])<<48 | uint64(s[2])<<40
	case len(s) == 2:
		return uint64(loadBE16(s, 0)) << 48
	case len(s) == 1:
		return uint64(s[0]) << 56
	}
	return 0
}

// packMapKey combines a key prefix with the entry index for the compact sort.
func packMapKey(key string, idx int) uint64 {
	return keyPrefix6(key) | uint64(idx)
}

// keyPrefix7 returns the first seven bytes of s in big-endian order above the
// low six bits and pads with zeros. Prefix order agrees with key byte order
// whenever prefixes differ; equal prefixes fall back to the full key text.
func keyPrefix7(s string) uint64 {
	if len(s) >= 8 {
		return (loadBE64(s, 0) >> 2) & packed7KeyMask
	}
	return (keyPrefix8(s) >> 2) & packed7KeyMask
}

// packMapKey7 combines a seven-byte key prefix with a six-bit entry index.
// It applies to maps of at most packed7Limit entries.
func packMapKey7(key string, idx int) uint64 {
	return keyPrefix7(key) | uint64(idx)
}

// keyLessAfter7 orders two keys that share their first seven bytes.
func keyLessAfter7(a, b string) bool {
	if len(a) >= 15 && len(b) >= 15 {
		wa := loadBE64(a, 7)
		wb := loadBE64(b, 7)
		if wa != wb {
			return wa < wb
		}
		return compareShort(a[15:], b[15:]) < 0
	}
	if len(a) >= 7 && len(b) >= 7 {
		return compareShort(a[7:], b[7:]) < 0
	}
	return compareShort(a, b) < 0
}

// insertPackedRecords sorts n packed order records in place. Equal key
// prefixes keep their relative order here; the tie fixers order each tied run
// by the full key text.
func insertPackedRecords(recs []uint64) {
	for i := 1; i < len(recs); i++ {
		cur := recs[i]
		j := i
		for j > 0 && cur < recs[j-1] {
			recs[j] = recs[j-1]
			j--
		}
		recs[j] = cur
	}
}

// sortPackedRecords sorts packed order records by prefix. For maps of up to
// insertSortLimit entries, the code distributes entries by first key byte
// into ordered buckets when the range fits in 64 buckets. It then orders each
// bucket by insertion.
func sortPackedRecords(recs []uint64) {
	n := len(recs)
	if n > insertSortLimit {
		slices.Sort(recs)
		return
	}
	if n > 16 {
		lo, hi := byte(0xff), byte(0)
		for _, r := range recs {
			b := byte(r >> 56)
			if b < lo {
				lo = b
			}
			if b > hi {
				hi = b
			}
		}
		if int(hi)-int(lo) < 64 {
			var cnt [64]uint8
			var out [64]uint64
			width := int(hi-lo) + 1
			for _, r := range recs {
				cnt[byte(r>>56)-lo]++
			}
			var sum uint8
			for i := range width {
				c := cnt[i]
				cnt[i] = sum
				sum += c
			}
			for _, r := range recs {
				b := byte(r>>56) - lo
				out[cnt[b]] = r
				cnt[b]++
			}
			copy(recs, out[:n])
			start := 0
			for i := range width {
				end := int(cnt[i])
				for j := start + 1; j < end; j++ {
					cur := recs[j]
					k := j
					for k > start && cur < recs[k-1] {
						recs[k] = recs[k-1]
						k--
					}
					recs[k] = cur
				}
				start = end
			}
			return
		}
	}
	insertPackedRecords(recs)
}

// fixPackedReflectTies orders each run of equal six-byte key prefixes by
// full key text for typed map entries.
func fixPackedReflectTies(recs []uint64, entries []mapReflectEntry) {
	n := len(recs)
	for i := 0; i < n; {
		j := i + 1
		p := recs[i] & packedKeyMask
		for j < n && recs[j]&packedKeyMask == p {
			j++
		}
		if j-i > 1 {
			if j-i <= smallMapSortLimit {
				for a := i + 1; a < j; a++ {
					cur := recs[a]
					ck := entries[cur&packedKeyIndexMask].key
					b := a
					for b > i && keyLessAfter6(ck, entries[recs[b-1]&packedKeyIndexMask].key) {
						recs[b] = recs[b-1]
						b--
					}
					recs[b] = cur
				}
			} else {
				part := recs[i:j]
				slices.SortFunc(part, func(a, b uint64) int {
					return compareKeyText(entries[a&packedKeyIndexMask].key,
						entries[b&packedKeyIndexMask].key)
				})
			}
		}
		i = j
	}
}

// sortPackedAddr7 orders packed seven-byte-prefix records by full key text.
// Maps of up to insertSortLimit entries use insertion sort; larger maps use
// the generic sort and then the tie pass in the caller. Records whose prefixes
// differ compare as integers; records with equal prefixes fall back to the key
// text after byte seven.
func sortPackedAddr7(recs []uint64, addrs []uintptr) {
	n := len(recs)
	if n > insertSortLimit {
		slices.Sort(recs)
		return
	}
	for i := 1; i < n; i++ {
		cur := recs[i]
		cp := cur & packed7KeyMask
		j := i
		for j > 0 {
			prev := recs[j-1]
			if cp != prev&packed7KeyMask {
				if cur >= prev {
					break
				}
			} else if !keyLessAfter7(*(*string)(slotAddrAt(addrs, cur&0x3f)),
				*(*string)(slotAddrAt(addrs, prev&0x3f))) {
				break
			}
			recs[j] = prev
			j--
		}
		recs[j] = cur
	}
}

// fixPackedAddrTies orders each run of equal six-byte key prefixes by full
// key text for map[string]any slot entries.
func fixPackedAddrTies(recs []uint64, addrs []uintptr) {
	n := len(recs)
	for i := 0; i < n; {
		j := i + 1
		p := recs[i] & packedKeyMask
		for j < n && recs[j]&packedKeyMask == p {
			j++
		}
		if j-i > 1 {
			if j-i <= smallMapSortLimit {
				for a := i + 1; a < j; a++ {
					cur := recs[a]
					ck := *(*string)(slotAddrAt(addrs, cur&packedKeyIndexMask))
					b := a
					for b > i && keyLessAfter6(ck,
						*(*string)(slotAddrAt(addrs, recs[b-1]&packedKeyIndexMask))) {
						recs[b] = recs[b-1]
						b--
					}
					recs[b] = cur
				}
			} else {
				part := recs[i:j]
				slices.SortFunc(part, func(a, b uint64) int {
					return compareKeyText(
						*(*string)(slotAddrAt(addrs, a&packedKeyIndexMask)),
						*(*string)(slotAddrAt(addrs, b&packedKeyIndexMask)))
				})
			}
		}
		i = j
	}
}

// fixPackedReflect7Ties orders each run of equal seven-byte key prefixes by
// the key text after byte seven for typed map entries.
func fixPackedReflect7Ties(recs []uint64, entries []mapReflectEntry) {
	n := len(recs)
	for i := 0; i < n; {
		j := i + 1
		p := recs[i] & packed7KeyMask
		for j < n && recs[j]&packed7KeyMask == p {
			j++
		}
		for a := i + 1; a < j; a++ {
			cur := recs[a]
			ck := entries[cur&0x3f].key
			b := a
			for b > i && keyLessAfter7(ck, entries[recs[b-1]&0x3f].key) {
				recs[b] = recs[b-1]
				b--
			}
			recs[b] = cur
		}
		i = j
	}
}

// fillReflectRecs fills recs with the packed order records of entries. The
// code uses compact seven-byte-prefix records when entries fits in the six
// index bits of packed7Limit entries.
func fillReflectRecs(entries []mapReflectEntry, recs []uint64, p7 bool) {
	if p7 {
		for i := range entries {
			recs[i] = packMapKey7(entries[i].key, i)
		}
		return
	}
	for i := range entries {
		recs[i] = packMapKey(entries[i].key, i)
	}
}

// smallGroupRecs sorts the occupied slots of one small map group into recs.
// Each record carries the first seven key bytes above the slot number. The
// code orders equal prefixes by the key text after byte seven. It returns the
// entry count.
func smallGroupRecs(g unsafe.Pointer, recs *[8]uint64, occupied uint64) int {
	layout := stringAnyMapInfo
	n := 0
	for occ := occupied; occ != 0; {
		slot := uint64(bits.TrailingZeros64(occ) >> 3)
		occ &= occ - 1
		var k string
		if stringAnyMapStride32 {
			k = *(*string)(unsafe.Add(g, 8+uintptr(slot)<<5))
		} else {
			k = *(*string)(unsafe.Add(g,
				layout.keysOff+uintptr(slot)*layout.keyStride))
		}
		var p uint64
		switch {
		case len(k) >= 8:
			p = loadBE64(k, 0)
		case len(k) >= 4:
			p = keyPrefix8Mid(k)
		default:
			p = keyPrefix8Low(k)
		}
		recs[n] = p&^7 | slot
		n++
	}
	insertPackedRecords(recs[:n])
	for i := 0; i < n; {
		j := i + 1
		p := recs[i] &^ 7
		for j < n && recs[j]&^7 == p {
			j++
		}
		for a := i + 1; a < j; a++ {
			cur := recs[a]
			ck := smallGroupKey(g, layout, cur&7)
			b := a
			for b > i && keyLessAfter7(ck,
				smallGroupKey(g, layout, recs[b-1]&7)) {
				recs[b] = recs[b-1]
				b--
			}
			recs[b] = cur
		}
		i = j
	}
	return n
}

// smallGroupKey returns the key stored in slot of the group g.
func smallGroupKey(g unsafe.Pointer, layout stringAnyMapLayout, slot uint64) string {
	if stringAnyMapStride32 {
		return *(*string)(unsafe.Add(g, 8+uintptr(slot)<<5))
	}
	return *(*string)(unsafe.Add(g,
		layout.keysOff+uintptr(slot)*layout.keyStride))
}

// anySlotFrame tracks one map[string]any whose entries the encoder writes in
// key order straight from map storage. A value hook may mutate the map, so
// the frame keeps a snapshot of its entries in key order. It takes the
// snapshot before the first hook runs.
type anySlotFrame struct {
	x        map[string]any
	n        int
	snap     []mapSlotEntry
	base     int
	snapped  bool
	unsorted bool
}

// pushAnyFrame records a map[string]any frame whose entries the encoder writes
// from map storage and returns its frame index.
func (o *marshalOut) pushAnyFrame(x map[string]any, n int) int {
	fi := len(o.mapFrames)
	o.mapFrames = append(o.mapFrames, anySlotFrame{x: x, n: n})
	o.unsnappedFrames++
	return fi
}

// pushAnyFrameUnsorted records a frame whose entries the encoder writes in
// direct slot order without a sort, so a snapshot must keep that same order.
func (o *marshalOut) pushAnyFrameUnsorted(x map[string]any, n int) int {
	fi := len(o.mapFrames)
	o.mapFrames = append(o.mapFrames, anySlotFrame{x: x, n: n, unsorted: true})
	o.unsnappedFrames++
	return fi
}

// popAnyFrame drops the frame at index fi and releases its snapshot.
func (o *marshalOut) popAnyFrame(fi int) {
	if fi >= len(o.mapFrames) {
		return
	}
	f := &o.mapFrames[fi]
	if f.snapped {
		clear(f.snap)
		o.slotSortOff = f.base
	} else {
		o.unsnappedFrames--
	}
	*f = anySlotFrame{}
	o.mapFrames = o.mapFrames[:fi]
}

// beforeUserCode snapshots every active map frame whose entries come from map
// storage. Hooks, text marshalers, and IsZero methods can mutate an outer map,
// so the code captures their entries before the first such call. Frames take
// their snapshot once, so a counter makes the repeated call a constant check
// however deep the active maps nest.
func (o *marshalOut) beforeUserCode() {
	if o.unsnappedFrames == 0 {
		return
	}
	for fi := range o.mapFrames {
		if !o.mapFrames[fi].snapped {
			o.snapshotAnyFrame(fi)
		}
	}
}

// snapshotAnyFrame copies the entries of the map held by frame fi into order
// scratch and sorts them by key text. The map ran no hook yet, so its entries
// match the ones that the frame writes.
func (o *marshalOut) snapshotAnyFrame(fi int) {
	f := &o.mapFrames[fi]
	base := o.slotSortOff
	snap := o.mapSlotScratch(f.n)
	k := 0
	if f.unsorted {
		walkStringAnyMap(f.x, stringAnyMapInfo, func(key string, val any) {
			if k < f.n {
				snap[k] = mapSlotEntry{key: key, val: val}
				k++
			}
		})
	} else {
		for key, val := range f.x {
			if k == f.n {
				break
			}
			snap[k] = mapSlotEntry{key: key, val: val}
			k++
		}
		slices.SortFunc(snap[:k], func(a, b mapSlotEntry) int {
			return compareKeyText(a.key, b.key)
		})
	}
	f.snap = snap
	f.base = base
	f.snapped = true
	o.unsnappedFrames--
}

// sortAnyEntries orders entries in place by key text.
func sortAnyEntries(entries []mapAnyEntry) {
	if len(entries) <= smallMapSortLimit {
		for i := 1; i < len(entries); i++ {
			cur := entries[i]
			j := i
			for j > 0 && keyLess(cur.key, entries[j-1].key) {
				entries[j] = entries[j-1]
				j--
			}
			entries[j] = cur
		}
		return
	}
	slices.SortFunc(entries, func(a, b mapAnyEntry) int {
		return compareKeyText(a.key, b.key)
	})
}

// sortReflectEntries orders typed map entries in place by key text.
func sortReflectEntries(entries []mapReflectEntry) {
	if len(entries) <= smallMapSortLimit {
		insertReflectEntries(entries)
		return
	}
	slices.SortFunc(entries, func(a, b mapReflectEntry) int {
		return compareKeyText(a.key, b.key)
	})
}

// insertReflectEntries sorts a small typed map entry slice in place.
func insertReflectEntries(entries []mapReflectEntry) {
	for i := 1; i < len(entries); i++ {
		cur := entries[i]
		j := i
		for j > 0 && keyLess(cur.key, entries[j-1].key) {
			entries[j] = entries[j-1]
			j--
		}
		entries[j] = cur
	}
}

// mapSlotScratch marks n slot entries on the map order stack and returns
// them. Nested maps mark slots above their parent, so a parent slice stays
// valid even when a child map grows and moves its slots.
func (o *marshalOut) mapSlotScratch(n int) []mapSlotEntry {
	base := o.slotSortOff
	need := base + n
	if need > len(o.slotSort) {
		buf := make([]mapSlotEntry, max(need, 2*len(o.slotSort), 16))
		copy(buf, o.slotSort[:base])
		o.slotSort = buf
	}
	o.slotSortOff = need
	return o.slotSort[base:need:need]
}

// mapAddrScratch marks n slot pointers on the map order stack and returns
// them. Nested maps mark slots above their parent, so a parent slice stays
// valid even when a child map grows and moves its slots.
func (o *marshalOut) mapAddrScratch(n int) []uintptr {
	base := o.mapAddrsOff
	need := base + n
	if need > len(o.mapAddrs) {
		buf := make([]uintptr, max(need, 2*len(o.mapAddrs), 16))
		copy(buf, o.mapAddrs[:base])
		o.mapAddrs = buf
	}
	o.mapAddrsOff = need
	return o.mapAddrs[base:need:need]
}

// packedRecs marks n packed order records on the map order stack and returns
// them. Nested maps mark slots above their parent, so a parent slice stays
// valid even when a child map grows and moves its slots.
func (o *marshalOut) packedRecs(n int) []uint64 {
	base := o.packedOff
	need := base + n
	if need > len(o.packed) {
		buf := make([]uint64, max(need, 2*len(o.packed), 16))
		copy(buf, o.packed[:base])
		o.packed = buf
	}
	o.packedOff = need
	return o.packed[base:need:need]
}

// mapAnyScratch marks n entry slots on the map order stack and returns them.
// Nested maps mark slots above their parent, so a parent slice stays valid
// even when a child map grows and moves its slots.
func (o *marshalOut) mapAnyScratch(n int) []mapAnyEntry {
	base := o.anySortOff
	need := base + n
	if need > len(o.anySort) {
		buf := make([]mapAnyEntry, max(need, 2*len(o.anySort), 16))
		copy(buf, o.anySort[:base])
		o.anySort = buf
	}
	o.anySortOff = need
	return o.anySort[base:need:need]
}

// mapReflectScratch marks n typed map entry slots on the map order stack.
func (o *marshalOut) mapReflectScratch(n int) []mapReflectEntry {
	base := o.keySortOff
	need := base + n
	if need > len(o.keySort) {
		buf := make([]mapReflectEntry, max(need, 2*len(o.keySort), 16))
		copy(buf, o.keySort[:base])
		o.keySort = buf
	}
	o.keySortOff = need
	return o.keySort[base:need:need]
}

// keyTextRoom makes space for n more bytes of integer key text.
func (o *marshalOut) keyTextRoom(n int) bool {
	need := o.keyTextOff + n
	if need <= len(o.keyText) {
		return true
	}
	buf := make([]byte, max(need, 2*len(o.keyText), 64))
	copy(buf, o.keyText[:o.keyTextOff])
	o.keyText = buf
	return true
}

// intKeyText formats a signed integer map key and returns the decimal text
// that it stores on the key text stack. The result stays valid until the outer
// map finishes the write.
func (o *marshalOut) intKeyText(v int64) string {
	o.keyTextRoom(25)
	start := o.keyTextOff
	out := number.AppendIntDecimal(o.keyText[:start], v)
	n := len(out)
	o.keyTextOff = n
	return unsafe.String(&o.keyText[start], n-start)
}

// uintKeyText formats an unsigned integer map key onto the key text stack.
func (o *marshalOut) uintKeyText(v uint64) string {
	o.keyTextRoom(25)
	start := o.keyTextOff
	out := number.AppendUintDecimal(o.keyText[:start], v)
	n := len(out)
	o.keyTextOff = n
	return unsafe.String(&o.keyText[start], n-start)
}

// mapKeyText resolves the text of the map key whose raw bytes are at kptr.
// String kinds use the string value directly, integer kinds use their decimal
// form, and every other key goes through encoding.TextMarshaler. It reports
// false when the key has no usable text; the code records a hook error on o.
func (o *marshalOut) mapKeyText(p *marshalPlan, kptr unsafe.Pointer,
	keyVal reflect.Value) (string, bool) {
	switch p.mapKeyKind {
	case reflect.String:
		return *(*string)(kptr), true
	case reflect.Int, reflect.Int8, reflect.Int16, reflect.Int32, reflect.Int64:
		if p.mapKeyText {
			return o.textMapKey(keyVal)
		}
		return o.intKeyText(loadSigned(kptr, p.mapKeyKind)), true
	case reflect.Uint, reflect.Uint8, reflect.Uint16, reflect.Uint32,
		reflect.Uint64, reflect.Uintptr:
		if p.mapKeyText {
			return o.textMapKey(keyVal)
		}
		return o.uintKeyText(loadUnsigned(kptr, p.mapKeyKind)), true
	case reflect.Interface:
		return o.interfaceMapKeyText(keyVal)
	default:
		return o.textMapKey(keyVal)
	}
}

// textMapKey resolves a map key through its TextMarshaler. A nil pointer key
// encodes as the empty key, like encoding/json.
func (o *marshalOut) textMapKey(keyVal reflect.Value) (string, bool) {
	if keyVal.Kind() == reflect.Pointer && keyVal.IsNil() {
		return "", true
	}
	tm, ok := reflect.TypeAssert[encoding.TextMarshaler](keyVal)
	if !ok {
		return "", false
	}
	b, err := tm.MarshalText()
	if err != nil {
		o.fail(err)
		return "", false
	}
	return string(b), true
}
