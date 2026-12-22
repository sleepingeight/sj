package ondemand

import (
	"io"

	"github.com/sleepingeight/sj"
	"github.com/sleepingeight/sj/internal/sjerr"
	"github.com/sleepingeight/sj/internal/stage1"
)

// DocumentStream reads consecutive whitespace-delimited JSON documents from
// one input slice. The zero value is an empty stream. Each call to Next reuses
// the stream's document storage, so a returned Document and its values must be
// consumed before the next call to Next.
type DocumentStream struct {
	parser         *Parser
	parts          [][]byte
	sourceCap      int
	next           int
	truncatedBytes int
	failed         bool
	indexes        []uint32
	padded         []byte
	doc            documentState
}

// TruncatedBytes returns the number of trailing incomplete bytes omitted from
// a whitespace-delimited stream. Read it after Next returns io.EOF.
func (s *DocumentStream) TruncatedBytes() int { return s.truncatedBytes }

// IterateMany returns a stream over consecutive whitespace-delimited JSON
// documents in b. The stream copies b into parser-independent padded storage,
// so b may be reused after the call. Each call to Next reuses one document.
func (p *Parser) IterateMany(b []byte) *DocumentStream {
	documents, starts := splitWhitespaceDocuments(b, p.streamStarts[:0])
	documents, starts, truncated, indexes := truncateWhitespaceTail(
		b, documents, starts, p.streamIndexes[:0],
	)
	storeIndexSlice(&p.streamIndexes, indexes)
	p.streamStarts = starts
	padded, _ := padInputContent(nil, b)
	return &DocumentStream{
		parser:         p,
		parts:          documents,
		sourceCap:      cap(b),
		truncatedBytes: truncated,
		padded:         padded,
	}
}

// Next parses the next document. It returns io.EOF when the stream is done.
// After a document error, later calls return io.EOF.
func (s *DocumentStream) Next() (*Document, error) {
	if s.failed || s.next >= len(s.parts) {
		return nil, io.EOF
	}
	raw := s.parts[s.next]
	s.next++
	start := s.sourceCap - cap(raw)
	rawLen := len(raw)
	b := s.padded[start : start+rawLen+sj.Padding]
	b, n := removeUTF8BOM(b, rawLen)
	if err := s.parser.prepareCapacity(n); err != nil {
		s.failed = true
		return nil, err
	}
	idx, err := s.parser.scanPaddedInto(b, n, &s.doc.doc, &s.doc.it, s.indexes, false)
	storeIndexSlice(&s.indexes, idx)
	if err != nil {
		s.failed = true
		return nil, err
	}
	return &s.doc.doc, nil
}

func isJSONWhitespace(c byte) bool {
	return c == ' ' || c == '\t' || c == '\n' || c == '\r'
}

// splitWhitespaceDocuments returns whitespace-delimited document slices and
// their byte offsets for the stream splitter fallback path.
func splitWhitespaceDocuments(input []byte, startScratch []int) ([][]byte, []int) {
	if len(input) == 0 {
		return nil, nil
	}
	startHint := min(len(input)/4+1, 64)
	if cap(startScratch) < startHint {
		startScratch = make([]int, 0, startHint)
	}
	docHint := min(cap(startScratch), 256)
	if limit := len(input)/2 + 1; docHint > limit {
		docHint = limit
	}
	documents := make([][]byte, 0, docHint)
	starts := startScratch[:0]
	_, n := removeUTF8BOM(input, len(input))
	hasBOM := n != len(input)
	for i := 0; i < len(input); {
		for i < len(input) && isJSONWhitespace(input[i]) {
			i++
		}
		if i == len(input) {
			break
		}
		start := i
		if start == 0 && hasBOM {
			// Keep the BOM in the first slice so parsing strips it, but
			// dispatch on the first real token byte.
			i += 3
			for i < len(input) && isJSONWhitespace(input[i]) {
				i++
			}
			if i == len(input) {
				documents = append(documents, input[start:i])
				starts = append(starts, start)
				return documents, starts
			}
		}
		switch input[i] {
		case '{', '[':
			depth := 0
			inString, escaped := false, false
			for ; i < len(input); i++ {
				c := input[i]
				if inString {
					switch {
					case escaped:
						escaped = false
					case c == '\\':
						escaped = true
					case c == '"':
						inString = false
					}
					continue
				}
				switch c {
				case '"':
					inString = true
				case '{', '[':
					depth++
				case '}', ']':
					depth--
					if depth == 0 {
						i++
						documents = append(documents, input[start:i])
						starts = append(starts, start)
						goto nextDocument
					}
				}
			}
			documents = append(documents, input[start:])
			starts = append(starts, start)
			return documents, starts
		case '"':
			i++
			escaped := false
			for ; i < len(input); i++ {
				c := input[i]
				switch {
				case escaped:
					escaped = false
				case c == '\\':
					escaped = true
				case c == '"':
					i++
					goto stringDone
				}
			}
		stringDone:
			documents = append(documents, input[start:i])
			starts = append(starts, start)
		default:
			// A scalar token ends at whitespace or at a following container
			// opener, which stage 1 indexes as a new document even without
			// intervening whitespace.
			for i < len(input) && !isJSONWhitespace(input[i]) &&
				input[i] != '{' && input[i] != '[' {
				i++
			}
			documents = append(documents, input[start:i])
			starts = append(starts, start)
		}
	nextDocument:
	}
	return documents, starts
}

// whitespaceStructuralIndexes returns the absolute offsets stage 1 indexes for
// a whitespace-delimited stream, skipping a leading UTF-8 BOM. unclosedQuote is
// the offset of an unterminated string's opening quote, or -1 when every string
// closes.
func whitespaceStructuralIndexes(
	input []byte,
	scratch []uint32,
) ([]uint32, int) {
	_, n := removeUTF8BOM(input, len(input))
	offset := len(input) - n
	indexes, err := stage1.ScanIndexes(input[offset:], n, scratch)
	if err != nil && sjerr.CodeOf(err) != sjerr.CodeUnclosedString {
		return whitespaceStructuralIndexesScalarMode(input, indexes, offset)
	}
	if err == nil {
		indexes = indexes[:len(indexes)-2]
	}
	out := indexes[:0]
	inString, unclosedQuote := false, -1
	for _, relative := range indexes {
		pos := int(relative) + offset
		if input[pos] == '"' {
			if inString {
				inString = false
				unclosedQuote = -1
				continue
			}
			// Stage 1 keeps a quote adjacent to a scalar in that scalar.
			// The ordinary parser scanner treats it as a string start.
			if pos > offset {
				prev := input[pos-1]
				if !isJSONWhitespace(prev) && prev != '{' && prev != '[' &&
					prev != '}' && prev != ']' && prev != ',' &&
					prev != ':' && prev != '"' {
					return whitespaceStructuralIndexesScalarMode(input, indexes, offset)
				}
			}
			inString = true
			unclosedQuote = pos
		}
		out = append(out, uint32(pos))
	}
	return out, unclosedQuote
}

func whitespaceStructuralIndexesScalarMode(
	input []byte,
	scratch []uint32,
	offset int,
) (indexes []uint32, unclosedQuote int) {
	indexes = scratch[:0]
	unclosedQuote = -1
	inString, escaped, prevScalar := false, false, false
	quoteStart := -1
	for i := offset; i < len(input); i++ {
		c := input[i]
		if inString {
			if escaped {
				escaped = false
				continue
			}
			switch c {
			case '\\':
				escaped = true
			case '"':
				inString = false
				prevScalar = false
			}
			continue
		}
		switch {
		case c == '"':
			if !prevScalar {
				indexes = append(indexes, uint32(i))
				inString = true
				quoteStart = i
			}
		case isJSONWhitespace(c):
			prevScalar = false
		case c == '{' || c == '[' || c == '}' || c == ']' || c == ',' || c == ':':
			indexes = append(indexes, uint32(i))
			prevScalar = false
		default:
			if !prevScalar {
				indexes = append(indexes, uint32(i))
			}
			prevScalar = true
		}
	}
	if inString {
		unclosedQuote = quoteStart
	}
	return indexes, unclosedQuote
}

// findNextWhitespaceIndex scans structural indexes backward counting brackets
// and returns how many leading indexes belong to complete documents. Partial
// scalars at EOF contain no brackets and count as complete.
func findNextWhitespaceIndex(input []byte, indexes []uint32) int {
	if len(indexes) == 0 {
		return 0
	}
	arrCnt, objCnt := 0, 0
	for i := len(indexes) - 1; i > 0; i-- {
		switch input[indexes[i]] {
		case ':', ',':
			continue
		case '}':
			objCnt--
			continue
		case ']':
			arrCnt--
			continue
		case '{':
			objCnt++
		case '[':
			arrCnt++
		}
		switch input[indexes[i-1]] {
		case '{', '[', ':', ',':
			continue
		}
		if arrCnt == 0 && objCnt == 0 {
			return len(indexes)
		}
		return i
	}
	switch input[indexes[0]] {
	case '}':
		objCnt--
	case ']':
		arrCnt--
	case '{':
		objCnt++
	case '[':
		arrCnt++
	}
	if arrCnt == 0 && objCnt == 0 {
		return len(indexes)
	}
	return 0
}

// truncateWhitespaceTail drops a trailing incomplete container or unclosed
// string, keeps only documents ending at or before the first dropped
// structural, and reports the number of dropped bytes.
func truncateWhitespaceTail(
	input []byte,
	documents [][]byte,
	starts []int,
	scratch []uint32,
) ([][]byte, []int, int, []uint32) {
	indexes, unclosedQuote := whitespaceStructuralIndexes(input, scratch)
	if unclosedQuote >= 0 {
		indexes = indexes[:len(indexes)-1]
	}
	if len(indexes) == 0 {
		if unclosedQuote < 0 {
			return nil, nil, 0, indexes
		}
		return nil, nil, len(input) - unclosedQuote, indexes
	}
	kept := findNextWhitespaceIndex(input, indexes)
	truncStart, hasTruncation := 0, false
	switch {
	case kept < len(indexes):
		truncStart, hasTruncation = int(indexes[kept]), true
	case unclosedQuote >= 0:
		truncStart, hasTruncation = unclosedQuote, true
	}
	if !hasTruncation {
		return documents, starts, 0, indexes
	}
	keptDocuments := documents[:0]
	keptStarts := starts[:0]
	for k, doc := range documents {
		if starts[k]+len(doc) <= truncStart {
			keptDocuments = append(keptDocuments, doc)
			keptStarts = append(keptStarts, starts[k])
		}
	}
	return keptDocuments, keptStarts, len(input) - truncStart, indexes
}
