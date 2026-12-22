//go:build arm64

package dom

import (
	"bytes"
	"errors"
	"slices"
	"strings"
	"testing"
	"unsafe"

	"github.com/sleepingeight/sj"
	"github.com/sleepingeight/sj/internal/sjerr"
	"github.com/sleepingeight/sj/internal/stage1"
)

func TestTapeASMStateOffsets(t *testing.T) {
	var s asmBuildState
	checks := []struct {
		name string
		got  uintptr
		want uintptr
	}{
		{"bPtr", unsafe.Offsetof(s.bPtr), 0},
		{"idxPtr", unsafe.Offsetof(s.idxPtr), 8},
		{"tapePtr", unsafe.Offsetof(s.tapePtr), 16},
		{"numsPtr", unsafe.Offsetof(s.numsPtr), 24},
		{"strsPtr", unsafe.Offsetof(s.strsPtr), 32},
		{"stackPtr", unsafe.Offsetof(s.stackPtr), 40},
		{"floatsPtr", unsafe.Offsetof(s.floatsPtr), 48},
		{"escsPtr", unsafe.Offsetof(s.escsPtr), 56},
		{"termPtr", unsafe.Offsetof(s.termPtr), 64},
		{"limit", unsafe.Offsetof(s.limit), 72},
		{"maxDepth", unsafe.Offsetof(s.maxDepth), 80},
		{"n", unsafe.Offsetof(s.n), 88},
		{"pos", unsafe.Offsetof(s.pos), 96},
		{"tapeLen", unsafe.Offsetof(s.tapeLen), 104},
		{"numsLen", unsafe.Offsetof(s.numsLen), 112},
		{"strsLen", unsafe.Offsetof(s.strsLen), 120},
		{"nFloat", unsafe.Offsetof(s.nFloat), 128},
		{"nEsc", unsafe.Offsetof(s.nEsc), 136},
		{"status", unsafe.Offsetof(s.status), 144},
		{"tapeCap", unsafe.Offsetof(s.tapeCap), 152},
		{"numsCap", unsafe.Offsetof(s.numsCap), 160},
		{"strsCap", unsafe.Offsetof(s.strsCap), 168},
		{"floatsCap", unsafe.Offsetof(s.floatsCap), 176},
		{"escsCap", unsafe.Offsetof(s.escsCap), 184},
		{"stackCap", unsafe.Offsetof(s.stackCap), 192},
		{"scratch", unsafe.Offsetof(s.scratch), 200},
		{"scratch2", unsafe.Offsetof(s.scratch2), 208},
		{"depth", unsafe.Offsetof(s.depth), 216},
		{"stackOff", unsafe.Offsetof(s.stackOff), 224},
		{"state22", unsafe.Offsetof(s.state22), 232},
		{"fullLimit", unsafe.Offsetof(s.fullLimit), 240},
		{"firstArr", unsafe.Offsetof(s.firstArr), 248},
		{"powBase", unsafe.Offsetof(s.powBase), 256},
		{"base", unsafe.Offsetof(s.base), 264},
	}
	for _, c := range checks {
		if c.got != c.want {
			t.Fatalf("%s offset = %d, want %d", c.name, c.got, c.want)
		}
	}
	if unsafe.Sizeof(s) != 272 {
		t.Fatalf("asmBuildState size = %d, want 272", unsafe.Sizeof(s))
	}
}

func buildGoTapeForTest(input []byte) ([]uint64, []uint64, []byte, error) {
	idx, err := stage1.ScanIndexes(input, len(input), nil)
	if err != nil {
		return nil, nil, nil, err
	}
	if len(idx) <= 2 {
		return nil, nil, nil, errAt(sjerr.CodeEmpty, int64(len(input)))
	}
	bd := domBuilder{
		b: input, n: len(input), idx: idx, idxLen: len(idx) - 2,
		tape: make([]uint64, 0, len(idx)), nums: make([]uint64, 0, len(idx)),
		strs: make([]byte, 0, len(input)+64), maxDepth: defaultMaxDepth,
	}
	if err := bd.buildValue(); err != nil {
		return nil, nil, nil, err
	}
	if bd.pos < len(idx)-2 {
		return nil, nil, nil, errAt(sjerr.CodeTrailingContent, int64(idx[bd.pos]))
	}
	return bd.tape, bd.nums, bd.strs, nil
}

func TestTapeASMEqualsGoBuilder(t *testing.T) {
	records := "[" + strings.TrimSuffix(strings.Repeat(
		`{"id":123456789,"name":"plain text value","ok":true,`+
			`"tags":["a","b","c"],"score":12.5},`, 4,
	), ",") + "]"
	escaped := `{"a":"line\nquote\"slash\\tab\tunicode\u00e9\ud83d\ude00",` +
		`"b":["plain","more text","and more text","tail value"]` +
		strings.Repeat(`, "pad":"padding value to exceed threshold"`, 3) + `}`
	numbers := `[0,-0,1,-1,9223372036854775807,-9223372036854775808,` +
		`1.5,-0.25,0.001,123.456,` + strings.Repeat("42,", 60) + `42]`
	nested := `[{"a":[{"b":[{"c":[1,2,3,{"d":"nested value"}]}]}]},` +
		strings.Repeat(`{"x":[true,false,null,"str",1.25]},`, 6) + `{}]`
	longString := `"` + strings.Repeat("plain string content ", 12) + `"`

	cases := []struct {
		name  string
		input []byte
	}{
		{"records", []byte(records)},
		{"escaped", []byte(escaped)},
		{"numbers", []byte(numbers)},
		{"nested", []byte(nested)},
		{"long string", []byte(longString)},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			wantTape, wantNums, wantStrs, err := buildGoTapeForTest(tc.input)
			if err != nil {
				t.Fatalf("Go builder: %v", err)
			}
			var p Parser
			idx, err := stage1.ScanIndexes(tc.input, len(tc.input), nil)
			if err != nil {
				t.Fatalf("ScanIndexes: %v", err)
			}
			el, handled, err := p.tryArchTape(tc.input, len(tc.input), idx)
			if err != nil {
				t.Fatalf("asm emitter: %v", err)
			}
			if !handled {
				t.Fatal("asm emitter bailed on clean document")
			}
			if el.Type() == TypeNull && len(p.doc.tape) == 0 {
				t.Fatal("asm emitter produced empty tape")
			}
			var wantStore domStore
			wantStore.setStorage(wantTape, wantNums, wantStrs)
			wantEl := Element{doc: &wantStore, pos: 0}
			gotJSON, err := el.MarshalJSON()
			if err != nil {
				t.Fatalf("asm MarshalJSON: %v", err)
			}
			wantJSON, err := wantEl.MarshalJSON()
			if err != nil {
				t.Fatalf("Go MarshalJSON: %v", err)
			}
			if !bytes.Equal(gotJSON, wantJSON) {
				t.Fatalf("JSON mismatch\ngot  %s\nwant %s", gotJSON, wantJSON)
			}
			if tc.name == "escaped" {
				// Escaped strings keep raw-copy slot slack in the arena, so
				// raw storage equality is intentionally not required.
				return
			}
			if !slices.Equal(p.doc.tape, wantTape) {
				t.Fatalf("tape mismatch\ngot  %v\nwant %v", p.doc.tape, wantTape)
			}
			if !slices.Equal(p.doc.nums, wantNums) {
				t.Fatalf("nums mismatch\ngot  %v\nwant %v", p.doc.nums, wantNums)
			}
			if !bytes.Equal(p.doc.strs, wantStrs) {
				t.Fatalf("strs mismatch\ngot  %q\nwant %q", p.doc.strs, wantStrs)
			}
		})
	}
}

func TestTapeASMSubnormalFloatBoundaries(t *testing.T) {
	pad := strings.Repeat("x", 120)
	inputs := []string{
		`{"a":4.9406564584124654e-324,"pad":"` + pad + `"}`,
		`{"a":49406564584124654e-339,"pad":"` + pad + `"}`,
		`{"a":9.88e-324,"pad":"` + pad + `"}`,
		`{"a":1e-323,"pad":"` + pad + `"}`,
	}
	for _, input := range inputs {
		b := []byte(input)
		wantTape, wantNums, wantStrs, err := buildGoTapeForTest(b)
		if err != nil {
			t.Fatalf("%s: Go builder: %v", input, err)
		}
		idx, err := stage1.ScanIndexes(b, len(b), nil)
		if err != nil {
			t.Fatal(err)
		}
		var p Parser
		el, handled, err := p.tryArchTape(b, len(b), idx)
		if err != nil || !handled {
			t.Fatalf("%s: handled=%v err=%v", input, handled, err)
		}
		if !slices.Equal(p.doc.nums, wantNums) {
			t.Fatalf("%s: nums = %v, want %v", input, p.doc.nums, wantNums)
		}
		var wantStore domStore
		wantStore.setStorage(wantTape, wantNums, wantStrs)
		wantJSON, err := (Element{doc: &wantStore, pos: 0}).MarshalJSON()
		if err != nil {
			t.Fatal(err)
		}
		gotJSON, err := el.MarshalJSON()
		if err != nil {
			t.Fatal(err)
		}
		if !bytes.Equal(gotJSON, wantJSON) {
			t.Fatalf("%s: JSON = %s, want %s", input, gotJSON, wantJSON)
		}
	}
}

func TestTapeASMRejectsInvalidAtomTerminators(t *testing.T) {
	pad := strings.Repeat("x", 120)
	cases := []struct {
		name   string
		body   string
		code   sj.Code
		offset int64
	}{
		{"true_", `{"a":true_,"pad":"` + pad + `"}`, sj.CodeTAtom, 5},
		{"true+", `{"a":true+,"pad":"` + pad + `"}`, sj.CodeTAtom, 5},
		{"true-", `{"a":true-,"pad":"` + pad + `"}`, sj.CodeTAtom, 5},
		{"true.", `{"a":true.,"pad":"` + pad + `"}`, sj.CodeTAtom, 5},
		{"true backslash", `{"a":true\,"pad":"` + pad + `"}`, sj.CodeTAtom, 5},
		{"true utf8", "{\"a\":true\xc3\xa9,\"pad\":\"" + pad + "\"}", sj.CodeTAtom, 5},
		{"false utf8", "{\"a\":false\xc3\xa9,\"pad\":\"" + pad + "\"}", sj.CodeFAtom, 5},
		{"null utf8", "{\"a\":null\xc3\xa9,\"pad\":\"" + pad + "\"}", sj.CodeNAtom, 5},
		{"array true_", `[true_]` + strings.Repeat(" ", 130), sj.CodeTAtom, 1},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			b := []byte(tc.body)
			idx, err := stage1.ScanIndexes(b, len(b), nil)
			if err != nil {
				t.Fatalf("ScanIndexes: %v", err)
			}
			var p Parser
			_, handled, _ := p.tryArchTape(b, len(b), idx)
			if handled {
				t.Fatal("asm emitter accepted invalid atom terminator")
			}
			var parser Parser
			if _, err := parser.Parse(b); err == nil {
				t.Fatal("Parse accepted invalid atom terminator")
			} else {
				got, ok := errors.AsType[*sj.Error](err)
				if !ok {
					t.Fatalf("error = %T, want *sj.Error", err)
				}
				if got.Code != tc.code || got.Offset != tc.offset {
					t.Fatalf("error = %v, want code %v offset %d", err, tc.code, tc.offset)
				}
			}
		})
	}
}

func TestTapeASMRejectsSignedNumberTerminator(t *testing.T) {
	pad := strings.Repeat("x", 120)
	input := []byte(`{"a":1é,"pad":"` + pad + `"}`)
	idx, err := stage1.ScanIndexes(input, len(input), nil)
	if err != nil {
		t.Fatal(err)
	}
	var p Parser
	if _, handled, _ := p.tryArchTape(input, len(input), idx); handled {
		t.Fatal("asm emitter accepted invalid number terminator")
	}
	var parser Parser
	if _, err := parser.Parse(input); err == nil {
		t.Fatal("Parse accepted invalid number terminator")
	} else {
		got, ok := errors.AsType[*sj.Error](err)
		if !ok || got.Code != sj.CodeNumber || got.Offset != 5 {
			t.Fatalf("error = %v, want Number offset 5", err)
		}
	}
}

func TestTapeASMAllocateReuseDeepDocument(t *testing.T) {
	var p Parser
	p.Allocate(10000, 1)
	flat := "[" + strings.Repeat("1,", 99) + "1]"
	if _, err := p.Parse([]byte(flat)); err != nil {
		t.Fatalf("first parse: %v", err)
	}
	if !p.asmSess.ready {
		t.Fatal("first parse did not initialize asm session")
	}
	p.Allocate(10000, 1024)
	deep := strings.Repeat("[", 240) + "1" + strings.Repeat("]", 240)
	el, err := p.Parse([]byte(deep))
	if err != nil {
		t.Fatalf("deep parse after Allocate: %v", err)
	}
	got, err := el.MarshalJSON()
	if err != nil {
		t.Fatalf("MarshalJSON: %v", err)
	}
	if string(got) != deep {
		t.Fatalf("deep parse output mismatch")
	}
}
