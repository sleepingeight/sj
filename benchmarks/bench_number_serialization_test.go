package benchmarks

import (
	"testing"

	"github.com/sleepingeight/sj/builder"
)

// Port of benchmark/bench_number_serialization.cpp.

func smallBenchAppendFloat64(b *testing.B, values []float64) {
	b.Helper()
	var sb builder.Builder
	var outputBytes int
	b.ReportAllocs()
	b.ResetTimer()
	for iter := 0; iter < b.N; iter++ {
		sb.Reset()
		for _, v := range values {
			sb.AppendFloat64(v)
			sb.AppendComma()
		}
		out, err := sb.Bytes()
		if err != nil {
			b.Fatalf("builder failed: %v", err)
		}
		smallBenchBytesSink = out
		outputBytes = len(out)
	}
	b.SetBytes(int64(outputBytes))
}

func smallBenchAppendFloat32(b *testing.B, values []float32) {
	b.Helper()
	var sb builder.Builder
	var outputBytes int
	b.ReportAllocs()
	b.ResetTimer()
	for iter := 0; iter < b.N; iter++ {
		sb.Reset()
		for _, v := range values {
			sb.AppendFloat32(v)
			sb.AppendComma()
		}
		out, err := sb.Bytes()
		if err != nil {
			b.Fatalf("builder failed: %v", err)
		}
		smallBenchBytesSink = out
		outputBytes = len(out)
	}
	b.SetBytes(int64(outputBytes))
}

func smallBenchAppendInt64(b *testing.B, values []int64) {
	b.Helper()
	var sb builder.Builder
	var outputBytes int
	b.ReportAllocs()
	b.ResetTimer()
	for iter := 0; iter < b.N; iter++ {
		sb.Reset()
		for _, v := range values {
			sb.AppendInt64(v)
			sb.AppendComma()
		}
		out, err := sb.Bytes()
		if err != nil {
			b.Fatalf("builder failed: %v", err)
		}
		smallBenchBytesSink = out
		outputBytes = len(out)
	}
	b.SetBytes(int64(outputBytes))
}

func smallBenchAppendUint64(b *testing.B, values []uint64) {
	b.Helper()
	var sb builder.Builder
	var outputBytes int
	b.ReportAllocs()
	b.ResetTimer()
	for iter := 0; iter < b.N; iter++ {
		sb.Reset()
		for _, v := range values {
			sb.AppendUint64(v)
			sb.AppendComma()
		}
		out, err := sb.Bytes()
		if err != nil {
			b.Fatalf("builder failed: %v", err)
		}
		smallBenchBytesSink = out
		outputBytes = len(out)
	}
	b.SetBytes(int64(outputBytes))
}

func BenchmarkAppendDoublePrices(b *testing.B) {
	smallBenchAppendFloat64(b, smallBenchMakeDoubles("prices"))
}
func BenchmarkAppendDoubleIntegers(b *testing.B) {
	smallBenchAppendFloat64(b, smallBenchMakeDoubles("integers"))
}
func BenchmarkAppendDoubleShortDecimals(b *testing.B) {
	smallBenchAppendFloat64(b, smallBenchMakeDoubles("short_decimals"))
}
func BenchmarkAppendDoubleCoordinates(b *testing.B) {
	smallBenchAppendFloat64(b, smallBenchMakeDoubles("coordinates"))
}
func BenchmarkAppendDoubleUnitInterval(b *testing.B) {
	smallBenchAppendFloat64(b, smallBenchMakeDoubles("unit_interval"))
}
func BenchmarkAppendDoubleRandomBits(b *testing.B) {
	smallBenchAppendFloat64(b, smallBenchMakeDoubles("random_bits"))
}
func BenchmarkAppendFloatPrices(b *testing.B) {
	doubles := smallBenchMakeDoubles("prices")
	values := make([]float32, len(doubles))
	for i, d := range doubles {
		values[i] = float32(d)
	}
	smallBenchAppendFloat32(b, values)
}
func BenchmarkAppendInt6412Digits(b *testing.B) {
	smallBenchAppendInt64(b, smallBenchMakeInt64(1, 2))
}
func BenchmarkAppendInt6434Digits(b *testing.B) {
	smallBenchAppendInt64(b, smallBenchMakeInt64(3, 4))
}
func BenchmarkAppendInt6458Digits(b *testing.B) {
	smallBenchAppendInt64(b, smallBenchMakeInt64(5, 8))
}
func BenchmarkAppendInt64912Digits(b *testing.B) {
	smallBenchAppendInt64(b, smallBenchMakeInt64(9, 12))
}
func BenchmarkAppendInt641319Digits(b *testing.B) {
	smallBenchAppendInt64(b, smallBenchMakeInt64(13, 19))
}
func BenchmarkAppendInt64119Digits(b *testing.B) {
	smallBenchAppendInt64(b, smallBenchMakeInt64(1, 19))
}
func BenchmarkAppendUint6420Digits(b *testing.B) {
	smallBenchAppendUint64(b, smallBenchMakeUint64Full())
}
