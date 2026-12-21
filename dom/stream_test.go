package dom_test

import (
	"errors"
	"io"
	"os"
	"strings"
	"testing"

	"github.com/sleepingeight/sj"
	"github.com/sleepingeight/sj/dom"
)

var streamElementSink dom.Element

func streamMarshal(t *testing.T, el dom.Element) string {
	t.Helper()
	out, err := el.MarshalJSON()
	if err != nil {
		t.Fatalf("MarshalJSON: %v", err)
	}
	return string(out)
}

func streamNextDoc(t *testing.T, s *dom.DocumentStream) dom.Element {
	t.Helper()
	el, err := s.Next()
	if err != nil {
		t.Fatalf("Next: %v", err)
	}
	return el
}

func checkStreamMetadata(
	t *testing.T,
	s *dom.DocumentStream,
	wantIndex int,
	wantSource string,
) {
	t.Helper()
	if got := s.CurrentIndex(); got != wantIndex {
		t.Fatalf("CurrentIndex() = %d, want %d", got, wantIndex)
	}
	if got := string(s.Source()); got != wantSource {
		t.Fatalf("Source() = %q, want %q", got, wantSource)
	}
}

func TestStreamMetadataWhitespaceAndEOF(t *testing.T) {
	input := []byte(" \n  17 \t \"hello world\" \n [1, {\"x\":2}] \r\n")
	var parser dom.Parser
	stream := parser.ParseMany(input)
	checkStreamMetadata(t, stream, 0, "")
	if got := stream.SizeInBytes(); got != len(input) {
		t.Fatalf("SizeInBytes() = %d, want %d", got, len(input))
	}
	for _, want := range []struct {
		index  int
		source string
		json   string
	}{
		{4, "17", "17"},
		{9, `"hello world"`, `"hello world"`},
		{25, `[1, {"x":2}]`, `[1,{"x":2}]`},
	} {
		el := streamNextDoc(t, stream)
		checkStreamMetadata(t, stream, want.index, want.source)
		if got := streamMarshal(t, el); got != want.json {
			t.Fatalf("document = %s, want %s", got, want.json)
		}
	}
	if _, err := stream.Next(); !errors.Is(err, io.EOF) {
		t.Fatalf("Next() error = %v, want EOF", err)
	}
	checkStreamMetadata(t, stream, len(input), "")
	if stream.TruncatedBytes() != 0 {
		t.Fatalf("TruncatedBytes() = %d", stream.TruncatedBytes())
	}
	var zero dom.DocumentStream
	if zero.SizeInBytes() != 0 || zero.CurrentIndex() != 0 || zero.Source() != nil ||
		zero.TruncatedBytes() != 0 {
		t.Fatal("zero DocumentStream has non-zero metadata")
	}
	if _, err := zero.Next(); !errors.Is(err, io.EOF) {
		t.Fatalf("zero DocumentStream Next() = %v, want EOF", err)
	}
}

func TestStreamMetadataFormatSources(t *testing.T) {
	tests := []struct {
		name   string
		input  string
		format dom.StreamFormat
		size   int
		index  int
		source string
	}{
		{"comma", ` {"n":1} , {"n":2}`, dom.CommaDelimited, 18, 1, `{"n":1}`},
		{"array", ` [ {"n":1}, {"n":2}] `, dom.CommaDelimitedArray, 17, 1, `{"n":1}`},
		{"sequence", "\x1e{\"n\":1}\n\x1e{\"n\":2}\n", dom.JSONSequence, 18, 1, `{"n":1}`},
		{"newline", " \n{\"n\":1}\n {\"n\":2}\n", dom.NewlineDelimited, 19, 2, `{"n":1}`},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			input := []byte(tt.input)
			var parser dom.Parser
			stream := parser.ParseManyWithFormat(input, tt.format)
			if got := stream.SizeInBytes(); got != tt.size {
				t.Fatalf("SizeInBytes() = %d, want %d", got, tt.size)
			}
			el := streamNextDoc(t, stream)
			checkStreamMetadata(t, stream, tt.index, tt.source)
			if got := streamMarshal(t, el); got != `{"n":1}` {
				t.Fatalf("first document = %s", got)
			}
			el = streamNextDoc(t, stream)
			if got := streamMarshal(t, el); got != `{"n":2}` {
				t.Fatalf("second document = %s", got)
			}
			if _, err := stream.Next(); !errors.Is(err, io.EOF) {
				t.Fatalf("EOF error = %v", err)
			}
			if stream.TruncatedBytes() != 0 {
				t.Fatalf("TruncatedBytes() = %d", stream.TruncatedBytes())
			}
		})
	}
}

func TestStreamMetadataErrorsAndTruncation(t *testing.T) {
	t.Run("parse error publishes remaining source", func(t *testing.T) {
		input := []byte(`{"ok":1} {"bad":} {"later":1}`)
		var parser dom.Parser
		stream := parser.ParseMany(input)
		streamNextDoc(t, stream)
		if _, err := stream.Next(); err == nil {
			t.Fatal("expected parse error")
		}
		checkStreamMetadata(t, stream, 9, `{"bad":} {"later":1}`)
		if _, err := stream.Next(); !errors.Is(err, io.EOF) {
			t.Fatalf("after parse error = %v, want EOF", err)
		}
	})
	t.Run("array error omits outer close", func(t *testing.T) {
		input := []byte(`[{"ok":1}, {"bad":}]`)
		var parser dom.Parser
		stream := parser.ParseManyWithFormat(input, dom.CommaDelimitedArray)
		streamNextDoc(t, stream)
		if _, err := stream.Next(); err == nil {
			t.Fatal("expected parse error")
		}
		checkStreamMetadata(t, stream, 10, `{"bad":}`)
	})
	t.Run("truncated whitespace tail", func(t *testing.T) {
		input := []byte(`{"ok":1} {"tail":`)
		var parser dom.Parser
		stream := parser.ParseMany(input)
		streamNextDoc(t, stream)
		if _, err := stream.Next(); !errors.Is(err, io.EOF) {
			t.Fatalf("Next() = %v, want EOF", err)
		}
		checkStreamMetadata(t, stream, len(input), "")
		if stream.TruncatedBytes() == 0 {
			t.Fatal("expected truncated tail")
		}
	})
	t.Run("no documents returns whole source", func(t *testing.T) {
		for _, input := range [][]byte{nil, {}, []byte(" \n\t"), []byte(`{"tail":`)} {
			var parser dom.Parser
			stream := parser.ParseMany(input)
			if _, err := stream.Next(); !errors.Is(err, io.EOF) {
				t.Fatalf("input %q Next() = %v, want EOF", input, err)
			}
			checkStreamMetadata(t, stream, 0, string(input))
		}
	})
}

func TestStreamMetadataBOMOffsetsAndBorrowing(t *testing.T) {
	tests := []struct {
		name   string
		input  []byte
		format dom.StreamFormat
		second bool
		index  int
		source string
		offset int
	}{
		{"whitespace scalar one", []byte("\xef\xbb\xbf  1 22"),
			dom.WhitespaceDelimited, false, 2, "1", 5},
		{"whitespace scalar two", []byte("\xef\xbb\xbf  1 22"),
			dom.WhitespaceDelimited, true, 4, "22", 7},
		{"container one", []byte("\xef\xbb\xbf {\"a\":1} [2]"),
			dom.WhitespaceDelimited, false, 1, `{"a":1}`, 4},
		{"container two", []byte("\xef\xbb\xbf {\"a\":1} [2]"),
			dom.WhitespaceDelimited, true, 9, `[2]`, 12},
		{"array first", []byte("\xef\xbb\xbf [1,2]"),
			dom.CommaDelimitedArray, false, 0, "1", 5},
		{"array second", []byte("\xef\xbb\xbf [1,2]"),
			dom.CommaDelimitedArray, true, 2, "2", 7},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			var parser dom.Parser
			stream := parser.ParseManyWithFormat(tt.input, tt.format)
			streamNextDoc(t, stream)
			if tt.second {
				streamNextDoc(t, stream)
			}
			checkStreamMetadata(t, stream, tt.index, tt.source)
			source := stream.Source()
			if len(source) == 0 || &source[0] != &tt.input[tt.offset] {
				t.Fatalf("Source does not borrow input at offset %d", tt.offset)
			}
		})
	}
}

func TestStreamMetadataOriginalSliceAndInterleaving(t *testing.T) {
	backing := make([]byte, 64)
	copy(backing[7:], `  {"a":1} {"b":2}`)
	input := backing[7:24]
	input = input[: len(input) : len(backing)-7]
	var parser dom.Parser
	stream := parser.ParseMany(input)
	streamNextDoc(t, stream)
	source := stream.Source()
	if got, want := stream.CurrentIndex(), 2; got != want {
		t.Fatalf("CurrentIndex() = %d, want %d", got, want)
	}
	if len(source) == 0 || &source[0] != &input[2] {
		t.Fatal("Source does not borrow original input")
	}

	firstInput := []byte(`{"first":1} {"first":2}`)
	secondInput := []byte(`  [3] [4] [5]`)
	first := parser.ParseMany(firstInput)
	second := parser.ParseMany(secondInput)
	streamNextDoc(t, first)
	streamNextDoc(t, second)
	checkStreamMetadata(t, first, 0, `{"first":1}`)
	checkStreamMetadata(t, second, 2, `[3]`)
	streamNextDoc(t, first)
	checkStreamMetadata(t, first, 12, `{"first":2}`)
	checkStreamMetadata(t, second, 2, `[3]`)
}

func TestStreamFormatsAndMalformedFraming(t *testing.T) {
	t.Run("comma trims only json whitespace", func(t *testing.T) {
		for _, prefix := range []string{"\v", "\f", "\u00a0"} {
			input := []byte(prefix + "1,2")
			var parser dom.Parser
			stream := parser.ParseManyWithFormat(input, dom.CommaDelimited)
			if _, err := stream.Next(); err == nil {
				t.Fatalf("prefix %q accepted", prefix)
			}
			if _, err := stream.Next(); !errors.Is(err, io.EOF) {
				t.Fatalf("after error = %v, want EOF", err)
			}
		}
	})
	t.Run("array malformed framing is lazy", func(t *testing.T) {
		for _, input := range []string{"1,2", "[1,2", "1,2]"} {
			var parser dom.Parser
			stream := parser.ParseManyWithFormat([]byte(input), dom.CommaDelimitedArray)
			if _, err := stream.Next(); err == nil || errors.Is(err, io.EOF) {
				t.Fatalf("input %q error = %v, want framing error", input, err)
			}
		}
	})
	t.Run("array keeps non-json outer whitespace", func(t *testing.T) {
		for _, input := range []string{"\v[1]", "[1]\u00a0"} {
			var parser dom.Parser
			stream := parser.ParseManyWithFormat([]byte(input), dom.CommaDelimitedArray)
			if _, err := stream.Next(); err == nil || errors.Is(err, io.EOF) {
				t.Fatalf("input %q error = %v, want malformed framing", input, err)
			}
		}
	})
	t.Run("json sequence scalars and strings", func(t *testing.T) {
		input := []byte("\x1e1\n\x1etrue\n\x1e\"x\"\n\x1e[1,2]\n")
		var parser dom.Parser
		stream := parser.ParseManyWithFormat(input, dom.JSONSequence)
		wants := []string{"1", "true", `"x"`, "[1,2]"}
		for i, want := range wants {
			el := streamNextDoc(t, stream)
			if got := streamMarshal(t, el); got != want {
				t.Fatalf("doc %d = %s, want %s", i, got, want)
			}
		}
		if _, err := stream.Next(); !errors.Is(err, io.EOF) {
			t.Fatalf("EOF = %v", err)
		}
	})
	t.Run("unknown format uses whitespace path", func(t *testing.T) {
		input := []byte(`{"a":1} [2]`)
		var parser dom.Parser
		stream := parser.ParseManyWithFormat(input, dom.StreamFormat(255))
		if got := streamMarshal(t, streamNextDoc(t, stream)); got != `{"a":1}` {
			t.Fatalf("first = %s", got)
		}
		if got := streamMarshal(t, streamNextDoc(t, stream)); got != "[2]" {
			t.Fatalf("second = %s", got)
		}
	})
}

func TestStreamBatchOptionsAndLoadMany(t *testing.T) {
	if dom.DefaultBatchSize != 1000000 || dom.MinimalBatchSize != 32 {
		t.Fatal("unexpected batch constants")
	}
	big := `{"b":"` + strings.Repeat("a", 40) + `"}`
	input := []byte(`{"a":1} ` + big + ` {"c":3}`)
	for _, batch := range []int{0, -5, 1, 32} {
		var parser dom.Parser
		stream := parser.ParseManyWithBatchSize(input, batch)
		el := streamNextDoc(t, stream)
		if got := streamMarshal(t, el); got != `{"a":1}` {
			t.Fatalf("batch %d first = %s", batch, got)
		}
		if _, err := stream.Next(); !errorIs(err, sj.CodeCapacity, -1) {
			t.Fatalf("batch %d oversize error = %v", batch, err)
		}
		if _, err := stream.Next(); !errors.Is(err, io.EOF) {
			t.Fatalf("batch %d after capacity = %v, want EOF", batch, err)
		}
	}
	var fitting dom.Parser
	stream := fitting.ParseManyWithBatchSize(input, len(big))
	count := 0
	for {
		if _, err := stream.Next(); errors.Is(err, io.EOF) {
			break
		} else if err != nil {
			t.Fatal(err)
		}
		count++
	}
	if count != 3 {
		t.Fatalf("fitting batch parsed %d docs, want 3", count)
	}

	t.Run("ensure failure before EOF", func(t *testing.T) {
		var parser dom.Parser
		parser.SetMaxCapacity(64)
		for _, in := range [][]byte{[]byte(`{"a":1}`), nil} {
			stream := parser.ParseManyWithBatchSize(in, 1024)
			if _, err := stream.Next(); !errorIs(err, sj.CodeCapacity, -1) {
				t.Fatalf("batch over limit = %v, want capacity", err)
			}
			if _, err := stream.Next(); !errors.Is(err, io.EOF) {
				t.Fatalf("after ensure failure = %v, want EOF", err)
			}
		}
		var grown dom.Parser
		stream = grown.ParseManyWithBatchSize([]byte(`{"a":1}`), 100)
		streamNextDoc(t, stream)
		if grown.Capacity() < 100 {
			t.Fatalf("Capacity() = %d after batch ensure", grown.Capacity())
		}
	})

	t.Run("BOM does not count against window", func(t *testing.T) {
		doc := `{"a":"` + strings.Repeat("b", 24) + `"}`
		if len(doc) != 32 {
			t.Fatal("bad setup")
		}
		var parser dom.Parser
		stream := parser.ParseManyWithBatchSize([]byte("\ufeff"+doc), 32)
		if got := streamMarshal(t, streamNextDoc(t, stream)); got != doc {
			t.Fatalf("doc = %s", got)
		}
	})

	t.Run("format oversize and sequence", func(t *testing.T) {
		record := `"` + strings.Repeat("a", 40) + `"`
		var parser dom.Parser
		comma := parser.ParseManyWithFormatAndBatchSize(
			[]byte(record+`,"x"`), dom.CommaDelimited, 32)
		if _, err := comma.Next(); !errorIs(err, sj.CodeCapacity, -1) {
			t.Fatalf("comma oversize = %v", err)
		}
		seq := parser.ParseManyWithFormatAndBatchSize(
			[]byte("\x1e"+record+"\x1e1"), dom.JSONSequence, 32)
		if _, err := seq.Next(); !errorIs(err, sj.CodeCapacity, -1) {
			t.Fatalf("sequence oversize = %v", err)
		}
		if _, err := seq.Next(); !errors.Is(err, io.EOF) {
			t.Fatalf("sequence after capacity = %v", err)
		}
	})

	t.Run("load many", func(t *testing.T) {
		content := `{"a":1} ` + big
		path := t.TempDir() + "/docs.json"
		if err := os.WriteFile(path, []byte(content), 0o600); err != nil {
			t.Fatal(err)
		}
		var parser dom.Parser
		stream, err := parser.LoadManyWithBatchSize(path, 32)
		if err != nil {
			t.Fatal(err)
		}
		if stream.SizeInBytes() != len(content) {
			t.Fatalf("SizeInBytes = %d, want %d", stream.SizeInBytes(), len(content))
		}
		streamNextDoc(t, stream)
		if _, err := stream.Next(); !errorIs(err, sj.CodeCapacity, -1) {
			t.Fatalf("LoadMany oversize = %v", err)
		}
		if _, err := parser.LoadMany(path + ".missing"); sj.CodeOf(err) != sj.CodeIO {
			t.Fatalf("missing LoadMany error = %v", err)
		}
		formattedPath := t.TempDir() + "/formatted.json"
		if err := os.WriteFile(formattedPath, []byte(`{"x":1}, {"x":2}`), 0o600); err != nil {
			t.Fatal(err)
		}
		formatted, err := parser.LoadManyWithFormat(formattedPath, dom.CommaDelimited)
		if err != nil {
			t.Fatal(err)
		}
		if got := streamMarshal(t, streamNextDoc(t, formatted)); got != `{"x":1}` {
			t.Fatalf("formatted first = %s", got)
		}
		if got := streamMarshal(t, streamNextDoc(t, formatted)); got != `{"x":2}` {
			t.Fatalf("formatted second = %s", got)
		}
	})
}

func TestStreamOptionsPerDocument(t *testing.T) {
	t.Run("number as string", func(t *testing.T) {
		var parser dom.Parser
		parser.NumberAsString = true
		stream := parser.ParseMany([]byte(`18446744073709551616 {"ok":1}`))
		big := streamNextDoc(t, stream)
		if !big.IsBigInt() {
			t.Fatal("stream document is not bigint")
		}
		if got, _ := big.BigInt(); got != "18446744073709551616" {
			t.Fatalf("bigint = %q", got)
		}
		if got := streamMarshal(t, streamNextDoc(t, stream)); got != `{"ok":1}` {
			t.Fatalf("second = %s", got)
		}
	})
	t.Run("max depth", func(t *testing.T) {
		var parser dom.Parser
		parser.MaxDepth = 2
		stream := parser.ParseMany([]byte(`[[1]] [[[1]]]`))
		streamNextDoc(t, stream)
		if _, err := stream.Next(); !errorIs(err, sj.CodeDepth, 2) {
			t.Fatalf("depth error = %v", err)
		}
		if _, err := stream.Next(); !errors.Is(err, io.EOF) {
			t.Fatalf("after depth error = %v", err)
		}
	})
}

func TestStreamStopsAfterParseErrorAndReusesParser(t *testing.T) {
	var parser dom.Parser
	bad := parser.ParseMany([]byte(`{"ok":1} {"bad":} {"later":2}`))
	streamNextDoc(t, bad)
	if _, err := bad.Next(); err == nil {
		t.Fatal("accepted malformed middle document")
	}
	for range 2 {
		if _, err := bad.Next(); !errors.Is(err, io.EOF) {
			t.Fatalf("after error = %v, want EOF", err)
		}
	}
	good := parser.ParseMany([]byte(`{"next":3}`))
	if got := streamMarshal(t, streamNextDoc(t, good)); got != `{"next":3}` {
		t.Fatalf("parse after error = %s", got)
	}
	trunc := parser.ParseMany([]byte(`{"n":9} {"cut"`))
	if got := streamMarshal(t, streamNextDoc(t, trunc)); got != `{"n":9}` {
		t.Fatalf("truncated first = %s", got)
	}
	if _, err := trunc.Next(); !errors.Is(err, io.EOF) {
		t.Fatalf("truncated EOF = %v", err)
	}
	if trunc.TruncatedBytes() != 6 {
		t.Fatalf("TruncatedBytes = %d, want 6", trunc.TruncatedBytes())
	}
}

func TestStreamLazyLargeStreams(t *testing.T) {
	record := `{"id":123,"name":"aaaaaaaa","payload":"xxxxxxxxxxxxxxxx","flag":true}`
	var b strings.Builder
	for i := range 600 {
		b.WriteString(record)
		if i%97 == 0 {
			b.WriteString("\n")
		} else {
			b.WriteString(" \n ")
		}
	}
	base := []byte(b.String())
	if len(base) < 4096 {
		t.Fatalf("lazy test input too small: %d", len(base))
	}

	t.Run("whitespace values and metadata", func(t *testing.T) {
		var parser dom.Parser
		stream := parser.ParseMany(base)
		want := []byte(record)
		for i := range 600 {
			el := streamNextDoc(t, stream)
			if got := streamMarshal(t, el); got != record {
				t.Fatalf("doc %d = %s", i, got)
			}
			source := stream.Source()
			if string(source) != record {
				t.Fatalf("doc %d source = %q", i, source)
			}
			if stream.CurrentIndex() < 0 ||
				stream.CurrentIndex()+len(source) > len(base) {
				t.Fatalf("doc %d index/source out of range", i)
			}
			_ = want
		}
		if _, err := stream.Next(); !errors.Is(err, io.EOF) {
			t.Fatalf("EOF = %v", err)
		}
		checkStreamMetadata(t, stream, len(base), "")
	})
	t.Run("truncated tail falls back", func(t *testing.T) {
		input := append(append([]byte{}, base...), []byte(`{"tail":`)...)
		var parser dom.Parser
		stream := parser.ParseMany(input)
		for range 600 {
			streamNextDoc(t, stream)
		}
		if _, err := stream.Next(); !errors.Is(err, io.EOF) {
			t.Fatalf("EOF = %v", err)
		}
		if stream.TruncatedBytes() == 0 {
			t.Fatal("expected truncated tail")
		}
	})
	t.Run("malformed chunk document stops stream", func(t *testing.T) {
		input := append([]byte{}, base...)
		// Put a malformed object after enough valid documents.
		cut := strings.LastIndex(string(input), record)
		bad := append([]byte{}, input[:cut]...)
		bad = append(bad, []byte(`{"bad":} `)...)
		bad = append(bad, record...)
		var parser dom.Parser
		stream := parser.ParseMany(bad)
		valid := 0
		for {
			_, err := stream.Next()
			if err == nil {
				valid++
				continue
			}
			if errors.Is(err, io.EOF) {
				t.Fatalf("stream ended without parse error after %d docs", valid)
			}
			break
		}
		if valid == 0 {
			t.Fatal("expected at least one valid document")
		}
		if _, err := stream.Next(); !errors.Is(err, io.EOF) {
			t.Fatalf("after parse error = %v, want EOF", err)
		}
	})
	t.Run("formats", func(t *testing.T) {
		for _, format := range []dom.StreamFormat{dom.NewlineDelimited, dom.CommaDelimited} {
			var formatted strings.Builder
			for i := range 600 {
				if format == dom.CommaDelimited && i > 0 {
					formatted.WriteString(" , ")
				}
				formatted.WriteString(record)
				if format == dom.NewlineDelimited {
					formatted.WriteString(" \n ")
				}
			}
			if format == dom.CommaDelimited {
				formatted.WriteString(" ,")
			}
			input := []byte(formatted.String())
			var parser dom.Parser
			stream := parser.ParseManyWithFormat(input, format)
			for i := range 600 {
				if got := streamMarshal(t, streamNextDoc(t, stream)); got != record {
					t.Fatalf("format %d doc %d = %s", format, i, got)
				}
			}
			if _, err := stream.Next(); !errors.Is(err, io.EOF) {
				t.Fatalf("format %d EOF = %v", format, err)
			}
			if stream.TruncatedBytes() != 0 {
				t.Fatalf("format %d TruncatedBytes = %d", format, stream.TruncatedBytes())
			}
		}
	})
	t.Run("batch oversize", func(t *testing.T) {
		small := `{"a":1}`
		big := `{"b":"` + strings.Repeat("z", 120) + `"}`
		var input strings.Builder
		for range 600 {
			input.WriteString(small)
			input.WriteByte(' ')
		}
		input.WriteString(big)
		var parser dom.Parser
		stream := parser.ParseManyWithBatchSize([]byte(input.String()), 32)
		for range 600 {
			streamNextDoc(t, stream)
		}
		if _, err := stream.Next(); !errorIs(err, sj.CodeCapacity, -1) {
			t.Fatalf("oversize error = %v", err)
		}
		if _, err := stream.Next(); !errors.Is(err, io.EOF) {
			t.Fatalf("after capacity = %v", err)
		}
	})
	t.Run("interleaved streams keep metadata", func(t *testing.T) {
		second := []byte(strings.Repeat(`{"b":2}`+"\n", 600))
		var parser dom.Parser
		first := parser.ParseMany(base)
		other := parser.ParseMany(second)
		for range 600 {
			streamNextDoc(t, first)
			streamNextDoc(t, other)
		}
		if _, err := first.Next(); !errors.Is(err, io.EOF) {
			t.Fatalf("first EOF = %v", err)
		}
		if _, err := other.Next(); !errors.Is(err, io.EOF) {
			t.Fatalf("second EOF = %v", err)
		}
	})
}

func TestStreamSlicedInput(t *testing.T) {
	var builder strings.Builder
	for i := range 200 {
		builder.WriteString(`{"id":`)
		builder.WriteString(strings.Repeat("1", 1+i%7))
		builder.WriteString("}\n")
	}
	view := sj.NewPaddedViewString(builder.String())
	const block = 16
	var parser dom.Parser
	total := 0
	for i := 0; i*block < view.Len(); i++ {
		piece := sj.SliceAt(view, '\n', block, i)
		if piece.Len() == 0 {
			continue
		}
		stream := parser.ParseManyWithFormatAndBatchSize(
			piece.Bytes(), dom.NewlineDelimited, piece.Len())
		for {
			el, err := stream.Next()
			if errors.Is(err, io.EOF) {
				break
			}
			if err != nil {
				t.Fatalf("slice %d: %v", i, err)
			}
			obj, err := el.Object()
			if err != nil {
				t.Fatalf("slice %d object: %v", i, err)
			}
			if _, err := obj.Get("id"); err != nil {
				t.Fatalf("slice %d missing id: %v", i, err)
			}
			total++
		}
	}
	if total != 200 {
		t.Fatalf("sliced streams parsed %d docs, want 200", total)
	}
}

func TestStreamReusedAllocations(t *testing.T) {
	input := []byte(strings.Repeat(
		`{"id":123,"name":"stream record","values":[1,2,3]}`+"\n", 16))
	var parser dom.Parser
	warm := parser.ParseMany(input)
	for {
		_, err := warm.Next()
		if errors.Is(err, io.EOF) {
			break
		}
		if err != nil {
			t.Fatal(err)
		}
	}
	allocs := testing.AllocsPerRun(100, func() {
		stream := parser.ParseMany(input)
		for {
			el, err := stream.Next()
			if errors.Is(err, io.EOF) {
				break
			}
			if err != nil {
				t.Fatal(err)
			}
			streamElementSink = el
		}
	})
	if allocs != 1 {
		t.Fatalf("reused ParseMany allocations = %.2f, want 1", allocs)
	}
}

func TestStreamDefaultHasNoBatchWindow(t *testing.T) {
	doc := `"` + strings.Repeat("a", 5000) + `"`
	var parser dom.Parser
	stream := parser.ParseMany([]byte(doc))
	el := streamNextDoc(t, stream)
	if got, _ := el.String(); len(got) != 5000 {
		t.Fatalf("default stream string len = %d, want 5000", len(got))
	}
	if _, err := stream.Next(); !errors.Is(err, io.EOF) {
		t.Fatalf("after doc = %v, want EOF", err)
	}

	var bounded dom.Parser
	stream = bounded.ParseManyWithBatchSize([]byte(doc), 1024)
	if _, err := stream.Next(); !errorIs(err, sj.CodeCapacity, -1) {
		t.Fatalf("explicit batch oversize = %v", err)
	}
}

func TestStreamLazyInvalidUTF8AndDepth(t *testing.T) {
	record := `{"id":123,"name":"aaaaaaaa","payload":"xxxxxxxxxxxxxxxx","flag":true}`
	base := strings.Repeat(record+"\n", 600)
	t.Run("invalid utf8 in lazy document", func(t *testing.T) {
		input := []byte(strings.Replace(base, "aaaaaaaa", "a\xffaaaaaa", 1))
		var parser dom.Parser
		stream := parser.ParseMany(input)
		var lastErr error
		for {
			_, lastErr = stream.Next()
			if lastErr != nil {
				break
			}
		}
		if !errorIs(lastErr, sj.CodeUTF8, -1) {
			t.Fatalf("invalid utf8 error = %v", lastErr)
		}
		if _, err := stream.Next(); !errors.Is(err, io.EOF) {
			t.Fatalf("after utf8 error = %v, want EOF", err)
		}
	})
	t.Run("max depth in lazy document", func(t *testing.T) {
		deep := "[" + strings.Repeat("[", 3) + "1" + strings.Repeat("]", 4)
		input := []byte(base + deep + "\n")
		var parser dom.Parser
		parser.MaxDepth = 2
		stream := parser.ParseMany(input)
		var lastErr error
		for {
			_, lastErr = stream.Next()
			if lastErr != nil {
				break
			}
		}
		if !errorIs(lastErr, sj.CodeDepth, 2) {
			t.Fatalf("depth error = %v", lastErr)
		}
	})
}

func TestStreamLazyReusedAllocations(t *testing.T) {
	input := []byte(strings.Repeat(
		`{"id":123,"name":"stream record","values":[1,2,3]}`+"\n", 600))
	if len(input) < 4096 {
		t.Fatal("setup input should be large enough for the lazy stream path")
	}
	var parser dom.Parser
	warm := parser.ParseMany(input)
	for {
		_, err := warm.Next()
		if errors.Is(err, io.EOF) {
			break
		}
		if err != nil {
			t.Fatal(err)
		}
	}
	allocs := testing.AllocsPerRun(100, func() {
		stream := parser.ParseMany(input)
		for {
			el, err := stream.Next()
			if errors.Is(err, io.EOF) {
				break
			}
			if err != nil {
				t.Fatal(err)
			}
			streamElementSink = el
		}
	})
	if allocs != 1 {
		t.Fatalf("reused lazy ParseMany allocations = %.2f, want 1", allocs)
	}
}

func TestStreamLazyNumberAsString(t *testing.T) {
	record := `{"id":123,"name":"aaaaaaaa","payload":"xxxxxxxxxxxxxxxx","flag":true}`
	input := []byte(strings.Repeat(record+"\n", 600) + "18446744073709551616\n")
	var parser dom.Parser
	parser.NumberAsString = true
	stream := parser.ParseMany(input)
	for range 600 {
		streamNextDoc(t, stream)
	}
	big := streamNextDoc(t, stream)
	if !big.IsBigInt() {
		t.Fatal("lazy stream bigint document not preserved")
	}
	if got, _ := big.BigInt(); got != "18446744073709551616" {
		t.Fatalf("bigint = %q", got)
	}
	if _, err := stream.Next(); !errors.Is(err, io.EOF) {
		t.Fatalf("EOF = %v", err)
	}
}

func TestStreamExplicitFormatSplitting(t *testing.T) {
	tests := []struct {
		name   string
		format dom.StreamFormat
		input  string
		want   []string
	}{
		{
			name:   "newline ignores newlines in strings and containers",
			format: dom.NewlineDelimited,
			input:  "\"a\\nb\"\n{\"s\":\"x y\",\"arr\":[1,2]}\n{\"z\":3}",
			want:   []string{`"a\nb"`, `{"s":"x y","arr":[1,2]}`, `{"z":3}`},
		},
		{
			name:   "comma ignores commas in strings and containers",
			format: dom.CommaDelimited,
			input:  `"a,b", {"a":1,"b":[2,3]}, {"c":4}`,
			want:   []string{`"a,b"`, `{"a":1,"b":[2,3]}`, `{"c":4}`},
		},
		{
			name:   "sequence preserves escaped strings",
			format: dom.JSONSequence,
			input:  "\x1e{\"a\":1}\n\x1e\"line1\\nline2\"\n\x1e[1,2]\n",
			want:   []string{`{"a":1}`, `"line1\nline2"`, "[1,2]"},
		},
		{
			name:   "newline with BOM",
			format: dom.NewlineDelimited,
			input:  "\ufeff{\"a\":1}\n{\"b\":2}",
			want:   []string{`{"a":1}`, `{"b":2}`},
		},
		{
			name:   "comma with BOM",
			format: dom.CommaDelimited,
			input:  "\ufeff{\"a\":1}, {\"b\":2}",
			want:   []string{`{"a":1}`, `{"b":2}`},
		},
		{
			name:   "array malformed framing",
			format: dom.CommaDelimitedArray,
			input:  `[{"a":1}, {"b":2}`,
			want:   nil,
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			var parser dom.Parser
			stream := parser.ParseManyWithFormat([]byte(tt.input), tt.format)
			if tt.want == nil {
				if _, err := stream.Next(); err == nil || errors.Is(err, io.EOF) {
					t.Fatalf("Next() = %v, want malformed framing error", err)
				}
				return
			}
			for i, want := range tt.want {
				el := streamNextDoc(t, stream)
				if got := streamMarshal(t, el); got != want {
					t.Fatalf("doc %d = %s, want %s", i, got, want)
				}
			}
			if _, err := stream.Next(); !errors.Is(err, io.EOF) {
				t.Fatalf("EOF = %v", err)
			}
		})
	}
}

func TestStreamExplicitFormatReusedAllocations(t *testing.T) {
	records := make([]string, 20)
	for i := range records {
		records[i] = `{"id":123,"name":"record","values":[1,2,3]}`
	}
	comma := strings.Join(records, ",")
	tests := []struct {
		name   string
		format dom.StreamFormat
		input  string
	}{
		{name: "whitespace scalar fallback", format: dom.WhitespaceDelimited,
			input: strings.Repeat("123456789 ", 20)},
		{name: "comma", format: dom.CommaDelimited, input: comma},
		{name: "newline", format: dom.NewlineDelimited,
			input: strings.Join(records, "\n")},
		{name: "sequence", format: dom.JSONSequence,
			input: "\x1e" + strings.Join(records, "\x1e") + "\n"},
		{name: "comma array", format: dom.CommaDelimitedArray,
			input: "[" + comma + "]"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			input := []byte(tt.input)
			var parser dom.Parser
			warm := parser.ParseManyWithFormat(input, tt.format)
			for {
				_, err := warm.Next()
				if errors.Is(err, io.EOF) {
					break
				}
				if err != nil {
					t.Fatal(err)
				}
			}
			allocs := testing.AllocsPerRun(100, func() {
				stream := parser.ParseManyWithFormat(input, tt.format)
				for {
					el, err := stream.Next()
					if errors.Is(err, io.EOF) {
						break
					}
					if err != nil {
						t.Fatal(err)
					}
					streamElementSink = el
				}
			})
			if allocs != 1 {
				t.Fatalf("reused %s ParseMany allocations = %.2f, want 1",
					tt.name, allocs)
			}
		})
	}
}

func TestLoadManyReuseAfterLoad(t *testing.T) {
	dir := t.TempDir()
	pathLong := dir + "/long.json"
	pathShort := dir + "/short.json"
	long := `{"p":1} {"p":2}`
	short := `{"q":3}`
	if err := os.WriteFile(pathLong, []byte(long), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(pathShort, []byte(short), 0o600); err != nil {
		t.Fatal(err)
	}
	var parser dom.Parser
	stream, err := parser.LoadMany(pathLong)
	if err != nil {
		t.Fatal(err)
	}
	if got := streamMarshal(t, streamNextDoc(t, stream)); got != `{"p":1}` {
		t.Fatalf("first stream doc = %s", got)
	}
	if el, err := parser.Load(pathShort); err != nil {
		t.Fatalf("Load after LoadMany: %v", err)
	} else if got := streamMarshal(t, el); got != short {
		t.Fatalf("Load after LoadMany = %s", got)
	}
	shortStream, err := parser.LoadMany(pathShort)
	if err != nil {
		t.Fatalf("LoadMany after Load: %v", err)
	}
	if got := streamMarshal(t, streamNextDoc(t, shortStream)); got != short {
		t.Fatalf("short stream doc = %s", got)
	}
	longStream, err := parser.LoadMany(pathLong)
	if err != nil {
		t.Fatalf("LoadMany after shorter file: %v", err)
	}
	if got := streamMarshal(t, streamNextDoc(t, longStream)); got != `{"p":1}` {
		t.Fatalf("long stream doc = %s", got)
	}
	if got := streamMarshal(t, streamNextDoc(t, longStream)); got != `{"p":2}` {
		t.Fatalf("long stream second doc = %s", got)
	}
}
