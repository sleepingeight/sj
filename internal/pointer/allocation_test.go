package pointer_test

import (
	"testing"

	"github.com/sleepingeight/sj/internal/pointer"
	"github.com/sleepingeight/sj/internal/sjerr"
)

var (
	_pointerIntSink     int
	_pointerStringSink  string
	_pointerStringsSink []string
	_pointerSegsSink    []pointer.PathSeg
	_pointerBoolSink    bool
	_pointerErrorSink   error
)

func TestPointerAllocations(t *testing.T) {
	var segs [8]pointer.PathSeg
	tests := []struct {
		name      string
		wantAlloc float64
		run       func()
	}{
		{
			name: "ParseArrayIndex success",
			run: func() {
				_pointerIntSink, _pointerErrorSink = pointer.ParseArrayIndex("12345")
			},
		},
		{
			name: "ParseArrayIndex overflow",
			run: func() {
				_pointerIntSink, _pointerErrorSink =
					pointer.ParseArrayIndex("18446744073709551616")
			},
		},
		{
			name: "UnescapePointerSeg plain",
			run: func() {
				_pointerStringSink, _pointerErrorSink = pointer.UnescapePointerSeg("plain")
			},
		},
		{
			name:      "UnescapePointerSeg escaped",
			wantAlloc: 1,
			run: func() {
				_pointerStringSink, _pointerErrorSink = pointer.UnescapePointerSeg("a~1b~0c")
			},
		},
		{
			name:      "SplitPointer plain",
			wantAlloc: 1,
			run: func() {
				_pointerStringsSink, _pointerErrorSink = pointer.SplitPointer("/a/b/c")
			},
		},
		{
			name:      "SplitPointer escaped",
			wantAlloc: 3,
			run: func() {
				_pointerStringsSink, _pointerErrorSink =
					pointer.SplitPointer("/a~1b/c~0d")
			},
		},
		{
			name: "WellFormed",
			run: func() {
				_pointerBoolSink = pointer.WellFormed("/a~0b/c~1d")
			},
		},
		{
			name:      "JSONPathToPointer simple",
			wantAlloc: 1,
			run: func() {
				_pointerStringSink, _pointerErrorSink =
					pointer.JSONPathToPointer("$.a.b[0]")
			},
		},
		{
			name:      "JSONPathToPointer long",
			wantAlloc: 1,
			run: func() {
				_pointerStringSink, _pointerErrorSink = pointer.JSONPathToPointer(
					"$.alpha.beta.gamma.delta.epsilon.zeta.eta.theta",
				)
			},
		},
		{
			name:      "ParsePath unquoted",
			wantAlloc: 1,
			run: func() {
				_pointerSegsSink, _pointerErrorSink = pointer.ParsePath("$.a.b[0]")
			},
		},
		{
			name:      "ParsePath quoted",
			wantAlloc: 1,
			run: func() {
				_pointerSegsSink, _pointerErrorSink = pointer.ParsePath("$['abc']")
			},
		},
		{
			name:      "ParsePath quoted escape",
			wantAlloc: 2,
			run: func() {
				_pointerSegsSink, _pointerErrorSink =
					pointer.ParsePath(`$['a\'b']`)
			},
		},
		{
			name: "ParsePathInto unquoted",
			run: func() {
				_, _, _pointerErrorSink = pointer.ParsePathInto("$.a.b[0]", segs[:])
			},
		},
		{
			name: "ParsePathInto quoted",
			run: func() {
				_, _, _pointerErrorSink = pointer.ParsePathInto("$['abc']", segs[:])
			},
		},
		{
			name:      "ParsePathInto quoted escape",
			wantAlloc: 1,
			run: func() {
				_, _, _pointerErrorSink =
					pointer.ParsePathInto(`$['a\'b']`, segs[:])
			},
		},
		{
			name: "IsMatchingFailure",
			run: func() {
				_pointerBoolSink = pointer.IsMatchingFailure(sjerr.Static(sjerr.CodeNoSuchField))
			},
		},
		{
			name: "WildcardFollows",
			run: func() {
				_pointerBoolSink = pointer.WildcardFollows(segs[:], 0)
			},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			allocs := testing.AllocsPerRun(100, tt.run)
			if allocs != tt.wantAlloc {
				t.Fatalf("%s allocations = %.2f, want %.0f",
					tt.name, allocs, tt.wantAlloc)
			}
		})
	}
}
