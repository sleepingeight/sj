package dom_test

import (
	"testing"

	"github.com/sleepingeight/sj"
	"github.com/sleepingeight/sj/dom"
)

// This file mirrors tests/dom/pointercheck.cpp (RFC 6901 JSON Pointer).
// The deprecated pre-0.4 `.at("key/string")` API is not part of the Go API.

func compactJSON(t *testing.T, el dom.Element) string {
	t.Helper()
	out, err := el.MarshalJSON()
	if err != nil {
		t.Fatalf("MarshalJSON: %v", err)
	}
	return string(out)
}

func checkPointerError(t *testing.T, el dom.Element, pointer string, want sj.Code) {
	t.Helper()
	_, err := el.AtPointer(pointer)
	if err == nil {
		t.Fatalf("AtPointer(%q) succeeded, want %v", pointer, want)
	}
	if got := sj.CodeOf(err); got != want {
		t.Fatalf("AtPointer(%q) error = %v, want code %v", pointer, err, want)
	}
}

const pointerTestJSON = `{
    "/~01abc": [
      0,
      {
        "\\\" 0": [
          "value0",
          "value1"
        ]
      }
    ],
    "0": "0 ok",
    "01": "01 ok",
    "": "empty ok",
    "arr": []
  }`

const pointerTestRFCJSON = `{
      "foo": ["bar", "baz"],
      "": 0,
      "a/b": 1,
      "c%d": 2,
      "e^f": 3,
      "g|h": 4,
      "i\\j": 5,
      "k\"l": 6,
      " ": 7,
      "m~n": 8
   }`

func TestDOMPointerCheckParity(t *testing.T) {
	var p dom.Parser
	root, err := p.Parse([]byte(pointerTestRFCJSON))
	if err != nil {
		t.Fatal(err)
	}
	success := []struct {
		pointer string
		want    string
	}{
		{"", `{"foo":["bar","baz"],"":0,"a/b":1,"c%d":2,"e^f":3,` +
			`"g|h":4,"i\\j":5,"k\"l":6," ":7,"m~n":8}`},
		{"/foo", `["bar","baz"]`},
		{"/foo/0", `"bar"`},
		{"/", `0`},
		{"/a~1b", `1`},
		{"/c%d", `2`},
		{"/e^f", `3`},
		{"/g|h", `4`},
		{"/i\\j", `5`},
		{"/k\"l", `6`},
		{"/ ", `7`},
		{"/m~0n", `8`},
	}
	for _, tc := range success {
		got, err := root.AtPointer(tc.pointer)
		if err != nil {
			t.Fatalf("AtPointer(%q): %v", tc.pointer, err)
		}
		if s := compactJSON(t, got); s != tc.want {
			t.Errorf("AtPointer(%q) = %s, want %s", tc.pointer, s, tc.want)
		}
	}

	root, err = p.Parse([]byte(pointerTestJSON))
	if err != nil {
		t.Fatal(err)
	}
	success = []struct {
		pointer string
		want    string
	}{
		{"", `{"/~01abc":[0,{"\\\" 0":["value0","value1"]}],` +
			`"0":"0 ok","01":"01 ok","":"empty ok","arr":[]}`},
		{"/~1~001abc", `[0,{"\\\" 0":["value0","value1"]}]`},
		{"/~1~001abc/1", `{"\\\" 0":["value0","value1"]}`},
		{"/~1~001abc/1/\\\" 0", `["value0","value1"]`},
		{"/~1~001abc/1/\\\" 0/0", `"value0"`},
		{"/~1~001abc/1/\\\" 0/1", `"value1"`},
		{"/arr", `[]`},
		{"/0", `"0 ok"`},
		{"/01", `"01 ok"`},
	}
	for _, tc := range success {
		got, err := root.AtPointer(tc.pointer)
		if err != nil {
			t.Fatalf("AtPointer(%q): %v", tc.pointer, err)
		}
		if s := compactJSON(t, got); s != tc.want {
			t.Errorf("AtPointer(%q) = %s, want %s", tc.pointer, s, tc.want)
		}
	}

	failure := []struct {
		pointer string
		want    sj.Code
	}{
		{"/~1~001abc/1/\\\" 0/2", sj.CodeIndexOutOfBounds},
		{"/arr/0", sj.CodeIndexOutOfBounds},
		{"~1~001abc", sj.CodeInvalidJSONPointer},
		{"/~01abc", sj.CodeNoSuchField},
		{"/~1~001abc/01", sj.CodeInvalidJSONPointer},
		{"/~1~001abc/", sj.CodeInvalidJSONPointer},
		{"/~1~001abc/18446744073709551616", sj.CodeIndexOutOfBounds},
		{"/~1~001abc/-", sj.CodeIndexOutOfBounds},
	}
	for _, tc := range failure {
		checkPointerError(t, root, tc.pointer, tc.want)
	}
}

func TestDOMPointerCheckModernSupportParity(t *testing.T) {
	var p dom.Parser
	root, err := p.Parse([]byte(`{"key": "value", "array": [0, 1, 2]}`))
	if err != nil {
		t.Fatal(err)
	}
	key, err := root.AtPointer("/key")
	if err != nil {
		t.Fatal(err)
	}
	if s, err := key.String(); err != nil || s != "value" {
		t.Fatalf("/key = %q, %v", s, err)
	}
	if n, err := root.AtPointer("/array/0"); err != nil || n.MustInt64() != 0 {
		t.Fatalf("/array/0 = %v, %v", n, err)
	}
	inner, err := root.AtPointer("/array")
	if err != nil {
		t.Fatal(err)
	}
	if n, err := inner.AtPointer("/0"); err != nil || n.MustInt64() != 0 {
		t.Fatalf("/array then /0 = %v, %v", n, err)
	}
	checkPointerError(t, root, "/no_such_key", sj.CodeNoSuchField)
	checkPointerError(t, root, "/array/9", sj.CodeIndexOutOfBounds)
	checkPointerError(t, root, "/array/not_a_num", sj.CodeIncorrectType)
	checkPointerError(t, root, "/array/", sj.CodeInvalidJSONPointer)
}

func TestDOMPointerCheckIssue1142Parity(t *testing.T) {
	var p dom.Parser
	root, err := p.Parse([]byte(`[1,2,{"1":"bla"}]`))
	if err != nil {
		t.Fatal(err)
	}
	e0, err := root.At(0)
	if err != nil {
		t.Fatal(err)
	}
	if got, err := e0.AtPointer(""); err != nil || compactJSON(t, got) != "1" {
		t.Fatalf("at(0) empty pointer = %v, %v", got, err)
	}
	o, err := root.At(2)
	if err != nil {
		t.Fatal(err)
	}
	if got, err := o.AtPointer(""); err != nil || compactJSON(t, got) != `{"1":"bla"}` {
		t.Fatalf("at(2) empty pointer = %v, %v", got, err)
	}
	inner, err := o.AtPointer("/1")
	if err != nil {
		t.Fatal(err)
	}
	if s, err := inner.AtPointer(""); err != nil {
		t.Fatalf("empty pointer after /1: %v", err)
	} else if v, _ := s.String(); v != "bla" {
		t.Fatalf("empty pointer after /1 = %q, want bla", v)
	}
	scalar, err := p.Parse([]byte(`"just a string"`))
	if err != nil {
		t.Fatal(err)
	}
	empty, err := scalar.AtPointer("")
	if err != nil {
		t.Fatal(err)
	}
	if s, _ := empty.String(); s != "just a string" {
		t.Fatalf("scalar empty pointer = %q", s)
	}
	emptyArr, err := p.Parse([]byte(`[]`))
	if err != nil {
		t.Fatal(err)
	}
	if got, err := emptyArr.AtPointer(""); err != nil || compactJSON(t, got) != "[]" {
		t.Fatalf("[] empty pointer = %v, %v", got, err)
	}
}

func TestDOMPointerCheckIssue2154Parity(t *testing.T) {
	var p dom.Parser
	root, err := p.Parse([]byte(`{"obj":{"s":"42","n":42,"f":4.2}}`))
	if err != nil {
		t.Fatal(err)
	}
	sfield, err := root.AtPointer("/obj/s")
	if err != nil {
		t.Fatal(err)
	}
	if s, _ := sfield.String(); s != "42" {
		t.Fatalf("/obj/s = %q", s)
	}
	nfield, err := root.AtPointer("/obj/n")
	if err != nil {
		t.Fatal(err)
	}
	if n, _ := nfield.Int64(); n != 42 {
		t.Fatalf("/obj/n = %d", n)
	}
	for _, pointer := range []string{
		"/obj/X/42", "/obj/s/42", "/obj/n/42", "/obj/f/4.2", "/obj/f/~1",
	} {
		checkPointerError(t, root, pointer, sj.CodeNoSuchField)
	}
	for _, pointer := range []string{"/obj/f/4~", "/obj/f/~"} {
		checkPointerError(t, root, pointer, sj.CodeInvalidJSONPointer)
	}
}

func TestDOMPointerCheckDemoParity(t *testing.T) {
	const carsJSON = `[
  { "make": "Toyota", "model": "Camry",  "year": 2018, "tire_pressure": [ 40.1, 39.9, 37.7,` +
		` 40.4 ] },
  { "make": "Kia",    "model": "Soul",   "year": 2012, "tire_pressure": [ 30.1, 31.0, 28.6,` +
		` 28.7 ] },
  { "make": "Toyota", "model": "Tercel", "year": 1999, "tire_pressure": [ 29.8, 30.0, 30.2, 30.5 ] }
]`
	var p dom.Parser
	cars, err := p.Parse([]byte(carsJSON))
	if err != nil {
		t.Fatal(err)
	}
	x, err := cars.AtPointer("/0/tire_pressure/1")
	if err != nil {
		t.Fatal(err)
	}
	if f, _ := x.Float64(); f != 39.9 {
		t.Fatalf("first tire pressure = %v, want 39.9", f)
	}
	arr, err := cars.Array()
	if err != nil {
		t.Fatal(err)
	}
	var measured []float64
	for _, carElement := range arr.Elements() {
		car, err := carElement.Object()
		if err != nil {
			t.Fatal(err)
		}
		pressure, err := car.AtPointer("/tire_pressure/1")
		if err != nil {
			t.Fatal(err)
		}
		measured = append(measured, pressure.MustFloat64())
	}
	want := []float64{39.9, 31, 30}
	if len(measured) != len(want) {
		t.Fatalf("measured %v, want %v", measured, want)
	}
	for i := range want {
		if measured[i] != want[i] {
			t.Fatalf("measured %v, want %v", measured, want)
		}
	}
}
