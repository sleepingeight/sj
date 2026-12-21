package fractured_test

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"reflect"
	"testing"

	"github.com/sleepingeight/sj/internal/fractured"
	"github.com/sleepingeight/sj/internal/number"
	"github.com/sleepingeight/sj/internal/sjerr"
)

type testValue struct {
	kind  fractured.Kind
	b     bool
	num   number.Number
	text  string
	keys  []string
	elems []*testValue
}

func (v *testValue) Kind() fractured.Kind         { return v.kind }
func (v *testValue) Bool() bool                   { return v.b }
func (v *testValue) Number() number.Number        { return v.num }
func (v *testValue) String() string               { return v.text }
func (v *testValue) BigInt() string               { return v.text }
func (v *testValue) Len() int                     { return len(v.elems) }
func (v *testValue) At(index int) fractured.Value { return v.elems[index] }
func (v *testValue) Key(index int) string         { return v.keys[index] }

func (v *testValue) get(key string) (*testValue, error) {
	if v.kind != fractured.KindObject {
		return nil, errors.New("not an object")
	}
	for i, k := range v.keys {
		if k == key {
			return v.elems[i], nil
		}
	}
	return nil, fmt.Errorf("missing key %q", key)
}

func (v *testValue) asInt64() (int64, error) {
	if v.kind != fractured.KindNumber {
		return 0, errors.New("not a number")
	}
	return v.num.Int64()
}

func parseTestValue(input string) (*testValue, error) {
	dec := json.NewDecoder(bytes.NewBufferString(input))
	dec.UseNumber()
	v, err := decodeTestValue(dec)
	if err != nil {
		return nil, err
	}
	if tok, err := dec.Token(); !errors.Is(err, io.EOF) || tok != nil {
		if err == nil {
			err = fmt.Errorf("trailing token %v", tok)
		}
		return nil, err
	}
	return v, nil
}

func decodeTestValue(dec *json.Decoder) (*testValue, error) {
	tok, err := dec.Token()
	if err != nil {
		return nil, err
	}
	switch t := tok.(type) {
	case json.Delim:
		switch t {
		case '[':
			v := &testValue{kind: fractured.KindArray}
			for dec.More() {
				child, err := decodeTestValue(dec)
				if err != nil {
					return nil, err
				}
				v.elems = append(v.elems, child)
			}
			if _, err := dec.Token(); err != nil {
				return nil, err
			}
			return v, nil
		case '{':
			v := &testValue{kind: fractured.KindObject}
			for dec.More() {
				keyTok, err := dec.Token()
				if err != nil {
					return nil, err
				}
				key, ok := keyTok.(string)
				if !ok {
					return nil, fmt.Errorf("object key is %T", keyTok)
				}
				child, err := decodeTestValue(dec)
				if err != nil {
					return nil, err
				}
				v.keys = append(v.keys, key)
				v.elems = append(v.elems, child)
			}
			if _, err := dec.Token(); err != nil {
				return nil, err
			}
			return v, nil
		default:
			return nil, fmt.Errorf("unexpected delimiter %q", t)
		}
	case string:
		return &testValue{kind: fractured.KindString, text: t}, nil
	case json.Number:
		raw := t.String()
		b := []byte(raw + " ")
		_, num, err := number.ParseDOMNumber(b, 0, len(b))
		if err != nil {
			if sjerr.CodeOf(err) == sjerr.CodeBigint {
				return &testValue{kind: fractured.KindBigInt, text: raw}, nil
			}
			return nil, err
		}
		return &testValue{kind: fractured.KindNumber, num: num}, nil
	case bool:
		return &testValue{kind: fractured.KindBool, b: t}, nil
	case nil:
		return &testValue{kind: fractured.KindNull}, nil
	default:
		return nil, fmt.Errorf("unexpected token %T", tok)
	}
}

func formatTestValue(t *testing.T, name, input string, opts fractured.Options) string {
	t.Helper()
	node, err := parseTestValue(input)
	if err != nil {
		t.Fatalf("%s: parse error: %v\ninput: %s", name, err, input)
	}
	return fractured.Format(node, opts)
}

func testValuesEqual(a, b *testValue) bool {
	if a.kind != b.kind {
		return false
	}
	switch a.kind {
	case fractured.KindNull:
		return true
	case fractured.KindBool:
		return a.b == b.b
	case fractured.KindString, fractured.KindBigInt:
		return a.text == b.text
	case fractured.KindNumber:
		if a.num.Kind != b.num.Kind {
			return false
		}
		switch a.num.Kind {
		case number.NumInt64:
			return a.num.I64 == b.num.I64
		case number.NumUint64:
			return a.num.U64 == b.num.U64
		case number.NumFloat64:
			return a.num.F64 == b.num.F64 || (a.num.F64 != a.num.F64 && b.num.F64 != b.num.F64)
		}
		return reflect.DeepEqual(a.num, b.num)
	case fractured.KindArray:
		if len(a.elems) != len(b.elems) {
			return false
		}
		for i := range a.elems {
			if !testValuesEqual(a.elems[i], b.elems[i]) {
				return false
			}
		}
		return true
	case fractured.KindObject:
		if len(a.keys) != len(b.keys) {
			return false
		}
		for i := range a.keys {
			if a.keys[i] != b.keys[i] || !testValuesEqual(a.elems[i], b.elems[i]) {
				return false
			}
		}
		return true
	}
	return false
}

func formatTestString(input string, opts fractured.Options) string {
	node, err := parseTestValue(input)
	if err != nil {
		return input
	}
	return fractured.Format(node, opts)
}

func toFracturedJSONString(v any) (string, error) {
	raw, err := json.Marshal(v)
	if err != nil {
		return "", err
	}
	node, err := parseTestValue(string(raw))
	if err != nil {
		return "", err
	}
	return fractured.Format(node, fractured.DefaultOptions()), nil
}
