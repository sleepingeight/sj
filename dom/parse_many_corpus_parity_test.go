package dom_test

import (
	"errors"
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/sleepingeight/sj/dom"
)

// This file mirrors tests/dom/parse_many_test.cpp. The C++ -a
// implementation-selection option has no Go equivalent.

// Though these files are not valid JSON, whether they should pass as ndjson
// after truncation is undefined.
func streamSkipListed(name string) bool {
	for _, skip := range []string{"fail36.json", "fail62.json", "fail63.json", "fail64.json"} {
		if strings.HasPrefix(name, skip) {
			return true
		}
	}
	return false
}

// Though these files are not valid JSON, parse_many is expected to succeed.
func streamWhiteListed(name string) bool {
	for _, white := range []string{
		"fail02.json", "fail08.json", "fail10.json", "fail32.json", "fail33.json",
		"fail52.json", "fail53.json", "fail54.json", "fail70.json", "fail74.json",
		"fail78.json", "fail79.json", "fail80.json",
	} {
		if strings.HasPrefix(name, white) {
			return true
		}
	}
	return false
}

func TestDOMCorpusParseManyParity(t *testing.T) {
	var p dom.Parser
	checked := 0
	for _, path := range corpusFiles(t, corpusDir) {
		name := filepath.Base(path)
		if !strings.HasSuffix(name, ".json") &&
			!strings.HasSuffix(name, ".ndjson") &&
			!strings.HasSuffix(name, ".jsonl") {
			continue
		}
		if streamSkipListed(name) {
			continue
		}
		data, err := os.ReadFile(path)
		if err != nil {
			t.Fatal(err)
		}
		checked++
		stream := p.ParseMany(data)
		var lastErr error
		for {
			_, err := stream.Next()
			if errors.Is(err, io.EOF) {
				break
			}
			lastErr = err
			if err != nil {
				break
			}
		}
		switch {
		case strings.Contains(name, "EXCLUDE"):
		case strings.HasPrefix(name, "pass") || streamWhiteListed(name):
			if lastErr != nil {
				t.Errorf("%s should pass but failed: %v", name, lastErr)
			}
		case strings.HasPrefix(name, "fail"):
			if lastErr == nil {
				t.Errorf("%s should fail but passed", name)
			}
		}
	}
	if checked == 0 {
		t.Fatal("no corpus files checked")
	}
}
