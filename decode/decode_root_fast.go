package decode

// Single-pass validation and root-span scan for raw root targets.
//
// A raw root target receives the root value bytes verbatim: RawMessage,
// RawString, and json.Unmarshaler hooks such as RawMessage or jsontext.Value.
// encoding/json validates the whole document before it hands the bytes to the
// hook. The generic UnmarshalJSON path does that with the structural-index
// scan followed by validateSyntaxRoot. This file fuses both into one pass
// that validates grammar, escapes, numbers, nesting depth, trailing content,
// and UTF-8, and that returns the byte span of the root value. Any input the
// scanner declines falls back to the generic path, which produces the exact
// error code, offset, and precedence. The scanner therefore only needs to
// match the acceptance of the generic path on valid documents and on the
// span it hands to the hook.

import (
	"encoding/json"
	"math/bits"
	"reflect"
	"unsafe"
)

// fastASCIIMask returns 0x80 in each byte lane of w that holds '"', '\\', or
// a byte below 0x20. Bytes with the high bit set are never flagged. A flagged
// lane that borrows from a neighboring zero lane only sets extra lanes after
// a real special byte, so the lowest set lane is always a real special byte.
func fastASCIIMask(w uint64) uint64 {
	const ones = 0x0101010101010101
	vq := w ^ (ones * '"')
	vb := w ^ (ones * '\\')
	ctl := w - (ones * 0x20)
	sp := ((vq-ones)&^vq | (vb-ones)&^vb | ctl&^w) & 0x8080808080808080
	return sp
}

// fastStringEnd scans the body of a JSON string starting at b[i], just past
// the opening quote. It returns the index just past the closing quote,
// whether the body holds a byte with the high bit set, and whether the
// string is valid. UTF-8 validation is left to the caller, which validates
// the spans that hold high bytes in one pass each.
func fastStringEnd(b []byte, i int) (int, bool, bool) {
	n := len(b)
	p := unsafe.Pointer(unsafe.SliceData(b))
	hasHigh := false
	for {
		for i+8 <= n {
			w := *(*uint64)(unsafe.Add(p, i))
			if w&swarHighs != 0 {
				hasHigh = true
			}
			sp := fastASCIIMask(w)
			if sp == 0 {
				i += 8
				continue
			}
			k := int(bits.TrailingZeros64(sp) >> 3)
			switch b[i+k] {
			case '"':
				return i + k + 1, hasHigh, true
			case '\\':
				i += k + 1
				goto escape
			default:
				// A control byte, or a mask false positive that follows one.
				return 0, false, false
			}
		}
		// Fewer than eight bytes remain in the document.
		for i < n {
			c := b[i]
			switch {
			case c == '"':
				return i + 1, hasHigh, true
			case c == '\\':
				i++
				goto escape
			case c < 0x20:
				return 0, false, false
			default:
				if c >= 0x80 {
					hasHigh = true
				}
				i++
			}
		}
		return 0, false, false
	escape:
		if i >= n {
			return 0, false, false
		}
		switch b[i] {
		case '"', '\\', '/', 'b', 'f', 'n', 'r', 't':
			i++
		case 'u':
			if i+4 >= n || !validJSONHexByte[b[i+1]] ||
				!validJSONHexByte[b[i+2]] || !validJSONHexByte[b[i+3]] ||
				!validJSONHexByte[b[i+4]] {
				return 0, false, false
			}
			i += 5
		default:
			return 0, false, false
		}
	}
}

// fastSpace skips JSON whitespace from i. Indentation runs of spaces, which
// dominate pretty-printed documents, advance eight bytes per step.
func fastSpace(b []byte, i, n int) int {
	const spaces = 0x2020202020202020
	p := unsafe.Pointer(unsafe.SliceData(b))
	for i < n {
		if i+8 <= n && *(*uint64)(unsafe.Add(p, i)) == spaces {
			i += 8
			continue
		}
		if byteClass[b[i]]&bcSpace == 0 {
			return i
		}
		i++
	}
	return i
}

// rootFastWholeDocUTF8 is the input size at or below which the optimistic
// decoder validates the UTF-8 of the whole input once.
const rootFastWholeDocUTF8 = 1 << 16

// validRootFast validates b as one JSON document and returns the byte span of
// its root value. The span excludes leading and trailing whitespace, matching
// the bytes that decodeRootRawHook hands to a raw target. ok is false for any
// input that needs the generic path, including all invalid documents.
func validRootFast(b []byte, _ bool) (rootStart, rootEnd int, ok bool) {
	n := len(b)
	i := 0
	depth := 0
	var stackBits uint64
	var stackExtra []uint8

parseValue:
	if i < n && b[i] <= ' ' {
		i = fastSpace(b, i, n)
	}
	if i >= n {
		return 0, 0, false
	}
	if depth == 0 {
		rootStart = i
	}
	c := b[i]
	switch c {
	case '{':
		if depth == maxValidDepth {
			return 0, 0, false
		}
		depth++
		if depth <= 64 {
			stackBits &^= 1 << uint(depth-1)
		} else {
			stackExtra = validStackSet(stackExtra, depth, false)
		}
		i++
		if i < n && b[i] <= ' ' {
			i = fastSpace(b, i, n)
		}
		if i >= n {
			return 0, 0, false
		}
		c = b[i]
		if c == '}' {
			depth--
			i++
			goto afterValue
		}
		if c != '"' {
			return 0, 0, false
		}
		next, _, strOK := fastStringEnd(b, i+1)
		if !strOK {
			return 0, 0, false
		}
		i = next
		if i < n && b[i] <= ' ' {
			i = fastSpace(b, i, n)
		}
		if i >= n || b[i] != ':' {
			return 0, 0, false
		}
		i++
		goto parseValue
	case '[':
		if depth == maxValidDepth {
			return 0, 0, false
		}
		depth++
		if depth <= 64 {
			stackBits |= 1 << uint(depth-1)
		} else {
			stackExtra = validStackSet(stackExtra, depth, true)
		}
		i++
		if i < n && b[i] <= ' ' {
			i = fastSpace(b, i, n)
		}
		if i >= n {
			return 0, 0, false
		}
		if b[i] == ']' {
			depth--
			i++
			goto afterValue
		}
		goto parseValue
	case '"':
		next, _, strOK := fastStringEnd(b, i+1)
		if !strOK {
			return 0, 0, false
		}
		i = next
	case 't', 'f', 'n':
		k, length := atomKindAt(b, i, n)
		if k == scalarNone {
			return 0, 0, false
		}
		i += length
	case '-':
		next, numOK := validJSONNumber(b, i)
		if !numOK {
			return 0, 0, false
		}
		i = next
	default:
		if c < '0' || c > '9' {
			return 0, 0, false
		}
		next, numOK := validJSONNumber(b, i)
		if !numOK {
			return 0, 0, false
		}
		i = next
	}

afterValue:
	valueEnd := i
	if i < n && b[i] <= ' ' {
		i = fastSpace(b, i, n)
	}
	if depth == 0 {
		if i != n {
			return 0, 0, false
		}
		return rootStart, valueEnd, true
	}
	if i >= n {
		return 0, 0, false
	}
	c = b[i]
	isArr := false
	if depth <= 64 {
		isArr = stackBits&(1<<uint(depth-1)) != 0
	} else {
		isArr = validStackIsArray(stackExtra, depth)
	}
	if isArr {
		switch c {
		case ',':
			i++
			goto parseValue
		case ']':
			depth--
			i++
			goto afterValue
		}
		return 0, 0, false
	}
	switch c {
	case ',':
		i++
		if i < n && b[i] <= ' ' {
			i = fastSpace(b, i, n)
		}
		if i >= n || b[i] != '"' {
			return 0, 0, false
		}
		next, _, strOK := fastStringEnd(b, i+1)
		if !strOK {
			return 0, 0, false
		}
		i = next
		if i < n && b[i] <= ' ' {
			i = fastSpace(b, i, n)
		}
		if i >= n || b[i] != ':' {
			return 0, 0, false
		}
		i++
		goto parseValue
	case '}':
		depth--
		i++
		goto afterValue
	}
	return 0, 0, false
}

// decodeRootRawFast validates b in one pass and decodes a raw root target.
// handled is false when the input or target needs the generic path.
func decodeRootRawFast(b []byte, out any, rawUTF8 bool) (bool, error) {
	var kind uint8
	var u json.Unmarshaler
	switch p := out.(type) {
	case *RawMessage:
		if p == nil {
			return false, nil
		}
		kind = 1
	case *RawString:
		if p == nil {
			return false, nil
		}
		kind = 2
	default:
		um, isU := out.(json.Unmarshaler)
		if !isU {
			return false, nil
		}
		rv := reflect.ValueOf(out)
		if rv.Kind() != reflect.Pointer || rv.IsNil() {
			return false, nil
		}
		// A pointer to a slice of structs may be claimed by the direct
		// struct-slice decoders before the raw hook runs. Leave those to
		// the generic path, which keeps that ordering.
		if elem := rv.Elem(); elem.Kind() == reflect.Slice &&
			elem.Type().Elem().Kind() == reflect.Struct {
			return false, nil
		}
		u = um
		kind = 3
	}
	start, end, ok := validRootFast(b, rawUTF8)
	if !ok || end <= start {
		return false, nil
	}
	switch kind {
	case 1:
		*out.(*RawMessage) = append([]byte(nil), b[start:end]...)
		return true, nil
	case 2:
		if b[start] != '"' {
			return false, nil
		}
		*out.(*RawString) = append([]byte(nil), b[start:end]...)
		return true, nil
	}
	return true, u.UnmarshalJSON(b[start:end:end])
}
