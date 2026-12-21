package dom

import (
	"testing"
)

func arrayValueStrings(t *testing.T, arr Array) []string {
	t.Helper()
	var out []string
	err := func() error {
		for i := 0; i < arr.Len(); i++ {
			el, err := arr.At(i)
			if err != nil {
				return err
			}
			s, _ := tinyValueString(t, el.doc, el.pos)
			out = append(out, s)
		}
		return nil
	}()
	if err != nil {
		t.Fatal(err)
	}
	return out
}

func TestDOMArrayIterators(t *testing.T) {
	tests := []struct {
		name string
		in   string
		flat bool
	}{
		{name: "empty", in: `[]`, flat: true},
		{name: "one", in: `[1]`, flat: true},
		{name: "flat scalar", in: `[1,2.5,true,null,"x"]`, flat: true},
		{name: "nested", in: `[{"a":[1,2],"b":{"c":true}},[3,[4,5]],"tail",null]`, flat: false},
		{name: "deep nested", in: `[[[[1]]],[[2]],{"k":[]}]`, flat: false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			val, err := buildDOM(t, tt.in)
			if err != nil {
				t.Fatal(err)
			}
			arr, err := val.Array()
			if err != nil {
				t.Fatal(err)
			}
			if arr.IsFlat() != tt.flat {
				t.Fatalf("IsFlat = %v, want %v", arr.IsFlat(), tt.flat)
			}
			want := arrayValueStrings(t, arr)
			var got []string
			for it := arr.Iterator(); it.Valid(); it = it.Advance() {
				el := it.Current()
				s, _ := tinyValueString(t, el.doc, el.pos)
				got = append(got, s)
			}
			if len(got) != len(want) {
				t.Fatalf("Advance len = %d, want %d", len(got), len(want))
			}
			for i := range want {
				if got[i] != want[i] {
					t.Fatalf("Advance[%d] = %s, want %s", i, got[i], want[i])
				}
			}
			if tt.flat {
				got = got[:0]
				for it := arr.Iterator(); it.Valid(); it = it.AdvanceFlat() {
					el := it.Current()
					s, _ := tinyValueString(t, el.doc, el.pos)
					got = append(got, s)
				}
				if len(got) != len(want) {
					t.Fatalf("AdvanceFlat len = %d, want %d", len(got), len(want))
				}
				for i := range want {
					if got[i] != want[i] {
						t.Fatalf("AdvanceFlat[%d] = %s, want %s", i, got[i], want[i])
					}
				}
			}
			got = got[:0]
			it := arr.Iterator()
			for {
				el, ok := it.Next()
				if !ok {
					break
				}
				s, _ := tinyValueString(t, el.doc, el.pos)
				got = append(got, s)
			}
			if len(got) != len(want) {
				t.Fatalf("Next len = %d, want %d", len(got), len(want))
			}
			for i := range want {
				if got[i] != want[i] {
					t.Fatalf("Next[%d] = %s, want %s", i, got[i], want[i])
				}
			}
			seen := 0
			arr.Range(func(i int, el Element) bool {
				if i != seen {
					t.Fatalf("Range index = %d, want %d", i, seen)
				}
				s, _ := tinyValueString(t, el.doc, el.pos)
				if s != want[i] {
					t.Fatalf("Range[%d] = %s, want %s", i, s, want[i])
				}
				seen++
				return seen < 2
			})
			if wantStop := min(len(want), 2); seen != wantStop {
				t.Fatalf("Range early stop = %d, want %d", seen, wantStop)
			}
			var fullGot []string
			arr.Range(func(i int, el Element) bool {
				if i != len(fullGot) {
					t.Fatalf("full Range index = %d, want %d", i, len(fullGot))
				}
				s, _ := tinyValueString(t, el.doc, el.pos)
				fullGot = append(fullGot, s)
				return true
			})
			if len(fullGot) != len(want) {
				t.Fatalf("full Range len = %d, want %d", len(fullGot), len(want))
			}
			for i := range want {
				if fullGot[i] != want[i] {
					t.Fatalf("full Range[%d] = %s, want %s", i, fullGot[i], want[i])
				}
			}
			firstOnly := 0
			arr.Range(func(int, Element) bool {
				firstOnly++
				return false
			})
			if firstOnly != min(len(want), 1) {
				t.Fatalf("Range first false visits = %d", firstOnly)
			}
		})
	}

	var zero ArrayIterator
	if zero.Valid() {
		t.Fatal("zero ArrayIterator Valid = true")
	}
	if _, ok := zero.Next(); ok {
		t.Fatal("zero ArrayIterator Next returned an element")
	}
	var zeroArray Array
	if zeroArray.IsFlat() || zeroArray.Iterator().Valid() || zeroArray.ReverseIterator().Valid() {
		t.Fatal("zero Array iteration is not exhausted")
	}
	if zeroArray.Len() != 0 || len(zeroArray.Elements()) != 0 ||
		len(zeroArray.ReverseElements()) != 0 {
		t.Fatal("zero Array materialization is non-empty")
	}
	zeroArray.Range(func(int, Element) bool {
		t.Fatal("zero Array Range callback ran")
		return false
	})
	zeroArray.ReverseRange(func(int, Element) bool {
		t.Fatal("zero Array ReverseRange callback ran")
		return false
	})
}

func TestDOMArrayReverseIterators(t *testing.T) {
	tests := []string{
		`[]`, `[1]`, `[1,2,3]`,
		`[null,true,false,"x",1.5,-7,18446744073709551615]`,
		`[{"a":[1,2],"b":{"c":true}},[3,[4,5]],"tail",null]`,
		`[[[[1]]],[[2]],{"k":[]}]`,
	}
	for _, in := range tests {
		t.Run(in, func(t *testing.T) {
			val, err := buildDOM(t, in)
			if err != nil {
				t.Fatal(err)
			}
			arr, err := val.Array()
			if err != nil {
				t.Fatal(err)
			}
			want := arrayValueStrings(t, arr)
			rev := arr.ReverseElements()
			if len(rev) != len(want) {
				t.Fatalf("ReverseElements len = %d, want %d", len(rev), len(want))
			}
			for i, el := range rev {
				s, _ := tinyValueString(t, el.doc, el.pos)
				if s != want[len(want)-1-i] {
					t.Fatalf("ReverseElements[%d] = %s, want %s", i, s, want[len(want)-1-i])
				}
			}
			var got []string
			for it := arr.ReverseIterator(); it.Valid(); it = it.Advance() {
				el := it.Current()
				s, _ := tinyValueString(t, el.doc, el.pos)
				got = append(got, s)
			}
			if len(got) != len(want) {
				t.Fatalf("reverse Advance len = %d, want %d", len(got), len(want))
			}
			for i := range got {
				if got[i] != want[len(want)-1-i] {
					t.Fatalf("reverse Advance[%d] = %s, want %s", i, got[i], want[len(want)-1-i])
				}
			}
			got = got[:0]
			rit := arr.ReverseIterator()
			for {
				el, ok := rit.Next()
				if !ok {
					break
				}
				s, _ := tinyValueString(t, el.doc, el.pos)
				got = append(got, s)
			}
			if len(got) != len(want) {
				t.Fatalf("reverse Next len = %d, want %d", len(got), len(want))
			}
			for i := range got {
				if got[i] != want[len(want)-1-i] {
					t.Fatalf("reverse Next[%d] = %s, want %s", i, got[i], want[len(want)-1-i])
				}
			}
			visited := 0
			arr.ReverseRange(func(idx int, el Element) bool {
				if idx != len(want)-1-visited {
					t.Fatalf("ReverseRange index = %d, visit = %d", idx, visited)
				}
				s, _ := tinyValueString(t, el.doc, el.pos)
				if s != want[idx] {
					t.Fatalf("ReverseRange[%d] = %s, want %s", idx, s, want[idx])
				}
				visited++
				return visited < 2
			})
			if visited != min(len(want), 2) {
				t.Fatalf("ReverseRange early stop = %d, want %d", visited, min(len(want), 2))
			}
			var fullRev []string
			arr.ReverseRange(func(idx int, el Element) bool {
				if idx != len(want)-1-len(fullRev) {
					t.Fatalf("full ReverseRange index = %d, visit = %d", idx, len(fullRev))
				}
				s, _ := tinyValueString(t, el.doc, el.pos)
				fullRev = append(fullRev, s)
				return true
			})
			if len(fullRev) != len(want) {
				t.Fatalf("full ReverseRange len = %d, want %d", len(fullRev), len(want))
			}
			for i := range fullRev {
				if fullRev[i] != want[len(want)-1-i] {
					t.Fatalf(
						"full ReverseRange[%d] = %s, want %s",
						i,
						fullRev[i],
						want[len(want)-1-i],
					)
				}
			}
			revFirstOnly := 0
			arr.ReverseRange(func(int, Element) bool {
				revFirstOnly++
				return false
			})
			if revFirstOnly != min(len(want), 1) {
				t.Fatalf("ReverseRange first false visits = %d", revFirstOnly)
			}
			els := arr.Elements()
			if len(els) != len(want) {
				t.Fatalf("Elements len = %d, want %d", len(els), len(want))
			}
			for i, el := range els {
				s, _ := tinyValueString(t, el.doc, el.pos)
				if s != want[i] {
					t.Fatalf("Elements[%d] = %s, want %s", i, s, want[i])
				}
			}
		})
	}
	var zero ArrayReverseIterator
	if zero.Valid() {
		t.Fatal("zero ArrayReverseIterator Valid = true")
	}
	if _, ok := zero.Next(); ok {
		t.Fatal("zero ArrayReverseIterator Next returned element")
	}
}

func TestDOMArrayAppendElements(t *testing.T) {
	inputs := []string{
		`[]`, `[1]`,
		`[null,true,false,"x",1.5,-7,18446744073709551615]`,
		`[{"a":[1,2],"b":{"c":true}},[3,[4,5]],"tail",null]`,
		`[[[[1]]],[[2]],{"k":[]}]`,
	}
	for _, in := range inputs {
		t.Run(in, func(t *testing.T) {
			val, err := buildDOM(t, in)
			if err != nil {
				t.Fatal(err)
			}
			arr, err := val.Array()
			if err != nil {
				t.Fatal(err)
			}
			want := arr.Elements()
			buf := make([]Element, 0, len(want)+2)
			got := arr.AppendElements(buf)
			if len(got) != len(want) {
				t.Fatalf("AppendElements len = %d, want %d", len(got), len(want))
			}
			for i := range got {
				if !got[i].Equal(want[i]) {
					t.Fatalf("AppendElements[%d] mismatch", i)
				}
			}
			got = arr.AppendElements(buf[:0])
			if len(got) != len(want) || cap(got) != len(want)+2 {
				t.Fatalf("reused AppendElements len=%d cap=%d", len(got), cap(got))
			}
			if len(got) != 0 && &got[0] != &buf[:1][0] {
				t.Fatal("AppendElements did not reuse backing array")
			}
			for i := range got {
				if !got[i].Equal(want[i]) {
					t.Fatalf("reused AppendElements[%d] mismatch", i)
				}
			}
			sentinelVal, err := buildDOM(t, "[99]")
			if err != nil {
				t.Fatal(err)
			}
			sentinelArr, err := sentinelVal.Array()
			if err != nil {
				t.Fatal(err)
			}
			sentinel, err := sentinelArr.At(0)
			if err != nil {
				t.Fatal(err)
			}
			prefix := make([]Element, 1, len(want)+1)
			prefix[0] = sentinel
			got = arr.AppendElements(prefix)
			if len(got) != len(want)+1 || !got[0].Equal(sentinel) || got[0].doc != sentinel.doc {
				t.Fatalf("prefix AppendElements len = %d or lost sentinel", len(got))
			}
			for i := range want {
				if !got[i+1].Equal(want[i]) {
					t.Fatalf("prefix AppendElements[%d] mismatch", i)
				}
			}
		})
	}
	var zero Array
	if got := zero.AppendElements(nil); len(got) != 0 {
		t.Fatalf("zero AppendElements len = %d, want 0", len(got))
	}
}

func rangeAllocArrayFn(_ int, _ Element) bool { return true }

func TestDOMArrayIterationAllocations(t *testing.T) {
	val, err := buildDOM(t, `[1,2,3,"x",true,null]`)
	if err != nil {
		t.Fatal(err)
	}
	arr, err := val.Array()
	if err != nil {
		t.Fatal(err)
	}
	values := arr.Elements()
	buf := make([]Element, 0, len(values))
	nestedVal, err := buildDOM(t, `[1,[2,3],{"a":4}]`)
	if err != nil {
		t.Fatal(err)
	}
	nestedArr, err := nestedVal.Array()
	if err != nil {
		t.Fatal(err)
	}
	nestedValues := nestedArr.Elements()
	nestedBuf := make([]Element, 0, len(nestedValues))
	tests := []struct {
		name string
		max  float64
		run  func()
	}{
		{name: "Range", run: func() { arr.Range(rangeAllocArrayFn) }},
		{name: "ReverseRange", run: func() { arr.ReverseRange(rangeAllocArrayFn) }},
		{name: "Iterator Advance", run: func() {
			for it := arr.Iterator(); it.Valid(); it = it.Advance() {
				_accessorElemSink = it.Current()
			}
		}},
		{name: "Iterator AdvanceFlat", run: func() {
			for it := arr.Iterator(); it.Valid(); it = it.AdvanceFlat() {
				_accessorElemSink = it.Current()
			}
		}},
		{name: "ReverseIterator Advance", run: func() {
			for it := arr.ReverseIterator(); it.Valid(); it = it.Advance() {
				_accessorElemSink = it.Current()
			}
		}},
		{name: "AppendElements reused", run: func() {
			_accessorElemsSink = arr.AppendElements(buf[:0])
		}},
		{name: "nested Range", run: func() { nestedArr.Range(rangeAllocArrayFn) }},
		{name: "nested ReverseRange", run: func() { nestedArr.ReverseRange(rangeAllocArrayFn) }},
		{name: "nested AppendElements reused", run: func() {
			_accessorElemsSink = nestedArr.AppendElements(nestedBuf[:0])
		}},
		{name: "Elements", max: 1, run: func() {
			_accessorElemsSink = nestedArr.Elements()
		}},
		{name: "ReverseElements", max: 1, run: func() {
			_accessorElemsSink = nestedArr.ReverseElements()
		}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if allocs := testing.AllocsPerRun(100, tt.run); allocs > tt.max {
				t.Fatalf("%s allocations = %.2f, want <= %.0f", tt.name, allocs, tt.max)
			}
		})
	}
}

var _accessorElemsSink []Element

func TestDOMArrayBigIntAndTinyIteration(t *testing.T) {
	inputs := []struct {
		name     string
		input    string
		asString bool
	}{
		{name: "bigint flat", input: `[1,99999999999999999999999999,"x",true]`, asString: true},
		{
			name:     "bigint nested",
			input:    `[1,{"a":[1,2]},99999999999999999999999999,"x"]`,
			asString: true,
		},
		{name: "tiny flat", input: `[1,2,3]`},
		{name: "tiny nested", input: `[1,[2],{"a":3}]`},
	}
	for _, tc := range inputs {
		t.Run(tc.name, func(t *testing.T) {
			var el Element
			var err error
			if tc.asString {
				el, err = buildDOMForTest(t, tc.input, true, 0, nil, nil, nil)
				if err != nil {
					t.Fatal(err)
				}
			} else {
				var p Parser
				el, err = parseTinyForTest(t, &p, tc.input)
				if err != nil {
					t.Fatal(err)
				}
			}
			arr, err := el.Array()
			if err != nil {
				t.Fatal(err)
			}
			want := arrayValueStrings(t, arr)
			fwd := arr.Elements()
			rev := arr.ReverseElements()
			if len(fwd) != len(want) || len(rev) != len(want) {
				t.Fatalf("element lengths fwd=%d rev=%d want=%d", len(fwd), len(rev), len(want))
			}
			for i := range want {
				fs, _ := tinyValueString(t, fwd[i].doc, fwd[i].pos)
				rs, _ := tinyValueString(t, rev[i].doc, rev[i].pos)
				if fs != want[i] || rs != want[len(want)-1-i] {
					t.Fatalf("iteration[%d] fwd=%s rev=%s want=%s", i, fs, rs, want[i])
				}
			}
			got := arr.AppendElements(nil)
			if len(got) != len(want) {
				t.Fatalf("AppendElements len = %d, want %d", len(got), len(want))
			}
			for i := range want {
				gs, _ := tinyValueString(t, got[i].doc, got[i].pos)
				if gs != want[i] {
					t.Fatalf("AppendElements[%d] = %s, want %s", i, gs, want[i])
				}
			}
		})
	}
}
