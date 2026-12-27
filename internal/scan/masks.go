package scan

const (
	swarOnes  = 0x0101010101010101
	swarHighs = 0x8080808080808080
	swar7f    = 0x7f7f7f7f7f7f7f7f
)

// EqMaskBytes returns 0x80 in each byte lane of word where the byte is equal
// to c.
func EqMaskBytes(word uint64, c byte) uint64 {
	v := word ^ (swarOnes * uint64(c))
	return ^(((v & swar7f) + swar7f) | v) & swarHighs
}

// CtrlMaskBytes returns 0x80 in each byte lane of word where the byte is
// below 0x20.
func CtrlMaskBytes(word uint64) uint64 {
	v := word & (swarOnes * 0xe0)
	return ^(((v & swar7f) + swar7f) | v) & swarHighs
}

// HasEscapeWord returns 0x80 in each byte lane of word where the byte is '"',
// '\\', or a control byte below 0x20.
func HasEscapeWord(word uint64) uint64 {
	return EqMaskBytes(word, '"') | EqMaskBytes(word, '\\') | CtrlMaskBytes(word)
}

// GatherBits packs a 0x80-per-lane mask into an 8-bit value. Bit i of the
// result refers to byte i of the little-endian word.
func GatherBits(mask uint64) uint8 {
	x := (mask >> 7) & swarOnes
	return uint8((x * 0x0102040810204080) >> 56)
}
