package dom

import (
	"encoding/binary"
	"math"

	streampkg "github.com/sleepingeight/sj/internal/stream"

	"github.com/sleepingeight/sj/internal/number"
	"github.com/sleepingeight/sj/internal/sjerr"
)

const (
	defaultMaxDepth         = 1024
	minDOMCapacity          = 32
	loneScalarMaxLen        = 64
	swarHighs        uint64 = 0x8080808080808080
)

// Parser parses JSON into a DOM tape. It owns reusable scratch storage and
// is not safe for concurrent use. The zero value is ready to use. Parsing or a
// malformed-input failure invalidates elements from earlier parses. Capacity,
// padding, and file I/O failures return before parsing and preserve the
// previous document. Allocate with a positive capacity discards the current
// document.
type Parser struct {
	streamIndexes []uint32
	streamStarts  []int
	indexes       []uint32
	doc           domStore
	fileBuf       []byte
	streamShared  *streampkg.Shared
	capacity      int
	maxCapacity   int
	// MaxDepth limits nesting depth. A nonpositive value selects the default.
	MaxDepth int
	// NumberAsString preserves out-of-range integers as big-integer tokens.
	NumberAsString bool
	spareTape      []uint64
	spareNums      []uint64
	spareStrs      []byte
	asmSess        asmSession
	asmStack       []uint64
	asmEscs        []uint64
	padScratch     [512]byte
}

func (p *Parser) invalidateDoc() {
	p.doc.setStorage(p.doc.tape[:0], p.doc.nums[:0], p.doc.strs[:0])
}

func (p *Parser) maxNestingDepth() int {
	if p.MaxDepth > 0 {
		return p.MaxDepth
	}
	return defaultMaxDepth
}

func isJSONWhitespace(c byte) bool {
	return c == ' ' || c == '\t' || c == '\n' || c == '\r'
}

// isAtomTerminator reports whether c may legally follow a JSON atom.
func isAtomTerminator(c byte) bool {
	switch c {
	case ' ', '\t', '\n', '\r', '{', '}', '[', ']', ',', ':':
		return true
	}
	return false
}

func isPlainStringByte(c byte) bool {
	return c >= 0x20 && c < 0x80 && c != '"' && c != '\\'
}

// isTinyScalarBodyByte reports whether c can appear in a trimmed lone scalar
// token without stage 1 splitting it or rejecting it as a control byte.
func isTinyScalarBodyByte(c byte) bool {
	if c < 0x20 || c >= 0x7f {
		return false
	}
	switch c {
	case ' ', '\t', '\n', '\r', '[', ']', '{', '}', ',', ':', '"', '\\':
		return false
	}
	return true
}

func tinyScalarBodySafe(b []byte) bool {
	for _, c := range b {
		if !isTinyScalarBodyByte(c) {
			return false
		}
	}
	return true
}

// tryParseLoneScalar parses a single scalar token surrounded by JSON
// whitespace without running stage 1. It requires n <= loneScalarMaxLen. Any
// other shape or suspected mismatch returns ok=false so the regular path can
// run. A definite atom or number error returns ok=true with that error.
func (p *Parser) tryParseLoneScalar(b []byte, n int) (Element, bool, error) {
	if n <= 0 || n > loneScalarMaxLen {
		return Element{}, false, nil
	}
	start := 0
	for start < n && b[start] <= ' ' && isJSONWhitespace(b[start]) {
		start++
	}
	if start >= n {
		return Element{}, false, nil
	}
	c := b[start]
	switch c {
	case '-', '0', '1', '2', '3', '4', '5', '6', '7', '8', '9',
		't', 'f', 'n':
	default:
		return Element{}, false, nil
	}
	end := n
	for end > start && b[end-1] <= ' ' && isJSONWhitespace(b[end-1]) {
		end--
	}
	switch c {
	case 't', 'f', 'n':
		tokLen := end - start
		litLen := 4
		code := sjerr.CodeTAtom
		var match bool
		switch c {
		case 't':
			match = tokLen == 4 && b[start+1] == 'r' && b[start+2] == 'u' && b[start+3] == 'e'
		case 'f':
			litLen, code = 5, sjerr.CodeFAtom
			match = tokLen == 5 && b[start+1] == 'a' && b[start+2] == 'l' && b[start+3] == 's' &&
				b[start+4] == 'e'
		default:
			code = sjerr.CodeNAtom
			match = tokLen == 4 && b[start+1] == 'u' && b[start+2] == 'l' && b[start+3] == 'l'
		}
		if !match {
			direct := tokLen <= litLen || !isAtomTerminator(b[start+litLen])
			if direct && tinyScalarBodySafe(b[start:end]) {
				p.indexes = append(p.indexes[:0], uint32(start), uint32(n), uint32(n))
				p.invalidateDoc()
				return Element{}, true, errAt(code, int64(start))
			}
			return Element{}, false, nil
		}
		p.indexes = append(p.indexes[:0], uint32(start), uint32(n), uint32(n))
		var tag uint8
		switch c {
		case 't':
			tag = tagTrue
		case 'f':
			tag = tagFalse
		default:
			tag = tagNull
		}
		tape := p.doc.tape[:0]
		tape = append(tape, tapeCell(tag, 0))
		p.doc.setStorage(tape, p.doc.nums[:0], p.doc.strs[:0])
		return Element{doc: &p.doc, pos: 0}, true, nil
	default:
		numEnd, num, err := number.ParseDOMNumber(b, start, n)
		if err != nil {
			scanEnd, scanCode, scanOffset := number.ScanNumberStatus(b, start, n)
			if scanCode != sjerr.CodeOK {
				if tinyScalarBodySafe(b[start:end]) {
					p.indexes = append(p.indexes[:0], uint32(start), uint32(n), uint32(n))
					p.invalidateDoc()
					return Element{}, true, errAt(scanCode, scanOffset)
				}
				return Element{}, false, nil
			}
			if scanEnd != end {
				return Element{}, false, nil
			}
			code, offset := sjerr.CodeUnexpected, int64(-1)
			if e, ok := err.(*sjerr.Error); ok {
				code, offset = e.Code, e.Offset
			}
			if p.NumberAsString && code == sjerr.CodeBigint {
				p.indexes = append(p.indexes[:0], uint32(start), uint32(n), uint32(n))
				digits := b[start:numEnd]
				strs := p.doc.strs[:0]
				strs = append(strs, 0, 0, 0, 0)
				strs = append(strs, digits...)
				strs = append(strs, 0)
				binary.LittleEndian.PutUint32(strs[:4], uint32(len(digits)))
				tape := p.doc.tape[:0]
				tape = append(tape, tapeCell(tagBigInt, 0))
				p.doc.setStorage(tape, p.doc.nums[:0], strs)
				return Element{doc: &p.doc, pos: 0}, true, nil
			}
			p.indexes = append(p.indexes[:0], uint32(start), uint32(n), uint32(n))
			p.invalidateDoc()
			return Element{}, true, errAt(code, offset)
		}
		if numEnd != end {
			return Element{}, false, nil
		}
		p.indexes = append(p.indexes[:0], uint32(start), uint32(n), uint32(n))
		var bits uint64
		var tag uint8
		switch num.Kind {
		case number.NumInt64:
			bits, tag = uint64(num.I64), tagInt
		case number.NumUint64:
			bits, tag = num.U64, tagUint
		case number.NumFloat64:
			bits, tag = math.Float64bits(num.F64), tagFloat
		default:
			p.invalidateDoc()
			return Element{}, true, errAt(sjerr.CodeNumber, int64(start))
		}
		nums := p.doc.nums[:0]
		nums = append(nums, bits)
		tape := p.doc.tape[:0]
		tape = append(tape, tapeCell(tag, 0))
		p.doc.setStorage(tape, nums, p.doc.strs[:0])
		return Element{doc: &p.doc, pos: 0}, true, nil
	}
}
