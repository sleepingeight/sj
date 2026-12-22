package ondemand

import (
	"io"

	"github.com/sleepingeight/sj"
	"github.com/sleepingeight/sj/internal/sjerr"
	"github.com/sleepingeight/sj/internal/stage1"
	streampkg "github.com/sleepingeight/sj/internal/stream"
	sjutf8 "github.com/sleepingeight/sj/internal/utf8"
)

// DocumentStream reads consecutive JSON documents from one byte slice.
// IterateMany copies the input into padded storage for parsing, while LoadMany
// borrows the parser's reusable file buffer; Source borrows and reports slices
// of the original input. Documents returned by Next reuse one document and
// its iterator state, so a document and its values stay valid only until the
// next call to Next or to the parser. The zero value is an empty stream.
type DocumentStream struct {
	parser         *Parser
	parts          [][]byte
	sources        [][]byte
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
	input          []byte
	padded         []byte
	indexes        []uint32
	streamErr      error
	errOffset      int
	doc            documentState
	// docActive marks a document handed to the caller whose iterator state
	// must be checked before the stream moves on, as C++ next_document does.
	docActive bool
	// stopped marks a stream that reported a document error and is done.
	stopped bool
	// deferredErr is reported on the call after the document that caused it,
	// as C++ next_document reports the previous document's failure.
	deferredErr error
}

// CurrentIndex returns the current document's byte offset in the stream input,
// including a document that failed to parse. Offsets exclude a leading BOM and
// the outer brackets of a CommaDelimitedArray stream. After clean EOF it
// returns the input length, or zero when no document was returned. Before the
// first Next it returns zero.
func (s *DocumentStream) CurrentIndex() int { return s.metadata.CurrentIndex() }

// Source returns the original JSON bytes of the last document returned by
// Next. On a document error it returns the remaining input. The result borrows
// the stream input and must not be modified. Before the first Next it returns
// nil. After clean EOF it is empty, except that a stream that yielded no
// documents returns the whole input.
func (s *DocumentStream) Source() []byte { return s.metadata.Source() }

// TruncatedBytes returns the trailing incomplete bytes omitted from a
// whitespace-delimited stream. Read it after Next returns io.EOF.
func (s *DocumentStream) TruncatedBytes() int { return s.truncatedBytes }

// SizeInBytes returns the input size in bytes, excluding a leading BOM and the
// outer brackets of a CommaDelimitedArray stream. Bytes in the range
// [SizeInBytes-TruncatedBytes, SizeInBytes) were not parsed.
func (s *DocumentStream) SizeInBytes() int { return s.metadata.InputLen() }

// Next parses the next document. It returns io.EOF when the stream is done.
// After a document error, later calls return io.EOF.
func (s *DocumentStream) Next() (*Document, error) {
	if s.docActive {
		s.docActive = false
		it := &s.doc.it
		if !it.isAlive() || it.err != sjerr.CodeOK {
			code := it.err
			if code == sjerr.CodeOK {
				code = sjerr.CodeTape
			}
			s.stopped = true
			s.metadata.MarkFailed()
			return nil, errAt(code, it.errOff)
		}
	}
	if s.deferredErr != nil {
		err := s.deferredErr
		s.deferredErr = nil
		s.stopped = true
		s.metadata.MarkFailed()
		return nil, err
	}
	if s.stopped {
		s.metadata.Finish()
		s.releaseShared()
		return nil, io.EOF
	}
	if s.lazyMode {
		if !s.lazy.Fallback {
			docs := s.lazy.Docs
			next := s.lazy.DocNext
			if uint(next) < uint(len(docs)) {
				doc, err := s.parseLazyDoc(docs, next)
				s.docActive = err == nil
				return doc, err
			}
		}
		return s.nextLazy()
	}
	if s.batchSize > 0 && !s.batchChecked {
		s.batchChecked = true
		if err := s.parser.prepareCapacity(s.batchSize); err != nil {
			s.metadata.MarkFailed()
			s.next = len(s.parts)
			return nil, err
		}
	}
	if s.next >= len(s.parts) {
		if s.streamErr != nil {
			err := publicError(s.streamErr)
			s.streamErr = nil
			s.metadata.SetFailedAt(s.errOffset)
			return nil, err
		}
		s.metadata.Finish()
		s.releaseShared()
		return nil, io.EOF
	}
	raw := s.parts[s.next]
	docIndex := s.next
	s.next++
	rawLen := len(raw)
	offset := cap(s.input) - cap(raw)
	paddedDoc := s.padded[offset : offset+rawLen+sj.Padding]
	var err error
	if s.shared != nil && docIndex < len(s.shared.Ranges) {
		err = s.parser.parseSharedPaddedInto(
			&s.doc.doc, &s.doc.it, paddedDoc,
			s.shared.Paired, s.shared.Ranges[docIndex], !s.utf8Valid,
		)
	} else {
		b, n := removeUTF8BOM(paddedDoc, rawLen)
		if capErr := s.parser.prepareCapacity(n); capErr != nil {
			err = capErr
		} else {
			var idx []uint32
			idx, err = s.parser.scanPaddedInto(b, n, &s.doc.doc, &s.doc.it, s.indexes, false)
			storeIndexSlice(&s.indexes, idx)
			if err != nil && sj.CodeOf(err) == sj.CodeUTF8 {
				// Rescan without UTF-8 validation: C++ hands the document
				// out and its accessors report the encoding error.
				if idx2, _, err2 := stage1.ScanIndexesWithOptions(
					b, n, idx[:0], stage1.ScanOptions{PadScratch: &s.parser.padScratch},
				); err2 == nil {
					md := min(s.parser.MaxNestingDepth(), int(depthMask))
					s.doc.it.reset(b, n, idx2, uint32(md))
					setDocumentRoot(&s.doc.doc, &s.doc.it)
					s.doc.it.err = sjerr.CodeUTF8
					s.doc.it.errOff = -1
					storeIndexSlice(&s.indexes, idx2)
					err = nil
				}
			}
		}
	}
	src := raw
	if i := s.next - 1; i < len(s.sources) {
		src = s.sources[i]
	}
	if err != nil && sj.CodeOf(err) == sj.CodeUTF8 && s.doc.it.b != nil {
		// C++ hands the document out and lets its accessors report UTF-8.
		s.doc.it.err = sjerr.CodeUTF8
		s.doc.it.errOff = -1
		err = nil
	}
	if err == nil {
		// Every document of a stream is a view into a larger input.
		s.doc.it.streaming = true
	}
	if err == nil && s.doc.it.streamRootUnclosed() {
		s.deferredErr = errAt(sjerr.CodeIncompleteArrayOrObject, int64(s.doc.it.n))
	}
	s.metadata.SetPart(src, err != nil)
	if err != nil {
		s.next = len(s.parts)
		return nil, err
	}
	s.docActive = true
	return &s.doc.doc, nil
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
	clear(sh.ChunkDocs[:cap(sh.ChunkDocs)])
	sh.ChunkDocs = sh.ChunkDocs[:0]
	if s.parser.streamShared == nil {
		s.parser.streamShared = sh
	}
	s.shared = nil
	s.scratch = nil
}

func (s *DocumentStream) nextLazy() (*Document, error) {
	if s.batchSize > 0 && !s.batchChecked {
		s.batchChecked = true
		if err := s.parser.prepareCapacity(s.batchSize); err != nil {
			s.metadata.MarkFailed()
			s.lazy.Done = true
			s.releaseShared()
			return nil, err
		}
	}
	if s.lazy.Fallback {
		if s.lazy.FallbackNext < len(s.lazy.FallbackDoc) {
			raw := s.lazy.FallbackDoc[s.lazy.FallbackNext]
			s.lazy.FallbackNext++
			rawLen := len(raw)
			startAbs := cap(s.lazy.Input) - cap(raw)
			if s.batchSize > 0 && rawLen > s.batchSize &&
				streampkg.EffectiveDocLen(raw) > s.batchSize {
				s.metadata.SetLazyPart(startAbs, startAbs+rawLen, true)
				s.lazy.FallbackNext = len(s.lazy.FallbackDoc)
				return nil, staticError(sjerr.CodeCapacity)
			}
			paddedDoc := s.padded[startAbs : startAbs+rawLen+sj.Padding]
			b, n := removeUTF8BOM(paddedDoc, rawLen)
			if err := s.parser.prepareCapacity(n); err != nil {
				s.metadata.SetLazyPart(startAbs, startAbs+rawLen, true)
				s.lazy.FallbackNext = len(s.lazy.FallbackDoc)
				return nil, err
			}
			idx, err := s.parser.scanPaddedInto(
				b, n, &s.doc.doc, &s.doc.it, s.indexes, false,
			)
			storeIndexSlice(&s.indexes, idx)
			s.metadata.SetLazyPart(startAbs, startAbs+rawLen, err != nil)
			if err != nil {
				s.lazy.FallbackNext = len(s.lazy.FallbackDoc)
				return nil, err
			}
			s.docActive = true
			return &s.doc.doc, nil
		}
		s.metadata.Finish()
		s.releaseShared()
		return nil, io.EOF
	}
	if s.lazy.Done {
		s.metadata.Finish()
		s.releaseShared()
		return nil, io.EOF
	}
	status := s.lazy.LoadNext(s.shared)
	if s.lazy.Fallback {
		s.truncatedBytes = s.lazy.Truncated
	}
	if status == streampkg.LazyStatusEOF {
		s.metadata.Finish()
		s.releaseShared()
		return nil, io.EOF
	}
	return s.Next()
}

func (s *DocumentStream) parseLazyDoc(
	docs []streampkg.LazyDoc,
	next int,
) (*Document, error) {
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
	b := s.padded[startAbs : endAbs+sj.Padding]
	idx := s.lazy.Paired[int(d.EntryStart):int(d.EntryEnd)]
	md := min(s.parser.MaxNestingDepth(), int(depthMask))
	s.doc.it.resetView(b, n, idx, d.StartRel, uint32(md))
	if s.lazy.CheckUTF8 && !sjutf8.Valid(raw) {
		// C++ still hands the document out; its accessors report the error.
		s.doc.it.err = sjerr.CodeUTF8
		s.doc.it.errOff = -1
	}
	setDocumentRoot(&s.doc.doc, &s.doc.it)
	if s.doc.it.streamRootUnclosed() {
		s.deferredErr = errAt(sjerr.CodeIncompleteArrayOrObject, int64(s.doc.it.n))
	}
	s.metadata.SetLazyPart(startAbs, endAbs, false)
	return &s.doc.doc, nil
}

// streamRootUnclosed reports whether a stream document ends inside its root
// container. Stream documents skip the padded root guards, so the bracket
// walk is the only completeness check.
func (it *iterator) streamRootUnclosed() bool {
	if it.idxLen == 0 || it.allowIncomplete {
		return false
	}
	switch it.byteAt(0) {
	case '[', '{':
		if c := it.byteAt(it.idxLen - 1); c == ']' || c == '}' {
			return false
		}
		return it.arrayUnclosed(0)
	}
	return false
}

func (s *DocumentStream) stopLazyDoc(start, end int, err error) (*Document, error) {
	s.metadata.SetLazyPart(start, end, true)
	s.lazy.Docs = nil
	s.lazy.DocNext = 0
	s.lazy.Done = true
	return nil, err
}

// parseSharedPaddedInto parses one indexed stream document in place from the
// stream's padded input copy using the retained paired structural indexes and
// document base offset.
func (p *Parser) parseSharedPaddedInto(
	doc *Document,
	it *iterator,
	padded []byte,
	paired []uint32,
	r streampkg.DocRange,
	checkUTF8 bool,
) error {
	b, n := removeUTF8BOM(padded, len(padded)-sj.Padding)
	if err := p.prepareCapacity(n); err != nil {
		return err
	}
	start, end := int(r.Start), int(r.End)
	if start < 0 || end > len(paired) || start > end {
		return staticError(sjerr.CodeTape)
	}
	if checkUTF8 && !sjutf8.Valid(b[:n]) {
		return staticError(sjerr.CodeUTF8)
	}
	md := min(p.MaxNestingDepth(), int(depthMask))
	it.resetView(b, n, paired[start:end], r.Base, uint32(md))
	setDocumentRoot(doc, it)
	return nil
}

// IterateMany returns a stream over consecutive whitespace-delimited JSON
// documents in b. The stream copies input bytes into parser-independent padded
// storage so b may be reused after the call. Each call to Next reuses one
// document.
func (p *Parser) IterateMany(b []byte) *DocumentStream {
	return p.iterateMany(b, WhitespaceDelimited, 0)
}

// IterateManyWithFormat returns a stream over consecutive JSON documents in b
// using the selected stream format.
func (p *Parser) IterateManyWithFormat(b []byte, format StreamFormat) *DocumentStream {
	return p.iterateMany(b, format, 0)
}

// IterateManyWithBatchSize is IterateMany with an explicit batch window. The
// window is clamped up to MinimalBatchSize. The parser prepares capacity for
// it on the first Next, and a document larger than the window reports
// CodeCapacity when iteration reaches it.
func (p *Parser) IterateManyWithBatchSize(b []byte, batchSize int) *DocumentStream {
	return p.iterateMany(b, WhitespaceDelimited, streampkg.ClampBatchSize(batchSize))
}

// IterateManyWithFormatAndBatchSize combines IterateManyWithFormat and
// IterateManyWithBatchSize.
func (p *Parser) IterateManyWithFormatAndBatchSize(
	b []byte,
	format StreamFormat,
	batchSize int,
) *DocumentStream {
	return p.iterateMany(b, format, streampkg.ClampBatchSize(batchSize))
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
	return p.iterateManyPadded(
		input[:len(input)-sj.Padding], input, format, batchSize,
	), nil
}

func (p *Parser) iterateMany(b []byte, format StreamFormat, batchSize int) *DocumentStream {
	var padded []byte
	if len(b) > 0 {
		padded, _ = padInputContent(nil, b)
	}
	return p.iterateManyPadded(b, padded, format, batchSize)
}

func (p *Parser) iterateManyPadded(
	b, padded []byte,
	format StreamFormat,
	batchSize int,
) *DocumentStream {
	sh := p.streamShared
	p.streamShared = nil
	if streampkg.LazyStreamEligible(b, format) {
		if sh == nil {
			sh = &streampkg.Shared{}
		}
		stream := &DocumentStream{
			parser:    p,
			metadata:  streampkg.NewLazyMetadata(b, format),
			shared:    sh,
			batchSize: batchSize,
			input:     b,
			padded:    padded,
			lazy:      streampkg.NewLazy(padded[:len(b)], format),
			lazyMode:  true,
		}
		stream.doc.doc.v = Value{it: &stream.doc.it, start: 0, depth: 1}
		return stream
	}
	if sh == nil {
		sh = &streampkg.Shared{}
	}
	if streampkg.IndexedFastPath(format, batchSize, len(b)) {
		paired, ranges := sh.Paired, sh.Ranges
		if parts, paired, ranges, ok := streampkg.SplitIndexedContainerStreamForParser(
			b, paired, p.streamStarts, ranges, sh.Documents,
		); ok {
			sh.Paired, sh.Ranges, sh.Documents = paired, ranges, parts.Documents
			p.streamStarts = parts.Starts
			stream := &DocumentStream{
				parser:    p,
				parts:     parts.Documents,
				sources:   parts.Sources,
				metadata:  streampkg.NewMetadata(b, format),
				batchSize: batchSize,
				utf8Valid: sjutf8.Valid(b),
				shared:    sh,
				input:     b,
				padded:    padded,
			}
			return stream
		}
	}
	parts := streampkg.SplitBatchesInto(
		b, format, batchSize, sh.Documents, sh.Sources, p.streamStarts, p.streamIndexes,
	)
	sh.Documents = parts.Documents
	sh.Sources = parts.Sources
	sh.Paired, sh.Ranges = sh.Paired[:0], sh.Ranges[:0]
	p.streamStarts = parts.Starts
	if parts.Indexes != nil {
		p.streamIndexes = parts.Indexes
	}
	if parts.FramingFailed {
		parts.Err = staticError(sjerr.CodeTape)
	}
	stream := &DocumentStream{
		parser:         p,
		parts:          parts.Documents,
		truncatedBytes: parts.TruncatedBytes,
		metadata:       streampkg.NewMetadata(b, format),
		batchSize:      batchSize,
		input:          b,
		padded:         padded,
		utf8Valid:      true,
		streamErr:      parts.Err,
		errOffset:      parts.ErrOffset,
	}
	stream.scratch = sh
	return stream
}
