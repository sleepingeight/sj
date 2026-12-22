//go:build amd64

package stage1

import "github.com/sleepingeight/sj/internal/simd"

// computeBlockMasks dispatches to the best x86-64 classifier supported by the
// host CPU and OS, falling back to the portable SWAR classifier.
func computeBlockMasks(block []byte) PackedBlockMasks {
	switch simd.CurrentX86Tier() {
	case simd.X86TierIcelake:
		var m PackedBlockMasks
		classifyBlock64PackedAVX512(&block[0], &m)
		return m
	case simd.X86TierHaswell:
		var m PackedBlockMasks
		classifyBlock64PackedAVX2(&block[0], &m)
		return m
	case simd.X86TierWestmere:
		var m PackedBlockMasks
		classifyBlock64PackedSSE(&block[0], &m)
		return m
	default:
		return computeBlockMasksPortable(block)
	}
}

//go:noescape
func classifyBlock64PackedSSE(src *byte, dst *PackedBlockMasks)

//go:noescape
func classifyBlock64PackedAVX2(src *byte, dst *PackedBlockMasks)

//go:noescape
func classifyBlock64PackedAVX512(src *byte, dst *PackedBlockMasks)

//go:noescape
func scanCleanBlocks64X86(
	src *byte,
	dst *uint32,
	blocks, state, base uintptr,
	vstate *uint64,
	braceOut *uint64,
	tier uintptr,
) (consumed, written, newState uintptr)

// validateBlock64X86 validates one 64-byte block against the lookup4 state in
// vstate[0..5]. It is the per-block fallback used when a block cannot take the
// fused clean-block path.
//
//go:noescape
func validateBlock64X86(src *byte, vstate *uint64, tier uintptr)
