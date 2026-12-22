package ondemand_test

// Ports tests/ondemand/compile_time_no_validation_tests.cpp.
//
// The C++ accessors parse the path at compile time without a struct type. Go
// has no compile-time reflection, so each case runs the same lookup through
// AtPointer or AtPath.

import (
	"testing"

	"github.com/sleepingeight/sj/ondemand"
)

const odCTNoValidationJSON = `{
  "name": "Alice",
  "age": 30,
  "address": {
    "city": "Boston",
    "zip": 12345
  },
  "scores": [95, 87, 92]
}`

func TestOnDemandCompileTimeNoValidationParity(t *testing.T) {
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

	t.Run("pointer simple field", func(t *testing.T) {
		if got := readString(odCTPointer(t, odCTNoValidationJSON, "/name")); got != "Alice" {
			t.Fatalf("name=%q", got)
		}
	})
	t.Run("pointer integer field", func(t *testing.T) {
		if got := readInt(odCTPointer(t, odCTNoValidationJSON, "/age")); got != 30 {
			t.Fatalf("age=%d", got)
		}
	})
	t.Run("pointer nested field", func(t *testing.T) {
		if got := readString(
			odCTPointer(t, odCTNoValidationJSON, "/address/city"),
		); got != "Boston" {
			t.Fatalf("city=%q", got)
		}
	})
	t.Run("pointer nested integer", func(t *testing.T) {
		if got := readInt(odCTPointer(t, odCTNoValidationJSON, "/address/zip")); got != 12345 {
			t.Fatalf("zip=%d", got)
		}
	})
	t.Run("pointer array access", func(t *testing.T) {
		if got := readInt(odCTPointer(t, odCTNoValidationJSON, "/scores/1")); got != 87 {
			t.Fatalf("score=%d", got)
		}
	})
	t.Run("path simple field", func(t *testing.T) {
		if got := readString(odCTPath(t, odCTNoValidationJSON, ".name")); got != "Alice" {
			t.Fatalf("name=%q", got)
		}
	})
	t.Run("path nested dot notation", func(t *testing.T) {
		if got := readString(odCTPath(t, odCTNoValidationJSON, ".address.city")); got != "Boston" {
			t.Fatalf("city=%q", got)
		}
	})
	t.Run("path array access", func(t *testing.T) {
		if got := readInt(odCTPath(t, odCTNoValidationJSON, ".scores[1]")); got != 87 {
			t.Fatalf("score=%d", got)
		}
	})
	t.Run("path bracket notation", func(t *testing.T) {
		if got := readInt(odCTPath(t, odCTNoValidationJSON, `["age"]`)); got != 30 {
			t.Fatalf("age=%d", got)
		}
	})
	t.Run("path mixed notation", func(t *testing.T) {
		if got := readInt(odCTPath(t, odCTNoValidationJSON, `.address["zip"]`)); got != 12345 {
			t.Fatalf("zip=%d", got)
		}
	})
	t.Run("path all bracket notation", func(t *testing.T) {
		if got := readString(
			odCTPath(t, odCTNoValidationJSON, `["address"]["city"]`),
		); got != "Boston" {
			t.Fatalf("city=%q", got)
		}
	})
	t.Run("path with root prefix", func(t *testing.T) {
		if got := readString(odCTPath(t, odCTNoValidationJSON, "$.name")); got != "Alice" {
			t.Fatalf("name=%q", got)
		}
	})
}
