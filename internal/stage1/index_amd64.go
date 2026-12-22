//go:build amd64

package stage1

import "github.com/sleepingeight/sj/internal/simd"

const (
	archPaddedBlockScan = false
	archPaddedTailScan  = false
)

// scanIndexesWithBackslashState is the x86-64 stage-1 scanner seam. The shared
// fast scanner uses the runtime-selected clean-block kernel and falls back to
// its portable block loop when no x86 tier is available.
func scanIndexesWithBackslashState(
	b []byte,
	n int,
	indexes []uint32,
	st *scanState,
) ([]uint32, error) {
	if n <= 0 {
		return scanIndexesWithBackslashPortableState(b, n, indexes, st)
	}
	idx, _, err := scanIndexesWithBackslashFast(b, n, indexes, st)
	return idx, err
}

func archScanCleanBlocks(
	b []byte,
	dst []uint32,
	blocks, state, base int,
	vstate *uint64,
	braceOut *uint64,
) (int, int, int) {
	if blocks <= 0 || len(dst) < blocks*64 || len(b) < base+blocks*64 {
		return 0, 0, state
	}
	tier := simd.CurrentX86Tier()
	if tier == simd.X86TierFallback {
		return 0, 0, state
	}
	consumed, written, nextState := scanCleanBlocks64X86(
		&b[base],
		&dst[0],
		uintptr(blocks),
		uintptr(state),
		uintptr(base),
		vstate,
		braceOut,
		uintptr(tier),
	)
	return int(consumed), int(written), int(nextState)
}

// archScanPaddedBlocks has no x86-64 kernel; the portable block loop handles
// short padded inputs.
func archScanPaddedBlocks(
	_ []byte,
	_ int,
	_ int,
	_ []uint32,
	state int,
	_ int,
	_ *uint64,
	_ *[512]byte,
	_ *uint64,
) (int, int, int) {
	return 0, 0, state
}

// archScanPaddedTail has no x86-64 kernel; the portable block loop handles a
// short final block.
func archScanPaddedTail(
	_ []byte,
	_ int,
	_ []uint32,
	state int,
	_ int,
	_ *uint64,
	_ *uint64,
) (int, int, int) {
	return 0, 0, state
}
