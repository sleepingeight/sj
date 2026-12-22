package stage1_test

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/sleepingeight/sj/internal/stage1"
)

// White-box microbenchmarks for the structural scanner.

const stage1BenchPadding = 64

func stage1BenchPad(b []byte) ([]byte, int) {
	out := make([]byte, len(b)+stage1BenchPadding)
	copy(out, b)
	return out, len(b)
}

func stage1BenchFixture(b *testing.B, name string) []byte {
	b.Helper()
	var dirs []string
	if dir := os.Getenv("SJ_BENCH_JSONEXAMPLES"); dir != "" {
		dirs = append(dirs, dir)
	}
	dirs = append(dirs,
		filepath.Join("..", "..", "..", "jsonexamples"),
		filepath.Join("..", "..", "..", "buildm", "_deps", "simdjson-data-src", "jsonexamples"),
	)
	for _, dir := range dirs {
		if data, err := os.ReadFile(filepath.Join(dir, name)); err == nil {
			return data
		}
	}
	b.Skipf("fixture %s not found; set SJ_BENCH_JSONEXAMPLES", name)
	return nil
}

func BenchmarkScanIndexesTwitter(b *testing.B) {
	input := stage1BenchFixture(b, "twitter.json")
	padded, n := stage1BenchPad(input)
	indexes, err := stage1.ScanIndexes(padded, n, nil)
	if err != nil {
		b.Fatal(err)
	}
	b.SetBytes(int64(n))
	b.ReportAllocs()
	b.ResetTimer()
	for b.Loop() {
		indexes, err = stage1.ScanIndexes(padded, n, indexes)
		if err != nil {
			b.Fatal(err)
		}
	}
}

func escapeBenchmarkInputs() []struct {
	name  string
	input []byte
} {
	return []struct {
		name  string
		input []byte
	}{
		{"plain", []byte(`{"text":"` + strings.Repeat("abcdefgh", 8192) + `"}`)},
		{"sparse", []byte(`{"text":"` + strings.Repeat(`abcdefghijklmno\n`, 4096) + `"}`)},
		{"dense", []byte(`{"text":"` + strings.Repeat(`\n`, 32768) + `"}`)},
		{"unicode", []byte(`{"text":"` + strings.Repeat(`\u0061`, 10922) + `"}`)},
		{
			"boundary",
			[]byte(`{"text":"` + strings.Repeat(strings.Repeat("a", 61)+`\\\"`, 1024) + `"}`),
		},
	}
}

func BenchmarkScanIndexesEscapes(b *testing.B) {
	for _, tc := range escapeBenchmarkInputs() {
		b.Run(tc.name, func(b *testing.B) {
			input, n := stage1BenchPad(tc.input)
			indexes, err := stage1.ScanIndexes(input, n, nil)
			if err != nil {
				b.Fatal(err)
			}
			want, err := scanIndexesReference(input, n)
			if err != nil || len(indexes) != len(want) {
				b.Fatal("incorrect structural scan")
			}
			for i := range want {
				if indexes[i] != want[i] {
					b.Fatal("incorrect structural index")
				}
			}
			b.SetBytes(int64(n))
			b.ReportAllocs()
			b.ResetTimer()
			for b.Loop() {
				indexes, err = stage1.ScanIndexes(input, n, indexes)
				if err != nil {
					b.Fatal(err)
				}
			}
		})
	}
}
