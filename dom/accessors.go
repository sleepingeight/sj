package dom

import (
	"math"
	"unsafe"

	"github.com/sleepingeight/sj/internal/sjerr"
)

// IsNull reports whether the element is null.
func (e Element) IsNull() bool { return e.tag() == tagNull }

// IsArray reports whether the element is a JSON array.
func (e Element) IsArray() bool { return e.tag() == tagArrayStart }

// IsObject reports whether the element is a JSON object.
func (e Element) IsObject() bool { return e.tag() == tagObjectStart }

// IsString reports whether the element is a JSON string.
func (e Element) IsString() bool { return e.tag() == tagString }

// IsInt64 reports whether the element can be read as an int64.
func (e Element) IsInt64() bool {
	cell := e.cell()
	switch uint8(cell >> tapeTagShift) {
	case tagInt:
		return true
	case tagUint:
		return loadNumBits(e.doc, cell&tapePayloadMask) <= math.MaxInt64
	default:
		return false
	}
}

// IsUint64 reports whether the element can be read as a uint64.
func (e Element) IsUint64() bool {
	cell := e.cell()
	switch uint8(cell >> tapeTagShift) {
	case tagUint:
		return true
	case tagInt:
		return int64(loadNumBits(e.doc, cell&tapePayloadMask)) >= 0
	default:
		return false
	}
}

// IsDouble reports whether the element can be read as a float64.
func (e Element) IsDouble() bool {
	switch e.tag() {
	case tagInt, tagUint, tagFloat:
		return true
	default:
		return false
	}
}

// IsNumber reports whether the element is a JSON number.
func (e Element) IsNumber() bool { return e.IsDouble() }

// IsBool reports whether the element is a JSON boolean.
func (e Element) IsBool() bool {
	return e.tag() == tagFalse || e.tag() == tagTrue
}

// IsBigInt reports whether the element is a big-integer token.
func (e Element) IsBigInt() bool { return e.tag() == tagBigInt }

// BigInt returns the original decimal digits of a TypeBigInt element,
// including the minus sign when present. The returned string is a copy.
func (e Element) BigInt() (string, error) {
	cell := e.cell()
	if uint8(cell>>tapeTagShift) != tagBigInt {
		return "", staticError(sjerr.CodeIncorrectType)
	}
	return string(loadStringBytes(e.doc, int(cell&tapePayloadMask))), nil
}

// Number returns the parsed number value.
func (e Element) Number() (Number, error) {
	cell := e.cell()
	switch uint8(cell >> tapeTagShift) {
	case tagInt:
		return Number{Kind: NumInt64, I64: int64(loadNumBits(e.doc, cell&tapePayloadMask))}, nil
	case tagUint:
		return Number{Kind: NumUint64, U64: loadNumBits(e.doc, cell&tapePayloadMask)}, nil
	case tagFloat:
		return Number{
			Kind: NumFloat64,
			F64:  math.Float64frombits(loadNumBits(e.doc, cell&tapePayloadMask)),
		}, nil
	}
	return Number{}, staticError(sjerr.CodeIncorrectType)
}

// Int64 returns the element as int64.
func (e Element) Int64() (int64, error) {
	cell := e.cell()
	tag := uint8(cell >> tapeTagShift)
	if tag == tagInt || tag == tagUint {
		v := loadNumBits(e.doc, cell&tapePayloadMask)
		if tag == tagInt {
			return int64(v), nil
		}
		if v <= math.MaxInt64 {
			return int64(v), nil
		}
		return 0, staticError(sjerr.CodeNumberOutOfRange)
	}
	return 0, staticError(sjerr.CodeIncorrectType)
}

// Uint64 returns the element as uint64.
func (e Element) Uint64() (uint64, error) {
	cell := e.cell()
	tag := uint8(cell >> tapeTagShift)
	if tag == tagUint || tag == tagInt {
		v := loadNumBits(e.doc, cell&tapePayloadMask)
		if tag == tagUint {
			return v, nil
		}
		if int64(v) >= 0 {
			return v, nil
		}
		return 0, staticError(sjerr.CodeNumberOutOfRange)
	}
	return 0, staticError(sjerr.CodeIncorrectType)
}

// Float64 returns the element as float64.
func (e Element) Float64() (float64, error) {
	cell := e.cell()
	tag := uint8(cell >> tapeTagShift)
	switch tag {
	case tagInt:
		return float64(int64(loadNumBits(e.doc, cell&tapePayloadMask))), nil
	case tagUint:
		return float64(loadNumBits(e.doc, cell&tapePayloadMask)), nil
	case tagFloat:
		return math.Float64frombits(loadNumBits(e.doc, cell&tapePayloadMask)), nil
	}
	return 0, staticError(sjerr.CodeIncorrectType)
}

// Bool returns the element as bool.
func (e Element) Bool() (bool, error) {
	switch e.tag() {
	case tagTrue:
		return true, nil
	case tagFalse:
		return false, nil
	}
	return false, staticError(sjerr.CodeIncorrectType)
}

// MustInt64 returns the element as int64, panicking with an error carrying
// CodeIncorrectType when the element is not an int64.
func (e Element) MustInt64() int64 {
	cell := e.cell()
	if uint8(cell>>tapeTagShift) == tagInt {
		return int64(loadNumBits(e.doc, cell&tapePayloadMask))
	}
	panic(staticError(sjerr.CodeIncorrectType))
}

// MustUint64 returns the element as uint64, panicking with an error carrying
// CodeIncorrectType when the element is not a uint64.
func (e Element) MustUint64() uint64 {
	cell := e.cell()
	if uint8(cell>>tapeTagShift) == tagUint {
		return loadNumBits(e.doc, cell&tapePayloadMask)
	}
	if uint8(cell>>tapeTagShift) == tagInt {
		if v := int64(loadNumBits(e.doc, cell&tapePayloadMask)); v >= 0 {
			return uint64(v)
		}
	}
	panic(staticError(sjerr.CodeIncorrectType))
}

// MustFloat64 returns the element as float64, panicking with an error carrying
// CodeIncorrectType when the element is not a number.
func (e Element) MustFloat64() float64 {
	cell := e.cell()
	tag := uint8(cell >> tapeTagShift)
	switch tag {
	case tagFloat:
		return math.Float64frombits(loadNumBits(e.doc, cell&tapePayloadMask))
	case tagInt:
		return float64(int64(loadNumBits(e.doc, cell&tapePayloadMask)))
	case tagUint:
		return float64(loadNumBits(e.doc, cell&tapePayloadMask))
	}
	panic(staticError(sjerr.CodeIncorrectType))
}

// MustBool returns the element as bool, panicking with an error carrying
// CodeIncorrectType when the element is not a bool.
func (e Element) MustBool() bool {
	switch e.tag() {
	case tagTrue:
		return true
	case tagFalse:
		return false
	}
	panic(staticError(sjerr.CodeIncorrectType))
}

func stringBytesForCell(doc *domStore, cell uint64) []byte {
	return loadStringBytes(doc, int(cell&tapePayloadMask))
}

// String returns a newly allocated string containing the decoded bytes.
func (e Element) String() (string, error) {
	cell := e.cell()
	if uint8(cell>>tapeTagShift) != tagString {
		return "", staticError(sjerr.CodeIncorrectType)
	}
	return string(stringBytesForCell(e.doc, cell)), nil
}

// StringBytes returns the decoded string bytes without copying. The slice
// borrows the parser arena and remains valid until the parser is reused.
func (e Element) StringBytes() ([]byte, error) {
	cell := e.cell()
	if uint8(cell>>tapeTagShift) != tagString {
		return nil, staticError(sjerr.CodeIncorrectType)
	}
	return stringBytesForCell(e.doc, cell), nil
}

// StringLength returns the decoded string length in bytes, including embedded
// NUL bytes. It returns an error carrying CodeIncorrectType for non-strings.
func (e Element) StringLength() (int, error) {
	cell := e.cell()
	if uint8(cell>>tapeTagShift) != tagString {
		return 0, staticError(sjerr.CodeIncorrectType)
	}
	return loadStringLength(e.doc, int(cell&tapePayloadMask)), nil
}

// CStr returns the decoded string bytes plus a trailing NUL terminator without
// copying. The slice borrows the parser arena and remains valid until the
// parser is reused. Embedded NUL bytes are preserved before the terminator.
func (e Element) CStr() ([]byte, error) {
	cell := e.cell()
	if uint8(cell>>tapeTagShift) != tagString {
		return nil, staticError(sjerr.CodeIncorrectType)
	}
	off := int(cell & tapePayloadMask)
	body := stringBytesForCell(e.doc, cell)
	return e.doc.strs[off+4 : off+4+len(body)+1], nil
}

func (e Element) containerChild(i int) (Element, bool) {
	doc := e.doc
	tp := unsafe.Pointer(doc.tapePtr)
	cell := *(*uint64)(unsafe.Add(tp, uintptr(e.pos)*8))
	kind := uint8(cell >> tapeTagShift)
	if kind != tagArrayStart && kind != tagObjectStart {
		return Element{}, false
	}
	p := e.pos + 1
	if kind == tagObjectStart {
		for idx := 0; idx <= i; idx++ {
			keyCell := *(*uint64)(unsafe.Add(tp, uintptr(p)*8))
			if uint8(keyCell>>tapeTagShift) == tagObjectEnd {
				return Element{}, false
			}
			p++
			if idx == i {
				return Element{doc: doc, pos: p}, true
			}
			vcell := *(*uint64)(unsafe.Add(tp, uintptr(p)*8))
			if t := uint8(vcell >> tapeTagShift); t == tagArrayStart || t == tagObjectStart {
				p = int(vcell & 0xffffffff)
			} else {
				p++
			}
		}
		return Element{}, false
	}
	for idx := 0; idx <= i; idx++ {
		vcell := *(*uint64)(unsafe.Add(tp, uintptr(p)*8))
		if uint8(vcell>>tapeTagShift) == tagArrayEnd {
			return Element{}, false
		}
		if idx == i {
			return Element{doc: doc, pos: p}, true
		}
		if t := uint8(vcell >> tapeTagShift); t == tagArrayStart || t == tagObjectStart {
			p = int(vcell & 0xffffffff)
		} else {
			p++
		}
	}
	return Element{}, false
}

// Len returns the element count of an array or member count of an object,
// saturated at 0xFFFFFF. It returns zero for scalars.
func (e Element) Len() int {
	if e.doc == nil {
		return 0
	}
	cell := e.cell()
	tag := uint8(cell >> tapeTagShift)
	if tag == tagArrayStart || tag == tagObjectStart {
		return int((cell >> 32) & 0xffffff)
	}
	return 0
}

// At returns the i-th array element.
func (e Element) At(i int) (Element, error) {
	cell := e.cell()
	if uint8(cell>>tapeTagShift) != tagArrayStart {
		return Element{}, staticError(sjerr.CodeIncorrectType)
	}
	endCell := int(cell&0xffffffff) - 1
	if loadTapeCell(e.doc, endCell)&(1<<32) != 0 {
		count := endCell - (e.pos + 1)
		if uint(i) >= uint(count) {
			return Element{}, staticError(sjerr.CodeIndexOutOfBounds)
		}
		return Element{doc: e.doc, pos: e.pos + 1 + i}, nil
	}
	count := int((cell >> 32) & 0xffffff)
	if count < tapeCountMax && uint(i) >= uint(count) {
		return Element{}, staticError(sjerr.CodeIndexOutOfBounds)
	}
	// A reverse step costs about half a forward step, so walk from the
	// nearer end whenever the exact count is known.
	if count < tapeCountMax && i > count/2 {
		if child, ok := e.containerChildReverse(i); ok {
			return child, nil
		}
		return Element{}, staticError(sjerr.CodeIndexOutOfBounds)
	}
	child, ok := e.containerChild(i)
	if !ok {
		return Element{}, staticError(sjerr.CodeIndexOutOfBounds)
	}
	return child, nil
}

// containerChildReverse returns the i-th array child by walking back from the
// array end. A closing container cell links to its opening cell, so one tape
// load per skipped element is enough.
func (e Element) containerChildReverse(i int) (Element, bool) {
	doc := e.doc
	tp := unsafe.Pointer(doc.tapePtr)
	cell := *(*uint64)(unsafe.Add(tp, uintptr(e.pos)*8))
	if uint8(cell>>tapeTagShift) != tagArrayStart {
		return Element{}, false
	}
	q := int(cell&0xffffffff) - 2 // final cell of the last element
	for idx := int((cell>>32)&0xffffff) - 1; idx > i; idx-- {
		q = reverseElementStart(doc, q) - 1
	}
	return Element{doc: doc, pos: reverseElementStart(doc, q)}, true
}

// Get returns the value for key in an object element.
func (e Element) Get(key string) (Element, error) {
	if e.tag() != tagObjectStart {
		return Element{}, staticError(sjerr.CodeIncorrectType)
	}
	return getObjectFrom(e, e.pos+1, key)
}

// GetCaseInsensitive returns the value for key using ASCII case-insensitive
// matching on decoded object keys. Embedded NUL bytes compare normally.
func (e Element) GetCaseInsensitive(key string) (Element, error) {
	if e.tag() != tagObjectStart {
		return Element{}, staticError(sjerr.CodeIncorrectType)
	}
	return (Object{e: e}).GetCaseInsensitive(key)
}

// Object returns the element as an Object.
func (e Element) Object() (Object, error) {
	if e.tag() != tagObjectStart {
		return Object{}, staticError(sjerr.CodeIncorrectType)
	}
	return Object{e: e}, nil
}

// Array returns the element as an Array.
func (e Element) Array() (Array, error) {
	if e.tag() != tagArrayStart {
		return Array{}, staticError(sjerr.CodeIncorrectType)
	}
	return Array{e: e}, nil
}

// bytesToStringView returns a string sharing b's backing array.
func bytesToStringView(b []byte) string {
	if len(b) == 0 {
		return ""
	}
	return unsafe.String(unsafe.SliceData(b), len(b))
}

// equalStringBytes reports whether s and b have identical bytes.
func equalStringBytes(s string, b []byte) bool {
	if len(s) != len(b) {
		return false
	}
	for i := range b {
		if s[i] != b[i] {
			return false
		}
	}
	return true
}
