package encode

import (
	"bytes"
	stdjson "encoding/json"
	"testing"
)

type embInner struct {
	E string `json:"e"`
	A int
}

type embOuter struct {
	embInner
	X bool
}

type embOuterTag struct {
	embInner `json:"inner"`
	X        bool
}

type embPtrOuter struct {
	*embInner
	X bool
}

type embDeep struct {
	embInner
	Deep int
}

type embMid struct {
	embDeep
	Mid int
}

type embConflictA struct {
	embInner
	A string
}

type embConflictB struct {
	embInner
	embOther
}

type embOther struct {
	A int
	O string
}

type embTaggedConflict struct {
	embInner
	A string `json:"A"`
}

func jsonEqual(t *testing.T, v any) {
	t.Helper()
	got, err := Marshal(v)
	if err != nil {
		t.Fatalf("Marshal(%T): %v", v, err)
	}
	var buf bytes.Buffer
	enc := stdjson.NewEncoder(&buf)
	if err := enc.Encode(v); err != nil {
		t.Fatalf("std Encode(%T): %v", v, err)
	}
	want := bytes.TrimRight(buf.Bytes(), "\n")
	if !bytes.Equal(got, want) {
		t.Fatalf("Marshal(%T)\n got %s\nwant %s", v, got, want)
	}
}

func TestEmbeddedStructFlattening(t *testing.T) {
	jsonEqual(t, embOuter{E: "x", A: 1, X: true})
	jsonEqual(t, embOuterTag{E: "x", A: 1, X: true})
	jsonEqual(t, embPtrOuter{embInner: &embInner{E: "x", A: 1}, X: true})
	jsonEqual(t, embPtrOuter{embInner: nil, X: true})
	jsonEqual(t, embMid{E: "e", A: 2, Deep: 3, Mid: 4})
	jsonEqual(t, embConflictA{embInner: embInner{E: "x", A: 1}, A: "y"})
	jsonEqual(t, embConflictB{embInner: embInner{E: "x", A: 1}, embOther: embOther{A: 2, O: "o"}})
	jsonEqual(t, embTaggedConflict{embInner: embInner{E: "x", A: 1}, A: "y"})
}

func TestEmbeddedStructOmitEmptyAndQuoted(t *testing.T) {
	type inner struct {
		S string `json:"s,omitempty"`
		N int    `json:"n,omitempty,string"`
	}
	type outer struct {
		inner
	}
	jsonEqual(t, outer{})
	jsonEqual(t, outer{S: "v", N: 7})
	jsonEqual(t, outer{S: "a<b"})
}
