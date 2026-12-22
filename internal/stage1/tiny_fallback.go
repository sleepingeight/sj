//go:build !arm64 && !amd64

package stage1

func archScanTinyBlock(
	_ []byte,
	_ int,
	_ []uint32,
	_ int,
	_ uint32,
) (int, int, bool) {
	return 0, 0, false
}
