package utf8

// transpose8x8 transposes an 8x8 matrix of bytes held in eight 64-bit words.
// Input word k holds matrix row k. Byte j of word k is element (k, j). Output
// word L holds column L: byte k of the output is element (k, L).
func transpose8x8(x0, x1, x2, x3, x4, x5, x6, x7 uint64) (d0, d1, d2, d3, d4, d5, d6, d7 uint64) {
	const (
		m1 = 0x00ff00ff00ff00ff
		m2 = 0x0000ffff0000ffff
		m4 = 0x00000000ffffffff
	)
	t := (x1 ^ (x0 >> 8)) & m1
	x0 ^= t << 8
	x1 ^= t
	t = (x3 ^ (x2 >> 8)) & m1
	x2 ^= t << 8
	x3 ^= t
	t = (x5 ^ (x4 >> 8)) & m1
	x4 ^= t << 8
	x5 ^= t
	t = (x7 ^ (x6 >> 8)) & m1
	x6 ^= t << 8
	x7 ^= t

	t = (x2 ^ (x0 >> 16)) & m2
	x0 ^= t << 16
	x2 ^= t
	t = (x3 ^ (x1 >> 16)) & m2
	x1 ^= t << 16
	x3 ^= t
	t = (x6 ^ (x4 >> 16)) & m2
	x4 ^= t << 16
	x6 ^= t
	t = (x7 ^ (x5 >> 16)) & m2
	x5 ^= t << 16
	x7 ^= t

	t = (x4 ^ (x0 >> 32)) & m4
	x0 ^= t << 32
	x4 ^= t
	t = (x5 ^ (x1 >> 32)) & m4
	x1 ^= t << 32
	x5 ^= t
	t = (x6 ^ (x2 >> 32)) & m4
	x2 ^= t << 32
	x6 ^= t
	t = (x7 ^ (x3 >> 32)) & m4
	x3 ^= t << 32
	x7 ^= t
	return x0, x1, x2, x3, x4, x5, x6, x7
}

// utf8BlockSlow handles the rare block cases: a constrained lead byte (0xE0,
// 0xED, 0xF0, 0xF4) or a pending constraint that crosses the block boundary.
// It updates the state and reports whether the block is valid.
//
//go:noinline
func utf8BlockSlow(
	w0, w1, w2, w3, w4, w5, w6, w7, l34, lead4, b5, sp0, spX uint64,
	carry, pending uint8,
) (uint64, bool) {
	if pending != 0 {
		b0 := byte(w0)
		if pending&needE0Bit5 != 0 && b0&0x20 == 0 {
			return 0, false
		}
		if pending&needEDBit5Clear != 0 && b0&0x20 != 0 {
			return 0, false
		}
		if pending&needF0Bit4 != 0 && b0&0x30 == 0 {
			return 0, false
		}
		if pending&needF4Bit4Clear != 0 && b0&0x30 != 0 {
			return 0, false
		}
		pending = 0
	}
	lead3 := l34 &^ lead4
	e0 := sp0 & lead3
	f0 := sp0 & lead4
	ed := spX & lead3
	f4 := spX & lead4
	if e0|f0|ed|f4 != 0 {
		const lastBit = uint64(1) << 63
		within := ^lastBit
		nextB5 := b5 >> 1
		if e0&within&^nextB5 != 0 {
			return 0, false
		}
		if ed&within&nextB5 != 0 {
			return 0, false
		}
		if f0|f4 != 0 {
			b4 := packHigh8(w0<<3) | packHigh8(w1<<3)<<8 |
				packHigh8(w2<<3)<<16 | packHigh8(w3<<3)<<24 |
				packHigh8(w4<<3)<<32 | packHigh8(w5<<3)<<40 |
				packHigh8(w6<<3)<<48 | packHigh8(w7<<3)<<56
			upper := nextB5 | b4>>1
			if f0&within&^upper != 0 {
				return 0, false
			}
			if f4&within&upper != 0 {
				return 0, false
			}
		}
		if e0&lastBit != 0 {
			pending |= needE0Bit5
		}
		if ed&lastBit != 0 {
			pending |= needEDBit5Clear
		}
		if f0&lastBit != 0 {
			pending |= needF0Bit4
		}
		if f4&lastBit != 0 {
			pending |= needF4Bit4Clear
		}
	}
	return uint64(carry) | uint64(pending)<<8, true
}
