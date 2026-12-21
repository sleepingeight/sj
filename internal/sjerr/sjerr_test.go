package sjerr_test

import (
	"errors"
	"fmt"
	"strings"
	"testing"

	"github.com/sleepingeight/sj/internal/sjerr"
)

func TestSmallOffsetErrorSharing(t *testing.T) {
	const offset = 7

	t.Run("small offsets reuse entries with the same code", func(t *testing.T) {
		first := sjerr.At(sjerr.CodeTape, offset)
		second := sjerr.At(sjerr.CodeTape, offset)
		if first != second {
			t.Fatal("sjerr.At did not reuse a small-offset error")
		}
		if first.Code != sjerr.CodeTape || first.Offset != offset {
			t.Errorf("sjerr.At = %+v, want code %v and offset %d", *first, sjerr.CodeTape, offset)
		}
		if other := sjerr.At(sjerr.CodeDepth, offset); other == first {
			t.Fatal("sjerr.At reused an error with a different code")
		}
	})

	t.Run("large offsets allocate distinct entries", func(t *testing.T) {
		first := sjerr.At(sjerr.CodeTape, 100)
		second := sjerr.At(sjerr.CodeTape, 100)
		if first == second {
			t.Fatal("large sjerr.At entries should not be shared")
		}
		if first.Code != sjerr.CodeTape || first.Offset != 100 {
			t.Errorf("large sjerr.At = %+v, want code %v and offset 100", *first, sjerr.CodeTape)
		}
	})

	t.Run("incomplete errors reuse small-offset entries", func(t *testing.T) {
		first := sjerr.Incomplete(offset)
		second := sjerr.Incomplete(offset)
		if first != second {
			t.Fatal("sjerr.Incomplete did not reuse a small-offset error")
		}
		if first.Code != sjerr.CodeIncompleteArrayOrObject || first.Offset != offset {
			t.Errorf("sjerr.Incomplete = %+v, want code %v and offset %d",
				*first, sjerr.CodeIncompleteArrayOrObject, offset)
		}
	})

	t.Run("static errors reuse the fixed table", func(t *testing.T) {
		first := sjerr.Static(sjerr.CodeIncorrectType)
		second := sjerr.Static(sjerr.CodeIncorrectType)
		if first != second {
			t.Fatal("sjerr.Static did not reuse the offset-less error")
		}
		if first.Code != sjerr.CodeIncorrectType || first.Offset != -1 {
			t.Errorf("sjerr.Static = %+v, want code %v and offset -1",
				*first, sjerr.CodeIncorrectType)
		}
	})
}

func TestErrorFormatting(t *testing.T) {
	tests := []struct {
		name string
		err  *sjerr.Error
		want string
	}{
		{
			name: "nil",
			err:  nil,
			want: "<nil>",
		},
		{
			name: "without offset",
			err:  &sjerr.Error{Code: sjerr.CodeUTF8, Offset: -1},
			want: "simdjson: UTF8_ERROR: The input is not valid UTF-8",
		},
		{
			name: "with offset",
			err:  &sjerr.Error{Code: sjerr.CodeTape, Offset: 42},
			want: "simdjson: TAPE_ERROR: The JSON document has an improper " +
				"structure: missing or superfluous commas, braces, missing keys, " +
				"etc.  This is a fatal and unrecoverable error. at offset 42",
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

func TestCodeMessagesAndFatality(t *testing.T) {
	if got := sjerr.CodeUTF8.String(); !strings.HasPrefix(got, "UTF8_ERROR:") {
		t.Errorf("CodeUTF8.String() = %q, want UTF8_ERROR prefix", got)
	}
	if got := sjerr.Code(-1).String(); got != "unknown error" {
		t.Errorf("Code(-1).String() = %q, want unknown error", got)
	}
	if !sjerr.CodeTape.IsFatal() {
		t.Error("CodeTape.IsFatal() = false, want true")
	}
	if sjerr.CodeUTF8.IsFatal() {
		t.Error("CodeUTF8.IsFatal() = true, want false")
	}
}

func TestCodeOf(t *testing.T) {
	err := sjerr.At(sjerr.CodeTape, 7)
	wrapped := fmt.Errorf("outer: %w", err)
	tests := []struct {
		name string
		err  error
		want sjerr.Code
	}{
		{name: "nil", err: nil, want: sjerr.CodeOK},
		{name: "direct", err: err, want: sjerr.CodeTape},
		{name: "wrapped", err: wrapped, want: sjerr.CodeTape},
		{name: "plain", err: errors.New("unknown"), want: sjerr.CodeUnexpected},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := sjerr.CodeOf(tt.err); got != tt.want {
				t.Fatalf("CodeOf(%v) = %v, want %v", tt.err, got, tt.want)
			}
		})
	}
}
