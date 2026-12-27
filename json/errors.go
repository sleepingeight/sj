package json

import (
	stdjson "encoding/json"

	"github.com/sleepingeight/sj"
)

// SyntaxError is [encoding/json.SyntaxError]. The alias lets errors.As work
// with encoding/json errors in both directions.
type SyntaxError = stdjson.SyntaxError

// UnmarshalTypeError is [encoding/json.UnmarshalTypeError].
type UnmarshalTypeError = stdjson.UnmarshalTypeError

// engineError holds an encoding/json error and the SJ engine error that
// produced it. Unwrap reaches the encoding/json error, and As reaches the
// engine error. Callers can inspect either type.
type engineError struct {
	std   error
	cause *sj.Error
}

// Error returns the encoding/json error message.
func (e *engineError) Error() string { return e.std.Error() }

// Unwrap returns the encoding/json error.
func (e *engineError) Unwrap() error { return e.std }

// As matches an *sj.Error target when a cause is attached.
func (e *engineError) As(target any) bool {
	p, ok := target.(**sj.Error)
	if !ok || e.cause == nil {
		return false
	}
	*p = e.cause
	return true
}

// wrapSjError attaches the engine cause to a stdlib error copy. If stdCopy or
// cause is nil, it returns stdCopy without a change.
func wrapSjError(stdCopy error, cause *sj.Error) error {
	if stdCopy == nil || cause == nil {
		return stdCopy
	}
	return &engineError{std: stdCopy, cause: cause}
}

// InvalidUnmarshalError describes an invalid argument that a caller passes to
// Unmarshal or Decode. The argument to Unmarshal must be a non-nil pointer.
type InvalidUnmarshalError = stdjson.InvalidUnmarshalError

// MarshalerError represents an error from a call to a Marshaler.MarshalJSON
// or encoding.TextMarshaler.MarshalText method.
type MarshalerError = stdjson.MarshalerError

// UnsupportedTypeError is an error that Marshal returns when code tries to
// encode an unsupported value type.
type UnsupportedTypeError = stdjson.UnsupportedTypeError

// UnsupportedValueError is an error that Marshal returns when code tries to
// encode an unsupported value.
type UnsupportedValueError = stdjson.UnsupportedValueError

// InvalidUTF8Error is an alias of encoding/json.InvalidUTF8Error. The package
// exports the name for source compatibility with encoding/json's error set.
// Marshal preserves invalid UTF-8 bytes and does not return this error.
type InvalidUTF8Error = stdjson.InvalidUTF8Error //nolint:staticcheck // API surface

// UnmarshalFieldError is an alias of encoding/json.UnmarshalFieldError. The
// package exports the name for source compatibility with encoding/json's
// error set. Unmarshal skips an unexported struct field and does not return
// this error.
type UnmarshalFieldError = stdjson.UnmarshalFieldError //nolint:staticcheck // API surface
