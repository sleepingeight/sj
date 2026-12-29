package encode

import (
	"encoding"
	"encoding/json"
	"errors"
	"math"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/sleepingeight/sj/decode"
)

type jsonCompatMarshaler struct {
	Raw string
}

func (m jsonCompatMarshaler) MarshalJSON() ([]byte, error) { return []byte(m.Raw), nil }

type jsonCompatPtrMarshaler struct {
	Tag string
}

func (m *jsonCompatPtrMarshaler) MarshalJSON() ([]byte, error) {
	return []byte(`"` + m.Tag + `"`), nil
}

type jsonCompatFailMarshaler struct{}

func (jsonCompatFailMarshaler) MarshalJSON() ([]byte, error) {
	return nil, errors.New("marshal boom")
}

type jsonCompatMarshalInt int

func (m jsonCompatMarshalInt) MarshalJSON() ([]byte, error) {
	return []byte(`"m` + string(rune('0'+int(m))) + `"`), nil
}

type jsonCompatTextKey int

func (k jsonCompatTextKey) MarshalText() ([]byte, error) {
	return []byte("t" + string(rune('0'+int(k)))), nil
}

type jsonCompatBadTextKey int

func (jsonCompatBadTextKey) MarshalText() ([]byte, error) {
	return nil, errors.New("text boom")
}

type jsonCompatMyInt int

var _ encoding.TextMarshaler = jsonCompatTextKey(0)
var _ json.Marshaler = jsonCompatMarshaler{}

func TestMarshalJSONCompatStringTag(t *testing.T) {
	type quoted struct {
		Q   int                  `json:"q,string"`
		P   *int                 `json:"p,string"`
		PP  **int                `json:"pp,string"` //nolint:staticcheck
		MI  jsonCompatMyInt      `json:"mi,string"`
		MP  *jsonCompatMyInt     `json:"mp,string"`
		S   string               `json:"s,string"`
		B   bool                 `json:"b,string"`
		F   float64              `json:"f,string"`
		F32 float32              `json:"f32,string"`
		NP  *int                 `json:"np,string"`
		C   jsonCompatMarshaler  `json:"c,string"` //nolint:staticcheck
		MI2 jsonCompatMarshalInt `json:"mi2,string"`
		U   uint16               `json:"u,string"`
	}
	n := 5
	nn := &n
	mi := jsonCompatMyInt(3)
	mp := &mi
	v := quoted{
		Q: 7, P: &n, PP: &nn, MI: mi, MP: mp,
		S: "x\"\n", B: true, F: 1.5, F32: 2.5,
		C: jsonCompatMarshaler{Raw: `{"raw":1}`}, MI2: 4, U: 9,
	}
	want := `{"q":"7","p":"5","pp":5,"mi":"3","mp":"3",` +
		`"s":"\"x\\\"\\n\"","b":"true","f":"1.5","f32":"2.5",` +
		`"np":null,"c":{"raw":1},"mi2":"m4","u":"9"}`
	if got := marshalString(t, v); got != want {
		t.Fatalf("quoted struct = %s, want %s", got, want)
	}

	// Non-finite floats report an error, quoted or not.
	type nonFinite struct {
		NaN float64 `json:"nan,string"`
		Inf float64 `json:"inf,string"`
	}
	for _, nf := range []nonFinite{{NaN: math.NaN()}, {Inf: math.Inf(1)}} {
		if got, err := Marshal(nf); err == nil || len(got) != 0 {
			t.Fatalf("Marshal(non-finite quoted) = %q, %v, want error", got, err)
		}
	}

	// The `,string` option applies only to scalar fields. This matches
	// encoding/json.
	type nonScalar struct {
		A []int           `json:"a,string"` //nolint:staticcheck
		M map[string]int  `json:"m,string"` //nolint:staticcheck
		T struct{ X int } `json:"t,string"` //nolint:staticcheck
	}
	ns := nonScalar{A: []int{1}, M: map[string]int{"k": 2}, T: struct{ X int }{3}}
	if got := marshalString(t, ns); got != `{"a":[1],"m":{"k":2},"t":{"X":3}}` {
		t.Fatalf("non-scalar quoted = %s", got)
	}

	type holder struct {
		V quoted `json:"v"`
	}
	if got := marshalString(t, holder{V: v}); got != `{"v":`+want+`}` {
		t.Fatalf("nested quoted struct = %s", got)
	}
}

func TestMarshalJSONCompatOmitEmpty(t *testing.T) {
	type all struct {
		B    bool           `json:"b,omitempty"`
		I    int            `json:"i,omitempty"`
		I8   int8           `json:"i8,omitempty"`
		U    uint64         `json:"u,omitempty"`
		F    float64        `json:"f,omitempty"`
		F32  float32        `json:"f32,omitempty"`
		S    string         `json:"s,omitempty"`
		Sl   []int          `json:"sl,omitempty"`
		M    map[string]int `json:"m,omitempty"`
		P    *int           `json:"p,omitempty"`
		Any  any            `json:"any,omitempty"`
		A0   [0]int         `json:"a0,omitempty"`
		A2   [2]int         `json:"a2,omitempty"`
		St   time.Time      `json:"st,omitempty"` //nolint:modernize
		Ren  int            `json:",omitempty"`
		Name string         `json:"name,omitempty"`
	}
	zero := all{A0: [0]int{}, St: time.Time{}}
	if got := marshalString(t, zero); got != `{"a2":[0,0],"st":"0001-01-01T00:00:00Z"}` {
		t.Fatalf("all zero = %s", got)
	}
	negZero := all{F: math.Copysign(0, -1), I: 1}
	if got := marshalString(t, negZero); got != `{"i":1,"a2":[0,0],"st":"0001-01-01T00:00:00Z"}` {
		t.Fatalf("negative zero = %s", got)
	}
	empty := all{Sl: []int{}, M: map[string]int{}, S: ""}
	if got := marshalString(t, empty); got != `{"a2":[0,0],"st":"0001-01-01T00:00:00Z"}` {
		t.Fatalf("empty containers = %s", got)
	}
	p := 0
	full := all{
		B: true, I: -1, I8: 2, U: 3, F: 1.5, F32: 2.5, S: "s",
		Sl: []int{1}, M: map[string]int{"k": 2}, P: &p, Any: 0,
		A0: [0]int{}, A2: [2]int{1, 2}, St: time.Unix(0, 0).UTC(),
		Ren: 4, Name: "n",
	}
	wantFull := `{"b":true,"i":-1,"i8":2,"u":3,"f":1.5,"f32":2.5,` +
		`"s":"s","sl":[1],"m":{"k":2},"p":0,"any":0,"a2":[1,2],` +
		`"st":"1970-01-01T00:00:00Z","Ren":4,"name":"n"}`
	if got := marshalString(t, full); got != wantFull {
		t.Fatalf("full = %s, want %s", got, wantFull)
	}
}

func TestMarshalJSONCompatMapKeys(t *testing.T) {
	t.Run("int kinds", func(t *testing.T) {
		got := marshalString(t, map[int]int{-1: 2, 3: 4})
		if got != `{"-1":2,"3":4}` && got != `{"3":4,"-1":2}` {
			t.Fatalf("map[int]int = %s", got)
		}
		if got := marshalString(t, map[int8]string{7: "a"}); got != `{"7":"a"}` {
			t.Fatalf("map[int8] = %s", got)
		}
		if got := marshalString(t, map[uint64][]uint64{1: {2, 3}}); got != `{"1":[2,3]}` {
			t.Fatalf("map[uint64] = %s", got)
		}
		if got := marshalString(t, map[uintptr]int{9: 1}); got != `{"9":1}` {
			t.Fatalf("map[uintptr] = %s", got)
		}
	})

	t.Run("string kinds", func(t *testing.T) {
		type namedKey string
		if got := marshalString(t, map[namedKey]int{"a": 1}); got != `{"a":1}` {
			t.Fatalf("named string key = %s", got)
		}
		var nilMap map[string]int
		if got := marshalString(t, nilMap); got != `null` {
			t.Fatalf("nil map = %s", got)
		}
	})

	t.Run("text marshaler", func(t *testing.T) {
		single := map[jsonCompatTextKey]int{1: 10}
		if got := marshalString(t, single); got != `{"t1":10}` {
			t.Fatalf("text key map = %s", got)
		}
		pair := map[jsonCompatTextKey]int{1: 10, 2: 20}
		got := marshalString(t, pair)
		if got != `{"t1":10,"t2":20}` && got != `{"t2":20,"t1":10}` {
			t.Fatalf("text key map pair = %s", got)
		}
		type holder struct {
			M map[jsonCompatTextKey]int `json:"m"`
		}
		hg := marshalString(t, holder{M: single})
		if hg != `{"m":{"t1":10}}` {
			t.Fatalf("text key field = %s", hg)
		}
	})

	t.Run("errors", func(t *testing.T) {
		if _, err := Marshal(map[bool]int{true: 1}); !isMarshalTypeError(err) {
			t.Errorf("map[bool] error = %v", err)
		}
		if _, err := Marshal(map[float64]int{1: 1}); !isMarshalTypeError(err) {
			t.Errorf("map[float64] error = %v", err)
		}
		_, err := Marshal(map[jsonCompatBadTextKey]int{1: 1})
		if err == nil || !strings.Contains(err.Error(), "text boom") {
			t.Errorf("bad text key error = %v, want text boom", err)
		}
	})
}

func TestMarshalJSONCompatHooksAndAny(t *testing.T) {
	when := time.Date(2020, 1, 2, 3, 4, 5, 0, time.UTC)
	type hooks struct {
		T   time.Time               `json:"t"`
		R   jsonCompatMarshaler     `json:"r"`
		P   jsonCompatPtrMarshaler  `json:"p"`
		PR  *jsonCompatPtrMarshaler `json:"pr"`
		Nil *jsonCompatPtrMarshaler `json:"nil"`
		Raw jsonCompatMarshaler     `json:"raw"`
	}
	h := hooks{
		T: when, R: jsonCompatMarshaler{Raw: `[1,2]`},
		P: jsonCompatPtrMarshaler{Tag: "pv"}, PR: &jsonCompatPtrMarshaler{Tag: "ptr"},
		Raw: jsonCompatMarshaler{Raw: `{"k":null}`},
	}
	// A value struct is not addressable, so pointer-receiver MarshalJSON methods
	// run only through a pointer, as in encoding/json.
	want := `{"t":"2020-01-02T03:04:05Z","r":[1,2],"p":{"Tag":"pv"},` +
		`"pr":"ptr","nil":null,"raw":{"k":null}}`
	if got := marshalString(t, h); got != want {
		t.Fatalf("hooks = %s, want %s", got, want)
	}
	wantPtr := `{"t":"2020-01-02T03:04:05Z","r":[1,2],"p":"pv",` +
		`"pr":"ptr","nil":null,"raw":{"k":null}}`
	if got := marshalString(t, &h); got != wantPtr {
		t.Fatalf("pointer hooks = %s, want %s", got, wantPtr)
	}
	type textField struct {
		K jsonCompatTextKey `json:"k"`
		V string            `json:"v"`
	}
	if got := marshalString(t, textField{K: 3, V: "x"}); got != `{"k":"t3","v":"x"}` {
		t.Fatalf("text field = %s", got)
	}
	if _, err := Marshal(struct {
		F jsonCompatFailMarshaler `json:"f"`
	}{}); err == nil || !strings.Contains(err.Error(), "marshal boom") {
		t.Errorf("failing hook error = %v, want marshal boom", err)
	}

	// The encoder marshals values held in an interface through reflection. The
	// test covers maps that decode into any and maps with integer keys.
	decoded := any(map[string]any{
		"f": 1.5, "s": "x", "arr": []any{true, nil},
		"t": when, "m": map[int64]string{2: "b"},
	})
	got := marshalString(t, decoded)
	gotParsed := jsonCompatUnmarshalAny(t, got)
	wantParsed := jsonCompatUnmarshalAny(t,
		`{"f":1.5,"s":"x","arr":[true,null],`+
			`"t":"2020-01-02T03:04:05Z","m":{"2":"b"}}`)
	if !reflect.DeepEqual(gotParsed, wantParsed) {
		t.Fatalf("any decode = %#v, want %#v", gotParsed, wantParsed)
	}

	// Interface output from decode.UnmarshalJSON round-trips through
	// encode.Marshal. The input also covers the float64 number representation.
	const src = `{"a":[1,2.5,-0],"b":{"c":true},"s":"\u00e9","n":null,` +
		`"big":18446744073709551616}`
	var fromDecode any
	if err := decode.UnmarshalJSON([]byte(src), &fromDecode); err != nil {
		t.Fatalf("UnmarshalJSON: %v", err)
	}
	round := marshalString(t, fromDecode)
	gotRound := jsonCompatUnmarshalAny(t, round)
	wantRound := jsonCompatUnmarshalAny(t, src)
	if !reflect.DeepEqual(gotRound, wantRound) {
		t.Fatalf("roundtrip = %#v, want %#v", gotRound, wantRound)
	}
}

func jsonCompatUnmarshalAny(t *testing.T, s string) any {
	t.Helper()
	var out any
	if err := json.Unmarshal([]byte(s), &out); err != nil {
		t.Fatalf("json.Unmarshal(%s): %v", s, err)
	}
	return out
}

func TestMarshalJSONCompatQuotedHooks(t *testing.T) {
	type quoted struct {
		T  jsonCompatTextKey    `json:"t,string"`
		M  jsonCompatMarshalInt `json:"m,string"`
		Tr time.Time            `json:"tr,string"` //nolint:staticcheck
	}
	got := marshalString(t, quoted{
		T: 3, M: 4, Tr: time.Unix(0, 0).UTC(),
	})
	want := `{"t":"t3","m":"m4","tr":"1970-01-01T00:00:00Z"}`
	if got != want {
		t.Fatalf("quoted hooks = %s, want %s", got, want)
	}
}

func TestMarshalJSONCompatLongFieldKeys(t *testing.T) {
	// Field keys longer than 16 bytes and up to 32 bytes take the preloaded
	// four-word key path. Keys with HTML-escapable bytes fall back to the
	// slice path. Every key is compared with encoding/json.
	type longKeys struct {
		A string `json:"a_key_of_seventeen"`
		B int    `json:"b_key_of_eighteen1"`
		C bool   `json:"c_key_of_nineteen_1"`
		D string `json:"d_key_of_twenty_bytes"`
		E uint16 `json:"e_key_of_twenty_one_1"`
		F int64  `json:"f_key_of_twenty_two__1"`
		G string `json:"g_key_of_twenty_three1"`
		H string `json:"h_key_that_is_twenty_four!"`
		I string `json:"i_key_of_twenty_five_12345"`
		J string `json:"j_key_of_twenty_six_bytes1"`
		K string `json:"k_key_of_thirty_one_bytes_______"`
		L string `json:"l_key_of_thirty_two_bytes______"`
		M string `json:"key<that>is>&escaped>&short"`
		N string `json:"n_key_with_escaped>chars>"`
		O string `json:"o"`
		P string `json:"p_key_exactly_eight"`
		Q string `json:"q_key_exactly_sixteen"`
	}
	v := longKeys{
		A: "1", B: 2, C: true, D: "4", E: 5, F: 6, G: "7", H: "8", I: "9",
		J: "10", K: "11", L: "12", M: "13", N: "14", O: "15", P: "16", Q: "17",
	}
	got, err := Marshal(v)
	if err != nil {
		t.Fatalf("Marshal: %v", err)
	}
	want, err := json.Marshal(v)
	if err != nil {
		t.Fatalf("encoding/json.Marshal: %v", err)
	}
	if string(got) != string(want) {
		t.Fatalf("long keys = %s, want %s", got, want)
	}
}
