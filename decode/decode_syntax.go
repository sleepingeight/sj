package decode

// Syntax-only validation for encoding/json-compatible entry points.
//
// encoding/json validates the whole input with json.Valid before decode. That
// check is purely syntactic. It accepts numbers whose magnitude overflows
// float64 and lone surrogate escapes. Its unquoter turns those escapes into
// U+FFFD. The walk below uses the same structural indexes. It does range
// checks on numbers and rejects lone surrogates, as encoding/json does. This
// file keeps the index-driven walk, which is an order of magnitude cheaper
// than json.Valid on long inputs. It also matches the stdlib syntax rules
// exactly.

import (
	"math/bits"
	"unsafe"

	"github.com/sleepingeight/sj"
	"github.com/sleepingeight/sj/internal/number"
)

// validateSyntaxWalk checks JSON grammar, escape syntax, and nesting limits
// over the structural indexes. It checks number tokens for syntax only.

// syntaxErr reports a validation error at code and offset. In quiet probe
// mode, for stream chunk lookahead, it returns a static error. It then does
// not allocate a positioned *sj.Error that the caller discards on fallback.
func (it *iterator) syntaxErr(code sj.Code, off int64) error {
	if it.quietErr {
		return errProbeStopped
	}
	return errAt(code, off)
}

// probeErr maps a nested validation error to the quiet probe sentinel.
func (it *iterator) probeErr(err error) error {
	if it.quietErr {
		return errProbeStopped
	}
	return err
}

var errProbeStopped = sj.ErrorAt(sj.CodeIncomplete, -1)

func validateSyntaxWalk(it *iterator, start int) (int, int, error) {
	return validateSyntaxWalkMode(it, start, true)
}

// validateSyntaxWalkGrammar checks JSON grammar, literals, and nesting limits
// over the structural indexes. It does not scan number tokens or string
// escape bodies again. A caller must validate those tokens as it decodes
// them, with number parsers, string unescapers, or validating skips.
func validateSyntaxWalkGrammar(it *iterator, start int) (int, int, error) {
	return validateSyntaxWalkMode(it, start, false)
}

func validateSyntaxWalkMode(it *iterator, start int, checkTokens bool) (int, int, error) {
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
	var strBytes int
	var c, sc byte
	// arrMeta records the extent of every container, keyed by the index of
	// its opening bracket and holding the index of its closing bracket.
	// arrCount holds the exact top-level element or member count of the same
	// container, so counting and skipping are O(1) lookups on nested and
	// recursive documents. Recording costs one append per container open, one
	// increment per finished value, and one store per container close. The
	// scratch belongs to the iterator and is reset, not cleared, so this adds
	// no allocation.
	recordArrays := !it.noArrMeta
	it.buildMetaOnCount = false
	it.metaFromIndex = false
	if recordArrays {
		it.arrMeta = it.arrMeta[:0]
		it.arrCount = it.arrCount[:0]
		it.arrCursor = 0
	}

	if pos >= count {
		return 0, 0, it.syntaxErr(sj.CodeIncomplete, int64(n))
	}

value:
	off = int(*(*uint32)(unsafe.Add(idxp, uintptr(pos)*4))) - base
	c = *(*byte)(unsafe.Add(bp, uintptr(off)))
	if c == '-' || (c >= '0' && c <= '9') {
		if !checkTokens {
			pos++
			goto afterValue
		}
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
		if !validateNumberQuick(bp, off, n, c) {
			_, code, eo := number.ScanNumberStatus(b, off, n)
			if code != sj.CodeOK {
				return 0, 0, it.syntaxErr(code, eo)
			}
			// The code skips range checks on purpose. encoding/json rejects an
			// out-of-range number only when it converts the number to a Go
			// numeric target. Raw targets accept the bytes as they are.
		}
		pos++
		goto afterValue
	}

	switch c {
	case '{':
		depth++
		if depth > maxDepth {
			return 0, 0, it.syntaxErr(sj.CodeDepth, int64(off))
		}
		stack.set(depth, false)
		if recordArrays {
			if depth < len(it.arrEntry) {
				it.arrEntry[depth] = uint32(len(it.arrMeta))
				it.arrMeta = append(it.arrMeta, uint64(uint32(pos))<<32)
				it.arrCount = append(it.arrCount, 0)
				it.arrDepthCount[depth] = 0
			} else {
				it.beginContainerMeta(depth, pos)
			}
		}
		pos++
		if pos >= count {
			return 0, 0, it.syntaxErr(sj.CodeIncomplete, int64(n))
		}
		q = int(*(*uint32)(unsafe.Add(idxp, uintptr(pos)*4))) - base
		if *(*byte)(unsafe.Add(bp, uintptr(q))) == '}' {
			if recordArrays {
				if depth < len(it.arrEntry) {
					idx := it.arrEntry[depth]
					it.arrCount[idx] = it.arrDepthCount[depth]
					it.arrMeta[idx] |= uint64(uint32(pos))
				} else {
					it.closeContainerMeta(depth, pos)
				}
			}
			depth--
			pos++
			goto afterValue
		}
		if *(*byte)(unsafe.Add(bp, uintptr(q))) != '"' {
			return 0, 0, it.syntaxErr(sj.CodeSyntax, int64(q))
		}
		if pos+1 >= count {
			return 0, 0, it.syntaxErr(sj.CodeUnclosedString, int64(n))
		}
		kend = int(*(*uint32)(unsafe.Add(idxp, uintptr(pos+1)*4))) - base + 1
		if kend > n || uint(q) >= uint(kend) {
			return 0, 0, it.syntaxErr(sj.CodeSyntax, int64(q))
		}
		strBytes += kend - q - 2
		if checkTokens && !noBackslash {
			if err := validateStringBackslash(b, q+1, kend-1); err != nil {
				return 0, 0, it.probeErr(err)
			}
		}
		pos += 2
		if pos >= count {
			return 0, 0, it.syntaxErr(sj.CodeIncomplete, int64(n))
		}
		co = int(*(*uint32)(unsafe.Add(idxp, uintptr(pos)*4))) - base
		if *(*byte)(unsafe.Add(bp, uintptr(co))) != ':' {
			return 0, 0, it.syntaxErr(sj.CodeSyntax, int64(co))
		}
		pos++
		if pos >= count {
			return 0, 0, it.syntaxErr(sj.CodeIncomplete, int64(n))
		}
		goto value
	case '[':
		depth++
		if depth > maxDepth {
			return 0, 0, it.syntaxErr(sj.CodeDepth, int64(off))
		}
		stack.set(depth, true)
		if recordArrays {
			if depth < len(it.arrEntry) {
				it.arrEntry[depth] = uint32(len(it.arrMeta))
				it.arrMeta = append(it.arrMeta, uint64(uint32(pos))<<32)
				it.arrCount = append(it.arrCount, 0)
				it.arrDepthCount[depth] = 0
			} else {
				it.beginContainerMeta(depth, pos)
			}
		}
		pos++
		if pos >= count {
			return 0, 0, it.syntaxErr(sj.CodeIncomplete, int64(n))
		}
		q = int(*(*uint32)(unsafe.Add(idxp, uintptr(pos)*4))) - base
		if *(*byte)(unsafe.Add(bp, uintptr(q))) == ']' {
			if recordArrays {
				if depth < len(it.arrEntry) {
					idx := it.arrEntry[depth]
					it.arrCount[idx] = it.arrDepthCount[depth]
					it.arrMeta[idx] |= uint64(uint32(pos))
				} else {
					it.closeContainerMeta(depth, pos)
				}
			}
			depth--
			pos++
			goto afterValue
		}
		goto value
	case '"':
		if pos+1 >= count {
			return 0, 0, it.syntaxErr(sj.CodeUnclosedString, int64(n))
		}
		end = int(*(*uint32)(unsafe.Add(idxp, uintptr(pos+1)*4))) - base + 1
		if end > n || uint(off) >= uint(end) {
			return 0, 0, it.syntaxErr(sj.CodeSyntax, int64(off))
		}
		strBytes += end - off - 2
		if checkTokens && !noBackslash {
			if err := validateStringBackslash(b, off+1, end-1); err != nil {
				return 0, 0, it.probeErr(err)
			}
		}
		pos += 2
	case 't', 'f', 'n':
		k, length := atomKindAt(b, off, n)
		if k == scalarNone {
			return 0, 0, it.syntaxErr(sj.CodeLiteral, int64(off))
		}
		if end := off + length; end < n &&
			!isJSONSpaceOrDelimiter(*(*byte)(unsafe.Add(bp, uintptr(end)))) {
			return 0, 0, it.syntaxErr(sj.CodeLiteral, int64(off))
		}
		pos++
	default:
		return 0, 0, it.syntaxErr(sj.CodeSyntax, int64(off))
	}

afterValue:
	if depth == 0 {
		return pos, strBytes, nil
	}
	if recordArrays {
		if depth < len(it.arrEntry) {
			it.arrDepthCount[depth]++
		} else {
			it.arrCount[*it.arrEntrySlot(depth)]++
		}
	}
	if pos >= count {
		return 0, 0, it.syntaxErr(sj.CodeIncomplete, int64(n))
	}
	q = int(*(*uint32)(unsafe.Add(idxp, uintptr(pos)*4))) - base
	sc = *(*byte)(unsafe.Add(bp, uintptr(q)))
	if stack.isArray(depth) {
		if sc == ']' {
			if recordArrays {
				if depth < len(it.arrEntry) {
					idx := it.arrEntry[depth]
					it.arrCount[idx] = it.arrDepthCount[depth]
					it.arrMeta[idx] |= uint64(uint32(pos))
				} else {
					it.closeContainerMeta(depth, pos)
				}
			}
			depth--
			pos++
			goto afterValue
		}
		if sc != ',' {
			return 0, 0, it.syntaxErr(sj.CodeSyntax, int64(q))
		}
		pos++
		if pos >= count {
			return 0, 0, it.syntaxErr(sj.CodeSyntax, int64(n))
		}
		goto value
	}
	if sc == '}' {
		if recordArrays {
			if depth < len(it.arrEntry) {
				idx := it.arrEntry[depth]
				it.arrCount[idx] = it.arrDepthCount[depth]
				it.arrMeta[idx] |= uint64(uint32(pos))
			} else {
				it.closeContainerMeta(depth, pos)
			}
		}
		depth--
		pos++
		goto afterValue
	}
	if sc != ',' {
		return 0, 0, it.syntaxErr(sj.CodeSyntax, int64(q))
	}
	pos++
	if pos >= count {
		return 0, 0, it.syntaxErr(sj.CodeSyntax, int64(n))
	}
	q = int(*(*uint32)(unsafe.Add(idxp, uintptr(pos)*4))) - base
	if *(*byte)(unsafe.Add(bp, uintptr(q))) != '"' {
		return 0, 0, it.syntaxErr(sj.CodeSyntax, int64(q))
	}
	if pos+1 >= count {
		return 0, 0, it.syntaxErr(sj.CodeUnclosedString, int64(n))
	}
	kend = int(*(*uint32)(unsafe.Add(idxp, uintptr(pos+1)*4))) - base + 1
	if kend > n || uint(q) >= uint(kend) {
		return 0, 0, it.syntaxErr(sj.CodeSyntax, int64(q))
	}
	strBytes += kend - q - 2
	if checkTokens && !noBackslash {
		if err := validateStringBackslash(b, q+1, kend-1); err != nil {
			return 0, 0, it.probeErr(err)
		}
	}
	pos += 2
	if pos >= count {
		return 0, 0, it.syntaxErr(sj.CodeIncomplete, int64(n))
	}
	co = int(*(*uint32)(unsafe.Add(idxp, uintptr(pos)*4))) - base
	if *(*byte)(unsafe.Add(bp, uintptr(co))) != ':' {
		return 0, 0, it.syntaxErr(sj.CodeSyntax, int64(co))
	}
	pos++
	if pos >= count {
		return 0, 0, it.syntaxErr(sj.CodeIncomplete, int64(n))
	}
	goto value
}

// validateSyntaxRoot validates v like validateSyntax. It also reports the byte
// end of the root value and the structural index just past it. A caller that
// needs the raw root bytes or the next index reuses those results and does
// not scan the root value again.
func validateSyntaxRoot(v jsonValue) (rootEnd, rootNext, strBytes int, err error) {
	if v.it == nil {
		return 0, 0, 0, errAt(sj.CodeIncomplete, 0)
	}
	pos, strBytes, err := validateSyntaxWalk(v.it, v.start)
	if err != nil {
		if sj.CodeOf(err).IsFatal() {
			v.it.markDead()
		}
		return 0, 0, 0, err
	}
	if v.start == 0 && pos < v.it.count() {
		return 0, 0, 0, errAt(sj.CodeTrailingContent, int64(v.it.at(pos)))
	}
	rootNext = pos
	rootEnd = rootValueEndByte(v.it, pos)
	return rootEnd, rootNext, strBytes, nil
}

// validateSyntaxRootGrammar is validateSyntaxRoot without the number and
// escape body scans. The decoder validates those tokens as it consumes or
// skips them.
func validateSyntaxRootGrammar(v jsonValue) (rootEnd, rootNext, strBytes int, err error) {
	if v.it == nil {
		return 0, 0, 0, errAt(sj.CodeIncomplete, 0)
	}
	pos, strBytes, err := validateSyntaxWalkGrammar(v.it, v.start)
	if err != nil {
		if sj.CodeOf(err).IsFatal() {
			v.it.markDead()
		}
		return 0, 0, 0, err
	}
	if v.start == 0 && pos < v.it.count() {
		return 0, 0, 0, errAt(sj.CodeTrailingContent, int64(v.it.at(pos)))
	}
	rootNext = pos
	rootEnd = rootValueEndByte(v.it, pos)
	return rootEnd, rootNext, strBytes, nil
}

// validateSkippedTokens validates the number syntax and string escapes inside
// the value at index pos. validateSyntaxWalkGrammar already checked grammar
// and literals over the whole document. This function adds the token checks
// that the walk skipped for regions that the decoder never reads.
func validateSkippedTokens(it *iterator, pos int) error {
	end, err := it.skipValue(pos)
	if err != nil {
		return err
	}
	if end > it.idxLen {
		end = it.idxLen
	}
	n := it.n
	b := it.b[:n]
	bp := unsafe.Pointer(unsafe.SliceData(b))
	idxp := unsafe.Pointer(unsafe.SliceData(it.idx))
	base := int(it.base)
	noBackslash := it.noBackslash
	p := pos
	for p < end {
		off := int(*(*uint32)(unsafe.Add(idxp, uintptr(p)*4))) - base
		c := *(*byte)(unsafe.Add(bp, uintptr(off)))
		switch {
		case c == '"':
			if p+1 >= end {
				return it.syntaxErr(sj.CodeUnclosedString, int64(n))
			}
			closeOff := int(*(*uint32)(unsafe.Add(idxp, uintptr(p+1)*4))) - base
			if !noBackslash {
				if err := validateStringBackslash(b, off+1, closeOff); err != nil {
					return it.probeErr(err)
				}
			}
			p += 2
		case c == '-' || (c >= '0' && c <= '9'):
			if !validateNumberQuick(bp, off, n, c) {
				_, code, eo := number.ScanNumberStatus(b, off, n)
				if code != sj.CodeOK {
					return it.syntaxErr(code, eo)
				}
			}
			p++
		default:
			p++
		}
	}
	return nil
}

// rootValueEndByte returns the byte offset one past the root value whose last
// structural index is pos-1.
func rootValueEndByte(it *iterator, pos int) int {
	last := it.at(pos - 1)
	switch it.b[last] {
	case '}', ']', '"':
		return last + 1
	}
	p := last + 1
	for p < it.n && !isJSONSpaceOrDelimiter(it.b[p]) {
		p++
	}
	return p
}
