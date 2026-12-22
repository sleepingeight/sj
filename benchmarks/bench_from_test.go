package benchmarks

import (
	"math/rand"
	"strconv"
	"testing"

	"github.com/sleepingeight/sj"
	"github.com/sleepingeight/sj/ondemand"
)

// Port of benchmark/bench_from.cpp.

type deserBenchPoint struct {
	X float64 `json:"x"`
	Y float64 `json:"y"`
}

type deserBenchIngredient struct {
	Name   string  `json:"name"`
	Amount float64 `json:"amount"`
	Unit   string  `json:"unit"`
}

func deserBenchIntArray(n int, last string) []byte {
	rng := rand.New(rand.NewSource(1234))
	out := make([]byte, 0, n*10+2)
	out = append(out, '[')
	for i := range n {
		if i > 0 {
			out = append(out, ',')
		}
		if i+1 == n && last != "" {
			out = append(out, last...)
		} else {
			v := int64(rng.Uint64()%2000000) - 1000000
			out = strconv.AppendInt(out, v, 10)
		}
	}
	return append(out, ']')
}

func deserBenchDoubleArray(n int) []byte {
	rng := rand.New(rand.NewSource(1234))
	out := make([]byte, 0, n*10+2)
	out = append(out, '[')
	for i := range n {
		if i > 0 {
			out = append(out, ',')
		}
		out = strconv.AppendUint(out, rng.Uint64()%100000/100, 10)
		out = append(out, '.')
		out = strconv.AppendUint(out, 10+rng.Uint64()%90, 10)
	}
	return append(out, ']')
}

func deserBenchStringArray(n int, length int, last string) []byte {
	rng := rand.New(rand.NewSource(1234))
	out := make([]byte, 0, n*(length+4)+2)
	out = append(out, '[')
	for i := range n {
		if i > 0 {
			out = append(out, ',')
		}
		out = append(out, '"')
		for range length {
			out = append(out, byte('a'+rng.Uint64()%26))
		}
		if i+1 == n {
			out = append(out, last...)
		}
		out = append(out, '"')
	}
	return append(out, ']')
}

func deserBenchMakeArray(kind string, n int) []byte {
	rng := rand.New(rand.NewSource(1234))
	out := make([]byte, 0, n*64+2)
	out = append(out, '[')
	for i := range n {
		if i > 0 {
			out = append(out, ',')
		}
		switch kind {
		case "int64":
			v := int64(rng.Uint64()%2000000) - 1000000
			out = strconv.AppendInt(out, v, 10)
		case "double":
			out = strconv.AppendUint(out, rng.Uint64()%1000, 10)
			out = append(out, '.')
			out = strconv.AppendUint(out, 10+rng.Uint64()%90, 10)
		case "string":
			out = append(out, `"item-`...)
			out = strconv.AppendInt(out, int64(i), 10)
			out = append(out, '"')
		case "point":
			out = append(out, `{"x":`...)
			out = strconv.AppendUint(out, rng.Uint64()%1000, 10)
			out = append(out, ".5,\"y\":"...)
			out = strconv.AppendUint(out, rng.Uint64()%1000, 10)
			out = append(out, ".25}"...)
		case "ingredient":
			out = append(out, `{"name":"ingredient number `...)
			out = strconv.AppendInt(out, int64(i), 10)
			out = append(out, `","amount":`...)
			out = strconv.AppendUint(out, 1+rng.Uint64()%500, 10)
			out = append(out, `.5,"unit":"grams"}`...)
		default:
			out = append(out, '[')
			for j := range 8 {
				if j > 0 {
					out = append(out, ',')
				}
				out = strconv.AppendUint(out, rng.Uint64()%1000, 10)
			}
			out = append(out, ']')
		}
	}
	return append(out, ']')
}

// deserBenchInt64ErrorResult is kept for the late-error benchmarks; once
// decode error propagation was fixed, From/Get return the error directly.
func deserBenchInt64ErrorResult(_ []int64) bool {
	return false
}

func deserBenchRunFrom[T any](
	b *testing.B,
	data []byte,
	expectError bool,
	sink *T,
	errorOK ...func(T) bool,
) {
	b.Helper()
	// Fixture parity with bench_from.cpp: the C++ padded_string is built once
	// outside the timed loop and simdjson::from(json) reuses its default
	// parser through get_parser(). FromPaddedWithParser mirrors that here.
	padded := sj.Pad(string(data))
	var parser ondemand.Parser
	b.SetBytes(int64(len(data)))
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		value, err := ondemand.FromPaddedWithParser[T](&parser, padded)
		if expectError {
			if err == nil {
				ok := false
				if len(errorOK) > 0 {
					ok = errorOK[0](value)
				}
				if !ok {
					b.Fatal("unexpected success")
				}
			}
		} else if err != nil {
			b.Fatalf("unexpected error: %v", err)
		}
		*sink = value
	}
}

func deserBenchRunOndemand[T any](
	b *testing.B,
	data []byte,
	expectError bool,
	sink *T,
	errorOK ...func(T) bool,
) {
	b.Helper()
	// bench_from.cpp prepares padded_string once and reuses ondemand::parser;
	// the C++ document is stack storage, so keep one Go Document reused with
	// IterateIntoPadded instead of allocating a fresh one per iteration.
	padded := sj.Pad(string(data))
	var parser ondemand.Parser
	var doc ondemand.Document
	b.SetBytes(int64(len(data)))
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		var value T
		_, err := parser.IterateIntoPadded(&doc, padded)
		if err == nil {
			value, err = ondemand.Get[T](doc.Root())
		}
		if expectError {
			if err == nil {
				ok := false
				if len(errorOK) > 0 {
					ok = errorOK[0](value)
				}
				if !ok {
					b.Fatal("unexpected success")
				}
			}
		} else if err != nil {
			b.Fatalf("unexpected error: %v", err)
		}
		*sink = value
	}
}

// bench_from.cpp: from/<case>

func BenchmarkFromInt64(b *testing.B) {
	deserBenchRunFrom[int64](b, []byte("-1234567"), false, &deserBenchSinkInt64)
}

func BenchmarkFromUint64(b *testing.B) {
	deserBenchRunFrom[uint64](b, []byte("1234567"), false, &deserBenchSinkUint64)
}

func BenchmarkFromUint64AboveInt64Max(b *testing.B) {
	deserBenchRunFrom[uint64](b, []byte("18446744073709551615"), false, &deserBenchSinkUint64)
}

func BenchmarkFromBool(b *testing.B) {
	deserBenchRunFrom[bool](b, []byte("true"), false, &deserBenchSinkBool)
}

func BenchmarkFromDouble(b *testing.B) {
	deserBenchRunFrom[float64](b, []byte("3.141592653589793"), false, &deserBenchSinkFloat64)
}

func BenchmarkFromString16B(b *testing.B) {
	deserBenchRunFrom[string](b, []byte("\"abcdefghijklmnop\""), false, &deserBenchSinkString)
}

func BenchmarkFromStringEscaped(b *testing.B) {
	deserBenchRunFrom[string](
		b,
		[]byte("\"abc\\\"def\\nghi\\u00e9jkl\""),
		false,
		&deserBenchSinkString,
	)
}

func BenchmarkFromStringUtf8(b *testing.B) {
	deserBenchRunFrom[string](
		b,
		[]byte("\"caf\xc3\xa9 na\xc3\xafve \xe2\x82\xac\""),
		false,
		&deserBenchSinkString,
	)
}

func BenchmarkFromVectorInt641000(b *testing.B) {
	deserBenchRunFrom[[]int64](b, deserBenchIntArray(1000, ""), false, &deserBenchSinkInt64Slice)
}

func BenchmarkFromVectorDouble1000(b *testing.B) {
	deserBenchRunFrom[[]float64](b, deserBenchDoubleArray(1000), false, &deserBenchSinkFloat64Slice)
}

func BenchmarkFromVectorString1000x8B(b *testing.B) {
	deserBenchRunFrom[[]string](
		b,
		deserBenchStringArray(1000, 8, ""),
		false,
		&deserBenchSinkStringSlice,
	)
}

func BenchmarkFromVectorString100x400B(b *testing.B) {
	deserBenchRunFrom[[]string](
		b,
		deserBenchStringArray(100, 400, ""),
		false,
		&deserBenchSinkStringSlice,
	)
}

func BenchmarkFromVectorStringLateEscape(b *testing.B) {
	deserBenchRunFrom[[]string](
		b,
		deserBenchStringArray(1000, 8, "\\n"),
		false,
		&deserBenchSinkStringSlice,
	)
}

func BenchmarkFromVectorStringLateUtf8(b *testing.B) {
	deserBenchRunFrom[[]string](
		b,
		deserBenchStringArray(1000, 8, "\xc3\xa9"),
		false,
		&deserBenchSinkStringSlice,
	)
}

func BenchmarkFromVectorInt64ErrorLateFloat(b *testing.B) {
	deserBenchRunFrom[[]int64](
		b,
		deserBenchIntArray(1000, "1.5"),
		true,
		&deserBenchSinkInt64Slice,
		deserBenchInt64ErrorResult,
	)
}

func BenchmarkFromVectorInt64ErrorLateOverflow(b *testing.B) {
	deserBenchRunFrom[[]int64](
		b,
		deserBenchIntArray(1000, "99999999999999999999"),
		true,
		&deserBenchSinkInt64Slice,
		deserBenchInt64ErrorResult,
	)
}

// bench_from.cpp: ondemand/<case>

func BenchmarkOndemandInt64(b *testing.B) {
	deserBenchRunOndemand[int64](b, []byte("-1234567"), false, &deserBenchSinkInt64)
}

func BenchmarkOndemandUint64(b *testing.B) {
	deserBenchRunOndemand[uint64](b, []byte("1234567"), false, &deserBenchSinkUint64)
}

func BenchmarkOndemandUint64AboveInt64Max(b *testing.B) {
	deserBenchRunOndemand[uint64](b, []byte("18446744073709551615"), false, &deserBenchSinkUint64)
}

func BenchmarkOndemandBool(b *testing.B) {
	deserBenchRunOndemand[bool](b, []byte("true"), false, &deserBenchSinkBool)
}

func BenchmarkOndemandDouble(b *testing.B) {
	deserBenchRunOndemand[float64](b, []byte("3.141592653589793"), false, &deserBenchSinkFloat64)
}

func BenchmarkOndemandString16B(b *testing.B) {
	deserBenchRunOndemand[string](b, []byte("\"abcdefghijklmnop\""), false, &deserBenchSinkString)
}

func BenchmarkOndemandStringEscaped(b *testing.B) {
	deserBenchRunOndemand[string](
		b,
		[]byte("\"abc\\\"def\\nghi\\u00e9jkl\""),
		false,
		&deserBenchSinkString,
	)
}

func BenchmarkOndemandStringUtf8(b *testing.B) {
	deserBenchRunOndemand[string](
		b,
		[]byte("\"caf\xc3\xa9 na\xc3\xafve \xe2\x82\xac\""),
		false,
		&deserBenchSinkString,
	)
}

func BenchmarkOndemandVectorInt641000(b *testing.B) {
	deserBenchRunOndemand[[]int64](
		b,
		deserBenchIntArray(1000, ""),
		false,
		&deserBenchSinkInt64Slice,
	)
}

func BenchmarkOndemandVectorDouble1000(b *testing.B) {
	deserBenchRunOndemand[[]float64](
		b,
		deserBenchDoubleArray(1000),
		false,
		&deserBenchSinkFloat64Slice,
	)
}

func BenchmarkOndemandVectorString1000x8B(b *testing.B) {
	deserBenchRunOndemand[[]string](
		b,
		deserBenchStringArray(1000, 8, ""),
		false,
		&deserBenchSinkStringSlice,
	)
}

func BenchmarkOndemandVectorString100x400B(b *testing.B) {
	deserBenchRunOndemand[[]string](
		b,
		deserBenchStringArray(100, 400, ""),
		false,
		&deserBenchSinkStringSlice,
	)
}

func BenchmarkOndemandVectorStringLateEscape(b *testing.B) {
	deserBenchRunOndemand[[]string](
		b,
		deserBenchStringArray(1000, 8, "\\n"),
		false,
		&deserBenchSinkStringSlice,
	)
}

func BenchmarkOndemandVectorStringLateUtf8(b *testing.B) {
	deserBenchRunOndemand[[]string](
		b,
		deserBenchStringArray(1000, 8, "\xc3\xa9"),
		false,
		&deserBenchSinkStringSlice,
	)
}

func BenchmarkOndemandVectorInt64ErrorLateFloat(b *testing.B) {
	deserBenchRunOndemand[[]int64](
		b,
		deserBenchIntArray(1000, "1.5"),
		true,
		&deserBenchSinkInt64Slice,
		deserBenchInt64ErrorResult,
	)
}

func BenchmarkOndemandVectorInt64ErrorLateOverflow(b *testing.B) {
	deserBenchRunOndemand[[]int64](
		b,
		deserBenchIntArray(1000, "99999999999999999999"),
		true,
		&deserBenchSinkInt64Slice,
		deserBenchInt64ErrorResult,
	)
}
