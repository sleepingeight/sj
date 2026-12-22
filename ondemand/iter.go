package ondemand

import (
	"unsafe"

	"github.com/sleepingeight/sj/internal/sjerr"
)

const (
	defaultMaxDepth = 1024
	// depthDead marks a document that hit a fatal iteration error.
	depthDead = 1 << 31
	// depthMask selects the nesting limit bits of maxDepth.
	depthMask = depthDead - 1
)

// iterator holds the state shared by values in one on-demand document. It
// borrows the document bytes and walks structural indexes produced by stage 1.
type iterator struct {
	b           []byte
	n           int
	idx         []uint32
	idxLen      int
	base        uint32
	maxDepth    uint32
	pos         int
	scratch     []byte
	viewScratch []byte
	cache       [2]objectCursorSlot
	objectPos   *objectCursorTable
	safeState   uint8
	lastEndKey  uint32
	lastEndPos  uint32
}

func (it *iterator) isDead() bool { return it.maxDepth&depthDead != 0 }

func (it *iterator) markDead() { it.maxDepth |= depthDead }

// count returns the number of structural index entries that belong to the
// document, excluding the two trailing sentinels.
func (it *iterator) count() int { return it.idxLen }

// at returns the byte offset of structural index entry i.
func (it *iterator) at(i int) int {
	if i >= it.idxLen {
		return it.n
	}
	return int(it.idx[i] - it.base)
}

// byteAt returns the byte at the offset of structural index entry i.
func (it *iterator) byteAt(i int) byte { return it.b[it.at(i)] }

func (it *iterator) reset(b []byte, n int, idx []uint32, maxDepth uint32) {
	// Reused parser buffers keep the same backing arrays across documents.
	// Update only the slice length in that case to avoid GC write barriers
	// for unchanged pointer fields.
	if unsafe.SliceData(it.b) == unsafe.SliceData(b) {
		*(*int)(unsafe.Add(unsafe.Pointer(&it.b), unsafe.Sizeof(uintptr(0)))) = len(b)
	} else {
		it.b = b
	}
	it.n = n
	if unsafe.SliceData(it.idx) == unsafe.SliceData(idx) {
		*(*int)(unsafe.Add(unsafe.Pointer(&it.idx), unsafe.Sizeof(uintptr(0)))) = len(idx)
	} else {
		it.idx = idx
	}
	it.idxLen = len(idx) - 2
	it.base = 0
	it.pos = 0
	it.maxDepth = maxDepth
	it.scratch = it.scratch[:0]
	it.viewScratch = it.viewScratch[:0]
	it.cache[0].key = 0
	it.cache[1].key = 0
	if it.objectPos != nil {
		it.objectPos.reset()
	}
	it.safeState = 0
	it.lastEndKey = 0
	it.lastEndPos = 0
}

var skipDelta = func() (t [256]int8) {
	t['{'] = 1
	t['['] = 1
	t['}'] = -1
	t[']'] = -1
	return
}()

// skipValue returns the index position just past the value starting at pos.
// Fatal errors mark the iterator dead.
func (v Value) skipValue(pos int) (int, error) {
	it := v.it
	if uint(pos) >= uint(it.idxLen) {
		it.markDead()
		return pos, errAt(sjerr.CodeIncompleteArrayOrObject, int64(it.n))
	}
	c := it.byteAt(pos)
	switch c {
	case '"':
		if pos+1 >= it.idxLen {
			return pos, errAt(sjerr.CodeUnclosedString, int64(it.n))
		}
		return pos + 2, nil
	case '{', '[':
		return it.skipContainer(pos)
	default:
		return pos + 1, nil
	}
}

// skipContainer returns the index position just after the container at pos.
func (it *iterator) skipContainer(pos int) (int, error) {
	if it.lastEndKey != 0 && it.lastEndKey == uint32(pos+1) {
		return int(it.lastEndPos), nil
	}
	count := it.idxLen
	p := pos + 1
	if it.safeState == 2 {
		depth := 1
		for p < count {
			switch it.byteAt(p) {
			case '{', '[':
				depth++
			case '}', ']':
				depth--
				if depth == 0 {
					return p + 1, nil
				}
			}
			p++
		}
		it.markDead()
		return p, errAt(sjerr.CodeIncompleteArrayOrObject, int64(it.n))
	}
	maxDepth := int(it.maxDepth & depthMask)
	depth := 1
	for p < count {
		depth += int(skipDelta[it.byteAt(p)])
		p++
		if depth > maxDepth {
			if p < count {
				it.markDead()
				return p, errAt(sjerr.CodeDepth, int64(it.at(p)))
			}
			break
		}
		if depth == 0 {
			return p, nil
		}
	}
	it.markDead()
	return p, errAt(sjerr.CodeIncompleteArrayOrObject, int64(it.n))
}

func (it *iterator) noteContainerEnd(start, end int) {
	it.lastEndKey = uint32(start + 1)
	it.lastEndPos = uint32(end)
}

var braceKind = func() (t [256]uint8) {
	t['['] = 1
	t['{'] = 3
	t[']'] = 4
	t['}'] = 6
	return
}()

// checkContainersSafe verifies once per document that its containers are
// balanced, type-matched, and within the depth limit.
func (it *iterator) checkContainersSafe() {
	if it.safeState == 2 {
		return
	}
	it.safeState = 1
	var stack uint64
	depth := 0
	maxDepth := int(it.maxDepth & depthMask)
	for p := 0; p < it.idxLen; p++ {
		k := braceKind[it.byteAt(p)]
		if k == 0 {
			continue
		}
		if k&1 != 0 {
			depth++
			if depth > maxDepth || depth > 64 {
				return
			}
			stack = stack<<1 | uint64(k>>1&1)
		} else {
			if depth == 0 || uint64(k>>1&1) != stack&1 {
				return
			}
			stack >>= 1
			depth--
		}
	}
	if depth == 0 {
		it.safeState = 2
	}
}
