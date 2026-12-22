//go:build amd64

package stage1

import (
	"encoding/binary"
	"unicode/utf8"
	"unsafe"

	"github.com/sleepingeight/sj/internal/simd"
	sjutf8 "github.com/sleepingeight/sj/internal/utf8"
)

func scanCleanBlocksBracesX86(
	b []byte,
	dst []uint32,
	blocks, state, base int,
	vstate *[6]uint64,
	braces []uint64,
	tier simd.X86Tier,
) (int, int, int) {
	if blocks <= 0 || len(dst) < blocks*64 || len(b) < base+blocks*64 ||
		len(braces) < 2*blocks {
		return 0, 0, state
	}
	var vs *uint64
	if vstate != nil {
		vs = &vstate[0]
	}
	consumed, written, nextState := scanCleanBlocks64X86(
		&b[base],
		&dst[0],
		uintptr(blocks),
		uintptr(state),
		uintptr(base),
		vs,
		&braces[0],
		uintptr(tier),
	)
	return int(consumed), int(written), int(nextState)
}

func growStreamIndexes(idx []uint32, written int) []uint32 {
	newCap := max(cap(idx)*2, 1024)
	next := make([]uint32, written, newCap)
	copy(next, idx[:written])
	return next
}

// seedStreamPrefixUTF8 validates the bytes scanned outside the aligned blocks
// and initializes the lookup4 state for the first block. A truncated rune at
// the end is allowed because the first block continues it.
func seedStreamPrefixUTF8(prefix []byte, vstate *[6]uint64) bool {
	if len(prefix) == 0 {
		return true
	}
	var prev [16]byte
	keep := min(len(prefix), len(prev))
	copy(prev[len(prev)-keep:], prefix[len(prefix)-keep:])
	vstate[0] = binary.LittleEndian.Uint64(prev[:8])
	vstate[1] = binary.LittleEndian.Uint64(prev[8:])
	if utf8.Valid(prefix) {
		return true
	}
	for cut := 1; cut <= 3 && cut <= len(prefix); cut++ {
		tail := prefix[len(prefix)-cut:]
		if utf8.Valid(prefix[:len(prefix)-cut]) && !utf8.FullRune(tail) {
			vstate[4] = 1
			return true
		}
	}
	return false
}

// scanStreamChunk scans complete aligned 64-byte blocks of b with the
// runtime-selected x86 stage-1 leaf. When at least one block fits after the
// alignment prefix, up to 63 leading bytes are scanned in Go so SIMD loads
// start on a 64-byte boundary.
func scanStreamChunk(
	b []byte,
	indexes []uint32,
	braces []uint64,
	out *StreamChunkScan,
) {
	tier := simd.CurrentX86Tier()
	if tier == simd.X86TierFallback {
		scanStreamChunkPortable(b, indexes, braces, out)
		return
	}
	*out = StreamChunkScan{Indexes: indexes[:0], OK: false}
	n := len(b)
	if n == 0 {
		scanStreamChunkPortable(b, indexes, braces, out)
		return
	}
	prefix := min(int((64-(uintptr(unsafe.Pointer(&b[0]))&63))&63), n)
	if n >= 64 && n-prefix < 64 {
		prefix = 0
	}
	out.PrefixLen = prefix
	blocks := (n - prefix) / 64
	if blocks == 0 || len(braces) < 2*blocks {
		return
	}
	inString, escaped, prevScalar := false, false, false
	idx := indexes[:0]
	written := 0
	for i := range prefix {
		c := b[i]
		if inString {
			if c < 0x20 {
				out.Indexes = idx[:0]
				out.PrefixBraceCount = 0
				return
			}
			if escaped {
				escaped = false
				continue
			}
			switch c {
			case '\\':
				escaped = true
			case '"':
				if written >= cap(idx) {
					idx = growStreamIndexes(idx, written)
				}
				idx = idx[:written+1]
				idx[written] = uint32(i)
				written++
				inString = false
			}
			prevScalar = false
			continue
		}
		switch c {
		case '"':
			if written >= cap(idx) {
				idx = growStreamIndexes(idx, written)
			}
			idx = idx[:written+1]
			idx[written] = uint32(i)
			written++
			inString = true
			prevScalar = false
		case ' ', '\t', '\n', '\r':
			prevScalar = false
		case '[', ']', '{', '}', ',', ':':
			if written >= cap(idx) {
				idx = growStreamIndexes(idx, written)
			}
			idx = idx[:written+1]
			idx[written] = uint32(i)
			written++
			if c == '{' || c == '[' || c == '}' || c == ']' {
				out.PrefixBraces[out.PrefixBraceCount] = StreamChunkBrace{
					Pos:   uint32(i),
					Entry: uint32(written - 1),
				}
				out.PrefixBraceCount++
			}
			prevScalar = false
		default:
			if !prevScalar {
				if written >= cap(idx) {
					idx = growStreamIndexes(idx, written)
				}
				idx = idx[:written+1]
				idx[written] = uint32(i)
				written++
			}
			prevScalar = true
		}
	}
	out.PrefixEntries = written
	idx = idx[:written]
	var vstate [6]uint64
	prefixOK := seedStreamPrefixUTF8(b[:prefix], &vstate)
	fused := true
	processed := 0
	state := encodeScanState(inString, prevScalar, escaped)
	base := prefix
	fail := func() {
		out.UTF8Err = false
		if processed == 0 {
			out.Indexes = idx[:0]
			out.Blocks = 0
			out.PrefixEntries = 0
			out.PrefixBraceCount = 0
			return
		}
		out.Indexes = idx
		out.Blocks = processed
	}
	for processed < blocks {
		slots := cap(idx) - written
		limit := slots / 64
		if limit == 0 {
			fused = false
			var ok bool
			idx, written, state, ok = appendStreamBlockGo(
				idx,
				written,
				b,
				base+processed*64,
				braces,
				processed,
				state,
			)
			if !ok {
				fail()
				return
			}
			processed++
			continue
		}
		remain := min(blocks-processed, limit)
		dst := idx[:written+remain*64][written:]
		consumed, w, nextState := scanCleanBlocksBracesX86(
			b,
			dst,
			remain,
			state,
			base+processed*64,
			&vstate,
			braces[processed*2:],
			tier,
		)
		written += w
		idx = idx[:written]
		processed += consumed
		state = nextState
		if consumed == remain {
			continue
		}
		// The leaf stops before a block with an outside backslash or an
		// invalid control byte. Process that block with the portable path so
		// valid backslashes continue and bad controls report failure at the
		// exact block.
		fused = false
		var ok bool
		idx, written, state, ok = appendStreamBlockGo(
			idx,
			written,
			b,
			base+processed*64,
			braces,
			processed,
			state,
		)
		if !ok {
			fail()
			return
		}
		processed++
	}
	out.Indexes = idx
	out.Blocks = blocks
	out.OK = true
	switch {
	case !prefixOK:
		out.UTF8Err = true
	case fused:
		out.UTF8Err = vstate[2]|vstate[3] != 0
	default:
		out.UTF8Err = !sjutf8.ValidPrefix(b, prefix+blocks*64)
	}
}
