package fractured_test

import (
	"fmt"
	"strings"
	"testing"

	"github.com/sleepingeight/sj/internal/fractured"
)

func fracturedJSONCase(t *testing.T, name, json string, opts fractured.Options, want string) {
	t.Helper()
	got := formatTestValue(t, name, json, opts)
	if got != want {
		t.Errorf("%s:\n got: %q\nwant: %q", name, got, want)
	}
}

func fracturedJSONCheckValid(t *testing.T, name, formatted string) *testValue {
	t.Helper()
	v, err := parseTestValue(formatted)
	if err != nil {
		t.Fatalf("%s: output parse error: %v\noutput: %s", name, err, formatted)
	}
	return v
}

func fracturedJSONCheckSameContent(t *testing.T, name, input, formatted string) {
	t.Helper()
	a, err := parseTestValue(input)
	if err != nil {
		t.Fatalf("%s: input parse error: %v", name, err)
	}
	b, err := parseTestValue(formatted)
	if err != nil {
		t.Fatalf("%s: formatted output is not valid JSON: %v\noutput: %s", name, err, formatted)
	}
	if !testValuesEqual(a, b) {
		t.Errorf("%s: content changed\nformatted: %s", name, formatted)
	}
}

func TestFracturedRoundTrip(t *testing.T) {
	const input = `{"users":[{"id":1,"name":"Alice","active":true},` +
		`{"id":2,"name":"Bob","active":false}],"count":2}`
	formatted := formatTestString(input, fractured.DefaultOptions())
	fracturedJSONCheckValid(t, "roundtrip", formatted)
	formatted2 := formatTestString(formatted, fractured.DefaultOptions())
	if formatted != formatted2 {
		t.Errorf(
			"roundtrip: formatted outputs differ:\nfirst:  %q\nsecond: %q",
			formatted,
			formatted2,
		)
	}
}

func TestFracturedInlineArray(t *testing.T) {
	opts := fractured.DefaultOptions()
	opts.MaxInlineComplexity = 2
	got := formatTestString(`[1, 2, 3, 4, 5]`, opts)
	if n := strings.Count(got, "\n"); n > 1 {
		t.Errorf("inline array should be inline but has %d newlines: %q", n, got)
	}
}

func TestFracturedInlineObject(t *testing.T) {
	opts := fractured.DefaultOptions()
	got := formatTestString(`{"a": 1, "b": 2}`, opts)
	if n := strings.Count(got, "\n"); n > 1 {
		t.Errorf("inline object should be inline but has %d newlines: %q", n, got)
	}
}

func TestFracturedExpanded(t *testing.T) {
	opts := fractured.DefaultOptions()
	opts.MaxInlineComplexity = 1
	got := formatTestString(
		`{"level1":{"level2":{"level3":{"value":42}}}}`,
		opts,
	)
	if n := strings.Count(got, "\n"); n < 3 {
		t.Errorf("complex nested object should be expanded, newlines=%d: %q", n, got)
	}
}

func TestFracturedCompactMultiline(t *testing.T) {
	opts := fractured.DefaultOptions()
	opts.MaxTotalLineLength = 40
	opts.EnableCompactMultiline = true
	got := formatTestString(
		`[1, 2, 3, 4, 5, 6, 7, 8, 9, 10, 11, 12, 13, 14, 15, 16, 17, 18, 19, 20]`,
		opts,
	)
	fracturedJSONCheckValid(t, "compact multiline", got)
}

func TestFracturedTableFormat(t *testing.T) {
	opts := fractured.DefaultOptions()
	opts.EnableTableFormat = true
	input := `[
    {"id": 1, "name": "Alice", "score": 95},
    {"id": 2, "name": "Bob", "score": 87},
    {"id": 3, "name": "Carol", "score": 92},
    {"id": 4, "name": "Dave", "score": 78}
  ]`
	got := formatTestString(input, opts)
	fracturedJSONCheckValid(t, "table format", got)
}

func TestFracturedEmptyContainers(t *testing.T) {
	opts := fractured.DefaultOptions()
	fracturedJSONCase(t, "empty array", `[]`, opts, `[]`)
	fracturedJSONCase(t, "empty object", `{}`, opts, `{}`)
}

func TestFracturedScalarTypes(t *testing.T) {
	input := `{
    "string": "hello world",
    "int": 42,
    "negative": -123,
    "uint": 18446744073709551615,
    "float": 3.14159,
    "bool_true": true,
    "bool_false": false,
    "null_val": null
  }`
	got := formatTestString(input, fractured.DefaultOptions())
	fracturedJSONCheckSameContent(t, "scalar types", input, got)
}

func TestFracturedStringEscaping(t *testing.T) {
	input := `{"escaped": "line1\nline2\ttab\"quote\\backslash"}`
	got := formatTestString(input, fractured.DefaultOptions())
	el := fracturedJSONCheckValid(t, "string escaping", got)
	escaped, err := el.get("escaped")
	if err != nil {
		t.Fatalf("string escaping: get escaped: %v", err)
	}
	val := escaped.text
	want := "line1\nline2\ttab\"quote\\backslash"
	if val != want {
		t.Errorf("string escaping: value = %q, want %q", val, want)
	}
}

func TestFracturedCustomOptions(t *testing.T) {
	input := `{"a": [1, 2, 3], "b": {"x": 1}}`
	opts := fractured.DefaultOptions()
	opts.IndentSpaces = 2
	got2 := formatTestString(input, opts)
	fracturedJSONCheckValid(t, "custom options indent 2", got2)

	opts.IndentSpaces = 8
	got8 := formatTestString(input, opts)
	fracturedJSONCheckValid(t, "custom options indent 8", got8)
}

func TestFracturedDeepNesting(t *testing.T) {
	var b strings.Builder
	b.WriteString("{")
	for i := range 10 {
		fmt.Fprintf(&b, `"level%d":{`, i)
	}
	b.WriteString(`"value":42`)
	for range 10 {
		b.WriteString("}")
	}
	b.WriteString("}")
	input := b.String()
	got := formatTestString(input, fractured.DefaultOptions())
	fracturedJSONCheckSameContent(t, "deep nesting", input, got)
}

func TestFracturedMixedArray(t *testing.T) {
	input := `[1, "two", true, null, {"nested": "object"}, [1, 2, 3]]`
	got := formatTestString(input, fractured.DefaultOptions())
	fracturedJSONCheckSameContent(t, "mixed array", input, got)
}

func TestFracturedStringAPI(t *testing.T) {
	minified := `{"users":[{"id":1,"name":"Alice"},{"id":2,"name":"Bob"}],"count":2}`
	formatted := formatTestString(minified, fractured.DefaultOptions())
	fracturedJSONCheckValid(t, "string api default", formatted)

	opts := fractured.DefaultOptions()
	opts.IndentSpaces = 2
	formatted2 := formatTestString(minified, opts)
	fracturedJSONCheckValid(t, "string api indent 2", formatted2)

	if got := formatTestString(
		`{"a":1}`,
		fractured.DefaultOptions(),
	); got != `{"a": 1}` {
		t.Errorf("default inline: %q", got)
	}
	if got := formatTestString(
		`[1,2,3]`,
		fractured.DefaultOptions(),
	); got != `[1, 2, 3]` {
		t.Errorf("default array: %q", got)
	}
	if got := formatTestString(
		`{invalid`,
		fractured.DefaultOptions(),
	); got != `{invalid` {
		t.Errorf("invalid passthrough: %q", got)
	}
	s, err := toFracturedJSONString(map[string]any{"a": 1})
	if err != nil {
		t.Fatal(err)
	}
	if s != `{"a": 1}` {
		t.Errorf("ToFracturedJSONString: %q", s)
	}
}

func TestFracturedUnicode(t *testing.T) {
	input := `{
    "greeting": "Hello, \u4e16\u754c!",
    "emoji": "\ud83c\udf89\ud83d\ude80\u2728",
    "arabic": "\u0645\u0631\u062d\u0628\u0627",
    "russian": "\u041f\u0440\u0438\u0432\u0435\u0442",
    "mixed": "caf\u00e9 r\u00e9sum\u00e9 na\u00efve"
  }`
	got := formatTestString(input, fractured.DefaultOptions())
	fracturedJSONCheckSameContent(t, "unicode", input, got)
}

func TestFracturedBoundaryNumbers(t *testing.T) {
	input := `{
    "max_int64": 9223372036854775807,
    "min_int64": -9223372036854775808,
    "max_uint64": 18446744073709551615,
    "zero": 0,
    "neg_zero": -0,
    "small_double": 2.2250738585072014e-308,
    "large_double": 1.7976931348623157e+308,
    "pi": 3.141592653589793
  }`
	got := formatTestString(input, fractured.DefaultOptions())
	fracturedJSONCheckSameContent(t, "boundary numbers", input, got)
}

func TestFracturedNestedArrays(t *testing.T) {
	input := `[
    [[1, 2], [3, 4]],
    [[5, 6], [7, 8]],
    [[9, 10], [11, 12]]
  ]`
	got := formatTestString(input, fractured.DefaultOptions())
	fracturedJSONCheckSameContent(t, "nested arrays", input, got)
}

func TestFracturedEmptyString(t *testing.T) {
	input := `{"empty": "", "not_empty": "value", "also_empty": ""}`
	got := formatTestString(input, fractured.DefaultOptions())
	el := fracturedJSONCheckValid(t, "empty string", got)
	for _, key := range []string{"empty", "also_empty"} {
		child, err := el.get(key)
		if err != nil {
			t.Fatalf("empty string: get %s: %v", key, err)
		}
		if child.text != "" {
			t.Errorf("empty string: %s = %q, want empty", key, child.text)
		}
	}
	nonEmpty, err := el.get("not_empty")
	if err != nil {
		t.Fatalf("empty string: get not_empty: %v", err)
	}
	if nonEmpty.text != "value" {
		t.Errorf("empty string: not_empty = %q, want value", nonEmpty.text)
	}
}

func TestFracturedSpecialKeys(t *testing.T) {
	input := `{
    "normal": 1,
    "with space": 2,
    "with-dash": 3,
    "with.dot": 4,
    "with:colon": 5,
    "with\"quote": 6,
    "with\\backslash": 7
  }`
	got := formatTestString(input, fractured.DefaultOptions())
	el := fracturedJSONCheckValid(t, "special keys", got)
	want := map[string]int64{
		"normal": 1, "with space": 2, "with-dash": 3, "with.dot": 4,
		"with:colon": 5, `with"quote`: 6, `with\backslash`: 7,
	}
	for key, w := range want {
		child, err := el.get(key)
		if err != nil {
			t.Fatalf("special keys: get %q: %v", key, err)
		}
		v, err := child.asInt64()
		if err != nil || v != w {
			t.Errorf("special keys: %q = %d, %v; want %d", key, v, err, w)
		}
	}
}

func TestFracturedNonUniformArray(t *testing.T) {
	input := `[
    {"id": 1, "name": "Alice"},
    {"id": 2, "email": "bob@example.com"},
    {"id": 3, "name": "Carol", "age": 30},
    {"different": "structure", "completely": true}
  ]`
	opts := fractured.DefaultOptions()
	opts.EnableTableFormat = true
	opts.MaxTotalLineLength = 80
	got := formatTestString(input, opts)
	fracturedJSONCheckSameContent(t, "non-uniform array", input, got)
}

func TestFracturedLongString(t *testing.T) {
	longValue := strings.Repeat("x", 500)
	input := `{"short": "abc", "long": "` + longValue + `"}`
	got := formatTestString(input, fractured.DefaultOptions())
	el := fracturedJSONCheckValid(t, "long string", got)
	child, err := el.get("long")
	if err != nil {
		t.Fatalf("long string: get long: %v", err)
	}
	val := child.text
	if len(val) != 500 || val != longValue {
		t.Errorf("long string: length = %d, want 500", len(val))
	}
}

func TestFracturedLargeArray(t *testing.T) {
	var b strings.Builder
	b.WriteByte('[')
	for i := range 100 {
		if i > 0 {
			b.WriteByte(',')
		}
		fmt.Fprintf(&b, "%d", i)
	}
	b.WriteByte(']')
	input := b.String()
	opts := fractured.DefaultOptions()
	opts.MaxTotalLineLength = 80
	opts.EnableCompactMultiline = true
	got := formatTestString(input, opts)
	el := fracturedJSONCheckValid(t, "large array", got)
	if el.Len() != 100 {
		t.Errorf("large array: count = %d, want 100", el.Len())
	}
}

func TestFracturedControlCharacters(t *testing.T) {
	input := `{"tab": "a\tb", "newline": "a\nb", "cr": "a\rb", "null_char": "a\u0000b"}`
	got := formatTestString(input, fractured.DefaultOptions())
	fracturedJSONCheckSameContent(t, "control characters", input, got)
}

func TestFracturedTableFormatTabControlChar(t *testing.T) {
	input := `[{"a":"\u0000","b":"x"},{"a":"hello","b":"y"}]`
	defaultFormatted := formatTestString(input, fractured.DefaultOptions())
	fracturedJSONCheckValid(t, "tab control char default", defaultFormatted)

	opts := fractured.DefaultOptions()
	opts.EnableTableFormat = true
	opts.MaxTotalLineLength = 40
	got := formatTestString(input, opts)
	fracturedJSONCheckValid(t, "tab control char table", got)
	fracturedJSONCheckSameContent(t, "tab control char content", input, got)

	var rows []string
	for line := range strings.SplitSeq(got, "\n") {
		if strings.Contains(line, `"b"`) && strings.Contains(line, `"a"`) {
			rows = append(rows, line)
		}
	}
	if len(rows) != 2 {
		t.Fatalf("tab control char: expected 2 table rows, got %d in %q", len(rows), got)
	}
	colB1 := strings.Index(rows[0], `"b"`)
	colB2 := strings.Index(rows[1], `"b"`)
	if colB1 < 0 || colB2 < 0 {
		t.Fatalf("tab control char: column b missing: %q", rows)
	}
	if colB1 != colB2 {
		t.Errorf(
			"tab control char: column misaligned: %d vs %d\nrow1: %q\nrow2: %q",
			colB1,
			colB2,
			rows[0],
			rows[1],
		)
	}
}

func TestFracturedSingleElement(t *testing.T) {
	opts := fractured.DefaultOptions()
	fracturedJSONCase(t, "single element array", `[42]`, opts, `[42]`)
	fracturedJSONCase(
		t,
		"single key object",
		`{"only_key": "only_value"}`,
		opts,
		`{"only_key": "only_value"}`,
	)
}

func TestFracturedDisableCompact(t *testing.T) {
	opts := fractured.DefaultOptions()
	opts.MaxTotalLineLength = 20
	opts.EnableCompactMultiline = false
	got := formatTestString(
		`[1, 2, 3, 4, 5, 6, 7, 8, 9, 10, 11, 12, 13, 14, 15]`,
		opts,
	)
	fracturedJSONCheckValid(t, "disable compact", got)
}

func TestFracturedDisableTable(t *testing.T) {
	opts := fractured.DefaultOptions()
	opts.EnableTableFormat = false
	input := `[
    {"id": 1, "name": "Alice"},
    {"id": 2, "name": "Bob"},
    {"id": 3, "name": "Carol"}
  ]`
	got := formatTestString(input, opts)
	fracturedJSONCheckValid(t, "disable table", got)
}

func TestFracturedNoPadding(t *testing.T) {
	opts := fractured.DefaultOptions()
	opts.SimpleBracketPadding = false
	opts.NestedBracketPadding = false
	opts.ColonPadding = false
	opts.CommaPadding = false
	input := `{"a": [1, 2, 3], "b": {"x": 1}}`
	got := formatTestString(input, opts)
	fracturedJSONCheckSameContent(t, "no padding", input, got)
}

func TestFracturedNoPaddingCountedInLength(t *testing.T) {
	def := fractured.DefaultOptions()
	o := def
	o.MaxTotalLineLength = 17
	o.CommaPadding = false
	fracturedJSONCase(t, "no padding array length", `[1,2,3,4,5,6,7,8]`, o, `[1,2,3,4,5,6,7,8]`)

	o = def
	o.MaxTotalLineLength = 21
	o.ColonPadding = false
	fracturedJSONCase(
		t,
		"no padding object length 21",
		`{"a":1,"b":2,"c":3}`,
		o,
		`{"a":1, "b":2, "c":3}`,
	)

	o = def
	o.MaxTotalLineLength = 22
	o.ColonPadding = true
	o.CommaPadding = false
	fracturedJSONCase(
		t,
		"no padding object length 22",
		`{"a":1,"b":2,"c":3}`,
		o,
		`{"a": 1,"b": 2,"c": 3}`,
	)

	o = def
	o.MaxTotalLineLength = 30
	o.CommaPadding = false
	fracturedJSONCase(
		t,
		"no padding table",
		`[{"a":[1,2,3],"b":1},{"a":"xxxxxxx","b":2},{"a":null,"b":3}]`,
		o,
		"[\n"+
			"    {\"a\": [1,2,3],  \"b\": 1},\n"+
			"    {\"a\": \"xxxxxxx\",\"b\": 2},\n"+
			"    {\"a\": null,     \"b\": 3}\n"+
			"]",
	)

	o = def
	o.MaxTotalLineLength = 30
	o.ColonPadding = false
	fracturedJSONCase(
		t,
		"no colon padding table",
		`[{"a":{"x":1},"b":1},{"a":"xxxxxxx","b":2},{"a":null,"b":3}]`,
		o,
		"[\n"+
			"    {\"a\":{\"x\":1},   \"b\":1},\n"+
			"    {\"a\":\"xxxxxxx\", \"b\":2},\n"+
			"    {\"a\":null,      \"b\":3}\n"+
			"]",
	)
}

func TestFracturedCompactMultilineOversizedItem(t *testing.T) {
	opts := fractured.DefaultOptions()
	opts.MaxTotalLineLength = 10
	fracturedJSONCase(
		t,
		"compact multiline oversized item",
		`[{"a":true,"b":true,"c":true,"d":true}]`,
		opts,
		"[\n"+
			"    {\n"+
			"        \"a\": true,\n"+
			"        \"b\": true,\n"+
			"        \"c\": true,\n"+
			"        \"d\": true\n"+
			"    }\n"+
			"]",
	)
}

func TestFracturedCompactMultilineRespectsMaxTotalLineLength(t *testing.T) {
	input := `["aaaaaaaaaaaaaaaaaaaaaaaaa","bbbbbbbbbbbbbbbbbbbbbbbbb",` +
		`"ccccccccccccccccccccccccc","ddddddddddddddddddddddddd",` +
		`"eeeeeeeeeeeeeeeeeeeeeeeee","fffffffffffffffffffffffff"]`
	opts := fractured.DefaultOptions()
	opts.MaxTotalLineLength = 50
	got := formatTestString(input, opts)
	for line := range strings.SplitSeq(got, "\n") {
		if len(line) > opts.MaxTotalLineLength {
			t.Errorf(
				"line exceeds max_total_line_length (%d): %q (%d chars)",
				opts.MaxTotalLineLength,
				line,
				len(line),
			)
		}
	}
	fracturedJSONCheckSameContent(t, "compact multiline max line length", input, got)
}

func TestFracturedBracketPaddingCountedInArrayLength(t *testing.T) {
	def := fractured.DefaultOptions()
	input := `["0123456789"]`
	o := def
	o.MaxTotalLineLength = 15
	o.SimpleBracketPadding = true
	fracturedJSONCase(t, "bracket array limit 15", input, o, "[\n    \"0123456789\"\n]")

	o = def
	o.MaxTotalLineLength = 14
	o.SimpleBracketPadding = false
	fracturedJSONCase(t, "bracket array limit 14", input, o, `["0123456789"]`)

	o = def
	o.MaxTotalLineLength = 16
	o.SimpleBracketPadding = true
	fracturedJSONCase(t, "bracket array limit 16", input, o, `[ "0123456789" ]`)
}

func TestFracturedBracketPaddingCountedInObjectLength(t *testing.T) {
	def := fractured.DefaultOptions()
	input := `{"x":"0123456789"}`
	o := def
	o.MaxTotalLineLength = 20
	o.SimpleBracketPadding = true
	fracturedJSONCase(t, "bracket object limit 20", input, o, "{\n    \"x\": \"0123456789\"\n}")

	o = def
	o.MaxTotalLineLength = 19
	o.SimpleBracketPadding = false
	fracturedJSONCase(t, "bracket object limit 19", input, o, `{"x": "0123456789"}`)

	o = def
	o.MaxTotalLineLength = 21
	o.SimpleBracketPadding = true
	fracturedJSONCase(t, "bracket object limit 21", input, o, `{ "x": "0123456789" }`)
}

func TestFracturedCompactMultilineBreaksAfterExpandedItem(t *testing.T) {
	bigString := strings.Repeat("0", 40)
	input := `[{"a":true,"b":"` + bigString + `"},{"a":true,"b":"x"}]`
	opts := fractured.DefaultOptions()
	opts.MaxTotalLineLength = 44
	fracturedJSONCase(t, "compact breaks after expanded item", input, opts,
		"[\n"+
			"    {\n"+
			"        \"a\": true,\n"+
			"        \"b\": \""+bigString+"\"\n"+
			"    },\n"+
			"    {\"a\": true, \"b\": \"x\"}\n"+
			"]")
}

func TestFracturedNestedObjectRespectsMaxTotalLineLength(t *testing.T) {
	opts := fractured.DefaultOptions()
	opts.MaxTotalLineLength = 30
	fracturedJSONCase(
		t,
		"nested object max line length",
		`{"a":{"b":{"c":{"d":"hello world"}}}}`,
		opts,
		"{\n"+
			"    \"a\": {\n"+
			"        \"b\": {\n"+
			"            \"c\": {\n"+
			"                \"d\": \"hello world\"\n"+
			"            }\n"+
			"        }\n"+
			"    }\n"+
			"}",
	)
}

func TestFracturedNestedArrayRespectsMaxTotalLineLength(t *testing.T) {
	opts := fractured.DefaultOptions()
	opts.MaxTotalLineLength = 25
	fracturedJSONCase(t, "nested array max line length", `{"a":{"b":{"c":["hello world"]}}}`, opts,
		"{\n"+
			"    \"a\": {\n"+
			"        \"b\": {\n"+
			"            \"c\": [\n"+
			"                \"hello world\"\n"+
			"            ]\n"+
			"        }\n"+
			"    }\n"+
			"}")
}

func TestFracturedObjectKeyCountedInLength(t *testing.T) {
	def := fractured.DefaultOptions()
	input := `{"a_long_key":[1,2,3],"another_key":{"c":true}}`

	o := def
	o.MaxTotalLineLength = 28
	fracturedJSONCase(t, "object key length 28", input, o,
		"{\n"+
			"    \"a_long_key\": [1, 2, 3],\n"+
			"    \"another_key\": {\n"+
			"        \"c\": true\n"+
			"    }\n"+
			"}")

	o = def
	o.MaxTotalLineLength = 27
	fracturedJSONCase(t, "object key length 27", input, o,
		"{\n"+
			"    \"a_long_key\": [\n"+
			"        1, 2, 3\n"+
			"    ],\n"+
			"    \"another_key\": {\n"+
			"        \"c\": true\n"+
			"    }\n"+
			"}")

	o = def
	o.MaxTotalLineLength = 27
	o.ColonPadding = false
	fracturedJSONCase(t, "object key length 27 no colon padding", input, o,
		"{\n"+
			"    \"a_long_key\":[1, 2, 3],\n"+
			"    \"another_key\":{\n"+
			"        \"c\":true\n"+
			"    }\n"+
			"}")
}

func TestFracturedCompactMultilineItemRespectsMaxTotalLineLength(t *testing.T) {
	opts := fractured.DefaultOptions()
	opts.MaxTotalLineLength = 42
	input := `[{"a":true,"b":"ABCDEFGHIJKLMNOPQRST"},{"a":true,"b":"ABCDEFGHIJKLMNOPQRST"}]`
	fracturedJSONCase(t, "compact multiline item max line length", input, opts,
		"[\n"+
			"    {\n"+
			"        \"a\": true,\n"+
			"        \"b\": \"ABCDEFGHIJKLMNOPQRST\"\n"+
			"    },\n"+
			"    {\n"+
			"        \"a\": true,\n"+
			"        \"b\": \"ABCDEFGHIJKLMNOPQRST\"\n"+
			"    }\n"+
			"]")
}

func TestFracturedTrailingCommaCountedInLength(t *testing.T) {
	opts := fractured.DefaultOptions()
	opts.MaxTotalLineLength = 23
	opts.EnableCompactMultiline = false
	fracturedJSONCase(
		t,
		"trailing comma counted in length",
		`[{"x":"0123456789"},{"y":"0123456789"}]`,
		opts,
		"[\n"+
			"    {\n"+
			"        \"x\": \"0123456789\"\n"+
			"    },\n"+
			"    {\"y\": \"0123456789\"}\n"+
			"]",
	)
}

func TestFracturedCompactMultilineMixedRowCountsSeparators(t *testing.T) {
	def := fractured.DefaultOptions()
	input := `[true,"abc",12345,false,"de",null,678]`

	o := def
	o.MaxTotalLineLength = 29
	fracturedJSONCase(t, "mixed row separators 29", input, o,
		"[\n"+
			"    true, \"abc\", 12345,\n"+
			"    false, \"de\", null, 678\n"+
			"]")

	o = def
	o.MaxTotalLineLength = 25
	fracturedJSONCase(t, "mixed row separators 25", input, o,
		"[\n"+
			"    true, \"abc\", 12345,\n"+
			"    false, \"de\", null,\n"+
			"    678\n"+
			"]")

	o = def
	o.CommaPadding = false
	o.MaxTotalLineLength = 26
	fracturedJSONCase(t, "mixed row separators 26 no comma padding", input, o,
		"[\n"+
			"    true,\"abc\",12345,\n"+
			"    false,\"de\",null,678\n"+
			"]")
}

func TestFracturedNestedBracketPadding(t *testing.T) {
	def := fractured.DefaultOptions()
	input := `{"a":[1,2]}`

	o := def
	o.MaxInlineComplexity = 3
	fracturedJSONCase(t, "nested bracket padding default", input, o, `{ "a": [1, 2] }`)

	o = def
	o.MaxInlineComplexity = 3
	o.NestedBracketPadding = false
	fracturedJSONCase(t, "nested bracket padding disabled", input, o, `{"a": [1, 2]}`)

	o = def
	o.MaxInlineComplexity = 3
	o.SimpleBracketPadding = false
	fracturedJSONCase(t, "simple bracket padding false", input, o, `{ "a": [1, 2] }`)
}

func TestFracturedAlwaysExpandDepth(t *testing.T) {
	def := fractured.DefaultOptions()

	o := def
	o.AlwaysExpandDepth = 0
	fracturedJSONCase(t, "always expand depth 0 object", `{"a":1,"b":2}`, o,
		"{\n    \"a\": 1,\n    \"b\": 2\n}")

	input := `[{"id":1,"name":"Alice"},{"id":2,"name":"Bob"},{"id":3,"name":"Carol"}]`
	fracturedJSONCase(t, "always expand depth 0 table root", input, o,
		"[\n"+
			"    {\"id\": 1, \"name\": \"Alice\"},\n"+
			"    {\"id\": 2, \"name\": \"Bob\"  },\n"+
			"    {\"id\": 3, \"name\": \"Carol\"}\n"+
			"]")

	o = def
	o.AlwaysExpandDepth = 1
	fracturedJSONCase(t, "always expand depth 1", `{"a":{"x":1,"y":2}}`, o,
		"{\n"+
			"    \"a\": {\n"+
			"        \"x\": 1,\n"+
			"        \"y\": 2\n"+
			"    }\n"+
			"}")
}

func TestFracturedAlwaysExpandDepthInlineChildren(t *testing.T) {
	opts := fractured.DefaultOptions()
	opts.AlwaysExpandDepth = 0
	input := `{"b":[[1,2],[4,555]],"c":{"d":{"e":1,"f":2}}}`
	fracturedJSONCase(t, "always expand depth inline children", input, opts,
		"{\n"+
			"    \"b\": [ [1, 2], [4, 555] ],\n"+
			"    \"c\": { \"d\": {\"e\": 1, \"f\": 2} }\n"+
			"}")
}

func TestFracturedTableCellContainersInline(t *testing.T) {
	opts := fractured.DefaultOptions()
	opts.MaxInlineComplexity = 0

	fracturedJSONCase(
		t,
		"table cell array inline",
		`[{"a":[1,22,333],"b":1},{"a":"x","b":2}]`,
		opts,
		"[\n"+
			"    {\"a\": [1, 22, 333], \"b\": 1},\n"+
			"    {\"a\": \"x\",          \"b\": 2}\n"+
			"]",
	)

	fracturedJSONCase(
		t,
		"table cell object inline",
		`[{"a":{"x":1,"y":2},"b":1},{"a":"x","b":2}]`,
		opts,
		"[\n"+
			"    {\"a\": {\"x\": 1, \"y\": 2}, \"b\": 1},\n"+
			"    {\"a\": \"x\",              \"b\": 2}\n"+
			"]",
	)
}

func TestFracturedTableUnionColumnsWithBlankPadding(t *testing.T) {
	opts := fractured.DefaultOptions()
	opts.MaxTotalLineLength = 70
	fracturedJSONCase(
		t,
		"table union columns",
		`{"test":[{"test":1,"test3":2,"test2":2},{"test":1,"test2":3,"test4":5}]}`,
		opts,
		"{\n"+
			"    \"test\": [\n"+
			"        {\"test\": 1, \"test3\": 2, \"test2\": 2            },\n"+
			"        {\"test\": 1,             \"test2\": 3, \"test4\": 5}\n"+
			"    ]\n"+
			"}",
	)
}

func TestFracturedTableRespectsMaxTotalLineLength(t *testing.T) {
	opts := fractured.DefaultOptions()
	opts.MaxTotalLineLength = 15
	fracturedJSONCase(
		t,
		"table max line length",
		`[{"a":1,"b":2,"c":3},{"a":4,"b":5,"c":6},{"a":7,"b":8,"c":9}]`,
		opts,
		"[\n"+
			"    {\n"+
			"        \"a\": 1,\n"+
			"        \"b\": 2,\n"+
			"        \"c\": 3\n"+
			"    },\n"+
			"    {\n"+
			"        \"a\": 4,\n"+
			"        \"b\": 5,\n"+
			"        \"c\": 6\n"+
			"    },\n"+
			"    {\n"+
			"        \"a\": 7,\n"+
			"        \"b\": 8,\n"+
			"        \"c\": 9\n"+
			"    }\n"+
			"]",
	)
}

func TestFracturedTableNestedCellPadding(t *testing.T) {
	opts := fractured.DefaultOptions()
	fracturedJSONCase(t, "table nested cell padding", `[{"a":{"x":1}},{"a":{"x":22}}]`, opts,
		"[\n"+
			"    { \"a\": {\"x\": 1 } },\n"+
			"    { \"a\": {\"x\": 22} }\n"+
			"]")
}

func TestFracturedTableRowBracketPadding(t *testing.T) {
	def := fractured.DefaultOptions()
	input := `[{"a":{"x":1}},{"a":{"x":22}}]`

	o := def
	o.SimpleBracketPadding = true
	o.NestedBracketPadding = false
	fracturedJSONCase(t, "table row simple bracket padding", input, o,
		"[\n"+
			"    {\"a\": { \"x\": 1  }},\n"+
			"    {\"a\": { \"x\": 22 }}\n"+
			"]")

	o = def
	o.SimpleBracketPadding = false
	o.NestedBracketPadding = true
	fracturedJSONCase(t, "table row nested bracket padding", input, o,
		"[\n"+
			"    { \"a\": {\"x\": 1 } },\n"+
			"    { \"a\": {\"x\": 22} }\n"+
			"]")
}

func TestFracturedTableRowBracketPaddingConsistentAcrossRaggedRows(t *testing.T) {
	opts := fractured.DefaultOptions()
	opts.SimpleBracketPadding = false
	opts.NestedBracketPadding = true
	fracturedJSONCase(t, "table ragged bracket padding", `[{"a":{"x":1},"b":1},{"b":2}]`, opts,
		"[\n"+
			"    { \"a\": {\"x\": 1}, \"b\": 1 },\n"+
			"    {                \"b\": 2 }\n"+
			"]")
}

func TestFracturedTablePrunesRecursiveColumnsToFitWidth(t *testing.T) {
	input := `{"test":[{"test1":{"test1":1},"test2":{"test1":1}},` +
		`{"test1":{"test2":1},"test2":{"test2":1}}]}`

	opts := fractured.DefaultOptions()
	opts.MaxTotalLineLength = 70
	opts.MaxTableRowComplexity = 10
	fracturedJSONCase(t, "prune recursive columns 70", input, opts,
		"{\n"+
			"    \"test\": [\n"+
			"        { \"test1\": {\"test1\": 1}, \"test2\": {\"test1\": 1} },\n"+
			"        { \"test1\": {\"test2\": 1}, \"test2\": {\"test2\": 1} }\n"+
			"    ]\n"+
			"}")

	opts = fractured.DefaultOptions()
	opts.MaxTotalLineLength = 90
	opts.MaxTableRowComplexity = 10
	fracturedJSONCase(t, "prune recursive columns 90", input, opts,
		"{\n"+
			"    \"test\": [\n"+
			"        { \"test1\": {\"test1\": 1            }, "+
			"\"test2\": {\"test1\": 1            } },\n"+
			"        { \"test1\": {            \"test2\": 1}, "+
			"\"test2\": {            \"test2\": 1} }\n"+
			"    ]\n"+
			"}")
}

func TestFracturedTablePrunesDeepestColumnOnly(t *testing.T) {
	input := `[{"a":{"b":{"c":1}},"b":{"c":1}},{"a":{"b":{"d":1}},"b":{"d":1}}]`

	opts := fractured.DefaultOptions()
	opts.MaxTotalLineLength = 66
	opts.MaxTableRowComplexity = 10
	fracturedJSONCase(t, "prune deepest 66", input, opts,
		"[\n"+
			"    { \"a\": { \"b\": {\"c\": 1        } }, \"b\": {\"c\": 1        } },\n"+
			"    { \"a\": { \"b\": {        \"d\": 1} }, \"b\": {        \"d\": 1} }\n"+
			"]")

	opts = fractured.DefaultOptions()
	opts.MaxTotalLineLength = 59
	opts.MaxTableRowComplexity = 10
	fracturedJSONCase(t, "prune deepest 59", input, opts,
		"[\n"+
			"    { \"a\": { \"b\": {\"c\": 1} }, \"b\": {\"c\": 1        } },\n"+
			"    { \"a\": { \"b\": {\"d\": 1} }, \"b\": {        \"d\": 1} }\n"+
			"]")

	opts = fractured.DefaultOptions()
	opts.MaxTotalLineLength = 50
	opts.MaxTableRowComplexity = 10
	fracturedJSONCase(t, "prune deepest 50", input, opts,
		"[\n"+
			"    { \"a\": { \"b\": {\"c\": 1} }, \"b\": {\"c\": 1} },\n"+
			"    { \"a\": { \"b\": {\"d\": 1} }, \"b\": {\"d\": 1} }\n"+
			"]")
}

func TestFracturedCompactMultilineAlignedPacking(t *testing.T) {
	input := `[{"id":1,"name":"Alice"},{"id":2,"name":"Bob"},{"id":3,"name":"Carol"},` +
		`{"id":4,"name":"Dave"},{"id":5,"name":"Eve"}]`

	opts := fractured.DefaultOptions()
	opts.MaxTotalLineLength = 40
	fracturedJSONCase(t, "aligned packing 40", input, opts,
		"[\n"+
			"    {\"id\": 1, \"name\": \"Alice\"},\n"+
			"    {\"id\": 2, \"name\": \"Bob\"  },\n"+
			"    {\"id\": 3, \"name\": \"Carol\"},\n"+
			"    {\"id\": 4, \"name\": \"Dave\" },\n"+
			"    {\"id\": 5, \"name\": \"Eve\"  }\n"+
			"]")

	opts = fractured.DefaultOptions()
	opts.MaxTotalLineLength = 110
	fracturedJSONCase(t, "aligned packing 110", input, opts,
		"[\n"+
			"    {\"id\": 1, \"name\": \"Alice\"}, {\"id\": 2, \"name\": \"Bob\"  }, "+
			"{\"id\": 3, \"name\": \"Carol\"},\n"+
			"    {\"id\": 4, \"name\": \"Dave\" }, {\"id\": 5, \"name\": \"Eve\"  }\n"+
			"]")
}

func TestFracturedCompactMultilineScalarListAlignment(t *testing.T) {
	opts := fractured.DefaultOptions()
	opts.MaxTotalLineLength = 40
	opts.SimpleBracketPadding = false
	fracturedJSONCase(
		t,
		"scalar list numbers",
		`[1, 10, 4, 10, 10, 10, 10, 10, 10, 1.111, null]`,
		opts,
		"[\n"+
			"    1    , 10   , 4    , 10   , 10   ,\n"+
			"    10   , 10   , 10   , 10   , 1.111,\n"+
			"    null\n"+"]",
	)

	opts = fractured.DefaultOptions()
	opts.MaxTotalLineLength = 15
	fracturedJSONCase(t, "scalar list strings", `["a", "bb", null]`, opts,
		"[\n"+
			"    \"a\" ,\n"+
			"    \"bb\",\n"+
			"    null\n"+
			"]")

	opts = fractured.DefaultOptions()
	opts.MaxTotalLineLength = 15
	fracturedJSONCase(t, "scalar list mixed", `["a", 1, "bb", 22]`, opts,
		"[\n"+
			"    \"a\",\n"+
			"    1,\n"+
			"    \"bb\",\n"+
			"    22\n"+
			"]")
}

func TestFracturedTableArrayRows(t *testing.T) {
	input := `{"test":[[1,10],[1,10],[1,10],[10,1],["test",1]]}`

	opts := fractured.DefaultOptions()
	opts.MaxTotalLineLength = 45
	fracturedJSONCase(t, "array rows table 45", input, opts,
		"{\n"+
			"    \"test\": [\n"+
			"        [1,      10],\n"+
			"        [1,      10],\n"+
			"        [1,      10],\n"+
			"        [10,     1 ],\n"+
			"        [\"test\", 1 ]\n"+
			"    ]\n"+
			"}")

	opts = fractured.DefaultOptions()
	opts.MaxTotalLineLength = 52
	fracturedJSONCase(t, "array rows table 52", input, opts,
		"{\n"+
			"    \"test\": [\n"+
			"        [1,      10], [1,      10], [1,      10],\n"+
			"        [10,     1 ], [\"test\", 1 ]\n"+
			"    ]\n"+
			"}")

	opts = fractured.DefaultOptions()
	opts.MaxTotalLineLength = 73
	fracturedJSONCase(t, "array rows table 73", input, opts,
		"{\n"+
			"    \"test\": [ [1, 10], [1, 10], [1, 10], [10, 1], [\"test\", 1] ]\n"+
			"}")
}

func TestFracturedTableArrayRowsRagged(t *testing.T) {
	input := `[[1,2,33],[1,2]]`

	opts := fractured.DefaultOptions()
	opts.MaxTotalLineLength = 17
	fracturedJSONCase(t, "array rows ragged 17", input, opts,
		"[\n"+
			"    [1, 2, 33],\n"+
			"    [1, 2    ]\n"+
			"]")

	opts = fractured.DefaultOptions()
	opts.MaxTotalLineLength = 26
	fracturedJSONCase(t, "array rows ragged 26", input, opts, `[ [1, 2, 33], [1, 2] ]`)
}

func TestFracturedTableRespectsMaxTableRowComplexity(t *testing.T) {
	input := `[{"a":{"b":{"x":1}}},{"a":{"b":{"x":2}}},{"a":{"b":{"x":3}}}]`

	opts := fractured.DefaultOptions()
	opts.MaxTableRowComplexity = 2
	fracturedJSONCase(t, "max table row complexity 2", input, opts,
		"[\n"+
			"    {\n"+
			"        \"a\": { \"b\": {\"x\": 1} }\n"+
			"    },\n"+
			"    {\n"+
			"        \"a\": { \"b\": {\"x\": 2} }\n"+
			"    },\n"+
			"    {\n"+
			"        \"a\": { \"b\": {\"x\": 3} }\n"+
			"    }\n"+
			"]")

	opts = fractured.DefaultOptions()
	opts.MaxTableRowComplexity = 3
	fracturedJSONCase(t, "max table row complexity 3", input, opts,
		"[\n"+
			"    { \"a\": { \"b\": {\"x\": 1} } },\n"+
			"    { \"a\": { \"b\": {\"x\": 2} } },\n"+
			"    { \"a\": { \"b\": {\"x\": 3} } }\n"+
			"]")
}

func TestFracturedTableCommaPlacement(t *testing.T) {
	input := `[{"a":1,"b":"x","c":5},{"a":22,"b":"yy","c":5}]`

	opts := fractured.DefaultOptions()
	opts.MaxTotalLineLength = 40
	opts.CommaPlacement = fractured.CommaBeforePaddingExceptNumbers
	fracturedJSONCase(t, "comma placement before padding except numbers", input, opts,
		"[\n"+
			"    {\"a\": 1 , \"b\": \"x\",  \"c\": 5},\n"+
			"    {\"a\": 22, \"b\": \"yy\", \"c\": 5}\n"+
			"]")

	opts = fractured.DefaultOptions()
	opts.MaxTotalLineLength = 40
	opts.CommaPlacement = fractured.CommaBeforePadding
	fracturedJSONCase(t, "comma placement before padding", input, opts,
		"[\n"+
			"    {\"a\": 1,  \"b\": \"x\",  \"c\": 5},\n"+
			"    {\"a\": 22, \"b\": \"yy\", \"c\": 5}\n"+
			"]")

	opts = fractured.DefaultOptions()
	opts.MaxTotalLineLength = 40
	opts.CommaPlacement = fractured.CommaAfterPadding
	fracturedJSONCase(t, "comma placement after padding", input, opts,
		"[\n"+
			"    {\"a\": 1 , \"b\": \"x\" , \"c\": 5},\n"+
			"    {\"a\": 22, \"b\": \"yy\", \"c\": 5}\n"+
			"]")
}

func TestFracturedNumberAlignment(t *testing.T) {
	input := `[{"a":1,"b":"x"},{"a":22,"b":"yy"}]`

	opts := fractured.DefaultOptions()
	opts.MaxTotalLineLength = 30
	opts.NumberAlignment = fractured.NumberAlignLeft
	fracturedJSONCase(t, "number alignment left", input, opts,
		"[\n"+
			"    {\"a\": 1 , \"b\": \"x\" },\n"+
			"    {\"a\": 22, \"b\": \"yy\"}\n"+
			"]")

	opts = fractured.DefaultOptions()
	opts.MaxTotalLineLength = 30
	opts.NumberAlignment = fractured.NumberAlignRight
	fracturedJSONCase(t, "number alignment right", input, opts,
		"[\n"+
			"    {\"a\":  1, \"b\": \"x\" },\n"+
			"    {\"a\": 22, \"b\": \"yy\"}\n"+
			"]")

	opts = fractured.DefaultOptions()
	opts.MaxTotalLineLength = 10
	opts.NumberAlignment = fractured.NumberAlignRight
	fracturedJSONCase(t, "number alignment right scalar array", `[1,22,333]`, opts,
		"[\n"+
			"      1,\n"+
			"     22,\n"+
			"    333\n"+
			"]")
}

func TestFracturedTableEmptyKey(t *testing.T) {
	opts := fractured.DefaultOptions()
	{
		input := `[[{"":1}]]`
		formatted := formatTestString(input, opts)
		fracturedJSONCase(t, "empty key nested", input, opts,
			"[\n"+
				"    [ {\"\": 1} ]\n"+
				"]")
		fracturedJSONCheckSameContent(t, "empty key nested content", input, formatted)
	}
	{
		input := `{"t":[{"":1,"b":2},{"":10}]}`
		o := fractured.DefaultOptions()
		o.MaxTotalLineLength = 30
		formatted := formatTestString(input, o)
		fracturedJSONCase(t, "empty key table", input, o,
			"{\n"+
				"    \"t\": [\n"+
				"        {\"\": 1 , \"b\": 2},\n"+
				"        {\"\": 10        }\n"+
				"    ]\n"+
				"}")
		fracturedJSONCheckSameContent(t, "empty key table content", input, formatted)
	}
}

func TestFracturedTableDuplicateKey(t *testing.T) {
	opts := fractured.DefaultOptions()
	{
		input := `[[{"a":1,"a":2}]]`
		formatted := formatTestString(input, opts)
		fracturedJSONCase(t, "duplicate key nested", input, opts,
			"[\n"+
				"    [ {\"a\": 1, \"a\": 2} ]\n"+
				"]")
		fracturedJSONCheckSameContent(t, "duplicate key nested content", input, formatted)
	}
	{
		input := `{"t":[{"a":1,"a":2},{"a":3}]}`
		o := fractured.DefaultOptions()
		o.MaxTotalLineLength = 30
		formatted := formatTestString(input, o)
		fracturedJSONCase(t, "duplicate key table", input, o,
			"{\n"+
				"    \"t\": [\n"+
				"        {\"a\": 1, \"a\": 2},\n"+
				"        {\"a\": 3}\n"+
				"    ]\n"+
				"}")
		fracturedJSONCheckSameContent(t, "duplicate key table content", input, formatted)
	}
	{
		input := `[[{"a":1,"\u0061":2}]]`
		formatted := formatTestString(input, opts)
		fracturedJSONCase(t, "duplicate escaped key nested", input, opts,
			"[\n"+
				"    [ {\"a\": 1, \"a\": 2} ]\n"+
				"]")
		fracturedJSONCheckSameContent(t, "duplicate escaped key content", input, formatted)
	}
}

func TestFracturedTableNullContainer(t *testing.T) {
	inputs := []string{
		`[{"a":{"x":1}},{"a":null}]`,
		`[{"a":[1]},{"a":null}]`,
		`[[[1]],[null]]`,
		`[[{"x":1}],[null]]`,
		`[null,{"a":1},{"a":22},null]`,
		`[null,[1],[22],null]`,
		`[{"a":{"x":1}},{"a":null},{"a":{"x":2}}]`,
		`[[[{"x":1}],[null]]]`,
	}
	options := make([]fractured.Options, 3)
	options[0] = fractured.DefaultOptions()
	options[1] = fractured.DefaultOptions()
	options[1].MaxInlineComplexity = 0
	options[1].EnableCompactMultiline = false
	options[2] = fractured.DefaultOptions()
	options[2].MaxInlineComplexity = 0
	options[2].EnableTableFormat = false
	options[2].MinCompactArrayRowItems = 1

	for oi, opts := range options {
		for ii, input := range inputs {
			name := fmt.Sprintf("null container opts=%d input=%d", oi, ii)
			formatted := formatTestString(input, opts)
			fracturedJSONCheckSameContent(t, name, input, formatted)
		}
	}
}

func TestFracturedTableDoubleColumnAlignment(t *testing.T) {
	opts := fractured.DefaultOptions()
	opts.EnableTableFormat = true
	opts.MaxTotalLineLength = 40
	input := `[{"x":0.5,"y":1},{"x":0.1,"y":2}]`
	formatted := formatTestString(input, opts)
	fracturedJSONCase(t, "double column alignment", input, opts,
		"[\n"+
			"    {\"x\": 0.5, \"y\": 1},\n"+
			"    {\"x\": 0.1, \"y\": 2}\n"+
			"]")
	fracturedJSONCheckSameContent(t, "double column alignment content", input, formatted)
}

func TestFracturedBigint(t *testing.T) {
	check := func(name, input string, opts fractured.Options, want string) {
		t.Helper()
		got := formatTestValue(t, name, input, opts)
		if got != want {
			t.Errorf("%s:\n got: %q\nwant: %q", name, got, want)
		}
	}
	opts := fractured.DefaultOptions()
	check("bigint array", `[1,123456789012345678901234567890,-98765432109876543210]`, opts,
		`[1, 123456789012345678901234567890, -98765432109876543210]`)
	check("bigint object", `{"id":123456789012345678901234567890,"n":1}`, opts,
		`{"id": 123456789012345678901234567890, "n": 1}`)
	input := `123456789012345678901234567890`
	check("bigint scalar", input, opts, input)
	o := fractured.DefaultOptions()
	o.MaxTotalLineLength = 60
	o.NumberAlignment = fractured.NumberAlignRight
	check(
		"bigint table alignment",
		`[{"a":1,"b":"x"},{"a":123456789012345678901234567890,"b":"y"}]`,
		o,
		"[\n"+
			"    {\"a\":                              1, \"b\": \"x\"},\n"+
			"    {\"a\": 123456789012345678901234567890, \"b\": \"y\"}\n"+
			"]",
	)
}

func TestFracturedNoTrailingWhitespace(t *testing.T) {
	opts := fractured.DefaultOptions()
	opts.MaxTotalLineLength = 20
	opts.EnableCompactMultiline = false
	fracturedJSONCase(
		t,
		"no trailing whitespace table of scalars",
		`[1,22222222222222,3,4444]`,
		opts,
		"[\n"+
			"    1             ,\n"+
			"    22222222222222,\n"+
			"    3             ,\n"+
			"    4444\n"+
			"]",
	)

	opts = fractured.DefaultOptions()
	opts.MaxTotalLineLength = 24
	opts.MinCompactArrayRowItems = 2
	fracturedJSONCase(
		t,
		"no trailing whitespace compact aligned scalars",
		`[1,2222222,3,444444,5]`,
		opts,
		"[\n"+
			"    1      , 2222222,\n"+
			"    3      , 444444 ,\n"+
			"    5\n"+
			"]",
	)
}
