package sj_test

import (
	"strings"
	"testing"

	"github.com/sleepingeight/sj"
)

// cppPaddingIsZero checks the zero padding contract of
// tests/padded_string_builder_padding_tests.cpp.
func cppPaddingIsZero(t *testing.T, p sj.PaddedString) {
	t.Helper()
	for i := p.Len(); i < len(p); i++ {
		if p[i] != 0 {
			t.Fatalf("non-zero padding byte at offset %d: %d", i, p[i])
		}
	}
}

// TestPaddedStringCPPBuilderPaddingParity ports the cases of
// tests/padded_string_builder_padding_tests.cpp: convert returns zero
// padding, and String prints exactly the content.
func TestPaddedStringCPPBuilderPaddingParity(t *testing.T) {
	t.Run("small convert", func(t *testing.T) {
		var b sj.PaddedStringBuilder
		b.AppendString("[1,2]")
		p := b.ConvertPaddedString()
		if p.Len() != 5 || p.String() != "[1,2]" {
			t.Fatalf("convert = len %d, %q", p.Len(), p.String())
		}
		cppPaddingIsZero(t, p)
	})

	t.Run("grown convert", func(t *testing.T) {
		var b sj.PaddedStringBuilder
		var expected strings.Builder
		for range 1000 {
			b.AppendString("12345,")
			expected.WriteString("12345,")
		}
		p := b.ConvertPaddedString()
		if p.Len() != expected.Len() || p.String() != expected.String() {
			t.Fatalf("convert = len %d, want %d", p.Len(), expected.Len())
		}
		cppPaddingIsZero(t, p)
	})

	t.Run("empty convert", func(t *testing.T) {
		var zero sj.PaddedStringBuilder
		p := zero.ConvertPaddedString()
		if p.Len() != 0 || p.String() != "" {
			t.Fatalf("zero convert = len %d, %q", p.Len(), p.String())
		}
		reserved := sj.NewPaddedStringBuilder(100)
		q := reserved.ConvertPaddedString()
		if q.Len() != 0 || q.String() != "" {
			t.Fatalf("reserved convert = len %d, %q", q.Len(), q.String())
		}
		cppPaddingIsZero(t, q)
	})

	t.Run("print default", func(t *testing.T) {
		var p sj.PaddedString
		if got := p.String(); got != "" {
			t.Fatalf("default String() = %q, want empty", got)
		}
	})

	t.Run("print embedded null", func(t *testing.T) {
		const input = "a\x00b"
		p := sj.NewPaddedStringFromString(input)
		if got := p.String(); got != input {
			t.Fatalf("String() = %q, want %q", got, input)
		}
	})
}
