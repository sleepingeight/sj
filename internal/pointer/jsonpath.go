package pointer

import (
	"strings"

	"github.com/sleepingeight/sj/internal/sjerr"
)

// PathSeg is one parsed JSONPath segment.
type PathSeg struct {
	// Key is the object key or numeric array-index text.
	Key string
	// Index is the decoded array index when IsIndex is true.
	Index int
	// IsIndex reports whether the segment was written as a bracket index.
	IsIndex bool
	// Wildcard reports whether the segment is a * wildcard.
	Wildcard bool
	// PointerStep reports that a numeric dot-step can address an array.
	PointerStep bool
}

// JSONPathToPointer converts a JSONPath expression to a JSON Pointer. An
// optional leading $, dot and bracket segments become /key steps with ~ and /
// escaped. Bracket-quoted keys lose their quotes. Malformed paths return
// CodeInvalidJSONPointer. It allocates the converted pointer.
func JSONPathToPointer(path string) (string, error) {
	if path == "$" {
		return "", nil
	}
	i := 0
	if len(path) > 0 && path[0] == '$' {
		i = 1
	}
	if i >= len(path) || (path[i] != '.' && path[i] != '[') {
		return "", sjerr.Static(sjerr.CodeInvalidJSONPointer)
	}
	var sb strings.Builder
	sb.Grow(len(path) * 2)
	for i < len(path) {
		switch path[i] {
		case '.':
			sb.WriteByte('/')
		case '[':
			sb.WriteByte('/')
			i++
			var quote byte
			if i < len(path) && (path[i] == '\'' || path[i] == '"') {
				quote = path[i]
				i++
			}
			keyEnd := byte(']')
			if quote != 0 {
				keyEnd = quote
			}
			for i < len(path) && path[i] != keyEnd {
				writePointerEscaped(&sb, path[i])
				i++
			}
			if quote != 0 {
				if i >= len(path) {
					return "", sjerr.Static(sjerr.CodeInvalidJSONPointer)
				}
				i++
			}
			if i >= len(path) || path[i] != ']' {
				return "", sjerr.Static(sjerr.CodeInvalidJSONPointer)
			}
		default:
			writePointerEscaped(&sb, path[i])
		}
		i++
	}
	return sb.String(), nil
}

func writePointerEscaped(sb *strings.Builder, c byte) {
	switch c {
	case '~':
		sb.WriteString("~0")
	case '/':
		sb.WriteString("~1")
	default:
		sb.WriteByte(c)
	}
}

// ParsePathInto parses path into segs, returning the segment count and
// whether segs was too small. When the buffer is too small, parsing stops and
// reports overflow true so the caller can retry with a larger slice. It does
// not allocate for unquoted paths or quoted keys without escapes. A quoted key
// with escapes allocates its decoded string.
func ParsePathInto(path string, segs []PathSeg) (int, bool, error) {
	return parsePathInto(path, segs, false)
}

// ParseWildcardPath parses a path for wildcard walks. Unquoted bracket
// segments must be numeric indexes, as in the C++ JSONPath parser.
func ParseWildcardPath(path string) ([]PathSeg, error) {
	var small [8]PathSeg
	n, overflow, err := parsePathInto(path, small[:], true)
	if err != nil {
		return nil, err
	}
	if !overflow {
		segs := make([]PathSeg, n)
		copy(segs, small[:n])
		return segs, nil
	}
	buf := make([]PathSeg, len(path)+1)
	n, overflow, err = parsePathInto(path, buf, true)
	if err != nil {
		return nil, err
	}
	if overflow {
		return nil, sjerr.Static(sjerr.CodeInvalidJSONPointer)
	}
	return buf[:n], nil
}

func parsePathInto(path string, segs []PathSeg, strict bool) (int, bool, error) {
	if len(path) == 0 {
		return 0, false, sjerr.Static(sjerr.CodeInvalidJSONPointer)
	}
	n := 0
	add := func(seg PathSeg) bool {
		if n == len(segs) {
			return false
		}
		segs[n] = seg
		n++
		return true
	}
	i := 0
	if path[0] == '$' {
		i = 1
	}
	for i < len(path) {
		switch path[i] {
		case '.':
			i++
			start := i
			for i < len(path) && path[i] != '.' && path[i] != '[' {
				i++
			}
			name := path[start:i]
			if name == "" && (i != len(path) || path[0] != '$') {
				return 0, false, sjerr.Static(sjerr.CodeInvalidJSONPointer)
			}
			var seg PathSeg
			switch {
			case name == "*":
				seg.Wildcard = true
			case isAllDigits(name):
				seg.Key = name
				seg.PointerStep = true
			default:
				seg.Key = name
			}
			if !add(seg) {
				return n, true, nil
			}
		case '[':
			i++
			if i >= len(path) {
				return 0, false, sjerr.Static(sjerr.CodeInvalidJSONPointer)
			}
			if path[i] == '*' {
				if i+1 >= len(path) || path[i+1] != ']' {
					return 0, false, sjerr.Static(sjerr.CodeInvalidJSONPointer)
				}
				if !add(PathSeg{Wildcard: true}) {
					return n, true, nil
				}
				i += 2
				continue
			}
			if path[i] == '\'' || path[i] == '"' {
				quote := path[i]
				i++
				start := i
				hasEscape := false
				closed := false
				for i < len(path) {
					if path[i] == '\\' && i+1 < len(path) {
						hasEscape = true
						i += 2
						continue
					}
					if path[i] == quote {
						closed = true
						i++
						break
					}
					i++
				}
				if !closed || i >= len(path) || path[i] != ']' {
					return 0, false, sjerr.Static(sjerr.CodeInvalidJSONPointer)
				}
				end := i - 1
				key := path[start:end]
				if hasEscape {
					var sb strings.Builder
					sb.Grow(end - start)
					for j := start; j < end; {
						if path[j] == '\\' && j+1 < end {
							j++
							sb.WriteByte(path[j])
							j++
							continue
						}
						sb.WriteByte(path[j])
						j++
					}
					key = sb.String()
				}
				i++
				if !add(PathSeg{Key: key}) {
					return n, true, nil
				}
				continue
			}
			start := i
			for i < len(path) && path[i] != ']' {
				i++
			}
			if i >= len(path) {
				return 0, false, sjerr.Static(sjerr.CodeInvalidJSONPointer)
			}
			content := path[start:i]
			i++
			if !isAllDigits(content) {
				if strict {
					return 0, false, sjerr.Static(sjerr.CodeInvalidJSONPointer)
				}
				if !add(PathSeg{Key: content, PointerStep: true}) {
					return n, true, nil
				}
				continue
			}
			// Keep the raw text and defer range validation to the walk so a
			// wildcard branch can skip a failing index.
			idx, err := ParseArrayIndex(content)
			if err != nil {
				idx = -1
			}
			if !add(PathSeg{Key: content, Index: idx, IsIndex: true}) {
				return n, true, nil
			}
		default:
			return 0, false, sjerr.Static(sjerr.CodeInvalidJSONPointer)
		}
	}
	return n, false, nil
}

// ParsePath parses path into a newly allocated segment slice and allocates any
// quoted key requiring unescaping.
func ParsePath(path string) ([]PathSeg, error) {
	var small [8]PathSeg
	n, overflow, err := ParsePathInto(path, small[:])
	if err != nil {
		return nil, err
	}
	if !overflow {
		segs := make([]PathSeg, n)
		copy(segs, small[:n])
		return segs, nil
	}
	buf := make([]PathSeg, len(path)+1)
	n, overflow, err = ParsePathInto(path, buf)
	if err != nil {
		return nil, err
	}
	if overflow {
		return nil, sjerr.Static(sjerr.CodeInvalidJSONPointer)
	}
	return buf[:n], nil
}

func isAllDigits(s string) bool {
	if s == "" {
		return false
	}
	for i := 0; i < len(s); i++ {
		if s[i] < '0' || s[i] > '9' {
			return false
		}
	}
	return true
}

// IsMatchingFailure reports whether err means a path segment matched nothing,
// so wildcard walks can skip it. It does not allocate.
func IsMatchingFailure(err error) bool {
	switch sjerr.CodeOf(err) {
	case sjerr.CodeNoSuchField,
		sjerr.CodeIndexOutOfBounds,
		sjerr.CodeIncorrectType,
		sjerr.CodeInvalidJSONPointer:
		return true
	}
	return false
}

// WildcardFollows reports whether any segment from index i onward is a
// wildcard. It does not allocate.
func WildcardFollows(segs []PathSeg, i int) bool {
	for ; i < len(segs); i++ {
		if segs[i].Wildcard || strings.Contains(segs[i].Key, "*") {
			return true
		}
	}
	return false
}
