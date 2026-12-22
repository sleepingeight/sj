package sj_test

import (
	"path/filepath"
	"testing"

	"github.com/sleepingeight/sj"
	"github.com/sleepingeight/sj/dom"
)

// TestMinifyCPPFileMinifyParity ports load_minify from tests/minify_tests.cpp:
// minify a parsed document, re-parse the result, and require the second
// minified form to be identical.
func TestMinifyCPPFileMinifyParity(t *testing.T) {
	paths, err := filepath.Glob(filepath.Join("testdata", "corpus", "jsonchecker", "pass*.json"))
	if err != nil || len(paths) == 0 {
		t.Skip("no corpus files")
	}
	if len(paths) > 5 {
		paths = paths[:5]
	}
	var p dom.Parser
	for _, path := range paths {
		el, err := p.Load(path)
		if err != nil {
			t.Fatalf("%s: %v", path, err)
		}
		serial1, err := el.MarshalJSON()
		if err != nil {
			t.Fatalf("%s: %v", path, err)
		}
		minified1, err := sj.MinifyString(serial1)
		if err != nil {
			t.Fatalf("%s: minify: %v", path, err)
		}
		el, err = p.Parse(minified1)
		if err != nil {
			t.Fatalf("%s: reparse: %v", path, err)
		}
		serial2, err := el.MarshalJSON()
		if err != nil {
			t.Fatalf("%s: %v", path, err)
		}
		minified2, err := sj.MinifyString(serial2)
		if err != nil {
			t.Fatalf("%s: minify: %v", path, err)
		}
		if string(minified1) != string(minified2) {
			t.Fatalf("%s: minified round trip differs", path)
		}
	}
}
