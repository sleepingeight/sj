//go:build arm64 || amd64

package stage1

import (
	"math/bits"

	"github.com/sleepingeight/sj/internal/sjerr"
)

func encodeScanState(inString, prevScalar, escaped bool) int {
	state := 0
	if inString {
		state |= 1
	}
	if prevScalar {
		state |= 2
	}
	if escaped {
		state |= 8
	}
	return state
}

func applyArchScanState(
	nextState int,
	inString, prevScalar, escaped, sawBackslash *bool,
) {
	*inString = nextState&1 != 0
	*prevScalar = nextState&2 != 0
	*escaped = nextState&8 != 0
	if nextState&16 != 0 {
		*sawBackslash = true
	}
}

// scanIndexesWithBackslashFast is the shared stage-1 scanner for architecture
// seams. Portable builds keep the smaller pure-Go scanner.
func scanIndexesWithBackslashFast(
	b []byte,
	n int,
	indexes []uint32,
	st *scanState,
) ([]uint32, bool, error) {
	if st == nil {
		st = &scanState{}
	}
	if idx, saw, handled, err := tryTinyIndexes(b, n, indexes); handled {
		st.sawBackslash = saw
		if st.braces != nil {
			st.braceOK = false
		}
		return idx, saw, err
	}
	b = b[:n]
	idx := indexes[:0]
	sawBackslash := false

	// Small ASCII inputs are cheaper to scan byte by byte unless the padded
	// block kernel is available and the caller reserved a full block of slots.
	if n > 0 && n <= 64 && (!archPaddedBlockScan || cap(idx)-len(idx) < 64) {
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
					st.sawBackslash = sawBackslash
					return idx, sawBackslash,
						sjerr.At(sjerr.CodeUnescapedChars, int64(off))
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
			switch c {
			case '"':
				local[m] = uint32(off)
				m++
				inString = true
				prevScalar = false
			case ' ', '\t', '\n', '\r':
				prevScalar = false
			case '[', ']', '{', '}', ',', ':':
				local[m] = uint32(off)
				m++
				prevScalar = false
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
				st.sawBackslash = sawBackslash
				return idx, sawBackslash,
					sjerr.At(sjerr.CodeUnclosedString, int64(n))
			}
			if st.braces != nil {
				st.braceOK = false
			}
			st.sawBackslash = sawBackslash
			idx = append(idx, uint32(n), uint32(n))
			return idx, sawBackslash, nil
		}
	}

	inString, escaped, prevScalar := false, false, false
	nb := (n + 63) / 64
	blk := 0
	if archPaddedBlockScan && n > 0 && n <= 512 && cap(idx)-len(idx) >= nb*64 {
		state := encodeScanState(inString, prevScalar, escaped)
		dst := idx[:nb*64]
		var vs *uint64
		if st.validate {
			vs = &st.vstate[0]
		}
		var bo *uint64
		if st.braces != nil && len(st.braces) >= 2*nb {
			bo = &st.braces[0]
		}
		consumed, written, nextState := archScanPaddedBlocks(
			b,
			n,
			nb,
			dst,
			state,
			0,
			vs,
			st.padScratch,
			bo,
		)
		if consumed > 0 {
			idx = idx[:written]
			applyArchScanState(
				nextState,
				&inString,
				&prevScalar,
				&escaped,
				&sawBackslash,
			)
			st.noteArchState(nextState)
			blk = consumed
		}
	}

	for blk < nb {
		base := blk * 64
		complete := (n - base) / 64
		slots := cap(idx) - len(idx)
		if complete >= 1 && slots >= 64 {
			blocks := complete
			if limit := slots / 64; blocks > limit {
				blocks = limit
			}
			state := encodeScanState(inString, prevScalar, escaped)
			dst := idx[len(idx) : len(idx)+blocks*64]
			var vs *uint64
			if st.validate {
				vs = &st.vstate[0]
			}
			var bo *uint64
			if st.braces != nil && len(st.braces) >= 2*(blk+blocks) {
				bo = &st.braces[blk*2]
			}
			consumed, written, nextState := archScanCleanBlocks(
				b,
				dst,
				blocks,
				state,
				base,
				vs,
				bo,
			)
			if consumed > 0 {
				idx = idx[:len(idx)+written]
				applyArchScanState(
					nextState,
					&inString,
					&prevScalar,
					&escaped,
					&sawBackslash,
				)
				st.noteArchState(nextState)
				blk += consumed
				continue
			}
		}
		if archPaddedTailScan && blk == nb-1 && n-base < 64 {
			var vs *uint64
			if st.validate {
				vs = &st.vstate[0]
			}
			var bo *uint64
			if st.braces != nil && len(st.braces) >= 2*(blk+1) {
				bo = &st.braces[blk*2]
			}
			state := encodeScanState(inString, prevScalar, escaped)
			tailLen := n - base
			tail := b[base : base+tailLen]
			slots := cap(idx) - len(idx)
			var consumed, written, nextState int
			if slots >= 64 {
				dst := idx[len(idx) : len(idx)+64]
				consumed, written, nextState = archScanPaddedTail(
					tail,
					tailLen,
					dst,
					state,
					base,
					vs,
					bo,
				)
				if consumed > 0 {
					idx = idx[:len(idx)+written]
				}
			} else {
				var tmp [64]uint32
				consumed, written, nextState = archScanPaddedTail(
					tail,
					tailLen,
					tmp[:],
					state,
					base,
					vs,
					bo,
				)
				if consumed > 0 {
					idx = append(idx, tmp[:written]...)
				}
			}
			if consumed > 0 {
				applyArchScanState(
					nextState,
					&inString,
					&prevScalar,
					&escaped,
					&sawBackslash,
				)
				st.noteArchState(nextState)
				blk += consumed
				continue
			}
		}

		block := b[base:]
		if len(block) < 64 {
			var tail [64]byte
			copy(tail[:], block)
			block = tail[:]
		} else {
			block = block[:64]
		}
		if st.validate {
			st.fusedBroken = true
		}
		m := computeBlockMasks(block)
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

		if backslashes&outside == 0 {
			scalar := outside &^ (unescapedQuotes | whitespace | operators)
			starts := scalar &^ (scalar << 1)
			if prevScalar {
				starts &^= 1
			}
			toEmit := unescapedQuotes | (operators & outside) | starts

			badControls := controls & insideBefore
			if badControls != 0 {
				bad := bits.TrailingZeros64(badControls)
				if backslashes&((uint64(1)<<uint(bad))-1) != 0 {
					sawBackslash = true
				}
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
				st.sawBackslash = sawBackslash
				return idx, sawBackslash, sjerr.At(sjerr.CodeUnescapedChars, int64(base+bad))
			}
			if backslashes != 0 {
				sawBackslash = true
			}

			if st.braces != nil {
				if blk*2+1 >= len(st.braces) {
					st.braceOK = false
				} else {
					structural := toEmit
					st.braces[blk*2] = structural
					st.braces[blk*2+1] = braceMaskOf(operators&outside, block)
				}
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
			blk++
			continue
		}

		if st.braces != nil {
			st.braceOK = false
		}
		for wi := range 8 {
			pos := base + wi*8
			if pos >= n {
				break
			}
			validWord := 8
			if pos+8 > n {
				validWord = n - pos
			}
			shift := uint(wi * 8)
			q := uint8(quotes >> shift)
			bs := uint8(backslashes >> shift)
			ws := uint8(whitespace >> shift)
			op := uint8(operators >> shift)
			ctrl := uint8(controls >> shift)

			if q == 0 && bs == 0 {
				if inString {
					if ctrl != 0 {
						bad := pos + bits.TrailingZeros8(ctrl)
						st.sawBackslash = sawBackslash
						return idx, sawBackslash,
							sjerr.At(sjerr.CodeUnescapedChars, int64(bad))
					}
					escaped = false
					continue
				}
				ctrlBad := ctrl &^ ws
				if ctrlBad == 0 {
					scalar := ^(ws | op)
					if validWord < 8 {
						scalar &= uint8((1 << uint(validWord)) - 1)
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
					if validWord == 8 {
						prevScalar = scalar&0x80 != 0
					} else {
						m2 := uint8(1 << uint(validWord-1))
						prevScalar = scalar&m2 != 0
					}
					continue
				}
			}

			for bi := range validWord {
				off := pos + bi
				c := b[off]
				if c == '\\' {
					sawBackslash = true
				}
				if inString {
					if c < 0x20 {
						return idx, sawBackslash,
							sjerr.At(sjerr.CodeUnescapedChars, int64(off))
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
				switch c {
				case '"':
					idx = append(idx, uint32(off))
					inString = true
					prevScalar = false
				case ' ', '\t', '\n', '\r':
					prevScalar = false
				case '[', ']', '{', '}', ',', ':':
					idx = append(idx, uint32(off))
					prevScalar = false
				default:
					if !prevScalar {
						idx = append(idx, uint32(off))
					}
					prevScalar = true
				}
			}
		}
		blk++
	}

	if st.validate {
		if st.fusedBroken {
			st.utf8Err = !validPrefixAllowIncomplete(b, n)
		} else if st.vstate[2]|st.vstate[3] != 0 {
			st.utf8Err = true
		}
	}
	if inString {
		// C++ trims a partial trailing rune before validating an unclosed
		// string, so only a real error outranks UNCLOSED_STRING.
		if st.validate && st.utf8Err {
			if !validPrefixAllowIncomplete(b, n) {
				return idx, sawBackslash, sjerr.Static(sjerr.CodeUTF8)
			}
			st.utf8Err = false
		}
		return idx, sawBackslash, sjerr.At(sjerr.CodeUnclosedString, int64(n))
	}
	if st.validate && st.utf8Err {
		return idx, sawBackslash, sjerr.Static(sjerr.CodeUTF8)
	}
	st.sawBackslash = sawBackslash
	idx = append(idx, uint32(n), uint32(n))
	return idx, sawBackslash, nil
}

// braceMaskOf marks the brace and bracket operators in ops.
func braceMaskOf(ops uint64, block []byte) uint64 {
	var mask uint64
	for ; ops != 0; ops &= ops - 1 {
		bit := bits.TrailingZeros64(ops)
		switch block[bit] {
		case '{', '}', '[', ']':
			mask |= uint64(1) << uint(bit)
		}
	}
	return mask
}
