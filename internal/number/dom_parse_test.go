package number_test

import (
	"math"
	"math/rand"
	"strings"
	"testing"

	"github.com/sleepingeight/sj"
	"github.com/sleepingeight/sj/internal/number"
)

// referenceDOMNumberSequence uses the separate token scan, grammar scan, and
// value parse sequence as a reference for ParseDOMNumber.
func referenceDOMNumberSequence(b []byte, i int, n int) (int, number.Number, error) {
	end, num, isFloat, err := number.ScanIntegerToken(b, i, n)
	if isFloat {
		end, err = number.ScanNumber(b, i, n)
		if err == nil {
			num, err = number.ParseNumberValue(b, i, end)
		}
		if err != nil {
			return end, number.Number{}, err
		}
	}
	return end, num, err
}

func sameNumber(a, b number.Number) bool {
	if a.Kind != b.Kind {
		return false
	}
	switch a.Kind {
	case number.NumInt64:
		return a.I64 == b.I64
	case number.NumUint64:
		return a.U64 == b.U64
	case number.NumFloat64:
		return math.Float64bits(a.F64) == math.Float64bits(b.F64)
	case number.NumBigInt:
		return true // these parsers report sj.CodeBigint instead of a value
	}
	return true
}

func compareDOMNumber(t *testing.T, tok string) {
	t.Helper()
	n := len(tok) + 1 // include the trailing space terminator
	buf := []byte(tok + " ")
	end1, num1, err1 := number.ParseDOMNumber(buf, 0, n)
	end2, num2, err2 := referenceDOMNumberSequence(buf, 0, n)
	if end1 != end2 || !sameNumber(num1, num2) {
		t.Fatalf("token %q: ParseDOMNumber end=%d num=%+v err=%v, reference end=%d num=%+v err=%v",
			tok, end1, num1, err1, end2, num2, err2)
	}
	c1, c2 := sj.CodeOf(err1), sj.CodeOf(err2)
	if c1 != c2 {
		t.Fatalf("token %q: ParseDOMNumber code=%v (%v), reference code=%v (%v)",
			tok, c1, err1, c2, err2)
	}
	if err1 != nil && err1.Error() != err2.Error() {
		t.Fatalf("token %q: ParseDOMNumber err=%q, reference err=%q", tok, err1, err2)
	}
}

func TestParseDOMNumberBoundaries(t *testing.T) {
	const (
		maxInt64  = "9223372036854775807"
		minInt64  = "-9223372036854775808"
		maxUint64 = "18446744073709551615"
	)
	tests := []struct {
		name     string
		token    string
		wantKind number.NumKind
		wantI64  int64
		wantU64  uint64
		wantF64  float64
		wantCode sj.Code
	}{
		{name: "zero", token: "0", wantKind: number.NumInt64},
		{name: "negative zero", token: "-0", wantKind: number.NumInt64},
		{name: "max int64", token: maxInt64, wantKind: number.NumInt64, wantI64: math.MaxInt64},
		{name: "min int64", token: minInt64, wantKind: number.NumInt64, wantI64: math.MinInt64},
		{
			name:     "max int64 plus one",
			token:    "9223372036854775808",
			wantKind: number.NumUint64,
			wantU64:  uint64(math.MaxInt64) + 1,
		},
		{name: "max uint64", token: maxUint64, wantKind: number.NumUint64, wantU64: math.MaxUint64},
		{
			name:     "max uint64 plus one",
			token:    "18446744073709551616",
			wantCode: sj.CodeBigint,
		},
		{
			name:     "below min int64",
			token:    "-9223372036854775809",
			wantCode: sj.CodeBigint,
		},
		{name: "float one point zero", token: "1.0", wantKind: number.NumFloat64, wantF64: 1},
		{name: "float one exponent zero", token: "1e0", wantKind: number.NumFloat64, wantF64: 1},
		{name: "float fraction", token: "1.5", wantKind: number.NumFloat64, wantF64: 1.5},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			b := []byte(tt.token + " ")
			end, num, err := number.ParseDOMNumber(b, 0, len(b))
			if end != len(tt.token) {
				t.Fatalf("ParseDOMNumber(%q) end = %d, want %d",
					tt.token, end, len(tt.token))
			}
			if tt.wantCode != sj.CodeOK {
				if sj.CodeOf(err) != tt.wantCode {
					t.Fatalf("ParseDOMNumber(%q) error = %v, want %v",
						tt.token, err, tt.wantCode)
				}
				return
			}
			if err != nil {
				t.Fatalf("ParseDOMNumber(%q) error = %v", tt.token, err)
			}
			if num.Kind != tt.wantKind {
				t.Fatalf("ParseDOMNumber(%q) kind = %v, want %v",
					tt.token, num.Kind, tt.wantKind)
			}
			switch tt.wantKind {
			case number.NumInt64:
				if num.I64 != tt.wantI64 {
					t.Fatalf("ParseDOMNumber(%q) I64 = %d, want %d",
						tt.token, num.I64, tt.wantI64)
				}
			case number.NumUint64:
				if num.U64 != tt.wantU64 {
					t.Fatalf("ParseDOMNumber(%q) U64 = %d, want %d",
						tt.token, num.U64, tt.wantU64)
				}
			case number.NumFloat64:
				if math.Float64bits(num.F64) != math.Float64bits(tt.wantF64) {
					t.Fatalf("ParseDOMNumber(%q) F64 = %v, want %v",
						tt.token, num.F64, tt.wantF64)
				}
			}
		})
	}
}

func TestParseDOMNumberDifferentialCurated(t *testing.T) {
	toks := []string{
		"0", "-0", "1", "-1", "123456789", "-9223372036854775808",
		"9223372036854775807", "9223372036854775808", "18446744073709551615",
		"18446744073709551616", "-9223372036854775809", "99999999999999999999999999",
		"01", "00", "0123", "-01", "1a", "1.2.3", "1.", ".5", "1e", "1e+", "1e-",
		"1e5", "1E5", "1e+5", "1e-5", "1.5e10", "0.5", "0.0000123", "-0.0",
		"1.7976931348623157e308", "1e999", "1e-999", "5e-324", "2.2250738585072011e-308",
		"2.2250738585072014e-308", "0.1", "3.141592653589793238462643383279",
		"123456789012345678901234567890.5", "0.00000000000000000001",
		"10000000000000000000000000000000000000000000001",
		"43.6510700", "43.123456789012345", "-73.987654321098765",
		"1.0000000000000002", "9007199254740993", "9007199254740992.5",
		"1e10000", "1e-10000", "1e2147483647", "0e99999", "0.0e-99999",
		"-", "+1", "1..2", "1ee5", "1e5e5", " 1", "1 ", "1,000",
		strings.Repeat("9", 100), "0." + strings.Repeat("0", 50) + "1",
		"1" + strings.Repeat("0", 100), "0." + strings.Repeat("9", 100),
		"123456789.123456789012345678901234567890",
	}
	for _, tok := range toks {
		compareDOMNumber(t, tok)
	}
}

func TestParseDOMNumberDifferentialRandom(t *testing.T) {
	rng := rand.New(rand.NewSource(0xC0FFEE))
	alphabet := []byte("0123456789-.eE+abcx")
	for range 200000 {
		n := 1 + rng.Intn(28)
		var sb strings.Builder
		if rng.Intn(2) == 0 {
			sb.WriteByte('-')
		}
		for range n {
			sb.WriteByte(alphabet[rng.Intn(len(alphabet))])
		}
		compareDOMNumber(t, sb.String())
	}
	// Digit-heavy long tokens (truncation and chunk boundaries).
	for range 20000 {
		var sb strings.Builder
		if rng.Intn(2) == 0 {
			sb.WriteByte('-')
		}
		ndig := 15 + rng.Intn(30)
		for range ndig {
			sb.WriteByte(byte('0' + rng.Intn(10)))
		}
		if rng.Intn(2) == 0 {
			sb.WriteByte('.')
			for i := 0; i < rng.Intn(30); i++ {
				sb.WriteByte(byte('0' + rng.Intn(10)))
			}
		}
		if rng.Intn(3) == 0 {
			sb.WriteByte('e')
			if rng.Intn(2) == 0 {
				sb.WriteByte(byte("+-"[rng.Intn(2)]))
			}
			for i := 0; i < rng.Intn(4); i++ {
				sb.WriteByte(byte('0' + rng.Intn(10)))
			}
		}
		compareDOMNumber(t, sb.String())
	}
}
