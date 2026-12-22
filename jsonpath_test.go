package sj_test

import (
	"errors"
	"testing"

	"github.com/sleepingeight/sj"
)

func TestJSONPathToPointerConversion(t *testing.T) {
	ok := map[string]string{
		"$":            "",
		"$.a":          "/a",
		"$.a.b[0]":     "/a/b/0",
		".a[0]":        "/a/0",
		"[0]":          "/0",
		"$[a][b]":      "/a/b",
		"$.a~b":        "/a~0b",
		"$['a/b']":     "/a~1b",
		`$["a~b"]`:     "/a~0b",
		"$.a['x/y'].z": "/a/x~1y/z",
		"$[]":          "/",
		"$.":           "/",
	}
	for in, want := range ok {
		got, err := sj.JSONPathToPointer(in)
		if err != nil || got != want {
			t.Errorf("JSONPathToPointer(%q) = %q, %v; want %q", in, got, err, want)
		}
	}
	for _, in := range []string{"", "x", "$x", "$2", "$[", "$['a'", "$['a'x", "$.a["} {
		_, err := sj.JSONPathToPointer(in)
		if sj.CodeOf(err) != sj.CodeInvalidJSONPointer || !errors.Is(err, sj.ErrInvalidPointer) {
			t.Errorf("JSONPathToPointer(%q) err=%v, want invalid JSON pointer", in, err)
		}
		e, ok := errors.AsType[*sj.Error](err)
		if !ok || e.Offset != -1 {
			t.Errorf("JSONPathToPointer(%q) error=%v, want offset -1", in, err)
		}
	}
}
