//go:build !arm64 && !amd64

package stage1

func computeBlockMasks(block []byte) PackedBlockMasks {
	return computeBlockMasksPortable(block)
}
