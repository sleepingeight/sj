package ondemand_test

// Ports tests/ondemand/ondemand_visit_tests.cpp.
//
// Every case in the C++ file drives doc.visit(), parser.visit() or
// value.visit() with a visitor object. The Go on-demand package has no
// visitor API: there is no Visit method on Document, Value, Object or Array,
// and no parser-level one-pass walk. The tests also assert std::string_view
// aliasing into the input, which Go strings do not expose, and exception
// propagation from a visitor, which Go does not have. The DOM-agreement cases
// duplicate the corpus and validate parity tests that already exist.
//
// The runtime behaviors that do have a Go API are covered elsewhere:
// validation by validate_parity_test.go, string decoding by
// key_string_parity_test.go and scalar_parity_test.go, and raw tokens by
// tostring_parity_test.go.
//
// No C++ symbol of this file has a direct Go equivalent.

import "testing"

func TestOnDemandVisitParity(t *testing.T) {
	t.Skip("no Visit/visitor API in Go ondemand")
}
