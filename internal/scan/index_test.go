package scan_test

import (
	"errors"
	"math/rand"
	"slices"
	"strconv"
	"strings"
	"testing"

	"github.com/sleepingeight/sj"
	"github.com/sleepingeight/sj/internal/scan"
)

func scanIndexes(b []byte, n int, indexes []uint32) ([]uint32, error) {
	idx, _, err := scan.IndexesWithOptions(b, n, indexes, scan.Options{})
	return idx, err
}

func scanIndexesWithBackslash(b []byte, n int, indexes []uint32) ([]uint32, bool, error) {
	idx, res, err := scan.IndexesWithOptions(b, n, indexes, scan.Options{})
	return idx, res.SawBackslash, err
}

func scanIndexesReference(b []byte, n int) ([]uint32, error) {
	var idx []uint32
	inString, escaped, prevScalar := false, false, false
	for off := range n {
		c := b[off]
		if inString {
			if c < 0x20 {
				return idx, &sj.Error{Code: sj.CodeUnescapedChars, Offset: int64(off)}
			}
			switch {
			case escaped:
				escaped = false
			case c == '\\':
				escaped = true
			case c == '"':
				idx = append(idx, uint32(off))
				inString = false
			}
			prevScalar = false
			continue
		}
		switch c {
		case '"':
			idx = append(idx, uint32(off))
			inString = true
			prevScalar = false
		case ' ', '\t', '\n', '\r':
			prevScalar = false
		case '[', ']', '{', '}', ',', ':':
			idx = append(idx, uint32(off))
			prevScalar = false
		default:
			if !prevScalar {
				idx = append(idx, uint32(off))
			}
			prevScalar = true
		}
	}
	if inString {
		return idx, &sj.Error{Code: sj.CodeUnclosedString, Offset: int64(n)}
	}
	return append(idx, uint32(n), uint32(n)), nil
}

func sameScanError(got, want error) bool {
	if got == nil || want == nil {
		return got == nil && want == nil
	}
	gotErr, gotOK := errors.AsType[*sj.Error](got)
	wantErr, wantOK := errors.AsType[*sj.Error](want)
	return gotOK && wantOK && gotErr.Code == wantErr.Code && gotErr.Offset == wantErr.Offset
}

func compareScanWithReference(t *testing.T, input []byte) {
	t.Helper()

	want, wantErr := scanIndexesReference(input, len(input))
	check := func(name string, scratch []uint32) {
		t.Helper()
		got, gotErr := scanIndexes(input, len(input), scratch)
		if !slices.Equal(got, want) {
			t.Fatalf("%s input %q: indexes = %v, want %v", name, input, got, want)
		}
		if !sameScanError(gotErr, wantErr) {
			t.Fatalf("%s input %q: error = %v, want %v", name, input, gotErr, wantErr)
		}
	}

	check("nil scratch", nil)
	check("preallocated scratch", make([]uint32, 0, len(input)*2+128))
}

func TestScanIndexesEmptyAndSentinels(t *testing.T) {
	t.Run("empty input", func(t *testing.T) {
		got, err := scanIndexes(nil, 0, nil)
		if err != nil {
			t.Fatalf("ScanIndexes(empty) error = %v", err)
		}
		if want := []uint32{0, 0}; !slices.Equal(got, want) {
			t.Fatalf("ScanIndexes(empty) = %v, want %v", got, want)
		}
	})

	t.Run("success ends with two length sentinels", func(t *testing.T) {
		input := []byte(`{"a":1}`)
		got, err := scanIndexes(input, len(input), nil)
		if err != nil {
			t.Fatalf("ScanIndexes(%q) error = %v", input, err)
		}
		if len(got) < 2 || got[len(got)-2] != uint32(len(input)) ||
			got[len(got)-1] != uint32(len(input)) {
			t.Fatalf("ScanIndexes(%q) = %v, want two trailing %d sentinels",
				input, got, len(input))
		}
	})
}

func TestScanIndexesErrors(t *testing.T) {
	partialFallback := make([]byte, 65)
	partialFallback[0] = '['
	partialFallback[1] = ','
	partialFallback[2] = 0x01
	for i := 3; i < len(partialFallback); i++ {
		partialFallback[i] = 'a'
	}
	partialFallback[63] = '\\'

	tests := []struct {
		name        string
		input       []byte
		wantIndexes []uint32
		wantCode    sj.Code
		wantOffset  int64
	}{
		{
			name:        "unclosed string",
			input:       []byte(`"abc`),
			wantIndexes: []uint32{0},
			wantCode:    sj.CodeUnclosedString,
			wantOffset:  4,
		},
		{
			name:        "unescaped control in string",
			input:       []byte("\"a\x01\""),
			wantIndexes: []uint32{0},
			wantCode:    sj.CodeUnescapedChars,
			wantOffset:  2,
		},
		{
			name:        "raw control after backslash",
			input:       []byte("\"a\\\n\""),
			wantIndexes: []uint32{0},
			wantCode:    sj.CodeUnescapedChars,
			wantOffset:  3,
		},
		{
			name:        "control outside string is a scalar",
			input:       []byte("[1,\x01]"),
			wantIndexes: []uint32{0, 1, 2, 3, 4, 5, 5},
			wantCode:    sj.CodeOK,
		},
		{
			name:        "outside-string backslash and control are scalar bytes",
			input:       partialFallback,
			wantIndexes: []uint32{0, 1, 2, 65, 65},
			wantCode:    sj.CodeOK,
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, err := scanIndexes(tt.input, len(tt.input), nil)
			if !slices.Equal(got, tt.wantIndexes) {
				t.Fatalf("indexes = %v, want %v", got, tt.wantIndexes)
			}
			if sj.CodeOf(err) != tt.wantCode {
				t.Fatalf("error = %v, want code %v", err, tt.wantCode)
			}
			if tt.wantCode == sj.CodeOK {
				if err != nil {
					t.Fatalf("error = %v, want nil", err)
				}
				return
			}
			typed, ok := errors.AsType[*sj.Error](err)
			if !ok {
				t.Fatalf("error = %T, want *sj.Error", err)
			}
			if typed.Offset != tt.wantOffset {
				t.Fatalf("offset = %d, want %d", typed.Offset, tt.wantOffset)
			}
		})
	}
}

func TestScanIndexesMatchesReference(t *testing.T) {
	inputs := []struct {
		name  string
		input []byte
	}{
		{
			name:  "object with long string",
			input: []byte(`{"a":"plain string across more than one word","b":[1,2,3]}`),
		},
		{
			name: "strings across word and block edges",
			input: []byte(`["` + strings.Repeat("x", 61) + `",{"k":"` +
				strings.Repeat("y", 67) + `"}]`),
		},
		{
			name:  "escaped quotes and backslash runs",
			input: []byte(`["escaped: \" quote", "backslash \\\\ run", 123]`),
		},
		{
			name:  "spaces before escape",
			input: []byte(`["string"` + strings.Repeat(" ", 54) + `,"\n"]`),
		},
		{
			name:  "multibyte scalar starts",
			input: []byte("[\"caf\xc3\xa9\",1]"),
		},
		{
			name:  "outside backslash before quote",
			input: []byte(`\ "x"`),
		},
		{
			name:  "backslash inside object",
			input: []byte(`{"a":1\}`),
		},
	}
	for _, tt := range inputs {
		t.Run(tt.name, func(t *testing.T) {
			compareScanWithReference(t, tt.input)
		})
	}
}

func TestScanIndexesEscapeRunsAcrossBoundaries(t *testing.T) {
	boundaries := []int{7, 8, 15, 16, 31, 32, 63, 64, 127, 128}
	for _, boundary := range boundaries {
		for _, startDelta := range []int{-1, 0, 1} {
			start := boundary + startDelta
			if start < 1 {
				continue
			}
			for runLen := 0; runLen <= 66; runLen++ {
				input := []byte{'"'}
				input = append(input, []byte(strings.Repeat("a", start-1))...)
				input = append(input, []byte(strings.Repeat("\\", runLen))...)
				input = append(input, []byte(`"tail"`)...)
				compareScanWithReference(t, input)
			}
		}
	}
}

func TestScanIndexesEscapeCarryIntoFollowingBlock(t *testing.T) {
	for _, next := range []byte{0x00, 0x01, 0x1f, '"', '\\'} {
		input := []byte{'"'}
		input = append(input, []byte(strings.Repeat("a", 62))...)
		input = append(input, '\\')
		input = append(input, next)
		input = append(input, []byte(`x"`)...)
		compareScanWithReference(t, input)
	}
}

func TestScanIndexesControlBoundaries(t *testing.T) {
	for _, n := range []int{64, 65, 127, 128, 129, 193} {
		for pos := range n {
			for control := range byte(0x20) {
				outside := []byte(strings.Repeat(" ", n))
				outside[pos] = control
				compareScanWithReference(t, outside)

				inside := []byte(`"` + strings.Repeat("a", n-2) + `"`)
				if pos > 0 && pos < n-1 {
					inside[pos] = control
					compareScanWithReference(t, inside)
				}
			}
		}
	}
}

func TestScanIndexesRandomAlphabetDifferential(t *testing.T) {
	rng := rand.New(rand.NewSource(0xe5ca5e))
	alphabet := []byte("ab01 _\t\n\r{}[],:\"\\\x00\x01\x1f\x80\xff")
	lengths := []int{0, 1, 7, 8, 15, 16, 31, 32, 63, 64, 65, 127, 128, 129,
		255, 256, 257, 1023, 1024, 4095, 4096}
	for _, n := range lengths {
		t.Run("length-"+strconv.Itoa(n), func(t *testing.T) {
			for range 32 {
				input := make([]byte, n)
				for i := range input {
					input[i] = alphabet[rng.Intn(len(alphabet))]
				}
				compareScanWithReference(t, input)
			}
		})
	}
}

func TestScanIndexesIgnoresPaddingAfterLength(t *testing.T) {
	for n := 0; n <= 193; n++ {
		input := []byte(strings.Repeat(" ", n+64))
		for i := n; i < len(input); i++ {
			input[i] = []byte{'"', '\\', 0, '[', 0xff}[i%5]
		}
		for i := 0; i < n; i += 13 {
			input[i] = '1'
		}

		want, wantErr := scanIndexesReference(input, n)
		got, gotErr := scanIndexes(input, n, nil)
		if !slices.Equal(got, want) || !sameScanError(gotErr, wantErr) {
			t.Fatalf("n=%d: indexes=%v error=%v, want %v error=%v", n, got, gotErr, want, wantErr)
		}
	}
}

func TestScanIndexesReusesScratchCapacity(t *testing.T) {
	input := []byte(`{"key":"value","items":[1,2,3],"ok":true}`)
	scratch := make([]uint32, 0, 2*len(input)+128)
	if _, err := scanIndexes(input, len(input), scratch); err != nil {
		t.Fatalf("initial ScanIndexes error = %v", err)
	}

	poisoned := scratch[:4]
	for i := range poisoned {
		poisoned[i] = ^uint32(0)
	}
	want, wantErr := scanIndexesReference(input, len(input))
	got, gotErr := scanIndexes(input, len(input), poisoned)
	if !slices.Equal(got, want) || !sameScanError(gotErr, wantErr) {
		t.Fatalf("reused scratch: indexes=%v error=%v, want %v error=%v",
			got, gotErr, want, wantErr)
	}
	if len(got) == 0 || &got[0] != &poisoned[0] {
		t.Fatal("ScanIndexes allocated instead of reusing scratch capacity")
	}
}

var _scanIndexSink []uint32
var _scanErrorSink error

func TestScanIndexesAllocations(t *testing.T) {
	input := []byte(strings.Repeat(`{"message":"hello \"world\"","n":123},`, 4))
	scratch := make([]uint32, 0, 2*len(input)+256)

	if _, err := scanIndexes(input, len(input), scratch); err != nil {
		t.Fatalf("ScanIndexes error = %v", err)
	}

	allocs := testing.AllocsPerRun(100, func() {
		_scanIndexSink, _scanErrorSink = scanIndexes(input, len(input), scratch)
	})
	if allocs != 0 {
		t.Fatalf("ScanIndexes allocations = %.2f, want 0", allocs)
	}
	if _scanErrorSink != nil {
		t.Fatalf("ScanIndexes error = %v", _scanErrorSink)
	}
}

func FuzzScanIndexes(f *testing.F) {
	f.Add([]byte(`{"a":"x","b":[1,2,3]}`))
	f.Add([]byte(`"` + strings.Repeat("x", 63) + `\"end"`))
	f.Add([]byte(`{"a":"even \\\\ run","b":"odd \\\" quote"}`))
	f.Add([]byte{'"', 'a', '\\', 0x01, 'b', '"'})
	f.Add([]byte{'0', '0', '0', '0', '\\', '0', '0', ' ', '0', 0})
	f.Fuzz(func(t *testing.T, input []byte) {
		if len(input) > 4096 {
			t.Skip()
		}
		compareScanWithReference(t, input)
		if _, saw, err := scanIndexesWithBackslash(input, len(input), nil); err == nil {
			if want := slices.Contains(input, byte('\\')); saw != want {
				t.Fatalf("sawBackslash=%v, want %v for %q", saw, want, input)
			}
		}
	})
}

func TestScanIndexesWithBackslash(t *testing.T) {
	longPlain := `{"a":"` + strings.Repeat("x", 60) + `"}`
	longEscaped := `{"a":"` + strings.Repeat("x", 60) + `\n"}`
	tests := []struct {
		name       string
		input      []byte
		wantSaw    bool
		wantCode   sj.Code
		wantOffset int64
	}{
		{name: "empty", input: []byte(""), wantSaw: false, wantCode: sj.CodeOK, wantOffset: 0},
		{
			name:     "plain",
			input:    []byte(`{"a":"value","b":[1,2]}`),
			wantSaw:  false,
			wantCode: sj.CodeOK,
		},
		{name: "short escape", input: []byte(`{"a":"line\n"}`), wantSaw: true, wantCode: sj.CodeOK},
		{name: "outside string", input: []byte(`123\456`), wantSaw: true, wantCode: sj.CodeOK},
		{name: "long plain block", input: []byte(longPlain), wantSaw: false, wantCode: sj.CodeOK},
		{name: "long escape block", input: []byte(longEscaped), wantSaw: true, wantCode: sj.CodeOK},
		{
			name:     "nonascii fallback",
			input:    []byte(`{"a":"é","b":"value"}`),
			wantSaw:  false,
			wantCode: sj.CodeOK,
		},
		{
			name:     "nonascii escape",
			input:    []byte(`{"a":"é","b":"\n"}`),
			wantSaw:  true,
			wantCode: sj.CodeOK,
		},
		{name: "unclosed escaped prefix", input: []byte(`"abc\`), wantSaw: true,
			wantCode: sj.CodeUnclosedString, wantOffset: 5},
		{name: "control before backslash", input: []byte{'"', 0x01, '\\', '"'},
			wantSaw: false, wantCode: sj.CodeUnescapedChars, wantOffset: 1},
		{name: "backslash before control", input: []byte{'[', '1', ',', '\\', ' ', 0x01, ']'},
			wantSaw: true, wantCode: sj.CodeOK},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			idx, saw, err := scanIndexesWithBackslash(tt.input, len(tt.input), nil)
			if saw != tt.wantSaw {
				t.Fatalf("sawBackslash=%v, want %v", saw, tt.wantSaw)
			}
			if sj.CodeOf(err) != tt.wantCode {
				t.Fatalf("error=%v, want code %v", err, tt.wantCode)
			}
			if tt.wantCode != sj.CodeOK {
				typed, ok := errors.AsType[*sj.Error](err)
				if !ok || typed.Offset != tt.wantOffset {
					t.Fatalf("error offset=%v, want %d", err, tt.wantOffset)
				}
			}
			plainIdx, plainErr := scanIndexes(tt.input, len(tt.input), nil)
			if sj.CodeOf(plainErr) != sj.CodeOf(err) || !slices.Equal(idx, plainIdx) {
				t.Fatalf("ScanIndexes mismatch: idx=%v err=%v vs idx=%v err=%v",
					idx, err, plainIdx, plainErr)
			}
		})
	}
}
