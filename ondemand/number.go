package ondemand

import (
	"math"

	"github.com/sleepingeight/sj/internal/number"
	"github.com/sleepingeight/sj/internal/sjerr"
)

// NumKind distinguishes the number representations stored in Number.
type NumKind uint8

// Number kinds identify the representation stored in Number.
const (
	// NumInt64 stores a signed 64-bit integer in I64.
	NumInt64 NumKind = iota
	// NumUint64 stores an unsigned 64-bit integer in U64.
	NumUint64
	// NumFloat64 stores a binary64 value in F64.
	NumFloat64
	// NumBigInt marks an out-of-range integer. Number carries no value for it.
	NumBigInt
)

// Number is a parsed JSON number. Kind selects which value field is valid.
type Number struct {
	// Kind identifies which value field is populated.
	Kind NumKind
	// I64 is valid when Kind is NumInt64.
	I64 int64
	// U64 is valid when Kind is NumUint64.
	U64 uint64
	// F64 is valid when Kind is NumFloat64.
	F64 float64
}

func numberFromInternal(n number.Number) Number {
	return Number{Kind: NumKind(n.Kind), I64: n.I64, U64: n.U64, F64: n.F64}
}

// Int64 returns the value if it fits in int64. It does not allocate.
func (n Number) Int64() (int64, error) {
	switch n.Kind {
	case NumInt64:
		return n.I64, nil
	case NumUint64:
		if n.U64 <= math.MaxInt64 {
			return int64(n.U64), nil
		}
	case NumFloat64:
		if n.F64 == math.Trunc(n.F64) && n.F64 >= -9223372036854775808.0 &&
			n.F64 < 9223372036854775912.0 {
			return int64(n.F64), nil
		}
	}
	return 0, staticError(sjerr.CodeIncorrectType)
}

// Uint64 returns the value if it fits in uint64. It does not allocate.
func (n Number) Uint64() (uint64, error) {
	switch n.Kind {
	case NumUint64:
		return n.U64, nil
	case NumInt64:
		if n.I64 >= 0 {
			return uint64(n.I64), nil
		}
	case NumFloat64:
		if n.F64 == math.Trunc(n.F64) && n.F64 >= 0 && n.F64 < 18446744073709551616.0 {
			return uint64(n.F64), nil
		}
	}
	return 0, staticError(sjerr.CodeIncorrectType)
}

// Float64 returns the value as float64. Integers convert with the usual
// rounding.
func (n Number) Float64() float64 {
	switch n.Kind {
	case NumInt64:
		return float64(n.I64)
	case NumUint64:
		return float64(n.U64)
	default:
		return n.F64
	}
}

// IsFloat reports whether the number was written with a fraction or exponent,
// or overflowed the integer path.
func (n Number) IsFloat() bool { return n.Kind == NumFloat64 }
