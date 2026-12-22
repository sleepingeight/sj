package stream

import (
	"github.com/sleepingeight/sj/internal/sjerr"
	"github.com/sleepingeight/sj/internal/stage1"
)

func removeUTF8BOM(b []byte, n int) ([]byte, int) {
	if n >= 3 && b[0] == 0xef && b[1] == 0xbb && b[2] == 0xbf {
		return b[3:], n - 3
	}
	return b, n
}

// Format selects how consecutive JSON documents are separated.
type Format uint8

// Stream formats accepted by Parser.IterateManyWithFormat.
const (
	// WhitespaceDelimited separates documents with JSON whitespace.
	WhitespaceDelimited Format = iota
	// JSONSequence separates documents with the RFC 7464 record separator.
	JSONSequence
	// CommaDelimited separates documents with top-level commas.
	CommaDelimited
	// CommaDelimitedArray wraps comma-separated documents in outer brackets.
	CommaDelimitedArray
	// NewlineDelimited separates documents with top-level newlines.
	NewlineDelimited
)

// Metadata borrows input and its current part. Every splitter uses
// two-index subslices, so their capacity difference gives the absolute
// offset without a search, pointer arithmetic, or per-document storage.
type Metadata struct {
	input    []byte
	part     []byte
	failed   bool
	finished bool
	// Lazy streams record the current document by offset so each Next avoids
	// a write-barriered slice store. offsets are relative to input.
	lazy      bool
	partStart int
	partEnd   int
}

// NewMetadata creates stream metadata for input and format.
func NewMetadata(input []byte, format Format) Metadata {
	input, _ = removeUTF8BOM(input, len(input))
	if format == CommaDelimitedArray {
		body := TrimJSONSpace(input)
		if len(body) >= 2 && body[0] == '[' && body[len(body)-1] == ']' {
			input = body[1 : len(body)-1]
		}
	}
	return Metadata{input: input}
}

// NewLazyMetadata creates lazy stream metadata for input and format.
func NewLazyMetadata(input []byte, format Format) Metadata {
	m := NewMetadata(input, format)
	m.lazy = true
	return m
}

// SetLazyPartSlice records a lazy part from a byte-slice offset.
func (m *Metadata) SetLazyPartSlice(raw []byte, failed bool) {
	start := cap(m.input) - cap(raw)
	m.partStart = start
	m.partEnd = start + len(raw)
	m.failed = failed
}

// SetLazyPart records a lazy part by absolute offsets.
func (m *Metadata) SetLazyPart(start, end int, failed bool) {
	m.partStart = start
	m.partEnd = end
	m.failed = failed
}

// CurrentPart returns the current document part.
func (m *Metadata) CurrentPart() []byte {
	part := m.part
	// The whitespace splitter retains a leading BOM in the first part,
	// while metadata offsets start after the BOM.
	if skipped := cap(part) - cap(m.input); skipped > 0 && skipped <= len(part) {
		part = part[skipped:]
		for len(part) > 0 && isJSONWhitespace(part[0]) {
			part = part[1:]
		}
	}
	return part
}

// CurrentIndex returns the current document offset or EOF offset.
func (m *Metadata) CurrentIndex() int {
	if m.lazy {
		if m.partEnd == 0 {
			return 0
		}
		if m.finished {
			return len(m.input)
		}
		return m.partStart
	}
	if m.part == nil {
		return 0
	}
	if m.finished {
		return len(m.input)
	}
	return cap(m.input) - cap(m.CurrentPart())
}

// Source returns the original bytes of the last document or remaining input.
func (m *Metadata) Source() []byte {
	if m.lazy {
		if m.finished {
			if m.partEnd == 0 {
				return m.input
			}
			return m.input[len(m.input):]
		}
		if m.failed {
			return m.input[m.partStart:]
		}
		if m.partEnd == 0 {
			return nil
		}
		return m.input[m.partStart:m.partEnd]
	}
	if m.finished {
		if m.part == nil {
			return m.input
		}
		return m.input[len(m.input):]
	}
	if m.failed {
		return m.input[m.CurrentIndex():]
	}
	return m.CurrentPart()
}

// Finish marks clean stream completion.
func (m *Metadata) Finish() {
	if !m.failed {
		m.finished = true
	}
}

// DefaultBatchSize is the default stream batch window in bytes.
const DefaultBatchSize = 1000000

// MinimalBatchSize is the smallest stream batch window accepted. Batch-size
// stream methods clamp smaller values up to it.
const MinimalBatchSize = 32

// ClampBatchSize clamps a batch window up to MinimalBatchSize.
func ClampBatchSize(batchSize int) int {
	return max(batchSize, MinimalBatchSize)
}

// SplitStreamInto splits explicit-separator formats reusing documents.
func SplitStreamInto(input []byte, format Format, documents [][]byte) [][]byte {
	var body []byte
	var delimiter byte
	switch format {
	case JSONSequence:
		body, delimiter = input, 0x1e
	case CommaDelimited:
		body, delimiter = input, ','
	case CommaDelimitedArray:
		body = TrimJSONSpace(input)
		if len(body) < 2 || body[0] != '[' || body[len(body)-1] != ']' {
			// Keep malformed framing as one document so Next reports the
			// parser error lazily, as it does for other malformed records.
			return append(documents[:0], input)
		}
		body = body[1 : len(body)-1]
		delimiter = ','
	case NewlineDelimited:
		body, delimiter = input, '\n'
	default:
		return nil
	}

	documents = documents[:0]
	start, depth := 0, 0
	inString, escaped := false, false
	appendDocument := func(end int) {
		part := TrimJSONSpace(body[start:end])
		if len(part) != 0 {
			documents = append(documents, part)
		}
		start = end + 1
	}
	for i, c := range body {
		if format == JSONSequence && c == delimiter {
			appendDocument(i)
			continue
		}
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
		if c == delimiter && depth == 0 {
			appendDocument(i)
			continue
		}
		switch c {
		case '"':
			inString = true
		case '{', '[':
			depth++
		case '}', ']':
			depth--
		}
	}
	if start < len(body) {
		part := TrimJSONSpace(body[start:])
		if len(part) != 0 {
			documents = append(documents, part)
		}
	}
	return documents
}

func isJSONWhitespace(c byte) bool {
	return c == ' ' || c == '\t' || c == '\n' || c == '\r'
}

// TrimJSONSpace trims only JSON whitespace bytes from both ends.
func TrimJSONSpace(input []byte) []byte {
	for len(input) > 0 && isJSONWhitespace(input[0]) {
		input = input[1:]
	}
	for len(input) > 0 && isJSONWhitespace(input[len(input)-1]) {
		input = input[:len(input)-1]
	}
	return input
}

// Parts is the result of splitting one stream input into documents.
// Starts holds the absolute byte offset of each document in the input (nil
// for explicit-separator formats). TruncatedBytes is nonzero only for
// WhitespaceDelimited when a trailing incomplete document is dropped: it
// counts bytes from the first dropped structural to the end of the input.
type Parts struct {
	Documents [][]byte
	// Sources holds the C++ source() span for each document when it differs
	// from the parse span (for example a trailing NUL is trimmed there).
	Sources        [][]byte
	Starts         []int
	TruncatedBytes int
	Indexes        []uint32
	// Err is a stream error reported after ErrDoc documents.
	Err    error
	ErrDoc int
	// ErrOffset is the input offset of the failing batch.
	ErrOffset int
	// FramingFailed reports invalid comma-delimited-array brackets.
	FramingFailed bool
}

// DocRange locates one document's paired structural indexes in a
// Shared paired slice. base is the paired-coordinate offset of the
// document's parser input, so index values rebase as value-base.
type DocRange struct {
	Start uint32
	End   uint32
	Base  uint32
}

// Shared holds paired structural indexes retained by a stream. The
// slices are recycled through the parser after the stream reaches EOF.
type Shared struct {
	Sources [][]byte
	Paired  []uint32
	Ranges  []DocRange
	// Lazy chunked streams reuse these bounded chunk buffers.
	ChunkIdx       []uint32
	ChunkBraces    []uint64
	ChunkDocs      []LazyDoc
	Documents      [][]byte
	FallbackDocs   [][]byte
	FallbackStarts []int
	FallbackIdx    []uint32
}

// SplitIndexedContainerStreamForParser is the parser stream path. It keeps
// the paired indexes and document ranges but skips building the full
// opening-only index slice that SplitIndexedContainerStream observes. Only
// the last document's opening-only indexes are needed for the boundary check.
func SplitIndexedContainerStreamForParser(
	input []byte,
	scanScratch []uint32,
	startScratch []int,
	rangeScratch []DocRange,
	docScratch [][]byte,
) (Parts, []uint32, []DocRange, bool) {
	parts, paired, ranges, ok := SplitIndexedContainerStreamIntoMode(
		input,
		nil,
		scanScratch,
		startScratch,
		rangeScratch,
		docScratch,
		true,
		false,
	)
	if ok {
		parts.Indexes = nil
	}
	return parts, paired, ranges, ok
}

// SplitIndexedContainerStreamIntoMode splits indexed container streams with configurable recording.
func SplitIndexedContainerStreamIntoMode(
	input []byte,
	openScratch, scanScratch []uint32,
	startScratch []int,
	rangeScratch []DocRange,
	docScratch [][]byte,
	recordRanges, buildIndexes bool,
) (Parts, []uint32, []DocRange, bool) {
	_, n := removeUTF8BOM(input, len(input))
	offset := len(input) - n
	first := offset
	for first < len(input) && isJSONWhitespace(input[first]) {
		first++
	}
	if first == len(input) || (input[first] != '{' && input[first] != '[') {
		return Parts{}, scanScratch, rangeScratch, false
	}
	// Seed an empty scan buffer from the input size so the large geometric
	// append growth (which retains about 4-5x the final size) happens once.
	if cap(scanScratch) == 0 && n > 0 {
		scanScratch = make([]uint32, 0, n/3+2)
	}
	indexes, err := stage1.ScanIndexes(input[offset:], n, scanScratch)
	if err != nil {
		return Parts{}, indexes, rangeScratch, false
	}
	// scanIndexes includes a two-entry sentinel.
	if len(indexes) < 2 {
		return Parts{}, indexes, rangeScratch, false
	}
	var ranges []DocRange
	if recordRanges {
		ranges = rangeScratch[:0]
	}
	real := indexes[:len(indexes)-2]
	// Repeated streams usually have a similar document count. Use the
	// previous count as a bounded hint instead of counting all tokens twice.
	documentHint := len(startScratch)
	if documentHint == 0 {
		documentHint = 8
	} else if documentHint > 256 {
		documentHint = 256
	}
	var documents [][]byte
	if !recordRanges {
		documents = make([][]byte, 0, documentHint)
	}
	starts := startScratch[:0]
	depth, docStart, docEntryStart, inString := 0, -1, -1, false
	openCount := 0
	var stack [256]byte
	for entry, relative := range real {
		pos := int(relative) + offset
		c := input[pos]
		if c == '"' {
			if depth == 0 {
				return Parts{}, indexes, ranges, false
			}
			if !inString && pos > offset {
				prev := input[pos-1]
				if !isJSONWhitespace(prev) && prev != '{' && prev != '[' && prev != '}' &&
					prev != ']' &&
					prev != ',' &&
					prev != ':' &&
					prev != '"' {
					return Parts{}, indexes, ranges, false
				}
			}
			if !inString {
				openCount++
			}
			inString = !inString
			continue
		}
		if inString {
			continue
		}
		openCount++
		switch c {
		case '{', '[':
			if depth == 0 {
				if docStart >= 0 ||
					(len(starts) > 0 && pos > 0 &&
						!isJSONWhitespace(input[pos-1]) &&
						input[pos-1] != '}' && input[pos-1] != ']') {
					return Parts{}, indexes, ranges, false
				}
				docStart = pos
				docEntryStart = entry
				if len(starts) == 0 && offset != 0 {
					docStart = 0
				}
			}
			if depth >= len(stack) {
				return Parts{}, indexes, ranges, false
			}
			stack[depth] = c
			depth++
		case '}', ']':
			if depth == 0 || (c == '}' && stack[depth-1] != '{') ||
				(c == ']' && stack[depth-1] != '[') {
				return Parts{}, indexes, ranges, false
			}
			depth--
			if depth == 0 {
				if !recordRanges {
					documents = append(documents, input[docStart:pos+1])
				}
				starts = appendStreamStart(starts, docStart)
				if recordRanges {
					var base uint32
					if len(starts) == 1 && offset != 0 {
						base = 0
					} else {
						base = real[docEntryStart]
					}
					ranges = appendStreamRange(
						ranges,
						DocRange{
							Start: uint32(docEntryStart),
							End:   uint32(entry + 1),
							Base:  base,
						},
					)
				}
				docStart = -1
				docEntryStart = -1
			}
		default:
			if depth == 0 {
				return Parts{}, indexes, ranges, false
			}
		}
	}
	if depth != 0 || inString || docStart >= 0 {
		return Parts{}, indexes, ranges, false
	}
	if len(starts) == 0 {
		return Parts{}, indexes, ranges, false
	}
	if recordRanges {
		if cap(docScratch) >= len(starts) {
			documents = docScratch[:len(starts)]
		} else {
			documents = make([][]byte, len(starts))
		}
		for k, r := range ranges {
			endByte := int(real[r.End-1]) + offset + 1
			documents[k] = input[starts[k]:endByte]
		}
	}
	if !buildIndexes {
		// A complete last container leaves FindNextWhitespaceIndex returning
		// its full length. Checking only that document's opening-only indexes
		// matches checking the whole stream's slice without allocating it.
		var tailBuf [64]uint32
		lastRange := ranges[len(ranges)-1]
		lastReal := real[lastRange.Start:lastRange.End]
		tail := tailBuf[:0]
		if len(lastReal) > len(tailBuf) {
			tail = make([]uint32, 0, len(lastReal))
		}
		inString = false
		for _, relative := range lastReal {
			pos := int(relative) + offset
			if input[pos] == '"' {
				if inString {
					inString = false
					continue
				}
				inString = true
			}
			tail = append(tail, uint32(pos))
		}
		if FindNextWhitespaceIndex(input, tail) != len(tail) {
			clear(docScratch[:cap(docScratch)])
			return Parts{}, indexes, ranges, false
		}
		return Parts{Documents: documents, Starts: starts}, indexes, ranges, true
	}
	// Preserve opening-only structural indexes for downstream callers.
	out := openScratch[:0]
	if cap(out) < openCount {
		out = make([]uint32, 0, openCount)
	}
	inString = false
	for _, relative := range real {
		pos := int(relative) + offset
		if input[pos] == '"' {
			if inString {
				inString = false
				continue
			}
			inString = true
		}
		out = append(out, uint32(pos))
	}
	if FindNextWhitespaceIndex(input, out) != len(out) {
		return Parts{}, indexes, ranges, false
	}
	return Parts{Documents: documents, Starts: starts, Indexes: out}, indexes, ranges, true
}

func appendStreamStart(dst []int, v int) []int {
	if len(dst) == cap(dst) {
		next := make([]int, len(dst), max(cap(dst)*2, 16))
		copy(next, dst)
		dst = next
	}
	return append(dst, v)
}

func appendStreamRange(dst []DocRange, v DocRange) []DocRange {
	if len(dst) == cap(dst) {
		next := make([]DocRange, len(dst), max(cap(dst)*2, 8))
		copy(next, dst)
		dst = next
	}
	return append(dst, v)
}

// SplitWhitespaceDocumentsInto splits whitespace-delimited documents reusing scratch.
func SplitWhitespaceDocumentsInto(
	input []byte,
	docScratch [][]byte,
	startScratch []int,
	stripBOM bool,
) ([][]byte, []int) {
	documents := docScratch[:0]
	starts := startScratch[:0]
	if len(input) > 0 {
		startHint := min(len(input)/4+1, 64)
		if cap(starts) < startHint {
			starts = make([]int, 0, startHint)
		}
		docHint := min(cap(starts), 256)
		if limit := len(input)/2 + 1; docHint > limit {
			docHint = limit
		}
		if cap(documents) < docHint {
			documents = make([][]byte, 0, docHint)
		}
	}
	hasBOM := false
	if stripBOM {
		_, n := removeUTF8BOM(input, len(input))
		hasBOM = n != len(input)
	}
	for i := 0; i < len(input); {
		for i < len(input) &&
			(input[i] == ' ' || input[i] == '\t' ||
				input[i] == '\n' || input[i] == '\r') {
			i++
		}
		if i == len(input) {
			break
		}
		start := i
		if start == 0 && hasBOM {
			// Keep the BOM bytes in the first document slice so the
			// parsers strip them exactly as for single documents, but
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
			// A scalar token ends at whitespace or at a following
			// container opener, which stage 1 indexes as a new
			// document even without intervening whitespace.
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

// WhitespaceStructuralIndexesMode scans structural indexes for whitespace streams.
func WhitespaceStructuralIndexesMode(
	input []byte,
	scratch []uint32,
	stripBOM bool,
) ([]uint32, int) {
	offset := 0
	n := len(input)
	if stripBOM {
		_, n = removeUTF8BOM(input, len(input))
		offset = len(input) - n
	}
	indexes, err := stage1.ScanIndexes(input[offset:], n, scratch)
	if err != nil && sjerr.CodeOf(err) != sjerr.CodeUnclosedString {
		return WhitespaceStructuralIndexesScalarMode(input, indexes, offset)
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
				if !isJSONWhitespace(prev) && prev != '{' && prev != '[' && prev != '}' &&
					prev != ']' &&
					prev != ',' &&
					prev != ':' &&
					prev != '"' {
					return WhitespaceStructuralIndexesScalarMode(input, indexes, offset)
				}
			}
			inString = true
			unclosedQuote = pos
		}
		out = append(out, uint32(pos))
	}
	return out, unclosedQuote
}

// WhitespaceStructuralIndexesScalarMode returns scalar-safe structural indexes.
func WhitespaceStructuralIndexesScalarMode(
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
				// Stage 1 indexes only a string's opening quote.
				// find_next_document_index relies on that and omits
				// the closing quote.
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

// FindNextWhitespaceIndex scans structural indexes backward counting brackets
// and returns how many leading indexes belong to complete documents. Bracket
// balance is the only criterion, so partial scalars at EOF, such as a truncated
// atom or number without brackets, count as complete and are kept.
func FindNextWhitespaceIndex(input []byte, indexes []uint32) int {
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

// TruncateWhitespaceTail drops an unclosed string's opening quote, keeps
// only documents ending at or before the first dropped structural, and
// reports the dropped byte count. A stream with no structural indexes at all
// (empty, whitespace-only, or BOM-only) yields no documents and zero
// truncated bytes.
func TruncateWhitespaceTail(
	input []byte,
	documents [][]byte,
	starts []int,
	scratch []uint32,
) ([][]byte, []int, int, []uint32) {
	return TruncateWhitespaceTailMode(input, documents, starts, scratch, true)
}

// TruncateWhitespaceTailMode truncates incomplete whitespace stream tails.
func TruncateWhitespaceTailMode(
	input []byte,
	documents [][]byte,
	starts []int,
	scratch []uint32,
	stripBOM bool,
) ([][]byte, []int, int, []uint32) {
	indexes, unclosedQuote := WhitespaceStructuralIndexesMode(input, scratch, stripBOM)
	if unclosedQuote >= 0 {
		indexes = indexes[:len(indexes)-1]
	}
	if len(indexes) == 0 {
		if unclosedQuote < 0 {
			return nil, nil, 0, indexes
		}
		return nil, nil, len(input) - unclosedQuote, indexes
	}
	kept := FindNextWhitespaceIndex(input, indexes)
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

// SetPart records the current raw document part and whether it failed.
func (m *Metadata) SetPart(raw []byte, failed bool) {
	m.part = raw
	m.failed = failed
}

// MarkFailed marks the stream metadata as failed.
func (m *Metadata) MarkFailed() { m.failed = true }

// SetFailedAt records a stream error at an input offset: Source then returns
// the remaining input from that offset.
func (m *Metadata) SetFailedAt(offset int) {
	if offset < 0 {
		offset = 0
	}
	if offset > len(m.input) {
		offset = len(m.input)
	}
	m.part = m.input[offset:]
	m.failed = true
}

// InputLen returns the content length of the stream input.
func (m Metadata) InputLen() int { return len(m.input) }

// SplitStream returns raw document slices for explicit-separator formats.
func SplitStream(input []byte, format Format) [][]byte {
	return SplitStreamInto(input, format, nil)
}

// SplitStreamParts splits input using format and fresh scratch buffers.
func SplitStreamParts(input []byte, format Format) Parts {
	return SplitStreamPartsReuse(input, format, nil, nil)
}

// SplitStreamPartsReuse splits input using format and reusable scratch.
func SplitStreamPartsReuse(
	input []byte,
	format Format,
	scratch []uint32,
	startScratch []int,
) Parts {
	if format == WhitespaceDelimited || format > NewlineDelimited {
		if parts, ok := SplitIndexedContainerStream(input, scratch, startScratch); ok {
			return parts
		}
		documents, starts := SplitWhitespaceDocuments(input, startScratch)
		documents, starts, truncated, indexes := TruncateWhitespaceTail(
			input, documents, starts, scratch,
		)
		return Parts{
			Documents:      documents,
			Starts:         starts,
			TruncatedBytes: truncated,
			Indexes:        indexes,
		}
	}
	input, _ = removeUTF8BOM(input, len(input))
	return Parts{Documents: SplitStream(input, format)}
}

// SplitIndexedContainerStream splits complete top-level container documents
// using paired structural indexes.
func SplitIndexedContainerStream(
	input []byte,
	scratch []uint32,
	startScratch []int,
) (Parts, bool) {
	parts, _, _, ok := SplitIndexedContainerStreamInto(
		input, scratch, scratch, startScratch, nil, false,
	)
	return parts, ok
}

// SplitIndexedContainerStreamInto splits with separate scan/open scratch.
func SplitIndexedContainerStreamInto(
	input []byte,
	openScratch, scanScratch []uint32,
	startScratch []int,
	rangeScratch []DocRange,
	recordRanges bool,
) (Parts, []uint32, []DocRange, bool) {
	return SplitIndexedContainerStreamIntoMode(
		input, openScratch, scanScratch, startScratch,
		rangeScratch, nil, recordRanges, true,
	)
}

// SplitWhitespaceDocuments splits whitespace-delimited documents.
func SplitWhitespaceDocuments(input []byte, startScratch []int) ([][]byte, []int) {
	return SplitWhitespaceDocumentsMode(input, startScratch, true)
}

// SplitWhitespaceDocumentsMode splits whitespace-delimited documents with
// optional BOM stripping.
func SplitWhitespaceDocumentsMode(
	input []byte,
	startScratch []int,
	stripBOM bool,
) ([][]byte, []int) {
	return SplitWhitespaceDocumentsInto(input, nil, startScratch, stripBOM)
}

// WhitespaceStructuralIndexes returns structural offsets for a whitespace
// stream, skipping a leading BOM, and the unclosed quote offset or -1.
func WhitespaceStructuralIndexes(input []byte, scratch []uint32) ([]uint32, int) {
	return WhitespaceStructuralIndexesMode(input, scratch, true)
}

// WhitespaceStructuralIndexesScalar returns scalar-safe structural offsets.
func WhitespaceStructuralIndexesScalar(input []byte, scratch []uint32) ([]uint32, int) {
	_, n := removeUTF8BOM(input, len(input))
	return WhitespaceStructuralIndexesScalarMode(input, scratch, len(input)-n)
}

// IndexedFastPath reports whether the whole-input indexed container split is
// exact for this stream configuration. It is used only when stage 1 sees the
// whole input in one batch and every document is a complete container, so the
// batch algorithm cannot truncate or error differently.
func IndexedFastPath(format Format, batchSize, inputLen int) bool {
	if format != WhitespaceDelimited && format != NewlineDelimited {
		return false
	}
	return batchSize <= 0 || batchSize >= inputLen
}
