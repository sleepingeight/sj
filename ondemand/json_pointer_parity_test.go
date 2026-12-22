//nolint:lll // Verbatim C++ JSON inputs and long test tables.
package ondemand_test

import (
	"strconv"
	"testing"

	"github.com/sleepingeight/sj"
	"github.com/sleepingeight/sj/ondemand"
)

// This file mirrors tests/ondemand/ondemand_json_pointer_tests.cpp.

const pointerTestJSON = `
    {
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
    }
    `

const pointerRFCJSON = `
    {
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
    }
    `

func pointerSuccess(t *testing.T, input, pointer, expected string) {
	t.Helper()
	p := new(ondemand.Parser)
	doc, err := p.Iterate([]byte(input))
	if err != nil {
		t.Fatalf("iterate: %v", err)
	}
	val, err := doc.AtPointer(pointer)
	if err != nil {
		t.Fatalf("at_pointer(%q): %v", pointer, err)
	}
	raw, err := val.RawJSON()
	if err != nil || string(raw) != expected {
		t.Fatalf("at_pointer(%q) = %q, %v; want %q", pointer, raw, err, expected)
	}

	// The value must also be usable through its type-specific accessor.
	doc, err = p.Iterate([]byte(input))
	if err != nil {
		t.Fatalf("iterate: %v", err)
	}
	val, err = doc.AtPointer(pointer)
	if err != nil {
		t.Fatalf("at_pointer(%q): %v", pointer, err)
	}
	typ, err := val.Type()
	if err != nil {
		t.Fatalf("type: %v", err)
	}
	switch typ {
	case ondemand.TypeArray:
		_, err = val.Array()
	case ondemand.TypeObject:
		_, err = val.Object()
	case ondemand.TypeNumber:
		_, err = val.Float64()
	case ondemand.TypeString:
		_, err = val.String()
	case ondemand.TypeBool:
		_, err = val.Bool()
	case ondemand.TypeNull:
		_, err = val.IsNull()
	default:
		t.Fatalf("unexpected type %v", typ)
	}
	if err != nil {
		t.Fatalf("accessor for %v: %v", typ, err)
	}
}

func pointerFailure(t *testing.T, input, pointer string, code sj.Code) {
	t.Helper()
	doc, err := new(ondemand.Parser).Iterate([]byte(input))
	if err != nil {
		t.Fatalf("iterate: %v", err)
	}
	_, err = doc.AtPointer(pointer)
	if got := sj.CodeOf(err); got != code {
		t.Fatalf("at_pointer(%q) error = %v (code %v), want %v", pointer, err, got, code)
	}
}

func TestOnDemandJSONPointerDemoParity(t *testing.T) {
	cars := ` [
        { "make": "Toyota", "model": "Camry",  "year": 2018, "tire_pressure": [ 40.1, 39.9, 37.7, 40.4 ] },
        { "make": "Kia",    "model": "Soul",   "year": 2012, "tire_pressure": [ 30.1, 31.0, 28.6, 28.7 ] },
        { "make": "Toyota", "model": "Tercel", "year": 1999, "tire_pressure": [ 29.8, 30.0, 30.2, 30.5 ] }
        ] `
	doc, err := new(ondemand.Parser).Iterate([]byte(cars))
	if err != nil {
		t.Fatal(err)
	}
	val, err := doc.AtPointer("/0/tire_pressure/1")
	if err != nil {
		t.Fatal(err)
	}
	if x, err := val.Float64(); err != nil || x != 39.9 {
		t.Fatalf("value = %v, %v", x, err)
	}
}

func TestOnDemandJSONPointerRelativePathParity(t *testing.T) {
	cars := ` [
        { "make": "Toyota", "model": "Camry",  "year": 2018, "tire_pressure": [ 40.1, 39.9, 37.7, 40.4 ] },
        { "make": "Kia",    "model": "Soul",   "year": 2012, "tire_pressure": [ 30.1, 31.0, 28.6, 28.7 ] },
        { "make": "Toyota", "model": "Tercel", "year": 1999, "tire_pressure": [ 29.8, 30.0, 30.2, 30.5 ] }
        ] `
	doc, err := new(ondemand.Parser).Iterate([]byte(cars))
	if err != nil {
		t.Fatal(err)
	}
	arr, err := doc.Root().Array()
	if err != nil {
		t.Fatal(err)
	}
	want := []float64{39.9, 31, 30}
	i := 0
	for {
		car, ok, err := arr.Next()
		if err != nil {
			t.Fatal(err)
		}
		if !ok {
			break
		}
		val, err := car.AtPointer("/tire_pressure/1")
		if err != nil {
			t.Fatal(err)
		}
		got, err := val.Float64()
		if err != nil || got != want[i] {
			t.Fatalf("car %d = %v, %v; want %v", i, got, err, want[i])
		}
		i++
	}
	if i != len(want) {
		t.Fatalf("cars = %d, want %d", i, len(want))
	}
}

func TestOnDemandJSONPointerDocumentAsScalarParity(t *testing.T) {
	for _, json := range []string{" 1 ", " null ", ` "a" `, " true ", " false "} {
		doc, err := new(ondemand.Parser).Iterate([]byte(json))
		if err != nil {
			t.Fatal(err)
		}
		if scalar := doc.IsScalar(); !scalar {
			t.Fatalf("%q is not scalar", json)
		}
		if _, err := doc.AtPointer(""); sj.CodeOf(err) != sj.CodeScalarDocumentAsValue {
			t.Fatalf("%q at_pointer error = %v", json, err)
		}
	}
	for _, json := range []string{" {} ", " [] "} {
		doc, err := new(ondemand.Parser).Iterate([]byte(json))
		if err != nil {
			t.Fatal(err)
		}
		if scalar := doc.IsScalar(); scalar {
			t.Fatalf("%q is scalar", json)
		}
		if _, err := doc.AtPointer(""); err != nil {
			t.Fatalf("%q at_pointer: %v", json, err)
		}
	}
}

func TestOnDemandJSONPointerContainersParity(t *testing.T) {
	json := `[ 111, 2, 3, { "foo": { "a": [ 10, 20, 33 ] }}, { "foo2": { "a": [ 10, 20, 30 ] }}, 1001 ]`
	doc, err := new(ondemand.Parser).Iterate([]byte(json))
	if err != nil {
		t.Fatal(err)
	}
	arr, err := doc.Root().Array()
	if err != nil {
		t.Fatal(err)
	}
	val, err := arr.AtPointer("/3/foo/a/1")
	if err != nil {
		t.Fatal(err)
	}
	if x, err := val.Int64(); err != nil || x != 20 {
		t.Fatalf("array pointer = %d, %v", x, err)
	}

	doc, err = new(
		ondemand.Parser,
	).Iterate([]byte(`{ "c" :{ "foo": { "a": [ 10, 20, 30 ] }}, "d": { "foo2": { "a": [ 10, 20, 30 ] }} , "e": 120 }`))
	if err != nil {
		t.Fatal(err)
	}
	obj, err := doc.Root().Object()
	if err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct {
		pointer string
		want    int64
	}{{"/c/foo/a/1", 20}, {"/d/foo2/a/2", 30}, {"/e", 120}} {
		val, err := obj.AtPointer(tc.pointer)
		if err != nil {
			t.Fatalf("%s: %v", tc.pointer, err)
		}
		if x, err := val.Int64(); err != nil || x != tc.want {
			t.Fatalf("%s = %d, %v; want %d", tc.pointer, x, err, tc.want)
		}
	}
}

func TestOnDemandJSONPointerBrokenInputsParity(t *testing.T) {
	invalidEscapeKey := ` {"hello": [0,1,2,3], "te\est": "foo", "bool": true, "num":1234, "success":"yes"} `
	invalidEscapeValue := ` {"hello": [0,1,2,3], "test": "fo\eo", "bool": true, "num":1234, "success":"yes"} `
	invalidEscapeValueAtPointer := ` {"hello": [0,1,2,3], "test": "foo", "bool": true, "num":1234, "success":"y\es"} `
	unclosedObject := ` {"test": "foo", "bool": true, "num":1234, "success":"yes" `
	missingBracketBefore := ` {"hello": [0,1,2,3, "test": "foo", "bool": true, "num":1234, "success":"yes"} `
	missingBracketAfter := ` {"test": "foo", "bool": true, "num":1234, "success":"yes", "hello":[0,1,2,3} `
	const pointer = "/success"

	for _, tc := range []struct {
		name string
		json string
		code sj.Code
	}{
		{"invalid_escape_key", invalidEscapeKey, 0},
		{"invalid_escape_value", invalidEscapeValue, 0},
		{"invalid_escape_value_at_jp", invalidEscapeValueAtPointer, sj.CodeString},
		{"unclosed_object", unclosedObject, sj.CodeIncompleteArrayOrObject},
		{"missing_bracket_before", missingBracketBefore, sj.CodeTape},
		{"missing_bracket_after", missingBracketAfter, 0},
	} {
		t.Run(tc.name, func(t *testing.T) {
			doc, err := new(ondemand.Parser).Iterate([]byte(tc.json))
			if err != nil {
				t.Fatalf("iterate: %v", err)
			}
			_, err = doc.AtPointer(pointer)
			if tc.code == 0 {
				if err != nil {
					t.Fatalf("at_pointer: %v", err)
				}
			} else if got := sj.CodeOf(err); got != tc.code {
				t.Fatalf("at_pointer error = %v (code %v), want %v", err, got, tc.code)
			}
		})
	}
}

func TestOnDemandJSONPointerInvalidationParity(t *testing.T) {
	cars := ` [
        { "make": "Toyota", "model": "Camry",  "year": 2018, "tire_pressure": [ 40.1, 39.9, 37.7, 40.4 ] },
        { "make": "Kia",    "model": "Soul",   "year": 2012, "tire_pressure": [ 30.1, 31.0, 28.6, 28.7 ] },
        { "make": "Toyota", "model": "Tercel", "year": 1999, "tire_pressure": [ 29.8, 30.0, 30.2, 30.5 ] }
        ] `
	doc, err := new(ondemand.Parser).Iterate([]byte(cars))
	if err != nil {
		t.Fatal(err)
	}
	var makes []string
	for i := range 3 {
		// Each successive at_pointer call invalidates earlier values.
		objField, err := doc.AtPointer("/" + strconv.Itoa(i))
		if err != nil {
			t.Fatal(err)
		}
		obj, err := objField.Object()
		if err != nil {
			t.Fatal(err)
		}
		makeField, err := obj.FindField("make")
		if err != nil {
			t.Fatal(err)
		}
		makeValue, err := makeField.String()
		if err != nil {
			t.Fatal(err)
		}
		makes = append(makes, makeValue)
		if _, err := obj.FindField("model"); err != nil {
			t.Fatal(err)
		}
		if _, err := obj.FindField("year"); err != nil {
			t.Fatal(err)
		}
		tpField, err := obj.FindField("tire_pressure")
		if err != nil {
			t.Fatal(err)
		}
		values, err := tpField.Array()
		if err != nil {
			t.Fatal(err)
		}
		for {
			v, ok, err := values.Next()
			if err != nil {
				t.Fatal(err)
			}
			if !ok {
				break
			}
			if _, err := v.Float64(); err != nil {
				t.Fatal(err)
			}
		}
	}
	want := []string{"Toyota", "Kia", "Toyota"}
	for i := range want {
		if makes[i] != want[i] {
			t.Fatalf("makes[%d] = %q, want %q", i, makes[i], want[i])
		}
	}
}

func TestOnDemandJSONPointerEmptyOnContainersParity(t *testing.T) {
	json := `{"a":[1,2],"b":{"c":3}}`
	doc, err := new(ondemand.Parser).Iterate([]byte(json))
	if err != nil {
		t.Fatal(err)
	}
	obj, err := doc.Root().Object()
	if err != nil {
		t.Fatal(err)
	}
	if _, err := obj.AtPointer(""); sj.CodeOf(err) != sj.CodeInvalidJSONPointer {
		t.Fatalf("object empty pointer error = %v", err)
	}

	doc, err = new(ondemand.Parser).Iterate([]byte(json))
	if err != nil {
		t.Fatal(err)
	}
	aField, err := doc.FindField("a")
	if err != nil {
		t.Fatal(err)
	}
	arr, err := aField.Array()
	if err != nil {
		t.Fatal(err)
	}
	if _, err := arr.AtPointer(""); sj.CodeOf(err) != sj.CodeInvalidJSONPointer {
		t.Fatalf("array empty pointer error = %v", err)
	}

	// On a value, the empty pointer refers to the value itself (RFC 6901).
	doc, err = new(ondemand.Parser).Iterate([]byte(json))
	if err != nil {
		t.Fatal(err)
	}
	bField, err := doc.FindField("b")
	if err != nil {
		t.Fatal(err)
	}
	val, err := bField.AtPointer("")
	if err != nil {
		t.Fatal(err)
	}
	raw, err := val.RawJSON()
	if err != nil || string(raw) != `{"c":3}` {
		t.Fatalf("raw = %q, %v", raw, err)
	}
}

func TestOnDemandJSONPointerUnescapeParity(t *testing.T) {
	doc, err := new(ondemand.Parser).Iterate([]byte(`{"~1":1,"/":2,"~":3}`))
	if err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct {
		pointer string
		want    int64
	}{
		{"/~01", 1}, {"/~1", 2}, {"/~0", 3},
	} {
		val, err := doc.AtPointer(tc.pointer)
		if err != nil {
			t.Fatalf("%s: %v", tc.pointer, err)
		}
		if x, err := val.Int64(); err != nil || x != tc.want {
			t.Fatalf("%s = %d, %v", tc.pointer, x, err)
		}
	}
	for _, pointer := range []string{"/~", "/~2"} {
		if _, err := doc.AtPointer(pointer); sj.CodeOf(err) != sj.CodeInvalidJSONPointer {
			t.Fatalf("%s error = %v", pointer, err)
		}
	}
}

func TestOnDemandJSONPointerIssue2154Parity(t *testing.T) {
	json := `{
            "obj": {
                "s": "42",
                "n": 42,
                "f": 4.2
            }
        }`
	doc, err := new(ondemand.Parser).Iterate([]byte(json))
	if err != nil {
		t.Fatal(err)
	}
	val, err := doc.AtPointer("/obj/s")
	if err != nil {
		t.Fatal(err)
	}
	if s, err := val.String(); err != nil || s != "42" {
		t.Fatalf("s = %q, %v", s, err)
	}
	doc, err = new(ondemand.Parser).Iterate([]byte(json))
	if err != nil {
		t.Fatal(err)
	}
	val, err = doc.AtPointer("/obj/n")
	if err != nil {
		t.Fatal(err)
	}
	if n, err := val.Int64(); err != nil || n != 42 {
		t.Fatalf("n = %d, %v", n, err)
	}
	for _, tc := range []struct {
		pointer string
		code    sj.Code
	}{
		{"/obj/X/42", sj.CodeNoSuchField},
		{"/obj/s/42", sj.CodeNoSuchField},
		{"/obj/n/42", sj.CodeNoSuchField},
		{"/obj/f/4.2", sj.CodeNoSuchField},
		{"/obj/f/4~", sj.CodeInvalidJSONPointer},
		{"/obj/f/~", sj.CodeInvalidJSONPointer},
		{"/obj/f/~2", sj.CodeInvalidJSONPointer},
		{"/obj/f/~1", sj.CodeNoSuchField},
	} {
		doc, err := new(ondemand.Parser).Iterate([]byte(json))
		if err != nil {
			t.Fatal(err)
		}
		if _, err := doc.AtPointer(tc.pointer); sj.CodeOf(err) != tc.code {
			t.Fatalf("%s error = %v, want %v", tc.pointer, err, tc.code)
		}
	}
}

func TestOnDemandJSONPointerRFCParity(t *testing.T) {
	success := []struct {
		pointer string
		want    string
	}{
		{"/foo", `["bar", "baz"]`},
		{"/foo/0", `"bar"`},
		{"/", `0`},
		{"/a~1b", `1`},
		{"/c%d", `2`},
		{"/e^f", `3`},
		{"/g|h", `4`},
		{`/i\\j`, `5`},
		{`/k\"l`, `6`},
		{"/ ", `7`},
		{"/m~0n", `8`},
		{"", `{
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
    }`},
	}
	for _, tc := range success {
		pointerSuccess(t, pointerRFCJSON, tc.pointer, tc.want)
	}

	failure := []struct {
		pointer string
		code    sj.Code
	}{
		{"/foo/2", sj.CodeIndexOutOfBounds},
		{"/a~2b", sj.CodeInvalidJSONPointer},
	}
	for _, tc := range failure {
		pointerFailure(t, pointerRFCJSON, tc.pointer, tc.code)
	}
}

func TestOnDemandJSONPointerTestJSONParity(t *testing.T) {
	success := []struct {
		pointer string
		want    string
	}{
		{"", `{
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
    }`},
		{`/~1~001abc`, `[
        0,
        {
            "\\\" 0": [
            "value0",
            "value1"
            ]
        }
        ]`},
		{`/~1~001abc/1`, `{
            "\\\" 0": [
            "value0",
            "value1"
            ]
        }`},
		{`/~1~001abc/1/\\\" 0`, `[
            "value0",
            "value1"
            ]`},
		{`/~1~001abc/1/\\\" 0/0`, `"value0"`},
		{`/~1~001abc/1/\\\" 0/1`, `"value1"`},
		{"/arr", `[]`},
		{"/0", `"0 ok"`},
		{"/01", `"01 ok"`},
	}
	for _, tc := range success {
		pointerSuccess(t, pointerTestJSON, tc.pointer, tc.want)
	}

	failure := []struct {
		pointer string
		code    sj.Code
	}{
		{`/~1~001abc/1/\\\" 0/2`, sj.CodeIndexOutOfBounds},
		{"/arr/0", sj.CodeIndexOutOfBounds},
		{"~1~001abc", sj.CodeInvalidJSONPointer},
		{"/~01abc", sj.CodeNoSuchField},
		{"/~1~001abc/01", sj.CodeInvalidJSONPointer},
		{"/~1~001abc/", sj.CodeInvalidJSONPointer},
		{"/~1~001abc/18446744073709551616", sj.CodeIndexOutOfBounds},
		{"/~1~001abc/-", sj.CodeIndexOutOfBounds},
	}
	for _, tc := range failure {
		pointerFailure(t, pointerTestJSON, tc.pointer, tc.code)
	}
}
