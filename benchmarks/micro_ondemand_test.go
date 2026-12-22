package benchmarks

import (
	"testing"

	"github.com/sleepingeight/sj/ondemand"
)

// Non-canonical On-Demand microbenchmarks from the old flat port.

func BenchmarkODIterateTwitter(b *testing.B) {
	data := loadTwitter(b)
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		var p ondemand.Parser
		doc, err := p.Iterate(data)
		if err != nil {
			b.Fatal(err)
		}
		sinkAny = doc
	}
}

func BenchmarkODFieldAccess(b *testing.B) {
	data := loadTwitter(b)
	var p ondemand.Parser
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		doc, err := p.Iterate(data)
		if err != nil {
			b.Fatal(err)
		}
		obj, err := doc.Root().Object()
		if err != nil {
			b.Fatal(err)
		}
		st, err := obj.FindField("statuses")
		if err != nil {
			b.Fatal(err)
		}
		arr, err := st.Array()
		if err != nil {
			b.Fatal(err)
		}
		first, err := arr.At(0)
		if err != nil {
			b.Fatal(err)
		}
		fo, err := first.Object()
		if err != nil {
			b.Fatal(err)
		}
		tv, err := fo.FindField("text")
		if err != nil {
			b.Fatal(err)
		}
		s, err := tv.String()
		if err != nil {
			b.Fatal(err)
		}
		sinkAny = s
	}
}

// BenchmarkODIteratePaddedTwitter is the zero-copy padded iterate
// counterpart of BenchmarkODIterateTwitter, matching the C++
// iterate(padded_string_view) contract (fresh parser per iteration).
func BenchmarkODIteratePaddedTwitter(b *testing.B) {
	data := sjPadTwitter(b)
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		var p ondemand.Parser
		doc, err := p.IteratePadded(data)
		if err != nil {
			b.Fatal(err)
		}
		sinkAny = doc
	}
}

// BenchmarkODIterateReusePaddedTwitter is the padded iterate with a
// reused parser (stage 1 only, warm buffers), matching the C++
// iterate-reuse workload.
func BenchmarkODIterateReusePaddedTwitter(b *testing.B) {
	data := sjPadTwitter(b)
	var p ondemand.Parser
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		doc, err := p.IteratePadded(data)
		if err != nil {
			b.Fatal(err)
		}
		sinkAny = doc
	}
}

// BenchmarkODFieldAccessPadded mirrors BenchmarkODFieldAccess with a
// zero-copy padded iterate and a reused parser, matching the C++
// field-access workload.
func BenchmarkODFieldAccessPadded(b *testing.B) {
	data := sjPadTwitter(b)
	var p ondemand.Parser
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		doc, err := p.IteratePadded(data)
		if err != nil {
			b.Fatal(err)
		}
		obj, err := doc.Root().Object()
		if err != nil {
			b.Fatal(err)
		}
		st, err := obj.FindField("statuses")
		if err != nil {
			b.Fatal(err)
		}
		arr, err := st.Array()
		if err != nil {
			b.Fatal(err)
		}
		first, err := arr.At(0)
		if err != nil {
			b.Fatal(err)
		}
		fo, err := first.Object()
		if err != nil {
			b.Fatal(err)
		}
		tv, err := fo.FindField("text")
		if err != nil {
			b.Fatal(err)
		}
		s, err := tv.String()
		if err != nil {
			b.Fatal(err)
		}
		sinkAny = s
	}
}

// BenchmarkODValidatePaddedTwitter mirrors BenchmarkODValidateTwitter
// with a zero-copy padded iterate.
func BenchmarkODValidatePaddedTwitter(b *testing.B) {
	data := sjPadTwitter(b)
	var p ondemand.Parser
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		doc, err := p.IteratePadded(data)
		if err != nil {
			b.Fatal(err)
		}
		if err := doc.Validate(); err != nil {
			b.Fatal(err)
		}
	}
}

func BenchmarkODValidateTwitter(b *testing.B) {
	data := loadTwitter(b)
	var p ondemand.Parser
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		doc, err := p.Iterate(data)
		if err != nil {
			b.Fatal(err)
		}
		if err := doc.Validate(); err != nil {
			b.Fatal(err)
		}
	}
}

func BenchmarkODParseSmall(b *testing.B) {
	data := []byte(`{"name":"example","values":[1,2,3,4,5],"nested":{"a":true,"b":null},"f":3.14}`)
	var p ondemand.Parser
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		doc, err := p.Iterate(data)
		if err != nil {
			b.Fatal(err)
		}
		sinkAny = doc
	}
}

// The two large-random variants below have no C++ canonical row.

func BenchmarkLargeRandomSimdjsonOndemandRanges(b *testing.B) {
	ps := workloadBenchGetLargeRandomJSON()
	json := []byte(ps)
	var parser ondemand.Parser
	results := make([]workloadBenchPoint, 0, 1000000)
	b.SetBytes(int64(ps.Len()))
	b.ReportAllocs()
	var iterErr error
	callback := func(pointVal ondemand.Value) bool {
		coord, err := pointVal.Object()
		if err != nil {
			iterErr = err
			return false
		}
		xVal, err := coord.FindField("x")
		if err != nil {
			iterErr = err
			return false
		}
		x, err := xVal.Float64()
		if err != nil {
			iterErr = err
			return false
		}
		yVal, err := coord.FindField("y")
		if err != nil {
			iterErr = err
			return false
		}
		y, err := yVal.Float64()
		if err != nil {
			iterErr = err
			return false
		}
		zVal, err := coord.FindField("z")
		if err != nil {
			iterErr = err
			return false
		}
		z, err := zVal.Float64()
		if err != nil {
			iterErr = err
			return false
		}
		results = append(results, workloadBenchPoint{x: x, y: y, z: z})
		return true
	}
	for b.Loop() {
		results = results[:0]
		iterErr = nil
		doc, err := parser.IteratePadded(json)
		if err != nil {
			b.Fatal(err)
		}
		coordsVal, err := doc.Root().Array()
		if err != nil {
			b.Fatal(err)
		}
		if err := coordsVal.Range(callback); err != nil {
			b.Fatal(err)
		}
		if iterErr != nil {
			b.Fatal(iterErr)
		}
		workloadBenchSinkAny = results
	}
}

func BenchmarkLargeRandomSimdjsonOndemandUnordered(b *testing.B) {
	ps := workloadBenchGetLargeRandomJSON()
	json := []byte(ps)
	var parser ondemand.Parser
	results := make([]workloadBenchPoint, 0, 1000000)
	b.SetBytes(int64(ps.Len()))
	b.ReportAllocs()
	for b.Loop() {
		results = results[:0]
		doc, err := parser.IteratePadded(json)
		if err != nil {
			b.Fatal(err)
		}
		coordsVal, err := doc.Root().Array()
		if err != nil {
			b.Fatal(err)
		}
		for {
			pointVal, ok, err := coordsVal.Next()
			if err != nil {
				b.Fatal(err)
			}
			if !ok {
				break
			}
			coord, err := pointVal.Object()
			if err != nil {
				b.Fatal(err)
			}
			xVal, err := coord.FindFieldUnordered("x")
			if err != nil {
				b.Fatal(err)
			}
			x, err := xVal.Float64()
			if err != nil {
				b.Fatal(err)
			}
			yVal, err := coord.FindFieldUnordered("y")
			if err != nil {
				b.Fatal(err)
			}
			y, err := yVal.Float64()
			if err != nil {
				b.Fatal(err)
			}
			zVal, err := coord.FindFieldUnordered("z")
			if err != nil {
				b.Fatal(err)
			}
			z, err := zVal.Float64()
			if err != nil {
				b.Fatal(err)
			}
			results = append(results, workloadBenchPoint{x: x, y: y, z: z})
		}
		workloadBenchSinkAny = results
	}
}

func sjPadTwitter(b *testing.B) []byte {
	b.Helper()
	return benchPad(loadTwitter(b))
}
