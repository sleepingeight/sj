package number_test

import (
	"testing"

	"github.com/sleepingeight/sj/internal/number"
)

// TestParseODFloat64HeadShortInput guards inputs that end right after the
// optional sign, such as "-" with j == n. No value byte follows.
func TestParseODFloat64HeadShortInput(t *testing.T) {
	cases := []struct {
		b      string
		neg, j int
	}{
		{"-", 1, 1},
		{"", 0, 0},
		{"-", 1, 2},
	}
	for _, tc := range cases {
		b := []byte(tc.b)
		if _, ok := number.ParseODFloat64Head(b, len(b), tc.neg, tc.j); ok {
			t.Errorf("ParseODFloat64Head(%q, neg=%d, j=%d) = ok, want false",
				tc.b, tc.neg, tc.j)
		}
	}
	if _, ok := number.ParseODFloat64Head([]byte("-1"), 2, 1, 1); !ok {
		t.Error(`ParseODFloat64Head("-1") = not ok, want ok`)
	}
}
