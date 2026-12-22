package dom

import (
	"errors"
	"math"
	"testing"
	"unsafe"

	"github.com/sleepingeight/sj"
)

func TestDOMTypePredicates(t *testing.T) {
	tests := []struct {
		input string
		want  [7]bool // array, object, string, int64, uint64, double/number, bool
		null  bool
	}{
		{input: "[]", want: [7]bool{true}},
		{input: "{}", want: [7]bool{false, true}},
		{input: `"text"`, want: [7]bool{false, false, true}},
		{input: "true", want: [7]bool{false, false, false, false, false, false, true}},
		{input: "false", want: [7]bool{false, false, false, false, false, false, true}},
		{input: "null", null: true},
		{input: "0", want: [7]bool{false, false, false, true, true, true}},
		{input: "-1", want: [7]bool{false, false, false, true, false, true}},
		{input: "9223372036854775807", want: [7]bool{false, false, false, true, true, true}},
		{input: "-9223372036854775808", want: [7]bool{false, false, false, true, false, true}},
		{input: "9223372036854775808", want: [7]bool{false, false, false, false, true, true}},
		{input: "18446744073709551615", want: [7]bool{false, false, false, false, true, true}},
		{input: "1.0", want: [7]bool{false, false, false, false, false, true}},
	}
	for _, tt := range tests {
		t.Run(tt.input, func(t *testing.T) {
			el, err := buildDOM(t, tt.input)
			if err != nil {
				t.Fatal(err)
			}
			got := [7]bool{
				el.IsArray(), el.IsObject(), el.IsString(), el.IsInt64(),
				el.IsUint64(), el.IsDouble(), el.IsBool(),
			}
			if got != tt.want {
				t.Fatalf("predicates = %v, want %v", got, tt.want)
			}
			if el.IsNull() != tt.null {
				t.Fatalf("IsNull = %v, want %v", el.IsNull(), tt.null)
			}
			if el.IsNumber() != tt.want[5] {
				t.Fatalf("IsNumber = %v, want %v", el.IsNumber(), tt.want[5])
			}
			if el.IsBigInt() {
				t.Fatal("IsBigInt = true for a normal number")
			}
		})
	}

	el, err := buildDOMForTest(t, `"text"`, false, 0, nil, nil, nil)
	if err != nil {
		t.Fatal(err)
	}
	if el.IsNumber() || el.IsDouble() || el.IsInt64() || el.IsUint64() || el.IsBool() {
		t.Fatal("string matched a non-string predicate")
	}
}

func TestDOMTypedReads(t *testing.T) {
	intCases := []struct {
		input string
		want  int64
	}{
		{"0", 0}, {"-1", -1}, {"42", 42},
		{"9223372036854775807", math.MaxInt64},
		{"-9223372036854775808", math.MinInt64},
	}
	for _, tt := range intCases {
		el, err := buildDOM(t, tt.input)
		if err != nil {
			t.Fatal(err)
		}
		got, err := el.Int64()
		if err != nil || got != tt.want {
			t.Fatalf("Int64(%s) = %d, %v; want %d", tt.input, got, err, tt.want)
		}
		if got := el.MustInt64(); got != tt.want {
			t.Fatalf("MustInt64(%s) = %d, want %d", tt.input, got, tt.want)
		}
	}

	uintCases := []struct {
		input string
		want  uint64
	}{
		{"0", 0}, {"42", 42},
		{"9223372036854775808", math.MaxInt64 + 1},
		{"18446744073709551615", math.MaxUint64},
	}
	for _, tt := range uintCases {
		el, err := buildDOM(t, tt.input)
		if err != nil {
			t.Fatal(err)
		}
		got, err := el.Uint64()
		if err != nil || got != tt.want {
			t.Fatalf("Uint64(%s) = %d, %v; want %d", tt.input, got, err, tt.want)
		}
		if got := el.MustUint64(); got != tt.want {
			t.Fatalf("MustUint64(%s) = %d, want %d", tt.input, got, tt.want)
		}
	}

	floatCases := []struct {
		input string
		want  float64
	}{
		{"1.5", 1.5}, {"-2.25", -2.25}, {"1e2", 100}, {"-0.0", math.Copysign(0, -1)},
	}
	for _, tt := range floatCases {
		el, err := buildDOM(t, tt.input)
		if err != nil {
			t.Fatal(err)
		}
		got, err := el.Float64()
		if err != nil || math.Float64bits(got) != math.Float64bits(tt.want) {
			t.Fatalf("Float64(%s) = %v, %v; want %v", tt.input, got, err, tt.want)
		}
		if got := el.MustFloat64(); math.Float64bits(got) != math.Float64bits(tt.want) {
			t.Fatalf("MustFloat64(%s) = %v, want %v", tt.input, got, tt.want)
		}
	}

	el, err := buildDOM(t, "true")
	if err != nil {
		t.Fatal(err)
	}
	if got, err := el.Bool(); err != nil || !got {
		t.Fatalf("Bool(true) = %v, %v", got, err)
	}
	if !el.MustBool() {
		t.Fatal("MustBool(true) = false")
	}
	el, err = buildDOM(t, "false")
	if err != nil {
		t.Fatal(err)
	}
	if got, err := el.Bool(); err != nil || got {
		t.Fatalf("Bool(false) = %v, %v", got, err)
	}
	if el.MustBool() {
		t.Fatal("MustBool(false) = true")
	}

	el, err = buildDOM(t, "18446744073709551615")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := el.Int64(); !builderErrorIs(err, sj.CodeNumberOutOfRange, -1) {
		t.Fatalf("uint max Int64 error = %v", err)
	}

	el, err = buildDOM(t, "-1")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := el.Uint64(); !builderErrorIs(err, sj.CodeNumberOutOfRange, -1) {
		t.Fatalf("negative Uint64 error = %v", err)
	}

}

func builderErrorIs(err error, code sj.Code, offset int64) bool {
	if err == nil || sj.CodeOf(err) != code {
		return false
	}
	e, ok := errors.AsType[*sj.Error](err)
	return ok && e.Offset == offset
}

func TestDOMTypedReadHelpers(t *testing.T) {
	safePanic := func(fn func()) (err error) {
		defer func() {
			if r := recover(); r != nil {
				if e, ok := r.(*sj.Error); ok {
					err = e
				} else {
					err = errors.New("non-public panic")
				}
			}
		}()
		fn()
		return nil
	}

	el, err := buildDOM(t, "18446744073709551615")
	if err != nil {
		t.Fatal(err)
	}
	if e := safePanic(func() { el.MustInt64() }); !builderErrorIs(e, sj.CodeIncorrectType, -1) {
		t.Fatalf("MustInt64 panic = %v", e)
	}
	if e := safePanic(func() { el.MustBool() }); !builderErrorIs(e, sj.CodeIncorrectType, -1) {
		t.Fatalf("MustBool panic = %v", e)
	}
}

func TestDOMElementNumberAndBigInt(t *testing.T) {
	el, err := buildDOM(t, "42")
	if err != nil {
		t.Fatal(err)
	}
	num, err := el.Number()
	if err != nil || num.Kind != NumInt64 || num.I64 != 42 {
		t.Fatalf("Number = %+v, %v", num, err)
	}
	el, err = buildDOMForTest(t, "18446744073709551616", true, 0, nil, nil, nil)
	if err != nil {
		t.Fatal(err)
	}
	if !el.IsBigInt() {
		t.Fatal("bigint predicate false")
	}
	got, err := el.BigInt()
	if err != nil || got != "18446744073709551616" {
		t.Fatalf("BigInt = %q, %v", got, err)
	}
	if _, err := el.Int64(); !builderErrorIs(err, sj.CodeIncorrectType, -1) {
		t.Fatalf("bigint Int64 error = %v", err)
	}
}

func TestDOMStringAccessors(t *testing.T) {
	tests := []struct {
		input string
		want  string
	}{
		{`""`, ""},
		{`"plain"`, "plain"},
		{`"a\nb\u0000c"`, "a\nb\x00c"},
		{`"café 😀"`, "café 😀"},
		{`"\u00e9\ud83d\ude00"`, "é😀"},
		{`"\"\\"`, "\"\\"},
	}
	for _, tt := range tests {
		t.Run(tt.input, func(t *testing.T) {
			el, err := buildDOM(t, tt.input)
			if err != nil {
				t.Fatal(err)
			}
			got, err := el.String()
			if err != nil || got != tt.want {
				t.Fatalf("String = %q, %v; want %q", got, err, tt.want)
			}
			if unsafe.StringData(
				got,
			) == unsafe.StringData(
				bytesToStringView(mustStringBytes(t, el)),
			) &&
				len(got) != 0 {
				t.Fatal("String did not copy arena bytes")
			}
			body, err := el.StringBytes()
			if err != nil || string(body) != tt.want {
				t.Fatalf("StringBytes = %q, %v; want %q", body, err, tt.want)
			}
			if gotLen, err := el.StringLength(); err != nil || gotLen != len(tt.want) {
				t.Fatalf("StringLength = %d, %v; want %d", gotLen, err, len(tt.want))
			}
			cstr, err := el.CStr()
			if err != nil || string(cstr) != tt.want+"\x00" {
				t.Fatalf("CStr = %q, %v; want %q", cstr, err, tt.want+"\x00")
			}
			if len(tt.want) != 0 && &cstr[0] != &body[0] {
				t.Fatal("CStr and StringBytes do not share arena bytes")
			}
		})
	}

	el, err := buildDOM(t, "42")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := el.String(); !builderErrorIs(err, sj.CodeIncorrectType, -1) {
		t.Fatalf("String non-string error = %v", err)
	}
	if body, err := el.StringBytes(); body != nil ||
		!builderErrorIs(err, sj.CodeIncorrectType, -1) {
		t.Fatalf("StringBytes non-string = %q, %v", body, err)
	}
	if n, err := el.StringLength(); n != 0 ||
		!builderErrorIs(err, sj.CodeIncorrectType, -1) {
		t.Fatalf("StringLength non-string = %d, %v", n, err)
	}
	if cstr, err := el.CStr(); cstr != nil ||
		!builderErrorIs(err, sj.CodeIncorrectType, -1) {
		t.Fatalf("CStr non-string = %q, %v", cstr, err)
	}
}

func mustStringBytes(t *testing.T, el Element) []byte {
	t.Helper()
	body, err := el.StringBytes()
	if err != nil {
		t.Fatal(err)
	}
	return body
}

func TestDOMTraversal(t *testing.T) {
	root, err := buildDOM(t, `{"b":[10,20,{"c":30}],"a":1,"dup":1,"dup":2,"Alpha":"x"}`)
	if err != nil {
		t.Fatal(err)
	}
	obj, err := root.Object()
	if err != nil {
		t.Fatal(err)
	}
	if obj.Len() != 5 || root.Len() != 5 {
		t.Fatalf("object lengths = %d/%d, want 5", obj.Len(), root.Len())
	}
	keys := obj.Keys()
	wantKeys := []string{"b", "a", "dup", "dup", "Alpha"}
	if len(keys) != len(wantKeys) {
		t.Fatalf("keys = %v, want %v", keys, wantKeys)
	}
	for i := range keys {
		if keys[i] != wantKeys[i] {
			t.Fatalf("keys[%d] = %q, want %q", i, keys[i], wantKeys[i])
		}
	}
	var visited []string
	obj.Range(func(k string, _ Element) bool {
		visited = append(visited, k)
		return len(visited) != 3
	})
	if len(visited) != 3 || visited[2] != "dup" {
		t.Fatalf("early range = %v", visited)
	}
	if v, err := root.Get("dup"); err != nil {
		t.Fatal(err)
	} else if n, _ := v.Int64(); n != 1 {
		t.Fatalf("duplicate Get = %d, want first value 1", n)
	}
	if v, err := root.GetCaseInsensitive("ALPHA"); err != nil {
		t.Fatal(err)
	} else if s, _ := v.String(); s != "x" {
		t.Fatalf("case-insensitive Get = %q", s)
	}
	if _, err := root.Get("missing"); !builderErrorIs(err, sj.CodeNoSuchField, -1) {
		t.Fatalf("missing key error = %v", err)
	}
	arrVal, err := root.Get("b")
	if err != nil {
		t.Fatal(err)
	}
	arr, err := arrVal.Array()
	if err != nil {
		t.Fatal(err)
	}
	if arr.Len() != 3 || arr.Element().Len() != 3 {
		t.Fatalf("array length = %d", arr.Len())
	}
	for i, want := range []int64{10, 20, 0} {
		got, err := arr.At(i)
		if err != nil {
			t.Fatalf("At(%d): %v", i, err)
		}
		if i < 2 {
			if n, _ := got.Int64(); n != want {
				t.Fatalf("At(%d) = %d, want %d", i, n, want)
			}
		} else {
			child, err := got.Get("c")
			if err != nil {
				t.Fatal(err)
			}
			if n, _ := child.Int64(); n != 30 {
				t.Fatalf("nested At(2).c = %d, want 30", n)
			}
		}
	}
	if _, err := arr.At(3); !builderErrorIs(err, sj.CodeIndexOutOfBounds, -1) {
		t.Fatalf("At out of range = %v", err)
	}
	if _, err := root.At(0); !builderErrorIs(err, sj.CodeIncorrectType, -1) {
		t.Fatalf("object At error = %v", err)
	}
	if _, err := arrVal.Get("x"); !builderErrorIs(err, sj.CodeIncorrectType, -1) {
		t.Fatalf("array Get error = %v", err)
	}
	if _, err := arrVal.Object(); !builderErrorIs(err, sj.CodeIncorrectType, -1) {
		t.Fatalf("array Object error = %v", err)
	}
	if _, err := root.Array(); !builderErrorIs(err, sj.CodeIncorrectType, -1) {
		t.Fatalf("object Array error = %v", err)
	}
	if _, err := arrVal.GetCaseInsensitive("x"); !builderErrorIs(err, sj.CodeIncorrectType, -1) {
		t.Fatalf("array GetCaseInsensitive error = %v", err)
	}
}

var (
	_accessorBytesSink  []byte
	_accessorStringSink string
	_accessorBoolSink   bool
	_accessorIntSink    int64
	_accessorUintSink   uint64
	_accessorElemSink   Element
	_accessorErrorSink  error
)

func TestDOMAccessorAllocations(t *testing.T) {
	root, err := buildDOM(t, `{"key":"text","n":42}`)
	if err != nil {
		t.Fatal(err)
	}
	obj, err := root.Object()
	if err != nil {
		t.Fatal(err)
	}
	strEl, err := root.Get("key")
	if err != nil {
		t.Fatal(err)
	}
	numEl, err := root.Get("n")
	if err != nil {
		t.Fatal(err)
	}

	tests := []struct {
		name string
		run  func()
	}{
		{name: "StringBytes", run: func() {
			_accessorBytesSink, _accessorErrorSink = strEl.StringBytes()
		}},
		{name: "CStr", run: func() {
			_accessorBytesSink, _accessorErrorSink = strEl.CStr()
		}},
		{name: "StringLength", run: func() {
			var n int
			n, _accessorErrorSink = strEl.StringLength()
			_accessorIntSink = int64(n)
		}},
		{name: "String", run: func() {
			_accessorStringSink, _accessorErrorSink = strEl.String()
		}},
		{name: "Object Get", run: func() {
			_accessorElemSink, _accessorErrorSink = obj.Get("key")
		}},
		{name: "Object Get missing", run: func() {
			_accessorElemSink, _accessorErrorSink = obj.Get("missing")
		}},
		{name: "GetCaseInsensitive", run: func() {
			_accessorElemSink, _accessorErrorSink = obj.GetCaseInsensitive("KEY")
		}},
		{name: "Int64", run: func() {
			_accessorIntSink, _accessorErrorSink = numEl.Int64()
		}},
		{name: "MustInt64", run: func() {
			_accessorIntSink = numEl.MustInt64()
		}},
		{name: "Uint64", run: func() {
			_accessorUintSink, _accessorErrorSink = numEl.Uint64()
		}},
		{name: "Float64", run: func() {
			var f float64
			f, _accessorErrorSink = numEl.Float64()
			_accessorIntSink = int64(f)
		}},
		{name: "Number", run: func() {
			var num Number
			num, _accessorErrorSink = numEl.Number()
			_accessorIntSink = num.I64
		}},
		{name: "IsNumber", run: func() {
			_accessorBoolSink = numEl.IsNumber() && root.IsObject() &&
				strEl.IsString() && !strEl.IsNull()
		}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			maxAllocs := float64(0)
			if tt.name == "String" {
				// String copies the decoded bytes into a new Go string.
				maxAllocs = 1
			}
			if allocs := testing.AllocsPerRun(100, tt.run); allocs > maxAllocs {
				t.Fatalf("%s allocations = %.2f, want <= %.0f", tt.name, allocs, maxAllocs)
			}
		})
	}
	if _accessorBoolSink != true {
		t.Fatal("allocation sink did not observe expected predicate result")
	}
}

func TestDOMCaseInsensitiveParity(t *testing.T) {
	root, err := buildDOM(
		t,
		`{"Alpha":1,"aLPHa":2,"a\u0000b":3,"\u0000\u0000y":4,"escaped\u006bey":5}`,
	)
	if err != nil {
		t.Fatal(err)
	}
	obj, err := root.Object()
	if err != nil {
		t.Fatal(err)
	}
	tests := []struct {
		key  string
		want int64
	}{
		{"aLPHa", 1},
		{"a\x00B", 3},
		{"\x00\x00Y", 4},
		{"ESCAPEDKEY", 5},
	}
	for _, tt := range tests {
		t.Run(tt.key, func(t *testing.T) {
			for name, lookup := range map[string]func(string) (Element, error){
				"element": root.GetCaseInsensitive,
				"object":  obj.GetCaseInsensitive,
			} {
				got, err := lookup(tt.key)
				if err != nil {
					t.Fatalf("%s lookup %q: %v", name, tt.key, err)
				}
				n, err := got.Int64()
				if err != nil || n != tt.want {
					t.Fatalf("%s lookup %q = %d, %v; want %d", name, tt.key, n, err, tt.want)
				}
			}
		})
	}
	for _, key := range []string{"alpha\x00", "a\x00c", "\x00\x00z", "missing"} {
		if _, err := root.GetCaseInsensitive(key); !builderErrorIs(err, sj.CodeNoSuchField, -1) {
			t.Fatalf("GetCaseInsensitive(%q) error = %v", key, err)
		}
		if _, err := obj.GetCaseInsensitive(key); !builderErrorIs(err, sj.CodeNoSuchField, -1) {
			t.Fatalf("Object.GetCaseInsensitive(%q) error = %v", key, err)
		}
	}
	str, err := buildDOM(t, `"not an object"`)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := str.GetCaseInsensitive("key"); !builderErrorIs(err, sj.CodeIncorrectType, -1) {
		t.Fatalf("string GetCaseInsensitive error = %v", err)
	}
}

func TestDOMMustAccessorMatrix(t *testing.T) {
	safePanic := func(fn func()) (err error) {
		defer func() {
			if r := recover(); r != nil {
				if e, ok := r.(*sj.Error); ok {
					err = e
				} else {
					err = errors.New("non-public panic")
				}
			}
		}()
		fn()
		return nil
	}
	expectPanic := func(t *testing.T, fn func()) {
		t.Helper()
		if err := safePanic(fn); !builderErrorIs(err, sj.CodeIncorrectType, -1) {
			t.Fatalf("panic = %v, want CodeIncorrectType", err)
		}
	}

	el, err := buildDOM(t, "false")
	if err != nil {
		t.Fatal(err)
	}
	if el.MustBool() {
		t.Fatal("MustBool(false) = true")
	}
	el, err = buildDOM(t, "-1")
	if err != nil {
		t.Fatal(err)
	}
	expectPanic(t, func() { el.MustUint64() })
	expectPanic(t, func() { el.MustBool() })
	el, err = buildDOM(t, "18446744073709551615")
	if err != nil {
		t.Fatal(err)
	}
	expectPanic(t, func() { el.MustInt64() })
	if got := el.MustFloat64(); got != float64(^uint64(0)) {
		t.Fatalf("MustFloat64(uint max) = %v", got)
	}
	expectPanic(t, func() { el.MustBool() })

	for _, input := range []string{`null`, `"string"`, `[]`, `{}`} {
		el, err = buildDOM(t, input)
		if err != nil {
			t.Fatal(err)
		}
		expectPanic(t, func() { el.MustInt64() })
		expectPanic(t, func() { el.MustUint64() })
		expectPanic(t, func() { el.MustFloat64() })
		expectPanic(t, func() { el.MustBool() })
	}
}

func TestDOMFlatAndNestedArrayAt(t *testing.T) {
	for _, tt := range []struct {
		name  string
		input string
	}{
		{name: "flat", input: `[1,2,3]`},
		{name: "nested", input: `[1,[2],{"c":3}]`},
	} {
		t.Run(tt.name, func(t *testing.T) {
			val, err := buildDOM(t, tt.input)
			if err != nil {
				t.Fatal(err)
			}
			arr, err := val.Array()
			if err != nil {
				t.Fatal(err)
			}
			if arr.Len() != 3 {
				t.Fatalf("Len = %d, want 3", arr.Len())
			}
			for _, i := range []int{0, 1, 2} {
				got, err := arr.At(i)
				if err != nil {
					t.Fatalf("At(%d): %v", i, err)
				}
				if tt.name == "flat" {
					if n, err := got.Int64(); err != nil || n != int64(i+1) {
						t.Fatalf("At(%d) = %d, %v; want %d", i, n, err, i+1)
					}
				}
			}
			for _, i := range []int{-1, 3, 100} {
				if _, err := arr.At(i); !builderErrorIs(err, sj.CodeIndexOutOfBounds, -1) {
					t.Fatalf("At(%d) error = %v", i, err)
				}
			}
		})
	}
}

func TestDOMNonStringAccessorMatrix(t *testing.T) {
	for _, input := range []string{
		`null`, `true`, `-1`, `1.5`, `[]`, `{}`, `18446744073709551616`,
	} {
		t.Run(input, func(t *testing.T) {
			el, err := buildDOMForTest(t, input, true, 0, nil, nil, nil)
			if err != nil {
				t.Fatal(err)
			}
			if body, err := el.StringBytes(); body != nil ||
				!builderErrorIs(err, sj.CodeIncorrectType, -1) {
				t.Fatalf("StringBytes = %q, %v", body, err)
			}
			if got, err := el.StringLength(); got != 0 ||
				!builderErrorIs(err, sj.CodeIncorrectType, -1) {
				t.Fatalf("StringLength = %d, %v", got, err)
			}
			if cstr, err := el.CStr(); cstr != nil ||
				!builderErrorIs(err, sj.CodeIncorrectType, -1) {
				t.Fatalf("CStr = %q, %v", cstr, err)
			}
			if _, err := el.BigInt(); input != "18446744073709551616" &&
				!builderErrorIs(err, sj.CodeIncorrectType, -1) {
				t.Fatalf("BigInt error = %v", err)
			}
		})
	}
	el, err := buildDOM(t, "42")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := el.BigInt(); !builderErrorIs(err, sj.CodeIncorrectType, -1) {
		t.Fatalf("BigInt non-bigint error = %v", err)
	}
}

func rangeAllocCallback(_ string, _ Element) bool { return true }

func TestDOMAccessorAllocationsExtended(t *testing.T) {
	root, err := buildDOM(
		t,
		`{"key":"text","n":42,"u":18446744073709551615}`,
	)
	if err != nil {
		t.Fatal(err)
	}
	obj, err := root.Object()
	if err != nil {
		t.Fatal(err)
	}
	strEl, err := root.Get("key")
	if err != nil {
		t.Fatal(err)
	}
	uintEl, err := root.Get("u")
	if err != nil {
		t.Fatal(err)
	}
	arrVal, err := buildDOM(t, `[1,2]`)
	if err != nil {
		t.Fatal(err)
	}
	arr, err := arrVal.Array()
	if err != nil {
		t.Fatal(err)
	}
	bigEl, err := buildDOMForTest(t, "18446744073709551616", true, 0, nil, nil, nil)
	if err != nil {
		t.Fatal(err)
	}
	boolEl, err := buildDOM(t, "true")
	if err != nil {
		t.Fatal(err)
	}

	tests := []struct {
		name string
		max  float64
		run  func()
	}{
		{name: "BigInt", max: 1, run: func() {
			_accessorStringSink, _accessorErrorSink = bigEl.BigInt()
		}},
		{name: "Object Range", run: func() {
			obj.Range(rangeAllocCallback)
		}},
		{name: "Element Get", run: func() {
			_accessorElemSink, _accessorErrorSink = root.Get("key")
		}},
		{name: "Element GetCaseInsensitive", run: func() {
			_accessorElemSink, _accessorErrorSink = root.GetCaseInsensitive("KEY")
		}},
		{name: "Array At", run: func() {
			_accessorElemSink, _accessorErrorSink = arr.At(1)
		}},
		{name: "MustUint64", run: func() {
			_accessorUintSink = uintEl.MustUint64()
		}},
		{name: "MustFloat64", run: func() {
			_accessorIntSink = int64(uintEl.MustFloat64())
		}},
		{name: "MustBool", run: func() {
			_accessorBoolSink = boolEl.MustBool()
		}},
		{name: "predicates", run: func() {
			_accessorBoolSink = root.IsObject() && strEl.IsString() &&
				strEl.IsNumber() && root.IsArray() && root.IsNull() &&
				root.IsInt64() && root.IsUint64() && root.IsDouble() &&
				root.IsBool() && root.IsBigInt()
		}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if allocs := testing.AllocsPerRun(100, tt.run); allocs > tt.max {
				t.Fatalf("%s allocations = %.2f, want <= %.0f", tt.name, allocs, tt.max)
			}
		})
	}
}
