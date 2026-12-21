package dom

import "unsafe"

// domStore holds the storage of one parsed DOM document. Elements reference
// it by pointer so storage lookups stay independent of the owning parser.
type domStore struct {
	tape    []uint64
	nums    []uint64
	strs    []byte
	tapePtr *uint64
	numsPtr *uint64
}

func (d *domStore) setStorage(tape []uint64, nums []uint64, strs []byte) {
	d.tape, d.nums, d.strs = tape, nums, strs
	if len(tape) != 0 {
		d.tapePtr = &tape[0]
	} else {
		d.tapePtr = nil
	}
	if len(nums) != 0 {
		d.numsPtr = &nums[0]
	} else {
		d.numsPtr = nil
	}
}

// setStorageReuse updates stored lengths in place when the caller still owns
// the same backing buffers. It returns false when setStorage must be used.
func (d *domStore) setStorageReuse(tape []uint64, nums []uint64, strs []byte) bool {
	if unsafe.SliceData(d.tape) != unsafe.SliceData(tape) ||
		unsafe.SliceData(d.nums) != unsafe.SliceData(nums) ||
		unsafe.SliceData(d.strs) != unsafe.SliceData(strs) ||
		len(tape) > cap(d.tape) || len(nums) > cap(d.nums) || len(strs) > cap(d.strs) {
		return false
	}
	d.tape = d.tape[:len(tape)]
	d.nums = d.nums[:len(nums)]
	d.strs = d.strs[:len(strs)]
	if len(tape) != 0 {
		d.tapePtr = &d.tape[0]
	} else {
		d.tapePtr = nil
	}
	if len(nums) != 0 {
		d.numsPtr = &d.nums[0]
	} else {
		d.numsPtr = nil
	}
	return true
}

// loadTapeCell reads the raw tape word at pos. The caller must hold a valid
// element or iterator position, so pos lies inside doc.tape.
func loadTapeCell(doc *domStore, pos int) uint64 {
	return *(*uint64)(unsafe.Add(unsafe.Pointer(doc.tapePtr), uintptr(pos)*8))
}

// loadNumBits reads the raw number payload at index idx. The caller must hold
// a number element tag, so idx lies inside doc.nums.
func loadNumBits(doc *domStore, idx uint64) uint64 {
	return *(*uint64)(unsafe.Add(unsafe.Pointer(doc.numsPtr), uintptr(idx)*8))
}
