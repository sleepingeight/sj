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

// TestCodeOf checks that error codes keep their value through direct use,
// wrapped and joined errors, and custom errors.As implementations.
func TestCodeOf(t *testing.T) {
	direct := &sj.Error{Code: sj.CodeNumberOverflow, Offset: 12}
	wrapped := fmt.Errorf("outer: %w", fmt.Errorf("inner: %w", direct))
	custom := asError{err: &sj.Error{Code: sj.CodeUTF8, Offset: 4}}
	joined := errors.Join(errors.New("other"), &sj.Error{Code: sj.CodeDepth, Offset: 9})

	tests := []struct {
		name string
		err  error
		want sj.Code
	}{
		{name: "nil", err: nil, want: sj.CodeOK},
		{name: "direct", err: direct, want: sj.CodeNumberOverflow},
		{name: "sentinel", err: sj.ErrTypeMismatch, want: sj.CodeIncorrectType},
		{name: "wrapped", err: wrapped, want: sj.CodeNumberOverflow},
		{
			name: "wrapped-wrapped",
			err:  fmt.Errorf("also: %w", wrapped),
			want: sj.CodeNumberOverflow,
		},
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
// category sentinel and stays visible through errors.Is and errors.AsType.
func TestErrorUnwrapTerminates(t *testing.T) {
	for code := range sj.CodeNumCodes {
		t.Run(strconv.Itoa(int(code)), func(t *testing.T) {
			original := &sj.Error{Code: code, Offset: 7}

			// The unwrap chain must end for every code.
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
		sj.ErrDepth,
		sj.ErrOutOfRange,
		sj.ErrTrailingContent,
		sj.ErrUnclosedString,
		sj.ErrUnescapedChars,
		sj.ErrEmpty,
		sj.ErrUnknownField,
		sj.ErrNumber,
		sj.ErrString,
		sj.ErrIncomplete,
		sj.ErrNumberOverflow,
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
		{name: "syntax", code: sj.CodeSyntax, want: true},
		{name: "incomplete", code: sj.CodeIncomplete, want: true},
		{name: "depth", code: sj.CodeDepth, want: true},
		{name: "ok", code: sj.CodeOK, want: false},
		{name: "utf8", code: sj.CodeUTF8, want: false},
		{name: "number", code: sj.CodeNumber, want: false},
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
		{name: "ok", code: sj.CodeOK, want: "SUCCESS: no error"},
		{
			name: "capacity",
			code: sj.CodeCapacity,
			want: "CAPACITY: document exceeds the maximum supported input size",
		},
		{
			name: "syntax",
			code: sj.CodeSyntax,
			want: "SYNTAX_ERROR: malformed JSON: unexpected or missing punctuation",
		},
		{
			name: "utf8",
			code: sj.CodeUTF8,
			want: "UTF8_ERROR: input is not valid UTF-8",
		},
		{name: "empty", code: sj.CodeEmpty, want: "EMPTY: no JSON value found"},
		{
			name: "unclosed-string",
			code: sj.CodeUnclosedString,
			want: "UNCLOSED_STRING: string is not terminated",
		},
		{
			name: "incomplete",
			code: sj.CodeIncomplete,
			want: "INCOMPLETE_DOCUMENT: JSON document ended inside an object or array",
		},
		{
			name: "out-of-range",
			code: sj.CodeNumberOutOfRange,
			want: "NUMBER_OUT_OF_RANGE: number does not fit the requested type",
		},
		{
			name: "number-overflow",
			code: sj.CodeNumberOverflow,
			want: "NUMBER_OVERFLOW: integer does not fit in 64 bits",
		},
		{
			name: "literal",
			code: sj.CodeLiteral,
			want: "LITERAL_ERROR: invalid literal, expected true, false, or null",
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

// TestErrorFormatting checks nil error text, text without an offset, and text
// with an offset.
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
			want: "sj: UTF8_ERROR: input is not valid UTF-8",
		},
		{
			name: "offset",
			err:  &sj.Error{Code: sj.CodeSyntax, Offset: 42},
			want: "sj: SYNTAX_ERROR: malformed JSON: unexpected or missing " +
				"punctuation at offset 42",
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

// TestErrorAtSharing checks the shared immutable error tables that hot error
// paths use.
func TestErrorAtSharing(t *testing.T) {
	const offset = 7

	t.Run("small offsets reuse entries with the same code", func(t *testing.T) {
		first := sj.ErrorAt(sj.CodeSyntax, offset)
		second := sj.ErrorAt(sj.CodeSyntax, offset)
		if first != second {
			t.Fatal("ErrorAt did not reuse a small-offset error")
		}
		if first.Code != sj.CodeSyntax || first.Offset != offset {
			t.Errorf("ErrorAt = %+v, want code %v and offset %d", *first, sj.CodeSyntax, offset)
		}
		if other := sj.ErrorAt(sj.CodeDepth, offset); other == first {
			t.Fatal("ErrorAt reused an error with a different code")
		}
	})

	t.Run("large offsets allocate distinct entries", func(t *testing.T) {
		first := sj.ErrorAt(sj.CodeSyntax, 100)
		second := sj.ErrorAt(sj.CodeSyntax, 100)
		if first == second {
			t.Fatal("large ErrorAt entries should not be shared")
		}
		if first.Code != sj.CodeSyntax || first.Offset != 100 {
			t.Errorf("large ErrorAt = %+v, want code %v and offset 100", *first, sj.CodeSyntax)
		}
	})

	t.Run("unknown offset reuses the fixed table", func(t *testing.T) {
		first := sj.ErrorAt(sj.CodeIncorrectType, -1)
		second := sj.ErrorAt(sj.CodeIncorrectType, -1)
		if first != second {
			t.Fatal("ErrorAt did not reuse the offset-less error")
		}
		if first.Code != sj.CodeIncorrectType || first.Offset != -1 {
			t.Errorf("ErrorAt = %+v, want code %v and offset -1",
				*first, sj.CodeIncorrectType)
		}
	})
}
