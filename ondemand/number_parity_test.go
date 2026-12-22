//nolint:lll // Verbatim C++ JSON inputs and long test tables.
package ondemand_test

import (
	"math"
	"strconv"
	"strings"
	"testing"

	"github.com/sleepingeight/sj"
	"github.com/sleepingeight/sj/ondemand"
)

// This file mirrors tests/ondemand/ondemand_number_tests.cpp. C++ result
// wrappers, exceptions, and the document_reference / compile-time accessor
// matrix collapse to Go's (value, error) methods.

func numberDoc(t *testing.T, s string) (*ondemand.Document, *ondemand.Parser) {
	t.Helper()
	p := new(ondemand.Parser)
	doc, err := p.Iterate([]byte(s))
	if err != nil {
		t.Fatalf("Iterate(%q): %v", s, err)
	}
	return doc, p
}

func requireNumberCode(t *testing.T, err error, want sj.Code, label string) {
	t.Helper()
	if code := sj.CodeOf(err); code != want {
		t.Fatalf("%s error = %v (code %v), want %v", label, err, code, want)
	}
}

func TestOnDemandNumberSmallIntegersParity(t *testing.T) {
	p := new(ondemand.Parser)
	for m := 10; m < 20; m++ {
		for i := int64(-1024); i < 1024; i++ {
			doc, err := p.Iterate([]byte(strconv.FormatInt(i, 10)))
			if err != nil {
				t.Fatalf("%d: %v", i, err)
			}
			got, err := doc.Int64()
			if err != nil || got != i {
				t.Fatalf("Int64 = %d, %v; want %d", got, err, i)
			}
		}
	}
}

func TestOnDemandNumberIssue2570Parity(t *testing.T) {
	doc, _ := numberDoc(t, `[44.411101, 8.908021]`)
	arr, err := doc.Root().Array()
	if err != nil {
		t.Fatal(err)
	}
	want := []float64{44.411101, 8.908021}
	for i, expected := range want {
		val, ok, err := arr.Next()
		if err != nil || !ok {
			t.Fatalf("Next = %v, %v", ok, err)
		}
		got, err := val.Float64()
		if err != nil || got != expected {
			t.Fatalf("value[%d] = %v, %v; want %v", i, got, err, expected)
		}
	}
}

func TestOnDemandNumberPowersOfTwoParity(t *testing.T) {
	p := new(ondemand.Parser)
	for i := -1075; i < 1024; i++ {
		expected := math.Pow(2, float64(i))
		token := strconv.FormatFloat(expected, 'e', 16, 64)
		doc, err := p.Iterate([]byte(token))
		if err != nil {
			t.Fatalf("2^%d token %q: %v", i, token, err)
		}
		got, err := doc.Float64()
		if err != nil || got != expected {
			t.Fatalf("2^%d: %q parsed to %v, %v; want %v", i, token, got, err, expected)
		}
	}
}

func TestOnDemandNumberPowersOfTenParity(t *testing.T) {
	p := new(ondemand.Parser)
	for i := -10000; i <= 308; i++ {
		token := "1e" + strconv.Itoa(i)
		// The C++ table holds correctly rounded decimal powers of ten. Go's
		// math.Pow is not correctly rounded, so parse the token instead.
		expected, _ := strconv.ParseFloat(token, 64)
		doc, err := p.Iterate([]byte(token))
		if err != nil {
			t.Fatalf("%s: %v", token, err)
		}
		got, err := doc.Float64()
		if err != nil || got != expected {
			t.Fatalf("%s parsed to %v, %v; want %v", token, got, err, expected)
		}
	}
}

func TestOnDemandNumberIssue1898Parity(t *testing.T) {
	doc, _ := numberDoc(t, "-1e-999")
	got, err := doc.Float64()
	if err != nil {
		t.Fatal(err)
	}
	if !math.Signbit(got) || got != 0 {
		t.Fatalf("value = %v, want negative zero", got)
	}
}

func TestOnDemandNumberTypesParity(t *testing.T) {
	json := `[1.0, 3, 1, 3.1415,-13231232,9999999999999999999,-9223372036854775807,-9223372036854775808,12345678901234567890123]`
	expectedTypes := []ondemand.NumKind{
		ondemand.NumFloat64, ondemand.NumInt64, ondemand.NumInt64,
		ondemand.NumFloat64, ondemand.NumInt64, ondemand.NumUint64,
		ondemand.NumInt64, ondemand.NumInt64, ondemand.NumBigInt,
	}
	isNegative := []bool{false, false, false, false, true, false, true, true, false}
	isInteger := []bool{false, true, true, false, true, true, true, true, true}

	doc, _ := numberDoc(t, json)
	arr, err := doc.Root().Array()
	if err != nil {
		t.Fatal(err)
	}
	counter := 0
	for {
		val, ok, err := arr.Next()
		if err != nil {
			t.Fatal(err)
		}
		if !ok {
			break
		}
		kind, err := val.NumberType()
		if err != nil {
			t.Fatalf("[%d] NumberType: %v", counter, err)
		}
		if kind != expectedTypes[counter] {
			t.Fatalf("[%d] kind = %v, want %v", counter, kind, expectedTypes[counter])
		}
		integer, err := val.IsInteger()
		if err != nil {
			t.Fatalf("[%d] IsInteger: %v", counter, err)
		}
		num, numErr := val.Number()
		if counter == 8 {
			if numErr == nil || kind != ondemand.NumBigInt {
				t.Fatalf("[%d] Number = %+v, %v; want bigint error", counter, num, numErr)
			}
		} else {
			if numErr != nil {
				t.Fatalf("[%d] Number: %v", counter, numErr)
			}
			if num.Kind != expectedTypes[counter] {
				t.Fatalf(
					"[%d] Number kind = %v, want %v",
					counter,
					num.Kind,
					expectedTypes[counter],
				)
			}
		}
		if integer != isInteger[counter] {
			t.Fatalf("[%d] IsInteger = %v, want %v", counter, integer, isInteger[counter])
		}
		if val.IsNegative() != isNegative[counter] {
			t.Fatalf(
				"[%d] IsNegative = %v, want %v",
				counter,
				val.IsNegative(),
				isNegative[counter],
			)
		}
		switch kind {
		case ondemand.NumInt64:
			if _, err := num.Int64(); err != nil {
				t.Fatalf("[%d] Int64: %v", counter, err)
			}
		case ondemand.NumUint64:
			if _, err := num.Uint64(); err != nil {
				t.Fatalf("[%d] Uint64: %v", counter, err)
			}
		case ondemand.NumFloat64:
			if !num.IsFloat() {
				t.Fatalf("[%d] float number reported non-float", counter)
			}
		}
		switch counter {
		case 0:
			if num.Float64() != 1.0 {
				t.Fatalf("float value = %v", num.Float64())
			}
		case 1:
			if v, _ := num.Int64(); v != 3 {
				t.Fatalf("int value = %v", v)
			}
		case 2:
			if v, _ := num.Int64(); v != 1 {
				t.Fatalf("int value = %v", v)
			}
		case 3:
			if num.Float64() != 3.1415 {
				t.Fatalf("float value = %v", num.Float64())
			}
		case 4:
			if v, _ := num.Int64(); v != -13231232 {
				t.Fatalf("int value = %v", v)
			}
		case 5:
			if v, _ := num.Uint64(); v != 9999999999999999999 {
				t.Fatalf("uint value = %v", v)
			}
		case 8:
			raw, err := val.RawJSONToken()
			if err != nil || string(raw) != "12345678901234567890123" {
				t.Fatalf("raw = %q, %v", raw, err)
			}
		}
		counter++
	}
	if counter != len(expectedTypes) {
		t.Fatalf("values = %d, want %d", counter, len(expectedTypes))
	}
}

func TestOnDemandNumberIssue2099Parity(t *testing.T) {
	doc, _ := numberDoc(t, "1000000000.000000001")
	num, err := doc.Root().Number()
	if err != nil {
		t.Fatal(err)
	}
	if num.Kind != ondemand.NumFloat64 {
		t.Fatalf("kind = %v, want float", num.Kind)
	}
	if got := num.Float64(); got != 1e9 {
		t.Fatalf("value = %v, want 1e9", got)
	}
}

func TestOnDemandNumberMinusZeroParity(t *testing.T) {
	// SIMDJSON_MINUS_ZERO_AS_FLOAT is off by default in C++.
	doc, _ := numberDoc(t, "-0")
	num, err := doc.Root().Number()
	if err != nil {
		t.Fatal(err)
	}
	if num.Kind != ondemand.NumInt64 {
		t.Fatalf("kind = %v, want signed integer", num.Kind)
	}
	kind, err := doc.NumberType()
	if err != nil || kind != ondemand.NumInt64 {
		t.Fatalf("NumberType = %v, %v", kind, err)
	}
}

func TestOnDemandNumberIssue1878Parity(t *testing.T) {
	bad := []byte{'_', '%', 'z', '&', '\\', '/', '*'}
	structural := []byte{'[', ']', '{', '}', ',', ' '}
	getters := map[string]func(*ondemand.Document) error{
		"int64":  func(d *ondemand.Document) error { _, err := d.Int64(); return err },
		"uint64": func(d *ondemand.Document) error { _, err := d.Uint64(); return err },
		"double": func(d *ondemand.Document) error { _, err := d.Float64(); return err },
		"number": func(d *ondemand.Document) error { _, err := d.Root().Number(); return err },
	}
	p := new(ondemand.Parser)
	for name, get := range getters {
		for _, ch := range bad {
			input := []byte("123_abc")
			input[3] = ch
			doc, err := p.Iterate(input)
			if err != nil {
				t.Fatalf("%s %q: %v", name, ch, err)
			}
			requireNumberCode(t, get(doc), sj.CodeNumber, name+" "+string(ch))
		}
		for _, ch := range structural {
			input := []byte("123_abc")
			input[3] = ch
			doc, err := p.Iterate(input)
			if err != nil {
				t.Fatalf("%s %q: %v", name, ch, err)
			}
			requireNumberCode(t, get(doc), sj.CodeTrailingContent, name+" "+string(ch))
		}
	}
}

func TestOnDemandNumberRootAccessorsParity(t *testing.T) {
	doc, _ := numberDoc(t, "1.0")
	if doc.IsNegative() {
		t.Fatal("1.0 is negative")
	}
	if kind, err := doc.NumberType(); err != nil || kind != ondemand.NumFloat64 {
		t.Fatalf("NumberType = %v, %v", kind, err)
	}
	if integer, err := doc.IsInteger(); err != nil || integer {
		t.Fatalf("IsInteger = %v, %v", integer, err)
	}
	if num, err := doc.Root().Number(); err != nil || num.Float64() != 1.0 {
		t.Fatalf("Number = %+v, %v", num, err)
	}

	doc, _ = numberDoc(t, "-3.132321")
	if !doc.IsNegative() {
		t.Fatal("-3.132321 is not negative")
	}
	if kind, err := doc.NumberType(); err != nil || kind != ondemand.NumFloat64 {
		t.Fatalf("NumberType = %v, %v", kind, err)
	}
	if integer, err := doc.IsInteger(); err != nil || integer {
		t.Fatalf("IsInteger = %v, %v", integer, err)
	}
	if num, err := doc.Root().Number(); err != nil || num.Float64() != -3.132321 {
		t.Fatalf("Number = %+v, %v", num, err)
	}

	doc, _ = numberDoc(t, "1233")
	if doc.IsNegative() {
		t.Fatal("1233 is negative")
	}
	if kind, err := doc.NumberType(); err != nil || kind != ondemand.NumInt64 {
		t.Fatalf("NumberType = %v, %v", kind, err)
	}
	if integer, err := doc.IsInteger(); err != nil || !integer {
		t.Fatalf("IsInteger = %v, %v", integer, err)
	}
	num, err := doc.Root().Number()
	if err != nil || num.Kind != ondemand.NumInt64 {
		t.Fatalf("Number = %+v, %v", num, err)
	}
	if v, _ := num.Int64(); v != 1233 {
		t.Fatalf("int value = %d", v)
	}

	doc, _ = numberDoc(t, "9999999999999999999")
	if doc.IsNegative() {
		t.Fatal("big uint is negative")
	}
	if kind, err := doc.NumberType(); err != nil || kind != ondemand.NumUint64 {
		t.Fatalf("NumberType = %v, %v", kind, err)
	}
	if integer, err := doc.IsInteger(); err != nil || !integer {
		t.Fatalf("IsInteger = %v, %v", integer, err)
	}
	num, err = doc.Root().Number()
	if err != nil || num.Kind != ondemand.NumUint64 {
		t.Fatalf("Number = %+v, %v", num, err)
	}
	if v, _ := num.Uint64(); v != 9999999999999999999 {
		t.Fatalf("uint value = %d", v)
	}
}

func TestOnDemandNumberRegressionsParity(t *testing.T) {
	doc, _ := numberDoc(t, `{"score":0.8825149536132812}`)
	score, err := doc.FindField("score")
	if err != nil {
		t.Fatal(err)
	}
	if d, err := score.Float64(); err != nil || d != 0.8825149536132812 {
		t.Fatalf("score = %v, %v", d, err)
	}

	doc, _ = numberDoc(t, "-18446744073709551615")
	if _, err := doc.Int64(); sj.CodeOf(err) != sj.CodeIncorrectType {
		t.Fatalf("Int64 error = %v, want incorrect type", err)
	}

	doc, _ = numberDoc(t, "0.95000000000000000000")
	if d, err := doc.Float64(); err != nil || d != 0.95 {
		t.Fatalf("0.95... = %v, %v", d, err)
	}

	doc, _ = numberDoc(t, "09500000000000000000000000000000000000")
	if _, err := doc.Root().Number(); sj.CodeOf(err) != sj.CodeNumber {
		t.Fatalf("leading zero error = %v, want number", err)
	}
}

func TestOnDemandNumberBigIntegersParity(t *testing.T) {
	cases := []struct {
		json string
		raw  string
	}{
		{"18446744073709551616", "18446744073709551616"},
		{"-18446744073709551616", "-18446744073709551616"},
		{strings.Repeat("1", 2000), strings.Repeat("1", 2000)},
	}
	for _, tc := range cases {
		doc, _ := numberDoc(t, tc.json)
		if _, err := doc.Root().Number(); sj.CodeOf(err) != sj.CodeBigint {
			t.Fatalf("%.20s Number error = %v, want bigint", tc.json, err)
		}
		raw, err := doc.RawJSONToken()
		if err != nil || string(raw) != tc.raw {
			t.Fatalf("%.20s raw = %.20q, %v", tc.json, raw, err)
		}
	}
}

func TestOnDemandNumberInt32Uint32Parity(t *testing.T) {
	intCases := []struct {
		json string
		want int32
		err  sj.Code
	}{
		{"0", 0, 0}, {"42", 42, 0}, {"-1", -1, 0},
		{"2147483647", 2147483647, 0}, {"-2147483648", -2147483648, 0},
		{"2147483648", 0, sj.CodeNumberOutOfRange},
		{"-2147483649", 0, sj.CodeNumberOutOfRange},
		{"9999999999", 0, sj.CodeNumberOutOfRange},
	}
	for _, tc := range intCases {
		doc, _ := numberDoc(t, tc.json)
		got, err := doc.Int32()
		if tc.err != 0 {
			if sj.CodeOf(err) != tc.err {
				t.Fatalf("Int32(%s) error = %v, want %v", tc.json, err, tc.err)
			}
		} else if err != nil || got != tc.want {
			t.Fatalf("Int32(%s) = %d, %v", tc.json, got, err)
		}
	}
	doc, _ := numberDoc(t, `{"x": 42}`)
	field, err := doc.FindField("x")
	if err != nil {
		t.Fatal(err)
	}
	if got, err := field.Int32(); err != nil || got != 42 {
		t.Fatalf("field Int32 = %d, %v", got, err)
	}

	uintCases := []struct {
		json string
		want uint32
		err  sj.Code
	}{
		{"0", 0, 0}, {"42", 42, 0}, {"4294967295", 4294967295, 0},
		{"4294967296", 0, sj.CodeNumberOutOfRange},
		{"9999999999", 0, sj.CodeNumberOutOfRange},
		{"-1", 0, sj.CodeIncorrectType},
	}
	for _, tc := range uintCases {
		doc, _ := numberDoc(t, tc.json)
		got, err := doc.Uint32()
		if tc.err != 0 {
			if sj.CodeOf(err) != tc.err {
				t.Fatalf("Uint32(%s) error = %v, want %v", tc.json, err, tc.err)
			}
		} else if err != nil || got != tc.want {
			t.Fatalf("Uint32(%s) = %d, %v", tc.json, got, err)
		}
	}
}

func TestOnDemandNumberNarrowGettersParity(t *testing.T) {
	type narrowCase[T comparable] struct {
		json string
		want T
		code sj.Code
		get  func(*ondemand.Document) (T, error)
	}
	check := func(t *testing.T, tc narrowCase[uint16]) {
		t.Helper()
		doc, _ := numberDoc(t, tc.json)
		got, err := tc.get(doc)
		if tc.code != 0 {
			if sj.CodeOf(err) != tc.code {
				t.Fatalf("%s error = %v, want %v", tc.json, err, tc.code)
			}
		} else if err != nil || got != tc.want {
			t.Fatalf("%s = %d, %v; want %d", tc.json, got, err, tc.want)
		}
	}
	_ = check
	for _, tc := range []narrowCase[uint16]{
		{json: "0", want: 0, get: (*ondemand.Document).Uint16},
		{json: "42", want: 42, get: (*ondemand.Document).Uint16},
		{json: "65535", want: 65535, get: (*ondemand.Document).Uint16},
		{json: "65536", code: sj.CodeNumberOutOfRange, get: (*ondemand.Document).Uint16},
		{json: "4294967296", code: sj.CodeNumberOutOfRange, get: (*ondemand.Document).Uint16},
		{json: "18446744073709551615", code: sj.CodeNumberOutOfRange, get: (*ondemand.Document).Uint16},
		{json: "-1", code: sj.CodeIncorrectType, get: (*ondemand.Document).Uint16},
		{json: "1.0", code: sj.CodeIncorrectType, get: (*ondemand.Document).Uint16},
		{json: "1e2", code: sj.CodeIncorrectType, get: (*ondemand.Document).Uint16},
		{json: `"12"`, code: sj.CodeIncorrectType, get: (*ondemand.Document).Uint16},
		{json: "true", code: sj.CodeIncorrectType, get: (*ondemand.Document).Uint16},
		{json: "null", code: sj.CodeIncorrectType, get: (*ondemand.Document).Uint16},
		{json: "[1]", code: sj.CodeIncorrectType, get: (*ondemand.Document).Uint16},
		{json: "{}", code: sj.CodeIncorrectType, get: (*ondemand.Document).Uint16},
	} {
		check(t, tc)
	}

	int16Cases := []struct {
		json string
		want int16
		code sj.Code
	}{
		{"0", 0, 0}, {"-1", -1, 0}, {"32767", 32767, 0}, {"-32768", -32768, 0},
		{"32768", 0, sj.CodeNumberOutOfRange}, {"-32769", 0, sj.CodeNumberOutOfRange},
		{"65535", 0, sj.CodeNumberOutOfRange},
		{"9223372036854775807", 0, sj.CodeNumberOutOfRange},
		{"-9223372036854775808", 0, sj.CodeNumberOutOfRange},
	}
	for _, tc := range int16Cases {
		doc, _ := numberDoc(t, tc.json)
		got, err := doc.Int16()
		if tc.code != 0 {
			if sj.CodeOf(err) != tc.code {
				t.Fatalf("Int16(%s) error = %v, want %v", tc.json, err, tc.code)
			}
		} else if err != nil || got != tc.want {
			t.Fatalf("Int16(%s) = %d, %v", tc.json, got, err)
		}
	}

	uint8Cases := []struct {
		json string
		want uint8
		code sj.Code
	}{
		{"0", 0, 0}, {"42", 42, 0}, {"255", 255, 0},
		{"256", 0, sj.CodeNumberOutOfRange}, {"65536", 0, sj.CodeNumberOutOfRange},
		{"18446744073709551615", 0, sj.CodeNumberOutOfRange},
		{"-1", 0, sj.CodeIncorrectType},
	}
	for _, tc := range uint8Cases {
		doc, _ := numberDoc(t, tc.json)
		got, err := doc.Uint8()
		if tc.code != 0 {
			if sj.CodeOf(err) != tc.code {
				t.Fatalf("Uint8(%s) error = %v, want %v", tc.json, err, tc.code)
			}
		} else if err != nil || got != tc.want {
			t.Fatalf("Uint8(%s) = %d, %v", tc.json, got, err)
		}
	}

	int8Cases := []struct {
		json string
		want int8
		code sj.Code
	}{
		{"0", 0, 0}, {"-1", -1, 0}, {"127", 127, 0}, {"-128", -128, 0},
		{"128", 0, sj.CodeNumberOutOfRange}, {"-129", 0, sj.CodeNumberOutOfRange},
		{"255", 0, sj.CodeNumberOutOfRange},
		{"-9223372036854775808", 0, sj.CodeNumberOutOfRange},
	}
	for _, tc := range int8Cases {
		doc, _ := numberDoc(t, tc.json)
		got, err := doc.Int8()
		if tc.code != 0 {
			if sj.CodeOf(err) != tc.code {
				t.Fatalf("Int8(%s) error = %v, want %v", tc.json, err, tc.code)
			}
		} else if err != nil || got != tc.want {
			t.Fatalf("Int8(%s) = %d, %v", tc.json, got, err)
		}
	}
}

func TestOnDemandNumberRootScratchPaddingParity(t *testing.T) {
	for length := 1070; length <= 1090; length++ {
		text := "-0." + strings.Repeat("1", length-3)
		if len(text) != length {
			t.Fatalf("length = %d", len(text))
		}
		quoted := `"` + text + `"`

		doc, _ := numberDoc(t, text)
		v, err := doc.Float64()
		if err != nil && sj.CodeOf(err) != sj.CodeNumber {
			t.Fatalf("len %d Float64: %v", length, err)
		}
		if err == nil && !(v < 0 && v > -1) {
			t.Fatalf("len %d Float64 = %v", length, v)
		}

		doc, _ = numberDoc(t, text)
		if _, err := doc.Float32(); err != nil && sj.CodeOf(err) != sj.CodeNumber {
			t.Fatalf("len %d Float32: %v", length, err)
		}

		doc, _ = numberDoc(t, text)
		if _, err := doc.Root().Number(); err != nil && sj.CodeOf(err) != sj.CodeNumber {
			t.Fatalf("len %d Number: %v", length, err)
		}

		doc, _ = numberDoc(t, text)
		if _, err := doc.NumberType(); err != nil && sj.CodeOf(err) != sj.CodeNumber {
			t.Fatalf("len %d NumberType: %v", length, err)
		}

		doc, _ = numberDoc(t, quoted)
		if _, err := doc.Float64InString(); err != nil && sj.CodeOf(err) != sj.CodeNumber {
			t.Fatalf("len %d Float64InString: %v", length, err)
		}

	}
}

func TestOnDemandNumberRootTrailingWhitespaceParity(t *testing.T) {
	spaces := strings.Repeat(" ", 2000)
	json := "-42" + spaces
	quoted := `"42"` + spaces

	doc, _ := numberDoc(t, json)
	if i, err := doc.Int64(); err != nil || i != -42 {
		t.Fatalf("Int64 = %d, %v", i, err)
	}
	doc, _ = numberDoc(t, json)
	if d, err := doc.Float64(); err != nil || d != -42.0 {
		t.Fatalf("Float64 = %v, %v", d, err)
	}
	doc, _ = numberDoc(t, json)
	if integer, err := doc.IsInteger(); err != nil || !integer {
		t.Fatalf("IsInteger = %v, %v", integer, err)
	}
	doc, _ = numberDoc(t, json)
	if kind, err := doc.NumberType(); err != nil || kind != ondemand.NumInt64 {
		t.Fatalf("NumberType = %v, %v", kind, err)
	}
	doc, _ = numberDoc(t, json)
	if num, err := doc.Root().Number(); err != nil {
		t.Fatal(err)
	} else if v, _ := num.Int64(); v != -42 {
		t.Fatalf("Number = %d", v)
	}
	doc, _ = numberDoc(t, quoted)
	if u, err := doc.Uint64InString(); err != nil || u != 42 {
		t.Fatalf("Uint64InString = %d, %v", u, err)
	}

	// The whitespace between two stream documents counts the same way.
	p := new(ondemand.Parser)
	stream := p.IterateMany([]byte("1" + spaces + "2"))
	want := int64(1)
	for {
		doc, err := stream.Next()
		if err != nil {
			break
		}
		got, err := doc.Int64()
		if err != nil || got != want {
			t.Fatalf("stream value = %d, %v; want %d", got, err, want)
		}
		want++
	}
	if want != 3 {
		t.Fatalf("stream documents = %d, want 2", want-1)
	}
}

func TestOnDemandNumberStreamDelimitersParity(t *testing.T) {
	const gap = "                              " // 30 spaces
	longGap := strings.Repeat(" ", 2000)

	collectInts := func(t *testing.T, p *ondemand.Parser, input string, format ondemand.StreamFormat) []int64 {
		t.Helper()
		stream := p.IterateManyWithFormat([]byte(input), format)
		var out []int64
		for {
			doc, err := stream.Next()
			if err != nil {
				break
			}
			v, err := doc.Int64()
			if err != nil {
				t.Fatalf("%q: %v", input, err)
			}
			out = append(out, v)
		}
		return out
	}
	p := new(ondemand.Parser)
	for _, input := range []string{"1" + gap + ",2", "1,2"} {
		got := collectInts(t, p, input, ondemand.CommaDelimited)
		if len(got) != 2 || got[0] != 1 || got[1] != 2 {
			t.Fatalf("%q -> %v", input, got)
		}
	}

	stream := p.IterateManyWithFormat([]byte("-42"+longGap+",-1"), ondemand.CommaDelimited)
	var doubles []float64
	for {
		doc, err := stream.Next()
		if err != nil {
			break
		}
		d, err := doc.Float64()
		if err != nil {
			t.Fatal(err)
		}
		doubles = append(doubles, d)
	}
	if len(doubles) != 2 || doubles[0] != -42.0 || doubles[1] != -1.0 {
		t.Fatalf("doubles = %v", doubles)
	}

	stream = p.IterateManyWithFormat([]byte(`"18446744073709551615",1`), ondemand.CommaDelimited)
	i := 0
	for {
		doc, err := stream.Next()
		if err != nil {
			break
		}
		if i == 0 {
			if u, err := doc.Uint64InString(); err != nil || u != math.MaxUint64 {
				t.Fatalf("uint in string = %d, %v", u, err)
			}
		} else if v, err := doc.Int64(); err != nil || v != 1 {
			t.Fatalf("second = %d, %v", v, err)
		}
		i++
	}
	if i != 2 {
		t.Fatalf("documents = %d, want 2", i)
	}

	for _, input := range []string{"\x1e1" + gap + "\x1e2", "\x1e1\x1e" + gap + "2"} {
		got := collectInts(t, p, input, ondemand.JSONSequence)
		if len(got) != 2 || got[0] != 1 || got[1] != 2 {
			t.Fatalf("%q -> %v", input, got)
		}
	}

	stream = p.IterateManyWithFormat([]byte("\x1e-1.5\x1e"+gap+"2"), ondemand.JSONSequence)
	want := []float64{-1.5, 2.0}
	i = 0
	for {
		doc, err := stream.Next()
		if err != nil {
			break
		}
		d, err := doc.Float64()
		if err != nil || d != want[i] {
			t.Fatalf("double[%d] = %v, %v", i, d, err)
		}
		i++
	}
	if i != 2 {
		t.Fatalf("documents = %d, want 2", i)
	}
}

func TestOnDemandNumberRSAOutsideStreamParity(t *testing.T) {
	inputs := []string{"1\x1e", "-12\x1e ", "1.5\x1e", "7\x1e\x1e"}
	p := new(ondemand.Parser)
	for _, input := range inputs {
		doc, err := p.Iterate([]byte(input))
		if err != nil {
			// Go may reject the RS at iterate time instead of at the getter.
			// Either way RS is not a number separator outside a stream.
			continue
		}
		if _, err := doc.Int64(); err == nil {
			t.Fatalf("%q Int64 succeeded", input)
		}
		doc, _ = p.Iterate([]byte(input))
		if _, err := doc.Uint64(); err == nil {
			t.Fatalf("%q Uint64 succeeded", input)
		}
		doc, _ = p.Iterate([]byte(input))
		if _, err := doc.Float64(); err == nil {
			t.Fatalf("%q Float64 succeeded", input)
		}
		doc, _ = p.Iterate([]byte(input))
		if _, err := doc.Root().Number(); err == nil {
			t.Fatalf("%q Number succeeded", input)
		}
	}
}

func TestOnDemandNumberLongExponentsParity(t *testing.T) {
	check := func(number string, expected float64, wantErr sj.Code) {
		t.Helper()
		for _, form := range []struct {
			json   string
			inText bool
		}{
			{number, false}, {"[" + number + "]", false},
			{`"` + number + `"`, true}, {`["` + number + `"]`, true},
		} {
			doc, _ := numberDoc(t, form.json)
			if strings.HasPrefix(form.json, "[") {
				// C++ document::get_double() on an array is
				// INCORRECT_TYPE: the value under test is the element.
				v, err := doc.AtPointer("/0")
				if err != nil {
					t.Fatalf("%s element: %v", number, err)
				}
				if form.inText {
					got, err := v.Float64InString()
					if wantErr != 0 {
						if sj.CodeOf(err) != wantErr {
							t.Fatalf("%s Float64InString error = %v, want %v", number, err, wantErr)
						}
					} else if err != nil || got != expected {
						t.Fatalf("%s Float64InString = %v, %v; want %v", number, got, err, expected)
					}
					continue
				}
				got, err := v.Float64()
				if wantErr != 0 {
					if sj.CodeOf(err) != wantErr {
						t.Fatalf("%s Float64 error = %v, want %v", number, err, wantErr)
					}
				} else if err != nil || got != expected {
					t.Fatalf("%s Float64 = %v, %v; want %v", number, got, err, expected)
				}
				continue
			}
			if form.inText {
				got, err := doc.Float64InString()
				if wantErr != 0 {
					if sj.CodeOf(err) != wantErr {
						t.Fatalf("%s Float64InString error = %v, want %v", number, err, wantErr)
					}
				} else if err != nil || got != expected {
					t.Fatalf("%s Float64InString = %v, %v; want %v", number, got, err, expected)
				}
				continue
			}
			got, err := doc.Float64()
			if wantErr != 0 {
				if sj.CodeOf(err) != wantErr {
					t.Fatalf("%s Float64 error = %v, want %v", number, err, wantErr)
				}
			} else if err != nil || got != expected {
				t.Fatalf("%s Float64 = %v, %v; want %v", number, got, err, expected)
			}
		}
	}
	check("1e000000000000000000001", 10, 0)
	check("5E-0000000000000000000001", 0.5, 0)
	check("0e9999999999999999999999999999", 0, 0)
	check("-0e+99999999999999999999", math.Copysign(0, -1), 0)
	check("1.5e-99999999999999999999", 0, 0)
	// Still infinite, hence an error.
	check("1e99999999999999999999", 0, sj.CodeNumber)
}

func TestOnDemandNumberIntegerDigitCountsParity(t *testing.T) {
	p := new(ondemand.Parser)
	for _, pattern := range []string{"1234567890123456789", "9999999999999999999"} {
		var expected uint64
		for count := 1; count <= len(pattern); count++ {
			expected = expected*10 + uint64(pattern[count-1]-'0')
			digits := pattern[:count]

			doc, err := p.Iterate([]byte(digits))
			if err != nil {
				t.Fatal(err)
			}
			if u, err := doc.Uint64(); err != nil || u != expected {
				t.Fatalf("%s = %d, %v; want %d", digits, u, err, expected)
			}

			doc, err = p.Iterate([]byte("[" + digits + ",-" + digits + "]"))
			if err != nil {
				t.Fatal(err)
			}
			val, err := doc.AtPointer("/0")
			if err != nil {
				t.Fatal(err)
			}
			if u, err := val.Uint64(); err != nil || u != expected {
				t.Fatalf("%s uint = %d, %v", digits, u, err)
			}
			if count < 19 {
				val, err = doc.AtPointer("/0")
				if err != nil {
					t.Fatal(err)
				}
				if s, err := val.Int64(); err != nil || s != int64(expected) {
					t.Fatalf("%s int = %d, %v", digits, s, err)
				}
				val, err = doc.AtPointer("/1")
				if err != nil {
					t.Fatal(err)
				}
				if s, err := val.Int64(); err != nil || s != -int64(expected) {
					t.Fatalf("%s negative int = %d, %v", digits, s, err)
				}
			}
		}
	}

	for _, tc := range []struct {
		json string
		code sj.Code
	}{
		{"[-]", sj.CodeIncorrectType},
		{"[01]", sj.CodeNumber},
		{"[01234567]", sj.CodeNumber},
		{"[1234567.5]", sj.CodeIncorrectType},
		{"[12345678.5]", sj.CodeIncorrectType},
		{"[1234567e3]", sj.CodeIncorrectType},
		{"[12345678e3]", sj.CodeIncorrectType},
		{"[1234567a]", sj.CodeNumber},
		{"[12345678a]", sj.CodeNumber},
		{"[123456789012345a]", sj.CodeNumber},
		{"[1234567890123456a]", sj.CodeNumber},
		{"[12345678901234567a]", sj.CodeNumber},
		{"[1234567890123456.5]", sj.CodeIncorrectType},
		{"[123456789012345678901]", sj.CodeIncorrectType},
	} {
		doc, err := p.Iterate([]byte(tc.json))
		if err != nil {
			t.Fatalf("%s: %v", tc.json, err)
		}
		val, err := doc.AtPointer("/0")
		if err != nil {
			t.Fatalf("%s: %v", tc.json, err)
		}
		if _, err := val.Uint64(); sj.CodeOf(err) != tc.code {
			t.Fatalf("%s Uint64 error = %v, want %v", tc.json, err, tc.code)
		}
	}
}
