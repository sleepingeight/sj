package encode

import (
	"unsafe"

	"github.com/sleepingeight/sj/internal/number"
)

func checkedMarshalNeed(count, per, slack int) (int, bool) {
	const base = 2
	maxInt := int(^uint(0) >> 1)
	if count < 0 || per <= 0 || slack < 0 || count > (maxInt-base-slack)/per {
		return 0, false
	}
	return base + count*per + slack, true
}

func marshalSignedSlice[T signedNumber](dst []byte, data []T, per int) ([]byte, error) {
	n := len(dst)
	count := len(data)
	need, ok := checkedMarshalNeed(count, per, 4)
	if !ok {
		return dst, errMarshalOutOfCapacity
	}
	if count != 0 && n == 0 && cap(dst) == 0 && need <= 1024 {
		// The code writes a fresh small result on the stack and copies it into an
		// allocation of its exact size. This avoids a heap allocation of worst-case
		// size and does not zero that memory.
		var tmp [1024]byte
		end := writeSignedArrayAt[T](unsafe.Pointer(&tmp[0]), 0, data)
		res := make([]byte, end)
		copy(res, tmp[:end])
		return res, nil
	}
	if cap(dst)-n < need {
		dst = number.GrowBytes(dst, need)
	}
	if count == 0 {
		dst = dst[:n+2]
		base := unsafe.Pointer(unsafe.SliceData(dst))
		*(*byte)(unsafe.Add(base, n)) = '['
		*(*byte)(unsafe.Add(base, n+1)) = ']'
		return dst, nil
	}
	end := writeSignedArrayAt[T](unsafe.Pointer(unsafe.SliceData(dst)), n, data)
	return dst[:end], nil
}

func marshalUnsigned16Slice(dst []byte, data []uint16) ([]byte, error) {
	n := len(dst)
	count := len(data)
	need, ok := checkedMarshalNeed(count, 6, 4)
	if !ok {
		return dst, errMarshalOutOfCapacity
	}
	if count != 0 && n == 0 && cap(dst) == 0 && need <= 1024 {
		var tmp [1024]byte
		end := writeUnsigned16ArrayAt(unsafe.Pointer(&tmp[0]), 0, data)
		res := make([]byte, end)
		copy(res, tmp[:end])
		return res, nil
	}
	if cap(dst)-n < need {
		dst = number.GrowBytes(dst, need)
	}
	if count == 0 {
		dst = dst[:n+2]
		base := unsafe.Pointer(unsafe.SliceData(dst))
		*(*byte)(unsafe.Add(base, n)) = '['
		*(*byte)(unsafe.Add(base, n+1)) = ']'
		return dst, nil
	}
	end := writeUnsigned16ArrayAt(unsafe.Pointer(unsafe.SliceData(dst)), n, data)
	return dst[:end], nil
}

func marshalUnsignedSlice[T unsignedNumber](dst []byte, data []T, per int) ([]byte, error) {
	n := len(dst)
	count := len(data)
	need, ok := checkedMarshalNeed(count, per, 4)
	if !ok {
		return dst, errMarshalOutOfCapacity
	}
	if count != 0 && n == 0 && cap(dst) == 0 && need <= 1024 {
		var tmp [1024]byte
		end := writeUnsignedArrayAt[T](unsafe.Pointer(&tmp[0]), 0, data)
		res := make([]byte, end)
		copy(res, tmp[:end])
		return res, nil
	}
	if cap(dst)-n < need {
		dst = number.GrowBytes(dst, need)
	}
	if count == 0 {
		dst = dst[:n+2]
		base := unsafe.Pointer(unsafe.SliceData(dst))
		*(*byte)(unsafe.Add(base, n)) = '['
		*(*byte)(unsafe.Add(base, n+1)) = ']'
		return dst, nil
	}
	end := writeUnsignedArrayAt[T](unsafe.Pointer(unsafe.SliceData(dst)), n, data)
	return dst[:end], nil
}

func marshalFloat64Slice(dst []byte, data []float64) ([]byte, error) {
	count := len(data)
	n := len(dst)
	if count == 0 {
		if cap(dst)-n < 2 {
			dst = number.GrowBytes(dst, 2)
		}
		dst = dst[:n+2]
		base := unsafe.Pointer(unsafe.SliceData(dst))
		*(*byte)(unsafe.Add(base, n)) = '['
		*(*byte)(unsafe.Add(base, n+1)) = ']'
		return dst, nil
	}
	// Worst-case shortest float (-d.dddddddddddddddde-308) plus its comma.
	need, ok := checkedMarshalNeed(count, 25, number.FloatWriteSlack)
	if !ok {
		return dst, errMarshalOutOfCapacity
	}
	if n == 0 && cap(dst) == 0 && need <= 1024 {
		var tmp [1024]byte
		end, bad := writeFloat64ArrayAt(unsafe.Pointer(&tmp[0]), 0, data)
		if bad != nil {
			return dst, bad
		}
		res := make([]byte, end)
		copy(res, tmp[:end])
		return res, nil
	}
	if cap(dst)-n < need {
		dst = number.GrowBytes(dst, need)
	}
	end, bad := writeFloat64ArrayAt(unsafe.Pointer(unsafe.SliceData(dst)), n, data)
	if bad != nil {
		return dst, bad
	}
	return dst[:end], nil
}

func marshalFloat32Slice(dst []byte, data []float32) ([]byte, error) {
	count := len(data)
	n := len(dst)
	if count == 0 {
		if cap(dst)-n < 2 {
			dst = number.GrowBytes(dst, 2)
		}
		dst = dst[:n+2]
		base := unsafe.Pointer(unsafe.SliceData(dst))
		*(*byte)(unsafe.Add(base, n)) = '['
		*(*byte)(unsafe.Add(base, n+1)) = ']'
		return dst, nil
	}
	// Worst-case shortest float32 (-d.dddddddde-38) plus its comma.
	need, ok := checkedMarshalNeed(count, 16, number.FloatWriteSlack)
	if !ok {
		return dst, errMarshalOutOfCapacity
	}
	if n == 0 && cap(dst) == 0 && need <= 1024 {
		var tmp [1024]byte
		end, bad := writeFloat32ArrayAt(unsafe.Pointer(&tmp[0]), 0, data)
		if bad != nil {
			return dst, bad
		}
		res := make([]byte, end)
		copy(res, tmp[:end])
		return res, nil
	}
	if cap(dst)-n < need {
		dst = number.GrowBytes(dst, need)
	}
	end, bad := writeFloat32ArrayAt(unsafe.Pointer(unsafe.SliceData(dst)), n, data)
	if bad != nil {
		return dst, bad
	}
	return dst[:end], nil
}

func marshalStringSlice(dst []byte, data []string, escapeHTML bool) ([]byte, error) {
	out, ok := appendJSONStringArray(dst, data, escapeHTML)
	if !ok {
		return dst, errMarshalOutOfCapacity
	}
	return out, nil
}

func marshalBoolSlice(dst []byte, data []bool) ([]byte, error) {
	n := len(data)
	if n == 0 {
		return append(dst, '[', ']'), nil
	}
	need, ok := checkedMarshalNeed(n, 6, 4)
	if !ok {
		return dst, errMarshalOutOfCapacity
	}
	if cap(dst)-len(dst) < need {
		dst = number.GrowBytes(dst, need)
	}
	baseLen := len(dst)
	dst = dst[:baseLen+need]
	base := unsafe.Pointer(unsafe.SliceData(dst))
	pos := baseLen
	*(*byte)(unsafe.Add(base, pos)) = '['
	pos++
	for i := range n {
		if i != 0 {
			*(*byte)(unsafe.Add(base, pos)) = ','
			pos++
		}
		if data[i] {
			number.PutLittle32(unsafe.Add(base, pos), 0x65757274) // "true"
			pos += 4
		} else {
			number.PutLittle32(unsafe.Add(base, pos), 0x736c6166) // "fals"
			*(*byte)(unsafe.Add(base, pos+4)) = 'e'
			pos += 5
		}
	}
	*(*byte)(unsafe.Add(base, pos)) = ']'
	dst = dst[:pos+1]
	return dst, nil
}
