//nolint:lll // Verbatim C++ JSON inputs and long test tables.
package ondemand_test

import (
	"testing"

	"github.com/sleepingeight/sj"
	"github.com/sleepingeight/sj/ondemand"
)

// This file mirrors tests/ondemand/ondemand_array_error_tests.cpp. The C++
// assert_iterate template collapses to arrayErrorAssertIterate, and the
// simdjson_result / value / array iterator variants collapse to Go's
// Array.Next and (value, error) getters.

// arrayErrorAssertIterate walks arr and checks the expected values first, then
// the expected error codes, as the C++ template does. A Next error counts as
// one element result and ends the walk.
func arrayErrorAssertIterate(
	t *testing.T, arr ondemand.Array, expected []int64, expectedErrors []sj.Code,
) {
	t.Helper()
	count := 0
	for {
		elem, ok, err := arr.Next()
		if err != nil {
			if count < len(expected) {
				t.Errorf("element %d: error %v, want success %d", count, err, expected[count])
			} else if count-len(expected) >= len(expectedErrors) {
				t.Errorf("element %d: extra error %v", count, err)
			} else if got, want := sj.CodeOf(err), expectedErrors[count-len(expected)]; got != want {
				t.Errorf("element %d: error code %v, want %v", count, got, want)
			}
			count++
			break
		}
		if !ok {
			break
		}
		if count < len(expected) {
			got, err := elem.Int64()
			if err != nil {
				t.Errorf("element %d: %v, want success %d", count, err, expected[count])
			} else if got != expected[count] {
				t.Errorf("element %d = %d, want %d", count, got, expected[count])
			}
		} else {
			_, err := elem.Int64()
			if count-len(expected) >= len(expectedErrors) {
				t.Errorf("element %d: extra result (error %v)", count, err)
			} else if got, want := sj.CodeOf(err), expectedErrors[count-len(expected)]; got != want {
				t.Errorf("element %d: error code %v (%v), want %v", count, got, err, want)
			}
		}
		count++
	}
	if want := len(expected) + len(expectedErrors); count != want {
		t.Errorf("elements = %d, want %d", count, want)
	}
}

// arrayErrorAssertIterateValue handles a C++ range-for over a value: the Go
// Array() conversion can fail before iteration starts, and C++ reports that as
// the first element error.
func arrayErrorAssertIterateValue(
	t *testing.T, val ondemand.Value, expected []int64, expectedErrors []sj.Code,
) {
	t.Helper()
	arr, err := val.Array()
	if err != nil {
		if len(expected) != 0 || len(expectedErrors) == 0 {
			t.Errorf("Array() = %v, want success", err)
			return
		}
		if got := sj.CodeOf(err); got != expectedErrors[0] {
			t.Errorf("first error code %v (%v), want %v", got, err, expectedErrors[0])
		}
		if extra := expectedErrors[1:]; len(extra) != 0 {
			t.Errorf("Array() failed early; %d expected errors not checked", len(extra))
		}
		return
	}
	arrayErrorAssertIterate(t, arr, expected, expectedErrors)
}

func arrayErrorField(t *testing.T, input, key string) ondemand.Array {
	t.Helper()
	var p ondemand.Parser
	doc, err := p.Iterate([]byte(input))
	if err != nil {
		t.Fatalf("Iterate(%q): %v", input, err)
	}
	val, err := doc.FindField(key)
	if err != nil {
		t.Fatalf("FindField(%q) on %q: %v", key, input, err)
	}
	arr, err := val.Array()
	if err != nil {
		t.Fatalf("Array on %q[%q]: %v", input, key, err)
	}
	return arr
}

func TestOnDemandArrayErrorParity(t *testing.T) {
	t.Run("top_level_array_iterate_error", func(t *testing.T) {
		for _, tc := range []struct {
			json   string
			values []int64
			errors []sj.Code
		}{
			{`[1 1]`, []int64{1}, []sj.Code{sj.CodeTape}},
			{`[1,,1]`, []int64{1}, []sj.Code{sj.CodeIncorrectType, sj.CodeTape}},
			{`[,]`, nil, []sj.Code{sj.CodeIncorrectType, sj.CodeTape}},
			{`[,,]`, nil, []sj.Code{sj.CodeIncorrectType, sj.CodeTape}},
		} {
			t.Run(tc.json, func(t *testing.T) {
				var p ondemand.Parser
				doc, err := p.Iterate([]byte(tc.json))
				if err != nil {
					t.Fatalf("Iterate: %v", err)
				}
				arr, err := doc.Root().Array()
				if err != nil {
					t.Fatalf("Array: %v", err)
				}
				arrayErrorAssertIterate(t, arr, tc.values, tc.errors)
			})
		}
	})

	t.Run("top_level_array_iterate_unclosed_error", func(t *testing.T) {
		for _, json := range []string{`[,`, `[1 `, `[,,`, `[1,`, `[1`, `[`} {
			t.Run(json, func(t *testing.T) {
				var p ondemand.Parser
				doc, err := p.Iterate([]byte(json))
				if err != nil {
					t.Fatalf("Iterate: %v", err)
				}
				arrayErrorAssertIterateValue(t, doc.Root(), nil,
					[]sj.Code{sj.CodeIncompleteArrayOrObject})
			})
		}
	})

	t.Run("array_iterate_error", func(t *testing.T) {
		for _, tc := range []struct {
			json   string
			values []int64
			errors []sj.Code
		}{
			{`{ "a": [1 1] }`, []int64{1}, []sj.Code{sj.CodeTape}},
			{`{ "a": [1,,1] }`, []int64{1}, []sj.Code{sj.CodeIncorrectType, sj.CodeTape}},
			{`{ "a": [1,,] }`, []int64{1}, []sj.Code{sj.CodeIncorrectType, sj.CodeTape}},
			{`{ "a": [,] }`, nil, []sj.Code{sj.CodeIncorrectType, sj.CodeTape}},
			{`{ "a": [,,] }`, nil, []sj.Code{sj.CodeIncorrectType, sj.CodeTape}},
		} {
			t.Run(tc.json, func(t *testing.T) {
				arrayErrorAssertIterate(t, arrayErrorField(t, tc.json, "a"), tc.values, tc.errors)
			})
		}
	})

	t.Run("array_iterate_unclosed_error", func(t *testing.T) {
		for _, json := range []string{
			`{ "a": [,)`, `{ "a": [,,)`, `{ "a": [1 )`,
			`{ "a": [1,)`, `{ "a": [1)`, `{ "a": [)`,
		} {
			t.Run(json, func(t *testing.T) {
				var p ondemand.Parser
				doc, err := p.Iterate([]byte(json))
				if err != nil {
					t.Fatalf("Iterate: %v", err)
				}
				val, err := doc.FindField("a")
				if err != nil {
					t.Fatalf("FindField(a): %v", err)
				}
				arrayErrorAssertIterateValue(t, val, nil,
					[]sj.Code{sj.CodeIncompleteArrayOrObject})
			})
		}
	})

	t.Run("array_iterate_incomplete_error", func(t *testing.T) {
		// The C++ SIMDJSON_CHECK_EOF default is the branch that expects
		// INCOMPLETE_ARRAY_OR_OBJECT. SIMDJSON_ALLOW_TRAILING_COMMAS is off.
		for _, tc := range []struct {
			json   string
			values []int64
			errors []sj.Code
		}{
			{`[ [1] `, []int64{1}, []sj.Code{sj.CodeIncompleteArrayOrObject}},
			{`[ [1,]`, []int64{1}, []sj.Code{sj.CodeIncorrectType, sj.CodeTape}},
			{`[ [1]`, []int64{1}, []sj.Code{sj.CodeIncompleteArrayOrObject}},
			{`[ []`, nil, []sj.Code{sj.CodeIncompleteArrayOrObject}},
		} {
			t.Run(tc.json, func(t *testing.T) {
				var p ondemand.Parser
				doc, err := p.Iterate([]byte(tc.json))
				if err != nil {
					t.Fatalf("Iterate: %v", err)
				}
				root, err := doc.Root().Array()
				if err != nil {
					t.Fatalf("Array: %v", err)
				}
				inner, err := root.At(0)
				if err != nil {
					t.Fatalf("At(0): %v", err)
				}
				arr, err := inner.Array()
				if err != nil {
					t.Fatalf("inner Array: %v", err)
				}
				arrayErrorAssertIterate(t, arr, tc.values, tc.errors)
			})
		}
	})

	// The remaining C++ functions are gated by SIMDJSON_DEVELOPMENT_CHECKS.
	// Go has no equivalent check mode, but the iteration errors it does
	// report are observable, so the cases below keep the C++ expectations.
	t.Run("out_of_order_array_iteration_error", func(t *testing.T) {
		var p ondemand.Parser
		doc, err := p.Iterate([]byte(`[ [ 1, 2 ] ]`))
		if err != nil {
			t.Fatal(err)
		}
		root, err := doc.Root().Array()
		if err != nil {
			t.Fatal(err)
		}
		val, ok, err := root.Next()
		if err != nil || !ok {
			t.Fatalf("outer Next = %v, %v", ok, err)
		}
		arr, err := val.Array()
		if err != nil {
			t.Fatal(err)
		}
		for {
			_, ok, err := arr.Next()
			if err != nil {
				t.Fatalf("inner Next: %v", err)
			}
			if !ok {
				break
			}
		}
		_, _, err = arr.Next()
		if got := sj.CodeOf(err); got != sj.CodeOutOfOrderIteration {
			t.Errorf("iteration after end = %v (code %v), want OUT_OF_ORDER_ITERATION", err, got)
		}
	})

	t.Run("out_of_order_top_level_array_iteration_error", func(t *testing.T) {
		var p ondemand.Parser
		doc, err := p.Iterate([]byte(`[ 1, 2 ]`))
		if err != nil {
			t.Fatal(err)
		}
		arr, err := doc.Root().Array()
		if err != nil {
			t.Fatal(err)
		}
		for {
			_, ok, err := arr.Next()
			if err != nil {
				t.Fatalf("Next: %v", err)
			}
			if !ok {
				break
			}
		}
		_, _, err = arr.Next()
		if got := sj.CodeOf(err); got != sj.CodeOutOfOrderIteration {
			t.Errorf("iteration after end = %v (code %v), want OUT_OF_ORDER_ITERATION", err, got)
		}
	})

	t.Run("reentrant_array_access_during_iteration_error", func(t *testing.T) {
		checks := []struct {
			name string
			call func(ondemand.Array) error
		}{
			{"at mid-loop", func(a ondemand.Array) error { _, err := a.At(1); return err }},
			{"count_elements mid-loop", func(a ondemand.Array) (err error) {
				_, err = a.CountElements()
				return err
			}},
			{"reset mid-loop", func(a ondemand.Array) error { return a.Reset() }},
		}
		for _, c := range checks {
			t.Run(c.name, func(t *testing.T) {
				var p ondemand.Parser
				doc, err := p.Iterate([]byte(`[ 1, 2, 3 ]`))
				if err != nil {
					t.Fatal(err)
				}
				arr, err := doc.Root().Array()
				if err != nil {
					t.Fatal(err)
				}
				_, ok, err := arr.Next()
				if err != nil || !ok {
					t.Fatalf("Next = %v, %v", ok, err)
				}
				if got := sj.CodeOf(c.call(arr)); got != sj.CodeOutOfOrderIteration {
					t.Errorf("mid-loop call code = %v, want OUT_OF_ORDER_ITERATION", got)
				}
			})
		}
		t.Run("usable again after the loop", func(t *testing.T) {
			var p ondemand.Parser
			doc, err := p.Iterate([]byte(`[ 1, 2, 3 ]`))
			if err != nil {
				t.Fatal(err)
			}
			arr, err := doc.Root().Array()
			if err != nil {
				t.Fatal(err)
			}
			for {
				_, ok, err := arr.Next()
				if err != nil {
					t.Fatal(err)
				}
				if !ok {
					break
				}
			}
			if err := arr.Reset(); err != nil {
				t.Errorf("Reset: %v", err)
			}
			if count, err := arr.CountElements(); err != nil || count != 3 {
				t.Errorf("CountElements = %d, %v; want 3", count, err)
			}
		})
	})
}
