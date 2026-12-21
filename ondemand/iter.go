package ondemand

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
	b        []byte
	n        int
	idx      []uint32
	idxLen   int
	base     uint32
	pos      int
	maxDepth uint32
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
}
