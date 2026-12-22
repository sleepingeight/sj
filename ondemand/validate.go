package ondemand

import (
	"bytes"
	"encoding/binary"
	"math"
	"strconv"

	"github.com/sleepingeight/sj"
	"github.com/sleepingeight/sj/internal/number"
	"github.com/sleepingeight/sj/internal/sjerr"
	sjstrings "github.com/sleepingeight/sj/internal/strings"
)

// validateEscapedString validates JSON escapes in the string token
// b[start:end], including the quotes. Stage 1 has already validated UTF-8 and
// controls for regular parsing.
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
			return errAt(sjerr.CodeString, int64(i))
		}
		c := b[i+1]
		if c != 'u' {
			if _, ok := sjstrings.SimpleEscapeResult(c); !ok {
				return errAt(sjerr.CodeString, int64(i))
			}
			i += 2
			continue
		}
		cp, n, err := sjstrings.ParseUnicodeEscape(b, i, last)
		if err != nil {
			return publicError(err)
		}
		i = n
		if cp >= 0xD800 && cp <= 0xDBFF {
			if i+1 < last && b[i] == '\\' && b[i+1] == 'u' {
				lo, n2, err := sjstrings.ParseUnicodeEscape(b, i, last)
				if err != nil {
					return publicError(err)
				}
				if lo < 0xDC00 || lo > 0xDFFF {
					return errAt(sjerr.CodeString, int64(i))
				}
				i = n2
			} else {
				return errAt(sjerr.CodeString, int64(i))
			}
		} else if cp >= 0xDC00 && cp <= 0xDFFF {
			return errAt(sjerr.CodeString, int64(i))
		}
	}
	return nil
}

// validateNumberValue mirrors C++ validate_number: common numeric tokens whose
// decimal magnitude is provably finite avoid a full double parse, while long
// integers and large exponents are parsed as doubles so overflow to infinity
// reports CodeNumber.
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
				return errAt(sjerr.CodeNumber, int64(start))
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
				return errAt(sjerr.CodeNumber, int64(start))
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
		return errAt(sjerr.CodeNumber, int64(start))
	}
	return nil
}

type validator struct {
	v Value
}

func (c *validator) stringToken(pos int) error {
	it := c.v.it
	if pos+1 >= it.idxLen {
		return errAt(sjerr.CodeUnclosedString, int64(it.n))
	}
	start := it.at(pos)
	end := it.at(pos+1) + 1
	if start < 0 || end > it.n || start >= end {
		return errAt(sjerr.CodeTape, int64(start))
	}
	if it.noBackslash {
		return nil
	}
	return validateEscapedString(it.b, start, end)
}

func (c *validator) atom(pos int, literal string, code sjerr.Code) error {
	it := c.v.it
	start := it.at(pos)
	n := it.n
	if start+len(literal) > n {
		return errAt(code, int64(start))
	}
	b := it.b[:n]
	ok := false
	switch literal[0] {
	case 't':
		ok = binary.LittleEndian.Uint32(b[start:]) == 0x65757274
	case 'f':
		ok = binary.LittleEndian.Uint32(b[start:]) == 0x736c6166 &&
			b[start+4] == 'e'
	default:
		ok = binary.LittleEndian.Uint32(b[start:]) == 0x6c6c756e
	}
	if !ok {
		return errAt(code, int64(start))
	}
	if end := start + len(literal); end < n &&
		!isJSONSpaceOrDelimiter(b[end]) {
		return errAt(code, int64(start))
	}
	return nil
}

func isJSONSpaceOrDelimiter(b byte) bool {
	switch b {
	case ' ', '\t', '\n', '\r', '[', ']', '{', '}', ',', ':', '"':
		return true
	default:
		return false
	}
}

func (c *validator) value(pos, depth int) (int, error) {
	it := c.v.it
	if pos >= it.idxLen {
		return 0, errAt(sjerr.CodeIncompleteArrayOrObject, int64(it.n))
	}
	start := it.at(pos)
	switch it.b[start] {
	case '{':
		return c.object(pos, depth+1)
	case '[':
		return c.array(pos, depth+1)
	case '"':
		if err := c.stringToken(pos); err != nil {
			return 0, err
		}
		return pos + 2, nil
	case 't':
		if err := c.atom(pos, "true", sjerr.CodeTAtom); err != nil {
			return 0, err
		}
		return pos + 1, nil
	case 'f':
		if err := c.atom(pos, "false", sjerr.CodeFAtom); err != nil {
			return 0, err
		}
		return pos + 1, nil
	case 'n':
		if err := c.atom(pos, "null", sjerr.CodeNAtom); err != nil {
			return 0, err
		}
		return pos + 1, nil
	default:
		ch := it.b[start]
		if ch != '-' && (ch < '0' || ch > '9') {
			return 0, errAt(sjerr.CodeTape, int64(start))
		}
		end, code, off := number.ScanNumberStatus(it.b, start, it.n)
		if code != sjerr.CodeOK {
			return 0, errAt(code, off)
		}
		if err := validateNumberValue(it.b, start, end); err != nil {
			return 0, err
		}
		return pos + 1, nil
	}
}

func (c *validator) object(pos, depth int) (int, error) {
	it := c.v.it
	maxDepth := int(it.maxDepth & depthMask)
	if depth > maxDepth {
		return 0, errAt(sjerr.CodeDepth, int64(it.at(pos)))
	}
	pos++
	if pos >= it.idxLen {
		return 0, errAt(sjerr.CodeIncompleteArrayOrObject, int64(it.n))
	}
	if it.byteAt(pos) == '}' {
		return pos + 1, nil
	}
	for {
		if pos >= it.idxLen {
			return 0, errAt(sjerr.CodeIncompleteArrayOrObject, int64(it.n))
		}
		if it.byteAt(pos) != '"' {
			return 0, errAt(sjerr.CodeTape, int64(it.at(pos)))
		}
		if err := c.stringToken(pos); err != nil {
			return 0, err
		}
		pos += 2
		if pos >= it.idxLen {
			return 0, errAt(sjerr.CodeIncompleteArrayOrObject, int64(it.n))
		}
		if it.byteAt(pos) != ':' {
			return 0, errAt(sjerr.CodeTape, int64(it.at(pos)))
		}
		pos++
		if pos >= it.idxLen {
			return 0, errAt(sjerr.CodeIncompleteArrayOrObject, int64(it.n))
		}
		next, err := c.value(pos, depth)
		if err != nil {
			return 0, err
		}
		pos = next
		if pos >= it.idxLen {
			return 0, errAt(sjerr.CodeIncompleteArrayOrObject, int64(it.n))
		}
		switch it.byteAt(pos) {
		case '}':
			return pos + 1, nil
		case ',':
			pos++
			if pos >= it.idxLen {
				return 0, errAt(sjerr.CodeTape, int64(it.at(pos)))
			}
			if it.byteAt(pos) == '}' {
				return 0, errAt(sjerr.CodeTape, int64(it.at(pos)))
			}
		default:
			return 0, errAt(sjerr.CodeTape, int64(it.at(pos)))
		}
	}
}

func (c *validator) array(pos, depth int) (int, error) {
	it := c.v.it
	maxDepth := int(it.maxDepth & depthMask)
	if depth > maxDepth {
		return 0, errAt(sjerr.CodeDepth, int64(it.at(pos)))
	}
	pos++
	if pos >= it.idxLen {
		return 0, errAt(sjerr.CodeIncompleteArrayOrObject, int64(it.n))
	}
	if it.byteAt(pos) == ']' {
		return pos + 1, nil
	}
	for {
		if pos >= it.idxLen {
			return 0, errAt(sjerr.CodeIncompleteArrayOrObject, int64(it.n))
		}
		next, err := c.value(pos, depth)
		if err != nil {
			return 0, err
		}
		pos = next
		if pos >= it.idxLen {
			return 0, errAt(sjerr.CodeIncompleteArrayOrObject, int64(it.n))
		}
		switch it.byteAt(pos) {
		case ']':
			return pos + 1, nil
		case ',':
			pos++
			if pos >= it.idxLen {
				return 0, errAt(sjerr.CodeTape, int64(it.at(pos)))
			}
			if it.byteAt(pos) == ']' {
				return 0, errAt(sjerr.CodeTape, int64(it.at(pos)))
			}
		default:
			return 0, errAt(sjerr.CodeTape, int64(it.at(pos)))
		}
	}
}

// Validate walks the subtree rooted at v and checks JSON grammar, escapes,
// and nesting limits without consuming the value.
func (v Value) Validate() error {
	if v.it == nil {
		return errAt(sjerr.CodeIncompleteArrayOrObject, 0)
	}
	c := validator{v: v}
	pos, err := c.value(v.start, 0)
	if err != nil {
		if sj.CodeOf(err).IsFatal() {
			v.it.markDead()
		}
		return err
	}
	if v.start == 0 && pos < v.it.count() {
		return errAt(sjerr.CodeTrailingContent, int64(v.it.at(pos)))
	}
	return nil
}
