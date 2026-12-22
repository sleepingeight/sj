package ondemand_test

import (
	"runtime"
	"testing"

	"github.com/sleepingeight/sj"
	"github.com/sleepingeight/sj/ondemand"
)

func TestOwnedStringsSurviveInputMutationAndParserReuse(t *testing.T) {
	const input = `{"plain":"hello","escaped":"a\nb","key\u0065":"value"}`
	padded := sj.Pad(input)
	var p ondemand.Parser
	doc, err := p.IteratePadded(padded)
	if err != nil {
		t.Fatal(err)
	}
	obj, err := doc.Root().Object()
	if err != nil {
		t.Fatal(err)
	}
	field, ok, err := obj.Next()
	if err != nil || !ok {
		t.Fatalf("first field ok=%v err=%v", ok, err)
	}
	key, err := field.UnescapedKey()
	if err != nil || key != "plain" {
		t.Fatalf("key=%q, %v", key, err)
	}
	plain, err := field.Value().String()
	if err != nil || plain != "hello" {
		t.Fatalf("plain=%q, %v", plain, err)
	}
	escapedField, ok, err := obj.Next()
	if err != nil || !ok {
		t.Fatalf("second field ok=%v err=%v", ok, err)
	}
	escaped, err := escapedField.Value().String()
	if err != nil || escaped != "a\nb" {
		t.Fatalf("escaped=%q, %v", escaped, err)
	}
	keyField, ok, err := obj.Next()
	if err != nil || !ok {
		t.Fatalf("third field ok=%v err=%v", ok, err)
	}
	escapedKey, err := keyField.UnescapedKey()
	if err != nil || escapedKey != "keye" {
		t.Fatalf("escaped key=%q, %v", escapedKey, err)
	}
	for i := range padded {
		padded[i] = 'x'
	}
	runtime.GC()
	if plain != "hello" || key != "plain" || escaped != "a\nb" || escapedKey != "keye" {
		t.Fatalf("owned strings changed after mutation and GC: %q %q %q %q",
			plain, key, escaped, escapedKey)
	}
	if _, err := p.IterateString(`{"other":"new"}`); err != nil {
		t.Fatal(err)
	}
	runtime.GC()
	if plain != "hello" || key != "plain" || escaped != "a\nb" || escapedKey != "keye" {
		t.Fatalf("owned strings changed after parser reuse: %q %q %q %q",
			plain, key, escaped, escapedKey)
	}
}

func TestIterateIntoReuse(t *testing.T) {
	var p ondemand.Parser
	var doc ondemand.Document
	got, err := p.IterateInto(&doc, []byte(`{"a":1}`))
	if err != nil {
		t.Fatal(err)
	}
	if got != &doc {
		t.Fatal("IterateInto did not return the caller document")
	}
	av, err := doc.FindField("a")
	if err != nil {
		t.Fatal(err)
	}
	if n, err := av.Int64(); err != nil || n != 1 {
		t.Fatalf("a=%d, %v", n, err)
	}
	if _, err := p.IterateInto(&doc, []byte(`{"b":2}`)); err != nil {
		t.Fatal(err)
	}
	bv, err := doc.FindField("b")
	if err != nil {
		t.Fatal(err)
	}
	if n, err := bv.Int64(); err != nil || n != 2 {
		t.Fatalf("b=%d, %v", n, err)
	}

	// Copy-in IterateInto reuses the parser padded buffer. A stage-1 failure
	// may overwrite that buffer, but a fresh parse resets the document.
	if _, err := p.IterateInto(&doc, []byte("{\"c\":\"\x01\"}")); err == nil {
		t.Fatal("stage-1-invalid IterateInto succeeded")
	}
	if _, err := p.IterateInto(&doc, []byte(`{"b":2}`)); err != nil {
		t.Fatal(err)
	}
	// Padded IterateIntoPadded borrows caller bytes, so a stage-1 failure must
	// leave both the bytes and the previous document usable.
	badPadded := sj.Pad("{\"c\":\"\x01\"}")
	if _, err := p.IterateIntoPadded(&doc, badPadded); err == nil {
		t.Fatal("stage-1-invalid IterateIntoPadded succeeded")
	}
	bv, err = doc.FindField("b")
	if err != nil {
		t.Fatalf("previous document lost after failed IterateIntoPadded: %v", err)
	}
	if n, err := bv.Int64(); err != nil || n != 2 {
		t.Fatalf("after failure b=%d, %v", n, err)
	}
	// Use an input whose partial indexes differ from the previous document so
	// an aliased scratch index buffer would corrupt the old document.
	if _, err := p.IterateIntoPadded(&doc, sj.Pad("[1,2,\"\x01\"]")); err == nil {
		t.Fatal("stage-1-invalid array IterateIntoPadded succeeded")
	}
	bv, err = doc.FindFieldUnordered("b")
	if err != nil {
		t.Fatalf("previous document corrupted after second failed padded parse: %v", err)
	}
	if n, err := bv.Int64(); err != nil || n != 2 {
		t.Fatalf("after second failure b=%d, %v", n, err)
	}

	// Reuse resets dead state after a fatal validation error.
	if _, err := p.IterateInto(&doc, []byte(`{"x":}`)); err != nil {
		t.Fatalf("stage-1 should accept structurally malformed document: %v", err)
	}
	if err := doc.Validate(); sj.CodeOf(err) != sj.CodeTape {
		t.Fatalf("invalid document Validate=%v, want tape", err)
	}
	if doc.IsAlive() {
		t.Fatal("fatal validation left document alive")
	}
	if _, err := p.IterateInto(&doc, []byte(`{"ok":true}`)); err != nil {
		t.Fatal(err)
	}
	ov, err := doc.FindField("ok")
	if err != nil {
		t.Fatal(err)
	}
	if b, err := ov.Bool(); err != nil || !b {
		t.Fatalf("ok=%v, %v", b, err)
	}
	if !doc.IsAlive() {
		t.Fatal("reused document not alive")
	}

	// Nil document delegates to parser-owned storage.
	got, err = p.IterateInto(nil, []byte(`[1,2]`))
	if err != nil || got == nil {
		t.Fatalf("nil doc: got=%v err=%v", got, err)
	}
	arr, err := got.Root().Array()
	if err != nil {
		t.Fatal(err)
	}
	if n, err := arr.CountElements(); err != nil || n != 2 {
		t.Fatalf("nil doc array count=%d, %v", n, err)
	}

	// Zero doc via the padded entry point, BOM handling.
	var doc2 ondemand.Document
	padded := sj.Pad("\ufeff{\"p\":3}")
	if _, err := p.IterateIntoPadded(&doc2, padded); err != nil {
		t.Fatal(err)
	}
	pv, err := doc2.FindField("p")
	if err != nil {
		t.Fatal(err)
	}
	if n, err := pv.Int64(); err != nil || n != 3 {
		t.Fatalf("padded p=%d, %v", n, err)
	}
	if _, err := p.IterateIntoPadded(
		&doc2,
		[]byte(`{}`),
	); sj.CodeOf(
		err,
	) != sj.CodeInsufficientPadding {
		t.Fatalf("short padded error=%v, want insufficient padding", err)
	}
	pv, err = doc2.FindFieldUnordered("p")
	if err != nil {
		t.Fatalf("document lost after padding error: %v", err)
	}
	if n, err := pv.Int64(); err != nil || n != 3 {
		t.Fatalf("after padding error p=%d, %v", n, err)
	}

	var limited ondemand.Parser
	limited.SetMaxCapacity(32)
	big := []byte(`{"k":"aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa"}`)
	if _, err := limited.IterateInto(&doc2, big); sj.CodeOf(err) != sj.CodeCapacity {
		t.Fatalf("capacity error=%v, want capacity", err)
	}
	pv, err = doc2.FindFieldUnordered("p")
	if err != nil || func() int64 { n, _ := pv.Int64(); return n }() != 3 {
		t.Fatalf("document changed after capacity error: %v", err)
	}
}

func TestIterateIntoWarmAllocations(t *testing.T) {
	var p ondemand.Parser
	var doc ondemand.Document
	padded := sj.Pad(`{"name":"gopher","score":1.5}`)
	if _, err := p.IterateIntoPadded(&doc, padded); err != nil {
		t.Fatal(err)
	}
	allocs := testing.AllocsPerRun(100, func() {
		if _, err := p.IterateIntoPadded(&doc, padded); err != nil {
			t.Fatal(err)
		}
	})
	if allocs != 0 {
		t.Fatalf("warm IterateIntoPadded allocations=%.2f, want 0", allocs)
	}
	input := []byte(`{"name":"gopher","score":1.5}`)
	if _, err := p.IterateInto(&doc, input); err != nil {
		t.Fatal(err)
	}
	allocs = testing.AllocsPerRun(100, func() {
		if _, err := p.IterateInto(&doc, input); err != nil {
			t.Fatal(err)
		}
	})
	if allocs != 0 {
		t.Fatalf("warm IterateInto allocations=%.2f, want 0", allocs)
	}
}

func TestIterateIntoPaddedFailurePreservesParserDocument(t *testing.T) {
	var p ondemand.Parser
	doc, err := p.IteratePadded(sj.Pad(`{"b":2,"c":3}`))
	if err != nil {
		t.Fatal(err)
	}
	bad := sj.Pad("{\"zzzz\":\"\x01\"}")
	if _, err := p.IterateIntoPadded(doc, bad); err == nil {
		t.Fatal("stage-1-invalid IterateIntoPadded succeeded")
	}
	bv, err := doc.FindField("b")
	if err != nil {
		t.Fatalf("parser-owned document corrupted after failed padded parse: %v", err)
	}
	if n, err := bv.Int64(); err != nil || n != 2 {
		t.Fatalf("parser-owned b=%d, %v", n, err)
	}

	if _, err := p.IterateIntoPadded(doc, sj.Pad(`{"ok":7}`)); err != nil {
		t.Fatal(err)
	}
	if _, err := p.IterateIntoPadded(doc, bad); err == nil {
		t.Fatal("second stage-1-invalid IterateIntoPadded succeeded")
	}
	ov, err := doc.FindField("ok")
	if err != nil {
		t.Fatalf("reused parser-owned document corrupted after failure: %v", err)
	}
	if n, err := ov.Int64(); err != nil || n != 7 {
		t.Fatalf("reused parser-owned ok=%d, %v", n, err)
	}
}

func TestIterateIntoFailureLeavesZeroDocumentZero(t *testing.T) {
	var p ondemand.Parser
	var doc ondemand.Document
	badCopy := []byte("{\"zzzz\":\"\x01\"}")
	if _, err := p.IterateInto(&doc, badCopy); err == nil {
		t.Fatal("stage-1-invalid IterateInto succeeded")
	}
	if doc.IsAlive() || doc.Root().IsAlive() {
		t.Fatal("failed IterateInto made a zero document live")
	}
	if err := doc.Rewind(); sj.CodeOf(err) != sj.CodeTape {
		t.Fatalf("zero document Rewind after failed IterateInto=%v, want tape", err)
	}

	var doc2 ondemand.Document
	badPadded := sj.Pad("{\"zzzz\":\"\x01\"}")
	if _, err := p.IterateIntoPadded(&doc2, badPadded); err == nil {
		t.Fatal("stage-1-invalid IterateIntoPadded succeeded")
	}
	if doc2.IsAlive() || doc2.Root().IsAlive() {
		t.Fatal("failed IterateIntoPadded made a zero document live")
	}
	if err := doc2.Rewind(); sj.CodeOf(err) != sj.CodeTape {
		t.Fatalf("zero document Rewind after failed IterateIntoPadded=%v, want tape", err)
	}
}
