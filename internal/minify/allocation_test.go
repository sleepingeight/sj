package minify_test

import (
	"testing"

	"github.com/sleepingeight/sj"
	"github.com/sleepingeight/sj/internal/minify"
)

var (
	_minifiedSink  []byte
	_minifyErrSink error
)

func TestMinifyPreallocatedAllocations(t *testing.T) {
	src := []byte(`{ "alpha" : [ 1, 2, 3 ], "beta" : "string with spaces", ` +
		`"gamma" : { "nested" : true, "empty" : [ ] } }`)
	dst := make([]byte, 0, len(src))

	allocs := testing.AllocsPerRun(100, func() {
		_minifiedSink, _minifyErrSink = minify.Minify(dst[:0], src)
	})
	if allocs != 0 {
		t.Fatalf("Minify allocations = %.2f, want 0", allocs)
	}
	if _minifyErrSink != nil {
		t.Fatalf("Minify error = %v", _minifyErrSink)
	}
	want := `{"alpha":[1,2,3],"beta":"string with spaces","gamma":{"nested":true,"empty":[]}}`
	if string(_minifiedSink) != want {
		t.Fatalf("Minify = %q, want %q", _minifiedSink, want)
	}
}

func TestMinifyUnclosedSmallOffsetAllocations(t *testing.T) {
	src := []byte(`"abc`)
	dst := make([]byte, 0, len(src))

	allocs := testing.AllocsPerRun(100, func() {
		_minifiedSink, _minifyErrSink = minify.Minify(dst[:0], src)
	})
	if allocs != 0 {
		t.Fatalf("Minify unclosed allocations = %.2f, want 0", allocs)
	}
	if sj.CodeOf(_minifyErrSink) != sj.CodeUnclosedString {
		t.Fatalf("Minify unclosed error = %v, want CodeUnclosedString", _minifyErrSink)
	}
	if len(_minifiedSink) != 0 {
		t.Fatalf("Minify unclosed output = %q, want empty", _minifiedSink)
	}
}
