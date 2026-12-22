package ondemand_test

// Ports tests/ondemand/ondemand_car_deserialization.cpp.

import (
	"errors"
	"io"
	"reflect"
	"testing"

	"github.com/sleepingeight/sj/ondemand"
)

func odCheckCar(t *testing.T, got odConvertCar, want odConvertCar) {
	t.Helper()
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("car=%+v want %+v", got, want)
	}
}

func TestOnDemandCarDeserializationParity(t *testing.T) {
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
}
