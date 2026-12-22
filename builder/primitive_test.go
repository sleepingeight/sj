package builder

import (
	"bytes"
	"math"
	"math/rand"
	"strconv"
	"strings"
	"testing"
)

func escapeStringReference(s []byte) []byte {
	const hex = "0123456789abcdef"
	out := []byte{'"'}
	for _, c := range s {
		switch c {
		case '"':
			out = append(out, '\\', '"')
		case '\\':
			out = append(out, '\\', '\\')
		case '\b':
			out = append(out, '\\', 'b')
		case '\t':
			out = append(out, '\\', 't')
		case '\n':
			out = append(out, '\\', 'n')
		case '\f':
			out = append(out, '\\', 'f')
		case '\r':
			out = append(out, '\\', 'r')
		default:
			if c < 0x20 {
				out = append(out, '\\', 'u', '0', '0', hex[c>>4], hex[c&0xf])
			} else {
				out = append(out, c)
			}
		}
	}
	return append(out, '"')
}

func TestBuilderEscapesAndRaw(t *testing.T) {
	specials := []byte{'"', '\\', '\n', 0, 0x01, 0x1f, 0x20, 0x7f, 0x80, 0xff}
	for _, length := range []int{0, 1, 2, 3, 4, 8, 16, 17, 24, 31, 32, 33, 48, 96} {
		base := bytes.Repeat([]byte{'a'}, length)
		var b Builder
		b.AppendString(string(base))
		got, err := b.Bytes()
		if err != nil {
			t.Fatalf("append base len %d: %v", length, err)
		}
		if !bytes.Equal(got, escapeStringReference(base)) {
			t.Fatalf("base escape len %d = %q want %q", length, got, escapeStringReference(base))
		}
		var positions []int
		if length > 0 {
			positions = []int{0}
		}
		if length > 1 {
			positions = append(positions, length/2, length-1)
		}
		for _, c := range specials {
			for _, pos := range positions {
				s := append([]byte(nil), base...)
				s[pos] = c
				var b Builder
				b.AppendString(string(s))
				got, err := b.Bytes()
				if err != nil {
					t.Fatalf("escape len %d pos %d c %02x: %v", length, pos, c, err)
				}
				if want := escapeStringReference(s); !bytes.Equal(got, want) {
					t.Fatalf("escape len %d pos %d c %02x = %q want %q", length, pos, c, got, want)
				}
			}
		}
		dense := make([]byte, length)
		for i := range dense {
			dense[i] = specials[i%len(specials)]
		}
		var bb Builder
		bb.AppendString(string(dense))
		got, err = bb.Bytes()
		if err != nil || !bytes.Equal(got, escapeStringReference(dense)) {
			t.Fatalf("dense escape len %d = %q, %v", length, got, err)
		}
		all01 := bytes.Repeat([]byte{0x01}, length)
		var b2 Builder
		b2.AppendString(string(all01))
		got, err = b2.Bytes()
		if err != nil || !bytes.Equal(got, escapeStringReference(all01)) {
			t.Fatalf("all 0x01 len %d = %q, %v", length, got, err)
		}
	}

	// Key escaping uses the same string writer inside object state.
	for _, length := range []int{0, 1, 4, 8, 16, 17, 31, 32, 33, 64} {
		key := strings.Repeat("k", length)
		if length >= 3 {
			key = "\"\\\n" + key[3:]
		}
		var b Builder
		b.StartObject().Key(key).AppendInt(0).EndObject()
		got, err := b.String()
		if err != nil {
			t.Fatalf("key length %d: %v", length, err)
		}
		want := "{" + string(escapeStringReference([]byte(key))) + ":0}"
		if got != want {
			t.Fatalf("key length %d = %q want %q", length, got, want)
		}
	}

	r := rand.New(rand.NewSource(314159))
	for range 2000 {
		n := r.Intn(220)
		s := make([]byte, n)
		for i := range s {
			switch r.Intn(4) {
			case 0:
				s[i] = byte(r.Intn(256))
			case 1:
				s[i] = byte(r.Intn(0x20))
			case 2:
				s[i] = []byte(`"\\`)[r.Intn(3)]
			default:
				s[i] = byte('a' + r.Intn(26))
			}
		}
		var rb Builder
		rb.AppendString(string(s))
		got, err := rb.Bytes()
		if err != nil {
			t.Fatalf("random AppendString len %d: %v", n, err)
		}
		if want := escapeStringReference(s); !bytes.Equal(got, want) {
			t.Fatalf("random AppendString(%q) = %q, want %q", s, got, want)
		}
	}
	var b Builder
	b.AppendRaw([]byte("[1,2]"))
	if got, err := b.Bytes(); err != nil || string(got) != "[1,2]" {
		t.Errorf("AppendRaw = %q, %v", got, err)
	}
	b.Reset()
	b.AppendNull()
	if got, err := b.Bytes(); err != nil || string(got) != "null" {
		t.Errorf("after reset AppendNull = %q, %v", got, err)
	}
	if got, err := b.Bytes(); err != nil || string(got) != "null" {
		t.Errorf("repeated Bytes after AppendNull = %q, %v", got, err)
	}
	var eb Builder
	eb.AppendRaw(nil)
	if got, err := eb.Bytes(); err != nil || len(got) != 0 {
		t.Errorf("empty AppendRaw = %q, %v", got, err)
	}
	var ib Builder
	ib.StartArray().AppendInt64(math.MinInt64).AppendInt64(math.MaxInt64).
		AppendUint64(math.MaxUint64).AppendInt64(-1).AppendUint64(0).EndArray()
	if got, err := ib.String(); err != nil ||
		got != "[-9223372036854775808,9223372036854775807,18446744073709551615,-1,0]" {
		t.Errorf("integer boundaries = %q, %v", got, err)
	}
}

func TestBuilderPrimitivesAndKeys(t *testing.T) {
	var b Builder
	b.StartObject()
	b.Key("plain").AppendInt(1)
	b.Key("quote\"back\\slash\n").AppendString("a\"b\\c\nd\x01")
	b.Key("boolT").AppendBool(true)
	b.Key("boolF").AppendBool(false)
	b.Key("null").AppendNull()
	b.Key("uint").AppendUint(42)
	b.Key("u64").AppendUint64(math.MaxUint64)
	b.Key("int64").AppendInt64(math.MinInt64)
	b.Key("float").AppendFloat64(1.5)
	b.Key("f32").AppendFloat32(2.5)
	b.Key("byte").AppendByte('x')
	b.Key("").AppendBool(true)
	b.EndObject()
	got, err := b.String()
	if err != nil {
		t.Fatal(err)
	}
	want := `{"plain":1,"quote\"back\\slash\n":"a\"b\\c\nd\u0001",` +
		`"boolT":true,"boolF":false,"null":null,"uint":42,` +
		`"u64":18446744073709551615,"int64":-9223372036854775808,` +
		`"float":1.5,"f32":2.5,"byte":x,"":true}`
	if got != want {
		t.Fatalf("object primitives = %q want %q", got, want)
	}

	b.Reset()
	b.StartArray()
	b.AppendInt64(-12).AppendUint64(34).AppendFloat64(-0.25).AppendFloat32(1.25)
	b.AppendString("s").AppendBool(true).AppendNull().AppendByte('y')
	b.AppendRaw([]byte(`{"raw":[1]}`)).AppendComma().AppendInt(99)
	b.EndArray()
	got, err = b.String()
	if err != nil || got != `[-12,34,-0.25,1.25,"s",true,null,y,{"raw":[1]},,99]` {
		t.Fatalf("array primitives = %q, %v", got, err)
	}

	b.Reset()
	b.StartObject()
	b.AppendKeyValue("s", "x\"y").AppendKeyValue("i", int64(-3)).
		AppendKeyValue("n", int(4)).AppendKeyValue("u", uint(5)).
		AppendKeyValue("u64", uint64(6)).AppendKeyValue("f", 1.5).
		AppendKeyValue("f32", float32(2.5)).AppendKeyValue("b", true).
		AppendKeyValue("z", nil).AppendKeyValue("r", []byte("[1]"))
	b.EndObject()
	got, err = b.String()
	if err != nil || got != `{"s":"x\"y","i":-3,"n":4,"u":5,"u64":6,"f":1.5,`+
		`"f32":2.5,"b":true,"z":null,"r":[1]}` {
		t.Fatalf("AppendKeyValue = %q, %v", got, err)
	}

	var bad Builder
	bad.StartObject().AppendKeyValue("k", struct{}{})
	if _, err := bad.Bytes(); err == nil {
		t.Fatal("AppendKeyValue unsupported type: want error")
	} else {
		requireBuilderError(t, "AppendKeyValue", err)
	}
}

func TestBuilderPrimitiveStateErrors(t *testing.T) {
	cases := []struct {
		name string
		run  func(*Builder)
	}{
		{"value without key int", func(b *Builder) { b.StartObject().AppendInt(1) }},
		{"value without key string", func(b *Builder) { b.StartObject().AppendString("x") }},
		{"value without key float", func(b *Builder) { b.StartObject().AppendFloat64(1) }},
		{"value without key float32", func(b *Builder) { b.StartObject().AppendFloat32(1) }},
		{"key at root", func(b *Builder) { b.Key("a") }},
		{"key in array", func(b *Builder) { b.StartArray().Key("a") }},
		{"key without value", func(b *Builder) { b.StartObject().Key("a").EndObject() }},
		{"key repeated without value", func(b *Builder) {
			b.StartObject().Key("a").Key("b").AppendInt(1).EndObject()
		}},
		{"key value at root", func(b *Builder) { b.AppendKeyValue("a", 1) }},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			var b Builder
			tc.run(&b)
			if bs, err := b.Bytes(); err == nil || bs != nil {
				t.Fatalf("Bytes() = %q, %v; want error", bs, err)
			} else {
				requireBuilderError(t, "Bytes", err)
			}
			b.Reset()
			b.StartObject().Key("ok").AppendInt(1).EndObject()
			if got, err := b.String(); err != nil || got != `{"ok":1}` {
				t.Fatalf("after Reset = %q, %v", got, err)
			}
		})
	}
}

func TestBuilderIntegerAppendMatchesStrconv(t *testing.T) {
	r := rand.New(rand.NewSource(99))
	ints := []int64{
		math.MinInt64, math.MinInt64 + 1, -1000000000000, -1000000001, -100000001,
		-100000000, -99999999, -10000, -1000, -100, -99, -10, -9, -1, 0, 1, 9,
		10, 99, 100, 999, 1000, 9999, 10000, 99999999, 100000000, 100000001,
		1000000000, 1000000000000, math.MaxInt64 - 1, math.MaxInt64,
	}
	uints := []uint64{
		0, 1, 9, 10, 99, 100, 999, 1000, 9999, 10000, 99999999, 100000000,
		100000001, 999999999, 1000000000, 9999999999, 10000000000,
		999999999999, 1000000000000, 9999999999999, 10000000000000,
		99999999999999, 100000000000000, 999999999999999,
		1000000000000000, 9999999999999999, 10000000000000000,
		100000000000000000, 1000000000000000000, math.MaxUint64 - 1,
		math.MaxUint64,
	}
	for range 20000 {
		ints = append(ints, int64(r.Uint64()))
		uints = append(uints, r.Uint64(), r.Uint64()%(1<<uint(r.Intn(64))))
	}
	for _, v := range ints {
		var b Builder
		b.AppendInt64(v)
		got, err := b.String()
		if err != nil || got != strconv.FormatInt(v, 10) {
			t.Fatalf("AppendInt64(%d) = %q, %v; want %q", v, got, err, strconv.FormatInt(v, 10))
		}
	}
	for _, v := range uints {
		var b Builder
		b.AppendUint64(v)
		got, err := b.String()
		if err != nil || got != strconv.FormatUint(v, 10) {
			t.Fatalf("AppendUint64(%d) = %q, %v; want %q", v, got, err, strconv.FormatUint(v, 10))
		}
	}
	var b Builder
	b.StartArray()
	for _, v := range []int64{math.MinInt64, -99, 0, 12, 12345678901, math.MaxInt64} {
		b.AppendInt64(v)
	}
	b.EndArray()
	got, err := b.String()
	want := "[-9223372036854775808,-99,0,12,12345678901,9223372036854775807]"
	if err != nil || got != want {
		t.Fatalf("container AppendInt64 = %q, %v; want %q", got, err, want)
	}
	for _, v := range []int64{math.MaxInt64, math.MinInt64 + 1, 1234567890123456789,
		-1000000000000000000} {
		b.Reset()
		b.AppendInt64(v)
		got, err := b.String()
		if err != nil || got != strconv.FormatInt(v, 10) {
			t.Fatalf("reused AppendInt64(%d) = %q, %v", v, got, err)
		}
	}
	for _, v := range []uint64{math.MaxUint64, math.MaxUint64 - 1, 12345678901234567890,
		1000000000000000000} {
		b.Reset()
		b.AppendUint64(v)
		got, err := b.String()
		if err != nil || got != strconv.FormatUint(v, 10) {
			t.Fatalf("reused AppendUint64(%d) = %q, %v", v, got, err)
		}
	}
}

func TestBuilderFloatAppendMatchesStrconv(t *testing.T) {
	r := rand.New(rand.NewSource(2026))
	f64 := []float64{
		0, math.Copysign(0, -1), 1, -1, 0.001, 0.0009999999999999998,
		0.1, 0.01, 123.45, 999.99, 1e6, 1e8, 123456789.125, 1e20, 1e-7,
		1.5e-10, math.SmallestNonzeroFloat64, -math.SmallestNonzeroFloat64,
		math.MaxFloat64, math.Float64frombits(1), math.Float64frombits(2),
		math.Float64frombits(0x000fffffffffffff), 1e15, 1e16, 1e21, 1e-4,
		1e-5, 1000000.0, math.NaN(), math.Inf(1), math.Inf(-1),
	}
	for range 20000 {
		f64 = append(f64, math.Float64frombits(r.Uint64()))
	}
	for range 1000 {
		f64 = append(f64, math.Float64frombits(r.Uint64()&0x000fffffffffffff))
	}
	for n := range 1000 {
		f64 = append(f64, float64(n)/1000.0, float64(n)/100.0)
	}
	for _, f := range f64 {
		want := "null"
		if !math.IsNaN(f) && !math.IsInf(f, 0) {
			want = strconv.FormatFloat(f, 'g', -1, 64)
		}
		var b Builder
		b.AppendFloat64(f)
		got, err := b.String()
		if err != nil || got != want {
			t.Fatalf("AppendFloat64(%x) = %q, %v; want %q", math.Float64bits(f), got, err, want)
		}
	}
	var b Builder
	b.StartArray()
	for _, f := range f64[:200] {
		b.AppendFloat64(f)
	}
	b.EndArray()
	got, err := b.String()
	if err != nil {
		t.Fatal(err)
	}
	var parts []string
	for _, f := range f64[:200] {
		if math.IsNaN(f) || math.IsInf(f, 0) {
			parts = append(parts, "null")
		} else {
			parts = append(parts, strconv.FormatFloat(f, 'g', -1, 64))
		}
	}
	if want := "[" + strings.Join(parts, ",") + "]"; got != want {
		t.Fatal("container AppendFloat64 mismatch")
	}

	var f32 []float32
	for range 20000 {
		f32 = append(f32, math.Float32frombits(r.Uint32()))
	}
	for n := range 1000 {
		f32 = append(f32, float32(float64(n)/1000.0))
	}
	f32 = append(f32, 0, float32(math.Copysign(0, -1)), 0.001, 0.000999,
		math.MaxFloat32, -math.MaxFloat32, math.SmallestNonzeroFloat32,
		float32(math.NaN()), float32(math.Inf(1)), float32(math.Inf(-1)))
	for _, f := range f32 {
		want := "null"
		if !math.IsNaN(float64(f)) && !math.IsInf(float64(f), 0) {
			want = strconv.FormatFloat(float64(f), 'g', -1, 32)
		}
		var b Builder
		b.AppendFloat32(f)
		got, err := b.String()
		if err != nil || got != want {
			t.Fatalf("AppendFloat32(%x) = %q, %v; want %q",
				math.Float32bits(f), got, err, want)
		}
	}
}

func TestBuilderPrimitiveAllocations(t *testing.T) {
	var b Builder
	b.StartArray()
	b.AppendInt64(-1234567890).AppendUint64(18446744073709551615).
		AppendFloat64(123456.789).AppendFloat32(12345.678).
		AppendString("plain string").AppendString("quote\"slash\\\n").
		AppendBool(true).AppendNull().AppendByte('x').AppendRaw([]byte("{}"))
	b.EndArray()
	b.Reset()
	b.StartObject()
	b.Key("key").AppendInt64(1234567890)
	b.Key("escaped\nkey").AppendString("value\"with\\escapes\n")
	b.EndObject()
	if _, err := b.Bytes(); err != nil {
		t.Fatal(err)
	}
	allocs := testing.AllocsPerRun(1000, func() {
		b.Reset()
		b.StartArray()
		b.AppendInt64(-1234567890).AppendUint64(18446744073709551615).
			AppendFloat64(123456.789).AppendFloat32(12345.678).
			AppendString("plain string").AppendString("quote\"slash\\\n").
			AppendBool(true).AppendNull().AppendByte('x').AppendRaw([]byte("{}"))
		b.EndArray()
		b.Reset()
		b.StartObject()
		b.Key("key").AppendInt64(1234567890)
		b.Key("escaped\nkey").AppendString("value\"with\\escapes\n")
		b.EndObject()
	})
	if allocs != 0 {
		t.Fatalf("warm primitive appends allocations = %.2f, want 0", allocs)
	}
}
