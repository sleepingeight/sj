package dom

import (
	"errors"
	"strings"
	"testing"

	"github.com/sleepingeight/sj"
)

func domValueString(t *testing.T, el Element) string {
	t.Helper()
	if el.doc == nil {
		t.Fatal("zero element")
	}
	s, _ := tinyValueString(t, el.doc, el.pos)
	return s
}

func TestDOMPointerEdges(t *testing.T) {
	const json = `{"":{"empty":true},"a/b":1,"m~n":2,"~1":3,"arr":[0,{"x":4}],"zero":["z"]}`
	root, err := buildDOM(t, json)
	if err != nil {
		t.Fatal(err)
	}
	success := []struct {
		pointer string
		want    string
	}{
		{"", json},
		{"/", `{"empty":true}`},
		{"/a~1b", "1"},
		{"/m~0n", "2"},
		{"/~01", "3"},
		{"/arr/1/x", "4"},
		{"/zero/0", `"z"`},
	}
	for _, tc := range success {
		t.Run("success_"+tc.pointer, func(t *testing.T) {
			got, err := root.AtPointer(tc.pointer)
			if err != nil {
				t.Fatal(err)
			}
			if s := domValueString(t, got); s != tc.want {
				t.Fatalf("AtPointer(%q) = %s, want %s", tc.pointer, s, tc.want)
			}
		})
	}

	invalid := []string{"relative", "/a~", "/a~2b", "/arr/01", "/arr/", "/arr/-"}
	for _, pointer := range invalid {
		t.Run("invalid_"+pointer, func(t *testing.T) {
			_, err := root.AtPointer(pointer)
			if err == nil {
				t.Fatal("AtPointer succeeded")
			}
			want := sj.CodeInvalidJSONPointer
			if pointer == "/arr/-" {
				want = sj.CodeIndexOutOfBounds
			}
			if !builderErrorIs(err, want, -1) {
				t.Fatalf("AtPointer(%q) error = %v, want code %v", pointer, err, want)
			}
		})
	}
	for _, pointer := range []string{"/arr/18446744073709551616", "/arr/9"} {
		_, err := root.AtPointer(pointer)
		if !builderErrorIs(err, sj.CodeIndexOutOfBounds, -1) {
			t.Fatalf("AtPointer(%q) error = %v", pointer, err)
		}
	}
	scalar, err := buildDOM(t, "1")
	if err != nil {
		t.Fatal(err)
	}
	for _, pointer := range []string{"/child", "/child/grandchild"} {
		_, err := scalar.AtPointer(pointer)
		if !builderErrorIs(err, sj.CodeNoSuchField, -1) {
			t.Fatalf("scalar AtPointer(%q) error = %v", pointer, err)
		}
	}
	if _, err := scalar.AtPointer(
		"/bad~2escape",
	); !builderErrorIs(
		err,
		sj.CodeInvalidJSONPointer,
		-1,
	) {
		t.Fatalf("malformed pointer on scalar error = %v", err)
	}
}

func TestDOMObjectArrayPointerAndPath(t *testing.T) {
	root, err := buildDOM(t, `{"a/b":{"x":2},"m~n":{"y":3},"items":[{"v":1},{"v":2}]}`)
	if err != nil {
		t.Fatal(err)
	}
	object, err := root.Object()
	if err != nil {
		t.Fatal(err)
	}
	arrayEl, err := root.Get("items")
	if err != nil {
		t.Fatal(err)
	}
	array, err := arrayEl.Array()
	if err != nil {
		t.Fatal(err)
	}
	tests := []struct {
		name string
		get  func(string) (Element, error)
		path string
		want string
	}{
		{"object pointer", object.AtPointer, "/a~1b/x", "2"},
		{"object path", object.AtPath, "$.items[0].v", "1"},
		{"array pointer", array.AtPointer, "/1/v", "2"},
		{"array path", array.AtPath, "$[0].v", "1"},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			got, err := tc.get(tc.path)
			if err != nil {
				t.Fatal(err)
			}
			if s := domValueString(t, got); s != tc.want {
				t.Fatalf("%s = %s, want %s", tc.path, s, tc.want)
			}
		})
	}
	if got, err := object.AtPointer(""); err != nil || !got.Equal(root) {
		t.Fatalf("empty pointer = %v, %v", got, err)
	}
	if got, err := array.AtPointer(""); err != nil || !got.Equal(arrayEl) {
		t.Fatalf("empty array pointer = %v, %v", got, err)
	}
}

func TestDOMAtPathVariants(t *testing.T) {
	tests := []struct {
		name  string
		input string
		path  string
		want  string
	}{
		{
			name:  "dot and bracket",
			input: `{"a":{"b":[10,20,30]}}`,
			path:  "$.a.b[1]",
			want:  "20",
		},
		{
			name:  "quoted key",
			input: `{"x/y":1}`,
			path:  `$['x/y']`,
			want:  "1",
		},
		{
			name:  "quoted escaped key",
			input: `{"a\"b":7}`,
			path:  `$["a\"b"]`,
			want:  "7",
		},
		{
			name:  "relative dot",
			input: `{"a":{"b":7}}`,
			path:  ".a.b",
			want:  "7",
		},
		{
			name:  "bracket keys",
			input: `{"a":{"b":9}}`,
			path:  "$[a][b]",
			want:  "9",
		},
		{
			name:  "dot number object key",
			input: `{"a":{"2":"two"}}`,
			path:  "$.a.2",
			want:  `"two"`,
		},
		{
			name:  "dot number array index",
			input: `{"arr":[10,20,30]}`,
			path:  "$.arr.2",
			want:  "30",
		},
		{
			name:  "dot number dom relative",
			input: `{"arr":[5,6,7]}`,
			path:  ".arr.1",
			want:  "6",
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			root, err := buildDOM(t, tt.input)
			if err != nil {
				t.Fatal(err)
			}
			got, err := root.AtPath(tt.path)
			if err != nil {
				t.Fatal(err)
			}
			if s := domValueString(t, got); s != tt.want {
				t.Fatalf("AtPath(%q) = %s, want %s", tt.path, s, tt.want)
			}
		})
	}

	root, err := buildDOM(t, `{"arr":[1,2],"obj":{"x":1}}`)
	if err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct {
		path string
		code sj.Code
	}{
		{"", sj.CodeInvalidJSONPointer},
		{"x", sj.CodeInvalidJSONPointer},
		{"$.arr[", sj.CodeInvalidJSONPointer},
		{"$.arr[01]", sj.CodeInvalidJSONPointer},
		{"$.*", sj.CodeInvalidJSONPointer},
		{"$[*]", sj.CodeInvalidJSONPointer},
		{"$.arr.x", sj.CodeIncorrectType},
		{"$.arr.5", sj.CodeIndexOutOfBounds},
		{"$.arr.missing", sj.CodeIncorrectType},
		{"$.missing", sj.CodeNoSuchField},
	} {
		if _, err := root.AtPath(tc.path); !builderErrorIs(err, tc.code, -1) {
			t.Errorf("AtPath(%q) error = %v, want %v", tc.path, err, tc.code)
		}
	}
	scalar, err := buildDOM(t, "1")
	if err != nil {
		t.Fatal(err)
	}
	for _, path := range []string{"$.a", "$.a.b", "$[0]"} {
		if _, err := scalar.AtPath(path); !builderErrorIs(err, sj.CodeIncorrectType, -1) {
			t.Errorf("scalar AtPath(%q) error = %v", path, err)
		}
	}
	if got, err := root.AtPath("$"); err != nil || !got.Equal(root) {
		t.Fatalf("AtPath($) = %v, %v", got, err)
	}
	if _, err := root.AtPath("$[0]"); !builderErrorIs(err, sj.CodeIncorrectType, -1) {
		t.Fatalf("object AtPath $[0] error = %v", err)
	}
	arrayVal, err := buildDOM(t, `[10,20]`)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := arrayVal.AtPath("$['0']"); !builderErrorIs(err, sj.CodeIncorrectType, -1) {
		t.Fatalf("array quoted index error = %v", err)
	}
	if _, err := root.AtPath("$.arr.-"); !builderErrorIs(err, sj.CodeIncorrectType, -1) {
		t.Fatalf("dot-number dash error = %v", err)
	}
	longPath := "$" + strings.Repeat(".a", 10)
	longRoot, err := buildDOM(t, `{"a":{"a":{"a":{"a":{"a":{"a":{"a":{"a":{"a":{"a":7}}}}}}}}}}`)
	if err != nil {
		t.Fatal(err)
	}
	if got, err := longRoot.AtPath(longPath); err != nil || domValueString(t, got) != "7" {
		t.Fatalf("long path = %v, %v", got, err)
	}
	// Sentinel matching through public errors.
	if _, err := root.AtPointer("relative"); !errors.Is(err, sj.ErrInvalidPointer) {
		t.Fatalf("invalid pointer sentinel = %v", err)
	}
}

func TestDOMWildcardPaths(t *testing.T) {
	root, err := buildDOM(t, `{"a":{"x":1},"b":{"y":2},"c":{"x":3}}`)
	if err != nil {
		t.Fatal(err)
	}
	obj, err := root.Object()
	if err != nil {
		t.Fatal(err)
	}
	var got []int64
	collect := func(el Element) error {
		n, err := el.Int64()
		if err == nil {
			got = append(got, n)
		}
		return err
	}
	if err := root.ForEachAtPathWithWildcard("$.*.x", collect); err != nil {
		t.Fatal(err)
	}
	if len(got) != 2 || got[0] != 1 || got[1] != 3 {
		t.Fatalf("root wildcard = %v, want [1 3]", got)
	}
	got = nil
	if err := obj.ForEachAtPathWithWildcard("$.*.x", collect); err != nil {
		t.Fatal(err)
	}
	if len(got) != 2 || got[0] != 1 || got[1] != 3 {
		t.Fatalf("object wildcard = %v, want [1 3]", got)
	}
	got = nil
	if err := root.ForEachAtPathWithWildcard(
		"$.missing.*.x",
		collect,
	); err != nil ||
		len(got) != 0 {
		t.Fatalf("missing before wildcard: got=%v err=%v", got, err)
	}
	arrVal, err := buildDOM(t, `{"items":[{"v":1},{"v":2}]}`)
	if err != nil {
		t.Fatal(err)
	}
	items, err := arrVal.Get("items")
	if err != nil {
		t.Fatal(err)
	}
	itemsArr, err := items.Array()
	if err != nil {
		t.Fatal(err)
	}
	got = nil
	if err := items.ForEachAtPathWithWildcard("$[*].v", collect); err != nil {
		t.Fatal(err)
	}
	if len(got) != 2 || got[0] != 1 || got[1] != 2 {
		t.Fatalf("array wildcard = %v, want [1 2]", got)
	}
	got = nil
	if err := itemsArr.ForEachAtPathWithWildcard("$[*].v", collect); err != nil {
		t.Fatal(err)
	}
	if len(got) != 2 || got[0] != 1 || got[1] != 2 {
		t.Fatalf("array receiver wildcard = %v, want [1 2]", got)
	}

	stopErr := errors.New("stop")
	count := 0
	err = root.ForEachAtPathWithWildcard(
		"$.*.x",
		func(Element) error {
			count++
			return stopErr
		},
	)
	if !errors.Is(err, stopErr) || count != 1 {
		t.Fatalf("callback error = %v, calls=%d", err, count)
	}
	if err := root.ForEachAtPathWithWildcard(
		"$.*",
		func(Element) error { return nil },
	); err != nil {
		t.Fatalf("wildcard callback nil error: %v", err)
	}

	// A callback error with a matching-failure code must propagate, not be
	// mistaken for a missing wildcard branch.
	wantErr := sj.ErrorAt(sj.CodeNoSuchField, -1)
	calls := 0
	err = root.ForEachAtPathWithWildcard("$.a.*", func(Element) error {
		calls++
		return wantErr
	})
	if err != wantErr || calls != 1 || !errors.Is(err, sj.ErrNoSuchField) {
		t.Fatalf("callback matching error = %v calls=%d, want original error once", err, calls)
	}
	indexErr := sj.ErrorAt(sj.CodeIndexOutOfBounds, -1)
	calls = 0
	err = root.ForEachAtPathWithWildcard("$.a.*", func(Element) error {
		calls++
		return indexErr
	})
	if err != indexErr || calls != 1 {
		t.Fatalf("callback index error = %v calls=%d", err, calls)
	}
	for _, bad := range []string{"$[", "$['a'", "$.a[", "$[*]x"} {
		if err := root.ForEachAtPathWithWildcard(bad, collect); !builderErrorIs(
			err, sj.CodeInvalidJSONPointer, -1,
		) {
			t.Fatalf("malformed wildcard path %q error = %v", bad, err)
		}
	}
	rootCalls := 0
	if err := root.ForEachAtPathWithWildcard("$", func(el Element) error {
		rootCalls++
		if !el.Equal(root) {
			t.Fatal("root wildcard did not pass root")
		}
		return nil
	}); err != nil || rootCalls != 1 {
		t.Fatalf("root wildcard error=%v calls=%d", err, rootCalls)
	}
	allCalls := 0
	if err := root.ForEachAtPathWithWildcard("$.*", func(Element) error {
		allCalls++
		return nil
	}); err != nil || allCalls != 3 {
		t.Fatalf("object wildcard error=%v calls=%d", err, allCalls)
	}
	nested, err := buildDOM(t, `{"a":{"x":1},"b":{"x":2}}`)
	if err != nil {
		t.Fatal(err)
	}
	nestedCalls := 0
	if err := nested.ForEachAtPathWithWildcard("$.*.*", func(Element) error {
		nestedCalls++
		return nil
	}); err != nil || nestedCalls != 2 {
		t.Fatalf("nested wildcard error=%v calls=%d", err, nestedCalls)
	}
	nestedCalls = 0
	err = nested.ForEachAtPathWithWildcard("$.*.*", func(Element) error {
		nestedCalls++
		return sj.ErrTypeMismatch
	})
	if !builderErrorIs(err, sj.CodeIncorrectType, -1) || nestedCalls != 1 {
		t.Fatalf("nested callback error = %v calls=%d", err, nestedCalls)
	}
}

func wildcardAllocCallback(Element) error { return nil }

func TestDOMWildcardPathAllocations(t *testing.T) {
	root, err := buildDOM(t, `{"a":{"x":1},"b":{"x":2}}`)
	if err != nil {
		t.Fatal(err)
	}
	tests := []struct {
		name string
		path string
		max  float64
	}{
		{name: "simple wildcard", path: "$.*.x", max: 1},
		{name: "escaped wildcard key", path: `$['a\'b'].*`, max: 2},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			allocs := testing.AllocsPerRun(100, func() {
				_ = root.ForEachAtPathWithWildcard(tt.path, wildcardAllocCallback)
			})
			if allocs > tt.max {
				t.Fatalf("allocations = %.2f, want <= %.0f", allocs, tt.max)
			}
		})
	}
}

var _pathElementSink Element

func TestDOMPathAllocations(t *testing.T) {
	root, err := buildDOM(t, `{"a":{"b":[1,2,3]},"a/b":[9],"a'b":8,"key":42}`)
	if err != nil {
		t.Fatal(err)
	}
	tests := []struct {
		name string
		max  float64
		run  func()
	}{
		{name: "AtPointer", run: func() {
			_pathElementSink, _ = root.AtPointer("/a/b/1")
		}},
		{name: "AtPointer root", run: func() {
			_pathElementSink, _ = root.AtPointer("")
		}},
		{name: "AtPath", run: func() {
			_pathElementSink, _ = root.AtPath("$.a.b[2]")
		}},
		{name: "AtPath relative", run: func() {
			_pathElementSink, _ = root.AtPath(".key")
		}},
		{name: "AtPointer escaped", max: 1, run: func() {
			_pathElementSink, _ = root.AtPointer("/a~1b/0")
		}},
		{name: "AtPath escaped", max: 1, run: func() {
			_pathElementSink, _ = root.AtPath(`$['a\'b']`)
		}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if allocs := testing.AllocsPerRun(100, tt.run); allocs > tt.max {
				t.Fatalf("%s allocations = %.2f, want <= %.0f", tt.name, allocs, tt.max)
			}
		})
	}
}
