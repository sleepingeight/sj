package decode

// Per-call boxing arenas for interface{} decoding.
//
// A decode into interface{} builds one boxed interface value per scalar and
// per nested slice. A float64 or a string header that goes through a normal
// conversion allocates a tiny heap object per value. This allocation
// dominates the allocation count of generic decoding. These arenas instead
// hand out boxes from typed chunks that grow geometrically. One allocation
// then serves many values. The GC sees exact pointer maps for the chunks that
// hold strings and slice headers.

import "unsafe"

// stringBox is the storage behind an interface that holds a string. A string
// header in a typed field keeps the pointer map of the chunk exact.
type stringBox struct {
	s string
}

// sliceAnyBox is the storage behind an interface that holds a []any slice.
type sliceAnyBox struct {
	s []any
}

// efaceWords matches the layout of an interface value.
type efaceWords struct {
	typ  unsafe.Pointer
	data unsafe.Pointer
}

var (
	float64TypeWord  = efaceTypeWord(any(float64(0)))
	int64TypeWord    = efaceTypeWord(any(int64(0)))
	uint64TypeWord   = efaceTypeWord(any(uint64(0)))
	stringTypeWord   = efaceTypeWord(any(""))
	sliceAnyTypeWord = efaceTypeWord(any([]any(nil)))
)

// boxedAny makes an interface value from a concrete type word and a pointer
// to the value's storage.
func boxedAny(typ, data unsafe.Pointer) any {
	var e efaceWords
	e.typ = typ
	e.data = data
	return *(*any)(unsafe.Pointer(&e))
}

// boxChunkLen picks the next chunk length for a boxing arena. The first chunk
// follows the size hint of the document. Each later chunk doubles up to a
// cap. A large document then needs O(log n) chunk allocations.
func (c *decodeContext) boxChunkLen(prev int) int {
	if prev == 0 {
		n := c.arenaHint / 32
		if n < 2 {
			return 2
		}
		if n > 64 {
			return 64
		}
		return n
	}
	if prev > 1024 {
		return 1024
	}
	return prev * 2
}

// newAnyBacking carves a zero-length slice with capacity n from the per-call
// []any arena. A backing that a call returns keeps its chunk alive. The GC
// pointer map then covers every element in the chunk.
func (c *decodeContext) newAnyBacking(n int) []any {
	if n <= 0 {
		return nil
	}
	if len(c.anySliceR) < n {
		chunk := c.anyChunk
		if chunk == 0 {
			chunk = min(max(c.arenaHint/64, 8), 64)
		} else if chunk < 4096 {
			chunk = min(chunk*2, 4096)
		}
		chunk = max(chunk, n)
		c.anyChunk = chunk
		c.anySliceR = make([]any, chunk)
	}
	out := c.anySliceR[:0:n]
	c.anySliceR = c.anySliceR[n:]
	return out
}

// boxArena hands out boxed values from chunks that grow geometrically. One
// allocation then serves many interface values.
type boxArena[T any] struct {
	chunk []T
	next  int
}

func (a *boxArena[T]) alloc(c *decodeContext) *T {
	if a.next >= len(a.chunk) {
		a.chunk = make([]T, c.boxChunkLen(len(a.chunk)))
		a.next = 0
	}
	p := &a.chunk[a.next]
	a.next++
	return p
}

func boxValue[T any](c *decodeContext, a *boxArena[T], v T, typeWord unsafe.Pointer) any {
	p := a.alloc(c)
	*p = v
	return boxedAny(typeWord, unsafe.Pointer(p))
}

// boxString stores s in a string box and returns an interface holding it.
func (c *decodeContext) boxString(s string) any {
	if s == "" {
		return ""
	}
	b := c.stringBoxes.alloc(c)
	b.s = s
	return boxedAny(stringTypeWord, unsafe.Pointer(b))
}

// boxSliceAny stores the slice header in a slice box and returns an interface
// that holds it.
func (c *decodeContext) boxSliceAny(s []any) any {
	b := c.sliceBoxes.alloc(c)
	b.s = s
	return boxedAny(sliceAnyTypeWord, unsafe.Pointer(b))
}

func (c *decodeContext) boxFloat64(f float64) any {
	return boxValue(c, &c.floatBoxes, f, float64TypeWord)
}

func (c *decodeContext) boxInt64(v int64) any {
	return boxValue(c, &c.intBoxes, v, int64TypeWord)
}

func (c *decodeContext) boxUint64(v uint64) any {
	return boxValue(c, &c.uintBoxes, v, uint64TypeWord)
}
