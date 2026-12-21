package sj_test

import (
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/sleepingeight/sj"
)

func TestPad(t *testing.T) {
	t.Run("copies content and zeroes padding", func(t *testing.T) {
		const input = `{"a":1}`

		padded := sj.Pad(input)
		if len(padded) != len(input)+sj.Padding {
			t.Fatalf("Pad length = %d, want %d", len(padded), len(input)+sj.Padding)
		}
		if got := string(padded[:len(input)]); got != input {
			t.Errorf("Pad content = %q, want %q", got, input)
		}
		for i, b := range padded[len(input):] {
			if b != 0 {
				t.Fatalf("Pad padding byte %d = %d, want 0", i, b)
			}
		}
	})
}

func TestPaddedString(t *testing.T) {
	t.Run("constructors preserve content and padding", func(t *testing.T) {
		const input = `{"a":1}`

		p := sj.NewPaddedString([]byte(input))
		if p.Len() != len(input) || p.String() != input || string(p.Bytes()) != input {
			t.Errorf("PaddedString = len %d, string %q", p.Len(), p.String())
		}
		if p.Capacity() < p.Len()+sj.Padding || p.Padding() < sj.Padding {
			t.Errorf("PaddedString capacity/padding = %d/%d", p.Capacity(), p.Padding())
		}
		for i := p.Len(); i < len(p); i++ {
			if p[i] != 0 {
				t.Fatalf("PaddedString padding byte %d = %d, want 0", i, p[i])
			}
		}

		fromString := sj.NewPaddedStringFromString("abc")
		if fromString.String() != "abc" || fromString.Len() != 3 {
			t.Errorf("NewPaddedStringFromString = %q, len %d",
				fromString.String(), fromString.Len())
		}
		sized := sj.NewPaddedStringSize(3)
		if sized.Len() != 3 || sized.String() != "\x00\x00\x00" {
			t.Errorf("NewPaddedStringSize = %q, len %d", sized.String(), sized.Len())
		}
		empty := sj.NewPaddedString(nil)
		if empty.Len() != 0 || empty.String() != "" || empty.Padding() < sj.Padding {
			t.Errorf("empty PaddedString = len %d, padding %d", empty.Len(), empty.Padding())
		}
	})

	t.Run("swap and append keep padding", func(t *testing.T) {
		a := sj.NewPaddedString([]byte(`{"a":1}`))
		b := sj.NewPaddedString([]byte(`[2]`))

		a.Swap(&b)
		if a.String() != "[2]" || b.String() != `{"a":1}` {
			t.Errorf("Swap = %q / %q", a.String(), b.String())
		}

		b.Append([]byte(" "))
		if b.String() != `{"a":1} ` || b.Padding() < sj.Padding {
			t.Errorf("Append = %q, padding %d", b.String(), b.Padding())
		}
	})

	t.Run("view shares storage and WriteTo emits content", func(t *testing.T) {
		p := sj.NewPaddedString([]byte(`{"a":1}`))

		view := p.View()
		if view.Len() != len(p.Bytes()) || view.Capacity() != p.Capacity() {
			t.Errorf("View len/capacity = %d/%d", view.Len(), view.Capacity())
		}
		if !view.HasSufficientPadding() {
			t.Error("PaddedString.View should have sufficient padding")
		}

		var buf bytes.Buffer
		withNUL := sj.NewPaddedString([]byte("a\x00b"))
		n, err := withNUL.WriteTo(&buf)
		if err != nil || n != 3 || !bytes.Equal(buf.Bytes(), []byte("a\x00b")) {
			t.Errorf("WriteTo = %d, %q, %v", n, buf.Bytes(), err)
		}
	})
}

func TestPaddedView(t *testing.T) {
	t.Run("capacity controls padding", func(t *testing.T) {
		buf := make([]byte, 0, 128)
		buf = append(buf, "{}"...)

		view := sj.NewPaddedView(buf, 100)
		if view.Len() != 2 || view.Capacity() != 100 || view.Padding() != 98 {
			t.Errorf("Len/Capacity/Padding = %d/%d/%d",
				view.Len(), view.Capacity(), view.Padding())
		}
		if !view.HasSufficientPadding() {
			t.Error("capacity padding should be sufficient")
		}
		if got := view.PaddedBytes(); len(got) != 66 {
			t.Errorf("PaddedBytes len = %d, want 66", len(got))
		}
		if clamped := sj.NewPaddedView(buf, 1); clamped.Capacity() != 2 {
			t.Errorf("clamped capacity = %d, want 2", clamped.Capacity())
		}

		got := sj.NewPaddedViewString(`{"a":1}`)
		if got.String() != `{"a":1}` || got.Capacity() < got.Len()+sj.Padding ||
			!got.HasSufficientPadding() {
			t.Errorf("NewPaddedViewString = %q, capacity %d", got.String(), got.Capacity())
		}
	})

	t.Run("trailing whitespace can stand in for padding", func(t *testing.T) {
		ws := sj.NewPaddedView([]byte("{}"+strings.Repeat(" ", 70)), 72)
		if !ws.HasSufficientPadding() {
			t.Error("trailing whitespace should be sufficient")
		}

		nonWS := sj.NewPaddedView([]byte(strings.Repeat("a", 70)), 70)
		if nonWS.HasSufficientPadding() {
			t.Error("non-whitespace tail should not be sufficient")
		}
		if nonWS.UseTrailingWhitespaceAsPadding() || nonWS.Len() != 70 {
			t.Error("non-whitespace tail should not shorten")
		}

		short := sj.NewPaddedView([]byte("{}"), 2)
		if short.HasSufficientPadding() {
			t.Error("short document should not be sufficient")
		}

		// Both full and partial trailing whitespace should be moved into
		// the padding region by shortening the view.
		trail := sj.NewPaddedView([]byte("{}"+strings.Repeat(" ", 70)), 72)
		if !trail.UseTrailingWhitespaceAsPadding() || trail.Len() != 8 || trail.Padding() != 64 {
			t.Errorf("trailing padding: len %d, padding %d", trail.Len(), trail.Padding())
		}
		if trail.UseTrailingWhitespaceAsPadding() {
			t.Error("already sufficient padding should return false")
		}

		partial := sj.NewPaddedView([]byte("{}"+strings.Repeat(" ", 60)), 72)
		if !partial.UseTrailingWhitespaceAsPadding() || partial.Len() != 8 ||
			partial.Padding() != 64 {
			t.Errorf("partial padding: len %d, padding %d", partial.Len(), partial.Padding())
		}
	})

	t.Run("BOM removal updates length and capacity", func(t *testing.T) {
		bom := sj.NewPaddedView([]byte("\ufeff{}"), 5)
		if !bom.RemoveUTF8BOM() || bom.Len() != 2 || bom.Capacity() != 2 {
			t.Errorf("BOM removal: len %d, capacity %d", bom.Len(), bom.Capacity())
		}
		if bom.RemoveUTF8BOM() {
			t.Error("second BOM removal should return false")
		}
	})

	t.Run("WriteTo emits only content", func(t *testing.T) {
		var buf bytes.Buffer
		view := sj.NewPaddedViewString("[1,2]")

		n, err := view.WriteTo(&buf)
		if err != nil || n != 5 || buf.String() != "[1,2]" {
			t.Errorf("view WriteTo = %d, %q, %v", n, buf.String(), err)
		}
	})
}

func TestPadBytesAndPadWithReserve(t *testing.T) {
	t.Run("PadBytes fills missing padding with spaces", func(t *testing.T) {
		v := sj.PadBytes([]byte(`{"a":1}`))
		if v.Len() != 7 || v.Padding() != 64 || !v.HasSufficientPadding() {
			t.Errorf("PadBytes plain: len %d, padding %d, sufficient %v",
				v.Len(), v.Padding(), v.HasSufficientPadding())
		}
		if got := v.PaddedBytes(); len(got) != 71 || got[7] != ' ' || got[70] != ' ' {
			t.Errorf("PadBytes padded bytes len = %d", len(got))
		}
	})

	t.Run("PadBytes counts existing trailing whitespace", func(t *testing.T) {
		v := sj.PadBytes([]byte("[1]   "))
		if v.Len() != 6 || v.Padding() != 61 {
			t.Errorf("PadBytes trailing: len %d, padding %d", v.Len(), v.Padding())
		}

		v = sj.PadBytes([]byte("[1]" + strings.Repeat(" ", 70)))
		if v.Len() != 73 || v.Padding() != 0 {
			t.Errorf("PadBytes full trailing: len %d, padding %d", v.Len(), v.Padding())
		}
	})

	t.Run("PadWithReserve reuses spare capacity", func(t *testing.T) {
		buf := make([]byte, 3, 128)
		copy(buf, "[1]")

		v := sj.PadWithReserve(buf)
		if v.Len() != 3 || v.Capacity() != 128 || &v.Bytes()[0] != &buf[0] {
			t.Errorf("PadWithReserve reuse: len %d, capacity %d", v.Len(), v.Capacity())
		}
		if got := v.PaddedBytes(); len(got) != 67 || got[3] != 0 {
			t.Errorf("PadWithReserve padded bytes len = %d", len(got))
		}
	})

	t.Run("PadWithReserve grows tight slices", func(t *testing.T) {
		v := sj.PadWithReserve([]byte("[1]"))
		if v.Len() != 3 || v.Capacity() < 67 || v.Padding() < 64 {
			t.Errorf("PadWithReserve grow: len %d, capacity %d, padding %d",
				v.Len(), v.Capacity(), v.Padding())
		}
	})
}

func TestPaddedStringBuilder(t *testing.T) {
	t.Run("zero value is ready to use", func(t *testing.T) {
		var b sj.PaddedStringBuilder
		if b.Len() != 0 {
			t.Fatalf("empty builder length = %d", b.Len())
		}
		if got := b.BuildPaddedString(); got.Len() != 0 || got.String() != "" {
			t.Errorf("empty build = len %d, %q", got.Len(), got.String())
		}
		if got := b.ConvertPaddedString(); got.Len() != 0 || got.String() != "" {
			t.Errorf("empty convert = len %d, %q", got.Len(), got.String())
		}
	})

	t.Run("build copies while convert transfers ownership", func(t *testing.T) {
		var b sj.PaddedStringBuilder
		b.AppendString("simd").Append([]byte("json"))
		if b.Len() != 8 {
			t.Fatalf("Len() = %d, want 8", b.Len())
		}

		built := b.Build()
		if len(built) != 8+sj.Padding {
			t.Errorf("Build length = %d", len(built))
		}
		if string(built[:8]) != "simdjson" {
			t.Errorf("Build content = %q", built[:8])
		}
		for _, c := range built[8:] {
			if c != 0 {
				t.Fatal("Build padding is not zero")
			}
		}

		// Build must not alias the builder buffer.
		b.AppendString("!")
		if string(built[:8]) != "simdjson" {
			t.Fatal("Build result changed after appending")
		}

		converted := b.Convert()
		if string(converted[:9]) != "simdjson!" {
			t.Errorf("Convert content = %q", converted[:9])
		}
		if b.Len() != 0 {
			t.Fatalf("Len after Convert = %d", b.Len())
		}

		// The builder remains reusable after ownership is transferred.
		b.AppendString("reuse")
		if string(b.Convert()[:5]) != "reuse" {
			t.Fatal("builder did not work after Convert")
		}
		b.Reset()
		if b.Len() != 0 {
			t.Fatalf("Len after Reset = %d", b.Len())
		}
	})

	t.Run("initial capacity avoids immediate growth", func(t *testing.T) {
		big := sj.NewPaddedStringBuilder(100)
		big.Append([]byte(strings.Repeat("A", 50)))
		if big.Len() != 50 || big.BuildPaddedString().String() != strings.Repeat("A", 50) {
			t.Error("initial capacity append failed")
		}
	})

	t.Run("padding stays zero after growth and conversion", func(t *testing.T) {
		tests := []struct {
			name string
			data string
		}{
			{name: "small", data: "hello"},
			{name: "grown", data: strings.Repeat("xyz", 400)},
			{name: "empty", data: ""},
		}
		for _, tt := range tests {
			t.Run(tt.name, func(t *testing.T) {
				pb := sj.NewPaddedStringBuilder(4)
				if tt.data != "" {
					pb.AppendString(tt.data)
				}
				out := pb.ConvertPaddedString()
				if out.String() != tt.data || out.Len() != len(tt.data) {
					t.Fatalf("convert data mismatch: len %d, want %d",
						out.Len(), len(tt.data))
				}
				for _, c := range out[len(out.Bytes()):] {
					if c != 0 {
						t.Fatalf("non-zero padding byte %d", c)
					}
				}
			})
		}
	})
}

func TestSliceAt(t *testing.T) {
	t.Run("snaps to delimiter after block end", func(t *testing.T) {
		view := sj.NewPaddedViewString("ab\ncd\nef\n")
		if got := sj.SliceAt(view, '\n', 3, 1).String(); got != "ef\n" {
			t.Errorf("SliceAt block end = %q, want %q", got, "ef\n")
		}
	})

	t.Run("successive slices cover all documents", func(t *testing.T) {
		data := sj.NewPaddedViewString("{\"a\":1}\n{\"a\":2}\n{\"a\":3}\n")
		for i := 0; ; i++ {
			piece := sj.SliceAt(data, '\n', 8, i)
			if piece.Len() == 0 {
				break
			}
			if piece.Padding() < sj.Padding {
				t.Errorf("slice %d padding = %d, want at least %d",
					i, piece.Padding(), sj.Padding)
			}
			if i > 10 {
				t.Fatal("SliceAt did not terminate")
			}
		}
	})

	t.Run("matches reference calculation on random inputs", func(t *testing.T) {
		// Use a deterministic LCG so failures are reproducible.
		var state uint64 = 1234567
		next := func() uint32 {
			state = state*6364136223846793005 + 1442695040888963407
			return uint32(state >> 33)
		}

		for trial := range 2000 {
			length := 1 + int(next()%200)
			density := 1 + int(next()%40)
			text := make([]byte, length)
			for j := range text {
				text[j] = 'x'
				if next()%uint32(density) == 0 {
					text[j] = '\n'
				}
			}
			view := sj.NewPaddedViewString(string(text))
			snap := func(want int) int {
				if want >= length {
					return length
				}
				pos := bytes.IndexByte(text[want:], '\n')
				if pos < 0 {
					return length
				}
				return want + pos + 1
			}

			block := 1 + int(next()%32)
			for i := 0; i*block < length; i++ {
				begin := 0
				if i != 0 {
					begin = snap(i * block)
				}
				end := length
				if i*block+block < length {
					end = snap(i*block + block)
				}
				got := sj.SliceAt(view, '\n', block, i)
				if begin >= end {
					if got.Len() != 0 {
						t.Fatalf("trial %d block %d i %d: want empty, got %q",
							trial, block, i, got.String())
					}
				} else if got.String() != string(text[begin:end]) {
					t.Fatalf("trial %d block %d i %d: got %q, want %q",
						trial, block, i, got.String(), text[begin:end])
				}
			}
		}
	})
}

var (
	_bytesSink  []byte
	_loadedSink sj.PaddedString
	_viewSink   sj.PaddedView
	_boolSink   bool
)

// TestPaddedAllocations checks stable allocation counts for the padded APIs.
// The typed package-level sinks keep results live so the compiler cannot
// eliminate the work under test. LoadFile is covered by behavioral tests
// because os.Open allocation counts vary across platforms and Go versions.
func TestPaddedAllocations(t *testing.T) {
	const text = "012345678901234567890123456789"
	src := []byte(text)
	spare := make([]byte, len(src), len(src)+sj.Padding+8)
	copy(spare, src)
	view := sj.NewPaddedViewString(text)
	builder := sj.NewPaddedStringBuilder(128)

	tests := []struct {
		name string
		run  func()
		want float64
	}{
		{
			name: "Pad",
			run:  func() { _bytesSink = sj.Pad(text) },
			want: 1,
		},
		{
			name: "NewPaddedString",
			run:  func() { _loadedSink = sj.NewPaddedString(src) },
			want: 1,
		},
		{
			name: "NewPaddedStringFromString",
			run:  func() { _loadedSink = sj.NewPaddedStringFromString(text) },
			want: 1,
		},
		{
			name: "NewPaddedView",
			run:  func() { _viewSink = sj.NewPaddedView(spare, cap(spare)) },
			want: 0,
		},
		{
			name: "NewPaddedViewString",
			run:  func() { _viewSink = sj.NewPaddedViewString(text) },
			want: 1,
		},
		{
			name: "PadWithReserve",
			run:  func() { _viewSink = sj.PadWithReserve(spare[:len(src)]) },
			want: 0,
		},
		{
			name: "PadBytes",
			run:  func() { _viewSink = sj.PadBytes(src) },
			want: 1,
		},
		{
			name: "SliceAt",
			run:  func() { _viewSink = sj.SliceAt(view, '\n', 16, 0) },
			want: 0,
		},
		{
			name: "HasSufficientPadding",
			run:  func() { _boolSink = view.HasSufficientPadding() },
			want: 0,
		},
		{
			name: "RemoveUTF8BOM",
			run: func() {
				v := view
				_boolSink = v.RemoveUTF8BOM()
			},
			want: 0,
		},
		{
			name: "BuilderAppendReuse",
			run: func() {
				builder.Reset()
				builder.AppendString("hello")
			},
			want: 0,
		},
		{
			name: "BuilderBuild",
			run:  func() { _bytesSink = builder.Build() },
			want: 1,
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := testing.AllocsPerRun(100, tt.run)
			if got != tt.want {
				t.Errorf("allocations = %.2f, want %.0f", got, tt.want)
			}
		})
	}
}

func TestLoadFileAndPaddedString(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "doc.json")
	if err := os.WriteFile(path, []byte(`{"a":1}`), 0o600); err != nil {
		t.Fatal(err)
	}

	t.Run("LoadFile appends zero padding", func(t *testing.T) {
		raw, err := sj.LoadFile(path)
		if err != nil {
			t.Fatal(err)
		}
		if string(raw[:7]) != `{"a":1}` || len(raw) != 7+sj.Padding {
			t.Errorf("LoadFile = %q, len %d", raw[:7], len(raw))
		}
	})

	t.Run("LoadPaddedString returns padded content", func(t *testing.T) {
		p, err := sj.LoadPaddedString(path)
		if err != nil {
			t.Fatal(err)
		}
		if p.Len() != 7 || p.String() != `{"a":1}` || p.Padding() < sj.Padding {
			t.Errorf("LoadPaddedString = len %d, string %q, padding %d",
				p.Len(), p.String(), p.Padding())
		}
	})

	t.Run("missing files return shared CodeIO error", func(t *testing.T) {
		missing := filepath.Join(dir, "missing.json")
		_, firstErr := sj.LoadFile(missing)
		if firstErr == nil || sj.CodeOf(firstErr) != sj.CodeIO {
			t.Fatalf("LoadFile missing: %v, want CodeIO", firstErr)
		}
		_, secondErr := sj.LoadFile(missing)
		if firstErr != secondErr {
			t.Error("LoadFile returned distinct error values for the same failure")
		}
		if _, err := sj.LoadPaddedString(missing); err == nil || sj.CodeOf(err) != sj.CodeIO {
			t.Errorf("LoadPaddedString missing: %v, want CodeIO", err)
		}
	})

	t.Run("PageSize matches the operating system", func(t *testing.T) {
		if got, want := sj.PageSize(), os.Getpagesize(); got != want {
			t.Errorf("PageSize() = %d, want %d", got, want)
		}
	})
}
