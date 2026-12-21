package sj

import "github.com/sleepingeight/sj/internal/minify"

// Minify removes JSON whitespace outside strings from src and writes the
// result to the start of dst, reusing dst capacity. It ignores the incoming
// length of dst and returns the minified bytes. It does not modify src, and
// dst must not alias src.
//
// Minify performs no validation beyond detecting an unclosed string. It does
// not validate grammar, numbers, control characters, or UTF-8, and copies
// bytes other than the four JSON whitespace bytes outside a string verbatim.
// On an unclosed string, it returns an empty slice and an *Error with
// CodeUnclosedString at offset len(src).
//
// To avoid allocation, reserve at least len(src) bytes of capacity in dst.
// Minify allocates only when cap(dst) < len(src) or when constructing an
// unclosed-string error whose offset is at least 64.
func Minify(dst, src []byte) ([]byte, error) {
	out, err := minify.Minify(dst, src)
	if err != nil {
		return out, errorFromInternal(err)
	}
	return out, nil
}

// MinifyString minifies src with a nil destination. It is equivalent to
// Minify(nil, src) and allocates the output buffer when needed. On an unclosed
// string, it returns an empty slice and an *Error with CodeUnclosedString at
// offset len(src).
func MinifyString(src []byte) ([]byte, error) {
	return Minify(nil, src)
}
