package json_test

import (
	"bytes"
	stdjson "encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"math"
	"os"
	"path/filepath"
	"reflect"
	"sort"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"

	"pgregory.net/rapid"

	sjjson "github.com/sleepingeight/sj/json"
)

func init() {
	// Pin rapid's default seed so plain go test runs are deterministic.
	// Explicit -rapid.seed or RAPID_SEED values take precedence.
	if f := flag.Lookup("rapid.seed"); f != nil && f.Value.String() == "0" {
		_ = f.Value.Set("0x534a000000000006")
	}
}

type diffFataler interface {
	Helper()
	Fatalf(format string, args ...any)
}

func diffHasBOM(b []byte) bool {
	return bytes.HasPrefix(b, []byte{0xEF, 0xBB, 0xBF})
}

// diffKnownStrictDivergence reports whether sj/json is stricter than
// encoding/json for data. The known cases are UTF-8 BOM prefixes and numbers
// outside the float64 range. Lone surrogate escapes and invalid UTF-8 in
// strings are not divergent: both packages accept them, and both replace
// invalid UTF-8 with U+FFFD when they decode a string.
func diffKnownStrictDivergence(data []byte) bool {
	if diffHasBOM(data) {
		return true
	}
	if !stdjson.Valid(data) {
		return false
	}
	var v any
	return stdjson.Unmarshal(data, &v) != nil
}

func diffStringGen() *rapid.Generator[string] {
	return rapid.OneOf(
		rapid.String(),
		rapid.SampledFrom([]string{
			"", "a", `"`, `\`, "\n", "\x00", "\x01", "\x1f",
			"é", "😀", "\u2028", "\u2029", "<>&", "/",
			"0123456789abcdef", "long string with escapes \" \\ \n",
			"k\u00e9y", "ключ", "key with spaces",
		}),
	)
}

func diffValueGen(depth int) *rapid.Generator[any] {
	scalar := rapid.OneOf(
		rapid.Just[any](nil),
		rapid.Map(rapid.Bool(), func(v bool) any { return v }),
		rapid.Map(rapid.Float64Range(-1e12, 1e12), func(v float64) any { return v }),
		rapid.Map(diffStringGen(), func(v string) any { return v }),
		rapid.SampledFrom([]any{
			float64(0), math.Copysign(0, -1), 0.1, 1.5, -2.25,
			1e300, 1e-300, 1e21, 1e-7, math.MaxFloat64, math.SmallestNonzeroFloat64,
		}),
	)
	if depth <= 0 {
		return scalar
	}
	child := diffValueGen(depth - 1)
	return rapid.OneOf(
		scalar,
		rapid.Map(rapid.SliceOfN(child, 0, 4), func(v []any) any { return v }),
		rapid.Map(
			rapid.MapOfN(diffStringGen(), child, 0, 4),
			func(v map[string]any) any { return v },
		),
	)
}

var diffValue = diffValueGen(3)

type rtStruct struct {
	Name  string            `json:"name"`
	Count int64             `json:"count,omitempty"`
	Empty string            `json:"empty,omitempty"`
	Ptr   *int              `json:"ptr"`
	F     float64           `json:"f"`
	B     bool              `json:"b"`
	Slice []int             `json:"slice"`
	Map   map[string]int    `json:"map"`
	Any   any               `json:"any"`
	Raw   sjjson.RawMessage `json:"raw,omitempty"`
	When  time.Time         `json:"when"`
}

func diffJSONLikeTextGen() *rapid.Generator[string] {
	tokens := []string{
		"{", "}", "[", "]", ":", ",", " ", "\t", "\n",
		`"a"`, `"é"`, `"k"`, `"\n"`, `"\u0041"`, `"x`, `"`,
		"0", "-1", "1.5", "1e2", "1e400", "-0", "true", "false", "null",
		"tru", "nul", "01", "+1", ".5",
	}
	return rapid.Custom(func(t *rapid.T) string {
		n := rapid.IntRange(0, 12).Draw(t, "n")
		var sb strings.Builder
		for range n {
			idx := rapid.IntRange(0, len(tokens)-1).Draw(t, "tok")
			sb.WriteString(tokens[idx])
		}
		return sb.String()
	})
}

func TestJSONUnmarshalValueDifferential(t *testing.T) {
	rapid.Check(t, func(t *rapid.T) {
		var data []byte
		if rapid.Bool().Draw(t, "gen") {
			v := diffValue.Draw(t, "value")
			raw, err := stdjson.Marshal(v)
			if err != nil {
				t.Fatalf("stdjson.Marshal: %v", err)
			}
			data = raw
		} else {
			data = []byte(diffJSONLikeTextGen().Draw(t, "text"))
		}
		var got, want any
		gotErr := sjjson.Unmarshal(data, &got)
		wantErr := stdjson.Unmarshal(data, &want)
		if diffKnownStrictDivergence(data) {
			if gotErr == nil && wantErr != nil {
				t.Fatalf("sj accepted %q where encoding/json failed: %v", data, wantErr)
			}
			return
		}
		if (gotErr == nil) != (wantErr == nil) {
			t.Fatalf("Unmarshal(%q) err = %v, encoding/json err = %v", data, gotErr, wantErr)
		}
		if gotErr != nil {
			return
		}
		if !reflect.DeepEqual(got, want) {
			t.Fatalf("Unmarshal(%q) = %#v, encoding/json = %#v", data, got, want)
		}
	})
}

func TestJSONUnmarshalContainerDifferential(t *testing.T) {
	rapid.Check(t, func(t *rapid.T) {
		obj := map[string]any{
			"a": diffValue.Draw(t, "a"),
			"b": diffValue.Draw(t, "b"),
			"é": diffValue.Draw(t, "u"),
		}
		objRaw, err := stdjson.Marshal(obj)
		if err != nil {
			t.Fatalf("stdjson.Marshal object: %v", err)
		}
		var gotMap, wantMap map[string]any
		gotErr := sjjson.Unmarshal(objRaw, &gotMap)
		wantErr := stdjson.Unmarshal(objRaw, &wantMap)
		if gotErr != nil || wantErr != nil {
			t.Fatalf("Unmarshal(%q) errs = %v / %v", objRaw, gotErr, wantErr)
		}
		if !reflect.DeepEqual(gotMap, wantMap) {
			t.Fatalf("Unmarshal(%q) map = %#v, want %#v", objRaw, gotMap, wantMap)
		}

		arr := []any{diffValue.Draw(t, "x"), diffValue.Draw(t, "y")}
		arrRaw, err := stdjson.Marshal(arr)
		if err != nil {
			t.Fatalf("stdjson.Marshal array: %v", err)
		}
		var gotArr, wantArr []any
		if err := sjjson.Unmarshal(arrRaw, &gotArr); err != nil {
			t.Fatalf("Unmarshal(%q): %v", arrRaw, err)
		}
		if err := stdjson.Unmarshal(arrRaw, &wantArr); err != nil {
			t.Fatalf("encoding/json.Unmarshal(%q): %v", arrRaw, err)
		}
		if !reflect.DeepEqual(gotArr, wantArr) {
			t.Fatalf("Unmarshal(%q) array = %#v, want %#v", arrRaw, gotArr, wantArr)
		}
	})
}

func TestJSONUnmarshalStructDifferential(t *testing.T) {
	rapid.Check(t, func(t *rapid.T) {
		in := rtStruct{
			Name: diffStringGen().Draw(t, "name"),
			F:    rapid.Float64Range(-1e12, 1e12).Draw(t, "f"),
			B:    rapid.Bool().Draw(t, "b"),
			Any:  diffValueGen(1).Draw(t, "any"),
		}
		if rapid.Bool().Draw(t, "hasPtr") {
			v := rapid.IntRange(-1000, 1000).Draw(t, "ptr")
			in.Ptr = &v
		}
		if rapid.Bool().Draw(t, "hasSlice") {
			in.Slice = []int{rapid.IntRange(-10, 10).Draw(t, "s0")}
		}
		if rapid.Bool().Draw(t, "hasMap") {
			in.Map = map[string]int{"k": rapid.IntRange(-10, 10).Draw(t, "mv")}
		}
		if rapid.Bool().Draw(t, "hasWhen") {
			in.When = time.Unix(rapid.Int64Range(0, 2_000_000_000).Draw(t, "sec"), 0).UTC()
		}
		if rapid.Bool().Draw(t, "hasRaw") {
			in.Raw = sjjson.RawMessage(`{"r":[1,2]}`)
		}
		raw, err := stdjson.Marshal(in)
		if err != nil {
			t.Fatalf("stdjson.Marshal: %v", err)
		}
		var got, want rtStruct
		if err := sjjson.Unmarshal(raw, &got); err != nil {
			t.Fatalf("sjjson.Unmarshal(%q): %v", raw, err)
		}
		if err := stdjson.Unmarshal(raw, &want); err != nil {
			t.Fatalf("encoding/json.Unmarshal(%q): %v", raw, err)
		}
		if !reflect.DeepEqual(got, want) {
			t.Fatalf("Unmarshal(%q) = %#v, want %#v", raw, got, want)
		}
	})
}

func diffCanonical(t diffFataler, raw []byte) string {
	t.Helper()
	dec := stdjson.NewDecoder(bytes.NewReader(raw))
	dec.UseNumber()
	var v any
	if err := dec.Decode(&v); err != nil {
		t.Fatalf("invalid JSON %q: %v", raw, err)
	}
	var extra any
	if err := dec.Decode(&extra); !errors.Is(err, io.EOF) {
		t.Fatalf("trailing data in %q: %v", raw, err)
	}
	var sb strings.Builder
	var write func(any)
	write = func(x any) {
		switch y := x.(type) {
		case nil:
			sb.WriteString("null")
		case bool:
			sb.WriteString(strconv.FormatBool(y))
		case string:
			fmt.Fprintf(&sb, "%q", y)
		case stdjson.Number:
			f, err := strconv.ParseFloat(string(y), 64)
			if err != nil {
				sb.WriteString(string(y))
			} else {
				fmt.Fprintf(&sb, "%v", f)
			}
		case []any:
			sb.WriteByte('[')
			for i, el := range y {
				if i > 0 {
					sb.WriteByte(',')
				}
				write(el)
			}
			sb.WriteByte(']')
		case map[string]any:
			keys := make([]string, 0, len(y))
			for k := range y {
				keys = append(keys, k)
			}
			sort.Strings(keys)
			sb.WriteByte('{')
			for i, k := range keys {
				if i > 0 {
					sb.WriteByte(',')
				}
				fmt.Fprintf(&sb, "%q:", k)
				write(y[k])
			}
			sb.WriteByte('}')
		default:
			fmt.Fprintf(&sb, "?%T", x)
		}
	}
	write(v)
	return sb.String()
}

func TestJSONMarshalRoundtrip(t *testing.T) {
	rapid.Check(t, func(t *rapid.T) {
		v := diffValue.Draw(t, "value")
		got, err := sjjson.Marshal(v)
		if err != nil {
			t.Fatalf("sjjson.Marshal(%#v): %v", v, err)
		}
		var back any
		if err := stdjson.Unmarshal(got, &back); err != nil {
			t.Fatalf("stdjson.Unmarshal(%q): %v", got, err)
		}
		if diffCanonical(t, got) != diffCanonical(t, mustStdMarshal(t, v)) {
			t.Fatalf("Marshal(%#v) = %q, std = %q", v, got, mustStdMarshal(t, v))
		}
		var sjBack any
		if err := sjjson.Unmarshal(got, &sjBack); err != nil {
			t.Fatalf("sjjson.Unmarshal(%q): %v", got, err)
		}
		if !reflect.DeepEqual(back, sjBack) {
			t.Fatalf("roundtrip(%q) = %#v, want %#v", got, sjBack, back)
		}
	})
}

func mustStdMarshal(t diffFataler, v any) []byte {
	t.Helper()
	b, err := stdjson.Marshal(v)
	if err != nil {
		t.Fatalf("stdjson.Marshal(%#v): %v", v, err)
	}
	return b
}

func TestJSONMarshalStructRoundtrip(t *testing.T) {
	rapid.Check(t, func(t *rapid.T) {
		in := rtStruct{
			Name:  diffStringGen().Draw(t, "name"),
			Count: rapid.Int64Range(math.MinInt64, math.MaxInt64).Draw(t, "count"),
			F:     rapid.Float64Range(-1e12, 1e12).Draw(t, "f"),
			B:     rapid.Bool().Draw(t, "b"),
			When:  time.Unix(rapid.Int64Range(0, 2_000_000_000).Draw(t, "sec"), 0).UTC(),
			Any:   diffValueGen(1).Draw(t, "any"),
		}
		if rapid.Bool().Draw(t, "hasPtr") {
			v := rapid.IntRange(-1<<20, 1<<20).Draw(t, "ptr")
			in.Ptr = &v
		}
		// Allocate non-nil containers: the json package docs state that encoding
		// follows the encoder's rules. In those rules, a nil slice or map encodes
		// as [] or {}.
		n := rapid.IntRange(0, 3).Draw(t, "sn")
		in.Slice = make([]int, n)
		for i := range in.Slice {
			in.Slice[i] = rapid.IntRange(-10, 10).Draw(t, "sv")
		}
		in.Map = map[string]int{}
		if rapid.Bool().Draw(t, "hasMap") {
			in.Map["a"] = rapid.IntRange(-10, 10).Draw(t, "mv")
		}
		if rapid.Bool().Draw(t, "hasRaw") {
			in.Raw = sjjson.RawMessage(`{"r":[1,2]}`)
		}
		raw, err := sjjson.Marshal(in)
		if err != nil {
			t.Fatalf("sjjson.Marshal(%#v): %v", in, err)
		}
		var back rtStruct
		if err := stdjson.Unmarshal(raw, &back); err != nil {
			t.Fatalf("stdjson.Unmarshal(%q): %v", raw, err)
		}
		if !reflect.DeepEqual(back, in) {
			t.Fatalf("std roundtrip(%q) = %#v, want %#v", raw, back, in)
		}
		var sjBack rtStruct
		if err := sjjson.Unmarshal(raw, &sjBack); err != nil {
			t.Fatalf("sjjson.Unmarshal(%q): %v", raw, err)
		}
		if !reflect.DeepEqual(sjBack, back) {
			t.Fatalf("sj roundtrip(%q) = %#v, want %#v", raw, sjBack, back)
		}
		if diffCanonical(t, raw) != diffCanonical(t, mustStdMarshal(t, in)) {
			t.Fatalf("Marshal(%#v) = %q, std = %q",
				in, raw, mustStdMarshal(t, in))
		}
	})
}

func TestJSONMarshalSpecialTypes(t *testing.T) {
	ptr := 7
	raw := sjjson.RawMessage(`{"raw":[1,2,"x"]}`)
	cases := []any{
		nil,
		true,
		int64(math.MinInt64),
		int64(math.MaxInt64),
		uint64(math.MaxUint64),
		float64(math.Copysign(0, -1)),
		1e300,
		1e-300,
		"plain",
		"<>&\u2028\u2029",
		[]int{1, 2, 3},
		[]int{},
		map[string]any{"a": 1, "b": "x", "c": nil},
		map[string]any{},
		struct {
			A int    `json:"a"`
			B string `json:"b,omitempty"`
			C *int   `json:"c"`
		}{A: 1, C: &ptr},
		time.Date(2020, 1, 2, 3, 4, 5, 0, time.UTC),
		raw,
		&raw,
	}
	for _, v := range cases {
		got, err := sjjson.Marshal(v)
		if err != nil {
			t.Fatalf("sjjson.Marshal(%#v): %v", v, err)
		}
		want, err := stdjson.Marshal(v)
		if err != nil {
			t.Fatalf("encoding/json.Marshal(%#v): %v", v, err)
		}
		if diffCanonical(t, got) != diffCanonical(t, want) {
			t.Errorf("Marshal(%#v) = %q, want canonical %q", v, got, want)
		}
	}

	// nil slices and nil maps encode as null, as in encoding/json.
	var nilSlice []int
	var nilMap map[string]int
	for _, tc := range []struct {
		name string
		v    any
		want string
	}{
		{"nil slice", nilSlice, "null"},
		{"nil map", nilMap, "null"},
	} {
		got, err := sjjson.Marshal(tc.v)
		if err != nil || string(got) != tc.want {
			t.Fatalf("%s: Marshal = %q, %v; want %q", tc.name, got, err, tc.want)
		}
	}
}

type diffChunkReader struct {
	data []byte
	pos  int
	iter int
}

func (r *diffChunkReader) Read(p []byte) (int, error) {
	if r.pos >= len(r.data) {
		return 0, io.EOF
	}
	max := 1 + r.iter%17
	r.iter++
	if max > len(p) {
		max = len(p)
	}
	n := copy(p[:max], r.data[r.pos:])
	r.pos += n
	return n, nil
}

func TestJSONEncoderSemantics(t *testing.T) {
	values := []any{
		map[string]any{"a": 1, "b": "x", "c": []any{true, nil, 2.5}},
		[]int{1, 2, 3},
		"hello",
		42,
		nil,
	}
	var buf bytes.Buffer
	enc := sjjson.NewEncoder(&buf)
	for i, v := range values {
		want, err := sjjson.Marshal(v)
		if err != nil {
			t.Fatalf("Marshal(%#v): %v", v, err)
		}
		before := buf.Len()
		if err := enc.Encode(v); err != nil {
			t.Fatalf("Encode(%#v): %v", v, err)
		}
		got := buf.Bytes()[before:]
		if !bytes.HasSuffix(got, []byte{'\n'}) {
			t.Fatalf("case %d: Encode = %q, want trailing newline", i, got)
		}
		trimmed := got[:len(got)-1]
		if diffCanonical(t, trimmed) != diffCanonical(t, want) {
			t.Fatalf("case %d: Encode = %q, Marshal = %q", i, got, want)
		}
	}
	dec := stdjson.NewDecoder(bytes.NewReader(buf.Bytes()))
	count := 0
	for {
		var v any
		err := dec.Decode(&v)
		if errors.Is(err, io.EOF) {
			break
		}
		if err != nil {
			t.Fatalf("stdjson decode stream: %v (stream=%q)", err, buf.String())
		}
		count++
	}
	if count != len(values) {
		t.Fatalf("decoded %d values from stream %q, want %d",
			count, buf.String(), len(values))
	}
}

func TestJSONDecoderChunkedStreaming(t *testing.T) {
	streams := []string{
		`1 2 3 true false null "x"`,
		`{"a":1} {"b":[1,2]} [{"c":"d"}]`,
		`{"a":1}` + "\n\t " + `[1,{"b":2},null]` + "\r\n" + `"tail"`,
		`[{"x":1},{"x":2},{"x":3}]`,
		`[1,2.5,-3,1e2,"s",true,false,null,{"k":[1]},[2,3]]`,
	}
	for _, stream := range streams {
		chunk := &diffChunkReader{data: []byte(stream)}
		dec := sjjson.NewDecoder(chunk)
		stdDec := stdjson.NewDecoder(strings.NewReader(stream))
		for {
			var got any
			gotErr := dec.Decode(&got)
			var want any
			wantErr := stdDec.Decode(&want)
			if errors.Is(gotErr, io.EOF) && errors.Is(wantErr, io.EOF) {
				break
			}
			if (gotErr == nil) != (wantErr == nil) {
				t.Fatalf("stream %q: Decode err = %v, std err = %v", stream, gotErr, wantErr)
			}
			if errors.Is(gotErr, io.EOF) {
				break
			}
			if !reflect.DeepEqual(got, want) {
				t.Fatalf("stream %q: Decode = %#v, std = %#v", stream, got, want)
			}
		}
	}

	// The decoder streams top-level arrays into typed slices element by element.
	arrayInputs := []string{
		`[1,2,3,4,5]`,
		`[{"a":1},{"a":2},{"a":3}]`,
		`[]`,
		`[true,false,true,null]`,
	}
	for _, in := range arrayInputs {
		chunk := &diffChunkReader{data: []byte(in)}
		dec := sjjson.NewDecoder(chunk)
		var got []any
		if err := dec.Decode(&got); err != nil {
			t.Fatalf("decode %q into []any: %v", in, err)
		}
		var want []any
		if err := stdjson.Unmarshal([]byte(in), &want); err != nil {
			t.Fatalf("encoding/json.Unmarshal(%q): %v", in, err)
		}
		if !reflect.DeepEqual(got, want) {
			t.Fatalf("decode %q into []any = %#v, want %#v", in, got, want)
		}
	}
}

func TestJSONConcurrentUse(t *testing.T) {
	docs := make([][]byte, 0, 64)
	for i := range 64 {
		raw, err := stdjson.Marshal(map[string]any{
			"i": i, "s": fmt.Sprintf("value-%d", i), "arr": []any{1, "x", nil, true},
		})
		if err != nil {
			t.Fatal(err)
		}
		docs = append(docs, raw)
	}
	var wg sync.WaitGroup
	errs := make(chan error, 16)
	for g := range 8 {
		wg.Go(func() {
			for i := range 100 {
				raw := docs[(g+i)%len(docs)]
				var anyVal any
				if err := sjjson.Unmarshal(raw, &anyVal); err != nil {
					errs <- err
					return
				}
				if _, err := sjjson.Marshal(anyVal); err != nil {
					errs <- err
					return
				}
				var buf bytes.Buffer
				enc := sjjson.NewEncoder(&buf)
				if err := enc.Encode(anyVal); err != nil {
					errs <- err
					return
				}
				dec := sjjson.NewDecoder(bytes.NewReader(buf.Bytes()))
				var back any
				if err := dec.Decode(&back); err != nil {
					errs <- err
					return
				}
			}
		})
	}
	wg.Wait()
	close(errs)
	for err := range errs {
		t.Fatal(err)
	}
}

// TestJSONCorpusAcceptanceParity compares sj/json with encoding/json on the
// JSON_checker corpus. Valid, Unmarshal into any, and Unmarshal into
// RawMessage must agree, except for the documented RFC 8259 strictness.
func TestJSONCorpusAcceptanceParity(t *testing.T) {
	root := filepath.Join("..", "testdata", "corpus", "jsonchecker")
	if _, err := os.Stat(root); err != nil {
		t.Skipf("jsonchecker corpus not available: %v", err)
	}
	verified := 0
	var unexpected []string
	check := func(rel string, data []byte) {
		sjValid, stdValid := sjjson.Valid(data), stdjson.Valid(data)
		var sjAny, stdAny any
		sjErr := sjjson.Unmarshal(data, &sjAny)
		stdErr := stdjson.Unmarshal(data, &stdAny)
		sjRawErr := sjjson.Unmarshal(data, new(sjjson.RawMessage))
		stdRawErr := stdjson.Unmarshal(data, new(stdjson.RawMessage))
		if sjErr != nil && stdErr == nil && !diffKnownStrictDivergence(data) {
			unexpected = append(unexpected, fmt.Sprintf(
				"%s: sj Unmarshal err %v, std ok", rel, sjErr))
		}
		if sjErr == nil && stdErr != nil && !diffKnownStrictDivergence(data) {
			unexpected = append(unexpected, fmt.Sprintf(
				"%s: sj Unmarshal ok, std err %v", rel, stdErr))
		}
		if sjValid != stdValid && !diffKnownStrictDivergence(data) {
			unexpected = append(unexpected, fmt.Sprintf(
				"%s: sj.Valid=%v, std.Valid=%v", rel, sjValid, stdValid))
		}
		if (sjRawErr == nil) != (stdRawErr == nil) && !diffKnownStrictDivergence(data) {
			unexpected = append(unexpected, rel+": sj RawMessage err="+
				fmt.Sprint(sjRawErr)+", std err="+fmt.Sprint(stdRawErr))
		}
		if sjErr == nil && stdErr == nil && !reflect.DeepEqual(sjAny, stdAny) {
			unexpected = append(unexpected, rel+": decoded values differ")
		}
	}
	err := filepath.Walk(root, func(path string, info os.FileInfo, err error) error {
		if err != nil {
			return err
		}
		if info.IsDir() {
			return nil
		}
		data, err := os.ReadFile(path)
		if err != nil {
			return err
		}
		rel, err := filepath.Rel(root, path)
		if err != nil {
			return err
		}
		verified++
		check(rel, data)
		return nil
	})
	if err != nil {
		t.Fatalf("walk corpus: %v", err)
	}
	if verified == 0 {
		t.Fatal("no corpus files checked")
	}
	twitter := filepath.Join("..", "testdata", "twitter.json")
	if data, err := os.ReadFile(twitter); err == nil {
		check("twitter.json", data)
	}
	for _, msg := range unexpected {
		t.Error(msg)
	}
}
