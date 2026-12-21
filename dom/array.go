package dom

import "slices"

// Len returns the array element count, saturated at 0xFFFFFF.
func (a Array) Len() int { return a.e.Len() }

// At returns the i-th array element.
func (a Array) At(i int) (Element, error) { return a.e.At(i) }

// ArrayIterator is a forward iterator over a DOM array. Its zero value is
// exhausted.
type ArrayIterator struct {
	doc  *domStore
	pos  int
	end  int
	flat bool
}

// Iterator returns a forward iterator positioned at the first element. A
// scalar-only array takes the flat path, where its end cell carries a flag in
// bit 32 and iteration advances one tape position at a time.
func (a Array) Iterator() ArrayIterator {
	if a.e.doc == nil {
		return ArrayIterator{}
	}
	doc := a.e.doc
	cell := doc.tape[a.e.pos]
	endCell := int(cell&0xffffffff) - 1
	return ArrayIterator{
		doc:  doc,
		pos:  a.e.pos + 1,
		end:  endCell,
		flat: doc.tape[endCell]&(1<<32) != 0,
	}
}

// IsFlat reports whether the array contains only scalar elements. Forward
// traversal of a flat array can use AdvanceFlat without tape link checks.
func (a Array) IsFlat() bool {
	if a.e.doc == nil {
		return false
	}
	cell := a.e.doc.tape[a.e.pos]
	endCell := int(cell&0xffffffff) - 1
	return a.e.doc.tape[endCell]&(1<<32) != 0
}

// Valid reports whether the iterator points at an element. It is the
// condition of a range loop:
//
//	for it := array.Iterator(); it.Valid(); it = it.Advance() {
//		element := it.Current()
//		...
//	}
func (it ArrayIterator) Valid() bool { return it.pos < it.end }

// Current returns the element at the iterator position. Call it only when
// Valid reports true.
func (it ArrayIterator) Current() Element {
	return Element{doc: it.doc, pos: it.pos}
}

// Advance returns an iterator positioned at the next element. Call it only
// when Valid reports true. It skips nested containers through the tape link.
func (it ArrayIterator) Advance() ArrayIterator {
	p := it.pos
	it.pos = p + 1
	cell := loadTapeCell(it.doc, p)
	tag := uint8(cell >> tapeTagShift)
	if tag-tagArrayStart <= tagObjectStart-tagArrayStart {
		it.pos = int(cell & 0xffffffff)
	}
	return it
}

// AdvanceFlat returns an iterator positioned at the next element using the
// flat scalar step. Call it only when Valid reports true and when the array
// was flat (see IsFlat).
func (it ArrayIterator) AdvanceFlat() ArrayIterator {
	it.pos++
	return it
}

// Next returns the next element and reports whether one was available.
func (it *ArrayIterator) Next() (Element, bool) {
	p := it.pos
	if p >= it.end {
		return Element{}, false
	}
	if !it.flat {
		cell := loadTapeCell(it.doc, p)
		tag := uint8(cell >> tapeTagShift)
		if tag-tagArrayStart <= tagObjectStart-tagArrayStart {
			it.pos = int(cell & 0xffffffff)
		} else {
			it.pos = p + 1
		}
	} else {
		it.pos = p + 1
	}
	return Element{doc: it.doc, pos: p}, true
}

// ArrayReverseIterator visits a DOM array's elements in reverse order.
type ArrayReverseIterator struct {
	doc        *domStore
	arrayStart int
	pos        int
	flat       bool
}

// reverseElementStart returns the tape index of the element whose final cell
// is scan. A nested container ends with a closing tag that links back to its
// opening tag. All other elements occupy one cell.
func reverseElementStart(doc *domStore, scan int) int {
	cell := loadTapeCell(doc, scan)
	tag := uint8(cell >> tapeTagShift)
	if tag-tagArrayEnd <= tagObjectEnd-tagArrayEnd {
		return int(cell & 0xffffffff)
	}
	return scan
}

// ReverseIterator returns an iterator positioned at the last element.
func (a Array) ReverseIterator() ArrayReverseIterator {
	doc := a.e.doc
	if doc == nil {
		return ArrayReverseIterator{}
	}
	if uint(a.e.pos) >= uint(len(doc.tape)) {
		return ArrayReverseIterator{}
	}
	cell := doc.tape[a.e.pos]
	if uint8(cell>>tapeTagShift) != tagArrayStart {
		return ArrayReverseIterator{}
	}
	endCell := int(cell&0xffffffff) - 1
	flat := doc.tape[endCell]&(1<<32) != 0
	scan := endCell - 1
	pos := a.e.pos
	if scan > a.e.pos {
		pos = scan
		if !flat {
			pos = reverseElementStart(doc, scan)
		}
	}
	return ArrayReverseIterator{
		doc:        doc,
		arrayStart: a.e.pos,
		pos:        pos,
		flat:       flat,
	}
}

// Valid reports whether the reverse iterator points at an element.
func (it ArrayReverseIterator) Valid() bool {
	return it.doc != nil && it.pos > it.arrayStart
}

// Current returns the element at the reverse iterator position. Call it only
// when Valid reports true.
func (it ArrayReverseIterator) Current() Element {
	return Element{doc: it.doc, pos: it.pos}
}

// Advance returns a reverse iterator positioned at the previous element. Call
// it only when Valid reports true. A scalar-only array decrements the tape
// index. Otherwise nested containers are skipped through the tape link.
func (it ArrayReverseIterator) Advance() ArrayReverseIterator {
	scan := it.pos - 1
	if scan <= it.arrayStart {
		it.pos = it.arrayStart
		return it
	}
	if !it.flat {
		scan = reverseElementStart(it.doc, scan)
	}
	it.pos = scan
	return it
}

// Next returns the next element in reverse order and reports whether one was
// available.
func (it *ArrayReverseIterator) Next() (Element, bool) {
	if it.doc == nil || it.pos <= it.arrayStart {
		return Element{}, false
	}
	p := it.pos
	if it.flat {
		it.pos = p - 1
	} else {
		it.pos = reverseElementStart(it.doc, p-1)
	}
	return Element{doc: it.doc, pos: p}, true
}

// Range calls fn for each element in order. Returning false stops iteration.
func (a Array) Range(fn func(index int, value Element) bool) {
	it := a.Iterator()
	if it.flat {
		for i := 0; it.Valid(); i++ {
			if !fn(i, it.Current()) {
				return
			}
			it = it.AdvanceFlat()
		}
		return
	}
	for i := 0; it.Valid(); i++ {
		if !fn(i, it.Current()) {
			return
		}
		it = it.Advance()
	}
}

// ReverseRange calls fn for each element in reverse order. Returning false
// stops iteration.
func (a Array) ReverseRange(fn func(index int, value Element) bool) {
	if a.e.doc == nil {
		return
	}
	it := a.ReverseIterator()
	for idx := a.e.Len() - 1; idx >= 0; idx-- {
		if !it.Valid() {
			return
		}
		if !fn(idx, it.Current()) {
			return
		}
		it = it.Advance()
	}
}

// ReverseElements materializes the array elements in reverse order.
func (a Array) ReverseElements() []Element {
	out := make([]Element, 0, a.Len())
	it := a.ReverseIterator()
	for it.Valid() {
		out = append(out, it.Current())
		it = it.Advance()
	}
	return out
}

// Elements materializes the array elements.
func (a Array) Elements() []Element {
	out := make([]Element, 0, a.Len())
	return a.AppendElements(out)
}

// AppendElements appends the array elements in order to out and returns the
// extended slice. It reuses the capacity of out. A scalar-only array is copied
// directly from the tape without per-element iterator dispatch.
func (a Array) AppendElements(out []Element) []Element {
	doc := a.e.doc
	if doc == nil {
		return out
	}
	cell := doc.tape[a.e.pos]
	endCell := int(cell&0xffffffff) - 1
	if doc.tape[endCell]&(1<<32) != 0 {
		start := a.e.pos + 1
		n := endCell - start
		if n <= 0 {
			return out
		}
		out = slices.Grow(out, n)
		old := len(out)
		out = out[:old+n]
		dst := out[old:]
		for i := range dst {
			dst[i] = Element{doc: doc, pos: start + i}
		}
		return out
	}
	if n := int((cell >> 32) & 0xffffff); n > 0 {
		out = slices.Grow(out, n)
	}
	it := a.Iterator()
	for it.Valid() {
		out = append(out, it.Current())
		it = it.Advance()
	}
	return out
}
