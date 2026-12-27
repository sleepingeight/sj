package decode

import "testing"

// TestUnmarshalIncompleteNumberNoPanic checks numeric tokens that end after
// a sign or an exponent marker, such as "-". The call must return an error
// and must not panic. The target must stay unchanged.
func TestUnmarshalIncompleteNumberNoPanic(t *testing.T) {
	inputs := []string{"-", "1e", "1e+", "1e-", "1.", "-.", "-e1", "-E"}
	for _, input := range inputs {
		data := []byte(input)
		var f float64 = 7
		if err := UnmarshalJSON(data, &f); err == nil {
			t.Errorf("UnmarshalJSON(%q, &float64) succeeded, want error", input)
		} else if f != 7 {
			t.Errorf("UnmarshalJSON(%q, &float64) modified target to %v", input, f)
		}
		var i int64 = 7
		if err := UnmarshalJSON(data, &i); err == nil {
			t.Errorf("UnmarshalJSON(%q, &int64) succeeded, want error", input)
		} else if i != 7 {
			t.Errorf("UnmarshalJSON(%q, &int64) modified target to %v", input, i)
		}
		var v any
		if err := UnmarshalJSON(data, &v); err == nil {
			t.Errorf("UnmarshalJSON(%q, &any) succeeded, want error", input)
		} else if v != nil {
			t.Errorf("UnmarshalJSON(%q, &any) modified target to %v", input, v)
		}
	}
}
