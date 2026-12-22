package benchmarks

import (
	"encoding/json"
	"testing"

	"github.com/sleepingeight/sj/benchmarks/workload"
	"github.com/sleepingeight/sj/ondemand"
)

func BenchmarkTypedDecode(b *testing.B) {
	b.Run("From", func(b *testing.B) {
		b.Run("small", func(b *testing.B) {
			benchFrom[workload.SmallDoc](b, workload.Small())
		})
		ints, _ := workload.Ints()
		b.Run("ints", func(b *testing.B) { benchFrom[[]int64](b, ints) })
		floats, _ := workload.Floats()
		b.Run("floats", func(b *testing.B) { benchFrom[[]float64](b, floats) })
		strs, _ := workload.Strings()
		b.Run("strings", func(b *testing.B) { benchFrom[[]string](b, strs) })
		escaped, _ := workload.Escaped()
		b.Run("escaped", func(b *testing.B) { benchFrom[[]string](b, escaped) })
		records, _ := workload.Records()
		b.Run("records", func(b *testing.B) { benchFrom[[]workload.Record](b, records) })
		feed, _ := workload.FeedJSON()
		b.Run("feed", func(b *testing.B) { benchFrom[workload.Feed](b, feed) })
	})
	b.Run("Unmarshal", func(b *testing.B) {
		b.Run("small", func(b *testing.B) {
			benchUnmarshal[workload.SmallDoc](b, workload.Small())
		})
		ints, _ := workload.Ints()
		b.Run("ints", func(b *testing.B) { benchUnmarshal[[]int64](b, ints) })
		floats, _ := workload.Floats()
		b.Run("floats", func(b *testing.B) { benchUnmarshal[[]float64](b, floats) })
		strs, _ := workload.Strings()
		b.Run("strings", func(b *testing.B) { benchUnmarshal[[]string](b, strs) })
		escaped, _ := workload.Escaped()
		b.Run("escaped", func(b *testing.B) { benchUnmarshal[[]string](b, escaped) })
		records, _ := workload.Records()
		b.Run("records", func(b *testing.B) { benchUnmarshal[[]workload.Record](b, records) })
		feed, _ := workload.FeedJSON()
		b.Run("feed", func(b *testing.B) { benchUnmarshal[workload.Feed](b, feed) })
	})
	b.Run("Get", func(b *testing.B) {
		b.Run("small", func(b *testing.B) {
			benchGet[workload.SmallDoc](b, workload.Small())
		})
		ints, _ := workload.Ints()
		b.Run("ints", func(b *testing.B) { benchGet[[]int64](b, ints) })
		floats, _ := workload.Floats()
		b.Run("floats", func(b *testing.B) { benchGet[[]float64](b, floats) })
		strs, _ := workload.Strings()
		b.Run("strings", func(b *testing.B) { benchGet[[]string](b, strs) })
		escaped, _ := workload.Escaped()
		b.Run("escaped", func(b *testing.B) { benchGet[[]string](b, escaped) })
		records, _ := workload.Records()
		b.Run("records", func(b *testing.B) { benchGet[[]workload.Record](b, records) })
		feed, _ := workload.FeedJSON()
		b.Run("feed", func(b *testing.B) { benchGet[workload.Feed](b, feed) })
	})
	b.Run("FromPaddedWithParser", func(b *testing.B) {
		records, _ := workload.Records()
		b.Run("records", func(b *testing.B) {
			benchFromPaddedWithParser[[]workload.Record](b, records)
		})
		feed, _ := workload.FeedJSON()
		b.Run("feed", func(b *testing.B) {
			benchFromPaddedWithParser[workload.Feed](b, feed)
		})
	})
	b.Run("EncodingJSONUnmarshal", func(b *testing.B) {
		b.Run("small", func(b *testing.B) {
			benchStdUnmarshal[workload.SmallDoc](b, workload.Small())
		})
		ints, _ := workload.Ints()
		b.Run("ints", func(b *testing.B) { benchStdUnmarshal[[]int64](b, ints) })
		floats, _ := workload.Floats()
		b.Run("floats", func(b *testing.B) { benchStdUnmarshal[[]float64](b, floats) })
		strs, _ := workload.Strings()
		b.Run("strings", func(b *testing.B) { benchStdUnmarshal[[]string](b, strs) })
		escaped, _ := workload.Escaped()
		b.Run("escaped", func(b *testing.B) { benchStdUnmarshal[[]string](b, escaped) })
		records, _ := workload.Records()
		b.Run("records", func(b *testing.B) {
			benchStdUnmarshal[[]workload.Record](b, records)
		})
		feed, _ := workload.FeedJSON()
		b.Run("feed", func(b *testing.B) { benchStdUnmarshal[workload.Feed](b, feed) })
	})
}

func benchFrom[T any](b *testing.B, data []byte) {
	b.Helper()
	b.ReportAllocs()
	b.SetBytes(int64(len(data)))
	b.ResetTimer()
	var sink T
	for i := 0; i < b.N; i++ {
		v, err := ondemand.From[T](data)
		if err != nil {
			b.Fatal(err)
		}
		sink = v
	}
	sinkAny = sink
}

func benchUnmarshal[T any](b *testing.B, data []byte) {
	b.Helper()
	b.ReportAllocs()
	b.SetBytes(int64(len(data)))
	b.ResetTimer()
	var sink T
	for i := 0; i < b.N; i++ {
		var out T
		if err := ondemand.Unmarshal(data, &out); err != nil {
			b.Fatal(err)
		}
		sink = out
	}
	sinkAny = sink
}

func benchGet[T any](b *testing.B, data []byte) {
	b.Helper()
	padded := paddedCopy(data)
	var p ondemand.Parser
	p.Allocate(len(data), 0)
	doc, err := p.IteratePadded(padded)
	if err != nil {
		b.Fatal(err)
	}
	if _, err := ondemand.Get[T](doc.Root()); err != nil {
		b.Fatal(err)
	}
	b.ReportAllocs()
	b.SetBytes(int64(len(data)))
	b.ResetTimer()
	var sink T
	for i := 0; i < b.N; i++ {
		doc, err := p.IteratePadded(padded)
		if err != nil {
			b.Fatal(err)
		}
		v, err := ondemand.Get[T](doc.Root())
		if err != nil {
			b.Fatal(err)
		}
		sink = v
	}
	sinkAny = sink
}

func benchFromPaddedWithParser[T any](b *testing.B, data []byte) {
	b.Helper()
	padded := paddedCopy(data)
	var p ondemand.Parser
	p.Allocate(len(data), 0)
	if _, err := ondemand.FromPaddedWithParser[T](&p, padded); err != nil {
		b.Fatal(err)
	}
	b.ReportAllocs()
	b.SetBytes(int64(len(data)))
	b.ResetTimer()
	var sink T
	for i := 0; i < b.N; i++ {
		v, err := ondemand.FromPaddedWithParser[T](&p, padded)
		if err != nil {
			b.Fatal(err)
		}
		sink = v
	}
	sinkAny = sink
}

func benchStdUnmarshal[T any](b *testing.B, data []byte) {
	b.Helper()
	b.ReportAllocs()
	b.SetBytes(int64(len(data)))
	b.ResetTimer()
	var sink T
	for i := 0; i < b.N; i++ {
		var out T
		if err := json.Unmarshal(data, &out); err != nil {
			b.Fatal(err)
		}
		sink = out
	}
	sinkAny = sink
}
