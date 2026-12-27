package utf8_test

import (
	"strings"
	"testing"
	stdutf8 "unicode/utf8"

	sjutf8 "github.com/sleepingeight/sj/internal/utf8"
)

func FuzzUTF8Valid(f *testing.F) {
	for _, seed := range []string{
		"",
		"hello",
		"\xc3\xa9",
		"\xc3",
		"\xc0\x80",
		"\xe0\x80\x80",
		"\xed\xa0\x80",
		"\xf0\x90\x80\x80",
		"\xf4\x90\x80\x80",
		"\xff",
		"a\x80b",
		strings.Repeat("x", 63) + "\xc3\xa9",
		strings.Repeat("x", 64) + "\xe2\x82",
		strings.Repeat("x", 65) + "\xf0\x9f\x98\x80",
	} {
		f.Add([]byte(seed))
	}
	f.Fuzz(func(t *testing.T, data []byte) {
		if len(data) > 4096 {
			t.Skip()
		}
		want := stdutf8.Valid(data)
		if got := sjutf8.Valid(data); got != want {
			t.Fatalf("Valid(%q) = %v, want %v", data, got, want)
		}
		cuts := []int{-1, 0, len(data) / 2, len(data), len(data) + 1}
		for _, n := range cuts {
			wantPrefix := n >= 0 && n <= len(data) && stdutf8.Valid(data[:n])
			if got := sjutf8.ValidPrefix(data, n); got != wantPrefix {
				t.Fatalf("ValidPrefix(%q, %d) = %v, want %v", data, n, got, wantPrefix)
			}
		}
	})
}
