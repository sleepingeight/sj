package benchmarks

import (
	"testing"

	"github.com/sleepingeight/sj"
	"github.com/sleepingeight/sj/dom"
	"github.com/sleepingeight/sj/ondemand"
)

// Allocation microbenchmarks from the old flat port.

// 80 bytes, matching the small document size used by the allocation audit.
const allocBenchDoc = `{"hello":"world","items":[1,2,3,4,5],` +
	`"meta":{"ok":true,"n":0},"f":1.25,"p":true}`

// BenchmarkDOMParseStringSmall exercises dom.Parser.ParseString on an
// 80-byte document with a reused parser.
func BenchmarkDOMParseStringSmall(b *testing.B) {
	var p dom.Parser
	if _, err := p.ParseString(allocBenchDoc); err != nil {
		b.Fatal(err)
	}
	b.ReportAllocs()
	b.ResetTimer()
	for b.Loop() {
		el, err := p.ParseString(allocBenchDoc)
		if err != nil {
			b.Fatal(err)
		}
		sinkDOM = el
	}
}

// BenchmarkODIterateStringSmall exercises ondemand.Parser.IterateString on
// an 80-byte document with a reused parser.
func BenchmarkODIterateStringSmall(b *testing.B) {
	var p ondemand.Parser
	if _, err := p.IterateString(allocBenchDoc); err != nil {
		b.Fatal(err)
	}
	b.ReportAllocs()
	b.ResetTimer()
	for b.Loop() {
		doc, err := p.IterateString(allocBenchDoc)
		if err != nil {
			b.Fatal(err)
		}
		sinkODDoc = doc
	}
}

// BenchmarkODInt64InString exercises ondemand.Value.Int64InString on a
// number stored in a JSON string.
func BenchmarkODInt64InString(b *testing.B) {
	data := sj.Pad(`"123456789"`)
	var p ondemand.Parser
	doc, err := p.IteratePadded(data)
	if err != nil {
		b.Fatal(err)
	}
	v := doc.Root()
	b.ReportAllocs()
	b.ResetTimer()
	for b.Loop() {
		n, err := v.Int64InString()
		if err != nil {
			b.Fatal(err)
		}
		sinkInt64 = n
	}
}

// BenchmarkDOMElementStringBytes exercises dom.Element.StringBytes.
func BenchmarkDOMElementStringBytes(b *testing.B) {
	el, err := dom.ParseString(`"hello world"`)
	if err != nil {
		b.Fatal(err)
	}
	b.ReportAllocs()
	b.ResetTimer()
	for b.Loop() {
		bs, err := el.StringBytes()
		if err != nil {
			b.Fatal(err)
		}
		sinkBytes = bs
	}
}
