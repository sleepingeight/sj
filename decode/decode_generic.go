package decode

// Direct structural-index decoding for interface{} targets. The generic
// decoder walks the same indexes as the typed decoders. It does not go
// through jsonValue, Object, or Array cursors, which each scan the document
// prefix again to get their nesting depth.

import (
	"strconv"
	"unsafe"

	"github.com/sleepingeight/sj"

	"github.com/sleepingeight/sj/internal/number"
)

// countArrayFast returns the number of elements of the array whose '[' token
// is at index pos. The input already passed grammar validation, so the walk
// trusts the index layout and needs only bounds checks.
func (it *iterator) countArrayFast(pos int) int {
	if n, ok := it.containerCountAt(pos); ok {
		return n
	}
	total := it.idxLen
	idxp := unsafe.Pointer(unsafe.SliceData(it.idx))
	bp := unsafe.Pointer(unsafe.SliceData(it.b))
	base := it.base
	p := pos + 1
	n := 0
	for p < total {
		off := int(*(*uint32)(unsafe.Add(idxp, uintptr(p)*4)) - base)
		c := *(*byte)(unsafe.Add(bp, uintptr(off)))
		switch c {
		case ']':
			return n
		case ',':
			p++
		case '"':
			p += 2
			n++
		case '{', '[':
			depth := 1
			p++
			for p < total && depth > 0 {
				off = int(*(*uint32)(unsafe.Add(idxp, uintptr(p)*4)) - base)
				d := *(*byte)(unsafe.Add(bp, uintptr(off)))
				switch d {
				case '"':
					p += 2
				case '{', '[':
					depth++
					p++
				case '}', ']':
					depth--
					p++
				default:
					p++
				}
			}
			n++
		default:
			p++
			n++
		}
	}
	return n
}

// countArrayHint counts the elements of the array at index pos and scans at
// most budget structural indexes. exact reports whether the scan reaches the
// closing ']' within the budget. A partial count can be a useful size hint
// for arrays with large subtrees.
func (it *iterator) countArrayHint(pos, budget int) (int, bool) {
	total := it.idxLen
	idxp := unsafe.Pointer(unsafe.SliceData(it.idx))
	bp := unsafe.Pointer(unsafe.SliceData(it.b))
	base := it.base
	p := pos + 1
	n := 0
	steps := 0
	for p < total {
		steps++
		if steps > budget {
			return n, false
		}
		off := int(*(*uint32)(unsafe.Add(idxp, uintptr(p)*4)) - base)
		c := *(*byte)(unsafe.Add(bp, uintptr(off)))
		switch c {
		case ']':
			return n, true
		case ',':
			p++
		case '"':
			p += 2
			n++
		case '{', '[':
			depth := 1
			p++
			for p < total && depth > 0 {
				steps++
				if steps > budget {
					return n + 1, false
				}
				off = int(*(*uint32)(unsafe.Add(idxp, uintptr(p)*4)) - base)
				d := *(*byte)(unsafe.Add(bp, uintptr(off)))
				switch d {
				case '"':
					p += 2
				case '{', '[':
					depth++
					p++
				case '}', ']':
					depth--
					p++
				default:
					p++
				}
			}
			n++
		default:
			p++
			n++
		}
	}
	return n, false
}

// countFlatArrayFast counts the top-level elements of an array when all
// elements are scalars or strings. It reports false as soon as a nested
// container appears. Decoding then never pays for a subtree traversal just
// to size a slice.
func (it *iterator) countFlatArrayFast(pos int) (int, bool) {
	total := it.idxLen
	idxp := unsafe.Pointer(unsafe.SliceData(it.idx))
	bp := unsafe.Pointer(unsafe.SliceData(it.b))
	base := it.base
	p := pos + 1
	n := 0
	for p < total {
		off := int(*(*uint32)(unsafe.Add(idxp, uintptr(p)*4)) - base)
		c := *(*byte)(unsafe.Add(bp, uintptr(off)))
		switch c {
		case ']':
			return n, true
		case ',':
			p++
		case '"':
			p += 2
			n++
		case '{', '[':
			return n, false
		default:
			p++
			n++
		}
	}
	return n, true
}

// countFlatObjectHint counts object members until the first container value.
// It returns an exact member count for flat objects. For objects where a
// nested container comes first, it returns a lower bound and the scan stops
// there.
func (it *iterator) countFlatObjectHint(pos int) int {
	total := it.idxLen
	idxp := unsafe.Pointer(unsafe.SliceData(it.idx))
	bp := unsafe.Pointer(unsafe.SliceData(it.b))
	base := it.base
	p := pos + 1
	n := 0
	for p < total {
		off := int(*(*uint32)(unsafe.Add(idxp, uintptr(p)*4)) - base)
		c := *(*byte)(unsafe.Add(bp, uintptr(off)))
		if c == '}' || c != '"' {
			return n
		}
		n++
		p += 2
		p++ // ':'
		if p >= total {
			return n
		}
		off = int(*(*uint32)(unsafe.Add(idxp, uintptr(p)*4)) - base)
		switch *(*byte)(unsafe.Add(bp, uintptr(off))) {
		case '{', '[':
			return n
		case '"':
			p += 2
		default:
			p++
		}
		if p < total {
			off = int(*(*uint32)(unsafe.Add(idxp, uintptr(p)*4)) - base)
			if *(*byte)(unsafe.Add(bp, uintptr(off))) == ',' {
				p++
			}
		}
	}
	return n
}

// countObjectMembersExact returns the number of top-level members of the
// object whose next member key is at index pos. It walks the structural
// indexes of nested containers without decoding them. The map allocation is
// then sized exactly and never rehashes while members are inserted.
func (it *iterator) countObjectMembersExact(pos int) int {
	total := it.idxLen
	idxp := unsafe.Pointer(unsafe.SliceData(it.idx))
	bp := unsafe.Pointer(unsafe.SliceData(it.b))
	base := it.base
	p := pos
	n := 0
	for p < total {
		off := int(*(*uint32)(unsafe.Add(idxp, uintptr(p)*4)) - base)
		if *(*byte)(unsafe.Add(bp, uintptr(off))) != '"' {
			return n
		}
		n++
		p += 3 // key string pair and ':'
		if p >= total {
			return n
		}
		off = int(*(*uint32)(unsafe.Add(idxp, uintptr(p)*4)) - base)
		switch *(*byte)(unsafe.Add(bp, uintptr(off))) {
		case '"':
			p += 2
		case '{', '[':
			depth := 1
			p++
			for p < total && depth > 0 {
				off = int(*(*uint32)(unsafe.Add(idxp, uintptr(p)*4)) - base)
				switch *(*byte)(unsafe.Add(bp, uintptr(off))) {
				case '"':
					p += 2
				case '{', '[':
					depth++
					p++
				case '}', ']':
					depth--
					p++
				default:
					p++
				}
			}
		default:
			p++
		}
		if p >= total {
			return n
		}
		off = int(*(*uint32)(unsafe.Add(idxp, uintptr(p)*4)) - base)
		if *(*byte)(unsafe.Add(bp, uintptr(off))) == '}' {
			return n
		}
		p++ // ','
	}
	return n
}

// decodeGenericAt decodes the value at index pos into a Go interface value
// with encoding/json untyped decoding. It returns the index just past the
// value. The code copies strings into the per-call arena, so they own their
// bytes and need no allocation per string.
func decodeGenericAt(
	it *iterator,
	pos int,
	jsonNumbers bool,
	ctx *decodeContext,
) (any, int, error) {
	if pos >= it.count() {
		return nil, 0, errAt(sj.CodeIncomplete, int64(it.n))
	}
	switch it.byteAt(pos) {
	case 'n':
		return nil, pos + 1, nil
	case 't', 'f':
		bv, next, err := it.boolAt(pos)
		if err != nil {
			return nil, 0, err
		}
		return bv, next, nil
	case '"':
		if ctx.arena == nil && ctx.arenaHint > 0 {
			ctx.arena = make([]byte, 0, ctx.arenaHint)
		}
		var s string
		var err error
		ctx.arena, s, err = it.decodeStringAppendAt(pos, ctx.arena)
		if err != nil {
			return nil, 0, err
		}
		return ctx.boxString(s), pos + 2, nil
	case '[':
		return decodeGenericArrayAt(it, pos, jsonNumbers, ctx)
	case '{':
		return decodeGenericObjectAt(it, pos, jsonNumbers, ctx)
	default:
		g, err := decodeGenericNumberAt(it, pos, jsonNumbers, ctx)
		if err != nil {
			return nil, 0, err
		}
		return g, pos + 1, nil
	}
}

// emptyAnySliceValue is a shared, immutable empty []any boxed as any.
// Returning it avoids a new slice header allocation for each empty JSON
// array decoded into an interface target.
var emptyAnySliceValue any = []any{}

func decodeGenericArrayAt(
	it *iterator,
	pos int,
	jsonNumbers bool,
	ctx *decodeContext,
) (any, int, error) {
	total := it.count()
	p := pos + 1
	if p >= total {
		return nil, 0, errAt(sj.CodeIncomplete, int64(it.n))
	}
	if it.byteAt(p) == ']' {
		return emptyAnySliceValue, p + 1, nil
	}
	n := it.arrayLenAt(pos)
	if n <= 0 {
		var flat bool
		n, flat = it.countFlatArrayFast(pos)
		if !flat {
			n, _ = it.countArrayHint(pos, 32)
		}
	}
	out := ctx.newAnyBacking(n)
	for {
		// Inline the scalar dispatch of decodeGenericAt. Array elements are
		// commonly strings and numbers. The code avoids the recursive call.
		// Flat numeric arrays (CanadaGeometry coordinates) then stay close to
		// a tight parse loop. The code already knows that p is a valid index.
		var g any
		var next int
		switch it.byteAt(p) {
		case '"':
			if ctx.arena == nil && ctx.arenaHint > 0 {
				ctx.arena = make([]byte, 0, ctx.arenaHint)
			}
			var s string
			var err error
			ctx.arena, s, err = it.decodeStringAppendAt(p, ctx.arena)
			if err != nil {
				return nil, 0, err
			}
			g = ctx.boxString(s)
			next = p + 2
		case '{':
			var err error
			g, next, err = decodeGenericObjectAt(it, p, jsonNumbers, ctx)
			if err != nil {
				return nil, 0, err
			}
		case '[':
			var err error
			g, next, err = decodeGenericArrayAt(it, p, jsonNumbers, ctx)
			if err != nil {
				return nil, 0, err
			}
		case 'n':
			next = p + 1
		case 't', 'f':
			bv, bnext, err := it.boolAt(p)
			if err != nil {
				return nil, 0, err
			}
			g, next = bv, bnext
		default:
			var err error
			g, err = decodeGenericNumberAt(it, p, jsonNumbers, ctx)
			if err != nil {
				return nil, 0, err
			}
			next = p + 1
		}
		if len(out) < cap(out) {
			out = out[:len(out)+1]
			out[len(out)-1] = g
		} else {
			// A nested array with an underestimated member count grows when it
			// carves a larger backing from the same arena instead of appending.
			// Append would allocate and copy a separate heap backing on each
			// spill.
			grown := ctx.newAnyBacking(cap(out) * 2)
			grown = grown[:len(out)+1]
			copy(grown, out)
			grown[len(out)] = g
			out = grown
		}
		p = next
		if p >= total {
			return nil, 0, errAt(sj.CodeIncomplete, int64(it.n))
		}
		if it.byteAt(p) == ']' {
			return ctx.boxSliceAny(out), p + 1, nil
		}
		p++
		if p >= total {
			return nil, 0, errAt(sj.CodeIncomplete, int64(it.n))
		}
	}
}

func decodeGenericObjectAt(
	it *iterator,
	pos int,
	jsonNumbers bool,
	ctx *decodeContext,
) (any, int, error) {
	total := it.count()
	p := pos + 1
	if p >= total {
		return nil, 0, errAt(sj.CodeIncomplete, int64(it.n))
	}
	if it.byteAt(p) == '}' {
		return map[string]any{}, p + 1, nil
	}
	// Buffer the first members on the stack. Typical small objects then skip
	// the separate structural-index count pass that sizes the map.
	var kbuf [16]string
	var vbuf [16]any
	n := 0
	for n < len(kbuf) {
		if it.byteAt(p) != '"' {
			return nil, 0, errAt(sj.CodeSyntax, int64(it.at(p)))
		}
		if ctx.arena == nil && ctx.arenaHint > 0 {
			ctx.arena = make([]byte, 0, ctx.arenaHint)
		}
		var key string
		var err error
		ctx.arena, key, err = it.decodeStringAppendAt(p, ctx.arena)
		if err != nil {
			return nil, 0, err
		}
		vp := p + 3
		if vp >= total {
			return nil, 0, errAt(sj.CodeIncomplete, int64(it.n))
		}
		g, next, err := decodeGenericAt(it, vp, jsonNumbers, ctx)
		if err != nil {
			return nil, 0, err
		}
		kbuf[n] = key
		vbuf[n] = g
		n++
		p = next
		if p >= total {
			return nil, 0, errAt(sj.CodeIncomplete, int64(it.n))
		}
		if it.byteAt(p) == '}' {
			out := make(map[string]any, n)
			for i := range n {
				out[kbuf[i]] = vbuf[i]
			}
			return out, p + 1, nil
		}
		p++
		if p >= total {
			return nil, 0, errAt(sj.CodeIncomplete, int64(it.n))
		}
	}
	// The first 16 members are already in the buffer. Count only the members
	// after them, so big objects do not walk the containers again that the
	// decoder already decoded.
	size := n
	if total, ok := it.containerCountAt(pos); ok {
		size = total
	} else {
		size += it.countObjectMembersExact(p)
	}
	out := make(map[string]any, size)
	for i := range n {
		out[kbuf[i]] = vbuf[i]
	}
	for {
		if it.byteAt(p) != '"' {
			return nil, 0, errAt(sj.CodeSyntax, int64(it.at(p)))
		}
		if ctx.arena == nil && ctx.arenaHint > 0 {
			ctx.arena = make([]byte, 0, ctx.arenaHint)
		}
		var key string
		var err error
		ctx.arena, key, err = it.decodeStringAppendAt(p, ctx.arena)
		if err != nil {
			return nil, 0, err
		}
		vp := p + 3
		if vp >= total {
			return nil, 0, errAt(sj.CodeIncomplete, int64(it.n))
		}
		g, next, err := decodeGenericAt(it, vp, jsonNumbers, ctx)
		if err != nil {
			return nil, 0, err
		}
		out[key] = g
		p = next
		if p >= total {
			return nil, 0, errAt(sj.CodeIncomplete, int64(it.n))
		}
		if it.byteAt(p) == '}' {
			return out, p + 1, nil
		}
		p++
		if p >= total {
			return nil, 0, errAt(sj.CodeIncomplete, int64(it.n))
		}
	}
}

// decodeGenericNumberAt changes the number token at index pos to the Go value
// that an untyped target receives. With jsonNumbers set, it uses
// encoding/json semantics: float64 with overflow errors. Otherwise it uses
// the decode Number kinds.
func decodeGenericNumberAt(
	it *iterator,
	pos int,
	jsonNumbers bool,
	ctx *decodeContext,
) (any, error) {
	b := it.b
	start := it.at(pos)
	n := it.n
	if jsonNumbers {
		if f, ok := parseFloatVal(b, start, n); ok {
			return ctx.boxFloat64(f), nil
		}
		if !validateNumberQuick(unsafe.Pointer(unsafe.SliceData(b)), start, n, b[start]) {
			_, code, off := number.ScanNumberStatus(b, start, n)
			if code != sj.CodeOK {
				return nil, errAt(code, off)
			}
		}
		end := start
		for end < n && !number.NumberTerminators[b[end]] {
			end++
		}
		f, err := strconv.ParseFloat(bytesToStringView(b[start:end]), 64)
		if err != nil {
			return nil, sj.ErrorAt(sj.CodeNumberOutOfRange, -1)
		}
		return ctx.boxFloat64(f), nil
	}
	_, num, err := number.ParseDOMNumber(b, start, n)
	if err != nil {
		return nil, err
	}
	switch num.Kind {
	case number.NumInt64:
		return ctx.boxInt64(num.I64), nil
	case number.NumUint64:
		return ctx.boxUint64(num.U64), nil
	default:
		return ctx.boxFloat64(num.F64), nil
	}
}
