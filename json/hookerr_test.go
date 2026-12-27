package json_test

import (
	stdjson "encoding/json"
	jsonv2 "encoding/json/v2"
	"errors"
	"testing"

	sjjson "github.com/sleepingeight/sj/json"
)

// v2HookInner decodes through encoding/json/v2 as libraries for Go 1.27 do,
// so its errors are *jsonv2.SemanticError values.
type v2HookInner struct {
	Items []string `json:"items"`
}

func (h *v2HookInner) UnmarshalJSON(b []byte) error {
	type alias v2HookInner
	var x alias
	if err := jsonv2.Unmarshal(b, &x); err != nil {
		return err
	}
	*h = v2HookInner(x)
	return nil
}

type v2HookRoot struct {
	Hooks map[string]*v2HookInner `json:"hooks"`
	List  []v2HookInner           `json:"list"`
}

type plainErrHook struct{}

var errPlainHook = errors.New("plain hook failure")

func (*plainErrHook) UnmarshalJSON([]byte) error { return errPlainHook }

// TestJSONv2HookErrorDifferential checks that a jsonv2.SemanticError from an
// UnmarshalJSON hook becomes the v1 *UnmarshalTypeError that encoding/json
// produces. The error keeps the struct name and the field path from the root.
func TestJSONv2HookErrorDifferential(t *testing.T) {
	inputs := []string{
		`{"hooks":{"a":{"items":{}}}}`,
		`{"hooks":{"a":{"items":[1]}}}`,
		`{"hooks":{"a":{"items":["x",2]}}}`,
		`{"hooks":{"a":"bad"}}`,
		`{"list":[{"items":{}}]}`,
		`{"list":[{"items":["ok"]},{"items":1}]}`,
		`{"hooks":{"a":{"items":null}}}`,
	}
	for _, in := range inputs {
		var stdV, sjV v2HookRoot
		stdErr := stdjson.Unmarshal([]byte(in), &stdV)
		sjErr := sjjson.Unmarshal([]byte(in), &sjV)
		if (stdErr == nil) != (sjErr == nil) {
			t.Fatalf("%s: std err=%v, sj err=%v", in, stdErr, sjErr)
		}
		if stdErr == nil {
			continue
		}
		var stdUTE, sjUTE *stdjson.UnmarshalTypeError
		if !errors.As(stdErr, &stdUTE) || !errors.As(sjErr, &sjUTE) {
			t.Fatalf("%s: error types std=%T sj=%T", in, stdErr, sjErr)
		}
		if stdErr.Error() != sjErr.Error() {
			t.Fatalf("%s: message\nstd: %v\nsj:  %v", in, stdErr, sjErr)
		}
		if stdUTE.Struct != sjUTE.Struct || stdUTE.Field != sjUTE.Field ||
			stdUTE.Value != sjUTE.Value || stdUTE.Type != sjUTE.Type {
			t.Fatalf("%s: fields\nstd: %+v\nsj:  %+v", in, stdUTE, sjUTE)
		}
	}

	// A hook on the root type reports the root name and its own path.
	var stdH, sjH v2HookInner
	stdErr := stdjson.Unmarshal([]byte(`{"items":{}}`), &stdH)
	sjErr := sjjson.Unmarshal([]byte(`{"items":{}}`), &sjH)
	if stdErr == nil || sjErr == nil || stdErr.Error() != sjErr.Error() {
		t.Fatalf("root hook: std=%v sj=%v", stdErr, sjErr)
	}
	// A hook error that is not a jsonv2 error passes through unchanged.
	stdP := &plainErrHook{}
	sjP := &plainErrHook{}
	stdErr = stdjson.Unmarshal([]byte(`{}`), stdP)
	sjErr = sjjson.Unmarshal([]byte(`{}`), sjP)
	if stdErr != errPlainHook || sjErr != errPlainHook {
		t.Fatalf("plain hook error: std=%v sj=%v", stdErr, sjErr)
	}
}
