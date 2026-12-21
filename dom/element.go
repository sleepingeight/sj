package dom

// Type is the JSON type of an Element.
type Type uint8

// JSON element types.
const (
	TypeNull Type = iota
	TypeBool
	TypeNumber
	TypeString
	TypeArray
	TypeObject
	TypeBigInt
)

// String returns the type name, or "unknown" for an unrecognized type.
func (t Type) String() string {
	switch t {
	case TypeNull:
		return "null"
	case TypeBool:
		return "bool"
	case TypeNumber:
		return "number"
	case TypeString:
		return "string"
	case TypeArray:
		return "array"
	case TypeObject:
		return "object"
	case TypeBigInt:
		return "bigint"
	}
	return "unknown"
}

// tapeTagType maps a tape tag byte to its public Type value. Unknown tags map
// to TypeNull.
var tapeTagType = [256]Type{
	tagNull:        TypeNull,
	tagFalse:       TypeBool,
	tagTrue:        TypeBool,
	tagInt:         TypeNumber,
	tagUint:        TypeNumber,
	tagFloat:       TypeNumber,
	tagString:      TypeString,
	tagArrayStart:  TypeArray,
	tagObjectStart: TypeObject,
	tagBigInt:      TypeBigInt,
}

// Element is a handle into a DOM tape. The zero Element is invalid.
type Element struct {
	doc *domStore
	pos int
}

func (e Element) tag() uint8 {
	return uint8(e.cell() >> tapeTagShift)
}

func (e Element) cell() uint64 {
	return loadTapeCell(e.doc, e.pos)
}

func (e Element) payload() uint64 {
	return e.cell() & tapePayloadMask
}

func (e Element) numBits() uint64 {
	return loadNumBits(e.doc, e.payload())
}

// Type returns the JSON type of the element. The zero Element is invalid.
func (e Element) Type() Type {
	return tapeTagType[e.tag()]
}

// Equal reports whether both elements occupy the same tape position. It does
// not compare documents or values.
func (e Element) Equal(other Element) bool {
	return e.pos == other.pos
}

// Less reports whether this element's tape position precedes other's.
func (e Element) Less(other Element) bool {
	return e.pos < other.pos
}

// Object is a DOM object element.
type Object struct {
	e Element
}

// Element returns the object as an Element.
func (o Object) Element() Element {
	return o.e
}

// Array is a DOM array element.
type Array struct {
	e Element
}

// Element returns the array as an Element.
func (a Array) Element() Element {
	return a.e
}
