package encode

import (
	"bytes"
	"testing"
	"time"
)

type zeroStructCount struct{ N int }

func (z zeroStructCount) IsZero() bool { return z.N == 42 }

type zeroPtrCount struct{ N int }

func (z *zeroPtrCount) IsZero() bool { return z.N == 42 }

type zeroMarker interface {
	ZeroMarker()
	IsZero() bool
}

// plainMarker does not embed IsZero, so values of this interface type fall
// back to reflect zero semantics.
type plainMarker interface{ ZeroMarker() }

type zeroIfaceValue struct{ N int }

func (*zeroIfaceValue) ZeroMarker() {}

func (z *zeroIfaceValue) IsZero() bool { return z.N == 42 }

type zeroEmbedded struct {
	Inner int `json:"inner,omitzero"`
}

type zeroEmbeddedOuter struct {
	zeroEmbedded
	Tail int `json:"tail,omitzero"`
}

func TestMarshalOmitZero(t *testing.T) {
	check := func(name string, v any, want string) {
		t.Helper()
		if got := marshalString(t, v); got != want {
			t.Fatalf("%s: Marshal = %s, want %s", name, got, want)
		}
	}

	type scalars struct {
		I  int     `json:"i,omitzero"`
		U  uint    `json:"u,omitzero"`
		F  float64 `json:"f,omitzero"`
		B  bool    `json:"b,omitzero"`
		S  string  `json:"s,omitzero"`
		P  *int    `json:"p,omitzero"`
		If any     `json:"if,omitzero"`
	}
	check("scalars zero", scalars{}, `{}`)
	n := 1
	check("scalars set", scalars{I: 1, U: 2, F: 3, B: true, S: "x", P: &n, If: 4},
		`{"i":1,"u":2,"f":3,"b":true,"s":"x","p":1,"if":4}`)

	type containers struct {
		Slice []int          `json:"slice,omitzero"`
		Map   map[string]int `json:"map,omitzero"`
		Arr   [2]int         `json:"arr,omitzero"`
		Zero  [0]int         `json:"zero,omitzero"`
	}
	// A non-nil empty slice or map is zero; a non-nil array of length two is
	// not.
	check("containers nil", containers{}, `{}`)
	check("containers empty", containers{Slice: []int{}, Map: map[string]int{}},
		`{"slice":[],"map":{}}`)
	check("containers non-zero array", containers{Arr: [2]int{0, 1}}, `{"arr":[0,1]}`)

	type methods struct {
		A zeroStructCount  `json:"a,omitzero"`
		B *zeroStructCount `json:"b,omitzero"`
		C zeroPtrCount     `json:"c,omitzero"`
		D *zeroPtrCount    `json:"d,omitzero"`
		E time.Time        `json:"e,omitzero"`
	}
	check("methods zero", methods{}, `{"a":{"N":0},"c":{"N":0}}`)
	byValue := zeroStructCount{N: 42}
	byPtr := &zeroStructCount{N: 42}
	byAddr := zeroPtrCount{42}
	check("methods IsZero true",
		methods{A: byValue, B: byPtr, C: byAddr, D: &byAddr},
		`{}`)
	check("methods IsZero false",
		methods{
			A: zeroStructCount{N: 1},
			B: &zeroStructCount{N: 1},
			C: zeroPtrCount{N: 1},
			D: &zeroPtrCount{N: 1},
			E: time.Date(2024, 1, 2, 3, 4, 5, 0, time.UTC),
		},
		`{"a":{"N":1},"b":{"N":1},"c":{"N":1},"d":{"N":1},`+
			`"e":"2024-01-02T03:04:05Z"}`)

	type ifaceHolder struct {
		V zeroMarker  `json:"v,omitzero"`
		W zeroMarker  `json:"w,omitzero"`
		X zeroMarker  `json:"x,omitzero"`
		P plainMarker `json:"p,omitzero"`
		Q plainMarker `json:"q,omitzero"`
	}
	check("interface nil", ifaceHolder{}, `{}`)
	check("interface nil pointer", ifaceHolder{V: (*zeroIfaceValue)(nil)}, `{}`)
	check("interface IsZero true", ifaceHolder{W: &zeroIfaceValue{N: 42}}, `{}`)
	check("interface IsZero false", ifaceHolder{X: &zeroIfaceValue{N: 1}},
		`{"x":{"N":1}}`)
	// An interface type without IsZero in its method set uses reflect zero
	// semantics. A non-nil interface that holds a nil pointer is not zero.
	check("interface without IsZero", ifaceHolder{P: (*zeroIfaceValue)(nil)},
		`{"p":null}`)
	check("interface without IsZero nil", ifaceHolder{Q: nil}, `{}`)

	type combined struct {
		A []int  `json:"a,omitempty,omitzero"`
		B int    `json:"b,omitempty,omitzero"`
		C *int   `json:"c,omitempty,omitzero"`
		D [2]int `json:"d,omitempty,omitzero"`
		E string `json:"e,omitempty,omitzero"`
	}
	// The empty-slice test of omitempty applies even when a non-nil slice is not
	// zero. This matches the either-option rule of encoding/json.
	check("combined zero", combined{}, `{}`)
	check("combined empty slice", combined{A: []int{}}, `{}`)
	check("combined non-empty slice", combined{A: []int{1}}, `{"a":[1]}`)
	check("combined non-zero array", combined{D: [2]int{0, 1}}, `{"d":[0,1]}`)
	_ = combined{C: &n, E: "x"}

	check("embedded zero", zeroEmbeddedOuter{}, `{}`)
	check("embedded set", zeroEmbeddedOuter{zeroEmbedded{Inner: 1}, 2}, `{"inner":1,"tail":2}`)
	check("pointer to struct", &methods{}, `{"a":{"N":0},"c":{"N":0}}`)
}

func TestMarshalOmitZeroStreaming(t *testing.T) {
	vals := []any{
		zeroEmbeddedOuter{},
		zeroEmbeddedOuter{zeroEmbedded{Inner: 1}, 0},
		struct {
			A int              `json:"a,omitzero"`
			B *zeroStructCount `json:"b,omitzero"`
			C *zeroStructCount `json:"c,omitzero"`
		}{B: &zeroStructCount{N: 42}, C: &zeroStructCount{N: 1}},
	}
	want := []string{
		`{}`,
		`{"inner":1}`,
		`{"c":{"N":1}}`,
	}
	for i, v := range vals {
		var buf bytes.Buffer
		if err := NewEncoder(&buf).Encode(v); err != nil {
			t.Fatalf("Encode(%#v): %v", v, err)
		}
		if got := buf.String(); got != want[i] {
			t.Fatalf("Encode(%#v) = %q, want %q", v, got, want[i])
		}
	}
}
