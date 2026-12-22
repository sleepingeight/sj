package ondemand_test

import (
	"errors"
	"io"
	"os"
	"strings"
	"testing"

	"github.com/sleepingeight/sj"
	"github.com/sleepingeight/sj/ondemand"
)

func odStreamMarshal(t *testing.T, doc *ondemand.Document) string {
	t.Helper()
	raw, err := doc.MarshalJSON()
	if err != nil {
		t.Fatalf("MarshalJSON: %v", err)
	}
	return string(raw)
}

func odStreamNext(t *testing.T, s *ondemand.DocumentStream) *ondemand.Document {
	t.Helper()
	doc, err := s.Next()
	if err != nil {
		t.Fatalf("Next: %v", err)
	}
	return doc
}

func odCheckStreamMeta(t *testing.T, s *ondemand.DocumentStream, index int, source string) {
	t.Helper()
	if got := s.CurrentIndex(); got != index {
		t.Fatalf("CurrentIndex()=%d, want %d", got, index)
	}
	if got := string(s.Source()); got != source {
		t.Fatalf("Source()=%q, want %q", got, source)
	}
}

func TestStreamMetadataWhitespaceAndFormats(t *testing.T) {
	input := []byte(" \n  17 \t \"hello world\" \n [1, {\"x\":2}] \r\n")
	var p ondemand.Parser
	stream := p.IterateMany(input)
	if stream.CurrentIndex() != 0 || stream.Source() != nil || stream.TruncatedBytes() != 0 {
		t.Fatal("bad initial stream metadata")
	}
	if stream.SizeInBytes() != len(input) {
		t.Fatalf("SizeInBytes=%d, want %d", stream.SizeInBytes(), len(input))
	}
	for _, want := range []struct {
		index  int
		source string
		raw    string
	}{
		{4, "17", "17"},
		{9, `"hello world"`, `"hello world"`},
		{25, `[1, {"x":2}]`, `[1, {"x":2}]`},
	} {
		doc := odStreamNext(t, stream)
		odCheckStreamMeta(t, stream, want.index, want.source)
		if got := odStreamMarshal(t, doc); got != want.raw {
			t.Fatalf("doc=%q, want %q", got, want.raw)
		}
		if err := doc.Validate(); err != nil {
			t.Fatalf("doc validate: %v", err)
		}
	}
	if _, err := stream.Next(); !errors.Is(err, io.EOF) {
		t.Fatalf("Next err=%v, want EOF", err)
	}
	odCheckStreamMeta(t, stream, len(input), "")
	if stream.TruncatedBytes() != 0 {
		t.Fatalf("TruncatedBytes=%d", stream.TruncatedBytes())
	}

	var zero ondemand.DocumentStream
	if zero.SizeInBytes() != 0 || zero.CurrentIndex() != 0 || zero.Source() != nil ||
		zero.TruncatedBytes() != 0 {
		t.Fatal("zero stream has metadata")
	}
	if _, err := zero.Next(); !errors.Is(err, io.EOF) {
		t.Fatalf("zero stream Next=%v, want EOF", err)
	}

	for _, tt := range []struct {
		name   string
		input  string
		format ondemand.StreamFormat
		size   int
		index  int
		source string
	}{
		{"comma", ` {"n":1} , {"n":2}`, ondemand.CommaDelimited, 18, 1, `{"n":1}`},
		{"array", ` [ {"n":1}, {"n":2}] `, ondemand.CommaDelimitedArray, 17, 1, `{"n":1}`},
		{"sequence", "\x1e{\"n\":1}\n\x1e{\"n\":2}\n", ondemand.JSONSequence, 18, 1, `{"n":1}`},
		{"newline", " \n{\"n\":1}\n {\"n\":2}\n", ondemand.NewlineDelimited, 19, 2, `{"n":1}`},
	} {
		t.Run(tt.name, func(t *testing.T) {
			var parser ondemand.Parser
			stream := parser.IterateManyWithFormat([]byte(tt.input), tt.format)
			if got := stream.SizeInBytes(); got != tt.size {
				t.Fatalf("SizeInBytes=%d, want %d", got, tt.size)
			}
			first := odStreamNext(t, stream)
			odCheckStreamMeta(t, stream, tt.index, tt.source)
			if got := odStreamMarshal(t, first); got != `{"n":1}` {
				t.Fatalf("first=%q", got)
			}
			second := odStreamNext(t, stream)
			if got := odStreamMarshal(t, second); got != `{"n":2}` {
				t.Fatalf("second=%q", got)
			}
			if _, err := stream.Next(); !errors.Is(err, io.EOF) {
				t.Fatalf("EOF=%v", err)
			}
			if stream.TruncatedBytes() != 0 {
				t.Fatalf("TruncatedBytes=%d", stream.TruncatedBytes())
			}
		})
	}

	for _, input := range [][]byte{nil, {}, []byte(" \n\t"), []byte(`{"tail":`)} {
		var parser ondemand.Parser
		stream := parser.IterateMany(input)
		if _, err := stream.Next(); !errors.Is(err, io.EOF) {
			t.Fatalf("input %q Next=%v, want EOF", input, err)
		}
		odCheckStreamMeta(t, stream, 0, string(input))
	}
}

func TestStreamMetadataBOMOffsetsAndBorrowing(t *testing.T) {
	tests := []struct {
		name   string
		input  []byte
		format ondemand.StreamFormat
		second bool
		index  int
		source string
		offset int
	}{
		{"whitespace scalar one", []byte("\xef\xbb\xbf  1 22"),
			ondemand.WhitespaceDelimited, false, 2, "1", 5},
		{"whitespace scalar two", []byte("\xef\xbb\xbf  1 22"),
			ondemand.WhitespaceDelimited, true, 4, "22", 7},
		{"container one", []byte("\xef\xbb\xbf {\"a\":1} [2]"),
			ondemand.WhitespaceDelimited, false, 1, `{"a":1}`, 4},
		{"container two", []byte("\xef\xbb\xbf {\"a\":1} [2]"),
			ondemand.WhitespaceDelimited, true, 9, `[2]`, 12},
		{"array first", []byte("\xef\xbb\xbf [1,2]"),
			ondemand.CommaDelimitedArray, false, 0, "1", 5},
		{"array second", []byte("\xef\xbb\xbf [1,2]"),
			ondemand.CommaDelimitedArray, true, 2, "2", 7},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			var parser ondemand.Parser
			stream := parser.IterateManyWithFormat(tt.input, tt.format)
			odStreamNext(t, stream)
			if tt.second {
				odStreamNext(t, stream)
			}
			odCheckStreamMeta(t, stream, tt.index, tt.source)
			source := stream.Source()
			if len(source) == 0 || &source[0] != &tt.input[tt.offset] {
				t.Fatalf("Source does not borrow input at offset %d", tt.offset)
			}
		})
	}
}

func TestStreamFormatsAndMalformedFraming(t *testing.T) {
	t.Run("non-json whitespace is kept in record", func(t *testing.T) {
		for _, prefix := range []string{"\v", "\f", "\u00a0"} {
			input := []byte(prefix + "1,2")
			var parser ondemand.Parser
			stream := parser.IterateManyWithFormat(input, ondemand.CommaDelimited)
			doc, err := stream.Next()
			if err == nil {
				if err := doc.Validate(); err == nil {
					t.Fatalf("prefix %q accepted", prefix)
				}
			} else if _, nextErr := stream.Next(); !errors.Is(nextErr, io.EOF) {
				t.Fatalf("prefix %q after error=%v", prefix, nextErr)
			}
		}
	})
	t.Run("array malformed framing is TAPE", func(t *testing.T) {
		// C++ parser::iterate_many returns TAPE_ERROR when the outer
		// brackets are missing; the Go stream reports it at Next.
		for _, input := range []string{"1,2", "[1,2", "1,2]"} {
			var parser ondemand.Parser
			stream := parser.IterateManyWithFormat([]byte(input), ondemand.CommaDelimitedArray)
			if _, err := stream.Next(); sj.CodeOf(err) != sj.CodeTape {
				t.Fatalf("%q Next=%v, want TAPE_ERROR", input, err)
			}
		}
	})
	t.Run("json sequence scalars and strings", func(t *testing.T) {
		input := []byte("\x1e1\n\x1etrue\n\x1e\"x\"\n\x1e[1,2]\n")
		var parser ondemand.Parser
		stream := parser.IterateManyWithFormat(input, ondemand.JSONSequence)
		for i, want := range []string{"1", "true", `"x"`, "[1,2]"} {
			doc := odStreamNext(t, stream)
			if got := odStreamMarshal(t, doc); got != want {
				t.Fatalf("doc %d=%q, want %q", i, got, want)
			}
		}
		if _, err := stream.Next(); !errors.Is(err, io.EOF) {
			t.Fatalf("EOF=%v", err)
		}
	})
	t.Run("unknown format uses whitespace path", func(t *testing.T) {
		input := []byte(`{"a":1} [2]`)
		var parser ondemand.Parser
		stream := parser.IterateManyWithFormat(input, ondemand.StreamFormat(255))
		if got := odStreamMarshal(t, odStreamNext(t, stream)); got != `{"a":1}` {
			t.Fatalf("first=%q", got)
		}
		if got := odStreamMarshal(t, odStreamNext(t, stream)); got != `[2]` {
			t.Fatalf("second=%q", got)
		}
	})
}

func TestStreamBatchOptionsAndLoadMany(t *testing.T) {
	if ondemand.DefaultBatchSize != 1000000 || ondemand.MinimalBatchSize != 32 {
		t.Fatal("unexpected batch constants")
	}
	big := `{"b":"` + strings.Repeat("a", 40) + `"}`
	input := []byte(`{"a":1} ` + big + ` {"c":3}`)
	for _, batch := range []int{0, -5, 1, 32} {
		var parser ondemand.Parser
		stream := parser.IterateManyWithBatchSize(input, batch)
		doc := odStreamNext(t, stream)
		if got := odStreamMarshal(t, doc); got != `{"a":1}` {
			t.Fatalf("batch %d first=%q", batch, got)
		}
		if _, err := stream.Next(); sj.CodeOf(err) != sj.CodeCapacity {
			t.Fatalf("batch %d oversize err=%v, want capacity", batch, err)
		}
		if _, err := stream.Next(); !errors.Is(err, io.EOF) {
			t.Fatalf("batch %d after capacity=%v, want EOF", batch, err)
		}
	}
	var fitting ondemand.Parser
	stream := fitting.IterateManyWithBatchSize(input, len(big))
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
		var parser ondemand.Parser
		parser.SetMaxCapacity(64)
		for _, in := range [][]byte{[]byte(`{"a":1}`), nil} {
			stream := parser.IterateManyWithBatchSize(in, 1024)
			if _, err := stream.Next(); sj.CodeOf(err) != sj.CodeCapacity {
				t.Fatalf("batch over limit err=%v, want capacity", err)
			}
			if _, err := stream.Next(); !errors.Is(err, io.EOF) {
				t.Fatalf("after ensure failure=%v, want EOF", err)
			}
		}
		var grown ondemand.Parser
		stream = grown.IterateManyWithBatchSize([]byte(`{"a":1}`), 100)
		odStreamNext(t, stream)
		if grown.Capacity() < 100 {
			t.Fatalf("Capacity=%d after batch ensure", grown.Capacity())
		}
	})
	t.Run("BOM does not count against window", func(t *testing.T) {
		doc := `{"a":"` + strings.Repeat("b", 24) + `"}`
		if len(doc) != 32 {
			t.Fatal("bad setup")
		}
		var parser ondemand.Parser
		stream := parser.IterateManyWithBatchSize([]byte("\ufeff"+doc), 32)
		if got := odStreamMarshal(t, odStreamNext(t, stream)); got != doc {
			t.Fatalf("doc=%q", got)
		}
	})
	t.Run("format oversize and sequence", func(t *testing.T) {
		record := `"` + strings.Repeat("a", 40) + `"`
		var parser ondemand.Parser
		comma := parser.IterateManyWithFormatAndBatchSize(
			[]byte(record+`,"x"`), ondemand.CommaDelimited, 32)
		if _, err := comma.Next(); sj.CodeOf(err) != sj.CodeCapacity {
			t.Fatalf("comma oversize=%v", err)
		}
		seq := parser.IterateManyWithFormatAndBatchSize(
			[]byte("\x1e"+record+"\x1e1"), ondemand.JSONSequence, 32)
		if _, err := seq.Next(); sj.CodeOf(err) != sj.CodeCapacity {
			t.Fatalf("sequence oversize=%v", err)
		}
		if _, err := seq.Next(); !errors.Is(err, io.EOF) {
			t.Fatalf("sequence after capacity=%v", err)
		}
	})
	t.Run("load many", func(t *testing.T) {
		content := `{"a":1} ` + big
		path := t.TempDir() + "/docs.json"
		if err := os.WriteFile(path, []byte(content), 0o600); err != nil {
			t.Fatal(err)
		}
		var parser ondemand.Parser
		stream, err := parser.LoadManyWithBatchSize(path, 32)
		if err != nil {
			t.Fatal(err)
		}
		if stream.SizeInBytes() != len(content) {
			t.Fatalf("SizeInBytes=%d, want %d", stream.SizeInBytes(), len(content))
		}
		odStreamNext(t, stream)
		if _, err := stream.Next(); sj.CodeOf(err) != sj.CodeCapacity {
			t.Fatalf("LoadMany oversize=%v", err)
		}
		if _, err := parser.LoadMany(path + ".missing"); sj.CodeOf(err) != sj.CodeIO {
			t.Fatalf("missing LoadMany=%v", err)
		}
		formattedPath := t.TempDir() + "/formatted.json"
		if err := os.WriteFile(formattedPath, []byte(`{"x":1}, {"x":2}`), 0o600); err != nil {
			t.Fatal(err)
		}
		formatted, err := parser.LoadManyWithFormat(formattedPath, ondemand.CommaDelimited)
		if err != nil {
			t.Fatal(err)
		}
		if got := odStreamMarshal(t, odStreamNext(t, formatted)); got != `{"x":1}` {
			t.Fatalf("formatted first=%q", got)
		}
		if got := odStreamMarshal(t, odStreamNext(t, formatted)); got != `{"x":2}` {
			t.Fatalf("formatted second=%q", got)
		}
	})
}

func TestStreamStopsAfterErrorAndReusesParser(t *testing.T) {
	var parser ondemand.Parser
	// Stage 1 reports unescaped characters for the whole batch before any
	// document is delivered, as C++ does.
	bad := parser.IterateMany([]byte("{\"ok\":1} {\"bad\":\"a\x01b\"} {\"later\":2}"))
	if _, err := bad.Next(); sj.CodeOf(err) != sj.CodeUnescapedChars {
		t.Fatalf("batch error=%v, want unescaped chars", err)
	}
	for range 2 {
		if _, err := bad.Next(); !errors.Is(err, io.EOF) {
			t.Fatalf("after error=%v, want EOF", err)
		}
	}
	good := parser.IterateMany([]byte(`{"next":3}`))
	if got := odStreamMarshal(t, odStreamNext(t, good)); got != `{"next":3}` {
		t.Fatalf("after error doc=%q", got)
	}
	trunc := parser.IterateMany([]byte("{\"n\":9} {\"cut\""))
	if got := odStreamMarshal(t, odStreamNext(t, trunc)); got != `{"n":9}` {
		t.Fatalf("truncated first=%q", got)
	}
	if _, err := trunc.Next(); !errors.Is(err, io.EOF) {
		t.Fatalf("truncated EOF=%v", err)
	}
	if trunc.TruncatedBytes() != 6 {
		t.Fatalf("TruncatedBytes=%d, want 6", trunc.TruncatedBytes())
	}
}

func TestStreamLazyLargeValuesAndReuse(t *testing.T) {
	record := `{"id":123,"name":"aaaaaaaa","payload":"xxxxxxxxxxxxxxxx","flag":true}`
	var b strings.Builder
	starts := make([]int, 0, 600)
	for i := range 600 {
		starts = append(starts, b.Len())
		b.WriteString(record)
		if i%97 == 0 {
			b.WriteString("\n")
		} else {
			b.WriteString(" \n ")
		}
	}
	base := []byte(b.String())
	if len(base) < 4096 {
		t.Fatalf("lazy input too small: %d", len(base))
	}

	t.Run("whitespace values and metadata", func(t *testing.T) {
		var parser ondemand.Parser
		stream := parser.IterateMany(base)
		for i := range 600 {
			doc := odStreamNext(t, stream)
			if got := odStreamMarshal(t, doc); got != record {
				t.Fatalf("doc %d=%q", i, got)
			}
			if got := string(stream.Source()); got != record {
				t.Fatalf("doc %d source=%q", i, got)
			}
			if got := stream.CurrentIndex(); got != starts[i] {
				t.Fatalf("doc %d CurrentIndex=%d, want %d", i, got, starts[i])
			}
			v, err := doc.FindField("id")
			if err != nil {
				t.Fatal(err)
			}
			if n, err := v.Uint64(); err != nil || n != 123 {
				t.Fatalf("doc %d id=%d, %v", i, n, err)
			}
		}
		if _, err := stream.Next(); !errors.Is(err, io.EOF) {
			t.Fatalf("lazy EOF=%v", err)
		}
		if stream.TruncatedBytes() != 0 {
			t.Fatalf("lazy truncated=%d", stream.TruncatedBytes())
		}
	})

	t.Run("interleaved and reused", func(t *testing.T) {
		var b1, b2 strings.Builder
		for i := range 400 {
			b1.WriteString(`{"id":`)
			b1.WriteString(strings.Repeat("1", 1+i%9))
			b1.WriteString(`,"p":"` + strings.Repeat("x", 12) + `"}` + "\n")
			b2.WriteString(`{"id":2,"p":"` + strings.Repeat("y", 12) + `"}` + "\n")
		}
		in1, in2 := []byte(b1.String()), []byte(b2.String())
		var p ondemand.Parser
		s1 := p.IterateMany(in1)
		s2 := p.IterateMany(in2)
		for i := range 400 {
			d1 := odStreamNext(t, s1)
			d2 := odStreamNext(t, s2)
			v1, err := d1.FindField("id")
			if err != nil {
				t.Fatal(err)
			}
			n1, err := v1.Uint64()
			if err != nil || n1 < 1 || n1 > 111111111 {
				t.Fatalf("stream1 doc %d id=%d, %v", i, n1, err)
			}
			v2, err := d2.FindField("id")
			if err != nil {
				t.Fatal(err)
			}
			if n2, err := v2.Uint64(); err != nil || n2 != 2 {
				t.Fatalf("stream2 doc %d id=%d, %v", i, n2, err)
			}
			if len(s1.Source()) == 0 || len(s2.Source()) == 0 {
				t.Fatal("empty source")
			}
		}
		if _, err := s1.Next(); !errors.Is(err, io.EOF) {
			t.Fatalf("s1 EOF=%v", err)
		}
		if _, err := s2.Next(); !errors.Is(err, io.EOF) {
			t.Fatalf("s2 EOF=%v", err)
		}
	})

	t.Run("batch capacity", func(t *testing.T) {
		small := `{"a":1}`
		big := `{"b":"` + strings.Repeat("z", 120) + `"}`
		input := []byte("    " + strings.Repeat(small+" ", 600) + big)
		var p ondemand.Parser
		stream := p.IterateManyWithBatchSize(input, 32)
		for i := range 600 {
			doc := odStreamNext(t, stream)
			if err := doc.Validate(); err != nil {
				t.Fatalf("doc %d validate: %v", i, err)
			}
		}
		if _, err := stream.Next(); sj.CodeOf(err) != sj.CodeCapacity {
			t.Fatalf("oversize doc err=%v, want capacity", err)
		}
		if _, err := stream.Next(); !errors.Is(err, io.EOF) {
			t.Fatalf("after capacity err=%v, want EOF", err)
		}
	})

	t.Run("truncated tail and malformed fallback", func(t *testing.T) {
		baseStr := string(base)
		for _, tc := range []struct {
			input  []byte
			count  int
			trunc  bool
			badDoc bool
		}{
			{[]byte(baseStr + `{"tail":`), 600, true, false},
			{[]byte(baseStr + `{"bad":} ` + record), 602, false, true},
		} {
			var p ondemand.Parser
			stream := p.IterateMany(tc.input)
			seen := 0
			for {
				doc, err := stream.Next()
				if errors.Is(err, io.EOF) {
					break
				}
				if err != nil {
					t.Fatalf("doc %d Next: %v", seen, err)
				}
				if seen < 600 {
					if got := odStreamMarshal(t, doc); got != record {
						t.Fatalf("doc %d=%q", seen, got)
					}
				} else if tc.badDoc && seen == 600 {
					if err := doc.Validate(); err == nil {
						t.Fatal("accepted malformed trailing document")
					}
				}
				seen++
			}
			if seen != tc.count {
				t.Fatalf("seen=%d, want %d", seen, tc.count)
			}
			if (stream.TruncatedBytes() != 0) != tc.trunc {
				t.Fatalf("TruncatedBytes=%d, want truncation=%v", stream.TruncatedBytes(), tc.trunc)
			}
		}
	})

	t.Run("number values", func(t *testing.T) {
		var p ondemand.Parser
		stream := p.IterateMany(base)
		doc := odStreamNext(t, stream)
		v, err := doc.FindField("id")
		if err != nil {
			t.Fatal(err)
		}
		if n, err := v.Int64(); err != nil || n != 123 {
			t.Fatalf("id=%d, %v", n, err)
		}
	})
}
