package ondemand

import (
	"testing"

	"github.com/sleepingeight/sj"
	"github.com/sleepingeight/sj/internal/stage1"
	sjutf8 "github.com/sleepingeight/sj/internal/utf8"
)

func TestODContainerSafetyAndDeferredArraySkip(t *testing.T) {
	doc, it := parseODForTest(t, `[[1,2],{"a":3},"x"]`, 0)
	array, err := doc.Root().Array()
	if err != nil {
		t.Fatal(err)
	}
	child, ok, err := array.Next()
	if err != nil || !ok {
		t.Fatalf("first Next ok=%v err=%v", ok, err)
	}
	if it.safeState != 2 {
		t.Fatalf("safeState = %d, want 2", it.safeState)
	}
	if array.pos >= 0 {
		t.Fatalf("safe container cursor pos = %d, want deferred negative", array.pos)
	}
	childArray, err := child.Array()
	if err != nil {
		t.Fatal(err)
	}
	if err := childArray.Range(func(Value) bool { return true }); err != nil {
		t.Fatal(err)
	}
	next, ok, err := array.Next()
	if err != nil || !ok {
		t.Fatalf("second Next ok=%v err=%v", ok, err)
	}
	obj, err := next.Object()
	if err != nil {
		t.Fatal(err)
	}
	if err := obj.Range(func(Field) bool { return true }); err != nil {
		t.Fatal(err)
	}
	tail, ok, err := array.Next()
	if err != nil || !ok {
		t.Fatalf("third Next ok=%v err=%v", ok, err)
	}
	if s, err := tail.String(); err != nil || s != "x" {
		t.Fatalf("tail = %q, %v", s, err)
	}
	if _, ok, err := array.Next(); err != nil || ok {
		t.Fatalf("end Next ok=%v err=%v", ok, err)
	}
	// Unsafe documents stay on eager skip and report structural mismatches.
	_, it = parseODForTest(t, `[[1,2}`, 0)
	it.checkContainersSafe()
	if it.safeState != 1 {
		t.Fatalf("mismatched brackets safeState = %d, want 1", it.safeState)
	}
	_, it = parseODForTest(t, `[[1]]`, 1)
	it.checkContainersSafe()
	if it.safeState != 1 {
		t.Fatalf("depth-limited safeState = %d, want 1", it.safeState)
	}
}

func TestODCurrentDepthAndAtEnd(t *testing.T) {
	doc, _ := parseODForTest(t, `{"a":{"b":[1,{"c":2}]}}`, 0)
	if !doc.IsAlive() {
		t.Fatal("fresh document not alive")
	}
	if d := doc.CurrentDepth(); d != 1 {
		t.Errorf("root depth = %d, want 1", d)
	}
	if doc.AtEnd() {
		t.Error("root AtEnd = true before consuming")
	}
	av, err := doc.FindField("a")
	if err != nil {
		t.Fatal(err)
	}
	if d := av.CurrentDepth(); d != 2 {
		t.Errorf("a depth = %d, want 2", d)
	}
	bv, err := av.FindField("b")
	if err != nil {
		t.Fatal(err)
	}
	if d := bv.CurrentDepth(); d != 3 {
		t.Errorf("b depth = %d, want 3", d)
	}
	doc, _ = parseODForTest(t, `42`, 0)
	sv := doc.Root()
	if sv.AtEnd() {
		t.Error("fresh scalar root AtEnd = true")
	}
	if _, err := sv.Int64(); err != nil {
		t.Fatal(err)
	}
	if !sv.AtEnd() {
		t.Error("consumed scalar root AtEnd = false")
	}
	if d := sv.CurrentDepth(); d != 1 {
		t.Errorf("scalar depth = %d, want 1", d)
	}
	// Dead iterators report depth 0 and are not at end.
	doc, it := parseODForTest(t, `{"a":{"b":1}}`, 1)
	if _, err := doc.Root().skipValue(0); sj.CodeOf(err) != sj.CodeDepth {
		t.Fatalf("skip depth err = %v", err)
	}
	if d := doc.Root().CurrentDepth(); d != 0 || doc.Root().AtEnd() || it.isDead() != true {
		t.Fatalf("dead state depth=%d atEnd=%v", d, doc.Root().AtEnd())
	}
}

func TestObjectCursorTableResetAndSpill(t *testing.T) {
	var sb []byte
	sb = append(sb, '{')
	for i := range 6 {
		if i > 0 {
			sb = append(sb, ',')
		}
		sb = append(sb, []byte(`"o`+string(rune('0'+i))+`":{"a":`+string(rune('0'+i))+`}`)...)
	}
	sb = append(sb, '}')
	doc, it := parseODForTest(t, string(sb), 0)
	for i := range 6 {
		value, err := doc.FindFieldUnordered("o" + string(rune('0'+i)))
		if err != nil {
			t.Fatal(err)
		}
		obj, err := value.Object()
		if err != nil {
			t.Fatal(err)
		}
		field, err := obj.FindField("a")
		if err != nil {
			t.Fatal(err)
		}
		if n, err := field.Int64(); err != nil || n != int64(i) {
			t.Fatalf("o%d.a = %d, %v", i, n, err)
		}
	}
	if it.objectPos == nil || len(it.objectPos.entries) == 0 {
		t.Fatal("spilled object cursors did not use sorted table")
	}
	if len(it.objectPos.overflow) != 0 {
		t.Fatalf("monotonic cursors spilled to map: %v", it.objectPos.overflow)
	}

	// Reusing the iterator for a new document must clear all cursor state.
	nextInput := []byte(`{"a":1,"b":2}`)
	idx, err := stage1.ScanIndexes(nextInput, len(nextInput), nil)
	if err != nil {
		t.Fatal(err)
	}
	if !sjutf8.Valid(nextInput) {
		t.Fatal("invalid test input")
	}
	if it.lastEndKey == 0 {
		t.Fatal("test setup did not populate lastEnd cache")
	}
	it.reset(nextInput, len(nextInput), idx, defaultMaxDepth)
	if it.lastEndKey != 0 || it.lastEndPos != 0 {
		t.Fatalf("reset kept lastEnd=(%d,%d)", it.lastEndKey, it.lastEndPos)
	}
	doc.v = Value{it: it, start: 0}
	v, err := doc.FindField("a")
	if err != nil {
		t.Fatalf("find a after reset: %v", err)
	}
	if n, err := v.Int64(); err != nil || n != 1 {
		t.Fatalf("a = %d, %v", n, err)
	}
}

func TestObjectCursorOutOfRangeSpill(t *testing.T) {
	it := &iterator{}
	it.setObjectPosition(0, objectCursor{pos: 3})
	it.setObjectPosition(0, objectCursor{pos: cursorPosMask + 5, pendingValue: true})
	cur, ok := it.lookupObjectCursor(0)
	if !ok || cur.pos != cursorPosMask+5 || !cur.pendingValue {
		t.Fatalf("out-of-range pos cursor = %+v, %v", cur, ok)
	}
	it.setObjectPosition(0, objectCursor{pos: 7})
	cur, ok = it.lookupObjectCursor(0)
	if !ok || cur.pos != 7 || cur.pendingValue {
		t.Fatalf("updated cursor = %+v, %v", cur, ok)
	}

	large := cursorKeyMask + 10
	it.setObjectPosition(large, objectCursor{pos: 5, pendingValue: true})
	cur, ok = it.lookupObjectCursor(large)
	if !ok || cur.pos != 5 || !cur.pendingValue {
		t.Fatalf("out-of-range cursor = %+v, %v", cur, ok)
	}
	if it.objectPos == nil || it.objectPos.overflow == nil {
		t.Fatal("out-of-range cursor did not use overflow map")
	}
	it.setObjectPosition(-1, objectCursor{pos: 2})
	if cur, ok := it.lookupObjectCursor(-1); !ok || cur.pos != 2 {
		t.Fatalf("negative start cursor = %+v, %v", cur, ok)
	}
	it.setObjectPosition(4, objectCursor{pos: -1})
	if cur, ok := it.lookupObjectCursor(4); !ok || cur.pos != -1 {
		t.Fatalf("negative pos cursor = %+v, %v", cur, ok)
	}

	tbl := &objectCursorTable{maxStart: -1}
	tbl.set(5, objectCursor{pos: 3})
	tbl.set(5, objectCursor{pos: cursorPosMask + 5, pendingValue: true})
	tbl.set(5, objectCursor{pos: 7})
	if cur, ok := tbl.get(5); !ok || cur.pos != 7 || cur.pendingValue {
		t.Fatalf("table shadowed cursor = %+v, %v", cur, ok)
	}
	tbl.set(5, objectCursor{pos: -1})
	if cur, ok := tbl.get(5); !ok || cur.pos != -1 {
		t.Fatalf("table negative cursor = %+v, %v", cur, ok)
	}
	for _, e := range tbl.entries {
		if e.key&^uint32(objectCursorPending) == 6 {
			t.Fatal("overflow entry also remained in sorted table")
		}
	}
}

func TestODDeferredChildNotConsumedAndAtEnd(t *testing.T) {
	doc, it := parseODForTest(t, `[[1,2],3]`, 0)
	array, err := doc.Root().Array()
	if err != nil {
		t.Fatal(err)
	}
	child, ok, err := array.Next()
	if err != nil || !ok {
		t.Fatalf("first Next ok=%v err=%v", ok, err)
	}
	if it.safeState != 2 || array.pos >= 0 {
		t.Fatalf("expected deferred child, safeState=%d pos=%d", it.safeState, array.pos)
	}
	childArray, err := child.Array()
	if err != nil {
		t.Fatal(err)
	}
	if _, _, err := childArray.Next(); err != nil {
		t.Fatal(err)
	}
	// Parent must resolve the partially consumed child and return 3.
	next, ok, err := array.Next()
	if err != nil || !ok {
		t.Fatalf("parent Next ok=%v err=%v", ok, err)
	}
	if n, err := next.Int64(); err != nil || n != 3 {
		t.Fatalf("parent next value = %d, %v", n, err)
	}
	if _, ok, err := array.Next(); err != nil || ok {
		t.Fatalf("array end ok=%v err=%v", ok, err)
	}
	// Old port parity: AtEnd tracks objects/scalars, not root arrays.
	if doc.AtEnd() {
		t.Fatal("root array AtEnd = true, want documented false parity")
	}

	doc, _ = parseODForTest(t, `{"a":1}`, 0)
	obj, err := doc.Root().Object()
	if err != nil {
		t.Fatal(err)
	}
	if err := obj.Range(func(Field) bool { return true }); err != nil {
		t.Fatal(err)
	}
	if !doc.AtEnd() {
		t.Fatal("consumed root object AtEnd = false")
	}

	var zero Value
	if zero.CurrentDepth() != 0 || zero.AtEnd() || zero.IsAlive() {
		t.Fatal("zero Value has active state")
	}
}
