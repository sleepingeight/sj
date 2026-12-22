//go:build arm64

package strings

// copyAndFind32 is the ARM64 string chunk seam. The portable implementation
// stays active until the NEON string kernel commit replaces it.
func copyAndFind32(src []byte, dst []byte) stringChunkMasks {
	return copyAndFind32Portable(src, dst)
}

// copyAndFind64 is the ARM64 string chunk seam.
func copyAndFind64(src []byte, dst []byte) (stringChunkMasks, int) {
	return copyAndFind64Portable(src, dst)
}
