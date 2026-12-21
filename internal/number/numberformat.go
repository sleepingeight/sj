package number

import (
	"slices"
	"unsafe"
)

// OneOrTwoDigitsAt returns the packed two-digit word of v < 100 without a
// table bounds check. Callers guarantee the range.
func OneOrTwoDigitsAt(v uint64) uint16 {
	return *(*uint16)(unsafe.Add(unsafe.Pointer(&OneOrTwoDigits[0]), uintptr(v)*2))
}

// FourDigitsAt returns the packed four-digit word of v < 10000 without a
// table bounds check. Callers guarantee the range.
func FourDigitsAt(v uint32) uint32 {
	return *(*uint32)(unsafe.Add(unsafe.Pointer(&FourDigits[0]), uintptr(v)*4))
}

// InThousandthsRange reports whether a finite float64 magnitude is in
// [0.001, 1e8). The exponent interior is checked first so the exact
// boundary comparisons are skipped for nearly every value.
func InThousandthsRange(bits uint64) bool {
	exp := (bits >> 52) & 0x7ff
	if exp-0x3f6 <= 0x418-0x3f6 {
		return true
	}
	if exp != 0x3f5 && exp != 0x419 {
		return false
	}
	mag := bits & 0x7fffffffffffffff
	return mag-0x3f50624dd2f1a9fc < 0x4197d78400000000-0x3f50624dd2f1a9fc
}

// WriteFourDigits writes exactly four padded decimal digits of v < 10000.
func WriteFourDigits(p unsafe.Pointer, v uint32) {
	PutLittle32(p, FourDigitsAt(v))
}

// WriteOneToFourDigits writes one to four digits of v < 10000 and returns
// the number of digits written. Up to three bytes past the result are
// overwritten.
func WriteOneToFourDigits(p unsafe.Pointer, v uint32) int {
	zeros := byte(BoolToInt(v < 10) + BoolToInt(v < 100) + BoolToInt(v < 1000))
	PutLittle32(p, FourDigitsAt(v)>>((uint32(zeros)&3)*8))
	return 4 - int(zeros)
}

// WriteOneOrTwoDigits writes one or two digits of v < 100 and returns the
// number of digits written. One byte past a one-digit result is overwritten.
func WriteOneOrTwoDigits(p unsafe.Pointer, v uint32) int {
	PutLittle16(p, OneOrTwoDigitsAt(uint64(v)))
	if v >= 10 {
		return 2
	}
	return 1
}

// WriteEightDigits writes exactly eight padded digits of v < 10^8.
func WriteEightDigits(p unsafe.Pointer, v uint32) {
	high := uint32((uint64(v) * 109951163) >> 40)
	WriteFourDigits(p, high)
	WriteFourDigits(unsafe.Add(p, 4), v-high*10000)
}

// WriteUintDecimal writes the decimal digits of n at dst[p:] and returns the
// new write position. dst must have room for 24 bytes from p: up to three
// bytes past the last digit may be overwritten.
func WriteUintDecimal(dst []byte, p int, n uint64) int {
	return WriteUintDecimalPtr(unsafe.Pointer(unsafe.SliceData(dst)), p, n)
}

// WriteUintDecimalPtr is WriteUintDecimal into a raw byte buffer.
func WriteUintDecimalPtr(base unsafe.Pointer, p int, n uint64) int {
	if n < 100000000 {
		x := uint32(n)
		if x < 100 {
			return p + WriteOneOrTwoDigits(unsafe.Add(base, p), x)
		}
		if x < 10000 {
			return p + WriteOneToFourDigits(unsafe.Add(base, p), x)
		}
		high := uint32((uint64(x) * 109951163) >> 40)
		k := WriteOneToFourDigits(unsafe.Add(base, p), high)
		WriteFourDigits(unsafe.Add(base, p+k), x-high*10000)
		return p + k + 4
	}
	high := n / 100000000
	low := uint32(n - high*100000000)
	switch {
	case high < 100:
		p += WriteOneOrTwoDigits(unsafe.Add(base, p), uint32(high))
	case high < 100000000:
		x := uint32(high)
		if x < 10000 {
			p += WriteOneToFourDigits(unsafe.Add(base, p), x)
		} else {
			h := uint32((uint64(x) * 109951163) >> 40)
			k := WriteOneToFourDigits(unsafe.Add(base, p), h)
			WriteFourDigits(unsafe.Add(base, p+k), x-h*10000)
			p += k + 4
		}
	default:
		top := high / 100000000
		p += WriteOneToFourDigits(unsafe.Add(base, p), uint32(top))
		WriteEightDigits(unsafe.Add(base, p), uint32(high-top*100000000))
		p += 8
	}
	WriteEightDigits(unsafe.Add(base, p), low)
	return p + 8
}

// AppendUintDecimal appends the base-10 representation of v. For a large
// value, reserve at least 24 spare bytes in dst to avoid allocation. Scratch
// bytes past the returned length may be overwritten.
func AppendUintDecimal(dst []byte, v uint64) []byte {
	n := len(dst)
	if v < 100 {
		if cap(dst)-n < 2 {
			dst = slices.Grow(dst, 2)
		}
		dst = dst[:n+2]
		PutLittle16(
			unsafe.Add(unsafe.Pointer(unsafe.SliceData(dst)), n),
			OneOrTwoDigitsAt(uint64(v)),
		)
		if v < 10 {
			return dst[:n+1]
		}
		return dst
	}
	if cap(dst)-n < 24 {
		dst = slices.Grow(dst, 24)
	}
	dst = dst[:n+24]
	end := WriteUintDecimalPtr(unsafe.Pointer(unsafe.SliceData(dst)), n, v)
	return dst[:end]
}

// AppendIntDecimal appends the base-10 representation of v. For a large
// value, reserve at least 25 spare bytes in dst to avoid allocation. Scratch
// bytes past the returned length may be overwritten.
func AppendIntDecimal(dst []byte, v int64) []byte {
	n := len(dst)
	sign := uint64(v) >> 63
	mask := -sign
	u := (uint64(v) ^ mask) - mask
	if u < 100 {
		if cap(dst)-n < 3 {
			dst = slices.Grow(dst, 3)
		}
		dst = dst[:n+3]
		p := n
		if sign != 0 {
			dst[p] = '-'
			p++
		}
		PutLittle16(
			unsafe.Add(unsafe.Pointer(unsafe.SliceData(dst)), p),
			OneOrTwoDigitsAt(uint64(u)),
		)
		end := p + 1 + BoolToInt(u >= 10)
		return dst[:end]
	}
	if cap(dst)-n < 25 {
		dst = slices.Grow(dst, 25)
	}
	dst = dst[:n+25]
	p := n
	if sign != 0 {
		dst[p] = '-'
		p++
	}
	end := WriteUintDecimalPtr(unsafe.Pointer(unsafe.SliceData(dst)), p, u)
	return dst[:end]
}

// The array writers keep these lookup bases and wide division magics in
// locals across their formatting loops so each 64-bit immediate or table
// address is loaded once rather than rematerialized per element.
var (
	// OneOrTwoDigitsBasePtr points to OneOrTwoDigits for cached table access.
	OneOrTwoDigitsBasePtr = unsafe.Pointer(&OneOrTwoDigits[0])
	// FourDigitsBasePtr points to FourDigits for cached table access.
	FourDigitsBasePtr = unsafe.Pointer(&FourDigits[0])
	// UnsignedCommaBasePtr points to the comma-and-digits table.
	UnsignedCommaBasePtr = unsafe.Pointer(&unsignedCommaTable[0])
)

// OneOrTwoDigitsWord loads the packed one- or two-digit entry for v < 100
// from the table base two.
func OneOrTwoDigitsWord(two unsafe.Pointer, v uint64) uint16 {
	return *(*uint16)(unsafe.Add(two, uintptr(v)*2))
}

// WriteOneToFourDigitsBase writes one to four digits of v < 10000 using the
// table base four and returns the number of digits written. Up to three bytes
// past the result may be overwritten.
func WriteOneToFourDigitsBase(four unsafe.Pointer, p unsafe.Pointer, v uint32) int {
	zeros := uintptr(BoolToInt(v < 10) + BoolToInt(v < 100) + BoolToInt(v < 1000))
	PutLittle32(p, *(*uint32)(unsafe.Add(four, uintptr(v)*4))>>((zeros&3)*8))
	return 4 - int(zeros)
}

// WriteFourDigitsBase writes four padded digits of v < 10000 using the table
// base four. The destination must have room for four bytes.
func WriteFourDigitsBase(four unsafe.Pointer, p unsafe.Pointer, v uint32) {
	PutLittle32(p, *(*uint32)(unsafe.Add(four, uintptr(v)*4)))
}

// WriteOneOrTwoDigitsBase writes one or two digits of v < 100 using the
// table base two and returns the number of digits written. One byte past a
// one-digit result may be overwritten.
func WriteOneOrTwoDigitsBase(two unsafe.Pointer, p unsafe.Pointer, v uint32) int {
	PutLittle16(p, OneOrTwoDigitsWord(two, uint64(v)))
	if v >= 10 {
		return 2
	}
	return 1
}

// WriteEightDigitsBase writes eight padded digits of v < 10^8 using the
// four-digit table base. magic must be 109951163 and tenK must be 10000. The
// destination must have room for eight bytes.
func WriteEightDigitsBase(
	four unsafe.Pointer,
	p unsafe.Pointer,
	v uint32,
	magic uint64,
	tenK uint32,
) {
	high := uint32((uint64(v) * magic) >> 40)
	WriteFourDigitsBase(four, p, high)
	WriteFourDigitsBase(four, unsafe.Add(p, 4), v-high*tenK)
}

// UnsignedCommaWord loads the comma-and-digits entry for v < 100 from the
// table base comma.
func UnsignedCommaWord(comma unsafe.Pointer, v uint64) uint32 {
	return *(*uint32)(unsafe.Add(comma, uintptr(v)*4))
}
