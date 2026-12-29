package utf8

import (
	stdutf8 "unicode/utf8"
	"unsafe"
)

// ValidString reports whether s is valid UTF-8.
func ValidString(s string) bool {
	if len(s) == 0 {
		return true
	}
	return validUTF8(unsafe.Slice(unsafe.StringData(s), len(s)), len(s))
}

// ReplaceInvalid returns s when s is valid UTF-8. Otherwise it returns a new
// string in which each invalid UTF-8 byte is replaced by U+FFFD. This matches
// the replacement that encoding/json applies to Go strings and to decoded
// JSON strings that contain invalid UTF-8.
func ReplaceInvalid(s string) string {
	if ValidString(s) {
		return s
	}
	src := unsafe.Slice(unsafe.StringData(s), len(s))
	return string(AppendReplaceInvalid(make([]byte, 0, len(src)+8), src))
}

// AppendReplaceInvalid appends src to dst. Valid UTF-8 bytes are copied
// unchanged. Each invalid UTF-8 byte becomes one U+FFFD (0xEF 0xBF 0xBD),
// which matches encoding/json's handling of invalid UTF-8 in JSON strings.
// The function uses unicode/utf8.DecodeRune, so truncated sequences, overlong
// encodings, surrogates, and out-of-range lead bytes follow the same rules as
// the standard library.
func AppendReplaceInvalid(dst []byte, src []byte) []byte {
	if len(src) == 0 {
		return dst
	}
	if validUTF8(src, len(src)) {
		return append(dst, src...)
	}
	for i := 0; i < len(src); {
		c := src[i]
		if c < stdutf8.RuneSelf {
			j := i + 1
			for j < len(src) && src[j] < stdutf8.RuneSelf {
				j++
			}
			dst = append(dst, src[i:j]...)
			i = j
			continue
		}
		r, size := stdutf8.DecodeRune(src[i:])
		if r == stdutf8.RuneError && size == 1 {
			dst = append(dst, 0xef, 0xbf, 0xbd)
			i++
			continue
		}
		dst = append(dst, src[i:i+size]...)
		i += size
	}
	return dst
}
