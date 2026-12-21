package dom

// Fused single-pass parser for tiny plain ASCII DOM documents. It covers
// common small shapes without the stage-1 scan and tape-builder second pass.
// Anything unusual or malformed returns false so the regular path can keep
// error codes, offsets, and edge cases unchanged.

import (
	"encoding/binary"
	"math/bits"

	"github.com/sleepingeight/sj/internal/number"
	"github.com/sleepingeight/sj/internal/sjerr"
	"github.com/sleepingeight/sj/internal/stage1"
	sjstrings "github.com/sleepingeight/sj/internal/strings"
)

const tinyFusedMaxLen = 128

// appendPlainDOMStringGrow is the cold growth path for appendPlainDOMString.
//
//go:noinline
func appendPlainDOMStringGrow(buf []byte, body []byte) []byte {
	l := len(body)
	buf = binary.LittleEndian.AppendUint32(buf, uint32(l))
	buf = append(buf, body...)
	return append(buf, 0)
}

// appendPlainDOMStringShort appends a short plain string cell. The caller
// must ensure buf has room for len(body)+5 bytes.
func appendPlainDOMStringShort(buf []byte, body []byte) []byte {
	l := len(body)
	off := len(buf)
	buf = buf[:off+l+5]
	binary.LittleEndian.PutUint32(buf[off:], uint32(l))
	copy(buf[off+4:off+4+l], body)
	buf[off+4+l] = 0
	return buf
}

// appendPlainDOMString appends a length-prefixed, NUL-terminated string cell
// for a plain ASCII body to buf, matching the tiny parser string storage.
func appendPlainDOMString(buf []byte, body []byte) []byte {
	l := len(body)
	off := len(buf)
	if cap(buf)-off < l+5 {
		return appendPlainDOMStringGrow(buf, body)
	}
	buf = buf[:off+l+5]
	binary.LittleEndian.PutUint32(buf[off:], uint32(l))
	copy(buf[off+4:off+4+l], body)
	buf[off+4+l] = 0
	return buf
}

type tinyParser struct {
	b        []byte
	n        int
	idx      []uint32
	tape     []uint64
	nums     []uint64
	strs     []byte
	pos      int
	depth    int
	maxDepth int
	useDoc   bool
	short    bool
}

// tryParseEmptyContainer parses a document consisting only of an empty array
// or empty object, ignoring surrounding JSON whitespace. It keeps the tape
// layout of the fused tiny parser and falls back for every other shape.
func (p *Parser) tryParseEmptyContainer(b []byte, n int) (Element, bool) {
	p.invalidateDoc()
	start := 0
	for start < n && b[start] <= ' ' && isJSONWhitespace(b[start]) {
		start++
	}
	end := n
	for end > start && b[end-1] <= ' ' && isJSONWhitespace(b[end-1]) {
		end--
	}
	if end-start != 2 {
		return Element{}, false
	}
	var startTag, endTag uint8
	var endPayload uint64
	switch b[start] {
	case '[':
		if b[start+1] != ']' {
			return Element{}, false
		}
		startTag, endTag = tagArrayStart, tagArrayEnd
		endPayload = 1 << 32
	case '{':
		if b[start+1] != '}' {
			return Element{}, false
		}
		startTag, endTag = tagObjectStart, tagObjectEnd
	default:
		return Element{}, false
	}
	p.indexes = append(p.indexes[:0], uint32(start), uint32(start+1), uint32(n), uint32(n))
	tape := p.doc.tape[:0]
	if cap(tape) < 2 {
		tape = make([]uint64, 0, 2)
	}
	tape = append(tape, uint64(startTag)<<tapeTagShift|uint64(len(tape)+2))
	tape = append(tape, uint64(endTag)<<tapeTagShift|endPayload)
	p.doc.setStorage(tape, p.doc.nums[:0], p.doc.strs[:0])
	return Element{doc: &p.doc, pos: 0}, true
}

// tryParsePlainRootString parses a root plain ASCII string surrounded by
// optional trailing JSON whitespace without running the tiny parser setup.
// Escaped, non-ASCII, control, unclosed, or trailing-content inputs return
// false so the regular paths keep their exact behavior.
func (p *Parser) tryParsePlainRootString(b []byte, n int) (Element, bool) {
	p.invalidateDoc()
	if n < 2 || b[0] != '"' {
		return Element{}, false
	}
	end := n
	for end > 1 && b[end-1] <= ' ' && isJSONWhitespace(b[end-1]) {
		end--
	}
	if end < 2 || b[end-1] != '"' {
		return Element{}, false
	}
	body := b[1 : end-1]
	i := 0
	for i+8 <= len(body) {
		w := binary.LittleEndian.Uint64(body[i:])
		if stage1.HasEscapeWord(w)|(w&swarHighs) != 0 {
			return Element{}, false
		}
		i += 8
	}
	for ; i < len(body); i++ {
		if !isPlainStringByte(body[i]) {
			return Element{}, false
		}
	}
	idx := p.indexes[:0]
	idx = append(idx, uint32(0), uint32(end-1), uint32(n), uint32(n))
	p.indexes = idx
	strs := appendPlainDOMString(p.doc.strs[:0], body)
	tape := p.doc.tape[:0]
	tape = append(tape, uint64(tagString)<<tapeTagShift)
	p.doc.setStorage(tape, p.doc.nums[:0], strs)
	return Element{doc: &p.doc, pos: 0}, true
}

// tryParseFlatObjectFast parses a compact root object with no whitespace,
// plain ASCII keys and strings, short integer values, and exact atoms. Any
// other shape or malformed input returns false so the regular tiny parser
// produces the exact error. The tape, indexes, and string arena match the
// regular tiny parser layout.
func (tp *tinyParser) tryParseFlatObjectFast() (parsed, incomplete bool) {
	b := tp.b
	n := tp.n
	if n < 1 || b[0] != '{' {
		return false, false
	}
	tp.idx = append(tp.idx, 0)
	at := len(tp.tape)
	tp.tape = append(tp.tape, uint64(tagObjectStart)<<tapeTagShift)
	pos := 1
	count := uint64(0)
	if pos >= n {
		return false, true
	}
	if b[pos] == '}' {
		tp.idx = append(tp.idx, uint32(pos))
		pos++
		if pos != n {
			return false, false
		}
		goto closed
	}
	for {
		if pos >= n {
			return false, true
		}
		if b[pos] != '"' {
			return false, false
		}
		tp.idx = append(tp.idx, uint32(pos))
		pos++
		keyStart := pos
		for {
			if pos >= n {
				return false, false
			}
			c := b[pos]
			if c == '"' {
				break
			}
			if c == '\\' || c < 0x20 || c >= 0x80 {
				return false, false
			}
			pos++
		}
		tp.idx = append(tp.idx, uint32(pos))
		off := len(tp.strs)
		body := b[keyStart:pos]
		if len(body) <= 8 {
			if cap(tp.strs)-off < len(body)+5 {
				return false, false
			}
			tp.strs = appendPlainDOMStringShort(tp.strs, body)
		} else {
			tp.strs = appendPlainDOMString(tp.strs, body)
		}
		tp.tape = append(tp.tape, uint64(tagString)<<tapeTagShift|uint64(off))
		pos++
		if pos >= n {
			return false, true
		}
		if b[pos] != ':' {
			return false, false
		}
		tp.idx = append(tp.idx, uint32(pos))
		pos++
		if pos >= n {
			return false, true
		}
		switch c := b[pos]; {
		case c == '"':
			tp.idx = append(tp.idx, uint32(pos))
			pos++
			valStart := pos
			for {
				if pos >= n {
					return false, false
				}
				d := b[pos]
				if d == '"' {
					break
				}
				if d == '\\' || d < 0x20 || d >= 0x80 {
					return false, false
				}
				pos++
			}
			tp.idx = append(tp.idx, uint32(pos))
			off := len(tp.strs)
			body := b[valStart:pos]
			if len(body) <= 8 {
				if cap(tp.strs)-off < len(body)+5 {
					return false, false
				}
				tp.strs = appendPlainDOMStringShort(tp.strs, body)
			} else {
				tp.strs = appendPlainDOMString(tp.strs, body)
			}
			tp.tape = append(tp.tape, uint64(tagString)<<tapeTagShift|uint64(off))
			pos++
		case c == '-' || (c >= '0' && c <= '9'):
			start := pos
			j := pos
			neg := false
			if b[j] == '-' {
				neg = true
				j++
			}
			if j >= n || b[j] < '0' || b[j] > '9' {
				return false, false
			}
			var mag uint64
			if b[j] == '0' {
				j++
				if j < n && b[j] >= '0' && b[j] <= '9' {
					return false, false
				}
			} else {
				mag = uint64(b[j] - '0')
				j++
				digits := 1
				for j < n {
					d := b[j]
					if d < '0' || d > '9' {
						break
					}
					if digits >= 18 {
						return false, false
					}
					mag = mag*10 + uint64(d-'0')
					digits++
					j++
				}
			}
			if j < n {
				d := b[j]
				if d == '.' || d == 'e' || d == 'E' || !number.NumberTerminators[d] {
					return false, false
				}
			}
			tp.idx = append(tp.idx, uint32(start))
			var i64 int64
			if neg {
				i64 = -int64(mag)
			} else {
				i64 = int64(mag)
			}
			tp.nums = append(tp.nums, uint64(i64))
			tp.tape = append(tp.tape, uint64(tagInt)<<tapeTagShift|uint64(len(tp.nums)-1))
			pos = j
		case c == 't' || c == 'f' || c == 'n':
			start := pos
			var tag uint8
			var end int
			switch c {
			case 't':
				if start+4 > n || binary.LittleEndian.Uint32(b[start:]) != 0x65757274 {
					return false, false
				}
				tag, end = tagTrue, start+4
			case 'f':
				if start+5 > n || binary.LittleEndian.Uint32(b[start:]) != 0x736c6166 ||
					b[start+4] != 'e' {
					return false, false
				}
				tag, end = tagFalse, start+5
			default:
				if start+4 > n || binary.LittleEndian.Uint32(b[start:]) != 0x6c6c756e {
					return false, false
				}
				tag, end = tagNull, start+4
			}
			if end < n && !isAtomTerminator(b[end]) {
				return false, false
			}
			tp.idx = append(tp.idx, uint32(start))
			tp.tape = append(tp.tape, uint64(tag)<<tapeTagShift)
			pos = end
		default:
			return false, false
		}
		count++
		if pos >= n {
			return false, true
		}
		switch b[pos] {
		case ',':
			tp.idx = append(tp.idx, uint32(pos))
			pos++
			if pos >= n {
				return false, true
			}
			if b[pos] == '}' {
				return false, false
			}
		case '}':
			tp.idx = append(tp.idx, uint32(pos))
			pos++
			if pos != n {
				return false, false
			}
			goto closed
		default:
			return false, false
		}
	}
closed:
	tp.tape[at] = containerStartCell(tagObjectStart, int(count), len(tp.tape)+1)
	tp.tape = append(tp.tape, objectEndCell(at))
	tp.idx = append(tp.idx, uint32(n), uint32(n))
	return true, false
}

// tryParseTinyDOM attempts the fused tiny parser for b[:n].
func (p *Parser) tryParseTinyDOM(b []byte, n int) (Element, bool, error) {
	p.invalidateDoc()
	if n <= 0 || n > tinyFusedMaxLen {
		return Element{}, false, nil
	}
	// Only attempt the fused parser for a root string or container whose
	// outer delimiters match. Scalar roots use tryParseLoneScalar, and
	// obviously truncated containers fall straight to the regular path.
	start := 0
	for start < n && b[start] <= ' ' && isJSONWhitespace(b[start]) {
		start++
	}
	if start >= n {
		return Element{}, false, nil
	}
	switch b[start] {
	case '"':
		end := n - 1
		for end > start && b[end] <= ' ' && isJSONWhitespace(b[end]) {
			end--
		}
		if b[end] != '"' {
			return Element{}, false, nil
		}
	case '[':
	case '{':
	default:
		return Element{}, false, nil
	}
	needTape := 2*n + 4
	needNums := n
	needStrs := 2*n + 16
	var tp tinyParser
	tp.b = b
	tp.n = n
	tp.idx = p.indexes[:0]
	tp.maxDepth = p.maxNestingDepth()
	tp.pos = 0
	tp.depth = 0
	tp.short = false
	if cap(p.doc.tape) >= needTape && cap(p.doc.nums) >= needNums &&
		cap(p.doc.strs) >= needStrs {
		tp.useDoc = true
		tp.tape = p.doc.tape[:0]
		tp.nums = p.doc.nums[:0]
		tp.strs = p.doc.strs[:0]
	} else {
		tp.useDoc = false
		tp.tape = p.spareTape[:0]
		if cap(tp.tape) < needTape {
			tp.tape = make([]uint64, 0, needTape)
		}
		tp.nums = p.spareNums[:0]
		if cap(tp.nums) < needNums {
			tp.nums = make([]uint64, 0, needNums)
		}
		tp.strs = p.spareStrs[:0]
		if cap(tp.strs) < needStrs {
			tp.strs = make([]byte, 0, needStrs)
		}
	}
	parsed := false
	fastIncomplete := false
	if tp.n > 0 && tp.b[0] == '{' {
		ok, incomplete := tp.tryParseFlatObjectFast()
		switch {
		case ok:
			parsed = true
		case incomplete:
			fastIncomplete = true
		default:
			tp.idx = tp.idx[:0]
			tp.tape = tp.tape[:0]
			tp.nums = tp.nums[:0]
			tp.strs = tp.strs[:0]
			tp.pos = 0
			tp.depth = 0
			tp.short = false
		}
	}
	if fastIncomplete {
		p.indexes = tp.idx
		if !tp.useDoc {
			p.spareTape, p.spareNums, p.spareStrs = tp.tape[:0], tp.nums[:0], tp.strs[:0]
		}
		return Element{}, true, errAt(sjerr.CodeIncompleteArrayOrObject, int64(n))
	}
	if !parsed && !tp.parseDocument() {
		p.indexes = tp.idx
		if !tp.useDoc {
			p.spareTape, p.spareNums, p.spareStrs = tp.tape[:0], tp.nums[:0], tp.strs[:0]
		}
		if tp.short {
			return Element{}, true, errAt(sjerr.CodeIncompleteArrayOrObject, int64(n))
		}
		return Element{}, false, nil
	}
	p.indexes = tp.idx
	p.doc.setStorage(tp.tape, tp.nums, tp.strs)
	if !tp.useDoc {
		p.spareTape, p.spareNums, p.spareStrs = nil, nil, nil
	}
	return Element{doc: &p.doc, pos: 0}, true, nil
}

func (tp *tinyParser) incomplete() bool {
	tp.short = true
	return false
}

func (tp *tinyParser) skipWS() {
	for tp.pos < tp.n {
		c := tp.b[tp.pos]
		if c > ' ' {
			return
		}
		if c != ' ' && c != '\t' && c != '\n' && c != '\r' {
			return
		}
		tp.pos++
	}
}

func (tp *tinyParser) parseDocument() bool {
	tp.skipWS()
	if !tp.parseValue() {
		return false
	}
	tp.skipWS()
	if tp.pos != tp.n {
		return false
	}
	tp.idx = append(tp.idx, uint32(tp.n), uint32(tp.n))
	return true
}

func (tp *tinyParser) parseValue() bool {
	if tp.pos >= tp.n {
		return false
	}
	switch c := tp.b[tp.pos]; {
	case c == '"':
		return tp.parseStringCell()
	case c == '{':
		return tp.parseObject()
	case c == '[':
		return tp.parseArray()
	case c == 't' || c == 'f' || c == 'n':
		return tp.parseAtomCell()
	case c == '-' || (c >= '0' && c <= '9'):
		return tp.parseNumberCell()
	default:
		return false
	}
}

func (tp *tinyParser) parseStringCell() bool {
	start := tp.pos
	b := tp.b
	n := tp.n
	tp.idx = append(tp.idx, uint32(start))
	j := start + 1
	for j+8 <= n {
		w := binary.LittleEndian.Uint64(b[j : j+8])
		bad := stage1.HasEscapeWord(w) | (w & swarHighs)
		if bad != 0 {
			off := bits.TrailingZeros64(bad) >> 3
			switch b[j+int(off)] {
			case '"':
				j += int(off)
				goto found
			case '\\':
				return tp.parseEscapedStringCell(start)
			default:
				return false
			}
		}
		j += 8
	}
	for j < n {
		c := b[j]
		if c == '"' {
			goto found
		}
		if c == '\\' {
			return tp.parseEscapedStringCell(start)
		}
		if c < 0x20 || c >= 0x80 {
			return false
		}
		j++
	}
	return false
found:
	end := j
	tp.idx = append(tp.idx, uint32(end))
	off := len(tp.strs)
	l := end - start - 1
	if cap(tp.strs)-off >= l+5 {
		tp.strs = tp.strs[:off+l+5]
		binary.LittleEndian.PutUint32(tp.strs[off:], uint32(l))
		copy(tp.strs[off+4:off+4+l], b[start+1:end])
		tp.strs[off+4+l] = 0
	} else {
		tp.strs = append(tp.strs, 0, 0, 0, 0)
		tp.strs = append(tp.strs, b[start+1:end]...)
		tp.strs = append(tp.strs, 0)
		binary.LittleEndian.PutUint32(tp.strs[off:], uint32(l))
	}
	tp.tape = append(tp.tape, uint64(tagString)<<tapeTagShift|uint64(off))
	tp.pos = end + 1
	return true
}

func (tp *tinyParser) parseEscapedStringCell(start int) bool {
	n := tp.n
	j := start + 1
	for j < n {
		c := tp.b[j]
		if c == '\\' {
			if j+1 >= n {
				return false
			}
			if tp.b[j+1] == 'u' {
				if j+6 > n {
					return false
				}
				j += 6
				for j+6 <= n && tp.b[j] == '\\' && tp.b[j+1] == 'u' {
					j += 6
				}
				continue
			}
			j += 2
			continue
		}
		if c == '"' {
			return tp.decodeEscapedStringCell(start, j)
		}
		if c < 0x20 || c >= 0x80 {
			return false
		}
		j++
	}
	return false
}

func (tp *tinyParser) decodeEscapedStringCell(start, end int) bool {
	tp.idx = append(tp.idx, uint32(end))
	off := len(tp.strs)
	tp.strs = append(tp.strs, 0, 0, 0, 0)
	var err error
	tp.strs, err = sjstrings.UnescapeString(tp.b, start, end+1, tp.strs)
	if err != nil {
		return false
	}
	tp.strs = append(tp.strs, 0)
	l := len(tp.strs) - off - 5
	binary.LittleEndian.PutUint32(tp.strs[off:], uint32(l))
	tp.tape = append(tp.tape, uint64(tagString)<<tapeTagShift|uint64(off))
	tp.pos = end + 1
	return true
}

func (tp *tinyParser) parseAtomCell() bool {
	start := tp.pos
	c := tp.b[start]
	var tag uint8
	var end int
	switch c {
	case 't':
		if start+4 > tp.n || binary.LittleEndian.Uint32(tp.b[start:]) != 0x65757274 {
			return false
		}
		tag, end = tagTrue, start+4
	case 'f':
		if start+5 > tp.n || binary.LittleEndian.Uint32(tp.b[start:]) != 0x736c6166 ||
			tp.b[start+4] != 'e' {
			return false
		}
		tag, end = tagFalse, start+5
	default:
		if start+4 > tp.n || binary.LittleEndian.Uint32(tp.b[start:]) != 0x6c6c756e {
			return false
		}
		tag, end = tagNull, start+4
	}
	if end < tp.n && !isAtomTerminator(tp.b[end]) {
		return false
	}
	tp.idx = append(tp.idx, uint32(start))
	tp.tape = append(tp.tape, uint64(tag)<<tapeTagShift)
	tp.pos = end
	return true
}

func (tp *tinyParser) parseNumberCell() bool {
	start := tp.pos
	// Fast path for short integers, which dominate tiny documents.
	j := start
	neg := false
	if tp.b[j] == '-' {
		neg = true
		j++
	}
	if j >= tp.n || tp.b[j] < '0' || tp.b[j] > '9' {
		return false
	}
	var mag uint64
	if tp.b[j] == '0' {
		j++
		if j < tp.n && tp.b[j] >= '0' && tp.b[j] <= '9' {
			return false
		}
	} else {
		mag = uint64(tp.b[j] - '0')
		j++
		digits := 1
		for j < tp.n {
			c := tp.b[j]
			if c < '0' || c > '9' {
				break
			}
			if digits >= 18 {
				return false
			}
			mag = mag*10 + uint64(c-'0')
			digits++
			j++
		}
	}
	if j < tp.n {
		c := tp.b[j]
		if c == '.' || c == 'e' || c == 'E' || !number.NumberTerminators[c] {
			return false
		}
	}
	tp.idx = append(tp.idx, uint32(start))
	var i64 int64
	if neg {
		i64 = -int64(mag)
	} else {
		i64 = int64(mag)
	}
	tp.nums = append(tp.nums, uint64(i64))
	tp.tape = append(tp.tape, uint64(tagInt)<<tapeTagShift|uint64(len(tp.nums)-1))
	tp.pos = j
	return true
}

func (tp *tinyParser) parseArray() bool {
	if tp.depth >= tp.maxDepth {
		return false
	}
	start := tp.pos
	tp.idx = append(tp.idx, uint32(start))
	tp.pos++
	at := len(tp.tape)
	tp.tape = append(tp.tape, uint64(tagArrayStart)<<tapeTagShift)
	tp.depth++
	count := uint64(0)
	flat := true
	tp.skipWS()
	if tp.pos >= tp.n {
		return tp.incomplete()
	}
	if tp.b[tp.pos] == ']' {
		tp.idx = append(tp.idx, uint32(tp.pos))
		tp.pos++
	} else {
		for {
			if tp.pos >= tp.n {
				return tp.incomplete()
			}
			child := len(tp.tape)
			var ok bool
			switch c := tp.b[tp.pos]; {
			case c == '"':
				ok = tp.parseStringCell()
			case c == '{':
				ok = tp.parseObject()
			case c == '[':
				ok = tp.parseArray()
			case c == 't' || c == 'f' || c == 'n':
				ok = tp.parseAtomCell()
			case c == '-' || (c >= '0' && c <= '9'):
				ok = tp.parseNumberCell()
			}
			if !ok {
				return false
			}
			if t := uint8(
				tp.tape[child] >> tapeTagShift,
			); t == tagArrayStart ||
				t == tagObjectStart {
				flat = false
			}
			count++
			tp.skipWS()
			if tp.pos >= tp.n {
				return tp.incomplete()
			}
			switch tp.b[tp.pos] {
			case ',':
				tp.idx = append(tp.idx, uint32(tp.pos))
				tp.pos++
				tp.skipWS()
				if tp.pos >= tp.n {
					return tp.incomplete()
				}
				if tp.b[tp.pos] == ']' {
					return false
				}
			case ']':
				tp.idx = append(tp.idx, uint32(tp.pos))
				tp.pos++
				goto closed
			default:
				return false
			}
		}
	}
closed:
	tp.depth--
	tp.tape[at] = uint64(tagArrayStart)<<tapeTagShift | count<<32 | uint64(len(tp.tape)+1)
	endVal := uint64(at)
	if flat {
		endVal |= 1 << 32
	}
	tp.tape = append(tp.tape, uint64(tagArrayEnd)<<tapeTagShift|endVal)
	return true
}

func (tp *tinyParser) parseObject() bool {
	if tp.depth >= tp.maxDepth {
		return false
	}
	start := tp.pos
	tp.idx = append(tp.idx, uint32(start))
	tp.pos++
	at := len(tp.tape)
	tp.tape = append(tp.tape, uint64(tagObjectStart)<<tapeTagShift)
	tp.depth++
	count := uint64(0)
	tp.skipWS()
	if tp.pos >= tp.n {
		return tp.incomplete()
	}
	if tp.b[tp.pos] == '}' {
		tp.idx = append(tp.idx, uint32(tp.pos))
		tp.pos++
	} else {
		for {
			if tp.pos >= tp.n {
				return tp.incomplete()
			}
			if tp.b[tp.pos] != '"' {
				return false
			}
			if !tp.parseStringCell() {
				return false
			}
			tp.skipWS()
			if tp.pos >= tp.n {
				return tp.incomplete()
			}
			if tp.b[tp.pos] != ':' {
				return false
			}
			tp.idx = append(tp.idx, uint32(tp.pos))
			tp.pos++
			tp.skipWS()
			if tp.pos >= tp.n {
				return tp.incomplete()
			}
			var ok bool
			switch c := tp.b[tp.pos]; {
			case c == '"':
				ok = tp.parseStringCell()
			case c == '{':
				ok = tp.parseObject()
			case c == '[':
				ok = tp.parseArray()
			case c == 't' || c == 'f' || c == 'n':
				ok = tp.parseAtomCell()
			case c == '-' || (c >= '0' && c <= '9'):
				ok = tp.parseNumberCell()
			}
			if !ok {
				return false
			}
			count++
			tp.skipWS()
			if tp.pos >= tp.n {
				return tp.incomplete()
			}
			switch tp.b[tp.pos] {
			case ',':
				tp.idx = append(tp.idx, uint32(tp.pos))
				tp.pos++
				tp.skipWS()
				if tp.pos >= tp.n {
					return tp.incomplete()
				}
				if tp.b[tp.pos] == '}' {
					return false
				}
			case '}':
				tp.idx = append(tp.idx, uint32(tp.pos))
				tp.pos++
				goto closed
			default:
				return false
			}
		}
	}
closed:
	tp.depth--
	tp.tape[at] = containerStartCell(tagObjectStart, int(count), len(tp.tape)+1)
	tp.tape = append(tp.tape, objectEndCell(at))
	return true
}
