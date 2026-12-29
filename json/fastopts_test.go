package json_test

import (
	"bytes"
	"encoding"
	stdjson "encoding/json"
	"errors"
	"fmt"
	"math"
	"reflect"
	"sort"
	"strings"
	"testing"

	sj "github.com/sleepingeight/sj"
	sjjson "github.com/sleepingeight/sj/json"
)

// fastErrClass names the encoding/json error category of err for parity checks
// between Unmarshal and UnmarshalFast.
func fastErrClass(err error) string {
	if err == nil {
		return "nil"
	}
	if _, ok := errors.AsType[*sjjson.SyntaxError](err); ok {
		return "syntax"
	}
	if _, ok := errors.AsType[*sjjson.UnmarshalTypeError](err); ok {
		return "type"
	}
	return fmt.Sprintf("%T", err)
}

// fastMapKeys extracts the top-level object keys in output order from a JSON
// object that MarshalFast produces.
func fastMapKeys(t *testing.T, data []byte) []string {
	t.Helper()
	dec := sjjson.NewDecoder(bytes.NewReader(data))
	tok, err := dec.Token()
	if err != nil {
		t.Fatalf("Token: %v", err)
	}
	if d, ok := tok.(sjjson.Delim); !ok || d != '{' {
		t.Fatalf("opening token = %v, want '{'", tok)
	}
	var keys []string
	for dec.More() {
		kt, err := dec.Token()
		if err != nil {
			t.Fatalf("key token: %v", err)
		}
		k, ok := kt.(string)
		if !ok {
			t.Fatalf("key token type %T", kt)
		}
		keys = append(keys, k)
		var skip any
		if err := dec.Decode(&skip); err != nil {
			t.Fatalf("skip value: %v", err)
		}
	}
	return keys
}

func TestMarshalFastMapOrder(t *testing.T) {
	m := make(map[string]int, 64)
	for i := range 64 {
		m[fmt.Sprintf("k%02d", i)] = i
	}
	slow, err := sjjson.Marshal(m)
	if err != nil {
		t.Fatal(err)
	}
	slowKeys := fastMapKeys(t, slow)
	if !sort.StringsAreSorted(slowKeys) {
		t.Fatalf("Marshal keys not sorted: %v", slowKeys)
	}

	var slowVal, fastVal map[string]int
	if err := sjjson.Unmarshal(slow, &slowVal); err != nil {
		t.Fatal(err)
	}
	unsorted := false
	for range 16 {
		fast, err := sjjson.MarshalFast(m)
		if err != nil {
			t.Fatal(err)
		}
		keys := fastMapKeys(t, fast)
		if !sort.StringsAreSorted(keys) {
			unsorted = true
		}
		var got map[string]int
		if err := sjjson.Unmarshal(fast, &got); err != nil {
			t.Fatalf("UnmarshalFast output invalid: %v\n%s", err, fast)
		}
		if !reflect.DeepEqual(got, slowVal) {
			t.Fatalf("MarshalFast map value = %v, want %v", got, slowVal)
		}
		fastVal = got
	}
	if !unsorted {
		t.Fatal("MarshalFast sorted map keys in every attempt; want map iteration order")
	}
	if !reflect.DeepEqual(fastVal, slowVal) {
		t.Fatalf("decoded maps differ: fast=%v slow=%v", fastVal, slowVal)
	}

	// The encoder for map[string]any has its own fast path. That path must
	// also skip the map key sort and keep map iteration order.
	mAny := make(map[string]any, 64)
	for i := range 64 {
		mAny[fmt.Sprintf("k%02d", i)] = []any{i, map[string]any{"v": i}}
	}
	slowAnyOut, err := sjjson.Marshal(mAny)
	if err != nil {
		t.Fatal(err)
	}
	var slowAnyVal, fastAnyVal map[string]any
	if err := sjjson.Unmarshal(slowAnyOut, &slowAnyVal); err != nil {
		t.Fatal(err)
	}
	unsortedAny := false
	for range 16 {
		fastAnyOut, err := sjjson.MarshalFast(mAny)
		if err != nil {
			t.Fatal(err)
		}
		keys := fastMapKeys(t, fastAnyOut)
		if !sort.StringsAreSorted(keys) {
			unsortedAny = true
		}
		var got map[string]any
		if err := sjjson.Unmarshal(fastAnyOut, &got); err != nil {
			t.Fatalf("UnmarshalFast any output invalid: %v\n%s", err, fastAnyOut)
		}
		if !rfcEqualJSON(got, slowAnyVal) {
			t.Fatalf("map[string]any value = %#v, want %#v", got, slowAnyVal)
		}
		fastAnyVal = got
	}
	if !unsortedAny {
		t.Fatal("MarshalFast sorted map[string]any keys in every attempt")
	}
	if !rfcEqualJSON(fastAnyVal, slowAnyVal) {
		t.Fatalf("decoded map[string]any differ: fast=%#v slow=%#v", fastAnyVal, slowAnyVal)
	}

	// A single-key map is identical either way.
	one := map[string]int{"only": 1}
	slowOne, _ := sjjson.Marshal(one)
	fastOne, _ := sjjson.MarshalFast(one)
	if !bytes.Equal(slowOne, fastOne) {
		t.Fatalf("single-key map: fast=%s slow=%s", fastOne, slowOne)
	}
}

func TestMarshalFastStringsNoHTMLEscape(t *testing.T) {
	special := "<>&\u2028\u2029"
	type payload struct {
		S    string            `json:"s"`
		Q    string            `json:"q,string"`
		List []string          `json:"list"`
		Map  map[string]string `json:"map"`
		Key  string            `json:"html<key>"`
	}
	v := payload{
		S:    special,
		Q:    special,
		List: []string{special, special + "x"},
		Map:  map[string]string{"<&>": special},
		Key:  special,
	}
	slow, err := sjjson.Marshal(v)
	if err != nil {
		t.Fatal(err)
	}
	fast, err := sjjson.MarshalFast(v)
	if err != nil {
		t.Fatal(err)
	}
	for _, esc := range []string{`\u003c`, `\u003e`, `\u0026`, `\u2028`, `\u2029`} {
		if !bytes.Contains(slow, []byte(esc)) {
			t.Fatalf("Marshal output missing %s: %s", esc, slow)
		}
		if bytes.Contains(fast, []byte(esc)) {
			t.Fatalf("MarshalFast output contains escaped %s: %s", esc, fast)
		}
	}
	if !bytes.Contains(fast, []byte(special)) {
		t.Fatalf("MarshalFast output missing raw special bytes: %q", fast)
	}
	var slowVal, fastVal payload
	if err := sjjson.Unmarshal(slow, &slowVal); err != nil {
		t.Fatal(err)
	}
	if err := sjjson.Unmarshal(fast, &fastVal); err != nil {
		t.Fatalf("UnmarshalFast output invalid: %v\n%s", err, fast)
	}
	if !reflect.DeepEqual(slowVal, fastVal) {
		t.Fatalf("decoded values differ:\nslow=%#v\nfast=%#v", slowVal, fastVal)
	}

	// Marshal replaces invalid UTF-8 in strings with U+FFFD, the same as
	// encoding/json. MarshalFast copies the invalid bytes raw and escapes less.
	rawBad := []byte{0xff, '<'}
	invalid := string(rawBad)
	bad := struct {
		S string `json:"s"`
	}{invalid}
	slowBad, err := sjjson.Marshal(bad)
	if err != nil {
		t.Fatal(err)
	}
	fastBad, err := sjjson.MarshalFast(bad)
	if err != nil {
		t.Fatal(err)
	}
	if bytes.Contains(slowBad, []byte{0xff}) || !bytes.Contains(slowBad, []byte("\uFFFD")) ||
		!bytes.Contains(slowBad, []byte(`\u003c`)) {
		t.Fatalf("Marshal invalid byte output = %q", slowBad)
	}
	if !bytes.Contains(fastBad, []byte{0xff, '<'}) || bytes.Contains(fastBad, []byte(`\u003c`)) {
		t.Fatalf("MarshalFast invalid byte output = %q", fastBad)
	}
	var badFast struct {
		S string `json:"s"`
	}
	if err := sjjson.UnmarshalFast(fastBad, &badFast); err != nil || badFast.S != invalid {
		t.Fatalf("UnmarshalFast invalid bytes = %q, %v", badFast.S, err)
	}
}

type fastRawMarshaler struct {
	body []byte
	err  error
}

func (m fastRawMarshaler) MarshalJSON() ([]byte, error) { return m.body, m.err }

type fastRawJSONHook struct {
	body []byte
}

func (h fastRawJSONHook) RawJSON() ([]byte, error) { return h.body, nil }

type fastTextMarshaler string

func (s fastTextMarshaler) MarshalText() ([]byte, error) { return []byte(s), nil }

var _ encoding.TextMarshaler = fastTextMarshaler("")

func TestMarshalFastStringBoundaries(t *testing.T) {
	specials := []string{
		`"`, `\\`, "\x00", "\x1f", "<", ">", "&", "\u2028", "\u2029", "\xff",
	}
	rawBytes := []string{"<", ">", "&", "\u2028", "\u2029"}
	for n := range 71 {
		cases := []string{strings.Repeat("a", n)}
		if n > 0 {
			for _, sp := range specials {
				for _, pos := range []int{0, n / 2, n - 1} {
					cases = append(cases, fmt.Sprintf("%sa%s",
						strings.Repeat("a", pos), sp+strings.Repeat("a", n-pos-1)))
				}
			}
		}
		for _, s := range cases {
			out, err := sjjson.MarshalFast(s)
			if err != nil {
				t.Fatalf("len=%d MarshalFast(%q): %v", n, s, err)
			}
			var got string
			if err := sjjson.UnmarshalFast(out, &got); err != nil {
				t.Fatalf("len=%d UnmarshalFast(%q) from %q: %v", n, s, out, err)
			}
			if got != s {
				t.Fatalf("len=%d roundtrip = %q, want %q (json %q)", n, got, s, out)
			}
			for _, raw := range rawBytes {
				if strings.Contains(s, raw) && !bytes.Contains(out, []byte(raw)) {
					t.Fatalf("len=%d MarshalFast escaped %q in %q", n, raw, s)
				}
			}
		}
	}
}

func TestMarshalFastRawValueVerbatim(t *testing.T) {
	spaced := []byte(" { \"a\" : \"<&>\" } ")
	cases := []struct {
		name string
		v    any
		want []byte
	}{
		{"RawMessage", sjjson.RawMessage(spaced), spaced},
		{"RawString", sj.RawString(" \"<&>\" "), []byte(" \"<&>\" ")},
		{"MarshalJSON", fastRawMarshaler{body: spaced}, spaced},
		{"RawJSONHook", fastRawJSONHook{body: spaced}, spaced},
		{"RawMessageInvalid", sjjson.RawMessage("{bad"), []byte("{bad")},
		{"RawJSONHookInvalid", fastRawJSONHook{body: []byte("not json")}, []byte("not json")},
		{"StructRawField", struct {
			R sjjson.RawMessage `json:"r"`
		}{spaced}, []byte(`{"r": { "a" : "<&>" } }`)},
		{"StructRawStringField", struct {
			R sj.RawString `json:"r"`
		}{sj.RawString(`"<&>"`)}, []byte(`{"r":"<&>"}`)},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			fast, err := sjjson.MarshalFast(tc.v)
			if err != nil {
				t.Fatalf("MarshalFast err = %v", err)
			}
			if !bytes.Equal(fast, tc.want) {
				t.Fatalf("MarshalFast = %q, want %q", fast, tc.want)
			}
		})
	}

	// Marshal validates and compacts the same raw inputs.
	slow, err := sjjson.Marshal(sjjson.RawMessage(spaced))
	if err != nil || !bytes.Equal(slow, []byte(`{"a":"\u003c\u0026\u003e"}`)) {
		t.Fatalf("Marshal RawMessage = %q, %v", slow, err)
	}
	if _, err := sjjson.Marshal(sjjson.RawMessage("{bad")); err == nil {
		t.Fatal("Marshal accepted invalid RawMessage")
	}
	if _, err := sjjson.Marshal(fastRawJSONHook{body: []byte("not json")}); err == nil {
		t.Fatal("Marshal accepted invalid RawJSON hook output")
	}
}

func TestMarshalFastParityOutsideDroppedGuarantees(t *testing.T) {
	type inner struct {
		X int    `json:"x"`
		Y string `json:"y"`
	}
	type zeroInt int
	type sampled struct {
		A      int               `json:"a"`
		B      string            `json:"b,omitempty"`
		C      int               `json:"c,string"`
		D      *int              `json:"d"`
		E      []byte            `json:"e"`
		F      float64           `json:"f"`
		I      inner             `json:"i"`
		Arr    [3]int            `json:"arr"`
		Z      zeroInt           `json:"z,omitzero"`
		T      fastTextMarshaler `json:"t"`
		M      map[string]int    `json:"m"`
		Raw    sjjson.RawMessage `json:"raw"`
		Nested map[string]inner  `json:"nested"`
	}
	n := 7
	values := []struct {
		name string
		v    any
	}{
		{"int", 42},
		{"negint", -17},
		{"float", 1.5e300},
		{"floatTiny", 5e-324},
		{"floatInt", 1e20},
		{"nil", nil},
		{"bool", true},
		{"string", "plain"},
		{"bytes", []byte{0, 1, 2, 250}},
		{"nilslice", []int(nil)},
		{"slice", []int{1, 2, 3}},
		{"strings", []string{"a", "b"}},
		{"nilptr", (*int)(nil)},
		{"ptr", &n},
		{"singleMap", map[string]int{"only": 9}},
		{"struct", sampled{
			A: 1, C: 5, D: &n, E: []byte("hi"), F: 0.125,
			I: inner{X: 2, Y: "z"}, Arr: [3]int{4, 5, 6},
			T: fastTextMarshaler("txt"), M: map[string]int{"k": 1},
			Raw:    sjjson.RawMessage(`{"r":1}`),
			Nested: map[string]inner{"e": {X: 3, Y: "q"}},
		}},
		{"structNoRawHTML", sampled{
			A: 2, B: "nonempty", C: -3, D: nil, F: 2.25,
			I: inner{X: 4, Y: "w"}, Arr: [3]int{7, 8, 9},
			Z: 1, T: fastTextMarshaler("ok"), M: nil, Raw: nil,
		}},
	}
	for _, tc := range values {
		t.Run(tc.name, func(t *testing.T) {
			slow, slowErr := sjjson.Marshal(tc.v)
			fast, fastErr := sjjson.MarshalFast(tc.v)
			if (slowErr == nil) != (fastErr == nil) {
				t.Fatalf("error mismatch: slow=%v fast=%v", slowErr, fastErr)
			}
			if slowErr != nil {
				if reflect.TypeOf(slowErr) != reflect.TypeOf(fastErr) ||
					slowErr.Error() != fastErr.Error() {
					t.Fatalf("error = %T(%v), want %T(%v)",
						fastErr, fastErr, slowErr, slowErr)
				}
				return
			}
			if !bytes.Equal(slow, fast) {
				t.Fatalf("MarshalFast = %s, Marshal = %s", fast, slow)
			}
		})
	}

	errCases := []struct {
		name string
		v    any
	}{
		{"func", func() {}},
		{"chan", make(chan int)},
		{"complex", complex(1, 2)},
		{"boolMapKey", map[bool]int{true: 1}},
		{"nan", math.NaN()},
		{"inf", math.Inf(1)},
		{"nanStruct", struct {
			F float64 `json:"f"`
		}{math.NaN()}},
		{"hookError", fastRawMarshaler{err: errors.New("boom")}},
	}
	for _, tc := range errCases {
		t.Run("err_"+tc.name, func(t *testing.T) {
			_, slowErr := sjjson.Marshal(tc.v)
			_, fastErr := sjjson.MarshalFast(tc.v)
			if slowErr == nil || fastErr == nil {
				t.Fatalf("errors: slow=%v fast=%v, want both non-nil", slowErr, fastErr)
			}
			if reflect.TypeOf(slowErr) != reflect.TypeOf(fastErr) {
				t.Fatalf("error type = %T, want %T", fastErr, slowErr)
			}
			var use *sjjson.UnsupportedTypeError
			var uve *sjjson.UnsupportedValueError
			var me *sjjson.MarshalerError
			if !errors.As(slowErr, &use) && !errors.As(slowErr, &uve) &&
				!errors.As(slowErr, &me) {
				t.Fatalf("unexpected Marshal error type %T: %v", slowErr, slowErr)
			}
			if slowErr.Error() != fastErr.Error() {
				t.Fatalf("error message = %q, want %q", fastErr, slowErr)
			}
		})
	}
}

func TestEncoderSetSortMapKeys(t *testing.T) {
	m := make(map[string]int, 64)
	for i := range 64 {
		m[fmt.Sprintf("k%02d", i)] = i
	}
	var buf bytes.Buffer
	enc := sjjson.NewEncoder(&buf)
	if err := enc.Encode(m); err != nil {
		t.Fatal(err)
	}
	if keys := fastMapKeys(t, buf.Bytes()); !sort.StringsAreSorted(keys) {
		t.Fatalf("default Encoder keys not sorted: %v", keys)
	}

	enc.SetEscapeHTML(false)
	buf.Reset()
	if err := enc.Encode(m); err != nil {
		t.Fatal(err)
	}
	if keys := fastMapKeys(t, buf.Bytes()); !sort.StringsAreSorted(keys) {
		t.Fatalf("SetEscapeHTML(false) changed key order: %v", keys)
	}

	// The encoder escapes HTML when only the map key sort is off.
	htmlEnc := sjjson.NewEncoder(&buf)
	htmlEnc.SetSortMapKeys(false)
	unsortedHTML := false
	for range 16 {
		buf.Reset()
		if err := htmlEnc.Encode(m); err != nil {
			t.Fatal(err)
		}
		keys := fastMapKeys(t, buf.Bytes())
		if !sort.StringsAreSorted(keys) {
			unsortedHTML = true
		}
	}
	if !unsortedHTML {
		t.Fatal("SetSortMapKeys(false) sorted keys with HTML escaping on")
	}
	buf.Reset()
	if err := htmlEnc.Encode(map[string]string{"<&>": "<&>"}); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(buf.String(), `\u003c`) || !strings.Contains(buf.String(), `\u0026`) {
		t.Fatalf("HTML escaping was disabled: %s", buf.Bytes())
	}

	enc.SetSortMapKeys(false)
	unsorted := false
	for range 16 {
		buf.Reset()
		if err := enc.Encode(map[string]string{"<&>": "<&>", "b": "c"}); err != nil {
			t.Fatal(err)
		}
		if strings.Contains(buf.String(), `\u003c`) || strings.Contains(buf.String(), `\u0026`) {
			t.Fatalf("SetEscapeHTML(false) output escaped HTML: %s", buf.Bytes())
		}
		var got map[string]string
		if err := sjjson.Unmarshal(buf.Bytes(), &got); err != nil {
			t.Fatalf("encoder output invalid: %v\n%s", err, buf.Bytes())
		}
		if !reflect.DeepEqual(got, map[string]string{"<&>": "<&>", "b": "c"}) {
			t.Fatalf("decoded = %v", got)
		}
		buf.Reset()
		if err := enc.Encode(m); err != nil {
			t.Fatal(err)
		}
		if keys := fastMapKeys(t, buf.Bytes()); !sort.StringsAreSorted(keys) {
			unsorted = true
		}
	}
	if !unsorted {
		t.Fatal("SetSortMapKeys(false) still sorted keys")
	}

	enc.SetSortMapKeys(true)
	buf.Reset()
	if err := enc.Encode(m); err != nil {
		t.Fatal(err)
	}
	if keys := fastMapKeys(t, buf.Bytes()); !sort.StringsAreSorted(keys) {
		t.Fatalf("SetSortMapKeys(true) keys not sorted: %v", keys)
	}

	// A fresh encoder sorts again.
	buf.Reset()
	if err := sjjson.NewEncoder(&buf).Encode(m); err != nil {
		t.Fatal(err)
	}
	if keys := fastMapKeys(t, buf.Bytes()); !sort.StringsAreSorted(keys) {
		t.Fatalf("new Encoder keys not sorted: %v", keys)
	}
}

func TestUnmarshalFastAcceptsInvalidUTF8(t *testing.T) {
	invalid := string([]byte{0xff})
	repl := string([]byte{0xef, 0xbf, 0xbd})
	long := "\"" + invalid + strings.Repeat("a", 100) + "\""
	cases := []struct {
		name     string
		data     string
		tgt      any
		fastWant any
		slowWant any
	}{
		{"rootShort", "\"" + invalid + "\"", new(string), invalid, repl},
		{"rootWithSpace", "  \"" + invalid + "\"  ", new(string), invalid, repl},
		{
			"rootLong", long, new(string),
			invalid + strings.Repeat("a", 100), repl + strings.Repeat("a", 100),
		},
		{"rootEscaped", "\"a\xff\\n\"", new(string), "a\xff\n", "a" + repl + "\n"},
		{
			"objectValue",
			`{"k":"` + invalid + `"}`,
			new(map[string]string),
			map[string]string{"k": invalid},
			map[string]string{"k": repl},
		},
		{
			"objectKey", `{"` + invalid + `":1}`, new(map[string]int),
			map[string]int{invalid: 1}, map[string]int{repl: 1},
		},
		{"arrayValue", `["` + invalid + `"]`, new([]string), []string{invalid}, []string{repl}},
		{"nested", `{"a":["` + invalid + `"]}`, new(any), map[string]any{"a": []any{invalid}},
			map[string]any{"a": []any{repl}}},
		{"anyRoot", "\"" + invalid + "\"", new(any), invalid, repl},
		{"allBadSequences", `["` + string([]byte{0xed, 0xa0, 0x80}) + `"]`,
			new([]string), []string{string([]byte{0xed, 0xa0, 0x80})},
			[]string{repl + repl + repl}},
		{"withValidUTF8", `["日` + string([]byte{0xd1}) + `"]`,
			new([]string), []string{"日" + string([]byte{0xd1})},
			[]string{"日" + repl}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			data := []byte(tc.data)
			if !sjjson.Valid(data) {
				t.Fatalf("Valid(%q) = false, want true", data)
			}
			slowVal := reflect.New(reflect.TypeOf(tc.tgt).Elem()).Interface()
			if err := sjjson.Unmarshal(data, slowVal); err != nil {
				t.Fatalf("Unmarshal(%q) err = %v", data, err)
			}
			if got := reflect.ValueOf(slowVal).
				Elem().
				Interface(); !reflect.DeepEqual(
				got,
				tc.slowWant,
			) {
				t.Fatalf("Unmarshal = %#v, want %#v", got, tc.slowWant)
			}
			target := reflect.New(reflect.TypeOf(tc.tgt).Elem()).Interface()
			if err := sjjson.UnmarshalFast(data, target); err != nil {
				t.Fatalf("UnmarshalFast(%q) err = %v", data, err)
			}
			got := reflect.ValueOf(target).Elem().Interface()
			if !reflect.DeepEqual(got, tc.fastWant) {
				t.Fatalf("UnmarshalFast = %#v, want %#v", got, tc.fastWant)
			}

			// RawMessage keeps the value token bytes verbatim in both modes.
			for _, mode := range []struct {
				name string
				dec  func([]byte, any) error
			}{
				{"slow", sjjson.Unmarshal},
				{"fast", sjjson.UnmarshalFast},
			} {
				var raw sjjson.RawMessage
				if err := mode.dec(data, &raw); err != nil {
					t.Fatalf("%s RawMessage err = %v", mode.name, err)
				}
				if want := bytes.TrimSpace(data); !bytes.Equal(raw, want) {
					t.Fatalf("%s RawMessage = %q, want %q", mode.name, raw, want)
				}
			}
		})
	}
}

func TestUnmarshalFastRejectsMalformedGrammar(t *testing.T) {
	bad := []string{
		`"unterminated`,
		`{"a":}`,
		`{"a" 1}`,
		`[1,]`,
		`{"a":"` + string([]byte{0xff}),
		`["` + string([]byte{0xff}) + `"`,
		`["` + string([]byte{0xff}) + `"]x`,
		`["` + string([]byte{0xff}) + "\n" + `"]`,
		`{"a":"` + string([]byte{0xff}) + `","b":}`,
		`[` + string([]byte{0xff}) + `]`,
		string([]byte{0xff}),
		`{"a":01}`,
		`tru`,
	}
	for _, src := range bad {
		data := []byte(src)
		var slowAny, fastAny any
		slowErr := sjjson.Unmarshal(data, &slowAny)
		fastErr := sjjson.UnmarshalFast(data, &fastAny)
		if slowErr == nil {
			t.Fatalf("Unmarshal(%q) succeeded", data)
		}
		if fastErr == nil {
			t.Fatalf("UnmarshalFast(%q) succeeded with %#v, want error", data, fastAny)
		}
		if fastErrClass(slowErr) != fastErrClass(fastErr) {
			t.Fatalf("UnmarshalFast(%q) class = %s (%v), want %s (%v)",
				data, fastErrClass(fastErr), fastErr, fastErrClass(slowErr), slowErr)
		}
	}
}

func TestUnmarshalFastMatchesUnmarshalOnValidInputs(t *testing.T) {
	type record struct {
		Name string            `json:"name"`
		Age  int               `json:"age"`
		Tags []string          `json:"tags"`
		Meta map[string]string `json:"meta,omitempty"`
		Raw  sjjson.RawMessage `json:"raw,omitempty"`
	}
	docs := []string{
		`null`, `true`, `false`, `0`, `-1`, `12345678901234567890`, `1.25e-3`,
		`"plain"`, `"\\u0041\\n\\t\\"x\\""`, `[]`, `{}`,
		`[1,2.5,"x",null,true,{"a":[1,2,3]}]`,
		`{"name":"n","age":3,"tags":["a","b"],"meta":{"k":"v"},"raw":{"x":[1]}}`,
		" { \"a\" : 1 , \"b\" : [ true , null ] } ",
		string([]byte{0xef, 0xbb, 0xbf, '{', '}'}), // both packages reject a BOM
	}
	for _, src := range docs {
		data := []byte(src)
		var slowAny, fastAny any
		slowErr := sjjson.Unmarshal(data, &slowAny)
		fastErr := sjjson.UnmarshalFast(data, &fastAny)
		if fastErrClass(slowErr) != fastErrClass(fastErr) {
			t.Fatalf("%q: error classes slow=%v fast=%v", data, slowErr, fastErr)
		}
		if slowErr == nil && !rfcEqualJSON(slowAny, fastAny) {
			t.Fatalf("%q: values slow=%#v fast=%#v", data, slowAny, fastAny)
		}
		var slowRec, fastRec record
		slowErr = sjjson.Unmarshal(data, &slowRec)
		fastErr = sjjson.UnmarshalFast(data, &fastRec)
		if fastErrClass(slowErr) != fastErrClass(fastErr) {
			t.Fatalf("%q record: error classes slow=%v fast=%v", data, slowErr, fastErr)
		}
		if slowErr == nil && !reflect.DeepEqual(slowRec, fastRec) {
			t.Fatalf("%q record: slow=%#v fast=%#v", data, slowRec, fastRec)
		}
		var slowRaw, fastRaw sjjson.RawMessage
		slowErr = sjjson.Unmarshal(data, &slowRaw)
		fastErr = sjjson.UnmarshalFast(data, &fastRaw)
		if fastErrClass(slowErr) != fastErrClass(fastErr) {
			t.Fatalf("%q raw: error classes slow=%v fast=%v", data, slowErr, fastErr)
		}
		if slowErr == nil && !bytes.Equal(slowRaw, fastRaw) {
			t.Fatalf("%q raw: slow=%q fast=%q", data, slowRaw, fastRaw)
		}
	}
}

func TestUnmarshalFastMatchesUnmarshalErrors(t *testing.T) {
	type rec struct {
		A int `json:"a"`
	}
	cases := []struct {
		name string
		data string
		tgt  func() any
	}{
		{"nilTarget", `{}`, func() any { return nil }},
		{"nonPointerTarget", `{}`, func() any { return 0 }},
		{"nilPointerTarget", `{}`, func() any { var p *int; return p }},
		{"typeMismatch", `{"a":"str"}`, func() any { return new(rec) }},
		{"numberOverflow", `1e400`, func() any { return new(any) }},
		{"invalidSyntax", `{"a":`, func() any { return new(rec) }},
		{"trailingContent", `{}{}`, func() any { return new(any) }},
		{"depthLimit", strings.Repeat("[", 10001) + strings.Repeat("]", 10001),
			func() any { return new(any) }},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			data := []byte(tc.data)
			slowErr := sjjson.Unmarshal(data, tc.tgt())
			fastErr := sjjson.UnmarshalFast(data, tc.tgt())
			if slowErr == nil || fastErr == nil {
				t.Fatalf("errors: slow=%v fast=%v, want both non-nil", slowErr, fastErr)
			}
			if fastErrClass(slowErr) != fastErrClass(fastErr) {
				t.Fatalf("class fast=%s (%v) slow=%s (%v)",
					fastErrClass(fastErr), fastErr, fastErrClass(slowErr), slowErr)
			}
			if reflect.TypeOf(slowErr) != reflect.TypeOf(fastErr) {
				t.Fatalf("type fast=%T slow=%T", fastErr, slowErr)
			}
			if slowErr.Error() != fastErr.Error() {
				t.Fatalf("message fast=%q slow=%q", fastErr, slowErr)
			}
		})
	}
}

// fastInvalidUTF8RFC lists the JSONTestSuite n_ files that UnmarshalFast
// accepts. All of them are syntactically valid documents with invalid UTF-8
// inside a string as their only defect.
var fastInvalidUTF8RFC = map[string]bool{
	"n_string_UTF-8_invalid_sequence.json":         true,
	"n_string_UTF8_surrogate_U+D800.json":          true,
	"n_string_invalid_utf-8.json":                  true,
	"n_string_iso_latin_1.json":                    true,
	"n_string_lone_utf8_continuation_byte.json":    true,
	"n_string_not_in_unicode_range.json":           true,
	"n_string_overlong_sequence_2_bytes.json":      true,
	"n_string_overlong_sequence_6_bytes.json":      true,
	"n_string_overlong_sequence_6_bytes_null.json": true,
	"n_string_truncated-utf-8.json":                true,
}

func TestUnmarshalFastRFC8259JSONTestSuite(t *testing.T) {
	cases := loadRFC8259Corpus(t)
	var yAccepted, nRejected, iAccepted int
	for _, tc := range cases {
		data := tc.data
		var slowAny, fastAny any
		slowAnyErr := sjjson.Unmarshal(data, &slowAny)
		fastAnyErr := sjjson.UnmarshalFast(data, &fastAny)
		var slowRaw, fastRaw sjjson.RawMessage
		slowRawErr := sjjson.Unmarshal(data, &slowRaw)
		fastRawErr := sjjson.UnmarshalFast(data, &fastRaw)

		switch tc.kind {
		case 'y':
			yAccepted++
			if fastRawErr != nil {
				t.Errorf("%s: UnmarshalFast(RawMessage) err = %v, want nil", tc.name, fastRawErr)
			} else if !bytes.Equal(slowRaw, fastRaw) {
				t.Errorf("%s: RawMessage mismatch fast=%q slow=%q", tc.name, fastRaw, slowRaw)
			}
			if fastErrClass(slowAnyErr) != fastErrClass(fastAnyErr) ||
				(slowAnyErr != nil && slowAnyErr.Error() != fastAnyErr.Error()) {
				t.Errorf(
					"%s: UnmarshalFast(any) err = %v, want %v",
					tc.name,
					fastAnyErr,
					slowAnyErr,
				)
			}
			if slowAnyErr == nil && !rfcEqualJSON(slowAny, fastAny) {
				t.Errorf("%s: any values differ fast=%#v slow=%#v", tc.name, fastAny, slowAny)
			}
		case 'n':
			nRejected++
			if fastAnyErr == nil || fastRawErr == nil {
				// The only n_ files that either mode accepts hold invalid UTF-8
				// inside a string. encoding/json accepts them too: it replaces the
				// bytes with U+FFFD in decoded strings and keeps raw bytes verbatim.
				if !fastInvalidUTF8RFC[tc.name] {
					t.Errorf("%s: UnmarshalFast accepted non-exception n_ file", tc.name)
				}
				if slowAnyErr != nil || slowRawErr != nil {
					t.Errorf("%s: Unmarshal rejected invalid-UTF-8 n_ file: any=%v raw=%v",
						tc.name, slowAnyErr, slowRawErr)
				}
				if fastAnyErr != nil || fastRawErr != nil {
					t.Errorf("%s: UnmarshalFast partial acceptance: any=%v raw=%v",
						tc.name, fastAnyErr, fastRawErr)
				}
				if !sjjson.Valid(data) || !stdjson.Valid(data) {
					t.Errorf("%s: Valid = false for invalid UTF-8 string content", tc.name)
				}
				if !bytes.Equal(fastRaw, data) || !bytes.Equal(slowRaw, data) {
					t.Errorf(
						"%s: RawMessage slow=%q fast=%q, want %q",
						tc.name,
						slowRaw,
						fastRaw,
						data,
					)
				}
				continue
			}
			if fastInvalidUTF8RFC[tc.name] {
				t.Errorf(
					"%s: UnmarshalFast rejected invalid-UTF-8 n_ file: any=%v raw=%v",
					tc.name,
					fastAnyErr,
					fastRawErr,
				)
			}
			if fastErrClass(slowAnyErr) != fastErrClass(fastAnyErr) {
				t.Errorf("%s: UnmarshalFast(any) class = %s, want %s (%v vs %v)",
					tc.name, fastErrClass(fastAnyErr), fastErrClass(slowAnyErr),
					fastAnyErr, slowAnyErr)
			}
			if fastErrClass(slowRawErr) != fastErrClass(fastRawErr) {
				t.Errorf("%s: UnmarshalFast(RawMessage) class = %s, want %s (%v vs %v)",
					tc.name, fastErrClass(fastRawErr), fastErrClass(slowRawErr),
					fastRawErr, slowRawErr)
			}
		case 'i':
			iAccepted++
			if fastErrClass(slowAnyErr) != fastErrClass(fastAnyErr) {
				t.Errorf("%s: i_ class fast=%s slow=%s", tc.name,
					fastErrClass(fastAnyErr), fastErrClass(slowAnyErr))
			}
			if slowAnyErr == nil && !rfcEqualJSON(slowAny, fastAny) {
				t.Errorf("%s: i_ any values differ fast=%#v slow=%#v", tc.name, fastAny, slowAny)
			}
			if fastErrClass(slowRawErr) != fastErrClass(fastRawErr) {
				t.Errorf("%s: i_ raw class fast=%s slow=%s", tc.name,
					fastErrClass(fastRawErr), fastErrClass(slowRawErr))
			}
			if slowRawErr == nil && !bytes.Equal(slowRaw, fastRaw) {
				t.Errorf("%s: i_ RawMessage fast=%q slow=%q", tc.name, fastRaw, slowRaw)
			}
		}
	}
	if yAccepted != 103 || nRejected != 201 || iAccepted != 14 {
		t.Fatalf("corpus counts y=%d n=%d i=%d, want y=103 n=201 i=14",
			yAccepted, nRejected, iAccepted)
	}
}

// fastMapMutator deletes keys from its parent map when the encoder
// marshals it.
type fastMapMutator struct {
	m map[string]any
}

func (v fastMapMutator) MarshalJSON() ([]byte, error) {
	delete(v.m, "k03")
	v.m["added"] = 1
	return []byte("0"), nil
}

func TestMarshalFastUnsortedMapHookSnapshot(t *testing.T) {
	for _, n := range []int{5, 24, 70} {
		t.Run(fmt.Sprintf("n=%d", n), func(t *testing.T) {
			m := make(map[string]any, n)
			for i := range n {
				m[fmt.Sprintf("k%02d", i)] = i
			}
			m["k10"] = fastMapMutator{m: m}
			out, err := sjjson.MarshalFast(m)
			if err != nil {
				t.Fatalf("MarshalFast: %v", err)
			}
			if !sjjson.Valid(out) {
				t.Fatalf("MarshalFast output invalid: %.200s", out)
			}
			var got map[string]any
			if err := sjjson.Unmarshal(out, &got); err != nil {
				t.Fatalf("Unmarshal output: %v", err)
			}
			wantLen := n
			if n <= 10 {
				wantLen = n + 1 // k10 is a key beyond the generated range.
			}
			if len(got) != wantLen {
				t.Fatalf("entries = %d, want %d", len(got), wantLen)
			}
			for i := range n {
				k := fmt.Sprintf("k%02d", i)
				v, ok := got[k]
				if !ok {
					t.Fatalf("missing key %q in output", k)
				}
				if k == "k10" {
					if v != float64(0) {
						t.Fatalf("hook value = %#v, want 0", v)
					}
				} else if v != float64(i) {
					t.Fatalf("%s = %#v, want %d", k, v, i)
				}
			}
			if _, ok := got["added"]; ok {
				t.Fatal("hook-added key appeared in output")
			}
		})
	}
}

func TestMarshalFastTypedMaps(t *testing.T) {
	type item struct {
		A int    `json:"a"`
		B string `json:"b"`
	}
	for _, n := range []int{1, 2, 5, 8, 16, 17, 70} {
		t.Run(fmt.Sprintf("n=%d", n), func(t *testing.T) {
			ints := make(map[int64]string, n)
			uints := make(map[uint64][]uint64, n)
			strs := make(map[string]item, n)
			for i := range n {
				ints[int64(i)*7-3] = fmt.Sprintf("v%d", i)
				uints[uint64(i)*11+1] = []uint64{uint64(i), uint64(i + 1)}
				strs[fmt.Sprintf("key%04d", n-i)] = item{A: i, B: fmt.Sprintf("b%d", i)}
			}
			cases := []struct {
				name  string
				value any
				new   func() any
			}{
				{"int", ints, func() any { return new(map[int64]string) }},
				{"uint", uints, func() any { return new(map[uint64][]uint64) }},
				{"struct", strs, func() any { return new(map[string]item) }},
			}
			for _, tc := range cases {
				slow, err := sjjson.Marshal(tc.value)
				if err != nil {
					t.Fatalf("%s: Marshal: %v", tc.name, err)
				}
				fast, err := sjjson.MarshalFast(tc.value)
				if err != nil {
					t.Fatalf("%s: MarshalFast: %v", tc.name, err)
				}
				slowVal := tc.new()
				if err := sjjson.Unmarshal(slow, slowVal); err != nil {
					t.Fatalf("%s: Unmarshal slow: %v", tc.name, err)
				}
				fastVal := tc.new()
				if err := sjjson.Unmarshal(fast, fastVal); err != nil {
					t.Fatalf("%s: Unmarshal fast: %v\n%s", tc.name, err, fast)
				}
				if !reflect.DeepEqual(fastVal, slowVal) {
					t.Fatalf("%s: decoded values differ fast=%#v slow=%#v",
						tc.name, fastVal, slowVal)
				}
			}
		})
	}
}

func TestUnmarshalAfterUnmarshalFastReplacesUTF8(t *testing.T) {
	bad := []byte("\"\xff\"")
	var fast string
	if err := sjjson.UnmarshalFast(bad, &fast); err != nil {
		t.Fatalf("UnmarshalFast: %v", err)
	}
	if fast != string([]byte{0xff}) {
		t.Fatalf("UnmarshalFast string = %q", fast)
	}
	repl := string([]byte{0xef, 0xbf, 0xbd})
	for range 4 {
		var slow string
		if err := sjjson.Unmarshal(bad, &slow); err != nil || slow != repl {
			t.Fatalf("Unmarshal after UnmarshalFast = %q, %v; want U+FFFD", slow, err)
		}
		var raw sjjson.RawMessage
		if err := sjjson.Unmarshal(bad, &raw); err != nil || !bytes.Equal(raw, bad) {
			t.Fatalf("Unmarshal RawMessage after UnmarshalFast = %q, %v", raw, err)
		}
	}
}
