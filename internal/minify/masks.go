//go:build !amd64

package minify

import (
	"encoding/binary"

	"github.com/sleepingeight/sj/internal/stage1"
)

// computeMinifyMasksPortable classifies the first 64 bytes of block,
// computing only the quote, backslash, and whitespace masks needed by Minify.
func computeMinifyMasksPortable(block []byte) stage1.PackedBlockMasks {
	var packed stage1.PackedBlockMasks
	for i := range 8 {
		word := binary.LittleEndian.Uint64(block[i*8:])
		shift := uint(i * 8)
		packed.Quotes |= uint64(stage1.GatherBits(stage1.EqMaskBytes(word, '"'))) << shift
		packed.Backslashes |= uint64(stage1.GatherBits(stage1.EqMaskBytes(word, '\\'))) << shift
		ws := stage1.EqMaskBytes(word, ' ') | stage1.EqMaskBytes(word, '\t') |
			stage1.EqMaskBytes(word, '\n') | stage1.EqMaskBytes(word, '\r')
		packed.Whitespace |= uint64(stage1.GatherBits(ws)) << shift
	}
	return packed
}
