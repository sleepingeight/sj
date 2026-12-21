package dom

import (
	"testing"

	"github.com/sleepingeight/sj"
	"github.com/sleepingeight/sj/internal/sjerr"
)

func TestStaticErrorPreservesExactCode(t *testing.T) {
	for c := range int(sjerr.CodeNumCodes) {
		code := sjerr.Code(c)
		err := staticError(code)
		if err == nil {
			t.Fatalf("staticError(%v) = nil", code)
		}
		if sj.CodeOf(err) != sj.Code(code) {
			t.Fatalf("staticError(%v) code = %v, want %v", code, sj.CodeOf(err), code)
		}
		if err.Offset != -1 {
			t.Fatalf("staticError(%v) offset = %d, want -1", code, err.Offset)
		}
		if again := staticError(code); err != again {
			t.Fatalf("staticError(%v) did not reuse shared value", code)
		}
	}
	if got := staticError(sjerr.Code(-1)); sj.CodeOf(got) != sj.Code(-1) {
		t.Fatalf("negative code mapped to %v", sj.CodeOf(got))
	}
}
