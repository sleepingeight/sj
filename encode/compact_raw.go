package encode

import (
	"math/bits"
	"unsafe"

	"github.com/sleepingeight/sj/internal/number"
	"github.com/sleepingeight/sj/internal/scan"
)

// States of the raw JSON compactor.
const (
	rawStateValue    = iota // the parser expects a value
	rawStateArrFirst        // after '[': a value or ']'
	rawStateObjFirst        // after '{': a key string or '}'
	rawStateKey             // after ',' in an object: a key string
	rawStateColon           // after an object key: ':'
	rawStateAfter           // after a value: ',' or the delimiter that ends it
)

// rawSpace marks the insignificant whitespace bytes of JSON.
var rawSpace = [256]bool{' ': true, '\t': true, '\n': true, '\r': true}

// Byte patterns that repeat and need more than one instruction to build. The
// code stores them in variables so each word loop fetches them with one load
// and does not rebuild the pattern for each word.
var (
	rawSwarOnes        = uint64(swarOnes)
	rawSwarQuoteAmpSub = uint64(swarOnes * 0x21)
	rawSwarBackslash   = uint64(swarOnes * 0x5c)
)

// rawEscapeMaskWord returns 0x80 in each byte lane of w that holds '"',
// '\\', a control byte below 0x20, '<', '>', '&', or a high-bit byte.
// A lane above a match can have a spurious mark. The lowest set lane is
// always a real match. ones, qSub, and backXor hold swarOnes, swarOnes*0x21,
// and swarOnes*0x5c for the word loops.
func rawEscapeMaskWord(w, ones, qSub, backXor uint64) uint64 {
	quotesAmpCtrl := ((w ^ (swarOnes * 0x02)) &^ (swarOnes * 0x04)) - qSub
	angles := ((w | (swarOnes * 0x02)) ^ (swarOnes * 0x3e)) - ones
	backslash := (w ^ backXor) - ones
	return (quotesAmpCtrl | angles | backslash | w) & swarHighs
}

func rawGrow(dst []byte, p, extra int) []byte {
	return number.GrowBytes(dst[:p], extra)
}

// rawDigitRun returns the first position at or after i that is not an ASCII
// digit. It advances eight bytes at a time while a full word is digits and
// resolves a partial word with one more load.
func rawDigitRun(srcp unsafe.Pointer, i, n int) int {
	for i+8 <= n {
		w := number.LoadLittle64(unsafe.Add(srcp, i))
		if m := number.MarkNonDigits(w); m != 0 {
			return i + bits.TrailingZeros64(m)>>3
		}
		i += 8
	}
	for i < n && *(*byte)(unsafe.Add(srcp, i))-'0' < 10 {
		i++
	}
	return i
}

// rawSkipSpace returns the first position at or after i that is not JSON
// whitespace. It skips spaces at the start eight at a time.
func rawSkipSpace(src []byte, i int) int {
	n := len(src)
	srcp := unsafe.Pointer(unsafe.SliceData(src))
	for i < n {
		c := src[i]
		if c > ' ' {
			return i
		}
		if c != ' ' {
			if !rawSpace[c] {
				return i
			}
			i++
			continue
		}
		for i+8 <= n {
			w := number.LoadLittle64(unsafe.Add(srcp, i))
			m := scan.GatherBits(eqMaskBytes(w, ' '))
			k := bits.TrailingZeros8(^m)
			i += k
			if k < 8 {
				break
			}
		}
		for i < n && src[i] == ' ' {
			i++
		}
	}
	return i
}

// appendCompactRaw appends the raw JSON value src to dst and removes
// insignificant whitespace. When escapeHTML is true, it escapes HTML-sensitive
// characters inside strings. It always escapes U+2028 and U+2029. When src is
// not valid JSON, it returns dst unchanged and false, so the caller can emit
// the original bytes.
func appendCompactRaw(dst []byte, src []byte, escapeHTML bool) ([]byte, bool) {
	orig := len(dst)
	n := len(src)
	if n == 0 {
		return dst, false
	}
	out, status := appendCompactRawDense(dst[:orig], src, escapeHTML)
	switch status {
	case rawStatusOK:
		return out, true
	case rawStatusNeedPretty:
		if out, ok := appendCompactRawFast(out, src, escapeHTML); ok {
			return out, true
		}
		return appendCompactRawBytewise(out, src, escapeHTML)
	default:
		return appendCompactRawBytewise(dst[:orig], src, escapeHTML)
	}
}

// The dense raw JSON compactor returns these status values.
const (
	rawStatusOK = iota
	rawStatusNeedPretty
	rawStatusFail
)

// appendCompactRawDense compacts dense JSON that has no insignificant
// whitespace outside strings, no escapes, and no HTML-sensitive characters.
// Such input compacts to itself, so the function validates it in place and
// copies the whole value with one copy. It returns rawStatusNeedPretty when
// the input needs the general path and rawStatusFail when the input is invalid.
func appendCompactRawDense(dst []byte, src []byte, escapeHTML bool) ([]byte, int) {
	n := len(src)
	orig := len(dst)
	if n == 0 {
		return dst, rawStatusFail
	}
	srcp := unsafe.Pointer(unsafe.SliceData(src))
	c := *(*byte)(srcp)
	if c <= ' ' {
		return dst[:orig], rawStatusNeedPretty
	}
	var stack [64]bool
	depth := 0
	i := 0
	wantKey := false

	for {
		if wantKey {
			if c != '"' {
				return dst[:orig], rawStatusFail
			}
			ni, st := rawDenseString(srcp, i, n, escapeHTML)
			if st != rawStatusOK {
				return dst[:orig], st
			}
			i = ni
			if i >= n {
				return dst[:orig], rawStatusFail
			}
			c = *(*byte)(unsafe.Add(srcp, i))
			if c != ':' {
				if c <= ' ' {
					return dst[:orig], rawStatusNeedPretty
				}
				return dst[:orig], rawStatusFail
			}
			i++
			if i >= n {
				return dst[:orig], rawStatusFail
			}
			c = *(*byte)(unsafe.Add(srcp, i))
			wantKey = false
			if c <= ' ' {
				return dst[:orig], rawStatusNeedPretty
			}
		}

		switch c {
		case '"':
			ni, st := rawDenseString(srcp, i, n, escapeHTML)
			if st != rawStatusOK {
				return dst[:orig], st
			}
			i = ni
			goto denseAfterValue
		case '{':
			i++
			if i >= n {
				return dst[:orig], rawStatusFail
			}
			c = *(*byte)(unsafe.Add(srcp, i))
			if c == '}' {
				i++
				goto denseAfterClose
			}
			if c <= ' ' {
				return dst[:orig], rawStatusNeedPretty
			}
			if depth >= len(stack) {
				return dst[:orig], rawStatusNeedPretty
			}
			stack[depth] = false
			depth++
			wantKey = true
			continue
		case '[':
			i++
			if i >= n {
				return dst[:orig], rawStatusFail
			}
			c = *(*byte)(unsafe.Add(srcp, i))
			if c == ']' {
				i++
				goto denseAfterClose
			}
			if c <= ' ' {
				return dst[:orig], rawStatusNeedPretty
			}
			if c == '-' || c-'0' < 10 {
				ni, st := rawDenseNumberList(srcp, i, n)
				if st != rawStatusOK {
					return dst[:orig], st
				}
				i = ni
				goto denseAfterValue
			}
			if depth >= len(stack) {
				return dst[:orig], rawStatusNeedPretty
			}
			stack[depth] = true
			depth++
			continue
		case 't':
			if i+4 > n || number.LoadLittle32(unsafe.Add(srcp, i)) != 0x65757274 {
				return dst[:orig], rawStatusFail
			}
			i += 4
		case 'f':
			if i+5 > n || number.LoadLittle32(unsafe.Add(srcp, i)) != 0x736c6166 ||
				*(*byte)(unsafe.Add(srcp, i+4)) != 'e' {
				return dst[:orig], rawStatusFail
			}
			i += 5
		case 'n':
			if i+4 > n || number.LoadLittle32(unsafe.Add(srcp, i)) != 0x6c6c756e {
				return dst[:orig], rawStatusFail
			}
			i += 4
		case '-', '0', '1', '2', '3', '4', '5', '6', '7', '8', '9':
			ni, st := rawDenseNumber(srcp, i, n)
			if st != rawStatusOK {
				return dst[:orig], st
			}
			i = ni
		default:
			return dst[:orig], rawStatusFail
		}

	denseAfterValue:
		if depth == 0 {
			if i >= n {
				goto denseOK
			}
			c = *(*byte)(unsafe.Add(srcp, i))
			if c <= ' ' {
				return dst[:orig], rawStatusNeedPretty
			}
			return dst[:orig], rawStatusFail
		}
		if i >= n {
			return dst[:orig], rawStatusFail
		}
		c = *(*byte)(unsafe.Add(srcp, i))
		if c == ',' {
			i++
			if i >= n {
				return dst[:orig], rawStatusFail
			}
			c = *(*byte)(unsafe.Add(srcp, i))
			if c <= ' ' {
				return dst[:orig], rawStatusNeedPretty
			}
			wantKey = !stack[depth-1]
			continue
		}
		if c == ']' {
			if !stack[depth-1] {
				return dst[:orig], rawStatusFail
			}
			i++
			depth--
			goto denseAfterClose
		}
		if c == '}' {
			if stack[depth-1] {
				return dst[:orig], rawStatusFail
			}
			i++
			depth--
			goto denseAfterClose
		}
		if c <= ' ' || c == 'e' || c == 'E' {
			return dst[:orig], rawStatusNeedPretty
		}
		return dst[:orig], rawStatusFail

	denseAfterClose:
		if depth == 0 {
			if i >= n {
				goto denseOK
			}
			c = *(*byte)(unsafe.Add(srcp, i))
			if c <= ' ' {
				return dst[:orig], rawStatusNeedPretty
			}
			return dst[:orig], rawStatusFail
		}
		if i >= n {
			return dst[:orig], rawStatusFail
		}
		c = *(*byte)(unsafe.Add(srcp, i))
		if c == ',' {
			i++
			if i >= n {
				return dst[:orig], rawStatusFail
			}
			c = *(*byte)(unsafe.Add(srcp, i))
			if c <= ' ' {
				return dst[:orig], rawStatusNeedPretty
			}
			wantKey = !stack[depth-1]
			continue
		}
		if c == ']' {
			if !stack[depth-1] {
				return dst[:orig], rawStatusFail
			}
			i++
			depth--
			goto denseAfterClose
		}
		if c == '}' {
			if stack[depth-1] {
				return dst[:orig], rawStatusFail
			}
			i++
			depth--
			goto denseAfterClose
		}
		if c <= ' ' {
			return dst[:orig], rawStatusNeedPretty
		}
		return dst[:orig], rawStatusFail
	}

denseOK:
	if cap(dst)-orig < n {
		dst = number.GrowBytes(dst[:orig], n)
	}
	out := dst[:orig+n]
	copy(out[orig:], src)
	return out, rawStatusOK
}

// rawDenseString scans the string that starts at the quote at i. It returns
// the index after the quote that ends the string and a status of rawStatusOK,
// rawStatusNeedPretty, or rawStatusFail.
func rawDenseString(srcp unsafe.Pointer, i, n int, escapeHTML bool) (int, int) {
	i++
	ones, qSub, backXor := rawSwarOnes, rawSwarQuoteAmpSub, rawSwarBackslash
	for i+8 <= n {
		w := number.LoadLittle64(unsafe.Add(srcp, i))
		m := rawEscapeMaskWord(w, ones, qSub, backXor)
		if m == 0 {
			i += 8
			continue
		}
		k := bits.TrailingZeros64(m) >> 3
		c := byte(w >> (uint(k) * 8))
		if c == '"' {
			return i + k + 1, rawStatusOK
		}
		if c < 0x20 {
			return 0, rawStatusFail
		}
		if c == '\\' || c >= 0x80 || escapeHTML {
			return 0, rawStatusNeedPretty
		}
		i += k + 1
	}
	for i < n {
		c := *(*byte)(unsafe.Add(srcp, i))
		if c == '"' {
			return i + 1, rawStatusOK
		}
		if c == '\\' || c >= 0x80 {
			return 0, rawStatusNeedPretty
		}
		if c < 0x20 {
			return 0, rawStatusFail
		}
		if escapeHTML && (c == '<' || c == '>' || c == '&') {
			return 0, rawStatusNeedPretty
		}
		i++
	}
	return 0, rawStatusFail
}

// rawDenseNonDigits returns 0x80 in each byte lane of w that is not an ASCII
// digit. Unlike number.MarkNonDigits, the mask is exact for every lane and has
// no carry or borrow between lanes.
func rawDenseNonDigits(w uint64) uint64 {
	v := (w &^ swarHighs) ^ (swarOnes * 0x30)
	return ((v + swarOnes*0x76) | w) & swarHighs
}

// rawDenseNumber validates the JSON number that starts at i and returns the
// index directly after it with rawStatusOK, or a failure status. The common
// case reads one word of the number at a time and loads the word after it
// only when the token reaches that word. When a number reaches the 24-byte
// window edge, the digit-run scanner continues the validation.
func rawDenseNumber(srcp unsafe.Pointer, i, n int) (int, int) {
	if i+25 > n {
		return rawDenseNumberSlow(srcp, i, n)
	}
	p := i
	if *(*byte)(unsafe.Add(srcp, i)) == '-' {
		p++
	}
	w0 := number.LoadLittle64(unsafe.Add(srcp, p))
	nd0 := rawDenseNonDigits(w0)
	t0 := bits.TrailingZeros64(nd0) >> 3
	if t0 < 8 {
		if t0 == 0 {
			return 0, rawStatusFail
		}
		if byte(w0) == '0' && t0 > 1 {
			return 0, rawStatusFail
		}
		if byte(w0>>(t0*8)) != '.' {
			return p + int(t0), rawStatusOK
		}
		// Drop the decimal point lane to find where the fraction ends.
		if m0 := nd0 & (nd0 - 1); m0 != 0 {
			e := int(bits.TrailingZeros64(m0) >> 3)
			if e == int(t0)+1 {
				return 0, rawStatusFail
			}
			return p + e, rawStatusOK
		}
		if t0 == 7 {
			return rawDenseFraction(srcp, p+8, n, true)
		}
		// The fraction digits fill the rest of w0; find the end in w1 or w2.
		q := p + 8
		for range 2 {
			wk := number.LoadLittle64(unsafe.Add(srcp, q))
			ndk := rawDenseNonDigits(wk)
			if ndk != 0 {
				return q + int(bits.TrailingZeros64(ndk)>>3), rawStatusOK
			}
			q += 8
		}
		return rawDenseFraction(srcp, q, n, false)
	}
	if byte(w0) == '0' {
		return 0, rawStatusFail
	}
	w1 := number.LoadLittle64(unsafe.Add(srcp, p+8))
	nd1 := rawDenseNonDigits(w1)
	t1 := bits.TrailingZeros64(nd1) >> 3
	if t1 < 8 {
		d := 8 + int(t1)
		if byte(w1>>(t1*8)) != '.' {
			return p + d, rawStatusOK
		}
		if m1 := nd1 & (nd1 - 1); m1 != 0 {
			e := 8 + int(bits.TrailingZeros64(m1)>>3)
			if e == d+1 {
				return 0, rawStatusFail
			}
			return p + e, rawStatusOK
		}
		return rawDenseFraction(srcp, p+16, n, t1 == 7)
	}
	w2 := number.LoadLittle64(unsafe.Add(srcp, p+16))
	nd2 := rawDenseNonDigits(w2)
	t2 := bits.TrailingZeros64(nd2) >> 3
	if t2 < 8 {
		d := 16 + int(t2)
		if byte(w2>>(t2*8)) != '.' {
			return p + d, rawStatusOK
		}
		if m2 := nd2 & (nd2 - 1); m2 != 0 {
			e := 16 + int(bits.TrailingZeros64(m2)>>3)
			if e == d+1 {
				return 0, rawStatusFail
			}
			return p + e, rawStatusOK
		}
		return rawDenseFraction(srcp, p+24, n, t2 == 7)
	}
	q := rawDigitRun(srcp, p+24, n)
	if q < n && *(*byte)(unsafe.Add(srcp, q)) == '.' {
		return rawDenseFraction(srcp, q+1, n, true)
	}
	return q, rawStatusOK
}

// rawDenseNumberList validates an array of numbers that starts at i, directly
// after the '[' byte, and returns the index after the ']' byte. The array
// puts nothing on the container stack because it holds no nested containers.
// A comma followed directly by another number stays in this loop.
func rawDenseNumberList(srcp unsafe.Pointer, i, n int) (int, int) {
	for {
		ni, st := rawDenseNumber(srcp, i, n)
		if st != rawStatusOK {
			return 0, st
		}
		i = ni
		if i >= n {
			return 0, rawStatusFail
		}
		c := *(*byte)(unsafe.Add(srcp, i))
		if c == ']' {
			return i + 1, rawStatusOK
		}
		if c == 'e' || c == 'E' {
			return 0, rawStatusNeedPretty
		}
		if c != ',' {
			if c <= ' ' {
				return 0, rawStatusNeedPretty
			}
			return 0, rawStatusFail
		}
		i++
		if i >= n {
			return 0, rawStatusFail
		}
		c = *(*byte)(unsafe.Add(srcp, i))
		if c != '-' && c-'0' >= 10 {
			if c <= ' ' {
				return 0, rawStatusNeedPretty
			}
			return 0, rawStatusFail
		}
	}
}

// rawDenseFraction validates the fraction digits that start at i, directly
// after the decimal point, and returns the index past the last digit.
// needDigit reports whether a digit must appear at i.
func rawDenseFraction(srcp unsafe.Pointer, i, n int, needDigit bool) (int, int) {
	if i+8 > n {
		return rawDenseFractionSlow(srcp, i, n, needDigit)
	}
	for {
		w := number.LoadLittle64(unsafe.Add(srcp, i))
		nd := number.MarkNonDigits(w)
		if nd != 0 {
			k := int(bits.TrailingZeros64(nd) >> 3)
			if k == 0 && needDigit {
				return 0, rawStatusFail
			}
			return i + k, rawStatusOK
		}
		needDigit = false
		i += 8
		if i+8 > n {
			return rawDenseFractionSlow(srcp, i, n, false)
		}
	}
}

// rawDenseFractionSlow validates fraction digits near the end of input.
func rawDenseFractionSlow(srcp unsafe.Pointer, i, n int, needDigit bool) (int, int) {
	if i < n && *(*byte)(unsafe.Add(srcp, i))-'0' <= 9 {
		i++
	} else if needDigit {
		return 0, rawStatusFail
	}
	for i < n {
		c := *(*byte)(unsafe.Add(srcp, i))
		if c-'0' > 9 {
			return i, rawStatusOK
		}
		i++
	}
	return i, rawStatusOK
}

// rawDenseNumberSlow validates a number that ends within eight bytes of the
// input end.
func rawDenseNumberSlow(srcp unsafe.Pointer, i, n int) (int, int) {
	c := *(*byte)(unsafe.Add(srcp, i))
	if c == '-' {
		i++
		if i >= n {
			return 0, rawStatusFail
		}
		c = *(*byte)(unsafe.Add(srcp, i))
	}
	switch {
	case c == '0':
		i++
		if i < n {
			c = *(*byte)(unsafe.Add(srcp, i))
			if c-'0' <= 9 {
				return 0, rawStatusFail
			}
		}
	case c-'1' < 9:
		i++
		for i < n {
			c = *(*byte)(unsafe.Add(srcp, i))
			if c-'0' > 9 {
				break
			}
			i++
		}
	default:
		return 0, rawStatusFail
	}
	if i < n && *(*byte)(unsafe.Add(srcp, i)) == '.' {
		return rawDenseFractionSlow(srcp, i+1, n, true)
	}
	return i, rawStatusOK
}

// rawSkipWS returns the first position at or after i that is not JSON
// whitespace. It skips a single space directly. It advances eight bytes at a
// time for a run of spaces.
func rawSkipWS(srcp unsafe.Pointer, i, n int) int {
	for i < n {
		c := *(*byte)(unsafe.Add(srcp, i))
		if c > ' ' {
			return i
		}
		if c == ' ' {
			if i+1 < n && *(*byte)(unsafe.Add(srcp, i+1)) > ' ' {
				return i + 1
			}
			if i+8 <= n {
				w := number.LoadLittle64(unsafe.Add(srcp, i))
				if w == swarOnes*' ' {
					i += 8
					continue
				}
				m := eqMaskBytes(w, ' ')
				i += bits.TrailingZeros64(^m&swarHighs) >> 3
				continue
			}
			i++
			continue
		}
		if c != '\t' && c != '\n' && c != '\r' {
			return i
		}
		i++
	}
	return i
}

// appendCompactRawFast compacts valid JSON in one pass. It returns false when
// the input is invalid or needs the general bytewise validator.
func appendCompactRawFast(dst []byte, src []byte, escapeHTML bool) ([]byte, bool) {
	n := len(src)
	orig := len(dst)
	if cap(dst)-orig < n+64 {
		dst = number.GrowBytes(dst[:orig], n+64)
	}
	base := unsafe.Pointer(unsafe.SliceData(dst))
	capN := cap(dst)
	srcp := unsafe.Pointer(unsafe.SliceData(src))
	p := orig
	i := 0
	var stack [64]bool
	depth := 0
	isArr := false
	var c byte

parseValue:
	if i < n {
		if b := *(*byte)(unsafe.Add(srcp, i)); b <= ' ' {
			if b == ' ' && i+1 < n && *(*byte)(unsafe.Add(srcp, i+1)) > ' ' {
				i++
			} else {
				i = rawSkipWS(srcp, i, n)
			}
		}
	}
	if i >= n {
		return dst[:orig], false
	}
	if capN-p < 16 {
		dst = rawGrow(dst, p, 64)
		base = unsafe.Pointer(unsafe.SliceData(dst))
		capN = cap(dst)
	}
	c = *(*byte)(unsafe.Add(srcp, i))
	switch c {
	case '"':
		{
			var ok bool
			dst, i, ok = appendCompactRawString(dst[:p], src, i, escapeHTML)
			if !ok {
				return dst[:orig], false
			}
			p = len(dst)
			base = unsafe.Pointer(unsafe.SliceData(dst))
			capN = cap(dst)
		}
		goto afterValue
	case '{', '[':
		*(*byte)(unsafe.Add(base, p)) = c
		p++
		i++
		if depth >= len(stack) {
			return dst[:orig], false
		}
		isArr = c == '['
		stack[depth] = isArr
		depth++
		if isArr {
			goto arrFirst
		}
		goto objFirst
	case 't':
		if i+4 > n || number.LoadLittle32(unsafe.Add(srcp, i)) != 0x65757274 {
			return dst[:orig], false
		}
		number.PutLittle32(unsafe.Add(base, p), 0x65757274)
		p += 4
		i += 4
		goto afterValue
	case 'f':
		if i+5 > n ||
			number.LoadLittle32(unsafe.Add(srcp, i)) != 0x736c6166 ||
			*(*byte)(unsafe.Add(srcp, i+4)) != 'e' {
			return dst[:orig], false
		}
		number.PutLittle32(unsafe.Add(base, p), 0x736c6166)
		*(*byte)(unsafe.Add(base, p+4)) = 'e'
		p += 5
		i += 5
		goto afterValue
	case 'n':
		if i+4 > n || number.LoadLittle32(unsafe.Add(srcp, i)) != 0x6c6c756e {
			return dst[:orig], false
		}
		number.PutLittle32(unsafe.Add(base, p), 0x6c6c756e)
		p += 4
		i += 4
		goto afterValue
	default:
		if c != '-' && c-'0' >= 10 {
			return dst[:orig], false
		}
		for {
			start := i
			if c == '-' {
				i++
				if i >= n {
					return dst[:orig], false
				}
				c = *(*byte)(unsafe.Add(srcp, i))
			}
			switch {
			case c == '0':
				i++
			case c-'1' < 9:
				i = rawDigitRun(srcp, i+1, n)
			default:
				return dst[:orig], false
			}
			if i < n && *(*byte)(unsafe.Add(srcp, i)) == '.' {
				i++
				if i >= n || *(*byte)(unsafe.Add(srcp, i))-'0' >= 10 {
					return dst[:orig], false
				}
				i = rawDigitRun(srcp, i+1, n)
			}
			if i < n {
				b := *(*byte)(unsafe.Add(srcp, i))
				if b == 'e' || b == 'E' {
					i++
					if i < n {
						c = *(*byte)(unsafe.Add(srcp, i))
						if c == '+' || c == '-' {
							i++
						}
					}
					if i >= n || *(*byte)(unsafe.Add(srcp, i))-'0' >= 10 {
						return dst[:orig], false
					}
					i = rawDigitRun(srcp, i+1, n)
				}
			}
			l := i - start
			if capN-p < l+16 {
				dst = rawGrow(dst, p, l+64)
				base = unsafe.Pointer(unsafe.SliceData(dst))
				capN = cap(dst)
			}
			switch {
			case l <= 8 && start+8 <= n:
				number.PutLittle64(unsafe.Add(base, p),
					number.LoadLittle64(unsafe.Add(srcp, start)))
			case l >= 8 && l <= 16:
				number.PutLittle64(unsafe.Add(base, p),
					number.LoadLittle64(unsafe.Add(srcp, start)))
				number.PutLittle64(unsafe.Add(base, p+l-8),
					number.LoadLittle64(unsafe.Add(srcp, start+l-8)))
			case l < 8:
				for k := range l {
					*(*byte)(unsafe.Add(base, p+k)) =
						*(*byte)(unsafe.Add(srcp, start+k))
				}
			default:
				copyPlainRun(unsafe.Add(base, p),
					unsafe.Add(srcp, start), l)
			}
			p += l
			// Dense number arrays are common in coordinate data: a comma
			// followed directly by another number stays in this loop.
			if isArr && i < n && *(*byte)(unsafe.Add(srcp, i)) == ',' {
				if j := i + 1; j < n {
					nb := *(*byte)(unsafe.Add(srcp, j))
					if nb == '-' || nb-'0' < 10 {
						if capN-p < 8 {
							dst = rawGrow(dst, p, 64)
							base = unsafe.Pointer(unsafe.SliceData(dst))
							capN = cap(dst)
						}
						*(*byte)(unsafe.Add(base, p)) = ','
						p++
						i = j
						c = nb
						continue
					}
				}
			}
			break
		}
		goto afterValue
	}

arrFirst:
	if i < n && *(*byte)(unsafe.Add(srcp, i)) <= ' ' {
		i = rawSkipWS(srcp, i, n)
	}
	if i >= n {
		return dst[:orig], false
	}
	if *(*byte)(unsafe.Add(srcp, i)) == ']' {
		*(*byte)(unsafe.Add(base, p)) = ']'
		p++
		i++
		depth--
		isArr = depth > 0 && stack[depth-1]
		goto afterValue
	}
	goto parseValue

objFirst:
	if i < n && *(*byte)(unsafe.Add(srcp, i)) <= ' ' {
		i = rawSkipWS(srcp, i, n)
	}
	if i >= n {
		return dst[:orig], false
	}
	if *(*byte)(unsafe.Add(srcp, i)) == '}' {
		*(*byte)(unsafe.Add(base, p)) = '}'
		p++
		i++
		depth--
		isArr = depth > 0 && stack[depth-1]
		goto afterValue
	}
	if *(*byte)(unsafe.Add(srcp, i)) != '"' {
		return dst[:orig], false
	}
	goto parseKey

parseKey:
	{
		var ok bool
		dst, i, ok = appendCompactRawString(dst[:p], src, i, escapeHTML)
		if !ok {
			return dst[:orig], false
		}
		p = len(dst)
		base = unsafe.Pointer(unsafe.SliceData(dst))
		capN = cap(dst)
	}

	if i < n && *(*byte)(unsafe.Add(srcp, i)) <= ' ' {
		i = rawSkipWS(srcp, i, n)
	}
	if i >= n || *(*byte)(unsafe.Add(srcp, i)) != ':' {
		return dst[:orig], false
	}
	if capN-p < 16 {
		dst = rawGrow(dst, p, 64)
		base = unsafe.Pointer(unsafe.SliceData(dst))
		capN = cap(dst)
	}
	*(*byte)(unsafe.Add(base, p)) = ':'
	p++
	i++
	goto parseValue

afterValue:
	if i < n && *(*byte)(unsafe.Add(srcp, i)) <= ' ' {
		i = rawSkipWS(srcp, i, n)
	}
	if depth == 0 {
		if i == n {
			return dst[:p], true
		}
		return dst[:orig], false
	}
	if i >= n {
		return dst[:orig], false
	}
	if capN-p < 16 {
		dst = rawGrow(dst, p, 64)
		base = unsafe.Pointer(unsafe.SliceData(dst))
		capN = cap(dst)
	}
	c = *(*byte)(unsafe.Add(srcp, i))
	if isArr {
		if c == ',' {
			*(*byte)(unsafe.Add(base, p)) = ','
			p++
			i++
			goto parseValue
		}
		if c == ']' {
			*(*byte)(unsafe.Add(base, p)) = ']'
			p++
			i++
			depth--
			isArr = depth > 0 && stack[depth-1]
			goto afterValue
		}
		return dst[:orig], false
	}
	if c == '}' {
		*(*byte)(unsafe.Add(base, p)) = '}'
		p++
		i++
		depth--
		isArr = depth > 0 && stack[depth-1]
		goto afterValue
	}
	if c != ',' {
		return dst[:orig], false
	}
	*(*byte)(unsafe.Add(base, p)) = ','
	p++
	i++
	if i < n && *(*byte)(unsafe.Add(srcp, i)) <= ' ' {
		i = rawSkipWS(srcp, i, n)
	}
	if i >= n || *(*byte)(unsafe.Add(srcp, i)) != '"' {
		return dst[:orig], false
	}
	goto parseKey
}

// appendCompactRawString copies the JSON string that starts at src[i] to dst.
// When escapeHTML is true, it escapes HTML-sensitive characters. It always
// escapes U+2028 and U+2029. It returns the position after the quote that closes
// the string. It copies the first plain run one word at a time, and it uses the
// general loop below for escaped words and for the tail. The caller keeps at
// least 64 bytes of output room past the start, so full-word stores stay in bounds.
func appendCompactRawString(dst []byte, src []byte, i int, escapeHTML bool) ([]byte, int, bool) {
	n := len(src)
	p := len(dst)
	base := unsafe.Pointer(unsafe.SliceData(dst))
	capN := cap(dst)
	srcp := unsafe.Pointer(unsafe.SliceData(src))
	*(*byte)(unsafe.Add(base, p)) = '"'
	p++
	i++
	plainWords := 0
	ones, qSub, backXor := rawSwarOnes, rawSwarQuoteAmpSub, rawSwarBackslash
	for i+8 <= n {
		w := number.LoadLittle64(unsafe.Add(srcp, i))
		m := rawEscapeMaskWord(w, ones, qSub, backXor)
		if m != 0 {
			k := bits.TrailingZeros64(m) >> 3
			c := byte(w >> (uint(k) * 8))
			number.PutLittle64(unsafe.Add(base, p), w)
			if c == '"' {
				return dst[:p+k+1], i + k + 1, true
			}
			p += k
			i += k
			break
		}
		number.PutLittle64(unsafe.Add(base, p), w)
		p += 8
		i += 8
	}
	for i < n {
		if i+8 <= n {
			w := number.LoadLittle64(unsafe.Add(srcp, i))
			// A word of only non-ASCII bytes cannot hold an ASCII escape byte, so
			// the escape probes are skipped for it.
			hi := w & swarHighs
			var esc uint64
			if hi != swarHighs {
				esc = hasEscapeWord(w)
			}
			if esc == 0 {
				if hi == 0 || !rawWordU2028(w, src, i) {
					number.PutLittle64(unsafe.Add(base, p), w)
					p += 8
					i += 8
					plainWords++
					if plainWords == 4 {
						plainWords = 0
						for i+32 <= n {
							w0 := number.LoadLittle64(unsafe.Add(srcp, i))
							w1 := number.LoadLittle64(unsafe.Add(srcp, i+8))
							w2 := number.LoadLittle64(unsafe.Add(srcp, i+16))
							w3 := number.LoadLittle64(unsafe.Add(srcp, i+24))
							// A block of only non-ASCII bytes cannot hold an ASCII escape
							// byte, so the escape probes are skipped for it.
							allHigh := (w0&w1&w2&w3)&swarHighs == swarHighs
							if allHigh || hasEscapeWord(w0)|hasEscapeWord(w1)|
								hasEscapeWord(w2)|hasEscapeWord(w3) == 0 {
								plain := (w0|w1|w2|w3)&swarHighs == 0 ||
									hasByteWord(w0, 0xe2)|hasByteWord(w1, 0xe2)|
										hasByteWord(w2, 0xe2)|hasByteWord(w3, 0xe2) == 0 ||
									u2028MaskWord(w0, w1)|u2028MaskWord(w1, w2)|
										u2028MaskWord(w2, w3)|
										u2028MaskWord(w3, nextWordLow(src, i+32)) == 0
								if plain {
									q := unsafe.Add(base, p)
									number.PutLittle64(q, w0)
									number.PutLittle64(unsafe.Add(q, 8), w1)
									number.PutLittle64(unsafe.Add(q, 16), w2)
									number.PutLittle64(unsafe.Add(q, 24), w3)
									p += 32
									i += 32
									continue
								}
							}
							break
						}
					}
					continue
				}
			} else if w&swarHighs == 0 {
				if k := bits.TrailingZeros64(esc) >> 3; *(*byte)(unsafe.Add(srcp, i+k)) == '"' {
					number.PutLittle64(unsafe.Add(base, p), w)
					p += k
					return dst[:p+1], i + k + 1, true
				}
			}
			var nxt uint64
			if i+16 <= n {
				nxt = number.LoadLittle64(unsafe.Add(srcp, i+8))
			} else {
				nxt = nextWordLow(src, i+8)
			}
			m := rawStringAttentionMask(w, nxt, escapeHTML)
			if m == 0 {
				number.PutLittle64(unsafe.Add(base, p), w)
				p += 8
				i += 8
				plainWords++
				continue
			}
			if k := bits.TrailingZeros64(m) >> 3; *(*byte)(unsafe.Add(srcp, i+k)) == '"' {
				number.PutLittle64(unsafe.Add(base, p), w)
				p += k
				return dst[:p+1], i + k + 1, true
			}
			plainWords = 0
			pos := i
			end := i + 8
			for m != 0 {
				lane := bits.TrailingZeros64(m) >> 3
				m &= m - 1
				next := i + lane
				if next < pos {
					continue
				}
				if next > pos {
					run := next - pos
					copyPlainRun(unsafe.Add(base, p), unsafe.Add(srcp, pos), run)
					p += run
				}
				c := *(*byte)(unsafe.Add(srcp, next))
				if c == '"' {
					*(*byte)(unsafe.Add(base, p)) = '"'
					return dst[:p+1], next + 1, true
				}
				if c == '\\' {
					if next+1 >= n {
						return dst[:p], next, false
					}
					e := *(*byte)(unsafe.Add(srcp, next+1))
					if e == 'u' {
						if next+6 > n || !isHexRaw(src[next+2]) || !isHexRaw(src[next+3]) ||
							!isHexRaw(src[next+4]) || !isHexRaw(src[next+5]) {
							return dst[:p], next, false
						}
						q := unsafe.Add(base, p)
						*(*byte)(q) = '\\'
						*(*byte)(unsafe.Add(q, 1)) = 'u'
						*(*byte)(unsafe.Add(q, 2)) = src[next+2]
						*(*byte)(unsafe.Add(q, 3)) = src[next+3]
						*(*byte)(unsafe.Add(q, 4)) = src[next+4]
						*(*byte)(unsafe.Add(q, 5)) = src[next+5]
						p += 6
						pos = next + 6
						continue
					}
					if e == '"' || e == '\\' || e == '/' || e == 'b' ||
						e == 'f' || e == 'n' || e == 'r' || e == 't' {
						*(*byte)(unsafe.Add(base, p)) = '\\'
						*(*byte)(unsafe.Add(base, p+1)) = e
						p += 2
						pos = next + 2
						continue
					}
					return dst[:p], next, false
				}
				if c < 0x20 {
					return dst[:p], next, false
				}
				if c >= 0x80 {
					if capN-p < n-next+67 {
						dst = number.GrowBytes(dst[:p], n-next+67)
						base = unsafe.Pointer(unsafe.SliceData(dst))
						capN = cap(dst)
					}
					last := *(*byte)(unsafe.Add(srcp, next+2))
					p += putU2028At(base, p, last)
					pos = next + 3
					continue
				}
				if escapeHTML {
					if capN-p < n-next+69 {
						dst = number.GrowBytes(dst[:p], n-next+69)
						base = unsafe.Pointer(unsafe.SliceData(dst))
						capN = cap(dst)
					}
					p += putEscapedByteAt(base, p, c, true)
				} else {
					*(*byte)(unsafe.Add(base, p)) = c
					p++
				}
				pos = next + 1
			}
			if pos < end {
				run := end - pos
				copyPlainRun(unsafe.Add(base, p), unsafe.Add(srcp, pos), run)
				p += run
				pos = end
			}
			i = pos
			continue
		}
		c := src[i]
		switch c {
		case '"':
			*(*byte)(unsafe.Add(base, p)) = '"'
			return dst[:p+1], i + 1, true
		case '\\':
			if i+1 >= n {
				return dst[:p], i, false
			}
			e := src[i+1]
			if e == 'u' {
				if i+6 > n || !isHexRaw(src[i+2]) || !isHexRaw(src[i+3]) ||
					!isHexRaw(src[i+4]) || !isHexRaw(src[i+5]) {
					return dst[:p], i, false
				}
				q := unsafe.Add(base, p)
				*(*byte)(q) = '\\'
				*(*byte)(unsafe.Add(q, 1)) = 'u'
				*(*byte)(unsafe.Add(q, 2)) = src[i+2]
				*(*byte)(unsafe.Add(q, 3)) = src[i+3]
				*(*byte)(unsafe.Add(q, 4)) = src[i+4]
				*(*byte)(unsafe.Add(q, 5)) = src[i+5]
				p += 6
				i += 6
				continue
			}
			if e == '"' || e == '\\' || e == '/' || e == 'b' ||
				e == 'f' || e == 'n' || e == 'r' || e == 't' {
				*(*byte)(unsafe.Add(base, p)) = '\\'
				*(*byte)(unsafe.Add(base, p+1)) = e
				p += 2
				i += 2
				continue
			}
			return dst[:p], i, false
		case '<', '>', '&':
			if escapeHTML {
				if capN-p < n-i+69 {
					dst = number.GrowBytes(dst[:p], n-i+69)
					base = unsafe.Pointer(unsafe.SliceData(dst))
					capN = cap(dst)
				}
				p += putEscapedByteAt(base, p, c, true)
			} else {
				*(*byte)(unsafe.Add(base, p)) = c
				p++
			}
			i++
		default:
			if c < 0x20 {
				return dst[:p], i, false
			}
			if c == 0xe2 {
				if last, ok := isU2028At(src, i); ok {
					if capN-p < n-i+67 {
						dst = number.GrowBytes(dst[:p], n-i+67)
						base = unsafe.Pointer(unsafe.SliceData(dst))
						capN = cap(dst)
					}
					p += putU2028At(base, p, last)
					i += 3
					continue
				}
			}
			*(*byte)(unsafe.Add(base, p)) = c
			p++
			i++
		}
	}
	return dst[:p], i, false
}

// rawStringAttentionMask returns the exact lane mask of bytes that need action
// in a raw JSON string. It marks '"', '\\', control bytes, and '<', '>', '&'
// when escapeHTML is true. It also marks the lead byte of each U+2028 or
// U+2029 sequence. nxt holds the bytes after w; the mask reads its low two bytes.
func rawStringAttentionMask(w, nxt uint64, escapeHTML bool) uint64 {
	m := eqMaskBytes(w, '"') | eqMaskBytes(w, '\\') | ctrlMaskBytes(w)
	if escapeHTML {
		m |= eqMaskBytes(w, '<') | eqMaskBytes(w, '>') | eqMaskBytes(w, '&')
	}
	if hasU2028Word(w, nxt) {
		m |= u2028StartMaskWord(w, nxt)
	}
	return m
}

// rawWordU2028 reports whether w starts a U+2028 or U+2029 sequence that runs
// past the end of w. It uses the bytes that follow w in the source.
func rawWordU2028(w uint64, src []byte, i int) bool {
	if hasByteWord(w, 0xe2) == 0 {
		return false
	}
	return u2028MaskWord(w, nextWordLow(src, i+8)) != 0
}

// appendCompactRawBytewise is the byte-at-a-time compactor that validates the
// input when the fast path cannot process it.
func appendCompactRawBytewise(dst []byte, src []byte, escapeHTML bool) ([]byte, bool) {
	orig := len(dst)
	n := len(src)
	if n == 0 {
		return dst, false
	}
	if cap(dst)-orig < n+64 {
		dst = number.GrowBytes(dst[:orig], n+64)
	}
	base := unsafe.Pointer(unsafe.SliceData(dst))
	capN := cap(dst)
	p := orig
	i := 0
	var stackBuf [32]byte
	stack := stackBuf[:0]
	state := rawStateValue

	for i < n {
		i = rawSkipSpace(src, i)
		if i >= n {
			break
		}
		if p+16 > capN {
			dst = rawGrow(dst, p, 32)
			base = unsafe.Pointer(unsafe.SliceData(dst))
			capN = cap(dst)
		}
		c := src[i]
		switch state {
		case rawStateValue, rawStateArrFirst:
			if state == rawStateArrFirst && c == ']' {
				*(*byte)(unsafe.Add(base, p)) = ']'
				p++
				i++
				stack = stack[:len(stack)-1]
				state = rawStateAfter
				continue
			}
			switch c {
			case '{':
				*(*byte)(unsafe.Add(base, p)) = '{'
				p++
				stack = append(stack, '{')
				i++
				state = rawStateObjFirst
			case '[':
				*(*byte)(unsafe.Add(base, p)) = '['
				p++
				stack = append(stack, '[')
				i++
				state = rawStateArrFirst
			case '"':
				var ok bool
				dst, i, ok = appendCompactRawString(dst[:p], src, i, escapeHTML)
				if !ok {
					return dst[:orig], false
				}
				p = len(dst)
				base = unsafe.Pointer(unsafe.SliceData(dst))
				capN = cap(dst)
				state = rawStateAfter
			case 't':
				if i+4 > n || string(src[i:i+4]) != "true" {
					return dst[:orig], false
				}
				number.PutLittle32(unsafe.Add(base, p), 0x65757274)
				p += 4
				i += 4
				state = rawStateAfter
			case 'f':
				if i+5 > n || string(src[i:i+5]) != "false" {
					return dst[:orig], false
				}
				number.PutLittle32(unsafe.Add(base, p), 0x736c6166)
				*(*byte)(unsafe.Add(base, p+4)) = 'e'
				p += 5
				i += 5
				state = rawStateAfter
			case 'n':
				if i+4 > n || string(src[i:i+4]) != "null" {
					return dst[:orig], false
				}
				number.PutLittle32(unsafe.Add(base, p), 0x6c6c756e)
				p += 4
				i += 4
				state = rawStateAfter
			default:
				start := i
				var ok bool
				i, ok = scanRawNumber(src, i)
				if !ok {
					return dst[:orig], false
				}
				l := i - start
				if p+l > capN {
					dst = rawGrow(dst, p, l+32)
					base = unsafe.Pointer(unsafe.SliceData(dst))
					capN = cap(dst)
				}
				copy(unsafe.Slice((*byte)(unsafe.Add(base, p)), l), src[start:i])
				p += l
				state = rawStateAfter
			}
		case rawStateObjFirst, rawStateKey:
			if state == rawStateObjFirst && c == '}' {
				*(*byte)(unsafe.Add(base, p)) = '}'
				p++
				i++
				stack = stack[:len(stack)-1]
				state = rawStateAfter
				continue
			}
			if c != '"' {
				return dst[:orig], false
			}
			var ok bool
			dst, i, ok = appendCompactRawString(dst[:p], src, i, escapeHTML)
			if !ok {
				return dst[:orig], false
			}
			p = len(dst)
			base = unsafe.Pointer(unsafe.SliceData(dst))
			capN = cap(dst)
			state = rawStateColon
		case rawStateColon:
			if c != ':' {
				return dst[:orig], false
			}
			*(*byte)(unsafe.Add(base, p)) = ':'
			p++
			i++
			state = rawStateValue
		case rawStateAfter:
			if len(stack) == 0 {
				return dst[:orig], false
			}
			if c == ',' {
				*(*byte)(unsafe.Add(base, p)) = ','
				p++
				i++
				if stack[len(stack)-1] == '[' {
					state = rawStateValue
				} else {
					state = rawStateKey
				}
				continue
			}
			top := stack[len(stack)-1]
			if (top == '[' && c == ']') || (top == '{' && c == '}') {
				*(*byte)(unsafe.Add(base, p)) = c
				p++
				i++
				stack = stack[:len(stack)-1]
				state = rawStateAfter
				continue
			}
			return dst[:orig], false
		}
	}
	if len(stack) != 0 || state != rawStateAfter {
		return dst[:orig], false
	}
	return dst[:p], true
}

// isHexRaw reports whether c is a hexadecimal digit.
func isHexRaw(c byte) bool {
	return c >= '0' && c <= '9' || c >= 'a' && c <= 'f' || c >= 'A' && c <= 'F'
}

// scanRawNumber validates the JSON number at src[i] and returns the
// position after it.
func scanRawNumber(src []byte, i int) (int, bool) {
	n := len(src)
	start := i
	if i < n && src[i] == '-' {
		i++
	}
	if i >= n {
		return start, false
	}
	switch {
	case src[i] == '0':
		i++
	case src[i]-'1' < 9:
		i++
		for i < n && src[i]-'0' < 10 {
			i++
		}
	default:
		return start, false
	}
	if i < n && src[i] == '.' {
		i++
		if i >= n || src[i]-'0' >= 10 {
			return start, false
		}
		i++
		for i < n && src[i]-'0' < 10 {
			i++
		}
	}
	if i < n && (src[i] == 'e' || src[i] == 'E') {
		i++
		if i < n && (src[i] == '+' || src[i] == '-') {
			i++
		}
		if i >= n || src[i]-'0' >= 10 {
			return start, false
		}
		i++
		for i < n && src[i]-'0' < 10 {
			i++
		}
	}
	return i, true
}
