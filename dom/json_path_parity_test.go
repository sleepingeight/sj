package dom_test

import (
	"strings"
	"testing"

	"github.com/sleepingeight/sj"
	"github.com/sleepingeight/sj/dom"
)

// This file mirrors tests/dom/json_path_tests.cpp. C++ returns a vector of
// elements from at_path_with_wildcard; the Go API exposes the same walk as
// ForEachAtPathWithWildcard, so each ported case collects the callback values.

func wildcardValues(t *testing.T, el dom.Element, path string) []dom.Element {
	t.Helper()
	var values []dom.Element
	err := el.ForEachAtPathWithWildcard(path, func(v dom.Element) error {
		values = append(values, v)
		return nil
	})
	if err != nil {
		t.Fatalf("ForEachAtPathWithWildcard(%q): %v", path, err)
	}
	return values
}

func checkPathCode(t *testing.T, el dom.Element, path string, want sj.Code) {
	t.Helper()
	_, err := el.AtPath(path)
	if err == nil {
		t.Fatalf("AtPath(%q) succeeded, want %v", path, want)
	}
	if got := sj.CodeOf(err); got != want {
		t.Fatalf("AtPath(%q) error = %v, want code %v", path, err, want)
	}
}

func checkWildcardCode(t *testing.T, el dom.Element, path string, want sj.Code) {
	t.Helper()
	err := el.ForEachAtPathWithWildcard(path, func(dom.Element) error { return nil })
	if err == nil {
		t.Fatalf("ForEachAtPathWithWildcard(%q) succeeded, want %v", path, want)
	}
	if got := sj.CodeOf(err); got != want {
		t.Fatalf("ForEachAtPathWithWildcard(%q) error = %v, want code %v", path, err, want)
	}
}

func TestDOMPathCheckSuccessParity(t *testing.T) {
	const testJSON = `{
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
	const testRFCJSON = `{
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
	parse := func(s string) dom.Element {
		var p dom.Parser
		el, err := p.Parse([]byte(s))
		if err != nil {
			t.Fatal(err)
		}
		return el
	}
	rfc := parse(testRFCJSON)
	doc := parse(testJSON)
	cases := []struct {
		root dom.Element
		path string
		want string
	}{
		{parse(`{"answer":42}`), "$", `{"answer":42}`},
		{parse(`[1,2]`), "$", `[1,2]`},
		{parse(`42`), "$", `42`},
		{parse(`true`), "$", `true`},
		{parse(`null`), "$", `null`},
		{rfc, "$.foo", `["bar","baz"]`},
		{rfc, "$.foo[0]", `"bar"`},
		{rfc, "$.", `0`},
		{rfc, "$.a/b", `1`},
		{rfc, "$.c%d", `2`},
		{rfc, "$.e^f", `3`},
		{rfc, "$.g|h", `4`},
		{rfc, `$.i\j`, `5`},
		{rfc, `$.k"l`, `6`},
		{rfc, "$. ", `7`},
		{rfc, "$.m~n", `8`},
		{doc, "$./~01abc", `[0,{"\\\" 0":["value0","value1"]}]`},
		{doc, "$./~01abc[1]", `{"\\\" 0":["value0","value1"]}`},
		{doc, `$./~01abc[1].\" 0`, `["value0","value1"]`},
		{doc, "$.arr", `[]`},
	}
	for _, tc := range cases {
		got, err := tc.root.AtPath(tc.path)
		if err != nil {
			t.Errorf("AtPath(%q): %v", tc.path, err)
			continue
		}
		if s := compactJSON(t, got); s != tc.want {
			t.Errorf("AtPath(%q) = %s, want %s", tc.path, s, tc.want)
		}
	}
}

func TestDOMPathCheckFailureParity(t *testing.T) {
	const testJSON = `{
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
	var p dom.Parser
	root, err := p.Parse([]byte(testJSON))
	if err != nil {
		t.Fatal(err)
	}
	failures := []struct {
		path string
		want sj.Code
	}{
		{`$./~01abc[1].\\" 0[2]`, sj.CodeNoSuchField},
		{"$.arr[0]", sj.CodeIndexOutOfBounds},
		{"/~01abc", sj.CodeInvalidJSONPointer},
		{".~1abc", sj.CodeNoSuchField},
		{"./~01abc.01", sj.CodeInvalidJSONPointer},
		{"./~01abc.", sj.CodeInvalidJSONPointer},
		{"./~01abc.-", sj.CodeIndexOutOfBounds},
	}
	for _, tc := range failures {
		checkPathCode(t, root, tc.path, tc.want)
	}
}

func TestDOMPathCheckDemoRelativeParity(t *testing.T) {
	const carsJSON = `[
        { "make": "Toyota", "model": "Camry",  "year": 2018, "tire_pressure": [ 40.1,` +
		` 39.9, 37.7, 40.4 ] },
        { "make": "Kia",    "model": "Soul",   "year": 2012, "tire_pressure": [ 30.1,` +
		` 31.0, 28.6, 28.7 ] },
        { "make": "Toyota", "model": "Tercel", "year": 1999, "tire_pressure": [ 29.8,` +
		` 30.0, 30.2, 30.5 ] }
        ]`
	var p dom.Parser
	cars, err := p.Parse([]byte(carsJSON))
	if err != nil {
		t.Fatal(err)
	}
	arr, err := cars.Array()
	if err != nil {
		t.Fatal(err)
	}
	var measured []float64
	for _, car := range arr.Elements() {
		x, err := car.AtPath(".tire_pressure[1]")
		if err != nil {
			t.Fatal(err)
		}
		measured = append(measured, x.MustFloat64())
	}
	want := []float64{39.9, 31, 30}
	for i := range want {
		if measured[i] != want[i] {
			t.Fatalf("measured %v, want %v", measured, want)
		}
	}
}

func TestDOMPathCheckManyPathsParity(t *testing.T) {
	const carsJSON = `[
        { "make": "Toyota", "model": "Camry",  "year": 2018, "tire_pressure": [ 40.1,` +
		` 39.9, 37.7, 40.4 ] },
        { "make": "Kia",    "model": "Soul",   "year": 2012, "tire_pressure": [ 30.1,` +
		` 31.0, 28.6, 28.7 ] },
        { "make": "Toyota", "model": "Tercel", "year": 1999, "tire_pressure": [ 29.8,` +
		` 30.0, 30.2, 30.5 ] }
        ]`
	var p dom.Parser
	cars, err := p.Parse([]byte(carsJSON))
	if err != nil {
		t.Fatal(err)
	}
	var measured []float64
	for i := range 3 {
		path := "$[" + string(rune('0'+i)) + "].tire_pressure[1]"
		x, err := cars.AtPath(path)
		if err != nil {
			t.Fatalf("AtPath(%q): %v", path, err)
		}
		measured = append(measured, x.MustFloat64())
	}
	want := []float64{39.9, 31, 30}
	for i := range want {
		if measured[i] != want[i] {
			t.Fatalf("measured %v, want %v", measured, want)
		}
	}

	object, err := p.Parse([]byte(`{ "dog" : [1,2,3], "cat" : [5, 6, 7], "potato" : [1234]}`))
	if err != nil {
		t.Fatal(err)
	}
	obj, err := object.Object()
	if err != nil {
		t.Fatal(err)
	}
	if x, err := obj.AtPath("$.dog[1]"); err != nil || x.MustInt64() != 2 {
		t.Fatalf("$.dog[1] = %v, %v", x, err)
	}
	if x, err := obj.AtPath("$.potato[0]"); err != nil || x.MustInt64() != 1234 {
		t.Fatalf("$.potato[0] = %v, %v", x, err)
	}

	nested, err := p.Parse([]byte(
		`{ "c" :{ "foo": { "a": [ 10, 20, 30 ] }}, ` +
			`"d": { "foo2": { "a": [ 10, 20, 30 ] }} , "e": 120 }`,
	))
	if err != nil {
		t.Fatal(err)
	}
	nestedObj, err := nested.Object()
	if err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct {
		path string
		want int64
	}{
		{"$.c.foo.a[1]", 20},
		{"$.d.foo2.a.2", 30},
		{"$.e", 120},
	} {
		x, err := nestedObj.AtPath(tc.path)
		if err != nil || x.MustInt64() != tc.want {
			t.Fatalf("AtPath(%q) = %v, %v; want %d", tc.path, x, err, tc.want)
		}
	}

	arrayDoc, err := p.Parse([]byte(
		`[ 111, 2, 3, { "foo": { "a": [ 10, 20, 33 ] }}, ` +
			`{ "foo2": { "a": [ 10, 20, 30 ] }}, 1001 ]`,
	))
	if err != nil {
		t.Fatal(err)
	}
	array, err := arrayDoc.Array()
	if err != nil {
		t.Fatal(err)
	}
	if x, err := array.AtPath("$[3].foo.a[1]"); err != nil || x.MustInt64() != 20 {
		t.Fatalf("$[3].foo.a[1] = %v, %v", x, err)
	}
}

func TestDOMPathCheckInvalidationParity(t *testing.T) {
	const carsJSON = `[
        { "make": "Toyota", "model": "Camry",  "year": 2018, "tire_pressure": [ 40.1,` +
		` 39.9, 37.7, 40.4 ] },
        { "make": "Kia",    "model": "Soul",   "year": 2012, "tire_pressure": [ 30.1,` +
		` 31.0, 28.6, 28.7 ] },
        { "make": "Toyota", "model": "Tercel", "year": 1999, "tire_pressure": [ 29.8,` +
		` 30.0, 30.2, 30.5 ] }
        ]`
	var p dom.Parser
	cars, err := p.Parse([]byte(carsJSON))
	if err != nil {
		t.Fatal(err)
	}
	type carContent struct {
		make, model string
		year        uint64
		tires       []float64
	}
	var content []carContent
	for i := range 3 {
		objEl, err := cars.AtPath("$[" + string(rune('0'+i)) + "]")
		if err != nil {
			t.Fatal(err)
		}
		obj, err := objEl.Object()
		if err != nil {
			t.Fatal(err)
		}
		makeEl, _ := obj.Get("make")
		makeStr, _ := makeEl.String()
		modelEl, _ := obj.Get("model")
		modelStr, _ := modelEl.String()
		yearEl, _ := obj.Get("year")
		year, _ := yearEl.Uint64()
		tiresEl, _ := obj.Get("tire_pressure")
		tireArray, err := tiresEl.Array()
		if err != nil {
			t.Fatal(err)
		}
		var values []float64
		for _, x := range tireArray.Elements() {
			values = append(values, x.MustFloat64())
		}
		content = append(content, carContent{makeStr, modelStr, year, values})
	}
	expected := []string{"Toyota", "Kia", "Toyota"}
	for i, c := range content {
		if c.make != expected[i] {
			t.Fatalf("car %d make = %q, want %q", i, c.make, expected[i])
		}
	}
	if content[0].model != "Camry" || content[0].year != 2018 || len(content[0].tires) != 4 {
		t.Fatalf("first car = %+v", content[0])
	}
}

func TestDOMPathCheckWildcardValuesParity(t *testing.T) {
	const jsonString = `
  {
    "firstName": "John",
    "lastName" : "doe",
    "age"      : 26,
    "address"  : {
      "streetAddress": "naist street",
      "city"         : "Nara",
      "postalCode"   : "630-0192"
    },
    "phoneNumbers": [
      {
        "type"  : "iPhone",
        "numbers": [
          "0123-4567-8888",
          "0123-4567-8788",
          "0123-4567-8887"
        ]
      },
      {
        "type"  : "home",
        "numbers": [
          "0123-4567-8910",
          "0123-4267-8910",
          "0103-4567-8910"
        ]
      },
      { },
      {
        "type": "office",
        "numbers": [ ]
      }
    ],
    "empty_object": { },
    "empty_array": [ ]
  }`
	var p dom.Parser
	root, err := p.Parse([]byte(jsonString))
	if err != nil {
		t.Fatal(err)
	}

	values := wildcardValues(t, root, "$")
	if len(values) != 1 || !values[0].IsObject() {
		t.Fatalf("$ = %d values", len(values))
	}
	var scalarParser dom.Parser
	scalar, err := scalarParser.Parse([]byte("42"))
	if err != nil {
		t.Fatal(err)
	}
	scalarValues := wildcardValues(t, scalar, "$")
	if len(scalarValues) != 1 || scalarValues[0].MustUint64() != 42 {
		t.Fatalf("scalar $ = %v", scalarValues)
	}
	for _, bad := range []string{"1", "2", "a", "$2", "$a"} {
		checkWildcardCode(t, root, bad, sj.CodeInvalidJSONPointer)
	}

	values = wildcardValues(t, root, "$.*")
	if len(values) != 7 {
		t.Fatalf("$.* yielded %d values, want 7", len(values))
	}
	if s, _ := values[0].String(); s != "John" {
		t.Fatalf("$.*[0] = %q", s)
	}
	if s, _ := values[1].String(); s != "doe" {
		t.Fatalf("$.*[1] = %q", s)
	}
	if n, _ := values[2].Uint64(); n != 26 {
		t.Fatalf("$.*[2] = %d", n)
	}
	address, err := values[3].Object()
	if err != nil {
		t.Fatal(err)
	}
	if el, _ := address.Get("streetAddress"); el != (dom.Element{}) {
		if s, _ := el.String(); s != "naist street" {
			t.Fatalf("streetAddress = %q", s)
		}
	}
	if el, _ := address.Get("city"); el != (dom.Element{}) {
		if s, _ := el.String(); s != "Nara" {
			t.Fatalf("city = %q", s)
		}
	}

	values = wildcardValues(t, root, "$[*]")
	if len(values) != 7 {
		t.Fatalf("$[*] yielded %d values, want 7", len(values))
	}

	values = wildcardValues(t, root, "$.address.*")
	expected := []string{"naist street", "Nara", "630-0192"}
	if len(values) != len(expected) {
		t.Fatalf("$.address.* yielded %d values", len(values))
	}
	for i := range expected {
		if s, _ := values[i].String(); s != expected[i] {
			t.Fatalf("$.address.*[%d] = %q, want %q", i, s, expected[i])
		}
	}

	values = wildcardValues(t, root, "$.*.streetAddress")
	if len(values) != 1 {
		t.Fatalf("$.*.streetAddress yielded %d values", len(values))
	}
	if s, _ := values[0].String(); s != "naist street" {
		t.Fatalf("$.*.streetAddress = %q", s)
	}

	values = wildcardValues(t, root, "$.phoneNumbers[*].numbers[*]")
	expectedNumbers := []string{
		"0123-4567-8888",
		"0123-4567-8788",
		"0123-4567-8887",
		"0123-4567-8910",
		"0123-4267-8910",
		"0103-4567-8910",
	}
	if len(values) != len(expectedNumbers) {
		t.Fatalf("numbers wildcard yielded %d values", len(values))
	}
	for i := range expectedNumbers {
		if s, _ := values[i].String(); s != expectedNumbers[i] {
			t.Fatalf("numbers[%d] = %q, want %q", i, s, expectedNumbers[i])
		}
	}

	values = wildcardValues(t, root, "$.phoneNumbers[*].numbers[1]")
	if len(values) != 2 {
		t.Fatalf("numbers[1] wildcard yielded %d values", len(values))
	}
	if s, _ := values[0].String(); s != expectedNumbers[1] {
		t.Fatalf("numbers[1][0] = %q", s)
	}
	if s, _ := values[1].String(); s != expectedNumbers[4] {
		t.Fatalf("numbers[1][1] = %q", s)
	}

	for _, empty := range []string{
		"$.empty_object.*", "$.empty_array.*", "$.phoneNumbers.*.numbers[3]",
	} {
		if values := wildcardValues(t, root, empty); len(values) != 0 {
			t.Fatalf("%s yielded %d values, want 0", empty, len(values))
		}
	}
}

func TestDOMPathCheckUnterminatedBracketQuoteParity(t *testing.T) {
	var p dom.Parser
	doc, err := p.Parse([]byte(`{"a": [1, 2, 3], "address": {"city": "Nara"}, "ok": 1}`))
	if err != nil {
		t.Fatal(err)
	}
	malformed := []string{
		`$["a*)`, `$['a*)`, `$["a"*)`, `$['a'*)`, `$["unterminated*)`,
		`$['unterminated*)`, `$["*)`, `$['*)`, `$["a"*)`, `$["a"]["b*)`,
		`$["a"]['b*)`,
	}
	for _, path := range malformed {
		checkWildcardCode(t, doc, path, sj.CodeInvalidJSONPointer)
	}
	if values := wildcardValues(t, doc, `$["ok"].*`); len(values) != 0 {
		t.Fatalf(`$["ok"].* yielded %d values`, len(values))
	}
	for _, path := range []string{`$["address"].*`, `$['address'].*`} {
		values := wildcardValues(t, doc, path)
		if len(values) != 1 {
			t.Fatalf("%s yielded %d values", path, len(values))
		}
		if s, _ := values[0].String(); s != "Nara" {
			t.Fatalf("%s = %q", path, s)
		}
	}
	for _, path := range []string{`$["a"`, `$['a'`} {
		checkPathCode(t, doc, path, sj.CodeInvalidJSONPointer)
	}
	if v, err := doc.AtPath("$.ok"); err != nil || v.MustInt64() != 1 {
		t.Fatalf("$.ok = %v, %v", v, err)
	}
}

func TestDOMPathCheckWildcardEscapedKeysParity(t *testing.T) {
	var p dom.Parser
	doc, err := p.Parse([]byte(`{"a":{"b":{"nested":1}},"a/b":{"x":2},"m~n":{"y":3}}`))
	if err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct {
		path string
		want int64
	}{
		{"$.a/b.*", 2},
		{`$['a/b'].*`, 2},
		{"$.m~n.*", 3},
	} {
		values := wildcardValues(t, doc, tc.path)
		if len(values) != 1 {
			t.Fatalf("%s yielded %d values", tc.path, len(values))
		}
		if v, err := values[0].Int64(); err != nil || v != tc.want {
			t.Fatalf("%s = %d, %v; want %d", tc.path, v, err, tc.want)
		}
	}
}

func TestDOMPathCheckQuotedKeyAfterWildcardParity(t *testing.T) {
	var p dom.Parser
	doc, err := p.Parse([]byte(`{"d":[{"b":1},{"b":2}],"a":{"b/c":{"e":3}}}`))
	if err != nil {
		t.Fatal(err)
	}
	for _, path := range []string{"$.d[*]['b']", `$.d[*]["b"]`, "$[*][*]['b']"} {
		values := wildcardValues(t, doc, path)
		if len(values) != 2 {
			t.Fatalf("%s yielded %d values", path, len(values))
		}
		if v, _ := values[0].Int64(); v != 1 {
			t.Fatalf("%s[0] = %d", path, v)
		}
		if v, _ := values[1].Int64(); v != 2 {
			t.Fatalf("%s[1] = %d", path, v)
		}
	}
	for _, path := range []string{"$['a']['b/c'].e", "$.a['b/c']['e']", `$["a"].b/c["e"]`} {
		values := wildcardValues(t, doc, path)
		if len(values) != 1 {
			t.Fatalf("%s yielded %d values", path, len(values))
		}
		if v, _ := values[0].Int64(); v != 3 {
			t.Fatalf("%s = %d", path, v)
		}
	}
	checkWildcardCode(t, doc, "$['a']['x']", sj.CodeNoSuchField)
}

func TestDOMPathCheckQuotedKeyInAtPathParity(t *testing.T) {
	var p dom.Parser
	doc, err := p.Parse([]byte(`{"a":{"b":1,"c/d":2,"e~f":3},"'a'":{"'b'":9}}`))
	if err != nil {
		t.Fatal(err)
	}
	for _, path := range []string{
		"$['a']['b']", `$["a"]["b"]`, "$.a['b']", "$['a'].b", `$["a"].b`,
	} {
		v, err := doc.AtPath(path)
		if err != nil {
			t.Fatalf("AtPath(%q): %v", path, err)
		}
		if n, _ := v.Int64(); n != 1 {
			t.Fatalf("AtPath(%q) = %d", path, n)
		}
	}
	if v, err := doc.AtPath("$['a']['c/d']"); err != nil || v.MustInt64() != 2 {
		t.Fatalf("c/d = %v, %v", v, err)
	}
	if v, err := doc.AtPath("$['a']['e~f']"); err != nil || v.MustInt64() != 3 {
		t.Fatalf("e~f = %v, %v", v, err)
	}
	if v, err := doc.AtPath("$['a']"); err != nil || !v.IsObject() {
		t.Fatalf("$['a'] = %v, %v", v, err)
	}
	if v, err := doc.AtPath(`$["'a'"]["'b'"]`); err != nil || v.MustInt64() != 9 {
		t.Fatalf("quoted a = %v, %v", v, err)
	}
	checkPathCode(t, doc, "$['a']['x']", sj.CodeNoSuchField)
	for _, path := range []string{"$['a']['b", "$['a'", "$['a'x]"} {
		checkPathCode(t, doc, path, sj.CodeInvalidJSONPointer)
	}
	if v, err := doc.AtPath("$[a][b]"); err != nil || v.MustInt64() != 1 {
		t.Fatalf("$[a][b] = %v, %v", v, err)
	}
}

func TestDOMPathCheckStarInFinalSegmentParity(t *testing.T) {
	var p dom.Parser
	doc, err := p.Parse([]byte(`{"a":{"b*":{"c":7}},"foo*":9,"d":[{"b*":2},{"b*":3},{"x":4}]}`))
	if err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct {
		path string
		want int64
	}{
		{"$.a.b*.c", 7},
		{"$.foo*", 9},
	} {
		v, err := doc.AtPath(tc.path)
		if err != nil || v.MustInt64() != tc.want {
			t.Fatalf("AtPath(%q) = %v, %v; want %d", tc.path, v, err, tc.want)
		}
	}
	for _, tc := range []struct {
		path string
		want []int64
	}{
		{"$.a.b*", []int64{7}},
		{"$.a['b*']", []int64{7}},
		{"$.a.b*.c", []int64{7}},
		{"$.foo*", []int64{9}},
		{"$.d[*]['b*']", []int64{2, 3}},
	} {
		values := wildcardValues(t, doc, tc.path)
		if len(values) != len(tc.want) {
			t.Fatalf("%s yielded %d values, want %d", tc.path, len(values), len(tc.want))
		}
		for i, v := range values {
			got := v
			if tc.path == "$.a.b*" || tc.path == "$.a['b*']" {
				got, _ = v.AtPath("$.c")
			}
			if n, err := got.Int64(); err != nil || n != tc.want[i] {
				t.Fatalf("%s[%d] = %d, %v; want %d", tc.path, i, n, err, tc.want[i])
			}
		}
	}
	for _, path := range []string{"$['*']", "$.*"} {
		if values := wildcardValues(t, doc, path); len(values) != 3 {
			t.Fatalf("%s yielded %d values, want 3", path, len(values))
		}
	}
	if values := wildcardValues(t, doc, "$.missing*"); len(values) != 0 {
		t.Fatalf("$.missing* yielded %d values", len(values))
	}
	for _, path := range []string{"$.d[*]['b*'][", `$.d[*]['b`} {
		checkWildcardCode(t, doc, path, sj.CodeInvalidJSONPointer)
	}
}

func TestDOMPathCheckMalformedAfterWildcardParity(t *testing.T) {
	malformed := []string{
		`$.a[*]['b`,
		`$.a[*][1`,
		`$.a[*].b[`,
		`$.a[*]b`,
		`$.*.b[0`,
		`$.a[*][*`,
		`$[*]x`,
	}
	var p dom.Parser
	for _, source := range []string{`{"a":[{"b":[1]},{"b":[2]}]}`, `[[{"b":[1]}]]`, `[]`, `5`} {
		doc, err := p.Parse([]byte(source))
		if err != nil {
			t.Fatal(err)
		}
		for _, path := range malformed {
			checkWildcardCode(t, doc, path, sj.CodeInvalidJSONPointer)
		}
	}
	doc, err := p.Parse([]byte(`{"a":[{"b":1},{"b":2}]}`))
	if err != nil {
		t.Fatal(err)
	}
	values := wildcardValues(t, doc, "$.a[*][b]")
	if len(values) != 2 {
		t.Fatalf("$.a[*][b] yielded %d values", len(values))
	}
}

func TestDOMPathCheckMalformedDeterministicFuzzParity(t *testing.T) {
	var p dom.Parser
	doc, err := p.Parse([]byte(`{"a":{"b":[1,2,3]},"x":1,"*":true}`))
	if err != nil {
		t.Fatal(err)
	}
	seeds := []string{
		`$["a*`, `$['a*`, `$["a"][*]`, `$['a'][*]`, `$[*]["b*`, `$[*]['b*`,
		`$["a"]["b*`, `$["*"`, `$["*"]*`, `$[*].*`, `$["a"*].*`, `$.a["b*`,
		`$["`, `$['`, `$["]`, `$[']`, `$[""]`, `$['']`, `$["a]`, `$['a]`,
	}
	for _, seed := range seeds {
		for length := 1; length <= len(seed); length++ {
			// Must return an error or an empty success, never panic.
			_ = doc.ForEachAtPathWithWildcard(seed[:length], func(dom.Element) error { return nil })
		}
	}
	if values := wildcardValues(t, doc, "$.*"); len(values) < 1 {
		t.Fatal("$.* yielded no values")
	}
	if values := wildcardValues(t, doc, `$["a"].*`); len(values) < 1 {
		t.Fatal(`$["a"].* yielded no values`)
	}
}

func TestDOMPathCheckErrorPropagationParity(t *testing.T) {
	var p dom.Parser
	doc, err := p.Parse([]byte(`{"array": [1], "object": {"key": 2}}`))
	if err != nil {
		t.Fatal(err)
	}
	arrayEl, err := doc.Get("array")
	if err != nil {
		t.Fatal(err)
	}
	objectEl, err := doc.Get("object")
	if err != nil {
		t.Fatal(err)
	}
	array, err := arrayEl.Array()
	if err != nil {
		t.Fatal(err)
	}
	object, err := objectEl.Object()
	if err != nil {
		t.Fatal(err)
	}
	// C++ chains at_path() on failed results and checks that the original
	// error wins. Go returns the error at the failing call, so each step is
	// checked separately.
	if _, err := doc.Get("missing"); sj.CodeOf(err) != sj.CodeNoSuchField {
		t.Fatalf("missing lookup error = %v", err)
	}
	if _, err := arrayEl.AtPath("$.key"); sj.CodeOf(err) != sj.CodeIncorrectType {
		t.Fatalf("array element AtPath($.key) error = %v", err)
	}
	for _, path := range []string{"invalid", "$["} {
		if _, err := arrayEl.AtPath(path); sj.CodeOf(err) != sj.CodeInvalidJSONPointer {
			t.Fatalf("array element AtPath(%q) error = %v", path, err)
		}
		if _, err := objectEl.AtPath(path); sj.CodeOf(err) != sj.CodeInvalidJSONPointer {
			t.Fatalf("object element AtPath(%q) error = %v", path, err)
		}
	}
	if _, err := objectEl.AtPath("$[0]"); sj.CodeOf(err) != sj.CodeIncorrectType {
		t.Fatalf("object element AtPath($[0]) error = %v", err)
	}
	if _, err := array.At(1); sj.CodeOf(err) != sj.CodeIndexOutOfBounds {
		t.Fatalf("array at 1 error = %v", err)
	}
	if _, err := doc.AtPath("invalid"); sj.CodeOf(err) != sj.CodeInvalidJSONPointer {
		t.Fatalf("invalid path error = %v", err)
	}
	if _, err := array.AtPath("invalid"); sj.CodeOf(err) != sj.CodeInvalidJSONPointer {
		t.Fatalf("array invalid path error = %v", err)
	}
	if _, err := object.AtPath("invalid"); sj.CodeOf(err) != sj.CodeInvalidJSONPointer {
		t.Fatalf("object invalid path error = %v", err)
	}
	if v, err := doc.AtPath("$.object.key"); err != nil || v.MustInt64() != 2 {
		t.Fatalf("$.object.key = %v, %v", v, err)
	}
	if v, err := object.AtPath("$.key"); err != nil || v.MustInt64() != 2 {
		t.Fatalf("object $.key = %v, %v", v, err)
	}
	if v, err := array.AtPath("$[0]"); err != nil || v.MustInt64() != 1 {
		t.Fatalf("array $[0] = %v, %v", v, err)
	}

	if _, parseErr := p.Parse([]byte("[")); parseErr == nil {
		t.Fatal("[ parsed")
	} else if sj.CodeOf(parseErr) == sj.CodeOK {
		t.Fatalf("parse error = %v", parseErr)
	}
}

func TestDOMPathCheckLongPathAfterWildcardsParity(t *testing.T) {
	var json strings.Builder
	json.WriteByte('[')
	for i := range 2000 {
		if i > 0 {
			json.WriteByte(',')
		}
		json.WriteString(`[{"k":[7]},{"k":[8]},{"j":0},3,{"k":[]}]`)
	}
	json.WriteByte(']')
	var p dom.Parser
	doc, err := p.Parse([]byte(json.String()))
	if err != nil {
		t.Fatal(err)
	}
	values := wildcardValues(t, doc, "$.*.*.k[0]")
	if len(values) != 4000 {
		t.Fatalf("$.*.*.k[0] yielded %d values, want 4000", len(values))
	}
	if v, _ := values[0].Int64(); v != 7 {
		t.Fatalf("values[0] = %d", v)
	}
	if v, _ := values[1].Int64(); v != 8 {
		t.Fatalf("values[1] = %d", v)
	}
	if values := wildcardValues(t, doc, "$.*.*.k.*"); len(values) != 4000 {
		t.Fatalf("$.*.*.k.* yielded %d values, want 4000", len(values))
	}
	longKey := strings.Repeat("x", 1000000)
	if values := wildcardValues(t, doc, "$.*.*."+longKey); len(values) != 0 {
		t.Fatalf("long key yielded %d values", len(values))
	}
	if values := wildcardValues(t, doc, "$.*.*.k."+longKey+".*"); len(values) != 0 {
		t.Fatalf("long key after k yielded %d values", len(values))
	}
}
