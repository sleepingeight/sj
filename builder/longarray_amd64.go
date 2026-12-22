//go:build amd64

package builder

// tryPlainLongArray is the x86-64 plain long string array seam. The portable
// implementation stays active until the tiered string kernel commit replaces
// it.
func tryPlainLongArray(dst []byte, values []string, p int) ([]byte, bool) {
	return appendPlainLongArray(dst, values, p)
}
