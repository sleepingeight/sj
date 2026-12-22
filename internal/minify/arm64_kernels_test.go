//go:build arm64

package minify

import (
	"bytes"
	"math/bits"
	"math/rand"
	"testing"

	"github.com/sleepingeight/sj/internal/stage1"
)

func TestARMMinifyBlocksMatchesPortable(t *testing.T) {
	rng := rand.New(rand.NewSource(0x6d1f))
	alphabet := []byte("ab \t\n\r{}[],:\"\\0123")
	for trial := range 1000 {
		blocks := 1 + rng.Intn(6)
		src := make([]byte, blocks*64)
		for i := range src {
			if trial%2 == 0 {
				src[i] = alphabet[rng.Intn(len(alphabet))]
			} else {
				src[i] = byte(rng.Intn(256))
			}
		}
		var state uintptr
		if rng.Intn(2) == 0 {
			state |= 1
		}
		if rng.Intn(2) == 0 {
			state |= 2
		}
		dst := bytes.Repeat([]byte{0xcc}, len(src))
		written, newState := minifyBlocks64(&src[0], &dst[0], uintptr(blocks), state)
		got := dst[:written]
		want, wantState := minifyBlocksPortableTest(src, state)
		if !bytes.Equal(got, want) || newState != wantState {
			t.Fatalf(
				"trial %d blocks=%d state=%d: got=(%q,%d) want=(%q,%d)",
				trial, blocks, state, got, newState, want, wantState,
			)
		}
	}
}

func minifyBlocksPortableTest(src []byte, state uintptr) ([]byte, uintptr) {
	inString := state&1 != 0
	escaped := state&2 != 0
	out := make([]byte, 0, len(src))
	for base := 0; base < len(src); base += 64 {
		block := src[base : base+64]
		m := computeMinifyMasksPortable(block)
		incoming := uint64(0)
		if escaped {
			incoming = 1
		}
		escapedMask, escape, _ := stage1.ComputeEscapeMasks(m.Backslashes, incoming)
		realQuotes := m.Quotes &^ escapedMask
		inside := realQuotes
		inside ^= inside << 1
		inside ^= inside << 2
		inside ^= inside << 4
		inside ^= inside << 8
		inside ^= inside << 16
		inside ^= inside << 32
		insideBefore := inside ^ realQuotes
		if inString {
			insideBefore = ^insideBefore
		}
		drop := m.Whitespace &^ insideBefore
		n := len(out)
		out = out[:n+64]
		kept := minifyCompress64Portable(out[n:n+64], block, drop)
		out = out[:n+int(kept)]
		if bits.OnesCount64(realQuotes)&1 == 1 {
			inString = !inString
		}
		escaped = escape>>63 != 0
	}
	var newState uintptr
	if inString {
		newState |= 1
	}
	if escaped {
		newState |= 2
	}
	return out, newState
}
