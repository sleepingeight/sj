package json_test

import (
	stdjson "encoding/json"
	"reflect"
	"testing"

	sjjson "github.com/sleepingeight/sj/json"
)

// TestNumberAliasDifferential checks that Number is an alias of
// encoding/json.Number. Values, type switches, and the encode and decode
// semantics of literals match the standard library type.
func TestNumberAliasDifferential(t *testing.T) {
	if reflect.TypeFor[sjjson.Number]() != reflect.TypeFor[stdjson.Number]() {
		t.Fatalf("sjjson.Number (%v) is not encoding/json.Number (%v)",
			reflect.TypeFor[sjjson.Number](), reflect.TypeFor[stdjson.Number]())
	}
	type numStruct struct {
		N sjjson.Number  `json:"n"`
		S sjjson.Number  `json:"s,string"`
		P *sjjson.Number `json:"p,omitempty"`
		O sjjson.Number  `json:"o,omitempty"`
	}
	type stdStruct struct {
		N stdjson.Number  `json:"n"`
		S stdjson.Number  `json:"s,string"`
		P *stdjson.Number `json:"p,omitempty"`
		O stdjson.Number  `json:"o,omitempty"`
	}
	val := sjjson.Number("2.5")
	pval := sjjson.Number("7")
	sjIn := numStruct{N: "1.5", S: "2.5", P: &pval}
	stdIn := stdStruct{N: "1.5", S: "2.5", P: &pval}

	sjOut, sjErr := sjjson.Marshal(sjIn)
	stdOut, stdErr := stdjson.Marshal(stdIn)
	if sjErr != nil || stdErr != nil || string(sjOut) != string(stdOut) {
		t.Fatalf("marshal struct: sj=%q,%v std=%q,%v", sjOut, sjErr, stdOut, stdErr)
	}
	_ = val

	encodings := []struct {
		name string
		sj   func() ([]byte, error)
		std  func() ([]byte, error)
	}{
		{"top-level", func() ([]byte, error) { return sjjson.Marshal(sjjson.Number("3.5")) },
			func() ([]byte, error) { return stdjson.Marshal(stdjson.Number("3.5")) }},
		{"empty", func() ([]byte, error) { return sjjson.Marshal(sjjson.Number("")) },
			func() ([]byte, error) { return stdjson.Marshal(stdjson.Number("")) }},
		{"slice", func() ([]byte, error) { return sjjson.Marshal([]sjjson.Number{"1", "", "2.5"}) },
			func() ([]byte, error) { return stdjson.Marshal([]stdjson.Number{"1", "", "2.5"}) }},
		{"map value", func() ([]byte, error) {
			return sjjson.Marshal(map[string]sjjson.Number{"b": "2", "a": "1"})
		}, func() ([]byte, error) {
			return stdjson.Marshal(map[string]stdjson.Number{"b": "2", "a": "1"})
		}},
		{"map key", func() ([]byte, error) {
			return sjjson.Marshal(map[sjjson.Number]int{"10": 1, "2": 2})
		}, func() ([]byte, error) {
			return stdjson.Marshal(map[stdjson.Number]int{"10": 1, "2": 2})
		}},
		{"any", func() ([]byte, error) {
			var v any = sjjson.Number("3.5")
			return sjjson.Marshal(v)
		}, func() ([]byte, error) {
			var v any = stdjson.Number("3.5")
			return stdjson.Marshal(v)
		}},
		{"pointer", func() ([]byte, error) { return sjjson.Marshal(&pval) },
			func() ([]byte, error) { return stdjson.Marshal(&pval) }},
		{"invalid", func() ([]byte, error) { return sjjson.Marshal(sjjson.Number("12x")) },
			func() ([]byte, error) { return stdjson.Marshal(stdjson.Number("12x")) }},
	}
	for _, tc := range encodings {
		sjB, sjE := tc.sj()
		stdB, stdE := tc.std()
		if string(sjB) != string(stdB) || (sjE == nil) != (stdE == nil) {
			t.Fatalf("%s: sj=%q,%v std=%q,%v", tc.name, sjB, sjE, stdB, stdE)
		}
		if sjE != nil && sjE.Error() != stdE.Error() {
			t.Fatalf("%s: error sj=%q std=%q", tc.name, sjE.Error(), stdE.Error())
		}
	}

	decodes := []string{
		`1.5`, `1.5e3`, `"1.5"`, `"1e5"`, `null`, `-0`, `true`, `{}`, `[1]`, `"x"`, `""`,
	}
	for _, in := range decodes {
		stdV := stdjson.Number("preset")
		sjV := sjjson.Number("preset")
		stdE := stdjson.Unmarshal([]byte(in), &stdV)
		sjE := sjjson.Unmarshal([]byte(in), &sjV)
		if string(stdV) != string(sjV) || (stdE == nil) != (sjE == nil) {
			t.Fatalf("Unmarshal(%s): sj=%q,%v std=%q,%v", in, sjV, sjE, stdV, stdE)
		}
		if stdE != nil && sjE.Error() != stdE.Error() {
			t.Fatalf("Unmarshal(%s) error: sj=%q std=%q", in, sjE.Error(), stdE.Error())
		}
	}
}
