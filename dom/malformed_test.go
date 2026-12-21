package dom_test

import (
	"testing"

	"github.com/sleepingeight/sj"
	"github.com/sleepingeight/sj/dom"
)

func TestDOMMalformedValueErrorParity(t *testing.T) {
	for _, input := range []string{"xyz", "]", "}", ",", ":", "[x]", `{"x":z}`} {
		t.Run("tape_"+input, func(t *testing.T) {
			var parser dom.Parser
			_, err := parser.Parse([]byte(input))
			if err == nil || sj.CodeOf(err) != sj.CodeTape {
				t.Fatalf("Parse(%q): error=%v, want tape error", input, err)
			}
		})
	}
	for _, input := range []string{"12x", "1e", "-"} {
		t.Run("number_"+input, func(t *testing.T) {
			var parser dom.Parser
			_, err := parser.Parse([]byte(input))
			if err == nil || sj.CodeOf(err) != sj.CodeNumber {
				t.Fatalf("Parse(%q): error=%v, want number error", input, err)
			}
		})
	}
}
