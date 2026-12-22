package stream

// Batch-accurate document stream splitting. The splitter below mirrors the
// C++ document_stream: it scans one batch window with stage 1, applies the
// same document-boundary filters (find_next_document_index and the
// comma/JSON-sequence variants), and resumes at the boundary stage 1 reports.
// A whole-input split differed from C++ on window edges, truncation
// accounting and invalid batches.

import (
	"github.com/sleepingeight/sj/internal/sjerr"
	"github.com/sleepingeight/sj/internal/stage1"
)

const documentTooLarge = ^uint32(0)

// findNextDocumentIndex is a port of C++ stage1::find_next_document_index.
// deferLast keeps the final document for the next batch.
func findNextDocumentIndex(input []byte, indexes []uint32, deferLast bool) uint32 {
	n := uint32(len(indexes))
	if n == 0 {
		return 0
	}
	var arrCnt, objCnt int
	for i := int(n) - 1; i > 0; i-- {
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
			if deferLast {
				return uint32(i)
			}
			return n
		}
		return uint32(i)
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
		if deferLast {
			return 0
		}
		return n
	}
	return 0
}

// endsWithPartialScalar is a port of C++ stage1::ends_with_partial_scalar.
func endsWithPartialScalar(input []byte, indexes []uint32) bool {
	last := input[indexes[len(indexes)-1]]
	end := input[len(input)-1]
	return last != '{' && last != '[' && last != '}' && last != ']' &&
		last != ':' && last != ',' && last != '"' &&
		end != ' ' && end != '\t' && end != '\n' && end != '\r'
}

// endsWithUnfinishedDocument is a port of C++
// stage1::ends_with_unfinished_document.
func endsWithUnfinishedDocument(input []byte, indexes []uint32) bool {
	last := input[indexes[len(indexes)-1]]
	return last == '{' || last == '[' || last == ',' || last == ':'
}

// dropJSONSequenceUnclosedString is a port of C++
// stage1::drop_json_sequence_unclosed_string. It leaves the string start in
// indexes[n] and returns the capped scan length.
func dropJSONSequenceUnclosedString(input []byte, indexes []uint32, n *int) int {
	quote := int(indexes[*n-1])
	if input[quote] == '"' {
		*n--
		return int(indexes[*n])
	}
	for quote < len(input) && input[quote] != '"' {
		quote++
	}
	indexes[*n] = uint32(quote)
	return quote
}

// filterCommaDelimited is a port of C++ stage1::filter_comma_delimited.
// It removes root-level commas from indexes in place.
func filterCommaDelimited(
	input []byte,
	indexes []uint32,
	n int,
	final bool,
	nextBatchStart *uint32,
) uint32 {
	*nextBatchStart = uint32(len(input))
	if n == 0 {
		return 0
	}
	// C++ restores this sentinel past the compacted entries so that
	// document_stream::truncated_bytes() can read it.
	sentinel := indexes[n]
	depth := 0
	write := 0
	lastComma := uint32(0)
	commaCount := 0
	for i := 0; i < n; i++ {
		idx := indexes[i]
		switch input[idx] {
		case '{', '[':
			depth++
			indexes[write] = idx
			write++
		case '}', ']':
			depth--
			indexes[write] = idx
			write++
		case ',':
			if depth == 0 {
				lastComma = idx
				commaCount++
				continue
			}
			indexes[write] = idx
			write++
		default:
			indexes[write] = idx
			write++
		}
	}
	n = write
	indexes[n] = sentinel
	if n == 0 {
		*nextBatchStart = sentinel
		return 0
	}
	if final {
		return findNextDocumentIndex(input, indexes[:n], false)
	}
	if commaCount == 0 {
		if indexes[0] > 0 {
			*nextBatchStart = indexes[0]
			return 0
		}
		return documentTooLarge
	}
	*nextBatchStart = lastComma + 1
	keep := 0
	for i := n; i > 0; i-- {
		if indexes[i-1] < lastComma {
			keep = i
			break
		}
	}
	if keep == 0 {
		return 0
	}
	return findNextDocumentIndex(input, indexes[:keep], false)
}

// filterJSONSequence is a port of C++
// stage1::find_next_document_index_json_sequence.
func filterJSONSequence(
	input []byte,
	indexes []uint32,
	n int,
	final bool,
	nextBatchStart *uint32,
	scanLen int,
) uint32 {
	*nextBatchStart = uint32(len(input))
	if n == 0 {
		return 0
	}
	sentinel := indexes[n]
	write := 0
	lastRS := uint32(0)
	rsCount := 0
	for read := 0; read < n; read++ {
		pos := int(indexes[read])
		if input[pos] == 0x1e {
			lastRS = uint32(pos)
			rsCount++
			valueStart := pos + 1
			for valueStart < scanLen {
				switch c := input[valueStart]; c {
				case ' ', '\t', '\n', '\r':
					valueStart++
				case 0x1e:
					lastRS = uint32(valueStart)
					rsCount++
					valueStart++
				default:
					goto valueStartDone
				}
			}
		valueStartDone:
			for read+1 < n && int(indexes[read+1]) < valueStart {
				read++
			}
			if valueStart < scanLen {
				c := input[valueStart]
				isOperator := c == '{' || c == '}' || c == '[' || c == ']' || c == ':' || c == ','
				already := read+1 < n && int(indexes[read+1]) == valueStart
				if !isOperator && !already {
					indexes[write] = uint32(valueStart)
					write++
				}
			}
		} else {
			indexes[write] = indexes[read]
			write++
		}
	}
	n = write
	indexes[n] = sentinel
	if n == 0 {
		if !final && rsCount > 0 {
			*nextBatchStart = lastRS
		}
		return 0
	}
	if rsCount == 0 {
		if final {
			return findNextDocumentIndex(input, indexes[:n], false)
		}
		return 0
	}
	if final {
		return findNextDocumentIndex(input, indexes[:n], false)
	}
	*nextBatchStart = lastRS
	if rsCount < 2 {
		if n > 0 {
			return documentTooLarge
		}
		return 0
	}
	keep := 0
	for i := n; i > 0; i-- {
		if indexes[i-1] < lastRS {
			keep = i
			break
		}
	}
	if keep == 0 {
		return 0
	}
	return uint32(keep)
}

// goToCppIndexes rewrites the Go structural list into the C++ form. The Go
// scanner emits both the opening and closing quote of a string, and a quote
// that continues a scalar run; C++ emits only string-start quotes that begin a
// token.
func goToCppIndexes(input []byte, idx []uint32) []uint32 {
	out := idx[:0]
	inString := false
	for _, pos := range idx {
		if input[pos] != '"' {
			out = append(out, pos)
			continue
		}
		if inString {
			inString = false
			continue
		}
		inString = true
		if pos > 0 {
			switch input[pos-1] {
			case ' ', '\t', '\n', '\r', '{', '}', '[', ']', ':', ',', '"':
			default:
				continue
			}
		}
		out = append(out, pos)
	}
	return out
}

// trimStreamSeparators trims trailing stream separators from a parse span
// while keeping NUL and other scalar bytes.
func trimStreamSeparators(input []byte, start, end int, commaFormat bool) int {
	for end > start {
		switch input[end-1] {
		case ' ', '\t', '\n', '\r', 0x1e:
			end--
			continue
		case ',':
			if commaFormat {
				end--
				continue
			}
		}
		break
	}
	return end
}

// sourceEnd trims one document to the span C++ document_stream::iterator
// source() reports: a container ends after its closing bracket, a scalar ends
// at its token end, and trailing whitespace, NUL, RS and comma delimiters are
// trimmed.
func sourceEnd(input []byte, indexes []uint32, startEntry, endEntry int, commaFormat bool) int {
	start := int(indexes[startEntry])
	c := input[start]
	if c == '{' || c == '[' {
		close := startEntry
		depth := 0
		for close < endEntry {
			switch input[indexes[close]] {
			case '{', '[':
				depth++
			case '}', ']':
				depth--
			}
			close++
			if depth == 0 {
				break
			}
		}
		if close <= endEntry && close > startEntry {
			return int(indexes[close-1]) + 1
		}
		return int(indexes[endEntry])
	}
	next := int(indexes[endEntry])
	svlen := next - start
	tokenLen := 0
	if c == '"' {
		tokenLen = 1
		for tokenLen < svlen {
			ch := input[start+tokenLen]
			tokenLen++
			if ch == '\\' {
				tokenLen++
			} else if ch == '"' {
				break
			}
		}
	} else {
		for tokenLen < svlen {
			ch := input[start+tokenLen]
			if ch == ' ' || ch == '\t' || ch == '\n' || ch == '\r' ||
				ch == ',' || ch == '{' || ch == '[' || ch == 0 || ch == 0x1e {
				break
			}
			tokenLen++
		}
	}
	if tokenLen > 0 && tokenLen < svlen {
		svlen = tokenLen
	}
	for svlen > 1 {
		ch := input[start+svlen-1]
		if ch == ' ' || ch == '\t' || ch == '\n' || ch == '\r' ||
			ch == 0 || ch == 0x1e || (commaFormat && ch == ',') {
			svlen--
			continue
		}
		break
	}
	return start + svlen
}

// SplitBatchesInto splits input into documents with C++ document_stream batch
// semantics. It returns the documents, their starts, the truncated byte count,
// and a stream error (with ErrDoc documents delivered before it). The input
// must be padded; it is scanned, not retained.
func SplitBatchesInto(
	input []byte,
	format Format,
	batchSize int,
	docScratch [][]byte,
	sourceScratch [][]byte,
	startScratch []int,
	scanScratch []uint32,
) Parts {
	input, _ = removeUTF8BOM(input, len(input))
	if format == CommaDelimitedArray {
		body := TrimJSONSpace(input)
		if len(body) < 2 || body[0] != '[' || body[len(body)-1] != ']' {
			return Parts{FramingFailed: true}
		}
		input = body[1 : len(body)-1]
		format = CommaDelimited
	}
	if len(input) == 0 {
		return Parts{Documents: docScratch[:0], Starts: startScratch[:0]}
	}
	if batchSize <= 0 {
		batchSize = DefaultBatchSize
	}
	batchSize = max(batchSize, MinimalBatchSize)

	docs := docScratch[:0]
	starts := startScratch[:0]
	sources := sourceScratch[:0]
	scan := scanScratch
	batchStart := 0
	truncated := 0
	for batchStart < len(input) {
		remaining := len(input) - batchStart
		final := remaining <= batchSize
		winLen := remaining
		if !final {
			winLen = batchSize
		}
		buf := input[batchStart : batchStart+winLen]
		idx, scanErr := stage1.ScanIndexes(buf, winLen, scan)
		scan = idx[:0]
		haveUnclosed := false
		if scanErr != nil {
			if sjerr.CodeOf(scanErr) != sjerr.CodeUnclosedString {
				return Parts{
					Documents: docs,
					Sources:   sources,
					Starts:    starts,
					Indexes:   scan,
					Err:       scanErr,
					ErrDoc:    len(docs),
					ErrOffset: batchStart,
				}
			}
			haveUnclosed = true
		}
		n := len(idx)
		if !haveUnclosed {
			n -= 2 // trailing sentinels
		}
		// The Go scanner indexes both quotes of a string; C++ indexes only
		// the opening quote. Convert to the C++ representation, which the
		// boundary algorithms below are ports of.
		idx = goToCppIndexes(buf, idx[:n])
		n = len(idx)
		if n == 0 {
			if final {
				batchStart = len(input)
			} else {
				batchStart += winLen
			}
			continue
		}
		if cap(idx) >= n+2 {
			idx = idx[:n+2]
		} else {
			grown := make([]uint32, n+2)
			copy(grown, idx[:n])
			idx = grown
		}
		idx[n] = uint32(winLen)
		idx[n+1] = uint32(winLen)

		nextBatchStart := uint32(winLen)
		truncRel := winLen
		capacityErr := func() Parts {
			return Parts{
				Documents:      docs,
				Sources:        sources,
				Starts:         starts,
				Indexes:        scan,
				TruncatedBytes: len(input) - batchStart,
				Err:            sjerr.Static(sjerr.CodeCapacity),
				ErrDoc:         len(docs),
				ErrOffset:      batchStart,
			}
		}
		if final {
			switch format {
			case JSONSequence:
				scanLen := winLen
				if haveUnclosed {
					scanLen = dropJSONSequenceUnclosedString(buf, idx, &n)
				}
				nextBatchStart = uint32(winLen)
				n = int(filterJSONSequence(buf, idx, n, true, &nextBatchStart, scanLen))
				idx[n+1] = idx[n]
				idx[n] = uint32(winLen)
			case CommaDelimited:
				if haveUnclosed {
					n--
				}
				nextBatchStart = uint32(winLen)
				n = int(filterCommaDelimited(buf, idx, n, true, &nextBatchStart))
				idx[n+1] = idx[n]
				idx[n] = uint32(winLen)
			default:
				if haveUnclosed {
					n--
				}
				n = int(findNextDocumentIndex(buf, idx[:n], false))
				idx[n+1] = idx[n]
				idx[n] = uint32(winLen)
			}
			truncRel = int(idx[n+1])
			if n == 0 {
				batchStart = len(input)
				if truncRel < winLen {
					truncated = len(input) - (batchStart - winLen + truncRel)
				}
				continue
			}
			// Emit this batch's documents below, then end the stream.
		} else {
			switch format {
			case JSONSequence:
				scanLen := winLen
				if haveUnclosed {
					scanLen = dropJSONSequenceUnclosedString(buf, idx, &n)
					if n == 0 {
						return capacityErr()
					}
				}
				nextBatchStart = uint32(winLen)
				kept := filterJSONSequence(buf, idx, n, false, &nextBatchStart, scanLen)
				if kept == documentTooLarge {
					return capacityErr()
				}
				if kept == 0 {
					if nextBatchStart == 0 {
						return capacityErr()
					}
					batchStart += int(nextBatchStart)
					continue
				}
				n = int(kept)
				idx[n] = nextBatchStart
				idx[n+1] = nextBatchStart
			case CommaDelimited:
				if haveUnclosed {
					n--
					if n == 0 {
						if idx[0] == 0 {
							return capacityErr()
						}
						batchStart += int(idx[0])
						continue
					}
				}
				nextBatchStart = uint32(winLen)
				kept := filterCommaDelimited(buf, idx, n, false, &nextBatchStart)
				if kept == documentTooLarge {
					return capacityErr()
				}
				if kept == 0 {
					if nextBatchStart == 0 {
						return capacityErr()
					}
					batchStart += int(nextBatchStart)
					continue
				}
				n = int(kept)
				idx[n] = nextBatchStart
			default:
				if haveUnclosed {
					n--
					if n == 0 {
						if idx[0] == 0 {
							return capacityErr()
						}
						batchStart += int(idx[0])
						continue
					}
				}
				partialScalar := !haveUnclosed && endsWithPartialScalar(buf, idx[:n])
				unfinished := endsWithUnfinishedDocument(buf, idx[:n])
				newN := findNextDocumentIndex(buf, idx[:n], partialScalar || unfinished)
				if newN == 0 && n > 0 {
					if unfinished && findNextDocumentIndex(buf, idx[:n], partialScalar) != 0 {
						return Parts{
							Documents: docs,
							Sources:   sources,
							Starts:    starts,
							Indexes:   scan,
							Err:       sjerr.At(sjerr.CodeTape, int64(batchStart)),
							ErrDoc:    len(docs),
							ErrOffset: batchStart,
						}
					}
					if idx[0] == 0 {
						return capacityErr()
					}
					batchStart += int(idx[0])
					continue
				}
				n = int(newN)
			}
		}

		commaFormat := format == CommaDelimited
		for e := 0; e < n; {
			startEntry := e
			if c := buf[idx[e]]; c == '{' || c == '[' {
				depth := 0
				for e < n {
					switch buf[idx[e]] {
					case '{', '[':
						depth++
					case '}', ']':
						depth--
					}
					e++
					if depth == 0 {
						break
					}
				}
			} else {
				e++
			}
			docStart := batchStart + int(idx[startEntry])
			srcEnd := batchStart + sourceEnd(buf, idx, startEntry, e, commaFormat)
			srcEnd = min(srcEnd, len(input))
			if docStart > srcEnd {
				docStart = srcEnd
			}
			// Parsing spans the bytes up to the next document, as C++ does,
			// but trailing separators are trimmed because the Go parser does
			// not consume them. NUL bytes stay: C++ stage 1 treats them as
			// scalar bytes, so a document such as "4\x00" is a number error.
			var parseEnd int
			switch {
			case e < n:
				parseEnd = batchStart + int(idx[e])
			case final:
				parseEnd = batchStart + int(min(idx[n], idx[n+1]))
			default:
				parseEnd = batchStart + int(idx[n])
			}
			parseEnd = trimStreamSeparators(input, docStart, parseEnd, commaFormat)
			docs = append(docs, input[docStart:parseEnd])
			sources = append(sources, input[docStart:srcEnd])
			starts = append(starts, docStart)
		}
		if final {
			batchStart = len(input)
			if truncRel < winLen {
				truncated = len(input) - (batchStart - winLen + truncRel)
			}
		} else {
			batchStart += int(idx[n])
		}
	}
	return Parts{
		Documents:      docs,
		Sources:        sources,
		Starts:         starts,
		TruncatedBytes: truncated,
		Indexes:        scan,
	}
}
