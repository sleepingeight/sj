package ondemand

import (
	"errors"
	"io"
	"math/rand"
	"reflect"
	"strings"
	"testing"

	"github.com/sleepingeight/sj"
)

func fallbackStreamParts(input []byte) streamParts {
	documents, starts := splitWhitespaceDocumentsInto(input, nil, nil, true)
	documents, starts, truncated, indexes := truncateWhitespaceTail(
		input, documents, starts, nil,
	)
	return streamParts{
		Documents:      documents,
		Starts:         starts,
		TruncatedBytes: truncated,
		Indexes:        indexes,
	}
}

func TestIndexedStreamSplitDifferential(t *testing.T) {
	rng := rand.New(rand.NewSource(9137))
	atoms := []string{`{"a":1}`, `[true,{"b":"x"}]`, `{"s":"quoted } text"}`, `[1,2,3]`}
	for trial := range 3000 {
		var input []byte
		count := rng.Intn(8)
		for i := range count {
			if i != 0 {
				input = append(input, ' ', '\n')
			}
			input = append(input, atoms[rng.Intn(len(atoms))]...)
		}
		if len(input) == 0 {
			continue
		}
		if trial%11 == 0 && trial%7 != 0 {
			input = append([]byte(`{}`), input...)
		}
		if trial%7 == 0 {
			input = append([]byte("\xef\xbb\xbf"), input...)
		}
		want := fallbackStreamParts(input)
		got, _, _, ok := splitIndexedContainerStreamForParser(input, nil, nil, nil, nil)
		if !ok {
			t.Fatalf("valid container stream fell back: %q", input)
		}
		if !reflect.DeepEqual(got.Documents, want.Documents) ||
			!reflect.DeepEqual(got.Starts, want.Starts) ||
			got.TruncatedBytes != want.TruncatedBytes {
			t.Fatalf(
				"input=%q: got docs=%q starts=%v truncated=%d, want docs=%q starts=%v truncated=%d",
				input,
				got.Documents,
				got.Starts,
				got.TruncatedBytes,
				want.Documents,
				want.Starts,
				want.TruncatedBytes,
			)
		}
	}
}

func TestIndexedStreamMalformedDifferential(t *testing.T) {
	rng := rand.New(rand.NewSource(51723))
	alphabet := []byte("{}[],:\"\\truefalsnul0123 \n\t\r\x00\x01")
	for range 5000 {
		input := make([]byte, rng.Intn(96))
		for i := range input {
			input[i] = alphabet[rng.Intn(len(alphabet))]
		}
		want := fallbackStreamParts(input)
		got, _, _, ok := splitIndexedContainerStreamForParser(input, nil, nil, nil, nil)
		if !ok {
			continue
		}
		if !reflect.DeepEqual(got.Documents, want.Documents) ||
			!reflect.DeepEqual(got.Starts, want.Starts) ||
			got.TruncatedBytes != want.TruncatedBytes {
			t.Fatalf(
				"input=%q: got docs=%q starts=%v truncated=%d, want docs=%q starts=%v truncated=%d",
				input,
				got.Documents,
				got.Starts,
				got.TruncatedBytes,
				want.Documents,
				want.Starts,
				want.TruncatedBytes,
			)
		}
	}
}

func streamDocErrorSig(err error) string {
	if err == nil {
		return ""
	}
	if e, ok := errors.AsType[*sj.Error](err); ok {
		return sj.CodeOf(err).String() + "@" + intString(e.Offset)
	}
	return sj.CodeOf(err).String()
}

func intString(v int64) string {
	if v == 0 {
		return "0"
	}
	neg := v < 0
	if neg {
		v = -v
	}
	var b [24]byte
	i := len(b)
	for v > 0 {
		i--
		b[i] = byte('0' + v%10)
		v /= 10
	}
	if neg {
		i--
		b[i] = '-'
	}
	return string(b[i:])
}

func TestOnDemandIndexedStreamSharedParity(t *testing.T) {
	inputs := []string{
		`{"a":1} {"b":[1,2,3]}`,
		`  {"a":1} [2]`,
		"\xef\xbb\xbf  {\"a\":1} [2]",
		`{"a":01} {"b":2}`,
		`{"a":"\xff"} {"b":2}`,
		`{"a":1,} {"b":2}`,
		`{"a":{"b":{"c":[1,2,3]}}}{"d":4}`,
		`{"t":true} {"f":false} {"n":null}`,
	}
	for _, tt := range inputs {
		input := []byte(tt)
		var p Parser
		stream := p.IterateMany(input)
		if stream.shared == nil || stream.lazyMode {
			t.Fatalf("input=%q did not retain shared indexes", tt)
		}
		for docIndex := range stream.parts {
			var fresh Parser
			wantDoc, wantErr := fresh.Iterate(stream.parts[docIndex])
			got, gotErr := stream.Next()
			if (wantErr == nil) != (gotErr == nil) {
				t.Fatalf(
					"input=%q doc %d: fresh err=%v stream err=%v",
					tt,
					docIndex,
					wantErr,
					gotErr,
				)
			}
			if wantErr != nil {
				if streamDocErrorSig(wantErr) != streamDocErrorSig(gotErr) {
					t.Fatalf(
						"input=%q doc %d: fresh err=%v stream err=%v",
						tt,
						docIndex,
						wantErr,
						gotErr,
					)
				}
				break
			}
			wantRaw, wantRawErr := wantDoc.RawJSON()
			gotRaw, gotRawErr := got.RawJSON()
			if (wantRawErr == nil) != (gotRawErr == nil) ||
				string(wantRaw) != string(gotRaw) {
				t.Fatalf("input=%q doc %d: fresh raw=%q/%v stream raw=%q/%v",
					tt, docIndex, wantRaw, wantRawErr, gotRaw, gotRawErr)
			}
			wantVal := wantDoc.Validate()
			gotVal := got.Validate()
			if (wantVal == nil) != (gotVal == nil) ||
				(wantVal != nil && sj.CodeOf(wantVal) != sj.CodeOf(gotVal)) {
				t.Fatalf("input=%q doc %d: fresh validate=%v stream validate=%v",
					tt, docIndex, wantVal, gotVal)
			}
		}
		for {
			if _, err := stream.Next(); errors.Is(err, io.EOF) {
				break
			} else if err != nil {
				t.Fatalf("input=%q drain: %v", tt, err)
			}
		}
		if p.streamShared == nil {
			t.Fatalf("input=%q did not recycle shared indexes", tt)
		}
	}
}

func TestOnDemandIndexedStreamSharedInterleavedAndReused(t *testing.T) {
	var p Parser
	first := p.IterateMany([]byte(`{"first":1} {"first":2}`))
	if first.shared == nil {
		t.Fatal("first stream missing shared indexes")
	}
	firstShared := first.shared
	second := p.IterateMany([]byte(`  [3] [4] [5]`))
	if second.shared == nil {
		t.Fatal("second stream missing shared indexes")
	}
	if second.shared == firstShared {
		t.Fatal("interleaved streams aliased shared storage")
	}
	if _, err := first.Next(); err != nil {
		t.Fatal(err)
	}
	if _, err := second.Next(); err != nil {
		t.Fatal(err)
	}
	if _, err := first.Next(); err != nil {
		t.Fatal(err)
	}
	if _, err := second.Next(); err != nil {
		t.Fatal(err)
	}
	if _, err := second.Next(); err != nil {
		t.Fatal(err)
	}
	if _, err := first.Next(); !errors.Is(err, io.EOF) {
		t.Fatalf("first EOF=%v", err)
	}
	if _, err := second.Next(); !errors.Is(err, io.EOF) {
		t.Fatalf("second EOF=%v", err)
	}
	if p.streamShared == nil {
		t.Fatal("completed streams did not recycle shared storage")
	}
	released := p.streamShared
	reused := p.IterateMany([]byte(`{"next":1}`))
	if reused.shared == nil || reused.shared != released {
		t.Fatal("next stream did not reuse recycled storage")
	}
	if _, err := reused.Next(); err != nil {
		t.Fatal(err)
	}
}

func TestFailedIndexedSplitClearsSharedDocuments(t *testing.T) {
	docScratch := make([][]byte, 4)
	_, _, _, ok := splitIndexedContainerStreamForParser(
		[]byte(`["a"2]`), nil, nil, nil, docScratch,
	)
	if ok {
		t.Fatal("malformed container stream used indexed split")
	}
	for i := range docScratch {
		if docScratch[i] != nil {
			t.Fatalf("docScratch[%d] retained caller input after failed split", i)
		}
	}
	var parser Parser
	failed := parser.IterateMany([]byte(`["a"2]`))
	for {
		_, err := failed.Next()
		if errors.Is(err, io.EOF) {
			break
		}
	}
	if parser.streamShared == nil {
		t.Fatal("failed stream did not return shared scratch")
	}
	for i, doc := range parser.streamShared.Documents[:cap(parser.streamShared.Documents)] {
		if doc != nil {
			t.Fatalf("shared documents[%d] retained caller input", i)
		}
	}
}

func TestStreamLazyWhitespaceAndChunkBoundary(t *testing.T) {
	// Cross 64-byte blocks and the 1 MiB chunk boundary with fewer documents by
	// using a longer record.
	longRecord := `{"id":123,"pad":"` + strings.Repeat("p", 300) + `"}`
	var b strings.Builder
	for i := range 3400 {
		b.WriteString(longRecord)
		if i%3 == 0 {
			b.WriteString("\n")
		} else {
			b.WriteString(" \t")
		}
	}
	input := []byte(b.String())
	if len(input) <= streamChunkSize {
		t.Fatalf("input len=%d, want > chunk boundary", len(input))
	}
	var p Parser
	stream := p.IterateMany(input)
	if !stream.lazyMode {
		t.Fatal("large stream did not use lazy mode")
	}
	for i := range 3400 {
		doc, err := stream.Next()
		if err != nil {
			t.Fatalf("doc %d: %v", i, err)
		}
		raw, err := doc.RawJSON()
		if err != nil || string(raw) != longRecord {
			t.Fatalf("doc %d raw=%q, %v", i, raw, err)
		}
		if string(stream.Source()) != longRecord {
			t.Fatalf("doc %d source mismatch", i)
		}
		if err := doc.Validate(); err != nil {
			t.Fatalf("doc %d validate: %v", i, err)
		}
	}
	if _, err := stream.Next(); !errors.Is(err, io.EOF) {
		t.Fatalf("end err=%v, want EOF", err)
	}
	if stream.TruncatedBytes() != 0 {
		t.Fatalf("truncated=%d", stream.TruncatedBytes())
	}
	if p.streamShared == nil {
		t.Fatal("lazy stream did not recycle shared state")
	}
}

func TestLazyStreamExplicitFormatsLarge(t *testing.T) {
	record := `{"id":123,"name":"aaaaaaaa","payload":"xxxxxxxxxxxxxxxx","flag":true}`
	build := func(format StreamFormat) []byte {
		var b strings.Builder
		for i := range 300 {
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
		in, _ := removeUTF8BOM(input, len(input))
		docs := splitStreamInto(in, format, nil)
		expected := streamParts{Documents: docs, TruncatedBytes: 0}
		var p Parser
		stream := p.IterateManyWithFormat(input, format)
		seen := 0
		for {
			doc, err := stream.Next()
			if errors.Is(err, io.EOF) {
				break
			}
			if err != nil {
				t.Fatalf("format %v doc %d: %v", format, seen, err)
			}
			if seen >= len(expected.Documents) {
				t.Fatalf("format %v extra doc", format)
			}
			raw, err := doc.RawJSON()
			if err != nil {
				t.Fatal(err)
			}
			if string(raw) != string(expected.Documents[seen]) {
				t.Fatalf("format %v doc %d raw=%q want %q",
					format, seen, raw, expected.Documents[seen])
			}
			if string(stream.Source()) != string(expected.Documents[seen]) {
				t.Fatalf("format %v doc %d source=%q want %q",
					format, seen, stream.Source(), expected.Documents[seen])
			}
			seen++
		}
		if seen != len(expected.Documents) {
			t.Fatalf("format %v seen=%d want %d", format, seen, len(expected.Documents))
		}
		if stream.TruncatedBytes() != 0 {
			t.Fatalf("format %v truncated=%d", format, stream.TruncatedBytes())
		}
	}
}

func TestLazyStreamInterleavedAndBatchCapacity(t *testing.T) {
	var b1, b2 strings.Builder
	for i := range 400 {
		b1.WriteString(`{"id":`)
		b1.WriteString(strings.Repeat("1", 1+i%9))
		b1.WriteString(`,"p":"` + strings.Repeat("x", 12) + `"}` + "\n")
		b2.WriteString(`{"id":2,"p":"` + strings.Repeat("y", 12) + `"}` + "\n")
	}
	in1, in2 := []byte(b1.String()), []byte(b2.String())
	if !lazyStreamEligible(in1, WhitespaceDelimited) ||
		!lazyStreamEligible(in2, WhitespaceDelimited) {
		t.Fatal("test inputs should use lazy path")
	}
	var p Parser
	s1 := p.IterateMany(in1)
	s2 := p.IterateMany(in2)
	if s1.shared == nil || s2.shared == nil || s1.shared == s2.shared {
		t.Fatal("lazy streams did not get independent shared state")
	}
	for i := range 400 {
		d1, err := s1.Next()
		if err != nil {
			t.Fatalf("stream1 doc %d: %v", i, err)
		}
		d2, err := s2.Next()
		if err != nil {
			t.Fatalf("stream2 doc %d: %v", i, err)
		}
		v1, err := d1.FindFieldUnordered("id")
		if err != nil {
			t.Fatal(err)
		}
		n1, err := v1.Uint64()
		if err != nil || n1 < 1 || n1 > 111111111 {
			t.Fatalf("stream1 id=%d, %v", n1, err)
		}
		v2, err := d2.FindFieldUnordered("id")
		if err != nil {
			t.Fatal(err)
		}
		if n2, err := v2.Uint64(); err != nil || n2 != 2 {
			t.Fatalf("stream2 id=%d, %v", n2, err)
		}
		if len(s1.Source()) == 0 || len(s2.Source()) == 0 {
			t.Fatal("empty source during interleaved lazy streams")
		}
	}
	if _, err := s1.Next(); !errors.Is(err, io.EOF) {
		t.Fatalf("stream1 EOF=%v", err)
	}
	if _, err := s2.Next(); !errors.Is(err, io.EOF) {
		t.Fatalf("stream2 EOF=%v", err)
	}
	if p.streamShared == nil {
		t.Fatal("completed lazy streams did not recycle shared state")
	}

	small := `{"a":1}`
	big := `{"b":"` + strings.Repeat("z", 120) + `"}`
	input := []byte("    " + strings.Repeat(small+" ", 600) + big)
	var bp Parser
	bs := bp.IterateManyWithBatchSize(input, 32)
	for i := range 600 {
		if _, err := bs.Next(); err != nil {
			t.Fatalf("batch doc %d: %v", i, err)
		}
	}
	if _, err := bs.Next(); sj.CodeOf(err) != sj.CodeCapacity {
		t.Fatalf("batch oversize err=%v, want capacity", err)
	}
	if _, err := bs.Next(); !errors.Is(err, io.EOF) {
		t.Fatalf("after batch err=%v, want EOF", err)
	}
}

func TestLazyStreamInvalidUTF8AndFallback(t *testing.T) {
	record := `{"id":123,"name":"aaaaaaaa","payload":"xxxxxxxxxxxxxxxx","flag":true}`
	base := strings.Repeat(record+"\n", 100)
	input := []byte(strings.Replace(base, "aaaaaaaa", "a\xffaaaaaa", 1))
	if !lazyStreamEligible(input, WhitespaceDelimited) {
		t.Fatal("invalid UTF8 input not lazy eligible")
	}
	var p Parser
	stream := p.IterateMany(input)
	doc, err := stream.Next()
	if err != nil {
		t.Fatalf("first doc error=%v, want success", err)
	}
	if _, err := doc.String(); sj.CodeOf(err) != sj.CodeUTF8 {
		t.Fatalf("first doc access error=%v, want UTF8", err)
	}
	// The failed document's error ends the stream, reported once.
	if _, err := stream.Next(); sj.CodeOf(err) != sj.CodeUTF8 {
		t.Fatalf("after UTF8 error=%v, want UTF8", err)
	}
	if _, err := stream.Next(); !errors.Is(err, io.EOF) {
		t.Fatalf("after error report=%v, want EOF", err)
	}

	// A large scalar stream uses the fallback splitter after the lazy check
	// declines the container fast path.
	scalars := []byte(strings.Repeat("1 ", 2500))
	var sp Parser
	ss := sp.IterateMany(scalars)
	if !ss.lazyMode {
		t.Fatal("large scalar stream not lazy mode")
	}
	for i := range 2500 {
		doc, err := ss.Next()
		if err != nil {
			t.Fatalf("scalar doc %d: %v", i, err)
		}
		if err := doc.Validate(); err != nil {
			t.Fatalf("scalar doc %d validate: %v", i, err)
		}
	}
	if _, err := ss.Next(); !errors.Is(err, io.EOF) {
		t.Fatalf("scalar EOF=%v", err)
	}
}

func TestLazyChunkBuffersScaleToWindow(t *testing.T) {
	record := `{"id":123,"name":"aaaaaaaa","payload":"xxxxxxxxxxxxxxxx","flag":true}`
	input := []byte(strings.Repeat(record+"\n", 600))
	var parser Parser
	stream := parser.IterateMany(input)
	for {
		if _, err := stream.Next(); errors.Is(err, io.EOF) {
			break
		} else if err != nil {
			t.Fatal(err)
		}
	}
	if parser.streamShared == nil {
		t.Fatal("lazy stream did not return shared scratch")
	}
	sh := parser.streamShared
	if cap(sh.ChunkIdx) >= streamChunkSize/2 {
		t.Fatalf("chunkIdx cap=%d for %d-byte input", cap(sh.ChunkIdx), len(input))
	}
	fullBraces := 2 * (streamChunkSize / 64)
	if cap(sh.ChunkBraces) >= fullBraces {
		t.Fatalf("chunkBraces cap=%d for %d-byte input", cap(sh.ChunkBraces), len(input))
	}
}

func TestWhitespaceStructuralIndexesDifferential(t *testing.T) {
	rng := rand.New(rand.NewSource(781))
	alphabet := []byte("{}[],:\"\\truefalsnul0123 \n\t")
	var scratch []uint32
	var startScratch []int
	for range 3000 {
		input := make([]byte, rng.Intn(160))
		for i := range input {
			input[i] = alphabet[rng.Intn(len(alphabet))]
		}
		wantIndexes, wantQuote := whitespaceStructuralIndexesScalarMode(input, nil, 0)
		gotIndexes, gotQuote := whitespaceStructuralIndexesMode(input, scratch, true)
		if (len(gotIndexes) != 0 || len(wantIndexes) != 0) &&
			!reflect.DeepEqual(gotIndexes, wantIndexes) || gotQuote != wantQuote {
			t.Fatalf("input=%q: indexes=%v quote=%d, want %v quote=%d",
				input, gotIndexes, gotQuote, wantIndexes, wantQuote)
		}
		want := fallbackStreamParts(input)
		documents, starts := splitWhitespaceDocumentsInto(input, nil, startScratch, true)
		documents, starts, truncated, indexes := truncateWhitespaceTail(
			input, documents, starts, scratch,
		)
		scratch = indexes
		startScratch = starts
		got := streamParts{Documents: documents, Starts: starts, TruncatedBytes: truncated}
		if got.TruncatedBytes != want.TruncatedBytes ||
			len(got.Documents) != len(want.Documents) ||
			!reflect.DeepEqual(got.Starts, want.Starts) {
			t.Fatalf("input=%q: reused docs=%d truncated=%d, fresh docs=%d truncated=%d",
				input, len(got.Documents), got.TruncatedBytes,
				len(want.Documents), want.TruncatedBytes)
		}
		for i := range want.Documents {
			if string(got.Documents[i]) != string(want.Documents[i]) {
				t.Fatalf("input=%q doc %d differs", input, i)
			}
		}
	}
}

func TestLazyExplicitSeparatorsMatchByteSplitter(t *testing.T) {
	record := `{"id":123,"name":"aaaaaaaa","payload":"xxxxxxxxxxxxxxxx","flag":true}`
	newlineBase := strings.Repeat(record+"\n", 200)
	commaBase := strings.Repeat(record+",", 200)
	tests := []struct {
		name   string
		format StreamFormat
		input  []byte
	}{
		{"newline trailing scalar", NewlineDelimited, []byte(newlineBase + record + " x")},
		{"newline trailing scalar no space", NewlineDelimited, []byte(newlineBase + record + "x")},
		{"comma trailing scalar", CommaDelimited, []byte(commaBase + record + " 42")},
		{"comma trailing scalar no space", CommaDelimited, []byte(commaBase + record + "x")},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			in, _ := removeUTF8BOM(tt.input, len(tt.input))
			expected := splitStreamInto(in, tt.format, nil)
			var p Parser
			stream := p.IterateManyWithFormat(tt.input, tt.format)
			if !stream.lazyMode {
				t.Fatal("test did not take lazy path")
			}
			seen := 0
			for {
				doc, err := stream.Next()
				if errors.Is(err, io.EOF) {
					break
				}
				if err != nil {
					t.Fatalf("doc %d: %v", seen, err)
				}
				if seen >= len(expected) {
					t.Fatalf("extra doc %d", seen)
				}
				var fresh Parser
				wantDoc, err := fresh.Iterate(expected[seen])
				if err != nil {
					t.Fatalf("fresh doc %d: %v", seen, err)
				}
				wantErr := wantDoc.Validate()
				gotErr := doc.Validate()
				if (wantErr == nil) != (gotErr == nil) ||
					(wantErr != nil && sj.CodeOf(wantErr) != sj.CodeOf(gotErr)) {
					t.Fatalf("doc %d validate=%v, want %v", seen, gotErr, wantErr)
				}
				seen++
			}
			if seen != len(expected) {
				t.Fatalf("docs=%d, want %d", seen, len(expected))
			}
		})
	}
}

func TestIterateManyPartialScalarStillErrors(t *testing.T) {
	var p Parser
	stream := p.IterateMany([]byte(`{} tru`))
	if _, err := stream.Next(); err != nil {
		t.Fatalf("first doc: %v", err)
	}
	doc, err := stream.Next()
	if err != nil {
		t.Fatalf("partial atom doc: %v", err)
	}
	if err := doc.Validate(); sj.CodeOf(err) != sj.CodeTAtom {
		t.Fatalf("partial atom Validate=%v, want TAtom", err)
	}
}

func TestLazyWhitespaceTrailingClosersMatchReference(t *testing.T) {
	doc := `{"a":1} `
	largeRecord := `{"id":123,"pad":"` + strings.Repeat("p", 300) + `"}`
	large := strings.Repeat(largeRecord+"\n", 3300)
	tests := []struct {
		name  string
		input []byte
	}{
		{"stray bracket final partial block", []byte(strings.Repeat(doc, 536) + "]")},
		{"stray brace final partial block", []byte(strings.Repeat(doc, 536) + "}")},
		{"multiple stray closers", []byte(strings.Repeat(doc, 536) + "] ]")},
		{"stray bracket across chunk boundary", []byte(large + "]")},
		{"stray brace across chunk boundary", []byte(large + "}")},
		{"stray bracket and space final partial block", []byte(strings.Repeat(doc, 536) + "] ")},
		{"truncated tail after docs", []byte(strings.Repeat(doc, 536) + `{"tail":`)},
		{"scalar tail after docs", []byte(strings.Repeat(doc, 536) + "true")},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			expected := fallbackStreamParts(tt.input)
			var p Parser
			stream := p.IterateMany(tt.input)
			if !stream.lazyMode {
				t.Fatal("test did not take lazy path")
			}
			seen := 0
			for {
				doc, err := stream.Next()
				if errors.Is(err, io.EOF) {
					break
				}
				if err != nil {
					t.Fatalf("doc %d: %v", seen, err)
				}
				if seen >= len(expected.Documents) {
					t.Fatalf("extra document %d", seen)
				}
				raw, err := doc.RawJSON()
				if err != nil {
					t.Fatalf("doc %d raw: %v", seen, err)
				}
				if string(raw) != string(expected.Documents[seen]) {
					t.Fatalf("doc %d raw=%q, want %q", seen, raw, expected.Documents[seen])
				}
				if got, want := stream.CurrentIndex(), expected.Starts[seen]; got != want {
					t.Fatalf("doc %d CurrentIndex=%d, want %d", seen, got, want)
				}
				if got := string(stream.Source()); got != string(expected.Documents[seen]) {
					t.Fatalf("doc %d Source=%q, want %q", seen, got, expected.Documents[seen])
				}
				seen++
			}
			if seen != len(expected.Documents) {
				t.Fatalf("documents=%d, want %d", seen, len(expected.Documents))
			}
			if got := stream.TruncatedBytes(); got != expected.TruncatedBytes {
				t.Fatalf("TruncatedBytes=%d, want %d", got, expected.TruncatedBytes)
			}
			if got, want := stream.CurrentIndex(), len(tt.input); got != want {
				t.Fatalf("EOF CurrentIndex=%d, want %d", got, want)
			}
			if got := stream.Source(); len(got) != 0 {
				t.Fatalf("EOF Source=%q, want empty", got)
			}
		})
	}
}

func TestLazyStreamInputSnapshot(t *testing.T) {
	record := `{"id":123,"name":"aaaaaaaa","payload":"xxxxxxxxxxxxxxxx","flag":true}`
	original := strings.Repeat(record+"\n", 100)
	if len(original) < 4096 {
		t.Fatal("test input should use lazy path")
	}
	input := []byte(original)
	var p Parser
	stream := p.IterateMany(input)
	if !stream.lazyMode {
		t.Fatal("test did not take lazy path")
	}
	for i := range input {
		input[i] = ' '
	}
	for i := range 100 {
		doc, err := stream.Next()
		if err != nil {
			t.Fatalf("doc %d: %v", i, err)
		}
		raw, err := doc.RawJSON()
		if err != nil || string(raw) != record {
			t.Fatalf("doc %d snapshot=%q, %v", i, raw, err)
		}
	}
	if _, err := stream.Next(); !errors.Is(err, io.EOF) {
		t.Fatalf("EOF=%v", err)
	}
}

func TestStreamReusedAllocations(t *testing.T) {
	records := `{"id":123,"name":"stream record","values":[1,2,3]}`
	containerInput := []byte(strings.Repeat(records+"\n", 16))
	scalarInput := []byte(strings.Repeat("123456789 ", 20))
	newlineInput := []byte(strings.Repeat(records+"\n", 20))
	commaInput := []byte(strings.Join(strings.Split(
		strings.TrimSpace(strings.Repeat(records+"\n", 20)), "\n"), ","))
	sequenceInput := []byte("\x1e" + strings.Join(strings.Split(
		strings.TrimSpace(strings.Repeat(records+"\n", 20)), "\n"), "\x1e") + "\n")
	lazyInput := []byte(strings.Repeat(records+"\n", 600))
	tests := []struct {
		name   string
		format StreamFormat
		input  []byte
		allocs float64
	}{
		{"indexed containers", WhitespaceDelimited, containerInput, 2},
		{"fallback scalars", WhitespaceDelimited, scalarInput, 3},
		{"comma", CommaDelimited, commaInput, 3},
		{"newline", NewlineDelimited, newlineInput, 2},
		{"sequence", JSONSequence, sequenceInput, 3},
		{"lazy whitespace", WhitespaceDelimited, lazyInput, 3},
		{"empty", WhitespaceDelimited, nil, 1},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			var parser Parser
			warm := parser.IterateManyWithFormat(tt.input, tt.format)
			for {
				if _, err := warm.Next(); errors.Is(err, io.EOF) {
					break
				} else if err != nil {
					t.Fatal(err)
				}
			}
			allocs := testing.AllocsPerRun(100, func() {
				stream := parser.IterateManyWithFormat(tt.input, tt.format)
				for {
					if _, err := stream.Next(); errors.Is(err, io.EOF) {
						break
					} else if err != nil {
						t.Fatal(err)
					}
				}
			})
			if allocs != tt.allocs {
				t.Fatalf("%s allocations=%.2f, want %.0f", tt.name, allocs, tt.allocs)
			}
		})
	}
}
