package encode

// encoding/json compatibility helpers for the plan encoder: the `,string` and
// `omitempty` struct tag options, map keys beyond strings, and Marshaler
// hooks inside quoted fields.

import (
	"encoding"
	"math"
	"reflect"
	"strconv"

	"github.com/sleepingeight/sj/internal/number"
)

var textMarshalerType = reflect.TypeFor[encoding.TextMarshaler]()

// isPrimitiveMarshalKind reports whether k is a scalar kind that the primitive
// slice and array fast paths encode.
func isPrimitiveMarshalKind(k reflect.Kind) bool {
	switch k {
	case reflect.Int, reflect.Int8, reflect.Int16, reflect.Int32, reflect.Int64,
		reflect.Uint, reflect.Uint8, reflect.Uint16, reflect.Uint32, reflect.Uint64,
		reflect.Uintptr, reflect.Float32, reflect.Float64, reflect.String, reflect.Bool:
		return true
	}
	return false
}

// isSupportedMapKey reports whether the encoder can encode a map with key type t.
func isSupportedMapKey(t reflect.Type) bool {
	switch t.Kind() {
	case reflect.String,
		reflect.Int, reflect.Int8, reflect.Int16, reflect.Int32, reflect.Int64,
		reflect.Uint, reflect.Uint8, reflect.Uint16, reflect.Uint32,
		reflect.Uint64, reflect.Uintptr:
		return true
	case reflect.Interface:
		// Interface key types resolve each key when it is encoded, like
		// encoding/json.
		return true
	}
	return t.Implements(textMarshalerType)
}

// interfaceMapKeyText resolves a map key held in an interface slot to the
// member name that encoding/json writes for it. String and integer dynamic
// keys use their Go string and decimal forms; other keys must implement
// encoding.TextMarshaler. Invalid UTF-8 bytes stay in the returned name and
// the string writer replaces them.
func (o *marshalOut) interfaceMapKeyText(keyVal reflect.Value) (string, bool) {
	if keyVal.IsNil() {
		o.fail(errMarshalIncorrectType)
		return "", false
	}
	k := keyVal.Elem()
	if k.Kind() == reflect.String {
		return k.String(), true
	}
	if k.Kind() == reflect.Pointer && k.IsNil() {
		// Unlike a typed map key, encoding/json rejects a nil pointer held
		// in an interface key slot.
		o.fail(errMarshalIncorrectType)
		return "", false
	}
	if k.Type().NumMethod() != 0 {
		if tm, ok := reflect.TypeAssert[encoding.TextMarshaler](k); ok {
			b, err := tm.MarshalText()
			if err != nil {
				o.fail(err)
				return "", false
			}
			return string(b), true
		}
	}
	switch k.Kind() {
	case reflect.Int, reflect.Int8, reflect.Int16, reflect.Int32, reflect.Int64:
		return strconv.FormatInt(k.Int(), 10), true
	case reflect.Uint, reflect.Uint8, reflect.Uint16, reflect.Uint32,
		reflect.Uint64, reflect.Uintptr:
		return strconv.FormatUint(k.Uint(), 10), true
	}
	o.fail(errMarshalIncorrectType)
	return "", false
}

// marshalerHookOf reports whether v implements one of the encoder's marshal
// hooks. It selects RawJSON before MarshalJSON.
func marshalerHookOf(v any) ([]byte, bool, error) {
	if raw, ok := v.(rawJSONMarshaler); ok {
		b, err := raw.RawJSON()
		return b, true, err
	}
	if m, ok := v.(jsonMarshaler); ok {
		b, err := m.MarshalJSON()
		return b, true, err
	}
	return nil, false, nil
}

// textMarshalerBytes calls encoding.TextMarshaler on rv or, for an
// addressable non-pointer value, on its address.
func textMarshalerBytes(rv reflect.Value) ([]byte, bool, error) {
	check := func(v reflect.Value) ([]byte, bool, error) {
		if !v.CanInterface() || v.Type().NumMethod() == 0 {
			return nil, false, nil
		}
		if tm, ok := reflect.TypeAssert[encoding.TextMarshaler](v); ok {
			b, err := tm.MarshalText()
			return b, true, err
		}
		return nil, false, nil
	}
	if !rv.IsValid() || rv.Kind() == reflect.Interface {
		return nil, false, nil
	}
	if b, ok, err := check(rv); ok {
		return b, true, err
	}
	if rv.Kind() != reflect.Pointer && rv.CanAddr() && rv.Addr().CanInterface() {
		return check(rv.Addr())
	}
	return nil, false, nil
}

// marshalerHookBytes calls a marshal hook on rv or, for an addressable
// non-pointer value, on its address. This matches the encoding/json rules for
// Marshaler methods with pointer receivers.
func marshalerHookBytes(rv reflect.Value) ([]byte, bool, error) {
	if !rv.IsValid() || rv.Kind() == reflect.Interface {
		return nil, false, nil
	}
	if rv.CanInterface() && rv.Type().NumMethod() != 0 {
		if b, ok, err := marshalerHookOf(rv.Interface()); ok {
			return b, true, err
		}
	}
	if rv.Kind() != reflect.Pointer && rv.CanAddr() && rv.Addr().CanInterface() &&
		rv.Addr().Type().NumMethod() != 0 {
		if b, ok, err := marshalerHookOf(rv.Addr().Interface()); ok {
			return b, true, err
		}
	}
	return nil, false, nil
}

// marshalQuotedValue encodes a struct field tagged with the `,string` tag
// option: the JSON encoding of the scalar value becomes the content of a JSON
// string. The code therefore encodes strings two times. It follows pointers
// and interfaces, encodes nil as null, and gives Marshaler hooks priority over
// quotes, as encoding/json does.
func marshalQuotedValue(
	dst []byte,
	rv reflect.Value,
	escapeHTML, fastStrings bool,
) ([]byte, error) {
	if !rv.IsValid() {
		return append(dst, "null"...), nil
	}
	if rv.Kind() == reflect.Pointer || rv.Kind() == reflect.Interface {
		if rv.IsNil() {
			return append(dst, "null"...), nil
		}
		return marshalQuotedValue(dst, rv.Elem(), escapeHTML, fastStrings)
	}
	if rv.Type() == stdNumberType {
		lit, err := numberLiteral(rv.String())
		if err != nil {
			// encoding/json quotes the value before it calls the Number hook, so the
			// error names the quoted text.
			return dst, &NumberLiteralError{Literal: "\"" + rv.String() + "\""}
		}
		if fastStrings {
			return appendJSONStringRawString(dst, lit), nil
		}
		return appendJSONStringString(dst, lit, escapeHTML), nil
	}
	if b, ok, err := marshalerHookBytes(rv); ok {
		if err != nil {
			return dst, err
		}
		if fastStrings {
			return appendJSONStringRaw(dst, b), nil
		}
		if out, ok := appendCompactRaw(dst, b, escapeHTML); ok {
			return out, nil
		}
		err := rawJSONError(b)
		if err == nil {
			err = errRawInvalidJSON
		}
		return dst, err
	}
	if b, ok, err := textMarshalerBytes(rv); ok {
		if err != nil {
			return dst, err
		}
		if fastStrings {
			return appendJSONStringRaw(dst, b), nil
		}
		return appendJSONString(dst, b, escapeHTML), nil
	}
	switch rv.Kind() {
	case reflect.String:
		var tmp [64]byte
		if fastStrings {
			inner := appendJSONStringRawString(tmp[:0], rv.String())
			return appendJSONStringRaw(dst, inner), nil
		}
		inner := appendJSONStringString(tmp[:0], rv.String(), escapeHTML)
		return appendJSONString(dst, inner, escapeHTML), nil
	case reflect.Bool:
		if fastStrings {
			if rv.Bool() {
				return append(dst, "\"true\""...), nil
			}
			return append(dst, "\"false\""...), nil
		}
		if rv.Bool() {
			return appendJSONStringString(dst, "true", escapeHTML), nil
		}
		return appendJSONStringString(dst, "false", escapeHTML), nil
	case reflect.Int, reflect.Int8, reflect.Int16, reflect.Int32, reflect.Int64:
		dst = append(dst, '"')
		dst = number.AppendIntDecimal(dst, rv.Int())
		return append(dst, '"'), nil
	case reflect.Uint, reflect.Uint8, reflect.Uint16, reflect.Uint32,
		reflect.Uint64, reflect.Uintptr:
		dst = append(dst, '"')
		dst = number.AppendUintDecimal(dst, rv.Uint())
		return append(dst, '"'), nil
	case reflect.Float32, reflect.Float64:
		f := rv.Float()
		if math.IsNaN(f) || math.IsInf(f, 0) {
			if rv.Kind() == reflect.Float32 {
				return dst, float32Error(float32(f))
			}
			return dst, float64Error(f)
		}
		dst = append(dst, '"')
		if rv.Kind() == reflect.Float32 {
			dst = number.AppendFloat32Decimal(dst, float32(f))
		} else {
			dst = number.AppendFloat64Decimal(dst, f)
		}
		return append(dst, '"'), nil
	}
	return dst, errMarshalIncorrectType
}
