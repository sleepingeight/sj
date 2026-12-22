package benchmarks

import (
	"testing"

	"github.com/sleepingeight/sj"
	"github.com/sleepingeight/sj/dom"
)

// Port of benchmark/bench_parse_call.cpp.

func BenchmarkFastMinifyTwitter(b *testing.B) {
	ps := loadPadded(b, "twitter.json")
	src := ps.Bytes()
	dst := make([]byte, len(src))
	b.SetBytes(int64(len(src)))
	b.ReportAllocs()
	b.ResetTimer()
	for b.Loop() {
		out, err := sj.Minify(dst, src)
		if err != nil {
			b.Fatal(err)
		}
		coreBenchSinkBytes = out
	}
}

func BenchmarkFastMinifyGsoc(b *testing.B) {
	ps := loadPadded(b, "gsoc-2018.json")
	src := ps.Bytes()
	dst := make([]byte, len(src))
	b.SetBytes(int64(len(src)))
	b.ReportAllocs()
	b.ResetTimer()
	for b.Loop() {
		out, err := sj.Minify(dst, src)
		if err != nil {
			b.Fatal(err)
		}
		coreBenchSinkBytes = out
	}
}

func BenchmarkUnicodeValidateTwitter(b *testing.B) {
	ps := loadPadded(b, "twitter.json")
	src := ps.Bytes()
	b.SetBytes(int64(len(src)))
	b.ReportAllocs()
	b.ResetTimer()
	for b.Loop() {
		coreBenchSinkBool = sj.ValidateUTF8(src)
	}
}

func BenchmarkParseTwitter(b *testing.B) {
	ps := loadPadded(b, "twitter.json")
	var parser dom.Parser
	parser.Allocate(ps.Len(), 0)
	b.SetBytes(int64(ps.Len()))
	b.ReportAllocs()
	b.ResetTimer()
	for b.Loop() {
		doc, err := parser.ParsePadded([]byte(ps))
		if err != nil {
			b.Fatal(err)
		}
		coreBenchSinkElement = doc
	}
}

func BenchmarkParseGsoc(b *testing.B) {
	ps := loadPadded(b, "gsoc-2018.json")
	var parser dom.Parser
	parser.Allocate(ps.Len(), 0)
	b.SetBytes(int64(ps.Len()))
	b.ReportAllocs()
	b.ResetTimer()
	for b.Loop() {
		doc, err := parser.ParsePadded([]byte(ps))
		if err != nil {
			b.Fatal(err)
		}
		coreBenchSinkElement = doc
	}
}

func BenchmarkParserParseErrorCode(b *testing.B) {
	empty := sj.Pad("[]")
	var parser dom.Parser
	parser.Allocate(2, 0)
	b.ReportAllocs()
	b.ResetTimer()
	for b.Loop() {
		doc, err := parser.ParsePadded(empty)
		if err != nil {
			b.Fatal(err)
		}
		coreBenchSinkElement = doc
	}
}

func BenchmarkDocumentParseErrorCode(b *testing.B) {
	empty := sj.Pad("[]")
	b.ReportAllocs()
	b.ResetTimer()
	for b.Loop() {
		var parser dom.Parser
		doc, err := parser.ParsePadded(empty)
		if err != nil {
			b.Fatal(err)
		}
		coreBenchSinkElement = doc
	}
}
