//go:build !(mips || mips64 || ppc64 || s390x)

package number

import "unsafe"

// LoadLittle16 reads a little-endian uint16 from p.
func LoadLittle16(p unsafe.Pointer) uint16 {
	return *(*uint16)(p)
}

// LoadLittle32 reads a little-endian uint32 from p.
func LoadLittle32(p unsafe.Pointer) uint32 {
	return *(*uint32)(p)
}

// LoadLittle64 reads a little-endian uint64 from p.
func LoadLittle64(p unsafe.Pointer) uint64 {
	return *(*uint64)(p)
}

// PutLittle16 writes v as a little-endian uint16 at p.
func PutLittle16(p unsafe.Pointer, v uint16) {
	*(*uint16)(p) = v
}

// PutLittle32 writes v as a little-endian uint32 at p.
func PutLittle32(p unsafe.Pointer, v uint32) {
	*(*uint32)(p) = v
}

// PutLittle64 writes v as a little-endian uint64 at p.
func PutLittle64(p unsafe.Pointer, v uint64) {
	*(*uint64)(p) = v
}
