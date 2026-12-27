package number

// This file writes the shortest binary64 digits with Victor Zverovich's Zmij
// algorithm in encoding/json's ES6 layout. See LICENSE in this directory.

import (
	"math"
	"math/bits"
	"unsafe"
)

// asciiPairs holds the two ASCII digits of v < 100 in memory order at index v.
// A value below ten has a zero first digit ('0').
var asciiPairs = [100]uint16{
	0x3030, 0x3130, 0x3230, 0x3330, 0x3430, 0x3530, 0x3630, 0x3730, 0x3830, 0x3930,
	0x3031, 0x3131, 0x3231, 0x3331, 0x3431, 0x3531, 0x3631, 0x3731, 0x3831, 0x3931,
	0x3032, 0x3132, 0x3232, 0x3332, 0x3432, 0x3532, 0x3632, 0x3732, 0x3832, 0x3932,
	0x3033, 0x3133, 0x3233, 0x3333, 0x3433, 0x3533, 0x3633, 0x3733, 0x3833, 0x3933,
	0x3034, 0x3134, 0x3234, 0x3334, 0x3434, 0x3534, 0x3634, 0x3734, 0x3834, 0x3934,
	0x3035, 0x3135, 0x3235, 0x3335, 0x3435, 0x3535, 0x3635, 0x3735, 0x3835, 0x3935,
	0x3036, 0x3136, 0x3236, 0x3336, 0x3436, 0x3536, 0x3636, 0x3736, 0x3836, 0x3936,
	0x3037, 0x3137, 0x3237, 0x3337, 0x3437, 0x3537, 0x3637, 0x3737, 0x3837, 0x3937,
	0x3038, 0x3138, 0x3238, 0x3338, 0x3438, 0x3538, 0x3638, 0x3738, 0x3838, 0x3938,
	0x3039, 0x3139, 0x3239, 0x3339, 0x3439, 0x3539, 0x3639, 0x3739, 0x3839, 0x3939,
}

type uint128 struct {
	hi uint64
	lo uint64
}

const (
	zmijNumSigBits = 52
	zmijExpOffset  = 1023 + zmijNumSigBits
	zmijImplicit   = uint64(1) << zmijNumSigBits
	zmijExtraShift = 9
	zmijPow10MinK  = -293
	zmijASCIIZeros = 0x3030303030303030
)

func umul128Hi(x, y uint64) uint64 {
	hi, _ := bits.Mul64(x, y)
	return hi
}

func umul128AddHi(x, y, c uint64) uint64 {
	hi, lo := bits.Mul64(x, y)
	return hi + boolToU64(lo+c < lo)
}

func umul192Hi128(xHi, xLo, y uint64) uint128 {
	pHi, pLo := bits.Mul64(xHi, y)
	lo := pLo + umul128Hi(xLo, y)
	return uint128{pHi + boolToU64(lo < pLo), lo}
}

func zmijComputeDecExp(binExp int, regular bool) int {
	v := binExp * 315653
	if !regular {
		v -= 131072
	}
	return v >> 20
}

func zmijComputeExpShift(binExp, decExp int) int {
	pow10BinExp := (-decExp * 217707) >> 16
	return binExp + pow10BinExp + 1
}

func zmijPow10At(i int) uint128 {
	return *(*uint128)(unsafe.Add(unsafe.Pointer(&zmijPow10[0]), uintptr(i)*16))
}

func zmijPow10SmallAt(i int) uint64 {
	return *(*uint64)(unsafe.Add(unsafe.Pointer(&zmijPow10Small[0]), uintptr(i)*8))
}

func asciiPairsAt(v uint32) uint16 {
	return *(*uint16)(unsafe.Add(unsafe.Pointer(&asciiPairs[0]), uintptr(v)*2))
}

// digits8ASCII returns the eight zero-padded ASCII digits of x < 10^8. The
// first digit is in the least significant byte.
func digits8ASCII(x uint32) uint64 {
	h := uint32((uint64(x) * 109951163) >> 40)
	l := x - h*10000
	return uint64(FourDigitsAt(h)) | uint64(FourDigitsAt(l))<<32
}

// WriteZmijFloat64 formats a finite or zero float64 with Zmij digits in
// encoding/json's ES6 layout. The caller must provide 40 bytes of writable
// capacity at base+n.
func WriteZmijFloat64(base unsafe.Pointer, n int, f float64) int {
	b := math.Float64bits(f)
	neg := b>>63 != 0
	binSig := b & (zmijImplicit - 1)
	rawExp := int((b >> zmijNumSigBits) & 0x7ff)
	var sig uint64
	var decExp int
	var lastDigit int
	var hasLastDigit bool
	if rawExp == 0 || binSig == 0 {
		goto rare
	}

	// Common path for a normal value: a normal significand with an implicit top
	// bit.
	{
		inSig := binSig | zmijImplicit
		binExp := rawExp - zmijExpOffset
		decExp = zmijComputeDecExp(binExp, true)
		shift := zmijComputeExpShift(binExp, decExp+1) + zmijExtraShift
		pow10 := zmijPow10At(-decExp - 1 - zmijPow10MinK)
		p := umul192Hi128(pow10.hi, pow10.lo, inSig<<(uint(shift)&63))
		integral := p.hi >> zmijExtraShift
		fractional := p.hi<<(64-zmijExtraShift) | p.lo>>zmijExtraShift
		even := 1 - (inSig & 1)
		halfUlp := (pow10.hi >> (uint(zmijExtraShift+1-shift) & 63)) + even
		roundUp := fractional+halfUlp < fractional
		roundDown := halfUlp > fractional
		ru := boolToU64(roundUp)
		rd := boolToU64(roundDown)
		integral += ru
		cell := int(p.hi>>(zmijExtraShift-4)) & 15
		digit := int((fractional + zmijDigitOffsets[cell]) >> 60)
		has := 1 - int(ru|rd)
		hasLastDigit = has != 0
		sig = integral
		lastDigit = digit & -has
	}

layout:
	{
		hasExtraDigit := sig >= 1000000000000000
		extraMask := -boolToU64(hasExtraDigit)
		sig16 := (sig & extraMask) | ((sig*10 + uint64(lastDigit)) & ^extraMask)
		digit17 := byte('0')
		if hasExtraDigit {
			digit17 = byte('0' + lastDigit)
		}
		leadExp := decExp + 15 + BoolToInt(hasExtraDigit)

		// to_digits16: split into 8-digit halves and look up each four-digit group.
		// Each half gives eight ASCII digits.
		ph := uint32(sig16 / 100000000)
		pl := uint32(sig16 - uint64(ph)*100000000)
		hi := digits8ASCII(ph)
		lo := digits8ASCII(pl)
		// The low half is almost never all zeros, so the code selects the common
		// branch without an unpredictable test.
		lx := lo ^ zmijASCIIZeros
		hx := hi ^ zmijASCIIZeros
		lowMask := -int(boolToU64(lx != 0))
		trimmed := ((16 - int(bits.LeadingZeros64(lx)>>3)) & lowMask) |
			((8 - int(bits.LeadingZeros64(hx)>>3)) &^ lowMask)
		allDigits := -BoolToInt(hasLastDigit)
		numDigits := (trimmed & ^allDigits) | ((16 + BoolToInt(hasExtraDigit)) & allDigits)

		*(*byte)(unsafe.Add(base, n)) = '-'
		start := n + BoolToInt(neg)
		extra := uint64(digit17)
		dp := leadExp + 1
		exp := leadExp
		if exp < -6 || exp >= 21 {
			// d[.igits]e±digits
			PutLittle64(unsafe.Add(base, start+1), hi)
			PutLittle64(unsafe.Add(base, start+9), lo)
			*(*byte)(unsafe.Add(base, start)) = byte(hi)
			*(*byte)(unsafe.Add(base, start+17)) = digit17
			expPos := start + 1
			if numDigits > 1 {
				*(*byte)(unsafe.Add(base, start+1)) = '.'
				expPos = start + numDigits + 1
			}
			negExp := uint64(exp) >> 63
			signCh := byte('+') + byte(negExp)*2
			mask := -int(negExp)
			k := (exp ^ mask) - mask
			hundreds := (k * 5243) >> 19
			pair := uint64(asciiPairsAt(uint32(k - hundreds*100)))
			ndigits := 3
			if k < 100 {
				ndigits = 2
			}
			if negExp != 0 && k < 10 {
				ndigits = 1
			}
			drop := uint(3-ndigits) * 8
			digits := (uint64('0'+uint32(hundreds)) | pair<<8) >> drop
			word := uint64('e') | uint64(signCh)<<8 | digits<<16
			PutLittle64(unsafe.Add(base, expPos), word)
			expPos += 2 + ndigits
			return expPos
		}
		if dp <= 0 {
			// 0.[000]digits: write the fixed "0.000000" prefix. Then write the
			// digits at their offset. This step avoids a loop of variable length.
			PutLittle64(unsafe.Add(base, start), 0x3030303030302e30) // "0.000000"
			p := start + 2 - dp
			PutLittle64(unsafe.Add(base, p), hi)
			PutLittle64(unsafe.Add(base, p+8), lo)
			*(*byte)(unsafe.Add(base, p+16)) = digit17
			return p + numDigits
		}
		if dp >= numDigits {
			PutLittle64(unsafe.Add(base, start), hi)
			PutLittle64(unsafe.Add(base, start+8), lo)
			*(*byte)(unsafe.Add(base, start+16)) = digit17
			p := start + numDigits
			zeros := dp - numDigits
			for zeros >= 8 {
				PutLittle64(unsafe.Add(base, p), zmijASCIIZeros)
				p += 8
				zeros -= 8
			}
			if zeros > 0 {
				PutLittle64(unsafe.Add(base, p), zmijASCIIZeros)
				p += zeros
			}
			return p
		}
		// 1 <= dp < numDigits. Fixed notation needs at most 16 digits after the
		// decimal point. Two unaligned stores cover them.
		PutLittle64(unsafe.Add(base, start), hi)
		PutLittle64(unsafe.Add(base, start+8), lo)
		p := unsafe.Add(base, start+dp+1)
		switch {
		case dp <= 7:
			s := uint(8 * dp)
			PutLittle64(p, hi>>s|lo<<(64-s))
			PutLittle64(unsafe.Add(p, 8), lo>>s|extra<<(64-s))
		case dp == 8:
			PutLittle64(p, lo)
			PutLittle64(unsafe.Add(p, 8), extra)
		case dp <= 15:
			s := uint(8 * (dp - 8))
			PutLittle64(p, lo>>s|extra<<(64-s))
		default:
			PutLittle64(p, extra)
		}
		*(*byte)(unsafe.Add(base, start+dp)) = '.'
		return start + numDigits + 1
	}

rare:
	// to_decimal: normal, subnormal, and power-of-two values share the scaling
	// below. Only the significand and exponent inputs differ.
	inSig := binSig
	inExp := 1
	regular := true
	if rawExp != 0 {
		inSig = binSig | zmijImplicit
		inExp = rawExp
		regular = binSig != 0
	}
	binExp := inExp - zmijExpOffset
	if rawExp == 0 && binSig == 0 {
		if neg {
			*(*byte)(unsafe.Add(base, n)) = '-'
			*(*byte)(unsafe.Add(base, n+1)) = '0'
			return n + 2
		}
		*(*byte)(unsafe.Add(base, n)) = '0'
		return n + 1
	}
	if !regular {
		// An exact power of two: its lower neighbour is closer.
		decExp = zmijComputeDecExp(binExp, false)
		expShift := zmijComputeExpShift(binExp, decExp+1)
		pow10 := zmijPow10At(-decExp - 1 - zmijPow10MinK)
		fracShift := expShift + zmijNumSigBits
		fractional := pow10.hi<<(uint(fracShift)&63) | pow10.lo>>(uint(64-fracShift)&63)
		halfUlp := pow10.hi >> (uint(1-expShift) & 63)
		integral := halfUlp >> (63 - zmijNumSigBits)
		roundUp := halfUlp > ^uint64(0)-fractional
		roundDown := (halfUlp >> 1) > fractional
		ru := boolToU64(roundUp)
		rd := boolToU64(roundDown)
		integral += ru
		digit := int(umul128AddHi(fractional, 10, (uint64(1)<<63)-1))
		lo := int(umul128Hi(fractional-(halfUlp>>1), 10)) + 1
		if digit < lo {
			digit = lo
		}
		has := 1 - int(ru|rd)
		hasLastDigit = has != 0
		sig = integral
		lastDigit = digit & -has
	} else {
		decExp = zmijComputeDecExp(binExp, true)
		shift := zmijComputeExpShift(binExp, decExp+1) + zmijExtraShift
		pow10 := zmijPow10At(-decExp - 1 - zmijPow10MinK)
		p := umul192Hi128(pow10.hi, pow10.lo, inSig<<(uint(shift)&63))
		integral := p.hi >> zmijExtraShift
		fractional := p.hi<<(64-zmijExtraShift) | p.lo>>zmijExtraShift
		even := 1 - (inSig & 1)
		halfUlp := (pow10.hi >> (uint(zmijExtraShift+1-shift) & 63)) + even
		roundUp := fractional+halfUlp < fractional
		roundDown := halfUlp > fractional
		ru := boolToU64(roundUp)
		rd := boolToU64(roundDown)
		integral += ru
		cell := int(p.hi>>(zmijExtraShift-4)) & 15
		digit := int((fractional + zmijDigitOffsets[cell]) >> 60)
		has := 1 - int(ru|rd)
		hasLastDigit = has != 0
		sig = integral
		lastDigit = digit & -has
	}
	if rawExp == 0 {
		// A subnormal: pad the short significand to the 15 digits that the layout
		// below expects.
		numDigits := zmijComputeDecExp(63-bits.LeadingZeros64(sig|1), true) + BoolToInt(sig != 0)
		numDigits += BoolToInt(sig >= zmijPow10SmallAt(numDigits))
		numZeros := 17 - 3 - numDigits
		if numZeros >= 0 {
			s2 := sig*10 + uint64(lastDigit)
			sig = s2 * zmijPow10SmallAt(numZeros)
			decExp -= numZeros + 1
			lastDigit = 0
			hasLastDigit = false
		}
	}

	goto layout
}
