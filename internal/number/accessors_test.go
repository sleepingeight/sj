package number_test

import (
	"encoding/binary"
	"math"
	"slices"
	"strconv"
	"strings"
	"testing"

	"github.com/sleepingeight/sj"
	"github.com/sleepingeight/sj/internal/number"
	"github.com/sleepingeight/sj/internal/sjerr"
)

func checkCode(t *testing.T, err error, want sj.Code) {
	t.Helper()
	if got := sj.CodeOf(err); got != want {
		t.Fatalf("error = %v, code %v, want %v", err, got, want)
	}
}

func TestNumberAccessors(t *testing.T) {
	tests := []struct {
		name        string
		num         number.Number
		wantI64     int64
		wantI64Err  sj.Code
		wantU64     uint64
		wantU64Err  sj.Code
		wantFloat64 float64
		wantIsFloat bool
	}{
		{
			name:        "negative int64",
			num:         number.Number{Kind: number.NumInt64, I64: -42},
			wantI64:     -42,
			wantU64Err:  sj.CodeIncorrectType,
			wantFloat64: -42,
		},
		{
			name:        "positive int64 as uint64",
			num:         number.Number{Kind: number.NumInt64, I64: 42},
			wantI64:     42,
			wantU64:     42,
			wantFloat64: 42,
		},
		{
			name:        "uint64 in int64 range",
			num:         number.Number{Kind: number.NumUint64, U64: 42},
			wantI64:     42,
			wantU64:     42,
			wantFloat64: 42,
		},
		{
			name:        "uint64 above int64 max",
			num:         number.Number{Kind: number.NumUint64, U64: math.MaxUint64},
			wantI64Err:  sj.CodeIncorrectType,
			wantU64:     math.MaxUint64,
			wantFloat64: float64(math.MaxUint64),
		},
		{
			name:        "integral float",
			num:         number.Number{Kind: number.NumFloat64, F64: 12},
			wantI64:     12,
			wantU64:     12,
			wantFloat64: 12,
			wantIsFloat: true,
		},
		{
			name:        "fractional float",
			num:         number.Number{Kind: number.NumFloat64, F64: 12.5},
			wantI64Err:  sj.CodeIncorrectType,
			wantU64Err:  sj.CodeIncorrectType,
			wantFloat64: 12.5,
			wantIsFloat: true,
		},
		{
			name:        "negative float",
			num:         number.Number{Kind: number.NumFloat64, F64: -2},
			wantI64:     -2,
			wantU64Err:  sj.CodeIncorrectType,
			wantFloat64: -2,
			wantIsFloat: true,
		},
		{
			name:        "bigint",
			num:         number.Number{Kind: number.NumBigInt},
			wantI64Err:  sj.CodeIncorrectType,
			wantU64Err:  sj.CodeIncorrectType,
			wantFloat64: 0,
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			gotI64, err := tt.num.Int64()
			if tt.wantI64Err != sj.CodeOK {
				checkCode(t, err, tt.wantI64Err)
			} else if err != nil || gotI64 != tt.wantI64 {
				t.Fatalf("Int64() = %d, %v, want %d, nil", gotI64, err, tt.wantI64)
			}

			gotU64, err := tt.num.Uint64()
			if tt.wantU64Err != sj.CodeOK {
				checkCode(t, err, tt.wantU64Err)
			} else if err != nil || gotU64 != tt.wantU64 {
				t.Fatalf("Uint64() = %d, %v, want %d, nil", gotU64, err, tt.wantU64)
			}

			if got := tt.num.Float64(); math.Float64bits(got) != math.Float64bits(tt.wantFloat64) {
				t.Fatalf("Float64() = %v, want %v", got, tt.wantFloat64)
			}
			if got := tt.num.IsFloat(); got != tt.wantIsFloat {
				t.Fatalf("IsFloat() = %v, want %v", got, tt.wantIsFloat)
			}
		})
	}
}

func TestNumberTokenClasses(t *testing.T) {
	terminators := []byte{' ', '\t', '\n', '\r', '[', ']', '{', '}', ',', ':', '"'}
	for value := range 256 {
		c := byte(value)
		wantTerminator := slices.Contains(terminators, c)
		if got := number.NumberTerminators[c]; got != wantTerminator {
			t.Fatalf("NumberTerminators[%#02x] = %v, want %v", c, got, wantTerminator)
		}

		wantStart := c == '-' || (c >= '0' && c <= '9')
		if got := number.ODNumberStartByte[c]; got != wantStart {
			t.Fatalf("ODNumberStartByte[%#02x] = %v, want %v", c, got, wantStart)
		}
	}
}

func TestSWARDigitHelpersExported(t *testing.T) {
	t.Run("Digits8SWAR", func(t *testing.T) {
		tests := []struct {
			digits string
			want   uint64
		}{
			{"1", 1},
			{"12", 12},
			{"123", 123},
			{"1234", 1234},
			{"12345", 12345},
			{"123456", 123456},
			{"1234567", 1234567},
			{"12345678", 12345678},
			{"00000000", 0},
			{"99999999", 99999999},
		}
		for _, tt := range tests {
			var packed [8]byte
			copy(packed[:], tt.digits)
			word := binary.LittleEndian.Uint64(packed[:])
			word <<= 64 - 8*uint(len(tt.digits))
			if got := number.Digits8SWAR(word); got != tt.want {
				t.Fatalf("Digits8SWAR(%q) = %d, want %d", tt.digits, got, tt.want)
			}
		}
	})

	t.Run("MarkNonDigits", func(t *testing.T) {
		for pos := range 8 {
			for value := range 256 {
				var buf [8]byte
				copy(buf[:], "00000000")
				buf[pos] = byte(value)
				word := binary.LittleEndian.Uint64(buf[:])
				marked := number.MarkNonDigits(word)
				if value >= '0' && value <= '9' {
					if marked != 0 {
						t.Fatalf("digit %#02x at %d: MarkNonDigits = %#016x, want 0",
							value, pos, marked)
					}
					continue
				}
				if marked == 0 || (marked>>(uint(pos*8)+7))&1 == 0 {
					t.Fatalf("non-digit %#02x at %d: MarkNonDigits = %#016x lacks lane bit",
						value, pos, marked)
				}
			}
		}
	})
}

func TestScanNumberStatusErrors(t *testing.T) {
	tests := []struct {
		name       string
		input      string
		start      int
		wantEnd    int
		wantCode   sj.Code
		wantOffset int64
	}{
		{name: "empty", input: "", start: 0, wantEnd: 0, wantCode: sj.CodeNumber},
		{name: "empty at offset", input: "   ", start: 3, wantEnd: 3,
			wantCode: sj.CodeNumber, wantOffset: 3},
		{name: "minus", input: "-", start: 0, wantEnd: 1, wantCode: sj.CodeNumber},
		{name: "leading zero", input: "01", start: 0, wantEnd: 1,
			wantCode: sj.CodeNumber},
		{name: "missing fraction", input: "1.", start: 0, wantEnd: 2,
			wantCode: sj.CodeNumber},
		{name: "missing exponent", input: "1e", start: 0, wantEnd: 2,
			wantCode: sj.CodeNumber},
		{name: "missing exponent digits", input: "1e+", start: 0, wantEnd: 3,
			wantCode: sj.CodeNumber},
		{name: "non-terminator suffix at offset", input: "   12x", start: 3,
			wantEnd: 5, wantCode: sj.CodeNumber, wantOffset: 3},
		{name: "valid", input: "-12.5e+3 ", start: 0, wantEnd: 8,
			wantCode: sj.CodeOK, wantOffset: -1},
		{name: "valid at offset", input: "   -12.5e+3 ", start: 3,
			wantEnd: 11, wantCode: sj.CodeOK, wantOffset: -1},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			b := []byte(tt.input)
			end, code, offset := number.ScanNumberStatus(b, tt.start, len(b))
			if end != tt.wantEnd || code != sjerr.Code(tt.wantCode) ||
				offset != tt.wantOffset {
				t.Fatalf("ScanNumberStatus(%q, %d) = %d, %v, %d, want %d, %v, %d",
					tt.input, tt.start, end, code, offset,
					tt.wantEnd, tt.wantCode, tt.wantOffset)
			}

			end2, err := number.ScanNumber(b, tt.start, len(b))
			if end2 != tt.wantEnd || sj.CodeOf(err) != tt.wantCode {
				t.Fatalf("ScanNumber(%q, %d) = %d, %v, want %d, %v",
					tt.input, tt.start, end2, err, tt.wantEnd, tt.wantCode)
			}
		})
	}
}

func TestDecimalDigitTailLengths(t *testing.T) {
	digitPattern := strings.Repeat("1234567890", 3)
	fastHits := 0
	fast64Hits := 0
	for fracLen := 1; fracLen <= 22; fracLen++ {
		frac := digitPattern[:fracLen]
		for _, intPart := range []string{"1", "1234", "12345678"} {
			tok := intPart + "." + frac
			b := []byte(tok)
			want, err := strconv.ParseFloat(tok, 64)
			if err != nil {
				t.Fatalf("ParseFloat(%q) error = %v", tok, err)
			}

			got, err := number.ParseNumberValue(b, 0, len(b))
			if err != nil || got.Kind != number.NumFloat64 ||
				math.Float64bits(got.F64) != math.Float64bits(want) {
				t.Fatalf("ParseNumberValue(%q) = %+v, %v, want %v", tok, got, err, want)
			}

			buf := []byte(tok + " ")
			_, domNum, err := number.ParseDOMNumber(buf, 0, len(buf))
			if err != nil || domNum.Kind != number.NumFloat64 ||
				math.Float64bits(domNum.F64) != math.Float64bits(want) {
				t.Fatalf("ParseDOMNumber(%q) = %+v, %v, want %v", tok, domNum, err, want)
			}

			fastNum, fastOK := number.ParseODNumberFast(buf, 0, len(buf))
			if fastOK {
				fastHits++
				if !sameNumber(fastNum, domNum) {
					t.Fatalf("ParseODNumberFast(%q) = %+v, want %+v", tok, fastNum, domNum)
				}
			} else if intPart == "1" && fracLen <= 18 {
				t.Fatalf("ParseODNumberFast(%q) unexpectedly fell back", tok)
			}
			fast, fastOK := number.ParseODFloat64Fast(buf, 0, len(buf))
			if fastOK {
				fast64Hits++
				if math.Float64bits(fast) != math.Float64bits(want) {
					t.Fatalf("ParseODFloat64Fast(%q) = %v, want %v", tok, fast, want)
				}
			} else if intPart == "1" && fracLen <= 18 {
				t.Fatalf("ParseODFloat64Fast(%q) unexpectedly fell back", tok)
			}
		}
	}
	if fastHits == 0 || fast64Hits == 0 {
		t.Fatal("digit tail test did not exercise fast paths")
	}
	for intLen := 1; intLen <= 21; intLen++ {
		tok := strings.Repeat("7", intLen)
		b := []byte(tok + " ")
		end, num, err := number.ParseDOMNumber(b, 0, len(b))
		want, parseErr := strconv.ParseUint(tok, 10, 64)
		if parseErr != nil {
			if sj.CodeOf(err) != sj.CodeBigint {
				t.Fatalf("ParseDOMNumber(%q) error = %v, want CodeBigint", tok, err)
			}
			continue
		}
		if want <= math.MaxInt64 {
			if err != nil || num.Kind != number.NumInt64 || num.I64 != int64(want) {
				t.Fatalf("ParseDOMNumber(%q) = %+v, %v, want %d", tok, num, err, want)
			}
		} else if err != nil || num.Kind != number.NumUint64 || num.U64 != want {
			t.Fatalf("ParseDOMNumber(%q) = %+v, %v, want %d", tok, num, err, want)
		}
		if end != intLen {
			t.Fatalf("ParseDOMNumber(%q) end = %d, want %d", tok, end, intLen)
		}
	}
}
