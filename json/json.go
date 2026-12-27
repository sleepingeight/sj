// Package json provides an encoding/json-compatible API that the pure Go SJ
// engine supports.
//
// The exported surface mirrors encoding/json. It provides Marshal,
// MarshalIndent, Unmarshal, Valid, Compact, Indent and HTMLEscape. It also
// provides NewEncoder and Encoder, NewDecoder and Decoder, RawMessage, Number,
// Marshaler, Unmarshaler, Token, Delim, the error types, and the Go 1.27
// Options helpers.
//
// # Fast paths
//
// Marshal calls encode.Marshal directly and Unmarshal calls
// decode.UnmarshalJSON directly. Both add no allocation on success.
// Encoder.Encode streams through encode.Encoder and Decoder.Decode streams
// through decode.Decoder until a caller requests an advanced option.
//
// # Compatibility scope and deviations
//
// The package matches the observable behaviour of encoding/json when code
// encodes and decodes values. By default it escapes HTML, and
// SetEscapeHTML(false) turns that escape off. It also includes deterministic map key
// order, the encoding/json float layout, base64 for []byte, and `omitzero`.
// The decoder also matches encoding/json for interface values that hold
// pointers. It also matches for compaction of RawMessage and MarshalJSON
// output, and for non-finite floats reported as UnsupportedValueError. Number
// is an alias of encoding/json.Number with the same literal semantics.
// SyntaxError and UnmarshalTypeError are aliases of the encoding/json types.
//
// The other differences:
//
//   - Invalid UTF-8: Marshal preserves invalid UTF-8 bytes verbatim and does
//     not replace them with U+FFFD. Unmarshal rejects invalid UTF-8 in JSON
//     strings and does not replace it with U+FFFD. encoding/json replaces
//     each invalid byte with U+FFFD on Unmarshal.
//   - Cyclic pointers: the encoder does not detect them, and the stack can
//     overflow without an UnsupportedValueError.
//   - Unmarshal stops at the first type error. It does not continue with the
//     other fields.
//   - Decoder advanced modes (UseNumber, DisallowUnknownFields, Token, More,
//     Buffered, InputOffset) use an encoding/json-compatible buffered fallback
//     over the same reader.
//   - The Options helper functions return encoding/json Options values for
//     source compatibility. This package has no API that consumes Options.
package json

import (
	"bytes"
	"encoding"
	stdjson "encoding/json"
	"io"

	"github.com/sleepingeight/sj/decode"
	"github.com/sleepingeight/sj/encode"
)

// RawMessage is a raw encoded JSON value. It is an alias of
// encoding/json.RawMessage, so values can move between both packages without
// conversion.
type RawMessage = stdjson.RawMessage

// Marshaler is an interface for types that can marshal themselves into valid
// JSON. It aliases encoding/json.Marshaler.
type Marshaler = stdjson.Marshaler

// Unmarshaler is an interface for types that can unmarshal a JSON description
// of themselves. It aliases encoding/json.Unmarshaler.
type Unmarshaler = stdjson.Unmarshaler

// TextMarshaler is an interface for types that can encode themselves as
// text.
type TextMarshaler = encoding.TextMarshaler

// TextUnmarshaler is an interface for types that can decode themselves from
// text.
type TextUnmarshaler = encoding.TextUnmarshaler

// Token is a token returned by Decoder.Token.
type Token = stdjson.Token

// Delim is a JSON array or object delimiter.
type Delim = stdjson.Delim

// Options is a set of options for the v2 encoding/json packages. The package
// provides it for source compatibility with encoding/json.
type Options = stdjson.Options

// CallMethodsWithLegacySemantics returns an Options value for source
// compatibility with encoding/json.
func CallMethodsWithLegacySemantics(v bool) Options {
	return stdjson.CallMethodsWithLegacySemantics(v)
}

// DefaultOptionsV1 returns the options that define v1 semantics.
func DefaultOptionsV1() Options { return stdjson.DefaultOptionsV1() }

// FormatByteArrayAsArray returns an Options value for source compatibility
// with encoding/json.
func FormatByteArrayAsArray(v bool) Options {
	return stdjson.FormatByteArrayAsArray(v)
}

// FormatBytesWithLegacySemantics returns an Options value for source
// compatibility with encoding/json.
func FormatBytesWithLegacySemantics(v bool) Options {
	return stdjson.FormatBytesWithLegacySemantics(v)
}

// FormatDurationAsNano returns an Options value for source compatibility with
// encoding/json.
func FormatDurationAsNano(v bool) Options {
	return stdjson.FormatDurationAsNano(v)
}

// MatchCaseSensitiveDelimiter returns an Options value for source
// compatibility with encoding/json.
func MatchCaseSensitiveDelimiter(v bool) Options {
	return stdjson.MatchCaseSensitiveDelimiter(v)
}

// MergeWithLegacySemantics returns an Options value for source compatibility
// with encoding/json.
func MergeWithLegacySemantics(v bool) Options {
	return stdjson.MergeWithLegacySemantics(v)
}

// OmitEmptyWithLegacySemantics returns an Options value for source
// compatibility with encoding/json.
func OmitEmptyWithLegacySemantics(v bool) Options {
	return stdjson.OmitEmptyWithLegacySemantics(v)
}

// ParseBytesWithLooseRFC4648 returns an Options value for source
// compatibility with encoding/json.
func ParseBytesWithLooseRFC4648(v bool) Options {
	return stdjson.ParseBytesWithLooseRFC4648(v)
}

// ParseTimeWithLooseRFC3339 returns an Options value for source
// compatibility with encoding/json.
func ParseTimeWithLooseRFC3339(v bool) Options {
	return stdjson.ParseTimeWithLooseRFC3339(v)
}

// ReportErrorsWithLegacySemantics returns an Options value for source
// compatibility with encoding/json.
func ReportErrorsWithLegacySemantics(v bool) Options {
	return stdjson.ReportErrorsWithLegacySemantics(v)
}

// StringifyWithLegacySemantics returns an Options value for source
// compatibility with encoding/json.
func StringifyWithLegacySemantics(v bool) Options {
	return stdjson.StringifyWithLegacySemantics(v)
}

// UnmarshalArrayFromAnyLength returns an Options value for source
// compatibility with encoding/json.
func UnmarshalArrayFromAnyLength(v bool) Options {
	return stdjson.UnmarshalArrayFromAnyLength(v)
}

// Marshal returns the JSON encoding of v.
//
// Marshal makes one exact-sized allocation for the result and does not call
// the scanner.
func Marshal(v any) ([]byte, error) {
	b, err := encode.Marshal(v)
	if err != nil {
		return nil, mapMarshalError(err, v)
	}
	return b, nil
}

// MarshalFast is like Marshal, but it drops three encoding/json compatibility
// guarantees:
//
//   - MarshalFast emits map keys in Go map iteration order, not in sorted order.
//   - MarshalFast does not HTML-escape strings: <, >, &, U+2028, and U+2029
//     appear raw inside JSON strings, not as \u escapes.
//   - MarshalFast writes RawMessage, RawString, and MarshalJSON or RawJSON
//     hook output verbatim without validation or compaction.
//
// Everything else matches Marshal: float layout, base64 for []byte, nil
// values, omitempty, omitzero and IsZero, and the `,string` option.
// MarshalFast also matches Marshal for Marshaler and TextMarshaler
// hooks, and for the error types of unsupported values and non-finite floats.
// Marshal remains the encoding/json-compatible default.
func MarshalFast(v any) ([]byte, error) {
	b, err := encode.MarshalFast(v)
	if err != nil {
		return nil, mapMarshalError(err, v)
	}
	return b, nil
}

// MarshalIndent is like Marshal but applies Indent to format the output.
// Each JSON element in the output begins on a new line. The line starts with
// prefix, then one or more copies of indent for the depth of the element.
func MarshalIndent(v any, prefix, indent string) ([]byte, error) {
	b, err := Marshal(v)
	if err != nil {
		return nil, err
	}
	var buf bytes.Buffer
	if err := stdjson.Indent(&buf, b, prefix, indent); err != nil {
		return nil, err
	}
	return buf.Bytes(), nil
}

// Unmarshal parses the JSON-encoded data and stores the result in the value
// that v points to. It follows encoding/json semantics. For example, untyped
// numbers decode to float64 in interface values.
func Unmarshal(data []byte, v any) error {
	if err := decode.UnmarshalJSON(data, v); err != nil {
		return mapUnmarshalError(err, data, v)
	}
	return nil
}

// UnmarshalFast is like Unmarshal, but it skips UTF-8 validation of the whole
// document. It accepts invalid UTF-8 byte sequences inside JSON strings and
// keeps them verbatim in decoded strings instead of a syntax error. This
// behavior matches the default behavior of Sonic. JSON grammar, number and
// escape syntax, depth limits, all type checks, and every error type
// otherwise match Unmarshal. Unmarshal remains the encoding/json-compatible
// default, and Valid rejects invalid UTF-8.
func UnmarshalFast(data []byte, v any) error {
	if err := decode.UnmarshalJSONFast(data, v); err != nil {
		return mapUnmarshalError(err, data, v)
	}
	return nil
}

// Valid reports whether data is a valid JSON encoding. It matches
// encoding/json.Valid, with these differences. It rejects invalid UTF-8 inside
// strings, as section 8.1 of RFC 8259 specifies. It rejects a UTF-8 BOM. It
// accepts lone surrogate escapes and out-of-range number literals. It allows
// a depth of up to 10000 levels.
func Valid(data []byte) bool {
	return decode.ValidJSON(data)
}

// Compact appends to dst the JSON-encoded src and removes insignificant space
// characters.
func Compact(dst *bytes.Buffer, src []byte) error {
	return stdjson.Compact(dst, src)
}

// Indent appends to dst an indented form of the JSON-encoded src.
func Indent(dst *bytes.Buffer, src []byte, prefix, indent string) error {
	return stdjson.Indent(dst, src, prefix, indent)
}

// HTMLEscape appends to dst the JSON-encoded src and changes <, >, &, U+2028
// and U+2029 characters inside string literals to \u003c, \u003e, \u0026,
// \u2028, \u2029. The result is safe to embed inside HTML <script> tags.
func HTMLEscape(dst *bytes.Buffer, src []byte) {
	stdjson.HTMLEscape(dst, src)
}

// Encoder writes JSON values to an output stream and follows
// encoding/json.Encoder semantics.
type Encoder struct {
	w            io.Writer
	enc          encode.Encoder
	started      bool
	prefix       string
	indent       string
	noEscapeHTML bool
	sortMapKeys  bool
}

// NewEncoder returns a new encoder that writes to w.
func NewEncoder(w io.Writer) *Encoder {
	return &Encoder{w: w, sortMapKeys: true}
}

// Encode writes the JSON encoding of v to the stream, then writes a newline
// character.
func (e *Encoder) Encode(v any) error {
	escape := !e.noEscapeHTML
	if e.prefix == "" && e.indent == "" {
		if !e.started {
			e.enc.Init(e.w)
			e.started = true
		}
		e.enc.SetEscapeHTML(escape)
		e.enc.SetSortMapKeys(e.sortMapKeys)
		if err := e.enc.Encode(v); err != nil {
			return mapMarshalError(err, v)
		}
		return writeAllBytes(e.w, newlineBytes)
	}
	var b []byte
	if escape && e.sortMapKeys {
		var err error
		b, err = Marshal(v)
		if err != nil {
			return err
		}
	} else {
		var buf bytes.Buffer
		var enc encode.Encoder
		enc.Init(&buf)
		enc.SetEscapeHTML(escape)
		enc.SetSortMapKeys(e.sortMapKeys)
		if err := enc.Encode(v); err != nil {
			return mapMarshalError(err, v)
		}
		b = buf.Bytes()
	}
	var indented bytes.Buffer
	if err := stdjson.Indent(&indented, b, e.prefix, e.indent); err != nil {
		return err
	}
	b = indented.Bytes()
	out := make([]byte, 0, len(b)+1)
	out = append(out, b...)
	out = append(out, '\n')
	return writeAllBytes(e.w, out)
}

// SetIndent instructs the encoder to format each subsequent encoded value in
// the same way as the package-level function Indent(dst, src, prefix, indent).
// SetIndent("", "") disables indentation. While indentation is enabled, each
// Encode call buffers its value in memory before it writes the value.
func (e *Encoder) SetIndent(prefix, indent string) {
	e.prefix = prefix
	e.indent = indent
}

// SetEscapeHTML specifies whether the encoder escapes HTML characters inside
// JSON quoted strings. The encoder escapes HTML by default, as in
// encoding/json. U+2028 and U+2029 are always escaped. If on is false, the
// encoder does not escape HTML for subsequent Encode calls.
func (e *Encoder) SetEscapeHTML(on bool) {
	e.noEscapeHTML = !on
}

// SetSortMapKeys specifies whether the encoder writes map entries in sorted
// key order. The encoder sorts map keys by default, as in encoding/json. If
// on is false, the encoder writes map keys in Go map iteration order.
func (e *Encoder) SetSortMapKeys(on bool) {
	e.sortMapKeys = on
}

var newlineBytes = []byte{'\n'}

func writeAllBytes(w io.Writer, b []byte) error {
	for len(b) > 0 {
		n, err := w.Write(b)
		if n > 0 {
			b = b[n:]
		}
		if err != nil {
			return err
		}
		if n <= 0 {
			return io.ErrShortWrite
		}
	}
	return nil
}
