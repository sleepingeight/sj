package encode

import (
	"strings"
	"testing"
)

// This file contains white-box microbenchmarks for the unexported escape kernel.

var appendJSONStringSink []byte

func BenchmarkAppendJSONStringPlain(b *testing.B) {
	s := []byte(strings.Repeat("the quick brown fox jumps over the lazy dog 0123456789 ", 20))
	dst := make([]byte, 0, 2048)
	b.SetBytes(int64(len(s)))
	b.ReportAllocs()
	for b.Loop() {
		appendJSONStringSink = appendJSONString(dst[:0], s, true)
	}
}

func BenchmarkAppendJSONStringEscapes(b *testing.B) {
	s := []byte(strings.Repeat("a\"b\\c\nd\te\x01f\x1fg ", 20))
	dst := make([]byte, 0, 2048)
	b.ReportAllocs()
	for b.Loop() {
		appendJSONStringSink = appendJSONString(dst[:0], s, true)
	}
}
