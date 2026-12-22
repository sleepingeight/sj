//go:build !arm64 && !amd64

package builder

func tryPlainLongArray(dst []byte, values []string, p int) ([]byte, bool) {
	return appendPlainLongArray(dst, values, p)
}
