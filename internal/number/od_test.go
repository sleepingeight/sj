package number_test

import (
	"math/rand"
	"testing"

	"github.com/sleepingeight/sj/internal/number"
)

func TestParseODNumberFastMatchesDOM(t *testing.T) {
	tests := []struct {
		name     string
		input    string
		start    int
		wantFast bool
	}{
		{name: "zero", input: "0", wantFast: true},
		{name: "negative zero", input: "-0", wantFast: true},
		{name: "integer", input: "12345", wantFast: true},
		{name: "negative integer", input: "-42", wantFast: true},
		{name: "max int64", input: "9223372036854775807", wantFast: true},
		{name: "min int64", input: "-9223372036854775808", wantFast: true},
		{
			name:     "max int64 plus one routes to general parser",
			input:    "9223372036854775808",
			wantFast: false,
		},
		{
			name:     "max uint64 routes to general parser",
			input:    "18446744073709551615",
			wantFast: false,
		},
		{
			name:     "below min int64 routes to general parser",
			input:    "-9223372036854775809",
			wantFast: false,
		},
		{name: "short float", input: "1.25", wantFast: true},
		{name: "negative fraction", input: "-0.5", wantFast: true},
		{name: "signed two-digit exponent", input: "1.5e+02", wantFast: true},
		{name: "three-digit exponent", input: "1.5e+123", wantFast: true},
		{name: "short exponent", input: "1.5e10", wantFast: true},
		{name: "one-digit exponent", input: "1.5e2", wantFast: true},
		{name: "negative exponent", input: "1.5e-3", wantFast: true},
		{name: "signed exponent", input: "1.5e+2", wantFast: true},
		{
			name:     "long mantissa routes to general parser",
			input:    "1.234567890123456789012345",
			wantFast: false,
		},
		{name: "leading zero", input: "01", wantFast: false},
		{name: "missing fraction", input: "1.", wantFast: false},
		{name: "missing exponent", input: "1.5e", wantFast: false},
		{name: "missing exponent digits", input: "1.5e+", wantFast: false},
		{name: "trailing non-terminator", input: "1.5x", wantFast: false},
		{name: "trailing after exponent", input: "1.5e10x", wantFast: false},
		{name: "overflow exponent routes to general parser", input: "1e999", wantFast: false},
		{name: "trailing terminator", input: "1.5 ", wantFast: true},
		{name: "exponent with trailing terminator", input: "1.5e10 ", wantFast: true},
		{name: "nonzero start offset", input: "   1.5", start: 3, wantFast: true},
		{name: "negative at offset", input: "   -42", start: 3, wantFast: true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			b := []byte(tt.input)
			got, ok := number.ParseODNumberFast(b, tt.start, len(b))
			if ok != tt.wantFast {
				t.Fatalf("ParseODNumberFast(%q, %d) ok = %v, want %v",
					tt.input, tt.start, ok, tt.wantFast)
			}
			if !ok {
				return
			}
			_, want, err := number.ParseDOMNumber(b, tt.start, len(b))
			if err != nil {
				t.Fatalf("ParseDOMNumber(%q, %d) error = %v", tt.input, tt.start, err)
			}
			if !sameNumber(got, want) {
				t.Fatalf("ParseODNumberFast(%q, %d) = %+v, want %+v",
					tt.input, tt.start, got, want)
			}
		})
	}
}

func randomODNumberToken(rng *rand.Rand) []byte {
	tok := make([]byte, 0, 48)
	if rng.Intn(3) == 0 {
		tok = append(tok, '-')
	}
	switch rng.Intn(5) {
	case 0:
		tok = append(tok, '0')
	case 1:
		tok = append(tok, byte('1'+rng.Intn(9)))
		tok = appendRandomDigits(tok, rng, rng.Intn(20))
	case 2:
		tok = append(tok, byte('1'+rng.Intn(9)), '.')
		tok = appendRandomDigits(tok, rng, 1+rng.Intn(19))
	case 3:
		tok = append(tok, byte('1'+rng.Intn(9)))
		tok = appendRandomDigits(tok, rng, rng.Intn(18))
		tok = append(tok, '.')
		tok = appendRandomDigits(tok, rng, 1+rng.Intn(18))
	default:
		tok = append(tok, byte('1'+rng.Intn(9)))
		tok = appendRandomDigits(tok, rng, rng.Intn(10))
		tok = appendRandomExponent(tok, rng)
	}
	return tok
}

func TestParseODNumberFastRandomParity(t *testing.T) {
	rng := rand.New(rand.NewSource(0x0D0B5))
	fastHits := 0
	for range 20000 {
		tok := randomODNumberToken(rng)
		start := rng.Intn(4)
		b := make([]byte, start+len(tok)+1)
		for i := range start {
			b[i] = ' '
		}
		copy(b[start:], tok)
		b[len(b)-1] = ' '

		got, ok := number.ParseODNumberFast(b, start, len(b))
		if !ok {
			continue
		}
		fastHits++
		_, want, err := number.ParseDOMNumber(b, start, len(b))
		if err != nil {
			t.Fatalf("fast path accepted %q at %d, full parser error = %v",
				b[start:], start, err)
		}
		if !sameNumber(got, want) {
			t.Fatalf("fast path %q at %d = %+v, full parser = %+v",
				b[start:], start, got, want)
		}
	}
	if fastHits == 0 {
		t.Fatal("random parity test never entered the fast path")
	}
}
