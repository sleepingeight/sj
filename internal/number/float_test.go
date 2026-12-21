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

func checkFloatToken(t *testing.T, tok string, offset int) {
	t.Helper()
	b := make([]byte, offset+len(tok))
	for k := range offset {
		b[k] = ' '
	}
	copy(b[offset:], tok)
	got, perr := number.ParseNumberValue(b, offset, len(b))
	want, serr := strconv.ParseFloat(tok, 64)
	if serr != nil && math.IsInf(want, 0) {
		if perr == nil {
			t.Fatalf(
				"ParseFloat(%q)=%v,%v; number.ParseNumberValue at %d succeeded with %+v",
				tok,
				want,
				serr,
				offset,
				got,
			)
		}
		if sj.CodeOf(perr) != sj.CodeNumber {
			t.Fatalf(
				"ParseFloat(%q) overflow at %d: code=%v, want sj.CodeNumber",
				tok,
				offset,
				sj.CodeOf(perr),
			)
		}
		e, ok := errors.AsType[*sjerr.Error](perr)
		if !ok || e.Offset != int64(offset) {
			t.Fatalf(
				"ParseFloat(%q) overflow at %d: error=%+v, want *sjerr.Error{Offset:%d}",
				tok,
				offset,
				perr,
				offset,
			)
		}
		return
	}
	if perr != nil {
		t.Fatalf(
			"ParseFloat(%q)=%v,%v; number.ParseNumberValue at %d returned unexpected error %v",
			tok,
			want,
			serr,
			offset,
			perr,
		)
	}
	if got.Kind != number.NumFloat64 {
		t.Fatalf("ParseFloat(%q) at %d: kind=%v, want number.NumFloat64", tok, offset, got.Kind)
	}
	if math.Float64bits(got.F64) != math.Float64bits(want) {
		t.Fatalf("ParseFloat(%q) at %d: got %v (bits %#016x), want %v (bits %#016x)",
			tok, offset, got.F64, math.Float64bits(got.F64), want, math.Float64bits(want))
	}
}

func TestFloatTokenMatchesStrconv(t *testing.T) {
	tokens := []string{
		// Existing number_slowpath_test.go cases.
		"123456789012345678901234567890.5",
		"0.1234567890123456789012345",
		"12345678901234567890.0",
		"1.00000000000000000000000000001",
		"18446744073709551616.0",
		"-1.2345678901234567890123456789e-300",
		"1e23",
		"1e+23",
		"1E23",
		"1e-23",
		"1e308",
		"-1e308",
		"1.7976931348623157e308",
		"1.7976931348623155e308",
		"1e-308",
		"2.2250738585072014e-308",
		"2.2250738585072011e-308",
		"1e-323",
		"5e-324",
		"4.9406564584124654e-324",
		"1e-400",
		"-1e-400",
		"0.000000000000000000000000000000000000000000001",
		"-0e100",
		"-0e-1000",
		"-0e1000",
		"1e309",
		"-1e309",
		"1e100000",
		"-1e100000",
		"123456789012345678901234567890e308",
		"0e1000",
		"0e-1000",
		// Trailing zeros beyond 19 significant digits.
		"10000000000000000000.0",
		"1000000000000000000000000000000.0",
		"1." + strings.Repeat("0", 30),
		"0.000001" + strings.Repeat("0", 30),
		"123456789012345678900000000000000000000.0",
		"123456789012345678900000000000000000000e-20",
		"999999999999999999900000000000000000000.0",
		"1.0000000000000000000",
		"10.0000000000000000000",
		"100000000000000000000000000000e-30",
		"0.000000000000000000010000000000000000000",
		"9.999999999999999999999999999999999e0",
		// Subnormal boundaries and minimum normal neighbors.
		"2e-324",
		"2.4703282292062327e-324",
		"2.4703282292062328e-324",
		"4e-324",
		"7e-324",
		"1.5e-323",
		"2.2250738585072009e-308",
		"2.2250738585072010e-308",
		"2.2250738585072011e-308",
		"2.2250738585072012e-308",
		"2.2250738585072013e-308",
		"2.2250738585072014e-308",
		"2.2250738585072015e-308",
		"2.2250738585072016e-308",
		"2.2250738585072017e-308",
		"2.2250738585072018e-308",
		"4.4501477170144023e-308",
		// Maximum finite neighbors and overflow edges.
		"1.7976931348623158e308",
		"1.7976931348623159e308",
		"-1.7976931348623159e308",
		// Signed zeros under huge exponents.
		"0.0",
		"-0.0",
		"-0e-0",
		"-0.0e+0",
		"-0e100000",
		"-0e-100000",
		"-0.0e-100000",
		"-0e999999999999999999999999999999",
		"0e100000",
		"0e-100000",
		"0." + strings.Repeat("0", 50) + "e-1000",
		"-0." + strings.Repeat("0", 50) + "e1000",
		// Exponent saturation and leading zeros in the exponent.
		"1e000000000000000000000000001",
		"1e-000000000000000000000000001",
		"1e999999999999999999999999999999",
		"-1e-999999999999999999999999999999",
		"0e999999999999999999999999999999",
		"123.456e-999999999999999999999999",
		"1e+00000000000000000000100",
	}
	lengths := []int{0, 1, 2, 15, 18, 19, 20, 21, 22, 23, 24, 30, 100, 300,
		322, 323, 324, 325, 342, 343, 344, 400, 1000}
	for _, n := range lengths {
		tokens = append(tokens, "0."+strings.Repeat("0", n)+"1")
		tokens = append(tokens, "-0."+strings.Repeat("0", n)+"1e5")
	}
	for p := -344; p <= 309; p++ {
		es := strconv.Itoa(p)
		tokens = append(tokens, "1e"+es, "-1e"+es)
	}
	for _, tok := range tokens {
		t.Run(tok, func(t *testing.T) {
			checkFloatToken(t, tok, 0)
			checkFloatToken(t, tok, 7)
		})
	}
}

func TestFloatOverflowTokenOffset(t *testing.T) {
	for _, tok := range []string{
		"1e309",
		"-1e309",
		"1e100000",
		"-1e100000",
		"123456789012345678901234567890e308",
		"1e999999999999999999999999999999",
		"1.7976931348623159e308",
	} {
		for _, offset := range []int{1, 5, 17} {
			b := make([]byte, offset+len(tok))
			for k := range offset {
				b[k] = ' '
			}
			copy(b[offset:], tok)
			_, err := number.ParseNumberValue(b, offset, len(b))
			if err == nil {
				t.Fatalf("%q at offset %d: unexpected success", tok, offset)
			}
			if sj.CodeOf(err) != sj.CodeNumber {
				t.Fatalf(
					"%q at offset %d: code=%v, want sj.CodeNumber",
					tok,
					offset,
					sj.CodeOf(err),
				)
			}
			e, ok := err.(*sjerr.Error)
			if !ok || e.Offset != int64(offset) {
				t.Fatalf(
					"%q at offset %d: error=%+v, want *sjerr.Error{Offset:%d}",
					tok,
					offset,
					err,
					offset,
				)
			}
		}
	}
}

func appendRandomExponent(tok []byte, rng *rand.Rand) []byte {
	tok = append(tok, 'e')
	if rng.Intn(2) == 0 {
		if rng.Intn(2) == 0 {
			tok = append(tok, '+')
		} else {
			tok = append(tok, '-')
		}
	}
	switch {
	case rng.Intn(20) == 0:
		for i, n := 0, 20+rng.Intn(15); i < n; i++ {
			tok = append(tok, byte('0'+rng.Intn(10)))
		}
	case rng.Intn(8) == 0:
		for i, n := 0, rng.Intn(10); i < n; i++ {
			tok = append(tok, '0')
		}
		tok = append(tok, byte('1'+rng.Intn(9)))
	default:
		tok = strconv.AppendInt(tok, int64(rng.Intn(700)), 10)
	}
	return tok
}

func appendRandomDigits(tok []byte, rng *rand.Rand, n int) []byte {
	for range n {
		switch rng.Intn(16) {
		case 0:
			tok = append(tok, '0')
		case 1:
			tok = append(tok, '9')
		default:
			tok = append(tok, byte('0'+rng.Intn(10)))
		}
	}
	return tok
}

func TestFloatRandomDifferential(t *testing.T) {
	rng := rand.New(rand.NewSource(0x5EEDF10A7))
	tok := make([]byte, 0, 96)
	const iterations = 200000
	for iter := range iterations {
		tok = tok[:0]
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
		case 5:
			// Exact integers of 1..25 digits with an exponent.
			tok = append(tok, byte('1'+rng.Intn(9)))
			tok = appendRandomDigits(tok, rng, rng.Intn(24))
			tok = appendRandomExponent(tok, rng)
		}
		got, perr := number.ParseNumberValue(tok, 0, len(tok))
		want, serr := strconv.ParseFloat(string(tok), 64)
		if serr != nil && math.IsInf(want, 0) {
			if perr == nil || sj.CodeOf(perr) != sj.CodeNumber {
				t.Fatalf(
					"iter %d token %q: want sj.CodeNumber overflow, got %+v, %v",
					iter,
					tok,
					got,
					perr,
				)
			}
			continue
		}
		if perr != nil {
			t.Fatalf(
				"iter %d token %q: ParseFloat=%v,%v, number.ParseNumberValue error %v",
				iter,
				tok,
				want,
				serr,
				perr,
			)
		}
		if got.Kind != number.NumFloat64 {
			t.Fatalf("iter %d token %q: kind=%v, want number.NumFloat64", iter, tok, got.Kind)
		}
		if math.Float64bits(got.F64) != math.Float64bits(want) {
			t.Fatalf("iter %d token %q: got %v (%#016x), want %v (%#016x)",
				iter, tok, got.F64, math.Float64bits(got.F64), want, math.Float64bits(want))
		}
	}
}

var _parseNumberSink number.Number
var _parseNumberErrorSink error

func TestFloatParseNoAllocs(t *testing.T) {
	tokens := [][]byte{
		[]byte("1.25"),
		[]byte("1e22"),
		[]byte("1.234567890123456789e100"),
		[]byte("-2.2250738585072014e-308"),
		[]byte("5e-324"),
		[]byte("0.0000000000000000000000000000001"),
		[]byte("1.00000000000000011102230246251565404236316680908203125"),
		[]byte("123456789012345678901234567890.5"),
	}
	for _, tok := range tokens {
		allocs := testing.AllocsPerRun(100, func() {
			_parseNumberSink, _parseNumberErrorSink = number.ParseNumberValue(tok, 0, len(tok))
		})
		if _parseNumberErrorSink != nil {
			t.Fatalf("ParseNumberValue(%q) error = %v", tok, _parseNumberErrorSink)
		}
		if allocs != 0 {
			t.Fatalf("number.ParseNumberValue(%q) allocated %v times, want 0", tok, allocs)
		}
	}
}

func FuzzParseFloatToken(f *testing.F) {
	seeds := []string{
		"0", "1.25", "-0.0", "1e23", "1e309", "1e-400", "5e-324",
		"0.00000000000000000001", "123456789012345678901234567890.5",
		"1.7976931348623157e308", "2.2250738585072014e-308",
		"-0e100000", "1e999999999999999999999999",
	}
	for _, s := range seeds {
		f.Add(s)
	}
	f.Fuzz(func(t *testing.T, s string) {
		b := []byte(s)
		end, err := number.ScanNumber(b, 0, len(b))
		if err != nil || end != len(b) {
			return
		}
		isFloat := false
		for _, c := range b {
			if c == '.' || c == 'e' || c == 'E' {
				isFloat = true
				break
			}
		}
		if !isFloat {
			return
		}
		got, perr := number.ParseNumberValue(b, 0, len(b))
		want, serr := strconv.ParseFloat(s, 64)
		if serr != nil && math.IsInf(want, 0) {
			if perr == nil || sj.CodeOf(perr) != sj.CodeNumber {
				t.Fatalf("token %q: want sj.CodeNumber overflow, got %+v, %v", s, got, perr)
			}
			return
		}
		if perr != nil {
			t.Fatalf(
				"token %q: ParseFloat=%v,%v, number.ParseNumberValue error %v",
				s,
				want,
				serr,
				perr,
			)
		}
		if got.Kind != number.NumFloat64 {
			t.Fatalf("token %q: kind=%v, want number.NumFloat64", s, got.Kind)
		}
		if math.Float64bits(got.F64) != math.Float64bits(want) {
			t.Fatalf("token %q: got %v (%#016x), want %v (%#016x)",
				s, got.F64, math.Float64bits(got.F64), want, math.Float64bits(want))
		}
	})
}
