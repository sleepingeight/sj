//go:build arm64

package stage1

// computeBlockMasks classifies block with the NEON classifier. The block must
// hold at least 64 bytes.
func computeBlockMasks(block []byte) PackedBlockMasks {
	var m PackedBlockMasks
	classifyBlock64PackedARM(&block[0], &m)
	return m
}

//go:noescape
func classifyBlock64PackedARM(src *byte, dst *PackedBlockMasks)
