package ondemand_test

import (
	"testing"

	"github.com/sleepingeight/sj/ondemand"
)

// This file mirrors tests/ondemand/ondemand_ranges_tests.cpp using Go's
// Array.Range and Object.Range. The C++20 concept checks have no Go analogue.

func TestOnDemandRangesArrayBasicParity(t *testing.T) {
	doc, err := new(ondemand.Parser).Iterate([]byte(`[10, 20, 30]`))
	if err != nil {
		t.Fatal(err)
	}
	arr, err := doc.Root().Array()
	if err != nil {
		t.Fatal(err)
	}
	var values []int64
	if err := arr.Range(func(val ondemand.Value) bool {
		v, err := val.Int64()
		if err != nil {
			t.Fatal(err)
		}
		values = append(values, v)
		return true
	}); err != nil {
		t.Fatal(err)
	}
	want := []int64{10, 20, 30}
	if len(values) != len(want) {
		t.Fatalf("values = %v", values)
	}
	for i := range want {
		if values[i] != want[i] {
			t.Fatalf("values = %v, want %v", values, want)
		}
	}
}

func TestOnDemandRangesArrayTransformParity(t *testing.T) {
	doc, err := new(ondemand.Parser).Iterate([]byte(`[1, 2, 3, 4, 5]`))
	if err != nil {
		t.Fatal(err)
	}
	arr, err := doc.Root().Array()
	if err != nil {
		t.Fatal(err)
	}
	var doubled []int64
	if err := arr.Range(func(val ondemand.Value) bool {
		v, err := val.Int64()
		if err != nil {
			t.Fatal(err)
		}
		doubled = append(doubled, v*2)
		return true
	}); err != nil {
		t.Fatal(err)
	}
	want := []int64{2, 4, 6, 8, 10}
	for i := range want {
		if doubled[i] != want[i] {
			t.Fatalf("doubled = %v, want %v", doubled, want)
		}
	}
}

func TestOnDemandRangesArrayStringsParity(t *testing.T) {
	doc, err := new(ondemand.Parser).Iterate([]byte(`["alpha", "beta", "gamma"]`))
	if err != nil {
		t.Fatal(err)
	}
	arr, err := doc.Root().Array()
	if err != nil {
		t.Fatal(err)
	}
	var values []string
	if err := arr.Range(func(val ondemand.Value) bool {
		s, err := val.String()
		if err != nil {
			t.Fatal(err)
		}
		values = append(values, s)
		return true
	}); err != nil {
		t.Fatal(err)
	}
	want := []string{"alpha", "beta", "gamma"}
	for i := range want {
		if values[i] != want[i] {
			t.Fatalf("values = %v, want %v", values, want)
		}
	}
}

func TestOnDemandRangesArrayEmptyParity(t *testing.T) {
	doc, err := new(ondemand.Parser).Iterate([]byte(`[]`))
	if err != nil {
		t.Fatal(err)
	}
	arr, err := doc.Root().Array()
	if err != nil {
		t.Fatal(err)
	}
	count := 0
	if err := arr.Range(func(ondemand.Value) bool {
		count++
		return true
	}); err != nil {
		t.Fatal(err)
	}
	if count != 0 {
		t.Fatalf("count = %d, want 0", count)
	}
}

func TestOnDemandRangesArrayNestedParity(t *testing.T) {
	doc, err := new(ondemand.Parser).Iterate(
		[]byte(`[{"name": "Alice", "age": 30}, {"name": "Bob", "age": 25}]`))
	if err != nil {
		t.Fatal(err)
	}
	arr, err := doc.Root().Array()
	if err != nil {
		t.Fatal(err)
	}
	var names []string
	if err := arr.Range(func(val ondemand.Value) bool {
		obj, err := val.Object()
		if err != nil {
			t.Fatal(err)
		}
		nameField, err := obj.FindField("name")
		if err != nil {
			t.Fatal(err)
		}
		name, err := nameField.String()
		if err != nil {
			t.Fatal(err)
		}
		names = append(names, name)
		return true
	}); err != nil {
		t.Fatal(err)
	}
	if len(names) != 2 || names[0] != "Alice" || names[1] != "Bob" {
		t.Fatalf("names = %v", names)
	}
}

func TestOnDemandRangesObjectBasicParity(t *testing.T) {
	doc, err := new(ondemand.Parser).Iterate([]byte(`{"a": 1, "b": 2, "c": 3}`))
	if err != nil {
		t.Fatal(err)
	}
	obj, err := doc.Root().Object()
	if err != nil {
		t.Fatal(err)
	}
	var keys []string
	var vals []int64
	if err := obj.Range(func(field ondemand.Field) bool {
		keys = append(keys, field.EscapedKey())
		v, err := field.Value().Int64()
		if err != nil {
			t.Fatal(err)
		}
		vals = append(vals, v)
		return true
	}); err != nil {
		t.Fatal(err)
	}
	wantKeys := []string{"a", "b", "c"}
	wantVals := []int64{1, 2, 3}
	for i := range wantKeys {
		if keys[i] != wantKeys[i] || vals[i] != wantVals[i] {
			t.Fatalf("keys = %v vals = %v", keys, vals)
		}
	}
}

func TestOnDemandRangesObjectTransformParity(t *testing.T) {
	doc, err := new(ondemand.Parser).Iterate([]byte(`{"x": 10, "y": 20, "z": 30}`))
	if err != nil {
		t.Fatal(err)
	}
	obj, err := doc.Root().Object()
	if err != nil {
		t.Fatal(err)
	}
	var keys []string
	if err := obj.Range(func(field ondemand.Field) bool {
		keys = append(keys, field.EscapedKey())
		if _, err := field.Value().Int64(); err != nil {
			t.Fatal(err)
		}
		return true
	}); err != nil {
		t.Fatal(err)
	}
	want := []string{"x", "y", "z"}
	for i := range want {
		if keys[i] != want[i] {
			t.Fatalf("keys = %v, want %v", keys, want)
		}
	}
}

func TestOnDemandRangesObjectEmptyParity(t *testing.T) {
	doc, err := new(ondemand.Parser).Iterate([]byte(`{}`))
	if err != nil {
		t.Fatal(err)
	}
	obj, err := doc.Root().Object()
	if err != nil {
		t.Fatal(err)
	}
	count := 0
	if err := obj.Range(func(ondemand.Field) bool {
		count++
		return true
	}); err != nil {
		t.Fatal(err)
	}
	if count != 0 {
		t.Fatalf("count = %d, want 0", count)
	}
}

func TestOnDemandRangesObjectKeyIterationParity(t *testing.T) {
	doc, err := new(ondemand.Parser).Iterate(
		[]byte(`{"name": "Alice", "age": 30, "city": "New York"}`))
	if err != nil {
		t.Fatal(err)
	}
	obj, err := doc.Root().Object()
	if err != nil {
		t.Fatal(err)
	}
	var keys []string
	if err := obj.Range(func(field ondemand.Field) bool {
		keys = append(keys, field.EscapedKey())
		if _, err := field.Value().RawJSON(); err != nil {
			t.Fatal(err)
		}
		return true
	}); err != nil {
		t.Fatal(err)
	}
	if len(keys) != 3 {
		t.Fatalf("keys = %v", keys)
	}
	seen := map[string]bool{}
	for _, key := range keys {
		seen[key] = true
	}
	if !seen["name"] || !seen["age"] || !seen["city"] {
		t.Fatalf("keys = %v", keys)
	}
}
