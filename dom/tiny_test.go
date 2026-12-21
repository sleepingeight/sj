package dom

import (
	"encoding/binary"
	"errors"
	"fmt"
	"math"
	"strconv"
	"strings"
	"testing"

	"github.com/sleepingeight/sj"
)

func arenaString(t *testing.T, doc *domStore, off int) string {
	t.Helper()
	if off < 0 || off+4 > len(doc.strs) {
		t.Fatalf("arena offset %d out of range for %d bytes", off, len(doc.strs))
	}
	n := int(binary.LittleEndian.Uint32(doc.strs[off:]))
	if off+4+n > len(doc.strs) || doc.strs[off+4+n] != 0 {
		t.Fatalf("arena string at %d has invalid length %d", off, n)
	}
	return string(doc.strs[off+4 : off+4+n])
}

func checkTapeLinks(t *testing.T, doc *domStore, pos int) int {
	t.Helper()
	if pos < 0 || pos >= len(doc.tape) {
		t.Fatalf("tape position %d out of range %d", pos, len(doc.tape))
	}
	cell := doc.tape[pos]
	tag := uint8(cell >> tapeTagShift)
	switch tag {
	case tagArrayStart, tagObjectStart:
		next := int(cell & 0xffffffff)
		count := int((cell >> 32) & tapeCountMax)
		if next <= pos+1 || next > len(doc.tape) {
			t.Fatalf("container at %d has invalid next %d", pos, next)
		}
		endTag := uint8(tagObjectEnd)
		if tag == tagArrayStart {
			endTag = tagArrayEnd
		}
		endCell := doc.tape[next-1]
		if uint8(endCell>>tapeTagShift) != endTag {
			t.Fatalf("container at %d ends at tag %d, want %d", pos,
				uint8(endCell>>tapeTagShift), endTag)
		}
		if int(endCell&0xffffffff) != pos {
			t.Fatalf("end at %d links to %d, want %d", next-1, int(endCell&0xffffffff), pos)
		}
		children := 0
		scan := pos + 1
		for scan < next-1 {
			if tag == tagObjectStart {
				keyCell := doc.tape[scan]
				if uint8(keyCell>>tapeTagShift) != tagString {
					t.Fatalf("object key at %d is not string", scan)
				}
				scan++
			}
			scan = checkTapeLinks(t, doc, scan)
			children++
		}
		if scan != next-1 {
			t.Fatalf("container at %d child scan ended at %d, want %d", pos, scan, next-1)
		}
		if count != children {
			t.Fatalf("container at %d count=%d want %d", pos, count, children)
		}
		return next
	default:
		return pos + 1
	}
}

func tinyValueString(t *testing.T, doc *domStore, pos int) (string, int) {
	t.Helper()
	cell := doc.tape[pos]
	tag := uint8(cell >> tapeTagShift)
	payload := cell & tapePayloadMask
	switch tag {
	case tagNull:
		return "null", pos + 1
	case tagTrue:
		return "true", pos + 1
	case tagFalse:
		return "false", pos + 1
	case tagInt:
		if payload >= uint64(len(doc.nums)) {
			t.Fatalf("number payload %d out of range %d", payload, len(doc.nums))
		}
		return strconv.FormatInt(int64(doc.nums[payload]), 10), pos + 1
	case tagUint:
		if payload >= uint64(len(doc.nums)) {
			t.Fatalf("number payload %d out of range %d", payload, len(doc.nums))
		}
		return strconv.FormatUint(doc.nums[payload], 10), pos + 1
	case tagFloat:
		if payload >= uint64(len(doc.nums)) {
			t.Fatalf("number payload %d out of range %d", payload, len(doc.nums))
		}
		f := math.Float64frombits(doc.nums[payload])
		return strconv.FormatFloat(f, 'g', -1, 64), pos + 1
	case tagString:
		return strconv.Quote(arenaString(t, doc, int(payload))), pos + 1
	case tagBigInt:
		return "big(" + arenaString(t, doc, int(payload)) + ")", pos + 1
	case tagArrayStart:
		next := int(cell & 0xffffffff)
		var parts []string
		scan := pos + 1
		for scan < next-1 {
			var s string
			s, scan = tinyValueString(t, doc, scan)
			parts = append(parts, s)
		}
		return "[" + strings.Join(parts, ",") + "]", next
	case tagObjectStart:
		next := int(cell & 0xffffffff)
		var parts []string
		scan := pos + 1
		for scan < next-1 {
			keyOff := int(doc.tape[scan] & tapePayloadMask)
			key := arenaString(t, doc, keyOff)
			scan++
			var val string
			val, scan = tinyValueString(t, doc, scan)
			parts = append(parts, strconv.Quote(key)+":"+val)
		}
		return "{" + strings.Join(parts, ",") + "}", next
	default:
		t.Fatalf("unknown tag %d at %d", tag, pos)
		return "", pos
	}
}

func parseTinyForTest(t *testing.T, p *Parser, input string) (Element, error) {
	t.Helper()
	el, ok, err := p.tryParseTinyDOM([]byte(input), len(input))
	if !ok {
		t.Fatalf("tryParseTinyDOM(%q) fell back", input)
	}
	return el, err
}

func TestTryParseEmptyContainerLayout(t *testing.T) {
	tests := []struct {
		name      string
		input     string
		wantIndex []uint32
		wantTape  []uint64
		wantTyp   Type
	}{
		{
			name:      "object",
			input:     "{}",
			wantIndex: []uint32{0, 1, 2, 2},
			wantTape:  []uint64{containerStartCell(tagObjectStart, 0, 2), objectEndCell(0)},
			wantTyp:   TypeObject,
		},
		{
			name:      "array",
			input:     "[]",
			wantIndex: []uint32{0, 1, 2, 2},
			wantTape:  []uint64{containerStartCell(tagArrayStart, 0, 2), arrayEndCell(0, true)},
			wantTyp:   TypeArray,
		},
		{
			name:      "array with surrounding whitespace",
			input:     "  [] \n",
			wantIndex: []uint32{2, 3, 6, 6},
			wantTape:  []uint64{containerStartCell(tagArrayStart, 0, 2), arrayEndCell(0, true)},
			wantTyp:   TypeArray,
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			var p Parser
			el, ok := p.tryParseEmptyContainer([]byte(tt.input), len(tt.input))
			if !ok {
				t.Fatal("tryParseEmptyContainer fell back")
			}
			if el.Type() != tt.wantTyp || el.pos != 0 {
				t.Fatalf("element = type %v pos %d", el.Type(), el.pos)
			}
			if fmt.Sprint(p.indexes) != fmt.Sprint(tt.wantIndex) {
				t.Fatalf("indexes = %v, want %v", p.indexes, tt.wantIndex)
			}
			if fmt.Sprint(p.doc.tape) != fmt.Sprint(tt.wantTape) {
				t.Fatalf("tape = %#v, want %#v", p.doc.tape, tt.wantTape)
			}
			if len(p.doc.nums) != 0 || len(p.doc.strs) != 0 {
				t.Fatalf("empty container left payloads: nums=%v strs=%q", p.doc.nums, p.doc.strs)
			}
		})
	}
	for _, input := range []string{"", " ", "[ ]", "{ }", "[", "{", "[]x", "{}{}", "'x'"} {
		t.Run("fallback "+strconv.Quote(input), func(t *testing.T) {
			var p Parser
			if _, ok := p.tryParseEmptyContainer([]byte(input), len(input)); ok {
				t.Fatalf("tryParseEmptyContainer(%q) did not fall back", input)
			}
		})
	}
}

func TestTryParsePlainRootStringLayout(t *testing.T) {
	tests := []struct {
		name      string
		input     string
		wantBody  string
		wantIndex []uint32
	}{
		{name: "short", input: `"abc"`, wantBody: "abc", wantIndex: []uint32{0, 4, 5, 5}},
		{name: "empty", input: `""`, wantBody: "", wantIndex: []uint32{0, 1, 2, 2}},
		{name: "trailing whitespace", input: "\"a b\" \n", wantBody: "a b",
			wantIndex: []uint32{0, 4, 7, 7}},
		{
			name:      "long plain string",
			input:     `"0123456789abcdef"`,
			wantBody:  "0123456789abcdef",
			wantIndex: []uint32{0, 17, 18, 18},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			var p Parser
			el, ok := p.tryParsePlainRootString([]byte(tt.input), len(tt.input))
			if !ok {
				t.Fatal("tryParsePlainRootString fell back")
			}
			if el.Type() != TypeString {
				t.Fatalf("type = %v, want string", el.Type())
			}
			if got := arenaString(t, &p.doc, int(el.payload())); got != tt.wantBody {
				t.Fatalf("body = %q, want %q", got, tt.wantBody)
			}
			if fmt.Sprint(p.indexes) != fmt.Sprint(tt.wantIndex) {
				t.Fatalf("indexes = %v, want %v", p.indexes, tt.wantIndex)
			}
			if len(p.doc.tape) != 1 || p.doc.tape[0] != tapeCell(tagString, 0) {
				t.Fatalf("tape = %v", p.doc.tape)
			}
		})
	}
	for _, input := range []string{"", " \"x\"", `"a\n"`, `"é"`, "\"a\x01\"", `"unclosed`, `"a"x`} {
		t.Run("fallback "+strconv.Quote(input), func(t *testing.T) {
			var p Parser
			if _, ok := p.tryParsePlainRootString([]byte(input), len(input)); ok {
				t.Fatalf("tryParsePlainRootString(%q) did not fall back", input)
			}
		})
	}
}

func TestTryParseLoneScalarTable(t *testing.T) {
	tests := []struct {
		name       string
		input      string
		asString   bool
		wantOK     bool
		wantTyp    Type
		wantTape   []uint64
		wantNum    uint64
		wantStrs   string
		wantErr    sj.Code
		wantOffset int64
	}{
		{name: "null", input: "null", wantOK: true, wantTyp: TypeNull,
			wantTape: []uint64{tapeCell(tagNull, 0)}},
		{name: "true with whitespace", input: "  true \n", wantOK: true, wantTyp: TypeBool,
			wantTape: []uint64{tapeCell(tagTrue, 0)}},
		{name: "false", input: "false", wantOK: true, wantTyp: TypeBool,
			wantTape: []uint64{tapeCell(tagFalse, 0)}},
		{name: "zero", input: "0", wantOK: true, wantTyp: TypeNumber,
			wantTape: []uint64{tapeCell(tagInt, 0)}, wantNum: 0},
		{name: "negative", input: "\t-42\r\n", wantOK: true, wantTyp: TypeNumber,
			wantTape: []uint64{tapeCell(tagInt, 0)}, wantNum: ^uint64(41)},
		{name: "max int64", input: "9223372036854775807", wantOK: true, wantTyp: TypeNumber,
			wantTape: []uint64{tapeCell(tagInt, 0)}, wantNum: math.MaxInt64},
		{name: "min int64", input: "-9223372036854775808", wantOK: true, wantTyp: TypeNumber,
			wantTape: []uint64{tapeCell(tagInt, 0)}, wantNum: uint64(1) << 63},
		{name: "uint64", input: "18446744073709551615", wantOK: true, wantTyp: TypeNumber,
			wantTape: []uint64{tapeCell(tagUint, 0)}, wantNum: math.MaxUint64},
		{name: "float", input: "1.5", wantOK: true, wantTyp: TypeNumber,
			wantTape: []uint64{tapeCell(tagFloat, 0)}, wantNum: math.Float64bits(1.5)},
		{name: "bigint string", input: "18446744073709551616", asString: true,
			wantOK: true, wantTyp: TypeBigInt,
			wantTape: []uint64{tapeCell(tagBigInt, 0)}, wantStrs: "18446744073709551616"},
		{name: "bigint error", input: "18446744073709551616",
			wantOK: true, wantErr: sj.CodeBigint, wantOffset: 0},
		{name: "truncated true", input: "tru",
			wantOK: true, wantErr: sj.CodeTAtom, wantOffset: 0},
		{name: "true suffix", input: "truex",
			wantOK: true, wantErr: sj.CodeTAtom, wantOffset: 0},
		{name: "bad false", input: "fals",
			wantOK: true, wantErr: sj.CodeFAtom, wantOffset: 0},
		{name: "bad null", input: "nulx",
			wantOK: true, wantErr: sj.CodeNAtom, wantOffset: 0},
		{name: "leading zero", input: " 01",
			wantOK: true, wantErr: sj.CodeNumber, wantOffset: 1},
		{name: "bad exponent", input: "1e+",
			wantOK: true, wantErr: sj.CodeNumber, wantOffset: 0},
		{name: "number suffix", input: "123abc", wantOK: true,
			wantErr: sj.CodeNumber, wantOffset: 0},
		{name: "overflow float trailing comma", input: "1e999,", wantOK: false},
		{name: "bigint trailing comma", input: "18446744073709551616,", wantOK: false},
		{name: "not lone scalar", input: "123{}", wantOK: false},
		{name: "two scalars", input: "123 456", wantOK: false},
		{name: "leading whitespace quote", input: ` "x"`, wantOK: false},
		{name: "non-ascii suffix", input: "trueé", wantOK: false},
		{name: "underscore suffix", input: "true_", wantOK: true,
			wantErr: sj.CodeTAtom, wantOffset: 0},
		{name: "quote suffix", input: `true"x"`, wantOK: true,
			wantErr: sj.CodeTAtom, wantOffset: 0},
		{name: "high byte number", input: "1\xff", wantOK: false},
		{name: "max scalar length", input: strings.Repeat(" ", 60) + "1234", wantOK: true,
			wantTyp: TypeNumber, wantTape: []uint64{tapeCell(tagInt, 0)}, wantNum: 1234},
		{name: "over scalar length", input: strings.Repeat(" ", 60) + "12345", wantOK: false},
		{name: "negative bigint string", input: "-9223372036854775809", asString: true,
			wantOK: true, wantTyp: TypeBigInt,
			wantTape: []uint64{tapeCell(tagBigInt, 0)}, wantStrs: "-9223372036854775809"},
		{name: "spaced bigint string", input: " 18446744073709551616\n", asString: true,
			wantOK: true, wantTyp: TypeBigInt,
			wantTape: []uint64{tapeCell(tagBigInt, 0)}, wantStrs: "18446744073709551616"},
		{name: "minus", input: "-", wantOK: true, wantErr: sj.CodeNumber, wantOffset: 0},
		{
			name:       "dot without fraction",
			input:      "1.",
			wantOK:     true,
			wantErr:    sj.CodeNumber,
			wantOffset: 0,
		},
		{name: "two dots", input: "1.2.3", wantOK: true, wantErr: sj.CodeNumber, wantOffset: 0},
		{name: "double minus", input: "--1", wantOK: true, wantErr: sj.CodeNumber, wantOffset: 0},
		{
			name:       "overflow float",
			input:      "1e999",
			wantOK:     true,
			wantErr:    sj.CodeNumber,
			wantOffset: 0,
		},
		{
			name:       "negative overflow float",
			input:      "-1e999",
			wantOK:     true,
			wantErr:    sj.CodeNumber,
			wantOffset: 0,
		},
		{name: "spaced atom error", input: "  tru", wantOK: true,
			wantErr: sj.CodeTAtom, wantOffset: 2},
		{name: "empty", input: "   ", wantOK: false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			var p Parser
			p.numberAsString = tt.asString
			el, ok, err := p.tryParseLoneScalar([]byte(tt.input), len(tt.input))
			if ok != tt.wantOK {
				t.Fatalf("ok = %v, want %v", ok, tt.wantOK)
			}
			if !ok {
				return
			}
			wantIndex := []uint32{
				uint32(len(tt.input) - len(strings.TrimLeft(tt.input, " \t\r\n"))),
				uint32(len(tt.input)),
				uint32(len(tt.input)),
			}
			if fmt.Sprint(p.indexes) != fmt.Sprint(wantIndex) {
				t.Fatalf("indexes = %v, want %v", p.indexes, wantIndex)
			}
			if tt.wantErr != sj.CodeOK {
				if err == nil || sj.CodeOf(err) != tt.wantErr {
					t.Fatalf("error = %v, want %v", err, tt.wantErr)
				}
				got, ok := errors.AsType[*sj.Error](err)
				if !ok || got.Offset != tt.wantOffset {
					t.Fatalf("error = %#v, want offset %d", got, tt.wantOffset)
				}
				return
			}
			if err != nil {
				t.Fatalf("unexpected error: %v", err)
			}
			if el.Type() != tt.wantTyp {
				t.Fatalf("type = %v, want %v", el.Type(), tt.wantTyp)
			}
			if fmt.Sprint(p.doc.tape) != fmt.Sprint(tt.wantTape) {
				t.Fatalf("tape = %#v, want %#v", p.doc.tape, tt.wantTape)
			}
			if tt.wantTyp == TypeNumber && (len(p.doc.nums) != 1 || p.doc.nums[0] != tt.wantNum) {
				t.Fatalf("nums = %v, want [%#x]", p.doc.nums, tt.wantNum)
			}
			if tt.wantStrs != "" {
				if got := arenaString(t, &p.doc, int(el.payload())); got != tt.wantStrs {
					t.Fatalf("bigint = %q, want %q", got, tt.wantStrs)
				}
			}
		})
	}
}

func TestTryParseTinyDOMShapes(t *testing.T) {
	tests := []struct {
		name  string
		input string
		want  string
	}{
		{name: "root string", input: `"hello"`, want: `"hello"`},
		{name: "escaped root string", input: `"a\nb\u00e9"`, want: `"a\nbé"`},
		{name: "flat array", input: `[true,false,null,1,-2,"x"]`,
			want: `[true,false,null,1,-2,"x"]`},
		{name: "escaped newline string", input: `["\n","xy"]`,
			want: `["\n","xy"]`},
		{name: "nested containers", input: `[[1,2],{"a":[3,4]}]`,
			want: `[[1,2],{"a":[3,4]}]`},
		{name: "flat object fast path", input: `{"a":1,"b":"two","c":true,"d":null}`,
			want: `{"a":1,"b":"two","c":true,"d":null}`},
		{name: "spaced object", input: " { \"a\" : { \"b\" : [ true , false ] } } ",
			want: `{"a":{"b":[true,false]}}`},
		{name: "empty containers", input: `[{},[]]`, want: `[{},[]]`},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			var p Parser
			el, err := parseTinyForTest(t, &p, tt.input)
			if err != nil {
				t.Fatalf("tryParseTinyDOM error = %v", err)
			}
			got, next := tinyValueString(t, &p.doc, 0)
			if got != tt.want {
				t.Fatalf("value = %s, want %s", got, tt.want)
			}
			if next != len(p.doc.tape) {
				t.Fatalf("next = %d, tape len %d", next, len(p.doc.tape))
			}
			checkTapeLinks(t, &p.doc, 0)
			if len(p.indexes) < 2 || p.indexes[len(p.indexes)-1] != uint32(len(tt.input)) ||
				p.indexes[len(p.indexes)-2] != uint32(len(tt.input)) {
				t.Fatalf("indexes = %v, want trailing sentinels", p.indexes)
			}
			if el.pos != 0 {
				t.Fatalf("root pos = %d, want 0", el.pos)
			}
		})
	}

	var p Parser
	_, err := parseTinyForTest(t, &p, `[1,2]`)
	if err != nil {
		t.Fatal(err)
	}
	endCell := p.doc.tape[len(p.doc.tape)-1]
	if endCell&(1<<32) == 0 {
		t.Fatal("flat array end cell is missing flat flag")
	}
	_, err = parseTinyForTest(t, &p, `[[1],2]`)
	if err != nil {
		t.Fatal(err)
	}
	endCell = p.doc.tape[len(p.doc.tape)-1]
	if endCell&(1<<32) != 0 {
		t.Fatal("nested array end cell has flat flag")
	}
}

func TestTryParseTinyDOMIncompleteAndFallback(t *testing.T) {
	for _, tt := range []struct {
		name   string
		input  string
		offset int64
	}{
		{name: "object missing value", input: `{"a":`, offset: 5},
		{name: "array unclosed", input: `[1,2`, offset: 4},
		{name: "array trailing comma", input: `[1,`, offset: 3},
		{name: "nested array unclosed", input: `[[]`, offset: 3},
	} {
		t.Run(tt.name, func(t *testing.T) {
			var p Parser
			el, ok, err := p.tryParseTinyDOM([]byte(tt.input), len(tt.input))
			if !ok || err == nil {
				t.Fatalf("tryParseTinyDOM = (%v, %v, %v), want handled error", el, ok, err)
			}
			if sj.CodeOf(err) != sj.CodeIncompleteArrayOrObject {
				t.Fatalf("error = %v, want incomplete array or object", err)
			}
			e, as := errors.AsType[*sj.Error](err)
			if !as || e.Offset != tt.offset {
				t.Fatalf("error = %#v, want offset %d", e, tt.offset)
			}
		})
	}

	for _, input := range []string{
		`[1.5]`, `18446744073709551616`, `"é"`, `{"a":[1,]}`,
		`{"a":1,"b":}`, `{"a":}`, `true`,
	} {
		t.Run("fallback "+strconv.Quote(input), func(t *testing.T) {
			var p Parser
			if _, ok, _ := p.tryParseTinyDOM([]byte(input), len(input)); ok {
				t.Fatalf("tryParseTinyDOM(%q) did not fall back", input)
			}
		})
	}

	var p Parser
	p.maxDepth = 2
	if el, err := parseTinyForTest(t, &p, `[[1]]`); err != nil || el.Type() != TypeArray {
		t.Fatalf("tryParseTinyDOM at max depth = (%v, %v)", el, err)
	}
	if _, ok, _ := p.tryParseTinyDOM([]byte(`[[[1]]]`), 7); ok {
		t.Fatal("tryParseTinyDOM accepted input beyond max depth")
	}
}

var _tinyElementSink Element

func TestTryParseTinyDOMReusesStorageAllocations(t *testing.T) {
	input := []byte(`{"a":1,"b":[true,false,null]}`)
	var p Parser
	if _, err := parseTinyForTest(t, &p, string(input)); err != nil {
		t.Fatal(err)
	}
	allocs := testing.AllocsPerRun(100, func() {
		el, ok, err := p.tryParseTinyDOM(input, len(input))
		if !ok || err != nil {
			t.Fatalf("reused tiny parse = (%v, %v, %v)", el, ok, err)
		}
		_tinyElementSink = el
	})
	if allocs != 0 {
		t.Fatalf("tryParseTinyDOM allocations = %.2f, want 0", allocs)
	}
}

func TestTryParseLoneScalarReusesStorageAllocations(t *testing.T) {
	input := []byte("  -123.5e2  ")
	var p Parser
	if _, ok, err := p.tryParseLoneScalar(input, len(input)); !ok || err != nil {
		t.Fatalf("warm scalar parse = (%v, %v)", ok, err)
	}
	allocs := testing.AllocsPerRun(100, func() {
		el, ok, err := p.tryParseLoneScalar(input, len(input))
		if !ok || err != nil {
			t.Fatalf("reused scalar parse = (%v, %v, %v)", el, ok, err)
		}
		_tinyElementSink = el
	})
	if allocs != 0 {
		t.Fatalf("tryParseLoneScalar allocations = %.2f, want 0", allocs)
	}
}

func newTinyParserForInput(input []byte) tinyParser {
	return tinyParser{
		b:        input,
		n:        len(input),
		tape:     make([]uint64, 0, 2*len(input)+4),
		nums:     make([]uint64, 0, len(input)),
		strs:     make([]byte, 0, 2*len(input)+16),
		maxDepth: defaultMaxDepth,
	}
}

func TestTryParseTinyDOMExactLayouts(t *testing.T) {
	t.Run("regular array", func(t *testing.T) {
		input := `[true,"x"]`
		var p Parser
		if _, err := parseTinyForTest(t, &p, input); err != nil {
			t.Fatal(err)
		}
		wantIndexes := []uint32{0, 1, 5, 6, 8, 9, 10, 10}
		if fmt.Sprint(p.indexes) != fmt.Sprint(wantIndexes) {
			t.Fatalf("indexes = %v, want %v", p.indexes, wantIndexes)
		}
		wantTape := []uint64{
			containerStartCell(tagArrayStart, 2, 4),
			tapeCell(tagTrue, 0),
			tapeCell(tagString, 0),
			arrayEndCell(0, true),
		}
		if fmt.Sprint(p.doc.tape) != fmt.Sprint(wantTape) {
			t.Fatalf("tape = %#v, want %#v", p.doc.tape, wantTape)
		}
		if len(p.doc.nums) != 0 {
			t.Fatalf("nums = %v, want empty", p.doc.nums)
		}
		if got := string(p.doc.strs); got != "\x01\x00\x00\x00x\x00" {
			t.Fatalf("strs = %q", got)
		}
	})

	t.Run("flat object fast path", func(t *testing.T) {
		input := `{"a":1}`
		var p Parser
		if _, err := parseTinyForTest(t, &p, input); err != nil {
			t.Fatal(err)
		}
		wantIndexes := []uint32{0, 1, 3, 4, 5, 6, 7, 7}
		if fmt.Sprint(p.indexes) != fmt.Sprint(wantIndexes) {
			t.Fatalf("indexes = %v, want %v", p.indexes, wantIndexes)
		}
		wantTape := []uint64{
			containerStartCell(tagObjectStart, 1, 4),
			tapeCell(tagString, 0),
			tapeCell(tagInt, 0),
			objectEndCell(0),
		}
		if fmt.Sprint(p.doc.tape) != fmt.Sprint(wantTape) {
			t.Fatalf("tape = %#v, want %#v", p.doc.tape, wantTape)
		}
		if len(p.doc.nums) != 1 || p.doc.nums[0] != 1 {
			t.Fatalf("nums = %v, want [1]", p.doc.nums)
		}
		if got := string(p.doc.strs); got != "\x01\x00\x00\x00a\x00" {
			t.Fatalf("strs = %q", got)
		}
	})

	t.Run("fast matches regular", func(t *testing.T) {
		input := []byte(`{"a":1,"b":"two","c":true,"d":null,"e":"longer string"}`)
		fast := newTinyParserForInput(input)
		if parsed, incomplete := fast.tryParseFlatObjectFast(); !parsed || incomplete {
			t.Fatalf("tryParseFlatObjectFast = (%v, %v)", parsed, incomplete)
		}
		regular := newTinyParserForInput(input)
		if !regular.parseDocument() {
			t.Fatal("regular tiny parse failed")
		}
		if fmt.Sprint(fast.idx) != fmt.Sprint(regular.idx) ||
			fmt.Sprint(fast.tape) != fmt.Sprint(regular.tape) ||
			fmt.Sprint(fast.nums) != fmt.Sprint(regular.nums) ||
			string(fast.strs) != string(regular.strs) {
			t.Fatal("flat object fast path output differs from regular tiny parser")
		}
	})
}

func TestFailedTinyParseInvalidatesPreviousDocument(t *testing.T) {
	var p Parser
	if _, err := parseTinyForTest(t, &p, `[1,2,3]`); err != nil {
		t.Fatal(err)
	}
	if len(p.doc.tape) == 0 || len(p.doc.nums) == 0 {
		t.Fatal("warm document was not stored")
	}
	if _, ok, err := p.tryParseTinyDOM([]byte(`[9,`), 3); !ok || err == nil {
		t.Fatalf("incomplete parse = (%v, %v), want handled error", ok, err)
	}
	if len(p.doc.tape) != 0 || len(p.doc.nums) != 0 || len(p.doc.strs) != 0 {
		t.Fatalf("failed parse left document behind: tape=%v nums=%v strs=%q",
			p.doc.tape, p.doc.nums, p.doc.strs)
	}
	if p.doc.tapePtr != nil || p.doc.numsPtr != nil {
		t.Fatal("failed parse left cached pointers")
	}
	el, err := parseTinyForTest(t, &p, `[4]`)
	if err != nil {
		t.Fatalf("parse after failure: %v", err)
	}
	got, _ := tinyValueString(t, &p.doc, el.pos)
	if got != `[4]` {
		t.Fatalf("parse after failure = %s", got)
	}

	var q Parser
	if _, ok, err := q.tryParseLoneScalar([]byte("true"), 4); !ok || err != nil {
		t.Fatalf("warm scalar = (%v, %v)", ok, err)
	}
	if _, ok, err := q.tryParseLoneScalar([]byte("tru"), 3); !ok || err == nil {
		t.Fatalf("scalar error = (%v, %v), want handled error", ok, err)
	}
	if len(q.doc.tape) != 0 {
		t.Fatalf("failed scalar parse left document behind: %v", q.doc.tape)
	}
}

func TestParserHelperPathAllocations(t *testing.T) {
	tests := []struct {
		name  string
		run   func(*testing.T, *Parser)
		setup func(*Parser)
	}{
		{
			name:  "flat object",
			setup: func(*Parser) {},
			run: func(t *testing.T, p *Parser) {
				input := []byte(`{"a":1,"b":"two","c":true}`)
				if _, err := parseTinyForTest(t, p, string(input)); err != nil {
					t.Fatal(err)
				}
				if allocs := testing.AllocsPerRun(100, func() {
					el, ok, err := p.tryParseTinyDOM(input, len(input))
					if !ok || err != nil {
						t.Fatalf("flat parse = (%v, %v, %v)", el, ok, err)
					}
					_tinyElementSink = el
				}); allocs != 0 {
					t.Fatalf("flat object allocations = %.2f, want 0", allocs)
				}
			},
		},
		{
			name:  "escaped string",
			setup: func(*Parser) {},
			run: func(t *testing.T, p *Parser) {
				input := []byte(`"a\nb\u00e9"`)
				if _, err := parseTinyForTest(t, p, string(input)); err != nil {
					t.Fatal(err)
				}
				if allocs := testing.AllocsPerRun(100, func() {
					el, ok, err := p.tryParseTinyDOM(input, len(input))
					if !ok || err != nil {
						t.Fatalf("escaped parse = (%v, %v, %v)", el, ok, err)
					}
					_tinyElementSink = el
				}); allocs != 0 {
					t.Fatalf("escaped string allocations = %.2f, want 0", allocs)
				}
			},
		},
		{
			name:  "empty container",
			setup: func(*Parser) {},
			run: func(t *testing.T, p *Parser) {
				input := []byte("{}")
				if _, ok := p.tryParseEmptyContainer(input, len(input)); !ok {
					t.Fatal("empty container fallback")
				}
				if allocs := testing.AllocsPerRun(100, func() {
					el, ok := p.tryParseEmptyContainer(input, len(input))
					if !ok {
						t.Fatal("reused empty container fallback")
					}
					_tinyElementSink = el
				}); allocs != 0 {
					t.Fatalf("empty container allocations = %.2f, want 0", allocs)
				}
			},
		},
		{
			name:  "plain root string",
			setup: func(*Parser) {},
			run: func(t *testing.T, p *Parser) {
				input := []byte(`"plain root"`)
				if _, ok := p.tryParsePlainRootString(input, len(input)); !ok {
					t.Fatal("plain root string fallback")
				}
				if allocs := testing.AllocsPerRun(100, func() {
					el, ok := p.tryParsePlainRootString(input, len(input))
					if !ok {
						t.Fatal("reused plain root string fallback")
					}
					_tinyElementSink = el
				}); allocs != 0 {
					t.Fatalf("plain root string allocations = %.2f, want 0", allocs)
				}
			},
		},
		{
			name: "atom scalar",
			setup: func(p *Parser) {
				if _, ok, err := p.tryParseLoneScalar([]byte("true"), 4); !ok || err != nil {
					t.Fatal("atom warmup")
				}
			},
			run: func(t *testing.T, p *Parser) {
				if allocs := testing.AllocsPerRun(100, func() {
					el, ok, err := p.tryParseLoneScalar([]byte("true"), 4)
					if !ok || err != nil {
						t.Fatalf("atom parse = (%v, %v, %v)", el, ok, err)
					}
					_tinyElementSink = el
				}); allocs != 0 {
					t.Fatalf("atom scalar allocations = %.2f, want 0", allocs)
				}
			},
		},
		{
			name: "bigint scalar",
			setup: func(p *Parser) {
				p.numberAsString = true
				if _, ok, err := p.tryParseLoneScalar(
					[]byte("18446744073709551616"),
					20,
				); !ok ||
					err != nil {
					t.Fatal("bigint warmup")
				}
			},
			run: func(t *testing.T, p *Parser) {
				if allocs := testing.AllocsPerRun(100, func() {
					el, ok, err := p.tryParseLoneScalar([]byte("18446744073709551616"), 20)
					if !ok || err != nil {
						t.Fatalf("bigint parse = (%v, %v, %v)", el, ok, err)
					}
					_tinyElementSink = el
				}); allocs != 0 {
					t.Fatalf("bigint scalar allocations = %.2f, want 0", allocs)
				}
			},
		},
		{
			name: "scalar error",
			setup: func(p *Parser) {
				if _, ok, err := p.tryParseLoneScalar([]byte("tru"), 3); !ok || err == nil {
					t.Fatal("scalar error warmup")
				}
			},
			run: func(t *testing.T, p *Parser) {
				input := []byte("tru")
				if allocs := testing.AllocsPerRun(100, func() {
					_, ok, err := p.tryParseLoneScalar(input, len(input))
					if !ok || err == nil {
						t.Fatalf("scalar error = (%v, %v), want error", ok, err)
					}
				}); allocs != 0 {
					t.Fatalf("scalar error allocations = %.2f, want 0", allocs)
				}
			},
		},
		{
			name: "tiny incomplete error",
			setup: func(p *Parser) {
				if _, ok, err := p.tryParseTinyDOM([]byte(`[1,2`), 4); !ok || err == nil {
					t.Fatal("tiny incomplete warmup")
				}
			},
			run: func(t *testing.T, p *Parser) {
				input := []byte(`[1,2`)
				if allocs := testing.AllocsPerRun(100, func() {
					_, ok, err := p.tryParseTinyDOM(input, len(input))
					if !ok || err == nil {
						t.Fatalf("tiny incomplete = (%v, %v), want error", ok, err)
					}
				}); allocs != 0 {
					t.Fatalf("tiny incomplete allocations = %.2f, want 0", allocs)
				}
			},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			var p Parser
			tt.setup(&p)
			tt.run(t, &p)
		})
	}
}
