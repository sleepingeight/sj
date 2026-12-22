//go:build !arm64 && !amd64

package strings

func copyAndFind32(src []byte, dst []byte) stringChunkMasks {
	return copyAndFind32Portable(src, dst)
}

func copyAndFind64(src []byte, dst []byte) (stringChunkMasks, int) {
	return copyAndFind64Portable(src, dst)
}
