package benchmarks

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/sleepingeight/sj"
)

// fixtureDirs are searched in order after $SJ_BENCH_JSONEXAMPLES and the
// optional local testdata copy. jsonexamples is not vendored.
var fixtureDirs = []string{
	filepath.Join("..", "simdjson", "jsonexamples"),
	filepath.Join("..", "simdjson", "buildm", "_deps", "simdjson-data-src", "jsonexamples"),
	filepath.Join("..", "..", "jsonexamples"),
	filepath.Join("..", "..", "buildm", "_deps", "simdjson-data-src", "jsonexamples"),
}

// fixturePath resolves a jsonexamples file or skips the benchmark.
func fixturePath(b *testing.B, name string) string {
	b.Helper()
	var dirs []string
	if dir := os.Getenv("SJ_BENCH_JSONEXAMPLES"); dir != "" {
		dirs = append(dirs, dir)
	}
	dirs = append(dirs, filepath.Join("testdata", "jsonexamples"))
	dirs = append(dirs, fixtureDirs...)
	for _, dir := range dirs {
		path := filepath.Join(dir, name)
		if info, err := os.Stat(path); err == nil && !info.IsDir() {
			return path
		}
	}
	b.Skipf("fixture %s not found; set SJ_BENCH_JSONEXAMPLES to a jsonexamples directory", name)
	return ""
}

// loadPadded loads a fixture as a padded string.
func loadPadded(b *testing.B, name string) sj.PaddedString {
	b.Helper()
	path := fixturePath(b, name)
	ps, err := sj.LoadPaddedString(path)
	if err != nil {
		b.Fatalf("load %s: %v", path, err)
	}
	return ps
}

// loadTwitter returns the raw twitter.json bytes.
func loadTwitter(b *testing.B) []byte {
	b.Helper()
	return loadPadded(b, "twitter.json").Bytes()
}

// benchPad returns a zero-padded copy of b, matching the old []byte
// contract. sj.PadBytes is not equivalent: it returns a space-padded view.
func benchPad(b []byte) []byte {
	return sj.Pad(string(b))
}
