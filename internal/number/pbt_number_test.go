package number_test

import (
	"flag"
	"math"
	"strconv"
	"strings"
	"testing"

	"github.com/sleepingeight/sj"

	"pgregory.net/rapid"

	"github.com/sleepingeight/sj/internal/number"
)

func pbtFloat64Gen() *rapid.Generator[float64] {
	return rapid.OneOf(
		rapid.Map(rapid.Uint64(), math.Float64frombits),
		rapid.Float64(),
		rapid.Float64Range(-1e6, 1e6),
		rapid.SampledFrom([]float64{
			math.NaN(), math.Inf(1), math.Inf(-1),
			math.Copysign(0, -1), 0, math.SmallestNonzeroFloat64,
			-math.SmallestNonzeroFloat64, math.MaxFloat64, -math.MaxFloat64,
			1, -1, 0.1, 1e21, 1e-7, 123456789, 1.5, 100, 1e6, 1e-6,
		}),
	)
}

func pbtFloat32Gen() *rapid.Generator[float32] {
	return rapid.OneOf(
		rapid.Map(rapid.Uint32(), math.Float32frombits),
		rapid.Float32(),
		rapid.SampledFrom([]float32{
			float32(math.NaN()), float32(math.Inf(1)), float32(math.Inf(-1)),
			float32(math.Copysign(0, -1)), 0, math.SmallestNonzeroFloat32,
			-math.SmallestNonzeroFloat32, math.MaxFloat32, -math.MaxFloat32,
			1, -1, 0.1, 1e21, 1e-7, 123456, 1.5, 100, 1e6, 1e-6,
		}),
	)
}

func TestPBTAppendFloat64MatchesEncodingJSON(t *testing.T) {
	rapid.Check(t, func(t *rapid.T) {
		f := pbtFloat64Gen().Draw(t, "f")
		prefix := rapid.SliceOfN(rapid.Byte(), 0, 4).Draw(t, "prefix")
		dst := append([]byte(nil), prefix...)

		got := number.AppendFloat64Decimal(dst, f)
		if string(got[:len(prefix)]) != string(prefix) {
			t.Fatalf("AppendFloat64Decimal(%v) clobbered prefix: %q", f, got)
		}
		want := string(encodingJSONFloat(f, false))
		if string(got[len(prefix):]) != want {
			t.Fatalf("AppendFloat64Decimal(%v) = %q, want %q",
				f, got[len(prefix):], want)
		}
	})
}

func TestPBTAppendFloat32MatchesEncodingJSON(t *testing.T) {
	rapid.Check(t, func(t *rapid.T) {
		f := pbtFloat32Gen().Draw(t, "f")
		prefix := rapid.SliceOfN(rapid.Byte(), 0, 4).Draw(t, "prefix")
		dst := append([]byte(nil), prefix...)

		got := number.AppendFloat32Decimal(dst, f)
		if string(got[:len(prefix)]) != string(prefix) {
			t.Fatalf("AppendFloat32Decimal(%v) clobbered prefix: %q", f, got)
		}
		want := string(encodingJSONFloat(float64(f), true))
		if string(got[len(prefix):]) != want {
			t.Fatalf("AppendFloat32Decimal(%v) = %q, want %q",
				f, got[len(prefix):], want)
		}
	})
}

func TestPBTAppendIntegersMatchStrconv(t *testing.T) {
	rapid.Check(t, func(t *rapid.T) {
		v := int64(rapid.Uint64().Draw(t, "i"))
		switch rapid.IntRange(0, 3).Draw(t, "special") {
		case 0:
			v = math.MinInt64
		case 1:
			v = math.MaxInt64
		case 2:
			v = 0
		}
		prefix := rapid.SliceOfN(rapid.Byte(), 0, 3).Draw(t, "prefix")
		dst := append([]byte(nil), prefix...)
		got := number.AppendIntDecimal(dst, v)
		want := append(append([]byte(nil), prefix...), strconv.FormatInt(v, 10)...)
		if string(got) != string(want) {
			t.Fatalf("AppendIntDecimal(%d) = %q, want %q", v, got, want)
		}

		u := rapid.Uint64().Draw(t, "u")
		if rapid.Bool().Draw(t, "specialU") {
			if rapid.Bool().Draw(t, "maxU") {
				u = math.MaxUint64
			} else {
				u = 0
			}
		}
		got = number.AppendUintDecimal(dst, u)
		want = append(append([]byte(nil), prefix...), strconv.FormatUint(u, 10)...)
		if string(got) != string(want) {
			t.Fatalf("AppendUintDecimal(%d) = %q, want %q", u, got, want)
		}
	})
}

func TestPBTParseNumberValueIntegers(t *testing.T) {
	rapid.Check(t, func(t *rapid.T) {
		v := rapid.Int64().Draw(t, "i")
		if rapid.Bool().Draw(t, "special") {
			if rapid.Bool().Draw(t, "min") {
				v = math.MinInt64
			} else {
				v = math.MaxInt64
			}
		}
		token := strconv.FormatInt(v, 10)
		n, err := number.ParseNumberValue([]byte(token), 0, len(token))
		if err != nil {
			t.Fatalf("ParseNumberValue(%q): %v", token, err)
		}
		got, err := n.Int64()
		if err != nil || got != v {
			t.Fatalf("ParseNumberValue(%q).Int64() = %d, %v; want %d", token, got, err, v)
		}

		utok := strconv.FormatUint(rapid.Uint64().Draw(t, "u"), 10)
		n, err = number.ParseNumberValue([]byte(utok), 0, len(utok))
		if err != nil {
			t.Fatalf("ParseNumberValue(%q): %v", utok, err)
		}
		uwant, perr := strconv.ParseUint(utok, 10, 64)
		if perr != nil {
			t.Fatalf("unexpected token %q: %v", utok, perr)
		}
		ugot, err := n.Uint64()
		if err != nil || ugot != uwant {
			t.Fatalf("ParseNumberValue(%q).Uint64() = %d, %v; want %d", utok, ugot, err, uwant)
		}
	})
}

func TestPBTParseNumberValueOverflowIntegers(t *testing.T) {
	rapid.Check(t, func(t *rapid.T) {
		// Any integer strictly outside the int64 or uint64 range must report
		// CodeNumberOverflow at the token start.
		digits := rapid.IntRange(20, 40).Draw(t, "digits")
		token := make([]byte, digits+1)
		neg := rapid.Bool().Draw(t, "neg")
		token[0] = '1' + byte(rapid.IntRange(0, 8).Draw(t, "first"))
		if neg {
			token[0] = '-'
			token[1] = '1' + byte(rapid.IntRange(0, 8).Draw(t, "first"))
		}
		start := 0
		if neg {
			start = 1
		}
		for i := start + 1; i < len(token); i++ {
			token[i] = '0' + byte(rapid.IntRange(0, 9).Draw(t, "d"))
		}
		if neg && len(token[1:]) <= 19 {
			return
		}
		_, err := number.ParseNumberValue(token, 0, len(token))
		if sj.CodeOf(err) != sj.CodeNumberOverflow {
			t.Fatalf("ParseNumberValue(%q) error = %v, want CodeNumberOverflow", token, err)
		}
	})
}

func pbtFloatToken(t *rapid.T) string {
	t.Helper()
	var sb strings.Builder
	if rapid.Bool().Draw(t, "neg") {
		sb.WriteByte('-')
	}
	intDigits := rapid.IntRange(1, 20).Draw(t, "intDigits")
	if rapid.Bool().Draw(t, "zeroInt") {
		sb.WriteByte('0')
	} else {
		sb.WriteByte('1' + byte(rapid.IntRange(0, 8).Draw(t, "firstInt")))
		for i := 1; i < intDigits; i++ {
			sb.WriteByte('0' + byte(rapid.IntRange(0, 9).Draw(t, "intD")))
		}
	}
	if rapid.Bool().Draw(t, "frac") {
		sb.WriteByte('.')
		fracDigits := rapid.IntRange(1, 20).Draw(t, "fracDigits")
		for range fracDigits {
			sb.WriteByte('0' + byte(rapid.IntRange(0, 9).Draw(t, "fracD")))
		}
	}
	if rapid.Bool().Draw(t, "exp") || intDigits <= 1 && !strings.Contains(sb.String(), ".") {
		sb.WriteByte('e')
		e := rapid.IntRange(-400, 400).Draw(t, "expVal")
		if e >= 0 && rapid.Bool().Draw(t, "plus") {
			sb.WriteByte('+')
		}
		sb.WriteString(strconv.Itoa(e))
	}
	return sb.String()
}

func TestPBTParseNumberValueFloatsMatchStrconv(t *testing.T) {
	rapid.Check(t, func(t *rapid.T) {
		token := pbtFloatToken(t)
		// A token with no fraction or exponent is an integer token. That case has
		// its own property above, so force a float marker.
		if !strings.ContainsAny(token, ".eE") {
			token += ".0"
		}
		want, perr := strconv.ParseFloat(token, 64)
		n, err := number.ParseNumberValue([]byte(token), 0, len(token))
		if perr != nil && math.IsInf(want, 0) {
			if sj.CodeOf(err) != sj.CodeNumber {
				t.Fatalf("ParseNumberValue(%q) error = %v, want CodeNumber", token, err)
			}
			return
		}
		if err != nil {
			t.Fatalf("ParseNumberValue(%q) error = %v", token, err)
		}
		if n.Kind != number.NumFloat64 {
			t.Fatalf("ParseNumberValue(%q) kind = %v, want float64", token, n.Kind)
		}
		if math.Float64bits(n.F64) != math.Float64bits(want) {
			t.Fatalf("ParseNumberValue(%q) = %v (%x), want %v (%x)",
				token, n.F64, math.Float64bits(n.F64), want, math.Float64bits(want))
		}
	})
}

func TestPBTParseNumberValueFormattedFloatsRoundTrip(t *testing.T) {
	rapid.Check(t, func(t *rapid.T) {
		f := pbtFloat64Gen().Draw(t, "f")
		if math.IsNaN(f) || math.IsInf(f, 0) {
			return
		}
		token := strconv.FormatFloat(f, 'g', -1, 64)
		// Make sure the token is a JSON number with a float marker when it can
		// read as an integer. For example, -0 needs a marker, and 1e+21 is
		// already fine.
		if !strings.ContainsAny(token, ".eE") {
			token += ".0"
		}
		n, err := number.ParseNumberValue([]byte(token), 0, len(token))
		if err != nil {
			t.Fatalf("ParseNumberValue(%q) error = %v", token, err)
		}
		if math.Float64bits(n.F64) != math.Float64bits(f) {
			t.Fatalf("ParseNumberValue(%q) = %v (%x), want %v (%x)",
				token, n.F64, math.Float64bits(n.F64), f, math.Float64bits(f))
		}
	})
}

func init() {
	// Pin rapid's default seed so plain go test runs are deterministic. An
	// explicit -rapid.seed or RAPID_SEED value takes precedence.
	if f := flag.Lookup("rapid.seed"); f != nil && f.Value.String() == "0" {
		_ = f.Value.Set("0x534a000000000005")
	}
}
