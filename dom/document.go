package dom

import (
	"github.com/sleepingeight/sj"
	"github.com/sleepingeight/sj/internal/sjerr"
)

// requiredCapacities returns buffer capacities sufficient for a document of
// at most capacity input bytes. The string bound covers zero-length string
// tokens that cost five arena bytes each.
func requiredCapacities(capacity int) (indexes, tape, nums, strs int) {
	indexes = capacity + 2
	tape = capacity + 4
	nums = capacity/2 + 1
	maxInt := int(^uint(0) >> 1)
	if capacity/3 <= (maxInt-8)/5 {
		strs = 5*(capacity/3) + 8
	} else {
		strs = maxInt
	}
	tinyCap := min(capacity, tinyFusedMaxLen)
	tape = max(tape, 2*tinyCap+4)
	nums = max(nums, tinyCap)
	strs = max(strs, 2*tinyCap+16)
	return indexes, tape, nums, strs
}

// Document owns the tape storage of one parsed DOM document. The zero
// value is ready to use. A Document is not safe for concurrent use.
//
// Elements returned for a document alias its storage. Parsing or a malformed
// input failure invalidates elements returned earlier and leaves the document
// empty. Capacity, padding, and file I/O failures return before parsing and
// preserve the previous document.
type Document struct {
	doc      domStore
	capacity int
}

// Root returns the root element of the document, or the zero Element when the
// document holds no parsed value.
func (d *Document) Root() Element {
	if len(d.doc.tape) == 0 {
		return Element{}
	}
	return Element{doc: &d.doc, pos: 0}
}

// Capacity returns the input size in bytes the document storage is prepared
// for. It grows when a parsed input is larger and is set exactly by Allocate.
func (d *Document) Capacity() int { return d.capacity }

// Allocate prepares storage for inputs up to capacity bytes and discards any
// parsed content. Passing zero clears the storage.
func (d *Document) Allocate(capacity int) error {
	if capacity < 0 || capacity > maxParserCapacity {
		return staticError(sjerr.CodeCapacity)
	}
	if capacity == 0 {
		d.doc.setStorage(nil, nil, nil)
		d.capacity = 0
		return nil
	}
	_, tapeCap, numsCap, strsCap := requiredCapacities(capacity)
	d.doc.setStorage(
		make([]uint64, 0, tapeCap),
		make([]uint64, 0, numsCap),
		make([]byte, 0, strsCap),
	)
	d.capacity = capacity
	return nil
}

func (d *Document) ensureCapacity(n int) {
	needed := max(n, minDOMCapacity)
	if needed <= d.capacity {
		return
	}
	_, tapeCap, numsCap, strsCap := requiredCapacities(needed)
	tape, nums, strs := d.doc.tape, d.doc.nums, d.doc.strs
	if cap(tape) < tapeCap {
		tape = make([]uint64, 0, tapeCap)
	}
	if cap(nums) < numsCap {
		nums = make([]uint64, 0, numsCap)
	}
	if cap(strs) < strsCap {
		strs = make([]byte, 0, strsCap)
	}
	d.doc.setStorage(tape, nums, strs)
	d.capacity = needed
}

func (d *Document) invalidate() {
	d.doc.setStorage(d.doc.tape[:0], d.doc.nums[:0], d.doc.strs[:0])
}

// ParseIntoDocument parses b into doc. A nil doc parses into a fresh document
// whose storage the returned element keeps alive.
func (p *Parser) ParseIntoDocument(doc *Document, b []byte) (Element, error) {
	if doc == nil {
		doc = &Document{}
	}
	if err := p.prepareCapacity(len(b)); err != nil {
		return Element{}, err
	}
	doc.ensureCapacity(len(b))
	saved := p.doc
	p.doc = doc.doc
	el, err := p.parseInput(b, len(b))
	if err == nil {
		doc.doc = p.doc
		el.doc = &doc.doc
	}
	p.doc = saved
	if err != nil {
		doc.invalidate()
		return Element{}, err
	}
	return el, nil
}

// ParseIntoDocumentUnpadded is ParseIntoDocument for unpadded input.
func (p *Parser) ParseIntoDocumentUnpadded(doc *Document, b []byte) (Element, error) {
	return p.ParseIntoDocument(doc, b)
}

// LoadIntoDocument reads path and parses its content into doc.
func (p *Parser) LoadIntoDocument(doc *Document, path string) (Element, error) {
	input, err := p.loadFile(path)
	if err != nil {
		return Element{}, err
	}
	return p.ParseIntoDocument(doc, input[:len(input)-sj.Padding])
}
