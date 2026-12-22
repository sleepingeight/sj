package ondemand_test

import (
	"bytes"
	"errors"
	"io"
	"os"
	"strings"
	"testing"

	"github.com/sleepingeight/sj"
	"github.com/sleepingeight/sj/ondemand"
)

func odErrorHas(err error, code sj.Code, offset int64) bool {
	if err == nil || sj.CodeOf(err) != code {
		return false
	}
	e, ok := errors.AsType[*sj.Error](err)
	return ok && e.Offset == offset
}

func TestParserEntryPointErrorsAndTrailing(t *testing.T) {
	var p ondemand.Parser
	for _, tc := range []struct {
		input  string
		code   sj.Code
		offset int64
	}{
		{``, sj.CodeEmpty, 0},
		{`   `, sj.CodeEmpty, 3},
		{`"abc`, sj.CodeUnclosedString, 4},
	} {
		_, err := p.Iterate([]byte(tc.input))
		if !odErrorHas(err, tc.code, tc.offset) {
			t.Errorf("Iterate(%q) error=%v, want %v at %d", tc.input, err, tc.code, tc.offset)
		}
	}
	if _, err := p.Iterate([]byte("{\"a\":\"\xff\"}")); !odErrorHas(err, sj.CodeUTF8, -1) {
		t.Errorf("invalid UTF-8 error=%v, want UTF8 at -1", err)
	}
	if _, err := p.Iterate([]byte("\"a\nb\"")); !odErrorHas(err, sj.CodeUnescapedChars, 2) {
		t.Errorf("control byte error=%v, want unescaped chars at 2", err)
	}

	// Structurally malformed documents parse lazily at stage 1 and report
	// their grammar errors when validated or traversed.
	for _, tc := range []struct {
		input  string
		code   sj.Code
		offset int64
	}{
		{`[1,]`, sj.CodeTape, 3},
		{`{"a":}`, sj.CodeTape, 5},
		{`[1 2]`, sj.CodeTape, 3},
	} {
		doc, err := p.Iterate([]byte(tc.input))
		if err != nil {
			t.Fatalf("Iterate(%q): %v", tc.input, err)
		}
		if err := doc.Validate(); !odErrorHas(err, tc.code, tc.offset) {
			t.Errorf("Validate(%q) error=%v, want %v at %d", tc.input, err, tc.code, tc.offset)
		}
	}

	// Stage 1 does not reject trailing content after a root scalar. The root
	// accessor does.
	doc, err := p.Iterate([]byte(`123 {}`))
	if err != nil {
		t.Fatal(err)
	}
	if _, err := doc.Int64(); !odErrorHas(err, sj.CodeTrailingContent, 4) {
		t.Fatalf("scalar trailing error=%v, want trailing content at 4", err)
	}
	doc, err = p.Iterate([]byte(`"x" trailing`))
	if err != nil {
		t.Fatal(err)
	}
	if _, err := doc.String(); !odErrorHas(err, sj.CodeTrailingContent, 4) {
		t.Fatalf("string trailing error=%v, want trailing content at 4", err)
	}
	doc, err = p.Iterate([]byte(`true {}`))
	if err != nil {
		t.Fatal(err)
	}
	if _, err := doc.Bool(); !odErrorHas(err, sj.CodeTrailingContent, 5) {
		t.Fatalf("atom trailing error=%v, want trailing content at 5", err)
	}
	doc, err = p.Iterate([]byte(`null {}`))
	if err != nil {
		t.Fatal(err)
	}
	if _, err := doc.IsNull(); !odErrorHas(err, sj.CodeTrailingContent, 5) {
		t.Fatalf("null trailing error=%v, want trailing content at 5", err)
	}
	// Malformed root scalars are parsed lazily by the accessor.
	for _, bad := range []string{"nully", "nul", "truex", "false_", "01", "1."} {
		doc, err := p.Iterate([]byte(bad))
		if err != nil {
			t.Fatalf("Iterate(%q): %v", bad, err)
		}
		switch bad {
		case "nully", "nul":
			_, err = doc.IsNull()
			if sj.CodeOf(err) != sj.CodeIncorrectType {
				t.Errorf("%q IsNull error=%v, want incorrect type", bad, err)
			}
		case "truex", "false_":
			_, err = doc.Bool()
			if sj.CodeOf(err) != sj.CodeIncorrectType {
				t.Errorf("%q Bool error=%v, want incorrect type", bad, err)
			}
		case "01":
			_, err = doc.Int64()
			if sj.CodeOf(err) != sj.CodeNumber {
				t.Errorf("%q Int64 error=%v, want number", bad, err)
			}
		default: // "1."
			_, err = doc.Int64()
			if sj.CodeOf(err) != sj.CodeIncorrectType {
				t.Errorf("%q Int64 error=%v, want incorrect type", bad, err)
			}
		}
	}
}

func TestParserCapacityAndDepth(t *testing.T) {
	var p ondemand.Parser
	check := func(capacity, depth int) {
		t.Helper()
		if got, limit := p.Capacity(), p.MaxNestingDepth(); got != capacity || limit != depth {
			t.Fatalf("capacity/depth = %d/%d, want %d/%d", got, limit, capacity, depth)
		}
	}
	check(0, 1024)
	if _, err := p.IteratePadded([]byte("{}")); sj.CodeOf(err) != sj.CodeInsufficientPadding {
		t.Fatalf("short padded input error=%v, want insufficient padding", err)
	}
	check(0, 1024)
	if _, err := p.IteratePadded(sj.Pad("{}")); err != nil {
		t.Fatal(err)
	}
	check(2, 1024)
	if _, err := p.IteratePadded(sj.Pad("\ufeff" + strings.Repeat(" ", 126) + "{}")); err != nil {
		t.Fatal(err)
	}
	check(128, 1024)
	p.Allocate(256, 16)
	check(256, 16)
	if _, err := p.IteratePadded(
		sj.Pad(strings.Repeat(" ", 511) + `"`),
	); sj.CodeOf(
		err,
	) != sj.CodeUnclosedString {
		t.Fatalf("unclosed input error=%v, want unclosed string", err)
	}
	check(512, 16)
	p.Allocate(64, 8)
	check(512, 8)
	if _, err := p.IteratePadded(sj.Pad("{}")); err != nil {
		t.Fatal(err)
	}
	check(512, 8)
	p.MaxDepth = 0
	if got := p.MaxNestingDepth(); got != 1024 {
		t.Fatalf("zero MaxDepth effective limit=%d, want 1024", got)
	}
	p.MaxDepth = -1
	if got := p.MaxNestingDepth(); got != 1024 {
		t.Fatalf("negative MaxDepth effective limit=%d, want 1024", got)
	}
	p.Allocate(64, 0)
	if got := p.MaxNestingDepth(); got != 1024 {
		t.Fatalf("Allocate depth 0 effective limit=%d, want 1024", got)
	}
}

func TestParserMaxCapacityAndEntryPoints(t *testing.T) {
	var p ondemand.Parser
	if p.MaxCapacity() < 65 || p.Capacity() != 0 {
		t.Fatalf("zero parser MaxCapacity=%d Capacity=%d", p.MaxCapacity(), p.Capacity())
	}
	check := func(input []byte, code sj.Code, lastCapacity int) {
		t.Helper()
		_, err := p.Iterate(input)
		if sj.CodeOf(err) != code {
			t.Fatalf("input length %d: got %v, want code %v", len(input), err, code)
		}
		if got := p.Capacity(); got != lastCapacity {
			t.Fatalf("capacity=%d, want %d", got, lastCapacity)
		}
	}
	doc := func(n int) []byte {
		return []byte(`"` + strings.Repeat("a", n-2) + `"`)
	}
	p.SetMaxCapacity(1)
	if got := p.MaxCapacity(); got != 32 {
		t.Fatalf("minimum limit=%d, want 32", got)
	}
	check(doc(33), sj.CodeCapacity, 0)
	check(doc(32), sj.CodeOK, 32)
	p.SetMaxCapacity(64)
	check(doc(64), sj.CodeOK, 64)
	check(doc(65), sj.CodeCapacity, 64)
	p.SetMaxCapacity(32)
	check(doc(64), sj.CodeOK, 64)
	check(doc(65), sj.CodeCapacity, 64)
	p.SetMaxCapacity(65)
	check(doc(65), sj.CodeOK, 65)

	input := strings.Repeat(" ", 32) + "{}"
	var q ondemand.Parser
	q.SetMaxCapacity(32)
	if _, err := q.IteratePadded(sj.Pad(input)); sj.CodeOf(err) != sj.CodeCapacity {
		t.Errorf("IteratePadded capacity error=%v, want capacity", err)
	}
	if _, err := q.IterateAllowIncompleteJSON([]byte(input)); sj.CodeOf(err) != sj.CodeCapacity {
		t.Errorf("IterateAllowIncompleteJSON capacity error=%v, want capacity", err)
	}
	q.Allocate(34, 16)
	if q.Capacity() != 0 || q.MaxNestingDepth() != 1024 {
		t.Fatalf("oversized Allocate changed parser: capacity=%d depth=%d",
			q.Capacity(), q.MaxNestingDepth())
	}
	bomInput := sj.Pad("\ufeff" + strings.Repeat(" ", 30) + "{}")
	if _, err := q.IteratePadded(bomInput); err != nil {
		t.Fatalf("BOM padded input: %v", err)
	}

	streamInput := []byte(`{} "` + strings.Repeat("a", 32) + `" {}`)
	stream := q.IterateMany(streamInput)
	if _, err := stream.Next(); err != nil {
		t.Fatal(err)
	}
	if _, err := stream.Next(); sj.CodeOf(err) != sj.CodeCapacity {
		t.Fatalf("stream capacity error=%v, want capacity", err)
	}
	if _, err := stream.Next(); !errors.Is(err, io.EOF) {
		t.Fatalf("stream after capacity error=%v, want EOF", err)
	}
}

func TestLeadingUTF8BOMOnDemand(t *testing.T) {
	input := sj.Pad("\xef\xbb\xbf false")
	var p ondemand.Parser
	doc, err := p.IteratePadded(input)
	if err != nil {
		t.Fatal(err)
	}
	got, err := doc.Bool()
	if err != nil || got {
		t.Fatalf("BOM bool=%v, %v; want false", got, err)
	}
	// BOM on the regular unpadded entry point and raw BOM bytes with no
	// whitespace before the value.
	doc, err = p.Iterate([]byte("\ufeff{\"a\":1}"))
	if err != nil {
		t.Fatal(err)
	}
	v, err := doc.FindField("a")
	if err != nil {
		t.Fatal(err)
	}
	if n, err := v.Int64(); err != nil || n != 1 {
		t.Fatalf("BOM object a=%d, %v", n, err)
	}
	// A BOM alone is treated as empty input.
	if _, err := p.Iterate([]byte("\ufeff")); sj.CodeOf(err) != sj.CodeEmpty {
		t.Fatalf("BOM-only input error=%v, want empty", err)
	}
}

func TestIterateStringPaddedAndLoad(t *testing.T) {
	var p ondemand.Parser
	doc, err := p.IterateString(`{"ok":true}`)
	if err != nil {
		t.Fatal(err)
	}
	fv, err := doc.FindField("ok")
	if err != nil {
		t.Fatal(err)
	}
	if ok, err := fv.Bool(); err != nil || !ok {
		t.Fatalf("IterateString ok=%v, %v", ok, err)
	}

	padded := sj.Pad(`{"v":7}`)
	doc, err = p.IteratePadded(padded)
	if err != nil {
		t.Fatal(err)
	}
	v, err := doc.FindField("v")
	if err != nil {
		t.Fatal(err)
	}
	if got, err := v.Int64(); err != nil || got != 7 {
		t.Fatalf("IteratePadded v=%d, %v", got, err)
	}
	if _, err := p.IteratePadded(
		[]byte("not padded"),
	); sj.CodeOf(
		err,
	) != sj.CodeInsufficientPadding {
		t.Fatalf("short padded error=%v, want insufficient padding", err)
	}

	dir := t.TempDir()
	path := dir + "/input.json"
	if err := os.WriteFile(path, []byte(`{"ok":true}`), 0600); err != nil {
		t.Fatal(err)
	}
	doc, err = p.Load(path)
	if err != nil {
		t.Fatal(err)
	}
	v, err = doc.FindField("ok")
	if err != nil {
		t.Fatal(err)
	}
	if ok, err := v.Bool(); err != nil || !ok {
		t.Fatalf("Load ok=%v, %v", ok, err)
	}
	if _, err := p.Load(dir + "/missing.json"); sj.CodeOf(err) != sj.CodeIO {
		t.Fatalf("missing file error=%v, want IO", err)
	}
}

func TestIterateView(t *testing.T) {
	const doc = `{"a":[1,2],"b":"x"}`
	var p ondemand.Parser
	plain := []byte(doc)
	if _, err := p.IterateView(
		sj.NewPaddedView(plain, len(plain)),
	); sj.CodeOf(
		err,
	) != sj.CodeInsufficientPadding {
		t.Fatalf("no padding error=%v, want insufficient padding", err)
	}
	if _, err := p.IterateView(sj.PaddedView{}); sj.CodeOf(err) != sj.CodeInsufficientPadding {
		t.Fatalf("zero view error=%v, want insufficient padding", err)
	}
	short := append([]byte(doc), []byte(strings.Repeat(" ", 10))...)
	if _, err := p.IterateView(
		sj.NewPaddedView(short, len(short)),
	); sj.CodeOf(
		err,
	) != sj.CodeInsufficientPadding {
		t.Fatalf("short trailing whitespace error=%v, want insufficient padding", err)
	}

	buf := make([]byte, len(doc), len(doc)+sj.Padding)
	copy(buf, doc)
	v := sj.NewPaddedView(buf, cap(buf))
	docCap, err := p.IterateView(v)
	if err != nil {
		t.Fatal(err)
	}
	bv, err := docCap.FindField("b")
	if err != nil {
		t.Fatal(err)
	}
	if s, err := bv.String(); err != nil || s != "x" {
		t.Fatalf("capacity view b=%q, %v", s, err)
	}

	trail := append([]byte(doc), []byte(strings.Repeat(" ", sj.Padding))...)
	docTrail, err := p.IterateView(sj.NewPaddedView(trail, len(trail)))
	if err != nil {
		t.Fatal(err)
	}
	av, err := docTrail.FindField("a")
	if err != nil {
		t.Fatal(err)
	}
	arr, err := av.Array()
	if err != nil {
		t.Fatal(err)
	}
	second, err := arr.At(1)
	if err != nil {
		t.Fatal(err)
	}
	if n, err := second.Int64(); err != nil || n != 2 {
		t.Fatalf("trailing whitespace view a[1]=%d, %v", n, err)
	}

	padded := sj.Pad("\ufeff" + doc)
	docBOM, err := p.IterateView(sj.NewPaddedView(padded[:len(padded)-sj.Padding], len(padded)))
	if err != nil {
		t.Fatal(err)
	}
	if _, err := docBOM.FindField("b"); err != nil {
		t.Fatalf("BOM view find b: %v", err)
	}

	scalarView := sj.NewPaddedViewString(" 42 ")
	if !scalarView.HasSufficientPadding() {
		t.Fatal("NewPaddedViewString lacks padding")
	}
	docScalar, err := p.IterateView(scalarView)
	if err != nil {
		t.Fatal(err)
	}
	if n, err := docScalar.Int64(); err != nil || n != 42 {
		t.Fatalf("scalar view=%d, %v", n, err)
	}
}

func TestIterateAllowIncompleteJSON(t *testing.T) {
	var p ondemand.Parser
	doc, err := p.IterateAllowIncompleteJSON([]byte("{\"a\":\"é\",\"b\":\"cut"))
	if err != nil {
		t.Fatal(err)
	}
	a, err := doc.FindField("a")
	if err != nil {
		t.Fatal(err)
	}
	if got, err := a.String(); err != nil || got != "é" {
		t.Fatalf("complete field=%q, %v", got, err)
	}
	b, err := doc.FindField("b")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := b.String(); sj.CodeOf(err) != sj.CodeUnclosedString {
		t.Fatalf("incomplete field error=%v, want unclosed string", err)
	}
	if _, err := p.IterateAllowIncompleteJSON(
		[]byte("{\"a\":\"\xff"),
	); !odErrorHas(
		err,
		sj.CodeUTF8,
		-1,
	) {
		t.Fatalf("invalid UTF-8 error=%v, want UTF8", err)
	}
	if _, err := p.IterateAllowIncompleteJSON(
		[]byte("{\"a\":\"x\ny"),
	); sj.CodeOf(
		err,
	) != sj.CodeUnescapedChars {
		t.Fatalf("control byte error=%v, want unescaped chars", err)
	}
	incomplete, err := p.IterateAllowIncompleteJSON([]byte(`{"a":1`))
	if err != nil {
		t.Fatalf("incomplete container iterate: %v", err)
	}
	if err := incomplete.Validate(); sj.CodeOf(err) != sj.CodeTape &&
		sj.CodeOf(err) != sj.CodeIncompleteArrayOrObject {
		t.Fatalf("incomplete container Validate error=%v", err)
	}
	truncatedUTF8, err := p.IterateAllowIncompleteJSON([]byte("{\"a\":\"é\",\"b\":\"cut\xe6\x9d"))
	if err != nil {
		t.Fatalf("truncated UTF-8 tail: %v", err)
	}
	a, err = truncatedUTF8.FindField("a")
	if err != nil {
		t.Fatal(err)
	}
	if got, err := a.String(); err != nil || got != "é" {
		t.Fatalf("complete field before UTF-8 tail=%q, %v", got, err)
	}

	// Incomplete object keys and values report incomplete containers lazily.
	doc, err = p.IterateAllowIncompleteJSON([]byte(`{"a":1,"bc`))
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
	if key, err := field.UnescapedKey(); err != nil || key != "a" {
		t.Fatalf("first key=%q, %v", key, err)
	}
	if _, _, err := obj.Next(); sj.CodeOf(err) != sj.CodeIncompleteArrayOrObject {
		t.Fatalf("truncated key error=%v, want incomplete", err)
	}
	if _, err := doc.FindFieldUnordered(
		"missing",
	); sj.CodeOf(
		err,
	) != sj.CodeIncompleteArrayOrObject {
		t.Fatalf("lookup error=%v, want incomplete", err)
	}

	for _, input := range []string{"{", "["} {
		doc, err := p.IterateAllowIncompleteJSON([]byte(input))
		if err != nil {
			t.Fatalf("%q iterate: %v", input, err)
		}
		var accessErr error
		if input == "{" {
			_, accessErr = doc.Root().Object()
		} else {
			_, accessErr = doc.Root().Array()
		}
		if sj.CodeOf(accessErr) != sj.CodeIncompleteArrayOrObject {
			t.Errorf("%q access error=%v, want incomplete", input, accessErr)
		}
	}
	for _, input := range []string{`{"a":1 `, `{"a":1,`} {
		doc, err := p.IterateAllowIncompleteJSON([]byte(input))
		if err != nil {
			t.Fatalf("%q iterate: %v", input, err)
		}
		a, err := doc.FindField("a")
		if err != nil {
			t.Fatalf("%q field: %v", input, err)
		}
		if got, err := a.Int64(); err != nil || got != 1 {
			t.Fatalf("%q value=%d, %v", input, got, err)
		}
		if _, err := doc.FindField("b"); sj.CodeOf(err) != sj.CodeIncompleteArrayOrObject {
			t.Fatalf("%q missing field error=%v, want incomplete", input, err)
		}
	}
	doc, err = p.IterateAllowIncompleteJSON([]byte(`{"a":1,"bc"`))
	if err != nil {
		t.Fatal(err)
	}
	if _, err := doc.FindField("bc"); sj.CodeOf(err) != sj.CodeIncompleteArrayOrObject {
		t.Fatalf("whole key missing colon error=%v, want incomplete", err)
	}
	doc, err = p.IterateAllowIncompleteJSON([]byte(`{"a":1,"b":{`))
	if err != nil {
		t.Fatal(err)
	}
	b, err = doc.FindField("b")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := b.Object(); sj.CodeOf(err) != sj.CodeIncompleteArrayOrObject {
		t.Fatalf("empty nested incomplete object error=%v, want incomplete", err)
	}
	doc, err = p.IterateAllowIncompleteJSON([]byte(`{"a":1,"b":{"c`))
	if err != nil {
		t.Fatal(err)
	}
	b, err = doc.FindField("b")
	if err != nil {
		t.Fatal(err)
	}
	nested, err := b.Object()
	if err != nil {
		t.Fatalf("nonempty nested incomplete object: %v", err)
	}
	if _, err := nested.FindField("c"); sj.CodeOf(err) != sj.CodeIncompleteArrayOrObject {
		t.Fatalf("nested incomplete key error=%v, want incomplete", err)
	}
	doc, err = p.IterateAllowIncompleteJSON([]byte(`{"a":`))
	if err != nil {
		t.Fatal(err)
	}
	if _, err := doc.FindField("a"); sj.CodeOf(err) != sj.CodeIncompleteArrayOrObject {
		t.Fatalf("value cut after colon error=%v, want incomplete", err)
	}
}

func TestIncompleteUTF8AcrossStage1Blocks(t *testing.T) {
	var p ondemand.Parser
	for pad := range 130 {
		input := append([]byte(`{"a":"é","b":"`), bytes.Repeat([]byte{'x'}, pad)...)
		input = append(input, 0xe6, 0x9d)
		doc, err := p.IterateAllowIncompleteJSON(input)
		if err != nil {
			t.Fatalf("padding %d: valid truncated tail: %v", pad, err)
		}
		a, err := doc.FindField("a")
		if err != nil {
			t.Fatalf("padding %d: complete field: %v", pad, err)
		}
		if got, err := a.String(); err != nil || got != "é" {
			t.Fatalf("padding %d: value=%q, %v", pad, got, err)
		}

		badPrefix := append([]byte(`{"a":"`), 0xff)
		badPrefix = append(badPrefix, []byte(`","b":"`)...)
		badPrefix = append(badPrefix, bytes.Repeat([]byte{'x'}, pad)...)
		badPrefix = append(badPrefix, 0xe6, 0x9d)
		if _, err := p.IterateAllowIncompleteJSON(badPrefix); sj.CodeOf(err) != sj.CodeUTF8 {
			t.Fatalf("padding %d: earlier invalid UTF-8 error=%v", pad, err)
		}
	}
}

func TestOnDemandDepthLimit(t *testing.T) {
	deep := strings.Repeat("[", 2000) + "1" + strings.Repeat("]", 2000)
	var p ondemand.Parser
	p.MaxDepth = 8
	doc, err := p.Iterate([]byte(deep))
	if err != nil {
		t.Fatal(err)
	}
	if err := doc.Validate(); sj.CodeOf(err) != sj.CodeDepth {
		t.Fatalf("Validate deep error=%v, want depth", err)
	}
	if doc.IsAlive() {
		t.Fatal("deep depth validation left document alive")
	}
	p.Allocate(len(deep), 8)
	doc, err = p.Iterate([]byte(`[[[[[[[[[0]]]]]]]]]`))
	if err != nil {
		t.Fatal(err)
	}
	if err := doc.Validate(); sj.CodeOf(err) != sj.CodeDepth {
		t.Fatalf("nine levels Allocate(8) Validate=%v, want depth", err)
	}
	doc, err = p.Iterate([]byte(`[[[[[[[[0]]]]]]]]`))
	if err != nil {
		t.Fatal(err)
	}
	if err := doc.Validate(); err != nil {
		t.Fatalf("eight levels Validate=%v", err)
	}
}

func TestIterateManyBasicAndTrailingCommas(t *testing.T) {
	var p ondemand.Parser
	stream := p.IterateMany([]byte(`{"n":1} {"n":2} 3`))
	for i, expected := range []int64{1, 2} {
		doc, err := stream.Next()
		if err != nil {
			t.Fatalf("document %d: %v", i, err)
		}
		obj, err := doc.Root().Object()
		if err != nil {
			t.Fatalf("document %d object: %v", i, err)
		}
		v, err := obj.FindField("n")
		if err != nil {
			t.Fatalf("document %d field: %v", i, err)
		}
		if got, err := v.Int64(); err != nil || got != expected {
			t.Fatalf("document %d n=%d, %v", i, got, err)
		}
	}
	doc, err := stream.Next()
	if err != nil {
		t.Fatalf("scalar document: %v", err)
	}
	if got, err := doc.Int64(); err != nil || got != 3 {
		t.Fatalf("scalar document value=%d, %v", got, err)
	}
	if _, err := stream.Next(); !errors.Is(err, io.EOF) {
		t.Fatalf("end error=%v, want EOF", err)
	}

	empty := p.IterateMany(nil)
	if _, err := empty.Next(); !errors.Is(err, io.EOF) {
		t.Fatalf("empty stream error=%v, want EOF", err)
	}
	malformed := p.IterateMany([]byte(`{} {`))
	if _, err := malformed.Next(); err != nil {
		t.Fatalf("first stream document: %v", err)
	}
	if _, err := malformed.Next(); !errors.Is(err, io.EOF) {
		t.Fatalf("truncated tail error=%v, want EOF", err)
	}
	if got := malformed.TruncatedBytes(); got != 1 {
		t.Fatalf("truncated bytes=%d, want 1", got)
	}

	input := bytes.Repeat([]byte(`[1,2,{"a":3,},] `), 100)
	stream = p.IterateMany(input)
	count := 0
	for {
		doc, err := stream.Next()
		if errors.Is(err, io.EOF) {
			break
		}
		if err != nil {
			t.Fatalf("document %d: %v", count, err)
		}
		arr, err := doc.Root().Array()
		if err != nil {
			t.Fatal(err)
		}
		n, err := arr.CountElements()
		if err != nil || n != 3 {
			t.Fatalf("document %d count=%d, %v", count, n, err)
		}
		count++
	}
	if count != 100 {
		t.Fatalf("document count=%d, want 100", count)
	}

	// Adjacent documents with no separating whitespace still split at the next
	// container opener and avoid treating containers as scalars.
	stream = p.IterateMany([]byte(`12[1] "x"`))
	first, err := stream.Next()
	if err != nil {
		t.Fatal(err)
	}
	if n, err := first.Int64(); err != nil || n != 12 {
		t.Fatalf("first adjacent doc=%d, %v", n, err)
	}
	second, err := stream.Next()
	if err != nil {
		t.Fatal(err)
	}
	arr, err := second.Root().Array()
	if err != nil {
		t.Fatal(err)
	}
	if n, err := arr.CountElements(); err != nil || n != 1 {
		t.Fatalf("second adjacent doc elements=%d, %v", n, err)
	}
	third, err := stream.Next()
	if err != nil {
		t.Fatal(err)
	}
	if s, err := third.String(); err != nil || s != "x" {
		t.Fatalf("third adjacent doc=%q, %v", s, err)
	}
	if _, err := stream.Next(); !errors.Is(err, io.EOF) {
		t.Fatalf("adjacent stream end=%v, want EOF", err)
	}
}

func TestIterateManyStopsAfterDocumentError(t *testing.T) {
	var p ondemand.Parser
	stream := p.IterateMany([]byte("{\"ok\":1} {\"bad\":\"a\x01b\"} {\"later\":2}"))
	// Stage 1 validates the whole batch and reports unescaped characters
	// before delivering any document, as C++ does.
	if _, err := stream.Next(); sj.CodeOf(err) != sj.CodeUnescapedChars {
		t.Fatalf("malformed batch error=%v, want unescaped chars", err)
	}
	for range 2 {
		if _, err := stream.Next(); !errors.Is(err, io.EOF) {
			t.Fatalf("after error Next=%v, want EOF", err)
		}
	}
}

func TestParserReuseAllocations(t *testing.T) {
	var p ondemand.Parser
	input := []byte(`{"a":1,"b":"x"}`)
	if _, err := p.Iterate(input); err != nil {
		t.Fatal(err)
	}
	checkZero := func(name string, fn func() error) {
		t.Helper()
		allocs := testing.AllocsPerRun(100, func() {
			if err := fn(); err != nil {
				t.Fatal(err)
			}
		})
		if allocs != 0 {
			t.Fatalf("%s allocations=%.2f, want 0", name, allocs)
		}
	}
	checkZero("Iterate", func() error {
		doc, err := p.Iterate(input)
		if err != nil {
			return err
		}
		v, err := doc.FindField("a")
		if err != nil {
			return err
		}
		_, err = v.Int64()
		return err
	})
	padded := sj.Pad(string(input))
	if _, err := p.IteratePadded(padded); err != nil {
		t.Fatal(err)
	}
	checkZero("IteratePadded", func() error {
		_, err := p.IteratePadded(padded)
		return err
	})
	view := sj.NewPaddedView(padded[:len(padded)-sj.Padding], cap(padded))
	if _, err := p.IterateView(view); err != nil {
		t.Fatal(err)
	}
	checkZero("IterateView", func() error {
		_, err := p.IterateView(view)
		return err
	})
	inputStr := string(input)
	if _, err := p.IterateString(inputStr); err != nil {
		t.Fatal(err)
	}
	checkZero("IterateString", func() error {
		_, err := p.IterateString(inputStr)
		return err
	})
}

func TestParserLoadEmptyAndDirectory(t *testing.T) {
	dir := t.TempDir()
	emptyPath := dir + "/empty.json"
	if err := os.WriteFile(emptyPath, nil, 0600); err != nil {
		t.Fatal(err)
	}
	var p ondemand.Parser
	if _, err := p.Load(emptyPath); !odErrorHas(err, sj.CodeEmpty, 0) {
		t.Fatalf("Load empty file error=%v, want empty at 0", err)
	}
	if _, err := p.Load(dir); sj.CodeOf(err) != sj.CodeIO {
		t.Fatalf("Load directory error=%v, want IO", err)
	}
}

func TestInterleavedStreamDocumentsRemainReadable(t *testing.T) {
	var p ondemand.Parser
	firstInput := []byte(`{"first":1} {"first":2}`)
	secondInput := []byte(`{"second":3} {"second":4} 5`)
	first := p.IterateMany(firstInput)
	second := p.IterateMany(secondInput)
	firstDoc, err := first.Next()
	if err != nil {
		t.Fatal(err)
	}
	secondDoc, err := second.Next()
	if err != nil {
		t.Fatal(err)
	}
	v, err := firstDoc.FindField("first")
	if err != nil {
		t.Fatalf("first document after second.Next: %v", err)
	}
	if n, err := v.Int64(); err != nil || n != 1 {
		t.Fatalf("first value=%d, %v", n, err)
	}
	v, err = secondDoc.FindField("second")
	if err != nil {
		t.Fatalf("second document after first.Next: %v", err)
	}
	if n, err := v.Int64(); err != nil || n != 3 {
		t.Fatalf("second value=%d, %v", n, err)
	}
	nextFirst, err := first.Next()
	if err != nil {
		t.Fatal(err)
	}
	if nextFirst != firstDoc {
		t.Fatal("stream Next did not reuse its document")
	}
	v, err = nextFirst.FindField("first")
	if err != nil {
		t.Fatal(err)
	}
	if n, err := v.Int64(); err != nil || n != 2 {
		t.Fatalf("second document in first stream=%d, %v", n, err)
	}
	v, err = secondDoc.FindFieldUnordered("second")
	if err != nil {
		t.Fatalf("second stream document invalidated by first.Next: %v", err)
	}
	if n, err := v.Int64(); err != nil || n != 3 {
		t.Fatalf("second stream first document=%d, %v", n, err)
	}
	nextSecond, err := second.Next()
	if err != nil {
		t.Fatal(err)
	}
	v, err = nextSecond.FindField("second")
	if err != nil {
		t.Fatal(err)
	}
	if n, err := v.Int64(); err != nil || n != 4 {
		t.Fatalf("second document in second stream=%d, %v", n, err)
	}
	scalar, err := second.Next()
	if err != nil {
		t.Fatal(err)
	}
	if n, err := scalar.Int64(); err != nil || n != 5 {
		t.Fatalf("second stream scalar=%d, %v", n, err)
	}
	if _, err := second.Next(); !errors.Is(err, io.EOF) {
		t.Fatalf("second stream end=%v, want EOF", err)
	}
}

func TestParserCopiesUnpaddedInput(t *testing.T) {
	var p ondemand.Parser
	input := []byte(`{"v":1}`)
	doc, err := p.Iterate(input)
	if err != nil {
		t.Fatal(err)
	}
	input[5] = '9'
	v, err := doc.FindField("v")
	if err != nil {
		t.Fatal(err)
	}
	if n, err := v.Int64(); err != nil || n != 1 {
		t.Fatalf("Iterate copied input changed to %d, %v", n, err)
	}
}

func TestIterateAllowIncompleteEmptyAndFatalState(t *testing.T) {
	var p ondemand.Parser
	if _, err := p.IterateAllowIncompleteJSON(nil); !odErrorHas(err, sj.CodeEmpty, 0) {
		t.Fatalf("zero input error=%v, want empty at 0", err)
	}
	if _, err := p.IterateAllowIncompleteJSON([]byte("   ")); !odErrorHas(err, sj.CodeEmpty, 3) {
		t.Fatalf("whitespace input error=%v, want empty at 3", err)
	}
	if _, err := p.IterateAllowIncompleteJSON([]byte("\ufeff")); !odErrorHas(err, sj.CodeEmpty, 0) {
		t.Fatalf("BOM-only input error=%v, want empty at 0", err)
	}
	doc, err := p.IterateAllowIncompleteJSON([]byte(`{"a":1`))
	if err != nil {
		t.Fatal(err)
	}
	if !doc.IsAlive() {
		t.Fatal("fresh incomplete document is dead")
	}
	if err := doc.Validate(); sj.CodeOf(err) != sj.CodeIncompleteArrayOrObject &&
		sj.CodeOf(err) != sj.CodeTape {
		t.Fatalf("incomplete Validate error=%v", err)
	}
	if doc.IsAlive() {
		t.Fatal("fatal validation left incomplete document alive")
	}
	if err := doc.Rewind(); sj.CodeOf(err) != sj.CodeTape {
		t.Fatalf("Rewind after fatal validation=%v, want tape", err)
	}
}

func TestIterateIntoNilDocumentDelegates(t *testing.T) {
	var p ondemand.Parser
	doc, err := p.IterateInto(nil, []byte(`{"v":4}`))
	if err != nil {
		t.Fatal(err)
	}
	v, err := doc.FindField("v")
	if err != nil {
		t.Fatal(err)
	}
	if n, err := v.Int64(); err != nil || n != 4 {
		t.Fatalf("nil IterateInto v=%d, %v", n, err)
	}
	doc, err = p.IterateIntoPadded(nil, sj.Pad(`{"v":5}`))
	if err != nil {
		t.Fatal(err)
	}
	v, err = doc.FindField("v")
	if err != nil {
		t.Fatal(err)
	}
	if n, err := v.Int64(); err != nil || n != 5 {
		t.Fatalf("nil IterateIntoPadded v=%d, %v", n, err)
	}
}
