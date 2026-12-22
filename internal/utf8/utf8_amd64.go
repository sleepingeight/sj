//go:build amd64

package utf8

// validUTF8Impl is the x86-64 validator seam. The portable implementation
// stays active until the tiered validator commit replaces it.
func validUTF8Impl(b []byte, n int) bool {
	return validUTF8Portable(b, n)
}
