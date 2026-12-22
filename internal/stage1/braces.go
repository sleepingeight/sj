package stage1

// CheckBraces validates that per-block brace masks are properly nested,
// type matched, and within maxDepth. braces holds two uint64 masks per block:
// the first marks emitted structural indexes and the second marks structural
// braces outside strings. It returns false for zero blocks, short inputs, or
// unbalanced braces.
func CheckBraces(b []byte, braces []uint64, blocks, maxDepth int) bool {
	maxBlocks := (len(b) + StreamChunkBlockSize - 1) / StreamChunkBlockSize
	if blocks <= 0 || len(braces) < 2*blocks || blocks > maxBlocks {
		return false
	}
	return checkBraces(b, braces, blocks, maxDepth)
}
