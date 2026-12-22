package dom_test

import (
	"strings"
	"testing"

	"github.com/sleepingeight/sj/dom"
)

// This file mirrors tests/dom/document_stream_fuzz_tests.cpp and its
// document_stream_fuzz_test_common.h generator. The MT19937-64 engine and
// seed match the C++ generator; the uniform mapping is the libstdc++ one
// (see cpp_random_test.go), so another standard library may produce a
// different but equivalent corpus.

const streamFuzzBatchSize = 512

func streamFuzzASCII(rng *mt19937_64, minLength, maxLength uint64) string {
	const alphabet = "abcdefghijklmnopqrstuvwxyz" +
		"ABCDEFGHIJKLMNOPQRSTUVWXYZ" +
		"0123456789 _-/."
	length := rng.UniformSize(minLength, maxLength)
	var text strings.Builder
	for range length {
		text.WriteByte(alphabet[rng.UniformSize(0, uint64(len(alphabet)-1))])
	}
	return text.String()
}

func quoteJSONString(text string) string {
	var quoted strings.Builder
	quoted.Grow(len(text) + 2)
	quoted.WriteByte('"')
	for i := 0; i < len(text); i++ {
		if text[i] == '\\' || text[i] == '"' {
			quoted.WriteByte('\\')
		}
		quoted.WriteByte(text[i])
	}
	quoted.WriteByte('"')
	return quoted.String()
}

func streamFuzzScalar(rng *mt19937_64) string {
	switch rng.UniformInt(0, 4) {
	case 0:
		return quoteJSONString(streamFuzzASCII(rng, 0, 20))
	case 1:
		return itoa(int(rng.UniformInt(-1000000, 1000000)))
	case 2:
		return itoa(int(rng.UniformInt(-250000, 250000))) + "." +
			itoa(int(rng.UniformInt(1, 9999)))
	case 3:
		if rng.Uint64()&1 != 0 {
			return "true"
		}
		return "false"
	default:
		return "null"
	}
}

func streamFuzzArray(rng *mt19937_64, depth int) string {
	maxCount := int64(3)
	if depth == 0 {
		maxCount = 5
	}
	count := rng.UniformInt(0, maxCount)
	var out strings.Builder
	out.WriteByte('[')
	for i := range count {
		if i > 0 {
			out.WriteByte(',')
		}
		out.WriteString(streamFuzzValue(rng, depth+1))
	}
	out.WriteByte(']')
	return out.String()
}

func streamFuzzObject(rng *mt19937_64, depth int) string {
	maxCount := int64(3)
	if depth == 0 {
		maxCount = 5
	}
	count := rng.UniformInt(0, maxCount)
	var out strings.Builder
	out.WriteByte('{')
	for i := range count {
		if i > 0 {
			out.WriteByte(',')
		}
		key := "k" + itoa(depth) + "_" + itoa(int(i)) + "_" + streamFuzzASCII(rng, 1, 6)
		out.WriteString(quoteJSONString(key))
		out.WriteByte(':')
		out.WriteString(streamFuzzValue(rng, depth+1))
	}
	out.WriteByte('}')
	return out.String()
}

func streamFuzzValue(rng *mt19937_64, depth int) string {
	if depth >= 3 {
		return streamFuzzScalar(rng)
	}
	switch rng.UniformInt(0, 6) {
	case 0:
		return quoteJSONString(streamFuzzASCII(rng, 0, 20))
	case 1:
		return itoa(int(rng.UniformInt(-1000000, 1000000)))
	case 2:
		return itoa(int(rng.UniformInt(-250000, 250000))) + "." +
			itoa(int(rng.UniformInt(1, 9999)))
	case 3:
		if rng.Uint64()&1 != 0 {
			return "true"
		}
		return "false"
	case 4:
		return "null"
	case 5:
		return streamFuzzArray(rng, depth)
	default:
		return streamFuzzObject(rng, depth)
	}
}

func streamFuzzDocuments() []string {
	docs := []string{
		"0", "-17", "3.125", "true", "false", "null",
		`"alpha beta"`, "[]", `[1,true,"x"]`, "{}",
		`{"a":1,"b":[2,3],"c":{"d":false}}`,
	}
	totalBytes := 0
	for _, doc := range docs {
		totalBytes += len(doc)
	}
	const minimumDocumentCount = 128
	const minimumTotalBytes = 4096
	rng := newMT19937_64(0x5eed1234)
	for len(docs) < minimumDocumentCount || totalBytes < minimumTotalBytes {
		doc := streamFuzzValue(rng, 0)
		docs = append(docs, doc)
		totalBytes += len(doc)
	}
	return docs
}

func streamFuzzWrapped(docs []string) []string {
	wrapped := make([]string, len(docs))
	for i, doc := range docs {
		wrapped[i] = `{"id":` + itoa(i) + `,"value":` + doc + `}`
	}
	return wrapped
}

func buildWhitespaceInput(docs []string) string {
	separators := []string{" ", "\n", "\r\n", "\t", " \n\t", "\r\t "}
	var out strings.Builder
	out.WriteString(" \n\t")
	for i, doc := range docs {
		out.WriteString(doc)
		if i+1 < len(docs) {
			out.WriteString(separators[i%len(separators)])
		}
	}
	out.WriteString("\n\t ")
	return out.String()
}

func buildJSONSequenceInput(docs []string) string {
	var out strings.Builder
	for _, doc := range docs {
		out.WriteByte(0x1e)
		out.WriteString(doc)
		out.WriteByte('\n')
	}
	return out.String()
}

func buildCommaDelimitedInput(docs []string) string {
	var out strings.Builder
	for i, doc := range docs {
		if i > 0 {
			if i%3 == 0 {
				out.WriteString(",\n")
			} else {
				out.WriteString(", ")
			}
		}
		out.WriteString(doc)
	}
	return out.String()
}

func buildCommaDelimitedArrayInput(docs []string) string {
	var out strings.Builder
	out.WriteString(" \t\n[")
	for i, doc := range docs {
		if i > 0 {
			if i%4 == 0 {
				out.WriteString(",\n")
			} else {
				out.WriteString(", ")
			}
		}
		out.WriteString(doc)
	}
	out.WriteString("]\r\n")
	return out.String()
}

func stripStreamArtifacts(format dom.StreamFormat, text string) string {
	isSpace := func(c byte) bool {
		return c == ' ' || c == '\t' || c == '\n' || c == '\r' || c == 0x1e
	}
	start, end := 0, len(text)
	for start < end && isSpace(text[start]) {
		start++
	}
	for end > start && isSpace(text[end-1]) {
		end--
	}
	cleaned := text[start:end]
	if format == dom.CommaDelimited || format == dom.CommaDelimitedArray {
		for len(cleaned) > 0 && cleaned[len(cleaned)-1] == ',' {
			cleaned = cleaned[:len(cleaned)-1]
			for len(cleaned) > 0 && (cleaned[len(cleaned)-1] == ' ' ||
				cleaned[len(cleaned)-1] == '\t' ||
				cleaned[len(cleaned)-1] == '\n' ||
				cleaned[len(cleaned)-1] == '\r') {
				cleaned = cleaned[:len(cleaned)-1]
			}
		}
	}
	return cleaned
}

func canonicalizeStreamDocument(format dom.StreamFormat, text string) string {
	cleaned := stripStreamArtifacts(format, text)
	el, err := dom.ParseString(cleaned)
	if err != nil {
		return "PARSE_ERROR:" + cleaned
	}
	out, err := el.MarshalJSON()
	if err != nil {
		return "PARSE_ERROR:" + cleaned
	}
	return string(out)
}

func TestDOMStreamFuzzCorpusParity(t *testing.T) {
	docs := streamFuzzDocuments()
	wrapped := streamFuzzWrapped(docs)
	cases := []struct {
		name     string
		format   dom.StreamFormat
		input    string
		expected []string
	}{
		{"whitespace_delimited", dom.WhitespaceDelimited, buildWhitespaceInput(wrapped), wrapped},
		{"json_sequence", dom.JSONSequence, buildJSONSequenceInput(wrapped), wrapped},
		{"comma_delimited", dom.CommaDelimited, buildCommaDelimitedInput(wrapped), wrapped},
		{
			"comma_delimited_array", dom.CommaDelimitedArray,
			buildCommaDelimitedArrayInput(wrapped), wrapped,
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if len(tc.input) <= streamFuzzBatchSize*4 {
				t.Fatalf("input too small: %d", len(tc.input))
			}
			for pass := range 2 {
				var p dom.Parser
				stream := p.ParseManyWithFormatAndBatchSize(
					[]byte(tc.input), tc.format, streamFuzzBatchSize,
				)
				index := 0
				for {
					el, err := stream.Next()
					if err != nil {
						break
					}
					if index >= len(tc.expected) {
						t.Fatalf("pass %d: more documents than expected", pass)
					}
					out, _ := el.MarshalJSON()
					got := canonicalizeStreamDocument(tc.format, string(out))
					want := canonicalizeStreamDocument(tc.format, tc.expected[index])
					if got != want {
						t.Fatalf("pass %d doc %d: got %s, want %s", pass, index, got, want)
					}
					index++
				}
				if index != len(tc.expected) {
					t.Fatalf("pass %d: got %d documents, want %d", pass, index, len(tc.expected))
				}
			}
		})
	}
}
