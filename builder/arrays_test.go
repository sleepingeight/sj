package builder

import (
	"bytes"
	"math"
	"math/rand"
	"strconv"
	"strings"
	"testing"
)

func formatArray[T any](values []T, format func(T) string) string {
	var b strings.Builder
	b.WriteByte('[')
	for i, v := range values {
		if i != 0 {
			b.WriteByte(',')
		}
		b.WriteString(format(v))
	}
	b.WriteByte(']')
	return b.String()
}

func checkRangeArray[T any](
	t *testing.T,
	name string,
	values []T,
	format func(T) string,
	appendFunc func(*Builder, []T),
) {
	t.Helper()
	inner := formatArray(values, format)

	t.Run(name+"/root", func(t *testing.T) {
		var b Builder
		appendFunc(&b, values)
		got, err := b.String()
		if err != nil || got != inner {
			t.Fatalf("root = %q, %v; want %q", got, err, inner)
		}
	})
	t.Run(name+"/container", func(t *testing.T) {
		var b Builder
		b.StartArray().AppendBool(false)
		appendFunc(&b, values)
		b.AppendBool(true).EndArray()
		want := "[false," + inner + ",true]"
		got, err := b.String()
		if err != nil || got != want {
			t.Fatalf("container = %q, %v; want %q", got, err, want)
		}
	})
	t.Run(name+"/object", func(t *testing.T) {
		var b Builder
		b.StartObject().Key("v")
		appendFunc(&b, values)
		b.EndObject()
		want := `{"v":` + inner + `}`
		got, err := b.String()
		if err != nil || got != want {
			t.Fatalf("object = %q, %v; want %q", got, err, want)
		}
	})
}

func TestBuilderRangeAndCommaAppends(t *testing.T) {
	var b Builder
	b.StartObject()
	b.Key("i16").AppendInt16s([]int16{-32768, -1, 0, 32767})
	b.Key("i32").AppendInt32s([]int32{math.MinInt32, math.MaxInt32})
	b.Key("i64").AppendInt64s([]int64{math.MinInt64, math.MaxInt64})
	b.Key("u16").AppendUint16s([]uint16{0, 9, 10, 99, 100, 9999, 10000, 65535})
	b.Key("u32").AppendUint32s([]uint32{0, math.MaxUint32})
	b.Key("u64").AppendUint64s([]uint64{0, math.MaxUint64})
	b.Key("empty").AppendInt64s(nil)
	b.Key("emptyu").AppendUint16s([]uint16{})
	b.Key("strings").AppendStrings([]string{"plain", "quote\"slash\\", "\n\x01", ""})
	b.Key("emptystr").AppendStrings(nil)
	b.EndObject()
	got, err := b.String()
	if err != nil {
		t.Fatal(err)
	}
	want := `{"i16":[-32768,-1,0,32767],"i32":[-2147483648,2147483647],` +
		`"i64":[-9223372036854775808,9223372036854775807],` +
		`"u16":[0,9,10,99,100,9999,10000,65535],"u32":[0,4294967295],` +
		`"u64":[0,18446744073709551615],"empty":[],"emptyu":[],` +
		`"strings":["plain","quote\"slash\\","\n\u0001",""],"emptystr":[]}`
	if got != want {
		t.Fatalf("range appends = %s, want %s", got, want)
	}
	b.Reset()
	b.AppendInt64(1).AppendComma().AppendInt64(2)
	got, err = b.String()
	if err != nil || got != "1,2" {
		t.Fatalf("AppendComma = %q, %v", got, err)
	}
}

func TestBuilderStringRangeDifferential(t *testing.T) {
	check := func(values []string) {
		t.Helper()
		var b Builder
		b.AppendStrings(values)
		got, err := b.String()
		if err != nil {
			t.Fatalf("AppendStrings error: %v", err)
		}
		want := "[" + strings.Join(func() []string {
			out := make([]string, len(values))
			for i, v := range values {
				out[i] = string(escapeStringReference([]byte(v)))
			}
			return out
		}(), ",") + "]"
		if got != want {
			t.Fatalf("AppendStrings(%q) = %q, want %q", values, got, want)
		}
	}
	check(nil)
	check([]string{})
	check([]string{""})
	check([]string{"", "", ""})
	check([]string{"plain", "quote\"slash\\", "\n\x01", ""})
	for n := 0; n <= 40; n++ {
		check([]string{strings.Repeat("s", n)})
	}
	for _, n := range []int{1, 2, 3, 7, 8, 15, 16, 17, 23, 24, 25, 31, 32, 33, 64, 200} {
		for _, sp := range []byte{'"', '\\', '\n', '\r', '\t', '\b', '\f', 0, 1, 0x1f} {
			for _, pos := range []int{0, n / 2, n - 1} {
				buf := bytes.Repeat([]byte{'c'}, n)
				buf[pos] = sp
				check([]string{string(buf)})
			}
		}
	}
	var dense []string
	for i := range 100 {
		dense = append(dense, strings.Repeat(string(rune('a'+i%26)), 10)+"\x01\x02\n")
	}
	check(dense)
	longPlain := make([]string, 50)
	longEscaped := make([]string, 50)
	for i := range longPlain {
		longPlain[i] = strings.Repeat("long-plain-", 5) + strconv.Itoa(i)
		s := strings.Repeat("long-escaped-", 4) + strconv.Itoa(i)
		if i%7 == 0 {
			s = s[:i%len(s)] + "\"" + s[i%len(s)+1:]
		}
		longEscaped[i] = s
	}
	check(longPlain)
	check(longEscaped)

	r := rand.New(rand.NewSource(41))
	for range 500 {
		n := r.Intn(12)
		values := make([]string, n)
		for i := range values {
			l := r.Intn(80)
			buf := make([]byte, l)
			for j := range buf {
				switch r.Intn(3) {
				case 0:
					buf[j] = byte(r.Intn(0x20))
				case 1:
					buf[j] = byte(r.Intn(256))
				default:
					buf[j] = byte('a' + r.Intn(26))
				}
			}
			values[i] = string(buf)
		}
		check(values)
	}
}

func TestBuilderIntegerRanges(t *testing.T) {
	r := rand.New(rand.NewSource(77))
	ints := []int{-1000, -100, -99, -10, 0, 1, 9, 10, 99, 100, 9999, 100000000}
	for range 300 {
		ints = append(ints, int(r.Uint64()))
	}
	for range 20 {
		ints = append(ints, int(1<<uint(r.Intn(63))))
	}
	int64s := []int64{math.MinInt64, math.MinInt64 + 1, -1, 0, 1, math.MaxInt64 - 1, math.MaxInt64}
	for range 300 {
		int64s = append(int64s, int64(r.Uint64()))
	}
	uints := []uint{0, 1, 9, 10, 99, 100, 9999, 100000000, ^uint(0)}
	for range 300 {
		uints = append(uints, uint(r.Uint64()))
	}
	u64s := []uint64{0, 1, 9, 10, 99, 100, 9999, 100000000, math.MaxUint64}
	for range 300 {
		u64s = append(u64s, r.Uint64())
	}
	int16s := []int16{math.MinInt16, -100, -1, 0, 1, 99, 100, math.MaxInt16}
	uint16s := []uint16{0, 1, 99, 100, 9999, 10000, math.MaxUint16}
	for range 200 {
		int16s = append(int16s, int16(r.Intn(1<<16)))
		uint16s = append(uint16s, uint16(r.Intn(1<<16)))
	}
	int32s := []int32{math.MinInt32, -1, 0, 1, math.MaxInt32}
	uint32s := []uint32{0, 1, 100, 9999, 100000000, math.MaxUint32}
	for range 200 {
		int32s = append(int32s, int32(r.Uint32()))
		uint32s = append(uint32s, r.Uint32())
	}
	checkRangeArray(t, "ints", ints, func(v int) string {
		return strconv.FormatInt(int64(v), 10)
	}, func(b *Builder, v []int) { b.AppendInts(v) })
	checkRangeArray(t, "int16s", int16s, func(v int16) string {
		return strconv.FormatInt(int64(v), 10)
	}, func(b *Builder, v []int16) { b.AppendInt16s(v) })
	checkRangeArray(t, "int32s", int32s, func(v int32) string {
		return strconv.FormatInt(int64(v), 10)
	}, func(b *Builder, v []int32) { b.AppendInt32s(v) })
	checkRangeArray(t, "int64s", int64s, func(v int64) string {
		return strconv.FormatInt(v, 10)
	}, func(b *Builder, v []int64) { b.AppendInt64s(v) })
	checkRangeArray(t, "uints", uints, func(v uint) string {
		return strconv.FormatUint(uint64(v), 10)
	}, func(b *Builder, v []uint) { b.AppendUints(v) })
	checkRangeArray(t, "uint16s", uint16s, func(v uint16) string {
		return strconv.FormatUint(uint64(v), 10)
	}, func(b *Builder, v []uint16) { b.AppendUint16s(v) })
	checkRangeArray(t, "uint32s", uint32s, func(v uint32) string {
		return strconv.FormatUint(uint64(v), 10)
	}, func(b *Builder, v []uint32) { b.AppendUint32s(v) })
	checkRangeArray(t, "uint64s", u64s, func(v uint64) string {
		return strconv.FormatUint(v, 10)
	}, func(b *Builder, v []uint64) { b.AppendUint64s(v) })

	var b Builder
	b.StartObject().AppendInt64s([]int64{1, 2})
	if _, err := b.Bytes(); err == nil {
		t.Fatal("range value without object key: want error")
	}
	b.Reset()
	b.StartObject().AppendStrings([]string{"a"})
	if _, err := b.Bytes(); err == nil {
		t.Fatal("string range value without object key: want error")
	}
	b.Reset()
	b.StartObject().AppendFloat64s([]float64{1})
	if _, err := b.Bytes(); err == nil {
		t.Fatal("float range value without object key: want error")
	}
}

func formatFloat64(v float64) string {
	if math.IsNaN(v) || math.IsInf(v, 0) {
		return "null"
	}
	return strconv.FormatFloat(v, 'g', -1, 64)
}

func formatFloat32(v float32) string {
	if math.IsNaN(float64(v)) || math.IsInf(float64(v), 0) {
		return "null"
	}
	return strconv.FormatFloat(float64(v), 'g', -1, 32)
}

func TestBuilderFloatRanges(t *testing.T) {
	r := rand.New(rand.NewSource(1234))
	f64 := []float64{
		0, math.Copysign(0, -1), 1, -1, 0.001, 0.0009999999999999998,
		123.45, 999.99, 1e6, 1e8, 1e20, 1e-7, math.MaxFloat64,
		math.SmallestNonzeroFloat64, math.NaN(), math.Inf(1), math.Inf(-1),
	}
	for range 1500 {
		f64 = append(f64, math.Float64frombits(r.Uint64()))
	}
	for i := range 200 {
		f64 = append(f64, float64(i)/1000.0)
	}
	var f32 []float32
	f32 = append(f32, 0, float32(math.Copysign(0, -1)), 1, -1, 0.001, 999.99,
		float32(math.NaN()), float32(math.Inf(1)), float32(math.Inf(-1)),
		math.MaxFloat32, math.SmallestNonzeroFloat32)
	for range 1500 {
		f32 = append(f32, math.Float32frombits(r.Uint32()))
	}
	for i := range 200 {
		f32 = append(f32, float32(float64(i)/1000.0))
	}
	checkRangeArray(t, "float64s", nil, formatFloat64,
		func(b *Builder, v []float64) { b.AppendFloat64s(v) })
	checkRangeArray(t, "float32s", nil, formatFloat32,
		func(b *Builder, v []float32) { b.AppendFloat32s(v) })
	checkRangeArray(t, "float64s", f64, formatFloat64,
		func(b *Builder, v []float64) { b.AppendFloat64s(v) })
	checkRangeArray(t, "float32s", f32, formatFloat32,
		func(b *Builder, v []float32) { b.AppendFloat32s(v) })

	// Merged ranges insert commas through builder state and match singles.
	var b Builder
	b.StartArray().AppendFloat64s(f64[:100]).AppendFloat64s(f64[100:200]).
		AppendFloat32s(f32[:100]).EndArray()
	got, err := b.String()
	if err != nil {
		t.Fatal(err)
	}
	want := "[" + strings.Join([]string{
		formatArray(f64[:100], formatFloat64),
		formatArray(f64[100:200], formatFloat64),
		formatArray(f32[:100], formatFloat32),
	}, ",") + "]"
	if got != want {
		t.Fatalf("merged float ranges = %q, want %q", got, want)
	}
}

func TestBuilderRangeAllocations(t *testing.T) {
	stringsVals := make([]string, 24)
	for i := range stringsVals {
		if i%3 == 0 {
			stringsVals[i] = "quote\"slash\\" + strconv.Itoa(i)
		} else {
			stringsVals[i] = "plain string value " + strconv.Itoa(i)
		}
	}
	ints := make([]int64, 64)
	uints := make([]uint32, 64)
	floats := make([]float64, 64)
	float32s := make([]float32, 64)
	for i := range 64 {
		ints[i] = int64(i)*123456789 - 987654321
		uints[i] = uint32(i) * 1000003
		floats[i] = float64(i) + 0.125
		float32s[i] = float32(i) + 0.25
	}
	var b Builder
	run := func() {
		b.Reset()
		b.StartArray()
		b.AppendStrings(stringsVals)
		b.AppendInt64s(ints)
		b.AppendUint32s(uints)
		b.AppendFloat64s(floats)
		b.AppendFloat32s(float32s)
		b.EndArray()
	}
	run()
	if _, err := b.Bytes(); err != nil {
		t.Fatal(err)
	}
	if allocs := testing.AllocsPerRun(200, run); allocs != 0 {
		t.Fatalf("warm range appends allocations = %.2f, want 0", allocs)
	}
}
