package dom

import (
	"io"

	"github.com/sleepingeight/sj"
	"github.com/sleepingeight/sj/internal/sjerr"
	streampkg "github.com/sleepingeight/sj/internal/stream"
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
	metadata       streampkg.Metadata
	batchSize      int
	batchChecked   bool
	shared         *streampkg.Shared
	scratch        *streampkg.Shared
	utf8Valid      bool
	lazy           streampkg.Lazy
	lazyMode       bool
}

// CurrentIndex returns the current document's byte offset in the stream
// input, including a document that failed to parse. Offsets exclude a leading
// BOM and the outer brackets of a CommaDelimitedArray stream. After clean EOF
// it returns the input length, or zero when no document was returned. Before
// the first Next it returns zero.
func (s *DocumentStream) CurrentIndex() int { return s.metadata.CurrentIndex() }

// Source returns the original JSON bytes of the last document returned by
// Next. On a document error it returns the remaining input. The result
// borrows the stream input and must not be modified. Before the first Next it
// returns nil. After clean EOF it is empty, except that a stream that yielded
// no documents returns the whole input.
func (s *DocumentStream) Source() []byte { return s.metadata.Source() }

// TruncatedBytes returns the trailing incomplete bytes omitted from a
// whitespace-delimited stream. Read it after Next returns io.EOF.
func (s *DocumentStream) TruncatedBytes() int { return s.truncatedBytes }

// SizeInBytes returns the input size in bytes, excluding a leading BOM and
// the outer brackets of a CommaDelimitedArray stream. Bytes in the range
// [SizeInBytes-TruncatedBytes, SizeInBytes) were not parsed.
func (s *DocumentStream) SizeInBytes() int { return s.metadata.InputLen() }

// Next parses the next document. It returns io.EOF when the stream is done.
// After a document error, later calls return io.EOF.
func (s *DocumentStream) Next() (Element, error) {
	if s.lazyMode {
		if !s.lazy.Fallback {
			docs := s.lazy.Docs
			next := s.lazy.DocNext
			if uint(next) < uint(len(docs)) {
				return s.parseLazyDoc(docs, next)
			}
		}
		return s.nextLazy()
	}
	if s.batchSize > 0 && !s.batchChecked {
		s.batchChecked = true
		if err := s.parser.prepareCapacity(s.batchSize); err != nil {
			s.metadata.MarkFailed()
			s.next = len(s.parts)
			return Element{}, err
		}
	}
	if s.next >= len(s.parts) {
		s.metadata.Finish()
		s.releaseShared()
		return Element{}, io.EOF
	}
	raw := s.parts[s.next]
	docIndex := s.next
	s.next++
	if s.batchSize > 0 {
		_, n := removeUTF8BOM(raw, len(raw))
		if n > s.batchSize {
			s.metadata.SetPart(raw, true)
			s.next = len(s.parts)
			return Element{}, staticError(sjerr.CodeCapacity)
		}
	}
	var element Element
	var err error
	if s.shared != nil && docIndex < len(s.shared.Ranges) {
		element, err = s.parser.parseSharedChecked(
			raw,
			s.shared.Paired,
			s.shared.Ranges[docIndex],
			!s.utf8Valid,
		)
	} else {
		element, err = s.parser.Parse(raw)
	}
	s.metadata.SetPart(raw, err != nil)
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
	sh.Paired = sh.Paired[:0]
	sh.Ranges = sh.Ranges[:0]
	clear(sh.Documents[:cap(sh.Documents)])
	sh.Documents = sh.Documents[:0]
	clear(sh.FallbackDocs[:cap(sh.FallbackDocs)])
	sh.FallbackDocs = sh.FallbackDocs[:0]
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
			s.metadata.MarkFailed()
			s.lazy.Done = true
			s.releaseShared()
			return Element{}, err
		}
	}
	if s.lazy.Fallback {
		if s.lazy.FallbackNext < len(s.lazy.FallbackDoc) {
			raw := s.lazy.FallbackDoc[s.lazy.FallbackNext]
			s.lazy.FallbackNext++
			if s.batchSize > 0 && len(raw) > s.batchSize &&
				streampkg.EffectiveDocLen(raw) > s.batchSize {
				s.metadata.SetLazyPartSlice(raw, true)
				s.lazy.FallbackNext = len(s.lazy.FallbackDoc)
				return Element{}, staticError(sjerr.CodeCapacity)
			}
			el, err := s.parser.Parse(raw)
			s.metadata.SetLazyPartSlice(raw, err != nil)
			if err != nil {
				s.lazy.FallbackNext = len(s.lazy.FallbackDoc)
			}
			return el, err
		}
		s.metadata.Finish()
		s.releaseShared()
		return Element{}, io.EOF
	}
	if s.lazy.Done {
		s.metadata.Finish()
		s.releaseShared()
		return Element{}, io.EOF
	}
	status := s.lazy.LoadNext(s.shared)
	if s.lazy.Fallback {
		s.truncatedBytes = s.lazy.Truncated
	}
	if status == streampkg.LazyStatusEOF {
		s.metadata.Finish()
		s.releaseShared()
		return Element{}, io.EOF
	}
	return s.Next()
}

func (s *DocumentStream) parseLazyDoc(
	docs []streampkg.LazyDoc,
	next int,
) (Element, error) {
	d := &docs[next]
	s.lazy.DocNext = next + 1
	startAbs := s.lazy.ChunkStart + int(d.StartRel)
	endAbs := s.lazy.ChunkStart + int(d.EndRel)
	raw := s.lazy.Input[startAbs:endAbs]
	if s.batchSize > 0 && len(raw) > s.batchSize &&
		streampkg.EffectiveDocLen(raw) > s.batchSize {
		return s.stopLazyDoc(startAbs, endAbs, staticError(sjerr.CodeCapacity))
	}
	n := len(raw)
	if n > s.parser.capacity {
		if err := s.parser.prepareCapacity(n); err != nil {
			return s.stopLazyDoc(startAbs, endAbs, err)
		}
	}
	if s.lazy.CheckUTF8 && !sjutf8.Valid(raw) {
		s.parser.invalidateDoc()
		return s.stopLazyDoc(startAbs, endAbs, staticError(sjerr.CodeUTF8))
	}
	idx := s.lazy.Paired[int(d.EntryStart):int(d.EntryEnd)]
	el, err := s.parser.parseStreamView(raw, n, idx, d.StartRel)
	s.metadata.SetLazyPart(startAbs, endAbs, err != nil)
	if err != nil {
		s.lazy.Docs = nil
		s.lazy.DocNext = 0
		s.lazy.Done = true
	}
	return el, err
}

func (s *DocumentStream) stopLazyDoc(start, end int, err error) (Element, error) {
	s.metadata.SetLazyPart(start, end, true)
	s.lazy.Docs = nil
	s.lazy.DocNext = 0
	s.lazy.Done = true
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
	return p.parseMany(b, WhitespaceDelimited, streampkg.ClampBatchSize(batchSize))
}

// ParseManyWithFormatAndBatchSize combines ParseManyWithFormat and
// ParseManyWithBatchSize.
func (p *Parser) ParseManyWithFormatAndBatchSize(
	b []byte,
	format StreamFormat,
	batchSize int,
) *DocumentStream {
	return p.parseMany(b, format, streampkg.ClampBatchSize(batchSize))
}

// LoadMany reads path and returns a stream over its whitespace-delimited JSON
// documents. The stream borrows the parser's reusable file buffer for parsing
// and Source; the next Load or LoadMany call on the same parser overwrites it.
func (p *Parser) LoadMany(path string) (*DocumentStream, error) {
	return p.LoadManyWithFormat(path, WhitespaceDelimited)
}

// LoadManyWithFormat reads path and returns a stream with the selected format.
func (p *Parser) LoadManyWithFormat(path string, format StreamFormat) (*DocumentStream, error) {
	return p.loadMany(path, format, 0)
}

// LoadManyWithBatchSize is LoadMany with an explicit batch window.
func (p *Parser) LoadManyWithBatchSize(path string, batchSize int) (*DocumentStream, error) {
	return p.loadMany(path, WhitespaceDelimited, streampkg.ClampBatchSize(batchSize))
}

// LoadManyWithFormatAndBatchSize combines LoadManyWithFormat and
// LoadManyWithBatchSize.
func (p *Parser) LoadManyWithFormatAndBatchSize(
	path string,
	format StreamFormat,
	batchSize int,
) (*DocumentStream, error) {
	return p.loadMany(path, format, streampkg.ClampBatchSize(batchSize))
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
	if streampkg.LazyStreamEligible(b, format) {
		if sh == nil {
			sh = &streampkg.Shared{}
		}
		return &DocumentStream{
			parser:    p,
			metadata:  streampkg.NewLazyMetadata(b, format),
			shared:    sh,
			batchSize: batchSize,
			lazy:      streampkg.NewLazy(b, format),
			lazyMode:  true,
		}
	}

	if sh == nil {
		sh = &streampkg.Shared{}
	}
	var parts streampkg.Parts
	indexed := false
	if format == WhitespaceDelimited || format > NewlineDelimited {
		paired, ranges := sh.Paired, sh.Ranges
		var ok bool
		parts, paired, ranges, ok = streampkg.SplitIndexedContainerStreamForParser(
			b,
			paired,
			p.streamStarts,
			ranges,
			sh.Documents,
		)
		if ok {
			sh.Paired, sh.Ranges = paired, ranges
			sh.Documents = parts.Documents
			indexed = true
		} else {
			clear(sh.Documents[:cap(sh.Documents)])
			sh.Documents = sh.Documents[:0]
			documents, starts := streampkg.SplitWhitespaceDocumentsInto(
				b, sh.Documents, p.streamStarts, true,
			)
			documents, starts, truncated, indexes := streampkg.TruncateWhitespaceTail(
				b,
				documents,
				starts,
				p.streamIndexes,
			)
			sh.Documents = documents
			sh.Paired, sh.Ranges = paired, ranges
			parts = streampkg.Parts{
				Documents:      documents,
				Starts:         starts,
				TruncatedBytes: truncated,
				Indexes:        indexes,
			}
		}
	} else {
		input, _ := removeUTF8BOM(b, len(b))
		parts = streampkg.Parts{Documents: streampkg.SplitStreamInto(input, format, sh.Documents)}
		sh.Documents = parts.Documents
	}
	if parts.Indexes != nil {
		p.streamIndexes = parts.Indexes
	}
	p.streamStarts = parts.Starts
	utf8Valid := true
	if indexed {
		utf8Valid = sjutf8.Valid(b)
	}
	stream := &DocumentStream{
		parser:         p,
		parts:          parts.Documents,
		truncatedBytes: parts.TruncatedBytes,
		metadata:       streampkg.NewMetadata(b, format),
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
	r streampkg.DocRange,
	checkUTF8 bool,
) (Element, error) {
	if err := p.prepareCapacity(len(raw)); err != nil {
		return Element{}, err
	}
	p.invalidateDoc()
	b, n := removeUTF8BOM(raw, len(raw))
	start, end := int(r.Start), int(r.End)
	count := end - start
	idx := paired[start:end]
	if checkUTF8 && !sjutf8.Valid(b[:n]) {
		return Element{}, staticError(sjerr.CodeUTF8)
	}
	if el, handled, err := p.tryArchTapeView(b, n, idx, r.Base); handled {
		if err != nil {
			p.invalidateDoc()
			return Element{}, err
		}
		return el, nil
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
		b: b, n: n, idx: idx, idxLen: count, base: r.Base,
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
	if el, handled, err := p.tryArchTapeView(raw, n, idx, base); handled {
		if err != nil {
			p.invalidateDoc()
			return Element{}, err
		}
		return el, nil
	}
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
