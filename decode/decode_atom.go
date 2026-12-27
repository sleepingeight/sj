package decode

import "unsafe"

// Atom word constants hold the little-endian first four bytes of each JSON
// atom.
const (
	atomTrueWord  = 0x65757274 // "true"
	atomFalseWord = 0x736c6166 // "fals"
	atomNullWord  = 0x6c6c756e // "null"
)

// atomKindAt returns the cached scalar kind and byte length of the JSON atom
// at b[off]. The atom is true, false, or null, and it ends at or before
// limit. limit must not exceed len(b). The function returns scalarNone and
// zero when the bytes do not spell a complete atom.
func atomKindAt(b []byte, off, limit int) (uint8, int) {
	if off < 0 || limit > len(b) || off >= limit {
		return scalarNone, 0
	}
	p := unsafe.Pointer(unsafe.SliceData(b))
	switch b[off] {
	case 't':
		if off+4 <= limit && *(*uint32)(unsafe.Add(p, uintptr(off))) == atomTrueWord {
			return scalarTrue, 4
		}
	case 'f':
		if off+5 <= limit && *(*uint32)(unsafe.Add(p, uintptr(off))) == atomFalseWord &&
			b[off+4] == 'e' {
			return scalarFalse, 5
		}
	case 'n':
		if off+4 <= limit && *(*uint32)(unsafe.Add(p, uintptr(off))) == atomNullWord {
			return scalarNull, 4
		}
	}
	return scalarNone, 0
}
