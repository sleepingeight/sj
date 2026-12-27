// Package utf8 validates UTF-8 encoded data.
package utf8

import stdutf8 "unicode/utf8"

// Valid reports whether b is valid UTF-8.
func Valid(b []byte) bool {
	return validUTF8(b, len(b))
}

// ValidPrefix reports whether b[:n] is valid UTF-8. It returns false when n is
// negative or larger than len(b).
func ValidPrefix(b []byte, n int) bool {
	if n < 0 || n > len(b) {
		return false
	}
	return validUTF8(b, n)
}

// ValidPrefixWithIncompleteTail reports whether b[:n] is valid UTF-8, or valid
// except for one truncated multi-byte sequence at the end. Callers use it
// before they validate an unclosed string, whose tail may be cut mid-sequence.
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
