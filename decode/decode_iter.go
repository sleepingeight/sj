package decode

import (
	"unsafe"

	"github.com/sleepingeight/sj"
)

const (
	// defaultMaxDepth matches the scanner nesting limit of encoding/json.
	// Unmarshal then accepts the same 10000-level indentation that Valid
	// accepts.
	defaultMaxDepth = maxValidDepth
	// depthDead marks a document that hit a fatal iteration error.
	depthDead = 1 << 31
	// depthMask selects the nesting limit bits of maxDepth.
	depthMask = depthDead - 1
)

// iterator holds the state shared by values in one decoded document. It
// borrows the document bytes. It walks the structural indexes that the
// scanner produces.
type iterator struct {
	// Nested float slice decoders collect elements in these per-level scratch
	// buffers. The buffers stay on the pooled iterator, so their backing is
	// reused across calls. They size each slice backing and need no separate
	// structural-index count pass.
	nestedF     [nestedFloatScratchDepth][]float64
	nestedH     [nestedFloatScratchDepth][]decodeSliceHeader
	nestedLevel int
	b           []byte
	n           int
	idx         []uint32
	idxLen      int
	base        uint32
	maxDepth    uint32
	pos         int
	// depth is the container nesting depth. It is 1 at the document root, adds
	// one inside each open container, and is 0 when the iterator is abandoned.
	depth int
	// err is the sticky cursor error. After it is set, later cursor operations
	// report it again until the document is reset.
	err    sj.Code
	errOff int64
	// abandoned marks an iterator that does not hold the document.
	abandoned bool
	// rootChecked records that the root container guard ran for this document.
	rootChecked bool
	scratch     []byte
	viewScratch []byte
	noBackslash bool
	// fixUTF8 marks a document whose bytes hold invalid UTF-8. String
	// materialization then replaces invalid bytes with U+FFFD, as
	// encoding/json does. Valid documents keep the flag false and pay no
	// validation cost.
	fixUTF8 bool
	// arrMeta records the extent of each non-empty container recorded by the
	// last syntax walk. Entry i packs the structural index of the container's
	// opening bracket in the high 32 bits and the index of its closing bracket
	// in the low 32 bits. Entries are in opening-bracket order, so a lookup is
	// a cursor scan with a binary-search fallback. The scratch belongs to the
	// parser and is reset, not cleared, on every document reset.
	arrMeta   []uint64
	arrCount  []uint32
	arrCursor int
	// arrEntry is the per-depth scratch of the syntax walk's container
	// recording. It holds the arrMeta index of the container open at a depth.
	// It lives here rather than on the walk's stack so the walk keeps its
	// register budget when recording is off. Documents nested deeper than
	// len(arrEntry) use the heap table.
	arrEntry     [64]uint32
	arrEntryHeap []uint32
	// arrDepthCount holds the running element or member count of the
	// container open at a depth, for the inline depth range. The walk writes
	// it into arrCount when the container closes.
	arrDepthCount [64]uint32
	safeState     uint8
	// noArrMeta tells the syntax walk that the decode will not consult the
	// array lengths, as when the whole root value goes to a raw hook.
	noArrMeta bool
	// buildMetaOnCount tells containerCountAt to record the container extents
	// from the structural index on the first miss. The validating any-target
	// path decodes without the syntax walk, so its counts would otherwise
	// rescan nested subtrees.
	buildMetaOnCount bool
	// metaFromIndex records that the extent table was built or attempted from
	// the structural index for this document.
	metaFromIndex bool
	lastEndKey    uint32
	lastEndPos    uint32
	decodeCache   *decodePlanStore
	scalarKind    uint8
	scalarVal     uint64
	// streaming marks a view into a larger stream. The input tail is not the
	// end of the document in that view.
	streaming bool
	// quietErr makes validateSyntaxWalk return a static error on failure. The
	// stream chunk lookahead uses it and discards the reason.
	quietErr bool
}

func (it *iterator) isDead() bool { return it.maxDepth&depthDead != 0 || it.abandoned }

func (it *iterator) markDead() { it.maxDepth |= depthDead }

// abandon releases the document from the iterator.
func (it *iterator) abandon() {
	it.abandoned = true
	it.depth = 0
}

// setError records the first cursor error and returns it. Later errors keep
// the first code and offset.
func (it *iterator) setError(code sj.Code, offset int64) error {
	if code == sj.CodeOK {
		return nil
	}
	if it.err == sj.CodeOK {
		it.err = code
		it.errOff = offset
	}
	return errAt(it.err, it.errOff)
}

// atEnd reports whether the token cursor reached the end of the document.
func (it *iterator) atEnd() bool { return it.pos >= it.idxLen }

// step returns the token index after the token at p. A structural index
// keeps both quotes of a string. An advance past a string therefore skips
// its closing quote too.
func (it *iterator) step(p int) int {
	if p < it.idxLen && it.byteAt(p) == '"' {
		return p + 2
	}
	return p + 1
}

// prev returns the token index before the token at p.
func (it *iterator) prev(p int) int {
	q := p - 1
	if q > 0 && it.byteAt(q) == '"' && it.byteAt(q-1) == '"' {
		return q - 1
	}
	return q
}

// dead records a fatal error and marks the iterator dead.
func (it *iterator) dead(code sj.Code, offset int64) error {
	it.maxDepth |= depthDead
	return it.setError(code, offset)
}

// count returns the number of structural index entries that belong to the
// document, excluding the two trailing sentinels.
func (it *iterator) count() int { return it.idxLen }

// arrEntrySlot returns the per-depth scratch slot that holds the arrMeta
// index of the container open at depth. Depth starts at 1.
func (it *iterator) arrEntrySlot(depth int) *uint32 {
	if depth < len(it.arrEntry) {
		return &it.arrEntry[depth]
	}
	d := depth - len(it.arrEntry)
	if d >= cap(it.arrEntryHeap) {
		grow := make([]uint32, d+1, (d+1)*2)
		copy(grow, it.arrEntryHeap)
		it.arrEntryHeap = grow
	} else if d >= len(it.arrEntryHeap) {
		it.arrEntryHeap = it.arrEntryHeap[:d+1]
	}
	return &it.arrEntryHeap[d]
}

// beginContainerMeta starts a container-end entry for the non-empty container
// whose opening bracket is at structural index open. closeContainerMeta stores
// the index of its closing bracket. Both belong to the syntax walk and record
// every container of the document, so a skipped or counted subtree needs no
// rescan of its tokens.
func (it *iterator) beginContainerMeta(depth, open int) {
	it.arrMeta = append(it.arrMeta, uint64(uint32(open))<<32)
	it.arrCount = append(it.arrCount, 0)
	*it.arrEntrySlot(depth) = uint32(len(it.arrMeta) - 1)
}

// closeContainerMeta stores the closing-bracket index of the container at
// depth in its arrMeta entry.
func (it *iterator) closeContainerMeta(depth, close int) {
	it.arrMeta[*it.arrEntrySlot(depth)] |= uint64(uint32(close))
}

// containerEntryAt returns the arrMeta entry index and the closing-bracket
// structural index that the syntax walk recorded for the container whose
// opening bracket is at structural index pos. ok is false when no end was
// recorded at that position. Decoding asks in near token order, so the cursor
// answers a forward query by scanning and a backward query by binary search
// without rewinding the cursor.
func (it *iterator) containerEntryAt(pos int) (int, int, bool) {
	metas := it.arrMeta
	if len(metas) == 0 {
		return 0, 0, false
	}
	key := uint64(uint32(pos))
	i := it.arrCursor
	if i < len(metas) && metas[i]>>32 <= key {
		for i < len(metas) && metas[i]>>32 < key {
			i++
		}
	} else {
		lo, hi := 0, min(i, len(metas))
		for lo < hi {
			mid := int(uint(lo+hi) >> 1)
			if metas[mid]>>32 < key {
				lo = mid + 1
			} else {
				hi = mid
			}
		}
		i = lo
	}
	if i < len(metas) && metas[i]>>32 == key {
		it.arrCursor = i + 1
		if end := uint32(metas[i]); end != 0 {
			return i, int(end), true
		}
	}
	return 0, 0, false
}

// containerCountAt returns the exact top-level element or member count that
// the syntax walk recorded for the container whose opening bracket is at
// structural index pos. ok is false when no container meta was recorded for
// that position.
func (it *iterator) containerCountAt(pos int) (int, bool) {
	if it.buildMetaOnCount && !it.metaFromIndex {
		it.buildMetaOnCount = false
		it.recordContainerMetaFromIndex()
	}
	entry, _, ok := it.containerEntryAt(pos)
	if !ok {
		return 0, false
	}
	return int(it.arrCount[entry]), true
}

// recordContainerMetaFromIndex records the closing-bracket index and the
// top-level element or member count of every container in one pass over the
// structural index. The syntax walk records the same table as it validates.
// The validating any-target path skips that walk, so it builds the table here
// on the first count lookup and counts nested containers in O(1) instead of
// rescanning each subtree. A document that does not end exactly at the last
// structural index clears the table: lookups then fall back to scanning.
func (it *iterator) recordContainerMetaFromIndex() {
	it.metaFromIndex = true
	it.arrMeta = it.arrMeta[:0]
	it.arrCount = it.arrCount[:0]
	it.arrCursor = 0
	total := it.idxLen
	if total <= 0 {
		return
	}
	idxp := unsafe.Pointer(unsafe.SliceData(it.idx))
	bp := unsafe.Pointer(unsafe.SliceData(it.b))
	base := int(it.base)
	n := it.n
	get := func(p int) (byte, bool) {
		if p < 0 || p >= total {
			return 0, false
		}
		off := int(*(*uint32)(unsafe.Add(idxp, uintptr(p)*4))) - base
		if uint(off) >= uint(n) {
			return 0, false
		}
		return *(*byte)(unsafe.Add(bp, uintptr(off))), true
	}
	clearTable := func() {
		it.arrMeta = it.arrMeta[:0]
		it.arrCount = it.arrCount[:0]
		it.arrCursor = 0
	}
	var entryStack []uint32
	var countStack []uint32
	var kindStack []bool
	pos := 0
	depth := 0
	for {
		// Parse one value that starts at pos.
		c, ok := get(pos)
		if !ok {
			clearTable()
			return
		}
		switch c {
		case '"':
			pos += 2
		case 't', 'f', 'n', '-', '0', '1', '2', '3', '4', '5', '6', '7', '8', '9':
			pos++
		case '{', '[':
			depth++
			entryStack = append(entryStack, uint32(len(it.arrMeta)))
			it.arrMeta = append(it.arrMeta, uint64(uint32(pos))<<32)
			it.arrCount = append(it.arrCount, 0)
			countStack = append(countStack, 0)
			kindStack = append(kindStack, c == '[')
			pos++
			d, ok := get(pos)
			if !ok {
				clearTable()
				return
			}
			if (c == '{' && d == '}') || (c == '[' && d == ']') {
				idx := entryStack[depth-1]
				it.arrMeta[idx] |= uint64(uint32(pos))
				it.arrCount[idx] = 0
				depth--
				entryStack = entryStack[:depth]
				countStack = countStack[:depth]
				kindStack = kindStack[:depth]
				pos++
				// Fall through to the after-value handling for the parent.
			} else {
				if c == '{' {
					if d != '"' {
						clearTable()
						return
					}
					pos += 2
					cc, ok := get(pos)
					if !ok || cc != ':' {
						clearTable()
						return
					}
					pos++
				}
				continue
			}
		default:
			clearTable()
			return
		}
		// A value ended at pos. Count it in its container and advance.
		for {
			if depth == 0 {
				if pos != total {
					clearTable()
				}
				return
			}
			countStack[depth-1]++
			sc, ok := get(pos)
			if !ok {
				clearTable()
				return
			}
			if sc == '}' || sc == ']' {
				if (sc == '}') == kindStack[depth-1] {
					clearTable()
					return
				}
				idx := entryStack[depth-1]
				it.arrMeta[idx] |= uint64(uint32(pos))
				it.arrCount[idx] = countStack[depth-1]
				depth--
				entryStack = entryStack[:depth]
				countStack = countStack[:depth]
				kindStack = kindStack[:depth]
				pos++
				continue
			}
			if sc != ',' {
				clearTable()
				return
			}
			pos++
			if !kindStack[depth-1] {
				// Object member: a key string, ':', then the value.
				kc, ok := get(pos)
				if !ok || kc != '"' {
					clearTable()
					return
				}
				pos += 2
				cc, ok := get(pos)
				if !ok || cc != ':' {
					clearTable()
					return
				}
				pos++
			}
			break
		}
	}
}

// arrayLenAt returns the recorded element count of the array whose opening
// bracket is at structural index pos, or 0 when no count was recorded there.
func (it *iterator) arrayLenAt(pos int) int {
	n, _ := it.containerCountAt(pos)
	return n
}

// objectLenAt returns the recorded top-level member count of the object whose
// opening brace is at structural index pos, or 0 when no count was recorded
// there.
func (it *iterator) objectLenAt(pos int) int {
	n, _ := it.containerCountAt(pos)
	return n
}

// at returns the byte offset of structural index entry i.
func (it *iterator) at(i int) int {
	if uint(i) >= uint(it.idxLen) {
		return it.n
	}
	idxp := unsafe.Pointer(unsafe.SliceData(it.idx))
	return int(*(*uint32)(unsafe.Add(idxp, uintptr(i)*4)) - it.base)
}

// byteAt returns the byte at the offset of structural index entry i.
func (it *iterator) byteAt(i int) byte {
	bp := unsafe.Pointer(unsafe.SliceData(it.b))
	if uint(i) >= uint(it.idxLen) {
		return *(*byte)(unsafe.Add(bp, uintptr(it.n)))
	}
	idxp := unsafe.Pointer(unsafe.SliceData(it.idx))
	off := *(*uint32)(unsafe.Add(idxp, uintptr(i)*4)) - it.base
	return *(*byte)(unsafe.Add(bp, uintptr(off)))
}

func (it *iterator) reset(b []byte, n int, idx []uint32, maxDepth uint32) {
	// Reused parser buffers keep the same backing arrays across documents. In
	// that case, change only the slice length. This avoids GC write barriers
	// for pointer fields that do not change.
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
	it.depth = 1
	it.err = sj.CodeOK
	it.errOff = 0
	it.abandoned = false
	it.rootChecked = false
	it.maxDepth = maxDepth
	it.scratch = it.scratch[:0]
	it.viewScratch = it.viewScratch[:0]
	it.safeState = 0
	it.streaming = false
	it.lastEndKey = 0
	it.lastEndPos = 0
	it.noBackslash = false
	it.fixUTF8 = false
	it.arrMeta = it.arrMeta[:0]
	it.arrCount = it.arrCount[:0]
	it.arrCursor = 0
	it.noArrMeta = false
	it.buildMetaOnCount = false
	it.metaFromIndex = false
	it.scalarKind = scalarNone
	it.scalarVal = 0
}

// resetView points the iterator at a zero-copy slice of a stream chunk's
// structural indexes. base is the byte offset of the document start within
// the chunk's scan origin.
func (it *iterator) resetView(b []byte, n int, idx []uint32, base uint32, maxDepth uint32) {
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
	it.idxLen = len(idx)
	it.base = base
	it.pos = 0
	it.depth = 1
	it.err = sj.CodeOK
	it.errOff = 0
	it.abandoned = false
	it.rootChecked = false
	it.maxDepth = maxDepth
	it.scratch = it.scratch[:0]
	it.viewScratch = it.viewScratch[:0]
	it.safeState = 0
	it.streaming = true
	it.lastEndKey = 0
	it.lastEndPos = 0
	it.noBackslash = false
	it.fixUTF8 = false
	it.arrMeta = it.arrMeta[:0]
	it.arrCount = it.arrCount[:0]
	it.arrCursor = 0
	it.noArrMeta = false
	it.buildMetaOnCount = false
	it.metaFromIndex = false
	it.scalarKind = scalarNone
	it.scalarVal = 0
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
func (it *iterator) skipValue(pos int) (int, error) {
	if uint(pos) >= uint(it.idxLen) {
		return pos, it.dead(sj.CodeIncomplete, int64(it.n))
	}
	c := it.byteAt(pos)
	switch c {
	case '"':
		if pos+1 >= it.idxLen {
			return pos, errAt(sj.CodeUnclosedString, int64(it.n))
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
	if _, end, ok := it.containerEntryAt(pos); ok {
		next := end + 1
		it.lastEndKey = uint32(pos + 1)
		it.lastEndPos = uint32(next)
		return next, nil
	}
	count := it.idxLen
	idxp := unsafe.Pointer(unsafe.SliceData(it.idx))
	bp := unsafe.Pointer(unsafe.SliceData(it.b))
	base := it.base
	p := pos + 1
	depth := 1
	if it.safeState == 2 {
		for p < count {
			off := *(*uint32)(unsafe.Add(idxp, uintptr(p)*4)) - base
			c := *(*byte)(unsafe.Add(bp, uintptr(off)))
			if c == '"' {
				p += 2
				continue
			}
			switch c {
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
		return p, it.dead(sj.CodeIncomplete, int64(it.n))
	}
	maxDepth := int(it.maxDepth & depthMask)
	for p < count {
		off := *(*uint32)(unsafe.Add(idxp, uintptr(p)*4)) - base
		c := *(*byte)(unsafe.Add(bp, uintptr(off)))
		if c == '"' {
			p += 2
			continue
		}
		switch c {
		case '{', '[':
			depth++
		case '}', ']':
			depth--
		}
		p++
		if depth > maxDepth {
			if p < count {
				return p, it.dead(sj.CodeDepth, int64(it.at(p)))
			}
			break
		}
		if depth == 0 {
			return p, nil
		}
	}
	return p, it.dead(sj.CodeIncomplete, int64(it.n))
}

// outOfPlaceError reports a structurally impossible token.
func (it *iterator) outOfPlaceError() error {
	return it.setError(sj.CodeSyntax, int64(it.at(it.pos)))
}

// outOfPlace reports whether a token that was just consumed cannot appear
// at its structural position.
func (it *iterator) outOfPlace(c byte) bool {
	if it.depth <= 1 {
		return false
	}
	before := it.byteAt(it.prev(it.prev(it.pos))) | 0x20
	afterStart := before == ':' || before == ',' || before == '{'
	cur := c | 0x20
	ends := cur == ':' || cur == ',' || cur == '}'
	return afterStart == ends
}

// skipRestAt walks tokens until a closer takes the depth back to
// parentDepth. The loop reads structural offsets and bytes through local
// pointers, so a container skip stays a tight scan of the index array.
func (it *iterator) skipRestAt(parentDepth int) error {
	idxp := unsafe.Pointer(unsafe.SliceData(it.idx))
	bp := unsafe.Pointer(unsafe.SliceData(it.b))
	base := it.base
	count := it.idxLen
	p := it.pos
	depth := it.depth
	for p < count {
		off := *(*uint32)(unsafe.Add(idxp, uintptr(p)*4)) - base
		c := *(*byte)(unsafe.Add(bp, uintptr(off)))
		if c == '"' {
			// Both quotes of a string are indexed: skip past the pair.
			p += 2
			continue
		}
		p++
		switch c {
		case '{', '[':
			depth++
		case '}', ']':
			depth--
			if depth <= parentDepth {
				it.pos = p
				it.depth = depth
				return nil
			}
		}
	}
	it.pos = p
	it.depth = depth
	return it.setError(sj.CodeIncomplete, int64(it.n))
}

// stringIsKey reports whether the string ending before the token at p is an
// object key.
func (it *iterator) stringIsKey(p int) bool {
	before := byte(':')
	if q := it.prev(it.prev(p)); q >= 0 {
		before = it.byteAt(q)
	}
	if before == '{' {
		return true
	}
	if before == ':' || before == '[' {
		return false
	}
	depth := 0
	for q := p; q < it.idxLen; q = it.step(q) {
		c := it.byteAt(q)
		depth += int(skipDelta[c])
		if depth < 0 {
			return c == '}'
		}
	}
	return true
}

// skipChildAt skips the value nested inside the current container.
func (it *iterator) skipChildAt(parentDepth int) error {
	if it.depth <= parentDepth {
		return nil
	}
	c := it.byteAt(it.pos)
	it.pos = it.step(it.pos)
	if it.outOfPlace(c) {
		return it.outOfPlaceError()
	}
	switch c {
	case '{', '[', ':', ',':
	case '}':
		it.depth--
		if it.depth <= parentDepth {
			return nil
		}
		if it.atEnd() {
			return it.setError(sj.CodeIncomplete, int64(it.n))
		}
	case ']':
		it.depth--
		if it.depth <= parentDepth {
			return nil
		}
		if it.atEnd() {
			return it.setError(sj.CodeIncomplete, int64(it.n))
		}
	case '"':
		if !it.atEnd() && it.byteAt(it.pos) == ':' && it.stringIsKey(it.pos) {
			it.pos = it.step(it.pos)
			break
		}
		if it.depth > 1 {
			if q := it.prev(it.prev(it.pos)); q >= 0 && it.byteAt(q) == '{' {
				return it.outOfPlaceError()
			}
		}
		it.depth--
		if it.depth <= parentDepth {
			return nil
		}
	default:
		it.depth--
		if it.depth <= parentDepth {
			return nil
		}
	}
	return it.skipRestAt(parentDepth)
}

// balanced reports whether the whole document's brackets nest properly.
func (it *iterator) balanced() bool {
	count := 0
	for p := 0; p < it.idxLen; p = it.step(p) {
		switch it.byteAt(p) {
		case '[', '{':
			count++
		case ']', '}':
			count--
		}
	}
	return count == 0
}

// checkRoot ports the root-container guard of start_root_array and
// started_root_object. It runs once per document on demand because Go's
// Array() and Object() defer the check to iteration.
func (it *iterator) checkRoot() error {
	if it.rootChecked || it.streaming {
		return nil
	}
	it.rootChecked = true
	if it.idxLen == 0 || it.arrayUnclosed(0) {
		it.abandon()
		return it.setError(sj.CodeIncomplete, int64(it.n))
	}
	if it.n < len(it.b) {
		if after := it.b[it.n]; after == '}' || after == ']' || after == ',' {
			if !it.balanced() {
				it.abandon()
				return it.setError(sj.CodeIncomplete, int64(it.n))
			}
		}
	}
	return nil
}

// arrayUnclosed reports whether the bracket walk from the array start runs off
// the token list, as in a document cut inside the array.
func (it *iterator) arrayUnclosed(start int) bool {
	// A closing bracket or brace anywhere after the start closes the array. A
	// backward scan finds the common trailing closer on the first token.
	idxp := unsafe.Pointer(unsafe.SliceData(it.idx))
	bp := unsafe.Pointer(unsafe.SliceData(it.b))
	base := it.base
	for p := it.idxLen - 1; p > start; p-- {
		off := *(*uint32)(unsafe.Add(idxp, uintptr(p)*4)) - base
		switch *(*byte)(unsafe.Add(bp, uintptr(off))) {
		case '}', ']':
			return false
		}
	}
	return true
}
