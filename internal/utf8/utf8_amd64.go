//go:build amd64

package utf8

// C++: src/generic/stage1/utf8_validator.h and
// src/generic/stage1/utf8_lookup4_algorithm.h with
// include/simdjson/{westmere,haswell,icelake}/simd.h backends.

import (
	stdutf8 "unicode/utf8"

	"github.com/sleepingeight/sj/internal/simd"
)

//go:noescape
func validateUTF8Westmere(src *byte, blocks uintptr, tail *byte) uintptr

//go:noescape
func validateUTF8Haswell(src *byte, blocks uintptr, tail *byte) uintptr

//go:noescape
func validateUTF8Icelake(src *byte, blocks uintptr, tail *byte) uintptr

// validUTF8Impl validates b[:n]. Inputs of at least 64 bytes go through the
// runtime-selected x86 lookup4 validator; smaller inputs keep the standard
// library path. The tail past the last complete block is copied into a zeroed
// buffer so the validator never reads past n.
func validUTF8Impl(b []byte, n int) bool {
	if n < 64 {
		return stdutf8.Valid(b[:n])
	}
	tier := simd.CurrentX86Tier()
	if tier == simd.X86TierFallback {
		return stdutf8.Valid(b[:n])
	}
	main := n &^ 63
	var tailBuf [64]byte
	var tailPtr *byte
	if n > main {
		copy(tailBuf[:], b[main:n])
		tailPtr = &tailBuf[0]
	}
	switch tier {
	case simd.X86TierIcelake:
		return validateUTF8Icelake(&b[0], uintptr(main/64), tailPtr) != 0
	case simd.X86TierHaswell:
		return validateUTF8Haswell(&b[0], uintptr(main/64), tailPtr) != 0
	default:
		return validateUTF8Westmere(&b[0], uintptr(main/64), tailPtr) != 0
	}
}
