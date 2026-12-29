package utf8

import "encoding/binary"

// This file proves validity for long strings of three-byte sequences, which
// dominate non-ASCII CJK text. The prover returns false as soon as a byte
// does not fit that shape, including for valid text of another shape, so the
// caller can fall back to the exact validator in utf8_swar.go. A true result
// always means valid UTF-8.

// Byte masks and patterns for a word of three-byte sequences. A phase is the
// offset of the word in the text modulo three; the lead byte of a sequence
// sits at phase zero.
//
//	u3Mask[p]:  0xF0 at lead lanes and 0xC0 at continuation lanes
//	u3Pat[p]:   0xE0 at lead lanes and 0x80 at continuation lanes
//	u3LeadLo[p]: 0x0F at lead lanes, to read the lead's low nibble
//	u3LeadH[p]: 0x10 at lead lanes, to hold the next byte's bit 5
var (
	u3Mask   [3]uint64
	u3Pat    [3]uint64
	u3LeadLo [3]uint64
	u3LeadH  [3]uint64
)

func init() {
	for p := range 3 {
		for j := range 8 {
			sh := uint(8 * j)
			if (p+j)%3 == 0 {
				u3Mask[p] |= 0xF0 << sh
				u3Pat[p] |= 0xE0 << sh
				u3LeadLo[p] |= 0x0F << sh
				u3LeadH[p] |= 0x10 << sh
			} else {
				u3Mask[p] |= 0xC0 << sh
				u3Pat[p] |= 0x80 << sh
			}
		}
	}
}

// u3LeadViolation reports a nonzero value when a lead byte at a lane of w
// breaks its second-byte rule. A 0xE0 lead needs a second byte of at least
// 0xA0 to avoid an overlong form, and a 0xED lead needs a second byte below
// 0xA0 to avoid a surrogate. Bit 5 of the second byte separates both cases,
// so the lead's low nibble is compared against 0 or 0x0D as that bit selects.
// nxt supplies the second byte for a lead in the top lane; it is used only
// when phase is 2, where the top lane is a lead.
func u3LeadViolation(w uint64, phase int, nxt uint64) uint64 {
	z := w & u3LeadLo[phase]
	b5 := (w >> 9) & u3LeadH[phase]
	if phase == 2 {
		b5 |= (nxt & 0x20) << 55
	}
	x := z ^ ((b5 >> 4) * 0x0D)
	// x + 0x0F reaches bit 4 of its lane only when the low nibble of x is
	// not zero, so the lanes where bit 4 stays clear are the violations.
	return ((x + 0x0F0F0F0F0F0F0F0F) & u3LeadH[phase]) ^ u3LeadH[phase]
}

// u3WordFits reports whether the eight bytes at b[off:] match the byte
// pattern of three-byte sequences at offset off.
func u3WordFits(b []byte, off int) bool {
	p := off % 3
	return (binary.LittleEndian.Uint64(b[off:])^u3Pat[p])&u3Mask[p] == 0
}

// valid3Bytes reports whether b is a whole number of three-byte UTF-8
// sequences.
func valid3Bytes(b []byte) bool {
	n := len(b)
	if n < 3 || n%3 != 0 {
		return false
	}
	if n < 24 {
		return valid3Scalar(b)
	}
	i := 0
	for ; i+48 <= n; i += 48 {
		w0 := binary.LittleEndian.Uint64(b[i:])
		w1 := binary.LittleEndian.Uint64(b[i+8:])
		w2 := binary.LittleEndian.Uint64(b[i+16:])
		if (w0^u3Pat[0])&u3Mask[0]|(w1^u3Pat[2])&u3Mask[2]|(w2^u3Pat[1])&u3Mask[1] != 0 {
			return false
		}
		if u3LeadViolation(w0, 0, 0)|u3LeadViolation(w1, 2, w2)|u3LeadViolation(w2, 1, 0) != 0 {
			return false
		}
		w3 := binary.LittleEndian.Uint64(b[i+24:])
		w4 := binary.LittleEndian.Uint64(b[i+32:])
		w5 := binary.LittleEndian.Uint64(b[i+40:])
		if (w3^u3Pat[0])&u3Mask[0]|(w4^u3Pat[2])&u3Mask[2]|(w5^u3Pat[1])&u3Mask[1] != 0 {
			return false
		}
		if u3LeadViolation(w3, 0, 0)|u3LeadViolation(w4, 2, w5)|u3LeadViolation(w5, 1, 0) != 0 {
			return false
		}
	}
	for ; i+24 <= n; i += 24 {
		w0 := binary.LittleEndian.Uint64(b[i:])
		w1 := binary.LittleEndian.Uint64(b[i+8:])
		w2 := binary.LittleEndian.Uint64(b[i+16:])
		if (w0^u3Pat[0])&u3Mask[0]|(w1^u3Pat[2])&u3Mask[2]|(w2^u3Pat[1])&u3Mask[1] != 0 {
			return false
		}
		if u3LeadViolation(w0, 0, 0)|u3LeadViolation(w1, 2, w2)|u3LeadViolation(w2, 1, 0) != 0 {
			return false
		}
	}
	if i < n {
		// n and 24 are both multiples of three, so the last 24 bytes start
		// at a lead byte. They overlap bytes that are already known to be
		// valid, which a second check accepts.
		w0 := binary.LittleEndian.Uint64(b[n-24:])
		w1 := binary.LittleEndian.Uint64(b[n-16:])
		w2 := binary.LittleEndian.Uint64(b[n-8:])
		if (w0^u3Pat[0])&u3Mask[0]|(w1^u3Pat[2])&u3Mask[2]|(w2^u3Pat[1])&u3Mask[1] != 0 {
			return false
		}
		if u3LeadViolation(w0, 0, 0)|u3LeadViolation(w1, 2, w2)|u3LeadViolation(w2, 1, 0) != 0 {
			return false
		}
	}
	return true
}

// valid3Scalar validates fewer than 24 bytes of three-byte sequences.
func valid3Scalar(b []byte) bool {
	for i := 0; i < len(b); i += 3 {
		c0, c1, c2 := b[i], b[i+1], b[i+2]
		if c0 < 0xE0 || c0 > 0xEF || c1 < 0x80 || c1 > 0xBF || c2 < 0x80 || c2 > 0xBF {
			return false
		}
		if c0 == 0xE0 && c1 < 0xA0 || c0 == 0xED && c1 >= 0xA0 {
			return false
		}
	}
	return true
}

// proveFast reports whether a long byte string is proved to be a whole
// number of three-byte sequences. Text of another shape returns false and
// falls back to the exact validator. The callers only route strings whose
// first byte is a three-byte lead and whose length is at least 256 to this
// function: short strings do not pay for the gate checks or a scan that will
// fail on mixed text.
func proveFast(b []byte) bool {
	n := len(b)
	if n%3 != 0 {
		return false
	}
	// Sample the first, last, and middle words. A string of another shape
	// that starts with a three-byte lead usually fails a gate before the
	// full scan.
	if !u3WordFits(b, 0) || !u3WordFits(b, n-8) || !u3WordFits(b, n/2&^7) {
		return false
	}
	return valid3Bytes(b)
}
