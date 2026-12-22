// Package strings scans and decodes JSON strings.
package strings

import (
	"encoding/binary"
	"math/bits"
	"unsafe"

	"github.com/sleepingeight/sj/internal/sjerr"
	"github.com/sleepingeight/sj/internal/stage1"
)

// stringChunkMasks holds backslash and control masks for one string chunk.
// Bit k of a field classifies byte k of the chunk.
type stringChunkMasks struct {
	backslashes uint64
	controls    uint64
}

// copyAndFind32Portable copies 32 bytes from src to dst and returns the
// backslash and control masks for the chunk. Both slices must hold at least 32
// bytes.
func copyAndFind32Portable(src []byte, dst []byte) stringChunkMasks {
	copy(dst, src[:32])
	var m stringChunkMasks
	for k := range 4 {
		w := binary.LittleEndian.Uint64(src[k*8:])
		shift := uint(k * 8)
		m.backslashes |= uint64(stage1.GatherBits(stage1.EqMaskBytes(w, '\\'))) << shift
		m.controls |= uint64(stage1.GatherBits(stage1.CtrlMaskBytes(w))) << shift
	}
	return m
}

// copyAndFind64Portable copies 64 bytes from src to dst and returns the masks
// and scanned length. Both slices must hold at least 64 bytes. It copies only
// the first 32 bytes and returns scanned 32 when an event appears there.
func copyAndFind64Portable(src []byte, dst []byte) (stringChunkMasks, int) {
	copy(dst[:32], src[:32])
	var m stringChunkMasks
	for k := range 4 {
		w := binary.LittleEndian.Uint64(src[k*8:])
		shift := uint(k * 8)
		m.backslashes |= uint64(stage1.GatherBits(stage1.EqMaskBytes(w, '\\'))) << shift
		m.controls |= uint64(stage1.GatherBits(stage1.CtrlMaskBytes(w))) << shift
	}
	if m.backslashes|m.controls != 0 {
		return m, 32
	}
	copy(dst[32:64], src[32:64])
	for k := 4; k < 8; k++ {
		w := binary.LittleEndian.Uint64(src[k*8:])
		shift := uint(k * 8)
		m.backslashes |= uint64(stage1.GatherBits(stage1.EqMaskBytes(w, '\\'))) << shift
		m.controls |= uint64(stage1.GatherBits(stage1.CtrlMaskBytes(w))) << shift
	}
	return m, 64
}

// UnescapeString decodes the JSON string token b[start:end], including its
// opening and closing quotes, and appends the decoded bytes to dst. The token
// must already have passed stage-1 scanning, so the closing quote at end-1 is
// known to terminate the string.
//
// UnescapeString returns the extended destination and an *sjerr.Error with
// CodeString for a malformed escape or lone surrogate and CodeUnescapedChars
// for an unescaped control byte. On error, the returned destination contains
// the successfully decoded prefix.
//
// dst must not alias b. The decoder may overwrite bytes in dst's spare
// capacity beyond its input length. UnescapeString reserves capacity for the
// raw token content before decoding. It performs at most one allocation and
// may allocate even when the decoded result would fit in dst's spare capacity.
func UnescapeString(b []byte, start int, end int, dst []byte) ([]byte, error) {
	i := start + 1
	last := end - 1 // index of closing quote
	if dst == nil {
		// Decoding never expands a token beyond its raw content length, so
		// one reservation covers a fresh destination.
		dst = make([]byte, 0, end-start-2)
	}
	for i < last {
		// Handle a leading escape or control byte directly so escaped runs
		// avoid a speculative chunk copy that would be discarded.
		if c := b[i]; c == '\\' {
			if i+1 < last && b[i+1] == 'u' {
				var err error
				dst, i, err = appendUnicodeRun(b, i, last, dst)
				if err != nil {
					return dst, err
				}
				continue
			}
			escapePos := i
			var err error
			dst, i, err = appendEscape(b, escapePos, last, dst)
			if err != nil {
				return dst, err
			}
			for i+1 < last && b[i] == '\\' && b[i+1] != 'u' {
				r, ok := SimpleEscapeResult(b[i+1])
				if !ok {
					return dst, sjerr.At(sjerr.CodeString, int64(i))
				}
				dst = append(dst, r)
				i += 2
			}
			continue
		} else if c < 0x20 {
			return dst, sjerr.At(sjerr.CodeUnescapedChars, int64(i))
		}

		// A 64-byte scan returns after the first 32 bytes when it finds an
		// event there. Plain chunks use one call for 64 bytes.
		if i+64 <= last {
			base := len(dst)
			if cap(dst)-base < 64 {
				dst = append(dst, make([]byte, 64)...)
			} else {
				dst = dst[:base+64]
			}
			m, scanned := copyAndFind64(b[i:i+64], dst[base:base+64])
			if scanned < 64 {
				dst = dst[:base+scanned]
			}
			bs, ctrl := m.backslashes, m.controls
			bsDist, ctrlDist := -1, -1
			if bs != 0 {
				bsDist = bits.TrailingZeros64(bs)
			}
			if ctrl != 0 {
				ctrlDist = bits.TrailingZeros64(ctrl)
			}
			switch {
			case bsDist < 0 && ctrlDist < 0:
				i += scanned
				continue
			case ctrlDist >= 0 && (bsDist < 0 || ctrlDist < bsDist):
				return dst[:base+ctrlDist],
					sjerr.At(sjerr.CodeUnescapedChars, int64(i+ctrlDist))
			}
			dst = dst[:base+bsDist]
			escapePos := i + bsDist
			var err error
			dst, i, err = appendEscape(b, escapePos, last, dst)
			if err != nil {
				return dst, err
			}
			if b[escapePos+1] != 'u' {
				for i+1 < last && b[i] == '\\' && b[i+1] != 'u' {
					r, ok := SimpleEscapeResult(b[i+1])
					if !ok {
						return dst, sjerr.At(sjerr.CodeString, int64(i))
					}
					dst = append(dst, r)
					i += 2
				}
			} else {
				// Adjacent unicode escapes decode directly instead of
				// rescanning after each escape.
				dst, i, err = appendUnicodeRun(b, i, last, dst)
				if err != nil {
					return dst, err
				}
			}
			continue
		}

		// The closing quote is already known from stage 1. The chunk scan
		// only needs to find backslashes and unescaped control bytes. It
		// runs only when 32 content bytes lie before the closing quote, so
		// the copy never reads past the token. Copied bytes past the first
		// event are truncated away below.
		if i+32 <= last {
			base := len(dst)
			if cap(dst)-base < 32 {
				dst = append(dst, make([]byte, 32)...)
			} else {
				dst = dst[:base+32]
			}
			m := copyAndFind32(b[i:i+32], dst[base:base+32])
			bs, ctrl := m.backslashes, m.controls
			bsDist, ctrlDist := -1, -1
			if bs != 0 {
				bsDist = bits.TrailingZeros64(bs)
			}
			if ctrl != 0 {
				ctrlDist = bits.TrailingZeros64(ctrl)
			}
			switch {
			case bsDist < 0 && ctrlDist < 0:
				i += 32
				continue
			case ctrlDist >= 0 && (bsDist < 0 || ctrlDist < bsDist):
				return dst[:base+ctrlDist],
					sjerr.At(sjerr.CodeUnescapedChars, int64(i+ctrlDist))
			}
			// A backslash is the first event. Keep the plain prefix that the
			// chunk scan already wrote, then decode the escape.
			dst = dst[:base+bsDist]
			escapePos := i + bsDist
			var err error
			dst, i, err = appendEscape(b, escapePos, last, dst)
			if err != nil {
				return dst, err
			}
			// Consume adjacent simple escapes without returning to the chunk
			// scan so a run of escapes costs one chunk scan.
			if b[escapePos+1] != 'u' {
				for i+1 < last && b[i] == '\\' && b[i+1] != 'u' {
					r, ok := SimpleEscapeResult(b[i+1])
					if !ok {
						return dst, sjerr.At(sjerr.CodeString, int64(i))
					}
					dst = append(dst, r)
					i += 2
				}
			} else {
				// Adjacent unicode escapes decode directly instead of
				// rescanning after each escape. No bytes sit between adjacent
				// escapes, so no control-byte error can be skipped.
				dst, i, err = appendUnicodeRun(b, i, last, dst)
				if err != nil {
					return dst, err
				}
			}
			continue
		}

		// Scan one word for backslashes or control bytes.
		if i+8 <= last {
			w := binary.LittleEndian.Uint64(b[i:])
			special := stage1.GatherBits(stage1.EqMaskBytes(w, '\\') | stage1.CtrlMaskBytes(w))
			if special == 0 {
				dst = append(dst, b[i:i+8]...)
				i += 8
				continue
			}
		}
		c := b[i]
		switch {
		case c == '\\':
			var err error
			dst, i, err = appendEscape(b, i, last, dst)
			if err != nil {
				return dst, err
			}
		case c < 0x20:
			return dst, sjerr.At(sjerr.CodeUnescapedChars, int64(i))
		default:
			dst = append(dst, c)
			i++
		}
	}
	return dst, nil
}

// SimpleEscapeResult maps the byte after a backslash to its decoded byte for
// the one-byte escapes. The second result is false for every other byte,
// including 'u', which ParseUnicodeEscape handles separately.
func SimpleEscapeResult(c byte) (byte, bool) {
	switch c {
	case '"', '\\', '/':
		return c, true
	case 'b':
		return '\b', true
	case 'f':
		return '\f', true
	case 'n':
		return '\n', true
	case 'r':
		return '\r', true
	case 't':
		return '\t', true
	}
	return 0, false
}

// appendEscape decodes the escape at b[i]=='\\' and appends the decoded bytes
// to dst. It returns the index just past the escape. Error offsets point at
// the backslash for a bad or truncated escape, or at the byte just past a
// \uXXXX escape for a lone surrogate.
func appendEscape(b []byte, i int, last int, dst []byte) ([]byte, int, error) {
	if i+1 >= last {
		return dst, i, sjerr.At(sjerr.CodeString, int64(i))
	}
	if r, ok := SimpleEscapeResult(b[i+1]); ok {
		return append(dst, r), i + 2, nil
	}
	if b[i+1] != 'u' {
		return dst, i, sjerr.At(sjerr.CodeString, int64(i))
	}
	cp, n, err := ParseUnicodeEscape(b, i, last)
	if err != nil {
		return dst, i, err
	}
	i = n
	if cp >= 0xD800 && cp <= 0xDBFF {
		// High surrogate: require a low surrogate.
		if i+1 < last && b[i] == '\\' && b[i+1] == 'u' {
			lo, n2, err := ParseUnicodeEscape(b, i, last)
			if err != nil {
				return dst, i, err
			}
			if lo < 0xDC00 || lo > 0xDFFF {
				return dst, i, sjerr.At(sjerr.CodeString, int64(i))
			}
			cp = 0x10000 + ((cp - 0xD800) << 10) + (lo - 0xDC00)
			i = n2
		} else {
			return dst, i, sjerr.At(sjerr.CodeString, int64(i))
		}
	} else if cp >= 0xDC00 && cp <= 0xDFFF {
		return dst, i, sjerr.At(sjerr.CodeString, int64(i))
	}
	return appendRune(dst, cp), i, nil
}

// appendUnicodeRun decodes a run of adjacent \uXXXX escapes starting at
// b[i]=='\\'. It keeps the exact error offsets of appendEscape: bad hex or a
// truncated escape reports the start of the escape, and a missing or invalid
// low surrogate reports the index just past the high surrogate escape or the
// start of the following malformed escape.
func appendUnicodeRun(b []byte, i int, last int, dst []byte) ([]byte, int, error) {
	if last > len(b) {
		last = len(b)
	}
	if haveUnicodeRunASM {
		for {
			if i+1 >= last || b[i] != '\\' || b[i+1] != 'u' {
				return dst, i, nil
			}
			if cap(dst)-len(dst) < 64 {
				dst = append(dst, make([]byte, 64)...)
				dst = dst[:len(dst)-64]
			}
			nn, ni, st := decodeUnicodeRun(
				&b[0], i, last, unsafe.SliceData(dst), len(dst), cap(dst),
				&hexDecode32[0][0],
			)
			dst = dst[:nn]
			i = ni
			if st == 0 {
				return dst, i, nil
			}
			if st == 2 {
				continue
			}
			return appendUnicodeRunSlow(b, i, last, dst)
		}
	}
	for {
		if i+1 >= last || b[i] != '\\' || b[i+1] != 'u' {
			return dst, i, nil
		}
		if i+6 > last {
			return appendUnicodeRunSlow(b, i, last, dst)
		}
		buf := dst[:cap(dst)]
		n := len(dst)
		maxIter := (cap(dst) - n) >> 2
		for range maxIter {
			if i+6 > last {
				return appendUnicodeRunSlow(b, i, last, buf[:n])
			}
			cp := hexDecode32[0][b[i+2]] | hexDecode32[1][b[i+3]] |
				hexDecode32[2][b[i+4]] | hexDecode32[3][b[i+5]]
			if cp > 0xFFFF || (cp >= 0xD800 && cp <= 0xDFFF) {
				return appendUnicodeRunSlow(b, i, last, buf[:n])
			}
			switch {
			case cp < 0x80:
				buf[n] = byte(cp)
				n++
			case cp < 0x800:
				buf[n] = 0xC0 | byte(cp>>6)
				buf[n+1] = 0x80 | byte(cp&0x3F)
				n += 2
			default:
				buf[n] = 0xE0 | byte(cp>>12)
				buf[n+1] = 0x80 | byte((cp>>6)&0x3F)
				buf[n+2] = 0x80 | byte(cp&0x3F)
				n += 3
			}
			i += 6
			if i+6 > last || b[i] != '\\' || b[i+1] != 'u' {
				return buf[:n], i, nil
			}
		}
		dst = buf[:n]
	}
}

var hexDecode32 = func() [4][256]uint32 {
	var t [4][256]uint32
	for row := range t {
		for k := range t[row] {
			t[row][k] = 0xFFFFFFFF
		}
	}
	shifts := [4]uint{12, 8, 4, 0}
	for k := range 256 {
		d := int(hexTable[k])
		if d < 0 {
			continue
		}
		u := uint32(d)
		for row, sh := range shifts {
			t[row][k] = u << sh
		}
	}
	return t
}()

// appendUnicodeRunSlow decodes a unicode escape run with full error checking
// and surrogate-pair handling. The fast path delegates to it on surrogates,
// malformed hex, and truncated escapes.
func appendUnicodeRunSlow(b []byte, i int, last int, dst []byte) ([]byte, int, error) {
	n := len(dst)
	buf := dst[:cap(dst)]
	for i+1 < last && b[i] == '\\' && b[i+1] == 'u' {
		cp, next, err := ParseUnicodeEscape(b, i, last)
		if err != nil {
			return buf[:n], i, err
		}
		j := next
		if cp >= 0xD800 && cp <= 0xDBFF {
			if j+1 < last && b[j] == '\\' && b[j+1] == 'u' {
				lo, nextPair, pairErr := ParseUnicodeEscape(b, j, last)
				if pairErr != nil {
					return buf[:n], j, pairErr
				}
				if lo < 0xDC00 || lo > 0xDFFF {
					return buf[:n], j, sjerr.At(sjerr.CodeString, int64(j))
				}
				cp = 0x10000 + ((cp - 0xD800) << 10) + (lo - 0xDC00)
				j = nextPair
			} else {
				return buf[:n], i, sjerr.At(sjerr.CodeString, int64(j))
			}
		} else if cp >= 0xDC00 && cp <= 0xDFFF {
			return buf[:n], i, sjerr.At(sjerr.CodeString, int64(j))
		}
		switch {
		case cp < 0x80:
			buf[n] = byte(cp)
			n++
		case cp < 0x800:
			buf[n] = 0xC0 | byte(cp>>6)
			buf[n+1] = 0x80 | byte(cp&0x3F)
			n += 2
		case cp < 0x10000:
			buf[n] = 0xE0 | byte(cp>>12)
			buf[n+1] = 0x80 | byte((cp>>6)&0x3F)
			buf[n+2] = 0x80 | byte(cp&0x3F)
			n += 3
		default:
			buf[n] = 0xF0 | byte(cp>>18)
			buf[n+1] = 0x80 | byte((cp>>12)&0x3F)
			buf[n+2] = 0x80 | byte((cp>>6)&0x3F)
			buf[n+3] = 0x80 | byte(cp&0x3F)
			n += 4
		}
		i = j
	}
	return buf[:n], i, nil
}

// ParseUnicodeEscape parses \uXXXX at b[i]=='\\'. It returns the code point
// and the index just past the escape. A truncated or malformed escape returns
// an *sjerr.Error with CodeString at offset i.
func ParseUnicodeEscape(b []byte, i int, last int) (int, int, error) {
	if last > len(b) {
		last = len(b)
	}
	if i+6 > last {
		return 0, i, sjerr.At(sjerr.CodeString, int64(i))
	}
	t := &hexDecode32
	v := t[0][b[i+2]] | t[1][b[i+3]] | t[2][b[i+4]] | t[3][b[i+5]]
	if v > 0xFFFF {
		return 0, i, sjerr.At(sjerr.CodeString, int64(i))
	}
	return int(v), i + 6, nil
}

// hexTable maps an ASCII byte to its hex digit value, or -1 when the byte is
// not a hex digit.
var hexTable = [256]int8{
	-1, -1, -1, -1, -1, -1, -1, -1, -1, -1, -1, -1, -1, -1, -1, -1,
	-1, -1, -1, -1, -1, -1, -1, -1, -1, -1, -1, -1, -1, -1, -1, -1,
	-1, -1, -1, -1, -1, -1, -1, -1, -1, -1, -1, -1, -1, -1, -1, -1,
	0, 1, 2, 3, 4, 5, 6, 7, 8, 9, -1, -1, -1, -1, -1, -1,
	-1, 10, 11, 12, 13, 14, 15, -1, -1, -1, -1, -1, -1, -1, -1, -1,
	-1, -1, -1, -1, -1, -1, -1, -1, -1, -1, -1, -1, -1, -1, -1, -1,
	-1, 10, 11, 12, 13, 14, 15, -1, -1, -1, -1, -1, -1, -1, -1, -1,
	-1, -1, -1, -1, -1, -1, -1, -1, -1, -1, -1, -1, -1, -1, -1, -1,
	-1, -1, -1, -1, -1, -1, -1, -1, -1, -1, -1, -1, -1, -1, -1, -1,
	-1, -1, -1, -1, -1, -1, -1, -1, -1, -1, -1, -1, -1, -1, -1, -1,
	-1, -1, -1, -1, -1, -1, -1, -1, -1, -1, -1, -1, -1, -1, -1, -1,
	-1, -1, -1, -1, -1, -1, -1, -1, -1, -1, -1, -1, -1, -1, -1, -1,
	-1, -1, -1, -1, -1, -1, -1, -1, -1, -1, -1, -1, -1, -1, -1, -1,
	-1, -1, -1, -1, -1, -1, -1, -1, -1, -1, -1, -1, -1, -1, -1, -1,
	-1, -1, -1, -1, -1, -1, -1, -1, -1, -1, -1, -1, -1, -1, -1, -1,
	-1, -1, -1, -1, -1, -1, -1, -1, -1, -1, -1, -1, -1, -1, -1, -1,
}

// appendRune encodes cp as UTF-8 without the RuneError replacement that
// utf8.EncodeRune applies to surrogates. Callers reject surrogates first.
func appendRune(dst []byte, cp int) []byte {
	switch {
	case cp < 0x80:
		return append(dst, byte(cp))
	case cp < 0x800:
		return append(dst, 0xC0|byte(cp>>6), 0x80|byte(cp&0x3F))
	case cp < 0x10000:
		return append(dst, 0xE0|byte(cp>>12), 0x80|byte((cp>>6)&0x3F),
			0x80|byte(cp&0x3F))
	default:
		return append(dst, 0xF0|byte(cp>>18), 0x80|byte((cp>>12)&0x3F),
			0x80|byte((cp>>6)&0x3F), 0x80|byte(cp&0x3F))
	}
}

// DecodeBodyInPlace decodes simple escapes and three-byte BMP \u escapes in
// place over a raw string body copy. ok=false means the caller must run the
// general unescaper.
func DecodeBodyInPlace(raw []byte) (int, bool) { return decodeBodyInPlace(raw) }
