package dom

import (
	"errors"
	"fmt"
	"io"
	"strings"
	"testing"

	"github.com/sleepingeight/sj"
)

func streamErrorSignature(err error) string {
	if err == nil {
		return ""
	}
	code := sj.CodeOf(err)
	if e, ok := errors.AsType[*sj.Error](err); ok {
		return fmt.Sprintf("%v@%d", code, e.Offset)
	}
	return fmt.Sprintf("%v@?", code)
}

func TestDOMIndexedStreamSharedParity(t *testing.T) {
	inputs := []string{
		`{"a":1} {"b":[1,2,3]}`,
		`  {"a":1} [2]`,
		"\xef\xbb\xbf  {\"a\":1} [2]",
		`{"bad":} {"b":2}`,
		`{"a":1} {"b":}`,
		`{"a":01} {"b":2}`,
		`{"a":"\xff"} {"b":2}`,
		`{"a":1,} {"b":2}`,
		`{"a":{"b":{"c":[1,2,3]}}}{"d":4}`,
		`{"t":true} {"f":false} {"n":null}`,
	}
	for _, tt := range inputs {
		input := []byte(tt)
		if _, ok := splitIndexedContainerStream(input, nil, nil); !ok {
			t.Fatalf("input=%q did not use indexed split", tt)
		}
		var p Parser
		stream := p.ParseMany(input)
		if stream.shared == nil || stream.lazyMode {
			t.Fatalf("input=%q did not retain shared indexes", tt)
		}
		for docIndex := range stream.parts {
			var fresh Parser
			want, wantErr := fresh.Parse(stream.parts[docIndex])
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
				if streamErrorSignature(wantErr) != streamErrorSignature(gotErr) {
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
			wantJSON, err := want.MarshalJSON()
			if err != nil {
				t.Fatal(err)
			}
			gotJSON, err := got.MarshalJSON()
			if err != nil {
				t.Fatal(err)
			}
			if string(wantJSON) != string(gotJSON) {
				t.Fatalf("input=%q doc %d: fresh=%s stream=%s", tt, docIndex, wantJSON, gotJSON)
			}
		}
		for {
			if _, err := stream.Next(); err == io.EOF {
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

func TestDOMIndexedStreamSharedInterleavedAndReused(t *testing.T) {
	var p Parser
	first := p.ParseMany([]byte(`{"first":1} {"first":2}`))
	if first.shared == nil {
		t.Fatal("first stream missing shared indexes")
	}
	firstShared := first.shared
	second := p.ParseMany([]byte(`  [3] [4] [5]`))
	if second.shared == nil {
		t.Fatal("second stream missing shared indexes")
	}
	if second.shared == firstShared {
		t.Fatal("interleaved streams aliased shared index storage")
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
		t.Fatalf("first EOF: %v", err)
	}
	if _, err := second.Next(); !errors.Is(err, io.EOF) {
		t.Fatalf("second EOF: %v", err)
	}
	if p.streamShared == nil {
		t.Fatal("completed streams did not recycle shared storage")
	}
	released := p.streamShared
	reused := p.ParseMany([]byte(`{"next":1}`))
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
		t.Fatal("malformed container stream used the indexed split")
	}
	for i := range docScratch {
		if docScratch[i] != nil {
			t.Fatalf("docScratch[%d] retained caller input after failed split", i)
		}
	}

	var parser Parser
	warm := parser.ParseMany([]byte(`{"a":1} {"b":2}`))
	for {
		if _, err := warm.Next(); err != io.EOF {
			if err == nil {
				continue
			}
			t.Fatal(err)
		}
		break
	}
	failed := parser.ParseMany([]byte(`["a"2]`))
	for {
		_, err := failed.Next()
		if err == io.EOF {
			break
		}
		if err == nil {
			continue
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
	for i, doc := range parser.streamShared.FallbackDocs[:cap(parser.streamShared.FallbackDocs)] {
		if doc != nil {
			t.Fatalf("shared fallbackDocs[%d] retained caller input", i)
		}
	}
}

func TestStreamUTF8ErrorClearsParserDocument(t *testing.T) {
	var parser Parser
	stream := parser.ParseMany([]byte("\"ok\" \x22\xff\x22"))
	if _, err := stream.Next(); err != nil {
		t.Fatalf("first doc: %v", err)
	}
	if _, err := stream.Next(); sj.CodeOf(err) != sj.CodeUTF8 {
		t.Fatalf("invalid utf8 err = %v, want UTF8", err)
	}
	if len(parser.doc.tape) != 0 || len(parser.doc.nums) != 0 ||
		len(parser.doc.strs) != 0 {
		t.Fatal("stream UTF8 error left parser document storage")
	}

	var lazyParser Parser
	record := `{"id":123,"name":"aaaaaaaa","payload":"xxxxxxxxxxxxxxxx","flag":true}`
	bad := "{\"bad\":\"\xff\"}\n"
	large := []byte(record + "\n" + bad + strings.Repeat(record+"\n", 200))
	lazy := lazyParser.ParseMany(large)
	if _, err := lazy.Next(); err != nil {
		t.Fatalf("lazy first doc: %v", err)
	}
	if len(lazyParser.doc.tape) == 0 {
		t.Fatal("lazy first doc left no parser storage")
	}
	if _, err := lazy.Next(); sj.CodeOf(err) != sj.CodeUTF8 {
		t.Fatalf("lazy invalid utf8 err = %v, want UTF8", err)
	}
	if lazy.lazy.Fallback {
		t.Fatal("lazy invalid utf8 test used fallback instead of fast path")
	}
	if len(lazyParser.doc.tape) != 0 || len(lazyParser.doc.nums) != 0 ||
		len(lazyParser.doc.strs) != 0 {
		t.Fatal("lazy stream UTF8 error left parser document storage")
	}
}
