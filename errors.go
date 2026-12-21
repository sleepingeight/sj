package sj

import (
	"errors"

	"github.com/sleepingeight/sj/internal/sjerr"
)

// Code identifies an error condition reported by the parser.
//
// CodeOK is the zero value and indicates success. Callers should inspect
// errors through CodeOf or the category sentinel errors instead of matching
// a specific code, since equivalent malformed inputs can report different
// codes.
type Code int

// Error codes reported by the parser.
const (
	CodeOK                      Code = Code(sjerr.CodeOK)
	CodeCapacity                     = Code(sjerr.CodeCapacity)
	CodeMemalloc                     = Code(sjerr.CodeMemalloc)
	CodeTape                         = Code(sjerr.CodeTape)
	CodeDepth                        = Code(sjerr.CodeDepth)
	CodeString                       = Code(sjerr.CodeString)
	CodeTAtom                        = Code(sjerr.CodeTAtom)
	CodeFAtom                        = Code(sjerr.CodeFAtom)
	CodeNAtom                        = Code(sjerr.CodeNAtom)
	CodeNumber                       = Code(sjerr.CodeNumber)
	CodeBigint                       = Code(sjerr.CodeBigint)
	CodeUTF8                         = Code(sjerr.CodeUTF8)
	CodeUninitialized                = Code(sjerr.CodeUninitialized)
	CodeEmpty                        = Code(sjerr.CodeEmpty)
	CodeUnescapedChars               = Code(sjerr.CodeUnescapedChars)
	CodeUnclosedString               = Code(sjerr.CodeUnclosedString)
	CodeUnsupportedArch              = Code(sjerr.CodeUnsupportedArch)
	CodeIncorrectType                = Code(sjerr.CodeIncorrectType)
	CodeNumberOutOfRange             = Code(sjerr.CodeNumberOutOfRange)
	CodeIndexOutOfBounds             = Code(sjerr.CodeIndexOutOfBounds)
	CodeNoSuchField                  = Code(sjerr.CodeNoSuchField)
	CodeIO                           = Code(sjerr.CodeIO)
	CodeInvalidJSONPointer           = Code(sjerr.CodeInvalidJSONPointer)
	CodeInvalidURIFragment           = Code(sjerr.CodeInvalidURIFragment)
	CodeUnexpected                   = Code(sjerr.CodeUnexpected)
	CodeParserInUse                  = Code(sjerr.CodeParserInUse)
	CodeOutOfOrderIteration          = Code(sjerr.CodeOutOfOrderIteration)
	CodeInsufficientPadding          = Code(sjerr.CodeInsufficientPadding)
	CodeIncompleteArrayOrObject      = Code(sjerr.CodeIncompleteArrayOrObject)
	CodeScalarDocumentAsValue        = Code(sjerr.CodeScalarDocumentAsValue)
	CodeOutOfBounds                  = Code(sjerr.CodeOutOfBounds)
	CodeTrailingContent              = Code(sjerr.CodeTrailingContent)
	CodeOutOfCapacity                = Code(sjerr.CodeOutOfCapacity)
	CodeUnknownField                 = Code(sjerr.CodeUnknownField)
	CodeNumCodes                     = Code(sjerr.CodeNumCodes)
)

// IsFatal reports whether the error makes the current document or parser
// state unrecoverable and processing must stop.
func (c Code) IsFatal() bool {
	return sjerr.Code(c).IsFatal()
}

// String returns the human-readable message for c, or "unknown error" when c
// is not a known code.
func (c Code) String() string {
	return sjerr.Code(c).String()
}

// Error is the error type returned by parsing and validation operations.
// It carries a code and an optional byte offset in the input.
type Error struct {
	// Code identifies the error category.
	Code Code
	// Offset is the byte offset in the input, or -1 when unknown.
	Offset int64
}

// Error returns a formatted message with the code and, when known, its byte
// offset.
func (e *Error) Error() string {
	if e == nil {
		return "<nil>"
	}
	return sjerr.Format(sjerr.Code(e.Code), e.Offset)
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

// Category sentinel errors can be matched with errors.Is.
var (
	ErrInvalidJSON      = &Error{Code: CodeTape}
	ErrInvalidUTF8      = &Error{Code: CodeUTF8}
	ErrTypeMismatch     = &Error{Code: CodeIncorrectType}
	ErrOutOfBounds      = &Error{Code: CodeOutOfBounds}
	ErrNoSuchField      = &Error{Code: CodeNoSuchField}
	ErrDepth            = &Error{Code: CodeDepth}
	ErrOutOfRange       = &Error{Code: CodeNumberOutOfRange}
	ErrUnsupportedArch  = &Error{Code: CodeUnsupportedArch}
	ErrInvalidPointer   = &Error{Code: CodeInvalidJSONPointer}
	ErrTrailingContent  = &Error{Code: CodeTrailingContent}
	ErrUnclosedString   = &Error{Code: CodeUnclosedString}
	ErrUnescapedChars   = &Error{Code: CodeUnescapedChars}
	ErrEmpty            = &Error{Code: CodeEmpty}
	ErrUnknownField     = &Error{Code: CodeUnknownField}
	ErrNumber           = &Error{Code: CodeNumber}
	ErrString           = &Error{Code: CodeString}
	ErrIncomplete       = &Error{Code: CodeIncompleteArrayOrObject}
	ErrOutOfOrder       = &Error{Code: CodeOutOfOrderIteration}
	ErrIndexOutOfBounds = &Error{Code: CodeIndexOutOfBounds}
	ErrBigint           = &Error{Code: CodeBigint}
)

func sentinelFor(c Code) error {
	switch c {
	case CodeUTF8:
		return ErrInvalidUTF8
	case CodeIncorrectType:
		return ErrTypeMismatch
	case CodeOutOfBounds:
		return ErrOutOfBounds
	case CodeNoSuchField:
		return ErrNoSuchField
	case CodeDepth:
		return ErrDepth
	case CodeNumberOutOfRange:
		return ErrOutOfRange
	case CodeUnsupportedArch:
		return ErrUnsupportedArch
	case CodeInvalidJSONPointer, CodeInvalidURIFragment:
		return ErrInvalidPointer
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
	case CodeNumber, CodeTAtom, CodeFAtom, CodeNAtom:
		return ErrNumber
	case CodeString:
		return ErrString
	case CodeIncompleteArrayOrObject:
		return ErrIncomplete
	case CodeOutOfOrderIteration:
		return ErrOutOfOrder
	case CodeIndexOutOfBounds:
		return ErrIndexOutOfBounds
	case CodeBigint:
		return ErrBigint
	case CodeTape, CodeUnexpected:
		return ErrInvalidJSON
	}
	return nil
}

// CodeOf returns the code carried by err. It returns CodeOK when err is nil,
// CodeUnexpected when err carries no parser error code, and otherwise the code
// from the first parser error in err's error tree.
func CodeOf(err error) Code {
	if err == nil {
		return CodeOK
	}
	// Fast path: avoid walking the error tree when err is directly an *Error.
	if e, ok := err.(*Error); ok {
		return e.Code
	}
	if e, ok := errors.AsType[*Error](err); ok {
		return e.Code
	}
	if e, ok := errors.AsType[*sjerr.Error](err); ok {
		return Code(e.Code)
	}
	return CodeUnexpected
}
