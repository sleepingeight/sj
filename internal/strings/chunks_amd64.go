//go:build amd64

package strings

import "github.com/sleepingeight/sj/internal/simd"

// C++: src/generic/stage2/stringparsing.h with the x86 string parsing
// definitions (x86 SSE4.2, AVX2, and AVX-512 kernels).

//go:noescape
func copyAndFind32WestmereASM(src *byte, dst *byte, out *stringChunkMasks)

//go:noescape
func copyAndFind64WestmereASM(src *byte, dst *byte, out *stringChunkMasks) int

//go:noescape
func copyAndFind32HaswellASM(src *byte, dst *byte, out *stringChunkMasks)

//go:noescape
func copyAndFind64HaswellASM(src *byte, dst *byte, out *stringChunkMasks) int

//go:noescape
func copyAndFind32IcelakeASM(src *byte, dst *byte, out *stringChunkMasks)

//go:noescape
func copyAndFind64IcelakeASM(src *byte, dst *byte, out *stringChunkMasks) int

//go:noescape
func decodeBodyInPlaceX86ASM(src *byte, rawLen int, mode int) (int, int)

//go:noescape
func decodeUnicodeRunX86ASM(
	b *byte,
	i int,
	last int,
	dst *byte,
	n int,
	cap int,
	tab *uint32,
) (int, int, int)

// copyAndFind32 copies 32 bytes from src to dst and returns backslash and
// control masks. Both slices must hold at least 32 bytes.
func copyAndFind32(src []byte, dst []byte) stringChunkMasks {
	return copyAndFind32AtTier(src, dst, simd.CurrentX86Tier())
}

// copyAndFind32AtTier is copyAndFind32 with an explicit kernel tier.
func copyAndFind32AtTier(src []byte, dst []byte, tier simd.X86Tier) stringChunkMasks {
	if len(src) < 32 || len(dst) < 32 {
		return copyAndFind32Portable(src, dst)
	}
	var m stringChunkMasks
	switch tier {
	case simd.X86TierIcelake:
		copyAndFind32IcelakeASM(&src[0], &dst[0], &m)
	case simd.X86TierHaswell:
		copyAndFind32HaswellASM(&src[0], &dst[0], &m)
	case simd.X86TierWestmere:
		copyAndFind32WestmereASM(&src[0], &dst[0], &m)
	default:
		return copyAndFind32Portable(src, dst)
	}
	return m
}

// copyAndFind64 copies 64 bytes from src to dst and returns the masks and the
// scanned length. Both slices must hold at least 64 bytes.
func copyAndFind64(src []byte, dst []byte) (stringChunkMasks, int) {
	return copyAndFind64AtTier(src, dst, simd.CurrentX86Tier())
}

// copyAndFind64AtTier is copyAndFind64 with an explicit kernel tier.
func copyAndFind64AtTier(src []byte, dst []byte, tier simd.X86Tier) (stringChunkMasks, int) {
	if len(src) < 64 || len(dst) < 64 {
		return copyAndFind64Portable(src, dst)
	}
	var m stringChunkMasks
	var scanned int
	switch tier {
	case simd.X86TierIcelake:
		scanned = copyAndFind64IcelakeASM(&src[0], &dst[0], &m)
	case simd.X86TierHaswell:
		scanned = copyAndFind64HaswellASM(&src[0], &dst[0], &m)
	case simd.X86TierWestmere:
		scanned = copyAndFind64WestmereASM(&src[0], &dst[0], &m)
	default:
		return copyAndFind64Portable(src, dst)
	}
	return m, scanned
}

const haveUnicodeRunASM = true

// decodeBodyInPlace decodes simple escapes and three-byte BMP \u escapes in
// place over a raw string body copy. ok=false means the caller must run the
// exact Go unescaper.
func decodeBodyInPlace(raw []byte) (int, bool) {
	return decodeBodyInPlaceAtTier(raw, simd.CurrentX86Tier())
}

// decodeBodyInPlaceAtTier is decodeBodyInPlace with an explicit kernel tier.
func decodeBodyInPlaceAtTier(raw []byte, tier simd.X86Tier) (int, bool) {
	var mode int
	switch tier {
	case simd.X86TierIcelake:
		mode = 2
	case simd.X86TierHaswell:
		mode = 1
	case simd.X86TierWestmere:
		mode = 0
	default:
		return 0, false
	}
	if len(raw) == 0 {
		return 0, true
	}
	n, st := decodeBodyInPlaceX86ASM(&raw[0], len(raw), mode)
	if st != 0 {
		return 0, false
	}
	return n, true
}

// decodeUnicodeRun decodes a run of \uXXXX escapes that encode three-byte
// UTF-8 code points. Status 0 means done, 1 bails to Go, and 2 means dst is
// full.
func decodeUnicodeRun(
	b *byte,
	i int,
	last int,
	dst *byte,
	n int,
	cap int,
	tab *uint32,
) (int, int, int) {
	return decodeUnicodeRunAtTier(b, i, last, dst, n, cap, tab, simd.CurrentX86Tier())
}

// decodeUnicodeRunAtTier is decodeUnicodeRun with an explicit kernel tier.
func decodeUnicodeRunAtTier(
	b *byte, i int, last int, dst *byte, n int, cap int, tab *uint32, tier simd.X86Tier,
) (int, int, int) {
	switch tier {
	case simd.X86TierIcelake, simd.X86TierHaswell, simd.X86TierWestmere:
		return decodeUnicodeRunX86ASM(b, i, last, dst, n, cap, tab)
	default:
		return n, i, 1
	}
}
