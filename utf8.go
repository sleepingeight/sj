package sj

import "github.com/sleepingeight/sj/internal/utf8"

// ValidateUTF8 reports whether b is valid UTF-8. It rejects overlong forms,
// surrogates, truncated sequences, and values above U+10FFFF. It does not
// allocate.
func ValidateUTF8(b []byte) bool {
	return utf8.Valid(b)
}

// ValidateUTF8String reports whether s is valid UTF-8 without copying the
// string. It does not allocate.
func ValidateUTF8String(s string) bool {
	return utf8.ValidString(s)
}
