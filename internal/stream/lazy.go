// Package stream shares JSON document-stream splitting and lazy chunk scanning
// between the dom and ondemand packages.
package stream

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

// Lazy chunk scanning thresholds.
const (
	LazyStreamThreshold = 4096
	StreamChunkSize     = 1 << 20
)

// Lazy.LoadNext statuses.
const (
	LazyStatusEOF = iota
	LazyStatusLoaded
	LazyStatusFallback
)

// LazyDoc locates one document inside a scanned chunk.
type LazyDoc struct {
	StartRel   uint32
	EndRel     uint32
	EntryStart uint32
	EntryEnd   uint32
}

// Lazy holds chunked stream-scanning state.
type Lazy struct {
	Format        Format
	Input         []byte
	Pos           int
	ChunkStart    int
	HadDoc        bool
	Paired        []uint32
	Docs          []LazyDoc
	DocNext       int
	CheckUTF8     bool
	Fallback      bool
	FallbackDoc   [][]byte
	FallbackNext  int
	Truncated     int
	Done          bool
	ForceFallback bool
}

// LazyStreamEligible reports whether input and format can use the lazy path.
func LazyStreamEligible(b []byte, format Format) bool {
	if len(b) < LazyStreamThreshold {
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

// NewLazy creates lazy scanner state for b and format.
func NewLazy(b []byte, format Format) Lazy {
	return Lazy{Format: format, Input: b}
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

// StartFallback switches the remaining suffix to byte splitting.
func (l *Lazy) StartFallback(sh *Shared) int {
	suffix := l.Input[l.Pos:]
	var docs [][]byte
	var starts []int
	var indexes []uint32
	truncated := 0
	if l.Format == WhitespaceDelimited {
		var docScratch [][]byte
		var startScratch []int
		var idxScratch []uint32
		if sh != nil {
			docScratch = sh.FallbackDocs
			startScratch = sh.FallbackStarts
			idxScratch = sh.FallbackIdx
		}
		docs, starts = SplitWhitespaceDocumentsInto(suffix, docScratch, startScratch, false)
		docs, starts, truncated, indexes = TruncateWhitespaceTailMode(
			suffix, docs, starts, idxScratch, false,
		)
		if sh != nil {
			sh.FallbackDocs = docs
			sh.FallbackStarts = starts
			sh.FallbackIdx = indexes
		}
	} else {
		var docScratch [][]byte
		if sh != nil {
			docScratch = sh.FallbackDocs
		}
		docs = SplitStreamInto(suffix, l.Format, docScratch)
		if sh != nil {
			sh.FallbackDocs = docs
		}
	}
	l.Fallback = true
	l.ForceFallback = false
	l.FallbackDoc = docs
	l.FallbackNext = 0
	l.Docs = nil
	l.DocNext = 0
	l.Paired = nil
	l.Truncated = truncated
	return LazyStatusFallback
}

func isJSONSpaceOnly(b []byte) bool {
	for _, c := range b {
		if !isJSONWhitespace(c) {
			return false
		}
	}
	return true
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
	docs []LazyDoc,
) ([]LazyDoc, int, int) {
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
		docs[n] = LazyDoc{
			StartRel:   uint32(docStartRel),
			EndRel:     uint32(endRel),
			EntryStart: uint32(docEntryIdx),
			EntryEnd:   uint32(entryIdx + 1),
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
			docs[n] = LazyDoc{
				StartRel:   uint32(docStartRel),
				EndRel:     uint32(endRel),
				EntryStart: uint32(docEntryIdx),
				EntryEnd:   uint32(entryIdx + 1),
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
func (l *Lazy) validExplicitSeparatorAfter(start int) bool {
	switch l.Format {
	case NewlineDelimited:
		for i := start; i < len(l.Input); i++ {
			c := l.Input[i]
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
		for i := start; i < len(l.Input); i++ {
			c := l.Input[i]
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

// LoadNext scans the next window of complete documents into l.Docs. It
// returns LazyStatusEOF, LazyStatusLoaded, or LazyStatusFallback.
func (l *Lazy) LoadNext(sh *Shared) int {
	if sh == nil {
		return l.StartFallback(nil)
	}
	if l.ForceFallback {
		l.ForceFallback = false
		return l.StartFallback(sh)
	}
	l.Docs = l.Docs[:0]
	l.DocNext = 0
	if l.Pos >= len(l.Input) {
		l.Done = true
		return LazyStatusEOF
	}
	chunkStart := l.Pos
	end := min(chunkStart+StreamChunkSize, len(l.Input))
	if end-chunkStart < 64 {
		return l.StartFallback(sh)
	}
	blocks := (end - chunkStart) / 64
	needBraces := 2*blocks + 2
	if cap(sh.ChunkBraces) < needBraces {
		sh.ChunkBraces = make([]uint64, needBraces)
	} else if len(sh.ChunkBraces) < needBraces {
		sh.ChunkBraces = sh.ChunkBraces[:needBraces]
	}
	idxCap := (end-chunkStart)/2 + 64
	if cap(sh.ChunkIdx) < idxCap {
		sh.ChunkIdx = make([]uint32, 0, idxCap)
	}
	braces := sh.ChunkBraces[:needBraces]
	var sc stage1.StreamChunkScan
	stage1.ScanStreamChunk(l.Input[chunkStart:end], sh.ChunkIdx, braces, &sc)
	sh.ChunkIdx = sc.Indexes[:0]
	if !sc.OK || sc.PrefixLen+sc.Blocks*64 == 0 {
		return l.StartFallback(sh)
	}
	docs := sh.ChunkDocs[:0]
	idx := sc.Indexes
	chunk := l.Input[chunkStart:end]
	if l.Format == WhitespaceDelimited {
		var lastDocEndRel int
		for {
			var status int
			docs, lastDocEndRel, status = collectWhitespaceStreamDocs(chunk, braces, &sc, docs)
			if status == 2 {
				docs = make([]LazyDoc, 0, max(cap(docs)*2, 64))
				continue
			}
			if status == 0 || len(docs) == 0 {
				return l.StartFallback(sh)
			}
			break
		}
		tailStart := chunkStart + lastDocEndRel
		if end == len(l.Input) && isJSONSpaceOnly(l.Input[tailStart:]) {
			l.CheckUTF8 = sc.UTF8Err
			l.Paired = sc.Indexes
			l.Docs = docs
			sh.ChunkDocs = docs[:0]
			l.ChunkStart = chunkStart
			l.Pos = len(l.Input)
			l.HadDoc = true
			return LazyStatusLoaded
		}
		if len(docs) < 2 {
			l.Pos = chunkStart + int(docs[0].StartRel)
			return l.StartFallback(sh)
		}
		// Hold back the final complete document so trailing bytes in the
		// unscanned partial block can still truncate it, matching the byte
		// splitter when the next window falls back.
		held := docs[len(docs)-1]
		docs = docs[:len(docs)-1]
		l.CheckUTF8 = sc.UTF8Err
		l.Paired = sc.Indexes
		l.Docs = docs
		sh.ChunkDocs = docs[:0]
		l.ChunkStart = chunkStart
		l.Pos = chunkStart + int(held.StartRel)
		l.HadDoc = true
		return LazyStatusLoaded
	}
	format := l.Format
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
				case firstDoc && l.HadDoc:
					valid = hasStreamNewline(chunk[:docStartRel])
				case !firstDoc:
					valid = hasStreamNewline(chunk[prevEndRel:docStartRel])
				}
			}
		case CommaDelimited:
			switch {
			case firstDoc && !l.HadDoc:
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
		docs = append(docs, LazyDoc{
			StartRel:   uint32(docStartRel),
			EndRel:     uint32(endRel),
			EntryStart: uint32(docEntryIdx),
			EntryEnd:   uint32(entryIdx + 1),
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
					case firstDoc && l.HadDoc:
						valid = hasStreamNewline(chunk[:docStartRel])
					case !firstDoc:
						valid = hasStreamNewline(chunk[prevEndRel:docStartRel])
					}
				}
			case CommaDelimited:
				switch {
				case firstDoc && !l.HadDoc:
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
			docs = append(docs, LazyDoc{
				StartRel:   uint32(docStartRel),
				EndRel:     uint32(endRel),
				EntryStart: uint32(docEntryIdx),
				EntryEnd:   uint32(entryIdx + 1),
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
		return l.StartFallback(sh)
	}
	if (format == NewlineDelimited || format == CommaDelimited) &&
		!l.validExplicitSeparatorAfter(chunkStart+lastDocEndRel) {
		last := len(docs) - 1
		lastStart := int(docs[last].StartRel)
		docs = docs[:last]
		l.CheckUTF8 = sc.UTF8Err
		l.Paired = sc.Indexes
		l.Docs = docs
		sh.ChunkDocs = docs[:0]
		l.ChunkStart = chunkStart
		l.Pos = chunkStart + lastStart
		l.HadDoc = true
		l.ForceFallback = true
		return LazyStatusLoaded
	}
	// The fused stage-1 check validates this window. If it reports an
	// error, docs in this window are checked one at a time during parsing,
	// matching the per-document error behavior.
	l.CheckUTF8 = sc.UTF8Err
	l.Paired = sc.Indexes
	l.Docs = docs
	sh.ChunkDocs = docs[:0]
	l.ChunkStart = chunkStart
	l.Pos = chunkStart + lastDocEndRel
	l.HadDoc = true
	return LazyStatusLoaded
}

// EffectiveDocLen returns the document length excluding a leading BOM.
func EffectiveDocLen(raw []byte) int {
	n := len(raw)
	if n >= 3 && raw[0] == 0xef && raw[1] == 0xbb && raw[2] == 0xbf {
		return n - 3
	}
	return n
}
