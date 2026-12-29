package encode

import (
	stdjson "encoding/json"
	"strings"
	"testing"
)

// strText is a TextMarshaler value whose output holds invalid UTF-8.
type strText string

func (s strText) MarshalText() ([]byte, error) { return []byte(s), nil }

// invalidRawJSONHook is a Marshaler whose output holds invalid UTF-8 inside a string.
type invalidRawJSONHook string

func (r invalidRawJSONHook) MarshalJSON() ([]byte, error) { return []byte(r), nil }

// invalidUTF8Samples are the byte sequences that the differential test uses for
// Go string content. They cover single bad bytes, truncated sequences,
// surrogates, and leading invalid bytes beside valid text.
var invalidUTF8Samples = []string{
	"a\xffb",
	"a\xff\xfeb",
	"a\xed\xa0\x80b",
	"a\xe2\x82b",
	"a\xc3(b",
	"a\x80b",
	"a\xf0\x9fb",
	"a\xff\u2028b",
	"a\xff\u2029b",
	"a\xff <>&b",
	"a\xff\"\\\n\tb",
	strings.Repeat("x", 40) + "\xff" + strings.Repeat("y", 40),
	strings.Repeat("x", 7) + "\xff",
	strings.Repeat("\xff", 20),
	"\xff\xfe\x80\x81",
}

func TestMarshalInvalidUTF8MatchesStdlib(t *testing.T) {
	for _, s := range invalidUTF8Samples {
		cases := []struct {
			name string
			v    any
		}{
			{"string", s},
			{"ptrString", &s},
			{"structField", struct {
				S string `json:"s"`
			}{s}},
			{"stringSlice", []string{s, "ok", s}},
			{"stringArray", [2]string{s, s}},
			{"mapValue", map[string]string{"k": s}},
			{"mapKey", map[string]string{s: "v"}},
			{"mapKeyValue", map[string]string{s: s}},
			{"mapStringAny", map[string]any{s: s}},
			{"mapAnyAny", map[any]any{s: "v", strText("t" + s): s, 7: s}},
			{"anySlice", []any{s, 1, nil}},
			{"textValue", struct {
				T strText `json:"t"`
			}{strText(s)}},
			{"textKey", map[strText]int{strText(s): 1}},
			{"textSlice", []strText{strText(s)}},
			{"nested", struct {
				M map[string][]string `json:"m"`
			}{map[string][]string{s: {s}}}},
		}
		for _, c := range cases {
			want, err := stdjson.Marshal(c.v)
			if err != nil {
				t.Fatalf("%s: encoding/json failed: %v", c.name, err)
			}
			got, err := Marshal(c.v)
			if err != nil {
				t.Fatalf("%s(%q): Marshal failed: %v", c.name, s, err)
			}
			if string(got) != string(want) {
				t.Fatalf("%s(%q) = %q, want %q", c.name, s, got, want)
			}
		}
	}
}

func TestMarshalInvalidUTF8MapKeySortOrder(t *testing.T) {
	// Keys sort by the original Go key bytes, before any replacement.
	m := map[string]string{
		"k\xff":   "a",
		"k":       "b",
		"kz":      "c",
		"k\xfe":   "d",
		"k\u00e9": "e",
	}
	want, err := stdjson.Marshal(m)
	if err != nil {
		t.Fatalf("encoding/json: %v", err)
	}
	got, err := Marshal(m)
	if err != nil {
		t.Fatalf("Marshal: %v", err)
	}
	if string(got) != string(want) {
		t.Fatalf("Marshal(map) = %q, want %q", got, want)
	}
}

func TestMarshalInvalidUTF8HTMLAndU2028(t *testing.T) {
	for _, s := range []string{"<\xff>", "a\xff\u2028b", "a\xff\u2029b", "&\xff&"} {
		want, err := stdjson.Marshal(s)
		if err != nil {
			t.Fatalf("encoding/json: %v", err)
		}
		got, err := Marshal(s)
		if err != nil {
			t.Fatalf("Marshal: %v", err)
		}
		if string(got) != string(want) {
			t.Fatalf("Marshal(%q) = %q, want %q", s, got, want)
		}
		// The Encoder applies the same rules.
		var buf strings.Builder
		enc := NewEncoder(&buf)
		enc.SetEscapeHTML(true)
		if err := enc.Encode(s); err != nil {
			t.Fatalf("Encode: %v", err)
		}
		if buf.String() != string(want) {
			t.Fatalf("Encoder.Encode(%q) = %q, want %q", s, buf.String(), string(want))
		}
		buf.Reset()
		enc = NewEncoder(&buf)
		enc.SetEscapeHTML(false)
		if err := enc.Encode(s); err != nil {
			t.Fatalf("Encode: %v", err)
		}
		var stdbuf strings.Builder
		stdenc := stdjson.NewEncoder(&stdbuf)
		stdenc.SetEscapeHTML(false)
		if err := stdenc.Encode(s); err != nil {
			t.Fatalf("encoding/json.Encode: %v", err)
		}
		wantNoHTML := strings.TrimSuffix(stdbuf.String(), "\n")
		if buf.String() != string(wantNoHTML) {
			t.Fatalf("Encoder.Encode(no HTML, %q) = %q, want %q",
				s, buf.String(), string(wantNoHTML))
		}
	}
}

func TestMarshalRawAndHooksPreserveInvalidUTF8(t *testing.T) {
	raws := []string{
		`["a` + "\xff" + `b"]`,
		`{"a":"x` + "\xff" + `y"}`,
		`{"a": "x` + "\xff" + `y", "b": [1, 2, 3]}`,
		`  "a` + "\xfe" + `b"  `,
	}
	for _, raw := range raws {
		want, err := stdjson.Marshal(stdjson.RawMessage(raw))
		if err != nil {
			t.Fatalf("encoding/json.Marshal(RawMessage(%q)): %v", raw, err)
		}
		got, err := Marshal(RawMessage(raw))
		if err != nil {
			t.Fatalf("Marshal(RawMessage(%q)): %v", raw, err)
		}
		if string(got) != string(want) {
			t.Fatalf("Marshal(RawMessage(%q)) = %q, want %q", raw, got, want)
		}
		wantHook, err := stdjson.Marshal(invalidRawJSONHook(raw))
		if err != nil {
			t.Fatalf("encoding/json.Marshal(hook %q): %v", raw, err)
		}
		gotHook, err := Marshal(invalidRawJSONHook(raw))
		if err != nil {
			t.Fatalf("Marshal(hook %q): %v", raw, err)
		}
		if string(gotHook) != string(wantHook) {
			t.Fatalf("Marshal(hook %q) = %q, want %q", raw, gotHook, wantHook)
		}
	}
}

// TestMarshalRawAndHooksInContainersPreserveInvalidUTF8 checks that raw bytes
// stay verbatim when a RawMessage or Marshaler value sits inside a struct,
// slice, or map value, while a plain string beside it is replaced.
func TestMarshalRawAndHooksInContainersPreserveInvalidUTF8(t *testing.T) {
	raw := `{"a":"x` + "\xff" + `y"}`
	cases := []struct {
		name string
		sjV  any
		stdV any
	}{
		{"struct", struct {
			R RawMessage `json:"r"`
			H hookString `json:"h"`
			S string     `json:"s"`
		}{RawMessage(raw), hookString(raw), "a\xffb"}, struct {
			R stdjson.RawMessage `json:"r"`
			H hookString         `json:"h"`
			S string             `json:"s"`
		}{stdjson.RawMessage(raw), hookString(raw), "a\xffb"}},
		{"slice", []any{RawMessage(raw), hookString(raw), "a\xffb"},
			[]any{stdjson.RawMessage(raw), hookString(raw), "a\xffb"}},
		{"mapValue", map[string]any{"r": RawMessage(raw), "h": hookString(raw), "s": "a\xffb"},
			map[string]any{"r": stdjson.RawMessage(raw), "h": hookString(raw), "s": "a\xffb"}},
	}
	for _, c := range cases {
		want, err := stdjson.Marshal(c.stdV)
		if err != nil {
			t.Fatalf("%s: encoding/json: %v", c.name, err)
		}
		got, err := Marshal(c.sjV)
		if err != nil {
			t.Fatalf("%s: Marshal: %v", c.name, err)
		}
		if string(got) != string(want) {
			t.Fatalf("%s = %q, want %q", c.name, got, want)
		}
	}
}

// hookString is a Marshaler whose output is used verbatim.
type hookString string

func (h hookString) MarshalJSON() ([]byte, error) { return []byte(h), nil }

func TestMarshalFastKeepsRawInvalidUTF8(t *testing.T) {
	cases := []struct {
		name string
		v    any
		want string
	}{
		{"string", "a\xffb", "\"a\xffb\""},
		{"stringSlice", []string{"a\xffb"}, "[\"a\xffb\"]"},
		{"struct", struct {
			S string `json:"s"`
		}{"a\xffb"}, `{"s":"a` + "\xff" + `b"}`},
		{"mapValue", map[string]string{"k": "a\xffb"}, `{"k":"a` + "\xff" + `b"}`},
		{"text", strText("a\xffb"), "\"a\xffb\""},
		{"raw", RawMessage(`["a` + "\xff" + `b"]`), `["a` + "\xff" + `b"]`},
	}
	for _, c := range cases {
		got, err := MarshalFast(c.v)
		if err != nil {
			t.Fatalf("MarshalFast(%s): %v", c.name, err)
		}
		if string(got) != c.want {
			t.Fatalf("MarshalFast(%s) = %q, want %q", c.name, got, c.want)
		}
	}
	// A map key in fast mode keeps its raw bytes too. The order is Go's map
	// order, so check the single entry directly.
	got, err := MarshalFast(map[string]int{"k\xff": 1})
	if err != nil {
		t.Fatalf("MarshalFast(map): %v", err)
	}
	if string(got) != "{\"k\xff\":1}" {
		t.Fatalf("MarshalFast(map) = %q, want %q", got, "{\"k\xff\":1}")
	}
}

func TestMarshalInvalidUTF8OneReplacementPerByte(t *testing.T) {
	cases := []struct {
		in   string
		want string
		fd   int
	}{
		{"a\xffb", "\"a\ufffdb\"", 1},
		{"a\xff\xfeb", "\"a\ufffd\ufffdb\"", 2},
		{"a\xed\xa0\x80b", "\"a\ufffd\ufffd\ufffdb\"", 3},
		{"a\xe2\x82b", "\"a\ufffd\ufffdb\"", 2},
		{"a\xc3(b", "\"a\ufffd(b\"", 1},
	}
	for _, c := range cases {
		got, err := Marshal(c.in)
		if err != nil {
			t.Fatalf("Marshal(%q): %v", c.in, err)
		}
		if string(got) != c.want {
			t.Fatalf("Marshal(%q) = %q, want %q", c.in, got, c.want)
		}
		if n := strings.Count(string(got), "\ufffd"); n != c.fd {
			t.Fatalf("Marshal(%q) wrote %d replacements, want %d", c.in, n, c.fd)
		}
	}
}

// TestEncoderEncodeInvalidUTF8MatchesStdlib checks Encoder.Encode, which shares
// the string writers, for values and map keys.
func TestEncoderEncodeInvalidUTF8MatchesStdlib(t *testing.T) {
	values := []any{
		"a\xffb",
		map[string]string{"k\xff": "v\xfe"},
		[]string{"a\xffb", "\xe2\x82"},
	}
	values = append(values,
		"<\xff>", "&\xff&", "a\xff\u2028b", "a\xff\u2029b",
		struct {
			S string            `json:"s"`
			M map[string]string `json:"m"`
		}{"<\xff>", map[string]string{"k\xff": "v\xfe"}},
	)
	for _, v := range values {
		for _, html := range []bool{true, false} {
			var stdbuf strings.Builder
			stdenc := stdjson.NewEncoder(&stdbuf)
			stdenc.SetEscapeHTML(html)
			if err := stdenc.Encode(v); err != nil {
				t.Fatalf("encoding/json.Encode: %v", err)
			}
			// encode.Encoder.Encode writes no trailing newline (the json
			// package adds it), so compare without it.
			want := strings.TrimSuffix(stdbuf.String(), "\n")
			var buf strings.Builder
			enc := NewEncoder(&buf)
			enc.SetEscapeHTML(html)
			if err := enc.Encode(v); err != nil {
				t.Fatalf("Encode(%#v): %v", v, err)
			}
			if buf.String() != want {
				t.Fatalf("Encode(html=%v, %#v) = %q, want %q",
					html, v, buf.String(), want)
			}
		}
	}
}
