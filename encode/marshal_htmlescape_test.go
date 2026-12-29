package encode

import (
	"bytes"
	stdjson "encoding/json"
	"errors"
	"strings"
	"testing"
	"time"
)

type htmlTagStruct struct {
	Lt    string `json:"a<b&c"`
	Plain string `json:"plain"`
}

type htmlRawHook struct{}

func (htmlRawHook) MarshalJSON() ([]byte, error) {
	return []byte(` { "v" : "<&>\u2028" , "n" : [ 1 , 2 ] } `), nil
}

type htmlInvalidRawHook struct{}

func (htmlInvalidRawHook) MarshalJSON() ([]byte, error) { return []byte(` [} `), nil }

var errHTMLHook = errors.New("html hook failure")

type htmlFailHook struct{}

func (htmlFailHook) MarshalJSON() ([]byte, error) { return nil, errHTMLHook }

type htmlQuotedMarshaler struct{}

func (htmlQuotedMarshaler) MarshalJSON() ([]byte, error) { return []byte(`"<&>"`), nil }

type htmlQuotedText string

func (h htmlQuotedText) MarshalText() ([]byte, error) {
	return []byte("<" + string(h) + ">&"), nil
}

type htmlKey string

func (k htmlKey) MarshalText() ([]byte, error) { return []byte(string(k)), nil }

func checkStdlibMarshal(t *testing.T, name string, v any) []byte {
	t.Helper()
	got, err := Marshal(v)
	if err != nil {
		t.Fatalf("%s: Marshal(%#v): %v", name, v, err)
	}
	want, err := stdjson.Marshal(v)
	if err != nil {
		t.Fatalf("%s: encoding/json.Marshal(%#v): %v", name, v, err)
	}
	if !bytes.Equal(got, want) {
		t.Fatalf("%s: Marshal(%#v) = %q, want %q", name, v, got, want)
	}
	return got
}

func TestMarshalHTMLEscapeParity(t *testing.T) {
	v := struct {
		Str    string            `json:"str"`
		Slice  []string          `json:"slice"`
		Map    map[string]string `json:"map"`
		Tagged htmlTagStruct     `json:"tagged"`
		Hook   htmlRawHook       `json:"hook"`
	}{
		Str:   "<a>&\u2028\u2029",
		Slice: []string{"<", ">", "&", "\u2028", "\u2029", "plain"},
		Map: map[string]string{
			"<k&>":   "v<",
			"a":      "b",
			"\u2028": "\u2029",
		},
		Tagged: htmlTagStruct{Lt: "<x>", Plain: "y&z"},
	}
	got := checkStdlibMarshal(t, "struct", v)
	for _, want := range []string{`\u003c`, `\u003e`, `\u0026`, `\u2028`, `\u2029`} {
		if !bytes.Contains(got, []byte(want)) {
			t.Errorf("Marshal output %s missing %s", got, want)
		}
	}
	checkStdlibMarshal(t, "string", "<>&\u2028\u2029")
	checkStdlibMarshal(t, "slice", []string{"<a>", "b&c", "\u2028", "\u2029"})
	checkStdlibMarshal(t, "map", map[string]int{"<k&>": 1, "a": 2, "\u2028": 3})
	checkStdlibMarshal(t, "tag key", htmlTagStruct{Lt: "<", Plain: ">"})
	checkStdlibMarshal(t, "text key", map[htmlKey]int{"<k&>": 1, "\u2028": 2, "a": 3})
	checkStdlibMarshal(t, "quoted", struct {
		M    htmlQuotedMarshaler `json:"m,string"` //nolint:staticcheck
		T    htmlQuotedText      `json:"t,string"`
		S    string              `json:"s,string"`
		B    bool                `json:"b,string"`
		I    int                 `json:"i,string"`
		When time.Time           `json:"when,string"` //nolint:staticcheck
	}{
		M:    htmlQuotedMarshaler{},
		T:    htmlQuotedText("x"),
		S:    "<&>",
		B:    true,
		I:    12,
		When: time.Date(2024, 5, 6, 7, 8, 9, 0, time.UTC),
	})
}

func TestMarshalReplacesInvalidUTF8(t *testing.T) {
	got := marshalString(t, "a\xffb<")
	const want = "\"a\ufffdb\\u003c\""
	if got != want {
		t.Fatalf("Marshal invalid UTF-8 = %q, want %q", got, want)
	}
	// MarshalFast keeps the raw bytes.
	fast, err := MarshalFast("a\xffb<")
	if err != nil {
		t.Fatalf("MarshalFast: %v", err)
	}
	const wantFast = "\"a\xffb<\""
	if string(fast) != wantFast {
		t.Fatalf("MarshalFast invalid UTF-8 = %q, want %q", fast, wantFast)
	}
}

func TestEncoderEscapeHTML(t *testing.T) {
	const in = "<>&\u2028\u2029"
	const escaped = `"\u003c\u003e\u0026\u2028\u2029"`
	const noHTML = "\"<>&\\u2028\\u2029\""

	var buf bytes.Buffer
	enc := NewEncoder(&buf)
	if err := enc.Encode(in); err != nil {
		t.Fatalf("Encode default: %v", err)
	}
	if buf.String() != escaped {
		t.Fatalf("default Encode = %q, want %q", buf.String(), escaped)
	}

	buf.Reset()
	enc.SetEscapeHTML(false)
	if err := enc.Encode(in); err != nil {
		t.Fatalf("Encode without HTML escaping: %v", err)
	}
	if buf.String() != noHTML {
		t.Fatalf("SetEscapeHTML(false) Encode = %q, want %q", buf.String(), noHTML)
	}

	buf.Reset()
	enc.SetEscapeHTML(true)
	if err := enc.Encode(in); err != nil {
		t.Fatalf("Encode with HTML escaping: %v", err)
	}
	if buf.String() != escaped {
		t.Fatalf("SetEscapeHTML(true) Encode = %q, want %q", buf.String(), escaped)
	}

	buf.Reset()
	enc.Init(&buf)
	if err := enc.Encode(in); err != nil {
		t.Fatalf("Encode after Init: %v", err)
	}
	if buf.String() != escaped {
		t.Fatalf("Init Encode = %q, want %q", buf.String(), escaped)
	}
}

func TestEncoderEscapeHTMLLargeValue(t *testing.T) {
	big := strings.Repeat("<a>&\u2028", 3000)
	for _, escape := range []bool{true, false} {
		var got, want bytes.Buffer
		senc := NewEncoder(&got)
		senc.SetEscapeHTML(escape)
		if err := senc.Encode(big); err != nil {
			t.Fatalf("Encode escape=%v: %v", escape, err)
		}
		jenc := stdjson.NewEncoder(&want)
		jenc.SetEscapeHTML(escape)
		if err := jenc.Encode(big); err != nil {
			t.Fatalf("encoding/json Encode escape=%v: %v", escape, err)
		}
		if got.String() != strings.TrimSuffix(want.String(), "\n") {
			t.Fatalf("Encode escape=%v differs from encoding/json", escape)
		}
	}
}

func TestMarshalRawHooksCompactAndEscape(t *testing.T) {
	checkStdlibMarshal(t, "raw hook", htmlRawHook{})
	checkStdlibMarshal(t, "raw hook ptr", &htmlRawHook{})

	rawSamples := []string{
		`null`,
		`true`,
		`false`,
		`0`,
		`-1.5e+10`,
		`"<a>&"`,
		` [ 1 , 2 ] `,
		` { "a" : [ { "b" : "\u003c" } ] } `,
		`"\u2028\u2029"`,
		"\"a\u2028b<>&\"",
		`{"\u003c":"&"}`,
		` [ ] `,
		` { } `,
		`"\/\u0041"`,
		`{"a":"\"<&>"}`,
		` { "k" : "\u2028<&>" } `,
	}
	for _, raw := range rawSamples {
		got, err := Marshal(RawMessage(raw))
		if err != nil {
			t.Fatalf("Marshal(RawMessage(%q)): %v", raw, err)
		}
		want, err := stdjson.Marshal(stdjson.RawMessage(raw))
		if err != nil {
			t.Fatalf("encoding/json.Marshal(RawMessage(%q)): %v", raw, err)
		}
		if !bytes.Equal(got, want) {
			t.Fatalf("Marshal(RawMessage(%q)) = %q, want %q", raw, got, want)
		}
		nested, err := Marshal(struct {
			R RawMessage `json:"r"`
		}{RawMessage(raw)})
		if err != nil {
			t.Fatalf("nested Marshal(RawMessage(%q)): %v", raw, err)
		}
		wantNested, err := stdjson.Marshal(struct {
			R stdjson.RawMessage `json:"r"`
		}{stdjson.RawMessage(raw)})
		if err != nil {
			t.Fatalf("nested encoding/json Marshal(RawMessage(%q)): %v", raw, err)
		}
		if !bytes.Equal(nested, wantNested) {
			t.Fatalf("nested Marshal(RawMessage(%q)) = %q, want %q",
				raw, nested, wantNested)
		}
	}

	rs, err := Marshal(RawString(`"<a&>"`))
	if err != nil {
		t.Fatalf("Marshal(RawString): %v", err)
	}
	wantRS, err := stdjson.Marshal(stdjson.RawMessage(`"<a&>"`))
	if err != nil {
		t.Fatalf("encoding/json.Marshal(RawMessage): %v", err)
	}
	if !bytes.Equal(rs, wantRS) {
		t.Fatalf("Marshal(RawString) = %q, want %q", rs, wantRS)
	}

	// The code rejects invalid raw output, as encoding/json does.
	for _, raw := range []string{` [} `, ``, `tru`, `{"a":}`, `"unterminated`} {
		got, err := Marshal(RawMessage(raw))
		if err == nil {
			t.Fatalf("Marshal(RawMessage(%q)) error = nil, want error", raw)
		}
		if len(got) != 0 {
			t.Fatalf("Marshal(RawMessage(%q)) = %q, want no output on error", raw, got)
		}
	}
	got, err := Marshal(htmlInvalidRawHook{})
	if err == nil {
		t.Fatalf("Marshal(invalid raw hook) = %q, nil, want error", got)
	}
	_, err = Marshal(htmlFailHook{})
	if !errors.Is(err, errHTMLHook) {
		t.Fatalf("Marshal(failing raw hook) error = %v, want %v", err, errHTMLHook)
	}
}

type stdHTMLRawHook struct{}

func (stdHTMLRawHook) MarshalJSON() ([]byte, error) {
	return []byte(` { "v" : "<&>\u2028" , "n" : [ 1 , 2 ] } `), nil
}

func TestEncoderRawHookEscapeHTML(t *testing.T) {
	for _, escape := range []bool{true, false} {
		for _, v := range []any{
			htmlRawHook{},
			map[string]any{"r": stdjson.RawMessage(` "<a>&\u2028\u2029" `)},
			map[string]any{"r": stdjson.RawMessage("\"a\u2028b<>&\"")},
		} {
			var got, want bytes.Buffer
			senc := NewEncoder(&got)
			senc.SetEscapeHTML(escape)
			jenc := stdjson.NewEncoder(&want)
			jenc.SetEscapeHTML(escape)
			stdV := v
			if _, ok := v.(htmlRawHook); ok {
				stdV = stdHTMLRawHook{}
			}
			if err := senc.Encode(v); err != nil {
				t.Fatalf("Encode(escape=%v, %T): %v", escape, v, err)
			}
			if err := jenc.Encode(stdV); err != nil {
				t.Fatalf("encoding/json Encode(escape=%v, %T): %v", escape, v, err)
			}
			if got.String() != strings.TrimSuffix(want.String(), "\n") {
				t.Fatalf("Encode(escape=%v, %T) = %q, want %q",
					escape, v, got.String(), strings.TrimSuffix(want.String(), "\n"))
			}
		}
	}
}

func htmlEscapeSamples() []string {
	var out []string
	tokens := []string{
		"<", ">", "&", "\u2028", "\u2029", `"`, `\`, "\x00", "\n",
		"é", "…", "→", "€",
	}
	lengths := []int{0, 1, 2, 7, 8, 9, 15, 16, 17, 31, 32, 33, 40, 63, 64, 65, 96, 97}
	for _, n := range lengths {
		base := strings.Repeat("a", n)
		out = append(out, base)
		for _, tok := range tokens {
			if n == 0 {
				out = append(out, tok)
				continue
			}
			out = append(out, tok+base[:n-1])
			if n > 1 {
				out = append(out, base[:n/2]+tok+base[n/2:])
			}
			out = append(out, base[:n-1]+tok)
		}
	}
	out = append(out,
		"<>&\u2028\u2029",
		strings.Repeat("<>&", 40),
		strings.Repeat("a<", 50),
		strings.Repeat("a\u2028", 20),
		"plain "+strings.Repeat("x", 200)+"<tail>&",
	)
	return out
}

func TestHTMLEscapingMatchesEncodingJSON(t *testing.T) {
	samples := htmlEscapeSamples()

	var sjBuf, stdBuf bytes.Buffer
	senc := NewEncoder(&sjBuf)
	senc.SetEscapeHTML(false)
	jenc := stdjson.NewEncoder(&stdBuf)
	jenc.SetEscapeHTML(false)

	for _, s := range samples {
		got, err := Marshal(s)
		if err != nil {
			t.Fatalf("Marshal(%q): %v", s, err)
		}
		want, err := stdjson.Marshal(s)
		if err != nil {
			t.Fatalf("encoding/json.Marshal(%q): %v", s, err)
		}
		if !bytes.Equal(got, want) {
			t.Fatalf("Marshal(%q) = %q, want %q", s, got, want)
		}

		gotArr, err := Marshal([]string{s, "b", s})
		if err != nil {
			t.Fatalf("Marshal([]string{%q}): %v", s, err)
		}
		wantArr, err := stdjson.Marshal([]string{s, "b", s})
		if err != nil {
			t.Fatalf("encoding/json.Marshal([]string{%q}): %v", s, err)
		}
		if !bytes.Equal(gotArr, wantArr) {
			t.Fatalf("Marshal([]string{%q}) = %q, want %q", s, gotArr, wantArr)
		}

		gotMap, err := Marshal(map[string]string{s: s})
		if err != nil {
			t.Fatalf("Marshal(map[%q]): %v", s, err)
		}
		wantMap, err := stdjson.Marshal(map[string]string{s: s})
		if err != nil {
			t.Fatalf("encoding/json.Marshal(map[%q]): %v", s, err)
		}
		if !bytes.Equal(gotMap, wantMap) {
			t.Fatalf("Marshal(map[%q]) = %q, want %q", s, gotMap, wantMap)
		}

		sjBuf.Reset()
		stdBuf.Reset()
		if err := senc.Encode(s); err != nil {
			t.Fatalf("Encode(%q): %v", s, err)
		}
		if err := jenc.Encode(s); err != nil {
			t.Fatalf("encoding/json.Encode(%q): %v", s, err)
		}
		if sjBuf.String() != strings.TrimSuffix(stdBuf.String(), "\n") {
			t.Fatalf("SetEscapeHTML(false) Encode(%q) = %q, want %q",
				s, sjBuf.String(), strings.TrimSuffix(stdBuf.String(), "\n"))
		}
	}
}

func TestHTMLEscapingU2028BeforeEscape(t *testing.T) {
	cases := []string{
		"a\u2028b<>&",
		"prefix-1234567890\u2028<",
		strings.Repeat("a", 20) + "\u2028<" + strings.Repeat("b", 50),
		strings.Repeat("x", 61) + "\u2028" + strings.Repeat("y", 10) + "&",
		strings.Repeat("a", 64) + "\u2029" + "\\" + strings.Repeat("z", 40),
		strings.Repeat("a", 64) + "\u2029\"" + strings.Repeat("z", 40),
		strings.Repeat("q", 7) + "\u2028" + strings.Repeat("w", 9) + "<",
	}
	for _, s := range cases {
		checkStdlibMarshal(t, "string", s)
		checkStdlibMarshal(t, "slice", []string{s})
		if strings.ContainsAny(s, "\\\"") {
			continue
		}
		raw, err := Marshal(RawMessage("\"" + s + "\""))
		if err != nil {
			t.Fatalf("Marshal(RawMessage): %v", err)
		}
		want, err := stdjson.Marshal(stdjson.RawMessage("\"" + s + "\""))
		if err != nil {
			t.Fatalf("encoding/json.Marshal(RawMessage): %v", err)
		}
		if !bytes.Equal(raw, want) {
			t.Fatalf("Marshal(RawMessage(%q)) = %q, want %q", s, raw, want)
		}
	}
}

func TestHTMLEscapingU2028AllPositions(t *testing.T) {
	for n := 1; n <= 40; n++ {
		for pos := 0; pos+3 <= n; pos++ {
			for _, seq := range []string{"\u2028", "\u2029"} {
				s := strings.Repeat("a", pos) + seq + strings.Repeat("b", n-pos-3)
				got, err := Marshal(s)
				if err != nil {
					t.Fatalf("Marshal(len %d, pos %d): %v", n, pos, err)
				}
				want, err := stdjson.Marshal(s)
				if err != nil {
					t.Fatalf("encoding/json.Marshal(len %d, pos %d): %v", n, pos, err)
				}
				if !bytes.Equal(got, want) {
					t.Fatalf("Marshal(len %d, pos %d, %q) = %q, want %q",
						n, pos, seq, got, want)
				}
			}
		}
	}
}
