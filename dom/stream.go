package dom

import (
	"io"

	"github.com/sleepingeight/sj"
	"github.com/sleepingeight/sj/internal/sjerr"
	sjutf8 "github.com/sleepingeight/sj/internal/utf8"
)

// DocumentStream reads consecutive JSON documents from one byte slice. It
// borrows the input slice. Elements returned by Next alias the parser's
// reusable storage and stay valid only until the next call to Next or to the
// parser. The zero value is an empty stream.
type DocumentStream struct {
	parser         *Parser
	parts          [][]byte
	next           int
	truncatedBytes int
	metadata       streamMetadata
	batchSize      int
	batchChecked   bool
	shared         *streamShared
	scratch        *streamShared
	utf8Valid      bool
	lazy           streamLazy
	lazyMode       bool
}

// CurrentIndex returns the current document's byte offset in the stream
// input, including a document that failed to parse. Offsets exclude a leading
// BOM and the outer brackets of a CommaDelimitedArray stream. After clean EOF
// it returns the input length, or zero when no document was returned. Before
// the first Next it returns zero.
func (s *DocumentStream) CurrentIndex() int { return s.metadata.currentIndex() }

// Source returns the original JSON bytes of the last document returned by
// Next. On a document error it returns the remaining input. The result
// borrows the stream input and must not be modified. Before the first Next it
// returns nil. After clean EOF it is empty, except that a stream that yielded
// no documents returns the whole input.
func (s *DocumentStream) Source() []byte { return s.metadata.source() }

// TruncatedBytes returns the trailing incomplete bytes omitted from a
// whitespace-delimited stream. Read it after Next returns io.EOF.
func (s *DocumentStream) TruncatedBytes() int { return s.truncatedBytes }

// SizeInBytes returns the input size in bytes, excluding a leading BOM and
// the outer brackets of a CommaDelimitedArray stream. Bytes in the range
// [SizeInBytes-TruncatedBytes, SizeInBytes) were not parsed.
func (s *DocumentStream) SizeInBytes() int { return len(s.metadata.input) }

// Next parses the next document. It returns io.EOF when the stream is done.
// After a document error, later calls return io.EOF.
func (s *DocumentStream) Next() (Element, error) {
	if s.lazyMode {
		if !s.lazy.fallback {
			docs := s.lazy.docs
			next := s.lazy.docNext
			if uint(next) < uint(len(docs)) {
				return s.parseLazyDoc(docs, next)
			}
		}
		return s.nextLazy()
	}
	if s.batchSize > 0 && !s.batchChecked {
		s.batchChecked = true
		if err := s.parser.prepareCapacity(s.batchSize); err != nil {
			s.metadata.failed = true
			s.next = len(s.parts)
			return Element{}, err
		}
	}
	if s.next >= len(s.parts) {
		s.metadata.finish()
		s.releaseShared()
		return Element{}, io.EOF
	}
	raw := s.parts[s.next]
	docIndex := s.next
	s.next++
	if s.batchSize > 0 {
		_, n := removeUTF8BOM(raw, len(raw))
		if n > s.batchSize {
			s.metadata.part, s.metadata.failed = raw, true
			s.next = len(s.parts)
			return Element{}, staticError(sjerr.CodeCapacity)
		}
	}
	var element Element
	var err error
	if s.shared != nil && docIndex < len(s.shared.ranges) {
		element, err = s.parser.parseSharedChecked(
			raw,
			s.shared.paired,
			s.shared.ranges[docIndex],
			!s.utf8Valid,
		)
	} else {
		element, err = s.parser.Parse(raw)
	}
	s.metadata.part, s.metadata.failed = raw, err != nil
	if err != nil {
		s.next = len(s.parts)
	}
	return element, err
}

func (s *DocumentStream) releaseShared() {
	sh := s.shared
	if sh == nil {
		sh = s.scratch
	}
	if sh == nil {
		return
	}
	sh.paired = sh.paired[:0]
	sh.ranges = sh.ranges[:0]
	clear(sh.documents[:cap(sh.documents)])
	sh.documents = sh.documents[:0]
	clear(sh.fallbackDocs[:cap(sh.fallbackDocs)])
	sh.fallbackDocs = sh.fallbackDocs[:0]
	if s.parser.streamShared == nil {
		s.parser.streamShared = sh
	}
	s.shared = nil
	s.scratch = nil
}

func (s *DocumentStream) nextLazy() (Element, error) {
	if s.batchSize > 0 && !s.batchChecked {
		s.batchChecked = true
		if err := s.parser.prepareCapacity(s.batchSize); err != nil {
			s.metadata.failed = true
			s.lazy.done = true
			s.releaseShared()
			return Element{}, err
		}
	}
	if s.lazy.fallback {
		if s.lazy.fallbackNext < len(s.lazy.fallbackDoc) {
			raw := s.lazy.fallbackDoc[s.lazy.fallbackNext]
			s.lazy.fallbackNext++
			if s.batchSize > 0 && len(raw) > s.batchSize &&
				effectiveDocLen(raw) > s.batchSize {
				s.metadata.setLazyPartSlice(raw, true)
				s.lazy.fallbackNext = len(s.lazy.fallbackDoc)
				return Element{}, staticError(sjerr.CodeCapacity)
			}
			el, err := s.parser.Parse(raw)
			s.metadata.setLazyPartSlice(raw, err != nil)
			if err != nil {
				s.lazy.fallbackNext = len(s.lazy.fallbackDoc)
			}
			return el, err
		}
		s.metadata.finish()
		s.releaseShared()
		return Element{}, io.EOF
	}
	if s.lazy.done {
		s.metadata.finish()
		s.releaseShared()
		return Element{}, io.EOF
	}
	status := s.lazy.loadNext(s.shared)
	if s.lazy.fallback {
		s.truncatedBytes = s.lazy.truncated
	}
	if status == lazyStatusEOF {
		s.metadata.finish()
		s.releaseShared()
		return Element{}, io.EOF
	}
	return s.Next()
}

func (s *DocumentStream) parseLazyDoc(
	docs []streamLazyDoc,
	next int,
) (Element, error) {
	d := &docs[next]
	s.lazy.docNext = next + 1
	startAbs := s.lazy.chunkStart + int(d.startRel)
	endAbs := s.lazy.chunkStart + int(d.endRel)
	raw := s.lazy.input[startAbs:endAbs]
	if s.batchSize > 0 && len(raw) > s.batchSize &&
		effectiveDocLen(raw) > s.batchSize {
		return s.stopLazyDoc(startAbs, endAbs, staticError(sjerr.CodeCapacity))
	}
	n := len(raw)
	if n > s.parser.capacity {
		if err := s.parser.prepareCapacity(n); err != nil {
			return s.stopLazyDoc(startAbs, endAbs, err)
		}
	}
	if s.lazy.checkUTF8 && !sjutf8.Valid(raw) {
		s.parser.invalidateDoc()
		return s.stopLazyDoc(startAbs, endAbs, staticError(sjerr.CodeUTF8))
	}
	idx := s.lazy.paired[int(d.entryStart):int(d.entryEnd)]
	el, err := s.parser.parseStreamView(raw, n, idx, d.startRel)
	s.metadata.setLazyPart(startAbs, endAbs, err != nil)
	if err != nil {
		s.lazy.docs = nil
		s.lazy.docNext = 0
		s.lazy.done = true
	}
	return el, err
}

func (s *DocumentStream) stopLazyDoc(start, end int, err error) (Element, error) {
	s.metadata.setLazyPart(start, end, true)
	s.lazy.docs = nil
	s.lazy.docNext = 0
	s.lazy.done = true
	return Element{}, err
}

// ParseMany returns a stream over consecutive whitespace-delimited JSON
// documents in b. The returned stream handle is allocated. Repeated calls on
// the same parser reuse the parser's splitting and parsing scratch buffers.
func (p *Parser) ParseMany(b []byte) *DocumentStream {
	return p.parseMany(b, WhitespaceDelimited, 0)
}

// ParseManyWithFormat returns a stream over consecutive JSON documents in b
// using the selected stream format.
func (p *Parser) ParseManyWithFormat(b []byte, format StreamFormat) *DocumentStream {
	return p.parseMany(b, format, 0)
}

// ParseManyWithBatchSize is ParseMany with an explicit batch window. The
// window is clamped up to MinimalBatchSize. The parser prepares capacity for
// it on the first Next, and a document larger than the window reports
// CodeCapacity when iteration reaches it.
func (p *Parser) ParseManyWithBatchSize(b []byte, batchSize int) *DocumentStream {
	return p.parseMany(b, WhitespaceDelimited, clampBatchSize(batchSize))
}

// ParseManyWithFormatAndBatchSize combines ParseManyWithFormat and
// ParseManyWithBatchSize.
func (p *Parser) ParseManyWithFormatAndBatchSize(
	b []byte,
	format StreamFormat,
	batchSize int,
) *DocumentStream {
	return p.parseMany(b, format, clampBatchSize(batchSize))
}

// LoadMany reads path and returns a stream over its whitespace-delimited JSON
// documents. The stream borrows the parser's reusable file buffer, which the
// next Load or LoadMany call on the same parser overwrites.
func (p *Parser) LoadMany(path string) (*DocumentStream, error) {
	return p.LoadManyWithFormat(path, WhitespaceDelimited)
}

// LoadManyWithFormat reads path and returns a stream with the selected format.
func (p *Parser) LoadManyWithFormat(path string, format StreamFormat) (*DocumentStream, error) {
	return p.loadMany(path, format, 0)
}

// LoadManyWithBatchSize is LoadMany with an explicit batch window.
func (p *Parser) LoadManyWithBatchSize(path string, batchSize int) (*DocumentStream, error) {
	return p.loadMany(path, WhitespaceDelimited, clampBatchSize(batchSize))
}

// LoadManyWithFormatAndBatchSize combines LoadManyWithFormat and
// LoadManyWithBatchSize.
func (p *Parser) LoadManyWithFormatAndBatchSize(
	path string,
	format StreamFormat,
	batchSize int,
) (*DocumentStream, error) {
	return p.loadMany(path, format, clampBatchSize(batchSize))
}

func (p *Parser) loadMany(
	path string,
	format StreamFormat,
	batchSize int,
) (*DocumentStream, error) {
	input, err := p.loadFile(path)
	if err != nil {
		return nil, err
	}
	return p.parseMany(input[:len(input)-sj.Padding], format, batchSize), nil
}

func (p *Parser) parseMany(b []byte, format StreamFormat, batchSize int) *DocumentStream {
	sh := p.streamShared
	p.streamShared = nil
	if lazyStreamEligible(b, format) {
		if sh == nil {
			sh = &streamShared{}
		}
		return &DocumentStream{
			parser:    p,
			metadata:  newLazyStreamMetadata(b, format),
			shared:    sh,
			batchSize: batchSize,
			lazy:      newStreamLazy(b, format),
			lazyMode:  true,
		}
	}

	if sh == nil {
		sh = &streamShared{}
	}
	var parts streamParts
	indexed := false
	if format == WhitespaceDelimited || format > NewlineDelimited {
		paired, ranges := sh.paired, sh.ranges
		var ok bool
		parts, paired, ranges, ok = splitIndexedContainerStreamForParser(
			b,
			paired,
			p.streamStarts,
			ranges,
			sh.documents,
		)
		if ok {
			sh.paired, sh.ranges = paired, ranges
			sh.documents = parts.documents
			indexed = true
		} else {
			clear(sh.documents[:cap(sh.documents)])
			sh.documents = sh.documents[:0]
			documents, starts := splitWhitespaceDocumentsInto(
				b, sh.documents, p.streamStarts, true,
			)
			documents, starts, truncated, indexes := truncateWhitespaceTail(
				b,
				documents,
				starts,
				p.streamIndexes,
			)
			sh.documents = documents
			sh.paired, sh.ranges = paired, ranges
			parts = streamParts{
				documents:      documents,
				starts:         starts,
				truncatedBytes: truncated,
				indexes:        indexes,
			}
		}
	} else {
		input, _ := removeUTF8BOM(b, len(b))
		parts = streamParts{documents: splitStreamInto(input, format, sh.documents)}
		sh.documents = parts.documents
	}
	if parts.indexes != nil {
		p.streamIndexes = parts.indexes
	}
	p.streamStarts = parts.starts
	utf8Valid := true
	if indexed {
		utf8Valid = sjutf8.Valid(b)
	}
	stream := &DocumentStream{
		parser:         p,
		parts:          parts.documents,
		truncatedBytes: parts.truncatedBytes,
		metadata:       newStreamMetadata(b, format),
		batchSize:      batchSize,
		utf8Valid:      utf8Valid,
	}
	if indexed {
		stream.shared = sh
	} else {
		stream.scratch = sh
	}
	return stream
}

// parseSharedChecked parses one document of an indexed stream using its
// retained paired structural indexes and the document's base offset.
func (p *Parser) parseSharedChecked(
	raw []byte,
	paired []uint32,
	r streamDocRange,
	checkUTF8 bool,
) (Element, error) {
	if err := p.prepareCapacity(len(raw)); err != nil {
		return Element{}, err
	}
	p.invalidateDoc()
	b, n := removeUTF8BOM(raw, len(raw))
	start, end := int(r.start), int(r.end)
	count := end - start
	idx := paired[start:end]
	if checkUTF8 && !sjutf8.Valid(b[:n]) {
		return Element{}, staticError(sjerr.CodeUTF8)
	}
	tape := p.doc.tape[:0]
	if cap(tape) < count+2 {
		tape = make([]uint64, 0, count+2)
	}
	strs := p.doc.strs[:0]
	if cap(strs) < n {
		strs = make([]byte, 0, n)
	}
	bd := domBuilder{
		b: b, n: n, idx: idx, idxLen: count, base: r.base,
		tape: tape, nums: p.doc.nums[:0], strs: strs,
		maxDepth: p.maxNestingDepth(), numberAsString: p.NumberAsString,
	}
	if err := bd.buildValue(); err != nil {
		p.invalidateDoc()
		return Element{}, err
	}
	if bd.pos < bd.idxLen {
		return Element{}, errAt(sjerr.CodeTrailingContent, int64(bd.at(bd.pos)))
	}
	p.doc.setStorage(bd.tape, bd.nums, bd.strs)
	return Element{doc: &p.doc, pos: 0}, nil
}

// parseStreamView parses one lazy-stream document using chunk-relative
// structural indexes. base is the byte offset of raw in the chunk.
func (p *Parser) parseStreamView(
	raw []byte,
	n int,
	idx []uint32,
	base uint32,
) (Element, error) {
	p.invalidateDoc()
	tape := p.doc.tape[:0]
	if cap(tape) < len(idx)+2 {
		tape = make([]uint64, 0, len(idx)+2)
	}
	strs := p.doc.strs[:0]
	if cap(strs) < n {
		strs = make([]byte, 0, n)
	}
	bd := domBuilder{
		b: raw, n: n, idx: idx, idxLen: len(idx), base: base,
		tape: tape, nums: p.doc.nums[:0], strs: strs,
		maxDepth: p.maxNestingDepth(), numberAsString: p.NumberAsString,
	}
	if err := bd.buildValue(); err != nil {
		return Element{}, err
	}
	if bd.pos < bd.idxLen {
		return Element{}, errAt(sjerr.CodeTrailingContent, int64(bd.at(bd.pos)))
	}
	p.doc.setStorage(bd.tape, bd.nums, bd.strs)
	return Element{doc: &p.doc, pos: 0}, nil
}
