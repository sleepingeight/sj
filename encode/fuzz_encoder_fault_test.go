package encode_test

import (
	"bytes"
	stdjson "encoding/json"
	"errors"
	"io"
	"reflect"
	"testing"

	"pgregory.net/rapid"

	"github.com/sleepingeight/sj/encode"
	sjjson "github.com/sleepingeight/sj/json"
)

type faultEncoder interface {
	Encode(any) error
}

type faultTB interface {
	Fatalf(format string, args ...any)
}

// faultChunkedWriter short-writes to inner by at most max bytes per Write call.
type faultChunkedWriter struct {
	inner io.Writer
	max   int
}

func (w *faultChunkedWriter) Write(p []byte) (int, error) {
	if w.max > 0 && len(p) > w.max {
		p = p[:w.max]
	}
	return w.inner.Write(p)
}

// faultZeroWriter always reports a zero-length write with no error, which
// io.Writer callers must surface as io.ErrShortWrite.
type faultZeroWriter struct{}

func (*faultZeroWriter) Write([]byte) (int, error) { return 0, nil }

type detInner struct {
	Name  string `json:"name"`
	Count int    `json:"count"`
	Flag  bool   `json:"flag"`
}

// detDoc deliberately contains no maps so the encoder output is
// byte-deterministic across calls; this lets the fault tests assert exact
// written prefixes.
type detDoc struct {
	Str      string     `json:"str"`
	Int      int64      `json:"int"`
	Uint     uint64     `json:"uint"`
	Float    float64    `json:"float"`
	Bool     bool       `json:"bool"`
	Ptr      *int       `json:"ptr"`
	Slice    []int      `json:"slice"`
	Nest     [][]string `json:"nest"`
	Inner    detInner   `json:"inner"`
	InnerPtr *detInner  `json:"inner_ptr"`
	Arr      [3]float64 `json:"arr"`
}

func detInnerGen() *rapid.Generator[detInner] {
	return rapid.Custom(func(t *rapid.T) detInner {
		return detInner{
			Name:  rtShortStringGen().Draw(t, "inner_name"),
			Count: rapid.Int().Draw(t, "inner_count"),
			Flag:  rapid.Bool().Draw(t, "inner_flag"),
		}
	})
}

func detDocGen() *rapid.Generator[detDoc] {
	return rapid.Custom(func(t *rapid.T) detDoc {
		nest := rapid.SliceOfN(
			rapid.SliceOfN(rtShortStringGen(), 1, 2), 1, 3,
		).Draw(t, "nest")
		return detDoc{
			Str:      rtStringGen().Draw(t, "str"),
			Int:      rapid.Int64().Draw(t, "int"),
			Uint:     rapid.Uint64().Draw(t, "uint"),
			Float:    rtFloatGen().Draw(t, "float"),
			Bool:     rapid.Bool().Draw(t, "bool"),
			Ptr:      rapid.Ptr(rapid.Int(), true).Draw(t, "ptr"),
			Slice:    rapid.SliceOfN(rapid.Int(), 1, 5).Draw(t, "slice"),
			Nest:     nest,
			Inner:    detInnerGen().Draw(t, "inner"),
			InnerPtr: rapid.Ptr(detInnerGen(), true).Draw(t, "inner_ptr"),
			Arr: [3]float64{
				rtFloatGen().Draw(t, "arr0"),
				rtFloatGen().Draw(t, "arr1"),
				rtFloatGen().Draw(t, "arr2"),
			},
		}
	})
}

func detValueGen() *rapid.Generator[any] {
	return rapid.OneOf(
		rapid.Map(detDocGen(), func(v detDoc) any { return v }),
		rapid.Map(rapid.SliceOfN(rtFloatGen(), 1, 6), func(v []float64) any { return v }),
		rapid.Map(rapid.SliceOfN(rtShortStringGen(), 1, 5), func(v []string) any { return v }),
		rapid.Map(detInnerGen(), func(v detInner) any { return v }),
		rapid.Map(rtStringGen(), func(v string) any { return v }),
		rapid.Map(rapid.Int64(), func(v int64) any { return v }),
	)
}

func detCheckEncodedOutput(t faultTB, name string, got, want []byte) {
	if !bytes.Equal(got, want) {
		t.Fatalf("%s: output %q, want %q", name, got, want)
	}
}

// runEncoderFaultCase checks chunked output, sink failures at every byte
// offset, and the zero-length-write case for both encode.Encoder and the
// json.Encoder facade. v must be byte-deterministic.
func runEncoderFaultCase(t *rapid.T, v any, ref []byte) {
	for _, tc := range []struct {
		name   string
		newEnc func(io.Writer) faultEncoder
		full   []byte
	}{
		{"encode", func(w io.Writer) faultEncoder { return encode.NewEncoder(w) }, ref},
		{
			"json",
			func(w io.Writer) faultEncoder { return sjjson.NewEncoder(w) },
			append(append([]byte(nil), ref...), '\n'),
		},
	} {
		// Chunked healthy writer: exact output.
		chunk := rapid.IntRange(1, 11).Draw(t, "chunk")
		var sink bytes.Buffer
		cw := &faultChunkedWriter{inner: &sink, max: chunk}
		if err := tc.newEnc(cw).Encode(v); err != nil {
			t.Fatalf("%s chunk=%d: Encode: %v", tc.name, chunk, err)
		}
		detCheckEncodedOutput(t, tc.name+" healthy", sink.Bytes(), tc.full)

		// Writer that accepts failAfter bytes and then returns an error.
		failAfter := rapid.IntRange(0, len(tc.full)+2).Draw(t, "fail_after")
		sentinel := errors.New("sink failed")
		fw := &rtFailWriter{failAfter: failAfter, err: sentinel}
		encErr := tc.newEnc(&faultChunkedWriter{inner: fw, max: chunk}).Encode(v)
		if failAfter < len(tc.full) {
			if !errors.Is(encErr, sentinel) {
				t.Fatalf("%s chunk=%d failAfter=%d len=%d: err=%v, want %v",
					tc.name, chunk, failAfter, len(tc.full), encErr, sentinel)
			}
			detCheckEncodedOutput(t, tc.name+" partial",
				fw.buf.Bytes(), tc.full[:failAfter])
		} else {
			if encErr != nil {
				t.Fatalf("%s chunk=%d failAfter=%d len=%d: err=%v, want nil",
					tc.name, chunk, failAfter, len(tc.full), encErr)
			}
			detCheckEncodedOutput(t, tc.name+" complete", fw.buf.Bytes(), tc.full)
		}

		// The encoder must report zero-length writes as io.ErrShortWrite.
		if err := tc.newEnc(&faultZeroWriter{}).Encode(v); !errors.Is(err, io.ErrShortWrite) {
			t.Fatalf("%s zero writer: err=%v, want io.ErrShortWrite", tc.name, err)
		}
	}
}

func TestStreamEncoderFaultRapid(t *testing.T) {
	rapid.Check(t, func(t *rapid.T) {
		v := detValueGen().Draw(t, "value")
		ref, err := sjjson.Marshal(v)
		if err != nil {
			t.Fatalf("Marshal: %v", err)
		}
		runEncoderFaultCase(t, v, ref)
	})
}

func FuzzStreamEncoderFailure(f *testing.F) {
	f.Add([]byte("{}"))
	f.Add([]byte(`{"a":[1,2,3],"b":"text"}`))
	f.Add([]byte(`"abc"`))
	f.Fuzz(rapid.MakeFuzz(func(t *rapid.T) {
		v := detValueGen().Draw(t, "value")
		ref, err := sjjson.Marshal(v)
		if err != nil {
			t.Fatalf("Marshal: %v", err)
		}
		runEncoderFaultCase(t, v, ref)
	}))
}

// runMapEncoderCase covers values whose encoded form contains maps. Map key
// order varies between calls, so it compares output semantically and checks
// only failure presence and written byte counts for sinks.
func runMapEncoderCase(t *rapid.T, v any) {
	ref, err := sjjson.Marshal(v)
	if err != nil {
		t.Fatalf("Marshal: %v", err)
	}
	chunk := rapid.IntRange(1, 11).Draw(t, "chunk")
	for _, tc := range []struct {
		name   string
		newEnc func(io.Writer) faultEncoder
		suffix int
	}{
		{"encode", func(w io.Writer) faultEncoder { return encode.NewEncoder(w) }, 0},
		{"json", func(w io.Writer) faultEncoder { return sjjson.NewEncoder(w) }, 1},
	} {
		var sink bytes.Buffer
		if err := tc.newEnc(&faultChunkedWriter{inner: &sink, max: chunk}).Encode(v); err != nil {
			t.Fatalf("%s map chunk=%d: Encode: %v", tc.name, chunk, err)
		}
		got := sink.Bytes()
		want := append(append([]byte(nil), ref...), make([]byte, tc.suffix)...)
		if tc.suffix == 1 {
			want[len(want)-1] = '\n'
		}
		if len(got) != len(want) {
			t.Fatalf("%s map chunk=%d: len=%d, want %d", tc.name, chunk, len(got), len(want))
		}
		var g, w any
		if err := stdjson.Unmarshal(got, &g); err != nil {
			t.Fatalf("%s map: decode output %q: %v", tc.name, got, err)
		}
		if err := stdjson.Unmarshal(want, &w); err != nil {
			t.Fatalf("%s map: decode reference %q: %v", tc.name, want, err)
		}
		if !reflect.DeepEqual(g, w) {
			t.Fatalf("%s map: output %s != reference %s", tc.name, got, want)
		}

		full := len(ref) + tc.suffix
		failAfter := rapid.IntRange(0, full+2).Draw(t, "fail_after")
		sentinel := errors.New("map sink failed")
		fw := &rtFailWriter{failAfter: failAfter, err: sentinel}
		encErr := tc.newEnc(&faultChunkedWriter{inner: fw, max: chunk}).Encode(v)
		if failAfter < full {
			if !errors.Is(encErr, sentinel) {
				t.Fatalf("%s map failAfter=%d full=%d: err=%v, want %v",
					tc.name, failAfter, full, encErr, sentinel)
			}
		} else if encErr != nil {
			t.Fatalf("%s map failAfter=%d full=%d: err=%v, want nil",
				tc.name, failAfter, full, encErr)
		}
		wantWritten := min(failAfter, full)
		if fw.buf.Len() != wantWritten {
			t.Fatalf("%s map failAfter=%d full=%d: wrote %d bytes, want %d",
				tc.name, failAfter, full, fw.buf.Len(), wantWritten)
		}
	}
}

func TestStreamEncoderMapChunkRapid(t *testing.T) {
	rapid.Check(t, func(t *rapid.T) {
		switch rapid.IntRange(0, 2).Draw(t, "kind") {
		case 0:
			runMapEncoderCase(t, rtDocGen().Draw(t, "doc"))
		case 1:
			runMapEncoderCase(
				t,
				rapid.MapOfN(rtShortStringGen(), rapid.Int(), 1, 5).Draw(t, "map"),
			)
		case 2:
			runMapEncoderCase(t, rapid.SliceOfN(rtShortStringGen(), 1, 5).Draw(t, "slice"))
		}
	})
}

// faultFlakyWriter fails exactly the first Write call, then behaves normally.
type faultFlakyWriter struct {
	buf       bytes.Buffer
	failsLeft int
	err       error
}

func (w *faultFlakyWriter) Write(p []byte) (int, error) {
	if w.failsLeft > 0 {
		w.failsLeft--
		return 0, w.err
	}
	return w.buf.Write(p)
}

func TestEncoderRecoversAfterWriteError(t *testing.T) {
	// A struct keeps the field order constant. The encoder follows Go map
	// order, so the iteration order of a map can change between calls.
	value := struct {
		A []int  `json:"a"`
		B string `json:"b"`
	}{A: []int{1, 2, 3}, B: "text"}
	want, err := encode.Marshal(value)
	if err != nil {
		t.Fatalf("encode.Marshal: %v", err)
	}
	sentinel := errors.New("transient write failure")

	fw := &faultFlakyWriter{failsLeft: 1, err: sentinel}
	enc := encode.NewEncoder(fw)
	if err := enc.Encode(value); !errors.Is(err, sentinel) {
		t.Fatalf("first Encode: err=%v, want %v", err, sentinel)
	}
	if err := enc.Encode(value); err != nil {
		t.Fatalf("second Encode: %v", err)
	}
	detCheckEncodedOutput(t, "encoder recovery", fw.buf.Bytes(), want)

	fw2 := &faultFlakyWriter{failsLeft: 1, err: sentinel}
	jen := sjjson.NewEncoder(fw2)
	if err := jen.Encode(value); !errors.Is(err, sentinel) {
		t.Fatalf("json first Encode: err=%v, want %v", err, sentinel)
	}
	if err := jen.Encode(value); err != nil {
		t.Fatalf("json second Encode: %v", err)
	}
	wantNL := append(append([]byte(nil), want...), '\n')
	detCheckEncodedOutput(t, "json recovery", fw2.buf.Bytes(), wantNL)
}
