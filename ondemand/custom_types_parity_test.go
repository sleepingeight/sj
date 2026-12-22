package ondemand_test

// Ports tests/ondemand/ondemand_custom_types_tests.cpp.
//
// The C++ file deserializes Car through tag_invoke while iterating an array of
// objects. Go iterates the same array and decodes each value through
// JSONValueUnmarshaler, either into a value, a pointer, or an existing target.

import (
	"testing"

	"github.com/sleepingeight/sj/ondemand"
)

func TestOnDemandCustomTypesParity(t *testing.T) {
	check := func(t *testing.T, car odConvertCar) {
		t.Helper()
		if car.Make != "Toyota" && car.Make != "Kia" {
			t.Fatalf("make=%q", car.Make)
		}
		if car.Model != "Camry" && car.Model != "Soul" && car.Model != "Tercel" {
			t.Fatalf("model=%q", car.Model)
		}
		if car.Year != 2018 && car.Year != 2012 && car.Year != 1999 {
			t.Fatalf("year=%d", car.Year)
		}
		if len(car.TirePressure) != 2 {
			t.Fatalf("tire_pressure=%v", car.TirePressure)
		}
	}

	t.Run("custom", func(t *testing.T) {
		doc, err := new(ondemand.Parser).Iterate([]byte(odConvertJSONCars))
		if err != nil {
			t.Fatal(err)
		}
		arr, err := doc.Root().Array()
		if err != nil {
			t.Fatal(err)
		}
		count := 0
		for {
			val, ok, err := arr.Next()
			if err != nil {
				t.Fatal(err)
			}
			if !ok {
				break
			}
			car, err := ondemand.Get[odConvertCar](val)
			if err != nil {
				t.Fatal(err)
			}
			check(t, car)
			count++
		}
		if count != 3 {
			t.Fatalf("count=%d", count)
		}
	})

	t.Run("custom unique pointer", func(t *testing.T) {
		doc, err := new(ondemand.Parser).Iterate([]byte(odConvertJSONCars))
		if err != nil {
			t.Fatal(err)
		}
		arr, err := doc.Root().Array()
		if err != nil {
			t.Fatal(err)
		}
		count := 0
		for {
			val, ok, err := arr.Next()
			if err != nil {
				t.Fatal(err)
			}
			if !ok {
				break
			}
			car, err := ondemand.Get[*odConvertCar](val)
			if err != nil {
				t.Fatal(err)
			}
			if car == nil {
				t.Fatal("nil car")
			}
			check(t, *car)
			count++
		}
		if count != 3 {
			t.Fatalf("count=%d", count)
		}
	})

	t.Run("custom crazy", func(t *testing.T) {
		doc, err := new(ondemand.Parser).Iterate([]byte(odConvertJSONCars))
		if err != nil {
			t.Fatal(err)
		}
		arr, err := doc.Root().Array()
		if err != nil {
			t.Fatal(err)
		}
		for {
			val, ok, err := arr.Next()
			if err != nil {
				t.Fatal(err)
			}
			if !ok {
				break
			}
			car, err := ondemand.Get[odConvertCar](val)
			if err != nil {
				t.Fatal(err)
			}
			check(t, car)
		}
	})

	t.Run("custom no except", func(t *testing.T) {
		doc, err := new(ondemand.Parser).Iterate([]byte(odConvertJSONCars))
		if err != nil {
			t.Fatal(err)
		}
		arr, err := doc.Root().Array()
		if err != nil {
			t.Fatal(err)
		}
		for {
			val, ok, err := arr.Next()
			if err != nil {
				t.Fatal(err)
			}
			if !ok {
				break
			}
			var car odConvertCar
			if err := ondemand.Decode(val, &car); err != nil {
				t.Fatal(err)
			}
			check(t, car)
		}
	})
}
