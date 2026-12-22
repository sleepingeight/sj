//go:build arm64

package stage1

// computeBlockMasks is the ARM64 classifier seam. The portable implementation
// stays active until the NEON kernel commit replaces this body.
func computeBlockMasks(block []byte) PackedBlockMasks {
	return computeBlockMasksPortable(block)
}
