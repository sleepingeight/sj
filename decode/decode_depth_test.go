package decode

import (
	"strings"
	"testing"
)

// TestUnmarshalDepthLimitMatchesValid checks the nesting limit shared by
// ValidJSON and UnmarshalJSON. Documents up to 10000 levels decode. Deeper
// documents fail with an error and do not hit a lower internal cap.
func TestUnmarshalDepthLimitMatchesValid(t *testing.T) {
	for _, depth := range []int{100, 1024, 1025, 5000, 9999, 10000} {
		data := []byte(strings.Repeat("[", depth) + strings.Repeat("]", depth))
		if !ValidJSON(data) {
			t.Fatalf("ValidJSON rejected depth %d", depth)
		}
		var v any
		if err := UnmarshalJSON(data, &v); err != nil {
			t.Fatalf("UnmarshalJSON rejected depth %d: %v", depth, err)
		}
	}
	for _, depth := range []int{10001, 100000} {
		data := []byte(strings.Repeat("[", depth) + strings.Repeat("]", depth))
		if ValidJSON(data) {
			t.Errorf("ValidJSON accepted depth %d above limit", depth)
		}
		var v any
		if err := UnmarshalJSON(data, &v); err == nil {
			t.Errorf("UnmarshalJSON accepted depth %d above limit", depth)
		}
	}
}
