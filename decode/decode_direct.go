package decode

import (
	"bytes"
	"encoding/binary"
	"math"
	"math/bits"
	"unsafe"

	"github.com/sleepingeight/sj"

	"github.com/sleepingeight/sj/internal/number"
	"github.com/sleepingeight/sj/internal/scan"
)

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
		// Parse the first eight digits in one SWAR word. MarkNonDigits finds the
		// end of the digit run, and Digits8SWAR folds the run into a uint64.
		// Integers up to eight digits, such as most touch and time counters,
		// skip the byte loop. Longer runs continue through the byte loop with
		// the same 20-digit overflow guard.
		if j+8 <= n {
			word := binary.LittleEndian.Uint64(b[j : j+8])
			non := number.MarkNonDigits(word)
			cnt := 8
			if non != 0 {
				cnt = bits.TrailingZeros64(non) >> 3
			}
			mag = number.Digits8SWAR(word << (64 - 8*uint(cnt)))
			digits = cnt
			j += cnt
			if cnt < 8 {
				if j < n && !number.NumberTerminators[b[j]] {
					return 0, 0, false
				}
				return mag, j, true
			}
		}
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
	if j < n && !number.NumberTerminators[b[j]] {
		return 0, 0, false
	}
	return mag, j, true
}

// parseDirectIntegerToken parses a complete decimal integer token with no
// surrounding whitespace. It enforces the JSON leading-zero rule. It returns
// the magnitude, the sign, and whether the token is a valid integer within
// uint64 magnitude. A false result lets the caller use the full parser for
// exact errors.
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
		non := number.MarkNonDigits(w)
		cnt := 8
		if non != 0 {
			cnt = bits.TrailingZeros64(non) >> 3
		}
		if cnt < run {
			return 0, false, false
		}
		return number.Digits8SWAR(w << (64 - 8*uint(run))), neg, true
	}
	limit := min(start+19, n)
	pos := start
	for pos < limit {
		take := min(limit-pos, 8)
		if pos+8 <= len(ext) {
			w := binary.LittleEndian.Uint64(ext[pos : pos+8])
			if take == 8 {
				if number.MarkNonDigits(w) != 0 {
					return 0, false, false
				}
			} else {
				non := number.MarkNonDigits(w)
				cnt := 8
				if non != 0 {
					cnt = bits.TrailingZeros64(non) >> 3
				}
				if cnt < take {
					return 0, false, false
				}
			}
			mag = mag*number.Pow10Uint64[take] + number.Digits8SWAR(w<<(64-8*uint(take)))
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
				non := number.MarkNonDigits(w)
				cnt := 8
				if non != 0 {
					cnt = bits.TrailingZeros64(non) >> 3
				}
				if cnt >= digits {
					mag := number.Digits8SWAR(w << (64 - 8*uint(digits)))
					if neg {
						return -int64(mag), true
					}
					return int64(mag), true
				}
			}
		}
	}
	if n > 0 && !directWS(b[0]) && !directWS(b[n-1]) {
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
	if j < n && !number.NumberTerminators[b[j]] {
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

//nolint:revive // internal helper returns the error before the ok flag
func directInt64TokenError(b []byte, start, n int) (error, bool) {
	if _, err := number.ScanNumber(b, start, n); err != nil {
		return nil, false
	}
	_, num, err := number.ParseDOMNumber(b, start, n)
	if err != nil {
		if publicCode(err) == sj.CodeNumberOverflow {
			return errAt(sj.CodeNumberOutOfRange, int64(start)), true
		}
		return nil, false
	}
	switch num.Kind {
	case number.NumUint64:
		if num.U64 > math.MaxInt64 {
			return sj.ErrorAt(sj.CodeIncorrectType, -1), true
		}
	case number.NumFloat64:
		return errAt(sj.CodeIncorrectType, int64(start)), true
	}
	return nil, false
}

var directComma = []byte{','}

//nolint:revive // internal helper returns the value, then the error, then ok
func directParseInt64Array(b []byte) ([]int64, error, bool) {
	if out, err, handled := directParseInt64ArrayCompact(b); handled {
		return out, err, true
	}
	return directParseInt64ArrayGeneral(b)
}

// directParseInt64ArrayCompact parses a compact root array of integers with
// no whitespace outside tokens. A SWAR mask finds comma positions eight bytes
// at a time. The code then decodes each token from one 8-byte load. A token
// longer than eight bytes, or an unusual array shape, returns handled false.
// The general parser then keeps the exact results and errors.
//
//nolint:revive // internal helper returns the value, the error, and ok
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
	data := unsafe.Pointer(unsafe.SliceData(b))
	outPtr := unsafe.Pointer(unsafe.SliceData(out))
	m := n - 2
	maxS := min(len(ext)-18, m-1)
	prev := 0
	k := 0
	for s := 0; s <= maxS; s += 8 {
		w := *(*uint64)(unsafe.Add(data, uintptr(1+s)))
		cm := scan.EqMaskBytes(w, ',')
		for cm != 0 {
			q := s + int(bits.TrailingZeros64(cm)>>3)
			if q >= m {
				break
			}
			ln := q - prev
			if ln < 1 || ln > 8 || prev < s-8 {
				if prev < s-8 {
					return nil, nil, false
				}
				if err, known := directInt64TokenError(b, 1+prev, n); known {
					return nil, err, true
				}
				return nil, nil, false
			}
			tok := *(*uint64)(unsafe.Add(data, uintptr(1+prev)))
			negMask := -((uint64(byte(tok)^'-') - 1) >> 63)
			neg := negMask & 1
			cnt := ln - int(neg)
			if cnt <= 0 || (byte(tok>>(neg<<3)) == '0' && cnt > 1) {
				if err, known := directInt64TokenError(b, 1+prev, n); known {
					return nil, err, true
				}
				return nil, nil, false
			}
			non := number.MarkNonDigits(tok) & lowByteMask[ln] &^ (negMask & 0xff)
			if non != 0 {
				if err, known := directInt64TokenError(b, 1+prev, n); known {
					return nil, err, true
				}
				return nil, nil, false
			}
			mag := number.Digits8SWAR(
				(tok >> (neg << 3)) << (uint(64-8*cnt) & 63),
			)
			if k >= count {
				return nil, nil, false
			}
			*(*int64)(unsafe.Add(outPtr, uintptr(k)*8)) =
				int64((mag ^ negMask) + neg)
			k++
			prev = q + 1
			cm &= cm - 1
		}
	}
	if prev > m || k > count {
		return nil, nil, false
	}
	d := b[1 : n-1]
	p := prev
	for {
		if p >= m {
			return nil, nil, false
		}
		q := p
		for q < m && d[q] != ',' {
			q++
		}
		mag, neg, ok := parseDirectIntegerToken(d[p:q], true)
		if !ok {
			if err, known := directInt64TokenError(b, 1+p, n); known {
				return nil, err, true
			}
			return nil, nil, false
		}
		var v int64
		if neg {
			if mag > 1<<63 {
				if err, known := directInt64TokenError(b, 1+p, n); known {
					return nil, err, true
				}
				return nil, nil, false
			}
			if mag == 1<<63 {
				v = math.MinInt64
			} else {
				v = -int64(mag)
			}
		} else {
			if mag > math.MaxInt64 {
				if err, known := directInt64TokenError(b, 1+p, n); known {
					return nil, err, true
				}
				return nil, nil, false
			}
			v = int64(mag)
		}
		if k >= count {
			return nil, nil, false
		}
		out[k] = v
		k++
		if q == m {
			break
		}
		p = q + 1
	}
	if k != count {
		return nil, nil, false
	}
	return out, nil, true
}

//nolint:revive // internal helper returns the value, then the error, then ok
func directParseFloat64Array(b []byte) ([]float64, error, bool) {
	if out, err, handled := directParseFloat64ArrayCompact(b); handled {
		return out, err, true
	}
	return directParseFloat64ArrayGeneral(b)
}

// directParseFloat64ArrayCompact parses a compact root array of numbers with
// no whitespace outside tokens. Any unusual shape returns handled false. The
// general parser then supplies the exact results and errors.
//
//nolint:revive // internal helper returns the value, the error, and ok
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
		v, next, ok = parseFloatFast(b, i, n)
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

//nolint:revive // internal helper returns the value, then the error, then ok
func directParseInt64ArrayGeneral(b []byte) ([]int64, error, bool) {
	n := len(b)
	i := 0
	for i < n && directWS(b[i]) {
		i++
	}
	if i >= n || b[i] != '[' {
		return nil, nil, false
	}
	i++
	for i < n && directWS(b[i]) {
		i++
	}
	if i >= n {
		return nil, nil, false
	}
	if b[i] == ']' {
		i++
		for i < n && directWS(b[i]) {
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
		if j < n && !number.NumberTerminators[b[j]] {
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
			if i < n && directWS(b[i]) {
				for i < n && directWS(b[i]) {
					i++
				}
			}
			continue
		}
		if b[i] == ']' {
			i++
			for i < n && directWS(b[i]) {
				i++
			}
			if i != n || k != count {
				return nil, nil, false
			}
			return out, nil, true
		}
		if !directWS(b[i]) {
			return nil, nil, false
		}
		for i < n && directWS(b[i]) {
			i++
		}
		if i >= n {
			return nil, nil, false
		}
		if b[i] == ',' {
			i++
			if i < n && directWS(b[i]) {
				for i < n && directWS(b[i]) {
					i++
				}
			}
			continue
		}
		if b[i] == ']' {
			i++
			for i < n && directWS(b[i]) {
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

//nolint:revive // internal helper returns the value, then the error, then ok
func directParseFloat64ArrayGeneral(b []byte) ([]float64, error, bool) {
	n := len(b)
	i := 0
	for i < n && directWS(b[i]) {
		i++
	}
	if i >= n || b[i] != '[' {
		return nil, nil, false
	}
	i++
	for i < n && directWS(b[i]) {
		i++
	}
	if i >= n {
		return nil, nil, false
	}
	if b[i] == ']' {
		i++
		for i < n && directWS(b[i]) {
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
		v, next, ok = parseFloatFast(b, i, n)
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
			if i < n && directWS(b[i]) {
				for i < n && directWS(b[i]) {
					i++
				}
			}
			continue
		}
		if b[i] == ']' {
			i++
			for i < n && directWS(b[i]) {
				i++
			}
			if i != n || k != count {
				return nil, nil, false
			}
			return out, nil, true
		}
		if !directWS(b[i]) {
			return nil, nil, false
		}
		for i < n && directWS(b[i]) {
			i++
		}
		if i >= n {
			return nil, nil, false
		}
		if b[i] == ',' {
			i++
			if i < n && directWS(b[i]) {
				for i < n && directWS(b[i]) {
					i++
				}
			}
			continue
		}
		if b[i] == ']' {
			i++
			for i < n && directWS(b[i]) {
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
