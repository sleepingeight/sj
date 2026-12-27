package encode

import (
	"encoding/json"
	"reflect"
	"testing"
)

type optTextKey string

func (k optTextKey) MarshalText() ([]byte, error) {
	return []byte("key:" + string(k)), nil
}

type optLargeValue struct {
	Pad   [160]int64
	Inner map[string]string
}

type optNestedMaps struct {
	A map[int64]string
	B map[string]map[string]string
	C map[string]optLargeValue
	D map[uint64][]uint64
	E map[optTextKey]int
}

// TestFastMarshalMapsArena checks the map scratch arena reuse for nested and
// oversized map values. It also checks that the fast encoder agrees with the
// reflective plan encoder.
func TestFastMarshalMapsArena(t *testing.T) {
	large := optLargeValue{
		Inner: map[string]string{"deep": "value"},
	}
	for i := range large.Pad {
		large.Pad[i] = int64(i) - 80
	}
	v := optNestedMaps{
		A: map[int64]string{1: "one", -2: "minus"},
		B: map[string]map[string]string{
			"outer": {"inner": "text", "quote\"": "x\n"},
		},
		C: map[string]optLargeValue{"large": large},
		D: map[uint64][]uint64{7: {1, 2, 3}},
		E: map[optTextKey]int{"alpha": 5},
	}
	wantBytes, err := json.Marshal(v)
	if err != nil {
		t.Fatalf("json.Marshal: %v", err)
	}
	var wantVal any
	if err := json.Unmarshal(wantBytes, &wantVal); err != nil {
		t.Fatalf("unmarshal stdlib output: %v", err)
	}
	for _, ptr := range []bool{false, true} {
		var input any = v
		if ptr {
			input = &v
		}
		got, err := Marshal(input)
		if err != nil {
			t.Fatalf("Marshal(ptr=%v): %v", ptr, err)
		}
		var gotVal any
		if err := json.Unmarshal(got, &gotVal); err != nil {
			t.Fatalf("unmarshal Marshal output: %v", err)
		}
		if !reflect.DeepEqual(gotVal, wantVal) {
			t.Fatalf("Marshal(ptr=%v) decoded mismatch:\n got %v\nwant %v",
				ptr, gotVal, wantVal)
		}
	}
}
