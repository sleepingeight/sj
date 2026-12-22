package benchmarks

import (
	"io"
	"strconv"
	"strings"
	"sync"
	"testing"

	"github.com/sleepingeight/sj"
	"github.com/sleepingeight/sj/dom"
	"github.com/sleepingeight/sj/ondemand"
)

// Port of benchmark/bench_stream_formats.cpp. The C++ default parser is
// threaded, so only the single-threaded variants are measured.

const (
	coreBenchTargetBytes  = 128 * 1000 * 1000
	coreBenchSmallPayload = 16
	coreBenchLargePayload = 4096
	coreBenchBatchSize    = 1 << 20
)

type coreBenchStreamCase int

const (
	coreBenchStreamNDJSONSmall coreBenchStreamCase = iota
	coreBenchStreamNewlineSmall
	coreBenchStreamRFC7464Small
	coreBenchStreamCommaDelimitedSmall
	coreBenchStreamCommaDelimitedLarge
)

type coreBenchDataset struct {
	json  sj.PaddedString
	count int
}

func (d *coreBenchDataset) bytes() []byte { return d.json.Bytes() }
func (d *coreBenchDataset) size() int     { return d.json.Len() }

func coreBenchBuildDataset(which coreBenchStreamCase) *coreBenchDataset {
	small := which == coreBenchStreamNDJSONSmall ||
		which == coreBenchStreamNewlineSmall ||
		which == coreBenchStreamRFC7464Small ||
		which == coreBenchStreamCommaDelimitedSmall
	rfc := which == coreBenchStreamRFC7464Small
	comma := which == coreBenchStreamCommaDelimitedSmall ||
		which == coreBenchStreamCommaDelimitedLarge
	payloadSize := coreBenchLargePayload
	if small {
		payloadSize = coreBenchSmallPayload
	}
	count := coreBenchTargetBytes / (payloadSize + 48)
	payload := strings.Repeat("x", payloadSize)
	var sb strings.Builder
	sb.Grow(count * (payloadSize + 64))
	for i := range count {
		if rfc {
			sb.WriteByte(0x1e)
		}
		if comma && i > 0 {
			sb.WriteByte(',')
		}
		sb.WriteString(`{"id":`)
		sb.WriteString(strconv.Itoa(i))
		sb.WriteString(`,"name":"aaaaaaaa","payload":"`)
		sb.WriteString(payload)
		sb.WriteString(`","flag":true}`)
		if !comma {
			sb.WriteByte('\n')
		}
	}
	return &coreBenchDataset{
		json:  sj.NewPaddedString([]byte(sb.String())),
		count: count,
	}
}

var (
	coreBenchNDJSONSmallOnce sync.Once
	coreBenchNDJSONSmall     *coreBenchDataset
	coreBenchCommaSmallOnce  sync.Once
	coreBenchCommaSmall      *coreBenchDataset
	coreBenchCommaLargeOnce  sync.Once
	coreBenchCommaLarge      *coreBenchDataset
	coreBenchSpacedPlainOnce sync.Once
	coreBenchSpacedPlain     *coreBenchDataset
	coreBenchSpacedCommaOnce sync.Once
	coreBenchSpacedComma     *coreBenchDataset
)

func coreBenchGetDataset(which coreBenchStreamCase) *coreBenchDataset {
	switch which {
	case coreBenchStreamNDJSONSmall, coreBenchStreamNewlineSmall:
		coreBenchNDJSONSmallOnce.Do(func() {
			coreBenchNDJSONSmall = coreBenchBuildDataset(coreBenchStreamNDJSONSmall)
		})
		return coreBenchNDJSONSmall
	case coreBenchStreamCommaDelimitedSmall:
		coreBenchCommaSmallOnce.Do(func() {
			coreBenchCommaSmall = coreBenchBuildDataset(coreBenchStreamCommaDelimitedSmall)
		})
		return coreBenchCommaSmall
	case coreBenchStreamCommaDelimitedLarge:
		coreBenchCommaLargeOnce.Do(func() {
			coreBenchCommaLarge = coreBenchBuildDataset(coreBenchStreamCommaDelimitedLarge)
		})
		return coreBenchCommaLarge
	default:
		coreBenchNDJSONSmallOnce.Do(func() {
			coreBenchNDJSONSmall = coreBenchBuildDataset(coreBenchStreamNDJSONSmall)
		})
		return coreBenchNDJSONSmall
	}
}

// coreBenchStreamFormat returns an On-Demand format. dom.StreamFormat is
// an alias of the same underlying type, so the DOM benchmarks reuse it.
func coreBenchStreamFormat(which coreBenchStreamCase) ondemand.StreamFormat {
	switch which {
	case coreBenchStreamNewlineSmall:
		return ondemand.NewlineDelimited
	case coreBenchStreamRFC7464Small:
		return ondemand.JSONSequence
	case coreBenchStreamCommaDelimitedSmall, coreBenchStreamCommaDelimitedLarge:
		return ondemand.CommaDelimited
	default:
		return ondemand.WhitespaceDelimited
	}
}

func coreBenchBenchOndemand(b *testing.B, which coreBenchStreamCase) {
	dataset := coreBenchGetDataset(which)
	format := coreBenchStreamFormat(which)
	var parser ondemand.Parser
	b.ReportAllocs()
	b.SetBytes(int64(dataset.size()))
	b.ResetTimer()
	for b.Loop() {
		stream := parser.IterateManyWithFormatAndBatchSize(
			dataset.bytes(),
			format,
			coreBenchBatchSize,
		)
		var sum uint64
		for {
			doc, err := stream.Next()
			if err == io.EOF {
				break
			}
			if err != nil {
				b.Fatal(err)
			}
			object, err := doc.Root().Object()
			if err != nil {
				b.Fatal(err)
			}
			idValue, err := object.Find("id")
			if err != nil {
				b.Fatal(err)
			}
			id, err := idValue.Uint64()
			if err != nil {
				b.Fatal(err)
			}
			sum += id
		}
		coreBenchSinkUint = sum
	}
}

func BenchmarkBenchOndemandStreamCaseNdjsonSmallFalse(b *testing.B) {
	coreBenchBenchOndemand(b, coreBenchStreamNDJSONSmall)
}

func BenchmarkBenchOndemandStreamCaseNewlineSmallFalse(b *testing.B) {
	coreBenchBenchOndemand(b, coreBenchStreamNewlineSmall)
}

func BenchmarkBenchOndemandStreamCaseCommaDelimitedSmallFalse(b *testing.B) {
	coreBenchBenchOndemand(b, coreBenchStreamCommaDelimitedSmall)
}

func BenchmarkBenchOndemandStreamCaseCommaDelimitedLargeFalse(b *testing.B) {
	coreBenchBenchOndemand(b, coreBenchStreamCommaDelimitedLarge)
}

func coreBenchBenchSliced(b *testing.B, which coreBenchStreamCase) {
	dataset := coreBenchGetDataset(which)
	format := coreBenchStreamFormat(which)
	view := dataset.json.View()
	b.ReportAllocs()
	b.SetBytes(int64(dataset.size()))
	b.ResetTimer()
	for b.Loop() {
		var parser ondemand.Parser
		var sum uint64
		for i := 0; i*coreBenchBatchSize < view.Len(); i++ {
			piece := sj.SliceAt(view, '\n', coreBenchBatchSize, i)
			if piece.Len() == 0 {
				continue
			}
			stream := parser.IterateManyWithFormatAndBatchSize(piece.Bytes(), format, piece.Len())
			for {
				doc, err := stream.Next()
				if err == io.EOF {
					break
				}
				if err != nil {
					b.Fatal(err)
				}
				idValue, err := doc.FindFieldUnordered("id")
				if err != nil {
					b.Fatal(err)
				}
				id, err := idValue.Uint64()
				if err != nil {
					b.Fatal(err)
				}
				sum += id
			}
		}
		coreBenchSinkUint = sum
	}
}

func BenchmarkBenchSlicedStreamCaseNdjsonSmall(b *testing.B) {
	coreBenchBenchSliced(b, coreBenchStreamNDJSONSmall)
}

func BenchmarkBenchSlicedStreamCaseNewlineSmall(b *testing.B) {
	coreBenchBenchSliced(b, coreBenchStreamNewlineSmall)
}

func coreBenchBuildSpacedDataset(withComma bool) *coreBenchDataset {
	const count = 1000000
	payload := strings.Repeat("x", coreBenchSmallPayload)
	var sb strings.Builder
	sb.Grow(count * 80)
	for i := range count {
		if i > 0 && withComma {
			sb.WriteByte(',')
		}
		spaces := 1 + (i*7)%40
		for j := range spaces {
			if j%8 == 7 {
				sb.WriteByte('\n')
			} else {
				sb.WriteByte(' ')
			}
		}
		sb.WriteString(`{"id":`)
		sb.WriteString(strconv.Itoa(i))
		sb.WriteString(`,"name":"aaaaaaaa","payload":"`)
		sb.WriteString(payload)
		sb.WriteString(`","flag":true}`)
	}
	return &coreBenchDataset{
		json:  sj.NewPaddedString([]byte(sb.String())),
		count: count,
	}
}

func coreBenchGetSpacedDataset(comma bool) *coreBenchDataset {
	if comma {
		coreBenchSpacedCommaOnce.Do(func() {
			coreBenchSpacedComma = coreBenchBuildSpacedDataset(true)
		})
		return coreBenchSpacedComma
	}
	coreBenchSpacedPlainOnce.Do(func() {
		coreBenchSpacedPlain = coreBenchBuildSpacedDataset(false)
	})
	return coreBenchSpacedPlain
}

func coreBenchBenchSpacedOndemand(b *testing.B, comma bool) {
	dataset := coreBenchGetSpacedDataset(comma)
	format := ondemand.WhitespaceDelimited
	if comma {
		format = ondemand.CommaDelimited
	}
	b.ReportAllocs()
	b.SetBytes(int64(dataset.size()))
	for _, batchSize := range []int{4096, 1 << 20} {
		b.Run(strconv.Itoa(batchSize), func(b *testing.B) {
			var parser ondemand.Parser
			b.ReportAllocs()
			b.SetBytes(int64(dataset.size()))
			b.ResetTimer()
			for b.Loop() {
				stream := parser.IterateManyWithFormatAndBatchSize(
					dataset.bytes(),
					format,
					batchSize,
				)
				var sum uint64
				count := 0
				for {
					doc, err := stream.Next()
					if err == io.EOF {
						break
					}
					if err != nil {
						b.Fatal(err)
					}
					idValue, err := doc.FindFieldUnordered("id")
					if err != nil {
						b.Fatal(err)
					}
					id, err := idValue.Uint64()
					if err != nil {
						b.Fatal(err)
					}
					sum += id
					count++
				}
				if count != dataset.count {
					b.Fatalf("wrong number of documents: got %d, want %d", count, dataset.count)
				}
				coreBenchSinkUint = sum
			}
		})
	}
}

func BenchmarkBenchSpacedOndemandFalse(b *testing.B) {
	coreBenchBenchSpacedOndemand(b, false)
}

func BenchmarkBenchSpacedOndemandTrue(b *testing.B) {
	coreBenchBenchSpacedOndemand(b, true)
}

func coreBenchBenchSpacedDOM(b *testing.B, comma bool) {
	dataset := coreBenchGetSpacedDataset(comma)
	format := dom.StreamFormat(ondemand.WhitespaceDelimited)
	if comma {
		format = dom.StreamFormat(ondemand.CommaDelimited)
	}
	b.ReportAllocs()
	b.SetBytes(int64(dataset.size()))
	for _, batchSize := range []int{4096, 1 << 20} {
		b.Run(strconv.Itoa(batchSize), func(b *testing.B) {
			var parser dom.Parser
			b.ReportAllocs()
			b.SetBytes(int64(dataset.size()))
			b.ResetTimer()
			for b.Loop() {
				stream := parser.ParseManyWithFormatAndBatchSize(dataset.bytes(), format, batchSize)
				var sum uint64
				count := 0
				for {
					doc, err := stream.Next()
					if err == io.EOF {
						break
					}
					if err != nil {
						b.Fatal(err)
					}
					idEl, err := doc.Get("id")
					if err != nil {
						b.Fatal(err)
					}
					id, err := idEl.Uint64()
					if err != nil {
						b.Fatal(err)
					}
					sum += id
					count++
				}
				if count != dataset.count {
					b.Fatalf("wrong number of documents: got %d, want %d", count, dataset.count)
				}
				coreBenchSinkUint = sum
			}
		})
	}
}

func BenchmarkBenchSpacedDomFalse(b *testing.B) {
	coreBenchBenchSpacedDOM(b, false)
}

func BenchmarkBenchSpacedDomTrue(b *testing.B) {
	coreBenchBenchSpacedDOM(b, true)
}
