package ondemand_test

import (
	"errors"
	"strings"
	"testing"

	"github.com/sleepingeight/sj"
	"github.com/sleepingeight/sj/ondemand"
)

func odInt64(t *testing.T, v ondemand.Value) int64 {
	t.Helper()
	n, err := v.Int64()
	if err != nil {
		t.Fatal(err)
	}
	return n
}

func TestOnDemandPointerEdges(t *testing.T) {
	const input = `{"":{"empty":true},"a/b":1,"m~n":2,"~1":3,"arr":[0,{"x":4}],"zero":["z"]}`
	var p ondemand.Parser
	doc, err := p.Iterate([]byte(input))
	if err != nil {
		t.Fatal(err)
	}
	root := doc.Root()
	t.Run("empty pointer returns receiver", func(t *testing.T) {
		got, err := root.AtPointer("")
		if err != nil {
			t.Fatal(err)
		}
		if typ, err := got.Type(); err != nil || typ != ondemand.TypeObject {
			t.Fatalf("root type=%v, %v", typ, err)
		}
	})
	t.Run("empty key", func(t *testing.T) {
		got, err := root.AtPointer("/")
		if err != nil {
			t.Fatal(err)
		}
		v, err := got.AtPointer("/empty")
		if err != nil {
			t.Fatal(err)
		}
		ok, err := v.Bool()
		if err != nil || !ok {
			t.Fatalf("empty key empty=%v, %v", ok, err)
		}
	})
	for _, tc := range []struct {
		pointer string
		want    int64
	}{
		{"/a~1b", 1},
		{"/m~0n", 2},
		{"/~01", 3},
		{"/arr/1/x", 4},
		{"/zero/0", 0},
	} {
		got, err := root.AtPointer(tc.pointer)
		if err != nil {
			t.Fatalf("AtPointer(%q): %v", tc.pointer, err)
		}
		if tc.pointer == "/zero/0" {
			if s, err := got.String(); err != nil || s != "z" {
				t.Fatalf("zero/0=%q, %v", s, err)
			}
			continue
		}
		if n := odInt64(t, got); n != tc.want {
			t.Fatalf("AtPointer(%q)=%d, want %d", tc.pointer, n, tc.want)
		}
	}
	for _, tc := range []struct {
		pointer string
		code    sj.Code
	}{
		{"relative", sj.CodeInvalidJSONPointer},
		{"/a~", sj.CodeInvalidJSONPointer},
		{"/a~2b", sj.CodeInvalidJSONPointer},
		{"/arr/01", sj.CodeInvalidJSONPointer},
		{"/arr/", sj.CodeInvalidJSONPointer},
		{"/arr/-", sj.CodeIndexOutOfBounds},
		{"/arr/18446744073709551616", sj.CodeIndexOutOfBounds},
		{"/arr/9", sj.CodeIndexOutOfBounds},
	} {
		_, err := root.AtPointer(tc.pointer)
		if sj.CodeOf(err) != tc.code {
			t.Errorf("AtPointer(%q) error=%v, want %v", tc.pointer, err, tc.code)
		}
		if tc.code == sj.CodeInvalidJSONPointer && !errors.Is(err, sj.ErrInvalidPointer) {
			t.Errorf("AtPointer(%q) error=%v is not ErrInvalidPointer", tc.pointer, err)
		}
	}

	scalarDoc, err := p.Iterate([]byte(`1`))
	if err != nil {
		t.Fatal(err)
	}
	scalar := scalarDoc.Root()
	for _, ptr := range []string{"/child", "/child/grandchild"} {
		if _, err := scalar.AtPointer(ptr); sj.CodeOf(err) != sj.CodeNoSuchField {
			t.Errorf("scalar AtPointer(%q) error=%v, want no such field", ptr, err)
		}
	}
	if _, err := scalar.AtPointer("/bad~2escape"); sj.CodeOf(err) != sj.CodeInvalidJSONPointer {
		t.Errorf("scalar malformed pointer error=%v, want invalid", err)
	}

	objDoc, err := p.Iterate([]byte(`{"a/b":{"x":2},"m~n":{"y":3},"items":[{"v":1},{"v":2}]}`))
	if err != nil {
		t.Fatal(err)
	}
	objVal, err := objDoc.Root().Object()
	if err != nil {
		t.Fatal(err)
	}
	arrVal, err := objDoc.AtPointer("/items")
	if err != nil {
		t.Fatal(err)
	}
	arr, err := arrVal.Array()
	if err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct {
		name  string
		ptr   string
		value ondemand.Value
	}{
		{"object pointer", "/a~1b/x", objVal.Value()},
		{"array pointer", "/1/v", arrVal},
		{"array receiver pointer", "/0/v", arr.Value()},
	} {
		got, err := tc.value.AtPointer(tc.ptr)
		if err != nil {
			t.Fatalf("%s AtPointer(%q): %v", tc.name, tc.ptr, err)
		}
		if n := odInt64(t, got); n <= 0 {
			t.Fatalf("%s AtPointer=%d", tc.name, n)
		}
	}
	if _, err := objVal.AtPointer(""); sj.CodeOf(err) != sj.CodeInvalidJSONPointer {
		t.Fatalf("empty object pointer error=%v", err)
	}
	if _, err := arr.AtPointer(""); sj.CodeOf(err) != sj.CodeInvalidJSONPointer {
		t.Fatalf("empty array pointer error=%v", err)
	}
	got, err := objVal.Value().AtPointer("")
	if err != nil {
		t.Fatal(err)
	}
	if typ, err := got.Type(); err != nil || typ != ondemand.TypeObject {
		t.Fatalf("empty value pointer type=%v, %v", typ, err)
	}
}

func TestOnDemandPointerValidationOrder(t *testing.T) {
	const input = `{"obj":{"f":4.2,"s":"x"},"arr":[0,{"x":4}],"~1":1,"a/b":2}`
	var p ondemand.Parser
	check := func(ptr string, want sj.Code) {
		t.Helper()
		doc, err := p.Iterate([]byte(input))
		if err != nil {
			t.Fatal(err)
		}
		_, err = doc.AtPointer(ptr)
		if sj.CodeOf(err) != want {
			t.Fatalf("AtPointer(%q) error=%v, want %v", ptr, err, want)
		}
	}
	check("/arr/x", sj.CodeIncorrectType)
	check("/arr/x/~2", sj.CodeIncorrectType)
	check("/arr/-", sj.CodeIndexOutOfBounds)
	check("/missing/~2", sj.CodeNoSuchField)
	check("/obj/f/~2", sj.CodeInvalidJSONPointer)
	check("/obj/f/4~", sj.CodeInvalidJSONPointer)
	check("/obj/f/~1", sj.CodeNoSuchField)
	check("/obj/f/4.2", sj.CodeNoSuchField)
	check("/obj/f/~0~2", sj.CodeNoSuchField)
	check("/obj/f/ok~0/bad~2", sj.CodeNoSuchField)
	check("/arr/-", sj.CodeIndexOutOfBounds)
	check("/arr/-/x", sj.CodeIncorrectType)
	check("/arr/-/0/x", sj.CodeIncorrectType)
	check("/arr/18446744073709551616x", sj.CodeIndexOutOfBounds)
	check("/~01", sj.CodeOK)
	check("/a~1b", sj.CodeOK)

	arrayDoc, err := p.Iterate([]byte(`[10,20,30]`))
	if err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct {
		ptr  string
		code sj.Code
	}{
		{"/-", sj.CodeIndexOutOfBounds},
		{"/-/x", sj.CodeIncorrectType},
		{"/-/0/x", sj.CodeIncorrectType},
		{"/18446744073709551616x", sj.CodeIndexOutOfBounds},
		{"/0x", sj.CodeIncorrectType},
	} {
		if _, err := arrayDoc.Root().AtPointer(tc.ptr); sj.CodeOf(err) != tc.code {
			t.Errorf("array AtPointer(%q) error=%v, want %v", tc.ptr, err, tc.code)
		}
	}
	if _, err := arrayDoc.Root().AtPath("$[-]"); sj.CodeOf(err) != sj.CodeIndexOutOfBounds {
		t.Errorf("array AtPath($[-]) error=%v, want index out of bounds", err)
	}
	if _, err := arrayDoc.Root().AtPath("$[-].x"); sj.CodeOf(err) != sj.CodeIncorrectType {
		t.Errorf("array AtPath($[-].x) error=%v, want incorrect type", err)
	}

	scalarDoc, err := p.Iterate([]byte(`1`))
	if err != nil {
		t.Fatal(err)
	}
	if _, err := scalarDoc.AtPointer(""); sj.CodeOf(err) != sj.CodeScalarDocumentAsValue {
		t.Errorf("scalar Document.AtPointer(empty) error=%v, want scalar document", err)
	}
	if _, err := scalarDoc.AtPointer("/a"); sj.CodeOf(err) != sj.CodeInvalidJSONPointer {
		t.Errorf("scalar Document.AtPointer(/a) error=%v, want invalid pointer", err)
	}
	scalarRoot := scalarDoc.Root()
	if v, err := scalarRoot.AtPointer(""); err != nil {
		t.Errorf("scalar Value.AtPointer(empty): %v", err)
	} else if typ, err := v.Type(); err != nil || typ != ondemand.TypeNumber {
		t.Errorf("scalar Value.AtPointer(empty) type=%v, %v", typ, err)
	}
	if _, err := scalarRoot.AtPointer("/a"); sj.CodeOf(err) != sj.CodeNoSuchField {
		t.Errorf("scalar Value.AtPointer(/a) error=%v, want no such field", err)
	}
}

func TestOnDemandQuotedEscapeConversionDifference(t *testing.T) {
	// JSONPathToPointer follows the C++ converter and rejects a quoted key
	// containing an escaped quote; AtPath parses the same key directly and
	// resolves it.
	if _, err := sj.JSONPathToPointer(`$['a\'b']`); sj.CodeOf(err) != sj.CodeInvalidJSONPointer {
		t.Fatalf("JSONPathToPointer error=%v, want invalid pointer", err)
	}
	var p ondemand.Parser
	doc, err := p.Iterate([]byte(`{"a'b":7}`))
	if err != nil {
		t.Fatal(err)
	}
	got, err := doc.Root().AtPath(`$['a\'b']`)
	if err != nil {
		t.Fatalf("AtPath error=%v", err)
	}
	if n := odInt64(t, got); n != 7 {
		t.Fatalf("AtPath=%d, want 7", n)
	}
}

func TestOnDemandPathVariants(t *testing.T) {
	tests := []struct {
		name  string
		input string
		path  string
		check func(*testing.T, ondemand.Value)
	}{
		{
			"dot and bracket",
			`{"a":{"b":[10,20,30]}}`,
			"$.a.b[1]",
			func(t *testing.T, v ondemand.Value) {
				if n := odInt64(t, v); n != 20 {
					t.Fatalf("got %d, want 20", n)
				}
			},
		},
		{"quoted key", `{"x/y":1}`, `$['x/y']`, func(t *testing.T, v ondemand.Value) {
			if n := odInt64(t, v); n != 1 {
				t.Fatalf("got %d, want 1", n)
			}
		}},
		{"quoted escaped key", `{"a'b":7}`, `$["a\'b"]`, func(t *testing.T, v ondemand.Value) {
			if n := odInt64(t, v); n != 7 {
				t.Fatalf("got %d, want 7", n)
			}
		}},
		{"relative dot", `{"a":{"b":7}}`, ".a.b", func(t *testing.T, v ondemand.Value) {
			if n := odInt64(t, v); n != 7 {
				t.Fatalf("got %d, want 7", n)
			}
		}},
		{"relative simple", `{"key":42}`, ".key", func(t *testing.T, v ondemand.Value) {
			if n := odInt64(t, v); n != 42 {
				t.Fatalf("got %d, want 42", n)
			}
		}},
		{"bracket keys", `{"a":{"b":9}}`, "$[a][b]", func(t *testing.T, v ondemand.Value) {
			if n := odInt64(t, v); n != 9 {
				t.Fatalf("got %d, want 9", n)
			}
		}},
		{
			"dot number object key",
			`{"a":{"2":"two"}}`,
			"$.a.2",
			func(t *testing.T, v ondemand.Value) {
				if s, err := v.String(); err != nil || s != "two" {
					t.Fatalf("got %q, %v", s, err)
				}
			},
		},
		{
			"dot number array index",
			`{"arr":[10,20,30]}`,
			"$.arr.2",
			func(t *testing.T, v ondemand.Value) {
				if n := odInt64(t, v); n != 30 {
					t.Fatalf("got %d, want 30", n)
				}
			},
		},
		{"relative dot number", `{"arr":[5,6,7]}`, ".arr.1", func(t *testing.T, v ondemand.Value) {
			if n := odInt64(t, v); n != 6 {
				t.Fatalf("got %d, want 6", n)
			}
		}},
		{
			"quoted star key",
			`{"*":{"x":1},"other":{"x":2}}`,
			`$['*'].x`,
			func(t *testing.T, v ondemand.Value) {
				if n := odInt64(t, v); n != 1 {
					t.Fatalf("quoted star=%d, want 1", n)
				}
			},
		},
		{"root dollar", `{"a":1}`, "$", func(t *testing.T, v ondemand.Value) {
			if typ, err := v.Type(); err != nil || typ != ondemand.TypeObject {
				t.Fatalf("root type=%v, %v", typ, err)
			}
		}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			var p ondemand.Parser
			doc, err := p.Iterate([]byte(tt.input))
			if err != nil {
				t.Fatal(err)
			}
			got, err := doc.Root().AtPath(tt.path)
			if err != nil {
				t.Fatalf("AtPath(%q): %v", tt.path, err)
			}
			tt.check(t, got)
		})
	}

	var p ondemand.Parser
	doc, err := p.Iterate([]byte(`{"arr":[1,2],"obj":{"x":1}}`))
	if err != nil {
		t.Fatal(err)
	}
	root := doc.Root()
	for _, tc := range []struct {
		path string
		code sj.Code
	}{
		{"", sj.CodeInvalidJSONPointer},
		{"x", sj.CodeInvalidJSONPointer},
		{"$.arr.", sj.CodeInvalidJSONPointer},
		{"$.arr[", sj.CodeInvalidJSONPointer},
		{"$.arr[01]", sj.CodeInvalidJSONPointer},
		{"$.*", sj.CodeInvalidJSONPointer},
		{"$[*]", sj.CodeInvalidJSONPointer},
		{"$.arr.x", sj.CodeIncorrectType},
		{"$.arr.5", sj.CodeIndexOutOfBounds},
		{"$.arr.missing", sj.CodeIncorrectType},
		{"$.missing", sj.CodeNoSuchField},
		{"$.arr.-", sj.CodeIndexOutOfBounds},
	} {
		if _, err := root.AtPath(tc.path); sj.CodeOf(err) != tc.code {
			t.Errorf("AtPath(%q) error=%v, want %v", tc.path, err, tc.code)
		}
	}
	if _, err := root.AtPath("$[0]"); sj.CodeOf(err) != sj.CodeNoSuchField {
		t.Errorf("object AtPath($[0]) error=%v, want no such field", err)
	}
	arrayDoc, err := p.Iterate([]byte(`[10,20]`))
	if err != nil {
		t.Fatal(err)
	}
	if v, err := arrayDoc.Root().AtPath("$['0']"); err != nil {
		t.Fatalf("array quoted index: %v", err)
	} else if n := odInt64(t, v); n != 10 {
		t.Errorf("array quoted index=%d, want 10", n)
	}
	scalarDoc, err := p.Iterate([]byte(`1`))
	if err != nil {
		t.Fatal(err)
	}
	for _, path := range []string{"$.a", "$.a.b", "$[0]"} {
		if _, err := scalarDoc.Root().AtPath(path); sj.CodeOf(err) != sj.CodeInvalidJSONPointer {
			t.Errorf("scalar AtPath(%q) error=%v, want invalid pointer", path, err)
		}
	}
	for _, path := range []string{"", "$"} {
		if _, err := scalarDoc.AtPath(path); sj.CodeOf(err) != sj.CodeScalarDocumentAsValue {
			t.Errorf("scalar Document.AtPath(%q) error=%v, want scalar document", path, err)
		}
	}
	if v, err := scalarDoc.Root().AtPath("$"); err != nil {
		t.Errorf("scalar Value.AtPath($): %v", err)
	} else if n := odInt64(t, v); n != 1 {
		t.Errorf("scalar Value.AtPath($)=%d, want 1", n)
	}
	// The bracket index also addresses an object key named "0".
	keyDoc, err := p.Iterate([]byte(`{"0":"zero","*":{"x":1},"other":{"x":2}}`))
	if err != nil {
		t.Fatal(err)
	}
	if v, err := keyDoc.Root().AtPath("$[0]"); err != nil {
		t.Fatalf("object numeric key: %v", err)
	} else if got, err := v.String(); err != nil || got != "zero" {
		t.Errorf("object numeric key=%q, %v", got, err)
	}
	nestedDoc, err := p.Iterate([]byte(`{"a":1}`))
	if err != nil {
		t.Fatal(err)
	}
	if _, err := nestedDoc.Root().AtPath("$.a.b"); sj.CodeOf(err) != sj.CodeNoSuchField {
		t.Errorf("nested scalar AtPath error=%v, want no such field", err)
	}
	longPath := "$" + strings.Repeat(".a", 10)
	longDoc, err := p.Iterate(
		[]byte(`{"a":{"a":{"a":{"a":{"a":{"a":{"a":{"a":{"a":{"a":7}}}}}}}}}}`),
	)
	if err != nil {
		t.Fatal(err)
	}
	longVal, err := longDoc.Root().AtPath(longPath)
	if err != nil {
		t.Fatal(err)
	}
	if n := odInt64(t, longVal); n != 7 {
		t.Fatalf("long path=%d, want 7", n)
	}
}

func TestDocumentPathRewindAndStaleCursor(t *testing.T) {
	var p ondemand.Parser
	doc, err := p.Iterate([]byte(`{"obj":{"x":1},"arr":[10,20],"z":26,"x":24}`))
	if err != nil {
		t.Fatal(err)
	}
	// Consume the root cursor and the nested object cursor.
	ov, err := doc.FindField("obj")
	if err != nil {
		t.Fatal(err)
	}
	obj, err := ov.Object()
	if err != nil {
		t.Fatal(err)
	}
	if v, err := obj.FindField("x"); err != nil {
		t.Fatal(err)
	} else if n := odInt64(t, v); n != 1 {
		t.Fatalf("first obj.x=%d", n)
	}
	// AtPath clears cached object positions so the same nested object is fresh.
	ov2, err := doc.AtPath("$.obj")
	if err != nil {
		t.Fatal(err)
	}
	obj2, err := ov2.Object()
	if err != nil {
		t.Fatal(err)
	}
	if v, err := obj2.FindField("x"); err != nil || odInt64(t, v) != 1 {
		t.Fatalf("fresh obj.x after AtPath: %v", err)
	}

	for _, path := range []string{"", "$"} {
		root, err := doc.AtPath(path)
		if err != nil {
			t.Fatalf("AtPath(%q): %v", path, err)
		}
		v, err := root.FindField("x")
		if err != nil {
			t.Fatalf("root after AtPath(%q): %v", path, err)
		}
		if n := odInt64(t, v); n != 24 {
			t.Fatalf("root x after AtPath(%q)=%d, want 24", path, n)
		}
	}
	// Repeated document path and pointer lookups rewind independently.
	if zv, err := doc.AtPath("$.z"); err != nil || odInt64(t, zv) != 26 {
		t.Fatalf("AtPath($.z) err=%v", err)
	}
	if xv, err := doc.AtPath("$.x"); err != nil || odInt64(t, xv) != 24 {
		t.Fatalf("AtPath($.x) err=%v", err)
	}
	if pv, err := doc.AtPointer("/arr/1"); err != nil || odInt64(t, pv) != 20 {
		t.Fatalf("AtPointer(/arr/1) err=%v", err)
	}
	// AtPointer starts fresh even after ordered traversal consumed the cursor.
	if v, err := doc.FindField("obj"); err != nil || v.IsAlive() == false {
		t.Fatalf("FindField(obj): %v", err)
	}
	if pv, err := doc.AtPointer("/obj/x"); err != nil || odInt64(t, pv) != 1 {
		t.Fatalf("AtPointer(/obj/x) after consumed cursor: %v", err)
	}
}

func TestOnDemandQueryReceivers(t *testing.T) {
	var p ondemand.Parser
	doc, err := p.Iterate([]byte(`{"obj":{"x":1},"arr":[10,20]}`))
	if err != nil {
		t.Fatal(err)
	}
	ov, err := doc.FindField("obj")
	if err != nil {
		t.Fatal(err)
	}
	obj, err := ov.Object()
	if err != nil {
		t.Fatal(err)
	}
	xv, err := obj.AtPath("$.x")
	if err != nil {
		t.Fatal(err)
	}
	if n := odInt64(t, xv); n != 1 {
		t.Fatalf("object AtPath x=%d", n)
	}

	var p2 ondemand.Parser
	doc2, err := p2.Iterate([]byte(`{"obj":{"x":1}}`))
	if err != nil {
		t.Fatal(err)
	}
	ov2, err := doc2.FindField("obj")
	if err != nil {
		t.Fatal(err)
	}
	obj2, err := ov2.Object()
	if err != nil {
		t.Fatal(err)
	}
	pv, err := obj2.AtPointer("/x")
	if err != nil {
		t.Fatal(err)
	}
	if n := odInt64(t, pv); n != 1 {
		t.Fatalf("object AtPointer x=%d", n)
	}

	av, err := doc.FindFieldUnordered("arr")
	if err != nil {
		t.Fatal(err)
	}
	arr, err := av.Array()
	if err != nil {
		t.Fatal(err)
	}
	ev, err := arr.AtPath("$[1]")
	if err != nil {
		t.Fatal(err)
	}
	if n := odInt64(t, ev); n != 20 {
		t.Fatalf("array AtPath=%d, want 20", n)
	}
}

func TestOnDemandWildcardPaths(t *testing.T) {
	var p ondemand.Parser
	doc, err := p.Iterate([]byte(`{"a":{"x":1},"b":{"y":2},"c":{"x":3}}`))
	if err != nil {
		t.Fatal(err)
	}
	collectInts := func(
		t *testing.T,
		got []int64,
		run func(func(ondemand.Value) error) error,
	) []int64 {
		t.Helper()
		err := run(func(v ondemand.Value) error {
			n, err := v.Int64()
			if err == nil {
				got = append(got, n)
			}
			return err
		})
		if err != nil {
			t.Fatal(err)
		}
		return got
	}
	got := collectInts(t, nil, func(fn func(ondemand.Value) error) error {
		return doc.Root().ForEachAtPathWithWildcard("$.*.x", fn)
	})
	if len(got) != 2 || got[0] != 1 || got[1] != 3 {
		t.Fatalf("value wildcard=%v, want [1 3]", got)
	}
	got = collectInts(t, nil, func(fn func(ondemand.Value) error) error {
		return doc.ForEachAtPathWithWildcard("$.*.x", fn)
	})
	if len(got) != 2 || got[0] != 1 || got[1] != 3 {
		t.Fatalf("document wildcard=%v, want [1 3]", got)
	}
	rootVal, err := doc.Root().Object()
	if err != nil {
		t.Fatal(err)
	}
	got = collectInts(t, nil, func(fn func(ondemand.Value) error) error {
		return rootVal.ForEachAtPathWithWildcard("$.*.x", fn)
	})
	if len(got) != 2 || got[0] != 1 || got[1] != 3 {
		t.Fatalf("object wildcard=%v, want [1 3]", got)
	}
	got = collectInts(t, nil, func(fn func(ondemand.Value) error) error {
		return doc.Root().ForEachAtPathWithWildcard("$.missing.*.x", fn)
	})
	if len(got) != 0 {
		t.Fatalf("missing before wildcard=%v, want none", got)
	}

	var arrParser ondemand.Parser
	arrDoc, err := arrParser.Iterate([]byte(`{"items":[{"v":1},{"v":2}]}`))
	if err != nil {
		t.Fatal(err)
	}
	items, err := arrDoc.AtPointer("/items")
	if err != nil {
		t.Fatal(err)
	}
	arr, err := items.Array()
	if err != nil {
		t.Fatal(err)
	}
	for _, receiver := range []struct {
		name string
		run  func(func(ondemand.Value) error) error
	}{
		{"value", func(fn func(ondemand.Value) error) error {
			return items.ForEachAtPathWithWildcard("$[*].v", fn)
		}},
		{"array", func(fn func(ondemand.Value) error) error {
			return arr.ForEachAtPathWithWildcard("$[*].v", fn)
		}},
	} {
		got = collectInts(t, nil, receiver.run)
		if len(got) != 2 || got[0] != 1 || got[1] != 2 {
			t.Fatalf("%s wildcard=%v, want [1 2]", receiver.name, got)
		}
	}

	// Callback errors stop the walk and propagate even when the code is a
	// matching-failure category.
	stopErr := errors.New("stop")
	calls := 0
	err = doc.Root().ForEachAtPathWithWildcard("$.*.x", func(ondemand.Value) error {
		calls++
		return stopErr
	})
	if !errors.Is(err, stopErr) || calls != 1 {
		t.Fatalf("callback error=%v calls=%d", err, calls)
	}
	wantErr := sj.ErrorAt(sj.CodeNoSuchField, -1)
	calls = 0
	err = doc.Root().ForEachAtPathWithWildcard("$.a.*", func(ondemand.Value) error {
		calls++
		return wantErr
	})
	if err != wantErr || calls != 1 || !errors.Is(err, sj.ErrNoSuchField) {
		t.Fatalf("matching callback error=%v calls=%d", err, calls)
	}
	indexErr := sj.ErrorAt(sj.CodeIndexOutOfBounds, -1)
	calls = 0
	err = doc.Root().ForEachAtPathWithWildcard("$.a.*", func(ondemand.Value) error {
		calls++
		return indexErr
	})
	if err != indexErr || calls != 1 {
		t.Fatalf("index callback error=%v calls=%d", err, calls)
	}
	for _, bad := range []string{"$[", "$['a'", "$.a[", "$[*]x", ""} {
		if err := doc.Root().
			ForEachAtPathWithWildcard(bad, func(ondemand.Value) error { return nil }); sj.CodeOf(
			err,
		) != sj.CodeInvalidJSONPointer {
			t.Errorf("wildcard malformed %q error=%v, want invalid pointer", bad, err)
		}
	}
	rootCalls := 0
	if err := doc.ForEachAtPathWithWildcard("$", func(ondemand.Value) error {
		rootCalls++
		return nil
	}); err != nil || rootCalls != 1 {
		t.Fatalf("root wildcard err=%v calls=%d", err, rootCalls)
	}
	nestedDoc, err := p.Iterate([]byte(`{"a":{"x":1},"b":{"x":2}}`))
	if err != nil {
		t.Fatal(err)
	}
	nestedCalls := 0
	if err := nestedDoc.ForEachAtPathWithWildcard("$.*.*", func(ondemand.Value) error {
		nestedCalls++
		return nil
	}); err != nil || nestedCalls != 2 {
		t.Fatalf("nested wildcard err=%v calls=%d", err, nestedCalls)
	}

	// A quoted * segment acts as a wildcard in wildcard walks, as in C++.
	starDoc, err := p.Iterate([]byte(`{"*":{"x":1},"other":{"x":2},"0":{"x":3}}`))
	if err != nil {
		t.Fatal(err)
	}
	got = collectInts(t, nil, func(fn func(ondemand.Value) error) error {
		return starDoc.ForEachAtPathWithWildcard(`$['*'].x`, fn)
	})
	if len(got) != 3 || got[0] != 1 || got[1] != 2 || got[2] != 3 {
		t.Fatalf("quoted wildcard values=%v, want [1 2 3]", got)
	}
	got = collectInts(t, nil, func(fn func(ondemand.Value) error) error {
		return starDoc.ForEachAtPathWithWildcard("$[0].x", fn)
	})
	if len(got) != 1 || got[0] != 3 {
		t.Fatalf("numeric object key wildcard values=%v, want [3]", got)
	}
	matrixDoc, err := p.Iterate([]byte(`[[10],[20]]`))
	if err != nil {
		t.Fatal(err)
	}
	got = collectInts(t, nil, func(fn func(ondemand.Value) error) error {
		return matrixDoc.Root().ForEachAtPathWithWildcard("$[*][0]", fn)
	})
	if len(got) != 2 || got[0] != 10 || got[1] != 20 {
		t.Fatalf("array index wildcard values=%v, want [10 20]", got)
	}
	if err := starDoc.Root().ForEachAtPathWithWildcard("$.missing[*]", func(ondemand.Value) error {
		return nil
	}); err != nil {
		t.Fatalf("missing before wildcard error=%v", err)
	}
	if err := matrixDoc.Root().ForEachAtPathWithWildcard("$[x]", func(ondemand.Value) error {
		return nil
	}); sj.CodeOf(err) != sj.CodeInvalidJSONPointer {
		t.Fatalf("non-digit wildcard array segment error=%v, want invalid pointer", err)
	}
	scalarDoc, err := p.Iterate([]byte(`1`))
	if err != nil {
		t.Fatal(err)
	}
	if err := scalarDoc.ForEachAtPathWithWildcard("$", func(ondemand.Value) error {
		return nil
	}); sj.CodeOf(err) != sj.CodeScalarDocumentAsValue {
		t.Fatalf("scalar document wildcard root error=%v, want scalar document", err)
	}
	if err := scalarDoc.ForEachAtPathWithWildcard("$.a", func(ondemand.Value) error {
		return nil
	}); sj.CodeOf(err) != sj.CodeInvalidJSONPointer {
		t.Fatalf("scalar document wildcard path error=%v, want invalid pointer", err)
	}
	scalarCalls := 0
	if err := scalarDoc.Root().ForEachAtPathWithWildcard("$", func(ondemand.Value) error {
		scalarCalls++
		return nil
	}); err != nil || scalarCalls != 1 {
		t.Fatalf("scalar value wildcard root err=%v calls=%d", err, scalarCalls)
	}
}

func TestOnDemandPathZeroReceivers(t *testing.T) {
	var doc ondemand.Document
	if _, err := doc.AtPointer("/a"); sj.CodeOf(err) != sj.CodeTape {
		t.Fatalf("zero doc AtPointer error=%v, want tape", err)
	}
	if _, err := doc.AtPath("$.a"); sj.CodeOf(err) != sj.CodeTape {
		t.Fatalf("zero doc AtPath error=%v, want tape", err)
	}
	if err := doc.ForEachAtPathWithWildcard(
		"$",
		func(ondemand.Value) error { return nil },
	); sj.CodeOf(
		err,
	) != sj.CodeTape {
		t.Fatalf("zero doc wildcard error=%v, want tape", err)
	}
	var v ondemand.Value
	if got, err := v.AtPointer(""); err != nil || got.IsAlive() {
		t.Fatalf("zero value empty pointer=%v, %v", got, err)
	}
	if _, err := v.AtPointer("/a"); sj.CodeOf(err) != sj.CodeIncompleteArrayOrObject {
		t.Fatalf("zero value AtPointer error=%v, want incomplete", err)
	}
}

var (
	_odPathValueSink ondemand.Value
	_odPathErrSink   error
)

func odWildcardAllocCallback(ondemand.Value) error { return nil }

func TestOnDemandPathAllocations(t *testing.T) {
	var p ondemand.Parser
	doc, err := p.Iterate([]byte(`{"a":{"b":[1,2,3]},"a/b":[9],"a'b":8,"key":42}`))
	if err != nil {
		t.Fatal(err)
	}
	root := doc.Root()
	tests := []struct {
		name string
		max  float64
		run  func()
	}{
		{name: "AtPointer", run: func() {
			_odPathValueSink, _odPathErrSink = root.AtPointer("/a/b/1")
		}},
		{name: "AtPointer root", run: func() {
			_odPathValueSink, _odPathErrSink = root.AtPointer("")
		}},
		{name: "AtPointer escaped", max: 1, run: func() {
			_odPathValueSink, _odPathErrSink = root.AtPointer("/a~1b/0")
		}},
		{name: "AtPath", run: func() {
			_odPathValueSink, _odPathErrSink = root.AtPath("$.a.b[2]")
		}},
		{name: "AtPath relative", run: func() {
			_odPathValueSink, _odPathErrSink = root.AtPath(".key")
		}},
		{name: "AtPath escaped", max: 1, run: func() {
			_odPathValueSink, _odPathErrSink = root.AtPath(`$['a\'b']`)
		}},
		{name: "Document AtPointer", run: func() {
			_odPathValueSink, _odPathErrSink = doc.AtPointer("/a/b/1")
		}},
		{name: "Document AtPath", run: func() {
			_odPathValueSink, _odPathErrSink = doc.AtPath("$.a.b[2]")
		}},
		{name: "wildcard simple", max: 1, run: func() {
			_odPathErrSink = root.ForEachAtPathWithWildcard("$.*.x", odWildcardAllocCallback)
		}},
		{name: "wildcard escaped", max: 2, run: func() {
			_odPathErrSink = root.ForEachAtPathWithWildcard(`$['a\'b'].*`, odWildcardAllocCallback)
		}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			allocs := testing.AllocsPerRun(100, tt.run)
			if allocs > tt.max {
				t.Fatalf("%s allocations=%.2f, want <= %.0f", tt.name, allocs, tt.max)
			}
		})
	}
}
