package dom_test

import (
	"errors"
	"os"
	"strings"
	"testing"

	"github.com/sleepingeight/sj"
	"github.com/sleepingeight/sj/dom"
)

var parserElementSink dom.Element

func errorIs(err error, code sj.Code, offset int64) bool {
	if err == nil || sj.CodeOf(err) != code {
		return false
	}
	e, ok := errors.AsType[*sj.Error](err)
	return ok && e.Offset == offset
}

type parseOutcome struct {
	raw  string
	code sj.Code
	off  int64
}

func outcomeFromParse(t *testing.T, fn func() (dom.Element, error)) parseOutcome {
	t.Helper()
	el, err := fn()
	if err == nil {
		out, merr := el.MarshalJSON()
		if merr != nil {
			t.Fatalf("marshal parsed element: %v", merr)
		}
		return parseOutcome{raw: string(out)}
	}
	if sj.CodeOf(err) == sj.CodeOK {
		t.Fatalf("error %v has no parser code", err)
	}
	e, ok := errors.AsType[*sj.Error](err)
	if !ok {
		t.Fatalf("error type = %T, want *sj.Error", err)
	}
	return parseOutcome{code: sj.CodeOf(err), off: e.Offset}
}

func TestParserEntryPoints(t *testing.T) {
	tests := []struct {
		name string
		in   string
		want parseOutcome
	}{
		{name: "null", in: `null`, want: parseOutcome{raw: `null`}},
		{name: "true", in: `true`, want: parseOutcome{raw: `true`}},
		{name: "false", in: `false`, want: parseOutcome{raw: `false`}},
		{name: "zero", in: `0`, want: parseOutcome{raw: `0`}},
		{name: "negative zero", in: `-0`, want: parseOutcome{raw: `0`}},
		{name: "negative", in: `-42`, want: parseOutcome{raw: `-42`}},
		{name: "float", in: `1.5`, want: parseOutcome{raw: `1.5`}},
		{name: "negative zero float", in: `-0.0`, want: parseOutcome{raw: `-0`}},
		{
			name: "uint max",
			in:   `18446744073709551615`,
			want: parseOutcome{raw: `18446744073709551615`},
		},
		{name: "plain string", in: `"plain"`, want: parseOutcome{raw: `"plain"`}},
		{name: "escaped string", in: `"a\nb\u00e9"`, want: parseOutcome{raw: `"a\nbé"`}},
		{name: "empty object", in: `{}`, want: parseOutcome{raw: `{}`}},
		{name: "empty array", in: `[]`, want: parseOutcome{raw: `[]`}},
		{
			name: "tiny array",
			in:   `[true,false,null,1]`,
			want: parseOutcome{raw: `[true,false,null,1]`},
		},
		{
			name: "tiny object",
			in:   `{"a":1,"b":[2,3]}`,
			want: parseOutcome{raw: `{"a":1,"b":[2,3]}`},
		},
		{
			name: "spaced tiny",
			in:   "  { \"a\" : [ 1 , 2 ] }  ",
			want: parseOutcome{raw: `{"a":[1,2]}`},
		},
		{
			name: "long document",
			in:   `{"items":[` + strings.Repeat(`{"x":1},`, 30) + `{"x":2}]}`,
			want: parseOutcome{
				raw: `{"items":[` + strings.Repeat(`{"x":1},`, 30) + `{"x":2}]}`,
			},
		},
		{name: "bom object", in: "\ufeff{\"a\":1}", want: parseOutcome{raw: `{"a":1}`}},
		{name: "bom scalar", in: "\ufeff \n 7 ", want: parseOutcome{raw: `7`}},
		{name: "empty", in: ``, want: parseOutcome{code: sj.CodeEmpty, off: 0}},
		{name: "spaces", in: `   `, want: parseOutcome{code: sj.CodeEmpty, off: 3}},
		{
			name: "unclosed object",
			in:   `{"a":`,
			want: parseOutcome{code: sj.CodeIncompleteArrayOrObject, off: 5},
		},
		{name: "bad array", in: `[1,]`, want: parseOutcome{code: sj.CodeTape, off: 3}},
		{name: "bad object", in: `{"a":}`, want: parseOutcome{code: sj.CodeTape, off: 5}},
		{name: "bad atom", in: `tru`, want: parseOutcome{code: sj.CodeTAtom, off: 0}},
		{name: "bad number", in: `1e+`, want: parseOutcome{code: sj.CodeNumber, off: 0}},
		{
			name: "unclosed string",
			in:   `"abc`,
			want: parseOutcome{code: sj.CodeUnclosedString, off: 4},
		},
		{
			name: "trailing content",
			in:   `{} []`,
			want: parseOutcome{code: sj.CodeTrailingContent, off: 3},
		},
		{name: "invalid utf8", in: "\"\xff\"", want: parseOutcome{code: sj.CodeUTF8, off: -1}},
		{
			name: "bigint",
			in:   `18446744073709551616`,
			want: parseOutcome{code: sj.CodeBigint, off: 0},
		},
		{name: "atom followed by unclosed quote", in: `tru"`,
			want: parseOutcome{code: sj.CodeUnclosedString, off: 4}},
		{name: "number followed by unclosed quote", in: `80e"4860`,
			want: parseOutcome{code: sj.CodeUnclosedString, off: 8}},
		{name: "atom followed by newline in quote", in: "n3\"\n",
			want: parseOutcome{code: sj.CodeUnescapedChars, off: 3}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			var p1, p2, p3, p4, p5 dom.Parser
			got := outcomeFromParse(t, func() (dom.Element, error) {
				return p1.Parse([]byte(tt.in))
			})
			if got != tt.want {
				t.Fatalf("Parse outcome = %+v, want %+v", got, tt.want)
			}
			checks := []struct {
				name string
				got  parseOutcome
			}{
				{"ParseUnpadded", outcomeFromParse(t, func() (dom.Element, error) {
					return p2.ParseUnpadded([]byte(tt.in))
				})},
				{"ParseString", outcomeFromParse(t, func() (dom.Element, error) {
					return p3.ParseString(tt.in)
				})},
				{"ParsePadded", outcomeFromParse(t, func() (dom.Element, error) {
					return p4.ParsePadded(sj.Pad(tt.in))
				})},
				{"ParseView", outcomeFromParse(t, func() (dom.Element, error) {
					return p5.ParseView(sj.NewPaddedViewString(tt.in))
				})},
			}
			for _, c := range checks {
				if c.got != tt.want {
					t.Fatalf("%s outcome = %+v, want %+v", c.name, c.got, tt.want)
				}
			}
		})
	}

	top, err := dom.Parse([]byte(`{"x":1}`))
	if err != nil {
		t.Fatal(err)
	}
	if got, _ := top.MarshalJSON(); string(got) != `{"x":1}` {
		t.Fatalf("top-level Parse = %s", got)
	}
	top, err = dom.ParseString(`[1,2]`)
	if err != nil {
		t.Fatal(err)
	}
	if got, _ := top.MarshalJSON(); string(got) != `[1,2]` {
		t.Fatalf("top-level ParseString = %s", got)
	}
}

func TestParserLoneScalarParity(t *testing.T) {
	cases := []struct {
		in   string
		code sj.Code
		off  int64
	}{
		{`tru`, sj.CodeTAtom, 0},
		{`truex`, sj.CodeTAtom, 0},
		{`truex `, sj.CodeTAtom, 0},
		{`falsex`, sj.CodeFAtom, 0},
		{`nul`, sj.CodeNAtom, 0},
		{`nullx`, sj.CodeNAtom, 0},
		{`01`, sj.CodeNumber, 0},
		{`1a`, sj.CodeNumber, 0},
		{`1e`, sj.CodeNumber, 0},
		{`1e+`, sj.CodeNumber, 0},
		{`1.`, sj.CodeNumber, 0},
		{`-`, sj.CodeNumber, 0},
		{`--1`, sj.CodeNumber, 0},
		{` 01`, sj.CodeNumber, 1},
		{`  tru`, sj.CodeTAtom, 2},
		{`+`, sj.CodeTape, 0},
		{`.5`, sj.CodeTape, 0},
		{`123{}`, sj.CodeTrailingContent, 3},
		{` 123{}`, sj.CodeTrailingContent, 4},
		{`123 456`, sj.CodeTrailingContent, 4},
		{`true{}`, sj.CodeTrailingContent, 4},
		{`true,`, sj.CodeTrailingContent, 4},
		{"true\xff", sj.CodeUTF8, -1},
		{"1\xff", sj.CodeUTF8, -1},
		{"\x01", sj.CodeTape, 0},
		{"1\x01", sj.CodeTape, 1},
		{`true`, sj.CodeOK, 0},
		{`  -123.5e2  `, sj.CodeOK, 0},
	}
	for _, tc := range cases {
		var p dom.Parser
		_, err := p.Parse([]byte(tc.in))
		if tc.code == sj.CodeOK {
			if err != nil {
				t.Errorf("Parse(%q) error = %v", tc.in, err)
			}
			continue
		}
		if !errorIs(err, tc.code, tc.off) {
			t.Errorf("Parse(%q) error = %v, want code %v at %d", tc.in, err, tc.code, tc.off)
		}
	}
}

func TestParserNumberAsStringAndDepthOptions(t *testing.T) {
	var p dom.Parser
	if _, err := p.Parse([]byte(`18446744073709551616`)); !errorIs(
		err, sj.CodeBigint, 0,
	) {
		t.Fatalf("default bigint error = %v", err)
	}
	p.NumberAsString = true
	el, err := p.Parse([]byte(`18446744073709551616`))
	if err != nil {
		t.Fatal(err)
	}
	if !el.IsBigInt() {
		t.Fatal("NumberAsString did not produce bigint")
	}
	if got, _ := el.BigInt(); got != "18446744073709551616" {
		t.Fatalf("BigInt = %q", got)
	}

	p.NumberAsString = false
	p.MaxDepth = 2
	if _, err := p.Parse([]byte(`[[[1]]]`)); !errorIs(err, sj.CodeDepth, 2) {
		t.Fatalf("MaxDepth2 nested error = %v", err)
	}
	if _, err := p.Parse([]byte(`[[1]]`)); err != nil {
		t.Fatalf("MaxDepth2 accepted input: %v", err)
	}
	p.MaxDepth = 0
	if p.MaxNestingDepth() != 1024 {
		t.Fatalf("default nesting depth = %d", p.MaxNestingDepth())
	}
	p.MaxDepth = -1
	if p.MaxNestingDepth() != 1024 {
		t.Fatalf("nonpositive nesting depth = %d", p.MaxNestingDepth())
	}
}

func TestParserCapacityAndLimits(t *testing.T) {
	var p dom.Parser
	if p.Capacity() != 0 || p.MaxNestingDepth() != 1024 || p.MaxCapacity() < 65 {
		t.Fatal("invalid zero-value parser state")
	}
	if _, err := p.ParsePadded([]byte("{}")); !errorIs(
		err, sj.CodeInsufficientPadding, -1,
	) {
		t.Fatalf("short ParsePadded error = %v", err)
	}
	if p.Capacity() != 0 {
		t.Fatalf("capacity changed on padding error: %d", p.Capacity())
	}
	if _, err := p.ParsePadded(sj.Pad("{}")); err != nil {
		t.Fatal(err)
	}
	if p.Capacity() != 32 {
		t.Fatalf("capacity after small parse = %d, want 32", p.Capacity())
	}
	if _, err := p.ParsePadded(sj.Pad("\ufeff" + strings.Repeat(" ", 126) + "{}")); err != nil {
		t.Fatal(err)
	}
	if p.Capacity() != 131 {
		t.Fatalf("BOM capacity = %d, want 131", p.Capacity())
	}
	p.Allocate(256, 16)
	if p.Capacity() != 256 || p.MaxNestingDepth() != 16 {
		t.Fatalf("Allocate = (%d, %d)", p.Capacity(), p.MaxNestingDepth())
	}
	if _, err := p.ParsePadded(sj.Pad(strings.Repeat(" ", 511) + `"`)); !errorIs(
		err, sj.CodeUnclosedString, 512,
	) {
		t.Fatalf("unclosed input error = %v", err)
	}
	if p.Capacity() != 512 {
		t.Fatalf("capacity after 512 parse = %d", p.Capacity())
	}
	p.Allocate(64, 8)
	if p.Capacity() != 512 || p.MaxNestingDepth() != 8 {
		t.Fatalf("Allocate shrank state: (%d, %d)", p.Capacity(), p.MaxNestingDepth())
	}
	p.MaxDepth = 0
	if p.MaxNestingDepth() != 1024 {
		t.Fatalf("reset effective depth = %d", p.MaxNestingDepth())
	}

	doc := func(n int) string { return `"` + strings.Repeat("a", n-2) + `"` }
	var q dom.Parser
	q.SetMaxCapacity(1)
	if q.MaxCapacity() != 32 {
		t.Fatalf("clamped max capacity = %d", q.MaxCapacity())
	}
	if _, err := q.Parse([]byte(doc(33))); !errorIs(err, sj.CodeCapacity, -1) {
		t.Fatalf("33-byte input error = %v", err)
	}
	if q.Capacity() != 0 {
		t.Fatalf("capacity after failed parse = %d", q.Capacity())
	}
	if _, err := q.Parse([]byte(doc(32))); err != nil || q.Capacity() != 32 {
		t.Fatalf("32-byte input = cap %d err %v", q.Capacity(), err)
	}
	q.SetMaxCapacity(64)
	if _, err := q.Parse([]byte(doc(64))); err != nil || q.Capacity() != 64 {
		t.Fatalf("64-byte input = cap %d err %v", q.Capacity(), err)
	}
	if _, err := q.Parse([]byte(doc(65))); !errorIs(err, sj.CodeCapacity, -1) {
		t.Fatalf("65-byte input error = %v", err)
	}
	q.SetMaxCapacity(32)
	if _, err := q.Parse([]byte(doc(64))); err != nil || q.Capacity() != 64 {
		t.Fatalf("lowering limit shrank capacity: cap %d err %v", q.Capacity(), err)
	}
	if _, err := q.Parse([]byte(doc(65))); !errorIs(err, sj.CodeCapacity, -1) {
		t.Fatalf("65-byte input after lowering = %v", err)
	}
	q.Allocate(100, 0)
	if q.Capacity() != 100 {
		t.Fatalf("Allocate above max capacity = %d", q.Capacity())
	}

	entryChecks := []struct {
		name string
		run  func(*dom.Parser) (dom.Element, error)
	}{
		{name: "Parse", run: func(x *dom.Parser) (dom.Element, error) {
			return x.Parse([]byte(doc(33)))
		}},
		{name: "ParseUnpadded", run: func(x *dom.Parser) (dom.Element, error) {
			return x.ParseUnpadded([]byte(doc(33)))
		}},
		{name: "ParseString", run: func(x *dom.Parser) (dom.Element, error) {
			return x.ParseString(doc(33))
		}},
		{name: "ParsePadded", run: func(x *dom.Parser) (dom.Element, error) {
			return x.ParsePadded(sj.Pad(doc(33)))
		}},
		{name: "ParseView", run: func(x *dom.Parser) (dom.Element, error) {
			return x.ParseView(sj.NewPaddedViewString(doc(33)))
		}},
	}
	for _, tc := range entryChecks {
		t.Run("entry capacity "+tc.name, func(t *testing.T) {
			var x dom.Parser
			x.SetMaxCapacity(32)
			if _, err := tc.run(&x); !errorIs(err, sj.CodeCapacity, -1) {
				t.Fatalf("%s error = %v, want capacity", tc.name, err)
			}
		})
	}
}

func TestParserViewAndPaddedEntryPoints(t *testing.T) {
	var p dom.Parser
	if _, err := p.ParseView(sj.NewPaddedView([]byte(`{"a":1}`), len(`{"a":1}`))); !errorIs(
		err, sj.CodeInsufficientPadding, -1,
	) {
		t.Fatalf("unpadded ParseView error = %v", err)
	}
	text := `{"a":1}` + strings.Repeat(" ", 64)
	v := sj.NewPaddedView([]byte(text), len(text))
	el, err := p.ParseView(v)
	if err != nil {
		t.Fatalf("trailing whitespace view error: %v", err)
	}
	if got, _ := el.MarshalJSON(); string(got) != `{"a":1}` {
		t.Fatalf("view parse = %s", got)
	}
	padded := sj.Pad(`[1,2]`)
	el, err = p.ParsePadded(padded)
	if err != nil {
		t.Fatalf("ParsePadded error: %v", err)
	}
	if got, _ := el.MarshalJSON(); string(got) != `[1,2]` {
		t.Fatalf("ParsePadded = %s", got)
	}
}

func TestParserReuseAndInvalidation(t *testing.T) {
	var p dom.Parser
	el, err := p.Parse([]byte(`[1,2,3]`))
	if err != nil {
		t.Fatal(err)
	}
	if got, _ := el.MarshalJSON(); string(got) != `[1,2,3]` {
		t.Fatal("initial parse wrong")
	}
	if _, err := p.Parse([]byte(`[9,`)); !errorIs(
		err, sj.CodeIncompleteArrayOrObject, 3,
	) {
		t.Fatalf("malformed parse error = %v", err)
	}
	el, err = p.Parse([]byte(`{"ok":true}`))
	if err != nil {
		t.Fatal(err)
	}
	if got, _ := el.MarshalJSON(); string(got) != `{"ok":true}` {
		t.Fatal("parse after failure wrong")
	}
}

func TestParserReusedAllocations(t *testing.T) {
	var p dom.Parser
	scalar := []byte("12345")
	if _, err := p.ParseUnpadded(scalar); err != nil {
		t.Fatal(err)
	}
	if allocs := testing.AllocsPerRun(100, func() {
		el, err := p.ParseUnpadded(scalar)
		if err != nil {
			t.Fatal(err)
		}
		parserElementSink = el
	}); allocs != 0 {
		t.Fatalf("reused scalar Parse allocations = %.2f, want 0", allocs)
	}
	tiny := []byte(`{"a":1,"b":[2,3]}`)
	if _, err := p.ParseUnpadded(tiny); err != nil {
		t.Fatal(err)
	}
	if allocs := testing.AllocsPerRun(100, func() {
		el, err := p.ParseUnpadded(tiny)
		if err != nil {
			t.Fatal(err)
		}
		parserElementSink = el
	}); allocs != 0 {
		t.Fatalf("reused tiny Parse allocations = %.2f, want 0", allocs)
	}
}

func documentHasRoot(doc *dom.Document) bool {
	_, err := doc.Root().MarshalJSON()
	return err == nil
}

func TestDocumentStorageAndEntryPoints(t *testing.T) {
	var p dom.Parser
	var doc dom.Document
	if doc.Capacity() != 0 || documentHasRoot(&doc) {
		t.Fatal("fresh Document is not empty")
	}
	el, err := p.ParseIntoDocument(&doc, []byte(`{"a":[1,2],"b":"x"}`))
	if err != nil {
		t.Fatal(err)
	}
	if got, _ := el.MarshalJSON(); string(got) != `{"a":[1,2],"b":"x"}` {
		t.Fatalf("ParseIntoDocument = %s", got)
	}
	if !documentHasRoot(&doc) {
		t.Fatal("Document Root empty after parse")
	}
	if doc.Capacity() < len(`{"a":[1,2],"b":"x"}`) {
		t.Fatalf("Document capacity = %d", doc.Capacity())
	}
	if _, err := p.ParseIntoDocument(&doc, []byte(`{"a":}`)); err == nil {
		t.Fatal("malformed document parse succeeded")
	}
	if documentHasRoot(&doc) {
		t.Fatal("failed document parse left a root")
	}
	if _, err := p.ParseIntoDocumentUnpadded(&doc, []byte(`[1,2]`)); err != nil {
		t.Fatal(err)
	}
	var doc2 dom.Document
	el2, err := p.ParseIntoDocument(&doc2, []byte(`{"b":2}`))
	if err != nil {
		t.Fatal(err)
	}
	if got, _ := el2.MarshalJSON(); string(got) != `{"b":2}` {
		t.Fatal("second document parse wrong")
	}
	if got, _ := doc.Root().MarshalJSON(); string(got) != `[1,2]` {
		t.Fatal("first document was disturbed by second parse")
	}
	if err := doc.Allocate(100); err != nil || doc.Capacity() != 100 {
		t.Fatalf("Allocate(100) = %d, %v", doc.Capacity(), err)
	}
	if documentHasRoot(&doc) {
		t.Fatal("Allocate left a root")
	}
	if err := doc.Allocate(-1); !errorIs(err, sj.CodeCapacity, -1) {
		t.Fatalf("Allocate(-1) error = %v", err)
	}
	if err := doc.Allocate(int(^uint(0) >> 1)); !errorIs(err, sj.CodeCapacity, -1) {
		t.Fatalf("Allocate(huge) error = %v", err)
	}
	if doc.Capacity() != 100 {
		t.Fatalf("failed Allocate changed capacity: %d", doc.Capacity())
	}
	if err := doc.Allocate(0); err != nil || doc.Capacity() != 0 {
		t.Fatalf("Allocate(0) = %d, %v", doc.Capacity(), err)
	}
	if err := doc.Allocate(16); err != nil {
		t.Fatal(err)
	}
	el, err = p.ParseIntoDocument(&doc, []byte(`{"longer":true}`))
	if err != nil {
		t.Fatal(err)
	}
	if got, _ := el.MarshalJSON(); string(got) != `{"longer":true}` {
		t.Fatal("parse after Allocate(16) wrong")
	}
	if doc.Capacity() != 32 {
		t.Fatalf("Allocate(16) parse capacity = %d, want 32", doc.Capacity())
	}
	if doc, err := p.ParseIntoDocument(nil, []byte(`42`)); err != nil {
		t.Fatal(err)
	} else if n, _ := doc.Int64(); n != 42 {
		t.Fatalf("nil document parse = %d", n)
	}

	var mp dom.Parser
	mp.NumberAsString = true
	big, err := mp.ParseIntoDocument(&doc, []byte(`18446744073709551616`))
	if err != nil {
		t.Fatal(err)
	}
	if got, _ := big.BigInt(); got != "18446744073709551616" {
		t.Fatalf("document bigint = %q", got)
	}
	bomEl, err := p.ParseIntoDocument(&doc, []byte("\ufeff{\"a\":1}"))
	if err != nil {
		t.Fatal(err)
	}
	if got, _ := bomEl.MarshalJSON(); string(got) != `{"a":1}` {
		t.Fatal("document BOM parse wrong")
	}

	input := []byte(`{"s":"orig"}`)
	el, err = p.ParseIntoDocument(&doc, input)
	if err != nil {
		t.Fatal(err)
	}
	input[6] = 'X'
	if got, _ := el.MarshalJSON(); string(got) != `{"s":"orig"}` {
		t.Fatal("input mutation changed parsed document")
	}

	path := t.TempDir() + "/doc.json"
	if err := os.WriteFile(path, []byte(`{"f":[1,2]}`), 0o600); err != nil {
		t.Fatal(err)
	}
	if el, err := p.Load(path); err != nil {
		t.Fatal(err)
	} else if got, _ := el.MarshalJSON(); string(got) != `{"f":[1,2]}` {
		t.Fatalf("Load = %s", got)
	}
	if el, err := p.LoadIntoDocument(&doc, path); err != nil {
		t.Fatal(err)
	} else if got, _ := el.MarshalJSON(); string(got) != `{"f":[1,2]}` {
		t.Fatalf("LoadIntoDocument = %s", got)
	}
	if _, err := p.LoadIntoDocument(&doc, path+".missing"); err == nil {
		t.Fatal("LoadIntoDocument missing file succeeded")
	}
	if !documentHasRoot(&doc) {
		t.Fatal("I/O failure did not preserve prior document")
	}

	var many dom.Parser
	if _, err := many.ParseIntoDocument(&doc, []byte(`{"x":1}`)); err != nil {
		t.Fatal(err)
	}
	many.SetMaxCapacity(32)
	if _, err := many.ParseIntoDocument(
		&doc,
		[]byte(`{"x":"`+strings.Repeat("a", 40)+`"}`),
	); !errorIs(err, sj.CodeCapacity, -1) {
		t.Fatalf("document capacity error = %v", err)
	}
	if !documentHasRoot(&doc) {
		t.Fatal("capacity failure did not preserve prior document")
	}
}
