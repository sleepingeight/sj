//go:build amd64

package minify

// minifyCompress64 is the x86-64 compressor seam. The portable implementation
// stays active until the tiered minify kernel commit replaces it.
func minifyCompress64(dst []byte, src []byte, drop uint64) uintptr {
	return minifyCompress64Portable(dst, src, drop)
}

const minifyBlocksSupported = false

func minifyBlocks64(
	_ *byte,
	_ *byte,
	_ uintptr,
	state uintptr,
) (uintptr, uintptr) {
	return 0, state
}
