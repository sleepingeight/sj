package number_test

import (
	"testing"

	"github.com/sleepingeight/sj/internal/number"
	"github.com/sleepingeight/sj/internal/sjerr"
)

var (
	_numberSink        number.Number
	_numberEndSink     int
	_numberCodeSink    sjerr.Code
	_numberOffsetSink  int64
	_numberFloatSink   float64
	_numberFloat32Sink float32
	_numberBoolSink    bool
	_numberErrorSink   error
)

func TestNumberParsingAllocations(t *testing.T) {
	intToken := []byte("1234567890")
	floatToken := []byte("1.25e-10")
	odToken := []byte("12345")
	parsedToken := []byte("1.5")
	slowToken := []byte("1.00000000000000011102230246251565404236316680908203125")
	overflowToken := []byte("17.9769313486231580793728971405303415079934132710038e307")
	float32Overflow := []byte("1.5e400")
	neg, w, nsig, trunc, fracDigits, exp := floatTokenState(slowToken, 0, len(slowToken))

	tests := []struct {
		name      string
		run       func()
		wantError bool
	}{
		{
			name: "ScanNumberStatus",
			run: func() {
				_numberEndSink, _numberCodeSink, _numberOffsetSink =
					number.ScanNumberStatus(floatToken, 0, len(floatToken))
			},
		},
		{
			name: "ScanNumber",
			run: func() {
				_numberEndSink, _numberErrorSink = number.ScanNumber(floatToken, 0, len(floatToken))
			},
		},
		{
			name: "ParseNumberValue slow path",
			run: func() {
				_numberSink, _numberErrorSink =
					number.ParseNumberValue(slowToken, 0, len(slowToken))
			},
		},
		{
			name: "ScanIntegerToken",
			run: func() {
				_numberEndSink, _numberSink, _numberBoolSink, _numberErrorSink =
					number.ScanIntegerToken(intToken, 0, len(intToken))
			},
		},
		{
			name: "ParseDOMNumber",
			run: func() {
				_numberEndSink, _numberSink, _numberErrorSink =
					number.ParseDOMNumber(floatToken, 0, len(floatToken))
			},
		},
		{
			name: "ParseDOMNumber slow path",
			run: func() {
				_numberEndSink, _numberSink, _numberErrorSink =
					number.ParseDOMNumber(slowToken, 0, len(slowToken))
			},
		},
		{
			name: "ParseODNumberFast",
			run: func() {
				_numberSink, _numberBoolSink =
					number.ParseODNumberFast(odToken, 0, len(odToken))
			},
		},
		{
			name: "ParseODNumberFast overflow fallback",
			run: func() {
				_numberSink, _numberBoolSink =
					number.ParseODNumberFast(overflowToken, 0, len(overflowToken))
			},
		},
		{
			name: "ParseODFloat64Fast",
			run: func() {
				_numberFloatSink, _numberBoolSink =
					number.ParseODFloat64Fast(floatToken, 0, len(floatToken))
			},
		},
		{
			name: "ParseODFloat64Head",
			run: func() {
				_numberFloatSink, _numberBoolSink =
					number.ParseODFloat64Head(floatToken, len(floatToken), 0, 0)
			},
		},
		{
			name: "ParseODFloat32",
			run: func() {
				_numberFloat32Sink, _numberBoolSink, _numberErrorSink =
					number.ParseODFloat32(odToken, 0, len(odToken))
			},
		},
		{
			name: "ParseODFloat32 overflow",
			run: func() {
				_numberFloat32Sink, _numberBoolSink, _numberErrorSink =
					number.ParseODFloat32(float32Overflow, 0, len(float32Overflow))
			},
			wantError: true,
		},
		{
			name: "ParseODFloat32Head",
			run: func() {
				_numberFloat32Sink, _numberBoolSink =
					number.ParseODFloat32Head(odToken, len(odToken), 0, 0)
			},
		},
		{
			name: "FinishFloatParsed",
			run: func() {
				_numberSink, _numberErrorSink = number.FinishFloatParsed(
					parsedToken, 0, len(parsedToken), false, 15, 2, false, 1, 0,
				)
			},
		},
		{
			name: "FinishFloatParsed slow path",
			run: func() {
				_numberSink, _numberErrorSink = number.FinishFloatParsed(
					slowToken, 0, len(slowToken), neg, w, nsig, trunc, fracDigits, exp,
				)
			},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			_numberErrorSink = nil
			allocs := testing.AllocsPerRun(100, tt.run)
			if allocs != 0 {
				t.Fatalf("%s allocations = %.2f, want 0", tt.name, allocs)
			}
			if (_numberErrorSink != nil) != tt.wantError {
				t.Fatalf("%s error = %v, wantError = %v",
					tt.name, _numberErrorSink, tt.wantError)
			}
		})
	}
}
