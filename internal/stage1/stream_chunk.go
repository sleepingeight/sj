package stage1

import (
	"math/bits"
	"slices"

	sjutf8 "github.com/sleepingeight/sj/internal/utf8"
)

// StreamChunkBlockSize is the number of input bytes summarized by one pair of
// stream chunk masks.
const StreamChunkBlockSize = 64

// StreamChunkBrace records a structural brace token in the bytes before the
// first complete block of a stream chunk. Pos is the byte offset relative to
// the chunk start. Entry is the token's index in StreamChunkScan.Indexes.
type StreamChunkBrace struct {
	Pos   uint32
	Entry uint32
}

// StreamChunkScan holds structural indexes and per-block masks for a stream
// chunk. Indexes is the caller-owned structural-index destination returned
// through the struct so scan buffers can be reused across chunks. Per-block
// masks are written through ScanStreamChunk's caller-owned braces slice.
type StreamChunkScan struct {
	// Indexes contains structural byte offsets relative to the chunk start
	// for the scanned prefix and complete blocks.
	Indexes []uint32
	// Blocks is the number of complete blocks scanned.
	Blocks int
	// PrefixLen is the number of leading bytes before the first complete
	// aligned block. Portable scanners report zero; architecture scanners may
	// align blocks to a cache-line boundary.
	PrefixLen int
	// PrefixEntries is the number of structural indexes emitted before the
	// first complete block.
	PrefixEntries int
	// PrefixBraceCount is the number of valid entries in PrefixBraces.
	PrefixBraceCount int
	// PrefixBraces holds brace tokens before the first complete block.
	// Entries [0:PrefixBraceCount] are valid.
	PrefixBraces [StreamChunkBlockSize]StreamChunkBrace
	// UTF8Err reports whether the scanned bytes are invalid UTF-8.
	UTF8Err bool
	// OK reports whether all complete blocks were scanned successfully.
	OK bool
}

// ScanStreamChunk scans complete 64-byte blocks of b. It writes structural
// indexes relative to b into indexes and per-block masks into braces. Each
// block contributes two uint64 masks: the first marks emitted structural
// indexes and the second marks structural braces and brackets outside strings.
// Bits 0..63 describe bytes 0..63 of that block. braces must have length at
// least twice the number of complete blocks in b.
//
// The portable scanner starts its first block at b[0], so PrefixLen is zero.
// An architecture scanner may align the first complete block to a cache-line
// boundary, leaving up to 63 leading bytes in PrefixLen; its structural
// indexes are reported through PrefixEntries and PrefixBraces. Either scanner
// ignores a trailing partial block and leaves it for the next chunk. When the
// result is OK, Indexes contains indexes for the PrefixLen leading bytes and
// the Blocks complete aligned blocks, and UTF8Err reports whether those bytes
// are invalid UTF-8. A control byte below 0x20 that is not JSON whitespace
// outside a string causes OK to be false. OK is also false when b has no
// complete block or braces is too short.
//
// On failure, Indexes and Blocks describe only the complete blocks scanned
// before the failure (preceded by any PrefixLen prefix entries), earlier brace
// mask pairs remain valid, and UTF8Err is false. On a failure before any
// complete block, Blocks is zero, Indexes is empty, and the prefix metadata is
// zero.
//
// ScanStreamChunk reuses the capacity of indexes and does not read or modify
// bytes beyond the complete blocks it scans. It allocates only when indexes
// needs to grow.
func ScanStreamChunk(b []byte, indexes []uint32, braces []uint64, out *StreamChunkScan) {
	scanStreamChunk(b, indexes, braces, out)
}

// scanStreamChunkPortable is the portable stream chunk scanner shared by the
// fallback and architecture seams.
func scanStreamChunkPortable(b []byte, indexes []uint32, braces []uint64, out *StreamChunkScan) {
	out.Indexes = indexes[:0]
	out.Blocks = 0
	out.PrefixLen = 0
	out.PrefixEntries = 0
	out.PrefixBraceCount = 0
	out.UTF8Err = false
	out.OK = false

	blocks := len(b) / StreamChunkBlockSize
	if blocks == 0 || len(braces) < 2*blocks {
		return
	}

	idx := indexes[:0]
	var blockOut [StreamChunkBlockSize]uint32
	inString, escaped, prevScalar := false, false, false
	for bi := range blocks {
		base := bi * StreamChunkBlockSize
		block := b[base : base+StreamChunkBlockSize]
		m := ComputeBlockMasks(block)

		incomingEscape := uint64(0)
		if escaped {
			incomingEscape = 1
		}
		escapedMask, _, outgoingEscape := ComputeEscapeMasks(m.Backslashes, incomingEscape)
		unescapedQuotes := m.Quotes &^ escapedMask

		insideThrough := unescapedQuotes
		insideThrough ^= insideThrough << 1
		insideThrough ^= insideThrough << 2
		insideThrough ^= insideThrough << 4
		insideThrough ^= insideThrough << 8
		insideThrough ^= insideThrough << 16
		insideThrough ^= insideThrough << 32
		insideBefore := insideThrough ^ unescapedQuotes
		if inString {
			insideBefore = ^insideBefore
		}
		outside := ^insideBefore

		written := 0
		var structuralMask, braceMask uint64

		if m.Backslashes&outside == 0 {
			badControls := m.Controls & (insideBefore | ^m.Whitespace)
			if badControls != 0 {
				out.Indexes = idx
				out.Blocks = bi
				return
			}

			scalar := outside &^ (unescapedQuotes | m.Whitespace | m.Operators)
			starts := scalar &^ (scalar << 1)
			if prevScalar {
				starts &^= 1
			}
			structuralMask = unescapedQuotes | (m.Operators & outside) | starts
			for op := m.Operators & outside; op != 0; op &= op - 1 {
				bit := bits.TrailingZeros64(op)
				if block[bit] > 64 {
					braceMask |= uint64(1) << uint(bit)
				}
			}
			for rest := structuralMask; rest != 0; rest &= rest - 1 {
				bit := bits.TrailingZeros64(rest)
				blockOut[written] = uint32(base + bit)
				written++
			}
			if bits.OnesCount64(unescapedQuotes)&1 != 0 {
				inString = !inString
			}
			prevScalar = scalar&(uint64(1)<<63) != 0
			escaped = outgoingEscape != 0
		} else {
			failed := false
			for i, c := range block {
				if inString {
					if c < 0x20 {
						failed = true
						break
					}
					if escaped {
						escaped = false
						continue
					}
					switch c {
					case '\\':
						escaped = true
					case '"':
						blockOut[written] = uint32(base + i)
						written++
						structuralMask |= uint64(1) << uint(i)
						inString = false
					}
					prevScalar = false
					continue
				}
				switch {
				case c == '"':
					blockOut[written] = uint32(base + i)
					written++
					structuralMask |= uint64(1) << uint(i)
					inString = true
					prevScalar = false
				case c == ' ' || c == '\t' || c == '\n' || c == '\r':
					prevScalar = false
				case c == '[' || c == ']' || c == '{' || c == '}' || c == ',' || c == ':':
					blockOut[written] = uint32(base + i)
					written++
					structuralMask |= uint64(1) << uint(i)
					if c == '{' || c == '}' || c == '[' || c == ']' {
						braceMask |= uint64(1) << uint(i)
					}
					prevScalar = false
				case c < 0x20:
					failed = true
				default:
					if !prevScalar {
						blockOut[written] = uint32(base + i)
						written++
						structuralMask |= uint64(1) << uint(i)
					}
					prevScalar = true
				}
				if failed {
					break
				}
			}
			if failed {
				out.Indexes = idx
				out.Blocks = bi
				return
			}
		}

		if written > 0 {
			if cap(idx)-len(idx) < written {
				idx = slices.Grow(idx, written)
			}
			start := len(idx)
			idx = idx[:start+written]
			copy(idx[start:], blockOut[:written])
		}
		braces[2*bi] = structuralMask
		braces[2*bi+1] = braceMask
	}

	scanned := blocks * StreamChunkBlockSize
	out.Indexes = idx
	out.Blocks = blocks
	out.UTF8Err = !sjutf8.ValidPrefix(b, scanned)
	out.OK = true
}
