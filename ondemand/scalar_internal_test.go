package ondemand

import (
	"errors"
	"math"
	"strconv"
	"testing"

	"github.com/sleepingeight/sj"
	"github.com/sleepingeight/sj/internal/stage1"
	sjutf8 "github.com/sleepingeight/sj/internal/utf8"
)

func parseODForTest(t *testing.T, input string, maxDepth int) (*Document, *iterator) {
	t.Helper()
	b := []byte(input)
	idx, err := stage1.ScanIndexes(b, len(b), nil)
	if err != nil {
		t.Fatalf("scan %q: %v", input, err)
	}
	if !sjutf8.Valid(b) {
		t.Fatalf("invalid utf8 in test input %q", input)
	}
	if maxDepth == 0 {
		maxDepth = defaultMaxDepth
	}
	it := &iterator{}
	it.reset(b, len(b), idx, uint32(maxDepth))
	doc := &Document{}
	doc.v = Value{it: it, start: 0}
	return doc, it
}

func TestODWrongTypeMatrixAndScalarTrailing(t *testing.T) {
	values := []string{`[]`, `{}`, `true`, `false`, `null`, `"s"`, `1`, `-1`, `1.5`}
	for _, js := range values {
		doc, _ := parseODForTest(t, js, 0)
		v := doc.Root()
		type call struct {
			name string
			fn   func() error
		}
		calls := []call{
			{"bool", func() error { _, e := v.Bool(); return e }},
			{"int64", func() error { _, e := v.Int64(); return e }},
			{"uint64", func() error { _, e := v.Uint64(); return e }},
			{"float64", func() error { _, e := v.Float64(); return e }},
			{"string", func() error { _, e := v.String(); return e }},
		}
		for _, c := range calls {
			shouldFail := true
			switch c.name {
			case "bool":
				shouldFail = js != `true` && js != `false`
			case "int64":
				shouldFail = js == `[]` || js == `{}` || js == `true` ||
					js == `false` || js == `null` || js == `"s"` || js == `1.5`
			case "uint64":
				shouldFail = js == `-1` || js == `[]` || js == `{}` || js == `true` ||
					js == `false` || js == `null` || js == `"s"` || js == `1.5`
			case "float64":
				shouldFail = js != `1` && js != `-1` && js != `1.5`
			case "string":
				shouldFail = js != `"s"`
			}
			err := c.fn()
			if shouldFail {
				if err == nil || sj.CodeOf(err) != sj.CodeIncorrectType {
					t.Fatalf("%s.%s on %s: err=%v want incorrect type",
						c.name, js, js, err)
				}
			} else if err != nil {
				t.Fatalf("%s.%s on %s: unexpected err=%v", c.name, js, js, err)
			}
		}
	}

	for _, tc := range []struct {
		json string
		call func(*Document) error
	}{
		{`"x" trailing`, func(d *Document) error { _, e := d.String(); return e }},
		{`1 trailing`, func(d *Document) error { _, e := d.Int64(); return e }},
		{`true trailing`, func(d *Document) error { _, e := d.Bool(); return e }},
		{`null trailing`, func(d *Document) error { _, e := d.IsNull(); return e }},
	} {
		doc, _ := parseODForTest(t, tc.json, 0)
		if err := tc.call(doc); sj.CodeOf(err) != sj.CodeTrailingContent {
			t.Errorf("%q getter err=%v want trailing content", tc.json, err)
		}
	}
	for _, bad := range []string{"nully", "nul", "null_"} {
		doc, _ := parseODForTest(t, bad, 0)
		if _, err := doc.IsNull(); sj.CodeOf(err) != sj.CodeIncorrectType {
			t.Errorf("%q IsNull err=%v want incorrect type", bad, err)
		}
	}
}

func TestODAtomAndStringAccessors(t *testing.T) {
	doc, _ := parseODForTest(t, "true", 0)
	if got, err := doc.Bool(); err != nil || !got {
		t.Fatalf("true = %v, %v", got, err)
	}
	doc, _ = parseODForTest(t, "false", 0)
	if got, err := doc.Bool(); err != nil || got {
		t.Fatalf("false = %v, %v", got, err)
	}
	for _, bad := range []string{"truex", "true_", `true"x"`} {
		doc, _ = parseODForTest(t, bad, 0)
		if _, err := doc.Root().Bool(); sj.CodeOf(err) != sj.CodeTAtom {
			t.Fatalf("%q Bool err = %v, want t-atom", bad, err)
		}
	}
	for _, bad := range []string{"falsex", "false_"} {
		doc, _ = parseODForTest(t, bad, 0)
		if _, err := doc.Root().Bool(); sj.CodeOf(err) != sj.CodeFAtom {
			t.Fatalf("%q Bool err = %v, want f-atom", bad, err)
		}
	}
	doc, _ = parseODForTest(t, "null", 0)
	if got, err := doc.IsNull(); err != nil || !got {
		t.Fatalf("null = %v, %v", got, err)
	}
	doc, _ = parseODForTest(t, "false", 0)
	if got, err := doc.Root().IsNull(); err != nil || got {
		t.Fatalf("false IsNull = %v, %v", got, err)
	}

	strTests := []struct {
		input string
		want  string
	}{
		{`""`, ""},
		{`"plain"`, "plain"},
		{`"a\nb\t\"c\\d"`, "a\nb\t\"c\\d"},
		{`"\u00e9\ud83d\ude00"`, "é😀"},
		{`"café 😀"`, "café 😀"},
	}
	for _, tt := range strTests {
		doc, _ := parseODForTest(t, tt.input, 0)
		if got, err := doc.Root().String(); err != nil || got != tt.want {
			t.Fatalf("String(%s) = %q, %v; want %q", tt.input, got, err, tt.want)
		}
		doc, _ = parseODForTest(t, tt.input, 0)
		gotBytes, err := doc.Root().StringBytes()
		if err != nil || string(gotBytes) != tt.want {
			t.Fatalf("StringBytes(%s) = %q, %v; want %q",
				tt.input, gotBytes, err, tt.want)
		}
	}
	doc, _ = parseODForTest(t, `"a\qb"`, 0)
	if _, err := doc.Root().String(); sj.CodeOf(err) != sj.CodeString {
		t.Fatalf("bad escape err = %v, want string error", err)
	}
	doc, _ = parseODForTest(t, `"\ud800"`, 0)
	if _, err := doc.Root().String(); sj.CodeOf(err) != sj.CodeString {
		t.Fatalf("lone surrogate err = %v, want string error", err)
	}
	// Escaped StringBytes views from one document must not overwrite each other.
	// Input is `"a\nb" "c\td"`.
	_, it := parseODForTest(t, `"a\nb" "c\td"`, 0)
	original := string(append([]byte(nil), it.b...))
	var quotes []int
	for i := range it.idxLen {
		if it.byteAt(i) == '"' {
			quotes = append(quotes, i)
		}
	}
	if len(quotes) < 4 {
		t.Fatalf("quote indexes = %v", quotes)
	}
	b1, err := (Value{it: it, start: quotes[0]}).StringBytes()
	if err != nil {
		t.Fatal(err)
	}
	b2, err := (Value{it: it, start: quotes[2]}).StringBytes()
	if err != nil {
		t.Fatal(err)
	}
	if string(b1) != "a\nb" || string(b2) != "c\td" {
		t.Fatalf("StringBytes aliasing: first=%q second=%q", b1, b2)
	}
	if string(it.b) != original {
		t.Fatal("StringBytes mutated input")
	}
	doc, _ = parseODForTest(t, `"x"`, 0)
	if got, err := doc.Root().IsString(); err != nil || !got {
		t.Fatalf("IsString = %v, %v", got, err)
	}
	doc, it = parseODForTest(t, `"hello"`, 0)
	if _, err := doc.Root().String(); err != nil || it.pos != 2 {
		t.Fatalf("String cursor = %d, err=%v", it.pos, err)
	}
	doc, it = parseODForTest(t, `"hello"`, 0)
	if _, err := doc.Root().StringBytes(); err != nil || it.pos != 2 {
		t.Fatalf("StringBytes cursor = %d, err=%v", it.pos, err)
	}
	doc, it = parseODForTest(t, `"hello" 4`, 0)
	if _, err := doc.Root().String(); err != nil {
		t.Fatal(err)
	}
	if it.pos != 2 || it.at(it.pos) != 8 || it.byteAt(it.pos) != '4' {
		t.Fatalf("String cursor with following token: pos=%d at=%d byte=%q",
			it.pos, it.at(it.pos), it.byteAt(it.pos))
	}
	doc, it = parseODForTest(t, `"42" 7`, 0)
	if _, err := doc.Root().Int64InString(); err != nil {
		t.Fatal(err)
	}
	if it.pos != 2 || it.at(it.pos) != 5 || it.byteAt(it.pos) != '7' {
		t.Fatalf("Int64InString cursor with following token: pos=%d at=%d byte=%q",
			it.pos, it.at(it.pos), it.byteAt(it.pos))
	}
}

func TestODNumberAccessorsAndPredicates(t *testing.T) {
	type numberCase struct {
		json    string
		kind    NumKind
		i64     int64
		u64     uint64
		f64     float64
		isNeg   bool
		isInt   bool
		wantErr sj.Code
	}
	cases := []numberCase{
		{"0", NumInt64, 0, 0, 0, false, true, sj.CodeOK},
		{"-0", NumInt64, 0, 0, 0, true, true, sj.CodeOK},
		{"42", NumInt64, 42, 42, 42, false, true, sj.CodeOK},
		{"-42", NumInt64, -42, 0, -42, true, true, sj.CodeOK},
		{"9223372036854775807", NumInt64, math.MaxInt64, math.MaxInt64,
			float64(math.MaxInt64), false, true, sj.CodeOK},
		{"-9223372036854775808", NumInt64, math.MinInt64, 0,
			float64(math.MinInt64), true, true, sj.CodeOK},
		{"9223372036854775808", NumUint64, 0, 9223372036854775808,
			9223372036854775808, false, true, sj.CodeOK},
		{"18446744073709551615", NumUint64, 0, math.MaxUint64,
			float64(math.MaxUint64), false, true, sj.CodeOK},
		{"1.5", NumFloat64, 1, 1, 1.5, false, false, sj.CodeOK},
		{"-1.5e3", NumFloat64, 0, 0, -1500, true, false, sj.CodeOK},
		{"-0.0", NumFloat64, 0, 0, math.Copysign(0, -1), true, false, sj.CodeOK},
		{"18446744073709551616", NumBigInt, 0, 0, 0, false, true,
			sj.CodeNumberOutOfRange},
	}
	for _, tc := range cases {
		doc, _ := parseODForTest(t, tc.json, 0)
		v := doc.Root()
		if got := v.IsNegative(); got != tc.isNeg {
			t.Errorf("%s IsNegative = %v, want %v", tc.json, got, tc.isNeg)
		}
		if got, err := v.IsInteger(); err != nil || got != tc.isInt {
			t.Errorf("%s IsInteger = %v, %v; want %v", tc.json, got, err, tc.isInt)
		}
		kind, err := v.NumberType()
		if err != nil || kind != tc.kind {
			t.Errorf("%s NumberType = %v, %v; want %v", tc.json, kind, err, tc.kind)
		}
		if tc.wantErr != sj.CodeOK {
			if _, err := v.Number(); sj.CodeOf(err) != tc.wantErr {
				t.Errorf("%s Number err=%v want %v", tc.json, err, tc.wantErr)
			}
			continue
		}
		num, err := v.Number()
		if err != nil || num.Kind != tc.kind {
			t.Fatalf("%s Number = %+v, %v; want kind %v", tc.json, num, err, tc.kind)
		}
		switch tc.kind {
		case NumInt64:
			if num.I64 != tc.i64 {
				t.Errorf("%s I64 = %d, want %d", tc.json, num.I64, tc.i64)
			}
		case NumUint64:
			if num.U64 != tc.u64 {
				t.Errorf("%s U64 = %d, want %d", tc.json, num.U64, tc.u64)
			}
		case NumFloat64:
			if math.Float64bits(num.F64) != math.Float64bits(tc.f64) {
				t.Errorf("%s F64 = %v, want %v", tc.json, num.F64, tc.f64)
			}
		}
	}
	// Repeated getters from fresh values.
	for _, tc := range cases {
		if tc.wantErr != sj.CodeOK || tc.kind == NumBigInt {
			continue
		}
		doc, _ := parseODForTest(t, tc.json, 0)
		f, err := doc.Root().Float64()
		if err != nil || math.Float64bits(f) != math.Float64bits(tc.f64) {
			t.Errorf("%s Float64 = %v, %v; want %v", tc.json, f, err, tc.f64)
		}
	}
}

func TestODNarrowingAndFloat32(t *testing.T) {
	doc, _ := parseODForTest(t, "255", 0)
	if got, err := doc.Root().Uint8(); err != nil || got != 255 {
		t.Fatalf("Uint8(255) = %d, %v", got, err)
	}
	doc, _ = parseODForTest(t, "-128", 0)
	if got, err := doc.Root().Int8(); err != nil || got != -128 {
		t.Fatalf("Int8(-128) = %d, %v", got, err)
	}
	doc, _ = parseODForTest(t, "4294967295", 0)
	if got, err := doc.Root().Uint32(); err != nil || got != 4294967295 {
		t.Fatalf("Uint32(max) = %d, %v", got, err)
	}
	doc, _ = parseODForTest(t, "-2147483648", 0)
	if got, err := doc.Root().Int32(); err != nil || got != -2147483648 {
		t.Fatalf("Int32(min) = %d, %v", got, err)
	}
	for _, tc := range []struct {
		json string
		code sj.Code
		call func(Value) error
	}{
		{"256", sj.CodeNumberOutOfRange, func(v Value) error { _, e := v.Uint8(); return e }},
		{"-1", sj.CodeNumberOutOfRange, func(v Value) error { _, e := v.Uint32(); return e }},
		{"128", sj.CodeNumberOutOfRange, func(v Value) error { _, e := v.Int8(); return e }},
		{"4294967296", sj.CodeNumberOutOfRange, func(v Value) error {
			_, e := v.Uint32()
			return e
		}},
		{"2147483648", sj.CodeNumberOutOfRange, func(v Value) error {
			_, e := v.Int32()
			return e
		}},
		{"1.0", sj.CodeIncorrectType, func(v Value) error { _, e := v.Int32(); return e }},
		{`"5"`, sj.CodeIncorrectType, func(v Value) error { _, e := v.Int16(); return e }},
	} {
		doc, _ := parseODForTest(t, tc.json, 0)
		if err := tc.call(doc.Root()); sj.CodeOf(err) != tc.code {
			t.Errorf("%s err=%v want %v", tc.json, err, tc.code)
		}
	}
	for _, tok := range []string{
		"1.5", "3.4028234663852886e38", "1e-45", "0.1",
		"-2.5e-10", "123456789",
	} {
		want, err := strconv.ParseFloat(tok, 32)
		if err != nil {
			t.Fatal(err)
		}
		doc, _ := parseODForTest(t, tok, 0)
		got, err := doc.Root().Float32()
		if err != nil || math.Float32bits(got) != math.Float32bits(float32(want)) {
			t.Fatalf("Float32(%s) = %v, %v; want %v", tok, got, err, want)
		}
	}
	doc, _ = parseODForTest(t, "3.5e38", 0)
	if _, err := doc.Root().Float32(); sj.CodeOf(err) != sj.CodeNumberOutOfRange {
		t.Fatalf("Float32 overflow err=%v", err)
	}
	for _, tok := range []string{"16777216", "16777217", "16777218"} {
		want, _ := strconv.ParseFloat(tok, 32)
		doc, _ = parseODForTest(t, tok, 0)
		got, err := doc.Root().Float32()
		if err != nil || math.Float32bits(got) != math.Float32bits(float32(want)) {
			t.Fatalf("Float32(%s) = %v, %v; want %v", tok, got, err, want)
		}
	}
	for bits := uint32(1); bits < 4096; bits++ {
		f := math.Float32frombits(bits)
		tok := strconv.FormatFloat(float64(f), 'g', -1, 32)
		doc, _ = parseODForTest(t, tok, 0)
		got, err := doc.Root().Float32()
		if err != nil || math.Float32bits(got) != bits {
			t.Fatalf("subnormal %08x via %s got %08x err=%v",
				bits, tok, math.Float32bits(got), err)
		}
	}
}

func TestODNumberInString(t *testing.T) {
	for _, tc := range []struct {
		json string
		want int64
	}{
		{`"42"`, 42},
		{`"4\u0032"`, 42},
		{`"-7"`, -7},
		{`"1\u0032\u0033"`, 123},
	} {
		doc, it := parseODForTest(t, tc.json, 0)
		got, err := doc.Root().Int64InString()
		if err != nil || got != tc.want {
			t.Errorf("Int64InString(%s) = %d, %v; want %d",
				tc.json, got, err, tc.want)
		}
		if it.pos != 2 {
			t.Errorf("Int64InString(%s) cursor = %d, want 2", tc.json, it.pos)
		}
		doc, it = parseODForTest(t, tc.json, 0)
		if got, err := doc.Int64InString(); err != nil || got != tc.want {
			t.Errorf("Document.Int64InString(%s) = %d, %v", tc.json, got, err)
		}
		if it.pos != it.count() {
			t.Errorf("Document.Int64InString(%s) cursor = %d, want %d",
				tc.json, it.pos, it.count())
		}
	}
	doc, _ := parseODForTest(t, `"18446744073709551615"`, 0)
	if got, err := doc.Root().Uint64InString(); err != nil || got != math.MaxUint64 {
		t.Fatalf("Uint64InString = %d, %v", got, err)
	}
	doc, _ = parseODForTest(t, `"1.5"`, 0)
	if got, err := doc.Root().Float64InString(); err != nil || got != 1.5 {
		t.Fatalf("Float64InString = %v, %v", got, err)
	}
	for _, bad := range []string{`"4\u003x"`, `"12x"`, `"x"`, `""`} {
		doc, _ = parseODForTest(t, bad, 0)
		if _, err := doc.Root().Int64InString(); err == nil {
			t.Errorf("Int64InString(%s): expected error", bad)
		}
	}
	// Old port parity: in-string overflow reports the internal bigint error.
	doc, _ = parseODForTest(t, `"18446744073709551616"`, 0)
	_, bigErr := doc.Root().Int64InString()
	if sj.CodeOf(bigErr) != sj.CodeBigint {
		t.Errorf("Int64InString bigint err = %v, want bigint", bigErr)
	}
	if e, ok := errors.AsType[*sj.Error](bigErr); ok && e.Offset != 0 {
		t.Errorf("Int64InString bigint offset = %d, want 0", e.Offset)
	}
	doc, _ = parseODForTest(t, `"1.5"`, 0)
	if got, err := doc.Float64InString(); err != nil || got != 1.5 {
		t.Fatalf("Document.Float64InString = %v, %v", got, err)
	}
	doc, _ = parseODForTest(t, `"42"`, 0)
	if got, err := doc.NumberInString(); err != nil || got.Kind != NumInt64 || got.I64 != 42 {
		t.Fatalf("Document.NumberInString = %+v, %v", got, err)
	}
}

func TestODScalarDocumentDelegates(t *testing.T) {
	doc, _ := parseODForTest(t, "2.5", 0)
	if f, err := doc.Float32(); err != nil || f != 2.5 {
		t.Fatalf("Document.Float32 = %v, %v", f, err)
	}
	doc, _ = parseODForTest(t, `"hello"`, 0)
	if s, err := doc.String(); err != nil || s != "hello" {
		t.Fatalf("Document.String = %q, %v", s, err)
	}
	doc, _ = parseODForTest(t, "42", 0)
	if n, err := doc.Int64(); err != nil || n != 42 {
		t.Fatalf("Document.Int64 = %d, %v", n, err)
	}
	if got := doc.IsNegative(); got {
		t.Fatal("Document.IsNegative = true")
	}
	if got, err := doc.IsInteger(); err != nil || !got {
		t.Fatalf("Document.IsInteger = %v, %v", got, err)
	}
	if kind, err := doc.NumberType(); err != nil || kind != NumInt64 {
		t.Fatalf("Document.NumberType = %v, %v", kind, err)
	}
}

func TestODScalarAccessorAllocations(t *testing.T) {
	_, it := parseODForTest(t, `"a\nb"`, 0)
	it.viewScratch = make([]byte, 0, 64)
	allocs := testing.AllocsPerRun(1, func() {
		if _, err := (Value{it: it, start: 0}).StringBytes(); err != nil {
			t.Fatal(err)
		}
	})
	if allocs != 0 {
		t.Fatalf("pre-grown escaped StringBytes allocations = %.2f, want 0", allocs)
	}
	_, it = parseODForTest(t, `123456789`, 0)
	if _, err := (Value{it: it, start: 0}).Int64(); err != nil {
		t.Fatal(err)
	}
	allocs = testing.AllocsPerRun(1, func() {
		if _, err := (Value{it: it, start: 0}).Int64(); err != nil {
			t.Fatal(err)
		}
	})
	if allocs != 0 {
		t.Fatalf("warm Int64 allocations = %.2f, want 0", allocs)
	}
}

func TestODSkipValueErrorsAndDepth(t *testing.T) {
	doc, it := parseODForTest(t, `{"a":{"b":1}}`, 1)
	if _, err := doc.Root().skipValue(0); sj.CodeOf(err) != sj.CodeDepth {
		t.Fatalf("skip depth err = %v, want depth", err)
	}
	if !it.isDead() {
		t.Fatal("depth error did not mark iterator dead")
	}
	doc, it = parseODForTest(t, `{`, 0)
	if _, err := doc.Root().skipValue(0); sj.CodeOf(err) != sj.CodeIncompleteArrayOrObject {
		t.Fatalf("incomplete skip err = %v", err)
	}
	if !it.isDead() {
		t.Fatal("incomplete error did not mark iterator dead")
	}
	b := []byte(`"abc`)
	var it2 iterator
	it2.reset(b, len(b), []uint32{0, uint32(len(b)), uint32(len(b))}, 0)
	v := Value{it: &it2, start: 0}
	if _, err := v.skipValue(0); sj.CodeOf(err) != sj.CodeUnclosedString {
		t.Fatalf("unclosed string skip err = %v", err)
	}
}
