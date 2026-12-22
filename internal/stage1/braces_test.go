package stage1_test

import (
	"testing"

	"github.com/sleepingeight/sj/internal/stage1"
)

func TestCheckBraces(t *testing.T) {
	makeBlock := func(text string) ([]byte, []uint64) {
		b := make([]byte, stage1.StreamChunkBlockSize)
		for i := range b {
			b[i] = ' '
		}
		copy(b, text)
		var structural, braces uint64
		for i, c := range []byte(text) {
			bit := uint64(1) << uint(i)
			switch c {
			case '{', '}', '[', ']':
				structural |= bit
				braces |= bit
			case ',':
				structural |= bit
			}
		}
		return b, []uint64{structural, braces}
	}
	check := func(name, text string, maxDepth int, want bool) {
		t.Helper()
		b, masks := makeBlock(text)
		if got := stage1.CheckBraces(b, masks, 1, maxDepth); got != want {
			t.Fatalf("%s: CheckBraces = %v, want %v", name, got, want)
		}
	}
	check("balanced", `{"a":[1,2]}`, 2, true)
	check("nested limit", `{"a":[1,2]}`, 1, false)
	check("mismatched", `{"a":[1,2}]`, 2, false)
	check("extra close", `{"a":1}}`, 2, false)
	check("unclosed", `{"a":[1,2]`, 2, false)
	check("close first", `}`, 2, false)

	b, masks := makeBlock(`{}`)
	if stage1.CheckBraces(b, masks, 0, 2) {
		t.Fatal("zero blocks returned true")
	}
	if !stage1.CheckBraces(b[:63], masks, 1, 2) {
		t.Fatal("balanced short input returned false")
	}
	if stage1.CheckBraces(b, masks[:1], 1, 2) {
		t.Fatal("short brace slice returned true")
	}
}

func TestCheckBracesCrossBlockAndDepth(t *testing.T) {
	openBytes := func(n int) []byte {
		b := make([]byte, n*stage1.StreamChunkBlockSize)
		for i := range b {
			b[i] = ' '
		}
		return b
	}
	set := func(b []byte, masks []uint64, pos int, c byte) {
		b[pos] = c
		block := pos / stage1.StreamChunkBlockSize
		bit := uint64(1) << (uint(pos) % stage1.StreamChunkBlockSize)
		masks[2*block] |= bit
		masks[2*block+1] |= bit
	}

	b := openBytes(2)
	masks := make([]uint64, 4)
	for i := range 64 {
		set(b, masks, i, '{')
		set(b, masks, 64+i, '}')
	}
	if !stage1.CheckBraces(b, masks, 2, 64) {
		t.Fatal("depth 64 balanced across blocks rejected")
	}
	if stage1.CheckBraces(b, masks, 2, 63) {
		t.Fatal("depth 64 accepted with maxDepth 63")
	}

	b = openBytes(3)
	masks = make([]uint64, 6)
	for i := range 64 {
		set(b, masks, i, '{')
	}
	set(b, masks, 64, '{')
	for i := range 63 {
		set(b, masks, 65+i, '}')
	}
	set(b, masks, 128, '}')
	set(b, masks, 129, '}')
	if len(masks) < 6 {
		t.Fatal("unexpected brace slice length")
	}
	if stage1.CheckBraces(b, masks, 3, 64) {
		t.Fatal("depth 65 accepted")
	}

	b = openBytes(2)
	masks = make([]uint64, 4)
	set(b, masks, 0, '{')
	set(b, masks, 64, ']')
	if stage1.CheckBraces(b, masks, 2, 2) {
		t.Fatal("mismatched delimiters across blocks accepted")
	}

	b = openBytes(2)
	masks = make([]uint64, 4)
	copy(b[0:11], []byte(`{"a":"{{{}}`))
	set(b, masks, 0, '{')
	set(b, masks, 10, '}')
	if !stage1.CheckBraces(b, masks, 2, 2) {
		t.Fatal("unmarked braces inside string rejected")
	}
}
