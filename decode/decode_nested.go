package decode

// Direct decoders for nested slices of float64 leaves, such as the
// [][][2]float64 coordinate arrays in GeoJSON documents. The decoders carve
// slice headers and pointer-free array backings from the per-call arenas. Each
// nesting level then needs no reflect.Value dispatch or per-slice reflection
// allocation.

import (
	"reflect"
	"unsafe"

	"github.com/sleepingeight/sj"
)

// nestedFloatSliceType reports whether t is a slice with elements that are
// slices or fixed arrays and end in float64. The leaf arrays must contain no
// pointers.
func nestedFloatSliceType(t reflect.Type) bool {
	if t.Kind() != reflect.Slice {
		return false
	}
	e := t.Elem()
	depth := 0
	for e.Kind() == reflect.Slice {
		depth++
		if depth > maxNestedFloatDepth {
			return false
		}
		e = e.Elem()
	}
	if e.Kind() == reflect.Array {
		if e.Len() <= 0 || e.Len() > 16 {
			return false
		}
		e = e.Elem()
	}
	return e.Kind() == reflect.Float64
}

// maxNestedFloatDepth gives the maximum number of nested slice levels inside
// the root slice that nestedFloatSliceType accepts.
const maxNestedFloatDepth = 4

// nestedFloatScratchDepth sizes the per-level scratch buffers for the nested
// float slice decoder. The root slice decodes at level 0. The deepest
// accepted chain reaches maxNestedFloatDepth.
const nestedFloatScratchDepth = maxNestedFloatDepth + 1

// This compile-time check shows that the scratch arrays cover every reachable
// level.
var _ [nestedFloatScratchDepth - maxNestedFloatDepth - 1]struct{}

// nestedFloatAt decodes the number at index p for the nested float decoder.
// It follows the normal path of float64At and tries the SWAR decimal fast
// paths before the general float parser.
func nestedFloatAt(it *iterator, p int) (float64, int, error) {
	start := it.at(p)
	b := it.b
	c := b[start]
	if c == '-' || (c >= '0' && c <= '9') {
		if f, ok := parseFloatVal(b, start, it.n); ok {
			return f, p + 1, nil
		}
	}
	return it.float64At(p)
}

// decodeNestedFloatSliceAt decodes a slice value into a new backing that it
// carves from the typed arenas. It installs the header at hdr.
func decodeNestedFloatSliceAt(
	it *iterator,
	pos int,
	sliceType reflect.Type,
	hdr *decodeSliceHeader,
	ctx *decodeContext,
) (int, error) {
	if pos >= it.count() || it.byteAt(pos) != '[' {
		return 0, sj.ErrorAt(sj.CodeIncorrectType, -1)
	}
	if pos+1 >= it.count() {
		return 0, errAt(sj.CodeIncomplete, int64(it.n))
	}
	total := it.count()
	p := pos + 1
	if p >= total {
		return 0, errAt(sj.CodeIncomplete, int64(it.n))
	}
	if it.byteAt(p) == ']' {
		*hdr = decodeSliceHeader{
			data:     unsafe.Pointer(&decodeEmptySliceBase),
			length:   0,
			capacity: 0,
		}
		return p + 1, nil
	}
	elemType := sliceType.Elem()
	plan := ctx.plan(elemType)
	// Decode the elements into a per-level scratch buffer first. The exact
	// element count is then known and needs no separate structural-index count
	// pass over every nested subtree. Then reserve the arena backing in one
	// slice and copy the scratch into it.
	level := it.nestedLevel
	switch elemType.Kind() {
	case reflect.Slice:
		hdrs := it.nestedH[level][:0]
		for {
			if p >= total {
				return 0, errAt(sj.CodeIncomplete, int64(it.n))
			}
			if it.byteAt(p) == ']' {
				break
			}
			hdrs = append(hdrs, decodeSliceHeader{})
			if it.byteAt(p) != 'n' {
				it.nestedLevel = level + 1
				next, err := decodeNestedFloatSliceAt(it, p, elemType, &hdrs[len(hdrs)-1], ctx)
				it.nestedLevel = level
				if err != nil {
					return 0, err
				}
				p = next
			} else {
				p++
			}
			if p < total && it.byteAt(p) == ',' {
				p++
			}
		}
		it.nestedH[level] = hdrs
		n := len(hdrs)
		base := ctx.allocTypedBacking(plan, n)
		if base == nil {
			return 0, sj.ErrorAt(sj.CodeIncorrectType, -1)
		}
		copy(unsafe.Slice((*decodeSliceHeader)(base), n), hdrs)
		*hdr = decodeSliceHeader{data: base, length: n, capacity: n}
	case reflect.Array:
		alen := elemType.Len()
		vals := it.nestedF[level][:0]
		n := 0
		for {
			if p >= total {
				return 0, errAt(sj.CodeIncomplete, int64(it.n))
			}
			if it.byteAt(p) == ']' {
				break
			}
			start := len(vals)
			for range alen {
				vals = append(vals, 0)
			}
			if it.byteAt(p) == 'n' {
				p++
			} else {
				next, err := decodeNestedFloatArrayAt(
					it,
					p,
					alen,
					unsafe.Pointer(&vals[start]),
					ctx,
				)
				if err != nil {
					return 0, err
				}
				p = next
			}
			n++
			if p < total && it.byteAt(p) == ',' {
				p++
			}
		}
		it.nestedF[level] = vals
		base := ctx.allocTypedBacking(plan, n)
		if base == nil {
			return 0, sj.ErrorAt(sj.CodeIncorrectType, -1)
		}
		nbytes := n * int(elemType.Size())
		copy(unsafe.Slice((*byte)(base), nbytes),
			unsafe.Slice((*byte)(unsafe.Pointer(&vals[0])), nbytes))
		*hdr = decodeSliceHeader{data: base, length: n, capacity: n}
	case reflect.Float64:
		vals := it.nestedF[level][:0]
		for {
			if p >= total {
				return 0, errAt(sj.CodeIncomplete, int64(it.n))
			}
			if it.byteAt(p) == ']' {
				break
			}
			var f float64
			if it.byteAt(p) != 'n' {
				var err error
				f, p, err = nestedFloatAt(it, p)
				if err != nil {
					return 0, err
				}
			} else {
				p++
			}
			vals = append(vals, f)
			if p < total && it.byteAt(p) == ',' {
				p++
			}
		}
		it.nestedF[level] = vals
		n := len(vals)
		base := ctx.allocTypedBacking(plan, n)
		if base == nil {
			return 0, sj.ErrorAt(sj.CodeIncorrectType, -1)
		}
		copy(unsafe.Slice((*float64)(base), n), vals)
		*hdr = decodeSliceHeader{data: base, length: n, capacity: n}
	default:
		return 0, sj.ErrorAt(sj.CodeIncorrectType, -1)
	}
	return p + 1, nil
}

// decodeNestedFloatArrayAt decodes a fixed-size float64 array at dst from the
// JSON array at index pos. It discards extra JSON elements and sets missing
// ones to zero, as encoding/json does.
func decodeNestedFloatArrayAt(
	it *iterator,
	pos int,
	arrayLen int,
	dst unsafe.Pointer,
	ctx *decodeContext,
) (int, error) {
	if pos >= it.count() || it.byteAt(pos) != '[' {
		return 0, sj.ErrorAt(sj.CodeIncorrectType, -1)
	}
	total := it.count()
	p := pos + 1
	i := 0
	for {
		if p >= total {
			return 0, errAt(sj.CodeIncomplete, int64(it.n))
		}
		if it.byteAt(p) == ']' {
			break
		}
		if it.byteAt(p) == ',' {
			p++
			if p < total && it.byteAt(p) == ']' {
				break
			}
		}
		if i < arrayLen {
			slot := unsafe.Add(dst, uintptr(i)*8)
			if it.byteAt(p) == 'n' {
				*(*float64)(slot) = 0
				p++
			} else {
				f, next, err := nestedFloatAt(it, p)
				if err != nil {
					return 0, err
				}
				*(*float64)(slot) = f
				p = next
			}
		} else {
			if ctx.strict {
				if err := validateSkippedTokens(it, p); err != nil {
					return 0, err
				}
			}
			next, err := it.skipValue(p)
			if err != nil {
				return 0, err
			}
			p = next
		}
		i++
	}
	for j := i; j < arrayLen; j++ {
		*(*float64)(unsafe.Add(dst, uintptr(j)*8)) = 0
	}
	return p + 1, nil
}
