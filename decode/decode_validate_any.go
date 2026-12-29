package decode

// Validating generic decode for *any targets.
//
// An interface target consumes every token itself. The walk below therefore
// checks the JSON grammar while it builds the value. It checks container
// delimiters, exact literals, nesting depth, and a single root value with no
// trailing content. The same helpers that the generic decoder uses validate
// numbers and string escapes. Any failure discards the partial value and
// reports false. UnmarshalJSON then uses the pre-pass path, which reports the
// same error and leaves *out unchanged. On success, the code assigns the new
// value and skips the pre-pass.

type anyValidateState struct {
	ctx      decodeContext
	maxDepth int
	// arena is the current string bytes chunk. Strings copied into earlier
	// chunks stay valid because the code never reallocates a chunk.
	arena    []byte
	arenaCap int
}

// validateLiteralAt checks the atom at index pos against kind and against the
// delimiter that must follow it. It matches validateSyntaxWalkMode.
func validateLiteralAt(it *iterator, pos int, kind uint8) bool {
	off := it.at(pos)
	k, length := atomKindAt(it.b, off, it.n)
	if k != kind {
		return false
	}
	if end := off + length; end < it.n && !isJSONSpaceOrDelimiter(it.b[end]) {
		return false
	}
	return true
}

// growArena drops the current string chunk and allocates a larger one. The
// strings that already point into the replaced chunk keep it alive.
func (s *anyValidateState) growArena(it *iterator, need, avail int) {
	chunk := s.arenaCap
	if chunk == 0 {
		if it.n <= anyArenaSingleChunk {
			// All strings of a small document fit in one chunk that the code sizes
			// from the whole input. String-heavy small documents then pay a single
			// allocation and not a geometric series of chunks.
			chunk = it.n
		} else {
			chunk = max(min(it.n/32, 65536), 64)
		}
	}
	next := min(chunk*2, 65536)
	if chunk < need {
		chunk = need
	}
	// The remaining strings to decode can never exceed the input bytes left.
	// A cap on the chunk at that size keeps the last growth from an overshoot
	// on string-heavy documents.
	if avail > 0 && chunk > avail {
		chunk = max(avail, need)
	}
	s.arenaCap = next
	s.arena = make([]byte, 0, chunk)
}

// stringAt decodes and validates the string at index pos into the per-call
// string arena. It sizes the arena chunk before it appends. A large body
// therefore never reallocates a chunk that existing strings point into.
func (s *anyValidateState) stringAt(it *iterator, pos int) (string, bool) {
	if pos+1 >= it.count() || it.byteAt(pos) != '"' || it.byteAt(pos+1) != '"' {
		return "", false
	}
	start := it.at(pos)
	closeOff := it.at(pos + 1)
	if start >= closeOff || closeOff >= it.n {
		return "", false
	}
	if need := closeOff - start + 8; cap(s.arena)-len(s.arena) < need {
		s.growArena(it, need, it.n-start)
	}
	arena, str, err := it.decodeStringAppendRange(start, closeOff+1, s.arena)
	if err != nil {
		return "", false
	}
	s.arena = arena
	return str, true
}

// value decodes the value whose first structural index is pos. depth is the
// container nesting depth at which the value lives. Containers count one
// more.
func (s *anyValidateState) value(it *iterator, pos, depth int) (any, int, bool) {
	total := it.count()
	if pos >= total {
		return nil, 0, false
	}
	switch it.byteAt(pos) {
	case 'n':
		if !validateLiteralAt(it, pos, scalarNull) {
			return nil, 0, false
		}
		return nil, pos + 1, true
	case 't':
		if !validateLiteralAt(it, pos, scalarTrue) {
			return nil, 0, false
		}
		return true, pos + 1, true
	case 'f':
		if !validateLiteralAt(it, pos, scalarFalse) {
			return nil, 0, false
		}
		return false, pos + 1, true
	case '"':
		str, ok := s.stringAt(it, pos)
		if !ok {
			return nil, 0, false
		}
		return s.ctx.boxString(str), pos + 2, true
	case '[':
		return s.arrayAt(it, pos, depth+1)
	case '{':
		return s.objectAt(it, pos, depth+1)
	default:
		g, err := decodeGenericNumberAt(it, pos, true, &s.ctx)
		if err != nil {
			return nil, 0, false
		}
		return g, pos + 1, true
	}
}

func (s *anyValidateState) arrayAt(it *iterator, pos, depth int) (any, int, bool) {
	if depth > s.maxDepth {
		return nil, 0, false
	}
	total := it.count()
	p := pos + 1
	if p >= total {
		return nil, 0, false
	}
	if it.byteAt(p) == ']' {
		return emptyAnySliceValue, p + 1, true
	}
	n, flat := it.countFlatArrayFast(pos)
	if !flat {
		n, _ = it.countArrayHint(pos, 32)
	}
	ctx := &s.ctx
	out := ctx.newAnyBacking(n)
	for {
		// Inline the scalar dispatch, as decodeGenericArrayAt does. Flat arrays
		// then stay a tight parse loop.
		var g any
		var next int
		switch it.byteAt(p) {
		case '"':
			str, ok := s.stringAt(it, p)
			if !ok {
				return nil, 0, false
			}
			g = ctx.boxString(str)
			next = p + 2
		case '{':
			var ok bool
			g, next, ok = s.objectAt(it, p, depth+1)
			if !ok {
				return nil, 0, false
			}
		case '[':
			var ok bool
			g, next, ok = s.arrayAt(it, p, depth+1)
			if !ok {
				return nil, 0, false
			}
		case 'n':
			if !validateLiteralAt(it, p, scalarNull) {
				return nil, 0, false
			}
			next = p + 1
		case 't':
			if !validateLiteralAt(it, p, scalarTrue) {
				return nil, 0, false
			}
			g, next = true, p+1
		case 'f':
			if !validateLiteralAt(it, p, scalarFalse) {
				return nil, 0, false
			}
			g, next = false, p+1
		default:
			var err error
			g, err = decodeGenericNumberAt(it, p, true, ctx)
			if err != nil {
				return nil, 0, false
			}
			next = p + 1
		}
		if len(out) < cap(out) {
			out = out[:len(out)+1]
			out[len(out)-1] = g
		} else {
			grown := ctx.newAnyBacking(cap(out) * 2)
			grown = grown[:len(out)+1]
			copy(grown, out)
			grown[len(out)] = g
			out = grown
		}
		p = next
		if p >= total {
			return nil, 0, false
		}
		c := it.byteAt(p)
		if c == ']' {
			return ctx.boxSliceAny(out), p + 1, true
		}
		if c != ',' {
			return nil, 0, false
		}
		p++
		if p >= total {
			return nil, 0, false
		}
	}
}

func (s *anyValidateState) objectAt(it *iterator, pos, depth int) (any, int, bool) {
	if depth > s.maxDepth {
		return nil, 0, false
	}
	total := it.count()
	p := pos + 1
	if p >= total {
		return nil, 0, false
	}
	if it.byteAt(p) == '}' {
		return map[string]any{}, p + 1, true
	}
	var kbuf [16]string
	var vbuf [16]any
	n := 0
	for n < len(kbuf) {
		if it.byteAt(p) != '"' {
			return nil, 0, false
		}
		key, ok := s.stringAt(it, p)
		if !ok {
			return nil, 0, false
		}
		if p+2 >= total || it.byteAt(p+2) != ':' {
			return nil, 0, false
		}
		vp := p + 3
		if vp >= total {
			return nil, 0, false
		}
		g, next, ok := s.value(it, vp, depth)
		if !ok {
			return nil, 0, false
		}
		kbuf[n] = key
		vbuf[n] = g
		n++
		p = next
		if p >= total {
			return nil, 0, false
		}
		switch it.byteAt(p) {
		case '}':
			out := make(map[string]any, n)
			for i := range n {
				out[kbuf[i]] = vbuf[i]
			}
			return out, p + 1, true
		case ',':
			p++
			if p >= total {
				return nil, 0, false
			}
		default:
			return nil, 0, false
		}
	}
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
			return nil, 0, false
		}
		key, ok := s.stringAt(it, p)
		if !ok {
			return nil, 0, false
		}
		if p+2 >= total || it.byteAt(p+2) != ':' {
			return nil, 0, false
		}
		vp := p + 3
		if vp >= total {
			return nil, 0, false
		}
		g, next, ok := s.value(it, vp, depth)
		if !ok {
			return nil, 0, false
		}
		out[key] = g
		p = next
		if p >= total {
			return nil, 0, false
		}
		switch it.byteAt(p) {
		case '}':
			return out, p + 1, true
		case ',':
			p++
			if p >= total {
				return nil, 0, false
			}
		default:
			return nil, 0, false
		}
	}
}

// tryDecodeRootAnyValidating decodes the whole document into a new generic
// value when out is a non-nil *any. It returns true only after it validates
// the grammar and decodes every token. Any failure leaves *out unchanged and
// the caller runs the pre-pass path for the exact error.
func tryDecodeRootAnyValidating(v jsonValue, out any) bool {
	target, ok := out.(*any)
	if !ok || target == nil || v.start != 0 || v.it == nil {
		return false
	}
	if *target != nil {
		// An interface value that already holds a pointer receives the decoded
		// value through that pointer. The reflect path applies that rule.
		return false
	}
	it := v.it
	total := it.count()
	if total == 0 {
		return false
	}
	st := anyValidateState{
		ctx: decodeContext{
			jsonNumbers: true,
			arenaHint:   decodeArenaHint(it.n),
		},
		maxDepth: int(it.maxDepth & depthMask),
	}
	it.buildMetaOnCount = true
	val, next, ok := st.value(it, 0, 0)
	if !ok || next != total {
		return false
	}
	*target = val
	return true
}
