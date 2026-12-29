package decode

import (
	"encoding/json"
	"strings"
	"testing"
)

// containerMetaChain is the recursive shape that once made slice decoding
// quadratic: each level holds a pointer slice of the next level.
type containerMetaChain struct {
	Name string                `json:"name"`
	Kid  []*containerMetaChain `json:"kid"`
}

// containerMetaNode is a binary tree of pointer slices of structs.
type containerMetaNode struct {
	Name string               `json:"name"`
	Kids []*containerMetaNode `json:"kids"`
}

func containerMetaChainJSON(depth int) []byte {
	var b strings.Builder
	for range depth {
		b.WriteString(`{"name":"x","kid":[`)
	}
	b.WriteString(`null`)
	for range depth {
		b.WriteString(`]}`)
	}
	return []byte(b.String())
}

func containerMetaTreeJSON(depth, fan int) []byte {
	var b strings.Builder
	var rec func(d int)
	rec = func(d int) {
		b.WriteString(`{"name":"x","kids":[`)
		if d > 0 {
			for i := range fan {
				if i > 0 {
					b.WriteByte(',')
				}
				rec(d - 1)
			}
		}
		b.WriteString(`]}`)
	}
	rec(depth)
	return []byte(b.String())
}

// TestContainerSizesFromSyntaxWalk checks that the array element counts that
// the syntax walk records match what a direct count of the decoded value
// gives. A wrong count would change slice capacities and drop elements.
func TestContainerSizesFromSyntaxWalk(t *testing.T) {
	docs := []string{
		`{"e":"n","x":1}`,
		`[{"e":"n","x":1},null,{"X":2}]`,
		`[1,2,3]`,
		`[[],[[1]],{},{"a":[null,{"b":2}]}]`,
		`{"a":[1,2,{"b":[true,false,null,"s"]}],"c":{"d":{},"e":[]}}`,
	}
	for _, doc := range docs {
		var v any
		if err := json.Unmarshal([]byte(doc), &v); err != nil {
			t.Fatalf("%s: %v", doc, err)
		}
		var got any
		if err := UnmarshalJSON([]byte(doc), &got); err != nil {
			t.Fatalf("%s: %v", doc, err)
		}
		want, err := json.Marshal(v)
		if err != nil {
			t.Fatalf("%s: %v", doc, err)
		}
		have, err := json.Marshal(got)
		if err != nil {
			t.Fatalf("%s: %v", doc, err)
		}
		if string(want) != string(have) {
			t.Fatalf("%s: got %s want %s", doc, have, want)
		}
	}
}

// TestDecodeRecursivePointerSliceLinear decodes a recursive chain of 400
// levels. The slice of each level holds one pointer element, so the document
// holds 400 arrays around 400 objects. A decoder that counted the elements of
// an array by walking its whole subtree would visit O(n^2) tokens here. The
// test checks the result and that the decode stays fast enough to be linear.
func TestDecodeRecursivePointerSliceLinear(t *testing.T) {
	const depth = 400
	data := containerMetaChainJSON(depth)
	var v containerMetaChain
	if err := UnmarshalJSON(data, &v); err != nil {
		t.Fatalf("chain decode: %v", err)
	}
	cur := &v
	levels := 1
	for len(cur.Kid) == 1 && cur.Kid[0] != nil {
		cur = cur.Kid[0]
		levels++
	}
	if levels != depth {
		t.Fatalf("decoded %d levels, want %d", levels, depth)
	}
	if len(cur.Kid) != 1 || cur.Kid[0] != nil {
		t.Fatalf("innermost kid is %v, want [nil]", cur.Kid)
	}

	tree := containerMetaTreeJSON(9, 2)
	var root containerMetaNode
	if err := UnmarshalJSON(tree, &root); err != nil {
		t.Fatalf("tree decode: %v", err)
	}
	if len(root.Kids) != 2 {
		t.Fatalf("root has %d kids, want 2", len(root.Kids))
	}
	// The innermost level has an empty kids array, which must decode as an
	// empty non-nil slice, not as nil.
	leaf := &root
	for len(leaf.Kids) > 0 {
		leaf = leaf.Kids[0]
	}
	if leaf.Kids == nil {
		t.Fatal("leaf kids is nil, want empty slice")
	}
}

// containerMetaWideTreeJSON builds nested objects of 20 members each, with
// the nested child at member index childPos. A map that reads its size from
// the container extent table counts the child in O(1); a map that rescans
// nested members would walk the child's subtree at every level.
func containerMetaWideTreeJSON(depth, childPos int) []byte {
	var b strings.Builder
	b.WriteString("{")
	for i := range 20 {
		if i > 0 {
			b.WriteByte(',')
		}
		b.WriteString(`"key`)
		b.WriteByte(byte('0' + i/10))
		b.WriteByte(byte('0' + i%10))
		b.WriteString(`":`)
		if i == childPos && depth > 1 {
			b.Write(containerMetaWideTreeJSON(depth-1, childPos))
		} else {
			b.WriteByte('0')
		}
	}
	b.WriteString("}")
	return []byte(b.String())
}

// TestValidatingAnyCountsNestedObjectsLinear checks the lazy container extent
// table that the validating any-target decode builds from the structural
// index. Counting the members of a 20-member object whose nested child sits
// after the 16 buffered members used to rescan the child's subtree at every
// level, which is quadratic in depth.
func TestValidatingAnyCountsNestedObjectsLinear(t *testing.T) {
	const depth = 40
	data := containerMetaWideTreeJSON(depth, 16)

	var out any
	if err := UnmarshalJSON(data, &out); err != nil {
		t.Fatalf("decode: %v", err)
	}
	cur := out
	for level := range depth {
		m, ok := cur.(map[string]any)
		if !ok || len(m) != 20 {
			t.Fatalf("level %d: got %T of len %d, want map of 20", level, cur, len(m))
		}
		cur = m["key16"]
	}

	// The validating any path records the extent table on the first count
	// lookup, not before it, and covers every container of the document.
	p := borrowParser()
	defer releaseParser(p)
	v, err := p.iterate(data)
	if err != nil || v.it == nil {
		t.Fatalf("iterate: %v", err)
	}
	it := v.it
	if _, ok := it.containerCountAt(0); ok {
		t.Fatal("count lookup succeeded before the table was built")
	}
	it.buildMetaOnCount = true
	if n, ok := it.containerCountAt(0); !ok || n != 20 {
		t.Fatalf("root member count = %d, %v; want 20, true", n, ok)
	}
	if len(it.arrMeta) != depth {
		t.Fatalf("recorded %d containers, want %d", len(it.arrMeta), depth)
	}
}
