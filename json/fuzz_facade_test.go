package json_test

import (
	"bytes"
	stdjson "encoding/json"
	"errors"
	"fmt"
	"io"
	"math"
	"reflect"
	"strconv"
	"strings"
	"testing"

	"pgregory.net/rapid"

	sj "github.com/sleepingeight/sj"
	sjjson "github.com/sleepingeight/sj/json"
)

// ---- embedded structs and case-folded field comparison --------------------

type fxInner struct {
	E string `json:"e"`
	X int    `json:"x"`
}

type fxOuter struct {
	fxInner
	A int `json:"a"`
}

// FxEmbInner is exported, so encoding/json and sj can allocate the embedded
// pointer below. Both reject a pointer to an unexported struct type.
type FxEmbInner struct {
	E string `json:"e"`
	X int    `json:"x"`
}

type fxOuterPtr struct {
	*FxEmbInner
	A int `json:"a"`
}

type fxOuterPtrUnexported struct {
	*fxInner
	A int `json:"a"`
}

type fxTaggedEmb struct {
	fxInner `json:"inner"`
	C       int `json:"c"`
}

type fxShadow struct {
	fxInner
	E string `json:"e"`
}

type fxCollide struct {
	Foo int `json:"foo"`
	FOO int `json:"FOO"`
}

type fxFoldFields struct {
	F   int `json:"f"`
	U   int `json:"É"`
	K   int `json:"k"`
	S   int `json:"s"`
	Foo int `json:"foo"`
	FOO int `json:"FOO"`
	XY  int `json:"x_y"`
}

func TestJSONEmbeddedStructMarshalUnmarshalParity(t *testing.T) {
	cases := []struct {
		name  string
		data  string
		newT  func() any
		match bool // compare Marshal output byte for byte with encoding/json
	}{
		{"outer", `{"e":"x","a":2}`, func() any { return new(fxOuter) }, true},
		{"outer-folded", `{"E":"x","A":2}`, func() any { return new(fxOuter) }, true},
		{"outer-explicit", `{"inner":{"e":"x"},"a":2}`, func() any { return new(fxOuter) }, true},
		{"outerptr-alloc", `{"e":"x","a":2}`, func() any { return new(fxOuterPtr) }, true},
		{"outerptr-null", `{"e":null,"a":2}`, func() any { return new(fxOuterPtr) }, true},
		{"outerptr-omit", `{"a":2}`, func() any { return new(fxOuterPtr) }, true},
		{
			"tagged-embedded",
			`{"inner":{"e":"x"},"c":1}`,
			func() any { return new(fxTaggedEmb) },
			true,
		},
		{"tagged-not-flat", `{"e":"x","c":1}`, func() any { return new(fxTaggedEmb) }, true},
		{"shadow-top-wins", `{"e":"top","x":4}`, func() any { return new(fxShadow) }, true},
		{"shadow-folded", `{"E":"top"}`, func() any { return new(fxShadow) }, true},
		{
			"collide-exact-then-folded",
			`{"foo":1,"FOO":2}`,
			func() any { return new(fxCollide) },
			true,
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			want, got := tc.newT(), tc.newT()
			if err := stdjson.Unmarshal([]byte(tc.data), want); err != nil {
				t.Fatalf("encoding/json.Unmarshal: %v", err)
			}
			if err := sjjson.Unmarshal([]byte(tc.data), got); err != nil {
				t.Fatalf("json.Unmarshal: %v", err)
			}
			if !reflect.DeepEqual(got, want) {
				t.Fatalf("json.Unmarshal = %#v, want %#v", got, want)
			}
			if !tc.match {
				return
			}
			gotJSON, err := sjjson.Marshal(got)
			if err != nil {
				t.Fatalf("json.Marshal: %v", err)
			}
			wantJSON, err := stdjson.Marshal(want)
			if err != nil {
				t.Fatalf("encoding/json.Marshal: %v", err)
			}
			if string(gotJSON) != string(wantJSON) {
				t.Fatalf("json.Marshal = %s, encoding/json = %s", gotJSON, wantJSON)
			}
			// A second decode of our own output must match the result of
			// encoding/json.
			round := tc.newT()
			if err := sjjson.Unmarshal(gotJSON, round); err != nil {
				t.Fatalf("json.Unmarshal(roundtrip): %v", err)
			}
			if !reflect.DeepEqual(round, want) {
				t.Fatalf("roundtrip = %#v, want %#v", round, want)
			}
		})
	}

	// Both packages reject a pointer to an unexported struct type in an embedded
	// field. sj stops at the first error and does not decode the other fields,
	// so the test asserts only that an error is present.
	unexp := `{"e":"x","a":2}`
	if err := stdjson.Unmarshal([]byte(unexp), new(fxOuterPtrUnexported)); err == nil {
		t.Fatalf("encoding/json accepted unexported embedded pointer: %s", unexp)
	}
	if err := sjjson.Unmarshal([]byte(unexp), new(fxOuterPtrUnexported)); err == nil {
		t.Fatalf("json.Unmarshal accepted unexported embedded pointer: %s", unexp)
	}

	// encoding/json drops ambiguous embedded fields at equal depth with the same
	// JSON name. sj must do the same. StructOf keeps the deliberate duplicate tag
	// out of go vet.
	ambig := reflect.StructOf([]reflect.StructField{
		{Name: "FxInnerA", Type: reflect.TypeFor[fxInner](), Anonymous: true},
		{Name: "FxInnerB", Type: reflect.TypeFor[struct {
			E string `json:"e"`
			Y int    `json:"y"`
		}](), Anonymous: true},
		{Name: "N", Type: reflect.TypeFor[int](), Tag: `json:"n"`},
	})
	want := reflect.New(ambig).Interface()
	got := reflect.New(ambig).Interface()
	in := []byte(`{"e":"x","y":1,"n":2}`)
	if err := stdjson.Unmarshal(in, want); err != nil {
		t.Fatalf("encoding/json.Unmarshal ambiguous: %v", err)
	}
	if err := sjjson.Unmarshal(in, got); err != nil {
		t.Fatalf("json.Unmarshal ambiguous: %v", err)
	}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("ambiguous embedded = %#v, want %#v", got, want)
	}
}

func TestJSONCaseFoldFieldSemantics(t *testing.T) {
	cases := []string{
		`{"F":2}`,
		`{"f":2}`,
		`{"f":1,"F":2}`,
		`{"F":1,"f":2}`,
		`{"f":1,"f":2}`,
		`{"É":1,"КЛЮЧ":2}`,
		`{"é":1,"Ключ":2}`,
		`{"\u212a":3,"k":4}`, // Kelvin sign folds to 'k'; the later duplicate applies
		`{"k":3,"\u212a":4}`, // exact match first; the folded duplicate also applies
		`{"\u017f":5,"S":6}`, // long s folds to 's'
		`{"foo":1,"FOO":2}`,  // both exact fields exist; each takes its own key
		`{"FOO":2,"foo":1}`,  // distinct exact matches do not depend on order
		`{"FoO":7}`,          // ambiguous fold matches neither exact field
		`{"x_y":8,"X_Y":9}`,  // the fold compares exact runes, not '-' equivalence
		`{"x-y":10}`,
		`{"F":null,"f":3}`, // null into int does nothing, then 3 applies
		`null`,
	}
	for _, in := range cases {
		want, got := new(fxFoldFields), new(fxFoldFields)
		stdErr := stdjson.Unmarshal([]byte(in), want)
		sjErr := sjjson.Unmarshal([]byte(in), got)
		if (stdErr == nil) != (sjErr == nil) {
			t.Fatalf("Unmarshal(%s): sj err=%v, std err=%v", in, sjErr, stdErr)
		}
		if !reflect.DeepEqual(got, want) {
			t.Fatalf("Unmarshal(%s) = %#v, want %#v", in, got, want)
		}
	}
}

func TestJSONCaseFoldRandomKeys(t *testing.T) {
	keys := []string{
		"f", "F", "É", "é", "K", "k", "\u212a", "S", "s", "\u017f",
		"foo", "FOO", "FoO", "x_y", "X_Y", "x-y", "unknown", "",
	}
	rapid.Check(t, func(t *rapid.T) {
		n := rapid.IntRange(0, 8).Draw(t, "n")
		var sb strings.Builder
		sb.WriteByte('{')
		for i := range n {
			if i > 0 {
				sb.WriteByte(',')
			}
			k := rapid.SampledFrom(keys).Draw(t, "key")
			kb, err := stdjson.Marshal(k)
			if err != nil {
				t.Fatalf("Marshal key: %v", err)
			}
			sb.Write(kb)
			sb.WriteByte(':')
			if rapid.Bool().Draw(t, "null") {
				sb.WriteString("null")
			} else {
				sb.WriteString(strconv.Itoa(rapid.IntRange(-9, 9).Draw(t, "val")))
			}
		}
		sb.WriteByte('}')
		data := []byte(sb.String())
		want, got := new(fxFoldFields), new(fxFoldFields)
		stdErr := stdjson.Unmarshal(data, want)
		sjErr := sjjson.Unmarshal(data, got)
		if (stdErr == nil) != (sjErr == nil) {
			t.Fatalf("Unmarshal(%s): sj err=%v, std err=%v", data, sjErr, stdErr)
		}
		if !reflect.DeepEqual(got, want) {
			t.Fatalf("Unmarshal(%s) = %#v, want %#v", data, got, want)
		}
	})
}

// ---- UnmarshalJSON hooks, null, and container reuse -----------------------

type fxHook struct {
	V     string
	Calls int
}

func (h *fxHook) UnmarshalJSON(b []byte) error {
	h.Calls++
	h.V = string(b)
	return nil
}

type fxHookDoc struct {
	H  fxHook            `json:"h"`
	P  *fxHook           `json:"p"`
	M  map[string]fxHook `json:"m"`
	S  []fxHook          `json:"s"`
	A  [2]fxHook         `json:"a"`
	In struct {
		H fxHook `json:"h"`
	} `json:"in"`
}

func TestJSONUnmarshalJSONHookParity(t *testing.T) {
	cases := []string{
		`null`,
		`{"h":null}`,
		`{"h":{"a":1}}`,
		`{"p":null,"h":{"a":2}}`,
		`{"p":{"b":1}}`,
		`{"m":{"k":null,"j":1}}`,
		`{"s":[null,2]}`,
		`{"a":[null,3]}`,
		`{"in":{"h":null}}`,
		`{}`,
	}
	for _, in := range cases {
		want, got := new(fxHookDoc), new(fxHookDoc)
		// Seed the pointer and the map and slice so reuse behavior is visible.
		wantP, gotP := &fxHook{V: "seed"}, &fxHook{V: "seed"}
		want.P, got.P = wantP, gotP
		want.M = map[string]fxHook{"k": {V: "pre", Calls: 1}}
		got.M = map[string]fxHook{"k": {V: "pre", Calls: 1}}
		want.S = []fxHook{{V: "s1"}, {V: "s2"}}
		got.S = []fxHook{{V: "s1"}, {V: "s2"}}
		stdErr := stdjson.Unmarshal([]byte(in), want)
		sjErr := sjjson.Unmarshal([]byte(in), got)
		if (stdErr == nil) != (sjErr == nil) {
			t.Fatalf("Unmarshal(%s): sj err=%v, std err=%v", in, sjErr, stdErr)
		}
		if !reflect.DeepEqual(got, want) {
			t.Fatalf("Unmarshal(%s):\n sj=%#v\nstd=%#v", in, got, want)
		}
	}
}

// fxContainerTarget is a typed container that the tests exercise with random
// initial state and random JSON input. The tests assert byte for byte state
// parity with encoding/json.
type fxContainerTarget struct {
	I  int
	F  float64
	S  string
	P  *int
	Sl []int
	M  map[string]int
	Ar [3]int
	In fxInner
	Ns []fxInner
	Nm map[string][]int
}

func fxContainerTargetGen() *rapid.Generator[fxContainerTarget] {
	return rapid.Custom(func(t *rapid.T) fxContainerTarget {
		var v fxContainerTarget
		v.I = rapid.IntRange(-9, 9).Draw(t, "i")
		v.F = rapid.Float64Range(-100, 100).Draw(t, "f")
		v.S = rapid.SampledFrom([]string{"", "a", "é", "x y"}).Draw(t, "s")
		if rapid.Bool().Draw(t, "p_nil") {
			x := rapid.IntRange(-9, 9).Draw(t, "pv")
			v.P = &x
		}
		if rapid.Bool().Draw(t, "sl_nil") {
			v.Sl = nil
		} else {
			v.Sl = rapid.SliceOfN(rapid.IntRange(-9, 9), 0, 4).Draw(t, "sl")
		}
		if rapid.Bool().Draw(t, "m_nil") {
			v.M = nil
		} else {
			v.M = rapid.MapOfN(
				rapid.SampledFrom([]string{"a", "b", "c"}),
				rapid.IntRange(-9, 9), 0, 3,
			).Draw(t, "m")
		}
		v.Ar = [3]int{
			rapid.IntRange(-9, 9).Draw(t, "a0"),
			rapid.IntRange(-9, 9).Draw(t, "a1"),
			rapid.IntRange(-9, 9).Draw(t, "a2"),
		}
		v.In = fxInner{
			E: rapid.SampledFrom([]string{"", "e", "é"}).Draw(t, "in_e"),
			X: rapid.IntRange(-9, 9).Draw(t, "in_x"),
		}
		// A nonempty Ns exercises slice reuse for random lengths.
		v.Ns = rapid.SliceOfN(
			rapid.Custom(func(t *rapid.T) fxInner {
				return fxInner{
					E: rapid.SampledFrom([]string{"", "old", "x"}).Draw(t, "ns_e"),
					X: rapid.IntRange(-9, 9).Draw(t, "ns_x"),
				}
			}), 0, 2).Draw(t, "ns_prior")
		v.Nm = rapid.MapOfN(
			rapid.SampledFrom([]string{"a", "b"}),
			rapid.SliceOfN(rapid.IntRange(-9, 9), 0, 2), 0, 2,
		).Draw(t, "nm")
		return v
	})
}

func fxIntOrNullGen() *rapid.Generator[string] {
	return rapid.OneOf(
		rapid.Map(rapid.IntRange(-9, 9), strconv.Itoa),
		rapid.Just("null"),
	)
}

// fxTypedIntArrayGen produces a short JSON array of integers and nulls in
// any order.
func fxTypedIntArrayGen() *rapid.Generator[string] {
	return rapid.Custom(func(t *rapid.T) string {
		n := rapid.IntRange(1, 4).Draw(t, "n")
		parts := make([]string, 0, n)
		for range n {
			if rapid.Bool().Draw(t, "el_null") {
				parts = append(parts, "null")
				continue
			}
			parts = append(parts, strconv.Itoa(rapid.IntRange(-9, 9).Draw(t, "el")))
		}
		return "[" + strings.Join(parts, ",") + "]"
	})
}

func fxJSONFieldValueGen(field string) *rapid.Generator[string] {
	switch field {
	case "I":
		return rapid.Map(rapid.IntRange(-9, 9), strconv.Itoa)
	case "F":
		return rapid.Map(rapid.Float64Range(-100, 100), func(f float64) string {
			return strconv.FormatFloat(f, 'g', -1, 64)
		})
	case "S":
		return rapid.Map(
			rapid.SampledFrom([]string{"", "a", "é", "x y"}),
			func(s string) string {
				b, _ := stdjson.Marshal(s)
				return string(b)
			},
		)
	case "P":
		return rapid.OneOf(rapid.Just("null"), fxIntOrNullGen())
	case "Sl":
		return rapid.OneOf(
			rapid.Just("null"),
			rapid.Just("[]"),
			fxTypedIntArrayGen(),
		)
	case "M":
		return rapid.OneOf(
			rapid.Just("null"),
			rapid.Custom(func(t *rapid.T) string {
				n := rapid.IntRange(0, 3).Draw(t, "mn")
				parts := make([]string, 0, n)
				for range n {
					k := rapid.SampledFrom([]string{"a", "b", "c"}).Draw(t, "mk")
					parts = append(parts, fmt.Sprintf("%q:%s", k, fxIntOrNullGen().Draw(t, "mv")))
				}
				return "{" + strings.Join(parts, ",") + "}"
			}),
		)
	case "Ar":
		return rapid.OneOf(
			rapid.Just("null"),
			rapid.Map(rapid.SliceOfN(fxIntOrNullGen(), 0, 3), func(es []string) string {
				return "[" + strings.Join(es, ",") + "]"
			}),
		)
	case "In":
		return rapid.OneOf(
			rapid.Just("null"),
			rapid.Just(`{"e":"e","x":1}`),
			rapid.Just(`{"E":"é","X":null}`),
			rapid.Just(`{}`),
		)
	case "Ns":
		return rapid.OneOf(
			rapid.Just("null"),
			rapid.Just(`[]`),
			rapid.Just(`[{"e":"n","x":1},null,{"X":2}]`),
		)
	case "Nm":
		return rapid.OneOf(
			rapid.Just("null"),
			rapid.Just(`{}`),
			rapid.Just(`{"a":[1,null],"b":[]}`),
			rapid.Just(`{"a":null}`),
			rapid.Just(`{"c":null}`),
		)
	}
	return rapid.Just("null")
}

func fxContainerDocGen() *rapid.Generator[string] {
	fields := []string{"I", "F", "S", "P", "Sl", "M", "Ar", "In", "Ns", "Nm"}
	return rapid.Custom(func(t *rapid.T) string {
		if rapid.IntRange(0, 12).Draw(t, "kind") == 0 {
			return "null"
		}
		n := rapid.IntRange(0, 6).Draw(t, "nf")
		parts := make([]string, 0, n)
		for i := range n {
			f := rapid.SampledFrom(fields).Draw(t, "field")
			key := f
			switch rapid.IntRange(0, 5).Draw(t, "case") {
			case 1:
				key = strings.ToUpper(f)
			case 2:
				key = strings.ToLower(f)
			case 3:
				key = f + "_unknown"
			}
			_ = i
			val := fxJSONFieldValueGen(f).Draw(t, "val")
			parts = append(parts, fmt.Sprintf("%q:%s", key, val))
		}
		return "{" + strings.Join(parts, ",") + "}"
	})
}

func TestJSONUnmarshalContainerRandomRapid(t *testing.T) {
	rapid.Check(t, func(t *rapid.T) {
		prior := fxContainerTargetGen().Draw(t, "prior")
		data := []byte(fxContainerDocGen().Draw(t, "doc"))
		sjV := prior
		stdV := prior
		sjErr := sjjson.Unmarshal(data, &sjV)
		stdErr := stdjson.Unmarshal(data, &stdV)
		if (sjErr == nil) != (stdErr == nil) {
			t.Fatalf("Unmarshal(%s) over prior %#v: sj err=%v, std err=%v",
				data, prior, sjErr, stdErr)
		}
		if sjErr != nil {
			return
		}
		if !reflect.DeepEqual(sjV, stdV) {
			t.Fatalf("Unmarshal(%s) over prior %#v:\n sj=%#v\nstd=%#v",
				data, prior, sjV, stdV)
		}
	})
}

// ---- negative zero and numeric error types --------------------------------

func TestJSONNegativeZeroAndNumericErrors(t *testing.T) {
	for _, lit := range []string{"-0", "-0.0", "-0e0", "-0E+3"} {
		var stdF, sjF float64
		if err := stdjson.Unmarshal([]byte(lit), &stdF); err != nil {
			t.Fatalf("encoding/json.Unmarshal(%s): %v", lit, err)
		}
		if err := sjjson.Unmarshal([]byte(lit), &sjF); err != nil {
			t.Fatalf("json.Unmarshal(%s): %v", lit, err)
		}
		if math.Float64bits(sjF) != math.Float64bits(stdF) || sjF != 0 || !math.Signbit(sjF) {
			t.Fatalf("json.Unmarshal(%s) = %v (%x), want -0 (%x)",
				lit, sjF, math.Float64bits(sjF), math.Float64bits(stdF))
		}
		var sjAny, stdAny any
		if err := sjjson.Unmarshal([]byte(lit), &sjAny); err != nil {
			t.Fatalf("json.Unmarshal(%s) into any: %v", lit, err)
		}
		if err := stdjson.Unmarshal([]byte(lit), &stdAny); err != nil {
			t.Fatalf("encoding/json.Unmarshal(%s) into any: %v", lit, err)
		}
		sf, ok := sjAny.(float64)
		if !ok || !math.Signbit(sf) || sf != 0 {
			t.Fatalf("json.Unmarshal(%s) into any = %#v, want -0 float64", lit, sjAny)
		}
		if !reflect.DeepEqual(sjAny, stdAny) {
			t.Fatalf("json.Unmarshal(%s) into any = %#v, want %#v", lit, sjAny, stdAny)
		}
		// Number.Float64 preserves the sign bit like encoding/json.Number.
		stn, ste := stdjson.Number(lit).Float64()
		sjn, sje := sjjson.Number(lit).Float64()
		if (ste == nil) != (sje == nil) || math.Float64bits(stn) != math.Float64bits(sjn) {
			t.Fatalf("Number(%s).Float64 = %v,%v; std %v,%v", lit, sjn, sje, stn, ste)
		}
	}

	var sjMap, stdMap map[string]float64
	if err := stdjson.Unmarshal([]byte(`{"x":-0}`), &stdMap); err != nil {
		t.Fatalf("encoding/json.Unmarshal map: %v", err)
	}
	if err := sjjson.Unmarshal([]byte(`{"x":-0}`), &sjMap); err != nil {
		t.Fatalf("json.Unmarshal map: %v", err)
	}
	if math.Float64bits(sjMap["x"]) != math.Float64bits(stdMap["x"]) || !math.Signbit(sjMap["x"]) {
		t.Fatalf("json.Unmarshal map x = %v, want %v", sjMap["x"], stdMap["x"])
	}
	var sjArr, stdArr []float64
	if err := stdjson.Unmarshal([]byte(`[-0,-0.0]`), &stdArr); err != nil {
		t.Fatalf("encoding/json.Unmarshal array: %v", err)
	}
	if err := sjjson.Unmarshal([]byte(`[-0,-0.0]`), &sjArr); err != nil {
		t.Fatalf("json.Unmarshal array: %v", err)
	}
	if len(sjArr) != len(stdArr) {
		t.Fatalf("json.Unmarshal array = %v, want %v", sjArr, stdArr)
	}
	for i := range sjArr {
		if math.Float64bits(sjArr[i]) != math.Float64bits(stdArr[i]) || !math.Signbit(sjArr[i]) {
			t.Fatalf("json.Unmarshal array[%d] = %v, want %v", i, sjArr[i], stdArr[i])
		}
	}

	// Numbers that do not fit the target type must expose both the
	// encoding/json-compatible error and the public sj.Error cause.
	numericCases := []struct {
		input string
		newT  func() any
	}{
		{"18446744073709551616", func() any { return new(int64) }},
		{"9223372036854775808", func() any { return new(int64) }},
		{"-9223372036854775809", func() any { return new(int64) }},
		{"18446744073709551616", func() any { return new(uint64) }},
		{"128", func() any { return new(int8) }},
		{"-129", func() any { return new(int8) }},
		{"1e400", func() any { return new(float64) }},
		{"1e309", func() any { return new(float32) }},
		{`{"v":18446744073709551616}`, func() any { return new(struct{ V int64 }) }},
		{`[18446744073709551616]`, func() any { return new([]int64) }},
	}
	for _, tc := range numericCases {
		stdV := tc.newT()
		stdErr := stdjson.Unmarshal([]byte(tc.input), stdV)
		if stdErr == nil {
			t.Fatalf("encoding/json accepted %s into %T", tc.input, stdV)
		}
		sjV := tc.newT()
		sjErr := sjjson.Unmarshal([]byte(tc.input), sjV)
		if sjErr == nil {
			t.Fatalf("json.Unmarshal accepted %s into %T", tc.input, sjV)
		}
		sjUTE, ok := errors.AsType[*sjjson.UnmarshalTypeError](sjErr)
		if !ok {
			t.Fatalf("json.Unmarshal(%s) into %T: err=%T %v, want *json.UnmarshalTypeError",
				tc.input, sjV, sjErr, sjErr)
		}
		if _, ok := errors.AsType[*sj.Error](sjErr); !ok {
			t.Fatalf("json.Unmarshal(%s) into %T: err=%v does not wrap *sj.Error",
				tc.input, sjV, sjErr)
		}
		if stdUTE, ok := errors.AsType[*stdjson.UnmarshalTypeError](stdErr); ok {
			if sjUTE.Value != stdUTE.Value || sjUTE.Type != stdUTE.Type ||
				sjUTE.Offset != stdUTE.Offset || sjUTE.Struct != stdUTE.Struct ||
				sjUTE.Field != stdUTE.Field || sjUTE.Error() != stdUTE.Error() {
				t.Fatalf(
					"json.Unmarshal(%s) UnmarshalTypeError = "+
						"{%q %v %d %q %q}, want {%q %v %d %q %q}",
					tc.input,
					sjUTE.Value,
					sjUTE.Type,
					sjUTE.Offset,
					sjUTE.Struct,
					sjUTE.Field,
					stdUTE.Value,
					stdUTE.Type,
					stdUTE.Offset,
					stdUTE.Struct,
					stdUTE.Field,
				)
			}
		}
		// Decoder path must report the same class of error.
		dec := sjjson.NewDecoder(strings.NewReader(tc.input))
		dv := tc.newT()
		if err := dec.Decode(dv); err == nil {
			t.Fatalf("json.Decoder accepted %s into %T", tc.input, dv)
		} else {
			var ute *sjjson.UnmarshalTypeError
			var sjerr *sj.Error
			if !errors.As(err, &ute) && !errors.As(err, &sjerr) {
				t.Fatalf("json.Decoder(%s) into %T: err=%T %v", tc.input, dv, err, err)
			}
			if !errors.As(err, &sjerr) {
				t.Fatalf("json.Decoder(%s) into %T: err=%v does not wrap *sj.Error",
					tc.input, dv, err)
			}
		}
	}

	// A bigint in an interface value decodes to float64 like encoding/json.
	var sjAny, stdAny any
	in := []byte("18446744073709551616")
	if err := sjjson.Unmarshal(in, &sjAny); err != nil {
		t.Fatalf("json.Unmarshal bigint into any: %v", err)
	}
	if err := stdjson.Unmarshal(in, &stdAny); err != nil {
		t.Fatalf("encoding/json.Unmarshal bigint into any: %v", err)
	}
	if !reflect.DeepEqual(sjAny, stdAny) {
		t.Fatalf("json.Unmarshal bigint into any = %#v, want %#v", sjAny, stdAny)
	}
}

// ---- encoder: newline, indent, escapes, writer errors ---------------------

type fxWriteOnce struct {
	buf  bytes.Buffer
	step int
}

func (w *fxWriteOnce) Write(p []byte) (int, error) {
	if len(p) == 0 {
		return 0, nil
	}
	n := min(w.step, len(p))
	w.buf.Write(p[:n])
	return n, nil
}

type fxErrWriter struct {
	after int
	err   error
	n     int
}

func (w *fxErrWriter) Write(p []byte) (int, error) {
	if w.n >= w.after {
		return 0, w.err
	}
	w.n += len(p)
	return len(p), nil
}

type fxZeroWriter2 struct{}

func (fxZeroWriter2) Write([]byte) (int, error) { return 0, nil }

func TestJSONEncoderStrictSemantics(t *testing.T) {
	val := struct {
		A int      `json:"a"`
		S string   `json:"s"`
		L []string `json:"l"`
	}{A: 1, S: "<>&\u2028\u2029", L: []string{"x", "y"}}

	var stdBuf, sjBuf bytes.Buffer
	stdEnc := stdjson.NewEncoder(&stdBuf)
	if err := stdEnc.Encode(val); err != nil {
		t.Fatalf("encoding/json Encode: %v", err)
	}
	sjEnc := sjjson.NewEncoder(&sjBuf)
	if err := sjEnc.Encode(val); err != nil {
		t.Fatalf("json Encode: %v", err)
	}
	if sjBuf.String() != stdBuf.String() {
		t.Fatalf("default Encode = %q, want %q", sjBuf.String(), stdBuf.String())
	}
	if !bytes.HasSuffix(sjBuf.Bytes(), []byte("\n")) {
		t.Fatalf("default Encode missing trailing newline: %q", sjBuf.String())
	}
	if !strings.Contains(sjBuf.String(), "\\u003c\\u003e\\u0026") ||
		!strings.Contains(sjBuf.String(), "\\u2028\\u2029") {
		t.Fatalf("default Encode did not escape HTML and separators: %q", sjBuf.String())
	}

	// SetEscapeHTML(false) leaves '<', '>', '&' literal while U+2028 and
	// U+2029 stay escaped, as in encoding/json.
	stdBuf.Reset()
	sjBuf.Reset()
	stdEnc = stdjson.NewEncoder(&stdBuf)
	stdEnc.SetEscapeHTML(false)
	if err := stdEnc.Encode(val); err != nil {
		t.Fatalf("encoding/json Encode unescaped: %v", err)
	}
	sjEnc.SetEscapeHTML(false)
	if err := sjEnc.Encode(val); err != nil {
		t.Fatalf("json Encode unescaped: %v", err)
	}
	if sjBuf.String() != stdBuf.String() {
		t.Fatalf("unescaped Encode = %q, want %q", sjBuf.String(), stdBuf.String())
	}
	if strings.Contains(sjBuf.String(), "\\u003c") ||
		!strings.Contains(sjBuf.String(), "\"<>&") {
		t.Fatalf("SetEscapeHTML(false) Encode = %q, want literal HTML chars", sjBuf.String())
	}

	// SetEscapeHTML(true) makes the encoder escape HTML.
	stdBuf.Reset()
	sjBuf.Reset()
	stdEnc = stdjson.NewEncoder(&stdBuf)
	if err := stdEnc.Encode(val); err != nil {
		t.Fatalf("encoding/json Encode escaped: %v", err)
	}
	sjEnc.SetEscapeHTML(true)
	if err := sjEnc.Encode(val); err != nil {
		t.Fatalf("json Encode escaped: %v", err)
	}
	if sjBuf.String() != stdBuf.String() {
		t.Fatalf("escaped Encode = %q, want %q", sjBuf.String(), stdBuf.String())
	}

	// SetIndent matches encoding/json with the HTML escape on and off.
	for _, ind := range [][2]string{{"", "  "}, {"", "\t"}, {"> ", "  "}} {
		for _, escape := range []bool{true, false} {
			stdBuf.Reset()
			sjBuf.Reset()
			stdEnc = stdjson.NewEncoder(&stdBuf)
			stdEnc.SetEscapeHTML(escape)
			stdEnc.SetIndent(ind[0], ind[1])
			if err := stdEnc.Encode(val); err != nil {
				t.Fatalf("encoding/json Encode indent %q escape=%v: %v", ind, escape, err)
			}
			sjEnc = sjjson.NewEncoder(&sjBuf)
			sjEnc.SetEscapeHTML(escape)
			sjEnc.SetIndent(ind[0], ind[1])
			if err := sjEnc.Encode(val); err != nil {
				t.Fatalf("json Encode indent %q escape=%v: %v", ind, escape, err)
			}
			if sjBuf.String() != stdBuf.String() {
				t.Fatalf("indent %q escape=%v Encode = %q, want %q",
					ind, escape, sjBuf.String(), stdBuf.String())
			}
		}
	}
	// SetIndent("", "") disables indentation.
	sjEnc = sjjson.NewEncoder(&sjBuf)
	sjEnc.SetIndent("", "  ")
	sjBuf.Reset()
	if err := sjEnc.Encode(val); err != nil {
		t.Fatalf("json Encode with indent: %v", err)
	}
	if !strings.Contains(sjBuf.String(), "\n  ") {
		t.Fatalf("Encode with indent = %q, want indented output", sjBuf.String())
	}
	sjEnc.SetIndent("", "")
	sjBuf.Reset()
	if err := sjEnc.Encode(val); err != nil {
		t.Fatalf("json Encode after indent reset: %v", err)
	}
	if !strings.HasPrefix(sjBuf.String(), "{") || !strings.HasSuffix(sjBuf.String(), "}\n") ||
		strings.Contains(sjBuf.String(), "\n ") {
		t.Fatalf("Encode after indent reset = %q, want compact single line", sjBuf.String())
	}

	// Consecutive Encode calls emit documents that end with a newline.
	var stream bytes.Buffer
	senc := sjjson.NewEncoder(&stream)
	for _, v := range []any{[]int{1, 2}, "x", true} {
		if err := senc.Encode(v); err != nil {
			t.Fatalf("stream Encode(%v): %v", v, err)
		}
	}
	if stream.String() != "[1,2]\n\"x\"\ntrue\n" {
		t.Fatalf("stream Encode = %q, want %q", stream.String(), "[1,2]\n\"x\"\ntrue\n")
	}
	stdStream := stdjson.NewDecoder(bytes.NewReader(stream.Bytes()))
	var count int
	for {
		var v any
		if err := stdStream.Decode(&v); errors.Is(err, io.EOF) {
			break
		} else if err != nil {
			t.Fatalf("decode sj stream: %v", err)
		}
		count++
	}
	if count != 3 {
		t.Fatalf("sj stream decoded %d values, want 3", count)
	}

	// Writer errors propagate, and the encoder retries a short write that makes
	// progress.
	sentinel := errors.New("write boom")
	if err := sjjson.NewEncoder(&fxErrWriter{after: 0, err: sentinel}).
		Encode(val); !errors.Is(
		err,
		sentinel,
	) {
		t.Fatalf("Encode write error = %v, want %v", err, sentinel)
	}
	if err := sjjson.NewEncoder(fxZeroWriter2{}).Encode(val); !errors.Is(err, io.ErrShortWrite) {
		t.Fatalf("Encode zero writer = %v, want io.ErrShortWrite", err)
	}
	shortW := &fxWriteOnce{step: 1}
	if err := sjjson.NewEncoder(shortW).Encode([]int{1, 2, 3}); err != nil {
		t.Fatalf("Encode short writer: %v", err)
	}
	if shortW.buf.String() != "[1,2,3]\n" {
		t.Fatalf("Encode short writer = %q, want %q", shortW.buf.String(), "[1,2,3]\n")
	}
	// The indented path also handles short writers.
	shortInd := &fxWriteOnce{step: 2}
	ienc := sjjson.NewEncoder(shortInd)
	ienc.SetIndent("", " ")
	if err := ienc.Encode([]int{1, 2}); err != nil {
		t.Fatalf("indented Encode short writer: %v", err)
	}
	if shortInd.buf.String() != "[\n 1,\n 2\n]\n" {
		t.Fatalf("indented Encode short writer = %q", shortInd.buf.String())
	}

	// nil slices and nil maps encode as null, as in encoding/json.
	nilSlice, err := sjjson.Marshal([]int(nil))
	if err != nil || string(nilSlice) != "null" {
		t.Fatalf("Marshal(nil []int) = %q, %v; want null", nilSlice, err)
	}
	nilMap, err := sjjson.Marshal(map[string]int(nil))
	if err != nil || string(nilMap) != "null" {
		t.Fatalf("Marshal(nil map) = %q, %v; want null", nilMap, err)
	}
}

// ---- streaming Decoder: reset, chunk boundaries, errors after a value -----

func TestJSONDecoderStreamingResetAndTrailing(t *testing.T) {
	stream := `[1,2,3] [4] [] null {"a":1,"b":2} {"b":3,"c":4}`
	chunked := &diffChunkReader{data: []byte(stream)}
	stdDec := stdjson.NewDecoder(strings.NewReader(stream))
	sjDec := sjjson.NewDecoder(chunked)

	var sjSlice, stdSlice []int
	for i := range 4 {
		sjErr := sjDec.Decode(&sjSlice)
		stdErr := stdDec.Decode(&stdSlice)
		if (sjErr == nil) != (stdErr == nil) {
			t.Fatalf("slice decode %d: sj err=%v, std err=%v", i, sjErr, stdErr)
		}
		if i == 3 {
			if sjSlice != nil || stdSlice != nil {
				t.Fatalf("decode null into slice = %#v / %#v, want nil", sjSlice, stdSlice)
			}
			continue
		}
		if !reflect.DeepEqual(sjSlice, stdSlice) {
			t.Fatalf("slice decode %d = %#v, want %#v", i, sjSlice, stdSlice)
		}
	}
	var sjMap, stdMap map[string]int
	for i := range 2 {
		sjErr := sjDec.Decode(&sjMap)
		stdErr := stdDec.Decode(&stdMap)
		if sjErr != nil || stdErr != nil {
			t.Fatalf("map decode %d: sj err=%v, std err=%v", i, sjErr, stdErr)
		}
		if !reflect.DeepEqual(sjMap, stdMap) {
			t.Fatalf("map decode %d = %#v, want %#v", i, sjMap, stdMap)
		}
	}
	if err := sjDec.Decode(&sjMap); !errors.Is(err, io.EOF) {
		t.Fatalf("final Decode = %v, want io.EOF", err)
	}
	if err := stdDec.Decode(&stdMap); !errors.Is(err, io.EOF) {
		t.Fatalf("std final Decode = %v, want io.EOF", err)
	}

	// Both decoders must fail on an error after a valid document. The exact
	// engine message differs, so only error presence and EOF matter.
	trailing := []string{
		`{"a":1} garb`,
		`{"a":1} {`,
		`{"a":1} [1,`,
		`{"a":1} ?`,
	}
	for _, in := range trailing {
		sjD := sjjson.NewDecoder(&diffChunkReader{data: []byte(in)})
		stdD := stdjson.NewDecoder(strings.NewReader(in))
		var v1, v2 any
		if err := sjD.Decode(&v1); err != nil {
			t.Fatalf("json.Decoder first Decode(%s): %v", in, err)
		}
		if err := stdD.Decode(&v1); err != nil {
			t.Fatalf("encoding/json first Decode(%s): %v", in, err)
		}
		sjErr := sjD.Decode(&v2)
		stdErr := stdD.Decode(&v2)
		if (sjErr == nil) != (stdErr == nil) {
			t.Fatalf("trailing %s: sj err=%v, std err=%v", in, sjErr, stdErr)
		}
	}

	// UseNumber produces this package's Number values.
	numDec := sjjson.NewDecoder(&diffChunkReader{data: []byte(`{"n":1.5,"m":[-0,2]}`)})
	numDec.UseNumber()
	var got map[string]any
	if err := numDec.Decode(&got); err != nil {
		t.Fatalf("UseNumber Decode: %v", err)
	}
	if n, ok := got["n"].(sjjson.Number); !ok || n != "1.5" {
		t.Fatalf("UseNumber n = %#v (%T), want json.Number(1.5)", got["n"], got["n"])
	}
	arr, ok := got["m"].([]any)
	if !ok || len(arr) != 2 {
		t.Fatalf("UseNumber m = %#v", got["m"])
	}
	if n, ok := arr[0].(sjjson.Number); !ok || n != "-0" {
		t.Fatalf("UseNumber m[0] = %#v, want json.Number(-0)", arr[0])
	}
	if f, err := arr[0].(sjjson.Number).Float64(); err != nil || !math.Signbit(f) {
		t.Fatalf("UseNumber -0 Float64 = %v, %v; want -0", f, err)
	}

	// InputOffset and Buffered stay aligned with encoding/json across values.
	decStream := `{"a":1} [2,3] "tail"`
	sjD := sjjson.NewDecoder(&diffChunkReader{data: []byte(decStream)})
	stdD := stdjson.NewDecoder(strings.NewReader(decStream))
	for i := range 3 {
		var sv, tv any
		if err := sjD.Decode(&sv); err != nil {
			t.Fatalf("Decode %d: %v", i, err)
		}
		if err := stdD.Decode(&tv); err != nil {
			t.Fatalf("std Decode %d: %v", i, err)
		}
		if !reflect.DeepEqual(sv, tv) {
			t.Fatalf("Decode %d = %#v, want %#v", i, sv, tv)
		}
		if sjD.InputOffset() != stdD.InputOffset() {
			t.Fatalf("Decode %d InputOffset = %d, want %d",
				i, sjD.InputOffset(), stdD.InputOffset())
		}
	}

	// Unmarshal and Decoder reject a BOM at the start like encoding/json.
	bom := []byte("\xef\xbb\xbf{\"a\":1}")
	var bv any
	if err := sjjson.Unmarshal(bom, &bv); err == nil {
		t.Fatal("json.Unmarshal accepted leading BOM")
	}
	if err := sjjson.NewDecoder(bytes.NewReader(bom)).Decode(&bv); err == nil {
		t.Fatal("json.Decoder accepted leading BOM")
	}
	// json.Valid rejects a BOM at the start like encoding/json.
	if stdjson.Valid(bom) {
		t.Fatal("encoding/json.Valid accepted leading BOM")
	}
	if sjjson.Valid(bom) {
		t.Fatal("json.Valid accepted leading BOM")
	}
}

// ---- random value parity fuzz targets ------------------------------------

func fxAnyValueGen(depth int) *rapid.Generator[any] {
	scalar := rapid.OneOf(
		rapid.Just[any](nil),
		rapid.Map(rapid.Bool(), func(v bool) any { return v }),
		rapid.Map(rapid.IntRange(-1_000_000, 1_000_000), func(v int) any { return v }),
		rapid.Map(rapid.Float64Range(-1e12, 1e12), func(v float64) any { return v }),
		rapid.Map(diffStringGen(), func(v string) any { return v }),
	)
	if depth <= 0 {
		return scalar
	}
	child := fxAnyValueGen(depth - 1)
	return rapid.OneOf(
		scalar,
		rapid.Map(rapid.SliceOfN(child, 0, 4), func(v []any) any { return v }),
		rapid.Map(
			rapid.MapOfN(diffStringGen(), child, 0, 4),
			func(v map[string]any) any { return v },
		),
	)
}

var fxAnyValue = fxAnyValueGen(3)

func fxCheckFacadeValueParity(t *rapid.T, v any) {
	// Marshal parity is semantic: the test parses both outputs with
	// encoding/json again.
	sjOut, sjErr := sjjson.Marshal(v)
	stdOut, stdErr := stdjson.Marshal(v)
	if (sjErr == nil) != (stdErr == nil) {
		t.Fatalf("Marshal(%#v): sj err=%v, std err=%v", v, sjErr, stdErr)
	}
	if sjErr == nil {
		var sjBack, stdBack any
		if err := stdjson.Unmarshal(sjOut, &sjBack); err != nil {
			t.Fatalf("encoding/json.Unmarshal(sj Marshal %#v = %s): %v", v, sjOut, err)
		}
		if err := stdjson.Unmarshal(stdOut, &stdBack); err != nil {
			t.Fatalf("encoding/json.Unmarshal(std Marshal %#v = %s): %v", v, stdOut, err)
		}
		if !reflect.DeepEqual(sjBack, stdBack) {
			t.Fatalf("Marshal(%#v): sj=%s -> %#v, std=%s -> %#v",
				v, sjOut, sjBack, stdOut, stdBack)
		}
	}
	// Unmarshal parity on JSON that encoding/json produces: no invalid UTF-8, no
	// out-of-range numbers, and no BOM.
	doc, err := stdjson.Marshal(v)
	if err != nil {
		t.Fatalf("stdjson.Marshal: %v", err)
	}
	var sjGot, stdGot any
	sjUErr := sjjson.Unmarshal(doc, &sjGot)
	stdUErr := stdjson.Unmarshal(doc, &stdGot)
	if (sjUErr == nil) != (stdUErr == nil) {
		t.Fatalf("Unmarshal(%s): sj err=%v, std err=%v", doc, sjUErr, stdUErr)
	}
	if sjUErr == nil && !reflect.DeepEqual(sjGot, stdGot) {
		t.Fatalf("Unmarshal(%s) = %#v, want %#v", doc, sjGot, stdGot)
	}
	if sjjson.Valid(doc) != stdjson.Valid(doc) {
		t.Fatalf("Valid(%s) = %v, want %v", doc, sjjson.Valid(doc), stdjson.Valid(doc))
	}
}

func TestPBTJSONFacadeParityRapid(t *testing.T) {
	rapid.Check(t, func(t *rapid.T) {
		v := fxAnyValue.Draw(t, "value")
		fxCheckFacadeValueParity(t, v)
	})
}

func FuzzJSONFacadeParity(f *testing.F) {
	f.Add([]byte(`{"a":1,"b":[true,null,"x"]}`))
	f.Add([]byte(`[]`))
	f.Add([]byte(`"text"`))
	f.Fuzz(rapid.MakeFuzz(func(t *rapid.T) {
		v := fxAnyValue.Draw(t, "value")
		fxCheckFacadeValueParity(t, v)
	}))
}

// ---- parity tests for encoding/json slice and struct semantics -------------

// TestJSONTypedSliceNullElement checks the primitive-slice fast paths in
// decode/decode_fast_paths.go: decodeSignedSliceAt, decodeUnsignedSliceAt,
// decodeFloat32SliceAt, decodeBoolSliceAt, and decodeStringSliceAt. A null
// element decodes as the zero value and consumes the next comma. Thus
// interior nulls match encoding/json.
func TestJSONTypedSliceNullElement(t *testing.T) {
	type outer struct {
		Sl []int    `json:"sl"`
		Ss []string `json:"ss"`
		B  []bool   `json:"b"`
	}
	cases := []struct {
		name string
		in   string
		newT func() any
	}{
		{"[]int [null,1]", `[null,1]`, func() any { return new([]int) }},
		{"[]int [1,null,2]", `[1,null,2]`, func() any { return new([]int) }},
		{"[]uint [null,1]", `[null,1]`, func() any { return new([]uint) }},
		{"[]bool [null,true]", `[null,true]`, func() any { return new([]bool) }},
		{"struct field []int", `{"sl":[null,1]}`, func() any { return new(outer) }},
		{"struct field []string", `{"ss":[null,"a"]}`, func() any { return new(outer) }},
		{"struct field []bool", `{"b":[null,true]}`, func() any { return new(outer) }},
	}
	var syms []string
	for _, tc := range cases {
		got := tc.newT()
		if err := sjjson.Unmarshal([]byte(tc.in), got); err != nil {
			syms = append(syms, fmt.Sprintf("%s: %v", tc.name, err))
		}
	}
	if len(syms) > 0 {
		t.Fatalf("primitive slice null element failed: %s", strings.Join(syms, "; "))
	}
	for _, tc := range cases {
		got, want := tc.newT(), tc.newT()
		if err := sjjson.Unmarshal([]byte(tc.in), got); err != nil {
			t.Fatalf("%s: json.Unmarshal: %v", tc.name, err)
		}
		if err := stdjson.Unmarshal([]byte(tc.in), want); err != nil {
			t.Fatalf("%s: encoding/json.Unmarshal: %v", tc.name, err)
		}
		if !reflect.DeepEqual(got, want) {
			t.Fatalf("%s: json=%#v, encoding/json=%#v", tc.name, got, want)
		}
	}
}

// TestJSONNestedStructSliceNullReuse checks the nested direct-struct slice
// decoder decodeDirectStructSliceAt and decodeDirectStructSliceGeneric in
// decode/decode_direct.go. A null element does not change the slice element,
// as in encoding/json: {"ns":[null]} into
// Outer{Ns: []Inner{{"old0", 7}}} keeps Inner{"old0", 7}.
func TestJSONNestedStructSliceNullReuse(t *testing.T) {
	type outer struct {
		Ns []fxInner `json:"ns"`
	}
	prior := []fxInner{{E: "old0", X: 7}, {E: "old1", X: 8}}
	in := `{"ns":[null,{"e":"new","x":1}]}`
	stdGot := outer{Ns: append([]fxInner(nil), prior...)}
	sjGot := outer{Ns: append([]fxInner(nil), prior...)}
	if err := stdjson.Unmarshal([]byte(in), &stdGot); err != nil {
		t.Fatalf("encoding/json.Unmarshal: %v", err)
	}
	if err := sjjson.Unmarshal([]byte(in), &sjGot); err != nil {
		t.Fatalf("nested struct slice null element: %v", err)
	}
	if !reflect.DeepEqual(sjGot, stdGot) {
		t.Fatalf("nested struct slice null element: sj=%#v, std=%#v", sjGot, stdGot)
	}
}
