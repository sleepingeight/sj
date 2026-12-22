package stage1

// ScanTinyBlock scans a leading plain ASCII JSON block of at most 64 bytes
// without escapes or control bytes. The source must remain readable for 32
// bytes when n <= 32 or 64 bytes otherwise, and dst must hold at least n+10
// uint32 entries. State bit 0 is inString, bit 1 is prevScalar, and base is
// the index value offset. It returns the number of indexes written, flags with
// bit 0 for outgoing inString and bit 1 for prevScalar, and ok false when the
// input must use the full scanner.
func ScanTinyBlock(
	b []byte,
	n int,
	dst []uint32,
	state int,
	base uint32,
) (written, flags int, ok bool) {
	if n <= 0 || n > 64 || len(dst) < n+10 {
		return 0, 0, false
	}
	return archScanTinyBlock(b, n, dst, state, base)
}
