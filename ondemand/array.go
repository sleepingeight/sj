package ondemand

import (
	"github.com/sleepingeight/sj"
	"github.com/sleepingeight/sj/internal/sjerr"
)

func (a Array) checkArray() error {
	if a.v.it == nil || a.v.start >= a.v.it.idxLen ||
		a.v.it.byteAt(a.v.start) != '[' {
		return staticError(sjerr.CodeIncorrectType)
	}
	if a.v.start+1 >= a.v.it.idxLen {
		return errAt(sjerr.CodeIncompleteArrayOrObject, int64(a.v.it.n))
	}
	return nil
}

// Array returns the value as an Array cursor.
func (v Value) Array() (Array, error) {
	it := v.it
	if it == nil || uint(v.start) >= uint(it.idxLen) ||
		it.byteAt(v.start) != '[' {
		return Array{}, staticError(sjerr.CodeIncorrectType)
	}
	if v.start+1 >= it.idxLen {
		return Array{}, errAt(sjerr.CodeIncompleteArrayOrObject, int64(it.n))
	}
	return Array{v: v, pos: v.start + 1}, nil
}

// arrayUnclosed reports whether the bracket walk from the array start runs off
// the token list, as in a document cut inside the array.
func (it *iterator) arrayUnclosed(start int) bool {
	for p := start + 1; p < it.idxLen; p = it.step(p) {
		switch it.byteAt(p) {
		case '}', ']':
			return false
		}
	}
	return true
}

// checkArrayIteration runs the root guard and the unclosed-array guard once
// per handle before the first element.
func (a *Array) checkArrayIteration() error {
	it := a.v.it
	if a.skipGuard {
		return nil
	}
	if a.v.start == 0 {
		if err := it.checkRootArray(); err != nil {
			return err
		}
	} else if a.v.start > 0 && !a.checked {
		if it.safeState == 0 {
			it.checkContainersSafe()
		}
		if it.safeState != 2 && it.arrayUnclosed(a.v.start) {
			it.abandon()
			return it.setError(sjerr.CodeIncompleteArrayOrObject, int64(it.n))
		}
	}
	a.checked = true
	return nil
}

// Reset moves the cursor to the first element.
func (a *Array) Reset() error {
	if a.locked {
		return staticError(sjerr.CodeOutOfOrderIteration)
	}
	if err := a.checkArray(); err != nil {
		return err
	}
	it := a.v.it
	if it.err != sjerr.CodeOK {
		return errAt(it.err, it.errOff)
	}
	a.pos = a.v.start + 1
	a.done = false
	a.started = false
	a.checked = false
	it.pos = a.pos
	it.depth = a.v.valueDepth()
	return nil
}

// Next returns the next element and advances the array cursor.
func (a *Array) Next() (Value, bool, error) {
	it := a.v.it
	if it == nil || a.v.start >= it.idxLen || it.byteAt(a.v.start) != '[' {
		return Value{}, false, staticError(sjerr.CodeIncorrectType)
	}
	if a.done {
		return Value{}, false, staticError(sjerr.CodeOutOfOrderIteration)
	}
	if it.err != sjerr.CodeOK {
		it.abandon()
		a.done = true
		return Value{}, false, errAt(it.err, it.errOff)
	}
	d := a.v.valueDepth()
	// Fast path: the previous element was fully consumed and a separator
	// follows. This is the hot loop of ordinary iteration.
	if a.locked && a.pos >= 0 && it.depth <= d && it.pos < it.idxLen {
		p := it.pos
		switch it.byteAt(p) {
		case ',':
			p++
			if p < it.idxLen {
				a.pos = p
				it.pos = p
				it.depth = d + 1
				return a.yield(p, d)
			}
		case ']':
			it.pos = p + 1
			a.locked = false
			a.done = true
			if d > 1 && it.atEnd() {
				return Value{}, false, it.setError(sjerr.CodeIncompleteArrayOrObject, int64(it.n))
			}
			it.depth = d - 1
			return Value{}, false, nil
		}
	}
	if err := a.checkArrayIteration(); err != nil {
		a.done = true
		return Value{}, false, err
	}
	if a.locked {
		// ++ phase: finish the previous element, then check the separator.
		if a.pos < 0 {
			start := -a.pos
			switch {
			case it.depth <= d && it.pos > start:
				// The child container was already consumed.
			case it.lastEndKey != 0 && it.lastEndKey == uint32(start+1):
				it.pos = int(it.lastEndPos)
			default:
				end, err := it.skipContainer(start)
				if err != nil {
					a.done = true
					it.abandon()
					return Value{}, false, err
				}
				it.pos = end
			}
			it.depth = d
		} else if err := it.skipChildFrom(d, a.pos); err != nil {
			a.done = true
			it.abandon()
			return Value{}, false, err
		}
		has, err := it.hasNextElement(d)
		a.locked = false
		if err != nil {
			a.done = true
			it.abandon()
			return Value{}, false, err
		}
		if !has {
			a.done = true
			return Value{}, false, nil
		}
	}
	p := it.pos
	if !a.started {
		p = a.v.start + 1
	}
	if p >= it.idxLen {
		a.done = true
		return Value{}, false, it.setError(sjerr.CodeIncompleteArrayOrObject, int64(it.n))
	}
	if !a.started {
		if it.byteAt(p) == ']' {
			// Empty array: consume the bracket and close the container.
			it.pos = it.step(p)
			var err error
			if d > 1 && it.atEnd() {
				err = it.setError(sjerr.CodeIncompleteArrayOrObject, int64(it.n))
			} else {
				it.depth = d - 1
			}
			a.done = true
			return Value{}, false, err
		}
		it.depth = d + 1
	}
	return a.yield(p, d)
}

// yield hands out the element at p.
func (a *Array) yield(p, d int) (Value, bool, error) {
	it := a.v.it
	a.started = true
	a.locked = true
	it.pos = p
	it.depth = d + 1
	if c := it.byteAt(p); c == '{' || c == '[' {
		if it.safeState == 0 && !a.noSafeCheck {
			it.checkContainersSafe()
		}
		if it.safeState == 2 {
			// Defer the parent skip of a safe container until the next call.
			a.pos = -p
			return Value{it: it, start: p, depth: d + 1}, true, nil
		}
	}
	a.pos = p
	return Value{it: it, start: p, depth: d + 1}, true, nil
}

// CountElements counts array elements.
func (a Array) CountElements() (int, error) {
	it := a.v.it
	if it == nil || a.v.start >= it.idxLen || it.byteAt(a.v.start) != '[' {
		return 0, staticError(sjerr.CodeIncorrectType)
	}
	if a.locked {
		return 0, staticError(sjerr.CodeOutOfOrderIteration)
	}
	if it.err != sjerr.CodeOK {
		return 0, errAt(it.err, it.errOff)
	}
	if a.v.start == 0 {
		if err := it.checkRootArray(); err != nil {
			return 0, err
		}
	}
	p := a.v.start + 1
	count := it.idxLen
	n := 0
	if p < count && it.byteAt(p) == ']' {
		it.noteContainerEnd(a.v.start, p+1)
		return 0, nil
	}
	for {
		if p >= count {
			return 0, it.dead(sjerr.CodeTape, int64(it.n))
		}
		switch c := it.byteAt(p); c {
		case ']':
			it.noteContainerEnd(a.v.start, p+1)
			return n, nil
		case ',':
			return 0, it.dead(sjerr.CodeTape, int64(it.at(p)))
		case '"':
			if p+1 >= count {
				return 0, it.dead(sjerr.CodeUnclosedString, int64(it.n))
			}
			p += 2
		case '{', '[':
			end, err := (Value{it: it, start: p, depth: a.v.valueDepth() + 1}).skipValue(p)
			if err != nil {
				return 0, err
			}
			p = end
		case '}', ':':
			return 0, it.dead(sjerr.CodeTape, int64(it.at(p)))
		default:
			p++
		}
		n++
		if p >= count {
			return 0, it.dead(sjerr.CodeTape, int64(it.n))
		}
		switch it.byteAt(p) {
		case ',':
			p++
			if p < count && it.byteAt(p) == ']' {
				// Trailing comma: the old port counts the elements and stops.
				it.noteContainerEnd(a.v.start, p+1)
				return n, nil
			}
		case ']':
			it.noteContainerEnd(a.v.start, p+1)
			return n, nil
		default:
			return 0, it.dead(sjerr.CodeTape, int64(it.at(p)))
		}
	}
}

// At returns the i-th element.
func (a Array) At(i int) (Value, error) {
	if a.locked {
		return Value{}, staticError(sjerr.CodeOutOfOrderIteration)
	}
	if err := a.checkArray(); err != nil {
		return Value{}, err
	}
	it := a.v.it
	if it.err != sjerr.CodeOK {
		return Value{}, errAt(it.err, it.errOff)
	}
	cur := a
	cur.locked = false
	cur.done = false
	cur.started = false
	cur.checked = true
	cur.skipGuard = true
	cur.noSafeCheck = true
	if !a.started {
		it.pos = a.v.start + 1
		it.depth = a.v.valueDepth()
	}
	idx := 0
	for {
		v, ok, err := cur.Next()
		if err != nil {
			if idx == i && sj.CodeOf(err) == sj.CodeTape {
				// C++ yields the error as the element; Go keeps the handle
				// so the accessor reports it.
				return Value{it: it, start: it.pos, depth: it.depth}, nil
			}
			return Value{}, err
		}
		if !ok {
			return Value{}, staticError(sjerr.CodeIndexOutOfBounds)
		}
		if idx == i {
			return v, nil
		}
		idx++
	}
}

// Range iterates elements in order. Returning false from fn stops iteration.
func (a Array) Range(fn func(Value) bool) error {
	aa := a
	if err := aa.Reset(); err != nil {
		return err
	}
	for {
		v, ok, err := aa.Next()
		if err != nil {
			return err
		}
		if !ok {
			return nil
		}
		if !fn(v) {
			return nil
		}
	}
}
