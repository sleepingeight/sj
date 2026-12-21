package dom

// Chunked lazy fast path for supported stream formats. It scans fixed-size
// windows with stage 1, derives document boundaries from per-block brace
// masks, and parses each document from the retained chunk structural indexes.
// Inputs that do not look like complete top-level containers fall back to the
// byte splitter for the remaining suffix.

import (
	"bytes"
	"math/bits"

	"github.com/sleepingeight/sj/internal/stage1"
)

const (
	streamLazyThreshold = 4096
	streamChunkSize     = 1 << 20
)

const (
	lazyStatusEOF = iota
	lazyStatusLoaded
	lazyStatusFallback
)

type streamLazyDoc struct {
	startRel   uint32
	endRel     uint32
	entryStart uint32
	entryEnd   uint32
}

type streamLazy struct {
	format        StreamFormat
	input         []byte
	pos           int
	chunkStart    int
	hadDoc        bool
	paired        []uint32
	docs          []streamLazyDoc
	docNext       int
	checkUTF8     bool
	fallback      bool
	fallbackDoc   [][]byte
	fallbackNext  int
	truncated     int
	done          bool
	forceFallback bool
}

func lazyStreamEligible(b []byte, format StreamFormat) bool {
	if len(b) < streamLazyThreshold {
		return false
	}
	if format != WhitespaceDelimited && format != NewlineDelimited && format != CommaDelimited {
		return false
	}
	if len(b) >= 3 && b[0] == 0xef && b[1] == 0xbb && b[2] == 0xbf {
		return false
	}
	return true
}

func newStreamLazy(b []byte, format StreamFormat) streamLazy {
	return streamLazy{format: format, input: b}
}

func hasStreamNewline(sep []byte) bool {
	if len(sep) == 1 {
		return sep[0] == '\n'
	}
	if len(sep) == 0 {
		return false
	}
	return bytes.IndexByte(sep, '\n') >= 0
}

func (l *streamLazy) startFallback(sh *streamShared) int {
	suffix := l.input[l.pos:]
	var docs [][]byte
	var starts []int
	var indexes []uint32
	truncated := 0
	if l.format == WhitespaceDelimited {
		var docScratch [][]byte
		var startScratch []int
		var idxScratch []uint32
		if sh != nil {
			docScratch = sh.fallbackDocs
			startScratch = sh.fallbackStarts
			idxScratch = sh.fallbackIdx
		}
		docs, starts = splitWhitespaceDocumentsInto(suffix, docScratch, startScratch, false)
		docs, starts, truncated, indexes = truncateWhitespaceTailMode(
			suffix, docs, starts, idxScratch, false,
		)
		if sh != nil {
			sh.fallbackDocs = docs
			sh.fallbackStarts = starts
			sh.fallbackIdx = indexes
		}
	} else {
		var docScratch [][]byte
		if sh != nil {
			docScratch = sh.fallbackDocs
		}
		docs = splitStreamInto(suffix, l.format, docScratch)
		if sh != nil {
			sh.fallbackDocs = docs
		}
	}
	l.fallback = true
	l.forceFallback = false
	l.fallbackDoc = docs
	l.fallbackNext = 0
	l.docs = nil
	l.docNext = 0
	l.paired = nil
	l.truncated = truncated
	return lazyStatusFallback
}

func allStreamCommas(chunk []byte, idx []uint32, from, to int) bool {
	for e := from; e < to; e++ {
		if chunk[int(idx[e])] != ',' {
			return false
		}
	}
	return true
}

// collectWhitespaceStreamDocs derives complete top-level container document
// ranges from the chunk brace masks for whitespace-delimited streams. A
// non-whitespace separator or malformed nesting reports ok=false so the caller
// falls back to the byte splitter.
func collectWhitespaceStreamDocs(
	chunk []byte,
	braces []uint64,
	sc *stage1.StreamChunkScan,
	docs []streamLazyDoc,
) ([]streamLazyDoc, int, int) {
	var stack [256]byte
	depth := 0
	var top byte
	docStartRel := -1
	docEntryIdx := 0
	prevEntryEnd := 0
	lastDocEndRel := 0
	for k := 0; k < sc.PrefixBraceCount; k++ {
		pb := sc.PrefixBraces[k]
		posRel := int(pb.Pos)
		entryIdx := int(pb.Entry)
		c := chunk[posRel]
		if c|32 == '{' {
			if depth == 0 {
				docStartRel = posRel
				docEntryIdx = entryIdx
			}
			if depth >= len(stack) {
				return nil, 0, 0
			}
			if depth != 0 {
				stack[depth] = top
			}
			top = c
			depth++
			continue
		}
		if depth == 0 {
			return nil, 0, 0
		}
		if c != top^6 {
			return nil, 0, 0
		}
		depth--
		if depth != 0 {
			top = stack[depth]
			continue
		}
		if docEntryIdx != prevEntryEnd {
			return nil, 0, 0
		}
		n := len(docs)
		if n == cap(docs) {
			return docs, lastDocEndRel, 2
		}
		endRel := posRel + 1
		docs = docs[:n+1]
		docs[n] = streamLazyDoc{
			startRel:   uint32(docStartRel),
			endRel:     uint32(endRel),
			entryStart: uint32(docEntryIdx),
			entryEnd:   uint32(entryIdx + 1),
		}
		prevEntryEnd = entryIdx + 1
		lastDocEndRel = endRel
	}
	entryBase := sc.PrefixEntries
	for bi := 0; bi < sc.Blocks; bi++ {
		sm := braces[bi*2]
		bm := braces[bi*2+1]
		blockBase := sc.PrefixLen + bi*64
		for bm != 0 {
			low := bm & -bm
			bm ^= low
			entryIdx := entryBase + bits.OnesCount64(sm&(low-1))
			posRel := blockBase + bits.TrailingZeros64(low)
			c := chunk[posRel]
			if c|32 == '{' {
				if depth == 0 {
					docStartRel = posRel
					docEntryIdx = entryIdx
				}
				if depth >= len(stack) {
					return nil, 0, 0
				}
				if depth != 0 {
					stack[depth] = top
				}
				top = c
				depth++
				continue
			}
			if depth == 0 {
				return nil, 0, 0
			}
			if c != top^6 {
				return nil, 0, 0
			}
			depth--
			if depth != 0 {
				top = stack[depth]
				continue
			}
			if docEntryIdx != prevEntryEnd {
				return nil, 0, 0
			}
			n := len(docs)
			if n == cap(docs) {
				return docs, lastDocEndRel, 2
			}
			endRel := posRel + 1
			docs = docs[:n+1]
			docs[n] = streamLazyDoc{
				startRel:   uint32(docStartRel),
				endRel:     uint32(endRel),
				entryStart: uint32(docEntryIdx),
				entryEnd:   uint32(entryIdx + 1),
			}
			prevEntryEnd = entryIdx + 1
			lastDocEndRel = endRel
		}
		entryBase += bits.OnesCount64(sm)
	}
	return docs, lastDocEndRel, 1
}

// validExplicitSeparatorAfter reports whether the bytes after the last
// container in the window have a valid separator before the next token. The
// check looks beyond the window so a separator that falls in a later chunk is
// still required.
func (l *streamLazy) validExplicitSeparatorAfter(start int) bool {
	switch l.format {
	case NewlineDelimited:
		for i := start; i < len(l.input); i++ {
			c := l.input[i]
			switch c {
			case '\n':
				return true
			case ' ', '\t', '\r':
				continue
			default:
				return false
			}
		}
		return true
	case CommaDelimited:
		for i := start; i < len(l.input); i++ {
			c := l.input[i]
			switch {
			case c == ',':
				return true
			case isJSONWhitespace(c):
				continue
			default:
				return false
			}
		}
		return true
	default:
		return true
	}
}

// loadNext scans the next window of complete documents into l.docs. It
// returns lazyStatusEOF, lazyStatusLoaded, or lazyStatusFallback.
func (l *streamLazy) loadNext(sh *streamShared) int {
	if sh == nil {
		return l.startFallback(nil)
	}
	if l.forceFallback {
		l.forceFallback = false
		return l.startFallback(sh)
	}
	l.docs = l.docs[:0]
	l.docNext = 0
	if l.pos >= len(l.input) {
		l.done = true
		return lazyStatusEOF
	}
	chunkStart := l.pos
	end := min(chunkStart+streamChunkSize, len(l.input))
	if end-chunkStart < 64 {
		return l.startFallback(sh)
	}
	blocks := (end - chunkStart) / 64
	needBraces := 2*blocks + 2
	if cap(sh.chunkBraces) < needBraces {
		sh.chunkBraces = make([]uint64, needBraces)
	} else if len(sh.chunkBraces) < needBraces {
		sh.chunkBraces = sh.chunkBraces[:needBraces]
	}
	idxCap := (end-chunkStart)/2 + 64
	if cap(sh.chunkIdx) < idxCap {
		sh.chunkIdx = make([]uint32, 0, idxCap)
	}
	braces := sh.chunkBraces[:needBraces]
	var sc stage1.StreamChunkScan
	stage1.ScanStreamChunk(l.input[chunkStart:end], sh.chunkIdx, braces, &sc)
	sh.chunkIdx = sc.Indexes[:0]
	if !sc.OK || sc.PrefixLen+sc.Blocks*64 == 0 {
		return l.startFallback(sh)
	}
	docs := sh.chunkDocs[:0]
	idx := sc.Indexes
	chunk := l.input[chunkStart:end]
	if l.format == WhitespaceDelimited {
		var lastDocEndRel int
		for {
			var status int
			docs, lastDocEndRel, status = collectWhitespaceStreamDocs(chunk, braces, &sc, docs)
			if status == 2 {
				docs = make([]streamLazyDoc, 0, max(cap(docs)*2, 64))
				continue
			}
			if status == 0 || len(docs) == 0 {
				return l.startFallback(sh)
			}
			break
		}
		l.checkUTF8 = sc.UTF8Err
		l.paired = sc.Indexes
		l.docs = docs
		sh.chunkDocs = docs[:0]
		l.chunkStart = chunkStart
		l.pos = chunkStart + lastDocEndRel
		l.hadDoc = true
		return lazyStatusLoaded
	}
	format := l.format
	firstDoc := true
	prevEndRel := 0
	prevEntryEnd := 0
	lastDocEndRel := 0
	var stack [256]byte
	depth := 0
	docStartRel := -1
	docEntryIdx := 0
	entryBase := sc.PrefixEntries
	anomaly := false
	// Validate the separator before a document using structural entry gaps:
	// separators contain no structural entries for whitespace and newline
	// streams, and only top-level commas for comma streams. The brace tracking
	// below is inlined to keep the two hot loops free of closure calls.
	for k := 0; k < sc.PrefixBraceCount && !anomaly; k++ {
		pb := sc.PrefixBraces[k]
		posRel := int(pb.Pos)
		entryIdx := int(pb.Entry)
		c := chunk[posRel]
		if c|32 == '{' {
			if depth == 0 {
				docStartRel = posRel
				docEntryIdx = entryIdx
			}
			if depth >= len(stack) {
				anomaly = true
				break
			}
			stack[depth] = c
			depth++
			continue
		}
		if depth == 0 {
			anomaly = true
			break
		}
		want := byte('}')
		if stack[depth-1] == '[' {
			want = ']'
		}
		if c != want {
			anomaly = true
			break
		}
		depth--
		if depth != 0 {
			continue
		}
		endRel := posRel + 1
		var valid bool
		switch format {
		case WhitespaceDelimited:
			valid = docEntryIdx == prevEntryEnd
		case NewlineDelimited:
			valid = docEntryIdx == prevEntryEnd
			if valid {
				switch {
				case firstDoc && l.hadDoc:
					valid = hasStreamNewline(chunk[:docStartRel])
				case !firstDoc:
					valid = hasStreamNewline(chunk[prevEndRel:docStartRel])
				}
			}
		case CommaDelimited:
			switch {
			case firstDoc && !l.hadDoc:
				valid = docEntryIdx == 0 || allStreamCommas(chunk, idx, 0, docEntryIdx)
			case firstDoc:
				valid = docEntryIdx != 0 && allStreamCommas(chunk, idx, 0, docEntryIdx)
			case docEntryIdx > prevEntryEnd:
				valid = allStreamCommas(chunk, idx, prevEntryEnd, docEntryIdx)
			default:
				valid = false
			}
		default:
			valid = false
		}
		if !valid {
			anomaly = true
			break
		}
		docs = append(docs, streamLazyDoc{
			startRel:   uint32(docStartRel),
			endRel:     uint32(endRel),
			entryStart: uint32(docEntryIdx),
			entryEnd:   uint32(entryIdx + 1),
		})
		prevEndRel = endRel
		prevEntryEnd = entryIdx + 1
		lastDocEndRel = endRel
		firstDoc = false
		docStartRel = -1
	}
	for bi := 0; bi < sc.Blocks && !anomaly; bi++ {
		sm := braces[bi*2]
		bm := braces[bi*2+1]
		blockBase := sc.PrefixLen + bi*64
		for bm != 0 {
			low := bm & -bm
			bm ^= low
			entryIdx := entryBase + bits.OnesCount64(sm&(low-1))
			posRel := blockBase + bits.TrailingZeros64(low)
			c := chunk[posRel]
			if c|32 == '{' {
				if depth == 0 {
					docStartRel = posRel
					docEntryIdx = entryIdx
				}
				if depth >= len(stack) {
					anomaly = true
					break
				}
				stack[depth] = c
				depth++
				continue
			}
			if depth == 0 {
				anomaly = true
				break
			}
			want := byte('}')
			if stack[depth-1] == '[' {
				want = ']'
			}
			if c != want {
				anomaly = true
				break
			}
			depth--
			if depth != 0 {
				continue
			}
			endRel := posRel + 1
			var valid bool
			switch format {
			case WhitespaceDelimited:
				valid = docEntryIdx == prevEntryEnd
			case NewlineDelimited:
				valid = docEntryIdx == prevEntryEnd
				if valid {
					switch {
					case firstDoc && l.hadDoc:
						valid = hasStreamNewline(chunk[:docStartRel])
					case !firstDoc:
						valid = hasStreamNewline(chunk[prevEndRel:docStartRel])
					}
				}
			case CommaDelimited:
				switch {
				case firstDoc && !l.hadDoc:
					valid = docEntryIdx == 0 || allStreamCommas(chunk, idx, 0, docEntryIdx)
				case firstDoc:
					valid = docEntryIdx != 0 && allStreamCommas(chunk, idx, 0, docEntryIdx)
				case docEntryIdx > prevEntryEnd:
					valid = allStreamCommas(chunk, idx, prevEntryEnd, docEntryIdx)
				default:
					valid = false
				}
			default:
				valid = false
			}
			if !valid {
				anomaly = true
				break
			}
			docs = append(docs, streamLazyDoc{
				startRel:   uint32(docStartRel),
				endRel:     uint32(endRel),
				entryStart: uint32(docEntryIdx),
				entryEnd:   uint32(entryIdx + 1),
			})
			prevEndRel = endRel
			prevEntryEnd = entryIdx + 1
			lastDocEndRel = endRel
			firstDoc = false
			docStartRel = -1
		}
		entryBase += bits.OnesCount64(sm)
	}
	if anomaly || len(docs) == 0 {
		return l.startFallback(sh)
	}
	if (format == NewlineDelimited || format == CommaDelimited) &&
		!l.validExplicitSeparatorAfter(chunkStart+lastDocEndRel) {
		last := len(docs) - 1
		lastStart := int(docs[last].startRel)
		docs = docs[:last]
		l.checkUTF8 = sc.UTF8Err
		l.paired = sc.Indexes
		l.docs = docs
		sh.chunkDocs = docs[:0]
		l.chunkStart = chunkStart
		l.pos = chunkStart + lastStart
		l.hadDoc = true
		l.forceFallback = true
		return lazyStatusLoaded
	}
	// The fused stage-1 check validates this window. If it reports an
	// error, docs in this window are checked one at a time during parsing,
	// matching the per-document error behavior.
	l.checkUTF8 = sc.UTF8Err
	l.paired = sc.Indexes
	l.docs = docs
	sh.chunkDocs = docs[:0]
	l.chunkStart = chunkStart
	l.pos = chunkStart + lastDocEndRel
	l.hadDoc = true
	return lazyStatusLoaded
}

func effectiveDocLen(raw []byte) int {
	n := len(raw)
	if n >= 3 && raw[0] == 0xef && raw[1] == 0xbb && raw[2] == 0xbf {
		return n - 3
	}
	return n
}
