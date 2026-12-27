package utf8_test

import (
	"flag"
	"testing"
	stdutf8 "unicode/utf8"

	"pgregory.net/rapid"

	sjutf8 "github.com/sleepingeight/sj/internal/utf8"
)

func pbtUTF8BytesGen() *rapid.Generator[[]byte] {
	return rapid.OneOf(
		rapid.SliceOfN(rapid.Byte(), 0, 64),
		rapid.Map(rapid.String(), func(s string) []byte { return []byte(s) }),
		rapid.Custom(func(t *rapid.T) []byte {
			// Build a document-like prefix from mixed valid and invalid UTF-8
			// fragments. The fragments include overlongs, surrogates, and
			// out-of-range sequences.
			frags := [][]byte{
				[]byte("a"), []byte("\""), {0xc3, 0xa9}, {0xed, 0xa0, 0x80},
				{0xc0, 0xaf}, {0xf4, 0x90, 0x80, 0x80}, {0xf0, 0x9f, 0x98, 0x80},
				{0xe2, 0x82}, {0x80}, {0xbf}, {0x00}, {0x7f},
			}
			n := rapid.IntRange(0, 12).Draw(t, "fragCount")
			out := make([]byte, 0, n*2)
			for range n {
				i := rapid.IntRange(0, len(frags)-1).Draw(t, "frag")
				out = append(out, frags[i]...)
			}
			return out
		}),
	)
}

func TestPBTValidMatchesStdlib(t *testing.T) {
	rapid.Check(t, func(t *rapid.T) {
		b := pbtUTF8BytesGen().Draw(t, "bytes")
		want := stdutf8.Valid(b)
		if got := sjutf8.Valid(b); got != want {
			t.Fatalf("Valid(%q) = %v, want %v", b, got, want)
		}
		for _, n := range []int{-1, 0, 1, len(b) / 2, len(b), len(b) + 1} {
			wantPrefix := n >= 0 && n <= len(b) && stdutf8.Valid(b[:n])
			if got := sjutf8.ValidPrefix(b, n); got != wantPrefix {
				t.Fatalf("ValidPrefix(%q, %d) = %v, want %v", b, n, got, wantPrefix)
			}
		}
	})
}

func TestPBTValidPrefixWithIncompleteTail(t *testing.T) {
	rapid.Check(t, func(t *rapid.T) {
		b := pbtUTF8BytesGen().Draw(t, "bytes")
		n := rapid.IntRange(-1, len(b)+1).Draw(t, "n")
		got := sjutf8.ValidPrefixWithIncompleteTail(b, n)
		want := n >= 0 && n <= len(b) && stdutf8.Valid(b[:n])
		if !want && n >= 0 && n <= len(b) {
			for cut := 1; cut <= 3 && cut <= n; cut++ {
				if stdutf8.Valid(b[:n-cut]) && !stdutf8.FullRune(b[n-cut:n]) {
					want = true
					break
				}
			}
		}
		if got != want {
			t.Fatalf("ValidPrefixWithIncompleteTail(%q, %d) = %v, want %v", b, n, got, want)
		}
	})
}

func FuzzPBTUTF8Valid(f *testing.F) {
	f.Add([]byte{0})
	f.Add([]byte("hello"))
	f.Fuzz(rapid.MakeFuzz(func(t *rapid.T) {
		b := pbtUTF8BytesGen().Draw(t, "bytes")
		if sjutf8.Valid(b) != stdutf8.Valid(b) {
			t.Fatalf("Valid(%q) mismatch", b)
		}
	}))
}

func init() {
	// Pin rapid's default seed so plain go test runs are deterministic. An
	// explicit -rapid.seed or RAPID_SEED value takes precedence.
	if f := flag.Lookup("rapid.seed"); f != nil && f.Value.String() == "0" {
		_ = f.Value.Set("0x534a000000000008")
	}
}
