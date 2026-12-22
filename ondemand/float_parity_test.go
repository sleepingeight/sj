//nolint:lll // Verbatim C++ JSON inputs and long test tables.
package ondemand_test

import (
	"fmt"
	"math"
	"strconv"
	"strings"
	"testing"

	"github.com/sleepingeight/sj"
	"github.com/sleepingeight/sj/ondemand"
)

// This file mirrors tests/ondemand/ondemand_float_tests.cpp. C++
// get_float() maps to Float32 and get_double() to Float64. The reference
// oracle is strtof in C++ and strconv.ParseFloat(s, 32) in Go; both round
// correctly to binary32. std::float32_t/std::float64_t and the concepts-based
// container deserializers have no Go equivalent.

func requireFloat32Bits(t *testing.T, got float32, want uint32, label string) {
	t.Helper()
	if bits := math.Float32bits(got); bits != want {
		t.Fatalf("%s = %v (0x%08x), want 0x%08x", label, got, bits, want)
	}
}

func float32Oracle(t *testing.T, num string) uint32 {
	t.Helper()
	f, err := strconv.ParseFloat(num, 32)
	if err != nil {
		t.Fatalf("oracle ParseFloat(%q): %v", num, err)
	}
	return math.Float32bits(float32(f))
}

// checkFloat32Array parses [<num>] and compares the element bits to want.
func checkFloat32Array(t *testing.T, num string, want uint32) {
	t.Helper()
	doc, _ := numberDoc(t, "["+num+"]")
	arr, err := doc.Root().Array()
	if err != nil {
		t.Fatalf("[%s]: %v", num, err)
	}
	val, ok, err := arr.Next()
	if err != nil || !ok {
		t.Fatalf("[%s] Next = %v, %v", num, ok, err)
	}
	got, err := val.Float32()
	if err != nil {
		t.Fatalf("[%s] Float32: %v", num, err)
	}
	requireFloat32Bits(t, got, want, "["+num+"]")
}

func TestOnDemandFloatBasicValuesParity(t *testing.T) {
	for _, tc := range []struct {
		json string
		bits uint32
	}{
		{"0.0", math.Float32bits(0.0)},
		{"-0.0", math.Float32bits(float32(math.Copysign(0, -1)))},
		{"1.5", math.Float32bits(1.5)},
		{"-3.25e2", math.Float32bits(-325.0)},
		{"17", math.Float32bits(17.0)},
		// 2**24 + 1 is not representable: it rounds to 2**24.
		{"16777217", math.Float32bits(16777216.0)},
	} {
		doc, _ := numberDoc(t, tc.json)
		got, err := doc.Float32()
		if err != nil {
			t.Fatalf("%s: %v", tc.json, err)
		}
		requireFloat32Bits(t, got, tc.bits, tc.json)
	}
}

func TestOnDemandFloatOutOfRangeParity(t *testing.T) {
	for _, json := range []string{"1e39", "-1e39", "3.5e38", "1e300"} {
		doc, _ := numberDoc(t, json)
		// C++ reports NUMBER_ERROR; Go reports NUMBER_OUT_OF_RANGE.
		if _, err := doc.Float32(); sj.CodeOf(err) != sj.CodeNumberOutOfRange {
			t.Fatalf("%s error = %v, want out of range", json, err)
		}
	}
	// Below the smallest subnormal: underflows to signed zero.
	for _, tc := range []struct {
		json string
		bits uint32
	}{
		{"1e-46", math.Float32bits(0.0)},
		{"-1e-46", math.Float32bits(float32(math.Copysign(0, -1)))},
		{"1e-400", math.Float32bits(0.0)},
	} {
		doc, _ := numberDoc(t, tc.json)
		got, err := doc.Float32()
		if err != nil {
			t.Fatalf("%s: %v", tc.json, err)
		}
		requireFloat32Bits(t, got, tc.bits, tc.json)
	}
	// Largest finite float.
	doc, _ := numberDoc(t, "3.4028234663852886e38")
	got, err := doc.Float32()
	if err != nil {
		t.Fatal(err)
	}
	requireFloat32Bits(t, got, math.Float32bits(math.MaxFloat32), "max float")
}

func TestOnDemandFloatSubnormalsParity(t *testing.T) {
	for u := range uint32(4096) {
		f := math.Float32frombits(u)
		num := strconv.FormatFloat(float64(f), 'g', 9, 64)
		checkFloat32Array(t, num, float32Oracle(t, num))
		neg := "-" + num
		checkFloat32Array(t, neg, float32Oracle(t, neg))
	}
	// The smallest subnormal is 1.4012984643e-45; half of it rounds to zero,
	// and just above half rounds up to the smallest subnormal.
	for _, num := range []string{"7.0064923216240854e-46", "7.006492321624086e-46"} {
		checkFloat32Array(t, num, float32Oracle(t, num))
	}
}

func TestOnDemandFloatNoDoubleRoundingParity(t *testing.T) {
	// A hair above the midpoint between consecutive floats must round up.
	// Rounding through binary64 collapses it onto the midpoint and then
	// rounds half-to-even back down.
	cases := []struct {
		json string
		bits uint32
	}{
		{"1.0000000596046447753906250000000000000000000000000000000000001", 0x3f800001},
		{"1.0000002980232238769531250000000000000000000000000000000000001", 0x3f800003},
		{"1.0000005364418029785156250000000000000000000000000000000000001", 0x3f800005},
		{"1.0000007748603820800781250000000000000000000000000000000000001", 0x3f800007},
	}
	for _, tc := range cases {
		doc, _ := numberDoc(t, tc.json)
		got, err := doc.Float32()
		if err != nil {
			t.Fatalf("%s: %v", tc.json, err)
		}
		requireFloat32Bits(t, got, tc.bits, tc.json)

		// Confirm the premise: going through binary64 differs.
		doc, _ = numberDoc(t, tc.json)
		asDouble, err := doc.Float64()
		if err != nil {
			t.Fatal(err)
		}
		if math.Float32bits(float32(asDouble)) == tc.bits {
			t.Fatalf("%s: binary64 path unexpectedly agrees", tc.json)
		}
	}
}

// trimZeros strips trailing zeros from the significand of a "d.dddde+XX"
// string, keeping the exponent.
func trimZeros(s string) string {
	e := strings.IndexByte(s, 'e')
	if e < 0 || !strings.Contains(s, ".") {
		return s
	}
	last := strings.LastIndexFunc(s[:e], func(r rune) bool { return r != '0' })
	if last >= 0 && s[last] == '.' {
		last--
	}
	out := s[:last+1]
	return out + s[e:]
}

// significandDigits counts the digits before the exponent.
func significandDigits(s string) int {
	n := 0
	for _, c := range s {
		if c == 'e' {
			break
		}
		if c >= '0' && c <= '9' {
			n++
		}
	}
	return n
}

func TestOnDemandFloatRoundToEvenParity(t *testing.T) {
	for u := uint32(1); u < 0x7F7FFFFF; u += 0x00400001 {
		lo := math.Float32frombits(u)
		hi := math.Float32frombits(u + 1)
		mid := (float64(lo) + float64(hi)) / 2
		// The exact midpoint must be printed in full: the smallest one is
		// 3 * 2**-150 with a 106-digit expansion, and a rounded midpoint is
		// no longer a tie.
		buf := fmt.Sprintf("%.170e", mid)
		exact := trimZeros(buf)
		// A tie rounds to the neighbor with an even significand.
		even := u
		if u&1 != 0 {
			even = u + 1
		}
		checkFloat32Array(t, buf, even)   // zero-padded: fallback path
		checkFloat32Array(t, exact, even) // minimal: fast path when short
		// A 17-digit rendering is not a tie in general; strconv is a sound
		// oracle there and covers the same hard-rounding ground.
		if significandDigits(exact) > 17 {
			buf = fmt.Sprintf("%.*e", 16, mid)
			checkFloat32Array(t, buf, float32Oracle(t, buf))
		}
	}
}

// mt19937_64 is the C++ std::mt19937_64 engine, so the random inputs match
// the C++ test sequence for the same seed.
type mt19937_64 struct {
	state [312]uint64
	index int
}

func newMT19937_64(seed uint64) *mt19937_64 {
	m := &mt19937_64{index: 312}
	m.state[0] = seed
	for i := 1; i < 312; i++ {
		m.state[i] = 6364136223846793005*(m.state[i-1]^(m.state[i-1]>>62)) + uint64(i)
	}
	return m
}

func (m *mt19937_64) next() uint64 {
	const (
		nn      = 312
		mm      = 156
		matrixA = 0xB5026F5AA96619E9
		upper   = 0xFFFFFFFF80000000
		lower   = 0x7FFFFFFF
	)
	if m.index >= nn {
		for i := range nn {
			x := (m.state[i] & upper) | (m.state[(i+1)%nn] & lower)
			xA := x >> 1
			if x&1 != 0 {
				xA ^= matrixA
			}
			m.state[i] = m.state[(i+mm)%nn] ^ xA
		}
		m.index = 0
	}
	y := m.state[m.index]
	m.index++
	y ^= (y >> 29) & 0x5555555555555555
	y ^= (y << 17) & 0x71D67FFFEDA60000
	y ^= (y << 37) & 0xFFF7EEE000000000
	y ^= y >> 43
	return y
}

func TestOnDemandFloatManyDigitsParity(t *testing.T) {
	rng := newMT19937_64(1234)
	for range 2000 {
		var b strings.Builder
		if rng.next()&1 != 0 {
			b.WriteByte('-')
		}
		b.WriteByte(byte('1' + int(rng.next()%9)))
		b.WriteByte('.')
		ndigits := 20 + int(rng.next()%40)
		for range ndigits {
			b.WriteByte(byte('0' + int(rng.next()%10)))
		}
		b.WriteByte('e')
		b.WriteString(strconv.Itoa(int(rng.next()%60) - 40))
		num := b.String()
		checkFloat32Array(t, num, float32Oracle(t, num))
	}
	for _, num := range []string{
		"3.14159265358979323846264338327950288419716939937510",
		"0.000000000000000000000000000000000000000000001401298464324817",
	} {
		checkFloat32Array(t, num, float32Oracle(t, num))
	}
}

func TestOnDemandFloatRoundTripParity(t *testing.T) {
	rng := newMT19937_64(20240815)
	for range 20000 {
		u := uint32(rng.next())
		f := math.Float32frombits(u)
		if math.IsInf(float64(f), 0) || math.IsNaN(float64(f)) {
			continue
		}
		num := strconv.FormatFloat(float64(f), 'g', 9, 64)
		checkFloat32Array(t, num, float32Oracle(t, num))

		// Whole document.
		doc, _ := numberDoc(t, num)
		got, err := doc.Float32()
		if err != nil {
			t.Fatalf("root %s: %v", num, err)
		}
		requireFloat32Bits(t, got, float32Oracle(t, num), "root "+num)
		// The C++ test also checks get_float_in_string; Go has no
		// float32-in-string getter.
	}
}

func TestOnDemandFloatWrongTypeParity(t *testing.T) {
	for _, json := range []string{`"hello"`, `true`, `null`} {
		doc, _ := numberDoc(t, json)
		if _, err := doc.Float32(); sj.CodeOf(err) != sj.CodeIncorrectType {
			t.Fatalf("%s error = %v, want incorrect type", json, err)
		}
	}
	for _, json := range []string{`[1.]`, `[01.5]`, `[1e]`} {
		doc, _ := numberDoc(t, json)
		arr, err := doc.Root().Array()
		if err != nil {
			t.Fatal(err)
		}
		val, ok, err := arr.Next()
		if err != nil || !ok {
			t.Fatalf("%s Next = %v, %v", json, ok, err)
		}
		if _, err := val.Float32(); sj.CodeOf(err) != sj.CodeNumber {
			t.Fatalf("%s error = %v, want number", json, err)
		}
	}
}

func TestOnDemandFloatTemplateParity(t *testing.T) {
	// get<float>() maps to Float32 in Go.
	doc, _ := numberDoc(t, "1.0000000596046447753906250000000000000000000000000000000000001")
	got, err := doc.Float32()
	if err != nil {
		t.Fatal(err)
	}
	requireFloat32Bits(t, got, 0x3f800001, "root")

	doc, _ = numberDoc(t, "[1.5, 2.5, 3.5]")
	arr, err := doc.Root().Array()
	if err != nil {
		t.Fatal(err)
	}
	var sum float32
	for {
		val, ok, err := arr.Next()
		if err != nil {
			t.Fatal(err)
		}
		if !ok {
			break
		}
		f, err := val.Float32()
		if err != nil {
			t.Fatal(err)
		}
		sum += f
	}
	if sum != 7.5 {
		t.Fatalf("sum = %v, want 7.5", sum)
	}
}

func TestOnDemandFloat32GettersParity(t *testing.T) {
	const json = "1.0000000596046447753906250000000000000000000000000000000000001"
	const want uint32 = 0x3f800001

	p := new(ondemand.Parser)
	stream := p.IterateMany([]byte(json + " 2.5 true"))
	doc, err := stream.Next()
	if err != nil {
		t.Fatal(err)
	}
	got, err := doc.Float32()
	if err != nil {
		t.Fatal(err)
	}
	requireFloat32Bits(t, got, want, "stream document 1")
	doc, err = stream.Next()
	if err != nil {
		t.Fatal(err)
	}
	got, err = doc.Float32()
	if err != nil {
		t.Fatal(err)
	}
	requireFloat32Bits(t, got, math.Float32bits(2.5), "stream document 2")
	doc, err = stream.Next()
	if err != nil {
		t.Fatal(err)
	}
	if _, err := doc.Float32(); sj.CodeOf(err) != sj.CodeIncorrectType {
		t.Fatalf("true Float32 error = %v, want incorrect type", err)
	}

	// Errors are those of Float32.
	doc, _ = numberDoc(t, "1e39")
	if _, err := doc.Float32(); sj.CodeOf(err) != sj.CodeNumberOutOfRange {
		t.Fatalf("1e39 error = %v, want out of range", err)
	}
	doc, _ = numberDoc(t, `"1.5"`)
	if _, err := doc.Float32(); sj.CodeOf(err) != sj.CodeIncorrectType {
		t.Fatalf(`"1.5" error = %v, want incorrect type`, err)
	}
	doc, _ = numberDoc(t, "1.5 2")
	if _, err := doc.Float32(); sj.CodeOf(err) != sj.CodeTrailingContent {
		t.Fatalf("trailing error = %v, want trailing content", err)
	}
	doc, _ = numberDoc(t, "[true]")
	arr, err := doc.Root().Array()
	if err != nil {
		t.Fatal(err)
	}
	first, err := arr.At(0)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := first.Float32(); sj.CodeOf(err) != sj.CodeIncorrectType {
		t.Fatalf("[true] error = %v, want incorrect type", err)
	}
}

func TestOnDemandFloat64GettersParity(t *testing.T) {
	numbers := []string{
		"0", "-0.0", "0.1", "3.141592653589793", "1.7976931348623157e308",
		"4.9e-324", "-2.2250738585072014e-308", "123456789012345678901234567890",
	}
	for _, number := range numbers {
		t.Run(number, func(t *testing.T) {
			want, err := strconv.ParseFloat(number, 64)
			if err != nil {
				t.Fatalf("oracle %s: %v", number, err)
			}
			doc, _ := numberDoc(t, number)
			got, err := doc.Float64()
			if err != nil || math.Float64bits(got) != math.Float64bits(want) {
				t.Fatalf("%s Float64 = %v, %v; want %v", number, got, err, want)
			}

			doc, _ = numberDoc(t, `{"x":`+number+`}`)
			field, err := doc.FindField("x")
			if err != nil {
				t.Fatal(err)
			}
			got, err = field.Float64()
			if err != nil || math.Float64bits(got) != math.Float64bits(want) {
				t.Fatalf("%s field Float64 = %v, %v; want %v", number, got, err, want)
			}

			p := new(ondemand.Parser)
			stream := p.IterateMany([]byte(number + " " + number))
			count := 0
			for {
				doc, err := stream.Next()
				if err != nil {
					break
				}
				got, err := doc.Float64()
				if err != nil || math.Float64bits(got) != math.Float64bits(want) {
					t.Fatalf("%s stream Float64 = %v, %v; want %v", number, got, err, want)
				}
				count++
			}
			if count != 2 {
				t.Fatalf("%s stream documents = %d, want 2", number, count)
			}
		})
	}
	doc, _ := numberDoc(t, "1e309")
	if _, err := doc.Float64(); sj.CodeOf(err) != sj.CodeNumber {
		t.Fatalf("1e309 error = %v, want number", err)
	}
	doc, _ = numberDoc(t, "null")
	if _, err := doc.Float64(); sj.CodeOf(err) != sj.CodeIncorrectType {
		t.Fatalf("null error = %v, want incorrect type", err)
	}
	doc, _ = numberDoc(t, `["x"]`)
	arr, err := doc.Root().Array()
	if err != nil {
		t.Fatal(err)
	}
	first, err := arr.At(0)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := first.Float64(); sj.CodeOf(err) != sj.CodeIncorrectType {
		t.Fatalf(`["x"] error = %v, want incorrect type`, err)
	}
}
