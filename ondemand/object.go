package ondemand

import (
	"github.com/sleepingeight/sj/internal/sjerr"
)

const (
	objectCursorPending = 1 << 31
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

func (it *iterator) lookupObjectCursor(start int) (objectCursor, bool) {
	if start >= 0 && start < cursorPosMask {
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
		cursor, ok := it.objectPos[start]
		return cursor, ok
	}
	return objectCursor{}, false
}

func (it *iterator) storeMapCursor(start int, cursor objectCursor) {
	if it.objectPos == nil {
		it.objectPos = make(map[int]objectCursor)
	}
	it.objectPos[start] = cursor
}

func (it *iterator) setObjectPosition(start int, cursor objectCursor) {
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
		if _, ok := it.objectPos[start]; ok {
			it.objectPos[start] = cursor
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

func (it *iterator) cursorAfterValue(pos int) objectCursor {
	count := it.idxLen
	c := it.byteAt(pos)
	if c != '"' && c != '{' && c != '[' {
		return objectCursor{pos: pos + 1}
	}
	if c == '"' && pos+1 < count {
		return objectCursor{pos: pos + 2}
	}
	return objectCursor{pos: pos, pendingValue: true}
}

func (it *iterator) settleObjectCursor(start int, cursor objectCursor) (int, bool, error) {
	if !cursor.pendingValue {
		return cursor.pos, false, nil
	}
	v := Value{it: it, start: start}
	end, err := v.skipValue(cursor.pos)
	if err != nil {
		return 0, false, err
	}
	it.setObjectPosition(start, objectCursor{pos: end})
	return end, true, nil
}

// Reset moves the cursor to the first member.
func (o Object) Reset() error {
	if o.v.it == nil || o.v.start >= o.v.it.idxLen || o.v.it.byteAt(o.v.start) != '{' {
		return staticError(sjerr.CodeIncorrectType)
	}
	if o.v.start+1 >= o.v.it.idxLen {
		return errAt(sjerr.CodeIncompleteArrayOrObject, int64(o.v.it.n))
	}
	o.v.it.setObjectPosition(o.v.start, objectCursor{pos: o.v.start + 1})
	return nil
}

// Object returns the value as an Object cursor.
func (v Value) Object() (Object, error) {
	if v.it == nil || uint(v.start) >= uint(v.it.idxLen) {
		return Object{}, staticError(sjerr.CodeIncorrectType)
	}
	if v.it.byteAt(v.start) != '{' {
		return Object{}, staticError(sjerr.CodeIncorrectType)
	}
	if v.start+1 >= v.it.idxLen {
		return Object{}, errAt(sjerr.CodeIncompleteArrayOrObject, int64(v.it.n))
	}
	return Object{v: v}, nil
}

// findMemberFrom scans members starting at pos, optionally stopping before
// stop. It returns the matched value position, the next cursor position,
// whether a match was found, and any parse error.
func (v Value) findMemberFrom(pos int, key string, stop int) (int, int, bool, error) {
	it := v.it
	count := it.idxLen
	p := pos
	if p < count && it.byteAt(p) == ',' {
		p++
	}
	for {
		if p >= count {
			return -1, p, false, errAt(sjerr.CodeIncompleteArrayOrObject, int64(it.n))
		}
		off := it.at(p)
		c := it.b[off]
		if c != '"' {
			if c == '}' {
				return -1, p, false, nil
			}
			return -1, p, false, errAt(sjerr.CodeTape, int64(off))
		}
		if p+1 >= count || p+2 >= count || p+3 >= count {
			return -1, p, false, errAt(sjerr.CodeIncompleteArrayOrObject, int64(it.n))
		}
		rawStart := off + 1
		rawEnd := it.at(p + 1)
		if rawStart > rawEnd || rawEnd > it.n {
			return -1, p, false, errAt(sjerr.CodeTape, int64(off))
		}
		colonOff := it.at(p + 2)
		if it.b[colonOff] != ':' {
			return -1, p, false, errAt(sjerr.CodeTape, int64(off))
		}
		valPos := p + 3
		if rawEnd-rawStart == len(key) &&
			equalBytes(it.b[rawStart:rawEnd], key) {
			return valPos, valPos, true, nil
		}
		end, err := v.skipValue(valPos)
		if err != nil {
			return -1, p, false, err
		}
		if stop >= 0 && end == stop {
			return -1, end, false, nil
		}
		p = end
		if p >= count {
			return -1, p, false, errAt(sjerr.CodeIncompleteArrayOrObject, int64(it.n))
		}
		switch it.byteAt(p) {
		case ',':
			p++
		case '}':
			return -1, p, false, nil
		default:
			return -1, p, false, errAt(sjerr.CodeTape, int64(it.at(p)))
		}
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
	if o.v.start+1 >= it.idxLen {
		return Value{}, errAt(sjerr.CodeIncompleteArrayOrObject, int64(it.n))
	}
	start := o.v.start + 1
	if cursor, ok := it.lookupObjectCursor(o.v.start); ok {
		var err error
		start, _, err = it.settleObjectCursor(o.v.start, cursor)
		if err != nil {
			return Value{}, err
		}
	}
	pos, next, found, err := o.v.findMemberFrom(start, key, -1)
	if err != nil {
		return Value{}, err
	}
	cursor := objectCursor{pos: next}
	if found {
		cursor = it.cursorAfterValue(pos)
	}
	it.setObjectPosition(o.v.start, cursor)
	if !found {
		return Value{}, staticError(sjerr.CodeNoSuchField)
	}
	return Value{it: it, start: pos}, nil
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
	if o.v.start+1 >= it.idxLen {
		return Value{}, errAt(sjerr.CodeIncompleteArrayOrObject, int64(it.n))
	}
	start := o.v.start + 1
	skipped := false
	if cursor, ok := it.lookupObjectCursor(o.v.start); ok {
		var err error
		start, skipped, err = it.settleObjectCursor(o.v.start, cursor)
		if err != nil {
			return Value{}, err
		}
	}
	pos, next, found, err := o.v.findMemberFrom(start, key, -1)
	if err != nil {
		if skipped {
			it.setObjectPosition(o.v.start, objectCursor{pos: start})
		}
		return Value{}, err
	}
	if !found && start != o.v.start+1 {
		pos, next, found, err = o.v.findMemberFrom(o.v.start+1, key, start)
		if err != nil {
			if skipped {
				it.setObjectPosition(o.v.start, objectCursor{pos: start})
			}
			return Value{}, err
		}
	}
	cursor := objectCursor{pos: next}
	if found {
		cursor = it.cursorAfterValue(pos)
	}
	it.setObjectPosition(o.v.start, cursor)
	if !found {
		return Value{}, staticError(sjerr.CodeNoSuchField)
	}
	return Value{it: it, start: pos}, nil
}

// Next returns the next member and advances the object cursor.
func (o Object) Next() (Field, bool, error) {
	it := o.v.it
	if it == nil || o.v.start >= it.idxLen || it.byteAt(o.v.start) != '{' {
		return Field{}, false, staticError(sjerr.CodeIncorrectType)
	}
	if o.v.start+1 >= it.idxLen {
		return Field{}, false, errAt(sjerr.CodeIncompleteArrayOrObject, int64(it.n))
	}
	p := o.v.start + 1
	if cursor, ok := it.lookupObjectCursor(o.v.start); ok {
		var err error
		p, _, err = it.settleObjectCursor(o.v.start, cursor)
		if err != nil {
			return Field{}, false, err
		}
	}
	count := it.idxLen
	if p >= count {
		return Field{}, false, errAt(sjerr.CodeIncompleteArrayOrObject, int64(it.n))
	}
	off := it.at(p)
	c := it.b[off]
	if c == ',' {
		p++
		if p >= count {
			it.setObjectPosition(o.v.start, objectCursor{pos: p})
			return Field{}, false, errAt(sjerr.CodeTape, int64(it.at(p)))
		}
		off = it.at(p)
		c = it.b[off]
		if c == '}' {
			it.setObjectPosition(o.v.start, objectCursor{pos: p})
			return Field{}, false, nil
		}
	}
	if c == '}' {
		it.setObjectPosition(o.v.start, objectCursor{pos: p})
		return Field{}, false, nil
	}
	if c != '"' {
		it.setObjectPosition(o.v.start, objectCursor{pos: p})
		return Field{}, false, errAt(sjerr.CodeTape, int64(off))
	}
	valPos := p + 3
	if valPos >= count {
		it.setObjectPosition(o.v.start, objectCursor{pos: p})
		return Field{}, false, errAt(sjerr.CodeIncompleteArrayOrObject, int64(it.n))
	}
	if p+1 >= count || p+2 >= count {
		it.setObjectPosition(o.v.start, objectCursor{pos: p})
		return Field{}, false, errAt(sjerr.CodeIncompleteArrayOrObject, int64(it.n))
	}
	keyEnd := it.at(p+1) + 1
	if keyEnd > it.n || off >= keyEnd {
		return Field{}, false, errAt(sjerr.CodeTape, int64(off))
	}
	colonOff := it.at(p + 2)
	if it.b[colonOff] != ':' {
		it.setObjectPosition(o.v.start, objectCursor{pos: p})
		return Field{}, false, errAt(sjerr.CodeTape, int64(off))
	}
	it.setObjectPosition(o.v.start, it.cursorAfterValue(valPos))
	raw := RawString(it.b[off:keyEnd])
	return Field{Key: raw, Val: Value{it: it, start: valPos}}, true, nil
}

// Range iterates members in order. Returning false from fn stops iteration.
func (o Object) Range(fn func(Field) bool) error {
	if err := o.Reset(); err != nil {
		return err
	}
	for {
		f, ok, err := o.Next()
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
