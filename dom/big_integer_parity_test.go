package dom_test

import (
	"bytes"
	"errors"
	"testing"

	"github.com/sleepingeight/sj"
	"github.com/sleepingeight/sj/dom"
)

// This file mirrors tests/dom/big_integer_tests.cpp case by case.

func requireCode(t *testing.T, err error, want sj.Code) {
	t.Helper()
	if err == nil {
		t.Fatalf("expected error code %v, got nil", want)
	}
	got, ok := errors.AsType[*sj.Error](err)
	if !ok || got.Code != want {
		t.Fatalf("error = %v, want code %v", err, want)
	}
}

func TestDOMBigIntegerParity(t *testing.T) {
	t.Run("option_off_by_default", func(t *testing.T) {
		var p dom.Parser
		if p.NumberAsString {
			t.Fatal("NumberAsString is on by default")
		}
	})

	t.Run("default_returns_bigint_error", func(t *testing.T) {
		var p dom.Parser
		_, err := p.Parse([]byte(`{"val":123456789012345678901}`))
		requireCode(t, err, sj.CodeBigint)
	})

	t.Run("default_returns_bigint_error_20_digits", func(t *testing.T) {
		var p dom.Parser
		_, err := p.Parse([]byte(`{"val":18446744073709551616}`))
		requireCode(t, err, sj.CodeBigint)
	})

	t.Run("opt_in_parses_big_integer", func(t *testing.T) {
		var p dom.Parser
		p.NumberAsString = true
		doc, err := p.Parse([]byte(`{"val":123456789012345678901}`))
		if err != nil {
			t.Fatal(err)
		}
		val, err := doc.Get("val")
		if err != nil {
			t.Fatal(err)
		}
		if val.Type() != dom.TypeBigInt || !val.IsBigInt() {
			t.Fatalf("type = %v, IsBigInt = %v", val.Type(), val.IsBigInt())
		}
		digits, err := val.BigInt()
		if err != nil || digits != "123456789012345678901" {
			t.Fatalf("BigInt = %q, %v", digits, err)
		}
	})

	t.Run("negative_big_integer", func(t *testing.T) {
		var p dom.Parser
		p.NumberAsString = true
		doc, err := p.Parse([]byte(`{"val":-12345678901234567890}`))
		if err != nil {
			t.Fatal(err)
		}
		val, err := doc.Get("val")
		if err != nil {
			t.Fatal(err)
		}
		if val.Type() != dom.TypeBigInt {
			t.Fatalf("type = %v, want bigint", val.Type())
		}
		if digits, err := val.BigInt(); err != nil || digits != "-12345678901234567890" {
			t.Fatalf("BigInt = %q, %v", digits, err)
		}
	})

	t.Run("positive_20_digit_overflow", func(t *testing.T) {
		var p dom.Parser
		p.NumberAsString = true
		// Every 20 digit integer in [2^64, 10^20) is too large for uint64.
		for _, digits := range []string{"18446744073709551616", "99999999999999999999"} {
			doc, err := p.Parse([]byte(`{"val":` + digits + `}`))
			if err != nil {
				t.Fatalf("%s: %v", digits, err)
			}
			val, err := doc.Get("val")
			if err != nil {
				t.Fatalf("%s: %v", digits, err)
			}
			if val.Type() != dom.TypeBigInt {
				t.Fatalf("%s: type = %v, want bigint", digits, val.Type())
			}
			if got, err := val.BigInt(); err != nil || got != digits {
				t.Fatalf("BigInt = %q, %v; want %q", got, err, digits)
			}
		}
	})

	t.Run("big_integer_in_array", func(t *testing.T) {
		var p dom.Parser
		p.NumberAsString = true
		doc, err := p.Parse([]byte(`[1, 123456789012345678901, 3]`))
		if err != nil {
			t.Fatal(err)
		}
		arr, err := doc.Array()
		if err != nil {
			t.Fatal(err)
		}
		if arr.Len() != 3 {
			t.Fatalf("array length = %d, want 3", arr.Len())
		}
	})

	t.Run("serialization_preserves_digits", func(t *testing.T) {
		var p dom.Parser
		p.NumberAsString = true
		doc, err := p.Parse([]byte(`{"val":123456789012345678901}`))
		if err != nil {
			t.Fatal(err)
		}
		out, err := doc.MarshalJSON()
		if err != nil {
			t.Fatal(err)
		}
		if !bytes.Contains(out, []byte("123456789012345678901")) {
			t.Fatalf("output %q lost the digits", out)
		}
		// It is a number, not a string.
		if bytes.Contains(out, []byte(`"123456789012345678901"`)) {
			t.Fatalf("output %q quoted the number", out)
		}
	})

	t.Run("normal_numbers_unaffected", func(t *testing.T) {
		var p dom.Parser
		p.NumberAsString = true
		doc, err := p.Parse([]byte(`{"a":42,"b":-1,"c":3.14,"d":18446744073709551615}`))
		if err != nil {
			t.Fatal(err)
		}
		a, err := doc.Get("a")
		if err != nil {
			t.Fatal(err)
		}
		if got, err := a.Int64(); err != nil || got != 42 {
			t.Fatalf("a = %d, %v", got, err)
		}
		d, err := doc.Get("d")
		if err != nil {
			t.Fatal(err)
		}
		if got, err := d.Uint64(); err != nil || got != 18446744073709551615 {
			t.Fatalf("d = %d, %v", got, err)
		}
	})

	t.Run("type_checks", func(t *testing.T) {
		var p dom.Parser
		p.NumberAsString = true
		doc, err := p.Parse([]byte(`{"val":123456789012345678901}`))
		if err != nil {
			t.Fatal(err)
		}
		val, err := doc.Get("val")
		if err != nil {
			t.Fatal(err)
		}
		if !val.IsBigInt() {
			t.Fatal("IsBigInt = false")
		}
		if val.IsInt64() || val.IsUint64() || val.IsDouble() || val.IsString() ||
			val.IsBool() || val.IsNull() {
			t.Fatal("bigint matched another type predicate")
		}
		if _, err := val.Int64(); err == nil {
			t.Fatal("Int64 accepted a bigint")
		}
		if _, err := val.Uint64(); err == nil {
			t.Fatal("Uint64 accepted a bigint")
		}
		if _, err := val.Float64(); err == nil {
			t.Fatal("Float64 accepted a bigint")
		}
		if _, err := val.String(); err == nil {
			t.Fatal("String accepted a bigint")
		}
	})

	t.Run("element_type_output", func(t *testing.T) {
		if got := dom.TypeBigInt.String(); got != "bigint" {
			t.Fatalf("TypeBigInt.String() = %q, want bigint", got)
		}
	})

	t.Run("rejects_trailing_garbage", func(t *testing.T) {
		var p dom.Parser
		p.NumberAsString = true
		// A big integer followed by a non-structural, non-whitespace byte is a
		// malformed token, just like a number that fits in 64 bits.
		_, err := p.Parse([]byte(`{"val":123456789012345678901x}`))
		requireCode(t, err, sj.CodeNumber)
		_, err = p.Parse([]byte(`{"val":-123456789012345678901x}`))
		requireCode(t, err, sj.CodeNumber)
		_, err = p.Parse([]byte(`123456789012345678901x`))
		requireCode(t, err, sj.CodeNumber)
		// A structural terminator is fine.
		if _, err := p.Parse([]byte(`{"val":123456789012345678901}`)); err != nil {
			t.Fatal(err)
		}
	})
}
