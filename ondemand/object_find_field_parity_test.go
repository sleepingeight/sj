package ondemand_test

import (
	"testing"

	"github.com/sleepingeight/sj"
	"github.com/sleepingeight/sj/ondemand"
)

// This file mirrors the runtime cases of
// tests/ondemand/ondemand_object_find_field_tests.cpp. The C++
// key_selector<>, for_each() and default_if_missing() facilities are
// compile-time or template APIs with no Go equivalent.

const findFieldJSON = `{ "a": 1, "b": 2, "c/d": 3}`

func requireUint64Field(t *testing.T, v ondemand.Value, want uint64) {
	t.Helper()
	got, err := v.Uint64()
	if err != nil {
		t.Fatal(err)
	}
	if got != want {
		t.Fatalf("value = %d, want %d", got, want)
	}
}

func TestOnDemandObjectFindFieldUnorderedParity(t *testing.T) {
	doc, err := new(ondemand.Parser).Iterate([]byte(findFieldJSON))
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
		field, err := obj.FindFieldUnordered(tc.key)
		if err != nil {
			t.Fatalf("%s: %v", tc.key, err)
		}
		requireUint64Field(t, field, tc.want)
	}
	if _, err := obj.FindFieldUnordered("d"); sj.CodeOf(err) != sj.CodeNoSuchField {
		t.Fatalf("d error = %v, want no such field", err)
	}
}

func TestOnDemandDocumentFindFieldUnorderedParity(t *testing.T) {
	doc, err := new(ondemand.Parser).Iterate([]byte(findFieldJSON))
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

func TestOnDemandValueFindFieldUnorderedParity(t *testing.T) {
	doc, err := new(ondemand.Parser).Iterate([]byte(`{ "outer": { "a": 1, "b": 2, "c/d": 3 } }`))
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

func TestOnDemandObjectFindFieldParity(t *testing.T) {
	doc, err := new(ondemand.Parser).Iterate([]byte(findFieldJSON))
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
	}{{"a", 1}, {"b", 2}, {"c/d", 3}} {
		field, err := obj.FindField(tc.key)
		if err != nil {
			t.Fatalf("%s: %v", tc.key, err)
		}
		requireUint64Field(t, field, tc.want)
	}
	// Ordered lookup cannot go backwards or find absent keys.
	for _, key := range []string{"a", "d"} {
		if _, err := obj.FindField(key); sj.CodeOf(err) != sj.CodeNoSuchField {
			t.Fatalf("%s error = %v, want no such field", key, err)
		}
	}
}

func TestOnDemandDocumentFindFieldParity(t *testing.T) {
	doc, err := new(ondemand.Parser).Iterate([]byte(findFieldJSON))
	if err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct {
		key  string
		want uint64
	}{{"a", 1}, {"b", 2}, {"c/d", 3}} {
		field, err := doc.FindField(tc.key)
		if err != nil {
			t.Fatalf("%s: %v", tc.key, err)
		}
		requireUint64Field(t, field, tc.want)
	}
	for _, key := range []string{"a", "d"} {
		if _, err := doc.FindField(key); sj.CodeOf(err) != sj.CodeNoSuchField {
			t.Fatalf("%s error = %v, want no such field", key, err)
		}
	}
}

func TestOnDemandValueFindFieldParity(t *testing.T) {
	doc, err := new(ondemand.Parser).Iterate([]byte(`{ "outer": { "a": 1, "b": 2, "c/d": 3 } }`))
	if err != nil {
		t.Fatal(err)
	}
	outer, err := doc.FindField("outer")
	if err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct {
		key  string
		want uint64
	}{{"a", 1}, {"b", 2}, {"c/d", 3}} {
		field, err := outer.FindField(tc.key)
		if err != nil {
			t.Fatalf("%s: %v", tc.key, err)
		}
		requireUint64Field(t, field, tc.want)
	}
	for _, key := range []string{"a", "d"} {
		if _, err := outer.FindField(key); sj.CodeOf(err) != sj.CodeNoSuchField {
			t.Fatalf("%s error = %v, want no such field", key, err)
		}
	}
}
