package json_test

import (
	"bytes"
	stdjson "encoding/json"
	"strings"
	"testing"
	"unicode/utf8"

	"pgregory.net/rapid"

	sjjson "github.com/sleepingeight/sj/json"
)

// sjValidAgreesWithStd reports whether sjjson.Valid agrees with
// encoding/json.Valid, or whether the difference is the documented RFC 8259
// section 8.1 strictness. encoding/json.Valid ignores invalid UTF-8 inside
// strings, and sjjson.Valid rejects it. When encoding/json.Valid returns true,
// every byte outside string literals is ASCII. Thus invalid UTF-8 in the input
// can occur only inside a string.
func sjValidAgreesWithStd(data []byte, got, want bool) bool {
	if got == want {
		return true
	}
	return !got && want && !utf8.Valid(data)
}

func TestValidEncodingJSONParityEdges(t *testing.T) {
	cases := []string{
		``, ` `, "\n\t\r ", `null`, `true`, `false`, `true false`,
		`0`, `-0`, `1`, `-1`, `1.5`, `1e10`, `1E+10`, `1e-10`,
		`1e1000`, `-1e1000`, `01`, `-01`, `+1`, `.5`, `1.`, `1e`, `1e+`,
		`123abc`, `0x10`, `NaN`, `Infinity`, `nullx`,
		`""`, `"abc"`, `"\""`, `"\\"`, `"\/"`, `"\b\f\n\r\t"`,
		`"\u0000"`, `"\u0041"`, `"\uD800"`, `"\uDC00"`, `"\uD800\uDC00"`,
		`"\u12"`, `"\u123g"`, `"\x20"`, `"\a"`, "\"a\tb\"", "\"a\nb\"",
		"\"a\x00b\"", "\"a\x7fb\"", "\"a\xffb\"", "\"a\xc3(b\"",
		`[]`, `[ ]`, `[1]`, `[1,]`, `[,1]`, `[1 2]`, `[1,2]`, `[[[]]]`,
		`{}`, `{ }`, `{"a":1}`, `{"a":}`, `{a:1}`, `{"a" 1}`, `{"a":1,}`,
		`{"a":1,"a":2}`, `{"a":1} {"b":2}`, `{"a":1}x`, `[1]x`, `1 2`,
		"\xef\xbb\xbf{}", "\xef\xbb\xbf1", "\xef\xbb\xbf",
		"\x00", "{\"a\":1}\x00",
	}
	for _, tc := range cases {
		data := []byte(tc)
		got, want := sjjson.Valid(data), stdjson.Valid(data)
		if !sjValidAgreesWithStd(data, got, want) {
			t.Errorf("Valid(%q) = %v, encoding/json.Valid = %v", tc, got, want)
		}
	}
	// Depth limit parity: encoding/json's scanner caps at 10000.
	for _, depth := range []int{64, 65, 1000, 9999, 10000, 10001} {
		for _, kind := range []string{"array", "object"} {
			var b []byte
			var closeCh string
			if kind == "array" {
				b = bytes.Repeat([]byte("["), depth)
				closeCh = "]"
			} else {
				b = bytes.Repeat([]byte(`{"a":`), depth)
				closeCh = "}"
			}
			b = append(b, bytes.Repeat([]byte(closeCh), depth)...)
			got, want := sjjson.Valid(b), stdjson.Valid(b)
			if got != want {
				t.Errorf("%s depth %d: Valid = %v, encoding/json.Valid = %v",
					kind, depth, got, want)
			}
		}
	}
}

// validDocOfLen builds a JSON array whose encoded length is exactly n bytes
// when n >= 3 and the body length is reachable. It returns the document and
// its exact length.
func validDocOfLen(n int) []byte {
	var sb strings.Builder
	sb.WriteByte('[')
	for sb.Len()+1 < n-1 {
		if sb.Len() > 1 {
			if sb.Len()+2 >= n-1 {
				break
			}
			sb.WriteByte(',')
		}
		sb.WriteByte('1')
	}
	sb.WriteByte(']')
	return []byte(sb.String())
}

func TestValidTierBoundaries(t *testing.T) {
	for _, n := range []int{3, 61, 62, 63, 64, 254, 255, 256, 1022, 1023, 2046,
		2047, 4094, 4095, 8192, 65536, 300000} {
		doc := validDocOfLen(n)
		if got, want := sjjson.Valid(doc), stdjson.Valid(doc); got != want || !want {
			t.Errorf("valid doc len %d (actual %d): got %v want %v",
				n, len(doc), got, want)
		}
		bad := append([]byte{'x'}, doc...)
		if got, want := sjjson.Valid(bad), stdjson.Valid(bad); got != want {
			t.Errorf("invalid doc len %d: got %v want %v", n, got, want)
		}
		trunc := doc[:len(doc)-1]
		if got, want := sjjson.Valid(trunc), stdjson.Valid(trunc); got != want {
			t.Errorf("truncated doc len %d: got %v want %v", n, got, want)
		}
	}
	// Dense single-byte structural tokens at each tier boundary.
	for _, n := range []int{64, 256, 1024, 2048, 4096, 16384} {
		b := bytes.Repeat([]byte("["), n)
		if got, want := sjjson.Valid(b), stdjson.Valid(b); got != want {
			t.Errorf("dense open len %d: got %v want %v", n, got, want)
		}
		b = bytes.Repeat([]byte("[],"), n)
		if got, want := sjjson.Valid(b), stdjson.Valid(b); got != want {
			t.Errorf("dense commas len %d: got %v want %v", n, got, want)
		}
	}
}

func TestValidSmallDocNoAllocs(t *testing.T) {
	doc := []byte(`{"id":12345,"name":"widget","tags":["a","b","c"],"active":true}`)
	if !sjjson.Valid(doc) {
		t.Fatal("doc should be valid")
	}
	if allocs := testing.AllocsPerRun(100, func() {
		if !sjjson.Valid(doc) {
			panic("invalid")
		}
	}); allocs != 0 {
		t.Fatalf("Valid(small) allocs = %v, want 0", allocs)
	}
}

func TestPBTValidEncodingJSONParity(t *testing.T) {
	rapid.Check(t, func(t *rapid.T) {
		punctuation := rapid.SampledFrom([]byte{
			'{', '}', '[', ']', ':', ',', '"', '\\', '/',
			'0', '1', '9', '-', '+', '.', 'e', 'E',
			't', 'r', 'u', 'f', 'a', 'l', 's', 'n', 'u', 'x',
			' ', '\t', '\n', '\r', '\x00', '\x1f', '\x7f', '\xff',
		})
		var data []byte
		switch rapid.IntRange(0, 2).Draw(t, "kind") {
		case 0:
			data = rapid.SliceOfN(rapid.Byte(), 0, 256).Draw(t, "raw")
		case 1:
			data = rapid.SliceOfN(punctuation, 0, 160).Draw(t, "punct")
		default:
			// Change a valid encoding that encoding/json produces.
			v := diffValueGen(2).Draw(t, "value")
			data, _ = stdjson.Marshal(v)
			pos := rapid.IntRange(0, len(data)).Draw(t, "pos")
			switch rapid.IntRange(0, 5).Draw(t, "op") {
			case 0:
				ins := []byte{byte(rapid.IntRange(0, 255).Draw(t, "b"))}
				out := make([]byte, 0, len(data)+1)
				out = append(out, data[:pos]...)
				out = append(out, ins...)
				out = append(out, data[pos:]...)
				data = out
			case 1:
				if len(data) > 0 {
					data = append(data[:pos], data[min(pos+1, len(data)):]...)
				}
			case 2:
				data = data[:pos]
			case 3:
				data = append([]byte(" "), data...)
			case 4:
				data = append(data, " \n\t"...)
			}
		}
		got, want := sjjson.Valid(data), stdjson.Valid(data)
		if !sjValidAgreesWithStd(data, got, want) {
			t.Fatalf("Valid(%q) = %v, encoding/json.Valid = %v", data, got, want)
		}
	})
}
