package ondemand

// C++: include/simdjson/generic/ondemand/deserialize.h (reflection decoding).

import (
	"encoding/binary"
	"reflect"
	"unsafe"

	"github.com/sleepingeight/sj"
	"github.com/sleepingeight/sj/internal/number"
	"github.com/sleepingeight/sj/internal/sjerr"
	sjstrings "github.com/sleepingeight/sj/internal/strings"
	sjutf8 "github.com/sleepingeight/sj/internal/utf8"
)

const (
	scalarNone uint8 = iota
	scalarFalse
	scalarTrue
	scalarInt64
	scalarUint64
	scalarFloat64
	scalarNull
	scalarString
)

// parseDOMNumber adapts the shared number parser to the On-Demand Number
// kind used by the reflection decoder.
func parseDOMNumber(b []byte, i, n int) (int, Number, error) {
	end, num, err := number.ParseDOMNumber(b, i, n)
	return end, numberFromInternal(num), err
}

// unescapeString decodes a JSON string token using the shared string helper.
func unescapeString(b []byte, start, end int, dst []byte) ([]byte, error) {
	out, err := sjstrings.UnescapeString(b, start, end, dst)
	if err != nil {
		return nil, publicError(err)
	}
	return out, nil
}

// validUTF8 reports whether b[:n] is valid UTF-8.
func validUTF8(b []byte, n int) bool { return sjutf8.Valid(b[:n]) }

// JSONValueUnmarshaler is implemented by types that decode from an
// on-demand Value directly. It is the analogue of C++ tag_invoke
// custom deserialization.
type JSONValueUnmarshaler interface {
	UnmarshalJSONValue(Value) error
}

// RawMessage is a raw JSON token.
type RawMessage []byte

var (
	rawStringType = reflect.TypeFor[RawString]()
	rawMsgType    = reflect.TypeFor[RawMessage]()
	unmarshalerTy = reflect.TypeFor[JSONValueUnmarshaler]()
)

// efaceDataPtr returns the data word of an interface value.
func efaceDataPtr(i any) unsafe.Pointer {
	return (*[2]unsafe.Pointer)(unsafe.Pointer(&i))[1]
}

// efaceTypeWord returns the concrete-type word of an interface value.
func efaceTypeWord(i any) unsafe.Pointer {
	return (*[2]unsafe.Pointer)(unsafe.Pointer(&i))[0]
}

// decodeArenaHint sizes the per-decode string arena. Tiny documents cap the
// hint at 32 bytes so a single small struct with short strings fits in one
// small allocation class.
func decodeArenaHint(n int) int {
	hint := n/2 + 16
	if n <= 64 && hint > 32 {
		hint = 32
	}
	return hint
}

// Decode decodes v into out, which must be a non-nil pointer.
// Supported targets: bool, string, integer and float kinds,
// []byte (JSON string bytes), RawString, RawMessage, slices,
// maps with string keys, structs (exported fields, `json` tags),
// and interface{} (decoded generically). JSON null sets the zero
// value (pointer and interface targets become nil). Decoded strings and
// byte slices own their data; RawString and RawMessage targets borrow the
// document input.
func Decode(v Value, out any) error {
	if v.it == nil {
		return errAt(sjerr.CodeIncompleteArrayOrObject, 0)
	}
	if err := v.Validate(); err != nil {
		return err
	}
	// The reflection decoder walks tokens by position and does not keep the
	// C++ cursor depth; restore it so the surrounding cursor stays consistent.
	savedDepth := v.it.depth
	err := decodeValidated(v, out)
	v.it.depth = savedDepth
	return err
}

func decodeValidated(v Value, out any) error {
	switch p := out.(type) {
	case *bool:
		if p == nil {
			return staticError(sjerr.CodeIncorrectType)
		}
		return decodeBoolInto(v, p)
	case *string:
		if p == nil {
			return staticError(sjerr.CodeIncorrectType)
		}
		return decodeStringInto(v, p)
	case *int64:
		if p == nil {
			return staticError(sjerr.CodeIncorrectType)
		}
		return decodeIntInto(v, p, 64)
	case *uint64:
		if p == nil {
			return staticError(sjerr.CodeIncorrectType)
		}
		return decodeUintInto(v, p, 64)
	case *float64:
		if p == nil {
			return staticError(sjerr.CodeIncorrectType)
		}
		return decodeFloatInto(v, p)
	case *[]int64:
		if p == nil {
			return staticError(sjerr.CodeIncorrectType)
		}
		return decodeInt64SliceInto(v, p)
	case *[]float64:
		if p == nil {
			return staticError(sjerr.CodeIncorrectType)
		}
		return decodeFloat64SliceInto(v, p)
	case *[]string:
		if p == nil {
			return staticError(sjerr.CodeIncorrectType)
		}
		return decodeStringSliceInto(v, p)
	case *[][]int64:
		if p == nil {
			return staticError(sjerr.CodeIncorrectType)
		}
		return decodeInt64MatrixInto(v, p)
	}
	// Repeated root direct struct-slice decodes hit the cached output-type
	// word after the built-in type switch, avoiding reflect.TypeOf on the
	// generic reflection path without adding work to the special cases above.
	if v.start == 0 && v.it != nil {
		if store := v.it.decodeCache; store != nil && store.rootTypeWord != nil &&
			store.rootDirect {
			if efaceTypeWord(out) == store.rootTypeWord {
				data := efaceDataPtr(out)
				if data == nil {
					return staticError(sjerr.CodeIncorrectType)
				}
				if v.it.count() > 0 && v.it.byteAt(0) == '[' {
					ctx := decodeContext{
						plans:     store,
						arenaHint: decodeArenaHint(v.it.n),
					}
					elemPlan := store.rootElemPlan
					hdr := (*decodeSliceHeader)(data)
					if elemPlan.canonicalDirect && v.it.base == 0 {
						capCount := countDirectBraces(v.it.b[:v.it.n])
						if _, ok := decodeDirectStructCanonicalSlice(
							v.it,
							store.rootSliceType,
							elemPlan,
							hdr,
							&ctx,
							capCount,
						); ok {
							return nil
						}
						_, err := decodeDirectStructSliceGeneric(
							v.it,
							0,
							store.rootSliceType,
							elemPlan,
							hdr,
							&ctx,
							capCount,
						)
						return err
					}
					if elemPlan.allDirect && !elemPlan.hasDirectStr {
						if elemPlan.rawFloatFast && v.it.n > 32 {
							if decodeDirectFloatStructArrayRaw(
								v.it,
								0,
								store.rootSliceType,
								elemPlan,
								hdr,
							) {
								return nil
							}
						} else if decodeDirectStructArrayRaw(
							v.it, 0, store.rootSliceType, elemPlan, hdr,
						) {
							return nil
						}
					}
					_, err := decodeDirectStructSlice(
						v.it,
						0,
						store.rootSliceType,
						elemPlan,
						hdr,
						&ctx,
					)
					return err
				}
			}
		}
	}
	outType := reflect.TypeOf(out)
	if outType == nil || outType.Kind() != reflect.Pointer {
		return staticError(sjerr.CodeIncorrectType)
	}
	data := noEscapePtr(efaceDataPtr(out))
	if data == nil {
		return staticError(sjerr.CodeIncorrectType)
	}
	// Root slices of direct structs write the caller's slice header directly,
	// avoiding reflect.Value construction and dispatch on the hot small path.
	if v.start == 0 {
		store := v.it.decodePlanStore()
		if store.rootOutType != outType {
			store.rootOutType = nil
			store.rootTypeWord = nil
			store.rootElemPlan = nil
			store.rootDirect = false
			sliceType := outType.Elem()
			store.rootSliceType = sliceType
			if sliceType.Kind() == reflect.Slice {
				elemType := sliceType.Elem()
				if elemType.Kind() != reflect.Uint8 {
					ctxPlans := decodeContext{plans: store}
					plan := ctxPlans.planAt(ctxPlans.planFor(elemType))
					store.rootElemPlan = plan
					store.rootDirect = plan.kind == reflect.Struct && !plan.custom &&
						!plan.isRawString &&
						!plan.isRawMessage
				}
			}
			store.rootTypeWord = noEscapePtr(efaceTypeWord(out))
			store.rootOutType = outType
		}
		if store.rootDirect && v.it.count() > 0 && v.it.byteAt(0) == '[' {
			ctx := decodeContext{
				plans:     store,
				arenaHint: decodeArenaHint(v.it.n),
			}
			elemPlan := store.rootElemPlan
			hdr := (*decodeSliceHeader)(data)
			if elemPlan.canonicalDirect && v.it.base == 0 {
				capCount := countDirectBraces(v.it.b[:v.it.n])
				if _, ok := decodeDirectStructCanonicalSlice(
					v.it,
					store.rootSliceType,
					elemPlan,
					hdr,
					&ctx,
					capCount,
				); ok {
					return nil
				}
				_, err := decodeDirectStructSliceGeneric(
					v.it,
					0,
					store.rootSliceType,
					elemPlan,
					hdr,
					&ctx,
					capCount,
				)
				return err
			}
			if elemPlan.allDirect && !elemPlan.hasDirectStr {
				if elemPlan.rawFloatFast && v.it.n > 32 {
					if decodeDirectFloatStructArrayRaw(
						v.it,
						0,
						store.rootSliceType,
						elemPlan,
						hdr,
					) {
						return nil
					}
				} else if decodeDirectStructArrayRaw(
					v.it, 0, store.rootSliceType, elemPlan, hdr,
				) {
					return nil
				}
			}
			_, err := decodeDirectStructSlice(v.it, 0, store.rootSliceType, elemPlan, hdr, &ctx)
			return err
		}
	}
	rv := reflect.NewAt(outType.Elem(), data)
	ctx := decodeContext{
		plans:     v.it.decodePlanStore(),
		arenaHint: decodeArenaHint(v.it.n),
	}
	_, err := decodeValueAt(v.it, v.start, rv.Elem(), &ctx)
	return err
}

// Get decodes v into a new T.
func Get[T any](v Value) (T, error) {
	var zero T
	if v.it == nil {
		return zero, errAt(sjerr.CodeIncompleteArrayOrObject, 0)
	}
	if err := v.Validate(); err != nil {
		return zero, err
	}
	savedDepth := v.it.depth
	defer func() { v.it.depth = savedDepth }()
	switch any((*T)(nil)).(type) {
	case *bool:
		var x bool
		if err := decodeBoolInto(v, &x); err != nil {
			return zero, err
		}
		return *(*T)(unsafe.Pointer(&x)), nil
	case *string:
		var x string
		if err := decodeStringInto(v, &x); err != nil {
			return zero, err
		}
		return *(*T)(unsafe.Pointer(&x)), nil
	case *int64:
		var x int64
		if err := decodeIntInto(v, &x, 64); err != nil {
			return zero, err
		}
		return *(*T)(unsafe.Pointer(&x)), nil
	case *uint64:
		var x uint64
		if err := decodeUintInto(v, &x, 64); err != nil {
			return zero, err
		}
		return *(*T)(unsafe.Pointer(&x)), nil
	case *float64:
		var x float64
		if err := decodeFloatInto(v, &x); err != nil {
			return zero, err
		}
		return *(*T)(unsafe.Pointer(&x)), nil
	case *[]int64:
		var x []int64
		if err := decodeInt64SliceInto(v, &x); err != nil {
			return zero, err
		}
		return *(*T)(unsafe.Pointer(&x)), nil
	case *[]float64:
		var x []float64
		if err := decodeFloat64SliceInto(v, &x); err != nil {
			return zero, err
		}
		return *(*T)(unsafe.Pointer(&x)), nil
	case *[]string:
		var x []string
		if err := decodeStringSliceInto(v, &x); err != nil {
			return zero, err
		}
		return *(*T)(unsafe.Pointer(&x)), nil
	case *[][]int64:
		var x [][]int64
		if err := decodeInt64MatrixInto(v, &x); err != nil {
			return zero, err
		}
		return *(*T)(unsafe.Pointer(&x)), nil
	}
	var out T
	if err := decodeValidated(v, &out); err != nil {
		return zero, err
	}
	return out, nil
}

// From parses b with a fresh on-demand parser and decodes into T.
// Atoms and flat arrays of built-in scalar types use a single-pass parser
// before falling back to the full On-Demand parser.
func From[T any](b []byte) (T, error) {
	if v, err, ok := directDecode[T](b); ok {
		return v, err
	}
	var p Parser
	doc, err := p.Iterate(b)
	if err != nil {
		var zero T
		return zero, err
	}
	return Get[T](doc.v)
}

// FromPadded parses b with a fresh on-demand parser and decodes into T
// without copying the input. b must be a padded buffer returned by Pad,
// LoadFile, or NewPaddedString: content followed by exactly Padding zero
// bytes, like Parser.IteratePadded. The document borrows b and is consumed
// before FromPadded returns. Decoded strings and byte slices own their data;
// RawString and RawMessage targets borrow b.
func FromPadded[T any](b []byte) (T, error) {
	return FromPaddedWithParser[T](nil, b)
}

// FromPaddedWithParser is FromPadded with a caller-reused Parser, matching
// C++ simdjson::from(parser, padded_string_view). The parser reuses its
// structural-index scratch across calls. Decoded strings and byte slices own
// their data; RawString and RawMessage targets borrow b. A nil parser uses a
// fresh parser.
func FromPaddedWithParser[T any](p *Parser, b []byte) (T, error) {
	var out T
	if len(b) < sj.Padding {
		return out, staticError(sjerr.CodeInsufficientPadding)
	}
	content := b[:len(b)-sj.Padding]
	// Inline the direct decode dispatch for the common scalar and flat-array
	// targets so the generic entry point avoids a second wrapper call.
	switch dst := any(&out).(type) {
	case *int64:
		if v, ok := directParseInt64(content); ok {
			*dst = v
			return out, nil
		}
	case *uint64:
		if v, ok := directParseUint64(content); ok {
			*dst = v
			return out, nil
		}
	case *float64:
		if v, ok := directParseFloat64(content); ok {
			*dst = v
			return out, nil
		}
	case *bool:
		if len(content) == 4 && binary.LittleEndian.Uint32(content) == 0x65757274 {
			*dst = true
			return out, nil
		}
		if len(content) == 5 && binary.LittleEndian.Uint32(content) == 0x736c6166 &&
			content[4] == 'e' {
			*dst = false
			return out, nil
		}
		if v, ok := directParseBool(content); ok {
			*dst = v
			return out, nil
		}
	case *string:
		if v, ok := directParseString(content); ok {
			*dst = v
			return out, nil
		}
	case *[]int64:
		if v, err, ok := directParseInt64Array(content); ok {
			*dst = v
			return out, err
		}
	case *[]float64:
		if v, err, ok := directParseFloat64Array(content); ok {
			*dst = v
			return out, err
		}
	}
	if p == nil {
		var local Parser
		return fromPaddedSlow[T](&local, b)
	}
	return fromPaddedSlow[T](p, b)
}

func fromPaddedSlow[T any](p *Parser, b []byte) (T, error) {
	var zero T
	doc, err := p.IteratePadded(b)
	if err != nil {
		return zero, err
	}
	return Get[T](doc.v)
}

// Unmarshal parses b and decodes into out (a non-nil pointer).
func Unmarshal(b []byte, out any) error {
	var p Parser
	doc, err := p.Iterate(b)
	if err != nil {
		return err
	}
	return Decode(doc.v, out)
}

func decodeGeneric(v Value) (any, error) {
	t, err := v.Type()
	if err != nil {
		return nil, err
	}
	switch t {
	case TypeNull:
		return nil, nil
	case TypeBool:
		return v.Bool()
	case TypeString:
		return v.String()
	case TypeNumber:
		num, err := v.Number()
		if err != nil {
			return nil, err
		}
		switch num.Kind {
		case NumInt64:
			return num.I64, nil
		case NumUint64:
			return num.U64, nil
		default:
			return num.F64, nil
		}
	case TypeArray:
		arr, err := v.Array()
		if err != nil {
			return nil, err
		}
		out := []any{}
		err = arr.Range(func(el Value) bool {
			g, gerr := decodeGeneric(el)
			if gerr != nil {
				err = gerr
				return false
			}
			out = append(out, g)
			return true
		})
		return out, err
	case TypeObject:
		obj, err := v.Object()
		if err != nil {
			return nil, err
		}
		out := map[string]any{}
		err = obj.Range(func(f Field) bool {
			key, kerr := f.UnescapedKey()
			if kerr != nil {
				err = kerr
				return false
			}
			g, gerr := decodeGeneric(f.Val)
			if gerr != nil {
				err = gerr
				return false
			}
			out[key] = g
			return true
		})
		return out, err
	}
	return nil, staticError(sjerr.CodeIncorrectType)
}
