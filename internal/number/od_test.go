package number_test

import (
	"errors"
	"math"
	"math/rand"
	"strconv"
	"strings"
	"testing"

	"github.com/sleepingeight/sj"
	"github.com/sleepingeight/sj/internal/number"
	"github.com/sleepingeight/sj/internal/sjerr"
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

func TestParseODFloat64FastMatchesStrconv(t *testing.T) {
	tests := []struct {
		name   string
		input  string
		start  int
		wantOK bool
	}{
		{name: "zero", input: "0", wantOK: true},
		{name: "negative decimal zero", input: "-0.0", wantOK: true},
		{name: "integer", input: "42", wantOK: true},
		{name: "negative integer", input: "-42", wantOK: true},
		{name: "half", input: "0.5", wantOK: true},
		{name: "negative half", input: "-0.5", wantOK: true},
		{name: "fraction", input: "1.25", wantOK: true},
		{name: "negative fraction", input: "-3.5", wantOK: true},
		{name: "exponent", input: "1e5", wantOK: true},
		{name: "two-digit negative exponent", input: "1.5e-10", wantOK: true},
		{name: "long integer", input: "123456789012345", wantOK: true},
		{name: "small fraction", input: "0.0001", wantOK: true},
		{name: "nonzero start offset", input: "   1.25", start: 3, wantOK: true},
		{name: "negative at offset", input: "   -0.5", start: 3, wantOK: true},
		{name: "subnormal", input: "5e-324", wantOK: true},
		{name: "max float", input: "1.7976931348623157e308", wantOK: true},
		{name: "short exponent", input: "1.5e10", wantOK: true},
		{name: "one-digit exponent", input: "1.5e2", wantOK: true},
		{name: "signed exponent", input: "1.5e+2", wantOK: true},
		{name: "small negative exponent", input: "1.5e-3", wantOK: true},
		{name: "three-digit exponent", input: "1.5e123", wantOK: true},
		{name: "overflow routes to full parser", input: "1e309", wantOK: false},
		{name: "underflow to zero", input: "1e-400", wantOK: true},
		{name: "leading zero", input: "01", wantOK: false},
		{name: "missing fraction", input: "1.", wantOK: false},
		{name: "missing exponent", input: "1.5e", wantOK: false},
		{name: "trailing non-terminator", input: "1.5x", wantOK: false},
		{name: "trailing after exponent", input: "1.5e10x", wantOK: false},
		{name: "empty", input: "", wantOK: false},
		{name: "minus only", input: "-", wantOK: false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			b := []byte(tt.input)
			got, ok := number.ParseODFloat64Fast(b, tt.start, len(b))
			if ok != tt.wantOK {
				t.Fatalf("ParseODFloat64Fast(%q, %d) ok = %v, want %v",
					tt.input, tt.start, ok, tt.wantOK)
			}
			if !ok {
				return
			}
			token := tt.input[tt.start:]
			want, err := strconv.ParseFloat(token, 64)
			if err != nil {
				t.Fatalf("ParseFloat(%q) error = %v", token, err)
			}
			if math.Float64bits(got) != math.Float64bits(want) {
				t.Fatalf("ParseODFloat64Fast(%q, %d) = %v (%#016x), want %v (%#016x)",
					tt.input, tt.start, got, math.Float64bits(got),
					want, math.Float64bits(want))
			}

			neg, j := 0, tt.start
			if b[tt.start] == '-' {
				neg, j = 1, tt.start+1
			}
			head, ok := number.ParseODFloat64Head(b, len(b), neg, j)
			if !ok || math.Float64bits(head) != math.Float64bits(want) {
				t.Fatalf("ParseODFloat64Head(%q, %d) = %v, %v, want %v",
					tt.input, tt.start, head, ok, want)
			}
		})
	}
}

func TestParseODFloat64FastRandomParity(t *testing.T) {
	rng := rand.New(rand.NewSource(0xF64))
	fastHits := 0
	for range 10000 {
		var tok []byte
		if rng.Intn(3) == 0 {
			tok = append(tok, '-')
		}
		switch rng.Intn(5) {
		case 0:
			tok = append(tok, '0', '.')
			tok = appendRandomDigits(tok, rng, 1+rng.Intn(10))
		case 1:
			tok = append(tok, byte('1'+rng.Intn(9)))
			tok = appendRandomDigits(tok, rng, rng.Intn(10))
			tok = append(tok, '.')
			tok = appendRandomDigits(tok, rng, 1+rng.Intn(10))
		case 2:
			tok = append(tok, byte('1'+rng.Intn(9)))
			tok = appendRandomDigits(tok, rng, rng.Intn(10))
		case 3:
			tok = append(tok, byte('1'+rng.Intn(9)), '.')
			tok = appendRandomDigits(tok, rng, 1+rng.Intn(8))
			tok = appendRandomExponent(tok, rng)
		default:
			tok = append(tok, byte('1'+rng.Intn(9)))
			tok = appendRandomDigits(tok, rng, rng.Intn(8))
			tok = appendRandomExponent(tok, rng)
		}
		start := rng.Intn(3)
		b := make([]byte, start+len(tok))
		for i := range start {
			b[i] = ' '
		}
		copy(b[start:], tok)

		got, ok := number.ParseODFloat64Fast(b, start, len(b))
		if !ok {
			continue
		}
		fastHits++
		want, err := strconv.ParseFloat(string(tok), 64)
		if err == nil && !math.IsInf(want, 0) {
			if math.Float64bits(got) != math.Float64bits(want) {
				t.Fatalf("fast path %q at %d = %v (%#016x), want %v (%#016x)",
					tok, start, got, math.Float64bits(got),
					want, math.Float64bits(want))
			}
		}
	}
	if fastHits == 0 {
		t.Fatal("random parity test never entered the fast path")
	}
}

func TestParseODFloat32MatchesStrconv(t *testing.T) {
	tests := []struct {
		token    string
		wantHead bool
	}{
		{token: "0", wantHead: true},
		{token: "-0", wantHead: true},
		{token: "1.5", wantHead: true},
		{token: "-1.25", wantHead: true},
		{token: "0.5", wantHead: true},
		{token: "-0.5", wantHead: true},
		{token: "1e5", wantHead: true},
		{token: "1.5e-10", wantHead: true},
		{token: "123.5", wantHead: true},
		{token: "1234567.5", wantHead: true},
		{token: "1e-45", wantHead: true},
		{token: "3.4028235e38", wantHead: true},
		{token: "1.5e10", wantHead: true},
		{token: "1.5e2", wantHead: true},
		{token: "1.5e-3", wantHead: true},
		{token: "1.5e+2", wantHead: true},
	}
	for _, tt := range tests {
		t.Run(tt.token, func(t *testing.T) {
			tok := tt.token
			b := []byte(tok)
			want64, err := strconv.ParseFloat(tok, 32)
			if err != nil {
				t.Fatalf("ParseFloat(%q, 32) error = %v", tok, err)
			}
			want := float32(want64)

			got, advanced, err := number.ParseODFloat32(b, 0, len(b))
			if err != nil || !advanced {
				t.Fatalf("ParseODFloat32(%q) = %v, %v, %v, want %v, true, nil",
					tok, got, advanced, err, want)
			}
			if math.Float32bits(got) != math.Float32bits(want) {
				t.Fatalf("ParseODFloat32(%q) = %v (%#08x), want %v (%#08x)",
					tok, got, math.Float32bits(got), want, math.Float32bits(want))
			}

			neg, j := 0, 0
			if b[0] == '-' {
				neg, j = 1, 1
			}
			head, ok := number.ParseODFloat32Head(b, len(b), neg, j)
			if ok != tt.wantHead {
				t.Fatalf("ParseODFloat32Head(%q) ok = %v, want %v", tok, ok, tt.wantHead)
			}
			if ok && math.Float32bits(head) != math.Float32bits(want) {
				t.Fatalf("ParseODFloat32Head(%q) = %v, want %v", tok, head, want)
			}
		})
	}
}

func TestParseODFloat32Errors(t *testing.T) {
	tests := []struct {
		name         string
		input        string
		start        int
		wantAdvanced bool
		wantCode     sj.Code
		wantOffset   int64
	}{
		{
			name:         "positive float overflow",
			input:        "1e40",
			wantAdvanced: true,
			wantCode:     sj.CodeNumberOutOfRange,
			wantOffset:   0,
		},
		{
			name:         "negative float overflow",
			input:        "-1e40",
			wantAdvanced: true,
			wantCode:     sj.CodeNumberOutOfRange,
			wantOffset:   0,
		},
		{
			name:         "float overflow at offset",
			input:        "  -1e40",
			start:        2,
			wantAdvanced: true,
			wantCode:     sj.CodeNumberOutOfRange,
			wantOffset:   2,
		},
		{
			name:         "integer overflow",
			input:        "18446744073709551616",
			wantAdvanced: false,
			wantCode:     sj.CodeNumberOutOfRange,
			wantOffset:   0,
		},
		{
			name:         "malformed fraction",
			input:        "1.",
			wantAdvanced: false,
			wantCode:     sj.CodeNumber,
			wantOffset:   0,
		},
		{
			name:         "malformed exponent",
			input:        "1e+",
			wantAdvanced: false,
			wantCode:     sj.CodeNumber,
			wantOffset:   0,
		},
		{
			name:         "leading zero",
			input:        "01",
			wantAdvanced: false,
			wantCode:     sj.CodeNumber,
			wantOffset:   0,
		},
		{
			name:         "trailing garbage",
			input:        "1.5x",
			wantAdvanced: false,
			wantCode:     sj.CodeNumber,
			wantOffset:   0,
		},
		{
			name:         "empty",
			input:        "",
			wantAdvanced: false,
			wantCode:     sj.CodeNumber,
			wantOffset:   0,
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			b := []byte(tt.input)
			_, advanced, err := number.ParseODFloat32(b, tt.start, len(b))
			if advanced != tt.wantAdvanced {
				t.Fatalf("ParseODFloat32(%q, %d) advanced = %v, want %v",
					tt.input, tt.start, advanced, tt.wantAdvanced)
			}
			if sj.CodeOf(err) != tt.wantCode {
				t.Fatalf("ParseODFloat32(%q, %d) error = %v, want %v",
					tt.input, tt.start, err, tt.wantCode)
			}
			typed, ok := errors.AsType[*sjerr.Error](err)
			if !ok || typed.Offset != tt.wantOffset {
				t.Fatalf("ParseODFloat32(%q, %d) error = %+v, want offset %d",
					tt.input, tt.start, err, tt.wantOffset)
			}
		})
	}
}

func floatTokenState(b []byte, ts, te int) (
	neg bool,
	w uint64,
	nsig int,
	trunc bool,
	fracDigits int,
	exp int64,
) {
	j := ts
	if b[j] == '-' {
		neg = true
		j++
	}
	for j < te && b[j] != '.' && b[j] != 'e' && b[j] != 'E' {
		d := b[j] - '0'
		if nsig > 0 || d != 0 {
			if nsig < 19 {
				w = w*10 + uint64(d)
			} else if d != 0 {
				trunc = true
			}
			nsig++
		}
		j++
	}
	if j < te && b[j] == '.' {
		j++
		fstart := j
		for j < te && b[j] >= '0' && b[j] <= '9' {
			d := b[j] - '0'
			if nsig > 0 || d != 0 {
				if nsig < 19 {
					w = w*10 + uint64(d)
				} else if d != 0 {
					trunc = true
				}
				nsig++
			}
			j++
		}
		fracDigits = j - fstart
	}
	if j < te && (b[j] == 'e' || b[j] == 'E') {
		j++
		esign := int64(1)
		if j < te && b[j] == '+' {
			j++
		} else if j < te && b[j] == '-' {
			esign = -1
			j++
		}
		e := int64(0)
		for ; j < te && b[j] >= '0' && b[j] <= '9'; j++ {
			if e < 10000 {
				e = e*10 + int64(b[j]-'0')
			}
		}
		exp = esign * e
	}
	return neg, w, nsig, trunc, fracDigits, exp
}

func compareFinishFloatParsed(t *testing.T, b []byte, ts, te int) {
	t.Helper()
	neg, w, nsig, trunc, fracDigits, exp := floatTokenState(b, ts, te)
	got, gotErr := number.FinishFloatParsed(
		b, ts, te, neg, w, nsig, trunc, fracDigits, exp,
	)
	want, wantErr := number.ParseNumberValue(b, ts, te)
	if sj.CodeOf(gotErr) != sj.CodeOf(wantErr) {
		t.Fatalf("token %q: FinishFloatParsed error = %v, ParseNumberValue error = %v",
			b[ts:te], gotErr, wantErr)
	}
	if gotErr != nil {
		gotTyped, gotOK := errors.AsType[*sjerr.Error](gotErr)
		wantTyped, wantOK := errors.AsType[*sjerr.Error](wantErr)
		if !gotOK || !wantOK || gotTyped.Offset != wantTyped.Offset {
			t.Fatalf("token %q: errors %+v and %+v differ",
				b[ts:te], gotErr, wantErr)
		}
		return
	}
	if got.Kind != want.Kind ||
		(got.Kind == number.NumFloat64 &&
			math.Float64bits(got.F64) != math.Float64bits(want.F64)) {
		t.Fatalf("token %q: FinishFloatParsed = %+v, ParseNumberValue = %+v",
			b[ts:te], got, want)
	}
}

func TestFinishFloatParsedDifferential(t *testing.T) {
	tokens := []string{
		"0.0",
		"-0.0",
		"1.5",
		"1e0",
		"-1.5e2",
		"1e23",
		"1e309",
		"-1e309",
		"5e-324",
		"2.2250738585072014e-308",
		"123456789012345678901234567890.5",
		"1.2345678901234567890123456789e-300",
		"0.0000000000000000000012345678901234567890123456789",
		"1000000000000000000000000000000.0",
		"123456789012345678900000000000000000000e-20",
		"999999999999999999900000000000000000000.0",
		"0." + strings.Repeat("0", 50) + "1",
		"1e999999999999999999999999",
		"1.00000000000000000000000000000000000000000000000001",
	}
	for _, tok := range tokens {
		t.Run(tok, func(t *testing.T) {
			for _, prefix := range []int{0, 3} {
				b := make([]byte, prefix+len(tok))
				for i := range prefix {
					b[i] = ' '
				}
				copy(b[prefix:], tok)
				compareFinishFloatParsed(t, b, prefix, len(b))
			}
		})
	}
}

func TestFinishFloatParsedRandomDifferential(t *testing.T) {
	rng := rand.New(rand.NewSource(0xF1A7))
	for iter := range 10000 {
		var tok []byte
		if rng.Intn(3) == 0 {
			tok = append(tok, '-')
		}
		switch rng.Intn(6) {
		case 0:
			tok = append(tok, '0', '.')
			tok = appendRandomDigits(tok, rng, 1+rng.Intn(25))
		case 1:
			tok = append(tok, byte('1'+rng.Intn(9)))
			tok = appendRandomDigits(tok, rng, rng.Intn(24))
			tok = append(tok, '.')
			tok = appendRandomDigits(tok, rng, 1+rng.Intn(25))
		case 2:
			tok = append(tok, byte('1'+rng.Intn(9)))
			tok = appendRandomDigits(tok, rng, rng.Intn(24))
			tok = appendRandomExponent(tok, rng)
		case 3:
			tok = append(tok, byte('1'+rng.Intn(9)))
			tok = appendRandomDigits(tok, rng, rng.Intn(24))
			tok = append(tok, '.')
			tok = appendRandomDigits(tok, rng, 1+rng.Intn(25))
			tok = appendRandomExponent(tok, rng)
		case 4:
			tok = append(tok, '0', '.')
			tok = appendRandomDigits(tok, rng, 1+rng.Intn(25))
			tok = appendRandomExponent(tok, rng)
		default:
			tok = append(tok, byte('1'+rng.Intn(9)))
			tok = appendRandomDigits(tok, rng, rng.Intn(30))
			tok = appendRandomExponent(tok, rng)
		}
		prefix := rng.Intn(4)
		b := make([]byte, prefix+len(tok))
		for i := range prefix {
			b[i] = ' '
		}
		copy(b[prefix:], tok)
		compareFinishFloatParsed(t, b, prefix, len(b))
		if t.Failed() {
			t.Fatalf("iteration %d token %q", iter, tok)
		}
	}
}
