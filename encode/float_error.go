package encode

import (
	"math"
	"strconv"
)

// NonFiniteFloatError reports a NaN or an infinite float value. JSON cannot
// represent this value. The json facade converts the error into an
// encoding/json.UnsupportedValueError.
type NonFiniteFloatError struct {
	f    float64
	bits int
}

// Value returns the non-finite value and its bit size, 32 or 64.
func (e *NonFiniteFloatError) Value() (float64, int) { return e.f, e.bits }

// Error returns the message encoding/json uses for an unsupported value.
func (e *NonFiniteFloatError) Error() string {
	return "json: unsupported value: " + strconv.FormatFloat(e.f, 'g', -1, e.bits)
}

// nonFiniteFloat64 reports whether v is NaN or an infinity.
func nonFiniteFloat64(v float64) bool {
	return math.Float64bits(v)&0x7ff0000000000000 == 0x7ff0000000000000
}

// nonFiniteFloat32 reports whether v is NaN or an infinity.
func nonFiniteFloat32(v float32) bool {
	return math.Float32bits(v)&0x7f800000 == 0x7f800000
}

// float64Error returns the error for a non-finite float64.
func float64Error(v float64) *NonFiniteFloatError {
	return &NonFiniteFloatError{f: v, bits: 64}
}

// float32Error returns the error for a non-finite float32.
func float32Error(v float32) *NonFiniteFloatError {
	return &NonFiniteFloatError{f: float64(v), bits: 32}
}
