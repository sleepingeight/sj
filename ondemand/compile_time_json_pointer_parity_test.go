package ondemand_test

// Ports the runtime lookups of tests/ondemand/compile_time_json_pointer_tests.cpp.
//
// The C++ file resolves JSON Pointers at compile time with
// at_pointer_compiled<"..."> and pointer_accessor<Struct, "...">. Go has no
// compile-time reflection, so the same lookups run through the runtime
// AtPointer/AtPath API and the accessor-based struct extraction cases are
// marked no-direct-equivalent.

import (
	"testing"

	"github.com/sleepingeight/sj/ondemand"
)

const odCTUserJSON = `
{
  "name": "John Doe",
  "age": 30,
  "email": "john@example.com"
}
`

const odCTCarJSON = `
{
  "make": "Toyota",
  "model": "Camry",
  "year": 2018,
  "tire_pressure": [40.1, 39.9, 37.7, 40.4]
}
`

const odCTNestedJSON = `
{
  "users": [
    {
      "name": "Alice",
      "age": 25,
      "email": "alice@example.com"
    },
    {
      "name": "Bob",
      "age": 35,
      "email": "bob@example.com"
    }
  ],
  "metadata": {
    "count": 2,
    "version": "1.0"
  }
}
`

const odCTArrayJSON = `
[
  {"make": "Toyota", "model": "Camry", "year": 2018, "tire_pressure": [40.1, 39.9, 37.7, 40.4]},
  {"make": "Kia", "model": "Soul", "year": 2012, "tire_pressure": [30.1, 31.0, 28.6, 28.7]},
  {"make": "Toyota", "model": "Tercel", "year": 1999, "tire_pressure": [29.8, 30.0, 30.2, 30.5]}
]
`

// odCTPointer returns the value at a JSON Pointer in a fresh document.
func odCTPointer(t *testing.T, json, ptr string) ondemand.Value {
	t.Helper()
	doc, err := new(ondemand.Parser).Iterate([]byte(json))
	if err != nil {
		t.Fatal(err)
	}
	v, err := doc.AtPointer(ptr)
	if err != nil {
		t.Fatalf("AtPointer(%q): %v", ptr, err)
	}
	return v
}

// odCTPath returns the value at a JSONPath in a fresh document.
func odCTPath(t *testing.T, json, path string) ondemand.Value {
	t.Helper()
	doc, err := new(ondemand.Parser).Iterate([]byte(json))
	if err != nil {
		t.Fatal(err)
	}
	v, err := doc.AtPath(path)
	if err != nil {
		t.Fatalf("AtPath(%q): %v", path, err)
	}
	return v
}

func TestOnDemandCompileTimeJSONPointerParity(t *testing.T) {
	readString := func(v ondemand.Value) string {
		t.Helper()
		s, err := v.String()
		if err != nil {
			t.Fatal(err)
		}
		return s
	}
	readInt := func(v ondemand.Value) int64 {
		t.Helper()
		n, err := v.Int64()
		if err != nil {
			t.Fatal(err)
		}
		return n
	}
	readDouble := func(v ondemand.Value) float64 {
		t.Helper()
		f, err := v.Float64()
		if err != nil {
			t.Fatal(err)
		}
		return f
	}

	t.Run("simple field", func(t *testing.T) {
		if got := readString(odCTPointer(t, odCTUserJSON, "/name")); got != "John Doe" {
			t.Fatalf("name=%q", got)
		}
	})
	t.Run("integer field", func(t *testing.T) {
		if got := readInt(odCTPointer(t, odCTUserJSON, "/age")); got != 30 {
			t.Fatalf("age=%d", got)
		}
	})
	t.Run("array index", func(t *testing.T) {
		if got := readDouble(odCTPointer(t, odCTCarJSON, "/tire_pressure/1")); got != 39.9 {
			t.Fatalf("pressure=%v", got)
		}
	})
	t.Run("nested field", func(t *testing.T) {
		if got := readString(odCTPointer(t, odCTNestedJSON, "/metadata/version")); got != "1.0" {
			t.Fatalf("version=%q", got)
		}
	})
	t.Run("array object nested", func(t *testing.T) {
		if got := readString(odCTPointer(t, odCTNestedJSON, "/users/0/name")); got != "Alice" {
			t.Fatalf("name=%q", got)
		}
	})
	t.Run("root array", func(t *testing.T) {
		if got := readString(odCTPointer(t, odCTArrayJSON, "/1/make")); got != "Kia" {
			t.Fatalf("make=%q", got)
		}
	})
	t.Run("deep nested array", func(t *testing.T) {
		if got := readDouble(odCTPointer(t, odCTArrayJSON, "/0/tire_pressure/2")); got != 37.7 {
			t.Fatalf("pressure=%v", got)
		}
	})
	t.Run("root pointer", func(t *testing.T) {
		v := odCTPointer(t, odCTUserJSON, "")
		if _, err := v.Object(); err != nil {
			t.Fatalf("root object: %v", err)
		}
	})
	t.Run("first array element", func(t *testing.T) {
		if got := readDouble(odCTPointer(t, odCTCarJSON, "/tire_pressure/0")); got != 40.1 {
			t.Fatalf("pressure=%v", got)
		}
	})
	t.Run("multiple indices", func(t *testing.T) {
		if got := readInt(odCTPointer(t, odCTNestedJSON, "/users/1/age")); got != 35 {
			t.Fatalf("age=%d", got)
		}
	})
	t.Run("compare compile vs runtime", func(t *testing.T) {
		// Both sides are the runtime API in Go; the check stays as a guard
		// that two documents give the same result.
		compileName := readString(odCTPointer(t, odCTUserJSON, "/name"))
		runtimeName := readString(odCTPointer(t, odCTUserJSON, "/name"))
		if compileName != runtimeName {
			t.Fatalf("%q != %q", compileName, runtimeName)
		}
	})
	t.Run("nested integer", func(t *testing.T) {
		if got := readInt(odCTPointer(t, odCTNestedJSON, "/metadata/count")); got != 2 {
			t.Fatalf("count=%d", got)
		}
	})
	t.Run("last array element", func(t *testing.T) {
		if got := readDouble(odCTPointer(t, odCTCarJSON, "/tire_pressure/3")); got != 40.4 {
			t.Fatalf("pressure=%v", got)
		}
	})
	t.Run("second user email", func(t *testing.T) {
		if got := readString(
			odCTPointer(t, odCTNestedJSON, "/users/1/email"),
		); got != "bob@example.com" {
			t.Fatalf("email=%q", got)
		}
	})
	t.Run("root array first field", func(t *testing.T) {
		if got := readString(odCTPointer(t, odCTArrayJSON, "/0/model")); got != "Camry" {
			t.Fatalf("model=%q", got)
		}
	})
	// Tests 16-19 and 20-24 use pointer_accessor<Struct, "..."> to validate a
	// pointer against a C++ struct type and extract one field. Go has no
	// compile-time struct reflection, so there is no equivalent.
}
