// Package scan classifies input bytes and locates JSON structural tokens.
package scan

import (
	"encoding/binary"
	"math/bits"
)

// TinyBlock scans a plain ASCII JSON block of at most 64 bytes at the start of
// the input. The block has no escapes and no control bytes. The source must
// remain readable for 32 bytes when n <= 32 and base == 0, or for 64 bytes
// otherwise. dst must hold at least n+10 uint32 entries. State bit 0 is
// inString, bit 1 is prevScalar, and base is the index value offset.
// TinyBlock returns the count of indexes it writes and a flags word. Bit 0 of
// flags is outgoing inString and bit 1 is prevScalar. ok is false when the
// input must use the full scanner.
func TinyBlock(
	b []byte,
	n int,
	dst []uint32,
	state int,
	base uint32,
) (written, flags int, ok bool) {
	if n <= 0 || n > 64 || len(dst) < n+10 {
		return 0, 0, false
	}
	words := 8
	readable := 64
	if base == 0 && n <= 32 {
		words = 4
		readable = 32
	}
	if len(b) < readable {
		return 0, 0, false
	}

	var q, bs, ws, op, ctrl, hi uint64
	for i := range words {
		w := binary.LittleEndian.Uint64(b[i*8:])
		hi |= w
		v := classifyWord(w)
		shift := uint(i * 8)
		q |= (v & 0xff) << shift
		bs |= ((v >> 8) & 0xff) << shift
		ws |= ((v >> 16) & 0xff) << shift
		op |= ((v >> 24) & 0xff) << shift
		ctrl |= ((v >> 32) & 0xff) << shift
	}
	if bs != 0 || hi&swarHighs != 0 {
		return 0, 0, false
	}

	validMask := ^uint64(0)
	if n < 64 {
		validMask = (uint64(1) << uint(n)) - 1
	}
	q &= validMask
	ws &= validMask
	op &= validMask
	ctrl &= validMask

	inString := state&1 != 0
	prevScalar := state&2 != 0

	insideBefore := spreadQuotes(q) ^ q
	if inString {
		insideBefore = ^insideBefore
	}
	insideBefore &= validMask
	if ctrl&insideBefore != 0 {
		return 0, 0, false
	}
	outside := ^insideBefore & validMask
	scalar := outside &^ (q | ws | op)
	starts := scalar &^ (scalar << 1)
	if prevScalar {
		starts &^= 1
	}
	emit := q | (op & outside) | starts

	written = 0
	for emit != 0 {
		bit := bits.TrailingZeros64(emit)
		dst[written] = base + uint32(bit)
		written++
		emit &= emit - 1
	}
	flags = 0
	if inString != (bits.OnesCount64(q)&1 != 0) {
		flags |= 1
	}
	if scalar&(uint64(1)<<uint(n-1)) != 0 {
		flags |= 2
	}
	return written, flags, true
}
