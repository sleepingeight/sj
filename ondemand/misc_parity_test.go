//nolint:lll // Verbatim C++ JSON inputs and long test tables.
package ondemand_test

import (
	"testing"

	"github.com/sleepingeight/sj"
	"github.com/sleepingeight/sj/ondemand"
)

// This file mirrors tests/ondemand/ondemand_misc_tests.cpp. Cases that need
// C++-only APIs (wobbly strings, raw_json_string::is_free_from_unescaped_quote,
// exceptions, NaN/Inf support) are classified in the audit.

func miscRequireCode(t *testing.T, err error, want sj.Code, label string) {
	t.Helper()
	if got := sj.CodeOf(err); got != want {
		t.Errorf("%s = %v (code %v), want %v", label, err, got, want)
	}
}

func miscDoc(t *testing.T, p *ondemand.Parser, input string) *ondemand.Document {
	t.Helper()
	doc, err := p.Iterate([]byte(input))
	if err != nil {
		t.Fatalf("Iterate(%q): %v", input, err)
	}
	return doc
}

func TestOnDemandMiscParity(t *testing.T) {
	t.Run("issue2354", func(t *testing.T) {
		var p ondemand.Parser
		doc := miscDoc(t, &p, "true   ")
		if b, err := doc.Bool(); err != nil || !b {
			t.Errorf("get_bool = %v, %v; want true", b, err)
		}
	})

	t.Run("issue2355", func(t *testing.T) {
		var p ondemand.Parser
		doc := miscDoc(t, &p, `["extra close"]]`)
		arr, err := doc.Root().Array()
		if err != nil {
			t.Fatalf("get_array: %v", err)
		}
		for {
			val, ok, err := arr.Next()
			if err != nil {
				t.Fatalf("Next: %v", err)
			}
			if !ok {
				break
			}
			s, err := val.String()
			if err != nil {
				t.Fatalf("get_string: %v", err)
			}
			if s != "extra close" {
				t.Errorf("string = %q, want extra close", s)
			}
		}
		if doc.AtEnd() {
			t.Error("doc.at_end() = true, want false")
		}
	})

	t.Run("issue1981_success", func(t *testing.T) {
		var p ondemand.Parser
		doc := miscDoc(t, &p, `false`)
		if b, err := doc.Bool(); err != nil || b {
			t.Errorf("get_bool = %v, %v; want false", b, err)
		}
	})

	t.Run("skipbom", func(t *testing.T) {
		var p ondemand.Parser
		doc := miscDoc(t, &p, "\xef\xbb\xbf false")
		if b, err := doc.Bool(); err != nil || b {
			t.Errorf("get_bool = %v, %v; want false", b, err)
		}
	})

	t.Run("issue1981_failure", func(t *testing.T) {
		var p ondemand.Parser
		doc := miscDoc(t, &p, `falseA`)
		_, err := doc.Bool()
		miscRequireCode(t, err, sj.CodeIncorrectType, "get_bool")
	})

	t.Run("root_bool_rejects_invalid_fifth_char", func(t *testing.T) {
		for _, bad := range []string{"falsx", "fals1", "fals "} {
			var p ondemand.Parser
			doc := miscDoc(t, &p, bad)
			_, err := doc.Bool()
			miscRequireCode(t, err, sj.CodeIncorrectType, "get_bool("+bad+")")
		}
	})

	t.Run("test_get_value", func(t *testing.T) {
		var p ondemand.Parser
		doc := miscDoc(t, &p, `{"a":[[1,null,3.0],["a","b",true],[10000000000,2,3]]}`)
		val := doc.Root()
		obj, err := val.Object()
		if err != nil {
			t.Fatalf("get_object: %v", err)
		}
		av, err := obj.FindField("a")
		if err != nil {
			t.Fatalf("obj[a]: %v", err)
		}
		arr, err := av.Array()
		if err != nil {
			t.Fatalf("get_array: %v", err)
		}
		if n, err := arr.CountElements(); err != nil || n != 3 {
			t.Errorf("count_elements = %d, %v; want 3", n, err)
		}
	})

	t.Run("scalar_getters_on_root_container_value", func(t *testing.T) {
		type getter func(ondemand.Value) error
		getters := []struct {
			name string
			call getter
		}{
			{"get_uint64", func(v ondemand.Value) error { _, err := v.Uint64(); return err }},
			{
				"get_uint64_in_string",
				func(v ondemand.Value) error { _, err := v.Uint64InString(); return err },
			},
			{"get_int64", func(v ondemand.Value) error { _, err := v.Int64(); return err }},
			{
				"get_int64_in_string",
				func(v ondemand.Value) error { _, err := v.Int64InString(); return err },
			},
			{"get_double", func(v ondemand.Value) error { _, err := v.Float64(); return err }},
			{
				"get_double_in_string",
				func(v ondemand.Value) error { _, err := v.Float64InString(); return err },
			},
			{"get_float", func(v ondemand.Value) error { _, err := v.Float32(); return err }},
			{"get_bool", func(v ondemand.Value) error { _, err := v.Bool(); return err }},
			{"get_string", func(v ondemand.Value) error { _, err := v.String(); return err }},
		}
		for _, input := range []string{`[1,"a",true,null]`, `{"a":1,"b":"c"}`} {
			for _, g := range getters {
				t.Run(g.name+"/"+input, func(t *testing.T) {
					var p ondemand.Parser
					doc := miscDoc(t, &p, input)
					val := doc.Root()
					if err := g.call(val); sj.CodeOf(err) != sj.CodeIncorrectType {
						t.Errorf("%s = %v, want INCORRECT_TYPE", g.name, err)
					}
					if typ, err := val.Type(); err != nil {
						t.Errorf("type after getter: %v", err)
					} else if typ == ondemand.TypeArray {
						if n, err := val.Array(); err != nil {
							t.Errorf("count_elements: %v", err)
						} else if c, err := n.CountElements(); err != nil || c != 4 {
							t.Errorf("count_elements = %d, %v; want 4", c, err)
						}
					} else {
						obj, err := val.Object()
						if err != nil {
							t.Errorf("count_fields: %v", err)
						} else if c, err := obj.CountFields(); err != nil || c != 2 {
							t.Errorf("count_fields = %d, %v; want 2", c, err)
						}
					}
				})
			}
			t.Run("is_null/"+input, func(t *testing.T) {
				var p ondemand.Parser
				doc := miscDoc(t, &p, input)
				if b, err := doc.Root().IsNull(); err != nil || b {
					t.Errorf("is_null = %v, %v; want false", b, err)
				}
			})
			t.Run("get_number/"+input, func(t *testing.T) {
				var p ondemand.Parser
				doc := miscDoc(t, &p, input)
				_, err := doc.Root().Number()
				miscRequireCode(t, err, sj.CodeNumber, "get_number")
			})
			t.Run("is_integer/"+input, func(t *testing.T) {
				var p ondemand.Parser
				doc := miscDoc(t, &p, input)
				_, err := doc.Root().IsInteger()
				miscRequireCode(t, err, sj.CodeNumber, "is_integer")
			})
			t.Run("get_number_type/"+input, func(t *testing.T) {
				var p ondemand.Parser
				doc := miscDoc(t, &p, input)
				_, err := doc.Root().NumberType()
				miscRequireCode(t, err, sj.CodeNumber, "get_number_type")
			})
			t.Run("is_negative/"+input, func(t *testing.T) {
				var p ondemand.Parser
				doc := miscDoc(t, &p, input)
				if doc.Root().IsNegative() {
					t.Error("is_negative = true, want false")
				}
			})
		}
	})

	t.Run("issue1661a", func(t *testing.T) {
		var p ondemand.Parser
		doc := miscDoc(t, &p, `{"":],"global-groups":[[]}}`)
		_, err := doc.FindField("global-groups")
		miscRequireCode(t, err, sj.CodeTape, "doc[global-groups]")
	})

	t.Run("doc_ref", func(t *testing.T) {
		// The C++ document_reference wrapper collapses to the document.
		var p ondemand.Parser
		doc := miscDoc(t, &p, `{"":2,"v":[]}`)
		arr, err := doc.FindField("v")
		if err != nil {
			t.Fatalf("ref[v]: %v", err)
		}
		typ, err := arr.Type()
		if err != nil || typ != ondemand.TypeArray {
			t.Errorf("type = %v, %v; want array", typ, err)
		}
	})

	t.Run("issue_uffff", func(t *testing.T) {
		var p ondemand.Parser
		doc := miscDoc(t, &p, `   "wow:\uFFFF"   `)
		s, err := doc.String()
		if err != nil || s != "wow:\xef\xbf\xbf" {
			t.Errorf("get_string = %q, %v; want wow:U+FFFF", s, err)
		}
	})

	t.Run("issue_backslash", func(t *testing.T) {
		var p ondemand.Parser
		doc := miscDoc(t, &p, `   "sc:\\./"   `)
		s, err := doc.String()
		if err != nil || s != `sc:\./` {
			t.Errorf("get_string = %q, %v; want sc:\\./", s, err)
		}
	})

	t.Run("issue1870", func(t *testing.T) {
		var p ondemand.Parser
		doc := miscDoc(t, &p, `"\uDC00"`)
		_, err := doc.String()
		miscRequireCode(t, err, sj.CodeString, "get_string")
	})

	t.Run("issue1894", func(t *testing.T) {
		var p ondemand.Parser
		doc := miscDoc(t, &p, `"\uD888\u1234"`)
		_, err := doc.String()
		miscRequireCode(t, err, sj.CodeString, "get_string")
	})

	t.Run("issue1894toolarge", func(t *testing.T) {
		var p ondemand.Parser
		doc := miscDoc(t, &p, `"\uD888\uE000"`)
		_, err := doc.String()
		miscRequireCode(t, err, sj.CodeString, "get_string")
	})

	t.Run("issue1894success", func(t *testing.T) {
		var p ondemand.Parser
		doc := miscDoc(t, &p, `"\uD888\uDC00\uD800\uDC00\uDBFF\uDFFF"`)
		s, err := doc.String()
		want := "\xf0\xb2\x80\x80\xf0\x90\x80\x80\xf4\x8f\xbf\xbf"
		if err != nil || s != want {
			t.Errorf("get_string = %q, %v; want %q", s, err, want)
		}
	})

	// issue1660 and its getter variants walk one field of globals and then check
	// that the remaining cursor reports an error for "writable".
	issue1660 := func(t *testing.T, checkShadowable func(ondemand.Value) error) {
		t.Helper()
		var p ondemand.Parser
		doc := miscDoc(t, &p, `{"globals":{"a":{"shadowable":[}}}}`)
		globalsVal, err := doc.FindField("globals")
		if err != nil {
			t.Fatalf("doc[globals]: %v", err)
		}
		globals, err := globalsVal.Object()
		if err != nil {
			t.Fatalf("get_object: %v", err)
		}
		if field, ok, err := globals.Next(); err != nil {
			t.Fatalf("globals Next: %v", err)
		} else if ok {
			global := field.Val
			typ, err := global.Type()
			if err != nil || typ != ondemand.TypeObject {
				t.Fatalf("global type = %v, %v; want object", typ, err)
			}
			globalObject, err := global.Object()
			if err != nil {
				t.Fatalf("global get_object: %v", err)
			}
			shadowable, err := globalObject.FindField("shadowable")
			if err != nil {
				t.Fatalf("global[shadowable]: %v", err)
			}
			if err := checkShadowable(shadowable); err != nil {
				t.Errorf("shadowable check: %v", err)
			}
			if _, err := globalObject.FindField("writable"); err == nil {
				t.Error("global[writable] succeeded, want an error")
			}
		}
	}

	t.Run("issue1660", func(t *testing.T) {
		issue1660(t, func(v ondemand.Value) error {
			_, err := v.Object()
			miscRequireCode(t, err, sj.CodeIncorrectType, "shadowable.get_object")
			return nil
		})
	})
	t.Run("issue1660_with_bool", func(t *testing.T) {
		issue1660(t, func(v ondemand.Value) error {
			_, err := v.Bool()
			miscRequireCode(t, err, sj.CodeIncorrectType, "shadowable.get_bool")
			return nil
		})
	})
	t.Run("issue1660_with_uint64", func(t *testing.T) {
		issue1660(t, func(v ondemand.Value) error {
			_, err := v.Uint64()
			miscRequireCode(t, err, sj.CodeIncorrectType, "shadowable.get_uint64")
			return nil
		})
	})
	t.Run("issue1660_with_int64", func(t *testing.T) {
		issue1660(t, func(v ondemand.Value) error {
			_, err := v.Int64()
			miscRequireCode(t, err, sj.CodeIncorrectType, "shadowable.get_int64")
			return nil
		})
	})
	t.Run("issue1660_with_double", func(t *testing.T) {
		issue1660(t, func(v ondemand.Value) error {
			_, err := v.Float64()
			miscRequireCode(t, err, sj.CodeIncorrectType, "shadowable.get_double")
			return nil
		})
	})
	t.Run("issue1660_with_null", func(t *testing.T) {
		issue1660(t, func(v ondemand.Value) error {
			isNull, err := v.IsNull()
			if err != nil || isNull {
				t.Errorf("shadowable.is_null = %v, %v; want false", isNull, err)
			}
			return nil
		})
	})
	t.Run("issue1660_with_string", func(t *testing.T) {
		issue1660(t, func(v ondemand.Value) error {
			_, err := v.String()
			miscRequireCode(t, err, sj.CodeIncorrectType, "shadowable.get_string")
			return nil
		})
	})

	t.Run("is_alive_root_array", func(t *testing.T) {
		var p ondemand.Parser
		doc := miscDoc(t, &p, `[1,2,3`)
		if !doc.IsAlive() {
			t.Fatal("document not alive at start")
		}
		arr, err := doc.Root().Array()
		if err != nil {
			t.Fatalf("get_array: %v", err)
		}
		count := 0
		for {
			_, ok, err := arr.Next()
			if !ok && err == nil {
				break
			}
			if err != nil {
				miscRequireCode(t, err, sj.CodeIncompleteArrayOrObject, "element")
			} else {
				t.Errorf("element %d succeeded, want INCOMPLETE_ARRAY_OR_OBJECT", count)
			}
			count++
			if err != nil {
				break
			}
		}
		if count != 1 {
			t.Errorf("count = %d, want 1", count)
		}
		if doc.IsAlive() {
			t.Error("document alive after iteration error")
		}
	})

	t.Run("is_alive_array", func(t *testing.T) {
		var p ondemand.Parser
		doc := miscDoc(t, &p, `{"a":[1,2,3}`)
		if !doc.IsAlive() {
			t.Fatal("document not alive at start")
		}
		objVal, err := doc.Root().Object()
		if err != nil {
			t.Fatalf("get_object: %v", err)
		}
		av, err := objVal.FindField("a")
		if err != nil {
			t.Fatalf("obj[a]: %v", err)
		}
		arr, err := av.Array()
		if err != nil {
			t.Fatalf("get_array: %v", err)
		}
		count := 0
		for {
			_, ok, err := arr.Next()
			if !ok && err == nil {
				break
			}
			if count < 3 {
				if err != nil {
					t.Errorf("element %d error: %v, want success", count, err)
				}
				if !doc.IsAlive() {
					t.Errorf("document dead after element %d", count)
				}
			} else {
				miscRequireCode(t, err, sj.CodeTape, "last element")
				if doc.IsAlive() {
					t.Error("document alive after TAPE_ERROR")
				}
			}
			count++
			if err != nil {
				break
			}
		}
		if count != 4 {
			t.Errorf("count = %d, want 4", count)
		}
		if doc.IsAlive() {
			t.Error("document alive at end")
		}
	})

	t.Run("is_alive_root_object", func(t *testing.T) {
		var p ondemand.Parser
		doc := miscDoc(t, &p, `{"a":1)`)
		if !doc.IsAlive() {
			t.Fatal("document not alive at start")
		}
		// The Go object cursor is lazy: the incomplete object is reported when
		// it is consumed, and consuming it abandons the document.
		obj, err := doc.Root().Object()
		if err != nil {
			t.Fatalf("get_object: %v", err)
		}
		_, err = obj.CountFields()
		miscRequireCode(t, err, sj.CodeIncompleteArrayOrObject, "count_fields")
		if doc.IsAlive() {
			t.Error("document alive after error")
		}
	})

	t.Run("is_alive_object", func(t *testing.T) {
		var p ondemand.Parser
		doc := miscDoc(t, &p, `[{"a":1]`)
		if !doc.IsAlive() {
			t.Fatal("document not alive at start")
		}
		first, err := doc.Root().Array()
		if err != nil {
			t.Fatalf("get_array: %v", err)
		}
		el, ok, err := first.Next()
		if err != nil || !ok {
			t.Fatalf("Next = %v, %v", ok, err)
		}
		obj, err := el.Object()
		if err != nil {
			t.Fatalf("get_object: %v", err)
		}
		if !doc.IsAlive() {
			t.Fatal("document dead after get_object")
		}
		count := 0
		for {
			_, ok, err := obj.Next()
			if !ok && err == nil {
				break
			}
			if count == 0 {
				if err != nil {
					t.Errorf("field 0 error: %v, want success", err)
				}
				if !doc.IsAlive() {
					t.Error("document dead after field 0")
				}
			}
			if count == 1 {
				miscRequireCode(t, err, sj.CodeTape, "field 1")
				if doc.IsAlive() {
					t.Error("document alive after TAPE_ERROR")
				}
			}
			count++
			if err != nil {
				break
			}
		}
		if count != 2 {
			t.Errorf("count = %d, want 2", count)
		}
		if doc.IsAlive() {
			t.Error("document alive at end")
		}
	})

	t.Run("issue1661", func(t *testing.T) {
		var p ondemand.Parser
		doc := miscDoc(t, &p, `{"":],"global-groups":[[]}}`)
		_, err := doc.FindField("global-groups")
		miscRequireCode(t, err, sj.CodeTape, "doc[global-groups]")
		if _, err := doc.FindField("globals"); err == nil {
			t.Error("doc[globals] succeeded, want an error")
		}
	})

	t.Run("issue2312", func(t *testing.T) {
		buffer := []byte(`"abc":`)
		content := len(buffer) - 1
		buffer = append(buffer, make([]byte, sj.Padding)...)
		view := sj.NewPaddedView(buffer[:content], len(buffer))
		var p ondemand.Parser
		doc, err := p.IterateView(view)
		if err != nil {
			t.Fatalf("IterateView: %v", err)
		}
		if s, err := doc.String(); err != nil || s != "abc" {
			t.Errorf("get_string = %q, %v; want abc", s, err)
		}
		doc, err = p.IterateView(view)
		if err != nil {
			t.Fatalf("second IterateView: %v", err)
		}
		if raw, err := doc.RawJSON(); err != nil || string(raw) != `"abc"` {
			t.Errorf("raw_json = %q, %v; want \"abc\"", raw, err)
		}
	})

	t.Run("raw_json_ends_on_the_value", func(t *testing.T) {
		for _, tc := range []struct{ document, raw string }{
			{"  [1,2]  \n", "[1,2]"},
			{" {\"a\" : 1}\n\n", "{\"a\" : 1}"},
			{" 42 ", "42"},
			{"-1.5e3\t", "-1.5e3"},
			{" true\r\n", "true"},
			{" \"str ing\"  ", "\"str ing\""},
			{"\"a\\\"b\" ", "\"a\\\"b\""},
			{"\"c\\\\\" ", "\"c\\\\\""},
		} {
			var p ondemand.Parser
			doc := miscDoc(t, &p, tc.document)
			raw, err := doc.RawJSON()
			if err != nil || string(raw) != tc.raw {
				t.Errorf("raw_json(%q) = %q, %v; want %q", tc.document, raw, err, tc.raw)
			}
		}
		var p ondemand.Parser
		doc := miscDoc(t, &p, "[ [1] , {\"a\":1}\n, [ ] ,{ } ]")
		want := []string{"[1]", "{\"a\":1}", "[ ]", "{ }"}
		arr, err := doc.Root().Array()
		if err != nil {
			t.Fatalf("get_array: %v", err)
		}
		i := 0
		for {
			el, ok, err := arr.Next()
			if err != nil {
				t.Fatalf("Next: %v", err)
			}
			if !ok {
				break
			}
			raw, err := el.RawJSON()
			if err != nil {
				t.Fatalf("element %d raw_json: %v", i, err)
			}
			if i >= len(want) {
				t.Fatalf("element %d: too many elements", i)
			}
			if string(raw) != want[i] {
				t.Errorf("element %d raw = %q, want %q", i, raw, want[i])
			}
			i++
		}
		if i != len(want) {
			t.Errorf("elements = %d, want %d", i, len(want))
		}
	})

	t.Run("big_integer", func(t *testing.T) {
		var p ondemand.Parser
		doc := miscDoc(t, &p, `{"value":12321323213213213213213213213211223}`)
		obj, err := doc.Root().Object()
		if err != nil {
			t.Fatalf("get_object: %v", err)
		}
		val, err := obj.FindField("value")
		if err != nil {
			t.Fatalf("obj[value]: %v", err)
		}
		token, err := val.RawJSONToken()
		if err != nil || string(token) != "12321323213213213213213213213211223" {
			t.Errorf("raw_json_token = %q, %v", token, err)
		}
	})

	t.Run("big_integer_in_string", func(t *testing.T) {
		var p ondemand.Parser
		doc := miscDoc(t, &p, `{"value":"12321323213213213213213213213211223"}`)
		obj, err := doc.Root().Object()
		if err != nil {
			t.Fatalf("get_object: %v", err)
		}
		val, err := obj.FindField("value")
		if err != nil {
			t.Fatalf("obj[value]: %v", err)
		}
		token, err := val.RawJSONToken()
		if err != nil || string(token) != `"12321323213213213213213213213211223"` {
			t.Errorf("raw_json_token = %q, %v", token, err)
		}
	})

	testRawJSONToken := func(t *testing.T, json, expected string, startIndex int) {
		t.Helper()
		padded := sj.Pad(json)
		var p ondemand.Parser
		doc, err := p.IteratePadded(padded)
		if err != nil {
			t.Fatalf("IteratePadded(%q): %v", json, err)
		}
		token, err := doc.RawJSONToken()
		if err != nil {
			t.Fatalf("raw_json_token(%q): %v", json, err)
		}
		if string(token) != expected {
			t.Errorf("raw_json_token(%q) = %q, want %q", json, token, expected)
		}
		if len(token) > 0 && &token[0] != &padded[startIndex] {
			t.Errorf("raw_json_token(%q) does not point at input offset %d", json, startIndex)
		}

		inHash := `{"a":` + json + `}`
		padded = sj.Pad(inHash)
		doc, err = p.IteratePadded(padded)
		if err != nil {
			t.Fatalf("IteratePadded(%q): %v", inHash, err)
		}
		val, err := doc.FindField("a")
		if err != nil {
			t.Fatalf("doc[a] in %q: %v", inHash, err)
		}
		token, err = val.RawJSONToken()
		if err != nil {
			t.Fatalf("value raw_json_token(%q): %v", json, err)
		}
		if string(token) != expected {
			t.Errorf("value raw_json_token(%q) = %q, want %q", json, token, expected)
		}
		if len(token) > 0 && &token[0] != &padded[5+startIndex] {
			t.Errorf(
				"value raw_json_token(%q) does not point at input offset %d",
				json,
				5+startIndex,
			)
		}
	}

	t.Run("raw_json_token", func(t *testing.T) {
		for _, tc := range []struct {
			json  string
			token string
			start int
		}{
			{"{}", "{", 0},
			{"{ }", "{ ", 0},
			{"{ \n }", "{ \n ", 0},
			{" \n { \n } \n ", "{ \n ", 3},
			{"[]", "[", 0},
			{"1", "1", 0},
			{" \n 1 \n ", "1 \n ", 3},
			{"-123.456e-789", "-123.456e-789", 0},
			{" \n -123.456e-789 \n ", "-123.456e-789 \n ", 3},
			{"true", "true", 0},
			{"false", "false", 0},
			{"null", "null", 0},
			{"blah2", "blah2", 0},
			{"true false", "true ", 0},
			{"true \n false", "true \n ", 0},
		} {
			testRawJSONToken(t, tc.json, tc.token, tc.start)
		}
	})

	// countScalars walks a value and counts its scalars, as the C++ helper does.
	var countScalars func(v ondemand.Value, count *int) error
	countScalars = func(v ondemand.Value, count *int) error {
		typ, err := v.Type()
		if err != nil {
			return err
		}
		switch typ {
		case ondemand.TypeArray:
			arr, err := v.Array()
			if err != nil {
				return err
			}
			for {
				el, ok, err := arr.Next()
				if err != nil {
					return err
				}
				if !ok {
					return nil
				}
				if err := countScalars(el, count); err != nil {
					return err
				}
			}
		case ondemand.TypeObject:
			obj, err := v.Object()
			if err != nil {
				return err
			}
			for {
				field, ok, err := obj.Next()
				if err != nil {
					return err
				}
				if !ok {
					return nil
				}
				if err := countScalars(field.Val, count); err != nil {
					return err
				}
			}
		default:
			*count++
			return nil
		}
	}
	countDocument := func(text string) (int, error) {
		var p ondemand.Parser
		doc, err := p.Iterate([]byte(text))
		if err != nil {
			return 0, err
		}
		count := 0
		if err := countScalars(doc.Root(), &count); err != nil {
			return count, err
		}
		if !doc.AtEnd() {
			return count, sj.ErrorAt(sj.CodeTrailingContent, -1)
		}
		return count, nil
	}

	t.Run("trailing_commas", func(t *testing.T) {
		// SIMDJSON_ALLOW_TRAILING_COMMAS is off in the reference build.
		for _, text := range []string{
			`[[1,2,],{"a":3}]`,
			`[[1,2],{"a":3,}]`,
			`[[1,2],{"a":3},]`,
			`[ [ 1 , 2 , ] , { "a" : 3 , } , ]`,
			`[",]",]`,
			`{"a":[1,{"b":[],},],}`,
			`[[],]`,
		} {
			if _, err := countDocument(text); err == nil {
				t.Errorf("trailing commas accepted in %q", text)
			}
		}
		if n, err := countDocument(`[[1,2],{"a":3}]`); err != nil || n != 3 {
			t.Errorf("count = %d, %v; want 3", n, err)
		}
		for _, text := range []string{`[,]`, `{,}`, `{"a":,}`, `[1,,]`, `[[1,,]]`, `[{"a":1,,}]`, `[1],`} {
			if _, err := countDocument(text); err == nil {
				t.Errorf("invalid document accepted: %q", text)
			}
		}
	})
}
