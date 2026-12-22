package builder

import (
	"encoding/binary"
	"math/bits"
	"unsafe"

	"github.com/sleepingeight/sj/internal/number"
	"github.com/sleepingeight/sj/internal/stage1"
	sjstrings "github.com/sleepingeight/sj/internal/strings"
)

// hasEscapeWord reports '"', '\\', or a control byte below 0x20 in w by
// setting 0x80 in the matching byte lanes. A lane next to a match can be set
// too, so callers that need exact positions use stage1.HasEscapeWord. The
// single-expression form is cheaper than composing stage1's per-class masks
// in the builder's hot boolean checks.
func hasEscapeWord(w uint64) uint64 {
	const (
		ones  = 0x0101010101010101
		highs = 0x8080808080808080
	)
	q := w ^ (ones * '"')
	b := w ^ (ones * '\\')
	v := w & (ones * 0xe0)
	ctrl := ^(((v & (ones * 0x7f)) + (ones * 0x7f)) | v) & highs
	return (((q - ones) & ^q) | ((b - ones) & ^b) | ctrl) & highs
}

func jsonStringEncodedSize(s []byte) int {
	n := 2
	i := 0
	for i+8 <= len(s) {
		if hasEscapeWord(binary.LittleEndian.Uint64(s[i:i+8])) == 0 {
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
			if hasEscapeWord(w0)|hasEscapeWord(w1) != 0 {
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
			if hasEscapeWord(w) != 0 {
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
		if hasEscapeWord(w0)|hasEscapeWord(w1)|hasEscapeWord(w2) != 0 {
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
	if hasEscapeWord(
		w0,
	)|hasEscapeWord(
		w1,
	)|hasEscapeWord(
		w2,
	)|hasEscapeWord(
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
			if hasEscapeWord(w0)|hasEscapeWord(w1) == 0 {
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
			if hasEscapeWord(w) == 0 {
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

// appendPlainShortOne tries to write a plain string of length <= 16 at
// base+p and returns the new p when successful.
func appendPlainShortOne(base unsafe.Pointer, p int, s string) (int, bool) {
	l := len(s)
	src := unsafe.Pointer(unsafe.StringData(s))
	basep := unsafe.Add(base, p)
	switch {
	case l >= 8:
		w0 := number.LoadLittle64(src)
		w1 := number.LoadLittle64(unsafe.Add(src, l-8))
		if hasEscapeWord(w0)|hasEscapeWord(w1) != 0 {
			return p, false
		}
		*(*byte)(basep) = '"'
		q := unsafe.Add(basep, 1)
		number.PutLittle64(q, w0)
		number.PutLittle64(unsafe.Add(q, l-8), w1)
		*(*byte)(unsafe.Add(basep, l+1)) = '"'
		return p + l + 2, true
	case l >= 4:
		l0 := number.LoadLittle32(src)
		l1 := number.LoadLittle32(unsafe.Add(src, l-4))
		w := uint64(l0) | uint64(l1)<<32
		if hasEscapeWord(w) != 0 {
			return p, false
		}
		*(*byte)(basep) = '"'
		q := unsafe.Add(basep, 1)
		number.PutLittle32(q, l0)
		number.PutLittle32(unsafe.Add(q, l-4), l1)
		*(*byte)(unsafe.Add(basep, l+1)) = '"'
		return p + l + 2, true
	default:
		for k := range l {
			c := *(*byte)(unsafe.Add(src, k))
			if c == '"' || c == '\\' || c < 0x20 {
				return p, false
			}
		}
		*(*byte)(basep) = '"'
		q := unsafe.Add(basep, 1)
		for k := range l {
			*(*byte)(unsafe.Add(q, k)) = *(*byte)(unsafe.Add(src, k))
		}
		*(*byte)(unsafe.Add(basep, l+1)) = '"'
		return p + l + 2, true
	}
}

// appendPlainShortArray writes an array of strings, each at most 32 bytes,
// into the capacity reserved by appendJSONStringArray. Plain elements use
// word-sized loads and stores. Elements with escapes take a scalar loop
// drawing on the reserved escape allowance. It returns false if the spare
// capacity or the allowance runs out, and the caller then uses the general
// writer.
func appendPlainShortArray(dst []byte, values []string, p, extra int) ([]byte, bool) {
	base := unsafe.Pointer(unsafe.SliceData(dst))
	startP := p
	if len(values) == 0 {
		*(*byte)(unsafe.Add(base, p)) = '['
		*(*byte)(unsafe.Add(base, p+1)) = ']'
		return dst[:p+2], true
	}
	for _, s := range values {
		l := len(s)
		*(*byte)(unsafe.Add(base, p)) = ','
		p++
		if l == 0 {
			*(*byte)(unsafe.Add(base, p+0)) = '"'
			*(*byte)(unsafe.Add(base, p+1)) = '"'
			p += 2
			continue
		}
		src := unsafe.Pointer(unsafe.StringData(s))
		basep := unsafe.Add(base, p)
		switch {
		case l <= 16:
			switch {
			case l >= 8:
				w0 := number.LoadLittle64(src)
				w1 := number.LoadLittle64(unsafe.Add(src, l-8))
				if hasEscapeWord(w0)|hasEscapeWord(w1) == 0 {
					*(*byte)(basep) = '"'
					q := unsafe.Add(basep, 1)
					number.PutLittle64(q, w0)
					number.PutLittle64(unsafe.Add(q, l-8), w1)
					*(*byte)(unsafe.Add(basep, l+1)) = '"'
					p += l + 2
					continue
				}
			case l >= 4:
				l0 := number.LoadLittle32(src)
				l1 := number.LoadLittle32(unsafe.Add(src, l-4))
				w := uint64(l0) | uint64(l1)<<32
				if hasEscapeWord(w) == 0 {
					*(*byte)(basep) = '"'
					q := unsafe.Add(basep, 1)
					number.PutLittle32(q, l0)
					number.PutLittle32(unsafe.Add(q, l-4), l1)
					*(*byte)(unsafe.Add(basep, l+1)) = '"'
					p += l + 2
					continue
				}
			default:
				plain := true
				for k := range l {
					c := *(*byte)(unsafe.Add(src, k))
					if c == '"' || c == '\\' || c < 0x20 {
						plain = false
						break
					}
				}
				if plain {
					*(*byte)(basep) = '"'
					q := unsafe.Add(basep, 1)
					for k := range l {
						*(*byte)(unsafe.Add(q, k)) = *(*byte)(unsafe.Add(src, k))
					}
					*(*byte)(unsafe.Add(basep, l+1)) = '"'
					p += l + 2
					continue
				}
			}
		case l <= 24:
			w0 := number.LoadLittle64(src)
			w1 := number.LoadLittle64(unsafe.Add(src, 8))
			w2 := number.LoadLittle64(unsafe.Add(src, l-8))
			if hasEscapeWord(w0)|hasEscapeWord(w1)|hasEscapeWord(w2) == 0 {
				*(*byte)(basep) = '"'
				q := unsafe.Add(basep, 1)
				number.PutLittle64(q, w0)
				number.PutLittle64(unsafe.Add(q, 8), w1)
				number.PutLittle64(unsafe.Add(q, l-8), w2)
				*(*byte)(unsafe.Add(basep, l+1)) = '"'
				p += l + 2
				continue
			}
		default:
			w0 := number.LoadLittle64(src)
			w1 := number.LoadLittle64(unsafe.Add(src, 8))
			w2 := number.LoadLittle64(unsafe.Add(src, l-16))
			w3 := number.LoadLittle64(unsafe.Add(src, l-8))
			if hasEscapeWord(
				w0,
			)|hasEscapeWord(
				w1,
			)|hasEscapeWord(
				w2,
			)|hasEscapeWord(
				w3,
			) == 0 {
				*(*byte)(basep) = '"'
				q := unsafe.Add(basep, 1)
				number.PutLittle64(q, w0)
				number.PutLittle64(unsafe.Add(q, 8), w1)
				number.PutLittle64(unsafe.Add(q, l-16), w2)
				number.PutLittle64(unsafe.Add(q, l-8), w3)
				*(*byte)(unsafe.Add(basep, l+1)) = '"'
				p += l + 2
				continue
			}
		}
		if p+6*l+2 > cap(dst) {
			return dst, false
		}
		elemStart := p
		*(*byte)(unsafe.Add(base, p)) = '"'
		p++
		for k := range l {
			c := *(*byte)(unsafe.Add(src, k))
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
		p++
		delta := (p - elemStart) - (l + 2)
		if delta > extra {
			return dst, false
		}
		extra -= delta
	}
	*(*byte)(unsafe.Add(base, startP)) = '['
	*(*byte)(unsafe.Add(base, p)) = ']'
	return dst[:p+1], true
}

// appendPlainLongArray writes an array of plain strings, each longer than
// 32 bytes, into the capacity reserved by appendJSONStringArray. An escape
// makes it return false and the caller uses the general writer.
//
//nolint:unused // used by the amd64 and fallback long-array seams.
func appendPlainLongArray(dst []byte, values []string, p int) ([]byte, bool) {
	base := unsafe.Pointer(unsafe.SliceData(dst))
	*(*byte)(unsafe.Add(base, p)) = '['
	p++
	for i := range values {
		s := values[i]
		l := len(s)
		if i != 0 {
			*(*byte)(unsafe.Add(base, p)) = ','
			p++
		}
		src := unsafe.Pointer(unsafe.StringData(s))
		basep := unsafe.Add(base, p)
		*(*byte)(basep) = '"'
		*(*byte)(unsafe.Add(basep, l+1)) = '"'
		k := escapePlainRunPtr(src, unsafe.Add(basep, 1), l)
		if k != l {
			if k < l&^15 {
				return dst, false
			}
			q := unsafe.Add(basep, 1)
			for off := k; off < l; off++ {
				c := *(*byte)(unsafe.Add(src, off))
				if c == '"' || c == '\\' || c < 0x20 {
					return dst, false
				}
				*(*byte)(unsafe.Add(q, off)) = c
			}
		}
		p += l + 2
	}
	*(*byte)(unsafe.Add(base, p)) = ']'
	return dst[:p+1], true
}

// appendJSONStringArray appends values as a JSON array of quoted, escaped
// strings. It reserves the unescaped size plus a small escape allowance once,
// then checks capacity per element after an escaped element has grown the
// buffer. ok is false on length overflow.
func appendJSONStringArray(dst []byte, values []string) ([]byte, bool) {
	start := len(dst)
	count := len(values)
	const maxInt = int(^uint(0) >> 1)
	if count > (maxInt-2)/3 {
		return dst, false
	}
	total := 2 + 3*count
	longCount := 0
	for _, s := range values {
		l := len(s)
		if l > maxInt-total {
			return dst, false
		}
		longCount += number.BoolToInt(l > 32)
		total += l
	}
	allShort := count > 0 && longCount == 0
	allLong := count > 0 && longCount == count
	slack := total / 16
	if total > maxInt-slack {
		return dst, false
	}
	reserve := total + slack
	if allLong {
		// The plain long writer fills exactly the unescaped array length.
		// Escapes fall back to the general writer, which grows as needed.
		reserve = total
	}
	if cap(dst)-start < reserve {
		dst = number.GrowBytes(dst, reserve)
	}
	if allShort {
		if out, ok := appendPlainShortArray(dst, values, start, slack+1); ok {
			return out, true
		}
	} else if allLong {
		if out, ok := tryPlainLongArray(dst, values, start); ok {
			return out, true
		}
	}
	p := start
	base := unsafe.Pointer(unsafe.SliceData(dst))
	capTotal := cap(dst)
	*(*byte)(unsafe.Add(base, p)) = '['
	p++
	dirty := false
	for i := range values {
		s := values[i]
		l := len(s)
		if dirty {
			need := l + 3
			if i != 0 {
				need++
			}
			if capTotal-p < need {
				dst = number.GrowBytes(dst[:p], need)
				base = unsafe.Pointer(unsafe.SliceData(dst))
				capTotal = cap(dst)
			}
		}
		if i != 0 {
			*(*byte)(unsafe.Add(base, p)) = ','
			p++
		}
		if l == 0 {
			*(*byte)(unsafe.Add(base, p+0)) = '"'
			*(*byte)(unsafe.Add(base, p+1)) = '"'
			p += 2
			continue
		}
		src := unsafe.Pointer(unsafe.StringData(s))
		if l > 32 {
			elemStart := p
			basep := unsafe.Add(base, p)
			*(*byte)(basep) = '"'
			*(*byte)(unsafe.Add(basep, l+1)) = '"'
			k := escapePlainRunPtr(src, unsafe.Add(basep, 1), l)
			if k == l {
				p += l + 2
				continue
			}
			fullChunks := l &^ 15
			if k >= fullChunks {
				off := k
				q := unsafe.Add(basep, 1)
				for off < l {
					c := *(*byte)(unsafe.Add(src, off))
					if c == '"' || c == '\\' || c < 0x20 {
						break
					}
					*(*byte)(unsafe.Add(q, off)) = c
					off++
				}
				if off == l {
					p += l + 2
					continue
				}
			}
			dst = appendJSONStringLong(dst[:elemStart], unsafe.Slice((*byte)(src), l))
			p = len(dst)
			base = unsafe.Pointer(unsafe.SliceData(dst))
			capTotal = cap(dst)
			dirty = true
			continue
		}
		if l <= 16 {
			if next, ok := appendPlainShortOne(base, p, s); ok {
				p = next
				continue
			}
			dst = appendJSONStringEscapedShort(dst[:p], unsafe.Slice((*byte)(src), l))
			p = len(dst)
			base = unsafe.Pointer(unsafe.SliceData(dst))
			capTotal = cap(dst)
			dirty = true
			continue
		}
		if l <= 24 {
			w0 := number.LoadLittle64(src)
			w1 := number.LoadLittle64(unsafe.Add(src, 8))
			w2 := number.LoadLittle64(unsafe.Add(src, l-8))
			if hasEscapeWord(w0)|hasEscapeWord(w1)|hasEscapeWord(w2) == 0 {
				basep := unsafe.Add(base, p)
				*(*byte)(basep) = '"'
				q := unsafe.Add(basep, 1)
				number.PutLittle64(q, w0)
				number.PutLittle64(unsafe.Add(q, 8), w1)
				number.PutLittle64(unsafe.Add(q, l-8), w2)
				*(*byte)(unsafe.Add(basep, l+1)) = '"'
				p += l + 2
				continue
			}
			dst = appendJSONStringLong(dst[:p], unsafe.Slice((*byte)(src), l))
			p = len(dst)
			base = unsafe.Pointer(unsafe.SliceData(dst))
			capTotal = cap(dst)
			dirty = true
			continue
		}
		if writePlainQuoted(unsafe.Add(base, p), src, l) {
			p += l + 2
			continue
		}
		dst = appendJSONStringLong(dst[:p], unsafe.Slice((*byte)(src), l))
		p = len(dst)
		base = unsafe.Pointer(unsafe.SliceData(dst))
		capTotal = cap(dst)
		dirty = true
	}
	if p >= capTotal {
		dst = number.GrowBytes(dst[:p], 1)
		base = unsafe.Pointer(unsafe.SliceData(dst))
	}
	*(*byte)(unsafe.Add(base, p)) = ']'
	return dst[:p+1], true
}

func escapePlainRunPtr(src unsafe.Pointer, dst unsafe.Pointer, n int) int {
	return sjstrings.EscapePlainRun(
		unsafe.Slice((*byte)(src), n),
		unsafe.Slice((*byte)(dst), n),
	)
}

// appendJSONString appends a quoted, escaped JSON string. Plain strings up
// to 32 bytes use word-at-a-time detection and overlapping stores. Longer
// strings use the escape kernel, and the escaped fallback is out of line.
func appendJSONString(dst []byte, s []byte) []byte {
	n := len(s)
	if n == 0 {
		return appendJSONStringEmpty(dst)
	}
	if n <= 32 {
		if cap(dst)-len(dst) < n+2 {
			dst = number.GrowBytes(dst, n+2)
		}
		m := len(dst)
		dst = dst[:m+n+2]
		base := unsafe.Pointer(unsafe.SliceData(dst))
		if writePlainQuoted(unsafe.Add(base, m), unsafe.Pointer(unsafe.SliceData(s)), n) {
			return dst
		}
		if n <= 16 {
			return appendJSONStringEscapedShort(dst[:m], s)
		}
		return appendJSONStringLong(dst[:m], s)
	}
	return appendJSONStringLong(dst, s)
}
