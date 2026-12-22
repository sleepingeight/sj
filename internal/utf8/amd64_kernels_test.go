//go:build amd64

package utf8

import (
	"math/rand"
	"testing"
	stdutf8 "unicode/utf8"

	"github.com/sleepingeight/sj/internal/simd"
)

// validateAMDDirect invokes one x86 tier validator directly, mirroring the
// tail buffering used by validUTF8Impl.
func validateAMDDirect(tier simd.X86Tier, b []byte) bool {
	n := len(b)
	main := n &^ 63
	var tailBuf [64]byte
	var tailPtr *byte
	if n > main {
		copy(tailBuf[:], b[main:n])
		tailPtr = &tailBuf[0]
	}
	var src *byte
	if n > 0 {
		src = &b[0]
	}
	switch tier {
	case simd.X86TierWestmere:
		return validateUTF8Westmere(src, uintptr(main/64), tailPtr) != 0
	case simd.X86TierHaswell:
		return validateUTF8Haswell(src, uintptr(main/64), tailPtr) != 0
	case simd.X86TierIcelake:
		return validateUTF8Icelake(src, uintptr(main/64), tailPtr) != 0
	default:
		return false
	}
}

func amdCases() [][]byte {
	cases := [][]byte{
		{},
		{0},
		[]byte("hello"),
		[]byte("hello\xff"),
		{0xC3, 0xA9},
		{0xC3},
		{0xA9},
		{0xC0, 0x80},
		{0xC1, 0xBF},
		{0xE0, 0x80, 0x80},
		{0xE0, 0xA0, 0x80},
		{0xED, 0xA0, 0x80},
		{0xED, 0x9F, 0xBF},
		{0xF0, 0x80, 0x80, 0x80},
		{0xF0, 0x90, 0x80, 0x80},
		{0xF4, 0x8F, 0xBF, 0xBF},
		{0xF4, 0x90, 0x80, 0x80},
		{0xF5, 0x80, 0x80, 0x80},
		{0xFF},
		{0xFE},
		{0x80},
		{0xBF, 0xBF},
	}
	// Multibyte runes swept across 64-byte boundaries, truncated tails, and
	// lone leads at every tail offset.
	lengths := []int{
		1, 2, 3, 4, 62, 63, 64, 65, 126, 127, 128, 129, 191, 192, 193, 255, 256, 257, 1000,
	}
	for _, n := range lengths {
		for _, r := range []rune{'é', '€', '😀', 'a', 0xFFFD} {
			for off := 0; off < 68 && off < n; off++ {
				base := make([]byte, n)
				for i := range base {
					base[i] = 'x'
				}
				use := stdutf8.AppendRune(base[:off], r)
				for len(use) < n {
					use = append(use, 'y')
				}
				use = use[:n]
				cases = append(cases, use)
				if r != 'a' {
					for cut := max(0, off-1); cut <= n && cut <= off+4; cut++ {
						cases = append(cases, use[:cut])
					}
					bad := append([]byte(nil), base...)
					bad[off] = byte(0xC0 + (int(r) & 0x3F))
					cases = append(cases, bad)
				}
			}
		}
	}
	// ASCII blocks around a block that ended in an incomplete sequence.
	for _, n := range []int{64, 65, 128, 129, 192, 256} {
		b := make([]byte, n)
		for i := range b {
			b[i] = 'a'
		}
		b[n-1] = 0xE2
		cases = append(cases, b)
		cases = append(cases, b[:n-1])
	}
	return cases
}

func TestUTF8AMDTiersDirect(t *testing.T) {
	tiers := []simd.X86Tier{simd.X86TierWestmere, simd.X86TierHaswell}
	if simd.X86Supports(simd.X86TierIcelake) {
		tiers = append(tiers, simd.X86TierIcelake)
	}
	names := map[simd.X86Tier]string{
		simd.X86TierWestmere: "westmere",
		simd.X86TierHaswell:  "haswell",
		simd.X86TierIcelake:  "icelake",
	}
	for _, tier := range tiers {
		name := names[tier]
		if !simd.X86Supports(tier) {
			t.Logf("%s tier not supported on this host; skipped", name)
			continue
		}
		t.Run(name, func(t *testing.T) {
			check := func(b []byte) {
				t.Helper()
				got := validateAMDDirect(tier, b)
				want := stdutf8.Valid(b)
				if got != want {
					t.Fatalf("%s validate(%q, len=%d) = %v, want %v", name, b, len(b), got, want)
				}
			}
			for _, c := range amdCases() {
				check(c)
			}
			rng := rand.New(rand.NewSource(7 + int64(tier)))
			for trial := range 3000 {
				n := rng.Intn(600)
				b := make([]byte, n)
				switch trial % 4 {
				case 0:
					for i := range b {
						b[i] = byte(rng.Intn(256))
					}
				case 1:
					for i := range b {
						if rng.Intn(4) == 0 {
							b[i] = byte(0x80 + rng.Intn(0x80))
						} else {
							b[i] = byte('a' + rng.Intn(26))
						}
					}
				case 2:
					for len(b) < n {
						b = stdutf8.AppendRune(b, rune(0xA0+rng.Intn(0x10000)))
					}
					b = b[:n]
				default:
					// Mutate a mostly-ASCII buffer at random byte positions.
					for i := range b {
						b[i] = 'a'
					}
					for k := 0; k < 1+rng.Intn(4) && n > 0; k++ {
						b[rng.Intn(n)] = byte(rng.Intn(256))
					}
				}
				check(b)
			}
		})
	}
}

// TestUTF8AMDIcelakeCompileOnly keeps the AVX-512 validator exercised only on
// hosts that actually support the Icelake tier.
func TestUTF8AMDIcelakeCompileOnly(t *testing.T) {
	if !simd.X86Supports(simd.X86TierIcelake) {
		t.Skip("Icelake tier (AVX-512) not supported on this host")
	}
	for _, c := range amdCases() {
		got := validateAMDDirect(simd.X86TierIcelake, c)
		if want := stdutf8.Valid(c); got != want {
			t.Fatalf("icelake validate(%q) = %v, want %v", c, got, want)
		}
	}
}

func TestUTF8AMDDispatch(t *testing.T) {
	tier := simd.CurrentX86Tier()
	if tier < simd.X86TierFallback || tier > simd.X86TierIcelake {
		t.Fatalf("CurrentX86Tier() = %d out of range", tier)
	}
	if !simd.X86Supports(tier) {
		t.Fatalf("CurrentX86Tier() = %d is not reported as supported", tier)
	}
	cases := amdCases()
	rng := rand.New(rand.NewSource(99))
	for range 500 {
		n := rng.Intn(400)
		b := make([]byte, n)
		for j := range b {
			b[j] = byte(rng.Intn(256))
		}
		cases = append(cases, b)
	}
	for _, c := range cases {
		want := stdutf8.Valid(c)
		if got := Valid(c); got != want {
			t.Fatalf("Valid(%q) = %v, want %v", c, got, want)
		}
		if got := ValidString(string(c)); got != want {
			t.Fatalf("ValidString(%q) = %v, want %v", c, got, want)
		}
		if len(c) > 0 {
			prefix := len(c) - 1
			if rng.Intn(2) == 0 && len(c) > 2 {
				prefix = rng.Intn(len(c))
			}
			if got, wantN := ValidPrefix(c, prefix), stdutf8.Valid(c[:prefix]); got != wantN {
				t.Fatalf("ValidPrefix(%q, %d) = %v, want %v", c, prefix, got, wantN)
			}
		}
	}
}
