package encode_test

import (
	"bytes"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"math"
	"math/big"
	"sort"
	"strconv"
	"strings"
	"testing"

	"pgregory.net/rapid"

	"github.com/sleepingeight/sj/encode"
)

type pbtFataler interface {
	Helper()
	Fatalf(format string, args ...any)
}

func pbtCanonical(t pbtFataler, raw []byte) string {
	t.Helper()
	dec := json.NewDecoder(bytes.NewReader(raw))
	dec.UseNumber()
	var v any
	if err := dec.Decode(&v); err != nil {
		t.Fatalf("invalid JSON %q: %v", raw, err)
	}
	var extra any
	if err := dec.Decode(&extra); !errors.Is(err, io.EOF) {
		t.Fatalf("trailing data in JSON %q", raw)
	}
	var sb strings.Builder
	var write func(any)
	write = func(x any) {
		switch y := x.(type) {
		case nil:
			sb.WriteString("null")
		case bool:
			sb.WriteString(strconv.FormatBool(y))
		case string:
			fmt.Fprintf(&sb, "%q", y)
		case json.Number:
			r, ok := new(big.Rat).SetString(string(y))
			if ok {
				sb.WriteString(r.RatString())
			} else {
				sb.WriteString(string(y))
			}
		case []any:
			sb.WriteByte('[')
			for i, el := range y {
				if i > 0 {
					sb.WriteByte(',')
				}
				write(el)
			}
			sb.WriteByte(']')
		case map[string]any:
			keys := make([]string, 0, len(y))
			for k := range y {
				keys = append(keys, k)
			}
			sort.Strings(keys)
			sb.WriteByte('{')
			for i, k := range keys {
				if i > 0 {
					sb.WriteByte(',')
				}
				fmt.Fprintf(&sb, "%q", k)
				sb.WriteByte(':')
				write(y[k])
			}
			sb.WriteByte('}')
		default:
			fmt.Fprintf(&sb, "?%T", x)
		}
	}
	write(v)
	return sb.String()
}

func pbtEncodeStringGen() *rapid.Generator[string] {
	return rapid.OneOf(
		rapid.String(),
		rapid.SampledFrom([]string{
			"", "a", `"`, `\`, "\n", "\x00", "\x01", "\x1f",
			"é", "😀", "\u2028", "\u2029", "<>&", "/",
			"0123456789abcdef", "0123456789abcdefg",
			"long string with more than sixteen bytes and escapes \" \\ \n",
		}),
	)
}

func pbtEncodeValueGen(depth int) *rapid.Generator[any] {
	scalar := rapid.OneOf(
		rapid.Just[any](nil),
		rapid.Map(rapid.Bool(), func(v bool) any { return v }),
		rapid.Map(rapid.Int64(), func(v int64) any { return v }),
		rapid.Map(rapid.Uint64(), func(v uint64) any { return v }),
		rapid.Map(rapid.Float64Range(-1e12, 1e12), func(v float64) any { return v }),
		rapid.Map(pbtEncodeStringGen(), func(v string) any { return v }),
		rapid.SampledFrom([]any{
			int64(math.MaxInt64), int64(math.MinInt64),
			uint64(math.MaxUint64), 0.0, math.Copysign(0, -1), 1.5,
		}),
	)
	if depth <= 0 {
		return scalar
	}
	child := pbtEncodeValueGen(depth - 1)
	return rapid.OneOf(
		scalar,
		rapid.Map(rapid.SliceOfN(child, 0, 4), func(v []any) any { return v }),
		rapid.Map(
			rapid.MapOfN(pbtEncodeStringGen(), child, 0, 4),
			func(v map[string]any) any { return v },
		),
	)
}

var pbtEncodeValue = pbtEncodeValueGen(3)

func TestPBTEncodeMarshalMatchesEncodingJSON(t *testing.T) {
	rapid.Check(t, func(t *rapid.T) {
		v := pbtEncodeValue.Draw(t, "value")
		want, err := json.Marshal(v)
		if err != nil {
			t.Fatalf("json.Marshal(%#v): %v", v, err)
		}
		got, err := encode.Marshal(v)
		if err != nil {
			t.Fatalf("encode.Marshal(%#v): %v", v, err)
		}
		if cg, cw := pbtCanonical(t, got), pbtCanonical(t, want); cg != cw {
			t.Fatalf("encode.Marshal(%#v) = %q, want semantic %q", v, got, want)
		}

	})
}

func FuzzPBTEncodeMarshal(f *testing.F) {
	f.Add([]byte("{}"))
	f.Add([]byte(`{"key":[1,2,3]}`))
	f.Fuzz(rapid.MakeFuzz(func(t *rapid.T) {
		v := pbtEncodeValue.Draw(t, "value")
		got, err := encode.Marshal(v)
		if err != nil {
			t.Fatalf("encode.Marshal(%#v): %v", v, err)
		}
		want, err := json.Marshal(v)
		if err != nil {
			t.Fatalf("json.Marshal(%#v): %v", v, err)
		}
		if pbtCanonical(t, got) != pbtCanonical(t, want) {
			t.Fatalf("Marshal(%#v) = %q, want %q", v, got, want)
		}
	}))
}

func init() {
	// The code pins the rapid default seed so plain go test runs are
	// deterministic. Explicit -rapid.seed or RAPID_SEED values take precedence.
	if f := flag.Lookup("rapid.seed"); f != nil && f.Value.String() == "0" {
		_ = f.Value.Set("0x534a000000000002")
	}
}
