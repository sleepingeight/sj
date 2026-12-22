package benchmarks

import (
	"encoding/json"
	"strings"
	"testing"

	"github.com/sleepingeight/sj"
	"github.com/sleepingeight/sj/dom"
)

// Non-canonical DOM microbenchmarks from the old flat port. They are outside
// the 603-row canonical gate.

func BenchmarkDOMParseTwitter(b *testing.B) {
	data := loadTwitter(b)
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		var p dom.Parser
		el, err := p.Parse(data)
		if err != nil {
			b.Fatal(err)
		}
		sinkAny = el
	}
}

func BenchmarkDOMParseTwitterReuse(b *testing.B) {
	data := loadTwitter(b)
	var p dom.Parser
	b.ReportAllocs()
	el, err := p.Parse(data)
	if err != nil {
		b.Fatal(err)
	}
	sinkDOM = el
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		el, err = p.Parse(data)
		if err != nil {
			b.Fatal(err)
		}
		sinkDOM = el
	}
}

func BenchmarkDOMParseTwitterUnpaddedReuse(b *testing.B) {
	data := loadTwitter(b)
	var p dom.Parser
	b.ReportAllocs()
	el, err := p.ParseUnpadded(data)
	if err != nil {
		b.Fatal(err)
	}
	sinkDOM = el
	b.ResetTimer()
	for b.Loop() {
		el, err = p.ParseUnpadded(data)
		if err != nil {
			b.Fatal(err)
		}
		sinkDOM = el
	}
}

func BenchmarkDOMParseSmall(b *testing.B) {
	data := []byte(`{"name":"example","values":[1,2,3,4,5],"nested":{"a":true,"b":null},"f":3.14}`)
	var p dom.Parser
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		el, err := p.Parse(data)
		if err != nil {
			b.Fatal(err)
		}
		sinkAny = el
	}
}

// BenchmarkEncodingJSONTwitter is the standard library DOM baseline.
func BenchmarkEncodingJSONTwitter(b *testing.B) {
	data := loadTwitter(b)
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		var v any
		if err := json.Unmarshal(data, &v); err != nil {
			b.Fatal(err)
		}
		sinkAny = v
	}
}

// escapeBenchmarkInputs mirrors the inputs used by the stage1 escape
// benchmark in internal/stage1.
func escapeBenchmarkInputs() []struct {
	name  string
	input []byte
} {
	return []struct {
		name  string
		input []byte
	}{
		{"plain", []byte(`{"text":"` + strings.Repeat("abcdefgh", 8192) + `"}`)},
		{"sparse", []byte(`{"text":"` + strings.Repeat(`abcdefghijklmno\n`, 4096) + `"}`)},
		{"dense", []byte(`{"text":"` + strings.Repeat(`\n`, 32768) + `"}`)},
		{"unicode", []byte(`{"text":"` + strings.Repeat(`\u0061`, 10922) + `"}`)},
		{
			"boundary",
			[]byte(`{"text":"` + strings.Repeat(strings.Repeat("a", 61)+`\\\"`, 1024) + `"}`),
		},
	}
}

func BenchmarkDOMParseEscapes(b *testing.B) {
	for _, tc := range escapeBenchmarkInputs() {
		b.Run(tc.name, func(b *testing.B) {
			input := sj.Pad(string(tc.input))
			var parser dom.Parser
			element, err := parser.ParsePadded(input)
			if err != nil {
				b.Fatal(err)
			}
			sinkDOM = element
			b.SetBytes(int64(len(tc.input)))
			b.ReportAllocs()
			b.ResetTimer()
			for b.Loop() {
				element, err = parser.ParsePadded(input)
				if err != nil {
					b.Fatal(err)
				}
				sinkDOM = element
			}
		})
	}
}

func BenchmarkDOMParseShortStrings(b *testing.B) {
	const count = 1024
	const value = "abcdefghijklmnopqrstuvwx"
	input := make([]byte, 0, count*(len(value)+3)+2)
	input = append(input, '[')
	for i := range count {
		if i != 0 {
			input = append(input, ',')
		}
		input = append(input, '"')
		input = append(input, value...)
		input = append(input, '"')
	}
	input = append(input, ']')
	padded := sj.Pad(string(input))
	var parser dom.Parser
	element, err := parser.ParsePadded(padded)
	if err != nil {
		b.Fatal(err)
	}
	array, err := element.Array()
	if err != nil {
		b.Fatal(err)
	}
	if array.Len() != count {
		b.Fatalf("parsed array length: got %d, want %d", array.Len(), count)
	}
	first, err := array.At(0)
	if err != nil {
		b.Fatal(err)
	}
	got, err := first.String()
	if err != nil || got != value {
		b.Fatalf("parsed first string: got %q, err=%v, want %q", got, err, value)
	}
	sinkDOM = element
	b.SetBytes(int64(len(input)))
	b.ReportAllocs()
	b.ResetTimer()
	for b.Loop() {
		element, err = parser.ParsePadded(padded)
		if err != nil {
			b.Fatal(err)
		}
		sinkDOM = element
	}
}

// BenchmarkElementMarshalJSONTwitter is the public-path version of the old
// white-box benchmark: the element comes from a normal DOM parse instead of
// stage 1 plus domBuilder. Only the setup changed.
func BenchmarkElementMarshalJSONTwitter(b *testing.B) {
	data := loadTwitter(b)
	padded := benchPad(data)
	var parser dom.Parser
	root, err := parser.ParsePadded(padded)
	if err != nil {
		b.Fatal(err)
	}
	b.ReportAllocs()
	for b.Loop() {
		sinkBytes, err = root.MarshalJSON()
		if err != nil {
			b.Fatal(err)
		}
	}
}
