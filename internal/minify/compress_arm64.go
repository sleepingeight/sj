//go:build arm64

package minify

// minifyCompress64 is the ARM64 compressor seam. The portable implementation
// stays active until the NEON minify kernel commit replaces it.
func minifyCompress64(dst []byte, src []byte, drop uint64) uintptr {
	return minifyCompress64Portable(dst, src, drop)
}
