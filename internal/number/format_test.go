package number_test

import (
	"math"
	"math/rand"
	"strconv"
	"strings"
	"testing"
	"unsafe"

	"github.com/sleepingeight/sj/internal/number"
)

func TestAppendDecimalMatchesStrconv(t *testing.T) {
	ints := []int64{
		math.MinInt64, math.MinInt64 + 1, -1000000000000, -10001, -1001, -100, -99,
		-10, -9, -1, 0, 1, 9, 10, 99, 100, 101, 999, 1000, 9999, 10000,
		1000000000000, math.MaxInt64 - 1, math.MaxInt64,
	}
	for _, v := range ints {
		got := string(number.AppendIntDecimal(nil, v))
		want := strconv.FormatInt(v, 10)
		if got != want {
			t.Fatalf("number.AppendIntDecimal(%d)=%q want %q", v, got, want)
		}
	}
	uints := []uint64{
		0, 1, 9, 10, 99, 100, 101, 999, 1000, 9999, 10000,
		999999999999999999, 1000000000000000000, math.MaxUint64 - 1, math.MaxUint64,
	}
	for _, v := range uints {
		got := string(number.AppendUintDecimal(nil, v))
		want := strconv.FormatUint(v, 10)
		if got != want {
			t.Fatalf("number.AppendUintDecimal(%d)=%q want %q", v, got, want)
		}
	}

	r := rand.New(rand.NewSource(42))
	for range 20000 {
		v := int64(r.Uint64())
		got := string(number.AppendIntDecimal([]byte("p"), v))
		want := "p" + strconv.FormatInt(v, 10)
		if got != want {
			t.Fatalf("number.AppendIntDecimal(%d)=%q want %q", v, got, want)
		}
		u := r.Uint64()
		got = string(number.AppendUintDecimal([]byte("p"), u))
		want = "p" + strconv.FormatUint(u, 10)
		if got != want {
			t.Fatalf("number.AppendUintDecimal(%d)=%q want %q", u, got, want)
		}
	}
	for _, v := range []int64{math.MinInt64, -99, -100, 99, 100, math.MaxInt64} {
		got := string(number.AppendIntDecimal(nil, v))
		if want := strconv.FormatInt(v, 10); got != want {
			t.Fatalf("number.AppendIntDecimal(%d)=%q want %q", v, got, want)
		}
	}
}

func TestAppendFloatIntegralThousandths(t *testing.T) {
	vals := []float64{
		0, math.Copysign(0, -1), 0.999, 1, -1, 12, -123, 999999, -999999,
		1000000, -1000000,
		math.Nextafter(1000000, 0), math.Nextafter(-1000000, 0),
		1000001, 1200000.5, -1200000.5, 9999999.9,
	}
	for _, v := range vals {
		got := string(number.AppendFloat64Decimal(nil, v))
		want := string(encodingJSONFloat(v, false))
		if got != want {
			t.Fatalf("number.AppendFloat64Decimal(%g)=%q want %q", v, got, want)
		}
	}
}

func TestLittleEndianHelpers(t *testing.T) {
	var buf [8]byte
	put := func(v uint32) {
		number.PutLittle32(unsafe.Pointer(&buf[0]), v)
	}
	load := func() uint32 {
		return number.LoadLittle32(unsafe.Pointer(&buf[0]))
	}

	put(0x78563412)
	if got := string(buf[:4]); got != "\x12\x34\x56\x78" {
		t.Fatalf("PutLittle32 bytes = % x, want 12 34 56 78", buf[:4])
	}
	if got := load(); got != 0x78563412 {
		t.Fatalf("LoadLittle32 = %#x, want %#x", got, uint32(0x78563412))
	}

	number.PutLittle64(unsafe.Pointer(&buf[0]), 0xfedcba9876543210)
	if got := number.LoadLittle64(unsafe.Pointer(&buf[0])); got != 0xfedcba9876543210 {
		t.Fatalf("LoadLittle64 = %#x, want %#x", got, uint64(0xfedcba9876543210))
	}
	number.PutLittle16(unsafe.Pointer(&buf[0]), 0xabcd)
	if got := string(buf[:2]); got != "\xcd\xab" {
		t.Fatalf("PutLittle16 bytes = % x, want cd ab", buf[:2])
	}
	if got := number.LoadLittle16(unsafe.Pointer(&buf[0])); got != 0xabcd {
		t.Fatalf("LoadLittle16 = %#x, want %#x", got, uint16(0xabcd))
	}
}

func TestDigitTablesAndWriters(t *testing.T) {
	for v := range 100 {
		got := number.OneOrTwoDigitsAt(uint64(v))
		want := uint16('0' + v)
		if v >= 10 {
			want = uint16('0'+v%10)<<8 | uint16('0'+v/10)
		}
		if got != want {
			t.Fatalf("OneOrTwoDigitsAt(%d) = %#04x, want %#04x", v, got, want)
		}
	}
	for v := range 10000 {
		got := number.FourDigitsAt(uint32(v))
		text := strconv.Itoa(v)
		text = strings.Repeat("0", 4-len(text)) + text
		var want [4]byte
		copy(want[:], text)
		wantWord := uint32(want[0]) | uint32(want[1])<<8 | uint32(want[2])<<16 | uint32(want[3])<<24
		if got != wantWord {
			t.Fatalf("FourDigitsAt(%d) = %#08x, want %#08x", v, got, wantWord)
		}
	}

	for v := range 100 {
		var baseBuf, plainBuf [4]byte
		gotLen := number.WriteOneOrTwoDigitsBase(
			number.OneOrTwoDigitsBasePtr, unsafe.Pointer(&baseBuf[0]), uint32(v),
		)
		wantLen := number.WriteOneOrTwoDigits(unsafe.Pointer(&plainBuf[0]), uint32(v))
		if gotLen != wantLen || baseBuf != plainBuf {
			t.Fatalf("WriteOneOrTwoDigitsBase(%d) = %q, %d; plain = %q, %d",
				v, baseBuf[:gotLen], gotLen, plainBuf[:wantLen], wantLen)
		}
		word := number.OneOrTwoDigitsWord(number.OneOrTwoDigitsBasePtr, uint64(v))
		if word != number.OneOrTwoDigitsAt(uint64(v)) {
			t.Fatalf("OneOrTwoDigitsWord(%d) mismatch", v)
		}
	}

	for v := range 10000 {
		var baseBuf, plainBuf [4]byte
		gotLen := number.WriteOneToFourDigitsBase(
			number.FourDigitsBasePtr, unsafe.Pointer(&baseBuf[0]), uint32(v),
		)
		wantLen := number.WriteOneToFourDigits(unsafe.Pointer(&plainBuf[0]), uint32(v))
		if gotLen != wantLen || baseBuf != plainBuf {
			t.Fatalf("WriteOneToFourDigitsBase(%d) mismatch", v)
		}
	}

	for v := range 10000 {
		var baseBuf, plainBuf [4]byte
		number.WriteFourDigitsBase(
			number.FourDigitsBasePtr, unsafe.Pointer(&baseBuf[0]), uint32(v),
		)
		number.WriteFourDigits(unsafe.Pointer(&plainBuf[0]), uint32(v))
		if baseBuf != plainBuf {
			t.Fatalf("WriteFourDigitsBase(%d) mismatch", v)
		}
	}

	for _, v := range []uint32{0, 1, 99, 100, 9999, 10000, 12345678, 99999999} {
		var baseBuf, plainBuf [8]byte
		number.WriteEightDigitsBase(
			number.FourDigitsBasePtr,
			unsafe.Pointer(&baseBuf[0]),
			v,
			109951163,
			10000,
		)
		number.WriteEightDigits(unsafe.Pointer(&plainBuf[0]), v)
		if baseBuf != plainBuf {
			t.Fatalf("WriteEightDigitsBase(%d) = %q, want %q", v, baseBuf, plainBuf)
		}
	}

	for v := range 100 {
		word := number.UnsignedCommaWord(number.UnsignedCommaBasePtr, uint64(v))
		wantText := "," + strconv.Itoa(v)
		if string(wordText(word)) != wantText {
			t.Fatalf("UnsignedCommaWord(%d) = %q, want %q", v, wordText(word), wantText)
		}
	}
}

// wordText extracts the comma-and-digit bytes from a packed comma word.
func wordText(word uint32) []byte {
	count := byte(word >> 24)
	var b [4]byte
	b[0] = byte(word)
	b[1] = byte(word >> 8)
	b[2] = byte(word >> 16)
	return b[:count]
}

func TestDecimalDigitCount(t *testing.T) {
	power := uint64(1)
	for digits := 1; digits <= 20; digits++ {
		if got := number.DecimalDigitCount(power); got != digits {
			t.Fatalf("DecimalDigitCount(%d) = %d, want %d", power, got, digits)
		}
		if power > 1 {
			if got := number.DecimalDigitCount(power - 1); got != digits-1 {
				t.Fatalf("DecimalDigitCount(%d) = %d, want %d", power-1, got, digits-1)
			}
		}
		if digits < 20 {
			power *= 10
		}
	}
}
