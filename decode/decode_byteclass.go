package decode

import "github.com/sleepingeight/sj/internal/number"

// Byte-class flags for the JSON syntax predicates.
const (
	// bcSpace marks JSON whitespace: space, tab, newline, and carriage
	// return.
	bcSpace byte = 1 << iota
	// bcStructural marks the four bracket and brace bytes, the comma, and the
	// colon.
	bcStructural
	// bcQuote marks the double quote byte.
	bcQuote
	// bcNumberTerm marks the bytes that can follow a number token.
	bcNumberTerm
)

// byteClass records the class flags of each byte value. The member sets
// match the syntax predicates exactly. JSON whitespace is bcSpace, structural
// bytes are bcStructural, and NumberTerminators is bcSpace|bcStructural|bcQuote.
var byteClass = func() (t [256]byte) {
	for _, c := range []byte{' ', '\t', '\n', '\r'} {
		t[c] |= bcSpace
	}
	for _, c := range []byte{'[', ']', '{', '}', ',', ':'} {
		t[c] |= bcStructural
	}
	t['"'] |= bcQuote
	for i := range t {
		if number.NumberTerminators[i] {
			t[i] |= bcNumberTerm
		}
	}
	return t
}()

// isJSONSpace reports whether c is JSON whitespace.
func isJSONSpace(c byte) bool { return byteClass[c]&bcSpace != 0 }

// isJSONSpaceOrDelimiter reports whether c is JSON whitespace or one of the
// structural bytes, quotes included.
func isJSONSpaceOrDelimiter(c byte) bool { return byteClass[c]&bcNumberTerm != 0 }

// isStructuralOrWhitespace reports whether c is JSON whitespace or a
// structural byte, without the quote byte.
func isStructuralOrWhitespace(c byte) bool {
	return byteClass[c]&(bcSpace|bcStructural) != 0
}

// isAtomStop reports whether c ends an atom token.
func isAtomStop(c byte) bool { return byteClass[c]&bcNumberTerm != 0 }

// directWS reports whether c is JSON whitespace for the direct decoders.
func directWS(c byte) bool { return byteClass[c]&bcSpace != 0 }
