package benchmarks

import (
	"bytes"
	"io"
	"strings"
	"testing"

	"github.com/sleepingeight/sj/dom"
	"github.com/sleepingeight/sj/ondemand"
)

// Stream microbenchmarks from the old flat port.

// BenchmarkODStreamCorpus is the on-demand counterpart of the DOM stream
// corpus. It covers the indexed container fast path.
func BenchmarkODStreamCorpus(b *testing.B) {
	twitter := append(loadTwitter(b), '\n')
	cases := []struct {
		name  string
		input []byte
		count int
	}{
		{"nested", []byte(strings.Repeat(`{"nested":[{"k":"v"}],"id":123}`, 128)), 128},
		{
			"escaped",
			[]byte(strings.Repeat("{\"text\":\"a\\\\b\\\"c\\u0061\",\"n\":1}\n", 128)),
			128,
		},
		{"twitter", bytes.Repeat(twitter, 4), 4},
	}
	for _, tc := range cases {
		b.Run(tc.name, func(b *testing.B) {
			var parser ondemand.Parser
			consume := func() {
				stream := parser.IterateMany(tc.input)
				count := 0
				for {
					document, err := stream.Next()
					if err == io.EOF {
						break
					}
					if err != nil {
						b.Fatal(err)
					}
					sinkODDoc = document
					count++
				}
				if count != tc.count {
					b.Fatalf("documents=%d, want %d", count, tc.count)
				}
			}
			consume()
			b.SetBytes(int64(len(tc.input)))
			b.ReportAllocs()
			b.ResetTimer()
			for b.Loop() {
				consume()
			}
		})
	}
}

func BenchmarkDOMStreamMetadata(b *testing.B) {
	const record = "{\"id\":123,\"name\":\"stream record\",\"values\":[1,2,3]}"
	input := []byte(strings.Repeat(record+"\n", 256))
	var parser dom.Parser
	consume := func() {
		stream := parser.ParseMany(input)
		count := 0
		for {
			_, err := stream.Next()
			if err == io.EOF {
				break
			}
			if err != nil {
				b.Fatal(err)
			}
			if stream.CurrentIndex() != count*(len(record)+1) ||
				len(stream.Source()) != len(record) {
				b.Fatal("incorrect stream metadata")
			}
			count++
		}
		if count != 256 {
			b.Fatalf("documents=%d, want 256", count)
		}
	}
	consume()
	b.SetBytes(int64(len(input)))
	b.ReportAllocs()
	b.ResetTimer()
	for b.Loop() {
		consume()
	}
}
