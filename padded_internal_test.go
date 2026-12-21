package sj

import (
	"bytes"
	"testing"
)

// TestPadInputReuse checks that padInput reuses spare capacity, copies the
// content, and clears the padding tail even when the previous padding was dirty.
func TestPadInputReuse(t *testing.T) {
	buf := make([]byte, 0, 256)
	padded, n := padInput(buf, []byte("abc"))
	if n != 3 || string(padded[:3]) != "abc" || len(padded) != 3+Padding {
		t.Fatalf("padInput = %q, len %d, n %d", padded[:3], len(padded), n)
	}
	for i, b := range padded[3:] {
		if b != 0 {
			t.Fatalf("padInput tail byte %d = %d, want 0", i, b)
		}
	}

	// Dirty the old padding and verify reuse still produces a clean tail.
	padded[3] = 'x'
	padded2, n2 := padInput(padded[:0], []byte("xy"))
	if n2 != 2 || string(padded2[:2]) != "xy" || len(padded2) != 2+Padding {
		t.Fatalf("reused padInput = %q, len %d, n %d", padded2[:2], len(padded2), n2)
	}
	for i, b := range padded2[2:] {
		if b != 0 {
			t.Fatalf("reused padInput tail byte %d = %d, want 0", i, b)
		}
	}
}

// TestPadInputContent checks the internal helper that extends a parser buffer
// without clearing its tail.
func TestPadInputContent(t *testing.T) {
	padded, n := padInputContent(nil, []byte("hello"))
	if n != 5 || string(padded[:5]) != "hello" || len(padded) != 5+Padding {
		t.Fatalf("padInputContent = %q, len %d, n %d", padded[:5], len(padded), n)
	}

	reused, n := padInputContent(padded[:0], []byte("hi"))
	if n != 2 || string(reused[:2]) != "hi" || len(reused) != 2+Padding {
		t.Fatalf("reused padInputContent = %q, len %d, n %d", reused[:2], len(reused), n)
	}
}

// TestStringBytesViewRemoveBOM checks the helpers used to inspect strings and
// strip a leading UTF-8 byte order mark without copying.
func TestStringBytesViewRemoveBOM(t *testing.T) {
	t.Run("stringBytesView", func(t *testing.T) {
		if got := stringBytesView(""); got != nil {
			t.Errorf("stringBytesView(empty) = %v, want nil", got)
		}
		view := stringBytesView("hello")
		if !bytes.Equal(view, []byte("hello")) {
			t.Errorf("stringBytesView = %q, want hello", view)
		}
	})

	t.Run("removeUTF8BOM", func(t *testing.T) {
		b := []byte("\xef\xbb\xbf{}")
		trimmed, n := removeUTF8BOM(b, len(b))
		if n != 2 || !bytes.Equal(trimmed, []byte("{}")) {
			t.Errorf("removeUTF8BOM = %q, n %d", trimmed, n)
		}

		same, n := removeUTF8BOM([]byte("{}"), 2)
		if n != 2 || !bytes.Equal(same, []byte("{}")) {
			t.Errorf("removeUTF8BOM without BOM = %q, n %d", same, n)
		}
	})
}
