//nolint:lll // Verbatim C++ JSON inputs and long test tables.
package ondemand_test

import (
	"strconv"
	"testing"

	"github.com/sleepingeight/sj"
	"github.com/sleepingeight/sj/ondemand"
)

// This file mirrors tests/ondemand/ondemand_object_error_tests.cpp. The C++
// assert_iterate_object template collapses to objectErrorAssertIterate; result
// wrappers and exceptions collapse to Go's (value, error) API.

// objectErrorAssertIterate walks obj and checks expected keys and values first,
// then expected error codes. A Next error counts as one field result and ends
// the walk.
func objectErrorAssertIterate(
	t *testing.T,
	obj ondemand.Object,
	expectedKeys []string,
	expected []int64,
	expectedErrors []sj.Code,
) {
	t.Helper()
	count := 0
	for {
		field, ok, err := obj.Next()
		if err != nil {
			if count < len(expected) {
				t.Errorf("field %d: error %v, want success", count, err)
			} else if count-len(expected) >= len(expectedErrors) {
				t.Errorf("field %d: extra error %v", count, err)
			} else if got, want := sj.CodeOf(err), expectedErrors[count-len(expected)]; got != want {
				t.Errorf("field %d: error code %v, want %v", count, got, want)
			}
			count++
			break
		}
		if !ok {
			break
		}
		if count < len(expected) {
			got, err := field.Val.Int64()
			if err != nil {
				t.Errorf("field %d: %v, want success %d", count, err, expected[count])
			} else if got != expected[count] {
				t.Errorf("field %d = %d, want %d", count, got, expected[count])
			}
			if key := field.EscapedKey(); key != expectedKeys[count] {
				t.Errorf("field %d key = %q, want %q", count, key, expectedKeys[count])
			}
		} else {
			_, err := field.Val.Int64()
			if count-len(expected) >= len(expectedErrors) {
				t.Errorf("field %d: extra result (error %v)", count, err)
			} else if got, want := sj.CodeOf(err), expectedErrors[count-len(expected)]; got != want {
				t.Errorf("field %d: error code %v (%v), want %v", count, got, err, want)
			}
		}
		count++
	}
	if want := len(expected) + len(expectedErrors); count != want {
		t.Errorf("fields = %d, want %d", count, want)
	}
}

// objectErrorStringOf reads a field value as a string, keeping a lookup error.
func objectErrorStringOf(v ondemand.Value, err error) error {
	if err != nil {
		return err
	}
	_, err = v.String()
	return err
}

// objectErrorAssertIterateValue handles a C++ range-for over a value: the Go
// Object() conversion can fail before iteration starts, and C++ reports that as
// the first field error.
func objectErrorAssertIterateValue(
	t *testing.T,
	val ondemand.Value,
	expectedKeys []string,
	expected []int64,
	expectedErrors []sj.Code,
) {
	t.Helper()
	obj, err := val.Object()
	if err != nil {
		if len(expected) != 0 || len(expectedErrors) == 0 {
			t.Errorf("Object() = %v, want success", err)
			return
		}
		if got := sj.CodeOf(err); got != expectedErrors[0] {
			t.Errorf("first error code %v (%v), want %v", got, err, expectedErrors[0])
		}
		if extra := expectedErrors[1:]; len(extra) != 0 {
			t.Errorf("Object() failed early; %d expected errors not checked", len(extra))
		}
		return
	}
	objectErrorAssertIterate(t, obj, expectedKeys, expected, expectedErrors)
}

func objectErrorRoot(t *testing.T, input string) ondemand.Object {
	t.Helper()
	var p ondemand.Parser
	doc, err := p.Iterate([]byte(input))
	if err != nil {
		t.Fatalf("Iterate(%q): %v", input, err)
	}
	obj, err := doc.Root().Object()
	if err != nil {
		t.Fatalf("Object on %q: %v", input, err)
	}
	return obj
}

func TestOnDemandObjectErrorParity(t *testing.T) {
	t.Run("object_iterate_error", func(t *testing.T) {
		for _, tc := range []struct {
			json   string
			keys   []string
			values []int64
			errors []sj.Code
		}{
			{`{ "a"  1, "b": 2 }`, nil, nil, []sj.Code{sj.CodeTape}},
			{`{    : 1, "b": 2 }`, nil, nil, []sj.Code{sj.CodeTape}},
			{`{ "a":  , "b": 2 }`, nil, nil, []sj.Code{sj.CodeIncorrectType, sj.CodeTape}},
			{`{ "a": 1  "b": 2 }`, []string{"a"}, []int64{1}, []sj.Code{sj.CodeTape}},
		} {
			t.Run(tc.json, func(t *testing.T) {
				objectErrorAssertIterate(
					t,
					objectErrorRoot(t, tc.json),
					tc.keys,
					tc.values,
					tc.errors,
				)
			})
		}
	})

	t.Run("object_iterate_wrong_key_type_error", func(t *testing.T) {
		for _, json := range []string{
			`{ 1:   1, "b": 2 }`, `{ true: 1, "b": 2 }`, `{ false: 1, "b": 2 }`,
			`{ null: 1, "b": 2 }`, `{ []:  1, "b": 2 }`, `{ {}:  1, "b": 2 }`,
		} {
			t.Run(json, func(t *testing.T) {
				objectErrorAssertIterate(
					t,
					objectErrorRoot(t, json),
					nil,
					nil,
					[]sj.Code{sj.CodeTape},
				)
			})
		}
	})

	t.Run("object_iterate_unclosed_error", func(t *testing.T) {
		for _, json := range []string{
			`{ "a": 1,         `, `{ "a": 1          `, `{ "a":            `,
			`{ "a"             `, `{                 `,
		} {
			t.Run(json, func(t *testing.T) {
				var p ondemand.Parser
				doc, err := p.Iterate([]byte(json))
				if err != nil {
					t.Fatalf("Iterate: %v", err)
				}
				objectErrorAssertIterateValue(t, doc.Root(), nil, nil,
					[]sj.Code{sj.CodeIncompleteArrayOrObject})
			})
		}
	})

	// object_iterate_incomplete_error is defined in C++ but is not called by
	// its run(), so it is not ported. The reference binary does not run it.

	t.Run("object_lookup_error", func(t *testing.T) {
		for _, tc := range []struct {
			json string
			code sj.Code
		}{
			{`{ "a"  1, "b": 2 }`, sj.CodeTape},
			{`{    : 1, "b": 2 }`, sj.CodeTape},
			{`{ "a":  , "b": 2 }`, sj.CodeOK},
			{`{ "a": 1  "b": 2 }`, sj.CodeOK},
		} {
			t.Run(tc.json, func(t *testing.T) {
				var p ondemand.Parser
				doc, err := p.Iterate([]byte(tc.json))
				if err != nil {
					t.Fatalf("Iterate: %v", err)
				}
				_, err = doc.FindField("a")
				if got := sj.CodeOf(err); got != tc.code {
					t.Errorf("doc[a] = %v (code %v), want %v", err, got, tc.code)
				}
			})
		}
	})

	t.Run("object_lookup_unclosed_error", func(t *testing.T) {
		for _, json := range []string{`{ "a":            `, `{ "a"             `, `{                 `} {
			t.Run(json, func(t *testing.T) {
				var p ondemand.Parser
				doc, err := p.Iterate([]byte(json))
				if err != nil {
					t.Fatalf("Iterate: %v", err)
				}
				_, err = doc.FindField("a")
				if got := sj.CodeOf(err); got != sj.CodeIncompleteArrayOrObject {
					t.Errorf("doc[a] = %v (code %v), want INCOMPLETE_ARRAY_OR_OBJECT", err, got)
				}
			})
		}
	})

	t.Run("object_lookup_miss_error", func(t *testing.T) {
		for _, json := range []string{
			`{ "a"  1, "b": 2 }`, `{    : 1, "b": 2 }`,
			`{ "a":  , "b": 2 }`, `{ "a": 1  "b": 2 }`,
		} {
			t.Run(json, func(t *testing.T) {
				var p ondemand.Parser
				doc, err := p.Iterate([]byte(json))
				if err != nil {
					t.Fatalf("Iterate: %v", err)
				}
				_, err = doc.FindField("b")
				if got := sj.CodeOf(err); got != sj.CodeTape {
					t.Errorf("doc[b] = %v (code %v), want TAPE_ERROR", err, got)
				}
			})
		}
	})

	t.Run("object_lookup_miss_wrong_key_type_error", func(t *testing.T) {
		for _, json := range []string{
			`{ 1:   1, "b": 2 }`, `{ true: 1, "b": 2 }`, `{ false: 1, "b": 2 }`,
			`{ null: 1, "b": 2 }`, `{ []:  1, "b": 2 }`, `{ {}:  1, "b": 2 }`,
		} {
			t.Run(json, func(t *testing.T) {
				var p ondemand.Parser
				doc, err := p.Iterate([]byte(json))
				if err != nil {
					t.Fatalf("Iterate: %v", err)
				}
				_, err = doc.FindField("b")
				if got := sj.CodeOf(err); got != sj.CodeTape {
					t.Errorf("doc[b] = %v (code %v), want TAPE_ERROR", err, got)
				}
			})
		}
	})

	t.Run("object_lookup_miss_unclosed_error", func(t *testing.T) {
		for _, json := range []string{
			`{ "a": 1,         `, `{ "a": 1          `, `{ "a":            `,
			`{ "a"             `, `{                 `,
		} {
			t.Run(json, func(t *testing.T) {
				var p ondemand.Parser
				doc, err := p.Iterate([]byte(json))
				if err != nil {
					t.Fatalf("Iterate: %v", err)
				}
				_, err = doc.FindField("b")
				if got := sj.CodeOf(err); got != sj.CodeIncompleteArrayOrObject {
					t.Errorf("doc[b] = %v (code %v), want INCOMPLETE_ARRAY_OR_OBJECT", err, got)
				}
			})
		}
	})

	t.Run("object_lookup_miss_next_error", func(t *testing.T) {
		var p ondemand.Parser
		doc, err := p.Iterate([]byte(`{ "a": 1  "b": 2 }`))
		if err != nil {
			t.Fatal(err)
		}
		obj, err := doc.Root().Object()
		if err != nil {
			t.Fatal(err)
		}
		if v, err := obj.FindField("a"); err != nil {
			t.Errorf("obj[a]: %v", err)
		} else if n, err := v.Int64(); err != nil || n != 1 {
			t.Errorf("obj[a] = %d, %v; want 1", n, err)
		}
		if _, err := obj.FindField("b"); sj.CodeOf(err) != sj.CodeTape {
			t.Errorf("obj[b] = %v, want TAPE_ERROR", err)
		}
	})

	t.Run("object_not_starting_with_key_error", func(t *testing.T) {
		for _, first := range []string{"4", "true", "null", `"x"`, "[1]", "{}"} {
			isString := first[0] == '"'
			json := `{"a":{` + first + `,"b":"inner"},"b":"outer"}`
			t.Run(json, func(t *testing.T) {
				var p ondemand.Parser
				doc, err := p.Iterate([]byte(json))
				if err != nil {
					t.Fatal(err)
				}
				if isString {
					inner, err := doc.FindField("a")
					if err != nil {
						t.Fatalf("doc[a]: %v", err)
					}
					a, err := inner.Object()
					if err != nil {
						t.Fatalf("doc[a].Object: %v", err)
					}
					if _, err := a.FindField("b"); sj.CodeOf(err) != sj.CodeTape {
						t.Errorf("a[b] = %v, want TAPE_ERROR", err)
					}
				} else {
					inner, err := doc.FindField("a")
					if err == nil {
						_, err = inner.Object()
					}
					if sj.CodeOf(err) != sj.CodeTape {
						t.Errorf("doc[a].Object = %v, want TAPE_ERROR", err)
					}
				}
				if _, err := doc.FindField("b"); err == nil {
					t.Error("doc[b] succeeded, want an error")
				}
			})

			nested := `{"p":{"a":{` + first + `,"b":"inner"},"b":"middle"},"b":"outer"}`
			t.Run(nested, func(t *testing.T) {
				var p ondemand.Parser
				doc, err := p.Iterate([]byte(nested))
				if err != nil {
					t.Fatal(err)
				}
				pa, err := doc.FindField("p")
				if err != nil {
					t.Fatal(err)
				}
				a, err := pa.FindField("a")
				if err != nil {
					t.Fatal(err)
				}
				if _, err := a.Object(); !isString && sj.CodeOf(err) != sj.CodeTape {
					t.Errorf("p.a.Object = %v, want TAPE_ERROR", err)
				}
				if _, err := doc.FindField("b"); err == nil {
					t.Error("doc[b] succeeded, want an error")
				}
			})

			t.Run("raw/"+json, func(t *testing.T) {
				var p ondemand.Parser
				doc, err := p.Iterate([]byte(json))
				if err != nil {
					t.Fatal(err)
				}
				if av, err := doc.FindField("a"); err == nil {
					if _, err := av.RawJSON(); sj.CodeOf(err) != sj.CodeTape {
						t.Errorf("doc[a].raw_json = %v, want TAPE_ERROR", err)
					}
				}
				if _, err := doc.FindField("b"); err == nil {
					t.Error("doc[b] succeeded, want an error")
				}
			})
		}
	})

	t.Run("skip_value_followed_by_colon_error", func(t *testing.T) {
		for _, key := range []string{"b", "zz"} {
			for _, json := range []string{
				`{"p":{"k":"v":1},"b":"WRONG"}`,
				`{"p":{"a":{"x":"v":1}},"b":"WRONG"}`,
				`{"p":{"a":["v":1]},"b":"WRONG"}`,
				`{"p":{"a":[1,"v":1]},"b":"WRONG"}`,
			} {
				t.Run(key+"/"+json, func(t *testing.T) {
					var p ondemand.Parser
					doc, err := p.Iterate([]byte(json))
					if err != nil {
						t.Fatal(err)
					}
					pv, err := doc.FindField("p")
					if err != nil {
						t.Fatal(err)
					}
					obj, err := pv.Object()
					if err != nil {
						t.Fatal(err)
					}
					switch json {
					case `{"p":{"k":"v":1},"b":"WRONG"}`:
						if _, err := obj.FindField("k"); err != nil {
							t.Fatal(err)
						}
					case `{"p":{"a":{"x":"v":1}},"b":"WRONG"}`:
						av, err := obj.FindField("a")
						if err != nil {
							t.Fatal(err)
						}
						a, err := av.Object()
						if err != nil {
							t.Fatal(err)
						}
						if _, err := a.FindField("x"); err != nil {
							t.Fatal(err)
						}
					case `{"p":{"a":["v":1]},"b":"WRONG"}`:
						av, err := obj.FindField("a")
						if err != nil {
							t.Fatal(err)
						}
						if _, err := av.Array(); err != nil {
							t.Fatal(err)
						}
					default:
						av, err := obj.FindField("a")
						if err != nil {
							t.Fatal(err)
						}
						arr, err := av.Array()
						if err != nil {
							t.Fatal(err)
						}
						el, ok, err := arr.Next()
						if err != nil || !ok {
							t.Fatalf("Next = %v, %v", ok, err)
						}
						if n, err := el.Int64(); err != nil || n != 1 {
							t.Fatalf("element = %d, %v", n, err)
						}
						if _, ok, _ := arr.Next(); !ok {
							t.Fatal("second element missing")
						}
					}
					if err := objectErrorStringOf(obj.FindField(key)); err == nil {
						t.Errorf("p[%q].String succeeded, want an error", key)
					}
				})
			}
		}
	})

	t.Run("skip_missing_value_error", func(t *testing.T) {
		for _, json := range []string{
			`{"p":{"a":,"x":1},"b":"WRONG"}`,
			`{"p":{"a"::{"x":1}},"b":"WRONG"}`,
			`{"p":{"a":},"b":"WRONG"}`,
			`{"p":{"a":[1,,2]},"b":"WRONG"}`,
		} {
			for _, key := range []string{"b", "zz"} {
				t.Run(key+"/"+json, func(t *testing.T) {
					var p ondemand.Parser
					doc, err := p.Iterate([]byte(json))
					if err != nil {
						t.Fatal(err)
					}
					pv, err := doc.FindField("p")
					if err != nil {
						t.Fatal(err)
					}
					obj, err := pv.Object()
					if err != nil {
						t.Fatal(err)
					}
					av, _ := obj.FindField("a")
					if arr, err := av.Array(); err == nil {
						if el, ok, err := arr.Next(); ok && err == nil {
							if _, err := el.Int64(); err != nil {
								t.Logf("first element: %v", err)
							}
							_, _, _ = arr.Next()
						}
					}
					if err := objectErrorStringOf(obj.FindField(key)); err == nil {
						t.Errorf("p[%q].String succeeded, want an error", key)
					}
				})
			}
		}
	})

	t.Run("lookup_after_missing_value_error", func(t *testing.T) {
		var p ondemand.Parser
		doc, err := p.Iterate([]byte(`{"o":{"p":{"c":,"x":1}},"b":"WRONG"}`))
		if err != nil {
			t.Fatal(err)
		}
		ov, err := doc.FindField("o")
		if err != nil {
			t.Fatal(err)
		}
		o, err := ov.Object()
		if err != nil {
			t.Fatal(err)
		}
		pv, err := o.FindField("p")
		if err != nil {
			t.Fatal(err)
		}
		pp, err := pv.Object()
		if err != nil {
			t.Fatal(err)
		}
		if err := objectErrorStringOf(pp.FindField("zz")); sj.CodeOf(err) != sj.CodeTape {
			t.Errorf("p[zz] = %v, want TAPE_ERROR", err)
		}
		if err := objectErrorStringOf(o.FindField("b")); err == nil {
			t.Error("o[b] succeeded, want an error")
		}
		if err := objectErrorStringOf(doc.FindField("b")); err == nil {
			t.Error("doc[b] succeeded, want an error")
		}
	})

	t.Run("skip_after_missing_comma_error", func(t *testing.T) {
		for _, json := range []string{
			`{"p":{"a":"x" 1,"c":"WRONG"},"c":"right"}`,
			`{"p":{"a":"x" "y","c":"WRONG"},"c":"right"}`,
			`{"p":{"a":"x" {"q":1},"c":"WRONG"},"c":"right"}`,
			`{"p":{"a":"x" [1],"c":"WRONG"},"c":"right"}`,
			`{"p":{"a":"x" true},"c":"right"}`,
		} {
			for _, key := range []string{"c", "zz"} {
				t.Run(key+"/"+json, func(t *testing.T) {
					var p ondemand.Parser
					doc, err := p.Iterate([]byte(json))
					if err != nil {
						t.Fatal(err)
					}
					pv, err := doc.FindField("p")
					if err != nil {
						t.Fatal(err)
					}
					obj, err := pv.Object()
					if err != nil {
						t.Fatal(err)
					}
					if err := objectErrorStringOf(obj.FindField("a")); err != nil {
						t.Fatalf("p[a]: %v", err)
					}
					if err := objectErrorStringOf(
						doc.FindField(key),
					); sj.CodeOf(
						err,
					) != sj.CodeTape {
						t.Errorf("doc[%q] = %v, want TAPE_ERROR", key, err)
					}
				})
			}
		}
	})

	t.Run("skip_object_after_comma", func(t *testing.T) {
		json := `{"p":{"a":{"x":1,"y":[2],"z":"s"},"b":"right"},"b":"WRONG"}`
		for stop := 1; stop <= 3; stop++ {
			t.Run("stop"+strconv.Itoa(stop), func(t *testing.T) {
				var p ondemand.Parser
				doc, err := p.Iterate([]byte(json))
				if err != nil {
					t.Fatal(err)
				}
				pv, err := doc.FindField("p")
				if err != nil {
					t.Fatal(err)
				}
				po, err := pv.Object()
				if err != nil {
					t.Fatal(err)
				}
				av, err := po.FindField("a")
				if err != nil {
					t.Fatal(err)
				}
				a, err := av.Object()
				if err != nil {
					t.Fatal(err)
				}
				for i := 0; i < stop; i++ {
					field, ok, err := a.Next()
					if err != nil || !ok {
						t.Fatalf("field %d = %v, %v", i, ok, err)
					}
					if _, err := field.Val.RawJSON(); err != nil {
						t.Errorf("field %d raw: %v", i, err)
					}
				}
				bv, err := po.FindField("b")
				if err != nil {
					t.Fatalf("p[b]: %v", err)
				}
				if s, err := bv.String(); err != nil || s != "right" {
					t.Errorf("p[b] = %q, %v; want right", s, err)
				}
			})
		}
	})

	t.Run("out_of_order_object_iteration_error", func(t *testing.T) {
		var p ondemand.Parser
		doc, err := p.Iterate([]byte(`[ { "x": 1, "y": 2 } ]`))
		if err != nil {
			t.Fatal(err)
		}
		root, err := doc.Root().Array()
		if err != nil {
			t.Fatal(err)
		}
		el, ok, err := root.Next()
		if err != nil || !ok {
			t.Fatalf("Next = %v, %v", ok, err)
		}
		obj, err := el.Object()
		if err != nil {
			t.Fatal(err)
		}
		for {
			_, ok, err := obj.Next()
			if err != nil {
				t.Fatalf("Next: %v", err)
			}
			if !ok {
				break
			}
		}
		_, _, err = obj.Next()
		if got := sj.CodeOf(err); got != sj.CodeOutOfOrderIteration {
			t.Errorf("iteration after end code = %v, want OUT_OF_ORDER_ITERATION", got)
		}
	})

	t.Run("out_of_order_top_level_object_iteration_error", func(t *testing.T) {
		var p ondemand.Parser
		doc, err := p.Iterate([]byte(`{ "x": 1, "y": 2 }`))
		if err != nil {
			t.Fatal(err)
		}
		obj, err := doc.Root().Object()
		if err != nil {
			t.Fatal(err)
		}
		for {
			_, ok, err := obj.Next()
			if err != nil {
				t.Fatalf("Next: %v", err)
			}
			if !ok {
				break
			}
		}
		_, _, err = obj.Next()
		if got := sj.CodeOf(err); got != sj.CodeOutOfOrderIteration {
			t.Errorf("iteration after end code = %v, want OUT_OF_ORDER_ITERATION", got)
		}
	})

	t.Run("reentrant_object_access_during_iteration_error", func(t *testing.T) {
		checks := []struct {
			name string
			call func(ondemand.Object) error
		}{
			{"operator[] mid-loop", func(o ondemand.Object) error {
				_, err := o.FindField("x")
				return err
			}},
			{"find_field mid-loop", func(o ondemand.Object) error {
				_, err := o.FindField("y")
				return err
			}},
			{"reset mid-loop", func(o ondemand.Object) error { return o.Reset() }},
		}
		for _, c := range checks {
			t.Run(c.name, func(t *testing.T) {
				var p ondemand.Parser
				doc, err := p.Iterate([]byte(`{ "x": 1, "y": 2 }`))
				if err != nil {
					t.Fatal(err)
				}
				obj, err := doc.Root().Object()
				if err != nil {
					t.Fatal(err)
				}
				if _, ok, err := obj.Next(); err != nil || !ok {
					t.Fatalf("Next = %v, %v", ok, err)
				}
				if got := sj.CodeOf(c.call(obj)); got != sj.CodeOutOfOrderIteration {
					t.Errorf("mid-loop call code = %v, want OUT_OF_ORDER_ITERATION", got)
				}
			})
		}
	})

	t.Run("string_value_consumed_twice_error", func(t *testing.T) {
		long := make([]byte, 5000)
		for i := range long {
			long[i] = 'z'
		}
		var p ondemand.Parser
		doc, err := p.Iterate([]byte(`{"long": "` + string(long) + `"}`))
		if err != nil {
			t.Fatal(err)
		}
		val, err := doc.FindField("long")
		if err != nil {
			t.Fatal(err)
		}
		first, err := val.String()
		if err != nil || len(first) != 5000 {
			t.Fatalf("first String = %d, %v", len(first), err)
		}
		if _, err := val.String(); sj.CodeOf(err) != sj.CodeOutOfOrderIteration {
			t.Errorf("second String = %v, want OUT_OF_ORDER_ITERATION", err)
		}
		if _, err := val.StringBytes(); sj.CodeOf(err) != sj.CodeOutOfOrderIteration {
			t.Errorf("StringBytes after String = %v, want OUT_OF_ORDER_ITERATION", err)
		}
	})
}
