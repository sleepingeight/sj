package ondemand

// C++: include/simdjson/internal/direct_parse.h (atomic and flat-array fast paths).

import (
	"bytes"
	"encoding/binary"
	"math"
	"math/bits"

	"github.com/sleepingeight/sj/internal/sjerr"
)

var directWS = func() (t [256]bool) {
	for _, c := range []byte{' ', '\t', '\n', '\r'} {
		t[c] = true
	}
	return t
}()

func skipDirectWS(b []byte, i int) (int, bool) {
	for i < len(b) {
		c := b[i]
		if c == ' ' || c == '\t' || c == '\n' || c == '\r' {
			i++
			continue
		}
		if c >= 0x80 {
			return i, false
		}
		return i, true
	}
	return i, true
}

func directTrailingWSOnly(b []byte, i int) bool {
	j, ok := skipDirectWS(b, i)
	return ok && j == len(b)
}

func parseUint64EndFast(b []byte, start, n int) (uint64, int, bool) {
	j := start
	if j >= n {
		return 0, 0, false
	}
	c := b[j]
	if c < '0' || c > '9' {
		return 0, 0, false
	}
	var mag uint64
	digits := 0
	if c == '0' {
		j++
		if j < n && b[j] >= '0' && b[j] <= '9' {
			return 0, 0, false
		}
	} else {
		for j < n {
			d := b[j]
			if d < '0' || d > '9' {
				break
			}
			if digits >= 20 {
				return 0, 0, false
			}
			digit := uint64(d - '0')
			if digits == 19 && mag > (math.MaxUint64-digit)/10 {
				return 0, 0, false
			}
			mag = mag*10 + digit
			digits++
			j++
		}
	}
	if j < n && !numberTerminators[b[j]] {
		return 0, 0, false
	}
	return mag, j, true
}

// scanDirectStringSlow handles strings with escapes using word-at-a-time
// special-byte detection.
// scanDirectString finds the closing quote of the JSON string token at
// b[start] == '"' and reports whether the body contains escapes or non-ASCII
// bytes. Controls and invalid shapes return ok false so the full parser
// supplies the exact behavior.
func scanDirectString(b []byte, start int) (end int, hasEscape, hasHigh, ok bool) {
	n := len(b)
	if start >= n || b[start] != '"' {
		return 0, false, false, false
	}
	i := start + 1
	for i+8 <= n {
		w := binary.LittleEndian.Uint64(b[i : i+8])
		special := eqMaskBytes(w, '"') | eqMaskBytes(w, '\\') | ctrlMaskBytes(w) | (w & swarHighs)
		if special == 0 {
			i += 8
			continue
		}
		k := bits.TrailingZeros64(special) >> 3
		c := b[i+k]
		if c == '"' {
			return i + k, hasEscape, hasHigh, true
		}
		if c == '\\' {
			hasEscape = true
			i += k + 2
			if i > n {
				return 0, false, false, false
			}
			continue
		}
		if c < 0x20 {
			return 0, false, false, false
		}
		hasHigh = true
		i += k + 1
	}
	for i < n {
		c := b[i]
		switch stringByteClass[c] {
		case stringBytePlain:
			i++
		case stringByteQuote:
			return i, hasEscape, hasHigh, true
		case stringByteBackslash:
			hasEscape = true
			i += 2
			if i > n {
				return 0, false, false, false
			}
		case stringByteHigh:
			hasHigh = true
			i++
		default:
			return 0, false, false, false
		}
	}
	return 0, false, false, false
}

// directStringToken decodes a JSON string token starting at b[start] == '"'.
// It returns the string and the index just past the closing quote. Escapes,
// controls and non-ASCII bytes are validated; on any unusual case it returns
// false so the full parser supplies the exact behavior.
func directStringToken(b []byte, start int) (string, int, bool) {
	end, hasEscape, hasHigh, ok := scanDirectString(b, start)
	if !ok {
		return "", 0, false
	}
	body := b[start+1 : end]
	if hasHigh && !validUTF8(body, len(body)) {
		return "", 0, false
	}
	if hasEscape {
		out, err := unescapeString(b, start, end+1, nil)
		if err != nil {
			return "", 0, false
		}
		return string(out), end + 1, true
	}
	return string(body), end + 1, true
}

// directStringTokenAppend appends the decoded string token bytes to dst and
// returns the string viewing those appended bytes.

// parseDirectIntegerToken parses a complete decimal integer token with no
// surrounding whitespace. It enforces the JSON leading-zero rule and returns
// the magnitude, sign, and whether the token is a valid integer within uint64
// magnitude. A false result lets the caller use the full parser for exact
// errors.
func parseDirectIntegerToken(b []byte, allowNeg bool) (mag uint64, neg bool, ok bool) {
	n := len(b)
	if n == 0 {
		return 0, false, false
	}
	start := 0
	if b[0] == '-' {
		if !allowNeg {
			return 0, false, false
		}
		neg = true
		start = 1
		if start == n {
			return 0, false, false
		}
	}
	digits := n - start
	if digits <= 0 || digits > 20 {
		return 0, false, false
	}
	c := b[start]
	if c == '0' {
		if digits != 1 {
			return 0, false, false
		}
		return 0, neg, true
	}
	if c < '1' || c > '9' {
		return 0, false, false
	}
	ext := b[:cap(b)]
	run := n - start
	if run <= 8 && start+8 <= len(ext) {
		w := binary.LittleEndian.Uint64(ext[start : start+8])
		non := markNonDigits(w)
		cnt := 8
		if non != 0 {
			cnt = bits.TrailingZeros64(non) >> 3
		}
		if cnt < run {
			return 0, false, false
		}
		return digits8SWAR(w << (64 - 8*uint(run))), neg, true
	}
	limit := min(start+19, n)
	pos := start
	for pos < limit {
		take := min(limit-pos, 8)
		if pos+8 <= len(ext) {
			w := binary.LittleEndian.Uint64(ext[pos : pos+8])
			if take == 8 {
				if markNonDigits(w) != 0 {
					return 0, false, false
				}
			} else {
				non := markNonDigits(w)
				cnt := 8
				if non != 0 {
					cnt = bits.TrailingZeros64(non) >> 3
				}
				if cnt < take {
					return 0, false, false
				}
			}
			mag = mag*pow10uint64[take] + digits8SWAR(w<<(64-8*uint(take)))
			pos += take
			continue
		}
		for range take {
			d := b[pos]
			if d < '0' || d > '9' {
				return 0, false, false
			}
			mag = mag*10 + uint64(d-'0')
			pos++
		}
	}
	if n-start == 20 {
		d := b[n-1]
		if d < '0' || d > '9' {
			return 0, false, false
		}
		digit := uint64(d - '0')
		if mag > (math.MaxUint64-digit)/10 {
			return 0, false, false
		}
		mag = mag*10 + digit
	}
	return mag, neg, true
}

func directParseInt64(b []byte) (int64, bool) {
	n := len(b)
	if n >= 1 && n <= 9 && n <= cap(b) {
		start := 0
		neg := false
		if b[0] == '-' {
			neg = true
			start = 1
		}
		digits := n - start
		if digits >= 1 && digits <= 8 {
			c := b[start]
			if c == '0' {
				if digits == 1 {
					return 0, true
				}
			} else if c >= '1' && c <= '9' && start+8 <= cap(b) {
				ext := b[:cap(b)]
				w := binary.LittleEndian.Uint64(ext[start : start+8])
				non := markNonDigits(w)
				cnt := 8
				if non != 0 {
					cnt = bits.TrailingZeros64(non) >> 3
				}
				if cnt >= digits {
					mag := digits8SWAR(w << (64 - 8*uint(digits)))
					if neg {
						return -int64(mag), true
					}
					return int64(mag), true
				}
			}
		}
	}
	if n > 0 && !directWS[b[0]] && !directWS[b[n-1]] {
		mag, neg, ok := parseDirectIntegerToken(b, true)
		if !ok {
			return 0, false
		}
		if neg {
			if mag > 1<<63 {
				return 0, false
			}
			if mag == 1<<63 {
				return math.MinInt64, true
			}
			return -int64(mag), true
		}
		if mag > math.MaxInt64 {
			return 0, false
		}
		return int64(mag), true
	}
	i := 0
	for i < n {
		c := b[i]
		if c == ' ' || c == '\t' || c == '\n' || c == '\r' {
			i++
			continue
		}
		if c >= 0x80 {
			return 0, false
		}
		break
	}
	if i >= n {
		return 0, false
	}
	j := i
	neg := false
	if b[j] == '-' {
		neg = true
		j++
	}
	if j >= n {
		return 0, false
	}
	var mag uint64
	c := b[j]
	switch {
	case c == '0':
		j++
		if j < n && b[j] >= '0' && b[j] <= '9' {
			return 0, false
		}
	case c >= '1' && c <= '9':
		digits := 0
		for j < n {
			d := b[j]
			if d < '0' || d > '9' {
				break
			}
			if digits >= 19 {
				return 0, false
			}
			mag = mag*10 + uint64(d-'0')
			digits++
			j++
		}
	default:
		return 0, false
	}
	if j < n && !numberTerminators[b[j]] {
		return 0, false
	}
	for j < n {
		c = b[j]
		if c == ' ' || c == '\t' || c == '\n' || c == '\r' {
			j++
			continue
		}
		return 0, false
	}
	if neg {
		if mag > 1<<63 {
			return 0, false
		}
		if mag == 1<<63 {
			return math.MinInt64, true
		}
		return -int64(mag), true
	}
	if mag > math.MaxInt64 {
		return 0, false
	}
	return int64(mag), true
}

func directParseUint64(b []byte) (uint64, bool) {
	n := len(b)
	if n > 0 && !directWS[b[0]] && !directWS[b[n-1]] {
		mag, _, ok := parseDirectIntegerToken(b, false)
		return mag, ok
	}
	i := 0
	for i < n {
		c := b[i]
		if c == ' ' || c == '\t' || c == '\n' || c == '\r' {
			i++
			continue
		}
		if c >= 0x80 {
			return 0, false
		}
		break
	}
	if i >= n {
		return 0, false
	}
	j := i
	c := b[j]
	if c < '0' || c > '9' {
		return 0, false
	}
	var mag uint64
	if c == '0' {
		j++
		if j < n && b[j] >= '0' && b[j] <= '9' {
			return 0, false
		}
	} else {
		digits := 0
		for j < n {
			d := b[j]
			if d < '0' || d > '9' {
				break
			}
			if digits >= 20 {
				return 0, false
			}
			digit := uint64(d - '0')
			if digits == 19 && mag > (math.MaxUint64-digit)/10 {
				return 0, false
			}
			mag = mag*10 + digit
			digits++
			j++
		}
	}
	if j < n && !numberTerminators[b[j]] {
		return 0, false
	}
	for j < n {
		c = b[j]
		if c == ' ' || c == '\t' || c == '\n' || c == '\r' {
			j++
			continue
		}
		return 0, false
	}
	return mag, true
}

func directParseFloat64(b []byte) (float64, bool) {
	n := len(b)
	i := 0
	for i < n {
		c := b[i]
		if c == ' ' || c == '\t' || c == '\n' || c == '\r' {
			i++
			continue
		}
		if c >= 0x80 {
			return 0, false
		}
		break
	}
	if i >= n {
		return 0, false
	}
	j := i
	neg := false
	if b[j] == '-' {
		neg = true
		j++
	}
	if j >= n {
		return 0, false
	}
	var w uint64
	sig := 0
	c := b[j]
	switch {
	case c == '0':
		j++
		if j < n && b[j] >= '0' && b[j] <= '9' {
			return 0, false
		}
	case c >= '1' && c <= '9':
		for j < n {
			d := b[j]
			if d < '0' || d > '9' {
				break
			}
			if sig >= 16 {
				return 0, false
			}
			w = w*10 + uint64(d-'0')
			sig++
			j++
		}
		if w > 1<<53-1 {
			return 0, false
		}
	default:
		return 0, false
	}
	frac := 0
	hasDot := false
	if j < n && b[j] == '.' {
		hasDot = true
		j++
		fracStart := j
		for j < n {
			d := b[j]
			if d < '0' || d > '9' {
				break
			}
			frac++
			if frac > 22 {
				return 0, false
			}
			if w != 0 || d != '0' {
				if sig >= 16 {
					return 0, false
				}
				w = w*10 + uint64(d-'0')
				sig++
				if w > 1<<53-1 {
					return 0, false
				}
			}
			j++
		}
		if j == fracStart {
			return 0, false
		}
	}
	if j < n && !numberTerminators[b[j]] {
		return 0, false
	}
	for j < n {
		c = b[j]
		if c == ' ' || c == '\t' || c == '\n' || c == '\r' {
			j++
			continue
		}
		return 0, false
	}
	if hasDot {
		if w == 0 {
			if neg {
				return math.Copysign(0, -1), true
			}
			return 0, true
		}
		f := float64(w) / powerOfTen[frac]
		if neg {
			f = -f
		}
		return f, true
	}
	if w == 0 {
		return 0, true
	}
	f := float64(w)
	if neg {
		f = -f
	}
	return f, true
}

func directParseBool(b []byte) (bool, bool) {
	if len(b) == 4 && binary.LittleEndian.Uint32(b) == 0x65757274 {
		return true, true
	}
	if len(b) == 5 && binary.LittleEndian.Uint32(b) == 0x736c6166 && b[4] == 'e' {
		return false, true
	}
	n := len(b)
	i := 0
	for i < n {
		c := b[i]
		if c == ' ' || c == '\t' || c == '\n' || c == '\r' {
			i++
			continue
		}
		if c >= 0x80 {
			return false, false
		}
		break
	}
	if i >= n {
		return false, false
	}
	val := false
	switch {
	case i+4 <= n && b[i] == 't' && b[i+1] == 'r' && b[i+2] == 'u' && b[i+3] == 'e':
		val = true
		i += 4
	case i+5 <= n && b[i] == 'f' && b[i+1] == 'a' && b[i+2] == 'l' &&
		b[i+3] == 's' && b[i+4] == 'e':
		i += 5
	default:
		return false, false
	}
	for i < n {
		c := b[i]
		if c == ' ' || c == '\t' || c == '\n' || c == '\r' {
			i++
			continue
		}
		return false, false
	}
	return val, true
}

func directParseString(b []byte) (string, bool) {
	n := len(b)
	i, ok := skipDirectWS(b, 0)
	if !ok || i >= n || b[i] != '"' {
		return "", false
	}
	start := i
	i++
	for i+8 <= n {
		w := binary.LittleEndian.Uint64(b[i : i+8])
		special := eqMaskBytes(w, '"') | eqMaskBytes(w, '\\') | ctrlMaskBytes(w) | (w & swarHighs)
		if special == 0 {
			i += 8
			continue
		}
		k := bits.TrailingZeros64(special) >> 3
		if b[i+k] == '"' {
			end := i + k
			if end+1 == n {
				return string(b[start+1 : end]), true
			}
			if directTrailingWSOnly(b, end+1) {
				return string(b[start+1 : end]), true
			}
			return "", false
		}
		s, end, ok := directStringToken(b, start)
		if !ok || !directTrailingWSOnly(b, end) {
			return "", false
		}
		return s, true
	}
	for i < n {
		c := b[i]
		if c == '"' {
			if i+1 == n {
				return string(b[start+1 : i]), true
			}
			if directTrailingWSOnly(b, i+1) {
				return string(b[start+1 : i]), true
			}
			return "", false
		}
		if c == '\\' || c < 0x20 || c >= 0x80 {
			s, end, ok := directStringToken(b, start)
			if !ok || !directTrailingWSOnly(b, end) {
				return "", false
			}
			return s, true
		}
		i++
	}
	return "", false
}

//nolint:revive // internal helper preserves old-port (error, ok) result order
func directInt64TokenError(b []byte, start, n int) (error, bool) {
	if _, err := scanNumber(b, start, n); err != nil {
		return nil, false
	}
	_, num, err := parseDOMNumber(b, start, n)
	if err != nil {
		if publicCode(err) == sjerr.CodeBigint {
			return errAt(sjerr.CodeNumberOutOfRange, int64(start)), true
		}
		return nil, false
	}
	switch num.Kind {
	case NumUint64:
		if num.U64 > math.MaxInt64 {
			return staticError(sjerr.CodeIncorrectType), true
		}
	case NumFloat64:
		return errAt(sjerr.CodeIncorrectType, int64(start)), true
	}
	return nil, false
}

var directComma = []byte{','}

//nolint:revive // internal helper preserves old-port (value, error, ok) order
func directParseInt64Array(b []byte) ([]int64, error, bool) {
	if out, err, handled := directParseInt64ArrayCompact(b); handled {
		return out, err, true
	}
	return directParseInt64ArrayGeneral(b)
}

// directParseInt64ArrayCompact parses a compact root array of integers with
// no whitespace outside tokens. It handles token syntax errors through the
// shared helper; any whitespace or unusual array shape returns handled false
// so the general parser keeps exact results and errors.
//
//nolint:revive // internal helper preserves old-port (value, error, ok) order
func directParseInt64ArrayCompact(b []byte) ([]int64, error, bool) {
	n := len(b)
	if n < 2 || b[0] != '[' || b[n-1] != ']' {
		return nil, nil, false
	}
	if n == 2 {
		return make([]int64, 0), nil, true
	}
	if n <= 22 && bytes.IndexByte(b[1:n-1], ',') < 0 {
		if mag, neg, ok := parseDirectIntegerToken(b[1:n-1], true); ok {
			var v int64
			if neg {
				if mag > 1<<63 {
					return nil, nil, false
				}
				if mag == 1<<63 {
					v = math.MinInt64
				} else {
					v = -int64(mag)
				}
			} else {
				if mag > math.MaxInt64 {
					return nil, nil, false
				}
				v = int64(mag)
			}
			out := make([]int64, 1)
			out[0] = v
			return out, nil, true
		}
	}
	count := bytes.Count(b, directComma) + 1
	out := make([]int64, count)
	ext := b[:cap(b)]
	i := 1
	k := 0
	for {
		if i >= n-1 {
			return nil, nil, false
		}
		tokenStart := i
		j := i
		neg := false
		if b[j] == '-' {
			neg = true
			j++
			if j >= n {
				return nil, nil, false
			}
		}
		var mag uint64
		c := b[j]
		switch {
		case c == '0':

			j++
			if j < n && b[j] >= '0' && b[j] <= '9' {
				return nil, nil, false
			}
		case c >= '1' && c <= '9':

			digits := 0
			for {
				if j+8 <= len(ext) {
					w := binary.LittleEndian.Uint64(ext[j : j+8])
					non := markNonDigits(w)
					cnt := 8
					if non != 0 {
						cnt = int(bits.TrailingZeros64(non) >> 3)
					}
					if cnt == 0 {
						break
					}
					if digits+cnt > 19 {
						if err, known := directInt64TokenError(b, tokenStart, n); known {
							return nil, err, true
						}
						return nil, nil, false
					}
					mag = mag*pow10uint64[cnt] + digits8SWAR(w<<(64-8*uint(cnt)))
					digits += cnt
					j += cnt
					if cnt < 8 {
						break
					}
					continue
				}
				if j >= n {
					break
				}
				d := b[j] - '0'
				if d > 9 {
					break
				}
				if digits == 19 {
					if err, known := directInt64TokenError(b, tokenStart, n); known {
						return nil, err, true
					}
					return nil, nil, false
				}
				mag = mag*10 + uint64(d)
				digits++
				j++
			}
			if digits == 0 {
				return nil, nil, false
			}
		default:

			return nil, nil, false
		}
		if j >= n {
			return nil, nil, false
		}
		delim := b[j]
		if delim != ',' && delim != ']' {
			if !numberTerminators[delim] {
				if err, known := directInt64TokenError(b, tokenStart, n); known {
					return nil, err, true
				}
			}
			return nil, nil, false
		}
		if neg {
			if mag > 1<<63 {
				if err, known := directInt64TokenError(b, tokenStart, n); known {
					return nil, err, true
				}
				return nil, nil, false
			}
			if mag == 1<<63 {
				out[k] = math.MinInt64
			} else {
				out[k] = -int64(mag)
			}
		} else {
			if mag > math.MaxInt64 {
				if err, known := directInt64TokenError(b, tokenStart, n); known {
					return nil, err, true
				}
				return nil, nil, false
			}
			out[k] = int64(mag)
		}
		k++
		if delim == ',' {
			i = j + 1
			if i >= n-1 {
				return nil, nil, false
			}
			continue
		}
		if k != count || j != n-1 {
			return nil, nil, false
		}
		return out, nil, true
	}
}

//nolint:revive // internal helper preserves old-port (value, error, ok) order
func directParseFloat64Array(b []byte) ([]float64, error, bool) {
	if out, err, handled := directParseFloat64ArrayCompact(b); handled {
		return out, err, true
	}
	return directParseFloat64ArrayGeneral(b)
}

// directParseFloat64ArrayCompact parses a compact root array of numbers with
// no whitespace outside tokens. Any unusual shape returns handled false so the
// general parser supplies exact results and errors.
//
//nolint:revive // internal helper preserves old-port (value, error, ok) order
func directParseFloat64ArrayCompact(b []byte) ([]float64, error, bool) {
	n := len(b)
	if n < 2 || b[0] != '[' || b[n-1] != ']' {
		return nil, nil, false
	}
	if n == 2 {
		return make([]float64, 0), nil, true
	}
	count := bytes.Count(b, directComma) + 1
	out := make([]float64, count)
	ext := b[:cap(b)]
	i := 1
	k := 0
	for {
		if i >= n-1 {
			return nil, nil, false
		}
		c := b[i]
		if c != '-' && (c < '0' || c > '9') {
			return nil, nil, false
		}
		var v float64
		var next int
		var ok bool
		if i+8 <= len(ext) {
			w := binary.LittleEndian.Uint64(ext[i : i+8])
			if fw, consumed, wok := parseFloatWordSmall(w); wok {
				v = fw
				next = i + consumed
				ok = true
			}
		}
		if !ok {
			v, next, ok = parseFloat3x2(b, i, n)
		}
		if !ok {
			v, next, ok = parseFloat64EndFast(b, i, n)
		}
		if !ok || next >= n {
			return nil, nil, false
		}
		delim := b[next]
		if delim != ',' && delim != ']' {
			return nil, nil, false
		}
		out[k] = v
		k++
		if delim == ',' {
			i = next + 1
			if i >= n-1 {
				return nil, nil, false
			}
			continue
		}
		if k != count || next != n-1 {
			return nil, nil, false
		}
		return out, nil, true
	}
}

//nolint:revive // internal helper preserves old-port (value, error, ok) order
func directParseInt64ArrayGeneral(b []byte) ([]int64, error, bool) {
	n := len(b)
	i := 0
	for i < n && directWS[b[i]] {
		i++
	}
	if i >= n || b[i] != '[' {
		return nil, nil, false
	}
	i++
	for i < n && directWS[b[i]] {
		i++
	}
	if i >= n {
		return nil, nil, false
	}
	if b[i] == ']' {
		i++
		for i < n && directWS[b[i]] {
			i++
		}
		if i != n {
			return nil, nil, false
		}
		return make([]int64, 0), nil, true
	}
	count := bytes.Count(b, directComma) + 1
	out := make([]int64, count)
	k := 0
	for {
		if i >= n || k >= count {
			return nil, nil, false
		}
		tokenStart := i
		j := i
		neg := false
		if b[j] == '-' {
			neg = true
			j++
			if j >= n {
				return nil, nil, false
			}
		}
		var mag uint64
		c := b[j]
		switch {
		case c == '0':

			j++
			if j < n && b[j] >= '0' && b[j] <= '9' {
				return nil, nil, false
			}
		case c >= '1' && c <= '9':

			done := false
			if j+8 <= n {
				w := binary.LittleEndian.Uint64(b[j : j+8])
				if w&swarHighs == 0 {
					ge0 := ((w | swarHighs) - 0x3030303030303030) & swarHighs
					le9 := ^(w + 0x4646464646464646) & swarHighs
					nd := ^(ge0 & le9) & swarHighs
					cnt := 8
					if nd != 0 {
						cnt = bits.TrailingZeros64(nd) >> 3
					}
					if cnt > 0 && cnt < 8 {
						mask := lowByteMask[cnt]
						y := ((w & mask) - (0x3030303030303030 & mask)) << uint(64-8*cnt)
						mag = digits8Values(y)
						j += cnt
						done = true
					}
				}
			}
			if !done {
				digitStart := j
				for j < n {
					d := b[j] - '0'
					if d > 9 {
						break
					}
					mag = mag*10 + uint64(d)
					j++
				}
				if j-digitStart > 19 {
					if err, known := directInt64TokenError(b, tokenStart, n); known {
						return nil, err, true
					}
					return nil, nil, false
				}
			}
		default:

			return nil, nil, false
		}
		if j < n && !numberTerminators[b[j]] {
			if err, known := directInt64TokenError(b, tokenStart, n); known {
				return nil, err, true
			}
			return nil, nil, false
		}
		if neg {
			if mag > 1<<63 {
				if err, known := directInt64TokenError(b, tokenStart, n); known {
					return nil, err, true
				}
				return nil, nil, false
			}
			if mag == 1<<63 {
				out[k] = math.MinInt64
			} else {
				out[k] = -int64(mag)
			}
		} else {
			if mag > math.MaxInt64 {
				if err, known := directInt64TokenError(b, tokenStart, n); known {
					return nil, err, true
				}
				return nil, nil, false
			}
			out[k] = int64(mag)
		}
		k++
		i = j
		if i >= n {
			return nil, nil, false
		}
		if b[i] == ',' {
			i++
			if i < n && directWS[b[i]] {
				for i < n && directWS[b[i]] {
					i++
				}
			}
			continue
		}
		if b[i] == ']' {
			i++
			for i < n && directWS[b[i]] {
				i++
			}
			if i != n || k != count {
				return nil, nil, false
			}
			return out, nil, true
		}
		if !directWS[b[i]] {
			return nil, nil, false
		}
		for i < n && directWS[b[i]] {
			i++
		}
		if i >= n {
			return nil, nil, false
		}
		if b[i] == ',' {
			i++
			if i < n && directWS[b[i]] {
				for i < n && directWS[b[i]] {
					i++
				}
			}
			continue
		}
		if b[i] == ']' {
			i++
			for i < n && directWS[b[i]] {
				i++
			}
			if i != n || k != count {
				return nil, nil, false
			}
			return out, nil, true
		}
		return nil, nil, false
	}
}

//nolint:revive // internal helper preserves old-port (value, error, ok) order
func directParseFloat64ArrayGeneral(b []byte) ([]float64, error, bool) {
	n := len(b)
	i := 0
	for i < n && directWS[b[i]] {
		i++
	}
	if i >= n || b[i] != '[' {
		return nil, nil, false
	}
	i++
	for i < n && directWS[b[i]] {
		i++
	}
	if i >= n {
		return nil, nil, false
	}
	if b[i] == ']' {
		i++
		for i < n && directWS[b[i]] {
			i++
		}
		if i != n {
			return nil, nil, false
		}
		return make([]float64, 0), nil, true
	}
	count := bytes.Count(b, directComma) + 1
	out := make([]float64, count)
	k := 0
	for {
		if i >= n || k >= count {
			return nil, nil, false
		}
		c := b[i]
		if c != '-' && (c < '0' || c > '9') {
			return nil, nil, false
		}
		var v float64
		var next int
		var ok bool
		if i+8 <= n {
			w := binary.LittleEndian.Uint64(b[i : i+8])
			if fw, consumed, wok := parseFloatWordSmall(w); wok {
				v = fw
				next = i + consumed
				ok = true
			}
		}
		if !ok {
			v, next, ok = parseFloat3x2(b, i, n)
		}
		if !ok {
			v, next, ok = parseFloat64EndFast(b, i, n)
		}
		if !ok {
			return nil, nil, false
		}
		out[k] = v
		k++
		i = next
		if i >= n {
			return nil, nil, false
		}
		if b[i] == ',' {
			i++
			if i < n && directWS[b[i]] {
				for i < n && directWS[b[i]] {
					i++
				}
			}
			continue
		}
		if b[i] == ']' {
			i++
			for i < n && directWS[b[i]] {
				i++
			}
			if i != n || k != count {
				return nil, nil, false
			}
			return out, nil, true
		}
		if !directWS[b[i]] {
			return nil, nil, false
		}
		for i < n && directWS[b[i]] {
			i++
		}
		if i >= n {
			return nil, nil, false
		}
		if b[i] == ',' {
			i++
			if i < n && directWS[b[i]] {
				for i < n && directWS[b[i]] {
					i++
				}
			}
			continue
		}
		if b[i] == ']' {
			i++
			for i < n && directWS[b[i]] {
				i++
			}
			if i != n || k != count {
				return nil, nil, false
			}
			return out, nil, true
		}
		return nil, nil, false
	}
}

// directDecode tries the single-pass parsers for root atoms and flat arrays.
// It reports true only when the whole document was accepted. Every unusual
// token, error, or unsupported shape falls back to the full On-Demand parser
// so results and errors stay identical.
//
//nolint:revive // internal helper preserves old-port (value, error, ok) order
func directDecode[T any](b []byte) (T, error, bool) {
	var out T
	switch p := any(&out).(type) {
	case *int64:
		if v, ok := directParseInt64(b); ok {
			*p = v
			return out, nil, true
		}
	case *uint64:
		if v, ok := directParseUint64(b); ok {
			*p = v
			return out, nil, true
		}
	case *float64:
		if v, ok := directParseFloat64(b); ok {
			*p = v
			return out, nil, true
		}
	case *bool:
		if v, ok := directParseBool(b); ok {
			*p = v
			return out, nil, true
		}
	case *string:
		if v, ok := directParseString(b); ok {
			*p = v
			return out, nil, true
		}
	case *[]int64:
		if v, err, ok := directParseInt64Array(b); ok {
			*p = v
			return out, err, true
		}
	case *[]float64:
		if v, err, ok := directParseFloat64Array(b); ok {
			*p = v
			return out, err, true
		}
	}
	return out, nil, false
}
