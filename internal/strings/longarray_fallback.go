//go:build !arm64 && !amd64

package strings

func tryPlainLongArray(_ []byte, _ []string, _ int) ([]byte, bool) {
	return nil, false
}
