//go:build !arm64 && !amd64

package strings

func copyAndFind32(src []byte, dst []byte) stringChunkMasks {
	return copyAndFind32Portable(src, dst)
}

func copyAndFind64(src []byte, dst []byte) (stringChunkMasks, int) {
	return copyAndFind64Portable(src, dst)
}

const haveUnicodeRunASM = false

// decodeBodyInPlace has no in-place kernel on this architecture.
func decodeBodyInPlace(_ []byte) (int, bool) { return 0, false }

// decodeUnicodeRun is unused without the ARM64 kernel.
func decodeUnicodeRun(_ *byte, i, _ int, _ *byte, n, _ int, _ *uint32) (int, int, int) {
	return n, i, 1
}
