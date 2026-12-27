package scan_test

import (
	"bytes"
	"errors"
	"flag"
	"slices"
	"strconv"
	"testing"

	"github.com/sleepingeight/sj"

	"pgregory.net/rapid"

	"github.com/sleepingeight/sj/internal/scan"
	sjutf8 "github.com/sleepingeight/sj/internal/utf8"
)

var pbtScanAlphabet = []byte(
	"{}[],:\"\\ \t\n\r0123456789.eE+-truefalsn\x00\x7f\x80\xc3\xa9" +
		"\xed\xa0\x80\xf0\x9f\x98\x80\xff",
)

func pbtScanInputGen() *rapid.Generator[[]byte] {
	frag := rapid.SampledFrom([][]byte{
		[]byte(`{"a":1}`), []byte(`[1,2,3]`), []byte(`"hello"`),
		[]byte(`{"k":"v\n\"q\""}`), []byte("[\"caf\xc3\xa9\"]"),
		[]byte(`  `), []byte(`\`), []byte("\x80"), []byte("\xed\xa0\x80"),
		[]byte("\x00"), []byte("\xc3"), []byte(`"`), []byte(`\u00e9`),
	})
	return rapid.OneOf(
		rapid.Custom(func(t *rapid.T) []byte {
			n := rapid.IntRange(0, 12).Draw(t, "frags")
			var out []byte
			for range n {
				f := frag.Draw(t, "frag")
				out = append(out, f...)
			}
			return out
		}),
		rapid.Custom(func(t *rapid.T) []byte {
			n := rapid.IntRange(0, 64).Draw(t, "len")
			out := make([]byte, n)
			for i := range out {
				idx := rapid.IntRange(0, len(pbtScanAlphabet)-1).Draw(t, "b")
				out[i] = pbtScanAlphabet[idx]
			}
			return out
		}),
	)
}

func TestPBTScanIndexesWithOptionsContracts(t *testing.T) {
	rapid.Check(t, func(t *rapid.T) {
		b := pbtScanInputGen().Draw(t, "input")
		n := len(b)
		if rapid.Bool().Draw(t, "trim") && n > 0 {
			n = rapid.IntRange(0, n).Draw(t, "n")
		}
		// Bytes beyond n must be ignored.
		extra := bytes.Clone(b)
		extra = append(extra, []byte("\"trailing garbage {}\xff")...)

		base, baseErr := scanIndexes(extra, n, nil)
		opts, res, optErr := scan.IndexesWithOptions(
			extra, n, nil, scan.Options{ValidateUTF8: true},
		)
		want, wantErr := scanIndexesReference(extra, n)

		var optSE, baseSE *sj.Error
		if optErr != nil && !errors.As(optErr, &optSE) {
			t.Fatalf("input %q: options error %v is not *sj.Error", b[:n], optErr)
		}
		if baseErr != nil && !errors.As(baseErr, &baseSE) {
			t.Fatalf("input %q: base error %v is not *sj.Error", b[:n], baseErr)
		}

		switch {
		case optErr == nil:
			if baseErr != nil {
				t.Fatalf("input %q: options succeeded, base failed: %v", b[:n], baseErr)
			}
			if !slices.Equal(opts, want) || !slices.Equal(base, want) {
				t.Fatalf("input %q: indexes opts=%v base=%v, want %v",
					b[:n], opts, base, want)
			}
			if !res.UTF8OK {
				t.Fatalf("input %q: options succeeded with UTF8OK=false", b[:n])
			}
			// The scanner tolerates a truncated multi-byte sequence at the very end.
			// Streaming callers can then carry it to the chunk that follows. This
			// matches validPrefixAllowIncomplete.
			if got := sjutf8.ValidPrefixWithIncompleteTail(b[:n], n); !got {
				t.Fatalf("input %q: options accepted invalid UTF-8", b[:n])
			}
			if wantBackslash := bytes.ContainsRune(b[:n], '\\'); res.SawBackslash != wantBackslash {
				t.Fatalf("input %q: SawBackslash=%v, want %v",
					b[:n], res.SawBackslash, wantBackslash)
			}
			if len(opts) < 2 || opts[len(opts)-2] != uint32(n) ||
				opts[len(opts)-1] != uint32(n) {
				t.Fatalf("input %q: bad sentinels in %v", b[:n], opts)
			}
			for i, off := range opts {
				if off > uint32(n) {
					t.Fatalf("input %q: index %d = %d > n=%d", b[:n], i, off, n)
				}
				if i > 0 && off < opts[i-1] {
					t.Fatalf("input %q: indexes not sorted: %v", b[:n], opts)
				}
			}
		case sj.CodeOf(optErr) == sj.CodeUTF8:
			if baseErr != nil {
				// One path can report a structural error before UTF-8 validation.
				// The plain scanner must report the structural error. Here, check
				// only the bounds.
				if baseSE.Offset < -1 || baseSE.Offset > int64(n) {
					t.Fatalf("input %q: base error offset %d out of bounds",
						b[:n], baseSE.Offset)
				}
			}
			if optSE.Offset < -1 || optSE.Offset > int64(n) {
				t.Fatalf("input %q: UTF-8 error offset %d out of bounds",
					b[:n], optSE.Offset)
			}
			if sjutf8.Valid(b[:n]) {
				t.Fatalf("input %q: CodeUTF8 for valid UTF-8", b[:n])
			}
		default:
			if optSE.Code == sj.CodeOK {
				t.Fatalf("input %q: non-nil error with CodeOK", b[:n])
			}
			if baseErr == nil || baseSE.Code != optSE.Code ||
				baseSE.Offset != optSE.Offset {
				t.Fatalf("input %q: options error %v, base error %v, reference %v",
					b[:n], optErr, baseErr, wantErr)
			}
			if !slices.Equal(opts, base) {
				t.Fatalf("input %q: options indexes %v != base %v on error",
					b[:n], opts, base)
			}
		}

		if baseErr == nil && optErr != nil {
			if !slices.Equal(base, want) {
				t.Fatalf("input %q: base indexes %v, want %v", b[:n], base, want)
			}
		}
		if baseErr != nil && optErr == nil {
			t.Fatalf("input %q: base failed %v, options succeeded", b[:n], baseErr)
		}
		_ = wantErr
	})
}

func TestPBTScanIndexesMatchesReferenceOnGeneratedStructure(t *testing.T) {
	rapid.Check(t, func(t *rapid.T) {
		// Build a random structurally valid JSON byte soup. The soup can contain
		// invalid UTF-8 bytes inside strings.
		var doc []byte
		doc = append(doc, '[')
		for i := range rapid.IntRange(0, 4).Draw(t, "items") {
			if i > 0 {
				doc = append(doc, ',')
			}
			if rapid.Bool().Draw(t, "quoted") {
				doc = append(doc, '"')
				for range rapid.IntRange(0, 8).Draw(t, "bytes") {
					c := pbtScanAlphabet[rapid.IntRange(
						0, len(pbtScanAlphabet)-1,
					).Draw(t, "c")]
					if c != '"' && c != '\\' && c >= 0x20 {
						doc = append(doc, c)
					}
				}
				doc = append(doc, '"')
			} else {
				doc = append(doc, strconv.Itoa(
					rapid.IntRange(-1000, 1000).Draw(t, "num"))...)
			}
		}
		doc = append(doc, ']')
		got, err := scanIndexes(doc, len(doc), nil)
		want, wantErr := scanIndexesReference(doc, len(doc))
		if !slices.Equal(got, want) {
			t.Fatalf("ScanIndexes(%q) = %v, want %v (err %v vs %v)",
				doc, got, want, err, wantErr)
		}
		if sj.CodeOf(err) != sj.CodeOf(wantErr) {
			t.Fatalf("ScanIndexes(%q) error = %v, want %v", doc, err, wantErr)
		}
	})
}

func init() {
	// Pin rapid's default seed so plain go test runs are deterministic. An
	// explicit -rapid.seed or RAPID_SEED value takes precedence.
	if f := flag.Lookup("rapid.seed"); f != nil && f.Value.String() == "0" {
		_ = f.Value.Set("0x534a000000000006")
	}
}
