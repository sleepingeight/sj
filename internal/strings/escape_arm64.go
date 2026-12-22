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

//go:noescape
func decodeSimpleEscapesARM(src *byte, rawLen uintptr, dst *byte) (decodedLen uintptr, ok uintptr)

// decodeSimpleEscapesFast decodes a quoted token with only simple escapes.
func decodeSimpleEscapesFast(b []byte, ts, te int, dst []byte) (int, bool) {
	if len(dst) == 0 || ts+1 > te || te > len(b) {
		return 0, false
	}
	decoded, ok := decodeSimpleEscapesARM(&b[ts+1], uintptr(len(dst)), &dst[0])
	if ok == 0 {
		return 0, false
	}
	return int(decoded), true
}

// simpleEscapeTable maps an escape letter to its decoded byte; 0 marks
// anything that is not a simple one-byte escape. Shared with the asm decoder.
//
//nolint:unused // referenced by the ARM64 assembly decoder.
var simpleEscapeTable = [256]byte{
	'"': '"', '\\': '\\', '/': '/', 'b': 8, 'f': 12, 'n': 10, 'r': 13, 't': 9,
}

// popcount8 maps a byte to its number of set bits; shared with the asm decoder.
//
//nolint:unused // referenced by the ARM64 assembly decoder.
var popcount8 = [256]byte{
	0, 1, 1, 2, 1, 2, 2, 3, 1, 2, 2, 3, 2, 3, 3, 4,
	1, 2, 2, 3, 2, 3, 3, 4, 2, 3, 3, 4, 3, 4, 4, 5,
	1, 2, 2, 3, 2, 3, 3, 4, 2, 3, 3, 4, 3, 4, 4, 5,
	2, 3, 3, 4, 3, 4, 4, 5, 3, 4, 4, 5, 4, 5, 5, 6,
	1, 2, 2, 3, 2, 3, 3, 4, 2, 3, 3, 4, 3, 4, 4, 5,
	2, 3, 3, 4, 3, 4, 4, 5, 3, 4, 4, 5, 4, 5, 5, 6,
	2, 3, 3, 4, 3, 4, 4, 5, 3, 4, 4, 5, 4, 5, 5, 6,
	3, 4, 4, 5, 4, 5, 5, 6, 4, 5, 5, 6, 5, 6, 6, 7,
	1, 2, 2, 3, 2, 3, 3, 4, 2, 3, 3, 4, 3, 4, 4, 5,
	2, 3, 3, 4, 3, 4, 4, 5, 3, 4, 4, 5, 4, 5, 5, 6,
	2, 3, 3, 4, 3, 4, 4, 5, 3, 4, 4, 5, 4, 5, 5, 6,
	3, 4, 4, 5, 4, 5, 5, 6, 4, 5, 5, 6, 5, 6, 6, 7,
	2, 3, 3, 4, 3, 4, 4, 5, 3, 4, 4, 5, 4, 5, 5, 6,
	3, 4, 4, 5, 4, 5, 5, 6, 4, 5, 5, 6, 5, 6, 6, 7,
	3, 4, 4, 5, 4, 5, 5, 6, 4, 5, 5, 6, 5, 6, 6, 7,
	4, 5, 5, 6, 5, 6, 6, 7, 5, 6, 6, 7, 6, 7, 7, 8,
}
