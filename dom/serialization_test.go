package dom

import (
	"bytes"
	"encoding/binary"
	"encoding/json"
	"errors"
	"math"
	"strings"
	"testing"

	"github.com/sleepingeight/sj"
	"github.com/sleepingeight/sj/internal/number"
)

func marshalTest(t *testing.T, input string) string {
	t.Helper()
	el, err := buildDOM(t, input)
	if err != nil {
		t.Fatalf("build %s: %v", input, err)
	}
	out, err := el.MarshalJSON()
	if err != nil {
		t.Fatalf("marshal %s: %v", input, err)
	}
	return string(out)
}

func TestDOMMarshalJSONValues(t *testing.T) {
	tests := []struct {
		name  string
		input string
		want  string
	}{
		{name: "null", input: `null`, want: `null`},
		{name: "true", input: `true`, want: `true`},
		{name: "false", input: `false`, want: `false`},
		{name: "zero", input: `0`, want: `0`},
		{name: "int", input: `-42`, want: `-42`},
		{name: "int max", input: `9223372036854775807`, want: `9223372036854775807`},
		{name: "int min", input: `-9223372036854775808`, want: `-9223372036854775808`},
		{name: "uint max", input: `18446744073709551615`, want: `18446744073709551615`},
		{name: "float", input: `1.5`, want: `1.5`},
		{name: "negative float", input: `-0.001`, want: `-0.001`},
		{name: "string", input: `"plain"`, want: `"plain"`},
		{name: "empty string", input: `""`, want: `""`},
		{
			name:  "array",
			input: `[null,true,false,1,-2,1.5,"x",{},[]]`,
			want:  `[null,true,false,1,-2,1.5,"x",{},[]]`,
		},
		{
			name:  "object",
			input: `{"a":1,"b":[true,false],"c":{"d":"x"}}`,
			want:  `{"a":1,"b":[true,false],"c":{"d":"x"}}`,
		},
		{
			name:  "escaped key and string",
			input: `{"a\nb":"line1\nline2\t\"quote\"\\","é":"😀"}`,
			want:  `{"a\nb":"line1\nline2\t\"quote\"\\","é":"😀"}`,
		},
		{name: "duplicate keys", input: `{"a":1,"a":2}`, want: `{"a":1,"a":2}`},
		{
			name:  "long escaped key",
			input: `{"` + strings.Repeat("k", 40) + `\n":"v"}`,
			want:  `{"` + strings.Repeat("k", 40) + `\n":"v"}`,
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := marshalTest(t, tt.input); got != tt.want {
				t.Fatalf("MarshalJSON = %s, want %s", got, tt.want)
			}
		})
	}
}

func TestDOMMarshalJSONFloatPolicy(t *testing.T) {
	inputs := []float64{
		0, 1, -1, 0.1, 0.999, 1000000, 1e8, 1.0e20, 1.0e-20,
		math.MaxFloat64, math.SmallestNonzeroFloat64, 5e-324,
	}
	for _, f := range inputs {
		token := string(numberFloatToken(f))
		got := marshalTest(t, token)
		if got != token {
			t.Errorf("MarshalJSON(%s) = %s, want %s", token, got, token)
		}
	}
	if out, err := testFloatElement(t, math.Copysign(0, -1)).MarshalJSON(); err != nil ||
		string(out) != "-0" {
		t.Fatalf("MarshalJSON(-0.0) = %s, %v; want -0", out, err)
	}
	// Non-finite values cannot be parsed into a DOM but output as null if present.
	for _, f := range []float64{math.NaN(), math.Inf(1), math.Inf(-1)} {
		el := testFloatElement(t, f)
		out, err := el.MarshalJSON()
		if err != nil || string(out) != "null" {
			t.Errorf("MarshalJSON(%v) = %s, %v; want null", f, out, err)
		}
	}
}

func numberFloatToken(f float64) []byte {
	return number.AppendFloat64Decimal(nil, f)
}

func testFloatElement(t *testing.T, f float64) Element {
	t.Helper()
	tape := []uint64{tapeCell(tagFloat, 0)}
	nums := []uint64{math.Float64bits(f)}
	store := &domStore{}
	store.setStorage(tape, nums, nil)
	return Element{doc: store, pos: 0}
}

func TestDOMMarshalJSONStringsAndControls(t *testing.T) {
	for c := range byte(0x20) {
		// Build directly because raw controls are rejected by the parser.
		body := []byte{'a', c, 'z'}
		strs := append([]byte{3, 0, 0, 0}, body...)
		strs = append(strs, 0)
		store := &domStore{}
		store.setStorage([]uint64{tapeCell(tagString, 0)}, nil, strs)
		el := Element{doc: store, pos: 0}
		got, err := el.MarshalJSON()
		if err != nil {
			t.Fatalf("control %#x: %v", c, err)
		}
		want, err := json.Marshal(string(body))
		if err != nil {
			t.Fatal(err)
		}
		if !bytes.Equal(got, want) {
			t.Fatalf("control %#x: got %s, want %s", c, got, want)
		}
	}
	long := strings.Repeat("plain", 60)
	if got := marshalTest(t, `"`+long+`"`); got != `"`+long+`"` {
		t.Fatalf("long plain string changed")
	}
	escaped := strings.Repeat(
		"a",
		20,
	) + `\n` + strings.Repeat(
		"b",
		100,
	) + `\"` + strings.Repeat(
		"c",
		40,
	)
	el, err := buildDOM(t, `"`+escaped+`"`)
	if err != nil {
		t.Fatal(err)
	}
	out, err := el.MarshalJSON()
	if err != nil {
		t.Fatal(err)
	}
	decoded, err := el.String()
	if err != nil {
		t.Fatal(err)
	}
	want, err := json.Marshal(decoded)
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(out, want) {
		t.Fatalf("escaped long string mismatch: got %q want %q", out, want)
	}
}

func TestDOMMarshalJSONBigIntAndDeepNesting(t *testing.T) {
	el, err := buildDOMForTest(
		t,
		`{"a":[9223372036854775808,18446744073709551616,-9223372036854775809]}`,
		true,
		0,
		nil,
		nil,
		nil,
	)
	if err != nil {
		t.Fatal(err)
	}
	out, err := el.MarshalJSON()
	if err != nil {
		t.Fatal(err)
	}
	if got, want := string(
		out,
	), `{"a":[9223372036854775808,18446744073709551616,-9223372036854775809]}`; got != want {
		t.Fatalf("bigint marshal = %s, want %s", got, want)
	}

	const depth = 100
	deep := strings.Repeat(`[`, depth) + `{"x":1.5,"y":-0.001,"z":"a\"b","w":42,"e":[]}` +
		strings.Repeat(`]`, depth)
	root, err := buildDOM(t, deep)
	if err != nil {
		t.Fatal(err)
	}
	got, err := root.MarshalJSON()
	if err != nil {
		t.Fatal(err)
	}
	if string(got) != deep {
		t.Fatalf("deep marshal mismatch: got len %d", len(got))
	}
}

func TestDOMObjectArrayMarshalJSON(t *testing.T) {
	root, err := buildDOM(t, `{"a":[1,2],"b":{"c":true}}`)
	if err != nil {
		t.Fatal(err)
	}
	obj, err := root.Object()
	if err != nil {
		t.Fatal(err)
	}
	if got, err := obj.MarshalJSON(); err != nil || string(got) != `{"a":[1,2],"b":{"c":true}}` {
		t.Fatalf("Object.MarshalJSON = %s, %v", got, err)
	}
	arrEl, err := root.Get("a")
	if err != nil {
		t.Fatal(err)
	}
	arr, err := arrEl.Array()
	if err != nil {
		t.Fatal(err)
	}
	if got, err := arr.MarshalJSON(); err != nil || string(got) != `[1,2]` {
		t.Fatalf("Array.MarshalJSON = %s, %v", got, err)
	}
	got, err := json.Marshal(obj)
	if err != nil || string(got) != `{"a":[1,2],"b":{"c":true}}` {
		t.Fatalf("json.Marshal(Object) = %s, %v", got, err)
	}
	got, err = json.Marshal(arr)
	if err != nil || string(got) != `[1,2]` {
		t.Fatalf("json.Marshal(Array) = %s, %v", got, err)
	}
}

func TestDOMMarshalJSONInvalidElement(t *testing.T) {
	var zero Element
	if _, err := zero.MarshalJSON(); !builderErrorIs(err, sj.CodeTape, -1) {
		t.Fatalf("zero MarshalJSON error = %v", err)
	}
	if _, err := (Object{}).MarshalJSON(); !builderErrorIs(err, sj.CodeTape, -1) {
		t.Fatalf("zero Object MarshalJSON error = %v", err)
	}
	if _, err := (Array{}).MarshalJSON(); !builderErrorIs(err, sj.CodeTape, -1) {
		t.Fatalf("zero Array MarshalJSON error = %v", err)
	}
	store := &domStore{}
	store.setStorage([]uint64{tapeCell(tagNull, 0)}, nil, nil)
	for _, pos := range []int{-1, 1, 2} {
		if _, err := (Element{doc: store, pos: pos}).MarshalJSON(); !builderErrorIs(
			err, sj.CodeTape, -1,
		) {
			t.Fatalf("invalid position %d error = %v", pos, err)
		}
	}
	emptyStore := &domStore{}
	if _, err := (Element{doc: emptyStore}).MarshalJSON(); !builderErrorIs(
		err, sj.CodeTape, -1,
	) {
		t.Fatalf("empty tape error = %v", err)
	}
}

func TestDOMMarshalJSONSubelementAndEscapedAllocations(t *testing.T) {
	var b strings.Builder
	b.WriteByte('[')
	for i := range 2000 {
		if i != 0 {
			b.WriteByte(',')
		}
		b.WriteByte('1')
	}
	b.WriteByte(']')
	root, err := buildDOM(t, b.String())
	if err != nil {
		t.Fatal(err)
	}
	first, err := root.At(0)
	if err != nil {
		t.Fatal(err)
	}
	out, err := first.MarshalJSON()
	if err != nil || string(out) != "1" {
		t.Fatalf("subelement marshal = %q, %v", out, err)
	}
	if cap(out) > 64 {
		t.Fatalf("subelement capacity = %d, want small hint", cap(out))
	}

	bigDoc := `{"small":1,"big":"` + strings.Repeat("z", 20000) + `"}`
	root, err = buildDOM(t, bigDoc)
	if err != nil {
		t.Fatal(err)
	}
	small, err := root.Get("small")
	if err != nil {
		t.Fatal(err)
	}
	out, err = small.MarshalJSON()
	if err != nil || string(out) != "1" || cap(out) > 64 {
		t.Fatalf("small field from large doc = %q cap=%d err=%v", out, cap(out), err)
	}

	escapedBody := bytes.Repeat([]byte{0x01}, 200)
	strs := append([]byte{200, 0, 0, 0}, escapedBody...)
	strs = append(strs, 0)
	store := &domStore{}
	store.setStorage([]uint64{tapeCell(tagString, 0)}, nil, strs)
	el := Element{doc: store, pos: 0}
	allocs := testing.AllocsPerRun(100, func() {
		got, err := el.MarshalJSON()
		if err != nil {
			t.Fatal(err)
		}
		_marshalSink = got
	})
	if allocs > 2 {
		t.Fatalf("escaped string allocations = %.2f, want <= 2", allocs)
	}

	sparseCases := []struct {
		name string
		body []byte
	}{
		{name: "leading escape", body: append([]byte{'"'}, bytes.Repeat([]byte{'a'}, 100000)...)},
		{
			name: "middle escape",
			body: append(
				append(bytes.Repeat([]byte{'a'}, 100), '\n'),
				bytes.Repeat([]byte{'b'}, 100)...),
		},
	}
	for _, tc := range sparseCases {
		t.Run(tc.name, func(t *testing.T) {
			strs := append([]byte{0, 0, 0, 0}, tc.body...)
			strs = append(strs, 0)
			binary.LittleEndian.PutUint32(strs, uint32(len(tc.body)))
			store := &domStore{}
			store.setStorage([]uint64{tapeCell(tagString, 0)}, nil, strs)
			el := Element{doc: store, pos: 0}
			out, err := el.MarshalJSON()
			if err != nil {
				t.Fatal(err)
			}
			if cap(out) > len(out)+32 {
				t.Fatalf("capacity = %d, want close to output length %d", cap(out), len(out))
			}
			allocs := testing.AllocsPerRun(100, func() {
				got, err := el.MarshalJSON()
				if err != nil {
					t.Fatal(err)
				}
				_marshalSink = got
			})
			if allocs > 2 {
				t.Fatalf("allocations = %.2f, want <= 2", allocs)
			}
		})
	}
}

func TestDOMMarshalJSONLongBigIntAndDumpNonRoot(t *testing.T) {
	digits := strings.Repeat("1234567890", 26)
	el, err := buildDOMForTest(t, digits, true, 0, nil, nil, nil)
	if err != nil {
		t.Fatal(err)
	}
	out, err := el.MarshalJSON()
	if err != nil || string(out) != digits {
		t.Fatalf("long bigint = %q, %v", out, err)
	}

	root, err := buildDOM(t, `{"a":[true,false]}`)
	if err != nil {
		t.Fatal(err)
	}
	child, err := root.Get("a")
	if err != nil {
		t.Fatal(err)
	}
	var whole, partial bytes.Buffer
	if !root.DumpRawTape(&whole) || !child.DumpRawTape(&partial) {
		t.Fatal("DumpRawTape failed")
	}
	if whole.String() != partial.String() {
		t.Fatal("non-root DumpRawTape did not dump whole document")
	}
}

type failWriter struct {
	left int
}

func (w *failWriter) Write(p []byte) (int, error) {
	if w.left <= 0 {
		return 0, errors.New("write failed")
	}
	if len(p) > w.left {
		n := w.left
		w.left = 0
		return n, errors.New("write failed")
	}
	w.left -= len(p)
	return len(p), nil
}

func TestDumpRawTapeWriterFailureAndMalformed(t *testing.T) {
	root, err := buildDOM(t, `{"a":[1,2]}`)
	if err != nil {
		t.Fatal(err)
	}
	if root.DumpRawTape(&failWriter{left: 10}) {
		t.Fatal("DumpRawTape succeeded with failing writer")
	}
	store := &domStore{}
	store.setStorage([]uint64{containerStartCell(tagArrayStart, 0, 2)}, nil, nil)
	if (Element{doc: store}).DumpRawTape(&bytes.Buffer{}) {
		t.Fatal("DumpRawTape accepted unterminated container")
	}
}

func TestDumpRawTapeParity(t *testing.T) {
	root, err := buildDOMForTest(
		t,
		`{"a":[1,2.5,"x\ny",true,null,18446744073709551616],"b":18446744073709551615}`,
		true, 0, nil, nil, nil,
	)
	if err != nil {
		t.Fatal(err)
	}
	var buf bytes.Buffer
	if !root.DumpRawTape(&buf) {
		t.Fatal("DumpRawTape returned false")
	}
	want := "0 : r\t// pointing to 18 (right after last node)\n" +
		"1 : {\t// pointing to next tape location 17 (first node after the scope), " +
		" saturated count 2\n" +
		"2 : string \"a\"\n" +
		"3 : [\t// pointing to next tape location 13 (first node after the scope), " +
		" saturated count 6\n" +
		"4 : integer 1\n" +
		"6 : float 2.5\n" +
		"8 : string \"x\\ny\"\n" +
		"9 : true\n" +
		"10 : null\n" +
		"11 : bigint 18446744073709551616\n" +
		"12 : ]\t// pointing to previous tape location 3 (start of the scope)\n" +
		"13 : string \"b\"\n" +
		"14 : unsigned integer 18446744073709551615\n" +
		"16 : }\t// pointing to previous tape location 1 (start of the scope)\n" +
		"17 : r\t// pointing to 0 (start root)\n"
	if buf.String() != want {
		t.Errorf("DumpRawTape =\n%s\nwant:\n%s", buf.String(), want)
	}
	var zero Element
	if zero.DumpRawTape(&bytes.Buffer{}) {
		t.Fatal("zero DumpRawTape should fail")
	}
}

var _marshalSink []byte

func TestDOMMarshalJSONAllocations(t *testing.T) {
	root, err := buildDOM(t, `{"a":[1,2.5,true,null,"text"],"b":{"c":false}}`)
	if err != nil {
		t.Fatal(err)
	}
	// MarshalJSON necessarily allocates its returned byte slice.
	allocs := testing.AllocsPerRun(100, func() {
		out, err := root.MarshalJSON()
		if err != nil {
			t.Fatal(err)
		}
		_marshalSink = out
	})
	if allocs > 2 {
		t.Fatalf("MarshalJSON allocations = %.2f, want <= 2", allocs)
	}
}
