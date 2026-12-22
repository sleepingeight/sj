//go:build !arm64 && !amd64

package strings

func escapePlainRun(src []byte, dst []byte) int {
	return escapePlainRunPortable(src, dst)
}

// decodeSimpleEscapesFast has no kernel on this architecture.
func decodeSimpleEscapesFast(_ []byte, _, _ int, _ []byte) (int, bool) {
	return 0, false
}
