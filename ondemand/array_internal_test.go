package ondemand

import (
	"fmt"
	"strings"
	"testing"

	"github.com/sleepingeight/sj"
)

func TestODArrayBasicsTraversalAndRange(t *testing.T) {
	doc, _ := parseODForTest(t, `[1, 2.5, "x", true, null, {"a":1}, [2,3]]`, 0)
	array, err := doc.Root().Array()
	if err != nil {
		t.Fatal(err)
	}
	count, err := array.CountElements()
	if err != nil || count != 7 {
		t.Fatalf("CountElements = %d, %v; want 7", count, err)
	}
	if got, err := array.At(1); err != nil {
		t.Fatal(err)
	} else if f, err := got.Float64(); err != nil || f != 2.5 {
		t.Fatalf("At(1) = %v, %v", f, err)
	}
	if got, err := array.At(2); err != nil {
		t.Fatal(err)
	} else if s, err := got.String(); err != nil || s != "x" {
		t.Fatalf("At(2) = %q, %v", s, err)
	}
	if got, err := array.At(5); err != nil {
		t.Fatal(err)
	} else if obj, err := got.Object(); err != nil {
		t.Fatal(err)
	} else if v, err := obj.FindField("a"); err != nil {
		t.Fatal(err)
	} else if n, err := v.Int64(); err != nil || n != 1 {
		t.Fatalf("nested object a = %d, %v", n, err)
	}
	if got, err := array.At(6); err != nil {
		t.Fatal(err)
	} else if arr, err := got.Array(); err != nil {
		t.Fatal(err)
	} else if n, err := arr.CountElements(); err != nil || n != 2 {
		t.Fatalf("nested array count = %d, %v", n, err)
	}
	if _, err := array.At(7); sj.CodeOf(err) != sj.CodeIndexOutOfBounds {
		t.Fatalf("At(7) err = %v, want index out of bounds", err)
	}
	if _, err := array.At(-1); sj.CodeOf(err) != sj.CodeIndexOutOfBounds {
		t.Fatalf("At(-1) err = %v, want index out of bounds", err)
	}

	array, err = doc.Root().Array()
	if err != nil {
		t.Fatal(err)
	}
	var got []string
	for {
		v, ok, err := array.Next()
		if err != nil {
			t.Fatal(err)
		}
		if !ok {
			break
		}
		typ, err := v.Type()
		if err != nil {
			t.Fatal(err)
		}
		got = append(got, typ.String())
	}
	if len(got) != 7 {
		t.Fatalf("Next count = %d, values %v", len(got), got)
	}
	if err := array.Range(func(v Value) bool {
		typ, err := v.Type()
		if err != nil {
			t.Fatal(err)
		}
		if typ == TypeNumber {
			if n, err := v.Int64(); err == nil && n == 1 {
				return false
			}
		}
		return true
	}); err != nil {
		t.Fatal(err)
	}

	// Empty and incomplete arrays.
	doc, _ = parseODForTest(t, `[]`, 0)
	array, err = doc.Root().Array()
	if err != nil {
		t.Fatal(err)
	}
	if n, err := array.CountElements(); err != nil || n != 0 {
		t.Fatalf("empty count = %d, %v", n, err)
	}
	if _, ok, err := array.Next(); err != nil || ok {
		t.Fatalf("empty Next = %v, %v", ok, err)
	}
	if _, err := array.At(0); sj.CodeOf(err) != sj.CodeIndexOutOfBounds {
		t.Fatalf("empty At err = %v", err)
	}
	doc, _ = parseODForTest(t, `[`, 0)
	if _, err := doc.Root().Array(); sj.CodeOf(err) != sj.CodeIncompleteArrayOrObject {
		t.Fatalf("incomplete Array err = %v", err)
	}
	doc, _ = parseODForTest(t, `[1`, 0)
	array, err = doc.Root().Array()
	if err != nil {
		t.Fatal(err)
	}
	if _, err := array.CountElements(); sj.CodeOf(err) != sj.CodeIncompleteArrayOrObject {
		t.Fatalf("incomplete count err = %v", err)
	}
	doc, _ = parseODForTest(t, `1`, 0)
	if _, err := doc.Root().Array(); sj.CodeOf(err) != sj.CodeIncorrectType {
		t.Fatalf("Array on number err = %v", err)
	}
}

func TestODArrayTrailingCommas(t *testing.T) {
	doc, _ := parseODForTest(t, `[1,2,{"a":3,},]`, 0)
	array, err := doc.Root().Array()
	if err != nil {
		t.Fatal(err)
	}
	if n, err := array.CountElements(); err != nil || n != 3 {
		t.Fatalf("CountElements = %d, %v; want 3", n, err)
	}
	last, err := array.At(2)
	if err != nil {
		t.Fatal(err)
	}
	object, err := last.Object()
	if err != nil {
		t.Fatal(err)
	}
	field, ok, err := object.Next()
	if err != nil || !ok {
		t.Fatalf("first field: ok=%v err=%v", ok, err)
	}
	if key, err := field.UnescapedKey(); err != nil || key != "a" {
		t.Fatalf("key = %q, %v", key, err)
	}
	// A comma must be followed by a key, as in C++.
	if _, ok, err := object.Next(); ok || sj.CodeOf(err) != sj.CodeTape {
		t.Fatalf("after trailing comma ok=%v err=%v, want tape", ok, err)
	}
}

func TestODArrayOrderingParity(t *testing.T) {
	doc, _ := parseODForTest(t, `{"coordinates":[{"x":1.1,"y":2.2,"z":3.3}]}`, 0)
	parsePoint := func() Value {
		doc, _ := parseODForTest(t, `{"coordinates":[{"x":1.1,"y":2.2,"z":3.3}]}`, 0)
		coord, err := doc.FindField("coordinates")
		if err != nil {
			t.Fatal(err)
		}
		arr, err := coord.Array()
		if err != nil {
			t.Fatal(err)
		}
		point, ok, err := arr.Next()
		if err != nil || !ok {
			t.Fatalf("next point ok=%v err=%v", ok, err)
		}
		return point
	}
	point := parsePoint()
	for _, field := range []struct {
		key  string
		want float64
	}{{"x", 1.1}, {"y", 2.2}, {"z", 3.3}} {
		value, err := point.FindField(field.key)
		if err != nil {
			t.Fatalf("find %s: %v", field.key, err)
		}
		got, err := value.Float64()
		if err != nil || got != field.want {
			t.Fatalf("%s = %v, %v; want %v", field.key, got, err, field.want)
		}
	}
	point = parsePoint()
	for _, field := range []struct {
		key  string
		want float64
	}{{"z", 3.3}, {"x", 1.1}, {"y", 2.2}} {
		value, err := point.FindFieldUnordered(field.key)
		if err != nil {
			t.Fatalf("unordered %s: %v", field.key, err)
		}
		if got, err := value.Float64(); err != nil || got != field.want {
			t.Fatalf("%s = %v, %v; want %v", field.key, got, err, field.want)
		}
	}
	_ = doc
	// Deferred nested values remain usable out of order.
	doc, _ = parseODForTest(t, `{"coordinates":{"x":1.1,"y":2.2,"z":3.3}}`, 0)
	coordinates, err := doc.FindField("coordinates")
	if err != nil {
		t.Fatal(err)
	}
	x, _ := coordinates.FindField("x")
	y, _ := coordinates.FindField("y")
	z, _ := coordinates.FindField("z")
	for _, check := range []struct {
		name  string
		value Value
		want  float64
	}{{"x", x, 1.1}, {"z", z, 3.3}, {"y", y, 2.2}} {
		if got, err := check.value.Float64(); err != nil || got != check.want {
			t.Fatalf("%s = %v, %v; want %v", check.name, got, err, check.want)
		}
	}
}

func TestODArrayMixedValuesAndZeroValues(t *testing.T) {
	input := "[" + strings.Join(
		[]string{`1`, `"two"`, `true`, `null`, `{"a":[]}`, `[3,4]`},
		",",
	) + "]"
	doc, _ := parseODForTest(t, input, 0)
	array, err := doc.Root().Array()
	if err != nil {
		t.Fatal(err)
	}
	_ = fmt.Sprint(array)
	var types []string
	if err := array.Range(func(v Value) bool {
		typ, err := v.Type()
		if err != nil {
			t.Fatal(err)
		}
		types = append(types, typ.String())
		return true
	}); err != nil {
		t.Fatal(err)
	}
	if got := strings.Join(types, ","); got != "number,string,bool,null,object,array" {
		t.Fatalf("types = %s", got)
	}
	var zero Array
	if _, _, err := zero.Next(); sj.CodeOf(err) != sj.CodeIncorrectType {
		t.Fatalf("zero Next err = %v", err)
	}
	if err := zero.Reset(); sj.CodeOf(err) != sj.CodeIncorrectType {
		t.Fatalf("zero Reset err = %v", err)
	}
	if _, err := zero.CountElements(); sj.CodeOf(err) != sj.CodeIncorrectType {
		t.Fatalf("zero CountElements err = %v", err)
	}
	if _, err := zero.At(0); sj.CodeOf(err) != sj.CodeIncorrectType {
		t.Fatalf("zero At err = %v", err)
	}
}
