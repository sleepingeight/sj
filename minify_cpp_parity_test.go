package sj_test

import (
	"path/filepath"
	"strconv"
	"strings"
	"testing"

	"github.com/sleepingeight/sj"
	"github.com/sleepingeight/sj/builder"
	"github.com/sleepingeight/sj/dom"
)

// This file mirrors tests/minify_tests.cpp. The C++ jsonexamples corpus is
// absent, so the file round-trip uses the checked-in JSON corpus.

func TestMinifyCPPFileRoundTripParity(t *testing.T) {
	paths, err := filepath.Glob(filepath.Join("testdata", "corpus", "jsonchecker", "pass*.json"))
	if err != nil || len(paths) == 0 {
		t.Skip("no corpus files")
	}
	if len(paths) > 5 {
		paths = paths[:5]
	}
	var p dom.Parser
	for _, path := range paths {
		el, err := p.Load(path)
		if err != nil {
			t.Fatalf("%s: %v", path, err)
		}
		serial1, err := el.MarshalJSON()
		if err != nil {
			t.Fatalf("%s: %v", path, err)
		}
		el, err = p.Parse(serial1)
		if err != nil {
			t.Fatalf("%s: reparse: %v", path, err)
		}
		serial2, err := el.MarshalJSON()
		if err != nil {
			t.Fatalf("%s: %v", path, err)
		}
		if string(serial1) != string(serial2) {
			t.Fatalf("%s: round trip differs", path)
		}
	}
}

func TestMinifyCPPIntegerParity(t *testing.T) {
	numbers := []string{"0", "-1", "-9223372036854775808",
		"9223372036854775807", "18446744073709551615"}
	power := uint64(1)
	for digits := 1; digits <= 19; digits++ {
		numbers = append(numbers,
			strconv.FormatUint(power, 10),
			strconv.FormatUint(power-1, 10),
			"-"+strconv.FormatUint(power, 10))
		power *= 10
	}
	numbers = append(numbers, strconv.FormatUint(power, 10), strconv.FormatUint(power-1, 10))

	var p dom.Parser
	for _, number := range numbers {
		json := "[" + number + "]"
		el, err := p.Parse([]byte(json))
		if err != nil {
			t.Fatalf("%s: %v", json, err)
		}
		minified, err := el.MarshalJSON()
		if err != nil {
			t.Fatalf("%s: %v", json, err)
		}
		if string(minified) != json {
			t.Fatalf("minify(%s) = %s", json, minified)
		}
	}

	// All of them in one array: each number follows another's bytes.
	var allBuilder strings.Builder
	allBuilder.WriteByte('[')
	for i, number := range numbers {
		if i > 0 {
			allBuilder.WriteByte(',')
		}
		allBuilder.WriteString(number)
	}
	allBuilder.WriteByte(']')
	all := allBuilder.String()
	el, err := p.Parse([]byte(all))
	if err != nil {
		t.Fatalf("%s: %v", all, err)
	}
	minified, err := el.MarshalJSON()
	if err != nil {
		t.Fatal(err)
	}
	if string(minified) != all {
		t.Fatalf("minify(all) differs: %s", minified)
	}
}

func escapeReference(s string) string {
	const hex = "0123456789abcdef"
	out := []byte{'"'}
	for i := 0; i < len(s); i++ {
		c := s[i]
		switch c {
		case '"':
			out = append(out, '\\', '"')
		case '\\':
			out = append(out, '\\', '\\')
		case '\b':
			out = append(out, '\\', 'b')
		case '\t':
			out = append(out, '\\', 't')
		case '\n':
			out = append(out, '\\', 'n')
		case '\f':
			out = append(out, '\\', 'f')
		case '\r':
			out = append(out, '\\', 'r')
		default:
			if c < 0x20 {
				out = append(out, '\\', 'u', '0', '0', hex[c>>4], hex[c&0xf])
			} else {
				out = append(out, c)
			}
		}
	}
	return string(append(out, '"'))
}

func checkEscape(t *testing.T, s string) {
	t.Helper()
	var b builder.Builder
	b.AppendString(s)
	got, err := b.String()
	if err != nil {
		t.Fatalf("builder error for %q: %v", s, err)
	}
	expected := escapeReference(s)
	if got != expected {
		t.Fatalf("escaping %d bytes gave %q, expected %q", len(s), got, expected)
	}
}

func make40Ones() []byte {
	b := make([]byte, 40)
	for i := range b {
		b[i] = 0x01
	}
	return b
}

func TestMinifyCPPStringEscapeParity(t *testing.T) {
	specials := "\"\\\n\x00\x01\x1f\x20\x7f\x80\xff"
	for length := 0; length <= 48; length++ {
		checkEscape(t, strings.Repeat("a", length))
		for i := 0; i < len(specials); i++ {
			for pos := 0; pos < length; pos++ {
				s := []byte(strings.Repeat("a", length))
				s[pos] = specials[i]
				checkEscape(t, string(s))
				s[length-1] = '"'
				checkEscape(t, string(s))
			}
		}
		dense := make([]byte, length)
		for i := range dense {
			dense[i] = specials[i%3]
		}
		checkEscape(t, string(dense))
		// Every byte becomes six: the most output per input byte.
		ones := make([]byte, length)
		for i := range ones {
			ones[i] = 0x01
		}
		checkEscape(t, string(ones))
	}
	// A run of bytes that become six each, starting at every distance from
	// the end of the output buffer.
	for prefix := 0; prefix <= 300; prefix++ {
		checkEscape(
			t,
			strings.Repeat("a", prefix)+string(append(make([]byte, 0, 40), make40Ones()...)),
		)
	}

	// The same bytes through a parse and minify.
	var p dom.Parser
	for length := 0; length <= 40; length++ {
		var s []byte
		for i := 0; i < length; i++ {
			switch {
			case i%7 == 3:
				s = append(s, '\n')
			case i%11 == 5:
				s = append(s, '"')
			default:
				s = append(s, 'x')
			}
		}
		json := "[" + escapeReference(string(s)) + "]"
		el, err := p.Parse([]byte(json))
		if err != nil {
			t.Fatalf("%s: %v", json, err)
		}
		minified, err := el.MarshalJSON()
		if err != nil {
			t.Fatal(err)
		}
		if _, err := sj.MinifyString(minified); err != nil {
			t.Fatalf("%s: minify: %v", json, err)
		}
		if string(minified) != json {
			t.Fatalf("minify(%s) = %s", json, minified)
		}
	}
}
