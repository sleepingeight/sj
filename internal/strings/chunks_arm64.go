//go:build arm64

package strings

// copyAndFind32 is the ARM64 string chunk seam. Both slices must hold at
// least 32 bytes.
func copyAndFind32(src []byte, dst []byte) stringChunkMasks {
	if len(src) < 32 || len(dst) < 32 {
		return copyAndFind32Portable(src, dst)
	}
	var m stringChunkMasks
	copyAndFind32ARM(&src[0], &dst[0], &m)
	return m
}

// copyAndFind64 is the ARM64 string chunk seam. Both slices must hold at
// least 64 bytes.
func copyAndFind64(src []byte, dst []byte) (stringChunkMasks, int) {
	if len(src) < 64 || len(dst) < 64 {
		return copyAndFind64Portable(src, dst)
	}
	var m stringChunkMasks
	scanned := copyAndFind64ARM(&src[0], &dst[0], &m)
	return m, scanned
}

//go:noescape
func copyAndFind32ARM(src *byte, dst *byte, out *stringChunkMasks)

//go:noescape
func copyAndFind64ARM(src *byte, dst *byte, out *stringChunkMasks) int

const haveUnicodeRunASM = true

//go:noescape
func decodeUnicodeRun(
	b *byte, i int, last int, dst *byte, n int, cap int, tab *uint32,
) (int, int, int)

//go:noescape
func decodeBodyInPlaceARM(src *byte, rawLen int) (int, int)

// decodeBodyInPlace decodes simple escapes and three-byte BMP \u escapes in
// place. ok=false means the caller must use the general unescaper.
func decodeBodyInPlace(raw []byte) (int, bool) {
	if len(raw) == 0 {
		return 0, true
	}
	n, st := decodeBodyInPlaceARM(&raw[0], len(raw))
	if st != 0 {
		return 0, false
	}
	return n, true
}
