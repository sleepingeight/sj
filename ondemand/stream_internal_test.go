package ondemand

import (
	"reflect"
	"testing"
	"unsafe"
)

func TestIterateManySplitAndTruncation(t *testing.T) {
	bom := "\xef\xbb\xbf"
	tests := []struct {
		name      string
		input     string
		documents []string
		starts    []int
		truncated int
	}{
		{"empty", "", nil, nil, 0},
		{"whitespace only", "   ", nil, nil, 0},
		{"bom only", bom, nil, nil, 0},
		{"bom then whitespace", bom + " \r\n\t", nil, nil, 0},
		{"bom then truncated", bom + `[1] {`, []string{`[1]`}, []int{0}, 1},
		{"truncated container", `[1,2,3]  {"1":1} [1,2  `,
			[]string{`[1,2,3]`, `{"1":1}`}, []int{0, 9}, 6},
		{"truncated container no trailing space", `[1,2,3] {"1":1} [1,2`,
			[]string{`[1,2,3]`, `{"1":1}`}, []int{0, 8}, 4},
		{"truncated object", `{"a":1} {"b":2} {"c":`,
			[]string{`{"a":1}`, `{"b":2}`}, []int{0, 8}, 5},
		{"unclosed string tail", `[1] {"a":1} "intentionally unclosed string  `,
			[]string{`[1]`, `{"a":1}`}, []int{0, 4}, 32},
		{"unclosed string in object", `[1] {"a":1} {"key":"intentionally unclosed string  `,
			[]string{`[1]`, `{"a":1}`}, []int{0, 4}, 39},
		{"single open brace", `{`, nil, nil, 1},
		{"single incomplete array", `[1,2`, nil, nil, 4},
		{"single unclosed string", `"abc`, nil, nil, 4},
		{"open brace after doc", `{} {`, []string{`{}`}, []int{0}, 1},
		{"unclosed string after doc", `{} "abc`, []string{`{}`}, []int{0}, 4},
		{"escaped quote unclosed", `{} "a\"`, []string{`{}`}, []int{0}, 4},
		{"leading spaces incomplete", `  [1,2  `, nil, nil, 6},
		{"extra closer drops stream", `[1] ]`, nil, nil, 5},
		{"extra closer object", `{} ]`, nil, nil, 4},
		{"extra closer trailing space", `{} ] `, nil, nil, 5},
		{"extra closer middle kept", `[1] ] [2]`,
			[]string{`[1]`, `]`, `[2]`}, []int{0, 4, 6}, 0},
		{"partial atom kept", `{} tru`, []string{`{}`, `tru`}, []int{0, 3}, 0},
		{"partial atom single", `tru`, []string{`tru`}, []int{0}, 0},
		{"complete atom eof", `{} true`, []string{`{}`, `true`}, []int{0, 3}, 0},
		{"complete number eof", `{} 12`, []string{`{}`, `12`}, []int{0, 3}, 0},
		{"numbers eof no trailing ws", `1 2 34`,
			[]string{`1`, `2`, `34`}, []int{0, 2, 4}, 0},
		{"junk number kept", `{} 12x`, []string{`{}`, `12x`}, []int{0, 3}, 0},
		{"partial exponent kept", `{} 1e`, []string{`{}`, `1e`}, []int{0, 3}, 0},
		{"lone minus kept", `{} -`, []string{`{}`, `-`}, []int{0, 3}, 0},
		{"junk identifier kept", `{} xyz`, []string{`{}`, `xyz`}, []int{0, 3}, 0},
		{"adjacent scalar container", `12[1]`,
			[]string{`12`, `[1]`}, []int{0, 2}, 0},
		{"adjacent container scalar", `[1]2`,
			[]string{`[1]`, `2`}, []int{0, 3}, 0},
		{"closed invalid kept", `{} [1,]`,
			[]string{`{}`, `[1,]`}, []int{0, 3}, 0},
		{"complete docs", `[1,2,3]  {"1":1,"2":3,"4":4} [1,2]  `,
			[]string{`[1,2,3]`, `{"1":1,"2":3,"4":4}`, `[1,2]`}, []int{0, 9, 29}, 0},
		{"junk adjacent after container", `{}x`,
			[]string{`{}`, `x`}, []int{0, 2}, 0},
		{"invalid utf8 junk kept", "{} \xff",
			[]string{`{}`, "\xff"}, []int{0, 3}, 0},
		{"complete string doc", `{} "abc" `,
			[]string{`{}`, `"abc"`}, []int{0, 3}, 0},
		{"escaped quotes braces spaces", `{ "s":"a } \" b" } "x y"`,
			[]string{`{ "s":"a } \" b" }`, `"x y"`}, []int{0, 19}, 0},
		{"leading whitespace", " \t {}\r\n",
			[]string{`{}`}, []int{3}, 0},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			var p Parser
			input := []byte(tt.input)
			stream := p.IterateMany(input)
			gotDocs := make([]string, len(stream.parts))
			gotStarts := make([]int, len(stream.parts))
			// Offsets are relative to the input after a leading BOM, as
			// CurrentIndex reports them.
			metaInput := input
			if len(input) >= 3 && input[0] == 0xef && input[1] == 0xbb && input[2] == 0xbf {
				metaInput = input[3:]
			}
			for i, doc := range stream.parts {
				gotDocs[i] = string(doc)
				gotStarts[i] = cap(metaInput) - cap(doc)
			}
			if len(gotDocs) != len(tt.documents) ||
				(len(gotDocs) > 0 && !reflect.DeepEqual(gotDocs, tt.documents)) {
				t.Fatalf("documents=%q, want %q", gotDocs, tt.documents)
			}
			if len(gotStarts) != len(tt.starts) ||
				(len(gotStarts) > 0 && !reflect.DeepEqual(gotStarts, tt.starts)) {
				t.Fatalf("starts=%v, want %v", gotStarts, tt.starts)
			}
			if stream.truncatedBytes != tt.truncated {
				t.Fatalf("truncated=%d, want %d", stream.truncatedBytes, tt.truncated)
			}
		})
	}
}

func TestIterateManyReusesStartScratchAndCopiesInput(t *testing.T) {
	var p Parser
	input := []byte(`{"a":1} {"b":2} {"c":3} {"d":4} {"e":5} {"f":6} {"g":7} {"h":8}`)
	first := p.IterateMany(input)
	if len(p.streamStarts) != len(first.parts) || len(p.streamStarts) != 8 {
		t.Fatalf("streamStarts len=%d, want %d", len(p.streamStarts), len(first.parts))
	}
	firstPtr := &p.streamStarts[0]
	firstCap := cap(p.streamStarts)

	input[5] = '9'
	doc, err := first.Next()
	if err != nil {
		t.Fatal(err)
	}
	v, err := doc.FindField("a")
	if err != nil {
		t.Fatal(err)
	}
	if n, err := v.Int64(); err != nil || n != 1 {
		t.Fatalf("mutating input changed streamed value: %d, %v", n, err)
	}

	secondInput := []byte(`{"x":1} {"y":2} {"z":3} {"w":4} {"q":5} {"r":6} {"s":7} {"t":8}`)
	second := p.IterateMany(secondInput)
	if cap(p.streamStarts) != firstCap || &p.streamStarts[0] != firstPtr {
		t.Fatal("IterateMany did not reuse streamStarts scratch")
	}
	if _, err := second.Next(); err != nil {
		t.Fatal(err)
	}
}

func TestIterateManyResetsCursorStateAndCopiesPaddedInput(t *testing.T) {
	var p Parser
	input := []byte(`{"first":1,"second":2} {"third":3}`)
	stream := p.IterateMany(input)
	first, err := stream.Next()
	if err != nil {
		t.Fatal(err)
	}
	if _, err := first.FindField("first"); err != nil {
		t.Fatal(err)
	}
	// Mutate the caller's slice to its same length. The stream must parse its
	// own padded snapshot, not the mutated input.
	for i := range input {
		if input[i] == '3' {
			input[i] = '9'
		}
	}
	second, err := stream.Next()
	if err != nil {
		t.Fatal(err)
	}
	if _, err := second.FindField("first"); err == nil {
		t.Fatal("stale first field resolved in second stream document")
	}
	third, err := second.FindFieldUnordered("third")
	if err != nil {
		t.Fatalf("second document third field: %v", err)
	}
	if n, err := third.Int64(); err != nil || n != 3 {
		t.Fatalf("second document third=%d, %v; want 3", n, err)
	}
}

func TestParserCopiesByteInputAndStringInput(t *testing.T) {
	var p Parser
	input := []byte(`{"v":1}`)
	doc, err := p.Iterate(input)
	if err != nil {
		t.Fatal(err)
	}
	if unsafe.SliceData(doc.Root().it.b) == unsafe.SliceData(input) {
		t.Fatal("Iterate aliased the caller input")
	}

	s := string([]byte(`{"v":2}`))
	doc, err = p.IterateString(s)
	if err != nil {
		t.Fatal(err)
	}
	if doc.Root().it.b == nil || unsafe.SliceData(doc.Root().it.b) == unsafe.StringData(s) {
		t.Fatal("IterateString aliased the input string")
	}
}
