package decode

// Per-call decode arenas for slice backings and pointer targets.
//
// A decode call often builds thousands of small slice backings and pointer
// targets of one element type. Separate allocation of each object dominates
// the allocation count and the allocator CPU. The arenas carve each object
// from a typed chunk allocation. The GC then sees an exact pointer map for
// the whole chunk. The caller's slices and pointers reference disjoint, zeroed
// regions of that chunk. Every slice that an arena hands out keeps capacity
// equal to its length, or to its own reserved carve region. Therefore append
// never spills into a neighboring allocation.

import (
	"reflect"
	"unsafe"
)

type typedArenaEntry struct {
	plan *decodePlan
	data unsafe.Pointer
	// chunk keeps the typed allocation reachable while the call runs. The
	// interior pointers that the arena hands out keep it reachable after the
	// call.
	chunk reflect.Value
	used  int
	cap   int
}

// allocTypedBacking returns a zeroed pointer to count contiguous elements of
// plan's type. The returned region belongs only to the caller.
func (c *decodeContext) allocTypedBacking(plan *decodePlan, count int) unsafe.Pointer {
	if plan == nil || count <= 0 || plan.size == 0 || plan.t == nil {
		return nil
	}
	if plan.noPointers {
		return c.allocPointerFreeSlice(int(plan.size), int(plan.align), count)
	}
	entry := -1
	for i := range c.typedArenas {
		if c.typedArenas[i].plan != plan {
			continue
		}
		entry = i
		e := &c.typedArenas[i]
		if e.used+count <= e.cap {
			p := unsafe.Add(e.data, uintptr(e.used)*plan.size)
			e.used += count
			return p
		}
		break
	}
	chunkElems := count
	if entry >= 0 {
		// The type is already in use. Grow the next chunk geometrically. A call
		// with many small slices of one type then allocates O(log n) chunks
		// and not one chunk per few slices.
		e := &c.typedArenas[entry]
		targetBytes := c.arenaHint / 16
		targetBytes = max(targetBytes, 64)
		targetBytes = min(targetBytes, 4096)
		targetElems := targetBytes / int(plan.size)
		targetElems = max(targetElems, 1)
		targetElems = min(targetElems, 1024)
		growElems := min(e.cap*2, 32768/int(plan.size))
		if growElems > targetElems {
			targetElems = growElems
		}
		if chunkElems < targetElems {
			chunkElems = targetElems
		}
	}
	chunk := reflect.New(plan.chunkArrayType(chunkElems))
	data := chunk.UnsafePointer()
	if entry >= 0 {
		e := &c.typedArenas[entry]
		e.data = data
		e.chunk = chunk
		e.used = count
		e.cap = chunkElems
		return data
	}
	c.typedArenas = append(c.typedArenas, typedArenaEntry{
		plan:  plan,
		data:  data,
		chunk: chunk,
		used:  count,
		cap:   chunkElems,
	})
	return data
}

// chunkArrayType returns the cached reflect type of [count]Elem for plan.
// Plans live in per-parser stores, so this cache needs no synchronization.
func (p *decodePlan) chunkArrayType(count int) reflect.Type {
	if t, ok := p.arenaChunkTypes[count]; ok {
		return t
	}
	t := reflect.ArrayOf(count, p.t)
	if p.arenaChunkTypes == nil {
		p.arenaChunkTypes = make(map[int]reflect.Type, 4)
	}
	p.arenaChunkTypes[count] = t
	return t
}

// allocPointerFreeSlice reserves a zeroed pointer-free backing for count
// elements of size bytes and alignment align. All pointer-free backings in a
// call share one byte pool. This pool is safe because no GC pointers reside
// in it.
func (c *decodeContext) allocPointerFreeSlice(size, align, count int) unsafe.Pointer {
	if count <= 0 || size <= 0 {
		return unsafe.Pointer(&decodeEmptySliceBase)
	}
	need := size * count
	used := c.byteUsed
	if align > 1 {
		if rem := used % align; rem != 0 {
			used += align - rem
		}
	}
	if used+need <= len(c.byteArena) {
		base := unsafe.Pointer(unsafe.SliceData(c.byteArena))
		c.byteUsed = used + need
		return unsafe.Add(base, uintptr(used))
	}
	chunk := need
	if len(c.byteArena) > 0 {
		target := c.arenaHint / 16
		target = max(target, 64)
		target = min(target, 8192)
		target = max(target, min(c.byteChunk*2, 8192))
		if chunk < target {
			chunk = target
		}
	}
	buf := make([]byte, chunk)
	c.byteArena = buf
	c.byteChunk = chunk
	base := unsafe.Pointer(unsafe.SliceData(buf))
	c.byteUsed = need
	return base
}
