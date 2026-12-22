//go:build arm64

package stage1

// scanIndexesWithBackslash is the ARM64 stage-1 scanner seam. The portable
// implementation stays active until the ARM64 scanner commit replaces it.
func scanIndexesWithBackslash(b []byte, n int, indexes []uint32) ([]uint32, bool, error) {
	return scanIndexesWithBackslashPortable(b, n, indexes)
}
