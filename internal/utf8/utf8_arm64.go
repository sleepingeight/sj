//go:build arm64

package utf8

//go:noescape
func validateUTF8ARM(src *byte, blocks uintptr, tail *byte) uintptr

// validUTF8Impl validates b[:n]. Inputs of at least 64 bytes go through the
// NEON lookup4 validator; smaller inputs keep the standard library path. The
// tail past the last complete block is copied into a zeroed buffer so the
// validator never reads past n.
func validUTF8Impl(b []byte, n int) bool {
	if n < 64 {
		return validUTF8Portable(b, n)
	}
	main := n &^ 63
	var tailBuf [64]byte
	var tailPtr *byte
	if n > main {
		copy(tailBuf[:], b[main:n])
		tailPtr = &tailBuf[0]
	}
	return validateUTF8ARM(&b[0], uintptr(main/64), tailPtr) != 0
}
