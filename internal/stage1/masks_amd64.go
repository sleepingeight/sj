//go:build amd64

package stage1

// computeBlockMasks is the x86-64 classifier seam. The portable implementation
// stays active until runtime tier dispatch is wired in the x86 kernel commit.
func computeBlockMasks(block []byte) PackedBlockMasks {
	return computeBlockMasksPortable(block)
}
