package scan

import (
	"encoding/binary"
	"math/bits"
	"slices"

	"github.com/sleepingeight/sj"

	sjutf8 "github.com/sleepingeight/sj/internal/utf8"
)

// classPairTable maps two input bytes to bit-strided byte-class bits. Each
// input byte adds one bit to each class lane:
//
//	bits 0..7   quotes
//	bits 8..15  backslashes
//	bits 16..23 whitespace
//	bits 24..31 operators
//	bits 32..39 control bytes
//
// The low input byte of the pair occupies bit 0 of each lane and the high
// input byte occupies bit 1.
var classPairTable = func() [65536]uint64 {
	var single [256]uint64
	for i := range single {
		c := byte(i)
		var v uint64
		switch c {
		case '"':
			v |= 1 << 0
		case '\\':
			v |= 1 << 8
		}
		switch c {
		case ' ', '\t', '\n', '\r':
			v |= 1 << 16
		case '[', ']', '{', '}', ',', ':':
			v |= 1 << 24
		}
		if c < 0x20 {
			v |= 1 << 32
		}
		single[i] = v
	}
	var t [65536]uint64
	for i := range t {
		t[i] = single[byte(i)] | single[byte(i>>8)]<<1
	}
	return t
}()

// classifyWord returns the five class lanes for the eight bytes of w. It packs
// the lanes into one word. Quotes are in byte 0, backslashes in byte 1,
// whitespace in byte 2, operators in byte 3, and controls in byte 4.
func classifyWord(w uint64) uint64 {
	t := &classPairTable
	return t[uint16(w)] |
		t[uint16(w>>16)]<<2 |
		t[uint16(w>>32)]<<4 |
		t[uint16(w>>48)]<<6
}

// classifyBlock64 returns the 64-bit quote, backslash, whitespace, operator,
// and control masks for block, plus the OR of all input words for the
// non-ASCII check. Each pair-table lookup gives five class bytes per input
// word. The code transposes the first four classes with two butterfly stages
// and gathers the fourth class byte directly. It does not do a full 8x8
// transpose.
func classifyBlock64(block []byte) (q, bs, ws, op, ctrl, hw uint64) {
	tbl := &classPairTable
	p := (*[64]byte)(block)
	r0 := binary.LittleEndian.Uint64(p[0:8])
	r1 := binary.LittleEndian.Uint64(p[8:16])
	r2 := binary.LittleEndian.Uint64(p[16:24])
	r3 := binary.LittleEndian.Uint64(p[24:32])
	r4 := binary.LittleEndian.Uint64(p[32:40])
	r5 := binary.LittleEndian.Uint64(p[40:48])
	r6 := binary.LittleEndian.Uint64(p[48:56])
	r7 := binary.LittleEndian.Uint64(p[56:64])
	hw = r0 | r1 | r2 | r3 | r4 | r5 | r6 | r7
	r0 = tbl[uint16(r0)] |
		tbl[uint16(r0>>16)]<<2 |
		tbl[uint16(r0>>32)]<<4 |
		tbl[uint16(r0>>48)]<<6
	r1 = tbl[uint16(r1)] |
		tbl[uint16(r1>>16)]<<2 |
		tbl[uint16(r1>>32)]<<4 |
		tbl[uint16(r1>>48)]<<6
	r2 = tbl[uint16(r2)] |
		tbl[uint16(r2>>16)]<<2 |
		tbl[uint16(r2>>32)]<<4 |
		tbl[uint16(r2>>48)]<<6
	r3 = tbl[uint16(r3)] |
		tbl[uint16(r3>>16)]<<2 |
		tbl[uint16(r3>>32)]<<4 |
		tbl[uint16(r3>>48)]<<6
	r4 = tbl[uint16(r4)] |
		tbl[uint16(r4>>16)]<<2 |
		tbl[uint16(r4>>32)]<<4 |
		tbl[uint16(r4>>48)]<<6
	r5 = tbl[uint16(r5)] |
		tbl[uint16(r5>>16)]<<2 |
		tbl[uint16(r5>>32)]<<4 |
		tbl[uint16(r5>>48)]<<6
	r6 = tbl[uint16(r6)] |
		tbl[uint16(r6>>16)]<<2 |
		tbl[uint16(r6>>32)]<<4 |
		tbl[uint16(r6>>48)]<<6
	r7 = tbl[uint16(r7)] |
		tbl[uint16(r7>>16)]<<2 |
		tbl[uint16(r7>>32)]<<4 |
		tbl[uint16(r7>>48)]<<6
	ctrl = (r0 >> 32) | (r1>>32)<<8 | (r2>>32)<<16 | (r3>>32)<<24 |
		(r4>>32)<<32 | (r5>>32)<<40 | (r6>>32)<<48 | (r7>>32)<<56
	a0 := (r0 & 0xffffffff) | (r4&0xffffffff)<<32
	a1 := (r1 & 0xffffffff) | (r5&0xffffffff)<<32
	a2 := (r2 & 0xffffffff) | (r6&0xffffffff)<<32
	a3 := (r3 & 0xffffffff) | (r7&0xffffffff)<<32
	{
		const mask = 0x0000ffff0000ffff
		var t uint64
		t = ((a0 >> 16) ^ a2) & mask
		a2 ^= t
		a0 ^= t << 16
		t = ((a1 >> 16) ^ a3) & mask
		a3 ^= t
		a1 ^= t << 16
	}
	{
		const mask = 0x00ff00ff00ff00ff
		var t uint64
		t = ((a0 >> 8) ^ a1) & mask
		a1 ^= t
		a0 ^= t << 8
		t = ((a2 >> 8) ^ a3) & mask
		a3 ^= t
		a2 ^= t << 8
	}
	return a0, a1, a2, a3, ctrl, hw
}

// spreadQuotes expands an 8-bit quote mask to the bits of a 64-bit block
// prefix that marks "inside string". It returns the inclusive quote parity
// mask.
func spreadQuotes(quotes uint64) uint64 {
	quotes ^= quotes << 1
	quotes ^= quotes << 2
	quotes ^= quotes << 4
	quotes ^= quotes << 8
	quotes ^= quotes << 16
	quotes ^= quotes << 32
	return quotes
}

// emitMaskAt appends base+bit for every set bit in m to out and returns the
// number of indexes it writes. out must have room for 64 indexes, because a
// 64-bit mask has at most 64 set bits. The eight-way unroll shortens the
// serial chain for zero bits at the end, and the loop bound removes bounds
// checks.
func emitMaskAt(out []uint32, m uint64, base uint32) int {
	o := out[:64]
	i := 0
	for m != 0 {
		o[i] = base + uint32(bits.TrailingZeros64(m))
		m &= m - 1
		if m == 0 {
			return i + 1
		}
		o[i+1] = base + uint32(bits.TrailingZeros64(m))
		m &= m - 1
		if m == 0 {
			return i + 2
		}
		o[i+2] = base + uint32(bits.TrailingZeros64(m))
		m &= m - 1
		if m == 0 {
			return i + 3
		}
		o[i+3] = base + uint32(bits.TrailingZeros64(m))
		m &= m - 1
		if m == 0 {
			return i + 4
		}
		o[i+4] = base + uint32(bits.TrailingZeros64(m))
		m &= m - 1
		if m == 0 {
			return i + 5
		}
		o[i+5] = base + uint32(bits.TrailingZeros64(m))
		m &= m - 1
		if m == 0 {
			return i + 6
		}
		o[i+6] = base + uint32(bits.TrailingZeros64(m))
		m &= m - 1
		if m == 0 {
			return i + 7
		}
		o[i+7] = base + uint32(bits.TrailingZeros64(m))
		i += 8
		m &= m - 1
	}
	return i
}

// emitMaskExact appends base+bit for every set bit in m to out when out has a
// length equal to the number of set bits. The caller does not need 64 spare
// slots.
func emitMaskExact(out []uint32, m uint64, base uint32) int {
	i := 0
	for m != 0 {
		out[i] = base + uint32(bits.TrailingZeros64(m))
		i++
		m &= m - 1
	}
	return i
}

// emitMaskInto writes base+bit for every set bit in m into buf at pos. buf
// must have a length equal to its capacity. It grows buf only when the exact
// number of indexes does not fit, and it returns the buffer and the write
// position.
func emitMaskInto(buf []uint32, pos int, m uint64, base uint32) ([]uint32, int) {
	if cap(buf)-pos >= 64 {
		return buf, pos + emitMaskAt(buf[pos:], m, base)
	}
	need := bits.OnesCount64(m)
	if cap(buf)-pos < need {
		grown := slices.Grow(buf[:pos], need)
		buf = grown[:cap(grown)]
	}
	if cap(buf)-pos >= 64 {
		return buf, pos + emitMaskAt(buf[pos:], m, base)
	}
	return buf, pos + emitMaskExact(buf[pos:], m, base)
}

// scanBytesRange runs the byte-wise scanner over b[start:end].
func scanBytesRange(
	idx []uint32,
	b []byte,
	start, end int,
	inString, escaped, prevScalar, sawBackslash bool,
) ([]uint32, bool, bool, bool, bool, error) {
	for off := start; off < end; off++ {
		c := b[off]
		if c == '\\' {
			sawBackslash = true
		}
		if inString {
			if c < 0x20 {
				return idx, inString, escaped, prevScalar, sawBackslash,
					sj.ErrorAt(sj.CodeUnescapedChars, int64(off))
			}
			if escaped {
				escaped = false
				continue
			}
			switch c {
			case '\\':
				escaped = true
			case '"':
				idx = append(idx, uint32(off))
				inString = false
			}
			prevScalar = false
			continue
		}
		switch c {
		case '"':
			idx = append(idx, uint32(off))
			inString = true
			prevScalar = false
		case ' ', '\t', '\n', '\r':
			prevScalar = false
		case '[', ']', '{', '}', ',', ':':
			idx = append(idx, uint32(off))
			prevScalar = false
		default:
			if !prevScalar {
				idx = append(idx, uint32(off))
			}
			prevScalar = true
		}
	}
	return idx, inString, escaped, prevScalar, sawBackslash, nil
}

// blockAllHigh reports whether all 64 bytes of block are non-ASCII. The
// caller must pass a slice of at least 64 bytes. Such a block cannot contain
// a quote, backslash, whitespace, operator, or control byte.
func blockAllHigh(block []byte) bool {
	p := (*[64]byte)(block[:64])
	return (binary.LittleEndian.Uint64(p[0:8])&
		binary.LittleEndian.Uint64(p[8:16])&
		binary.LittleEndian.Uint64(p[16:24])&
		binary.LittleEndian.Uint64(p[24:32])&
		binary.LittleEndian.Uint64(p[32:40])&
		binary.LittleEndian.Uint64(p[40:48])&
		binary.LittleEndian.Uint64(p[48:56])&
		binary.LittleEndian.Uint64(p[56:64]))&swarHighs == swarHighs
}

// errUnclosedAllowed is the error that the scan returns for an unclosed
// string when the caller enabled Options.AllowUnclosedString. The caller only
// inspects the error code to set Result.UnclosedString, so one shared value
// avoids an allocation for each truncated stream window.
var errUnclosedAllowed error = sj.ErrorAt(sj.CodeUnclosedString, -1)

// scanIndexesTableRun scans b[:n] with pair-table classification one block at
// a time. It returns the structural indexes, with the two sentinels on
// success. It reports whether a backslash occurred in the scanned prefix and
// whether any byte with the high bit set appeared. It also returns any
// structural error. st optionally enables brace masks and padded tail scratch.
func scanIndexesTableRun(
	b []byte,
	n int,
	indexes []uint32,
	st *scanState,
) ([]uint32, bool, bool, error) {
	validate := st != nil && st.validate && n >= 0 && n <= len(b)
	if n < 0 {
		n = 0
	}
	if n > len(b) {
		n = len(b)
	}
	buf := indexes[:cap(indexes)]
	pos := 0
	limit := len(buf) - 64
	var inString, escaped, prevScalar, sawBackslash bool
	var wordOr uint64
	off := 0
	tbl := &classPairTable
	for off+64 <= n {
		block := b[off : off+64]
		if blockAllHigh(block) {
			// Every byte is non-ASCII: no quote, backslash, whitespace, operator, or
			// control byte can occur.
			wordOr |= swarHighs
			if inString {
				escaped = false
				prevScalar = false
			} else if !prevScalar {
				if pos <= limit {
					buf[pos] = uint32(off)
					pos++
				} else {
					buf, pos = emitMaskInto(buf, pos, 1, uint32(off))
					limit = len(buf) - 64
				}
				prevScalar = true
			}
			off += 64
			continue
		}
		var q, bs, ws, op, ctrl, hw uint64
		{
			p := (*[64]byte)(block)
			w0 := binary.LittleEndian.Uint64(p[0:8])
			w1 := binary.LittleEndian.Uint64(p[8:16])
			w2 := binary.LittleEndian.Uint64(p[16:24])
			w3 := binary.LittleEndian.Uint64(p[24:32])
			w4 := binary.LittleEndian.Uint64(p[32:40])
			w5 := binary.LittleEndian.Uint64(p[40:48])
			w6 := binary.LittleEndian.Uint64(p[48:56])
			w7 := binary.LittleEndian.Uint64(p[56:64])
			r0 := tbl[uint16(w0)] |
				tbl[uint16(w0>>16)]<<2 |
				tbl[uint16(w0>>32)]<<4 |
				tbl[uint16(w0>>48)]<<6
			r4 := tbl[uint16(w4)] |
				tbl[uint16(w4>>16)]<<2 |
				tbl[uint16(w4>>32)]<<4 |
				tbl[uint16(w4>>48)]<<6
			hw = w0 | w4
			a0 := (r0 & 0xffffffff) | (r4&0xffffffff)<<32
			ctrl = (r0 >> 32) | (r4>>32)<<32

			r1 := tbl[uint16(w1)] |
				tbl[uint16(w1>>16)]<<2 |
				tbl[uint16(w1>>32)]<<4 |
				tbl[uint16(w1>>48)]<<6
			r5 := tbl[uint16(w5)] |
				tbl[uint16(w5>>16)]<<2 |
				tbl[uint16(w5>>32)]<<4 |
				tbl[uint16(w5>>48)]<<6
			hw |= w1 | w5
			a1 := (r1 & 0xffffffff) | (r5&0xffffffff)<<32
			ctrl |= (r1>>32)<<8 | (r5>>32)<<40

			r2 := tbl[uint16(w2)] |
				tbl[uint16(w2>>16)]<<2 |
				tbl[uint16(w2>>32)]<<4 |
				tbl[uint16(w2>>48)]<<6
			r6 := tbl[uint16(w6)] |
				tbl[uint16(w6>>16)]<<2 |
				tbl[uint16(w6>>32)]<<4 |
				tbl[uint16(w6>>48)]<<6
			hw |= w2 | w6
			a2 := (r2 & 0xffffffff) | (r6&0xffffffff)<<32
			ctrl |= (r2>>32)<<16 | (r6>>32)<<48

			r3 := tbl[uint16(w3)] |
				tbl[uint16(w3>>16)]<<2 |
				tbl[uint16(w3>>32)]<<4 |
				tbl[uint16(w3>>48)]<<6
			r7 := tbl[uint16(w7)] |
				tbl[uint16(w7>>16)]<<2 |
				tbl[uint16(w7>>32)]<<4 |
				tbl[uint16(w7>>48)]<<6
			hw |= w3 | w7
			a3 := (r3 & 0xffffffff) | (r7&0xffffffff)<<32
			ctrl |= (r3>>32)<<24 | (r7>>32)<<56

			{
				const mask = 0x0000ffff0000ffff
				t := ((a0 >> 16) ^ a2) & mask
				a2 ^= t
				a0 ^= t << 16
				t = ((a1 >> 16) ^ a3) & mask
				a3 ^= t
				a1 ^= t << 16
			}
			{
				const mask = 0x00ff00ff00ff00ff
				t := ((a0 >> 8) ^ a1) & mask
				a1 ^= t
				a0 ^= t << 8
				t = ((a2 >> 8) ^ a3) & mask
				a3 ^= t
				a2 ^= t << 8
			}
			q, bs, ws, op = a0, a1, a2, a3
		}
		wordOr |= hw

		// Fast paths for blocks with no backslashes and no escape from the previous
		// block. This covers nearly all ordinary JSON.
		if bs == 0 && !escaped {
			if q == 0 {
				// Outside a string, control bytes are ordinary scalar bytes and
				// need no special code. Inside a string, any control byte is
				// an error, and the code falls through to the byte scanner.
				if inString {
					if ctrl == 0 {
						prevScalar = false
						off += 64
						continue
					}
				} else {
					scalar := ^(ws | op)
					starts := scalar &^ (scalar << 1)
					if prevScalar {
						starts &^= 1
					}
					structural := op | starts
					if structural != 0 {
						if pos <= limit {
							pos += emitMaskAt(buf[pos:], structural, uint32(off))
						} else {
							buf, pos = emitMaskInto(buf, pos, structural, uint32(off))
							limit = len(buf) - 64
						}
					}
					prevScalar = scalar&(uint64(1)<<63) != 0
					off += 64
					continue
				}
			} else {
				sq := spreadQuotes(q)
				insideBefore := sq ^ q
				if inString {
					insideBefore = ^insideBefore
				}
				outside := ^insideBefore
				if ctrl&insideBefore != 0 {
					var err error
					var grown []uint32
					grown, inString, escaped, prevScalar, sawBackslash, err =
						scanBytesRange(buf[:pos], b, off, off+64,
							inString, false, prevScalar, sawBackslash)
					pos = len(grown)
					buf = grown[:cap(grown)]
					if err != nil {
						return grown, sawBackslash, false, err
					}
					off += 64
					continue
				}
				scalar := outside &^ (q | ws | op)
				starts := scalar &^ (scalar << 1)
				if prevScalar {
					starts &^= 1
				}
				structural := q | (op & outside) | starts
				if pos <= limit {
					pos += emitMaskAt(buf[pos:], structural, uint32(off))
				} else {
					buf, pos = emitMaskInto(buf, pos, structural, uint32(off))
					limit = len(buf) - 64
				}
				if sq>>63 != 0 {
					inString = !inString
				}
				prevScalar = scalar&(uint64(1)<<63) != 0
				off += 64
				continue
			}
		}

		var escapedMask, outgoing uint64
		if bs != 0 || escaped {
			var incoming uint64
			if escaped {
				incoming = 1
			}
			escapedMask, _, outgoing = ComputeEscapeMasks(bs, incoming)
		}
		uq := q &^ escapedMask

		// Fast path: escaped content inside a string with no unescaped quotes or
		// control bytes. Only the escape state can change.
		if inString && uq == 0 && ctrl == 0 {
			if bs != 0 {
				sawBackslash = true
			}
			prevScalar = false
			escaped = outgoing != 0
			off += 64
			continue
		}

		var insideBefore, sq uint64
		if uq != 0 {
			sq = spreadQuotes(uq)
			insideBefore = sq ^ uq
			if inString {
				insideBefore = ^insideBefore
			}
		} else if inString {
			insideBefore = ^uint64(0)
		}
		outside := ^insideBefore
		if (ctrl&insideBefore | bs&outside) != 0 {
			var err error
			var grown []uint32
			grown, inString, escaped, prevScalar, sawBackslash, err =
				scanBytesRange(buf[:pos], b, off, off+64,
					inString, escaped, prevScalar, sawBackslash)
			pos = len(grown)
			buf = grown[:cap(grown)]
			if err != nil {
				return grown, sawBackslash, false, err
			}
			off += 64
			continue
		}

		scalar := outside &^ (uq | ws | op)
		starts := scalar &^ (scalar << 1)
		if prevScalar {
			starts &^= 1
		}
		structural := uq | (op & outside) | starts
		if bs != 0 {
			sawBackslash = true
		}
		if structural != 0 {
			if pos <= limit {
				pos += emitMaskAt(buf[pos:], structural, uint32(off))
			} else {
				buf, pos = emitMaskInto(buf, pos, structural, uint32(off))
				limit = len(buf) - 64
			}
		}
		if sq>>63 != 0 {
			inString = !inString
		}
		prevScalar = scalar&(uint64(1)<<63) != 0
		escaped = outgoing != 0
		off += 64
	}
	if off < n {
		valid := n - off
		var local [64]byte
		scratch := local[:]
		if st != nil && st.padScratch != nil {
			scratch = st.padScratch[:64]
		}
		copy(scratch, b[off:n])
		clear(scratch[valid:])
		block := scratch
		var q, bs, ws, op, ctrl, hw uint64
		q, bs, ws, op, ctrl, hw = classifyBlock64(block)
		wordOr |= hw

		validMask := (uint64(1) << uint(valid)) - 1
		q &= validMask
		bs &= validMask
		ws &= validMask
		op &= validMask
		ctrl &= validMask

		var escapedMask uint64
		if bs != 0 || escaped {
			var incoming uint64
			if escaped {
				incoming = 1
			}
			escapedMask, _, _ = ComputeEscapeMasks(bs, incoming)
		}
		uq := q &^ escapedMask

		sq := spreadQuotes(uq)
		insideBefore := sq ^ uq
		if inString {
			insideBefore = ^insideBefore
		}
		insideBefore &= validMask
		outside := ^insideBefore & validMask
		if (ctrl&insideBefore | bs&outside) != 0 {
			var err error
			var grown []uint32
			grown, inString, _, _, sawBackslash, err =
				scanBytesRange(buf[:pos], b, off, off+valid,
					inString, escaped, prevScalar, sawBackslash)
			pos = len(grown)
			buf = grown[:cap(grown)]
			if err != nil {
				return grown, sawBackslash, false, err
			}
		} else {
			scalar := outside &^ (uq | ws | op)
			starts := scalar &^ (scalar << 1)
			if prevScalar {
				starts &^= 1
			}
			structural := uq | (op & outside) | starts
			if bs != 0 {
				sawBackslash = true
			}
			if structural != 0 {
				if pos <= limit {
					pos += emitMaskAt(buf[pos:], structural, uint32(off))
				} else {
					buf, pos = emitMaskInto(buf, pos, structural, uint32(off))
				}
			}
			if sq>>63 != 0 {
				inString = !inString
			}
		}
	}

	idx := buf[:pos]
	if inString {
		if st != nil && st.allowUnclosed {
			return idx, sawBackslash, false, errUnclosedAllowed
		}
		return idx, sawBackslash, false,
			sj.ErrorAt(sj.CodeUnclosedString, int64(n))
	}
	idx = append(idx, uint32(n), uint32(n))
	utf8Err := validate && wordOr&swarHighs != 0 && !sjutf8.ValidPrefix(b, n)
	return idx, sawBackslash, utf8Err, nil
}

// scanIndexesTableState runs the table scanner and keeps the optional
// validation and result state.
func scanIndexesTableState(
	b []byte,
	n int,
	indexes []uint32,
	st *scanState,
) ([]uint32, error) {
	idx, saw, utf8Err, err := scanIndexesTableRun(b, n, indexes, st)
	if st == nil {
		return idx, err
	}
	st.sawBackslash = saw
	if st.validate && n >= 0 && n <= len(b) {
		if err == nil {
			st.utf8Err = utf8Err
			if st.utf8Err {
				if len(idx) >= 2 {
					idx = idx[:len(idx)-2]
				}
				return idx, sj.ErrorAt(sj.CodeUTF8, -1)
			}
		} else if sj.CodeOf(err) == sj.CodeUnclosedString {
			st.utf8Err = !sjutf8.ValidPrefixWithIncompleteTail(b, n)
			if st.utf8Err {
				return idx, sj.ErrorAt(sj.CodeUTF8, -1)
			}
		}
	}
	if err != nil && st.allowUnclosed && sj.CodeOf(err) == sj.CodeUnclosedString {
		st.unclosedString = true
		return idx, nil
	}
	return idx, err
}
