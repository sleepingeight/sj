//go:build arm64

package stage1

//go:noescape
func checkBraces64ARM(
	braces *uint64,
	src *byte,
	blocks, maxDepth uintptr,
) (ok uintptr)

func checkBraces(b []byte, braces []uint64, blocks, maxDepth int) bool {
	return checkBraces64ARM(
		&braces[0],
		&b[0],
		uintptr(blocks),
		uintptr(maxDepth),
	) != 0
}
