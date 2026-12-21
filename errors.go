package sj

import (
	"errors"
	"fmt"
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
	CodeOK Code = iota
	CodeCapacity
	CodeMemalloc
	CodeTape
	CodeDepth
	CodeString
	CodeTAtom
	CodeFAtom
	CodeNAtom
	CodeNumber
	CodeBigint
	CodeUTF8
	CodeUninitialized
	CodeEmpty
	CodeUnescapedChars
	CodeUnclosedString
	CodeUnsupportedArch
	CodeIncorrectType
	CodeNumberOutOfRange
	CodeIndexOutOfBounds
	CodeNoSuchField
	CodeIO
	CodeInvalidJSONPointer
	CodeInvalidURIFragment
	CodeUnexpected
	CodeParserInUse
	CodeOutOfOrderIteration
	CodeInsufficientPadding
	CodeIncompleteArrayOrObject
	CodeScalarDocumentAsValue
	CodeOutOfBounds
	CodeTrailingContent
	CodeOutOfCapacity
	CodeUnknownField
	CodeNumCodes
)

// IsFatal reports whether the error makes the current document or parser
// state unrecoverable and processing must stop.
func (c Code) IsFatal() bool {
	return c == CodeTape || c == CodeIncompleteArrayOrObject || c == CodeOutOfOrderIteration ||
		c == CodeDepth
}

// _codeStrings maps each known code to its message.
var _codeStrings = [...]string{
	CodeOK:       "SUCCESS: No error",
	CodeCapacity: "CAPACITY: This parser can't support a document that big",
	CodeMemalloc: "MEMALLOC: Error allocating memory, we're most likely out of " +
		"memory",
	CodeTape: "TAPE_ERROR: The JSON document has an improper structure: " +
		"missing or superfluous commas, braces, missing keys, etc.  " +
		"This is a fatal and unrecoverable error.",
	CodeDepth: "DEPTH_ERROR: The JSON document was too deep (too many nested " +
		"objects and arrays)",
	CodeString: "STRING_ERROR: Problem while parsing a string",
	CodeTAtom: "T_ATOM_ERROR: Problem while parsing an atom starting with " +
		"the letter 't'",
	CodeFAtom: "F_ATOM_ERROR: Problem while parsing an atom starting with " +
		"the letter 'f'",
	CodeNAtom: "N_ATOM_ERROR: Problem while parsing an atom starting with " +
		"the letter 'n'",
	CodeNumber: "NUMBER_ERROR: Problem while parsing a number",
	CodeBigint: "BIGINT_ERROR: Big integer value that cannot be represented " +
		"using 64 bits",
	CodeUTF8:          "UTF8_ERROR: The input is not valid UTF-8",
	CodeUninitialized: "UNINITIALIZED: Uninitialized",
	CodeEmpty:         "EMPTY: no JSON found",
	CodeUnescapedChars: "UNESCAPED_CHARS: Within strings, some characters must be " +
		"escaped, we found unescaped characters",
	CodeUnclosedString: "UNCLOSED_STRING: A string is opened, but never closed.",
	CodeUnsupportedArch: "UNSUPPORTED_ARCHITECTURE: simdjson does not have an " +
		"implementation supported by this CPU architecture. Please " +
		"report this error to the core team as it should never " +
		"happen.",
	CodeIncorrectType: "INCORRECT_TYPE: The JSON element does not have the requested " +
		"type.",
	CodeNumberOutOfRange: "NUMBER_OUT_OF_RANGE: The JSON number is too large or too " +
		"small to fit within the requested type.",
	CodeIndexOutOfBounds: "INDEX_OUT_OF_BOUNDS: Attempted to access an element of a " +
		"JSON array that is beyond its length.",
	CodeNoSuchField: "NO_SUCH_FIELD: The JSON field referenced does not exist in " +
		"this object.",
	CodeIO:                 "IO_ERROR: Error reading the file.",
	CodeInvalidJSONPointer: "INVALID_JSON_POINTER: Invalid JSON pointer syntax.",
	CodeInvalidURIFragment: "INVALID_URI_FRAGMENT: Invalid URI fragment syntax.",
	CodeUnexpected: "UNEXPECTED_ERROR: Unexpected error, consider reporting this " +
		"problem as you may have found a bug in simdjson",
	CodeParserInUse: "PARSER_IN_USE: Cannot parse a new document while a document " +
		"is still in use.",
	CodeOutOfOrderIteration: "OUT_OF_ORDER_ITERATION: Objects and arrays can only be " +
		"iterated when they are first encountered.",
	CodeInsufficientPadding: "INSUFFICIENT_PADDING: simdjson requires the input JSON " +
		"string to have at least SIMDJSON_PADDING extra bytes " +
		"allocated, beyond the string's length. Consider using the " +
		"simdjson::padded_string class if needed.",
	CodeIncompleteArrayOrObject: "INCOMPLETE_ARRAY_OR_OBJECT: JSON document ended early in the " +
		"middle of an object or array. This is a fatal and " +
		"unrecoverable error.",
	CodeScalarDocumentAsValue: "SCALAR_DOCUMENT_AS_VALUE: A JSON document made of a scalar " +
		"(number, Boolean, null or string) is treated as a value. Use " +
		"get_bool(), get_double(), etc. on the document instead. ",
	CodeOutOfBounds:     "OUT_OF_BOUNDS: Attempt to access location outside of document.",
	CodeTrailingContent: "TRAILING_CONTENT: Unexpected trailing content in the JSON input.",
	CodeOutOfCapacity: "OUT_OF_CAPACITY: The capacity was exceeded, we cannot " +
		"allocate enough memory.",
	CodeUnknownField: "UNKNOWN_FIELD: The JSON object has a field that does not map " +
		"to any member of the target type (deny_unknown_fields).",
}

// String returns the human-readable message for c, or "unknown error" when c
// is not a known code.
func (c Code) String() string {
	if c >= 0 && int(c) < len(_codeStrings) && _codeStrings[c] != "" {
		return _codeStrings[c]
	}
	return "unknown error"
}

// Error is the error type returned by parsing and validation operations.
// It carries a code and an optional byte offset in the input.
type Error struct {
	// Code identifies the error category.
	Code Code
	// Offset is the byte offset in the input, or -1 when unknown.
	Offset int64
}

// _fixedErrors holds the shared values for errors whose offset is unknown.
// Lookup misses and type mismatches happen on hot paths, so these values need
// no per-call allocation.
var _fixedErrors = func() [CodeNumCodes]Error {
	var errs [CodeNumCodes]Error
	for i := range errs {
		errs[i] = Error{Code: Code(i), Offset: -1}
	}
	return errs
}()

// Error returns a formatted message with the code and, when known, its byte
// offset.
func (e *Error) Error() string {
	if e == nil {
		return "<nil>"
	}
	if e.Offset >= 0 {
		return fmt.Sprintf("simdjson: %s at offset %d", e.Code.String(), e.Offset)
	}
	return "simdjson: " + e.Code.String()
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

const _smallOffsetErrorLimit = 64

// _smallOffsetErrors holds shared immutable errors for the first 64 byte
// offsets. Malformed tiny documents report these offsets frequently, so
// sharing them avoids an allocation per failed parse.
const _smallOffsetErrorStride = 64

var _smallOffsetErrors = func() [_smallOffsetErrorLimit][_smallOffsetErrorStride]Error {
	var errs [_smallOffsetErrorLimit][_smallOffsetErrorStride]Error
	for off := range _smallOffsetErrorLimit {
		for c := range int(CodeNumCodes) {
			errs[off][c] = Error{Code: Code(c), Offset: int64(off)}
		}
	}
	return errs
}()

func errCode(c Code, off int64) *Error {
	if uint64(off) < _smallOffsetErrorLimit {
		return &_smallOffsetErrors[off][c&63]
	}
	return &Error{Code: c, Offset: off}
}

var _smallIncompleteErrors = func() [_smallOffsetErrorLimit]Error {
	var errs [_smallOffsetErrorLimit]Error
	for off := range errs {
		errs[off] = Error{Code: CodeIncompleteArrayOrObject, Offset: int64(off)}
	}
	return errs
}()

func errCodeIncomplete(off int64) *Error {
	if uint64(off) < _smallOffsetErrorLimit {
		return &_smallIncompleteErrors[off&63]
	}
	return &Error{Code: CodeIncompleteArrayOrObject, Offset: off}
}

// staticErrCode returns the shared error for an offset-less code. All
// callers pass a constant code within the _fixedErrors table.
func staticErrCode(c Code) *Error {
	return &_fixedErrors[c]
}

// CodeOf returns the code carried by err. It returns CodeOK when err is nil,
// CodeUnexpected when err does not contain an *Error, and otherwise the code
// from the first *Error in err's error tree.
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
	return CodeUnexpected
}
