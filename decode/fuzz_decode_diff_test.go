package decode_test

import (
	"bytes"
	stdjson "encoding/json"
	"errors"
	"io"
	"reflect"
	"strings"
	"testing"
	"unicode/utf8"

	"pgregory.net/rapid"

	sjjson "github.com/sleepingeight/sj/json"
)

func odHasBOM(b []byte) bool {
	return bytes.HasPrefix(b, []byte{0xEF, 0xBB, 0xBF})
}

func odHex4(b []byte, i int) (int, bool) {
	if i+4 > len(b) {
		return 0, false
	}
	v := 0
	for j := range 4 {
		c := b[i+j]
		v <<= 4
		switch {
		case c >= '0' && c <= '9':
			v |= int(c - '0')
		case c >= 'a' && c <= 'f':
			v |= int(c-'a') + 10
		case c >= 'A' && c <= 'F':
			v |= int(c-'A') + 10
		default:
			return 0, false
		}
	}
	return v, true
}

// odHasLoneSurrogateEscape reports whether b contains a surrogate \uXXXX
// escape that is not part of a valid surrogate pair.
func odHasLoneSurrogateEscape(b []byte) bool {
	for i := 0; i < len(b); i++ {
		if b[i] != '\\' {
			continue
		}
		if i+1 >= len(b) {
			return false
		}
		if b[i+1] != 'u' {
			i++
			continue
		}
		cp, ok := odHex4(b, i+2)
		if !ok {
			return false
		}
		i += 5
		if cp >= 0xD800 && cp <= 0xDBFF {
			if i+6 < len(b) && b[i+1] == '\\' && b[i+2] == 'u' {
				lo, lok := odHex4(b, i+3)
				if lok && lo >= 0xDC00 && lo <= 0xDFFF {
					i += 6
					continue
				}
			}
			return true
		}
		if cp >= 0xDC00 && cp <= 0xDFFF {
			return true
		}
	}
	return false
}

// odKnownDivergence reports whether sj/json is stricter than encoding/json
// for invalid UTF-8, lone surrogate escapes, a BOM prefix, or numbers outside
// the float64 range.
func odKnownDivergence(data []byte) bool {
	if !utf8.Valid(data) || odHasBOM(data) || odHasLoneSurrogateEscape(data) {
		return true
	}
	if !stdjson.Valid(data) {
		return false
	}
	var v any
	return stdjson.Unmarshal(data, &v) != nil
}

func odStringGen() *rapid.Generator[string] {
	return rapid.OneOf(
		rapid.String(),
		rapid.SampledFrom([]string{
			"", "a", `"`, `\`, "\n", "\x00", "\x01", "\x1f",
			"é", "😀", "\u2028", "\u2029", "<>&", "/",
			`\u0041`, `\uD83D\uDE00`, `\u00e9`,
			"0123456789abcdef", "long string with escapes \" \\ \n",
		}),
	)
}

func odValueGen(depth int) *rapid.Generator[any] {
	scalar := rapid.OneOf(
		rapid.Just[any](nil),
		rapid.Map(rapid.Bool(), func(v bool) any { return v }),
		rapid.Map(rapid.Float64Range(-1e12, 1e12), func(v float64) any { return v }),
		rapid.Map(odStringGen(), func(v string) any { return v }),
		rapid.SampledFrom([]any{
			float64(0), 0.1, 1.5, -2.25, 1e300, 1e-300, 1e21, 1e-7,
		}),
	)
	if depth <= 0 {
		return scalar
	}
	child := odValueGen(depth - 1)
	return rapid.OneOf(
		scalar,
		rapid.Map(rapid.SliceOfN(child, 0, 4), func(v []any) any { return v }),
		rapid.Map(
			rapid.MapOfN(odStringGen(), child, 0, 4),
			func(v map[string]any) any { return v },
		),
	)
}

var odValue = odValueGen(2)

type odChunkReader struct {
	data  []byte
	pos   int
	chunk int
}

func (r *odChunkReader) Read(p []byte) (int, error) {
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
	n := copy(p[:max], r.data[r.pos:])
	r.pos += n
	return n, nil
}

func FuzzJsonUnmarshalDifferential(f *testing.F) {
	f.Add([]byte("{}"))
	f.Add([]byte(`[1,2,3]`))
	f.Add([]byte(`{"a":[1,"x",null,true,{"b":2}]}`))
	f.Add([]byte(`"escaped \u0041 \n"`))
	f.Fuzz(rapid.MakeFuzz(func(t *rapid.T) {
		var data []byte
		if rapid.Bool().Draw(t, "gen") {
			v := odValue.Draw(t, "value")
			raw, err := stdjson.Marshal(v)
			if err != nil {
				t.Fatalf("stdjson.Marshal(%#v): %v", v, err)
			}
			data = raw
		} else {
			data = rapid.SliceOfN(rapid.Byte(), 0, 48).Draw(t, "bytes")
		}
		var sjVal any
		sjErr := sjjson.Unmarshal(data, &sjVal)
		var stdVal any
		stdErr := stdjson.Unmarshal(data, &stdVal)
		if odKnownDivergence(data) {
			if sjErr == nil && stdErr != nil {
				t.Fatalf("sj accepted %q where encoding/json failed: %v", data, stdErr)
			}
			return
		}
		if (sjErr == nil) != (stdErr == nil) {
			t.Fatalf("Unmarshal(%q) err=%v, encoding/json err=%v", data, sjErr, stdErr)
		}
		if sjErr != nil {
			return
		}
		if !reflect.DeepEqual(sjVal, stdVal) {
			t.Fatalf("Unmarshal(%q) = %#v, encoding/json = %#v", data, sjVal, stdVal)
		}
	}))
}

func FuzzStreamingDecoderChunked(f *testing.F) {
	f.Add([]byte("{}"))
	f.Add([]byte(`[1,"a",null,{"k":true}]`))
	f.Add([]byte(`[{"a":1},{"a":2},{"a":3}]`))
	f.Fuzz(rapid.MakeFuzz(func(t *rapid.T) {
		var data []byte
		if rapid.Bool().Draw(t, "gen") {
			v := odValue.Draw(t, "value")
			raw, err := stdjson.Marshal(v)
			if err != nil {
				t.Fatalf("stdjson.Marshal(%#v): %v", v, err)
			}
			data = raw
		} else {
			data = rapid.SliceOfN(rapid.Byte(), 0, 48).Draw(t, "bytes")
		}
		var stdVal any
		stdErr := stdjson.Unmarshal(data, &stdVal)
		if odKnownDivergence(data) {
			return
		}
		chunk := rapid.IntRange(1, 17).Draw(t, "chunk")
		if stdErr != nil {
			// The input is not a single complete document. A stream decoder can
			// decode a leading value and keep the rest for later calls. For
			// example, `0"` decodes 0 and then fails on the unclosed string.
			// Compare against the encoding/json stream decoder, not the
			// whole-input Unmarshal.
			gmCompareChunkedDecoder(t, data, chunk, false, false, false)
			return
		}
		dec := sjjson.NewDecoder(&odChunkReader{data: data, chunk: chunk})
		var got any
		gotErr := dec.Decode(&got)
		if gotErr != nil {
			t.Fatalf("Decode(%q, chunk %d) err=%v, std err=%v",
				data, chunk, gotErr, stdErr)
		}
		if !reflect.DeepEqual(got, stdVal) {
			t.Fatalf("Decode(%q, chunk %d) = %#v, std = %#v",
				data, chunk, got, stdVal)
		}
		var extra any
		if err := dec.Decode(&extra); !errors.Is(err, io.EOF) {
			t.Fatalf("Decode(%q) trailing = %v, want io.EOF", data, err)
		}
	}))
}

func TestDecodeUnmarshalDifferential(t *testing.T) {
	rapid.Check(t, func(t *rapid.T) {
		var data []byte
		if rapid.Bool().Draw(t, "gen") {
			v := odValue.Draw(t, "value")
			raw, err := stdjson.Marshal(v)
			if err != nil {
				t.Fatalf("stdjson.Marshal(%#v): %v", v, err)
			}
			data = raw
		} else {
			data = rapid.SliceOfN(rapid.Byte(), 0, 48).Draw(t, "bytes")
		}
		var sjVal any
		sjErr := sjjson.Unmarshal(data, &sjVal)
		var stdVal any
		stdErr := stdjson.Unmarshal(data, &stdVal)
		if odKnownDivergence(data) {
			if sjErr == nil && stdErr != nil {
				t.Fatalf("sj accepted %q where encoding/json failed: %v", data, stdErr)
			}
			return
		}
		if (sjErr == nil) != (stdErr == nil) {
			t.Fatalf("Unmarshal(%q) err=%v, encoding/json err=%v", data, sjErr, stdErr)
		}
		if sjErr != nil {
			return
		}
		if !reflect.DeepEqual(sjVal, stdVal) {
			t.Fatalf("Unmarshal(%q) = %#v, encoding/json = %#v", data, sjVal, stdVal)
		}
	})
}

func TestDecodeStreamingDecoderRapid(t *testing.T) {
	rapid.Check(t, func(t *rapid.T) {
		v := odValue.Draw(t, "value")
		raw, err := stdjson.Marshal(v)
		if err != nil {
			t.Fatalf("stdjson.Marshal(%#v): %v", v, err)
		}
		chunk := rapid.IntRange(1, 17).Draw(t, "chunk")
		dec := sjjson.NewDecoder(&odChunkReader{data: raw, chunk: chunk})
		var got any
		gotErr := dec.Decode(&got)
		var want any
		wantErr := stdjson.Unmarshal(raw, &want)
		if (gotErr == nil) != (wantErr == nil) {
			t.Fatalf("Decode(%q, chunk %d) err=%v, std err=%v",
				raw, chunk, gotErr, wantErr)
		}
		if gotErr != nil {
			return
		}
		if !reflect.DeepEqual(got, want) {
			t.Fatalf("Decode(%q, chunk %d) = %#v, std = %#v",
				raw, chunk, got, want)
		}
		var extra any
		if err := dec.Decode(&extra); !errors.Is(err, io.EOF) {
			t.Fatalf("Decode(%q) trailing = %v, want io.EOF", raw, err)
		}
	})
}

func TestDecodeStreamingDecoderChunked(t *testing.T) {
	streams := []string{
		`1 2 3 true false null "x"`,
		`{"a":1} {"b":[1,2]} [{"c":"d"}]`,
		`[{"x":1},{"x":2},{"x":3}]`,
		`[1,2.5,-3,1e2,"s",true,false,null,{"k":[1]},[2,3]]`,
		`{"a":1}` + "\n\t " + `[1,{"b":2},null]`,
	}
	for _, chunk := range []int{1, 2, 3, 5, 7, 11, 17} {
		for _, stream := range streams {
			dec := sjjson.NewDecoder(&odChunkReader{
				data: []byte(stream), chunk: chunk,
			})
			stdDec := stdjson.NewDecoder(strings.NewReader(stream))
			for {
				var got any
				gotErr := dec.Decode(&got)
				var want any
				wantErr := stdDec.Decode(&want)
				if errors.Is(gotErr, io.EOF) && errors.Is(wantErr, io.EOF) {
					break
				}
				if errors.Is(gotErr, io.EOF) != errors.Is(wantErr, io.EOF) ||
					(gotErr == nil) != (wantErr == nil) {
					t.Fatalf("stream %q chunk %d: err=%v std=%v",
						stream, chunk, gotErr, wantErr)
				}
				if gotErr != nil {
					break
				}
				if !reflect.DeepEqual(got, want) {
					t.Fatalf("stream %q chunk %d: got %#v want %#v",
						stream, chunk, got, want)
				}
			}
		}
	}
}

func TestDecodeStreamingSliceTypes(t *testing.T) {
	type elem struct {
		A int    `json:"a"`
		B string `json:"b"`
	}
	inputs := []string{
		`[{"a":1,"b":"x"},{"a":2,"b":"y"}]`,
		`[1,2,3,4,5,6]`,
		`[]`,
	}
	for _, chunk := range []int{1, 3, 7, 17} {
		for _, in := range inputs {
			var got []elem
			var want []elem
			if strings.HasPrefix(in, `[{"`) {
				dec := sjjson.NewDecoder(&odChunkReader{
					data: []byte(in), chunk: chunk,
				})
				if err := dec.Decode(&got); err != nil {
					t.Fatalf("decode %q chunk %d: %v", in, chunk, err)
				}
				if err := stdjson.Unmarshal([]byte(in), &want); err != nil {
					t.Fatal(err)
				}
				if !reflect.DeepEqual(got, want) {
					t.Fatalf("decode %q chunk %d = %#v, want %#v",
						in, chunk, got, want)
				}
				continue
			}
			var gotInts []int
			var wantInts []int
			dec := sjjson.NewDecoder(&odChunkReader{
				data: []byte(in), chunk: chunk,
			})
			if err := dec.Decode(&gotInts); err != nil {
				t.Fatalf("decode ints %q chunk %d: %v", in, chunk, err)
			}
			if err := stdjson.Unmarshal([]byte(in), &wantInts); err != nil {
				t.Fatal(err)
			}
			if !reflect.DeepEqual(gotInts, wantInts) {
				t.Fatalf("decode ints %q chunk %d = %#v, want %#v",
					in, chunk, gotInts, wantInts)
			}
		}
	}
}
