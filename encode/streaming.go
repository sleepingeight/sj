package encode

import (
	"io"
)

const streamBufferSize = 16 << 10

// Encoder writes JSON values to an io.Writer with a bounded reusable buffer.
// It produces the same encoding as Marshal for supported values. It flushes
// completed chunks to the writer and does not build the entire output in
// memory. The zero value is not usable. Create an Encoder with NewEncoder.
type Encoder struct {
	w           io.Writer
	buf         []byte
	scratch     []byte
	escapeHTML  bool
	sortMapKeys bool

	// Scratch storage for map order. Encode reuses this storage across calls.
	anySort   []mapAnyEntry
	slotSort  []mapSlotEntry
	mapAddrs  []uintptr
	mapFrames []anySlotFrame
	keySort   []mapReflectEntry
	packed    []uint64
	keyText   []byte
}

// NewEncoder returns an Encoder that writes JSON to w with HTML escaping
// enabled.
func NewEncoder(w io.Writer) *Encoder {
	return &Encoder{w: w, buf: make([]byte, 0, streamBufferSize),
		escapeHTML: true, sortMapKeys: true}
}

// Init resets e to a fresh streaming encoder that writes to w with HTML
// escaping enabled. It lets the encoding/json wrapper embed an Encoder without
// a second allocation.
func (e *Encoder) Init(w io.Writer) {
	*e = Encoder{w: w, buf: make([]byte, 0, streamBufferSize),
		escapeHTML: true, sortMapKeys: true}
}

// SetEscapeHTML specifies whether the encoder escapes problematic HTML
// characters inside JSON quoted strings. The default is true. The encoder
// escapes U+2028 and U+2029 for both values of on.
func (e *Encoder) SetEscapeHTML(on bool) {
	e.escapeHTML = on
}

// SetSortMapKeys specifies whether the encoder emits map entries in sorted key
// order. Sort order is on by default, as in encoding/json. A false value
// makes the encoder emit map keys in Go map iteration order.
func (e *Encoder) SetSortMapKeys(on bool) {
	e.sortMapKeys = on
}

// Encode writes the JSON encoding of v to the writer of the encoder. The
// encoding matches Marshal for supported values. These values include struct
// tags, map keys, RawMessage values, and MarshalJSON or TextMarshaler hooks. It writes
// output in chunks while it encodes the value, so large containers do not need
// a buffer proportional to the whole result.
func (e *Encoder) Encode(v any) error {
	o := marshalOut{
		buf:         e.buf[:0],
		w:           e.w,
		escapeHTML:  e.escapeHTML,
		sortMapKeys: e.sortMapKeys,
		arena:       e.scratch,
		anySort:     e.anySort,
		slotSort:    e.slotSort,
		mapAddrs:    e.mapAddrs,
		mapFrames:   e.mapFrames,
		keySort:     e.keySort,
		packed:      e.packed,
		keyText:     e.keyText,
	}
	o.writeAny(v)
	e.scratch = o.arena
	e.anySort = o.anySort[:cap(o.anySort)]
	e.slotSort = o.slotSort[:cap(o.slotSort)]
	e.mapAddrs = o.mapAddrs[:cap(o.mapAddrs)]
	e.mapFrames = o.mapFrames[:0]
	e.keySort = o.keySort[:cap(o.keySort)]
	e.packed = o.packed[:cap(o.packed)]
	e.keyText = o.keyText[:cap(o.keyText)]
	if o.err != nil {
		e.buf = o.buf[:0]
		return o.err
	}
	if !o.flushLocked() {
		e.buf = o.buf[:0]
		return o.err
	}
	e.buf = o.buf[:0]
	return nil
}

// writeAll writes b completely to w. It reports short writes and errors.
func writeAll(w io.Writer, b []byte) error {
	for len(b) > 0 {
		n, err := w.Write(b)
		if n > 0 {
			b = b[n:]
		}
		if err != nil {
			return err
		}
		if n <= 0 {
			return io.ErrShortWrite
		}
	}
	return nil
}
