//go:build !arm64 && !amd64

package minify

import "github.com/sleepingeight/sj/internal/stage1"

func computeMinifyMasks(block []byte) stage1.PackedBlockMasks {
	return computeMinifyMasksPortable(block)
}
