package dom

// DOM JSON serialization and debug tape dumping.

import (
	"encoding/binary"
	"fmt"
	"io"
	"math"
	"math/bits"
	"strconv"
	"unsafe"

	"github.com/sleepingeight/sj/internal/number"
	"github.com/sleepingeight/sj/internal/sjerr"
	"github.com/sleepingeight/sj/internal/stage1"
	sjstrings "github.com/sleepingeight/sj/internal/strings"
)

// DumpRawTape writes a debug dump of the whole document tape and reports
// whether container delimiters are balanced. It dumps the entire document
// regardless of which element it is called on. Output can be partial when the
// tape is malformed or the writer fails.
func (e Element) DumpRawTape(w io.Writer) bool {
	if e.doc == nil || len(e.doc.tape) == 0 {
		return false
	}
	matchEnd := make([]int, len(e.doc.tape))
	matchStart := make([]int, len(e.doc.tape))
	var stack []int
	for i, cell := range e.doc.tape {
		t := uint8(cell >> tapeTagShift)
		switch t {
		case tagObjectStart, tagArrayStart:
			stack = append(stack, i)
		case tagObjectEnd, tagArrayEnd:
			if len(stack) == 0 {
				return false
			}
			s := stack[len(stack)-1]
			stack = stack[:len(stack)-1]
			if (tapeTag(e.doc.tape, s) == tagObjectStart) != (t == tagObjectEnd) {
				return false
			}
			matchEnd[s] = i
			matchStart[i] = s
		}
	}
	if len(stack) != 0 {
		return false
	}
	// Dump indexes reserve root cell 0, then one cell per tape cell, plus an
	// extra payload cell after each numeric cell.
	leafIdx := make([]int, len(e.doc.tape))
	idx := 1
	for i, cell := range e.doc.tape {
		t := uint8(cell >> tapeTagShift)
		leafIdx[i] = idx
		if t == tagInt || t == tagUint || t == tagFloat {
			idx += 2
		} else {
			idx++
		}
	}
	finalIdx := idx
	if _, err := fmt.Fprintf(
		w,
		"0 : r\t// pointing to %d (right after last node)\n",
		finalIdx+1,
	); err != nil {
		return false
	}
	for i, cell := range e.doc.tape {
		t := uint8(cell >> tapeTagShift)
		var line string
		switch t {
		case tagString:
			line = fmt.Sprintf(
				"%d : string \"%s\"\n",
				leafIdx[i],
				escapeJSONString(stringBytesForCell(e.doc, e.doc.tape[i])),
			)
		case tagInt:
			line = fmt.Sprintf(
				"%d : integer %d\n",
				leafIdx[i],
				int64(e.doc.nums[cell&tapePayloadMask]),
			)
		case tagUint:
			line = fmt.Sprintf(
				"%d : unsigned integer %d\n",
				leafIdx[i],
				e.doc.nums[cell&tapePayloadMask],
			)
		case tagFloat:
			line = fmt.Sprintf(
				"%d : float %s\n",
				leafIdx[i],
				strconv.FormatFloat(
					math.Float64frombits(e.doc.nums[cell&tapePayloadMask]),
					'g',
					6,
					64,
				),
			)
		case tagNull:
			line = fmt.Sprintf("%d : null\n", leafIdx[i])
		case tagTrue:
			line = fmt.Sprintf("%d : true\n", leafIdx[i])
		case tagFalse:
			line = fmt.Sprintf("%d : false\n", leafIdx[i])
		case tagObjectStart, tagArrayStart:
			ch := "{"
			if t == tagArrayStart {
				ch = "["
			}
			count := (cell >> 32) & 0xFFFFFF
			line = fmt.Sprintf(
				"%d : %s\t// pointing to next tape location %d "+
					"(first node after the scope),  saturated count %d\n",
				leafIdx[i],
				ch,
				leafIdx[matchEnd[i]]+1,
				count,
			)
		case tagObjectEnd, tagArrayEnd:
			ch := "}"
			if t == tagArrayEnd {
				ch = "]"
			}
			line = fmt.Sprintf(
				"%d : %s\t// pointing to previous tape location %d (start of the scope)\n",
				leafIdx[i],
				ch,
				leafIdx[matchStart[i]],
			)
		case tagBigInt:
			line = fmt.Sprintf(
				"%d : bigint %s\n",
				leafIdx[i],
				stringBytesForCell(e.doc, e.doc.tape[i]),
			)
		default:
			return false
		}
		if _, err := io.WriteString(w, line); err != nil {
			return false
		}
	}
	_, err := fmt.Fprintf(w, "%d : r\t// pointing to 0 (start root)\n", finalIdx)
	return err == nil
}

// MarshalJSON serializes the object as JSON instead of an empty object.
func (o Object) MarshalJSON() ([]byte, error) { return o.e.MarshalJSON() }

// MarshalJSON serializes the array as JSON instead of an empty object.
func (a Array) MarshalJSON() ([]byte, error) { return a.e.MarshalJSON() }

// MarshalJSON serializes the element. Floats use shortest round-trip
// formatting, and non-finite values serialize as null. Invalid elements return
// an error carrying CodeTape. The returned slice is newly allocated. A
// typical valid document requires one allocation.
func (e Element) MarshalJSON() ([]byte, error) {
	if e.doc == nil || len(e.doc.tape) == 0 || e.pos < 0 || e.pos >= len(e.doc.tape) {
		return nil, staticError(sjerr.CodeTape)
	}
	hint := e.jsonSizeHint()
	buf := make([]byte, 0, hint)
	buf, err := e.appendJSON(buf)
	return buf, err
}

// jsonSizeHint returns an allocation hint for the element. String bodies are
// counted from their length prefixes rather than scanned for escapes; an
// under-estimate only costs one growth during appendJSON.
func (e Element) jsonSizeHint() int {
	doc := e.doc
	hint := 16
	cells := 0
	tape := doc.tape
	nums := doc.nums
	strs := doc.strs
	tapeBase := unsafe.Pointer(unsafe.SliceData(tape))
	numsBase := unsafe.Pointer(unsafe.SliceData(nums))
	depth := 0
	for p := e.pos; p < len(tape); p++ {
		cell := *(*uint64)(unsafe.Add(tapeBase, uintptr(p)*8))
		t := uint8(cell >> tapeTagShift)
		cells++
		switch t {
		case tagArrayStart, tagObjectStart:
			depth++
			hint++
			continue
		case tagArrayEnd, tagObjectEnd:
			hint++
			depth--
			if depth == 0 {
				// One spare byte per cell absorbs escape expansion.
				return hint + cells
			}
			continue
		case tagFloat:
			// 25 covers the longest finite shortest-round-trip token plus separator.
			hint += 25
		case tagInt:
			v := int64(*(*uint64)(unsafe.Add(numsBase, uintptr(cell&tapePayloadMask)*8)))
			sign := uint64(v) >> 63
			mask := -sign
			u := (uint64(v) ^ mask) - mask
			hint += number.DecimalDigitCount(u) + int(sign) + 1
		case tagUint:
			v := *(*uint64)(unsafe.Add(numsBase, uintptr(cell&tapePayloadMask)*8))
			hint += number.DecimalDigitCount(v) + 1
		case tagNull, tagTrue:
			hint += 5
		case tagFalse:
			hint += 6
		case tagString:
			off := int(cell & tapePayloadMask)
			l := int(binary.LittleEndian.Uint32(strs[off:]))
			hint += l + 3
		case tagBigInt:
			hint++
		}
		if depth == 0 {
			return hint + cells
		}
	}
	return hint + cells
}

// jsonStringEncodedSize returns the length of s after JSON string escaping,
// including the surrounding quotes.
func jsonStringEncodedSize(s []byte) int {
	n := 2
	i := 0
	for i+8 <= len(s) {
		if stage1.HasEscapeWord(binary.LittleEndian.Uint64(s[i:i+8])) == 0 {
			n += 8
			i += 8
			continue
		}
		for end := i + 8; i < end; i++ {
			n += encodedByteLen(s[i])
		}
	}
	for ; i < len(s); i++ {
		n += encodedByteLen(s[i])
	}
	return n
}

// growAmortized returns dst with room for need more bytes. It keeps 25%
// growth so later appends in the same element reuse the buffer.
func growAmortized(dst []byte, need int) []byte {
	newCap := max(cap(dst)+cap(dst)/4, len(dst)+need)
	grown := make([]byte, len(dst), newCap)
	copy(grown, dst)
	return grown
}

// encodedByteLen returns the escaped length of one string byte.
func encodedByteLen(c byte) int {
	switch {
	case c == '"' || c == '\\':
		return 2
	case c < 0x20:
		switch c {
		case '\b', '\f', '\n', '\r', '\t':
			return 2
		}
		return 6
	}
	return 1
}

// appendJSON appends the serialized element iteratively along the tape.
// Containers deeper than the local stack fall back to the recursive walker.
func (e Element) appendJSON(dst []byte) ([]byte, error) {
	if e.doc == nil {
		return dst, staticError(sjerr.CodeTape)
	}
	doc := e.doc
	tape := doc.tape
	nums := doc.nums
	strs := doc.strs
	if len(tape) == 0 || e.pos < 0 || e.pos >= len(tape) {
		return dst, staticError(sjerr.CodeTape)
	}
	var isObject [64]bool
	depth := 0
	inObject := false
	afterValue := false
	p := e.pos
	for {
		if afterValue {
			dst = append(dst, ',')
		}
		if inObject {
			if p >= len(tape) {
				return dst, staticError(sjerr.CodeTape)
			}
			off := int(tape[p] & tapePayloadMask)
			l := int(binary.LittleEndian.Uint32(strs[off:]))
			dst = appendJSONString(dst, strs[off+4:off+4+l])
			dst = append(dst, ':')
			p++
		}
		if p >= len(tape) {
			return dst, staticError(sjerr.CodeTape)
		}
		cell := tape[p]
		tag := uint8(cell >> tapeTagShift)
		switch tag {
		case tagNull:
			dst = append(dst, "null"...)
			p++
			afterValue = true
		case tagFalse:
			dst = append(dst, "false"...)
			p++
			afterValue = true
		case tagTrue:
			dst = append(dst, "true"...)
			p++
			afterValue = true
		case tagInt:
			dst = number.AppendIntDecimal(dst, int64(nums[cell&tapePayloadMask]))
			p++
			afterValue = true
		case tagUint:
			dst = number.AppendUintDecimal(dst, nums[cell&tapePayloadMask])
			p++
			afterValue = true
		case tagFloat:
			f := math.Float64frombits(nums[cell&tapePayloadMask])
			dst = number.AppendFloat64Decimal(dst, f)
			p++
			afterValue = true
		case tagString:
			off := int(cell & tapePayloadMask)
			l := int(binary.LittleEndian.Uint32(strs[off:]))
			dst = appendJSONString(dst, strs[off+4:off+4+l])
			p++
			afterValue = true
		case tagBigInt:
			off := int(cell & tapePayloadMask)
			l := int(binary.LittleEndian.Uint32(strs[off:]))
			dst = append(dst, strs[off+4:off+4+l]...)
			p++
			afterValue = true
		case tagArrayStart:
			if depth+1 >= len(isObject) {
				var err error
				dst, p, err = appendJSONRecursive(dst, tape, nums, strs, p)
				if err != nil {
					return dst, err
				}
				afterValue = true
				break
			}
			depth++
			dst = append(dst, '[')
			p++
			if p < len(tape) && uint8(tape[p]>>tapeTagShift) == tagArrayEnd {
				dst = append(dst, ']')
				depth--
				p++
				afterValue = true
			} else {
				isObject[depth] = false
				inObject = false
				afterValue = false
				continue
			}
		case tagObjectStart:
			if depth+1 >= len(isObject) {
				var err error
				dst, p, err = appendJSONRecursive(dst, tape, nums, strs, p)
				if err != nil {
					return dst, err
				}
				afterValue = true
				break
			}
			depth++
			dst = append(dst, '{')
			p++
			if p < len(tape) && uint8(tape[p]>>tapeTagShift) == tagObjectEnd {
				dst = append(dst, '}')
				depth--
				p++
				afterValue = true
			} else {
				isObject[depth] = true
				inObject = true
				afterValue = false
				continue
			}
		default:
			return dst, staticError(sjerr.CodeTape)
		}
		// Close any containers that end after the value at p.
	closeLoop:
		for depth > 0 && p < len(tape) {
			switch uint8(tape[p] >> tapeTagShift) {
			case tagArrayEnd:
				dst = append(dst, ']')
			case tagObjectEnd:
				dst = append(dst, '}')
			default:
				break closeLoop
			}
			depth--
			p++
		}
		if depth == 0 {
			return dst, nil
		}
		inObject = isObject[depth]
	}
}

// appendJSONRecursive serializes the value at pos in linear tape order and
// returns the position just past it.
func appendJSONRecursive(
	dst []byte,
	tape []uint64,
	nums []uint64,
	strs []byte,
	pos int,
) ([]byte, int, error) {
	if pos >= len(tape) {
		return dst, pos, staticError(sjerr.CodeTape)
	}
	cell := tape[pos]
	tag := uint8(cell >> tapeTagShift)
	switch tag {
	case tagNull:
		return append(dst, "null"...), pos + 1, nil
	case tagFalse:
		return append(dst, "false"...), pos + 1, nil
	case tagTrue:
		return append(dst, "true"...), pos + 1, nil
	case tagInt:
		return number.AppendIntDecimal(dst, int64(nums[cell&tapePayloadMask])), pos + 1, nil
	case tagUint:
		return number.AppendUintDecimal(dst, nums[cell&tapePayloadMask]), pos + 1, nil
	case tagFloat:
		f := math.Float64frombits(nums[cell&tapePayloadMask])
		dst = number.AppendFloat64Decimal(dst, f)
		return dst, pos + 1, nil
	case tagString:
		off := int(cell & tapePayloadMask)
		l := int(binary.LittleEndian.Uint32(strs[off:]))
		return appendJSONString(dst, strs[off+4:off+4+l]), pos + 1, nil
	case tagBigInt:
		off := int(cell & tapePayloadMask)
		l := int(binary.LittleEndian.Uint32(strs[off:]))
		return append(dst, strs[off+4:off+4+l]...), pos + 1, nil
	case tagArrayStart:
		dst = append(dst, '[')
		p := pos + 1
		first := true
		for p < len(tape) && uint8(tape[p]>>tapeTagShift) != tagArrayEnd {
			if !first {
				dst = append(dst, ',')
			}
			first = false
			var err error
			dst, p, err = appendJSONRecursive(dst, tape, nums, strs, p)
			if err != nil {
				return dst, p, err
			}
		}
		return append(dst, ']'), p + 1, nil
	case tagObjectStart:
		dst = append(dst, '{')
		p := pos + 1
		first := true
		for p < len(tape) && uint8(tape[p]>>tapeTagShift) != tagObjectEnd {
			if !first {
				dst = append(dst, ',')
			}
			first = false
			off := int(tape[p] & tapePayloadMask)
			l := int(binary.LittleEndian.Uint32(strs[off:]))
			dst = appendJSONString(dst, strs[off+4:off+4+l])
			dst = append(dst, ':')
			p++
			var err error
			dst, p, err = appendJSONRecursive(dst, tape, nums, strs, p)
			if err != nil {
				return dst, p, err
			}
		}
		return append(dst, '}'), p + 1, nil
	}
	return dst, pos, staticError(sjerr.CodeTape)
}

// writePlainQuoted writes s (length 1..32) quoted and unescaped at p when it
// contains no quote, backslash or control byte. p must have room for n+2
// bytes. It returns false without writing when an escape is present.
func writePlainQuoted(p unsafe.Pointer, src unsafe.Pointer, n int) bool {
	if n <= 16 {
		switch {
		case n >= 8:
			w0 := number.LoadLittle64(src)
			w1 := number.LoadLittle64(unsafe.Add(src, n-8))
			if stage1.HasEscapeWord(w0)|stage1.HasEscapeWord(w1) != 0 {
				return false
			}
			*(*byte)(p) = '"'
			q := unsafe.Add(p, 1)
			number.PutLittle64(q, w0)
			number.PutLittle64(unsafe.Add(q, n-8), w1)
			*(*byte)(unsafe.Add(p, n+1)) = '"'
			return true
		case n >= 4:
			l0 := number.LoadLittle32(src)
			l1 := number.LoadLittle32(unsafe.Add(src, n-4))
			w := uint64(l0) | uint64(l1)<<32
			if stage1.HasEscapeWord(w) != 0 {
				return false
			}
			*(*byte)(p) = '"'
			q := unsafe.Add(p, 1)
			number.PutLittle32(q, l0)
			number.PutLittle32(unsafe.Add(q, n-4), l1)
			*(*byte)(unsafe.Add(p, n+1)) = '"'
			return true
		default:
			for i := range n {
				c := *(*byte)(unsafe.Add(src, i))
				if c == '"' || c == '\\' || c < 0x20 {
					return false
				}
			}
			*(*byte)(p) = '"'
			q := unsafe.Add(p, 1)
			for i := range n {
				*(*byte)(unsafe.Add(q, i)) = *(*byte)(unsafe.Add(src, i))
			}
			*(*byte)(unsafe.Add(p, n+1)) = '"'
			return true
		}
	}
	w0 := number.LoadLittle64(src)
	w1 := number.LoadLittle64(unsafe.Add(src, 8))
	if n <= 24 {
		w2 := number.LoadLittle64(unsafe.Add(src, n-8))
		if stage1.HasEscapeWord(w0)|stage1.HasEscapeWord(w1)|stage1.HasEscapeWord(w2) != 0 {
			return false
		}
		*(*byte)(p) = '"'
		q := unsafe.Add(p, 1)
		number.PutLittle64(q, w0)
		number.PutLittle64(unsafe.Add(q, 8), w1)
		number.PutLittle64(unsafe.Add(q, n-8), w2)
		*(*byte)(unsafe.Add(p, n+1)) = '"'
		return true
	}
	w2 := number.LoadLittle64(unsafe.Add(src, n-16))
	w3 := number.LoadLittle64(unsafe.Add(src, n-8))
	if stage1.HasEscapeWord(
		w0,
	)|stage1.HasEscapeWord(
		w1,
	)|stage1.HasEscapeWord(
		w2,
	)|stage1.HasEscapeWord(
		w3,
	) != 0 {
		return false
	}
	*(*byte)(p) = '"'
	q := unsafe.Add(p, 1)
	number.PutLittle64(q, w0)
	number.PutLittle64(unsafe.Add(q, 8), w1)
	number.PutLittle64(unsafe.Add(q, n-16), w2)
	number.PutLittle64(unsafe.Add(q, n-8), w3)
	*(*byte)(unsafe.Add(p, n+1)) = '"'
	return true
}

func appendJSONStringEmpty(dst []byte) []byte {
	if cap(dst)-len(dst) < 2 {
		dst = number.GrowBytes(dst, 2)
	}
	m := len(dst)
	dst = dst[:m+2]
	p := unsafe.Add(unsafe.Pointer(unsafe.SliceData(dst)), m)
	*(*byte)(p) = '"'
	*(*byte)(unsafe.Add(p, 1)) = '"'
	return dst
}

// appendJSONString appends a quoted, escaped JSON string. Plain strings up
// to 32 bytes use word-at-a-time detection and overlapping stores. Longer
// strings use the escape kernel, and the escaped fallback is out of line.
func appendJSONString(dst []byte, s []byte) []byte {
	n := len(s)
	if n == 0 {
		return appendJSONStringEmpty(dst)
	}
	if n <= 32 {
		if cap(dst)-len(dst) < n+2 {
			dst = number.GrowBytes(dst, n+2)
		}
		m := len(dst)
		dst = dst[:m+n+2]
		base := unsafe.Pointer(unsafe.SliceData(dst))
		if writePlainQuoted(unsafe.Add(base, m), unsafe.Pointer(unsafe.SliceData(s)), n) {
			return dst
		}
		if n <= 16 {
			return appendJSONStringEscapedShort(dst[:m], s)
		}
		return appendJSONStringLong(dst[:m], s)
	}
	return appendJSONStringLong(dst, s)
}

// appendJSONStringString is appendJSONString for a string value. Plain
// strings up to 16 bytes stay in this function so the common builder key and
// value cases make one call.
func appendJSONStringString(dst []byte, s string) []byte {
	n := len(s)
	if n <= 16 {
		if n == 0 {
			return appendJSONStringEmpty(dst)
		}
		if cap(dst)-len(dst) < n+2 {
			dst = number.GrowBytes(dst, n+2)
		}
		m := len(dst)
		dst = dst[:m+n+2]
		src := unsafe.Pointer(unsafe.StringData(s))
		base := unsafe.Add(unsafe.Pointer(unsafe.SliceData(dst)), m)
		switch {
		case n >= 8:
			w0 := number.LoadLittle64(src)
			w1 := number.LoadLittle64(unsafe.Add(src, n-8))
			if stage1.HasEscapeWord(w0)|stage1.HasEscapeWord(w1) == 0 {
				*(*byte)(base) = '"'
				q := unsafe.Add(base, 1)
				number.PutLittle64(q, w0)
				number.PutLittle64(unsafe.Add(q, n-8), w1)
				*(*byte)(unsafe.Add(base, n+1)) = '"'
				return dst
			}
		case n >= 4:
			l0 := number.LoadLittle32(src)
			l1 := number.LoadLittle32(unsafe.Add(src, n-4))
			w := uint64(l0) | uint64(l1)<<32
			if stage1.HasEscapeWord(w) == 0 {
				*(*byte)(base) = '"'
				q := unsafe.Add(base, 1)
				number.PutLittle32(q, l0)
				number.PutLittle32(unsafe.Add(q, n-4), l1)
				*(*byte)(unsafe.Add(base, n+1)) = '"'
				return dst
			}
		default:
			plain := true
			for i := range n {
				c := *(*byte)(unsafe.Add(src, i))
				if c == '"' || c == '\\' || c < 0x20 {
					plain = false
					break
				}
			}
			if plain {
				*(*byte)(base) = '"'
				q := unsafe.Add(base, 1)
				for i := range n {
					*(*byte)(unsafe.Add(q, i)) = *(*byte)(unsafe.Add(src, i))
				}
				*(*byte)(unsafe.Add(base, n+1)) = '"'
				return dst
			}
		}
		return appendJSONStringEscapedShort(dst[:m], unsafe.Slice(unsafe.StringData(s), n))
	}
	return appendJSONStringStringBig(dst, s)
}

// appendJSONStringStringBig handles string values longer than 16 bytes.
func appendJSONStringStringBig(dst []byte, s string) []byte {
	n := len(s)
	if n <= 32 {
		if cap(dst)-len(dst) < n+2 {
			dst = number.GrowBytes(dst, n+2)
		}
		m := len(dst)
		dst = dst[:m+n+2]
		base := unsafe.Pointer(unsafe.SliceData(dst))
		if writePlainQuoted(unsafe.Add(base, m), unsafe.Pointer(unsafe.StringData(s)), n) {
			return dst
		}
		return appendJSONStringLong(dst[:m], unsafe.Slice(unsafe.StringData(s), n))
	}
	return appendJSONStringLong(dst, unsafe.Slice(unsafe.StringData(s), n))
}

// copyPlainRun copies run plain bytes from src to dst. It never reads or
// writes outside the run. Runs shorter than 4 bytes use scalar stores.
func copyPlainRun(dst unsafe.Pointer, src unsafe.Pointer, run int) {
	switch {
	case run >= 8:
		number.PutLittle64(dst, number.LoadLittle64(src))
		number.PutLittle64(unsafe.Add(dst, run-8), number.LoadLittle64(unsafe.Add(src, run-8)))
	case run >= 4:
		number.PutLittle32(dst, number.LoadLittle32(src))
		number.PutLittle32(unsafe.Add(dst, run-4), number.LoadLittle32(unsafe.Add(src, run-4)))
	default:
		for i := range run {
			*(*byte)(unsafe.Add(dst, i)) = *(*byte)(unsafe.Add(src, i))
		}
	}
}

// appendJSONStringEscapedShort appends a quoted, escaped string of length
// at most 16. For 8..16 bytes it finds all escapes with one word mask, copies
// the plain runs with overlapping stores, and translates only the escape
// bytes.
func appendJSONStringEscapedShort(dst []byte, s []byte) []byte {
	n := len(s)
	m := len(dst)
	if cap(dst)-m < 6*n+2 {
		dst = number.GrowBytes(dst, 6*n+2)
	}
	dst = dst[:m+6*n+2]
	base := unsafe.Pointer(unsafe.SliceData(dst))
	src := unsafe.Pointer(unsafe.SliceData(s))
	*(*byte)(unsafe.Add(base, m)) = '"'
	out := m + 1
	if n < 8 {
		p := out
		for _, c := range s {
			if c >= 0x20 && c != '"' && c != '\\' {
				*(*byte)(unsafe.Add(base, p)) = c
				p++
				continue
			}
			switch c {
			case '"':
				*(*byte)(unsafe.Add(base, p)) = '\\'
				*(*byte)(unsafe.Add(base, p+1)) = '"'
				p += 2
			case '\\':
				*(*byte)(unsafe.Add(base, p)) = '\\'
				*(*byte)(unsafe.Add(base, p+1)) = '\\'
				p += 2
			case '\n':
				*(*byte)(unsafe.Add(base, p)) = '\\'
				*(*byte)(unsafe.Add(base, p+1)) = 'n'
				p += 2
			case '\r':
				*(*byte)(unsafe.Add(base, p)) = '\\'
				*(*byte)(unsafe.Add(base, p+1)) = 'r'
				p += 2
			case '\t':
				*(*byte)(unsafe.Add(base, p)) = '\\'
				*(*byte)(unsafe.Add(base, p+1)) = 't'
				p += 2
			case '\b':
				*(*byte)(unsafe.Add(base, p)) = '\\'
				*(*byte)(unsafe.Add(base, p+1)) = 'b'
				p += 2
			case '\f':
				*(*byte)(unsafe.Add(base, p)) = '\\'
				*(*byte)(unsafe.Add(base, p+1)) = 'f'
				p += 2
			default:
				*(*byte)(unsafe.Add(base, p)) = '\\'
				*(*byte)(unsafe.Add(base, p+1)) = 'u'
				*(*byte)(unsafe.Add(base, p+2)) = '0'
				*(*byte)(unsafe.Add(base, p+3)) = '0'
				*(*byte)(unsafe.Add(base, p+4)) = hexDigit(c >> 4)
				*(*byte)(unsafe.Add(base, p+5)) = hexDigit(c & 15)
				p += 6
			}
		}
		*(*byte)(unsafe.Add(base, p)) = '"'
		return dst[:p+1]
	}
	mask := uint64(stage1.GatherBits(stage1.HasEscapeWord(number.LoadLittle64(src))))
	if n > 8 {
		lanes := uint64(
			stage1.GatherBits(stage1.HasEscapeWord(number.LoadLittle64(unsafe.Add(src, n-8)))),
		)
		mask |= (lanes >> uint(16-n)) << 8
	}
	pos := 0
	for mask != 0 {
		next := bits.TrailingZeros64(mask)
		if next > pos {
			run := next - pos
			copyPlainRun(unsafe.Add(base, out), unsafe.Add(src, pos), run)
			out += run
		}
		c := *(*byte)(unsafe.Add(src, next))
		switch c {
		case '"':
			*(*byte)(unsafe.Add(base, out)) = '\\'
			*(*byte)(unsafe.Add(base, out+1)) = '"'
			out += 2
		case '\\':
			*(*byte)(unsafe.Add(base, out)) = '\\'
			*(*byte)(unsafe.Add(base, out+1)) = '\\'
			out += 2
		case '\n':
			*(*byte)(unsafe.Add(base, out)) = '\\'
			*(*byte)(unsafe.Add(base, out+1)) = 'n'
			out += 2
		case '\r':
			*(*byte)(unsafe.Add(base, out)) = '\\'
			*(*byte)(unsafe.Add(base, out+1)) = 'r'
			out += 2
		case '\t':
			*(*byte)(unsafe.Add(base, out)) = '\\'
			*(*byte)(unsafe.Add(base, out+1)) = 't'
			out += 2
		case '\b':
			*(*byte)(unsafe.Add(base, out)) = '\\'
			*(*byte)(unsafe.Add(base, out+1)) = 'b'
			out += 2
		case '\f':
			*(*byte)(unsafe.Add(base, out)) = '\\'
			*(*byte)(unsafe.Add(base, out+1)) = 'f'
			out += 2
		default:
			*(*byte)(unsafe.Add(base, out)) = '\\'
			*(*byte)(unsafe.Add(base, out+1)) = 'u'
			*(*byte)(unsafe.Add(base, out+2)) = '0'
			*(*byte)(unsafe.Add(base, out+3)) = '0'
			*(*byte)(unsafe.Add(base, out+4)) = hexDigit(c >> 4)
			*(*byte)(unsafe.Add(base, out+5)) = hexDigit(c & 15)
			out += 6
		}
		pos = next + 1
		mask &= mask - 1
	}
	if pos < n {
		copyPlainRun(unsafe.Add(base, out), unsafe.Add(src, pos), n-pos)
		out += n - pos
	}
	*(*byte)(unsafe.Add(base, out)) = '"'
	return dst[:out+1]
}

// appendJSONStringLong appends a quoted, escaped string of length at least
// 17. Plain runs use the escape kernel. Escapes and the tail use the byte
// switch.
func appendJSONStringLong(dst []byte, s []byte) []byte {
	n := len(s)
	// Reserve room for the raw bytes plus quotes. Escape expansion is rare
	// and appends through the normal growth path.
	if cap(dst)-len(dst) < n+2 {
		dst = number.GrowBytes(dst, n+2)
	}
	m := len(dst)
	base := unsafe.Pointer(unsafe.SliceData(dst))
	*(*byte)(unsafe.Add(base, m)) = '"'
	dst = dst[:m+1]
	low := 0
	reserved := false
	for len(s) >= 16 {
		room := cap(dst) - len(dst)
		if room < 16 {
			// Reserve the worst case for the rest so this string grows once.
			dst = growAmortized(dst, 6*len(s)+2)
			room = cap(dst) - len(dst)
		}
		run := min(len(s), room)
		k := sjstrings.EscapePlainRun(s[:run], dst[len(dst):len(dst)+run])
		dst = dst[:len(dst)+k]
		s = s[k:]
		if k >= 4 {
			low = 0
			continue
		}
		low++
		if low >= 3 {
			break
		}
		if k > 0 {
			continue
		}
		if !reserved && cap(dst)-len(dst) < 6*len(s)+2 {
			// An escape starts here. When the worst case does not fit,
			// reserve the exact remaining size so later appends stay put.
			if need := jsonStringEncodedSize(s); cap(dst)-len(dst) < need {
				dst = growAmortized(dst, need)
			}
			reserved = true
		}
		c := s[0]
		switch c {
		case '"':
			dst = append(dst, '\\', '"')
		case '\\':
			dst = append(dst, '\\', '\\')
		case '\n':
			dst = append(dst, '\\', 'n')
		case '\r':
			dst = append(dst, '\\', 'r')
		case '\t':
			dst = append(dst, '\\', 't')
		case '\b':
			dst = append(dst, '\\', 'b')
		case '\f':
			dst = append(dst, '\\', 'f')
		default:
			dst = append(dst, '\\', 'u', '0', '0', hexDigit(c>>4), hexDigit(c&15))
		}
		s = s[1:]
	}
	for _, c := range s {
		if c >= 0x20 && c != '"' && c != '\\' {
			dst = append(dst, c)
			continue
		}
		switch c {
		case '"':
			dst = append(dst, '\\', '"')
		case '\\':
			dst = append(dst, '\\', '\\')
		case '\n':
			dst = append(dst, '\\', 'n')
		case '\r':
			dst = append(dst, '\\', 'r')
		case '\t':
			dst = append(dst, '\\', 't')
		case '\b':
			dst = append(dst, '\\', 'b')
		case '\f':
			dst = append(dst, '\\', 'f')
		default:
			if c < 0x20 {
				dst = append(dst, '\\', 'u', '0', '0', hexDigit(c>>4), hexDigit(c&15))
			} else {
				dst = append(dst, c)
			}
		}
	}
	return append(dst, '"')
}

// appendPlainShortOne tries to write a plain string of length <= 16 at
// base+p and returns the new p when successful.
func appendPlainShortOne(base unsafe.Pointer, p int, s string) (int, bool) {
	l := len(s)
	src := unsafe.Pointer(unsafe.StringData(s))
	basep := unsafe.Add(base, p)
	switch {
	case l >= 8:
		w0 := number.LoadLittle64(src)
		w1 := number.LoadLittle64(unsafe.Add(src, l-8))
		if stage1.HasEscapeWord(w0)|stage1.HasEscapeWord(w1) != 0 {
			return p, false
		}
		*(*byte)(basep) = '"'
		q := unsafe.Add(basep, 1)
		number.PutLittle64(q, w0)
		number.PutLittle64(unsafe.Add(q, l-8), w1)
		*(*byte)(unsafe.Add(basep, l+1)) = '"'
		return p + l + 2, true
	case l >= 4:
		l0 := number.LoadLittle32(src)
		l1 := number.LoadLittle32(unsafe.Add(src, l-4))
		w := uint64(l0) | uint64(l1)<<32
		if stage1.HasEscapeWord(w) != 0 {
			return p, false
		}
		*(*byte)(basep) = '"'
		q := unsafe.Add(basep, 1)
		number.PutLittle32(q, l0)
		number.PutLittle32(unsafe.Add(q, l-4), l1)
		*(*byte)(unsafe.Add(basep, l+1)) = '"'
		return p + l + 2, true
	default:
		for k := range l {
			c := *(*byte)(unsafe.Add(src, k))
			if c == '"' || c == '\\' || c < 0x20 {
				return p, false
			}
		}
		*(*byte)(basep) = '"'
		q := unsafe.Add(basep, 1)
		for k := range l {
			*(*byte)(unsafe.Add(q, k)) = *(*byte)(unsafe.Add(src, k))
		}
		*(*byte)(unsafe.Add(basep, l+1)) = '"'
		return p + l + 2, true
	}
}

// appendPlainShortArray writes an array of strings, each at most 32 bytes,
// into the capacity reserved by appendJSONStringArray. Plain elements use
// word-sized loads and stores. Elements with escapes take a scalar loop
// drawing on the reserved escape allowance. It returns false if the spare
// capacity or the allowance runs out, and the caller then uses the general
// writer.
func appendPlainShortArray(dst []byte, values []string, p, extra int) ([]byte, bool) {
	base := unsafe.Pointer(unsafe.SliceData(dst))
	startP := p
	if len(values) == 0 {
		*(*byte)(unsafe.Add(base, p)) = '['
		*(*byte)(unsafe.Add(base, p+1)) = ']'
		return dst[:p+2], true
	}
	for _, s := range values {
		l := len(s)
		*(*byte)(unsafe.Add(base, p)) = ','
		p++
		if l == 0 {
			*(*byte)(unsafe.Add(base, p+0)) = '"'
			*(*byte)(unsafe.Add(base, p+1)) = '"'
			p += 2
			continue
		}
		src := unsafe.Pointer(unsafe.StringData(s))
		basep := unsafe.Add(base, p)
		switch {
		case l <= 16:
			switch {
			case l >= 8:
				w0 := number.LoadLittle64(src)
				w1 := number.LoadLittle64(unsafe.Add(src, l-8))
				if stage1.HasEscapeWord(w0)|stage1.HasEscapeWord(w1) == 0 {
					*(*byte)(basep) = '"'
					q := unsafe.Add(basep, 1)
					number.PutLittle64(q, w0)
					number.PutLittle64(unsafe.Add(q, l-8), w1)
					*(*byte)(unsafe.Add(basep, l+1)) = '"'
					p += l + 2
					continue
				}
			case l >= 4:
				l0 := number.LoadLittle32(src)
				l1 := number.LoadLittle32(unsafe.Add(src, l-4))
				w := uint64(l0) | uint64(l1)<<32
				if stage1.HasEscapeWord(w) == 0 {
					*(*byte)(basep) = '"'
					q := unsafe.Add(basep, 1)
					number.PutLittle32(q, l0)
					number.PutLittle32(unsafe.Add(q, l-4), l1)
					*(*byte)(unsafe.Add(basep, l+1)) = '"'
					p += l + 2
					continue
				}
			default:
				plain := true
				for k := range l {
					c := *(*byte)(unsafe.Add(src, k))
					if c == '"' || c == '\\' || c < 0x20 {
						plain = false
						break
					}
				}
				if plain {
					*(*byte)(basep) = '"'
					q := unsafe.Add(basep, 1)
					for k := range l {
						*(*byte)(unsafe.Add(q, k)) = *(*byte)(unsafe.Add(src, k))
					}
					*(*byte)(unsafe.Add(basep, l+1)) = '"'
					p += l + 2
					continue
				}
			}
		case l <= 24:
			w0 := number.LoadLittle64(src)
			w1 := number.LoadLittle64(unsafe.Add(src, 8))
			w2 := number.LoadLittle64(unsafe.Add(src, l-8))
			if stage1.HasEscapeWord(w0)|stage1.HasEscapeWord(w1)|stage1.HasEscapeWord(w2) == 0 {
				*(*byte)(basep) = '"'
				q := unsafe.Add(basep, 1)
				number.PutLittle64(q, w0)
				number.PutLittle64(unsafe.Add(q, 8), w1)
				number.PutLittle64(unsafe.Add(q, l-8), w2)
				*(*byte)(unsafe.Add(basep, l+1)) = '"'
				p += l + 2
				continue
			}
		default:
			w0 := number.LoadLittle64(src)
			w1 := number.LoadLittle64(unsafe.Add(src, 8))
			w2 := number.LoadLittle64(unsafe.Add(src, l-16))
			w3 := number.LoadLittle64(unsafe.Add(src, l-8))
			if stage1.HasEscapeWord(
				w0,
			)|stage1.HasEscapeWord(
				w1,
			)|stage1.HasEscapeWord(
				w2,
			)|stage1.HasEscapeWord(
				w3,
			) == 0 {
				*(*byte)(basep) = '"'
				q := unsafe.Add(basep, 1)
				number.PutLittle64(q, w0)
				number.PutLittle64(unsafe.Add(q, 8), w1)
				number.PutLittle64(unsafe.Add(q, l-16), w2)
				number.PutLittle64(unsafe.Add(q, l-8), w3)
				*(*byte)(unsafe.Add(basep, l+1)) = '"'
				p += l + 2
				continue
			}
		}
		if p+6*l+2 > cap(dst) {
			return dst, false
		}
		elemStart := p
		*(*byte)(unsafe.Add(base, p)) = '"'
		p++
		for k := range l {
			c := *(*byte)(unsafe.Add(src, k))
			if c >= 0x20 && c != '"' && c != '\\' {
				*(*byte)(unsafe.Add(base, p)) = c
				p++
				continue
			}
			switch c {
			case '"':
				*(*byte)(unsafe.Add(base, p)) = '\\'
				*(*byte)(unsafe.Add(base, p+1)) = '"'
				p += 2
			case '\\':
				*(*byte)(unsafe.Add(base, p)) = '\\'
				*(*byte)(unsafe.Add(base, p+1)) = '\\'
				p += 2
			case '\n':
				*(*byte)(unsafe.Add(base, p)) = '\\'
				*(*byte)(unsafe.Add(base, p+1)) = 'n'
				p += 2
			case '\r':
				*(*byte)(unsafe.Add(base, p)) = '\\'
				*(*byte)(unsafe.Add(base, p+1)) = 'r'
				p += 2
			case '\t':
				*(*byte)(unsafe.Add(base, p)) = '\\'
				*(*byte)(unsafe.Add(base, p+1)) = 't'
				p += 2
			case '\b':
				*(*byte)(unsafe.Add(base, p)) = '\\'
				*(*byte)(unsafe.Add(base, p+1)) = 'b'
				p += 2
			case '\f':
				*(*byte)(unsafe.Add(base, p)) = '\\'
				*(*byte)(unsafe.Add(base, p+1)) = 'f'
				p += 2
			default:
				*(*byte)(unsafe.Add(base, p)) = '\\'
				*(*byte)(unsafe.Add(base, p+1)) = 'u'
				*(*byte)(unsafe.Add(base, p+2)) = '0'
				*(*byte)(unsafe.Add(base, p+3)) = '0'
				*(*byte)(unsafe.Add(base, p+4)) = hexDigit(c >> 4)
				*(*byte)(unsafe.Add(base, p+5)) = hexDigit(c & 15)
				p += 6
			}
		}
		*(*byte)(unsafe.Add(base, p)) = '"'
		p++
		delta := (p - elemStart) - (l + 2)
		if delta > extra {
			return dst, false
		}
		extra -= delta
	}
	*(*byte)(unsafe.Add(base, startP)) = '['
	*(*byte)(unsafe.Add(base, p)) = ']'
	return dst[:p+1], true
}

// appendPlainLongArray writes an array of plain strings, each longer than
// 32 bytes, into the capacity reserved by appendJSONStringArray. An escape
// makes it return false and the caller uses the general writer.
//
//nolint:unused // used by the amd64 and fallback long-array seams.
func appendPlainLongArray(dst []byte, values []string, p int) ([]byte, bool) {
	base := unsafe.Pointer(unsafe.SliceData(dst))
	*(*byte)(unsafe.Add(base, p)) = '['
	p++
	for i := range values {
		s := values[i]
		l := len(s)
		if i != 0 {
			*(*byte)(unsafe.Add(base, p)) = ','
			p++
		}
		src := unsafe.Pointer(unsafe.StringData(s))
		basep := unsafe.Add(base, p)
		*(*byte)(basep) = '"'
		*(*byte)(unsafe.Add(basep, l+1)) = '"'
		k := escapePlainRunPtr(src, unsafe.Add(basep, 1), l)
		if k != l {
			if k < l&^15 {
				return dst, false
			}
			q := unsafe.Add(basep, 1)
			for off := k; off < l; off++ {
				c := *(*byte)(unsafe.Add(src, off))
				if c == '"' || c == '\\' || c < 0x20 {
					return dst, false
				}
				*(*byte)(unsafe.Add(q, off)) = c
			}
		}
		p += l + 2
	}
	*(*byte)(unsafe.Add(base, p)) = ']'
	return dst[:p+1], true
}

// appendJSONStringArray appends values as a JSON array of quoted, escaped
// strings. It reserves the unescaped size plus a small escape allowance once,
// then checks capacity per element after an escaped element has grown the
// buffer. ok is false on length overflow.
func appendJSONStringArray(dst []byte, values []string) ([]byte, bool) {
	start := len(dst)
	count := len(values)
	const maxInt = int(^uint(0) >> 1)
	if count > (maxInt-2)/3 {
		return dst, false
	}
	total := 2 + 3*count
	longCount := 0
	for _, s := range values {
		l := len(s)
		if l > maxInt-total {
			return dst, false
		}
		longCount += number.BoolToInt(l > 32)
		total += l
	}
	allShort := count > 0 && longCount == 0
	allLong := count > 0 && longCount == count
	slack := total / 16
	if total > maxInt-slack {
		return dst, false
	}
	reserve := total + slack
	if allLong {
		// The plain long writer fills exactly the unescaped array length.
		// Escapes fall back to the general writer, which grows as needed.
		reserve = total
	}
	if cap(dst)-start < reserve {
		dst = number.GrowBytes(dst, reserve)
	}
	if allShort {
		if out, ok := appendPlainShortArray(dst, values, start, slack+1); ok {
			return out, true
		}
	} else if allLong {
		if out, ok := tryPlainLongArray(dst, values, start); ok {
			return out, true
		}
	}
	p := start
	base := unsafe.Pointer(unsafe.SliceData(dst))
	capTotal := cap(dst)
	*(*byte)(unsafe.Add(base, p)) = '['
	p++
	dirty := false
	for i := range values {
		s := values[i]
		l := len(s)
		if dirty {
			need := l + 3
			if i != 0 {
				need++
			}
			if capTotal-p < need {
				dst = number.GrowBytes(dst[:p], need)
				base = unsafe.Pointer(unsafe.SliceData(dst))
				capTotal = cap(dst)
			}
		}
		if i != 0 {
			*(*byte)(unsafe.Add(base, p)) = ','
			p++
		}
		if l == 0 {
			*(*byte)(unsafe.Add(base, p+0)) = '"'
			*(*byte)(unsafe.Add(base, p+1)) = '"'
			p += 2
			continue
		}
		src := unsafe.Pointer(unsafe.StringData(s))
		if l > 32 {
			elemStart := p
			basep := unsafe.Add(base, p)
			*(*byte)(basep) = '"'
			*(*byte)(unsafe.Add(basep, l+1)) = '"'
			k := escapePlainRunPtr(src, unsafe.Add(basep, 1), l)
			if k == l {
				p += l + 2
				continue
			}
			fullChunks := l &^ 15
			if k >= fullChunks {
				off := k
				q := unsafe.Add(basep, 1)
				for off < l {
					c := *(*byte)(unsafe.Add(src, off))
					if c == '"' || c == '\\' || c < 0x20 {
						break
					}
					*(*byte)(unsafe.Add(q, off)) = c
					off++
				}
				if off == l {
					p += l + 2
					continue
				}
			}
			dst = appendJSONStringLong(dst[:elemStart], unsafe.Slice((*byte)(src), l))
			p = len(dst)
			base = unsafe.Pointer(unsafe.SliceData(dst))
			capTotal = cap(dst)
			dirty = true
			continue
		}
		if l <= 16 {
			if next, ok := appendPlainShortOne(base, p, s); ok {
				p = next
				continue
			}
			dst = appendJSONStringEscapedShort(dst[:p], unsafe.Slice((*byte)(src), l))
			p = len(dst)
			base = unsafe.Pointer(unsafe.SliceData(dst))
			capTotal = cap(dst)
			dirty = true
			continue
		}
		if l <= 24 {
			w0 := number.LoadLittle64(src)
			w1 := number.LoadLittle64(unsafe.Add(src, 8))
			w2 := number.LoadLittle64(unsafe.Add(src, l-8))
			if stage1.HasEscapeWord(w0)|stage1.HasEscapeWord(w1)|stage1.HasEscapeWord(w2) == 0 {
				basep := unsafe.Add(base, p)
				*(*byte)(basep) = '"'
				q := unsafe.Add(basep, 1)
				number.PutLittle64(q, w0)
				number.PutLittle64(unsafe.Add(q, 8), w1)
				number.PutLittle64(unsafe.Add(q, l-8), w2)
				*(*byte)(unsafe.Add(basep, l+1)) = '"'
				p += l + 2
				continue
			}
			dst = appendJSONStringLong(dst[:p], unsafe.Slice((*byte)(src), l))
			p = len(dst)
			base = unsafe.Pointer(unsafe.SliceData(dst))
			capTotal = cap(dst)
			dirty = true
			continue
		}
		if writePlainQuoted(unsafe.Add(base, p), src, l) {
			p += l + 2
			continue
		}
		dst = appendJSONStringLong(dst[:p], unsafe.Slice((*byte)(src), l))
		p = len(dst)
		base = unsafe.Pointer(unsafe.SliceData(dst))
		capTotal = cap(dst)
		dirty = true
	}
	if p >= capTotal {
		dst = number.GrowBytes(dst[:p], 1)
		base = unsafe.Pointer(unsafe.SliceData(dst))
	}
	*(*byte)(unsafe.Add(base, p)) = ']'
	return dst[:p+1], true
}

func hexDigit(v byte) byte {
	if v < 10 {
		return '0' + v
	}
	return 'a' + v - 10
}

func escapePlainRunPtr(src unsafe.Pointer, dst unsafe.Pointer, n int) int {
	return sjstrings.EscapePlainRun(
		unsafe.Slice((*byte)(src), n),
		unsafe.Slice((*byte)(dst), n),
	)
}

// escapeJSONString escapes bytes for debug tape output.
func escapeJSONString(b []byte) string {
	var out []byte
	for _, c := range b {
		switch c {
		case '\b':
			out = append(out, '\\', 'b')
		case '\f':
			out = append(out, '\\', 'f')
		case '\n':
			out = append(out, '\\', 'n')
		case '\r':
			out = append(out, '\\', 'r')
		case '"':
			out = append(out, '\\', '"')
		case '\t':
			out = append(out, '\\', 't')
		case '\\':
			out = append(out, '\\', '\\')
		default:
			if c <= 0x1F {
				out = fmt.Appendf(out, "\\u%04x", c)
			} else {
				out = append(out, c)
			}
		}
	}
	return string(out)
}
