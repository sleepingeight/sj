package sj_test

import (
	"testing"

	"github.com/sleepingeight/sj"
)

func TestValidateUTF8(t *testing.T) {
	tests := []struct {
		name string
		in   string
		want bool
	}{
		{name: "empty", in: "", want: true},
		{name: "ascii", in: "plain ascii", want: true},
		{name: "latin", in: "café", want: true},
		{name: "emoji", in: "😀", want: true},
		{name: "lone continuation", in: "\x80", want: false},
		{name: "invalid byte", in: "\xff", want: false},
		{name: "truncated two-byte", in: "\xc3", want: false},
		{name: "overlong two-byte", in: "\xc0\x80", want: false},
		{name: "overlong three-byte", in: "\xe0\x80\x80", want: false},
		{name: "surrogate", in: "\xed\xa0\x80", want: false},
		{name: "above max", in: "\xf4\x90\x80\x80", want: false},
		{name: "truncated", in: "\xe2\x82", want: false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := sj.ValidateUTF8([]byte(tt.in)); got != tt.want {
				t.Errorf("ValidateUTF8(%q) = %v, want %v", tt.in, got, tt.want)
			}
			if got := sj.ValidateUTF8String(tt.in); got != tt.want {
				t.Errorf("ValidateUTF8String(%q) = %v, want %v", tt.in, got, tt.want)
			}
		})
	}
	if !sj.ValidateUTF8(nil) {
		t.Error("ValidateUTF8(nil) = false, want true")
	}
}

var _utf8Sink bool

func TestValidateUTF8Allocations(t *testing.T) {
	valid := []byte("café 😀")
	invalid := []byte("\xe2\x82")
	validString := string(valid)
	invalidString := string(invalid)

	if allocs := testing.AllocsPerRun(100, func() {
		_utf8Sink = sj.ValidateUTF8(valid) && !sj.ValidateUTF8(invalid)
	}); allocs != 0 {
		t.Fatalf("ValidateUTF8 allocations = %.2f, want 0", allocs)
	}
	if allocs := testing.AllocsPerRun(100, func() {
		_utf8Sink = sj.ValidateUTF8String(validString) && !sj.ValidateUTF8String(invalidString)
	}); allocs != 0 {
		t.Fatalf("ValidateUTF8String allocations = %.2f, want 0", allocs)
	}
	if !_utf8Sink {
		t.Fatal("ValidateUTF8 allocation check produced false result")
	}
}
