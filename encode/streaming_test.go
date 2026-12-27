package encode

import (
	"bytes"
	"encoding/json"
	"errors"
	"io"
	"reflect"
	"runtime"
	"strings"
	"testing"
	"time"
)

type streamMarshaler struct {
	V int
}

func (streamMarshaler) MarshalJSON() ([]byte, error) {
	return []byte(`{"hooked":true}`), nil
}

type streamPtrMarshaler struct {
	V int
}

func (*streamPtrMarshaler) MarshalJSON() ([]byte, error) {
	return []byte(`{"ptr":true}`), nil
}

type streamText string

func (s streamText) MarshalText() ([]byte, error) {
	return []byte("text:" + string(s)), nil
}

type streamTagged struct {
	Name   string  `json:"name"`
	Quoted int     `json:"quoted,string"`
	Float  float64 `json:"float,string"`
	Text   string  `json:"text,string"`
	Omit   string  `json:"omit,omitempty"`
	Hidden int     `json:"-"`
	Plain  bool
}

type streamChild struct {
	ID    int    `json:"id"`
	Label string `json:"label"`
}

type streamHookFail struct{}

func (streamHookFail) MarshalJSON() ([]byte, error) {
	return nil, errStreamHook
}

var errStreamHook = errors.New("stream hook failure")

func streamTestValues() []any {
	child := streamChild{ID: 7, Label: "x"}
	return []any{
		nil,
		true,
		false,
		int(42),
		int8(-3),
		uint64(18446744073709551615),
		float64(1.25),
		float32(-2.5),
		"plain",
		"esc\"\\\n\t\u2028",
		[]byte(`a"b`),
		[]byte(nil),
		[]byte{},
		[]int{1, 2, 3},
		[]int8{-1, 2},
		[]uint16{65535, 0},
		[]float64{1.5, -0.25},
		[]string{"a", "b"},
		[]bool{true, false},
		[3]int{4, 5, 6},
		&child,
		(*streamChild)(nil),
		any("iface"),
		any(child),
		[]streamChild{child, {ID: 8, Label: "y"}},
		streamTagged{
			Name:   "n",
			Quoted: 12,
			Float:  3.5,
			Text:   "t,\"x\"",
			Plain:  true,
		},
		streamTagged{Name: "empty"},
		streamMarshaler{V: 1},
		&streamPtrMarshaler{V: 2},
		streamText("abc"),
		time.Date(2024, 1, 2, 3, 4, 5, 0, time.UTC),
		RawMessage(`{"raw":[1,2]}`),
		RawString(`"rawstring"`),
		map[string]int{"k": 1},
	}
}

func TestEncoderMatchesMarshal(t *testing.T) {
	for i, v := range streamTestValues() {
		want, err := Marshal(v)
		if err != nil {
			t.Fatalf("case %d: Marshal: %v", i, err)
		}
		var buf bytes.Buffer
		enc := NewEncoder(&buf)
		if err := enc.Encode(v); err != nil {
			t.Fatalf("case %d: Encode: %v", i, err)
		}
		if !bytes.Equal(buf.Bytes(), want) {
			t.Errorf("case %d: Encode = %s, want %s", i, buf.Bytes(), want)
		}
	}
}

func TestEncoderMapSemantics(t *testing.T) {
	v := map[string]int{"a": 1, "b": 2, "c": 3}
	var buf bytes.Buffer
	if err := NewEncoder(&buf).Encode(v); err != nil {
		t.Fatalf("Encode: %v", err)
	}
	var got map[string]int
	if err := json.Unmarshal(buf.Bytes(), &got); err != nil {
		t.Fatalf("Unmarshal: %v", err)
	}
	if !reflect.DeepEqual(got, v) {
		t.Errorf("decoded map = %v, want %v", got, v)
	}
}

type chunkRecorder struct {
	writes   int
	maxWrite int
	total    int
	backing  bytes.Buffer
}

func (w *chunkRecorder) Write(p []byte) (int, error) {
	w.writes++
	if len(p) > w.maxWrite {
		w.maxWrite = len(p)
	}
	w.total += len(p)
	return w.backing.Write(p)
}

func TestEncoderStreamsLargeContainers(t *testing.T) {
	in := make([]struct{}, 200000)
	want, err := Marshal(&in)
	if err != nil {
		t.Fatalf("Marshal: %v", err)
	}
	rec := new(chunkRecorder)
	if err := NewEncoder(rec).Encode(&in); err != nil {
		t.Fatalf("Encode: %v", err)
	}
	if rec.writes < 2 {
		t.Errorf("writes = %d, want multiple chunks", rec.writes)
	}
	if rec.maxWrite > streamBufferSize {
		t.Errorf("max write = %d, want <= %d", rec.maxWrite, streamBufferSize)
	}
	if !bytes.Equal(rec.backing.Bytes(), want) {
		t.Errorf("streamed output differs from Marshal")
	}
}

func TestEncoderStreamsDeepContainers(t *testing.T) {
	type leaf struct {
		S string
		I int
	}
	type node struct {
		Children []leaf
		Next     *node
	}
	root := &node{Children: make([]leaf, 5000)}
	for i := range root.Children {
		root.Children[i] = leaf{S: strings.Repeat("a", 20), I: i}
	}
	want, err := Marshal(root)
	if err != nil {
		t.Fatalf("Marshal: %v", err)
	}
	var buf bytes.Buffer
	if err := NewEncoder(&buf).Encode(root); err != nil {
		t.Fatalf("Encode: %v", err)
	}
	if buf.Len() <= streamBufferSize {
		t.Fatalf("test value too small: %d bytes", buf.Len())
	}
	if !bytes.Equal(buf.Bytes(), want) {
		t.Errorf("streamed output differs from Marshal")
	}
}

func TestEncoderReuse(t *testing.T) {
	var buf bytes.Buffer
	enc := NewEncoder(&buf)
	for i := range 3 {
		if err := enc.Encode([]int{i, i + 1}); err != nil {
			t.Fatalf("Encode %d: %v", i, err)
		}
	}
	want := "[0,1][1,2][2,3]"
	if buf.String() != want {
		t.Errorf("output = %q, want %q", buf.String(), want)
	}
	capBefore := cap(enc.buf)
	if err := enc.Encode(streamChild{ID: 1, Label: "z"}); err != nil {
		t.Fatalf("Encode after reuse: %v", err)
	}
	if cap(enc.buf) > capBefore*2+streamBufferSize {
		t.Errorf("encoder buffer grew unexpectedly: %d -> %d", capBefore, cap(enc.buf))
	}
}

type failWriter struct {
	okWrites int
	err      error
}

func (w *failWriter) Write(p []byte) (int, error) {
	if w.okWrites <= 0 {
		return 0, w.err
	}
	w.okWrites--
	return len(p), nil
}

type zeroWriter struct{}

func (zeroWriter) Write([]byte) (int, error) { return 0, nil }

func TestEncoderErrorPropagation(t *testing.T) {
	wantErr := errors.New("write failed")
	in := make([]struct{}, 200000)
	err := NewEncoder(&failWriter{err: wantErr}).Encode(&in)
	if !errors.Is(err, wantErr) {
		t.Fatalf("Encode error = %v, want %v", err, wantErr)
	}
	if err := NewEncoder(&failWriter{err: wantErr}).Encode(nil); !errors.Is(err, wantErr) {
		t.Fatalf("nil Encode error = %v, want %v", err, wantErr)
	}
	if err := NewEncoder(zeroWriter{}).Encode(1); !errors.Is(err, io.ErrShortWrite) {
		t.Fatalf("short write error = %v, want %v", err, io.ErrShortWrite)
	}
	if _, err := Marshal(streamHookFail{}); !errors.Is(err, errStreamHook) {
		t.Fatalf("Marshal hook error = %v", err)
	}
	var buf bytes.Buffer
	if err := NewEncoder(&buf).Encode(streamHookFail{}); !errors.Is(err, errStreamHook) {
		t.Fatalf("Encode hook error = %v, want %v", err, errStreamHook)
	}
	if err := NewEncoder(&buf).Encode(func() {}); !errors.Is(err, errMarshalIncorrectType) {
		t.Fatalf("unsupported type error = %v, want %v", err, errMarshalIncorrectType)
	}
}

func TestEncoderAllocsBounded(t *testing.T) {
	in := make([]struct{}, 1e6)
	for range 5 {
		runtime.GC()
	}
	var before, after runtime.MemStats
	runtime.ReadMemStats(&before)
	if err := NewEncoder(io.Discard).Encode(&in); err != nil {
		t.Fatalf("Encode: %v", err)
	}
	runtime.ReadMemStats(&after)
	alloc := after.TotalAlloc - before.TotalAlloc
	if alloc >= 1<<16 {
		t.Errorf("allocated %d bytes, want < %d", alloc, 1<<16)
	}
	t.Logf("%d bytes allocated, %d objects", alloc, after.Mallocs-before.Mallocs)
}
