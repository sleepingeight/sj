package decode_test

import (
	"encoding/base64"
	stdjson "encoding/json"
	"errors"
	"io"
	"reflect"
	"strings"
	"testing"

	sjjson "github.com/sleepingeight/sj/json"
)

// decodeChunkReader supplies its input in fixed-size reads. The decoders then
// see element and buffer boundaries inside byte-slice tokens.
type decodeChunkReader struct {
	data []byte
	n    int
}

func (r *decodeChunkReader) Read(p []byte) (int, error) {
	if len(r.data) == 0 {
		return 0, io.EOF
	}
	n := min(len(r.data), r.n, len(p))
	copy(p, r.data[:n])
	r.data = r.data[n:]
	return n, nil
}

type byteNamed []byte

type byteElem uint8

type byteNamedElem []byteElem

type byteField struct {
	S []byte    `json:"s"`
	N byteNamed `json:"n"`
}

type byteNested struct {
	Inner byteField `json:"inner"`
	I     int       `json:"i"`
}

type byteRows struct {
	Rows []byteField `json:"rows"`
}

func byteCaseTarget(name string) func() any {
	switch name {
	case "slice":
		return func() any { return new([]byte) }
	case "named":
		return func() any { return new(byteNamed) }
	case "namedElem":
		return func() any { return new(byteNamedElem) }
	case "field":
		return func() any { return new(byteField) }
	case "nested":
		return func() any { return new(byteNested) }
	case "map":
		return func() any { return new(map[string][]byte) }
	case "sliceOfSlice":
		return func() any { return new([][]byte) }
	case "rows":
		return func() any { return new(byteRows) }
	case "ptrField":
		return func() any { return new(struct{ P *[]byte }) }
	default:
		panic("unknown target " + name)
	}
}

func byteDecodeScenario(
	decode func([]byte, any) error,
	name, input string,
) (string, any, error) {
	target := byteCaseTarget(name)()
	err := decode([]byte(input), target)
	switch name {
	case "map":
		return name, derefMap(target), err
	case "sliceOfSlice":
		return name, derefSlice(target), err
	default:
		return name, reflect.ValueOf(target).Elem().Interface(), err
	}
}

func derefMap(p any) any {
	v := reflect.ValueOf(p).Elem()
	if v.IsNil() {
		return nil
	}
	out := map[string][]byte{}
	for _, k := range v.MapKeys() {
		out[k.String()] = v.MapIndex(k).Bytes()
	}
	return out
}

func derefSlice(p any) any {
	v := reflect.ValueOf(p).Elem()
	if v.IsNil() {
		return nil
	}
	out := make([][]byte, v.Len())
	for i := range v.Len() {
		out[i] = v.Index(i).Bytes()
	}
	return out
}

// normalizeByteValue changes named byte slices and slices of named bytes to
// plain []byte. Values from both libraries then compare by content. A nil
// slice stays nil and an empty non-nil slice stays non-nil.
func normalizeByteValue(v any) any {
	return normalizeByteReflect(reflect.ValueOf(v))
}

func normalizeByteReflect(rv reflect.Value) any {
	if !rv.IsValid() {
		return nil
	}
	switch rv.Kind() {
	case reflect.Slice:
		if rv.IsNil() {
			return nil
		}
		if rv.Type().Elem().Kind() == reflect.Uint8 {
			b := make([]byte, rv.Len())
			for i := range rv.Len() {
				b[i] = byte(rv.Index(i).Uint())
			}
			return b
		}
		if rv.Type().Elem().Kind() == reflect.Struct {
			out := make([]any, rv.Len())
			for i := range rv.Len() {
				out[i] = normalizeByteStruct(rv.Index(i))
			}
			return out
		}
		return rv.Interface()
	case reflect.Map:
		if rv.IsNil() {
			return nil
		}
		out := map[string]any{}
		for _, k := range rv.MapKeys() {
			out[k.String()] = normalizeByteReflect(rv.MapIndex(k))
		}
		return out
	case reflect.Struct:
		return normalizeByteStruct(rv)
	case reflect.Pointer:
		if rv.IsNil() {
			return nil
		}
		return normalizeByteReflect(rv.Elem())
	}
	return rv.Interface()
}

func normalizeByteStruct(rv reflect.Value) any {
	out := map[string]any{}
	t := rv.Type()
	for i := range rv.NumField() {
		f := t.Field(i)
		out[f.Name] = normalizeByteReflect(rv.Field(i))
	}
	return out
}

func TestByteSliceMatchesStdlib(t *testing.T) {
	inputs := []string{
		`""`,
		`"aGVsbG8="`,
		`"aGVsbG8"`,
		`"aGVsbG8=="`,
		`"!!!"`,
		`"aGVsbG8=\r\n"`,
		`"aGVs bG8="`,
		`"SGVsbG8gV29ybGQ="`,
		`null`,
		`[]`,
		`[104,105]`,
		`[null,1]`,
		`[0,255]`,
		`[-1]`,
		`[1.5]`,
		`["x"]`,
		`[true]`,
		`[null]`,
		`123`,
		`true`,
		`{}`,
		`[1,]`,
	}
	targets := []string{
		"slice", "named", "namedElem", "field", "nested", "map", "sliceOfSlice", "rows",
	}
	for _, target := range targets {
		for _, input := range inputs {
			t.Run(target+"/"+input, func(t *testing.T) {
				_, stdVal, stdErr := byteDecodeScenario(stdjson.Unmarshal, target, input)
				_, sjVal, sjErr := byteDecodeScenario(sjjson.Unmarshal, target, input)
				if (stdErr == nil) != (sjErr == nil) {
					t.Fatalf("error mismatch: std=%v sj=%v", stdErr, sjErr)
				}
				if stdErr == nil {
					got := normalizeByteValue(sjVal)
					want := normalizeByteValue(stdVal)
					if !reflect.DeepEqual(got, want) {
						t.Fatalf("value = %#v, want %#v", got, want)
					}
					return
				}
				stdTE, stdIsTE := errors.AsType[*stdjson.UnmarshalTypeError](stdErr)
				sjTE, sjIsTE := errors.AsType[*sjjson.UnmarshalTypeError](sjErr)
				if stdIsTE != sjIsTE {
					t.Fatalf("error class mismatch: std=%T %v sj=%T %v",
						stdErr, stdErr, sjErr, sjErr)
				}
				_, stdIsSyn := errors.AsType[*stdjson.SyntaxError](stdErr)
				_, sjIsSyn := errors.AsType[*sjjson.SyntaxError](sjErr)
				if stdIsSyn != sjIsSyn {
					t.Fatalf("syntax class mismatch: std=%T %v sj=%T %v",
						stdErr, stdErr, sjErr, sjErr)
				}
				var stdCorrupt, sjCorrupt base64.CorruptInputError
				stdHas := errors.As(stdErr, &stdCorrupt)
				sjHas := errors.As(sjErr, &sjCorrupt)
				if stdHas != sjHas {
					t.Fatalf("corrupt class: std=%v sj=%v", stdErr, sjErr)
				}
				if stdHas {
					if !stdIsTE || !sjIsTE {
						t.Fatalf("base64 error is not UTE: std=%T sj=%T", stdErr, sjErr)
					}
					if sjTE.Value != stdTE.Value || sjTE.Type != stdTE.Type ||
						sjTE.Offset != stdTE.Offset {
						t.Fatalf("UTE = {%q %v %d}, want {%q %v %d} (std=%v sj=%v)",
							sjTE.Value, sjTE.Type, sjTE.Offset,
							stdTE.Value, stdTE.Type, stdTE.Offset,
							stdErr, sjErr)
					}
					if sjCorrupt != stdCorrupt {
						t.Fatalf("corrupt offset = %d, want %d", sjCorrupt, stdCorrupt)
					}
					if stdTE.Struct == "" && stdTE.Field == "" &&
						sjTE.Error() != stdTE.Error() {
						t.Fatalf("UTE text = %q, want %q", sjTE.Error(), stdTE.Error())
					}
				}
			})
		}
	}
}

func TestByteSliceDecoderMatchesStdlib(t *testing.T) {
	inputs := []string{
		`"aGVsbG8="`,
		`"!!!"`,
		`[104,105]`,
		`{"s":"aGVsbG8="}`,
		`{"s":"!!!"}`,
		`{"s":[104,105]}`,
		`null`,
	}
	for _, input := range inputs {
		for _, chunk := range []int{1, 3, 64} {
			target := "slice"
			if strings.HasPrefix(input, "{") {
				target = "field"
			}
			newTarget := byteCaseTarget(target)
			stdTarget, sjTarget := newTarget(), newTarget()
			stdErr := stdjson.NewDecoder(strings.NewReader(input)).Decode(stdTarget)
			sjErr := sjjson.NewDecoder(&decodeChunkReader{data: []byte(input), n: chunk}).
				Decode(sjTarget)
			if (stdErr == nil) != (sjErr == nil) {
				t.Fatalf("%q chunk=%d: std=%v sj=%v", input, chunk, stdErr, sjErr)
			}
			if stdErr == nil {
				if !reflect.DeepEqual(
					normalizeByteValue(sjTarget),
					normalizeByteValue(stdTarget),
				) {
					t.Fatalf("%q chunk=%d: got %#v want %#v",
						input, chunk, normalizeByteValue(sjTarget),
						normalizeByteValue(stdTarget))
				}
				continue
			}
			stdTE, stdIsTE := errors.AsType[*stdjson.UnmarshalTypeError](stdErr)
			sjTE, sjIsTE := errors.AsType[*sjjson.UnmarshalTypeError](sjErr)
			if stdIsTE != sjIsTE {
				t.Fatalf("%q: error class std=%T %v sj=%T %v", input, stdErr, stdErr, sjErr, sjErr)
			}
			if stdIsTE && (sjTE.Value != stdTE.Value ||
				sjTE.Type != stdTE.Type || sjTE.Offset != stdTE.Offset) {
				t.Fatalf("%q: UTE got {%q %v %d} want {%q %v %d}",
					input, sjTE.Value, sjTE.Type, sjTE.Offset,
					stdTE.Value, stdTE.Type, stdTE.Offset)
			}
		}
	}
}
