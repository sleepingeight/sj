package dom_test

import (
	"testing"

	"github.com/sleepingeight/sj/dom"
)

// This file mirrors tests/dom/extracting_values_example.cpp: parse a lone
// number and extract it as a double.

func TestDOMExtractingValuesExampleParity(t *testing.T) {
	var p dom.Parser
	root, err := p.Parse([]byte("1.2"))
	if err != nil {
		t.Fatal(err)
	}
	value, err := root.Float64()
	if err != nil {
		t.Fatal(err)
	}
	if value != 1.2 {
		t.Fatalf("parsed %v, want 1.2", value)
	}
}
