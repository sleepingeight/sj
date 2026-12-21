package ondemand

import (
	"errors"
	"testing"

	"github.com/sleepingeight/sj"
)

func TestOnDemandValidateGrammar(t *testing.T) {
	valid := []string{
		`{"a":[1,2,{"b":"x"}],"c":true,"d":false,"e":null}`,
		`[]`, `{}`, `[[[[]]]]`, `[{},[],{"a":{}}]`,
		`"a root string"`, `42`, `-1.25`, `true`, `false`, `null`,
		`[123456789012345678901234567890]`,
		`{"a":1,"a":2}`,
	}
	for _, input := range valid {
		doc, _ := parseODForTest(t, input, 0)
		for i := range 2 {
			if err := doc.Validate(); err != nil {
				t.Errorf("Validate(%q) #%d: %v", input, i+1, err)
			}
		}
	}

	invalid := []struct {
		input string
		code  sj.Code
	}{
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
		{`[1,]`, sj.CodeTape},
		{`{"a":1,}`, sj.CodeTape},
		{`[1,2]]`, sj.CodeTrailingContent},
		{`[1] 2`, sj.CodeTrailingContent},
		{`{} {}`, sj.CodeTrailingContent},
		{`"a" "b"`, sj.CodeTrailingContent},
		{`4 2`, sj.CodeTrailingContent},
		{`[tru]`, sj.CodeTAtom},
		{`[fals]`, sj.CodeFAtom},
		{`[nul]`, sj.CodeNAtom},
		{`{"a":truex}`, sj.CodeTAtom},
		{`true_`, sj.CodeTAtom},
		{`[01]`, sj.CodeNumber},
		{`[1x]`, sj.CodeNumber},
		{`[1.]`, sj.CodeNumber},
		{`[-]`, sj.CodeNumber},
		{`{"a":1e}`, sj.CodeNumber},
		{`["\x"]`, sj.CodeString},
		{`{"\q":1}`, sj.CodeString},
		{`["\ud800"]`, sj.CodeString},
		{`["\u12"]`, sj.CodeString},
		{`[`, sj.CodeIncompleteArrayOrObject},
		{`{"a":1`, sj.CodeIncompleteArrayOrObject},
	}
	for _, tc := range invalid {
		doc, _ := parseODForTest(t, tc.input, 0)
		err := doc.Validate()
		if err == nil || sj.CodeOf(err) != tc.code {
			t.Errorf("Validate(%q) error=%v, want code %v", tc.input, err, tc.code)
		}
		if e, ok := errors.AsType[*sj.Error](err); !ok || e.Offset < 0 {
			t.Errorf("Validate(%q) error lacks offset: %v", tc.input, err)
		}
	}
	for _, tc := range []struct {
		input  string
		code   sj.Code
		offset int64
	}{
		{`[1,]`, sj.CodeTape, 3},
		{`{"a":1,}`, sj.CodeTape, 7},
		{`{"\q":1}`, sj.CodeString, 2},
	} {
		doc, _ := parseODForTest(t, tc.input, 0)
		err := doc.Validate()
		if !errorHasOffset(err, tc.code, tc.offset) {
			t.Errorf("Validate(%q) = %v, want %v at %d", tc.input, err,
				tc.code, tc.offset)
		}
	}
}

func errorHasOffset(err error, code sj.Code, offset int64) bool {
	if err == nil || sj.CodeOf(err) != code {
		return false
	}
	e, ok := errors.AsType[*sj.Error](err)
	return ok && e.Offset == offset
}

func TestOnDemandValidateLeavesDocumentReadable(t *testing.T) {
	const input = `{"plain":"text","escaped":"caf\u00e9","key\u0000":"\u0000"}`
	doc, _ := parseODForTest(t, input, 0)
	if err := doc.Validate(); err != nil {
		t.Fatal(err)
	}
	if err := doc.Validate(); err != nil {
		t.Fatal(err)
	}
	value, err := doc.FindField("escaped")
	if err != nil {
		t.Fatal(err)
	}
	if got, err := value.String(); err != nil || got != "café" {
		t.Fatalf("decoded value = %q, %v", got, err)
	}
}

func TestOnDemandValidateDepthAndFatalState(t *testing.T) {
	doc, it := parseODForTest(t, `{"a":{"b":1}}`, 1)
	err := doc.Validate()
	if sj.CodeOf(err) != sj.CodeDepth {
		t.Fatalf("depth Validate err = %v, want depth", err)
	}
	if !it.isDead() || doc.IsAlive() || doc.Root().CurrentDepth() != 0 {
		t.Fatalf("fatal validation did not kill document: dead=%v alive=%v depth=%d",
			it.isDead(), doc.IsAlive(), doc.Root().CurrentDepth())
	}
	if err := doc.Rewind(); sj.CodeOf(err) != sj.CodeTape {
		t.Fatalf("Rewind on dead doc = %v, want tape", err)
	}

	// Nonfatal code errors do not kill the document.
	doc, it = parseODForTest(t, `["\q"]`, 0)
	if err := doc.Validate(); sj.CodeOf(err) != sj.CodeString {
		t.Fatalf("escape Validate err = %v, want string", err)
	}
	if it.isDead() {
		t.Fatal("nonfatal string validation error marked iterator dead")
	}
	var zero Value
	if err := zero.Validate(); sj.CodeOf(err) != sj.CodeIncompleteArrayOrObject {
		t.Fatalf("zero Validate err = %v", err)
	}
}

func TestOnDemandCountingAPIs(t *testing.T) {
	doc, _ := parseODForTest(t, `{"a":1,"b":[1,2,3],"c":{"x":1,"y":2}}`, 0)
	root, err := doc.Root().Object()
	if err != nil {
		t.Fatal(err)
	}
	if n, err := root.CountFields(); err != nil || n != 3 {
		t.Fatalf("CountFields = %d, %v; want 3", n, err)
	}
	doc, _ = parseODForTest(t, `{"a":1,}`, 0)
	root, _ = doc.Root().Object()
	if n, err := root.CountFields(); err != nil || n != 1 {
		t.Fatalf("trailing comma CountFields = %d, %v", n, err)
	}
	doc, _ = parseODForTest(t, `{"a":1`, 0)
	root, _ = doc.Root().Object()
	if _, err := root.CountFields(); sj.CodeOf(err) != sj.CodeIncompleteArrayOrObject {
		t.Fatalf("incomplete CountFields err=%v", err)
	}
	doc, _ = parseODForTest(t, `[1,2,{"a":3},]`, 0)
	arr, _ := doc.Root().Array()
	if n, err := arr.CountElements(); err != nil || n != 3 {
		t.Fatalf("CountElements = %d, %v", n, err)
	}
}

func TestOnDemandValidateAllocations(t *testing.T) {
	doc, _ := parseODForTest(t, `{"a":[1,2.5,"caf\u00e9",{"b":true}],"c":null}`, 0)
	if err := doc.Validate(); err != nil {
		t.Fatal(err)
	}
	allocs := testing.AllocsPerRun(1, func() {
		if err := doc.Validate(); err != nil {
			t.Fatal(err)
		}
	})
	if allocs != 0 {
		t.Fatalf("warm Validate allocations = %.2f, want 0", allocs)
	}
}

func TestOnDemandCountMalformedAndCursorState(t *testing.T) {
	for _, tc := range []struct {
		input string
		code  sj.Code
	}{
		{`{"a"`, sj.CodeIncompleteArrayOrObject},
		{`{"a":1,"b"`, sj.CodeIncompleteArrayOrObject},
		{`{"a":1 "b":2}`, sj.CodeTape},
		{`{"a" 1}`, sj.CodeTape},
		{`{"a":}`, sj.CodeTape},
	} {
		doc, it := parseODForTest(t, tc.input, 0)
		obj, err := doc.Root().Object()
		if err != nil {
			t.Fatalf("%q Object: %v", tc.input, err)
		}
		if _, err := obj.CountFields(); sj.CodeOf(err) != tc.code {
			t.Errorf("%q CountFields error=%v, want %v", tc.input, err, tc.code)
		}
		if !it.isDead() || doc.IsAlive() {
			t.Errorf("%q fatal CountFields left document alive", tc.input)
		}
		if err := doc.Rewind(); sj.CodeOf(err) != sj.CodeTape {
			t.Errorf("%q Rewind after fatal CountFields = %v", tc.input, err)
		}
	}

	for _, tc := range []struct {
		input string
		code  sj.Code
	}{
		{`[1`, sj.CodeIncompleteArrayOrObject},
		{`[1 2]`, sj.CodeTape},
		{`[,1]`, sj.CodeTape},
		{`[1,,2]`, sj.CodeTape},
	} {
		doc, it := parseODForTest(t, tc.input, 0)
		arr, err := doc.Root().Array()
		if err != nil {
			t.Fatalf("%q Array: %v", tc.input, err)
		}
		if _, err := arr.CountElements(); sj.CodeOf(err) != tc.code {
			t.Errorf("%q CountElements error=%v, want %v", tc.input, err, tc.code)
		}
		if !it.isDead() || doc.IsAlive() {
			t.Errorf("%q fatal CountElements left document alive", tc.input)
		}
	}

	doc, _ := parseODForTest(t, `{"a":1,"a":2,"b":3}`, 0)
	obj, _ := doc.Root().Object()
	if n, err := obj.CountFields(); err != nil || n != 3 {
		t.Fatalf("duplicate-key CountFields = %d, %v", n, err)
	}
	// CountFields does not move an existing ordered cursor.
	doc, _ = parseODForTest(t, `{"a":1,"b":2}`, 0)
	obj, _ = doc.Root().Object()
	if _, err := obj.FindField("a"); err != nil {
		t.Fatal(err)
	}
	if n, err := obj.CountFields(); err != nil || n != 2 {
		t.Fatalf("CountFields with cursor = %d, %v", n, err)
	}
	if v, err := obj.FindField("b"); err != nil {
		t.Fatalf("FindField b after CountFields: %v", err)
	} else if n, err := v.Int64(); err != nil || n != 2 {
		t.Fatalf("FindField b = %d, %v", n, err)
	}
	// CountElements does not move the array cursor.
	doc, _ = parseODForTest(t, `[1,2]`, 0)
	arr, _ := doc.Root().Array()
	if n, err := arr.CountElements(); err != nil || n != 2 {
		t.Fatalf("CountElements = %d, %v", n, err)
	}
	if v, ok, err := arr.Next(); err != nil || !ok {
		t.Fatalf("Next after CountElements ok=%v err=%v", ok, err)
	} else if n, err := v.Int64(); err != nil || n != 1 {
		t.Fatalf("Next after CountElements = %d, %v", n, err)
	}

	var zeroObject Object
	if _, err := zeroObject.CountFields(); sj.CodeOf(err) != sj.CodeIncorrectType {
		t.Fatalf("zero Object CountFields err = %v", err)
	}
	var zeroDocument Document
	if err := zeroDocument.Validate(); sj.CodeOf(err) != sj.CodeIncompleteArrayOrObject {
		t.Fatalf("zero Document Validate err = %v", err)
	}
}
