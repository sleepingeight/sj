package stage1_test

import (
	"math/rand"
	"testing"

	"github.com/sleepingeight/sj/internal/stage1"
)

func referenceBlockMasks(block []byte) stage1.PackedBlockMasks {
	var want stage1.PackedBlockMasks
	for i, c := range block {
		bit := uint64(1) << uint(i)
		switch c {
		case '"':
			want.Quotes |= bit
		case '\\':
			want.Backslashes |= bit
		case ' ', '\t', '\n', '\r':
			want.Whitespace |= bit
		case '[', ']', '{', '}', ',', ':':
			want.Operators |= bit
		}
		if c < 0x20 {
			want.Controls |= bit
		}
	}
	return want
}

func checkBlockMasks(t *testing.T, context string, block []byte) {
	t.Helper()

	got := stage1.ComputeBlockMasks(block)
	want := referenceBlockMasks(block)
	if got != want {
		t.Fatalf("%s: block %#v\nComputeBlockMasks = %+v, want %+v", context, block, got, want)
	}
}

func TestComputeBlockMasksMatchesScalarReference(t *testing.T) {
	t.Run("uniform blocks", func(t *testing.T) {
		for value := range 256 {
			block := make([]byte, 64)
			for i := range block {
				block[i] = byte(value)
			}
			checkBlockMasks(t, "uniform", block)
		}
	})

	t.Run("one-hot bytes at every position", func(t *testing.T) {
		for pos := range 64 {
			for value := range 256 {
				block := make([]byte, 64)
				block[pos] = byte(value)
				checkBlockMasks(t, "one-hot", block)
			}
		}
	})

	t.Run("random and biased blocks", func(t *testing.T) {
		rng := rand.New(rand.NewSource(0x9e37))
		for range 1000 {
			block := make([]byte, 64)
			for i := range block {
				block[i] = byte(rng.Intn(256))
			}
			checkBlockMasks(t, "uniform random", block)
		}

		alphabet := []byte("ab \t\n\r{}[],:\"\\019\x00\x1f\x7f\x80\xff")
		for range 1000 {
			block := make([]byte, 64)
			for i := range block {
				block[i] = alphabet[rng.Intn(len(alphabet))]
			}
			checkBlockMasks(t, "biased random", block)
		}
	})
}

func TestHasEscapeWordChecksEveryByteValue(t *testing.T) {
	for pos := range 8 {
		for value := range 256 {
			var word uint64
			for lane := range 8 {
				word |= uint64('a') << uint(lane*8)
			}
			word &^= uint64(0xff) << uint(pos*8)
			word |= uint64(value) << uint(pos*8)
			got := stage1.HasEscapeWord(word) != 0
			want := value == '"' || value == '\\' || value < 0x20
			if got != want {
				t.Fatalf("byte %02x at lane %d: HasEscapeWord nonzero = %v, want %v",
					value, pos, got, want)
			}
		}
	}
}

func TestHasEscapeWordMasksExactLanes(t *testing.T) {
	cases := []string{
		"\x01 abcdef",
		"\"\\\n\x00\x01\x1f \x7f",
		"a\x1f bcdef",
		"abcdef\x01\xc3",
		"\x1f \xc3\xa9abc!",
		"plain123",
	}
	for _, s := range cases {
		word := uint64(0)
		for i := range 8 {
			word |= uint64(s[i]) << uint(i*8)
		}
		var want uint64
		for i := range 8 {
			c := s[i]
			if c == '"' || c == '\\' || c < 0x20 {
				want |= uint64(0x80) << uint(i*8)
			}
		}
		if got := stage1.HasEscapeWord(word); got != want {
			t.Fatalf("HasEscapeWord(%q) = %#016x, want %#016x", s, got, want)
		}
	}
}

func TestGatherBitsPacksLaneHighBits(t *testing.T) {
	rng := rand.New(rand.NewSource(0x6a7e))
	for range 1000 {
		mask := rng.Uint64()
		want := uint8(0)
		for lane := range 8 {
			if mask&(uint64(0x80)<<uint(lane*8)) != 0 {
				want |= 1 << uint(lane)
			}
		}

		if got := stage1.GatherBits(mask); got != want {
			t.Fatalf("GatherBits(%#016x) = %#02x, want %#02x", mask, got, want)
		}
	}
}
