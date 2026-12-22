//go:build !arm64 && !amd64

package minify

func minifyCompress64(dst []byte, src []byte, drop uint64) uintptr {
	return minifyCompress64Portable(dst, src, drop)
}
