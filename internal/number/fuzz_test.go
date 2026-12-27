package number_test

import (
	"errors"
	"math"
	"strconv"
	"strings"
	"testing"

	"github.com/sleepingeight/sj"
	"github.com/sleepingeight/sj/internal/number"
)

// isJSONNumber reports whether s matches the RFC 8259 number grammar.
func isJSONNumber(s string) bool {
	i := 0
	if i < len(s) && s[i] == '-' {
		i++
	}
	if i >= len(s) {
		return false
	}
	switch {
	case s[i] == '0':
		i++
	case s[i] >= '1' && s[i] <= '9':
		for i < len(s) && s[i] >= '0' && s[i] <= '9' {
			i++
		}
	default:
		return false
	}
	if i < len(s) && s[i] == '.' {
		i++
		if i >= len(s) || s[i] < '0' || s[i] > '9' {
			return false
		}
		for i < len(s) && s[i] >= '0' && s[i] <= '9' {
			i++
		}
	}
	if i < len(s) && (s[i] == 'e' || s[i] == 'E') {
		i++
		if i < len(s) && (s[i] == '+' || s[i] == '-') {
			i++
		}
		if i >= len(s) || s[i] < '0' || s[i] > '9' {
			return false
		}
		for i < len(s) && s[i] >= '0' && s[i] <= '9' {
			i++
		}
	}
	return i == len(s)
}

func FuzzParseNumberValue(f *testing.F) {
	for _, s := range []string{
		"0", "-0", "1", "-1", "123456789", "-9223372036854775808",
		"9223372036854775807", "9223372036854775808", "18446744073709551615",
		"18446744073709551616", "-9223372036854775809", "1.5e10", "0.5",
		"0.0000123", "-0.0", "1e999", "1e-999", "5e-324", "0.1",
		"2.2250738585072011e-308", "3.141592653589793238462643383279",
		"123456789012345678901234567890.5", "9007199254740993",
		"9007199254740992.5", "1.0000000000000002", "1e10000", "1e-10000",
		"0e99999", "0.00000000000000000001",
	} {
		f.Add(s)
	}
	f.Fuzz(func(t *testing.T, tok string) {
		if len(tok) > 512 || !isJSONNumber(tok) {
			t.Skip()
		}
		b := []byte(tok)
		got, err := number.ParseNumberValue(b, 0, len(b))
		isFloat := strings.ContainsAny(tok, ".eE")
		if isFloat {
			want, serr := strconv.ParseFloat(tok, 64)
			if serr != nil && math.IsInf(want, 0) {
				if err == nil {
					t.Fatalf("ParseNumberValue(%q) = %+v, want overflow error", tok, got)
				}
				if sj.CodeOf(err) != sj.CodeNumber {
					t.Fatalf("ParseNumberValue(%q): code = %v, want %v",
						tok, sj.CodeOf(err), sj.CodeNumber)
				}
				assertOffset(t, err, 0)
				return
			}
			if err != nil {
				t.Fatalf("ParseNumberValue(%q) error = %v, want %v", tok, err, want)
			}
			if got.Kind != number.NumFloat64 {
				t.Fatalf("ParseNumberValue(%q) kind = %v, want float64", tok, got.Kind)
			}
			if math.Float64bits(got.F64) != math.Float64bits(want) {
				t.Fatalf("ParseNumberValue(%q) = %v (%#x), want %v (%#x)",
					tok, got.F64, math.Float64bits(got.F64),
					want, math.Float64bits(want))
			}
			return
		}
		neg := strings.HasPrefix(tok, "-")
		if neg {
			want, serr := strconv.ParseInt(tok, 10, 64)
			if errors.Is(serr, strconv.ErrRange) {
				if err == nil || sj.CodeOf(err) != sj.CodeNumberOverflow {
					t.Fatalf("ParseNumberValue(%q) = %+v, %v, want bigint error",
						tok, got, err)
				}
				assertOffset(t, err, 0)
				return
			}
			if err != nil || got.Kind != number.NumInt64 || got.I64 != want {
				t.Fatalf("ParseNumberValue(%q) = %+v, %v, want int64 %d",
					tok, got, err, want)
			}
			return
		}
		want, serr := strconv.ParseUint(tok, 10, 64)
		if errors.Is(serr, strconv.ErrRange) {
			if err == nil || sj.CodeOf(err) != sj.CodeNumberOverflow {
				t.Fatalf("ParseNumberValue(%q) = %+v, %v, want bigint error",
					tok, got, err)
			}
			assertOffset(t, err, 0)
			return
		}
		if err != nil {
			t.Fatalf("ParseNumberValue(%q) error = %v, want %d", tok, err, want)
		}
		if want <= math.MaxInt64 {
			if got.Kind != number.NumInt64 || uint64(got.I64) != want {
				t.Fatalf("ParseNumberValue(%q) = %+v, want int64 %d", tok, got, want)
			}
		} else if got.Kind != number.NumUint64 || got.U64 != want {
			t.Fatalf("ParseNumberValue(%q) = %+v, want uint64 %d", tok, got, want)
		}
	})
}

func assertOffset(t *testing.T, err error, want int64) {
	t.Helper()
	e, ok := errors.AsType[*sj.Error](err)
	if !ok || e.Offset != want {
		t.Fatalf("error = %+v, want *sj.Error{Offset:%d}", err, want)
	}
}

func FuzzParseDOMAndFastNumbers(f *testing.F) {
	for _, s := range []string{
		"0", "-0", "1", "-42", "12345", "1.25", "-0.5", "1.5e+02",
		"9223372036854775807", "-9223372036854775808", "9223372036854775808",
		"18446744073709551615", "1e999", "1e-999", "0.0000123",
		"01", "1.", "1e", "-", ".5", "1..2", "1,000",
	} {
		f.Add(s, uint8(0))
	}
	f.Fuzz(func(t *testing.T, tok string, pad uint8) {
		if len(tok) > 512 {
			t.Skip()
		}
		// Prefix with 0..7 spaces to exercise non-zero start offsets.
		off := int(pad % 8)
		var sb strings.Builder
		sb.WriteString(strings.Repeat(" ", off))
		sb.WriteString(tok)
		b := []byte(sb.String())
		end := len(b)

		domEnd, domNum, domErr := number.ParseDOMNumber(b, off, end)
		if domErr != nil {
			if domEnd < off || domEnd > end {
				t.Fatalf("ParseDOMNumber(%q,%d) end=%d out of range [%d,%d]",
					tok, off, domEnd, off, end)
			}
			if sj.CodeOf(domErr) == sj.CodeOK {
				t.Fatalf("ParseDOMNumber(%q,%d) nonzero error with OK code: %v",
					tok, off, domErr)
			}
		} else if domEnd <= off || domEnd > end {
			t.Fatalf("ParseDOMNumber(%q,%d) end=%d out of range (%d,%d]",
				tok, off, domEnd, off, end)
		}

		if isJSONNumber(tok) {
			want, perr := number.ParseNumberValue(b, off, end)
			if perr != nil {
				if domErr == nil {
					t.Fatalf("ParseNumberValue(%q,%d) err=%v, ParseDOMNumber ok %+v",
						tok, off, perr, domNum)
				}
			} else {
				if domErr != nil {
					t.Fatalf("ParseDOMNumber(%q,%d) err=%v, ParseNumberValue %+v",
						tok, off, domErr, want)
				}
				if domEnd != end {
					t.Fatalf("ParseDOMNumber(%q,%d) end=%d, want %d",
						tok, off, domEnd, end)
				}
				if !sameNumber(domNum, want) {
					t.Fatalf("ParseDOMNumber(%q,%d) = %+v, want %+v",
						tok, off, domNum, want)
				}
				if fastNum, ok := number.ParseODNumberFast(b, off, end); ok {
					if !sameNumber(fastNum, want) {
						t.Fatalf("ParseODNumberFast(%q,%d) = %+v, want %+v",
							tok, off, fastNum, want)
					}
				}
			}
		} else {
			// The OD fast path must never accept a malformed token, and it must
			// not panic.
			_, _ = number.ParseODNumberFast(b, off, end)
		}
	})
}

func FuzzFormatNumbers(f *testing.F) {
	f.Add(uint64(0), int64(0), uint64(0), uint32(0))
	f.Add(uint64(math.MaxUint64), int64(math.MinInt64),
		math.Float64bits(0.1), math.Float32bits(0.1))
	f.Add(uint64(9999), int64(-9999),
		math.Float64bits(math.Copysign(0, -1)),
		math.Float32bits(float32(math.Copysign(0, -1))))
	f.Add(uint64(10000), int64(10000), math.Float64bits(1e-7), math.Float32bits(1e-7))
	f.Add(uint64(100000000), int64(-100000000), math.Float64bits(1e20), math.Float32bits(1e20))
	f.Fuzz(func(t *testing.T, u uint64, i int64, f64bits uint64, f32bits uint32) {
		if got, want := string(number.AppendUintDecimal(nil, u)),
			strconv.FormatUint(u, 10); got != want {
			t.Fatalf("AppendUintDecimal(%d) = %q, want %q", u, got, want)
		}
		if got, want := string(number.AppendIntDecimal([]byte("p"), i)),
			"p"+strconv.FormatInt(i, 10); got != want {
			t.Fatalf("AppendIntDecimal(%d) = %q, want %q", i, got, want)
		}
		f64 := math.Float64frombits(f64bits)
		want64 := string(encodingJSONFloat(f64, false))
		if got := string(number.AppendFloat64Decimal([]byte("x"), f64)); got != "x"+want64 {
			t.Fatalf("AppendFloat64Decimal(%#x) = %q, want %q",
				f64bits, got, "x"+want64)
		}
		f32 := math.Float32frombits(f32bits)
		want32 := string(encodingJSONFloat(float64(f32), true))
		if got := string(number.AppendFloat32Decimal([]byte("x"), f32)); got != "x"+want32 {
			t.Fatalf("AppendFloat32Decimal(%#x) = %q, want %q",
				f32bits, got, "x"+want32)
		}
	})
}
