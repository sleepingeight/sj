//go:build arm64

package minify

// minifyCompress64 is the ARM64 compressor seam. Callers guarantee src holds
// 64 bytes and dst has room for 64 bytes.
func minifyCompress64(dst []byte, src []byte, drop uint64) uintptr {
	return minifyCompress64ARM(dst, src, drop)
}

//go:noescape
func minifyCompress64ARM(dst []byte, src []byte, drop uint64) uintptr

const minifyBlocksSupported = true

//go:noescape
func minifyBlocks64(
	src *byte,
	dst *byte,
	blocks, state uintptr,
) (written, newState uintptr)
