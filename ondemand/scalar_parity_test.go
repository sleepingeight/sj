package ondemand_test

import (
	"strings"
	"testing"

	"github.com/sleepingeight/sj"
	"github.com/sleepingeight/sj/ondemand"
)

// This file mirrors tests/ondemand/ondemand_scalar_tests.cpp. The C++ helper
// runs each case against a document result, a document, an array value result
// and an array value. Go has no separate result wrappers, so the error-returning
// document and value paths cover the same behavior.

type scalarGetters[T comparable] struct {
	want   ondemand.Type
	getDoc func(*ondemand.Document) (T, error)
	getVal func(ondemand.Value) (T, error)
}

func checkScalarValue[T comparable](
	t *testing.T, json string, want T, testTwice bool, g scalarGetters[T],
) {
	t.Helper()
	for _, suffix := range []string{"", " "} {
		input := json + suffix
		doc, err := new(ondemand.Parser).Iterate([]byte(input))
		if err != nil {
			t.Fatalf("Iterate(%q): %v", input, err)
		}
		if typ, err := doc.Type(); err != nil || typ != g.want {
			t.Fatalf("%q Type = %v, %v; want %v", input, typ, err, g.want)
		}
		if got, err := g.getDoc(doc); err != nil || got != want {
			t.Fatalf("%q get = %v, %v; want %v", input, got, err, want)
		}
		if testTwice {
			if got, err := g.getDoc(doc); err != nil || got != want {
				t.Fatalf("%q second get = %v, %v; want %v", input, got, err, want)
			}
			if typ, err := doc.Type(); err != nil || typ != g.want {
				t.Fatalf("%q Type after reads = %v, %v; want %v", input, typ, err, g.want)
			}
		}
	}

	for _, suffix := range []string{"", " "} {
		input := "[" + json + suffix + "]"
		doc, err := new(ondemand.Parser).Iterate([]byte(input))
		if err != nil {
			t.Fatalf("Iterate(%q): %v", input, err)
		}
		arr, err := doc.Root().Array()
		if err != nil {
			t.Fatalf("%q Array: %v", input, err)
		}
		count := 0
		for {
			val, ok, err := arr.Next()
			if err != nil {
				t.Fatalf("%q Next: %v", input, err)
			}
			if !ok {
				break
			}
			if typ, err := val.Type(); err != nil || typ != g.want {
				t.Fatalf("%q value Type = %v, %v; want %v", input, typ, err, g.want)
			}
			if got, err := g.getVal(val); err != nil || got != want {
				t.Fatalf("%q value get = %v, %v; want %v", input, got, err, want)
			}
			if testTwice {
				if got, err := g.getVal(val); err != nil || got != want {
					t.Fatalf("%q value second get = %v, %v; want %v", input, got, err, want)
				}
			}
			count++
		}
		if count != 1 {
			t.Fatalf("%q values = %d, want 1", input, count)
		}
	}
}

func TestOnDemandScalarParity(t *testing.T) {
	t.Run("string_value", func(t *testing.T) {
		// A string is unescaped into the string buffer in C++ and can be read
		// only once there. Go string accessors return owned strings, so the
		// second read is not exercised.
		g := scalarGetters[string]{
			want:   ondemand.TypeString,
			getDoc: (*ondemand.Document).String,
			getVal: ondemand.Value.String,
		}
		checkScalarValue(t, `"hi"`, "hi", false, g)
		checkScalarValue(t, `"hi"        `, "hi", false, g)
	})

	t.Run("numeric_values", func(t *testing.T) {
		int64s := scalarGetters[int64]{
			want:   ondemand.TypeNumber,
			getDoc: (*ondemand.Document).Int64,
			getVal: ondemand.Value.Int64,
		}
		uint64s := scalarGetters[uint64]{
			want:   ondemand.TypeNumber,
			getDoc: (*ondemand.Document).Uint64,
			getVal: ondemand.Value.Uint64,
		}
		floats := scalarGetters[float64]{
			want:   ondemand.TypeNumber,
			getDoc: (*ondemand.Document).Float64,
			getVal: ondemand.Value.Float64,
		}
		checkScalarValue(t, "0", int64(0), true, int64s)
		checkScalarValue(t, "0", uint64(0), true, uint64s)
		checkScalarValue(t, "0", float64(0), true, floats)
		checkScalarValue(t, "1", int64(1), true, int64s)
		checkScalarValue(t, "1", uint64(1), true, uint64s)
		checkScalarValue(t, "1", float64(1), true, floats)
		checkScalarValue(t, "-1", int64(-1), true, int64s)
		checkScalarValue(t, "-1", float64(-1), true, floats)
		checkScalarValue(t, "1.1", float64(1.1), true, floats)
	})

	t.Run("boolean_values", func(t *testing.T) {
		g := scalarGetters[bool]{
			want:   ondemand.TypeBool,
			getDoc: (*ondemand.Document).Bool,
			getVal: ondemand.Value.Bool,
		}
		checkScalarValue(t, "true", true, true, g)
		checkScalarValue(t, "false", false, true, g)
	})

	t.Run("null_value", func(t *testing.T) {
		doc, err := new(ondemand.Parser).Iterate([]byte("null"))
		if err != nil {
			t.Fatal(err)
		}
		if ok, err := doc.IsNull(); err != nil || !ok {
			t.Fatalf("document IsNull = %v, %v", ok, err)
		}

		doc, err = new(ondemand.Parser).Iterate([]byte("[null]"))
		if err != nil {
			t.Fatal(err)
		}
		arr, err := doc.Root().Array()
		if err != nil {
			t.Fatal(err)
		}
		val, ok, err := arr.Next()
		if err != nil || !ok {
			t.Fatalf("Next = %v, %v", ok, err)
		}
		if isNull, err := val.IsNull(); err != nil || !isNull {
			t.Fatalf("value IsNull = %v, %v", isNull, err)
		}
	})

	t.Run("string_with_trailing", func(t *testing.T) {
		doc, err := new(ondemand.Parser).Iterate([]byte(` "a string" badstuff `))
		if err != nil {
			t.Fatal(err)
		}
		if _, err := doc.String(); sj.CodeOf(err) != sj.CodeTrailingContent {
			t.Fatalf("String error = %v, want trailing content", err)
		}
	})

	t.Run("uint64_with_trailing", func(t *testing.T) {
		doc, err := new(ondemand.Parser).Iterate([]byte(` 133 badstuff `))
		if err != nil {
			t.Fatal(err)
		}
		if _, err := doc.Uint64(); sj.CodeOf(err) != sj.CodeTrailingContent {
			t.Fatalf("Uint64 error = %v, want trailing content", err)
		}
	})

	t.Run("int64_with_trailing", func(t *testing.T) {
		doc, err := new(ondemand.Parser).Iterate([]byte(` 133 badstuff `))
		if err != nil {
			t.Fatal(err)
		}
		if _, err := doc.Int64(); sj.CodeOf(err) != sj.CodeTrailingContent {
			t.Fatalf("Int64 error = %v, want trailing content", err)
		}
	})

	t.Run("double_with_trailing", func(t *testing.T) {
		doc, err := new(ondemand.Parser).Iterate([]byte(` 133 badstuff `))
		if err != nil {
			t.Fatal(err)
		}
		if _, err := doc.Float64(); sj.CodeOf(err) != sj.CodeTrailingContent {
			t.Fatalf("Float64 error = %v, want trailing content", err)
		}
	})

	t.Run("bool_with_trailing", func(t *testing.T) {
		doc, err := new(ondemand.Parser).Iterate([]byte(` true badstuff `))
		if err != nil {
			t.Fatal(err)
		}
		if _, err := doc.Bool(); sj.CodeOf(err) != sj.CodeTrailingContent {
			t.Fatalf("Bool error = %v, want trailing content", err)
		}
	})

	t.Run("null_with_trailing", func(t *testing.T) {
		doc, err := new(ondemand.Parser).Iterate([]byte(` null badstuff `))
		if err != nil {
			t.Fatal(err)
		}
		if _, err := doc.IsNull(); sj.CodeOf(err) != sj.CodeTrailingContent {
			t.Fatalf("IsNull error = %v, want trailing content", err)
		}
	})

	t.Run("nully", func(t *testing.T) {
		doc, err := new(ondemand.Parser).Iterate([]byte(` nully `))
		if err != nil {
			t.Fatal(err)
		}
		if _, err := doc.IsNull(); sj.CodeOf(err) != sj.CodeIncorrectType {
			t.Fatalf("IsNull error = %v, want incorrect type", err)
		}
	})

	t.Run("nul", func(t *testing.T) {
		doc, err := new(ondemand.Parser).Iterate([]byte(` nul `))
		if err != nil {
			t.Fatal(err)
		}
		if _, err := doc.IsNull(); sj.CodeOf(err) != sj.CodeIncorrectType {
			t.Fatalf("IsNull error = %v, want incorrect type", err)
		}
	})

	t.Run("lone_atom_lengths", func(t *testing.T) {
		p := new(ondemand.Parser)
		// Lengths on both sides of the 64-byte lone-atom limit.
		for pad := range 70 {
			json := strings.Repeat(" ", pad) + "-12.5e1" + strings.Repeat("\n", pad%3)
			doc, err := p.Iterate([]byte(json))
			if err != nil {
				t.Fatalf("pad %d: %v", pad, err)
			}
			if x, err := doc.Float64(); err != nil || x != -125.0 {
				t.Fatalf("pad %d: Float64 = %v, %v", pad, x, err)
			}

			pair := strings.Repeat(" ", pad) + "1 2"
			doc, err = p.Iterate([]byte(pair))
			if err != nil {
				t.Fatalf("pad %d pair: %v", pad, err)
			}
			if _, err := doc.Float64(); sj.CodeOf(err) != sj.CodeTrailingContent {
				t.Fatalf("pad %d pair error = %v, want trailing content", pad, err)
			}
		}
		if _, err := p.Iterate([]byte(" \t\r\n")); sj.CodeOf(err) != sj.CodeEmpty {
			t.Fatalf("blank input error = %v, want empty", err)
		}
	})
}
