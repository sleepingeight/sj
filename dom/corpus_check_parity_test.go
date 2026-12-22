package dom_test

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/sleepingeight/sj/dom"
)

// This file mirrors tests/dom/jsoncheck.cpp and tests/dom/minefieldcheck.cpp.
// Both are directory drivers: the file name says whether the document must
// parse. The C++ -a implementation-selection option has no Go equivalent.

const corpusDir = "../testdata/corpus/jsonchecker"

func corpusFiles(t *testing.T, dir string) []string {
	t.Helper()
	paths, err := filepath.Glob(filepath.Join(dir, "*"))
	if err != nil {
		t.Fatal(err)
	}
	return paths
}

func TestDOMCorpusJSONCheckerParity(t *testing.T) {
	var p dom.Parser
	checked := 0
	for _, path := range corpusFiles(t, corpusDir) {
		name := filepath.Base(path)
		if !strings.HasSuffix(name, ".json") || strings.Contains(name, "EXCLUDE") {
			continue
		}
		data, err := os.ReadFile(path)
		if err != nil {
			t.Fatal(err)
		}
		_, parseErr := p.Parse(data)
		checked++
		switch {
		case strings.HasPrefix(name, "pass") && parseErr != nil:
			t.Errorf("%s should pass but failed: %v", name, parseErr)
		case strings.HasPrefix(name, "fail") && parseErr == nil:
			t.Errorf("%s should fail but passed", name)
		}
	}
	if checked == 0 {
		t.Fatal("no corpus files checked")
	}
}

func TestDOMCorpusMinefieldParity(t *testing.T) {
	var p dom.Parser
	checked := 0
	for _, path := range corpusFiles(t, filepath.Join(corpusDir, "minefield")) {
		name := filepath.Base(path)
		if !strings.HasSuffix(name, ".json") || len(name) < 2 || name[1] != '_' {
			continue
		}
		data, err := os.ReadFile(path)
		if err != nil {
			t.Fatal(err)
		}
		_, parseErr := p.Parse(data)
		checked++
		switch name[0] {
		case 'i':
			// Ignored: either outcome is acceptable.
		case 'y':
			if parseErr != nil {
				t.Errorf("%s should pass but failed: %v", name, parseErr)
			}
		case 'n':
			if parseErr == nil {
				t.Errorf("%s should fail but passed", name)
			}
		}
	}
	if checked == 0 {
		t.Fatal("no minefield files checked")
	}
}
