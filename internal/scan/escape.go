package scan

// ComputeEscapeMasks classifies backslash escape runs in one 64-byte block.
// Bit i of backslashes marks byte i. incomingEscape must be 0 or 1, and it
// reports whether the previous block escapes byte 0.
//
// escaped marks bytes that an escape consumes, including escaped backslashes.
// escape marks backslashes that consume the byte that follows. The outputs
// satisfy three rules: escaped == (escape<<1)|incomingEscape, escape is a
// subset of backslashes, and escaped and escape are disjoint. outgoingEscape
// is escape>>63. It describes byte 64 even when the block has fewer than 64
// bytes. Callers must mask input and output bits to the block length and
// must not carry outgoingEscape past a short final block.
//
// ComputeEscapeMasks does not track string membership and does not validate
// escape codes. It treats backslashes outside strings as escapes too.
func ComputeEscapeMasks(
	backslashes, incomingEscape uint64,
) (escaped, escape, outgoingEscape uint64) {
	if backslashes == 0 {
		return incomingEscape, 0, 0
	}

	// Remove an escaped backslash at the start so the escape marks alternate
	// through each run. Unsigned subtraction wraps modulo 2^64, including
	// runs that reach bit 63.
	const oddBits uint64 = 0xaaaaaaaaaaaaaaaa
	potentialEscape := backslashes &^ incomingEscape
	maybeEscaped := potentialEscape << 1
	escapeAndTerminalCode := ((maybeEscaped | oddBits) - potentialEscape) ^ oddBits

	escaped = escapeAndTerminalCode ^ (backslashes | incomingEscape)
	escape = escapeAndTerminalCode & backslashes
	return escaped, escape, escape >> 63
}
