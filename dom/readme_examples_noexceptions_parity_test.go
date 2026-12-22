package dom_test

import (
	"testing"

	"github.com/sleepingeight/sj/dom"
)

// This file mirrors the error-code (no-exception) examples of
// tests/dom/readme_examples_noexceptions.cpp. In Go every accessor returns an
// error, so each C++ `if (error) { exit(1); }` becomes a test failure.

func TestDOMReadmeNoExceptionsBasics2Parity(t *testing.T) {
	const carsJSON = `[
    { "make": "Toyota", "model": "Camry",  "year": 2018, "tire_pressure": [ 40.1, 39.9, 37.7,` +
		` 40.4 ] },
    { "make": "Kia",    "model": "Soul",   "year": 2012, "tire_pressure": [ 30.1, 31.0, 28.6,` +
		` 28.7 ] },
    { "make": "Toyota", "model": "Tercel", "year": 1999, "tire_pressure": [ 29.8, 30.0, 30.2,` +
		` 30.5 ] }
  ]`
	var p dom.Parser
	root, err := p.Parse([]byte(carsJSON))
	if err != nil {
		t.Fatal(err)
	}
	cars, err := root.Array()
	if err != nil {
		t.Fatal(err)
	}
	models := []string{"Camry", "Soul", "Tercel"}
	for i, carElement := range cars.Elements() {
		car, err := carElement.Object()
		if err != nil {
			t.Fatal(err)
		}
		makeEl, err := car.Get("make")
		if err != nil {
			t.Fatal(err)
		}
		makeStr, err := makeEl.String()
		if err != nil {
			t.Fatal(err)
		}
		modelEl, err := car.Get("model")
		if err != nil {
			t.Fatal(err)
		}
		modelStr, err := modelEl.String()
		if err != nil || modelStr != models[i] {
			t.Fatalf("model = %q, %v; want %q", modelStr, err, models[i])
		}
		if makeStr != "Toyota" && makeStr != "Kia" {
			t.Fatalf("make = %q", makeStr)
		}
		yearEl, err := car.Get("year")
		if err != nil {
			t.Fatal(err)
		}
		year, err := yearEl.Uint64()
		if err != nil || year < 1999 || year > 2018 {
			t.Fatalf("year = %d, %v", year, err)
		}
		tireEl, err := car.Get("tire_pressure")
		if err != nil {
			t.Fatal(err)
		}
		tires, err := tireEl.Array()
		if err != nil {
			t.Fatal(err)
		}
		total := 0.0
		count := 0
		for _, pressure := range tires.Elements() {
			v, err := pressure.Float64()
			if err != nil {
				t.Fatal(err)
			}
			total += v
			count++
		}
		if count != 4 || total/4 <= 0 {
			t.Fatalf("tire pressure count = %d total = %v", count, total)
		}
		fields := 0
		car.Range(func(key string, _ dom.Element) bool {
			fields++
			if key == "" {
				t.Fatal("empty field key")
			}
			return true
		})
		if fields != 4 {
			t.Fatalf("car fields = %d, want 4", fields)
		}
	}
}

func TestDOMReadmeNoExceptionsBasics3Parity(t *testing.T) {
	const abstractJSON = `[
      {  "12345" : {"a":12.34, "b":56.78, "c": 9998877}   },
      {  "12545" : {"a":11.44, "b":12.78, "c": 11111111}  }
    ]`
	var p dom.Parser
	root, err := p.Parse([]byte(abstractJSON))
	if err != nil {
		t.Fatal(err)
	}
	arr, err := root.Array()
	if err != nil {
		t.Fatal(err)
	}
	var cs []int64
	for _, elem := range arr.Elements() {
		obj, err := elem.Object()
		if err != nil {
			t.Fatal(err)
		}
		obj.Range(func(_ string, value dom.Element) bool {
			inner, err := value.Object()
			if err != nil {
				t.Fatal(err)
				return false
			}
			for _, field := range []string{"a", "b"} {
				el, err := inner.Get(field)
				if err != nil {
					t.Fatal(err)
					return false
				}
				if _, err := el.Float64(); err != nil {
					t.Fatal(err)
					return false
				}
			}
			cEl, err := inner.Get("c")
			if err != nil {
				t.Fatal(err)
				return false
			}
			c, err := cEl.Int64()
			if err != nil {
				t.Fatal(err)
				return false
			}
			cs = append(cs, c)
			return true
		})
	}
	if len(cs) != 2 || cs[0] != 9998877 || cs[1] != 11111111 {
		t.Fatalf("c values = %v", cs)
	}
}

func TestDOMReadmeNoExceptionsBasics4Parity(t *testing.T) {
	var p dom.Parser
	root, err := p.Parse([]byte(`{  "str" : { "123" : {"abc" : 3.14 } } }`))
	if err != nil {
		t.Fatal(err)
	}
	strEl, err := root.Get("str")
	if err != nil {
		t.Fatal(err)
	}
	inner, err := strEl.Get("123")
	if err != nil {
		t.Fatal(err)
	}
	abc, err := inner.Get("abc")
	if err != nil {
		t.Fatal(err)
	}
	v, err := abc.Float64()
	if err != nil || v != 3.14 {
		t.Fatalf("abc = %v, %v", v, err)
	}
}

func TestDOMReadmeNoExceptionsParseHelpersParity(t *testing.T) {
	// See nativejson-benchmark's simdjsontest.cpp.
	var p dom.Parser
	parseDouble := func(s string) (float64, bool) {
		root, err := p.Parse([]byte(s))
		if err != nil {
			return 0, false
		}
		first, err := root.At(0)
		if err != nil {
			return 0, false
		}
		v, err := first.Float64()
		return v, err == nil
	}
	parseString := func(s string) (string, bool) {
		root, err := p.Parse([]byte(s))
		if err != nil {
			return "", false
		}
		first, err := root.At(0)
		if err != nil {
			return "", false
		}
		v, err := first.String()
		return v, err == nil
	}
	if x, ok := parseDouble("[1.1]"); !ok || x != 1.1 {
		t.Fatalf("parse_double = %v, %v", x, ok)
	}
	if s, ok := parseString(`["my string"]`); !ok || s != "my string" {
		t.Fatalf("parse_string = %q, %v", s, ok)
	}
}
