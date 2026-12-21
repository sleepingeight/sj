package dom

// Go DOM tape builder. It walks the structural indexes produced by stage 1
// and materializes tape, number, and string arena storage.

import (
	"bytes"
	"encoding/binary"
	"math"

	"github.com/sleepingeight/sj/internal/number"
	"github.com/sleepingeight/sj/internal/sjerr"
	"github.com/sleepingeight/sj/internal/stage1"
	sjstrings "github.com/sleepingeight/sj/internal/strings"
)

// domBuilder materializes DOM tape, number, and string storage from stage-1
// indexes. Callers must set maxDepth and provide scratch slices. To decode
// pathological inputs without allocation, strs capacity must cover the
// worst-case arena bound of about 5*(len(input)/3) bytes. A failed build may
// leave partial tape, num, or string slices, so callers must discard or reset
// that storage before reuse.
type domBuilder struct {
	b              []byte
	n              int
	idx            []uint32
	idxLen         int
	base           uint32
	pos            int
	tape           []uint64
	nums           []uint64
	strs           []byte
	depth          int
	maxDepth       int
	numberAsString bool
}

// at returns the document-relative byte position of structural index i.
// Stream document views store chunk-relative indexes and set base to the
// document's opening byte offset in the chunk.
func (bd *domBuilder) at(i int) int { return int(bd.idx[i] - bd.base) }

func (bd *domBuilder) emit(tag uint8, val uint64) int {
	bd.tape = append(bd.tape, tapeCell(tag, val))
	return len(bd.tape) - 1
}

// containsBackslash reports whether b holds a backslash byte,
// scanning word-wise so long plain bodies avoid a decoder call.
func containsBackslash(b []byte) bool {
	n := len(b)
	if n == 0 {
		return false
	}
	if n < 16 {
		if cap(b) >= 8 {
			w := binary.LittleEndian.Uint64(b[:8])
			mask := ^uint64(0)
			if n < 8 {
				mask = (uint64(1) << (8 * uint(n))) - 1
			}
			if stage1.EqMaskBytes(w, '\\')&mask != 0 {
				return true
			}
			if n <= 8 {
				return false
			}
			w = binary.LittleEndian.Uint64(b[n-8:])
			return stage1.EqMaskBytes(w, '\\') != 0
		}
		return bytes.IndexByte(b, '\\') >= 0
	}
	return bytes.IndexByte(b, '\\') >= 0
}

// emitString decodes the string token at indexes[pos..pos+1] into
// the string arena and emits a string cell. Returns the arena offset.
func (bd *domBuilder) emitString() (int, error) {
	start := bd.at(bd.pos)
	end := bd.at(bd.pos+1) + 1 // past closing quote
	off := len(bd.strs)
	length := end - start - 2
	// Stage 1 rejects raw controls. A short string without a backslash
	// can go straight into the arena without entering the decoder.
	if length <= 24 && cap(bd.strs)-off >= length+5 {
		body := bd.b[start+1 : end-1]
		cell := bd.strs[off : off+length+5]
		dst := cell[4 : 4+length]
		copied := false
		// The short-copy path is inlined at this hot call site.
		switch {
		case len(body) >= 8 && len(dst) >= 8:
			first := binary.LittleEndian.Uint64(body[:8])
			last := binary.LittleEndian.Uint64(body[len(body)-8:])
			binary.LittleEndian.PutUint64(dst[:8], first)
			binary.LittleEndian.PutUint64(dst[len(dst)-8:], last)
			slashes := stage1.EqMaskBytes(first, '\\') | stage1.EqMaskBytes(last, '\\')
			if len(body) > 16 {
				middle := binary.LittleEndian.Uint64(body[8:16])
				binary.LittleEndian.PutUint64(dst[8:16], middle)
				slashes |= stage1.EqMaskBytes(middle, '\\')
			}
			copied = slashes == 0
		case len(body) >= 4 && len(dst) >= 4:
			first := binary.LittleEndian.Uint32(body[:4])
			last := binary.LittleEndian.Uint32(body[len(body)-4:])
			binary.LittleEndian.PutUint32(dst[:4], first)
			binary.LittleEndian.PutUint32(dst[len(dst)-4:], last)
			copied = stage1.EqMaskBytes(uint64(first)|uint64(last)<<32, '\\') == 0
		default:
			copied = true
			for i, c := range body {
				if c == '\\' {
					copied = false
					break
				}
				dst[i] = c
			}
		}
		if copied {
			binary.LittleEndian.PutUint32(cell, uint32(length))
			cell[length+4] = 0
			bd.strs = bd.strs[:off+length+5]
			bd.pos += 2
			return off, nil
		}
	} else if length <= 64 && cap(bd.strs)-off >= length+5 {
		body := bd.b[start+1 : end-1]
		cell := bd.strs[off : off+length+5]
		dst := cell[4 : 4+length]
		copied := true
		for i := 0; i+8 <= len(body) && i+8 <= len(dst); i += 8 {
			w := binary.LittleEndian.Uint64(body[i : i+8])
			if stage1.EqMaskBytes(w, '\\') != 0 {
				copied = false
				break
			}
			binary.LittleEndian.PutUint64(dst[i:i+8], w)
		}
		if copied && len(body) >= 8 && len(body)%8 != 0 {
			w := binary.LittleEndian.Uint64(body[len(body)-8:])
			if stage1.EqMaskBytes(w, '\\') == 0 {
				binary.LittleEndian.PutUint64(dst[len(dst)-8:], w)
			} else {
				copied = false
			}
		}
		if copied {
			binary.LittleEndian.PutUint32(cell, uint32(length))
			cell[length+4] = 0
			bd.strs = bd.strs[:off+length+5]
			bd.pos += 2
			return off, nil
		}
	}
	body := bd.b[start+1 : end-1]
	if !containsBackslash(body) {
		// Plain long string: stage 1 already rejected raw controls,
		// so the decoded form is the body itself. One bulk copy
		// replaces the chunk-scan decode loop.
		bd.strs = binary.LittleEndian.AppendUint32(bd.strs, uint32(len(body)))
		bd.strs = append(bd.strs, body...)
		bd.strs = append(bd.strs, 0)
		bd.pos += 2
		return off, nil
	}
	bd.strs = append(bd.strs, 0, 0, 0, 0)
	var err error
	bd.strs, err = sjstrings.UnescapeString(bd.b, start, end, bd.strs)
	if err != nil {
		return 0, publicError(err)
	}
	l := len(bd.strs) - off - 4
	binary.LittleEndian.PutUint32(bd.strs[off:], uint32(l))
	bd.strs = append(bd.strs, 0)
	bd.pos += 2
	return off, nil
}

// emitNumber parses the number token at start and emits its cell,
// advancing pos past the token.
func (bd *domBuilder) emitNumber(start int) error {
	end, num, err := number.ParseDOMNumber(bd.b, start, bd.n)
	if err != nil {
		if !bd.numberAsString || sjerr.CodeOf(err) != sjerr.CodeBigint {
			return publicError(err)
		}
		bd.emitBigInt(bd.b[start:end])
		bd.pos++
		return nil
	}
	var bits uint64
	var tag uint8
	switch num.Kind {
	case number.NumInt64:
		bits, tag = uint64(num.I64), tagInt
	case number.NumUint64:
		bits, tag = num.U64, tagUint
	default:
		bits, tag = math.Float64bits(num.F64), tagFloat
	}
	bd.nums = append(bd.nums, bits)
	bd.emit(tag, uint64(len(bd.nums)-1))
	bd.pos++
	return nil
}

func (bd *domBuilder) buildValue() error {
	idx := bd.idx
	b := bd.b
	if bd.idxLen == 0 {
		bd.idxLen = len(idx) - 2
	}
	base := int(bd.base)
	if bd.pos >= bd.idxLen {
		return errAt(sjerr.CodeIncompleteArrayOrObject, int64(bd.n))
	}
	start := int(idx[bd.pos]) - base
	c := b[start]
	switch c {
	case '{':
		if bd.depth >= bd.maxDepth {
			return errAt(sjerr.CodeDepth, int64(start))
		}
		at := bd.emit(tagObjectStart, 0)
		bd.pos++
		bd.depth++
		count := uint64(0)
		afterComma := false
		for {
			if bd.pos >= bd.idxLen {
				return errAt(sjerr.CodeIncompleteArrayOrObject, int64(bd.n))
			}
			o := b[int(idx[bd.pos])-base]
			if o == '}' {
				if afterComma {
					return errAt(sjerr.CodeTape, int64(int(idx[bd.pos])-base))
				}
				bd.pos++
				break
			}
			afterComma = false
			if o != '"' {
				return errAt(sjerr.CodeTape, int64(int(idx[bd.pos])-base))
			}
			// Inline the plain short-key path from emitString: most
			// keys are unescaped and short. On any escape, fall
			// through to emitString with strs length untouched.
			keyDone := false
			{
				kstart := int(idx[bd.pos]) - base
				klen := int(idx[bd.pos+1]) - base + 1 - kstart - 2
				koff := len(bd.strs)
				if klen >= 0 && klen <= 24 && cap(bd.strs)-koff >= klen+5 {
					body := b[kstart+1 : kstart+1+klen]
					cell := bd.strs[koff : koff+klen+5]
					dst := cell[4 : 4+klen]
					copied := false
					switch {
					case len(body) >= 8 && len(dst) >= 8:
						first := binary.LittleEndian.Uint64(body[:8])
						last := binary.LittleEndian.Uint64(body[len(body)-8:])
						binary.LittleEndian.PutUint64(dst[:8], first)
						binary.LittleEndian.PutUint64(dst[len(dst)-8:], last)
						slashes := stage1.EqMaskBytes(first, '\\') | stage1.EqMaskBytes(last, '\\')
						if len(body) > 16 {
							middle := binary.LittleEndian.Uint64(body[8:16])
							binary.LittleEndian.PutUint64(dst[8:16], middle)
							slashes |= stage1.EqMaskBytes(middle, '\\')
						}
						copied = slashes == 0
					case len(body) >= 4 && len(dst) >= 4:
						first := binary.LittleEndian.Uint32(body[:4])
						last := binary.LittleEndian.Uint32(body[len(body)-4:])
						binary.LittleEndian.PutUint32(dst[:4], first)
						binary.LittleEndian.PutUint32(dst[len(dst)-4:], last)
						copied = stage1.EqMaskBytes(uint64(first)|uint64(last)<<32, '\\') == 0
					default:
						copied = true
						for i, c := range body {
							if c == '\\' {
								copied = false
								break
							}
							dst[i] = c
						}
					}
					if copied {
						binary.LittleEndian.PutUint32(cell, uint32(klen))
						cell[klen+4] = 0
						bd.strs = bd.strs[:koff+klen+5]
						bd.pos += 2
						bd.emit(tagString, uint64(koff))
						keyDone = true
					}
				}
			}
			if !keyDone {
				off, err := bd.emitString()
				if err != nil {
					return err
				}
				bd.emit(tagString, uint64(off))
			}
			if bd.pos >= bd.idxLen {
				return errAt(sjerr.CodeIncompleteArrayOrObject, int64(bd.n))
			}
			// The colon structural must follow the key.
			if b[int(idx[bd.pos])-base] != ':' {
				return errAt(sjerr.CodeTape, int64(int(idx[bd.pos])-base))
			}
			bd.pos++
			if bd.pos >= bd.idxLen {
				return errAt(sjerr.CodeIncompleteArrayOrObject, int64(bd.n))
			}
			vstart := int(idx[bd.pos]) - base
			switch vc := b[vstart]; {
			case vc == '"':
				off, err := bd.emitString()
				if err != nil {
					return err
				}
				bd.emit(tagString, uint64(off))
			case vc == '-' || (vc >= '0' && vc <= '9'):
				if err := bd.emitNumber(vstart); err != nil {
					return err
				}
			case vc == 't' || vc == 'f' || vc == 'n':
				// Fast atom path; anything unusual delegates to
				// buildValue so error codes and offsets are unchanged.
				done := false
				if vstart+8 <= len(bd.b) {
					w := binary.LittleEndian.Uint64(b[vstart:])
					switch vc {
					case 't':
						if w&0xFFFFFFFF == 0x65757274 {
							if vstart+4 < bd.n && !isAtomTerminator(b[vstart+4]) {
								return errAt(sjerr.CodeTAtom, int64(vstart))
							}
							bd.emit(tagTrue, 0)
							bd.pos++
							done = true
						}
					case 'f':
						if w&0xFFFFFFFFFF == 0x65736c6166 {
							if vstart+5 < bd.n && !isAtomTerminator(b[vstart+5]) {
								return errAt(sjerr.CodeFAtom, int64(vstart))
							}
							bd.emit(tagFalse, 0)
							bd.pos++
							done = true
						}
					default: // 'n'
						if w&0xFFFFFFFF == 0x006c6c756e {
							if vstart+4 < bd.n && !isAtomTerminator(b[vstart+4]) {
								return errAt(sjerr.CodeNAtom, int64(vstart))
							}
							bd.emit(tagNull, 0)
							bd.pos++
							done = true
						}
					}
				}
				if !done {
					if err := bd.buildValue(); err != nil {
						return err
					}
				}
			default:
				if err := bd.buildValue(); err != nil {
					return err
				}
			}
			count++
			if bd.pos < bd.idxLen {
				switch b[int(idx[bd.pos])-base] {
				case ',':
					bd.pos++
					afterComma = true
				case '}':
				default:
					return errAt(sjerr.CodeTape, int64(int(idx[bd.pos])-base))
				}
			}
		}
		bd.depth--
		bd.tape[at] = containerStartCell(tagObjectStart, int(count), len(bd.tape)+1)
		bd.tape = append(bd.tape, objectEndCell(at))
		return nil
	case '[':
		if bd.depth >= bd.maxDepth {
			return errAt(sjerr.CodeDepth, int64(start))
		}
		at := bd.emit(tagArrayStart, 0)
		bd.pos++
		bd.depth++
		count := uint64(0)
		flat := true
		afterComma := false
		for {
			if bd.pos >= bd.idxLen {
				return errAt(sjerr.CodeIncompleteArrayOrObject, int64(bd.n))
			}
			if b[int(idx[bd.pos])-base] == ']' {
				if afterComma {
					return errAt(sjerr.CodeTape, int64(int(idx[bd.pos])-base))
				}
				bd.pos++
				break
			}
			afterComma = false
			vstart := int(idx[bd.pos]) - base
			switch vc := b[vstart]; {
			case vc == '"':
				off, err := bd.emitString()
				if err != nil {
					return err
				}
				bd.emit(tagString, uint64(off))
			case vc == '-' || (vc >= '0' && vc <= '9'):
				if err := bd.emitNumber(vstart); err != nil {
					return err
				}
			default:
				child := len(bd.tape)
				if err := bd.buildValue(); err != nil {
					return err
				}
				if t := uint8(
					bd.tape[child] >> tapeTagShift,
				); t == tagArrayStart ||
					t == tagObjectStart {
					flat = false
				}
			}
			count++
			if bd.pos < bd.idxLen {
				switch b[int(idx[bd.pos])-base] {
				case ',':
					bd.pos++
					afterComma = true
				case ']':
				default:
					return errAt(sjerr.CodeTape, int64(int(idx[bd.pos])-base))
				}
			}
		}
		bd.depth--
		bd.tape[at] = containerStartCell(tagArrayStart, int(count), len(bd.tape)+1)
		bd.tape = append(bd.tape, arrayEndCell(at, flat))
		return nil
	case '"':
		off, err := bd.emitString()
		if err != nil {
			return err
		}
		bd.emit(tagString, uint64(off))
		return nil
	case 't':
		if start+8 <= len(bd.b) && binary.LittleEndian.Uint64(b[start:])&0xFFFFFFFF == 0x65757274 {
			if start+4 < bd.n && !isAtomTerminator(b[start+4]) {
				return errAt(sjerr.CodeTAtom, int64(start))
			}
			bd.emit(tagTrue, 0)
			bd.pos++
			return nil
		}
		if err := bd.checkAtom(start, "true"); err != nil {
			return err
		}
		bd.emit(tagTrue, 0)
		bd.pos++
		return nil
	case 'f':
		if start+8 <= len(bd.b) &&
			binary.LittleEndian.Uint64(b[start:])&0xFFFFFFFFFF == 0x65736c6166 {
			if start+5 < bd.n && !isAtomTerminator(b[start+5]) {
				return errAt(sjerr.CodeFAtom, int64(start))
			}
			bd.emit(tagFalse, 0)
			bd.pos++
			return nil
		}
		if err := bd.checkAtom(start, "false"); err != nil {
			return err
		}
		bd.emit(tagFalse, 0)
		bd.pos++
		return nil
	case 'n':
		if start+8 <= len(bd.b) &&
			binary.LittleEndian.Uint64(b[start:])&0xFFFFFFFF == 0x006c6c756e {
			if start+4 < bd.n && !isAtomTerminator(b[start+4]) {
				return errAt(sjerr.CodeNAtom, int64(start))
			}
			bd.emit(tagNull, 0)
			bd.pos++
			return nil
		}
		if err := bd.checkAtom(start, "null"); err != nil {
			return err
		}
		bd.emit(tagNull, 0)
		bd.pos++
		return nil
	default:
		if c != '-' && (c < '0' || c > '9') {
			return errAt(sjerr.CodeTape, int64(start))
		}
		return bd.emitNumber(start)
	}
}

func (bd *domBuilder) emitBigInt(digits []byte) {
	off := len(bd.strs)
	bd.strs = binary.LittleEndian.AppendUint32(bd.strs, uint32(len(digits)))
	bd.strs = append(bd.strs, digits...)
	bd.strs = append(bd.strs, 0)
	bd.emit(tagBigInt, uint64(off))
}

func (bd *domBuilder) checkAtom(start int, lit string) error {
	var code sjerr.Code
	switch lit[0] {
	case 't':
		code = sjerr.CodeTAtom
	case 'f':
		code = sjerr.CodeFAtom
	default:
		code = sjerr.CodeNAtom
	}
	if start+len(lit) > bd.n {
		return errAt(code, int64(start))
	}
	if start+8 <= len(bd.b) {
		word := binary.LittleEndian.Uint64(bd.b[start:])
		var want, mask uint64
		switch lit[0] {
		case 't':
			want, mask = 0x65757274, 0xFFFFFFFF
		case 'f':
			want, mask = 0x65736c6166, 0xFFFFFFFFFF
		default:
			want, mask = 0x006c6c756e, 0xFFFFFFFF
		}
		if word&mask != want {
			return errAt(code, int64(start))
		}
	} else {
		for i := 0; i < len(lit); i++ {
			if bd.b[start+i] != lit[i] {
				return errAt(code, int64(start))
			}
		}
	}
	if start+len(lit) < bd.n {
		if !isAtomTerminator(bd.b[start+len(lit)]) {
			return errAt(code, int64(start))
		}
	}
	return nil
}
