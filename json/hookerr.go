package json

import (
	stdjson "encoding/json"
	"encoding/json/jsontext"
	jsonv2 "encoding/json/v2"
	"fmt"
	"reflect"
	"strconv"
	"strings"
)

// Go 1.27's encoding/json uses encoding/json/v2. When a user UnmarshalJSON hook
// returns a *jsonv2.SemanticError, the standard library rewrites it into the
// v1 *UnmarshalTypeError shape. The field path comes from the document root.
// hookSemanticError applies the same rewrite. Hooks that decode through
// encoding/json/v2 therefore produce the same errors through this package.

const (
	v2ErrNonNilReference = "value must be passed as a non-nil pointer reference"
	v2ErrNilInterface    = "cannot derive concrete type for nil interface with finite type set"
)

func hookSemanticError(err error, root any) (bool, error) {
	se, ok := err.(*jsonv2.SemanticError)
	if !ok {
		return false, nil
	}
	if se.Err != nil {
		switch se.Err.Error() {
		case v2ErrNonNilReference:
			return true, &stdjson.InvalidUnmarshalError{Type: se.GoType}
		case v2ErrNilInterface:
			se.Err = nil
		}
	}
	if se.Err == jsonv2.ErrUnknownName {
		return true, fmt.Errorf("json: unknown field %q", se.JSONPointer.LastToken())
	}
	return true, semanticToTypeError(se, root)
}

func semanticToTypeError(se *jsonv2.SemanticError, root any) *stdjson.UnmarshalTypeError {
	var value string
	switch se.JSONKind {
	case 'n', '"', '0':
		value = se.JSONKind.String()
	case 'f', 't':
		value = "bool"
	case '[', ']':
		value = "array"
	case '{', '}':
		value = "object"
	}
	jsonValue := se.JSONValue
	innerErr := se.Err
	if len(jsonValue) > 0 {
		isStrconvError := innerErr == strconv.ErrRange || innerErr == strconv.ErrSyntax
		if isStrconvError && isNumericKind(se.GoType) {
			value = "number"
			if se.JSONKind == '"' {
				jsonValue, _ = jsontext.AppendUnquote(nil, jsonValue)
			}
			innerErr = nil
		}
		value += " " + string(jsonValue)
	}
	var rootName string
	if t := reflect.TypeOf(root); t != nil && se.JSONPointer != "" {
		if t.Kind() == reflect.Pointer {
			t = t.Elem()
		}
		rootName = t.Name()
	}
	fieldPath := strings.TrimPrefix(string(se.JSONPointer), "/")
	fieldPath = strings.ReplaceAll(fieldPath, "/", ".")
	return &stdjson.UnmarshalTypeError{
		Value:  value,
		Type:   se.GoType,
		Offset: se.ByteOffset,
		Struct: rootName,
		Field:  fieldPath,
		Err:    innerErr,
	}
}

func isNumericKind(t reflect.Type) bool {
	if t == nil {
		return false
	}
	switch t.Kind() {
	case reflect.Int, reflect.Int8, reflect.Int16, reflect.Int32, reflect.Int64,
		reflect.Uint, reflect.Uint8, reflect.Uint16, reflect.Uint32, reflect.Uint64,
		reflect.Uintptr, reflect.Float32, reflect.Float64:
		return true
	}
	return false
}
