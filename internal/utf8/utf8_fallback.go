//go:build !arm64 && !amd64

package utf8

func validUTF8Impl(b []byte, n int) bool {
	return validUTF8Portable(b, n)
}
