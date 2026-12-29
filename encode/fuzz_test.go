package encode_test

import (
	"bytes"
	"encoding/base64"
	"encoding/binary"
	"encoding/json"
	"errors"
	"math"
	"math/big"
	"strings"
	"testing"
	"unicode/utf8"

	"github.com/sleepingeight/sj/encode"
)

// escapeRef mirrors the JSON string escape rules that the library documents.
// The code escapes '"', '\\', control bytes below 0x20, '<', '>', '&',
// U+2028, and U+2029. It replaces each invalid UTF-8 byte with U+FFFD, as
// encoding/json does, and copies other bytes unchanged.
func escapeRef(s []byte) []byte {
	const hex = "0123456789abcdef"
	out := []byte{'"'}
	for i := 0; i < len(s); i++ {
		c := s[i]
		switch c {
		case '"':
			out = append(out, '\\', '"')
		case '\\':
			out = append(out, '\\', '\\')
		case '\b':
			out = append(out, '\\', 'b')
		case '\t':
			out = append(out, '\\', 't')
		case '\n':
			out = append(out, '\\', 'n')
		case '\f':
			out = append(out, '\\', 'f')
		case '\r':
			out = append(out, '\\', 'r')
		case '<':
			out = append(out, '\\', 'u', '0', '0', '3', 'c')
		case '>':
			out = append(out, '\\', 'u', '0', '0', '3', 'e')
		case '&':
			out = append(out, '\\', 'u', '0', '0', '2', '6')
		default:
			switch {
			case c < 0x20:
				out = append(out, '\\', 'u', '0', '0', hex[c>>4], hex[c&0xf])
			case c >= 0x80:
				r, size := utf8.DecodeRune(s[i:])
				switch {
				case r == utf8.RuneError && size == 1:
					out = append(out, 0xef, 0xbf, 0xbd)
				case r == '\u2028':
					out = append(out, '\\', 'u', '2', '0', '2', '8')
					i += size - 1
				case r == '\u2029':
					out = append(out, '\\', 'u', '2', '0', '2', '9')
					i += size - 1
				default:
					out = append(out, s[i:i+size]...)
					i += size - 1
				}
			default:
				out = append(out, c)
			}
		}
	}
	return append(out, '"')
}

// decodeJSON parses b with encoding/json and exact numbers.
func decodeJSON(b []byte) (any, error) {
	dec := json.NewDecoder(bytes.NewReader(b))
	dec.UseNumber()
	var v any
	if err := dec.Decode(&v); err != nil {
		return nil, err
	}
	var extra any
	if err := dec.Decode(&extra); err == nil {
		return nil, errors.New("trailing JSON value")
	}
	return v, nil
}

// sameNumber compares two JSON number strings numerically.
func sameNumber(a, b string) bool {
	if a == b {
		return true
	}
	ra, oka := new(big.Rat).SetString(a)
	rb, okb := new(big.Rat).SetString(b)
	return oka && okb && ra.Cmp(rb) == 0
}

// semanticEqual compares decoded JSON trees and does not compare number
// spelling or object member order.
func semanticEqual(a, b any) bool {
	switch x := a.(type) {
	case nil:
		return b == nil
	case bool:
		y, ok := b.(bool)
		return ok && x == y
	case string:
		y, ok := b.(string)
		return ok && x == y
	case json.Number:
		y, ok := b.(json.Number)
		return ok && sameNumber(string(x), string(y))
	case []any:
		y, ok := b.([]any)
		if !ok || len(x) != len(y) {
			return false
		}
		for i := range x {
			if !semanticEqual(x[i], y[i]) {
				return false
			}
		}
		return true
	case map[string]any:
		y, ok := b.(map[string]any)
		if !ok || len(x) != len(y) {
			return false
		}
		for k, xv := range x {
			yv, ok := y[k]
			if !ok || !semanticEqual(xv, yv) {
				return false
			}
		}
		return true
	default:
		return false
	}
}

func checkAgainstStdlib(t *testing.T, label string, v any, got []byte) {
	t.Helper()
	want, wantErr := json.Marshal(v)
	if wantErr != nil {
		t.Fatalf("%s: encoding/json failed: %v", label, wantErr)
	}
	wantV, err := decodeJSON(want)
	if err != nil {
		t.Fatalf("%s: decode stdlib %q: %v", label, want, err)
	}
	gotV, err := decodeJSON(got)
	if err != nil {
		t.Fatalf("%s: decode sj %q: %v", label, got, err)
	}
	if !semanticEqual(wantV, gotV) {
		t.Fatalf("%s: Marshal = %q, encoding/json = %q", label, got, want)
	}
}

func finiteFloat64(u uint64) float64 {
	f := math.Float64frombits(u)
	if math.IsNaN(f) || math.IsInf(f, 0) {
		return 0
	}
	return f
}

func finiteFloat32(u uint32) float32 {
	f := math.Float32frombits(u)
	if math.IsNaN(float64(f)) || math.IsInf(float64(f), 0) {
		return 0
	}
	return f
}

func chunks(data []byte) []string {
	out := make([]string, 0, len(data)/2+1)
	for len(data) >= 2 {
		n := min(int(data[0])%12, len(data)-1)
		out = append(out, string(data[1:1+n]))
		data = data[1+n:]
	}
	return out
}

func FuzzMarshalStrings(f *testing.F) {
	for _, s := range []string{
		"", "a", "hello world", `quote"slash\`, "\x00\x01\x1f\x7f\x80\xff",
		strings.Repeat("a", 33), strings.Repeat(`"`, 40),
		"caf\u00e9 \U0001F600", "\u2028\u2029<>&",
	} {
		f.Add([]byte(s))
	}
	f.Fuzz(func(t *testing.T, data []byte) {
		s := string(data)
		wantRef := string(escapeRef(data))
		got, err := encode.Marshal(s)
		if err != nil {
			t.Fatalf("Marshal(string): %v", err)
		}
		if string(got) != wantRef {
			t.Fatalf("Marshal(%q) = %q, want %q", s, got, wantRef)
		}
		gotBytes, err := encode.Marshal(data)
		if err != nil {
			t.Fatalf("Marshal([]byte): %v", err)
		}
		wantBytes := `null`
		if data != nil {
			wantBytes = `"` + base64.StdEncoding.EncodeToString(data) + `"`
		}
		if string(gotBytes) != wantBytes {
			t.Fatalf("Marshal([]byte %q) = %q, want %q", data, gotBytes, wantBytes)
		}
		checkAgainstStdlib(t, "string", s, got)
		values := chunks(data)
		arr, err := encode.Marshal(values)
		if err != nil {
			t.Fatalf("Marshal([]string): %v", err)
		}
		var wantArr strings.Builder
		wantArr.WriteByte('[')
		for i, part := range values {
			if i > 0 {
				wantArr.WriteByte(',')
			}
			wantArr.WriteString(string(escapeRef([]byte(part))))
		}
		wantArr.WriteByte(']')
		if string(arr) != wantArr.String() {
			t.Fatalf("Marshal([]string %q) = %q, want %q",
				values, arr, wantArr.String())
		}
		checkAgainstStdlib(t, "[]string", values, arr)
	})
}

func FuzzMarshalValues(f *testing.F) {
	f.Add([]byte{0, 1, 2, 3, 4, 5, 6, 7, 8, 9, 10, 11, 12, 13, 14, 15})
	f.Add([]byte(`{"a":1}`))
	f.Fuzz(func(t *testing.T, data []byte) {
		ints := make([]int64, 0, 16)
		uints := make([]uint64, 0, 16)
		float64s := make([]float64, 0, 16)
		float32s := make([]float32, 0, 16)
		bools := make([]bool, 0, 16)
		for i := 0; i+8 <= len(data) && len(ints) < 16; i += 8 {
			w := binary.LittleEndian.Uint64(data[i:])
			ints = append(ints, int64(w))
			uints = append(uints, w^uint64(i))
			float64s = append(float64s, finiteFloat64(w))
			float32s = append(float32s, finiteFloat32(uint32(w)^uint32(w>>32)))
			bools = append(bools, w&1 == 0)
		}
		values := []struct {
			name string
			v    any
		}{
			{"[]int64", ints},
			{"[]uint64", uints},
			{"[]float64", float64s},
			{"[]float32", float32s},
			{"[]bool", bools},
			{"[]int32", toInt32s(ints)},
			{"[]int16", toInt16s(ints)},
			{"[]int8", toInt8s(ints)},
			{"[]uint32", toUint32s(uints)},
			{"[]uint16", toUint16s(uints)},
			{"Map", map[string]int64{"k": int64(len(data)), "": int64(0)}},
			{"Struct", fuzzStruct{
				A: string(data),
				B: ints,
				C: float64s,
				D: bools,
			}},
			{"Nested", []any{len(data), string(data), nil, true}},
		}
		for _, tc := range values {
			got, err := encode.Marshal(tc.v)
			if err != nil {
				t.Fatalf("%s: Marshal: %v", tc.name, err)
			}
			if utf8.Valid(data) {
				checkAgainstStdlib(t, tc.name, tc.v, got)
			}
		}
	})
}

func toInt32s(v []int64) []int32 {
	out := make([]int32, len(v))
	for i, x := range v {
		out[i] = int32(x)
	}
	return out
}

func toInt16s(v []int64) []int16 {
	out := make([]int16, len(v))
	for i, x := range v {
		out[i] = int16(x)
	}
	return out
}

func toInt8s(v []int64) []int8 {
	out := make([]int8, len(v))
	for i, x := range v {
		out[i] = int8(x)
	}
	return out
}

func toUint32s(v []uint64) []uint32 {
	out := make([]uint32, len(v))
	for i, x := range v {
		out[i] = uint32(x)
	}
	return out
}

func toUint16s(v []uint64) []uint16 {
	out := make([]uint16, len(v))
	for i, x := range v {
		out[i] = uint16(x)
	}
	return out
}

type fuzzStruct struct {
	A string    `json:"a"`
	B []int64   `json:"b"`
	C []float64 `json:"c"`
	D []bool    `json:"d"`
}
