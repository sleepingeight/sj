package ondemand

import (
	"errors"
	"testing"

	"github.com/sleepingeight/sj"
	"github.com/sleepingeight/sj/internal/sjerr"
)

func TestValueTypeMapping(t *testing.T) {
	inputs := []struct {
		json string
		want Type
	}{
		{`null`, TypeNull},
		{`true`, TypeBool},
		{`false`, TypeBool},
		{`0`, TypeNumber},
		{`-1.5`, TypeNumber},
		{`"text"`, TypeString},
		{`[]`, TypeArray},
		{`{}`, TypeObject},
	}
	for _, tt := range inputs {
		b := []byte(tt.json)
		idx := []uint32{0, uint32(len(b)), uint32(len(b))}
		var it iterator
		it.reset(b, len(b), idx, defaultMaxDepth)
		v := Value{it: &it, start: 0}
		if got, err := v.Type(); err != nil || got != tt.want {
			t.Fatalf("Type(%q) = %v, %v; want %v", tt.json, got, err, tt.want)
		}
		if got, want := v.IsScalar(), tt.want != TypeArray && tt.want != TypeObject; got != want {
			t.Fatalf("IsScalar(%q) = %v, want %v", tt.json, got, want)
		}
	}
}

func TestIteratorHelpersAndDeadState(t *testing.T) {
	b := []byte(`{"a":1}`)
	idx := []uint32{0, 1, 2, 3, 4, uint32(len(b)), uint32(len(b))}
	var it iterator
	it.reset(b, len(b), idx, 4)
	if it.isDead() || it.count() != len(idx)-2 {
		t.Fatal("bad initial iterator state")
	}
	if got := it.at(0); got != 0 {
		t.Fatalf("at(0) = %d", got)
	}
	if got := it.at(it.count()); got != len(b) {
		t.Fatalf("sentinel at(count) = %d, want %d", got, len(b))
	}
	if got := it.at(it.count() + 100); got != len(b) {
		t.Fatalf("out-of-range at() = %d, want %d", got, len(b))
	}
	if got := it.byteAt(0); got != '{' {
		t.Fatalf("byteAt(0) = %q", got)
	}
	it.markDead()
	if !it.isDead() || it.maxDepth&depthMask != 4 {
		t.Fatal("markDead changed depth bits or failed")
	}
}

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
	if err := errAt(sjerr.CodeOK, 12); err != nil {
		t.Fatalf("errAt(OK) = %v, want nil", err)
	}
	err := errAt(sjerr.CodeTape, 99)
	if sj.CodeOf(err) != sj.CodeTape {
		t.Fatalf("errAt(Tape, 99) code = %v", sj.CodeOf(err))
	}
	if e, ok := errors.AsType[*sj.Error](err); !ok || e.Offset != 99 {
		t.Fatalf("errAt(Tape, 99) = %v, want offset 99", err)
	}
}
