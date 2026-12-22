package benchmarks

import (
	"fmt"
	"strings"
	"testing"

	"github.com/sleepingeight/sj/dom"
	"github.com/sleepingeight/sj/ondemand"
)

// Float-parsing microbenchmarks from the old flat port, on generated inputs.

func floatGeoFixture() []byte {
	var sb strings.Builder
	sb.WriteByte('[')
	for i := range 10000 {
		if i > 0 {
			sb.WriteByte(',')
		}
		x := -122.4194155 + float64(i)*0.0000001
		y := 37.7749295 - float64(i)*0.0000001
		fmt.Fprintf(&sb, "[%.14f,%.14f]", x, y)
	}
	sb.WriteByte(']')
	return []byte(sb.String())
}

func floatScientificFixture() []byte {
	exps := []int{-300, -200, -100, -23, 23, 100, 200, 300}
	var sb strings.Builder
	sb.WriteByte('[')
	for i := range 10000 {
		if i > 0 {
			sb.WriteByte(',')
		}
		fmt.Fprintf(&sb, "1.2345678901234567e%d", exps[i%len(exps)])
	}
	sb.WriteByte(']')
	return []byte(sb.String())
}

func BenchmarkDOMParseFloatGeoCoords(b *testing.B) {
	data := floatGeoFixture()
	var p dom.Parser
	if _, err := p.Parse(data); err != nil {
		b.Fatal(err)
	}
	b.SetBytes(int64(len(data)))
	b.ReportAllocs()
	for b.Loop() {
		el, err := p.Parse(data)
		if err != nil {
			b.Fatal(err)
		}
		sinkFloat64 = 0
		_ = el
	}
}

func BenchmarkODFloatGeoCoords(b *testing.B) {
	data := floatGeoFixture()
	var p ondemand.Parser
	doc, err := p.Iterate(data)
	if err != nil {
		b.Fatal(err)
	}
	if _, err := doc.Root().Array(); err != nil {
		b.Fatal(err)
	}
	b.SetBytes(int64(len(data)))
	b.ReportAllocs()
	for b.Loop() {
		doc, err := p.Iterate(data)
		if err != nil {
			b.Fatal(err)
		}
		arr, err := doc.Root().Array()
		if err != nil {
			b.Fatal(err)
		}
		err = arr.Range(func(v ondemand.Value) bool {
			inner, err := v.Array()
			if err != nil {
				return false
			}
			return inner.Range(func(c ondemand.Value) bool {
				f, err := c.Float64()
				if err != nil {
					return false
				}
				sinkFloat64 += f
				return true
			}) == nil
		})
		if err != nil {
			b.Fatal(err)
		}
	}
}

func BenchmarkDOMParseFloatScientific(b *testing.B) {
	data := floatScientificFixture()
	var p dom.Parser
	if _, err := p.Parse(data); err != nil {
		b.Fatal(err)
	}
	b.SetBytes(int64(len(data)))
	b.ReportAllocs()
	for b.Loop() {
		el, err := p.Parse(data)
		if err != nil {
			b.Fatal(err)
		}
		_ = el
	}
}
