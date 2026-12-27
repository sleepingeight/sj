package decode

// JSON validation kernels: syntax-free token checks for escapes and numbers,
// the index-driven jsonValue.Validate walk that UnmarshalJSON uses, and the
// single-pass ValidJSON scanner that json.Valid uses.

import (
	"bytes"
	"math"
	"math/bits"
	"strconv"
	"unsafe"

	"github.com/sleepingeight/sj"
	"github.com/sleepingeight/sj/internal/number"
	"github.com/sleepingeight/sj/internal/scan"
	sjstrings "github.com/sleepingeight/sj/internal/strings"
)

// validateEscapedString validates JSON escapes in the string token
// b[start:end], including the quotes. The scanner already validated UTF-8 and
// controls for regular parsing. Unpaired UTF-16 surrogate escapes are valid
// syntax and decode to U+FFFD, as in encoding/json.
func validateEscapedString(b []byte, start, end int) error {
	last := end - 1 // closing quote offset
	i := start + 1
	for i < last {
		if b[i] != '\\' {
			p := bytes.IndexByte(b[i:last], '\\')
			if p < 0 {
				return nil
			}
			i += p
		}
		if i+1 >= last {
			return errAt(sj.CodeString, int64(i))
		}
		c := b[i+1]
		if c != 'u' {
			if _, ok := sjstrings.SimpleEscapeResult(c); !ok {
				return errAt(sj.CodeString, int64(i))
			}
			i += 2
			continue
		}
		_, n, err := sjstrings.ParseUnicodeEscape(b, i, last)
		if err != nil {
			return err
		}
		i = n
	}
	return nil
}

// validateStringBackslash checks the string body between start and last for a
// backslash. It does not scan each byte in the common no-escape case.
func validateStringBackslash(b []byte, start, last int) error {
	length := last - start
	if length <= 0 {
		return nil
	}
	if length <= 8 && start+8 <= len(b) {
		w := *(*uint64)(unsafe.Pointer(&b[start]))
		mask := ^uint64(0) >> (64 - 8*uint(length))
		if m := scan.EqMaskBytes(w, '\\') & mask; m != 0 {
			return validateEscapedString(b, start-1, last+1)
		}
		return nil
	}
	if p := bytes.IndexByte(b[start:last], '\\'); p >= 0 {
		return validateEscapedString(b, start-1, last+1)
	}
	return nil
}

// validateNumberValue checks numeric tokens. Common tokens with a provably
// finite decimal magnitude avoid a full double parse. The code parses long
// integers and large exponents as doubles, so overflow to infinity reports
// CodeNumber.
func validateNumberValue(b []byte, start, end int) error {
	p := start
	if b[p] == '-' {
		p++
	}
	intStart := p
	for p < end && b[p] >= '0' && b[p] <= '9' {
		p++
	}
	intDigits := p - intStart
	q := p
	needDouble := intDigits > 300
	if !needDouble {
		if q < end && b[q] == '.' {
			q++
			fracStart := q
			for q < end && b[q] >= '0' && b[q] <= '9' {
				q++
			}
			if q == fracStart {
				return errAt(sj.CodeNumber, int64(start))
			}
		}
		if q < end && (b[q] == 'e' || b[q] == 'E') {
			q++
			if q < end && (b[q] == '+' || b[q] == '-') {
				q++
			}
			expStart := q
			for q < end && b[q] >= '0' && b[q] <= '9' {
				q++
			}
			expDigits := q - expStart
			if expDigits == 0 {
				return errAt(sj.CodeNumber, int64(start))
			}
			if expDigits > 2 || intDigits > 200 {
				needDouble = true
			}
		}
	}
	if !needDouble {
		return nil
	}
	f, err := strconv.ParseFloat(string(b[start:end]), 64)
	if err != nil && math.IsInf(f, 0) {
		return errAt(sj.CodeNumber, int64(start))
	}
	return nil
}

// validateNumberQuick accepts a well-formed number with a provably finite
// magnitude. It returns false for unusual input. The caller then runs the
// exact ScanNumberStatus path and keeps its error code and offset.
func validateNumberQuick(bp unsafe.Pointer, start, n int, c byte) bool {
	p := start
	if c == '-' {
		p++
		if p >= n {
			return false
		}
		c = *(*byte)(unsafe.Add(bp, uintptr(p)))
	}
	intStart := p
	switch {
	case c == '0':
		p++
	case c >= '1' && c <= '9':
		p++
		for p+8 <= n {
			chunk := *(*uint64)(unsafe.Add(bp, uintptr(p)))
			non := number.MarkNonDigits(chunk)
			if non != 0 {
				p += int(bits.TrailingZeros64(non) >> 3)
				goto intDone
			}
			p += 8
		}
		for p < n {
			d := *(*byte)(unsafe.Add(bp, uintptr(p)))
			if d < '0' || d > '9' {
				break
			}
			p++
		}
	default:
		return false
	}
intDone:
	intDigits := p - intStart
	if p < n && *(*byte)(unsafe.Add(bp, uintptr(p))) == '.' {
		p++
		if p >= n {
			return false
		}
		d := *(*byte)(unsafe.Add(bp, uintptr(p)))
		if d < '0' || d > '9' {
			return false
		}
		p++
		for p+8 <= n {
			chunk := *(*uint64)(unsafe.Add(bp, uintptr(p)))
			non := number.MarkNonDigits(chunk)
			if non != 0 {
				p += int(bits.TrailingZeros64(non) >> 3)
				goto fracDone
			}
			p += 8
		}
		for p < n {
			d = *(*byte)(unsafe.Add(bp, uintptr(p)))
			if d < '0' || d > '9' {
				break
			}
			p++
		}
	}
fracDone:
	if p < n {
		e := *(*byte)(unsafe.Add(bp, uintptr(p)))
		if e == 'e' || e == 'E' {
			p++
			if p < n {
				sign := *(*byte)(unsafe.Add(bp, uintptr(p)))
				if sign == '+' || sign == '-' {
					p++
				}
			}
			expStart := p
			for p < n {
				d := *(*byte)(unsafe.Add(bp, uintptr(p)))
				if d < '0' || d > '9' {
					break
				}
				p++
			}
			expDigits := p - expStart
			if expDigits == 0 || expDigits > 2 || intDigits > 200 {
				return false
			}
			if p < n && !number.NumberTerminators[*(*byte)(unsafe.Add(bp, uintptr(p)))] {
				return false
			}
			return true
		}
		if !number.NumberTerminators[e] {
			return false
		}
	}
	return intDigits <= 300
}

// validationStack records the container kind at each nesting depth.
type validationStack struct {
	small [16]uint8
	heap  []uint8
}

func (s *validationStack) set(depth int, isArray bool) {
	v := uint8(0)
	if isArray {
		v = 1
	}
	if depth <= len(s.small) {
		s.small[depth-1] = v
		return
	}
	idx := depth - len(s.small) - 1
	if idx >= len(s.heap) {
		grow := make([]uint8, idx+1, (idx+1)*2)
		copy(grow, s.heap)
		s.heap = grow
	}
	s.heap[idx] = v
}

func (s *validationStack) isArray(depth int) bool {
	if depth <= len(s.small) {
		return s.small[depth-1] != 0
	}
	return s.heap[depth-len(s.small)-1] != 0
}

// validateWalk checks the token indexes iteratively with a fixed
// container-kind stack.
func validateWalk(it *iterator, start int) (int, error) {
	n := it.n
	count := it.idxLen
	b := it.b[:n]
	bp := unsafe.Pointer(unsafe.SliceData(b))
	idxp := unsafe.Pointer(unsafe.SliceData(it.idx))
	base := int(it.base)
	maxDepth := int(it.maxDepth & depthMask)
	noBackslash := it.noBackslash
	pos := start
	depth := 0
	var stack validationStack
	var off, end, q, kend, co int
	var c, sc byte

	if pos >= count {
		return 0, errAt(sj.CodeIncomplete, int64(n))
	}

value:
	off = int(*(*uint32)(unsafe.Add(idxp, uintptr(pos)*4))) - base
	c = *(*byte)(unsafe.Add(bp, uintptr(off)))

valueSwitch:
	switch c {
	case '{':
		depth++
		if depth > maxDepth {
			return 0, errAt(sj.CodeDepth, int64(off))
		}
		stack.set(depth, false)
		pos++
		if pos >= count {
			return 0, errAt(sj.CodeIncomplete, int64(n))
		}
		q = int(*(*uint32)(unsafe.Add(idxp, uintptr(pos)*4))) - base
		if *(*byte)(unsafe.Add(bp, uintptr(q))) == '}' {
			depth--
			pos++
			goto afterValue
		}
		if *(*byte)(unsafe.Add(bp, uintptr(q))) != '"' {
			return 0, errAt(sj.CodeSyntax, int64(q))
		}
		if pos+1 >= count {
			return 0, errAt(sj.CodeUnclosedString, int64(n))
		}
		kend = int(*(*uint32)(unsafe.Add(idxp, uintptr(pos+1)*4))) - base + 1
		if kend > n || uint(q) >= uint(kend) {
			return 0, errAt(sj.CodeSyntax, int64(q))
		}
		if !noBackslash {
			if err := validateStringBackslash(b, q+1, kend-1); err != nil {
				return 0, err
			}
		}
		pos += 2
		if pos >= count {
			return 0, errAt(sj.CodeIncomplete, int64(n))
		}
		co = int(*(*uint32)(unsafe.Add(idxp, uintptr(pos)*4))) - base
		if *(*byte)(unsafe.Add(bp, uintptr(co))) != ':' {
			return 0, errAt(sj.CodeSyntax, int64(co))
		}
		pos++
		if pos >= count {
			return 0, errAt(sj.CodeIncomplete, int64(n))
		}
		goto value
	case '[':
		depth++
		if depth > maxDepth {
			return 0, errAt(sj.CodeDepth, int64(off))
		}
		stack.set(depth, true)
		pos++
		if pos >= count {
			return 0, errAt(sj.CodeIncomplete, int64(n))
		}
		q = int(*(*uint32)(unsafe.Add(idxp, uintptr(pos)*4))) - base
		if *(*byte)(unsafe.Add(bp, uintptr(q))) == ']' {
			depth--
			pos++
			goto afterValue
		}
		off = q
		c = *(*byte)(unsafe.Add(bp, uintptr(off)))
		goto valueSwitch
	case '"':
		if pos+1 >= count {
			return 0, errAt(sj.CodeUnclosedString, int64(n))
		}
		end = int(*(*uint32)(unsafe.Add(idxp, uintptr(pos+1)*4))) - base + 1
		if end > n || uint(off) >= uint(end) {
			return 0, errAt(sj.CodeSyntax, int64(off))
		}
		if !noBackslash {
			if err := validateStringBackslash(b, off+1, end-1); err != nil {
				return 0, err
			}
		}
		pos += 2
	case 't', 'f', 'n':
		k, length := atomKindAt(b, off, n)
		if k == scalarNone {
			return 0, errAt(sj.CodeLiteral, int64(off))
		}
		if end := off + length; end < n &&
			!isJSONSpaceOrDelimiter(*(*byte)(unsafe.Add(bp, uintptr(end)))) {
			return 0, errAt(sj.CodeLiteral, int64(off))
		}
		pos++
	default:
		if c >= '1' && c <= '9' && off+8 <= n {
			chunk := *(*uint64)(unsafe.Add(bp, uintptr(off)))
			non := number.MarkNonDigits(chunk)
			if non != 0 {
				cnt := int(bits.TrailingZeros64(non) >> 3)
				if number.NumberTerminators[*(*byte)(unsafe.Add(bp, uintptr(off+cnt)))] {
					pos++
					goto afterValue
				}
			} else if off+8 == n ||
				number.NumberTerminators[*(*byte)(unsafe.Add(bp, uintptr(off+8)))] {
				pos++
				goto afterValue
			}
		}
		if c != '-' && (c < '0' || c > '9') {
			return 0, errAt(sj.CodeSyntax, int64(off))
		}
		if !validateNumberQuick(bp, off, n, c) {
			end, code, eo := number.ScanNumberStatus(b, off, n)
			if code != sj.CodeOK {
				return 0, errAt(code, eo)
			}
			if err := validateNumberValue(b, off, end); err != nil {
				return 0, err
			}
		}
		pos++
	}

afterValue:
	if depth == 0 {
		return pos, nil
	}
	if pos >= count {
		return 0, errAt(sj.CodeIncomplete, int64(n))
	}
	q = int(*(*uint32)(unsafe.Add(idxp, uintptr(pos)*4))) - base
	sc = *(*byte)(unsafe.Add(bp, uintptr(q)))
	if stack.isArray(depth) {
		if sc == ']' {
			depth--
			pos++
			goto afterValue
		}
		if sc != ',' {
			return 0, errAt(sj.CodeSyntax, int64(q))
		}
		pos++
		if pos >= count {
			return 0, errAt(sj.CodeSyntax, int64(n))
		}
		goto value
	}
	if sc == '}' {
		depth--
		pos++
		goto afterValue
	}
	if sc != ',' {
		return 0, errAt(sj.CodeSyntax, int64(q))
	}
	pos++
	if pos >= count {
		return 0, errAt(sj.CodeSyntax, int64(n))
	}
	q = int(*(*uint32)(unsafe.Add(idxp, uintptr(pos)*4))) - base
	if *(*byte)(unsafe.Add(bp, uintptr(q))) != '"' {
		return 0, errAt(sj.CodeSyntax, int64(q))
	}
	if pos+1 >= count {
		return 0, errAt(sj.CodeUnclosedString, int64(n))
	}
	kend = int(*(*uint32)(unsafe.Add(idxp, uintptr(pos+1)*4))) - base + 1
	if kend > n || uint(q) >= uint(kend) {
		return 0, errAt(sj.CodeSyntax, int64(q))
	}
	if !noBackslash {
		if err := validateStringBackslash(b, q+1, kend-1); err != nil {
			return 0, err
		}
	}
	pos += 2
	if pos >= count {
		return 0, errAt(sj.CodeIncomplete, int64(n))
	}
	co = int(*(*uint32)(unsafe.Add(idxp, uintptr(pos)*4))) - base
	if *(*byte)(unsafe.Add(bp, uintptr(co))) != ':' {
		return 0, errAt(sj.CodeSyntax, int64(co))
	}
	pos++
	if pos >= count {
		return 0, errAt(sj.CodeIncomplete, int64(n))
	}
	goto value
}

// Validate walks the subtree rooted at v and checks JSON grammar, escapes,
// and nesting limits without consuming the value.
func (v jsonValue) Validate() error {
	if v.it == nil {
		return errAt(sj.CodeIncomplete, 0)
	}
	pos, err := validateWalk(v.it, v.start)
	if err != nil {
		if sj.CodeOf(err).IsFatal() {
			v.it.markDead()
		}
		return err
	}
	if v.start == 0 && pos < v.it.count() {
		return errAt(sj.CodeTrailingContent, int64(v.it.at(pos)))
	}
	return nil
}

// maxValidDepth matches encoding/json's scanner nesting limit.
const maxValidDepth = 10000

// validJSONHexByte marks the ASCII hexadecimal digits accepted in \u escapes.
var validJSONHexByte = func() (t [256]bool) {
	for c := byte('0'); c <= '9'; c++ {
		t[c] = true
	}
	for c := byte('a'); c <= 'f'; c++ {
		t[c] = true
	}
	for c := byte('A'); c <= 'F'; c++ {
		t[c] = true
	}
	return t
}()

// ValidJSON reports whether b is a valid JSON text. It parses b in place in a
// single pass with no padding, copy, or index buffer. Like encoding/json, it
// accepts lone surrogate escapes and out-of-range numbers, enforces the
// 10000-level nesting limit, and rejects a leading UTF-8 BOM. Unlike
// encoding/json.Valid, it also rejects invalid UTF-8 anywhere in b, including
// inside strings, as RFC 8259 section 8.1 requires. This keeps Valid in
// agreement with Unmarshal.
func ValidJSON(b []byte) bool {
	n := len(b)
	i := 0
	depth := 0
	var stackBits uint64
	var stackExtra []uint8

parseValue:
	if i < n && b[i] <= ' ' {
		i = validJSONSpace(b, i, n)
	}
	if i >= n {
		return false
	}
	c := b[i]
	switch c {
	case '{':
		if depth == maxValidDepth {
			return false
		}
		depth++
		if depth <= 64 {
			stackBits &^= 1 << uint(depth-1)
		} else {
			stackExtra = validStackSet(stackExtra, depth, false)
		}
		i++
		if i < n && b[i] <= ' ' {
			i = validJSONSpace(b, i, n)
		}
		if i >= n {
			return false
		}
		c = b[i]
		if c == '}' {
			depth--
			i++
			goto afterValue
		}
		if c != '"' {
			return false
		}
		next, ok := validJSONString(b, i+1)
		if !ok {
			return false
		}
		i = next
		if i < n && b[i] <= ' ' {
			i = validJSONSpace(b, i, n)
		}
		if i >= n || b[i] != ':' {
			return false
		}
		i++
		goto parseValue
	case '[':
		if depth == maxValidDepth {
			return false
		}
		depth++
		if depth <= 64 {
			stackBits |= 1 << uint(depth-1)
		} else {
			stackExtra = validStackSet(stackExtra, depth, true)
		}
		i++
		if i < n && b[i] <= ' ' {
			i = validJSONSpace(b, i, n)
		}
		if i >= n {
			return false
		}
		if b[i] == ']' {
			depth--
			i++
			goto afterValue
		}
		goto parseValue
	case '"':
		next, ok := validJSONString(b, i+1)
		if !ok {
			return false
		}
		i = next
	case 't', 'f', 'n':
		k, length := atomKindAt(b, i, n)
		if k == scalarNone {
			return false
		}
		i += length
	case '-':
		next, ok := validJSONNumber(b, i)
		if !ok {
			return false
		}
		i = next
	default:
		if c < '0' || c > '9' {
			return false
		}
		next, ok := validJSONNumber(b, i)
		if !ok {
			return false
		}
		i = next
	}

afterValue:
	if i < n && b[i] <= ' ' {
		i = validJSONSpace(b, i, n)
	}
	if depth == 0 {
		return i == n
	}
	if i >= n {
		return false
	}
	c = b[i]
	isArr := false
	if depth <= 64 {
		isArr = stackBits&(1<<uint(depth-1)) != 0
	} else {
		isArr = validStackIsArray(stackExtra, depth)
	}
	if isArr {
		switch c {
		case ',':
			i++
			goto parseValue
		case ']':
			depth--
			i++
			goto afterValue
		}
		return false
	}
	switch c {
	case ',':
		i++
		if i < n && b[i] <= ' ' {
			i = validJSONSpace(b, i, n)
		}
		if i >= n || b[i] != '"' {
			return false
		}
		next, ok := validJSONString(b, i+1)
		if !ok {
			return false
		}
		i = next
		if i < n && b[i] <= ' ' {
			i = validJSONSpace(b, i, n)
		}
		if i >= n || b[i] != ':' {
			return false
		}
		i++
		goto parseValue
	case '}':
		depth--
		i++
		goto afterValue
	}
	return false
}

// validJSONSpace skips JSON whitespace starting at i.
func validJSONSpace(b []byte, i, n int) int {
	for i < n && byteClass[b[i]]&bcSpace != 0 {
		i++
	}
	return i
}

// validJSONDigits skips ASCII digits starting at i and returns the index of
// the first byte that is not a digit.
func validJSONDigits(b []byte, i int) int {
	n := len(b)
	p := unsafe.Pointer(unsafe.SliceData(b))
	for i+8 <= n {
		non := number.MarkNonDigits(*(*uint64)(unsafe.Add(p, i)))
		if non != 0 {
			return i + int(bits.TrailingZeros64(non)>>3)
		}
		i += 8
	}
	for i < n && b[i] >= '0' && b[i] <= '9' {
		i++
	}
	return i
}

// validJSONNumber scans a JSON number starting at b[i]. It checks the number
// grammar only. The caller rejects a non-delimiter after the returned end.
func validJSONNumber(b []byte, i int) (int, bool) {
	n := len(b)
	c := b[i]
	if c == '-' {
		i++
		if i >= n {
			return 0, false
		}
		c = b[i]
	}
	switch {
	case c == '0':
		i++
	case c >= '1' && c <= '9':
		i = validJSONDigits(b, i+1)
	default:
		return 0, false
	}
	if i < n && b[i] == '.' {
		i++
		if i >= n || b[i] < '0' || b[i] > '9' {
			return 0, false
		}
		i = validJSONDigits(b, i+1)
	}
	if i < n && (b[i] == 'e' || b[i] == 'E') {
		i++
		if i < n && (b[i] == '+' || b[i] == '-') {
			i++
		}
		if i >= n || b[i] < '0' || b[i] > '9' {
			return 0, false
		}
		i = validJSONDigits(b, i+1)
	}
	return i, true
}

// validJSONUTF8 validates the UTF-8 sequence starting at b[i] and returns the
// index just past it.
func validJSONUTF8(b []byte, i int) (int, bool) {
	n := len(b)
	c := b[i]
	switch {
	case c < 0xC2:
		return 0, false
	case c < 0xE0:
		if i+1 >= n || b[i+1]&0xC0 != 0x80 {
			return 0, false
		}
		return i + 2, true
	case c < 0xF0:
		if i+2 >= n {
			return 0, false
		}
		c1 := b[i+1]
		if c1&0xC0 != 0x80 || b[i+2]&0xC0 != 0x80 {
			return 0, false
		}
		if (c == 0xE0 && c1 < 0xA0) || (c == 0xED && c1 >= 0xA0) {
			return 0, false
		}
		return i + 3, true
	case c < 0xF5:
		if i+3 >= n {
			return 0, false
		}
		c1 := b[i+1]
		if c1&0xC0 != 0x80 || b[i+2]&0xC0 != 0x80 || b[i+3]&0xC0 != 0x80 {
			return 0, false
		}
		if (c == 0xF0 && c1 < 0x90) || (c == 0xF4 && c1 >= 0x90) {
			return 0, false
		}
		return i + 4, true
	}
	return 0, false
}

// validSpecialMask returns 0x80 in each byte lane of word that may need
// individual attention inside a JSON string. Those bytes are '"', '\\', a
// control byte, and a byte >= 0x80. The mask can set extra lanes where a lane
// less than 0x20 borrowed across lanes. Callers then scan a flagged lane byte
// by byte again. The mask never misses one of those bytes.
func validSpecialMask(word uint64) uint64 {
	const ones = 0x0101010101010101
	vq := word ^ (ones * '"')
	vb := word ^ (ones * '\\')
	ctl := word - (ones * 0x20)
	sp := ((vq-ones)&^vq | (vb-ones)&^vb | ctl&^word) & swarHighs
	return sp | (word & swarHighs)
}

// validJSONString scans the body of a JSON string starting at b[i], just past
// its opening quote. It checks escapes, control bytes, and UTF-8 validity.
func validJSONString(b []byte, i int) (int, bool) {
	n := len(b)
	p := unsafe.Pointer(unsafe.SliceData(b))
	for {
		for i+8 <= n {
			w := *(*uint64)(unsafe.Add(p, i))
			sp := validSpecialMask(w)
			if sp == 0 {
				i += 8
				continue
			}
			k := int(bits.TrailingZeros64(sp) >> 3)
			if *(*byte)(unsafe.Add(p, i+k)) == '"' {
				return i + k + 1, true
			}
			i += k
			break
		}
		if i >= n {
			return 0, false
		}
		c := b[i]
		switch {
		case c == '"':
			return i + 1, true
		case c == '\\':
			i++
			if i >= n {
				return 0, false
			}
			switch b[i] {
			case '"', '\\', '/', 'b', 'f', 'n', 'r', 't':
				i++
			case 'u':
				if i+4 >= n || !validJSONHexByte[b[i+1]] ||
					!validJSONHexByte[b[i+2]] || !validJSONHexByte[b[i+3]] ||
					!validJSONHexByte[b[i+4]] {
					return 0, false
				}
				i += 5
			default:
				return 0, false
			}
		case c < 0x20:
			return 0, false
		case c >= 0x80:
			next, ok := validJSONUTF8(b, i)
			if !ok {
				return 0, false
			}
			i = next
		default:
			i++
		}
	}
}

func validStackSet(extra []uint8, depth int, isArr bool) []uint8 {
	i := depth - 65
	if i >= len(extra) {
		grow := make([]uint8, i+1, max(2*i+1, 16))
		copy(grow, extra)
		extra = grow
	}
	if isArr {
		extra[i] = 1
	} else {
		extra[i] = 0
	}
	return extra
}

func validStackIsArray(extra []uint8, depth int) bool {
	i := depth - 65
	return i < len(extra) && extra[i] != 0
}
