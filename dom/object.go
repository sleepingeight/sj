package dom

import (
	"encoding/binary"
	"unsafe"

	"github.com/sleepingeight/sj/internal/sjerr"
)

// Len returns the object member count, saturated at 0xFFFFFF.
func (o Object) Len() int { return o.e.Len() }

// Get returns the value for key. The first matching member wins.
func (o Object) Get(key string) (Element, error) {
	if o.e.tag() != tagObjectStart {
		return Element{}, staticError(sjerr.CodeIncorrectType)
	}
	return getObjectFrom(o.e, o.e.pos+1, key)
}

func getObjectFrom(e Element, p int, key string) (Element, error) {
	doc := e.doc
	tp := unsafe.Pointer(doc.tapePtr)
	sp := unsafe.Pointer(doc.strsPtr)
	klen := len(key)
	for {
		cell := *(*uint64)(unsafe.Add(tp, uintptr(p)*8))
		if uint8(cell>>tapeTagShift) == tagObjectEnd {
			break
		}
		p++
		off := int(cell & tapePayloadMask)
		if klen == 0 || *(*byte)(unsafe.Add(sp, uintptr(off+4))) == key[0] {
			lengthBytes := unsafe.Slice((*byte)(unsafe.Add(sp, uintptr(off))), 4)
			l := int(binary.LittleEndian.Uint32(lengthBytes))
			if l == klen {
				if klen == 1 {
					return Element{doc: doc, pos: p}, nil
				}
				body := unsafe.Slice((*byte)(unsafe.Add(sp, uintptr(off+4))), l)
				if equalStringBytes(key, body) {
					return Element{doc: doc, pos: p}, nil
				}
			}
		}
		vcell := *(*uint64)(unsafe.Add(tp, uintptr(p)*8))
		if t := uint8(vcell >> tapeTagShift); t == tagArrayStart || t == tagObjectStart {
			p = int(vcell & 0xffffffff)
		} else {
			p++
		}
	}
	return Element{}, staticError(sjerr.CodeNoSuchField)
}

// GetCaseInsensitive returns the value for key using ASCII case-insensitive
// matching on decoded object keys. Embedded NUL bytes compare normally.
func (o Object) GetCaseInsensitive(key string) (Element, error) {
	if o.e.tag() != tagObjectStart {
		return Element{}, staticError(sjerr.CodeIncorrectType)
	}
	doc := o.e.doc
	tp := unsafe.Pointer(doc.tapePtr)
	sp := unsafe.Pointer(doc.strsPtr)
	p := o.e.pos + 1
	klen := len(key)
	for {
		cell := *(*uint64)(unsafe.Add(tp, uintptr(p)*8))
		if uint8(cell>>tapeTagShift) == tagObjectEnd {
			break
		}
		p++
		off := int(cell & tapePayloadMask)
		lengthBytes := unsafe.Slice((*byte)(unsafe.Add(sp, uintptr(off))), 4)
		l := int(binary.LittleEndian.Uint32(lengthBytes))
		if l == klen {
			body := unsafe.Slice((*byte)(unsafe.Add(sp, uintptr(off+4))), l)
			if equalFoldASCII(body, key) {
				return Element{doc: doc, pos: p}, nil
			}
		}
		vcell := *(*uint64)(unsafe.Add(tp, uintptr(p)*8))
		if t := uint8(vcell >> tapeTagShift); t == tagArrayStart || t == tagObjectStart {
			p = int(vcell & 0xffffffff)
		} else {
			p++
		}
	}
	return Element{}, staticError(sjerr.CodeNoSuchField)
}

func equalFoldASCII(a []byte, b string) bool {
	if len(a) != len(b) {
		return false
	}
	for i, c := range a {
		d := b[i]
		if c >= 'A' && c <= 'Z' {
			c += 'a' - 'A'
		}
		if d >= 'A' && d <= 'Z' {
			d += 'a' - 'A'
		}
		if c != d {
			return false
		}
	}
	return true
}

// Keys returns the object keys in document order. Each key string borrows the
// parser arena and remains valid until the parser is reused.
func (o Object) Keys() []string {
	keys := make([]string, 0, o.Len())
	doc := o.e.doc
	tp := unsafe.Pointer(doc.tapePtr)
	sp := unsafe.Pointer(doc.strsPtr)
	p := o.e.pos + 1
	for {
		cell := *(*uint64)(unsafe.Add(tp, uintptr(p)*8))
		if uint8(cell>>tapeTagShift) == tagObjectEnd {
			break
		}
		p++
		off := int(cell & tapePayloadMask)
		lengthBytes := unsafe.Slice((*byte)(unsafe.Add(sp, uintptr(off))), 4)
		l := int(binary.LittleEndian.Uint32(lengthBytes))
		body := unsafe.Slice((*byte)(unsafe.Add(sp, uintptr(off+4))), l)
		keys = append(keys, bytesToStringView(body))
		vcell := *(*uint64)(unsafe.Add(tp, uintptr(p)*8))
		if t := uint8(vcell >> tapeTagShift); t == tagArrayStart || t == tagObjectStart {
			p = int(vcell & 0xffffffff)
		} else {
			p++
		}
	}
	return keys
}

// Range calls fn for each member in document order. Returning false stops
// iteration. Each key string borrows the parser arena and remains valid until
// the parser is reused.
func (o Object) Range(fn func(key string, value Element) bool) {
	doc := o.e.doc
	tp := unsafe.Pointer(doc.tapePtr)
	sp := unsafe.Pointer(doc.strsPtr)
	p := o.e.pos + 1
	for {
		cell := *(*uint64)(unsafe.Add(tp, uintptr(p)*8))
		if uint8(cell>>tapeTagShift) == tagObjectEnd {
			break
		}
		p++
		off := int(cell & tapePayloadMask)
		lengthBytes := unsafe.Slice((*byte)(unsafe.Add(sp, uintptr(off))), 4)
		l := int(binary.LittleEndian.Uint32(lengthBytes))
		body := unsafe.Slice((*byte)(unsafe.Add(sp, uintptr(off+4))), l)
		if !fn(bytesToStringView(body), Element{doc: doc, pos: p}) {
			return
		}
		vcell := *(*uint64)(unsafe.Add(tp, uintptr(p)*8))
		if t := uint8(vcell >> tapeTagShift); t == tagArrayStart || t == tagObjectStart {
			p = int(vcell & 0xffffffff)
		} else {
			p++
		}
	}
}
