// Package pointer parses JSON Pointer and JSONPath expressions.
package pointer

import (
	"strings"

	"github.com/sleepingeight/sj/internal/sjerr"
)

// ParseArrayIndex parses a JSON Pointer array index segment. Leading zeros are
// invalid except "0" itself. It does not allocate.
func ParseArrayIndex(seg string) (int, error) {
	if seg == "" {
		return 0, sjerr.Static(sjerr.CodeInvalidJSONPointer)
	}
	if len(seg) > 1 && seg[0] == '0' {
		return 0, sjerr.Static(sjerr.CodeInvalidJSONPointer)
	}
	const maxInt = int(^uint(0) >> 1)
	n := 0
	overflow := false
	for i := 0; i < len(seg); i++ {
		c := seg[i]
		if c < '0' || c > '9' {
			return 0, sjerr.Static(sjerr.CodeInvalidJSONPointer)
		}
		d := int(c - '0')
		if !overflow {
			if n > (maxInt-d)/10 {
				overflow = true
			} else {
				n = n*10 + d
			}
		}
	}
	if overflow {
		return 0, sjerr.Static(sjerr.CodeIndexOutOfBounds)
	}
	return n, nil
}

// UnescapePointerSeg decodes ~1 and ~0 escapes in a JSON Pointer segment. It
// returns seg without allocating when seg contains no escapes. Escaped
// segments allocate a decoded string.
func UnescapePointerSeg(seg string) (string, error) {
	if !strings.Contains(seg, "~") {
		return seg, nil
	}
	var b strings.Builder
	b.Grow(len(seg))
	for i := 0; i < len(seg); i++ {
		if seg[i] == '~' {
			if i+1 >= len(seg) {
				return "", sjerr.Static(sjerr.CodeInvalidJSONPointer)
			}
			switch seg[i+1] {
			case '0':
				b.WriteByte('~')
			case '1':
				b.WriteByte('/')
			default:
				return "", sjerr.Static(sjerr.CodeInvalidJSONPointer)
			}
			i++
		} else {
			b.WriteByte(seg[i])
		}
	}
	return b.String(), nil
}

// SplitPointer splits and unescapes a JSON Pointer into segments. It allocates
// the segment slice and any escaped segment strings.
func SplitPointer(ptr string) ([]string, error) {
	if ptr == "" {
		return nil, nil
	}
	if ptr[0] != '/' {
		return nil, sjerr.Static(sjerr.CodeInvalidJSONPointer)
	}
	parts := strings.Split(ptr[1:], "/")
	for i, p := range parts {
		u, err := UnescapePointerSeg(p)
		if err != nil {
			return nil, err
		}
		parts[i] = u
	}
	return parts, nil
}

// WellFormed reports whether ptr is a syntactically valid JSON Pointer. It
// does not allocate.
func WellFormed(ptr string) bool {
	if ptr == "" {
		return true
	}
	if ptr[0] != '/' {
		return false
	}
	for i := 0; i < len(ptr); i++ {
		if ptr[i] != '~' {
			continue
		}
		if i+1 >= len(ptr) || (ptr[i+1] != '0' && ptr[i+1] != '1') {
			return false
		}
		i++
	}
	return true
}

// ParseArrayToken parses one array-index token from a JSON Pointer or JSONPath
// segment. A terminal "-" reports CodeIndexOutOfBounds; a non-digit reports
// CodeIncorrectType; a leading zero reports CodeInvalidJSONPointer; overflow
// reports CodeIndexOutOfBounds.
func ParseArrayToken(seg string, more bool) (int, error) {
	if seg == "" {
		return 0, sjerr.Static(sjerr.CodeInvalidJSONPointer)
	}
	if seg == "-" && !more {
		return 0, sjerr.Static(sjerr.CodeIndexOutOfBounds)
	}
	const maxInt = int(^uint(0) >> 1)
	value := 0
	for i := range len(seg) {
		c := seg[i]
		if c < '0' || c > '9' {
			return 0, sjerr.Static(sjerr.CodeIncorrectType)
		}
		if i > 0 && seg[0] == '0' {
			return 0, sjerr.Static(sjerr.CodeInvalidJSONPointer)
		}
		d := int(c - '0')
		if value > (maxInt-d)/10 {
			return 0, sjerr.Static(sjerr.CodeIndexOutOfBounds)
		}
		value = value*10 + d
	}
	return value, nil
}
