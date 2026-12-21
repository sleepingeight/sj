package dom

import (
	"strings"
	"testing"
)

func TestRequiredCapacitySizing(t *testing.T) {
	var doc Document
	if err := doc.Allocate(201); err != nil {
		t.Fatal(err)
	}
	_, tapeCap, numsCap, strsCap := requiredCapacities(201)
	if cap(doc.doc.tape) < tapeCap || cap(doc.doc.nums) < numsCap ||
		cap(doc.doc.strs) < strsCap {
		t.Fatalf("Document Allocate caps = (%d, %d, %d), want >= (%d, %d, %d)",
			cap(doc.doc.tape), cap(doc.doc.nums), cap(doc.doc.strs),
			tapeCap, numsCap, strsCap)
	}
	if tapeCap < 204 || numsCap < 101 || strsCap < 343 {
		t.Fatalf("capacity formula regressed: %d/%d/%d", tapeCap, numsCap, strsCap)
	}

	var p Parser
	if _, err := p.Parse([]byte(`[1]`)); err != nil {
		t.Fatal(err)
	}
	p.Allocate(1000, 0)
	if cap(p.indexes) < 1002 || cap(p.doc.tape) < 1003 ||
		cap(p.doc.nums) < 501 || cap(p.doc.strs) < 1671 {
		t.Fatalf("Parser Allocate after parse did not grow: idx=%d tape=%d nums=%d strs=%d",
			cap(p.indexes), cap(p.doc.tape), cap(p.doc.nums), cap(p.doc.strs))
	}
	p.Allocate(1, 0)
	if cap(p.indexes) == 0 || cap(p.doc.tape) == 0 ||
		cap(p.doc.nums) == 0 || cap(p.doc.strs) == 0 {
		t.Fatal("small Allocate left zero-capacity buffers")
	}

	if err := doc.Allocate(16); err != nil {
		t.Fatal(err)
	}
	if doc.Capacity() != 16 {
		t.Fatalf("Allocate(16) capacity = %d", doc.Capacity())
	}
	if _, err := p.ParseIntoDocument(&doc, []byte(`{"longer":true}`)); err != nil {
		t.Fatal(err)
	}
	if doc.Capacity() != 32 {
		t.Fatalf("ensureCapacity minimum = %d, want 32", doc.Capacity())
	}
}

var _capacityElementSink Element

func TestDocumentPreallocatedParseAllocations(t *testing.T) {
	var p Parser
	p.Allocate(201, 0)
	var doc Document
	if err := doc.Allocate(201); err != nil {
		t.Fatal(err)
	}
	// 101 one-byte numbers would fit within the 201-byte input; use a compact
	// integer array of exactly 201 bytes.
	body := "[" + strings.Repeat("1,", 99) + "1]"
	input := []byte(body)
	if len(input) != 201 {
		t.Fatal("bad test input length")
	}
	if _, err := p.ParseIntoDocument(&doc, input); err != nil {
		t.Fatalf("first parse: %v", err)
	}
	allocs := testing.AllocsPerRun(100, func() {
		el, err := p.ParseIntoDocument(&doc, input)
		if err != nil {
			t.Fatal(err)
		}
		_capacityElementSink = el
	})
	if allocs != 0 {
		t.Fatalf("preallocated ParseIntoDocument allocations = %.2f, want 0", allocs)
	}
}

func TestParserAllocateDiscardsDocument(t *testing.T) {
	var p Parser
	if _, err := p.Parse([]byte(`[1,"a"]`)); err != nil {
		t.Fatal(err)
	}
	idxCap, tapeCap, numsCap, strsCap := requiredCapacities(500)
	p.Allocate(500, 0)
	if len(p.doc.tape) != 0 || len(p.doc.nums) != 0 || len(p.doc.strs) != 0 ||
		p.doc.tapePtr != nil || p.doc.numsPtr != nil || p.doc.strsPtr != nil {
		t.Fatal("Parser.Allocate left a mixed document")
	}
	if cap(p.indexes) < idxCap || cap(p.doc.tape) < tapeCap ||
		cap(p.doc.nums) < numsCap || cap(p.doc.strs) < strsCap {
		t.Fatal("Parser.Allocate did not grow buffers")
	}
	if el, err := p.Parse([]byte(`{"ok":1}`)); err != nil {
		t.Fatal(err)
	} else if got, _ := el.MarshalJSON(); string(got) != `{"ok":1}` {
		t.Fatalf("parse after Allocate = %s", got)
	}
}

func TestParserMalformedInvalidatesStorage(t *testing.T) {
	var p Parser
	if _, err := p.Parse([]byte(`[1,2,3]`)); err != nil {
		t.Fatal(err)
	}
	if _, err := p.Parse([]byte(`[9,`)); err == nil {
		t.Fatal("malformed parse succeeded")
	}
	if len(p.doc.tape) != 0 || len(p.doc.nums) != 0 || len(p.doc.strs) != 0 {
		t.Fatal("malformed parse left storage accessible")
	}
}

func TestPreallocatedFirstParseAllocations(t *testing.T) {
	parserCases := []struct {
		name string
		hint int
		in   []byte
	}{
		{name: "tiny array", hint: 5, in: []byte(`[1,2]`)},
		{name: "tiny object", hint: 17, in: []byte(`{"a":1,"b":[2,3]}`)},
		{
			name: "tiny after large hint",
			hint: 201,
			in:   []byte("[" + strings.Repeat("1,", 49) + "1]"),
		},
	}
	for _, tt := range parserCases {
		t.Run("parser "+tt.name, func(t *testing.T) {
			const count = 256
			parsers := make([]Parser, count)
			for i := range parsers {
				parsers[i].Allocate(tt.hint, 0)
			}
			next := 0
			allocs := testing.AllocsPerRun(100, func() {
				if next >= len(parsers) {
					t.Fatal("parsers exhausted")
				}
				el, err := parsers[next].Parse(tt.in)
				next++
				if err != nil {
					t.Fatal(err)
				}
				_capacityElementSink = el
			})
			if allocs != 0 {
				t.Fatalf("first Parse allocations = %.2f, want 0", allocs)
			}
		})
	}

	docCases := []struct {
		name string
		hint int
		in   []byte
	}{
		{name: "tiny array", hint: 32, in: []byte(`[1,2]`)},
		{name: "tiny object", hint: 32, in: []byte(`{"a":1,"b":[2,3]}`)},
		{
			name: "tiny after large hint",
			hint: 201,
			in:   []byte("[" + strings.Repeat("1,", 49) + "1]"),
		},
		{name: "integer array", hint: 201, in: []byte("[" + strings.Repeat("1,", 99) + "1]")},
	}
	for _, tt := range docCases {
		t.Run("document "+tt.name, func(t *testing.T) {
			type pair struct {
				p   Parser
				doc Document
			}
			const pairs = 256
			prepared := make([]pair, pairs)
			for i := range prepared {
				prepared[i].p.Allocate(tt.hint, 0)
				if err := prepared[i].doc.Allocate(tt.hint); err != nil {
					t.Fatal(err)
				}
			}
			next := 0
			allocs := testing.AllocsPerRun(100, func() {
				if next >= len(prepared) {
					t.Fatal("prepared pairs exhausted")
				}
				pr := &prepared[next]
				next++
				el, err := pr.p.ParseIntoDocument(&pr.doc, tt.in)
				if err != nil {
					t.Fatal(err)
				}
				_capacityElementSink = el
			})
			if allocs != 0 {
				t.Fatalf("first ParseIntoDocument allocations = %.2f, want 0", allocs)
			}
		})
	}

	var doc Document
	if err := doc.Allocate(17); err != nil {
		t.Fatal(err)
	}
	var p Parser
	if _, err := p.ParseIntoDocument(&doc, []byte(`{"a":1,"b":[2,3]}`)); err != nil {
		t.Fatal(err)
	}
	_, tapeCap, _, _ := requiredCapacities(32)
	if doc.Capacity() != 32 || cap(doc.doc.tape) != tapeCap {
		t.Fatalf("Document.Allocate(17) parse caps = cap %d tape %d, want 32/%d",
			doc.Capacity(), cap(doc.doc.tape), tapeCap)
	}
}
