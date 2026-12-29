package decode

// Differential tests for the single-pass raw-root scanner. They assert that
// every document the fast scanner accepts is also accepted by the generic
// path, with the same root span.

import (
	"bytes"
	"compress/gzip"
	"io"
	"os"
	"path/filepath"
	"testing"
)

func genericRawSpan(b []byte, rawUTF8 bool) (int, int, bool) {
	p := borrowParser()
	p.rawUTF8 = rawUTF8
	v, err := p.iterate(b)
	if err != nil || v.it == nil {
		releaseParser(p)
		return 0, 0, false
	}
	savedDepth := v.it.depth
	v.it.noArrMeta = true
	rootEnd, _, _, verr := validateSyntaxRoot(v)
	v.it.noArrMeta = false
	off := v.it.at(0)
	v.it.depth = savedDepth
	releaseParser(p)
	if verr != nil {
		return 0, 0, false
	}
	return off, rootEnd, true
}

func checkRootFastInput(t *testing.T, in []byte) {
	t.Helper()
	for _, rawUTF8 := range []bool{false, true} {
		s, e, ok := validRootFast(in, rawUTF8)
		if !ok {
			continue
		}
		gs, ge, gok := genericRawSpan(in, rawUTF8)
		if !gok {
			t.Fatalf("false accept rawUTF8=%v: %q", rawUTF8, in)
		}
		if s != gs || e != ge {
			t.Fatalf("span mismatch rawUTF8=%v in=%q: fast=(%d,%d) generic=(%d,%d)",
				rawUTF8, in, s, e, gs, ge)
		}
	}
}

func loadGzJSON(t *testing.T, path string) []byte {
	t.Helper()
	raw, err := os.ReadFile(path)
	if err != nil {
		t.Skipf("missing %s", path)
	}
	zr, err := gzip.NewReader(bytes.NewReader(raw))
	if err != nil {
		t.Fatal(err)
	}
	b, err := io.ReadAll(zr)
	if err != nil {
		t.Fatal(err)
	}
	return b
}

func TestRootFastAcceptsOnlyValidBenchmarkDocs(t *testing.T) {
	names := []string{
		"canada_geometry.json.gz", "citm_catalog.json.gz", "synthea_fhir.json.gz",
		"twitter_status.json.gz", "golang_source.json.gz", "string_unicode.json.gz",
	}
	for _, name := range names {
		doc := loadGzJSON(t, filepath.Join("/private/tmp/jb-dec4/testdata", name))
		if _, _, ok := validRootFast(doc, false); !ok {
			t.Fatalf("fast scanner declined valid document %s", name)
		}
		checkRootFastInput(t, doc)
		checkRootFastInput(t, append(append([]byte("  "), doc...), ' ', '\n'))
		// Truncations and byte mutations exercise the partial-parse and error
		// exits. A prefix keeps the sweep quick while it still covers every
		// scanner state.
		prefix := doc[:min(len(doc), rootFastSweepBytes)]
		for cut := 0; cut < len(prefix); cut += max(1, len(prefix)/120) {
			checkRootFastInput(t, prefix[:cut])
		}
		repl := []byte{
			'"', '\\', '{', '}', '[', ']', ',', ':', '0', '1', '-', '.', 'e', 't', 'n', ' ',
			0x00, 0x1f, 0x7f, 0x80, 0xc3, 0xef, 0xff,
		}
		mut := append([]byte(nil), prefix...)
		for pos := 0; pos < len(mut); pos += max(1, len(mut)/160) {
			orig := mut[pos]
			for _, r := range repl {
				mut[pos] = r
				checkRootFastInput(t, mut)
			}
			mut[pos] = orig
		}
	}
}

// rootFastSweepBytes bounds the prefix of a large benchmark document that the
// mutation sweep of TestRootFastAcceptsOnlyValidBenchmarkDocs parses.
const rootFastSweepBytes = 8192

func TestRootFastAcceptsOnlyValidEdges(t *testing.T) {
	inputs := []string{
		``, ` `, `null`, ` true `, `false`, `0`, `-0`, `-0.0`, `123456789012345678901234567890`,
		`1e999`, `1e`, `1.`, `.5`, `01`, `+1`, `--1`, `1e+5`, `1E-5`, `1.5e2`,
		`""`, `"a"`, `"\u00e9"`, `"\uD800"`, `"\uZZZZ"`, `"\"`, "\"a\x00b\"", "\"a\x1fb\"",
		`[]`, `[ ]`, `[1]`, `[1,]`, `[,1]`, `[1 2]`, `[[]]`, `[{"a":1}]`,
		`{}`, `{ }`, `{"a":1}`, `{"a":}`, `{"a" 1}`, `{1:2}`, `{"a":1,}`,
		`{"a":1,"b":[true,false,null]}`,
		`{"a":1} `, ` {"a":1}`, "\n\t[1,2]\r\n", `{}{}`, `1 2`, `[1]]`, `{"a":1}}`,
		`tru`, `truex`, `nullx`, `fals`, `true1`,
		"\"\xc3\xa9\"", "\"\xc3\"", "\"\xff\"", "\"\xed\xa0\x80\"", "\"\xf0\x9f\x98\x80\"",
		`"\u0000"`, `"\u001f"`, `"\u0020"`, `"\\"`, `"\/"`, `"\b\f\n\r\t"`, `"\x"`,
		`[` + "1,1,1,1,1,1,1,1,1,1" + `]`, `[1,2,3]x`, `{"":""}`, `{"":}`,
		"\xef\xbb\xbf{}", "\xef\xbb\xbf", "[1,\n 2]", `[[[[[[[[[[[[[[[[[[[[1]]]]]]]]]]]]]]]]]]]]`,
	}
	for _, in := range inputs {
		checkRootFastInput(t, []byte(in))
	}
	// Deep nesting near the limit.
	for _, depth := range []int{1, 2, 63, 64, 65, 66, 100, 9999, 10000, 10001} {
		checkRootFastInput(t, []byte(repeatByte('[', depth)+repeatByte(']', depth)))
		checkRootFastInput(t, []byte(repeatByte('[', depth)))
	}
}

func repeatByte(c byte, n int) string {
	b := make([]byte, n)
	for i := range b {
		b[i] = c
	}
	return string(b)
}

func TestRootFastAcceptsOnlyValidJSONCheckerCorpus(t *testing.T) {
	files, err := filepath.Glob(filepath.Join("..", "testdata", "corpus", "jsonchecker", "*.json"))
	if err != nil {
		t.Fatal(err)
	}
	for _, f := range files {
		b, err := os.ReadFile(f)
		if err != nil {
			t.Fatal(err)
		}
		checkRootFastInput(t, b)
	}
}
