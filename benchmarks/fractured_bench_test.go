package benchmarks

import (
	"bytes"
	"encoding/json"
	"testing"

	"github.com/sleepingeight/sj/dom"
	"github.com/sleepingeight/sj/fractured"
)

func BenchmarkFractured(b *testing.B) {
	for _, name := range []string{"records", "feed"} {
		data := datasetByName(name)
		b.Run("JSONString/"+name, func(b *testing.B) {
			benchFracturedJSONString(b, data)
		})
		b.Run("FormatDOM/"+name, func(b *testing.B) {
			benchFracturedFormatDOM(b, data)
		})
		b.Run("EncodingJSONIndent/"+name, func(b *testing.B) {
			benchStdIndent(b, data)
		})
	}
	b.Run("AppendFormatDOM/records", func(b *testing.B) {
		benchFracturedAppendDOM(b, datasetByName("records"))
	})
}

func benchFracturedJSONString(b *testing.B, data []byte) {
	b.Helper()
	input := string(data)
	out := fractured.JSONString(input)
	b.ReportAllocs()
	b.SetBytes(int64(len(out)))
	b.ResetTimer()
	var sink string
	for i := 0; i < b.N; i++ {
		sink = fractured.JSONString(input)
	}
	sinkString = sink
}

func benchFracturedFormatDOM(b *testing.B, data []byte) {
	b.Helper()
	var p dom.Parser
	root, err := p.Parse(data)
	if err != nil {
		b.Fatal(err)
	}
	opts := fractured.DefaultOptions()
	out := fractured.FormatDOMElement(root, opts)
	b.ReportAllocs()
	b.SetBytes(int64(len(out)))
	b.ResetTimer()
	var sink string
	for i := 0; i < b.N; i++ {
		sink = fractured.FormatDOMElement(root, opts)
	}
	sinkString = sink
}

func benchFracturedAppendDOM(b *testing.B, data []byte) {
	b.Helper()
	var p dom.Parser
	root, err := p.Parse(data)
	if err != nil {
		b.Fatal(err)
	}
	opts := fractured.DefaultOptions()
	warm := fractured.AppendFormatDOMElement(nil, root, opts)
	dst := make([]byte, 0, len(warm)+1024)
	b.ReportAllocs()
	b.SetBytes(int64(len(warm)))
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		dst = fractured.AppendFormatDOMElement(dst[:0], root, opts)
	}
	sinkBytes = dst
}

func benchStdIndent(b *testing.B, data []byte) {
	b.Helper()
	var buf bytes.Buffer
	buf.Grow(len(data) * 2)
	if err := json.Indent(&buf, data, "", "  "); err != nil {
		b.Fatal(err)
	}
	outLen := buf.Len()
	b.ReportAllocs()
	b.SetBytes(int64(outLen))
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		buf.Reset()
		if err := json.Indent(&buf, data, "", "  "); err != nil {
			b.Fatal(err)
		}
	}
	sinkBytes = buf.Bytes()
}
