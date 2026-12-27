package decode_test

import (
	stdjson "encoding/json"
	"errors"
	"io"
	"maps"
	"math"
	"reflect"
	"strings"
	"testing"

	"pgregory.net/rapid"

	sjjson "github.com/sleepingeight/sj/json"
)

// ---- shared generators ----

func gmStrGen() *rapid.Generator[string] {
	return rapid.Map(
		rapid.OneOf(
			rapid.String(),
			rapid.SampledFrom([]string{
				"", "a", "E", "k", "é", "0", "x y", "line\nbreak",
				`quote"slash\`, "<>&", "\u2028\u2029", "\x00\x1f",
			}),
		),
		func(s string) string { return strings.ToValidUTF8(s, "\uFFFD") },
	)
}

func gmKeyGen() *rapid.Generator[string] {
	return rapid.Map(rapid.SampledFrom([]string{
		"a", "b", "k", "é", "", "x", "key", "K",
	}), func(s string) string { return s })
}

type gmItem struct {
	E string `json:"e"`
	X int    `json:"x"`
}

type gmContainer struct {
	Slice []gmItem          `json:"slice"`
	Ints  []int             `json:"ints"`
	Map   map[string]int    `json:"map"`
	SMap  map[string]string `json:"smap"`
	IMap  map[string]gmItem `json:"imap"`
	AMap  map[string]any    `json:"amap"`
	Inner gmItem            `json:"inner"`
	Ptr   *gmItem           `json:"ptr"`
	Arr   [3]int            `json:"arr"`
	Str   string            `json:"str"`
	Num   int64             `json:"num"`
	Flag  bool              `json:"flag"`
}

func (c gmContainer) clone() gmContainer {
	out := c
	if c.Slice != nil {
		out.Slice = make([]gmItem, len(c.Slice), len(c.Slice)+2)
		copy(out.Slice, c.Slice)
	}
	if c.Ints != nil {
		out.Ints = make([]int, len(c.Ints), len(c.Ints)+2)
		copy(out.Ints, c.Ints)
	}
	if c.Map != nil {
		out.Map = make(map[string]int, len(c.Map)+2)
		maps.Copy(out.Map, c.Map)
	}
	if c.SMap != nil {
		out.SMap = make(map[string]string, len(c.SMap)+2)
		maps.Copy(out.SMap, c.SMap)
	}
	if c.IMap != nil {
		out.IMap = make(map[string]gmItem, len(c.IMap)+2)
		maps.Copy(out.IMap, c.IMap)
	}
	if c.AMap != nil {
		out.AMap = make(map[string]any, len(c.AMap)+2)
		maps.Copy(out.AMap, c.AMap)
	}
	if c.Ptr != nil {
		p := *c.Ptr
		out.Ptr = &p
	}
	return out
}

func gmItemGen() *rapid.Generator[gmItem] {
	return rapid.Custom(func(t *rapid.T) gmItem {
		return gmItem{
			E: gmStrGen().Draw(t, "item_e"),
			X: rapid.IntRange(-50, 50).Draw(t, "item_x"),
		}
	})
}

func gmAnyScalarGen() *rapid.Generator[any] {
	return rapid.Custom(func(t *rapid.T) any {
		switch rapid.IntRange(0, 4).Draw(t, "any_kind") {
		case 0:
			return nil
		case 1:
			return rapid.Bool().Draw(t, "any_b")
		case 2:
			return rapid.IntRange(-100, 100).Draw(t, "any_i")
		case 3:
			return rapid.SampledFrom([]float64{0, 1.5, -2.25, 1e10}).Draw(t, "any_f")
		default:
			return gmStrGen().Draw(t, "any_s")
		}
	})
}

func gmPriorGen() *rapid.Generator[gmContainer] {
	return rapid.Custom(func(t *rapid.T) gmContainer {
		var c gmContainer
		switch rapid.IntRange(0, 2).Draw(t, "slice_prior") {
		case 0:
			c.Slice = nil
		case 1:
			c.Slice = []gmItem{}
		default:
			c.Slice = rapid.SliceOfN(gmItemGen(), 1, 3).Draw(t, "slice_items")
		}
		switch rapid.IntRange(0, 2).Draw(t, "ints_prior") {
		case 0:
			c.Ints = nil
		case 1:
			c.Ints = []int{}
		default:
			c.Ints = rapid.SliceOfN(rapid.IntRange(-20, 20), 1, 4).Draw(t, "ints_v")
		}
		switch rapid.IntRange(0, 2).Draw(t, "map_prior") {
		case 0:
			c.Map = nil
		case 1:
			c.Map = map[string]int{}
		default:
			c.Map = rapid.MapOfN(gmKeyGen(), rapid.IntRange(-20, 20), 1, 3).Draw(t, "map_v")
		}
		switch rapid.IntRange(0, 2).Draw(t, "smap_prior") {
		case 0:
			c.SMap = nil
		case 1:
			c.SMap = map[string]string{}
		default:
			c.SMap = rapid.MapOfN(gmKeyGen(), gmStrGen(), 1, 3).Draw(t, "smap_v")
		}
		switch rapid.IntRange(0, 2).Draw(t, "imap_prior") {
		case 0:
			c.IMap = nil
		case 1:
			c.IMap = map[string]gmItem{}
		default:
			c.IMap = rapid.MapOfN(gmKeyGen(), gmItemGen(), 1, 2).Draw(t, "imap_v")
		}
		switch rapid.IntRange(0, 2).Draw(t, "amap_prior") {
		case 0:
			c.AMap = nil
		case 1:
			c.AMap = map[string]any{}
		default:
			c.AMap = rapid.MapOfN(gmKeyGen(), gmAnyScalarGen(), 1, 3).Draw(t, "amap_v")
		}
		c.Inner = gmItemGen().Draw(t, "inner")
		c.Ptr = rapid.Ptr(gmItemGen(), true).Draw(t, "ptr")
		c.Arr = [3]int{
			rapid.IntRange(-20, 20).Draw(t, "arr0"),
			rapid.IntRange(-20, 20).Draw(t, "arr1"),
			rapid.IntRange(-20, 20).Draw(t, "arr2"),
		}
		c.Str = gmStrGen().Draw(t, "str")
		c.Num = rapid.Int64Range(-1_000_000, 1_000_000).Draw(t, "num")
		c.Flag = rapid.Bool().Draw(t, "flag")
		return c
	})
}

// ---- JSON document generators ----

func gmItemJSONGen() *rapid.Generator[any] {
	return rapid.Custom(func(t *rapid.T) any {
		switch rapid.IntRange(0, 4).Draw(t, "item_json_kind") {
		case 0:
			return nil
		case 1:
			return map[string]any{}
		default:
			m := map[string]any{}
			if rapid.Bool().Draw(t, "has_e") {
				m["e"] = gmStrGen().Draw(t, "json_e")
			}
			if rapid.Bool().Draw(t, "has_x") {
				m["x"] = rapid.IntRange(-30, 30).Draw(t, "json_x")
			}
			if rapid.Bool().Draw(t, "has_upper_x") {
				m["X"] = rapid.IntRange(-30, 30).Draw(t, "json_X")
			}
			return m
		}
	})
}

func gmFieldValueGen(field string) *rapid.Generator[any] {
	return rapid.Custom(func(t *rapid.T) any {
		switch field {
		case "slice":
			switch rapid.IntRange(0, 3).Draw(t, "v_slice_kind") {
			case 0:
				return nil
			case 1:
				return []any{}
			case 2:
				return rapid.SliceOfN(gmItemJSONGen(), 1, 3).Draw(t, "v_slice_items")
			default:
				return rapid.SampledFrom([]any{"oops", 3, true}).Draw(t, "v_slice_wrong")
			}
		case "ints":
			switch rapid.IntRange(0, 3).Draw(t, "v_ints_kind") {
			case 0:
				return nil
			case 1:
				return []any{}
			case 2:
				return rapid.Custom(func(t *rapid.T) []any {
					n := rapid.IntRange(1, 4).Draw(t, "v_ints_n")
					out := make([]any, 0, n)
					for range n {
						if rapid.Bool().Draw(t, "int_null") {
							out = append(out, nil)
							continue
						}
						out = append(out, rapid.IntRange(-30, 30).Draw(t, "int_v"))
					}
					return out
				}).Draw(t, "v_ints_items")
			default:
				return rapid.SampledFrom([]any{"x", map[string]any{}}).Draw(t, "v_ints_wrong")
			}
		case "map":
			switch rapid.IntRange(0, 3).Draw(t, "v_map_kind") {
			case 0:
				return nil
			case 1:
				return map[string]any{}
			case 2:
				return rapid.Custom(func(t *rapid.T) any {
					m := map[string]any{}
					for _, k := range rapid.SliceOfN(gmKeyGen(), 0, 3).Draw(t, "map_keys") {
						if rapid.Bool().Draw(t, "map_null") {
							m[k] = nil
						} else {
							m[k] = rapid.IntRange(-30, 30).Draw(t, "map_val")
						}
					}
					return m
				}).Draw(t, "v_map_obj")
			default:
				return rapid.SampledFrom([]any{"x", []any{1}}).Draw(t, "v_map_wrong")
			}
		case "smap":
			switch rapid.IntRange(0, 3).Draw(t, "v_smap_kind") {
			case 0:
				return nil
			case 1:
				return map[string]any{}
			case 2:
				return rapid.Custom(func(t *rapid.T) any {
					m := map[string]any{}
					for _, k := range rapid.SliceOfN(gmKeyGen(), 0, 3).Draw(t, "smap_keys") {
						if rapid.Bool().Draw(t, "smap_null") {
							m[k] = nil
						} else {
							m[k] = gmStrGen().Draw(t, "smap_val")
						}
					}
					return m
				}).Draw(t, "v_smap_obj")
			default:
				return 7
			}
		case "imap":
			switch rapid.IntRange(0, 2).Draw(t, "v_imap_kind") {
			case 0:
				return nil
			case 1:
				return map[string]any{}
			default:
				return rapid.Custom(func(t *rapid.T) any {
					m := map[string]any{}
					for _, k := range rapid.SliceOfN(gmKeyGen(), 0, 2).Draw(t, "imap_keys") {
						m[k] = gmItemJSONGen().Draw(t, "imap_val")
					}
					return m
				}).Draw(t, "v_imap_obj")
			}
		case "amap":
			switch rapid.IntRange(0, 2).Draw(t, "v_amap_kind") {
			case 0:
				return nil
			case 1:
				return map[string]any{}
			default:
				return rapid.Custom(func(t *rapid.T) any {
					m := map[string]any{}
					for _, k := range rapid.SliceOfN(gmKeyGen(), 0, 3).Draw(t, "amap_keys") {
						m[k] = gmAnyScalarGen().Draw(t, "amap_val")
					}
					return m
				}).Draw(t, "v_amap_obj")
			}
		case "inner":
			return gmItemJSONGen().Draw(t, "v_inner")
		case "ptr":
			if rapid.IntRange(0, 3).Draw(t, "v_ptr_kind") == 0 {
				return rapid.SampledFrom([]any{"bad", 1}).Draw(t, "v_ptr_wrong")
			}
			return gmItemJSONGen().Draw(t, "v_ptr_item")
		case "arr":
			switch rapid.IntRange(0, 3).Draw(t, "v_arr_kind") {
			case 0:
				return nil
			case 1:
				return []any{}
			case 2:
				return rapid.SliceOfN(rapid.Custom(func(t *rapid.T) any {
					if rapid.Bool().Draw(t, "arr_null") {
						return nil
					}
					return rapid.IntRange(-30, 30).Draw(t, "arr_el")
				}), 0, 4).Draw(t, "v_arr_items")
			default:
				return "bad"
			}
		case "str":
			if rapid.Bool().Draw(t, "v_str_null") {
				return nil
			}
			return gmStrGen().Draw(t, "v_str")
		case "num":
			switch rapid.IntRange(0, 2).Draw(t, "v_num_kind") {
			case 0:
				return nil
			case 1:
				return rapid.IntRange(-1000, 1000).Draw(t, "v_num_i")
			default:
				return 1.5
			}
		case "flag":
			switch rapid.IntRange(0, 2).Draw(t, "v_flag_kind") {
			case 0:
				return nil
			case 1:
				return rapid.Bool().Draw(t, "v_flag_b")
			default:
				return 2
			}
		default:
			return gmAnyScalarGen().Draw(t, "v_unknown")
		}
	})
}

var gmFieldNames = []string{
	"slice", "Slice", "SLICE",
	"ints", "Ints", "INTS",
	"map", "Map", "MAP",
	"smap", "SMap",
	"imap", "IMap",
	"amap", "AMap",
	"inner", "Inner", "INNER",
	"ptr", "Ptr", "PTR",
	"arr", "Arr",
	"str", "Str", "STR",
	"num", "Num", "NUM",
	"flag", "Flag", "FLAG",
	"unknown", "extra",
}

func gmCanonField(name string) string {
	switch strings.ToLower(name) {
	case "slice", "ints", "map", "smap", "imap", "amap", "inner", "ptr",
		"arr", "str", "num", "flag":
		return strings.ToLower(name)
	}
	return "unknown"
}

var gmFixedJSON = []string{
	`null`,
	`{}`,
	`{"slice":null,"ints":null,"map":null,"smap":null,"imap":null,"amap":null,` +
		`"inner":null,"ptr":null,"arr":null,"str":null,"num":null,"flag":null}`,
	`{"slice":[],"ints":[],"map":{},"smap":{},"imap":{},"amap":{}}`,
	`{"slice":[{"e":"a","x":1},null,{"E":"b","X":2}]}`,
	`{"map":{"a":1,"a":2,"b":null}}`,
	`{"inner":{"e":"z"},"ptr":{"x":5}}`,
	`{"ptr":{}}`,
	`{"arr":[null,2,3,4]}`,
	`{"arr":[1,2]}`,
	`{"amap":{"x":{"nested":[1,2,null]},"y":null}}`,
	`{"imap":{"k":{"e":"q"},"n":null}}`,
	`{"slice":[{"e":1}],"map":{"a":"b"}}`,
	`{"slice":[1,2],"ints":["x"]}`,
	`[1,2]`,
	`"x"`,
	`123`,
	`true`,
	`{"SLICE":[{"x":1}],"MAP":{"a":3},"INNER":{"E":"u"},"PTR":null,` +
		`"ARR":[9],"STR":"s","NUM":7,"FLAG":true}`,
	`{"slice":[],"backup":1,"slice":[{"e":"b"}]}`,
}

func gmDocGen() *rapid.Generator[[]byte] {
	return rapid.Custom(func(t *rapid.T) []byte {
		if rapid.IntRange(0, 3).Draw(t, "fixed") == 0 {
			s := rapid.SampledFrom(gmFixedJSON).Draw(t, "fixed_json")
			return []byte(s)
		}
		n := rapid.IntRange(0, 8).Draw(t, "entries")
		var sb strings.Builder
		sb.WriteByte('{')
		for i := range n {
			if i > 0 {
				sb.WriteByte(',')
			}
			key := rapid.SampledFrom(gmFieldNames).Draw(t, "field")
			val := gmFieldValueGen(gmCanonField(key)).Draw(t, "val")
			rawKey, err := stdjson.Marshal(key)
			if err != nil {
				t.Fatalf("marshal key: %v", err)
			}
			rawVal, err := stdjson.Marshal(val)
			if err != nil {
				t.Fatalf("marshal value: %v", err)
			}
			sb.Write(rawKey)
			sb.WriteByte(':')
			sb.Write(rawVal)
		}
		sb.WriteByte('}')
		return []byte(sb.String())
	})
}

func gmCheckContainerUnmarshal(t *rapid.T, prior gmContainer, data []byte) {
	t.Helper()
	sjGot := prior.clone()
	stdGot := prior.clone()
	sjErr := sjjson.Unmarshal(data, &sjGot)
	stdErr := stdjson.Unmarshal(data, &stdGot)
	if (sjErr == nil) != (stdErr == nil) {
		t.Fatalf("Unmarshal(%q) over prior %#v: sj err=%v, std err=%v",
			data, prior, sjErr, stdErr)
	}
	if sjErr != nil {
		return
	}
	if !reflect.DeepEqual(sjGot, stdGot) {
		t.Fatalf("Unmarshal(%q) over prior %#v:\n sj=%#v\nstd=%#v",
			data, prior, sjGot, stdGot)
	}
}

func FuzzUnmarshalJSONContainerSemantics(f *testing.F) {
	f.Add([]byte("{}"))
	f.Add([]byte(`{"slice":null,"map":{}}`))
	f.Add([]byte(`[1,2,3]`))
	f.Fuzz(rapid.MakeFuzz(func(t *rapid.T) {
		prior := gmPriorGen().Draw(t, "prior")
		data := gmDocGen().Draw(t, "data")
		gmCheckContainerUnmarshal(t, prior, data)
	}))
}

// ---- random Go value: json.Marshal and stdjson.Marshal agreement ----

type gmEmbInner struct {
	EA int    `json:"ea"`
	EB string `json:"eb,omitempty"`
}

type gmRoundItem struct {
	E string `json:"e"`
	X int    `json:"x,omitempty"`
}

type gmRound struct {
	gmEmbInner
	Str    string            `json:"str"`
	HTML   string            `json:"html,omitempty"`
	Int    int64             `json:"int"`
	Uint   uint64            `json:"uint"`
	F64    float64           `json:"f64"`
	F32    float32           `json:"f32"`
	Bool   bool              `json:"bool"`
	Ptr    *int              `json:"ptr"`
	Slice  []int             `json:"slice"`
	Items  []gmRoundItem     `json:"items"`
	Map    map[string]int    `json:"map"`
	Iface  any               `json:"iface"`
	Raw    sjjson.RawMessage `json:"raw,omitempty"`
	Num    sjjson.Number     `json:"num,omitempty"`
	Arr    [2]int            `json:"arr"`
	Quoted int               `json:"quoted,string"`
	Skip   string            `json:"-"`
}

func gmFloatGen() *rapid.Generator[float64] {
	return rapid.OneOf(
		rapid.Float64Range(-1e12, 1e12),
		rapid.SampledFrom([]float64{
			0, math.Copysign(0, -1), 1e300, 1e-300, math.MaxFloat64,
			math.SmallestNonzeroFloat64, -1.5, 0.1, 1e21, 1e-7,
		}),
	)
}

func gmRoundItemGen() *rapid.Generator[gmRoundItem] {
	return rapid.Custom(func(t *rapid.T) gmRoundItem {
		return gmRoundItem{
			E: gmStrGen().Draw(t, "ri_e"),
			X: rapid.IntRange(-1000, 1000).Draw(t, "ri_x"),
		}
	})
}

func gmIfaceAnyGen() *rapid.Generator[any] {
	return rapid.Custom(func(t *rapid.T) any {
		switch rapid.IntRange(0, 6).Draw(t, "if_kind") {
		case 0:
			return nil
		case 1:
			return rapid.Bool().Draw(t, "if_b")
		case 2:
			return gmStrGen().Draw(t, "if_s")
		case 3:
			return gmFloatGen().Draw(t, "if_f")
		case 4:
			return rapid.SliceOfN(rapid.Custom(func(t *rapid.T) any {
				switch rapid.IntRange(0, 1).Draw(t, "arr_kind") {
				case 0:
					return gmFloatGen().Draw(t, "arr_f")
				default:
					return gmStrGen().Draw(t, "arr_s")
				}
			}), 1, 3).Draw(t, "if_arr")
		default:
			m := map[string]any{}
			for _, k := range rapid.SliceOfN(gmKeyGen(), 0, 2).Draw(t, "if_keys") {
				if rapid.Bool().Draw(t, "if_val_null") {
					m[k] = nil
				} else {
					m[k] = float64(rapid.IntRange(-50, 50).Draw(t, "if_val"))
				}
			}
			return m
		}
	})
}

func gmRoundGen() *rapid.Generator[gmRound] {
	return rapid.Custom(func(t *rapid.T) gmRound {
		inner := gmEmbInner{
			EA: rapid.IntRange(-1000, 1000).Draw(t, "ea"),
			EB: gmStrGen().Draw(t, "eb"),
		}
		v := gmRound{
			gmEmbInner: inner,
			Str:        gmStrGen().Draw(t, "str"),
			HTML: rapid.SampledFrom([]string{"", "<x>", "a&b", "\u2028\u2029", "<script>&"}).
				Draw(t, "html"),
			Int:  rapid.Int64().Draw(t, "int"),
			Uint: rapid.Uint64().Draw(t, "uint"),
			F64:  gmFloatGen().Draw(t, "f64"),
			F32: rapid.SampledFrom([]float32{0, float32(math.Copysign(0, -1)), 1.5, -2.25, 1e10}).
				Draw(t, "f32"),
			Bool:   rapid.Bool().Draw(t, "bool"),
			Ptr:    rapid.Ptr(rapid.Int(), true).Draw(t, "ptr"),
			Quoted: rapid.IntRange(-1_000_000, 1_000_000).Draw(t, "quoted"),
			Skip:   "ignored",
		}
		if rapid.Bool().Draw(t, "slice_nil") {
			// Nil slices and maps are excluded. SJ encodes them as [] and {} and
			// not as null. This divergence is documented and tested separately.
			v.Slice = []int{}
		} else {
			v.Slice = rapid.SliceOfN(rapid.Int(), 1, 4).Draw(t, "slice")
		}
		v.Items = rapid.SliceOfN(gmRoundItemGen(), 0, 3).Draw(t, "items")
		if rapid.Bool().Draw(t, "map_empty") {
			v.Map = map[string]int{}
		} else {
			v.Map = rapid.MapOfN(gmKeyGen(), rapid.Int(), 1, 3).Draw(t, "map")
		}
		v.Iface = gmIfaceAnyGen().Draw(t, "iface")
		switch rapid.IntRange(0, 5).Draw(t, "raw_kind") {
		case 0:
			v.Raw = nil
		case 1:
			v.Raw = sjjson.RawMessage(`null`)
		case 2:
			v.Raw = sjjson.RawMessage(`true`)
		case 3:
			v.Raw = sjjson.RawMessage(`1.5`)
		case 4:
			v.Raw = sjjson.RawMessage(`[1,2]`)
		default:
			v.Raw = sjjson.RawMessage(`{"k":true}`)
		}
		switch rapid.IntRange(0, 6).Draw(t, "num_kind") {
		case 0:
			v.Num = ""
		case 1:
			v.Num = "0"
		case 2:
			v.Num = "-0"
		case 3:
			v.Num = "1.5"
		case 4:
			v.Num = "-12"
		case 5:
			v.Num = "1e2"
		default:
			v.Num = "1234567890123"
		}
		v.Arr = [2]int{
			rapid.IntRange(-1000, 1000).Draw(t, "arr0"),
			rapid.IntRange(-1000, 1000).Draw(t, "arr1"),
		}
		return v
	})
}

func gmSameFloat64(a, b float64) bool {
	if a != b {
		return false
	}
	if a == 0 {
		return math.Signbit(a) == math.Signbit(b)
	}
	return true
}

func gmCheckRoundTripValue(t *rapid.T, what string, got, want gmRound) {
	t.Helper()
	if !gmSameFloat64(got.F64, want.F64) {
		t.Fatalf("%s: F64 = %v (sign %v), want %v (sign %v)",
			what, got.F64, math.Signbit(got.F64), want.F64, math.Signbit(want.F64))
	}
	if !gmSameFloat64(float64(got.F32), float64(want.F32)) {
		t.Fatalf("%s: F32 = %v, want %v", what, got.F32, want.F32)
	}
	got.F64, want.F64 = 0, 0
	got.F32, want.F32 = 0, 0
	// Skip is json:"-" and is never transmitted.
	got.Skip, want.Skip = "", ""
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("%s:\n got=%#v\nwant=%#v", what, got, want)
	}
}

func gmCheckEncodingParity(t *rapid.T, v gmRound) {
	t.Helper()
	sjBytes, sjErr := sjjson.Marshal(v)
	stdBytes, stdErr := stdjson.Marshal(v)
	if (sjErr == nil) != (stdErr == nil) {
		t.Fatalf("Marshal(%#v): sj err=%v, std err=%v", v, sjErr, stdErr)
	}
	if sjErr != nil {
		return
	}
	if !stdjson.Valid(sjBytes) {
		t.Fatalf("Marshal(%#v) produced invalid JSON %q", v, sjBytes)
	}
	var sjDecoded, stdDecoded any
	if err := stdjson.Unmarshal(sjBytes, &sjDecoded); err != nil {
		t.Fatalf("stdjson.Unmarshal(sj output %q): %v", sjBytes, err)
	}
	if err := stdjson.Unmarshal(stdBytes, &stdDecoded); err != nil {
		t.Fatalf("stdjson.Unmarshal(std output %q): %v", stdBytes, err)
	}
	if !reflect.DeepEqual(sjDecoded, stdDecoded) {
		t.Fatalf("Marshal(%#v) semantic mismatch:\n sj=%s\nstd=%s", v, sjBytes, stdBytes)
	}
	// encoding/json decodes the SJ output back to the original value.
	var backStd gmRound
	if err := stdjson.Unmarshal(sjBytes, &backStd); err != nil {
		t.Fatalf("stdjson.Unmarshal(sj output %q for %#v): %v", sjBytes, v, err)
	}
	gmCheckRoundTripValue(t, "std decode of sj marshal "+string(sjBytes), backStd, v)
	// SJ Unmarshal decodes the encoding/json output back to the original value.
	var backSj gmRound
	if err := sjjson.Unmarshal(stdBytes, &backSj); err != nil {
		t.Fatalf("sjjson.Unmarshal(std output %q for %#v): %v", stdBytes, v, err)
	}
	gmCheckRoundTripValue(t, "sj decode of std marshal "+string(stdBytes), backSj, v)
	// Both Unmarshal implementations agree on the std encoding.
	var backSj2 gmRound
	if err := sjjson.Unmarshal(sjBytes, &backSj2); err != nil {
		t.Fatalf("sjjson.Unmarshal(sj output): %v", err)
	}
	gmCheckRoundTripValue(t, "sj decode of sj marshal", backSj2, v)
}

func FuzzEncodingJSONParityRandom(f *testing.F) {
	f.Add([]byte("seed"))
	f.Fuzz(rapid.MakeFuzz(func(t *rapid.T) {
		v := gmRoundGen().Draw(t, "v")
		gmCheckEncodingParity(t, v)
	}))
}

func TestEncodingJSONParityRapid(t *testing.T) {
	rapid.Check(t, func(t *rapid.T) {
		v := gmRoundGen().Draw(t, "v")
		gmCheckEncodingParity(t, v)
	})
}

// ---- chunked stream decoder with random option combinations ----

type gmDec struct {
	A int            `json:"a"`
	B string         `json:"b"`
	C bool           `json:"c"`
	S []int          `json:"s"`
	M map[string]int `json:"m"`
}

type gmChunkReader struct {
	data  []byte
	pos   int
	chunk int
}

func (r *gmChunkReader) Read(p []byte) (int, error) {
	if r.pos >= len(r.data) {
		return 0, io.EOF
	}
	max := r.chunk
	if max <= 0 {
		max = 1
	}
	if max > len(p) {
		max = len(p)
	}
	end := r.pos + max
	end = min(end, len(r.data))
	n := copy(p, r.data[r.pos:end])
	r.pos += n
	return n, nil
}

func gmDecStreamGen() *rapid.Generator[[]byte] {
	return rapid.Custom(func(t *rapid.T) []byte {
		n := rapid.IntRange(0, 3).Draw(t, "n_values")
		var sb strings.Builder
		for range n {
			switch rapid.IntRange(0, 4).Draw(t, "val_kind") {
			case 0:
				m := map[string]any{}
				for _, k := range rapid.SliceOfN(
					rapid.SampledFrom([]string{"a", "A", "b", "c", "s", "m", "extra", "z"}),
					0, 4,
				).Draw(t, "obj_keys") {
					switch rapid.IntRange(0, 5).Draw(t, "obj_val") {
					case 0:
						m[k] = rapid.IntRange(-50, 50).Draw(t, "ov_i")
					case 1:
						m[k] = gmStrGen().Draw(t, "ov_s")
					case 2:
						m[k] = rapid.Bool().Draw(t, "ov_b")
					case 3:
						m[k] = nil
					case 4:
						m[k] = rapid.SliceOfN(rapid.IntRange(-9, 9), 0, 3).Draw(t, "ov_a")
					default:
						gen := rapid.MapOfN(
							rapid.SampledFrom([]string{"x", "y"}), rapid.IntRange(-9, 9), 0, 2,
						)
						m[k] = gen.Draw(t, "ov_m")
					}
				}
				raw, err := stdjson.Marshal(m)
				if err != nil {
					t.Fatalf("marshal obj: %v", err)
				}
				sb.Write(raw)
			case 1:
				raw, err := stdjson.Marshal(
					rapid.SliceOfN(rapid.IntRange(-9, 9), 0, 4).Draw(t, "arr"),
				)
				if err != nil {
					t.Fatalf("marshal arr: %v", err)
				}
				sb.Write(raw)
			case 2:
				raw, err := stdjson.Marshal(
					rapid.IntRange(-1_000_000, 1_000_000).Draw(t, "scalar_i"),
				)
				if err != nil {
					t.Fatalf("marshal int: %v", err)
				}
				sb.Write(raw)
			case 3:
				raw, err := stdjson.Marshal(gmStrGen().Draw(t, "scalar_s"))
				if err != nil {
					t.Fatalf("marshal str: %v", err)
				}
				sb.Write(raw)
			default:
				switch rapid.IntRange(0, 2).Draw(t, "lit") {
				case 0:
					sb.WriteString("true")
				case 1:
					sb.WriteString("false")
				default:
					sb.WriteString("null")
				}
			}
			sb.WriteString(
				rapid.SampledFrom([]string{" ", "\n", "\t ", "  ", "\r\n"}).Draw(t, "sep"),
			)
		}
		if rapid.IntRange(0, 3).Draw(t, "junk") == 0 {
			sb.WriteString(
				rapid.SampledFrom([]string{"x", "trailing", "{", "]", "1x", "tru", "  ", "\n"}).
					Draw(t, "junk_s"),
			)
		}
		return []byte(sb.String())
	})
}

type gmNumToken string

func gmNormalizeNumbers(v any) any {
	switch x := v.(type) {
	case sjjson.Number:
		return gmNumToken(x)
	case map[string]any:
		out := make(map[string]any, len(x))
		for k, e := range x {
			out[k] = gmNormalizeNumbers(e)
		}
		return out
	case []any:
		out := make([]any, len(x))
		for i, e := range x {
			out[i] = gmNormalizeNumbers(e)
		}
		return out
	default:
		return v
	}
}

// gmHasAtomJunk reports whether data contains a valid number or literal token
// followed immediately by a byte that continues or delimits nothing. Examples
// are "1x", "01", "truefalse", and "123abc". On this input, the encoding/json
// Decoder decodes the leading value and keeps the rest in the buffer for the
// next Decode. decode.Decoder merges the whole run into one atom and returns
// an error. This divergence from encoding/json is known. The differential
// check tolerates it, so the target continues to find other bugs.
func gmHasAtomJunk(data []byte) bool {
	isDelim := func(c byte) bool {
		switch c {
		case ' ', '\t', '\n', '\r', ',', ']', '}', '{', '[', ':', '"':
			return true
		}
		return false
	}
	for i := 0; i < len(data); i++ {
		if data[i] == '"' {
			// Skip over string literals. A check must not mistake digits and
			// letters inside a string for atom tokens.
			i++
			for i < len(data) && data[i] != '"' {
				if data[i] == '\\' && i+1 < len(data) {
					i++
				}
				i++
			}
			continue
		}
		c := data[i]
		if i > 0 && !isDelim(data[i-1]) {
			continue
		}
		end := -1
		switch {
		case c == 't' && len(data)-i >= 4 && string(data[i:i+4]) == "true":
			end = i + 4
		case c == 'f' && len(data)-i >= 5 && string(data[i:i+5]) == "false":
			end = i + 5
		case c == 'n' && len(data)-i >= 4 && string(data[i:i+4]) == "null":
			end = i + 4
		case c == '-' || (c >= '0' && c <= '9'):
			// Scan the longest valid JSON number prefix.
			j := i
			if j < len(data) && data[j] == '-' {
				j++
			}
			if j >= len(data) || data[j] < '0' || data[j] > '9' {
				continue
			}
			if data[j] == '0' {
				j++
			} else {
				for j < len(data) && data[j] >= '0' && data[j] <= '9' {
					j++
				}
			}
			if j < len(data) && data[j] == '.' {
				k := j + 1
				for k < len(data) && data[k] >= '0' && data[k] <= '9' {
					k++
				}
				if k > j+1 {
					j = k
				}
			}
			if j < len(data) && (data[j] == 'e' || data[j] == 'E') {
				k := j + 1
				if k < len(data) && (data[k] == '+' || data[k] == '-') {
					k++
				}
				d := k
				for d < len(data) && data[d] >= '0' && data[d] <= '9' {
					d++
				}
				if d > k {
					j = d
				}
			}
			end = j
		}
		if end >= 0 && end < len(data) && !isDelim(data[end]) {
			return true
		}
	}
	return false
}

func gmCompareChunkedDecoder(t *rapid.T, data []byte, chunk int,
	typed bool, useNumber, disallow bool,
) {
	t.Helper()
	newTarget := func() any {
		if typed {
			return new(gmDec)
		}
		return new(any)
	}
	sjDec := sjjson.NewDecoder(&gmChunkReader{data: data, chunk: chunk})
	stdDec := stdjson.NewDecoder(&gmChunkReader{data: data, chunk: chunk})
	if useNumber {
		sjDec.UseNumber()
		stdDec.UseNumber()
	}
	if disallow {
		sjDec.DisallowUnknownFields()
		stdDec.DisallowUnknownFields()
	}
	for i := range 5 {
		sjVal, stdVal := newTarget(), newTarget()
		sjErr := sjDec.Decode(sjVal)
		stdErr := stdDec.Decode(stdVal)
		sjEOF := errors.Is(sjErr, io.EOF)
		stdEOF := errors.Is(stdErr, io.EOF)
		if sjEOF || stdEOF {
			if sjEOF != stdEOF {
				t.Fatalf("data=%q chunk=%d typed=%v num=%v dis=%v #%d: sj err=%v std err=%v",
					data, chunk, typed, useNumber, disallow, i, sjErr, stdErr)
			}
			return
		}
		if (sjErr == nil) != (stdErr == nil) {
			if gmHasAtomJunk(data) {
				// Known divergence: decode.Decoder reads an atom up to the next
				// delimiter. Adjacent junk therefore becomes part of the token.
				return
			}
			t.Fatalf("data=%q chunk=%d typed=%v num=%v dis=%v #%d: sj err=%v std err=%v",
				data, chunk, typed, useNumber, disallow, i, sjErr, stdErr)
		}
		if sjErr != nil {
			// The check compares error classification separately. Stop at the
			// first error on either side.
			return
		}
		sjGot := gmNormalizeNumbers(reflect.ValueOf(sjVal).Elem().Interface())
		stdGot := gmNormalizeNumbers(reflect.ValueOf(stdVal).Elem().Interface())
		if !reflect.DeepEqual(sjGot, stdGot) {
			t.Fatalf("data=%q chunk=%d typed=%v num=%v dis=%v #%d: sj=%#v std=%#v",
				data, chunk, typed, useNumber, disallow, i, sjGot, stdGot)
		}
	}
}

func FuzzJSONDecoderChunkedAdv(f *testing.F) {
	f.Add([]byte(`{"a":1} [2,3] true`))
	f.Add([]byte(`{"A":1,"z":2}`))
	f.Fuzz(rapid.MakeFuzz(func(t *rapid.T) {
		data := gmDecStreamGen().Draw(t, "data")
		chunk := rapid.IntRange(1, 19).Draw(t, "chunk")
		typed := rapid.Bool().Draw(t, "typed")
		useNumber := rapid.Bool().Draw(t, "use_number")
		disallow := typed && rapid.Bool().Draw(t, "disallow")
		gmCompareChunkedDecoder(t, data, chunk, typed, useNumber, disallow)
	}))
}
