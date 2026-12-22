//go:build arm64

package stage1

import "encoding/binary"

const (
	archPaddedBlockScan = true
	archPaddedTailScan  = true
)

//go:noescape
func scanCleanBlocks64ARM(
	src *byte,
	dst *uint32,
	blocks, state, base uintptr,
	vstate *uint64,
	braceOut *uint64,
) (consumed, written, newState uintptr)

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
	consumed, written, nextState := scanCleanBlocks64ARM(
		&b[base],
		&dst[0],
		uintptr(blocks),
		uintptr(state),
		uintptr(base),
		vstate,
		braceOut,
	)
	return int(consumed), int(written), int(nextState)
}

func archScanPaddedBlocks(
	src []byte,
	n, blocks int,
	dst []uint32,
	state, base int,
	vstate *uint64,
	padScratch *[512]byte,
	braceOut *uint64,
) (int, int, int) {
	if blocks <= 0 || blocks > 8 || n < 0 || n > 512 || n > len(src) ||
		len(dst) < blocks*64 {
		return 0, 0, state
	}
	var local [512]byte
	padded := &local
	if padScratch != nil {
		padded = padScratch
	}
	copy(padded[:n], src[:n])
	const spaces = uint64(0x2020202020202020)
	end := blocks * 64
	i := n
	for ; i+8 <= end; i += 8 {
		binary.LittleEndian.PutUint64(padded[i:], spaces)
	}
	for ; i < end; i++ {
		padded[i] = ' '
	}
	consumed, written, nextState := scanCleanBlocks64ARM(
		&padded[0],
		&dst[0],
		uintptr(blocks),
		uintptr(state),
		uintptr(base),
		vstate,
		braceOut,
	)
	return int(consumed), int(written), int(nextState)
}

func archScanPaddedTail(
	src []byte,
	n int,
	dst []uint32,
	state, base int,
	vstate *uint64,
	braceOut *uint64,
) (int, int, int) {
	if n <= 0 || n >= 64 || n > len(src) || len(dst) < 64 {
		return 0, 0, state
	}
	var padded [64]byte
	copy(padded[:n], src[:n])
	for i := n; i < 64; i++ {
		padded[i] = ' '
	}
	consumed, written, nextState := scanCleanBlocks64ARM(
		&padded[0],
		&dst[0],
		1,
		uintptr(state),
		uintptr(base),
		vstate,
		braceOut,
	)
	return int(consumed), int(written), int(nextState)
}
