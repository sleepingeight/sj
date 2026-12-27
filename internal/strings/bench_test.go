package strings

import (
	"bytes"
	"encoding/json"
	"strconv"
	"testing"
)

// White-box microbenchmarks for the unescape kernel.

var unescapeSink []byte

func BenchmarkUnescapeString(b *testing.B) {
	for _, size := range []int{64, 256, 1024} {
		b.Run(stringSizeName(size)+"/plain", func(b *testing.B) {
			token := make([]byte, 0, size+2)
			token = append(token, '"')
			token = append(token, bytes.Repeat([]byte{'a'}, size)...)
			token = append(token, '"')
			benchmarkUnescapeString(b, token)
		})
		b.Run(stringSizeName(size)+"/escaped", func(b *testing.B) {
			body := bytes.Repeat([]byte(`\n`), size/2)
			token := make([]byte, 0, len(body)+2)
			token = append(token, '"')
			token = append(token, body...)
			token = append(token, '"')
			benchmarkUnescapeString(b, token)
		})
	}
}

func BenchmarkUnescapeStringShort(b *testing.B) {
	for _, size := range []int{16, 24, 31} {
		b.Run(stringSizeName(size)+"/plain", func(b *testing.B) {
			token := make([]byte, 0, size+2)
			token = append(token, '"')
			token = append(token, bytes.Repeat([]byte{'a'}, size)...)
			token = append(token, '"')
			benchmarkUnescapeString(b, token)
		})
		b.Run(stringSizeName(size)+"/escaped", func(b *testing.B) {
			body := bytes.Repeat([]byte{'a'}, size)
			middle := size / 2
			body = append(body[:middle], append([]byte(`\n`), body[middle:]...)...)
			token := make([]byte, 0, len(body)+2)
			token = append(token, '"')
			token = append(token, body...)
			token = append(token, '"')
			benchmarkUnescapeString(b, token)
		})
	}
}

func benchmarkUnescapeString(b *testing.B, token []byte) {
	var want string
	if err := json.Unmarshal(token, &want); err != nil {
		b.Fatal(err)
	}
	got, err := UnescapeString(token, 0, len(token), nil)
	if err != nil || string(got) != want {
		b.Fatalf("unescaped string: got %q, err=%v, want %q", got, err, want)
	}
	b.SetBytes(int64(len(token) - 2))
	b.ReportAllocs()
	for b.Loop() {
		var err error
		unescapeSink, err = UnescapeString(token, 0, len(token), unescapeSink[:0])
		if err != nil {
			b.Fatal(err)
		}
	}
}

func stringSizeName(size int) string {
	switch size {
	case 16, 24, 31:
		return strconv.Itoa(size) + "B"
	case 64:
		return "64B"
	case 256:
		return "256B"
	default:
		return "1KiB"
	}
}
