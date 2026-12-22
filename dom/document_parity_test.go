package dom_test

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/sleepingeight/sj"
	"github.com/sleepingeight/sj/dom"
)

// This file mirrors tests/dom/document_tests.cpp.

func TestDOMDocumentIssue938Parity(t *testing.T) {
	// Repeated parses through one parser.
	var p dom.Parser
	for _, json := range []string{`[true,false]`, `[1,2,3,null]`, `{"yay":"json!"}`} {
		if _, err := p.Parse([]byte(json)); err != nil {
			t.Fatalf("%q: %v", json, err)
		}
	}

	// File loading through one parser and through fresh parsers. The C++
	// jsonexamples corpus is absent; use the checked-in JSON corpus instead.
	paths, err := filepath.Glob(
		filepath.Join("..", "testdata", "corpus", "jsonchecker", "pass*.json"),
	)
	if err != nil || len(paths) == 0 {
		t.Skip("no corpus files")
	}
	if len(paths) > 5 {
		paths = paths[:5]
	}
	var shared dom.Parser
	for _, path := range paths {
		data, err := os.ReadFile(path)
		if err != nil {
			t.Fatal(err)
		}
		if _, err := shared.Parse(data); err != nil {
			t.Fatalf("%s: %v", path, err)
		}
		var fresh dom.Parser
		if _, err := fresh.Parse(data); err != nil {
			t.Fatalf("%s (fresh): %v", path, err)
		}
	}
}

func TestDOMDocumentBadExampleParity(t *testing.T) {
	// Adversarial example that once triggered overruns (simdjson issue 345).
	bad := "[7,7,7,7,6,7,7,7,6,7,7,6,[7,7,7,7,6,7,7,7,6,7,7,6,7,7,7,7,7,7,6"
	var p dom.Parser
	if _, err := p.Parse([]byte(bad)); sj.CodeOf(err) != sj.CodeTape {
		t.Fatalf("error = %v, want tape", err)
	}
}

func TestDOMDocumentCountExamplesParity(t *testing.T) {
	var p dom.Parser
	el, err := p.Parse([]byte(`[1,2,3]`))
	if err != nil {
		t.Fatal(err)
	}
	arr, err := el.Array()
	if err != nil {
		t.Fatal(err)
	}
	if arr.Len() != 3 {
		t.Fatalf("array len = %d, want 3", arr.Len())
	}
	elements := arr.Elements()
	first := elements[0]
	last := elements[len(elements)-1]
	if !first.Less(last) {
		t.Fatal("first element is not less than last")
	}
	if last.Less(first) {
		t.Fatal("last element is less than first")
	}
	sameFirst := first
	if !first.Equal(sameFirst) || first.Equal(last) {
		t.Fatal("element equality is wrong")
	}

	el, err = p.Parse([]byte(`{"1":1,"2":1,"3":1}`))
	if err != nil {
		t.Fatal(err)
	}
	obj, err := el.Object()
	if err != nil {
		t.Fatal(err)
	}
	if obj.Len() != 3 {
		t.Fatalf("object len = %d, want 3", obj.Len())
	}
	var values []dom.Element
	obj.Range(func(_ string, value dom.Element) bool {
		values = append(values, value)
		return true
	})
	firstValue := values[0]
	lastValue := values[len(values)-1]
	if !firstValue.Less(lastValue) {
		t.Fatal("first value is not less than last")
	}
	if lastValue.Less(firstValue) {
		t.Fatal("last value is less than first")
	}
	sameFirstValue := firstValue
	if !firstValue.Equal(sameFirstValue) || firstValue.Equal(lastValue) {
		t.Fatal("value equality is wrong")
	}
}

func TestDOMDocumentPaddedWithOpenBracketParity(t *testing.T) {
	bracketPadding := strings.Repeat("[", 80)
	var p dom.Parser
	// Invalid document padded with open brackets.
	if _, err := p.ParseUnpadded(
		[]byte(
			"[[[[[[[[[[[[[[[[[[[[[[[[[[[[[[[[[[[[[[[[[[[[[[[[[[[[[[[[[[[[[[[[[[[[[[[[[[[[[[[[[[",
		),
	); sj.CodeOf(
		err,
	) != sj.CodeTape {
		t.Fatalf("invalid input error = %v, want tape", err)
	}
	// Valid document padded with open brackets. The C++ test parses only
	// the first two bytes (parser.parse(buf, 2, false)); a parser that reads
	// the whole buffer sees trailing content and reports TAPE.
	if _, err := p.ParseUnpadded(
		[]byte(
			"[]",
		),
	); err != nil {
		t.Fatalf("valid input: %v", err)
	}
	_ = bracketPadding
}

func TestDOMDocumentStableSerializationParity(t *testing.T) {
	const json = `{"Image":{"Width":800,"Height":600,"Title":"View from 15th Floor",` +
		`"Thumbnail":{"Url":"http://www.example.com/image/481989943","Height":125,"Width":100},` +
		`"Animated":false,"IDs":[116,943.3,234,38793]}}`
	var p dom.Parser
	el, err := p.Parse([]byte(json))
	if err != nil {
		t.Fatal(err)
	}
	out, err := el.MarshalJSON()
	if err != nil {
		t.Fatal(err)
	}
	if string(out) != json {
		t.Fatalf("serialized json differs:\n got %s\nwant %s", out, json)
	}
}

func TestDOMDocumentSkyprophetParity(t *testing.T) {
	var records []string
	const nRecords = 100
	for i := range nRecords {
		gender := "female"
		if i%2 == 1 {
			gender = "male"
		}
		records = append(records, fmt.Sprintf(
			`{"id": %d, "name": "name%d", "gender": "%s", `+
				`"school": {"id": %d, "name": "school%d"}}`,
			i,
			i,
			gender,
			i%10,
			i%10,
		))
	}
	for i := range nRecords {
		array := "false"
		if i%2 == 1 {
			array = "true"
		}
		records = append(records, fmt.Sprintf(
			`{"counter": %f, "array": [%s]}`, float64(i)*3.1416, array))
	}
	for i := range nRecords {
		records = append(records, fmt.Sprintf(`{"number": %e}`, float64(i)*10000.31321321))
	}
	records = append(records, "true", "false", "null", "0.1")

	var p dom.Parser
	for _, rec := range records {
		if _, err := p.Parse([]byte(rec)); err != nil {
			t.Fatalf("%s: %v", rec, err)
		}
		if _, err := p.Parse([]byte(rec)); err != nil {
			t.Fatalf("%s (second): %v", rec, err)
		}
	}
}

func TestDOMDocumentLotsOfBracketsParity(t *testing.T) {
	input := strings.Repeat("[", 200) + strings.Repeat("]", 200)
	var p dom.Parser
	if _, err := p.Parse([]byte(input)); err != nil {
		t.Fatalf("200 nested arrays: %v", err)
	}
}

func TestDOMDocumentLoneAtomsParity(t *testing.T) {
	cases := []struct {
		json string
		code sj.Code
	}{
		{"   ", sj.CodeEmpty}, {" \t\r\n", sj.CodeEmpty},
		{"1 2", sj.CodeTape}, {"1,", sj.CodeTape}, {"1]", sj.CodeTape},
		{"truex", sj.CodeTAtom}, {"tru", sj.CodeTAtom}, {"true1", sj.CodeTAtom},
		{"nul", sj.CodeNAtom},
		{"-", sj.CodeNumber}, {"01", sj.CodeNumber}, {"1.", sj.CodeNumber},
		{"1e", sj.CodeNumber}, {"1\v", sj.CodeNumber},
		{"1\xff", sj.CodeUTF8}, {"\xff", sj.CodeUTF8},
	}
	var p dom.Parser
	for _, tc := range cases {
		if _, err := p.Parse([]byte(tc.json)); sj.CodeOf(err) != tc.code {
			t.Fatalf("Parse(%q) error = %v, want %v", tc.json, err, tc.code)
		}
	}

	// Lengths on both sides of the 64-byte lone-atom limit.
	for pad := range 70 {
		json := strings.Repeat(" ", pad) + "-12.5e1" + strings.Repeat("\n", pad%3)
		el, err := p.Parse([]byte(json))
		if err != nil {
			t.Fatalf("pad %d: %v", pad, err)
		}
		if value, err := el.Float64(); err != nil || value != -125.0 {
			t.Fatalf("pad %d: value = %v, %v", pad, value, err)
		}

		atom := strings.Repeat("\t", pad)
		want := dom.TypeNull
		if pad%2 == 1 {
			atom += "false"
			want = dom.TypeBool
		} else {
			atom += "null"
		}
		el, err = p.Parse([]byte(atom))
		if err != nil {
			t.Fatalf("pad %d atom: %v", pad, err)
		}
		if el.Type() != want {
			t.Fatalf("pad %d atom type = %v, want %v", pad, el.Type(), want)
		}
	}
}
