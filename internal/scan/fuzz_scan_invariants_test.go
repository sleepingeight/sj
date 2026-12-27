package scan_test

import (
	stdjson "encoding/json"
	"slices"
	"testing"
	"unicode/utf8"

	"pgregory.net/rapid"

	"github.com/sleepingeight/sj"
	"github.com/sleepingeight/sj/internal/scan"
)

type invFailer interface {
	Fatalf(format string, args ...any)
}

// invReferenceScan mirrors scanIndexesReference and can also support the
// AllowUnclosedString prefix-scan contract.
func invReferenceScan(b []byte, n int, allowUnclosed bool) ([]uint32, bool, error) {
	idx, err := scanIndexesReference(b[:n], n)
	if err != nil && allowUnclosed && sj.CodeOf(err) == sj.CodeUnclosedString {
		return idx, true, nil
	}
	return idx, false, err
}

func invCheckStrictlyIncreasingBelow(f invFailer, label string, idx []uint32, n int) {
	for i, v := range idx {
		if int(v) >= n {
			f.Fatalf("%s: index %d = %d, want < %d (idx=%v)", label, i, v, n, idx)
		}
		if i > 0 && v <= idx[i-1] {
			f.Fatalf("%s: indexes not strictly increasing: %v", label, idx)
		}
	}
}

func invCheckScanOptions(f invFailer, b []byte, n int, opts scan.Options) {
	full := b[:n]
	idx, res, err := scan.IndexesWithOptions(b, n, nil, opts)
	label := "IndexesWithOptions"
	if opts.ValidateUTF8 {
		label += "/utf8"
	}
	if opts.AllowUnclosedString {
		label += "/unclosed"
	}

	utf8Err := sj.CodeOf(err) == sj.CodeUTF8
	if !opts.ValidateUTF8 {
		if !res.UTF8OK {
			f.Fatalf("%s: UTF8OK=false without ValidateUTF8; input=%q", label, full)
		}
	} else {
		// The scanner can report a structural error before UTF-8 validation.
		// UTF8OK=false with a non-UTF-8 error is valid only when the input
		// itself is not valid UTF-8.
		if utf8Err && res.UTF8OK {
			f.Fatalf("%s: UTF-8 error with UTF8OK=true; input=%q err=%v",
				label, full, err)
		}
		if !res.UTF8OK && utf8.Valid(full) {
			f.Fatalf("%s: UTF8OK=false for valid UTF-8; input=%q err=%v",
				label, full, err)
		}
		if err == nil && !res.UTF8OK {
			f.Fatalf("%s: success with UTF8OK=false; input=%q", label, full)
		}
	}

	if utf8Err {
		// The reference scanner does not validate UTF-8, so only the index
		// shape is defined here.
		invCheckStrictlyIncreasingBelow(f, label+" utf8 error", idx, n)
		return
	}

	if err == nil {
		if res.UnclosedString {
			if !opts.AllowUnclosedString {
				f.Fatalf("%s: UnclosedString=true without AllowUnclosedString", label)
			}
			invCheckStrictlyIncreasingBelow(f, label+" unclosed", idx, n)
		} else {
			if len(idx) < 2 || int(idx[len(idx)-2]) != n ||
				int(idx[len(idx)-1]) != n {
				f.Fatalf("%s: success missing sentinels n=%d: %v", label, n, idx)
			}
			invCheckStrictlyIncreasingBelow(f, label+" prefix", idx[:len(idx)-2], n)
		}
	} else {
		invCheckStrictlyIncreasingBelow(f, label+" error", idx, n)
	}

	refIdx, refUnclosed, refErr := invReferenceScan(b, n, opts.AllowUnclosedString)
	if !sameScanError(err, refErr) {
		f.Fatalf("%s: err=%v, want %v; input=%q", label, err, refErr, full)
	}
	if !slices.Equal(idx, refIdx) {
		f.Fatalf("%s: idx=%v, want %v; input=%q", label, idx, refIdx, full)
	}
	if err == nil && res.UnclosedString != refUnclosed {
		f.Fatalf("%s: UnclosedString=%v, want %v; input=%q",
			label, res.UnclosedString, refUnclosed, full)
	}
}

func invCheckAllScanModes(f invFailer, b []byte, n int) {
	invCheckScanOptions(f, b, n, scan.Options{})
	invCheckScanOptions(f, b, n, scan.Options{AllowUnclosedString: true})
	invCheckScanOptions(f, b, n, scan.Options{ValidateUTF8: true})
	invCheckScanOptions(f, b, n, scan.Options{
		ValidateUTF8:        true,
		AllowUnclosedString: true,
	})
	// ScanIndexes must match the default-options path.
	idx, err := scanIndexes(b, n, nil)
	refIdx, refErr := scanIndexesReference(b[:n], n)
	if !sameScanError(err, refErr) || !slices.Equal(idx, refIdx) {
		f.Fatalf("ScanIndexes(%q) = (%v, %v), want (%v, %v)",
			b[:n], idx, err, refIdx, refErr)
	}
}

func FuzzPortableScanInvariants(f *testing.F) {
	seeds := [][]byte{
		{},
		[]byte(`{}`),
		[]byte(`[1,2,{"a":"b"}]`),
		[]byte(`"a\u0041b"`),
		[]byte(`"unclosed`),
		[]byte("{\"a\":\"\xff\"}"),
		[]byte("{\"a\":\"\x01\"}"),
		[]byte("\"\x14\xb1"),
		[]byte(`  `),
		[]byte(`"\ud83d\ude00"`),
	}
	for _, seed := range seeds {
		f.Add(seed)
	}
	f.Fuzz(func(t *testing.T, data []byte) {
		t.Helper()
		if len(data) > 4096 {
			data = data[:4096]
		}
		invCheckAllScanModes(t, data, len(data))
		if len(data) > 1 {
			half := len(data) / 2
			invCheckAllScanModes(t, data, half)
		}
	})
}

func invJSONValueGen(depth int) *rapid.Generator[any] {
	scalar := rapid.OneOf(
		rapid.Just[any](nil),
		rapid.Map(rapid.Bool(), func(v bool) any { return v }),
		rapid.Map(rapid.Float64Range(-1e12, 1e12), func(v float64) any { return v }),
		rapid.Map(rapid.String(), func(v string) any { return v }),
	)
	if depth <= 0 {
		return scalar
	}
	child := invJSONValueGen(depth - 1)
	return rapid.OneOf(
		scalar,
		rapid.Map(rapid.SliceOfN(child, 0, 4), func(v []any) any { return v }),
		rapid.Map(rapid.MapOfN(rapid.String(), child, 0, 4),
			func(v map[string]any) any { return v }),
	)
}

var invJSONValue = invJSONValueGen(3)

func TestScanValidJSONAcceptance(t *testing.T) {
	rapid.Check(t, func(t *rapid.T) {
		v := invJSONValue.Draw(t, "value")
		raw, err := stdjson.Marshal(v)
		if err != nil {
			t.Fatalf("stdjson.Marshal(%#v): %v", v, err)
		}
		if !stdjson.Valid(raw) {
			t.Fatalf("stdjson.Valid(%q) = false", raw)
		}
		if !utf8.Valid(raw) {
			t.Fatalf("Marshal produced invalid UTF-8: %q", raw)
		}
		idx, res, err := scan.IndexesWithOptions(
			raw, len(raw), nil, scan.Options{ValidateUTF8: true},
		)
		if err != nil {
			t.Fatalf("IndexesWithOptions(%q): %v", raw, err)
		}
		if !res.UTF8OK {
			t.Fatalf("UTF8OK=false for %q", raw)
		}
		want, wantErr := scanIndexesReference(raw, len(raw))
		if wantErr != nil {
			t.Fatalf("reference(%q): %v", raw, wantErr)
		}
		if !slices.Equal(idx, want) {
			t.Fatalf("indexes(%q) = %v, want %v", raw, idx, want)
		}
	})
}

func TestScanValidBytesImplication(t *testing.T) {
	rapid.Check(t, func(t *rapid.T) {
		raw := rapid.OneOf(
			rapid.SliceOfN(rapid.Byte(), 0, 64),
			rapid.Map(rapid.String(), func(s string) []byte { return []byte(s) }),
		).Draw(t, "input")
		if len(raw) > 4096 {
			raw = raw[:4096]
		}
		if !utf8.Valid(raw) || !stdjson.Valid(raw) {
			return
		}
		_, _, err := scan.IndexesWithOptions(
			raw, len(raw), nil, scan.Options{ValidateUTF8: true},
		)
		if err != nil {
			t.Fatalf("encoding/json accepts %q but Scan failed: %v", raw, err)
		}
	})
}
