package ondemand

import "github.com/sleepingeight/sj/internal/sjerr"

// Type is the JSON type of a value or document.
type Type uint8

// JSON value types.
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

// valueTypes maps a leading JSON token byte to its public Type. Unknown bytes
// map to TypeNumber so malformed numbers report number errors when accessed.
var valueTypes = func() (t [256]Type) {
	for i := range t {
		t[i] = TypeNumber
	}
	t['{'] = TypeObject
	t['['] = TypeArray
	t['"'] = TypeString
	t['t'] = TypeBool
	t['f'] = TypeBool
	t['n'] = TypeNull
	return
}()

// RawString is a raw JSON string token, including its surrounding quotes.
type RawString []byte

// String returns an owned string copy of the raw token.
func (r RawString) String() string { return string(r) }

// Value is a handle to one value in an on-demand document. It is a cursor
// position, not a snapshot, and container iteration advances shared state.
type Value struct {
	it    *iterator
	start int
	// depth is the C++ value_iterator depth: 1 for the document root and one
	// more for each enclosing container. Zero means unknown.
	depth int
}

// valueDepth returns the value's nesting depth, scanning the token list when
// the handle was built without one.
func (v Value) valueDepth() int {
	if v.depth > 0 {
		return v.depth
	}
	return v.CurrentDepth()
}

// Type returns the value type without parsing its contents.
func (v Value) Type() (Type, error) {
	if v.it == nil || uint(v.start) >= uint(v.it.idxLen) {
		n := 0
		if v.it != nil {
			n = v.it.n
		}
		return TypeNull, errAt(sjerr.CodeIncompleteArrayOrObject, int64(n))
	}
	return valueTypes[v.it.byteAt(v.start)], nil
}

// IsScalar reports whether the value is a scalar rather than an object or
// array.
func (v Value) IsScalar() bool {
	if v.it == nil || uint(v.start) >= uint(v.it.idxLen) {
		return false
	}
	c := v.it.byteAt(v.start)
	return c != '{' && c != '['
}

// Rewind moves the shared cursor back to this value.
func (v Value) Rewind() error {
	if v.it == nil || v.it.isDead() {
		return staticError(sjerr.CodeTape)
	}
	v.it.pos = v.start
	v.it.depth = v.valueDepth()
	return nil
}

// IsAlive reports whether the value's iterator is still usable.
func (v Value) IsAlive() bool { return v.it != nil && !v.it.isDead() }

// Field is one object member: a raw key token and its value.
type Field struct {
	Key RawString
	Val Value
}

// Value returns the member value.
func (f Field) Value() Value { return f.Val }

// RawToken returns the raw key token including quotes and the whitespace
// between the key and its colon. It borrows the document input.
func (f Field) RawToken() []byte {
	it := f.Val.it
	if it == nil {
		return []byte(f.Key)
	}
	keyPos, colonPos := f.keyPos(), f.Val.start-1
	if keyPos < 0 || colonPos < 0 || colonPos >= it.idxLen {
		return []byte(f.Key)
	}
	start, end := it.at(keyPos), it.at(colonPos)
	if start < 0 || end < start || end > it.n {
		return []byte(f.Key)
	}
	return it.b[start:end]
}

// EscapedKey returns the raw key content without surrounding quotes.
func (f Field) EscapedKey() string {
	if len(f.Key) < 2 {
		return ""
	}
	return string(f.Key[1 : len(f.Key)-1])
}

// Object is an on-demand object cursor.
type Object struct {
	v Value
	// locked marks a yielded field whose iterator step is still pending.
	locked bool
	// done marks an object whose iteration finished or failed.
	done bool
	// failed marks an errored field already delivered; the next call ends.
	failed bool
	// pos and pendingValue mirror the shared cursor for the fast separator
	// path after a yielded field.
	pos          int
	pendingValue bool
}

// Value returns the object as a Value.
func (o Object) Value() Value { return o.v }

// Array is an on-demand array cursor.
type Array struct {
	v   Value
	pos int
	// locked marks a yielded child whose iterator step is still pending.
	locked bool
	// done marks an array whose iteration finished or failed.
	done bool
	// started marks an array that yielded at least one element.
	started bool
	// checked marks an array whose pre-iteration guards ran.
	checked bool
	// skipGuard suppresses the pre-iteration guards for an At walk.
	skipGuard bool
	// noSafeCheck skips the one-time container safety scan during an At walk.
	noSafeCheck bool
}

// Value returns the array as a Value.
func (a Array) Value() Value { return a.v }
