package number

import (
	"encoding/binary"
	"math"
	"math/big"
	"math/rand"
	"strconv"
	"testing"
)

func regeneratePowerOfFive(power int) (hi, lo uint64) {
	five := big.NewInt(5)
	var value *big.Int
	if power >= 0 {
		value = new(big.Int).Exp(five, big.NewInt(int64(power)), nil)
		if value.BitLen() > 128 {
			value.Rsh(value, uint(value.BitLen()-128))
		} else {
			value.Lsh(value, uint(128-value.BitLen()))
		}
	} else {
		den := new(big.Int).Exp(five, big.NewInt(int64(-power)), nil)
		shift := uint(127 + den.BitLen())
		value = new(big.Int).Quo(new(big.Int).Lsh(big.NewInt(1), shift), den)
		// The table generation rounds negative powers in [-27,-1] up by one.
		if power >= -27 {
			value.Add(value, big.NewInt(1))
		}
	}
	if value.BitLen() != 128 {
		panic("regenerated power of five does not have 128 significant bits")
	}
	return new(big.Int).Rsh(value, 64).Uint64(), value.Uint64()
}

func TestPowerOfFiveTable(t *testing.T) {
	if SmallestPowerOfTen != -342 || LargestPowerOfTen != 308 {
		t.Fatalf("power range = [%d,%d], want [-342,308]", SmallestPowerOfTen, LargestPowerOfTen)
	}
	if len(PowerOfFive128) != 1302 {
		t.Fatalf("table length = %d, want 1302", len(PowerOfFive128))
	}
	// The upstream table differs from the generator in these nine low
	// words. The Go table preserves those upstream values.
	tableLowWordQuirks := map[int]uint64{
		-26: 0x95364afe032a81a0,
		-25: 0x3a83ddbd83f52210,
		-24: 0xc4926a9672793580,
		-23: 0x75b7053c0f178400,
		-22: 0x5324c68b12dd6800,
		-21: 0xd3f6fc16ebca8000,
		-20: 0x88f4bb1ca6bd0000,
		-19: 0x2b31e9e3d0700000,
		-18: 0x3aff322e62600000,
	}
	for power := -342; power <= 308; power++ {
		wantHi, wantLo := regeneratePowerOfFive(power)
		if quirk, ok := tableLowWordQuirks[power]; ok {
			wantLo = quirk
		}
		idx := 2 * (power - SmallestPowerOfTen)
		if got := PowerOfFive128[idx]; got != wantHi {
			t.Fatalf("5^%d high word = %#016x, want %#016x", power, got, wantHi)
		}
		if got := PowerOfFive128[idx+1]; got != wantLo {
			t.Fatalf("5^%d low word = %#016x, want %#016x", power, got, wantLo)
		}
		if PowerOfFive128[idx]>>63 != 1 {
			t.Fatalf("5^%d high word lacks bit 63: %#016x", power, PowerOfFive128[idx])
		}
	}
}

func TestComputeFloat64(t *testing.T) {
	mantissas := []uint64{
		0, 1, 2, 3, 5, 9, 10,
		9999999999999999999,
		1<<63 - 1, 1 << 63, math.MaxUint64,
	}
	rng := rand.New(rand.NewSource(0xE151E))
	for range 16 {
		mantissas = append(mantissas, rng.Uint64())
	}
	for power := int64(-342); power <= 308; power++ {
		for _, w := range mantissas {
			tok := strconv.FormatUint(w, 10) + "e" + strconv.FormatInt(power, 10)
			want, err := strconv.ParseFloat(tok, 64)
			got, ok := computeFloat64(power, w)
			if math.IsInf(want, 0) {
				if ok {
					t.Fatalf("computeFloat64(%d, %d) = %v, true; want overflow", power, w, got)
				}
				if err == nil {
					t.Fatalf("ParseFloat(%q) = %v, nil; expected range error", tok, want)
				}
				continue
			}
			if !ok {
				t.Fatalf(
					"computeFloat64(%d, %d) reported overflow; want %v (%v, %v)",
					power,
					w,
					want,
					want,
					err,
				)
			}
			if math.Float64bits(got) != math.Float64bits(want) {
				t.Fatalf("computeFloat64(%d, %d) = %v (%#016x), want %v (%#016x)",
					power, w, got, math.Float64bits(got), want, math.Float64bits(want))
			}
		}
	}
	// Out-of-range powers keep the table bounds explicit.
	for _, w := range []uint64{0, 1, math.MaxUint64} {
		if got, ok := computeFloat64(-343, w); !ok || got != 0 {
			t.Fatalf("computeFloat64(-343, %d) = %v, %v; want 0, true", w, got, ok)
		}
		wantOK := w == 0
		if got, ok := computeFloat64(309, w); ok != wantOK || (ok && got != 0) {
			t.Fatalf("computeFloat64(309, %d) = %v, %v; want 0, %v", w, got, ok, wantOK)
		}
	}
}

// scalarEightDigits reports whether every byte of v is an ASCII digit.
func scalarEightDigits(v uint64) bool {
	var b [8]byte
	binary.LittleEndian.PutUint64(b[:], v)
	for _, c := range b {
		if c < '0' || c > '9' {
			return false
		}
	}
	return true
}

// scalarFourDigits reports whether every byte of v is an ASCII digit.
func scalarFourDigits(v uint32) bool {
	var b [4]byte
	binary.LittleEndian.PutUint32(b[:], v)
	for _, c := range b {
		if c < '0' || c > '9' {
			return false
		}
	}
	return true
}

func TestSWARDigitHelpers(t *testing.T) {
	specials := []byte{0, 1, '/', '0', '5', '9', ':', ';', 'A', 0x7f, 0x80, 0xfa, 0xff}
	for _, c := range specials {
		for pos := range 8 {
			var b [8]byte
			copy(b[:], "00000000")
			b[pos] = c
			v := binary.LittleEndian.Uint64(b[:])
			if got, want := isEightDigits(v), scalarEightDigits(v); got != want {
				t.Fatalf("isEightDigits(%x at %d) = %v, want %v", c, pos, got, want)
			}
		}
		for pos := range 4 {
			var b [4]byte
			copy(b[:], "0000")
			b[pos] = c
			v := binary.LittleEndian.Uint32(b[:])
			if got, want := isFourDigits(v), scalarFourDigits(v); got != want {
				t.Fatalf("isFourDigits(%x at %d) = %v, want %v", c, pos, got, want)
			}
		}
	}
	state := uint64(0x9e3779b97f4a7c15)
	for range 200000 {
		state ^= state << 13
		state ^= state >> 7
		state ^= state << 17
		if got, want := isEightDigits(state), scalarEightDigits(state); got != want {
			t.Fatalf("isEightDigits(%x) = %v, want %v", state, got, want)
		}
		v := uint32(state)
		if got, want := isFourDigits(v), scalarFourDigits(v); got != want {
			t.Fatalf("isFourDigits(%x) = %v, want %v", v, got, want)
		}
	}
}

func TestComputeFloat32(t *testing.T) {
	mantissas := []uint64{0, 1, 2, 3, 5, 9, 10, 9999999, 1<<63 - 1, 1 << 63, math.MaxUint64}
	rng := rand.New(rand.NewSource(0xF32))
	for range 16 {
		mantissas = append(mantissas, rng.Uint64())
	}
	for power := int64(-70); power <= 40; power++ {
		for _, w := range mantissas {
			tok := strconv.FormatUint(w, 10) + "e" + strconv.FormatInt(power, 10)
			want64, err := strconv.ParseFloat(tok, 32)
			got, ok := computeFloat32(power, w)
			if math.IsInf(want64, 0) {
				if ok {
					t.Fatalf("computeFloat32(%d, %d) = %v, true; want overflow", power, w, got)
				}
				if err == nil {
					t.Fatalf("ParseFloat(%q, 32) = %v, nil; expected range error", tok, want64)
				}
				continue
			}
			if !ok {
				t.Fatalf(
					"computeFloat32(%d, %d) reported overflow; want %v (%v)",
					power,
					w,
					want64,
					err,
				)
			}
			want := float32(want64)
			if math.Float32bits(got) != math.Float32bits(want) {
				t.Fatalf("computeFloat32(%d, %d) = %v (%#08x), want %v (%#08x)",
					power, w, got, math.Float32bits(got), want, math.Float32bits(want))
			}
		}
	}
}
