package ondemand

import (
	"runtime"
	"testing"
	"unsafe"

	"github.com/sleepingeight/sj"
)

func TestIteratorNoBackslashHint(t *testing.T) {
	var p Parser
	doc, err := p.Iterate([]byte(`{"plain":"text","escaped":"a\nb"}`))
	if err != nil {
		t.Fatal(err)
	}
	it := doc.Root().it
	if it.noBackslash {
		t.Fatal("document with backslash set noBackslash")
	}
	doc, err = p.Iterate([]byte(`{"plain":"text","other":"value"}`))
	if err != nil {
		t.Fatal(err)
	}
	if !doc.Root().it.noBackslash {
		t.Fatal("plain document did not set noBackslash")
	}
	if err := doc.Validate(); err != nil {
		t.Fatalf("plain document Validate: %v", err)
	}
	v, err := doc.FindField("plain")
	if err != nil {
		t.Fatal(err)
	}
	if s, err := v.String(); err != nil || s != "text" {
		t.Fatalf("plain String=%q, %v", s, err)
	}
	b, err := (Value{it: doc.Root().it, start: 0}).StringBytes()
	if err == nil || b != nil {
		t.Fatalf("root object StringBytes=%q, %v; want incorrect type", b, err)
	}
	// The hint must reset for documents that contain escapes again.
	doc, err = p.Iterate([]byte(`"a\nb"`))
	if err != nil {
		t.Fatal(err)
	}
	if doc.Root().it.noBackslash {
		t.Fatal("escaped document reused noBackslash from previous document")
	}
	if s, err := doc.String(); err != nil || s != "a\nb" {
		t.Fatalf("escaped String=%q, %v", s, err)
	}
	doc, err = p.Iterate([]byte(`{"bad":"\q"}`))
	if err != nil {
		t.Fatal(err)
	}
	if err := doc.Validate(); sj.CodeOf(err) != sj.CodeString {
		t.Fatalf("escaped invalid Validate=%v, want string", err)
	}

	// Long content forces the block scanner to report backslashes too.
	longEsc := `{"s":"aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa\n"}`
	doc, err = p.Iterate([]byte(longEsc))
	if err != nil {
		t.Fatal(err)
	}
	if doc.Root().it.noBackslash {
		t.Fatal("block-scanned document with backslash set noBackslash")
	}

	plainPadded := sj.Pad(`{"s":"text"}`)
	escapedPadded := sj.Pad(`{"s":"a\nb"}`)
	doc, err = p.IteratePadded(plainPadded)
	if err != nil {
		t.Fatal(err)
	}
	if !doc.Root().it.noBackslash {
		t.Fatal("IteratePadded plain document did not set noBackslash")
	}
	doc, err = p.IteratePadded(escapedPadded)
	if err != nil {
		t.Fatal(err)
	}
	if doc.Root().it.noBackslash {
		t.Fatal("IteratePadded escaped document set noBackslash")
	}

	var owned Document
	if _, err := p.IterateIntoPadded(&owned, plainPadded); err != nil {
		t.Fatal(err)
	}
	if !owned.Root().it.noBackslash {
		t.Fatal("IterateIntoPadded plain document did not set noBackslash")
	}
	if _, err := p.IterateIntoPadded(&owned, escapedPadded); err != nil {
		t.Fatal(err)
	}
	if owned.Root().it.noBackslash {
		t.Fatal("IterateIntoPadded escaped document set noBackslash")
	}

	doc, err = p.IterateAllowIncompleteJSON([]byte(`{"s":"cut`))
	if err != nil {
		t.Fatal(err)
	}
	if !doc.Root().it.noBackslash {
		t.Fatal("incomplete plain document did not set noBackslash")
	}
	doc, err = p.IterateAllowIncompleteJSON([]byte(`{"s":"a\n`))
	if err != nil {
		t.Fatal(err)
	}
	if doc.Root().it.noBackslash {
		t.Fatal("incomplete escaped document set noBackslash")
	}

	stream := p.IterateMany([]byte(`{"s":"text"} "a\nb"`))
	doc, err = stream.Next()
	if err != nil {
		t.Fatal(err)
	}
	if !doc.Root().it.noBackslash {
		t.Fatal("stream plain document did not set noBackslash")
	}
	doc, err = stream.Next()
	if err != nil {
		t.Fatal(err)
	}
	if doc.Root().it.noBackslash {
		t.Fatal("stream escaped document set noBackslash")
	}
}

func TestParserDocumentViewOwnershipPointers(t *testing.T) {
	var p Parser
	input := []byte(`{"v":1}`)
	doc, err := p.Iterate(input)
	if err != nil {
		t.Fatal(err)
	}
	if unsafe.SliceData(doc.Root().it.b) == unsafe.SliceData(input) {
		t.Fatal("Iterate aliased input")
	}
	padded := sj.Pad(string(input))
	doc, err = p.IteratePadded(padded)
	if err != nil {
		t.Fatal(err)
	}
	if unsafe.SliceData(doc.Root().it.b) != unsafe.SliceData(padded[:len(padded)-sj.Padding]) {
		t.Fatal("IteratePadded did not borrow input")
	}
	viewBuf := make([]byte, len(input), len(input)+sj.Padding)
	copy(viewBuf, input)
	view := sj.NewPaddedView(viewBuf, cap(viewBuf))
	doc, err = p.IterateView(view)
	if err != nil {
		t.Fatal(err)
	}
	if unsafe.SliceData(doc.Root().it.b) != unsafe.SliceData(viewBuf) {
		t.Fatal("IterateView did not borrow view input")
	}
	stream := p.IterateMany(input)
	sd, err := stream.Next()
	if err != nil {
		t.Fatal(err)
	}
	if unsafe.SliceData(sd.Root().it.b) == unsafe.SliceData(input) {
		t.Fatal("IterateMany did not copy input")
	}
}

func TestEscapedKeyBytesStayIndependent(t *testing.T) {
	doc, _ := parseODForTest(t, `{"a\nb":1,"c\nd":2}`, 0)
	obj, err := doc.Root().Object()
	if err != nil {
		t.Fatal(err)
	}
	f1, ok, err := obj.Next()
	if err != nil || !ok {
		t.Fatalf("first field ok=%v err=%v", ok, err)
	}
	b1, err := f1.UnescapedKeyBytes()
	if err != nil {
		t.Fatal(err)
	}
	f2, ok, err := obj.Next()
	if err != nil || !ok {
		t.Fatalf("second field ok=%v err=%v", ok, err)
	}
	b2, err := f2.UnescapedKeyBytes()
	if err != nil {
		t.Fatal(err)
	}
	if string(b1) != "a\nb" || string(b2) != "c\nd" {
		t.Fatalf("borrowed key bytes aliased: %q / %q", b1, b2)
	}
}

var _arenaStringSink string

func TestCopyStringArenaOwnership(t *testing.T) {
	var it iterator
	lengths := []int{0, 1, 2, 3, 4, 5, 6, 7, 8, 9, 63, 64, 65, 4095, 4096, 4097}
	var kept, wants []string
	for _, n := range lengths {
		capacity := max(n, 8)
		buf := make([]byte, n, capacity)
		for i := range buf {
			buf[i] = byte('a' + i%26)
		}
		want := string(buf)
		got := it.copyString(buf)
		for i := range buf {
			buf[i] = 'Z'
		}
		if got != want {
			t.Fatalf("length %d copy mismatch", n)
		}
		kept = append(kept, got)
		wants = append(wants, want)
		if n == 65 || n == 4096 {
			runtime.GC()
		}
	}
	runtime.GC()
	for i := range kept {
		if kept[i] != wants[i] {
			t.Fatalf("length %d changed after GC", lengths[i])
		}
	}
	var nilIt *iterator
	if got := nilIt.copyString([]byte("nil")); got != "nil" {
		t.Fatalf("nil iterator copy=%q", got)
	}
}

func TestStringArenaReuseAllocations(t *testing.T) {
	var it iterator
	_ = it.copyString([]byte("a"))
	large := make([]byte, 4000)
	_ = it.copyString(large)
	_ = it.copyString(large)
	src := []byte("12345678")
	allocs := testing.AllocsPerRun(100, func() {
		_arenaStringSink = it.copyString(src)
	})
	if allocs != 0 {
		t.Fatalf("arena copy allocations=%.2f, want 0", allocs)
	}
	if _arenaStringSink != "12345678" {
		t.Fatalf("arena copy sink=%q", _arenaStringSink)
	}
}

func TestRawJSONBorrowsDocumentInput(t *testing.T) {
	var p Parser
	padded := sj.Pad(`{"a":1}`)
	doc, err := p.IteratePadded(padded)
	if err != nil {
		t.Fatal(err)
	}
	raw, err := doc.RawJSON()
	if err != nil {
		t.Fatal(err)
	}
	if unsafe.SliceData(raw) != unsafe.SliceData(padded[:len(padded)-sj.Padding]) {
		t.Fatal("RawJSON did not borrow the padded input")
	}
	tok, err := doc.RawJSONToken()
	if err != nil {
		t.Fatal(err)
	}
	if unsafe.SliceData(tok) != unsafe.SliceData(raw) {
		t.Fatal("RawJSONToken did not borrow the document input")
	}
}
