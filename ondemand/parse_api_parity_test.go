package ondemand_test

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/sleepingeight/sj"
	"github.com/sleepingeight/sj/ondemand"
)

// This file mirrors tests/ondemand/ondemand_parse_api_tests.cpp.

func TestOnDemandParseAPIEmptyFileParity(t *testing.T) {
	path := filepath.Join(t.TempDir(), "emptyondemand.txt")
	if err := os.WriteFile(path, nil, 0o644); err != nil {
		t.Fatal(err)
	}
	p := new(ondemand.Parser)
	if _, err := p.Load(path); sj.CodeOf(err) != sj.CodeEmpty {
		t.Fatalf("Load(empty) error = %v, want empty", err)
	}
}

func TestOnDemandParseAPIBasicParity(t *testing.T) {
	doc, err := new(ondemand.Parser).Iterate([]byte(`[1,2,3]`))
	if err != nil {
		t.Fatal(err)
	}
	if _, err := doc.Root().Array(); err != nil {
		t.Fatal(err)
	}
}

func TestOnDemandParseAPIPaddedParity(t *testing.T) {
	// "12" followed by 64 bytes of padding.
	buf := make([]byte, 2, 2+sj.Padding)
	copy(buf, "12")

	p := new(ondemand.Parser)
	// IteratePadded takes content plus padding in one slice.
	doc, err := p.IteratePadded(buf[:cap(buf)])
	if err != nil {
		t.Fatal(err)
	}
	if x, err := doc.Float64(); err != nil || x != 12 {
		t.Fatalf("value = %v, %v", x, err)
	}

	view := sj.NewPaddedView(buf, cap(buf))
	doc, err = p.IterateView(view)
	if err != nil {
		t.Fatal(err)
	}
	if x, err := doc.Float64(); err != nil || x != 12 {
		t.Fatalf("view value = %v, %v", x, err)
	}

	// A string with reserved capacity is also accepted.
	reserved := []byte("12")
	reserved = append(reserved, make([]byte, sj.Padding)...)
	reserved = reserved[:2]
	doc, err = p.IterateView(sj.PadWithReserve(reserved))
	if err != nil {
		t.Fatal(err)
	}
	if x, err := doc.Float64(); err != nil || x != 12 {
		t.Fatalf("reserved value = %v, %v", x, err)
	}
}

func TestOnDemandParseAPIInsufficientPaddingParity(t *testing.T) {
	buf := make([]byte, 2, 2+sj.Padding-1) // 63 bytes of padding
	copy(buf, "12")
	p := new(ondemand.Parser)
	if _, err := p.IterateView(
		sj.NewPaddedView(buf, len(buf)),
	); sj.CodeOf(
		err,
	) != sj.CodeInsufficientPadding {
		t.Fatalf("63 padding view error = %v", err)
	}
	if _, err := p.IterateView(
		sj.NewPaddedView(buf[:2], 2),
	); sj.CodeOf(
		err,
	) != sj.CodeInsufficientPadding {
		t.Fatalf("0 padding view error = %v", err)
	}

	// Plain byte input is copied and padded, so no capacity is required.
	if _, err := p.Iterate(
		[]byte("12345642314123421321321321321321312321321321321312"),
	); err != nil {
		t.Fatalf("plain input: %v", err)
	}
}

func TestOnDemandParseAPIDocumentReuseParity(t *testing.T) {
	good := []byte(`{"key": "value"}`)
	bad := []byte(`{"key": "value"`)
	unclosed := []byte(`{"coordinates:[{"x":1.1,"y":2.2,"z":3.3}]}`)

	p := new(ondemand.Parser)
	var doc ondemand.Document

	if _, err := p.IterateInto(&doc, good); err != nil {
		t.Fatal(err)
	}
	if raw, err := doc.RawJSON(); err != nil || string(raw) != `{"key": "value"}` {
		t.Fatalf("raw = %q, %v", raw, err)
	}

	// Second use of the same document storage.
	if _, err := p.IterateInto(&doc, good); err != nil {
		t.Fatal(err)
	}
	obj, err := doc.Root().Object()
	if err != nil {
		t.Fatal(err)
	}
	key, ok, err := obj.Next()
	if err != nil || !ok {
		t.Fatalf("Next = %v, %v", ok, err)
	}
	if name, _ := key.UnescapedKey(); name != "key" {
		t.Fatalf("key = %q", name)
	}

	// An unclosed string is either rejected at iterate time or when the
	// object is used, depending on the kernel.
	if _, err := p.IterateInto(&doc, unclosed); err == nil {
		obj, objErr := doc.Root().Object()
		if objErr != nil {
			t.Fatalf("object error = %v", objErr)
		}
		if _, err := obj.FindField("coordinates"); sj.CodeOf(err) != sj.CodeTape {
			t.Fatalf("field error = %v", err)
		}
	} else if sj.CodeOf(err) != sj.CodeUnclosedString {
		t.Fatalf("iterate error = %v", err)
	}

	// A truncated document parses lazily and fails on RawJSON.
	if _, err := p.IterateInto(&doc, bad); err != nil {
		t.Fatal(err)
	}
	if _, err := doc.RawJSON(); sj.CodeOf(err) != sj.CodeIncompleteArrayOrObject {
		t.Fatalf("truncated raw error = %v", err)
	}

	// A second document value is independent of the reused storage.
	var doc2 ondemand.Document
	if _, err := p.IterateInto(&doc2, good); err != nil {
		t.Fatal(err)
	}
	if raw, err := doc2.RawJSON(); err != nil || string(raw) != `{"key": "value"}` {
		t.Fatalf("doc2 raw = %q, %v", raw, err)
	}

	// Reusing after a failed document works.
	if _, err := p.IterateInto(&doc, good); err != nil {
		t.Fatal(err)
	}
	if raw, err := doc.RawJSON(); err != nil || string(raw) != `{"key": "value"}` {
		t.Fatalf("final raw = %q, %v", raw, err)
	}
}
