package benchmarks

import (
	"testing"

	"github.com/sleepingeight/sj"
	"github.com/sleepingeight/sj/ondemand"
)

// Port of benchmark/bench_vector_deserialize.cpp.

func deserBenchRunVector[T any](b *testing.B, kind string, n int, sink *[]T) {
	b.Helper()
	data := deserBenchMakeArray(kind, n)
	// bench_vector_deserialize.cpp: padded input prepared once, parser reused,
	// and the document is stack storage. IterateIntoPadded reuses both the
	// parser scratch and the Document backing iterator.
	padded := sj.Pad(string(data))
	var parser ondemand.Parser
	var doc ondemand.Document
	b.SetBytes(int64(len(data)))
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		var out []T
		if _, err := parser.IterateIntoPadded(&doc, padded); err != nil {
			b.Fatal(err)
		}
		if err := ondemand.Decode(doc.Root(), &out); err != nil {
			b.Fatal(err)
		}
		*sink = out
	}
}

func deserBenchRunAlternating[T any](b *testing.B, kind string, sinkBig *[]T, sinkSmall *[]T) {
	b.Helper()
	large := deserBenchMakeArray(kind, 30000)
	small := deserBenchMakeArray(kind, 1)
	largePadded := sj.Pad(string(large))
	smallPadded := sj.Pad(string(small))
	var parser ondemand.Parser
	var doc ondemand.Document
	b.SetBytes(int64(len(large) + len(small)))
	b.ReportAllocs()
	b.ResetTimer()
	capacity := 0
	for i := 0; i < b.N; i++ {
		var bigOut, smallOut []T
		if _, err := parser.IterateIntoPadded(&doc, largePadded); err != nil {
			b.Fatal(err)
		}
		if err := ondemand.Decode(doc.Root(), &bigOut); err != nil {
			b.Fatal(err)
		}
		if _, err := parser.IterateIntoPadded(&doc, smallPadded); err != nil {
			b.Fatal(err)
		}
		if err := ondemand.Decode(doc.Root(), &smallOut); err != nil {
			b.Fatal(err)
		}
		*sinkBig = bigOut
		*sinkSmall = smallOut
		capacity = cap(smallOut)
	}
	b.ReportMetric(float64(capacity), "capacity")
}

func BenchmarkInt641(b *testing.B) {
	deserBenchRunVector[int64](b, "int64", 1, &deserBenchSinkInt64Slice)
}

func BenchmarkInt6416(b *testing.B) {
	deserBenchRunVector[int64](b, "int64", 16, &deserBenchSinkInt64Slice)
}

func BenchmarkInt641000(b *testing.B) {
	deserBenchRunVector[int64](b, "int64", 1000, &deserBenchSinkInt64Slice)
}

func BenchmarkInt6430000(b *testing.B) {
	deserBenchRunVector[int64](b, "int64", 30000, &deserBenchSinkInt64Slice)
}

func BenchmarkAlternatingInt64(b *testing.B) {
	deserBenchRunAlternating[int64](
		b,
		"int64",
		&deserBenchSinkInt64Slice,
		&deserBenchSinkInt64Small,
	)
}

func BenchmarkDouble1(b *testing.B) {
	deserBenchRunVector[float64](b, "double", 1, &deserBenchSinkFloat64Slice)
}

func BenchmarkDouble16(b *testing.B) {
	deserBenchRunVector[float64](b, "double", 16, &deserBenchSinkFloat64Slice)
}

func BenchmarkDouble1000(b *testing.B) {
	deserBenchRunVector[float64](b, "double", 1000, &deserBenchSinkFloat64Slice)
}

func BenchmarkDouble30000(b *testing.B) {
	deserBenchRunVector[float64](b, "double", 30000, &deserBenchSinkFloat64Slice)
}

func BenchmarkAlternatingDouble(b *testing.B) {
	deserBenchRunAlternating[float64](
		b,
		"double",
		&deserBenchSinkFloat64Slice,
		&deserBenchSinkFloat64Small,
	)
}

func BenchmarkString1(b *testing.B) {
	deserBenchRunVector[string](b, "string", 1, &deserBenchSinkStringSlice)
}

func BenchmarkString16(b *testing.B) {
	deserBenchRunVector[string](b, "string", 16, &deserBenchSinkStringSlice)
}

func BenchmarkString1000(b *testing.B) {
	deserBenchRunVector[string](b, "string", 1000, &deserBenchSinkStringSlice)
}

func BenchmarkString30000(b *testing.B) {
	deserBenchRunVector[string](b, "string", 30000, &deserBenchSinkStringSlice)
}

func BenchmarkAlternatingString(b *testing.B) {
	deserBenchRunAlternating[string](
		b,
		"string",
		&deserBenchSinkStringSlice,
		&deserBenchSinkStringSmall,
	)
}

func BenchmarkPoint1(b *testing.B) {
	deserBenchRunVector[deserBenchPoint](b, "point", 1, &deserBenchSinkPointSlice)
}

func BenchmarkPoint16(b *testing.B) {
	deserBenchRunVector[deserBenchPoint](b, "point", 16, &deserBenchSinkPointSlice)
}

func BenchmarkPoint1000(b *testing.B) {
	deserBenchRunVector[deserBenchPoint](b, "point", 1000, &deserBenchSinkPointSlice)
}

func BenchmarkPoint30000(b *testing.B) {
	deserBenchRunVector[deserBenchPoint](b, "point", 30000, &deserBenchSinkPointSlice)
}

func BenchmarkAlternatingPoint(b *testing.B) {
	deserBenchRunAlternating[deserBenchPoint](
		b,
		"point",
		&deserBenchSinkPointSlice,
		&deserBenchSinkPointSmall,
	)
}

func BenchmarkIngredient1(b *testing.B) {
	deserBenchRunVector[deserBenchIngredient](b, "ingredient", 1, &deserBenchSinkIngredientSlice)
}

func BenchmarkIngredient16(b *testing.B) {
	deserBenchRunVector[deserBenchIngredient](b, "ingredient", 16, &deserBenchSinkIngredientSlice)
}

func BenchmarkIngredient1000(b *testing.B) {
	deserBenchRunVector[deserBenchIngredient](b, "ingredient", 1000, &deserBenchSinkIngredientSlice)
}

func BenchmarkIngredient30000(b *testing.B) {
	deserBenchRunVector[deserBenchIngredient](
		b,
		"ingredient",
		30000,
		&deserBenchSinkIngredientSlice,
	)
}

func BenchmarkAlternatingIngredient(b *testing.B) {
	deserBenchRunAlternating[deserBenchIngredient](
		b,
		"ingredient",
		&deserBenchSinkIngredientSlice,
		&deserBenchSinkIngredientSmall,
	)
}

func BenchmarkVectorInt641(b *testing.B) {
	deserBenchRunVector[[]int64](b, "vector_int64", 1, &deserBenchSinkVectorInt64Slice)
}

func BenchmarkVectorInt6416(b *testing.B) {
	deserBenchRunVector[[]int64](b, "vector_int64", 16, &deserBenchSinkVectorInt64Slice)
}

func BenchmarkVectorInt641000(b *testing.B) {
	deserBenchRunVector[[]int64](b, "vector_int64", 1000, &deserBenchSinkVectorInt64Slice)
}

func BenchmarkVectorInt6430000(b *testing.B) {
	deserBenchRunVector[[]int64](b, "vector_int64", 30000, &deserBenchSinkVectorInt64Slice)
}

func BenchmarkAlternatingVectorInt64(b *testing.B) {
	deserBenchRunAlternating[[]int64](
		b,
		"vector_int64",
		&deserBenchSinkVectorInt64Slice,
		&deserBenchSinkVectorInt64Small,
	)
}
