//go:build !arm64 && !amd64

package strings

func escapePlainRun(src []byte, dst []byte) int {
	return escapePlainRunPortable(src, dst)
}
