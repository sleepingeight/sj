package minify

import "math/bits"

// minifyCompress64Portable packs bytes of src whose bit in drop is zero into
// dst in order and returns how many bytes were kept. Callers pass a 64-byte
// src and a dst with room for 64 bytes.
func minifyCompress64Portable(dst []byte, src []byte, drop uint64) uintptr {
	n := 0
	pos := 0
	for drop != 0 {
		keep := bits.TrailingZeros64(drop)
		copy(dst[n:n+keep], src[pos:pos+keep])
		n += keep
		pos += keep
		drop >>= uint(keep)
		skip := bits.TrailingZeros64(^drop)
		pos += skip
		drop >>= uint(skip)
	}
	copy(dst[n:], src[pos:])
	return uintptr(n + 64 - pos)
}
