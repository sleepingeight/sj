package decode

// encoding/json compatibility helpers for the reflection decoder. They cover
// the `,string` struct tag option, map keys beyond strings, and untyped
// number conversion.

import (
	"encoding"
	"encoding/json"
	"errors"
	"io"
	"reflect"
	"strconv"
	"unsafe"

	"github.com/sleepingeight/sj"
	sjstrings "github.com/sleepingeight/sj/internal/strings"
)

// fieldImplementsJSONHook reports whether a struct field of type t uses a
// custom JSON hook. It covers values whose pointer implements json.Unmarshaler
// or JSONValueUnmarshaler, and pointer fields that implement json.Unmarshaler
// directly.
func fieldImplementsJSONHook(t reflect.Type) bool {
	if t.PkgPath() != "" && reflect.PointerTo(t).Implements(unmarshalJSONTy) {
		return true
	}
	return t.Implements(unmarshalJSONTy)
}

// mapKeyKind classifies the method that changes an object member name to a
// Go map key.
type mapKeyKind uint8

const (
	mapKeyNone mapKeyKind = iota
	mapKeyString
	mapKeyInt
	mapKeyUint
	mapKeyText
)

// mapKeyKindOf reports how map keys of type t decode. A pointer to t that
// implements encoding.TextUnmarshaler has priority, as in encoding/json.
func mapKeyKindOf(t reflect.Type) mapKeyKind {
	if reflect.PointerTo(t).Implements(textUnmarshalerTy) {
		return mapKeyText
	}
	switch t.Kind() {
	case reflect.String:
		return mapKeyString
	case reflect.Int, reflect.Int8, reflect.Int16, reflect.Int32, reflect.Int64:
		return mapKeyInt
	case reflect.Uint, reflect.Uint8, reflect.Uint16, reflect.Uint32,
		reflect.Uint64, reflect.Uintptr:
		return mapKeyUint
	}
	return mapKeyNone
}

// mapKeyValueOf changes an unescaped object member name to a map key of
// keyType.
func mapKeyValueOf(
	keyType reflect.Type,
	kind mapKeyKind,
	keyBytes []byte,
) (reflect.Value, error) {
	switch kind {
	case mapKeyString:
		if keyType == reflect.TypeFor[string]() {
			return reflect.ValueOf(string(keyBytes)), nil
		}
		kv := reflect.New(keyType).Elem()
		kv.SetString(string(keyBytes))
		return kv, nil
	case mapKeyText:
		kv := reflect.New(keyType)
		u, ok := reflect.TypeAssert[encoding.TextUnmarshaler](kv)
		if !ok {
			return reflect.Value{}, sj.ErrorAt(sj.CodeIncorrectType, -1)
		}
		if err := u.UnmarshalText(keyBytes); err != nil {
			return reflect.Value{}, err
		}
		return kv.Elem(), nil
	case mapKeyInt:
		n, err := strconv.ParseInt(string(keyBytes), 10, 64)
		if err != nil {
			return reflect.Value{}, numberKeyError(err)
		}
		kv := reflect.New(keyType).Elem()
		if kv.OverflowInt(n) {
			return reflect.Value{}, sj.ErrorAt(sj.CodeNumberOutOfRange, -1)
		}
		kv.SetInt(n)
		return kv, nil
	case mapKeyUint:
		n, err := strconv.ParseUint(string(keyBytes), 10, 64)
		if err != nil {
			return reflect.Value{}, numberKeyError(err)
		}
		kv := reflect.New(keyType).Elem()
		if kv.OverflowUint(n) {
			return reflect.Value{}, sj.ErrorAt(sj.CodeNumberOutOfRange, -1)
		}
		kv.SetUint(n)
		return kv, nil
	}
	return reflect.Value{}, sj.ErrorAt(sj.CodeIncorrectType, -1)
}

func numberKeyError(err error) error {
	if errors.Is(err, strconv.ErrRange) {
		return sj.ErrorAt(sj.CodeNumberOutOfRange, -1)
	}
	return sj.ErrorAt(sj.CodeIncorrectType, -1)
}

// decodeQuotedValueAt decodes a struct field that has the `,string` tag
// option. The JSON value must be null or a JSON string. The unescaped content
// of that string is itself the JSON encoding of the field value.
func decodeQuotedValueAt(
	it *iterator,
	pos int,
	rv reflect.Value,
	ctx *decodeContext,
) (int, error) {
	if pos >= it.count() {
		return 0, errAt(sj.CodeIncomplete, int64(it.n))
	}
	c := it.byteAt(pos)
	if c == 'n' {
		if ctx.jsonNumbers {
			// For null, encoding/json leaves concrete scalars unchanged and
			// clears only nil-able kinds.
			switch rv.Kind() {
			case reflect.Pointer, reflect.Map, reflect.Slice, reflect.Interface,
				reflect.UnsafePointer:
				rv.SetZero()
			}
		} else {
			rv.SetZero()
		}
		return pos + 1, nil
	}
	if c != '"' {
		return 0, sj.ErrorAt(sj.CodeIncorrectType, -1)
	}
	content, err := ctx.stringAt(it, pos)
	if err != nil {
		return 0, err
	}
	if rv.Kind() == reflect.Pointer {
		if content == "null" {
			rv.SetZero()
			return pos + 2, nil
		}
		pv := reflect.New(rv.Type().Elem())
		if err := decodeQuotedContent(pv.Elem(), content); err != nil {
			return 0, err
		}
		*(*unsafe.Pointer)(rv.Addr().UnsafePointer()) = pv.UnsafePointer()
		return pos + 2, nil
	}
	if err := decodeQuotedContent(rv, content); err != nil {
		return 0, err
	}
	return pos + 2, nil
}

// decodeQuotedContent decodes content into rv. content is the unescaped outer
// string content of a `,string` field.
func decodeQuotedContent(rv reflect.Value, content string) error {
	if rv.CanAddr() {
		if u, ok := reflect.TypeAssert[json.Unmarshaler](rv.Addr()); ok {
			return u.UnmarshalJSON([]byte(content))
		}
		if u, ok := reflect.TypeAssert[encoding.TextUnmarshaler](rv.Addr()); ok {
			return u.UnmarshalText([]byte(content))
		}
	}
	if rv.Type() == stdNumberType {
		// A `,string` Number holds the number literal as the outer string content
		// directly. encoding/json decodes the value from the unescaped content
		// when the type implements jsontext.UnmarshalerFrom.
		if !validNumberString(content) {
			return sj.ErrorAt(sj.CodeIncorrectType, -1)
		}
		rv.SetString(content)
		return nil
	}
	if content == "" {
		return sj.ErrorAt(sj.CodeIncorrectType, -1)
	}
	if content == "null" {
		rv.SetZero()
		return nil
	}
	switch rv.Kind() {
	case reflect.Bool:
		switch content {
		case "true":
			rv.SetBool(true)
			return nil
		case "false":
			rv.SetBool(false)
			return nil
		}
		return sj.ErrorAt(sj.CodeIncorrectType, -1)
	case reflect.Int, reflect.Int8, reflect.Int16, reflect.Int32, reflect.Int64:
		n, err := strconv.ParseInt(content, 10, 64)
		if err != nil {
			return numberKeyError(err)
		}
		if rv.OverflowInt(n) {
			return sj.ErrorAt(sj.CodeNumberOutOfRange, -1)
		}
		rv.SetInt(n)
		return nil
	case reflect.Uint, reflect.Uint8, reflect.Uint16, reflect.Uint32,
		reflect.Uint64, reflect.Uintptr:
		n, err := strconv.ParseUint(content, 10, 64)
		if err != nil {
			return numberKeyError(err)
		}
		if rv.OverflowUint(n) {
			return sj.ErrorAt(sj.CodeNumberOutOfRange, -1)
		}
		rv.SetUint(n)
		return nil
	case reflect.Float32, reflect.Float64:
		f, err := strconv.ParseFloat(content, rv.Type().Bits())
		if err != nil {
			return numberKeyError(err)
		}
		if rv.OverflowFloat(f) {
			return sj.ErrorAt(sj.CodeNumberOutOfRange, -1)
		}
		rv.SetFloat(f)
		return nil
	case reflect.String:
		s, err := unquoteQuotedContent(content)
		if err != nil {
			return err
		}
		rv.SetString(s)
		return nil
	}
	return sj.ErrorAt(sj.CodeIncorrectType, -1)
}

// RemainingBytes returns the bytes of the current buffer that the stream
// decoder has not read yet. It is a compatibility hook. The json wrapper
// uses it to hand buffered input to the advanced decoder path for
// encoding/json compatibility.
func (d *Decoder) RemainingBytes() []byte {
	if d == nil || d.pos >= d.end {
		return nil
	}
	return d.buf[d.pos:d.end]
}

// unquoteQuotedContent decodes content into its string value. content must be
// a quoted JSON string token.
func unquoteQuotedContent(content string) (string, error) {
	if len(content) < 2 || content[0] != '"' || content[len(content)-1] != '"' {
		return "", sj.ErrorAt(sj.CodeIncorrectType, -1)
	}
	if !hasBackslash([]byte(content)) {
		return content[1 : len(content)-1], nil
	}
	out, err := sjstrings.UnescapeString([]byte(content), 0, len(content), nil)
	if err != nil {
		return "", err
	}
	return string(out), nil
}

// Init resets d to a new stream decoder that reads from r. The encoding/json
// wrapper can then embed a Decoder and does not allocate a second object.
func (d *Decoder) Init(r io.Reader) {
	*d = Decoder{r: r, buf: make([]byte, streamReadSize+sj.Padding)}
}
