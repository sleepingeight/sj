package stage1

// ComputeEscapeMasks classifies backslash escape runs in one 64-byte block.
// Bit i of backslashes marks byte i, and incomingEscape must be 0 or 1 and
// reports whether byte 0 is escaped by the preceding block.
//
// escaped marks bytes consumed by an escape, including escaped backslashes.
// escape marks backslashes that consume the following byte. The outputs
// satisfy escaped == (escape<<1)|incomingEscape, escape is a subset of
// backslashes, escaped and escape are disjoint, and outgoingEscape is
// escape>>63. outgoingEscape describes byte 64 even when the block is shorter
// than 64 bytes, so callers must mask input and output bits to the block
// length and must not carry outgoingEscape past a short final block.
//
// ComputeEscapeMasks tracks no string membership and validates no escape
// codes. Backslashes outside strings are treated as escapes too.
func ComputeEscapeMasks(
	backslashes, incomingEscape uint64,
) (escaped, escape, outgoingEscape uint64) {
	if backslashes == 0 {
		return incomingEscape, 0, 0
	}

	// Remove an escaped leading backslash before finding alternating escape
	// positions within each run. Unsigned subtraction wraps modulo 2^64,
	// including runs that reach bit 63.
	const oddBits uint64 = 0xaaaaaaaaaaaaaaaa
	potentialEscape := backslashes &^ incomingEscape
	maybeEscaped := potentialEscape << 1
	escapeAndTerminalCode := ((maybeEscaped | oddBits) - potentialEscape) ^ oddBits

	escaped = escapeAndTerminalCode ^ (backslashes | incomingEscape)
	escape = escapeAndTerminalCode & backslashes
	return escaped, escape, escape >> 63
}
