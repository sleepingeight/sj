package ondemand_test

import (
	"testing"

	"github.com/sleepingeight/sj"
	"github.com/sleepingeight/sj/ondemand"
)

// This file mirrors the behavior assertions of
// tests/ondemand/ondemand_error_location_tests.cpp. The C++ tests also check
// current_location(), a pointer into the parser's input; Go has no equivalent
// API, so those location assertions are not ported. Errors keep their Go
// offsets.

func TestOnDemandErrorLocationParity(t *testing.T) {
	parse := func(t *testing.T, input string) *ondemand.Document {
		t.Helper()
		var p ondemand.Parser
		doc, err := p.Iterate([]byte(input))
		if err != nil {
			t.Fatalf("Iterate(%q): %v", input, err)
		}
		return doc
	}

	t.Run("array", func(t *testing.T) {
		doc := parse(t, ` [1,2,3] `)
		arr, err := doc.Root().Array()
		if err != nil {
			t.Fatal(err)
		}
		count := 0
		for {
			val, ok, err := arr.Next()
			if err != nil {
				t.Fatalf("Next: %v", err)
			}
			if !ok {
				break
			}
			if n, err := val.Int64(); err != nil || n != int64(count+1) {
				t.Errorf("element %d = %d, %v", count, n, err)
			}
			count++
		}
		if count != 3 {
			t.Errorf("count = %d, want 3", count)
		}
	})

	t.Run("object", func(t *testing.T) {
		doc := parse(t, ` {"a":1, "b":2, "c":3} `)
		obj, err := doc.Root().Object()
		if err != nil {
			t.Fatal(err)
		}
		count := 0
		for {
			field, ok, err := obj.Next()
			if err != nil {
				t.Fatalf("Next: %v", err)
			}
			if !ok {
				break
			}
			if n, err := field.Val.Int64(); err != nil || n != int64(count+1) {
				t.Errorf("field %d = %d, %v", count, n, err)
			}
			count++
		}
		if count != 3 {
			t.Errorf("count = %d, want 3", count)
		}
	})

	t.Run("json_pointer", func(t *testing.T) {
		doc := parse(t, ` {"a": [1,2,[3,4,5]], "b": {"c": [1.2, 2.3]}} `)
		if v, err := doc.AtPointer("/a/2/1"); err != nil {
			t.Errorf("/a/2/1: %v", err)
		} else if n, err := v.Int64(); err != nil || n != 4 {
			t.Errorf("/a/2/1 = %d, %v; want 4", n, err)
		}
		if v, err := doc.AtPointer("/b/c/1"); err != nil {
			t.Errorf("/b/c/1: %v", err)
		} else if f, err := v.Float64(); err != nil || f != 2.3 {
			t.Errorf("/b/c/1 = %v, %v; want 2.3", f, err)
		}
	})

	t.Run("json_pointer_with_errors", func(t *testing.T) {
		doc := parse(t, ` {"a": [1,2,[3 4,5]], "b": {"c": [1.2., 2.3]}} `)
		if v, err := doc.AtPointer("/b/c/0"); err != nil {
			t.Errorf("/b/c/0 lookup: %v", err)
		} else if _, err := v.Float64(); sj.CodeOf(err) != sj.CodeNumber {
			t.Errorf("/b/c/0 = %v, want NUMBER_ERROR", err)
		}
		if v, err := doc.AtPointer("/a/2/1"); err != nil {
			t.Errorf("/a/2/1 lookup: %v", err)
		} else if _, err := v.Int64(); sj.CodeOf(err) != sj.CodeTape {
			t.Errorf("/a/2/1 = %v, want TAPE_ERROR", err)
		}
	})

	t.Run("broken_json1", func(t *testing.T) {
		doc := parse(t, " \xc3\x94\xc3\xb8\xe2\x84\xa6{\"a\":1, 3} ")
		if _, err := doc.FindField("a"); sj.CodeOf(err) != sj.CodeIncorrectType {
			t.Errorf("doc[a] = %v, want INCORRECT_TYPE", err)
		}
	})

	t.Run("broken_json2", func(t *testing.T) {
		doc := parse(t, ` [[[]] `)
		arr, err := doc.Root().Array()
		if err != nil {
			t.Fatalf("get_array: %v", err)
		}
		if _, err := arr.CountElements(); sj.CodeOf(err) != sj.CodeTape {
			t.Errorf("count_elements = %v, want TAPE_ERROR", err)
		}
	})

	t.Run("broken_json3", func(t *testing.T) {
		doc := parse(t, ` [1 1.23, 2] `)
		arr, err := doc.Root().Array()
		if err != nil {
			t.Fatalf("get_array: %v", err)
		}
		count := 0
		for {
			_, ok, err := arr.Next()
			if err != nil {
				if sj.CodeOf(err) != sj.CodeTape {
					t.Errorf("element %d error = %v, want TAPE_ERROR", count, err)
				}
				break
			}
			if !ok {
				break
			}
			count++
			if count == 1 {
				continue
			}
		}
		if count != 1 {
			t.Errorf("count = %d, want 1", count)
		}
	})

	t.Run("broken_json4", func(t *testing.T) {
		doc := parse(t, ` {"a":1, 3.5, "b":5} `)
		if _, err := doc.FindField("b"); sj.CodeOf(err) != sj.CodeTape {
			t.Errorf("doc[b] = %v, want TAPE_ERROR", err)
		}
	})

	t.Run("incomplete_json", func(t *testing.T) {
		doc := parse(t, ` [1,2,3 `)
		arr, err := doc.Root().Array()
		if err != nil {
			t.Fatalf("get_array: %v", err)
		}
		for {
			_, _, err := arr.Next()
			if err == nil {
				continue
			}
			if sj.CodeOf(err) != sj.CodeIncompleteArrayOrObject {
				t.Errorf("iteration error = %v, want INCOMPLETE_ARRAY_OR_OBJECT", err)
			}
			break
		}
	})

	t.Run("boolean_error", func(t *testing.T) {
		doc := parse(t, ` [tru, fals] `)
		arr, err := doc.Root().Array()
		if err != nil {
			t.Fatalf("get_array: %v", err)
		}
		for {
			val, ok, err := arr.Next()
			if err != nil || !ok {
				break
			}
			if _, err := val.Bool(); sj.CodeOf(err) != sj.CodeIncorrectType {
				t.Errorf("get_bool = %v, want INCORRECT_TYPE", err)
			}
		}
	})

	t.Run("no_such_field", func(t *testing.T) {
		doc := parse(t, ` {"a":5, "b":4} `)
		if _, err := doc.FindField("c"); sj.CodeOf(err) != sj.CodeNoSuchField {
			t.Errorf("doc[c] = %v, want NO_SUCH_FIELD", err)
		}
	})

	t.Run("object_with_no_such_field", func(t *testing.T) {
		doc := parse(t, ` {"a":5, "b":4} `)
		if v, err := doc.FindField("a"); err != nil {
			t.Fatalf("doc[a]: %v", err)
		} else if n, err := v.Int64(); err != nil || n != 5 {
			t.Errorf("doc[a] = %d, %v; want 5", n, err)
		}
		if _, err := doc.FindField("c"); sj.CodeOf(err) != sj.CodeNoSuchField {
			t.Errorf("doc[c] = %v, want NO_SUCH_FIELD", err)
		}
	})

	t.Run("number_parsing_error", func(t *testing.T) {
		doc := parse(t, ` [13.34.514] `)
		if v, err := doc.AtPointer("/0"); err != nil {
			t.Fatalf("/0: %v", err)
		} else if _, err := v.Float64(); sj.CodeOf(err) != sj.CodeNumber {
			t.Errorf("/0 = %v, want NUMBER_ERROR", err)
		}
	})

	t.Run("number_parsing_root_error", func(t *testing.T) {
		doc := parse(t, ` 13.34.514 `)
		if _, err := doc.Float64(); sj.CodeOf(err) != sj.CodeNumber {
			t.Errorf("get_double = %v, want NUMBER_ERROR", err)
		}
	})

	t.Run("current_location_in_value", func(t *testing.T) {
		doc := parse(t, ` {"a": {"b": "c"}} `)
		a, err := doc.FindField("a")
		if err != nil {
			t.Fatalf("doc[a]: %v", err)
		}
		b, err := a.FindField("b")
		if err != nil {
			t.Fatalf("a[b]: %v", err)
		}
		if _, err := b.Float64(); sj.CodeOf(err) != sj.CodeIncorrectType {
			t.Errorf("b.get_double = %v, want INCORRECT_TYPE", err)
		}
	})
}
