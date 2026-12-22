package strings

import (
	"encoding/binary"
	"math/bits"

	"github.com/sleepingeight/sj/internal/stage1"
)

// EscapePlainRun copies leading bytes from src to dst until the first byte
// that needs JSON escaping: '"', '\\', or a control byte below 0x20. It
// returns the number of bytes copied. dst must have len(dst) >= len(src).
func EscapePlainRun(src []byte, dst []byte) int {
	return escapePlainRun(src, dst)
}

// escapePlainRunPortable is the portable SWAR escape scanner shared by the
// fallback and architecture seams.
func escapePlainRunPortable(src []byte, dst []byte) int {
	n := 0
	for n+8 <= len(src) {
		w := binary.LittleEndian.Uint64(src[n:])
		special := stage1.HasEscapeWord(w)
		if special == 0 {
			copy(dst[n:n+8], src[n:n+8])
			n += 8
			continue
		}
		idx := bits.TrailingZeros64(special) >> 3
		copy(dst[n:n+idx], src[n:n+idx])
		return n + idx
	}
	for n < len(src) {
		if c := src[n]; c == '"' || c == '\\' || c < 0x20 {
			return n
		}
		dst[n] = src[n]
		n++
	}
	return n
}
