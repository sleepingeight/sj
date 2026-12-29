package utf8

import "encoding/binary"

// utf8PairTable classifies two input bytes at a time for the SWAR validator.
// Each byte adds one bit to each 8-bit class lane of the entry:
//
//	lane 0: continuation byte (0x80..0xBF)
//	lane 1: lead byte (0xC2..0xF4)
//	lane 2: three-byte or four-byte lead (0xE0..0xF4)
//	lane 3: four-byte lead (0xF0..0xF4)
//	lane 4: raw byte with bit 5 set, to check constrained leads
//	lane 5: invalid high byte (0xC0, 0xC1, 0xF5..0xFF)
//	lane 6: constrained lead with low nibble 0 (0xE0, 0xF0)
//	lane 7: constrained lead with a different low nibble (0xED, 0xF4)
//
// The low input byte occupies bit 0 of each lane and the high input byte
// occupies bit 1. A combination of four pairs with shifts 0, 2, 4, and 6
// gives one byte-position mask per class for all eight bytes of a word.
var utf8PairTable = func() [65536]uint64 {
	const (
		contLane     = 0
		leadLane     = 1
		lead34Lane   = 2
		lead4Lane    = 3
		bit5Lane     = 4
		badLane      = 5
		special0Lane = 6
		specialXLane = 7
	)
	var single [256]uint64
	for i := range 256 {
		c := byte(i)
		var cont, lead, lead34, lead4, bad, special0, specialX bool
		switch {
		case c < 0x80:
		case c < 0xC0:
			cont = true
		case c == 0xC0 || c == 0xC1:
			bad = true
		case c < 0xE0:
			lead = true
		case c < 0xF0:
			lead, lead34 = true, true
			switch c {
			case 0xE0:
				special0 = true
			case 0xED:
				specialX = true
			}
		case c <= 0xF4:
			lead, lead34, lead4 = true, true, true
			switch c {
			case 0xF0:
				special0 = true
			case 0xF4:
				specialX = true
			}
		default:
			bad = true
		}
		var v uint64
		set := func(lane int, ok bool) {
			if ok {
				v |= 1 << (8 * uint(lane))
			}
		}
		set(contLane, cont)
		set(leadLane, lead)
		set(lead34Lane, lead34)
		set(lead4Lane, lead4)
		set(bit5Lane, c&0x20 != 0)
		set(badLane, bad)
		set(special0Lane, special0)
		set(specialXLane, specialX)
		single[i] = v
	}
	var t [65536]uint64
	for i := range t {
		t[i] = single[byte(i)] | single[byte(i>>8)]<<1
	}
	return t
}()

const (
	utf8HighBitLanes uint64 = 0x8080808080808080
	utf8LastLane     uint64 = 0x80 << 56
)

// utf8SpreadH maps an 8-bit position mask to the high bit of each byte in a
// 64-bit word.
var utf8SpreadH = func() [256]uint64 {
	var t [256]uint64
	for m := range 256 {
		var v uint64
		for i := range 8 {
			if m&(1<<uint(i)) != 0 {
				v |= uint64(0x80) << (8 * uint(i))
			}
		}
		t[m] = v
	}
	return t
}()

// Special continuation constraints that cross an 8-byte word boundary.
const (
	needE0Bit5 uint8 = 1 << iota
	needEDBit5Clear
	needF0Bit4
	needF4Bit4Clear
)

// wordClasses returns the eight class lanes for one eight-byte word. It uses
// the pair table.
func wordClasses(w uint64) uint64 {
	tbl := &utf8PairTable
	return tbl[uint16(w)] |
		tbl[uint16(w>>16)]<<2 |
		tbl[uint16(w>>32)]<<4 |
		tbl[uint16(w>>48)]<<6
}

// slowWordClass checks the constrained-lead details and the invalid-byte
// details for a non-ASCII word that needs them. The compiler does not inline
// this function, so the common validator loop for ASCII stays compact.
//
//go:noinline
func slowWordClass(w, classes uint64, carry, pending uint8) (uint8, uint8, bool) {
	if uint8(classes>>40) != 0 {
		return carry, pending, false
	}
	if pending != 0 {
		b5 := (w << 2) & 0x80
		b4 := (w << 3) & 0x80
		upper := b5 | b4
		pr := pending
		if pr&needE0Bit5 != 0 && b5 == 0 {
			return carry, pending, false
		}
		if pr&needEDBit5Clear != 0 && b5 != 0 {
			return carry, pending, false
		}
		if pr&needF0Bit4 != 0 && upper == 0 {
			return carry, pending, false
		}
		if pr&needF4Bit4Clear != 0 && upper != 0 {
			return carry, pending, false
		}
		pending = 0
	}
	sp0 := uint8(classes >> 48)
	spX := uint8(classes >> 56)
	if sp0|spX == 0 {
		return carry, pending, true
	}
	lead34 := uint8(classes >> 16)
	lead4 := uint8(classes >> 24)
	lead3 := lead34 &^ lead4
	e0 := sp0 & lead3
	f0 := sp0 & lead4
	ed := spX & lead3
	f4 := spX & lead4
	nextB5 := (w >> 6) & utf8HighBitLanes
	nextB4 := (w >> 5) & utf8HighBitLanes
	upper := nextB5 | nextB4
	within := utf8HighBitLanes &^ utf8LastLane
	tbl := &utf8SpreadH
	if m := tbl[e0] & within; m&^nextB5 != 0 {
		return carry, pending, false
	}
	if m := tbl[ed] & within; m&nextB5 != 0 {
		return carry, pending, false
	}
	if m := tbl[f0] & within; m&^upper != 0 {
		return carry, pending, false
	}
	if m := tbl[f4] & within; m&upper != 0 {
		return carry, pending, false
	}
	if e0&0x80 != 0 {
		pending |= needE0Bit5
	}
	if ed&0x80 != 0 {
		pending |= needEDBit5Clear
	}
	if f0&0x80 != 0 {
		pending |= needF0Bit4
	}
	if f4&0x80 != 0 {
		pending |= needF4Bit4Clear
	}
	return carry, pending, true
}

// checkWord validates one word and updates carry and pending. It returns the
// new state and whether the bytes are valid so far.
func checkWord(w uint64, carry, pending uint8) (uint8, uint8, bool) {
	if w&utf8HighBitLanes == 0 {
		if carry != 0 || pending != 0 {
			return carry, pending, false
		}
		return 0, 0, true
	}
	classes := wordClasses(w)
	leads := uint8(classes >> 8)
	l34 := uint8(classes >> 16)
	lead4 := uint8(classes >> 24)
	expected := uint16(carry) | uint16(leads)<<1 | uint16(l34)<<2 | uint16(lead4)<<3
	if uint8(classes) != uint8(expected) {
		return carry, pending, false
	}
	carry = uint8(expected >> 8)
	if uint8(classes>>40) != 0 || classes>>48 != 0 || pending != 0 {
		return slowWordClass(w, classes, carry, pending)
	}
	return carry, pending, true
}

// packHigh8 gathers the high bit of each byte of m into an eight-bit position
// mask. Bit i of the mask refers to byte i.
func packHigh8(m uint64) uint64 {
	const highs = utf8HighBitLanes
	x := (m & highs) >> 7
	return uint64(uint8((x * 0x0102040810204080) >> 56))
}

// validUTF8 validates b[:n] with a pair-table SWAR classifier. It preserves
// unicode/utf8.Valid semantics for surrogates, overlong encodings, out-of-range
// runes, and truncated sequences.
func validUTF8(b []byte, n int) bool {
	p := b[:n:n]
	if len(p) >= 256 {
		if c := p[0]; c >= 0xE0 && c <= 0xEF && proveFast(p) {
			return true
		}
	}
	var state uint64
	i := 0
	// The 128-byte loop classifies two blocks per iteration so the two
	// lookup chains overlap in the processor pipeline. Each block then
	// runs the same completion checks as the 64-byte loop below.
	for i+128 <= len(p) {
		blk := (*[128]byte)(p[i : i+128])
		w0 := binary.LittleEndian.Uint64(blk[0:8])
		w1 := binary.LittleEndian.Uint64(blk[8:16])
		w2 := binary.LittleEndian.Uint64(blk[16:24])
		w3 := binary.LittleEndian.Uint64(blk[24:32])
		w4 := binary.LittleEndian.Uint64(blk[32:40])
		w5 := binary.LittleEndian.Uint64(blk[40:48])
		w6 := binary.LittleEndian.Uint64(blk[48:56])
		w7 := binary.LittleEndian.Uint64(blk[56:64])
		v0 := binary.LittleEndian.Uint64(blk[64:72])
		v1 := binary.LittleEndian.Uint64(blk[72:80])
		v2 := binary.LittleEndian.Uint64(blk[80:88])
		v3 := binary.LittleEndian.Uint64(blk[88:96])
		v4 := binary.LittleEndian.Uint64(blk[96:104])
		v5 := binary.LittleEndian.Uint64(blk[104:112])
		v6 := binary.LittleEndian.Uint64(blk[112:120])
		v7 := binary.LittleEndian.Uint64(blk[120:128])
		if (w0|w1|w2|w3|w4|w5|w6|w7|v0|v1|v2|v3|v4|v5|v6|v7)&utf8HighBitLanes == 0 && state == 0 {
			i += 128
			continue
		}
		a0 := wordClasses(w0)
		a1 := wordClasses(w1)
		a2 := wordClasses(w2)
		a3 := wordClasses(w3)
		a4 := wordClasses(w4)
		a5 := wordClasses(w5)
		a6 := wordClasses(w6)
		a7 := wordClasses(w7)
		b0 := wordClasses(v0)
		b1 := wordClasses(v1)
		b2 := wordClasses(v2)
		b3 := wordClasses(v3)
		b4 := wordClasses(v4)
		b5c := wordClasses(v5)
		b6 := wordClasses(v6)
		b7 := wordClasses(v7)
		if (((a0|a1|a2|a3|a4|a5|a6|a7)|(b0|b1|b2|b3|b4|b5c|b6|b7))>>40)&0xff != 0 {
			return false
		}
		cont, lead, l34, lead4, b5, _, sp0, spX := transpose8x8(a0, a1, a2, a3, a4, a5, a6, a7)
		expected := (lead << 1) | (l34 << 2) | (lead4 << 3) | state&0xff
		if cont != expected {
			return false
		}
		carry := uint8(((lead >> 63) & 1) | (l34 >> 62) | (lead4 >> 61))
		pending := uint8(state >> 8)
		switch {
		case sp0|spX == 0 && pending == 0:
			state = uint64(carry)
		case (sp0|spX)&lead4 != 0 || pending&(needF0Bit4|needF4Bit4Clear) != 0:
			var ok bool
			state, ok = utf8BlockSlow(
				w0,
				w1,
				w2,
				w3,
				w4,
				w5,
				w6,
				w7,
				l34,
				lead4,
				b5,
				sp0,
				spX,
				carry,
				pending,
			)
			if !ok {
				return false
			}
		default:
			if pending != 0 {
				byte0 := byte(w0)
				if pending&needE0Bit5 != 0 && byte0&0x20 == 0 {
					return false
				}
				if pending&needEDBit5Clear != 0 && byte0&0x20 != 0 {
					return false
				}
				pending = 0
			}
			lead3 := l34 &^ lead4
			e0 := sp0 & lead3
			ed := spX & lead3
			if e0|ed != 0 {
				const lastBit = uint64(1) << 63
				within := ^lastBit
				nextB5 := b5 >> 1
				if e0&within&^nextB5 != 0 {
					return false
				}
				if ed&within&nextB5 != 0 {
					return false
				}
				if e0&lastBit != 0 {
					pending |= needE0Bit5
				}
				if ed&lastBit != 0 {
					pending |= needEDBit5Clear
				}
			}
			state = uint64(carry) | uint64(pending)<<8
		}
		cont, lead, l34, lead4, b5, _, sp0, spX = transpose8x8(b0, b1, b2, b3, b4, b5c, b6, b7)
		expected = (lead << 1) | (l34 << 2) | (lead4 << 3) | state&0xff
		if cont != expected {
			return false
		}
		carry = uint8(((lead >> 63) & 1) | (l34 >> 62) | (lead4 >> 61))
		pending = uint8(state >> 8)
		switch {
		case sp0|spX == 0 && pending == 0:
			state = uint64(carry)
		case (sp0|spX)&lead4 != 0 || pending&(needF0Bit4|needF4Bit4Clear) != 0:
			var ok bool
			state, ok = utf8BlockSlow(
				v0,
				v1,
				v2,
				v3,
				v4,
				v5,
				v6,
				v7,
				l34,
				lead4,
				b5,
				sp0,
				spX,
				carry,
				pending,
			)
			if !ok {
				return false
			}
		default:
			if pending != 0 {
				byte0 := byte(v0)
				if pending&needE0Bit5 != 0 && byte0&0x20 == 0 {
					return false
				}
				if pending&needEDBit5Clear != 0 && byte0&0x20 != 0 {
					return false
				}
				pending = 0
			}
			lead3 := l34 &^ lead4
			e0 := sp0 & lead3
			ed := spX & lead3
			if e0|ed != 0 {
				const lastBit = uint64(1) << 63
				within := ^lastBit
				nextB5 := b5 >> 1
				if e0&within&^nextB5 != 0 {
					return false
				}
				if ed&within&nextB5 != 0 {
					return false
				}
				if e0&lastBit != 0 {
					pending |= needE0Bit5
				}
				if ed&lastBit != 0 {
					pending |= needEDBit5Clear
				}
			}
			state = uint64(carry) | uint64(pending)<<8
		}
		i += 128
	}
	for i+64 <= len(p) {
		blk := (*[64]byte)(p[i : i+64])
		w0 := binary.LittleEndian.Uint64(blk[0:8])
		w1 := binary.LittleEndian.Uint64(blk[8:16])
		w2 := binary.LittleEndian.Uint64(blk[16:24])
		w3 := binary.LittleEndian.Uint64(blk[24:32])
		w4 := binary.LittleEndian.Uint64(blk[32:40])
		w5 := binary.LittleEndian.Uint64(blk[40:48])
		w6 := binary.LittleEndian.Uint64(blk[48:56])
		w7 := binary.LittleEndian.Uint64(blk[56:64])
		if (w0|w1|w2|w3|w4|w5|w6|w7)&utf8HighBitLanes == 0 && state == 0 {
			i += 64
			continue
		}
		c0 := wordClasses(w0)
		c1 := wordClasses(w1)
		c2 := wordClasses(w2)
		c3 := wordClasses(w3)
		c4 := wordClasses(w4)
		c5 := wordClasses(w5)
		c6 := wordClasses(w6)
		c7 := wordClasses(w7)
		if ((c0|c1|c2|c3|c4|c5|c6|c7)>>40)&0xff != 0 {
			return false
		}
		cont, lead, l34, lead4, b5, _, sp0, spX := transpose8x8(c0, c1, c2, c3, c4, c5, c6, c7)
		expected := (lead << 1) | (l34 << 2) | (lead4 << 3) | state&0xff
		if cont != expected {
			return false
		}
		carry := uint8(((lead >> 63) & 1) | (l34 >> 62) | (lead4 >> 61))
		pending := uint8(state >> 8)
		if sp0|spX == 0 && pending == 0 {
			state = uint64(carry)
			i += 64
			continue
		}
		if (sp0|spX)&lead4 != 0 || pending&(needF0Bit4|needF4Bit4Clear) != 0 {
			var ok bool
			state, ok = utf8BlockSlow(
				w0,
				w1,
				w2,
				w3,
				w4,
				w5,
				w6,
				w7,
				l34,
				lead4,
				b5,
				sp0,
				spX,
				carry,
				pending,
			)
			if !ok {
				return false
			}
			i += 64
			continue
		}
		// Only constrained three-byte leads (0xE0, 0xED) and their carried
		// state remain here. The four-byte lead cases above are rare and
		// use their own slower validator.
		if pending != 0 {
			b0 := byte(w0)
			if pending&needE0Bit5 != 0 && b0&0x20 == 0 {
				return false
			}
			if pending&needEDBit5Clear != 0 && b0&0x20 != 0 {
				return false
			}
			pending = 0
		}
		lead3 := l34 &^ lead4
		e0 := sp0 & lead3
		ed := spX & lead3
		if e0|ed != 0 {
			const lastBit = uint64(1) << 63
			within := ^lastBit
			nextB5 := b5 >> 1
			if e0&within&^nextB5 != 0 {
				return false
			}
			if ed&within&nextB5 != 0 {
				return false
			}
			if e0&lastBit != 0 {
				pending |= needE0Bit5
			}
			if ed&lastBit != 0 {
				pending |= needEDBit5Clear
			}
		}
		state = uint64(carry) | uint64(pending)<<8
		i += 64
	}
	carry, pending := uint8(state), uint8(state>>8)
	for i+8 <= len(p) {
		w := binary.LittleEndian.Uint64(p[i:])
		i += 8
		var ok bool
		carry, pending, ok = checkWord(w, carry, pending)
		if !ok {
			return false
		}
	}
	if i < len(p) {
		pad := [8]byte{' ', ' ', ' ', ' ', ' ', ' ', ' ', ' '}
		copy(pad[:], p[i:])
		w := binary.LittleEndian.Uint64(pad[:])
		var ok bool
		carry, pending, ok = checkWord(w, carry, pending)
		if !ok {
			return false
		}
	}
	return carry == 0 && pending == 0
}
