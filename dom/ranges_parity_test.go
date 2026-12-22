package dom_test

import (
	"testing"

	"github.com/sleepingeight/sj/dom"
)

// This file mirrors tests/dom/ranges_test.cpp: iterate a DOM array through a
// transform and through an explicit loop.

func TestDOMRangesParity(t *testing.T) {
	const carsJSON = `[
        { "make": "Toyota", "model": "Camry",  "year": 2018, "tire_pressure": [ 40.1,` +
		` 39.9, 37.7, 40.4 ] },
        { "make": "Kia",    "model": "Soul",   "year": 2012, "tire_pressure": [ 30.1,` +
		` 31.0, 28.6, 28.7 ] },
        { "make": "Toyota", "model": "Tercel", "year": 1999, "tire_pressure": [ 29.8,` +
		` 30.0, 30.2, 30.5 ] }
      ]`
	var p dom.Parser
	root, err := p.Parse([]byte(carsJSON))
	if err != nil {
		t.Fatal(err)
	}
	arr, err := root.Array()
	if err != nil {
		t.Fatal(err)
	}
	var models []string
	for _, car := range arr.Elements() {
		modelEl, err := car.Get("model")
		if err != nil {
			t.Fatal(err)
		}
		model, err := modelEl.String()
		if err != nil {
			t.Fatal(err)
		}
		models = append(models, model)
	}
	want := []string{"Camry", "Soul", "Tercel"}
	if len(models) != len(want) {
		t.Fatalf("models = %v, want %v", models, want)
	}
	for i := range want {
		if models[i] != want[i] {
			t.Fatalf("models = %v, want %v", models, want)
		}
	}
}
