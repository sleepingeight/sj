package dom_test

import (
	"encoding/base64"
	"errors"
	"io"
	"strings"
	"testing"

	"github.com/sleepingeight/sj"
	"github.com/sleepingeight/sj/dom"
)

// This file mirrors the applicable parts of tests/dom/document_stream_tests.cpp.
// C++ iterator/exception sugar and implementation-selection loops map to the
// Go Next loop. Subtests already covered by stream_test.go are not repeated.

type streamDoc struct {
	index  int
	source string
	err    error
	text   string
}

// collectStream drains a stream. The document error is recorded and the
// stream stops there, as the Go API documents.
func collectStream(s *dom.DocumentStream) []streamDoc {
	var out []streamDoc
	for {
		el, err := s.Next()
		if errors.Is(err, io.EOF) {
			break
		}
		d := streamDoc{index: s.CurrentIndex(), source: string(s.Source()), err: err}
		if err == nil {
			text, _ := el.MarshalJSON()
			d.text = string(text)
		}
		out = append(out, d)
		if err != nil {
			break
		}
	}
	return out
}

func decodeBase64(t *testing.T, s string) []byte {
	t.Helper()
	data, err := base64.StdEncoding.DecodeString(s)
	if err != nil {
		t.Fatal(err)
	}
	return data
}

func TestDOMStreamCompleteValueBeforeNextBatchPunctuationParity(t *testing.T) {
	object := `{"k":"abcdefghijklmno"}`
	for len(object) < 32 {
		object += " "
	}
	object += `,{"z":2}`
	number := "123"
	for len(number) < 32 {
		number += " "
	}
	number += "]"
	var p dom.Parser

	// The C++ test checks only the first document; the trailing
	// ",{...}" and "]" are not valid standalone documents.
	stream := p.ParseManyWithBatchSize([]byte(object), 32)
	first, err := stream.Next()
	if err != nil {
		t.Fatalf("object stream: %v", err)
	}
	if text, _ := first.MarshalJSON(); string(text) != `{"k":"abcdefghijklmno"}` {
		t.Fatalf("object doc = %s", text)
	}

	stream = p.ParseManyWithBatchSize([]byte(number), 32)
	first, err = stream.Next()
	if err != nil {
		t.Fatalf("number stream: %v", err)
	}
	if v, err := first.Int64(); err != nil || v != 123 {
		t.Fatalf("number doc = %v, %v", v, err)
	}
}

func TestDOMStreamWhitespaceOnlyMiddleBatchParity(t *testing.T) {
	json := "[1]" + strings.Repeat(" ", 61) + "[2] [3] [4]"
	var p dom.Parser
	stream := p.ParseManyWithBatchSize([]byte(json), 32)
	docs := collectStream(stream)
	if len(docs) != 4 {
		t.Fatalf("got %d documents, want 4: %+v", len(docs), docs)
	}
	for i, d := range docs {
		if d.err != nil {
			t.Fatalf("doc %d: %v", i, d.err)
		}
		wantIndex := 0
		if i > 0 {
			wantIndex = 60 + 4*i
		}
		if d.index != wantIndex {
			t.Fatalf("doc %d index = %d, want %d", i, d.index, wantIndex)
		}
	}
	if stream.TruncatedBytes() != 0 {
		t.Fatalf("truncated bytes = %d", stream.TruncatedBytes())
	}
}

func TestDOMStreamWhiteSpaceBeforeStringCutByBatchParity(t *testing.T) {
	json := `"a"` + strings.Repeat(" ", 40) + `"` + strings.Repeat("x", 24) + `" "b"`
	var p dom.Parser
	stream := p.ParseManyWithBatchSize([]byte(json), 32)
	docs := collectStream(stream)
	wantValues := []string{"a", strings.Repeat("x", 24), "b"}
	wantIndexes := []int{0, 43, 70}
	if len(docs) != 3 {
		t.Fatalf("got %d documents, want 3: %+v", len(docs), docs)
	}
	for i, d := range docs {
		if d.err != nil {
			t.Fatalf("doc %d: %v", i, d.err)
		}
		if d.index != wantIndexes[i] {
			t.Fatalf("doc %d index = %d, want %d", i, d.index, wantIndexes[i])
		}
		want, _ := dom.ParseString(`"` + wantValues[i] + `"`)
		if wantText, _ := want.MarshalJSON(); d.text != string(wantText) {
			t.Fatalf("doc %d = %s, want %s", i, d.text, wantText)
		}
	}
	if stream.TruncatedBytes() != 0 {
		t.Fatalf("truncated bytes = %d", stream.TruncatedBytes())
	}
}

func TestDOMStreamLeadingSpacesParity(t *testing.T) {
	base := strings.Repeat("[1,23] ", 15)
	for _, spaces := range []int{31, 315} {
		input := strings.Repeat(" ", spaces) + base
		var p dom.Parser
		docs := collectStream(p.ParseManyWithBatchSize([]byte(input), 32))
		if len(docs) != 15 {
			t.Fatalf("%d leading spaces: got %d documents, want 15", spaces, len(docs))
		}
		for i, d := range docs {
			if d.err != nil {
				t.Fatalf("%d leading spaces: doc %d error %v", spaces, i, d.err)
			}
		}
	}
}

func TestDOMStreamTruncationIssuesParity(t *testing.T) {
	for _, tc := range []struct {
		name      string
		base64    string
		allowDocs int // maximum successful documents; -1 means none may succeed
	}{
		{"issue1307", "AgAMACA=", -1},
		{"issue1308", "bcdtW0E=", -1},
		{"issue1311", "NSMwW1swDPw=", -1},
		{"issue1310", "ICBbIDMsMV0gIiIiIiIiICAgICAgICAgICAgICAgICAg", 4},
	} {
		t.Run(tc.name, func(t *testing.T) {
			input := decodeBase64(t, tc.base64)
			for window := 0; window <= 100; window++ {
				var p dom.Parser
				stream := p.ParseManyWithBatchSize(input, window)
				docs := collectStream(stream)
				for i, d := range docs {
					if tc.allowDocs >= 0 {
						if i < tc.allowDocs {
							if window < len(input) && d.err != nil {
								t.Fatalf("window %d doc %d: unexpected error %v", window, i, d.err)
							}
						} else if d.err == nil {
							t.Fatalf("window %d doc %d: expected an error", window, i)
						}
					} else if d.err == nil {
						t.Fatalf("window %d doc %d: expected an error", window, i)
					}
				}
			}
		})
	}
}

func TestDOMStreamScalarIndexAndSourceParity(t *testing.T) {
	var p dom.Parser
	stream := p.ParseMany([]byte("1 2 34"))
	docs := collectStream(stream)
	wantIndex := []int{0, 2, 4}
	wantSource := []string{"1", "2", "34"}
	if len(docs) != 3 {
		t.Fatalf("got %d documents", len(docs))
	}
	for i, d := range docs {
		if d.err != nil {
			t.Fatalf("doc %d: %v", i, d.err)
		}
		if d.index != wantIndex[i] || d.source != wantSource[i] {
			t.Fatalf("doc %d = index %d source %q, want %d %q",
				i, d.index, d.source, wantIndex[i], wantSource[i])
		}
	}
}

func TestDOMStreamNonASCIISeparatorSourceParity(t *testing.T) {
	input := []byte("1 \xff 2")
	var p dom.Parser
	stream := p.ParseMany(input)
	el, err := stream.Next()
	if err != nil {
		t.Fatalf("first document error: %v", err)
	}
	if !el.IsUint64() && !el.IsInt64() {
		t.Fatalf("first document type = %v", el.Type())
	}
	source := stream.Source()
	if len(source) == 0 || source[0] != '1' {
		t.Fatalf("source = %q", source)
	}
}

func TestDOMStreamCurrentIndexParity(t *testing.T) {
	base1 := "1         "
	base2 := `{"k":1}   `
	base3 := "[1,2]     "
	sourceStrings := []string{base1, base2, base3}
	var json strings.Builder
	for range 1000 {
		json.WriteString(base1)
		json.WriteString(base2)
		json.WriteString(base3)
	}
	var p dom.Parser
	stream := p.ParseManyWithBatchSize([]byte(json.String()), 32)
	count := 0
	for {
		el, err := stream.Next()
		if errors.Is(err, io.EOF) {
			break
		}
		if err != nil {
			t.Fatalf("document %d: %v", count, err)
		}
		_ = el
		if stream.CurrentIndex() != count {
			t.Fatalf("index = %d, want %d", stream.CurrentIndex(), count)
		}
		want := sourceStrings[(count/len(base1))%len(sourceStrings)]
		if strings.TrimSpace(string(stream.Source())) != strings.TrimSpace(want) {
			t.Fatalf("source = %q, want %q", stream.Source(), want)
		}
		count += len(base1)
	}
	if count != 3000*len(base1) {
		t.Fatalf("count = %d", count)
	}
}

func TestDOMStreamAdversarialSingleDocumentsParity(t *testing.T) {
	for _, input := range []string{`{"f[)`, `["this is an unclosed string ]`} {
		var p dom.Parser
		stream := p.ParseMany([]byte(input))
		count := 0
		for {
			_, err := stream.Next()
			if errors.Is(err, io.EOF) {
				break
			}
			count++
		}
		if count != 0 {
			t.Fatalf("%q: got %d documents, want 0", input, count)
		}
	}
}

func TestDOMStreamSingleDocumentAndBOMParity(t *testing.T) {
	for _, input := range []string{
		`{"hello": "world"}`,
		"\xef\xbb\xbf" + `{"hello": "world"}`,
	} {
		var p dom.Parser
		stream := p.ParseMany([]byte(input))
		docs := collectStream(stream)
		if len(docs) != 1 || docs[0].err != nil || docs[0].text != `{"hello":"world"}` {
			t.Fatalf("%q: %+v", input, docs)
		}
	}
}

func TestDOMStreamSimpleExampleParity(t *testing.T) {
	input := `[1,2,3]  {"1":1,"2":3,"4":4} [1,2,3]  `
	var p dom.Parser
	stream := p.ParseManyWithBatchSize([]byte(input), len(input))
	docs := collectStream(stream)
	if len(docs) != 3 {
		t.Fatalf("got %d documents, want 3", len(docs))
	}
	for i, d := range docs {
		if d.err != nil {
			t.Fatalf("doc %d: %v", i, d.err)
		}
	}
	if stream.TruncatedBytes() != 0 {
		t.Fatalf("truncated bytes = %d", stream.TruncatedBytes())
	}
	if stream.CurrentIndex() != 38 {
		t.Fatalf("final index = %d, want 38", stream.CurrentIndex())
	}
}

func TestDOMStreamUnquotedKeyParity(t *testing.T) {
	input := `{unquoted_key: "keys must be quoted"}`
	var p dom.Parser
	stream := p.ParseManyWithBatchSize([]byte(input), len(input))
	_, err := stream.Next()
	if err == nil {
		t.Fatal("unquoted key parsed")
	}
}

func TestDOMStreamTruncatedWindowParity(t *testing.T) {
	cases := []struct {
		input     string
		wantDocs  int
		wantTrunc int
	}{
		{`[1,2,3]  {"1":1,"2":3,"4":4} [1,2  `, 2, 6},
		{`[1,2,3]  {"1":1,"2":3,"4":4} "intentionally unclosed string  `, 2, 32},
		{`[1,2,3]  {"1":1,"2":3,"4":4} {"key":"intentionally unclosed string  `, 2, 39},
	}
	for _, tc := range cases {
		var p dom.Parser
		stream := p.ParseManyWithBatchSize([]byte(tc.input), len(tc.input))
		docs := collectStream(stream)
		if len(docs) != tc.wantDocs {
			t.Fatalf("%q: got %d documents, want %d", tc.input, len(docs), tc.wantDocs)
		}
		if got := stream.TruncatedBytes(); got != tc.wantTrunc {
			t.Fatalf("%q: truncated bytes = %d, want %d", tc.input, got, tc.wantTrunc)
		}
	}
}

func TestDOMStreamTruncatedEmptyStreamReusedParserParity(t *testing.T) {
	truncated := `{"a":1} {"b":2} {"c":`
	emptyInputs := []struct {
		input  string
		format dom.StreamFormat
	}{
		{"", dom.WhitespaceDelimited},
		{"", dom.NewlineDelimited},
		{"", dom.JSONSequence},
		{"", dom.CommaDelimited},
		{"[]", dom.CommaDelimitedArray},
		{"\xef\xbb\xbf", dom.WhitespaceDelimited},
	}
	var p dom.Parser
	for _, tc := range emptyInputs {
		stream := p.ParseMany([]byte(truncated))
		docs := collectStream(stream)
		if len(docs) != 2 {
			t.Fatalf("truncated stream: got %d documents", len(docs))
		}
		for i, d := range docs {
			if d.err != nil {
				t.Fatalf("truncated stream doc %d: %v", i, d.err)
			}
		}
		if stream.TruncatedBytes() != 5 {
			t.Fatalf("truncated bytes = %d, want 5", stream.TruncatedBytes())
		}

		stream = p.ParseManyWithFormat([]byte(tc.input), tc.format)
		count := 0
		for {
			_, err := stream.Next()
			if errors.Is(err, io.EOF) {
				break
			}
			if err != nil {
				t.Fatalf("empty input: %v", err)
			}
			count++
		}
		if count != 0 {
			t.Fatalf("empty input: %d documents", count)
		}
		if stream.TruncatedBytes() != 0 {
			t.Fatalf("empty input truncated bytes = %d, want 0", stream.TruncatedBytes())
		}
	}
}

func TestDOMStreamSourceScalarBeforeTruncatedParity(t *testing.T) {
	input := `{"id":1},12,"a,\"b",{"id":2,"s":"trunc`
	want := []string{`{"id":1}`, "12", `"a,\"b"`}
	var p dom.Parser
	stream := p.ParseManyWithFormatAndBatchSize(
		[]byte(input), dom.CommaDelimited, len(input),
	)
	docs := collectStream(stream)
	if len(docs) != 3 {
		t.Fatalf("got %d documents, want 3: %+v", len(docs), docs)
	}
	for i, d := range docs {
		if d.err != nil {
			t.Fatalf("doc %d: %v", i, d.err)
		}
		if d.source != want[i] {
			t.Fatalf("doc %d source = %q, want %q", i, d.source, want[i])
		}
	}
}

func TestDOMStreamIssue1668Parity(t *testing.T) {
	numbers := make([]string, 100)
	for i := range numbers {
		numbers[i] = itoa(i + 1)
	}
	json := "[" + strings.Join(numbers, ",") + "]"
	var p dom.Parser
	stream := p.ParseManyWithBatchSize([]byte(json), 50)
	_, err := stream.Next()
	if sj.CodeOf(err) != sj.CodeCapacity {
		t.Fatalf("error = %v, want capacity", err)
	}
	if got := stream.TruncatedBytes(); got != len(json) {
		t.Fatalf("truncated bytes = %d, want %d", got, len(json))
	}
}

func TestDOMStreamIssue1668LongParity(t *testing.T) {
	five := "[1,2,3,4,5]"
	big := "[" + strings.Join(func() []string {
		out := make([]string, 100)
		for i := range out {
			out[i] = itoa(i + 1)
		}
		return out
	}(), ",") + "]"
	json := strings.Repeat(five+" ", 6) + big
	var p dom.Parser
	stream := p.ParseManyWithBatchSize([]byte(json), 50)
	counter := 0
	for {
		el, err := stream.Next()
		if errors.Is(err, io.EOF) {
			break
		}
		if counter < 6 {
			if err != nil {
				t.Fatalf("doc %d: %v", counter, err)
			}
			fourth, err := el.At(4)
			if err != nil || fourth.MustInt64() != 5 {
				t.Fatalf("doc %d /4 = %v, %v", counter, fourth, err)
			}
		} else {
			if sj.CodeOf(err) != sj.CodeCapacity {
				t.Fatalf("doc %d error = %v, want capacity", counter, err)
			}
			if got := stream.TruncatedBytes(); got != 293 {
				t.Fatalf("truncated bytes = %d, want 293", got)
			}
		}
		counter++
		if err != nil {
			break
		}
	}
}

func TestDOMStreamSmallWindowParity(t *testing.T) {
	input := make([]byte, 0, 2047)
	input = append(input, '[')
	for i := 1; i < 1024; i++ {
		input = append(input, '1')
		if i < 1023 {
			input = append(input, ',')
		} else {
			input = append(input, ']')
		}
	}
	var p dom.Parser
	stream := p.ParseManyWithBatchSize(input, 1024)
	count := 0
	for {
		_, err := stream.Next()
		if errors.Is(err, io.EOF) {
			break
		}
		if err == nil {
			t.Fatal("expected a capacity error")
		}
		count++
	}
	if count == 2 {
		t.Fatal("expected a capacity error")
	}
}

func TestDOMStreamJSONIssue467Parity(t *testing.T) {
	for _, tc := range []struct {
		input string
		count int
	}{
		{`{"error":[],"result":{"token":"xxx"}}`, 1},
		{`{"error":[],"result":{"token":"xxx"}}{"error":[],"result":{"token":"xxx"}}`, 2},
	} {
		var p dom.Parser
		docs := collectStream(p.ParseMany([]byte(tc.input)))
		if len(docs) != tc.count {
			t.Fatalf("%q: got %d documents, want %d", tc.input, len(docs), tc.count)
		}
		for i, d := range docs {
			if d.err != nil {
				t.Fatalf("%q doc %d: %v", tc.input, i, d.err)
			}
		}
	}
}

func TestDOMStreamDocumentStreamStressParity(t *testing.T) {
	const records = 100
	var data strings.Builder
	for i := range records {
		gender := "femme"
		if i%2 != 0 {
			gender = "homme"
		}
		data.WriteString(`{"id": ` + itoa(i) + `, "name": "name` + itoa(i))
		data.WriteString(`", "gender": "` + gender + `", "ete": {"id": ` + itoa(i%10))
		data.WriteString(`, "name": "eventail` + itoa(i%10) + `"}}`)
	}
	// The C++ test sweeps 1000..1999; a representative set covers the
	// batch boundaries without repeating the sweep.
	for _, batchSize := range []int{1000, 1050, 1060, 1100, 1500, 1990} {
		var p dom.Parser
		stream := p.ParseManyWithBatchSize([]byte(data.String()), batchSize)
		count := 0
		for {
			el, err := stream.Next()
			if errors.Is(err, io.EOF) {
				break
			}
			if err != nil {
				t.Fatalf("batch %d doc %d: %v", batchSize, count, err)
			}
			idEl, err := el.Get("id")
			if err != nil || idEl.MustInt64() != int64(count) {
				t.Fatalf("batch %d doc %d id = %v, %v", batchSize, count, idEl, err)
			}
			count++
		}
		if count != records {
			t.Fatalf("batch %d: got %d documents, want %d", batchSize, count, records)
		}
	}
}

func itoa(i int) string {
	if i < 0 {
		return "-" + itoa(-i)
	}
	if i == 0 {
		return "0"
	}
	var digits [20]byte
	pos := len(digits)
	for i > 0 {
		pos--
		digits[pos] = byte('0' + i%10)
		i /= 10
	}
	return string(digits[pos:])
}

func TestDOMStreamJSONSequenceBasicsParity(t *testing.T) {
	cases := []struct {
		name  string
		input string
		count int
	}{
		{"objects with LF", "\x1e{\"a\":1}\n\x1e{\"b\":2}\n\x1e{\"c\":3}\n", 3},
		{"no trailing LF", "\x1e{\"a\":1}\x1e{\"b\":2}\x1e{\"c\":3}", 3},
		{"single document", "\x1e{\"a\":1}", 1},
		{"scalar documents", "\x1e42\n\x1e\"hello\"\n\x1etrue\n\x1enull\n\x1e[1,2,3]\n", 5},
		{"whitespace after RS", "\x1e  {\"a\":1}\n\x1e\t\n{\"b\":2}\n", 2},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			var p dom.Parser
			stream := p.ParseManyWithFormat([]byte(tc.input), dom.JSONSequence)
			count := 0
			for {
				el, err := stream.Next()
				if errors.Is(err, io.EOF) {
					break
				}
				if err != nil {
					t.Fatalf("doc %d: %v", count, err)
				}
				_ = el
				count++
			}
			if count != tc.count {
				t.Fatalf("got %d documents, want %d", count, tc.count)
			}
		})
	}
}

func TestDOMStreamJSONSequenceIndexAndSourceParity(t *testing.T) {
	var p dom.Parser
	stream := p.ParseManyWithFormat([]byte("\x1e1\n\x1e2\n"), dom.JSONSequence)
	docs := collectStream(stream)
	if len(docs) != 2 || docs[0].index != 1 || docs[1].index != 4 {
		t.Fatalf("indexes = %+v, want 1 and 4", docs)
	}

	stream = p.ParseManyWithFormat([]byte("\x1e\"hello\"\n\x1e\"world\"\n"), dom.JSONSequence)
	docs = collectStream(stream)
	if len(docs) != 2 {
		t.Fatalf("got %d documents", len(docs))
	}
	if docs[0].index != 1 || docs[0].source != `"hello"` || docs[0].text != `"hello"` {
		t.Fatalf("first = %+v", docs[0])
	}
	if docs[1].index != 10 || docs[1].source != `"world"` || docs[1].text != `"world"` {
		t.Fatalf("second = %+v", docs[1])
	}

	stream = p.ParseManyWithFormat([]byte("\x1e[1,2,3]\n\x1e{\"a\":1}\n"), dom.JSONSequence)
	docs = collectStream(stream)
	if docs[0].source != "[1,2,3]" || docs[1].source != `{"a":1}` {
		t.Fatalf("sources = %q %q", docs[0].source, docs[1].source)
	}

	// Multibatch current index and source.
	stream = p.ParseManyWithFormatAndBatchSize(
		[]byte("\x1e {\"a\":1}\n\x1e\t{\"b\":2}\n"), dom.JSONSequence, 10,
	)
	docs = collectStream(stream)
	if len(docs) != 2 || docs[0].index != 2 || docs[1].index != 12 {
		t.Fatalf("multibatch = %+v", docs)
	}
	if docs[0].source != `{"a":1}` || docs[1].source != `{"b":2}` {
		t.Fatalf("multibatch sources = %q %q", docs[0].source, docs[1].source)
	}
}

func TestDOMStreamJSONSequenceTightRSParity(t *testing.T) {
	var p dom.Parser
	stream := p.ParseManyWithFormat([]byte("\x1e[1,2]\x1e[3,4]\x1e[5,6]"), dom.JSONSequence)
	wantIndex := []int{1, 7, 13}
	for i := 0; ; i++ {
		el, err := stream.Next()
		if errors.Is(err, io.EOF) {
			if i != 3 {
				t.Fatalf("got %d documents, want 3", i)
			}
			break
		}
		if err != nil {
			t.Fatalf("doc %d: %v", i, err)
		}
		if stream.CurrentIndex() != wantIndex[i] {
			t.Fatalf("doc %d index = %d, want %d", i, stream.CurrentIndex(), wantIndex[i])
		}
		arr, err := el.Array()
		if err != nil || arr.Len() != 2 {
			t.Fatalf("doc %d array = %v, %v", i, arr, err)
		}
	}

	stream = p.ParseManyWithFormat([]byte("\x1e\"a\"\x1e\"b\"\x1e\"c\""), dom.JSONSequence)
	wantIndex = []int{1, 5, 9}
	wantString := []string{"a", "b", "c"}
	for i := 0; ; i++ {
		el, err := stream.Next()
		if errors.Is(err, io.EOF) {
			break
		}
		if err != nil {
			t.Fatalf("doc %d: %v", i, err)
		}
		if stream.CurrentIndex() != wantIndex[i] {
			t.Fatalf("doc %d index = %d, want %d", i, stream.CurrentIndex(), wantIndex[i])
		}
		if s, err := el.String(); err != nil || s != wantString[i] {
			t.Fatalf("doc %d string = %q, %v", i, s, err)
		}
	}

	stream = p.ParseManyWithFormat([]byte("\x1e{\"a\":1}\x1e[1,2]\x1e{\"b\":2}"), dom.JSONSequence)
	wantIndex = []int{1, 9, 15}
	for i := 0; ; i++ {
		_, err := stream.Next()
		if errors.Is(err, io.EOF) {
			break
		}
		if err != nil {
			t.Fatalf("doc %d: %v", i, err)
		}
		if stream.CurrentIndex() != wantIndex[i] {
			t.Fatalf("doc %d index = %d, want %d", i, stream.CurrentIndex(), wantIndex[i])
		}
	}
}

func TestDOMStreamJSONSequenceDegenerateParity(t *testing.T) {
	var p dom.Parser
	// RS-only inputs yield no documents (or an EMPTY error, which the Go API
	// reports through the first Next).
	for _, input := range []string{
		"\x1e", "\x1e\n", "\x1e\x1e", "\x1e \t\n", "\x1e\n\x1e\n\x1e\n",
	} {
		stream := p.ParseManyWithFormat([]byte(input), dom.JSONSequence)
		count := 0
		var err error
		for {
			_, err = stream.Next()
			if err != nil {
				break
			}
			count++
		}
		if count != 0 || (!errors.Is(err, io.EOF) && sj.CodeOf(err) != sj.CodeEmpty) {
			t.Fatalf("%q: count %d, err %v", input, count, err)
		}
	}

	// Leading/trailing/repeated RS separators around scalars.
	stream := p.ParseManyWithFormat([]byte("\x1e\x1e1\n\x1e\x1e\x1e2\n\x1e"), dom.JSONSequence)
	var values []int64
	for {
		el, err := stream.Next()
		if errors.Is(err, io.EOF) {
			break
		}
		if err != nil {
			t.Fatalf("repeated RS: %v", err)
		}
		values = append(values, el.MustInt64())
	}
	if len(values) != 2 || values[0] != 1 || values[1] != 2 {
		t.Fatalf("repeated RS values = %v", values)
	}

	// An unclosed string after RS is not resurrected.
	for _, input := range []string{"\r\x1e\n\"", "\x1e\""} {
		stream = p.ParseManyWithFormatAndBatchSize([]byte(input), dom.JSONSequence, 417)
		count := 0
		for {
			_, err := stream.Next()
			if err != nil {
				break
			}
			count++
		}
		if count != 0 {
			t.Fatalf("%q: got %d documents, want 0", input, count)
		}
	}

	// A complete record before an unclosed string still parses.
	stream = p.ParseManyWithFormat([]byte("\x1e1\n\x1e\"abc"), dom.JSONSequence)
	el, err := stream.Next()
	if err != nil || el.MustInt64() != 1 {
		t.Fatalf("complete record = %v, %v", el, err)
	}
	if _, err := stream.Next(); err == nil {
		t.Fatal("unclosed string parsed")
	}

	// A record larger than the window reports CAPACITY.
	stream = p.ParseManyWithFormatAndBatchSize(
		[]byte("\x1e"+strings.Repeat(" ", 40)+"\x1e1\n"), dom.JSONSequence, 32,
	)
	_, err = stream.Next()
	if sj.CodeOf(err) != sj.CodeCapacity {
		t.Fatalf("capacity error = %v", err)
	}
}

func TestDOMStreamScalarAtWindowBoundaryParity(t *testing.T) {
	for _, token := range []string{"100000", "true", "false", "null"} {
		input := strings.Repeat(token+"\n", 12)
		expected := strings.Repeat(token+"|", 12)
		for window := 32; window <= 96; window++ {
			var p dom.Parser
			stream := p.ParseManyWithBatchSize([]byte(input), window)
			var got strings.Builder
			for {
				el, err := stream.Next()
				if errors.Is(err, io.EOF) {
					break
				}
				if err != nil {
					t.Fatalf("%s window %d: %v", token, window, err)
				}
				text, err := el.MarshalJSON()
				if err != nil {
					t.Fatalf("%s window %d: %v", token, window, err)
				}
				got.Write(text)
				got.WriteByte('|')
			}
			if got.String() != expected {
				t.Fatalf("%s window %d: got %q, want %q", token, window, got.String(), expected)
			}
		}
	}
}

func TestDOMStreamParseManyNumberAsStringParity(t *testing.T) {
	input := "[123456789012345678901234]\n{\"b\": 1}\n123456789012345678901234\n"
	var p dom.Parser
	p.NumberAsString = true
	stream := p.ParseMany([]byte(input))
	count := 0
	for {
		_, err := stream.Next()
		if errors.Is(err, io.EOF) {
			break
		}
		if err != nil {
			t.Fatalf("doc %d: %v", count, err)
		}
		count++
	}
	if count != 3 {
		t.Fatalf("got %d documents, want 3", count)
	}
}

func TestDOMStreamRootNumbersParity(t *testing.T) {
	var p dom.Parser
	stream := p.ParseMany([]byte("1\n2.5\n-3e2 [4]\n\t17"))
	var got []string
	for {
		el, err := stream.Next()
		if errors.Is(err, io.EOF) {
			break
		}
		if err != nil {
			t.Fatal(err)
		}
		// C++ prints -300.0 through its ostream; MarshalJSON uses the
		// shortest round-trip form, -300.
		text, _ := el.MarshalJSON()
		got = append(got, string(text))
	}
	want := []string{"1", "2.5", "-300", "[4]", "17"}
	if strings.Join(got, "|")+"" != strings.Join(want, "|") {
		t.Fatalf("got %v, want %v", got, want)
	}
}

func TestDOMStreamSourceOnFailedDocumentParity(t *testing.T) {
	for _, input := range []string{
		`{"a":}`,
		`{"a" 1}`,
		`[1,2,]]`,
		`{"a":1} {"b":}`,
	} {
		var p dom.Parser
		stream := p.ParseManyWithBatchSize([]byte(input), dom.DefaultBatchSize)
		for {
			_, err := stream.Next()
			if errors.Is(err, io.EOF) {
				break
			}
			source := stream.Source()
			if stream.CurrentIndex() > len(input) {
				t.Fatalf("%q: index %d", input, stream.CurrentIndex())
			}
			if len(source) > len(input)-stream.CurrentIndex() {
				t.Fatalf("%q: source %q longer than the remaining input", input, source)
			}
			if err != nil {
				break
			}
		}
	}
}

func TestDOMStreamCommaDelimitedBasicsParity(t *testing.T) {
	cases := []struct {
		name  string
		input string
		count int
	}{
		{"objects", `{"a":1},{"b":2},{"c":3}`, 3},
		{"whitespace", `{"a":1} , {"b":2} , {"c":3}`, 3},
		{"arrays", `[1,2],[3,4],[5,6]`, 3},
		{"mixed types", `{"a":1},[2,3],"string",42,true,null`, 6},
		{"single document", `{"a":1}`, 1},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			var p dom.Parser
			stream := p.ParseManyWithFormat([]byte(tc.input), dom.CommaDelimited)
			count := 0
			for {
				_, err := stream.Next()
				if errors.Is(err, io.EOF) {
					break
				}
				if err != nil {
					t.Fatalf("doc %d: %v", count, err)
				}
				count++
			}
			if count != tc.count {
				t.Fatalf("got %d documents, want %d", count, tc.count)
			}
		})
	}

	var p dom.Parser
	// Nested commas are preserved.
	stream := p.ParseManyWithFormat([]byte(`{"a":[1,2,3]},{"b":{"c":4,"d":5}}`), dom.CommaDelimited)
	first, err := stream.Next()
	if err != nil {
		t.Fatal(err)
	}
	aEl, _ := first.Get("a")
	a, err := aEl.Array()
	if err != nil || a.Len() != 3 {
		t.Fatalf("first a = %v, %v", a, err)
	}
	second, err := stream.Next()
	if err != nil {
		t.Fatal(err)
	}
	bEl, _ := second.Get("b")
	cEl, _ := bEl.Get("c")
	dEl, _ := bEl.Get("d")
	if cEl.MustInt64() != 4 || dEl.MustInt64() != 5 {
		t.Fatalf("second = %v %v", cEl, dEl)
	}

	// current_index and source.
	stream = p.ParseManyWithFormat([]byte(`{"a":1},{"b":2}`), dom.CommaDelimited)
	if _, err := stream.Next(); err != nil {
		t.Fatal(err)
	}
	firstIndex := stream.CurrentIndex()
	if _, err := stream.Next(); err != nil {
		t.Fatal(err)
	}
	secondIndex := stream.CurrentIndex()
	if firstIndex != 0 || secondIndex != 8 {
		t.Fatalf("indexes = %d, %d; want 0, 8", firstIndex, secondIndex)
	}
}

func TestDOMStreamCommaDelimitedScalarIndexesParity(t *testing.T) {
	var p dom.Parser
	stream := p.ParseManyWithFormat([]byte(`1,2,"x",true,null`), dom.CommaDelimited)
	wantIndex := []int{0, 2, 4, 8, 13}
	wantText := []string{"1", "2", `"x"`, "true", "null"}
	for i := 0; ; i++ {
		el, err := stream.Next()
		if errors.Is(err, io.EOF) {
			if i != 5 {
				t.Fatalf("got %d documents, want 5", i)
			}
			break
		}
		if err != nil {
			t.Fatalf("doc %d: %v", i, err)
		}
		if stream.CurrentIndex() != wantIndex[i] {
			t.Fatalf("doc %d index = %d, want %d", i, stream.CurrentIndex(), wantIndex[i])
		}
		text, _ := el.MarshalJSON()
		if string(text) != wantText[i] {
			t.Fatalf("doc %d = %s, want %s", i, text, wantText[i])
		}
		if source := string(stream.Source()); source != wantText[i] {
			t.Fatalf("doc %d source = %q, want %q", i, source, wantText[i])
		}
	}

	// Repeated commas around scalars.
	stream = p.ParseManyWithFormat([]byte(",1,,2,"), dom.CommaDelimited)
	var values []int64
	for {
		el, err := stream.Next()
		if errors.Is(err, io.EOF) {
			break
		}
		if err != nil {
			t.Fatalf("repeated commas: %v", err)
		}
		values = append(values, el.MustInt64())
	}
	if len(values) != 2 || values[0] != 1 || values[1] != 2 {
		t.Fatalf("repeated comma values = %v", values)
	}
}

func TestDOMStreamCommaDelimitedArrayParity(t *testing.T) {
	cases := []struct {
		name  string
		input string
		count int
	}{
		{"basic", `[1,2,3]`, 3},
		{"mixed scalar types", `[1,"x",true,null]`, 4},
		{"empty", `[]`, 0},
		{"interior whitespace", `[ ]`, 0},
		{"surrounding whitespace", " \t\n[ 1 , 2 ]\r\n", 2},
		{"nested commas", `[{"a":[1,2]},[3,4]]`, 2},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			var p dom.Parser
			stream := p.ParseManyWithFormat([]byte(tc.input), dom.CommaDelimitedArray)
			count := 0
			for {
				_, err := stream.Next()
				if errors.Is(err, io.EOF) {
					break
				}
				if err != nil {
					t.Fatalf("doc %d: %v", count, err)
				}
				count++
			}
			if count != tc.count {
				t.Fatalf("got %d documents, want %d", count, tc.count)
			}
		})
	}
	for _, tc := range []struct {
		name  string
		input string
		code  sj.Code
	}{
		{"missing leading bracket", `1,2,3]`, sj.CodeTape},
		{"missing trailing bracket", `[1,2,3`, sj.CodeTape},
		{"empty input", ``, sj.CodeTape},
		{"whitespace only", `   `, sj.CodeTape},
	} {
		t.Run(tc.name, func(t *testing.T) {
			var p dom.Parser
			stream := p.ParseManyWithFormat([]byte(tc.input), dom.CommaDelimitedArray)
			_, err := stream.Next()
			if got := sj.CodeOf(err); got != tc.code {
				t.Fatalf("error = %v, want %v", err, tc.code)
			}
		})
	}
}

func TestDOMStreamJSONSequenceCapacityParity(t *testing.T) {
	var input strings.Builder
	input.WriteString("\x1e[")
	for i := range 2000 {
		input.WriteByte('1')
		if i+1 < 2000 {
			input.WriteByte(',')
		} else {
			input.WriteByte(']')
		}
	}
	input.WriteByte('\n')
	var p dom.Parser
	stream := p.ParseManyWithFormatAndBatchSize([]byte(input.String()), dom.JSONSequence, 1024)
	_, err := stream.Next()
	if sj.CodeOf(err) != sj.CodeCapacity {
		t.Fatalf("error = %v, want capacity", err)
	}
}
