//go:build arm64

package strings

// copyAndFind32 is the ARM64 string chunk seam. Both slices must hold at
// least 32 bytes.
func copyAndFind32(src []byte, dst []byte) stringChunkMasks {
	if len(src) < 32 || len(dst) < 32 {
		return copyAndFind32Portable(src, dst)
	}
	var m stringChunkMasks
	copyAndFind32ARM(&src[0], &dst[0], &m)
	return m
}

// copyAndFind64 is the ARM64 string chunk seam. Both slices must hold at
// least 64 bytes.
func copyAndFind64(src []byte, dst []byte) (stringChunkMasks, int) {
	if len(src) < 64 || len(dst) < 64 {
		return copyAndFind64Portable(src, dst)
	}
	var m stringChunkMasks
	scanned := copyAndFind64ARM(&src[0], &dst[0], &m)
	return m, scanned
}

//go:noescape
func copyAndFind32ARM(src *byte, dst *byte, out *stringChunkMasks)

//go:noescape
func copyAndFind64ARM(src *byte, dst *byte, out *stringChunkMasks) int
