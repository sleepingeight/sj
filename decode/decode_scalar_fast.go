package decode

import (
	"encoding/binary"
	"math"
	"math/bits"
	stdutf8 "unicode/utf8"
	"unsafe"

	"github.com/sleepingeight/sj"

	"github.com/sleepingeight/sj/internal/number"
	"github.com/sleepingeight/sj/internal/scan"
)

// tryScalarIndex builds the structural index for a lone scalar document and
// does not run the scanner. It accepts only plain ASCII numbers and atoms, or
// a plain unescaped ASCII string with surrounding JSON whitespace. Every
// other shape returns false. The regular scan then keeps exact validation and
// error behavior.

// cachedScalar describes a lone scalar that the fast index build parsed.
// kind zero means the token was not one of the simple cached shapes. The
// accessors then use their regular exact parse paths.
type cachedScalar struct {
	kind   uint8
	val    uint64
	escape bool
}

// scalarRootFlag marks a cached scalar that was recognized as the root value.
const scalarRootFlag uint8 = 0x80

// scalarTokenByte reports whether c can appear in a lone non-string scalar
// token (number or atom).
var scalarTokenByte = func() (t [256]bool) {
	for i := range 256 {
		c := byte(i)
		if i < 0x20 || i >= 0x80 || c == ' ' || c == '\t' || c == '\n' || c == '\r' ||
			c == '{' || c == '}' || c == '[' || c == ']' || c == ':' || c == ',' ||
			c == '"' || c == '\\' {
			continue
		}
		t[i] = true
	}
	return t
}()

func tryScalarIndex(
	indexes []uint32,
	b []byte,
	n int,
	rawUTF8 bool,
) ([]uint32, cachedScalar, bool) {
	var cache cachedScalar
	start := 0
	if n > 0 && b[0] <= ' ' && isJSONSpace(b[0]) {
		for start < n && isJSONSpace(b[start]) {
			start++
		}
	}
	if start >= n {
		return nil, cachedScalar{}, false
	}
	end := n
	if b[end-1] <= ' ' && isJSONSpace(b[end-1]) {
		for end > start && isJSONSpace(b[end-1]) {
			end--
		}
	}
	if b[start] == '[' && b[end-1] == ']' && end-start >= 2 {
		innerStart := start + 1
		innerEnd := end - 1
		if innerStart < innerEnd && b[innerStart] == '"' {
			if innerEnd-innerStart < 2 || b[innerEnd-1] != '"' {
				return nil, cachedScalar{}, false
			}
			bodyStart := innerStart + 1
			bodyEnd := innerEnd - 1
			if !plainStringBodyOK(b, bodyStart, bodyEnd) {
				return nil, cachedScalar{}, false
			}
			if cap(indexes) < 6 {
				indexes = make([]uint32, 6)
			} else {
				indexes = indexes[:6]
			}
			indexes[0] = uint32(start)
			indexes[1] = uint32(innerStart)
			indexes[2] = uint32(innerEnd - 1)
			indexes[3] = uint32(end - 1)
			indexes[4] = uint32(n)
			indexes[5] = uint32(n)
			return indexes, cache, true
		}
		if innerStart == innerEnd {
			if cap(indexes) < 4 {
				indexes = make([]uint32, 4)
			} else {
				indexes = indexes[:4]
			}
			indexes[0] = uint32(start)
			indexes[1] = uint32(end - 1)
			indexes[2] = uint32(n)
			indexes[3] = uint32(n)
			return indexes, cache, true
		}
		if b[innerStart] == '{' || b[innerStart] == '[' {
			return nil, cachedScalar{}, false
		}
		simple := b[innerStart] != ']' && b[innerStart] != ','
		if simple {
			for i := innerStart; i < innerEnd; i++ {
				if !scalarTokenByte[b[i]] {
					simple = false
					break
				}
			}
		}
		if simple {
			if cap(indexes) < 5 {
				indexes = make([]uint32, 5)
			} else {
				indexes = indexes[:5]
			}
			indexes[0] = uint32(start)
			indexes[1] = uint32(innerStart)
			indexes[2] = uint32(end - 1)
			indexes[3] = uint32(n)
			indexes[4] = uint32(n)
			return indexes, cache, true
		}
		if end-start <= 64 {
			need := end - start + 2
			if cap(indexes) < need {
				indexes = make([]uint32, need)
			} else {
				indexes = indexes[:need]
			}
			m := 0
			for i := start; i < end; {
				c := b[i]
				if c == '[' || c == ']' || c == ',' {
					indexes[m] = uint32(i)
					m++
					i++
					continue
				}
				if !scalarTokenByte[c] {
					return nil, cachedScalar{}, false
				}
				indexes[m] = uint32(i)
				m++
				i++
				for i < end && scalarTokenByte[b[i]] {
					i++
				}
			}
			indexes[m] = uint32(n)
			indexes[m+1] = uint32(n)
			return indexes[:m+2], cache, true
		}
	}
	if b[start] == '"' {
		if end-start < 2 || b[end-1] != '"' {
			return nil, cachedScalar{}, false
		}
		esc, ok := scanRootStringBody(b, start, end, rawUTF8)
		if !ok {
			return nil, cachedScalar{}, false
		}
		if cap(indexes) < 4 {
			indexes = make([]uint32, 4)
		} else {
			indexes = indexes[:4]
		}
		indexes[0] = uint32(start)
		indexes[1] = uint32(end - 1)
		indexes[2] = uint32(n)
		indexes[3] = uint32(n)
		cache.kind = scalarString | scalarRootFlag
		cache.val = uint64(start)<<32 | uint64(end)
		cache.escape = esc
		return indexes, cache, true
	}
	cache = parseCachedScalar(b[start:end])
	if cache.kind == scalarNone {
		for i := start; i < end; i++ {
			if !scalarTokenByte[b[i]] {
				return nil, cachedScalar{}, false
			}
		}
	}
	cache.kind |= scalarRootFlag
	if cap(indexes) < 3 {
		indexes = make([]uint32, 3)
	} else {
		indexes = indexes[:3]
	}
	indexes[0] = uint32(start)
	indexes[1] = uint32(n)
	indexes[2] = uint32(n)
	return indexes, cache, true
}

// parseCachedScalar parses a validated lone scalar token with no surrounding
// whitespace. It recognizes only simple boolean and numeric shapes.
// Malformed, null, or unusual tokens return kind zero. The accessors then use
// their regular exact parse paths.
func parseCachedScalar(tok []byte) cachedScalar {
	if k, length := atomKindAt(tok, 0, len(tok)); k != scalarNone && length == len(tok) {
		return cachedScalar{kind: k}
	}
	if len(tok) == 0 {
		return cachedScalar{}
	}
	switch c := tok[0]; {
	case c == '-':
		if mag, _, ok := parseDirectIntegerToken(tok, true); ok && mag <= 1<<63 {
			if mag == 0 {
				// The value of "-0" is 0, but unsigned getters must reject the
				// negative token. Leave that token to the general path.
				return cachedScalar{}
			}
			var v int64
			if mag == 1<<63 {
				v = math.MinInt64
			} else {
				v = -int64(mag)
			}
			return cachedScalar{kind: scalarInt64, val: uint64(v)}
		}
	case c >= '0' && c <= '9':
		if v, _, ok := parseDirectIntegerToken(tok, false); ok {
			if v <= math.MaxInt64 {
				return cachedScalar{kind: scalarInt64, val: v}
			}
			return cachedScalar{kind: scalarUint64, val: v}
		}
	default:
		return cachedScalar{}
	}
	if sc := parseCachedDecimal(tok); sc.kind != scalarNone {
		return sc
	}
	if num, ok := number.ParseODNumberFast(tok, 0, len(tok)); ok {
		// ParseODNumberFast stops at a JSON number terminator. A lone scalar
		// token must contain no whitespace or structural bytes.
		for _, c := range tok {
			if !scalarTokenByte[c] {
				return cachedScalar{}
			}
		}
		return cachedNumber(num)
	}
	return cachedScalar{}
}

// parseCachedDecimal parses a strict decimal token with a short exact
// significand. It matches the Clinger fast path that the number accessors
// use. It accepts at most 16 total digits and 15 fraction digits. Every other
// shape returns kind zero. The general path then handles rounding and errors.
func parseCachedDecimal(tok []byte) cachedScalar {
	n := len(tok)
	if n < 3 {
		return cachedScalar{}
	}
	neg := false
	i := 0
	if tok[0] == '-' {
		neg = true
		i = 1
		if i >= n {
			return cachedScalar{}
		}
	}
	var intVal uint64
	intDigits := 0
	switch c := tok[i]; {
	case c == '0':
		i++
		if i >= n || tok[i] != '.' {
			return cachedScalar{}
		}
	case c >= '1' && c <= '9':
		for i < n && tok[i] != '.' {
			d := tok[i]
			if d < '0' || d > '9' || intDigits >= 8 {
				return cachedScalar{}
			}
			intVal = intVal*10 + uint64(d-'0')
			intDigits++
			i++
		}
	default:
		return cachedScalar{}
	}
	if i >= n || tok[i] != '.' {
		return cachedScalar{}
	}
	i++
	fracStart := i
	fracLen := n - fracStart
	if fracLen <= 0 || fracLen > 15 || intDigits+fracLen > 16 {
		return cachedScalar{}
	}
	var fracVal uint64
	ext := tok[:cap(tok)]
	first := min(fracLen, 8)
	if fracStart+8 <= len(ext) {
		w := binary.LittleEndian.Uint64(ext[fracStart : fracStart+8])
		if first == 8 {
			if number.MarkNonDigits(w) != 0 {
				return cachedScalar{}
			}
			fracVal = number.Digits8SWAR(w)
		} else {
			non := number.MarkNonDigits(w)
			cnt := 8
			if non != 0 {
				cnt = bits.TrailingZeros64(non) >> 3
			}
			if cnt < first {
				return cachedScalar{}
			}
			fracVal = number.Digits8SWAR(w << (64 - 8*uint(first)))
		}
	} else {
		for k := range first {
			d := tok[fracStart+k]
			if d < '0' || d > '9' {
				return cachedScalar{}
			}
			fracVal = fracVal*10 + uint64(d-'0')
		}
	}
	rem := fracLen - first
	if rem > 0 {
		if fracStart+16 <= len(ext) {
			w := binary.LittleEndian.Uint64(ext[fracStart+8 : fracStart+16])
			non := number.MarkNonDigits(w)
			cnt := 8
			if non != 0 {
				cnt = bits.TrailingZeros64(non) >> 3
			}
			if cnt < rem {
				return cachedScalar{}
			}
			fracVal = fracVal*number.Pow10Table[rem] + number.Digits8SWAR(w<<(64-8*uint(rem)))
		} else {
			for k := range rem {
				d := tok[fracStart+8+k]
				if d < '0' || d > '9' {
					return cachedScalar{}
				}
				fracVal = fracVal*10 + uint64(d-'0')
			}
		}
	}
	w := intVal*number.Pow10Table[fracLen] + fracVal
	if w > 1<<53-1 {
		return cachedScalar{}
	}
	f := float64(w) / number.PowerOfTen[fracLen]
	if neg {
		f = -f
	}
	return cachedScalar{kind: scalarFloat64, val: math.Float64bits(f)}
}

func cachedNumber(num number.Number) cachedScalar {
	switch num.Kind {
	case number.NumInt64:
		return cachedScalar{kind: scalarInt64, val: uint64(num.I64)}
	case number.NumUint64:
		return cachedScalar{kind: scalarUint64, val: num.U64}
	case number.NumFloat64:
		return cachedScalar{kind: scalarFloat64, val: math.Float64bits(num.F64)}
	}
	return cachedScalar{}
}

// scanRootStringBody checks a lone root string token b[start:end] with quotes
// at start and end-1. It walks the body with backslash escapes. It reports
// whether the token is a well-formed single string with valid UTF-8 content
// and no unescaped control bytes. The string accessor or Validate checks the
// escape syntax afterward, as the scanner does.
func scanRootStringBody(b []byte, start, end int, rawUTF8 bool) (hasEscape, ok bool) {
	i := start + 1
	last := end - 1
	hasHigh := false
	for i+8 <= last {
		w := binary.LittleEndian.Uint64(b[i:])
		structural := scan.EqMaskBytes(w, '\\') |
			scan.EqMaskBytes(w, '"') |
			scan.CtrlMaskBytes(w)
		if structural == 0 {
			if w&swarHighs != 0 {
				hasHigh = true
			}
			i += 8
			continue
		}
		k := bits.TrailingZeros64(structural) >> 3
		if (w&swarHighs)&lowByteMask[k] != 0 {
			hasHigh = true
		}
		c := b[i+k]
		switch c {
		case '\\':
			hasEscape = true
			i += k + 2
			if i > last {
				return false, false
			}
		case '"':
			return false, false
		default: // c < 0x20, since structural only marks those
			return false, false
		}
	}
	for i < last {
		c := b[i]
		switch {
		case c == '\\':
			hasEscape = true
			i += 2
		case c == '"':
			return false, false
		case c < 0x20:
			return false, false
		default:
			if c >= 0x80 {
				hasHigh = true
			}
			i++
		}
	}
	if i != last {
		return false, false
	}
	if hasHigh && !rawUTF8 && !stdutf8.Valid(b[start+1:last]) {
		return false, false
	}
	return hasEscape, true
}

// plainStringBodyOK reports whether b[bodyStart:bodyEnd] can be a plain
// ASCII JSON string body with no escapes, control bytes, or non-ASCII bytes.
func plainStringBodyOK(b []byte, bodyStart, bodyEnd int) bool {
	i := bodyStart
	for i+8 <= bodyEnd {
		w := binary.LittleEndian.Uint64(b[i:])
		if scan.HasEscapeWord(w)|(w&swarHighs) != 0 {
			return false
		}
		i += 8
	}
	if rem := bodyEnd - i; rem > 0 {
		if i+8 <= len(b) {
			w := binary.LittleEndian.Uint64(b[i:])
			if (scan.HasEscapeWord(w)|(w&swarHighs))&lowByteMask[rem] != 0 {
				return false
			}
		} else {
			for ; i < bodyEnd; i++ {
				if stringByteClass[b[i]] != stringBytePlain {
					return false
				}
			}
		}
	}
	return true
}

// scanTinyScalar recognizes a lone root atom, short integer, or short plain
// string token with no surrounding whitespace. It writes the same scalar
// index as tryScalarIndex. Every other shape returns false. tryScalarIndex
// then keeps its full handling.
func scanTinyScalar(
	indexes []uint32,
	b []byte,
	n int,
	rawUTF8 bool,
) ([]uint32, cachedScalar, bool) {
	var sc cachedScalar
	if k, length := atomKindAt(b, 0, n); k != scalarNone && length == n {
		sc.kind = k
	} else {
		switch {
		case n >= 2 && n <= tinyDocMax && b[0] == '"' && b[n-1] == '"':
			esc, ok := scanRootStringBody(b, 0, n, rawUTF8)
			if !ok {
				return nil, cachedScalar{}, false
			}
			if cap(indexes) < 4 {
				indexes = make([]uint32, 4)
			} else {
				indexes = indexes[:4]
			}
			indexes[0] = 0
			indexes[1] = uint32(n - 1)
			indexes[2] = uint32(n)
			indexes[3] = uint32(n)
			return indexes, cachedScalar{kind: scalarString, val: uint64(n), escape: esc}, true
		case n <= 8 && (b[0] == '-' || (b[0] >= '0' && b[0] <= '9')) &&
			b[n-1] >= '0' && b[n-1] <= '9':
			if b[0] == '-' && n == 2 && b[1] == '0' {
				return nil, cachedScalar{}, false
			}
			v, ok := directParseInt64(b[:n])
			if !ok {
				return nil, cachedScalar{}, false
			}
			sc = cachedScalar{kind: scalarInt64, val: uint64(v)}
		default:
			return nil, cachedScalar{}, false
		}
	}
	if cap(indexes) < 3 {
		indexes = make([]uint32, 3)
	} else {
		indexes = indexes[:3]
	}
	indexes[0] = 0
	indexes[1] = uint32(n)
	indexes[2] = uint32(n)
	return indexes, sc, true
}

// plainTinyHasNestedHead reports whether one of the first eight bytes after
// the opening token starts a nested container. Such a document cannot be
// flat. The flat scanner is then skipped and needs no frame.
func plainTinyHasNestedHead(b []byte, n int) bool {
	if n < 2 {
		return false
	}
	if len(b) < 8 {
		for i := 1; i < n; i++ {
			if c := b[i]; c == '{' || c == '[' {
				return true
			}
		}
		return false
	}
	w := *(*uint64)(unsafe.Pointer(unsafe.SliceData(b))) & lowByteMask[min(n, 8)]
	open := scan.EqMaskBytes(w, '{') | scan.EqMaskBytes(w, '[')
	return open&^uint64(0xff) != 0
}

// scanPlainTinyContainer indexes a complete, flat, separator-only container
// of at most 64 ASCII bytes and does not call the tiny scan kernel. It
// accepts exactly the token layout that TinyBlock produces for plain members.
// It declines any input with whitespace, escapes, non-ASCII bytes, or
// nesting.
func scanPlainTinyContainer(indexes []uint32, b []byte, n int) ([]uint32, bool) {
	if n < 2 || b[n-1] != ']' && b[n-1] != '}' {
		return nil, false
	}
	open := b[0]
	closeByte := byte(']')
	if open == '{' {
		closeByte = '}'
	} else if open != '[' {
		return nil, false
	}
	if b[n-1] != closeByte {
		return nil, false
	}
	idx := indexes[:0]
	end := n - 1
	i := 1
	idx = append(idx, 0)
	if i < end {
		if open == '[' {
			for {
				c := b[i]
				if c == '"' {
					j := i + 1
					for j < end {
						q := b[j]
						if q == '"' {
							break
						}
						if q == '\\' || q < 0x20 || q >= 0x80 {
							return nil, false
						}
						j++
					}
					if j >= end {
						return nil, false
					}
					idx = append(idx, uint32(i), uint32(j))
					i = j + 1
				} else {
					start := i
					for i < end {
						q := b[i]
						if q == ',' || q == ']' {
							break
						}
						if !plainScalarByte(q) {
							return nil, false
						}
						i++
					}
					if i == start {
						return nil, false
					}
					idx = append(idx, uint32(start))
				}
				if i == end {
					break
				}
				if b[i] != ',' {
					return nil, false
				}
				idx = append(idx, uint32(i))
				i++
				if i >= end {
					return nil, false
				}
			}
		} else {
			for {
				if b[i] != '"' {
					return nil, false
				}
				j := i + 1
				for j < end {
					q := b[j]
					if q == '"' {
						break
					}
					if q == '\\' || q < 0x20 || q >= 0x80 {
						return nil, false
					}
					j++
				}
				if j >= end {
					return nil, false
				}
				idx = append(idx, uint32(i), uint32(j))
				i = j + 1
				if i >= end || b[i] != ':' {
					return nil, false
				}
				idx = append(idx, uint32(i))
				i++
				if i >= end {
					return nil, false
				}
				q := b[i]
				if q == '"' {
					j = i + 1
					for j < end {
						c := b[j]
						if c == '"' {
							break
						}
						if c == '\\' || c < 0x20 || c >= 0x80 {
							return nil, false
						}
						j++
					}
					if j >= end {
						return nil, false
					}
					idx = append(idx, uint32(i), uint32(j))
					i = j + 1
				} else {
					start := i
					for i < end {
						c := b[i]
						if c == ',' || c == '}' {
							break
						}
						if !plainScalarByte(c) {
							return nil, false
						}
						i++
					}
					if i == start {
						return nil, false
					}
					idx = append(idx, uint32(start))
				}
				if i == end {
					break
				}
				if b[i] != ',' {
					return nil, false
				}
				idx = append(idx, uint32(i))
				i++
				if i >= end {
					return nil, false
				}
			}
		}
	}
	idx = append(idx, uint32(end))
	written := len(idx)
	idx = idx[:written+2]
	idx[written] = uint32(n)
	idx[written+1] = uint32(n)
	return idx, true
}

// plainScalarByte reports whether c can appear in a flat unquoted scalar token
// on the tiny-container fast path. Anything else falls back to the scanner.
func plainScalarByte(c byte) bool {
	return c >= '0' && c <= '9' || c >= 'a' && c <= 'z' ||
		c >= 'A' && c <= 'Z' || c == '-' || c == '+' || c == '.'
}

// scanTinyContainer scans a complete container document of at most 64 plain
// ASCII bytes with the tiny scan kernel. It reports ok=false when the kernel
// declines. The general scanner then handles escapes, non-ASCII bytes, and
// any validation.
func scanTinyContainer(indexes []uint32, b []byte, n int) ([]uint32, bool, error) {
	if cap(indexes) < n+10 {
		indexes = make([]uint32, 0, max(n+10, 512))
	}
	if n >= 2 && (b[n-1] == ']' || b[n-1] == '}') &&
		!plainTinyHasNestedHead(b, n) {
		if idx, ok := scanPlainTinyContainer(indexes, b, n); ok {
			return idx, true, nil
		}
	}
	work := indexes[:n+10]
	written, flags, ok := scan.TinyBlock(b, n, work, 0, 0)
	if !ok {
		// Hand the sized scratch back so the caller reuses its capacity.
		return work[:0], false, nil
	}
	if written == 0 {
		idx := work[:2]
		idx[0] = uint32(n)
		idx[1] = uint32(n)
		return idx, true, errAt(sj.CodeEmpty, int64(n))
	}
	if flags&1 != 0 {
		return work[:written], true, errAt(sj.CodeUnclosedString, int64(n))
	}
	idx := work[:written+2]
	idx[written] = uint32(n)
	idx[written+1] = uint32(n)
	return idx, true, nil
}
