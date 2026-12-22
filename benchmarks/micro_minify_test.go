package benchmarks

import (
	"testing"

	"github.com/sleepingeight/sj"
)

// Minify microbenchmarks from the old flat port.

func BenchmarkMinifyTwitter(b *testing.B) {
	data := loadTwitter(b)
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		out, err := sj.Minify(nil, data)
		if err != nil {
			b.Fatal(err)
		}
		sinkBytes = out
	}
}

func BenchmarkMinifyTwitterReuse(b *testing.B) {
	data := loadTwitter(b)
	dst := make([]byte, 0, len(data))
	b.SetBytes(int64(len(data)))
	b.ReportAllocs()
	for b.Loop() {
		var err error
		dst, err = sj.Minify(dst, data)
		if err != nil {
			b.Fatal(err)
		}
	}
	sinkBytes = dst
}
