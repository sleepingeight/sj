//go:build amd64

package minify

import "github.com/sleepingeight/sj/internal/stage1"

// computeMinifyMasks is the x86-64 classifier seam. The portable
// implementation stays active until the tiered minify kernel commit replaces
// it.
func computeMinifyMasks(block []byte) stage1.PackedBlockMasks {
	return computeMinifyMasksPortable(block)
}
