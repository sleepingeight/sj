//go:build !arm64 && !amd64

package stage1

func scanIndexesWithBackslash(
	b []byte,
	n int,
	indexes []uint32,
) ([]uint32, bool, error) {
	return scanIndexesWithBackslashPortable(b, n, indexes)
}
