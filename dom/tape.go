package dom

// Tape cell tags occupy the high byte of each uint64 tape cell.
const (
	tagNull uint8 = iota
	tagFalse
	tagTrue
	tagInt
	tagUint
	tagFloat
	tagString
	tagArrayStart
	tagObjectStart
	tagArrayEnd
	tagObjectEnd
	tagBigInt
)

const (
	tapeTagShift    = 56
	tapePayloadMask = (uint64(1) << tapeTagShift) - 1
	tapeCountMax    = 0xFFFFFF
)

func tapeCell(tag uint8, payload uint64) uint64 {
	return uint64(tag)<<tapeTagShift | payload&tapePayloadMask
}

// containerStartCell encodes a start cell. count occupies the 24 bits below
// the tag and saturates at the maximum representable count. next is the tape
// index immediately after the matching end cell.
func containerStartCell(tag uint8, count, next int) uint64 {
	if count > tapeCountMax {
		count = tapeCountMax
	}
	if count < 0 {
		count = 0
	}
	return uint64(tag)<<tapeTagShift |
		uint64(count)<<32 |
		uint64(uint32(next))
}

// arrayEndCell encodes an array end cell that links back to start. flat marks
// a scalar-only array, whose end cell carries the flat flag in bit 32.
func arrayEndCell(start int, flat bool) uint64 {
	payload := uint64(uint32(start))
	if flat {
		payload |= uint64(1) << 32
	}
	return uint64(tagArrayEnd)<<tapeTagShift | payload
}

// objectEndCell encodes an object end cell that links back to start.
func objectEndCell(start int) uint64 {
	return uint64(tagObjectEnd)<<tapeTagShift | uint64(uint32(start))
}

// tapeTag returns the tag byte of the tape cell at pos.
func tapeTag(tape []uint64, pos int) uint8 {
	return uint8(tape[pos] >> tapeTagShift)
}
