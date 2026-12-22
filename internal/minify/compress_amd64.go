//go:build amd64

package minify

import (
	"unsafe"

	"github.com/sleepingeight/sj/internal/simd"
	"github.com/sleepingeight/sj/internal/stage1"
)

// C++: src/generic/stage1/json_minifier.h with
// include/simdjson/{westmere,haswell,icelake}/simd.h and bitmask.h (x86 minify
// compress backends).

// Direct tier kernels. They are selected once per call through
// simd.CurrentX86Tier so that every tier keeps a single implementation of the
// block state machine.
//
//go:noescape
func minifyCompress64Westmere(dst []byte, src []byte, drop uint64) uintptr

//go:noescape
func minifyBlocks64Westmere(
	src *byte,
	dst *byte,
	blocks uintptr,
	state uintptr,
) (written uintptr, newState uintptr)

//go:noescape
func minifyCompress64Haswell(dst []byte, src []byte, drop uint64) uintptr

//go:noescape
func minifyBlocks64Haswell(
	src *byte,
	dst *byte,
	blocks uintptr,
	state uintptr,
) (written uintptr, newState uintptr)

//go:noescape
func minifyCompress64Icelake(dst []byte, src []byte, drop uint64) uintptr

//go:noescape
func minifyBlocks64Icelake(
	src *byte,
	dst *byte,
	blocks uintptr,
	state uintptr,
) (written uintptr, newState uintptr)

const minifyBlocksSupported = true

// minifyCompress64 packs the bytes of src whose bit in drop is zero into dst
// in order and returns how many bytes were kept. src must hold 64 bytes and
// dst must have at least 64 bytes of capacity.
func minifyCompress64(dst []byte, src []byte, drop uint64) uintptr {
	if len(src) < 64 || len(dst) < 64 {
		return minifyCompress64Portable(dst, src, drop)
	}
	switch simd.CurrentX86Tier() {
	case simd.X86TierIcelake:
		return minifyCompress64Icelake(dst, src, drop)
	case simd.X86TierHaswell:
		return minifyCompress64Haswell(dst, src, drop)
	case simd.X86TierWestmere:
		return minifyCompress64Westmere(dst, src, drop)
	default:
		return minifyCompress64Portable(dst, src, drop)
	}
}

// minifyBlocks64 minifies blocks complete 64-byte blocks at src into dst
// (capacity at least blocks*64 bytes past dst). State bit 0 is inString and
// bit 1 is the incoming escaped carry. It returns the number of bytes written
// and the new state in the same layout.
func minifyBlocks64(src *byte, dst *byte, blocks uintptr, state uintptr) (uintptr, uintptr) {
	switch simd.CurrentX86Tier() {
	case simd.X86TierIcelake:
		return minifyBlocks64Icelake(src, dst, blocks, state)
	case simd.X86TierHaswell:
		return minifyBlocks64Haswell(src, dst, blocks, state)
	case simd.X86TierWestmere:
		return minifyBlocks64Westmere(src, dst, blocks, state)
	default:
		return minifyBlocks64Scalar(src, dst, blocks, state)
	}
}

// minifyBlocks64Scalar is the portable x86-64 fallback for hosts below the
// Westmere tier.
func minifyBlocks64Scalar(src *byte, dst *byte, blocks uintptr, state uintptr) (uintptr, uintptr) {
	if blocks == 0 {
		return 0, state & 3
	}
	inString := state&1 != 0
	escaped := state&2 != 0
	srcBytes := unsafe.Slice(src, int(blocks)*64)
	dstBytes := unsafe.Slice(dst, int(blocks)*64)
	written := 0
	for b := range blocks {
		block := srcBytes[b*64 : (b+1)*64]
		m := stage1.ComputeBlockMasks(block)
		incoming := uint64(0)
		if escaped {
			incoming = 1
		}
		escapedMask, escape, _ := stage1.ComputeEscapeMasks(m.Backslashes, incoming)
		realQuotes := m.Quotes &^ escapedMask
		inside := realQuotes
		inside ^= inside << 1
		inside ^= inside << 2
		inside ^= inside << 4
		inside ^= inside << 8
		inside ^= inside << 16
		inside ^= inside << 32
		parity := inside >> 63
		insideBefore := inside ^ realQuotes
		if inString {
			insideBefore = ^insideBefore
		}
		drop := m.Whitespace &^ insideBefore
		written += int(minifyCompress64Portable(dstBytes[written:], block, drop))
		if parity != 0 {
			inString = !inString
		}
		escaped = escape>>63 != 0
	}
	var newState uintptr
	if inString {
		newState |= 1
	}
	if escaped {
		newState |= 2
	}
	return uintptr(written), newState
}
