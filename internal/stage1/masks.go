// Package stage1 classifies input bytes and locates JSON structural tokens.
package stage1

import "encoding/binary"

const (
	swarOnes  = 0x0101010101010101
	swarHighs = 0x8080808080808080
	swar7f    = 0x7f7f7f7f7f7f7f7f
)

// EqMaskBytes returns 0x80 in each byte lane of word equal to c.
func EqMaskBytes(word uint64, c byte) uint64 {
	v := word ^ (swarOnes * uint64(c))
	return ^(((v & swar7f) + swar7f) | v) & swarHighs
}

// CtrlMaskBytes returns 0x80 in each byte lane of word whose value is below
// 0x20.
func CtrlMaskBytes(word uint64) uint64 {
	v := word & (swarOnes * 0xe0)
	return ^(((v & swar7f) + swar7f) | v) & swarHighs
}

// swarBackslashOnes is loaded through a variable so the compiler does not
// rematerialize the unencodable 64-bit immediate at every inline call.
var swarBackslashOnes = uint64(0x5c5c5c5c5c5c5c5c)

// HasEscapeWord returns a nonzero value when any byte lane of word is '"',
// '\\', or a control byte below 0x20.
func HasEscapeWord(word uint64) uint64 {
	q := word ^ (swarOnes * '"')
	b := word ^ swarBackslashOnes
	ctrl := word - swarOnes*0x20
	return (((q - swarOnes) & ^q) | ((b - swarOnes) & ^b) | (ctrl & ^word)) & swarHighs
}

// GatherBits packs a 0x80-per-lane mask into an 8-bit value, with bit i
// describing byte i of the little-endian word.
func GatherBits(mask uint64) uint8 {
	x := (mask >> 7) & swarOnes
	return uint8((x * 0x0102040810204080) >> 56)
}

// PackedBlockMasks holds one bit per byte of a 64-byte block. Field order and
// offsets are shared with architecture-specific kernels.
type PackedBlockMasks struct {
	Quotes      uint64
	Backslashes uint64
	Whitespace  uint64
	Operators   uint64
	Controls    uint64
}

// ComputeBlockMasks classifies the first 64 bytes of block. It requires
// len(block) >= 64. Bit i of each field describes byte i of the block.
func ComputeBlockMasks(block []byte) PackedBlockMasks {
	var packed PackedBlockMasks
	for i := range 8 {
		word := binary.LittleEndian.Uint64(block[i*8:])
		shift := uint(i * 8)
		packed.Quotes |= uint64(GatherBits(EqMaskBytes(word, '"'))) << shift
		packed.Backslashes |= uint64(GatherBits(EqMaskBytes(word, '\\'))) << shift
		ws := EqMaskBytes(word, ' ') | EqMaskBytes(word, '\t') |
			EqMaskBytes(word, '\n') | EqMaskBytes(word, '\r')
		packed.Whitespace |= uint64(GatherBits(ws)) << shift
		op := EqMaskBytes(word, '[') | EqMaskBytes(word, ']') |
			EqMaskBytes(word, '{') | EqMaskBytes(word, '}') |
			EqMaskBytes(word, ',') | EqMaskBytes(word, ':')
		packed.Operators |= uint64(GatherBits(op)) << shift
		packed.Controls |= uint64(GatherBits(CtrlMaskBytes(word))) << shift
	}
	return packed
}
