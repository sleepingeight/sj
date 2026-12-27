package encode

import (
	"bytes"
	"errors"
	"testing"
)

// ifaceMarker is a non-empty interface: its values open with an itab word, so
// the encoder must recover the dynamic value and not read an eface.
type ifaceMarker interface {
	Marker()
}

type ifacePoint struct {
	X int `json:"x"`
}

func (*ifacePoint) Marker() {}

type ifaceText string

func (ifaceText) Marker() {}

func (v ifaceText) MarshalText() ([]byte, error) {
	return []byte("text:" + string(v)), nil
}

type ifaceHook struct {
	Y int
}

func (*ifaceHook) Marker() {}

func (*ifaceHook) MarshalJSON() ([]byte, error) {
	return []byte(`"hook"`), nil
}

type ifaceErrHook struct{}

func (*ifaceErrHook) Marker() {}

func (*ifaceErrHook) MarshalJSON() ([]byte, error) {
	return nil, errors.New("boom")
}

type ifaceNamedSlice []int

func (ifaceNamedSlice) Marker() {}

type ifaceMap map[string]int

func (ifaceMap) Marker() {}

type ifaceHolder struct {
	A ifaceMarker `json:"a"`
	B ifaceMarker `json:"b"`
}

func TestMarshalNonEmptyInterfaceElements(t *testing.T) {
	ptr := &ifacePoint{X: 1}
	var nilIface ifaceMarker

	check := func(name string, v any, want string) {
		t.Helper()
		if got := marshalString(t, v); got != want {
			t.Fatalf("%s: Marshal = %s, want %s", name, got, want)
		}
	}

	check("[]I pointer", []ifaceMarker{ptr}, `[{"x":1}]`)
	check("[]I mixed", []ifaceMarker{ptr, nilIface, ifaceText("a")},
		`[{"x":1},null,"text:a"]`)
	check("[]I empty", []ifaceMarker{}, `[]`)
	check("[]I nil", []ifaceMarker(nil), `null`)
	check("[2]I", [2]ifaceMarker{ptr, nilIface}, `[{"x":1},null]`)
	check("map[string]I", map[string]ifaceMarker{"a": ptr}, `{"a":{"x":1}}`)
	check("map[string]I nil value", map[string]ifaceMarker{"b": nilIface}, `{"b":null}`)
	check("map[string]I empty", map[string]ifaceMarker{}, `{}`)
	check("struct fields", ifaceHolder{A: ptr}, `{"a":{"x":1},"b":null}`)
	check("struct fields value", ifaceHolder{A: ifaceText("b"), B: ptr},
		`{"a":"text:b","b":{"x":1}}`)
	check("struct pointer", &ifaceHolder{A: ptr, B: ifaceText("c")},
		`{"a":{"x":1},"b":"text:c"}`)
	check("[]I hook", []ifaceMarker{&ifaceHook{Y: 2}}, `["hook"]`)
	check("[]I named slice", []ifaceMarker{ifaceNamedSlice{1, 2}}, `[[1,2]]`)
	check("[]I named map", []ifaceMarker{ifaceMap{"k": 3}}, `[{"k":3}]`)
	check("any holding iface holder", any(ifaceHolder{A: ptr}),
		`{"a":{"x":1},"b":null}`)

	out, err := Marshal([]ifaceMarker{&ifaceErrHook{}})
	if err == nil {
		t.Fatalf("Marshal erroring hook = %s, want error", out)
	}
}

func TestMarshalNonEmptyInterfaceStreaming(t *testing.T) {
	vals := []any{
		[]ifaceMarker{&ifacePoint{X: 1}, nil},
		[1]ifaceMarker{&ifacePoint{X: 2}},
		map[string]ifaceMarker{"a": &ifacePoint{X: 3}},
		ifaceHolder{A: &ifacePoint{X: 4}},
	}
	want := []string{
		`[{"x":1},null]`,
		`[{"x":2}]`,
		`{"a":{"x":3}}`,
		`{"a":{"x":4},"b":null}`,
	}
	var buf bytes.Buffer
	enc := NewEncoder(&buf)
	for i, v := range vals {
		buf.Reset()
		if err := enc.Encode(v); err != nil {
			t.Fatalf("Encode(%#v): %v", v, err)
		}
		if got := buf.String(); got != want[i] {
			t.Fatalf("Encode(%#v) = %q, want %q", v, got, want[i])
		}
	}
}
