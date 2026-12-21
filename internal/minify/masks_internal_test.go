package minify

import (
	"math/rand"
	"testing"

	"github.com/sleepingeight/sj/internal/stage1"
)

func TestComputeMinifyMasksMatchesStage1(t *testing.T) {
	check := func(block []byte) {
		t.Helper()
		got := computeMinifyMasks(block)
		want := stage1.ComputeBlockMasks(block)
		if got.Quotes != want.Quotes || got.Backslashes != want.Backslashes ||
			got.Whitespace != want.Whitespace {
			t.Fatalf("masks differ for %x: got %+v, want %+v", block, got, want)
		}
	}

	for pos := range 64 {
		for value := range 256 {
			block := make([]byte, 64)
			for i := range block {
				block[i] = 'a'
			}
			block[pos] = byte(value)
			check(block)
		}
	}
	rng := rand.New(rand.NewSource(0x51a9))
	for range 1000 {
		block := make([]byte, 64)
		for i := range block {
			block[i] = byte(rng.Intn(256))
		}
		check(block)
	}
}
