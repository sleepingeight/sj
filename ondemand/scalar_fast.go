package ondemand

// C++: include/simdjson/generic/ondemand/parser-inl.h (lone scalar fast path).

import (
	"encoding/binary"
	"math"
	"math/bits"

	"github.com/sleepingeight/sj/internal/number"
)

// tryScalarIndex builds the structural index for a lone scalar document
// without running stage 1. It accepts only plain ASCII numbers/atoms or a
// plain unescaped ASCII string with surrounding JSON whitespace; every other
// shape returns false so the regular stage-1 scan keeps exact validation and
// error behavior.

// cachedScalar describes a lone scalar parsed during the fast index build.
// kind zero means the token was not one of the simple cached shapes;
// accessors then use their regular exact parsing paths.
type cachedScalar struct {
	kind uint8
	val  uint64
}

// scalarRootFlag marks a cached scalar that was recognized as the root value.
const scalarRootFlag uint8 = 0x80

// hasEscapeWord marks bytes that must stop a plain string scan: a backslash,
// a quote, or a control byte.
func hasEscapeWord(w uint64) uint64 {
	return eqMaskBytes(w, '\\') | eqMaskBytes(w, '"') | ctrlMaskBytes(w)
}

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

func tryScalarIndex(indexes []uint32, b []byte, n int) ([]uint32, cachedScalar, bool) {
	var cache cachedScalar
	start := 0
	if n > 0 && b[0] <= ' ' && isJSONWhitespace(b[0]) {
		for start < n && isJSONWhitespace(b[start]) {
			start++
		}
	}
	if start >= n {
		return nil, cachedScalar{}, false
	}
	end := n
	if b[end-1] <= ' ' && isJSONWhitespace(b[end-1]) {
		for end > start && isJSONWhitespace(b[end-1]) {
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
			i := bodyStart
			for i+8 <= bodyEnd {
				w := binary.LittleEndian.Uint64(b[i:])
				if hasEscapeWord(w)|(w&swarHighs) != 0 {
					return nil, cachedScalar{}, false
				}
				i += 8
			}
			if rem := bodyEnd - i; rem > 0 {
				if i+8 <= len(b) {
					w := binary.LittleEndian.Uint64(b[i:])
					if (hasEscapeWord(w)|(w&swarHighs))&lowByteMask[rem] != 0 {
						return nil, cachedScalar{}, false
					}
				} else {
					for ; i < bodyEnd; i++ {
						if stringByteClass[b[i]] != stringBytePlain {
							return nil, cachedScalar{}, false
						}
					}
				}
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
		bodyStart := start + 1
		bodyEnd := end - 1
		i := bodyStart
		for i+8 <= bodyEnd {
			w := binary.LittleEndian.Uint64(b[i:])
			if hasEscapeWord(w)|(w&swarHighs) != 0 {
				return nil, cachedScalar{}, false
			}
			i += 8
		}
		if rem := bodyEnd - i; rem > 0 {
			if i+8 <= len(b) {
				w := binary.LittleEndian.Uint64(b[i:])
				if (hasEscapeWord(w)|(w&swarHighs))&lowByteMask[rem] != 0 {
					return nil, cachedScalar{}, false
				}
			} else {
				for ; i < bodyEnd; i++ {
					if stringByteClass[b[i]] != stringBytePlain {
						return nil, cachedScalar{}, false
					}
				}
			}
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
		return indexes, cache, true
	}
	tok := b[start:end]
	switch {
	case len(tok) == 4 && binary.LittleEndian.Uint32(tok) == 0x65757274:
		cache.kind = scalarTrue
	case len(tok) == 5 && binary.LittleEndian.Uint32(tok) == 0x736c6166 && tok[4] == 'e':
		cache.kind = scalarFalse
	case len(tok) == 4 && binary.LittleEndian.Uint32(tok) == 0x6c6c756e:
		cache.kind = scalarNull
	default:
		cache = parseCachedScalar(tok)
	}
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

// parseCachedScalar parses a validated lone scalar token whose bytes contain
// no surrounding whitespace. It only recognizes simple boolean and numeric
// shapes; malformed, null, or unusual tokens return kind zero so the accessor
// path produces the same error and cursor behavior as before.
func parseCachedScalar(tok []byte) cachedScalar {
	switch {
	case len(tok) == 4 && binary.LittleEndian.Uint32(tok) == 0x65757274:
		return cachedScalar{kind: scalarTrue}
	case len(tok) == 5 && binary.LittleEndian.Uint32(tok) == 0x736c6166 && tok[4] == 'e':
		return cachedScalar{kind: scalarFalse}
	case len(tok) == 0:
		return cachedScalar{}
	case len(tok) == 4 && binary.LittleEndian.Uint32(tok) == 0x6c6c756e:
		return cachedScalar{kind: scalarNull}
	}
	switch c := tok[0]; {
	case c == '-':
		if mag, _, ok := parseDirectIntegerToken(tok, true); ok && mag <= 1<<63 {
			if mag == 0 {
				// "-0": the value is 0 but unsigned getters must reject
				// the negative token, so leave it to the general path.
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
		// ParseODNumberFast stops at a JSON number terminator; a lone
		// scalar token must contain no whitespace or structural bytes.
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
// significand, matching the Clinger fast path used by the number accessors.
// It accepts at most 16 total digits and 15 fraction digits; every other shape
// returns kind zero so the general path handles rounding and errors.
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
			if markNonDigits(w) != 0 {
				return cachedScalar{}
			}
			fracVal = digits8SWAR(w)
		} else {
			non := markNonDigits(w)
			cnt := 8
			if non != 0 {
				cnt = bits.TrailingZeros64(non) >> 3
			}
			if cnt < first {
				return cachedScalar{}
			}
			fracVal = digits8SWAR(w << (64 - 8*uint(first)))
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
			non := markNonDigits(w)
			cnt := 8
			if non != 0 {
				cnt = bits.TrailingZeros64(non) >> 3
			}
			if cnt < rem {
				return cachedScalar{}
			}
			fracVal = fracVal*number.Pow10Table[rem] + digits8SWAR(w<<(64-8*uint(rem)))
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
	f := float64(w) / powerOfTen[fracLen]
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
