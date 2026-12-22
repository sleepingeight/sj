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
	b        []byte
	n        int
	idx      []uint32
	idxLen   int
	base     uint32
	maxDepth uint32
	pos      int
	// depth is the C++ json_iterator depth: 1 at the document root, one more
	// inside each open container, and 0 once the iterator is abandoned.
	depth int
	// err is the sticky C++ json_iterator error. Once set, later cursor
	// operations report it again until the document is reset.
	err    sjerr.Code
	errOff int64
	// abandoned marks a C++ json_iterator that let go of its parser.
	abandoned bool
	// pendingChild is the value start last handed to the user, and
	// pendingDone records that an accessor consumed it.
	pendingChild int
	pendingDone  bool
	// rootChecked records that the root container guard ran for this document.
	rootChecked bool
	// allowIncomplete marks a document parsed with IterateAllowIncompleteJSON,
	// where a cut input is expected.
	allowIncomplete bool
	scratch         []byte
	viewScratch     []byte
	arenaFree       []byte
	arenaSize       int
	noBackslash     bool
	cache           [2]objectCursorSlot
	objectPos       *objectCursorTable
	safeState       uint8
	lastEndKey      uint32
	lastEndPos      uint32
	decodeCache     *decodePlanStore
	scalarKind      uint8
	scalarVal       uint64
	// streaming marks a view into a larger stream, where the input tail is
	// not the end of the document.
	streaming bool
}

func (it *iterator) isDead() bool { return it.maxDepth&depthDead != 0 || it.abandoned }

func (it *iterator) markDead() { it.maxDepth |= depthDead }

// isAlive reports whether the iterator still holds its parser, as the C++
// json_iterator does between abandon() calls.
func (it *iterator) isAlive() bool { return it != nil && !it.abandoned }

// abandon lets go of the document, as the C++ json_iterator::abandon does.
func (it *iterator) abandon() {
	it.abandoned = true
	it.depth = 0
}

// setError records the first cursor error and returns it. Later errors keep
// the first code and offset, matching the single C++ json_iterator error.
func (it *iterator) setError(code sjerr.Code, offset int64) error {
	if code == sjerr.CodeOK {
		return nil
	}
	if it.err == sjerr.CodeOK {
		it.err = code
		it.errOff = offset
	}
	return errAt(it.err, it.errOff)
}

// atEnd reports whether the token cursor reached the end of the document.
func (it *iterator) atEnd() bool { return it.pos >= it.idxLen }

// step returns the token index after the C++ token at p. A Go structural
// index keeps both quotes of a string, while C++ keeps only the opening one,
// so advancing past a string skips its closing quote too.
func (it *iterator) step(p int) int {
	if p < it.idxLen && it.b[it.at(p)] == '"' {
		return p + 2
	}
	return p + 1
}

// prev returns the token index before the C++ token at p.
func (it *iterator) prev(p int) int {
	q := p - 1
	if q > 0 && it.b[it.at(q)] == '"' && it.b[it.at(q-1)] == '"' {
		return q - 1
	}
	return q
}

// dead records a fatal error and abandons the iterator, as C++ does.
func (it *iterator) dead(code sjerr.Code, offset int64) error {
	it.maxDepth |= depthDead
	return it.setError(code, offset)
}

// copyString returns an owned copy of b using the iterator's bump arena.
// Small string results in one document share a few blocks instead of one heap
// allocation each; bytes larger than the arena limit are copied directly. The
// first string uses a direct copy so single-string documents do not allocate a
// block. The arena is kept across documents so previously returned strings
// remain valid after parser reuse.
func (it *iterator) copyString(b []byte) string {
	n := len(b)
	if n == 0 {
		return ""
	}
	if it == nil {
		return string(b)
	}
	if it.arenaSize == 0 {
		it.arenaSize = 1
		return string(b)
	}
	if n > 4096 {
		return string(b)
	}
	if len(it.arenaFree) < n {
		size := it.arenaSize
		if size <= 1 {
			size = 64
		}
		for size < n {
			size <<= 1
		}
		block := make([]byte, size)
		it.arenaFree = block
		if size < 8192 {
			size <<= 1
		}
		it.arenaSize = size
	}
	if n <= 8 && len(it.arenaFree) >= 8 && cap(b) >= 8 {
		w := *(*uint64)(unsafe.Pointer(unsafe.SliceData(b)))
		mask := ^uint64(0) >> (64 - 8*uint(n))
		dst := unsafe.Pointer(&it.arenaFree[0])
		*(*uint64)(dst) = w & mask
		buf := it.arenaFree[:n]
		it.arenaFree = it.arenaFree[n:]
		return unsafe.String(&buf[0], n)
	}
	buf := it.arenaFree[:n]
	it.arenaFree = it.arenaFree[n:]
	copy(buf, b)
	return unsafe.String(&buf[0], n)
}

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
	it.depth = 1
	it.err = sjerr.CodeOK
	it.errOff = 0
	it.abandoned = false
	it.pendingChild = -1
	it.pendingDone = false
	it.rootChecked = false
	it.maxDepth = maxDepth
	it.scratch = it.scratch[:0]
	it.viewScratch = it.viewScratch[:0]
	it.cache[0].key = 0
	it.cache[1].key = 0
	if it.objectPos != nil {
		it.objectPos.reset()
	}
	it.safeState = 0
	it.streaming = false
	it.lastEndKey = 0
	it.lastEndPos = 0
	it.noBackslash = false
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
	it.err = sjerr.CodeOK
	it.errOff = 0
	it.abandoned = false
	it.pendingChild = -1
	it.pendingDone = false
	it.rootChecked = false
	it.maxDepth = maxDepth
	it.scratch = it.scratch[:0]
	it.viewScratch = it.viewScratch[:0]
	it.cache[0].key = 0
	it.cache[1].key = 0
	if it.objectPos != nil {
		it.objectPos.reset()
	}
	it.safeState = 0
	it.streaming = true
	it.lastEndKey = 0
	it.lastEndPos = 0
	it.noBackslash = false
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
func (v Value) skipValue(pos int) (int, error) {
	it := v.it
	if uint(pos) >= uint(it.idxLen) {
		return pos, it.dead(sjerr.CodeIncompleteArrayOrObject, int64(it.n))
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
		return p, it.dead(sjerr.CodeIncompleteArrayOrObject, int64(it.n))
	}
	maxDepth := int(it.maxDepth & depthMask)
	depth := 1
	for p < count {
		depth += int(skipDelta[it.byteAt(p)])
		p++
		if depth > maxDepth {
			if p < count {
				return p, it.dead(sjerr.CodeDepth, int64(it.at(p)))
			}
			break
		}
		if depth == 0 {
			return p, nil
		}
	}
	return p, it.dead(sjerr.CodeIncompleteArrayOrObject, int64(it.n))
}

func (it *iterator) noteContainerEnd(start, end int) {
	it.lastEndKey = uint32(start + 1)
	it.lastEndPos = uint32(end)
}

// valueStartClass mirrors the C++ value_start_class table: 0 for a scalar,
// 1 for a container, 2 for a token that cannot start a value.
var valueStartClass = func() (t [256]uint8) {
	t[','] = 2
	t[':'] = 2
	t[']'] = 2
	t['}'] = 2
	t['{'] = 1
	t['['] = 1
	return
}()

// outOfPlaceError reports a structurally impossible token.
func (it *iterator) outOfPlaceError() error {
	return it.setError(sjerr.CodeTape, int64(it.at(it.pos)))
}

// outOfPlace ports json_iterator::out_of_place for a token just consumed.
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

// skipRestAt ports json_iterator::skip_rest: walk tokens until a closer takes
// the depth back to parentDepth.
func (it *iterator) skipRestAt(parentDepth int) error {
	for it.pos < it.idxLen {
		c := it.byteAt(it.pos)
		it.pos = it.step(it.pos)
		switch c {
		case '{', '[':
			it.depth++
		case '}', ']':
			it.depth--
			if it.depth <= parentDepth {
				return nil
			}
		}
	}
	return it.setError(sjerr.CodeIncompleteArrayOrObject, int64(it.n))
}

// skipValueAt ports json_iterator::skip_value.
func (it *iterator) skipValueAt(parentDepth int) error {
	c := it.byteAt(it.pos)
	it.pos = it.step(it.pos)
	switch valueStartClass[c] {
	case 0:
		it.depth--
		return nil
	case 2:
		return it.outOfPlaceError()
	}
	return it.skipRestAt(parentDepth)
}

// stringIsKey ports json_iterator::string_is_key. p is the token after the
// string; the string before it is a key when its container is an object.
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

// skipChildAt ports json_iterator::skip_child.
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
			return it.setError(sjerr.CodeIncompleteArrayOrObject, int64(it.n))
		}
	case ']':
		it.depth--
		if it.depth <= parentDepth {
			return nil
		}
		if it.atEnd() {
			return it.setError(sjerr.CodeIncompleteArrayOrObject, int64(it.n))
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

// skipPartialAt ports json_iterator::skip_partial, which resumes a value the
// user already started.
func (it *iterator) skipPartialAt(parentDepth int) error {
	if it.depth <= parentDepth {
		return nil
	}
	if it.depth != parentDepth+1 {
		return it.skipChildAt(parentDepth)
	}
	c := it.byteAt(it.pos)
	it.pos = it.step(it.pos)
	switch c {
	case ',', ':':
		return it.skipRestAt(parentDepth)
	case ']', '}':
		it.depth--
		return nil
	case '"':
		if !it.atEnd() && it.byteAt(it.pos) == ':' {
			it.pos = it.step(it.pos)
			return it.skipRestAt(parentDepth)
		}
	}
	return it.outOfPlaceError()
}

// advanceAt moves the cursor past the value starting at start when it is
// still there, and climbs back to the value's parent depth.
func (it *iterator) advanceAt(start int) {
	if it.pos != start {
		return
	}
	if start == it.pendingChild {
		it.pendingDone = true
	}
	it.pos = it.step(start)
	if it.depth > 0 {
		it.depth--
	}
}

// skipChildFrom ports value_iterator::skip_child(token_position): finish a
// child the user may or may not have consumed.
func (it *iterator) skipChildFrom(parentDepth, childStart int) error {
	if it.depth <= parentDepth {
		return nil
	}
	if it.pos == childStart {
		return it.skipValueAt(parentDepth)
	}
	return it.skipPartialAt(parentDepth)
}

// hasNextElement ports value_iterator::has_next_element for an array whose
// iterator depth is arrayDepth.
func (it *iterator) hasNextElement(arrayDepth int) (bool, error) {
	if it.pos >= it.idxLen {
		if it.allowIncomplete {
			return false, it.setError(sjerr.CodeIncompleteArrayOrObject, int64(it.n))
		}
		return false, it.setError(sjerr.CodeTape, int64(it.n))
	}
	c := it.byteAt(it.pos)
	it.pos = it.step(it.pos)
	switch c {
	case ']':
		if arrayDepth > 1 && it.atEnd() {
			return false, it.setError(sjerr.CodeIncompleteArrayOrObject, int64(it.n))
		}
		it.depth = arrayDepth - 1
		return false, nil
	case ',':
		it.depth = arrayDepth + 1
		return true, nil
	}
	return false, it.setError(sjerr.CodeTape, int64(it.at(it.pos)))
}

// hasNextField ports value_iterator::has_next_field for an object whose
// iterator depth is objectDepth.
func (it *iterator) hasNextField(objectDepth int) (bool, error) {
	if it.pos >= it.idxLen {
		if it.allowIncomplete {
			return false, it.setError(sjerr.CodeIncompleteArrayOrObject, int64(it.n))
		}
		if q := it.prev(it.pos); q >= 0 {
			if c := it.byteAt(q); c == '}' || c == ']' {
				return false, it.setError(sjerr.CodeTape, int64(it.n))
			}
		}
		return false, it.setError(sjerr.CodeIncompleteArrayOrObject, int64(it.n))
	}
	c := it.byteAt(it.pos)
	it.pos = it.step(it.pos)
	switch c {
	case '}':
		if objectDepth > 1 && it.atEnd() {
			return false, it.setError(sjerr.CodeIncompleteArrayOrObject, int64(it.n))
		}
		it.depth = objectDepth - 1
		return false, nil
	case ',':
		return true, nil
	}
	return false, it.setError(sjerr.CodeTape, int64(it.at(it.pos)))
}

// balanced ports json_iterator::balanced: the whole document's brackets nest.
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

// checkRootArray ports the root-array guard of start_root_array. It runs once
// per document lazily because Go's Array() defers the check to iteration.
func (it *iterator) checkRootArray() error {
	if it.rootChecked || it.streaming || it.allowIncomplete {
		return nil
	}
	it.rootChecked = true
	if it.idxLen == 0 || it.arrayUnclosed(0) {
		it.abandon()
		return it.setError(sjerr.CodeIncompleteArrayOrObject, int64(it.n))
	}
	if it.n < len(it.b) {
		if after := it.b[it.n]; after == '}' || after == ']' || after == ',' {
			if !it.balanced() {
				it.abandon()
				return it.setError(sjerr.CodeIncompleteArrayOrObject, int64(it.n))
			}
		}
	}
	return nil
}

// checkRootObject ports the root-object guard of started_root_object.
func (it *iterator) checkRootObject() error {
	if it.rootChecked || it.streaming || it.allowIncomplete {
		return nil
	}
	it.rootChecked = true
	if it.idxLen == 0 || it.arrayUnclosed(0) {
		it.abandon()
		return it.setError(sjerr.CodeIncompleteArrayOrObject, int64(it.n))
	}
	if it.n < len(it.b) {
		if after := it.b[it.n]; after == '}' || after == ']' || after == ',' {
			if !it.balanced() {
				it.abandon()
				return it.setError(sjerr.CodeIncompleteArrayOrObject, int64(it.n))
			}
		}
	}
	return nil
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
	idxp := unsafe.Pointer(unsafe.SliceData(it.idx))
	bp := unsafe.Pointer(unsafe.SliceData(it.b))
	base := it.base
	for p := 0; p < it.idxLen; p++ {
		off := *(*uint32)(unsafe.Add(idxp, uintptr(p)*4)) - base
		k := braceKind[*(*byte)(unsafe.Add(bp, uintptr(off)))]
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
