package decode

// SWAR helpers shared by the direct and indexed decoders.

import (
	"bytes"
	"encoding/binary"
	"math"
	"math/bits"

	"github.com/sleepingeight/sj/internal/number"
	"github.com/sleepingeight/sj/internal/scan"
)

const swarHighs = 0x8080808080808080

// lowByteMask[k] keeps the low k bytes of a 64-bit word.
var lowByteMask = [9]uint64{
	0x0000000000000000,
	0x00000000000000ff,
	0x000000000000ffff,
	0x0000000000ffffff,
	0x00000000ffffffff,
	0x000000ffffffffff,
	0x0000ffffffffffff,
	0x00ffffffffffffff,
	0xffffffffffffffff,
}

// digits8Values converts eight digit byte lanes to their decimal value. Each
// lane holds a value from 0 to 9, and the first digit is in the low byte.
func digits8Values(y uint64) uint64 {
	a := y & 0x00ff00ff00ff00ff
	c := (y >> 8) & 0x00ff00ff00ff00ff
	pairs := a*10 + c
	t := pairs*100 + (pairs >> 16)
	return (t&0xffff)*10000 + ((t >> 32) & 0xffff)
}

// hasBackslashAt reports whether the length byte body at b[start:start+ln]
// contains a backslash. b may be padded past start+ln.
func hasBackslashAt(b []byte, start, ln int) bool {
	if ln <= 0 {
		return false
	}
	if ln <= 8 {
		if start+8 <= len(b) {
			w := binary.LittleEndian.Uint64(b[start : start+8])
			return scan.EqMaskBytes(w&lowByteMask[ln], '\\') != 0
		}
		for i := range ln {
			if b[start+i] == '\\' {
				return true
			}
		}
		return false
	}
	if ln > 16 {
		return bytes.IndexByte(b[start:start+ln], '\\') >= 0
	}
	i := start
	end := start + ln
	for i+8 <= end {
		w := binary.LittleEndian.Uint64(b[i : i+8])
		if scan.EqMaskBytes(w, '\\') != 0 {
			return true
		}
		i += 8
	}
	for i < end {
		if b[i] == '\\' {
			return true
		}
		i++
	}
	return false
}

// smallDigitCount returns the decimal digit count of v for v in [1, 1e8).
func smallDigitCount(v uint64) int {
	switch {
	case v < 1e4:
		if v < 100 {
			if v < 10 {
				return 1
			}
			return 2
		}
		if v < 1000 {
			return 3
		}
		return 4
	case v < 1e6:
		if v < 1e5 {
			return 5
		}
		return 6
	case v < 1e7:
		return 7
	}
	return 8
}

// parseFloatFast runs the ordered fast-path cascade for a number token at
// b[start:n]. The cascade tries the common [-]d{1,3}.d{1,24} decimal shape
// first, then the compact three-by-two shape, then the general end-position
// parser. It reports ok=false when no fast decoder accepts the token. The
// caller then runs the full grammar scanner for exact rounding and errors.
// The cascade lives in one function, so the common decimal path costs
// exactly one call.
func parseFloatFast(b []byte, start, n int) (float64, int, bool) {
	{
		if start < 0 || start >= n {
			goto other
		}
		j := start
		neg := uint64((uint32(b[j])^45)-1) >> 31
		j += int(neg)
		if j+8 > len(b) {
			goto other
		}
		w0 := binary.LittleEndian.Uint64(b[j : j+8])
		if scan.EqMaskBytes(w0&lowByteMask[4], '.') == 0 {
			goto other
		}
		non := number.MarkNonDigits(w0)
		if non == 0 {
			goto other
		}
		cnt0 := bits.TrailingZeros64(non) >> 3
		if cnt0 == 0 || cnt0 > 3 {
			goto other
		}
		if w0&0xff == '0' && cnt0 != 1 {
			goto other
		}
		if j+cnt0 >= n || b[j+cnt0] != '.' {
			goto other
		}
		fp := j + cnt0 + 1
		if fp >= n || fp+8 > len(b) {
			goto other
		}
		w := number.Digits8SWAR(w0 << (64 - 8*uint(cnt0)))
		// sig counts only the significant digits that are folded into w. The
		// leading zeros of "0.0001..." must not consume the 19-digit budget. If
		// they do, fractions with many leading zeros, like
		// "0.0011574074074074073", miss this path and use the general parser.
		sig := cnt0
		if w == 0 {
			sig = 0
		}
		frac := 0
		end := fp
		for word := range 3 {
			if word > 0 && end >= n {
				break
			}
			if end+8 > len(b) {
				if word == 0 {
					goto other
				}
				break
			}
			chunk := binary.LittleEndian.Uint64(b[end : end+8])
			cnt := 8
			if wnon := number.MarkNonDigits(chunk); wnon != 0 {
				cnt = bits.TrailingZeros64(wnon) >> 3
			}
			if cnt == 0 {
				break
			}
			dv := number.Digits8SWAR(chunk << (64 - 8*uint(cnt)))
			if w == 0 {
				if dv != 0 {
					sig = smallDigitCount(dv)
				}
				w = dv
			} else {
				if sig+cnt > 19 {
					goto other
				}
				w = w*number.Pow10Uint64[cnt] + dv
				sig += cnt
			}
			frac += cnt
			end += cnt
			if cnt < 8 {
				break
			}
		}
		if frac == 0 {
			goto other
		}
		if end > n || (end < n && !number.NumberTerminators[b[end]]) {
			goto other
		}
		var f float64
		if w <= 1<<53-1 && frac <= 22 {
			f = float64(w) / number.PowerOfTen[frac]
		} else {
			var ok bool
			f, ok = number.ComputeFloat64(-int64(frac), w)
			if !ok {
				goto other
			}
		}
		return math.Float64frombits(math.Float64bits(f) | neg<<63), end, true
	}
other:
	{
		j := start
		neg := false
		if b[j] == '-' {
			neg = true
			j++
		}
		if j >= n {
			goto general
		}
		d := b[j] - '0'
		if d > 9 {
			goto general
		}
		j++
		if d == 0 && j < n && b[j] != '.' {
			goto general
		}
		w := uint64(d)
		if j < n && b[j] != '.' {
			d = b[j] - '0'
			if d > 9 {
				goto general
			}
			w = w*10 + uint64(d)
			j++
			if j < n && b[j] != '.' {
				d = b[j] - '0'
				if d > 9 {
					goto general
				}
				w = w*10 + uint64(d)
				j++
			}
		}
		if j >= n || b[j] != '.' {
			goto general
		}
		j++
		if j >= n {
			goto general
		}
		d = b[j] - '0'
		if d > 9 {
			goto general
		}
		w = w*10 + uint64(d)
		j++
		frac := 1
		if j < n {
			d = b[j] - '0'
			if d <= 9 {
				w = w*10 + uint64(d)
				j++
				frac = 2
			}
		}
		if j < n && !number.NumberTerminators[b[j]] {
			goto general
		}
		var f float64
		if frac == 1 {
			f = float64(w) / 10
		} else {
			f = float64(w) / 100
		}
		if neg {
			f = -f
		}
		return f, j, true
	}
general:
	return parseFloat64EndFast(b, start, n)
}

// parseFloatVal is parseFloatFast for callers that only need the value.
func parseFloatVal(b []byte, start, n int) (float64, bool) {
	f, _, ok := parseFloatFast(b, start, n)
	return f, ok
}
