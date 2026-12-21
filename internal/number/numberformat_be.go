//go:build mips || mips64 || ppc64 || s390x

package number

import "unsafe"

// LoadLittle16 reads a little-endian uint16 from p.
func LoadLittle16(p unsafe.Pointer) uint16 {
	b := (*[2]byte)(p)
	return uint16(b[0]) | uint16(b[1])<<8
}

// LoadLittle32 reads a little-endian uint32 from p.
func LoadLittle32(p unsafe.Pointer) uint32 {
	b := (*[4]byte)(p)
	return uint32(b[0]) | uint32(b[1])<<8 | uint32(b[2])<<16 | uint32(b[3])<<24
}

// LoadLittle64 reads a little-endian uint64 from p.
func LoadLittle64(p unsafe.Pointer) uint64 {
	b := (*[8]byte)(p)
	return uint64(b[0]) | uint64(b[1])<<8 | uint64(b[2])<<16 | uint64(b[3])<<24 |
		uint64(b[4])<<32 | uint64(b[5])<<40 | uint64(b[6])<<48 | uint64(b[7])<<56
}

// PutLittle16 writes v as a little-endian uint16 at p.
func PutLittle16(p unsafe.Pointer, v uint16) {
	b := (*[2]byte)(p)
	b[0] = byte(v)
	b[1] = byte(v >> 8)
}

// PutLittle32 writes v as a little-endian uint32 at p.
func PutLittle32(p unsafe.Pointer, v uint32) {
	b := (*[4]byte)(p)
	b[0] = byte(v)
	b[1] = byte(v >> 8)
	b[2] = byte(v >> 16)
	b[3] = byte(v >> 24)
}

// PutLittle64 writes v as a little-endian uint64 at p.
func PutLittle64(p unsafe.Pointer, v uint64) {
	b := (*[8]byte)(p)
	for i := 0; i < 8; i++ {
		b[i] = byte(v >> (8 * i))
	}
}
