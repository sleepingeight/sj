//go:build amd64

package strings

// escapePlainRun is the x86-64 escape scanner seam. The portable
// implementation stays active until the tiered escape commit replaces it.
func escapePlainRun(src []byte, dst []byte) int {
	return escapePlainRunPortable(src, dst)
}
