package number_test

import (
	stdjson "encoding/json"
	"fmt"
	"math"
	"math/rand"
	"strconv"
	"testing"
	"unsafe"

	"github.com/sleepingeight/sj/internal/number"
)

// encodingJSONFloat appends the bytes encoding/json writes for f.
func encodingJSONFloat(f float64, is32 bool) []byte {
	if math.IsNaN(f) || math.IsInf(f, 0) {
		return []byte("null")
	}
	var v any = f
	if is32 {
		v = float32(f)
	}
	b, err := stdjson.Marshal(v)
	if err != nil {
		panic(err)
	}
	return b
}

func TestAppendFloatDecimalMatchesEncodingJSON(t *testing.T) {
	vals := []float64{
		0, math.Copysign(0, -1), 1, -1, 0.1, 0.01, 123.45, 999.99, 1e6, 1e20,
		1e-7, 1.5e-10, math.SmallestNonzeroFloat64, -math.SmallestNonzeroFloat64,
		math.MaxFloat64, math.Float64frombits(1), math.Float64frombits(2),
		math.Float64frombits(0x000fffffffffffff), 1e15, 1e16, 1e21, 1e-4, 1e-5,
		1000000.0, math.Copysign(0, -1), math.NaN(), math.Inf(1), math.Inf(-1),
	}
	r := rand.New(rand.NewSource(123))
	for range 20000 {
		f := math.Float64frombits(r.Uint64())
		if !math.IsNaN(f) && !math.IsInf(f, 0) {
			vals = append(vals, f)
		}
	}
	for range 2000 {
		vals = append(vals, math.Float64frombits(r.Uint64()&0x000fffffffffffff))
	}
	for n := range 1000 {
		vals = append(vals, float64(n)/100.0, float64(n)/10.0, float64(n)/1000.0)
	}
	for _, f := range vals {
		want := string(encodingJSONFloat(f, false))
		for _, prefix := range []string{"", "pre"} {
			got := string(number.AppendFloat64Decimal([]byte(prefix), f))
			if got != prefix+want {
				t.Fatalf("f64 %x (%v): got %q want %q", math.Float64bits(f), f, got, prefix+want)
			}
		}
		got := string(number.AppendFloat64Decimal(nil, f))
		if got != want {
			t.Fatalf("f64 %x (%v): got %q want %q", math.Float64bits(f), f, got, want)
		}
	}
}

func TestAppendFloat32DecimalMatchesEncodingJSON(t *testing.T) {
	r := rand.New(rand.NewSource(7))
	vals := []float32{0, float32(math.Copysign(0, -1)), 1, -1, 0.1, 999.99,
		math.MaxFloat32, math.SmallestNonzeroFloat32, 0.0001, 0.000999,
		float32(math.NaN()), float32(math.Inf(1)), float32(math.Inf(-1))}
	for range 10000 {
		f := math.Float32frombits(r.Uint32())
		if !math.IsNaN(float64(f)) && !math.IsInf(float64(f), 0) {
			vals = append(vals, f)
		}
	}
	for n := range 1000 {
		vals = append(vals, float32(float64(n)/100.0))
	}
	for _, f := range vals {
		want := string(encodingJSONFloat(float64(f), true))
		for _, prefix := range []string{"", "pre"} {
			got := string(number.AppendFloat32Decimal([]byte(prefix), f))
			if got != prefix+want {
				t.Fatalf("f32 %x (%v): got %q want %q",
					math.Float32bits(f), f, got, prefix+want)
			}
		}
	}
}

func TestInThousandthsRange(t *testing.T) {
	tests := []struct {
		name string
		bits uint64
		want bool
	}{
		{name: "zero", bits: math.Float64bits(0)},
		{name: "negative zero", bits: math.Float64bits(math.Copysign(0, -1))},
		{name: "below lower bound", bits: math.Float64bits(0.0009999999999999998)},
		{name: "lower bound", bits: math.Float64bits(0.001), want: true},
		{name: "one", bits: math.Float64bits(1), want: true},
		{name: "negative value", bits: math.Float64bits(-999.99), want: true},
		{name: "below upper bound", bits: math.Float64bits(math.Nextafter(1e8, 0)), want: true},
		{name: "upper bound", bits: math.Float64bits(1e8)},
		{name: "negative upper bound", bits: math.Float64bits(-1e8)},
		{name: "subnormal", bits: 1},
		{name: "infinity", bits: math.Float64bits(math.Inf(1))},
		{name: "nan", bits: math.Float64bits(math.NaN())},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := number.InThousandthsRange(tt.bits); got != tt.want {
				t.Fatalf("InThousandthsRange(%#016x) = %v, want %v",
					tt.bits, got, tt.want)
			}
		})
	}
}

func fillCanary(buf []byte) {
	for i := range buf {
		buf[i] = 0xcc
	}
}

func checkCanary(t *testing.T, buf []byte) {
	t.Helper()
	for i, b := range buf {
		if b != 0xcc {
			t.Fatalf("wrote past documented slack at byte %d: %#x", i, b)
		}
	}
}

func TestRawFloatWriters(t *testing.T) {
	t.Run("WriteZmijFloat64", func(t *testing.T) {
		buf := make([]byte, 64)
		fillCanary(buf)
		got := number.WriteZmijFloat64(unsafe.Pointer(&buf[0]), 0, 1.25)
		if string(buf[:got]) != "1.25" {
			t.Fatalf("WriteZmijFloat64 = %q, want 1.25", buf[:got])
		}
		// WriteZmijFloat64 documents 40 bytes of spare capacity.
		checkCanary(t, buf[40:])
	})

	t.Run("WriteFloat32SlowFiniteAt", func(t *testing.T) {
		buf := make([]byte, 64)
		fillCanary(buf)
		f := float32(0.0012345)
		got := number.WriteFloat32SlowFiniteAt(unsafe.Pointer(&buf[0]), 0, f)
		want := string(encodingJSONFloat(float64(f), true))
		if string(buf[:got]) != want {
			t.Fatalf("WriteFloat32SlowFiniteAt = %q, want %q", buf[:got], want)
		}
		checkCanary(t, buf[number.FloatWriteSlack:])
	})

	t.Run("WriteShortestDigitsAt", func(t *testing.T) {
		buf := make([]byte, 64)
		fillCanary(buf)
		got := number.WriteShortestDigitsAt(unsafe.Pointer(&buf[0]), 0, false, 12345, -3)
		if string(buf[:got]) != "12.345" {
			t.Fatalf("WriteShortestDigitsAt = %q, want 12.345", buf[:got])
		}
		checkCanary(t, buf[32:])
	})
}

func TestWriteThousandthsFastAtBoundaries(t *testing.T) {
	for _, u := range []uint64{0, 1, 999, 1000, 999999} {
		for _, neg := range []bool{false, true} {
			t.Run(fmt.Sprintf("u=%d/neg=%t", u, neg), func(t *testing.T) {
				buf := make([]byte, 48)
				fillCanary(buf)
				got := number.WriteThousandthsFastAt(
					unsafe.Pointer(&buf[0]), 0, neg, u,
				)
				value := float64(u) / 1000
				if neg {
					value = -value
					if u == 0 {
						value = math.Copysign(0, -1)
					}
				}
				want := strconv.FormatFloat(value, 'f', -1, 64)
				if string(buf[:got]) != want {
					t.Fatalf("WriteThousandthsFastAt(%d, %v) = %q, want %q",
						u, neg, buf[:got], want)
				}
				checkCanary(t, buf[24:])
			})
		}
	}
}
