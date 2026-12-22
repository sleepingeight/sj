package ondemand_test

import (
	"testing"

	"github.com/sleepingeight/sj"
	"github.com/sleepingeight/sj/ondemand"
)

// This file mirrors tests/ondemand/ondemand_object_index_tests.cpp. C++'s
// object[key] / document[key] / value[key] index operator is an unordered
// field lookup, so it maps to Find / FindFieldUnordered in Go. The C++
// exception-style subtests collapse to the same (value, error) calls.

func TestOnDemandObjectIndexParity(t *testing.T) {
	const json = `{ "a": 1, "b": 2, "c/d": 3}`

	doc, err := new(ondemand.Parser).Iterate([]byte(json))
	if err != nil {
		t.Fatal(err)
	}
	obj, err := doc.Root().Object()
	if err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct {
		key  string
		want uint64
	}{{"a", 1}, {"b", 2}, {"c/d", 3}, {"a", 1}} {
		field, err := obj.Find(tc.key)
		if err != nil {
			t.Fatalf("%s: %v", tc.key, err)
		}
		requireUint64Field(t, field, tc.want)
	}
	if _, err := obj.Find("d"); sj.CodeOf(err) != sj.CodeNoSuchField {
		t.Fatalf("d error = %v, want no such field", err)
	}
}

func TestOnDemandDocumentObjectIndexParity(t *testing.T) {
	const json = `{ "a": 1, "b": 2, "c/d": 3}`
	doc, err := new(ondemand.Parser).Iterate([]byte(json))
	if err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct {
		key  string
		want uint64
	}{{"a", 1}, {"b", 2}, {"c/d", 3}, {"a", 1}} {
		field, err := doc.FindFieldUnordered(tc.key)
		if err != nil {
			t.Fatalf("%s: %v", tc.key, err)
		}
		requireUint64Field(t, field, tc.want)
	}
	if _, err := doc.FindFieldUnordered("d"); sj.CodeOf(err) != sj.CodeNoSuchField {
		t.Fatalf("d error = %v, want no such field", err)
	}
}

func TestOnDemandValueObjectIndexParity(t *testing.T) {
	const json = `{ "outer": { "a": 1, "b": 2, "c/d": 3 } }`
	doc, err := new(ondemand.Parser).Iterate([]byte(json))
	if err != nil {
		t.Fatal(err)
	}
	outer, err := doc.FindFieldUnordered("outer")
	if err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct {
		key  string
		want uint64
	}{{"a", 1}, {"b", 2}, {"c/d", 3}, {"a", 1}} {
		field, err := outer.FindFieldUnordered(tc.key)
		if err != nil {
			t.Fatalf("%s: %v", tc.key, err)
		}
		requireUint64Field(t, field, tc.want)
	}
	if _, err := outer.FindFieldUnordered("d"); sj.CodeOf(err) != sj.CodeNoSuchField {
		t.Fatalf("d error = %v, want no such field", err)
	}
}

func TestOnDemandNestedObjectIndexParity(t *testing.T) {
	const json = `{ "x": { "y": { "z": 2 } } }}`

	doc, err := new(ondemand.Parser).Iterate([]byte(json))
	if err != nil {
		t.Fatal(err)
	}
	x, err := doc.FindFieldUnordered("x")
	if err != nil {
		t.Fatal(err)
	}
	y, err := x.FindFieldUnordered("y")
	if err != nil {
		t.Fatal(err)
	}
	field, err := y.FindFieldUnordered("z")
	if err != nil {
		t.Fatal(err)
	}
	requireUint64Field(t, field, 2)

	// Same chain on the object receiver.
	doc, err = new(ondemand.Parser).Iterate([]byte(json))
	if err != nil {
		t.Fatal(err)
	}
	obj, err := doc.Root().Object()
	if err != nil {
		t.Fatal(err)
	}
	x, err = obj.Find("x")
	if err != nil {
		t.Fatal(err)
	}
	y, err = x.FindFieldUnordered("y")
	if err != nil {
		t.Fatal(err)
	}
	field, err = y.FindFieldUnordered("z")
	if err != nil {
		t.Fatal(err)
	}
	requireUint64Field(t, field, 2)
}

const objectIndexPartialChildrenJSON = `
      {
        "scalar_ignore":       0,
        "empty_array_ignore":  [],
        "empty_object_ignore": {},
        "object_break":        { "x": 3, "y": 33 },
        "object_break_unused": { "x": 4, "y": 44 },
        "object_index":        { "x": 5, "y": 55 },
        "object_index_unused": { "x": 6, "y": 66 },
        "array_break":         [ 7, 77, 777 ],
        "array_break_unused":  [ 8, 88, 888 ],
        "quadruple_nested_break": { "a": [ { "b": [ 9, 99 ], "c": 999 }, 9999 ], "d": 99999 },
        "actual_value": 10
      }
    `

// runObjectIndexPartialChildren reads child values only partially and checks
// that the following lookups still land on the right fields, for one receiver.
func runObjectIndexPartialChildren(t *testing.T, lookup func(string) (ondemand.Value, error)) {
	t.Helper()

	// Ignoring scalar, empty array and empty object values must not disturb
	// the cursor.
	for _, key := range []string{"scalar_ignore", "empty_array_ignore", "empty_object_ignore"} {
		if _, err := lookup(key); err != nil {
			t.Fatalf("%s: %v", key, err)
		}
	}

	// Break after using the first value in a child object.
	value, err := lookup("object_break")
	if err != nil {
		t.Fatal(err)
	}
	child, err := value.Object()
	if err != nil {
		t.Fatal(err)
	}
	field, ok, err := child.Next()
	if err != nil || !ok {
		t.Fatalf("object_break Next = %v, %v", ok, err)
	}
	if key, err := field.UnescapedKey(); err != nil || key != "x" {
		t.Fatalf("object_break key = %q, %v", key, err)
	}
	requireUint64Field(t, field.Val, 3)

	// Break without using the first value in a child object.
	value, err = lookup("object_break_unused")
	if err != nil {
		t.Fatal(err)
	}
	child, err = value.Object()
	if err != nil {
		t.Fatal(err)
	}
	field, ok, err = child.Next()
	if err != nil || !ok {
		t.Fatalf("object_break_unused Next = %v, %v", ok, err)
	}
	if key, err := field.UnescapedKey(); err != nil || key != "x" {
		t.Fatalf("object_break_unused key = %q, %v", key, err)
	}

	// Look up only one field in a child object.
	value, err = lookup("object_index")
	if err != nil {
		t.Fatal(err)
	}
	x, err := value.FindFieldUnordered("x")
	if err != nil {
		t.Fatal(err)
	}
	requireUint64Field(t, x, 5)

	// Look up one field in a child object but do not use it.
	value, err = lookup("object_index_unused")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := value.FindFieldUnordered("x"); err != nil {
		t.Fatal(err)
	}

	// Break after the first value in a child array.
	value, err = lookup("array_break")
	if err != nil {
		t.Fatal(err)
	}
	arr, err := value.Array()
	if err != nil {
		t.Fatal(err)
	}
	first, ok, err := arr.Next()
	if err != nil || !ok {
		t.Fatalf("array_break Next = %v, %v", ok, err)
	}
	requireUint64Field(t, first, 7)

	// Break without using the first value in a child array.
	value, err = lookup("array_break_unused")
	if err != nil {
		t.Fatal(err)
	}
	arr, err = value.Array()
	if err != nil {
		t.Fatal(err)
	}
	if _, ok, err := arr.Next(); err != nil || !ok {
		t.Fatalf("array_break_unused Next = %v, %v", ok, err)
	}

	// Break out of four nested child loops.
	value, err = lookup("quadruple_nested_break")
	if err != nil {
		t.Fatal(err)
	}
	child1, err := value.Object()
	if err != nil {
		t.Fatal(err)
	}
	field1, ok, err := child1.Next()
	if err != nil || !ok {
		t.Fatalf("quad Next1 = %v, %v", ok, err)
	}
	arr1, err := field1.Val.Array()
	if err != nil {
		t.Fatal(err)
	}
	elem2, ok, err := arr1.Next()
	if err != nil || !ok {
		t.Fatalf("quad Next2 = %v, %v", ok, err)
	}
	child3, err := elem2.Object()
	if err != nil {
		t.Fatal(err)
	}
	field3, ok, err := child3.Next()
	if err != nil || !ok {
		t.Fatalf("quad Next3 = %v, %v", ok, err)
	}
	arr3, err := field3.Val.Array()
	if err != nil {
		t.Fatal(err)
	}
	elem4, ok, err := arr3.Next()
	if err != nil || !ok {
		t.Fatalf("quad Next4 = %v, %v", ok, err)
	}
	requireUint64Field(t, elem4, 9)

	// The actual value is still reachable after all the partial reads.
	value, err = lookup("actual_value")
	if err != nil {
		t.Fatal(err)
	}
	requireUint64Field(t, value, 10)
}

func TestOnDemandObjectIndexPartialChildrenParity(t *testing.T) {
	doc, err := new(ondemand.Parser).Iterate([]byte(objectIndexPartialChildrenJSON))
	if err != nil {
		t.Fatal(err)
	}
	obj, err := doc.Root().Object()
	if err != nil {
		t.Fatal(err)
	}
	runObjectIndexPartialChildren(t, obj.FindFieldUnordered)

	doc, err = new(ondemand.Parser).Iterate([]byte(objectIndexPartialChildrenJSON))
	if err != nil {
		t.Fatal(err)
	}
	runObjectIndexPartialChildren(t, doc.FindFieldUnordered)
}
