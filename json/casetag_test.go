package json_test

import (
	stdjson "encoding/json"
	"reflect"
	"testing"

	sjjson "github.com/sleepingeight/sj/json"
)

type caseStrictStruct struct {
	Value string `json:"value,case:strict"`
	Other string `json:"other"`
}

type caseStrictNested struct {
	Inner caseStrictStruct   `json:"inner"`
	List  []caseStrictStruct `json:"list"`
}

// TestCaseStrictDifferential checks that the `case:strict` tag option turns
// off the case-insensitive field match, as encoding/json does. Fields without
// the option match field names without case sensitivity.
func TestCaseStrictDifferential(t *testing.T) {
	inputs := []string{
		`{"value":"kept"}`,
		`{"Value":"other"}`,
		`{"VALUE":"other"}`,
		`{"value":"kept","Value":"other"}`,
		`{"Value":"other","value":"kept"}`,
		`{"value":"a","Value":"b","VALUE":"c"}`,
		`{"other":"x"}`,
		`{"Other":"x"}`,
		`{"OTHER":"x","other":"y"}`,
		`{"value":"v","Other":"o"}`,
		`{"inner":{"Value":"bad","value":"good"},"list":[{"Other":"o"},{"Value":"bad"}]}`,
		`{"value":1}`,
		`{"Value":1}`,
		`{"value":null}`,
		`{"Value":null}`,
	}
	for _, in := range inputs {
		var stdVal, sjVal caseStrictNested
		stdErr := stdjson.Unmarshal([]byte(in), &stdVal)
		sjErr := sjjson.Unmarshal([]byte(in), &sjVal)
		if (stdErr == nil) != (sjErr == nil) {
			t.Fatalf("%s: std err=%v, sj err=%v", in, stdErr, sjErr)
		}
		if !reflect.DeepEqual(stdVal, sjVal) {
			t.Fatalf("%s: std=%+v sj=%+v", in, stdVal, sjVal)
		}
	}
}
