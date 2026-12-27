package encode

import (
	"encoding/json"
	"strconv"
	"testing"
)

// TestStringAnyMapDirectWalkMatchesRange checks that the direct runtime map
// walk yields each entry exactly once for maps of many sizes. The cases
// include deletions and growth. These cases exercise tombstones and table
// directory splits.
func TestStringAnyMapDirectWalkMatchesRange(t *testing.T) {
	sizes := []int{1, 2, 3, 5, 8, 9, 16, 33, 100, 700, 4096, 20000}
	for _, n := range sizes {
		m := make(map[string]any, n)
		for i := range n {
			m[strconv.Itoa(i)] = i
		}
		check := func(t *testing.T, m map[string]any) {
			t.Helper()
			out, err := Marshal(m)
			if err != nil {
				t.Fatalf("Marshal: %v", err)
			}
			got := make(map[string]any, len(m))
			if err := json.Unmarshal(out, &got); err != nil {
				t.Fatalf("Unmarshal output: %v", err)
			}
			if len(got) != len(m) {
				t.Fatalf("got %d entries, want %d", len(got), len(m))
			}
			for k, v := range m {
				gv, ok := got[k]
				if !ok || gv != float64(v.(int)) {
					t.Fatalf("entry %q = %v, want %v (present=%v)", k, gv, v, ok)
				}
			}
		}
		t.Run("size="+strconv.Itoa(n), func(t *testing.T) {
			check(t, m)
			if n > 2 {
				removed := 0
				for k := range m {
					if removed >= n/3 {
						break
					}
					delete(m, k)
					removed++
				}
				check(t, m)
				for i := 0; i < n/2; i++ {
					m["k"+strconv.Itoa(i)] = i
				}
				check(t, m)
			}
		})
	}
}

// TestStringAnyMapEmptyIsObject checks the empty-map encoding and the nil-map
// encoding. The empty-map case covers the direct walk path when len is zero.
func TestStringAnyMapEmptyIsObject(t *testing.T) {
	for _, m := range []map[string]any{{}, make(map[string]any)} {
		out, err := Marshal(m)
		if err != nil {
			t.Fatalf("Marshal: %v", err)
		}
		if string(out) != "{}" {
			t.Fatalf("Marshal(%v) = %s, want {}", m, out)
		}
	}
	var nilMap map[string]any
	out, err := Marshal(nilMap)
	if err != nil {
		t.Fatalf("Marshal: %v", err)
	}
	if string(out) != "null" {
		t.Fatalf("Marshal(nil map) = %s, want null", out)
	}
}

// TestStringAnyMapKeyOrderTies checks map[string]any output against
// encoding/json. The keys share seven- and eight-byte prefixes, or they are
// short, or they contain escape characters. The cases cover the group,
// packed, and sorted paths.
func TestStringAnyMapKeyOrderTies(t *testing.T) {
	keys := []string{
		"", "a", "ab", "abc", "abcd", "abcde", "abcdef", "abcdefg",
		"abcdefgh", "abcdefghi", "prefix_0", "prefix_1", "prefix_10",
		"prefix_2", "prefix_20", "prefix_21", "prefix_3",
		"x\u2028y", "a\"b", "a<b", "a&b", "caf\u00e9",
	}
	for _, n := range []int{3, 4, 5, 7, 8, 9, 15, 16, 17, 31, 32, 63, 64, 65, 200} {
		m := make(map[string]any, n)
		for i := range n {
			k := keys[i%len(keys)]
			if i >= len(keys) {
				k += strconv.Itoa(i)
			}
			m[k] = i
		}
		parityMap(t, "string any keys n="+strconv.Itoa(n), m)
	}
	// Many keys share their first seven bytes and differ only later.
	shared := make(map[string]any, 40)
	for i := range 40 {
		shared["prefixed_key_"+strconv.Itoa((i*13)%40)] = i
	}
	parityMap(t, "string any shared prefix", shared)
}
