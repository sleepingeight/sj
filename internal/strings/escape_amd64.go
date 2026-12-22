//go:build amd64

package strings

// C++: src/generic/stage1/json_escape_scanner.h and the x86 string parsing
// definitions (x86 escape kernels and tables).

import (
	"encoding/binary"

	"github.com/sleepingeight/sj/internal/simd"
	"github.com/sleepingeight/sj/internal/stage1"
)

//go:noescape
func escapePlainWestmereASM(src *byte, dst *byte, n uintptr) uintptr

//go:noescape
func escapePlainHaswellASM(src *byte, dst *byte, n uintptr) uintptr

//go:noescape
func escapePlainIcelakeASM(src *byte, dst *byte, n uintptr) uintptr

// simpleEscapeTable maps an escape letter to its decoded byte; 0 marks
// anything that is not a simple one-byte escape. Shared with the x86 body
// decoder.
var simpleEscapeTable = [256]byte{
	'"': '"', '\\': '\\', '/': '/', 'b': 8, 'f': 12, 'n': 10, 'r': 13, 't': 9,
}

// escapePlainRun copies plain bytes from src to dst and returns how many were
// copied before the first byte needing escape. Each x86 kernel handles short
// tails itself, so only a below-tier host needs the portable path.
func escapePlainRun(src []byte, dst []byte) int {
	return escapePlainRunAtTier(src, dst, simd.CurrentX86Tier())
}

// escapePlainRunAtTier is escapePlainRun with an explicit kernel tier.
func escapePlainRunAtTier(src []byte, dst []byte, tier simd.X86Tier) int {
	if len(src) == 0 {
		return 0
	}
	switch tier {
	case simd.X86TierIcelake:
		return int(escapePlainIcelakeASM(&src[0], &dst[0], uintptr(len(src))))
	case simd.X86TierHaswell:
		return int(escapePlainHaswellASM(&src[0], &dst[0], uintptr(len(src))))
	case simd.X86TierWestmere:
		return int(escapePlainWestmereASM(&src[0], &dst[0], uintptr(len(src))))
	default:
		return escapePlainRunPortable(src, dst)
	}
}

// decodeSimpleEscapesFast decodes the quoted token b[ts:te] into dst when it
// contains only simple one-byte escapes. ok=false means the caller must use
// the general unescaper.
func decodeSimpleEscapesFast(b []byte, ts, te int, dst []byte) (int, bool) {
	if len(dst) == 0 || ts < 0 || te > len(b) || ts+2 > te {
		return 0, false
	}
	src := b[ts+1 : te-1]
	if len(src) != len(dst) {
		return 0, false
	}
	n, i := 0, 0
	for i < len(src) {
		if i+8 <= len(src) {
			w := binary.LittleEndian.Uint64(src[i:])
			if stage1.EqMaskBytes(w, '\\') == 0 {
				binary.LittleEndian.PutUint64(dst[n:], w)
				i += 8
				n += 8
				continue
			}
		}
		c := src[i]
		if c == '\\' {
			i++
			if i >= len(src) {
				return 0, false
			}
			d := simpleEscapeTable[src[i]]
			if d == 0 {
				return 0, false
			}
			dst[n] = d
			n++
			i++
			continue
		}
		dst[n] = c
		n++
		i++
	}
	return n, true
}
