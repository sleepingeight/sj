// Package strings scans and decodes JSON strings.
package strings

import (
	"encoding/binary"
	"math/bits"

	"github.com/sleepingeight/sj"

	"github.com/sleepingeight/sj/internal/scan"
)

// stringChunkMasks holds backslash and control masks for one string chunk.
// Bit k of a field refers to byte k of the chunk.
type stringChunkMasks struct {
	backslashes uint64
	controls    uint64
}

// copyAndFind32 copies 32 bytes from src to dst and returns the backslash
// and control masks for the chunk. Both slices must hold at least 32 bytes.
func copyAndFind32(src []byte, dst []byte) stringChunkMasks {
	copy(dst, src[:32])
	var m stringChunkMasks
	for k := range 4 {
		w := binary.LittleEndian.Uint64(src[k*8:])
		shift := uint(k * 8)
		m.backslashes |= uint64(scan.GatherBits(scan.EqMaskBytes(w, '\\'))) << shift
		m.controls |= uint64(scan.GatherBits(scan.CtrlMaskBytes(w))) << shift
	}
	return m
}

// copyAndFind64 copies up to 64 bytes from src to dst and returns the masks
// and the number of bytes it scanned. Both slices must hold at least 64 bytes.
// When an event occurs in the first 32 bytes, the call copies only those bytes
// and returns the count 32.
func copyAndFind64(src []byte, dst []byte) (stringChunkMasks, int) {
	copy(dst[:32], src[:32])
	var m stringChunkMasks
	for k := range 4 {
		w := binary.LittleEndian.Uint64(src[k*8:])
		shift := uint(k * 8)
		m.backslashes |= uint64(scan.GatherBits(scan.EqMaskBytes(w, '\\'))) << shift
		m.controls |= uint64(scan.GatherBits(scan.CtrlMaskBytes(w))) << shift
	}
	if m.backslashes|m.controls != 0 {
		return m, 32
	}
	copy(dst[32:64], src[32:64])
	for k := 4; k < 8; k++ {
		w := binary.LittleEndian.Uint64(src[k*8:])
		shift := uint(k * 8)
		m.backslashes |= uint64(scan.GatherBits(scan.EqMaskBytes(w, '\\'))) << shift
		m.controls |= uint64(scan.GatherBits(scan.CtrlMaskBytes(w))) << shift
	}
	return m, 64
}

// UnescapeString decodes the JSON string token b[start:end], with its opening
// and closing quotes, and appends the decoded bytes to dst. The scanner must
// already validate the token, so the closing quote at end-1 ends the string.
//
// UnescapeString returns the extended destination and an *sj.Error. The error
// code is CodeString for a malformed escape and CodeUnescapedChars for an
// unescaped control byte. On error, the returned destination contains the
// prefix that the call decoded successfully. Like encoding/json, an unpaired
// UTF-16 surrogate escape decodes to U+FFFD and does not fail.
//
// dst must not alias b. The decoder may overwrite bytes in dst's spare
// capacity beyond its input length. UnescapeString reserves capacity for the
// raw token content before it decodes. It does at most one allocation and may
// allocate even when the decoded result would fit in dst's spare capacity.
func UnescapeString(b []byte, start int, end int, dst []byte) ([]byte, error) {
	i := start + 1
	last := end - 1 // index of the closing quote
	if dst == nil {
		// A decoded token is never longer than its raw content, so one
		// reservation covers a fresh destination.
		dst = make([]byte, 0, end-start-2)
	}
	for i < last {
		// Handle an escape or control byte at the start directly. This path
		// avoids a speculative chunk copy that the code would discard.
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
					return dst, sj.ErrorAt(sj.CodeString, int64(i))
				}
				dst = append(dst, r)
				i += 2
			}
			continue
		} else if c < 0x20 {
			return dst, sj.ErrorAt(sj.CodeUnescapedChars, int64(i))
		}

		// When the 64-byte scan finds an event in the first 32 bytes, it returns
		// 32. Plain chunks use one call for 64 bytes.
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
					sj.ErrorAt(sj.CodeUnescapedChars, int64(i+ctrlDist))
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
						return dst, sj.ErrorAt(sj.CodeString, int64(i))
					}
					dst = append(dst, r)
					i += 2
				}
			} else {
				// Adjacent unicode escapes decode directly. The loop does not scan
				// again after each escape.
				dst, i, err = appendUnicodeRun(b, i, last, dst)
				if err != nil {
					return dst, err
				}
			}
			continue
		}

		// The scan already found the closing quote. The chunk scan only needs
		// to find backslashes and unescaped control bytes. It runs only when
		// 32 content bytes lie before the closing quote, so the copy never
		// reads past the token. The code removes copied bytes after the first
		// event below.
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
					sj.ErrorAt(sj.CodeUnescapedChars, int64(i+ctrlDist))
			}
			// A backslash is the first event. Keep the plain prefix that the
			// chunk scan already wrote. Then decode the escape.
			dst = dst[:base+bsDist]
			escapePos := i + bsDist
			var err error
			dst, i, err = appendEscape(b, escapePos, last, dst)
			if err != nil {
				return dst, err
			}
			// Decode adjacent simple escapes without a return to the chunk
			// scan. That way a run of escapes costs one chunk scan.
			if b[escapePos+1] != 'u' {
				for i+1 < last && b[i] == '\\' && b[i+1] != 'u' {
					r, ok := SimpleEscapeResult(b[i+1])
					if !ok {
						return dst, sj.ErrorAt(sj.CodeString, int64(i))
					}
					dst = append(dst, r)
					i += 2
				}
			} else {
				// Adjacent unicode escapes decode directly. The loop does not scan
				// again after each escape. No bytes sit between adjacent escapes,
				// so the loop cannot miss a control-byte error.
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
			special := scan.GatherBits(scan.EqMaskBytes(w, '\\') | scan.CtrlMaskBytes(w))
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
			return dst, sj.ErrorAt(sj.CodeUnescapedChars, int64(i))
		default:
			dst = append(dst, c)
			i++
		}
	}
	return dst, nil
}

// SimpleEscapeResult maps the byte after a backslash to its decoded byte for
// the one-byte escapes. The second result is false for all other bytes,
// including 'u'. ParseUnicodeEscape handles 'u' separately.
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
// to dst. It returns the index after the escape. For a bad or truncated
// escape, the error offset points at the backslash. An unpaired surrogate
// escape decodes to U+FFFD and does not consume the escape that follows. This
// matches encoding/json.
func appendEscape(b []byte, i int, last int, dst []byte) ([]byte, int, error) {
	if i+1 >= last {
		return dst, i, sj.ErrorAt(sj.CodeString, int64(i))
	}
	if r, ok := SimpleEscapeResult(b[i+1]); ok {
		return append(dst, r), i + 2, nil
	}
	if b[i+1] != 'u' {
		return dst, i, sj.ErrorAt(sj.CodeString, int64(i))
	}
	cp, n, err := ParseUnicodeEscape(b, i, last)
	if err != nil {
		return dst, i, err
	}
	i = n
	if cp >= 0xD800 && cp <= 0xDBFF {
		// High surrogate: pair it with a low surrogate escape that follows.
		if i+1 < last && b[i] == '\\' && b[i+1] == 'u' {
			lo, n2, err := ParseUnicodeEscape(b, i, last)
			if err != nil {
				return dst, i, err
			}
			if lo < 0xDC00 || lo > 0xDFFF {
				cp = replacementChar
			} else {
				cp = 0x10000 + ((cp - 0xD800) << 10) + (lo - 0xDC00)
				i = n2
			}
		} else {
			cp = replacementChar
		}
	} else if cp >= 0xDC00 && cp <= 0xDFFF {
		cp = replacementChar
	}
	return appendRune(dst, cp), i, nil
}

// replacementChar is the code point encoding/json produces for unpaired
// UTF-16 surrogate escapes.
const replacementChar = 0xFFFD

// appendUnicodeRun decodes a run of adjacent \uXXXX escapes that starts at
// b[i]=='\\'. It keeps the exact error offsets of appendEscape. Bad hex or a
// truncated escape reports the start of the escape. The slow path handles
// surrogate escapes and pairs them or substitutes U+FFFD.
func appendUnicodeRun(b []byte, i int, last int, dst []byte) ([]byte, int, error) {
	if last > len(b) {
		last = len(b)
	}
	for {
		if i+1 >= last || b[i] != '\\' || b[i+1] != 'u' {
			return dst, i, nil
		}
		if i+6 > last {
			return appendUnicodeRunSlow(b, i, last, dst)
		}
		if cap(dst)-len(dst) < 64 {
			dst = append(dst, make([]byte, 64)...)
			dst = dst[:len(dst)-64]
		}
		buf := dst[:cap(dst)]
		n := len(dst)
		for range (cap(dst) - n) >> 2 {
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

// appendUnicodeRunSlow decodes a unicode escape run with full error checks
// and supports surrogate pairs. The fast path calls it on surrogates, malformed
// hex, and truncated escapes. An unpaired surrogate escape decodes to U+FFFD
// and does not consume the escape that follows. This matches encoding/json.
func appendUnicodeRunSlow(b []byte, i int, last int, dst []byte) ([]byte, int, error) {
	n := len(dst)
	buf := dst[:cap(dst)]
	for i+1 < last && b[i] == '\\' && b[i+1] == 'u' {
		if cap(buf)-n < 4 {
			buf = append(buf[:n], make([]byte, 64)...)
			buf = buf[:cap(buf)]
		}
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
				if lo >= 0xDC00 && lo <= 0xDFFF {
					cp = 0x10000 + ((cp - 0xD800) << 10) + (lo - 0xDC00)
					j = nextPair
				} else {
					cp = replacementChar
				}
			} else {
				cp = replacementChar
			}
		} else if cp >= 0xDC00 && cp <= 0xDFFF {
			cp = replacementChar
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
// and the index after the escape. A truncated or malformed escape returns an
// *sj.Error with CodeString at offset i.
func ParseUnicodeEscape(b []byte, i int, last int) (int, int, error) {
	if last > len(b) {
		last = len(b)
	}
	if i+6 > last {
		return 0, i, sj.ErrorAt(sj.CodeString, int64(i))
	}
	t := &hexDecode32
	v := t[0][b[i+2]] | t[1][b[i+3]] | t[2][b[i+4]] | t[3][b[i+5]]
	if v > 0xFFFF {
		return 0, i, sj.ErrorAt(sj.CodeString, int64(i))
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

// appendRune encodes cp as UTF-8 and does not apply the RuneError replacement
// that utf8.EncodeRune applies to surrogates. Callers replace surrogates with
// U+FFFD first.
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
