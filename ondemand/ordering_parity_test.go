package ondemand_test

import (
	"testing"

	"github.com/sleepingeight/sj"
	"github.com/sleepingeight/sj/ondemand"
)

// This file mirrors tests/ondemand/ondemand_ordering_tests.cpp.

const orderingJSON = `{"coordinates":[{"x":1.1,"y":2.2,"z":3.3}]}`

func firstCoordinateObject(t *testing.T) (ondemand.Object, *ondemand.Document) {
	t.Helper()
	doc, err := new(ondemand.Parser).Iterate([]byte(orderingJSON))
	if err != nil {
		t.Fatal(err)
	}
	coords, err := doc.FindField("coordinates")
	if err != nil {
		t.Fatal(err)
	}
	arr, err := coords.Array()
	if err != nil {
		t.Fatal(err)
	}
	val, ok, err := arr.Next()
	if err != nil || !ok {
		t.Fatalf("coordinates Next = %v, %v", ok, err)
	}
	obj, err := val.Object()
	if err != nil {
		t.Fatal(err)
	}
	return obj, doc
}

func fieldFloat(t *testing.T, obj ondemand.Object, key string, unordered bool) float64 {
	t.Helper()
	var (
		val ondemand.Value
		err error
	)
	if unordered {
		val, err = obj.FindFieldUnordered(key)
	} else {
		val, err = obj.FindField(key)
	}
	if err != nil {
		t.Fatalf("lookup %q: %v", key, err)
	}
	f, err := val.Float64()
	if err != nil {
		t.Fatalf("value %q: %v", key, err)
	}
	return f
}

func TestOnDemandOrderingParity(t *testing.T) {
	t.Run("in_order_object_index", func(t *testing.T) {
		obj, _ := firstCoordinateObject(t)
		x := fieldFloat(t, obj, "x", true)
		y := fieldFloat(t, obj, "y", true)
		z := fieldFloat(t, obj, "z", true)
		if x != 1.1 || y != 2.2 || z != 3.3 {
			t.Fatalf("sums = %v, %v, %v", x, y, z)
		}
	})

	t.Run("in_order_object_find_field_unordered", func(t *testing.T) {
		obj, _ := firstCoordinateObject(t)
		x := fieldFloat(t, obj, "x", true)
		y := fieldFloat(t, obj, "y", true)
		z := fieldFloat(t, obj, "z", true)
		if x != 1.1 || y != 2.2 || z != 3.3 {
			t.Fatalf("sums = %v, %v, %v", x, y, z)
		}
	})

	t.Run("in_order_object_find_field", func(t *testing.T) {
		obj, _ := firstCoordinateObject(t)
		x := fieldFloat(t, obj, "x", false)
		y := fieldFloat(t, obj, "y", false)
		z := fieldFloat(t, obj, "z", false)
		if x != 1.1 || y != 2.2 || z != 3.3 {
			t.Fatalf("sums = %v, %v, %v", x, y, z)
		}
	})

	t.Run("out_of_order_object_index", func(t *testing.T) {
		// C++ object::operator[] searches without requiring order.
		obj, _ := firstCoordinateObject(t)
		z := fieldFloat(t, obj, "z", true)
		x := fieldFloat(t, obj, "x", true)
		y := fieldFloat(t, obj, "y", true)
		if x != 1.1 || y != 2.2 || z != 3.3 {
			t.Fatalf("sums = %v, %v, %v", x, y, z)
		}
	})

	t.Run("out_of_order_object_find_field_unordered", func(t *testing.T) {
		obj, _ := firstCoordinateObject(t)
		z := fieldFloat(t, obj, "z", true)
		x := fieldFloat(t, obj, "x", true)
		y := fieldFloat(t, obj, "y", true)
		if x != 1.1 || y != 2.2 || z != 3.3 {
			t.Fatalf("sums = %v, %v, %v", x, y, z)
		}
	})

	t.Run("out_of_order_object_find_field", func(t *testing.T) {
		obj, _ := firstCoordinateObject(t)
		z := fieldFloat(t, obj, "z", false)
		if _, err := obj.FindField("x"); sj.CodeOf(err) != sj.CodeNoSuchField {
			t.Fatalf("find x error = %v, want no such field", err)
		}
		if _, err := obj.FindField("y"); sj.CodeOf(err) != sj.CodeNoSuchField {
			t.Fatalf("find y error = %v, want no such field", err)
		}
		if z != 3.3 {
			t.Fatalf("z = %v", z)
		}
	})

	t.Run("foreach_object_field_lookup", func(t *testing.T) {
		obj, _ := firstCoordinateObject(t)
		var x, y, z float64
		if err := obj.Range(func(field ondemand.Field) bool {
			key, err := field.UnescapedKey()
			if err != nil {
				t.Error(err)
				return false
			}
			val := field.Value()
			f, err := val.Float64()
			if err != nil {
				t.Error(err)
				return false
			}
			switch key {
			case "x":
				x = f
			case "y":
				y = f
			case "z":
				z = f
			}
			return true
		}); err != nil {
			t.Fatal(err)
		}
		if x != 1.1 || y != 2.2 || z != 3.3 {
			t.Fatalf("sums = %v, %v, %v", x, y, z)
		}
	})

	t.Run("use_values_out_of_order_after_array", func(t *testing.T) {
		doc, err := new(ondemand.Parser).Iterate([]byte(orderingJSON))
		if err != nil {
			t.Fatal(err)
		}
		coords, err := doc.FindField("coordinates")
		if err != nil {
			t.Fatal(err)
		}
		arr, err := coords.Array()
		if err != nil {
			t.Fatal(err)
		}
		var x, y, z ondemand.Value
		for {
			val, ok, err := arr.Next()
			if err != nil {
				t.Fatal(err)
			}
			if !ok {
				break
			}
			obj, err := val.Object()
			if err != nil {
				t.Fatal(err)
			}
			if x, err = obj.FindField("x"); err != nil {
				t.Fatal(err)
			}
			if y, err = obj.FindField("y"); err != nil {
				t.Fatal(err)
			}
			if z, err = obj.FindField("z"); err != nil {
				t.Fatal(err)
			}
		}
		// The C++ values stay readable after the array is consumed.
		xf, err := x.Float64()
		if err != nil {
			t.Fatalf("x after array: %v", err)
		}
		zf, err := z.Float64()
		if err != nil {
			t.Fatalf("z after array: %v", err)
		}
		yf, err := y.Float64()
		if err != nil {
			t.Fatalf("y after array: %v", err)
		}
		if xf != 1.1 || zf != 3.3 || yf != 2.2 {
			t.Fatalf("values = %v, %v, %v", xf, zf, yf)
		}
	})

	t.Run("use_object_multiple_times_out_of_order", func(t *testing.T) {
		doc, err := new(ondemand.Parser).Iterate(
			[]byte(`{"coordinates":{"x":1.1,"y":2.2,"z":3.3}}`))
		if err != nil {
			t.Fatal(err)
		}
		coords, err := doc.FindField("coordinates")
		if err != nil {
			t.Fatal(err)
		}
		obj, err := coords.Object()
		if err != nil {
			t.Fatal(err)
		}
		x := fieldFloat(t, obj, "x", true)
		y := fieldFloat(t, obj, "y", true)
		z := fieldFloat(t, obj, "z", true)
		if x != 1.1 || z != 3.3 || y != 2.2 {
			t.Fatalf("values = %v, %v, %v", x, z, y)
		}
	})
}
