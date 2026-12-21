package dom

import (
	"errors"
	"math"
	"strconv"
	"strings"
	"testing"

	"github.com/sleepingeight/sj"
	"github.com/sleepingeight/sj/internal/sjerr"
	"github.com/sleepingeight/sj/internal/stage1"
)

func buildDOMForTest(
	t *testing.T,
	input string,
	numberAsString bool,
	maxDepth int,
	tape []uint64,
	nums []uint64,
	strs []byte,
) (Element, error) {
	t.Helper()
	b := []byte(input)
	idx, err := stage1.ScanIndexes(b, len(b), nil)
	if err != nil {
		return Element{}, publicError(err)
	}
	if maxDepth == 0 {
		maxDepth = defaultMaxDepth
	}
	bd := domBuilder{
		b: b, n: len(b), idx: idx, idxLen: len(idx) - 2,
		tape: tape, nums: nums, strs: strs,
		maxDepth: maxDepth, numberAsString: numberAsString,
	}
	if err := bd.buildValue(); err != nil {
		return Element{}, err
	}
	if bd.pos < bd.idxLen {
		return Element{}, errAt(sjerr.CodeTrailingContent, int64(idx[bd.pos]))
	}
	store := &domStore{}
	store.setStorage(bd.tape, bd.nums, bd.strs)
	return Element{doc: store, pos: 0}, nil
}

func buildDOM(t *testing.T, input string) (Element, error) {
	t.Helper()
	return buildDOMForTest(t, input, false, 0, nil, nil, nil)
}

func TestDOMBuilderStage2TapeParity(t *testing.T) {
	const input = `{"x":[-1,18446744073709551615,1.5,null,true,false,"a\u0000b"],"empty":{}}`
	el, err := buildDOM(t, input)
	if err != nil {
		t.Fatalf("build error: %v", err)
	}
	wantTape := []uint64{
		containerStartCell(tagObjectStart, 2, 15),
		tapeCell(tagString, 0),
		containerStartCell(tagArrayStart, 7, 11),
		tapeCell(tagInt, 0),
		tapeCell(tagUint, 1),
		tapeCell(tagFloat, 2),
		tapeCell(tagNull, 0),
		tapeCell(tagTrue, 0),
		tapeCell(tagFalse, 0),
		tapeCell(tagString, 6),
		arrayEndCell(2, true),
		tapeCell(tagString, 14),
		containerStartCell(tagObjectStart, 0, 14),
		objectEndCell(12),
		objectEndCell(0),
	}
	wantNums := []uint64{math.MaxUint64, math.MaxUint64, math.Float64bits(1.5)}
	const wantStrs = "\x01\x00\x00\x00x\x00\x03\x00\x00\x00a\x00b\x00\x05\x00\x00\x00empty\x00"
	if got := fmtTape(el.doc.tape); got != fmtTape(wantTape) {
		t.Fatalf("tape = %s, want %s", got, fmtTape(wantTape))
	}
	if got := fmtTape(el.doc.nums); got != fmtTape(wantNums) {
		t.Fatalf("nums = %s, want %s", got, fmtTape(wantNums))
	}
	if got := string(el.doc.strs); got != wantStrs {
		t.Fatalf("strs = %q, want %q", got, wantStrs)
	}
	if got, next := tinyValueString(t, el.doc, 0); got !=
		`{"x":[-1,18446744073709551615,1.5,null,true,false,"a\x00b"],"empty":{}}` ||
		next != len(el.doc.tape) {
		t.Fatalf("decoded value = %s next=%d, tape len=%d", got, next, len(el.doc.tape))
	}
}

func fmtTape[T ~uint64 | ~uint32](v []T) string {
	parts := make([]string, len(v))
	for i, x := range v {
		parts[i] = strconv.FormatUint(uint64(x), 16)
	}
	return "[" + strings.Join(parts, ",") + "]"
}

func TestDOMBuilderStrings(t *testing.T) {
	longPlain := strings.Repeat("plain", 20)
	longEscaped := strings.Repeat("a", 20) + `\n` + strings.Repeat("b", 100)
	tests := []struct {
		name  string
		input string
		want  string
	}{
		{name: "empty", input: `""`, want: ""},
		{name: "one byte", input: `"a"`, want: "a"},
		{name: "four bytes", input: `"abcd"`, want: "abcd"},
		{name: "eight bytes", input: `"abcdefgh"`, want: "abcdefgh"},
		{name: "twenty-four bytes", input: `"` + strings.Repeat("x", 24) + `"`,
			want: strings.Repeat("x", 24)},
		{name: "twenty-five bytes", input: `"` + strings.Repeat("x", 25) + `"`,
			want: strings.Repeat("x", 25)},
		{name: "sixty-five bytes", input: `"` + strings.Repeat("x", 65) + `"`,
			want: strings.Repeat("x", 65)},
		{name: "escaped short", input: `"a\"b\\c\n\t\r\b\f\u0000\u00e9"`,
			want: "a\"b\\c\n\t\r\b\f\x00é"},
		{name: "escaped surrogate pair", input: `"\ud83d\ude00"`, want: "😀"},
		{name: "long plain", input: `"` + longPlain + `"`, want: longPlain},
		{name: "long escaped", input: `"` + longEscaped + `"`,
			want: strings.Repeat("a", 20) + "\n" + strings.Repeat("b", 100)},
		{name: "unicode", input: `"café 😀"`, want: "café 😀"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			el, err := buildDOM(t, tt.input)
			if err != nil {
				t.Fatalf("build error: %v", err)
			}
			if el.Type() != TypeString {
				t.Fatalf("type = %v, want string", el.Type())
			}
			if got := arenaString(t, el.doc, int(el.payload())); got != tt.want {
				t.Fatalf("string = %q, want %q", got, tt.want)
			}
		})
	}
}

func TestDOMBuilderNumbers(t *testing.T) {
	tests := []struct {
		name    string
		input   string
		wantTag uint8
		wantNum uint64
		asStr   bool
		big     string
	}{
		{name: "zero", input: "0", wantTag: tagInt, wantNum: 0},
		{name: "negative zero", input: "-0", wantTag: tagInt, wantNum: 0},
		{name: "int", input: "42", wantTag: tagInt, wantNum: 42},
		{name: "negative int", input: "-42", wantTag: tagInt, wantNum: ^uint64(41)},
		{name: "max int", input: "9223372036854775807", wantTag: tagInt, wantNum: math.MaxInt64},
		{name: "min int", input: "-9223372036854775808", wantTag: tagInt, wantNum: 1 << 63},
		{name: "uint", input: "18446744073709551615", wantTag: tagUint, wantNum: math.MaxUint64},
		{name: "float", input: "1.5", wantTag: tagFloat, wantNum: math.Float64bits(1.5)},
		{name: "negative float", input: "-0.0", wantTag: tagFloat, wantNum: 1 << 63},
		{name: "exponent", input: "1E+2", wantTag: tagFloat, wantNum: math.Float64bits(100)},
		{name: "bigint string", input: "18446744073709551616", asStr: true,
			wantTag: tagBigInt, big: "18446744073709551616"},
		{name: "negative bigint string", input: "-9223372036854775809", asStr: true,
			wantTag: tagBigInt, big: "-9223372036854775809"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			el, err := buildDOMForTest(t, tt.input, tt.asStr, 0, nil, nil, nil)
			if err != nil {
				t.Fatalf("build error: %v", err)
			}
			if got := el.tag(); got != tt.wantTag {
				t.Fatalf("tag = %d, want %d", got, tt.wantTag)
			}
			if tt.wantTag == tagBigInt {
				if got := arenaString(t, el.doc, int(el.payload())); got != tt.big {
					t.Fatalf("bigint = %q, want %q", got, tt.big)
				}
				return
			}
			if len(el.doc.nums) != 1 || el.doc.nums[0] != tt.wantNum {
				t.Fatalf("nums = %v, want [%#x]", el.doc.nums, tt.wantNum)
			}
		})
	}

	_, err := buildDOM(t, "18446744073709551616")
	checkBuilderError(t, err, sjerr.CodeBigint, 0)
}

func TestDOMBuilderContainersAndDepth(t *testing.T) {
	tests := []struct {
		name  string
		input string
		want  string
	}{
		{name: "nested array", input: `[1,[2,3],{"a":[4]}]`, want: `[1,[2,3],{"a":[4]}]`},
		{name: "flat array", input: `[1,2.5,true,null,"x"]`, want: `[1,2.5,true,null,"x"]`},
		{name: "empty containers", input: `[{},[],{"a":[]}]`, want: `[{},[],{"a":[]}]`},
		{name: "duplicate keys", input: `{"a":1,"a":2}`, want: `{"a":1,"a":2}`},
		{name: "escaped key", input: `{"a\nb":1}`, want: `{"a\nb":1}`},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			el, err := buildDOM(t, tt.input)
			if err != nil {
				t.Fatalf("build error: %v", err)
			}
			got, next := tinyValueString(t, el.doc, 0)
			if got != tt.want || next != len(el.doc.tape) {
				t.Fatalf("value = %s next=%d, want %s", got, next, tt.want)
			}
			checkTapeLinks(t, el.doc, 0)
		})
	}

	el, err := buildDOM(t, `[1,2]`)
	if err != nil {
		t.Fatal(err)
	}
	if el.doc.tape[len(el.doc.tape)-1]&(1<<32) == 0 {
		t.Fatal("flat array end cell is missing flat flag")
	}
	el, err = buildDOM(t, `[[1],2]`)
	if err != nil {
		t.Fatal(err)
	}
	if el.doc.tape[len(el.doc.tape)-1]&(1<<32) != 0 {
		t.Fatal("nested array end cell has flat flag")
	}

	_, err = buildDOMForTest(t, `{"a":{"b":1}}`, false, 1, nil, nil, nil)
	checkBuilderError(t, err, sjerr.CodeDepth, 5)
	if el, err := buildDOMForTest(t, `{"a":{"b":1}}`, false, 2, nil, nil, nil); err != nil ||
		el.Type() != TypeObject {
		t.Fatalf("max depth accepted boundary = (%v, %v)", el.Type(), err)
	}
}

func checkBuilderError(t *testing.T, err error, code sjerr.Code, offset int64) {
	t.Helper()
	if err == nil {
		t.Fatalf("expected error %v at %d, got nil", code, offset)
	}
	if sj.CodeOf(err) != sj.Code(code) {
		t.Fatalf("error %v has code %v, want %v", err, sj.CodeOf(err), sj.Code(code))
	}
	e, ok := errors.AsType[*sj.Error](err)
	if !ok || e.Offset != offset {
		t.Fatalf("error = %#v, want *sj.Error offset %d", e, offset)
	}
}

func TestDOMBuilderErrors(t *testing.T) {
	tests := []struct {
		name   string
		input  string
		code   sjerr.Code
		offset int64
	}{
		{name: "array trailing comma", input: `[1,]`, code: sjerr.CodeTape, offset: 3},
		{name: "object trailing comma", input: `{"a":1,}`, code: sjerr.CodeTape, offset: 7},
		{name: "array missing comma", input: `[1 2]`, code: sjerr.CodeTape, offset: 3},
		{name: "mismatched closer", input: `[1}`, code: sjerr.CodeTape, offset: 2},
		{name: "object missing colon", input: `{"x" 1}`, code: sjerr.CodeTape, offset: 5},
		{name: "invalid escape", input: `{"x":"\q"}`, code: sjerr.CodeString, offset: 6},
		{name: "lone surrogate", input: `"\uD800"`, code: sjerr.CodeString, offset: 7},
		{name: "incomplete array", input: `[1`, code: sjerr.CodeIncompleteArrayOrObject, offset: 2},
		{
			name:   "incomplete object",
			input:  `{"a":`,
			code:   sjerr.CodeIncompleteArrayOrObject,
			offset: 5,
		},
		{name: "bad true atom", input: `tru`, code: sjerr.CodeTAtom, offset: 0},
		{name: "true atom suffix", input: `truex`, code: sjerr.CodeTAtom, offset: 0},
		{name: "true atom underscore", input: `true_`, code: sjerr.CodeTAtom, offset: 0},
		{name: "array true atom underscore", input: `[true_]`, code: sjerr.CodeTAtom, offset: 1},
		{name: "object true atom underscore", input: `{"a":true_}`,
			code: sjerr.CodeTAtom, offset: 5},
		{name: "true atom bang", input: `true!`, code: sjerr.CodeTAtom, offset: 0},
		{name: "true atom quote", input: `true"x"`, code: sjerr.CodeTAtom, offset: 0},
		{name: "bad false atom", input: `fals`, code: sjerr.CodeFAtom, offset: 0},
		{name: "false atom underscore", input: `false_`, code: sjerr.CodeFAtom, offset: 0},
		{name: "bad null atom", input: `nulx`, code: sjerr.CodeNAtom, offset: 0},
		{name: "null atom underscore", input: `null_`, code: sjerr.CodeNAtom, offset: 0},
		{name: "bad number", input: `1e+`, code: sjerr.CodeNumber, offset: 0},
		{name: "bad number suffix", input: `1a`, code: sjerr.CodeNumber, offset: 0},
		{name: "closing bracket", input: `]`, code: sjerr.CodeTape, offset: 0},
		{name: "colon scalar", input: `:`, code: sjerr.CodeTape, offset: 0},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			_, err := buildDOM(t, tt.input)
			checkBuilderError(t, err, tt.code, tt.offset)
		})
	}

	_, err := buildDOM(t, `{} []`)
	checkBuilderError(t, err, sjerr.CodeTrailingContent, 3)

	// Raw controls and unclosed strings are rejected by stage 1 before the
	// builder runs.
	_, err = buildDOM(t, "\"a\x01\"")
	checkBuilderError(t, err, sjerr.CodeUnescapedChars, 2)
	_, err = buildDOM(t, `"abc`)
	checkBuilderError(t, err, sjerr.CodeUnclosedString, 4)
}

var _builderSink domBuilder

func TestDOMBuilderPreallocatedAllocations(t *testing.T) {
	input := []byte(`{"a":[1,2.5,true,null,"text"],"b":{"c":false}}`)
	idx, err := stage1.ScanIndexes(input, len(input), nil)
	if err != nil {
		t.Fatal(err)
	}
	idxLen := len(idx) - 2
	tape := make([]uint64, 0, 64)
	nums := make([]uint64, 0, 16)
	strs := make([]byte, 0, 128)
	var bd domBuilder
	allocs := testing.AllocsPerRun(100, func() {
		bd = domBuilder{
			b: input, n: len(input), idx: idx, idxLen: idxLen,
			tape: tape[:0], nums: nums[:0], strs: strs[:0],
			maxDepth: defaultMaxDepth,
		}
		if err := bd.buildValue(); err != nil {
			t.Fatalf("build error: %v", err)
		}
		_builderSink = bd
	})
	if allocs != 0 {
		t.Fatalf("domBuilder allocations = %.2f, want 0", allocs)
	}

	badInput := []byte(`[1,]`)
	badIdx, err := stage1.ScanIndexes(badInput, len(badInput), nil)
	if err != nil {
		t.Fatal(err)
	}
	badIdxLen := len(badIdx) - 2
	var badErr error
	errorAllocs := testing.AllocsPerRun(100, func() {
		bd = domBuilder{
			b: badInput, n: len(badInput), idx: badIdx, idxLen: badIdxLen,
			tape: tape[:0], nums: nums[:0], strs: strs[:0],
			maxDepth: defaultMaxDepth,
		}
		badErr = bd.buildValue()
	})
	if errorAllocs != 0 {
		t.Fatalf("domBuilder error allocations = %.2f, want 0", errorAllocs)
	}
	if sj.CodeOf(badErr) != sj.CodeTape {
		t.Fatalf("bad build error = %v, want CodeTape", badErr)
	}
}

func TestDOMBuilderEmptyStringsAllocation(t *testing.T) {
	input := []byte("[" + strings.Repeat(`"",`, 9) + `""]`)
	idx, err := stage1.ScanIndexes(input, len(input), nil)
	if err != nil {
		t.Fatal(err)
	}
	idxLen := len(idx) - 2
	// Worst-case arena size for short strings is 5 bytes each.
	strsCap := 5*(len(input)/3) + 8
	tape := make([]uint64, 0, 2*len(input)+4)
	nums := make([]uint64, 0, len(input))
	strs := make([]byte, 0, strsCap)
	var bd domBuilder
	allocs := testing.AllocsPerRun(100, func() {
		bd = domBuilder{
			b: input, n: len(input), idx: idx, idxLen: idxLen,
			tape: tape[:0], nums: nums[:0], strs: strs[:0],
			maxDepth: defaultMaxDepth,
		}
		if err := bd.buildValue(); err != nil {
			t.Fatalf("build error: %v", err)
		}
		_builderSink = bd
	})
	if allocs != 0 {
		t.Fatalf("empty-string allocations = %.2f, want 0", allocs)
	}
	if len(bd.strs) == 0 || len(bd.strs) > strsCap {
		t.Fatalf("arena length = %d, capacity %d", len(bd.strs), strsCap)
	}
}

func TestDOMBuilderBaseOffset(t *testing.T) {
	chunk := []byte("    [1]")
	idx, err := stage1.ScanIndexes(chunk, len(chunk), nil)
	if err != nil {
		t.Fatal(err)
	}
	doc := chunk[4:]
	bd := domBuilder{
		b: doc, n: len(doc), idx: idx, idxLen: len(idx) - 2, base: 4,
		maxDepth: defaultMaxDepth,
	}
	if err := bd.buildValue(); err != nil {
		t.Fatalf("base-offset build error: %v", err)
	}
	store := &domStore{}
	store.setStorage(bd.tape, bd.nums, bd.strs)
	el := Element{doc: store, pos: 0}
	if got, next := tinyValueString(t, store, el.pos); got != "[1]" || next != len(store.tape) {
		t.Fatalf("base-offset value = %s next=%d", got, next)
	}
}

func TestDOMBuilderFailureStateAndReuse(t *testing.T) {
	bad := []byte(`[1,]`)
	badIdx, err := stage1.ScanIndexes(bad, len(bad), nil)
	if err != nil {
		t.Fatal(err)
	}
	tape := make([]uint64, 0, 16)
	nums := make([]uint64, 0, 8)
	strs := make([]byte, 0, 32)
	bd := domBuilder{
		b: bad, n: len(bad), idx: badIdx, idxLen: len(badIdx) - 2,
		tape: tape, nums: nums, strs: strs, maxDepth: defaultMaxDepth,
	}
	if err := bd.buildValue(); err == nil {
		t.Fatal("malformed build succeeded")
	}
	if len(bd.tape) == 0 || bd.depth == 0 {
		t.Fatalf("failed build state = tape len %d depth %d, want partial state",
			len(bd.tape), bd.depth)
	}
	good := []byte(`[2]`)
	goodIdx, err := stage1.ScanIndexes(good, len(good), nil)
	if err != nil {
		t.Fatal(err)
	}
	bd = domBuilder{
		b: good, n: len(good), idx: goodIdx, idxLen: len(goodIdx) - 2,
		tape: tape[:0], nums: nums[:0], strs: strs[:0], maxDepth: defaultMaxDepth,
	}
	if err := bd.buildValue(); err != nil {
		t.Fatalf("reused build error: %v", err)
	}
	store := &domStore{}
	store.setStorage(bd.tape, bd.nums, bd.strs)
	if got, _ := tinyValueString(t, store, 0); got != "[2]" {
		t.Fatalf("reused build = %s, want [2]", got)
	}
}
