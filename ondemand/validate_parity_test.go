package ondemand_test

import (
	"strings"
	"testing"

	"github.com/sleepingeight/sj"
	"github.com/sleepingeight/sj/dom"
	"github.com/sleepingeight/sj/ondemand"
)

// This file mirrors tests/ondemand/ondemand_validate_tests.cpp.

const codeSuccess = sj.Code(0)

func validateText(t *testing.T, p *ondemand.Parser, text string) error {
	t.Helper()
	doc, err := p.Iterate([]byte(text))
	if err != nil {
		return err
	}
	return doc.Validate()
}

func requireValidateCode(t *testing.T, got error, want sj.Code, text string) {
	t.Helper()
	if code := sj.CodeOf(got); code != want {
		t.Fatalf("validate(%q) = %v (code %v), want code %v", text, got, code, want)
	}
}

func TestOnDemandValidateDocumentsParity(t *testing.T) {
	documents := []string{
		`{"a":[1,2,{"b":"x"}],"c":true,"d":false,"e":null,"f":-1.5e3}`,
		`[]`, `{}`, `[[[[]]]]`, `[{},[],{"a":{}}]`,
		" \n\t[ 1 , 2 ]\r\n ",
		`{"key with \"escapes\" \\ \/ \b \f \n \r \t":"\u00e9\ud83d\ude00"}`,
		`["caf\u00e9","\u0000","plain"]`,
		`[0,-0,1.5,-2.5E-3,1e308,123456789012345678901234567890]`,
		`"a root string"`, `42`, `-1.25`, `true`, `false`, `null`, `  7  `,
	}
	p := new(ondemand.Parser)
	for _, text := range documents {
		if err := validateText(t, p, text); err != nil {
			t.Errorf("validate(%q) = %v", text, err)
		}
	}
}

func TestOnDemandValidateInvalidDocumentsParity(t *testing.T) {
	documents := []struct {
		text string
		code sj.Code
	}{
		{`{"a":1,}`, sj.CodeTape},
		{`[1,2,]`, sj.CodeTape},
		{`{"a" 1}`, sj.CodeTape},
		{`{"a":1 "b":2}`, sj.CodeTape},
		{`[1 2]`, sj.CodeTape},
		{`{"a":[1,2}`, sj.CodeTape},
		{`{"a":}`, sj.CodeTape},
		{`[,1]`, sj.CodeTape},
		{`{,}`, sj.CodeTape},
		{`{"a":1:2}`, sj.CodeTape},
		{`{1:2}`, sj.CodeTape},
		{`[:]`, sj.CodeTape},
		{`[1,2]]`, sj.CodeTrailingContent},
		{`[1] 2`, sj.CodeTrailingContent},
		{`{} {}`, sj.CodeTrailingContent},
		{`"a" "b"`, sj.CodeTrailingContent},
		{`4 2`, sj.CodeTrailingContent},
		{`[tru]`, sj.CodeTAtom},
		{`[fals]`, sj.CodeFAtom},
		{`[nul]`, sj.CodeNAtom},
		{`{"a":truex}`, sj.CodeTAtom},
		{`tru`, sj.CodeTAtom},
		{`nul`, sj.CodeNAtom},
		{`[01]`, sj.CodeNumber},
		{`[1.]`, sj.CodeNumber},
		{`[-]`, sj.CodeNumber},
		{`{"a":1e}`, sj.CodeNumber},
		{`-`, sj.CodeNumber},
		{`["\x"]`, sj.CodeString},
		{`{"\q":1}`, sj.CodeString},
		{`["\ud800"]`, sj.CodeString},
		{`["\u12"]`, sj.CodeString},
		{`[`, sj.CodeIncompleteArrayOrObject},
		{`{"a"`, sj.CodeIncompleteArrayOrObject},
		{`{"a":1`, sj.CodeIncompleteArrayOrObject},
		{`[1,[2,3]`, sj.CodeIncompleteArrayOrObject},
	}
	p := new(ondemand.Parser)
	for _, tc := range documents {
		requireValidateCode(t, validateText(t, p, tc.text), tc.code, tc.text)
	}
}

func TestOnDemandValidateReadableAfterParity(t *testing.T) {
	p := new(ondemand.Parser)
	doc, err := p.Iterate([]byte(`{"a":[1,2,3],"b":{"c":"text"}}`))
	if err != nil {
		t.Fatal(err)
	}
	if err := doc.Validate(); err != nil {
		t.Fatal(err)
	}
	if err := doc.Validate(); err != nil {
		t.Fatalf("second validate: %v", err)
	}
	b, err := doc.FindField("b")
	if err != nil {
		t.Fatal(err)
	}
	obj, err := b.Object()
	if err != nil {
		t.Fatal(err)
	}
	c, err := obj.FindField("c")
	if err != nil {
		t.Fatal(err)
	}
	if got, err := c.String(); err != nil || got != "text" {
		t.Fatalf("c = %q, %v", got, err)
	}
	// A partly read document is rewound first.
	if err := doc.Validate(); err != nil {
		t.Fatalf("validate after partial read: %v", err)
	}
	a, err := doc.FindField("a")
	if err != nil {
		t.Fatal(err)
	}
	arr, err := a.Array()
	if err != nil {
		t.Fatal(err)
	}
	var sum int64
	for {
		v, ok, err := arr.Next()
		if err != nil {
			t.Fatal(err)
		}
		if !ok {
			break
		}
		n, err := v.Int64()
		if err != nil {
			t.Fatal(err)
		}
		sum += n
	}
	if sum != 6 {
		t.Fatalf("sum = %d, want 6", sum)
	}
}

func TestOnDemandValidateRootScalarAfterParity(t *testing.T) {
	p := new(ondemand.Parser)
	doc, err := p.Iterate([]byte(`1234`))
	if err != nil {
		t.Fatal(err)
	}
	if err := doc.Validate(); err != nil {
		t.Fatal(err)
	}
	if v, err := doc.Int64(); err != nil || v != 1234 {
		t.Fatalf("Int64 = %d, %v", v, err)
	}
}

func TestOnDemandValidateResultForwardingParity(t *testing.T) {
	p := new(ondemand.Parser)
	good, err := p.Iterate([]byte(`[1,{"a":"b"}]`))
	if err != nil {
		t.Fatal(err)
	}
	if err := good.Validate(); err != nil {
		t.Fatal(err)
	}
	bad, err := p.Iterate([]byte(`[1,{"a" "b"}]`))
	if err == nil {
		err = bad.Validate()
	}
	if code := sj.CodeOf(err); code != sj.CodeTape {
		t.Fatalf("bad validate error = %v, want tape error", err)
	}
}

func TestOnDemandValidateGarbagePaddingParity(t *testing.T) {
	// Bytes after a document, inside its padding, may be anything.
	documents := []struct {
		text  string
		valid bool
	}{
		{`[1,2]`, true}, {`{"a":"b"}`, true}, {`["x"]`, true}, {`12`, true}, {`true`, true},
		{`[1,2`, false}, {`{"a":"b"`, false}, {`["x"`, false}, {`[12`, false}, {`[tru`, false},
		{`{"a"`, false}, {`[`, false},
	}
	fills := []byte{'"', '\\', '1', ']', '}', ',', 'e', ' ', 't', 0}
	p := new(ondemand.Parser)
	for _, tc := range documents {
		for _, fill := range fills {
			buf := make([]byte, len(tc.text), len(tc.text)+64)
			copy(buf, tc.text)
			for i := len(buf); i < cap(buf); i++ {
				buf = buf[:i+1]
				buf[i] = fill
			}
			doc, err := p.IteratePadded(buf)
			if err != nil {
				t.Fatalf("%q with padding %q: %v", tc.text, fill, err)
			}
			valid := doc.Validate() == nil
			if valid != tc.valid {
				t.Fatalf("%q with padding %q: valid = %v, want %v", tc.text, fill, valid, tc.valid)
			}
		}
	}
}

// mt19937 reproduces std::mt19937 so randomized cases keep the C++ seed.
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

func nestedText(depth int, leaf string) string {
	var text, closing strings.Builder
	for i := range depth {
		if i%2 == 0 {
			text.WriteByte('[')
			closing.WriteByte(']')
		} else {
			text.WriteString(`{"a":`)
			closing.WriteByte('}')
		}
	}
	text.WriteString(leaf)
	closes := closing.String()
	for i := len(closes) - 1; i >= 0; i-- {
		text.WriteByte(closes[i])
	}
	return text.String()
}

func TestOnDemandValidateNestingLimitParity(t *testing.T) {
	od := new(ondemand.Parser)
	dp := new(dom.Parser)
	base := od.MaxNestingDepth()
	for _, leaf := range []string{"1", "[]", "{}"} {
		for depth := base - 4; depth <= base+4; depth++ {
			text := nestedText(depth, leaf)
			odErr := validateText(t, od, text)
			_, domErr := dp.Parse([]byte(text))
			if sj.CodeOf(odErr) != sj.CodeOf(domErr) {
				t.Fatalf("depth %d leaf %q: validate = %v, dom = %v", depth, leaf, odErr, domErr)
			}
		}
	}
}

func TestOnDemandValidateEmptyContainersDepthOneParity(t *testing.T) {
	od := new(ondemand.Parser)
	od.Allocate(1000, 1)
	dp := new(dom.Parser)
	dp.Allocate(1000, 1)
	for _, text := range []string{"[]", "{}", " [ ] ", "[1]", `{"a":1}`, "[[]]"} {
		odErr := validateText(t, od, text)
		_, domErr := dp.Parse([]byte(text))
		if sj.CodeOf(odErr) != sj.CodeOf(domErr) {
			t.Fatalf("%q: validate = %v, dom = %v", text, odErr, domErr)
		}
	}
	for _, text := range []string{"[]", "{}"} {
		if err := validateText(t, od, text); err != nil {
			t.Fatalf("%q: %v", text, err)
		}
	}
}

func TestOnDemandValidateDeepNestingParity(t *testing.T) {
	od := new(ondemand.Parser)
	od.Allocate(1000000, 5000)
	// Past the depth kept on the stack: the validator moves to the heap.
	if err := validateText(t, od, nestedText(3000, "1")); err != nil {
		t.Fatalf("depth 3000: %v", err)
	}
	requireValidateCode(
		t,
		validateText(t, od, nestedText(3000, "1")+"]"),
		sj.CodeTrailingContent,
		"depth 3000 extra",
	)
	requireValidateCode(t, validateText(t, od, nestedText(5001, "1")), sj.CodeDepth, "depth 5001")
}

func TestOnDemandValidateHeapDepthTwiceParity(t *testing.T) {
	dp := new(dom.Parser)
	odDefault := new(ondemand.Parser).MaxNestingDepth()
	for _, maxDepth := range []int{odDefault, 5000} {
		od := new(ondemand.Parser)
		od.Allocate(1000000, maxDepth)
		dp.Allocate(1000000, maxDepth)
		for _, middle := range []string{
			`[[]],{"k":[],"x":1}`, `[[]],{"k":[],1]`,
			`{"k":[]},[[],1]`, `{"k":[]},[[],"x":1]`,
		} {
			text := strings.Repeat("[", 1022) + middle + strings.Repeat("]", 1022)
			odErr := validateText(t, od, text)
			_, domErr := dp.Parse([]byte(text))
			if sj.CodeOf(odErr) != sj.CodeOf(domErr) {
				t.Fatalf(
					"maxDepth %d middle %q: validate = %v, dom = %v",
					maxDepth,
					middle,
					odErr,
					domErr,
				)
			}
		}
	}
}

func TestOnDemandValidateStreamDocumentsParity(t *testing.T) {
	p := new(ondemand.Parser)
	stream := p.IterateMany([]byte(`{"a":[1,2]} [3,"x"] 4 "five" {"b":null}`))
	count := 0
	for {
		doc, err := stream.Next()
		if err != nil {
			break
		}
		if err := doc.Validate(); err != nil {
			t.Fatalf("document %d: %v", count, err)
		}
		count++
	}
	if count != 5 {
		t.Fatalf("documents = %d, want 5", count)
	}
}

func TestOnDemandValidateStreamReferencesParity(t *testing.T) {
	p := new(ondemand.Parser)
	stream := p.IterateMany([]byte(`{"a":[1,2]} [3,"\x"] 4 [1e999] {"b":null}`))
	want := []sj.Code{codeSuccess, sj.CodeString, codeSuccess, sj.CodeNumber, codeSuccess}
	count := 0
	for {
		doc, err := stream.Next()
		if err != nil {
			break
		}
		if count >= len(want) {
			t.Fatalf("extra document %d", count)
		}
		// Next may defer a malformed document to Validate, or report it
		// directly. Both forms are the document's error.
		code := sj.CodeOf(doc.Validate())
		if code != want[count] {
			t.Fatalf("document %d validate = %v, want code %v", count, code, want[count])
		}
		count++
	}
	if count != len(want) {
		t.Fatalf("documents = %d, want %d", count, len(want))
	}
}

func TestOnDemandValidateNumbersMatchGetDoubleParity(t *testing.T) {
	numbers := []string{
		"0", "-0", "7", "-7", "0.5", "-0.5", "1e5", "1E+5", "1e-5", "01", "-01", "1.", ".5", "1e",
		"1e+", "1.5e", "--1", "+1", "1x", "1.5x", "1e5x", "1e99", "1e100", "-1e99", "9e307",
		"1.7976931348623157e308", "1.7976931348623159e308", "1e308", "1e309", "-1e309", "1e-400",
		"4.9e-324", "0e999999", "1e0000000000000000000005", "12345678901234567890123",
		"0." + strings.Repeat("0", 400) + "1",
	}
	for _, digits := range []int{199, 200, 201, 299, 300, 301, 308, 309, 310} {
		for _, digit := range []byte{'1', '9'} {
			integer := strings.Repeat(string(digit), digits)
			for _, tail := range []string{"", ".5", "e9", "e99", "e-99", ".5e99", "e100"} {
				numbers = append(numbers, integer+tail, "-"+integer+tail)
			}
		}
	}
	p := new(ondemand.Parser)
	for _, number := range numbers {
		text := "[" + number + "]"
		doc, err := p.Iterate([]byte(text))
		if err != nil {
			t.Fatalf("%q: %v", number, err)
		}
		arr, err := doc.Root().Array()
		if err != nil {
			t.Fatalf("%q: array: %v", number, err)
		}
		val, err := arr.At(0)
		if err != nil {
			t.Fatalf("%q: at: %v", number, err)
		}
		_, getErr := val.Float64()
		want := codeSuccess
		if getErr != nil {
			want = sj.CodeNumber
		}
		// A value that cannot start a number is not a scalar at all.
		if want == sj.CodeNumber && number[0] != '-' && (number[0] < '0' || number[0] > '9') {
			want = sj.CodeTape
		}
		if got := sj.CodeOf(validateText(t, p, text)); got != want {
			t.Fatalf("validate(%q) = %v, get_double = %v", number, got, getErr)
		}
	}
}

func TestOnDemandValidateAgreesWithDOMParity(t *testing.T) {
	seeds := []string{
		`{"a":[1,2,{"b":"x\n\u00e9"}],"c":true,"d":null,"e":-1.5e3,"f":{}}`,
		`[[1,[2,[3,[]]]],{"k":"v","w":[true,false,null]},"s\"t",0.5,-0,1e10]`,
		`{"key":[{"k1":"v1"},{"k1":"v1"},{"k1":"v1"}]}`,
		`{"A\n":"\\","":[],"x":{"y":{"z":[[[[{}]]]]}}}`,
		`"a string"`, "123.25", "true", "false", "null", "[]", "{}",
	}
	const alphabet = "{}[],:\"\\ 0123456789-+.eEtrufalsn"
	gen := newMT19937(1234)
	p := new(ondemand.Parser)
	dp := new(dom.Parser)
	valid := 0
	for range 20000 {
		text := []byte(seeds[gen.next()%uint32(len(seeds))])
		edits := gen.next() % 4
		for e := uint32(0); e < edits && len(text) > 0; e++ {
			at := gen.next() % uint32(len(text))
			c := alphabet[gen.next()%uint32(len(alphabet))]
			switch gen.next() % 4 {
			case 0:
				text[at] = c
			case 1:
				text = append(text[:at], text[at+1:]...)
			case 2:
				text = append(text[:at], append([]byte{c}, text[at:]...)...)
			default:
				text = text[:at]
			}
		}
		_, domErr := dp.Parse(text)
		doc, odErr := p.Iterate(text)
		if odErr == nil {
			odErr = doc.Validate()
		}
		if (odErr != nil) != (domErr != nil) {
			t.Fatalf("[%s] validate: %v dom: %v", text, odErr, domErr)
		}
		if odErr == nil {
			valid++
		}
	}
	t.Logf("%d valid documents out of 20000", valid)
}
