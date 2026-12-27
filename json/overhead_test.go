package json_test

import (
	"io"
	"strings"
	"testing"

	"github.com/sleepingeight/sj/decode"
	"github.com/sleepingeight/sj/encode"
	sjjson "github.com/sleepingeight/sj/json"
)

type overheadStruct struct {
	A int
	B string
	C []int
	D map[string]int
}

var (
	sinkBytes []byte
	sinkErr   error
	sinkVal   any
)

// TestMarshalWrapperZeroOverhead checks that json.Marshal adds no allocations
// over encode.Marshal on success.
func TestMarshalWrapperZeroOverhead(t *testing.T) {
	if overheadRaceEnabled {
		t.Skip("alloc counts are not stable under -race")
	}
	values := []any{
		nil,
		42,
		"hello world",
		[]int{1, 2, 3, 4},
		map[string]int{"a": 1, "b": 2},
		overheadStruct{A: 1, B: "x", C: []int{1, 2}, D: map[string]int{"k": 3}},
	}
	for i, v := range values {
		direct := testing.AllocsPerRun(200, func() {
			sinkBytes, sinkErr = encode.Marshal(v)
		})
		wrapped := testing.AllocsPerRun(200, func() {
			sinkBytes, sinkErr = sjjson.Marshal(v)
		})
		if wrapped != direct {
			t.Fatalf("case %d (%T): json.Marshal allocs = %v, encode.Marshal = %v",
				i, v, wrapped, direct)
		}
		if sinkErr != nil {
			t.Fatalf("case %d: Marshal err = %v", i, sinkErr)
		}
	}
}

// TestUnmarshalWrapperZeroOverhead checks that json.Unmarshal adds no
// allocations over decode.UnmarshalJSON on success.
func TestUnmarshalWrapperZeroOverhead(t *testing.T) {
	if overheadRaceEnabled {
		t.Skip("alloc counts are not stable under -race")
	}
	cases := []struct {
		name string
		data []byte
		mk   func() any
	}{
		{"int", []byte(`12345`), func() any { return new(int) }},
		{"string", []byte(`"hello"`), func() any { return new(string) }},
		{"slice", []byte(`[1,2,3]`), func() any { return new([]int) }},
		{"map", []byte(`{"a":1,"b":2}`), func() any { return new(map[string]int) }},
		{"struct", []byte(`{"A":1,"B":"x","C":[1,2],"D":{"k":3}}`),
			func() any { return new(overheadStruct) }},
		{"any", []byte(`{"a":[1,2,{"b":"x"}]}`), func() any { return new(any) }},
	}
	for _, tc := range cases {
		direct := testing.AllocsPerRun(200, func() {
			sinkErr = decode.UnmarshalJSON(tc.data, tc.mk())
		})
		wrapped := testing.AllocsPerRun(200, func() {
			sinkErr = sjjson.Unmarshal(tc.data, tc.mk())
		})
		if wrapped != direct {
			t.Fatalf("%s: json.Unmarshal allocs = %v, decode.UnmarshalJSON = %v",
				tc.name, wrapped, direct)
		}
		if sinkErr != nil {
			t.Fatalf("%s: Unmarshal err = %v", tc.name, sinkErr)
		}
	}
}

// TestStreamWrapperZeroOverhead checks that steady-state Encoder.Encode and
// Decoder.Decode add no allocations over the engine stream types.
func TestStreamWrapperZeroOverhead(t *testing.T) {
	if overheadRaceEnabled {
		t.Skip("alloc counts are not stable under -race")
	}
	value := overheadStruct{A: 1, B: "x", C: []int{1, 2}, D: map[string]int{"k": 3}}
	benc := encode.NewEncoder(io.Discard)
	jenc := sjjson.NewEncoder(io.Discard)
	if err := benc.Encode(value); err != nil {
		t.Fatal(err)
	}
	if err := jenc.Encode(value); err != nil {
		t.Fatal(err)
	}
	directEnc := testing.AllocsPerRun(100, func() {
		sinkErr = benc.Encode(value)
	})
	wrappedEnc := testing.AllocsPerRun(100, func() {
		sinkErr = jenc.Encode(value)
	})
	if wrappedEnc != directEnc {
		t.Fatalf("Encoder.Encode allocs = %v, direct = %v", wrappedEnc, directEnc)
	}

	stream := strings.Repeat("12345 ", 50)
	bdec := decode.NewDecoder(strings.NewReader(stream))
	jdec := sjjson.NewDecoder(strings.NewReader(stream))
	var directV, wrappedV int
	decodeAll := func(fn func(any) error, dst *int) float64 {
		return testing.AllocsPerRun(20, func() {
			for {
				if err := fn(dst); err != nil {
					sinkErr = err
					return
				}
				sinkVal = *dst
			}
		})
	}
	directDec := decodeAll(bdec.Decode, &directV)
	wrappedDec := decodeAll(jdec.Decode, &wrappedV)
	if wrappedDec != directDec {
		t.Fatalf("Decoder.Decode allocs = %v, direct = %v", wrappedDec, directDec)
	}
}

func BenchmarkMarshalPureJSON(b *testing.B) {
	v := overheadStruct{
		A: 1, B: "hello", C: []int{1, 2, 3},
		D: map[string]int{"a": 1, "b": 2},
	}
	b.ReportAllocs()
	for b.Loop() {
		sinkBytes, sinkErr = sjjson.Marshal(v)
	}
}

func BenchmarkMarshalDirectEncode(b *testing.B) {
	v := overheadStruct{
		A: 1, B: "hello", C: []int{1, 2, 3},
		D: map[string]int{"a": 1, "b": 2},
	}
	b.ReportAllocs()
	for b.Loop() {
		sinkBytes, sinkErr = encode.Marshal(v)
	}
}

func BenchmarkUnmarshalPureJSON(b *testing.B) {
	data := []byte(`{"A":1,"B":"hello","C":[1,2,3],"D":{"a":1,"b":2}}`)
	b.ReportAllocs()
	for b.Loop() {
		var v overheadStruct
		sinkErr = sjjson.Unmarshal(data, &v)
		sinkVal = v
	}
}

func BenchmarkUnmarshalDirectDecode(b *testing.B) {
	data := []byte(`{"A":1,"B":"hello","C":[1,2,3],"D":{"a":1,"b":2}}`)
	b.ReportAllocs()
	for b.Loop() {
		var v overheadStruct
		sinkErr = decode.UnmarshalJSON(data, &v)
		sinkVal = v
	}
}
