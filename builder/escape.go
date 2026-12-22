package builder

import (
	"encoding/binary"
	"math/bits"
	"unsafe"

	"github.com/sleepingeight/sj/internal/number"
	"github.com/sleepingeight/sj/internal/stage1"
	sjstrings "github.com/sleepingeight/sj/internal/strings"
)

func jsonStringEncodedSize(s []byte) int {
	n := 2
	i := 0
	for i+8 <= len(s) {
		if stage1.HasEscapeWord(binary.LittleEndian.Uint64(s[i:i+8])) == 0 {
			n += 8
			i += 8
			continue
		}
		for end := i + 8; i < end; i++ {
			c := s[i]
			switch {
			case c == '"' || c == '\\':
				n += 2
			case c < 0x20:
				if c == '\b' || c == '\f' || c == '\n' || c == '\r' || c == '\t' {
					n += 2
				} else {
					n += 6
				}
			default:
				n++
			}
		}
	}
	for ; i < len(s); i++ {
		c := s[i]
		switch {
		case c == '"' || c == '\\':
			n += 2
		case c < 0x20:
			if c == '\b' || c == '\f' || c == '\n' || c == '\r' || c == '\t' {
				n += 2
			} else {
				n += 6
			}
		default:
			n++
		}
	}
	return n
}

// writePlainQuoted writes s (length 1..32) quoted and unescaped at p when it
// contains no quote, backslash or control byte. p must have room for n+2
// bytes. It returns false without writing when an escape is present.
func writePlainQuoted(p unsafe.Pointer, src unsafe.Pointer, n int) bool {
	if n <= 16 {
		switch {
		case n >= 8:
			w0 := number.LoadLittle64(src)
			w1 := number.LoadLittle64(unsafe.Add(src, n-8))
			if stage1.HasEscapeWord(w0)|stage1.HasEscapeWord(w1) != 0 {
				return false
			}
			*(*byte)(p) = '"'
			q := unsafe.Add(p, 1)
			number.PutLittle64(q, w0)
			number.PutLittle64(unsafe.Add(q, n-8), w1)
			*(*byte)(unsafe.Add(p, n+1)) = '"'
			return true
		case n >= 4:
			l0 := number.LoadLittle32(src)
			l1 := number.LoadLittle32(unsafe.Add(src, n-4))
			w := uint64(l0) | uint64(l1)<<32
			if stage1.HasEscapeWord(w) != 0 {
				return false
			}
			*(*byte)(p) = '"'
			q := unsafe.Add(p, 1)
			number.PutLittle32(q, l0)
			number.PutLittle32(unsafe.Add(q, n-4), l1)
			*(*byte)(unsafe.Add(p, n+1)) = '"'
			return true
		default:
			for i := range n {
				c := *(*byte)(unsafe.Add(src, i))
				if c == '"' || c == '\\' || c < 0x20 {
					return false
				}
			}
			*(*byte)(p) = '"'
			q := unsafe.Add(p, 1)
			for i := range n {
				*(*byte)(unsafe.Add(q, i)) = *(*byte)(unsafe.Add(src, i))
			}
			*(*byte)(unsafe.Add(p, n+1)) = '"'
			return true
		}
	}
	w0 := number.LoadLittle64(src)
	w1 := number.LoadLittle64(unsafe.Add(src, 8))
	if n <= 24 {
		w2 := number.LoadLittle64(unsafe.Add(src, n-8))
		if stage1.HasEscapeWord(w0)|stage1.HasEscapeWord(w1)|stage1.HasEscapeWord(w2) != 0 {
			return false
		}
		*(*byte)(p) = '"'
		q := unsafe.Add(p, 1)
		number.PutLittle64(q, w0)
		number.PutLittle64(unsafe.Add(q, 8), w1)
		number.PutLittle64(unsafe.Add(q, n-8), w2)
		*(*byte)(unsafe.Add(p, n+1)) = '"'
		return true
	}
	w2 := number.LoadLittle64(unsafe.Add(src, n-16))
	w3 := number.LoadLittle64(unsafe.Add(src, n-8))
	if stage1.HasEscapeWord(
		w0,
	)|stage1.HasEscapeWord(
		w1,
	)|stage1.HasEscapeWord(
		w2,
	)|stage1.HasEscapeWord(
		w3,
	) != 0 {
		return false
	}
	*(*byte)(p) = '"'
	q := unsafe.Add(p, 1)
	number.PutLittle64(q, w0)
	number.PutLittle64(unsafe.Add(q, 8), w1)
	number.PutLittle64(unsafe.Add(q, n-16), w2)
	number.PutLittle64(unsafe.Add(q, n-8), w3)
	*(*byte)(unsafe.Add(p, n+1)) = '"'
	return true
}

func appendJSONStringEmpty(dst []byte) []byte {
	if cap(dst)-len(dst) < 2 {
		dst = number.GrowBytes(dst, 2)
	}
	m := len(dst)
	dst = dst[:m+2]
	p := unsafe.Add(unsafe.Pointer(unsafe.SliceData(dst)), m)
	*(*byte)(p) = '"'
	*(*byte)(unsafe.Add(p, 1)) = '"'
	return dst
}

// appendJSONStringString is appendJSONString for a string value. Plain
// strings up to 16 bytes stay in this function so the common builder key and
// value cases make one call.
func appendJSONStringString(dst []byte, s string) []byte {
	n := len(s)
	if n <= 16 {
		if n == 0 {
			return appendJSONStringEmpty(dst)
		}
		if cap(dst)-len(dst) < n+2 {
			dst = number.GrowBytes(dst, n+2)
		}
		m := len(dst)
		dst = dst[:m+n+2]
		src := unsafe.Pointer(unsafe.StringData(s))
		base := unsafe.Add(unsafe.Pointer(unsafe.SliceData(dst)), m)
		switch {
		case n >= 8:
			w0 := number.LoadLittle64(src)
			w1 := number.LoadLittle64(unsafe.Add(src, n-8))
			if stage1.HasEscapeWord(w0)|stage1.HasEscapeWord(w1) == 0 {
				*(*byte)(base) = '"'
				q := unsafe.Add(base, 1)
				number.PutLittle64(q, w0)
				number.PutLittle64(unsafe.Add(q, n-8), w1)
				*(*byte)(unsafe.Add(base, n+1)) = '"'
				return dst
			}
		case n >= 4:
			l0 := number.LoadLittle32(src)
			l1 := number.LoadLittle32(unsafe.Add(src, n-4))
			w := uint64(l0) | uint64(l1)<<32
			if stage1.HasEscapeWord(w) == 0 {
				*(*byte)(base) = '"'
				q := unsafe.Add(base, 1)
				number.PutLittle32(q, l0)
				number.PutLittle32(unsafe.Add(q, n-4), l1)
				*(*byte)(unsafe.Add(base, n+1)) = '"'
				return dst
			}
		default:
			plain := true
			for i := range n {
				c := *(*byte)(unsafe.Add(src, i))
				if c == '"' || c == '\\' || c < 0x20 {
					plain = false
					break
				}
			}
			if plain {
				*(*byte)(base) = '"'
				q := unsafe.Add(base, 1)
				for i := range n {
					*(*byte)(unsafe.Add(q, i)) = *(*byte)(unsafe.Add(src, i))
				}
				*(*byte)(unsafe.Add(base, n+1)) = '"'
				return dst
			}
		}
		return appendJSONStringEscapedShort(dst[:m], unsafe.Slice(unsafe.StringData(s), n))
	}
	return appendJSONStringStringBig(dst, s)
}

// appendJSONStringStringBig handles string values longer than 16 bytes.
func appendJSONStringStringBig(dst []byte, s string) []byte {
	n := len(s)
	if n <= 32 {
		if cap(dst)-len(dst) < n+2 {
			dst = number.GrowBytes(dst, n+2)
		}
		m := len(dst)
		dst = dst[:m+n+2]
		base := unsafe.Pointer(unsafe.SliceData(dst))
		if writePlainQuoted(unsafe.Add(base, m), unsafe.Pointer(unsafe.StringData(s)), n) {
			return dst
		}
		return appendJSONStringLong(dst[:m], unsafe.Slice(unsafe.StringData(s), n))
	}
	return appendJSONStringLong(dst, unsafe.Slice(unsafe.StringData(s), n))
}

// copyPlainRun copies run plain bytes from src to dst. It never reads or
// writes outside the run. Runs shorter than 4 bytes use scalar stores.
func copyPlainRun(dst unsafe.Pointer, src unsafe.Pointer, run int) {
	switch {
	case run >= 8:
		number.PutLittle64(dst, number.LoadLittle64(src))
		number.PutLittle64(unsafe.Add(dst, run-8), number.LoadLittle64(unsafe.Add(src, run-8)))
	case run >= 4:
		number.PutLittle32(dst, number.LoadLittle32(src))
		number.PutLittle32(unsafe.Add(dst, run-4), number.LoadLittle32(unsafe.Add(src, run-4)))
	default:
		for i := range run {
			*(*byte)(unsafe.Add(dst, i)) = *(*byte)(unsafe.Add(src, i))
		}
	}
}

// appendJSONStringEscapedShort appends a quoted, escaped string of length
// at most 16. For 8..16 bytes it finds all escapes with one word mask, copies
// the plain runs with overlapping stores, and translates only the escape
// bytes.
func appendJSONStringEscapedShort(dst []byte, s []byte) []byte {
	n := len(s)
	m := len(dst)
	if cap(dst)-m < 6*n+2 {
		dst = number.GrowBytes(dst, 6*n+2)
	}
	dst = dst[:m+6*n+2]
	base := unsafe.Pointer(unsafe.SliceData(dst))
	src := unsafe.Pointer(unsafe.SliceData(s))
	*(*byte)(unsafe.Add(base, m)) = '"'
	out := m + 1
	if n < 8 {
		p := out
		for _, c := range s {
			if c >= 0x20 && c != '"' && c != '\\' {
				*(*byte)(unsafe.Add(base, p)) = c
				p++
				continue
			}
			switch c {
			case '"':
				*(*byte)(unsafe.Add(base, p)) = '\\'
				*(*byte)(unsafe.Add(base, p+1)) = '"'
				p += 2
			case '\\':
				*(*byte)(unsafe.Add(base, p)) = '\\'
				*(*byte)(unsafe.Add(base, p+1)) = '\\'
				p += 2
			case '\n':
				*(*byte)(unsafe.Add(base, p)) = '\\'
				*(*byte)(unsafe.Add(base, p+1)) = 'n'
				p += 2
			case '\r':
				*(*byte)(unsafe.Add(base, p)) = '\\'
				*(*byte)(unsafe.Add(base, p+1)) = 'r'
				p += 2
			case '\t':
				*(*byte)(unsafe.Add(base, p)) = '\\'
				*(*byte)(unsafe.Add(base, p+1)) = 't'
				p += 2
			case '\b':
				*(*byte)(unsafe.Add(base, p)) = '\\'
				*(*byte)(unsafe.Add(base, p+1)) = 'b'
				p += 2
			case '\f':
				*(*byte)(unsafe.Add(base, p)) = '\\'
				*(*byte)(unsafe.Add(base, p+1)) = 'f'
				p += 2
			default:
				*(*byte)(unsafe.Add(base, p)) = '\\'
				*(*byte)(unsafe.Add(base, p+1)) = 'u'
				*(*byte)(unsafe.Add(base, p+2)) = '0'
				*(*byte)(unsafe.Add(base, p+3)) = '0'
				*(*byte)(unsafe.Add(base, p+4)) = hexDigit(c >> 4)
				*(*byte)(unsafe.Add(base, p+5)) = hexDigit(c & 15)
				p += 6
			}
		}
		*(*byte)(unsafe.Add(base, p)) = '"'
		return dst[:p+1]
	}
	mask := uint64(stage1.GatherBits(stage1.HasEscapeWord(number.LoadLittle64(src))))
	if n > 8 {
		lanes := uint64(
			stage1.GatherBits(stage1.HasEscapeWord(number.LoadLittle64(unsafe.Add(src, n-8)))),
		)
		mask |= (lanes >> uint(16-n)) << 8
	}
	pos := 0
	for mask != 0 {
		next := bits.TrailingZeros64(mask)
		if next > pos {
			run := next - pos
			copyPlainRun(unsafe.Add(base, out), unsafe.Add(src, pos), run)
			out += run
		}
		c := *(*byte)(unsafe.Add(src, next))
		switch c {
		case '"':
			*(*byte)(unsafe.Add(base, out)) = '\\'
			*(*byte)(unsafe.Add(base, out+1)) = '"'
			out += 2
		case '\\':
			*(*byte)(unsafe.Add(base, out)) = '\\'
			*(*byte)(unsafe.Add(base, out+1)) = '\\'
			out += 2
		case '\n':
			*(*byte)(unsafe.Add(base, out)) = '\\'
			*(*byte)(unsafe.Add(base, out+1)) = 'n'
			out += 2
		case '\r':
			*(*byte)(unsafe.Add(base, out)) = '\\'
			*(*byte)(unsafe.Add(base, out+1)) = 'r'
			out += 2
		case '\t':
			*(*byte)(unsafe.Add(base, out)) = '\\'
			*(*byte)(unsafe.Add(base, out+1)) = 't'
			out += 2
		case '\b':
			*(*byte)(unsafe.Add(base, out)) = '\\'
			*(*byte)(unsafe.Add(base, out+1)) = 'b'
			out += 2
		case '\f':
			*(*byte)(unsafe.Add(base, out)) = '\\'
			*(*byte)(unsafe.Add(base, out+1)) = 'f'
			out += 2
		default:
			*(*byte)(unsafe.Add(base, out)) = '\\'
			*(*byte)(unsafe.Add(base, out+1)) = 'u'
			*(*byte)(unsafe.Add(base, out+2)) = '0'
			*(*byte)(unsafe.Add(base, out+3)) = '0'
			*(*byte)(unsafe.Add(base, out+4)) = hexDigit(c >> 4)
			*(*byte)(unsafe.Add(base, out+5)) = hexDigit(c & 15)
			out += 6
		}
		pos = next + 1
		mask &= mask - 1
	}
	if pos < n {
		copyPlainRun(unsafe.Add(base, out), unsafe.Add(src, pos), n-pos)
		out += n - pos
	}
	*(*byte)(unsafe.Add(base, out)) = '"'
	return dst[:out+1]
}

// appendJSONStringLong appends a quoted, escaped string of length at least
// 17. Plain runs use the escape kernel. Escapes and the tail use the byte
// switch.
func appendJSONStringLong(dst []byte, s []byte) []byte {
	n := len(s)
	encoded := jsonStringEncodedSize(s)
	if cap(dst)-len(dst) < encoded {
		dst = number.GrowBytes(dst, encoded)
	}
	m := len(dst)
	dst = dst[:m+n+2]
	base := unsafe.Pointer(unsafe.SliceData(dst))
	*(*byte)(unsafe.Add(base, m)) = '"'
	dst = dst[:m+1]
	low := 0
	for len(s) >= 16 {
		k := sjstrings.EscapePlainRun(s, dst[len(dst):cap(dst)])
		dst = dst[:len(dst)+k]
		s = s[k:]
		if k >= 4 {
			low = 0
			continue
		}
		low++
		if low >= 3 {
			break
		}
		if k > 0 {
			continue
		}
		c := s[0]
		switch c {
		case '"':
			dst = append(dst, '\\', '"')
		case '\\':
			dst = append(dst, '\\', '\\')
		case '\n':
			dst = append(dst, '\\', 'n')
		case '\r':
			dst = append(dst, '\\', 'r')
		case '\t':
			dst = append(dst, '\\', 't')
		case '\b':
			dst = append(dst, '\\', 'b')
		case '\f':
			dst = append(dst, '\\', 'f')
		default:
			dst = append(dst, '\\', 'u', '0', '0', hexDigit(c>>4), hexDigit(c&15))
		}
		s = s[1:]
	}
	for _, c := range s {
		if c >= 0x20 && c != '"' && c != '\\' {
			dst = append(dst, c)
			continue
		}
		switch c {
		case '"':
			dst = append(dst, '\\', '"')
		case '\\':
			dst = append(dst, '\\', '\\')
		case '\n':
			dst = append(dst, '\\', 'n')
		case '\r':
			dst = append(dst, '\\', 'r')
		case '\t':
			dst = append(dst, '\\', 't')
		case '\b':
			dst = append(dst, '\\', 'b')
		case '\f':
			dst = append(dst, '\\', 'f')
		default:
			if c < 0x20 {
				dst = append(dst, '\\', 'u', '0', '0', hexDigit(c>>4), hexDigit(c&15))
			} else {
				dst = append(dst, c)
			}
		}
	}
	return append(dst, '"')
}

func hexDigit(v byte) byte {
	if v < 10 {
		return '0' + v
	}
	return 'a' + v - 10
}
