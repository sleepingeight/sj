package ondemand_test

import (
	"testing"

	"github.com/sleepingeight/sj"
	"github.com/sleepingeight/sj/ondemand"
)

// This file mirrors tests/ondemand/ondemand_error_tests.cpp. Exception-only
// cases, the C++ Allocate() error contract, and the
// SIMDJSON_EXPERIMENTAL_ALLOW_INCOMPLETE_JSON block are classified in the
// audit; the tests below are the ones the reference build runs.

func TestOnDemandErrorTestsParity(t *testing.T) {
	t.Run("issue2120", func(t *testing.T) {
		var p ondemand.Parser
		// C++ iterate(const char *, size_t capacity) with capacity 0. Go's
		// equivalent unpadded entry point is IteratePadded.
		_, err := p.IteratePadded([]byte(`{"a": 0 }`))
		if got := sj.CodeOf(err); got != sj.CodeInsufficientPadding {
			t.Errorf("unpadded iterate = %v (code %v), want INSUFFICIENT_PADDING", err, got)
		}
	})

	t.Run("badbadjson", func(t *testing.T) {
		var p ondemand.Parser
		doc, err := p.Iterate([]byte("{\n      \"main\": \"therain\"_\"in_spain\"_\n}"))
		if err != nil {
			t.Fatalf("Iterate: %v", err)
		}
		obj, err := doc.Root().Object()
		if err != nil {
			t.Fatalf("Object: %v", err)
		}
		if _, err := obj.FindField("name"); err == nil {
			t.Error("obj[name] succeeded, want TAPE_ERROR")
		} else if got := sj.CodeOf(err); got != sj.CodeTape {
			t.Errorf("obj[name] = %v (code %v), want TAPE_ERROR", err, got)
		}
		if _, err := obj.FindField("main"); err == nil {
			t.Error("obj[main] succeeded, want TAPE_ERROR")
		} else if got := sj.CodeOf(err); got != sj.CodeTape {
			t.Errorf("obj[main] = %v (code %v), want TAPE_ERROR", err, got)
		}
	})

	t.Run("badbadjson2", func(t *testing.T) {
		var p ondemand.Parser
		doc, err := p.Iterate([]byte("{\n      \"main\": \"therain\"_\"in_spain\"_\n}"))
		if err != nil {
			t.Fatalf("Iterate: %v", err)
		}
		obj, err := doc.Root().Object()
		if err != nil {
			t.Fatalf("Object: %v", err)
		}
		if _, err := obj.FindField("main"); err != nil {
			t.Errorf("obj[main] = %v, want success", err)
		}
		if _, err := obj.FindField("name"); err == nil {
			t.Error("obj[name] succeeded, want TAPE_ERROR")
		} else if got := sj.CodeOf(err); got != sj.CodeTape {
			t.Errorf("obj[name] = %v (code %v), want TAPE_ERROR", err, got)
		}
	})

	t.Run("issue1834", func(t *testing.T) {
		var p ondemand.Parser
		padded := sj.Pad(`[[]`)
		padded[len(`[[]`)] = ']'
		doc, err := p.IteratePadded(padded)
		if err != nil {
			t.Fatalf("IteratePadded: %v", err)
		}
		arr, err := doc.Root().Array()
		if err != nil {
			t.Fatalf("Array: %v", err)
		}
		if _, err := arr.CountElements(); err == nil {
			t.Error("count_elements succeeded, want an error")
		}
	})

	t.Run("issue1834_2", func(t *testing.T) {
		var p ondemand.Parser
		const text = `{"a":{}`
		padded := sj.Pad(text)
		padded[len(text)] = '}'
		doc, err := p.IteratePadded(padded)
		if err != nil {
			t.Fatalf("IteratePadded: %v", err)
		}
		obj, err := doc.Root().Object()
		if err != nil {
			t.Fatalf("Object: %v", err)
		}
		if _, err := obj.CountFields(); err == nil {
			t.Error("count_fields succeeded, want an error")
		}
	})

	t.Run("unbalanced_root_followed_by_comma", func(t *testing.T) {
		check := func(t *testing.T, json string, after byte, pointer string) bool {
			t.Helper()
			buffer := append([]byte(json), after)
			content := len(buffer)
			buffer = append(buffer, make([]byte, sj.Padding)...)
			var p ondemand.Parser
			doc, err := p.IterateView(sj.NewPaddedView(buffer[:content], len(buffer)))
			if err != nil {
				t.Fatalf("IterateView(%q): %v", json, err)
			}
			val, err := doc.AtPointer(pointer)
			if err == nil {
				_, err = val.Type()
			}
			if err == nil {
				t.Errorf("%q followed by %q: at_pointer(%q) succeeded", json, after, pointer)
				return false
			}
			return true
		}
		for _, after := range []byte{',', ']', '}'} {
			check(t, `[[]`, after, "/1")
			check(t, `[[[]]`, after, "/1")
			check(t, `{"a":[{`, after, "/a/1")
		}
		buffer := append([]byte("[1,2]"), ',')
		content := len(buffer)
		buffer = append(buffer, make([]byte, sj.Padding)...)
		var p ondemand.Parser
		doc, err := p.IterateView(sj.NewPaddedView(buffer[:content], len(buffer)))
		if err != nil {
			t.Fatalf("IterateView balanced: %v", err)
		}
		val, err := doc.AtPointer("/1")
		if err != nil {
			t.Fatalf("at_pointer: %v", err)
		}
		if x, err := val.Int64(); err != nil || x != 2 {
			t.Errorf("at_pointer(/1) = %d, %v; want 2", x, err)
		}
	})

	t.Run("skip_child_incomplete_container", func(t *testing.T) {
		for _, tc := range []struct {
			json string
			code sj.Code
		}{
			{`[`, sj.CodeIncompleteArrayOrObject},
			{`{`, sj.CodeIncompleteArrayOrObject},
			{`[[0]`, sj.CodeIncompleteArrayOrObject},
			{`{"a":{}`, sj.CodeIncompleteArrayOrObject},
			{`[]`, sj.CodeOK},
			{`{}`, sj.CodeOK},
			{`[[0]]`, sj.CodeOK},
			{`{"a":{}}`, sj.CodeOK},
		} {
			t.Run(tc.json, func(t *testing.T) {
				var p ondemand.Parser
				doc, err := p.Iterate([]byte(tc.json))
				if err != nil {
					t.Fatalf("Iterate: %v", err)
				}
				_, err = doc.RawJSON()
				if got := sj.CodeOf(err); got != tc.code {
					t.Errorf("raw_json = %v (code %v), want %v", err, got, tc.code)
				}
			})
		}
	})

	t.Run("empty_document_error", func(t *testing.T) {
		var p ondemand.Parser
		_, err := p.Iterate([]byte(``))
		if got := sj.CodeOf(err); got != sj.CodeEmpty {
			t.Errorf("empty document = %v (code %v), want EMPTY", err, got)
		}
	})

	t.Run("raw_json_string_error", func(t *testing.T) {
		var p ondemand.Parser
		doc, err := p.Iterate([]byte(`{"haha":{"df2":3.5, "df3": "fd"}}`))
		if err != nil {
			t.Fatalf("Iterate: %v", err)
		}
		if _, err := doc.Root().Raw(); sj.CodeOf(err) != sj.CodeIncorrectType {
			t.Errorf("get_raw_json_string = %v, want INCORRECT_TYPE", err)
		}
	})

	t.Run("parser_max_capacity", func(t *testing.T) {
		// C++ constructs parser(1) and loads twitter.json. Go clamps
		// SetMaxCapacity to at least 32, so a document larger than 32 bytes
		// exercises the same CAPACITY rejection without the corpus file.
		var p ondemand.Parser
		p.SetMaxCapacity(1)
		_, err := p.Iterate([]byte(`{"key": "a value longer than the capacity limit"}`))
		if got := sj.CodeOf(err); got != sj.CodeCapacity {
			t.Errorf("iterate over capacity = %v (code %v), want CAPACITY", err, got)
		}
	})

	t.Run("parser_set_max_capacity", func(t *testing.T) {
		var p ondemand.Parser
		p.SetMaxCapacity(1024 * 1024)
		if got := p.MaxCapacity(); got != 1024*1024 {
			t.Errorf("max_capacity = %d, want %d", got, 1024*1024)
		}
		long := `{"k":"` + repeatedByte('x', 130) + `"}`
		if _, err := p.Iterate([]byte(long)); err != nil {
			t.Errorf("Iterate: %v", err)
		}
	})

	t.Run("get_fail_then_succeed_bool", func(t *testing.T) {
		checkValue := func(t *testing.T, val ondemand.Value) {
			t.Helper()
			if got, err := val.IsNull(); err != nil || got {
				t.Errorf("is_null = %v, %v; want false", got, err)
			}
			for _, get := range []struct {
				name string
				call func() error
			}{
				{"array", func() error { _, err := val.Array(); return err }},
				{"string", func() error { _, err := val.String(); return err }},
				{"double", func() error { _, err := val.Float64(); return err }},
				{"uint64", func() error { _, err := val.Uint64(); return err }},
				{"int64", func() error { _, err := val.Int64(); return err }},
				{"uint32", func() error { _, err := val.Uint32(); return err }},
				{"int32", func() error { _, err := val.Int32(); return err }},
				{"object", func() error { _, err := val.Object(); return err }},
			} {
				if err := get.call(); sj.CodeOf(err) != sj.CodeIncorrectType {
					t.Errorf("get_%s = %v, want INCORRECT_TYPE", get.name, err)
				}
			}
			if got, err := val.Bool(); err != nil || !got {
				t.Errorf("get_bool = %v, %v; want true", got, err)
			}
			if got, err := val.IsNull(); err != nil || got {
				t.Errorf("is_null after bool = %v, %v; want false", got, err)
			}
		}
		var p ondemand.Parser
		doc, err := p.Iterate([]byte(`{ "val" : true }`))
		if err != nil {
			t.Fatal(err)
		}
		val, err := doc.FindField("val")
		if err != nil {
			t.Fatal(err)
		}
		checkValue(t, val)

		root, err := p.Iterate([]byte(`true`))
		if err != nil {
			t.Fatal(err)
		}
		checkValue(t, root.Root())
	})

	t.Run("get_fail_then_succeed_null", func(t *testing.T) {
		checkValue := func(t *testing.T, val ondemand.Value) {
			t.Helper()
			for _, get := range []struct {
				name string
				call func() error
			}{
				{"bool", func() error { _, err := val.Bool(); return err }},
				{"array", func() error { _, err := val.Array(); return err }},
				{"string", func() error { _, err := val.String(); return err }},
				{"double", func() error { _, err := val.Float64(); return err }},
				{"uint64", func() error { _, err := val.Uint64(); return err }},
				{"int64", func() error { _, err := val.Int64(); return err }},
				{"uint32", func() error { _, err := val.Uint32(); return err }},
				{"int32", func() error { _, err := val.Int32(); return err }},
				{"object", func() error { _, err := val.Object(); return err }},
			} {
				if err := get.call(); sj.CodeOf(err) != sj.CodeIncorrectType {
					t.Errorf("get_%s = %v, want INCORRECT_TYPE", get.name, err)
				}
			}
			if got, err := val.IsNull(); err != nil || !got {
				t.Errorf("is_null = %v, %v; want true", got, err)
			}
		}
		var p ondemand.Parser
		doc, err := p.Iterate([]byte(`{ "val" : null }`))
		if err != nil {
			t.Fatal(err)
		}
		val, err := doc.FindField("val")
		if err != nil {
			t.Fatal(err)
		}
		checkValue(t, val)

		root, err := p.Iterate([]byte(`null`))
		if err != nil {
			t.Fatal(err)
		}
		checkValue(t, root.Root())
	})

	t.Run("simple_error_example", func(t *testing.T) {
		var p ondemand.Parser
		doc, err := p.Iterate([]byte(`{"bad number":3.14.1 }`))
		if err != nil {
			t.Fatalf("Iterate: %v", err)
		}
		val, err := doc.FindField("bad number")
		if err != nil {
			t.Fatalf("FindField: %v", err)
		}
		if _, err := val.Float64(); sj.CodeOf(err) != sj.CodeNumber {
			t.Errorf("get_double = %v, want NUMBER_ERROR", err)
		}
	})

	t.Run("unclosed_string_keeps_earlier_errors", func(t *testing.T) {
		// The experimental iterate_allow_incomplete_json assertions are
		// gated off in the reference build; the default branch follows.
		var p ondemand.Parser
		for pad := range 130 {
			tail := `","b":"` + repeatedByte('x', pad)
			cases := []struct {
				name string
				json string
				code sj.Code
			}{
				{"bad_utf8", "{\"a\":\"\xff\xfe" + tail, sj.CodeUTF8},
				{"overlong", "{\"a\":\"\xc0\xaf" + tail, sj.CodeUTF8},
				{"control", "{\"a\":\"x\ny" + tail, sj.CodeUnescapedChars},
				{"cut", "{\"a\":\"\xc3\xa9" + tail + "\xe6\x9d", sj.CodeUnclosedString},
			}
			for _, tc := range cases {
				if _, err := p.Iterate([]byte(tc.json)); sj.CodeOf(err) != tc.code {
					t.Errorf("pad %d %s = %v, want %v", pad, tc.name, err, tc.code)
				}
			}
		}
	})
}

func repeatedByte(c byte, n int) string {
	b := make([]byte, n)
	for i := range b {
		b[i] = c
	}
	return string(b)
}
