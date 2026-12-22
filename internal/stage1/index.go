package stage1

import (
	"math/bits"

	"github.com/sleepingeight/sj/internal/sjerr"
)

// ScanIndexes locates JSON structural byte offsets in b[:n]. It reuses the
// capacity of indexes and returns the resulting indexes. On success, the
// result contains the offsets of quotes, operators, and scalar starts followed
// by two sentinel values equal to n.
//
// Each offset is appended in input order. On malformed input, ScanIndexes
// returns the offsets emitted before the error together with an *sjerr.Error
// whose code is CodeTape, CodeUnescapedChars, or CodeUnclosedString. The
// two trailing sentinels are appended only on success.
//
// ScanIndexes requires 0 <= n <= len(b). Bytes beyond b[:n] are ignored.
func ScanIndexes(b []byte, n int, indexes []uint32) ([]uint32, error) {
	idx, _, err := ScanIndexesWithBackslash(b, n, indexes)
	return idx, err
}

// ScanIndexesWithBackslash is ScanIndexes and also reports whether it saw a
// backslash byte. On success the boolean reports whether b[:n] contains a
// backslash. On an error it reflects only the scanned prefix. The hint lets
// string accessors skip per-string escape scans on documents that cannot
// contain escapes.
func ScanIndexesWithBackslash(b []byte, n int, indexes []uint32) ([]uint32, bool, error) {
	b = b[:n]
	idx := indexes[:0]
	sawBackslash := false

	// Small ASCII inputs are cheaper to scan byte by byte. If a non-ASCII
	// byte appears, restart through the block path.
	if n > 0 && n <= 64 {
		var local [64]uint32
		m := 0
		inString, escaped, prevScalar := false, false, false
		fallback := false
		for off := range n {
			c := b[off]
			if c >= 0x80 {
				fallback = true
				break
			}
			if c == '\\' {
				sawBackslash = true
			}
			if inString {
				if c < 0x20 {
					idx = append(idx, local[:m]...)
					return idx, sawBackslash, sjerr.At(sjerr.CodeUnescapedChars, int64(off))
				}
				if escaped {
					escaped = false
					continue
				}
				switch c {
				case '\\':
					escaped = true
				case '"':
					local[m] = uint32(off)
					m++
					inString = false
				}
				prevScalar = false
				continue
			}
			switch {
			case c == '"':
				local[m] = uint32(off)
				m++
				inString = true
				prevScalar = false
			case c == ' ' || c == '\t' || c == '\n' || c == '\r':
				prevScalar = false
			case c == '[' || c == ']' || c == '{' || c == '}' || c == ',' || c == ':':
				local[m] = uint32(off)
				m++
				prevScalar = false
			case c < 0x20:
				idx = append(idx, local[:m]...)
				return idx, sawBackslash, sjerr.At(sjerr.CodeTape, int64(off))
			default:
				if !prevScalar {
					local[m] = uint32(off)
					m++
				}
				prevScalar = true
			}
		}
		if !fallback {
			idx = append(idx, local[:m]...)
			if inString {
				return idx, sawBackslash, sjerr.At(sjerr.CodeUnclosedString, int64(n))
			}
			idx = append(idx, uint32(n), uint32(n))
			return idx, sawBackslash, nil
		}
	}

	// The block path rescans from the beginning after a non-ASCII fallback.
	sawBackslash = false
	inString, escaped, prevScalar := false, false, false
	nb := (n + 63) / 64
	for blk := range nb {
		base := blk * 64
		block := b[base:]
		if len(block) < 64 {
			var tail [64]byte
			copy(tail[:], block)
			block = tail[:]
		} else {
			block = block[:64]
		}

		m := ComputeBlockMasks(block)
		valid := min(n-base, 64)
		validMask := ^uint64(0)
		if valid < 64 {
			validMask = (uint64(1) << uint(valid)) - 1
		}
		quotes := m.Quotes & validMask
		backslashes := m.Backslashes & validMask
		whitespace := m.Whitespace & validMask
		operators := m.Operators & validMask
		controls := m.Controls & validMask
		if backslashes != 0 {
			sawBackslash = true
		}

		incomingEscape := uint64(0)
		if escaped {
			incomingEscape = 1
		}
		escapedMask, _, outgoingEscape := ComputeEscapeMasks(backslashes, incomingEscape)
		unescapedQuotes := quotes &^ escapedMask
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
		insideBefore &= validMask
		outside := ^insideBefore & validMask

		// The mask path is exact only when every backslash is inside a
		// string. Backslashes outside strings use the byte-wise word path.
		if backslashes&outside == 0 {
			scalar := outside &^ (unescapedQuotes | whitespace | operators)
			starts := scalar &^ (scalar << 1)
			if prevScalar {
				starts &^= 1
			}
			toEmit := unescapedQuotes | (operators & outside) | starts

			badControls := controls & (insideBefore | ^whitespace)
			if badControls != 0 {
				bad := bits.TrailingZeros64(badControls)
				if bad == 0 {
					toEmit = 0
				} else {
					toEmit &= (uint64(1) << uint(bad)) - 1
				}
				for toEmit != 0 {
					i := bits.TrailingZeros64(toEmit)
					idx = append(idx, uint32(base+i))
					toEmit &= toEmit - 1
				}
				code := sjerr.CodeTape
				if insideBefore&(uint64(1)<<uint(bad)) != 0 {
					code = sjerr.CodeUnescapedChars
				}
				return idx, sawBackslash, sjerr.At(code, int64(base+bad))
			}

			for toEmit != 0 {
				i := bits.TrailingZeros64(toEmit)
				idx = append(idx, uint32(base+i))
				toEmit &= toEmit - 1
			}
			if bits.OnesCount64(unescapedQuotes)&1 != 0 {
				inString = !inString
			}
			prevScalar = scalar&(uint64(1)<<uint(valid-1)) != 0
			if valid == 64 {
				escaped = outgoingEscape != 0
			} else {
				escaped = false
			}
			continue
		}

		for wi := range 8 {
			pos := base + wi*8
			if pos >= n {
				break
			}
			valid := 8
			if pos+8 > n {
				valid = n - pos
			}
			shift := uint(wi * 8)
			q := uint8(quotes >> shift)
			bs := uint8(backslashes >> shift)
			ws := uint8(whitespace >> shift)
			op := uint8(operators >> shift)
			ctrl := uint8(controls >> shift)

			if q == 0 && bs == 0 {
				// Fast path: no quote or backslash in this word.
				if inString {
					if ctrl != 0 {
						bad := pos + bits.TrailingZeros8(ctrl)
						return idx, sawBackslash, sjerr.At(sjerr.CodeUnescapedChars, int64(bad))
					}
					escaped = false
					continue
				}
				ctrlBad := ctrl &^ ws
				if ctrlBad == 0 {
					scalar := ^(ws | op)
					if valid < 8 {
						scalar &= uint8((1 << uint(valid)) - 1)
					}
					starts := scalar &^ (scalar << 1)
					if prevScalar {
						starts &^= 1
					}
					comb := op | starts
					for comb != 0 {
						t := bits.TrailingZeros8(comb)
						idx = append(idx, uint32(pos+t))
						comb &= comb - 1
					}
					if valid == 8 {
						prevScalar = scalar&0x80 != 0
					} else {
						m2 := uint8(1 << uint(valid-1))
						prevScalar = scalar&m2 != 0
					}
					continue
				}
			}

			// Interesting word: byte loop with full semantics.
			for bi := range valid {
				off := pos + bi
				c := b[off]
				if inString {
					if c < 0x20 {
						return idx, sawBackslash, sjerr.At(sjerr.CodeUnescapedChars, int64(off))
					}
					if escaped {
						escaped = false
						continue
					}
					switch c {
					case '\\':
						escaped = true
					case '"':
						idx = append(idx, uint32(off))
						inString = false
					}
					prevScalar = false
					continue
				}
				switch {
				case c == '"':
					idx = append(idx, uint32(off))
					inString = true
					prevScalar = false
				case c == ' ' || c == '\t' || c == '\n' || c == '\r':
					prevScalar = false
				case c == '[' || c == ']' || c == '{' || c == '}' || c == ',' || c == ':':
					idx = append(idx, uint32(off))
					prevScalar = false
				case c < 0x20:
					return idx, sawBackslash, sjerr.At(sjerr.CodeTape, int64(off))
				default:
					if !prevScalar {
						idx = append(idx, uint32(off))
					}
					prevScalar = true
				}
			}
		}
	}

	if inString {
		return idx, sawBackslash, sjerr.At(sjerr.CodeUnclosedString, int64(n))
	}
	idx = append(idx, uint32(n), uint32(n))
	return idx, sawBackslash, nil
}
