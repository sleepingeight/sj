package ondemand

import (
	"fmt"
	"strings"
	"testing"

	"github.com/sleepingeight/sj"
)

func TestOnDemandFindFieldIsOrderSensitive(t *testing.T) {
	doc, _ := parseODForTest(t, `{"x":1,"y":2,"z":3}`, 0)
	z, err := doc.FindField("z")
	if err != nil {
		t.Fatal(err)
	}
	if got, err := z.Int64(); err != nil || got != 3 {
		t.Fatalf("z=%d err=%v", got, err)
	}
	if _, err := doc.FindField("x"); sj.CodeOf(err) != sj.CodeNoSuchField {
		t.Fatalf("reverse lookup x error=%v, want no such field", err)
	}
	if _, err := doc.FindFieldUnordered("x"); err != nil {
		t.Fatalf("unordered lookup after cursor end: %v", err)
	}

	doc, _ = parseODForTest(t, `{"x":1,"y":2,"z":3}`, 0)
	object, err := doc.Root().Object()
	if err != nil {
		t.Fatal(err)
	}
	if _, err := object.FindField("x"); err != nil {
		t.Fatal(err)
	}
	if _, err := object.FindField("z"); err != nil {
		t.Fatalf("forward lookup z: %v", err)
	}
	if _, err := object.FindField("y"); sj.CodeOf(err) != sj.CodeNoSuchField {
		t.Fatalf("reverse lookup y error=%v, want no such field", err)
	}
}

func TestOnDemandFindFieldUnorderedAndRawKeys(t *testing.T) {
	doc, _ := parseODForTest(t, `{"x":1,"y":2,"z":3}`, 0)
	for _, key := range []string{"z", "x", "y"} {
		if _, err := doc.FindFieldUnordered(key); err != nil {
			t.Fatalf("unordered lookup %q: %v", key, err)
		}
	}

	doc, _ = parseODForTest(t, `{"a":1,"\u0062":2,"c":3}`, 0)
	if _, err := doc.FindFieldUnordered("b"); sj.CodeOf(err) != sj.CodeNoSuchField {
		t.Fatalf("decoded-key lookup error=%v, want no such field", err)
	}
	value, err := doc.FindFieldUnordered(`\u0062`)
	if err != nil {
		t.Fatalf("raw escaped-key lookup: %v", err)
	}
	if got, err := value.Int64(); err != nil || got != 2 {
		t.Fatalf("raw escaped-key value=%d err=%v", got, err)
	}
}

func TestObjectTraversalFieldsAndRange(t *testing.T) {
	doc, _ := parseODForTest(t, `{"a":1,"b":"two","c":true}`, 0)
	root, err := doc.Root().Object()
	if err != nil {
		t.Fatal(err)
	}
	var nextKeys []string
	for {
		field, ok, err := root.Next()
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
		nextKeys = append(nextKeys, key)
		keyBytes, err := field.UnescapedKeyBytes()
		if err != nil || string(keyBytes) != key {
			t.Fatalf("UnescapedKeyBytes(%q) = %q, %v", key, keyBytes, err)
		}
	}
	if got := strings.Join(nextKeys, ","); got != "a,b,c" {
		t.Fatalf("Next keys = %s", got)
	}

	var rangeKeys []string
	if err := root.Range(func(f Field) bool {
		key, err := f.UnescapedKey()
		if err != nil {
			t.Fatal(err)
		}
		rangeKeys = append(rangeKeys, key)
		return true
	}); err != nil {
		t.Fatal(err)
	}
	if got := strings.Join(rangeKeys, ","); got != "a,b,c" {
		t.Fatalf("Range keys = %s", got)
	}
	// Early stop.
	count := 0
	if err := root.Range(func(Field) bool {
		count++
		return false
	}); err != nil || count != 1 {
		t.Fatalf("early stop count=%d err=%v", count, err)
	}

	doc, _ = parseODForTest(t, `{"a\nb":1,"\u00e9":2}`, 0)
	root, _ = doc.Root().Object()
	field, ok, err := root.Next()
	if err != nil || !ok {
		t.Fatalf("first field: ok=%v err=%v", ok, err)
	}
	if key, err := field.UnescapedKey(); err != nil || key != "a\nb" {
		t.Fatalf("escaped key = %q, %v", key, err)
	}
	if key, err := field.UnescapedKeyBytes(); err != nil || string(key) != "a\nb" {
		t.Fatalf("escaped key bytes = %q, %v", key, err)
	}
	if field.EscapedKey() != `a\nb` || string(field.RawToken()) != `"a\nb"` {
		t.Fatalf("raw key = %q / %q", field.EscapedKey(), field.RawToken())
	}
	field, ok, err = root.Next()
	if err != nil || !ok {
		t.Fatalf("second field: ok=%v err=%v", ok, err)
	}
	if key, err := field.UnescapedKey(); err != nil || key != "é" {
		t.Fatalf("unicode key = %q, %v", key, err)
	}

	doc, _ = parseODForTest(t, `1`, 0)
	if _, err := doc.Root().Object(); sj.CodeOf(err) != sj.CodeIncorrectType {
		t.Fatalf("Object on number err=%v", err)
	}
}

func TestInlineObjectCursorCache(t *testing.T) {
	var sb strings.Builder
	sb.WriteByte('{')
	for i := range 6 {
		if i > 0 {
			sb.WriteByte(',')
		}
		fmt.Fprintf(&sb, `"o%d":{"a":%d,"b":%d,"c":{"deep":%d}}`,
			i, i, i+100, i+200)
	}
	sb.WriteByte('}')
	doc, _ := parseODForTest(t, sb.String(), 0)
	objs := make([]Object, 0, 6)
	for i := range 6 {
		elem, err := doc.FindFieldUnordered(fmt.Sprintf("o%d", i))
		if err != nil {
			t.Fatal(err)
		}
		obj, err := elem.Object()
		if err != nil {
			t.Fatal(err)
		}
		objs = append(objs, obj)
	}
	// Consume "a" on every object, filling inline slots and spilling.
	for i, obj := range objs {
		v, err := obj.FindField("a")
		if err != nil {
			t.Fatalf("obj %d find a: %v", i, err)
		}
		got, err := v.Int64()
		if err != nil || got != int64(i) {
			t.Fatalf("obj %d a=%d err=%v", i, got, err)
		}
	}
	// Second pass reverse order via ordered lookup after "a".
	for i := 5; i >= 0; i-- {
		v, err := objs[i].FindField("b")
		if err != nil {
			t.Fatalf("obj %d find b: %v", i, err)
		}
		got, err := v.Int64()
		if err != nil || got != int64(i+100) {
			t.Fatalf("obj %d b=%d err=%v", i, got, err)
		}
		cv, err := objs[i].FindField("c")
		if err != nil {
			t.Fatalf("obj %d find c: %v", i, err)
		}
		co, err := cv.Object()
		if err != nil {
			t.Fatal(err)
		}
		dv, err := co.FindField("deep")
		if err != nil {
			t.Fatalf("obj %d find deep: %v", i, err)
		}
		got, err = dv.Int64()
		if err != nil || got != int64(i+200) {
			t.Fatalf("obj %d deep=%d err=%v", i, got, err)
		}
		if _, err := objs[i].FindField("a"); sj.CodeOf(err) != sj.CodeNoSuchField {
			t.Fatalf("obj %d ordered re-find a = %v, want miss", i, err)
		}
		uv, err := objs[i].FindFieldUnordered("a")
		if err != nil {
			t.Fatalf("obj %d unordered re-find a: %v", i, err)
		}
		got, err = uv.Int64()
		if err != nil || got != int64(i) {
			t.Fatalf("obj %d unordered a=%d err=%v", i, got, err)
		}
	}
}

func TestObjectTrailingCommasAndIncomplete(t *testing.T) {
	doc, _ := parseODForTest(t, `{"a":3,}`, 0)
	object, err := doc.Root().Object()
	if err != nil {
		t.Fatal(err)
	}
	field, ok, err := object.Next()
	if err != nil || !ok {
		t.Fatalf("first field ok=%v err=%v", ok, err)
	}
	if key, err := field.UnescapedKey(); err != nil || key != "a" {
		t.Fatalf("key=%q err=%v", key, err)
	}
	// A comma must be followed by a key, as in C++.
	if _, ok, err := object.Next(); ok || sj.CodeOf(err) != sj.CodeTape {
		t.Fatalf("after trailing comma ok=%v err=%v, want tape", ok, err)
	}

	for _, input := range []string{`{"a":1`, `{"a":1 `, `{"a":1,`} {
		doc, _ := parseODForTest(t, input, 0)
		if _, err := doc.FindField("b"); sj.CodeOf(err) != sj.CodeIncompleteArrayOrObject {
			t.Fatalf("%q missing field err=%v, want incomplete", input, err)
		}
	}
	doc, _ = parseODForTest(t, `{`, 0)
	if _, err := doc.Root().Object(); sj.CodeOf(err) != sj.CodeIncompleteArrayOrObject {
		t.Fatalf("open brace Object err=%v", err)
	}
	doc, _ = parseODForTest(t, `{"a":1,"b":{`, 0)
	b, err := doc.FindField("b")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := b.Object(); sj.CodeOf(err) != sj.CodeIncompleteArrayOrObject {
		t.Fatalf("nested incomplete Object err=%v", err)
	}
	doc, _ = parseODForTest(t, `{"a":`, 0)
	if _, err := doc.FindField("a"); sj.CodeOf(err) != sj.CodeIncompleteArrayOrObject {
		t.Fatalf("cut after colon err=%v", err)
	}
}
