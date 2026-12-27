package number_test

import (
	"math"
	"testing"

	"github.com/sleepingeight/sj/internal/number"
)

var (
	_formattedBytesSink []byte
)

func TestNumberFormattingAllocations(t *testing.T) {
	dst := make([]byte, 0, 64)
	intToken := int64(-1234567890)
	uintToken := uint64(18446744073709551615)
	floatToken := 123456.789
	float32Token := float32(12345.678)

	tests := []struct {
		name string
		run  func()
	}{
		{
			name: "AppendIntDecimal",
			run:  func() { _formattedBytesSink = number.AppendIntDecimal(dst[:0], intToken) },
		},
		{
			name: "AppendUintDecimal",
			run:  func() { _formattedBytesSink = number.AppendUintDecimal(dst[:0], uintToken) },
		},
		{
			name: "AppendFloat64Decimal",
			run:  func() { _formattedBytesSink = number.AppendFloat64Decimal(dst[:0], floatToken) },
		},
		{
			name: "AppendFloat32Decimal",
			run: func() {
				_formattedBytesSink = number.AppendFloat32Decimal(dst[:0], float32Token)
			},
		},
		{
			name: "AppendFloat64Decimal NaN",
			run: func() {
				_formattedBytesSink = number.AppendFloat64Decimal(dst[:0], math.NaN())
			},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			allocs := testing.AllocsPerRun(100, tt.run)
			if allocs != 0 {
				t.Fatalf("%s allocations = %.2f, want 0", tt.name, allocs)
			}
		})
	}
}

func TestNumberFormattingPrefixedExactSlack(t *testing.T) {
	prefix := []byte("pre")
	tests := []struct {
		name  string
		slack int
		run   func(dst []byte)
	}{
		{
			name:  "AppendIntDecimal",
			slack: 25,
			run: func(dst []byte) {
				_formattedBytesSink = number.AppendIntDecimal(dst, -1234567890)
			},
		},
		{
			name:  "AppendUintDecimal",
			slack: 24,
			run: func(dst []byte) {
				_formattedBytesSink = number.AppendUintDecimal(dst, 18446744073709551615)
			},
		},
		{
			name:  "AppendFloat64Decimal",
			slack: number.FloatWriteSlack,
			run: func(dst []byte) {
				_formattedBytesSink = number.AppendFloat64Decimal(dst, 123456.789)
			},
		},
		{
			name:  "AppendFloat32Decimal",
			slack: number.FloatWriteSlack,
			run: func(dst []byte) {
				_formattedBytesSink = number.AppendFloat32Decimal(dst, 12345.678)
			},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			buf := make([]byte, len(prefix), len(prefix)+tt.slack)
			copy(buf, prefix)
			dst := buf[:len(prefix)]
			allocs := testing.AllocsPerRun(100, func() { tt.run(dst) })
			if allocs != 0 {
				t.Fatalf("%s allocations = %.2f, want 0", tt.name, allocs)
			}
			if string(buf[:len(prefix)]) != string(prefix) {
				t.Fatalf("%s changed destination prefix to %q", tt.name, buf[:len(prefix)])
			}
		})
	}
}
