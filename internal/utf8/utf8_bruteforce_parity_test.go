package utf8_test

import (
	"math/rand"
	"testing"
	stdutf8 "unicode/utf8"

	sjutf8 "github.com/sleepingeight/sj/internal/utf8"
)

// randomUTF8 mirrors RandomUTF8 in tests/unicode_tests.cpp: it emits valid
// UTF-8, choosing uniformly between 1-, 2-, 3-, and 4-byte sequences and
// avoiding overlong, surrogate, and out-of-range encodings.
type randomUTF8 struct {
	rng *rand.Rand
}

func (g randomUTF8) generate(outputBytes int) []byte {
	out := make([]byte, 0, outputBytes+4)
	for len(out) < outputBytes {
		switch g.rng.Intn(4) {
		case 0:
			c := byte(g.rng.Intn(0x80))
			for c == 0 {
				c = byte(g.rng.Intn(0x80))
			}
			out = append(out, c)
		case 1:
			head := byte(0xc0 | g.rng.Intn(0x20))
			for head < 0xc2 {
				head = byte(0xc0 | g.rng.Intn(0x20))
			}
			out = append(out, head, 0x80|byte(g.rng.Intn(0x40)))
		case 2:
			head := byte(0xe0 | g.rng.Intn(0x10))
			second := byte(0x80 | g.rng.Intn(0x40))
			switch head {
			case 0xe0:
				for second < 0xa0 {
					second = 0x80 | byte(g.rng.Intn(0x40))
				}
			case 0xed:
				for second > 0x9f {
					second = 0x80 | byte(g.rng.Intn(0x40))
				}
			}
			out = append(out, head, second, 0x80|byte(g.rng.Intn(0x40)))
		default:
			head := byte(0xf0 | g.rng.Intn(0x08))
			for head > 0xf4 {
				head = 0xf0 | byte(g.rng.Intn(0x08))
			}
			second := byte(0x80 | g.rng.Intn(0x40))
			switch head {
			case 0xf0:
				for second < 0x90 {
					second = 0x80 | byte(g.rng.Intn(0x40))
				}
			case 0xf4:
				for second > 0x8f {
					second = 0x80 | byte(g.rng.Intn(0x40))
				}
			}
			out = append(out, head, second,
				0x80|byte(g.rng.Intn(0x40)), 0x80|byte(g.rng.Intn(0x40)))
		}
	}
	// The C++ generator appends an EOS byte and validates it with the rest.
	return append(out, 0)
}

// TestValidUTF8RandomizedBruteForceParity ports brute_force_tests from
// tests/unicode_tests.cpp. The C++ test compares its validator with
// basic_validate_utf8; Go uses unicode/utf8 as the independent reference. The
// RNG is seeded so a failure is reproducible.
func TestValidUTF8RandomizedBruteForceParity(t *testing.T) {
	g := randomUTF8{rng: rand.New(rand.NewSource(20261222))}
	for trial := range 1000 {
		data := g.generate(g.rng.Intn(256))
		if !stdutf8.Valid(data) {
			t.Fatalf("trial %d: generator produced invalid UTF-8: % x", trial, data)
		}
		for flip := range 1000 {
			bit := byte(1 << g.rng.Intn(8))
			data[g.rng.Intn(len(data))] = bit
			if got, want := sjutf8.Valid(data), stdutf8.Valid(data); got != want {
				t.Fatalf("trial %d flip %d: Valid = %v, want %v, input % x",
					trial, flip, got, want, data)
			}
		}
	}
}
