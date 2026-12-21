package dom_test

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/sleepingeight/sj/dom"
)

func readDOMFixture(t *testing.T, path string) []byte {
	t.Helper()
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("read %s: %v", path, err)
	}
	return data
}

func parseDOMFixtureRoundTrip(t *testing.T, name string, data []byte) {
	t.Helper()
	var parser dom.Parser
	root, err := parser.Parse(data)
	if err != nil {
		t.Fatalf("%s: DOM parse failed: %v", name, err)
	}
	out, err := root.MarshalJSON()
	if err != nil {
		t.Fatalf("%s: MarshalJSON failed: %v", name, err)
	}
	var reparse dom.Parser
	root2, err := reparse.Parse(out)
	if err != nil {
		t.Fatalf("%s: reparse serialized output: %v", name, err)
	}
	out2, err := root2.MarshalJSON()
	if err != nil {
		t.Fatalf("%s: re-marshal output: %v", name, err)
	}
	if string(out) != string(out2) {
		t.Fatalf("%s: serialized output changed after reparse", name)
	}
}

func TestDOMJSONCheckerPass(t *testing.T) {
	files, err := filepath.Glob("../testdata/corpus/jsonchecker/pass*.json")
	if err != nil || len(files) == 0 {
		t.Fatalf("pass corpus missing: files=%d err=%v", len(files), err)
	}
	for _, file := range files {
		name := filepath.Base(file)
		t.Run(name, func(t *testing.T) {
			parseDOMFixtureRoundTrip(t, name, readDOMFixture(t, file))
		})
	}
}

func TestDOMJSONCheckerFail(t *testing.T) {
	files, err := filepath.Glob("../testdata/corpus/jsonchecker/fail*.json")
	if err != nil || len(files) == 0 {
		t.Fatalf("fail corpus missing: files=%d err=%v", len(files), err)
	}
	checked := 0
	for _, file := range files {
		name := filepath.Base(file)
		if strings.Contains(name, "_EXCLUDE") {
			continue
		}
		checked++
		t.Run(name, func(t *testing.T) {
			var parser dom.Parser
			if _, err := parser.Parse(readDOMFixture(t, file)); err == nil {
				t.Fatalf("%s: DOM parse unexpectedly succeeded", name)
			}
		})
	}
	if checked == 0 {
		t.Fatal("no fail fixtures checked")
	}
}

func TestDOMMinefield(t *testing.T) {
	ys, err := filepath.Glob("../testdata/corpus/jsonchecker/minefield/y_*.json")
	if err != nil || len(ys) == 0 {
		t.Fatalf("minefield pass corpus missing: files=%d err=%v", len(ys), err)
	}
	ns, err := filepath.Glob("../testdata/corpus/jsonchecker/minefield/n_*.json")
	if err != nil || len(ns) == 0 {
		t.Fatalf("minefield fail corpus missing: files=%d err=%v", len(ns), err)
	}
	for _, file := range ys {
		name := filepath.Base(file)
		t.Run("y/"+name, func(t *testing.T) {
			parseDOMFixtureRoundTrip(t, name, readDOMFixture(t, file))
		})
	}
	for _, file := range ns {
		name := filepath.Base(file)
		t.Run("n/"+name, func(t *testing.T) {
			var parser dom.Parser
			if _, err := parser.Parse(readDOMFixture(t, file)); err == nil {
				t.Fatalf("%s: DOM parse unexpectedly succeeded", name)
			}
		})
	}
}
