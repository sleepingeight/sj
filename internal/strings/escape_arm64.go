//go:build arm64

package strings

// escapePlainRun is the ARM64 escape scanner seam. The portable implementation
// stays active until the NEON escape commit replaces it.
func escapePlainRun(src []byte, dst []byte) int {
	return escapePlainRunPortable(src, dst)
}
