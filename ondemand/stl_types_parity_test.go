package ondemand_test

// Ports tests/ondemand/ondemand_stl_types_tests.cpp.
//
// Go has one pointer type where C++ has unique_ptr and shared_ptr, and a
// pointer field plays the role of std::optional. The container cases keep only
// the slice forms: std::list, std::set, std::stack, std::queue, std::deque,
// std::priority_queue and the unordered variants have no Go equivalent.

import (
	"math"
	"reflect"
	"testing"

	"github.com/sleepingeight/sj"
	"github.com/sleepingeight/sj/ondemand"
)

// odSTLPointerCase checks *T as a document, as an object field, as a null that
// resets an existing pointer, and as an error that leaves it untouched.
func odSTLPointerCase[T any](t *testing.T, json string, wantCode sj.Code, want T) {
	t.Helper()
	check := func(t *testing.T, got *T, err error) {
		t.Helper()
		if sj.CodeOf(err) != wantCode {
			t.Fatalf("%q error=%v want %v", json, err, wantCode)
		}
		if wantCode == sj.CodeOK {
			if got == nil || !reflect.DeepEqual(*got, want) {
				t.Fatalf("%q got=%v want %v", json, got, want)
			}
		}
	}

	var p ondemand.Parser
	doc, err := p.Iterate([]byte(json))
	if err != nil {
		t.Fatal(err)
	}
	got, err := ondemand.Get[*T](doc.Root())
	check(t, got, err)

	doc, err = p.Iterate([]byte(`{"a":` + json + `}`))
	if err != nil {
		t.Fatal(err)
	}
	field, err := doc.Root().FindField("a")
	if err != nil {
		t.Fatal(err)
	}
	got, err = ondemand.Get[*T](field)
	check(t, got, err)

	// null resets a non-null pointer.
	doc, err = p.Iterate([]byte(`{"a":null}`))
	if err != nil {
		t.Fatal(err)
	}
	field, err = doc.Root().FindField("a")
	if err != nil {
		t.Fatal(err)
	}
	existing := want
	ptr := &existing
	if err := ondemand.Decode(field, &ptr); err != nil {
		t.Fatalf("null reset: %v", err)
	}
	if ptr != nil {
		t.Fatalf("null reset left %v", *ptr)
	}

	// An error leaves an existing value untouched.
	if wantCode != sj.CodeOK {
		doc, err = p.Iterate([]byte(`{"a":` + json + `}`))
		if err != nil {
			t.Fatal(err)
		}
		field, err = doc.Root().FindField("a")
		if err != nil {
			t.Fatal(err)
		}
		existing = want
		ptr = &existing
		if err := ondemand.Decode(field, &ptr); sj.CodeOf(err) != wantCode {
			t.Fatalf("error untouched: %v", err)
		}
		if ptr == nil || !reflect.DeepEqual(*ptr, want) {
			t.Fatalf("error changed pointer to %v", ptr)
		}
	}
}

func TestOnDemandSTLPointersParity(t *testing.T) {
	odSTLPointerCase(t, "true", sj.CodeOK, true)
	odSTLPointerCase(t, "1", sj.CodeIncorrectType, false)
	odSTLPointerCase(t, "-2147483648", sj.CodeOK, int32(math.MinInt32))
	odSTLPointerCase(t, "2147483647", sj.CodeOK, int32(math.MaxInt32))
	odSTLPointerCase(t, "2147483648", sj.CodeNumberOutOfRange, int32(0))
	odSTLPointerCase(t, "-2147483649", sj.CodeNumberOutOfRange, int32(0))
	odSTLPointerCase(t, "4294967297", sj.CodeNumberOutOfRange, int32(0))
	odSTLPointerCase(t, `"1"`, sj.CodeIncorrectType, int32(0))
	odSTLPointerCase(t, "-9223372036854775808", sj.CodeOK, int64(math.MinInt64))
	odSTLPointerCase(t, "9223372036854775808", sj.CodeIncorrectType, int64(0))
	odSTLPointerCase(t, "18446744073709551615", sj.CodeOK, uint64(math.MaxUint64))
	odSTLPointerCase(t, "-1", sj.CodeIncorrectType, uint64(0))
	odSTLPointerCase(t, "1.5", sj.CodeOK, 1.5)
	odSTLPointerCase(t, "true", sj.CodeIncorrectType, 0.0)
	odSTLPointerCase(t, `"h\u00e9llo"`, sj.CodeOK, "héllo")
	odSTLPointerCase(t, "12", sj.CodeIncorrectType, "")
	// std::string_view has no Go equivalent: Go strings are owned copies and
	// RawString is the raw quoted token, not an unescaped view.
}

func TestOnDemandSTLOptionalContainersParity(t *testing.T) {
	var p ondemand.Parser
	{
		doc, err := p.Iterate([]byte(`[3]`))
		if err != nil {
			t.Fatal(err)
		}
		out := &[]int{1, 2}
		if err := ondemand.Decode(doc.Root(), &out); err != nil {
			t.Fatal(err)
		}
		if out == nil || !reflect.DeepEqual(*out, []int{3}) {
			t.Fatalf("out=%v", out)
		}
	}
	{
		doc, err := p.Iterate([]byte(`[1,2,"x"]`))
		if err != nil {
			t.Fatal(err)
		}
		var out *[]int
		if err := ondemand.Decode(doc.Root(), &out); sj.CodeOf(err) != sj.CodeIncorrectType {
			t.Fatalf("error=%v", err)
		}
		if out != nil {
			t.Fatalf("out=%v, want nil", *out)
		}
	}
	{
		doc, err := p.Iterate([]byte(`[1,2,"x"]`))
		if err != nil {
			t.Fatal(err)
		}
		existing := []int{7}
		out := &existing
		if err := ondemand.Decode(doc.Root(), &out); sj.CodeOf(err) != sj.CodeIncorrectType {
			t.Fatalf("error=%v", err)
		}
		if out == nil || !reflect.DeepEqual(*out, []int{7}) {
			t.Fatalf("out=%v, want [7]", out)
		}
	}
	{
		doc, err := p.Iterate([]byte(`{"a":[4,5]}`))
		if err != nil {
			t.Fatal(err)
		}
		field, err := doc.Root().FindField("a")
		if err != nil {
			t.Fatal(err)
		}
		var out *[]int
		if err := ondemand.Decode(field, &out); err != nil {
			t.Fatal(err)
		}
		if out == nil || !reflect.DeepEqual(*out, []int{4, 5}) {
			t.Fatalf("out=%v", out)
		}
	}
}

// odSTLThrowing mirrors throwing_int: it writes x and then fails on negatives.
type odSTLThrowing struct{ X int64 }

func (n *odSTLThrowing) UnmarshalJSONValue(v ondemand.Value) error {
	x, err := v.Int64()
	if err != nil {
		return err
	}
	n.X = x
	if x < 0 {
		return errOdSTLNegative
	}
	return nil
}

var errOdSTLNegative = &odSTLTestError{"negative"}

type odSTLTestError struct{ msg string }

func (e *odSTLTestError) Error() string { return e.msg }

func TestOnDemandSTLOptionalErrorUntouchedParity(t *testing.T) {
	var p ondemand.Parser
	for _, engaged := range []bool{false, true} {
		doc, err := p.Iterate([]byte(`{"a":-1}`))
		if err != nil {
			t.Fatal(err)
		}
		field, err := doc.Root().FindField("a")
		if err != nil {
			t.Fatal(err)
		}
		var out *odSTLThrowing
		if engaged {
			out = &odSTLThrowing{X: 42}
		}
		err = ondemand.Decode(field, &out)
		if err == nil {
			t.Fatal("expected the custom error")
		}
		if (out != nil) != engaged {
			t.Fatalf("engaged=%v out=%v", engaged, out)
		}
		if engaged && out.X != 42 {
			t.Fatalf("out.X=%d want 42", out.X)
		}
	}
	doc, err := p.Iterate([]byte(`{"a":5}`))
	if err != nil {
		t.Fatal(err)
	}
	field, err := doc.Root().FindField("a")
	if err != nil {
		t.Fatal(err)
	}
	var out *odSTLThrowing
	if err := ondemand.Decode(field, &out); err != nil {
		t.Fatal(err)
	}
	if out == nil || out.X != 5 {
		t.Fatalf("out=%v", out)
	}
}

func TestOnDemandSTLMapDeserializationParity(t *testing.T) {
	const json = `{
    "settings": {
      "timeout": 30,
      "retries": 3,
      "escaped\nkey": 42
    },
    "nested": {
      "inner": {
        "alpha": 100,
        "beta": 200
      }
    }
  }`
	var p ondemand.Parser
	doc, err := p.Iterate([]byte(json))
	if err != nil {
		t.Fatal(err)
	}
	settings, err := doc.Root().FindField("settings")
	if err != nil {
		t.Fatal(err)
	}
	settingsMap, err := ondemand.Get[map[string]int](settings)
	if err != nil {
		t.Fatal(err)
	}
	want := map[string]int{"timeout": 30, "retries": 3, "escaped\nkey": 42}
	if !reflect.DeepEqual(settingsMap, want) {
		t.Fatalf("settings=%v want %v", settingsMap, want)
	}

	// Root map decode replaces pre-existing content.
	rootMap := map[string]int{"existing": 999}
	if err := ondemand.Unmarshal([]byte(`{"a": 1, "b": 2, "c": 3}`), &rootMap); err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(rootMap, map[string]int{"a": 1, "b": 2, "c": 3}) {
		t.Fatalf("root map=%v", rootMap)
	}

	// From an object directly.
	doc, err = p.Iterate([]byte(`{"a": 1, "b": 2, "c": 3}`))
	if err != nil {
		t.Fatal(err)
	}
	obj, err := doc.Root().Object()
	if err != nil {
		t.Fatal(err)
	}
	var objMap map[string]int
	if err := ondemand.Decode(obj.Value(), &objMap); err != nil {
		t.Fatal(err)
	}
	if len(objMap) != 3 || objMap["a"] != 1 {
		t.Fatalf("obj map=%v", objMap)
	}

	// A non-object value gives INCORRECT_TYPE and preserves the map.
	preserved := map[string]int{"kept": 123}
	if err := ondemand.Unmarshal(
		[]byte(`[1, 2, 3]`),
		&preserved,
	); sj.CodeOf(
		err,
	) != sj.CodeIncorrectType {
		t.Fatalf("non-object error=%v", err)
	}
	if !reflect.DeepEqual(preserved, map[string]int{"kept": 123}) {
		t.Fatalf("preserved=%v", preserved)
	}

	// A field value that fails conversion reports INCORRECT_TYPE.
	var errMap map[string]int
	if err := ondemand.Unmarshal(
		[]byte(`{"a": 1, "b": "not_an_int"}`),
		&errMap,
	); sj.CodeOf(
		err,
	) != sj.CodeIncorrectType {
		t.Fatalf("bad field error=%v", err)
	}

	// A non-trivial mapped type.
	var vecMap map[string][]int
	if err := ondemand.Unmarshal(
		[]byte(`{"odds": [1, 3, 5], "evens": [2, 4, 6]}`),
		&vecMap,
	); err != nil {
		t.Fatal(err)
	}
	if len(vecMap) != 2 || len(vecMap["odds"]) != 3 || vecMap["odds"][0] != 1 ||
		len(vecMap["evens"]) != 3 || vecMap["evens"][2] != 6 {
		t.Fatalf("vec map=%v", vecMap)
	}
}

func TestOnDemandSTLVectorCapacityParity(t *testing.T) {
	var p ondemand.Parser
	var sb []byte
	sb = append(sb, '[')
	for i := range 30000 {
		if i != 0 {
			sb = append(sb, ',')
		}
		sb = append(sb, '"', 'x', '"')
	}
	sb = append(sb, ']')
	doc, err := p.Iterate(sb)
	if err != nil {
		t.Fatal(err)
	}
	var first []string
	if err := ondemand.Decode(doc.Root(), &first); err != nil {
		t.Fatal(err)
	}
	if len(first) != 30000 {
		t.Fatalf("first len=%d", len(first))
	}
	doc, err = p.Iterate([]byte(`["y"]`))
	if err != nil {
		t.Fatal(err)
	}
	var second []string
	if err := ondemand.Decode(doc.Root(), &second); err != nil {
		t.Fatal(err)
	}
	if len(second) != 1 || second[0] != "y" {
		t.Fatalf("second=%v", second)
	}
	if cap(second) > 2 {
		t.Errorf("second capacity=%d, want <= 2", cap(second))
	}

	for _, n := range []int{3, 1, 8, 0, 5, 64, 2} {
		var json []byte
		json = append(json, '[')
		for i := range n {
			if i != 0 {
				json = append(json, ',')
			}
			json = append(json, '"')
			json = append(json, "s"...)
			json = append(json, []byte(odItoa(n)+"_"+odItoa(i))...)
			json = append(json, '"')
		}
		json = append(json, ']')
		doc, err := p.Iterate(json)
		if err != nil {
			t.Fatal(err)
		}
		var out []string
		if err := ondemand.Decode(doc.Root(), &out); err != nil {
			t.Fatal(err)
		}
		if len(out) != n {
			t.Fatalf("n=%d len=%d", n, len(out))
		}
		for i := range n {
			if out[i] != "s"+odItoa(n)+"_"+odItoa(i) {
				t.Fatalf("n=%d out[%d]=%q", n, i, out[i])
			}
		}
		if cap(out) > 2*n {
			t.Errorf("n=%d capacity=%d, want <= %d", n, cap(out), 2*n)
		}
	}
}

func odItoa(n int) string {
	if n == 0 {
		return "0"
	}
	var buf [20]byte
	i := len(buf)
	for n > 0 {
		i--
		buf[i] = byte('0' + n%10)
		n /= 10
	}
	return string(buf[i:])
}

func TestOnDemandSTLAppendMadnessParity(t *testing.T) {
	// C++ appends each "codes" array to one vector across both objects. Go
	// Decode replaces the slice on every call, so only the last array remains.
	doc, err := new(ondemand.Parser).Iterate([]byte(`[ { "codes": [1,2,3,4,18,19] },
            { "codes": [1,3,4,111,1111] } ]`))
	if err != nil {
		t.Fatal(err)
	}
	arr, err := doc.Root().Array()
	if err != nil {
		t.Fatal(err)
	}
	var codes []uint16
	for {
		val, ok, err := arr.Next()
		if err != nil {
			t.Fatal(err)
		}
		if !ok {
			break
		}
		obj, err := val.Object()
		if err != nil {
			t.Fatal(err)
		}
		field, err := obj.FindField("codes")
		if err != nil {
			t.Fatal(err)
		}
		if err := ondemand.Decode(field, &codes); err != nil {
			t.Fatal(err)
		}
	}
	if len(codes) != 11 {
		t.Errorf("codes=%v, want 11 appended elements", codes)
	} else if codes[5] != 19 || codes[7] != 3 || codes[9] != 111 {
		t.Errorf("codes=%v, want C++ append order", codes)
	}
}
