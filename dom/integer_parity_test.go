package dom_test

import (
	"math"
	"testing"

	"github.com/sleepingeight/sj/dom"
)

// This file mirrors tests/dom/integer_tests.cpp: the int64/uint64 limits of
// the number parser and of the typed getters.

func TestDOMIntegerLimitsParity(t *testing.T) {
	var p dom.Parser
	cases := []struct {
		raw     string
		signed  bool
		wantI64 int64
		wantU64 uint64
	}{
		{"9223372036854775807", true, math.MaxInt64, math.MaxInt64},
		{"18446744073709551615", false, 0, math.MaxUint64},
		{"0", true, 0, 0},
		{"-9223372036854775808", true, math.MinInt64, 0},
		{"9223372036854775808", false, 0, uint64(math.MaxInt64) + 1},
	}
	for _, tc := range cases {
		input := `{"key": ` + tc.raw + `}`
		root, err := p.Parse([]byte(input))
		if err != nil {
			t.Fatalf("%s: %v", input, err)
		}
		key, err := root.Get("key")
		if err != nil {
			t.Fatalf("%s: %v", input, err)
		}
		if tc.signed {
			got, err := key.Int64()
			if err != nil || got != tc.wantI64 {
				t.Fatalf("%s: Int64 = %d, %v; want %d", input, got, err, tc.wantI64)
			}
			if !key.IsInt64() {
				t.Fatalf("%s: IsInt64 = false", input)
			}
		}
		if tc.wantU64 != 0 || tc.raw == "0" {
			got, err := key.Uint64()
			if err != nil || got != tc.wantU64 {
				t.Fatalf("%s: Uint64 = %d, %v; want %d", input, got, err, tc.wantU64)
			}
			if !key.IsUint64() {
				t.Fatalf("%s: IsUint64 = false", input)
			}
		}
	}
}
