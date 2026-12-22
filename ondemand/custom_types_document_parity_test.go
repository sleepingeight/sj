package ondemand_test

// Ports tests/ondemand/ondemand_custom_types_document_tests.cpp.
//
// C++ customizes deserialization with tag_invoke; Go uses
// JSONValueUnmarshaler. The Car type is shared with convert_parity_test.go.

import (
	"reflect"
	"testing"

	"github.com/sleepingeight/sj/ondemand"
)

func TestOnDemandCustomTypesDocumentParity(t *testing.T) {
	const carJSON = `{
      "make": "Toyota",
      "model": "Camry",
      "year": 2018,
      "tire_pressure": [ 40.1, 39.9 ]
 }`
	want := odConvertCar{
		Make: "Toyota", Model: "Camry", Year: 2018,
		TirePressure: []float64{40.1, 39.9},
	}

	t.Run("custom from document", func(t *testing.T) {
		doc, err := new(ondemand.Parser).Iterate([]byte(carJSON))
		if err != nil {
			t.Fatal(err)
		}
		car, err := ondemand.Get[odConvertCar](doc.Root())
		if err != nil {
			t.Fatal(err)
		}
		if !reflect.DeepEqual(car, want) {
			t.Fatalf("car=%+v want %+v", car, want)
		}
	})

	t.Run("uint32 vector", func(t *testing.T) {
		// std::vector<uint8_t> has no separate Go equivalent: []uint8 is
		// []byte, which the decoder reads as JSON string bytes. []uint32
		// exercises the same numeric-array behavior.
		doc, err := new(ondemand.Parser).Iterate([]byte(`{"data" : [1,2,3,4]}`))
		if err != nil {
			t.Fatal(err)
		}
		data, err := doc.Root().FindField("data")
		if err != nil {
			t.Fatal(err)
		}
		array, err := ondemand.Get[[]uint32](data)
		if err != nil {
			t.Fatal(err)
		}
		if !reflect.DeepEqual(array, []uint32{1, 2, 3, 4}) {
			t.Fatalf("array=%v", array)
		}
	})

	t.Run("append to existing container", func(t *testing.T) {
		// C++ appends to a non-empty vector; Go Decode replaces the slice.
		doc, err := new(ondemand.Parser).Iterate([]byte(`{"data" : [1,2,3,4]}`))
		if err != nil {
			t.Fatal(err)
		}
		data, err := doc.Root().FindField("data")
		if err != nil {
			t.Fatal(err)
		}
		array := []uint32{0, 0}
		if err := ondemand.Decode(data, &array); err != nil {
			t.Fatal(err)
		}
		if !reflect.DeepEqual(array, []uint32{0, 0, 1, 2, 3, 4}) {
			t.Errorf("array=%v, want the C++ append result [0 0 1 2 3 4]", array)
		}
	})

	t.Run("readme", func(t *testing.T) {
		doc, err := new(
			ondemand.Parser,
		).Iterate([]byte(`{ "make": "Toyota", "model": "Camry",  "year": 2018,
       "tire_pressure": [ 40.1, 39.9 ] }`))
		if err != nil {
			t.Fatal(err)
		}
		car, err := ondemand.Get[odConvertCar](doc.Root())
		if err != nil {
			t.Fatal(err)
		}
		if car.Make != "Toyota" {
			t.Fatalf("make=%q", car.Make)
		}
	})

	t.Run("simple document", func(t *testing.T) {
		doc, err := new(ondemand.Parser).Iterate([]byte(carJSON))
		if err != nil {
			t.Fatal(err)
		}
		car, err := ondemand.Get[odConvertCar](doc.Root())
		if err != nil {
			t.Fatal(err)
		}
		if car.Make != "Toyota" {
			t.Fatalf("make=%q", car.Make)
		}
	})

	t.Run("simple document no except", func(t *testing.T) {
		doc, err := new(ondemand.Parser).Iterate([]byte(carJSON))
		if err != nil {
			t.Fatal(err)
		}
		var car odConvertCar
		if err := ondemand.Decode(doc.Root(), &car); err != nil {
			t.Fatal(err)
		}
		if car.Make != "Toyota" {
			t.Fatalf("make=%q", car.Make)
		}
	})

	t.Run("crazier", func(t *testing.T) {
		cars, err := ondemand.From[[]odConvertCar]([]byte(odConvertJSONCars))
		if err != nil {
			t.Fatal(err)
		}
		wantYears := []int64{2018, 2012, 1999}
		if len(cars) != len(wantYears) {
			t.Fatalf("cars=%d", len(cars))
		}
		for i, year := range wantYears {
			if cars[i].Year != year || len(cars[i].TirePressure) != 2 {
				t.Fatalf("cars[%d]=%+v", i, cars[i])
			}
		}
	})
}

// The C++ test also checks that a padded input view and a std::string input
// both iterate. Go's Parser.Iterate copies plain input and IteratePadded takes
// padded input; parse_api_parity_test.go covers both.
