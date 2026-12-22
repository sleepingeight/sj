//go:build !arm64

package stage1

import "math/bits"

func checkBraces(b []byte, braces []uint64, blocks, maxDepth int) bool {
	var stack uint64
	depth := 0
	for bi := range blocks {
		bm := braces[bi*2+1]
		base := bi * StreamChunkBlockSize
		for bm != 0 {
			bit := int(bits.TrailingZeros64(bm))
			bm &= bm - 1
			c := b[base+bit]
			if c&2 != 0 {
				depth++
				if depth > maxDepth || depth > 64 {
					return false
				}
				stack = stack<<1 | uint64(c>>5&1)
			} else {
				if depth == 0 || uint64(c>>5&1) != stack&1 {
					return false
				}
				stack >>= 1
				depth--
			}
		}
	}
	return depth == 0
}
