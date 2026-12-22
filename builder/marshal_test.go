package builder

import (
	"encoding/json"
	"errors"
	"math"
	"strconv"
	"testing"

	"github.com/sleepingeight/sj"
	"github.com/sleepingeight/sj/dom"
	"github.com/sleepingeight/sj/internal/number"
	"github.com/sleepingeight/sj/ondemand"
)

func marshalString(t *testing.T, v any) string {
	t.Helper()
	out, err := Marshal(v)
	if err != nil {
		t.Fatalf("Marshal(%#v): %v", v, err)
	}
	return string(out)
}

func TestMarshalPrimitives(t *testing.T) {
	ptrInt := 7
	var nilPtr *int
	anyValue := any("wrapped")
	var nilAny any
	rawString := RawString([]byte(`"raw"`))
	rawMessage := RawMessage([]byte(`{"a":[1,2]}`))
	var nilRawString RawString
	var nilRawMessage RawMessage

	cases := []struct {
		name string
		in   any
		want string
	}{
		{"nil", nil, "null"},
		{"bool true", true, "true"},
		{"bool false", false, "false"},
		{"int", -5, "-5"},
		{"int8", int8(math.MinInt8), "-128"},
		{"int16", int16(math.MaxInt16), "32767"},
		{"int32", int32(math.MinInt32), "-2147483648"},
		{"int64 max", int64(math.MaxInt64), "9223372036854775807"},
		{"uint", uint(42), "42"},
		{"uint8", uint8(255), "255"},
		{"uint16", uint16(math.MaxUint16), "65535"},
		{"uint32", uint32(math.MaxUint32), "4294967295"},
		{"uint64 max", uint64(math.MaxUint64), "18446744073709551615"},
		{"uintptr", uintptr(99), "99"},
		{"float64", 1.5, "1.5"},
		{"float64 neg zero", math.Copysign(0, -1), "-0"},
		{"float64 nan", math.NaN(), "null"},
		{"float64 inf", math.Inf(1), "null"},
		{"float32", float32(-2.25), "-2.25"},
		{"float32 nan", float32(math.NaN()), "null"},
		{"string empty", "", `""`},
		{"string", "a\"b\\c\nd\x01", `"a\"b\\c\nd\u0001"`},
		{"string utf8", "café", `"café"`},
		{"bytes", []byte("bytes"), `"bytes"`},
		{"nil bytes", []byte(nil), `""`},
		{"pointer", &ptrInt, "7"},
		{"nil pointer", nilPtr, "null"},
		{"interface", anyValue, `"wrapped"`},
		{"nil interface", nilAny, "null"},
		{"raw string", rawString, `"raw"`},
		{"nil raw string", nilRawString, "null"},
		{"raw message", rawMessage, `{"a":[1,2]}`},
		{"nil raw message", nilRawMessage, "null"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			got := marshalString(t, tc.in)
			if got != tc.want {
				t.Fatalf("Marshal(%#v) = %q, want %q", tc.in, got, tc.want)
			}
			var dst = []byte("pre")
			out, err := MarshalInto(dst, tc.in)
			if err != nil || string(out) != "pre"+tc.want {
				t.Fatalf("MarshalInto(%#v) = %q, %v; want %q", tc.in, out, err, "pre"+tc.want)
			}
		})
	}
	// Concrete types through ToJSON/ToJSONInto match Marshal.
	if got, err := ToJSON(int16(-123)); err != nil || string(got) != "-123" {
		t.Fatalf("ToJSON(int16) = %q, %v", got, err)
	}
	if got, err := ToJSONInto([]byte("pre"), "x\ny"); err != nil || string(got) != `pre"x\ny"` {
		t.Fatalf("ToJSONInto(string) = %q, %v", got, err)
	}
}

func TestMarshalSlicesAndArrays(t *testing.T) {
	check := func(name string, in any, want string) {
		t.Helper()
		if got := marshalString(t, in); got != want {
			t.Fatalf("%s Marshal = %q, want %q", name, got, want)
		}
		var dst []byte
		out, err := MarshalInto(dst, in)
		if err != nil || string(out) != want {
			t.Fatalf("%s MarshalInto = %q, %v, want %q", name, out, err, want)
		}
	}

	ints := []int{-5, 0, 42}
	check("[]int", ints, formatArray(ints, strconv.Itoa))
	check("nil []int", []int(nil), "[]")
	check("[]int8", []int8{math.MinInt8, -1, 0, math.MaxInt8}, "[-128,-1,0,127]")
	check("[]int16", []int16{math.MinInt16, -1, math.MaxInt16}, "[-32768,-1,32767]")
	check("[]int32", []int32{math.MinInt32, math.MaxInt32}, "[-2147483648,2147483647]")
	check("[]int64", []int64{math.MinInt64, math.MaxInt64},
		"[-9223372036854775808,9223372036854775807]")
	check("[]uint", []uint{0, 42}, "[0,42]")
	check("[]uint16", []uint16{0, 65535}, "[0,65535]")
	check("[]uint32", []uint32{0, math.MaxUint32}, "[0,4294967295]")
	check("[]uint64", []uint64{0, math.MaxUint64}, "[0,18446744073709551615]")
	check("[]uintptr", []uintptr{0, 7}, "[0,7]")
	check("[]float64", []float64{0, math.Copysign(0, -1), 1.5, math.NaN(), math.Inf(1)},
		"[0,-0,1.5,null,null]")
	check("[]float32", []float32{
		0, float32(math.Copysign(0, -1)), 2.25, float32(math.Inf(-1)),
	}, "[0,-0,2.25,null]")
	check("[]string", []string{"a", "b\"c", ""}, `["a","b\"c",""]`)
	check("nil []string", []string(nil), "[]")
	check("[]bool", []bool{true, false, true}, "[true,false,true]")
	check("nil []bool", []bool(nil), "[]")
	check("[]byte", []byte("hi\"\n"), `"hi\"\n"`)
	check("[4]byte", [4]byte{0, 1, 127, 255}, "[0,1,127,255]")
	check("[3]int", [3]int{-1, 0, 3}, "[-1,0,3]")
	check("[2]uint16", [2]uint16{1, 65535}, "[1,65535]")
	check("[2]float32", [2]float32{1.5, -0.25}, "[1.5,-0.25]")
	check("[2]float64", [2]float64{1.25, math.Copysign(0, -1)}, "[1.25,-0]")
	check("[2]string", [2]string{"a", "b\n"}, `["a","b\n"]`)
	check("[2]bool", [2]bool{true, false}, "[true,false]")
	check("nested slices", [][]int{{1, 2}, nil, {3}}, "[[1,2],[],[3]]")

	type namedInt int
	type namedString string
	type namedBytes []byte
	check("[]namedInt", []namedInt{1, -2}, "[1,-2]")
	check("[]namedString", []namedString{"a", "b"}, `["a","b"]`)
	check("[2]namedInt", [2]namedInt{3, 4}, "[3,4]")
	check("namedBytes", namedBytes("hi"), `"hi"`)
	check("[]any", []any{1, "x", true, nil, []int{2}}, `[1,"x",true,null,[2]]`)

	// Concrete slice types use the ToJSON fast dispatch.
	for _, sample := range []struct {
		v    any
		want string
	}{
		{[]uint16{1, 2}, "[1,2]"},
		{[]int32{-1, 2}, "[-1,2]"},
		{[]uint32{1, 2}, "[1,2]"},
		{[]int64{-1, 2}, "[-1,2]"},
		{[]uint64{1, 2}, "[1,2]"},
		{[]float32{1.5}, "[1.5]"},
		{[]float64{1.5}, "[1.5]"},
		{[]string{"a"}, `["a"]`},
		{[]bool{false}, "[false]"},
		{[]byte("x"), `"x"`},
	} {
		out, err := ToJSONInto([]byte("pre"), sample.v)
		if err != nil || string(out) != "pre"+sample.want {
			t.Fatalf("ToJSONInto(%T) = %q, %v; want %q", sample.v, out, err, "pre"+sample.want)
		}
	}
}

func TestMarshalStructsMapsAndTags(t *testing.T) {
	type child struct {
		X int    `json:"x"`
		Y string `json:"y"`
	}
	type holder struct {
		Name     string `json:"name"`
		Renamed  int    `json:"renamed,omitempty"`
		Skip     int    `json:"-"`
		unexport int
		Ptr      *child         `json:"ptr"`
		NilPtr   *child         `json:"nilptr"`
		Slice    []int          `json:"slice"`
		NilSlice []int          `json:"nilslice"`
		Map      map[string]int `json:"map"`
		NilMap   map[string]int `json:"nilmap"`
		Any      any            `json:"any"`
		NilAny   any            `json:"nilany"`
		Blob     []byte         `json:"blob"`
	}
	v := holder{
		Name:     "n\"\n",
		unexport: 9,
		Ptr:      &child{X: 1, Y: "café"},
		Slice:    []int{2, 3},
		Map:      map[string]int{"k": 4},
		Any:      []int{5},
		Blob:     []byte("hi"),
	}
	want := `{"name":"n\"\n","renamed":0,"ptr":{"x":1,"y":"café"},` +
		`"nilptr":null,"slice":[2,3],"nilslice":[],"map":{"k":4},` +
		`"nilmap":{},"any":[5],"nilany":null,"blob":"hi"}`
	if got := marshalString(t, v); got != want {
		t.Fatalf("struct Marshal = %q, want %q", got, want)
	}
	if got := marshalString(t, &v); got != want {
		t.Fatalf("struct pointer Marshal = %q, want %q", got, want)
	}
	if got := marshalString(t, struct{}{}); got != "{}" {
		t.Fatalf("empty struct = %q", got)
	}
	type onlyUnexported struct{ hidden int }
	if got := marshalString(t, onlyUnexported{hidden: 1}); got != "{}" {
		t.Fatalf("unexported struct = %q", got)
	}

	type key string
	if got := marshalString(t, map[key]int{"k": 1}); got != `{"k":1}` {
		t.Fatalf("named map key = %q", got)
	}
	out, err := Marshal(map[string]any{"a": []int{1}, "b": map[string]bool{"c": true}})
	if err != nil {
		t.Fatal(err)
	}
	var decoded map[string]any
	if err := json.Unmarshal(out, &decoded); err != nil {
		t.Fatal(err)
	}
	if b, ok := decoded["b"].(map[string]any); !ok || b["c"] != true {
		t.Fatalf("map Marshal decoded = %#v", decoded)
	}
	if _, err := Marshal(map[int]int{1: 2}); !isMarshalTypeError(err) {
		t.Fatalf("map[int]int error = %v", err)
	}
	type badField struct {
		Bad map[int]int `json:"bad"`
	}
	if _, err := Marshal(badField{}); !isMarshalTypeError(err) {
		t.Fatalf("bad struct field error = %v", err)
	}
	for _, unsupported := range []any{
		make(chan int), func() {}, complex(1, 2),
	} {
		if _, err := Marshal(unsupported); !isMarshalTypeError(err) {
			t.Fatalf("Marshal(%T) error = %v", unsupported, err)
		}
	}
}

func isMarshalTypeError(err error) bool {
	if err == nil || sj.CodeOf(err) != sj.CodeIncorrectType {
		return false
	}
	if !errors.Is(err, sj.ErrTypeMismatch) {
		return false
	}
	e, ok := errors.AsType[*sj.Error](err)
	return ok && e.Code == sj.CodeIncorrectType
}

var errMarshalHook = errors.New("marshal hook failed")

type marshalHook struct{ raw string }

func (h marshalHook) MarshalJSON() ([]byte, error) {
	return []byte(h.raw), nil
}

type failingMarshalHook struct{}

func (failingMarshalHook) MarshalJSON() ([]byte, error) {
	return nil, errMarshalHook
}

type rawJSONHook struct{ raw string }

func (h rawJSONHook) RawJSON() ([]byte, error) {
	return []byte(h.raw), nil
}

type failingRawJSONHook struct{}

func (failingRawJSONHook) RawJSON() ([]byte, error) {
	return nil, errMarshalHook
}

func TestMarshalRawHooks(t *testing.T) {
	if got := marshalString(t, marshalHook{`{"custom":true}`}); got != `{"custom":true}` {
		t.Fatalf("MarshalJSON hook = %q", got)
	}
	if got := marshalString(t, rawJSONHook{`[1,2]`}); got != `[1,2]` {
		t.Fatalf("RawJSON hook = %q", got)
	}
	holder := struct {
		M marshalHook `json:"m"`
		R rawJSONHook `json:"r"`
		B marshalHook `json:"b"`
	}{marshalHook{`1`}, rawJSONHook{`{"x":2}`}, marshalHook{`[3]`}}
	if got := marshalString(t, holder); got != `{"m":1,"r":{"x":2},"b":[3]}` {
		t.Fatalf("nested hooks = %q", got)
	}
	if _, err := Marshal(failingMarshalHook{}); !errors.Is(err, errMarshalHook) {
		t.Fatalf("failing MarshalJSON error = %v", err)
	}
	if _, err := Marshal(failingRawJSONHook{}); !errors.Is(err, errMarshalHook) {
		t.Fatalf("failing RawJSON error = %v", err)
	}
	if _, err := Marshal(struct {
		F failingMarshalHook `json:"f"`
	}{}); !errors.Is(err, errMarshalHook) {
		t.Fatalf("nested hook error = %v", err)
	}
}

func TestMarshalDOMAndOnDemandValues(t *testing.T) {
	const input = `{"a":[1,2.5,"x",true,null],"b":{"c":"é"}}`
	el, err := dom.Parse([]byte(input))
	if err != nil {
		t.Fatal(err)
	}
	if got := marshalString(t, el); got != input {
		t.Fatalf("Marshal(dom.Element) = %q, want %q", got, input)
	}
	child, err := el.Get("a")
	if err != nil {
		t.Fatal(err)
	}
	if got, err := ToJSON(child); err != nil || string(got) != `[1,2.5,"x",true,null]` {
		t.Fatalf("ToJSON(dom child) = %q, %v", got, err)
	}
	obj, err := el.Object()
	if err != nil {
		t.Fatal(err)
	}
	if got := marshalString(t, obj); got != input {
		t.Fatalf("Marshal(dom.Object) = %q", got)
	}
	arr, err := child.Array()
	if err != nil {
		t.Fatal(err)
	}
	if got := marshalString(t, arr); got != `[1,2.5,"x",true,null]` {
		t.Fatalf("Marshal(dom.Array) = %q", got)
	}
	if _, err := Marshal(dom.Element{}); sj.CodeOf(err) != sj.CodeTape {
		t.Fatalf("Marshal(zero dom.Element) error = %v", err)
	}
	if _, err := Marshal(dom.Object{}); sj.CodeOf(err) != sj.CodeTape {
		t.Fatalf("Marshal(zero dom.Object) error = %v", err)
	}

	var p ondemand.Parser
	doc, err := p.Iterate([]byte(input))
	if err != nil {
		t.Fatal(err)
	}
	root := doc.Root()
	if got := marshalString(t, root); got != input {
		t.Fatalf("Marshal(ondemand.Value) = %q, want %q", got, input)
	}
	if got := marshalString(t, doc); got != input {
		t.Fatalf("Marshal(*ondemand.Document) = %q, want %q", got, input)
	}
	ov, err := doc.FindField("b")
	if err != nil {
		t.Fatal(err)
	}
	odObj, err := ov.Object()
	if err != nil {
		t.Fatal(err)
	}
	if got := marshalString(t, odObj); got != `{"c":"é"}` {
		t.Fatalf("Marshal(ondemand.Object) = %q", got)
	}
	av, err := doc.FindFieldUnordered("a")
	if err != nil {
		t.Fatal(err)
	}
	odArr, err := av.Array()
	if err != nil {
		t.Fatal(err)
	}
	if got := marshalString(t, odArr); got != `[1,2.5,"x",true,null]` {
		t.Fatalf("Marshal(ondemand.Array) = %q", got)
	}

	type rawFields struct {
		M RawMessage `json:"m"`
		S RawString  `json:"s"`
		N RawMessage `json:"n"`
	}
	raws := rawFields{
		M: RawMessage([]byte(`{"raw":[1,2]}`)),
		S: RawString([]byte(`"a\nb"`)),
	}
	if got := marshalString(t, raws); got != `{"m":{"raw":[1,2]},"s":"a\nb","n":null}` {
		t.Fatalf("raw fields = %q", got)
	}
	// Builder raw aliases are the On-Demand types.
	aliasCheck := acceptODRawMessage(RawMessage([]byte(`[]`)))
	if got := marshalString(t, aliasCheck); got != `[]` {
		t.Fatalf("alias raw message = %q", got)
	}
}

func acceptODRawMessage(m ondemand.RawMessage) ondemand.RawMessage { return m }

func TestCheckedMarshalNeedOverflow(t *testing.T) {
	const maxInt = int(^uint(0) >> 1)
	checks := []struct {
		per   int
		slack int
	}{
		{5, 4}, {6, 4}, {7, 4}, {11, 4}, {12, 4}, {21, 4},
		{16, number.FloatWriteSlack}, {25, number.FloatWriteSlack},
	}
	for _, tc := range checks {
		if got, ok := checkedMarshalNeed(0, tc.per, tc.slack); !ok || got != 2+tc.slack {
			t.Fatalf("checkedMarshalNeed(0,%d,%d) = %d, %v", tc.per, tc.slack, got, ok)
		}
		maxCount := (maxInt - 2 - tc.slack) / tc.per
		if need, ok := checkedMarshalNeed(maxCount, tc.per, tc.slack); !ok ||
			need != 2+maxCount*tc.per+tc.slack || need < 0 {
			t.Fatalf("checkedMarshalNeed(maxCount=%d,%d,%d) = %d, %v",
				maxCount, tc.per, tc.slack, need, ok)
		}
		if _, ok := checkedMarshalNeed(maxCount+1, tc.per, tc.slack); ok {
			t.Fatalf("checkedMarshalNeed(overflow count=%d,%d,%d) accepted",
				maxCount+1, tc.per, tc.slack)
		}
	}
	for _, tc := range []struct{ count, per, slack int }{
		{-1, 21, 4}, {1, 0, 4}, {1, -1, 4}, {1, 21, -1},
	} {
		if _, ok := checkedMarshalNeed(tc.count, tc.per, tc.slack); ok {
			t.Fatalf(
				"checkedMarshalNeed(%d,%d,%d) accepted invalid input",
				tc.count,
				tc.per,
				tc.slack,
			)
		}
	}
}
