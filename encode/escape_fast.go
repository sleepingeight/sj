package encode

import (
	"math/bits"
	"unsafe"

	"github.com/sleepingeight/sj/internal/number"
)

// fastEscapeMaskWord returns 0x80 in each byte lane of w that holds '"',
// '\\', or a control byte below 0x20 when only JSON string syntax matters.
// It does not mark bytes at or above 0x80, '<', '>', or '&', so fast
// strings write those bytes raw.
func fastEscapeMaskWord(w uint64) uint64 {
	return eqMaskBytes(w, '"') | eqMaskBytes(w, '\\') | ctrlMaskBytes(w)
}

// rawEscapePresent reports whether src[:n] contains a byte that fast string
// mode must escape: '"', '\\', or a control byte below 0x20.
func rawEscapePresent(src unsafe.Pointer, n int) bool {
	if n >= 8 {
		i := 0
		for ; i+8 <= n; i += 8 {
			w := number.LoadLittle64(unsafe.Add(src, i))
			if w&swarHighs != swarHighs && fastEscapeMaskWord(w) != 0 {
				return true
			}
		}
		if i < n {
			w := number.LoadLittle64(unsafe.Add(src, n-8))
			return w&swarHighs != swarHighs && fastEscapeMaskWord(w) != 0
		}
		return false
	}
	for i := range n {
		c := *(*byte)(unsafe.Add(src, i))
		if c < 0x20 || c == '"' || c == '\\' {
			return true
		}
	}
	return false
}

// appendJSONStringRaw appends s as a quoted JSON string without HTML escape
// or U+2028 and U+2029 escape. It escapes only '"', '\\', and control bytes
// below 0x20. It copies every other byte verbatim. It also copies bytes that
// are not valid UTF-8.
func appendJSONStringRaw(dst []byte, s []byte) []byte {
	n := len(s)
	if n == 0 {
		return append(dst, '"', '"')
	}
	if !rawEscapePresent(unsafe.Pointer(unsafe.SliceData(s)), n) {
		dst = append(dst, '"')
		dst = append(dst, s...)
		return append(dst, '"')
	}
	return appendJSONStringRawEscaped(dst, s)
}

// appendJSONStringRawEscaped is appendJSONStringRaw for a string that has at
// least one byte that needs an escape.
func appendJSONStringRawEscaped(dst []byte, s []byte) []byte {
	dst = append(dst, '"')
	run := 0
	i := 0
	for i+8 <= len(s) {
		w := number.LoadLittle64(unsafe.Pointer(&s[i]))
		m := fastEscapeMaskWord(w)
		if m == 0 {
			i += 8
			continue
		}
		i += bits.TrailingZeros64(m) >> 3
		dst = append(dst, s[run:i]...)
		dst = appendEscapedByte(dst, s[i], false)
		i++
		run = i
	}
	for i < len(s) {
		if c := s[i]; c < 0x20 || c == '"' || c == '\\' {
			dst = append(dst, s[run:i]...)
			dst = appendEscapedByte(dst, c, false)
			run = i + 1
		}
		i++
	}
	if run < len(s) {
		dst = append(dst, s[run:]...)
	}
	return append(dst, '"')
}

// appendJSONStringRawString is appendJSONStringRaw for a string without a
// copy into a byte slice first.
func appendJSONStringRawString(dst []byte, s string) []byte {
	n := len(s)
	if n == 0 {
		return append(dst, '"', '"')
	}
	if !rawEscapePresent(unsafe.Pointer(unsafe.StringData(s)), n) {
		dst = append(dst, '"')
		dst = append(dst, s...)
		return append(dst, '"')
	}
	return appendJSONStringRawEscaped(dst, unsafe.Slice(unsafe.StringData(s), n))
}

// writeStringRaw writes s as a quoted JSON string in fast mode. Strings
// without a byte that needs an escape go directly into the buffer with the
// same word scheme as writeString. The code does not check HTML or U+2028
// and U+2029 here.
func (o *marshalOut) writeStringRaw(s string) {
	n := len(s)
	if n == 0 {
		if !o.ensureSlack(2) {
			return
		}
		m := len(o.buf)
		o.buf = o.buf[:m+2]
		base := unsafe.Add(unsafe.Pointer(unsafe.SliceData(o.buf)), m)
		number.PutLittle16(base, 0x2222)
		return
	}
	if !o.ensureSlack(n + 2) {
		return
	}
	m := len(o.buf)
	dst := unsafe.Add(unsafe.Pointer(unsafe.SliceData(o.buf)), m)
	src := unsafe.Pointer(unsafe.StringData(s))
	if n <= 32 {
		switch {
		case n >= 8 && n <= 16:
			w0 := number.LoadLittle64(src)
			w1 := number.LoadLittle64(unsafe.Add(src, n-8))
			if fastEscapeMaskWord(w0)|fastEscapeMaskWord(w1) == 0 {
				*(*byte)(dst) = '"'
				q := unsafe.Add(dst, 1)
				number.PutLittle64(q, w0)
				number.PutLittle64(unsafe.Add(q, n-8), w1)
				*(*byte)(unsafe.Add(dst, n+1)) = '"'
				o.buf = o.buf[:m+n+2]
				return
			}
		case n >= 16:
			w0 := number.LoadLittle64(src)
			w1 := number.LoadLittle64(unsafe.Add(src, 8))
			w2 := number.LoadLittle64(unsafe.Add(src, n-16))
			w3 := number.LoadLittle64(unsafe.Add(src, n-8))
			if fastEscapeMaskWord(w0)|fastEscapeMaskWord(w1)|
				fastEscapeMaskWord(w2)|fastEscapeMaskWord(w3) == 0 {
				*(*byte)(dst) = '"'
				q := unsafe.Add(dst, 1)
				number.PutLittle64(q, w0)
				number.PutLittle64(unsafe.Add(q, 8), w1)
				number.PutLittle64(unsafe.Add(q, n-16), w2)
				number.PutLittle64(unsafe.Add(q, n-8), w3)
				*(*byte)(unsafe.Add(dst, n+1)) = '"'
				o.buf = o.buf[:m+n+2]
				return
			}
		case n >= 4:
			l0 := number.LoadLittle32(src)
			l1 := number.LoadLittle32(unsafe.Add(src, n-4))
			w := uint64(l0) | uint64(l1)<<32
			if fastEscapeMaskWord(w) == 0 {
				*(*byte)(dst) = '"'
				q := unsafe.Add(dst, 1)
				number.PutLittle32(q, l0)
				number.PutLittle32(unsafe.Add(q, n-4), l1)
				*(*byte)(unsafe.Add(dst, n+1)) = '"'
				o.buf = o.buf[:m+n+2]
				return
			}
		default:
			if !rawEscapePresent(src, n) {
				*(*byte)(dst) = '"'
				q := unsafe.Add(dst, 1)
				for i := range n {
					*(*byte)(unsafe.Add(q, i)) = *(*byte)(unsafe.Add(src, i))
				}
				*(*byte)(unsafe.Add(dst, n+1)) = '"'
				o.buf = o.buf[:m+n+2]
				return
			}
		}
		o.buf = appendJSONStringRawEscaped(o.buf[:m], unsafe.Slice((*byte)(src), n))
		return
	}
	i := 0
	for ; i+8 <= n; i += 8 {
		w := number.LoadLittle64(unsafe.Add(src, i))
		if fastEscapeMaskWord(w) != 0 {
			o.buf = appendJSONStringRawEscaped(o.buf[:m], unsafe.Slice((*byte)(src), n))
			return
		}
		number.PutLittle64(unsafe.Add(dst, 1+i), w)
	}
	if i < n {
		w := number.LoadLittle64(unsafe.Add(src, n-8))
		if fastEscapeMaskWord(w) != 0 {
			o.buf = appendJSONStringRawEscaped(o.buf[:m], unsafe.Slice((*byte)(src), n))
			return
		}
		number.PutLittle64(unsafe.Add(dst, 1+n-8), w)
	}
	*(*byte)(dst) = '"'
	*(*byte)(unsafe.Add(dst, n+1)) = '"'
	o.buf = o.buf[:m+n+2]
}

// marshalStringSliceRaw encodes a string slice with raw string escaping.
func marshalStringSliceRaw(dst []byte, data []string) ([]byte, error) {
	if len(data) == 0 {
		return append(dst, '[', ']'), nil
	}
	dst = append(dst, '[')
	for i, s := range data {
		if i != 0 {
			dst = append(dst, ',')
		}
		dst = appendJSONStringRawString(dst, s)
	}
	return append(dst, ']'), nil
}
