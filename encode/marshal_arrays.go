package encode

import (
	"math"
	"math/bits"
	"unsafe"

	"github.com/sleepingeight/sj/internal/number"
)

const (
	numSplitMagic  = uint64(109951163)
	numDiv1e8Magic = uint64(0xabcc77118461cefd)
	numBillion     = uint64(100000000)
	numTenThousand = uint64(10000)
)

// arrayConsts holds the wide division magics and powers of ten that the
// integer array writers read. A load through a pointer makes the register
// allocator spill and reload each with a single load. This avoids a MOVZ/MOVK
// immediate chain at each branch of the loop that formats the digits.
var arrayConsts = [4]uint64{
	numSplitMagic,
	numDiv1e8Magic,
	numBillion,
	numTenThousand,
}

type signedNumber interface {
	~int | ~int8 | ~int16 | ~int32 | ~int64
}

type unsignedNumber interface {
	~uint | ~uint8 | ~uint16 | ~uint32 | ~uint64 | ~uintptr
}

func writeSignedArrayAt[T signedNumber](base unsafe.Pointer, n int, data []T) int {
	count := len(data)
	if count == 0 {
		*(*byte)(unsafe.Add(base, n)) = '['
		*(*byte)(unsafe.Add(base, n+1)) = ']'
		return n + 2
	}
	p := n
	i := 0
	for ; i+4 <= count; i += 4 {
		vals := data[i : i+4]
		v0, v1, v2, v3 := int64(vals[0]), int64(vals[1]), int64(vals[2]), int64(vals[3])
		s0 := uint64(v0) >> 63
		s1 := uint64(v1) >> 63
		s2 := uint64(v2) >> 63
		s3 := uint64(v3) >> 63
		u0 := (uint64(v0) ^ -s0) + s0
		u1 := (uint64(v1) ^ -s1) + s1
		u2 := (uint64(v2) ^ -s2) + s2
		u3 := (uint64(v3) ^ -s3) + s3
		if u0 >= 100 || u1 >= 100 || u2 >= 100 || u3 >= 100 {
			break
		}
		neg0 := int(s0)
		adv0 := 2 + neg0
		if u0 >= 10 {
			adv0++
		}
		*(*byte)(unsafe.Add(base, p)) = ','
		*(*byte)(unsafe.Add(base, p+1)) = '-'
		number.PutLittle16(unsafe.Add(base, p+1+neg0), number.OneOrTwoDigitsAt(u0))
		p += adv0
		neg1 := int(s1)
		adv1 := 2 + neg1
		if u1 >= 10 {
			adv1++
		}
		*(*byte)(unsafe.Add(base, p)) = ','
		*(*byte)(unsafe.Add(base, p+1)) = '-'
		number.PutLittle16(unsafe.Add(base, p+1+neg1), number.OneOrTwoDigitsAt(u1))
		p += adv1
		neg2 := int(s2)
		adv2 := 2 + neg2
		if u2 >= 10 {
			adv2++
		}
		*(*byte)(unsafe.Add(base, p)) = ','
		*(*byte)(unsafe.Add(base, p+1)) = '-'
		number.PutLittle16(unsafe.Add(base, p+1+neg2), number.OneOrTwoDigitsAt(u2))
		p += adv2
		neg3 := int(s3)
		adv3 := 2 + neg3
		if u3 >= 10 {
			adv3++
		}
		*(*byte)(unsafe.Add(base, p)) = ','
		*(*byte)(unsafe.Add(base, p+1)) = '-'
		number.PutLittle16(unsafe.Add(base, p+1+neg3), number.OneOrTwoDigitsAt(u3))
		p += adv3
	}
	if i < count {
		twoBase := number.OneOrTwoDigitsBasePtr
		for ; i < count; i++ {
			v := int64(data[i])
			sign := uint64(v) >> 63
			mask := -sign
			u := (uint64(v) ^ mask) - mask
			if u >= 100 {
				break
			}
			neg := int(sign)
			adv := 2 + neg
			if u >= 10 {
				adv++
			}
			*(*byte)(unsafe.Add(base, p)) = ','
			*(*byte)(unsafe.Add(base, p+1)) = '-'
			number.PutLittle16(unsafe.Add(base, p+1+neg), number.OneOrTwoDigitsWord(twoBase, u))
			p += adv
		}
		if i < count {
			fourBase := number.FourDigitsBasePtr
			consts := unsafe.Pointer(&arrayConsts[0])
			splitMagic := *(*uint64)(consts)
			divMagic := *(*uint64)(unsafe.Add(consts, 8))
			billion := *(*uint64)(unsafe.Add(consts, 16))
			tenThousand := uint32(*(*uint64)(unsafe.Add(consts, 24)))
			for _, vv := range data[i:] {
				v := int64(vv)
				sign := uint64(v) >> 63
				mask := -sign
				u := (uint64(v) ^ mask) - mask
				*(*byte)(unsafe.Add(base, p)) = ','
				*(*byte)(unsafe.Add(base, p+1)) = '-'
				q := p + 1 + int(sign)
				switch {
				case u < 100:
					number.PutLittle16(unsafe.Add(base, q), number.OneOrTwoDigitsWord(twoBase, u))
					q += 1 + number.BoolToInt(u >= 10)
				case u < 10000:
					q += number.WriteOneToFourDigitsBase(fourBase, unsafe.Add(base, q), uint32(u))
				case u < billion:
					x := uint32(u)
					high := uint32((uint64(x) * splitMagic) >> 40)
					k := number.WriteOneToFourDigitsBase(fourBase, unsafe.Add(base, q), high)
					number.WriteFourDigitsBase(fourBase, unsafe.Add(base, q+k), x-high*10000)
					q += k + 4
				default:
					hiWord, _ := bits.Mul64(u, divMagic)
					high := hiWord >> 26
					low := uint32(u - high*billion)
					switch {
					case high < 100:
						q += number.WriteOneOrTwoDigitsBase(
							twoBase, unsafe.Add(base, q), uint32(high),
						)
					case high < billion:
						x := uint32(high)
						if x < 10000 {
							q += number.WriteOneToFourDigitsBase(
								fourBase, unsafe.Add(base, q), x,
							)
						} else {
							h := uint32((uint64(x) * splitMagic) >> 40)
							k := number.WriteOneToFourDigitsBase(
								fourBase, unsafe.Add(base, q), h,
							)
							number.WriteFourDigitsBase(
								fourBase, unsafe.Add(base, q+k), x-h*10000,
							)
							q += k + 4
						}
					default:
						topWord, _ := bits.Mul64(high, divMagic)
						top := topWord >> 26
						q += number.WriteOneToFourDigitsBase(
							fourBase, unsafe.Add(base, q), uint32(top),
						)
						number.WriteEightDigitsBase(
							fourBase,
							unsafe.Add(base, q),
							uint32(high-top*billion),
							splitMagic,
							tenThousand,
						)
						q += 8
					}
					number.WriteEightDigitsBase(
						fourBase, unsafe.Add(base, q), low, splitMagic, tenThousand,
					)
					q += 8
				}
				p = q
			}
		}
	}
	*(*byte)(unsafe.Add(base, n)) = '['
	*(*byte)(unsafe.Add(base, p)) = ']'
	return p + 1
}

func writeUnsigned16ArrayAt(base unsafe.Pointer, n int, data []uint16) int {
	count := len(data)
	if count == 0 {
		*(*byte)(unsafe.Add(base, n)) = '['
		*(*byte)(unsafe.Add(base, n+1)) = ']'
		return n + 2
	}
	p := n
	i := 0
	commaBase := number.UnsignedCommaBasePtr
	for ; i+4 <= count; i += 4 {
		vals := data[i : i+4]
		u0, u1 := uint64(vals[0]), uint64(vals[1])
		u2, u3 := uint64(vals[2]), uint64(vals[3])
		if u0 >= 100 || u1 >= 100 || u2 >= 100 || u3 >= 100 {
			break
		}
		e0 := number.UnsignedCommaWord(commaBase, u0)
		number.PutLittle32(unsafe.Add(base, p), e0)
		p += int(e0 >> 24)
		e1 := number.UnsignedCommaWord(commaBase, u1)
		number.PutLittle32(unsafe.Add(base, p), e1)
		p += int(e1 >> 24)
		e2 := number.UnsignedCommaWord(commaBase, u2)
		number.PutLittle32(unsafe.Add(base, p), e2)
		p += int(e2 >> 24)
		e3 := number.UnsignedCommaWord(commaBase, u3)
		number.PutLittle32(unsafe.Add(base, p), e3)
		p += int(e3 >> 24)
	}
	if i < count {
		fourBase := number.FourDigitsBasePtr
		consts := unsafe.Pointer(&arrayConsts[0])
		splitMagic := *(*uint64)(consts)
		tenThousand := uint32(*(*uint64)(unsafe.Add(consts, 24)))
		dst := unsafe.Add(base, p)
		for _, vv := range data[i:] {
			u := uint32(vv)
			if u < 100 {
				e := number.UnsignedCommaWord(commaBase, uint64(u))
				number.PutLittle32(dst, e)
				dst = unsafe.Add(dst, int(e>>24))
				continue
			}
			*(*byte)(dst) = ','
			if u < tenThousand {
				k := number.WriteOneToFourDigitsBase(fourBase, unsafe.Add(dst, 1), u)
				dst = unsafe.Add(dst, 1+k)
			} else {
				high := uint32((uint64(u) * splitMagic) >> 40)
				*(*byte)(unsafe.Add(dst, 1)) = byte('0' + high)
				number.WriteFourDigitsBase(fourBase, unsafe.Add(dst, 2), u-high*tenThousand)
				dst = unsafe.Add(dst, 6)
			}
		}
		p = int(uintptr(dst) - uintptr(base))
	}
	*(*byte)(unsafe.Add(base, n)) = '['
	*(*byte)(unsafe.Add(base, p)) = ']'
	return p + 1
}

func writeUnsignedArrayAt[T unsignedNumber](base unsafe.Pointer, n int, data []T) int {
	count := len(data)
	if count == 0 {
		*(*byte)(unsafe.Add(base, n)) = '['
		*(*byte)(unsafe.Add(base, n+1)) = ']'
		return n + 2
	}
	p := n
	commaBase := number.UnsignedCommaBasePtr
	i := 0
	for ; i+4 <= count; i += 4 {
		vals := data[i : i+4]
		u0, u1 := uint64(vals[0]), uint64(vals[1])
		u2, u3 := uint64(vals[2]), uint64(vals[3])
		if u0 >= 100 || u1 >= 100 || u2 >= 100 || u3 >= 100 {
			break
		}
		e0 := number.UnsignedCommaWord(commaBase, u0)
		number.PutLittle32(unsafe.Add(base, p), e0)
		p += int(e0 >> 24)
		e1 := number.UnsignedCommaWord(commaBase, u1)
		number.PutLittle32(unsafe.Add(base, p), e1)
		p += int(e1 >> 24)
		e2 := number.UnsignedCommaWord(commaBase, u2)
		number.PutLittle32(unsafe.Add(base, p), e2)
		p += int(e2 >> 24)
		e3 := number.UnsignedCommaWord(commaBase, u3)
		number.PutLittle32(unsafe.Add(base, p), e3)
		p += int(e3 >> 24)
	}
	if i < count {
		twoBase := number.OneOrTwoDigitsBasePtr
		for ; i < count; i++ {
			u := uint64(data[i])
			if u >= 100 {
				break
			}
			e := number.UnsignedCommaWord(commaBase, u)
			number.PutLittle32(unsafe.Add(base, p), e)
			p += int(e >> 24)
		}
		if i < count {
			fourBase := number.FourDigitsBasePtr
			consts := unsafe.Pointer(&arrayConsts[0])
			splitMagic := *(*uint64)(consts)
			divMagic := *(*uint64)(unsafe.Add(consts, 8))
			billion := *(*uint64)(unsafe.Add(consts, 16))
			tenThousand := uint32(*(*uint64)(unsafe.Add(consts, 24)))
			for _, vv := range data[i:] {
				u := uint64(vv)
				if u < 100 {
					e := number.UnsignedCommaWord(commaBase, u)
					number.PutLittle32(unsafe.Add(base, p), e)
					p += int(e >> 24)
					continue
				}
				*(*byte)(unsafe.Add(base, p)) = ','
				q := p + 1
				switch {
				case u < 10000:
					q += number.WriteOneToFourDigitsBase(fourBase, unsafe.Add(base, q), uint32(u))
				case u < billion:
					x := uint32(u)
					high := uint32((uint64(x) * splitMagic) >> 40)
					k := number.WriteOneToFourDigitsBase(fourBase, unsafe.Add(base, q), high)
					number.WriteFourDigitsBase(fourBase, unsafe.Add(base, q+k), x-high*10000)
					q += k + 4
				default:
					hiWord, _ := bits.Mul64(u, divMagic)
					high := hiWord >> 26
					low := uint32(u - high*billion)
					switch {
					case high < 100:
						q += number.WriteOneOrTwoDigitsBase(
							twoBase, unsafe.Add(base, q), uint32(high),
						)
					case high < billion:
						x := uint32(high)
						if x < 10000 {
							q += number.WriteOneToFourDigitsBase(
								fourBase, unsafe.Add(base, q), x,
							)
						} else {
							h := uint32((uint64(x) * splitMagic) >> 40)
							k := number.WriteOneToFourDigitsBase(
								fourBase, unsafe.Add(base, q), h,
							)
							number.WriteFourDigitsBase(
								fourBase, unsafe.Add(base, q+k), x-h*10000,
							)
							q += k + 4
						}
					default:
						topWord, _ := bits.Mul64(high, divMagic)
						top := topWord >> 26
						q += number.WriteOneToFourDigitsBase(
							fourBase, unsafe.Add(base, q), uint32(top),
						)
						number.WriteEightDigitsBase(
							fourBase,
							unsafe.Add(base, q),
							uint32(high-top*billion),
							splitMagic,
							tenThousand,
						)
						q += 8
					}
					number.WriteEightDigitsBase(
						fourBase, unsafe.Add(base, q), low, splitMagic, tenThousand,
					)
					q += 8
				}
				p = q
			}
		}
	}
	*(*byte)(unsafe.Add(base, n)) = '['
	*(*byte)(unsafe.Add(base, p)) = ']'
	return p + 1
}

// writeFloat64ArrayAt writes a JSON array of float64 values at base+n. It
// reports the first non-finite value, which JSON cannot represent.
func writeFloat64ArrayAt(base unsafe.Pointer, n int,
	data []float64) (int, *NonFiniteFloatError) {
	p := n
	*(*byte)(unsafe.Add(base, p)) = '['
	p++
	for _, v := range data {
		bits := math.Float64bits(v)
		if bits&0x7ff0000000000000 == 0x7ff0000000000000 {
			return 0, float64Error(v)
		}
		if number.InThousandthsRange(bits) {
			neg := bits>>63 != 0
			a := math.Abs(v)
			scaled := a * 1000
			r := math.Round(scaled)
			if math.Abs(scaled-r) < 1e-3 && float64(r)/1000 == a {
				if r < 1000000 {
					p = number.WriteThousandthsFastAt(base, p, neg, uint64(r))
				} else {
					p = number.WriteShortestDigitsAt(base, p, neg, uint64(r), -3)
				}
				*(*byte)(unsafe.Add(base, p)) = ','
				p++
				continue
			}
		}
		p = number.WriteZmijFloat64(base, p, v)
		*(*byte)(unsafe.Add(base, p)) = ','
		p++
	}
	if len(data) == 0 {
		*(*byte)(unsafe.Add(base, p)) = ']'
		return p + 1, nil
	}
	*(*byte)(unsafe.Add(base, p-1)) = ']'
	return p, nil
}

// writeFloat32ArrayAt writes a JSON array of float32 values at base+n. It
// reports the first non-finite value, which JSON cannot represent.
func writeFloat32ArrayAt(base unsafe.Pointer, n int,
	data []float32) (int, *NonFiniteFloatError) {
	p := n
	*(*byte)(unsafe.Add(base, p)) = '['
	p++
	for i, v := range data {
		if i != 0 {
			*(*byte)(unsafe.Add(base, p)) = ','
			p++
		}
		if math.Float32bits(v)&0x7f800000 == 0x7f800000 {
			return 0, float32Error(v)
		}
		neg := math.Signbit(float64(v))
		a := math.Abs(float64(v))
		if a >= 0.001 && a < 4096 {
			scaled := a * 1000
			r := math.Round(scaled)
			if math.Abs(scaled-r) < a*2e-4 && float32(float64(r)/1000) == float32(a) {
				if r < 1000000 {
					p = number.WriteThousandthsFastAt(base, p, neg, uint64(r))
					continue
				}
				p = number.WriteShortestDigitsAt(base, p, neg, uint64(r), -3)
				continue
			}
		}
		p = number.WriteFloat32SlowFiniteAt(base, p, v)
	}
	*(*byte)(unsafe.Add(base, p)) = ']'
	return p + 1, nil
}
