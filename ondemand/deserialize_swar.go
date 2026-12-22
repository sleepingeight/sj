package ondemand

// SWAR helpers shared by the direct and On-Demand deserializers.

import (
	"bytes"
	"encoding/binary"

	"github.com/sleepingeight/sj/internal/number"
	"github.com/sleepingeight/sj/internal/stage1"
)

const swarHighs = 0x8080808080808080

// numberTerminators marks bytes that may follow a number token.
var numberTerminators = number.NumberTerminators

// eqMaskBytes returns 0x80 in each byte lane equal to c.
func eqMaskBytes(word uint64, c byte) uint64 { return stage1.EqMaskBytes(word, c) }

// ctrlMaskBytes returns 0x80 in each byte lane below 0x20.
func ctrlMaskBytes(word uint64) uint64 { return stage1.CtrlMaskBytes(word) }

// markNonDigits sets the high bit in each non-digit lane.
func markNonDigits(word uint64) uint64 { return number.MarkNonDigits(word) }

// digits8SWAR converts up to eight packed ASCII digits.
func digits8SWAR(v uint64) uint64 { return number.Digits8SWAR(v) }

// scanNumber validates a JSON number token and returns its end.
func scanNumber(b []byte, i, n int) (int, error) { return number.ScanNumber(b, i, n) }

var pow10uint64 = number.Pow10Uint64

var powerOfTen = number.PowerOfTen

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

// digits8Values converts eight digit byte lanes (values 0..9, first digit in
// the low byte) to their decimal value.
func digits8Values(y uint64) uint64 {
	a := y & 0x00ff00ff00ff00ff
	c := (y >> 8) & 0x00ff00ff00ff00ff
	pairs := a*10 + c
	t := pairs*100 + (pairs >> 16)
	return (t&0xffff)*10000 + ((t >> 32) & 0xffff)
}

// parseDigitsWord8 parses the leading ASCII digits of the 8-byte word at
// b[j:j+8]. It returns the value, the index just past the digit run, and the
// number of leading digits (0..8). ok is false when a high-bit byte prevents
// the word classification; the caller then uses the scalar loop.

// parseDigitsEndFast parses a contiguous ASCII digit run starting at j. It
// accepts at most 19 digits; longer runs return fits false.

// hasBackslashAt reports whether the length byte body at b[start:start+ln]
// contains a backslash. b may be padded past start+ln.
func hasBackslashAt(b []byte, start, ln int) bool {
	if ln <= 0 {
		return false
	}
	if ln <= 8 {
		if start+8 <= len(b) {
			w := binary.LittleEndian.Uint64(b[start : start+8])
			return eqMaskBytes(w&lowByteMask[ln], '\\') != 0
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
		if eqMaskBytes(w, '\\') != 0 {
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

// parseFloatDecimal parses the common [-]digits.digits decimal form with a
// small exact significand (w <= 2^53-1, at most 22 fraction digits). Other
// number shapes return false so the general float parser supplies exact
// rounding and errors.

// parseFloat3x2 parses the compact decimal shape with one to three integer
// digits, a dot, and one or two fraction digits. It is small enough to inline
// in the deserialization loops; other shapes return false for the general
// parser.
func parseFloat3x2(b []byte, start, n int) (float64, int, bool) {
	j := start
	neg := false
	if b[j] == '-' {
		neg = true
		j++
	}
	if j >= n {
		return 0, 0, false
	}
	d := b[j] - '0'
	if d > 9 {
		return 0, 0, false
	}
	j++
	if d == 0 && j < n && b[j] != '.' {
		return 0, 0, false
	}
	w := uint64(d)
	if j < n && b[j] != '.' {
		d = b[j] - '0'
		if d > 9 {
			return 0, 0, false
		}
		w = w*10 + uint64(d)
		j++
		if j < n && b[j] != '.' {
			d = b[j] - '0'
			if d > 9 {
				return 0, 0, false
			}
			w = w*10 + uint64(d)
			j++
		}
	}
	if j >= n || b[j] != '.' {
		return 0, 0, false
	}
	j++
	if j >= n {
		return 0, 0, false
	}
	d = b[j] - '0'
	if d > 9 {
		return 0, 0, false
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
	if j < n && !numberTerminators[b[j]] {
		return 0, 0, false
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

// parseFloatWordSmall parses the compact decimal shape with one to three
// integer digits, a dot, and one or two fraction digits from an 8-byte
// little-endian word that starts at the optional sign. The caller must
// guarantee the word contains the token and at least one following byte.
func parseFloatWordSmall(w uint64) (float64, int, bool) {
	neg := false
	consumed := 0
	if byte(w) == '-' {
		neg = true
		w >>= 8
		consumed++
	}
	d := byte(w) - '0'
	if d > 9 {
		return 0, 0, false
	}
	w >>= 8
	consumed++
	iv := uint64(d)
	if byte(w) != '.' {
		if d == 0 {
			return 0, 0, false
		}
		d = byte(w) - '0'
		if d > 9 {
			return 0, 0, false
		}
		iv = iv*10 + uint64(d)
		w >>= 8
		consumed++
		if byte(w) != '.' {
			d = byte(w) - '0'
			if d > 9 {
				return 0, 0, false
			}
			iv = iv*10 + uint64(d)
			w >>= 8
			consumed++
			if byte(w) != '.' {
				return 0, 0, false
			}
		}
	}
	w >>= 8
	consumed++
	d = byte(w) - '0'
	if d > 9 {
		return 0, 0, false
	}
	iv = iv*10 + uint64(d)
	w >>= 8
	consumed++
	frac := 1
	if c := byte(w); c >= '0' && c <= '9' {
		iv = iv*10 + uint64(c-'0')
		w >>= 8
		consumed++
		frac = 2
	}
	if !numberTerminators[byte(w)] {
		return 0, 0, false
	}
	var f float64
	if frac == 1 {
		f = float64(iv) / 10
	} else {
		f = float64(iv) / 100
	}
	if neg {
		f = -f
	}
	return f, consumed, true
}
