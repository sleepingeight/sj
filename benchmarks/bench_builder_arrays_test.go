package benchmarks

import (
	"math"
	"math/rand"
	"strconv"
	"testing"

	"github.com/sleepingeight/sj/builder"
)

// Benchmarks in this file mirror benchmark/bench_builder_arrays.cpp.
// Dataset names, modes, and sizes match the C++ RegisterBenchmark keys.
func builderBenchRNG(seed int64) *rand.Rand {
	return rand.New(rand.NewSource(seed))
}

func builderBenchMakeSigned[T ~int32 | ~int64](seed, maxBits uint64, n int, small bool) []T {
	rng := newMT19937_64(seed)
	out := make([]T, n)
	for i := range out {
		bits := rng.next()
		if small {
			out[i] = T(bits % 100)
			continue
		}
		width := uint(rng.next()%maxBits) + 1
		v := bits
		if width < 64 {
			v = bits & ((uint64(1) << width) - 1)
		}
		v >>= 1
		if bits&1 != 0 {
			out[i] = -T(v)
		} else {
			out[i] = T(v)
		}
	}
	return out
}

func builderBenchMakeUnsigned[T ~uint16 | ~uint64](seed, maxBits uint64, n int, small bool) []T {
	rng := newMT19937_64(seed)
	out := make([]T, n)
	for i := range out {
		bits := rng.next()
		if small {
			out[i] = T(bits % 100)
			continue
		}
		width := uint(rng.next()%maxBits) + 1
		v := bits
		if width < 64 {
			v = bits & ((uint64(1) << width) - 1)
		}
		out[i] = T(v)
	}
	return out
}

func builderBenchFloats(seed int64, n int, prices bool) []float64 {
	rng := builderBenchRNG(seed)
	out := make([]float64, n)
	for i := range out {
		if prices {
			out[i] = float64(rng.Intn(100000)) / 100.0
			continue
		}
		for {
			bits := rng.Uint64()
			f := math.Float64frombits(bits)
			if !math.IsNaN(f) && !math.IsInf(f, 0) {
				out[i] = f
				break
			}
		}
	}
	return out
}

func builderBenchFloat32s(seed int64, n int) []float32 {
	rng := builderBenchRNG(seed)
	out := make([]float32, n)
	for i := range out {
		out[i] = float32(float64(rng.Intn(100000)) / 100.0)
	}
	return out
}

func builderBenchStrings(seed int64, n int, kind string) []string {
	rng := builderBenchRNG(seed)
	out := make([]string, n)
	letters := []byte("abcdefghijklmnopqrstuvwxyz")
	for i := range out {
		switch kind {
		case "short":
			out[i] = "hello-world-" + strconv.Itoa(i)
		case "64B", "400B":
			l := 64
			if kind == "400B" {
				l = 400
			}
			buf := make([]byte, l)
			for j := range buf {
				buf[j] = letters[rng.Intn(len(letters))]
			}
			out[i] = string(buf)
		case "escaped":
			buf := make([]byte, 16)
			for j := range buf {
				buf[j] = letters[rng.Intn(len(letters))]
			}
			if rng.Intn(10) == 0 {
				buf[3] = '"'
				buf[11] = '\n'
			}
			out[i] = string(buf)
		}
	}
	return out
}

func builderBenchRunU16(b *testing.B, data []uint16, mode string) {
	b.Helper()
	var sinkBytes []byte
	appendAll := func(sb *builder.Builder) {
		sb.AppendUint16s(data)
	}
	switch mode {
	case "builder_reuse":
		var sb builder.Builder
		for b.Loop() {
			sb.Reset()
			appendAll(&sb)
			out, err := sb.Bytes()
			if err != nil {
				b.Fatal(err)
			}
			sinkBytes = out
		}
	case "builder_fresh":
		for b.Loop() {
			var sb builder.Builder
			appendAll(&sb)
			out, err := sb.Bytes()
			if err != nil {
				b.Fatal(err)
			}
			sinkBytes = out
		}
	case "to_json_fresh":
		for b.Loop() {
			out, err := builder.ToJSON(data)
			if err != nil {
				b.Fatal(err)
			}
			sinkBytes = out
		}
	case "to_json_reuse":
		for b.Loop() {
			out, err := builder.ToJSONInto(sinkBytes[:0], data)
			if err != nil {
				b.Fatal(err)
			}
			sinkBytes = out
		}
	}
	builderBenchSinkBytes = sinkBytes
	b.SetBytes(int64(len(sinkBytes)))
}

func builderBenchRunI32(b *testing.B, data []int32, mode string) {
	b.Helper()
	var sinkBytes []byte
	appendAll := func(sb *builder.Builder) {
		sb.AppendInt32s(data)
	}
	switch mode {
	case "builder_reuse":
		var sb builder.Builder
		for b.Loop() {
			sb.Reset()
			appendAll(&sb)
			out, err := sb.Bytes()
			if err != nil {
				b.Fatal(err)
			}
			sinkBytes = out
		}
	case "builder_fresh":
		for b.Loop() {
			var sb builder.Builder
			appendAll(&sb)
			out, err := sb.Bytes()
			if err != nil {
				b.Fatal(err)
			}
			sinkBytes = out
		}
	case "to_json_fresh":
		for b.Loop() {
			out, err := builder.ToJSON(data)
			if err != nil {
				b.Fatal(err)
			}
			sinkBytes = out
		}
	case "to_json_reuse":
		for b.Loop() {
			out, err := builder.ToJSONInto(sinkBytes[:0], data)
			if err != nil {
				b.Fatal(err)
			}
			sinkBytes = out
		}
	}
	builderBenchSinkBytes = sinkBytes
	b.SetBytes(int64(len(sinkBytes)))
}

func builderBenchRunI64(b *testing.B, data []int64, mode string) {
	b.Helper()
	var sinkBytes []byte
	appendAll := func(sb *builder.Builder) {
		sb.AppendInt64s(data)
	}
	switch mode {
	case "builder_reuse":
		var sb builder.Builder
		for b.Loop() {
			sb.Reset()
			appendAll(&sb)
			out, err := sb.Bytes()
			if err != nil {
				b.Fatal(err)
			}
			sinkBytes = out
		}
	case "builder_fresh":
		for b.Loop() {
			var sb builder.Builder
			appendAll(&sb)
			out, err := sb.Bytes()
			if err != nil {
				b.Fatal(err)
			}
			sinkBytes = out
		}
	case "to_json_fresh":
		for b.Loop() {
			out, err := builder.ToJSON(data)
			if err != nil {
				b.Fatal(err)
			}
			sinkBytes = out
		}
	case "to_json_reuse":
		for b.Loop() {
			out, err := builder.ToJSONInto(sinkBytes[:0], data)
			if err != nil {
				b.Fatal(err)
			}
			sinkBytes = out
		}
	}
	builderBenchSinkBytes = sinkBytes
	b.SetBytes(int64(len(sinkBytes)))
}

func builderBenchRunU64(b *testing.B, data []uint64, mode string) {
	b.Helper()
	var sinkBytes []byte
	appendAll := func(sb *builder.Builder) {
		sb.AppendUint64s(data)
	}
	switch mode {
	case "builder_reuse":
		var sb builder.Builder
		for b.Loop() {
			sb.Reset()
			appendAll(&sb)
			out, err := sb.Bytes()
			if err != nil {
				b.Fatal(err)
			}
			sinkBytes = out
		}
	case "builder_fresh":
		for b.Loop() {
			var sb builder.Builder
			appendAll(&sb)
			out, err := sb.Bytes()
			if err != nil {
				b.Fatal(err)
			}
			sinkBytes = out
		}
	case "to_json_fresh":
		for b.Loop() {
			out, err := builder.ToJSON(data)
			if err != nil {
				b.Fatal(err)
			}
			sinkBytes = out
		}
	case "to_json_reuse":
		for b.Loop() {
			out, err := builder.ToJSONInto(sinkBytes[:0], data)
			if err != nil {
				b.Fatal(err)
			}
			sinkBytes = out
		}
	}
	builderBenchSinkBytes = sinkBytes
	b.SetBytes(int64(len(sinkBytes)))
}

func builderBenchRunF64(b *testing.B, data []float64, mode string) {
	b.Helper()
	var sinkBytes []byte
	switch mode {
	case "builder_reuse":
		var sb builder.Builder
		for b.Loop() {
			sb.Reset()
			sb.StartArray()
			for _, v := range data {
				sb.AppendFloat64(v)
			}
			sb.EndArray()
			out, err := sb.Bytes()
			if err != nil {
				b.Fatal(err)
			}
			sinkBytes = out
		}
	case "builder_fresh":
		for b.Loop() {
			var sb builder.Builder
			sb.StartArray()
			for _, v := range data {
				sb.AppendFloat64(v)
			}
			sb.EndArray()
			out, err := sb.Bytes()
			if err != nil {
				b.Fatal(err)
			}
			sinkBytes = out
		}
	case "to_json_fresh":
		for b.Loop() {
			out, err := builder.ToJSON(data)
			if err != nil {
				b.Fatal(err)
			}
			sinkBytes = out
		}
	case "to_json_reuse":
		for b.Loop() {
			out, err := builder.ToJSONInto(sinkBytes[:0], data)
			if err != nil {
				b.Fatal(err)
			}
			sinkBytes = out
		}
	}
	builderBenchSinkBytes = sinkBytes
	b.SetBytes(int64(len(sinkBytes)))
}

func builderBenchRunF32(b *testing.B, data []float32, mode string) {
	b.Helper()
	var sinkBytes []byte
	switch mode {
	case "builder_reuse":
		var sb builder.Builder
		for b.Loop() {
			sb.Reset()
			sb.StartArray()
			for _, v := range data {
				sb.AppendFloat32(v)
			}
			sb.EndArray()
			out, err := sb.Bytes()
			if err != nil {
				b.Fatal(err)
			}
			sinkBytes = out
		}
	case "builder_fresh":
		for b.Loop() {
			var sb builder.Builder
			sb.StartArray()
			for _, v := range data {
				sb.AppendFloat32(v)
			}
			sb.EndArray()
			out, err := sb.Bytes()
			if err != nil {
				b.Fatal(err)
			}
			sinkBytes = out
		}
	case "to_json_fresh":
		for b.Loop() {
			out, err := builder.ToJSON(data)
			if err != nil {
				b.Fatal(err)
			}
			sinkBytes = out
		}
	case "to_json_reuse":
		for b.Loop() {
			out, err := builder.ToJSONInto(sinkBytes[:0], data)
			if err != nil {
				b.Fatal(err)
			}
			sinkBytes = out
		}
	}
	builderBenchSinkBytes = sinkBytes
	b.SetBytes(int64(len(sinkBytes)))
}

func builderBenchRunStr(b *testing.B, data []string, mode string) {
	b.Helper()
	var sinkBytes []byte
	switch mode {
	case "builder_reuse":
		var sb builder.Builder
		for b.Loop() {
			sb.Reset()
			sb.AppendStrings(data)
			out, err := sb.Bytes()
			if err != nil {
				b.Fatal(err)
			}
			sinkBytes = out
		}
	case "builder_fresh":
		for b.Loop() {
			var sb builder.Builder
			sb.AppendStrings(data)
			out, err := sb.Bytes()
			if err != nil {
				b.Fatal(err)
			}
			sinkBytes = out
		}
	case "to_json_fresh":
		for b.Loop() {
			out, err := builder.ToJSON(data)
			if err != nil {
				b.Fatal(err)
			}
			sinkBytes = out
		}
	case "to_json_reuse":
		for b.Loop() {
			out, err := builder.ToJSONInto(sinkBytes[:0], data)
			if err != nil {
				b.Fatal(err)
			}
			sinkBytes = out
		}
	}
	builderBenchSinkBytes = sinkBytes
	b.SetBytes(int64(len(sinkBytes)))
}

func builderBenchRun(b *testing.B, dataset, mode string, n int) {
	b.Helper()
	switch dataset {
	case "uint16/small":
		builderBenchRunU16(b, builderBenchMakeUnsigned[uint16](1234, 16, n, true), mode)
	case "uint16/mixed":
		builderBenchRunU16(b, builderBenchMakeUnsigned[uint16](1234, 16, n, false), mode)
	case "int32/small":
		builderBenchRunI32(b, builderBenchMakeSigned[int32](1234, 32, n, true), mode)
	case "int32/mixed":
		builderBenchRunI32(b, builderBenchMakeSigned[int32](1234, 32, n, false), mode)
	case "int64/small":
		builderBenchRunI64(b, builderBenchMakeSigned[int64](1234, 64, n, true), mode)
	case "int64/mixed":
		builderBenchRunI64(b, builderBenchMakeSigned[int64](1234, 64, n, false), mode)
	case "uint64/small":
		builderBenchRunU64(b, builderBenchMakeUnsigned[uint64](1234, 64, n, true), mode)
	case "uint64/mixed":
		builderBenchRunU64(b, builderBenchMakeUnsigned[uint64](1234, 64, n, false), mode)
	case "double/prices":
		builderBenchRunF64(b, builderBenchFloats(1234, n, true), mode)
	case "double/random":
		builderBenchRunF64(b, builderBenchFloats(1234, n, false), mode)
	case "float/prices":
		builderBenchRunF32(b, builderBenchFloat32s(1234, n), mode)
	case "string/short":
		builderBenchRunStr(b, builderBenchStrings(1234, n, "short"), mode)
	case "string/64B":
		builderBenchRunStr(b, builderBenchStrings(1234, n, "64B"), mode)
	case "string/400B":
		builderBenchRunStr(b, builderBenchStrings(1234, n, "400B"), mode)
	case "string/16B_10pct_escaped":
		builderBenchRunStr(b, builderBenchStrings(1234, n, "escaped"), mode)
	case "string_view/short":
		builderBenchRunStr(b, builderBenchStrings(1234, n, "short"), mode)
	case "const_char_ptr/short":
		builderBenchRunStr(b, builderBenchStrings(1234, n, "short"), mode)
	default:
		b.Fatalf("unknown dataset %q", dataset)
	}
}

func BenchmarkUint16SmallBuilderReuse16(b *testing.B) {
	builderBenchRun(b, "uint16/small", "builder_reuse", 16)
}

func BenchmarkUint16SmallBuilderReuse1000(b *testing.B) {
	builderBenchRun(b, "uint16/small", "builder_reuse", 1000)
}

func BenchmarkUint16SmallBuilderReuse100000(b *testing.B) {
	builderBenchRun(b, "uint16/small", "builder_reuse", 100000)
}

func BenchmarkUint16SmallBuilderFresh16(b *testing.B) {
	builderBenchRun(b, "uint16/small", "builder_fresh", 16)
}

func BenchmarkUint16SmallBuilderFresh1000(b *testing.B) {
	builderBenchRun(b, "uint16/small", "builder_fresh", 1000)
}

func BenchmarkUint16SmallBuilderFresh100000(b *testing.B) {
	builderBenchRun(b, "uint16/small", "builder_fresh", 100000)
}

func BenchmarkUint16SmallToJsonFresh16(b *testing.B) {
	builderBenchRun(b, "uint16/small", "to_json_fresh", 16)
}

func BenchmarkUint16SmallToJsonFresh1000(b *testing.B) {
	builderBenchRun(b, "uint16/small", "to_json_fresh", 1000)
}

func BenchmarkUint16SmallToJsonFresh100000(b *testing.B) {
	builderBenchRun(b, "uint16/small", "to_json_fresh", 100000)
}

func BenchmarkUint16SmallToJsonReuse16(b *testing.B) {
	builderBenchRun(b, "uint16/small", "to_json_reuse", 16)
}

func BenchmarkUint16SmallToJsonReuse1000(b *testing.B) {
	builderBenchRun(b, "uint16/small", "to_json_reuse", 1000)
}

func BenchmarkUint16SmallToJsonReuse100000(b *testing.B) {
	builderBenchRun(b, "uint16/small", "to_json_reuse", 100000)
}

func BenchmarkUint16MixedBuilderReuse16(b *testing.B) {
	builderBenchRun(b, "uint16/mixed", "builder_reuse", 16)
}

func BenchmarkUint16MixedBuilderReuse1000(b *testing.B) {
	builderBenchRun(b, "uint16/mixed", "builder_reuse", 1000)
}

func BenchmarkUint16MixedBuilderReuse100000(b *testing.B) {
	builderBenchRun(b, "uint16/mixed", "builder_reuse", 100000)
}

func BenchmarkUint16MixedBuilderFresh16(b *testing.B) {
	builderBenchRun(b, "uint16/mixed", "builder_fresh", 16)
}

func BenchmarkUint16MixedBuilderFresh1000(b *testing.B) {
	builderBenchRun(b, "uint16/mixed", "builder_fresh", 1000)
}

func BenchmarkUint16MixedBuilderFresh100000(b *testing.B) {
	builderBenchRun(b, "uint16/mixed", "builder_fresh", 100000)
}

func BenchmarkUint16MixedToJsonFresh16(b *testing.B) {
	builderBenchRun(b, "uint16/mixed", "to_json_fresh", 16)
}

func BenchmarkUint16MixedToJsonFresh1000(b *testing.B) {
	builderBenchRun(b, "uint16/mixed", "to_json_fresh", 1000)
}

func BenchmarkUint16MixedToJsonFresh100000(b *testing.B) {
	builderBenchRun(b, "uint16/mixed", "to_json_fresh", 100000)
}

func BenchmarkUint16MixedToJsonReuse16(b *testing.B) {
	builderBenchRun(b, "uint16/mixed", "to_json_reuse", 16)
}

func BenchmarkUint16MixedToJsonReuse1000(b *testing.B) {
	builderBenchRun(b, "uint16/mixed", "to_json_reuse", 1000)
}

func BenchmarkUint16MixedToJsonReuse100000(b *testing.B) {
	builderBenchRun(b, "uint16/mixed", "to_json_reuse", 100000)
}

func BenchmarkInt32SmallBuilderReuse16(b *testing.B) {
	builderBenchRun(b, "int32/small", "builder_reuse", 16)
}

func BenchmarkInt32SmallBuilderReuse1000(b *testing.B) {
	builderBenchRun(b, "int32/small", "builder_reuse", 1000)
}

func BenchmarkInt32SmallBuilderReuse100000(b *testing.B) {
	builderBenchRun(b, "int32/small", "builder_reuse", 100000)
}

func BenchmarkInt32SmallBuilderFresh16(b *testing.B) {
	builderBenchRun(b, "int32/small", "builder_fresh", 16)
}

func BenchmarkInt32SmallBuilderFresh1000(b *testing.B) {
	builderBenchRun(b, "int32/small", "builder_fresh", 1000)
}

func BenchmarkInt32SmallBuilderFresh100000(b *testing.B) {
	builderBenchRun(b, "int32/small", "builder_fresh", 100000)
}

func BenchmarkInt32SmallToJsonFresh16(b *testing.B) {
	builderBenchRun(b, "int32/small", "to_json_fresh", 16)
}

func BenchmarkInt32SmallToJsonFresh1000(b *testing.B) {
	builderBenchRun(b, "int32/small", "to_json_fresh", 1000)
}

func BenchmarkInt32SmallToJsonFresh100000(b *testing.B) {
	builderBenchRun(b, "int32/small", "to_json_fresh", 100000)
}

func BenchmarkInt32SmallToJsonReuse16(b *testing.B) {
	builderBenchRun(b, "int32/small", "to_json_reuse", 16)
}

func BenchmarkInt32SmallToJsonReuse1000(b *testing.B) {
	builderBenchRun(b, "int32/small", "to_json_reuse", 1000)
}

func BenchmarkInt32SmallToJsonReuse100000(b *testing.B) {
	builderBenchRun(b, "int32/small", "to_json_reuse", 100000)
}

func BenchmarkInt32MixedBuilderReuse16(b *testing.B) {
	builderBenchRun(b, "int32/mixed", "builder_reuse", 16)
}

func BenchmarkInt32MixedBuilderReuse1000(b *testing.B) {
	builderBenchRun(b, "int32/mixed", "builder_reuse", 1000)
}

func BenchmarkInt32MixedBuilderReuse100000(b *testing.B) {
	builderBenchRun(b, "int32/mixed", "builder_reuse", 100000)
}

func BenchmarkInt32MixedBuilderFresh16(b *testing.B) {
	builderBenchRun(b, "int32/mixed", "builder_fresh", 16)
}

func BenchmarkInt32MixedBuilderFresh1000(b *testing.B) {
	builderBenchRun(b, "int32/mixed", "builder_fresh", 1000)
}

func BenchmarkInt32MixedBuilderFresh100000(b *testing.B) {
	builderBenchRun(b, "int32/mixed", "builder_fresh", 100000)
}

func BenchmarkInt32MixedToJsonFresh16(b *testing.B) {
	builderBenchRun(b, "int32/mixed", "to_json_fresh", 16)
}

func BenchmarkInt32MixedToJsonFresh1000(b *testing.B) {
	builderBenchRun(b, "int32/mixed", "to_json_fresh", 1000)
}

func BenchmarkInt32MixedToJsonFresh100000(b *testing.B) {
	builderBenchRun(b, "int32/mixed", "to_json_fresh", 100000)
}

func BenchmarkInt32MixedToJsonReuse16(b *testing.B) {
	builderBenchRun(b, "int32/mixed", "to_json_reuse", 16)
}

func BenchmarkInt32MixedToJsonReuse1000(b *testing.B) {
	builderBenchRun(b, "int32/mixed", "to_json_reuse", 1000)
}

func BenchmarkInt32MixedToJsonReuse100000(b *testing.B) {
	builderBenchRun(b, "int32/mixed", "to_json_reuse", 100000)
}

func BenchmarkInt64SmallBuilderReuse16(b *testing.B) {
	builderBenchRun(b, "int64/small", "builder_reuse", 16)
}

func BenchmarkInt64SmallBuilderReuse1000(b *testing.B) {
	builderBenchRun(b, "int64/small", "builder_reuse", 1000)
}

func BenchmarkInt64SmallBuilderReuse100000(b *testing.B) {
	builderBenchRun(b, "int64/small", "builder_reuse", 100000)
}

func BenchmarkInt64SmallBuilderFresh16(b *testing.B) {
	builderBenchRun(b, "int64/small", "builder_fresh", 16)
}

func BenchmarkInt64SmallBuilderFresh1000(b *testing.B) {
	builderBenchRun(b, "int64/small", "builder_fresh", 1000)
}

func BenchmarkInt64SmallBuilderFresh100000(b *testing.B) {
	builderBenchRun(b, "int64/small", "builder_fresh", 100000)
}

func BenchmarkInt64SmallToJsonFresh16(b *testing.B) {
	builderBenchRun(b, "int64/small", "to_json_fresh", 16)
}

func BenchmarkInt64SmallToJsonFresh1000(b *testing.B) {
	builderBenchRun(b, "int64/small", "to_json_fresh", 1000)
}

func BenchmarkInt64SmallToJsonFresh100000(b *testing.B) {
	builderBenchRun(b, "int64/small", "to_json_fresh", 100000)
}

func BenchmarkInt64SmallToJsonReuse16(b *testing.B) {
	builderBenchRun(b, "int64/small", "to_json_reuse", 16)
}

func BenchmarkInt64SmallToJsonReuse1000(b *testing.B) {
	builderBenchRun(b, "int64/small", "to_json_reuse", 1000)
}

func BenchmarkInt64SmallToJsonReuse100000(b *testing.B) {
	builderBenchRun(b, "int64/small", "to_json_reuse", 100000)
}

func BenchmarkInt64MixedBuilderReuse16(b *testing.B) {
	builderBenchRun(b, "int64/mixed", "builder_reuse", 16)
}

func BenchmarkInt64MixedBuilderReuse1000(b *testing.B) {
	builderBenchRun(b, "int64/mixed", "builder_reuse", 1000)
}

func BenchmarkInt64MixedBuilderReuse100000(b *testing.B) {
	builderBenchRun(b, "int64/mixed", "builder_reuse", 100000)
}

func BenchmarkInt64MixedBuilderFresh16(b *testing.B) {
	builderBenchRun(b, "int64/mixed", "builder_fresh", 16)
}

func BenchmarkInt64MixedBuilderFresh1000(b *testing.B) {
	builderBenchRun(b, "int64/mixed", "builder_fresh", 1000)
}

func BenchmarkInt64MixedBuilderFresh100000(b *testing.B) {
	builderBenchRun(b, "int64/mixed", "builder_fresh", 100000)
}

func BenchmarkInt64MixedToJsonFresh16(b *testing.B) {
	builderBenchRun(b, "int64/mixed", "to_json_fresh", 16)
}

func BenchmarkInt64MixedToJsonFresh1000(b *testing.B) {
	builderBenchRun(b, "int64/mixed", "to_json_fresh", 1000)
}

func BenchmarkInt64MixedToJsonFresh100000(b *testing.B) {
	builderBenchRun(b, "int64/mixed", "to_json_fresh", 100000)
}

func BenchmarkInt64MixedToJsonReuse16(b *testing.B) {
	builderBenchRun(b, "int64/mixed", "to_json_reuse", 16)
}

func BenchmarkInt64MixedToJsonReuse1000(b *testing.B) {
	builderBenchRun(b, "int64/mixed", "to_json_reuse", 1000)
}

func BenchmarkInt64MixedToJsonReuse100000(b *testing.B) {
	builderBenchRun(b, "int64/mixed", "to_json_reuse", 100000)
}

func BenchmarkUint64SmallBuilderReuse16(b *testing.B) {
	builderBenchRun(b, "uint64/small", "builder_reuse", 16)
}

func BenchmarkUint64SmallBuilderReuse1000(b *testing.B) {
	builderBenchRun(b, "uint64/small", "builder_reuse", 1000)
}

func BenchmarkUint64SmallBuilderReuse100000(b *testing.B) {
	builderBenchRun(b, "uint64/small", "builder_reuse", 100000)
}

func BenchmarkUint64SmallBuilderFresh16(b *testing.B) {
	builderBenchRun(b, "uint64/small", "builder_fresh", 16)
}

func BenchmarkUint64SmallBuilderFresh1000(b *testing.B) {
	builderBenchRun(b, "uint64/small", "builder_fresh", 1000)
}

func BenchmarkUint64SmallBuilderFresh100000(b *testing.B) {
	builderBenchRun(b, "uint64/small", "builder_fresh", 100000)
}

func BenchmarkUint64SmallToJsonFresh16(b *testing.B) {
	builderBenchRun(b, "uint64/small", "to_json_fresh", 16)
}

func BenchmarkUint64SmallToJsonFresh1000(b *testing.B) {
	builderBenchRun(b, "uint64/small", "to_json_fresh", 1000)
}

func BenchmarkUint64SmallToJsonFresh100000(b *testing.B) {
	builderBenchRun(b, "uint64/small", "to_json_fresh", 100000)
}

func BenchmarkUint64SmallToJsonReuse16(b *testing.B) {
	builderBenchRun(b, "uint64/small", "to_json_reuse", 16)
}

func BenchmarkUint64SmallToJsonReuse1000(b *testing.B) {
	builderBenchRun(b, "uint64/small", "to_json_reuse", 1000)
}

func BenchmarkUint64SmallToJsonReuse100000(b *testing.B) {
	builderBenchRun(b, "uint64/small", "to_json_reuse", 100000)
}

func BenchmarkUint64MixedBuilderReuse16(b *testing.B) {
	builderBenchRun(b, "uint64/mixed", "builder_reuse", 16)
}

func BenchmarkUint64MixedBuilderReuse1000(b *testing.B) {
	builderBenchRun(b, "uint64/mixed", "builder_reuse", 1000)
}

func BenchmarkUint64MixedBuilderReuse100000(b *testing.B) {
	builderBenchRun(b, "uint64/mixed", "builder_reuse", 100000)
}

func BenchmarkUint64MixedBuilderFresh16(b *testing.B) {
	builderBenchRun(b, "uint64/mixed", "builder_fresh", 16)
}

func BenchmarkUint64MixedBuilderFresh1000(b *testing.B) {
	builderBenchRun(b, "uint64/mixed", "builder_fresh", 1000)
}

func BenchmarkUint64MixedBuilderFresh100000(b *testing.B) {
	builderBenchRun(b, "uint64/mixed", "builder_fresh", 100000)
}

func BenchmarkUint64MixedToJsonFresh16(b *testing.B) {
	builderBenchRun(b, "uint64/mixed", "to_json_fresh", 16)
}

func BenchmarkUint64MixedToJsonFresh1000(b *testing.B) {
	builderBenchRun(b, "uint64/mixed", "to_json_fresh", 1000)
}

func BenchmarkUint64MixedToJsonFresh100000(b *testing.B) {
	builderBenchRun(b, "uint64/mixed", "to_json_fresh", 100000)
}

func BenchmarkUint64MixedToJsonReuse16(b *testing.B) {
	builderBenchRun(b, "uint64/mixed", "to_json_reuse", 16)
}

func BenchmarkUint64MixedToJsonReuse1000(b *testing.B) {
	builderBenchRun(b, "uint64/mixed", "to_json_reuse", 1000)
}

func BenchmarkUint64MixedToJsonReuse100000(b *testing.B) {
	builderBenchRun(b, "uint64/mixed", "to_json_reuse", 100000)
}

func BenchmarkDoublePricesBuilderReuse16(b *testing.B) {
	builderBenchRun(b, "double/prices", "builder_reuse", 16)
}

func BenchmarkDoublePricesBuilderReuse1000(b *testing.B) {
	builderBenchRun(b, "double/prices", "builder_reuse", 1000)
}

func BenchmarkDoublePricesBuilderReuse100000(b *testing.B) {
	builderBenchRun(b, "double/prices", "builder_reuse", 100000)
}

func BenchmarkDoublePricesBuilderFresh16(b *testing.B) {
	builderBenchRun(b, "double/prices", "builder_fresh", 16)
}

func BenchmarkDoublePricesBuilderFresh1000(b *testing.B) {
	builderBenchRun(b, "double/prices", "builder_fresh", 1000)
}

func BenchmarkDoublePricesBuilderFresh100000(b *testing.B) {
	builderBenchRun(b, "double/prices", "builder_fresh", 100000)
}

func BenchmarkDoublePricesToJsonFresh16(b *testing.B) {
	builderBenchRun(b, "double/prices", "to_json_fresh", 16)
}

func BenchmarkDoublePricesToJsonFresh1000(b *testing.B) {
	builderBenchRun(b, "double/prices", "to_json_fresh", 1000)
}

func BenchmarkDoublePricesToJsonFresh100000(b *testing.B) {
	builderBenchRun(b, "double/prices", "to_json_fresh", 100000)
}

func BenchmarkDoublePricesToJsonReuse16(b *testing.B) {
	builderBenchRun(b, "double/prices", "to_json_reuse", 16)
}

func BenchmarkDoublePricesToJsonReuse1000(b *testing.B) {
	builderBenchRun(b, "double/prices", "to_json_reuse", 1000)
}

func BenchmarkDoublePricesToJsonReuse100000(b *testing.B) {
	builderBenchRun(b, "double/prices", "to_json_reuse", 100000)
}

func BenchmarkDoubleRandomBuilderReuse16(b *testing.B) {
	builderBenchRun(b, "double/random", "builder_reuse", 16)
}

func BenchmarkDoubleRandomBuilderReuse1000(b *testing.B) {
	builderBenchRun(b, "double/random", "builder_reuse", 1000)
}

func BenchmarkDoubleRandomBuilderReuse100000(b *testing.B) {
	builderBenchRun(b, "double/random", "builder_reuse", 100000)
}

func BenchmarkDoubleRandomBuilderFresh16(b *testing.B) {
	builderBenchRun(b, "double/random", "builder_fresh", 16)
}

func BenchmarkDoubleRandomBuilderFresh1000(b *testing.B) {
	builderBenchRun(b, "double/random", "builder_fresh", 1000)
}

func BenchmarkDoubleRandomBuilderFresh100000(b *testing.B) {
	builderBenchRun(b, "double/random", "builder_fresh", 100000)
}

func BenchmarkDoubleRandomToJsonFresh16(b *testing.B) {
	builderBenchRun(b, "double/random", "to_json_fresh", 16)
}

func BenchmarkDoubleRandomToJsonFresh1000(b *testing.B) {
	builderBenchRun(b, "double/random", "to_json_fresh", 1000)
}

func BenchmarkDoubleRandomToJsonFresh100000(b *testing.B) {
	builderBenchRun(b, "double/random", "to_json_fresh", 100000)
}

func BenchmarkDoubleRandomToJsonReuse16(b *testing.B) {
	builderBenchRun(b, "double/random", "to_json_reuse", 16)
}

func BenchmarkDoubleRandomToJsonReuse1000(b *testing.B) {
	builderBenchRun(b, "double/random", "to_json_reuse", 1000)
}

func BenchmarkDoubleRandomToJsonReuse100000(b *testing.B) {
	builderBenchRun(b, "double/random", "to_json_reuse", 100000)
}

func BenchmarkFloatPricesBuilderReuse16(b *testing.B) {
	builderBenchRun(b, "float/prices", "builder_reuse", 16)
}

func BenchmarkFloatPricesBuilderReuse1000(b *testing.B) {
	builderBenchRun(b, "float/prices", "builder_reuse", 1000)
}

func BenchmarkFloatPricesBuilderReuse100000(b *testing.B) {
	builderBenchRun(b, "float/prices", "builder_reuse", 100000)
}

func BenchmarkFloatPricesBuilderFresh16(b *testing.B) {
	builderBenchRun(b, "float/prices", "builder_fresh", 16)
}

func BenchmarkFloatPricesBuilderFresh1000(b *testing.B) {
	builderBenchRun(b, "float/prices", "builder_fresh", 1000)
}

func BenchmarkFloatPricesBuilderFresh100000(b *testing.B) {
	builderBenchRun(b, "float/prices", "builder_fresh", 100000)
}

func BenchmarkFloatPricesToJsonFresh16(b *testing.B) {
	builderBenchRun(b, "float/prices", "to_json_fresh", 16)
}

func BenchmarkFloatPricesToJsonFresh1000(b *testing.B) {
	builderBenchRun(b, "float/prices", "to_json_fresh", 1000)
}

func BenchmarkFloatPricesToJsonFresh100000(b *testing.B) {
	builderBenchRun(b, "float/prices", "to_json_fresh", 100000)
}

func BenchmarkFloatPricesToJsonReuse16(b *testing.B) {
	builderBenchRun(b, "float/prices", "to_json_reuse", 16)
}

func BenchmarkFloatPricesToJsonReuse1000(b *testing.B) {
	builderBenchRun(b, "float/prices", "to_json_reuse", 1000)
}

func BenchmarkFloatPricesToJsonReuse100000(b *testing.B) {
	builderBenchRun(b, "float/prices", "to_json_reuse", 100000)
}

func BenchmarkStringShortBuilderReuse16(b *testing.B) {
	builderBenchRun(b, "string/short", "builder_reuse", 16)
}

func BenchmarkStringShortBuilderReuse1000(b *testing.B) {
	builderBenchRun(b, "string/short", "builder_reuse", 1000)
}

func BenchmarkStringShortBuilderReuse100000(b *testing.B) {
	builderBenchRun(b, "string/short", "builder_reuse", 100000)
}

func BenchmarkStringShortBuilderFresh16(b *testing.B) {
	builderBenchRun(b, "string/short", "builder_fresh", 16)
}

func BenchmarkStringShortBuilderFresh1000(b *testing.B) {
	builderBenchRun(b, "string/short", "builder_fresh", 1000)
}

func BenchmarkStringShortBuilderFresh100000(b *testing.B) {
	builderBenchRun(b, "string/short", "builder_fresh", 100000)
}

func BenchmarkStringShortToJsonFresh16(b *testing.B) {
	builderBenchRun(b, "string/short", "to_json_fresh", 16)
}

func BenchmarkStringShortToJsonFresh1000(b *testing.B) {
	builderBenchRun(b, "string/short", "to_json_fresh", 1000)
}

func BenchmarkStringShortToJsonFresh100000(b *testing.B) {
	builderBenchRun(b, "string/short", "to_json_fresh", 100000)
}

func BenchmarkStringShortToJsonReuse16(b *testing.B) {
	builderBenchRun(b, "string/short", "to_json_reuse", 16)
}

func BenchmarkStringShortToJsonReuse1000(b *testing.B) {
	builderBenchRun(b, "string/short", "to_json_reuse", 1000)
}

func BenchmarkStringShortToJsonReuse100000(b *testing.B) {
	builderBenchRun(b, "string/short", "to_json_reuse", 100000)
}

func BenchmarkString64BBuilderReuse16(b *testing.B) {
	builderBenchRun(b, "string/64B", "builder_reuse", 16)
}

func BenchmarkString64BBuilderReuse1000(b *testing.B) {
	builderBenchRun(b, "string/64B", "builder_reuse", 1000)
}

func BenchmarkString64BBuilderReuse100000(b *testing.B) {
	builderBenchRun(b, "string/64B", "builder_reuse", 100000)
}

func BenchmarkString64BBuilderFresh16(b *testing.B) {
	builderBenchRun(b, "string/64B", "builder_fresh", 16)
}

func BenchmarkString64BBuilderFresh1000(b *testing.B) {
	builderBenchRun(b, "string/64B", "builder_fresh", 1000)
}

func BenchmarkString64BBuilderFresh100000(b *testing.B) {
	builderBenchRun(b, "string/64B", "builder_fresh", 100000)
}

func BenchmarkString64BToJsonFresh16(b *testing.B) {
	builderBenchRun(b, "string/64B", "to_json_fresh", 16)
}

func BenchmarkString64BToJsonFresh1000(b *testing.B) {
	builderBenchRun(b, "string/64B", "to_json_fresh", 1000)
}

func BenchmarkString64BToJsonFresh100000(b *testing.B) {
	builderBenchRun(b, "string/64B", "to_json_fresh", 100000)
}

func BenchmarkString64BToJsonReuse16(b *testing.B) {
	builderBenchRun(b, "string/64B", "to_json_reuse", 16)
}

func BenchmarkString64BToJsonReuse1000(b *testing.B) {
	builderBenchRun(b, "string/64B", "to_json_reuse", 1000)
}

func BenchmarkString64BToJsonReuse100000(b *testing.B) {
	builderBenchRun(b, "string/64B", "to_json_reuse", 100000)
}

func BenchmarkString400BBuilderReuse16(b *testing.B) {
	builderBenchRun(b, "string/400B", "builder_reuse", 16)
}

func BenchmarkString400BBuilderReuse1000(b *testing.B) {
	builderBenchRun(b, "string/400B", "builder_reuse", 1000)
}

func BenchmarkString400BBuilderReuse100000(b *testing.B) {
	builderBenchRun(b, "string/400B", "builder_reuse", 100000)
}

func BenchmarkString400BBuilderFresh16(b *testing.B) {
	builderBenchRun(b, "string/400B", "builder_fresh", 16)
}

func BenchmarkString400BBuilderFresh1000(b *testing.B) {
	builderBenchRun(b, "string/400B", "builder_fresh", 1000)
}

func BenchmarkString400BBuilderFresh100000(b *testing.B) {
	builderBenchRun(b, "string/400B", "builder_fresh", 100000)
}

func BenchmarkString400BToJsonFresh16(b *testing.B) {
	builderBenchRun(b, "string/400B", "to_json_fresh", 16)
}

func BenchmarkString400BToJsonFresh1000(b *testing.B) {
	builderBenchRun(b, "string/400B", "to_json_fresh", 1000)
}

func BenchmarkString400BToJsonFresh100000(b *testing.B) {
	builderBenchRun(b, "string/400B", "to_json_fresh", 100000)
}

func BenchmarkString400BToJsonReuse16(b *testing.B) {
	builderBenchRun(b, "string/400B", "to_json_reuse", 16)
}

func BenchmarkString400BToJsonReuse1000(b *testing.B) {
	builderBenchRun(b, "string/400B", "to_json_reuse", 1000)
}

func BenchmarkString400BToJsonReuse100000(b *testing.B) {
	builderBenchRun(b, "string/400B", "to_json_reuse", 100000)
}

func BenchmarkString16B10pctEscapedBuilderReuse16(b *testing.B) {
	builderBenchRun(b, "string/16B_10pct_escaped", "builder_reuse", 16)
}

func BenchmarkString16B10pctEscapedBuilderReuse1000(b *testing.B) {
	builderBenchRun(b, "string/16B_10pct_escaped", "builder_reuse", 1000)
}

func BenchmarkString16B10pctEscapedBuilderReuse100000(b *testing.B) {
	builderBenchRun(b, "string/16B_10pct_escaped", "builder_reuse", 100000)
}

func BenchmarkString16B10pctEscapedBuilderFresh16(b *testing.B) {
	builderBenchRun(b, "string/16B_10pct_escaped", "builder_fresh", 16)
}

func BenchmarkString16B10pctEscapedBuilderFresh1000(b *testing.B) {
	builderBenchRun(b, "string/16B_10pct_escaped", "builder_fresh", 1000)
}

func BenchmarkString16B10pctEscapedBuilderFresh100000(b *testing.B) {
	builderBenchRun(b, "string/16B_10pct_escaped", "builder_fresh", 100000)
}

func BenchmarkString16B10pctEscapedToJsonFresh16(b *testing.B) {
	builderBenchRun(b, "string/16B_10pct_escaped", "to_json_fresh", 16)
}

func BenchmarkString16B10pctEscapedToJsonFresh1000(b *testing.B) {
	builderBenchRun(b, "string/16B_10pct_escaped", "to_json_fresh", 1000)
}

func BenchmarkString16B10pctEscapedToJsonFresh100000(b *testing.B) {
	builderBenchRun(b, "string/16B_10pct_escaped", "to_json_fresh", 100000)
}

func BenchmarkString16B10pctEscapedToJsonReuse16(b *testing.B) {
	builderBenchRun(b, "string/16B_10pct_escaped", "to_json_reuse", 16)
}

func BenchmarkString16B10pctEscapedToJsonReuse1000(b *testing.B) {
	builderBenchRun(b, "string/16B_10pct_escaped", "to_json_reuse", 1000)
}

func BenchmarkString16B10pctEscapedToJsonReuse100000(b *testing.B) {
	builderBenchRun(b, "string/16B_10pct_escaped", "to_json_reuse", 100000)
}

func BenchmarkStringViewShortBuilderReuse16(b *testing.B) {
	builderBenchRun(b, "string_view/short", "builder_reuse", 16)
}

func BenchmarkStringViewShortBuilderReuse1000(b *testing.B) {
	builderBenchRun(b, "string_view/short", "builder_reuse", 1000)
}

func BenchmarkStringViewShortBuilderReuse100000(b *testing.B) {
	builderBenchRun(b, "string_view/short", "builder_reuse", 100000)
}

func BenchmarkStringViewShortBuilderFresh16(b *testing.B) {
	builderBenchRun(b, "string_view/short", "builder_fresh", 16)
}

func BenchmarkStringViewShortBuilderFresh1000(b *testing.B) {
	builderBenchRun(b, "string_view/short", "builder_fresh", 1000)
}

func BenchmarkStringViewShortBuilderFresh100000(b *testing.B) {
	builderBenchRun(b, "string_view/short", "builder_fresh", 100000)
}

func BenchmarkStringViewShortToJsonFresh16(b *testing.B) {
	builderBenchRun(b, "string_view/short", "to_json_fresh", 16)
}

func BenchmarkStringViewShortToJsonFresh1000(b *testing.B) {
	builderBenchRun(b, "string_view/short", "to_json_fresh", 1000)
}

func BenchmarkStringViewShortToJsonFresh100000(b *testing.B) {
	builderBenchRun(b, "string_view/short", "to_json_fresh", 100000)
}

func BenchmarkStringViewShortToJsonReuse16(b *testing.B) {
	builderBenchRun(b, "string_view/short", "to_json_reuse", 16)
}

func BenchmarkStringViewShortToJsonReuse1000(b *testing.B) {
	builderBenchRun(b, "string_view/short", "to_json_reuse", 1000)
}

func BenchmarkStringViewShortToJsonReuse100000(b *testing.B) {
	builderBenchRun(b, "string_view/short", "to_json_reuse", 100000)
}

func BenchmarkConstCharPtrShortBuilderReuse16(b *testing.B) {
	builderBenchRun(b, "const_char_ptr/short", "builder_reuse", 16)
}

func BenchmarkConstCharPtrShortBuilderReuse1000(b *testing.B) {
	builderBenchRun(b, "const_char_ptr/short", "builder_reuse", 1000)
}

func BenchmarkConstCharPtrShortBuilderReuse100000(b *testing.B) {
	builderBenchRun(b, "const_char_ptr/short", "builder_reuse", 100000)
}

func BenchmarkConstCharPtrShortBuilderFresh16(b *testing.B) {
	builderBenchRun(b, "const_char_ptr/short", "builder_fresh", 16)
}

func BenchmarkConstCharPtrShortBuilderFresh1000(b *testing.B) {
	builderBenchRun(b, "const_char_ptr/short", "builder_fresh", 1000)
}

func BenchmarkConstCharPtrShortBuilderFresh100000(b *testing.B) {
	builderBenchRun(b, "const_char_ptr/short", "builder_fresh", 100000)
}

func BenchmarkConstCharPtrShortToJsonFresh16(b *testing.B) {
	builderBenchRun(b, "const_char_ptr/short", "to_json_fresh", 16)
}

func BenchmarkConstCharPtrShortToJsonFresh1000(b *testing.B) {
	builderBenchRun(b, "const_char_ptr/short", "to_json_fresh", 1000)
}

func BenchmarkConstCharPtrShortToJsonFresh100000(b *testing.B) {
	builderBenchRun(b, "const_char_ptr/short", "to_json_fresh", 100000)
}

func BenchmarkConstCharPtrShortToJsonReuse16(b *testing.B) {
	builderBenchRun(b, "const_char_ptr/short", "to_json_reuse", 16)
}

func BenchmarkConstCharPtrShortToJsonReuse1000(b *testing.B) {
	builderBenchRun(b, "const_char_ptr/short", "to_json_reuse", 1000)
}

func BenchmarkConstCharPtrShortToJsonReuse100000(b *testing.B) {
	builderBenchRun(b, "const_char_ptr/short", "to_json_reuse", 100000)
}
