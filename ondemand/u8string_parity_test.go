package ondemand_test

import (
	"errors"
	"io"
	"testing"

	"github.com/sleepingeight/sj"
	"github.com/sleepingeight/sj/ondemand"
)

// This file mirrors the applicable runtime cases of
// tests/ondemand/ondemand_u8string_tests.cpp. The C++ char8_t overloads
// (std::u8string, std::u8string_view, allow_replacement, optional/container
// templates) have no Go equivalent: Go strings are UTF-8 bytes, so the plain
// String/UnescapedKey accessors cover the same content.

const u8BasicJSON = `{ "make": "Toyota", "key": "caf\u00e9", "tags": ["a", "b"] }`

func TestOnDemandU8StringValueParity(t *testing.T) {
	doc, _ := numberDoc(t, u8BasicJSON)
	makeValue, err := doc.FindFieldUnordered("make")
	if err != nil {
		t.Fatal(err)
	}
	if got, err := makeValue.String(); err != nil || got != "Toyota" {
		t.Fatalf("make = %q, %v", got, err)
	}

	doc, _ = numberDoc(t, u8BasicJSON)
	makeValue, err = doc.FindFieldUnordered("make")
	if err != nil {
		t.Fatal(err)
	}
	if got, err := makeValue.StringBytes(); err != nil || string(got) != "Toyota" || len(got) != 6 {
		t.Fatalf("make bytes = %q, %v", got, err)
	}

	// "caf\u00e9" unescapes to five UTF-8 bytes.
	doc, _ = numberDoc(t, u8BasicJSON)
	keyValue, err := doc.FindFieldUnordered("key")
	if err != nil {
		t.Fatal(err)
	}
	if got, err := keyValue.String(); err != nil || got != "café" || len(got) != 5 {
		t.Fatalf("key = %q (len %d), %v", got, len(got), err)
	}

	// The byte accessor returns exactly the same bytes as String.
	doc, _ = numberDoc(t, u8BasicJSON)
	keyValue, err = doc.FindFieldUnordered("key")
	if err != nil {
		t.Fatal(err)
	}
	narrow, err := keyValue.String()
	if err != nil {
		t.Fatal(err)
	}
	doc, _ = numberDoc(t, u8BasicJSON)
	keyValue, err = doc.FindFieldUnordered("key")
	if err != nil {
		t.Fatal(err)
	}
	wide, err := keyValue.StringBytes()
	if err != nil {
		t.Fatal(err)
	}
	if string(wide) != narrow {
		t.Fatalf("bytes = %q, string = %q", wide, narrow)
	}

	// A number is not a string.
	doc, _ = numberDoc(t, `{ "n": 1 }`)
	nValue, err := doc.FindFieldUnordered("n")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := nValue.String(); sj.CodeOf(err) != sj.CodeIncorrectType {
		t.Fatalf("number String error = %v, want incorrect type", err)
	}
}

func TestOnDemandU8StringReplacementParity(t *testing.T) {
	// The default (no replacement) rejects an unpaired surrogate. C++'s
	// allow_replacement overload has no Go equivalent.
	const json = `{ "deviceId": "431924697b\udff0L\u0001Y" }`
	doc, _ := numberDoc(t, json)
	idValue, err := doc.FindFieldUnordered("deviceId")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := idValue.String(); sj.CodeOf(err) != sj.CodeString {
		t.Fatalf("unpaired surrogate error = %v, want string", err)
	}
}

func TestOnDemandU8StringDocumentParity(t *testing.T) {
	doc, _ := numberDoc(t, `"a document that is just a string"`)
	if got, err := doc.String(); err != nil || got != "a document that is just a string" {
		t.Fatalf("document = %q, %v", got, err)
	}

	p := new(ondemand.Parser)
	doc, err := p.Iterate([]byte(`"hello"`))
	if err != nil {
		t.Fatal(err)
	}
	if got, err := doc.String(); err != nil || got != "hello" {
		t.Fatalf("hello = %q, %v", got, err)
	}
	if _, err := p.Iterate(nil); sj.CodeOf(err) != sj.CodeEmpty {
		t.Fatalf("empty document error = %v, want empty", err)
	}
}

func TestOnDemandU8StringStreamParity(t *testing.T) {
	p := new(ondemand.Parser)
	stream := p.IterateMany([]byte(`"one" "two" "three"`))
	want := []string{"one", "two", "three"}
	count := 0
	for {
		doc, err := stream.Next()
		if errors.Is(err, io.EOF) {
			break
		}
		if err != nil {
			t.Fatal(err)
		}
		if count >= len(want) {
			t.Fatalf("more documents than expected")
		}
		got, err := doc.String()
		if err != nil || got != want[count] {
			t.Fatalf("document %d = %q, %v; want %q", count, got, err, want[count])
		}
		count++
	}
	if count != len(want) {
		t.Fatalf("documents = %d, want %d", count, len(want))
	}
}

func TestOnDemandU8StringFieldKeyParity(t *testing.T) {
	doc, _ := numberDoc(t, `{ "caf\u00e9": "value" }`)
	obj, err := doc.Root().Object()
	if err != nil {
		t.Fatal(err)
	}
	count := 0
	for {
		field, ok, err := obj.Next()
		if err != nil {
			t.Fatal(err)
		}
		if !ok {
			break
		}
		// EscapedKey is the raw, still escaped key.
		if got := field.EscapedKey(); got != `caf\u00e9` {
			t.Fatalf("escaped key = %q", got)
		}
		if got, err := field.UnescapedKey(); err != nil || got != "café" {
			t.Fatalf("unescaped key = %q, %v", got, err)
		}
		count++
	}
	if count != 1 {
		t.Fatalf("fields = %d, want 1", count)
	}
}

func TestOnDemandU8StringNarrowTypesStillWorkParity(t *testing.T) {
	doc, _ := numberDoc(t, u8BasicJSON)
	makeValue, err := doc.FindFieldUnordered("make")
	if err != nil {
		t.Fatal(err)
	}
	if got, err := ondemand.Get[string](makeValue); err != nil || got != "Toyota" {
		t.Fatalf("Get[string] = %q, %v", got, err)
	}

	doc, _ = numberDoc(t, u8BasicJSON)
	tagsValue, err := doc.FindFieldUnordered("tags")
	if err != nil {
		t.Fatal(err)
	}
	tags, err := ondemand.Get[[]string](tagsValue)
	if err != nil {
		t.Fatal(err)
	}
	if len(tags) != 2 || tags[0] != "a" || tags[1] != "b" {
		t.Fatalf("tags = %v", tags)
	}
}
