package builder

import (
	"reflect"
	"strings"
	"unsafe"

	"github.com/sleepingeight/sj"
	"github.com/sleepingeight/sj/internal/number"
	"github.com/sleepingeight/sj/ondemand"
)

// RawMessage is a raw JSON value emitted as-is by Marshal. It is the same
// type as ondemand.RawMessage so decoded raw fields can be marshalled back.
type RawMessage = ondemand.RawMessage

// RawString is a raw JSON string token emitted as-is by Marshal. It is the
// same type as ondemand.RawString.
type RawString = ondemand.RawString

var (
	rawMessageType          = reflect.TypeFor[RawMessage]()
	rawStringType           = reflect.TypeFor[RawString]()
	errMarshalIncorrectType = sj.ErrorAt(sj.CodeIncorrectType, -1)
	errMarshalOutOfCapacity = sj.ErrorAt(sj.CodeOutOfCapacity, -1)
)

type jsonMarshaler interface {
	MarshalJSON() ([]byte, error)
}

type rawJSONMarshaler interface {
	RawJSON() ([]byte, error)
}

// Marshal encodes v as JSON. Structs use exported fields and `json` tags.
// Maps must have string keys. RawMessage and RawString values are emitted
// as-is. Values implementing MarshalJSON or RawJSON are emitted through
// those hooks.
func Marshal(v any) ([]byte, error) {
	return MarshalInto(nil, v)
}

// MarshalInto appends the JSON encoding of v to dst, reusing dst's capacity.
// It mirrors the C++ to_json(value, out) reuse form.
func MarshalInto(dst []byte, v any) ([]byte, error) {
	switch x := v.(type) {
	case []uint16:
		return marshalUnsigned16Slice(dst, x)
	case []int64:
		return marshalSignedSlice(dst, x, 21)
	case []uint64:
		return marshalUnsignedSlice(dst, x, 21)
	case []int32:
		return marshalSignedSlice(dst, x, 12)
	case []int16:
		return marshalSignedSlice(dst, x, 7)
	case []int8:
		return marshalSignedSlice(dst, x, 5)
	case []int:
		if unsafe.Sizeof(int(0)) == 8 {
			return marshalSignedSlice(dst, x, 21)
		}
		return marshalSignedSlice(dst, x, 12)
	case []uint32:
		return marshalUnsignedSlice(dst, x, 11)
	case []uint:
		if unsafe.Sizeof(uint(0)) == 8 {
			return marshalUnsignedSlice(dst, x, 21)
		}
		return marshalUnsignedSlice(dst, x, 11)
	case []uintptr:
		return marshalUnsignedSlice(dst, x, 21)
	case []float64:
		return marshalFloat64Slice(dst, x)
	case []float32:
		return marshalFloat32Slice(dst, x)
	case []string:
		return marshalStringSlice(dst, x)
	case []bool:
		return marshalBoolSlice(dst, x)
	case []byte:
		return appendJSONString(dst, x), nil
	}
	return marshalValue(dst, reflect.ValueOf(v))
}

// ToJSON encodes a Go value as JSON via reflection. It is the analogue of C++
// to_json with reflection. The type parameter keeps concrete slice values out
// of interface boxing on the fast paths.
func ToJSON[T any](v T) ([]byte, error) { return ToJSONInto(nil, v) }

// ToJSONInto appends the JSON encoding of v to dst, reusing its capacity like
// C++ to_json(value, out).
func ToJSONInto[T any](dst []byte, v T) ([]byte, error) {
	switch x := any(v).(type) {
	case []uint16:
		return marshalUnsigned16Slice(dst, x)
	case []int64:
		return marshalSignedSlice(dst, x, 21)
	case []uint64:
		return marshalUnsignedSlice(dst, x, 21)
	case []int32:
		return marshalSignedSlice(dst, x, 12)
	case []int16:
		return marshalSignedSlice(dst, x, 7)
	case []int8:
		return marshalSignedSlice(dst, x, 5)
	case []int:
		if unsafe.Sizeof(int(0)) == 8 {
			return marshalSignedSlice(dst, x, 21)
		}
		return marshalSignedSlice(dst, x, 12)
	case []uint32:
		return marshalUnsignedSlice(dst, x, 11)
	case []uint:
		if unsafe.Sizeof(uint(0)) == 8 {
			return marshalUnsignedSlice(dst, x, 21)
		}
		return marshalUnsignedSlice(dst, x, 11)
	case []uintptr:
		return marshalUnsignedSlice(dst, x, 21)
	case []float64:
		return marshalFloat64Slice(dst, x)
	case []float32:
		return marshalFloat32Slice(dst, x)
	case []string:
		return marshalStringSlice(dst, x)
	case []bool:
		return marshalBoolSlice(dst, x)
	case []byte:
		return appendJSONString(dst, x), nil
	}
	return MarshalInto(dst, v)
}

func isPrimitiveMarshalKind(k reflect.Kind) bool {
	switch k {
	case reflect.Int, reflect.Int8, reflect.Int16, reflect.Int32, reflect.Int64,
		reflect.Uint, reflect.Uint8, reflect.Uint16, reflect.Uint32, reflect.Uint64,
		reflect.Uintptr, reflect.Float32, reflect.Float64, reflect.String, reflect.Bool:
		return true
	}
	return false
}

func marshalValue(dst []byte, rv reflect.Value) ([]byte, error) {
	if !rv.IsValid() {
		return append(dst, "null"...), nil
	}
	if (rv.Kind() == reflect.Pointer || rv.Kind() == reflect.Interface) && rv.IsNil() {
		return append(dst, "null"...), nil
	}
	if rv.Type() == rawMessageType || rv.Type() == rawStringType {
		b := rv.Bytes()
		if b == nil {
			return append(dst, "null"...), nil
		}
		return append(dst, b...), nil
	}
	if rv.Kind() != reflect.Interface && rv.CanInterface() && rv.Type().NumMethod() != 0 {
		v := rv.Interface()
		if raw, ok := v.(rawJSONMarshaler); ok {
			b, err := raw.RawJSON()
			if err != nil {
				return dst, err
			}
			return append(dst, b...), nil
		}
		if m, ok := v.(jsonMarshaler); ok {
			b, err := m.MarshalJSON()
			if err != nil {
				return dst, err
			}
			return append(dst, b...), nil
		}
	}
	switch rv.Kind() {
	case reflect.Pointer, reflect.Interface:
		return marshalValue(dst, rv.Elem())
	case reflect.String:
		return appendJSONStringString(dst, rv.String()), nil
	case reflect.Bool:
		if rv.Bool() {
			return append(dst, "true"...), nil
		}
		return append(dst, "false"...), nil
	case reflect.Int, reflect.Int8, reflect.Int16, reflect.Int32, reflect.Int64:
		return number.AppendIntDecimal(dst, rv.Int()), nil
	case reflect.Uint, reflect.Uint8, reflect.Uint16, reflect.Uint32,
		reflect.Uint64, reflect.Uintptr:
		return number.AppendUintDecimal(dst, rv.Uint()), nil
	case reflect.Float32:
		return number.AppendFloat32Decimal(dst, float32(rv.Float())), nil
	case reflect.Float64:
		return number.AppendFloat64Decimal(dst, rv.Float()), nil
	case reflect.Slice:
		elemType := rv.Type().Elem()
		if elemType.Kind() == reflect.Uint8 {
			return appendJSONString(dst, rv.Bytes()), nil
		}
		if elemType.PkgPath() == "" && isPrimitiveMarshalKind(elemType.Kind()) {
			n := rv.Len()
			var ptr unsafe.Pointer
			if n > 0 {
				ptr = rv.UnsafePointer()
			}
			switch elemType.Kind() {
			case reflect.Int:
				per := 12
				if unsafe.Sizeof(int(0)) == 8 {
					per = 21
				}
				return marshalSignedSlice(dst, unsafe.Slice((*int)(ptr), n), per)
			case reflect.Int8:
				return marshalSignedSlice(dst, unsafe.Slice((*int8)(ptr), n), 5)
			case reflect.Int16:
				return marshalSignedSlice(dst, unsafe.Slice((*int16)(ptr), n), 7)
			case reflect.Int32:
				return marshalSignedSlice(dst, unsafe.Slice((*int32)(ptr), n), 12)
			case reflect.Int64:
				return marshalSignedSlice(dst, unsafe.Slice((*int64)(ptr), n), 21)
			case reflect.Uint:
				per := 11
				if unsafe.Sizeof(uint(0)) == 8 {
					per = 21
				}
				return marshalUnsignedSlice(dst, unsafe.Slice((*uint)(ptr), n), per)
			case reflect.Uint8:
				return marshalUnsignedSlice(dst, unsafe.Slice((*uint8)(ptr), n), 4)
			case reflect.Uint16:
				return marshalUnsignedSlice(dst, unsafe.Slice((*uint16)(ptr), n), 6)
			case reflect.Uint32:
				return marshalUnsignedSlice(dst, unsafe.Slice((*uint32)(ptr), n), 11)
			case reflect.Uint64:
				return marshalUnsignedSlice(dst, unsafe.Slice((*uint64)(ptr), n), 21)
			case reflect.Uintptr:
				return marshalUnsignedSlice(dst, unsafe.Slice((*uintptr)(ptr), n), 21)
			case reflect.Float32:
				return marshalFloat32Slice(dst, unsafe.Slice((*float32)(ptr), n))
			case reflect.Float64:
				return marshalFloat64Slice(dst, unsafe.Slice((*float64)(ptr), n))
			case reflect.String:
				return marshalStringSlice(dst, unsafe.Slice((*string)(ptr), n))
			case reflect.Bool:
				return marshalBoolSlice(dst, unsafe.Slice((*bool)(ptr), n))
			}
		}
		dst = append(dst, '[')
		for i := 0; i < rv.Len(); i++ {
			if i > 0 {
				dst = append(dst, ',')
			}
			var err error
			dst, err = marshalValue(dst, rv.Index(i))
			if err != nil {
				return dst, err
			}
		}
		return append(dst, ']'), nil
	case reflect.Array:
		elemType := rv.Type().Elem()
		if elemType.PkgPath() == "" && isPrimitiveMarshalKind(elemType.Kind()) {
			dst = append(dst, '[')
			switch elemType.Kind() {
			case reflect.Int, reflect.Int8, reflect.Int16, reflect.Int32, reflect.Int64:
				for i := 0; i < rv.Len(); i++ {
					if i > 0 {
						dst = append(dst, ',')
					}
					dst = number.AppendIntDecimal(dst, rv.Index(i).Int())
				}
			case reflect.Uint, reflect.Uint8, reflect.Uint16, reflect.Uint32,
				reflect.Uint64, reflect.Uintptr:
				for i := 0; i < rv.Len(); i++ {
					if i > 0 {
						dst = append(dst, ',')
					}
					dst = number.AppendUintDecimal(dst, rv.Index(i).Uint())
				}
			case reflect.Float32:
				for i := 0; i < rv.Len(); i++ {
					if i > 0 {
						dst = append(dst, ',')
					}
					dst = number.AppendFloat32Decimal(dst, float32(rv.Index(i).Float()))
				}
			case reflect.Float64:
				for i := 0; i < rv.Len(); i++ {
					if i > 0 {
						dst = append(dst, ',')
					}
					dst = number.AppendFloat64Decimal(dst, rv.Index(i).Float())
				}
			case reflect.String:
				for i := 0; i < rv.Len(); i++ {
					if i > 0 {
						dst = append(dst, ',')
					}
					dst = appendJSONStringString(dst, rv.Index(i).String())
				}
			case reflect.Bool:
				for i := 0; i < rv.Len(); i++ {
					if i > 0 {
						dst = append(dst, ',')
					}
					if rv.Index(i).Bool() {
						dst = append(dst, "true"...)
					} else {
						dst = append(dst, "false"...)
					}
				}
			}
			return append(dst, ']'), nil
		}
		dst = append(dst, '[')
		for i := 0; i < rv.Len(); i++ {
			if i > 0 {
				dst = append(dst, ',')
			}
			var err error
			dst, err = marshalValue(dst, rv.Index(i))
			if err != nil {
				return dst, err
			}
		}
		return append(dst, ']'), nil
	case reflect.Map:
		if rv.Type().Key().Kind() != reflect.String {
			return dst, errMarshalIncorrectType
		}
		dst = append(dst, '{')
		first := true
		iter := rv.MapRange()
		for iter.Next() {
			if !first {
				dst = append(dst, ',')
			}
			first = false
			dst = appendJSONStringString(dst, iter.Key().String())
			dst = append(dst, ':')
			var err error
			dst, err = marshalValue(dst, iter.Value())
			if err != nil {
				return dst, err
			}
		}
		return append(dst, '}'), nil
	case reflect.Struct:
		dst = append(dst, '{')
		first := true
		t := rv.Type()
		for i := 0; i < t.NumField(); i++ {
			f := t.Field(i)
			if f.PkgPath != "" {
				continue
			}
			name := f.Name
			if tag, ok := f.Tag.Lookup("json"); ok {
				if tag == "-" {
					continue
				}
				if n, _, _ := strings.Cut(tag, ","); n != "" {
					name = n
				}
			}
			if !first {
				dst = append(dst, ',')
			}
			first = false
			dst = appendJSONStringString(dst, name)
			dst = append(dst, ':')
			var err error
			dst, err = marshalValue(dst, rv.Field(i))
			if err != nil {
				return dst, err
			}
		}
		return append(dst, '}'), nil
	}
	return dst, errMarshalIncorrectType
}
