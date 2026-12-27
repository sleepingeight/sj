package encode

import (
	"bytes"
	stdjson "encoding/json"
	"math/bits"
	"strings"
	"testing"
)

// rawValidSamples returns valid raw JSON values. The values cover whitespace
// removal, string escapes, HTML-sensitive bytes, U+2028 and U+2029 at word
// boundaries, long mixed strings, and containers with many levels.
func rawValidSamples() []string {
	samples := []string{
		`null`,
		`true`,
		`false`,
		`0`,
		`-0`,
		`1`,
		`-1`,
		`12345`,
		`1.5`,
		`-1.5e+10`,
		`1E2`,
		`1e-2`,
		`0.0`,
		`-0.0`,
		` [ 1 , 2 , 3 ] `,
		"{\n\t\"a\" : [\r\n 1 ,\t2 ]\n}",
		` { "a" : { "b" : "c" } } `,
		`[[[[ 1 ]]]]`,
		`{ "a" : true , "b" : false , "c" : null }`,
		`"\"\\\/\b\f\n\r\t\u0041\u00e9\u2028\u2029"`,
		`"\u003c\u003e\u0026"`,
		`"<a href=\"x\">&amp;</a>"`,
		`"<> & <>&"`,
		`"^ | ~ ^^^ ~~~ |||"`,
		`"` + strings.Repeat("€…→∂–", 30) + `"`,
		`{"k" : [ "a\u2028b" , "<&>" , "q\"r" ] , "n" : { "x" : 1.5e3 } }`,
		" [\n\t 1 ,\r\n 2 ] ",
		`"` + strings.Repeat("a", 64) + `"`,
		strings.Repeat("[", 40) + " 1 " + strings.Repeat("]", 40),
		strings.Repeat(" { \"a\" : [ ", 12) + `"x"` + strings.Repeat(" ] } ", 12),
	}
	// Mixed escapes and HTML signs across long strings, built from whole
	// tokens so every sample stays valid JSON.
	units := []string{`a\"b`, `\\c\n`, "<&>", `\u1234`, "\u2028", `^|~`, "\u2029"}
	for _, l := range []int{63, 64, 65, 95, 96, 97, 130, 200} {
		var b strings.Builder
		for k := 0; b.Len() < l; k++ {
			b.WriteString(units[k%len(units)])
		}
		samples = append(samples, `"`+b.String()+`"`)
	}
	// Escaped quotes and backslashes in every short pattern.
	for _, s := range []string{
		`\"`, `\\`, `\\\"`, `\\\\`, `a\"b`, `a\\b`, `a\\\"b`, `\\n`, `\u2028`,
		`\u003c`, `\u003e`, `\u0026`, `\"<&>\"`,
	} {
		samples = append(samples, `"`+s+`"`)
	}
	// U+2028 and U+2029 at every offset up to 40 bytes inside a raw string.
	for _, l := range []int{7, 8, 9, 15, 16, 17, 23, 24, 25, 31, 32, 33, 39, 40, 64, 65} {
		for pos := 0; pos+3 <= l && pos <= 40; pos++ {
			for _, sep := range []string{"\u2028", "\u2029"} {
				b := []byte(strings.Repeat("x", l))
				copy(b[pos:], sep)
				samples = append(samples, `"`+string(b)+`"`)
			}
		}
	}
	// U+2028 and U+2029 inside a string that also holds escapes and HTML.
	for _, sep := range []string{"\u2028", "\u2029"} {
		samples = append(samples,
			`"a\"b\\c`+sep+`<>&"`,
			`"`+strings.Repeat("b", 5)+sep+strings.Repeat("c", 20)+`<>&"`,
		)
	}
	return samples
}

// rawInvalidSamples returns byte strings that are not valid JSON values.
func rawInvalidSamples() []string {
	return []string{
		``,
		` [} `,
		`tru`,
		`{"a":}`,
		`"unterminated`,
		`{"a":1,}`,
		`[1,]`,
		`{"a" 1}`,
		`{"a": 01}`,
		`{"a": +1}`,
		`{"a": .5}`,
		`{"a": 1.}`,
		`{"a": 1e}`,
		`{"a": 1e+}`,
		`{"a":"\q"}`,
		`{"a":"\u12G4"}`,
		`{"a":"\u123"}`,
		`{"a":"<>&`,
		`{"a":1} x`,
		`{"a":1}{"b":2}`,
		`[1 2]`,
		`{"a":1 "b":2}`,
		`{ "a" : "b" : "c" }`,
		`{"a":"\x01"}`,
		"{\x01}",
		"\x80",
		`'a'`,
		`NaN`,
		`Infinity`,
		`undefined`,
		`[`,
		`]`,
		`{`,
		`}`,
		`:`,
		`,`,
		`{"a":1}}`,
		`[[1]`,
		`{"a":{"b":1}`,
		`-`,
		`--1`,
		`1.2.3`,
		`{"a":tru}`,
		`{"a":nul}`,
		`{"a":"\`,
		"   ",
	}
}

// stdRawMarshal returns the raw JSON value as encoding/json emits it with the
// requested value of escapeHTML.
func stdRawMarshal(t testing.TB, raw string, escapeHTML bool) []byte {
	t.Helper()
	var buf bytes.Buffer
	enc := stdjson.NewEncoder(&buf)
	enc.SetEscapeHTML(escapeHTML)
	if err := enc.Encode(stdjson.RawMessage(raw)); err != nil {
		t.Fatalf("encoding/json.Encode(RawMessage(%q)): %v", raw, err)
	}
	return bytes.TrimSuffix(buf.Bytes(), []byte("\n"))
}

func TestRawCompactDifferential(t *testing.T) {
	prefix := []byte("pre:")
	for _, raw := range rawValidSamples() {
		for _, escapeHTML := range []bool{true, false} {
			want := append(append([]byte{}, prefix...), stdRawMarshal(t, raw, escapeHTML)...)
			for _, small := range []bool{false, true} {
				var dst []byte
				if small {
					dst = make([]byte, len(prefix))
				} else {
					dst = make([]byte, len(prefix), len(prefix)+len(raw)+128)
				}
				copy(dst, prefix)
				got, ok := appendCompactRaw(dst, []byte(raw), escapeHTML)
				if !ok {
					t.Fatalf("appendCompactRaw(%q, escapeHTML=%v) returned false", raw, escapeHTML)
				}
				if !bytes.Equal(got, want) {
					t.Fatalf(
						"appendCompactRaw(%q, escapeHTML=%v, small=%v) = %q, want %q",
						raw, escapeHTML, small, got, want,
					)
				}
				for j, c := range prefix {
					if got[j] != c {
						t.Fatalf("appendCompactRaw(%q) overwrote prefix at %d", raw, j)
					}
				}
			}
		}
		got, err := Marshal(RawMessage(raw))
		if err != nil {
			t.Fatalf("Marshal(RawMessage(%q)): %v", raw, err)
		}
		want, err := stdjson.Marshal(stdjson.RawMessage(raw))
		if err != nil {
			t.Fatalf("encoding/json.Marshal(RawMessage(%q)): %v", raw, err)
		}
		if !bytes.Equal(got, want) {
			t.Fatalf("Marshal(RawMessage(%q)) = %q, want %q", raw, got, want)
		}
	}
}

func TestRawCompactInvalidUnchanged(t *testing.T) {
	prefix := []byte("pre:")
	for _, raw := range rawInvalidSamples() {
		for _, escapeHTML := range []bool{true, false} {
			dst := make([]byte, len(prefix), len(prefix)+len(raw)+32)
			copy(dst, prefix)
			got, ok := appendCompactRaw(dst, []byte(raw), escapeHTML)
			if ok {
				t.Fatalf("appendCompactRaw(%q, escapeHTML=%v) = %q, true", raw, escapeHTML, got)
			}
			if !bytes.Equal(got, prefix) {
				t.Fatalf("appendCompactRaw(%q) failure changed dst to %q", raw, got)
			}
		}
		got, err := Marshal(RawMessage(raw))
		if err == nil {
			t.Fatalf("Marshal(RawMessage(%q)) error = nil, want error", raw)
		}
		if len(got) != 0 {
			t.Fatalf("Marshal(RawMessage(%q)) = %q, want no output on error", raw, got)
		}
	}
}

func TestRawEncoderEscapeHTMLDifferential(t *testing.T) {
	for _, raw := range rawValidSamples() {
		for _, escapeHTML := range []bool{true, false} {
			var got, want bytes.Buffer
			senc := NewEncoder(&got)
			senc.SetEscapeHTML(escapeHTML)
			if err := senc.Encode(RawMessage(raw)); err != nil {
				t.Fatalf("Encode(RawMessage(%q), escapeHTML=%v): %v", raw, escapeHTML, err)
			}
			jenc := stdjson.NewEncoder(&want)
			jenc.SetEscapeHTML(escapeHTML)
			if err := jenc.Encode(stdjson.RawMessage(raw)); err != nil {
				t.Fatalf("encoding/json.Encode(RawMessage(%q)): %v", raw, err)
			}
			// sj's Encoder omits the final newline that encoding/json adds.
			wantBytes := bytes.TrimSuffix(want.Bytes(), []byte("\n"))
			if !bytes.Equal(got.Bytes(), wantBytes) {
				t.Fatalf(
					"Encode(RawMessage(%q), escapeHTML=%v) = %q, want %q",
					raw, escapeHTML, got.Bytes(), wantBytes,
				)
			}
		}
	}
}

func TestHasEscapeWordLowestLane(t *testing.T) {
	isSpec := func(c byte) bool {
		return c < 0x20 || c == '"' || c == '\\' || c == '<' || c == '>' || c == '&'
	}
	seed := uint64(0x9e3779b97f4a7c15)
	next := func() uint64 {
		seed ^= seed << 13
		seed ^= seed >> 7
		seed ^= seed << 17
		return seed
	}
	hasSpec := func(w uint64) bool {
		for lane := range 8 {
			c := byte(w >> (8 * lane))
			if c < 0x80 && isSpec(c) {
				return true
			}
		}
		return false
	}
	for i := range 200000 {
		w := next()
		for lane := range 8 {
			b := byte(w >> (8 * lane))
			var c byte
			switch (b >> 5) & 3 {
			case 0:
				c = 'a' + b&1
			case 1:
				c = 0x80 | b
			case 2:
				c = b & 0x1f
			case 3:
				c = `"\\<>&`[b%6]
			}
			w = (w &^ (uint64(0xff) << (8 * lane))) | uint64(c)<<(8*lane)
		}
		want := -1
		for lane := range 8 {
			c := byte(w >> (8 * lane))
			if c < 0x80 && isSpec(c) {
				want = lane
				break
			}
		}
		m := hasEscapeWord(w)
		got := -1
		if m != 0 {
			got = bits.TrailingZeros64(m) >> 3
		}
		if got != want {
			t.Fatalf(
				"case %d: word %#x hasEscapeWord %#x lowest lane %d, want %d",
				i,
				w,
				m,
				got,
				want,
			)
		}
		if (m != 0) != hasSpec(w) {
			t.Fatalf("case %d: word %#x hasEscapeWord %#x disagrees with scan", i, w, m)
		}
	}
}
