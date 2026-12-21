package dom_test

import (
	"errors"
	"math"
	"testing"

	"github.com/sleepingeight/sj"
	"github.com/sleepingeight/sj/dom"
)

func TestNumberAccessors(t *testing.T) {
	tests := []struct {
		name    string
		num     dom.Number
		i64     int64
		i64OK   bool
		u64     uint64
		u64OK   bool
		f64     float64
		wantErr bool
	}{
		{
			name: "int", num: dom.Number{Kind: dom.NumInt64, I64: -5},
			i64: -5, i64OK: true, u64OK: false, f64: -5, wantErr: true,
		},
		{
			name: "non-negative int", num: dom.Number{Kind: dom.NumInt64, I64: 5},
			i64: 5, i64OK: true, u64: 5, u64OK: true, f64: 5,
		},
		{
			name: "uint", num: dom.Number{Kind: dom.NumUint64, U64: math.MaxUint64},
			i64OK: false, u64: math.MaxUint64, u64OK: true, f64: float64(math.MaxUint64),
			wantErr: true,
		},
		{
			name: "small uint", num: dom.Number{Kind: dom.NumUint64, U64: 7},
			i64: 7, i64OK: true, u64: 7, u64OK: true, f64: 7,
		},
		{
			name: "float", num: dom.Number{Kind: dom.NumFloat64, F64: 2.5},
			i64OK: false, u64OK: false, f64: 2.5, wantErr: true,
		},
		{
			name: "integral float", num: dom.Number{Kind: dom.NumFloat64, F64: 3},
			i64: 3, i64OK: true, u64: 3, u64OK: true, f64: 3,
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			i64, err := tt.num.Int64()
			if tt.i64OK != (err == nil) || (err == nil && i64 != tt.i64) {
				t.Fatalf("Int64 = %d, %v; want %d ok=%v", i64, err, tt.i64, tt.i64OK)
			}
			if err != nil && !errors.Is(err, sj.ErrTypeMismatch) {
				t.Fatalf("Int64 error = %v, want ErrTypeMismatch", err)
			}
			if err != nil {
				if _, ok := errors.AsType[*sj.Error](err); !ok {
					t.Fatalf("Int64 error type = %T, want *sj.Error", err)
				}
			}
			u64, err := tt.num.Uint64()
			if tt.u64OK != (err == nil) || (err == nil && u64 != tt.u64) {
				t.Fatalf("Uint64 = %d, %v; want %d ok=%v", u64, err, tt.u64, tt.u64OK)
			}
			if err != nil && !errors.Is(err, sj.ErrTypeMismatch) {
				t.Fatalf("Uint64 error = %v, want ErrTypeMismatch", err)
			}
			if got := tt.num.Float64(); got != tt.f64 {
				t.Fatalf("Float64 = %v, want %v", got, tt.f64)
			}
			if got, want := tt.num.IsFloat(), tt.num.Kind == dom.NumFloat64; got != want {
				t.Fatalf("IsFloat = %v, want %v", got, want)
			}
		})
	}
	if dom.NumInt64 != 0 || dom.NumUint64 != 1 || dom.NumFloat64 != 2 || dom.NumBigInt != 3 {
		t.Fatal("number kind constants changed order")
	}
}
