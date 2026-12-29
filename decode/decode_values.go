package decode

import (
	"bytes"
	"encoding/binary"
	"errors"
	"math"
	"strconv"
	"unsafe"

	"github.com/sleepingeight/sj"

	"github.com/sleepingeight/sj/internal/number"
	"github.com/sleepingeight/sj/internal/scan"
	sjstrings "github.com/sleepingeight/sj/internal/strings"
)

// valueTypeAt returns the JSON type of the value starting at index pos,
// matching jsonValue.Type.
func (it *iterator) valueTypeAt(pos int) (jsonType, error) {
	if pos >= it.count() {
		return jsonTypeNull, errAt(sj.CodeIncomplete, int64(it.n))
	}
	switch it.byteAt(pos) {
	case '{':
		return jsonTypeObject, nil
	case '[':
		return jsonTypeArray, nil
	case '"':
		return jsonTypeString, nil
	case 't', 'f':
		return jsonTypeBool, nil
	case 'n':
		return jsonTypeNull, nil
	default:
		return jsonTypeNumber, nil
	}
}

// countArrayAt counts the array elements at index pos, matching
// Array.CountElements. The syntax walk records the bounds of every container
// in the document, so a call counts the top-level elements of the array while
// jumping over nested containers, which keeps nested and recursive documents
// linear.
func (it *iterator) countArrayAt(pos int) (int, error) {
	if n, ok := it.containerCountAt(pos); ok {
		return n, nil
	}
	total := it.count()
	maxDepth := int(it.maxDepth & depthMask)
	p := pos + 1
	n := 0
	for {
		if p >= total {
			return 0, errAt(sj.CodeIncomplete, int64(it.n))
		}
		c := it.byteAt(p)
		if c == ']' {
			return n, nil
		}
		if c == ',' {
			p++
			continue
		}
		if c == '"' {
			if p+1 >= total {
				return 0, errAt(sj.CodeUnclosedString, int64(it.n))
			}
			p += 2
			n++
			continue
		}
		if c != '{' && c != '[' {
			p++
			n++
			continue
		}
		depth := 1
		p++
		for uint(p) < uint(total) {
			if depth > maxDepth {
				return 0, it.dead(sj.CodeDepth, int64(it.at(p)))
			}
			switch it.byteAt(p) {
			case '"':
				p += 2
			case '{', '[':
				depth++
				p++
			case '}', ']':
				depth--
				p++
				if depth == 0 {
					goto containerDone
				}
			default:
				p++
			}
		}
		return 0, it.dead(sj.CodeIncomplete, int64(it.n))
	containerDone:
		n++
	}
}

// decodeStringAt decodes the string token starting at index pos, matching
// jsonValue.decodeStringToken.
func (it *iterator) decodeStringAt(pos int) (string, error) {
	if pos >= it.count() {
		return "", errAt(sj.CodeIncomplete, int64(it.n))
	}
	if it.byteAt(pos) != '"' {
		return "", sj.ErrorAt(sj.CodeIncorrectType, -1)
	}
	if pos+1 >= it.count() {
		return "", errAt(sj.CodeUnclosedString, int64(it.n))
	}
	start := it.at(pos)
	end := it.at(pos+1) + 1
	body := it.b[start+1 : end-1]
	if it.noBackslash {
		return it.fixString(string(body)), nil
	}
	if len(body) < 16 {
		if !hasBackslash(body) {
			return it.fixString(string(body)), nil
		}
	} else if bytes.IndexByte(body, '\\') < 0 {
		return it.fixString(string(body)), nil
	}
	it.scratch = it.scratch[:0]
	out, err := sjstrings.UnescapeString(it.b, start, end, it.scratch)
	if err != nil {
		return "", err
	}
	it.scratch = out
	return it.fixString(string(out)), nil
}

// bytesToStringView makes a string from a slice without a copy. No code may
// change the slice backing array after the string exists.
func bytesToStringView(b []byte) string {
	if len(b) == 0 {
		return ""
	}
	return unsafe.String(&b[0], len(b))
}

// decodeStringAppendAt appends the decoded string token bytes at index pos to
// dst. It returns the updated buffer and a string that views the appended
// bytes.
func (it *iterator) decodeStringAppendAt(pos int, dst []byte) ([]byte, string, error) {
	if pos >= it.count() {
		return dst, "", errAt(sj.CodeIncomplete, int64(it.n))
	}
	if it.byteAt(pos) != '"' {
		return dst, "", sj.ErrorAt(sj.CodeIncorrectType, -1)
	}
	if pos+1 >= it.count() {
		return dst, "", errAt(sj.CodeUnclosedString, int64(it.n))
	}
	start := it.at(pos)
	end := it.at(pos+1) + 1
	return it.decodeStringAppendRange(start, end, dst)
}

// decodeStringAppendRange appends the string token at b[start+1:end-1] to
// dst. The quoted body of the token occupies that range. A caller that
// already checked the token bounds uses this function and does not look up
// the structural indexes twice.
func (it *iterator) decodeStringAppendRange(start, end int, dst []byte) ([]byte, string, error) {
	bodyStart := start + 1
	bodyLen := end - 1 - bodyStart
	if it.noBackslash {
		base := len(dst)
		if bodyLen <= 8 && bodyStart+8 <= len(it.b) && cap(dst)-base >= 8 {
			w := binary.LittleEndian.Uint64(it.b[bodyStart : bodyStart+8])
			dst = dst[:base+8]
			binary.LittleEndian.PutUint64(dst[base:base+8], w)
			dst = dst[:base+bodyLen]
		} else {
			dst = append(dst, it.b[bodyStart:bodyStart+bodyLen]...)
		}
		dst = it.fixUTF8Buf(dst, base)
		return dst, bytesToStringView(dst[base:]), nil
	}
	if bodyLen <= 8 {
		if bodyStart+8 <= len(it.b) {
			w := binary.LittleEndian.Uint64(it.b[bodyStart : bodyStart+8])
			if scan.EqMaskBytes(w&lowByteMask[bodyLen], '\\') == 0 {
				base := len(dst)
				if cap(dst)-base >= 8 {
					dst = dst[:base+8]
					binary.LittleEndian.PutUint64(dst[base:base+8], w)
					dst = dst[:base+bodyLen]
				} else {
					dst = append(dst, it.b[bodyStart:bodyStart+bodyLen]...)
				}
				dst = it.fixUTF8Buf(dst, base)
				return dst, bytesToStringView(dst[base:]), nil
			}
		} else if !hasBackslash(it.b[bodyStart : bodyStart+bodyLen]) {
			base := len(dst)
			dst = append(dst, it.b[bodyStart:bodyStart+bodyLen]...)
			dst = it.fixUTF8Buf(dst, base)
			return dst, bytesToStringView(dst[base:]), nil
		}
	} else if !hasBackslashAt(it.b, bodyStart, bodyLen) {
		base := len(dst)
		dst = append(dst, it.b[bodyStart:bodyStart+bodyLen]...)
		dst = it.fixUTF8Buf(dst, base)
		return dst, bytesToStringView(dst[base:]), nil
	}
	base := len(dst)
	out, err := sjstrings.UnescapeString(it.b, start, end, dst)
	if err != nil {
		return dst, "", err
	}
	out = it.fixUTF8Buf(out, base)
	return out, bytesToStringView(out[base:]), nil
}

func (it *iterator) decodeStringBytesAt(pos int) ([]byte, error) {
	if pos >= it.count() {
		return nil, errAt(sj.CodeIncomplete, int64(it.n))
	}
	if it.byteAt(pos) != '"' {
		return nil, sj.ErrorAt(sj.CodeIncorrectType, -1)
	}
	if pos+1 >= it.count() {
		return nil, errAt(sj.CodeUnclosedString, int64(it.n))
	}
	start := it.at(pos)
	end := it.at(pos+1) + 1
	body := it.b[start+1 : end-1]
	if it.noBackslash || bytes.IndexByte(body, '\\') < 0 {
		return body, nil
	}
	it.scratch = it.scratch[:0]
	out, err := sjstrings.UnescapeString(it.b, start, end, it.scratch)
	if err != nil {
		return nil, err
	}
	it.scratch = out
	return out, nil
}

// stringAt decodes the string value at index pos and returns the next index
// position.
func (it *iterator) stringAt(pos int) (string, int, error) {
	if pos >= it.count() || it.byteAt(pos) != '"' {
		return "", 0, sj.ErrorAt(sj.CodeIncorrectType, -1)
	}
	s, err := it.decodeStringAt(pos)
	if err != nil {
		return "", 0, err
	}
	return s, pos + 2, nil
}

// boolAt decodes the bool value at index pos.
func (it *iterator) boolAt(pos int) (bool, int, error) {
	if pos >= it.count() {
		return false, 0, errAt(sj.CodeIncomplete, int64(it.n))
	}
	start := it.at(pos)
	k, length := atomKindAt(it.b, start, it.n)
	switch k {
	case scalarTrue, scalarFalse:
		if end := start + length; end < it.n && !isStructuralOrWhitespace(it.b[end]) {
			return false, 0, sj.ErrorAt(sj.CodeIncorrectType, -1)
		}
		return k == scalarTrue, pos + 1, nil
	}
	return false, 0, sj.ErrorAt(sj.CodeIncorrectType, -1)
}

// int64At decodes the integer value at index pos and rejects floats like
// jsonValue.Int64.
func (it *iterator) int64At(pos int) (int64, int, error) {
	if pos >= it.count() {
		return 0, 0, errAt(sj.CodeIncomplete, int64(it.n))
	}
	c := it.byteAt(pos)
	if c != '-' && (c < '0' || c > '9') {
		return 0, 0, sj.ErrorAt(sj.CodeIncorrectType, -1)
	}
	start := it.at(pos)
	if v, ok := parseInt64Fast(it.b, start, it.n); ok {
		return v, pos + 1, nil
	}
	_, num, err := number.ParseDOMNumber(it.b, start, it.n)
	if err != nil {
		if publicCode(err) == sj.CodeNumberOverflow {
			return 0, 0, errAt(sj.CodeNumberOutOfRange, int64(start))
		}
		// Keep exact error precedence for malformed or out-of-range float
		// tokens on the accessor path.
		n, ferr := (jsonValue{it: it, start: pos, depth: it.depth}).Int64()
		return n, 0, ferr
	}
	switch num.Kind {
	case number.NumInt64:
		return num.I64, pos + 1, nil
	case number.NumUint64:
		if num.U64 > math.MaxInt64 {
			return 0, 0, sj.ErrorAt(sj.CodeIncorrectType, -1)
		}
		return int64(num.U64), pos + 1, nil
	}
	return 0, 0, errAt(sj.CodeIncorrectType, int64(start))
}

// uint64At decodes the unsigned integer value at index pos and rejects floats
// like jsonValue.Uint64.
func (it *iterator) uint64At(pos int) (uint64, int, error) {
	if pos >= it.count() {
		return 0, 0, errAt(sj.CodeIncomplete, int64(it.n))
	}
	c := it.byteAt(pos)
	if c == '-' || c < '0' || c > '9' {
		return 0, 0, sj.ErrorAt(sj.CodeIncorrectType, -1)
	}
	start := it.at(pos)
	if v, _, ok := parseUint64EndFast(it.b, start, it.n); ok {
		return v, pos + 1, nil
	}
	_, num, err := number.ParseDOMNumber(it.b, start, it.n)
	if err != nil {
		if publicCode(err) == sj.CodeNumberOverflow {
			return 0, 0, errAt(sj.CodeNumberOutOfRange, int64(start))
		}
		n, ferr := (jsonValue{it: it, start: pos, depth: it.depth}).Uint64()
		return n, 0, ferr
	}
	switch num.Kind {
	case number.NumUint64:
		return num.U64, pos + 1, nil
	case number.NumInt64:
		if num.I64 < 0 {
			return 0, 0, sj.ErrorAt(sj.CodeIncorrectType, -1)
		}
		return uint64(num.I64), pos + 1, nil
	}
	return 0, 0, errAt(sj.CodeIncorrectType, int64(start))
}

// float64At decodes the numeric value at index pos as float64, matching
// jsonValue.Float64.
func (it *iterator) float64At(pos int) (float64, int, error) {
	if pos >= it.count() {
		return 0, 0, errAt(sj.CodeIncomplete, int64(it.n))
	}
	c := it.byteAt(pos)
	if c != '-' && (c < '0' || c > '9') {
		return 0, 0, sj.ErrorAt(sj.CodeIncorrectType, -1)
	}
	start := it.at(pos)
	if v, ok := parseFloatVal(it.b, start, it.n); ok {
		return v, pos + 1, nil
	}
	_, num, err := number.ParseDOMNumber(it.b, start, it.n)
	if err == nil {
		return num.Float64(), pos + 1, nil
	}
	// Oversize integers and long fractions are valid float64 inputs. Parse the
	// full token with decimal rounding like jsonValue.Float64 and encoding/json,
	// and do not change the iterator cursor.
	b := it.b
	neg := int(((uint32(c) ^ 45) - 1) >> 31)
	if f, ok := number.ParseODFloat64Head(b, it.n, neg, start+neg); ok {
		if math.IsInf(f, 0) {
			return 0, 0, errAt(sj.CodeNumber, int64(start))
		}
		if neg != 0 && f == 0 {
			f = math.Copysign(0, -1)
		}
		return f, pos + 1, nil
	}
	end, code, off := number.ScanNumberStatus(b, start, it.n)
	if code != sj.CodeOK {
		return 0, 0, errAt(code, off)
	}
	f, perr := strconv.ParseFloat(string(b[start:end]), 64)
	if math.IsInf(f, 0) || (perr != nil && !errors.Is(perr, strconv.ErrRange)) {
		return 0, 0, errAt(sj.CodeNumber, int64(start))
	}
	return f, pos + 1, nil
}

// stringAt decodes a string token into the per-call byte arena. All strings
// that one Decode call makes share the arena backing array. A slice or struct
// with many strings then allocates a few buffers that grow instead of one
// allocation per string. No code changes the arena bytes after a string views
// them.
func (c *decodeContext) stringAt(it *iterator, pos int) (string, error) {
	if c.arena == nil && c.arenaHint > 0 {
		c.arena = make([]byte, 0, c.arenaHint)
	}
	var s string
	var err error
	c.arena, s, err = it.decodeStringAppendAt(pos, c.arena)
	return s, err
}
