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
	if v.start == 0 {
		if err := it.checkRootObject(); err != nil {
			return Value{}, err
		}
	}
	if it.err != sjerr.CodeOK {
		return Value{}, errAt(it.err, it.errOff)
	}
	o := Object{v: v}
	pos, _, found, err := o.scanObjectFields(v.start+1, key, -1)
	if err != nil {
		it.abandon()
		return Value{}, err
	}
	if !found {
		return Value{}, staticError(sjerr.CodeNoSuchField)
	}
	it.pos = pos
	return Value{it: it, start: pos, depth: v.valueDepth() + 1}, nil
}

// parseArrayPointerSegment parses an array index token from AtPointer or AtPath.
func parseArrayPointerSegment(seg string, more bool) (int, error) {
	idx, err := pointer.ParseArrayToken(seg, more)
	return idx, publicError(err)
}

// pointerSuffixWellFormed mirrors the C++ value/pointer fallback check: it
// looks only at the first '~' escape in the remaining pointer suffix.
func pointerSuffixWellFormed(ptr string) bool {
	if ptr == "" || ptr[0] != '/' {
		return false
	}
	escape := strings.IndexByte(ptr, '~')
	if escape < 0 {
		return true
	}
	if escape == len(ptr)-1 {
		return false
	}
	return ptr[escape+1] == '0' || ptr[escape+1] == '1'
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
	cur := v
	remaining := ptr
	for {
		body := remaining[1:]
		seg := body
		more := false
		nextRemaining := ""
		if i := strings.IndexByte(body, '/'); i >= 0 {
			seg = body[:i]
			nextRemaining = body[i:]
			more = true
		}
		t, err := cur.Type()
		if err != nil {
			return Value{}, err
		}
		switch t {
		case TypeObject:
			key := seg
			if strings.IndexByte(key, '~') >= 0 {
				unescaped, unescapeErr := pointer.UnescapePointerSeg(key)
				if unescapeErr != nil {
					return Value{}, publicError(unescapeErr)
				}
				key = unescaped
			}
			cur, err = cur.findFieldFresh(key)
			if err != nil {
				return Value{}, err
			}
		case TypeArray:
			idx, idxErr := parseArrayPointerSegment(seg, more)
			if idxErr != nil {
				return Value{}, idxErr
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
			if pointerSuffixWellFormed(remaining) {
				return Value{}, staticError(sjerr.CodeNoSuchField)
			}
			return Value{}, staticError(sjerr.CodeInvalidJSONPointer)
		}
		if !more {
			if err := cur.validateStringToken(); err != nil {
				return Value{}, err
			}
			return cur, nil
		}
		remaining = nextRemaining
	}
}

// AtPointer returns the value at a JSON Pointer relative to the object. An
// empty pointer is invalid on a container handle, as in C++.
func (o Object) AtPointer(ptr string) (Value, error) {
	if ptr == "" {
		return Value{}, staticError(sjerr.CodeInvalidJSONPointer)
	}
	return o.v.AtPointer(ptr)
}

// AtPointer returns the value at a JSON Pointer relative to the array. An
// empty pointer is invalid on a container handle, as in C++.
func (a Array) AtPointer(ptr string) (Value, error) {
	if ptr == "" {
		return Value{}, staticError(sjerr.CodeInvalidJSONPointer)
	}
	return a.v.AtPointer(ptr)
}

// AtPointer returns the root value at a JSON Pointer, rewinding the document
// and clearing cached object cursors first. Scalar documents report
// CodeScalarDocumentAsValue for an empty pointer and CodeInvalidJSONPointer for
// a non-empty pointer, matching C++ document::at_pointer.
func (d *Document) AtPointer(ptr string) (Value, error) {
	if d != nil && d.v.it != nil {
		d.v.it.clearObjectPositions()
	}
	if err := d.Rewind(); err != nil {
		return Value{}, err
	}
	t, err := d.Root().Type()
	if err != nil {
		return Value{}, err
	}
	if t != TypeObject && t != TypeArray {
		if ptr == "" {
			return Value{}, staticError(sjerr.CodeScalarDocumentAsValue)
		}
		return Value{}, staticError(sjerr.CodeInvalidJSONPointer)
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
		switch t {
		case TypeObject:
			cur, err = cur.findFieldFresh(seg.Key)
		case TypeArray:
			var idx int
			if seg.IsIndex && seg.Index >= 0 {
				idx = seg.Index
			} else {
				idx, err = parseArrayPointerSegment(seg.Key, i+1 < len(segs))
			}
			if err == nil {
				var arr Array
				arr, err = cur.Array()
				if err == nil {
					cur, err = arr.At(idx)
				}
			}
		default:
			if i == 0 {
				return Value{}, staticError(sjerr.CodeInvalidJSONPointer)
			}
			return Value{}, staticError(sjerr.CodeNoSuchField)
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
// the document and clearing cached object cursors first. An empty path or $
// returns the root on container documents; scalar documents report
// CodeScalarDocumentAsValue like C++ document::get_value.
func (d *Document) AtPath(path string) (Value, error) {
	if d != nil && d.v.it != nil {
		d.v.it.clearObjectPositions()
	}
	if err := d.Rewind(); err != nil {
		return Value{}, err
	}
	if path == "" || path == "$" {
		t, err := d.Root().Type()
		if err != nil {
			return Value{}, err
		}
		if t != TypeObject && t != TypeArray {
			return Value{}, staticError(sjerr.CodeScalarDocumentAsValue)
		}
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

// pathWildcardFollows reports whether a wildcard occurs from segment i on.
// Like C++, a quoted * segment also acts as a wildcard in wildcard walks.
func pathWildcardFollows(segs []pointer.PathSeg, i int) bool {
	for ; i < len(segs); i++ {
		if segs[i].Wildcard || strings.Contains(segs[i].Key, "*") {
			return true
		}
	}
	return false
}

// ForEachAtPathWithWildcard calls fn for every match of a JSONPath subset
// expression that may contain * wildcards. Missing branches under a wildcard
// are skipped. Returning an error from fn stops the walk and returns that
// error.
func (v Value) ForEachAtPathWithWildcard(path string, fn func(Value) error) error {
	segs, err := pointer.ParseWildcardPath(path)
	if err != nil {
		return publicError(err)
	}
	var walk func(cur Value, i int) (bool, error)
	wildcardSeen := false
	walk = func(cur Value, i int) (bool, error) {
		if i == len(segs) {
			return false, fn(cur)
		}
		if cur.it != nil && i > 0 && i+1 >= int(cur.it.maxDepth&depthMask) {
			return true, staticError(sjerr.CodeDepth)
		}
		seg := segs[i]
		t, err := cur.Type()
		if err != nil {
			return true, err
		}
		key := seg.Key
		if seg.Wildcard || strings.Contains(key, "*") {
			wildcardSeen = true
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
			return true, staticError(sjerr.CodeInvalidJSONPointer)
		}
		var next Value
		switch t {
		case TypeObject:
			next, err = cur.findFieldFresh(key)
		case TypeArray:
			var idx int
			idxErr := error(nil)
			if seg.IsIndex && seg.Index >= 0 {
				idx = seg.Index
			} else {
				idx, idxErr = pointer.ParseArrayIndex(key)
			}
			if idxErr != nil {
				err = publicError(idxErr)
			} else {
				var arr Array
				arr, err = cur.Array()
				if err == nil {
					next, err = arr.At(idx)
				}
			}
		default:
			err = staticError(sjerr.CodeInvalidJSONPointer)
		}
		if err != nil {
			if (wildcardSeen || pathWildcardFollows(segs, i)) && pathMatchingFailure(err) {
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
	if path == "$" {
		t, err := d.Root().Type()
		if err != nil {
			return err
		}
		if t != TypeObject && t != TypeArray {
			return staticError(sjerr.CodeScalarDocumentAsValue)
		}
	}
	return d.Root().ForEachAtPathWithWildcard(path, fn)
}
