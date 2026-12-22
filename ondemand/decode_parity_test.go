package ondemand

import (
	"bytes"
	"errors"
	"io"
	"reflect"
	"strconv"
	"strings"
	"testing"

	"github.com/sleepingeight/sj"
)

func TestFromContainerErrorPropagation(t *testing.T) {
	// C++ bench_from late-error vector cases require From/Get/Decode to
	// return an error when an element fails; Range must not swallow it.
	if _, err := From[[]int64]([]byte(`[1,2,"x"]`)); err == nil {
		t.Error("From[[]int64] accepted invalid element")
	}
	if _, err := From[[]int64]([]byte(`[1,1.5]`)); err == nil {
		t.Error("From[[]int64] accepted float element")
	}
	if _, err := From[map[string]int]([]byte(`{"a":1,"b":"x"}`)); err == nil {
		t.Error("From[map[string]int] accepted invalid element")
	}
	type pair struct {
		A int `json:"a"`
		B int `json:"b"`
	}
	if _, err := From[pair]([]byte(`{"a":1,"b":"x"}`)); err == nil {
		t.Error("From[struct] accepted invalid field")
	}
}

func fromReference[T any](data []byte) (T, error) {
	var p Parser
	var zero T
	doc, err := p.Iterate(data)
	if err != nil {
		return zero, err
	}
	return Get[T](doc.v)
}

func sameFromError(a, b error) bool {
	if a == nil || b == nil {
		return a == nil && b == nil
	}
	return a.Error() == b.Error()
}

func checkFromParity[T any](t *testing.T, name string, inputs []string) {
	t.Helper()
	for _, in := range inputs {
		want, wantErr := fromReference[T]([]byte(in))
		got, gotErr := From[T]([]byte(in))
		if !sameFromError(gotErr, wantErr) {
			t.Errorf("%s From(%q) err=%v want %v", name, in, gotErr, wantErr)
			continue
		}
		if wantErr != nil {
			continue
		}
		if !reflect.DeepEqual(got, want) {
			t.Errorf("%s From(%q)=%#v want %#v", name, in, got, want)
		}
		padded := sj.Pad(in)
		pgot, pgotErr := FromPadded[T](padded)
		if pgotErr != nil {
			t.Errorf("%s FromPadded(%q) unexpected err %v", name, in, pgotErr)
			continue
		}
		if !reflect.DeepEqual(pgot, want) {
			t.Errorf("%s FromPadded(%q)=%#v want %#v", name, in, pgot, want)
		}
		var p Parser
		wgot, wgotErr := FromPaddedWithParser[T](&p, padded)
		if wgotErr != nil || !reflect.DeepEqual(wgot, want) {
			t.Errorf("%s FromPaddedWithParser(%q)=%#v,%v want %#v", name, in, wgot, wgotErr, want)
		}
	}
}

func TestFromFastPathParity(t *testing.T) {
	checkFromParity[int64](t, "int64", []string{
		"0", "-0", "1", "-1", " 42 ", "\n-1234567\t",
		"9223372036854775807", "-9223372036854775808",
		"9223372036854775808", "-9223372036854775809",
		"1.5", "1e2", "01", "-", "", " ", "1x", `"1"`, "true", "null",
	})
	checkFromParity[uint64](t, "uint64", []string{
		"0", "1", "18446744073709551615", "18446744073709551616",
		"-0", "-1", "1.0", "", "null",
	})
	checkFromParity[float64](t, "float64", []string{
		"0", "-0", "1", "3.141592653589793", "-123.25", "0.5", "-0.0",
		"1e10", "1.25e-3", "1.7976931348623157e308", "1e999", "01", "",
		"null", `"1"`,
	})
	checkFromParity[bool](t, "bool", []string{
		"true", "false", " true\n", "truex", "null", "1", "",
	})
	checkFromParity[string](t, "string", []string{
		`""`, `"abcdefghijklmnop"`, ` "x" `, `"abc\"def\nghi\u00e9jkl"`,
		"\"caf\xc3\xa9 na\xc3\xafve \xe2\x82\xac\"", `"a\uD83D\uDE00"`,
		`"a\uD800"`, `"bad\x01"`, `"unterminated`, `"\xff"`, "1", "null", "",
	})
	intInputs := []string{
		`[]`, `[1,2,3]`, ` [1, 2, 3] `, `[null,1]`, `[0,-0,-1]`,
		`[9223372036854775807]`, `[9223372036854775808]`, `[99999999999999999999]`,
		`[1.5]`, `[1e2]`, `[01]`, `[1,]`, `[,1]`, `[1,,2]`, `[1]x`, `[1`,
		`["x"]`, `[true]`, `[1 2]`, `null`, `1`,
	}
	checkFromParity[[]int64](t, "[]int64", intInputs)
	floatInputs := []string{
		`[]`, `[1,2.5,-3.25]`, ` [1, 2.5] `, `[null,1]`, `[-0.0,0.0]`,
		`[1e2]`, `[1.5e-3]`, `[01]`, `[1.]`, `[.5]`, `[1,]`, `[1,,2]`,
		`["x"]`, `[1x]`, `[1]x`, `null`,
	}
	checkFromParity[[]float64](t, "[]float64", floatInputs)
	stringInputs := []string{
		`[]`, `["a","b"]`, ` ["a", "b"] `, `[null,"a"]`, `["a\nb","c"]`,
		`["\u00e9","caf\xc3\xa9"]`, `["a\uD800"]`, `["bad\x01"]`,
		`["a",]`, `["a" "b"]`, `["a"`, `[1]`, `null`,
	}
	checkFromParity[[]string](t, "[]string", stringInputs)
}

func TestFromPaddedPaddingContract(t *testing.T) {
	if _, err := FromPadded[int64]([]byte("123")); sj.CodeOf(err) != sj.CodeInsufficientPadding {
		t.Errorf("FromPadded short input err=%v want insufficient padding", err)
	}
	if _, err := FromPaddedWithParser[int64](
		nil,
		[]byte("123"),
	); sj.CodeOf(
		err,
	) != sj.CodeInsufficientPadding {
		t.Errorf("FromPaddedWithParser short input err=%v want insufficient padding", err)
	}
	// BOM handling matches IteratePadded.
	padded := sj.Pad("\xef\xbb\xbf{\"ok\":true}")
	var p Parser
	v, err := FromPaddedWithParser[map[string]bool](&p, padded)
	if err != nil || !v["ok"] {
		t.Errorf("FromPaddedWithParser BOM = %v,%v", v, err)
	}
	// Results own their memory after reuse/mutation of the parser input.
	in := sj.Pad(`{"name":"abcdefghijklmnop","vals":[1,2,3]}`)
	type item struct {
		Name string  `json:"name"`
		Vals []int64 `json:"vals"`
	}
	var parser Parser
	first, err := FromPaddedWithParser[item](&parser, in)
	if err != nil {
		t.Fatal(err)
	}
	second, err := FromPaddedWithParser[[]int64](&parser, sj.Pad(`[9]`))
	if err != nil || len(second) != 1 || second[0] != 9 {
		t.Fatalf("second parse = %v,%v", second, err)
	}
	for i := range in {
		in[i] = 'x'
	}
	if first.Name != "abcdefghijklmnop" || len(first.Vals) != 3 || first.Vals[2] != 3 {
		t.Errorf("result aliases input: %+v", first)
	}
}

type decodeParityItem struct {
	Name   string  `json:"name"`
	Amount float64 `json:"amount"`
	Unit   string  `json:"unit,omitempty"`
	Skip   int     `json:"-"`
}

type decodeParityCustom int64

func (c *decodeParityCustom) UnmarshalJSONValue(v Value) error {
	n, err := v.Int64()
	if err != nil {
		return err
	}
	*c = decodeParityCustom(n + 1)
	return nil
}

type decodeParityMixed struct {
	Items   []decodeParityItem `json:"items"`
	Custom  decodeParityCustom `json:"custom"`
	Raw     RawMessage         `json:"raw"`
	Pointer *int64             `json:"ptr"`
	Any     any                `json:"any"`
	Bytes   []byte             `json:"bytes"`
}

func TestDecodeFastPathsAndCustomization(t *testing.T) {
	data := `{"items":[{"name":"caf\u00e9","amount":1.5,"unit":"g","unknown":{"x":[1,2]}},` +
		`{"n\u0061me":"dup","name":"last","amount":null,"Skip":7},null],` +
		`"custom":41,"raw":{"a":[1,2]},"ptr":7,"any":[true,null],"bytes":"hi"}`
	padded := sj.Pad(data)
	var parser Parser
	var doc Document
	if _, err := parser.IterateIntoPadded(&doc, padded); err != nil {
		t.Fatal(err)
	}
	var out decodeParityMixed
	if err := Decode(doc.Root(), &out); err != nil {
		t.Fatal(err)
	}
	if len(out.Items) != 3 {
		t.Fatalf("items len=%d want 3", len(out.Items))
	}
	if out.Items[0].Name != "caf\xc3\xa9" || out.Items[0].Amount != 1.5 ||
		out.Items[0].Unit != "g" {
		t.Errorf("item0=%+v", out.Items[0])
	}
	if out.Items[1].Name != "last" || out.Items[1].Amount != 0 || out.Items[1].Skip != 0 {
		t.Errorf("item1=%+v", out.Items[1])
	}
	if out.Items[2] != (decodeParityItem{}) {
		t.Errorf("null struct item=%+v", out.Items[2])
	}
	if out.Custom != 42 {
		t.Errorf("custom=%d want 42", out.Custom)
	}
	if string(out.Raw) != `{"a":[1,2]}` {
		t.Errorf("raw=%q", out.Raw)
	}
	if out.Pointer == nil || *out.Pointer != 7 {
		t.Errorf("ptr=%v", out.Pointer)
	}
	if arr, ok := out.Any.([]any); !ok || len(arr) != 2 || arr[0] != true || arr[1] != nil {
		t.Errorf("any=%#v", out.Any)
	}
	if string(out.Bytes) != "hi" {
		t.Errorf("bytes=%q", out.Bytes)
	}
	// Mutating the padded input after Decode must not change decoded values.
	for i := range padded {
		padded[i] = 'x'
	}
	if out.Items[0].Name != "caf\xc3\xa9" || out.Items[0].Unit != "g" {
		t.Errorf("decoded strings alias input: %+v", out.Items[0])
	}
	if out.Pointer == nil || *out.Pointer != 7 {
		t.Errorf("decoded pointer lost: %v", out.Pointer)
	}
	// Matrices decode null rows and late errors.
	var matrix [][]int64
	if err := Decode(doc.Root(), &matrix); err == nil {
		t.Errorf("matrix on object unexpectedly succeeded")
	}
	if _, err := parser.IterateIntoPadded(&doc, sj.Pad(`[[1,2],null,[3]]`)); err != nil {
		t.Fatal(err)
	}
	if err := Decode(doc.Root(), &matrix); err != nil {
		t.Fatal(err)
	}
	if len(matrix) != 3 || len(matrix[0]) != 2 || matrix[0][1] != 2 || matrix[1] != nil ||
		matrix[2][0] != 3 {
		t.Errorf("matrix=%v", matrix)
	}
	// Nil out pointers and wrong target pointers keep the incorrect-type error.
	var nilSlice *[]int64
	if err := Decode(doc.Root(), nilSlice); sj.CodeOf(err) != sj.CodeIncorrectType {
		t.Errorf("nil pointer err=%v", err)
	}
	if err := Decode(doc.Root(), 12); sj.CodeOf(err) != sj.CodeIncorrectType {
		t.Errorf("non-pointer err=%v", err)
	}
}

func TestUnmarshalAndJSONValueUnmarshaler(t *testing.T) {
	type config struct {
		Name string   `json:"name"`
		N    int      `json:"n"`
		Tags []string `json:"tags"`
	}
	var cfg config
	input := []byte(`{"name":"simdjson","n":1,"tags":["a","b"]}`)
	if err := Unmarshal(input, &cfg); err != nil {
		t.Fatalf("Unmarshal: %v", err)
	}
	if cfg.Name != "simdjson" || cfg.N != 1 || len(cfg.Tags) != 2 ||
		cfg.Tags[0] != "a" || cfg.Tags[1] != "b" {
		t.Fatalf("decoded %+v", cfg)
	}
	if err := Unmarshal([]byte(`{"name":`), &cfg); err == nil {
		t.Fatal("Unmarshal accepted truncated JSON")
	}
	if err := Unmarshal(input, nil); sj.CodeOf(err) != sj.CodeIncorrectType {
		t.Fatalf("Unmarshal(nil) err=%v, want incorrect type", err)
	}
	var custom decodeParityCustom
	if err := Unmarshal([]byte(`41`), &custom); err != nil {
		t.Fatalf("Unmarshal custom: %v", err)
	}
	if custom != 42 {
		t.Fatalf("custom=%d, want 42", custom)
	}
	value, err := Get[config](func() Value {
		var p Parser
		doc, err := p.Iterate(input)
		if err != nil {
			t.Fatal(err)
		}
		return doc.Root()
	}())
	if err != nil || value.Name != "simdjson" || value.N != 1 {
		t.Fatalf("Get[config] = %+v, %v", value, err)
	}
}

func TestDecodeEscapedRootStringArrays(t *testing.T) {
	cases := []struct {
		input string
		want  []string
	}{
		{`["a\nb","c"]`, []string{"a\nb", "c"}},
		{`["caf\u00e9"]`, []string{"café"}},
		{`["tail\\","x"]`, []string{`tail\`, "x"}},
	}
	for _, tc := range cases {
		t.Run(tc.input, func(t *testing.T) {
			got, err := From[[]string]([]byte(tc.input))
			if err != nil {
				t.Fatalf("From[[]string]: %v", err)
			}
			if !reflect.DeepEqual(got, tc.want) {
				t.Fatalf("From[[]string]=%q, want %q", got, tc.want)
			}
			var p Parser
			doc, err := p.Iterate([]byte(tc.input))
			if err != nil {
				t.Fatal(err)
			}
			var out []string
			if err := Decode(doc.Root(), &out); err != nil {
				t.Fatal(err)
			}
			if !reflect.DeepEqual(out, tc.want) {
				t.Fatalf("Decode([]string)=%q, want %q", out, tc.want)
			}
			type nested struct {
				V []string `json:"v"`
			}
			var n nested
			if err := Unmarshal([]byte(`{"v":`+tc.input+`}`), &n); err != nil {
				t.Fatal(err)
			}
			if !reflect.DeepEqual(n.V, tc.want) {
				t.Fatalf("nested=%q, want %q", n.V, tc.want)
			}
		})
	}
}

func TestDecodePublicEscapeErrors(t *testing.T) {
	check := func(name string, err error) {
		t.Helper()
		if sj.CodeOf(err) != sj.CodeString {
			t.Fatalf("%s error=%v, want string", name, err)
		}
		if !errors.Is(err, sj.ErrString) {
			t.Fatalf("%s error=%v is not ErrString", name, err)
		}
		e, ok := errors.AsType[*sj.Error](err)
		if !ok || e.Code != sj.CodeString {
			t.Fatalf("%s error=%v is not public *sj.Error", name, err)
		}
	}
	_, err := Get[string](func() Value {
		var p Parser
		doc, err := p.Iterate([]byte(`"bad\q"`))
		if err != nil {
			t.Fatal(err)
		}
		return doc.Root()
	}())
	check("Get[string]", err)
	var s string
	check("Decode string", Unmarshal([]byte(`"bad\q"`), &s))
	var cfg struct {
		S string `json:"s"`
	}
	check("Decode nested string", Unmarshal([]byte(`{"s":"bad\q"}`), &cfg))
	_, err = From[string]([]byte(`"bad\q"`))
	check("From[string]", err)
}

func TestDecodeZeroValuesDoNotPanic(t *testing.T) {
	var zero Value
	incomplete := func(name string, err error) {
		t.Helper()
		if err == nil || sj.CodeOf(err) != sj.CodeIncompleteArrayOrObject {
			t.Fatalf("%s error=%v, want incomplete", name, err)
		}
	}
	var s string
	incomplete("Decode string", Decode(zero, &s))
	var n int64
	incomplete("Decode int64", Decode(zero, &n))
	var slice []int64
	incomplete("Decode slice", Decode(zero, &slice))
	var m map[string]int
	incomplete("Decode map", Decode(zero, &m))
	var anyOut any
	incomplete("Decode any", Decode(zero, &anyOut))
	if _, err := Get[string](zero); err == nil || sj.CodeOf(err) != sj.CodeIncompleteArrayOrObject {
		t.Fatalf("Get[string] zero error=%v", err)
	}
	if _, err := Get[int64](zero); err == nil || sj.CodeOf(err) != sj.CodeIncompleteArrayOrObject {
		t.Fatalf("Get[int64] zero error=%v", err)
	}
	if _, err := Get[map[string]int](
		zero,
	); err == nil ||
		sj.CodeOf(err) != sj.CodeIncompleteArrayOrObject {
		t.Fatalf("Get[map] zero error=%v", err)
	}
	var doc Document
	incomplete("Decode zero Document root", Decode(doc.Root(), &s))
	if _, err := From[[]int64]([]byte(`[1,2]`)); err != nil {
		t.Fatalf("sanity From: %v", err)
	}
}

func TestDecodeNestedStringWrongTypes(t *testing.T) {
	t.Run("slice string wrong element", func(t *testing.T) {
		var v struct {
			S []string `json:"s"`
		}
		err := Unmarshal([]byte(`{"s":[1]}`), &v)
		if sj.CodeOf(err) != sj.CodeIncorrectType {
			t.Fatalf("err=%v, want incorrect type", err)
		}
	})
	t.Run("pointer string wrong type", func(t *testing.T) {
		var v struct {
			X *string `json:"x"`
		}
		err := Unmarshal([]byte(`{"x":5}`), &v)
		if sj.CodeOf(err) != sj.CodeIncorrectType {
			t.Fatalf("err=%v, want incorrect type", err)
		}
		if v.X != nil {
			t.Fatalf("pointer assigned on error: %q", *v.X)
		}
	})
	t.Run("map string wrong value", func(t *testing.T) {
		var m map[string]string
		err := Unmarshal([]byte(`{"a":1}`), &m)
		if sj.CodeOf(err) != sj.CodeIncorrectType {
			t.Fatalf("err=%v, want incorrect type", err)
		}
	})
	t.Run("mixed array wrong element", func(t *testing.T) {
		var out []string
		err := Unmarshal([]byte(`["a",1]`), &out)
		if sj.CodeOf(err) != sj.CodeIncorrectType {
			t.Fatalf("err=%v, want incorrect type", err)
		}
	})
	t.Run("root slice wrong element", func(t *testing.T) {
		if _, err := From[[]string]([]byte(`[1]`)); sj.CodeOf(err) != sj.CodeIncorrectType {
			t.Fatalf("err=%v, want incorrect type", err)
		}
	})
	t.Run("null pointer stays nil", func(t *testing.T) {
		var v struct {
			X *string `json:"x"`
		}
		if err := Unmarshal([]byte(`{"x":null}`), &v); err != nil {
			t.Fatal(err)
		}
		if v.X != nil {
			t.Fatalf("null pointer=%v, want nil", v.X)
		}
	})
}

func TestDecodeRejectsMalformedJSON(t *testing.T) {
	for _, input := range []string{"nullx", "nul", "nully"} {
		if _, err := From[int64]([]byte(input)); err == nil {
			t.Errorf("From[int64](%q) succeeded", input)
		}
		if _, err := From[string]([]byte(input)); err == nil {
			t.Errorf("From[string](%q) succeeded", input)
		}
		if _, err := From[any]([]byte(input)); err == nil {
			t.Errorf("From[any](%q) succeeded", input)
		}
	}
	if n, err := From[int64]([]byte("null")); err != nil || n != 0 {
		t.Errorf("From[int64](null)=%d,%v", n, err)
	}
	if n, err := From[int64]([]byte("1 2")); err == nil {
		t.Errorf("From[int64](1 2)=%d, want error", n)
	}
	if s, err := From[string]([]byte(`"a" "b"`)); err == nil {
		t.Errorf("From[string](two strings)=%q, want error", s)
	}
	for _, input := range []string{`[1]x`, `[1 2]`, `[1,]`, `[nullx]`, `[,1]`, `[1,,2]`} {
		if out, err := From[[]int64]([]byte(input)); err == nil {
			t.Errorf("From[[]int64](%q)=%v, want error", input, out)
		}
		var out []int64
		if err := Unmarshal([]byte(input), &out); err == nil {
			t.Errorf("Unmarshal(%q)=%v, want error", input, out)
		}
	}
	for _, input := range []string{`{"a":1 "b":2}`, `{"a":1,}`, `{"a":1`} {
		var m map[string]int
		if err := Unmarshal([]byte(input), &m); err == nil {
			t.Errorf("Unmarshal(%q)=%v, want error", input, m)
		}
	}
	if _, err := From[any]([]byte(`[1,]`)); err == nil {
		t.Error("From[any]([1,]) succeeded")
	}
}

type decodeErrorCustom struct{}

var errDecodeCustom = errors.New("custom decode failure")

func (*decodeErrorCustom) UnmarshalJSONValue(Value) error { return errDecodeCustom }

func TestDecodeCustomUnmarshalerErrorPropagation(t *testing.T) {
	var custom decodeErrorCustom
	if err := Unmarshal([]byte(`42`), &custom); !errors.Is(err, errDecodeCustom) {
		t.Fatalf("Unmarshal custom err=%v", err)
	}
	var de struct {
		C decodeErrorCustom `json:"c"`
	}
	if err := Unmarshal([]byte(`{"c":42}`), &de); !errors.Is(err, errDecodeCustom) {
		t.Fatalf("nested Unmarshal custom err=%v", err)
	}
}

func TestDecodeNullAndGenericSemantics(t *testing.T) {
	if got, err := From[map[string]any]([]byte(`{"a":1,"b":[true,null,2.5]}`)); err != nil {
		t.Fatal(err)
	} else if got["a"] != int64(1) {
		t.Fatalf("generic map=%#v", got)
	}
}

func TestDecodeRawTargetsBorrowInput(t *testing.T) {
	padded := sj.Pad(`{"a":1}`)
	var p Parser
	doc, err := p.IteratePadded(padded)
	if err != nil {
		t.Fatal(err)
	}
	var raw RawMessage
	if err := Decode(doc.Root(), &raw); err != nil {
		t.Fatal(err)
	}
	if string(raw) != `{"a":1}` {
		t.Fatalf("raw=%q", raw)
	}
	padded[2] = 'b'
	if string(raw) != `{"b":1}` {
		t.Fatalf("RawMessage did not borrow input: %q", raw)
	}
	// A decoded string slice owns its bytes and survives input mutation.
	var out struct {
		V []string `json:"v"`
	}
	padded = sj.Pad(`{"v":["a","b"]}`)
	if _, err := p.IterateIntoPadded(doc, padded); err != nil {
		t.Fatal(err)
	}
	if err := Decode(doc.Root(), &out); err != nil {
		t.Fatal(err)
	}
	for i := range padded {
		padded[i] = 'x'
	}
	if len(out.V) != 2 || out.V[0] != "a" || out.V[1] != "b" {
		t.Fatalf("decoded strings aliased input: %v", out.V)
	}
	type rawHolder struct {
		S RawString `json:"s"`
	}
	padded = sj.Pad(`{"s":"xy"}`)
	holder, err := FromPadded[rawHolder](padded)
	if err != nil {
		t.Fatal(err)
	}
	if string(holder.S) != `"xy"` {
		t.Fatalf("RawString=%q", holder.S)
	}
	padded[6] = 'z'
	if string(holder.S) != `"zy"` {
		t.Fatalf("RawString did not borrow FromPadded input: %q", holder.S)
	}
	padded = sj.Pad(`{"a":1}`)
	rawMsg, err := FromPadded[RawMessage](padded)
	if err != nil {
		t.Fatal(err)
	}
	if string(rawMsg) != `{"a":1}` {
		t.Fatalf("RawMessage=%q", rawMsg)
	}
	padded[2] = 'b'
	if string(rawMsg) != `{"b":1}` {
		t.Fatalf("RawMessage did not borrow FromPadded input: %q", rawMsg)
	}
}

func TestDecodeDocumentStreamDocuments(t *testing.T) {
	type item struct {
		A string `json:"a"`
		B int64  `json:"b"`
	}
	items := []item{{"first", 1}, {"second", 2}, {"third", 3}, {"fourth", 4}, {"fifth", 5}}
	rawDocs := make([]string, len(items))
	for i, v := range items {
		rawDocs[i] = `{"a":"` + v.A + `","b":` + strconv.FormatInt(v.B, 10) + `}`
	}
	checkItems := func(t *testing.T, stream *DocumentStream, want []item) {
		t.Helper()
		for i, w := range want {
			doc, err := stream.Next()
			if err != nil {
				t.Fatalf("doc %d Next: %v", i, err)
			}
			var got item
			if err := Decode(doc.Root(), &got); err != nil {
				t.Fatalf("doc %d Decode: %v", i, err)
			}
			if got != w {
				t.Fatalf("doc %d got %+v want %+v", i, got, w)
			}
		}
		if _, err := stream.Next(); !errors.Is(err, io.EOF) {
			t.Fatalf("drain err=%v, want EOF", err)
		}
	}
	t.Run("shared indexes", func(t *testing.T) {
		var p Parser
		stream := p.IterateMany([]byte(strings.Join(rawDocs, "\n")))
		if stream.lazyMode {
			t.Fatal("small stream unexpectedly used lazy mode")
		}
		checkItems(t, stream, items)
	})
	t.Run("lazy chunk", func(t *testing.T) {
		var buf []byte
		want := make([]item, 300)
		for i := range want {
			want[i] = item{A: "doc" + strconv.Itoa(i), B: int64(i - 150)}
			buf = append(buf, `{"a":"`...)
			buf = append(buf, want[i].A...)
			buf = append(buf, `","b":`...)
			buf = strconv.AppendInt(buf, want[i].B, 10)
			buf = append(buf, '}', '\n')
		}
		var p Parser
		stream := p.IterateMany(buf)
		if !stream.lazyMode {
			t.Fatal("large stream did not use lazy mode")
		}
		checkItems(t, stream, want)
	})
	type nested struct {
		S string           `json:"s"`
		I []int64          `json:"i"`
		F []float64        `json:"f"`
		T []string         `json:"t"`
		M map[string]int64 `json:"m"`
	}
	nestedDocs := []string{
		`{"s":"x","i":[1,2],"f":[1.5,2.5],"t":["a","b"],"m":{"k":1}}`,
		`{"s":"y","i":[3],"f":[-0.5],"t":["c"],"m":{"z":2}}`,
	}
	wants := []nested{
		{"x", []int64{1, 2}, []float64{1.5, 2.5}, []string{"a", "b"}, map[string]int64{"k": 1}},
		{"y", []int64{3}, []float64{-0.5}, []string{"c"}, map[string]int64{"z": 2}},
	}
	var p Parser
	stream := p.IterateMany([]byte(strings.Join(nestedDocs, "\n")))
	for i, w := range wants {
		doc, err := stream.Next()
		if err != nil {
			t.Fatalf("nested doc %d Next: %v", i, err)
		}
		var got nested
		if err := Decode(doc.Root(), &got); err != nil {
			t.Fatalf("nested doc %d Decode: %v", i, err)
		}
		if !reflect.DeepEqual(got, w) {
			t.Fatalf("nested doc %d got %+v want %+v", i, got, w)
		}
	}
	// Repeated first-document nested array decode exercises base reuse.
	largeNested := bytes.Repeat([]byte(nestedDocs[0]+"\n"), 200)
	var p2 Parser
	stream2 := p2.IterateMany(largeNested)
	for i := range 5 {
		doc, err := stream2.Next()
		if err != nil {
			t.Fatalf("repeated nested doc %d Next: %v", i, err)
		}
		var got nested
		if err := Decode(doc.Root(), &got); err != nil {
			t.Fatalf("repeated nested doc %d Decode: %v", i, err)
		}
		if !reflect.DeepEqual(got, wants[0]) {
			t.Fatalf("repeated nested doc %d got %+v want %+v", i, got, wants[0])
		}
	}
	canonicalDocs := []string{
		`[{"name":"n0","amount":1.5,"unit":"g"}]`,
		`[{"name":"n1","amount":2.5,"unit":"kg"}]`,
	}
	var p3 Parser
	stream3 := p3.IterateMany([]byte(strings.Join(canonicalDocs, "\n")))
	for i, raw := range canonicalDocs {
		doc, err := stream3.Next()
		if err != nil {
			t.Fatalf("canonical doc %d Next: %v", i, err)
		}
		var got []canonicalTestIngredient
		if err := Decode(doc.Root(), &got); err != nil {
			t.Fatalf("canonical doc %d Decode: %v", i, err)
		}
		var want []canonicalTestIngredient
		if err := Unmarshal([]byte(raw), &want); err != nil {
			t.Fatal(err)
		}
		if !reflect.DeepEqual(got, want) {
			t.Fatalf("canonical doc %d got %+v want %+v", i, got, want)
		}
	}
	rawStringArrays := []string{`["a","b"]`, `["c"]`, `[]`}
	wantStringArrays := [][]string{{"a", "b"}, {"c"}, {}}
	var p4 Parser
	stream4 := p4.IterateMany([]byte(strings.Join(rawStringArrays, "\n")))
	for i, w := range wantStringArrays {
		doc, err := stream4.Next()
		if err != nil {
			t.Fatalf("string array doc %d Next: %v", i, err)
		}
		var got []string
		if err := Decode(doc.Root(), &got); err != nil {
			t.Fatalf("string array doc %d Decode: %v", i, err)
		}
		if !reflect.DeepEqual(got, w) {
			t.Fatalf("string array doc %d got %q want %q", i, got, w)
		}
	}
	rawIntArrays := []string{`[1,2]`, `[3]`}
	wantIntArrays := [][]int64{{1, 2}, {3}}
	var p5 Parser
	stream5 := p5.IterateMany([]byte(strings.Join(rawIntArrays, "\n")))
	for i, w := range wantIntArrays {
		doc, err := stream5.Next()
		if err != nil {
			t.Fatalf("int array doc %d Next: %v", i, err)
		}
		var got []int64
		if err := Decode(doc.Root(), &got); err != nil {
			t.Fatalf("int array doc %d Decode: %v", i, err)
		}
		if !reflect.DeepEqual(got, w) {
			t.Fatalf("int array doc %d got %v want %v", i, got, w)
		}
	}
}

func TestDecodeEmptyStructArrayUnknownFields(t *testing.T) {
	type empty struct{}
	cases := []struct {
		input string
		want  int
	}{
		{`[]`, 0},
		{`[{}]`, 1},
		{`[{"a":1}]`, 1},
		{`[{"a":{"b":[1,2]}},{}]`, 2},
	}
	for _, tc := range cases {
		var out []empty
		if err := Unmarshal([]byte(tc.input), &out); err != nil {
			t.Fatalf("Unmarshal(%s): %v", tc.input, err)
		}
		if len(out) != tc.want {
			t.Fatalf("Unmarshal(%s) len=%d, want %d", tc.input, len(out), tc.want)
		}
		got, err := From[[]empty]([]byte(tc.input))
		if err != nil {
			t.Fatalf("From(%s): %v", tc.input, err)
		}
		if len(got) != tc.want {
			t.Fatalf("From(%s) len=%d, want %d", tc.input, len(got), tc.want)
		}
	}
	var one empty
	if err := Unmarshal([]byte(`{"a":1}`), &one); err != nil {
		t.Fatalf("Unmarshal empty struct with unknown field: %v", err)
	}
}

type nonEmptyDecodeInterface interface {
	Marker()
}

type nonEmptyDecodeHolder struct {
	V nonEmptyDecodeInterface `json:"v"`
}

func TestDecodeNonEmptyInterfaceTargetError(t *testing.T) {
	check := func(name string, err error) {
		t.Helper()
		if sj.CodeOf(err) != sj.CodeIncorrectType {
			t.Fatalf("%s err=%v, want incorrect type", name, err)
		}
	}
	var h nonEmptyDecodeHolder
	check("holder Unmarshal", Unmarshal([]byte(`{"v":"x"}`), &h))
	if h.V != nil {
		t.Fatal("holder mutated on interface error")
	}
	if _, err := From[nonEmptyDecodeHolder]([]byte(`{"v":1}`)); err != nil {
		check("holder From", err)
	} else {
		t.Fatal("holder From succeeded")
	}
	var hs []nonEmptyDecodeHolder
	check("slice holder", Unmarshal([]byte(`[{"v":true}]`), &hs))
	var m map[string]nonEmptyDecodeInterface
	check("map interface", Unmarshal([]byte(`{"a":"x"}`), &m))
	var direct nonEmptyDecodeInterface
	check("direct interface", Unmarshal([]byte(`"x"`), &direct))
	var nullHolder nonEmptyDecodeHolder
	if err := Unmarshal([]byte(`{"v":null}`), &nullHolder); err != nil {
		t.Fatalf("null interface target: %v", err)
	}
	if nullHolder.V != nil {
		t.Fatalf("null interface target=%v, want nil", nullHolder.V)
	}
}
