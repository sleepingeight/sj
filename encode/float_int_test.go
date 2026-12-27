package encode

import (
	stdjson "encoding/json"
	"testing"
	"unsafe"
)

// TestFloat64IntegerFastPathMatchesEncodingJSON checks the integer-valued
// float64 fast path in appendFloat64At against encoding/json across the whole
// range. The cases include the boundaries.
func TestFloat64IntegerFastPathMatchesEncodingJSON(t *testing.T) {
	values := []float64{
		1e8, 1.00000001e8, 99999999, 123456789, 123456780, 1e9, 1.5e9, 1e10,
		1.23456789e10, 1e14, 1.0000000001e14, 9007199254740991,
		9007199254740990, 2.5e8, 4.5e9, 123450000, 1.2e8, 1.02e8, 100000001,
		1e13, -1e8, -123456789, -1e14,
	}
	for i := uint64(1); i < 20000; i++ {
		v := float64(100000000 + i*7919)
		if v >= 9007199254740992 {
			break
		}
		values = append(values, v, -v)
	}

	var buf [64]byte
	for _, v := range values {
		n := appendFloat64At(unsafe.Pointer(&buf[0]), 0, v)
		got := string(buf[:n])
		wantBytes, err := stdjson.Marshal(v)
		if err != nil {
			t.Fatalf("encoding/json.Marshal(%v): %v", v, err)
		}
		want := string(wantBytes)
		if got != want {
			t.Fatalf("appendFloat64At(%v) = %q, want %q", v, got, want)
		}
	}
}
