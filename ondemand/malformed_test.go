package ondemand_test

import (
	"strings"
	"testing"

	"github.com/sleepingeight/sj"
	"github.com/sleepingeight/sj/ondemand"
)

func TestOnDemandMalformedRootValues(t *testing.T) {
	tape := []string{"xyz", "]", "}", ",", ":", "[x]", `{"x":z}`}
	for _, input := range tape {
		t.Run("tape_"+input, func(t *testing.T) {
			var parser ondemand.Parser
			doc, err := parser.Iterate([]byte(input))
			if err == nil {
				err = doc.Validate()
			}
			if err == nil || sj.CodeOf(err) != sj.CodeTape {
				t.Fatalf("Validate(%q) error=%v, want tape error", input, err)
			}
		})
	}
	for _, input := range []string{"12x", "1e", "-"} {
		t.Run("number_"+input, func(t *testing.T) {
			var parser ondemand.Parser
			doc, err := parser.Iterate([]byte(input))
			if err == nil {
				err = doc.Validate()
			}
			if err == nil || sj.CodeOf(err) != sj.CodeNumber {
				t.Fatalf("Validate(%q) error=%v, want number error", input, err)
			}
		})
	}
}

func TestOnDemandMalformedContainerValidation(t *testing.T) {
	for _, tc := range []struct {
		name   string
		input  string
		offset int64
	}{
		{"missing value", `{"ok":1,"bad":}`, 14},
		{"missing comma object", `{"a":1 "b":2}`, 7},
		{"missing comma array", `[1 2]`, 3},
		{"mismatched brackets", `{"a":[1,2}`, 9},
		{"trailing comma array", `[1,]`, 3},
		{"trailing comma object", `{"a":1,}`, 7},
		{"colon instead of comma", `{"a":1 :2}`, 7},
	} {
		t.Run(tc.name, func(t *testing.T) {
			var parser ondemand.Parser
			doc, err := parser.Iterate([]byte(tc.input))
			if err != nil {
				t.Fatalf("Iterate(%q): %v", tc.input, err)
			}
			if err := doc.Validate(); !odErrorHas(err, sj.CodeTape, tc.offset) {
				t.Fatalf("Validate(%q) error=%v, want tape at %d",
					tc.input, err, tc.offset)
			}
			if doc.IsAlive() {
				t.Fatalf("Validate(%q) left document alive", tc.input)
			}
			if err := doc.Rewind(); sj.CodeOf(err) != sj.CodeTape {
				t.Fatalf("Rewind(%q) error=%v, want tape", tc.input, err)
			}
			// A fatal validation error remains sticky on later Validate calls.
			if err := doc.Validate(); sj.CodeOf(err) != sj.CodeTape {
				t.Fatalf("second Validate(%q) error=%v, want tape", tc.input, err)
			}
		})
	}
}

func TestOnDemandMalformedPartialTraversal(t *testing.T) {
	t.Run("object missing value", func(t *testing.T) {
		var parser ondemand.Parser
		doc, err := parser.Iterate([]byte(`{"ok":1,"bad":}`))
		if err != nil {
			t.Fatal(err)
		}
		okValue, err := doc.FindField("ok")
		if err != nil {
			t.Fatal(err)
		}
		if n, err := okValue.Int64(); err != nil || n != 1 {
			t.Fatalf("ok=%d, %v; want 1", n, err)
		}
		if err := doc.Validate(); !odErrorHas(err, sj.CodeTape, 14) {
			t.Fatalf("Validate error=%v, want tape at 14", err)
		}
		if doc.IsAlive() {
			t.Fatal("fatal validation left document alive")
		}
	})
	t.Run("object missing comma", func(t *testing.T) {
		var parser ondemand.Parser
		doc, err := parser.Iterate([]byte(`{"a":1 "b":2}`))
		if err != nil {
			t.Fatal(err)
		}
		a, err := doc.FindField("a")
		if err != nil {
			t.Fatal(err)
		}
		if n, err := a.Int64(); err != nil || n != 1 {
			t.Fatalf("a=%d, %v; want 1", n, err)
		}
		if err := doc.Validate(); sj.CodeOf(err) != sj.CodeTape {
			t.Fatalf("Validate error=%v, want tape", err)
		}
	})
	t.Run("array missing comma", func(t *testing.T) {
		var parser ondemand.Parser
		doc, err := parser.Iterate([]byte(`[1 2]`))
		if err != nil {
			t.Fatal(err)
		}
		array, err := doc.Root().Array()
		if err != nil {
			t.Fatal(err)
		}
		for _, want := range []int64{1, 2} {
			value, ok, err := array.Next()
			if err != nil || !ok {
				t.Fatalf("Next ok=%v err=%v", ok, err)
			}
			if got, err := value.Int64(); err != nil || got != want {
				t.Fatalf("element=%d, %v; want %d", got, err, want)
			}
		}
		if err := doc.Validate(); sj.CodeOf(err) != sj.CodeTape {
			t.Fatalf("Validate error=%v, want tape", err)
		}
	})
	t.Run("truncated nested array", func(t *testing.T) {
		var parser ondemand.Parser
		doc, err := parser.Iterate([]byte(`{"a":[1,2`))
		if err != nil {
			t.Fatal(err)
		}
		av, err := doc.FindField("a")
		if err != nil {
			t.Fatal(err)
		}
		array, err := av.Array()
		if err != nil {
			t.Fatal(err)
		}
		for _, want := range []int64{1, 2} {
			value, ok, err := array.Next()
			if err != nil || !ok {
				t.Fatalf("Next ok=%v err=%v", ok, err)
			}
			if got, err := value.Int64(); err != nil || got != want {
				t.Fatalf("element=%d, %v; want %d", got, err, want)
			}
		}
		if _, ok, err := array.Next(); ok || sj.CodeOf(err) != sj.CodeIncompleteArrayOrObject {
			t.Fatalf("truncated Next ok=%v err=%v, want incomplete", ok, err)
		}
		if err := doc.Validate(); !odErrorHas(err, sj.CodeIncompleteArrayOrObject, 9) {
			t.Fatalf("Validate error=%v, want incomplete at 9", err)
		}
		if doc.IsAlive() {
			t.Fatal("incomplete validation left document alive")
		}
	})
}

func TestOnDemandMalformedStringAndNumberAccessors(t *testing.T) {
	t.Run("invalid escape value", func(t *testing.T) {
		var parser ondemand.Parser
		doc, err := parser.Iterate([]byte(`{"a":"\q"}`))
		if err != nil {
			t.Fatal(err)
		}
		av, err := doc.FindField("a")
		if err != nil {
			t.Fatal(err)
		}
		if _, err := av.String(); !odErrorHas(err, sj.CodeString, 6) {
			t.Fatalf("String error=%v, want string at 6", err)
		}
		if !doc.IsAlive() {
			t.Fatal("nonfatal string error killed document")
		}
		if err := doc.Rewind(); err != nil {
			t.Fatalf("Rewind after string error: %v", err)
		}
		if err := doc.Validate(); !odErrorHas(err, sj.CodeString, 6) {
			t.Fatalf("Validate error=%v, want string at 6", err)
		}
	})
	t.Run("invalid escape key", func(t *testing.T) {
		var parser ondemand.Parser
		doc, err := parser.Iterate([]byte(`{"\q":1}`))
		if err != nil {
			t.Fatal(err)
		}
		object, err := doc.Root().Object()
		if err != nil {
			t.Fatal(err)
		}
		field, ok, err := object.Next()
		if err != nil || !ok {
			t.Fatalf("Next ok=%v err=%v", ok, err)
		}
		if _, err := field.UnescapedKey(); !odErrorHas(err, sj.CodeString, 2) {
			t.Fatalf("UnescapedKey error=%v, want string at 2", err)
		}
		if !doc.IsAlive() {
			t.Fatal("nonfatal key error killed document")
		}
		if err := doc.Rewind(); err != nil {
			t.Fatalf("Rewind after key error: %v", err)
		}
		if err := doc.Validate(); !odErrorHas(err, sj.CodeString, 2) {
			t.Fatalf("Validate error=%v, want string at 2", err)
		}
	})
	t.Run("bad number", func(t *testing.T) {
		var parser ondemand.Parser
		doc, err := parser.Iterate([]byte(`{"a":01}`))
		if err != nil {
			t.Fatal(err)
		}
		av, err := doc.FindField("a")
		if err != nil {
			t.Fatal(err)
		}
		if _, err := av.Int64(); !odErrorHas(err, sj.CodeNumber, 5) {
			t.Fatalf("Int64 error=%v, want number at 5", err)
		}
		if err := doc.Validate(); !odErrorHas(err, sj.CodeNumber, 5) {
			t.Fatalf("Validate error=%v, want number at 5", err)
		}
		if !doc.IsAlive() {
			t.Fatal("nonfatal number error killed document")
		}
	})
	t.Run("malformed pointers on valid document", func(t *testing.T) {
		var parser ondemand.Parser
		doc, err := parser.Iterate([]byte(`{"a":[1,2],"s":"x"}`))
		if err != nil {
			t.Fatal(err)
		}
		for _, tc := range []struct {
			pointer string
			code    sj.Code
		}{
			{"/a/x", sj.CodeIncorrectType},
			{"/a/0/x", sj.CodeNoSuchField},
			{"/a/~2", sj.CodeIncorrectType},
			{"/missing/~2", sj.CodeNoSuchField},
			{"/s/0", sj.CodeNoSuchField},
		} {
			if _, err := doc.Root().AtPointer(tc.pointer); sj.CodeOf(err) != tc.code {
				t.Errorf("AtPointer(%q) error=%v, want %v", tc.pointer, err, tc.code)
			}
		}
	})
}

func TestOnDemandValidateNumericOverflowParity(t *testing.T) {
	for _, tc := range []struct {
		input  string
		offset int64
	}{
		{`1e+1111`, 0},
		{`[1e+1111]`, 1},
		{`-1e309`, 0},
		{`[1e999999999999999999999]`, 1},
	} {
		var parser ondemand.Parser
		doc, err := parser.Iterate([]byte(tc.input))
		if err != nil {
			t.Fatalf("Iterate(%q): %v", tc.input, err)
		}
		if err := doc.Validate(); !odErrorHas(err, sj.CodeNumber, tc.offset) {
			t.Errorf("Validate(%q) error=%v, want number at %d",
				tc.input, err, tc.offset)
		}
	}
	pow308 := "1" + strings.Repeat("0", 308)
	pow309 := "1" + strings.Repeat("0", 309)
	for _, tc := range []struct {
		input  string
		offset int64
	}{
		{pow309, 0},
		{"-" + pow309, 0},
		{"[" + pow309 + "]", 1},
		{strings.Repeat("9", 309), 0},
	} {
		var parser ondemand.Parser
		doc, err := parser.Iterate([]byte(tc.input))
		if err != nil {
			t.Fatalf("Iterate(huge int): %v", err)
		}
		if err := doc.Validate(); !odErrorHas(err, sj.CodeNumber, tc.offset) {
			t.Errorf("Validate(huge int len=%d) error=%v, want number at %d",
				len(tc.input), err, tc.offset)
		}
	}
	for _, input := range []string{
		pow308,
		`0e9999999999999999999999999999`,
		`18446744073709551616`,
		`[123456789012345678901234567890]`,
	} {
		var parser ondemand.Parser
		doc, err := parser.Iterate([]byte(input))
		if err != nil {
			t.Fatalf("Iterate(%q): %v", input, err)
		}
		if err := doc.Validate(); err != nil {
			t.Errorf("Validate(%q) error=%v, want success", input, err)
		}
	}
}
