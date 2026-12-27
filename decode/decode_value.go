package decode

import (
	"errors"
	"math"
	"math/bits"
	"unsafe"

	"github.com/sleepingeight/sj"
	"github.com/sleepingeight/sj/internal/number"
)

// RawString is a raw JSON string token, including its surrounding quotes.
// It is an alias of sj.RawString.
type RawString = sj.RawString

// jsonType is the JSON type of a value.
type jsonType uint8

// JSON value types.
const (
	jsonTypeNull jsonType = iota
	jsonTypeBool
	jsonTypeNumber
	jsonTypeString
	jsonTypeArray
	jsonTypeObject
)

// jsonValue is a positional handle to one value in a decoded document. The
// decoder uses it only as an internal wrapper.
type jsonValue struct {
	it    *iterator
	start int
	// depth is the nesting depth. It is 1 for the document root and adds one
	// for each enclosing container. Zero means unknown.
	depth int
}

// valueDepth returns the value's nesting depth. If the handle has no depth,
// valueDepth scans the token list.
func (v jsonValue) valueDepth() int {
	if v.depth > 0 {
		return v.depth
	}
	it := v.it
	if it == nil || it.isDead() || v.start >= it.count() {
		return 0
	}
	d := 1
	inStr := false
	for i := 0; i < v.start; i++ {
		c := it.byteAt(i)
		if c == '"' {
			inStr = !inStr
			continue
		}
		if inStr {
			continue
		}
		switch c {
		case '{', '[':
			d++
		case '}', ']':
			d--
		}
	}
	if d < 0 {
		return 0
	}
	return d
}

func (v jsonValue) checkPresent() error {
	if v.it == nil || uint(v.start) >= uint(v.it.idxLen) {
		n := 0
		if v.it != nil {
			n = v.it.n
		}
		return errAt(sj.CodeIncomplete, int64(n))
	}
	if v.it.err != sj.CodeOK {
		return errAt(v.it.err, v.it.errOff)
	}
	return nil
}

func publicCode(err error) sj.Code {
	if err == nil {
		return sj.CodeOK
	}
	switch sj.CodeOf(err) {
	case sj.CodeNumberOverflow:
		return sj.CodeNumberOverflow
	case sj.CodeNumber:
		return sj.CodeNumber
	case sj.CodeNumberOutOfRange:
		return sj.CodeNumberOutOfRange
	case sj.CodeIncorrectType:
		return sj.CodeIncorrectType
	case sj.CodeSyntax:
		return sj.CodeSyntax
	case sj.CodeString:
		return sj.CodeString
	case sj.CodeUTF8:
		return sj.CodeUTF8
	default:
		if e, ok := errors.AsType[*sj.Error](err); ok {
			return e.Code
		}
	}
	return sj.CodeUnexpected
}

// odIntSWAR parses a plain JSON integer token that starts at byte offset
// start with 8-byte digit chunks. neg is 1 for a leading minus. ok is false
// when the token needs the general number parser. Examples are fractions,
// exponents, leading zeros, more than 19 digits, invalid terminators, and
// non-numbers. The caller checks that start < it.n <= len(it.b) before the
// call.
func (it *iterator) odIntSWAR(start int) (mag uint64, neg int, ok bool) {
	b := it.b
	n := it.n
	if start >= n {
		return 0, 0, false
	}
	c := b[start]
	if c == '-' {
		neg = 1
		start++
		if start >= n {
			return 0, 0, false
		}
		c = b[start]
	}
	if c < '0' || c > '9' {
		return 0, 0, false
	}
	if c == '0' {
		if start+1 < n {
			d := b[start+1]
			if d >= '0' && d <= '9' || !number.NumberTerminators[d] {
				return 0, 0, false
			}
		}
		return 0, neg, true
	}
	p := start
	digits := 0
	if p+8 <= n {
		bp := unsafe.Pointer(&b[0])
		chunk := *(*uint64)(unsafe.Add(bp, uintptr(p)))
		non := number.MarkNonDigits(chunk)
		if non != 0 {
			cnt := int(bits.TrailingZeros64(non) >> 3)
			pos := p + cnt
			if pos < n && !number.NumberTerminators[b[pos]] {
				return 0, 0, false
			}
			return number.Digits8SWAR(chunk << (64 - 8*uint(cnt))), neg, true
		}
		mag = number.Digits8SWAR(chunk)
		digits = 8
		p += 8
		if p+8 <= n {
			chunk = *(*uint64)(unsafe.Add(bp, uintptr(p)))
			non = number.MarkNonDigits(chunk)
			cnt := 8
			if non != 0 {
				cnt = int(bits.TrailingZeros64(non) >> 3)
			}
			if digits+cnt > 19 {
				return 0, 0, false
			}
			if cnt > 0 {
				mag = mag*number.Pow10Uint64[cnt] +
					number.Digits8SWAR(chunk<<(64-8*uint(cnt)))
				digits += cnt
				p += cnt
			}
			if non != 0 {
				if p < n && !number.NumberTerminators[b[p]] {
					return 0, 0, false
				}
				return mag, neg, true
			}
		}
	}
	for p < n {
		d := b[p]
		if d < '0' || d > '9' {
			break
		}
		if digits == 19 {
			return 0, 0, false
		}
		mag = mag*10 + uint64(d-'0')
		digits++
		p++
	}
	if p < n && !number.NumberTerminators[b[p]] {
		return 0, 0, false
	}
	return mag, neg, true
}

// intNumber builds a Number for the integer token that odIntSWAR returns.
// The caller checks first that mag fits int64 or uint64 with its sign.
func intNumber(mag uint64, neg int) number.Number {
	if neg == 0 {
		if mag > math.MaxInt64 {
			return number.Number{Kind: number.NumUint64, U64: mag}
		}
		return number.Number{Kind: number.NumInt64, I64: int64(mag)}
	}
	return number.Number{Kind: number.NumInt64, I64: -int64(mag)}
}

// parseIntOnly parses an integer token with the integer-getter rules.
// Malformed tokens report CodeNumber. Tokens that do not fit the 64-bit
// integer range report CodeIncorrectType.
func (v jsonValue) parseIntOnly() (number.Number, error) {
	if err := v.checkPresent(); err != nil {
		return number.Number{}, err
	}
	it := v.it
	start := it.at(v.start)
	c := it.byteAt(v.start)
	if c != '-' && (c < '0' || c > '9') {
		return number.Number{}, sj.ErrorAt(sj.CodeIncorrectType, -1)
	}
	digit := start
	if c == '-' {
		digit++
	}
	if digit >= it.n || it.b[digit] < '0' || it.b[digit] > '9' {
		return number.Number{}, sj.ErrorAt(sj.CodeIncorrectType, -1)
	}
	if mag, neg, ok := it.odIntSWAR(start); ok &&
		mag <= uint64(math.MaxInt64)+uint64(neg) {
		return intNumber(mag, neg), nil
	}
	if num, ok := number.ParseODNumberFast(it.b, start, it.n); ok &&
		num.Kind != number.NumFloat64 {
		return num, nil
	}
	_, num, isFloat, err := number.ScanIntegerToken(it.b, start, it.n)
	if err != nil {
		if publicCode(err) == sj.CodeNumberOverflow {
			return number.Number{}, sj.ErrorAt(sj.CodeIncorrectType, -1)
		}
		return number.Number{}, err
	}
	if isFloat {
		return number.Number{}, sj.ErrorAt(sj.CodeIncorrectType, -1)
	}
	return num, nil
}

// Int64 returns the value as int64 and rejects floats and out-of-range
// tokens. The typed decoder's error-precedence fallbacks call it.
func (v jsonValue) Int64() (int64, error) {
	num, err := v.parseIntOnly()
	if err != nil {
		return 0, err
	}
	n, err := num.Int64()
	if err != nil {
		return 0, err
	}
	return n, nil
}

// Uint64 returns the value as uint64 and rejects floats and negatives.
func (v jsonValue) Uint64() (uint64, error) {
	num, err := v.parseIntOnly()
	if err != nil {
		return 0, err
	}
	n, err := num.Uint64()
	if err != nil {
		return 0, err
	}
	return n, nil
}

// tokenEndByte returns the byte offset just past the value token at index
// position pos.
func (v jsonValue) tokenEndByte(pos int) (int, error) {
	it := v.it
	if it == nil || uint(pos) >= uint(it.idxLen) {
		n := 0
		if it != nil {
			n = it.n
		}
		return 0, errAt(sj.CodeIncomplete, int64(n))
	}
	switch it.byteAt(pos) {
	case '{', '[':
		end, err := it.skipValue(pos)
		if err != nil {
			return 0, err
		}
		if end <= 0 || end > it.idxLen {
			return 0, errAt(sj.CodeSyntax, int64(it.at(pos)))
		}
		return it.at(end-1) + 1, nil
	case '"':
		if pos+1 >= it.idxLen {
			return 0, errAt(sj.CodeUnclosedString, int64(it.n))
		}
		return it.at(pos+1) + 1, nil
	case 't':
		return it.at(pos) + 4, v.checkRawAtomAt(pos, scalarTrue)
	case 'f':
		return it.at(pos) + 5, v.checkRawAtomAt(pos, scalarFalse)
	case 'n':
		return it.at(pos) + 4, v.checkRawAtomAt(pos, scalarNull)
	default:
		start := it.at(pos)
		end, code, offset := number.ScanNumberStatus(it.b, start, it.n)
		if code != sj.CodeOK {
			return 0, errAt(code, offset)
		}
		return end, nil
	}
}

// checkRawContainer checks that the raw target starts with a complete
// container. It steps through one child and then restores the cursor. The
// raw span then consumes no input.
func (v jsonValue) checkRawContainer() error {
	it := v.it
	switch it.byteAt(v.start) {
	case '{':
		if v.start == 0 {
			if err := it.checkRoot(); err != nil {
				return err
			}
		}
		p := v.start + 1
		if p >= it.idxLen {
			return errAt(sj.CodeIncomplete, int64(it.n))
		}
		switch it.byteAt(p) {
		case '}':
			return nil
		case '"':
		default:
			it.abandon()
			return it.setError(sj.CodeSyntax, int64(it.at(p)))
		}
		d := v.valueDepth()
		savedPos, savedDepth := it.pos, it.depth
		it.pos, it.depth = p, d
		err := it.skipChildAt(d - 1)
		it.pos, it.depth = savedPos, savedDepth
		return err
	case '[':
		if v.start == 0 {
			if err := it.checkRoot(); err != nil {
				return err
			}
		}
		p := v.start + 1
		if p >= it.idxLen {
			return errAt(sj.CodeIncomplete, int64(it.n))
		}
		if it.byteAt(p) == ']' {
			return nil
		}
		d := v.valueDepth()
		savedPos, savedDepth := it.pos, it.depth
		it.pos, it.depth = p, d+1
		err := it.skipChildAt(d - 1)
		it.pos, it.depth = savedPos, savedDepth
		return err
	}
	return nil
}

func (v jsonValue) checkRawAtomAt(pos int, kind uint8) error {
	it := v.it
	start := it.at(pos)
	k, length := atomKindAt(it.b, start, it.n)
	if k != kind {
		return errAt(sj.CodeLiteral, int64(start))
	}
	if end := start + length; end < it.n && !isStructuralOrWhitespace(it.b[end]) {
		return errAt(sj.CodeLiteral, int64(start))
	}
	return nil
}

// RawJSON returns the original bytes of this value token without trailing
// whitespace. The result borrows the document input. It stays valid while
// the document and its borrowed input do not change.
func (v jsonValue) RawJSON() ([]byte, error) {
	it := v.it
	if it == nil || uint(v.start) >= uint(it.idxLen) {
		n := 0
		if it != nil {
			n = it.n
		}
		return nil, errAt(sj.CodeIncomplete, int64(n))
	}
	if err := v.checkRawContainer(); err != nil {
		return nil, err
	}
	end, err := v.tokenEndByte(v.start)
	if err != nil {
		return nil, err
	}
	start := it.at(v.start)
	if start < 0 || start > end || end > len(it.b) {
		return nil, errAt(sj.CodeSyntax, int64(start))
	}
	return it.b[start:end], nil
}

// Raw returns RawJSON as a RawString. It accepts only string values and
// includes the surrounding quotes. The result borrows the document input.
func (v jsonValue) Raw() (RawString, error) {
	raw, err := v.RawJSON()
	if err != nil {
		return nil, err
	}
	if v.it.byteAt(v.start) != '"' {
		return nil, sj.ErrorAt(sj.CodeIncorrectType, -1)
	}
	return RawString(raw), nil
}
