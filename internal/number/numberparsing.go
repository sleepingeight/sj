// Package number parses and converts JSON numbers.
package number

import (
	"encoding/binary"
	"math"
	"math/bits"
	"strconv"
	"unsafe"

	"github.com/sleepingeight/sj/internal/sjerr"
)

// NumKind distinguishes the four JSON number representations.
type NumKind uint8

// Number kinds identify the representation stored in Number.
const (
	// NumInt64 stores a signed 64-bit integer in I64.
	NumInt64 NumKind = iota
	// NumUint64 stores an unsigned 64-bit integer in U64.
	NumUint64
	// NumFloat64 stores a binary64 value in F64.
	NumFloat64
	// NumBigInt marks an integer that does not fit in uint64.
	NumBigInt
)

// NumberTerminators marks bytes that may legally follow a number token.
var NumberTerminators = func() (t [256]bool) {
	for _, c := range []byte{' ', '\t', '\n', '\r', '[', ']', '{', '}', ',', ':', '"'} {
		t[c] = true
	}
	return t
}()

// ODNumberStartByte marks the bytes that may start a JSON number token.
var ODNumberStartByte = func() (t [256]bool) {
	t['-'] = true
	for c := byte('0'); c <= '9'; c++ {
		t[c] = true
	}
	return
}()

// Number is a parsed JSON number. Kind selects which value field is valid.
// NumBigInt carries no value in Number.
type Number struct {
	// Kind identifies which value field is populated.
	Kind NumKind
	// I64 is valid when Kind is NumInt64.
	I64 int64
	// U64 is valid when Kind is NumUint64.
	U64 uint64
	// F64 is valid when Kind is NumFloat64.
	F64 float64
}

// Int64 returns the value if it fits in int64. It does not allocate.
func (n Number) Int64() (int64, error) {
	switch n.Kind {
	case NumInt64:
		return n.I64, nil
	case NumUint64:
		if n.U64 <= math.MaxInt64 {
			return int64(n.U64), nil
		}
	case NumFloat64:
		if n.F64 == math.Trunc(n.F64) && n.F64 >= -9223372036854775808.0 &&
			n.F64 < 9223372036854775912.0 {
			return int64(n.F64), nil
		}
	}
	return 0, sjerr.Static(sjerr.CodeIncorrectType)
}

// Uint64 returns the value if it fits in uint64. It does not allocate.
func (n Number) Uint64() (uint64, error) {
	switch n.Kind {
	case NumUint64:
		return n.U64, nil
	case NumInt64:
		if n.I64 >= 0 {
			return uint64(n.I64), nil
		}
	case NumFloat64:
		if n.F64 == math.Trunc(n.F64) && n.F64 >= 0 && n.F64 < 18446744073709551616.0 {
			return uint64(n.F64), nil
		}
	}
	return 0, sjerr.Static(sjerr.CodeIncorrectType)
}

// Float64 returns the value as float64. Integers convert with the
// usual rounding.
func (n Number) Float64() float64 {
	switch n.Kind {
	case NumInt64:
		return float64(n.I64)
	case NumUint64:
		return float64(n.U64)
	default:
		return n.F64
	}
}

// IsFloat reports whether the number was written with a fraction
// or exponent, or overflowed the integer path.
func (n Number) IsFloat() bool { return n.Kind == NumFloat64 }

// PowerOfTen holds exact binary64 powers of ten from 10^0 through 10^22.
var PowerOfTen = [...]float64{
	1e0, 1e1, 1e2, 1e3, 1e4, 1e5, 1e6, 1e7, 1e8, 1e9, 1e10, 1e11,
	1e12, 1e13, 1e14, 1e15, 1e16, 1e17, 1e18, 1e19, 1e20, 1e21, 1e22,
}

// isEightDigits reports whether all eight bytes in v are ASCII digits.
func isEightDigits(v uint64) bool {
	const high = uint64(0xF0F0F0F0F0F0F0F0)
	const add = uint64(0x0606060606060606)
	return (v&high)|(((v+add)&high)>>4) == 0x3333333333333333
}

// isFourDigits reports whether all four bytes in v are ASCII digits.
func isFourDigits(v uint32) bool {
	const high = uint32(0xF0F0F0F0)
	const add = uint32(0x06060606)
	return (v&high)|(((v+add)&high)>>4) == 0x33333333
}

// Pow10Uint64 holds 10^0 through 10^8 for digit-chunk scaling.
var Pow10Uint64 = [9]uint64{1, 10, 100, 1000, 10000, 100000, 1000000, 10000000, 100000000}

// digits8Value converts eight ASCII digits packed in a
// little-endian word (first digit in the low byte) to their value.
// The caller guarantees every byte is a digit.
func digits8Value(chunk uint64) uint64 {
	y := chunk - 0x3030303030303030
	a := y & 0x00ff00ff00ff00ff
	c := (y >> 8) & 0x00ff00ff00ff00ff
	pairs := a*10 + c
	t := pairs*100 + (pairs >> 16)
	return (t&0xffff)*10000 + ((t >> 32) & 0xffff)
}

// digits4Value converts four ASCII digits packed in a little-endian word to
// their value. The caller guarantees every byte is a digit.
func digits4Value(chunk uint32) uint64 {
	y := uint64(chunk) - 0x30303030
	a := y & 0x00ff00ff
	c := (y >> 8) & 0x00ff00ff
	pairs := a*10 + c
	return (pairs&0xffff)*100 + (pairs >> 16)
}

// parseFastExponent parses an exponent starting at b[pos], where b[pos] is
// 'e' or 'E'. It accepts an optional sign and one or more digits and requires
// a terminator or end of input after the digits. Exponent accumulation stops
// once e reaches 10000, matching the full parser.
func parseFastExponent(b []byte, pos, n int) (int64, bool) {
	j := pos + 1
	esign := int64(1)
	if j < n {
		switch b[j] {
		case '+':
			j++
		case '-':
			esign = -1
			j++
		}
	}
	if j >= n || b[j] < '0' || b[j] > '9' {
		return 0, false
	}
	e := int64(0)
	for ; j < n && b[j] >= '0' && b[j] <= '9'; j++ {
		if e < 10000 {
			e = e*10 + int64(b[j]-'0')
		}
	}
	if j < n && !NumberTerminators[b[j]] {
		return 0, false
	}
	return esign * e, true
}

// ScanNumberStatus validates the JSON number grammar at b[i:n] and
// returns the token end or a code and offset. It does not allocate.
func ScanNumberStatus(b []byte, i int, n int) (int, sjerr.Code, int64) {
	// Reslicing to n before the unsigned range guard lets the
	// compiler prove the digit-loop bounds (callers pass n <= len(b)).
	b = b[:n]
	if uint(i) >= uint(n) {
		return i, sjerr.CodeNumber, int64(i)
	}
	j := i
	if b[j] == '-' {
		j++
	}
	if uint(j) >= uint(n) {
		return j, sjerr.CodeNumber, int64(i)
	}
	switch {
	case b[j] == '0':
		j++
	case b[j] >= '1' && b[j] <= '9':
		j = scanDigitRunEnd(b, j)
	default:
		return j, sjerr.CodeNumber, int64(i)
	}
	if uint(j) < uint(n) && b[j] == '.' {
		j++
		if uint(j) >= uint(n) || b[j] < '0' || b[j] > '9' {
			return j, sjerr.CodeNumber, int64(i)
		}
		for j+8 <= n && isEightDigits(binary.LittleEndian.Uint64(b[j:j+8])) {
			j += 8
		}
		if j+4 <= n && isFourDigits(binary.LittleEndian.Uint32(b[j:j+4])) {
			j += 4
		}
		for uint(j) < uint(n) && b[j] >= '0' && b[j] <= '9' {
			j++
		}
	}
	if uint(j) < uint(n) && (b[j] == 'e' || b[j] == 'E') {
		j++
		if uint(j) < uint(n) && (b[j] == '+' || b[j] == '-') {
			j++
		}
		if uint(j) >= uint(n) || b[j] < '0' || b[j] > '9' {
			return j, sjerr.CodeNumber, int64(i)
		}
		for j+8 <= n && isEightDigits(binary.LittleEndian.Uint64(b[j:j+8])) {
			j += 8
		}
		if j+4 <= n && isFourDigits(binary.LittleEndian.Uint32(b[j:j+4])) {
			j += 4
		}
		for uint(j) < uint(n) && b[j] >= '0' && b[j] <= '9' {
			j++
		}
	}
	// A number token must not be followed immediately by a byte
	// that could continue it (leading-zero and trailing-garbage
	// cases such as 01, 1a, 1.2.3). Stage 1 emits one index for
	// the whole scalar run, so this check is load-bearing.
	if uint(j) < uint(n) && !NumberTerminators[b[j]] {
		return j, sjerr.CodeNumber, int64(i)
	}
	return j, sjerr.CodeOK, -1
}

// ScanNumber validates the JSON number grammar at b[i:n] and returns the
// token end. The caller guarantees b[i] starts a number. It does not allocate
// on success. An error allocates when its offset is at least 64.
func ScanNumber(b []byte, i int, n int) (int, error) {
	end, code, off := ScanNumberStatus(b, i, n)
	if code != sjerr.CodeOK {
		return end, sjerr.At(code, off)
	}
	return end, nil
}

// scanDigitRunEnd returns the end of the digit run starting at j. It
// consumes eight-byte blocks whose bytes are all ASCII digits and falls
// back to scalar checks on blocks with a non-digit or high-bit byte.
func scanDigitRunEnd(b []byte, j int) int {
	p := j
	for p+8 <= len(b) {
		non := MarkNonDigits(binary.LittleEndian.Uint64(b[p : p+8]))
		if non != 0 {
			return p + (bits.TrailingZeros64(non) >> 3)
		}
		p += 8
	}
	for p < len(b) {
		c := b[p]
		if c < '0' || c > '9' {
			break
		}
		p++
	}
	return p
}

// Digits8SWAR converts up to eight ASCII digits packed in the low bytes of
// v (little-endian). Zero bytes act as leading zeros.
func Digits8SWAR(v uint64) uint64 {
	v = ((v & 0x0F0F0F0F0F0F0F0F) * 2561) >> 8
	v = ((v & 0x00FF00FF00FF00FF) * 6553601) >> 16
	v = (v & 0x0000FFFF0000FFFF) * 42949672960001 >> 32
	return v
}

// MarkNonDigits sets the high bit of every byte of v that is not an ASCII
// digit. Carries only move to higher bytes, so the lowest set bit locates
// the first non-digit.
func MarkNonDigits(v uint64) uint64 {
	return ((v + 0x4646464646464646) | (v - 0x3030303030303030)) & 0x8080808080808080
}

// scanIntDigitsSWAR scans a run of ASCII digits starting at j with b[j]
// non-zero. It stops at the first non-digit, at end, or when the run grows
// beyond 19 digits (fits=false). The caller guarantees j < end.
func scanIntDigitsSWAR(b []byte, j, end int) (pos int, mag uint64, digits int, fits bool) {
	b = b[:end]
	pos = j
	if pos+8 <= end {
		chunk := binary.LittleEndian.Uint64(b[pos : pos+8])
		non := MarkNonDigits(chunk)
		if non != 0 {
			cnt := bits.TrailingZeros64(non) >> 3
			if cnt == 0 {
				return pos, 0, 0, true
			}
			mag = Digits8SWAR(chunk << (64 - 8*uint(cnt)))
			return pos + cnt, mag, cnt, true
		}
		mag = Digits8SWAR(chunk)
		digits = 8
		pos += 8
	}
	for pos+8 <= end && digits <= 11 {
		chunk := binary.LittleEndian.Uint64(b[pos : pos+8])
		non := MarkNonDigits(chunk)
		if non != 0 {
			cnt := bits.TrailingZeros64(non) >> 3
			if cnt == 0 {
				return pos, mag, digits, true
			}
			if digits+cnt > 19 {
				return pos, mag, digits, false
			}
			mag = mag*Pow10Uint64[cnt] + Digits8SWAR(chunk<<(64-8*uint(cnt)))
			return pos + cnt, mag, digits + cnt, true
		}
		if digits+8 > 19 {
			return pos, mag, digits, false
		}
		mag = mag*100000000 + Digits8SWAR(chunk)
		digits += 8
		pos += 8
	}
	if digits >= 8 && digits <= 15 && pos+4 <= end {
		chunk := binary.LittleEndian.Uint32(b[pos : pos+4])
		if isFourDigits(chunk) {
			mag = mag*10000 + digits4Value(chunk)
			digits += 4
			pos += 4
		}
	}
	for pos < end {
		c := b[pos]
		if c < '0' || c > '9' {
			return pos, mag, digits, true
		}
		if digits == 19 {
			return pos, mag, digits, false
		}
		mag = mag*10 + uint64(c-'0')
		digits++
		pos++
	}
	return pos, mag, digits, true
}

// scanFracDigitsSWAR accumulates a fraction digit run into w. Digits before
// the 19th significant digit are folded with SWAR chunks. Every digit still
// increments nsig so the decimal exponent shift matches finishFloatToken.
// Dropped nonzero digits set trunc.
func scanFracDigitsSWAR(
	b []byte,
	j, end int,
	w uint64,
	nsig int,
) (pos int, outW uint64, outNsig int, trunc bool) {
	b = b[:end]
	pos = j
	for pos+8 <= end && nsig < 19 {
		chunk := binary.LittleEndian.Uint64(b[pos : pos+8])
		non := MarkNonDigits(chunk)
		cnt := 8
		if non != 0 {
			cnt = bits.TrailingZeros64(non) >> 3
		}
		if cnt == 0 {
			return pos, w, nsig, false
		}
		if nsig+cnt > 19 {
			break
		}
		w = w*Pow10Uint64[cnt] + Digits8SWAR(chunk<<(64-8*uint(cnt)))
		nsig += cnt
		pos += cnt
		if cnt < 8 {
			return pos, w, nsig, false
		}
	}
	if pos+4 <= end && nsig >= 8 && nsig+4 <= 19 {
		chunk := binary.LittleEndian.Uint32(b[pos : pos+4])
		if isFourDigits(chunk) {
			w = w*10000 + digits4Value(chunk)
			nsig += 4
			pos += 4
		}
	}
	for pos < end {
		c := b[pos]
		if c < '0' || c > '9' {
			return pos, w, nsig, trunc
		}
		d := c - '0'
		if nsig < 19 {
			w = w*10 + uint64(d)
		} else if d != 0 {
			trunc = true
		}
		nsig++
		pos++
	}
	return pos, w, nsig, trunc
}

// ParseODNumberFast parses the common valid integer and float token shapes
// on the On-Demand path. ok=false means the caller must use ParseDOMNumber
// so malformed tokens, unusual long inputs, and error codes keep their exact
// behavior. It does not allocate.
func ParseODNumberFast(b []byte, i, n int) (Number, bool) {
	b = b[:n]
	if uint(i) >= uint(n) {
		return Number{}, false
	}
	c := b[i]
	if !ODNumberStartByte[c] {
		return Number{}, false
	}
	neg := int(((uint32(c) ^ 45) - 1) >> 31)
	j := i + neg
	if j >= n {
		return Number{}, false
	}
	c = b[j]
	digitStart := j
	var mag uint64
	digits := 0
	ip := unsafe.Pointer(unsafe.SliceData(b))
	if c >= '1' && c <= '9' && j+2 < n &&
		*(*byte)(unsafe.Add(ip, uintptr(j+1))) == '.' &&
		*(*byte)(unsafe.Add(ip, uintptr(j+2)))-'0' <= 9 {
		w := uint64(c - '0')
		fracDigits := 0
		pos := j + 2
		for pos+8 <= n {
			chunk := *(*uint64)(unsafe.Add(ip, uintptr(pos)))
			non := MarkNonDigits(chunk)
			cnt := 8
			if non != 0 {
				cnt = int(bits.TrailingZeros64(non) >> 3)
			}
			if cnt == 0 {
				break
			}
			if fracDigits+1+cnt > 19 {
				return Number{}, false
			}
			w = w*Pow10Uint64[cnt] + Digits8SWAR(chunk<<(64-8*uint(cnt)))
			fracDigits += cnt
			pos += cnt
			if cnt < 8 {
				break
			}
		}
		if fracDigits >= 8 && fracDigits <= 14 && pos+4 <= n {
			chunk := binary.LittleEndian.Uint32(b[pos : pos+4])
			if isFourDigits(chunk) {
				w = w*10000 + digits4Value(chunk)
				fracDigits += 4
				pos += 4
			}
		}
		for pos < n {
			d := *(*byte)(unsafe.Add(ip, uintptr(pos)))
			if d < '0' || d > '9' {
				break
			}
			if fracDigits == 18 {
				return Number{}, false
			}
			w = w*10 + uint64(d-'0')
			fracDigits++
			pos++
		}
		exp := int64(0)
		if pos < n {
			ep := *(*byte)(unsafe.Add(ip, uintptr(pos)))
			if ep == 'e' || ep == 'E' {
				if pos+4 <= n {
					sign := *(*byte)(unsafe.Add(ip, uintptr(pos+1)))
					d1 := *(*byte)(unsafe.Add(ip, uintptr(pos+2)))
					d2 := *(*byte)(unsafe.Add(ip, uintptr(pos+3)))
					if (sign == '+' || sign == '-') && d1-'0' <= 9 && d2-'0' <= 9 {
						q := pos + 4
						if q >= n || NumberTerminators[*(*byte)(unsafe.Add(ip, uintptr(q)))] {
							e := int64((d1-'0')*10 + (d2 - '0'))
							exp = e * int64(1-(int(sign)-int('+')))
							goto exponentDone
						}
					}
				}
				j := pos + 1
				esign := int64(1)
				if j < n {
					switch b[j] {
					case '+':
						j++
					case '-':
						esign = -1
						j++
					}
				}
				if j >= n || b[j] < '0' || b[j] > '9' {
					return Number{}, false
				}
				e := int64(0)
				for ; j < n && b[j] >= '0' && b[j] <= '9'; j++ {
					if e < 10000 {
						e = e*10 + int64(b[j]-'0')
					}
				}
				if j < n && !NumberTerminators[b[j]] {
					return Number{}, false
				}
				exp = esign * e
			} else if !NumberTerminators[ep] {
				return Number{}, false
			}
		}
	exponentDone:
		p := exp - int64(fracDigits)
		if w <= 1<<53-1 && p >= -22 && p <= 22 {
			f := float64(w)
			var bits uint64
			if fracDigits > 8 {
				if p >= 0 {
					f *= PowerOfTen[p]
				} else {
					f /= PowerOfTen[-p]
				}
				bits = math.Float64bits(f)
			} else {
				m := uint64(p >> 63)
				u := uint64(p)
				idxMul := u &^ m
				idxDiv := ((u ^ m) - m) & m
				tens := unsafe.Pointer(&PowerOfTen[0])
				fm := f * *(*float64)(unsafe.Add(tens, uintptr(idxMul)*8))
				fd := f / *(*float64)(unsafe.Add(tens, uintptr(idxDiv)*8))
				bm := math.Float64bits(fm)
				bd := math.Float64bits(fd)
				bits = bm ^ ((bm ^ bd) & m)
			}
			return Number{Kind: NumFloat64, F64: math.Float64frombits(bits | uint64(neg)<<63)}, true
		}
		f0, ok := computeFloat64(p, w)
		if !ok {
			return Number{}, false
		}
		return Number{
			Kind: NumFloat64,
			F64:  math.Float64frombits(math.Float64bits(f0) | uint64(neg)<<63),
		}, true
	}
	c = b[j]
	switch {
	case c == '0':
		digits = 1
		j++
		if j < n && b[j] >= '0' && b[j] <= '9' {
			return Number{}, false
		}
	case c >= '1' && c <= '9':
		bp := unsafe.Pointer(unsafe.SliceData(b))
		pos := j
		if pos+8 <= n {
			chunk := *(*uint64)(unsafe.Add(bp, uintptr(pos)))
			non := MarkNonDigits(chunk)
			if non != 0 {
				cnt := int(bits.TrailingZeros64(non) >> 3)
				if cnt == 0 {
					return Number{}, false
				}
				mag = Digits8SWAR(chunk << (64 - 8*uint(cnt)))
				digits = cnt
				pos += cnt
			} else {
				mag = Digits8SWAR(chunk)
				digits = 8
				pos += 8
				for pos+8 <= n && digits <= 11 {
					chunk = *(*uint64)(unsafe.Add(bp, uintptr(pos)))
					non = MarkNonDigits(chunk)
					if non != 0 {
						cnt := int(bits.TrailingZeros64(non) >> 3)
						if cnt == 0 {
							break
						}
						if digits+cnt > 19 {
							return Number{}, false
						}
						mag = mag*Pow10Uint64[cnt] + Digits8SWAR(chunk<<(64-8*uint(cnt)))
						digits += cnt
						pos += cnt
						break
					}
					if digits+8 > 19 {
						return Number{}, false
					}
					mag = mag*100000000 + Digits8SWAR(chunk)
					digits += 8
					pos += 8
				}
			}
		}
		for pos < n {
			d := *(*byte)(unsafe.Add(bp, uintptr(pos)))
			if d < '0' || d > '9' {
				break
			}
			if digits == 19 {
				return Number{}, false
			}
			mag = mag*10 + uint64(d-'0')
			digits++
			pos++
		}
		j = pos
		if digits == 0 {
			return Number{}, false
		}
	default:
		return Number{}, false
	}
	if j >= n || NumberTerminators[b[j]] {
		if mag > uint64(math.MaxInt64)+uint64(neg) {
			return Number{}, false
		}
		mask := -int64(neg)
		if neg == 0 && mag > math.MaxInt64 {
			return Number{Kind: NumUint64, U64: mag}, true
		}
		return Number{Kind: NumInt64, I64: (int64(mag) ^ mask) + int64(neg)}, true
	}
	c = b[j]
	if c != '.' && c != 'e' && c != 'E' {
		return Number{}, false
	}
	w := mag
	nsig := digits
	if b[digitStart] == '0' {
		w = 0
		nsig = 0
	}
	fracDigits := 0
	trunc := false
	if c == '.' {
		j++
		if j >= n || b[j] < '0' || b[j] > '9' {
			return Number{}, false
		}
		fstart := j
		if nsig == 0 {
			for j < n && b[j] == '0' {
				j++
			}
		}
		if j < n && b[j] >= '0' && b[j] <= '9' {
			j, w, nsig, trunc = scanFracDigitsSWAR(b, j, n, w, nsig)
		}
		fracDigits = j - fstart
	}
	exp := int64(0)
	if j < n && (b[j] == 'e' || b[j] == 'E') {
		j++
		esign := int64(1)
		if j < n && b[j] == '+' {
			j++
		} else if j < n && b[j] == '-' {
			esign = -1
			j++
		}
		if j >= n || b[j] < '0' || b[j] > '9' {
			return Number{}, false
		}
		e := int64(0)
		for ; j < n && b[j] >= '0' && b[j] <= '9'; j++ {
			if e < 10000 {
				e = e*10 + int64(b[j]-'0')
			}
		}
		exp = esign * e
	}
	if j < n && !NumberTerminators[b[j]] {
		return Number{}, false
	}
	p := exp - int64(fracDigits)
	if nsig > 19 {
		p += int64(nsig - 19)
	}
	if w == 0 {
		return Number{Kind: NumFloat64, F64: math.Float64frombits(uint64(neg) << 63)}, true
	}
	if !trunc && w <= 1<<53-1 && p >= -22 && p <= 22 {
		f := float64(w)
		if p >= 0 {
			f *= PowerOfTen[p]
		} else {
			f /= PowerOfTen[-p]
		}
		f = math.Float64frombits(math.Float64bits(f) | uint64(neg)<<63)
		return Number{Kind: NumFloat64, F64: f}, true
	}
	f0, ok := computeFloat64(p, w)
	if !ok {
		return Number{}, false
	}
	if trunc {
		f1, ok1 := computeFloat64(p, w+1)
		if !ok1 {
			return Number{}, false
		}
		if math.Float64bits(f1) != math.Float64bits(f0) {
			token := b[i:j]
			f, _ := strconv.ParseFloat(unsafe.String(unsafe.SliceData(token), len(token)), 64)
			if math.IsInf(f, 0) {
				return Number{}, false
			}
			return Number{Kind: NumFloat64, F64: f}, true
		}
	}
	bits := math.Float64bits(f0) | uint64(neg)<<63
	return Number{Kind: NumFloat64, F64: math.Float64frombits(bits)}, true
}

// ParseODFloat64Fast parses common valid float tokens directly to float64
// for the On-Demand get_double path. ok=false routes the token to the general
// parser so error codes, overflow, and unusual long inputs stay identical.
// It does not allocate.
func ParseODFloat64Fast(b []byte, i, n int) (float64, bool) {
	b = b[:n]
	if uint(i) >= uint(n) {
		return 0, false
	}
	c := b[i]
	if !ODNumberStartByte[c] {
		return 0, false
	}
	neg := int(((uint32(c) ^ 45) - 1) >> 31)
	j := i + neg
	if j >= n {
		return 0, false
	}
	return ParseODFloat64Head(b, n, neg, j)
}

// ParseODFloat64Head continues parsing a float64 token b[:n] after the caller
// has validated the leading sign and start byte. neg is 0 or 1 and j is the
// index of the first byte after the optional sign. ok is false when the token
// needs the full parser. It does not allocate.
func ParseODFloat64Head(b []byte, n, neg, j int) (float64, bool) {
	b = b[:n]
	c := b[j]
	if c == '0' && j+2 < n && b[j+1] == '.' && b[j+2] >= '0' && b[j+2] <= '9' && j+10 <= n {
		pos := j + 2
		chunk := binary.LittleEndian.Uint64(b[pos : pos+8])
		non := MarkNonDigits(chunk)
		cnt := 8
		if non != 0 {
			cnt = bits.TrailingZeros64(non) >> 3
		}
		if cnt > 0 {
			end := pos + cnt
			if end == n || NumberTerminators[b[end]] {
				var w uint64
				if cnt == 8 {
					w = Digits8SWAR(chunk)
				} else {
					w = Digits8SWAR(chunk << (64 - 8*uint(cnt)))
				}
				f := float64(w) / PowerOfTen[cnt]
				return math.Float64frombits(math.Float64bits(f) | uint64(neg)<<63), true
			}
		}
	}
	ip := unsafe.Pointer(unsafe.SliceData(b))
	if c >= '1' && c <= '9' && j+2 < n &&
		*(*byte)(unsafe.Add(ip, uintptr(j+1))) == '.' &&
		*(*byte)(unsafe.Add(ip, uintptr(j+2)))-'0' <= 9 {
		w := uint64(c - '0')
		fracDigits := 0
		pos := j + 2
		for fracDigits < 18 && pos+8 <= n {
			chunk := *(*uint64)(unsafe.Add(ip, uintptr(pos)))
			non := MarkNonDigits(chunk)
			if non == 0 {
				if fracDigits+1+8 > 19 {
					return 0, false
				}
				w = w*100000000 + Digits8SWAR(chunk)
				fracDigits += 8
				pos += 8
				continue
			}
			cnt := int(bits.TrailingZeros64(non) >> 3)
			if cnt == 0 {
				break
			}
			if fracDigits+1+cnt > 19 {
				return 0, false
			}
			w = w*Pow10Uint64[cnt] + Digits8SWAR(chunk<<(64-8*uint(cnt)))
			fracDigits += cnt
			pos += cnt
			break
		}
		for pos < n && fracDigits < 18 {
			d := *(*byte)(unsafe.Add(ip, uintptr(pos)))
			if d < '0' || d > '9' {
				break
			}
			w = w*10 + uint64(d-'0')
			fracDigits++
			pos++
		}
		exp := int64(0)
		if pos < n {
			ep := *(*byte)(unsafe.Add(ip, uintptr(pos)))
			if ep == 'e' || ep == 'E' {
				if pos+4 <= n {
					sign := *(*byte)(unsafe.Add(ip, uintptr(pos+1)))
					d1 := *(*byte)(unsafe.Add(ip, uintptr(pos+2)))
					d2 := *(*byte)(unsafe.Add(ip, uintptr(pos+3)))
					if (sign == '+' || sign == '-') && d1-'0' <= 9 && d2-'0' <= 9 {
						q := pos + 4
						if q >= n || NumberTerminators[*(*byte)(unsafe.Add(ip, uintptr(q)))] {
							e := int64((d1-'0')*10 + (d2 - '0'))
							exp = e * int64(1-(int(sign)-int('+')))
							goto exponentDone64
						}
					}
				}
				var ok bool
				exp, ok = parseFastExponent(b, pos, n)
				if !ok {
					return 0, false
				}
			} else if !NumberTerminators[ep] {
				return 0, false
			}
		}
	exponentDone64:
		p := exp - int64(fracDigits)
		if w <= 1<<53-1 && p >= -22 && p <= 22 {
			f := float64(w)
			var bits uint64
			if fracDigits > 8 {
				if p >= 0 {
					f *= PowerOfTen[p]
				} else {
					f /= PowerOfTen[-p]
				}
				bits = math.Float64bits(f)
			} else {
				m := uint64(p >> 63)
				u := uint64(p)
				idxMul := u &^ m
				idxDiv := ((u ^ m) - m) & m
				tens := unsafe.Pointer(&PowerOfTen[0])
				fm := f * *(*float64)(unsafe.Add(tens, uintptr(idxMul)*8))
				fd := f / *(*float64)(unsafe.Add(tens, uintptr(idxDiv)*8))
				bm := math.Float64bits(fm)
				bd := math.Float64bits(fd)
				bits = bm ^ ((bm ^ bd) & m)
			}
			return math.Float64frombits(bits | uint64(neg)<<63), true
		}
		f0, ok := computeFloat64(p, w)
		if !ok {
			return 0, false
		}
		return math.Float64frombits(math.Float64bits(f0) | uint64(neg)<<63), true
	}
	if c >= '1' && c <= '9' && j+8 <= n {
		chunk := binary.LittleEndian.Uint64(b[j : j+8])
		cnt := int(bits.TrailingZeros64(MarkNonDigits(chunk)) >> 3)
		if cnt > 0 {
			pos := j + cnt
			if pos == n || NumberTerminators[b[pos]] {
				w := Digits8SWAR(chunk << (64 - 8*uint(cnt)))
				f := float64(w)
				return math.Float64frombits(math.Float64bits(f) | uint64(neg)<<63), true
			}
		}
	}
	var mag uint64
	digits := 0
	switch {
	case c == '0':
		j++
		if j < n && b[j] >= '0' && b[j] <= '9' {
			return 0, false
		}
	case c >= '1' && c <= '9':
		if j+1 < n && b[j+1] >= '0' && b[j+1] <= '9' {
			pos := j
			for pos+8 <= n {
				chunk := binary.LittleEndian.Uint64(b[pos : pos+8])
				non := MarkNonDigits(chunk)
				if non != 0 {
					cnt := int(bits.TrailingZeros64(non) >> 3)
					if cnt > 0 {
						if digits+cnt > 19 {
							return 0, false
						}
						mag = mag*Pow10Uint64[cnt] + Digits8SWAR(chunk<<(64-8*uint(cnt)))
						digits += cnt
						pos += cnt
					}
					break
				}
				if digits+8 > 19 {
					break
				}
				mag = mag*100000000 + Digits8SWAR(chunk)
				digits += 8
				pos += 8
				if pos >= n || NumberTerminators[b[pos]] {
					break
				}
			}
			if digits >= 8 && digits <= 15 && pos+4 <= n {
				chunk := binary.LittleEndian.Uint32(b[pos : pos+4])
				if isFourDigits(chunk) {
					mag = mag*10000 + digits4Value(chunk)
					digits += 4
					pos += 4
				}
			}
			for pos < n {
				d := b[pos]
				if d < '0' || d > '9' {
					break
				}
				if digits == 19 {
					return 0, false
				}
				mag = mag*10 + uint64(d-'0')
				digits++
				pos++
			}
			j = pos
			if digits == 0 {
				return 0, false
			}
		} else {
			mag = uint64(c - '0')
			digits = 1
			j++
		}
	default:
		return 0, false
	}
	if j >= n || NumberTerminators[b[j]] {
		if mag <= math.MaxInt64 {
			signed := (int64(mag) ^ -int64(neg)) + int64(neg)
			return float64(signed), true
		}
		if neg != 0 {
			return 0, false
		}
		return float64(mag), true
	}
	c = b[j]
	if c != '.' && c != 'e' && c != 'E' {
		return 0, false
	}
	w := mag
	totalSig := digits
	fracDigits := 0
	if c == '.' {
		j++
		if j >= n || b[j] < '0' || b[j] > '9' {
			return 0, false
		}
		fstart := j
		pos := j
		for pos+8 <= n {
			chunk := binary.LittleEndian.Uint64(b[pos : pos+8])
			non := MarkNonDigits(chunk)
			cnt := 8
			if non != 0 {
				cnt = bits.TrailingZeros64(non) >> 3
			}
			if cnt == 0 {
				break
			}
			if totalSig+cnt > 19 {
				return 0, false
			}
			w = w*Pow10Uint64[cnt] + Digits8SWAR(chunk<<(64-8*uint(cnt)))
			totalSig += cnt
			pos += cnt
			if cnt < 8 {
				break
			}
		}
		for pos < n {
			d := b[pos]
			if d < '0' || d > '9' {
				break
			}
			if totalSig == 19 {
				return 0, false
			}
			w = w*10 + uint64(d-'0')
			totalSig++
			pos++
		}
		j = pos
		fracDigits = j - fstart
	}
	exp := int64(0)
	if j < n && (b[j] == 'e' || b[j] == 'E') {
		j++
		esign := int64(1)
		if j < n && b[j] == '+' {
			j++
		} else if j < n && b[j] == '-' {
			esign = -1
			j++
		}
		if j >= n || b[j] < '0' || b[j] > '9' {
			return 0, false
		}
		e := int64(0)
		for ; j < n && b[j] >= '0' && b[j] <= '9'; j++ {
			if e < 10000 {
				e = e*10 + int64(b[j]-'0')
			}
		}
		exp = esign * e
	}
	if j < n && !NumberTerminators[b[j]] {
		return 0, false
	}
	if w == 0 {
		return math.Float64frombits(uint64(neg) << 63), true
	}
	p := exp - int64(fracDigits)
	if w <= 1<<53-1 && p >= -22 && p <= 22 {
		f := float64(w)
		if p >= 0 {
			f *= PowerOfTen[p]
		} else {
			f /= PowerOfTen[-p]
		}
		return math.Float64frombits(math.Float64bits(f) | uint64(neg)<<63), true
	}
	f0, ok := computeFloat64(p, w)
	if !ok {
		return 0, false
	}
	return math.Float64frombits(math.Float64bits(f0) | uint64(neg)<<63), true
}

// ParseODFloat32Head parses a float32 token b[:n] after the caller has
// validated the leading sign and start byte. neg is 0 or 1 and j is the index
// of the first byte after the optional sign. ok is false when the token needs
// the full parser. It does not allocate.
func ParseODFloat32Head(b []byte, n int, neg, j int) (float32, bool) {
	b = b[:n]
	c := b[j]
	if c == '0' && j+2 < n && b[j+1] == '.' && b[j+2] >= '0' && b[j+2] <= '9' && j+10 <= n {
		pos := j + 2
		chunk := binary.LittleEndian.Uint64(b[pos : pos+8])
		non := MarkNonDigits(chunk)
		cnt := 8
		if non != 0 {
			cnt = bits.TrailingZeros64(non) >> 3
		}
		if cnt > 0 && cnt <= 7 {
			end := pos + cnt
			if end == n || NumberTerminators[b[end]] {
				w := Digits8SWAR(chunk << (64 - 8*uint(cnt)))
				f := float32(w) / float32(Pow10Uint64[cnt])
				return math.Float32frombits(math.Float32bits(f) | uint32(neg)<<31), true
			}
		}
	}
	if c >= '1' && c <= '9' && j+2 < n && b[j+1] == '.' && b[j+2]-'0' <= 9 {
		bp := unsafe.Pointer(unsafe.SliceData(b))
		w := uint64(c - '0')
		fracDigits := 0
		pos := j + 2
		for fracDigits < 18 && pos+8 <= n {
			chunk := *(*uint64)(unsafe.Add(bp, uintptr(pos)))
			non := MarkNonDigits(chunk)
			if non == 0 {
				if fracDigits+1+8 > 19 {
					return 0, false
				}
				w = w*100000000 + Digits8SWAR(chunk)
				fracDigits += 8
				pos += 8
				continue
			}
			cnt := int(bits.TrailingZeros64(non) >> 3)
			if cnt == 0 {
				break
			}
			if fracDigits+1+cnt > 19 {
				return 0, false
			}
			w = w*Pow10Uint64[cnt] + Digits8SWAR(chunk<<(64-8*uint(cnt)))
			fracDigits += cnt
			pos += cnt
			break
		}
		for pos < n && fracDigits < 18 {
			d := *(*byte)(unsafe.Add(bp, uintptr(pos)))
			if d < '0' || d > '9' {
				break
			}
			w = w*10 + uint64(d-'0')
			fracDigits++
			pos++
		}
		exp := int64(0)
		if pos < n {
			ep := *(*byte)(unsafe.Add(bp, uintptr(pos)))
			if ep == 'e' || ep == 'E' {
				if pos+4 <= n {
					sign := *(*byte)(unsafe.Add(bp, uintptr(pos+1)))
					d1 := *(*byte)(unsafe.Add(bp, uintptr(pos+2)))
					d2 := *(*byte)(unsafe.Add(bp, uintptr(pos+3)))
					if (sign == '+' || sign == '-') && d1-'0' <= 9 && d2-'0' <= 9 {
						q := pos + 4
						if q >= n || NumberTerminators[*(*byte)(unsafe.Add(bp, uintptr(q)))] {
							e := int64((d1-'0')*10 + (d2 - '0'))
							exp = e * int64(1-(int(sign)-int('+')))
							goto exponentDone32
						}
					}
				}
				var ok bool
				exp, ok = parseFastExponent(b, pos, n)
				if !ok {
					return 0, false
				}
			} else if !NumberTerminators[ep] {
				return 0, false
			}
		}
	exponentDone32:
		p := exp - int64(fracDigits)
		if p >= -10 && p <= 10 && w <= 16777215 {
			f := float32(w)
			m := uint64(p >> 63)
			u := uint64(p)
			idxMul := u &^ m
			idxDiv := ((u ^ m) - m) & m
			tens := unsafe.Pointer(&powerOfTenFloat32[0])
			fm := f * *(*float32)(unsafe.Add(tens, uintptr(idxMul)*4))
			fd := f / *(*float32)(unsafe.Add(tens, uintptr(idxDiv)*4))
			bm := math.Float32bits(fm)
			bd := math.Float32bits(fd)
			bits := bm ^ ((bm ^ bd) & uint32(m))
			return math.Float32frombits(bits | uint32(neg)<<31), true
		}
		f0, ok := computeFloat32(p, w)
		if !ok {
			return 0, false
		}
		return math.Float32frombits(math.Float32bits(f0) | uint32(neg)<<31), true
	}
	var mag uint64
	digits := 0
	switch {
	case c == '0':
		j++
		if j < n && b[j] >= '0' && b[j] <= '9' {
			return 0, false
		}
	case c >= '1' && c <= '9':
		if j+1 < n && b[j+1] >= '0' && b[j+1] <= '9' {
			var fits bool
			j, mag, digits, fits = scanIntDigitsSWAR(b, j, n)
			if !fits || digits == 0 {
				return 0, false
			}
		} else {
			mag = uint64(c - '0')
			digits = 1
			j++
		}
	default:
		return 0, false
	}
	if j >= n || NumberTerminators[b[j]] {
		if neg != 0 && mag > 1<<63 {
			return 0, false
		}
		f, ok := computeFloat32(0, mag)
		if !ok {
			return 0, false
		}
		if mag == 0 {
			return math.Float32frombits(uint32(neg) << 31), true
		}
		return math.Float32frombits(math.Float32bits(f) | uint32(neg)<<31), true
	}
	c = b[j]
	if c != '.' && c != 'e' && c != 'E' {
		return 0, false
	}
	w := mag
	totalSig := digits
	fracDigits := 0
	if c == '.' {
		j++
		if j >= n || b[j] < '0' || b[j] > '9' {
			return 0, false
		}
		fstart := j
		pos := j
		for pos+8 <= n {
			chunk := binary.LittleEndian.Uint64(b[pos : pos+8])
			non := MarkNonDigits(chunk)
			cnt := 8
			if non != 0 {
				cnt = bits.TrailingZeros64(non) >> 3
			}
			if cnt == 0 {
				break
			}
			if totalSig+cnt > 19 {
				return 0, false
			}
			w = w*Pow10Uint64[cnt] + Digits8SWAR(chunk<<(64-8*uint(cnt)))
			totalSig += cnt
			pos += cnt
			if cnt < 8 {
				break
			}
		}
		for pos < n {
			d := b[pos]
			if d < '0' || d > '9' {
				break
			}
			if totalSig == 19 {
				return 0, false
			}
			w = w*10 + uint64(d-'0')
			totalSig++
			pos++
		}
		j = pos
		fracDigits = j - fstart
	}
	exp := int64(0)
	if j < n && (b[j] == 'e' || b[j] == 'E') {
		j++
		esign := int64(1)
		if j < n && b[j] == '+' {
			j++
		} else if j < n && b[j] == '-' {
			esign = -1
			j++
		}
		if j >= n || b[j] < '0' || b[j] > '9' {
			return 0, false
		}
		e := int64(0)
		for ; j < n && b[j] >= '0' && b[j] <= '9'; j++ {
			if e < 10000 {
				e = e*10 + int64(b[j]-'0')
			}
		}
		exp = esign * e
	}
	if j < n && !NumberTerminators[b[j]] {
		return 0, false
	}
	if w == 0 {
		return math.Float32frombits(uint32(neg) << 31), true
	}
	p := exp - int64(fracDigits)
	f0, ok := computeFloat32(p, w)
	if !ok {
		return 0, false
	}
	return math.Float32frombits(math.Float32bits(f0) | uint32(neg)<<31), true
}

// scanDigitsFast parses a digit run of at most 19 digits in one pass.
// Longer runs return fits=false and end at the end of the whole run so
// the caller takes the overflow-checking scalar path.
func scanDigitsFast(b []byte, j int) (end int, mag uint64, digits int, fits bool) {
	k := j
	count := 0
	for k < len(b) {
		c := b[k]
		if c < '0' || c > '9' {
			break
		}
		if count == 19 {
			k++
			for k < len(b) && b[k] >= '0' && b[k] <= '9' {
				k++
			}
			return k, 0, 0, false
		}
		mag = mag*10 + uint64(c-'0')
		count++
		k++
	}
	return k, mag, count, true
}

// ScanIntegerToken validates an integer token while accumulating its value.
// A true isFloat result means the token contains a fraction or exponent and
// must be parsed with ScanNumber and ParseNumberValue. num is then the zero
// Number. It does not allocate on success. An error allocates when its offset
// is at least 64.
func ScanIntegerToken(b []byte, i int, n int) (end int, num Number, isFloat bool, err error) {
	// Reslicing to n before the unsigned range guard lets the
	// compiler prove the digit-loop bounds (callers pass n <= len(b)).
	b = b[:n]
	if uint(i) >= uint(n) {
		return i, Number{}, false, sjerr.At(sjerr.CodeNumber, int64(i))
	}
	j := i
	neg := false
	if b[j] == '-' {
		neg = true
		j++
	}
	if uint(j) >= uint(n) {
		return j, Number{}, false, sjerr.At(sjerr.CodeNumber, int64(i))
	}
	var mag uint64
	overflow := false
	switch {
	case b[j] == '0':
		j++
	case b[j] >= '1' && b[j] <= '9':
		end, v, n, fits := scanDigitsFast(b, j)
		if fits {
			_ = n
			mag = v
			j = end
		} else {
			const maxDiv10 = math.MaxUint64 / 10
			const maxMod10 = math.MaxUint64 % 10
			j = end
			for k := i; k < end; k++ {
				c := b[k]
				if c == '-' {
					continue
				}
				d := uint64(c - '0')
				if mag > maxDiv10 || (mag == maxDiv10 && d > maxMod10) {
					overflow = true
					break
				}
				mag = mag*10 + d
			}
		}
	default:
		return j, Number{}, false, sjerr.At(sjerr.CodeNumber, int64(i))
	}
	if j < len(b) && (b[j] == '.' || b[j] == 'e' || b[j] == 'E') {
		// The caller rescans with ScanNumber, so only the marker matters.
		return j, Number{}, true, nil
	}
	if j < len(b) && !NumberTerminators[b[j]] {
		return j, Number{}, false, sjerr.At(sjerr.CodeNumber, int64(i))
	}
	if overflow || (neg && mag > 1<<63) {
		return j, Number{}, false, sjerr.At(sjerr.CodeBigint, int64(i))
	}
	switch {
	case neg:
		if mag == 1<<63 {
			num = Number{Kind: NumInt64, I64: math.MinInt64}
		} else {
			num = Number{Kind: NumInt64, I64: -int64(mag)}
		}
	case mag <= math.MaxInt64:
		num = Number{Kind: NumInt64, I64: int64(mag)}
	default:
		num = Number{Kind: NumUint64, U64: mag}
	}
	return j, num, false, nil
}

// ParseDOMNumber parses the number token at b[i:n] in one walk for
// the DOM builder, returning the token end and value. It preserves
// the error precedence of the ScanIntegerToken + ScanNumber +
// ParseNumberValue sequence it replaces. Integer-part grammar and
// terminator errors (CodeNumber at i) come first, overflow is
// CodeBigint at i after the terminator check, and float grammar or value
// errors are CodeNumber at i. On CodeBigint the returned end is the
// integer-part end, for emitBigInt slicing. It does not allocate on success.
// Errors allocate at offsets of at least 64 and may allocate when the rare
// strconv range fallback runs.
func ParseDOMNumber(b []byte, i int, n int) (int, Number, error) {
	b = b[:n]
	if uint(i) >= uint(n) {
		return i, Number{}, sjerr.At(sjerr.CodeNumber, int64(i))
	}
	j := i
	neg := false
	if b[j] == '-' {
		neg = true
		j++
	}
	if uint(j) >= uint(n) {
		return j, Number{}, sjerr.At(sjerr.CodeNumber, int64(i))
	}
	var mag uint64
	overflow := false
	intStart := j
	switch {
	case b[j] == '0':
		j++
	case b[j] >= '1' && b[j] <= '9':
		digitsStart := j
		end, v, _, fits := scanDigitsFast(b, j)
		if fits {
			mag = v
			j = end
		} else {
			j = end
			const maxDiv10 = math.MaxUint64 / 10
			const maxMod10 = math.MaxUint64 % 10
			for k := digitsStart; k < end; k++ {
				d := uint64(b[k] - '0')
				if k-digitsStart < 19 {
					mag = mag*10 + d
				} else if !overflow {
					if mag > maxDiv10 || (mag == maxDiv10 && d > maxMod10) {
						overflow = true
					} else {
						mag = mag*10 + d
					}
				}
			}
		}
	default:
		return j, Number{}, sjerr.At(sjerr.CodeNumber, int64(i))
	}
	if uint(j) < uint(n) && (b[j] == '.' || b[j] == 'e' || b[j] == 'E') {
		if j-intStart <= 19 {
			var w uint64
			nsig := 0
			if b[intStart] != '0' {
				w = mag
				nsig = j - intStart
			}
			end, num, err := finishFloatToken(b, i, j, n, neg, w, nsig, false)
			if err != nil {
				return end, Number{}, err
			}
			if uint(end) < uint(n) && !NumberTerminators[b[end]] {
				return end, Number{}, sjerr.At(sjerr.CodeNumber, int64(i))
			}
			return end, num, nil
		}
		// Long integer parts are rare. Use the general scan and parse sequence
		// so truncation and rounding stay exact.
		end, serr := ScanNumber(b, i, n)
		if serr != nil {
			return end, Number{}, serr
		}
		num, perr := ParseNumberValue(b, i, end)
		if perr != nil {
			return end, Number{}, perr
		}
		return end, num, nil
	}
	if uint(j) < uint(n) && !NumberTerminators[b[j]] {
		return j, Number{}, sjerr.At(sjerr.CodeNumber, int64(i))
	}
	if overflow || (neg && mag > 1<<63) {
		return j, Number{}, sjerr.At(sjerr.CodeBigint, int64(i))
	}
	var num Number
	switch {
	case neg:
		if mag == 1<<63 {
			num = Number{Kind: NumInt64, I64: math.MinInt64}
		} else {
			num = Number{Kind: NumInt64, I64: -int64(mag)}
		}
	case mag <= math.MaxInt64:
		num = Number{Kind: NumInt64, I64: int64(mag)}
	default:
		num = Number{Kind: NumUint64, U64: mag}
	}
	return j, num, nil
}

// FinishFloatParsed converts a grammar-validated float token b[ts:te] from
// state accumulated from its significand. neg is the sign, w holds the first
// 19 significant digits, nsig is the total significant digit count, trunc is
// true when dropped nonzero digits were discarded, fracDigits is the number of
// fraction digits, and exp is the saturated signed exponent. The numeric policy
// matches ParseNumberValue and errors report CodeNumber at ts. It does not
// allocate on success. Errors allocate at offsets of at least 64 and may
// allocate when the rare strconv range fallback runs.
func FinishFloatParsed(
	b []byte,
	ts, te int,
	neg bool,
	w uint64,
	nsig int,
	trunc bool,
	fracDigits int,
	exp int64,
) (Number, error) {
	p := exp - int64(fracDigits)
	if nsig > 19 {
		p += int64(nsig - 19)
	}
	if w == 0 {
		if neg {
			return Number{Kind: NumFloat64, F64: math.Copysign(0, -1)}, nil
		}
		return Number{Kind: NumFloat64, F64: 0}, nil
	}
	if !trunc && w <= 1<<53-1 && p >= -22 && p <= 22 {
		f := float64(w)
		if p >= 0 {
			f *= PowerOfTen[p]
		} else {
			f /= PowerOfTen[-p]
		}
		if neg {
			f = -f
		}
		return Number{Kind: NumFloat64, F64: f}, nil
	}
	f0, ok := computeFloat64(p, w)
	if !ok {
		return Number{}, sjerr.At(sjerr.CodeNumber, int64(ts))
	}
	if trunc {
		f1, ok1 := computeFloat64(p, w+1)
		if !ok1 || math.Float64bits(f1) != math.Float64bits(f0) {
			token := b[ts:te]
			f, _ := strconv.ParseFloat(unsafe.String(unsafe.SliceData(token), len(token)), 64)
			if math.IsInf(f, 0) {
				return Number{}, sjerr.At(sjerr.CodeNumber, int64(ts))
			}
			return Number{Kind: NumFloat64, F64: f}, nil
		}
	}
	bits := math.Float64bits(f0)
	if neg {
		bits |= 1 << 63
	}
	return Number{Kind: NumFloat64, F64: math.Float64frombits(bits)}, nil
}

// finishFloat32Token scans the fraction and exponent tail starting at j and
// rounds directly to binary32 with computeFloat32, without double rounding
// through float64. advanced reports whether the caller should advance the
// iterator. It is true for a decoded value and for finite-float64 float32
// overflow. It is false for syntax errors and float64 magnitude overflow.
func finishFloat32Token(
	b []byte,
	i int,
	j int,
	end int,
	neg bool,
	w uint64,
	nsig int,
	trunc bool,
) (int, float32, bool, error) {
	b = b[:end]
	fracDigits := 0
	if j < end && b[j] == '.' {
		j++
		if j >= end || b[j] < '0' || b[j] > '9' {
			return j, 0, false, sjerr.At(sjerr.CodeNumber, int64(i))
		}
		fstart := j
		if nsig == 0 {
			for j < end && b[j] == '0' {
				j++
			}
		}
		if j < end && b[j] >= '0' && b[j] <= '9' {
			for j+8 <= end && nsig <= 11 {
				chunk := binary.LittleEndian.Uint64(b[j : j+8])
				if !isEightDigits(chunk) {
					break
				}
				w = w*100000000 + digits8Value(chunk)
				nsig += 8
				j += 8
			}
			if j+4 <= end && nsig >= 8 && nsig <= 15 {
				chunk := binary.LittleEndian.Uint32(b[j : j+4])
				if isFourDigits(chunk) {
					w = w*10000 + digits4Value(chunk)
					nsig += 4
					j += 4
				}
			}
			for j < end {
				c := b[j]
				if c < '0' || c > '9' {
					break
				}
				d := c - '0'
				if nsig < 19 {
					w = w*10 + uint64(d)
				} else if d != 0 {
					trunc = true
				}
				nsig++
				j++
			}
		}
		fracDigits = j - fstart
	}
	exp := int64(0)
	if j < end && (b[j] == 'e' || b[j] == 'E') {
		j++
		esign := int64(1)
		if j < end && b[j] == '+' {
			j++
		} else if j < end && b[j] == '-' {
			esign = -1
			j++
		}
		if j >= end || b[j] < '0' || b[j] > '9' {
			return j, 0, false, sjerr.At(sjerr.CodeNumber, int64(i))
		}
		e := int64(0)
		for ; j < end && b[j] >= '0' && b[j] <= '9'; j++ {
			if e < 10000 {
				e = e*10 + int64(b[j]-'0')
			}
		}
		exp = esign * e
	}
	p := exp - int64(fracDigits)
	if nsig > 19 {
		p += int64(nsig - 19)
	}
	if w == 0 {
		if neg {
			return j, float32(math.Copysign(0, -1)), true, nil
		}
		return j, 0, true, nil
	}
	f0, ok := computeFloat32(p, w)
	if !ok {
		_, ok64 := computeFloat64(p, w)
		if trunc {
			_, ok1 := computeFloat64(p, w+1)
			if ok64 != ok1 {
				token := b[i:j]
				f64, _ := strconv.ParseFloat(
					unsafe.String(unsafe.SliceData(token), len(token)),
					64,
				)
				if math.IsInf(f64, 0) {
					return j, 0, false, sjerr.At(sjerr.CodeNumber, int64(i))
				}
				return j, 0, true, sjerr.At(sjerr.CodeNumberOutOfRange, int64(i))
			}
		}
		if !ok64 {
			return j, 0, false, sjerr.At(sjerr.CodeNumber, int64(i))
		}
		return j, 0, true, sjerr.At(sjerr.CodeNumberOutOfRange, int64(i))
	}
	if trunc {
		f1, ok1 := computeFloat32(p, w+1)
		if !ok1 || math.Float32bits(f1) != math.Float32bits(f0) {
			token := b[i:j]
			f, err := strconv.ParseFloat(unsafe.String(unsafe.SliceData(token), len(token)), 32)
			if err != nil {
				f64, _ := strconv.ParseFloat(
					unsafe.String(unsafe.SliceData(token), len(token)),
					64,
				)
				if math.IsInf(f64, 0) {
					return j, 0, false, sjerr.At(sjerr.CodeNumber, int64(i))
				}
				return j, 0, true, sjerr.At(sjerr.CodeNumberOutOfRange, int64(i))
			}
			return j, float32(f), true, nil
		}
	}
	if neg {
		return j, math.Float32frombits(math.Float32bits(f0) | 1<<31), true, nil
	}
	return j, f0, true, nil
}

// ParseODFloat32 parses the number token b[i:n] directly to float32 while
// applying the JSON grammar, integer-overflow, terminator, and error-code
// rules. advanced reports whether the caller should advance the iterator.
// It is true on success and for finite-float64 float32 overflow reported as
// CodeNumberOutOfRange. It is false for syntax errors, integer overflow, and
// values whose float64 magnitude overflows. It does not allocate on success.
// Errors allocate at offsets of at least 64 and may allocate when the rare
// strconv range fallback runs.
func ParseODFloat32(b []byte, i int, n int) (float32, bool, error) {
	b = b[:n]
	if uint(i) >= uint(n) {
		return 0, false, sjerr.At(sjerr.CodeNumber, int64(i))
	}
	j := i
	neg := false
	if b[j] == '-' {
		neg = true
		j++
	}
	if uint(j) >= uint(n) {
		return 0, false, sjerr.At(sjerr.CodeNumber, int64(i))
	}
	var mag uint64
	var w uint64
	nsig := 0
	trunc := false
	overflow := false
	switch {
	case b[j] == '0':
		j++
	case b[j] >= '1' && b[j] <= '9':
		end, v, digits, fits := scanDigitsFast(b, j)
		if fits {
			mag = v
			w = v
			nsig = digits
			j = end
		} else {
			const maxDiv10 = math.MaxUint64 / 10
			const maxMod10 = math.MaxUint64 % 10
			j = end
			for k := i; k < end; k++ {
				c := b[k]
				if c == '-' {
					continue
				}
				d := uint64(c - '0')
				if !overflow {
					if mag > maxDiv10 || (mag == maxDiv10 && d > maxMod10) {
						overflow = true
					} else {
						mag = mag*10 + d
					}
				}
				if nsig < 19 {
					w = w*10 + d
				} else if d != 0 {
					trunc = true
				}
				nsig++
			}
		}
	default:
		return 0, false, sjerr.At(sjerr.CodeNumber, int64(i))
	}
	hasFloat := j < len(b) && (b[j] == '.' || b[j] == 'e' || b[j] == 'E')
	if !hasFloat {
		if j < len(b) && !NumberTerminators[b[j]] {
			return 0, false, sjerr.At(sjerr.CodeNumber, int64(i))
		}
		if overflow || (neg && mag > 1<<63) {
			return 0, false, sjerr.At(sjerr.CodeNumberOutOfRange, int64(i))
		}
	}
	end, f, advanced, err := finishFloat32Token(b, i, j, len(b), neg, w, nsig, trunc)
	if err != nil {
		return 0, advanced, err
	}
	if end < len(b) && !NumberTerminators[b[end]] {
		return 0, false, sjerr.At(sjerr.CodeNumber, int64(i))
	}
	return f, advanced, nil
}

// ParseNumberValue parses the grammar-valid token b[i:end]. It does not
// allocate on success. Errors allocate at offsets of at least 64 and may
// allocate when the rare strconv range fallback runs.
func ParseNumberValue(b []byte, i int, end int) (Number, error) {
	b = b[:end]
	neg := false
	j := i
	if b[j] == '-' {
		neg = true
		j++
	}
	isFloat := false
	for k := j; k < end; k++ {
		if b[k] == '.' || b[k] == 'e' || b[k] == 'E' {
			isFloat = true
			break
		}
	}
	if !isFloat {
		return parseIntToken(b, j, end, neg, i)
	}
	return parseFloatToken(b, i, end, neg)
}

func parseIntToken(b []byte, j int, end int, neg bool, start int) (Number, error) {
	b = b[:end]
	var mag uint64
	overflow := false
	for k := j; k < end; k++ {
		d := uint64(b[k] - '0')
		if mag > (math.MaxUint64-d)/10 {
			overflow = true
			break
		}
		mag = mag*10 + d
	}
	if overflow {
		return Number{}, sjerr.At(sjerr.CodeBigint, int64(start))
	}
	if neg {
		if mag > 1<<63 {
			return Number{}, sjerr.At(sjerr.CodeBigint, int64(start))
		}
		if mag == 1<<63 {
			return Number{Kind: NumInt64, I64: math.MinInt64}, nil
		}
		return Number{Kind: NumInt64, I64: -int64(mag)}, nil
	}
	if mag <= math.MaxInt64 {
		return Number{Kind: NumInt64, I64: int64(mag)}, nil
	}
	return Number{Kind: NumUint64, U64: mag}, nil
}

func parseFloatToken(b []byte, i int, end int, neg bool) (Number, error) {
	b = b[:end]
	// Collect the first 19 significant digits, the number of fraction
	// digits, and the decimal exponent. Leading zeros are skipped without
	// entering the significant count. Dropped digits set trunc only when
	// they are nonzero. The resulting p is the power of ten applied to the
	// 19-digit mantissa w. Clinger's fast path applies when there is no
	// truncation, w fits in 53 bits, and |p| <= 22 (exact power of ten).
	// All other cases use Eisel-Lemire computeFloat64, with strconv as the
	// final fallback when truncation straddles a rounding boundary.
	j := i
	if neg {
		j++
	}
	var w uint64
	nsig := 0
	trunc := false
	for j < end {
		if j+8 <= end {
			chunk := binary.LittleEndian.Uint64(b[j : j+8])
			if chunk == 0x3030303030303030 {
				if nsig > 0 {
					if nsig < 19 {
						shift := min(19-nsig, 8)
						w *= Pow10Uint64[shift]
					}
					nsig += 8
				}
				j += 8
				continue
			}
			if nsig <= 11 && b[j] != '0' && isEightDigits(chunk) {
				w = w*100000000 + digits8Value(chunk)
				nsig += 8
				j += 8
				continue
			}
		}
		if b[j] < '0' || b[j] > '9' {
			break
		}
		d := b[j] - '0'
		if nsig == 0 && d == 0 {
			j++
			continue
		}
		if nsig < 19 {
			w = w*10 + uint64(d)
		} else if d != 0 {
			trunc = true
		}
		nsig++
		j++
	}
	_, num, err := finishFloatToken(b, i, j, end, neg, w, nsig, trunc)
	return num, err
}

// finishFloatToken walks the fraction and exponent tail of a float
// token starting just past the integer part (j) and computes the
// value from the accumulated first-stage state (w, nsig, trunc).
// It returns the token end. Grammar first-digit checks after '.'
// and the exponent marker are included so unvalidated tokens fail
// with the same CodeNumber at i as ScanNumber.
func finishFloatToken(
	b []byte,
	i int,
	j int,
	end int,
	neg bool,
	w uint64,
	nsig int,
	trunc bool,
) (int, Number, error) {
	b = b[:end]
	fracDigits := 0
	if j < end && b[j] == '.' {
		j++
		if j >= end || b[j] < '0' || b[j] > '9' {
			return j, Number{}, sjerr.At(sjerr.CodeNumber, int64(i))
		}
		fstart := j
		if nsig == 0 {
			for j < end && b[j] == '0' {
				j++
			}
		}
		if j < end && b[j] >= '0' && b[j] <= '9' {
			for j+8 <= end && nsig <= 11 {
				chunk := binary.LittleEndian.Uint64(b[j : j+8])
				if !isEightDigits(chunk) {
					break
				}
				w = w*100000000 + digits8Value(chunk)
				nsig += 8
				j += 8
			}
			if j+4 <= end && nsig >= 8 && nsig <= 15 {
				chunk := binary.LittleEndian.Uint32(b[j : j+4])
				if isFourDigits(chunk) {
					w = w*10000 + digits4Value(chunk)
					nsig += 4
					j += 4
				}
			}
			for j < end {
				c := b[j]
				if c < '0' || c > '9' {
					break
				}
				d := c - '0'
				if nsig < 19 {
					w = w*10 + uint64(d)
				} else if d != 0 {
					trunc = true
				}
				nsig++
				j++
			}
		}
		fracDigits = j - fstart
	}
	exp := int64(0)
	if j < end && (b[j] == 'e' || b[j] == 'E') {
		j++
		esign := int64(1)
		if j < end && b[j] == '+' {
			j++
		} else if j < end && b[j] == '-' {
			esign = -1
			j++
		}
		if j >= end || b[j] < '0' || b[j] > '9' {
			return j, Number{}, sjerr.At(sjerr.CodeNumber, int64(i))
		}
		// Saturate the exponent accumulation the same way strconv's
		// readFloat does, so very long exponents agree exactly.
		e := int64(0)
		for ; j < end && b[j] >= '0' && b[j] <= '9'; j++ {
			if e < 10000 {
				e = e*10 + int64(b[j]-'0')
			}
		}
		exp = esign * e
	}
	p := exp - int64(fracDigits)
	if nsig > 19 {
		p += int64(nsig - 19)
	}
	if w == 0 {
		if neg {
			return j, Number{Kind: NumFloat64, F64: math.Copysign(0, -1)}, nil
		}
		return j, Number{Kind: NumFloat64, F64: 0}, nil
	}
	if !trunc && w <= 1<<53-1 && p >= -22 && p <= 22 {
		f := float64(w)
		if p >= 0 {
			f *= PowerOfTen[p]
		} else {
			f /= PowerOfTen[-p]
		}
		if neg {
			f = -f
		}
		return j, Number{Kind: NumFloat64, F64: f}, nil
	}
	f0, ok := computeFloat64(p, w)
	if !ok {
		return j, Number{}, sjerr.At(sjerr.CodeNumber, int64(i))
	}
	if trunc {
		// The true mantissa lies in (w, w+1). If both endpoints round to
		// the same float, no extra digits are needed.
		f1, ok1 := computeFloat64(p, w+1)
		if !ok1 || math.Float64bits(f1) != math.Float64bits(f0) {
			// Zero-copy string view over the token bytes avoids a heap
			// allocation per slow float. Invariant: b[i:end] is only read
			// during the ParseFloat call and is never mutated concurrently.
			token := b[i:j]
			f, _ := strconv.ParseFloat(unsafe.String(unsafe.SliceData(token), len(token)), 64)
			if math.IsInf(f, 0) {
				return j, Number{}, sjerr.At(sjerr.CodeNumber, int64(i))
			}
			return j, Number{Kind: NumFloat64, F64: f}, nil
		}
	}
	bits := math.Float64bits(f0)
	if neg {
		bits |= 1 << 63
	}
	return j, Number{Kind: NumFloat64, F64: math.Float64frombits(bits)}, nil
}
