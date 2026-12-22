package benchmarks

import (
	"testing"
	"unicode/utf8"

	"github.com/sleepingeight/sj"
)

// UTF-8 validation microbenchmarks from the old flat port.

func BenchmarkValidateUTF8Twitter(b *testing.B) {
	data := loadTwitter(b)
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		if !sj.ValidateUTF8(data) {
			b.Fatal("invalid")
		}
	}
}

func BenchmarkValidateUTF8StdlibTwitter(b *testing.B) {
	data := loadTwitter(b)
	b.ReportAllocs()
	b.SetBytes(int64(len(data)))
	b.ResetTimer()
	for b.Loop() {
		if !utf8.Valid(data) {
			b.Fatal("invalid")
		}
	}
}
