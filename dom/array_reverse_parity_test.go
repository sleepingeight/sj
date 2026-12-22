package dom_test

import (
	"math"
	"slices"
	"strconv"
	"strings"
	"testing"

	"github.com/sleepingeight/sj"
	"github.com/sleepingeight/sj/dom"
)

// This file mirrors tests/dom/array_reverse_tests.cpp. The C++ test relies on
// reverse iterators over tape elements, including numbers whose bit patterns
// imitate tape tags.

func checkArrayReverse(t *testing.T, arr dom.Array) {
	t.Helper()
	forward := arr.Elements()
	if got := len(arr.ReverseElements()); got != len(forward) {
		t.Fatalf("ReverseElements len = %d, want %d", got, len(forward))
	}
	for i, el := range arr.ReverseElements() {
		if !el.Equal(forward[len(forward)-1-i]) {
			t.Fatalf("ReverseElements[%d] mismatch", i)
		}
	}

	it := arr.ReverseIterator()
	for i := range slices.Backward(forward) {
		if !it.Valid() {
			t.Fatalf("reverse iterator exhausted at %d", i)
		}
		if el := it.Current(); !el.Equal(forward[i]) {
			t.Fatalf("reverse Current[%d] mismatch", i)
		}
		copyIt := it
		if !copyIt.Valid() || !copyIt.Current().Equal(it.Current()) {
			t.Fatalf("reverse iterator copy differs at %d", i)
		}
		it = it.Advance()
	}
	if it.Valid() {
		t.Fatal("reverse iterator has extra elements")
	}

	it = arr.ReverseIterator()
	for i := range slices.Backward(forward) {
		el, ok := it.Next()
		if !ok || !el.Equal(forward[i]) {
			t.Fatalf("reverse Next[%d] = %v", i, ok)
		}
	}
	if _, ok := it.Next(); ok {
		t.Fatal("reverse Next returned an extra element")
	}

	visited := 0
	arr.ReverseRange(func(index int, el dom.Element) bool {
		if index != len(forward)-1-visited || !el.Equal(forward[index]) {
			t.Fatalf("ReverseRange index %d visit %d mismatch", index, visited)
		}
		visited++
		return true
	})
	if visited != len(forward) {
		t.Fatalf("ReverseRange visits = %d, want %d", visited, len(forward))
	}

	for _, el := range forward {
		if el.IsArray() {
			child, err := el.Array()
			if err != nil {
				t.Fatal(err)
			}
			checkArrayReverse(t, child)
		}
	}
}

func checkJSONReverse(t *testing.T, p *dom.Parser, json string) {
	t.Helper()
	doc, err := p.Parse([]byte(json))
	if err != nil {
		t.Fatalf("Parse(%q): %v", json, err)
	}
	arr, err := doc.Array()
	if err != nil {
		t.Fatalf("Array(%q): %v", json, err)
	}
	checkArrayReverse(t, arr)
}

func TestDOMArrayReverseMixedValuesParity(t *testing.T) {
	var p dom.Parser
	for _, json := range []string{
		`[]`, `[null]`, `[true]`, `[false]`, `[1]`, `[1.5]`, `[""]`,
		`[[]]`, `[{}]`, `[[[],{}],{"x":[1,2]}]`,
		`[null,true,false,"hello",1,-1,1.5,-0.0,18446744073709551615,` +
			`-9223372036854775808,[],{},[2,3],{"a":4}]`,
	} {
		checkJSONReverse(t, &p, json)
	}

	// Reverse traversal inside a document must respect the array boundaries
	// even when neighboring values have different tape widths.
	doc, err := p.Parse([]byte(`{"before":1,"arrays":[[],[1],[[2],3]],"after":4}`))
	if err != nil {
		t.Fatal(err)
	}
	arraysEl, err := doc.Get("arrays")
	if err != nil {
		t.Fatal(err)
	}
	arrays, err := arraysEl.Array()
	if err != nil {
		t.Fatal(err)
	}
	checkArrayReverse(t, arrays)
	for _, el := range arrays.Elements() {
		child, err := el.Array()
		if err != nil {
			t.Fatal(err)
		}
		checkArrayReverse(t, child)
	}

	p.NumberAsString = true
	checkJSONReverse(t, &p, `[99999999999999999999,0,-99999999999999999999]`)
}

func numericPayloads() []string {
	values := []string{
		"0", "-1", "-0.0", "1.5", "18446744073709551615", "-9223372036854775808",
	}
	// Raw number bits can look like any tape tag, including an exact numeric
	// header or a closing container tag with a plausible backwards link.
	for _, tag := range []byte{'r', '[', ']', '{', '}', '"', 'l', 'u', 'd', 't', 'f', 'n', 'Z'} {
		for _, payload := range []uint64{0, 1, 7} {
			bits := uint64(tag)<<56 | payload
			values = append(values, strconv.FormatUint(bits, 10))
			values = append(values,
				strconv.FormatFloat(math.Float64frombits(bits), 'g', 17, 64))
		}
	}
	return values
}

func TestDOMArrayReverseAmbiguousNumbersParity(t *testing.T) {
	var p dom.Parser
	values := numericPayloads()
	// Payloads imitate mutually matching container tags, with varying marker
	// runs before and between them. Matching links alone do not prove a tag.
	for _, tag := range []byte{'[', '{'} {
		close := byte(']')
		if tag == '{' {
			close = '}'
		}
		prefix := ""
		for pos := range 8 {
			gap := ""
			for g := range 8 {
				fakeOpen := strconv.FormatUint(uint64(tag)<<56|(2*uint64(pos)+2*uint64(g)+6), 10)
				fakeClose := strconv.FormatUint(uint64(close)<<56|(2*uint64(pos)+3), 10)
				checkJSONReverse(t, &p, "["+prefix+fakeOpen+","+gap+fakeClose+"]")
				gap += strconv.FormatUint(uint64('l')<<56, 10) + ","
			}
			prefix += strconv.FormatUint(uint64('l')<<56, 10) + ","
		}
	}
	for _, first := range values {
		for _, second := range values {
			checkJSONReverse(t, &p, "["+first+","+second+`,null,[],{},"x"]`)
			checkJSONReverse(t, &p, `[null,[],{},"x",`+first+","+second+"]")
		}
	}

	// Exercise both odd and even marker runs. A traversal must not rescan the
	// entire run when advancing through each of its numbers.
	var runBuilder strings.Builder
	runBuilder.WriteByte('[')
	for i := range 4096 {
		if i > 0 {
			runBuilder.WriteByte(',')
		}
		runBuilder.WriteString(strconv.FormatUint(uint64("lud"[i%3])<<56, 10))
	}
	run := runBuilder.String()
	for _, tail := range []string{"]", ",null]", ",1]", ",[]]", ",[1,2]]"} {
		checkJSONReverse(t, &p, run+tail)
		checkJSONReverse(t, &p, "["+run+tail+",null]")
	}
	prefix := ""
	for range 8 {
		checkJSONReverse(t, &p, "["+prefix+run+"]]")
		prefix += strconv.FormatUint(uint64('l')<<56, 10) + ","
	}
	// A forged opening tag may be a payload inside an earlier nested array.
	// The candidate boundary still needs validation in that case.
	for _, tag := range []byte{'[', '{'} {
		close := byte(']')
		if tag == '{' {
			close = '}'
		}
		fakeOpen := strconv.FormatUint(uint64(tag)<<56|(2*4096+8), 10)
		fakeClose := strconv.FormatUint(uint64(close)<<56|(2*4096+4), 10)
		checkJSONReverse(t, &p, "["+run+","+fakeOpen+"],"+fakeClose+"]")
	}
}

// mt19937 reproduces std::mt19937 so the randomized cases keep the C++ seeds.
type mt19937 struct {
	state [624]uint32
	index int
}

func newMT19937(seed uint32) *mt19937 {
	m := &mt19937{index: 624}
	m.state[0] = seed
	for i := 1; i < 624; i++ {
		m.state[i] = 1812433253*(m.state[i-1]^(m.state[i-1]>>30)) + uint32(i)
	}
	return m
}

func (m *mt19937) next() uint32 {
	if m.index >= 624 {
		for i := range 624 {
			y := m.state[i]&0x80000000 | m.state[(i+1)%624]&0x7fffffff
			m.state[i] = m.state[(i+397)%624] ^ (y >> 1)
			if y&1 != 0 {
				m.state[i] ^= 0x9908b0df
			}
		}
		m.index = 0
	}
	y := m.state[m.index]
	m.index++
	y ^= y >> 11
	y ^= y << 7 & 0x9d2c5680
	y ^= y << 15 & 0xefc60000
	y ^= y >> 18
	return y
}

func TestDOMArrayReverseRandomizedValuesParity(t *testing.T) {
	var p dom.Parser
	values := numericPayloads()
	values = append(values,
		"null", "true", "false", `"a\u0000b"`, "[]", "{}",
		"[1,[2,3],null]", `{"a":[4,5],"b":{}}`)
	random := newMT19937(1369)
	for range 2000 {
		var json strings.Builder
		json.WriteByte('[')
		count := int(random.next() % 64)
		for i := range count {
			if i > 0 {
				json.WriteByte(',')
			}
			json.WriteString(values[int(random.next()%uint32(len(values)))])
		}
		json.WriteByte(']')
		checkJSONReverse(t, &p, json.String())
	}
}

func TestDOMArrayReverseWrapperParity(t *testing.T) {
	var p dom.Parser
	doc, err := p.Parse([]byte(`[1,2,3]`))
	if err != nil {
		t.Fatal(err)
	}
	arr, err := doc.Array()
	if err != nil {
		t.Fatal(err)
	}
	expected := int64(3)
	for it := arr.ReverseIterator(); it.Valid(); it = it.Advance() {
		value, err := it.Current().Int64()
		if err != nil {
			t.Fatal(err)
		}
		if value != expected {
			t.Fatalf("value = %d, want %d", value, expected)
		}
		expected--
	}
	if expected != 0 {
		t.Fatalf("visited %d values, want 3", 3-expected)
	}

	// A failed lookup reports its error at the lookup. Go returns
	// (Element, error) instead of a C++ result wrapper, so there is no
	// separate iterator object that can throw.
	var zero dom.Array
	if zero.ReverseIterator().Valid() {
		t.Fatal("zero Array reverse iterator is valid")
	}
	zeroIt := zero.ReverseIterator()
	if _, ok := zeroIt.Next(); ok {
		t.Fatal("zero Array reverse iterator returned an element")
	}

	// Nested array through an object field.
	objDoc, err := p.Parse([]byte(`{"items":[10,20,30]}`))
	if err != nil {
		t.Fatal(err)
	}
	missing, err := objDoc.Get("missing")
	if err == nil {
		t.Fatal("Get(missing) succeeded")
	}
	if code := sj.CodeOf(err); code != sj.CodeNoSuchField {
		t.Fatalf("Get(missing) error = %v, want no such field", err)
	}
	_ = missing
	itemsEl, err := objDoc.Get("items")
	if err != nil {
		t.Fatal(err)
	}
	items, err := itemsEl.Array()
	if err != nil {
		t.Fatal(err)
	}
	expected = 30
	for it := items.ReverseIterator(); it.Valid(); it = it.Advance() {
		value, err := it.Current().Int64()
		if err != nil {
			t.Fatal(err)
		}
		if value != expected {
			t.Fatalf("items value = %d, want %d", value, expected)
		}
		expected -= 10
	}
	if expected != 0 {
		t.Fatal("nested reverse traversal missed values")
	}

	// A scalar has no array view.
	scalar, err := p.Parse([]byte(`42`))
	if err != nil {
		t.Fatal(err)
	}
	if _, err := scalar.Array(); err == nil {
		t.Fatal("Array on a number succeeded")
	}
}
