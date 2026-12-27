package decode

import (
	"bytes"
	"encoding/json"
	"errors"
	"io"
	"reflect"
	"runtime"
	"strconv"
	"strings"
	"testing"
)

// chunkReader returns at most n bytes per Read. It optionally returns a read
// error after it delivers all data.
type chunkReader struct {
	data []byte
	n    int
	pos  int
	err  error
}

func (r *chunkReader) Read(p []byte) (int, error) {
	if r.pos >= len(r.data) {
		if r.err != nil {
			return 0, r.err
		}
		return 0, io.EOF
	}
	limit := min(max(r.n, 0), len(p))
	if limit > len(r.data)-r.pos {
		limit = min(len(r.data)-r.pos, len(p))
	}
	n := copy(p[:limit], r.data[r.pos:])
	r.pos += n
	if r.pos >= len(r.data) && r.err != nil {
		return n, r.err
	}
	return n, nil
}

type streamElem struct {
	ID    int    `json:"id"`
	Name  string `json:"name"`
	Score int64  `json:"score"`
	Tags  []int  `json:"tags"`
}

type streamUnmarshaler struct {
	Got string
}

func (u *streamUnmarshaler) UnmarshalJSON(b []byte) error {
	u.Got = string(b)
	return nil
}

func TestDecoderMatchesUnmarshalJSON(t *testing.T) {
	inputs := []string{
		`null`,
		`true`,
		`123`,
		`-4.5e2`,
		`"hello"`,
		`{"a":1,"b":[1,2]}`,
		`[1,2,3]`,
		`[]`,
		`[{"id":1,"name":"a","score":5,"tags":[1]},"bad"]`,
		` [1, 2] `,
		`[[1],[2,3]]`,
	}
	targets := []func() any{
		func() any { return new(int) },
		func() any { return new(float64) },
		func() any { return new(string) },
		func() any { return new(bool) },
		func() any { return new(any) },
		func() any { return new(map[string]int) },
		func() any { return new([]int) },
		func() any { return new([]streamElem) },
		func() any { return new([]any) },
		func() any { return new([]map[string]any) },
		func() any { return new([]RawMessage) },
		func() any { return new([]string) },
		func() any { return new(RawMessage) },
		func() any { return new(streamUnmarshaler) },
	}
	for i, in := range inputs {
		for j, mk := range targets {
			gotT := mk()
			gotErr := NewDecoder(strings.NewReader(in)).Decode(gotT)
			gotT2 := mk()
			gotErr2 := UnmarshalJSON([]byte(in), gotT2)
			if (gotErr == nil) != (gotErr2 == nil) {
				t.Fatalf("case %d/%d: Decode err = %v, UnmarshalJSON err = %v",
					i, j, gotErr, gotErr2)
			}
			if gotErr != nil {
				continue
			}
			if !reflect.DeepEqual(reflect.ValueOf(gotT).Elem().Interface(),
				reflect.ValueOf(gotT2).Elem().Interface()) {
				t.Errorf("case %d/%d: Decode = %#v, UnmarshalJSON = %#v",
					i, j, reflect.ValueOf(gotT).Elem().Interface(),
					reflect.ValueOf(gotT2).Elem().Interface())
			}
		}
	}
}

func TestDecoderChunkBoundaries(t *testing.T) {
	body := `[` + strings.Repeat(`{"id":1,"name":"hello \"world\"","score":7,"tags":[1,2]},`, 200) +
		`{"id":2,"name":"z","score":-1,"tags":[]}]`
	wantJSON := []byte(body)
	var want []streamElem
	if err := json.Unmarshal(wantJSON, &want); err != nil {
		t.Fatal(err)
	}
	for _, size := range []int{1, 2, 3, 5, 7, 16, 64, 4096} {
		var got []streamElem
		dec := NewDecoder(&chunkReader{data: wantJSON, n: size})
		if err := dec.Decode(&got); err != nil {
			t.Fatalf("chunk %d: %v", size, err)
		}
		if !reflect.DeepEqual(got, want) {
			t.Fatalf("chunk %d: decoded mismatch", size)
		}
		if err := dec.Decode(&got); err != io.EOF {
			t.Fatalf("chunk %d: second Decode = %v, want io.EOF", size, err)
		}
	}
	// Top-level object split across chunks falls back to whole-value decode.
	obj := []byte(`{"a":[1,{"b":"str with \" quote"}],"c":true}`)
	for _, size := range []int{1, 2, 3, 11} {
		var got, ref map[string]any
		if err := NewDecoder(&chunkReader{data: obj, n: size}).Decode(&got); err != nil {
			t.Fatalf("object chunk %d: %v", size, err)
		}
		if err := json.Unmarshal(obj, &ref); err != nil {
			t.Fatal(err)
		}
		if !reflect.DeepEqual(got, ref) {
			t.Fatalf("object chunk %d: got %#v want %#v", size, got, ref)
		}
	}
}

func TestDecoderStreamsMultipleValues(t *testing.T) {
	in := ` [1,2] {"a":1} "x" [3] `
	dec := NewDecoder(strings.NewReader(in))
	var a []int
	if err := dec.Decode(&a); err != nil || !reflect.DeepEqual(a, []int{1, 2}) {
		t.Fatalf("first: %v %v", a, err)
	}
	var m map[string]int
	if err := dec.Decode(&m); err != nil || m["a"] != 1 {
		t.Fatalf("second: %v %v", m, err)
	}
	var s string
	if err := dec.Decode(&s); err != nil || s != "x" {
		t.Fatalf("third: %q %v", s, err)
	}
	var b []int
	if err := dec.Decode(&b); err != nil || !reflect.DeepEqual(b, []int{3}) {
		t.Fatalf("fourth: %v %v", b, err)
	}
	if err := dec.Decode(&b); err != io.EOF {
		t.Fatalf("end: %v, want io.EOF", err)
	}
}

func TestDecoderErrorPropagation(t *testing.T) {
	var v []int
	if err := NewDecoder(strings.NewReader("[1,2")).Decode(&v); err == nil {
		t.Fatal("accepted truncated array")
	}
	var v2 []int
	if err := NewDecoder(strings.NewReader(`[1,"x"]`)).Decode(&v2); err == nil {
		t.Fatal("accepted type error")
	}
	if len(v2) != 1 || v2[0] != 1 {
		t.Errorf("partial slice = %v, want [1]", v2)
	}
	boom := errors.New("boom")
	var v3 []int
	dec := NewDecoder(&chunkReader{data: []byte("[1,2]"), n: 2, err: boom})
	if err := dec.Decode(&v3); err != nil || len(v3) != 2 {
		t.Fatalf("trailing reader error: %v %v", v3, err)
	}
	if err := dec.Decode(&v3); err != boom {
		t.Fatalf("next Decode = %v, want boom", err)
	}
	var v4 []int
	trunc := &chunkReader{data: []byte("[1,2"), n: 2, err: boom}
	if err := NewDecoder(trunc).Decode(&v4); err != boom {
		t.Fatalf("truncated read error = %v, want boom", err)
	}
	var nilPtr *int
	if err := NewDecoder(strings.NewReader("1")).Decode(nilPtr); err == nil {
		t.Fatal("accepted nil pointer")
	}
	if err := NewDecoder(strings.NewReader("1")).Decode(5); err == nil {
		t.Fatal("accepted non-pointer")
	}
	if err := NewDecoder(nil).Decode(new(int)); err == nil {
		t.Fatal("accepted nil reader")
	}
}

func TestDecoderAllocsBounded(t *testing.T) {
	const n = 200000
	var src bytes.Buffer
	src.WriteByte('[')
	for i := range n {
		if i > 0 {
			src.WriteByte(',')
		}
		src.WriteString(`{}`)
	}
	src.WriteByte(']')
	data := src.Bytes()
	r := bytes.NewReader(data)
	var out []struct{}
	runtime.GC()
	var before, after runtime.MemStats
	runtime.ReadMemStats(&before)
	dec := NewDecoder(r)
	if err := dec.Decode(&out); err != nil {
		t.Fatal(err)
	}
	runtime.ReadMemStats(&after)
	if len(out) != n {
		t.Fatalf("decoded %d elements, want %d", len(out), n)
	}
	alloc := after.TotalAlloc - before.TotalAlloc
	if alloc > 1<<16 {
		t.Fatalf("%d bytes allocated for %d-element stream", alloc, n)
	}
	// The input is far larger than the fixed read buffer.
	if len(data) < 10*streamReadSize {
		t.Fatalf("test input too small to prove bounded buffering: %d", len(data))
	}
}

func TestDecoderLargeChunkWindows(t *testing.T) {
	var sb strings.Builder
	sb.WriteByte('[')
	const rows = 5000
	for i := range rows {
		if i > 0 {
			sb.WriteByte(',')
		}
		// Make one element much larger than the scan window. The element then
		// takes the per-element fallback across a chunk boundary.
		name := "x"
		if i == rows/2 {
			name = strings.Repeat(`ab\"`, 12000)
		}
		sb.WriteString(`{"id":`)
		sb.WriteString(strconv.Itoa(i))
		sb.WriteString(`,"name":"`)
		sb.WriteString(name)
		sb.WriteString(`","score":-12,"tags":[1,2,3]}`)
	}
	sb.WriteByte(']')
	data := []byte(sb.String())
	var want []streamElem
	if err := json.Unmarshal(data, &want); err != nil {
		t.Fatal(err)
	}
	for _, size := range []int{7, 4096} {
		var got []streamElem
		dec := NewDecoder(&chunkReader{data: data, n: size})
		if err := dec.Decode(&got); err != nil {
			t.Fatalf("chunk %d: %v", size, err)
		}
		if !reflect.DeepEqual(got, want) {
			t.Fatalf("chunk %d: decoded mismatch", size)
		}
	}
}

func TestDecoderRejectsMalformedElements(t *testing.T) {
	inputs := []string{
		`[{"id":1,}]`,
		`[{"id":1 "name":"x"}]`,
		`[{"id":01}]`,
		`[{"id":1},]`,
	}
	for _, in := range inputs {
		var got []streamElem
		if err := NewDecoder(strings.NewReader(in)).Decode(&got); err == nil {
			t.Errorf("%s: Decode accepted malformed element", in)
		}
	}
}
