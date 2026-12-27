package encode

import (
	"math"
	"reflect"
	"time"
	"unsafe"

	"github.com/sleepingeight/sj/internal/number"
)

// Little-endian word constants for the JSON literals shared by the
// fixed-buffer and reserved-buffer writers.
const (
	nullWord  = 0x6c6c756e   // "null"
	trueWord  = 0x65757274   // "true"
	falseHead = 0x736c6166   // "fals", followed by 'e'
	falseWord = 0x65736c6166 // "false"
)

func (o *marshalOut) writeNull() {
	if !o.ensureSlack(4) {
		return
	}
	n := len(o.buf)
	o.buf = o.buf[:n+4]
	base := unsafe.Add(unsafe.Pointer(unsafe.SliceData(o.buf)), n)
	number.PutLittle32(base, nullWord)
}

func (o *marshalOut) writeBool(v bool) {
	if v {
		if !o.ensureSlack(4) {
			return
		}
		n := len(o.buf)
		o.buf = o.buf[:n+4]
		base := unsafe.Add(unsafe.Pointer(unsafe.SliceData(o.buf)), n)
		number.PutLittle32(base, trueWord)
		return
	}
	if !o.ensureSlack(5) {
		return
	}
	n := len(o.buf)
	o.buf = o.buf[:n+5]
	base := unsafe.Add(unsafe.Pointer(unsafe.SliceData(o.buf)), n)
	number.PutLittle32(base, falseHead)
	*(*byte)(unsafe.Add(base, 4)) = 'e'
}

func (o *marshalOut) writeInt(v int64) {
	if !o.ensureSlack(25) {
		return
	}
	base := unsafe.Pointer(unsafe.SliceData(o.buf))
	o.buf = o.buf[:appendIntAt(base, len(o.buf), v)]
}

func (o *marshalOut) writeUint(v uint64) {
	if !o.ensureSlack(24) {
		return
	}
	base := unsafe.Pointer(unsafe.SliceData(o.buf))
	o.buf = o.buf[:appendUintAt(base, len(o.buf), v)]
}

func (o *marshalOut) writeFloat64(v float64) {
	if nonFiniteFloat64(v) {
		o.fail(float64Error(v))
		return
	}
	if !o.ensureSlack(number.FloatWriteSlack) {
		return
	}
	base := unsafe.Pointer(unsafe.SliceData(o.buf))
	o.buf = o.buf[:appendFloat64At(base, len(o.buf), v)]
}

// appendFloat64At formats the finite float64 v at base+n. Callers reject
// non-finite values through nonFiniteFloat64.
func appendFloat64At(base unsafe.Pointer, n int, v float64) int {
	neg := math.Signbit(v)
	a := math.Abs(v)
	if a >= 0.001 && a < 1e8 {
		if r, ok := roundThousandths(a, 1e-3); ok && float64(r)/1000 == a {
			return appendThousandthsAt(base, n, neg, uint64(r))
		}
	}
	if a >= 1e8 && a < 9007199254740992 && math.Trunc(a) == a {
		return appendFloat64IntegerAt(base, n, neg, uint64(a))
	}
	return number.WriteZmijFloat64(base, n, v)
}

// roundThousandths rounds a to the nearest thousandth and reports whether the
// error after the round is below tol.
func roundThousandths(a, tol float64) (int64, bool) {
	scaled := a * 1000
	r := math.Round(scaled)
	if math.Abs(scaled-r) < tol {
		return int64(r), true
	}
	return 0, false
}

// appendThousandthsAt writes the non-negative thousandths value r at base+n.
// It uses the fixed three-decimal writer when r fits in six digits.
func appendThousandthsAt(base unsafe.Pointer, n int, neg bool, r uint64) int {
	if r < 1000000 {
		return number.WriteThousandthsFastAt(base, n, neg, r)
	}
	return number.WriteShortestDigitsAt(base, n, neg, r, -3)
}

// appendFloat64IntegerAt formats an integer-valued float64 magnitude in
// [1e8, 2^53). Below 2^53 the integer is exact as a uint64 and below 1e21
// ES6 layout uses fixed notation, so the output is plain decimal digits.
func appendFloat64IntegerAt(base unsafe.Pointer, n int, neg bool, u uint64) int {
	if neg {
		*(*byte)(unsafe.Add(base, n)) = '-'
		n++
	}
	return appendUintAt(base, n, u)
}

func (o *marshalOut) writeFloat32(v float32) {
	if nonFiniteFloat32(v) {
		o.fail(float32Error(v))
		return
	}
	if !o.ensureSlack(number.FloatWriteSlack) {
		return
	}
	base := unsafe.Pointer(unsafe.SliceData(o.buf))
	o.buf = o.buf[:appendFloat32At(base, len(o.buf), v)]
}

// appendFloat32At formats the finite float32 v at base+n. Callers reject
// non-finite values through nonFiniteFloat32.
func appendFloat32At(base unsafe.Pointer, n int, v float32) int {
	neg := math.Signbit(float64(v))
	a := math.Abs(float64(v))
	if a == 0 {
		if neg {
			*(*byte)(unsafe.Add(base, n)) = '-'
			*(*byte)(unsafe.Add(base, n+1)) = '0'
			return n + 2
		}
		*(*byte)(unsafe.Add(base, n)) = '0'
		return n + 1
	}
	if a >= 0.001 && a < 4096 {
		if r, ok := roundThousandths(a, a*2e-4); ok &&
			float32(float64(r)/1000) == float32(a) {
			return appendThousandthsAt(base, n, neg, uint64(r))
		}
	}
	return number.WriteFloat32SlowFiniteAt(base, n, v)
}

func (o *marshalOut) writeTime(t time.Time) {
	if !o.reserve(42) {
		return
	}
	base := unsafe.Pointer(unsafe.SliceData(o.buf))
	if end := appendTimeRFC3339Fast(base, len(o.buf), t); end >= 0 {
		o.buf = o.buf[:end]
		return
	}
	start := len(o.buf)
	o.buf = append(o.buf, '"')
	var err error
	o.buf, err = t.AppendText(o.buf)
	if err != nil {
		_, merr := t.MarshalJSON()
		o.buf = o.buf[:start]
		if merr != nil {
			o.fail(merr)
		} else {
			o.fail(err)
		}
		return
	}
	o.buf = append(o.buf, '"')
}

// appendKeyAt copies a pre-encoded JSON key into a reserved buffer and
// returns the new write position.
func appendKeyAt(base unsafe.Pointer, n int, key []byte) int {
	l := len(key)
	if l == 0 {
		return n
	}
	dst := unsafe.Add(base, n)
	src := unsafe.Pointer(unsafe.SliceData(key))
	switch {
	case l >= 8 && l <= 16:
		number.PutLittle64(dst, number.LoadLittle64(src))
		number.PutLittle64(unsafe.Add(dst, l-8), number.LoadLittle64(unsafe.Add(src, l-8)))
	case l >= 4 && l < 8:
		number.PutLittle32(dst, number.LoadLittle32(src))
		number.PutLittle32(unsafe.Add(dst, l-4), number.LoadLittle32(unsafe.Add(src, l-4)))
	case l >= 2 && l < 4:
		number.PutLittle16(dst, number.LoadLittle16(src))
		number.PutLittle16(unsafe.Add(dst, l-2), number.LoadLittle16(unsafe.Add(src, l-2)))
	case l == 1:
		*(*byte)(dst) = *(*byte)(src)
	case l > 16:
		i := 0
		for ; i+8 <= l; i += 8 {
			number.PutLittle64(unsafe.Add(dst, i), number.LoadLittle64(unsafe.Add(src, i)))
		}
		if i < l {
			number.PutLittle64(unsafe.Add(dst, l-8),
				number.LoadLittle64(unsafe.Add(src, l-8)))
		}
	}
	return n + l
}

// appendBoolAt writes true or false at base+n; callers guarantee at least 8
// spare bytes.
func appendBoolAt(base unsafe.Pointer, n int, v bool) int {
	if v {
		number.PutLittle64(unsafe.Add(base, n), trueWord)
		return n + 4
	}
	number.PutLittle64(unsafe.Add(base, n), falseWord)
	return n + 5
}

// appendIntAt writes the decimal representation of v at base+n; callers
// guarantee at least 24 spare bytes.
func appendIntAt(base unsafe.Pointer, n int, v int64) int {
	u := uint64(v)
	if v < 0 {
		*(*byte)(unsafe.Add(base, n)) = '-'
		n++
		u = -u
	}
	return number.WriteUintDecimalPtr(base, n, u)
}

// appendUintAt writes the decimal representation of v at base+n; callers
// guarantee at least 21 spare bytes.
func appendUintAt(base unsafe.Pointer, n int, v uint64) int {
	return number.WriteUintDecimalPtr(base, n, v)
}

func loadSigned(ptr unsafe.Pointer, kind reflect.Kind) int64 {
	switch kind {
	case reflect.Int:
		return int64(*(*int)(ptr))
	case reflect.Int8:
		return int64(*(*int8)(ptr))
	case reflect.Int16:
		return int64(*(*int16)(ptr))
	case reflect.Int32:
		return int64(*(*int32)(ptr))
	default:
		return *(*int64)(ptr)
	}
}

func loadUnsigned(ptr unsafe.Pointer, kind reflect.Kind) uint64 {
	switch kind {
	case reflect.Uint:
		return uint64(*(*uint)(ptr))
	case reflect.Uint8:
		return uint64(*(*uint8)(ptr))
	case reflect.Uint16:
		return uint64(*(*uint16)(ptr))
	case reflect.Uint32:
		return uint64(*(*uint32)(ptr))
	case reflect.Uintptr:
		return uint64(*(*uintptr)(ptr))
	default:
		return *(*uint64)(ptr)
	}
}
