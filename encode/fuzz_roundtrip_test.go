package encode_test

import (
	"bytes"
	stdjson "encoding/json"
	"errors"
	"io"
	"math"
	"reflect"
	"testing"
	"time"

	"pgregory.net/rapid"

	"github.com/sleepingeight/sj/encode"
	sjjson "github.com/sleepingeight/sj/json"
)

type rtInner struct {
	Name  string `json:"name"`
	Count int    `json:"count,omitempty"`
	Flag  bool   `json:"flag"`
}

type rtDoc struct {
	Str      string             `json:"str"`
	Empty    string             `json:"empty,omitempty"`
	Int      int64              `json:"int"`
	Uint     uint64             `json:"uint"`
	Float    float64            `json:"float,omitempty"`
	Bool     bool               `json:"bool"`
	Ptr      *int               `json:"ptr"`
	StrPtr   *string            `json:"str_ptr,omitempty"`
	Slice    []int              `json:"slice"`
	Map      map[string]int     `json:"map"`
	Inner    rtInner            `json:"inner"`
	InnerPtr *rtInner           `json:"inner_ptr,omitempty"`
	Skip     string             `json:"-"`
	Renamed  int                `json:"renamed_field"`
	When     time.Time          `json:"when"`
	Raw      sjjson.RawMessage  `json:"raw,omitempty"`
	Nest     [][]string         `json:"nest,omitempty"`
	Numbers  [4]float64         `json:"numbers,omitempty"`
	Big      map[string]float64 `json:"big,omitempty"`
}

func rtStringGen() *rapid.Generator[string] {
	return rapid.OneOf(
		rapid.String(),
		rapid.SampledFrom([]string{
			"", "a", "hello", "<>&", "\u2028\u2029", "é", "😀",
			"line\nbreak", "tab\tquote\"slash\\", "\x00\x01\x1f",
		}),
	)
}

func rtShortStringGen() *rapid.Generator[string] {
	return rapid.OneOf(
		rapid.String(),
		rapid.SampledFrom([]string{"", "a", "k", "<x>", `"q"`, "é"}),
	)
}

func rtIntSliceGen() *rapid.Generator[[]int] {
	// The tests exclude nil slices because the encoder writes them as [].
	return rapid.OneOf(
		rapid.Just([]int{}),
		rapid.SliceOfN(rapid.Int(), 1, 5),
	)
}

func rtStringMapGen() *rapid.Generator[map[string]int] {
	// The tests exclude nil maps because the encoder writes them as {}.
	return rapid.OneOf(
		rapid.Just(map[string]int{}),
		rapid.MapOfN(rapid.String(), rapid.Int(), 1, 5),
	)
}

func rtFloatGen() *rapid.Generator[float64] {
	return rapid.OneOf(
		rapid.Float64Range(-1e12, 1e12),
		rapid.SampledFrom([]float64{
			0, math.Copysign(0, -1), 1e300, 1e-300, math.MaxFloat64,
			math.SmallestNonzeroFloat64, -1.5, 0.1,
		}),
	)
}

func rtInnerGen() *rapid.Generator[rtInner] {
	return rapid.Custom(func(t *rapid.T) rtInner {
		return rtInner{
			Name:  rtShortStringGen().Draw(t, "inner_name"),
			Count: rapid.Int().Draw(t, "inner_count"),
			Flag:  rapid.Bool().Draw(t, "inner_flag"),
		}
	})
}

func rtRawMessageGen() *rapid.Generator[sjjson.RawMessage] {
	return rapid.Custom(func(t *rapid.T) sjjson.RawMessage {
		if rapid.Bool().Draw(t, "raw_nil") {
			return nil
		}
		v := rapid.OneOf(
			rapid.Just[any](true),
			rapid.Just[any](float64(1.5)),
			rapid.Just[any]("text"),
			rapid.Map(rapid.SliceOfN(rapid.Int(), 0, 3), func(x []int) any { return x }),
			rapid.Map(rapid.MapOfN(rtShortStringGen(), rapid.Int(), 0, 3),
				func(x map[string]int) any { return x }),
		).Draw(t, "raw_value")
		raw, err := stdjson.Marshal(v)
		if err != nil {
			t.Fatalf("stdjson.Marshal raw: %v", err)
		}
		return raw
	})
}

func rtTimeGen() *rapid.Generator[time.Time] {
	return rapid.Custom(func(t *rapid.T) time.Time {
		sec := rapid.Int64Range(-1_000_000_000, 1_000_000_000).Draw(t, "sec")
		nsec := rapid.Int64Range(0, 999_999_999).Draw(t, "nsec")
		return time.Unix(sec, nsec).UTC()
	})
}

func rtDocGen() *rapid.Generator[rtDoc] {
	return rapid.Custom(func(t *rapid.T) rtDoc {
		var nest [][]string
		if rapid.Bool().Draw(t, "has_nest") {
			nest = rapid.SliceOfN(
				rapid.SliceOfN(rtShortStringGen(), 1, 2), 1, 2,
			).Draw(t, "nest")
		}
		var big map[string]float64
		if rapid.Bool().Draw(t, "has_big") {
			big = rapid.MapOfN(rtShortStringGen(), rtFloatGen(), 1, 3).
				Draw(t, "big")
		}
		nums := [4]float64{
			rtFloatGen().Draw(t, "num0"),
			rtFloatGen().Draw(t, "num1"),
			rtFloatGen().Draw(t, "num2"),
			rtFloatGen().Draw(t, "num3"),
		}
		doc := rtDoc{
			Str:      rtStringGen().Draw(t, "str"),
			Empty:    rapid.SampledFrom([]string{"", "x"}).Draw(t, "empty"),
			Int:      rapid.Int64().Draw(t, "int"),
			Uint:     rapid.Uint64().Draw(t, "uint"),
			Float:    rtFloatGen().Draw(t, "float"),
			Bool:     rapid.Bool().Draw(t, "bool"),
			Ptr:      rapid.Ptr(rapid.Int(), true).Draw(t, "ptr"),
			StrPtr:   rapid.Ptr(rtShortStringGen(), true).Draw(t, "str_ptr"),
			Slice:    rtIntSliceGen().Draw(t, "slice"),
			Map:      rtStringMapGen().Draw(t, "map"),
			Inner:    rtInnerGen().Draw(t, "inner"),
			InnerPtr: rapid.Ptr(rtInnerGen(), true).Draw(t, "inner_ptr"),
			Renamed:  rapid.Int().Draw(t, "renamed"),
			When:     rtTimeGen().Draw(t, "when"),
			Raw:      rtRawMessageGen().Draw(t, "raw"),
			Nest:     nest,
			Numbers:  nums,
			Big:      big,
		}
		return doc
	})
}

func rtContainsMap(v any) bool {
	if v == nil {
		return false
	}
	rv := reflect.ValueOf(v)
	switch rv.Kind() {
	case reflect.Map:
		return true
	case reflect.Pointer, reflect.Interface:
		if rv.IsNil() {
			return false
		}
		return rtContainsMap(rv.Elem().Interface())
	case reflect.Slice, reflect.Array:
		for i := range rv.Len() {
			if rtContainsMap(rv.Index(i).Interface()) {
				return true
			}
		}
	case reflect.Struct:
		for i := range rv.NumField() {
			if rv.Type().Field(i).IsExported() &&
				rtContainsMap(rv.Field(i).Interface()) {
				return true
			}
		}
	}
	return false
}

// rtJSONEqual compares two encodings semantically. Map keys follow Go
// iteration order. Thus two Marshal calls for a value that contains a map
// can emit the same entries in a different order.
func rtJSONEqual(t *rapid.T, got, want []byte, v any) {
	t.Helper()
	if bytes.Equal(got, want) {
		return
	}
	if !rtContainsMap(v) {
		t.Fatalf("encoding mismatch for %#v: got %q, want %q", v, got, want)
	}
	var g, w any
	if err := stdjson.Unmarshal(got, &g); err != nil {
		t.Fatalf("decode got %q: %v", got, err)
	}
	if err := stdjson.Unmarshal(want, &w); err != nil {
		t.Fatalf("decode want %q: %v", want, err)
	}
	if !reflect.DeepEqual(g, w) {
		t.Fatalf("encoding mismatch for %#v: got %#v, want %#v", v, g, w)
	}
}

func rtCheckMarshalRoundTrip[T any](t *rapid.T, v T) {
	t.Helper()
	got, err := sjjson.Marshal(v)
	if err != nil {
		t.Fatalf("sj/json.Marshal(%#v): %v", v, err)
	}
	want, err := encode.Marshal(v)
	if err != nil {
		t.Fatalf("encode.Marshal(%#v): %v", v, err)
	}
	rtJSONEqual(t, got, want, v)
	if !stdjson.Valid(got) {
		t.Fatalf("Marshal(%#v) produced invalid JSON %q", v, got)
	}
	var back T
	if err := stdjson.Unmarshal(got, &back); err != nil {
		t.Fatalf("stdjson.Unmarshal(%q): %v", got, err)
	}
	if !reflect.DeepEqual(v, back) {
		t.Fatalf("round trip mismatch for %#v: got %#v (raw %q)", v, back, got)
	}
	var backWant T
	if err := stdjson.Unmarshal(want, &backWant); err != nil {
		t.Fatalf("stdjson.Unmarshal(want %q): %v", want, err)
	}
	if !reflect.DeepEqual(v, backWant) {
		t.Fatalf("encode round trip mismatch for %#v: got %#v (raw %q)",
			v, backWant, want)
	}
}

func TestEncodeMarshalRoundTripDoc(t *testing.T) {
	rapid.Check(t, func(t *rapid.T) {
		doc := rtDocGen().Draw(t, "doc")
		rtCheckMarshalRoundTrip(t, doc)
	})
}

func TestEncodeMarshalRoundTripTypedValues(t *testing.T) {
	rapid.Check(t, func(t *rapid.T) {
		switch rapid.IntRange(0, 8).Draw(t, "kind") {
		case 0:
			rtCheckMarshalRoundTrip(t, rtStringGen().Draw(t, "string"))
		case 1:
			rtCheckMarshalRoundTrip(t, rapid.Int64().Draw(t, "int64"))
		case 2:
			rtCheckMarshalRoundTrip(t, rapid.Uint64().Draw(t, "uint64"))
		case 3:
			rtCheckMarshalRoundTrip(t, rtFloatGen().Draw(t, "float64"))
		case 4:
			rtCheckMarshalRoundTrip(t, rapid.Bool().Draw(t, "bool"))
		case 5:
			rtCheckMarshalRoundTrip(t, rapid.SliceOfN(
				rapid.Int64(), 0, 5,
			).Draw(t, "slice"))
		case 6:
			rtCheckMarshalRoundTrip(t, rapid.MapOfN(
				rtShortStringGen(), rapid.Int64(), 0, 5,
			).Draw(t, "map"))
		case 7:
			rtCheckMarshalRoundTrip(t, rapid.Ptr(rapid.Int(), true).Draw(t, "ptr"))
		case 8:
			raw := rtRawMessageGen().Draw(t, "raw")
			if raw == nil {
				raw = sjjson.RawMessage("null")
			}
			rtCheckMarshalRoundTrip(t, raw)
		}
	})
}

func TestEncodeNilContainersAndSpecialFloats(t *testing.T) {
	// Nil slices and maps encode as null.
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
		built, err := encode.Marshal(tc.v)
		if err != nil || !bytes.Equal(got, built) {
			t.Fatalf("%s: encode.Marshal = %q, %v; want %q", tc.name, built, err, got)
		}
	}
	// Non-finite floats fail with encoding/json's UnsupportedValueError.
	for _, v := range []any{math.NaN(), math.Inf(1), math.Inf(-1)} {
		got, err := sjjson.Marshal(v)
		var uv *sjjson.UnsupportedValueError
		if !errors.As(err, &uv) || len(got) != 0 {
			t.Fatalf("Marshal(%v) = %q, %T %v; want UnsupportedValueError", v, got, err, err)
		}
		if _, err := encode.Marshal(v); err == nil {
			t.Fatalf("encode.Marshal(%v) = nil error, want error", v)
		}
	}

	negZero := math.Copysign(0, -1)
	raw, err := sjjson.Marshal([]float64{negZero, 1})
	if err != nil {
		t.Fatalf("Marshal negative zero: %v", err)
	}
	if string(raw) != "[-0,1]" {
		t.Fatalf("Marshal negative zero slice = %q, want [-0,1]", raw)
	}
	var back []float64
	if err := stdjson.Unmarshal(raw, &back); err != nil {
		t.Fatalf("stdjson.Unmarshal negative zero: %v", err)
	}
	if len(back) != 2 || !math.Signbit(back[0]) || back[0] != 0 {
		t.Fatalf("negative zero lost in round trip: %#v", back)
	}
}

func FuzzEncodeMarshalDifferential(f *testing.F) {
	f.Add([]byte("{}"))
	f.Add([]byte(`{"a":[1,2,3]}`))
	f.Fuzz(rapid.MakeFuzz(func(t *rapid.T) {
		switch rapid.IntRange(0, 3).Draw(t, "kind") {
		case 0:
			rtCheckMarshalRoundTrip(t, rtDocGen().Draw(t, "doc"))
		case 1:
			rtCheckMarshalRoundTrip(t, rapid.MapOfN(
				rtShortStringGen(), rapid.Int(), 1, 5,
			).Draw(t, "map"))
		case 2:
			rtCheckMarshalRoundTrip(t, rapid.SliceOfN(
				rtFloatGen(), 1, 6,
			).Draw(t, "slice"))
		case 3:
			rtCheckMarshalRoundTrip(t, rtStringGen().Draw(t, "string"))
		}
	}))
}

type rtShortWriter struct {
	buf bytes.Buffer
	max int
	err error
}

func (w *rtShortWriter) Write(p []byte) (int, error) {
	if w.err != nil {
		return 0, w.err
	}
	n := len(p)
	if w.max > 0 && n > w.max {
		n = w.max
	}
	if n > 0 {
		_, _ = w.buf.Write(p[:n])
	}
	return n, nil
}

type rtFailWriter struct {
	written   int
	failAfter int
	err       error
	buf       bytes.Buffer
}

func (w *rtFailWriter) Write(p []byte) (int, error) {
	if w.written >= w.failAfter {
		return 0, w.err
	}
	allowed := w.failAfter - w.written
	if allowed >= len(p) {
		_, _ = w.buf.Write(p)
		w.written += len(p)
		return len(p), nil
	}
	_, _ = w.buf.Write(p[:allowed])
	w.written += allowed
	return allowed, w.err
}

func rtEncodeBytes(t *rapid.T, maxChunk int, v any) []byte {
	t.Helper()
	sw := &rtShortWriter{max: maxChunk}
	enc := sjjson.NewEncoder(sw)
	if err := enc.Encode(v); err != nil {
		t.Fatalf("Encode(%#v): %v", v, err)
	}
	return sw.buf.Bytes()
}

func rtTrimOneNewline(b []byte) []byte {
	if len(b) > 0 && b[len(b)-1] == '\n' {
		return b[:len(b)-1]
	}
	return b
}

func TestEncodeStreamEncoderShortWrites(t *testing.T) {
	rapid.Check(t, func(t *rapid.T) {
		doc := rtDocGen().Draw(t, "doc")
		want, err := sjjson.Marshal(doc)
		if err != nil {
			t.Fatalf("Marshal: %v", err)
		}
		chunk := rapid.IntRange(1, 17).Draw(t, "chunk")
		got := rtTrimOneNewline(rtEncodeBytes(t, chunk, doc))
		rtJSONEqual(t, got, want, doc)
	})
}

func TestEncodeStreamEncoderErrors(t *testing.T) {
	value := map[string]any{"a": "hello", "b": []int{1, 2, 3}}
	want, err := sjjson.Marshal(value)
	if err != nil {
		t.Fatalf("Marshal: %v", err)
	}
	sentinel := errors.New("writer failed")
	for _, failAfter := range []int{0, 1, len(want) / 2, len(want) - 1} {
		fw := &rtFailWriter{failAfter: failAfter, err: sentinel}
		enc := sjjson.NewEncoder(fw)
		err := enc.Encode(value)
		if err == nil {
			t.Fatalf("failAfter=%d: Encode returned nil error", failAfter)
		}
		if !errors.Is(err, sentinel) {
			t.Fatalf("failAfter=%d: err=%v, want %v", failAfter, err, sentinel)
		}
	}

	// A writer that always returns (0, nil) must surface ErrShortWrite.
	zero := &rtZeroWriter{}
	err = sjjson.NewEncoder(zero).Encode(value)
	if !errors.Is(err, io.ErrShortWrite) {
		t.Fatalf("zero writer: err=%v, want io.ErrShortWrite", err)
	}
}

type rtZeroWriter struct{}

func (*rtZeroWriter) Write([]byte) (int, error) { return 0, nil }

func FuzzStreamEncoderChunked(f *testing.F) {
	f.Add([]byte("{}"))
	f.Add([]byte(`{"key":"value","n":2}`))
	f.Fuzz(rapid.MakeFuzz(func(t *rapid.T) {
		chunk := rapid.IntRange(1, 17).Draw(t, "chunk")
		switch rapid.IntRange(0, 2).Draw(t, "kind") {
		case 0:
			doc := rtDocGen().Draw(t, "doc")
			want, err := sjjson.Marshal(doc)
			if err != nil {
				t.Fatalf("Marshal: %v", err)
			}
			got := rtTrimOneNewline(rtEncodeBytes(t, chunk, doc))
			rtJSONEqual(t, got, want, doc)
		case 1:
			s := rtStringGen().Draw(t, "string")
			want, err := sjjson.Marshal(s)
			if err != nil {
				t.Fatalf("Marshal: %v", err)
			}
			got := rtTrimOneNewline(rtEncodeBytes(t, chunk, s))
			rtJSONEqual(t, got, want, s)
		case 2:
			m := rapid.MapOfN(rtShortStringGen(), rapid.Int64(), 1, 5).
				Draw(t, "map")
			want, err := sjjson.Marshal(m)
			if err != nil {
				t.Fatalf("Marshal: %v", err)
			}
			got := rtTrimOneNewline(rtEncodeBytes(t, chunk, m))
			rtJSONEqual(t, got, want, m)
		}
	}))
}
