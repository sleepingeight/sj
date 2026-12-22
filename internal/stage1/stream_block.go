//go:build arm64

package stage1

import "math/bits"

// scanStreamBlockGo scans one complete 64-byte block with the portable path.
// It returns the emitted indexes relative to base, structural and brace masks,
// and the next scanner state. ok is false when a disallowed control byte is
// found.
func scanStreamBlockGo(
	block []byte,
	base uint32,
	inString, escaped, prevScalar bool,
	blockOut *[StreamChunkBlockSize]uint32,
) (written int, structuralMask, braceMask uint64,
	nextInString, nextEscaped, nextPrevScalar bool, ok bool) {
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

	if m.Backslashes&outside == 0 {
		badControls := m.Controls & (insideBefore | ^m.Whitespace)
		if badControls != 0 {
			return 0, 0, 0, inString, escaped, prevScalar, false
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
			blockOut[written] = base + uint32(bit)
			written++
		}
		if bits.OnesCount64(unescapedQuotes)&1 != 0 {
			inString = !inString
		}
		prevScalar = scalar&(uint64(1)<<63) != 0
		escaped = outgoingEscape != 0
		return written, structuralMask, braceMask,
			inString, escaped, prevScalar, true
	}

	for i, c := range block {
		if inString {
			if c < 0x20 {
				return 0, 0, 0, inString, escaped, prevScalar, false
			}
			if escaped {
				escaped = false
				continue
			}
			switch c {
			case '\\':
				escaped = true
			case '"':
				blockOut[written] = base + uint32(i)
				written++
				structuralMask |= uint64(1) << uint(i)
				inString = false
			}
			prevScalar = false
			continue
		}
		switch {
		case c == '"':
			blockOut[written] = base + uint32(i)
			written++
			structuralMask |= uint64(1) << uint(i)
			inString = true
			prevScalar = false
		case c == ' ' || c == '\t' || c == '\n' || c == '\r':
			prevScalar = false
		case c == '[' || c == ']' || c == '{' || c == '}' || c == ',' || c == ':':
			blockOut[written] = base + uint32(i)
			written++
			structuralMask |= uint64(1) << uint(i)
			if c == '{' || c == '}' || c == '[' || c == ']' {
				braceMask |= uint64(1) << uint(i)
			}
			prevScalar = false
		case c < 0x20:
			return 0, 0, 0, inString, escaped, prevScalar, false
		default:
			if !prevScalar {
				blockOut[written] = base + uint32(i)
				written++
				structuralMask |= uint64(1) << uint(i)
			}
			prevScalar = true
		}
	}
	return written, structuralMask, braceMask,
		inString, escaped, prevScalar, true
}

// appendStreamBlockGo processes one complete block with the portable path and
// appends its structural indexes to idx. It updates the block's brace masks
// and encoder state. ok is false when the block contains a disallowed control
// byte; nothing is appended in that case.
func appendStreamBlockGo(
	idx []uint32,
	written int,
	b []byte,
	blockBase int,
	braces []uint64,
	blockIndex int,
	state int,
) ([]uint32, int, int, bool) {
	var blockOut [StreamChunkBlockSize]uint32
	writtenBlock, structuralMask, braceMask, nextIn, nextEsc, nextPrev, ok :=
		scanStreamBlockGo(
			b[blockBase:blockBase+StreamChunkBlockSize],
			uint32(blockBase),
			state&1 != 0,
			state&8 != 0,
			state&2 != 0,
			&blockOut,
		)
	if !ok {
		return idx, written, state, false
	}
	if writtenBlock > 0 {
		if cap(idx)-written < writtenBlock {
			idx = append(idx[:written], blockOut[:writtenBlock]...)
			written = len(idx)
		} else {
			idx = idx[:written+writtenBlock]
			copy(idx[written:], blockOut[:writtenBlock])
			written += writtenBlock
		}
	} else {
		idx = idx[:written]
	}
	braces[2*blockIndex] = structuralMask
	braces[2*blockIndex+1] = braceMask
	nextState := encodeScanState(nextIn, nextPrev, nextEsc)
	return idx, written, nextState, true
}
