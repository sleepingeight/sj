package ondemand_test

// Ports tests/ondemand/ondemand_car_tag_invoke_deserialization.cpp.
//
// The C++ file customizes std::list<Car> to filter Toyotas. Go represents the
// same customization with a named slice type implementing
// JSONValueUnmarshaler.

import (
	"errors"
	"io"
	"reflect"
	"testing"

	"github.com/sleepingeight/sj"
	"github.com/sleepingeight/sj/ondemand"
)

// odFilteredCars keeps the cars whose make is not Toyota.
type odFilteredCars []odConvertCar

func (f *odFilteredCars) UnmarshalJSONValue(v ondemand.Value) error {
	arr, err := v.Array()
	if err != nil {
		return err
	}
	return arr.Range(func(el ondemand.Value) bool {
		car, err := ondemand.Get[odConvertCar](el)
		if err != nil {
			return false
		}
		if car.Make != "Toyota" {
			*f = append(*f, car)
		}
		return true
	})
}

func TestOnDemandCarTagInvokeParity(t *testing.T) {
	want := []odConvertCar{
		{"Toyota", "Camry", 2018, []float64{40.1, 39.9}},
		{"Kia", "Soul", 2012, []float64{30.1, 31.0}},
		{"Toyota", "Tercel", 1999, []float64{29.8, 30.0}},
	}

	t.Run("car deserialize", func(t *testing.T) {
		doc, err := new(ondemand.Parser).Iterate([]byte(odConvertJSONCars))
		if err != nil {
			t.Fatal(err)
		}
		arr, err := doc.Root().Array()
		if err != nil {
			t.Fatal(err)
		}
		var cars []odConvertCar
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
			cars = append(cars, car)
		}
		if !reflect.DeepEqual(cars, want) {
			t.Fatalf("cars=%+v want %+v", cars, want)
		}
	})

	t.Run("vector car deserialize", func(t *testing.T) {
		cars, err := ondemand.From[[]odConvertCar]([]byte(odConvertJSONCars))
		if err != nil {
			t.Fatal(err)
		}
		if !reflect.DeepEqual(cars, want) {
			t.Fatalf("cars=%+v want %+v", cars, want)
		}
	})

	t.Run("list car deserialize", func(t *testing.T) {
		cars, err := ondemand.From[odFilteredCars]([]byte(odConvertJSONCars))
		if err != nil {
			t.Fatal(err)
		}
		wantFiltered := []odConvertCar{want[1]}
		if !reflect.DeepEqual([]odConvertCar(cars), wantFiltered) {
			t.Fatalf("cars=%+v want %+v", cars, wantFiltered)
		}
	})

	t.Run("optional car deserialize", func(t *testing.T) {
		doc, err := new(
			ondemand.Parser,
		).Iterate([]byte(`{ "car1": { "make": "Toyota", "model": "Camry",  "year": 2018,
       "tire_pressure": [ 40.1, 39.9 ] }
}`))
		if err != nil {
			t.Fatal(err)
		}
		// A missing key leaves the optional empty.
		if _, err := doc.Root().
			FindFieldUnordered("key not found"); sj.CodeOf(
			err,
		) != sj.CodeNoSuchField {
			t.Fatalf("missing key error=%v", err)
		}
		car1, err := doc.Root().FindFieldUnordered("car1")
		if err != nil {
			t.Fatal(err)
		}
		car, err := ondemand.Get[*odConvertCar](car1)
		if err != nil {
			t.Fatal(err)
		}
		if car == nil || !reflect.DeepEqual(*car, want[0]) {
			t.Fatalf("car=%+v", car)
		}
	})

	t.Run("car deserialize to map", func(t *testing.T) {
		doc, err := new(ondemand.Parser).Iterate([]byte(`{ "make": "Toyota", "model": "Camry" }`))
		if err != nil {
			t.Fatal(err)
		}
		brands, err := ondemand.Get[map[string]string](doc.Root())
		if err != nil {
			t.Fatal(err)
		}
		wantMap := map[string]string{"make": "Toyota", "model": "Camry"}
		if !reflect.DeepEqual(brands, wantMap) {
			t.Fatalf("brands=%v want %v", brands, wantMap)
		}
	})

	t.Run("car deserialize with map", func(t *testing.T) {
		doc, err := new(
			ondemand.Parser,
		).Iterate([]byte(`{ "car1": { "make": "Toyota", "model": "Camry",  "year": 2018,
       "tire_pressure": [ 40.1, 39.9 ] }
}`))
		if err != nil {
			t.Fatal(err)
		}
		cars, err := ondemand.Get[map[string]odConvertCar](doc.Root())
		if err != nil {
			t.Fatal(err)
		}
		odCheckCar(t, cars["car1"], want[0])
	})

	t.Run("car doc deserialize", func(t *testing.T) {
		doc, err := new(
			ondemand.Parser,
		).Iterate([]byte(`  { "make": "Toyota", "model": "Camry",  "year": 2018,
       "tire_pressure": [ 40.1, 39.9 ] }
`))
		if err != nil {
			t.Fatal(err)
		}
		car, err := ondemand.Get[odConvertCar](doc.Root())
		if err != nil {
			t.Fatal(err)
		}
		odCheckCar(t, car, want[0])
	})

	t.Run("car stream deserialize", func(t *testing.T) {
		const json = `{ "make": "Toyota", "model": "Camry",  "year": 2018,
       "tire_pressure": [ 40.1, 39.9 ] }
  { "make": "Kia",    "model": "Soul",   "year": 2012,
       "tire_pressure": [ 30.1, 31.0 ] }
  { "make": "Toyota", "model": "Tercel", "year": 1999,
       "tire_pressure": [ 29.8, 30.0 ] }
`
		var p ondemand.Parser
		stream := p.IterateMany([]byte(json))
		var cars []odConvertCar
		for {
			doc, err := stream.Next()
			if errors.Is(err, io.EOF) {
				break
			}
			if err != nil {
				t.Fatal(err)
			}
			car, err := ondemand.Get[odConvertCar](doc.Root())
			if err != nil {
				t.Fatal(err)
			}
			cars = append(cars, car)
		}
		if !reflect.DeepEqual(cars, want) {
			t.Fatalf("cars=%+v want %+v", cars, want)
		}
	})

	t.Run("car unique ptr deserialize", func(t *testing.T) {
		doc, err := new(
			ondemand.Parser,
		).Iterate([]byte(`{ "make": "Toyota", "model": "Camry",  "year": 2018,
       "tire_pressure": [ 40.1, 39.9 ] }`))
		if err != nil {
			t.Fatal(err)
		}
		car, err := ondemand.Get[*odConvertCar](doc.Root())
		if err != nil {
			t.Fatal(err)
		}
		if car == nil || car.Make != "Toyota" {
			t.Fatalf("car=%+v", car)
		}
	})
}
