package dom

import "testing"

func TestDOMStoreSetStorage(t *testing.T) {
	tape := make([]uint64, 3, 8)
	tape[0] = tapeCell(tagNull, 0)
	tape[1] = tapeCell(tagInt, 1)
	tape[2] = tapeCell(tagString, 2)
	nums := []uint64{11, 22}
	strs := []byte("arena")

	var store domStore
	store.setStorage(tape, nums, strs)

	if len(store.tape) != len(tape) || len(store.nums) != len(nums) ||
		string(store.strs) != string(strs) {
		t.Fatalf("stored slices = (%d, %d, %q)", len(store.tape), len(store.nums), store.strs)
	}
	if store.tapePtr != &tape[0] || store.numsPtr != &nums[0] || store.strsPtr != &strs[0] {
		t.Fatal("storage did not cache backing pointers")
	}
	if got := loadTapeCell(&store, 1); got != tape[1] {
		t.Fatalf("loadTapeCell = %#x, want %#x", got, tape[1])
	}
	if got := loadNumBits(&store, 1); got != 22 {
		t.Fatalf("loadNumBits = %d, want 22", got)
	}

	emptyBacking := make([]uint64, 0, 4)
	store.setStorage(emptyBacking, nil, nil)
	if store.tapePtr != nil || store.numsPtr != nil || store.strsPtr != nil {
		t.Fatal("zero-length storage should have nil cached pointers")
	}
	store.setStorage(nil, nil, nil)
	if store.tapePtr != nil || store.numsPtr != nil || len(store.tape) != 0 {
		t.Fatal("nil storage should be empty with nil cached pointers")
	}
}

func TestDOMStoreSetStorageReuse(t *testing.T) {
	tape := make([]uint64, 4, 8)
	tape[0] = tapeCell(tagInt, 0)
	tape[1] = tapeCell(tagTrue, 0)
	nums := make([]uint64, 3, 6)
	nums[0] = 7
	nums[1] = 9
	strs := make([]byte, 5, 10)
	copy(strs, "hello")

	var store domStore
	store.setStorage(tape, nums, strs)
	tapeShort := tape[:2]
	numsShort := nums[:1]
	strsShort := strs[:3]
	if !store.setStorageReuse(tapeShort, numsShort, strsShort) {
		t.Fatal("setStorageReuse rejected slices with the same backing arrays")
	}
	if len(store.tape) != 2 || len(store.nums) != 1 || len(store.strs) != 3 {
		t.Fatalf("reused lengths = (%d, %d, %d)", len(store.tape), len(store.nums), len(store.strs))
	}
	if store.tapePtr != &tape[0] || store.numsPtr != &nums[0] || store.strsPtr != &strs[0] {
		t.Fatal("setStorageReuse changed backing pointers")
	}
	if loadTapeCell(&store, 1) != tape[1] || loadNumBits(&store, 0) != 7 {
		t.Fatal("setStorageReuse corrupted stored cells")
	}

	if !store.setStorageReuse(tape[:0], nums[:0], strs[:0]) {
		t.Fatal("setStorageReuse rejected zero lengths with the same backing")
	}
	if store.tapePtr != nil || store.numsPtr != nil || store.strsPtr != nil {
		t.Fatal("zero-length reuse should clear cached pointers")
	}
	if !store.setStorageReuse(tapeShort, numsShort, strsShort) {
		t.Fatal("setStorageReuse rejected non-empty slices after zero-length reuse")
	}
	if store.tapePtr != &tape[0] || store.numsPtr != &nums[0] || store.strsPtr != &strs[0] {
		t.Fatal("setStorageReuse did not restore cached pointers")
	}

	mismatched := []struct {
		name string
		tape []uint64
		nums []uint64
		strs []byte
	}{
		{name: "tape backing", tape: make([]uint64, 1), nums: numsShort, strs: strsShort},
		{name: "nums backing", tape: tapeShort, nums: make([]uint64, 1), strs: strsShort},
		{name: "strs backing", tape: tapeShort, nums: numsShort, strs: []byte("abc")},
	}
	for _, tt := range mismatched {
		t.Run(tt.name, func(t *testing.T) {
			if store.setStorageReuse(tt.tape, tt.nums, tt.strs) {
				t.Fatal("setStorageReuse accepted a different backing array")
			}
		})
	}

	var tapeArray, numsArray [8]uint64
	var strsArray [8]byte

	var capTapeStore domStore
	capTapeStore.setStorage(tapeArray[:1:4], nil, nil)
	if capTapeStore.setStorageReuse(tapeArray[:5:7], nil, nil) {
		t.Fatal("setStorageReuse accepted a tape length above stored capacity")
	}
	var capNumsStore domStore
	capNumsStore.setStorage(nil, numsArray[:1:4], nil)
	if capNumsStore.setStorageReuse(nil, numsArray[:5:7], nil) {
		t.Fatal("setStorageReuse accepted a nums length above stored capacity")
	}
	var capStrsStore domStore
	capStrsStore.setStorage(nil, nil, strsArray[:1:4])
	if capStrsStore.setStorageReuse(nil, nil, strsArray[:5:7]) {
		t.Fatal("setStorageReuse accepted a strs length above stored capacity")
	}

	var nilStore domStore
	if !nilStore.setStorageReuse(nil, nil, nil) {
		t.Fatal("setStorageReuse rejected nil storage for zero value")
	}
	if nilStore.tapePtr != nil || nilStore.numsPtr != nil {
		t.Fatal("zero-value reuse should keep nil pointers")
	}
}
