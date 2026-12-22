package ondemand_test

// Ports the runtime lookups of tests/ondemand/compile_time_json_path_tests.cpp.
//
// The C++ accessors are compile-time templates; Go runs the same JSONPath
// expressions through Document.AtPath.

import (
	"testing"

	"github.com/sleepingeight/sj/ondemand"
)

const odCTPersonJSON = `
{
  "name": "Jane Smith",
  "age": 28,
  "address": {
    "street": "123 Main St",
    "city": "Springfield",
    "zip": 12345,
    "location": {
      "latitude": 42.1234,
      "longitude": -71.5678
    }
  },
  "emails": ["jane@example.com", "jane.smith@work.com"]
}
`

func TestOnDemandCompileTimeJSONPathParity(t *testing.T) {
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

	cases := []struct {
		name string
		json string
		path string
		read func(ondemand.Value) any
		want any
	}{
		{
			"nested struct path",
			odCTPersonJSON,
			".address.city",
			func(v ondemand.Value) any { return readString(v) },
			"Springfield",
		},
		{
			"nested bracket notation",
			odCTPersonJSON,
			`["address"]["location"]["longitude"]`,
			func(v ondemand.Value) any { return readDouble(v) },
			-71.5678,
		},
		{
			"mixed notation",
			odCTPersonJSON,
			`.address["zip"]`,
			func(v ondemand.Value) any { return readInt(v) },
			int64(12345),
		},
		{
			"extract field path simple",
			odCTUserJSON,
			".name",
			func(v ondemand.Value) any { return readString(v) },
			"John Doe",
		},
		{
			"extract field path integer",
			odCTUserJSON,
			".age",
			func(v ondemand.Value) any { return readInt(v) },
			int64(30),
		},
		{
			"extract field path bracket",
			odCTUserJSON,
			`["email"]`,
			func(v ondemand.Value) any { return readString(v) },
			"john@example.com",
		},
		{
			"path nested dot notation",
			odCTPersonJSON,
			".address.street",
			func(v ondemand.Value) any { return readString(v) },
			"123 Main St",
		},
		{
			"path deep nested",
			odCTPersonJSON,
			".address.location.latitude",
			func(v ondemand.Value) any { return readDouble(v) },
			42.1234,
		},
		{
			"path all bracket notation",
			odCTPersonJSON,
			`["address"]["city"]`,
			func(v ondemand.Value) any { return readString(v) },
			"Springfield",
		},
		{
			"path mixed notation integer",
			odCTPersonJSON,
			`["age"]`,
			func(v ondemand.Value) any { return readInt(v) },
			int64(28),
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			got := tc.read(odCTPath(t, tc.json, tc.path))
			if got != tc.want {
				t.Fatalf("%s = %v, want %v", tc.path, got, tc.want)
			}
		})
	}
}
