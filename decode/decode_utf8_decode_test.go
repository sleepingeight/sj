package decode_test

import (
	"bytes"
	stdjson "encoding/json"
	"errors"
	"io"
	"reflect"
	"strings"
	"testing"
	"unicode/utf8"

	sj "github.com/sleepingeight/sj"
	"github.com/sleepingeight/sj/decode"
)

// utf8Plain is an optimistic-eligible struct: plain scalar fields only.
type utf8Plain struct {
	A int    `json:"a"`
	B string `json:"b"`
	F string `json:"f"`
	G bool   `json:"g"`
	H string `json:"h"`
}

// utf8Rich carries every shape that has its own string materialization path.
type utf8Rich struct {
	A string            `json:"a"`
	B string            `json:"b"`
	C string            `json:"c"`
	N int               `json:"n"`
	M map[string]string `json:"m"`
	L []string          `json:"l"`
	X any               `json:"x"`
}

type utf8RawStruct struct {
	R decode.RawMessage `json:"r"`
	S string            `json:"s"`
}

type utf8StdRawStruct struct {
	R stdjson.RawMessage `json:"r"`
	S string             `json:"s"`
}

type utf8StringOption struct {
	Q string `json:"q,string"`
}

// utf8Patterns lists invalid UTF-8 byte sequences and valid content that must
// stay unchanged. None contains a raw quote or backslash except the escape
// pattern, whose backslashes are valid JSON escapes when inserted in a string.
var utf8Patterns = []struct {
	name string
	raw  string
}{
	{"ff", "\xff"},
	{"fe", "\xfe"},
	{"80", "\x80"},
	{"c0af", "\xc0\xaf"},
	{"e282", "\xe2\x82"},
	{"eda080", "\xed\xa0\x80"},
	{"c328", "\xc3("},
	{"f09f98", "\xf0\x9f\x98"},
	{"f4908080", "\xf4\x90\x80\x80"},
	{"ffff", "\xff\xff"},
	{"c328a0a1", "\xc3\x28\xa0\xa1"},
	{"e08080", "\xe0\x80\x80"},
	{"mixed", "a\xffb\xe2\x82c\xfe"},
	{"replacement_then_invalid", "\xef\xbf\xbd\xff"},
	{"empty", ""},
	{"ascii", "ok"},
	{"eacute", "\xc3\xa9"},
	{"emoji", "\xf0\x9f\x98\x80"},
	{"escapes", `a\n\t\"\\b`},
	{"uescape", `\u00e9`},
	{"replacement", "\xef\xbf\xbd"},
}

func utf8IsCodeUTF8(err error) bool {
	if err == nil {
		return false
	}
	if e, ok := errors.AsType[*sj.Error](err); ok {
		return e.Code == sj.CodeUTF8
	}
	return false
}

// utf8Diff checks that encoding/json and decode agree on success, error
// presence, and decoded value for target T. It also requires that a decode
// never reports CodeUTF8.
func utf8Diff[T any](t *testing.T, label string, in []byte) {
	t.Helper()
	var std, got T
	stdErr := stdjson.Unmarshal(in, &std)
	gotErr := decode.UnmarshalJSON(in, &got)
	if utf8IsCodeUTF8(gotErr) {
		t.Errorf("%s: decode returned CodeUTF8 for %q: %v", label, in, gotErr)
	}
	if (stdErr == nil) != (gotErr == nil) {
		t.Errorf("%s: error mismatch for %q: std=%v sj=%v", label, in, stdErr, gotErr)
		return
	}
	if stdErr != nil {
		return
	}
	if !reflect.DeepEqual(std, got) {
		t.Errorf("%s: value mismatch for %q:\nstd=%#v\nsj =%#v", label, in, std, got)
	}
}

func utf8Docs(p string) []struct {
	name string
	doc  string
} {
	return []struct {
		name string
		doc  string
	}{
		{"rootString", `"` + p + `"`},
		{"structRich", `{"a":"x` + p + `y","b":"` + p + `","c":"ok","n":7,` +
			`"m":{"k` + p + `":"v` + p + `"},"l":["x` + p + `","ok"],` +
			`"x":{"k` + p + `":["` + p + `",true,null,1.5]}}`},
		{"mapStringString", `{"k` + p + `":"v` + p + `","ok":"ok"}`},
		{"mapStringAny", `{"k` + p + `":{"v` + p + `":["` + p + `",true,null,1.5]}}`},
		{"mapStringInt", `{"k` + p + `":1,"ok":2}`},
		{"mapIntString", `{"1":"v` + p + `","2":"ok"}`},
		{"sliceString", `["x` + p + `y","` + p + `","ok"]`},
		{"sliceAny", `["x` + p + `y",{"k` + p + `":"v` + p + `"},["` + p + `"],null,1.5]`},
		{"plain", `{"a":1,"b":"` + p + `","f":"x` + p + `y","g":true,"h":"` + p + `"}`},
		{"slicePlain", `[{"a":1,"b":"` + p + `","f":"x` + p + `y","g":true,"h":"` + p + `"},` +
			`{"a":2,"b":"ok","f":"caf\xc3\xa9","g":false,"h":"ok"}]`},
		{"slicePlainNull", `[null,{"a":1,"b":"` + p + `"},{"a":2,"f":"` + p + `"}]`},
		{"nestedAny", `{"a":{"b":[{"c":"x` + p + `y"}]}}`},
		{"mapSlicePlain", `{"m":[{"a":1,"b":"` + p + `"}]}`},
		{"structStringOption", `{"q":"\"x` + p + `y\""}`},
		{"structWithRaw", `{"r":{"k` + p + `":"v` + p + `"},"s":"x` + p + `y"}`},
	}
}

func TestInvalidUTF8MatchesEncodingJSON(t *testing.T) {
	for _, pat := range utf8Patterns {
		for _, tc := range utf8Docs(pat.raw) {
			in := []byte(tc.doc)
			name := pat.name + "/" + tc.name
			utf8Diff[any](t, name, in)
			utf8Diff[string](t, name, in)
			utf8Diff[[]string](t, name, in)
			utf8Diff[[]any](t, name, in)
			utf8Diff[map[string]string](t, name, in)
			utf8Diff[map[string]any](t, name, in)
			utf8Diff[map[string]int](t, name, in)
			utf8Diff[map[int]string](t, name, in)
			utf8Diff[utf8Plain](t, name, in)
			utf8Diff[[]utf8Plain](t, name, in)
			utf8Diff[[]*utf8Plain](t, name, in)
			utf8Diff[utf8Rich](t, name, in)
			utf8Diff[map[string][]string](t, name, in)
			utf8Diff[[]map[string]any](t, name, in)
			utf8Diff[utf8StringOption](t, name, in)
		}
	}
}

func TestInvalidUTF8OutsideStringsMatchesEncodingJSON(t *testing.T) {
	inputs := []string{
		"{\xff:1}",
		"{\"a\":\xff}",
		"{\"a\":1,\xff}",
		"[\xff]",
		"\xff",
		" {\xff} ",
		"{\"a\"\xff:1}",
		"{\"a\":1}\xff",
		"\xef\xbb\xbf{}",
		"tru\xffe",
		"1\xff",
		"\"a\xffb\"x",
		"\"a\xffb",
		"[\"a\xffb\",]",
		"{\"a\":\"\xff\",}",
	}
	for _, in := range inputs {
		b := []byte(in)
		utf8Diff[any](t, "outside", b)
		utf8Diff[string](t, "outside", b)
		utf8Diff[[]string](t, "outside", b)
		utf8Diff[map[string]string](t, "outside", b)
		utf8Diff[utf8Rich](t, "outside", b)
		utf8Diff[decode.RawMessage](t, "outside", b)
		utf8Diff[utf8RawStruct](t, "outside", b)
	}
}

func TestInvalidUTF8RawMessageAndRawString(t *testing.T) {
	inputs := []string{
		"\"a\xffb\"",
		"{\"k\xff\":\"v\xfe\"}",
		"[1,\"x\xff\",{\"k\xff\":\"v\xfe\"}]",
		" {\"a\":\"\xff\"} ",
		"\"x\xff\\ny\"",
		"{\"a\":\"caf\xc3\xa9\",\"b\":\"\xff\"}",
	}
	for _, in := range inputs {
		b := []byte(in)
		var std stdjson.RawMessage
		var got decode.RawMessage
		stdErr := stdjson.Unmarshal(b, &std)
		gotErr := decode.UnmarshalJSON(b, &got)
		if (stdErr == nil) != (gotErr == nil) {
			t.Errorf("RawMessage error mismatch for %q: std=%v sj=%v", in, stdErr, gotErr)
		} else if stdErr == nil && !bytes.Equal(std, got) {
			t.Errorf("RawMessage bytes mismatch for %q: std=%q sj=%q", in, std, got)
		}
		var raw decode.RawString
		if len(std) == 0 || std[0] != '"' {
			// RawString accepts only a JSON string token.
			if err := decode.UnmarshalJSON(b, &raw); err == nil {
				t.Errorf("RawString accepted non-string %q", in)
			}
			continue
		}
		if err := decode.UnmarshalJSON(b, &raw); err != nil {
			t.Errorf("RawString error for %q: %v", in, err)
		} else if !bytes.Equal(raw, std) {
			t.Errorf("RawString bytes mismatch for %q: got=%q want=%q", in, raw, std)
		}
	}

	in := []byte("{\"r\":{\"k\xff\":\"v\xfe\"},\"s\":\"x\xffy\"}")
	var stdS utf8StdRawStruct
	var gotS utf8RawStruct
	if err := stdjson.Unmarshal(in, &stdS); err != nil {
		t.Fatal(err)
	}
	if err := decode.UnmarshalJSON(in, &gotS); err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(stdS.R, gotS.R) {
		t.Errorf("struct RawMessage bytes mismatch: std=%q sj=%q", stdS.R, gotS.R)
	}
	if stdS.S != gotS.S {
		t.Errorf("struct string mismatch: std=%q sj=%q", stdS.S, gotS.S)
	}
}

func TestInvalidUTF8StreamingDecoderMatchesEncodingJSON(t *testing.T) {
	stream := []string{
		`"a` + "\xff" + `b"`,
		`{"k` + "\xff" + `":"v` + "\xfe" + `"}`,
		`["x` + "\xff" + `","ok"]`,
		`123`,
		`{"a":{"b":["` + "\xe2\x82" + `",true,null]}}`,
		`true`,
		`null`,
	}
	joined := []byte(strings.Join(stream, " \n"))
	for _, size := range []int{1, 2, 3, 7, 64, 4096} {
		stdDec := stdjson.NewDecoder(bytes.NewReader(joined))
		sjDec := decode.NewDecoder(&utf8ChunkReader{data: joined, size: size})
		for i := range stream {
			var stdV, sjV any
			stdErr := stdDec.Decode(&stdV)
			sjErr := sjDec.Decode(&sjV)
			if utf8IsCodeUTF8(sjErr) {
				t.Fatalf("size %d item %d: CodeUTF8: %v", size, i, sjErr)
			}
			if (stdErr == nil) != (sjErr == nil) {
				t.Fatalf("size %d item %d: err mismatch std=%v sj=%v", size, i, stdErr, sjErr)
			}
			if stdErr != nil {
				break
			}
			if !reflect.DeepEqual(stdV, sjV) {
				t.Fatalf("size %d item %d: value mismatch std=%#v sj=%#v", size, i, stdV, sjV)
			}
		}
		var stdEnd, sjEnd any
		stdErr, sjErr := stdDec.Decode(&stdEnd), sjDec.Decode(&sjEnd)
		if stdErr != io.EOF || sjErr != io.EOF {
			t.Fatalf("size %d: trailing decode std=%v sj=%v", size, stdErr, sjErr)
		}
	}
}

// utf8ChunkReader returns at most size bytes per Read.
type utf8ChunkReader struct {
	data []byte
	size int
	pos  int
}

func (r *utf8ChunkReader) Read(p []byte) (int, error) {
	if r.pos >= len(r.data) {
		return 0, io.EOF
	}
	limit := min(r.size, len(p), len(r.data)-r.pos)
	n := copy(p[:limit], r.data[r.pos:r.pos+limit])
	r.pos += n
	return n, nil
}

func TestInvalidUTF8LargeValuesAndStreamWindows(t *testing.T) {
	// A single string longer than both the 16KB chunk window and the 64KB
	// whole-document threshold, with invalid bytes around both boundaries.
	const textLen = 70000
	text := []byte(strings.Repeat("a", textLen))
	offsets := []int{
		0, 1, 16382, 16383, 16384, 16385,
		32767, 32768, 65534, 65535, 65536, 69998,
	}
	for _, off := range offsets {
		text[off] = 0xff
	}
	// Every 0xff sits between ASCII 'a's, so each one is its own invalid
	// byte replaced by one U+FFFD.
	wantText := strings.ReplaceAll(string(text), "\xff", "\uFFFD")

	rootString := []byte(`"` + string(text) + `"`)
	var gotString string
	if err := decode.UnmarshalJSON(rootString, &gotString); err != nil {
		t.Fatal(err)
	}
	if gotString != wantText {
		t.Errorf("large root string mismatch: len=%d want len=%d", len(gotString), len(wantText))
	}

	objs := []struct {
		name string
		doc  []byte
		typ  string
	}{
		{"structField", []byte(`{"a":"` + string(text) + `"}`), "struct"},
		{"mapValue", []byte(`{"k":"` + string(text) + `"}`), "map"},
		{"sliceElem", []byte(`["` + string(text) + `"]`), "slice"},
		{"any", []byte(`{"k":["` + string(text) + `"]}`), "any"},
	}
	for _, ob := range objs {
		switch ob.typ {
		case "struct":
			var std, got struct {
				A string `json:"a"`
			}
			if err := stdjson.Unmarshal(ob.doc, &std); err != nil {
				t.Fatal(err)
			}
			if err := decode.UnmarshalJSON(ob.doc, &got); err != nil {
				t.Fatal(err)
			}
			if got.A != std.A || got.A != wantText {
				t.Errorf("%s mismatch", ob.name)
			}
		case "map":
			var std, got map[string]string
			if err := stdjson.Unmarshal(ob.doc, &std); err != nil {
				t.Fatal(err)
			}
			if err := decode.UnmarshalJSON(ob.doc, &got); err != nil {
				t.Fatal(err)
			}
			if !reflect.DeepEqual(std, got) {
				t.Errorf("%s mismatch", ob.name)
			}
		case "slice":
			var std, got []string
			if err := stdjson.Unmarshal(ob.doc, &std); err != nil {
				t.Fatal(err)
			}
			if err := decode.UnmarshalJSON(ob.doc, &got); err != nil {
				t.Fatal(err)
			}
			if !reflect.DeepEqual(std, got) {
				t.Errorf("%s mismatch", ob.name)
			}
		case "any":
			var std, got any
			if err := stdjson.Unmarshal(ob.doc, &std); err != nil {
				t.Fatal(err)
			}
			if err := decode.UnmarshalJSON(ob.doc, &got); err != nil {
				t.Fatal(err)
			}
			if !reflect.DeepEqual(std, got) {
				t.Errorf("%s mismatch", ob.name)
			}
		}
	}

	for _, size := range []int{1, 7, 1024, 16384, 4096} {
		var stdV, sjV string
		stdErr := stdjson.NewDecoder(bytes.NewReader(rootString)).Decode(&stdV)
		sjErr := decode.NewDecoder(&utf8ChunkReader{data: rootString, size: size}).Decode(&sjV)
		if (stdErr == nil) != (sjErr == nil) || (stdErr == nil && stdV != sjV) {
			t.Errorf(
				"stream large root string size=%d: std(%v,%v) sj(%v,%v)",
				size, stdErr, stdV == wantText, sjErr, sjV == wantText,
			)
		}
	}

	// An array of many container elements spans several 16KB windows. The
	// invalid bytes sit in a few elements so other windows stay valid UTF-8.
	var sb strings.Builder
	sb.WriteByte('[')
	const count = 800
	for i := range count {
		if i > 0 {
			sb.WriteByte(',')
		}
		s := "ok"
		if i == 0 || i == 7 || i == count/2 || i == count-1 {
			s = "x" + string([]byte{0xff, 0xfe}) + "y"
		}
		sb.WriteString(`{"a":1,"b":"` + s + `","f":"` + s + `","g":true,"h":"` + s + `"}`)
	}
	sb.WriteByte(']')
	arr := []byte(sb.String())
	var stdArr []utf8Plain
	if err := stdjson.Unmarshal(arr, &stdArr); err != nil {
		t.Fatal(err)
	}
	for _, size := range []int{1, 13, 4096, 65536} {
		var got []utf8Plain
		err := decode.NewDecoder(&utf8ChunkReader{data: arr, size: size}).Decode(&got)
		if err != nil {
			t.Fatalf("stream array size=%d: %v", size, err)
		}
		if !reflect.DeepEqual(stdArr, got) {
			t.Fatalf("stream array size=%d: value mismatch", size)
		}
	}
}

func TestUnmarshalJSONFastKeepsInvalidUTF8Raw(t *testing.T) {
	// Root string, unescaped and escaped.
	var gotString string
	if err := decode.UnmarshalJSONFast([]byte(`"a`+"\xff"+`b"`), &gotString); err != nil {
		t.Fatal(err)
	}
	if gotString != "a\xffb" {
		t.Errorf("Fast root string = %q", gotString)
	}
	gotString = ""
	if err := decode.UnmarshalJSONFast([]byte(`"a`+"\xff"+`\n\u00e9b"`), &gotString); err != nil {
		t.Fatal(err)
	}
	if want := "a\xff\n\u00e9b"; gotString != want {
		t.Errorf("Fast escaped root string = %q, want %q", gotString, want)
	}

	// Struct fields.
	var plain utf8Plain
	in := []byte(
		`{"a":1,"b":"p` + "\xfe" + `q","f":"x` + "\xff" + `y","g":true,"h":"` + "\xe2\x82" + `"}`,
	)
	if err := decode.UnmarshalJSONFast(in, &plain); err != nil {
		t.Fatal(err)
	}
	wantPlain := utf8Plain{A: 1, B: "p\xfeq", F: "x\xffy", G: true, H: "\xe2\x82"}
	if plain != wantPlain {
		t.Errorf("Fast plain = %#v, want %#v", plain, wantPlain)
	}

	// Struct of structs (direct struct-slice decoder).
	var slice []utf8Plain
	in = []byte(`[{"a":1,"b":"p` + "\xfe" + `q","f":"x` + "\xff" + `y","g":true,"h":"ok"}]`)
	if err := decode.UnmarshalJSONFast(in, &slice); err != nil {
		t.Fatal(err)
	}
	wantSlice := []utf8Plain{{A: 1, B: "p\xfeq", F: "x\xffy", G: true, H: "ok"}}
	if !reflect.DeepEqual(slice, wantSlice) {
		t.Errorf("Fast []plain = %#v, want %#v", slice, wantSlice)
	}

	// Map keys and values.
	var m map[string]string
	if err := decode.UnmarshalJSONFast([]byte(`{"k`+"\xff"+`":"v`+"\xfe"+`"}`), &m); err != nil {
		t.Fatal(err)
	}
	wantMap := map[string]string{"k\xff": "v\xfe"}
	if !reflect.DeepEqual(m, wantMap) {
		t.Errorf("Fast map = %#v, want %#v", m, wantMap)
	}

	// Slice of strings.
	var strs []string
	if err := decode.UnmarshalJSONFast(
		[]byte(`["`+"\xff"+`","`+"\xe2\x82"+`","ok"]`),
		&strs,
	); err != nil {
		t.Fatal(err)
	}
	wantStrs := []string{"\xff", "\xe2\x82", "ok"}
	if !reflect.DeepEqual(strs, wantStrs) {
		t.Errorf("Fast []string = %#v, want %#v", strs, wantStrs)
	}

	// any, map[string]any, and rich struct.
	var anyV any
	if err := decode.UnmarshalJSONFast(
		[]byte(`{"`+"\xff"+`":["`+"\xfe"+`",{"k`+"\xff"+`":"v`+"\xfe"+`"}]}`),
		&anyV,
	); err != nil {
		t.Fatal(err)
	}
	wantAny := map[string]any{"\xff": []any{"\xfe", map[string]any{"k\xff": "v\xfe"}}}
	if !reflect.DeepEqual(anyV, wantAny) {
		t.Errorf("Fast any = %#v, want %#v", anyV, wantAny)
	}
	var anyMap map[string]any
	if err := decode.UnmarshalJSONFast(
		[]byte(`{"k`+"\xff"+`":"v`+"\xfe"+`"}`),
		&anyMap,
	); err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(anyMap, map[string]any{"k\xff": "v\xfe"}) {
		t.Errorf("Fast map[string]any = %#v", anyMap)
	}
	var rich utf8Rich
	in = []byte(`{"a":"x` + "\xff" + `y","b":"` + "\xfe" + `","c":"ok","n":1,` +
		`"m":{"k` + "\xff" + `":"v` + "\xfe" + `"},"l":["` + "\xff" + `"],` +
		`"x":{"k` + "\xff" + `":["` + "\xfe" + `"]}}`)
	if err := decode.UnmarshalJSONFast(in, &rich); err != nil {
		t.Fatal(err)
	}
	wantRich := utf8Rich{
		A: "x\xffy",
		B: "\xfe",
		C: "ok",
		N: 1,
		M: map[string]string{"k\xff": "v\xfe"},
		L: []string{"\xff"},
		X: map[string]any{"k\xff": []any{"\xfe"}},
	}
	if !reflect.DeepEqual(rich, wantRich) {
		t.Errorf("Fast rich = %#v, want %#v", rich, wantRich)
	}

	// RawMessage keeps bytes as given.
	var raw decode.RawMessage
	if err := decode.UnmarshalJSONFast([]byte(`{"k`+"\xff"+`":"v`+"\xfe"+`"}`), &raw); err != nil {
		t.Fatal(err)
	}
	if string(raw) != `{"k`+"\xff"+`":"v`+"\xfe"+`"}` {
		t.Errorf("Fast RawMessage = %q", raw)
	}

	// Valid UTF-8 documents decode identically under Fast and encoding/json.
	for _, pat := range utf8Patterns {
		if !utf8.ValidString(pat.raw) {
			continue
		}
		for _, tc := range utf8Docs(pat.raw) {
			in := []byte(tc.doc)
			checkFastValid[any](t, pat.name+"/"+tc.name, in)
			checkFastValid[string](t, pat.name+"/"+tc.name, in)
			checkFastValid[[]string](t, pat.name+"/"+tc.name, in)
			checkFastValid[map[string]string](t, pat.name+"/"+tc.name, in)
			checkFastValid[utf8Plain](t, pat.name+"/"+tc.name, in)
			checkFastValid[[]utf8Plain](t, pat.name+"/"+tc.name, in)
			checkFastValid[utf8Rich](t, pat.name+"/"+tc.name, in)
		}
	}
}

func checkFastValid[T any](t *testing.T, label string, in []byte) {
	t.Helper()
	var std, got T
	stdErr := stdjson.Unmarshal(in, &std)
	gotErr := decode.UnmarshalJSONFast(in, &got)
	if (stdErr == nil) != (gotErr == nil) {
		t.Errorf("Fast %s: error mismatch for %q: std=%v sj=%v", label, in, stdErr, gotErr)
		return
	}
	if stdErr == nil && !reflect.DeepEqual(std, got) {
		t.Errorf("Fast %s: value mismatch for %q:\nstd=%#v\nsj =%#v", label, in, std, got)
	}
}

func TestValidJSONInvalidUTF8Parity(t *testing.T) {
	var inputs []string
	for _, pat := range utf8Patterns {
		for _, tc := range utf8Docs(pat.raw) {
			inputs = append(inputs, tc.doc)
		}
	}
	inputs = append(inputs,
		"{\xff:1}", "{\"a\":\xff}", "{\"a\":1,\xff}", "[\xff]", "\xff",
		" {\xff} ", "{\"a\"\xff:1}", "{\"a\":1}\xff", "\xef\xbb\xbf{}",
		"tru\xffe", "1\xff", "\"a\xffb\"x", "\"a\xffb", "[\"a\xffb\",]",
		"{\"a\":\"\xff\",}", "", " ", "null", "[]", "{}",
	)
	for _, in := range inputs {
		b := []byte(in)
		if got, want := decode.ValidJSON(b), stdjson.Valid(b); got != want {
			t.Errorf("ValidJSON(%q) = %v, encoding/json = %v", in, got, want)
		}
	}
}

// utf8RawCapture records the bytes a json.Unmarshaler receives.
type utf8RawCapture struct {
	Raw string
}

func (c *utf8RawCapture) UnmarshalJSON(b []byte) error {
	c.Raw = string(b)
	return nil
}

// utf8TextCapture records the bytes an encoding.TextUnmarshaler receives.
type utf8TextCapture string

func (c *utf8TextCapture) UnmarshalText(b []byte) error {
	*c = utf8TextCapture(b)
	return nil
}

type utf8HookStruct struct {
	A utf8RawCapture             `json:"a"`
	B utf8TextCapture            `json:"b"`
	C utf8TextCapture            `json:"c,string"`
	D map[string]utf8TextCapture `json:"d"`
}

func TestInvalidUTF8HooksMatchEncodingJSON(t *testing.T) {
	in := []byte(`{"a":"x` + "\xff" + `y","b":"p` + "\xfe" + `q",` +
		`"c":"\"m` + "\xff" + `n\"","d":{"k` + "\xff" + `":"v` + "\xfe" + `"}}`)
	var std, got utf8HookStruct
	stdErr := stdjson.Unmarshal(in, &std)
	gotErr := decode.UnmarshalJSON(in, &got)
	if (stdErr == nil) != (gotErr == nil) {
		t.Fatalf("hook error mismatch: std=%v sj=%v", stdErr, gotErr)
	}
	if stdErr != nil {
		t.Fatal(stdErr)
	}
	if got.A.Raw != std.A.Raw || got.A.Raw != `"x`+"\xff"+`y"` {
		t.Errorf("json.Unmarshaler raw bytes: std=%q sj=%q", std.A.Raw, got.A.Raw)
	}
	if string(got.B) != string(std.B) || string(got.B) != "p\uFFFDq" {
		t.Errorf("TextUnmarshaler field: std=%q sj=%q", std.B, got.B)
	}
	if string(got.C) != string(std.C) || string(got.C) != `"m`+"\uFFFD"+`n"` {
		t.Errorf("TextUnmarshaler ,string field: std=%q sj=%q", std.C, got.C)
	}
	if len(got.D) != len(std.D) {
		t.Fatalf("map hook length mismatch: std=%d sj=%d", len(std.D), len(got.D))
	}
	for k, v := range std.D {
		if gv, ok := got.D[k]; !ok || string(gv) != string(v) {
			t.Errorf("map hook key %q: std=%q sj=%q (ok=%v)", k, v, gv, ok)
		}
	}

	var stdRoot, gotRoot utf8RawCapture
	stdErr = stdjson.Unmarshal([]byte(`"k`+"\xff"+`v"`), &stdRoot)
	gotErr = decode.UnmarshalJSON([]byte(`"k`+"\xff"+`v"`), &gotRoot)
	if (stdErr == nil) != (gotErr == nil) || gotRoot.Raw != stdRoot.Raw {
		t.Errorf("root hook: std=(%v,%q) sj=(%v,%q)", stdErr, stdRoot.Raw, gotErr, gotRoot.Raw)
	}
}
