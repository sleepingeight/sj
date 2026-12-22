//go:build !arm64 && !amd64

package stage1

func scanIndexesWithBackslashState(
	b []byte,
	n int,
	indexes []uint32,
	st *scanState,
) ([]uint32, error) {
	return scanIndexesWithBackslashPortableState(b, n, indexes, st)
}
