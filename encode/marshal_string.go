package encode

import (
	"unsafe"

	"github.com/sleepingeight/sj/internal/number"
	sjutf8 "github.com/sleepingeight/sj/internal/utf8"
)

// writeMapKey writes a quoted string key followed by ':'. It writes a comma
// before the key unless first is true. The code copies plain keys of any
// length in one buffer write with a single capacity check. Keys that need an
// escape go to the general string writer.
func (o *marshalOut) writeMapKey(k string, first bool) {
	l := len(k)
	if !o.ensureSlack(l + 4) {
		return
	}
	m := len(o.buf)
	base := unsafe.Pointer(unsafe.SliceData(o.buf))
	dst := unsafe.Add(base, m)
	if !first {
		*(*byte)(dst) = ','
		dst = unsafe.Add(dst, 1)
	}
	src := unsafe.Pointer(unsafe.StringData(k))
	q := unsafe.Add(dst, 1)
	plain := true
	hi := false
	switch {
	case l >= 8:
		var prev uint64
		i := 0
		for ; i+8 <= l; i += 8 {
			w := number.LoadLittle64(unsafe.Add(src, i))
			if hasEscapeWord(w) != 0 {
				plain = false
				break
			}
			hi = hi || w&swarHighs != 0
			number.PutLittle64(unsafe.Add(q, i), w)
			if i != 0 && prev&swarHighs != 0 && u2028MaskWord(prev, w) != 0 {
				plain = false
				break
			}
			prev = w
		}
		if plain {
			if i == l {
				if prev&swarHighs != 0 && u2028MaskWord(prev, 0) != 0 {
					plain = false
				}
			} else {
				tail := number.LoadLittle64(unsafe.Add(src, l-8))
				hi = hi || tail&swarHighs != 0
				if hasEscapeWord(tail) != 0 {
					plain = false
				} else if (prev|tail)&swarHighs != 0 {
					nxt := tail >> (uint(8-(l-i)) * 8)
					if u2028MaskWord(prev, nxt)|u2028MaskWord(tail, 0) != 0 {
						plain = false
					}
				}
				if plain {
					number.PutLittle64(unsafe.Add(q, l-8), tail)
				}
			}
		}
	case l >= 4:
		l0 := number.LoadLittle32(src)
		l1 := number.LoadLittle32(unsafe.Add(src, l-4))
		w := uint64(l0) | uint64(l1)<<32
		hi = w&swarHighs != 0
		if hasEscapeWord(w) != 0 || hi && hasU2028Span8(l0, l1, l) {
			plain = false
		} else {
			number.PutLittle32(q, l0)
			number.PutLittle32(unsafe.Add(q, l-4), l1)
		}
	default:
		for i := range l {
			b := *(*byte)(unsafe.Add(src, i))
			if isEscapeByte(b) {
				plain = false
				break
			}
			*(*byte)(unsafe.Add(q, i)) = b
		}
	}
	if plain && hi && !o.fastStrings && !sjutf8.ValidString(k) {
		plain = false
	}
	if !plain {
		o.buf = o.buf[:m]
		if !first {
			o.writeByte(',')
		}
		o.writeString(k)
		o.writeByte(':')
		return
	}
	*(*byte)(dst) = '"'
	number.PutLittle16(unsafe.Add(q, l), 0x3a22) // `":`
	end := m + l + 3
	if !first {
		end++
	}
	o.buf = o.buf[:end]
}

// writeMapKeyHot writes a plain map key of up to 32 bytes and its separator
// in one buffer write. It reports false when the key is longer, needs an
// escape, or the buffer lacks room, so the caller falls back to writeMapKey.
func (o *marshalOut) writeMapKeyHot(k string, first bool) bool {
	l := len(k)
	if l > 32 || cap(o.buf)-len(o.buf) < l+4 {
		return false
	}
	src := unsafe.Pointer(unsafe.StringData(k))
	m := len(o.buf)
	base := unsafe.Pointer(unsafe.SliceData(o.buf))
	dst := unsafe.Add(base, m)
	q := dst
	if first {
		*(*byte)(q) = '"'
		q = unsafe.Add(q, 1)
	} else {
		number.PutLittle16(q, 0x222c) // `,"`
		q = unsafe.Add(q, 2)
	}
	switch {
	case l <= 3:
		for i := range l {
			b := *(*byte)(unsafe.Add(src, i))
			if isEscapeByte(b) {
				return false
			}
			*(*byte)(unsafe.Add(q, i)) = b
		}
	case l <= 8:
		l0 := number.LoadLittle32(src)
		l1 := number.LoadLittle32(unsafe.Add(src, l-4))
		w := uint64(l0) | uint64(l1)<<32
		if hasEscapeWord(w) != 0 ||
			w&swarHighs != 0 &&
				(hasU2028Span8(l0, l1, l) || !o.fastStrings && !sjutf8.ValidString(k)) {
			return false
		}
		number.PutLittle32(q, l0)
		number.PutLittle32(unsafe.Add(q, l-4), l1)
	default:
		if l <= 16 {
			w0 := number.LoadLittle64(src)
			w1 := number.LoadLittle64(unsafe.Add(src, l-8))
			if hasEscapeWord(w0)|hasEscapeWord(w1) != 0 ||
				(w0|w1)&swarHighs != 0 &&
					(hasU2028Span16(w0, w1, l) ||
						!o.fastStrings && !sjutf8.ValidString(k)) {
				return false
			}
			number.PutLittle64(q, w0)
			number.PutLittle64(unsafe.Add(q, l-8), w1)
			break
		}
		w0 := number.LoadLittle64(src)
		w1 := number.LoadLittle64(unsafe.Add(src, 8))
		w2 := number.LoadLittle64(unsafe.Add(src, l-16))
		w3 := number.LoadLittle64(unsafe.Add(src, l-8))
		esc := hasEscapeWord(w0) | hasEscapeWord(w1) |
			hasEscapeWord(w2) | hasEscapeWord(w3)
		hi := (w0 | w1 | w2 | w3) & swarHighs
		if esc != 0 || hi != 0 &&
			(hasU2028Span32(w0, w1, w2, w3, l) ||
				!o.fastStrings && !sjutf8.ValidString(k)) {
			return false
		}
		number.PutLittle64(q, w0)
		number.PutLittle64(unsafe.Add(q, 8), w1)
		number.PutLittle64(unsafe.Add(q, l-16), w2)
		number.PutLittle64(unsafe.Add(q, l-8), w3)
	}
	number.PutLittle16(unsafe.Add(q, l), 0x3a22) // `":`
	end := m + l + 3
	if !first {
		end++
	}
	o.buf = o.buf[:end]
	return true
}

func (o *marshalOut) writeString(s string) {
	n := len(s)
	if o.fastStrings {
		o.writeStringRaw(s)
		return
	}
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
	if n <= 32 {
		if !o.ensureSlack(n + 2) {
			return
		}
		m := len(o.buf)
		base := unsafe.Pointer(unsafe.SliceData(o.buf))
		dst := unsafe.Add(base, m)
		src := unsafe.Pointer(unsafe.StringData(s))
		switch {
		case n >= 8 && n <= 16:
			w0 := number.LoadLittle64(src)
			w1 := number.LoadLittle64(unsafe.Add(src, n-8))
			esc := hasEscapeWord(w0) | hasEscapeWord(w1)
			hi := (w0 | w1) & swarHighs
			if esc == 0 && (hi == 0 ||
				!hasU2028Span16(w0, w1, n) && sjutf8.ValidString(s)) {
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
			esc := hasEscapeWord(w0) | hasEscapeWord(w1)
			esc |= hasEscapeWord(w2) | hasEscapeWord(w3)
			hi := (w0 | w1 | w2 | w3) & swarHighs
			if esc == 0 && (hi == 0 ||
				!hasU2028Span32(w0, w1, w2, w3, n) && sjutf8.ValidString(s)) {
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
			esc := hasEscapeWord(w)
			hi := w & swarHighs
			if esc == 0 && (hi == 0 ||
				!hasU2028Span8(l0, l1, n) && sjutf8.ValidString(s)) {
				*(*byte)(dst) = '"'
				q := unsafe.Add(dst, 1)
				number.PutLittle32(q, l0)
				number.PutLittle32(unsafe.Add(q, n-4), l1)
				*(*byte)(unsafe.Add(dst, n+1)) = '"'
				o.buf = o.buf[:m+n+2]
				return
			}
		default:
			if plainBytesScalar(src, n) {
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
		o.buf = appendJSONStringString(o.buf[:m], s, o.escapeHTML)
		return
	}
	// The code scans and copies strings longer than 32 bytes in one pass. Four
	// words cover the first 32 bytes, then the code reads eight bytes at a time,
	// and the last eight bytes overlap the end. The code commits nothing past
	// o.buf's length until it knows that the whole string needs no escape.
	if !o.ensureSlack(n + 2) {
		return
	}
	m := len(o.buf)
	dst := unsafe.Add(unsafe.Pointer(unsafe.SliceData(o.buf)), m)
	src := unsafe.Pointer(unsafe.StringData(s))
	w0 := number.LoadLittle64(src)
	w1 := number.LoadLittle64(unsafe.Add(src, 8))
	w2 := number.LoadLittle64(unsafe.Add(src, 16))
	w3 := number.LoadLittle64(unsafe.Add(src, 24))
	var u19 uint64
	var prev uint64
	var prevE2 uint64
	var i int
	var q unsafe.Pointer
	validated := false
	if (w0&w1&w2&w3)&swarHighs == swarHighs {
		// Every byte is non-ASCII, so no byte can need an escape. The code checks
		// only for a U+2028 or U+2029 start and for valid UTF-8.
		if !sjutf8.ValidString(s) {
			goto slowLongFull
		}
		validated = true
		e0 := hasByteWord(w0, 0xe2)
		e1 := hasByteWord(w1, 0xe2)
		e2 := hasByteWord(w2, 0xe2)
		if e0|e1|e2 != 0 {
			if e0 != 0 {
				u19 |= u2028MaskWord(w0, w1)
			}
			if e1 != 0 {
				u19 |= u2028MaskWord(w1, w2)
			}
			if e2 != 0 {
				u19 |= u2028MaskWord(w2, w3)
			}
		}
	} else {
		esc := hasEscapeWord(w0) | hasEscapeWord(w1)
		esc |= hasEscapeWord(w2) | hasEscapeWord(w3)
		if esc != 0 {
			goto slowLong
		}
		if (w0|w1|w2|w3)&swarHighs != 0 {
			if !sjutf8.ValidString(s) {
				goto slowLongFull
			}
			validated = true
			if hasByteWord(w0, 0xe2) != 0 {
				u19 |= u2028MaskWord(w0, w1)
			}
			if hasByteWord(w1, 0xe2) != 0 {
				u19 |= u2028MaskWord(w1, w2)
			}
			if hasByteWord(w2, 0xe2) != 0 {
				u19 |= u2028MaskWord(w2, w3)
			}
		}
	}
	q = unsafe.Add(dst, 1)
	number.PutLittle64(q, w0)
	number.PutLittle64(unsafe.Add(q, 8), w1)
	number.PutLittle64(unsafe.Add(q, 16), w2)
	number.PutLittle64(unsafe.Add(q, 24), w3)
	prev = w3
	prevE2 = hasByteWord(w3, 0xe2)
	i = 32
	for ; i+32 <= n; i += 32 {
		x0 := number.LoadLittle64(unsafe.Add(src, i))
		x1 := number.LoadLittle64(unsafe.Add(src, i+8))
		x2 := number.LoadLittle64(unsafe.Add(src, i+16))
		x3 := number.LoadLittle64(unsafe.Add(src, i+24))
		hi := (x0 | x1 | x2 | x3) & swarHighs
		if hi == 0 {
			if prevE2 != 0 {
				u19 |= u2028MaskWord(prev, x0)
			}
			if hasEscapeWord(x0)|hasEscapeWord(x1)|
				hasEscapeWord(x2)|hasEscapeWord(x3) != 0 {
				goto slowLong
			}
			prevE2 = 0
		} else {
			if !validated {
				if !sjutf8.ValidString(s) {
					goto slowLongFull
				}
				validated = true
			}
			// A block of only non-ASCII bytes cannot contain an ASCII escape byte, so the
			// code skips its escape probes. Every byte of every word must have its high
			// bit set for that to hold.
			if (x0&x1&x2&x3)&swarHighs != swarHighs &&
				hasEscapeWord(x0)|hasEscapeWord(x1)|
					hasEscapeWord(x2)|hasEscapeWord(x3) != 0 {
				goto slowLong
			}
			e0 := hasByteWord(x0, 0xe2)
			e1 := hasByteWord(x1, 0xe2)
			e2 := hasByteWord(x2, 0xe2)
			e3 := hasByteWord(x3, 0xe2)
			if prevE2|e0|e1|e2|e3 != 0 {
				if prevE2 != 0 {
					u19 |= u2028MaskWord(prev, x0)
				}
				if e0 != 0 {
					u19 |= u2028MaskWord(x0, x1)
				}
				if e1 != 0 {
					u19 |= u2028MaskWord(x1, x2)
				}
				if e2 != 0 {
					u19 |= u2028MaskWord(x2, x3)
				}
			}
			prevE2 = e3
		}
		number.PutLittle64(unsafe.Add(q, i), x0)
		number.PutLittle64(unsafe.Add(q, i+8), x1)
		number.PutLittle64(unsafe.Add(q, i+16), x2)
		number.PutLittle64(unsafe.Add(q, i+24), x3)
		prev = x3
	}
	for ; i+8 <= n; i += 8 {
		x := number.LoadLittle64(unsafe.Add(src, i))
		if x&swarHighs != 0 && !validated {
			if !sjutf8.ValidString(s) {
				goto slowLongFull
			}
			validated = true
		}
		if x&swarHighs != swarHighs && hasEscapeWord(x) != 0 {
			goto slowLong
		}
		if prevE2 != 0 {
			u19 |= u2028MaskWord(prev, x)
		}
		number.PutLittle64(unsafe.Add(q, i), x)
		prev = x
		prevE2 = hasByteWord(x, 0xe2)
	}
	if i == n {
		if prevE2 != 0 {
			u19 |= u2028MaskWord(prev, 0)
		}
	} else {
		tail := number.LoadLittle64(unsafe.Add(src, n-8))
		if tail&swarHighs != 0 && !validated {
			if !sjutf8.ValidString(s) {
				goto slowLongFull
			}
		}
		if tail&swarHighs != swarHighs && hasEscapeWord(tail) != 0 {
			goto slowLong
		}
		number.PutLittle64(unsafe.Add(q, n-8), tail)
		if prevE2 != 0 {
			nxt := tail >> (uint(8-(n-i)) * 8)
			u19 |= u2028MaskWord(prev, nxt)
		}
		if hasByteWord(tail, 0xe2) != 0 {
			u19 |= u2028MaskWord(tail, 0)
		}
	}
	if u19 != 0 {
		goto slowLong
	}
	*(*byte)(dst) = '"'
	*(*byte)(unsafe.Add(dst, n+1)) = '"'
	o.buf = o.buf[:m+n+2]
	return
slowLongFull:
	// The string holds invalid UTF-8, so the slow path must replace the bad
	// bytes with U+FFFD. Nothing is committed yet, so it starts over at byte 0.
	o.buf = appendJSONStringLongFromState(o.buf, unsafe.Slice(unsafe.StringData(s), n),
		o.escapeHTML, 0, false)
	return
slowLong:
	pos := i
	if u19 != 0 {
		// A U+2028 or U+2029 sequence in the copied prefix needs an escape too.
		pos = 0
	} else if prevE2 != 0 && pos >= 8 {
		// A U+2028 or U+2029 sequence may start in the previous word and run
		// into the word that stopped the scan.
		pos -= 8
	}
	o.buf = appendJSONStringLongFromState(o.buf, unsafe.Slice(unsafe.StringData(s), n),
		o.escapeHTML, pos, validated)
}

// appendStringPlainAt writes s as a quoted JSON string at base+n when s is at
// most 32 bytes and needs no escape. The caller guarantees at least len(s)+2
// writable bytes at base+n. It returns the new end position, or -1 when the
// caller must use the general escape path.
func appendStringPlainAt(base unsafe.Pointer, n int, s string) int {
	l := len(s)
	dst := unsafe.Add(base, n)
	if l == 0 {
		number.PutLittle16(dst, 0x2222)
		return n + 2
	}
	if l > 32 {
		return -1
	}
	src := unsafe.Pointer(unsafe.StringData(s))
	switch {
	case l >= 8 && l <= 16:
		w0 := number.LoadLittle64(src)
		w1 := number.LoadLittle64(unsafe.Add(src, l-8))
		esc := hasEscapeWord(w0) | hasEscapeWord(w1)
		hi := (w0 | w1) & swarHighs
		if esc != 0 || hi != 0 &&
			(hasU2028Span16(w0, w1, l) || !sjutf8.ValidString(s)) {
			return -1
		}
		*(*byte)(dst) = '"'
		q := unsafe.Add(dst, 1)
		number.PutLittle64(q, w0)
		number.PutLittle64(unsafe.Add(q, l-8), w1)
		*(*byte)(unsafe.Add(dst, l+1)) = '"'
		return n + l + 2
	case l >= 16:
		w0 := number.LoadLittle64(src)
		w1 := number.LoadLittle64(unsafe.Add(src, 8))
		w2 := number.LoadLittle64(unsafe.Add(src, l-16))
		w3 := number.LoadLittle64(unsafe.Add(src, l-8))
		esc := hasEscapeWord(w0) | hasEscapeWord(w1)
		esc |= hasEscapeWord(w2) | hasEscapeWord(w3)
		hi := (w0 | w1 | w2 | w3) & swarHighs
		if esc != 0 || hi != 0 &&
			(hasU2028Span32(w0, w1, w2, w3, l) || !sjutf8.ValidString(s)) {
			return -1
		}
		*(*byte)(dst) = '"'
		q := unsafe.Add(dst, 1)
		number.PutLittle64(q, w0)
		number.PutLittle64(unsafe.Add(q, 8), w1)
		number.PutLittle64(unsafe.Add(q, l-16), w2)
		number.PutLittle64(unsafe.Add(q, l-8), w3)
		*(*byte)(unsafe.Add(dst, l+1)) = '"'
		return n + l + 2
	case l >= 4:
		l0 := number.LoadLittle32(src)
		l1 := number.LoadLittle32(unsafe.Add(src, l-4))
		w := uint64(l0) | uint64(l1)<<32
		if hasEscapeWord(w) != 0 ||
			w&swarHighs != 0 && (hasU2028Span8(l0, l1, l) || !sjutf8.ValidString(s)) {
			return -1
		}
		*(*byte)(dst) = '"'
		q := unsafe.Add(dst, 1)
		number.PutLittle32(q, l0)
		number.PutLittle32(unsafe.Add(q, l-4), l1)
		*(*byte)(unsafe.Add(dst, l+1)) = '"'
		return n + l + 2
	default:
		if !plainBytesScalar(src, l) {
			return -1
		}
		*(*byte)(dst) = '"'
		q := unsafe.Add(dst, 1)
		for i := range l {
			*(*byte)(unsafe.Add(q, i)) = *(*byte)(unsafe.Add(src, i))
		}
		*(*byte)(unsafe.Add(dst, l+1)) = '"'
		return n + l + 2
	}
}

func (o *marshalOut) writeJSONBytes(b []byte) {
	if o.fastStrings {
		o.buf = appendJSONStringRaw(o.buf, b)
		return
	}
	if !o.ensureSlack(len(b) + 2) {
		return
	}
	o.buf = appendJSONString(o.buf, b, o.escapeHTML)
}

// writeRawJSON writes a raw JSON value with insignificant whitespace removed.
// It escapes HTML-sensitive characters inside strings when escapeHTML is true,
// and it always escapes U+2028 and U+2029. In rawVerbatim mode it appends the
// bytes unchanged without validation or compaction. Otherwise, when the bytes
// are not valid JSON, it sets an error on the marshal state and writes
// nothing.
func (o *marshalOut) writeRawJSON(b []byte) {
	if o.err != nil {
		return
	}
	if o.rawVerbatim {
		o.buf = append(o.buf, b...)
		if o.w != nil && len(o.buf) >= streamBufferSize {
			o.flushLocked()
		}
		return
	}
	out, ok := appendCompactRaw(o.buf, b, o.escapeHTML)
	if !ok {
		err := rawJSONError(b)
		if err == nil {
			err = errRawInvalidJSON
		}
		o.fail(err)
		return
	}
	o.buf = out
	if o.w != nil && len(o.buf) >= streamBufferSize {
		o.flushLocked()
	}
}

func (o *marshalOut) writeKey(key []byte) {
	n := len(key)
	if cap(o.buf)-len(o.buf) < n {
		o.writeKeySlow(unsafe.Pointer(unsafe.SliceData(key)), n)
		return
	}
	m := len(o.buf)
	o.buf = o.buf[:m+n]
	dst := unsafe.Add(unsafe.Pointer(unsafe.SliceData(o.buf)), m)
	src := unsafe.Pointer(unsafe.SliceData(key))
	switch {
	case n > 16:
		copyKeyRest(dst, src, n)
	case n >= 8:
		number.PutLittle64(dst, number.LoadLittle64(src))
		number.PutLittle64(unsafe.Add(dst, n-8),
			number.LoadLittle64(unsafe.Add(src, n-8)))
	case n >= 4:
		number.PutLittle32(dst, number.LoadLittle32(src))
		number.PutLittle32(unsafe.Add(dst, n-4), number.LoadLittle32(unsafe.Add(src, n-4)))
	case n >= 2:
		number.PutLittle16(dst, number.LoadLittle16(src))
		number.PutLittle16(unsafe.Add(dst, n-2), number.LoadLittle16(unsafe.Add(src, n-2)))
	case n == 1:
		*(*byte)(dst) = *(*byte)(src)
	default:
		copyKeyRest(dst, src, n)
	}
}

func (o *marshalOut) writeKeySlow(src unsafe.Pointer, n int) {
	if !o.reserve(n) {
		return
	}
	m := len(o.buf)
	o.buf = o.buf[:m+n]
	copyKeyRest(unsafe.Add(unsafe.Pointer(unsafe.SliceData(o.buf)), m), src, n)
}

func copyKeyRest(dst, src unsafe.Pointer, n int) {
	switch {
	case n > 16:
		i := 0
		for ; i+8 <= n; i += 8 {
			number.PutLittle64(unsafe.Add(dst, i), number.LoadLittle64(unsafe.Add(src, i)))
		}
		if i < n {
			number.PutLittle64(unsafe.Add(dst, n-8),
				number.LoadLittle64(unsafe.Add(src, n-8)))
		}
	case n >= 8:
		number.PutLittle64(dst, number.LoadLittle64(src))
		number.PutLittle64(unsafe.Add(dst, n-8),
			number.LoadLittle64(unsafe.Add(src, n-8)))
	case n >= 4:
		number.PutLittle32(dst, number.LoadLittle32(src))
		number.PutLittle32(unsafe.Add(dst, n-4), number.LoadLittle32(unsafe.Add(src, n-4)))
	case n >= 2:
		number.PutLittle16(dst, number.LoadLittle16(src))
		number.PutLittle16(unsafe.Add(dst, n-2), number.LoadLittle16(unsafe.Add(src, n-2)))
	case n == 1:
		*(*byte)(dst) = *(*byte)(src)
	}
}
