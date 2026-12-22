package builder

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
			splitMagic := numSplitMagic
			divMagic := numDiv1e8Magic
			billion := numBillion
			tenThousand := uint32(numTenThousand)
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
		splitMagic := numSplitMagic
		tenThousand := uint32(numTenThousand)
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
			splitMagic := numSplitMagic
			divMagic := numDiv1e8Magic
			billion := numBillion
			tenThousand := uint32(numTenThousand)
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

func writeFloat64ArrayAt(base unsafe.Pointer, n int, data []float64) int {
	p := n
	*(*byte)(unsafe.Add(base, p)) = '['
	p++
	for _, v := range data {
		bits := math.Float64bits(v)
		if bits&0x7ff0000000000000 == 0x7ff0000000000000 {
			number.PutLittle32(unsafe.Add(base, p), 0x6c6c756e)
			p += 4
		} else {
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
		}
		*(*byte)(unsafe.Add(base, p)) = ','
		p++
	}
	if len(data) == 0 {
		*(*byte)(unsafe.Add(base, p)) = ']'
		return p + 1
	}
	*(*byte)(unsafe.Add(base, p-1)) = ']'
	return p
}

func writeFloat32ArrayAt(base unsafe.Pointer, n int, data []float32) int {
	p := n
	*(*byte)(unsafe.Add(base, p)) = '['
	p++
	for i, v := range data {
		if i != 0 {
			*(*byte)(unsafe.Add(base, p)) = ','
			p++
		}
		if math.Float32bits(v)&0x7f800000 == 0x7f800000 {
			number.PutLittle32(unsafe.Add(base, p), 0x6c6c756e)
			p += 4
			continue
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
	return p + 1
}

// AppendStrings writes a string slice as a JSON array value, escaping and
// quoting each element, like C++ string_builder::append(range) for contiguous
// string ranges. It reserves the unescaped size plus a small escape allowance
// once, then checks capacity per element as the C++ writer does.
func (b *Builder) AppendStrings(values []string) *Builder {
	b.beforeValue()
	out, ok := appendJSONStringArray(b.buf, values)
	if !ok {
		b.failRange()
		return b
	}
	b.buf = out
	return b
}

// AppendInts writes a contiguous signed integer slice as a JSON array
// value, mirroring C++ string_builder::append(range) for integer ranges.
func (b *Builder) AppendInts(values []int) *Builder {
	per := 12
	if unsafe.Sizeof(uint(0)) == 8 {
		per = 21
	}
	return appendSignedRange(b, values, per)
}

// AppendInt16s writes a contiguous int16 slice as a JSON array value.
func (b *Builder) AppendInt16s(values []int16) *Builder {
	return appendSignedRange(b, values, 7)
}

// AppendInt32s writes a contiguous int32 slice as a JSON array value.
func (b *Builder) AppendInt32s(values []int32) *Builder {
	return appendSignedRange(b, values, 12)
}

// AppendInt64s writes a contiguous int64 slice as a JSON array value.
func (b *Builder) AppendInt64s(values []int64) *Builder {
	return appendSignedRange(b, values, 21)
}

// AppendUints writes a contiguous unsigned integer slice as a JSON array
// value, mirroring C++ string_builder::append(range) for integer ranges.
func (b *Builder) AppendUints(values []uint) *Builder {
	per := 11
	if unsafe.Sizeof(uint(0)) == 8 {
		per = 21
	}
	return appendUnsignedRange(b, values, per)
}

// AppendUint16s writes a contiguous uint16 slice as a JSON array value.
func (b *Builder) AppendUint16s(values []uint16) *Builder {
	return appendUnsigned16Range(b, values)
}

// AppendUint32s writes a contiguous uint32 slice as a JSON array value.
func (b *Builder) AppendUint32s(values []uint32) *Builder {
	return appendUnsignedRange(b, values, 11)
}

// AppendUint64s writes a contiguous uint64 slice as a JSON array value.
func (b *Builder) AppendUint64s(values []uint64) *Builder {
	return appendUnsignedRange(b, values, 21)
}

// appendSignedRange appends a JSON array from a contiguous signed integer
// slice with one capacity check, like the C++ integer_array overload of
// string_builder::append.
func appendSignedRange[T signedNumber](b *Builder, values []T, per int) *Builder {
	b.beforeValue()
	n := len(b.buf)
	count := len(values)
	// per is at most 21, so count*per cannot overflow if count fits this bound.
	if count > int(^uint(0)>>1)/22 {
		b.failRange()
		return b
	}
	need := 2 + count*per + 4
	if count != 0 && n == 0 && cap(b.buf) == 0 && need <= 1024 {
		var tmp [1024]byte
		end := writeSignedArrayAt[T](unsafe.Pointer(&tmp[0]), 0, values)
		buf := make([]byte, end)
		copy(buf, tmp[:end])
		b.buf = buf
		return b
	}
	if cap(b.buf)-n < need {
		b.growBuf(need)
	}
	end := writeSignedArrayAt[T](unsafe.Pointer(unsafe.SliceData(b.buf)), n, values)
	b.buf = b.buf[:end]
	return b
}

func appendUnsigned16Range(b *Builder, values []uint16) *Builder {
	b.beforeValue()
	n := len(b.buf)
	count := len(values)
	if count > int(^uint(0)>>1)/22 {
		b.failRange()
		return b
	}
	need := 2 + count*6 + 4
	if count != 0 && n == 0 && cap(b.buf) == 0 && need <= 1024 {
		var tmp [1024]byte
		end := writeUnsigned16ArrayAt(unsafe.Pointer(&tmp[0]), 0, values)
		b.buf = make([]byte, end)
		copy(b.buf, tmp[:end])
		return b
	}
	if cap(b.buf)-n < need {
		b.growBuf(need)
	}
	end := writeUnsigned16ArrayAt(unsafe.Pointer(unsafe.SliceData(b.buf)), n, values)
	b.buf = b.buf[:end]
	return b
}

// appendUnsignedRange appends a JSON array from a contiguous unsigned
// integer slice with one capacity check.
func appendUnsignedRange[T unsignedNumber](b *Builder, values []T, per int) *Builder {
	b.beforeValue()
	n := len(b.buf)
	count := len(values)
	if count > int(^uint(0)>>1)/22 {
		b.failRange()
		return b
	}
	need := 2 + count*per + 4
	if count != 0 && n == 0 && cap(b.buf) == 0 && need <= 1024 {
		var tmp [1024]byte
		end := writeUnsignedArrayAt[T](unsafe.Pointer(&tmp[0]), 0, values)
		b.buf = make([]byte, end)
		copy(b.buf, tmp[:end])
		return b
	}
	if cap(b.buf)-n < need {
		b.growBuf(need)
	}
	end := writeUnsignedArrayAt[T](unsafe.Pointer(unsafe.SliceData(b.buf)), n, values)
	b.buf = b.buf[:end]
	return b
}

// AppendFloat64s writes a contiguous float64 slice as a JSON array value.
func (b *Builder) AppendFloat64s(values []float64) *Builder {
	b.beforeValue()
	n := len(b.buf)
	count := len(values)
	maxInt := int(^uint(0) >> 1)
	if count > (maxInt-2-number.FloatWriteSlack)/25 {
		b.failRange()
		return b
	}
	need := 2 + count*25 + number.FloatWriteSlack
	if count != 0 && n == 0 && cap(b.buf) == 0 && need <= 1024 {
		var tmp [1024]byte
		end := writeFloat64ArrayAt(unsafe.Pointer(&tmp[0]), 0, values)
		b.buf = make([]byte, end)
		copy(b.buf, tmp[:end])
		return b
	}
	if cap(b.buf)-n < need {
		b.growBuf(need)
	}
	end := writeFloat64ArrayAt(unsafe.Pointer(unsafe.SliceData(b.buf)), n, values)
	b.buf = b.buf[:end]
	return b
}

// AppendFloat32s writes a contiguous float32 slice as a JSON array value.
func (b *Builder) AppendFloat32s(values []float32) *Builder {
	b.beforeValue()
	n := len(b.buf)
	count := len(values)
	maxInt := int(^uint(0) >> 1)
	if count > (maxInt-2-number.FloatWriteSlack)/16 {
		b.failRange()
		return b
	}
	need := 2 + count*16 + number.FloatWriteSlack
	if count != 0 && n == 0 && cap(b.buf) == 0 && need <= 1024 {
		var tmp [1024]byte
		end := writeFloat32ArrayAt(unsafe.Pointer(&tmp[0]), 0, values)
		b.buf = make([]byte, end)
		copy(b.buf, tmp[:end])
		return b
	}
	if cap(b.buf)-n < need {
		b.growBuf(need)
	}
	end := writeFloat32ArrayAt(unsafe.Pointer(unsafe.SliceData(b.buf)), n, values)
	b.buf = b.buf[:end]
	return b
}
