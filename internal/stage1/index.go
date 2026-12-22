package stage1

// ScanIndexes locates JSON structural byte offsets in b[:n]. It reuses the
// capacity of indexes and returns the resulting indexes. On success, the
// result contains the offsets of quotes, operators, and scalar starts followed
// by two sentinel values equal to n.
//
// Each offset is appended in input order. On malformed input, ScanIndexes
// returns the offsets emitted before the error together with an *sjerr.Error
// whose code is CodeTape, CodeUnescapedChars, or CodeUnclosedString. The
// two trailing sentinels are appended only on success.
//
// ScanIndexes requires 0 <= n <= len(b). Bytes beyond b[:n] are ignored.
func ScanIndexes(b []byte, n int, indexes []uint32) ([]uint32, error) {
	idx, _, err := ScanIndexesWithBackslash(b, n, indexes)
	return idx, err
}

// ScanIndexesWithBackslash is ScanIndexes and also reports whether it saw a
// backslash byte. On success the boolean reports whether b[:n] contains a
// backslash. On an error it reflects only the scanned prefix. The hint lets
// string accessors skip per-string escape scans on documents that cannot
// contain escapes.
func ScanIndexesWithBackslash(b []byte, n int, indexes []uint32) ([]uint32, bool, error) {
	return scanIndexesWithBackslash(b, n, indexes)
}
