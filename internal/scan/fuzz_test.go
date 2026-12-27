package scan_test

import (
	"bytes"
	"strings"
	"testing"
	stdutf8 "unicode/utf8"

	"github.com/sleepingeight/sj"
	"github.com/sleepingeight/sj/internal/scan"
)

func acceptsIncompleteTail(b []byte) bool {
	if stdutf8.Valid(b) {
		return true
	}
	for cut := 1; cut <= 3 && cut <= len(b); cut++ {
		tail := b[len(b)-cut:]
		if stdutf8.Valid(b[:len(b)-cut]) && !stdutf8.FullRune(tail) {
			return true
		}
	}
	return false
}

func FuzzScanIndexesOptions(f *testing.F) {
	type seed struct {
		in       []byte
		validate bool
	}
	seeds := []seed{
		{[]byte(`{"a":"x","b":[1,2,3]}`), true},
		{[]byte(`"` + strings.Repeat("x", 63) + `\n"`), true},
		{[]byte{'"', 'a', 0xff, 'b', '"'}, true},
		{[]byte{'"', 'a', 0xff, 'b', '"'}, false},
		{[]byte(`{"a":"even \\ run","b":"odd \\\" quote"}`), false},
		{[]byte(strings.Repeat(" ", 64) + "[]"), true},
		{append([]byte(`["`), bytes.Repeat([]byte("a"), 62)...), true},
		{[]byte{0x0f, 0xff}, true},
		{[]byte{0x0f, 0xc3}, true},
		{append(bytes.Repeat([]byte("0"), 63), 0xff), true},
	}
	for _, s := range seeds {
		f.Add(s.in, s.validate)
	}
	f.Fuzz(func(t *testing.T, input []byte, validate bool) {
		if len(input) > 4096 {
			t.Skip()
		}
		blocks := (len(input) + 63) / 64
		seeded := make([]uint32, 0, max(512, blocks*64))
		checkScanIndexesRun(t, input, validate, nil)
		checkScanIndexesRun(t, input, validate, seeded[:0])
	})
}

func checkScanIndexesRun(
	t *testing.T,
	input []byte,
	validate bool,
	indexes []uint32,
) {
	t.Helper()
	strictValid := stdutf8.Valid(input)
	validOrPartialTail := acceptsIncompleteTail(input)
	opts := scan.Options{ValidateUTF8: validate}
	idx, res, err := scan.IndexesWithOptions(input, len(input), indexes, opts)
	want, wantErr := scanIndexesReference(input, len(input))
	if !validate {
		if !sameScanError(err, wantErr) {
			t.Fatalf("error=%v want %v for %q", err, wantErr, input)
		}
		if err == nil {
			if !res.UTF8OK {
				t.Fatalf("UTF8OK=false without validation for %q", input)
			}
			if res.SawBackslash != bytes.Contains(input, []byte{'\\'}) {
				t.Fatalf("SawBackslash=%v for %q", res.SawBackslash, input)
			}
			checkIndexOrder(t, input, idx, true)
			checkFuzzScanIndexes(t, input, idx, want)
		} else {
			checkIndexOrder(t, input, idx, false)
		}
		return
	}
	switch {
	case wantErr == nil:
		if !strictValid {
			if err == nil {
				t.Fatalf("invalid UTF-8 accepted for %q (cap=%d)",
					input, cap(indexes))
			}
			if sj.CodeOf(err) != sj.CodeUTF8 || res.UTF8OK {
				t.Fatalf("error=%v UTF8OK=%v for invalid UTF-8 %q (cap=%d)",
					err, res.UTF8OK, input, cap(indexes))
			}
			checkIndexOrder(t, input, idx, false)
			return
		}
		if err != nil {
			t.Fatalf("valid UTF-8 input failed: %v for %q", err, input)
		}
		if !res.UTF8OK {
			t.Fatalf("UTF8OK=false on success for %q", input)
		}
		if res.SawBackslash != bytes.Contains(input, []byte{'\\'}) {
			t.Fatalf("SawBackslash=%v for %q", res.SawBackslash, input)
		}
		checkIndexOrder(t, input, idx, true)
		checkFuzzScanIndexes(t, input, idx, want)
	case sj.CodeOf(wantErr) == sj.CodeUnclosedString:
		if !validOrPartialTail {
			if err == nil || sj.CodeOf(err) != sj.CodeUTF8 || res.UTF8OK {
				t.Fatalf("unclosed invalid UTF-8: err=%v UTF8OK=%v for %q",
					err, res.UTF8OK, input)
			}
		} else if !sameScanError(err, wantErr) || !res.UTF8OK {
			t.Fatalf("unclosed string: err=%v UTF8OK=%v want %v for %q",
				err, res.UTF8OK, wantErr, input)
		}
	case !strictValid:
		if err == nil || (sj.CodeOf(err) != sj.CodeUTF8 &&
			sj.CodeOf(err) != sj.CodeOf(wantErr)) {
			t.Fatalf("error=%v want %v or UTF8 for %q",
				err, wantErr, input)
		}
	case !sameScanError(err, wantErr):
		t.Fatalf("error=%v want %v for %q", err, wantErr, input)
	}
	if err != nil {
		checkIndexOrder(t, input, idx, false)
	}
}

func checkFuzzScanIndexes(t *testing.T, input []byte, got, want []uint32) {
	t.Helper()
	if !slicesEqualUint32(got, want) {
		t.Fatalf("indexes=%v want %v for %q", got, want, input)
	}
}

func slicesEqualUint32(a, b []uint32) bool {
	if len(a) != len(b) {
		return false
	}
	for i := range a {
		if a[i] != b[i] {
			return false
		}
	}
	return true
}

func checkIndexOrder(t *testing.T, input []byte, idx []uint32, success bool) {
	t.Helper()
	limit := len(idx)
	if success {
		if len(idx) < 2 || idx[limit-2] != uint32(len(input)) ||
			idx[limit-1] != uint32(len(input)) {
			t.Fatalf("missing sentinels in %v for %q", idx, input)
		}
		limit -= 2
	}
	prev := -1
	for _, pos := range idx[:limit] {
		if int(pos) >= len(input) {
			t.Fatalf("index %d out of range for %q", pos, input)
		}
		if int(pos) <= prev {
			t.Fatalf("indexes not increasing: %v for %q", idx, input)
		}
		prev = int(pos)
	}
}
