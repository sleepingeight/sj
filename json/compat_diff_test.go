package json_test

import (
	"bytes"
	stdjson "encoding/json"
	"encoding/json/jsontext"
	"errors"
	"fmt"
	"io"
	"math"
	"reflect"
	"strings"
	"testing"
	"time"

	sj "github.com/sleepingeight/sj"
	sjjson "github.com/sleepingeight/sj/json"
)

// Compile-time checks cover the encoding/json API aliases and the Options
// constructors that the facade provides for source compatibility.
var (
	_ sjjson.Marshaler          = diffMarshaler{}
	_ sjjson.Unmarshaler        = (*diffMarshaler)(nil)
	_ sjjson.TextMarshaler      = diffText{}
	_ sjjson.TextUnmarshaler    = (*diffText)(nil)
	_ sjjson.Marshaler          = sjjson.RawMessage(nil)
	_ sjjson.Unmarshaler        = (*sjjson.RawMessage)(nil)
	_ func() string             = sjjson.Delim('{').String
	_ func() sjjson.Options     = sjjson.DefaultOptionsV1
	_ func(bool) sjjson.Options = sjjson.CallMethodsWithLegacySemantics
	_ func(bool) sjjson.Options = sjjson.FormatByteArrayAsArray
	_ func(bool) sjjson.Options = sjjson.FormatBytesWithLegacySemantics
	_ func(bool) sjjson.Options = sjjson.FormatDurationAsNano
	_ func(bool) sjjson.Options = sjjson.MatchCaseSensitiveDelimiter
	_ func(bool) sjjson.Options = sjjson.MergeWithLegacySemantics
	_ func(bool) sjjson.Options = sjjson.OmitEmptyWithLegacySemantics
	_ func(bool) sjjson.Options = sjjson.ParseBytesWithLooseRFC4648
	_ func(bool) sjjson.Options = sjjson.ParseTimeWithLooseRFC3339
	_ func(bool) sjjson.Options = sjjson.ReportErrorsWithLegacySemantics
	_ func(bool) sjjson.Options = sjjson.StringifyWithLegacySemantics
	_ func(bool) sjjson.Options = sjjson.UnmarshalArrayFromAnyLength
)

// TestOptionsConstructors calls every Options helper that the facade
// re-exports. It checks that each boolean option yields a distinct, non-nil
// value, so the test exercises the constructors and does not only reference
// them.
func TestOptionsConstructors(t *testing.T) {
	if sjjson.DefaultOptionsV1() == nil {
		t.Fatal("DefaultOptionsV1() = nil")
	}
	constructors := []struct {
		name string
		fn   func(bool) sjjson.Options
	}{
		{"CallMethodsWithLegacySemantics", sjjson.CallMethodsWithLegacySemantics},
		{"FormatByteArrayAsArray", sjjson.FormatByteArrayAsArray},
		{"FormatBytesWithLegacySemantics", sjjson.FormatBytesWithLegacySemantics},
		{"FormatDurationAsNano", sjjson.FormatDurationAsNano},
		{"MatchCaseSensitiveDelimiter", sjjson.MatchCaseSensitiveDelimiter},
		{"MergeWithLegacySemantics", sjjson.MergeWithLegacySemantics},
		{"OmitEmptyWithLegacySemantics", sjjson.OmitEmptyWithLegacySemantics},
		{"ParseBytesWithLooseRFC4648", sjjson.ParseBytesWithLooseRFC4648},
		{"ParseTimeWithLooseRFC3339", sjjson.ParseTimeWithLooseRFC3339},
		{"ReportErrorsWithLegacySemantics", sjjson.ReportErrorsWithLegacySemantics},
		{"StringifyWithLegacySemantics", sjjson.StringifyWithLegacySemantics},
		{"UnmarshalArrayFromAnyLength", sjjson.UnmarshalArrayFromAnyLength},
	}
	for _, c := range constructors {
		on, off := c.fn(true), c.fn(false)
		if on == nil || off == nil {
			t.Errorf("%s: returned nil option (on=%v off=%v)", c.name, on, off)
		}
		if on == off {
			t.Errorf("%s: true and false yield the same option %v", c.name, on)
		}
	}
}

type diffEmbedded struct {
	E int `json:"e"`
	F string
}

type diffStruct struct {
	A      int
	B      string  `json:"b"`
	C      *int    `json:"c,omitempty"`
	D      []int   `json:"d,omitempty"`
	E      any     `json:"e,omitempty"`
	Quoted int     `json:"q,string"`
	Skip   string  `json:"-"`
	Ptr    *string `json:"ptr,omitempty"`
	diffEmbedded
	Hidden int `json:"hidden"`
}

type diffNumberStruct struct {
	N sjjson.Number  `json:"n"`
	P *sjjson.Number `json:"p,omitempty"`
	S []sjjson.Number
	M map[string]sjjson.Number
}

type diffMarshaler struct {
	V string
}

func (m diffMarshaler) MarshalJSON() ([]byte, error) {
	if m.V == "bad" {
		return nil, errors.New("marshal boom")
	}
	return []byte(`{"custom":` + fmt.Sprintf("%q", m.V) + `}`), nil
}

func (m *diffMarshaler) UnmarshalJSON(b []byte) error {
	m.V = "unmarshaled:" + string(b)
	return nil
}

type diffTextKey string

func (k *diffTextKey) UnmarshalText(b []byte) error {
	*k = diffTextKey("un:" + string(b))
	return nil
}

type diffText struct{ V string }

func (t diffText) MarshalText() ([]byte, error) {
	if t.V == "bad" {
		return nil, errors.New("text boom")
	}
	return []byte("text:" + t.V), nil
}

func (t *diffText) UnmarshalText(b []byte) error {
	t.V = "un:" + string(b)
	return nil
}

func TestNumberDifferential(t *testing.T) {
	lits := []string{
		"123", "", "0", "-0", "1e999", "-1.25e-3", "0.5",
		"12x", "null", "01", "+1", "NaN", " 1", "1 ", "1e", "--1", ".5", "1.",
	}
	for _, lit := range lits {
		stdVal, stdErr := stdjson.Marshal(stdjson.Number(lit))
		gotVal, gotErr := sjjson.Marshal(sjjson.Number(lit))
		if (stdErr == nil) != (gotErr == nil) {
			t.Fatalf("Marshal(Number(%q)): std err=%v, sj err=%v", lit, stdErr, gotErr)
		}
		if stdErr == nil {
			if string(gotVal) != string(stdVal) {
				t.Fatalf("Marshal(Number(%q)) = %q, want %q", lit, gotVal, stdVal)
			}
		} else {
			if _, ok := errors.AsType[*sjjson.MarshalerError](gotErr); !ok {
				t.Fatalf(
					"Marshal(Number(%q)) err = %T %v, want MarshalerError",
					lit,
					gotErr,
					gotErr,
				)
			}
			if !strings.Contains(gotErr.Error(), "cannot parse") {
				t.Fatalf("Marshal(Number(%q)) err = %v, want parse error", lit, gotErr)
			}
		}
	}

	// Struct fields use the same literal encoding.
	valid := sjjson.Number("7")
	stdOut, stdErr := stdjson.Marshal(struct{ N stdjson.Number }{stdjson.Number("7")})
	gotOut, gotErr := sjjson.Marshal(struct{ N sjjson.Number }{valid})
	if stdErr != nil || gotErr != nil || string(stdOut) != `{"N":7}` ||
		string(gotOut) != string(stdOut) {
		t.Fatalf("struct Number marshal: std=%q,%v sj=%q,%v", stdOut, stdErr, gotOut, gotErr)
	}
	bad := sjjson.Number("12x")
	if _, err := sjjson.Marshal(struct{ N sjjson.Number }{bad}); err == nil {
		t.Fatal("struct with invalid Number marshaled without error")
	} else {
		if _, ok := errors.AsType[*sjjson.MarshalerError](err); !ok {
			t.Fatalf("struct invalid Number err = %T %v, want MarshalerError", err, err)
		}
	}

	// Unmarshal into Number matches the v1 semantics of encoding/json.
	inputs := []string{
		`123`, `1e999`, `null`, `"123"`, `"1e5"`, `"abc"`,
		`true`, `{}`, `[1]`, `-0`,
	}
	for _, in := range inputs {
		stdN := stdjson.Number("preset")
		stdErr := stdjson.Unmarshal([]byte(in), &stdN)
		gotN := sjjson.Number("preset")
		gotErr := sjjson.Unmarshal([]byte(in), &gotN)
		if (stdErr == nil) != (gotErr == nil) {
			t.Fatalf("Unmarshal(%s) into Number: std err=%v, sj err=%v", in, stdErr, gotErr)
		}
		if stdErr == nil && gotN != sjjson.Number(stdN) {
			t.Fatalf("Unmarshal(%s) into Number = %q, want %q", in, gotN, stdN)
		}
		// Cross-package method compatibility.
		cross := stdjson.Number("preset")
		gotErr = stdjson.Unmarshal([]byte(in), &cross)
		if (stdErr == nil) != (gotErr == nil) || (stdErr == nil && string(cross) != string(stdN)) {
			t.Fatalf("stdjson.Unmarshal(%s) into Number changed: %q err=%v", in, cross, gotErr)
		}
	}

	// Int64 and Float64 match the standard library.
	for _, lit := range []string{"123", "1e999", "12x", "", "1.5", "-0", "9223372036854775808"} {
		si, sei := stdjson.Number(lit).Int64()
		gi, gei := sjjson.Number(lit).Int64()
		if si != gi || (sei == nil) != (gei == nil) {
			t.Fatalf("Number(%q).Int64 = %d,%v; std %d,%v", lit, gi, gei, si, sei)
		}
		sf, sef := stdjson.Number(lit).Float64()
		gf, gef := sjjson.Number(lit).Float64()
		if !sameFloat(sf, gf) || (sef == nil) != (gef == nil) {
			t.Fatalf("Number(%q).Float64 = %v,%v; std %v,%v", lit, gf, gef, sf, sef)
		}
		if lit != "" && sjjson.Number(lit).String() != lit {
			t.Fatalf("Number(%q).String() = %q", lit, sjjson.Number(lit).String())
		}
	}

	// jsontext API compatibility methods.
	var buf bytes.Buffer
	tenc := jsontext.NewEncoder(&buf)
	if err := sjjson.Number("42").MarshalJSONTo(tenc); err != nil {
		t.Fatalf("MarshalJSONTo: %v", err)
	}
	if got := strings.TrimSpace(buf.String()); got != "42" {
		t.Fatalf("MarshalJSONTo output = %q, want 42", got)
	}
	tdec := jsontext.NewDecoder(strings.NewReader(`"123"`))
	var fromNum sjjson.Number
	if err := fromNum.UnmarshalJSONFrom(tdec); err != nil || fromNum != "123" {
		t.Fatalf("UnmarshalJSONFrom = %q, %v", fromNum, err)
	}

	// A Number round-trips through the standard library as a Marshaler.
	enc, err := stdjson.Marshal(sjjson.Number("99"))
	if err != nil || string(enc) != "99" {
		t.Fatalf("stdjson.Marshal(sj.Number) = %q, %v", enc, err)
	}
}

func sameFloat(a, b float64) bool {
	if math.IsNaN(a) && math.IsNaN(b) {
		return true
	}
	if a == 0 && b == 0 {
		return math.Signbit(a) == math.Signbit(b)
	}
	return a == b
}

func TestMarshalDifferential(t *testing.T) {
	x := 5
	ptr := "hello"
	cases := []any{
		nil, true, false, 0, 42, -7, int64(1 << 40), uint64(9),
		math.Copysign(0, -1), 1.5, -2.25, "hello", "unicode: \u00e9\u4e16",
		"html: <>&\u2028\u2029",
		[]int{1, 2, 3}, []string{}, map[string]int{"a": 1},
		diffStruct{A: 1, B: "two", C: &x, D: []int{3}, E: any("x"),
			Quoted: 9, Skip: "no", Ptr: &ptr, diffEmbedded: diffEmbedded{E: 4, F: "f"}, Hidden: 8},
		[]diffStruct{{A: 1, Quoted: 2}, {B: "b", diffEmbedded: diffEmbedded{E: 3}}},
		time.Time{}, time.Date(2024, 5, 6, 7, 8, 9, 0, time.UTC),
		diffNumberStruct{N: "123", P: &validNum, S: []sjjson.Number{"1", "2"},
			M: map[string]sjjson.Number{"k": "3"}},
		diffMarshaler{V: "ok"},
		struct {
			M diffMarshaler
			T diffText
		}{diffMarshaler{"ok"}, diffText{"abc"}},
		jsontext.Value(`{"raw":[1,2]}`),
	}
	for i, v := range cases {
		stdOut, stdErr := stdjson.Marshal(v)
		gotOut, gotErr := sjjson.Marshal(v)
		if (stdErr == nil) != (gotErr == nil) {
			t.Fatalf("case %d (%T): std err=%v, sj err=%v", i, v, stdErr, gotErr)
		}
		if stdErr == nil && string(gotOut) != string(stdOut) {
			t.Fatalf("case %d (%T): Marshal = %q, want %q", i, v, gotOut, stdOut)
		}
		stdInd, _ := stdjson.MarshalIndent(v, "p", "  ")
		gotInd, err := sjjson.MarshalIndent(v, "p", "  ")
		if err != nil || string(gotInd) != string(stdInd) {
			t.Fatalf("case %d (%T): MarshalIndent = %q,%v want %q", i, v, gotInd, err, stdInd)
		}
	}

	// The encoder escapes HTML by default, as in encoding/json. Invalid UTF-8
	// is a documented deviation that keeps bytes verbatim.
	if got, err := sjjson.Marshal("<>&\u2028\u2029"); err != nil ||
		string(got) != `"\u003c\u003e\u0026\u2028\u2029"` {
		t.Fatalf("Marshal html = %q, %v", got, err)
	}
	if got, err := sjjson.Marshal("a\xffb"); err != nil || string(got) != "\"a\xffb\"" {
		t.Fatalf("Marshal invalid utf8 = %q, %v", got, err)
	}
	// Non-finite floats report an UnsupportedValueError like encoding/json.
	for _, f := range []float64{math.NaN(), math.Inf(1), math.Inf(-1)} {
		got, err := sjjson.Marshal(f)
		_, stdErr := stdjson.Marshal(f)
		var gotUV, stdUV *sjjson.UnsupportedValueError
		if !errors.As(err, &gotUV) || !errors.As(stdErr, &stdUV) {
			t.Fatalf("Marshal(%v) err = %T %v, want UnsupportedValueError", f, err, err)
		}
		if gotUV.Str != stdUV.Str || gotUV.Error() != stdUV.Error() {
			t.Fatalf("Marshal(%v) err = %q, want %q", f, gotUV.Error(), stdUV.Error())
		}
		if len(got) != 0 {
			t.Fatalf("Marshal(%v) = %q with error, want empty output", f, got)
		}
	}

	// Marshal error types.
	_, err := sjjson.Marshal(func() {})
	var ute *sjjson.UnsupportedTypeError
	if !errors.As(err, &ute) || ute.Type != reflect.TypeOf(func() {}) {
		t.Fatalf("Marshal(func) err = %T %v, want UnsupportedTypeError", err, err)
	}
	_, err = sjjson.Marshal(map[float64]string{1.5: "x"})
	if !errors.As(err, &ute) {
		t.Fatalf("Marshal(map[float64]) err = %T %v, want UnsupportedTypeError", err, err)
	}
	_, err = sjjson.Marshal(diffMarshaler{V: "bad"})
	var me *sjjson.MarshalerError
	if !errors.As(err, &me) || !errors.Is(err, me.Err) ||
		!strings.Contains(err.Error(), "marshal boom") {
		t.Fatalf("Marshal(marshaler err) = %T %v", err, err)
	}
	_, err = sjjson.Marshal(diffText{V: "bad"})
	if !errors.As(err, &me) || !strings.Contains(err.Error(), "text boom") {
		t.Fatalf("Marshal(text err) = %T %v", err, err)
	}
}

var validNum = sjjson.Number("123")

func TestUnmarshalDifferential(t *testing.T) {
	type target struct {
		A int
		B string
		C []int
		D map[string]int
		E *int
		diffEmbedded
	}
	cases := []struct {
		json string
		new  func() any
	}{
		{`null`, func() any { return new(any) }},
		{`true`, func() any { return new(bool) }},
		{`-12`, func() any { return new(int) }},
		{`-0`, func() any { return new(float64) }},
		{`3.5`, func() any { return new(any) }},
		{`1e999`, func() any { return new(any) }},
		{`1e999`, func() any { return new(float64) }},
		{`999999999999999999999999`, func() any { return new(int64) }},
		{`999999999999999999999999`, func() any { return new(any) }},
		{`18446744073709551615`, func() any { return new(uint64) }},
		{`18446744073709551616`, func() any { return new(uint64) }},
		{`18446744073709551616`, func() any { return new(any) }},
		{`-9223372036854775808`, func() any { return new(int64) }},
		{`-9223372036854775809`, func() any { return new(int64) }},
		{`-9223372036854775808`, func() any { return new(any) }},
		{`1e20`, func() any { return new(uint64) }},
		{`"hello\n\u00e9\ud83d\ude00"`, func() any { return new(string) }},
		{`"x"`, func() any { return new(int) }},
		{`[1,2,3]`, func() any { return new([]int) }},
		{`{"a":1,"b":"x"}`, func() any { return new(map[string]any) }},
		{`{"a":1,"A":2}`, func() any { return new(struct{ A int }) }},
		{`{"A":1,"a":2}`, func() any { return new(struct{ A int }) }},
		{`{"A":1}`, func() any { return new(target) }},
		{`{"A":1,"a":2,"B":"x","b":"y","C":[1],"D":{"k":2},"e":3,"F":"f","unknown":true}`,
			func() any { return new(target) }},
		{`{"E":null,"A":1}`, func() any { return new(target) }},
		{`{"A":1,"A":2}`, func() any { return new(struct{ A int }) }},
		{`{"b":2,"b":3}`, func() any {
			return new(struct {
				B int `json:"b"`
			})
		}},
		{`{"n":123,"p":456,"S":[1,2],"M":{"x":3}}`, func() any { return new(diffNumberStruct) }},
	}
	for i, tc := range cases {
		stdTarget := tc.new()
		stdErr := stdjson.Unmarshal([]byte(tc.json), stdTarget)
		gotTarget := tc.new()
		gotErr := sjjson.Unmarshal([]byte(tc.json), gotTarget)
		if (stdErr == nil) != (gotErr == nil) {
			t.Fatalf(
				"case %d %q (%T): std err=%v, sj err=%v",
				i,
				tc.json,
				stdTarget,
				stdErr,
				gotErr,
			)
		}
		if stdErr != nil {
			continue
		}
		if !reflect.DeepEqual(gotTarget, stdTarget) {
			t.Fatalf(
				"case %d %q (%T): got %#v, want %#v",
				i,
				tc.json,
				stdTarget,
				gotTarget,
				stdTarget,
			)
		}
		if f, ok := derefAny(gotTarget).(float64); ok && f == 0 {
			sf := derefAny(stdTarget).(float64)
			if math.Signbit(f) != math.Signbit(sf) {
				t.Fatalf("case %d %q: -0 sign lost", i, tc.json)
			}
		}
	}

	// Hooks, time.Time and RawMessage.
	var hm diffMarshaler
	if err := sjjson.Unmarshal([]byte(`{"x":1}`), &hm); err != nil ||
		hm.V != "unmarshaled:{\"x\":1}" {
		t.Fatalf("Unmarshal hook = %q, %v", hm.V, err)
	}
	var tm time.Time
	if err := sjjson.Unmarshal([]byte(`"2024-05-06T07:08:09Z"`), &tm); err != nil ||
		tm.Format(time.RFC3339) != "2024-05-06T07:08:09Z" {
		t.Fatalf("Unmarshal time = %v, %v", tm, err)
	}
	var raw sjjson.RawMessage
	if err := sjjson.Unmarshal([]byte(`{"a":[1,2]}`), &raw); err != nil ||
		string(raw) != `{"a":[1,2]}` {
		t.Fatalf("Unmarshal RawMessage = %q, %v", raw, err)
	}

	// Error-type semantics for top-level type mismatches and overflow.
	checkTypeErr := func(input string, newTarget func() any, wantType reflect.Type) {
		t.Helper()
		v := newTarget()
		stdErr := stdjson.Unmarshal([]byte(input), v)
		gotErr := sjjson.Unmarshal([]byte(input), newTarget())
		stdTE, ok := stdErr.(*stdjson.UnmarshalTypeError)
		if !ok {
			t.Fatalf("%s: std err = %T %v", input, stdErr, stdErr)
		}
		var gotTE *sjjson.UnmarshalTypeError
		if !errors.As(gotErr, &gotTE) {
			t.Fatalf("%s: got err = %T %v", input, gotErr, gotErr)
		}
		if gotTE.Value != stdTE.Value || gotTE.Type != wantType ||
			gotTE.Offset != stdTE.Offset || gotTE.Error() != stdTE.Error() {
			t.Fatalf("%s: got {%q %v %d %q}, want {%q %v %d %q}",
				input, gotTE.Value, gotTE.Type, gotTE.Offset, gotTE.Error(),
				stdTE.Value, stdTE.Type, stdTE.Offset, stdTE.Error())
		}
	}
	checkTypeErr(`"x"`, func() any { return new(int) }, reflect.TypeFor[int]())
	checkTypeErr(`1e999`, func() any { return new(float64) }, reflect.TypeFor[float64]())
	checkTypeErr(`1e999`, func() any { return new(any) }, reflect.TypeFor[float64]())
	checkTypeErr(
		`999999999999999999999999`,
		func() any { return new(int64) },
		reflect.TypeFor[int64](),
	)
	checkTypeErr(
		`18446744073709551616`,
		func() any { return new(uint64) },
		reflect.TypeFor[uint64](),
	)
	checkTypeErr(
		`-9223372036854775809`,
		func() any { return new(int64) },
		reflect.TypeFor[int64](),
	)
	checkTypeErr(`true`, func() any { return new(int) }, reflect.TypeFor[int]())
	checkTypeErr(`0.5`, func() any { return new(int) }, reflect.TypeFor[int]())

	// Invalid targets.
	for _, target := range []any{nil, 1, (*int)(nil)} {
		stdErr := stdjson.Unmarshal([]byte(`1`), target)
		gotErr := sjjson.Unmarshal([]byte(`1`), target)
		var stdInv, gotInv *sjjson.InvalidUnmarshalError
		if !errors.As(stdErr, &stdInv) || !errors.As(gotErr, &gotInv) ||
			gotErr.Error() != stdErr.Error() {
			t.Fatalf("invalid target %T: got %T %q, want %T %q",
				target, gotErr, gotErr, stdErr, stdErr)
		}
	}

	// Syntax errors.
	for _, input := range []string{`{`, `[1,]`, `{"a":}`, `01`, `{"a":1} trailing`} {
		gotErr := sjjson.Unmarshal([]byte(input), new(any))
		var se *sjjson.SyntaxError
		if !errors.As(gotErr, &se) {
			t.Fatalf("Unmarshal(%q) err = %T %v, want SyntaxError", input, gotErr, gotErr)
		}
		if se.Offset < 0 || se.Error() == "" {
			t.Fatalf("SyntaxError %q has bad offset/message: %+v", input, se)
		}
	}

	// BOM rejection matches encoding/json: the error is non-nil.
	for _, input := range [][]byte{{0xEF, 0xBB, 0xBF, '1'}, []byte("{\"a\":1}\x00")} {
		if err := sjjson.Unmarshal(input, new(any)); err == nil {
			t.Fatalf("Unmarshal(%q) accepted invalid input", input)
		}
	}

	// Documented deviation: the decoder rejects invalid UTF-8 in the input.
	// encoding/json replaces it with U+FFFD.
	var s string
	if err := stdjson.Unmarshal([]byte("\"a\xffb\""), &s); err != nil {
		t.Fatalf("stdlib invalid utf8: %v", err)
	}
	if err := sjjson.Unmarshal([]byte("\"a\xffb\""), &s); err == nil {
		t.Fatal("sj Unmarshal accepted invalid UTF-8; expected rejection (documented)")
	}
}

func derefAny(v any) any {
	rv := reflect.ValueOf(v)
	for rv.IsValid() && rv.Kind() == reflect.Pointer && !rv.IsNil() {
		rv = rv.Elem()
	}
	if !rv.IsValid() {
		return nil
	}
	return rv.Interface()
}

func TestEncoderDifferential(t *testing.T) {
	values := []any{
		nil, 1, "hello", []int{1, 2}, map[string]int{"a": 1},
		diffStruct{A: 1, B: "b", Quoted: 2, diffEmbedded: diffEmbedded{E: 3}},
		diffNumberStruct{N: "5", S: []sjjson.Number{}, M: map[string]sjjson.Number{}},
	}
	for i, v := range values {
		var want, got bytes.Buffer
		sen := stdjson.NewEncoder(&want)
		gen := sjjson.NewEncoder(&got)
		for range 2 {
			if err := sen.Encode(v); err != nil {
				t.Fatalf("case %d std Encode: %v", i, err)
			}
			if err := gen.Encode(v); err != nil {
				t.Fatalf("case %d sj Encode: %v", i, err)
			}
		}
		if got.String() != want.String() {
			t.Fatalf("case %d Encode = %q, want %q", i, got.String(), want.String())
		}
	}

	// Indentation output matches stdlib.
	var want, got bytes.Buffer
	sen := stdjson.NewEncoder(&want)
	sen.SetIndent(">", "  ")
	gen := sjjson.NewEncoder(&got)
	gen.SetIndent(">", "  ")
	v := map[string][]int{"a": {1, 2}}
	if err := sen.Encode(v); err != nil {
		t.Fatal(err)
	}
	if err := gen.Encode(v); err != nil {
		t.Fatal(err)
	}
	if got.String() != want.String() {
		t.Fatalf("indent Encode = %q, want %q", got.String(), want.String())
	}
	// With indentation off, the output is compact again.
	gen.SetIndent("", "")
	got.Reset()
	if err := gen.Encode(1); err != nil || got.String() != "1\n" {
		t.Fatalf("unset indent Encode = %q, %v", got.String(), err)
	}

	// The default encoder escapes HTML like encoding/json.
	htmlV := "<>&\u2028\u2029"
	got.Reset()
	want.Reset()
	gen = sjjson.NewEncoder(&got)
	sen = stdjson.NewEncoder(&want)
	if err := sen.Encode(htmlV); err != nil {
		t.Fatal(err)
	}
	if err := gen.Encode(htmlV); err != nil {
		t.Fatal(err)
	}
	if got.String() != want.String() {
		t.Fatalf("default Encode html = %q, want %q", got.String(), want.String())
	}
	// SetEscapeHTML(false) leaves '<', '>', '&' literal while U+2028 and
	// U+2029 stay escaped, as in encoding/json.
	got.Reset()
	want.Reset()
	gen.SetEscapeHTML(false)
	sen.SetEscapeHTML(false)
	if err := sen.Encode(htmlV); err != nil {
		t.Fatal(err)
	}
	if err := gen.Encode(htmlV); err != nil {
		t.Fatal(err)
	}
	if got.String() != want.String() {
		t.Fatalf("no-escape Encode = %q, want %q", got.String(), want.String())
	}
	if bytes.Contains(got.Bytes(), []byte("\\u003c")) {
		t.Fatalf("SetEscapeHTML(false) Encode = %q, want literal HTML chars", got.String())
	}
	// SetEscapeHTML(true) makes the encoder escape HTML.
	got.Reset()
	want.Reset()
	gen.SetEscapeHTML(true)
	sen.SetEscapeHTML(true)
	if err := sen.Encode(htmlV); err != nil {
		t.Fatal(err)
	}
	if err := gen.Encode(htmlV); err != nil {
		t.Fatal(err)
	}
	if got.String() != want.String() {
		t.Fatalf("escape Encode = %q, want %q", got.String(), want.String())
	}

	// Encode error types.
	got.Reset()
	gen = sjjson.NewEncoder(&got)
	var ute *sjjson.UnsupportedTypeError
	if err := gen.Encode(func() {}); !errors.As(err, &ute) {
		t.Fatalf("Encode(func) err = %T %v, want UnsupportedTypeError", err, err)
	}
	var me *sjjson.MarshalerError
	if err := gen.Encode(diffMarshaler{V: "bad"}); !errors.As(err, &me) {
		t.Fatalf("Encode(bad marshaler) err = %T %v, want MarshalerError", err, err)
	}
}

func TestDecoderBasicAndOffsetsDifferential(t *testing.T) {
	inputs := []string{
		`1 2 3`,
		`{"a":1} [1,2] "x" true null`,
		" \n\t{\"b\":[1,{\"c\":2}]}\r\n4",
	}
	for _, input := range inputs {
		sdec := stdjson.NewDecoder(strings.NewReader(input))
		gdec := sjjson.NewDecoder(strings.NewReader(input))
		for {
			var sv, gv any
			serr := sdec.Decode(&sv)
			gerr := gdec.Decode(&gv)
			if errors.Is(serr, io.EOF) || errors.Is(gerr, io.EOF) {
				if !errors.Is(serr, io.EOF) || !errors.Is(gerr, io.EOF) {
					t.Fatalf("input %q EOF mismatch: std=%v sj=%v", input, serr, gerr)
				}
				break
			}
			if (serr == nil) != (gerr == nil) || !reflect.DeepEqual(gv, sv) {
				t.Fatalf("input %q: std=%#v,%v sj=%#v,%v", input, sv, serr, gv, gerr)
			}
			if got, want := gdec.InputOffset(), sdec.InputOffset(); got != want {
				t.Fatalf("input %q: InputOffset = %d, want %d", input, got, want)
			}
		}
	}

	// Fast Decode followed by Buffered and further Decode.
	dec := sjjson.NewDecoder(strings.NewReader(`{"a":1} {"b":2}`))
	var v any
	if err := dec.Decode(&v); err != nil {
		t.Fatal(err)
	}
	if off := dec.InputOffset(); off != int64(len(`{"a":1}`)) {
		t.Fatalf("fast InputOffset = %d", off)
	}
	rem, err := io.ReadAll(dec.Buffered())
	if err != nil {
		t.Fatal(err)
	}
	if string(rem) != ` {"b":2}` {
		t.Fatalf("fast Buffered = %q", rem)
	}
	var v2 any
	if err := dec.Decode(&v2); err != nil ||
		!reflect.DeepEqual(v2, map[string]any{"b": float64(2)}) {
		t.Fatalf("fast second Decode = %#v, %v", v2, err)
	}
}

func TestDecoderInvalidTargetAndErrors(t *testing.T) {
	dec := sjjson.NewDecoder(strings.NewReader(`1`))
	var inv *sjjson.InvalidUnmarshalError
	if err := dec.Decode(nil); !errors.As(err, &inv) {
		t.Fatalf("Decode(nil) = %T %v, want InvalidUnmarshalError", err, err)
	}
	dec = sjjson.NewDecoder(strings.NewReader(`"x"`))
	var n int
	var ute *sjjson.UnmarshalTypeError
	if err := dec.Decode(&n); !errors.As(err, &ute) {
		t.Fatalf("Decode type mismatch = %T %v, want UnmarshalTypeError", err, err)
	}
	dec = sjjson.NewDecoder(strings.NewReader(`{`))
	var v any
	if err := dec.Decode(&v); !errors.Is(err, io.ErrUnexpectedEOF) {
		t.Fatalf("Decode truncated = %T %v, want io.ErrUnexpectedEOF", err, err)
	}
}

func TestDecoderUseNumberDifferential(t *testing.T) {
	inputs := []struct {
		json string
		new  func() any
	}{
		{`123`, func() any { return new(any) }},
		{`1e999`, func() any { return new(any) }},
		{`[1,{"n":2,"s":"x","a":[3.5,4]}]`, func() any { return new(any) }},
		{`{"n":123,"ok":true,"nested":{"v":[1,2]}}`, func() any { return new(any) }},
		{`[1,2]`, func() any { return new([]any) }},
		{`{"a":1,"b":2}`, func() any { return new(map[string]any) }},
		{`{"I":1,"S":[2],"M":{"k":3},"Num":4}`, func() any {
			return &struct {
				I   any
				S   []any
				M   map[string]any
				Num sjjson.Number
			}{}
		}},
	}
	for i, tc := range inputs {
		sdec := stdjson.NewDecoder(strings.NewReader(tc.json))
		sdec.UseNumber()
		sv := tc.new()
		if err := sdec.Decode(sv); err != nil {
			t.Fatalf("case %d std decode: %v", i, err)
		}
		gdec := sjjson.NewDecoder(strings.NewReader(tc.json))
		gdec.UseNumber()
		gv := tc.new()
		if err := gdec.Decode(gv); err != nil {
			t.Fatalf("case %d sj decode: %v", i, err)
		}
		// Change stdjson.Number to a string before the comparison.
		normalizeStd := normalizeNumbers(reflect.ValueOf(sv))
		normalizeGot := normalizeNumbers(reflect.ValueOf(gv))
		if !reflect.DeepEqual(normalizeGot.Interface(), normalizeStd.Interface()) {
			t.Fatalf(
				"case %d %q: got %#v, want %#v",
				i,
				tc.json,
				normalizeGot.Interface(),
				normalizeStd.Interface(),
			)
		}
	}
	// Direct check of concrete Number type through UseNumber.
	dec := sjjson.NewDecoder(strings.NewReader(`{"a":12345678901234567890}`))
	dec.UseNumber()
	var v any
	if err := dec.Decode(&v); err != nil {
		t.Fatal(err)
	}
	m := v.(map[string]any)
	n, ok := m["a"].(sjjson.Number)
	if !ok || n.String() != "12345678901234567890" {
		t.Fatalf("UseNumber value = %T %v", m["a"], m["a"])
	}
}

func normalizeNumbers(rv reflect.Value) reflect.Value {
	if !rv.IsValid() {
		return rv
	}
	switch rv.Kind() {
	case reflect.Pointer:
		if rv.IsNil() {
			return rv
		}
		out := reflect.New(rv.Type().Elem())
		out.Elem().Set(normalizeNumbers(rv.Elem()))
		return out
	case reflect.Interface:
		if rv.IsNil() {
			return rv
		}
		if n, ok := reflect.TypeAssert[stdjson.Number](rv); ok {
			return reflect.ValueOf(n.String())
		}
		inner := normalizeNumbers(rv.Elem())
		out := reflect.New(rv.Type()).Elem()
		out.Set(inner)
		return out
	case reflect.Struct:
		out := reflect.New(rv.Type()).Elem()
		i := 0
		for _, f := range rv.Fields() {
			if out.Field(i).CanSet() {
				out.Field(i).Set(normalizeNumbers(f))
			} else {
				out.Field(i).Set(f)
			}
			i++
		}
		return out
	case reflect.Slice:
		if rv.IsNil() {
			return rv
		}
		out := reflect.MakeSlice(rv.Type(), rv.Len(), rv.Len())
		for i := 0; i < rv.Len(); i++ {
			out.Index(i).Set(normalizeNumbers(rv.Index(i)))
		}
		return out
	case reflect.Array:
		out := reflect.New(rv.Type()).Elem()
		for i := 0; i < rv.Len(); i++ {
			out.Index(i).Set(normalizeNumbers(rv.Index(i)))
		}
		return out
	case reflect.Map:
		if rv.IsNil() {
			return rv
		}
		out := reflect.MakeMapWithSize(rv.Type(), rv.Len())
		iter := rv.MapRange()
		for iter.Next() {
			out.SetMapIndex(iter.Key(), normalizeNumbers(iter.Value()))
		}
		return out
	}
	return rv
}

func TestDecoderDisallowUnknownFieldsDifferential(t *testing.T) {
	type Inner struct{ X int }
	type Embedded struct{ E int }
	type S struct {
		A int
		B *Inner
		Embedded
	}
	cases := []string{
		`{"A":1,"B":{"X":2},"E":3}`,
		`{"a":1,"b":{"x":2},"e":3}`,
		`{"A":1,"Unknown":2}`,
		`{"B":{"X":1,"Y":2}}`,
		`{"Z":1}`,
	}
	for _, input := range cases {
		sdec := stdjson.NewDecoder(strings.NewReader(input))
		sdec.DisallowUnknownFields()
		var sv S
		serr := sdec.Decode(&sv)
		gdec := sjjson.NewDecoder(strings.NewReader(input))
		gdec.DisallowUnknownFields()
		var gv S
		gerr := gdec.Decode(&gv)
		if (serr == nil) != (gerr == nil) {
			t.Fatalf("input %s: std err=%v, sj err=%v", input, serr, gerr)
		}
		if serr != nil {
			if gerr.Error() != serr.Error() {
				t.Fatalf("input %s: err = %q, want %q", input, gerr, serr)
			}
			continue
		}
		if !reflect.DeepEqual(gv, sv) {
			t.Fatalf("input %s: got %#v, want %#v", input, gv, sv)
		}
	}
	// Maps and empty interfaces never produce unknown-field errors.
	for _, input := range []string{`{"anything":1}`, `{"a":{"b":2}}`} {
		for _, newTarget := range []func() any{
			func() any { return new(map[string]any) },
			func() any { return new(any) },
		} {
			dec := sjjson.NewDecoder(strings.NewReader(input))
			dec.DisallowUnknownFields()
			if err := dec.Decode(newTarget()); err != nil {
				t.Fatalf("DisallowUnknownFields(%s) unexpected error: %v", input, err)
			}
		}
	}
}

func TestDecoderTokenMoreDifferential(t *testing.T) {
	inputs := []string{
		`{"a":[1,2,{"b":null}],"c":true,"d":"s"}`,
		`[1,2.5,"x",false,null,{"k":[3]}]`,
		`{"n":-0,"big":12345678901234567890}`,
	}
	for _, input := range inputs {
		for _, useNum := range []bool{false, true} {
			sdec := stdjson.NewDecoder(strings.NewReader(input))
			gdec := sjjson.NewDecoder(strings.NewReader(input))
			if useNum {
				sdec.UseNumber()
				gdec.UseNumber()
			}
			for {
				st, serr := sdec.Token()
				gt, gerr := gdec.Token()
				if errors.Is(serr, io.EOF) || errors.Is(gerr, io.EOF) {
					if !errors.Is(serr, io.EOF) || !errors.Is(gerr, io.EOF) {
						t.Fatalf(
							"%s useNum=%v token EOF mismatch: %v / %v",
							input,
							useNum,
							serr,
							gerr,
						)
					}
					break
				}
				if (serr == nil) != (gerr == nil) {
					t.Fatalf("%s useNum=%v token err: std=%v sj=%v", input, useNum, serr, gerr)
				}
				if st != gt {
					// Numbers use different named types; compare text.
					if stn, ok := st.(stdjson.Number); ok {
						if gn, ok := gt.(sjjson.Number); ok && stn.String() == gn.String() {
							continue
						}
					}
					t.Fatalf(
						"%s useNum=%v token = %#v (%T), want %#v (%T)",
						input,
						useNum,
						gt,
						gt,
						st,
						st,
					)
				}
			}
		}
	}

	// More and Token loop over arrays and objects.
	dec := sjjson.NewDecoder(strings.NewReader(`[{"a":1},{"b":[2,3]}]`))
	tok, err := dec.Token()
	if err != nil || tok != sjjson.Delim('[') {
		t.Fatalf("Token = %v, %v", tok, err)
	}
	count := 0
	for dec.More() {
		var v map[string]any
		if err := dec.Decode(&v); err != nil {
			t.Fatalf("More/Decode: %v", err)
		}
		count++
	}
	if count != 2 {
		t.Fatalf("More count = %d", count)
	}
	if tok, err := dec.Token(); err != nil || tok != sjjson.Delim(']') {
		t.Fatalf("closing Token = %v, %v", tok, err)
	}

	// Mixed fast Decode, then Token fallback, preserves input and offset.
	dec = sjjson.NewDecoder(strings.NewReader(`1 [2,3] {"a":4}`))
	var first int
	if err := dec.Decode(&first); err != nil || first != 1 {
		t.Fatalf("first Decode = %d, %v", first, err)
	}
	off := dec.InputOffset()
	tok, err = dec.Token()
	if err != nil || tok != sjjson.Delim('[') {
		t.Fatalf("mixed Token = %v, %v", tok, err)
	}
	var second int
	if err := dec.Decode(&second); err != nil || second != 2 {
		t.Fatalf("mixed Decode = %d, %v", second, err)
	}
	if dec.InputOffset() <= off {
		t.Fatalf("mixed InputOffset did not advance: %d <= %d", dec.InputOffset(), off)
	}

	// Token error classification.
	bad := sjjson.NewDecoder(strings.NewReader(`[1,`))
	for {
		_, err := bad.Token()
		if err == nil {
			continue
		}
		if errors.Is(err, io.EOF) {
			break
		}
		if _, ok := errors.AsType[*sjjson.SyntaxError](err); !ok {
			t.Fatalf("Token error = %T %v, want SyntaxError", err, err)
		}
		break
	}
}

// TestUnmarshalContainerNullAndReuseDifferential checks that Unmarshal matches
// encoding/json for container reuse, map merge, and null values.
func TestUnmarshalContainerNullAndReuseDifferential(t *testing.T) {
	type tiny struct{ A, B int }
	cases := []struct {
		name  string
		input string
		new   func() any
	}{
		{"null scalar", `null`, func() any { x := 5; return &x }},
		{"null string", `null`, func() any { s := "keep"; return &s }},
		{"null bool", `null`, func() any { b := true; return &b }},
		{"null struct", `null`, func() any { return &tiny{A: 5, B: 6} }},
		{"null struct field", `{"A":null}`, func() any { return &tiny{A: 5, B: 6} }},
		{"null array", `null`, func() any { a := [2]int{3, 4}; return &a }},
		{"null array element", `[null,2]`, func() any { a := [2]int{7, 8}; return &a }},
		{"null pointer", `null`, func() any { x := 5; p := &x; return &p }},
		{"null slice", `null`, func() any { return &[]int{1, 2, 3} }},
		{"null map", `null`, func() any { return &map[string]int{"a": 1} }},
		{"null interface", `null`, func() any { var v any = 1; return &v }},
		{"slice reuse overwrite", `[9]`, func() any { return &[]int{1, 2, 3} }},
		{"slice reuse null element", `[null,2]`, func() any { return &[]int{7, 8} }},
		{"slice empty", `[]`, func() any { return &[]int{9, 9, 9} }},
		{"nil slice empty", `[]`, func() any { var s []int; return &s }},
		{"map merge", `{"b":2}`, func() any {
			return &map[string]int{"a": 1}
		}},
		{"map overwrite", `{"a":3}`, func() any {
			return &map[string]int{"a": 1, "b": 2}
		}},
		{"map merge null value", `{"b":2,"c":null}`, func() any {
			return &map[string]int{"a": 1, "c": 3}
		}},
		{"map empty", `{}`, func() any {
			return &map[string]int{"a": 1}
		}},
		{"nil map empty", `{}`, func() any {
			var m map[string]int
			return &m
		}},
		{"struct merge", `{"A":9}`, func() any {
			return &tiny{A: 1, B: 2}
		}},
	}
	for _, tc := range cases {
		stdVal, sjVal := tc.new(), tc.new()
		if err := stdjson.Unmarshal([]byte(tc.input), stdVal); err != nil {
			t.Fatalf("%s: std Unmarshal: %v", tc.name, err)
		}
		if err := sjjson.Unmarshal([]byte(tc.input), sjVal); err != nil {
			t.Fatalf("%s: sj Unmarshal: %v", tc.name, err)
		}
		got, want := derefAny(sjVal), derefAny(stdVal)
		if !reflect.DeepEqual(got, want) {
			t.Fatalf("%s: got %#v; encoding/json gives %#v", tc.name, got, want)
		}
	}
}

type diffHookError struct{}

var errDiffHook = errors.New("diff hook boom")

func (*diffHookError) UnmarshalJSON([]byte) error { return errDiffHook }

type diffEmbeddedInner struct {
	X int `json:"x"`
	Y string
	Z int `json:"-"`
}

type diffEmbeddedLeaf struct {
	L int `json:"l"`
}

type diffEmbeddedOuter struct {
	diffEmbeddedInner
	*diffEmbeddedLeaf
	A int `json:"a"`
	X int
}

func TestUnmarshalEmbeddedTextAndHookDifferential(t *testing.T) {
	type caseDef struct {
		name  string
		input string
		new   func() any
	}
	cases := []caseDef{
		{"embedded value and pointer", `{"x":1,"Y":"y","Z":9,"l":2,"a":3}`,
			func() any { return &diffEmbeddedOuter{} }},
		{"embedded shadowed field", `{"X":4,"x":1,"a":2}`,
			func() any { return &diffEmbeddedOuter{} }},
		{"case-insensitive duplicate keys", `{"A":1,"a":2,"B":{"C":3,"c":4}}`,
			func() any {
				return &struct {
					A int
					B struct{ C int }
				}{}
			}},
		{"time and raw", `{"When":"2024-05-06T07:08:09Z","Raw":{"a":[1,2]}}`,
			func() any {
				return &struct {
					When time.Time
					Raw  sjjson.RawMessage
				}{}
			}},
		{"huge int into float64", `18446744073709551615`,
			func() any { return new(float64) }},
		{"huge negative int into float64", `-9223372036854775809`,
			func() any { return new(float64) }},
		{"huge exponent into float64", `1e999`,
			func() any { return new(float64) }},
		{"huge uint into any", `18446744073709551616`,
			func() any { return new(any) }},
		{"negative zero float", `-0`,
			func() any { return new(float64) }},
		{"number string form", `"123.5"`,
			func() any { return new(sjjson.Number) }},
	}
	for _, tc := range cases {
		stdVal, gotVal := tc.new(), tc.new()
		stdErr := stdjson.Unmarshal([]byte(tc.input), stdVal)
		gotErr := sjjson.Unmarshal([]byte(tc.input), gotVal)
		if (stdErr == nil) != (gotErr == nil) {
			t.Fatalf("%s: std err=%v, sj err=%v", tc.name, stdErr, gotErr)
		}
		if stdErr != nil {
			continue
		}
		if want, got := derefAny(stdVal), derefAny(gotVal); !reflect.DeepEqual(got, want) {
			t.Fatalf("%s: got %#v, want %#v", tc.name, got, want)
		}
		if f, ok := derefAny(gotVal).(float64); ok && f == 0 {
			sf := derefAny(stdVal).(float64)
			if math.Signbit(f) != math.Signbit(sf) {
				t.Fatalf("%s: -0 sign lost", tc.name)
			}
		}
	}

	// Hook errors propagate through errors.Is like encoding/json.
	var h1, h2 diffHookError
	stdErr := stdjson.Unmarshal([]byte(`{"x":1}`), &h1)
	gotErr := sjjson.Unmarshal([]byte(`{"x":1}`), &h2)
	if !errors.Is(stdErr, errDiffHook) || !errors.Is(gotErr, errDiffHook) {
		t.Fatalf("hook errors: std=%v sj=%v", stdErr, gotErr)
	}
}

// TestTextUnmarshalerSupportedPathsDifferential covers the TextUnmarshaler
// paths the SJ decoder supports: object keys and `,string` tagged fields.
func TestTextUnmarshalerSupportedPathsDifferential(t *testing.T) {
	type keyed map[diffText]int
	input := `{"hello":1,"world":2}`
	var stdMap, gotMap keyed
	if err := stdjson.Unmarshal([]byte(input), &stdMap); err != nil {
		t.Fatal(err)
	}
	if err := sjjson.Unmarshal([]byte(input), &gotMap); err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(gotMap, stdMap) {
		t.Fatalf("map key TextUnmarshaler got %#v want %#v", gotMap, stdMap)
	}
	type quoted struct {
		T diffTextKey `json:"t,string"`
	}
	var sq, gq quoted
	if err := stdjson.Unmarshal([]byte(`{"t":"a\tb"}`), &sq); err != nil {
		t.Fatal(err)
	}
	if err := sjjson.Unmarshal([]byte(`{"t":"a\tb"}`), &gq); err != nil {
		t.Fatal(err)
	}
	if gq != sq {
		t.Fatalf("quoted TextUnmarshaler got %#v want %#v", gq, sq)
	}
}

func TestErrorUnwrapToSjError(t *testing.T) {
	err := sjjson.Unmarshal([]byte(`"x"`), new(int))
	stdErr := stdjson.Unmarshal([]byte(`"x"`), new(int))
	var te *sjjson.UnmarshalTypeError
	if !errors.As(err, &te) {
		t.Fatalf("err = %T %v, want UnmarshalTypeError", err, err)
	}
	var sjErr *sj.Error
	if !errors.As(err, &sjErr) || errors.Unwrap(err) == nil {
		t.Fatalf("UnmarshalTypeError unwrap = %v", errors.Unwrap(err))
	}
	stdTE := stdErr.(*stdjson.UnmarshalTypeError)
	if te.Value != stdTE.Value || te.Type != stdTE.Type ||
		te.Offset != stdTE.Offset || te.Error() != stdTE.Error() {
		t.Fatalf("UnmarshalTypeError fields = %+v (%q), want %+v (%q)",
			te, te.Error(), stdTE, stdTE.Error())
	}

	serr := sjjson.Unmarshal([]byte(`{`), new(any))
	var se *sjjson.SyntaxError
	if !errors.As(serr, &se) {
		t.Fatalf("err = %T %v, want SyntaxError", serr, serr)
	}
	if !errors.As(serr, &sjErr) || errors.Unwrap(serr) == nil {
		t.Fatalf("SyntaxError unwrap = %v", errors.Unwrap(serr))
	}
	if se.Offset <= 0 || se.Error() == "" {
		t.Fatalf("SyntaxError fields = %+v", se)
	}

	// Decoder fast path errors unwrap the same way.
	d := sjjson.NewDecoder(strings.NewReader(`"x"`))
	var n int
	derr := d.Decode(&n)
	var dte *sjjson.UnmarshalTypeError
	if !errors.As(derr, &dte) || !errors.As(derr, &sjErr) {
		t.Fatalf("Decode err = %T %v", derr, derr)
	}
}

func TestDecoderUseNumberNestedDifferential(t *testing.T) {
	inputs := []struct {
		json string
		new  func() any
	}{
		{`[{"V":1,"M":{"k":2},"S":[3,{"z":4}]},{"V":5}]`, func() any {
			return new([]struct {
				V any
				M map[string]any
				S []any
			})
		}},
		{`{"a":{"V":1},"b":{"V":2}}`, func() any {
			return new(map[string]struct{ V any })
		}},
		{`{"I":{"V":1},"A":[{"V":2},{"V":3}]}`, func() any {
			return &struct {
				I struct{ V any }
				A [2]struct{ V any }
			}{}
		}},
		{`{"Nested":{"Deep":{"N":12345678901234567890}}}`, func() any {
			return new(struct {
				Nested struct {
					Deep struct{ N any }
				}
			})
		}},
		{`[1,{"a":2},[3]]`, func() any { return new([]any) }},
	}
	for i, tc := range inputs {
		sdec := stdjson.NewDecoder(strings.NewReader(tc.json))
		sdec.UseNumber()
		sv := tc.new()
		if err := sdec.Decode(sv); err != nil {
			t.Fatalf("case %d std: %v", i, err)
		}
		gdec := sjjson.NewDecoder(strings.NewReader(tc.json))
		gdec.UseNumber()
		gv := tc.new()
		if err := gdec.Decode(gv); err != nil {
			t.Fatalf("case %d sj: %v", i, err)
		}
		got := normalizeNumbers(reflect.ValueOf(gv)).Interface()
		want := normalizeNumbers(reflect.ValueOf(sv)).Interface()
		if !reflect.DeepEqual(got, want) {
			t.Fatalf("case %d %q: got %#v, want %#v", i, tc.json, got, want)
		}
	}
}

func TestDecoderUseNumberInterleavedMethodsDifferential(t *testing.T) {
	input := `1 [2,3] {"a":4,"b":[5]} "tail"`
	sdec := stdjson.NewDecoder(strings.NewReader(input))
	sdec.UseNumber()
	gdec := sjjson.NewDecoder(strings.NewReader(input))

	// First value decodes on the sj fast path before code enables UseNumber.
	var si, gi int
	if err := sdec.Decode(&si); err != nil {
		t.Fatal(err)
	}
	if err := gdec.Decode(&gi); err != nil {
		t.Fatal(err)
	}
	if si != gi || gi != 1 {
		t.Fatalf("first int: sj=%d std=%d", gi, si)
	}
	if gdec.InputOffset() != sdec.InputOffset() {
		t.Fatalf("after first decode offset sj=%d std=%d",
			gdec.InputOffset(), sdec.InputOffset())
	}

	// A mid-stream call to UseNumber must preserve the position and change the
	// decode path.
	offBefore := gdec.InputOffset()
	gdec.UseNumber()
	if gdec.InputOffset() != offBefore {
		t.Fatalf("UseNumber changed offset %d -> %d", offBefore, gdec.InputOffset())
	}

	st, serr := sdec.Token()
	gt, gerr := gdec.Token()
	if serr != nil || gerr != nil || st != gt || gt != sjjson.Delim('[') {
		t.Fatalf("open token std=%v,%v sj=%v,%v", st, serr, gt, gerr)
	}
	if gdec.InputOffset() != sdec.InputOffset() {
		t.Fatalf("after token offset sj=%d std=%d", gdec.InputOffset(), sdec.InputOffset())
	}
	var sa, ga any
	if err := sdec.Decode(&sa); err != nil {
		t.Fatal(err)
	}
	if err := gdec.Decode(&ga); err != nil {
		t.Fatal(err)
	}
	na, ok := ga.(sjjson.Number)
	if !ok || na.String() != "2" {
		t.Fatalf("sj array element = %T %v", ga, ga)
	}
	if na.String() != sa.(stdjson.Number).String() {
		t.Fatalf("array element got %#v want %#v", ga, sa)
	}
	if gdec.InputOffset() != sdec.InputOffset() {
		t.Fatalf("after decode offset sj=%d std=%d", gdec.InputOffset(), sdec.InputOffset())
	}
	for {
		st, serr = sdec.Token()
		gt, gerr = gdec.Token()
		if serr != nil || gerr != nil {
			t.Fatalf("tokens: std=%v,%v sj=%v,%v", st, serr, gt, gerr)
		}
		if stn, ok := st.(stdjson.Number); ok {
			gn, ok := gt.(sjjson.Number)
			if !ok || gn.String() != stn.String() {
				t.Fatalf("number token got %T %v, want %v", gt, gt, stn)
			}
		} else if gt != st {
			t.Fatalf("token got %v want %v", gt, st)
		}
		if st == sjjson.Delim(']') {
			break
		}
	}
	if gdec.InputOffset() != sdec.InputOffset() {
		t.Fatalf("after tokens offset sj=%d std=%d", gdec.InputOffset(), sdec.InputOffset())
	}
	var sm, gm map[string]any
	if err := sdec.Decode(&sm); err != nil {
		t.Fatal(err)
	}
	if err := gdec.Decode(&gm); err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(
		normalizeNumbers(reflect.ValueOf(gm)).Interface(),
		normalizeNumbers(reflect.ValueOf(sm)).Interface(),
	) {
		t.Fatalf("map got %#v want %#v", gm, sm)
	}
	if gdec.InputOffset() != sdec.InputOffset() {
		t.Fatalf("after map offset sj=%d std=%d", gdec.InputOffset(), sdec.InputOffset())
	}
	srem, err := io.ReadAll(sdec.Buffered())
	if err != nil {
		t.Fatal(err)
	}
	grem, err := io.ReadAll(gdec.Buffered())
	if err != nil {
		t.Fatal(err)
	}
	if string(grem) != string(srem) {
		t.Fatalf("Buffered got %q want %q", grem, srem)
	}
	var ss, gs string
	if err := sdec.Decode(&ss); err != nil {
		t.Fatal(err)
	}
	if err := gdec.Decode(&gs); err != nil {
		t.Fatal(err)
	}
	if ss != gs || gs != "tail" {
		t.Fatalf("tail got %q want %q", gs, ss)
	}
	if err := sdec.Decode(&ss); !errors.Is(err, io.EOF) {
		t.Fatalf("std EOF = %v", err)
	}
	if err := gdec.Decode(&gs); !errors.Is(err, io.EOF) {
		t.Fatalf("sj EOF = %v", err)
	}
}

func TestDecoderUseNumberConcreteTypesAndErrors(t *testing.T) {
	inputs := []struct {
		json string
		new  func() any
	}{
		{`42`, func() any { return new(int) }},
		{`3.5`, func() any { return new(float64) }},
		{`"bytes"`, func() any { return new([]byte) }},
		{`"x"`, func() any { return new(int) }},
		{`{"n":1}`, func() any { return new(struct{ N int }) }},
		{`{"n":"bad"}`, func() any { return new(struct{ N int }) }},
	}
	for i, tc := range inputs {
		sdec := stdjson.NewDecoder(strings.NewReader(tc.json))
		sdec.UseNumber()
		sv := tc.new()
		serr := sdec.Decode(sv)
		gdec := sjjson.NewDecoder(strings.NewReader(tc.json))
		gdec.UseNumber()
		gv := tc.new()
		gerr := gdec.Decode(gv)
		if (serr == nil) != (gerr == nil) {
			t.Fatalf("case %d: std err=%v sj err=%v", i, serr, gerr)
		}
		if serr == nil {
			if !reflect.DeepEqual(derefAny(gv), derefAny(sv)) {
				t.Fatalf("case %d: got %#v want %#v", i, derefAny(gv), derefAny(sv))
			}
			continue
		}
		var stdTE *stdjson.UnmarshalTypeError
		var gotTE *sjjson.UnmarshalTypeError
		if !errors.As(serr, &stdTE) || !errors.As(gerr, &gotTE) {
			t.Fatalf("case %d: err types std=%T sj=%T", i, serr, gerr)
		}
		if gotTE.Value != stdTE.Value || gotTE.Type != stdTE.Type ||
			gotTE.Offset != stdTE.Offset || gotTE.Error() != stdTE.Error() {
			t.Fatalf("case %d: sj %+v (%q) want std %+v (%q)",
				i, gotTE, gotTE.Error(), stdTE, stdTE.Error())
		}
	}
}

func TestDecoderInterleavedArrayStructsOffsets(t *testing.T) {
	input := `[{"a":1},{"a":2}] {"b":3} [4,5]`
	sdec := stdjson.NewDecoder(strings.NewReader(input))
	gdec := sjjson.NewDecoder(strings.NewReader(input))

	type row struct{ A int }
	var sr, gr []row
	if err := sdec.Decode(&sr); err != nil {
		t.Fatal(err)
	}
	if err := gdec.Decode(&gr); err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(gr, sr) || len(gr) != 2 {
		t.Fatalf("array of structs got %#v want %#v", gr, sr)
	}
	if gdec.InputOffset() != sdec.InputOffset() {
		t.Fatalf("offset after fast decode sj=%d std=%d",
			gdec.InputOffset(), sdec.InputOffset())
	}
	// Force the fallback through More and Token and check offset continuity.
	gMore := gdec.More()
	sMore := sdec.More()
	if gMore != sMore {
		t.Fatalf("More mismatch sj=%v std=%v", gMore, sMore)
	}
	var sm, gm map[string]int
	if err := sdec.Decode(&sm); err != nil {
		t.Fatal(err)
	}
	if err := gdec.Decode(&gm); err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(gm, sm) || gm["b"] != 3 {
		t.Fatalf("map got %#v want %#v", gm, sm)
	}
	if gdec.InputOffset() != sdec.InputOffset() {
		t.Fatalf("offset after fallback decode sj=%d std=%d",
			gdec.InputOffset(), sdec.InputOffset())
	}
	stok, serr := sdec.Token()
	gtok, gerr := gdec.Token()
	if serr != nil || gerr != nil || stok != gtok || gtok != sjjson.Delim('[') {
		t.Fatalf("token std=%v,%v sj=%v,%v", stok, serr, gtok, gerr)
	}
	if gdec.InputOffset() != sdec.InputOffset() {
		t.Fatalf("offset after token sj=%d std=%d",
			gdec.InputOffset(), sdec.InputOffset())
	}
}

func TestEncoderIndentStreamAndHTMLDifferential(t *testing.T) {
	values := []any{
		map[string][]int{"a": {1, 2}},
		[]string{"<b>", "é"},
		nil,
		42,
	}
	for _, prefix := range []string{"", ">", "p"} {
		for _, indent := range []string{"", "  ", "\t"} {
			var want, got bytes.Buffer
			sen := stdjson.NewEncoder(&want)
			gen := sjjson.NewEncoder(&got)
			sen.SetEscapeHTML(false)
			sen.SetIndent(prefix, indent)
			gen.SetEscapeHTML(false)
			gen.SetIndent(prefix, indent)
			for _, v := range values {
				if err := sen.Encode(v); err != nil {
					t.Fatal(err)
				}
				if err := gen.Encode(v); err != nil {
					t.Fatal(err)
				}
			}
			if got.String() != want.String() {
				t.Fatalf("prefix=%q indent=%q: got %q want %q",
					prefix, indent, got.String(), want.String())
			}
		}
	}
	// SetEscapeHTML(true) combined with indentation.
	var want, got bytes.Buffer
	sen := stdjson.NewEncoder(&want)
	sen.SetIndent("", "  ")
	gen := sjjson.NewEncoder(&got)
	gen.SetEscapeHTML(true)
	gen.SetIndent("", "  ")
	v := map[string]string{"html": "<a>&\u2028"}
	if err := sen.Encode(v); err != nil {
		t.Fatal(err)
	}
	if err := gen.Encode(v); err != nil {
		t.Fatal(err)
	}
	if got.String() != want.String() {
		t.Fatalf("indent+escape got %q want %q", got.String(), want.String())
	}
}
