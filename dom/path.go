package dom

import (
	"strings"

	"github.com/sleepingeight/sj"
	"github.com/sleepingeight/sj/internal/pointer"
	"github.com/sleepingeight/sj/internal/sjerr"
)

// AtPointer returns the element at a JSON Pointer (RFC 6901). An empty
// pointer returns the receiver. Pointers without ~ escapes do not allocate.
// An escaped segment allocates its decoded key.
func (e Element) AtPointer(ptr string) (Element, error) {
	if ptr == "" {
		return e, nil
	}
	if ptr[0] != '/' {
		return Element{}, staticError(sjerr.CodeInvalidJSONPointer)
	}
	// Without escapes the pointer is well formed once it starts with '/'.
	if strings.IndexByte(ptr, '~') >= 0 && !pointer.WellFormed(ptr) {
		return Element{}, staticError(sjerr.CodeInvalidJSONPointer)
	}
	cur := e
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
			u, err := pointer.UnescapePointerSeg(seg)
			if err != nil {
				return Element{}, publicError(err)
			}
			seg = u
		}
		var err error
		switch cur.Type() {
		case TypeObject:
			cur, err = cur.Get(seg)
		case TypeArray:
			if seg == "-" {
				return Element{}, staticError(sjerr.CodeIndexOutOfBounds)
			}
			idx, e2 := pointer.ParseArrayToken(seg, more)
			if e2 != nil {
				return Element{}, publicError(e2)
			}
			cur, err = cur.At(idx)
		default:
			return Element{}, staticError(sjerr.CodeNoSuchField)
		}
		if err != nil {
			return Element{}, err
		}
		if !more {
			return cur, nil
		}
	}
}

// AtPointer returns the element at a JSON Pointer relative to the object.
func (o Object) AtPointer(ptr string) (Element, error) { return o.e.AtPointer(ptr) }

// AtPointer returns the element at a JSON Pointer relative to the array.
func (a Array) AtPointer(ptr string) (Element, error) { return a.e.AtPointer(ptr) }

// AtPath returns the element at a JSONPath subset expression such as
// $.a.b[0] or $['key']. Wildcards are rejected here. Use
// ForEachAtPathWithWildcard for wildcard walks. Paths of up to eight segments
// without escaped quoted keys do not allocate. Longer paths and escaped keys
// allocate their parsed segment storage.
func (e Element) AtPath(path string) (Element, error) {
	var small [8]pointer.PathSeg
	nseg, overflow, err := pointer.ParsePathInto(path, small[:])
	if err != nil {
		return Element{}, publicError(err)
	}
	segs := small[:nseg]
	if overflow {
		segs, err = pointer.ParsePath(path)
		if err != nil {
			return Element{}, publicError(err)
		}
	}
	cur := e
	for i, seg := range segs {
		if seg.Wildcard {
			return Element{}, staticError(sjerr.CodeInvalidJSONPointer)
		}
		switch {
		case seg.PointerStep:
			switch cur.Type() {
			case TypeArray:
				idx, e2 := pointer.ParseArrayIndex(seg.Key)
				if e2 != nil {
					return Element{}, publicError(e2)
				}
				cur, err = cur.At(idx)
			case TypeObject:
				cur, err = cur.Get(seg.Key)
			default:
				return Element{}, staticError(sjerr.CodeIncorrectType)
			}
		case seg.IsIndex:
			if seg.Index < 0 {
				_, e2 := pointer.ParseArrayIndex(seg.Key)
				return Element{}, publicError(e2)
			}
			cur, err = cur.At(seg.Index)
		default:
			if cur.Type() == TypeArray {
				idx, e2 := pointer.ParseArrayToken(seg.Key, i+1 < len(segs))
				if e2 != nil {
					return Element{}, publicError(e2)
				}
				cur, err = cur.At(idx)
			} else {
				cur, err = cur.Get(seg.Key)
			}
		}
		if err != nil {
			return Element{}, err
		}
	}
	return cur, nil
}

// AtPath returns the element at a JSONPath subset expression relative to the
// object.
func (o Object) AtPath(path string) (Element, error) { return o.e.AtPath(path) }

// AtPath returns the element at a JSONPath subset expression relative to the
// array.
func (a Array) AtPath(path string) (Element, error) { return a.e.AtPath(path) }

// ForEachAtPathWithWildcard calls fn for every element matching a JSONPath
// subset expression that may contain * wildcards.
func (e Element) ForEachAtPathWithWildcard(path string, fn func(Element) error) error {
	segs, err := pointer.ParsePath(path)
	if err != nil {
		return publicError(err)
	}
	var walk func(cur Element, i int) (bool, error)
	walk = func(cur Element, i int) (bool, error) {
		if i == len(segs) {
			return false, fn(cur)
		}
		seg := segs[i]
		if seg.Wildcard || seg.Key == "*" {
			switch cur.Type() {
			case TypeObject:
				obj, err := cur.Object()
				if err != nil {
					return true, err
				}
				var walkErr error
				obj.Range(func(_ string, val Element) bool {
					miss, err := walk(val, i+1)
					if err != nil {
						if miss && isMatchingFailure(err) {
							return true
						}
						walkErr = err
						return false
					}
					return true
				})
				return false, walkErr
			case TypeArray:
				arr, err := cur.Array()
				if err != nil {
					return true, err
				}
				var walkErr error
				arr.Range(func(_ int, val Element) bool {
					miss, err := walk(val, i+1)
					if err != nil {
						if miss && isMatchingFailure(err) {
							return true
						}
						walkErr = err
						return false
					}
					return true
				})
				return false, walkErr
			default:
				return true, nil
			}
		}
		var next Element
		var err error
		switch {
		case seg.PointerStep:
			switch cur.Type() {
			case TypeArray:
				var idx int
				idx, err = pointer.ParseArrayIndex(seg.Key)
				if err == nil {
					next, err = cur.At(idx)
				} else {
					err = publicError(err)
				}
			case TypeObject:
				next, err = cur.Get(seg.Key)
			default:
				err = staticError(sjerr.CodeIncorrectType)
			}
		case seg.IsIndex:
			next, err = cur.At(seg.Index)
		default:
			next, err = cur.Get(seg.Key)
		}
		if err != nil {
			if pointer.WildcardFollows(segs, i) && isMatchingFailure(err) {
				return true, nil
			}
			return true, err
		}
		return walk(next, i+1)
	}
	_, err = walk(e, 0)
	return err
}

// ForEachAtPathWithWildcard calls fn for every element matching a JSONPath
// subset expression relative to the object.
func (o Object) ForEachAtPathWithWildcard(path string, fn func(Element) error) error {
	return o.e.ForEachAtPathWithWildcard(path, fn)
}

// ForEachAtPathWithWildcard calls fn for every element matching a JSONPath
// subset expression relative to the array.
func (a Array) ForEachAtPathWithWildcard(path string, fn func(Element) error) error {
	return a.e.ForEachAtPathWithWildcard(path, fn)
}

func isMatchingFailure(err error) bool {
	switch sj.CodeOf(err) {
	case sj.CodeNoSuchField, sj.CodeIndexOutOfBounds, sj.CodeIncorrectType,
		sj.CodeInvalidJSONPointer:
		return true
	}
	return false
}
