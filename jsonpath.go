package sj

import "github.com/sleepingeight/sj/internal/pointer"

// JSONPathToPointer converts a JSONPath expression to a JSON Pointer. An
// optional leading $, dot and bracket segments become /key steps with ~ and /
// escaped. Bracket-quoted keys lose their quotes. Malformed paths return an
// *Error with CodeInvalidJSONPointer. It allocates the converted pointer.
func JSONPathToPointer(path string) (string, error) {
	out, err := pointer.JSONPathToPointer(path)
	if err != nil {
		return out, errorFromInternal(err)
	}
	return out, nil
}
