package json

import (
	stdjson "encoding/json"
	"errors"
	"io"
	"reflect"
	"strconv"
	"strings"
	"testing"

	"github.com/sleepingeight/sj"
)

// errorSummary returns a comparable description of an Unmarshal error.
func errorSummary(err error) string {
	if err == nil {
		return "nil"
	}
	if se, ok := errors.AsType[*SyntaxError](err); ok {
		return "syntax " + se.Error() + " @" + itoa(se.Offset)
	}
	if te, ok := errors.AsType[*UnmarshalTypeError](err); ok {
		return "type " + te.Error() + " value=" + te.Value +
			" type=" + typeName(te.Type) + " off=" + itoa(te.Offset) +
			" struct=" + te.Struct + " field=" + te.Field
	}
	if sse, ok := errors.AsType[*stdjson.SyntaxError](err); ok {
		return "syntax " + sse.Error() + " @" + itoa(sse.Offset)
	}
	if ste, ok := errors.AsType[*stdjson.UnmarshalTypeError](err); ok {
		return "type " + ste.Error() + " value=" + ste.Value +
			" type=" + typeName(ste.Type) + " off=" + itoa(ste.Offset) +
			" struct=" + ste.Struct + " field=" + ste.Field
	}
	if inv, ok := errors.AsType[*stdjson.InvalidUnmarshalError](err); ok {
		return "invalid " + inv.Error()
	}
	if errors.Is(err, io.ErrUnexpectedEOF) {
		return "unexpectedEOF"
	}
	return reflect.TypeOf(err).String() + ": " + err.Error()
}

func typeName(t reflect.Type) string {
	if t == nil {
		return "<nil>"
	}
	return t.String()
}

func itoa(n int64) string { return strconv.FormatInt(n, 10) }

type errInner struct {
	S string `json:"s"`
}

type errNested struct {
	I int `json:"i"`
}

type errOuter struct {
	Inner errInner   `json:"inner"`
	A     errNested  `json:"a"`
	P     *errNested `json:"p"`
}

type errHolder struct {
	User struct {
		Name int `json:"name"`
	} `json:"user"`
}

type errSI struct {
	I int `json:"i"`
}

type errSU8 struct {
	U8 uint8 `json:"u8"`
}

type errSF struct {
	F float64 `json:"f"`
}

type errBy struct {
	B []byte `json:"b"`
}

type errNamedStruct struct {
	N int `json:"n"`
}

type errNamedSlice []int

type errNamedMap map[string]int

func TestErrorClassificationDifferential(t *testing.T) {
	cases := []struct {
		in string
		mk func() any
	}{
		{`{"inner":{"s":1}}`, func() any { return &errOuter{} }},
		{`{"inner":{"s":[1]}}`, func() any { return &errOuter{} }},
		{`{"a":{"i":"x"}}`, func() any { return &errOuter{} }},
		{`{"p":{"i":"x"}}`, func() any { return &errOuter{} }},
		{`{"p":1}`, func() any { return &errOuter{} }},
		{`{"user":{"name":"x"}}`, func() any { return &errHolder{} }},
		{`{"i":"x"}`, func() any { return &errSI{} }},
		{`{"i":true}`, func() any { return &errSI{} }},
		{`{"i":{}}`, func() any { return &errSI{} }},
		{`{"i":[]}`, func() any { return &errSI{} }},
		{`[1,"x"]`, func() any { return new([]int) }},
		{`[1,2.5]`, func() any { return new([]int) }},
		{`[1,true]`, func() any { return new([]int) }},
		{`[{"i":1},{"i":"x"}]`, func() any { return new([]errNested) }},
		{`{"a":{"i":true}}`, func() any { return new(map[string]errNested) }},
		{`{"n":"x"}`, func() any { return &errNamedStruct{} }},
		{`"x"`, func() any { return new(errNamedSlice) }},
		{`{"a":"x"}`, func() any { return new(errNamedMap) }},
		{`{"b":"!!!"}`, func() any { return &errBy{} }},
		{`{"b":[256]}`, func() any { return &errBy{} }},
		{`{"b":[1.5]}`, func() any { return &errBy{} }},
		{`"x"`, func() any { return new(int) }},
		{`1`, func() any { return new(struct{ A int }) }},
		{`[]`, func() any { return new(int) }},
		{`{}`, func() any { return new([]int) }},
		{`true`, func() any { return new(map[string]int) }},
		{`256`, func() any { return new(uint8) }},
		{`256`, func() any { return new(int8) }},
		{`1e999`, func() any { return new(float64) }},
		{`1e999`, func() any { return new(float32) }},
		{`1e39`, func() any { return new(float32) }},
		{`{"i":256}`, func() any { return &struct{ I uint8 }{} }},
		{`{"i":-1}`, func() any { return &struct{ I uint }{} }},
		{`{"i":9223372036854775808}`, func() any { return &struct{ I int64 }{} }},
		{`{"i":18446744073709551616}`, func() any { return &struct{ I uint64 }{} }},
		{`{"u8":256}`, func() any { return &errSU8{} }},
		{`{"f":1e999}`, func() any { return &errSF{} }},
		{`{"i":1.}`, func() any { return &struct{ I int }{} }},
		{`{"i":1e}`, func() any { return &struct{ I int }{} }},
		{`{"i":1e+}`, func() any { return &struct{ I float64 }{} }},
		{`{"i":-}`, func() any { return &struct{ I int }{} }},
		{`{"i":01}`, func() any { return &struct{ I int }{} }},
		{`{"i":1.2.3}`, func() any { return &struct{ I float64 }{} }},
		{`[01]`, func() any { return new([]int) }},
		{`[1,01]`, func() any { return new([]float64) }},
		{`{"unknown":01}`, func() any { return &struct{ I int }{} }},
		{`01`, func() any { return new(float64) }},
		{`-`, func() any { return new(float64) }},
		{`1.`, func() any { return new(float64) }},
		{`1e`, func() any { return new(float64) }},
		{`1e+`, func() any { return new(float64) }},
		{`{"i":true}`, func() any { return &struct{ I int }{} }},
		{`{"i":"x"}`, func() any { return &struct{ I int }{} }},
		{`{"i":{}}`, func() any { return &struct{ I int }{} }},
		{`{"i":[]}`, func() any { return &struct{ I int }{} }},
		{`{"i":1.0}`, func() any { return &struct{ I int }{} }},
		{`{"i":1e2}`, func() any { return &struct{ I int }{} }},
		{`{"s":true}`, func() any { return &struct{ S string }{} }},
		{`{"b":"x"}`, func() any { return &struct{ B bool }{} }},
		{`{"f":"x"}`, func() any { return &struct{ F float64 }{} }},
	}
	for _, tc := range cases {
		sv := tc.mk()
		serr := stdjson.Unmarshal([]byte(tc.in), sv)
		gv := tc.mk()
		gerr := Unmarshal([]byte(tc.in), gv)
		sd, gd := errorSummary(serr), errorSummary(gerr)
		if sd != gd {
			t.Errorf("Unmarshal(%q, %T):\n got %s\nwant %s",
				tc.in, tc.mk(), gd, sd)
		}
		if gerr != nil {
			if _, ok := errors.AsType[*sj.Error](gerr); !ok {
				// Base64 failures report the corrupt input through
				// UnmarshalTypeError.Err, not an engine error.
				te, isTE := errors.AsType[*UnmarshalTypeError](gerr)
				if !isTE || te.Err == nil {
					t.Errorf("Unmarshal(%q): error %T does not wrap *sj.Error",
						tc.in, gerr)
				}
			}
		}
	}
}

func TestDecoderTruncatedErrorDifferential(t *testing.T) {
	inputs := []string{
		"", " ", "\n\t ",
		"{", "{ ", `{"a"`, `{"a":`, `{"a":1`, `{"a":1,`, `{"a":1, `,
		`{"a":1,"b"`, `{"a":1,"b":`, `{"a":1,"b":"x`,
		"[", "[ ", `[1`, `[1,`, `[1, `, `[1,2`,
		`"abc`, `"`, `"a\`, `"a\"`, `"a\u00`,
		`t`, `tr`, `tru`, `f`, `fa`, `fals`, `n`, `nu`, `nul`,
		`-`, `1.`, `1e`, `1e+`,
	}
	targets := []func() any{
		func() any { return new(any) },
		func() any { return new(errSI) },
		func() any { return new([]int) },
		func() any { return new(map[string]int) },
		func() any { return new(int) },
		func() any { return new(string) },
	}
	for _, in := range inputs {
		for _, mk := range targets {
			serr := stdjson.NewDecoder(strings.NewReader(in)).Decode(mk())
			gerr := NewDecoder(strings.NewReader(in)).Decode(mk())
			if sd, gd := errorSummary(serr), errorSummary(gerr); sd != gd {
				t.Errorf("Decoder(%q):\n got %s\nwant %s", in, gd, sd)
			}
		}
	}
	// Truncated input reports io.ErrUnexpectedEOF, clean end reports io.EOF.
	for _, in := range []string{"", " ", "\n\t "} {
		err := NewDecoder(strings.NewReader(in)).Decode(new(any))
		if !errors.Is(err, io.EOF) {
			t.Errorf("Decoder(%q) = %v, want io.EOF", in, err)
		}
	}
	for _, in := range []string{"{", `{"a"`, `{"a":`, `"abc`, "[1,"} {
		err := NewDecoder(strings.NewReader(in)).Decode(new(any))
		if !errors.Is(err, io.ErrUnexpectedEOF) {
			t.Errorf("Decoder(%q) = %T %v, want io.ErrUnexpectedEOF", in, err, err)
		}
	}
	// Garbage after a value keeps a syntax error at the stream offset.
	for _, in := range []string{`{}x`, `{} x`, `[1]x`, `1 x`, `true x`} {
		sdec := stdjson.NewDecoder(strings.NewReader(in))
		gdec := NewDecoder(strings.NewReader(in))
		var sv, gv any
		if err := sdec.Decode(&sv); err != nil {
			t.Fatal(err)
		}
		if err := gdec.Decode(&gv); err != nil {
			t.Fatal(err)
		}
		serr := sdec.Decode(&sv)
		gerr := gdec.Decode(&gv)
		if sd, gd := errorSummary(serr), errorSummary(gerr); sd != gd {
			t.Errorf("second Decode(%q):\n got %s\nwant %s", in, gd, sd)
		}
		if _, ok := errors.AsType[*SyntaxError](gerr); !ok {
			t.Errorf("second Decode(%q) = %T, want SyntaxError", in, gerr)
		}
	}
}

func TestErrorTypeIdentityMatchesStdlib(t *testing.T) {
	// An encoding/json error is directly visible as this package's type.
	stdErr := stdjson.Unmarshal([]byte(`{"i":"x"}`), &errSI{})
	if _, ok := errors.AsType[*UnmarshalTypeError](stdErr); !ok {
		t.Fatalf("errors.AsType[*sjjson.UnmarshalTypeError](std %T) = false", stdErr)
	}
	stdSyn := stdjson.Unmarshal([]byte(`{`), new(any))
	if _, ok := errors.AsType[*SyntaxError](stdSyn); !ok {
		t.Fatalf("errors.AsType[*sjjson.SyntaxError](std %T) = false", stdSyn)
	}

	// An error from this package is visible as the encoding/json type and
	// keeps the engine error reachable.
	sjErr := Unmarshal([]byte(`{"i":"x"}`), &errSI{})
	if _, ok := errors.AsType[*stdjson.UnmarshalTypeError](sjErr); !ok {
		t.Fatalf("errors.AsType[*stdjson.UnmarshalTypeError](sj %T) = false", sjErr)
	}
	if _, ok := errors.AsType[*sj.Error](sjErr); !ok {
		t.Fatalf("sj error %T does not expose *sj.Error", sjErr)
	}
	if errors.Unwrap(sjErr) == nil {
		t.Fatalf("sj error %T has no unwrap target", sjErr)
	}
	synErr := Unmarshal([]byte(`{`), new(any))
	if _, ok := errors.AsType[*stdjson.SyntaxError](synErr); !ok {
		t.Fatalf("errors.AsType[*stdjson.SyntaxError](sj %T) = false", synErr)
	}
	if _, ok := errors.AsType[*sj.Error](synErr); !ok {
		t.Fatalf("sj syntax error %T does not expose *sj.Error", synErr)
	}

	// Errors from the streaming decoder share the same identity.
	decErr := NewDecoder(strings.NewReader(`[1,]`)).Decode(new([]int))
	var decSyn *stdjson.SyntaxError
	if decErr == nil || !errors.As(decErr, &decSyn) {
		t.Fatalf("Decode([1,]) = %T %v, want SyntaxError", decErr, decErr)
	}
	if decSyn.Error() == "" {
		t.Fatalf("Decode([1,]) SyntaxError has empty message: %+v", decSyn)
	}
}
