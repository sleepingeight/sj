package ondemand_test

import (
	"strings"
	"testing"

	"github.com/sleepingeight/sj"
	"github.com/sleepingeight/sj/ondemand"
)

// This file mirrors tests/ondemand/ondemand_key_string_tests.cpp. The C++
// raw_json_string comparators (is_equal, unsafe_is_equal) have no Go
// equivalent; EscapedKey covers the raw key bytes that are exposed.

func TestOnDemandKeyStringKeyValueParity(t *testing.T) {
	json := `{ "1": "1", "2": "2", "3": "3", "abc": "abc", "\u0075": "\u0075" }`
	doc, err := new(ondemand.Parser).Iterate([]byte(json))
	if err != nil {
		t.Fatal(err)
	}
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
		key, err := field.UnescapedKey()
		if err != nil {
			t.Fatal(err)
		}
		value, err := field.Value().String()
		if err != nil {
			t.Fatal(err)
		}
		if key != value {
			t.Fatalf("key %q != value %q", key, value)
		}
		count++
	}
	if count != 5 {
		t.Fatalf("fields = %d, want 5", count)
	}
}

func TestOnDemandKeyStringEscapedKeyParity(t *testing.T) {
	json := "{ \"1\": \"1\", \"2\"   : \"2\", \"3\" \t : \"3\", " +
		"\"abc\"\n\t\n: \"abc\", \"\\u0075\": \"\\\\u0075\" }"
	doc, err := new(ondemand.Parser).Iterate([]byte(json))
	if err != nil {
		t.Fatal(err)
	}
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
		value, err := field.Value().String()
		if err != nil {
			t.Fatal(err)
		}
		if key := field.EscapedKey(); key != value {
			t.Fatalf("escaped key %q != value %q", key, value)
		}
		count++
	}
	if count != 5 {
		t.Fatalf("fields = %d, want 5", count)
	}
}

func TestOnDemandKeyStringAfterValueConsumedParity(t *testing.T) {
	json := `{"name":"Alice","tags":["x","y"],"age" :42,"obj":{"a":1}}`
	expectedKeys := []string{"name", "tags", "age", "obj"}
	expectedTokens := []string{`"name"`, `"tags"`, `"age" `, `"obj"`}

	doc, err := new(ondemand.Parser).Iterate([]byte(json))
	if err != nil {
		t.Fatal(err)
	}
	obj, err := doc.Root().Object()
	if err != nil {
		t.Fatal(err)
	}
	i := 0
	for {
		field, ok, err := obj.Next()
		if err != nil {
			t.Fatal(err)
		}
		if !ok {
			break
		}
		if i >= 4 {
			t.Fatalf("extra field %d", i)
		}
		// Consume the value before looking at the key.
		switch i {
		case 0:
			if name, err := field.Value().String(); err != nil || name != "Alice" {
				t.Fatalf("name = %q, %v", name, err)
			}
		case 2:
			if age, err := field.Value().Int64(); err != nil || age != 42 {
				t.Fatalf("age = %d, %v", age, err)
			}
		default:
			if _, err := field.Value().RawJSON(); err != nil {
				t.Fatal(err)
			}
		}
		if got := field.EscapedKey(); got != expectedKeys[i] {
			t.Fatalf("escaped key[%d] = %q, want %q", i, got, expectedKeys[i])
		}
		if got := string(field.RawToken()); got != expectedTokens[i] {
			t.Fatalf("raw token[%d] = %q, want %q", i, got, expectedTokens[i])
		}
		i++
	}
	if i != 4 {
		t.Fatalf("fields = %d, want 4", i)
	}
}

func TestOnDemandKeyStringBackslashParity(t *testing.T) {
	json := `{"\"admin":true,"\\":1}`
	p := new(ondemand.Parser)
	doc, err := p.Iterate([]byte(json))
	if err != nil {
		t.Fatal(err)
	}
	if _, err := doc.FindField(`\`); sj.CodeOf(err) != sj.CodeNoSuchField {
		t.Fatalf("FindField(one backslash) error = %v", err)
	}

	doc, err = p.Iterate([]byte(json))
	if err != nil {
		t.Fatal(err)
	}
	val, err := doc.FindFieldUnordered(`\\`)
	if err != nil {
		t.Fatal(err)
	}
	if x, err := val.Int64(); err != nil || x != 1 {
		t.Fatalf("value = %d, %v", x, err)
	}

	doc, err = p.Iterate([]byte(json))
	if err != nil {
		t.Fatal(err)
	}
	if _, err := doc.AtPointer(`/\`); sj.CodeOf(err) != sj.CodeNoSuchField {
		t.Fatalf("AtPointer error = %v", err)
	}

	doc, err = p.Iterate([]byte(json))
	if err != nil {
		t.Fatal(err)
	}
	obj, err := doc.Root().Object()
	if err != nil {
		t.Fatal(err)
	}
	field, ok, err := obj.Next()
	if err != nil || !ok {
		t.Fatalf("Next = %v, %v", ok, err)
	}
	if key := field.EscapedKey(); key != `\"admin` {
		t.Fatalf("escaped key = %q", key)
	}
}

func TestOnDemandKeyStringUnescapedQuoteParity(t *testing.T) {
	json := `{"a":1,"token":"s3cr3t"}`
	target := `token":`
	p := new(ondemand.Parser)
	for name, lookup := range map[string]func(*ondemand.Document) error{
		"find_field": func(d *ondemand.Document) error {
			_, err := d.FindField(target)
			return err
		},
		"find_field_unordered": func(d *ondemand.Document) error {
			_, err := d.FindFieldUnordered(target)
			return err
		},
		"at_pointer": func(d *ondemand.Document) error {
			_, err := d.AtPointer(`/token":`)
			return err
		},
		"at_path": func(d *ondemand.Document) error {
			_, err := d.AtPath(`$.token":`)
			return err
		},
	} {
		doc, err := p.Iterate([]byte(json))
		if err != nil {
			t.Fatal(err)
		}
		if code := sj.CodeOf(lookup(doc)); code != sj.CodeNoSuchField {
			t.Fatalf("%s error = %v, want no such field", name, code)
		}
	}

	doc, err := p.Iterate([]byte(json))
	if err != nil {
		t.Fatal(err)
	}
	if _, err := doc.FindField(`a":1,"token`); sj.CodeOf(err) != sj.CodeNoSuchField {
		t.Fatalf("compound target error = %v", err)
	}
	doc, err = p.Iterate([]byte(json))
	if err != nil {
		t.Fatal(err)
	}
	tokenField, err := doc.FindField("token")
	if err != nil {
		t.Fatal(err)
	}
	if s, err := tokenField.String(); err != nil || s != "s3cr3t" {
		t.Fatalf("token = %q, %v", s, err)
	}

	// The same with the quote first, against an empty key.
	doc, err = p.Iterate([]byte(`{"":"x"}`))
	if err != nil {
		t.Fatal(err)
	}
	if _, err := doc.FindField(`":"`); sj.CodeOf(err) != sj.CodeNoSuchField {
		t.Fatalf("empty key target error = %v", err)
	}

	// A key holding an escaped quote still matches its raw form.
	doc, err = p.Iterate([]byte(`{"a\"b":3}`))
	if err != nil {
		t.Fatal(err)
	}
	val, err := doc.FindField(`a\"b`)
	if err != nil {
		t.Fatal(err)
	}
	if x, err := val.Int64(); err != nil || x != 3 {
		t.Fatalf("value = %d, %v", x, err)
	}
}

func TestOnDemandKeyStringWhitespaceParity(t *testing.T) {
	json := "{\"a\" :1, \"token\" \t\n: \"s3cr3t\", \"b\\\"\" : 2 }"
	badTargets := []string{
		`token" \t\n: `,
		`token" \t\n:`,
		`token"`,
		`a" :1, `,
		`b\\\"\" : `,
		`b\\`,
	}
	p := new(ondemand.Parser)
	for _, target := range badTargets {
		doc, err := p.Iterate([]byte(json))
		if err != nil {
			t.Fatal(err)
		}
		if _, err := doc.FindField(target); sj.CodeOf(err) != sj.CodeNoSuchField {
			t.Fatalf("FindField(%q) error = %v", target, err)
		}
		doc, err = p.Iterate([]byte(json))
		if err != nil {
			t.Fatal(err)
		}
		if _, err := doc.FindFieldUnordered(target); sj.CodeOf(err) != sj.CodeNoSuchField {
			t.Fatalf("FindFieldUnordered(%q) error = %v", target, err)
		}
	}

	doc, err := p.Iterate([]byte(json))
	if err != nil {
		t.Fatal(err)
	}
	if val, err := doc.FindField("a"); err != nil {
		t.Fatal(err)
	} else if x, _ := val.Int64(); x != 1 {
		t.Fatalf("a = %d", x)
	}
	if val, err := doc.FindField("token"); err != nil {
		t.Fatal(err)
	} else if s, _ := val.String(); s != "s3cr3t" {
		t.Fatalf("token = %q", s)
	}
	if val, err := doc.FindField(`b\"`); err != nil {
		t.Fatal(err)
	} else if x, _ := val.Int64(); x != 2 {
		t.Fatalf("b = %d", x)
	}

	// Out of order: unordered lookup wraps around to earlier fields.
	doc, err = p.Iterate([]byte(json))
	if err != nil {
		t.Fatal(err)
	}
	if val, err := doc.FindFieldUnordered(`b\"`); err != nil {
		t.Fatal(err)
	} else if x, _ := val.Int64(); x != 2 {
		t.Fatalf("b = %d", x)
	}
	if _, err := doc.FindFieldUnordered(`token" \t\n: `); sj.CodeOf(err) != sj.CodeNoSuchField {
		t.Fatalf("token target error = %v", err)
	}
	if val, err := doc.FindFieldUnordered("token"); err != nil {
		t.Fatal(err)
	} else if s, _ := val.String(); s != "s3cr3t" {
		t.Fatalf("token = %q", s)
	}
	if _, err := doc.FindFieldUnordered(`a" :1, `); sj.CodeOf(err) != sj.CodeNoSuchField {
		t.Fatalf("a target error = %v", err)
	}
	if val, err := doc.FindFieldUnordered("a"); err != nil {
		t.Fatal(err)
	} else if x, _ := val.Int64(); x != 1 {
		t.Fatalf("a = %d", x)
	}
}

func TestOnDemandKeyStringLongKeyParity(t *testing.T) {
	longKey := strings.Repeat("k", 100)
	json := `{"` + longKey + `":"v","` + longKey + `x" : "w"}`
	p := new(ondemand.Parser)
	for _, target := range []string{longKey + `":`, longKey + `x" : `, longKey + `"`} {
		doc, err := p.Iterate([]byte(json))
		if err != nil {
			t.Fatal(err)
		}
		if _, err := doc.FindFieldUnordered(target); sj.CodeOf(err) != sj.CodeNoSuchField {
			t.Fatalf("target %d error = %v", len(target), err)
		}
	}
	doc, err := p.Iterate([]byte(json))
	if err != nil {
		t.Fatal(err)
	}
	val, err := doc.FindFieldUnordered(longKey + "x")
	if err != nil {
		t.Fatal(err)
	}
	if s, err := val.String(); err != nil || s != "w" {
		t.Fatalf("value = %q, %v", s, err)
	}
	val, err = doc.FindFieldUnordered(longKey)
	if err != nil {
		t.Fatal(err)
	}
	if s, err := val.String(); err != nil || s != "v" {
		t.Fatalf("value = %q, %v", s, err)
	}
}
