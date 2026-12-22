package ondemand

import (
	"github.com/sleepingeight/sj/internal/number"
	"github.com/sleepingeight/sj/internal/sjerr"
)

// tokenEndByte returns the byte offset just past the value token at index
// position pos.
func (v Value) tokenEndByte(pos int) (int, error) {
	it := v.it
	if it == nil || uint(pos) >= uint(it.idxLen) {
		n := 0
		if it != nil {
			n = it.n
		}
		return 0, errAt(sjerr.CodeIncompleteArrayOrObject, int64(n))
	}
	switch it.byteAt(pos) {
	case '{', '[':
		end, err := v.skipValue(pos)
		if err != nil {
			return 0, err
		}
		if end <= 0 || end > it.idxLen {
			return 0, errAt(sjerr.CodeTape, int64(it.at(pos)))
		}
		return it.at(end-1) + 1, nil
	case '"':
		if pos+1 >= it.idxLen {
			return 0, errAt(sjerr.CodeUnclosedString, int64(it.n))
		}
		return it.at(pos+1) + 1, nil
	case 't':
		return it.at(pos) + 4, v.checkRawAtomAt(pos, "true")
	case 'f':
		return it.at(pos) + 5, v.checkRawAtomAt(pos, "false")
	case 'n':
		return it.at(pos) + 4, v.checkRawAtomAt(pos, "null")
	default:
		start := it.at(pos)
		end, code, offset := number.ScanNumberStatus(it.b, start, it.n)
		if code != sjerr.CodeOK {
			return 0, errAt(code, offset)
		}
		return end, nil
	}
}

func (v Value) checkRawAtomAt(pos int, literal string) error {
	it := v.it
	start := it.at(pos)
	code := sjerr.CodeTAtom
	switch literal[0] {
	case 'f':
		code = sjerr.CodeFAtom
	case 'n':
		code = sjerr.CodeNAtom
	}
	n := it.n
	if start < 0 || start+len(literal) > n {
		return errAt(code, int64(start))
	}
	ok := false
	switch literal[0] {
	case 't':
		ok = it.b[start] == 't' && it.b[start+1] == 'r' &&
			it.b[start+2] == 'u' && it.b[start+3] == 'e'
	case 'f':
		ok = it.b[start] == 'f' && it.b[start+1] == 'a' &&
			it.b[start+2] == 'l' && it.b[start+3] == 's' &&
			it.b[start+4] == 'e'
	default:
		ok = it.b[start] == 'n' && it.b[start+1] == 'u' &&
			it.b[start+2] == 'l' && it.b[start+3] == 'l'
	}
	if !ok {
		return errAt(code, int64(start))
	}
	if end := start + len(literal); end < n && !isStructuralOrWhitespace(it.b[end]) {
		return errAt(code, int64(start))
	}
	return nil
}

// RawJSON returns the original bytes of this value token without trailing
// whitespace. The result borrows the document input and stays valid while the
// document and its borrowed input are unchanged.
func (v Value) RawJSON() ([]byte, error) {
	it := v.it
	if it == nil || uint(v.start) >= uint(it.idxLen) {
		n := 0
		if it != nil {
			n = it.n
		}
		return nil, errAt(sjerr.CodeIncompleteArrayOrObject, int64(n))
	}
	end, err := v.tokenEndByte(v.start)
	if err != nil {
		return nil, err
	}
	start := it.at(v.start)
	if start < 0 || start > end || end > it.n {
		return nil, errAt(sjerr.CodeTape, int64(start))
	}
	return it.b[start:end], nil
}

// Raw returns RawJSON as a RawString. For strings the result includes the
// surrounding quotes; the bytes borrow the document input.
func (v Value) Raw() (RawString, error) {
	raw, err := v.RawJSON()
	if err != nil {
		return nil, err
	}
	return RawString(raw), nil
}

// RawJSONToken returns the raw bytes of this value's token plus trailing
// whitespace up to the next token. For containers it returns the opening
// token plus following whitespace only. The result borrows document input.
func (v Value) RawJSONToken() ([]byte, error) {
	it := v.it
	if it == nil || uint(v.start) >= uint(it.idxLen) {
		n := 0
		if it != nil {
			n = it.n
		}
		return nil, errAt(sjerr.CodeIncompleteArrayOrObject, int64(n))
	}
	start := it.at(v.start)
	c := it.byteAt(v.start)
	if c == '{' || c == '[' {
		end := it.n
		if v.start+1 < it.idxLen {
			end = it.at(v.start + 1)
		}
		if start < 0 || start > end || end > it.n {
			return nil, errAt(sjerr.CodeTape, int64(start))
		}
		return it.b[start:end], nil
	}
	end, err := v.tokenEndByte(v.start)
	if err != nil {
		return nil, err
	}
	for end < it.n && isJSONWhitespace(it.b[end]) {
		end++
	}
	if start < 0 || start > end || end > it.n {
		return nil, errAt(sjerr.CodeTape, int64(start))
	}
	return it.b[start:end], nil
}

// RawJSON returns the raw JSON bytes of the object value.
func (o Object) RawJSON() ([]byte, error) { return o.v.RawJSON() }

// MarshalJSON returns the raw JSON of the object value.
func (o Object) MarshalJSON() ([]byte, error) { return o.v.RawJSON() }

// RawJSON returns the raw JSON bytes of the array value.
func (a Array) RawJSON() ([]byte, error) { return a.v.RawJSON() }

// MarshalJSON returns the raw JSON of the array value.
func (a Array) MarshalJSON() ([]byte, error) { return a.v.RawJSON() }

// RawJSON returns the root token bytes without trailing whitespace. The
// result borrows document input.
func (d *Document) RawJSON() ([]byte, error) { return d.Root().RawJSON() }

// MarshalJSON returns the raw JSON of the whole document.
func (d *Document) MarshalJSON() ([]byte, error) { return d.Root().RawJSON() }

// RawJSONToken returns the root token bytes plus trailing whitespace up to
// the next token. The result borrows document input.
func (d *Document) RawJSONToken() ([]byte, error) { return d.Root().RawJSONToken() }

func isJSONWhitespace(c byte) bool {
	return c == ' ' || c == '\t' || c == '\n' || c == '\r'
}
