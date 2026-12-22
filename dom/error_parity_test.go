package dom_test

import (
	"errors"
	"io"
	"path/filepath"
	"testing"

	"github.com/sleepingeight/sj"
	"github.com/sleepingeight/sj/dom"
)

// This file mirrors the applicable parts of tests/dom/errortests.cpp. C++
// allocate()/default_if_missing() result APIs and implementation selection are
// not part of the Go API and are recorded in the audit.

func corpusPath(t *testing.T) string {
	t.Helper()
	path, err := filepath.Abs(
		filepath.Join("..", "testdata", "corpus", "jsonchecker", "pass01.json"),
	)
	if err != nil {
		t.Fatal(err)
	}
	return path
}

func TestDOMErrorLoadParity(t *testing.T) {
	const nonexistent = "this_file_does_not_exist.json"

	var p dom.Parser
	if _, err := p.Load(nonexistent); sj.CodeOf(err) != sj.CodeIO {
		t.Fatalf("Load missing file = %v, want IO", err)
	}
	if _, err := p.LoadMany(nonexistent); sj.CodeOf(err) != sj.CodeIO {
		t.Fatalf("LoadMany missing file = %v, want IO", err)
	}
	if _, err := sj.LoadPaddedString(nonexistent); sj.CodeOf(err) != sj.CodeIO {
		t.Fatalf("LoadPaddedString missing file = %v, want IO", err)
	}

	// A failed load forwards its error through chained access.
	if _, err := p.Load(nonexistent); err == nil {
		t.Fatal("Load succeeded")
	}

	// Load a path that is a sub-slice of a longer string.
	path := corpusPath(t)
	backing := path + ".extra"
	view := backing[:len(path)]
	fromPath, err := p.Load(path)
	if err != nil {
		t.Fatal(err)
	}
	fromView, err := p.Load(view)
	if err != nil {
		t.Fatalf("Load(view): %v", err)
	}
	if !fromPath.Equal(fromView) {
		t.Fatal("path and view loaded different documents")
	}
}

func TestDOMErrorParseManyParity(t *testing.T) {
	// Error in the middle: 1 2 [} 3.
	var p dom.Parser
	stream := p.ParseMany([]byte("1 2 [} 3"))
	count := 0
	for {
		el, err := stream.Next()
		if errors.Is(err, io.EOF) {
			break
		}
		count++
		if count == 3 {
			if code := sj.CodeOf(err); code != sj.CodeTape {
				t.Fatalf("third document error = %v, want tape", err)
			}
			continue
		}
		if err != nil {
			t.Fatalf("document %d: %v", count, err)
		}
		got, err := el.Uint64()
		if err != nil || got != uint64(count) {
			t.Fatalf("document %d = %d, %v", count, got, err)
		}
	}
	if count != 3 {
		t.Fatalf("documents = %d, want 3", count)
	}

	// Partial document only: no document is returned.
	p = dom.Parser{}
	stream = p.ParseMany([]byte("["))
	count = 0
	for {
		_, err := stream.Next()
		if errors.Is(err, io.EOF) {
			break
		}
		if err == nil {
			t.Fatal("partial document returned success")
		}
		count++
	}
	if count != 0 {
		t.Fatalf("partial documents = %d, want 0", count)
	}

	// Partial document at the end: the two complete documents survive.
	p = dom.Parser{}
	stream = p.ParseMany([]byte("1 2 ["))
	count = 0
	for {
		el, err := stream.Next()
		if errors.Is(err, io.EOF) {
			break
		}
		count++
		if count == 3 {
			if err == nil {
				t.Fatal("third document succeeded")
			}
			continue
		}
		if err != nil {
			t.Fatalf("document %d: %v", count, err)
		}
		if got, err := el.Uint64(); err != nil || got != uint64(count) {
			t.Fatalf("document %d = %d, %v", count, got, err)
		}
	}
	if count != 2 {
		t.Fatalf("documents = %d, want 2", count)
	}
}

func TestDOMErrorAdversarialNumberOverrunParity(t *testing.T) {
	const padding = "22222222222222222222222222222222222222222222222222222222222222222"

	// Root: only the first digit is inside the document.
	var p dom.Parser
	el, err := p.Parse([]byte("1" + padding + ",")[:1])
	if err != nil {
		t.Fatal(err)
	}
	if got, err := el.Uint64(); err != nil || got != 1 {
		t.Fatalf("root value = %d, %v", got, err)
	}

	// Array and object: the truncated number leaves an unterminated container.
	if _, err := p.Parse([]byte("[1" + padding + "]")[:2]); sj.CodeOf(err) != sj.CodeTape {
		t.Fatalf("array error = %v, want tape", err)
	}
	if _, err := p.Parse([]byte(`{"key":1` + padding + "}")[:8]); sj.CodeOf(err) != sj.CodeTape {
		t.Fatalf("object error = %v, want tape", err)
	}
}

func TestDOMErrorGetValuesOnErrorParity(t *testing.T) {
	// A failed conversion must leave the output untouched, not read a
	// default-constructed array or object.
	var p dom.Parser
	doc, err := p.Parse([]byte(`{"a":1}`))
	if err != nil {
		t.Fatal(err)
	}
	var out []dom.Element
	if _, err := doc.Array(); err == nil {
		t.Fatal("object converted to array")
	}
	var notAnArray dom.Array
	if got := notAnArray.AppendElements(out); len(got) != 0 {
		t.Fatalf("zero array appended %d values", len(got))
	}

	aField, err := doc.Get("a")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := aField.Object(); err == nil {
		t.Fatal("number converted to object")
	}
	// Go reports the failed conversion directly, so there is no result wrapper
	// whose get_values could touch a default object.
}
