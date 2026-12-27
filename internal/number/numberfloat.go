package number

// This file formats binary64 and binary32 values with the shortest decimal
// digits in encoding/json's ES6 layout. The layout uses fixed notation for
// magnitudes in [1e-6, 1e21) and exponent notation otherwise. In exponent
// notation, a negative exponent below ten in magnitude has one digit. A
// non-negative exponent below ten has two digits.

import (
	"math"
	"math/bits"
	"slices"
	"unsafe"
)

// GrowBytes grows dst to make room for n more bytes. The compiler does not
// inline this function, so the float writers do not inline the code that grows
// the slice.
//
//go:noinline
func GrowBytes(dst []byte, n int) []byte {
	return slices.Grow(dst, n)
}

// pmHiLo holds the high and low words of one power-of-ten table entry. The
// unrounded scaling below follows Go's internal/strconv uscale algorithm. The
// algorithm has a BSD license and Copyright 2026 The Go Authors.
type pmHiLo struct {
	hi uint64
	lo uint64
}

type unrounded uint64

func (u unrounded) floor() uint64         { return uint64(u >> 2) }
func (u unrounded) round() uint64         { return uint64((u + 1 + (u>>2)&1) >> 2) }
func (u unrounded) ceil() uint64          { return uint64((u + 3) >> 2) }
func (u unrounded) nudge(d int) unrounded { return u + unrounded(d) }

func boolToU64(b bool) uint64 {
	if b {
		return 1
	}
	return 0
}

// BoolToInt returns 1 when b is true and 0 otherwise.
func BoolToInt(b bool) int {
	if b {
		return 1
	}
	return 0
}

func log10Pow2(x int) int {
	return (x * 78913) >> 18
}

func log2Pow10(x int) int {
	return (x * 108853) >> 15
}

func skewed(e int) int {
	return (e*631305 - 261663) >> 21
}

type scaler struct {
	pmHi uint64
	pmLo uint64
	s    int
}

func prescale(pre *scaler, e, p, lp int) {
	pre.pmHi = pow10Tab[p-pow10Min].hi
	pre.pmLo = pow10Tab[p-pow10Min].lo
	pre.s = -(e + lp + 3)
}

func uscale(x uint64, c *scaler) unrounded {
	hi, mid := bits.Mul64(x, c.pmHi)
	s := c.s & 63
	if hi>>s<<s != hi {
		return unrounded(hi>>s | 1)
	}
	mid2, _ := bits.Mul64(x, c.pmLo)
	hi -= boolToU64(mid < mid2)
	return unrounded(hi>>s | boolToU64(mid-mid2 > 1))
}

const (
	float32MantBits = 23
	float32MinExp   = -189
)

func shortFloat32Digits(m uint64, e int) (d uint64, p int) {
	const mantBits = float32MantBits
	const minExp = float32MinExp
	var min, max uint64
	var odd int
	z := 63 - mantBits
	switch {
	case m == 1<<63 && e > minExp:
		p = -skewed(e + z)
		min = m - 1<<(z-2)
		max = m + 1<<(z-1)
		odd = int(m>>z) & 1
	case e >= minExp:
		p = -log10Pow2(e + z)
		min = m - 1<<(z-1)
		max = m + 1<<(z-1)
		odd = int(m>>z) & 1
	default:
		z += minExp - e
		p = -log10Pow2(e + z)
		min = m - 1<<(z-1)
		max = m + 1<<(z-1)
		odd = int(m>>z) & 1
	}
	var pre scaler
	prescale(&pre, e, p, log2Pow10(p))
	dmin := uscale(min, &pre).nudge(odd).ceil()
	dmax := uscale(max, &pre).nudge(-odd).floor()
	if d = dmax / 10; d*10 >= dmin {
		return d, -(p - 1)
	}
	if d = dmin; d < dmax {
		d = uscale(m, &pre).round()
	}
	return d, -p
}

// WriteThousandthsFastAt writes u / 1000 at base+n. The caller must pass
// u < 1_000_000 and at least 24 bytes of capacity at base+n. Scratch bytes
// after the returned length may be overwritten.
func WriteThousandthsFastAt(base unsafe.Pointer, n int, neg bool, u uint64) int {
	high := uint32(u / 1000)
	frac := uint32(u) - high*1000
	*(*byte)(unsafe.Add(base, n)) = '-'
	pos := n + BoolToInt(neg)
	hi := high / 100
	hr := high - hi*100
	hw := uint32('0'+hi) | uint32(asciiPairsAt(hr))<<8
	hz := BoolToInt(high < 100) + BoolToInt(high < 10)
	PutLittle32(unsafe.Add(base, pos), hw>>(8*uint(hz)))
	pos += 3 - hz
	if frac != 0 {
		fh := frac / 100
		fr := frac - fh*100
		fw := uint32('0'+fh) | uint32(asciiPairsAt(fr))<<8
		l := 3 - BoolToInt(fr%10 == 0) - BoolToInt(fr == 0)
		PutLittle64(unsafe.Add(base, pos), uint64('.')|uint64(fw)<<8)
		pos += 1 + l
	}
	return pos
}

// WriteShortestDigitsAt writes the positive decimal d * 10^p at base+n in
// encoding/json's ES6 layout. The caller must pass d > 0 and at least 32 bytes
// of capacity at base+n. Scratch bytes after the returned length may be
// overwritten.
func WriteShortestDigitsAt(base unsafe.Pointer, n int, neg bool, d uint64, p int) int {
	if p == -3 && d%1000 == 0 && d < 1000000000 {
		// A double or float32 with an integer value below 1e6. Its fixed form has
		// no decimal point or exponent.
		pos := n
		if neg {
			*(*byte)(unsafe.Add(base, pos)) = '-'
			pos++
		}
		return WriteUintDecimalPtr(base, pos, d/1000)
	}
	for d%100 == 0 {
		d /= 100
		p += 2
	}
	if d%10 == 0 {
		d /= 10
		p++
	}
	pos := n
	if neg {
		*(*byte)(unsafe.Add(base, pos)) = '-'
		pos++
	}
	nd := DecimalDigitCount(d)
	dp := nd + p
	exp := dp - 1
	if exp < -6 || exp >= 21 {
		end := WriteUintDecimalPtr(base, pos, d)
		nd = end - pos
		if nd > 1 {
			for i := nd - 1; i >= 1; i-- {
				*(*byte)(unsafe.Add(base, pos+i+1)) = *(*byte)(unsafe.Add(base, pos+i))
			}
			*(*byte)(unsafe.Add(base, pos+1)) = '.'
			pos += nd + 1
		} else {
			pos++
		}
		*(*byte)(unsafe.Add(base, pos)) = 'e'
		pos++
		negative := exp < 0
		if negative {
			*(*byte)(unsafe.Add(base, pos)) = '-'
			exp = -exp
		} else {
			*(*byte)(unsafe.Add(base, pos)) = '+'
		}
		pos++
		switch {
		case exp < 10 && negative:
			*(*byte)(unsafe.Add(base, pos)) = byte('0' + exp)
			pos++
		case exp < 10:
			*(*byte)(unsafe.Add(base, pos)) = '0'
			*(*byte)(unsafe.Add(base, pos+1)) = byte('0' + exp)
			pos += 2
		case exp < 100:
			*(*byte)(unsafe.Add(base, pos)) = byte('0' + exp/10)
			*(*byte)(unsafe.Add(base, pos+1)) = byte('0' + exp%10)
			pos += 2
		default:
			*(*byte)(unsafe.Add(base, pos)) = byte('0' + exp/100)
			*(*byte)(unsafe.Add(base, pos+1)) = byte('0' + (exp/10)%10)
			*(*byte)(unsafe.Add(base, pos+2)) = byte('0' + exp%10)
			pos += 3
		}
		return pos
	}
	if dp <= 0 {
		*(*byte)(unsafe.Add(base, pos)) = '0'
		*(*byte)(unsafe.Add(base, pos+1)) = '.'
		pos += 2
		for i := 0; i < -dp; i++ {
			*(*byte)(unsafe.Add(base, pos)) = '0'
			pos++
		}
		return WriteUintDecimalPtr(base, pos, d)
	}
	if dp >= nd {
		pos = WriteUintDecimalPtr(base, pos, d)
		zeros := dp - nd
		for zeros >= 8 {
			PutLittle64(unsafe.Add(base, pos), zmijASCIIZeros)
			pos += 8
			zeros -= 8
		}
		if zeros > 0 {
			PutLittle64(unsafe.Add(base, pos), zmijASCIIZeros)
			pos += zeros
		}
		return pos
	}
	WriteUintDecimalPtr(base, pos, d)
	for i := nd - 1; i >= dp; i-- {
		*(*byte)(unsafe.Add(base, pos+i+1)) = *(*byte)(unsafe.Add(base, pos+i))
	}
	*(*byte)(unsafe.Add(base, pos+dp)) = '.'
	return pos + nd + 1
}

// DecimalDigitCount returns the number of decimal digits of d >= 1.
func DecimalDigitCount(d uint64) int {
	// log10(2) approximation, corrected with one comparison.
	// floor(log10(2) * bit length) is at most the digit count.
	nd := (bits.Len64(d) * 1233) >> 12
	return nd + 1 - BoolToInt(d < Pow10Table[nd])
}

// Pow10Table holds exact powers of ten from 10^0 through 10^19.
var Pow10Table = [...]uint64{
	1, 10, 100, 1000, 10000, 100000, 1000000, 10000000,
	100000000, 1000000000, 10000000000, 100000000000,
	1000000000000, 10000000000000, 100000000000000,
	1000000000000000, 10000000000000000, 100000000000000000,
	1000000000000000000, 10000000000000000000,
}

// FloatWriteSlack is the minimum spare capacity that the finite float writers
// need.
const FloatWriteSlack = 40

// writeFloat64FiniteAt writes a finite float64 at base+n, where the caller
// provides at least FloatWriteSlack bytes of capacity.
func writeFloat64FiniteAt(base unsafe.Pointer, n int, f float64) int {
	neg := math.Signbit(f)
	a := math.Abs(f)
	if a >= 0.001 && a < 1e8 {
		scaled := a * 1000
		r := math.Round(scaled)
		if math.Abs(scaled-r) < 1e-3 && float64(r)/1000 == a {
			if r < 1000000 {
				return WriteThousandthsFastAt(base, n, neg, uint64(r))
			}
			return WriteShortestDigitsAt(base, n, neg, uint64(r), -3)
		}
	}
	return WriteZmijFloat64(base, n, f)
}

// appendFloat64Finite formats a finite float64 value.
func appendFloat64Finite(dst []byte, f float64) []byte {
	n := len(dst)
	if cap(dst)-n < FloatWriteSlack {
		dst = GrowBytes(dst, FloatWriteSlack)
	}
	return dst[:writeFloat64FiniteAt(unsafe.Pointer(unsafe.SliceData(dst)), n, f)]
}

// AppendFloat64Decimal appends the same bytes as encoding/json's float64
// encoder. It writes null for NaN and Inf. Reserve at least FloatWriteSlack
// spare bytes to avoid allocation. Scratch bytes after the returned length may
// be overwritten.
func AppendFloat64Decimal(dst []byte, f float64) []byte {
	if math.Float64bits(f)&0x7ff0000000000000 == 0x7ff0000000000000 {
		return append(dst, "null"...)
	}
	return appendFloat64Finite(dst, f)
}

// WriteFloat32SlowFiniteAt writes a finite float32 with the shortest float32
// round-trip digits. The caller provides FloatWriteSlack bytes.
func WriteFloat32SlowFiniteAt(base unsafe.Pointer, n int, f float32) int {
	b := uint64(math.Float32bits(f))
	neg := b>>31 != 0
	exp := int(b>>23) & 0xff
	mant := b & (1<<23 - 1)
	if exp == 0 {
		exp++
	} else {
		mant |= 1 << 23
	}
	exp += -127
	if mant == 0 {
		if neg {
			*(*byte)(unsafe.Add(base, n)) = '-'
			*(*byte)(unsafe.Add(base, n+1)) = '0'
			return n + 2
		}
		*(*byte)(unsafe.Add(base, n)) = '0'
		return n + 1
	}
	s := 64 - bits.Len64(mant)
	m := mant << s
	e := exp - s
	d, p := shortFloat32Digits(m, e-23)
	return WriteShortestDigitsAt(base, n, neg, d, p)
}

// AppendFloat32Decimal appends the same bytes as encoding/json's float32
// encoder. It writes null for NaN and Inf. Reserve at least FloatWriteSlack
// spare bytes to avoid allocation. Scratch bytes after the returned length may
// be overwritten.
func AppendFloat32Decimal(dst []byte, f float32) []byte {
	if math.Float32bits(f)&0x7f800000 == 0x7f800000 {
		return append(dst, "null"...)
	}
	n := len(dst)
	if cap(dst)-n < FloatWriteSlack {
		dst = GrowBytes(dst, FloatWriteSlack)
	}
	neg := math.Signbit(float64(f))
	a := math.Abs(float64(f))
	base := unsafe.Pointer(unsafe.SliceData(dst))
	if a == 0 {
		if neg {
			*(*byte)(unsafe.Add(base, n)) = '-'
			*(*byte)(unsafe.Add(base, n+1)) = '0'
			return dst[:n+2]
		}
		*(*byte)(unsafe.Add(base, n)) = '0'
		return dst[:n+1]
	}
	if a >= 0.001 && a < 4096 {
		scaled := a * 1000
		r := math.Round(scaled)
		if math.Abs(scaled-r) < a*2e-4 && float32(float64(r)/1000) == float32(a) {
			if r < 1000000 {
				return dst[:WriteThousandthsFastAt(base, n, neg, uint64(r))]
			}
			return dst[:WriteShortestDigitsAt(base, n, neg, uint64(r), -3)]
		}
	}
	return dst[:WriteFloat32SlowFiniteAt(base, n, f)]
}
