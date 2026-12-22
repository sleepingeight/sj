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

func scanIndexesWithBackslash(
	b []byte,
	n int,
	indexes []uint32,
) ([]uint32, bool, error) {
	if n <= 0 {
		return scanIndexesWithBackslashPortable(b, n, indexes)
	}
	return scanIndexesWithBackslashFast(b, n, indexes)
}

func archScanCleanBlocks(
	b []byte,
	dst []uint32,
	blocks, state, base int,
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
		nil,
		nil,
	)
	return int(consumed), int(written), int(nextState)
}

func archScanPaddedBlocks(
	src []byte,
	n, blocks int,
	dst []uint32,
	state, base int,
) (int, int, int) {
	if blocks <= 0 || blocks > 8 || n < 0 || n > 512 || n > len(src) ||
		len(dst) < blocks*64 {
		return 0, 0, state
	}
	var padded [512]byte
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
		nil,
		nil,
	)
	return int(consumed), int(written), int(nextState)
}

func archScanPaddedTail(
	src []byte,
	n int,
	dst []uint32,
	state, base int,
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
		nil,
		nil,
	)
	return int(consumed), int(written), int(nextState)
}
