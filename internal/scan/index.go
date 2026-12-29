package scan

// Options selects optional work for a scan. With the zero value, the scan only
// produces the structural indexes.
type Options struct {
	// ValidateUTF8 reports whether the scanned bytes are valid UTF-8. The scan
	// does not report invalid UTF-8 as an error. Callers that reject invalid
	// UTF-8 check Result.UTF8OK; callers that replace invalid UTF-8 bytes with
	// U+FFFD use Result.UTF8OK to pick the slow path.
	ValidateUTF8 bool
	// PadScratch is reusable storage for the padded tail of small inputs.
	PadScratch *[512]byte
	// AllowUnclosedString treats a scan that ends inside a string as a
	// successful prefix scan. In that case the call does not return
	// CodeUnclosedString. The returned indexes omit the final two sentinels, and
	// UnclosedString reports the truncated string. Chunked stream scanners can
	// then reuse one scan buffer across windows and allocate no error for each
	// window.
	AllowUnclosedString bool
}

// Result reports optional scan results. UTF8OK is true when the caller does
// not request validation or the scanned bytes are valid UTF-8. Invalid UTF-8
// is not a structural error: the scan still succeeds and reports UTF8OK as
// false.
type Result struct {
	SawBackslash   bool
	UTF8OK         bool
	UnclosedString bool
}

// IndexesWithOptions locates JSON structural byte offsets in b[:n] and can
// fuse UTF-8 validation into the scan. It reuses the capacity of indexes and
// returns the extended buffer. On success, the result contains the offsets
// of quotes, operators, and scalar starts, then two sentinel values equal to
// n.
//
// Each offset goes into the result in input order. On malformed input, the
// call returns the offsets that it emitted before the error and an *sj.Error
// whose code is CodeSyntax, CodeUnescapedChars, or CodeUnclosedString. UTF8OK
// then reports the UTF-8 state of the scanned bytes. The two sentinels go into
// the result only on success. Invalid UTF-8 is never an error from this
// function. Check Result.UTF8OK when the caller needs valid UTF-8.
//
// The caller must pass 0 <= n <= len(b). The scan ignores bytes beyond b[:n].
func IndexesWithOptions(
	b []byte,
	n int,
	indexes []uint32,
	opts Options,
) ([]uint32, Result, error) {
	st := scanState{
		validate:      opts.ValidateUTF8,
		padScratch:    opts.PadScratch,
		allowUnclosed: opts.AllowUnclosedString,
	}
	idx, err := scanIndexesTableState(b, n, indexes, &st)
	res := Result{
		SawBackslash:   st.sawBackslash,
		UTF8OK:         !st.validate || !st.utf8Err,
		UnclosedString: st.unclosedString,
	}
	return idx, res, err
}

// scanState carries optional work through a scan.
type scanState struct {
	validate       bool
	utf8Err        bool
	padScratch     *[512]byte
	sawBackslash   bool
	allowUnclosed  bool
	unclosedString bool
}

// SeedIndexScratch sizes a fresh or small index scratch from the input length.
// It does not double the capacity of the scratch. The call returns reused
// scratch with room for the leaf path unchanged.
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
