package ondemand

import (
	"github.com/sleepingeight/sj/internal/sjerr"
)

const (
	objectCursorPending = 1 << 31
	cursorKeyMask       = (1 << 30) - 1
	cursorPosMask       = (1 << 30) - 1
)

type objectCursor struct {
	pos          int
	pendingValue bool
}

type objectCursorSlot struct {
	key uint32
	pos uint32
}

type objectCursorEntry struct {
	key uint32
	pos uint32
}

// objectCursorTable stores spilled object cursors in sorted order. Monotonic
// inserts append in O(1); out-of-order or out-of-range entries use a small
// overflow map. Reuse truncates the slice in O(1). A direct-mapped lookup
// cache accelerates repeated lookups once the table grows.
type objectCursorTable struct {
	entries  []objectCursorEntry
	overflow map[int]objectCursor
	lookup   []objectCursorEntry
	maxStart int
}

const objectCursorLookupSize = 32

func cursorLookupIndex(start int) int {
	h := uint32(start) * 0x9E3779B1
	h ^= h >> 16
	return int(h) & (objectCursorLookupSize - 1)
}

func (t *objectCursorTable) cachePut(start int, key uint32, pos uint32) {
	if t.lookup != nil {
		t.lookup[cursorLookupIndex(start)] = objectCursorEntry{key: key, pos: pos}
	}
}

func (t *objectCursorTable) reset() {
	t.entries = t.entries[:0]
	t.maxStart = -1
	if t.lookup != nil {
		clear(t.lookup)
	}
	if t.overflow != nil {
		clear(t.overflow)
	}
}

func (t *objectCursorTable) get(start int) (objectCursor, bool) {
	if t.overflow != nil {
		if cursor, ok := t.overflow[start]; ok {
			return cursor, true
		}
	}
	if start > t.maxStart {
		return objectCursor{}, false
	}
	key := uint32(start + 1)
	if lookup := t.lookup; lookup != nil {
		e := lookup[cursorLookupIndex(start)]
		if e.key&^uint32(objectCursorPending) == key {
			return objectCursor{
				pos:          int(e.pos),
				pendingValue: e.key&objectCursorPending != 0,
			}, true
		}
	}
	entries := t.entries
	lo, hi := 0, len(entries)
	for lo < hi {
		mid := int(uint(lo+hi) >> 1)
		if entries[mid].key&^uint32(objectCursorPending) < key {
			lo = mid + 1
		} else {
			hi = mid
		}
	}
	if lo < len(entries) {
		e := entries[lo]
		if e.key&^uint32(objectCursorPending) == key {
			t.cachePut(start, e.key, e.pos)
			return objectCursor{
				pos:          int(e.pos),
				pendingValue: e.key&objectCursorPending != 0,
			}, true
		}
	}
	return objectCursor{}, false
}

func (t *objectCursorTable) removeEntry(base uint32) {
	entries := t.entries
	lo, hi := 0, len(entries)
	for lo < hi {
		mid := int(uint(lo+hi) >> 1)
		if entries[mid].key&^uint32(objectCursorPending) < base {
			lo = mid + 1
		} else {
			hi = mid
		}
	}
	if lo < len(entries) && entries[lo].key&^uint32(objectCursorPending) == base {
		copy(entries[lo:], entries[lo+1:])
		t.entries = entries[:len(entries)-1]
		if len(t.entries) == 0 {
			t.maxStart = -1
		} else {
			t.maxStart = int(t.entries[len(t.entries)-1].key&^uint32(objectCursorPending)) - 1
		}
	}
}

func (t *objectCursorTable) set(start int, cursor objectCursor) {
	if start < 0 || start >= cursorKeyMask ||
		cursor.pos < 0 || cursor.pos > cursorPosMask {
		if start >= 0 && start < cursorKeyMask {
			base := uint32(start + 1)
			t.removeEntry(base)
			if t.lookup != nil {
				e := t.lookup[cursorLookupIndex(start)]
				if e.key&^uint32(objectCursorPending) == base {
					t.lookup[cursorLookupIndex(start)] = objectCursorEntry{}
				}
			}
		}
		if t.overflow == nil {
			t.overflow = make(map[int]objectCursor)
		}
		t.overflow[start] = cursor
		return
	}
	if t.overflow != nil {
		delete(t.overflow, start)
	}
	key := uint32(start + 1)
	if cursor.pendingValue {
		key |= objectCursorPending
	}
	entries := t.entries
	if len(entries) == 0 || start > t.maxStart {
		t.entries = append(t.entries, objectCursorEntry{key: key, pos: uint32(cursor.pos)})
		t.maxStart = start
		if t.lookup == nil && len(t.entries) >= 16 {
			t.lookup = make([]objectCursorEntry, objectCursorLookupSize)
		}
		t.cachePut(start, key, uint32(cursor.pos))
		return
	}
	base := key &^ uint32(objectCursorPending)
	lo, hi := 0, len(entries)
	for lo < hi {
		mid := int(uint(lo+hi) >> 1)
		if entries[mid].key&^uint32(objectCursorPending) < base {
			lo = mid + 1
		} else {
			hi = mid
		}
	}
	if lo < len(entries) && entries[lo].key&^uint32(objectCursorPending) == base {
		entries[lo] = objectCursorEntry{key: key, pos: uint32(cursor.pos)}
		t.cachePut(start, key, uint32(cursor.pos))
		return
	}
	if t.overflow == nil {
		t.overflow = make(map[int]objectCursor)
	}
	t.overflow[start] = cursor
}

func (it *iterator) invalidateInlineCursor(start int) {
	if start < 0 || start >= cursorKeyMask {
		return
	}
	base := uint32(start + 1)
	for i := range it.cache {
		if it.cache[i].key&^uint32(objectCursorPending) == base {
			it.cache[i] = objectCursorSlot{}
		}
	}
}

func (it *iterator) lookupObjectCursor(start int) (objectCursor, bool) {
	if start >= 0 && start < cursorKeyMask {
		base := uint32(start + 1)
		for i := range it.cache {
			entry := &it.cache[i]
			if entry.key&^uint32(objectCursorPending) == base {
				return objectCursor{
					pos:          int(entry.pos),
					pendingValue: entry.key&objectCursorPending != 0,
				}, true
			}
		}
	}
	if it.objectPos != nil {
		return it.objectPos.get(start)
	}
	return objectCursor{}, false
}

func (it *iterator) storeMapCursor(start int, cursor objectCursor) {
	if it.objectPos == nil {
		it.objectPos = &objectCursorTable{maxStart: -1}
	}
	it.objectPos.set(start, cursor)
}

func (it *iterator) setObjectPosition(start int, cursor objectCursor) {
	if start < 0 || start >= cursorKeyMask || cursor.pos < 0 || cursor.pos > cursorPosMask {
		it.invalidateInlineCursor(start)
		it.storeMapCursor(start, cursor)
		return
	}
	base := uint32(start + 1)
	key := base
	if cursor.pendingValue {
		key |= objectCursorPending
	}
	for i := range it.cache {
		if it.cache[i].key&^uint32(objectCursorPending) == base {
			it.cache[i] = objectCursorSlot{key: key, pos: uint32(cursor.pos)}
			return
		}
	}
	if it.objectPos != nil {
		if _, ok := it.objectPos.get(start); ok {
			it.objectPos.set(start, cursor)
			return
		}
	}
	for i := range it.cache {
		if it.cache[i].key == 0 {
			it.cache[i] = objectCursorSlot{key: key, pos: uint32(cursor.pos)}
			return
		}
	}
	spill := it.cache[0]
	spillBase := spill.key &^ uint32(objectCursorPending)
	it.storeMapCursor(int(spillBase)-1, objectCursor{
		pos:          int(spill.pos),
		pendingValue: spill.key&objectCursorPending != 0,
	})
	it.cache[0] = objectCursorSlot{key: key, pos: uint32(cursor.pos)}
}

// noteObjectEndIfValueEndsAtBrace records the container end when a matched
// scalar or complete string value is the last member of the object.
func (it *iterator) noteObjectEndIfValueEndsAtBrace(start, valPos int) {
	c := it.byteAt(valPos)
	var next int
	switch c {
	case '{', '[':
		return
	case '"':
		next = valPos + 2
	default:
		next = valPos + 1
	}
	if next < it.idxLen && it.byteAt(next) == '}' {
		it.noteContainerEnd(start, next+1)
	}
}

// pendingEnd returns the token position just past the value starting at child.
func (it *iterator) pendingEnd(child int) (int, error) {
	if it.lastEndKey != 0 && it.lastEndKey == uint32(child+1) {
		return int(it.lastEndPos), nil
	}
	switch it.byteAt(child) {
	case '{', '[':
		return it.skipContainer(child)
	case '"':
		return child + 2, nil
	}
	return child + 1, nil
}

// resumeChild continues a pending child: when the shared cursor is inside it
// it resumes with skip_partial so structural errors surface, and otherwise it
// skips the value from its start.
func (it *iterator) resumeChild(parentDepth, child int) error {
	if child == it.pendingChild && it.pendingDone {
		it.pendingChild = -1
		it.depth = parentDepth
		return nil
	}
	end, err := it.pendingEnd(child)
	if err != nil {
		return err
	}
	if it.pos <= child || it.pos >= end {
		it.pos = child
		it.depth = parentDepth + 1
		return it.skipValueAt(parentDepth)
	}
	return it.skipPartialAt(parentDepth)
}

// Reset moves the cursor to the first member.
func (o *Object) Reset() error {
	it := o.v.it
	if it == nil || o.v.start >= it.idxLen || it.byteAt(o.v.start) != '{' {
		return staticError(sjerr.CodeIncorrectType)
	}
	if o.locked {
		return staticError(sjerr.CodeOutOfOrderIteration)
	}
	if it.err != sjerr.CodeOK {
		return errAt(it.err, it.errOff)
	}
	o.done = false
	it.setObjectPosition(o.v.start, objectCursor{pos: o.v.start + 1})
	it.pos = o.v.start + 1
	it.depth = o.v.valueDepth()
	return nil
}

// Object returns the value as an Object cursor.
func (v Value) Object() (Object, error) {
	it := v.it
	if it == nil || uint(v.start) >= uint(it.idxLen) {
		return Object{}, staticError(sjerr.CodeIncorrectType)
	}
	if it.byteAt(v.start) != '{' {
		return Object{}, staticError(sjerr.CodeIncorrectType)
	}
	if v.start+1 >= it.idxLen {
		return Object{}, errAt(sjerr.CodeIncompleteArrayOrObject, int64(it.n))
	}
	// C++ start_container consumes the opening brace only at the start.
	if it.pos == v.start {
		it.pos = it.step(v.start)
		it.depth = v.valueDepth()
		// C++ started_object rejects a first token that is not a key or '}'.
		// The root handle reports it from Next, as the Go stream API adapts
		// the C++ result wrapper.
		if v.start != 0 {
			if c := it.byteAt(it.pos); c != '"' && c != '}' {
				it.abandon()
				return Object{}, it.setError(sjerr.CodeTape, int64(it.at(it.pos)))
			}
		}
	}
	return Object{v: v}, nil
}

// scanObjectFields scans members from p for key, stopping before stop when it
// is nonnegative. It returns the matched value position, the position where
// the scan stopped, and whether the key matched.
func (o Object) scanObjectFields(p int, key string, stop int) (int, int, bool, error) {
	it := o.v.it
	d := o.v.valueDepth()
	for {
		if p >= it.idxLen {
			return -1, p, false, it.setError(sjerr.CodeIncompleteArrayOrObject, int64(it.n))
		}
		off := it.at(p)
		c := it.b[off]
		if c != '"' {
			if c == '}' {
				return -1, p, false, nil
			}
			return -1, p, false, it.setError(sjerr.CodeTape, int64(off))
		}
		if p+2 >= it.idxLen {
			return -1, p, false, it.setError(sjerr.CodeIncompleteArrayOrObject, int64(it.n))
		}
		keyEnd := it.at(p + 1)
		if keyEnd < off+1 || keyEnd > it.n {
			return -1, p, false, it.setError(sjerr.CodeTape, int64(off))
		}
		if colon := it.at(p + 2); it.b[colon] != ':' {
			return -1, p, false, it.setError(sjerr.CodeTape, int64(off))
		}
		valPos := p + 3
		if valPos >= it.idxLen {
			return -1, p, false, it.setError(sjerr.CodeIncompleteArrayOrObject, int64(it.n))
		}
		it.pos = valPos
		it.depth = d + 1
		if keyEnd-off-1 == len(key) && equalBytes(it.b[off+1:keyEnd], key) {
			it.pendingChild = valPos
			it.pendingDone = false
			return valPos, valPos, true, nil
		}
		if err := it.skipValueAt(d); err != nil {
			it.depth = 0
			return -1, p, false, err
		}
		if stop >= 0 && it.pos == stop {
			return -1, it.pos, false, nil
		}
		has, err := it.hasNextField(d)
		if err != nil {
			return -1, p, false, err
		}
		if !has {
			return -1, it.pos, false, nil
		}
		p = it.pos
	}
}

func equalBytes(b []byte, key string) bool {
	if len(b) != len(key) {
		return false
	}
	for i := range b {
		if b[i] != key[i] {
			return false
		}
	}
	return true
}

// FindField searches forward from the current object cursor. Keys are compared
// in their raw JSON form without unescaping.
func (o Object) FindField(key string) (Value, error) {
	it := o.v.it
	if it == nil || o.v.start >= it.idxLen || it.byteAt(o.v.start) != '{' {
		return Value{}, staticError(sjerr.CodeIncorrectType)
	}
	if o.locked {
		return Value{}, staticError(sjerr.CodeOutOfOrderIteration)
	}
	if it.err != sjerr.CodeOK {
		return Value{}, errAt(it.err, it.errOff)
	}
	d := o.v.valueDepth()
	p := o.v.start + 1
	if cursor, ok := it.lookupObjectCursor(o.v.start); ok {
		p = cursor.pos
		if cursor.pendingValue {
			if err := it.resumeChild(d, cursor.pos); err != nil {
				it.abandon()
				return Value{}, err
			}
			has, err := it.hasNextField(d)
			if err != nil {
				it.abandon()
				return Value{}, err
			}
			if !has {
				it.setObjectPosition(o.v.start, objectCursor{pos: it.pos})
				return Value{}, staticError(sjerr.CodeNoSuchField)
			}
			p = it.pos
		}
	}
	if p >= it.idxLen {
		if it.allowIncomplete {
			return Value{}, it.setError(sjerr.CodeIncompleteArrayOrObject, int64(it.n))
		}
		return Value{}, staticError(sjerr.CodeNoSuchField)
	}
	if c := it.byteAt(p); c == '}' || c == ']' || c == ',' {
		return Value{}, staticError(sjerr.CodeNoSuchField)
	}
	valPos, next, found, err := o.scanObjectFields(p, key, -1)
	if err != nil {
		it.abandon()
		return Value{}, err
	}
	if found {
		it.setObjectPosition(o.v.start, objectCursor{pos: valPos, pendingValue: true})
		it.noteObjectEndIfValueEndsAtBrace(o.v.start, valPos)
		return Value{it: it, start: valPos, depth: d + 1}, nil
	}
	it.setObjectPosition(o.v.start, objectCursor{pos: next})
	return Value{}, staticError(sjerr.CodeNoSuchField)
}

// Find is an order-insensitive lookup.
func (o Object) Find(key string) (Value, error) { return o.FindFieldUnordered(key) }

// FindFieldUnordered searches from the current cursor and then from the start
// of the object if needed.
func (o Object) FindFieldUnordered(key string) (Value, error) {
	it := o.v.it
	if it == nil || o.v.start >= it.idxLen || it.byteAt(o.v.start) != '{' {
		return Value{}, staticError(sjerr.CodeIncorrectType)
	}
	if o.locked {
		return Value{}, staticError(sjerr.CodeOutOfOrderIteration)
	}
	if it.err != sjerr.CodeOK {
		return Value{}, errAt(it.err, it.errOff)
	}
	d := o.v.valueDepth()
	p := it.pos
	atFirst := p == o.v.start+1
	if cursor, ok := it.lookupObjectCursor(o.v.start); ok {
		p = cursor.pos
		atFirst = p == o.v.start+1 && !cursor.pendingValue
		if cursor.pendingValue {
			if err := it.resumeChild(d, cursor.pos); err != nil {
				it.abandon()
				return Value{}, err
			}
			has, err := it.hasNextField(d)
			if err != nil {
				it.abandon()
				return Value{}, err
			}
			p = it.pos
			atFirst = false
			if !has {
				p = o.v.start + 1
				atFirst = true
			}
		}
	}
	closed := p >= it.idxLen || it.byteAt(p) == '}' ||
		it.byteAt(p) == ']' || it.byteAt(p) == ','
	if !atFirst && closed {
		// Past the end: C++ resets the object before searching again.
		p = o.v.start + 1
		atFirst = true
	}
	it.pos = p
	it.depth = d
	searchStart := p
	valPos, next, found, err := o.scanObjectFields(p, key, -1)
	if err != nil {
		it.abandon()
		return Value{}, err
	}
	if found {
		it.setObjectPosition(o.v.start, objectCursor{pos: valPos, pendingValue: true})
		it.noteObjectEndIfValueEndsAtBrace(o.v.start, valPos)
		return Value{it: it, start: valPos, depth: d + 1}, nil
	}
	// Wrap around: scan from the start of the object to where this pass began.
	if !atFirst && searchStart > o.v.start+1 {
		it.pos = o.v.start + 1
		it.depth = d
		valPos, next, found, err = o.scanObjectFields(o.v.start+1, key, searchStart)
		if err != nil {
			it.abandon()
			return Value{}, err
		}
	}
	if found {
		it.setObjectPosition(o.v.start, objectCursor{pos: valPos, pendingValue: true})
		it.noteObjectEndIfValueEndsAtBrace(o.v.start, valPos)
		return Value{it: it, start: valPos, depth: d + 1}, nil
	}
	it.setObjectPosition(o.v.start, objectCursor{pos: next})
	return Value{}, staticError(sjerr.CodeNoSuchField)
}

// Next returns the next member and advances the object cursor.
func (o *Object) Next() (Field, bool, error) {
	it := o.v.it
	if it == nil || o.v.start >= it.idxLen || it.byteAt(o.v.start) != '{' {
		return Field{}, false, staticError(sjerr.CodeIncorrectType)
	}
	d := o.v.valueDepth()
	if o.failed {
		o.failed = false
		return Field{}, false, nil
	}
	if o.done {
		return Field{}, false, staticError(sjerr.CodeOutOfOrderIteration)
	}
	if o.v.start == 0 {
		if err := it.checkRootObject(); err != nil {
			o.done = true
			return Field{}, false, err
		}
	}
	if it.err != sjerr.CodeOK {
		it.abandon()
		o.done = true
		return Field{}, false, errAt(it.err, it.errOff)
	}
	p := it.pos
	afterComma := false
	fast := false
	if o.locked && o.pendingValue && it.pendingChild == o.pos &&
		it.pendingDone && it.err == sjerr.CodeOK && it.pos < it.idxLen {
		switch it.byteAt(it.pos) {
		case ',':
			p = it.step(it.pos)
			afterComma = true
			fast = true
		case '}':
			p = it.pos
			fast = true
		}
	}
	if fast {
		o.pendingValue = false
		o.locked = false
	} else if cursor, ok := it.lookupObjectCursor(o.v.start); ok {
		p = cursor.pos
		if cursor.pendingValue {
			o.locked = false
			if err := it.resumeChild(d, cursor.pos); err != nil {
				o.done = true
				it.abandon()
				return Field{}, false, err
			}
			has, err := it.hasNextField(d)
			if err != nil {
				o.done = true
				it.abandon()
				return Field{}, false, err
			}
			if !has {
				o.done = true
				it.setObjectPosition(o.v.start, objectCursor{pos: it.pos})
				return Field{}, false, nil
			}
			p = it.pos
			afterComma = true
		}
	}
	if p >= it.idxLen {
		o.done = true
		o.locked = false
		return Field{}, false, it.setError(sjerr.CodeIncompleteArrayOrObject, int64(it.n))
	}
	off := it.at(p)
	c := it.b[off]
	if c == '}' {
		if afterComma {
			// A comma must be followed by a key.
			o.done = true
			o.locked = false
			it.abandon()
			return Field{}, false, it.setError(sjerr.CodeTape, int64(off))
		}
		o.done = true
		o.locked = false
		it.pos = it.step(p)
		it.setObjectPosition(o.v.start, objectCursor{pos: it.pos})
		it.noteContainerEnd(o.v.start, p+1)
		return Field{}, false, nil
	}
	if c != '"' {
		o.done = true
		return Field{}, false, it.setError(sjerr.CodeTape, int64(off))
	}
	if p+2 >= it.idxLen {
		o.done = true
		return Field{}, false, it.setError(sjerr.CodeIncompleteArrayOrObject, int64(it.n))
	}
	keyEnd := it.at(p+1) + 1
	if keyEnd > it.n || off >= keyEnd {
		o.done = true
		return Field{}, false, it.setError(sjerr.CodeTape, int64(off))
	}
	colonOff := it.at(p + 2)
	if it.b[colonOff] != ':' {
		// C++ yields the errored field once: the key is set and the field's
		// accessors report the error. Go keeps that shape so UnescapedKey
		// returns the error that ended iteration.
		o.done = true
		o.locked = false
		o.failed = true
		it.abandon()
		_ = it.setError(sjerr.CodeTape, int64(off))
		return Field{
			Key: RawString(it.b[off : it.at(p+1)+1]),
			Val: Value{it: it, start: p + 2, depth: d + 1},
		}, true, nil
	}
	valPos := p + 3
	if valPos >= it.idxLen {
		o.done = true
		return Field{}, false, it.setError(sjerr.CodeIncompleteArrayOrObject, int64(it.n))
	}
	it.pos = valPos
	it.depth = d + 1
	it.pendingChild = valPos
	it.pendingDone = false
	o.locked = true
	o.pos = valPos
	o.pendingValue = true
	it.setObjectPosition(o.v.start, objectCursor{pos: valPos, pendingValue: true})
	raw := RawString(it.b[off:keyEnd])
	return Field{Key: raw, Val: Value{it: it, start: valPos, depth: d + 1}}, true, nil
}

// Range iterates members in order. Returning false from fn stops iteration.
func (o Object) Range(fn func(Field) bool) error {
	oo := o
	if err := oo.Reset(); err != nil {
		return err
	}
	for {
		f, ok, err := oo.Next()
		if err != nil {
			return err
		}
		if !ok {
			return nil
		}
		if !fn(f) {
			return nil
		}
	}
}

// FindField returns the named object field, searching forward from the
// current object cursor.
func (v Value) FindField(key string) (Value, error) {
	o, err := v.Object()
	if err != nil {
		return Value{}, err
	}
	return o.FindField(key)
}

// FindFieldUnordered searches from the current object position and then from
// the beginning of the object if needed.
func (v Value) FindFieldUnordered(key string) (Value, error) {
	o, err := v.Object()
	if err != nil {
		return Value{}, err
	}
	return o.FindFieldUnordered(key)
}

// CountFields counts object members.
func (o Object) CountFields() (int, error) {
	it := o.v.it
	if it == nil || o.v.start >= it.idxLen || it.byteAt(o.v.start) != '{' {
		return 0, staticError(sjerr.CodeIncorrectType)
	}
	if o.locked {
		return 0, staticError(sjerr.CodeOutOfOrderIteration)
	}
	if o.v.start == 0 {
		if err := it.checkRootObject(); err != nil {
			return 0, err
		}
	}
	if o.v.start+1 >= it.idxLen {
		return 0, it.dead(sjerr.CodeIncompleteArrayOrObject, int64(it.n))
	}
	count := it.idxLen
	p := o.v.start + 1
	n := 0
	for {
		if p >= count {
			return 0, it.dead(sjerr.CodeIncompleteArrayOrObject, int64(it.n))
		}
		c := it.byteAt(p)
		if c == '}' {
			it.noteContainerEnd(o.v.start, p+1)
			return n, nil
		}
		if c != '"' {
			return 0, it.dead(sjerr.CodeTape, int64(it.at(p)))
		}
		if p+1 >= count || p+2 >= count {
			return 0, it.dead(sjerr.CodeIncompleteArrayOrObject, int64(it.n))
		}
		if it.byteAt(p+2) != ':' {
			return 0, it.dead(sjerr.CodeTape, int64(it.at(p)))
		}
		p += 3
		if p >= count {
			return 0, it.dead(sjerr.CodeIncompleteArrayOrObject, int64(it.n))
		}
		cv := it.byteAt(p)
		switch cv {
		case '"':
			if p+1 >= count {
				return 0, errAt(sjerr.CodeUnclosedString, int64(it.n))
			}
			p += 2
		case '{', '[':
			end, err := (Value{it: it, start: p, depth: o.v.valueDepth() + 1}).skipValue(p)
			if err != nil {
				return 0, err
			}
			p = end
		case '}', ']', ',', ':':
			return 0, it.dead(sjerr.CodeTape, int64(it.at(p)))
		default:
			p++
		}
		n++
		if p >= count {
			return 0, it.dead(sjerr.CodeIncompleteArrayOrObject, int64(it.n))
		}
		switch it.byteAt(p) {
		case ',':
			p++
		case '}':
			it.noteContainerEnd(o.v.start, p+1)
			return n, nil
		default:
			return 0, it.dead(sjerr.CodeTape, int64(it.at(p)))
		}
	}
}
