//nolint:lll // Verbatim C++ JSON inputs and long test tables.
package ondemand_test

import (
	"errors"
	"fmt"
	"io"
	"slices"
	"strconv"
	"strings"
	"testing"

	"github.com/sleepingeight/sj"
	"github.com/sleepingeight/sj/dom"
	"github.com/sleepingeight/sj/ondemand"
)

// This file mirrors tests/ondemand/ondemand_document_stream_tests.cpp. The C++
// document_stream::iterator collapses to DocumentStream.Next plus
// CurrentIndex/Source/TruncatedBytes, and document_reference collapses to
// Document. Implementation-dispatch loops run once because Go has a single
// implementation. Threading, move assignment, iterators and static-reflection
// cases are classified in the audit.

// odsDrain iterates s to the end and returns the number of documents and the
// first non-EOF error.
func odsDrain(s *ondemand.DocumentStream) (int, error) {
	count := 0
	for {
		_, err := s.Next()
		if errors.Is(err, io.EOF) {
			return count, nil
		}
		if err != nil {
			return count, err
		}
		count++
	}
}

func odsNext(t *testing.T, s *ondemand.DocumentStream) *ondemand.Document {
	t.Helper()
	doc, err := s.Next()
	if err != nil {
		t.Fatalf("Next: %v", err)
	}
	return doc
}

// odsNextRecover calls Next and turns a panic into a test failure with an
// error, so a broken stream does not abort the whole package run.
func odsNextRecover(t *testing.T, s *ondemand.DocumentStream) (doc *ondemand.Document, err error) {
	t.Helper()
	defer func() {
		if r := recover(); r != nil {
			t.Errorf("panic from Next: %v", r)
			err = fmt.Errorf("panic: %v", r)
		}
	}()
	return s.Next()
}

func odsRequireMetadata(t *testing.T, s *ondemand.DocumentStream, index int, source string) {
	t.Helper()
	if got := s.CurrentIndex(); got != index {
		t.Errorf("current_index = %d, want %d", got, index)
	}
	if got := string(s.Source()); got != source {
		t.Errorf("source = %q, want %q", got, source)
	}
}

func odsRequireEOF(t *testing.T, s *ondemand.DocumentStream) {
	t.Helper()
	if _, err := s.Next(); !errors.Is(err, io.EOF) {
		t.Errorf("Next = %v, want EOF", err)
	}
}

func TestOnDemandStreamBasicsParity(t *testing.T) {
	t.Run("truncated_utf8", func(t *testing.T) {
		var p ondemand.Parser
		s := p.IterateMany([]byte("\"document1\" \xC3"))
		doc := odsNext(t, s)
		if _, err := doc.String(); err != nil {
			t.Fatalf("first document: %v", err)
		}
		if doc2, err := s.Next(); err == nil {
			if _, serr := doc2.String(); serr == nil {
				t.Error("second document parsed, want an error")
			}
		}
	})

	t.Run("issue1729", func(t *testing.T) {
		input := `{
	"t": 5649,
	"ng": 5,
	"lu": 4086,
	"g": [{
			"t": "Temps",
			"xvy": 0,
			"pd": 60,
			"sz": 3,
			"l": [
				"Low Temp",
				"High Temp",
				"Smooth Avg"
			],
			"c": [
				"green",
				"orange",
				"cyan"
			],
			"d": [
				80.48750305,
				80.82499694,
				80.65625
			]
		},
		{
			"t": "Pump Status",
			"xvy": 0,
			"pd": 60,
			"sz": 3,
			"l": [
				"Pump",
				"Thermal",
				"Light"
			],
			"c": [
				"green",
				"orange",
				"cyan"
			],
			"d": [
				0,
				0,
				0
			]
		},
		{
			"t": "Lux",
			"xvy": 0,
			"pd": 60,
			"sz": 4,
			"l": [
				"Value",
				"Smooth",
				"Low",
				"High"
			],
			"c": [
				"green",
				"orange",
				"cyan",
				"yellow"
			],
			"d": [
				2274.62939453,
				2277.45947265,
				4050,
				4500
			]
		},
		{
			"t": "Temp Diff",
			"xvy": 0,
			"pd": 60,
			"sz": 4,
			"l": [
				"dFarenheit",
				"sum",
				"Low",
				"High"
			],
			"c": [
				"green",
				"orange",
				"cyan",
				"yellow"
			],
			"d": [
				0,
				0,
				0.5,
				10
			]
		},
		{
			"t": "Power",
			"xvy": 0,
			"pd": 60,
			"sz": 3,
			"l": [
				"watts (est. light) ",
				"watts (1.9~gpm) ",
				"watts (1gpm) "
			],
			"c": [
				"green",
				"orange",
				"cyan"
			],
			"d": [
				181.78063964,
				114.88922882,
				59.35943603
			]
		}
	]
}`
		var p ondemand.Parser
		s := p.IterateMany([]byte(input))
		count, err := odsDrain(s)
		if err != nil {
			t.Fatalf("document %d: %v", count, err)
		}
		if count != 1 {
			t.Errorf("documents = %d, want 1", count)
		}
	})

	t.Run("issue2170", func(t *testing.T) {
		var p ondemand.Parser
		s := p.IterateMany([]byte(`1 2 3`))
		indexes := []int{0, 2, 4}
		expected := []string{"1", "2", "3"}
		for i := range indexes {
			odsNext(t, s)
			odsRequireMetadata(t, s, indexes[i], expected[i])
		}
	})

	t.Run("issue2181", func(t *testing.T) {
		var p ondemand.Parser
		s := p.IterateMany([]byte(`1 2 34`))
		indexes := []int{0, 2, 4}
		expected := []string{"1", "2", "34"}
		for i := range indexes {
			odsNext(t, s)
			odsRequireMetadata(t, s, indexes[i], expected[i])
		}
	})

	t.Run("issue_non_ascii_separator_source", func(t *testing.T) {
		var p ondemand.Parser
		s := p.IterateMany([]byte("1 \xff 2"))
		doc, err := s.Next()
		if err != nil {
			t.Fatalf("Next: %v", err)
		}
		_ = doc
		source := s.Source()
		if len(source) == 0 || source[0] != '1' {
			t.Errorf("source = %q, want it to start with 1", source)
		}
	})

	t.Run("issue1977", func(t *testing.T) {
		var p ondemand.Parser
		s := p.IterateMany([]byte(` 1111 }`))
		for {
			doc, err := s.Next()
			if errors.Is(err, io.EOF) {
				break
			}
			if doc != nil && err == nil {
				t.Error("stream yielded a document, want none")
			}
			if err != nil {
				break
			}
		}
		if got := s.CurrentIndex(); got != 0 {
			t.Errorf("current_index = %d, want 0", got)
		}
	})

	t.Run("issue1683", func(t *testing.T) {
		input := `[1,2,3,4,5]
[1,2,3,4,5]
[1,2,3,4,5,6,7,8,9,10,11,12,13,14,15,16,17,18,19,20,21,22,23,24,25,26,27,28,29,30,31,32,33,34,35,36,37,38,39,40,41,42,43,44,45,46,47,48,49,50,51,52,53,54,55,56,57,58,59,60,61,62,63,64,65,66,67,68,69,70,71,72,73,74,75,76,77,78,79,80,81,82,83,84,85,86,87,88,89,90,91,92,93,94,95,96,97,98,99,100]
[1,2,3,4,5]`
		var p ondemand.Parser
		s := p.IterateManyWithBatchSize([]byte(input), 50)
		sawCapacity := false
		for {
			doc, err := s.Next()
			switch {
			case err == nil:
				if v, verr := doc.AtPointer("/4"); verr != nil {
					t.Fatalf("at_pointer: %v", verr)
				} else if n, nerr := v.Int64(); nerr != nil || n != 5 {
					t.Fatalf("at_pointer(/4) = %d, %v; want 5", n, nerr)
				}
			case errors.Is(err, io.EOF):
			case sj.CodeOf(err) == sj.CodeCapacity:
				sawCapacity = true
				if got := s.CurrentIndex(); got != 24 {
					t.Errorf("capacity current_index = %d, want 24", got)
				}
				if got := s.TruncatedBytes(); got != 305 {
					t.Errorf("truncated_bytes = %d, want 305", got)
				}
			default:
				t.Fatalf("stream error: %v", err)
			}
			if err != nil {
				break
			}
		}
		if !sawCapacity {
			t.Error("no CAPACITY error")
		}
		if got := s.TruncatedBytes(); got != 305 {
			t.Errorf("truncated_bytes = %d, want 305", got)
		}

		for line := range strings.SplitSeq(input, "\n") {
			doc, err := p.Iterate([]byte(line))
			if err != nil {
				t.Fatalf("Iterate(%q): %v", line, err)
			}
			v, err := doc.AtPointer("/4")
			if err != nil {
				t.Fatalf("at_pointer(%q): %v", line, err)
			}
			if n, err := v.Int64(); err != nil || n != 5 {
				t.Fatalf("at_pointer(/4) on %q = %d, %v", line, n, err)
			}
		}
	})

	docs := []string{
		`[1,[1,2]]`, `{"a":1,"b":2}`, `{"o":{"1":1,"2":2}}`, `[1,2,3]`,
	}
	streamInput := strings.Join(docs, " ")

	t.Run("simple_document_iteration", func(t *testing.T) {
		var p ondemand.Parser
		s := p.IterateMany([]byte(streamInput))
		for i, want := range docs {
			doc := odsNext(t, s)
			raw, err := doc.MarshalJSON()
			if err != nil || string(raw) != want {
				t.Errorf("doc %d = %q, %v; want %q", i, raw, err, want)
			}
		}
		odsRequireEOF(t, s)
	})

	t.Run("simple_document_iteration_multiple_batches", func(t *testing.T) {
		var p ondemand.Parser
		s := p.IterateManyWithBatchSize([]byte(streamInput), 32)
		for i, want := range docs {
			odsNext(t, s)
			if got := string(s.Source()); got != want {
				t.Errorf("doc %d source = %q, want %q", i, got, want)
			}
		}
		odsRequireEOF(t, s)
	})

	t.Run("simple_document_iteration_with_parsing", func(t *testing.T) {
		var p ondemand.Parser
		s := p.IterateMany([]byte(streamInput))
		doc := odsNext(t, s)
		if v, err := doc.AtPointer("/1/1"); err != nil {
			t.Fatalf("doc 0 at_pointer: %v", err)
		} else if n, err := v.Int64(); err != nil || n != 2 {
			t.Errorf("doc 0 /1/1 = %d, %v; want 2", n, err)
		}
		doc = odsNext(t, s)
		if v, err := doc.FindField("a"); err != nil {
			t.Fatalf("doc 1 find_field: %v", err)
		} else if n, err := v.Int64(); err != nil || n != 1 {
			t.Errorf("doc 1 a = %d, %v; want 1", n, err)
		}
		doc = odsNext(t, s)
		if v, err := doc.AtPointer("/o/2"); err != nil {
			t.Fatalf("doc 2 at_pointer: %v", err)
		} else if n, err := v.Int64(); err != nil || n != 2 {
			t.Errorf("doc 2 /o/2 = %d, %v; want 2", n, err)
		}
		doc = odsNext(t, s)
		if v, err := doc.AtPointer("/2"); err != nil {
			t.Fatalf("doc 3 at_pointer: %v", err)
		} else if n, err := v.Int64(); err != nil || n != 3 {
			t.Errorf("doc 3 /2 = %d, %v; want 3", n, err)
		}
		odsRequireEOF(t, s)
	})

	t.Run("simple_document_iteration_advance", func(t *testing.T) {
		var p ondemand.Parser
		s := p.IterateMany([]byte(streamInput))
		for i, want := range docs {
			doc := odsNext(t, s)
			raw, err := doc.MarshalJSON()
			if err != nil || string(raw) != want {
				t.Errorf("doc %d = %q, %v; want %q", i, raw, err, want)
			}
		}
	})

	t.Run("skipbom", func(t *testing.T) {
		var p ondemand.Parser
		s := p.IterateMany([]byte("\xef\xbb\xbf" + streamInput))
		doc := odsNext(t, s)
		if v, err := doc.AtPointer("/1/1"); err != nil {
			t.Fatalf("doc 0 at_pointer: %v", err)
		} else if n, err := v.Int64(); err != nil || n != 2 {
			t.Errorf("doc 0 /1/1 = %d, %v; want 2", n, err)
		}
		doc = odsNext(t, s)
		if v, err := doc.FindField("a"); err != nil {
			t.Fatalf("doc 1 find_field: %v", err)
		} else if n, err := v.Int64(); err != nil || n != 1 {
			t.Errorf("doc 1 a = %d, %v; want 1", n, err)
		}
		doc = odsNext(t, s)
		if v, err := doc.AtPointer("/o/2"); err != nil {
			t.Fatalf("doc 2 at_pointer: %v", err)
		} else if n, err := v.Int64(); err != nil || n != 2 {
			t.Errorf("doc 2 /o/2 = %d, %v; want 2", n, err)
		}
		doc = odsNext(t, s)
		if v, err := doc.AtPointer("/2"); err != nil {
			t.Fatalf("doc 3 at_pointer: %v", err)
		} else if n, err := v.Int64(); err != nil || n != 3 {
			t.Errorf("doc 3 /2 = %d, %v; want 3", n, err)
		}
		odsRequireEOF(t, s)
	})

	t.Run("atoms_json", func(t *testing.T) {
		var p ondemand.Parser
		s := p.IterateMany([]byte(`5 true 20.3 "string" `))
		want := []string{"5", "true", "20.3", `"string"`}
		for i, expected := range want {
			odsNext(t, s)
			if got := string(s.Source()); got != expected {
				t.Errorf("doc %d source = %q, want %q", i, got, expected)
			}
		}
		odsRequireEOF(t, s)
	})

	indexDocs := []string{
		`{"z":5}`,
		`{"1":1,"2":2,"4":4}`,
		`[7,  10,   9]`,
		`[15,  11,   12, 13]`,
		`[154,  110,   112, 1311]`,
	}
	// The C++ test input has a single space between the second and third
	// document; joining with two spaces would shift every later index.
	indexInput := `{"z":5}  {"1":1,"2":2,"4":4} [7,  10,   9]  [15,  11,   12, 13]  [154,  110,   112, 1311]`
	indexes := []int{0, 9, 29, 44, 65}

	t.Run("doc_index", func(t *testing.T) {
		var p ondemand.Parser
		s := p.IterateMany([]byte(indexInput))
		for i := range indexDocs {
			odsNext(t, s)
			odsRequireMetadata(t, s, indexes[i], indexDocs[i])
		}
	})

	t.Run("doc_index_multiple_batches", func(t *testing.T) {
		var p ondemand.Parser
		s := p.IterateManyWithBatchSize([]byte(indexInput), 32)
		for i := range indexDocs {
			odsNext(t, s)
			odsRequireMetadata(t, s, indexes[i], indexDocs[i])
		}
	})

	t.Run("source_test", func(t *testing.T) {
		input := `[1,[1,2]]     {"a":1,"b":2}      {"o":{"1":1,"2":2}}   [1,2,3] `
		var p ondemand.Parser
		s := p.IterateMany([]byte(input))
		for i, want := range docs {
			odsNext(t, s)
			if got := string(s.Source()); got != want {
				t.Errorf("doc %d source = %q, want %q", i, got, want)
			}
		}
	})

	t.Run("source_after_partial_read", func(t *testing.T) {
		input := `{"id":0,"a":[1,{"k":",]}"}]},{"id":1,"a":[2]},12,{"id":2,"s":"trunc`
		want := []string{`{"id":0,"a":[1,{"k":",]}"}]}`, `{"id":1,"a":[2]}`, "12"}
		var p ondemand.Parser
		s := p.IterateManyWithFormatAndBatchSize([]byte(input), ondemand.CommaDelimited, len(input))
		endOfLast := 0
		for i, expected := range want {
			doc := odsNext(t, s)
			if i < 2 {
				v, err := doc.FindField("id")
				if err != nil {
					t.Fatalf("doc %d id: %v", i, err)
				}
				if n, err := v.Int64(); err != nil || n != int64(i) {
					t.Fatalf("doc %d id = %d, %v; want %d", i, n, err, i)
				}
			} else {
				if n, err := doc.Int64(); err != nil || n != 12 {
					t.Fatalf("doc 2 = %d, %v; want 12", n, err)
				}
			}
			if got := string(s.Source()); got != expected {
				t.Errorf("doc %d source = %q, want %q", i, got, expected)
			}
			endOfLast = s.CurrentIndex() + len(s.Source())
		}
		if want := strings.Index(input, `,{"id":2`); endOfLast != want {
			t.Errorf("end of last = %d, want %d", endOfLast, want)
		}
	})

	t.Run("source_on_capacity_error", func(t *testing.T) {
		var jsonInput strings.Builder
		jsonInput.WriteString("[")
		for range 100 {
			jsonInput.WriteString(`{"a":"xxxxxxxxxxxxxxxxxxxx"},`)
		}
		input := jsonInput.String()
		var p ondemand.Parser
		s := p.IterateManyWithFormatAndBatchSize([]byte(input), ondemand.CommaDelimited, 1024)
		_, err := s.Next()
		if sj.CodeOf(err) != sj.CodeCapacity {
			t.Fatalf("Next = %v, want CAPACITY", err)
		}
		if got := string(s.Source()); got != input {
			t.Errorf("source on capacity error = %q, want the whole input", got)
		}
	})

	t.Run("string_document_with_colon_in_padding", func(t *testing.T) {
		// The C++ test passes a padded_string_view whose padding is ':'. The
		// Go stream API copies its input and zeroes the padding, so the
		// padding contents cannot be chosen; the one-document source check
		// remains.
		for _, input := range []string{`"abc",{"id`, `"abc" {"id`, `"abc"`} {
			format := ondemand.WhitespaceDelimited
			if strings.Contains(input, ",") {
				format = ondemand.CommaDelimited
			}
			var p ondemand.Parser
			s := p.IterateManyWithFormatAndBatchSize([]byte(input), format, 1<<20)
			count := 0
			for {
				_, err := s.Next()
				if errors.Is(err, io.EOF) {
					break
				}
				if err != nil {
					t.Fatalf("input %q: %v", input, err)
				}
				if got := string(s.Source()); got != `"abc"` {
					t.Errorf("input %q source = %q, want \"abc\"", input, got)
				}
				count++
			}
			if count != 1 {
				t.Errorf("input %q documents = %d, want 1", input, count)
			}
		}
	})

	t.Run("source_of_unclosed_last_document", func(t *testing.T) {
		// The C++ test varies the padding bytes. IterateMany copies the input
		// and zeroes its own padding, so the padding variant cannot be
		// expressed through the Go stream API; the source bounds are checked.
		const input = "[1] [1 2"
		var p ondemand.Parser
		s := p.IterateMany([]byte(input))
		odsNext(t, s)
		if got := string(s.Source()); got != "[1]" {
			t.Errorf("first source = %q, want [1]", got)
		}
		odsNext(t, s)
		if got := string(s.Source()); got != "[1 2" {
			t.Errorf("second source = %q, want [1 2", got)
		}
		if s.CurrentIndex()+len(s.Source()) > len(input) {
			t.Error("source runs past the input")
		}
	})

	t.Run("source_across_batches", func(t *testing.T) {
		var raw strings.Builder
		for k := range 200 {
			raw.WriteString(strconv.Itoa(100000 + k))
			raw.WriteString("\n")
		}
		input := raw.String()
		var p ondemand.Parser
		s := p.IterateManyWithBatchSize([]byte(input), 64)
		count := 0
		for {
			_, err := s.Next()
			if errors.Is(err, io.EOF) {
				break
			}
			if err != nil {
				t.Fatalf("doc %d: %v", count, err)
			}
			src := s.Source()
			if s.CurrentIndex() > len(input) {
				t.Errorf("doc %d current_index %d > input size", count, s.CurrentIndex())
			}
			if len(src) > len(input)-s.CurrentIndex() {
				t.Errorf("doc %d source size %d > remaining input", count, len(src))
			}
			if want := strconv.Itoa(100000 + count); string(src) != want {
				t.Errorf("doc %d source = %q, want %q", count, src, want)
			}
			count++
		}
		if count != 200 {
			t.Errorf("documents = %d, want 200", count)
		}
	})
}

func TestOnDemandStreamTruncationParity(t *testing.T) {
	t.Run("truncated", func(t *testing.T) {
		var p ondemand.Parser
		s := p.IterateMany([]byte(`[1,2,3]  {"1":1,"2":3,"4":4} [1,2  `))
		count, err := odsDrain(s)
		if err != nil {
			t.Fatalf("document %d: %v", count, err)
		}
		if count != 2 {
			t.Errorf("documents = %d, want 2", count)
		}
		if got := s.TruncatedBytes(); got != 6 {
			t.Errorf("truncated_bytes = %d, want 6", got)
		}
	})

	t.Run("truncated_empty_stream_reused_parser", func(t *testing.T) {
		var p ondemand.Parser
		truncatedJSON := `{"a":1} {"b":2} {"c":`
		emptyInputs := []struct {
			input  string
			format ondemand.StreamFormat
		}{
			{``, ondemand.WhitespaceDelimited},
			{``, ondemand.NewlineDelimited},
			{``, ondemand.JSONSequence},
			{``, ondemand.CommaDelimited},
			{`[]`, ondemand.CommaDelimitedArray},
			{"\xef\xbb\xbf", ondemand.WhitespaceDelimited},
		}
		for _, empty := range emptyInputs {
			s := p.IterateMany([]byte(truncatedJSON))
			count, err := odsDrain(s)
			if err != nil || count != 2 {
				t.Fatalf("truncated stream = %d docs, %v; want 2", count, err)
			}
			if got := s.TruncatedBytes(); got != 5 {
				t.Fatalf("truncated_bytes = %d, want 5", got)
			}
			s = p.IterateManyWithFormat([]byte(empty.input), empty.format)
			count, err = odsDrain(s)
			if err != nil || count != 0 {
				t.Errorf("empty stream %q = %d docs, %v; want 0", empty.input, count, err)
			}
			if got := s.TruncatedBytes(); got != 0 {
				t.Errorf("empty stream %q truncated_bytes = %d, want 0", empty.input, got)
			}
		}
	})

	t.Run("truncated_complete_docs", func(t *testing.T) {
		var p ondemand.Parser
		s := p.IterateMany([]byte(`[1,2,3]  {"1":1,"2":3,"4":4} [1,2]  `))
		count, err := odsDrain(s)
		if err != nil || count != 3 {
			t.Fatalf("documents = %d, %v; want 3", count, err)
		}
		if got := s.TruncatedBytes(); got != 0 {
			t.Errorf("truncated_bytes = %d, want 0", got)
		}
	})

	t.Run("truncated_bytes_filtered_formats", func(t *testing.T) {
		cases := []struct {
			format    ondemand.StreamFormat
			json      string
			batch     int
			docs      int
			truncated int
		}{
			{ondemand.JSONSequence, "\x1e{\"a\":1}\n\x1e[2]\n", 1000000, 2, 0},
			{ondemand.JSONSequence, "\x1e{\"a\":1}\n\x1e[2]", 1000000, 2, 0},
			{ondemand.JSONSequence, "\x1e{\"a\":1}\n", 1000000, 1, 0},
			{ondemand.JSONSequence, "\x1e{\"a\":1}", 1000000, 1, 0},
			{ondemand.JSONSequence, "\x1e{\"a\":1}\n\x1e4\n", 1000000, 2, 0},
			{ondemand.JSONSequence, "\x1e3\n\x1e4\n", 1000000, 2, 0},
			{
				ondemand.JSONSequence,
				"\x1e{\"a\":1}\n\x1e{\"b\":2}\n\x1e{\"c\":3}\n\x1e[1,2,3,4]\n",
				32,
				4,
				0,
			},
			{ondemand.CommaDelimited, "{\"a\":1},{\"b\":2}", 1000000, 2, 0},
			{ondemand.CommaDelimited, "1,2,3", 1000000, 3, 0},
			{ondemand.CommaDelimited, "{\"a\":1}", 1000000, 1, 0},
			{ondemand.CommaDelimited, "{\"a\":1},{\"b\":2},{\"c\":3},[1,2,3,4],5,6", 32, 6, 0},
			{ondemand.CommaDelimited, "{\"a\":1},{\"b\":", 1000000, 1, 5},
			{ondemand.CommaDelimited, "1,2,\"abc", 1000000, 2, 4},
			{ondemand.JSONSequence, "\x1e1\n\x1e2\n\x1e \"abc", 1000000, 2, 4},
			{ondemand.CommaDelimitedArray, "[{\"a\":1},{\"b\":2},3]", 1000000, 3, 0},
		}
		for _, c := range cases {
			t.Run(fmt.Sprintf("%d/%q", c.format, c.json), func(t *testing.T) {
				var p ondemand.Parser
				s := p.IterateManyWithFormatAndBatchSize([]byte(c.json), c.format, c.batch)
				count := 0
				for {
					_, err := s.Next()
					if errors.Is(err, io.EOF) {
						break
					}
					if err != nil {
						t.Fatalf("doc %d: %v", count, err)
					}
					count++
				}
				if count != c.docs {
					t.Errorf("documents = %d, want %d", count, c.docs)
				}
				if got := s.TruncatedBytes(); got != c.truncated {
					t.Errorf("truncated_bytes = %d, want %d", got, c.truncated)
				}

				var dp dom.Parser
				ds := dp.ParseManyWithFormatAndBatchSize(
					[]byte(c.json),
					dom.StreamFormat(c.format),
					c.batch,
				)
				count = 0
				for {
					_, err := ds.Next()
					if errors.Is(err, io.EOF) {
						break
					}
					if err != nil {
						t.Fatalf("dom doc %d: %v", count, err)
					}
					count++
				}
				if count != c.docs {
					t.Errorf("dom documents = %d, want %d", count, c.docs)
				}
				if got := ds.TruncatedBytes(); got != c.truncated {
					t.Errorf("dom truncated_bytes = %d, want %d", got, c.truncated)
				}
			})
		}
	})

	t.Run("json_sequence_string_record_at_batch_end", func(t *testing.T) {
		cases := []struct {
			json      string
			batch     int
			docs      int
			truncated int
		}{
			{"\x1e[1,2,3,4,5,6,7,8]\n\x1e\"abcdefghij\"\n", 24, 2, 0},
			{"\x1e[1,2,3,4,5,6,7,8]\n\x1e\x1e\"abcdefghij\"\n", 24, 2, 0},
			{"\x1e1\n\x1e2\n\x1e\"abc", 1000000, 2, 4},
		}
		for _, c := range cases {
			t.Run(fmt.Sprintf("%q", c.json), func(t *testing.T) {
				var p ondemand.Parser
				s := p.IterateManyWithFormatAndBatchSize(
					[]byte(c.json),
					ondemand.JSONSequence,
					c.batch,
				)
				count := 0
				for {
					_, err := s.Next()
					if errors.Is(err, io.EOF) {
						break
					}
					if err != nil {
						t.Fatalf("doc %d: %v", count, err)
					}
					count++
				}
				if count != c.docs {
					t.Errorf("documents = %d, want %d", count, c.docs)
				}
				if got := s.TruncatedBytes(); got != c.truncated {
					t.Errorf("truncated_bytes = %d, want %d", got, c.truncated)
				}
			})
		}
	})

	t.Run("truncated_unclosed_string", func(t *testing.T) {
		var p ondemand.Parser
		s := p.IterateMany([]byte(`[1,2,3]  {"1":1,"2":3,"4":4} "intentionally unclosed string  `))
		count, err := odsDrain(s)
		if err != nil {
			t.Fatalf("document %d: %v", count, err)
		}
		if count != 2 {
			t.Errorf("documents = %d, want 2", count)
		}
		if got := s.TruncatedBytes(); got != 32 {
			t.Errorf("truncated_bytes = %d, want 32", got)
		}
	})

	t.Run("truncated_unclosed_string_in_object", func(t *testing.T) {
		var p ondemand.Parser
		s := p.IterateMany(
			[]byte(`[1,2,3]  {"1":1,"2":3,"4":4} {"key":"intentionally unclosed string  `),
		)
		count, err := odsDrain(s)
		if err != nil {
			t.Fatalf("document %d: %v", count, err)
		}
		if count != 2 {
			t.Errorf("documents = %d, want 2", count)
		}
		if got := s.TruncatedBytes(); got != 39 {
			t.Errorf("truncated_bytes = %d, want 39", got)
		}
	})
}

func TestOnDemandStreamWindowsParity(t *testing.T) {
	t.Run("complete_document_before_next_batch_punctuation", func(t *testing.T) {
		json := `{"k":"abcdefghijklmno"}`
		for len(json) < 32 {
			json += " "
		}
		json += `,{"z":2}`
		var p ondemand.Parser
		s := p.IterateManyWithBatchSize([]byte(json), 32)
		doc := odsNext(t, s)
		v, err := doc.FindField("k")
		if err != nil {
			t.Fatalf("find_field: %v", err)
		}
		if key, err := v.String(); err != nil || key != "abcdefghijklmno" {
			t.Errorf("k = %q, %v; want abcdefghijklmno", key, err)
		}
	})

	t.Run("unfinished_document_at_batch_end", func(t *testing.T) {
		for _, format := range []ondemand.StreamFormat{ondemand.WhitespaceDelimited, ondemand.NewlineDelimited} {
			for _, doc := range []string{"[,1],", `{"a":,1},`} {
				t.Run(fmt.Sprintf("%d/%q", format, doc), func(t *testing.T) {
					input := "[1] " + doc + `"` + strings.Repeat("x", 40)
					var p ondemand.Parser
					s := p.IterateManyWithFormatAndBatchSize([]byte(input), format, 32)
					first := odsNext(t, s)
					arr, err := first.Root().Array()
					if err != nil {
						t.Fatalf("first array: %v", err)
					}
					el, err := arr.At(0)
					if err != nil {
						t.Fatalf("first element: %v", err)
					}
					if n, err := el.Int64(); err != nil || n != 1 {
						t.Errorf("first element = %d, %v; want 1", n, err)
					}
					if _, err := s.Next(); sj.CodeOf(err) != sj.CodeTape {
						t.Errorf("second document = %v, want TAPE_ERROR", err)
					}
				})
			}
		}
	})

	t.Run("json_sequence_unfinished_document_at_batch_end", func(t *testing.T) {
		input := "\x1e [\x1etrue\"a\",\"" + strings.Repeat("x", 63)
		var p ondemand.Parser
		s := p.IterateManyWithFormatAndBatchSize([]byte(input), ondemand.JSONSequence, 9)
		count := 0
		for {
			doc, err := s.Next()
			if errors.Is(err, io.EOF) {
				break
			}
			count++
			if count > 2 {
				break
			}
			if err != nil {
				continue
			}
			arr, err := doc.Root().Array()
			if err != nil {
				continue
			}
			for {
				el, ok, err := arr.Next()
				if err != nil || !ok {
					break
				}
				if s, err := el.String(); err == nil {
					t.Errorf("document %d element string = %q, want an error", count, s)
				}
			}
		}
	})

	t.Run("json_sequence_truncated_last_record", func(t *testing.T) {
		// The C++ test uses a padded view with '0' padding. The Go stream API
		// copies and zeroes its padding, so the padding variant cannot be
		// expressed; the document and truncated-bytes assertions remain.
		const input = "\x1e[5]\n\x1e[1"
		var p ondemand.Parser
		s := p.IterateManyWithFormatAndBatchSize([]byte(input), ondemand.JSONSequence, 1000)
		doc := odsNext(t, s)
		arr, err := doc.Root().Array()
		if err != nil {
			t.Fatalf("array: %v", err)
		}
		el, err := arr.At(0)
		if err != nil {
			t.Fatalf("at(0): %v", err)
		}
		if n, err := el.Int64(); err != nil || n != 5 {
			t.Errorf("at(0) = %d, %v; want 5", n, err)
		}
		odsRequireEOF(t, s)
		if got := s.TruncatedBytes(); got != 2 {
			t.Errorf("truncated_bytes = %d, want 2", got)
		}

		var dp dom.Parser
		ds := dp.ParseManyWithFormatAndBatchSize([]byte(input), dom.JSONSequence, 1000)
		elem, err := ds.Next()
		if err != nil {
			t.Fatalf("dom Next: %v", err)
		}
		domArr, err := elem.Array()
		if err != nil {
			t.Fatalf("dom Array: %v", err)
		}
		if el, err := domArr.At(0); err != nil {
			t.Errorf("dom at(0): %v", err)
		} else if n, err := el.Int64(); err != nil || n != 5 {
			t.Errorf("dom at(0) = %d, %v; want 5", n, err)
		}
		if _, err := ds.Next(); !errors.Is(err, io.EOF) {
			t.Errorf("dom Next = %v, want EOF", err)
		}
		if got := ds.TruncatedBytes(); got != 2 {
			t.Errorf("dom truncated_bytes = %d, want 2", got)
		}
	})

	t.Run("small_window", func(t *testing.T) {
		input := []byte{'['}
		for i := 1; i < 1024; i++ {
			input = append(input, '1')
			if i < 1023 {
				input = append(input, ',')
			} else {
				input = append(input, ']')
			}
		}
		var p ondemand.Parser
		s := p.IterateManyWithBatchSize(input, 1024)
		if _, err := s.Next(); sj.CodeOf(err) != sj.CodeCapacity {
			t.Errorf("Next = %v, want CAPACITY", err)
		}
		if got := s.TruncatedBytes(); got != len(input) {
			t.Errorf("truncated_bytes = %d, want %d", got, len(input))
		}
	})

	t.Run("large_window", func(t *testing.T) {
		if strconv.IntSize > 32 {
			input := `{"error":[],"result":{"token":"xxx"}}{"error":[],"result":{"token":"xxx"}}`
			var p ondemand.Parser
			window := int(uint64(1) << 34)
			s := p.IterateManyWithBatchSize([]byte(input), window)
			if _, err := s.Next(); sj.CodeOf(err) != sj.CodeCapacity {
				t.Errorf("Next = %v, want CAPACITY", err)
			}
		}
	})

	t.Run("whitespace_only_middle_batch", func(t *testing.T) {
		jsonInput := "[1]" + strings.Repeat(" ", 61) + "[2] [3] [4]"
		var p ondemand.Parser
		s := p.IterateManyWithBatchSize([]byte(jsonInput), 32)
		count := 0
		for {
			_, err := s.Next()
			if errors.Is(err, io.EOF) {
				break
			}
			if err != nil {
				t.Fatalf("doc %d: %v", count, err)
			}
			want := 60 + 4*count
			if count == 0 {
				want = 0
			}
			if got := s.CurrentIndex(); got != want {
				t.Errorf("doc %d current_index = %d, want %d", count, got, want)
			}
			count++
		}
		if count != 4 {
			t.Errorf("documents = %d, want 4", count)
		}
		if got := s.TruncatedBytes(); got != 0 {
			t.Errorf("truncated_bytes = %d, want 0", got)
		}
	})

	t.Run("white_space_before_string_cut_by_batch", func(t *testing.T) {
		jsonInput := `"a"` + strings.Repeat(" ", 40) + `"` + strings.Repeat("x", 24) + `" "b"`
		wantIndex := []int{0, 43, 70}
		wantValue := []string{"a", strings.Repeat("x", 24), "b"}
		var p ondemand.Parser
		s := p.IterateManyWithBatchSize([]byte(jsonInput), 32)
		for i := range wantIndex {
			doc := odsNext(t, s)
			if got, err := doc.String(); err != nil || got != wantValue[i] {
				t.Errorf("doc %d = %q, %v; want %q", i, got, err, wantValue[i])
			}
			if got := s.CurrentIndex(); got != wantIndex[i] {
				t.Errorf("doc %d current_index = %d, want %d", i, got, wantIndex[i])
			}
		}
		if _, err := s.Next(); !errors.Is(err, io.EOF) {
			t.Errorf("Next = %v, want EOF", err)
		}
		if got := s.TruncatedBytes(); got != 0 {
			t.Errorf("truncated_bytes = %d, want 0", got)
		}
	})

	t.Run("white_space_before_document_cut_by_comma_delimited_batch", func(t *testing.T) {
		quoted := `"` + strings.Repeat("x", 24) + `"`
		for _, cut := range []string{quoted, "[1,2,3,4,5,6,7,8,9,10,11]"} {
			t.Run(cut, func(t *testing.T) {
				jsonInput := `"a",` + strings.Repeat(" ", 40) + cut + `, "b"`
				var p ondemand.Parser
				s := p.IterateManyWithFormatAndBatchSize(
					[]byte(jsonInput),
					ondemand.CommaDelimited,
					32,
				)
				count := 0
				for {
					doc, err := s.Next()
					if errors.Is(err, io.EOF) {
						break
					}
					if err != nil {
						t.Fatalf("doc %d: %v", count, err)
					}
					if count == 1 {
						if got := s.CurrentIndex(); got != 44 {
							t.Errorf("current_index = %d, want 44", got)
						}
						raw, err := doc.RawJSON()
						if err != nil || string(raw) != cut {
							t.Errorf("raw = %q, %v; want %q", raw, err, cut)
						}
					}
					count++
				}
				if count != 3 {
					t.Errorf("documents = %d, want 3", count)
				}
			})
		}
	})

	t.Run("commas_only_batch_before_string_cut_by_comma_delimited_batch", func(t *testing.T) {
		jsonInput := "," + strings.Repeat(" ", 29) + `" [1, 2, 3], aaaaa, " , 42`
		var p ondemand.Parser
		s := p.IterateManyWithFormatAndBatchSize([]byte(jsonInput), ondemand.CommaDelimited, 32)
		doc := odsNext(t, s)
		if got, err := doc.String(); err != nil || got != " [1, 2, 3], aaaaa, " {
			t.Errorf("doc 0 = %q, %v", got, err)
		}
		doc = odsNext(t, s)
		if got, err := doc.Int64(); err != nil || got != 42 {
			t.Errorf("doc 1 = %d, %v; want 42", got, err)
		}
		odsRequireEOF(t, s)
	})

	leadingSpaces := func(count int) string {
		return strings.Repeat(
			" ",
			count,
		) + `[1,1] [1,2] [1,3]  [1,4] [1,5] [1,6] [1,7] [1,8] [1,9] [1,10] [1,11] [1,12] [1,13] [1,14] [1,15] `
	}

	t.Run("test_leading_spaces", func(t *testing.T) {
		var p ondemand.Parser
		s := p.IterateManyWithBatchSize([]byte(leadingSpaces(31)), 32)
		count, err := odsDrain(s)
		if err != nil {
			t.Fatalf("doc %d: %v", count, err)
		}
		if count != 15 {
			t.Errorf("documents = %d, want 15", count)
		}
	})

	t.Run("test_crazy_leading_spaces", func(t *testing.T) {
		var p ondemand.Parser
		s := p.IterateManyWithBatchSize([]byte(leadingSpaces(219)), 32)
		count, err := odsDrain(s)
		if err != nil {
			t.Fatalf("doc %d: %v", count, err)
		}
		if count != 15 {
			t.Errorf("documents = %d, want 15", count)
		}
	})

	t.Run("adversarial_single_document", func(t *testing.T) {
		var p ondemand.Parser
		s := p.IterateMany([]byte(`{"f[)`))
		count, _ := odsDrain(s)
		if count != 0 {
			t.Errorf("documents = %d, want 0", count)
		}
	})

	t.Run("adversarial_single_document_array", func(t *testing.T) {
		var p ondemand.Parser
		s := p.IterateMany([]byte(`["this is an unclosed string ])`))
		count, _ := odsDrain(s)
		if count != 0 {
			t.Errorf("documents = %d, want 0", count)
		}
	})

	t.Run("document_stream_test", func(t *testing.T) {
		const nRecords = 100
		var data strings.Builder
		for i := range nRecords {
			gender := "femme"
			if i%2 != 0 {
				gender = "homme"
			}
			fmt.Fprintf(
				&data,
				`{"id": %d, "name": "name%d", "gender": "%s", "ete": {"id": %d, "name": "eventail%d"}}`,
				i,
				i,
				gender,
				i%10,
				i%10,
			)
		}
		for batchSize := 1000; batchSize < 2000; batchSize += map[bool]int{true: 10, false: 1}[batchSize > 1050] {
			var p ondemand.Parser
			s := p.IterateManyWithBatchSize([]byte(data.String()), batchSize)
			count := 0
			for {
				doc, err := s.Next()
				if errors.Is(err, io.EOF) {
					break
				}
				if err != nil {
					t.Fatalf("batch %d doc %d: %v", batchSize, count, err)
				}
				v, err := doc.FindField("id")
				if err != nil {
					t.Fatalf("batch %d doc %d id: %v", batchSize, count, err)
				}
				if id, err := v.Int64(); err != nil || id != int64(count) {
					t.Fatalf("batch %d doc %d id = %d, %v", batchSize, count, id, err)
				}
				count++
			}
			if count != nRecords {
				t.Errorf("batch %d documents = %d, want %d", batchSize, count, nRecords)
			}
		}
	})

	t.Run("document_stream_utf8_test", func(t *testing.T) {
		const nRecords = 100
		var data strings.Builder
		for i := range nRecords {
			gender := "\xE2\xBA\x95"
			if i%2 != 0 {
				gender = "\xE2\xBA\x83"
			}
			fmt.Fprintf(
				&data,
				"{\"id\": %d, \"name\": \"name%d\", \"gender\": \"%s\", \"\xC3\xA9t\xC3\xA9\": {\"id\": %d, \"name\": \"\xC3\xA9ventail%d\"}}",
				i,
				i,
				gender,
				i%10,
				i%10,
			)
		}
		for batchSize := 1000; batchSize < 2000; batchSize += map[bool]int{true: 10, false: 1}[batchSize > 1050] {
			var p ondemand.Parser
			s := p.IterateManyWithBatchSize([]byte(data.String()), batchSize)
			count := 0
			for {
				doc, err := s.Next()
				if errors.Is(err, io.EOF) {
					break
				}
				if err != nil {
					t.Fatalf("batch %d doc %d: %v", batchSize, count, err)
				}
				v, err := doc.FindField("id")
				if err != nil {
					t.Fatalf("batch %d doc %d id: %v", batchSize, count, err)
				}
				if id, err := v.Int64(); err != nil || id != int64(count) {
					t.Fatalf("batch %d doc %d id = %d, %v", batchSize, count, id, err)
				}
				count++
			}
			if count != nRecords {
				t.Errorf("batch %d documents = %d, want %d", batchSize, count, nRecords)
			}
		}
	})
}

// odsIndexes iterates s and returns CurrentIndex for every document.
func odsIndexes(t *testing.T, s *ondemand.DocumentStream) []int {
	t.Helper()
	var out []int
	for {
		_, err := s.Next()
		if errors.Is(err, io.EOF) {
			return out
		}
		if err != nil {
			t.Fatalf("doc %d: %v", len(out), err)
		}
		out = append(out, s.CurrentIndex())
	}
}

func odsSources(t *testing.T, s *ondemand.DocumentStream) []string {
	t.Helper()
	var out []string
	for {
		_, err := s.Next()
		if errors.Is(err, io.EOF) {
			return out
		}
		if err != nil {
			t.Fatalf("doc %d: %v", len(out), err)
		}
		out = append(out, string(s.Source()))
	}
}

func odsSliceEqual(a, b []int) bool {
	if len(a) != len(b) {
		return false
	}
	for i := range a {
		if a[i] != b[i] {
			return false
		}
	}
	return true
}

func TestOnDemandStreamJSONSequenceParity(t *testing.T) {
	newStream := func(t *testing.T, input string, batch int) *ondemand.DocumentStream {
		t.Helper()
		var p ondemand.Parser
		return p.IterateManyWithFormatAndBatchSize([]byte(input), ondemand.JSONSequence, batch)
	}

	t.Run("whitespace_delimited format works", func(t *testing.T) {
		var p ondemand.Parser
		s := p.IterateManyWithFormatAndBatchSize(
			[]byte(`{"a":1} {"b":2} {"c":3}`),
			ondemand.WhitespaceDelimited,
			ondemand.DefaultBatchSize,
		)
		count, err := odsDrain(s)
		if err != nil || count != 3 {
			t.Errorf("documents = %d, %v; want 3", count, err)
		}
	})

	t.Run("basic RS-delimited objects with LF", func(t *testing.T) {
		s := newStream(
			t,
			"\x1e{\"a\":1}\n\x1e{\"b\":2}\n\x1e{\"c\":3}\n",
			ondemand.DefaultBatchSize,
		)
		keys := []string{"a", "b", "c"}
		expected := []int64{1, 2, 3}
		for i := range keys {
			doc := odsNext(t, s)
			v, err := doc.FindField(keys[i])
			if err != nil {
				t.Fatalf("doc %d: %v", i, err)
			}
			if n, err := v.Int64(); err != nil || n != expected[i] {
				t.Errorf("doc %d = %d, %v; want %d", i, n, err, expected[i])
			}
		}
		odsRequireEOF(t, s)
	})

	t.Run("multiple documents without trailing LF", func(t *testing.T) {
		s := newStream(t, "\x1e{\"a\":1}\x1e{\"b\":2}\x1e{\"c\":3}", ondemand.DefaultBatchSize)
		count, err := odsDrain(s)
		if err != nil || count != 3 {
			t.Errorf("documents = %d, %v; want 3", count, err)
		}
	})

	t.Run("single document without LF", func(t *testing.T) {
		s := newStream(t, "\x1e{\"a\":1}", ondemand.DefaultBatchSize)
		count, err := odsDrain(s)
		if err != nil || count != 1 {
			t.Errorf("documents = %d, %v; want 1", count, err)
		}
	})

	t.Run("scalar documents", func(t *testing.T) {
		s := newStream(
			t,
			"\x1e42\n\x1e\"hello\"\n\x1etrue\n\x1enull\n\x1e[1,2,3]\n",
			ondemand.DefaultBatchSize,
		)
		count, err := odsDrain(s)
		if err != nil || count != 5 {
			t.Errorf("documents = %d, %v; want 5", count, err)
		}
	})

	t.Run("current_index points to JSON value not RS", func(t *testing.T) {
		s := newStream(t, "\x1e1\n\x1e2\n", ondemand.DefaultBatchSize)
		if got := odsIndexes(t, s); !odsSliceEqual(got, []int{1, 4}) {
			t.Errorf("indexes = %v, want [1 4]", got)
		}
	})

	t.Run("RS-only input produces 0 documents", func(t *testing.T) {
		s := newStream(t, "\x1e\n\x1e\n", ondemand.DefaultBatchSize)
		count := 0
		for {
			_, err := s.Next()
			if errors.Is(err, io.EOF) {
				break
			}
			if err != nil {
				if sj.CodeOf(err) != sj.CodeEmpty {
					t.Errorf("error = %v, want EMPTY or zero documents", err)
				}
				break
			}
			count++
		}
		if count != 0 {
			t.Errorf("documents = %d, want 0", count)
		}
	})

	t.Run("RS-only input variants accept EMPTY or zero documents", func(t *testing.T) {
		for _, input := range []string{"\x1e", "\x1e\n", "\x1e\x1e", "\x1e \t\n", "\x1e\n\x1e\n\x1e\n"} {
			s := newStream(t, input, ondemand.DefaultBatchSize)
			count := 0
			for {
				_, err := s.Next()
				if errors.Is(err, io.EOF) {
					break
				}
				if err != nil {
					if sj.CodeOf(err) != sj.CodeEmpty {
						t.Errorf("%q error = %v, want EMPTY or zero documents", input, err)
					}
					break
				}
				count++
			}
			if count != 0 {
				t.Errorf("%q documents = %d, want 0", input, count)
			}
		}
	})

	t.Run("string documents current_index and source", func(t *testing.T) {
		s := newStream(t, "\x1e\"hello\"\n\x1e\"world\"\n", ondemand.DefaultBatchSize)
		wantIdx := []int{1, 10}
		wantSrc := []string{`"hello"`, `"world"`}
		wantVal := []string{"hello", "world"}
		for i := range wantIdx {
			doc := odsNext(t, s)
			if got := s.CurrentIndex(); got != wantIdx[i] {
				t.Errorf("doc %d current_index = %d, want %d", i, got, wantIdx[i])
			}
			if got := string(s.Source()); got != wantSrc[i] {
				t.Errorf("doc %d source = %q, want %q", i, got, wantSrc[i])
			}
			if got, err := doc.String(); err != nil || got != wantVal[i] {
				t.Errorf("doc %d = %q, %v; want %q", i, got, err, wantVal[i])
			}
		}
	})

	t.Run("whitespace between RS and value", func(t *testing.T) {
		s := newStream(t, "\x1e  {\"a\":1}\n\x1e\t\n{\"b\":2}\n", ondemand.DefaultBatchSize)
		count, err := odsDrain(s)
		if err != nil || count != 2 {
			t.Errorf("documents = %d, %v; want 2", count, err)
		}
	})

	t.Run("mixed document types in sequence", func(t *testing.T) {
		s := newStream(
			t,
			"\x1e123\n\x1e{\"x\":1}\n\x1e[1,2]\n\x1e\"str\"\n",
			ondemand.DefaultBatchSize,
		)
		doc := odsNext(t, s)
		if n, err := doc.Int64(); err != nil || n != 123 {
			t.Errorf("doc 0 = %d, %v; want 123", n, err)
		}
		doc = odsNext(t, s)
		if v, err := doc.FindField("x"); err != nil {
			t.Errorf("doc 1 x: %v", err)
		} else if n, err := v.Int64(); err != nil || n != 1 {
			t.Errorf("doc 1 x = %d, %v; want 1", n, err)
		}
		doc = odsNext(t, s)
		if _, err := doc.Root().Array(); err != nil {
			t.Errorf("doc 2 array: %v", err)
		}
		doc = odsNext(t, s)
		if v, err := doc.String(); err != nil || v != "str" {
			t.Errorf("doc 3 = %q, %v; want str", v, err)
		}
	})

	t.Run("source returns correct document slice", func(t *testing.T) {
		s := newStream(t, "\x1e[1,2,3]\n\x1e{\"a\":1}\n", ondemand.DefaultBatchSize)
		want := []string{"[1,2,3]", `{"a":1}`}
		if got := odsSources(t, s); !slices.Equal(got, want) {
			t.Errorf("sources = %q, want %q", got, want)
		}
	})

	t.Run("multibatch current_index and source", func(t *testing.T) {
		s := newStream(t, "\x1e {\"a\":1}\n\x1e\t{\"b\":2}\n", 10)
		wantIdx := []int{2, 12}
		wantSrc := []string{`{"a":1}`, `{"b":2}`}
		for i := range wantIdx {
			odsNext(t, s)
			if got := s.CurrentIndex(); got != wantIdx[i] {
				t.Errorf("doc %d current_index = %d, want %d", i, got, wantIdx[i])
			}
			if got := string(s.Source()); got != wantSrc[i] {
				t.Errorf("doc %d source = %q, want %q", i, got, wantSrc[i])
			}
		}
	})

	t.Run("small batch reports capacity", func(t *testing.T) {
		var b strings.Builder
		b.WriteString("\x1e[")
		for i := range 2000 {
			b.WriteByte('1')
			if i+1 < 2000 {
				b.WriteByte(',')
			} else {
				b.WriteByte(']')
			}
		}
		b.WriteByte('\n')
		s := newStream(t, b.String(), 1024)
		if _, err := s.Next(); sj.CodeOf(err) != sj.CodeCapacity {
			t.Errorf("Next = %v, want CAPACITY", err)
		}
	})

	t.Run("scalar trio: number, true, string", func(t *testing.T) {
		s := newStream(t, "\x1e1\n\x1etrue\n\x1e\"x\"\n", ondemand.DefaultBatchSize)
		wantIdx := []int{1, 4, 10}
		wantSrc := []string{"1", "true", `"x"`}
		for i := range wantIdx {
			doc := odsNext(t, s)
			if got := s.CurrentIndex(); got != wantIdx[i] {
				t.Errorf("doc %d current_index = %d, want %d", i, got, wantIdx[i])
			}
			if got := string(s.Source()); got != wantSrc[i] {
				t.Errorf("doc %d source = %q, want %q", i, got, wantSrc[i])
			}
			switch i {
			case 0:
				if n, err := doc.Int64(); err != nil || n != 1 {
					t.Errorf("doc 0 = %d, %v", n, err)
				}
			case 1:
				if v, err := doc.Bool(); err != nil || !v {
					t.Errorf("doc 1 = %v, %v", v, err)
				}
			case 2:
				if v, err := doc.String(); err != nil || v != "x" {
					t.Errorf("doc 2 = %q, %v", v, err)
				}
			}
		}
	})

	t.Run("scalar trio multibatch", func(t *testing.T) {
		s := newStream(t, "\x1e1\n\x1etrue\n\x1e\"x\"\n", 6)
		if got := odsIndexes(t, s); !odsSliceEqual(got, []int{1, 4, 10}) {
			t.Errorf("indexes = %v, want [1 4 10]", got)
		}
	})

	checkLargeScalars := func(t *testing.T, input string, batch int) {
		t.Helper()
		const n = 256
		s := newStream(t, input, batch)
		i := 0
		for {
			doc, err := s.Next()
			if errors.Is(err, io.EOF) {
				break
			}
			if err != nil {
				t.Fatalf("doc %d: %v", i, err)
			}
			if i >= n {
				t.Fatalf("document %d: too many", i)
			}
			switch i % 4 {
			case 0:
				if v, err := doc.Int64(); err != nil || v != int64(i) {
					t.Errorf("doc %d = %d, %v; want %d", i, v, err, i)
				}
			case 1:
				if v, err := doc.Bool(); err != nil || v != (i%2 != 0) {
					t.Errorf("doc %d = %v, %v", i, v, err)
				}
			case 2:
				if v, err := doc.String(); err != nil || v != fmt.Sprintf("s%d", i) {
					t.Errorf("doc %d = %q, %v", i, v, err)
				}
			case 3:
				if v, err := doc.IsNull(); err != nil || !v {
					t.Errorf("doc %d is_null = %v, %v", i, v, err)
				}
			}
			i++
		}
		if i != n {
			t.Errorf("documents = %d, want %d", i, n)
		}
	}

	buildScalars := func(withNoise bool) string {
		var b strings.Builder
		for i := range 256 {
			b.WriteByte('\x1e')
			if withNoise && i%7 == 0 && i > 0 {
				b.WriteByte('\x1e')
			}
			switch i % 4 {
			case 0:
				b.WriteString(strconv.Itoa(i))
			case 1:
				if i%2 != 0 {
					b.WriteString("true")
				} else {
					b.WriteString("false")
				}
			case 2:
				fmt.Fprintf(&b, "\"s%d\"", i)
			case 3:
				b.WriteString("null")
			}
			b.WriteByte('\n')
		}
		if withNoise {
			b.WriteByte('\x1e')
		}
		return b.String()
	}

	t.Run("large synthetic scalar stream multibatch", func(t *testing.T) {
		checkLargeScalars(t, buildScalars(false), 64)
	})

	t.Run("large synthetic scalar stream multibatch with separator noise", func(t *testing.T) {
		checkLargeScalars(t, buildScalars(true), 64)
	})

	checkIndexed := func(t *testing.T, input string, wantIdx []int) {
		t.Helper()
		s := newStream(t, input, ondemand.DefaultBatchSize)
		if got := odsIndexes(t, s); !odsSliceEqual(got, wantIdx) {
			t.Errorf("indexes = %v, want %v", got, wantIdx)
		}
	}

	t.Run("RS followed by LF then value", func(t *testing.T) {
		checkIndexed(t, "\x1e1\n\x1e2\n\x1e3\n", []int{1, 4, 7})
	})
	t.Run("RS followed by CRLF then value", func(t *testing.T) {
		checkIndexed(t, "\x1e1\r\n\x1e2\r\n\x1e3\r\n", []int{1, 5, 9})
	})
	t.Run("RS followed by single space then value", func(t *testing.T) {
		checkIndexed(t, "\x1e 1\n\x1e 2\n\x1e 3\n", []int{2, 6, 10})
	})
	t.Run("RS followed by tab then value", func(t *testing.T) {
		checkIndexed(t, "\x1e\t1\n\x1e\t2\n\x1e\t3\n", []int{2, 6, 10})
	})
	t.Run("RS followed by mixed whitespace then value", func(t *testing.T) {
		checkIndexed(t, "\x1e \t\r\n1\n\x1e \t\r\n2\n", []int{5, 12})
	})
	t.Run("RS with whitespace on both sides of scalar value", func(t *testing.T) {
		checkIndexed(t, "\x1e 1 \x1e 2 \x1e 3", []int{2, 6, 10})
	})
	t.Run("tight RS around arrays", func(t *testing.T) {
		checkIndexed(t, "\x1e[1,2]\x1e[3,4]\x1e[5,6]", []int{1, 7, 13})
	})
	t.Run("tight RS around string scalars", func(t *testing.T) {
		checkIndexed(t, "\x1e\"a\"\x1e\"b\"\x1e\"c\"", []int{1, 5, 9})
	})

	t.Run("tight RS around mixed containers", func(t *testing.T) {
		s := newStream(t, "\x1e{\"a\":1}\x1e[1,2]\x1e{\"b\":2}", ondemand.DefaultBatchSize)
		doc := odsNext(t, s)
		if got := s.CurrentIndex(); got != 1 {
			t.Errorf("doc 0 current_index = %d, want 1", got)
		}
		if v, err := doc.FindField("a"); err != nil {
			t.Errorf("doc 0 a: %v", err)
		} else if n, err := v.Int64(); err != nil || n != 1 {
			t.Errorf("doc 0 a = %d, %v", n, err)
		}
		doc = odsNext(t, s)
		if got := s.CurrentIndex(); got != 9 {
			t.Errorf("doc 1 current_index = %d, want 9", got)
		}
		if arr, err := doc.Root().Array(); err != nil {
			t.Errorf("doc 1 array: %v", err)
		} else if count, err := arr.CountElements(); err != nil || count != 2 {
			t.Errorf("doc 1 count = %d, %v", count, err)
		}
		doc = odsNext(t, s)
		if got := s.CurrentIndex(); got != 15 {
			t.Errorf("doc 2 current_index = %d, want 15", got)
		}
		if v, err := doc.FindField("b"); err != nil {
			t.Errorf("doc 2 b: %v", err)
		} else if n, err := v.Int64(); err != nil || n != 2 {
			t.Errorf("doc 2 b = %d, %v", n, err)
		}
	})

	t.Run("tight RS multibatch: 100 objects no whitespace, bs=32", func(t *testing.T) {
		var b strings.Builder
		for i := range 100 {
			b.WriteString("\x1e{\"i\":")
			b.WriteString(strconv.Itoa(i))
			b.WriteByte('}')
		}
		s := newStream(t, b.String(), 32)
		i := 0
		for {
			doc, err := s.Next()
			if errors.Is(err, io.EOF) {
				break
			}
			if err != nil {
				t.Fatalf("doc %d: %v", i, err)
			}
			v, err := doc.FindField("i")
			if err != nil {
				t.Fatalf("doc %d i: %v", i, err)
			}
			if n, err := v.Int64(); err != nil || n != int64(i) {
				t.Errorf("doc %d i = %d, %v", i, n, err)
			}
			i++
		}
		if i != 100 {
			t.Errorf("documents = %d, want 100", i)
		}
	})

	t.Run("spaced RS multibatch: 100 int scalars, bs=32", func(t *testing.T) {
		var b strings.Builder
		for i := range 100 {
			b.WriteString("\x1e ")
			b.WriteString(strconv.Itoa(i))
			b.WriteByte('\n')
		}
		s := newStream(t, b.String(), 32)
		i := 0
		for {
			doc, err := s.Next()
			if errors.Is(err, io.EOF) {
				break
			}
			if err != nil {
				t.Fatalf("doc %d: %v", i, err)
			}
			if n, err := doc.Int64(); err != nil || n != int64(i) {
				t.Errorf("doc %d = %d, %v", i, n, err)
			}
			i++
		}
		if i != 100 {
			t.Errorf("documents = %d, want 100", i)
		}
	})

	t.Run("leading/trailing/repeated RS separators around scalars", func(t *testing.T) {
		s := newStream(t, "\x1e\x1e1\n\x1e\x1e\x1e2\n\x1e", ondemand.DefaultBatchSize)
		want := []int64{1, 2}
		i := 0
		for {
			doc, err := s.Next()
			if errors.Is(err, io.EOF) {
				break
			}
			if err != nil {
				t.Fatalf("doc %d: %v", i, err)
			}
			if i >= len(want) {
				t.Fatalf("too many documents")
			}
			if n, err := doc.Int64(); err != nil || n != want[i] {
				t.Errorf("doc %d = %d, %v; want %d", i, n, err, want[i])
			}
			i++
		}
		if i != len(want) {
			t.Errorf("documents = %d, want %d", i, len(want))
		}
	})
}

func TestOnDemandStreamCommaDelimitedParity(t *testing.T) {
	newStream := func(t *testing.T, input string, batch int, format ondemand.StreamFormat) *ondemand.DocumentStream {
		t.Helper()
		var p ondemand.Parser
		return p.IterateManyWithFormatAndBatchSize([]byte(input), format, batch)
	}

	t.Run("basic comma-separated objects", func(t *testing.T) {
		s := newStream(
			t,
			`{"a":1},{"b":2},{"c":3}`,
			ondemand.DefaultBatchSize,
			ondemand.CommaDelimited,
		)
		keys := []string{"a", "b", "c"}
		expected := []int64{1, 2, 3}
		for i := range keys {
			doc := odsNext(t, s)
			v, err := doc.FindField(keys[i])
			if err != nil {
				t.Fatalf("doc %d: %v", i, err)
			}
			if n, err := v.Int64(); err != nil || n != expected[i] {
				t.Errorf("doc %d = %d, %v; want %d", i, n, err, expected[i])
			}
		}
	})

	t.Run("comma-separated with whitespace", func(t *testing.T) {
		s := newStream(
			t,
			`{"a":1} , {"b":2} , {"c":3}`,
			ondemand.DefaultBatchSize,
			ondemand.CommaDelimited,
		)
		count, err := odsDrain(s)
		if err != nil || count != 3 {
			t.Errorf("documents = %d, %v; want 3", count, err)
		}
	})

	t.Run("comma-separated arrays", func(t *testing.T) {
		s := newStream(t, `[1,2],[3,4],[5,6]`, ondemand.DefaultBatchSize, ondemand.CommaDelimited)
		count, err := odsDrain(s)
		if err != nil || count != 3 {
			t.Errorf("documents = %d, %v; want 3", count, err)
		}
	})

	t.Run("mixed document types", func(t *testing.T) {
		s := newStream(
			t,
			`{"a":1},[2,3],"string",42,true,null`,
			ondemand.DefaultBatchSize,
			ondemand.CommaDelimited,
		)
		count, err := odsDrain(s)
		if err != nil || count != 6 {
			t.Errorf("documents = %d, %v; want 6", count, err)
		}
	})

	t.Run("nested commas preserved", func(t *testing.T) {
		s := newStream(
			t,
			`{"a":[1,2,3]},{"b":{"c":4,"d":5}}`,
			ondemand.DefaultBatchSize,
			ondemand.CommaDelimited,
		)
		doc := odsNext(t, s)
		av, err := doc.FindField("a")
		if err != nil {
			t.Fatalf("doc 0 a: %v", err)
		}
		arr, err := av.Array()
		if err != nil {
			t.Fatalf("doc 0 a array: %v", err)
		}
		if n, err := arr.CountElements(); err != nil || n != 3 {
			t.Errorf("doc 0 a count = %d, %v; want 3", n, err)
		}
		doc = odsNext(t, s)
		bv, err := doc.FindField("b")
		if err != nil {
			t.Fatalf("doc 1 b: %v", err)
		}
		bObj, err := bv.Object()
		if err != nil {
			t.Fatalf("doc 1 b object: %v", err)
		}
		cv, err := bObj.FindField("c")
		if err != nil {
			t.Fatalf("doc 1 b.c: %v", err)
		}
		dv, err := bObj.FindField("d")
		if err != nil {
			t.Fatalf("doc 1 b.d: %v", err)
		}
		if c, err := cv.Int64(); err != nil || c != 4 {
			t.Errorf("b.c = %d, %v; want 4", c, err)
		}
		if d, err := dv.Int64(); err != nil || d != 5 {
			t.Errorf("b.d = %d, %v; want 5", d, err)
		}
	})

	t.Run("single document no comma", func(t *testing.T) {
		s := newStream(t, `{"a":1}`, ondemand.DefaultBatchSize, ondemand.CommaDelimited)
		count, err := odsDrain(s)
		if err != nil || count != 1 {
			t.Errorf("documents = %d, %v; want 1", count, err)
		}
	})

	t.Run("current_index points to JSON value", func(t *testing.T) {
		s := newStream(t, `{"a":1},{"b":2}`, ondemand.DefaultBatchSize, ondemand.CommaDelimited)
		if got := odsIndexes(t, s); !odsSliceEqual(got, []int{0, 8}) {
			t.Errorf("indexes = %v, want [0 8]", got)
		}
	})

	t.Run("source returns correct document slice", func(t *testing.T) {
		s := newStream(t, `[1,2,3],{"a":1}`, ondemand.DefaultBatchSize, ondemand.CommaDelimited)
		want := []string{"[1,2,3]", `{"a":1}`}
		if got := odsSources(t, s); !slices.Equal(got, want) {
			t.Errorf("sources = %q, want %q", got, want)
		}
	})

	t.Run("multibatch current_index and source", func(t *testing.T) {
		s := newStream(t, `{"a":1}, {"b":2}`, 10, ondemand.CommaDelimited)
		wantIdx := []int{0, 9}
		wantSrc := []string{`{"a":1}`, `{"b":2}`}
		for i := range wantIdx {
			odsNext(t, s)
			if got := s.CurrentIndex(); got != wantIdx[i] {
				t.Errorf("doc %d current_index = %d, want %d", i, got, wantIdx[i])
			}
			if got := string(s.Source()); got != wantSrc[i] {
				t.Errorf("doc %d source = %q, want %q", i, got, wantSrc[i])
			}
		}
	})

	t.Run("small batch reports capacity", func(t *testing.T) {
		var b strings.Builder
		b.WriteString("  [")
		for i := range 2000 {
			b.WriteByte('1')
			if i+1 < 2000 {
				b.WriteByte(',')
			} else {
				b.WriteByte(']')
			}
		}
		s := newStream(t, b.String(), 1024, ondemand.CommaDelimited)
		if _, err := s.Next(); sj.CodeOf(err) != sj.CodeCapacity {
			t.Errorf("Next = %v, want CAPACITY", err)
		}
	})

	t.Run("scalar quintet", func(t *testing.T) {
		s := newStream(t, `1,2,"x",true,null`, ondemand.DefaultBatchSize, ondemand.CommaDelimited)
		wantIdx := []int{0, 2, 4, 8, 13}
		wantSrc := []string{"1", "2", `"x"`, "true", "null"}
		for i := range wantIdx {
			doc := odsNext(t, s)
			if got := s.CurrentIndex(); got != wantIdx[i] {
				t.Errorf("doc %d current_index = %d, want %d", i, got, wantIdx[i])
			}
			if got := string(s.Source()); got != wantSrc[i] {
				t.Errorf("doc %d source = %q, want %q", i, got, wantSrc[i])
			}
			switch i {
			case 0:
				if n, err := doc.Int64(); err != nil || n != 1 {
					t.Errorf("doc 0 = %d, %v", n, err)
				}
			case 1:
				if n, err := doc.Int64(); err != nil || n != 2 {
					t.Errorf("doc 1 = %d, %v", n, err)
				}
			case 2:
				if v, err := doc.String(); err != nil || v != "x" {
					t.Errorf("doc 2 = %q, %v", v, err)
				}
			case 3:
				if v, err := doc.Bool(); err != nil || !v {
					t.Errorf("doc 3 = %v, %v", v, err)
				}
			case 4:
				if v, err := doc.IsNull(); err != nil || !v {
					t.Errorf("doc 4 is_null = %v, %v", v, err)
				}
			}
		}
	})

	t.Run("scalar quintet multibatch", func(t *testing.T) {
		s := newStream(t, `1,2,"x",true,null`, 8, ondemand.CommaDelimited)
		if got := odsIndexes(t, s); !odsSliceEqual(got, []int{0, 2, 4, 8, 13}) {
			t.Errorf("indexes = %v, want [0 2 4 8 13]", got)
		}
	})

	checkLarge := func(t *testing.T, input string) {
		t.Helper()
		const n = 256
		s := newStream(t, input, 64, ondemand.CommaDelimited)
		i := 0
		for {
			doc, err := s.Next()
			if errors.Is(err, io.EOF) {
				break
			}
			if err != nil {
				t.Fatalf("doc %d: %v", i, err)
			}
			if i >= n {
				t.Fatalf("too many documents")
			}
			switch i % 4 {
			case 0:
				if v, err := doc.Int64(); err != nil || v != int64(i) {
					t.Errorf("doc %d = %d, %v", i, v, err)
				}
			case 1:
				if v, err := doc.Bool(); err != nil || v != (i%2 != 0) {
					t.Errorf("doc %d = %v, %v", i, v, err)
				}
			case 2:
				if v, err := doc.String(); err != nil || v != fmt.Sprintf("s%d", i) {
					t.Errorf("doc %d = %q, %v", i, v, err)
				}
			case 3:
				if v, err := doc.IsNull(); err != nil || !v {
					t.Errorf("doc %d is_null = %v, %v", i, v, err)
				}
			}
			i++
		}
		if i != n {
			t.Errorf("documents = %d, want %d", i, n)
		}
	}

	buildCommaScalars := func(noise bool) string {
		var b strings.Builder
		if noise {
			b.WriteByte(',')
		}
		for i := range 256 {
			if i > 0 {
				b.WriteByte(',')
			}
			if noise && i%5 == 0 && i > 0 {
				b.WriteByte(',')
			}
			switch i % 4 {
			case 0:
				b.WriteString(strconv.Itoa(i))
			case 1:
				if i%2 != 0 {
					b.WriteString("true")
				} else {
					b.WriteString("false")
				}
			case 2:
				fmt.Fprintf(&b, "\"s%d\"", i)
			case 3:
				b.WriteString("null")
			}
		}
		if noise {
			b.WriteString(",,")
		}
		return b.String()
	}

	t.Run("large synthetic scalar stream multibatch", func(t *testing.T) {
		checkLarge(t, buildCommaScalars(false))
	})

	t.Run("large synthetic scalar stream multibatch with separator noise", func(t *testing.T) {
		checkLarge(t, buildCommaScalars(true))
	})

	t.Run("leading/trailing/repeated commas around scalars", func(t *testing.T) {
		s := newStream(t, `,1,,2,,"x",,`, ondemand.DefaultBatchSize, ondemand.CommaDelimited)
		want := []string{"1", "2", `"x"`}
		for i, expected := range want {
			doc := odsNext(t, s)
			switch i {
			case 0, 1:
				if n, err := doc.Int64(); err != nil || strconv.FormatInt(n, 10) != expected {
					t.Errorf("doc %d = %d, %v; want %s", i, n, err, expected)
				}
			case 2:
				if v, err := doc.String(); err != nil || v != "x" {
					t.Errorf("doc 2 = %q, %v; want x", v, err)
				}
			}
		}
		odsRequireEOF(t, s)
	})

	t.Run("comma_delimited_array basic", func(t *testing.T) {
		s := newStream(t, `[1,2,3]`, ondemand.DefaultBatchSize, ondemand.CommaDelimitedArray)
		for i, want := range []int64{1, 2, 3} {
			doc := odsNext(t, s)
			if n, err := doc.Int64(); err != nil || n != want {
				t.Errorf("doc %d = %d, %v; want %d", i, n, err, want)
			}
		}
		odsRequireEOF(t, s)
	})

	t.Run("comma_delimited_array mixed scalar types", func(t *testing.T) {
		s := newStream(
			t,
			`[1, "a", true, null, {"x":1}]`,
			ondemand.DefaultBatchSize,
			ondemand.CommaDelimitedArray,
		)
		count, err := odsDrain(s)
		if err != nil || count != 5 {
			t.Errorf("documents = %d, %v; want 5", count, err)
		}
	})

	t.Run("comma_delimited_array empty", func(t *testing.T) {
		s := newStream(t, `[]`, ondemand.DefaultBatchSize, ondemand.CommaDelimitedArray)
		count, err := odsDrain(s)
		if err != nil || count != 0 {
			t.Errorf("documents = %d, %v; want 0", count, err)
		}
	})

	t.Run("comma_delimited_array empty with interior whitespace", func(t *testing.T) {
		s := newStream(t, "[  \t\n]", ondemand.DefaultBatchSize, ondemand.CommaDelimitedArray)
		count, err := odsDrain(s)
		if err != nil || count != 0 {
			t.Errorf("documents = %d, %v; want 0", count, err)
		}
	})

	t.Run("comma_delimited_array surrounding whitespace stripped", func(t *testing.T) {
		s := newStream(
			t,
			" \t\n\r[ 1, 2, 3 ] \t\n\r",
			ondemand.DefaultBatchSize,
			ondemand.CommaDelimitedArray,
		)
		count := 0
		var sum int64
		for {
			doc, err := s.Next()
			if errors.Is(err, io.EOF) {
				break
			}
			if err != nil {
				t.Fatalf("doc %d: %v", count, err)
			}
			n, err := doc.Int64()
			if err != nil {
				t.Fatalf("doc %d value: %v", count, err)
			}
			sum += n
			count++
		}
		if count != 3 || sum != 6 {
			t.Errorf("count, sum = %d, %d; want 3, 6", count, sum)
		}
	})

	t.Run("comma_delimited_array nested commas preserved", func(t *testing.T) {
		s := newStream(
			t,
			`[{"a":1,"b":2},{"c":[3,4,5]}]`,
			ondemand.DefaultBatchSize,
			ondemand.CommaDelimitedArray,
		)
		doc := odsNext(t, s)
		av, err := doc.FindField("a")
		if err != nil {
			t.Fatalf("doc 0 a: %v", err)
		}
		bv, err := doc.FindField("b")
		if err != nil {
			t.Fatalf("doc 0 b: %v", err)
		}
		if a, err := av.Int64(); err != nil || a != 1 {
			t.Errorf("a = %d, %v", a, err)
		}
		if b, err := bv.Int64(); err != nil || b != 2 {
			t.Errorf("b = %d, %v", b, err)
		}
		doc = odsNext(t, s)
		cv, err := doc.FindField("c")
		if err != nil {
			t.Fatalf("doc 1 c: %v", err)
		}
		arr, err := cv.Array()
		if err != nil {
			t.Fatalf("doc 1 c array: %v", err)
		}
		if n, err := arr.CountElements(); err != nil || n != 3 {
			t.Errorf("c count = %d, %v; want 3", n, err)
		}
	})

	for _, tc := range []struct {
		name  string
		input string
	}{
		{"comma_delimited_array missing leading bracket is TAPE_ERROR", `1,2,3`},
		{"comma_delimited_array missing trailing bracket is TAPE_ERROR", `[1,2,3`},
		{"comma_delimited_array empty input is TAPE_ERROR", ``},
		{"comma_delimited_array whitespace-only input is TAPE_ERROR", "   \t\n"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			s := newStream(t, tc.input, ondemand.DefaultBatchSize, ondemand.CommaDelimitedArray)
			_, err := odsNextRecover(t, s)
			if sj.CodeOf(err) != sj.CodeTape {
				t.Errorf("Next = %v, want TAPE_ERROR", err)
			}
		})
	}

	t.Run("comma_delimited_array multibatch large array", func(t *testing.T) {
		var b strings.Builder
		b.WriteByte('[')
		for i := range 256 {
			if i > 0 {
				b.WriteByte(',')
			}
			b.WriteString(strconv.Itoa(i))
		}
		b.WriteByte(']')
		s := newStream(t, b.String(), 64, ondemand.CommaDelimitedArray)
		count := 0
		for {
			doc, err := s.Next()
			if errors.Is(err, io.EOF) {
				break
			}
			if err != nil {
				t.Fatalf("doc %d: %v", count, err)
			}
			if n, err := doc.Int64(); err != nil || n != int64(count) {
				t.Errorf("doc %d = %d, %v", count, n, err)
			}
			count++
		}
		if count != 256 {
			t.Errorf("documents = %d, want 256", count)
		}
	})
}

// odsWalkIgnoringErrors visits every value, carrying on after errors, and
// records whether an error was found, as the C++ helper does.
func odsWalkIgnoringErrors(v ondemand.Value, depth int, errorFound *bool) {
	if depth > 16 {
		return
	}
	typ, err := v.Type()
	if err != nil {
		*errorFound = true
		return
	}
	switch typ {
	case ondemand.TypeArray:
		arr, err := v.Array()
		if err != nil {
			*errorFound = true
			return
		}
		for {
			el, ok, err := arr.Next()
			if err != nil {
				*errorFound = true
				return
			}
			if !ok {
				return
			}
			odsWalkIgnoringErrors(el, depth+1, errorFound)
		}
	case ondemand.TypeObject:
		obj, err := v.Object()
		if err != nil {
			*errorFound = true
			return
		}
		for {
			field, ok, err := obj.Next()
			if err != nil {
				*errorFound = true
				return
			}
			if !ok {
				return
			}
			if _, err := field.UnescapedKey(); err != nil {
				*errorFound = true
				continue
			}
			odsWalkIgnoringErrors(field.Val, depth+1, errorFound)
		}
	case ondemand.TypeString:
		if _, err := v.String(); err != nil {
			*errorFound = true
		}
	case ondemand.TypeNumber:
		if _, err := v.Float64(); err != nil {
			*errorFound = true
		}
	case ondemand.TypeBool:
		if _, err := v.Bool(); err != nil {
			*errorFound = true
		}
	default:
		if _, err := v.IsNull(); err != nil {
			*errorFound = true
		}
	}
}

// odsAppendValues appends the arrays, strings and integers of v to out,
// carrying on after errors and returning the first error.
func odsAppendValues(v ondemand.Value, out *[]byte) error {
	typ, err := v.Type()
	if err != nil {
		return err
	}
	if typ == ondemand.TypeArray {
		arr, err := v.Array()
		if err != nil {
			return err
		}
		*out = append(*out, '[')
		firstErr := error(nil)
		for {
			el, ok, err := arr.Next()
			if err != nil {
				if firstErr == nil {
					firstErr = err
				}
				break
			}
			if !ok {
				break
			}
			if (*out)[len(*out)-1] != '[' {
				*out = append(*out, ',')
			}
			if err := odsAppendValues(el, out); err != nil && firstErr == nil {
				firstErr = err
			}
		}
		*out = append(*out, ']')
		return firstErr
	}
	if typ == ondemand.TypeString {
		s, err := v.String()
		if err == nil {
			*out = append(*out, s...)
		}
		return err
	}
	x, err := v.Int64()
	if err == nil {
		*out = strconv.AppendInt(*out, x, 10)
	}
	return err
}

func TestOnDemandStreamErrorParity(t *testing.T) {
	t.Run("stream_stops_after_fatal_error", func(t *testing.T) {
		var lines, seq, commas strings.Builder
		lines.WriteString("{\"a\":1,\"b\" 1}\n")
		seq.WriteString("\x1e{\"a\":1,\"b\" 1}\n")
		commas.WriteString("{\"a\":1,\"b\" 1},")
		for range 20 {
			lines.WriteString("{\"b\":2}\n")
			seq.WriteString("\x1e{\"b\":2}\n")
			commas.WriteString("{\"b\":2},")
		}
		cases := []struct {
			input  string
			format ondemand.StreamFormat
		}{
			{lines.String(), ondemand.WhitespaceDelimited},
			{lines.String(), ondemand.NewlineDelimited},
			{seq.String(), ondemand.JSONSequence},
			{commas.String(), ondemand.CommaDelimited},
		}
		for ci, c := range cases {
			for _, batch := range []int{len(c.input), 64} {
				t.Run(fmt.Sprintf("%d/%d", ci, batch), func(t *testing.T) {
					var p ondemand.Parser
					s := p.IterateManyWithFormatAndBatchSize([]byte(c.input), c.format, batch)
					count := 0
					for {
						doc, err := s.Next()
						if errors.Is(err, io.EOF) {
							break
						}
						count++
						if err != nil {
							if count == 1 {
								t.Errorf("first document error: %v, want success", err)
							} else if sj.CodeOf(err) != sj.CodeTape {
								t.Errorf("document %d error = %v, want TAPE_ERROR", count-1, err)
							}
							continue
						}
						obj, oerr := doc.Root().Object()
						if count == 1 {
							if oerr != nil {
								t.Errorf("first get_object: %v", oerr)
								continue
							}
							var keyErr error
							for {
								field, ok, err := obj.Next()
								if err != nil {
									break
								}
								if !ok {
									break
								}
								_, keyErr = field.UnescapedKey()
							}
							if sj.CodeOf(keyErr) != sj.CodeTape {
								t.Errorf("last key error = %v, want TAPE_ERROR", keyErr)
							}
						} else if sj.CodeOf(oerr) != sj.CodeTape {
							t.Errorf("document %d get_object = %v, want TAPE_ERROR", count-1, oerr)
						}
					}
					if count != 2 {
						t.Errorf("documents = %d, want 2", count)
					}
				})
			}
		}
	})

	t.Run("unbalanced_document_at_batch_end", func(t *testing.T) {
		const a = "[,+,,,,,,[,,,,,,],],],[,,,,,,],],]],],],]]][,,]]][,,,,,,,[,,],],[,,,,,,],],]]],]]],]]]"
		const b = "[,+,,,,,,[,,,,,,],,]],[,,,,,,],],]],],],]]][,,,,,,,[,,,,,\x00\x11,],],[,,,,,,],],]]],]]],]]]"
		const c = "\n:]+1\n{]]\"a\"]: ,,:: ] ]\n]\x1e \x1e\x1e],}\x1e,,}\x1e[\x1e],["
		cases := []struct {
			input  string
			format ondemand.StreamFormat
			batch  int
		}{
			{a, ondemand.WhitespaceDelimited, 64},
			{a, ondemand.NewlineDelimited, 64},
			{b, ondemand.WhitespaceDelimited, 64},
			{b, ondemand.NewlineDelimited, 64},
			{c, ondemand.JSONSequence, 41},
		}
		for ci, test := range cases {
			t.Run(strconv.Itoa(ci), func(t *testing.T) {
				var p ondemand.Parser
				s := p.IterateManyWithFormatAndBatchSize(
					[]byte(test.input),
					test.format,
					test.batch,
				)
				errorFound := false
				count := 0
				for {
					doc, err := s.Next()
					if errors.Is(err, io.EOF) {
						break
					}
					count++
					if count > 100 {
						break
					}
					if err != nil {
						errorFound = true
						continue
					}
					odsWalkIgnoringErrors(doc.Root(), 0, &errorFound)
				}
				if !errorFound && s.TruncatedBytes() == 0 {
					t.Error("no error found and no truncated bytes")
				}
			})
		}
	})

	t.Run("stream_does_not_read_past_batch", func(t *testing.T) {
		var wsPrefix, commaPrefix, rsPrefix strings.Builder
		for range 100 {
			wsPrefix.WriteString("[0] ")
			commaPrefix.WriteString("[0],")
			rsPrefix.WriteString("\x1e[0]\n")
		}
		cases := []struct {
			input  string
			format ondemand.StreamFormat
		}{
			{`[[2[["]`, ondemand.CommaDelimitedArray},
			{"[" + commaPrefix.String() + `[2[["]`, ondemand.CommaDelimitedArray},
			{`[2[["]`, ondemand.WhitespaceDelimited},
			{wsPrefix.String() + `[2[["]`, ondemand.WhitespaceDelimited},
			{`[2[["]`, ondemand.WhitespaceDelimited},
			{wsPrefix.String() + `[2[["]`, ondemand.WhitespaceDelimited},
			{"\x1e" + `[2[["]`, ondemand.JSONSequence},
			{rsPrefix.String() + "\x1e" + `[2[["]`, ondemand.JSONSequence},
			{`[2[["]`, ondemand.CommaDelimited},
			{commaPrefix.String() + `[2[["]`, ondemand.CommaDelimited},
			{`[2[["]`, ondemand.CommaDelimited},
			{commaPrefix.String() + `[2[["]`, ondemand.CommaDelimited},
			{`[1,] "a)`, ondemand.WhitespaceDelimited},
			{`[1,"x":2] "a)`, ondemand.WhitespaceDelimited},
		}
		for ci, c := range cases {
			useAt := c.input[3] == '"'
			for _, batch := range []int{1000000, 64} {
				t.Run(fmt.Sprintf("%d/%d", ci, batch), func(t *testing.T) {
					var p ondemand.Parser
					s := p.IterateManyWithFormatAndBatchSize([]byte(c.input), c.format, batch)
					gotError := false
					for {
						doc, err := s.Next()
						if errors.Is(err, io.EOF) {
							break
						}
						var text []byte
						if err == nil {
							if useAt {
								if arr, aerr := doc.Root().Array(); aerr == nil {
									if el, aerr := arr.At(2); aerr == nil {
										var sv string
										sv, err = el.String()
										text = append(text, sv...)
									} else {
										err = aerr
									}
								} else {
									err = aerr
								}
							} else {
								err = odsAppendValues(doc.Root(), &text)
							}
						}
						if err != nil {
							gotError = true
							continue
						}
						if string(text) != "[0]" {
							t.Errorf("unexpected document %q", text)
						}
					}
					if !gotError {
						t.Error("no error reported")
					}
				})
			}
		}
	})

	t.Run("fuzzaccess", func(t *testing.T) {
		var p ondemand.Parser
		s := p.IterateMany([]byte("\xff         \n~~\n{}"))
		boolCount := 0
		totalCount := 0
		for {
			doc, err := s.Next()
			if errors.Is(err, io.EOF) {
				break
			}
			if err != nil {
				continue
			}
			totalCount++
			if b, err := doc.Bool(); err == nil && b {
				boolCount++
			}
			if _, err := doc.String(); err != nil {
				break
			}
		}
		if boolCount != 0 || totalCount != 1 {
			t.Errorf("bool_count = %d, total_count = %d; want 0, 1", boolCount, totalCount)
		}
	})

	t.Run("issue2137", func(t *testing.T) {
		var p ondemand.Parser
		s := p.IterateMany([]byte("true  {  "))
		doc := odsNext(t, s)
		if b, err := doc.Bool(); err != nil || !b {
			t.Errorf("get_bool = %v, %v; want true", b, err)
		}
		if raw, err := doc.RawJSONToken(); err != nil || string(raw) != "true  " {
			t.Errorf("raw_json_token = %q, %v; want true  ", raw, err)
		}
		if got := s.TruncatedBytes(); got != 3 {
			t.Errorf("truncated_bytes = %d, want 3", got)
		}
	})

	t.Run("issue1668", func(t *testing.T) {
		input := "[" + strings.Repeat("1,", 99) + "1]"
		var p ondemand.Parser
		s := p.IterateManyWithBatchSize([]byte(input), 50)
		if doc, err := s.Next(); !errors.Is(err, io.EOF) {
			if err != nil {
				if sj.CodeOf(err) != sj.CodeCapacity {
					t.Fatalf("Next = %v, want CAPACITY", err)
				}
			} else if _, err := doc.AtPointer("/40"); sj.CodeOf(err) != sj.CodeCapacity {
				t.Fatalf("at_pointer = %v, want CAPACITY", err)
			}
			if got := s.TruncatedBytes(); got != len(input) {
				t.Errorf("truncated_bytes = %d, want %d", got, len(input))
			}
		}
	})

	t.Run("issue1668_long", func(t *testing.T) {
		input := strings.Repeat("[1,2,3,4,5] ", 6) + "[" + strings.Repeat("1,", 99) + "1]"
		var p ondemand.Parser
		s := p.IterateManyWithBatchSize([]byte(input), 50)
		counter := 0
		for {
			doc, err := s.Next()
			if errors.Is(err, io.EOF) {
				break
			}
			if counter < 6 {
				if err != nil {
					t.Fatalf("doc %d: %v", counter, err)
				}
				v, err := doc.AtPointer("/4")
				if err != nil {
					t.Fatalf("doc %d at_pointer: %v", counter, err)
				}
				if n, err := v.Int64(); err != nil || n != 5 {
					t.Fatalf("doc %d /4 = %d, %v", counter, n, err)
				}
			} else {
				if err != nil {
					if sj.CodeOf(err) != sj.CodeCapacity {
						t.Fatalf("doc %d: %v, want CAPACITY", counter, err)
					}
				} else if _, err := doc.AtPointer("/4"); sj.CodeOf(err) != sj.CodeCapacity {
					t.Fatalf("doc %d at_pointer = %v, want CAPACITY", counter, err)
				}
				// The remaining bytes of this input after the last complete
				// document (the C++ test's larger input leaves 293).
				if got := s.TruncatedBytes(); got != 201 {
					t.Errorf("truncated_bytes = %d, want 201", got)
				}
				break
			}
			counter++
		}
	})
}

func TestOnDemandStreamScalarsParity(t *testing.T) {
	firstDoc := func(t *testing.T, input string) *ondemand.Document {
		t.Helper()
		var p ondemand.Parser
		s := p.IterateMany([]byte(input))
		return odsNext(t, s)
	}

	t.Run("string_with_trailing", func(t *testing.T) {
		doc := firstDoc(t, ` "a string" badstuff `)
		if s, err := doc.String(); err != nil || s != "a string" {
			t.Errorf("get_string = %q, %v; want a string", s, err)
		}
	})

	t.Run("uint64_with_trailing", func(t *testing.T) {
		doc := firstDoc(t, ` 133 badstuff `)
		if n, err := doc.Uint64(); err != nil || n != 133 {
			t.Errorf("get_uint64 = %d, %v; want 133", n, err)
		}
	})

	t.Run("int64_with_trailing", func(t *testing.T) {
		doc := firstDoc(t, ` 133 badstuff `)
		if n, err := doc.Int64(); err != nil || n != 133 {
			t.Errorf("get_int64 = %d, %v; want 133", n, err)
		}
	})

	t.Run("uint32_with_trailing", func(t *testing.T) {
		doc := firstDoc(t, ` 133 badstuff `)
		if n, err := doc.Uint32(); err != nil || n != 133 {
			t.Errorf("get_uint32 = %d, %v; want 133", n, err)
		}
	})

	t.Run("int32_with_trailing", func(t *testing.T) {
		doc := firstDoc(t, ` 133 badstuff `)
		if n, err := doc.Int32(); err != nil || n != 133 {
			t.Errorf("get_int32 = %d, %v; want 133", n, err)
		}
	})

	t.Run("double_with_trailing", func(t *testing.T) {
		doc := firstDoc(t, ` 133 badstuff `)
		if n, err := doc.Float64(); err != nil || n != 133 {
			t.Errorf("get_double = %v, %v; want 133", n, err)
		}
	})

	t.Run("bool_with_trailing", func(t *testing.T) {
		doc := firstDoc(t, ` true badstuff `)
		if b, err := doc.Bool(); err != nil || !b {
			t.Errorf("get_bool = %v, %v; want true", b, err)
		}
	})

	t.Run("null_with_trailing", func(t *testing.T) {
		doc := firstDoc(t, ` null badstuff `)
		if b, err := doc.IsNull(); err != nil || !b {
			t.Errorf("is_null = %v, %v; want true", b, err)
		}
	})

	t.Run("raw_json_of_scalar_documents", func(t *testing.T) {
		var p ondemand.Parser
		s := p.IterateMany([]byte(`1 "a" true [2] null {"b":3} 4`))
		want := []string{"1", `"a"`, "true", "[2]", "null", `{"b":3}`, "4"}
		var got []string
		for {
			doc, err := s.Next()
			if errors.Is(err, io.EOF) {
				break
			}
			if err != nil {
				t.Fatalf("doc %d: %v", len(got), err)
			}
			raw, err := doc.MarshalJSON()
			if err != nil {
				t.Fatalf("doc %d raw: %v", len(got), err)
			}
			got = append(got, string(raw))
		}
		if !slices.Equal(got, want) {
			t.Errorf("raw documents = %q, want %q", got, want)
		}

		s = p.IterateMany([]byte("5 6 7"))
		total := int64(0)
		count := 0
		for {
			doc, err := s.Next()
			if errors.Is(err, io.EOF) {
				break
			}
			if err != nil {
				t.Fatalf("doc %d: %v", count, err)
			}
			n, err := doc.Int64()
			if err != nil {
				t.Fatalf("doc %d int: %v", count, err)
			}
			raw, err := doc.MarshalJSON()
			if err != nil {
				t.Fatalf("doc %d raw: %v", count, err)
			}
			if string(raw) != strconv.FormatInt(n, 10) {
				t.Errorf("doc %d raw = %q, want %d", count, raw, n)
			}
			total += n
			count++
		}
		if count != 3 || total != 18 {
			t.Errorf("count, total = %d, %d; want 3, 18", count, total)
		}
	})

	t.Run("raw_json_ends_on_the_document", func(t *testing.T) {
		cases := []struct {
			format    ondemand.StreamFormat
			input     string
			expected  []string
			truncated int
		}{
			{ondemand.WhitespaceDelimited, "true [1] false {\"a\":1}  \"s\" \n",
				[]string{"true", "[1]", "false", `{"a":1}`, `"s"`}, 0},
			{ondemand.WhitespaceDelimited, "1\n[2]\n{\"b\":3}\n\"x y\"\n",
				[]string{"1", "[2]", `{"b":3}`, `"x y"`}, 0},
			{ondemand.WhitespaceDelimited, "1[2]\"s\"{\"k\":1}\"a\\\"b\" \"c\\\\\" -1.5e3",
				[]string{"1", "[2]", `"s"`, `{"k":1}`, `"a\"b"`, `"c\\"`, "-1.5e3"}, 0},
			{ondemand.WhitespaceDelimited, "1 \"a b\" [2,", []string{"1", `"a b"`}, 3},
			{ondemand.WhitespaceDelimited, "[1]  [2,", []string{"[1]"}, 3},
			{ondemand.CommaDelimited, "1, [2] , {\"c\":3},\"q\" ,4",
				[]string{"1", "[2]", `{"c":3}`, `"q"`, "4"}, 0},
			{ondemand.CommaDelimited, "1, \"a\", [2,", []string{"1", `"a"`}, 3},
			{ondemand.JSONSequence, "\x1e1\n\x1e[2]\n\x1e\"s\"\n\x1e{\"d\":4}\n",
				[]string{"1", "[2]", `"s"`, `{"d":4}`}, 0},
		}
		for ci, c := range cases {
			t.Run(strconv.Itoa(ci), func(t *testing.T) {
				var p ondemand.Parser
				s := p.IterateManyWithFormatAndBatchSize(
					[]byte(c.input),
					c.format,
					ondemand.DefaultBatchSize,
				)
				i := 0
				for {
					doc, err := s.Next()
					if errors.Is(err, io.EOF) {
						break
					}
					if err != nil {
						t.Fatalf("doc %d: %v", i, err)
					}
					raw, err := doc.RawJSON()
					if err != nil {
						t.Fatalf("doc %d raw: %v", i, err)
					}
					if i >= len(c.expected) {
						t.Fatalf("doc %d: too many documents", i)
					}
					if string(raw) != c.expected[i] {
						t.Errorf("doc %d raw = %q, want %q", i, raw, c.expected[i])
					}
					i++
				}
				if i != len(c.expected) {
					t.Errorf("documents = %d, want %d", i, len(c.expected))
				}
				if got := s.TruncatedBytes(); got != c.truncated {
					t.Errorf("truncated_bytes = %d, want %d", got, c.truncated)
				}
			})
		}
	})

	t.Run("raw_json_token_in_truncated_last_document", func(t *testing.T) {
		cases := []struct {
			format ondemand.StreamFormat
			input  string
		}{
			{ondemand.WhitespaceDelimited, `},{"":`},
			{ondemand.NewlineDelimited, `},{"":`},
			{ondemand.CommaDelimited, `},{"":`},
			{ondemand.JSONSequence, `},{"":`},
			{ondemand.WhitespaceDelimited, `{"a":1}},{"b":`},
			{ondemand.JSONSequence, "\x1e}\x1e{\"\":\""},
		}
		for ci, c := range cases {
			t.Run(strconv.Itoa(ci), func(t *testing.T) {
				var p ondemand.Parser
				s := p.IterateManyWithFormatAndBatchSize(
					[]byte(c.input),
					c.format,
					ondemand.DefaultBatchSize,
				)
				end := len(c.input)
				for {
					doc, err := s.Next()
					if errors.Is(err, io.EOF) {
						break
					}
					if err != nil {
						break
					}
					if obj, err := doc.Root().Object(); err == nil {
						for {
							field, ok, err := obj.Next()
							if err != nil || !ok {
								break
							}
							token, err := field.Val.RawJSONToken()
							if err != nil {
								break
							}
							if len(token) > end {
								t.Errorf("token size %d exceeds input size %d", len(token), end)
							}
							if raw, err := field.Val.RawJSON(); err == nil && len(raw) > end {
								t.Errorf("json string size %d exceeds input size %d", len(raw), end)
							}
							break
						}
					}
					if !doc.IsAlive() {
						break
					}
					if err := doc.Rewind(); err != nil {
						t.Errorf("rewind: %v", err)
					}
					_, _ = doc.MarshalJSON()
					if !doc.IsAlive() {
						break
					}
				}
			})
		}
	})
}

func TestOnDemandStreamDelimitedParity(t *testing.T) {
	t.Run("delimited_partial_read", func(t *testing.T) {
		cases := []struct {
			input  string
			format ondemand.StreamFormat
		}{
			{"{\"a\":1,\"b\":2}\n{\"a\":3,\"b\":4}\n{\"a\":5,\"b\":6}", ondemand.NewlineDelimited},
			{
				"\x1E{\"a\":1,\"b\":2}\n\x1E{\"a\":3,\"b\":4}\n\x1E{\"a\":5,\"b\":6}\n",
				ondemand.JSONSequence,
			},
		}
		for _, c := range cases {
			var p ondemand.Parser
			s := p.IterateManyWithFormatAndBatchSize([]byte(c.input), c.format, len(c.input))
			count := 0
			total := int64(0)
			for {
				doc, err := s.Next()
				if errors.Is(err, io.EOF) {
					break
				}
				if err != nil {
					t.Fatalf("doc %d: %v", count, err)
				}
				v, err := doc.FindField("a")
				if err != nil {
					t.Fatalf("doc %d a: %v", count, err)
				}
				n, err := v.Int64()
				if err != nil {
					t.Fatalf("doc %d a value: %v", count, err)
				}
				total += n
				count++
			}
			if count != 3 || total != 9 {
				t.Errorf("count, total = %d, %d; want 3, 9", count, total)
			}
		}
	})

	t.Run("delimited_full_read", func(t *testing.T) {
		input := "{\"a\":1,\"b\":2}\n{\"a\":3,\"b\":4}\n{\"a\":5,\"b\":6}"
		var p ondemand.Parser
		s := p.IterateManyWithFormatAndBatchSize(
			[]byte(input),
			ondemand.NewlineDelimited,
			len(input),
		)
		count := 0
		total := int64(0)
		for {
			doc, err := s.Next()
			if errors.Is(err, io.EOF) {
				break
			}
			if err != nil {
				t.Fatalf("doc %d: %v", count, err)
			}
			obj, err := doc.Root().Object()
			if err != nil {
				t.Fatalf("doc %d object: %v", count, err)
			}
			for {
				field, ok, err := obj.Next()
				if err != nil {
					t.Fatalf("doc %d field: %v", count, err)
				}
				if !ok {
					break
				}
				n, err := field.Val.Int64()
				if err != nil {
					t.Fatalf("doc %d field value: %v", count, err)
				}
				total += n
			}
			count++
		}
		if count != 3 || total != 21 {
			t.Errorf("count, total = %d, %d; want 3, 21", count, total)
		}
	})

	t.Run("stdstring_with_format", func(t *testing.T) {
		input := "{\"a\":1}\n{\"a\":2}\n{\"a\":3}"
		var p ondemand.Parser
		s := p.IterateManyWithFormat([]byte(input), ondemand.NewlineDelimited)
		count := 0
		total := int64(0)
		for {
			doc, err := s.Next()
			if errors.Is(err, io.EOF) {
				break
			}
			if err != nil {
				t.Fatalf("doc %d: %v", count, err)
			}
			v, err := doc.FindField("a")
			if err != nil {
				t.Fatalf("doc %d a: %v", count, err)
			}
			n, err := v.Int64()
			if err != nil {
				t.Fatalf("doc %d a value: %v", count, err)
			}
			total += n
			count++
		}
		if count != 3 || total != 6 {
			t.Errorf("count, total = %d, %d; want 3, 6", count, total)
		}
	})

	t.Run("newline_delimited_edge_cases", func(t *testing.T) {
		input := "{\"a\":1}\r\n{\"a\":2}\n\n{\"a\":3}\n"
		var p ondemand.Parser
		s := p.IterateManyWithFormatAndBatchSize(
			[]byte(input),
			ondemand.NewlineDelimited,
			len(input),
		)
		count := 0
		total := int64(0)
		for {
			doc, err := s.Next()
			if errors.Is(err, io.EOF) {
				break
			}
			if err != nil {
				t.Fatalf("doc %d: %v", count, err)
			}
			v, err := doc.FindField("a")
			if err != nil {
				t.Fatalf("doc %d a: %v", count, err)
			}
			n, err := v.Int64()
			if err != nil {
				t.Fatalf("doc %d a value: %v", count, err)
			}
			total += n
			count++
		}
		if count != 3 || total != 6 {
			t.Errorf("count, total = %d, %d; want 3, 6", count, total)
		}
	})

	t.Run("newline_delimited_scalars", func(t *testing.T) {
		input := "1\n2\n3\n4"
		var p ondemand.Parser
		s := p.IterateManyWithFormatAndBatchSize(
			[]byte(input),
			ondemand.NewlineDelimited,
			len(input),
		)
		count := 0
		total := int64(0)
		for {
			doc, err := s.Next()
			if errors.Is(err, io.EOF) {
				break
			}
			if err != nil {
				t.Fatalf("doc %d: %v", count, err)
			}
			n, err := doc.Int64()
			if err != nil {
				t.Fatalf("doc %d: %v", count, err)
			}
			total += n
			count++
		}
		if count != 4 || total != 10 {
			t.Errorf("count, total = %d, %d; want 4, 10", count, total)
		}
	})

	t.Run("newline_delimited_agrees_with_default", func(t *testing.T) {
		input := "{\"x\":[1,2,3],\"y\":{\"z\":\"s\"}}\n{\"x\":[],\"y\":{\"z\":\"t\"}}\n{\"x\":[4],\"y\":{\"z\":\"u\"}}"
		formats := []ondemand.StreamFormat{ondemand.WhitespaceDelimited, ondemand.NewlineDelimited}
		for _, batch := range []int{64, 128, len(input)} {
			got := [2][]string{}
			for which := range 2 {
				var p ondemand.Parser
				s := p.IterateManyWithFormatAndBatchSize([]byte(input), formats[which], batch)
				for {
					doc, err := s.Next()
					if errors.Is(err, io.EOF) {
						break
					}
					if err != nil {
						t.Fatalf("format %d doc: %v", which, err)
					}
					v, err := doc.AtPointer("/y/z")
					if err != nil {
						t.Fatalf("format %d y.z: %v", which, err)
					}
					str, err := v.String()
					if err != nil {
						t.Fatalf("format %d y.z value: %v", which, err)
					}
					got[which] = append(got[which], str)
				}
			}
			if !slices.Equal(got[0], got[1]) {
				t.Errorf("batch %d: whitespace %q != newline %q", batch, got[0], got[1])
			}
		}
	})
}

func TestOnDemandStreamReuseParity(t *testing.T) {
	input := "{\"a\":1}\n{\"a\":2}\n{\"a\":3}\n"

	t.Run("shrinking_batch_size_reuses_buffers", func(t *testing.T) {
		var p ondemand.Parser
		s := p.IterateManyWithBatchSize([]byte(input), 4096)
		if _, err := odsDrain(s); err != nil {
			t.Fatal(err)
		}
		if got := p.Capacity(); got != 4096 {
			t.Errorf("capacity = %d, want 4096", got)
		}
		for _, batch := range []int{2048, 1024, 999, 64} {
			s = p.IterateManyWithBatchSize([]byte(input), batch)
			if _, err := odsDrain(s); err != nil {
				t.Fatal(err)
			}
			if got := p.Capacity(); got != 4096 {
				t.Errorf("batch %d: capacity = %d, want 4096", batch, got)
			}
		}
		s = p.IterateManyWithBatchSize([]byte(input), 8192)
		if _, err := odsDrain(s); err != nil {
			t.Fatal(err)
		}
		if got := p.Capacity(); got != 8192 {
			t.Errorf("capacity = %d, want 8192", got)
		}
	})

	t.Run("stress_data_race", func(t *testing.T) {
		doc := "[1,23] "
		var p ondemand.Parser
		s := p.IterateManyWithBatchSize([]byte(strings.Repeat(doc, 15)), 32)
		if _, err := odsDrain(s); err != nil {
			t.Errorf("stream error: %v", err)
		}
	})

	t.Run("stress_data_race_with_error", func(t *testing.T) {
		input := "[1,23] [1,23] [1,23] [1,23 [1,23] [1,23] [1,23] [1,23] [1,23] [1,23] [1,23] [1,23] [1,23] [1,23] [1,23] "
		var p ondemand.Parser
		s := p.IterateManyWithBatchSize([]byte(input), 32)
		count := 0
		for {
			_, err := s.Next()
			if errors.Is(err, io.EOF) {
				break
			}
			if count <= 3 {
				if err != nil {
					t.Errorf("document %d error: %v, want success", count, err)
				}
			} else {
				if sj.CodeOf(err) != sj.CodeIncompleteArrayOrObject {
					t.Errorf("document %d error = %v, want INCOMPLETE_ARRAY_OR_OBJECT", count, err)
				}
				break
			}
			count++
		}
	})

	t.Run("iterate_many_threaded_parser_settings", func(t *testing.T) {
		var b strings.Builder
		for range 4 {
			b.WriteString(strings.Repeat("[", 1500))
			b.WriteString(strings.Repeat("]", 1500))
			b.WriteString("\n")
		}
		var p ondemand.Parser
		p.SetMaxCapacity(1 << 20)
		p.Allocate(4096, 2048)
		s := p.IterateManyWithBatchSize([]byte(b.String()), 4096)
		count := 0
		for {
			doc, err := s.Next()
			if errors.Is(err, io.EOF) {
				break
			}
			if err != nil {
				t.Fatalf("doc %d: %v", count, err)
			}
			arr, err := doc.Root().Array()
			if err != nil {
				t.Fatalf("doc %d array: %v", count, err)
			}
			for depth := 1; depth < 1500; depth++ {
				el, err := arr.At(0)
				if err != nil {
					t.Fatalf("doc %d depth %d: %v", count, depth, err)
				}
				arr, err = el.Array()
				if err != nil {
					t.Fatalf("doc %d depth %d array: %v", count, depth, err)
				}
			}
			count++
		}
		if count != 4 {
			t.Errorf("documents = %d, want 4", count)
		}
		if got := p.MaxDepth; got != 2048 {
			t.Errorf("max_depth = %d, want 2048", got)
		}
		if got := p.MaxCapacity(); got != 1<<20 {
			t.Errorf("max_capacity = %d, want %d", got, 1<<20)
		}

		var shallow ondemand.Parser
		shallow.Allocate(4096, 8)
		s = shallow.IterateManyWithBatchSize([]byte(`[1] [2]`), 4096)
		if _, err := odsDrain(s); err != nil {
			t.Fatal(err)
		}
		if got := shallow.MaxDepth; got != 8 {
			t.Errorf("shallow max_depth = %d, want 8", got)
		}
	})
}
