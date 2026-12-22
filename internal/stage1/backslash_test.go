package stage1_test

import (
	"bytes"
	"errors"
	"slices"
	"testing"

	"github.com/sleepingeight/sj"
	"github.com/sleepingeight/sj/internal/sjerr"
	"github.com/sleepingeight/sj/internal/stage1"
)

func TestScanIndexesWithBackslashSawOnErrorCapacityIndependent(t *testing.T) {
	longBefore := bytes.Repeat([]byte(" "), 128)
	longBefore[10] = 0x01
	longBefore[100] = '\\'

	longAfter := bytes.Repeat([]byte(" "), 128)
	longAfter[10] = '\\'
	longAfter[20] = 0x01

	cases := []struct {
		name       string
		input      []byte
		wantSaw    bool
		wantCode   sj.Code
		wantOffset int64
	}{
		{
			name:       "control before backslash inline",
			input:      []byte{'"', 0x01, '\\', '"'},
			wantSaw:    false,
			wantCode:   sj.CodeUnescapedChars,
			wantOffset: 1,
		},
		{
			name:       "backslash before control inline",
			input:      []byte{'"', '\\', 0x01, '"'},
			wantSaw:    true,
			wantCode:   sj.CodeUnescapedChars,
			wantOffset: 2,
		},
		{
			name:       "outside backslash before control inline",
			input:      []byte{'[', '1', '\\', 0x01, ']'},
			wantSaw:    true,
			wantCode:   sj.CodeTape,
			wantOffset: 3,
		},
		{
			name:       "outside control before backslash inline",
			input:      []byte{'[', 0x01, '\\', ']'},
			wantSaw:    false,
			wantCode:   sj.CodeTape,
			wantOffset: 1,
		},
		{
			name:       "control before later block backslash",
			input:      longBefore,
			wantSaw:    false,
			wantCode:   sj.CodeTape,
			wantOffset: 10,
		},
		{
			name:       "backslash before later control",
			input:      longAfter,
			wantSaw:    true,
			wantCode:   sj.CodeTape,
			wantOffset: 20,
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			var firstIdx []uint32
			for _, capacity := range []int{0, 64, 512, len(tc.input)*2 + 128} {
				scratch := make([]uint32, 0, capacity)
				idx, saw, err := stage1.ScanIndexesWithBackslash(
					tc.input,
					len(tc.input),
					scratch,
				)
				if saw != tc.wantSaw {
					t.Fatalf("cap %d: sawBackslash = %v, want %v",
						capacity, saw, tc.wantSaw)
				}
				if sj.CodeOf(err) != tc.wantCode {
					t.Fatalf("cap %d: code = %v, want %v",
						capacity, sj.CodeOf(err), tc.wantCode)
				}
				typed, ok := errors.AsType[*sjerr.Error](err)
				if !ok || typed.Offset != tc.wantOffset {
					t.Fatalf("cap %d: err = %v, want offset %d",
						capacity, err, tc.wantOffset)
				}
				if capacity == 0 {
					firstIdx = idx
				} else if !slices.Equal(idx, firstIdx) {
					t.Fatalf("cap %d: indexes = %v, want %v",
						capacity, idx, firstIdx)
				}
			}
		})
	}
}
