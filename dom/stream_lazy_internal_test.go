package dom

import (
	"io"
	"reflect"
	"strings"
	"testing"

	"github.com/sleepingeight/sj"
)

// TestLazyStreamWhitespaceMatchesReference exercises the chunked lazy path
// across a 64-byte block boundary, a 1 MiB chunk boundary, escaped strings,
// malformed input, and a truncated tail. The reference composition splits
// the whole input with the byte splitter and parses each document fresh.
func TestLazyStreamWhitespaceMatchesReference(t *testing.T) {
	if testing.Short() {
		t.Skip("large stream differential test")
	}
	record := `{"id":123,"name":"aaaaaaaa","payload":"xxxxxxxxxxxxxxxx","flag":true}`
	var b strings.Builder
	b.Grow(1<<20 + 8192)
	for i := range 15000 {
		// Mix spacing so some documents straddle block and chunk edges.
		for j := 0; j < (i*7)%11; j++ {
			if j%4 == 0 {
				b.WriteByte('\n')
			} else {
				b.WriteByte(' ')
			}
		}
		if i%97 == 0 {
			b.WriteString(`{"k":"escaped \\\" quote \\\\ and text","n":[1,2,3]}`)
		} else {
			b.WriteString(record)
		}
		b.WriteByte('\n')
	}
	base := b.String()
	streamBoundaryAssertMatchesReference(t, "large-spaced", []byte(base))
	streamBoundaryAssertMatchesReference(t, "large-escaped", []byte(strings.Repeat(
		`{"s":"a\b\"c\\d\\u0061","n":-12.5e+2}`+"\n", 900)))

	malformed := base + `{"bad":} ` + record + "\n"
	streamBoundaryAssertMatchesReference(t, "large-malformed-tail", []byte(malformed))
	truncated := base + `{"tail":`
	streamBoundaryAssertMatchesReference(t, "large-truncated-tail", []byte(truncated))
	// A leading BOM selects the eager path. Confirm large inputs still agree
	// with the reference.
	streamBoundaryAssertMatchesReference(
		t,
		"large-bom",
		append([]byte("\xef\xbb\xbf"), []byte(base)...),
	)
}

func TestLazyStreamExplicitFormatsLarge(t *testing.T) {
	if testing.Short() {
		t.Skip("large stream differential test")
	}
	record := `{"id":123,"name":"aaaaaaaa","payload":"xxxxxxxxxxxxxxxx","flag":true}`
	build := func(format StreamFormat) []byte {
		var b strings.Builder
		for i := range 15000 {
			if format == CommaDelimited && i > 0 {
				b.WriteString(" , ")
			}
			b.WriteString(record)
			if format == NewlineDelimited {
				b.WriteString(" \n \n")
			}
		}
		if format == CommaDelimited {
			b.WriteString(" ,")
		}
		return []byte(b.String())
	}
	for _, format := range []StreamFormat{CommaDelimited, NewlineDelimited} {
		input := build(format)
		expected := splitStreamParts(input, format).documents
		if len(expected) < 10000 {
			t.Fatalf("format %v: split produced %d docs", format, len(expected))
		}

		var dom Parser
		ds := dom.ParseManyWithFormat(input, format)
		domSeen := 0
		for {
			el, err := ds.Next()
			if err == io.EOF {
				break
			}
			if err != nil {
				t.Fatalf("format %v DOM doc %d: %v", format, domSeen, err)
			}
			if domSeen >= len(expected) {
				t.Fatalf("format %v extra DOM doc", format)
			}
			wantRaw := expected[domSeen]
			if string(ds.Source()) != string(wantRaw) {
				t.Fatalf("format %v DOM doc %d source mismatch", format, domSeen)
			}
			if got, want := ds.CurrentIndex(), cap(input)-cap(wantRaw); got != want {
				t.Fatalf("format %v DOM doc %d index=%d want %d", format, domSeen, got, want)
			}
			if v, err := el.Get("id"); err != nil {
				t.Fatalf("format %v DOM doc %d id: %v", format, domSeen, err)
			} else if n, err := v.Uint64(); err != nil || n != 123 {
				t.Fatalf("format %v DOM doc %d id=%d,%v", format, domSeen, n, err)
			}
			domSeen++
		}
		if domSeen != len(expected) {
			t.Fatalf("format %v count DOM=%d want %d", format, domSeen, len(expected))
		}
		if _, err := ds.Next(); err != io.EOF {
			t.Fatalf("format %v DOM after EOF: %v", format, err)
		}
		if ds.TruncatedBytes() != 0 {
			t.Fatalf("format %v explicit format truncated bytes nonzero", format)
		}
	}
}

func TestLazyStreamInterleavedAndReuse(t *testing.T) {
	var b1, b2 strings.Builder
	for i := range 400 {
		b1.WriteString(`{"id":`)
		b1.WriteString(strings.Repeat("1", 1+(i%9)))
		b1.WriteString(`,"p":"` + strings.Repeat("x", 12) + `"}` + "\n")
		b2.WriteString(`{"id":2,"p":"` + strings.Repeat("y", 12) + `"}` + "\n")
	}
	in1, in2 := []byte(b1.String()), []byte(b2.String())
	if !lazyStreamEligible(in1, WhitespaceDelimited) ||
		!lazyStreamEligible(in2, WhitespaceDelimited) {
		t.Fatal("test inputs should use the lazy stream path")
	}
	var p Parser
	s1 := p.ParseMany(in1)
	s2 := p.ParseMany(in2)
	if s1.shared == nil || s2.shared == nil || s1.shared == s2.shared {
		t.Fatal("lazy streams did not get independent shared state")
	}
	for i := range 400 {
		el1, err := s1.Next()
		if err != nil {
			t.Fatalf("stream1 doc %d: %v", i, err)
		}
		el2, err := s2.Next()
		if err != nil {
			t.Fatalf("stream2 doc %d: %v", i, err)
		}
		v1, err := el1.Get("id")
		if err != nil {
			t.Fatal(err)
		}
		n1, err := v1.Uint64()
		if err != nil {
			t.Fatal(err)
		}
		v2, err := el2.Get("id")
		if err != nil {
			t.Fatal(err)
		}
		n2, err := v2.Uint64()
		if err != nil || n2 != 2 {
			t.Fatalf("stream2 id=%d,%v", n2, err)
		}
		if n1 < 1 || n1 > 111111111 {
			t.Fatalf("stream1 id=%d", n1)
		}
		if len(s1.Source()) == 0 || len(s2.Source()) == 0 {
			t.Fatal("empty source during interleaved lazy streams")
		}
	}
	if _, err := s1.Next(); err != io.EOF {
		t.Fatalf("stream1 EOF: %v", err)
	}
	if _, err := s2.Next(); err != io.EOF {
		t.Fatalf("stream2 EOF: %v", err)
	}
	if p.streamShared == nil {
		t.Fatal("completed lazy streams did not recycle shared state")
	}
}

func TestLazyStreamBatchCapacityLarge(t *testing.T) {
	small := `{"a":1}`
	big := `{"b":"` + strings.Repeat("z", 120) + `"}`
	input := []byte("    " + strings.Repeat(small+" ", 600) + big)
	if !lazyStreamEligible(input, WhitespaceDelimited) {
		t.Fatal("test input should use the lazy stream path")
	}
	var dp Parser
	ds := dp.ParseManyWithBatchSize(input, 32)
	for i := range 600 {
		if _, err := ds.Next(); err != nil {
			t.Fatalf("DOM doc %d: %v", i, err)
		}
	}
	if _, err := ds.Next(); sj.CodeOf(err) != sj.CodeCapacity {
		t.Fatalf("DOM oversize doc err=%v, want CAPACITY", err)
	}
	if _, err := ds.Next(); err != io.EOF {
		t.Fatalf("DOM after capacity err=%v, want EOF", err)
	}
}

func TestLazyExplicitSeparatorAfterLastDocument(t *testing.T) {
	record := `{"id":123,"name":"aaaaaaaa","payload":"xxxxxxxxxxxxxxxx","flag":true}`
	check := func(t *testing.T, name string, format StreamFormat, input []byte) {
		t.Helper()
		refDocs := splitStreamParts(input, format).documents
		want := streamBoundaryExpectedDOM(streamBoundaryDocsToStrings(refDocs))
		var parser Parser
		stream := parser.ParseManyWithFormat(input, format)
		if !stream.lazyMode {
			t.Fatalf("%s did not use the lazy stream path", name)
		}
		el, err := stream.Next()
		if err != nil {
			t.Fatalf("%s first document: %v", name, err)
		}
		if stream.lazy.fallback {
			t.Fatalf("%s declined the lazy fast path", name)
		}
		rendered, err := el.MarshalJSON()
		if err != nil {
			t.Fatalf("%s first MarshalJSON: %v", name, err)
		}
		got := append([]string{"OK:" + string(rendered)},
			streamBoundaryCollectDOM(stream)...)
		if !reflect.DeepEqual(got, want) {
			t.Fatalf("%s outcomes differ from eager splitter", name)
		}
		if _, err := stream.Next(); err != io.EOF {
			t.Fatalf("%s after end = %v, want EOF", name, err)
		}
	}

	newlineBase := strings.Repeat(record+"\n", 200)
	commaBase := strings.Repeat(record+",", 200)
	check(t, "newline trailing scalar", NewlineDelimited,
		[]byte(newlineBase+record+" x"))
	check(t, "newline trailing scalar no space", NewlineDelimited,
		[]byte(newlineBase+record+"x"))
	check(t, "comma trailing scalar", CommaDelimited,
		[]byte(commaBase+record+" 42"))
	check(t, "comma trailing scalar no space", CommaDelimited,
		[]byte(commaBase+record+"x"))

	target := streamChunkSize
	pLen := target - len(record) - 1
	prefix := []byte(`{"p":"` + strings.Repeat("a", pLen-8) + `"}`)
	if len(prefix) != pLen {
		t.Fatalf("prefix length = %d, want %d", len(prefix), pLen)
	}
	for _, tt := range []struct {
		name   string
		format StreamFormat
		sep    string
	}{
		{"newline across chunk without separator", NewlineDelimited, "\n"},
		{"comma across chunk without separator", CommaDelimited, ","},
	} {
		t.Run(tt.name, func(t *testing.T) {
			input := make([]byte, 0, len(prefix)+len(tt.sep)+2*len(record)+len(tt.sep))
			input = append(input, prefix...)
			input = append(input, tt.sep...)
			input = append(input, record...)
			input = append(input, record...)
			input = append(input, tt.sep...)
			check(t, tt.name, tt.format, input)

			valid := make([]byte, 0, len(input))
			valid = append(valid, prefix...)
			valid = append(valid, tt.sep...)
			valid = append(valid, record...)
			valid = append(valid, tt.sep...)
			valid = append(valid, record...)
			valid = append(valid, tt.sep...)
			check(t, tt.name+" valid", tt.format, valid)
		})
	}
}

func TestLazyChunkBuffersScaleToWindow(t *testing.T) {
	record := `{"id":123,"name":"aaaaaaaa","payload":"xxxxxxxxxxxxxxxx","flag":true}`
	input := []byte(strings.Repeat(record+"\n", 600))
	var parser Parser
	stream := parser.ParseMany(input)
	for {
		if _, err := stream.Next(); err == io.EOF {
			break
		} else if err != nil {
			t.Fatal(err)
		}
	}
	if parser.streamShared == nil {
		t.Fatal("lazy stream did not return shared scratch")
	}
	sh := parser.streamShared
	if cap(sh.chunkIdx) >= streamChunkSize/2 {
		t.Fatalf("chunkIdx capacity = %d for %d-byte input, want scaled capacity",
			cap(sh.chunkIdx), len(input))
	}
	fullBraces := 2 * (streamChunkSize / 64)
	if cap(sh.chunkBraces) >= fullBraces {
		t.Fatalf("chunkBraces capacity = %d for %d-byte input, want scaled capacity",
			cap(sh.chunkBraces), len(input))
	}
}
