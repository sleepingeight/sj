package ondemand

import "github.com/sleepingeight/sj/internal/sjerr"

// Document is a lazy on-demand document. Its root value is consumed in order,
// matching the upstream cursor semantics. Keep the document and any borrowed
// input alive while using its values. A parser-owned document is invalidated by
// later parser calls; a document parsed with IterateIntoPadded stays valid until
// it is reused or its caller-owned input is changed. Owned strings returned by
// value accessors remain valid after reuse; byte slices borrow document storage.
type Document struct{ v Value }

// Root returns the root value.
func (d *Document) Root() Value {
	if d == nil {
		return Value{}
	}
	return d.v
}

// Type returns the root type without consuming it.
func (d *Document) Type() (Type, error) { return d.Root().Type() }

// IsScalar reports whether the root is a scalar.
func (d *Document) IsScalar() bool { return d.Root().IsScalar() }

// Rewind resets the document cursor to the root value and clears container
// cursors, so iteration can start again.
func (d *Document) Rewind() error {
	if err := d.Root().Rewind(); err != nil {
		return err
	}
	d.v.it.clearObjectPositions()
	return nil
}

// IsAlive reports whether the document iterator is still usable.
func (d *Document) IsAlive() bool { return d.Root().IsAlive() }

// rootScalarDone rejects trailing content after a root scalar and advances the
// document cursor past the root token.
func (d *Document) rootScalarDone() error {
	v := d.Root()
	if v.it == nil {
		return errAt(sjerr.CodeIncompleteArrayOrObject, 0)
	}
	end, err := v.skipValue(v.start)
	if err != nil {
		return err
	}
	if end < v.it.count() {
		return errAt(sjerr.CodeTrailingContent, int64(v.it.at(end)))
	}
	v.it.pos = end
	return nil
}

// String returns the root string value as an owned string.
func (d *Document) String() (string, error) {
	v, err := d.Root().String()
	if err != nil {
		return v, err
	}
	return v, d.rootScalarDone()
}

// Int64 returns the root value as int64.
func (d *Document) Int64() (int64, error) {
	v, err := d.Root().Int64()
	if err != nil {
		return v, err
	}
	return v, d.rootScalarDone()
}

// Uint64 returns the root value as uint64.
func (d *Document) Uint64() (uint64, error) {
	v, err := d.Root().Uint64()
	if err != nil {
		return v, err
	}
	return v, d.rootScalarDone()
}

// Float64 returns the root value as float64.
func (d *Document) Float64() (float64, error) {
	v, err := d.Root().Float64()
	if err != nil {
		return v, err
	}
	return v, d.rootScalarDone()
}

// Int32 returns the root value as int32.
func (d *Document) Int32() (int32, error) {
	v, err := d.Root().Int32()
	if err != nil {
		return v, err
	}
	return v, d.rootScalarDone()
}

// Uint32 returns the root value as uint32.
func (d *Document) Uint32() (uint32, error) {
	v, err := d.Root().Uint32()
	if err != nil {
		return v, err
	}
	return v, d.rootScalarDone()
}

// Int16 returns the root value as int16.
func (d *Document) Int16() (int16, error) {
	v, err := d.Root().Int16()
	if err != nil {
		return v, err
	}
	return v, d.rootScalarDone()
}

// Uint16 returns the root value as uint16.
func (d *Document) Uint16() (uint16, error) {
	v, err := d.Root().Uint16()
	if err != nil {
		return v, err
	}
	return v, d.rootScalarDone()
}

// Int8 returns the root value as int8.
func (d *Document) Int8() (int8, error) {
	v, err := d.Root().Int8()
	if err != nil {
		return v, err
	}
	return v, d.rootScalarDone()
}

// Uint8 returns the root value as uint8.
func (d *Document) Uint8() (uint8, error) {
	v, err := d.Root().Uint8()
	if err != nil {
		return v, err
	}
	return v, d.rootScalarDone()
}

// Float32 returns the root value as float32.
func (d *Document) Float32() (float32, error) {
	v, err := d.Root().Float32()
	if err != nil {
		return v, err
	}
	return v, d.rootScalarDone()
}

// IsString reports whether the root value is a string.
func (d *Document) IsString() (bool, error) { return d.Root().IsString() }

// IsNegative reports whether the root value is a negative number.
func (d *Document) IsNegative() bool { return d.Root().IsNegative() }

// IsInteger reports whether the root value is an integer token.
func (d *Document) IsInteger() (bool, error) { return d.Root().IsInteger() }

// NumberType classifies the root number token.
func (d *Document) NumberType() (NumKind, error) { return d.Root().NumberType() }

// Bool returns the root value as bool.
func (d *Document) Bool() (bool, error) {
	v, err := d.Root().Bool()
	if err != nil {
		return v, err
	}
	return v, d.rootScalarDone()
}

// IsNull reports whether the root value is null.
func (d *Document) IsNull() (bool, error) {
	v, err := d.Root().IsNull()
	if err != nil {
		return false, err
	}
	return v, d.rootScalarDone()
}

// Int64InString parses an int64 stored inside a root JSON string.
func (d *Document) Int64InString() (int64, error) {
	v, err := d.Root().Int64InString()
	if err != nil {
		return 0, err
	}
	return v, d.rootScalarDone()
}

// Uint64InString parses a uint64 stored inside a root JSON string.
func (d *Document) Uint64InString() (uint64, error) {
	v, err := d.Root().Uint64InString()
	if err != nil {
		return 0, err
	}
	return v, d.rootScalarDone()
}

// Float64InString parses a float64 stored inside a root JSON string.
func (d *Document) Float64InString() (float64, error) {
	v, err := d.Root().Float64InString()
	if err != nil {
		return 0, err
	}
	return v, d.rootScalarDone()
}

// NumberInString parses a Number stored inside a root JSON string.
func (d *Document) NumberInString() (Number, error) {
	v, err := d.Root().NumberInString()
	if err != nil {
		return Number{}, err
	}
	return v, d.rootScalarDone()
}

// FindField returns the named root-object field, searching from the current
// object cursor and comparing raw key bytes.
func (d *Document) FindField(key string) (Value, error) {
	return d.Root().FindField(key)
}

// FindFieldUnordered searches from the current position and then restarts from
// the beginning of the root object if needed.
func (d *Document) FindFieldUnordered(key string) (Value, error) {
	return d.Root().FindFieldUnordered(key)
}

// CurrentDepth returns the nesting depth of the root value.
func (d *Document) CurrentDepth() int { return d.Root().CurrentDepth() }

// AtEnd reports whether the document is fully consumed without a fatal error.
func (d *Document) AtEnd() bool { return d.Root().AtEnd() }

// Validate walks the whole document and validates grammar, escapes, and
// nesting limits without consuming it.
// Validate checks the whole document and rewinds it afterwards, matching the
// C++ document::validate cursor behavior.
func (d *Document) Validate() error {
	if d == nil || d.v.it == nil {
		return d.Root().Validate()
	}
	it := d.v.it
	if !it.isDead() {
		it.pos = d.v.start
		d.v.it.clearObjectPositions()
	}
	err := d.v.Validate()
	if !it.isDead() {
		it.pos = d.v.start
		d.v.it.clearObjectPositions()
	}
	return err
}

// documentState couples a parser-owned document with its iterator in one
// allocation so values inside the document keep the iterator alive.
type documentState struct {
	doc Document
	it  iterator
}

func setDocumentRoot(doc *Document, it *iterator) {
	if doc.v.it != it {
		doc.v = Value{it: it, start: 0, depth: 1}
		return
	}
	doc.v.start = 0
}
