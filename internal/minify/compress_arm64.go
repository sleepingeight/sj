//go:build arm64

package minify

// minifyCompress64 is the ARM64 compressor seam. src must hold 64 bytes and
// dst must have room for 64 bytes.
func minifyCompress64(dst []byte, src []byte, drop uint64) uintptr {
	if len(src) < 64 || len(dst) < 64 {
		return minifyCompress64Portable(dst, src, drop)
	}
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
