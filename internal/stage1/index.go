package stage1

import sjutf8 "github.com/sleepingeight/sj/internal/utf8"

// ScanOptions selects optional work during a stage-1 scan. The zero value
// performs only structural indexing.
type ScanOptions struct {
	// ValidateUTF8 checks UTF-8 while scanning instead of requiring a
	// separate validation pass.
	ValidateUTF8 bool
	// Braces, when non-nil, receives two uint64 masks per 64-byte block: the
	// structural mask and the mask of braces outside strings. It must have
	// room for 2 per block.
	Braces []uint64
	// PadScratch is reusable storage for the padded tail of small inputs.
	PadScratch *[512]byte
}

// ScanResult reports optional stage-1 outputs. UTF8OK is true when no
// validation was requested or the scanned bytes are valid UTF-8. BracesOK is
// true when every scanned block wrote brace masks.
type ScanResult struct {
	SawBackslash bool
	UTF8OK       bool
	BracesOK     bool
}

// ScanIndexesWithOptions is ScanIndexes with optional fused UTF-8 validation
// and brace masks. On error the returned indexes are the structural offsets
// emitted before the error, and UTF8OK reports the validated prefix.
func ScanIndexesWithOptions(
	b []byte,
	n int,
	indexes []uint32,
	opts ScanOptions,
) ([]uint32, ScanResult, error) {
	st := scanState{
		validate:   opts.ValidateUTF8,
		braces:     opts.Braces,
		padScratch: opts.PadScratch,
		braceOK:    true,
	}
	idx, err := scanIndexesSeam(b, n, indexes, &st)
	res := ScanResult{
		SawBackslash: st.sawBackslash,
		UTF8OK:       !st.validate || !st.utf8Err,
		BracesOK:     st.braceOK,
	}
	return idx, res, err
}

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
	idx, res, err := ScanIndexesWithOptions(b, n, indexes, ScanOptions{})
	return idx, res.SawBackslash, err
}

// scanState is arch-specific: the assembly scanners keep extra state, so its
// definition lives in scanstate_arch.go and scanstate_fallback.go.

// scanIndexesSeam dispatches to the architecture scanner.
func scanIndexesSeam(
	b []byte,
	n int,
	indexes []uint32,
	st *scanState,
) ([]uint32, error) {
	return scanIndexesWithBackslashState(b, n, indexes, st)
}

// SeedIndexScratch sizes a fresh or small index scratch from the input length
// instead of growing it by doubling. Reused scratch with room for the leaf path
// is returned unchanged.
func SeedIndexScratch(indexes []uint32, n int) []uint32 {
	if cap(indexes) >= 64 {
		return indexes
	}
	hint := n / 2
	if n > 1<<20 {
		hint = n * 3 / 8
	}
	if hint < 512 {
		hint = 512
	}
	return make([]uint32, 0, hint)
}

// validPrefixAllowIncomplete reports whether b[:n] is valid UTF-8, tolerating
// one truncated multi-byte sequence at the end like C++ trim_partial_utf8.
func validPrefixAllowIncomplete(b []byte, n int) bool {
	return sjutf8.ValidPrefixWithIncompleteTail(b, n)
}
