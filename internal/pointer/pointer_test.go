package pointer_test

import (
	"errors"
	"slices"
	"strings"
	"testing"

	"github.com/sleepingeight/sj"
	"github.com/sleepingeight/sj/internal/pointer"
	"github.com/sleepingeight/sj/internal/sjerr"
)

func checkPointerError(t *testing.T, err error, want sj.Code) {
	t.Helper()
	if got := sj.CodeOf(err); got != want {
		t.Fatalf("error = %v, code %v, want %v", err, got, want)
	}
}

func TestJSONPathToPointer(t *testing.T) {
	valid := []struct {
		path string
		want string
	}{
		{path: "$", want: ""},
		{path: "$.a", want: "/a"},
		{path: "$.a.b[0]", want: "/a/b/0"},
		{path: ".a[0]", want: "/a/0"},
		{path: "[0]", want: "/0"},
		{path: "$[a][b]", want: "/a/b"},
		{path: "$.a~b", want: "/a~0b"},
		{path: "$['a/b']", want: "/a~1b"},
		{path: `$["a~b"]`, want: "/a~0b"},
		{path: "$.a['x/y'].z", want: "/a/x~1y/z"},
		{path: "$[]", want: "/"},
		{path: "$.", want: "/"},
	}
	for _, tt := range valid {
		t.Run(tt.path, func(t *testing.T) {
			got, err := pointer.JSONPathToPointer(tt.path)
			if err != nil || got != tt.want {
				t.Fatalf("JSONPathToPointer(%q) = %q, %v, want %q",
					tt.path, got, err, tt.want)
			}
		})
	}

	for _, path := range []string{"", "x", "$x", "$2", "$[", "$['a'", "$['a'x", "$.a["} {
		t.Run("invalid_"+path, func(t *testing.T) {
			_, err := pointer.JSONPathToPointer(path)
			checkPointerError(t, err, sj.CodeInvalidJSONPointer)
		})
	}
}

func TestParsePath(t *testing.T) {
	valid := []struct {
		path string
		want []pointer.PathSeg
	}{
		{
			path: "$",
		},
		{
			path: "$.a.b[0]",
			want: []pointer.PathSeg{
				{Key: "a"},
				{Key: "b"},
				{Key: "0", Index: 0, IsIndex: true},
			},
		},
		{
			path: "$.arr.2",
			want: []pointer.PathSeg{
				{Key: "arr"},
				{Key: "2", PointerStep: true},
			},
		},
		{
			path: "$[a][b]",
			want: []pointer.PathSeg{
				{Key: "a", PointerStep: true},
				{Key: "b", PointerStep: true},
			},
		},
		{
			path: "$['a/b']",
			want: []pointer.PathSeg{{Key: "a/b"}},
		},
		{
			path: `$["a\"b"]`,
			want: []pointer.PathSeg{{Key: `a"b`}},
		},
		{
			path: "$.*",
			want: []pointer.PathSeg{{Wildcard: true}},
		},
		{
			path: "$[*]",
			want: []pointer.PathSeg{{Wildcard: true}},
		},
		{
			path: "$[12]",
			want: []pointer.PathSeg{{Key: "12", Index: 12, IsIndex: true}},
		},
	}
	for _, tt := range valid {
		t.Run(tt.path, func(t *testing.T) {
			got, err := pointer.ParsePath(tt.path)
			if err != nil {
				t.Fatalf("ParsePath(%q) error = %v", tt.path, err)
			}
			if !slices.Equal(got, tt.want) {
				t.Fatalf("ParsePath(%q) = %+v, want %+v", tt.path, got, tt.want)
			}
		})
	}

	longPath := "$" + strings.Repeat(".a", 20)
	segs, err := pointer.ParsePath(longPath)
	if err != nil {
		t.Fatalf("ParsePath(long) error = %v", err)
	}
	if len(segs) != 20 {
		t.Fatalf("ParsePath(long) length = %d, want 20", len(segs))
	}
	var small [8]pointer.PathSeg
	n, overflow, err := pointer.ParsePathInto(longPath, small[:])
	if err != nil || !overflow || n != len(small) {
		t.Fatalf("ParsePathInto(long) = %d, %v, %v; want 8, true, nil",
			n, overflow, err)
	}
	n, overflow, err = pointer.ParsePathInto("$.a", nil)
	if err != nil || !overflow || n != 0 {
		t.Fatalf("ParsePathInto(nil) = %d, %v, %v; want 0, true, nil",
			n, overflow, err)
	}
	if segs, err := pointer.ParsePath(longPath + "."); err != nil ||
		len(segs) != 21 || segs[20].Key != "" {
		t.Fatalf("ParsePath(long + empty key) = %d, %v; want 21 segments", len(segs), err)
	}

	for _, path := range []string{
		"", "x", "$[", "$.a[", "$[0",
		"$['a'", `$["a"`, "$['a'x", "$.a['x'",
	} {
		t.Run("invalid_"+path, func(t *testing.T) {
			_, err := pointer.ParsePath(path)
			checkPointerError(t, err, sj.CodeInvalidJSONPointer)
		})
	}
}

func TestJSONPointerHelpers(t *testing.T) {
	t.Run("ParseArrayIndex", func(t *testing.T) {
		for _, tt := range []struct {
			segment string
			want    int
		}{
			{segment: "0", want: 0},
			{segment: "1", want: 1},
			{segment: "12345", want: 12345},
		} {
			got, err := pointer.ParseArrayIndex(tt.segment)
			if err != nil || got != tt.want {
				t.Fatalf("ParseArrayIndex(%q) = %d, %v, want %d",
					tt.segment, got, err, tt.want)
			}
		}
		for _, segment := range []string{"", "01", "-1", "a", "1a", "+1"} {
			_, err := pointer.ParseArrayIndex(segment)
			checkPointerError(t, err, sj.CodeInvalidJSONPointer)
		}
		_, err := pointer.ParseArrayIndex("18446744073709551616")
		checkPointerError(t, err, sj.CodeIndexOutOfBounds)
	})

	t.Run("UnescapePointerSeg", func(t *testing.T) {
		for _, tt := range []struct {
			segment string
			want    string
		}{
			{segment: "plain", want: "plain"},
			{segment: "a~1b", want: "a/b"},
			{segment: "m~0n", want: "m~n"},
			{segment: "~01", want: "~1"},
		} {
			got, err := pointer.UnescapePointerSeg(tt.segment)
			if err != nil || got != tt.want {
				t.Fatalf("UnescapePointerSeg(%q) = %q, %v, want %q",
					tt.segment, got, err, tt.want)
			}
		}
		for _, segment := range []string{"~", "a~", "a~2b"} {
			_, err := pointer.UnescapePointerSeg(segment)
			checkPointerError(t, err, sj.CodeInvalidJSONPointer)
		}
	})

	t.Run("SplitPointer", func(t *testing.T) {
		for _, tt := range []struct {
			pointer string
			want    []string
		}{
			{pointer: ""},
			{pointer: "/", want: []string{""}},
			{pointer: "/a~1b/m~0n", want: []string{"a/b", "m~n"}},
			{pointer: "/~01", want: []string{"~1"}},
		} {
			got, err := pointer.SplitPointer(tt.pointer)
			if err != nil || !slices.Equal(got, tt.want) {
				t.Fatalf("SplitPointer(%q) = %v, %v, want %v",
					tt.pointer, got, err, tt.want)
			}
		}
		for _, ptr := range []string{"relative", "/a~2b"} {
			_, err := pointer.SplitPointer(ptr)
			checkPointerError(t, err, sj.CodeInvalidJSONPointer)
		}
	})

	t.Run("WellFormed", func(t *testing.T) {
		for _, ptr := range []string{"", "/", "/a", "/a~0b/~1c", "/a~0~0"} {
			if !pointer.WellFormed(ptr) {
				t.Errorf("WellFormed(%q) = false, want true", ptr)
			}
		}
		for _, ptr := range []string{"a", "/a~", "/a~2b", "/a~~0", "/a~0~"} {
			if pointer.WellFormed(ptr) {
				t.Errorf("WellFormed(%q) = true, want false", ptr)
			}
		}
	})
}

func TestMatchingFailureAndWildcardFollows(t *testing.T) {
	for _, code := range []sjerr.Code{
		sjerr.CodeNoSuchField,
		sjerr.CodeIndexOutOfBounds,
		sjerr.CodeIncorrectType,
		sjerr.CodeInvalidJSONPointer,
	} {
		if !pointer.IsMatchingFailure(sjerr.Static(code)) {
			t.Errorf("IsMatchingFailure(%v) = false, want true", code)
		}
	}
	for _, err := range []error{nil, sjerr.Static(sjerr.CodeNumber), errors.New("plain")} {
		if pointer.IsMatchingFailure(err) {
			t.Errorf("IsMatchingFailure(%v) = true, want false", err)
		}
	}

	segs := []pointer.PathSeg{{Key: "a"}, {Wildcard: true}, {Key: "b"}}
	if !pointer.WildcardFollows(segs, 0) || !pointer.WildcardFollows(segs, 1) {
		t.Fatal("WildcardFollows missed wildcard")
	}
	if pointer.WildcardFollows(segs, 2) {
		t.Fatal("WildcardFollows found wildcard after end")
	}
}
