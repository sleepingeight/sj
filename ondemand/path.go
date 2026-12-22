package ondemand

import (
	"strings"

	"github.com/sleepingeight/sj"
	"github.com/sleepingeight/sj/internal/pointer"
	"github.com/sleepingeight/sj/internal/sjerr"
)

func (it *iterator) clearObjectPositions() {
	if it.objectPos != nil {
		it.objectPos.reset()
	}
	it.cache = [2]objectCursorSlot{}
}

// findFieldFresh looks up a member of an object value without using or
// changing the object cursor cache.
func (v Value) findFieldFresh(key string) (Value, error) {
	it := v.it
	if it == nil || uint(v.start) >= uint(it.idxLen) {
		return Value{}, staticError(sjerr.CodeIncorrectType)
	}
	if it.byteAt(v.start) != '{' {
		return Value{}, staticError(sjerr.CodeIncorrectType)
	}
	if v.start+1 >= it.idxLen {
		return Value{}, errAt(sjerr.CodeIncompleteArrayOrObject, int64(it.n))
	}
	pos, _, found, err := v.findMemberFrom(v.start+1, key, -1)
	if err != nil {
		return Value{}, err
	}
	if !found {
		return Value{}, staticError(sjerr.CodeNoSuchField)
	}
	return Value{it: it, start: pos}, nil
}

// AtPointer returns the value at a JSON Pointer (RFC 6901). An empty pointer
// returns the receiver. Pointers without ~ escapes do not allocate.
func (v Value) AtPointer(ptr string) (Value, error) {
	if ptr == "" {
		return v, nil
	}
	if ptr[0] != '/' {
		return Value{}, staticError(sjerr.CodeInvalidJSONPointer)
	}
	hasEscape := strings.IndexByte(ptr, '~') >= 0
	if hasEscape && !pointer.WellFormed(ptr) {
		return Value{}, staticError(sjerr.CodeInvalidJSONPointer)
	}
	cur := v
	rest := ptr[1:]
	for {
		seg := rest
		more := false
		if i := strings.IndexByte(rest, '/'); i >= 0 {
			seg = rest[:i]
			rest = rest[i+1:]
			more = true
		}
		if strings.IndexByte(seg, '~') >= 0 {
			unescaped, err := pointer.UnescapePointerSeg(seg)
			if err != nil {
				return Value{}, publicError(err)
			}
			seg = unescaped
		}
		t, err := cur.Type()
		if err != nil {
			return Value{}, err
		}
		switch t {
		case TypeObject:
			cur, err = cur.findFieldFresh(seg)
			if err != nil {
				return Value{}, err
			}
		case TypeArray:
			if seg == "-" {
				return Value{}, staticError(sjerr.CodeIndexOutOfBounds)
			}
			idx, idxErr := pointer.ParseArrayIndex(seg)
			if idxErr != nil {
				return Value{}, publicError(idxErr)
			}
			arr, arrErr := cur.Array()
			if arrErr != nil {
				return Value{}, arrErr
			}
			cur, err = arr.At(idx)
			if err != nil {
				return Value{}, err
			}
		default:
			return Value{}, staticError(sjerr.CodeNoSuchField)
		}
		if !more {
			return cur, nil
		}
	}
}

// AtPointer returns the value at a JSON Pointer relative to the object.
func (o Object) AtPointer(ptr string) (Value, error) { return o.v.AtPointer(ptr) }

// AtPointer returns the value at a JSON Pointer relative to the array.
func (a Array) AtPointer(ptr string) (Value, error) { return a.v.AtPointer(ptr) }

// AtPointer returns the root value at a JSON Pointer, rewinding the document
// and clearing cached object cursors first.
func (d *Document) AtPointer(ptr string) (Value, error) {
	if d != nil && d.v.it != nil {
		d.v.it.clearObjectPositions()
	}
	if err := d.Rewind(); err != nil {
		return Value{}, err
	}
	return d.Root().AtPointer(ptr)
}

// AtPath returns the value at a JSONPath subset expression such as
// $.a.b[0] or $['key']. Wildcards are rejected. Paths of up to eight segments
// without escaped quoted keys do not allocate.
func (v Value) AtPath(path string) (Value, error) {
	if len(path) > 1 && path[0] == '.' {
		name := path[1:]
		simple := true
		for i := range len(name) {
			if c := name[i]; c == '.' || c == '[' {
				simple = false
				break
			}
		}
		if simple && name != "*" {
			t, err := v.Type()
			if err != nil {
				return Value{}, err
			}
			if t == TypeObject {
				return v.findFieldFresh(name)
			}
		}
	}
	var small [8]pointer.PathSeg
	nseg, overflow, err := pointer.ParsePathInto(path, small[:])
	if err != nil {
		return Value{}, publicError(err)
	}
	var segs []pointer.PathSeg
	if overflow {
		segs, err = pointer.ParsePath(path)
		if err != nil {
			return Value{}, publicError(err)
		}
	} else {
		segs = small[:nseg]
	}
	cur := v
	for i := range segs {
		seg := segs[i]
		t, err := cur.Type()
		if err != nil {
			return Value{}, err
		}
		if seg.Wildcard {
			return Value{}, staticError(sjerr.CodeInvalidJSONPointer)
		}
		switch {
		case seg.PointerStep:
			switch t {
			case TypeArray:
				idx, idxErr := pointer.ParseArrayIndex(seg.Key)
				if idxErr != nil {
					return Value{}, publicError(idxErr)
				}
				arr, arrErr := cur.Array()
				if arrErr != nil {
					return Value{}, arrErr
				}
				cur, err = arr.At(idx)
			case TypeObject:
				cur, err = cur.findFieldFresh(seg.Key)
			default:
				return Value{}, staticError(sjerr.CodeIncorrectType)
			}
		case seg.IsIndex:
			if t != TypeArray {
				return Value{}, staticError(sjerr.CodeIncorrectType)
			}
			arr, arrErr := cur.Array()
			if arrErr != nil {
				return Value{}, arrErr
			}
			cur, err = arr.At(seg.Index)
		default:
			if t != TypeObject {
				return Value{}, staticError(sjerr.CodeIncorrectType)
			}
			cur, err = cur.findFieldFresh(seg.Key)
		}
		if err != nil {
			return Value{}, err
		}
	}
	return cur, nil
}

// AtPath returns the value at a JSONPath subset expression relative to the
// object.
func (o Object) AtPath(path string) (Value, error) { return o.v.AtPath(path) }

// AtPath returns the value at a JSONPath subset expression relative to the
// array.
func (a Array) AtPath(path string) (Value, error) { return a.v.AtPath(path) }

// AtPath returns the root value at a JSONPath subset expression, rewinding
// the document and clearing cached object cursors first. An empty path returns
// the root value.
func (d *Document) AtPath(path string) (Value, error) {
	if d != nil && d.v.it != nil {
		d.v.it.clearObjectPositions()
	}
	if err := d.Rewind(); err != nil {
		return Value{}, err
	}
	if path == "" {
		return d.Root(), nil
	}
	return d.Root().AtPath(path)
}

func pathMatchingFailure(err error) bool {
	switch sj.CodeOf(err) {
	case sj.CodeNoSuchField, sj.CodeIndexOutOfBounds,
		sj.CodeIncorrectType, sj.CodeInvalidJSONPointer:
		return true
	}
	return false
}

// ForEachAtPathWithWildcard calls fn for every match of a JSONPath subset
// expression that may contain * wildcards. Missing branches under a wildcard
// are skipped. Returning an error from fn stops the walk and returns that
// error.
func (v Value) ForEachAtPathWithWildcard(path string, fn func(Value) error) error {
	segs, err := pointer.ParsePath(path)
	if err != nil {
		return publicError(err)
	}
	var walk func(cur Value, i int) (bool, error)
	walk = func(cur Value, i int) (bool, error) {
		if i == len(segs) {
			return false, fn(cur)
		}
		seg := segs[i]
		t, err := cur.Type()
		if err != nil {
			return true, err
		}
		if seg.Wildcard {
			switch t {
			case TypeObject:
				obj, err := cur.Object()
				if err != nil {
					return true, err
				}
				var walkErr error
				rangeErr := obj.Range(func(f Field) bool {
					miss, err := walk(f.Val, i+1)
					if err != nil {
						if miss && pathMatchingFailure(err) {
							return true
						}
						walkErr = err
						return false
					}
					return true
				})
				if walkErr != nil {
					return false, walkErr
				}
				return false, rangeErr
			case TypeArray:
				arr, err := cur.Array()
				if err != nil {
					return true, err
				}
				var walkErr error
				rangeErr := arr.Range(func(el Value) bool {
					miss, err := walk(el, i+1)
					if err != nil {
						if miss && pathMatchingFailure(err) {
							return true
						}
						walkErr = err
						return false
					}
					return true
				})
				if walkErr != nil {
					return false, walkErr
				}
				return false, rangeErr
			}
			return true, staticError(sjerr.CodeIncorrectType)
		}
		var next Value
		switch {
		case seg.PointerStep:
			switch t {
			case TypeArray:
				idx, idxErr := pointer.ParseArrayIndex(seg.Key)
				if idxErr != nil {
					err = publicError(idxErr)
				} else {
					var arr Array
					arr, err = cur.Array()
					if err == nil {
						next, err = arr.At(idx)
					}
				}
			case TypeObject:
				next, err = cur.findFieldFresh(seg.Key)
			default:
				err = staticError(sjerr.CodeIncorrectType)
			}
		case seg.IsIndex:
			if t != TypeArray {
				err = staticError(sjerr.CodeIncorrectType)
			} else {
				var arr Array
				arr, err = cur.Array()
				if err == nil {
					next, err = arr.At(seg.Index)
				}
			}
		default:
			if t != TypeObject {
				err = staticError(sjerr.CodeIncorrectType)
			} else {
				next, err = cur.findFieldFresh(seg.Key)
			}
		}
		if err != nil {
			if pointer.WildcardFollows(segs, i) && pathMatchingFailure(err) {
				return true, nil
			}
			return true, err
		}
		return walk(next, i+1)
	}
	_, err = walk(v, 0)
	return err
}

// ForEachAtPathWithWildcard calls fn for every match of a JSONPath subset
// expression relative to the object.
func (o Object) ForEachAtPathWithWildcard(path string, fn func(Value) error) error {
	return o.v.ForEachAtPathWithWildcard(path, fn)
}

// ForEachAtPathWithWildcard calls fn for every match of a JSONPath subset
// expression relative to the array.
func (a Array) ForEachAtPathWithWildcard(path string, fn func(Value) error) error {
	return a.v.ForEachAtPathWithWildcard(path, fn)
}

// ForEachAtPathWithWildcard calls fn for every match of a JSONPath subset
// expression, rewinding the document and clearing cached object cursors first.
func (d *Document) ForEachAtPathWithWildcard(path string, fn func(Value) error) error {
	if d != nil && d.v.it != nil {
		d.v.it.clearObjectPositions()
	}
	if err := d.Rewind(); err != nil {
		return err
	}
	return d.Root().ForEachAtPathWithWildcard(path, fn)
}
