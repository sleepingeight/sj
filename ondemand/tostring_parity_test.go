//nolint:lll // Verbatim C++ JSON inputs and long test tables.
package ondemand_test

import (
	"path/filepath"
	"strings"
	"testing"

	"github.com/sleepingeight/sj"
	"github.com/sleepingeight/sj/ondemand"
)

// This file mirrors tests/ondemand/ondemand_tostring_tests.cpp. C++
// to_json_string(container) maps to RawJSON on the same cursor.

func rawJSON(t *testing.T, doc *ondemand.Document) string {
	t.Helper()
	raw, err := doc.RawJSON()
	if err != nil {
		t.Fatal(err)
	}
	return string(raw)
}

func TestOnDemandToStringDocumentsParity(t *testing.T) {
	cases := []struct {
		json string
		want string
	}{
		{`{}`, `{}`},
		{`[]`, `[]`},
		{`9`, `9`},
		{`""`, `""`},
	}
	for _, tc := range cases {
		doc, _ := numberDoc(t, tc.json)
		if got := rawJSON(t, doc); got != tc.want {
			t.Fatalf("RawJSON(%q) = %q, want %q", tc.json, got, tc.want)
		}
	}
}

func TestOnDemandToStringContainersParity(t *testing.T) {
	doc, _ := numberDoc(t, ` [111,2,3,5] `)
	arr, err := doc.Root().Array()
	if err != nil {
		t.Fatal(err)
	}
	if raw, err := arr.RawJSON(); err != nil || string(raw) != "[111,2,3,5]" {
		t.Fatalf("array raw = %q, %v", raw, err)
	}

	const objectJSON = ` {"a":1, "b":2, "c": 3 } `
	doc, _ = numberDoc(t, objectJSON)
	obj, err := doc.Root().Object()
	if err != nil {
		t.Fatal(err)
	}
	for range 2 {
		raw, err := obj.RawJSON()
		if err != nil || string(raw) != objectJSON[1:len(objectJSON)-1] {
			t.Fatalf("object raw = %q, %v", raw, err)
		}
	}
}

func TestOnDemandToStringMiddleParity(t *testing.T) {
	// Partially consumed array.
	doc, _ := numberDoc(t, ` [111,{"a":1},3,5] `)
	arr, err := doc.Root().Array()
	if err != nil {
		t.Fatal(err)
	}
	first, ok, err := arr.Next()
	if err != nil || !ok {
		t.Fatalf("Next = %v, %v", ok, err)
	}
	if x, err := first.Int64(); err != nil || x != 111 {
		t.Fatalf("first = %d, %v", x, err)
	}
	if raw, err := arr.RawJSON(); err != nil || string(raw) != `[111,{"a":1},3,5]` {
		t.Fatalf("array raw = %q, %v", raw, err)
	}
	if raw := rawJSON(t, doc); raw != `[111,{"a":1},3,5]` {
		t.Fatalf("document raw = %q", raw)
	}

	// Partially consumed object.
	const objectJSON = ` {"a":1, "b":2, "c": 3 } `
	doc, _ = numberDoc(t, objectJSON)
	obj, err := doc.Root().Object()
	if err != nil {
		t.Fatal(err)
	}
	bField, err := obj.FindField("b")
	if err != nil {
		t.Fatal(err)
	}
	if x, err := bField.Int64(); err != nil || x != 2 {
		t.Fatalf("b = %d, %v", x, err)
	}
	if raw, err := obj.RawJSON(); err != nil || string(raw) != objectJSON[1:len(objectJSON)-1] {
		t.Fatalf("object raw = %q, %v", raw, err)
	}
	if raw := rawJSON(t, doc); raw != objectJSON[1:len(objectJSON)-1] {
		t.Fatalf("document raw = %q", raw)
	}
}

func TestOnDemandToStringEndParity(t *testing.T) {
	const objectJSON = ` {"a":1, "b":2, "c": 3 } `
	doc, _ := numberDoc(t, objectJSON)
	obj, err := doc.Root().Object()
	if err != nil {
		t.Fatal(err)
	}
	if _, err := obj.FindField("bcc"); sj.CodeOf(err) != sj.CodeNoSuchField {
		t.Fatalf("missing field error = %v", err)
	}
	if raw, err := obj.RawJSON(); err != nil || string(raw) != objectJSON[1:len(objectJSON)-1] {
		t.Fatalf("object raw = %q, %v", raw, err)
	}
	if raw := rawJSON(t, doc); raw != objectJSON[1:len(objectJSON)-1] {
		t.Fatalf("document raw = %q", raw)
	}

	// Fully consumed array.
	doc, _ = numberDoc(t, ` [111,2,3,5] `)
	arr, err := doc.Root().Array()
	if err != nil {
		t.Fatal(err)
	}
	want := []int64{111, 2, 3, 5}
	for _, expected := range want {
		val, ok, err := arr.Next()
		if err != nil || !ok {
			t.Fatalf("Next = %v, %v", ok, err)
		}
		if x, err := val.Int64(); err != nil || x != expected {
			t.Fatalf("value = %d, %v", x, err)
		}
	}
	if raw, err := arr.RawJSON(); err != nil || string(raw) != "[111,2,3,5]" {
		t.Fatalf("array raw = %q, %v", raw, err)
	}
	if raw := rawJSON(t, doc); raw != "[111,2,3,5]" {
		t.Fatalf("document raw = %q", raw)
	}
}

func TestOnDemandToStringComplexParity(t *testing.T) {
	const json = ` {"array":[1,2,3], "objects":[{"id":1}, {"id":2}, {"id":3}]} `
	doc, _ := numberDoc(t, json)
	obj, err := doc.Root().Object()
	if err != nil {
		t.Fatal(err)
	}
	objectsField, err := obj.FindField("objects")
	if err != nil {
		t.Fatal(err)
	}
	arr, err := objectsField.Array()
	if err != nil {
		t.Fatal(err)
	}
	for {
		val, ok, err := arr.Next()
		if err != nil {
			t.Fatal(err)
		}
		if !ok {
			break
		}
		child, err := val.Object()
		if err != nil {
			t.Fatal(err)
		}
		idField, err := child.FindField("id")
		if err != nil {
			t.Fatal(err)
		}
		id, err := idField.Int64()
		if err != nil {
			t.Fatal(err)
		}
		if id%2 != 0 {
			raw, err := child.RawJSON()
			if err != nil {
				t.Fatal(err)
			}
			want := `{"id":` + strconvInt(id) + `}`
			if string(raw) != want {
				t.Fatalf("object raw = %q, want %q", raw, want)
			}
		}
	}
	if raw, err := arr.RawJSON(); err != nil || string(raw) != `[{"id":1}, {"id":2}, {"id":3}]` {
		t.Fatalf("array raw = %q, %v", raw, err)
	}
	if raw, err := obj.RawJSON(); err != nil ||
		string(raw) != `{"array":[1,2,3], "objects":[{"id":1}, {"id":2}, {"id":3}]}` {
		t.Fatalf("object raw = %q, %v", raw, err)
	}
	if raw := rawJSON(
		t,
		doc,
	); raw != `{"array":[1,2,3], "objects":[{"id":1}, {"id":2}, {"id":3}]}` {
		t.Fatalf("document raw = %q", raw)
	}
}

func strconvInt(v int64) string {
	if v == 0 {
		return "0"
	}
	var buf [20]byte
	i := len(buf)
	neg := v < 0
	u := uint64(v)
	if neg {
		u = uint64(-v)
	}
	for u > 0 {
		i--
		buf[i] = byte('0' + u%10)
		u /= 10
	}
	if neg {
		i--
		buf[i] = '-'
	}
	return string(buf[i:])
}

func TestOnDemandToStringRoundTripParity(t *testing.T) {
	paths, err := filepath.Glob(
		filepath.Join("..", "testdata", "corpus", "jsonchecker", "pass*.json"),
	)
	if err != nil || len(paths) == 0 {
		t.Skip("no corpus files")
	}
	if len(paths) > 5 {
		paths = paths[:5]
	}
	p := new(ondemand.Parser)
	for _, path := range paths {
		doc, err := p.Load(path)
		if err != nil {
			t.Fatalf("%s: %v", path, err)
		}
		serial1, err := doc.RawJSON()
		if err != nil {
			t.Fatalf("%s: %v", path, err)
		}
		doc, err = p.Iterate(serial1)
		if err != nil {
			t.Fatalf("%s: reparse: %v", path, err)
		}
		serial2, err := doc.RawJSON()
		if err != nil {
			t.Fatalf("%s: %v", path, err)
		}
		if string(serial1) != string(serial2) {
			t.Fatalf("%s: raw round trip differs", path)
		}
	}
}

func TestOnDemandToStringCarParity(t *testing.T) {
	cars := ` [
    { "make": "Toyota", "model": "Camry",  "year": 2018, "tire_pressure": [ 40.1, 39.9, 37.7, 40.4 ] },
    { "make": "Kia",    "model": "Soul",   "year": 2012, "tire_pressure": [ 30.1, 31.0, 28.6, 28.7 ] },
    { "make": "Toyota", "model": "Tercel", "year": 1999, "tire_pressure": [ 29.8, 30.0, 30.2, 30.5 ] }
  ] `
	padded := sj.Pad(cars)
	var doc ondemand.Document
	p := new(ondemand.Parser)
	if _, err := p.IterateIntoPadded(&doc, padded); err != nil {
		t.Fatal(err)
	}
	var arrays []string
	arr, err := doc.Root().Array()
	if err != nil {
		t.Fatal(err)
	}
	for {
		carVal, ok, err := arr.Next()
		if err != nil {
			t.Fatal(err)
		}
		if !ok {
			break
		}
		car, err := carVal.Object()
		if err != nil {
			t.Fatal(err)
		}
		yearField, err := car.FindField("year")
		if err != nil {
			t.Fatal(err)
		}
		year, err := yearField.Uint64()
		if err != nil {
			t.Fatal(err)
		}
		if year > 2000 {
			tpField, err := car.FindField("tire_pressure")
			if err != nil {
				t.Fatal(err)
			}
			raw, err := tpField.RawJSON()
			if err != nil {
				t.Fatal(err)
			}
			arrays = append(arrays, string(raw))
		}
	}
	got := "[" + strings.Join(arrays, ",") + "]"
	want := "[[ 40.1, 39.9, 37.7, 40.4 ],[ 30.1, 31.0, 28.6, 28.7 ]]"
	if got != want {
		t.Fatalf("cars raw = %q, want %q", got, want)
	}
}
