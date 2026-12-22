package dom

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/sleepingeight/sj"
	"github.com/sleepingeight/sj/internal/stage1"
)

// White-box microbenchmarks for the DOM tape builder.

func benchPad(b []byte) ([]byte, int) {
	out := make([]byte, len(b)+sj.Padding)
	copy(out, b)
	return out, len(b)
}

func domBenchFixture(b *testing.B, name string) []byte {
	b.Helper()
	var dirs []string
	if dir := os.Getenv("SJ_BENCH_JSONEXAMPLES"); dir != "" {
		dirs = append(dirs, dir)
	}
	dirs = append(dirs,
		filepath.Join("..", "..", "jsonexamples"),
		filepath.Join("..", "..", "buildm", "_deps", "simdjson-data-src", "jsonexamples"),
	)
	for _, dir := range dirs {
		if data, err := os.ReadFile(filepath.Join(dir, name)); err == nil {
			return data
		}
	}
	b.Skipf("fixture %s not found; set SJ_BENCH_JSONEXAMPLES", name)
	return nil
}

func BenchmarkDOMStage2Twitter(b *testing.B) {
	data := domBenchFixture(b, "twitter.json")
	padded, n := benchPad(data)
	indexes, err := stage1.ScanIndexes(padded, n, nil)
	if err != nil {
		b.Fatal(err)
	}
	var parser Parser
	root, err := parser.ParsePadded(padded)
	if err != nil {
		b.Fatal(err)
	}
	wantMembers := root.Len()
	tape, nums, strs := parser.doc.tape, parser.doc.nums, parser.doc.strs

	b.SetBytes(int64(n))
	b.ReportAllocs()
	for b.Loop() {
		builder := domBuilder{
			b: padded, n: n, idx: indexes, idxLen: len(indexes) - 2, maxDepth: defaultMaxDepth,
			tape: tape[:0], nums: nums[:0], strs: strs[:0],
		}
		if err := builder.buildValue(); err != nil {
			b.Fatal(err)
		}
		if builder.pos != len(indexes)-2 ||
			uint8(builder.tape[0]>>tapeTagShift) != tagObjectStart ||
			(builder.tape[0]>>32)&0xffffff != uint64(wantMembers) {
			b.Fatal("stage 2 did not build the expected root")
		}
		tape, nums, strs = builder.tape, builder.nums, builder.strs
	}
}
