package scan_test

import (
	"math/rand"
	"testing"

	"github.com/sleepingeight/sj/internal/scan"
)

func TestHasEscapeWordChecksEveryByteValue(t *testing.T) {
	for pos := range 8 {
		for value := range 256 {
			var word uint64
			for lane := range 8 {
				word |= uint64('a') << uint(lane*8)
			}
			word &^= uint64(0xff) << uint(pos*8)
			word |= uint64(value) << uint(pos*8)
			got := scan.HasEscapeWord(word) != 0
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
		if got := scan.HasEscapeWord(word); got != want {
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

		if got := scan.GatherBits(mask); got != want {
			t.Fatalf("GatherBits(%#016x) = %#02x, want %#02x", mask, got, want)
		}
	}
}
