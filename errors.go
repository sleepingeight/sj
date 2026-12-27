// Package sj provides the public error model and the padding contract for this
// module.
//
// The root package defines the error codes and the padding constant that the
// json, encode, and decode packages use. The json package provides an
// encoding/json-compatible API. The encode and decode engines implement it.
package sj

import (
	"errors"
	"fmt"
)

// Code identifies an error condition that the parser reports.
//
// CodeOK is the zero value and shows success. Because equivalent malformed
// inputs can report different codes, inspect errors through CodeOf or the
// category sentinel errors, not a specific code.
type Code int

// Error codes that the parser reports.
const (
	CodeOK Code = iota
	CodeCapacity
	CodeSyntax
	CodeDepth
	CodeString
	CodeLiteral
	CodeNumber
	CodeNumberOverflow
	CodeUTF8
	CodeEmpty
	CodeUnescapedChars
	CodeUnclosedString
	CodeIncorrectType
	CodeNumberOutOfRange
	CodeIO
	CodeUnexpected
	CodeIncomplete
	CodeTrailingContent
	CodeOutOfCapacity
	CodeUnknownField
	CodeNumCodes
)

// IsFatal reports whether the error makes the current document or parser
// state unrecoverable. If it does, the caller must stop.
func (c Code) IsFatal() bool {
	return c == CodeSyntax || c == CodeIncomplete || c == CodeDepth
}

// codeStrings maps each known code to its message.
var codeStrings = [...]string{
	CodeOK:               "SUCCESS: no error",
	CodeCapacity:         "CAPACITY: document exceeds the maximum supported input size",
	CodeSyntax:           "SYNTAX_ERROR: malformed JSON: unexpected or missing punctuation",
	CodeDepth:            "DEPTH_ERROR: JSON document is nested too deeply",
	CodeString:           "STRING_ERROR: invalid string token",
	CodeLiteral:          "LITERAL_ERROR: invalid literal, expected true, false, or null",
	CodeNumber:           "NUMBER_ERROR: invalid number",
	CodeNumberOverflow:   "NUMBER_OVERFLOW: integer does not fit in 64 bits",
	CodeUTF8:             "UTF8_ERROR: input is not valid UTF-8",
	CodeEmpty:            "EMPTY: no JSON value found",
	CodeUnescapedChars:   "UNESCAPED_CHARS: unescaped control character in string",
	CodeUnclosedString:   "UNCLOSED_STRING: string is not terminated",
	CodeIncorrectType:    "INCORRECT_TYPE: JSON value does not match the requested type",
	CodeNumberOutOfRange: "NUMBER_OUT_OF_RANGE: number does not fit the requested type",
	CodeIO:               "IO_ERROR: read error",
	CodeUnexpected:       "UNEXPECTED_ERROR: unexpected internal error",
	CodeIncomplete:       "INCOMPLETE_DOCUMENT: JSON document ended inside an object or array",
	CodeTrailingContent:  "TRAILING_CONTENT: unexpected content after the JSON value",
	CodeOutOfCapacity:    "OUT_OF_CAPACITY: buffer capacity exceeded",
	CodeUnknownField:     "UNKNOWN_FIELD: JSON member does not match any field of the target type",
}

// String returns the message for c, or "unknown error" when c is not a known
// code.
func (c Code) String() string {
	if c >= 0 && int(c) < len(codeStrings) && codeStrings[c] != "" {
		return codeStrings[c]
	}
	return "unknown error"
}

// Format returns the message for c with the offset included.
func Format(c Code, offset int64) string {
	if offset >= 0 {
		return fmt.Sprintf("sj: %s at offset %d", c.String(), offset)
	}
	return "sj: " + c.String()
}

// Error is the error type that the parser and the validation code return.
// It carries a code and an optional byte offset in the input.
type Error struct {
	// Code is the error category.
	Code Code
	// Offset is the byte offset in the input, or -1 when unknown.
	Offset int64
}

// Error returns a message with the code and, when known, the byte offset.
func (e *Error) Error() string {
	if e == nil {
		return "<nil>"
	}
	return Format(e.Code, e.Offset)
}

// Unwrap returns the category sentinel for the code so errors.Is matches the
// exported sentinel errors.
func (e *Error) Unwrap() error {
	if e == nil {
		return nil
	}
	if s := sentinelFor(e.Code); s != nil && s != e {
		return s
	}
	return nil
}

// Is reports whether target matches the error category sentinel.
func (e *Error) Is(target error) bool {
	if e == nil {
		return false
	}
	return sentinelFor(e.Code) == target
}

// Match category sentinel errors with errors.Is.
var (
	ErrInvalidJSON     = &Error{Code: CodeSyntax, Offset: -1}
	ErrInvalidUTF8     = &Error{Code: CodeUTF8, Offset: -1}
	ErrTypeMismatch    = &Error{Code: CodeIncorrectType, Offset: -1}
	ErrDepth           = &Error{Code: CodeDepth, Offset: -1}
	ErrOutOfRange      = &Error{Code: CodeNumberOutOfRange, Offset: -1}
	ErrTrailingContent = &Error{Code: CodeTrailingContent, Offset: -1}
	ErrUnclosedString  = &Error{Code: CodeUnclosedString, Offset: -1}
	ErrUnescapedChars  = &Error{Code: CodeUnescapedChars, Offset: -1}
	ErrEmpty           = &Error{Code: CodeEmpty, Offset: -1}
	ErrUnknownField    = &Error{Code: CodeUnknownField, Offset: -1}
	ErrNumber          = &Error{Code: CodeNumber, Offset: -1}
	ErrString          = &Error{Code: CodeString, Offset: -1}
	ErrIncomplete      = &Error{Code: CodeIncomplete, Offset: -1}
	ErrNumberOverflow  = &Error{Code: CodeNumberOverflow, Offset: -1}
)

func sentinelFor(c Code) error {
	switch c {
	case CodeUTF8:
		return ErrInvalidUTF8
	case CodeIncorrectType:
		return ErrTypeMismatch
	case CodeDepth:
		return ErrDepth
	case CodeNumberOutOfRange:
		return ErrOutOfRange
	case CodeTrailingContent:
		return ErrTrailingContent
	case CodeUnclosedString:
		return ErrUnclosedString
	case CodeUnescapedChars:
		return ErrUnescapedChars
	case CodeEmpty:
		return ErrEmpty
	case CodeUnknownField:
		return ErrUnknownField
	case CodeNumber, CodeLiteral:
		return ErrNumber
	case CodeString:
		return ErrString
	case CodeIncomplete:
		return ErrIncomplete
	case CodeNumberOverflow:
		return ErrNumberOverflow
	case CodeSyntax, CodeUnexpected:
		return ErrInvalidJSON
	}
	return nil
}

const (
	// smallOffsetErrorLimit is the number of small byte offsets that share
	// immutable errors. Malformed tiny documents report these offsets
	// frequently. Because of that, shared errors avoid an allocation for each
	// failed parse.
	smallOffsetErrorLimit  = 64
	smallOffsetErrorStride = 64
)

// smallOffsetErrors holds shared immutable errors for the first 64 byte
// offsets.
var smallOffsetErrors = func() [smallOffsetErrorLimit][smallOffsetErrorStride]Error {
	var errs [smallOffsetErrorLimit][smallOffsetErrorStride]Error
	for off := range smallOffsetErrorLimit {
		for c := range int(CodeNumCodes) {
			errs[off][c] = Error{Code: Code(c), Offset: int64(off)}
		}
	}
	return errs
}()

// noOffsetErrors holds the shared errors whose offset is unknown.
var noOffsetErrors = func() [smallOffsetErrorStride]Error {
	var errs [smallOffsetErrorStride]Error
	for c := range int(CodeNumCodes) {
		errs[c] = Error{Code: Code(c), Offset: -1}
	}
	return errs
}()

// ErrorAt returns the shared error for code and offset. Errors with offsets
// below 64 and errors with an unknown offset share immutable table entries.
// Callers must not change the returned error. The error also matches the
// category sentinel for code.
func ErrorAt(code Code, offset int64) *Error {
	if offset < 0 {
		return &noOffsetErrors[code&63]
	}
	if uint64(offset) < smallOffsetErrorLimit {
		return &smallOffsetErrors[offset][code&63]
	}
	return &Error{Code: code, Offset: offset}
}

// CodeOf returns the code that err carries. If err is nil, it returns CodeOK.
// If err carries no parser error code, it returns CodeUnexpected. Otherwise it
// returns the code from the first parser error in the error tree of err.
func CodeOf(err error) Code {
	if err == nil {
		return CodeOK
	}
	// Fast path: skip the error tree walk for the direct type.
	if e, ok := err.(*Error); ok {
		return e.Code
	}
	if e, ok := errors.AsType[*Error](err); ok {
		return e.Code
	}
	return CodeUnexpected
}
