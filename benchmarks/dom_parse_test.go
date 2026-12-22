package benchmarks

import (
	"testing"

	"github.com/sleepingeight/sj"
	"github.com/sleepingeight/sj/dom"
)

// BenchmarkDOMParseTwitterPaddedReuse is the canonical dom_parse/twitter row.
// It is a supplemental existing Go test; the canonical suite also measures
// BenchmarkParseTwitter in bench_parse_call_test.go.
func BenchmarkDOMParseTwitterPaddedReuse(b *testing.B) {
	data := sj.Pad(string(loadTwitter(b)))
	var p dom.Parser
	b.ReportAllocs()
	el, err := p.ParsePadded(data)
	if err != nil {
		b.Fatal(err)
	}
	sinkDOM = el
	b.ResetTimer()
	for b.Loop() {
		el, err = p.ParsePadded(data)
		if err != nil {
			b.Fatal(err)
		}
		sinkDOM = el
	}
}
