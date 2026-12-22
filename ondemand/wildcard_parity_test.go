package ondemand_test

// Ports tests/ondemand/ondemand_wildcard_tests.cpp.

import (
	"strings"
	"testing"

	"github.com/sleepingeight/sj"
	"github.com/sleepingeight/sj/ondemand"
)

// odWildcardInts runs a wildcard walk and keeps the int64 values that read
// successfully, as the C++ callbacks do.
func odWildcardInts(t *testing.T, run func(func(ondemand.Value) error) error) []int64 {
	t.Helper()
	var out []int64
	err := run(func(v ondemand.Value) error {
		if n, err := v.Int64(); err == nil {
			out = append(out, n)
		}
		return nil
	})
	if err != nil {
		t.Fatalf("wildcard walk: %v", err)
	}
	return out
}

func odWildcardStrings(t *testing.T, run func(func(ondemand.Value) error) error) []string {
	t.Helper()
	var out []string
	err := run(func(v ondemand.Value) error {
		if s, err := v.String(); err == nil {
			out = append(out, s)
		}
		return nil
	})
	if err != nil {
		t.Fatalf("wildcard walk: %v", err)
	}
	return out
}

func TestOnDemandWildcardArrayBasicParity(t *testing.T) {
	doc, err := new(ondemand.Parser).Iterate([]byte(`{
      "books": [
        {"title": "Book A", "price": 10},
        {"title": "Book B", "price": 15},
        {"title": "Book C", "price": 20}
      ]
    }`))
	if err != nil {
		t.Fatal(err)
	}
	titles := odWildcardStrings(t, func(fn func(ondemand.Value) error) error {
		return doc.ForEachAtPathWithWildcard("$.books[*].title", fn)
	})
	want := []string{"Book A", "Book B", "Book C"}
	if len(titles) != len(want) {
		t.Fatalf("titles=%v", titles)
	}
	for i := range want {
		if titles[i] != want[i] {
			t.Fatalf("titles=%v want %v", titles, want)
		}
	}
}

func TestOnDemandWildcardArrayNumbersParity(t *testing.T) {
	doc, err := new(ondemand.Parser).Iterate([]byte(`{"prices": [10, 20, 30, 40, 50]}`))
	if err != nil {
		t.Fatal(err)
	}
	var prices []uint64
	err = doc.ForEachAtPathWithWildcard("$.prices[*]", func(v ondemand.Value) error {
		if p, err := v.Uint64(); err == nil {
			prices = append(prices, p)
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	if len(prices) != 5 || prices[0] != 10 || prices[2] != 30 || prices[4] != 50 {
		t.Fatalf("prices=%v", prices)
	}
}

func TestOnDemandWildcardObjectBasicParity(t *testing.T) {
	doc, err := new(ondemand.Parser).Iterate([]byte(`{
      "users": {
        "user1": {"name": "Alice", "age": 30},
        "user2": {"name": "Bob", "age": 25},
        "user3": {"name": "Charlie", "age": 35}
      }
    }`))
	if err != nil {
		t.Fatal(err)
	}
	names := map[string]bool{}
	err = doc.ForEachAtPathWithWildcard("$.users.*.name", func(v ondemand.Value) error {
		if s, err := v.String(); err == nil {
			names[s] = true
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	if len(names) != 3 || !names["Alice"] || !names["Bob"] || !names["Charlie"] {
		t.Fatalf("names=%v", names)
	}
}

func TestOnDemandWildcardCombinedParity(t *testing.T) {
	doc, err := new(ondemand.Parser).Iterate([]byte(`{
      "departments": {
        "engineering": {
          "employees": [
            {"name": "Alice", "salary": 100000},
            {"name": "Bob", "salary": 95000}
          ]
        },
        "sales": {
          "employees": [
            {"name": "Charlie", "salary": 80000},
            {"name": "Diana", "salary": 85000}
          ]
        }
      }
    }`))
	if err != nil {
		t.Fatal(err)
	}
	var total uint64
	var count int
	err = doc.ForEachAtPathWithWildcard(
		"$.departments.*.employees[*].salary",
		func(v ondemand.Value) error {
			if n, err := v.Uint64(); err == nil {
				total += n
				count++
			}
			return nil
		},
	)
	if err != nil {
		t.Fatal(err)
	}
	if count != 4 || total != 360000 {
		t.Fatalf("count=%d total=%d", count, total)
	}
}

func TestOnDemandWildcardEmptyContainersParity(t *testing.T) {
	for _, tc := range []struct {
		json string
		path string
	}{
		{`{"items": []}`, "$.items[*].name"},
		{`{"users": {}}`, "$.users.*.name"},
	} {
		doc, err := new(ondemand.Parser).Iterate([]byte(tc.json))
		if err != nil {
			t.Fatal(err)
		}
		count := 0
		if err := doc.ForEachAtPathWithWildcard(tc.path, func(ondemand.Value) error {
			count++
			return nil
		}); err != nil {
			t.Fatalf("%s: %v", tc.path, err)
		}
		if count != 0 {
			t.Fatalf("%s matches=%d, want 0", tc.path, count)
		}
	}
}

func TestOnDemandWildcardOnScalarErrorParity(t *testing.T) {
	doc, err := new(ondemand.Parser).Iterate([]byte(`{"data": 123}`))
	if err != nil {
		t.Fatal(err)
	}
	err = doc.ForEachAtPathWithWildcard("$.data[*]", func(ondemand.Value) error { return nil })
	if sj.CodeOf(err) != sj.CodeInvalidJSONPointer {
		t.Fatalf("error=%v, want invalid JSON pointer", err)
	}
}

func TestOnDemandWildcardNestedArraysParity(t *testing.T) {
	doc, err := new(ondemand.Parser).Iterate([]byte(`{
      "matrix": [
        [1, 2, 3],
        [4, 5, 6],
        [7, 8, 9]
      ]
    }`))
	if err != nil {
		t.Fatal(err)
	}
	count := 0
	if err := doc.ForEachAtPathWithWildcard("$.matrix[*]", func(ondemand.Value) error {
		count++
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	if count != 3 {
		t.Fatalf("count=%d, want 3", count)
	}
}

func TestOnDemandWildcardNestedObjectsParity(t *testing.T) {
	doc, err := new(ondemand.Parser).Iterate([]byte(`{
      "data": [
        {"info": {"id": 1, "status": "active"}},
        {"info": {"id": 2, "status": "inactive"}},
        {"info": {"id": 3, "status": "active"}}
      ]
    }`))
	if err != nil {
		t.Fatal(err)
	}
	statuses := odWildcardStrings(t, func(fn func(ondemand.Value) error) error {
		return doc.ForEachAtPathWithWildcard("$.data[*].info.status", fn)
	})
	want := []string{"active", "inactive", "active"}
	if len(statuses) != len(want) {
		t.Fatalf("statuses=%v", statuses)
	}
	for i := range want {
		if statuses[i] != want[i] {
			t.Fatalf("statuses=%v want %v", statuses, want)
		}
	}
}

func TestOnDemandWildcardMixedTypesParity(t *testing.T) {
	doc, err := new(ondemand.Parser).Iterate([]byte(`{
      "mixed": [42, "hello", {"key": "value"}, [1, 2, 3], true, null]
    }`))
	if err != nil {
		t.Fatal(err)
	}
	count := 0
	if err := doc.ForEachAtPathWithWildcard("$.mixed[*]", func(ondemand.Value) error {
		count++
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	if count != 6 {
		t.Fatalf("count=%d, want 6", count)
	}
}

func TestOnDemandWildcardNonexistentFieldParity(t *testing.T) {
	doc, err := new(ondemand.Parser).Iterate([]byte(`{
      "data": [
        {"name": "Alice"},
        {"name": "Bob"},
        {"other": "field"}
      ]
    }`))
	if err != nil {
		t.Fatal(err)
	}
	var names []string
	err = doc.ForEachAtPathWithWildcard("$.data[*].name", func(v ondemand.Value) error {
		if s, err := v.String(); err == nil {
			names = append(names, s)
		}
		return nil
	})
	// The C++ test accepts an error or partial results; Go skips the missing
	// branch and succeeds.
	if err != nil {
		return
	}
	if len(names) < 2 {
		t.Fatalf("names=%v, want at least two", names)
	}
}

func TestOnDemandWildcardRootArrayParity(t *testing.T) {
	doc, err := new(ondemand.Parser).Iterate([]byte(`[
      {"id": 1, "name": "Item 1"},
      {"id": 2, "name": "Item 2"},
      {"id": 3, "name": "Item 3"}
    ]`))
	if err != nil {
		t.Fatal(err)
	}
	names := odWildcardStrings(t, func(fn func(ondemand.Value) error) error {
		return doc.ForEachAtPathWithWildcard("$[*].name", fn)
	})
	want := []string{"Item 1", "Item 2", "Item 3"}
	if len(names) != len(want) {
		t.Fatalf("names=%v", names)
	}
	for i := range want {
		if names[i] != want[i] {
			t.Fatalf("names=%v want %v", names, want)
		}
	}
}

func TestOnDemandWildcardRawJSONIssue2684Parity(t *testing.T) {
	doc, err := new(ondemand.Parser).Iterate(
		[]byte(`[{"tag_meta":{"meta_code":2000211,"meta_value":""},"tag_value":""}]`),
	)
	if err != nil {
		t.Fatal(err)
	}
	count := 0
	rawOK := true
	if err := doc.ForEachAtPathWithWildcard("$[*].tag_meta", func(v ondemand.Value) error {
		count++
		raw, err := v.RawJSON()
		if err != nil {
			rawOK = false
			return nil
		}
		const expected = `{"meta_code":2000211,"meta_value":""}`
		if string(raw) != expected || strings.Contains(string(raw), "tag_value") {
			rawOK = false
		}
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	if count != 1 || !rawOK {
		t.Fatalf("count=%d rawOK=%v", count, rawOK)
	}
}

func TestOnDemandWildcardUnterminatedBracketQuoteParity(t *testing.T) {
	json := []byte(`{"a": [1, 2, 3], "ok": 1, "address": {"city": "Nara"}}`)
	malformed := []string{
		`$["a*`, `$['a*`, `$["a"`, `$['a'`, `$["unterminated`, `$['unterminated`,
		`$["a"]["b`, `$["a"]['b`, `$["`, `$['`, `$["*`, `$['*`,
	}
	for _, path := range malformed {
		doc, err := new(ondemand.Parser).Iterate(json)
		if err != nil {
			t.Fatal(err)
		}
		err = doc.ForEachAtPathWithWildcard(path, func(ondemand.Value) error { return nil })
		if sj.CodeOf(err) != sj.CodeInvalidJSONPointer {
			t.Errorf("path %q error=%v, want invalid JSON pointer", path, err)
		}
	}

	doc, err := new(ondemand.Parser).Iterate(json)
	if err != nil {
		t.Fatal(err)
	}
	var got int64
	count := 0
	if err := doc.ForEachAtPathWithWildcard(`$["ok"]`, func(v ondemand.Value) error {
		count++
		if n, err := v.Int64(); err == nil {
			got = n
		} else {
			got = -1
		}
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	if count != 1 || got != 1 {
		t.Fatalf("ok: count=%d got=%d", count, got)
	}

	doc, err = new(ondemand.Parser).Iterate(json)
	if err != nil {
		t.Fatal(err)
	}
	var city string
	count = 0
	if err := doc.ForEachAtPathWithWildcard(`$['address'].city`, func(v ondemand.Value) error {
		count++
		if s, err := v.String(); err == nil {
			city = s
		}
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	if count != 1 || city != "Nara" {
		t.Fatalf("city: count=%d city=%q", count, city)
	}

	// A root array document must not treat a malformed key as index 0.
	doc, err = new(ondemand.Parser).Iterate([]byte(`[{"name":"x"}]`))
	if err != nil {
		t.Fatal(err)
	}
	if err := doc.ForEachAtPathWithWildcard(`$["a*`, func(ondemand.Value) error {
		return nil
	}); sj.CodeOf(err) != sj.CodeInvalidJSONPointer {
		t.Fatalf("root array malformed error=%v", err)
	}
}

func TestOnDemandWildcardMalformedDeterministicFuzzParity(t *testing.T) {
	json := []byte(`{"a":{"b":[1,2,3]},"x":1}`)
	seeds := []string{
		`$["a*`, `$['a*`, `$["a"][*]`, `$['a'][*]`, `$[*]["b*`, `$["a"]["b*`,
		`$[*].*`, `$.a["b*`, `$["`, `$['`, `$["a]`, `$['a]`, `$[""]`, `$['']`,
	}
	for _, seed := range seeds {
		for length := 1; length <= len(seed); length++ {
			doc, err := new(ondemand.Parser).Iterate(json)
			if err != nil {
				t.Fatal(err)
			}
			// Any error code is acceptable for a truncated path, but it must
			// not panic.
			_ = doc.ForEachAtPathWithWildcard(seed[:length], func(ondemand.Value) error {
				return nil
			})
		}
	}
	doc, err := new(ondemand.Parser).Iterate(json)
	if err != nil {
		t.Fatal(err)
	}
	count := 0
	if err := doc.ForEachAtPathWithWildcard("$.a.b[*]", func(ondemand.Value) error {
		count++
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	if count != 3 {
		t.Fatalf("count=%d, want 3", count)
	}
}

func TestOnDemandWildcardDeeplyNestedParity(t *testing.T) {
	const depthLimit = 16
	// Within the limit.
	{
		n := depthLimit - 2
		json := strings.Repeat("[", n) + "1" + strings.Repeat("]", n)
		path := "$" + strings.Repeat("[*]", n)
		var p ondemand.Parser
		p.Allocate(len(json), depthLimit)
		doc, err := p.Iterate([]byte(json))
		if err != nil {
			t.Fatal(err)
		}
		count := 0
		if err := doc.ForEachAtPathWithWildcard(path, func(ondemand.Value) error {
			count++
			return nil
		}); err != nil {
			t.Fatalf("within limit: %v", err)
		}
		if count != 1 {
			t.Fatalf("within limit count=%d, want 1", count)
		}
	}
	for _, n := range []int{2000, 50000} {
		json := strings.Repeat("[", n) + "1" + strings.Repeat("]", n)
		path := "$" + strings.Repeat("[*]", n)
		var p ondemand.Parser
		p.Allocate(len(json), depthLimit)
		doc, err := p.Iterate([]byte(json))
		if err != nil {
			// A depth error at iterate time is the same clean failure.
			if sj.CodeOf(err) != sj.CodeDepth {
				t.Fatalf("arrays depth %d iterate: %v", n, err)
			}
			continue
		}
		if err := doc.ForEachAtPathWithWildcard(path, func(ondemand.Value) error {
			return nil
		}); sj.CodeOf(err) != sj.CodeDepth {
			t.Fatalf("arrays depth %d error=%v, want depth", n, err)
		}
	}
	{
		const n = 50000
		var sb strings.Builder
		var tail strings.Builder
		for range n {
			sb.WriteString(`{"a":`)
			tail.WriteString("}")
		}
		sb.WriteString("1")
		sb.WriteString(tail.String())
		json := sb.String()
		path := "$" + strings.Repeat(".a", n)
		var p ondemand.Parser
		p.Allocate(len(json), depthLimit)
		doc, err := p.Iterate([]byte(json))
		if err != nil {
			if sj.CodeOf(err) != sj.CodeDepth {
				t.Fatalf("objects iterate: %v", err)
			}
			return
		}
		if err := doc.ForEachAtPathWithWildcard(path, func(ondemand.Value) error {
			return nil
		}); sj.CodeOf(err) != sj.CodeDepth {
			t.Fatalf("objects error=%v, want depth", err)
		}
	}
}

func TestOnDemandWildcardSkipNonmatchingIssue2906Parity(t *testing.T) {
	t.Run("missing field in array wildcard", func(t *testing.T) {
		doc, err := new(
			ondemand.Parser,
		).Iterate([]byte(`{"items":[{"id":1},{"other":2},{"id":3},{"id":4}]}`))
		if err != nil {
			t.Fatal(err)
		}
		ids := odWildcardInts(t, func(fn func(ondemand.Value) error) error {
			return doc.ForEachAtPathWithWildcard("$.items[*].id", fn)
		})
		want := []int64{1, 3, 4}
		if len(ids) != len(want) {
			t.Fatalf("ids=%v", ids)
		}
		for i := range want {
			if ids[i] != want[i] {
				t.Fatalf("ids=%v want %v", ids, want)
			}
		}
	})
	t.Run("missing field in object wildcard", func(t *testing.T) {
		doc, err := new(
			ondemand.Parser,
		).Iterate([]byte(`{"k1":{"id":1},"k2":{"other":2},"k3":{"id":3}}`))
		if err != nil {
			t.Fatal(err)
		}
		ids := odWildcardInts(t, func(fn func(ondemand.Value) error) error {
			return doc.ForEachAtPathWithWildcard("$.*.id", fn)
		})
		want := []int64{1, 3}
		if len(ids) != len(want) || ids[0] != want[0] || ids[1] != want[1] {
			t.Fatalf("ids=%v want %v", ids, want)
		}
	})
	t.Run("deeper missing field", func(t *testing.T) {
		doc, err := new(ondemand.Parser).Iterate(
			[]byte(`{"items":[{"a":{"b":1}},{"a":{}},{"a":123},{"a":{"b":4}}]}`),
		)
		if err != nil {
			t.Fatal(err)
		}
		vals := odWildcardInts(t, func(fn func(ondemand.Value) error) error {
			return doc.ForEachAtPathWithWildcard("$.items[*].a.b", fn)
		})
		want := []int64{1, 4}
		if len(vals) != len(want) || vals[0] != want[0] || vals[1] != want[1] {
			t.Fatalf("vals=%v want %v", vals, want)
		}
	})
	t.Run("scalar and array elements", func(t *testing.T) {
		doc, err := new(ondemand.Parser).Iterate([]byte(`{"items":[{"id":1},42,[1,2],{"id":3}]}`))
		if err != nil {
			t.Fatal(err)
		}
		ids := odWildcardInts(t, func(fn func(ondemand.Value) error) error {
			return doc.ForEachAtPathWithWildcard("$.items[*].id", fn)
		})
		want := []int64{1, 3}
		if len(ids) != len(want) || ids[0] != want[0] || ids[1] != want[1] {
			t.Fatalf("ids=%v want %v", ids, want)
		}
	})
	t.Run("array index after wildcard", func(t *testing.T) {
		doc, err := new(
			ondemand.Parser,
		).Iterate([]byte(`{"items":[[10,20],[],{"not":"array"},[30,40]]}`))
		if err != nil {
			t.Fatal(err)
		}
		firsts := odWildcardInts(t, func(fn func(ondemand.Value) error) error {
			return doc.ForEachAtPathWithWildcard("$.items[*][0]", fn)
		})
		want := []int64{10, 30}
		if len(firsts) != len(want) || firsts[0] != want[0] || firsts[1] != want[1] {
			t.Fatalf("firsts=%v want %v", firsts, want)
		}
	})
	t.Run("missing field before wildcard", func(t *testing.T) {
		doc, err := new(ondemand.Parser).Iterate([]byte(`{"items":[{"id":1}]}`))
		if err != nil {
			t.Fatal(err)
		}
		count := 0
		if err := doc.ForEachAtPathWithWildcard("$.missing[*].id", func(ondemand.Value) error {
			count++
			return nil
		}); err != nil {
			t.Fatal(err)
		}
		if count != 0 {
			t.Fatalf("count=%d, want 0", count)
		}
	})
	t.Run("plain index segments", func(t *testing.T) {
		doc, err := new(ondemand.Parser).Iterate([]byte(`{"matrix":[[10,20],[30,40]]}`))
		if err != nil {
			t.Fatal(err)
		}
		var val int64
		count := 0
		if err := doc.ForEachAtPathWithWildcard("$.matrix[0][1]", func(v ondemand.Value) error {
			count++
			if n, err := v.Int64(); err == nil {
				val = n
			} else {
				val = -1
			}
			return nil
		}); err != nil {
			t.Fatal(err)
		}
		if count != 1 || val != 20 {
			t.Fatalf("count=%d val=%d", count, val)
		}
	})
}

func TestOnDemandWildcardIndexSegmentValidationParity(t *testing.T) {
	json := []byte(`{"a":[10,20,30],"items":[{"a":[1,2]},{"a":[3]}]}`)
	cases := []struct {
		path  string
		code  sj.Code
		count int
	}{
		{"$.a[1]", sj.CodeOK, 1},
		{"$.a[01]", sj.CodeInvalidJSONPointer, 0},
		{"$.a[007]", sj.CodeInvalidJSONPointer, 0},
		{"$.a[3]", sj.CodeIndexOutOfBounds, 0},
		{"$.a[18446744073709551616]", sj.CodeIndexOutOfBounds, 0},
		{"$.a[18446744073709551618]", sj.CodeIndexOutOfBounds, 0},
		{"$.a.18446744073709551618", sj.CodeIndexOutOfBounds, 0},
		{"$.items[*].a[1]", sj.CodeOK, 1},
		{"$.items[*].a[01]", sj.CodeOK, 0},
		{"$.items[*].a[18446744073709551617]", sj.CodeOK, 0},
		{"$.a[9][*]", sj.CodeOK, 0},
	}
	for _, tc := range cases {
		doc, err := new(ondemand.Parser).Iterate(json)
		if err != nil {
			t.Fatal(err)
		}
		count := 0
		err = doc.ForEachAtPathWithWildcard(tc.path, func(ondemand.Value) error {
			count++
			return nil
		})
		if sj.CodeOf(err) != tc.code {
			t.Errorf("%s error=%v, want %v", tc.path, err, tc.code)
		}
		if count != tc.count {
			t.Errorf("%s count=%d, want %d", tc.path, count, tc.count)
		}
	}
}

func TestOnDemandWildcardMalformedPathAfterWildcardParity(t *testing.T) {
	malformed := []string{
		`$.a[*]['b`, `$.a[*][1`, `$.a[*][1x]`, `$.a[*][b]`, `$.a[*].b[`,
		`$.a[*]b`, `$.*.b[0`, `$.a[*][*`, `$[*]x`, `$.missing[*][1`,
	}
	for _, source := range []string{
		`{"a":[{"b":[1]},{"b":[2]}]}`, `[[{"b":[1]}]]`, `[]`, `5`,
	} {
		for _, path := range malformed {
			doc, err := new(ondemand.Parser).Iterate([]byte(source))
			if err != nil {
				t.Fatal(err)
			}
			count := 0
			err = doc.ForEachAtPathWithWildcard(path, func(ondemand.Value) error {
				count++
				return nil
			})
			if sj.CodeOf(err) != sj.CodeInvalidJSONPointer {
				t.Errorf("%s %s error=%v, want invalid pointer", source, path, err)
			}
			if count != 0 {
				t.Errorf("%s %s count=%d, want 0", source, path, count)
			}
		}
	}
	// The array, object and value entry points check the path too.
	doc, err := new(ondemand.Parser).Iterate([]byte(`{"o":{"a":[{"b":1}]},"v":[[{"b":1}]]}`))
	if err != nil {
		t.Fatal(err)
	}
	o, err := doc.Root().FindField("o")
	if err != nil {
		t.Fatal(err)
	}
	obj, err := o.Object()
	if err != nil {
		t.Fatal(err)
	}
	if err := obj.ForEachAtPathWithWildcard(`$.a[*]['b`, func(ondemand.Value) error {
		return nil
	}); sj.CodeOf(err) != sj.CodeInvalidJSONPointer {
		t.Errorf("object error=%v", err)
	}
	v, err := doc.Root().FindField("v")
	if err != nil {
		t.Fatal(err)
	}
	if err := v.ForEachAtPathWithWildcard(`$[*][*]['b`, func(ondemand.Value) error {
		return nil
	}); sj.CodeOf(err) != sj.CodeInvalidJSONPointer {
		t.Errorf("value error=%v", err)
	}
	arr, err := v.Array()
	if err != nil {
		t.Fatal(err)
	}
	if err := arr.ForEachAtPathWithWildcard(`$[*][*]['b`, func(ondemand.Value) error {
		return nil
	}); sj.CodeOf(err) != sj.CodeInvalidJSONPointer {
		t.Errorf("array error=%v", err)
	}
}

func TestOnDemandWildcardLongPathAfterWildcardsParity(t *testing.T) {
	var sb strings.Builder
	sb.WriteString("[")
	for i := range 2000 {
		if i > 0 {
			sb.WriteString(",")
		}
		sb.WriteString(`[{"k":[7]},{"k":[8]},{"j":0},3,{"k":[]}]`)
	}
	sb.WriteString("]")
	doc, err := new(ondemand.Parser).Iterate([]byte(sb.String()))
	if err != nil {
		t.Fatal(err)
	}
	var values []int64
	if err := doc.ForEachAtPathWithWildcard("$.*.*.k[0]", func(v ondemand.Value) error {
		if n, err := v.Int64(); err == nil {
			values = append(values, n)
		}
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	if len(values) != 4000 || values[0] != 7 || values[1] != 8 {
		t.Fatalf("values len=%d first=%v", len(values), values[:min(len(values), 2)])
	}
	count := 0
	if err := doc.ForEachAtPathWithWildcard("$.*.*.k.*", func(ondemand.Value) error {
		count++
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	if count != 4000 {
		t.Fatalf("count=%d, want 4000", count)
	}
	longKey := strings.Repeat("x", 1000000)
	count = 0
	if err := doc.ForEachAtPathWithWildcard("$.*.*."+longKey, func(ondemand.Value) error {
		count++
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	if count != 0 {
		t.Fatalf("long key count=%d", count)
	}
	count = 0
	if err := doc.ForEachAtPathWithWildcard("$.*.*.k."+longKey+".*", func(ondemand.Value) error {
		count++
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	if count != 0 {
		t.Fatalf("long key after k count=%d", count)
	}
}

func TestOnDemandWildcardRootSelectorParity(t *testing.T) {
	doc, err := new(ondemand.Parser).Iterate([]byte(`{"a":{"b":1},"c":[1,2]}`))
	if err != nil {
		t.Fatal(err)
	}
	var found []string
	collect := func(v ondemand.Value) error {
		if raw, err := v.RawJSON(); err == nil {
			found = append(found, string(raw))
		}
		return nil
	}
	if err := doc.ForEachAtPathWithWildcard("$", collect); err != nil {
		t.Fatal(err)
	}
	if len(found) != 1 || found[0] != `{"a":{"b":1},"c":[1,2]}` {
		t.Fatalf("found=%v", found)
	}
	found = nil
	a, err := doc.AtPath("$.a")
	if err != nil {
		t.Fatal(err)
	}
	if err := a.ForEachAtPathWithWildcard("$", collect); err != nil {
		t.Fatal(err)
	}
	if len(found) != 1 || found[0] != `{"b":1}` {
		t.Fatalf("found=%v", found)
	}
	// A scalar document cannot be used as a value.
	scalarDoc, err := new(ondemand.Parser).Iterate([]byte(`42`))
	if err != nil {
		t.Fatal(err)
	}
	found = nil
	if err := scalarDoc.ForEachAtPathWithWildcard(
		"$",
		collect,
	); sj.CodeOf(
		err,
	) != sj.CodeScalarDocumentAsValue {
		t.Fatalf("scalar error=%v", err)
	}
	if len(found) != 0 {
		t.Fatalf("scalar found=%v", found)
	}
}
