package decode

import (
	"fmt"
	"math"
	"math/rand"
	"os"
	"path/filepath"
	"reflect"
	"testing"
)

func errSignature(err error) string {
	if err == nil {
		return "<nil>"
	}
	return fmt.Sprintf("%T: %v", err, err)
}

func deepEqualJSONValue(a, b any) bool {
	switch x := a.(type) {
	case nil:
		return b == nil
	case bool:
		y, ok := b.(bool)
		return ok && x == y
	case string:
		y, ok := b.(string)
		return ok && x == y
	case float64:
		y, ok := b.(float64)
		return ok && math.Float64bits(x) == math.Float64bits(y)
	case int64:
		y, ok := b.(int64)
		return ok && x == y
	case uint64:
		y, ok := b.(uint64)
		return ok && x == y
	case []any:
		y, ok := b.([]any)
		if !ok || len(x) != len(y) || (x == nil) != (y == nil) {
			return false
		}
		for i := range x {
			if !deepEqualJSONValue(x[i], y[i]) {
				return false
			}
		}
		return true
	case map[string]any:
		y, ok := b.(map[string]any)
		if !ok || len(x) != len(y) {
			return false
		}
		for k, v := range x {
			yv, found := y[k]
			if !found || !deepEqualJSONValue(v, yv) {
				return false
			}
		}
		return true
	}
	return reflect.DeepEqual(a, b)
}

// checkAnyParity compares two UnmarshalJSON runs for one input. The error
// must be the same. The value must be the same, bitwise for floats. On
// failure, the call must not change *out.
func checkAnyParity(t *testing.T, b []byte) {
	t.Helper()
	var got any = "sentinel"
	var want any = "sentinel"
	var errNew, errOld error

	func() {
		defer func() {
			if r := recover(); r != nil {
				t.Fatalf("validating path panicked on %q: %v", b, r)
			}
		}()
		errNew = UnmarshalJSON(b, &got)
	}()
	func() {
		defer func() {
			if r := recover(); r != nil {
				t.Fatalf("pre-pass path panicked on %q: %v", b, r)
			}
		}()
		errOld = UnmarshalJSON(b, &want)
	}()

	if errSignature(errNew) != errSignature(errOld) {
		t.Fatalf(
			"error mismatch on %q: new=%s old=%s",
			b, errSignature(errNew), errSignature(errOld),
		)
	}
	if errOld == nil {
		if !deepEqualJSONValue(got, want) {
			t.Fatalf("value mismatch on %q: new=%#v old=%#v", b, got, want)
		}
	} else if got != "sentinel" {
		t.Fatalf("output mutated on error for %q: %#v (err=%v)", b, got, errOld)
	}
}

// usesValidatingAnyPath reports whether tryDecodeRootAnyValidating completes
// for b. Tests use it to check that valid inputs skip the pre-pass.
func usesValidatingAnyPath(t *testing.T, b []byte) bool {
	t.Helper()
	p := borrowParser()
	defer releaseParser(p)
	v, err := p.iterate(b)
	if err != nil || v.it == nil {
		return false
	}
	var out any
	return tryDecodeRootAnyValidating(v, &out)
}

func TestUnmarshalAnyValidatingExplicit(t *testing.T) {
	valid := []string{
		`null`, `true`, `false`, `0`, `-0`, `-0.0`, `1`, `-1`, `1.5`, `-2.25`,
		`1e3`, `1E+3`, `1e-3`, `1.7976931348623157e308`, `5e-324`,
		`9007199254740993`, `123456789012345678901234567890`,
		`""`, `"abc"`, `"a\nb\t\""`, `"\\"`, `"\u0041"`, `"\ud83d\ude00"`,
		`"\ud800"`, `"\uDC00"`, `"é"`, `"日本語"`,
		`[]`, `[1]`, `[1,2,3]`, `[[[]]]`, `[1,[2,{"a":3}]]`,
		`[null,true,false,"x",1.5,{},[]]`, `["a","b","c"]`,
		`{}`, `{"a":1}`, `{"":""}`, `{"a":{"b":[true,false,null,0,"x"]}}`,
		`{"a":1,"a":2}`, `{ "a" : [ 1 , 2 ] , "b" : { } }`,
		`  [1, 2]  `, "\t\n{\"a\": 1}\r\n",
		`[{"k":"v"},{"k":"w"},{"k":"x"}]`,
	}
	for _, s := range valid {
		checkAnyParity(t, []byte(s))
		if !usesValidatingAnyPath(t, []byte(s)) {
			t.Errorf("valid input %q did not take the validating path", s)
		}
	}

	// Deep nesting at the limit uses the validating path. One level past the
	// limit, and malformed shapes, use the pre-pass path.
	deepOK := make([]byte, 0, 2048)
	for range 1024 {
		deepOK = append(deepOK, '[')
	}
	for range 1024 {
		deepOK = append(deepOK, ']')
	}
	checkAnyParity(t, deepOK)
	if !usesValidatingAnyPath(t, deepOK) {
		t.Error("1024-deep nesting did not take the validating path")
	}
	deepBad := append([]byte{'['}, deepOK...)
	deepBad = append(deepBad, ']')
	checkAnyParity(t, deepBad)
	deepBadObj := make([]byte, 0, 4096)
	for range 1025 {
		deepBadObj = append(deepBadObj, '{', '"', 'a', '"', ':')
	}
	deepBadObj = append(deepBadObj, '1')
	for range 1025 {
		deepBadObj = append(deepBadObj, '}')
	}
	checkAnyParity(t, deepBadObj)

	invalid := []string{
		``, ` `, "\n\t",
		`[`, `]`, `{`, `}`, `{{`, `}}`, `[}`, `{]`, `[)`,
		`[1,]`, `[,1]`, `[1,,2]`, `[1 2]`, `[1;2]`, `[1:2]`,
		`{"a":1,}`, `{,"a":1}`, `{"a" 1}`, `{"a":}`, `{"a":1 "b":2}`,
		`{"a":1,,"b":2}`, `{"a"}`, `{"a":1]`, `{"a":1,}`, `{"a"}`,
		`{} []`, `{}[]`, `[1] 2`, `null null`, `truefalse`, `"a" "b"`,
		`nul`, `nullx`, `null1`, `nulL`, `tru`, `truex`, `true1`, `truE`,
		`fals`, `falsex`, `false1`, `False`, `True`, `NULL`, `n`, `t`, `f`,
		`01`, `-01`, `00`, `1.`, `.5`, `-`, `--1`, `+1`, `1e`, `1e+`, `1e-`,
		`1e999`, `-1e999`, `1e309`, `1.2.3`, `0x10`, `Infinity`, `NaN`,
		`-Infinity`, `1x`, `1 x`, `[1x]`, `{"a":1x}`,
		`"abc`, `"a\`, `"a\x"`, `"a\u12"`, `"a\u12g4"`, `"\ud800\ud800"`,
		"\"\x01\"", "\"\xff\"", "\"\xbe\xef\xff\"",
		"\xef\xbb\xbf{}", "\xef\xbb\xbfnull",
		`[1`, `[1,`, `{"a":1`, `{"a":`, `{"a"`, `["a"`, `{"a":1,`,
		`[1]]`, `{"a":1}}`, `[[1]`, `[{"a":1]}`,
		`"a"x`, `["a"x]`, `{"a"x:1}`, `{"a":"b"x}`, `["a""b"]`,
		`[true false]`, `{"a":true false}`, `[nullx]`, `[truex]`, `[falsex]`,
		`1 2`, `[1 2]`, `{"a":1 2}`, `{"a" : 1 , , "b" : 2}`,
	}
	for _, s := range invalid {
		checkAnyParity(t, []byte(s))
	}
}

func TestUnmarshalAnyValidatingCorpus(t *testing.T) {
	dir := filepath.Join("..", "json", "testdata", "JSONTestSuite")
	entries, err := os.ReadDir(dir)
	if err != nil {
		t.Skipf("JSONTestSuite corpus unavailable: %v", err)
	}
	total := 0
	for _, e := range entries {
		if e.IsDir() {
			continue
		}
		b, err := os.ReadFile(filepath.Join(dir, e.Name()))
		if err != nil {
			t.Fatal(err)
		}
		checkAnyParity(t, b)
		total++
	}
	if total == 0 {
		t.Fatal("JSONTestSuite corpus is empty")
	}
	t.Logf("checked %d corpus files", total)
}

func TestUnmarshalAnyValidatingMutations(t *testing.T) {
	seeds := [][]byte{
		[]byte(`{"a":1,"b":[true,false,null,"x\n"],"c":{"d":2.5,"e":[]}}`),
		[]byte(`[1,-2.5,3e2,"str",{"k":"v"},[1,2],[],{}]`),
		[]byte(`{"name":"value","list":[{"id":1,"tags":["a","b"]},{"id":2}]}`),
		[]byte(`[[[[1,2],[3]],"x",null,true]]`),
	}
	alphabet := []byte(`{}[],:"\ 0123456789.eE+-txfnu()`)
	rng := rand.New(rand.NewSource(1))
	for range 12000 {
		seed := seeds[rng.Intn(len(seeds))]
		b := append([]byte(nil), seed...)
		switch rng.Intn(5) {
		case 0: // replace a byte
			if len(b) > 0 {
				b[rng.Intn(len(b))] = alphabet[rng.Intn(len(alphabet))]
			}
		case 1: // insert a byte
			p := rng.Intn(len(b) + 1)
			c := alphabet[rng.Intn(len(alphabet))]
			b = append(b[:p], append([]byte{c}, b[p:]...)...)
		case 2: // delete a byte
			if len(b) > 0 {
				p := rng.Intn(len(b))
				b = append(b[:p], b[p+1:]...)
			}
		case 3: // truncate
			if len(b) > 0 {
				b = b[:rng.Intn(len(b))]
			}
		case 4: // splice two seeds
			other := seeds[rng.Intn(len(seeds))]
			cut := 0
			if len(b) > 0 {
				cut = rng.Intn(len(b))
			}
			b = append(b[:cut], other...)
		}
		checkAnyParity(t, b)
	}
}
