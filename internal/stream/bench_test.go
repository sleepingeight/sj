package stream

import (
	"strings"
	"testing"
)

// White-box microbenchmark comparing the split stages with the combined path.

func BenchmarkStreamSplitStages(b *testing.B) {
	input := []byte(
		strings.Repeat("{\"id\":123,\"name\":\"stream record\",\"values\":[1,2,3]}\n", 256),
	)
	splitters := []struct {
		name string
		run  func([]byte, []uint32, []int) Parts
	}{
		{"reference", func(input []byte, scratch []uint32, startScratch []int) Parts {
			docs, starts := SplitWhitespaceDocuments(input, startScratch)
			docs, starts, truncated, indexes := TruncateWhitespaceTail(input, docs, starts, scratch)
			return Parts{
				Documents:      docs,
				Starts:         starts,
				TruncatedBytes: truncated,
				Indexes:        indexes,
			}
		}},
		{"combined", func(input []byte, scratch []uint32, startScratch []int) Parts {
			return SplitStreamPartsReuse(input, WhitespaceDelimited, scratch, startScratch)
		}},
	}
	for _, splitter := range splitters {
		b.Run(splitter.name, func(b *testing.B) {
			parts := splitter.run(input, nil, nil)
			b.SetBytes(int64(len(input)))
			b.ReportAllocs()
			b.ResetTimer()
			for b.Loop() {
				parts = splitter.run(input, parts.Indexes, parts.Starts)
				if len(parts.Documents) != 256 || parts.TruncatedBytes != 0 {
					b.Fatal("incorrect split")
				}
			}
		})
	}
}
