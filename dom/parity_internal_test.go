package dom

import (
	"errors"
	"slices"
	"testing"

	"github.com/sleepingeight/sj"
	"github.com/sleepingeight/sj/internal/sjerr"
	"github.com/sleepingeight/sj/internal/stage1"
	sjutf8 "github.com/sleepingeight/sj/internal/utf8"
)

func referenceParseDOMStore(input []byte, numberAsString bool) (domStore, error) {
	b, n := removeUTF8BOM(input, len(input))
	idx, err := stage1.ScanIndexes(b, n, nil)
	if err != nil {
		// C++ trims a partial trailing rune and reports UTF8_ERROR ahead of
		// UNCLOSED_STRING.
		if sjerr.CodeOf(err) == sjerr.CodeUnclosedString &&
			!sjutf8.ValidPrefixWithIncompleteTail(b, n) {
			return domStore{}, staticError(sjerr.CodeUTF8)
		}
		return domStore{}, publicError(err)
	}
	if len(idx) <= 2 {
		return domStore{}, errAt(sjerr.CodeEmpty, int64(n))
	}
	if !sjutf8.Valid(b[:n]) {
		return domStore{}, staticError(sjerr.CodeUTF8)
	}
	bd := domBuilder{
		b: b, n: n, idx: idx, idxLen: len(idx) - 2,
		maxDepth: defaultMaxDepth, numberAsString: numberAsString,
	}
	if err := bd.buildValue(); err != nil {
		return domStore{}, err
	}
	if bd.pos < len(idx)-2 {
		return domStore{}, errAt(sjerr.CodeTape, int64(idx[bd.pos]))
	}
	var store domStore
	store.setStorage(bd.tape, bd.nums, bd.strs)
	return store, nil
}

func checkDOMErrorParity(tb testing.TB, label string, got, want error) bool {
	tb.Helper()
	if got == nil || want == nil {
		if (got == nil) != (want == nil) {
			tb.Fatalf("%s: got err=%v, want err=%v", label, got, want)
		}
		return false
	}
	ge, gok := errors.AsType[*sj.Error](got)
	we, wok := errors.AsType[*sj.Error](want)
	if !gok || !wok || ge.Code != we.Code || ge.Offset != we.Offset {
		tb.Fatalf("%s: got err=%v, want err=%v", label, got, want)
	}
	return true
}

func checkDOMParseParity(tb testing.TB, input []byte, numberAsString bool) {
	tb.Helper()
	refStore, refErr := referenceParseDOMStore(input, numberAsString)
	entries := []struct {
		name string
		run  func(*Parser) (Element, error)
	}{
		{"Parse", func(p *Parser) (Element, error) {
			return p.Parse(input)
		}},
		{"ParseUnpadded", func(p *Parser) (Element, error) {
			return p.ParseUnpadded(input)
		}},
		{"ParseString", func(p *Parser) (Element, error) {
			return p.ParseString(string(input))
		}},
		{"ParsePadded", func(p *Parser) (Element, error) {
			return p.ParsePadded(sj.Pad(string(input)))
		}},
		{"ParseView", func(p *Parser) (Element, error) {
			return p.ParseView(sj.NewPaddedViewString(string(input)))
		}},
	}
	for _, entry := range entries {
		var parser Parser
		parser.NumberAsString = numberAsString
		el, err := entry.run(&parser)
		if checkDOMErrorParity(tb, entry.name+" input "+string(input), err, refErr) {
			continue
		}
		if refErr != nil {
			continue
		}
		if !slices.Equal(el.doc.tape, refStore.tape) ||
			!slices.Equal(el.doc.nums, refStore.nums) ||
			!slices.Equal(el.doc.strs, refStore.strs) {
			tb.Fatalf("%s: tape storage differs for input %q", entry.name, input)
		}
	}
}

func TestDOMParseMatchesReferencePaths(t *testing.T) {
	docs := []string{
		`{"a":[1,2.5,true,null,"x\u00e9",{"b":[]}],"c":{},"d":"tail"}`,
		`[[[[1]]],{"k":"v","k2":[false]}]`,
		`"just a string"`,
		`12345`,
		`{"esc":"a\nb\"c\\dé"}`,
		`[]`,
		`{}`,
		`  {"a":1}  `,
		"\ufeff{\"a\":1}",
		`"a\u0000b"`,
		`-0.0`,
		`{"nested":{"a":[{"b":1}]}}`,
	}
	replacements := []byte{'}', ']', ',', ':', '"', '\\', 'x', '0', ' ', 0x01, 0xff}
	for _, doc := range docs {
		for i := 0; i <= len(doc); i++ {
			checkDOMParseParity(t, []byte(doc[:i]), false)
		}
		for i := range len(doc) {
			for _, repl := range replacements {
				mut := []byte(doc)
				mut[i] = repl
				checkDOMParseParity(t, mut, false)
			}
		}
	}
	bigDocs := []string{
		`18446744073709551616`,
		`-9223372036854775809`,
		`{"a":[-9223372036854775809,18446744073709551616],"b":42}`,
		`18446744073709551616x`,
	}
	for _, doc := range bigDocs {
		for i := 0; i <= len(doc); i++ {
			checkDOMParseParity(t, []byte(doc[:i]), true)
		}
	}
}

func FuzzDOMParseParity(f *testing.F) {
	for _, seed := range []string{
		`{"a":1}`, `[1,2,3]`, `"x"`, `-0.0`, "\ufeff{\"a\":[]}", `{"x":}`,
	} {
		f.Add([]byte(seed))
	}
	f.Fuzz(func(t *testing.T, input []byte) {
		checkDOMParseParity(t, input, false)
	})
}
