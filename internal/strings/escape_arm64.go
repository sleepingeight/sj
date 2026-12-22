//go:build arm64

package strings

// escapePlainRun is the ARM64 escape scanner seam. The assembly kernel scans
// complete 16-byte chunks without writing past the first special byte; the
// wrapper finishes the short final chunk and falls back for inputs below 16
// bytes.
func escapePlainRun(src []byte, dst []byte) int {
	if len(src) < 16 {
		return escapePlainRunPortable(src, dst)
	}
	written := int(escapePlainARM(&src[0], &dst[0], uintptr(len(src))))
	for written < len(src) {
		c := src[written]
		if c == '"' || c == '\\' || c < 0x20 {
			break
		}
		dst[written] = c
		written++
	}
	return written
}

//go:noescape
func escapePlainARM(src *byte, dst *byte, n uintptr) uintptr
