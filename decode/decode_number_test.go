package decode

import (
	"math"
	"math/rand/v2"
	"strconv"
	"testing"
)

func TestParseFloat64EndFastMatchesStrconv(t *testing.T) {
	rng := rand.New(rand.NewPCG(1, 2))
	tokens := []string{
		"0", "-0", "0.0", "0.0000000000000000001",
		"1234567890123456789", "-9223372036854775807",
		"65.61361699999998", "-141.00012345678901",
		"9999999999999999999", "0.1234567890123456789",
	}
	for range 20000 {
		neg := rng.IntN(2) == 0
		intDigits := 1 + rng.IntN(4)
		fracDigits := 1 + rng.IntN(18)
		b := make([]byte, 0, 24)
		if neg {
			b = append(b, '-')
		}
		if intDigits == 1 {
			b = append(b, byte('1'+rng.IntN(9)))
		} else {
			b = append(b, byte('1'+rng.IntN(9)))
			for range intDigits - 1 {
				b = append(b, byte('0'+rng.IntN(10)))
			}
		}
		b = append(b, '.')
		for range fracDigits {
			b = append(b, byte('0'+rng.IntN(10)))
		}
		if intDigits+fracDigits <= 19 {
			tokens = append(tokens, string(b))
		}
	}
	for _, tok := range tokens {
		b := append([]byte(tok), ',')
		got, end, ok := parseFloat64EndFast(b, 0, len(b))
		if !ok {
			t.Fatalf("%q: parse failed", tok)
		}
		if end != len(tok) {
			t.Fatalf("%q: end=%d want=%d", tok, end, len(tok))
		}
		want, err := strconv.ParseFloat(tok, 64)
		if err != nil {
			t.Fatalf("%q: strconv: %v", tok, err)
		}
		if math.Float64bits(got) != math.Float64bits(want) && !(got == 0 && want == 0) {
			t.Fatalf("%q: got %v (%#x) want %v (%#x)",
				tok, got, math.Float64bits(got), want, math.Float64bits(want))
		}
	}
}

func TestParseFloat64EndFastLongTokens(t *testing.T) {
	rng := rand.New(rand.NewPCG(3, 4))
	rands := func(n int) string {
		b := make([]byte, n)
		for i := range b {
			b[i] = byte('0' + rng.IntN(10))
		}
		return string(b)
	}
	check := func(tok string) {
		t.Helper()
		b := append([]byte(tok), ' ')
		got, end, ok := parseFloat64EndFast(b, 0, len(b))
		if !ok {
			return
		}
		if end != len(tok) {
			t.Fatalf("%q: end=%d want=%d", tok, end, len(tok))
		}
		want, err := strconv.ParseFloat(tok, 64)
		if err != nil {
			t.Fatalf("%q: strconv: %v", tok, err)
		}
		if math.Float64bits(got) != math.Float64bits(want) && !(got == 0 && want == 0) {
			t.Fatalf("%q: got %v (%#x) want %v (%#x)",
				tok, got, math.Float64bits(got), want, math.Float64bits(want))
		}
	}
	check("0.000000000000000000000000000000000000001")
	check("1.000000000000000000000000000000000000001")
	check("0.123456789012345678901234567890123456789")
	check("1234567890123456789")
	check("9999999999999999999")
	for range 20000 {
		neg := ""
		if rng.IntN(2) == 0 {
			neg = "-"
		}
		intLen := 1 + rng.IntN(19)
		intPart := string(byte('1'+rng.IntN(9))) + rands(intLen-1)
		if rng.IntN(4) == 0 {
			intPart = "0"
		}
		fracLen := 1 + rng.IntN(45)
		tok := neg + intPart + "." + rands(fracLen)
		if rng.IntN(5) == 0 {
			tok = neg + intPart
		}
		check(tok)
	}
}

func TestParseFloatFastMatchesStrconv(t *testing.T) {
	padded := func(tok string) []byte {
		b := make([]byte, len(tok)+64)
		copy(b, tok)
		return b
	}
	tokens := []string{
		"1.5", "-1.5", "0.1", "-0.0", "0.00001", "1.0", "12.34", "123.456",
		"83.11331199999995", "-141.00012345678901", "999.99999999999999",
		"1.0000000000000001", "123.456789012345678", "0.1234567890123456",
		"999.9999999999999999", "0.9999999999999999",
	}
	for _, tok := range tokens {
		res := padded(tok)
		got, end, ok := parseFloatFast(res, 0, len(tok))
		if !ok {
			t.Fatalf("%q: parse rejected", tok)
		}
		if end != len(tok) {
			t.Fatalf("%q: end=%d want=%d", tok, end, len(tok))
		}
		want, err := strconv.ParseFloat(tok, 64)
		if err != nil {
			t.Fatalf("%q: strconv: %v", tok, err)
		}
		if math.Float64bits(got) != math.Float64bits(want) {
			t.Fatalf("%q: got %v (%#x) want %v (%#x)", tok, got, math.Float64bits(got),
				want, math.Float64bits(want))
		}
	}
	// The cascade is wider than the compact decimal shape. A token that the
	// cascade accepts must match strconv over the span that it consumed.
	// Malformed JSON numbers, such as leading zeros or a missing fraction digit,
	// must fail before the end of the token.
	badTokens := []string{"01.5", ".5", "1.", "1e5", "1.5e2", "1.5x", "-01.2", "1.5:2"}
	for _, tok := range badTokens {
		res := padded(tok)
		if got, end, ok := parseFloatFast(res, 0, len(tok)); ok && end == len(tok) {
			t.Fatalf("%q: accepted as %v", tok, got)
		}
	}
	// A terminating delimiter lets the token end before n.
	delim := padded("1.5,")
	if got, end, ok := parseFloatFast(delim, 0, len(delim)-64); !ok || end != 3 || got != 1.5 {
		t.Fatalf("1.5, got (%v, %d, %v)", got, end, ok)
	}
	// Unpadded slices can fall back, but they never read past len or mismatch
	// over the span that they consumed.
	for _, tok := range badTokens {
		got, end, ok := parseFloatFast([]byte(tok), 0, len(tok))
		if !ok {
			continue
		}
		if end <= 0 || end > len(tok) {
			t.Fatalf("unpadded %q: end=%d out of range", tok, end)
		}
		want, err := strconv.ParseFloat(tok[:end], 64)
		if err != nil || math.Float64bits(got) != math.Float64bits(want) {
			t.Fatalf("unpadded %q: got (%v, %d) want %v (%v)", tok, got, end, want, err)
		}
	}
	rng := rand.New(rand.NewPCG(5, 6))
	for range 50000 {
		ni := 1 + rng.IntN(3)
		nf := 1 + rng.IntN(16)
		b := make([]byte, 0, 24)
		if rng.IntN(2) == 0 {
			b = append(b, '-')
		}
		if rng.IntN(8) == 0 {
			b = append(b, '0')
		} else {
			b = append(b, byte('1'+rng.IntN(9)))
			for range ni - 1 {
				b = append(b, byte('0'+rng.IntN(10)))
			}
		}
		b = append(b, '.')
		for range nf {
			b = append(b, byte('0'+rng.IntN(10)))
		}
		tok := string(b)
		tb := padded(tok)
		got, end, ok := parseFloatFast(tb, 0, len(tok))
		if !ok {
			t.Fatalf("random %q rejected", tok)
		}
		want, err := strconv.ParseFloat(tok, 64)
		if err != nil {
			t.Fatalf("random %q strconv: %v", tok, err)
		}
		if end != len(tok) || math.Float64bits(got) != math.Float64bits(want) {
			t.Fatalf("random %q: got (%v, %d) want %v", tok, got, end, want)
		}
	}
}
