//go:build arm64

package minify

import "github.com/sleepingeight/sj/internal/stage1"

// computeMinifyMasks is the ARM64 classifier seam used for short trailing
// blocks; full blocks use the fused minify kernel.
func computeMinifyMasks(block []byte) stage1.PackedBlockMasks {
	return computeMinifyMasksPortable(block)
}
