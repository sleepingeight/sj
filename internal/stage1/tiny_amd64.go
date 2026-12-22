//go:build amd64

package stage1

// archScanTinyBlock has no x86-64 kernel yet.
func archScanTinyBlock(
	_ []byte,
	_ int,
	_ []uint32,
	_ int,
	_ uint32,
) (int, int, bool) {
	return 0, 0, false
}

// tryTinyIndexes is the x86-64 tiny-document fast path. There is no x86 tiny
// scanner yet, so the shared fast scanner always handles the input.
func tryTinyIndexes(
	_ []byte,
	_ int,
	_ []uint32,
) (idx []uint32, saw, handled bool, err error) {
	return nil, false, false, nil
}
