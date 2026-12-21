package sj_test

import (
	"bytes"
	"errors"
	"testing"

	"github.com/sleepingeight/sj"
)

func TestMinify(t *testing.T) {
	tests := []struct {
		name string
		in   string
		want string
	}{
		{name: "object", in: ` { "a" : [ 1 , "x y" ] } `, want: `{"a":[1,"x y"]}`},
		{name: "whitespace only", in: " \t\n\r ", want: ""},
		{name: "no grammar validation", in: "[ 1, 2", want: "[1,2"},
		{name: "escaped whitespace outside", in: `\ x`, want: `\x`},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, err := sj.MinifyString([]byte(tt.in))
			if err != nil {
				t.Fatalf("MinifyString(%q) error = %v", tt.in, err)
			}
			if string(got) != tt.want {
				t.Errorf("MinifyString(%q) = %q, want %q", tt.in, got, tt.want)
			}
		})
	}
}

func TestMinifyReusesDestination(t *testing.T) {
	src := []byte(" 1 2 ")
	original := bytes.Clone(src)
	dst := make([]byte, 8, 64)
	copy(dst, "stale...")
	backing := &dst[0]

	out, err := sj.Minify(dst, src)
	if err != nil {
		t.Fatalf("Minify error = %v", err)
	}
	if got, want := string(out), "12"; got != want {
		t.Fatalf("Minify = %q, want %q", got, want)
	}
	if &out[0] != backing || cap(out) != cap(dst) {
		t.Fatal("Minify did not reuse destination backing array and capacity")
	}
	if !bytes.Equal(src, original) {
		t.Fatalf("Minify modified src: %q", src)
	}

	out, err = sj.Minify(dst, []byte(`"ab`))
	if err == nil || sj.CodeOf(err) != sj.CodeUnclosedString {
		t.Fatalf("Minify unclosed with dst error = %v", err)
	}
	if len(out) != 0 {
		t.Fatalf("Minify unclosed with dst = %q, want empty", out)
	}
}

func TestMinifyUnclosedString(t *testing.T) {
	for _, tt := range []struct {
		name string
		in   string
	}{
		{name: "small offset", in: `"abc`},
		{name: "large offset", in: string(bytes.Repeat([]byte(" "), 80)) + `"abc`},
	} {
		t.Run(tt.name, func(t *testing.T) {
			out, err := sj.MinifyString([]byte(tt.in))
			if err == nil {
				t.Fatal("MinifyString succeeded on unclosed string")
			}
			if len(out) != 0 {
				t.Fatalf("MinifyString returned %q on error, want empty", out)
			}
			if sj.CodeOf(err) != sj.CodeUnclosedString {
				t.Fatalf("CodeOf(%v) = %v, want CodeUnclosedString", err, sj.CodeOf(err))
			}
			if !errors.Is(err, sj.ErrUnclosedString) {
				t.Fatalf("error %v does not match ErrUnclosedString", err)
			}
			got, ok := errors.AsType[*sj.Error](err)
			if !ok || got.Code != sj.CodeUnclosedString || got.Offset != int64(len(tt.in)) {
				t.Fatalf("error = %#v, want *sj.Error with offset %d", got, len(tt.in))
			}
		})
	}
}

var (
	_minifySink    []byte
	_minifyErrSink error
)

func TestMinifyPreallocatedAllocations(t *testing.T) {
	src := []byte(`{ "a" : [ 1 , 2 ] }`)
	dst := make([]byte, 0, len(src))
	allocs := testing.AllocsPerRun(100, func() {
		_minifySink, _minifyErrSink = sj.Minify(dst, src)
	})
	if allocs != 0 {
		t.Fatalf("Minify allocations = %.2f, want 0", allocs)
	}
	if _minifyErrSink != nil {
		t.Fatalf("Minify error = %v", _minifyErrSink)
	}
	if got, want := string(_minifySink), `{"a":[1,2]}`; got != want {
		t.Fatalf("Minify = %q, want %q", got, want)
	}

	unclosed := []byte(`"abc`)
	allocs = testing.AllocsPerRun(100, func() {
		_minifySink, _minifyErrSink = sj.Minify(dst, unclosed)
	})
	if allocs != 0 {
		t.Fatalf("Minify small unclosed allocations = %.2f, want 0", allocs)
	}
	if sj.CodeOf(_minifyErrSink) != sj.CodeUnclosedString || len(_minifySink) != 0 {
		t.Fatalf("Minify small unclosed = (%q, %v)", _minifySink, _minifyErrSink)
	}
}
