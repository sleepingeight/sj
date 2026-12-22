package dom_test

import (
	"testing"

	"github.com/sleepingeight/sj"
	"github.com/sleepingeight/sj/dom"
)

// This file mirrors tests/dom/dense_escape_tests.cpp: escapes clustered in
// one string-parser block, at every offset, with backslash runs and \u
// escapes. The DOM half is ported; the On-Demand half lives in the ondemand
// package tests.

type denseEscapePiece struct {
	json string
	text string
}

var denseEscapePieces = []denseEscapePiece{
	{`\"`, `"`},
	{`\\`, `\`},
	{`\/`, `/`},
	{`\b`, "\b"},
	{`\f`, "\f"},
	{`\n`, "\n"},
	{`\r`, "\r"},
	{`\t`, "\t"},
	{`\u0041`, "A"},
	{`\u00e9`, "\xc3\xa9"},
	{`\ud83d\ude00`, "\xf0\x9f\x98\x80"},
	{`\\\\\\`, `\\\`},
	{`\\\"`, `\"`},
	{`y`, `y`},
	{"\xc3\xa9", "\xc3\xa9"},
}

// denseRandomString builds a JSON string body (without quotes) and the text
// it encodes, exactly like random_string in the C++ test.
func denseRandomString(gen *mt19937, json, text *string) {
	*json = ""
	for i := int(gen.next() % 70); i > 0; i-- {
		*json += "x"
	}
	*text = *json
	count := 1 + gen.next()%40
	for range count {
		p := denseEscapePieces[gen.next()%uint32(len(denseEscapePieces))]
		*json += p.json
		*text += p.text
	}
}

func TestDOMEscapeDenseStringsParity(t *testing.T) {
	gen := newMT19937(1234)
	var p dom.Parser
	for i := range 20000 {
		var jsonBody, text string
		denseRandomString(gen, &jsonBody, &text)
		doc := `["` + jsonBody + `",{"` + jsonBody + `":"` + jsonBody + `"}]`
		root, err := p.Parse([]byte(doc))
		if err != nil {
			t.Fatalf("iteration %d: parse error %v", i, err)
		}
		first, err := root.At(0)
		if err != nil {
			t.Fatalf("iteration %d: At(0): %v", i, err)
		}
		got, err := first.String()
		if err != nil || got != text {
			t.Fatalf("iteration %d: string = %q, %v; want %q", i, got, err, text)
		}
		second, err := root.At(1)
		if err != nil {
			t.Fatalf("iteration %d: At(1): %v", i, err)
		}
		object, err := second.Object()
		if err != nil {
			t.Fatalf("iteration %d: Object: %v", i, err)
		}
		members := 0
		object.Range(func(key string, value dom.Element) bool {
			members++
			if key != text {
				t.Fatalf("iteration %d: key = %q, want %q", i, key, text)
			}
			got, err := value.String()
			if err != nil || got != text {
				t.Fatalf("iteration %d: object value = %q, %v; want %q", i, got, err, text)
			}
			return true
		})
		if members != 1 {
			t.Fatalf("iteration %d: object has %d members, want 1", i, members)
		}
		// An invalid escape after the valid ones.
		if _, err := p.Parse([]byte(`["` + jsonBody + `\q"]`)); sj.CodeOf(err) != sj.CodeString {
			t.Fatalf("iteration %d: bad escape error = %v, want string error", i, err)
		}
	}
}
