package number_test

import (
	stdjson "encoding/json"
	"math"
	"math/rand"
	"strconv"
	"testing"
	"unsafe"

	"github.com/sleepingeight/sj/internal/number"
)

const differentialSamples = 1_000_000

func mustParseFloat(t *testing.T, s string, bits int) float64 {
	t.Helper()
	f, err := strconv.ParseFloat(s, bits)
	if err != nil {
		t.Fatalf("ParseFloat(%q, %d): %v", s, bits, err)
	}
	return f
}

func float64BoundaryValues(t *testing.T) []float64 {
	t.Helper()
	vals := []float64{
		0, math.Copysign(0, -1), 1, -1, 2, -2, 0.1, 0.5, 1.5, -1.5,
		math.SmallestNonzeroFloat64, -math.SmallestNonzeroFloat64,
		5e-324, -5e-324, math.MaxFloat64, -math.MaxFloat64,
		1e-7, 1.5e-7, 1e-6, 0.0000010000001, 1e-5, 1e-4, 0.001,
		1000000.0, 1200000.5, -1200000.5, 123456789, 1698947481,
		1e8, -1e8, 1e15, 1e16, 1e19, 1e20, 1e21, 1e22, 1e100, 1e308,
		1 << 53, (1 << 53) + 2, (1 << 53) - 2, 9007199254740991,
		9.999999999999999e20,
		math.Nextafter(1e-6, 0), math.Nextafter(1e-6, 2),
		math.Nextafter(0.001, 0), math.Nextafter(0.001, 2),
		math.Nextafter(1e21, 0), math.Nextafter(1e21, 2),
		math.Nextafter(1e20, 0), math.Nextafter(1e20, 2),
		math.Pi, math.E, -math.Pi,
	}
	for _, v := range []float64{
		1e-7, 1e-6, 0.001, 1e6, 1e20, 1e21, 1e8,
	} {
		vals = append(vals, math.Nextafter(v, 0), math.Nextafter(v, math.Inf(1)))
	}
	for k := -7; k <= 22; k++ {
		p := mustParseFloat(t, "1e"+strconv.Itoa(k), 64)
		vals = append(vals, p, -p,
			math.Nextafter(p, 0),
			math.Nextafter(p, math.Inf(1)), math.Nextafter(p, math.Inf(-1)))
	}
	for k := -323; k <= 308; k += 7 {
		p := mustParseFloat(t, "1e"+strconv.Itoa(k), 64)
		vals = append(vals, p, -p, math.Nextafter(p, 0), math.Nextafter(p, math.Inf(1)))
	}
	for i := int64(1); i < 2000; i++ {
		v := float64(100000000 + i*7919)
		vals = append(vals, v, -v, v+0.5, -v-0.5)
	}
	return vals
}

func checkFloat64EncodingJSON(t *testing.T, f float64) {
	t.Helper()
	var want string
	if math.IsNaN(f) || math.IsInf(f, 0) {
		want = "null"
	} else {
		b, err := stdjson.Marshal(f)
		if err != nil {
			t.Fatalf("encoding/json.Marshal(%x): %v", math.Float64bits(f), err)
		}
		want = string(b)
	}
	got := string(number.AppendFloat64Decimal(nil, f))
	if got != want {
		t.Fatalf("AppendFloat64Decimal(%#016x) = %q, want %q",
			math.Float64bits(f), got, want)
	}
	if math.IsNaN(f) || math.IsInf(f, 0) {
		return
	}
	var buf [64]byte
	fillCanary(buf[:])
	const off = 5
	end := number.WriteZmijFloat64(unsafe.Pointer(&buf[0]), off, f)
	if string(buf[off:end]) != want {
		t.Fatalf("WriteZmijFloat64(%#016x) = %q, want %q",
			math.Float64bits(f), buf[off:end], want)
	}
	for i := range off {
		if buf[i] != 0xcc {
			t.Fatalf("WriteZmijFloat64(%#016x) wrote before offset: %#x",
				math.Float64bits(f), buf[i])
		}
	}
	for i := off + number.FloatWriteSlack; i < len(buf); i++ {
		if buf[i] != 0xcc {
			t.Fatalf("WriteZmijFloat64(%#016x) wrote past slack at +%d",
				math.Float64bits(f), i-off)
		}
	}
}

func TestFloat64DifferentialAgainstEncodingJSON(t *testing.T) {
	for _, f := range float64BoundaryValues(t) {
		checkFloat64EncodingJSON(t, f)
	}
	r := rand.New(rand.NewSource(0x5a17f10a7))
	for range differentialSamples {
		checkFloat64EncodingJSON(t, math.Float64frombits(r.Uint64()))
	}
}

func float32BoundaryValues(t *testing.T) []float32 {
	t.Helper()
	to32 := func(s string) float32 {
		t.Helper()
		return float32(mustParseFloat(t, s, 32))
	}
	vals := []float32{
		0, float32(math.Copysign(0, -1)), 1, -1, 0.1, 0.5, 1.5, -1.5,
		math.SmallestNonzeroFloat32, -math.SmallestNonzeroFloat32,
		math.MaxFloat32, -math.MaxFloat32, 3.4028235e38,
		to32("1e-7"), to32("1.5e-7"), to32("1e-6"), to32("1.0000001e-6"),
		to32("1e-5"), 0.001, 4096, 4095.999, 1000000, 1e7, 1e8,
		float32(123456789), float32(1698947481), to32("1e20"),
		to32("1e21"), to32("1e22"), to32("1e38"),
		math.Nextafter32(to32("1e-6"), 0),
		math.Nextafter32(to32("1e-6"), 2),
		math.Nextafter32(to32("1e21"), 0),
		math.Nextafter32(to32("1e21"), 2),
		math.Nextafter32(to32("1e20"), 0),
		math.Nextafter32(to32("1e20"), 2),
		math.Nextafter32(math.MaxFloat32, 0),
		math.Nextafter32(math.SmallestNonzeroFloat32, 1),
	}
	for k := -45; k <= 38; k++ {
		p := to32("1e" + strconv.Itoa(k))
		vals = append(vals, p, -p,
			math.Nextafter32(p, 0), math.Nextafter32(p, float32(math.Inf(1))),
			math.Nextafter32(p, float32(math.Inf(-1))))
	}
	for i := int64(1); i < 2000; i++ {
		v := float32(100000 + i*7919)
		vals = append(vals, v, -v, v+0.5, -v-0.5)
	}
	return vals
}

func checkFloat32EncodingJSON(t *testing.T, f float32) {
	t.Helper()
	var want string
	if math.IsNaN(float64(f)) || math.IsInf(float64(f), 0) {
		want = "null"
	} else {
		b, err := stdjson.Marshal(f)
		if err != nil {
			t.Fatalf("encoding/json.Marshal(%x): %v", math.Float32bits(f), err)
		}
		want = string(b)
	}
	got := string(number.AppendFloat32Decimal(nil, f))
	if got != want {
		t.Fatalf("AppendFloat32Decimal(%#08x) = %q, want %q",
			math.Float32bits(f), got, want)
	}
	if math.IsNaN(float64(f)) || math.IsInf(float64(f), 0) {
		return
	}
	var buf [64]byte
	fillCanary(buf[:])
	const off = 5
	end := number.WriteFloat32SlowFiniteAt(unsafe.Pointer(&buf[0]), off, f)
	if string(buf[off:end]) != want {
		t.Fatalf("WriteFloat32SlowFiniteAt(%#08x) = %q, want %q",
			math.Float32bits(f), buf[off:end], want)
	}
	for i := range off {
		if buf[i] != 0xcc {
			t.Fatalf("WriteFloat32SlowFiniteAt(%#08x) wrote before offset: %#x",
				math.Float32bits(f), buf[i])
		}
	}
	for i := off + number.FloatWriteSlack; i < len(buf); i++ {
		if buf[i] != 0xcc {
			t.Fatalf("WriteFloat32SlowFiniteAt(%#08x) wrote past slack at +%d",
				math.Float32bits(f), i-off)
		}
	}
}

func TestFloat32DifferentialAgainstEncodingJSON(t *testing.T) {
	for _, f := range float32BoundaryValues(t) {
		checkFloat32EncodingJSON(t, f)
	}
	r := rand.New(rand.NewSource(0x32f10a7))
	for range differentialSamples {
		checkFloat32EncodingJSON(t, math.Float32frombits(r.Uint32()))
	}
}

func TestWriteShortestDigitsES6Layout(t *testing.T) {
	tests := []struct {
		d    uint64
		p    int
		neg  bool
		want string
	}{
		{d: 1, p: -7, want: "1e-7"},
		{d: 15, p: -8, want: "1.5e-7"},
		{d: 1, p: -6, want: "0.000001"},
		{d: 15, p: -7, want: "0.0000015"},
		{d: 1, p: -10, want: "1e-10"},
		{d: 123456789, p: -19, want: "1.23456789e-11"},
		{d: 123456789, p: -17, want: "1.23456789e-9"},
		{d: 1, p: -99, want: "1e-99"},
		{d: 1, p: -100, want: "1e-100"},
		{d: 1, p: -308, want: "1e-308"},
		{d: 123456789, p: -317, want: "1.23456789e-309"},
		{d: 1, p: 20, want: "100000000000000000000"},
		{d: 123456789, p: 12, want: "123456789000000000000"},
		{d: 1, p: 21, want: "1e+21"},
		{d: 1, p: 100, want: "1e+100"},
		{d: 1, p: 308, want: "1e+308"},
		{d: 1, p: 21, neg: true, want: "-1e+21"},
		{d: 123456789, p: -11, want: "0.00123456789"},
		{d: 123456789, p: -5, want: "1234.56789"},
		{d: 123456789, p: 0, want: "123456789"},
	}
	for _, tt := range tests {
		var buf [40]byte
		fillCanary(buf[:])
		got := number.WriteShortestDigitsAt(unsafe.Pointer(&buf[0]), 0, tt.neg, tt.d, tt.p)
		if string(buf[:got]) != tt.want {
			t.Fatalf("WriteShortestDigitsAt(%d, %d, %v) = %q, want %q",
				tt.d, tt.p, tt.neg, buf[:got], tt.want)
		}
		checkCanary(t, buf[32:])
	}
}
