package number

import (
	"math"
	"math/bits"
)

// ComputeFloat64 converts the unsigned integer w times 10^power to the nearest
// binary64 value with Eisel-Lemire conversion. The result is non-negative, and
// the caller applies the sign. It reports ok=false when the value overflows to
// infinity. A zero result with ok=true can come from underflow as well as from
// w == 0 or power below the table range.
func ComputeFloat64(power int64, w uint64) (f float64, ok bool) {
	if w == 0 {
		return 0, true
	}
	if power < SmallestPowerOfTen {
		return 0, true
	}
	if power > LargestPowerOfTen {
		return 0, false
	}

	// The exponent is 1024 + 63 + power + floor(log(5**power)/log(2)). For power
	// in (-400, 350), the shift below equals floor(log(5**power)/log(2)) plus
	// power.
	exponent := (((152170 + 65536) * power) >> 16) + 1024 + 63

	// Move the most significant bit of w to bit 63.
	lz := bits.LeadingZeros64(w)
	w <<= uint(lz)

	// The table stores truncated 128-bit powers of five with the top bit set.
	// The top 64 bits of the first product are the first approximation to
	// w * 5^power.
	index := 2 * uint32(power-SmallestPowerOfTen)
	high, low := bits.Mul64(w, PowerOfFive128[index])

	// If the low 9 bits of the high word are all ones, the top 55 bits are not
	// guaranteed exact. The table word that follows then refines the product.
	if high&0x1FF == 0x1FF {
		secondHigh, _ := bits.Mul64(w, PowerOfFive128[index+1])
		low += secondHigh
		if secondHigh > low {
			high++
		}
	}
	lower := low
	upper := high

	// Shift the top 1 bit into bit 53 so mantissa holds 54 bits.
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
		// A value slightly below the minimum normal can round up to the smallest
		// normal.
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
