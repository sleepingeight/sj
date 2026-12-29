package utf8

import (
	"math/rand"
	"testing"
	stdutf8 "unicode/utf8"
)

// checkParity asserts that a proved string is valid according to the
// standard library and that Valid agrees with the standard library.
func checkParity(t *testing.T, b []byte) {
	t.Helper()
	if len(b) >= 256 && b[0] >= 0xE0 && b[0] <= 0xEF && proveFast(b) && !stdutf8.Valid(b) {
		t.Fatalf("proveFast accepted invalid UTF-8 % x", b)
	}
	if got, want := Valid(b), stdutf8.Valid(b); got != want {
		t.Fatalf("Valid(% x) = %v, want %v", b, got, want)
	}
}

func TestFastProverExhaustiveSmall(t *testing.T) {
	alpha := []byte{
		'a', 0x7f, 0x80, 0x9f, 0xa0, 0xbf, 0xc0, 0xc2,
		0xdf, 0xe0, 0xed, 0xef, 0xf0, 0xf4, 0xff,
	}
	for _, n := range []int{0, 1, 2, 3, 4} {
		b := make([]byte, n)
		var walk func(int)
		walk = func(k int) {
			if k == n {
				checkParity(t, b)
				return
			}
			for _, c := range alpha {
				b[k] = c
				walk(k + 1)
			}
		}
		walk(0)
	}
}

func TestFastProverRandomParity(t *testing.T) {
	rng := rand.New(rand.NewSource(1))
	// Valid three-byte sequences from short lengths through the long path,
	// then single-byte mutations around and past the 256-byte gate.
	for n := 0; n <= 200; n++ {
		three := make([]byte, 0, 3*n)
		for range n {
			head := byte(0xe0 + rng.Intn(0x10))
			c1 := byte(0x80 + rng.Intn(0x40))
			switch head {
			case 0xe0:
				c1 = byte(0xa0 + rng.Intn(0x20))
			case 0xed:
				c1 = byte(0x80 + rng.Intn(0x20))
			}
			three = append(three, head, c1, byte(0x80+rng.Intn(0x40)))
		}
		checkParity(t, three)
		if n >= 90 && !Valid(three) {
			t.Fatalf("Valid rejected pure three-byte text at n=%d", n)
		}
		if len(three) >= 256 {
			for range 8 {
				mut := append([]byte(nil), three...)
				mut[rng.Intn(len(mut))] ^= byte(1 + rng.Intn(0x7f))
				checkParity(t, mut)
			}
		}
	}
	// Random byte strings, including ones that start like a three-byte
	// sequence and cross the length gate.
	for range 20000 {
		n := rng.Intn(400)
		b := make([]byte, n)
		for i := range b {
			switch rng.Intn(4) {
			case 0:
				b[i] = byte(rng.Intn(0x80))
			case 1:
				b[i] = byte(0x80 + rng.Intn(0x40))
			case 2:
				b[i] = byte(0xe0 + rng.Intn(0x10))
			default:
				b[i] = byte(rng.Intn(0x100))
			}
		}
		if n > 0 && rng.Intn(2) == 0 {
			b[0] = byte(0xe0 + rng.Intn(0x10))
		}
		if len(b) >= 8 && rng.Intn(2) == 0 {
			// Force sampled gate words to look like three-byte sequences so
			// the prover does not short-circuit at the gates.
			copy(b, []byte{0xe3, 0x81, 0x82, 0xe3, 0x81, 0x82, 0xe3, 0x81})
		}
		checkParity(t, b)
	}
}
