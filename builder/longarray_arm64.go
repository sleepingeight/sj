//go:build arm64

package builder

// tryPlainLongArray is the ARM64 plain long string array seam. The portable
// implementation stays active until the ARM64 string kernel commit replaces it.
func tryPlainLongArray(dst []byte, values []string, p int) ([]byte, bool) {
	return appendPlainLongArray(dst, values, p)
}
