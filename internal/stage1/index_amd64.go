//go:build amd64

package stage1

// scanIndexesWithBackslash is the x86-64 stage-1 scanner seam. The portable
// implementation stays active until the x86 tier dispatch commit replaces it.
func scanIndexesWithBackslash(
	b []byte,
	n int,
	indexes []uint32,
) ([]uint32, bool, error) {
	return scanIndexesWithBackslashPortable(b, n, indexes)
}
