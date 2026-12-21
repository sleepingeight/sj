package sj_test

import (
	"errors"
	"fmt"
	"io"
	"strconv"
	"strings"
	"testing"

	"github.com/sleepingeight/sj"
)

type asError struct {
	err *sj.Error
}

func (asError) Error() string { return "custom" }

func (e asError) As(target any) bool {
	p, ok := target.(**sj.Error)
	if ok {
		*p = e.err
	}
	return ok
}

// TestCodeOf checks that error codes survive direct use, wrapping, joining,
// and custom errors.As implementations.
func TestCodeOf(t *testing.T) {
	direct := &sj.Error{Code: sj.CodeBigint, Offset: 12}
	wrapped := fmt.Errorf("outer: %w", fmt.Errorf("inner: %w", direct))
	custom := asError{err: &sj.Error{Code: sj.CodeUTF8, Offset: 4}}
	joined := errors.Join(errors.New("other"), &sj.Error{Code: sj.CodeDepth, Offset: 9})

	tests := []struct {
		name string
		err  error
		want sj.Code
	}{
		{name: "nil", err: nil, want: sj.CodeOK},
		{name: "direct", err: direct, want: sj.CodeBigint},
		{name: "sentinel", err: sj.ErrTypeMismatch, want: sj.CodeIncorrectType},
		{name: "wrapped", err: wrapped, want: sj.CodeBigint},
		{name: "wrapped-wrapped", err: fmt.Errorf("also: %w", wrapped), want: sj.CodeBigint},
		{name: "joined", err: joined, want: sj.CodeDepth},
		{name: "as-method", err: custom, want: sj.CodeUTF8},
		{name: "non-error", err: errors.New("plain failure"), want: sj.CodeUnexpected},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := sj.CodeOf(tt.err); got != tt.want {
				t.Errorf("CodeOf(%v) = %v, want %v", tt.err, got, tt.want)
			}
		})
	}
}

// TestErrorUnwrapTerminates checks that every code reaches a terminal
// category sentinel and remains visible through errors.Is and errors.AsType.
func TestErrorUnwrapTerminates(t *testing.T) {
	for code := range sj.CodeNumCodes {
		t.Run(strconv.Itoa(int(code)), func(t *testing.T) {
			original := &sj.Error{Code: code, Offset: 7}

			// The unwrap chain must terminate for every code.
			var current error = original
			for depth := 0; current != nil; depth++ {
				if depth == 3 {
					t.Fatal("error unwrap chain does not terminate")
				}
				current = errors.Unwrap(current)
			}

			wrapped := fmt.Errorf("parse: %w", original)
			if errors.Is(wrapped, io.EOF) {
				t.Fatal("parse error matched EOF")
			}
			if sentinel := errors.Unwrap(original); sentinel != nil {
				if !errors.Is(wrapped, sentinel) {
					t.Fatalf("error lost category %v", sentinel)
				}
				if errors.Unwrap(sentinel) != nil {
					t.Fatal("category sentinel must end the unwrap chain")
				}
			}

			got, ok := errors.AsType[*sj.Error](wrapped)
			if !ok || got != original || got.Offset != 7 {
				t.Fatal("wrapped error lost code or offset")
			}
		})
	}
}

// TestSentinelErrorsHaveUnknownOffset checks that category sentinels do not
// claim a byte offset.
func TestSentinelErrorsHaveUnknownOffset(t *testing.T) {
	sentinels := []*sj.Error{
		sj.ErrInvalidJSON,
		sj.ErrInvalidUTF8,
		sj.ErrTypeMismatch,
		sj.ErrOutOfBounds,
		sj.ErrNoSuchField,
		sj.ErrDepth,
		sj.ErrOutOfRange,
		sj.ErrUnsupportedArch,
		sj.ErrInvalidPointer,
		sj.ErrTrailingContent,
		sj.ErrUnclosedString,
		sj.ErrUnescapedChars,
		sj.ErrEmpty,
		sj.ErrUnknownField,
		sj.ErrNumber,
		sj.ErrString,
		sj.ErrIncomplete,
		sj.ErrOutOfOrder,
		sj.ErrIndexOutOfBounds,
		sj.ErrBigint,
	}
	for _, sentinel := range sentinels {
		if sentinel.Offset != -1 {
			t.Errorf("sentinel %v offset = %d, want -1", sentinel.Code, sentinel.Offset)
		}
		if message := sentinel.Error(); strings.Contains(message, " at offset ") {
			t.Errorf("sentinel %v message = %q, want no offset", sentinel.Code, message)
		}
	}
}

// TestIsFatalCodes checks which codes identify unrecoverable parser state.
func TestIsFatalCodes(t *testing.T) {
	tests := []struct {
		name string
		code sj.Code
		want bool
	}{
		{name: "tape", code: sj.CodeTape, want: true},
		{name: "incomplete", code: sj.CodeIncompleteArrayOrObject, want: true},
		{name: "out-of-order", code: sj.CodeOutOfOrderIteration, want: true},
		{name: "depth", code: sj.CodeDepth, want: true},
		{name: "ok", code: sj.CodeOK, want: false},
		{name: "utf8", code: sj.CodeUTF8, want: false},
		{name: "number", code: sj.CodeNumber, want: false},
		{name: "no-such-field", code: sj.CodeNoSuchField, want: false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := tt.code.IsFatal(); got != tt.want {
				t.Errorf("%v IsFatal() = %v, want %v", tt.code, got, tt.want)
			}
		})
	}
}

// TestCodeString checks stable message text and out-of-range fallback.
func TestCodeString(t *testing.T) {
	tests := []struct {
		name string
		code sj.Code
		want string
	}{
		{name: "ok", code: sj.CodeOK, want: "SUCCESS: No error"},
		{
			name: "capacity",
			code: sj.CodeCapacity,
			want: "CAPACITY: This parser can't support a document that big",
		},
		{
			name: "tape",
			code: sj.CodeTape,
			want: "TAPE_ERROR: The JSON document has an improper structure: " +
				"missing or superfluous commas, braces, missing keys, etc.  " +
				"This is a fatal and unrecoverable error.",
		},
		{
			name: "utf8",
			code: sj.CodeUTF8,
			want: "UTF8_ERROR: The input is not valid UTF-8",
		},
		{name: "empty", code: sj.CodeEmpty, want: "EMPTY: no JSON found"},
		{
			name: "unclosed-string",
			code: sj.CodeUnclosedString,
			want: "UNCLOSED_STRING: A string is opened, but never closed.",
		},
		{
			name: "incomplete",
			code: sj.CodeIncompleteArrayOrObject,
			want: "INCOMPLETE_ARRAY_OR_OBJECT: JSON document ended early in the " +
				"middle of an object or array. This is a fatal and " +
				"unrecoverable error.",
		},
		{
			name: "no-such-field",
			code: sj.CodeNoSuchField,
			want: "NO_SUCH_FIELD: The JSON field referenced does not exist in " +
				"this object.",
		},
		{
			name: "out-of-range",
			code: sj.CodeNumberOutOfRange,
			want: "NUMBER_OUT_OF_RANGE: The JSON number is too large or too " +
				"small to fit within the requested type.",
		},
		{
			name: "padding",
			code: sj.CodeInsufficientPadding,
			want: "INSUFFICIENT_PADDING: simdjson requires the input JSON " +
				"string to have at least SIMDJSON_PADDING extra bytes " +
				"allocated, beyond the string's length. Consider using the " +
				"simdjson::padded_string class if needed.",
		},
		{name: "negative", code: -1, want: "unknown error"},
		{name: "past-end", code: sj.CodeNumCodes, want: "unknown error"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := tt.code.String(); got != tt.want {
				t.Errorf("Code(%v).String() = %q, want %q", int(tt.code), got, tt.want)
			}
		})
	}

	// Every valid code must produce the "NAME: message" form.
	for code := range sj.CodeNumCodes {
		message := code.String()
		if message == "unknown error" || !strings.Contains(message, ": ") {
			t.Errorf("code %d String() = %q lacks message prefix", int(code), message)
		}
	}
}

// TestErrorFormatting checks nil, offset-less, and offset-bearing error text.
func TestErrorFormatting(t *testing.T) {
	tests := []struct {
		name string
		err  *sj.Error
		want string
	}{
		{name: "nil", err: nil, want: "<nil>"},
		{
			name: "no-offset",
			err:  &sj.Error{Code: sj.CodeUTF8, Offset: -1},
			want: "simdjson: UTF8_ERROR: The input is not valid UTF-8",
		},
		{
			name: "offset",
			err:  &sj.Error{Code: sj.CodeTape, Offset: 42},
			want: "simdjson: TAPE_ERROR: The JSON document has an improper " +
				"structure: missing or superfluous commas, braces, missing " +
				"keys, etc.  This is a fatal and unrecoverable error. at " +
				"offset 42",
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := tt.err.Error(); got != tt.want {
				t.Errorf("Error() = %q, want %q", got, tt.want)
			}
		})
	}
}
