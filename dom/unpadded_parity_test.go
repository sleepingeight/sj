package dom_test

import (
	"bytes"
	"strconv"
	"strings"
	"testing"

	"github.com/sleepingeight/sj"
	"github.com/sleepingeight/sj/dom"
)

// This file mirrors tests/dom/unpadded_tests.cpp. Every document is parsed from
// an exact-size buffer so an out-of-bounds read would panic or corrupt the
// result, and both parses must agree on the error and the serialized output.

func checkUnpaddedMatches(t *testing.T, json string) {
	t.Helper()
	var paddedParser, unpaddedParser dom.Parser
	paddedEl, paddedErr := paddedParser.Parse([]byte(json))
	exact := make([]byte, len(json))
	copy(exact, json)
	unpaddedEl, unpaddedErr := unpaddedParser.ParseUnpadded(exact)

	if sj.CodeOf(paddedErr) != sj.CodeOf(unpaddedErr) {
		t.Fatalf("mismatched error codes for %q: padded=%v unpadded=%v",
			json, paddedErr, unpaddedErr)
	}
	if paddedErr != nil {
		return
	}
	paddedText, err := paddedEl.MarshalJSON()
	if err != nil {
		t.Fatalf("padded MarshalJSON(%q): %v", json, err)
	}
	unpaddedText, err := unpaddedEl.MarshalJSON()
	if err != nil {
		t.Fatalf("unpadded MarshalJSON(%q): %v", json, err)
	}
	if !bytes.Equal(paddedText, unpaddedText) {
		t.Fatalf("mismatched output for %q: padded=%s unpadded=%s",
			json, paddedText, unpaddedText)
	}
}

func TestDOMUnpaddedNumbersParity(t *testing.T) {
	nums := []string{
		"0", "-0", "1", "-1", "123", "-123", "3.14", "-3.14", "1e10", "1E10",
		"1e-10", "1.5e+3", "0.0", "0.1", "3.141592653589793",
		"123456789012345678", "9223372036854775807", "-9223372036854775808",
		"18446744073709551615", "1.7976931348623157e308", "100000000000000000000",
	}
	for _, n := range nums {
		for _, doc := range []string{
			n, // root, exercises the space-padded copy path
			"[" + n + "]",
			`{"k":` + n + `}`,
			"[" + n + ",1]",
			"[1," + n + "]",
		} {
			checkUnpaddedMatches(t, doc)
		}
	}
}

func TestDOMUnpaddedNumberAtEndSweepParity(t *testing.T) {
	for frac := 1; frac <= 3*sj.Padding+5; frac++ {
		num := "0." + strings.Repeat("9", frac)
		checkUnpaddedMatches(t, num)
		checkUnpaddedMatches(t, "["+num+"]")
		checkUnpaddedMatches(t, `{"k":`+num+`}`)
		// A long float preceded by filler starts far from the end but its
		// digits still reach the final bytes.
		checkUnpaddedMatches(t, "[123456789,"+num+"]")
		checkUnpaddedMatches(t, "[1,"+strings.Repeat("7", frac)+"]")
	}
}

func TestDOMUnpaddedMalformedAtomsAtEndParity(t *testing.T) {
	toks := []string{
		"n", "nu", "nul", "nulx", "nall", "t", "tr", "tru", "trux", "ture",
		"f", "fa", "fal", "fals", "falx", "fale", "true", "false", "null",
	}
	for _, tok := range toks {
		checkUnpaddedMatches(t, tok)
		checkUnpaddedMatches(t, "["+tok+"]")
		checkUnpaddedMatches(t, `{"k":`+tok+`}`)
		checkUnpaddedMatches(t, "["+tok+",1]")
		checkUnpaddedMatches(t, "["+strings.Repeat(" ", sj.Padding)+tok+"]")
	}
}

// unpaddedRNG is the xorshift64 generator from the C++ test, so failures are
// reproducible from the same seed.
type unpaddedRNG struct {
	s uint64
}

func newUnpaddedRNG(seed uint64) *unpaddedRNG {
	if seed == 0 {
		seed = 0x9e3779b97f4a7c15
	}
	return &unpaddedRNG{s: seed}
}

func (r *unpaddedRNG) next() uint64 {
	r.s ^= r.s << 13
	r.s ^= r.s >> 7
	r.s ^= r.s << 17
	return r.s
}

func (r *unpaddedRNG) below(n uint32) uint32 {
	return uint32(r.next() % uint64(n))
}

func genUnpaddedString(r *unpaddedRNG, out *strings.Builder) {
	out.WriteByte('"')
	n := r.below(24)
	for range n {
		switch r.below(9) {
		case 0:
			out.WriteString(`\n`)
		case 1:
			out.WriteString(`\t`)
		case 2:
			out.WriteString(`\"`)
		case 3:
			out.WriteString(`\\`)
		case 4:
			out.WriteString(`\/`)
		case 5:
			out.WriteString(`\u00e9`)
		case 6:
			out.WriteString("\xC3\xA9")
		case 7:
			out.WriteString("\xF0\x9F\x98\x80")
		default:
			out.WriteByte(byte('a' + r.below(26)))
		}
	}
	out.WriteByte('"')
}

func genUnpaddedNumber(r *unpaddedRNG, out *strings.Builder) {
	switch r.below(6) {
	case 0:
		out.WriteString(strconv.FormatUint(uint64(r.below(1000000)), 10))
	case 1:
		out.WriteByte('-')
		out.WriteString(strconv.FormatUint(uint64(r.below(1000000)), 10))
	case 2:
		out.WriteString(strconv.FormatUint(uint64(r.below(1000)), 10))
		out.WriteByte('.')
		out.WriteString(strconv.FormatUint(uint64(r.below(1000)), 10))
	case 3:
		out.WriteString(strconv.FormatUint(uint64(r.below(100)), 10))
		out.WriteByte('e')
		out.WriteString(strconv.FormatInt(int64(r.below(20))-10, 10))
	case 4:
		out.WriteByte('0')
	default:
		out.WriteString(strconv.FormatUint(r.next(), 10))
	}
}

func genUnpaddedValue(r *unpaddedRNG, out *strings.Builder, depth int) {
	var choice uint32
	if depth <= 0 {
		choice = 3 + r.below(4)
	} else {
		choice = r.below(7)
	}
	switch choice {
	case 0:
		out.WriteByte('{')
		n := r.below(5)
		for i := range n {
			if i > 0 {
				out.WriteByte(',')
			}
			genUnpaddedString(r, out)
			out.WriteByte(':')
			genUnpaddedValue(r, out, depth-1)
		}
		out.WriteByte('}')
	case 1:
		out.WriteByte('[')
		n := r.below(6)
		for i := range n {
			if i > 0 {
				out.WriteByte(',')
			}
			genUnpaddedValue(r, out, depth-1)
		}
		out.WriteByte(']')
	case 2:
		genUnpaddedString(r, out)
	case 3:
		genUnpaddedNumber(r, out)
	case 4:
		out.WriteString("true")
	case 5:
		out.WriteString("false")
	default:
		out.WriteString("null")
	}
}

func TestDOMUnpaddedRandomDocumentsParity(t *testing.T) {
	for seed := uint64(1); seed <= 5000; seed++ {
		r := newUnpaddedRNG(seed * 0x100000001b3)
		var json strings.Builder
		genUnpaddedValue(r, &json, 4)
		func() {
			defer func() {
				if recovered := recover(); recovered != nil {
					t.Fatalf("seed %d: panic %v on %q", seed, recovered, json.String())
				}
			}()
			checkUnpaddedMatches(t, json.String())
		}()
	}
}

func TestDOMUnpaddedStringAtEndSweepParity(t *testing.T) {
	for n := 0; n <= 3*sj.Padding+5; n++ {
		checkUnpaddedMatches(t, `{"k":"`+strings.Repeat("a", n)+`"}`)
		checkUnpaddedMatches(t, `"`+strings.Repeat("b", n)+`"`)
	}
}

func TestDOMUnpaddedEscapesAtEndParity(t *testing.T) {
	tails := []string{
		`\n`, `\t`, `\"`, `\\`, `\/`, `\b`, `\f`, `\r`,
		"\xC3\xA9", "\xF0\x9F\x98\x80", `\uD800`,
	}
	for _, tail := range tails {
		for pad := 0; pad <= 2*sj.Padding; pad++ {
			checkUnpaddedMatches(t, `{"k":"`+strings.Repeat("x", pad)+tail+`"}`)
			checkUnpaddedMatches(t, `"`+strings.Repeat("y", pad)+tail+`"`)
		}
	}
}

func TestDOMUnpaddedSurrogateLookaheadAtChunkBoundaryParity(t *testing.T) {
	// A high surrogate followed by a truncated \u escape at the 64-byte chunk
	// boundary. Both parses must agree, and neither may read past the buffer.
	checkUnpaddedMatches(t, `"`+strings.Repeat("a", 63)+`\uD800\u"`)
	checkUnpaddedMatches(t, `{"k":"`+strings.Repeat("b", 63)+`\uD800\u"}`)
}

func TestDOMUnpaddedAssortedDocumentsParity(t *testing.T) {
	docs := []string{
		"{}", "[]", "true", "false", "null", "0", "-1", "123", "3.14", "1e10",
		`""`, `"a"`, `"hello world"`, "1", "[1]", "[1,2,3]",
		`{"a":1,"b":2,"c":[true,false,null],"d":{"x":"y"}}`,
		`[{"k":"v"},{"k2":"v2"},123,4.5,"end"]`,
		`{"unicode":"éèê","emoji":"😀"}`,
		`  {  "spaced" :  "value"  }  `,
		`{"nested":{"deep":{"deeper":{"value":42}}}}`,
		"\uFEFF", // a string whose content is a BOM, not a leading BOM
	}
	for _, doc := range docs {
		checkUnpaddedMatches(t, doc)
	}
	checkUnpaddedMatches(t, "\uFEFF"+`[1,2,3]`)
}

func TestDOMUnpaddedDegenerateInputsParity(t *testing.T) {
	docs := []string{
		"", " ", "   ", "\t\n", "{", "[", `"`, `"abc`, "[1,", `{"a":`, "tru",
		"nul", "fals", "12.", "-", `["unterminated`, string([]byte{0}),
	}
	for _, doc := range docs {
		checkUnpaddedMatches(t, doc)
	}
}

func TestDOMUnpaddedTruncatedNestedContainersParity(t *testing.T) {
	for _, doc := range []string{"[[]", `{"a":{}`, `{"a":{ }`} {
		checkUnpaddedMatches(t, doc)
	}
}

func TestDOMUnpaddedTruncatedUTF8AtEndParity(t *testing.T) {
	tails := []string{"\xc3", "\xe0", "\xe0\xa0", "\xf0", "\xf0\x90", "\xf0\x90\x80"}
	for _, tail := range tails {
		checkUnpaddedMatches(t, `["a`+tail)
		checkUnpaddedMatches(t, `"a`+tail)
		checkUnpaddedMatches(t, `{"a":"b`+tail)
	}
}

func TestDOMUnpaddedAPIParity(t *testing.T) {
	json := `{"hello":"world","n":42}`
	exact := []byte(json)

	var p1 dom.Parser
	e1, err := p1.ParseUnpadded(exact)
	if err != nil {
		t.Fatal(err)
	}
	nEl, err := e1.Get("n")
	if err != nil {
		t.Fatal(err)
	}
	if n, err := nEl.Int64(); err != nil || n != 42 {
		t.Fatalf("n = %d, %v", n, err)
	}
	helloEl, err := e1.Get("hello")
	if err != nil {
		t.Fatal(err)
	}
	if s, err := helloEl.String(); err != nil || s != "world" {
		t.Fatalf("hello = %q, %v", s, err)
	}

	// The string overload of the public API.
	var p2 dom.Parser
	e2, err := p2.ParseString(json)
	if err != nil {
		t.Fatal(err)
	}
	if nEl, err := e2.Get("n"); err != nil {
		t.Fatal(err)
	} else if n, err := nEl.Int64(); err != nil || n != 42 {
		t.Fatalf("string overload n = %d, %v", n, err)
	}

	// Caller-provided document storage.
	var p3 dom.Parser
	var doc dom.Document
	e3, err := p3.ParseIntoDocumentUnpadded(&doc, exact)
	if err != nil {
		t.Fatal(err)
	}
	if helloEl, err := e3.Get("hello"); err != nil {
		t.Fatal(err)
	} else if s, err := helloEl.String(); err != nil || s != "world" {
		t.Fatalf("into document hello = %q, %v", s, err)
	}

	// Reusing a parser for an unpadded then a padded parse must work.
	var p4 dom.Parser
	if _, err := p4.ParseUnpadded(exact); err != nil {
		t.Fatal(err)
	}
	tmp, err := p4.Parse([]byte(json))
	if err != nil {
		t.Fatal(err)
	}
	if nEl, err := tmp.Get("n"); err != nil {
		t.Fatal(err)
	} else if n, err := nEl.Int64(); err != nil || n != 42 {
		t.Fatalf("reused parser n = %d, %v", n, err)
	}
}
