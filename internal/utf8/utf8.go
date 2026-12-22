// Package utf8 validates UTF-8 encoded data.
package utf8

import (
	stdutf8 "unicode/utf8"
	"unsafe"
)

// Valid reports whether b is valid UTF-8.
func Valid(b []byte) bool {
	return validUTF8Impl(b, len(b))
}

// ValidString reports whether s is valid UTF-8 without copying the string.
func ValidString(s string) bool {
	if len(s) == 0 {
		return true
	}
	return validUTF8Impl(unsafe.Slice(unsafe.StringData(s), len(s)), len(s))
}

// ValidPrefix reports whether b[:n] is valid UTF-8. It returns false when n is
// negative or larger than len(b).
func ValidPrefix(b []byte, n int) bool {
	if n < 0 || n > len(b) {
		return false
	}
	return validUTF8Impl(b, n)
}

// ValidWithIncompleteTail reports whether b[:n] contains valid UTF-8 followed
// by either a complete or truncated multi-byte sequence at the end of an
// unclosed JSON string. The byte at stringStart must be the opening quote.
func ValidWithIncompleteTail(b []byte, n, stringStart int) bool {
	if n < 0 || n > len(b) || stringStart < 0 || stringStart >= n {
		return false
	}
	if b[stringStart] != '"' || !stdutf8.Valid(b[:stringStart]) {
		return false
	}

	content := b[stringStart+1 : n]
	if stdutf8.Valid(content) {
		return true
	}

	// An incomplete trailing rune can be shortened by one to three bytes.
	for cut := 1; cut <= 3 && cut <= len(content); cut++ {
		prefix := content[:len(content)-cut]
		tail := content[len(content)-cut:]
		if stdutf8.Valid(prefix) && !stdutf8.FullRune(tail) {
			return true
		}
	}
	return false
}

// ValidPrefixWithIncompleteTail reports whether b[:n] is valid UTF-8, or valid
// except for one truncated multi-byte sequence at the end. It mirrors the C++
// trim_partial_utf8 behavior used before validating an unclosed string.
func ValidPrefixWithIncompleteTail(b []byte, n int) bool {
	if n < 0 || n > len(b) {
		return false
	}
	if ValidPrefix(b, n) {
		return true
	}
	for cut := 1; cut <= 3 && cut <= n; cut++ {
		if ValidPrefix(b, n-cut) && !stdutf8.FullRune(b[n-cut:n]) {
			return true
		}
	}
	return false
}
