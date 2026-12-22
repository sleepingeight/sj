// Package minify removes insignificant JSON whitespace from raw JSON bytes.
package minify

import (
	"math/bits"
	"slices"

	"github.com/sleepingeight/sj/internal/sjerr"
	"github.com/sleepingeight/sj/internal/stage1"
)

// Minify writes src with whitespace outside strings removed into dst,
// resetting dst to length zero and returning the written slice. It does not
// modify src, and dst must not alias src. To avoid allocation, reserve at
// least len(src) bytes of capacity in dst. Minify allocates only when
// cap(dst) < len(src), and constructing an unclosed-string error at offset
// >= 64 may also allocate.
//
// Minify performs no validation beyond detecting an unclosed string. On an
// unclosed string it returns an empty slice and an error with
// CodeUnclosedString at offset len(src). It does not validate grammar,
// numbers, control characters, or UTF-8. Bytes other than the four JSON
// whitespace bytes outside a string are copied verbatim.
func Minify(dst []byte, src []byte) ([]byte, error) {
	out := slices.Grow(dst[:0], len(src))
	inString := false
	escaped := false
	n := len(src)

	// processBlock drops whitespace outside strings from one 64-byte block.
	// A backslash outside a string escapes the next byte, so an escaped quote
	// does not open a string and escaped whitespace outside a string is still
	// dropped.
	processBlock := func(block []byte, m stage1.PackedBlockMasks, validMask uint64) {
		quotes := m.Quotes & validMask
		backslashes := m.Backslashes & validMask
		whitespace := m.Whitespace & validMask
		incoming := uint64(0)
		if escaped {
			incoming = 1
		}
		escapedMask, escape, _ := stage1.ComputeEscapeMasks(backslashes, incoming)
		realQuotes := quotes &^ escapedMask
		inside := realQuotes
		inside ^= inside << 1
		inside ^= inside << 2
		inside ^= inside << 4
		inside ^= inside << 8
		inside ^= inside << 16
		inside ^= inside << 32
		insideBefore := inside ^ realQuotes
		if inString {
			insideBefore = ^insideBefore
		}
		insideBefore &= validMask
		drop := whitespace &^ insideBefore
		if validMask != ^uint64(0) {
			drop |= ^validMask
		}
		out = appendMinifyBlock(out, block, drop)
		if bits.OnesCount64(realQuotes)&1 == 1 {
			inString = !inString
		}
		escaped = escape>>63 != 0
	}

	i := 0
	if minifyBlocksSupported && cap(out) >= n && n >= 64 {
		state := uintptr(0)
		if inString {
			state |= 1
		}
		if escaped {
			state |= 2
		}
		blocks := n / 64
		buf := out[:n]
		written, newState := minifyBlocks64(&src[0], &buf[0], uintptr(blocks), state)
		out = buf[:written]
		inString = newState&1 != 0
		escaped = newState&2 != 0
		i = blocks * 64
	}
	for ; i+64 <= n; i += 64 {
		processBlock(src[i:i+64], computeMinifyMasks(src[i:i+64]), ^uint64(0))
	}
	if i < n {
		rem := n - i
		var tail [64]byte
		copy(tail[:], src[i:])
		validMask := (uint64(1) << uint(rem)) - 1
		processBlock(tail[:], computeMinifyMasks(tail[:]), validMask)
	}
	if inString {
		return out[:0], sjerr.At(sjerr.CodeUnclosedString, int64(n))
	}
	return out, nil
}

// appendMinifyBlock copies block with bytes selected by drop removed. A
// 64-byte block with enough spare capacity uses the architecture compressor
// or its portable SWAR fallback.
func appendMinifyBlock(out []byte, block []byte, drop uint64) []byte {
	if drop == 0 {
		return append(out, block...)
	}
	if drop == ^uint64(0) {
		return out
	}
	if len(block) == 64 && cap(out)-len(out) >= 64 {
		n := len(out)
		buf := out[:n+64]
		kept := minifyCompress64(buf[n:], block, drop)
		return buf[:n+int(kept)]
	}
	return appendMinifyBlockScalar(out, block, drop)
}

// appendMinifyBlockScalar is the portable run-based block copy.
func appendMinifyBlockScalar(out []byte, block []byte, drop uint64) []byte {
	pos := 0
	for drop != 0 {
		tz := bits.TrailingZeros64(drop)
		out = append(out, block[pos:tz]...)
		run := uint(0)
		for drop>>(uint(tz)+run)&1 == 1 {
			run++
		}
		pos = tz + int(run)
		if run >= 64 {
			drop = 0
		} else {
			drop &^= ((uint64(1) << run) - 1) << uint(tz)
		}
	}
	return append(out, block[pos:]...)
}
