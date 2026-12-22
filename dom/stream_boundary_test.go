package dom

import (
	"io"
	"math/rand"
	"os"
	"path/filepath"
	"reflect"
	"strconv"
	"strings"
	"testing"

	"github.com/sleepingeight/sj"
)

// Boundary matrix for the whitespace-stream splitter. Every case is checked
// against the reference composition splitWhitespaceDocuments plus
// truncateWhitespaceTail and against the public ParseMany stream, whose
// outcomes are derived by parsing each reference document on a fresh parser.
// The private fast-path implementation under test is reached only through
// splitStreamPartsReuse and the public ParseMany API.

const streamBoundaryBOM = "\xef\xbb\xbf"

type streamBoundaryBoundaryCase struct {
	name      string
	input     string
	documents []string
	starts    []int
	truncated int
}

func streamBoundaryDocsToStrings(documents [][]byte) []string {
	if len(documents) == 0 {
		return nil
	}
	out := make([]string, len(documents))
	for i, doc := range documents {
		out[i] = string(doc)
	}
	return out
}

func streamBoundaryStartsCopy(starts []int) []int {
	if len(starts) == 0 {
		return nil
	}
	out := make([]int, len(starts))
	copy(out, starts)
	return out
}

// streamBoundaryReferenceParts is the C++ document_stream batch splitter:
// the public stream must agree with it, not with the older whole-input
// approximation that the explicit tables below still cover.
func streamBoundaryReferenceParts(input []byte) ([]string, []int, int) {
	parts := splitBatchParts(input, WhitespaceDelimited, 0)
	return streamBoundaryDocsToStrings(parts.Documents),
		streamBoundaryStartsCopy(parts.Starts), parts.TruncatedBytes
}

func streamBoundaryAssertParts(
	t *testing.T,
	name string,
	input []byte,
	wantDocs []string,
	wantStarts []int,
	wantTruncated int,
) {
	t.Helper()
	for _, got := range []streamParts{
		splitStreamPartsReuse(append([]byte(nil), input...), WhitespaceDelimited, nil, nil),
		splitStreamParts(append([]byte(nil), input...), WhitespaceDelimited),
	} {
		if gotDocs := streamBoundaryDocsToStrings(
			got.Documents,
		); !reflect.DeepEqual(
			gotDocs,
			wantDocs,
		) {
			t.Fatalf("%s: input=%q documents=%q, want %q", name, input, gotDocs, wantDocs)
		}
		if gotStarts := streamBoundaryStartsCopy(
			got.Starts,
		); !reflect.DeepEqual(
			gotStarts,
			wantStarts,
		) {
			t.Fatalf("%s: input=%q starts=%v, want %v", name, input, gotStarts, wantStarts)
		}
		if got.TruncatedBytes != wantTruncated {
			t.Fatalf(
				"%s: input=%q truncatedBytes=%d, want %d",
				name,
				input,
				got.TruncatedBytes,
				wantTruncated,
			)
		}
	}
}

func streamBoundaryOutcome(err error) string {
	if err == io.EOF {
		return "EOF"
	}
	return "code" + strconv.Itoa(int(sj.CodeOf(err)))
}

func streamBoundaryTerminal(err error) string {
	if err == io.EOF {
		return "EOF"
	}
	return "ERR:" + streamBoundaryOutcome(err)
}

func streamBoundaryExpectedDOM(refDocs []string) []string {
	var out []string
	for _, doc := range refDocs {
		var p Parser
		element, err := p.Parse([]byte(doc))
		if err != nil {
			return append(out, "ERR:"+streamBoundaryOutcome(err))
		}
		rendered, err := element.MarshalJSON()
		if err != nil {
			return append(out, "ERR:"+streamBoundaryOutcome(err))
		}
		out = append(out, "OK:"+string(rendered))
	}
	return append(out, "EOF")
}

func streamBoundaryCollectDOM(stream *DocumentStream) []string {
	var out []string
	for {
		element, err := stream.Next()
		if err != nil {
			return append(out, streamBoundaryTerminal(err))
		}
		rendered, err := element.MarshalJSON()
		if err != nil {
			return append(out, "ERR:"+streamBoundaryOutcome(err))
		}
		out = append(out, "OK:"+string(rendered))
	}
}

func streamBoundaryAssertPublic(
	t *testing.T,
	name string,
	input []byte,
	refDocs []string,
	refTruncated int,
) {
	t.Helper()
	var dom Parser
	domStream := dom.ParseMany(input)
	if got, want := streamBoundaryCollectDOM(
		domStream,
	), streamBoundaryExpectedDOM(
		refDocs,
	); !reflect.DeepEqual(
		got,
		want,
	) {
		t.Fatalf("%s: input=%q DOM outcomes=%q, want %q", name, input, got, want)
	}
	if _, err := domStream.Next(); err != io.EOF {
		t.Fatalf("%s: input=%q DOM after end err=%v, want EOF", name, input, err)
	}
	if got := domStream.TruncatedBytes(); got != refTruncated {
		t.Fatalf("%s: input=%q DOM TruncatedBytes=%d, want %d", name, input, got, refTruncated)
	}

}

func streamBoundaryAssertMatchesReference(t *testing.T, name string, input []byte) {
	t.Helper()
	refDocs, _, refTruncated := streamBoundaryReferenceParts(input)
	streamBoundaryAssertPublic(t, name, input, refDocs, refTruncated)
}

func streamBoundaryRunCases(t *testing.T, cases []streamBoundaryBoundaryCase) {
	t.Helper()
	for _, tt := range cases {
		input := []byte(tt.input)
		streamBoundaryAssertParts(t, tt.name, input, tt.documents, tt.starts, tt.truncated)
		streamBoundaryAssertMatchesReference(t, tt.name, input)
	}
}

func TestStreamBoundaryBOMAndWhitespace(t *testing.T) {
	streamBoundaryRunCases(t, []streamBoundaryBoundaryCase{
		{
			"bom ws scalar",
			streamBoundaryBOM + " \t\r\n42",
			[]string{streamBoundaryBOM + " \t\r\n42"},
			[]int{0},
			0,
		},
		{
			"bom ws string adjacent array",
			streamBoundaryBOM + "  \"str\"[1]",
			[]string{streamBoundaryBOM + "  \"str\"", "[1]"},
			[]int{0, 10},
			0,
		},
		{
			"bom ws object adjacent scalar",
			streamBoundaryBOM + " \n{\"a\":1}12",
			[]string{streamBoundaryBOM + " \n{\"a\":1}", "12"},
			[]int{0, 12},
			0,
		},
		{
			"bom ws scalar adjacent array",
			streamBoundaryBOM + " 12[1]",
			[]string{streamBoundaryBOM + " 12", "[1]"},
			[]int{0, 6},
			0,
		},
		{"bom ws truncated container", streamBoundaryBOM + " {", nil, nil, 1},
		{"bom ws unclosed string", streamBoundaryBOM + " \"unclosed", nil, nil, 9},
		{
			"bom ws atom",
			streamBoundaryBOM + "\ttruefalse",
			[]string{streamBoundaryBOM + "\ttruefalse"},
			[]int{0},
			0,
		},
		{
			"whitespace before bom",
			" " + streamBoundaryBOM + "{}",
			[]string{streamBoundaryBOM, "{}"},
			[]int{1, 4},
			0,
		},
		{
			"double bom",
			streamBoundaryBOM + streamBoundaryBOM + "{}",
			[]string{streamBoundaryBOM + streamBoundaryBOM, "{}"},
			[]int{0, 6},
			0,
		},
		{
			"mid stream bom",
			"{} " + streamBoundaryBOM + "[1]",
			[]string{"{}", streamBoundaryBOM, "[1]"},
			[]int{0, 3, 6},
			0,
		},
		{
			"bom vertical tab is scalar",
			streamBoundaryBOM + "\v{}",
			[]string{streamBoundaryBOM + "\v", "{}"},
			[]int{0, 4},
			0,
		},
		{"bom partial one byte", "\xef{}", []string{"\xef", "{}"}, []int{0, 1}, 0},
		{"bom partial two bytes", "\xef\xbb\"x\"", []string{"\xef\xbb\"x\""}, []int{0}, 0},
		{
			"bom only between docs no ws",
			"{}" + streamBoundaryBOM + "[]",
			[]string{"{}", streamBoundaryBOM, "[]"},
			[]int{0, 2, 5},
			0,
		},
	})
	// An out-of-range format byte takes the whitespace path today.
	input := []byte(streamBoundaryBOM + " 42[1]")
	docs, starts := splitWhitespaceDocuments(input, nil)
	docs, starts, truncated, _ := truncateWhitespaceTail(input, docs, starts, nil)
	got := splitStreamPartsReuse(input, StreamFormat(255), nil, nil)
	if !reflect.DeepEqual(
		streamBoundaryDocsToStrings(got.Documents),
		streamBoundaryDocsToStrings(docs),
	) ||
		!reflect.DeepEqual(
			streamBoundaryStartsCopy(got.Starts),
			streamBoundaryStartsCopy(starts),
		) ||
		got.TruncatedBytes != truncated {
		t.Fatalf(
			"unknown format: documents=%q truncated=%d, want %q truncated=%d",
			streamBoundaryDocsToStrings(
				got.Documents,
			),
			got.TruncatedBytes,
			streamBoundaryDocsToStrings(docs),
			truncated,
		)
	}
}

func TestStreamBoundaryEscapedQuotesAcross64(t *testing.T) {
	rep := strings.Repeat
	firstSlash63 := "\"" + rep("a", 62) + "\\\"b\""     // backslash at 63, quote at 64
	firstQuote63 := "\"" + rep("a", 61) + "\\\"b\""     // backslash at 62, quote at 63
	firstPairStraddle := "\"" + rep("a", 62) + "\\\\\"" // backslash pair at 63-64, close at 65
	firstPairInside := "\"" + rep("a", 61) + "\\\\\""   // backslash pair at 62-63, close at 64
	escapedRun := "\"" + rep("a", 60) + rep("\\\"", 20) + "\""
	oddRun := "\"" + rep("a", 10) + rep("\\", 53) + "\"x\"" // quote at 64 is escaped
	evenRun := "\"" + rep("a", 10) + rep("\\", 54) + "\""   // quote at 65 closes
	containerEsc := "{\"k\":\"" + rep("a", 121) + "\\\"b\\\\c\"}"
	bomFirst64 := streamBoundaryBOM + "\"" + rep("a", 59) + "\\\"b\""
	bomFirst65 := streamBoundaryBOM + "\"" + rep("a", 60) + "\\\"b\""
	unclosedEsc := "{} \"" + rep("a", 60) + "\\\"tail"
	backslashEOF := "\"" + rep("a", 70) + "\\"
	pairEOF := "\"" + rep("a", 62) + "\\\\"
	containerUnclosed := "{\"k\":\"" + rep("a", 58) + "\\\"" + rep("b", 10)

	if firstSlash63[63] != '\\' || firstSlash63[64] != '"' {
		t.Fatalf("setup firstSlash63=%q, want backslash at 63 and quote at 64", firstSlash63)
	}
	if firstQuote63[63] != '"' {
		t.Fatalf("setup firstQuote63=%q, want quote at 63", firstQuote63)
	}
	if firstPairStraddle[63] != '\\' || firstPairStraddle[64] != '\\' ||
		firstPairStraddle[65] != '"' {
		t.Fatalf(
			"setup firstPairStraddle=%q, want pair at 63-64 and close at 65",
			firstPairStraddle,
		)
	}
	if oddRun[64] != '"' || evenRun[65] != '"' {
		t.Fatalf("setup oddRun=%q evenRun=%q, want quotes at 64 and 65", oddRun, evenRun)
	}
	if bomFirst64[63] != '\\' || bomFirst64[64] != '"' || bomFirst65[64] != '\\' ||
		bomFirst65[65] != '"' {
		t.Fatalf("setup bom cases=%q %q, want straddles at 63-64 and 64-65", bomFirst64, bomFirst65)
	}
	if containerEsc[127] != '\\' || containerEsc[128] != '"' {
		t.Fatalf("setup containerEsc=%q, want escaped quote at 127-128", containerEsc)
	}

	streamBoundaryRunCases(t, []streamBoundaryBoundaryCase{
		{
			"backslash at 63",
			firstSlash63 + " {}",
			[]string{firstSlash63, "{}"},
			[]int{0, len(firstSlash63) + 1},
			0,
		},
		{
			"quote at 63",
			firstQuote63 + " {}",
			[]string{firstQuote63, "{}"},
			[]int{0, len(firstQuote63) + 1},
			0,
		},
		{
			"backslash pair straddles 64",
			firstPairStraddle + " {}",
			[]string{firstPairStraddle, "{}"},
			[]int{0, len(firstPairStraddle) + 1},
			0,
		},
		{
			"backslash pair inside block",
			firstPairInside + " {}",
			[]string{firstPairInside, "{}"},
			[]int{0, len(firstPairInside) + 1},
			0,
		},
		{
			"escaped quote run across 64",
			escapedRun + " {}",
			[]string{escapedRun, "{}"},
			[]int{0, len(escapedRun) + 1},
			0,
		},
		{
			"odd backslash run quote at 64",
			oddRun + " {}",
			[]string{oddRun, "{}"},
			[]int{0, len(oddRun) + 1},
			0,
		},
		{
			"even backslash run adjacent object",
			evenRun + "{}",
			[]string{evenRun, "{}"},
			[]int{0, len(evenRun)},
			0,
		},
		{
			"container escaped quote at 127",
			containerEsc + "[]",
			[]string{containerEsc, "[]"},
			[]int{0, len(containerEsc)},
			0,
		},
		{
			"bom backslash at 63",
			bomFirst64 + " {}",
			[]string{bomFirst64, "{}"},
			[]int{0, len(bomFirst64) + 1},
			0,
		},
		{
			"bom backslash at 64",
			bomFirst65 + " {}",
			[]string{bomFirst65, "{}"},
			[]int{0, len(bomFirst65) + 1},
			0,
		},
		{
			"unclosed escaped quote across 64",
			unclosedEsc,
			[]string{"{}"},
			[]int{0},
			len(unclosedEsc) - 3,
		},
		{"backslash at eof", backslashEOF, nil, nil, len(backslashEOF)},
		{"backslash pair at eof unclosed", pairEOF, nil, nil, len(pairEOF)},
		{
			"container unclosed escaped across 64",
			containerUnclosed,
			nil,
			nil,
			len(containerUnclosed),
		},
	})
}

func TestStreamBoundaryEscapedQuoteAlignments(t *testing.T) {
	rep := strings.Repeat
	// Every filler alignment that puts a backslash or its quote on
	// either side of the 64-byte block edge, for one and two
	// backslashes before the quote.
	for filler := range 70 {
		for _, backslashes := range []int{1, 2} {
			input := "\"" + rep("a", filler) + rep("\\", backslashes) + "\"x\" []{}"
			streamBoundaryAssertMatchesReference(
				t,
				"align filler="+strconv.Itoa(filler)+" bs="+strconv.Itoa(backslashes),
				[]byte(input),
			)
		}
	}
	// Every backslash-run parity at a fixed alignment.
	for n := range 71 {
		input := "\"" + rep("a", 10) + rep("\\", n) + "\"x\" []{}"
		streamBoundaryAssertMatchesReference(t, "run bs="+strconv.Itoa(n), []byte(input))
	}
	// Escaped quotes inside containers at both block edges.
	for filler := 55; filler < 75; filler++ {
		input := "{\"k\":\"" + rep("a", filler) + "\\\"b\\\\\"}42"
		streamBoundaryAssertMatchesReference(
			t,
			"container filler="+strconv.Itoa(filler),
			[]byte(input),
		)
	}
}

func TestStreamBoundaryMixedNoWhitespace(t *testing.T) {
	streamBoundaryRunCases(t, []streamBoundaryBoundaryCase{
		{"string scalar array object atom", `"a"12[1,2]{"k":true}false`,
			[]string{`"a"`, "12", "[1,2]", `{"k":true}`, "false"}, []int{0, 3, 5, 10, 20}, 0},
		{"scalar absorbs string then object", `12[1]3"four"{"five":5}false`,
			[]string{"12", "[1]", `3"four"`, `{"five":5}`, "false"}, []int{0, 2, 5, 12, 22}, 0},
		{"array scalar object string atom", `[1]2{"a":1}"b"true`,
			[]string{"[1]", "2", `{"a":1}`, `"b"`, "true"}, []int{0, 3, 4, 11, 14}, 0},
		{"adjacent strings", `"only""strings""adjacent"`,
			[]string{`"only"`, `"strings"`, `"adjacent"`}, []int{0, 6, 15}, 0},
		{"adjacent containers", `[][]{}{}`,
			[]string{"[]", "[]", "{}", "{}"}, []int{0, 2, 4, 6}, 0},
		{"empty string then scalar", `""0`, []string{`""`, "0"}, []int{0, 2}, 0},
		{"atom array null object", `true[false]null{"x":null}`,
			[]string{"true", "[false]", "null", `{"x":null}`}, []int{0, 4, 11, 15}, 0},
		{"number adjacent string adjacent array", `123"a"[1]`,
			[]string{`123"a"`, "[1]"}, []int{0, 6}, 0},
		{"negative number adjacent array", `-1.5e3[0]`,
			[]string{"-1.5e3", "[0]"}, []int{0, 6}, 0},
		{"scalar merges two numbers", `1-2`, []string{"1-2"}, []int{0}, 0},
		{"two atoms one token", `truefalse`, []string{"truefalse"}, []int{0}, 0},
		{"null absorbs following string", `false null"x"`,
			[]string{"false", `null"x"`}, []int{0, 6}, 0},
		{"comma junk adjacent object", `{},{}`,
			[]string{"{}", ",", "{}"}, []int{0, 2, 3}, 0},
		{"nested then scalar absorbing string", `[[1]]2"b"`,
			[]string{"[[1]]", `2"b"`}, []int{0, 5}, 0},
	})
}

func TestStreamBoundaryQuoteAdjacentMalformed(t *testing.T) {
	streamBoundaryRunCases(t, []streamBoundaryBoundaryCase{
		{"scalar quote closed between docs", `{} 123"a" [1]`,
			[]string{"{}", `123"a"`, "[1]"}, []int{0, 3, 10}, 0},
		{"scalar quote unclosed kept", `123"unclosed`,
			[]string{`123"unclosed`}, []int{0}, 0},
		{"scalar quote unclosed after doc kept", `{} 123"unclosed`,
			[]string{"{}", `123"unclosed`}, []int{0, 3}, 0},
		{"scalar quote unclosed stops at array", `12"unclosed[1]`,
			[]string{`12"unclosed`, "[1]"}, []int{0, 11}, 0},
		{"quote in middle of scalar token", `12"x"34`,
			[]string{`12"x"34`}, []int{0}, 0},
		{"atom quote token", `true"a"`,
			[]string{`true"a"`}, []int{0}, 0},
		{"scalar empty string token", `0""`,
			[]string{`0""`}, []int{0}, 0},
		{"array scalar quote closed", `[123"a"]`,
			[]string{`[123"a"]`}, []int{0}, 0},
		{"array scalar quote unclosed not truncated", `[123"unclosed]`,
			[]string{`[123"unclosed]`}, []int{0}, 0},
		{"object scalar quote unclosed not truncated", `{"a":1"unclosed}`,
			[]string{`{"a":1"unclosed}`}, []int{0}, 0},
		{"object string then scalar dropped by tail rules", `{"a":1,"b"2}`,
			nil, nil, 2},
		{"colon quote scalar", `:"a" {}`,
			[]string{`:"a"`, "{}"}, []int{0, 5}, 0},
		{"string scalar quote sequence", `"a"123"unclosed[1]`,
			[]string{`"a"`, `123"unclosed`, "[1]"}, []int{0, 3, 15}, 0},
		{"scalar quote then truncated array", `123"a"[1,2`,
			[]string{`123"a"`}, []int{0}, 4},
		{"valid string quote after comma in object", `{"a":1,"b":2}`,
			[]string{`{"a":1,"b":2}`}, []int{0}, 0},
	})
	// A scalar that starts right after a closing quote inside a container
	// changes tail truncation. find_next_document_index counts it against the
	// enclosing bracket. When the malformed container is the last document
	// the reference drops it or counts the tail from the scalar. A following
	// complete document makes the backward scan keep everything.
	for _, input := range []string{
		`["a"2]`,
		`{"a":"b"2}`,
		`["a"2,3]`,
		`["a"2[3]]`,
		`[] {"a":1,"b"2}`,
		`[] ["a"2]`,
		`["a"2] []`,
		`[] ["a"2] []`,
		`{"a":1,"b"2} []`,
	} {
		t.Run(input, func(t *testing.T) {
			streamBoundaryAssertMatchesReference(t, input, []byte(input))
		})
	}
	// A long scalar whose quote sits past a block edge must not be
	// mistaken for an unclosed string start.
	longScalar := strings.Repeat("1", 70) + "\"unclosed"
	streamBoundaryRunCases(t, []streamBoundaryBoundaryCase{
		{"long scalar quote unclosed across 64", longScalar, []string{longScalar}, []int{0}, 0},
		{"long scalar quote closed across 64", strings.Repeat("1", 70) + "\"a\" []",
			[]string{strings.Repeat("1", 70) + "\"a\"", "[]"}, []int{0, 74}, 0},
	})
}

// Inside a container, a value that follows another value with no comma or
// colon separator produces a structural index whose predecessor is not an
// opener, comma, or colon. When the malformed container is the last document,
// find_next_document_index drops it as truncated. A following complete
// document makes the backward scan keep every document. The fast path must
// fall back to the reference behavior for both shapes.
func TestStreamBoundaryMalformedContainerSeparators(t *testing.T) {
	for _, input := range []string{
		`["a"2]`,
		`["a" 2]`,
		`["a"[2]]`,
		`["a"{}]`,
		`["a" "b"]`,
		`[1 2]`,
		`[true false]`,
		`[{} {}]`,
		`[[1] [2]]`,
		`{"a":1 "b":2}`,
		`{"a":{} "b":1}`,
		`[] ["a" 2]`,
		`[] [1 2]`,
		`["a" 2] []`,
		`[1 2] []`,
		`["a" "b"] []`,
		// Controls with proper separators must stay single documents.
		`["a",2]`,
		`["a","b"]`,
		`[1,2]`,
		`{"a":1,"b":2}`,
		`[[1],[2]]`,
	} {
		t.Run(input, func(t *testing.T) {
			streamBoundaryAssertMatchesReference(t, input, []byte(input))
		})
	}
}

func TestStreamBoundaryTruncationSweep(t *testing.T) {
	rep := strings.Repeat
	templates := []string{
		streamBoundaryBOM + " {\"k\":\"" + rep("a", 52) + "\\\"" + rep("b", 19) + "\\\\" +
			"\",\"n\":[1,2]}42\"tail\"[true]" + rep("z", 40) + "\"done\"{}",
		"{} 123\"unclosed[1]{\"a\":1\"b\"}[\"x\\\\y\"]true\"z\" " + rep("q", 80) + "tru",
		streamBoundaryBOM + rep(" ", 5) + "\"" + rep("s", 130) + "\\\"end\"[][]12",
	}
	for ti, template := range templates {
		for cut := 0; cut <= len(template); cut++ {
			name := "template" + strconv.Itoa(ti) + " cut=" + strconv.Itoa(cut)
			streamBoundaryAssertMatchesReference(t, name, []byte(template[:cut]))
		}
	}
}

func TestStreamBoundaryScratchReuse(t *testing.T) {
	rep := strings.Repeat
	long := rep("{\"n\":1} ", 40)
	inputs := []string{
		long,
		"42",
		"",
		" \t\r\n",
		streamBoundaryBOM + " \t",
		streamBoundaryBOM + " 42",
		"{} {",
		"{} \"abc",
		`123"unclosed`,
		rep("[1]2", 10),
		`{"a":1}12`,
		long,
		"{}",
	}
	// Direct reuse: feed each result's indexes/starts back in as the
	// next call's scratch, as the parsers do. The first result's
	// documents must survive every later call untouched.
	var scratch []uint32
	var starts []int
	var firstDocuments [][]byte
	var firstWant []string
	for i, in := range inputs {
		input := []byte(in)
		refDocs, refStarts, refTruncated := streamBoundaryReferenceParts(input)
		got := splitBatchPartsReuse(input, WhitespaceDelimited, starts, scratch)
		scratch, starts = got.Indexes, got.Starts
		if gotDocs := streamBoundaryDocsToStrings(
			got.Documents,
		); !reflect.DeepEqual(
			gotDocs,
			refDocs,
		) {
			t.Fatalf("reuse %d: input=%q documents=%q, want %q", i, input, gotDocs, refDocs)
		}
		if gotStarts := streamBoundaryStartsCopy(
			got.Starts,
		); !reflect.DeepEqual(
			gotStarts,
			refStarts,
		) {
			t.Fatalf("reuse %d: input=%q starts=%v, want %v", i, input, gotStarts, refStarts)
		}
		if got.TruncatedBytes != refTruncated {
			t.Fatalf(
				"reuse %d: input=%q truncated=%d, want %d",
				i,
				input,
				got.TruncatedBytes,
				refTruncated,
			)
		}
		if i == 0 {
			firstDocuments, firstWant = got.Documents, refDocs
		} else if gotDocs := streamBoundaryDocsToStrings(firstDocuments); !reflect.DeepEqual(
			gotDocs, firstWant,
		) {
			t.Fatalf(
				"reuse %d: first documents aliased by later call: %q, want %q",
				i,
				gotDocs,
				firstWant,
			)
		}
	}

	// Public reuse on one parser of each kind, across the same
	// shrinking/growing/truncated sequence.
	var dom Parser
	for i, in := range inputs {
		input := []byte(in)
		refDocs, _, refTruncated := streamBoundaryReferenceParts(input)
		domStream := dom.ParseMany(input)
		if got, want := streamBoundaryCollectDOM(
			domStream,
		), streamBoundaryExpectedDOM(
			refDocs,
		); !reflect.DeepEqual(
			got,
			want,
		) {
			t.Fatalf("DOM reuse %d: input=%q outcomes=%q, want %q", i, input, got, want)
		}
		if _, err := domStream.Next(); err != io.EOF {
			t.Fatalf("DOM reuse %d: after end err=%v, want EOF", i, err)
		}
		if got := domStream.TruncatedBytes(); got != refTruncated {
			t.Fatalf("DOM reuse %d: input=%q truncated=%d, want %d", i, input, got, refTruncated)
		}
	}

	// Creating a second stream on the same parser must not disturb
	// the first stream's documents.
	var dom2 Parser
	first := dom2.ParseMany([]byte(long))
	second := dom2.ParseMany([]byte(`{"other":2}42`))
	refLong, _, refLongTrunc := streamBoundaryReferenceParts([]byte(long))
	if got, want := streamBoundaryCollectDOM(
		first,
	), streamBoundaryExpectedDOM(
		refLong,
	); !reflect.DeepEqual(
		got,
		want,
	) {
		t.Fatalf("DOM interleaved first stream outcomes=%q, want %q", got, want)
	}
	if got := first.TruncatedBytes(); got != refLongTrunc {
		t.Fatalf("DOM interleaved first truncated=%d, want %d", got, refLongTrunc)
	}
	if got, want := streamBoundaryCollectDOM(
		second,
	), streamBoundaryExpectedDOM(
		[]string{`{"other":2}`, "42"},
	); !reflect.DeepEqual(
		got,
		want,
	) {
		t.Fatalf("DOM interleaved second stream outcomes=%q, want %q", got, want)
	}

	// A parser must stay usable after an erroring stream and after a
	// truncated stream, with no scratch poisoned by either.
	var dom3 Parser
	badDocs, _, _ := streamBoundaryReferenceParts([]byte(`{} tru {"later":1}`))
	bad := dom3.ParseMany([]byte(`{} tru {"later":1}`))
	if got, want := streamBoundaryCollectDOM(
		bad,
	), streamBoundaryExpectedDOM(
		badDocs,
	); !reflect.DeepEqual(
		got,
		want,
	) {
		t.Fatalf("DOM after-error setup outcomes=%q, want %q", got, want)
	}
	good := dom3.ParseMany([]byte(`{"n":9}`))
	if got, want := streamBoundaryCollectDOM(
		good,
	), streamBoundaryExpectedDOM(
		[]string{`{"n":9}`},
	); !reflect.DeepEqual(
		got,
		want,
	) {
		t.Fatalf("DOM reuse after error outcomes=%q, want %q", got, want)
	}
	trunc := dom3.ParseMany([]byte(`{"n":9} {"cut"`))
	if got, want := streamBoundaryCollectDOM(
		trunc,
	), streamBoundaryExpectedDOM(
		[]string{`{"n":9}`},
	); !reflect.DeepEqual(
		got,
		want,
	) {
		t.Fatalf("DOM reuse after truncation outcomes=%q, want %q", got, want)
	}
	if got := trunc.TruncatedBytes(); got != 6 {
		t.Fatalf("DOM reuse after truncation TruncatedBytes=%d, want 6", got)
	}

}

func TestStreamBoundaryGeneratedAdjacency(t *testing.T) {
	tokens := []string{
		`{"a":1}`, `["x\"y",2]`, `"str\\ing"`, "123", "-4.5e2", "true",
		"false", "null", "[]", "{}", `"esc\"ape"`, `[123"a"]`, `12"x"`,
		"[[[[1]]]]", `"\\"`, `{"k":"v\"v"}`, `0""`, `1e`,
	}
	separators := []string{"", " ", "\n", " \t", "\r\n "}
	prefixes := []string{
		"",
		" ",
		"\t",
		streamBoundaryBOM,
		streamBoundaryBOM + " ",
		streamBoundaryBOM + "\n\t",
		" " + streamBoundaryBOM,
	}
	tails := []string{"", "{", `"unclosed`, "[1,", "\\", `"`}
	rng := rand.New(rand.NewSource(641))
	for trial := range 240 {
		var b strings.Builder
		b.WriteString(prefixes[rng.Intn(len(prefixes))])
		count := 1 + rng.Intn(8)
		for i := range count {
			if i > 0 {
				b.WriteString(separators[rng.Intn(len(separators))])
			}
			b.WriteString(tokens[rng.Intn(len(tokens))])
		}
		b.WriteString(tails[rng.Intn(len(tails))])
		streamBoundaryAssertMatchesReference(t, "trial="+strconv.Itoa(trial), []byte(b.String()))
	}
}

func TestStreamBoundaryCorpusConcatenation(t *testing.T) {
	for _, pattern := range []string{
		"../testdata/corpus/jsonchecker/pass*.json",
		"../testdata/corpus/jsonchecker/minefield/y_*.json",
	} {
		files, err := filepath.Glob(pattern)
		if err != nil || len(files) == 0 {
			t.Fatalf("pattern %s: files=%d err=%v", pattern, len(files), err)
		}
		var noSeparator, newlineSeparated []byte
		for _, file := range files {
			data, err := os.ReadFile(file)
			if err != nil {
				t.Fatal(err)
			}
			noSeparator = append(noSeparator, data...)
			newlineSeparated = append(newlineSeparated, data...)
			newlineSeparated = append(newlineSeparated, '\n')
		}
		streamBoundaryAssertMatchesReference(t, pattern+" no separator", noSeparator)
		streamBoundaryAssertMatchesReference(t, pattern+" newline separated", newlineSeparated)
	}
}
