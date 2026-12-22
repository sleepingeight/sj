//go:build arm64

package stage1

import (
	"bytes"
	"math/rand"
	"slices"
	"strings"
	"testing"

	"github.com/sleepingeight/sj/internal/sjerr"
)

func armScanReference(b []byte, n int) ([]uint32, error) {
	var idx []uint32
	inString, escaped, prevScalar := false, false, false
	for off := range n {
		c := b[off]
		if inString {
			if c < 0x20 {
				return idx, sjerr.At(sjerr.CodeUnescapedChars, int64(off))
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
		switch {
		case c == '"':
			idx = append(idx, uint32(off))
			inString = true
			prevScalar = false
		case c == ' ' || c == '\t' || c == '\n' || c == '\r':
			prevScalar = false
		case c == '[' || c == ']' || c == '{' || c == '}' || c == ',' || c == ':':
			idx = append(idx, uint32(off))
			prevScalar = false
		case c < 0x20:
			return idx, sjerr.At(sjerr.CodeTape, int64(off))
		default:
			if !prevScalar {
				idx = append(idx, uint32(off))
			}
			prevScalar = true
		}
	}
	if inString {
		return idx, sjerr.At(sjerr.CodeUnclosedString, int64(n))
	}
	return append(idx, uint32(n), uint32(n)), nil
}

func TestARMClassifierMatchesPortable(t *testing.T) {
	rng := rand.New(rand.NewSource(0xa64))
	for trial := range 500 {
		block := make([]byte, 64)
		for i := range block {
			if trial%2 == 0 {
				block[i] = byte(rng.Intn(256))
			} else {
				alphabet := []byte("ab \t\n\r{}[],:\"\\019\x00\x1f\x80\xff")
				block[i] = alphabet[rng.Intn(len(alphabet))]
			}
		}
		if got, want := computeBlockMasks(block), computeBlockMasksPortable(block); got != want {
			t.Fatalf("trial %d: classify mismatch got=%+v want=%+v", trial, got, want)
		}
	}
}

func TestARMScanCleanBlocksMatchesReference(t *testing.T) {
	docs := [][]byte{
		[]byte(strings.Repeat(`{"a":"b","c":[1,true,null]},`, 8)),
		[]byte(`["a\"b\\c","plain",{"k":42}]` + strings.Repeat(" ", 120)),
		[]byte(strings.Repeat(`[{},[],{"a":1},{"b":"x"}]`, 12)),
	}
	for caseIndex, doc := range docs {
		n := len(doc)
		for n%64 != 0 {
			doc = append(doc, ' ')
			n++
		}
		blocks := n / 64
		expectedAll, err := armScanReference(doc[:n], n)
		if err != nil {
			t.Fatalf("case %d reference: %v", caseIndex, err)
		}
		expected := expectedAll[:len(expectedAll)-2]

		dst := make([]uint32, blocks*64)
		braces := make([]uint64, blocks*2)
		consumed, written, nextState := scanCleanBlocks64ARM(
			&doc[0],
			&dst[0],
			uintptr(blocks),
			0,
			0,
			nil,
			&braces[0],
		)
		if int(consumed) != blocks {
			t.Fatalf("case %d consumed = %d, want %d", caseIndex, consumed, blocks)
		}
		if int(written) != len(expected) {
			t.Fatalf("case %d written = %d, want %d", caseIndex, written, len(expected))
		}
		if !slices.Equal(dst[:written], expected) {
			t.Fatalf("case %d indexes = %v, want %v", caseIndex, dst[:written], expected)
		}
		wantBraces := make([]uint64, blocks*2)
		for _, pos := range expected {
			block := int(pos) / 64
			bit := uint64(1) << (uint(pos) % 64)
			wantBraces[2*block] |= bit
			switch doc[pos] {
			case '{', '}', '[', ']':
				wantBraces[2*block+1] |= bit
			}
		}
		if !slices.Equal(braces, wantBraces) {
			t.Fatalf("case %d braces = %v, want %v", caseIndex, braces, wantBraces)
		}
		if bytes.IndexByte(doc[:n], '\\') >= 0 && nextState&16 == 0 {
			t.Fatalf("case %d missed sawBackslash bit", caseIndex)
		}
	}
}

func TestARMTinyBlockKernel(t *testing.T) {
	docs := []string{
		`{"a":[1,true,"x"],"b":3.14}`,
		`[1,2,3]`,
		`{"a":1}`,
		`[{}]`,
		`  {"a":1}  `,
		`[1,2,3,4,5,6,7,8,9,10,11,12,13,14]`,
	}
	for _, doc := range docs {
		buf := make([]byte, 64)
		copy(buf, doc)
		for i := len(doc); i < len(buf); i++ {
			buf[i] = ' '
		}
		dst := make([]uint32, len(doc)+10)
		written, flags, ok := ScanTinyBlock(buf, len(doc), dst, 0, 0)
		if !ok {
			t.Fatalf("%q: tiny scanner rejected plain container", doc)
		}
		if flags != 0 {
			t.Fatalf("%q: flags = %#x, want 0 for complete block", doc, flags)
		}
		wantAll, err := armScanReference([]byte(doc), len(doc))
		if err != nil {
			t.Fatalf("%q reference: %v", doc, err)
		}
		want := wantAll[:len(wantAll)-2]
		if !slices.Equal(dst[:written], want) {
			t.Fatalf("%q: indexes = %v, want %v", doc, dst[:written], want)
		}
	}

	unclosed := `{"a":"unterminated`
	buf := make([]byte, 64)
	copy(buf, unclosed)
	for i := len(unclosed); i < len(buf); i++ {
		buf[i] = ' '
	}
	dst := make([]uint32, len(unclosed)+10)
	written, flags, ok := ScanTinyBlock(buf, len(unclosed), dst, 0, 0)
	if !ok || flags != 1 {
		t.Fatalf("unclosed tiny result ok=%v flags=%#x, want 1", ok, flags)
	}
	want, wantErr := armScanReference([]byte(unclosed), len(unclosed))
	gotErr := sjerr.At(sjerr.CodeUnclosedString, int64(len(unclosed)))
	if sjerr.CodeOf(wantErr) != sjerr.CodeOf(gotErr) {
		t.Fatalf("unclosed reference err = %v", wantErr)
	}
	if !slices.Equal(dst[:written], want) {
		t.Fatalf("unclosed indexes = %v, want %v", dst[:written], want)
	}

	for _, bad := range []string{`{"a":"\n"}`, "{\"a\":\"\x01\"}", "{\"a\":\"\xc3\xa9\"}"} {
		b := make([]byte, 64)
		copy(b, bad)
		dst := make([]uint32, len(bad)+10)
		if _, _, ok := ScanTinyBlock(b, len(bad), dst, 0, 0); ok {
			t.Fatalf("%q unexpectedly accepted by tiny scanner", bad)
		}
	}
}

func TestARMTinyBlockFlagsAndBase(t *testing.T) {
	cases := []struct {
		name      string
		doc       string
		state     int
		base      uint32
		wantFlags int
	}{
		{"scalar t16", "123", 0, 0, 2},
		{"scalar t32", "1234567890123456789012345678901", 0, 0, 2},
		{"scalar t64", "123456789012345678901234567890123", 0, 0, 2},
		{"incoming scalar state", "123", 2, 0, 2},
		{"base offset", "[1,2]", 0, 100, 0},
	}
	for _, tc := range cases {
		buf := make([]byte, 64)
		copy(buf, tc.doc)
		for i := len(tc.doc); i < len(buf); i++ {
			buf[i] = ' '
		}
		dst := make([]uint32, len(tc.doc)+10)
		written, flags, ok := ScanTinyBlock(buf, len(tc.doc), dst, tc.state, tc.base)
		if !ok {
			t.Fatalf("%s: tiny scanner rejected input", tc.name)
		}
		if flags != tc.wantFlags {
			t.Fatalf("%s: flags = %#x, want %#x", tc.name, flags, tc.wantFlags)
		}
		if tc.base != 0 {
			ref, err := armScanReference([]byte(tc.doc), len(tc.doc))
			if err != nil {
				t.Fatalf("%s: reference: %v", tc.name, err)
			}
			for i := range written {
				if dst[i] != ref[i]+tc.base {
					t.Fatalf("%s: index %d = %d, want %d",
						tc.name, i, dst[i], ref[i]+tc.base)
				}
			}
		}
	}
}

func TestARMScanCleanBlocksStopsBeforeDirtyBlock(t *testing.T) {
	for _, dirty := range []byte{'\\', 0x01} {
		input := make([]byte, 128)
		for i := range input {
			input[i] = ' '
		}
		copy(input, `{"a":1}`)
		input[64] = dirty
		input[65] = '"'
		dst := make([]uint32, 128)
		for i := range dst {
			dst[i] = 0xdeadbeef
		}
		braces := make([]uint64, 4)
		for i := range braces {
			braces[i] = 0xfeedface
		}
		consumed, written, _ := scanCleanBlocks64ARM(
			&input[0],
			&dst[0],
			2,
			0,
			0,
			nil,
			&braces[0],
		)
		if consumed != 1 {
			t.Fatalf("dirty %#x: consumed = %d, want 1", dirty, consumed)
		}
		ref, err := armScanReference(input[:64], 64)
		if err != nil {
			t.Fatalf("dirty %#x: reference: %v", dirty, err)
		}
		want := ref[:len(ref)-2]
		if int(written) != len(want) || !slices.Equal(dst[:written], want) {
			t.Fatalf("dirty %#x: indexes = %v, want %v", dirty, dst[:written], want)
		}
		for i := written; i < uintptr(len(dst)); i++ {
			if dst[i] != 0xdeadbeef {
				t.Fatalf("dirty %#x: wrote failing block index at %d", dirty, i)
			}
		}
		if braces[2] != 0xfeedface || braces[3] != 0xfeedface {
			t.Fatalf("dirty %#x: wrote failing block masks: %v", dirty, braces)
		}
	}
}

func TestARMScanCleanBlocksEscapeCarryAcrossBlocks(t *testing.T) {
	doc := `"` + strings.Repeat("a", 61) + "\\\"b\"" + strings.Repeat(" ", 62)
	if len(doc) != 128 {
		t.Fatalf("test document length = %d, want 128", len(doc))
	}
	buf := []byte(doc)
	dst := make([]uint32, 128)
	braces := make([]uint64, 4)
	consumed, written, nextState := scanCleanBlocks64ARM(
		&buf[0],
		&dst[0],
		2,
		0,
		0,
		nil,
		&braces[0],
	)
	if consumed != 2 {
		t.Fatalf("consumed = %d, want 2", consumed)
	}
	ref, err := armScanReference(buf, len(buf))
	if err != nil {
		t.Fatalf("reference: %v", err)
	}
	want := ref[:len(ref)-2]
	if int(written) != len(want) || !slices.Equal(dst[:written], want) {
		t.Fatalf("indexes = %v, want %v", dst[:written], want)
	}
	if nextState&16 == 0 {
		t.Fatal("escape carry scan missed backslash bit")
	}
}

func TestARMTinyIntegrationWithPaddedScan(t *testing.T) {
	docs := []string{
		`{"a":[1,true,"x"],"b":3.14}`,
		`[1,2,3]`,
		strings.Repeat(`{"a":1},`, 12),
		`{"a":"unclosed`,
		`{"a":"\n"}`,
	}
	for _, doc := range docs {
		n := len(doc)
		buf := make([]byte, n+128)
		copy(buf, doc)
		scratch := make([]uint32, 0, n+16)
		got, saw, err := ScanIndexesWithBackslash(buf, n, scratch)
		want, wantErr := armScanReference([]byte(doc), n)
		if !slices.Equal(got, want) || sjerr.CodeOf(err) != sjerr.CodeOf(wantErr) {
			t.Fatalf("%q: got (%v,%v) want (%v,%v)", doc, got, err, want, wantErr)
		}
		if wantSaw := strings.ContainsRune(doc, '\\'); saw != wantSaw {
			t.Fatalf("%q: sawBackslash=%v want=%v", doc, saw, wantSaw)
		}
	}
}

func TestARMPaddedScanPaths(t *testing.T) {
	inputs := []string{
		`{"a":1}`,
		`[1,2,3]`,
		`{"key":"value","array":[true,false,null,1.5]}`,
		`"root string"`,
		`{"x":"` + strings.Repeat("a", 80) + `"}`,
		`[{"a":1},` + strings.Repeat(" ", 70) + `{"b":2}]`,
	}
	for _, input := range inputs {
		for _, padding := range []int{0, 1, 17, 64, 128} {
			buf := make([]byte, len(input)+padding)
			copy(buf, input)
			scratch := make([]uint32, 0, len(input)*2+512)
			got, _, err := ScanIndexesWithBackslash(buf, len(input), scratch)
			want, wantErr := armScanReference([]byte(input), len(input))
			if !slices.Equal(got, want) || sjerr.CodeOf(err) != sjerr.CodeOf(wantErr) {
				t.Fatalf("input %q padding %d: got (%v,%v) want (%v,%v)",
					input, padding, got, err, want, wantErr)
			}
		}
	}
}
