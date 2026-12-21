package number

import (
	"math"
	"math/bits"
)

// computeFloat64 converts the unsigned integer w times 10^power to the
// nearest binary64 value using Eisel-Lemire conversion. The result is
// non-negative, and the caller applies the sign. It reports ok=false when the
// value overflows to infinity. A zero result with ok=true can come from
// underflow as well as from w == 0 or power below the table range.
func computeFloat64(power int64, w uint64) (f float64, ok bool) {
	if w == 0 {
		return 0, true
	}
	if power < SmallestPowerOfTen {
		return 0, true
	}
	if power > LargestPowerOfTen {
		return 0, false
	}

	// The exponent is 1024 + 63 + power + floor(log(5**power)/log(2)).
	// For power in (-400, 350), the shift below equals floor(log(5**power)/log(2))
	// plus power.
	exponent := (((152170 + 65536) * power) >> 16) + 1024 + 63

	// Move the most significant bit of w to bit 63.
	lz := bits.LeadingZeros64(w)
	w <<= uint(lz)

	// The table stores truncated 128-bit powers of five with the most
	// significant bit set. The top 64 bits of the first product are the
	// leading approximation to w * 5^power.
	index := 2 * uint32(power-SmallestPowerOfTen)
	high, low := bits.Mul64(w, PowerOfFive128[index])

	// If the low 9 bits of the high word are all ones, the top 55 bits are
	// not guaranteed exact and the next table word refines the product.
	if high&0x1FF == 0x1FF {
		secondHigh, _ := bits.Mul64(w, PowerOfFive128[index+1])
		low += secondHigh
		if secondHigh > low {
			high++
		}
	}
	lower := low
	upper := high

	// Shift the leading 1 into bit 53 so mantissa holds 54 bits.
	upperbit := upper >> 63
	mantissa := upper >> (upperbit + 9)
	lz += int(1 ^ upperbit)

	realExponent := exponent - int64(lz)
	if realExponent <= 0 {
		// Subnormal or zero.
		if -realExponent+1 >= 64 {
			return 0, true
		}
		mantissa >>= uint(-realExponent + 1)
		mantissa += mantissa & 1
		mantissa >>= 1
		// Rounding a value just under the minimum normal can carry it to
		// the smallest normal.
		realExponent = 0
		if mantissa >= 1<<52 {
			realExponent = 1
		}
		resultBits := (uint64(realExponent) << 52) | (mantissa &^ (1 << 52))
		return math.Float64frombits(resultBits), true
	}

	// Break ties to even for the narrow power range where the value can sit
	// exactly halfway between two floats.
	if lower <= 1 && power >= -4 && power <= 23 && mantissa&3 == 1 {
		if mantissa<<(upperbit+9) == upper {
			mantissa &^= 1
		}
	}

	mantissa += mantissa & 1
	mantissa >>= 1
	if mantissa >= 1<<53 {
		mantissa = 1 << 52
		realExponent++
	}
	mantissa &^= 1 << 52
	if realExponent > 2046 {
		return 0, false
	}
	resultBits := (uint64(realExponent) << 52) | mantissa
	return math.Float64frombits(resultBits), true
}

var powerOfTenFloat32 = [...]float32{
	1e0, 1e1, 1e2, 1e3, 1e4, 1e5, 1e6, 1e7, 1e8, 1e9, 1e10,
}

// computeFloat32 converts the unsigned integer w times 10^power to the
// nearest non-negative binary32 value using Eisel-Lemire conversion. It
// reports ok=false when the value overflows to infinity. A zero result with
// ok=true can come from underflow as well as from w == 0 or a power below the
// table range.
func computeFloat32(power int64, w uint64) (float32, bool) {
	if w == 0 {
		return 0, true
	}
	if power < -65 {
		return 0, true
	}
	if power > 38 {
		return 0, false
	}
	if power >= -10 && power <= 10 && w <= 16777215 {
		f := float32(w)
		if power < 0 {
			f /= powerOfTenFloat32[-power]
		} else {
			f *= powerOfTenFloat32[power]
		}
		return f, true
	}
	exponent := (((152170 + 65536) * power) >> 16) + 128 + 63
	lz := bits.LeadingZeros64(w)
	w <<= uint(lz)
	index := 2 * uint32(power-SmallestPowerOfTen)
	high, low := bits.Mul64(w, PowerOfFive128[index])
	if high&0x3FFFFFFFFF == 0x3FFFFFFFFF {
		secondHigh, _ := bits.Mul64(w, PowerOfFive128[index+1])
		low += secondHigh
		if secondHigh > low {
			high++
		}
	}
	lower := low
	upper := high
	upperbit := upper >> 63
	mantissa := upper >> (upperbit + 38)
	lz += int(1 ^ upperbit)
	realExponent := exponent - int64(lz)
	if realExponent <= 0 {
		if -realExponent+1 >= 64 {
			return 0, true
		}
		mantissa >>= uint(-realExponent + 1)
		mantissa += mantissa & 1
		mantissa >>= 1
		realExponent = 0
		if mantissa >= 1<<23 {
			realExponent = 1
		}
		bits32 := (uint32(realExponent) << 23) | uint32(mantissa&^(1<<23))
		return math.Float32frombits(bits32), true
	}
	if lower <= 1 && power >= -17 && power <= 10 && mantissa&3 == 1 {
		if mantissa<<(upperbit+38) == upper {
			mantissa &^= 1
		}
	}
	mantissa += mantissa & 1
	mantissa >>= 1
	if mantissa >= 1<<24 {
		mantissa = 1 << 23
		realExponent++
	}
	mantissa &^= 1 << 23
	if realExponent > 254 {
		return 0, false
	}
	bits32 := (uint32(realExponent) << 23) | uint32(mantissa)
	return math.Float32frombits(bits32), true
}
