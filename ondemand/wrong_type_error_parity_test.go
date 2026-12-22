//nolint:lll // Verbatim C++ JSON inputs and long test tables.
package ondemand_test

import (
	"testing"

	"github.com/sleepingeight/sj"
	"github.com/sleepingeight/sj/ondemand"
)

// This file mirrors tests/ondemand/ondemand_wrong_type_error_tests.cpp.
// The C++ result-wrapper macros collapse to Go's (value, error) getters; each
// case runs on the document root and on a value reached through {"a": ...}.

type wrongTypeGetter struct {
	name string
	doc  func(*ondemand.Document) error
	val  func(ondemand.Value) error
}

func wrongTypeGetters() []wrongTypeGetter {
	return []wrongTypeGetter{
		{"array", func(d *ondemand.Document) error { _, err := d.Root().Array(); return err },
			func(v ondemand.Value) error { _, err := v.Array(); return err }},
		{"object", func(d *ondemand.Document) error { _, err := d.Root().Object(); return err },
			func(v ondemand.Value) error { _, err := v.Object(); return err }},
		{"bool", func(d *ondemand.Document) error { _, err := d.Bool(); return err },
			func(v ondemand.Value) error { _, err := v.Bool(); return err }},
		{"int64", func(d *ondemand.Document) error { _, err := d.Int64(); return err },
			func(v ondemand.Value) error { _, err := v.Int64(); return err }},
		{"uint64", func(d *ondemand.Document) error { _, err := d.Uint64(); return err },
			func(v ondemand.Value) error { _, err := v.Uint64(); return err }},
		{"double", func(d *ondemand.Document) error { _, err := d.Float64(); return err },
			func(v ondemand.Value) error { _, err := v.Float64(); return err }},
		{"string", func(d *ondemand.Document) error { _, err := d.String(); return err },
			func(v ondemand.Value) error { _, err := v.String(); return err }},
		{
			"raw_json_string",
			func(d *ondemand.Document) error { _, err := d.Root().Raw(); return err },
			func(v ondemand.Value) error { _, err := v.Raw(); return err },
		},
	}
}

func checkWrongType(t *testing.T, json string, getter wrongTypeGetter) {
	t.Helper()
	var p ondemand.Parser
	doc, err := p.Iterate([]byte(json))
	if err != nil {
		t.Fatalf("Iterate(%q): %v", json, err)
	}
	if err := getter.doc(doc); sj.CodeOf(err) != sj.CodeIncorrectType {
		t.Errorf("%s on %q (document) = %v, want INCORRECT_TYPE", getter.name, json, err)
	}

	obj, err := p.Iterate([]byte(`{ "a": ` + json + ` }`))
	if err != nil {
		t.Fatalf("Iterate object for %q: %v", json, err)
	}
	val, err := obj.FindField("a")
	if err != nil {
		t.Fatalf("FindField(a) for %q: %v", json, err)
	}
	if err := getter.val(val); sj.CodeOf(err) != sj.CodeIncorrectType {
		t.Errorf("%s on %q (value) = %v, want INCORRECT_TYPE", getter.name, json, err)
	}
}

func TestOnDemandWrongTypeErrorParity(t *testing.T) {
	getters := wrongTypeGetters()
	for _, tc := range []struct {
		json  string
		types []string
	}{
		{`[]`, []string{"object", "bool", "int64", "uint64", "double", "string", "raw_json_string"}},
		{`{}`, []string{"array", "bool", "int64", "uint64", "double", "string", "raw_json_string"}},
		{`true`, []string{"array", "object", "int64", "uint64", "double", "string", "raw_json_string"}},
		{`false`, []string{"array", "object", "int64", "uint64", "double", "string", "raw_json_string"}},
		{`null`, []string{"array", "object", "int64", "uint64", "double", "string", "raw_json_string"}},
		{`1`, []string{"array", "object", "bool", "string", "raw_json_string"}},
		{`-1`, []string{"array", "object", "bool", "uint64", "string", "raw_json_string"}},
		{`1.1`, []string{"array", "object", "bool", "int64", "uint64", "string", "raw_json_string"}},
		{`-9223372036854775809`, []string{"array", "object", "bool", "int64", "uint64", "string", "raw_json_string"}},
		{`9223372036854775808`, []string{"array", "object", "bool", "int64", "string", "raw_json_string"}},
		{`18446744073709551616`, []string{"array", "object", "bool", "int64", "uint64", "string", "raw_json_string"}},
	} {
		for _, typeName := range tc.types {
			for _, getter := range getters {
				if getter.name != typeName {
					continue
				}
				t.Run(tc.json+"/"+typeName, func(t *testing.T) {
					checkWrongType(t, tc.json, getter)
				})
			}
		}
	}
}
