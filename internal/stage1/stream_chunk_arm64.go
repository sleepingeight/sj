//go:build arm64

package stage1

import (
	"unsafe"

	sjutf8 "github.com/sleepingeight/sj/internal/utf8"
)

func scanCleanBlocksBracesARM(
	b []byte,
	dst []uint32,
	blocks, state, base int,
	braces []uint64,
) (int, int, int) {
	if blocks <= 0 || len(dst) < blocks*64 || len(b) < base+blocks*64 ||
		len(braces) < 2*blocks {
		return 0, 0, state
	}
	consumed, written, nextState := scanCleanBlocks64ARM(
		&b[base],
		&dst[0],
		uintptr(blocks),
		uintptr(state),
		uintptr(base),
		nil,
		&braces[0],
	)
	return int(consumed), int(written), int(nextState)
}

func growStreamIndexes(idx []uint32, written int) []uint32 {
	newCap := max(cap(idx)*2, 1024)
	next := make([]uint32, written, newCap)
	copy(next, idx[:written])
	return next
}

// scanStreamChunk scans complete aligned 64-byte blocks of b with the fused
// ARM64 leaf. When at least one block fits after the alignment prefix, up to
// 63 leading bytes are scanned in Go so NEON loads start on a 64-byte
// boundary; otherwise the first block starts at b[0].
func scanStreamChunk(
	b []byte,
	indexes []uint32,
	braces []uint64,
	out *StreamChunkScan,
) {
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
		switch {
		case c == '"':
			if written >= cap(idx) {
				idx = growStreamIndexes(idx, written)
			}
			idx = idx[:written+1]
			idx[written] = uint32(i)
			written++
			inString = true
			prevScalar = false
		case c == ' ' || c == '\t' || c == '\n' || c == '\r':
			prevScalar = false
		case c == '[' || c == ']' || c == '{' || c == '}' || c == ',' || c == ':':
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
		case c < 0x20:
			out.Indexes = idx[:0]
			out.PrefixBraceCount = 0
			return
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
		consumed, w, nextState := scanCleanBlocksBracesARM(
			b,
			dst,
			remain,
			state,
			base+processed*64,
			braces[processed*2:],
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
	scanned := prefix + blocks*64
	out.UTF8Err = !sjutf8.ValidPrefix(b, scanned)
	out.OK = true
}
