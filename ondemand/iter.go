package ondemand

import "github.com/sleepingeight/sj/internal/sjerr"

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
	objectPos   map[int]objectCursor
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
	it.b = b
	it.n = n
	it.idx = idx
	it.idxLen = len(idx) - 2
	it.base = 0
	it.pos = 0
	it.maxDepth = maxDepth
	it.scratch = it.scratch[:0]
	it.viewScratch = it.viewScratch[:0]
	it.cache[0].key = 0
	it.cache[1].key = 0
	if it.objectPos != nil {
		clear(it.objectPos)
	}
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
	idx := it.idx
	count := it.idxLen
	base := it.base
	maxDepth := int(it.maxDepth & depthMask)
	depth := 1
	p := pos + 1
	for p < count {
		off := int(idx[p] - base)
		depth += int(skipDelta[it.b[off]])
		p++
		if depth > maxDepth {
			if p < count {
				off = int(idx[p] - base)
				it.markDead()
				return p, errAt(sjerr.CodeDepth, int64(off))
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
