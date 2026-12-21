package stage1_test

import (
	"math/rand"
	"testing"

	"github.com/sleepingeight/sj/internal/stage1"
)

func referenceEscapeMasks(
	backslashes, incomingEscape uint64,
) (escaped, escape, outgoingEscape uint64) {
	pending := incomingEscape != 0
	for bit := range 64 {
		mask := uint64(1) << uint(bit)
		if pending {
			escaped |= mask
			pending = false
		} else if backslashes&mask != 0 {
			escape |= mask
			pending = true
		}
	}
	if pending {
		outgoingEscape = 1
	}
	return escaped, escape, outgoingEscape
}

func assertEscapeMasks(t *testing.T, backslashes, incoming uint64) {
	t.Helper()

	gotEscaped, gotEscape, gotOutgoing := stage1.ComputeEscapeMasks(backslashes, incoming)
	wantEscaped, wantEscape, wantOutgoing := referenceEscapeMasks(backslashes, incoming)
	if gotEscaped != wantEscaped || gotEscape != wantEscape || gotOutgoing != wantOutgoing {
		t.Fatalf("backslashes=%#016x incoming=%d: got escaped=%#016x escape=%#016x outgoing=%d; "+
			"want escaped=%#016x escape=%#016x outgoing=%d",
			backslashes, incoming, gotEscaped, gotEscape, gotOutgoing,
			wantEscaped, wantEscape, wantOutgoing)
	}
	if gotEscaped&gotEscape != 0 {
		t.Fatalf("backslashes=%#016x incoming=%d: escaped and escape overlap: %#016x",
			backslashes, incoming, gotEscaped&gotEscape)
	}
	if gotEscape&^backslashes != 0 {
		t.Fatalf("backslashes=%#016x incoming=%d: escape is not a subset: %#016x",
			backslashes, incoming, gotEscape)
	}
	if gotEscaped != (gotEscape<<1)|incoming {
		t.Fatalf("backslashes=%#016x incoming=%d: escaped relation got %#016x want %#016x",
			backslashes, incoming, gotEscaped, (gotEscape<<1)|incoming)
	}
	if gotOutgoing != gotEscape>>63 || gotOutgoing > 1 {
		t.Fatalf("backslashes=%#016x incoming=%d: outgoing=%d, escape=%#016x",
			backslashes, incoming, gotOutgoing, gotEscape)
	}
}

func contiguousBackslashMask(start, length int) uint64 {
	if length == 0 {
		return 0
	}
	if length == 64 {
		return ^uint64(0)
	}
	return ((uint64(1) << uint(length)) - 1) << uint(start)
}

func TestComputeEscapeMasksContiguousRuns(t *testing.T) {
	for start := 0; start <= 64; start++ {
		for length := 0; length <= 64-start; length++ {
			mask := contiguousBackslashMask(start, length)
			assertEscapeMasks(t, mask, 0)
			assertEscapeMasks(t, mask, 1)
		}
	}
}

func TestComputeEscapeMasksEightBitWindows(t *testing.T) {
	for window := range 256 {
		for start := 0; start <= 56; start++ {
			mask := uint64(window) << uint(start)
			assertEscapeMasks(t, mask, 0)
			assertEscapeMasks(t, mask, 1)
		}
	}
}

func TestComputeEscapeMasksRandomMasks(t *testing.T) {
	rng := rand.New(rand.NewSource(0xe5ca9e))
	for range 50000 {
		backslashes := rng.Uint64()
		incoming := uint64(rng.Intn(2))
		assertEscapeMasks(t, backslashes, incoming)
	}
}

func TestComputeEscapeMasksCarryAcrossBlocks(t *testing.T) {
	rng := rand.New(rand.NewSource(0xc4117))
	var gotCarry uint64
	for block := range 20000 {
		backslashes := rng.Uint64()
		gotEscaped, gotEscape, gotOutgoing := stage1.ComputeEscapeMasks(backslashes, gotCarry)
		wantEscaped, wantEscape, wantOutgoing := referenceEscapeMasks(backslashes, gotCarry)
		if gotEscaped != wantEscaped || gotEscape != wantEscape || gotOutgoing != wantOutgoing {
			t.Fatalf("block %d input=%#016x: got escaped=%#016x escape=%#016x carry=%d; "+
				"want escaped=%#016x escape=%#016x carry=%d",
				block, backslashes, gotEscaped, gotEscape, gotOutgoing,
				wantEscaped, wantEscape, wantOutgoing)
		}
		gotCarry = gotOutgoing
	}
}

func TestComputeEscapeMasksNoBackslashesWithCarry(t *testing.T) {
	escaped, escape, outgoing := stage1.ComputeEscapeMasks(0, 1)
	if escaped != 1 || escape != 0 || outgoing != 0 {
		t.Fatalf("no backslashes with carry: escaped=%#x escape=%#x outgoing=%d, want 1, 0, 0",
			escaped, escape, outgoing)
	}
}

func TestComputeEscapeMasksShortTailMasking(t *testing.T) {
	rng := rand.New(rand.NewSource(0x5a07))
	for length := range 64 {
		validMask := (uint64(1) << uint(length)) - 1
		for range 200 {
			dirtyInput := rng.Uint64()
			backslashes := dirtyInput & validMask
			incoming := uint64(rng.Intn(2))
			escaped, escape, _ := stage1.ComputeEscapeMasks(backslashes, incoming)
			// The caller owns masking for a short final block. Only the first
			// length bits belong to the input.
			escaped &= validMask
			escape &= validMask
			wantEscaped, wantEscape, _ := referenceEscapeMasks(backslashes, incoming)
			wantEscaped &= validMask
			wantEscape &= validMask
			if escaped != wantEscaped || escape != wantEscape {
				t.Fatalf("length=%d input=%#016x incoming=%d: got escaped=%#016x escape=%#016x; "+
					"want %#016x %#016x",
					length, dirtyInput, incoming, escaped, escape, wantEscaped, wantEscape)
			}
		}
	}
}
