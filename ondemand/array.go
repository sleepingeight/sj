package ondemand

import "github.com/sleepingeight/sj/internal/sjerr"

var arrayScalarByte = func() (t [256]bool) {
	for i := range t {
		t[i] = true
	}
	t['"'] = false
	t['{'] = false
	t['['] = false
	return
}()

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
	if v.it == nil || uint(v.start) >= uint(v.it.idxLen) ||
		v.it.byteAt(v.start) != '[' {
		return Array{}, staticError(sjerr.CodeIncorrectType)
	}
	if v.start+1 >= v.it.idxLen {
		return Array{}, errAt(sjerr.CodeIncompleteArrayOrObject, int64(v.it.n))
	}
	return Array{v: v, pos: v.start + 1}, nil
}

// Reset moves the cursor to the first element.
func (a *Array) Reset() error {
	if err := a.checkArray(); err != nil {
		return err
	}
	a.pos = a.v.start + 1
	return nil
}

// Next returns the next element and advances the array cursor.
func (a *Array) Next() (Value, bool, error) {
	if err := a.checkArray(); err != nil {
		return Value{}, false, err
	}
	it := a.v.it
	count := it.idxLen
	p := a.pos
	if p < 0 {
		start := -p
		if it.lastEndKey != 0 && it.lastEndKey == uint32(start+1) {
			p = int(it.lastEndPos)
		} else {
			end, err := it.skipContainer(start)
			if err != nil {
				a.pos = start
				return Value{}, false, err
			}
			p = end
		}
	}
	if p >= count {
		return Value{}, false, errAt(sjerr.CodeIncompleteArrayOrObject, int64(it.n))
	}
	c := it.byteAt(p)
	if c == ',' {
		p++
		if p >= count {
			a.pos = p
			return Value{}, false, errAt(sjerr.CodeIncompleteArrayOrObject, int64(it.n))
		}
		c = it.byteAt(p)
	}
	if c == ']' {
		a.pos = p
		it.noteContainerEnd(a.v.start, p+1)
		return Value{}, false, nil
	}
	if arrayScalarByte[c] {
		a.pos = p + 1
		return Value{it: it, start: p}, true, nil
	}
	if c == '"' {
		if p+1 >= count {
			a.pos = p
			return Value{}, false, errAt(sjerr.CodeUnclosedString, int64(it.n))
		}
		a.pos = p + 2
		return Value{it: it, start: p}, true, nil
	}
	if it.safeState == 0 {
		it.checkContainersSafe()
	}
	if it.safeState == 2 {
		a.pos = -p
		return Value{it: it, start: p}, true, nil
	}
	end, err := it.skipContainer(p)
	if err != nil {
		a.pos = p
		return Value{}, false, err
	}
	a.pos = end
	return Value{it: it, start: p}, true, nil
}

// CountElements counts array elements.
func (a Array) CountElements() (int, error) {
	if err := a.checkArray(); err != nil {
		return 0, err
	}
	it := a.v.it
	p := a.v.start + 1
	count := it.idxLen
	n := 0
	for {
		if p >= count {
			it.markDead()
			return 0, errAt(sjerr.CodeIncompleteArrayOrObject, int64(it.n))
		}
		c := it.byteAt(p)
		switch c {
		case ']':
			it.noteContainerEnd(a.v.start, p+1)
			return n, nil
		case ',':
			it.markDead()
			return 0, errAt(sjerr.CodeTape, int64(it.at(p)))
		case '"':
			if p+1 >= count {
				return 0, errAt(sjerr.CodeUnclosedString, int64(it.n))
			}
			p += 2
		case '{', '[':
			end, err := (Value{it: it, start: p}).skipValue(p)
			if err != nil {
				return 0, err
			}
			p = end
		case '}', ':':
			it.markDead()
			return 0, errAt(sjerr.CodeTape, int64(it.at(p)))
		default:
			p++
		}
		n++
		if p >= count {
			it.markDead()
			return 0, errAt(sjerr.CodeIncompleteArrayOrObject, int64(it.n))
		}
		switch it.byteAt(p) {
		case ',':
			p++
		case ']':
			it.noteContainerEnd(a.v.start, p+1)
			return n, nil
		default:
			it.markDead()
			return 0, errAt(sjerr.CodeTape, int64(it.at(p)))
		}
	}
}

// At returns the i-th element.
func (a Array) At(i int) (Value, error) {
	if err := a.checkArray(); err != nil {
		return Value{}, err
	}
	it := a.v.it
	p := a.v.start + 1
	idx := 0
	for {
		if p >= it.count() {
			return Value{}, errAt(sjerr.CodeIncompleteArrayOrObject, int64(it.n))
		}
		c := it.byteAt(p)
		if c == ']' {
			return Value{}, staticError(sjerr.CodeIndexOutOfBounds)
		}
		if c == ',' {
			p++
			continue
		}
		if idx == i {
			return Value{it: it, start: p}, nil
		}
		end, err := (Value{it: it, start: p}).skipValue(p)
		if err != nil {
			return Value{}, err
		}
		p = end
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
