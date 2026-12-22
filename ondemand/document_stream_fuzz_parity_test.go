package ondemand_test

import (
	"errors"
	"fmt"
	"io"
	"strconv"
	"strings"
	"testing"

	"github.com/sleepingeight/sj"
	"github.com/sleepingeight/sj/dom"
	"github.com/sleepingeight/sj/ondemand"
)

// This file mirrors tests/ondemand/ondemand_document_stream_fuzz_tests.cpp and
// tests/document_stream_fuzz_test_common.h. The corpus uses a fixed seed with
// the 64-bit Mersenne Twister and the libstdc++ uniform_int_distribution
// rejection mapping. Exact documents therefore match a C++ build that uses
// libstdc++; another C++ standard library maps the same engine output to
// different integers.

const (
	dsfFixedSeed            = 0x5eed1234
	dsfBatchSize            = 512
	dsfMinimumTotalBytes    = 4096
	dsfMinimumDocumentCount = 128
)

// dsfMT19937_64 is std::mt19937_64.
type dsfMT19937_64 struct {
	state [312]uint64
	index int
}

func dsfNewMT19937_64(seed uint64) *dsfMT19937_64 {
	m := &dsfMT19937_64{index: 312}
	m.state[0] = seed
	for i := 1; i < 312; i++ {
		prev := m.state[i-1]
		m.state[i] = 6364136223846793005*(prev^(prev>>62)) + uint64(i)
	}
	return m
}

func (m *dsfMT19937_64) next() uint64 {
	if m.index >= 312 {
		for i := range 312 {
			y := m.state[i]&0xFFFFFFFF80000000 | m.state[(i+1)%312]&0x7FFFFFFF
			next := m.state[(i+156)%312] ^ (y >> 1)
			if y&1 != 0 {
				next ^= 0xB5026F5AA96619E9
			}
			m.state[i] = next
		}
		m.index = 0
	}
	y := m.state[m.index]
	m.index++
	y ^= (y >> 29) & 0x5555555555555555
	y ^= (y << 17) & 0x71D67FFFEDA60000
	y ^= (y << 37) & 0xFFF7EEE000000000
	y ^= y >> 43
	return y
}

// dsfUniformInt is std::uniform_int_distribution<int64_t> for a generator with
// the full 64-bit range, using the libstdc++ downscaling algorithm.
func dsfUniformInt(rng *dsfMT19937_64, a, b int64) int64 {
	size := uint64(b-a) + 1
	scaling := ^uint64(0) / size
	past := size * scaling
	for {
		r := rng.next()
		if r < past {
			return a + int64(r/scaling)
		}
	}
}

func dsfRandomChar(rng *dsfMT19937_64) byte {
	const alphabet = "abcdefghijklmnopqrstuvwxyz" +
		"ABCDEFGHIJKLMNOPQRSTUVWXYZ" +
		"0123456789 _-/."
	return alphabet[dsfUniformInt(rng, 0, int64(len(alphabet)-1))]
}

func dsfASCIIText(rng *dsfMT19937_64, minLength, maxLength int) string {
	length := int(dsfUniformInt(rng, int64(minLength), int64(maxLength)))
	var b strings.Builder
	b.Grow(length)
	for range length {
		b.WriteByte(dsfRandomChar(rng))
	}
	return b.String()
}

func dsfQuoteString(text string) string {
	var b strings.Builder
	b.Grow(len(text) + 2)
	b.WriteByte('"')
	for i := range len(text) {
		ch := text[i]
		if ch == '\\' || ch == '"' {
			b.WriteByte('\\')
		}
		b.WriteByte(ch)
	}
	b.WriteByte('"')
	return b.String()
}

func dsfIntegerLiteral(rng *dsfMT19937_64) string {
	return strconv.FormatInt(dsfUniformInt(rng, -1000000, 1000000), 10)
}

func dsfFloatLiteral(rng *dsfMT19937_64) string {
	whole := dsfUniformInt(rng, -250000, 250000)
	fraction := dsfUniformInt(rng, 1, 9999)
	return fmt.Sprintf("%d.%d", whole, fraction)
}

func dsfScalar(rng *dsfMT19937_64) string {
	switch dsfUniformInt(rng, 0, 4) {
	case 0:
		return dsfQuoteString(dsfASCIIText(rng, 0, 20))
	case 1:
		return dsfIntegerLiteral(rng)
	case 2:
		return dsfFloatLiteral(rng)
	case 3:
		if rng.next()&1 != 0 {
			return "true"
		}
		return "false"
	default:
		return "null"
	}
}

func dsfArray(rng *dsfMT19937_64, depth int) string {
	maxCount := int64(3)
	if depth == 0 {
		maxCount = 5
	}
	count := int(dsfUniformInt(rng, 0, maxCount))
	var b strings.Builder
	b.WriteByte('[')
	for i := range count {
		if i > 0 {
			b.WriteByte(',')
		}
		b.WriteString(dsfValue(rng, depth+1))
	}
	b.WriteByte(']')
	return b.String()
}

func dsfObject(rng *dsfMT19937_64, depth int) string {
	maxCount := int64(3)
	if depth == 0 {
		maxCount = 5
	}
	count := int(dsfUniformInt(rng, 0, maxCount))
	var b strings.Builder
	b.WriteByte('{')
	for i := range count {
		if i > 0 {
			b.WriteByte(',')
		}
		key := fmt.Sprintf("k%d_%d_%s", depth, i, dsfASCIIText(rng, 1, 6))
		b.WriteString(dsfQuoteString(key))
		b.WriteByte(':')
		b.WriteString(dsfValue(rng, depth+1))
	}
	b.WriteByte('}')
	return b.String()
}

func dsfValue(rng *dsfMT19937_64, depth int) string {
	if depth >= 3 {
		return dsfScalar(rng)
	}
	switch dsfUniformInt(rng, 0, 6) {
	case 0:
		return dsfQuoteString(dsfASCIIText(rng, 0, 20))
	case 1:
		return dsfIntegerLiteral(rng)
	case 2:
		return dsfFloatLiteral(rng)
	case 3:
		if rng.next()&1 != 0 {
			return "true"
		}
		return "false"
	case 4:
		return "null"
	case 5:
		return dsfArray(rng, depth)
	default:
		return dsfObject(rng, depth)
	}
}

func dsfDocuments() []string {
	docs := []string{
		"0", "-17", "3.125", "true", "false", "null", `"alpha beta"`,
		"[]", `[1,true,"x"]`, "{}", `{"a":1,"b":[2,3],"c":{"d":false}}`,
	}
	totalBytes := 0
	for _, doc := range docs {
		totalBytes += len(doc)
	}
	rng := dsfNewMT19937_64(dsfFixedSeed)
	for len(docs) < dsfMinimumDocumentCount || totalBytes < dsfMinimumTotalBytes {
		doc := dsfValue(rng, 0)
		docs = append(docs, doc)
		totalBytes += len(doc)
	}
	return docs
}

func dsfWrappedDocuments(docs []string) []string {
	wrapped := make([]string, len(docs))
	for i, doc := range docs {
		wrapped[i] = fmt.Sprintf(`{"id":%d,"value":%s}`, i, doc)
	}
	return wrapped
}

func dsfWhitespaceInput(docs []string) string {
	separators := []string{" ", "\n", "\r\n", "\t", " \n\t", "\r\t "}
	var b strings.Builder
	b.WriteString(" \n\t")
	for i, doc := range docs {
		b.WriteString(doc)
		if i+1 < len(docs) {
			b.WriteString(separators[i%len(separators)])
		}
	}
	b.WriteString("\n\t ")
	return b.String()
}

func dsfJSONSequenceInput(docs []string) string {
	var b strings.Builder
	for _, doc := range docs {
		b.WriteByte('\x1e')
		b.WriteString(doc)
		b.WriteByte('\n')
	}
	return b.String()
}

func dsfCommaDelimitedInput(docs []string) string {
	var b strings.Builder
	for i, doc := range docs {
		if i > 0 {
			if i%3 == 0 {
				b.WriteString(",\n")
			} else {
				b.WriteString(", ")
			}
		}
		b.WriteString(doc)
	}
	return b.String()
}

func dsfCommaDelimitedArrayInput(docs []string) string {
	var b strings.Builder
	b.WriteString(" \t\n[")
	for i, doc := range docs {
		if i > 0 {
			if i%4 == 0 {
				b.WriteString(",\n")
			} else {
				b.WriteString(", ")
			}
		}
		b.WriteString(doc)
	}
	b.WriteString("]\r\n")
	return b.String()
}

func dsfStripStreamArtifacts(format ondemand.StreamFormat, text string) string {
	start, end := 0, len(text)
	isArtifact := func(c byte) bool {
		return c == ' ' || c == '\t' || c == '\n' || c == '\r' || c == '\x1e'
	}
	for start < end && isArtifact(text[start]) {
		start++
	}
	for end > start && isArtifact(text[end-1]) {
		end--
	}
	cleaned := text[start:end]
	if format == ondemand.CommaDelimited || format == ondemand.CommaDelimitedArray {
		for len(cleaned) > 0 && cleaned[len(cleaned)-1] == ',' {
			cleaned = cleaned[:len(cleaned)-1]
			for len(cleaned) > 0 {
				c := cleaned[len(cleaned)-1]
				if c != ' ' && c != '\t' && c != '\n' && c != '\r' {
					break
				}
				cleaned = cleaned[:len(cleaned)-1]
			}
		}
	}
	return cleaned
}

func dsfCanonicalize(t *testing.T, format ondemand.StreamFormat, text string) string {
	t.Helper()
	cleaned := dsfStripStreamArtifacts(format, text)
	var p dom.Parser
	elem, err := p.Parse([]byte(cleaned))
	if err != nil {
		return "PARSE_ERROR:" + cleaned
	}
	raw, err := elem.MarshalJSON()
	if err != nil {
		return "PARSE_ERROR:" + cleaned
	}
	minified, err := sj.Minify(nil, raw)
	if err != nil {
		return "PARSE_ERROR:" + cleaned
	}
	return string(minified)
}

func TestOnDemandDocumentStreamFuzzParity(t *testing.T) {
	expectedDocuments := dsfDocuments()
	cases := []struct {
		name   string
		format ondemand.StreamFormat
		input  string
	}{
		{
			"whitespace_delimited",
			ondemand.WhitespaceDelimited,
			dsfWhitespaceInput(dsfWrappedDocuments(expectedDocuments)),
		},
		{
			"json_sequence",
			ondemand.JSONSequence,
			dsfJSONSequenceInput(dsfWrappedDocuments(expectedDocuments)),
		},
		{
			"comma_delimited",
			ondemand.CommaDelimited,
			dsfCommaDelimitedInput(dsfWrappedDocuments(expectedDocuments)),
		},
		{
			"comma_delimited_array",
			ondemand.CommaDelimitedArray,
			dsfCommaDelimitedArrayInput(dsfWrappedDocuments(expectedDocuments)),
		},
	}
	expected := dsfWrappedDocuments(expectedDocuments)
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			if len(c.input) <= dsfBatchSize*4 {
				t.Fatalf("input size %d is not larger than %d", len(c.input), dsfBatchSize*4)
			}
			for pass := range 2 {
				var p ondemand.Parser
				s := p.IterateManyWithFormatAndBatchSize([]byte(c.input), c.format, dsfBatchSize)
				index := 0
				for {
					doc, err := s.Next()
					if err != nil {
						if errors.Is(err, io.EOF) {
							break
						}
						t.Fatalf("pass %d doc %d: %v", pass, index, err)
					}
					if index >= len(expected) {
						t.Fatalf(
							"pass %d: document %d beyond the expected %d",
							pass,
							index,
							len(expected),
						)
					}
					actual, err := doc.MarshalJSON()
					if err != nil {
						t.Fatalf("pass %d doc %d marshal: %v", pass, index, err)
					}
					if got, want := dsfCanonicalize(
						t,
						c.format,
						string(actual),
					), dsfCanonicalize(
						t,
						c.format,
						expected[index],
					); got != want {
						t.Errorf("pass %d doc %d = %s, want %s", pass, index, got, want)
					}
					index++
				}
				if index != len(expected) {
					t.Errorf("pass %d documents = %d, want %d", pass, index, len(expected))
				}
			}
		})
	}
}
