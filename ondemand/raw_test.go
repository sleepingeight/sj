package ondemand_test

import (
	stdjson "encoding/json"
	"strings"
	"testing"

	"github.com/sleepingeight/sj"
	"github.com/sleepingeight/sj/ondemand"
)

func TestODRawJSONToken(t *testing.T) {
	cases := []struct {
		json  string
		path  string
		token string
	}{
		{`{}`, "", "{"},
		{`{ }`, "", "{ "},
		{"{ \n }", "", "{ \n "},
		{" \n { \n } \n ", "", "{ \n "},
		{`[1, 2]`, "", "["},
		{`{"a": 1}`, "a", "1"},
		{`{"a":1 }`, "a", "1 "},
		{`"str"  `, "", `"str"  `},
		{`123 `, "", "123 "},
		{`true`, "", "true"},
		{`{"a": [ 1, 2 ], "b": { } }`, "a", "[ "},
		{`{"a": [ 1, 2 ], "b": { } }`, "b", "{ "},
		{`[ 10 ]`, "", "[ "},
	}
	for _, tc := range cases {
		var p ondemand.Parser
		doc, err := p.Iterate([]byte(tc.json))
		if err != nil {
			t.Fatalf("%q iterate: %v", tc.json, err)
		}
		v := doc.Root()
		if tc.path != "" {
			v, err = doc.FindField(tc.path)
			if err != nil {
				t.Fatalf("%q field %q: %v", tc.json, tc.path, err)
			}
		}
		tok, err := v.RawJSONToken()
		if err != nil {
			t.Fatalf("%q token: %v", tc.json, err)
		}
		if string(tok) != tc.token {
			t.Errorf("%q token=%q, want %q", tc.json, tok, tc.token)
		}
	}
	var p ondemand.Parser
	doc, err := p.Iterate([]byte(`{"a":1}`))
	if err != nil {
		t.Fatal(err)
	}
	tok, err := doc.RawJSONToken()
	if err != nil || string(tok) != "{" {
		t.Errorf("Document.RawJSONToken=%q, %v", tok, err)
	}
}

func TestOnDemandRawJSONAndMarshal(t *testing.T) {
	const input = `{"obj":{"x":1},"arr":[1,2],"s":"text","n":-1.5e+2,` +
		`"b":true,"z":null,"big":123456789012345678901234567890}`
	var p ondemand.Parser
	doc, err := p.Iterate([]byte(input))
	if err != nil {
		t.Fatal(err)
	}
	raw, err := doc.RawJSON()
	if err != nil || string(raw) != input {
		t.Fatalf("Document.RawJSON=%q, %v", raw, err)
	}
	raw, err = doc.MarshalJSON()
	if err != nil || string(raw) != input {
		t.Fatalf("Document.MarshalJSON=%q, %v", raw, err)
	}
	viaJSON, err := stdjson.Marshal(doc)
	if err != nil || string(viaJSON) != input {
		t.Fatalf("json.Marshal(Document)=%q, %v", viaJSON, err)
	}

	root := doc.Root()
	if raw, err := root.RawJSON(); err != nil || string(raw) != input {
		t.Fatalf("Root.RawJSON=%q, %v", raw, err)
	}
	if _, err := root.Raw(); sj.CodeOf(err) != sj.CodeIncorrectType {
		t.Fatalf("Root.Raw error=%v, want incorrect type", err)
	}

	objRaw, err := doc.Root().Object()
	if err != nil {
		t.Fatal(err)
	}
	if raw, err := objRaw.RawJSON(); err != nil || string(raw) != input {
		t.Fatalf("Object.RawJSON=%q, %v", raw, err)
	}
	if raw, err := objRaw.MarshalJSON(); err != nil || string(raw) != input {
		t.Fatalf("Object.MarshalJSON=%q, %v", raw, err)
	}
	if raw, err := stdjson.Marshal(objRaw); err != nil || string(raw) != input {
		t.Fatalf("json.Marshal(Object)=%q, %v", raw, err)
	}

	for _, tc := range []struct {
		key string
		raw string
	}{
		{"obj", `{"x":1}`},
		{"arr", `[1,2]`},
		{"s", `"text"`},
		{"n", `-1.5e+2`},
		{"b", `true`},
		{"z", `null`},
		{"big", `123456789012345678901234567890`},
	} {
		v, err := root.AtPointer("/" + tc.key)
		if err != nil {
			t.Fatalf("AtPointer(%q): %v", tc.key, err)
		}
		got, err := v.RawJSON()
		if err != nil || string(got) != tc.raw {
			t.Fatalf("RawJSON(%q)=%q, %v; want %q", tc.key, got, err, tc.raw)
		}
		rawString, err := v.Raw()
		if tc.key == "s" {
			if err != nil || string(rawString) != tc.raw {
				t.Fatalf("Raw(%q)=%q, %v; want %q", tc.key, rawString, err, tc.raw)
			}
		} else if sj.CodeOf(err) != sj.CodeIncorrectType {
			t.Fatalf("Raw(%q) error=%v, want incorrect type", tc.key, err)
		}
	}

	arrValue, err := doc.AtPointer("/arr")
	if err != nil {
		t.Fatal(err)
	}
	arr, err := arrValue.Array()
	if err != nil {
		t.Fatal(err)
	}
	if raw, err := arr.RawJSON(); err != nil || string(raw) != `[1,2]` {
		t.Fatalf("Array.RawJSON=%q, %v", raw, err)
	}
	if raw, err := arr.MarshalJSON(); err != nil || string(raw) != `[1,2]` {
		t.Fatalf("Array.MarshalJSON=%q, %v", raw, err)
	}
	if raw, err := stdjson.Marshal(arr); err != nil || string(raw) != `[1,2]` {
		t.Fatalf("json.Marshal(Array)=%q, %v", raw, err)
	}

	// Raw tokens preserve original whitespace; the document token excludes
	// trailing input whitespace while RawJSONToken includes token-adjacent
	// whitespace.
	const spaced = "{\n  \"a\" : [ 1 , 2 ] ,\n  \"b\" : \"x y\"\n}  \n"
	spacedDoc, err := p.Iterate([]byte(spaced))
	if err != nil {
		t.Fatal(err)
	}
	raw, err = spacedDoc.RawJSON()
	if err != nil || string(raw) != strings.TrimRight(spaced, " \n") {
		t.Fatalf("spaced Document.RawJSON=%q, %v", raw, err)
	}
	raw, err = spacedDoc.RawJSONToken()
	if err != nil || string(raw) != "{\n  " {
		t.Fatalf("spaced Document.RawJSONToken=%q, %v", raw, err)
	}
	av, err := spacedDoc.AtPointer("/a")
	if err != nil {
		t.Fatal(err)
	}
	if raw, err := av.RawJSON(); err != nil || string(raw) != "[ 1 , 2 ]" {
		t.Fatalf("spaced a raw=%q, %v", raw, err)
	}
	if raw, err := av.RawJSONToken(); err != nil || string(raw) != "[ " {
		t.Fatalf("spaced a token=%q, %v", raw, err)
	}

	// Root scalar raw token keeps trailing whitespace for RawJSONToken.
	scalarDoc, err := p.Iterate([]byte(`"str"  `))
	if err != nil {
		t.Fatal(err)
	}
	if raw, err := scalarDoc.RawJSON(); err != nil || string(raw) != `"str"` {
		t.Fatalf("scalar Document.RawJSON=%q, %v", raw, err)
	}
	if raw, err := scalarDoc.RawJSONToken(); err != nil || string(raw) != `"str"  ` {
		t.Fatalf("scalar Document.RawJSONToken=%q, %v", raw, err)
	}
}

func TestRawJSONErrors(t *testing.T) {
	var zero ondemand.Value
	if _, err := zero.RawJSON(); sj.CodeOf(err) != sj.CodeIncompleteArrayOrObject {
		t.Fatalf("zero RawJSON error=%v", err)
	}
	if _, err := zero.Raw(); sj.CodeOf(err) != sj.CodeIncompleteArrayOrObject {
		t.Fatalf("zero Raw error=%v", err)
	}
	if _, err := zero.RawJSONToken(); sj.CodeOf(err) != sj.CodeIncompleteArrayOrObject {
		t.Fatalf("zero RawJSONToken error=%v", err)
	}
	var zeroDoc ondemand.Document
	if _, err := zeroDoc.RawJSON(); sj.CodeOf(err) != sj.CodeIncompleteArrayOrObject {
		t.Fatalf("zero Document RawJSON error=%v", err)
	}
	var zeroObj ondemand.Object
	if _, err := zeroObj.RawJSON(); sj.CodeOf(err) != sj.CodeIncompleteArrayOrObject {
		t.Fatalf("zero Object RawJSON error=%v", err)
	}
	var zeroArr ondemand.Array
	if _, err := zeroArr.RawJSON(); sj.CodeOf(err) != sj.CodeIncompleteArrayOrObject {
		t.Fatalf("zero Array RawJSON error=%v", err)
	}

	var p ondemand.Parser
	for _, tc := range []struct {
		input string
		code  sj.Code
	}{
		{"tru", sj.CodeTAtom},
		{"truex", sj.CodeTAtom},
		{"true_", sj.CodeTAtom},
		{"false_", sj.CodeFAtom},
		{"nul", sj.CodeNAtom},
		{"01", sj.CodeNumber},
		{"1.", sj.CodeNumber},
		{"-", sj.CodeNumber},
	} {
		doc, err := p.Iterate([]byte(tc.input))
		if err != nil {
			t.Fatalf("Iterate(%q): %v", tc.input, err)
		}
		if _, err := doc.RawJSON(); sj.CodeOf(err) != tc.code {
			t.Errorf("RawJSON(%q) error=%v, want %v", tc.input, err, tc.code)
		}
		if _, err := doc.Root().Raw(); sj.CodeOf(err) != tc.code {
			t.Errorf("Raw(%q) error=%v, want %v", tc.input, err, tc.code)
		}
	}
	incompleteDoc, err := p.Iterate([]byte(`[1,2`))
	if err != nil {
		t.Fatal(err)
	}
	if _, err := incompleteDoc.RawJSON(); sj.CodeOf(err) != sj.CodeIncompleteArrayOrObject {
		t.Fatalf("incomplete RawJSON error=%v, want incomplete", err)
	}
	if incompleteDoc.IsAlive() {
		t.Fatal("fatal incomplete RawJSON left document alive")
	}
	unclosedDoc, err := p.IterateAllowIncompleteJSON([]byte(`"cut`))
	if err != nil {
		t.Fatal(err)
	}
	if _, err := unclosedDoc.RawJSON(); sj.CodeOf(err) != sj.CodeUnclosedString {
		t.Fatalf("unclosed RawJSON error=%v, want unclosed string", err)
	}
	if _, err := unclosedDoc.RawJSONToken(); sj.CodeOf(err) != sj.CodeUnclosedString {
		t.Fatalf("unclosed RawJSONToken error=%v, want unclosed string", err)
	}
}

func TestRawOutputMinifyIntegration(t *testing.T) {
	const input = `  { "a" : [ 1 , 2 , { "k" : "v" } ] , "s" : "x y" }  `
	padded := sj.Pad(input)
	var p ondemand.Parser
	doc, err := p.IteratePadded(padded)
	if err != nil {
		t.Fatal(err)
	}
	docRaw, err := doc.RawJSON()
	if err != nil {
		t.Fatal(err)
	}
	if string(docRaw) != strings.TrimSpace(input) {
		t.Fatalf("docRaw=%q", docRaw)
	}
	want, err := sj.MinifyString([]byte(input))
	if err != nil {
		t.Fatal(err)
	}
	dst := make([]byte, 0, len(docRaw))
	got, err := sj.Minify(dst, docRaw)
	if err != nil || string(got) != string(want) {
		t.Fatalf("Minify(docRaw)=%q, %v; want %q", got, err, want)
	}
	av, err := doc.AtPointer("/a")
	if err != nil {
		t.Fatal(err)
	}
	rawA, err := av.RawJSON()
	if err != nil {
		t.Fatal(err)
	}
	minA, err := sj.MinifyString(rawA)
	if err != nil || string(minA) != `[1,2,{"k":"v"}]` {
		t.Fatalf("minified a=%q, %v", minA, err)
	}
}

var (
	_odRawBytesSink  []byte
	_odRawStringSink ondemand.RawString
	_odRawErrSink    error
)

func TestRawJSONAllocations(t *testing.T) {
	var p ondemand.Parser
	doc, err := p.Iterate([]byte(`{"obj":{"x":1},"arr":[1,2],"s":"text"}`))
	if err != nil {
		t.Fatal(err)
	}
	root := doc.Root()
	obj, err := root.Object()
	if err != nil {
		t.Fatal(err)
	}
	arrValue, err := root.AtPointer("/arr")
	if err != nil {
		t.Fatal(err)
	}
	arr, err := arrValue.Array()
	if err != nil {
		t.Fatal(err)
	}
	scalarValue, err := root.AtPointer("/s")
	if err != nil {
		t.Fatal(err)
	}
	tests := []struct {
		name string
		run  func()
	}{
		{"Value.RawJSON", func() {
			_odRawBytesSink, _odRawErrSink = root.RawJSON()
		}},
		{"Value.Raw", func() {
			_odRawStringSink, _odRawErrSink = scalarValue.Raw()
		}},
		{"Value.RawJSONToken", func() {
			_odRawBytesSink, _odRawErrSink = scalarValue.RawJSONToken()
		}},
		{"Object.RawJSON", func() {
			_odRawBytesSink, _odRawErrSink = obj.RawJSON()
		}},
		{"Object.MarshalJSON", func() {
			_odRawBytesSink, _odRawErrSink = obj.MarshalJSON()
		}},
		{"Array.RawJSON", func() {
			_odRawBytesSink, _odRawErrSink = arr.RawJSON()
		}},
		{"Array.MarshalJSON", func() {
			_odRawBytesSink, _odRawErrSink = arr.MarshalJSON()
		}},
		{"Document.RawJSON", func() {
			_odRawBytesSink, _odRawErrSink = doc.RawJSON()
		}},
		{"Document.MarshalJSON", func() {
			_odRawBytesSink, _odRawErrSink = doc.MarshalJSON()
		}},
		{"Document.RawJSONToken", func() {
			_odRawBytesSink, _odRawErrSink = doc.RawJSONToken()
		}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			allocs := testing.AllocsPerRun(100, tt.run)
			if allocs != 0 {
				t.Fatalf("%s allocations=%.2f, want 0", tt.name, allocs)
			}
			if _odRawErrSink != nil {
				t.Fatalf("%s error=%v", tt.name, _odRawErrSink)
			}
		})
	}
}
