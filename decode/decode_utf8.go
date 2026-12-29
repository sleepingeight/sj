package decode

import (
	"encoding/binary"
	stdutf8 "unicode/utf8"

	sjutf8 "github.com/sleepingeight/sj/internal/utf8"
)

// The document flag it.fixUTF8 is true only when the scanner reported invalid
// UTF-8 somewhere in the document. Every helper below is then cheap to call on
// valid documents: the caller tests it.fixUTF8 first, so a valid document runs
// no UTF-8 work in string materialization.

// needsUTF8Fix reports whether b[:n] holds invalid UTF-8. An ASCII-only input
// needs no validation. The shortcut scanners use it for documents that the
// scanner validated too little to report Result.UTF8OK.
func needsUTF8Fix(b []byte, n int) bool {
	hasHigh := false
	i := 0
	for ; i+8 <= n; i += 8 {
		if binary.LittleEndian.Uint64(b[i:])&swarHighs != 0 {
			hasHigh = true
			break
		}
	}
	if !hasHigh {
		for ; i < n; i++ {
			if b[i] >= stdutf8.RuneSelf {
				hasHigh = true
				break
			}
		}
	}
	if !hasHigh {
		return false
	}
	return !sjutf8.ValidPrefix(b, n)
}

// fixString replaces invalid UTF-8 bytes in s with U+FFFD when the document
// holds invalid UTF-8. It returns s unchanged otherwise.
func (it *iterator) fixString(s string) string {
	if !it.fixUTF8 {
		return s
	}
	return sjutf8.ReplaceInvalid(s)
}

// fixUTF8Bytes returns b unchanged when the document holds valid UTF-8 or b
// is valid UTF-8. Otherwise it returns a new slice with each invalid byte
// replaced by U+FFFD.
func (it *iterator) fixUTF8Bytes(b []byte) []byte {
	if !it.fixUTF8 || sjutf8.ValidPrefix(b, len(b)) {
		return b
	}
	return sjutf8.AppendReplaceInvalid(nil, b)
}

// fixUTF8Buf replaces invalid bytes in dst[base:] with U+FFFD when the
// document holds invalid UTF-8. The fast path is small enough to inline so
// valid documents pay only the flag test.
func (it *iterator) fixUTF8Buf(dst []byte, base int) []byte {
	if !it.fixUTF8 {
		return dst
	}
	return fixUTF8BufSlow(dst, base)
}

func fixUTF8BufSlow(dst []byte, base int) []byte {
	if !sjutf8.ValidPrefix(dst[base:], len(dst)-base) {
		// AppendReplaceInvalid cannot read a source that shares the
		// destination backing array: replacement grows the written bytes and
		// would overwrite unread source. Expand the replacement into a fresh
		// slice first.
		fixed := sjutf8.AppendReplaceInvalid(nil, dst[base:])
		dst = append(dst[:base], fixed...)
	}
	return dst
}
