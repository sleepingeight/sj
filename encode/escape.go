package encode

import (
	"math/bits"
	"unsafe"

	"github.com/sleepingeight/sj/internal/number"
	"github.com/sleepingeight/sj/internal/scan"
	sjutf8 "github.com/sleepingeight/sj/internal/utf8"
)

// validUTF8Bytes reports whether the n bytes at p are valid UTF-8.
func validUTF8Bytes(p unsafe.Pointer, n int) bool {
	return sjutf8.Valid(unsafe.Slice((*byte)(p), n))
}

// sanitizeUTF8Bytes returns s unchanged when it is valid UTF-8. Otherwise it
// returns a copy with each invalid byte replaced by U+FFFD, which is what the
// JSON string encoders emit for Go string content.
func sanitizeUTF8Bytes(s []byte) []byte {
	if len(s) == 0 || sjutf8.Valid(s) {
		return s
	}
	return sjutf8.AppendReplaceInvalid(make([]byte, 0, len(s)+8), s)
}

// sanitizeUTF8String is sanitizeUTF8Bytes for a string.
func sanitizeUTF8String(s string) string {
	if len(s) == 0 || sjutf8.ValidString(s) {
		return s
	}
	return sjutf8.ReplaceInvalid(s)
}

const (
	swarOnes   = 0x0101010101010101
	swarSevens = 0x7f7f7f7f7f7f7f7f
	swarHighs  = 0x8080808080808080
)

// hasEscapeWord reports ASCII bytes that need attention in w. It sets 0x80
// in the byte lanes of '"', '\\', a control byte below 0x20, '<', '>', and
// '&'. It reports no other byte. It does not report bytes at or above
// 0x80. A lane above a match can also be set, but the lowest set lane is
// always a real match. Callers that need exact positions use escapeMaskWord
// or asciiEscapeMaskWord. The three subtraction terms cost less than one term
// per class in the hot boolean checks of the encoder.
func hasEscapeWord(w uint64) uint64 {
	// Toggle bit 1, then clear bit 2 to map '"' (0x22) and '&' (0x26) both to
	// 0x20. The subtraction of '!' (0x21) then borrows into the high bit for them
	// and for every byte below 0x20.
	quotesAmpCtrl := ((w ^ (swarOnes * 0x02)) &^ (swarOnes * 0x04)) - swarOnes*'!'
	// Set bit 1 to map '<' (0x3c) and '>' (0x3e) both to 0x3e. The same
	// subtraction then borrows for those two bytes only.
	angles := ((w | (swarOnes * 0x02)) ^ (swarOnes * 0x3e)) - swarOnes
	// XOR with the backslash byte and subtract. This borrows only for '\\' (0x5c).
	backslash := (w ^ (swarOnes * 0x5c)) - swarOnes
	return (quotesAmpCtrl | angles | backslash) &^ w & swarHighs
}

// hasByteWord reports whether w contains byte c. The returned mask is
// nonzero exactly when some lane of w equals c. Lanes above a match can
// carry spurious marks from a borrow, so only zero and nonzero are meaningful.
func hasByteWord(w uint64, c byte) uint64 {
	v := w ^ (swarOnes * uint64(c))
	return (v - swarOnes) &^ v & swarHighs
}

// u2028MaskWord returns 0x80 in each byte lane of w that starts a U+2028 or
// U+2029 sequence. nxt holds the bytes that follow w in little-endian order,
// and the mask reads its low two bytes. The lowest set lane is the first
// sequence start because the borrow of the zero-byte probe travels upward
// only from a real match.
func u2028MaskWord(w, nxt uint64) uint64 {
	x0 := w ^ (swarOnes * 0xe2)
	x1 := ((w >> 8) | (nxt << 56)) ^ (swarOnes * 0x80)
	x2 := (((w >> 16) | (nxt << 48)) &^ swarOnes) ^ (swarOnes * 0xa8)
	s := x0 | x1 | x2
	return (s - swarOnes) &^ s & swarHighs
}

// nextWordLow returns the first two bytes of src[pos:] packed into the low
// lanes of a word, zero-padded past the end. u2028MaskWord uses only lanes 0
// and 1.
func nextWordLow(src []byte, pos int) uint64 {
	if pos >= len(src) {
		return 0
	}
	v := uint64(src[pos])
	if pos+1 < len(src) {
		v |= uint64(src[pos+1]) << 8
	}
	return v
}

// eqMaskBytes returns 0x80 in each byte lane of w equal to c.
func eqMaskBytes(w uint64, c byte) uint64 {
	v := w ^ (swarOnes * uint64(c))
	return ^(((v & swarSevens) + swarSevens) | v) & swarHighs
}

// ctrlMaskBytes returns 0x80 in each byte lane of w below 0x20.
func ctrlMaskBytes(w uint64) uint64 {
	v := w & (swarOnes * 0xe0)
	return ^(((v & swarSevens) + swarSevens) | v) & swarHighs
}

// escapeMaskWord returns the exact lane mask of bytes in w that hasEscapeWord
// reports, without cross-lane borrows. It also marks every byte at or above
// 0x80 so the escaped short path can inspect those bytes for U+2028 and U+2029.
func escapeMaskWord(w uint64) uint64 {
	angle := eqMaskBytes(w|(swarOnes*0x02), '>')
	return eqMaskBytes(w, '"') | eqMaskBytes(w, '\\') | eqMaskBytes(w, '&') |
		angle | ctrlMaskBytes(w) | (w & swarHighs)
}

// asciiEscapeMaskWord returns the exact lane mask of ASCII bytes in w that
// need an escape. It marks '"', '\\', a control byte below 0x20, '<', '>' and
// '&'. It does not mark bytes at or above 0x80.
func asciiEscapeMaskWord(w uint64) uint64 {
	angle := eqMaskBytes(w|(swarOnes*0x02), '>')
	return eqMaskBytes(w, '"') | eqMaskBytes(w, '\\') | eqMaskBytes(w, '&') |
		angle | ctrlMaskBytes(w)
}

// hasU2028Word reports whether w starts a U+2028 or U+2029 sequence that
// fits within w or runs into nxt. Only zero and nonzero are meaningful, and
// they are exact: the probe never reports an E2 byte without the full
// three-byte sequence.
func hasU2028Word(w, nxt uint64) bool {
	return hasByteWord(w, 0xe2) != 0 && u2028MaskWord(w, nxt) != 0
}

// hasU2028Span8 reports whether bytes 0..n-1 of the value start a U+2028 or
// U+2029 sequence. The value comes from the two 4-byte loads l0 (bytes 0..3)
// and l1 (bytes n-4..n-1) that overlap. It needs 4 <= n <= 8 and reads
// nothing past byte n-1.
func hasU2028Span8(l0, l1 uint32, n int) bool {
	w := uint64(l0) | uint64(l1)<<(uint(n-4)*8)
	return u2028MaskWord(w, 0) != 0
}

// hasU2028Span16 reports whether the n bytes in the two 8-byte loads w0 and
// w1 start a U+2028 or U+2029 sequence. The loads cover bytes 0..7 and bytes
// n-8..n-1 and overlap. It needs 8 <= n <= 16 and reads nothing past byte n-1.
func hasU2028Span16(w0, w1 uint64, n int) bool {
	b := w1 >> (uint(16-n) * 8)
	return u2028MaskWord(w0, b)|u2028MaskWord(b, 0) != 0
}

// hasU2028Span24 reports whether the n bytes in the three 8-byte loads w0,
// w1, and w2 start a U+2028 or U+2029 sequence. The loads cover bytes 0..7,
// bytes 8..15, and n-8..n-1 and can overlap. It needs 17 <= n <= 24.
func hasU2028Span24(w0, w1, w2 uint64, n int) bool {
	nxt := w2 >> (uint(24-n) * 8)
	return u2028MaskWord(w0, w1)|u2028MaskWord(w1, nxt)|
		u2028MaskWord(w2, 0) != 0
}

// hasU2028Span32 reports whether the n bytes in the four 8-byte loads w0,
// w1, w2, and w3 start a U+2028 or U+2029 sequence. The loads cover bytes
// 0..7, 8..15, n-16..n-9, and n-8..n-1 and can overlap. It needs 17 <= n <= 32.
func hasU2028Span32(w0, w1, w2, w3 uint64, n int) bool {
	var nxt uint64
	if n >= 25 {
		nxt = w2 >> (uint(32-n) * 8)
	} else {
		nxt = w3 >> (uint(24-n) * 8)
	}
	return u2028MaskWord(w0, w1)|u2028MaskWord(w1, nxt)|
		u2028MaskWord(w2, w3)|u2028MaskWord(w3, 0) != 0
}

// hasU2028Bytes reports whether src[:n] starts a UTF-8 U+2028 or U+2029
// sequence anywhere. The word probe is exact for the bytes inside src[:n].
// The code zero-fills bytes past n, so a truncated sequence never matches
// and the code reads nothing past n.
func hasU2028Bytes(src unsafe.Pointer, n int) bool {
	i := 0
	for ; i+8 <= n; i += 8 {
		w := number.LoadLittle64(unsafe.Add(src, i))
		if hasByteWord(w, 0xe2) == 0 {
			continue
		}
		var nxt uint64
		if i+8 < n {
			nxt = uint64(*(*byte)(unsafe.Add(src, i+8)))
			if i+9 < n {
				nxt |= uint64(*(*byte)(unsafe.Add(src, i+9))) << 8
			}
		}
		if u2028MaskWord(w, nxt) != 0 {
			return true
		}
	}
	for ; i < n; i++ {
		if *(*byte)(unsafe.Add(src, i)) == 0xe2 && i+2 < n &&
			*(*byte)(unsafe.Add(src, i+1)) == 0x80 {
			last := *(*byte)(unsafe.Add(src, i+2))
			if last == 0xa8 || last == 0xa9 {
				return true
			}
		}
	}
	return false
}

// plainBytesScalar reports whether src[:n] needs no escape: no ASCII byte that
// hasEscapeWord reports and no U+2028 or U+2029 start. It is the exact scalar
// test for short strings.
func plainBytesScalar(src unsafe.Pointer, n int) bool {
	hi := false
	for i := range n {
		c := *(*byte)(unsafe.Add(src, i))
		if c < 0x80 {
			if c < 0x20 || c == '"' || c == '\\' || c == '<' || c == '>' || c == '&' {
				return false
			}
			continue
		}
		hi = true
		if c == 0xe2 && i+2 < n && *(*byte)(unsafe.Add(src, i+1)) == 0x80 {
			last := *(*byte)(unsafe.Add(src, i+2))
			if last == 0xa8 || last == 0xa9 {
				return false
			}
		}
	}
	return !hi || validUTF8Bytes(src, n)
}

// isEscapeByte reports whether c stops a plain string run or needs an escape.
// It is conservative and also rejects bytes at or above 0x80 so the escape
// path can inspect those bytes for U+2028 and U+2029.
func isEscapeByte(c byte) bool {
	return c == '"' || c == '\\' || c < 0x20 || c == '<' || c == '>' ||
		c == '&' || c >= 0x80
}

// isLiteralJSONByte reports a printable ASCII byte that the code copies
// unchanged when HTML escaping is off.
func isLiteralJSONByte(c byte) bool {
	return c >= 0x20 && c < 0x80 && c != '"' && c != '\\' &&
		c != '<' && c != '>' && c != '&'
}

// appendU2028 appends the escape for U+2028 (last == 0xa8) or U+2029
// (last == 0xa9).
func appendU2028(dst []byte, last byte) []byte {
	return append(dst, '\\', 'u', '2', '0', '2', '8'+(last&1))
}

// appendEscapedByte appends the JSON escape of one byte. Callers write the
// escape bytes from UTF-8 sequences at or above 0x80 back unchanged.
func appendEscapedByte(dst []byte, c byte, escapeHTML bool) []byte {
	switch c {
	case '"':
		return append(dst, '\\', '"')
	case '\\':
		return append(dst, '\\', '\\')
	case '\n':
		return append(dst, '\\', 'n')
	case '\r':
		return append(dst, '\\', 'r')
	case '\t':
		return append(dst, '\\', 't')
	case '\b':
		return append(dst, '\\', 'b')
	case '\f':
		return append(dst, '\\', 'f')
	case '<':
		if escapeHTML {
			return append(dst, '\\', 'u', '0', '0', '3', 'c')
		}
	case '>':
		if escapeHTML {
			return append(dst, '\\', 'u', '0', '0', '3', 'e')
		}
	case '&':
		if escapeHTML {
			return append(dst, '\\', 'u', '0', '0', '2', '6')
		}
	default:
		if c < 0x20 {
			return append(dst, '\\', 'u', '0', '0', hexDigit(c>>4), hexDigit(c&15))
		}
	}
	return append(dst, c)
}

// putEscapedByteAt writes the JSON escape of c at base+p and returns the
// number of bytes written.
func putEscapedByteAt(base unsafe.Pointer, p int, c byte, escapeHTML bool) int {
	switch c {
	case '"':
		*(*byte)(unsafe.Add(base, p)) = '\\'
		*(*byte)(unsafe.Add(base, p+1)) = '"'
		return 2
	case '\\':
		*(*byte)(unsafe.Add(base, p)) = '\\'
		*(*byte)(unsafe.Add(base, p+1)) = '\\'
		return 2
	case '\n':
		*(*byte)(unsafe.Add(base, p)) = '\\'
		*(*byte)(unsafe.Add(base, p+1)) = 'n'
		return 2
	case '\r':
		*(*byte)(unsafe.Add(base, p)) = '\\'
		*(*byte)(unsafe.Add(base, p+1)) = 'r'
		return 2
	case '\t':
		*(*byte)(unsafe.Add(base, p)) = '\\'
		*(*byte)(unsafe.Add(base, p+1)) = 't'
		return 2
	case '\b':
		*(*byte)(unsafe.Add(base, p)) = '\\'
		*(*byte)(unsafe.Add(base, p+1)) = 'b'
		return 2
	case '\f':
		*(*byte)(unsafe.Add(base, p)) = '\\'
		*(*byte)(unsafe.Add(base, p+1)) = 'f'
		return 2
	case '<':
		if escapeHTML {
			putEscapeHexAt(base, p, '3', 'c')
			return 6
		}
	case '>':
		if escapeHTML {
			putEscapeHexAt(base, p, '3', 'e')
			return 6
		}
	case '&':
		if escapeHTML {
			putEscapeHexAt(base, p, '2', '6')
			return 6
		}
	default:
		if c < 0x20 {
			*(*byte)(unsafe.Add(base, p)) = '\\'
			*(*byte)(unsafe.Add(base, p+1)) = 'u'
			*(*byte)(unsafe.Add(base, p+2)) = '0'
			*(*byte)(unsafe.Add(base, p+3)) = '0'
			*(*byte)(unsafe.Add(base, p+4)) = hexDigit(c >> 4)
			*(*byte)(unsafe.Add(base, p+5)) = hexDigit(c & 15)
			return 6
		}
	}
	*(*byte)(unsafe.Add(base, p)) = c
	return 1
}

// putEscapeHexAt writes \u00<h1><h2> at base+p.
func putEscapeHexAt(base unsafe.Pointer, p int, h1, h2 byte) {
	*(*byte)(unsafe.Add(base, p)) = '\\'
	*(*byte)(unsafe.Add(base, p+1)) = 'u'
	*(*byte)(unsafe.Add(base, p+2)) = '0'
	*(*byte)(unsafe.Add(base, p+3)) = '0'
	*(*byte)(unsafe.Add(base, p+4)) = h1
	*(*byte)(unsafe.Add(base, p+5)) = h2
}

// putU2028At writes \u2028 or \u2029 at base+p and returns 6.
func putU2028At(base unsafe.Pointer, p int, last byte) int {
	*(*byte)(unsafe.Add(base, p)) = '\\'
	*(*byte)(unsafe.Add(base, p+1)) = 'u'
	*(*byte)(unsafe.Add(base, p+2)) = '2'
	*(*byte)(unsafe.Add(base, p+3)) = '0'
	*(*byte)(unsafe.Add(base, p+4)) = '2'
	*(*byte)(unsafe.Add(base, p+5)) = '8' + (last & 1)
	return 6
}

// isU2028At reports whether s[i:] starts with the UTF-8 form of U+2028 or
// U+2029 and returns the final byte when it does.
func isU2028At(s []byte, i int) (byte, bool) {
	if i+2 >= len(s) || s[i] != 0xe2 || s[i+1] != 0x80 {
		return 0, false
	}
	last := s[i+2]
	if last != 0xa8 && last != 0xa9 {
		return 0, false
	}
	return last, true
}

// When s has no byte that needs an escape, writePlainQuoted writes s quoted
// and unescaped at p. The length of s is 1..32. p must have room for n+2
// bytes. It returns false without a write when an escape is present.
func writePlainQuoted(p unsafe.Pointer, src unsafe.Pointer, n int) bool {
	if n <= 16 {
		switch {
		case n >= 8:
			w0 := number.LoadLittle64(src)
			w1 := number.LoadLittle64(unsafe.Add(src, n-8))
			esc := hasEscapeWord(w0) | hasEscapeWord(w1)
			hi := (w0 | w1) & swarHighs
			if esc != 0 || hi != 0 &&
				(hasU2028Span16(w0, w1, n) || !validUTF8Bytes(src, n)) {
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
			esc := hasEscapeWord(w)
			hi := w & swarHighs
			if esc != 0 || hi != 0 &&
				(hasU2028Span8(l0, l1, n) || !validUTF8Bytes(src, n)) {
				return false
			}
			*(*byte)(p) = '"'
			q := unsafe.Add(p, 1)
			number.PutLittle32(q, l0)
			number.PutLittle32(unsafe.Add(q, n-4), l1)
			*(*byte)(unsafe.Add(p, n+1)) = '"'
			return true
		default:
			if !plainBytesScalar(src, n) {
				return false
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
		esc := hasEscapeWord(w0) | hasEscapeWord(w1) | hasEscapeWord(w2)
		hi := (w0 | w1 | w2) & swarHighs
		if esc != 0 || hi != 0 &&
			(hasU2028Span24(w0, w1, w2, n) || !validUTF8Bytes(src, n)) {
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
	esc := hasEscapeWord(w0) | hasEscapeWord(w1) | hasEscapeWord(w2) | hasEscapeWord(w3)
	hi := (w0 | w1 | w2 | w3) & swarHighs
	if esc != 0 || hi != 0 &&
		(hasU2028Span32(w0, w1, w2, w3, n) || !validUTF8Bytes(src, n)) {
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
// strings up to 16 bytes stay in this function so the common key and
// value cases make one call.
func appendJSONStringString(dst []byte, s string, escapeHTML bool) []byte {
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
			esc := hasEscapeWord(w0) | hasEscapeWord(w1)
			hi := (w0 | w1) & swarHighs
			if esc == 0 && (hi == 0 ||
				!hasU2028Span16(w0, w1, n) && sjutf8.ValidString(s)) {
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
			esc := hasEscapeWord(w)
			hi := w & swarHighs
			if esc == 0 && (hi == 0 ||
				!hasU2028Span8(l0, l1, n) && sjutf8.ValidString(s)) {
				*(*byte)(base) = '"'
				q := unsafe.Add(base, 1)
				number.PutLittle32(q, l0)
				number.PutLittle32(unsafe.Add(q, n-4), l1)
				*(*byte)(unsafe.Add(base, n+1)) = '"'
				return dst
			}
		default:
			if plainBytesScalar(src, n) {
				*(*byte)(base) = '"'
				q := unsafe.Add(base, 1)
				for i := range n {
					*(*byte)(unsafe.Add(q, i)) = *(*byte)(unsafe.Add(src, i))
				}
				*(*byte)(unsafe.Add(base, n+1)) = '"'
				return dst
			}
		}
		return appendJSONStringEscapedShort(dst[:m],
			unsafe.Slice(unsafe.StringData(s), n), escapeHTML)
	}
	return appendJSONStringStringBig(dst, s, escapeHTML)
}

// appendJSONStringStringBig handles string values longer than 16 bytes.
func appendJSONStringStringBig(dst []byte, s string, escapeHTML bool) []byte {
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
		return appendJSONStringLong(dst[:m], unsafe.Slice(unsafe.StringData(s), n), escapeHTML)
	}
	return appendJSONStringLong(dst, unsafe.Slice(unsafe.StringData(s), n), escapeHTML)
}

// copyPlainRun copies a run of plain bytes from src to dst. It never reads or
// writes outside the run. Runs shorter than 4 bytes use scalar stores.
func copyPlainRun(dst unsafe.Pointer, src unsafe.Pointer, run int) {
	switch {
	case run >= 16:
		i := 0
		for ; i+16 <= run; i += 16 {
			number.PutLittle64(unsafe.Add(dst, i), number.LoadLittle64(unsafe.Add(src, i)))
			number.PutLittle64(unsafe.Add(dst, i+8), number.LoadLittle64(unsafe.Add(src, i+8)))
		}
		if i+8 <= run {
			number.PutLittle64(unsafe.Add(dst, i), number.LoadLittle64(unsafe.Add(src, i)))
		}
		number.PutLittle64(unsafe.Add(dst, run-8), number.LoadLittle64(unsafe.Add(src, run-8)))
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
// at most 16. For 8..16 bytes, it finds all escapes with one word mask, copies
// the plain runs with stores that overlap, and translates only the escape
// bytes. It copies multibyte UTF-8 bytes unchanged except U+2028 and U+2029.
func appendJSONStringEscapedShort(dst []byte, s []byte, escapeHTML bool) []byte {
	if !sjutf8.Valid(s) {
		s = sanitizeUTF8Bytes(s)
		if len(s) > 16 {
			return appendJSONStringLong(dst, s, escapeHTML)
		}
	}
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
		for i := 0; i < n; {
			c := *(*byte)(unsafe.Add(src, i))
			if isLiteralJSONByte(c) {
				*(*byte)(unsafe.Add(base, p)) = c
				p++
				i++
				continue
			}
			if c >= 0x80 {
				if c == 0xe2 && i+2 < n &&
					*(*byte)(unsafe.Add(src, i+1)) == 0x80 {
					last := *(*byte)(unsafe.Add(src, i+2))
					if last == 0xa8 || last == 0xa9 {
						p += putU2028At(base, p, last)
						i += 3
						continue
					}
				}
				*(*byte)(unsafe.Add(base, p)) = c
				p++
				i++
				continue
			}
			p += putEscapedByteAt(base, p, c, escapeHTML)
			i++
		}
		*(*byte)(unsafe.Add(base, p)) = '"'
		return dst[:p+1]
	}
	mask := uint64(scan.GatherBits(escapeMaskWord(number.LoadLittle64(src))))
	if n > 8 {
		lanes := uint64(scan.GatherBits(
			escapeMaskWord(number.LoadLittle64(unsafe.Add(src, n-8)))))
		mask |= (lanes >> uint(16-n)) << 8
	}
	pos := 0
	for mask != 0 {
		next := bits.TrailingZeros64(mask)
		mask &= mask - 1
		if next < pos {
			continue
		}
		if next > pos {
			run := next - pos
			copyPlainRun(unsafe.Add(base, out), unsafe.Add(src, pos), run)
			out += run
		}
		c := *(*byte)(unsafe.Add(src, next))
		if c >= 0x80 {
			if c == 0xe2 && next+2 < n &&
				*(*byte)(unsafe.Add(src, next+1)) == 0x80 {
				last := *(*byte)(unsafe.Add(src, next+2))
				if last == 0xa8 || last == 0xa9 {
					out += putU2028At(base, out, last)
					pos = next + 3
					continue
				}
			}
			*(*byte)(unsafe.Add(base, out)) = c
			out++
			pos = next + 1
			continue
		}
		out += putEscapedByteAt(base, out, c, escapeHTML)
		pos = next + 1
	}
	if pos < n {
		copyPlainRun(unsafe.Add(base, out), unsafe.Add(src, pos), n-pos)
		out += n - pos
	}
	*(*byte)(unsafe.Add(base, out)) = '"'
	return dst[:out+1]
}

// u2028StartMaskWord returns 0x80 in each lane of w that starts a UTF-8
// U+2028 or U+2029 sequence. nxt holds the bytes that follow w in
// little-endian order, and the mask reads its low two bytes. The mask is
// exact: a lane is set only when all three bytes match.
func u2028StartMaskWord(w, nxt uint64) uint64 {
	e2 := eqMaskBytes(w, 0xe2)
	if e2 == 0 {
		return 0
	}
	b1 := (w >> 8) | (nxt << 56)
	b2 := ((w >> 16) | (nxt << 48)) &^ swarOnes
	return e2 & eqMaskBytes(b1, 0x80) & eqMaskBytes(b2, 0xa8)
}

// appendStringTail appends the escaped form of s without the quotes around it.
// The form includes the quote and backslash escapes. It is the general scalar
// path after the word scanner stops.
func appendStringTail(dst []byte, s []byte, escapeHTML bool) []byte {
	// Callers pass s only after appendJSONStringLongFromState has checked or
	// sanitized the whole input, so s is valid UTF-8 here.
	for i := 0; i < len(s); {
		c := s[i]
		if isLiteralJSONByte(c) {
			dst = append(dst, c)
			i++
			continue
		}
		if c >= 0x80 {
			if c == 0xe2 && i+2 < len(s) && s[i+1] == 0x80 &&
				(s[i+2] == 0xa8 || s[i+2] == 0xa9) {
				dst = appendU2028(dst, s[i+2])
				i += 3
				continue
			}
			dst = append(dst, c)
			i++
			continue
		}
		dst = appendEscapedByte(dst, c, escapeHTML)
		i++
	}
	return dst
}

// appendJSONStringLong appends a quoted, escaped string of length at least
// 17 in one pass. The escape kernel copies plain runs straight into the output
// capacity. The code writes escape bytes in place and does not scan the string
// again after each escape. The buffer grows only when the expansion of the
// escapes does not fit. Runs of escapes switch to the byte loop when small
// runs repeat.
func appendJSONStringLong(dst []byte, s []byte, escapeHTML bool) []byte {
	return appendJSONStringLongFromState(dst, s, escapeHTML, 0, false)
}

// appendJSONStringLongFromState is appendJSONStringLong resuming at byte pos
// of s. The caller has already copied s[:pos] unchanged to dst's backing array
// just past len(dst), and dst has room for it. That lets a caller that scanned
// a plain prefix continue without scanning the prefix a second time. When
// validated is true the caller already proved that s is valid UTF-8, so no
// second check is needed.
func appendJSONStringLongFromState(
	dst []byte, s []byte, escapeHTML bool, pos int, validated bool,
) []byte {
	if !validated && !sjutf8.Valid(s) {
		// The caller already copied s[:pos] verbatim past len(dst) in dst's backing
		// array. Replacement changes the length of that prefix when it holds
		// invalid bytes, so ignore the copy and rescan from byte 0.
		pos = 0
		s = sanitizeUTF8Bytes(s)
	}
	n := len(s)
	m := len(dst)
	if pos != 0 {
		dst = dst[:m+pos]
	}
	if cap(dst)-len(dst) < n-pos+2 {
		dst = number.GrowBytes(dst, n-pos+2)
	}
	base := unsafe.Add(unsafe.Pointer(unsafe.SliceData(dst)), m)
	limit := cap(dst) - m
	*(*byte)(base) = '"'
	p := pos + 1
	stall := 0
	for pos < n {
		if limit-p < n-pos {
			dst = number.GrowBytes(dst[:m+p], n-pos+2)
			base = unsafe.Add(unsafe.Pointer(unsafe.SliceData(dst)), m)
			limit = cap(dst) - m
		}
		k := escapePlainRun(s[pos:],
			unsafe.Slice((*byte)(unsafe.Add(base, p)), limit-p))
		p += k
		pos += k
		if pos >= n {
			break
		}
		c := s[pos]
		if c >= 0x80 {
			if c == 0xe2 && pos+2 < n && s[pos+1] == 0x80 &&
				(s[pos+2] == 0xa8 || s[pos+2] == 0xa9) {
				if limit-p < 6 {
					dst = number.GrowBytes(dst[:m+p], n-pos+8)
					base = unsafe.Add(unsafe.Pointer(unsafe.SliceData(dst)), m)
					limit = cap(dst) - m
				}
				p += putU2028At(base, p, s[pos+2])
				pos += 3
			} else {
				if limit-p < 1 {
					dst = number.GrowBytes(dst[:m+p], n-pos+8)
					base = unsafe.Add(unsafe.Pointer(unsafe.SliceData(dst)), m)
					limit = cap(dst) - m
				}
				*(*byte)(unsafe.Add(base, p)) = c
				p++
				pos++
			}
			stall = 0
			continue
		}
		if k == 0 {
			stall++
		} else {
			stall = 0
		}
		if stall >= 3 {
			out := appendStringTail(dst[:m+p], s[pos:], escapeHTML)
			if len(out) == cap(out) {
				out = append(out, '"')
				return out
			}
			*(*byte)(unsafe.Add(unsafe.Pointer(unsafe.SliceData(out)), len(out))) = '"'
			return out[:len(out)+1]
		}
		if limit-p < 6 {
			dst = number.GrowBytes(dst[:m+p], n-pos+8)
			base = unsafe.Add(unsafe.Pointer(unsafe.SliceData(dst)), m)
			limit = cap(dst) - m
		}
		p += putEscapedByteAt(base, p, c, escapeHTML)
		pos++
	}
	if p >= limit {
		dst = number.GrowBytes(dst[:m+p], 1)
		base = unsafe.Add(unsafe.Pointer(unsafe.SliceData(dst)), m)
	}
	*(*byte)(unsafe.Add(base, p)) = '"'
	return dst[:m+p+1]
}

func hexDigit(v byte) byte {
	if v < 10 {
		return '0' + v
	}
	return 'a' + v - 10
}

// appendPlainShortOne tries to write a plain string of length <= 16 at base+p.
// It returns the new p when the write succeeds.
func appendPlainShortOne(base unsafe.Pointer, p int, s string) (int, bool) {
	l := len(s)
	src := unsafe.Pointer(unsafe.StringData(s))
	basep := unsafe.Add(base, p)
	switch {
	case l >= 8:
		w0 := number.LoadLittle64(src)
		w1 := number.LoadLittle64(unsafe.Add(src, l-8))
		esc := hasEscapeWord(w0) | hasEscapeWord(w1)
		hi := (w0 | w1) & swarHighs
		if esc != 0 || hi != 0 &&
			(hasU2028Span16(w0, w1, l) || !sjutf8.ValidString(s)) {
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
		esc := hasEscapeWord(w)
		hi := w & swarHighs
		if esc != 0 || hi != 0 &&
			(hasU2028Span8(l0, l1, l) || !sjutf8.ValidString(s)) {
			return p, false
		}
		*(*byte)(basep) = '"'
		q := unsafe.Add(basep, 1)
		number.PutLittle32(q, l0)
		number.PutLittle32(unsafe.Add(q, l-4), l1)
		*(*byte)(unsafe.Add(basep, l+1)) = '"'
		return p + l + 2, true
	default:
		if !plainBytesScalar(src, l) {
			return p, false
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
// into the capacity that appendJSONStringArray reserves. Plain elements use
// word-sized loads and stores. Elements with escapes use a scalar loop that
// draws on the reserved escape allowance. It returns false when the spare
// capacity or the allowance runs out, and the caller then uses the general
// writer.
func appendPlainShortArray(dst []byte, values []string, p, extra int,
	escapeHTML bool) ([]byte, bool) {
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
				esc := hasEscapeWord(w0) | hasEscapeWord(w1)
				hi := (w0 | w1) & swarHighs
				if esc == 0 && (hi == 0 ||
					!hasU2028Span16(w0, w1, l) && sjutf8.ValidString(s)) {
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
				if hasEscapeWord(w) == 0 && (w&swarHighs == 0 ||
					!hasU2028Span8(l0, l1, l) && sjutf8.ValidString(s)) {
					*(*byte)(basep) = '"'
					q := unsafe.Add(basep, 1)
					number.PutLittle32(q, l0)
					number.PutLittle32(unsafe.Add(q, l-4), l1)
					*(*byte)(unsafe.Add(basep, l+1)) = '"'
					p += l + 2
					continue
				}
			default:
				if plainBytesScalar(src, l) {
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
			esc := hasEscapeWord(w0) | hasEscapeWord(w1) | hasEscapeWord(w2)
			hi := (w0 | w1 | w2) & swarHighs
			if esc == 0 && (hi == 0 ||
				!hasU2028Span24(w0, w1, w2, l) && sjutf8.ValidString(s)) {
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
			esc := hasEscapeWord(w0) | hasEscapeWord(w1) |
				hasEscapeWord(w2) | hasEscapeWord(w3)
			hi := (w0 | w1 | w2 | w3) & swarHighs
			if esc == 0 && (hi == 0 ||
				!hasU2028Span32(w0, w1, w2, w3, l) && sjutf8.ValidString(s)) {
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
		if !sjutf8.ValidString(s) {
			s = sanitizeUTF8String(s)
			src = unsafe.Pointer(unsafe.StringData(s))
		}
		ll := len(s)
		if p+6*ll+2 > cap(dst) {
			return dst, false
		}
		elemStart := p
		*(*byte)(unsafe.Add(base, p)) = '"'
		p++
		for k := 0; k < ll; {
			c := *(*byte)(unsafe.Add(src, k))
			if isLiteralJSONByte(c) {
				*(*byte)(unsafe.Add(base, p)) = c
				p++
				k++
				continue
			}
			if c >= 0x80 {
				if c == 0xe2 && k+2 < ll &&
					*(*byte)(unsafe.Add(src, k+1)) == 0x80 {
					last := *(*byte)(unsafe.Add(src, k+2))
					if last == 0xa8 || last == 0xa9 {
						p += putU2028At(base, p, last)
						k += 3
						continue
					}
				}
				*(*byte)(unsafe.Add(base, p)) = c
				p++
				k++
				continue
			}
			p += putEscapedByteAt(base, p, c, escapeHTML)
			k++
		}
		*(*byte)(unsafe.Add(base, p)) = '"'
		p++
		delta := (p - elemStart) - (ll + 2)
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
// 32 bytes, into the capacity that appendJSONStringArray reserves. An escape
// makes the function return false, and the caller uses the general writer.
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
		k, hi := escapePlainRunPtrHi(src, unsafe.Add(basep, 1), l)
		if k != l {
			if k < l&^15 {
				return dst, false
			}
			q := unsafe.Add(basep, 1)
			for off := k; off < l; off++ {
				c := *(*byte)(unsafe.Add(src, off))
				if isEscapeByte(c) {
					return dst, false
				}
				*(*byte)(unsafe.Add(q, off)) = c
			}
			// The tail copied above is ASCII, so it holds no invalid UTF-8. The
			// prefix that escapePlainRun copied may hold some.
			if hi && !sjutf8.ValidString(s) {
				return dst, false
			}
		} else if hi && !sjutf8.ValidString(s) {
			// The general writer replaces invalid UTF-8 with U+FFFD.
			return dst, false
		}
		p += l + 2
	}
	*(*byte)(unsafe.Add(base, p)) = ']'
	return dst[:p+1], true
}

// appendJSONStringArray appends values as a JSON array of quoted, escaped
// strings. It reserves the unescaped size plus a small escape allowance once,
// then checks the capacity for each element after an escaped element grows
// the buffer. ok is false on length overflow.
func appendJSONStringArray(dst []byte, values []string, escapeHTML bool) ([]byte, bool) {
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
		if out, ok := appendPlainShortArray(dst, values, start, slack+1, escapeHTML); ok {
			return out, true
		}
	} else if allLong {
		if out, ok := appendPlainLongArray(dst, values, start); ok {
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
			k, hi := escapePlainRunPtrHi(src, unsafe.Add(basep, 1), l)
			if k == l {
				if !hi || sjutf8.ValidString(s) {
					p += l + 2
					continue
				}
				dst = appendJSONStringLong(dst[:elemStart],
					unsafe.Slice((*byte)(src), l), escapeHTML)
				p = len(dst)
				base = unsafe.Pointer(unsafe.SliceData(dst))
				capTotal = cap(dst)
				dirty = true
				continue
			}
			fullChunks := l &^ 15
			if k >= fullChunks {
				off := k
				q := unsafe.Add(basep, 1)
				for off < l {
					c := *(*byte)(unsafe.Add(src, off))
					if isEscapeByte(c) {
						break
					}
					*(*byte)(unsafe.Add(q, off)) = c
					off++
				}
				if off == l && (!hi || sjutf8.ValidString(s)) {
					p += l + 2
					continue
				}
			}
			dst = appendJSONStringLong(dst[:elemStart], unsafe.Slice((*byte)(src), l), escapeHTML)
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
			dst = appendJSONStringEscapedShort(dst[:p], unsafe.Slice((*byte)(src), l), escapeHTML)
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
			esc := hasEscapeWord(w0) | hasEscapeWord(w1) | hasEscapeWord(w2)
			hi := (w0 | w1 | w2) & swarHighs
			if esc == 0 && (hi == 0 ||
				!hasU2028Span24(w0, w1, w2, l) && sjutf8.ValidString(s)) {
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
			dst = appendJSONStringLong(dst[:p], unsafe.Slice((*byte)(src), l), escapeHTML)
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
		dst = appendJSONStringLong(dst[:p], unsafe.Slice((*byte)(src), l), escapeHTML)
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

// escapePlainRun copies the plain bytes at the start of src to dst. It stops
// at the first byte that needs an escape or at a U+2028 or U+2029 sequence.
// It returns the number of bytes that it copied. It copies non-ASCII bytes as
// plain content except those sequences. It never writes past len(dst).
func escapePlainRun(src []byte, dst []byte) int {
	k, _ := escapePlainRunHi(src, dst)
	return k
}

// escapePlainRunHi is escapePlainRun. It also reports whether any byte it
// loaded from src had its high bit set. A false result means that the copied
// run is pure ASCII, and so can never hold invalid UTF-8.
func escapePlainRunHi(src []byte, dst []byte) (int, bool) {
	n := min(len(src), len(dst))
	if n == 0 {
		return 0, false
	}
	srcp := unsafe.Pointer(unsafe.SliceData(src))
	dstp := unsafe.Pointer(unsafe.SliceData(dst))
	hi := false
	i := 0
	for i+32 <= n {
		w0 := number.LoadLittle64(unsafe.Add(srcp, i))
		w1 := number.LoadLittle64(unsafe.Add(srcp, i+8))
		w2 := number.LoadLittle64(unsafe.Add(srcp, i+16))
		w3 := number.LoadLittle64(unsafe.Add(srcp, i+24))
		m0 := hasEscapeWord(w0)
		m1 := hasEscapeWord(w1)
		m2 := hasEscapeWord(w2)
		m3 := hasEscapeWord(w3)
		if m0|m1|m2|m3 != 0 {
			hi = hi || (w0|w1|w2|w3)&swarHighs != 0
			if stop := stopInWord(w0, m0, w1); stop >= 0 {
				return copyPartial(dstp, srcp, i, stop), hi
			}
			number.PutLittle64(unsafe.Add(dstp, i), w0)
			if stop := stopInWord(w1, m1, w2); stop >= 0 {
				return i + 8 + copyPartial(dstp, srcp, i+8, stop), hi
			}
			number.PutLittle64(unsafe.Add(dstp, i+8), w1)
			if stop := stopInWord(w2, m2, w3); stop >= 0 {
				return i + 16 + copyPartial(dstp, srcp, i+16, stop), hi
			}
			number.PutLittle64(unsafe.Add(dstp, i+16), w2)
			if stop := stopInWord(w3, m3, nextWordLow(src, i+32)); stop >= 0 {
				return i + 24 + copyPartial(dstp, srcp, i+24, stop), hi
			}
			number.PutLittle64(unsafe.Add(dstp, i+24), w3)
			i += 32
			continue
		}
		if (w0|w1|w2|w3)&swarHighs == 0 {
			number.PutLittle64(unsafe.Add(dstp, i), w0)
			number.PutLittle64(unsafe.Add(dstp, i+8), w1)
			number.PutLittle64(unsafe.Add(dstp, i+16), w2)
			number.PutLittle64(unsafe.Add(dstp, i+24), w3)
			i += 32
			continue
		}
		hi = true
		if hasByteWord(w0, 0xe2) != 0 {
			if seq := u2028MaskWord(w0, w1); seq != 0 {
				return i + copyPartial(dstp, srcp, i, int(bits.TrailingZeros64(seq)>>3)), hi
			}
		}
		number.PutLittle64(unsafe.Add(dstp, i), w0)
		if hasByteWord(w1, 0xe2) != 0 {
			if seq := u2028MaskWord(w1, w2); seq != 0 {
				return i + 8 + copyPartial(dstp, srcp, i+8, int(bits.TrailingZeros64(seq)>>3)), hi
			}
		}
		number.PutLittle64(unsafe.Add(dstp, i+8), w1)
		if hasByteWord(w2, 0xe2) != 0 {
			if seq := u2028MaskWord(w2, w3); seq != 0 {
				return i + 16 + copyPartial(dstp, srcp, i+16, int(bits.TrailingZeros64(seq)>>3)), hi
			}
		}
		number.PutLittle64(unsafe.Add(dstp, i+16), w2)
		if hasByteWord(w3, 0xe2) != 0 {
			if seq := u2028MaskWord(w3, nextWordLow(src, i+32)); seq != 0 {
				return i + 24 + copyPartial(dstp, srcp, i+24, int(bits.TrailingZeros64(seq)>>3)), hi
			}
		}
		number.PutLittle64(unsafe.Add(dstp, i+24), w3)
		i += 32
	}
	for i+8 <= n {
		w := number.LoadLittle64(unsafe.Add(srcp, i))
		hi = hi || w&swarHighs != 0
		stop := -1
		if m := hasEscapeWord(w); m != 0 {
			stop = i + int(bits.TrailingZeros64(m)>>3)
		}
		if hasByteWord(w, 0xe2) != 0 {
			if seq := u2028MaskWord(w, nextWordLow(src, i+8)); seq != 0 {
				if sep := i + int(bits.TrailingZeros64(seq)>>3); stop < 0 || sep < stop {
					stop = sep
				}
			}
		}
		if stop >= 0 {
			return i + copyPartial(dstp, srcp, i, stop-i), hi
		}
		number.PutLittle64(unsafe.Add(dstp, i), w)
		i += 8
	}
	for i < n {
		c := src[i]
		if c < 0x80 {
			if !isLiteralJSONByte(c) {
				return i, hi
			}
		} else {
			hi = true
			if c == 0xe2 {
				if _, ok := isU2028At(src, i); ok {
					return i, hi
				}
			}
		}
		dst[i] = c
		i++
	}
	return i, hi
}

// stopInWord returns the lowest byte offset within w at which an escape or a
// U+2028 or U+2029 sequence starts, or -1 when w is plain. m is the escape
// mask of w from hasEscapeWord and nxt is the word that follows w.
func stopInWord(w, m, nxt uint64) int {
	stop := -1
	if m != 0 {
		stop = int(bits.TrailingZeros64(m) >> 3)
	}
	if w&swarHighs != 0 && hasByteWord(w, 0xe2) != 0 {
		if seq := u2028MaskWord(w, nxt); seq != 0 {
			if sep := int(bits.TrailingZeros64(seq) >> 3); stop < 0 || sep < stop {
				stop = sep
			}
		}
	}
	return stop
}

// copyPartial copies k bytes (0 <= k < 8) from src[p:] to dst[p:] and returns
// k. The code uses it only on the stop path before a special byte.
func copyPartial(dst, src unsafe.Pointer, p, k int) int {
	s := unsafe.Add(src, p)
	d := unsafe.Add(dst, p)
	switch {
	case k >= 4:
		number.PutLittle32(d, number.LoadLittle32(s))
		number.PutLittle32(unsafe.Add(d, k-4), number.LoadLittle32(unsafe.Add(s, k-4)))
	case k >= 2:
		number.PutLittle16(d, number.LoadLittle16(s))
		number.PutLittle16(unsafe.Add(d, k-2), number.LoadLittle16(unsafe.Add(s, k-2)))
	case k == 1:
		*(*byte)(d) = *(*byte)(s)
	}
	return k
}

// escapePlainRunPtrHi is escapePlainRun for an unsafe src and dst. It also
// reports whether any byte it loaded from src had its high bit set.
func escapePlainRunPtrHi(src unsafe.Pointer, dst unsafe.Pointer, n int) (int, bool) {
	return escapePlainRunHi(
		unsafe.Slice((*byte)(src), n),
		unsafe.Slice((*byte)(dst), n),
	)
}

// appendJSONString appends a quoted, escaped JSON string. Plain strings up
// to 32 bytes use word-at-a-time detection and stores that overlap. Longer
// strings use the escape kernel, and the escaped fallback is out of line.
func appendJSONString(dst []byte, s []byte, escapeHTML bool) []byte {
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
			return appendJSONStringEscapedShort(dst[:m], s, escapeHTML)
		}
		return appendJSONStringLong(dst[:m], s, escapeHTML)
	}
	return appendJSONStringLong(dst, s, escapeHTML)
}
