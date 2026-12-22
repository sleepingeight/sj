package fractured_test

import (
	"testing"

	"github.com/sleepingeight/sj/internal/fractured"
)

// TestFracturedReflectionWorkflow ports reflection_workflow_test from
// tests/fractured_json_tests.cpp. The C++ test simulates the workflow
// to_json_string -> fractured_json_string and re-parses the result with custom
// options. It is the one C++ case not already covered by parity_test.go.
func TestFracturedReflectionWorkflow(t *testing.T) {
	minified := `{"users":[{"id":1,"name":"Alice","active":true},` +
		`{"id":2,"name":"Bob","active":false}],"total":2}`

	formatted := formatTestString(minified, fractured.DefaultOptions())
	fracturedJSONCheckValid(t, "reflection workflow default", formatted)

	opts := fractured.DefaultOptions()
	opts.IndentSpaces = 2
	opts.SimpleBracketPadding = false
	formatted = formatTestString(minified, opts)
	fracturedJSONCheckValid(t, "reflection workflow custom options", formatted)
}
