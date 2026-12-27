// Package encode provides JSON encoding for typed values. It also provides the
// streaming encoder that backs package json.
package encode

import (
	"reflect"

	"github.com/sleepingeight/sj"
)

// RawMessage is a raw JSON value. Marshal compacts its insignificant
// whitespace and applies HTML escaping to its strings like any other JSON
// text; MarshalFast writes it verbatim. It is the same type as
// sj.RawMessage, the type decode.UnmarshalJSON decodes raw fields into.
type RawMessage = sj.RawMessage

// RawString is a raw JSON string token. Marshal compacts and escapes its
// contents like any other JSON text; MarshalFast writes it verbatim. It is
// the same type as sj.RawString.
type RawString = sj.RawString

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

// Marshal encodes v as JSON. Structs use exported fields and `json` tags. The
// code applies the `omitempty`, `omitzero`, and `string` tag options. Map keys
// must be string or integer kinds or implement encoding.TextMarshaler. Marshal
// emits map entries in sorted key order. It compacts RawMessage, RawString,
// and MarshalJSON or RawJSON hook output and HTML-escapes that output as JSON
// text.
func Marshal(v any) ([]byte, error) {
	return marshalPooled(v, false)
}

// MarshalFast encodes v as JSON like Marshal, but it drops three guarantees.
// Map keys go out in Go map iteration order, not in sorted order. The code
// does not HTML-escape strings, so <, >, &, U+2028, and U+2029 appear raw.
// RawMessage, RawString, and MarshalJSON or RawJSON hook output go out
// verbatim without validation or compaction. Every other encoding rule and
// error type matches Marshal.
func MarshalFast(v any) ([]byte, error) {
	return marshalPooled(v, true)
}
