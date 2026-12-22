package builder

import (
	"math"
	"unsafe"

	"github.com/sleepingeight/sj/internal/number"
)

// AppendInt64 writes an integer value.
func (b *Builder) AppendInt64(v int64) *Builder { return b.appendInt64Go(v) }

// AppendUint64 writes an unsigned integer value.
func (b *Builder) AppendUint64(v uint64) *Builder { return b.appendUint64Go(v) }

// appendInt64Go writes an integer value on the common root capacity path.
//
//go:nosplit
func (b *Builder) appendInt64Go(v int64) *Builder {
	if b.depth == 0 {
		n := len(b.buf)
		if cap(b.buf)-n >= 25 {
			base := unsafe.Pointer(unsafe.SliceData(b.buf))
			p := n
			sign := uint64(v) >> 63
			mask := -sign
			u := (uint64(v) ^ mask) - mask
			*(*byte)(unsafe.Add(base, p)) = '-'
			p += int(sign)
			switch {
			case u < 100:
				number.PutLittle16(unsafe.Add(base, p), number.OneOrTwoDigitsAt(u))
				p += 1 + number.BoolToInt(u >= 10)
			case u < 10000:
				p += number.WriteOneToFourDigits(unsafe.Add(base, p), uint32(u))
			case u < 100000000:
				x := uint32(u)
				high := uint32((uint64(x) * 109951163) >> 40)
				k := number.WriteOneToFourDigits(unsafe.Add(base, p), high)
				number.WriteFourDigits(unsafe.Add(base, p+k), x-high*10000)
				p += k + 4
			default:
				high := u / 100000000
				low := uint32(u - high*100000000)
				switch {
				case high < 100:
					p += number.WriteOneOrTwoDigits(unsafe.Add(base, p), uint32(high))
				case high < 100000000:
					x := uint32(high)
					if x < 10000 {
						p += number.WriteOneToFourDigits(unsafe.Add(base, p), x)
					} else {
						h := uint32((uint64(x) * 109951163) >> 40)
						k := number.WriteOneToFourDigits(unsafe.Add(base, p), h)
						number.WriteFourDigits(unsafe.Add(base, p+k), x-h*10000)
						p += k + 4
					}
				default:
					top := high / 100000000
					p += number.WriteOneToFourDigits(unsafe.Add(base, p), uint32(top))
					number.WriteEightDigits(unsafe.Add(base, p), uint32(high-top*100000000))
					p += 8
				}
				number.WriteEightDigits(unsafe.Add(base, p), low)
				p += 8
			}
			b.buf = b.buf[:p]
			return b
		}
	}
	return b.appendInt64Slow(v)
}

// appendInt64Slow handles AppendInt64 inside a container or when the buffer must grow.
func (b *Builder) appendInt64Slow(v int64) *Builder {
	comma := false
	if b.depth != 0 {
		if b.top.isObject {
			if !b.top.pendingKey {
				b.fail()
			} else {
				b.top.pendingKey = false
			}
		} else {
			comma = b.top.count != 0
			b.top.count++
		}
	}
	n := len(b.buf)
	need := 25
	if comma {
		need++
	}
	if cap(b.buf)-n < need {
		b.growBuf(need)
	}
	b.buf = b.buf[:n+need]
	base := unsafe.Pointer(unsafe.SliceData(b.buf))
	p := n
	if comma {
		*(*byte)(unsafe.Add(base, p)) = ','
		p++
	}
	sign := uint64(v) >> 63
	mask := -sign
	u := (uint64(v) ^ mask) - mask
	*(*byte)(unsafe.Add(base, p)) = '-'
	p += int(sign)
	switch {
	case u < 100:
		number.PutLittle16(unsafe.Add(base, p), number.OneOrTwoDigitsAt(u))
		p += 1 + number.BoolToInt(u >= 10)
	case u < 10000:
		p += number.WriteOneToFourDigits(unsafe.Add(base, p), uint32(u))
	case u < 100000000:
		x := uint32(u)
		high := uint32((uint64(x) * 109951163) >> 40)
		k := number.WriteOneToFourDigits(unsafe.Add(base, p), high)
		number.WriteFourDigits(unsafe.Add(base, p+k), x-high*10000)
		p += k + 4
	default:
		high := u / 100000000
		low := uint32(u - high*100000000)
		switch {
		case high < 100:
			p += number.WriteOneOrTwoDigits(unsafe.Add(base, p), uint32(high))
		case high < 100000000:
			x := uint32(high)
			if x < 10000 {
				p += number.WriteOneToFourDigits(unsafe.Add(base, p), x)
			} else {
				h := uint32((uint64(x) * 109951163) >> 40)
				k := number.WriteOneToFourDigits(unsafe.Add(base, p), h)
				number.WriteFourDigits(unsafe.Add(base, p+k), x-h*10000)
				p += k + 4
			}
		default:
			top := high / 100000000
			p += number.WriteOneToFourDigits(unsafe.Add(base, p), uint32(top))
			number.WriteEightDigits(unsafe.Add(base, p), uint32(high-top*100000000))
			p += 8
		}
		number.WriteEightDigits(unsafe.Add(base, p), low)
		p += 8
	}
	b.buf = b.buf[:p]
	return b
}

// appendUint64Go writes an unsigned integer value on the common root path.
//
//go:nosplit
func (b *Builder) appendUint64Go(v uint64) *Builder {
	if b.depth == 0 {
		n := len(b.buf)
		if cap(b.buf)-n >= 24 {
			base := unsafe.Pointer(unsafe.SliceData(b.buf))
			p := n
			switch {
			case v < 100:
				number.PutLittle16(unsafe.Add(base, p), number.OneOrTwoDigits[v])
				p += 1 + number.BoolToInt(v >= 10)
			case v < 10000:
				p += number.WriteOneToFourDigits(unsafe.Add(base, p), uint32(v))
			case v < 100000000:
				x := uint32(v)
				high := uint32((uint64(x) * 109951163) >> 40)
				k := number.WriteOneToFourDigits(unsafe.Add(base, p), high)
				number.WriteFourDigits(unsafe.Add(base, p+k), x-high*10000)
				p += k + 4
			default:
				high := v / 100000000
				low := uint32(v - high*100000000)
				switch {
				case high < 100:
					p += number.WriteOneOrTwoDigits(unsafe.Add(base, p), uint32(high))
				case high < 100000000:
					x := uint32(high)
					if x < 10000 {
						p += number.WriteOneToFourDigits(unsafe.Add(base, p), x)
					} else {
						h := uint32((uint64(x) * 109951163) >> 40)
						k := number.WriteOneToFourDigits(unsafe.Add(base, p), h)
						number.WriteFourDigits(unsafe.Add(base, p+k), x-h*10000)
						p += k + 4
					}
				default:
					top := high / 100000000
					p += number.WriteOneToFourDigits(unsafe.Add(base, p), uint32(top))
					number.WriteEightDigits(unsafe.Add(base, p), uint32(high-top*100000000))
					p += 8
				}
				number.WriteEightDigits(unsafe.Add(base, p), low)
				p += 8
			}
			b.buf = b.buf[:p]
			return b
		}
	}
	return b.appendUint64Slow(v)
}

// appendUint64Slow handles AppendUint64 inside a container or when the buffer must grow.
func (b *Builder) appendUint64Slow(v uint64) *Builder {
	comma := false
	if b.depth != 0 {
		if b.top.isObject {
			if !b.top.pendingKey {
				b.fail()
			} else {
				b.top.pendingKey = false
			}
		} else {
			comma = b.top.count != 0
			b.top.count++
		}
	}
	n := len(b.buf)
	need := 24
	if comma {
		need++
	}
	if cap(b.buf)-n < need {
		b.growBuf(need)
	}
	b.buf = b.buf[:n+need]
	base := unsafe.Pointer(unsafe.SliceData(b.buf))
	p := n
	if comma {
		*(*byte)(unsafe.Add(base, p)) = ','
		p++
	}
	u := v
	switch {
	case u < 100:
		number.PutLittle16(unsafe.Add(base, p), number.OneOrTwoDigitsAt(u))
		p += 1 + number.BoolToInt(u >= 10)
	case u < 10000:
		p += number.WriteOneToFourDigits(unsafe.Add(base, p), uint32(u))
	case u < 100000000:
		x := uint32(u)
		high := uint32((uint64(x) * 109951163) >> 40)
		k := number.WriteOneToFourDigits(unsafe.Add(base, p), high)
		number.WriteFourDigits(unsafe.Add(base, p+k), x-high*10000)
		p += k + 4
	default:
		high := u / 100000000
		low := uint32(u - high*100000000)
		switch {
		case high < 100:
			p += number.WriteOneOrTwoDigits(unsafe.Add(base, p), uint32(high))
		case high < 100000000:
			x := uint32(high)
			if x < 10000 {
				p += number.WriteOneToFourDigits(unsafe.Add(base, p), x)
			} else {
				h := uint32((uint64(x) * 109951163) >> 40)
				k := number.WriteOneToFourDigits(unsafe.Add(base, p), h)
				number.WriteFourDigits(unsafe.Add(base, p+k), x-h*10000)
				p += k + 4
			}
		default:
			top := high / 100000000
			p += number.WriteOneToFourDigits(unsafe.Add(base, p), uint32(top))
			number.WriteEightDigits(unsafe.Add(base, p), uint32(high-top*100000000))
			p += 8
		}
		number.WriteEightDigits(unsafe.Add(base, p), low)
		p += 8
	}
	b.buf = b.buf[:p]
	return b
}

// AppendFloat64 writes a float value.
//
//go:nosplit
func (b *Builder) AppendFloat64(v float64) *Builder {
	comma := false
	if b.depth != 0 {
		if b.top.isObject {
			if !b.top.pendingKey {
				b.fail()
			} else {
				b.top.pendingKey = false
			}
		} else {
			comma = b.top.count != 0
			b.top.count++
		}
	}
	bits := math.Float64bits(v)
	isNull := bits&0x7ff0000000000000 == 0x7ff0000000000000
	n := len(b.buf)
	need := number.FloatWriteSlack + number.BoolToInt(comma)
	if isNull {
		need = 4 + number.BoolToInt(comma)
	}
	if cap(b.buf)-n < need {
		b.growBuf(need)
	}
	base := unsafe.Pointer(unsafe.SliceData(b.buf))
	p := n
	if comma {
		*(*byte)(unsafe.Add(base, p)) = ','
		p++
	}
	if isNull {
		number.PutLittle32(unsafe.Add(base, p), 0x6c6c756e)
		b.buf = b.buf[:p+4]
		return b
	}
	if number.InThousandthsRange(bits) {
		neg := bits>>63 != 0
		a := math.Abs(v)
		scaled := a * 1000
		r := math.Round(scaled)
		if math.Abs(scaled-r) < 1e-3 && float64(r)/1000 == a {
			if r < 1000000 {
				b.buf = b.buf[:number.WriteThousandthsFastAt(base, p, neg, uint64(r))]
				return b
			}
			b.buf = b.buf[:number.WriteShortestDigitsAt(base, p, neg, uint64(r), -3)]
			return b
		}
	}
	b.buf = b.buf[:number.WriteZmijFloat64(base, p, v)]
	return b
}

// AppendInt writes an integer value.
func (b *Builder) AppendInt(v int) *Builder {
	return b.AppendInt64(int64(v))
}

// AppendUint writes an unsigned integer value.
func (b *Builder) AppendUint(v uint) *Builder {
	return b.AppendUint64(uint64(v))
}

// AppendFloat32 writes a float32 value using the shortest representation
// that round-trips the float32.
func (b *Builder) AppendFloat32(v float32) *Builder {
	b.beforeValue()
	if math.Float32bits(v)&0x7f800000 == 0x7f800000 {
		b.buf = append(b.buf, "null"...)
		return b
	}
	n := len(b.buf)
	if cap(b.buf)-n < number.FloatWriteSlack {
		b.growBuf(number.FloatWriteSlack)
	}
	base := unsafe.Pointer(unsafe.SliceData(b.buf))
	neg := math.Signbit(float64(v))
	a := math.Abs(float64(v))
	if a >= 0.001 && a < 4096 {
		scaled := a * 1000
		r := math.Round(scaled)
		if math.Abs(scaled-r) < a*2e-4 && float32(float64(r)/1000) == float32(a) {
			if r < 1000000 {
				b.buf = b.buf[:number.WriteThousandthsFastAt(base, n, neg, uint64(r))]
				return b
			}
			b.buf = b.buf[:number.WriteShortestDigitsAt(base, n, neg, uint64(r), -3)]
			return b
		}
	}
	b.buf = b.buf[:number.WriteFloat32SlowFiniteAt(base, n, v)]
	return b
}
