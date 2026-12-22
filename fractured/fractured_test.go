package fractured_test

import (
	"strings"
	"testing"

	"github.com/sleepingeight/sj"
	"github.com/sleepingeight/sj/builder"
	"github.com/sleepingeight/sj/dom"
	"github.com/sleepingeight/sj/fractured"
	"github.com/sleepingeight/sj/ondemand"
)

func TestPublicJSONStringBasics(t *testing.T) {
	cases := []struct {
		input string
		want  string
	}{
		{`{"a":1}`, `{"a": 1}`},
		{`[1,2,3]`, `[1, 2, 3]`},
		{`[42]`, `[42]`},
		{`{"only_key": "only_value"}`, `{"only_key": "only_value"}`},
		{`[]`, `[]`},
		{`{}`, `{}`},
		{`{invalid`, `{invalid`},
		{`"plain"`, `"plain"`},
	}
	for _, tc := range cases {
		if got := fractured.JSONString(tc.input); got != tc.want {
			t.Errorf("JSONString(%q) = %q, want %q", tc.input, got, tc.want)
		}
		if got := fractured.FracturedJSONString(tc.input); got != tc.want {
			t.Errorf("FracturedJSONString(%q) = %q, want %q", tc.input, got, tc.want)
		}
	}

	input := `[{"x":0.5,"y":1},{"x":0.1,"y":2}]`
	opts := fractured.DefaultOptions()
	opts.EnableTableFormat = true
	opts.MaxTotalLineLength = 40
	want := "[\n" +
		"    {\"x\": 0.5, \"y\": 1},\n" +
		"    {\"x\": 0.1, \"y\": 2}\n" +
		"]"
	if got := fractured.JSONStringWithOptions(input, opts); got != want {
		t.Fatalf("JSONStringWithOptions table = %q, want %q", got, want)
	}

	oldOpts := fractured.DefaultFracturedOptions()
	oldOpts.EnableTableFormat = true
	oldOpts.MaxTotalLineLength = 40
	oldOpts.CommaPlacement = fractured.FracturedCommaBeforePaddingExceptNumbers
	oldOpts.NumberAlignment = fractured.FracturedNumberAlignLeft
	if got := fractured.FracturedJSONStringWithOptions(input, oldOpts); got != want {
		t.Fatalf("FracturedJSONStringWithOptions = %q, want %q", got, want)
	}

	deep := `{"level1":{"level2":{"level3":{"value":42}}}}`
	indent := fractured.DefaultOptions()
	indent.MaxInlineComplexity = 1
	indent.IndentSpaces = 2
	got := fractured.JSONStringWithOptions(deep, indent)
	if !strings.Contains(got, "\n  \"level1\"") {
		t.Fatalf("custom options output = %q", got)
	}
}

func TestPublicDOMFormatting(t *testing.T) {
	input := `{"a":[1,2.5,"x",true,null],"b":{"c":"é"}}`
	el, err := dom.Parse([]byte(input))
	if err != nil {
		t.Fatal(err)
	}
	want := fractured.JSONString(input)
	if got := fractured.FormatDOMElement(el, fractured.DefaultOptions()); got != want {
		t.Fatalf("FormatDOMElement = %q, want %q", got, want)
	}
	dv := fractured.DOMValue(el)
	if got := fractured.Format(dv, fractured.DefaultOptions()); got != want {
		t.Fatalf("Format(DOMValue) = %q, want %q", got, want)
	}
	dst := []byte("pre:")
	if got := fractured.AppendFormatDOMElement(
		dst,
		el,
		fractured.DefaultOptions(),
	); string(got) != "pre:"+want {
		t.Fatalf("AppendFormatDOMElement = %q", got)
	}
	if got := fractured.AppendFormat(
		dst,
		dv,
		fractured.DefaultOptions(),
	); string(got) != "pre:"+want {
		t.Fatalf("AppendFormat = %q", got)
	}

	// Big integers are preserved through the DOM adapter.
	var p dom.Parser
	p.NumberAsString = true
	big, err := p.ParseString(`[1,123456789012345678901234567890,-98765432109876543210]`)
	if err != nil {
		t.Fatal(err)
	}
	got := fractured.FormatDOMElement(big, fractured.DefaultOptions())
	const wantBig = `[1, 123456789012345678901234567890, -98765432109876543210]`
	if got != wantBig {
		t.Fatalf("bigint FormatDOMElement = %q, want %q", got, wantBig)
	}
}

func TestPublicToStringAndBuilderIntegration(t *testing.T) {
	type pair struct {
		A int    `json:"a"`
		B string `json:"b"`
	}
	if got, err := fractured.ToJSONString(map[string]any{"a": 1}); err != nil ||
		got != `{"a": 1}` {
		t.Fatalf("ToJSONString(map) = %q, %v", got, err)
	}
	if got, err := fractured.ToFracturedJSONString(pair{A: 2, B: "x"}); err != nil ||
		got != `{"a": 2, "b": "x"}` {
		t.Fatalf("ToFracturedJSONString(pair) = %q, %v", got, err)
	}
	opts := fractured.FracturedOptions{
		MaxTotalLineLength:        120,
		MaxInlineComplexity:       0,
		MaxCompactArrayComplexity: 2,
		IndentSpaces:              2,
		AlwaysExpandDepth:         -1,
		EnableTableFormat:         true,
		MaxTableRowComplexity:     2,
		EnableCompactMultiline:    true,
		MinCompactArrayRowItems:   3,
		NestedBracketPadding:      true,
		ColonPadding:              true,
		CommaPadding:              true,
	}
	if got, err := fractured.ToFracturedJSONStringWithOptions(
		[]int{1, 2},
		opts,
	); err != nil || got != "[\n  1,\n  2\n]" {
		t.Fatalf("ToFracturedJSONStringWithOptions = %q, %v", got, err)
	}

	// Raw builder hooks flow through marshalling.
	type rawHolder struct {
		Raw builder.RawMessage `json:"raw"`
	}
	if got, err := fractured.ToJSONString(rawHolder{
		Raw: builder.RawMessage([]byte(`{"x":[1,2]}`)),
	}); err != nil || !strings.Contains(got, `"raw"`) || !strings.Contains(got, `[1, 2]`) {
		t.Fatalf("ToJSONString(raw) = %q, %v", got, err)
	}

	// DOM and On-Demand values are accepted through builder.Marshal hooks.
	domEl, err := dom.Parse([]byte(`{"a":[1,2]}`))
	if err != nil {
		t.Fatal(err)
	}
	if got, err := fractured.ToJSONString(domEl); err != nil || got != `{ "a": [1, 2] }` {
		t.Fatalf("ToJSONString(dom.Element) = %q, %v", got, err)
	}
	var p ondemand.Parser
	doc, err := p.Iterate([]byte(`{"b":[3,4]}`))
	if err != nil {
		t.Fatal(err)
	}
	if got, err := fractured.ToJSONString(doc.Root()); err != nil ||
		got != `{ "b": [3, 4] }` {
		t.Fatalf("ToJSONString(ondemand.Value) = %q, %v", got, err)
	}
	if got, err := fractured.ToJSONString(doc); err != nil || got != `{ "b": [3, 4] }` {
		t.Fatalf("ToJSONString(*ondemand.Document) = %q, %v", got, err)
	}

	if _, err := fractured.ToJSONString(make(chan int)); sj.CodeOf(err) != sj.CodeIncorrectType {
		t.Fatalf("ToJSONString(chan) error = %v", err)
	}
	var zero dom.Element
	if _, err := fractured.ToJSONString(zero); sj.CodeOf(err) != sj.CodeTape {
		t.Fatalf("ToJSONString(zero dom.Element) error = %v", err)
	}
}

func TestPublicDOMValueSurvivesParserReuse(t *testing.T) {
	var p dom.Parser
	p.Allocate(4096, 0)
	el, err := p.ParseString(`{"original_key_name":"first"}`)
	if err != nil {
		t.Fatal(err)
	}
	dv := fractured.DOMValue(el)
	before := fractured.Format(dv, fractured.DefaultOptions())
	if before != `{"original_key_name": "first"}` {
		t.Fatalf("before parser reuse = %q", before)
	}
	if _, err := p.ParseString(`{"ZZZZZZZZZZZZZZZZZ":"second"}`); err != nil {
		t.Fatal(err)
	}
	after := fractured.Format(dv, fractured.DefaultOptions())
	if after != before {
		t.Fatalf("DOMValue changed after parser reuse: %q, want %q", after, before)
	}
}
