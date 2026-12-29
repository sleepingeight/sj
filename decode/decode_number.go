package decode

import (
	"encoding/binary"
	"math"
	"math/bits"

	"github.com/sleepingeight/sj/internal/number"
)

// parseInt64Fast parses a plain JSON integer token with bytes that remain in
// bounds. It rejects unusual input. The caller can then use the full parser
// for exact error results.
func parseInt64Fast(b []byte, start, n int) (int64, bool) {
	v, _, ok := parseInt64EndFast(b, start, n)
	return v, ok
}

func parseInt64EndFast(b []byte, start, n int) (int64, int, bool) {
	j := start
	neg := false
	if b[j] == '-' {
		neg = true
		j++
	}
	if j >= n {
		return 0, 0, false
	}
	var mag uint64
	c := b[j]
	switch {
	case c == '0':

		j++
		if j < n && b[j] >= '0' && b[j] <= '9' {
			return 0, 0, false
		}
	case c >= '1' && c <= '9':

		digits := 0
		// Fold the first eight digits with one SWAR word, as parseUint64EndFast
		// does. Runs shorter than eight digits skip the byte loop. Longer runs
		// continue with the 19-digit guard below.
		if j+8 <= n {
			word := binary.LittleEndian.Uint64(b[j : j+8])
			non := number.MarkNonDigits(word)
			cnt := 8
			if non != 0 {
				cnt = bits.TrailingZeros64(non) >> 3
			}
			mag = number.Digits8SWAR(word << (64 - 8*uint(cnt)))
			digits = cnt
			j += cnt
			if cnt < 8 {
				break
			}
			if j+8 <= n {
				word2 := binary.LittleEndian.Uint64(b[j : j+8])
				non2 := number.MarkNonDigits(word2)
				cnt2 := 8
				if non2 != 0 {
					cnt2 = bits.TrailingZeros64(non2) >> 3
				}
				if cnt2 > 0 {
					mag = mag*number.Pow10Uint64[cnt2] +
						number.Digits8SWAR(word2<<(64-8*uint(cnt2)))
					digits += cnt2
					j += cnt2
				}
			}
		}
		for j < n {
			d := b[j]
			if d < '0' || d > '9' {
				break
			}
			if digits >= 19 {
				return 0, 0, false
			}
			mag = mag*10 + uint64(d-'0')
			digits++
			j++
		}
	default:

		return 0, 0, false
	}
	if j < n && !number.NumberTerminators[b[j]] {
		return 0, 0, false
	}
	if neg {
		if mag > 1<<63 {
			return 0, 0, false
		}
		if mag == 1<<63 {
			return math.MinInt64, j, true
		}
		return -int64(mag), j, true
	}
	if mag > math.MaxInt64 {
		return 0, 0, false
	}
	return int64(mag), j, true
}

func parseFloat64EndFast(b []byte, start, n int) (float64, int, bool) {
	j := start
	neg := false
	if b[j] == '-' {
		neg = true
		j++
	}
	if j >= n {
		return 0, 0, false
	}
	const maxW = uint64(1<<53 - 1)
	var w uint64
	intDigits := 0
	c := b[j]
	switch {
	case c == '0':

		j++
		if j < n && b[j] >= '0' && b[j] <= '9' {
			return 0, 0, false
		}
		if j >= n || b[j] != '.' {
			if j >= n || number.NumberTerminators[b[j]] {
				if neg {
					return math.Copysign(0, -1), j, true
				}
				return 0, j, true
			}
			return parseFloat64EndSlow(b, start, n)
		}
	case c >= '1' && c <= '9':

		for j < n {
			if j+8 <= n {
				word := binary.LittleEndian.Uint64(b[j : j+8])
				cnt := 8
				if non := number.MarkNonDigits(word); non != 0 {
					cnt = bits.TrailingZeros64(non) >> 3
				}
				if cnt == 0 {
					break
				}
				if intDigits+cnt > 19 {
					return parseFloat64EndSlow(b, start, n)
				}
				dv := number.Digits8SWAR(word << (64 - 8*uint(cnt)))
				w = w*number.Pow10Uint64[cnt] + dv
				intDigits += cnt
				j += cnt
				if cnt < 8 {
					break
				}
				continue
			}
			d := b[j] - '0'
			if d > 9 {
				break
			}
			if intDigits >= 19 {
				return parseFloat64EndSlow(b, start, n)
			}
			w = w*10 + uint64(d)
			intDigits++
			j++
		}
		if j >= n || b[j] != '.' {
			if j < n && !number.NumberTerminators[b[j]] {
				return parseFloat64EndSlow(b, start, n)
			}
			var f float64
			if w <= maxW {
				f = float64(w)
			} else {
				var ok bool
				f, ok = number.ComputeFloat64(0, w)
				if !ok {
					return parseFloat64EndSlow(b, start, n)
				}
			}
			if neg {
				f = -f
			}
			return f, j, true
		}
	default:

		return 0, 0, false
	}
	j++
	if j >= n || b[j] < '0' || b[j] > '9' {
		return 0, 0, false
	}
	frac := 0
	sig := intDigits
	for j < n {
		if j+8 <= n {
			word := binary.LittleEndian.Uint64(b[j : j+8])
			cnt := 8
			if non := number.MarkNonDigits(word); non != 0 {
				cnt = bits.TrailingZeros64(non) >> 3
			}
			if cnt == 0 {
				break
			}
			if frac+cnt > 340 {
				return parseFloat64EndSlow(b, start, n)
			}
			dv := number.Digits8SWAR(word << (64 - 8*uint(cnt)))
			switch {
			case w == 0 && dv == 0:
			case w == 0:
				sig = digitCountUint64(dv)
				w = dv
			case sig+cnt > 19:
				return parseFloat64EndSlow(b, start, n)
			default:
				w = w*number.Pow10Uint64[cnt] + dv
				sig += cnt
			}
			frac += cnt
			j += cnt
			if cnt < 8 {
				break
			}
			continue
		}
		d := b[j] - '0'
		if d > 9 {
			break
		}
		if frac >= 340 {
			return parseFloat64EndSlow(b, start, n)
		}
		frac++
		if w != 0 || d != 0 {
			if sig >= 19 {
				return parseFloat64EndSlow(b, start, n)
			}
			w = w*10 + uint64(d)
			sig++
		}
		j++
	}
	if j < n && !number.NumberTerminators[b[j]] {
		return 0, 0, false
	}
	if w == 0 {
		if neg {
			return math.Copysign(0, -1), j, true
		}
		return 0, j, true
	}
	var f float64
	if w <= maxW && frac <= 22 {
		f = float64(w) / number.PowerOfTen[frac]
	} else {
		var ok bool
		f, ok = number.ComputeFloat64(-int64(frac), w)
		if !ok {
			return parseFloat64EndSlow(b, start, n)
		}
	}
	if neg {
		f = -f
	}
	return f, j, true
}

func digitCountUint64(v uint64) int {
	n := 0
	for v > 0 {
		v /= 10
		n++
	}
	return n
}

func parseFloat64EndSlow(b []byte, start, n int) (float64, int, bool) {
	j := start
	neg := false
	if b[j] == '-' {
		neg = true
		j++
	}
	if j >= n {
		return 0, 0, false
	}
	var w uint64
	sig := 0
	c := b[j]
	switch {
	case c == '0':

		j++
		if j < n && b[j] >= '0' && b[j] <= '9' {
			return 0, 0, false
		}
	case c >= '1' && c <= '9':

		for j < n {
			d := b[j]
			if d < '0' || d > '9' {
				break
			}
			if sig >= 16 {
				return 0, 0, false
			}
			w = w*10 + uint64(d-'0')
			sig++
			j++
		}
		if w > 1<<53-1 {
			return 0, 0, false
		}
	default:

		return 0, 0, false
	}
	if j < n && b[j] == '.' {
		j++
		fracStart := j
		frac := 0
		for j < n {
			d := b[j]
			if d < '0' || d > '9' {
				break
			}
			frac++
			if frac > 22 {
				return 0, 0, false
			}
			if w != 0 || d != '0' {
				if sig >= 16 {
					return 0, 0, false
				}
				w = w*10 + uint64(d-'0')
				sig++
				if w > 1<<53-1 {
					return 0, 0, false
				}
			}
			j++
		}
		if j == fracStart {
			return 0, 0, false
		}
		if j < n && !number.NumberTerminators[b[j]] {
			return 0, 0, false
		}
		if w == 0 {
			if neg {
				return math.Copysign(0, -1), j, true
			}
			return 0, j, true
		}
		f := float64(w) / number.PowerOfTen[frac]
		if neg {
			f = -f
		}
		return f, j, true
	}
	if j < n && !number.NumberTerminators[b[j]] {
		return 0, 0, false
	}
	if w == 0 {
		return 0, j, true
	}
	f := float64(w)
	if neg {
		f = -f
	}
	return f, j, true
}
