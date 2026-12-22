package ondemand

// C++: include/simdjson/generic/ondemand/deserialize.h and internal/direct_parse.h
// (single-pass structural traversal and fast reflection decoding).

import (
	"bytes"
	"encoding/binary"
	"math"
	"reflect"
	"slices"
	"strings"
	"unsafe"

	"github.com/sleepingeight/sj/internal/sjerr"
)

// valueTypeAt returns the JSON type of the value starting at index pos,
// matching Value.Type.
func (it *iterator) valueTypeAt(pos int) (Type, error) {
	if pos >= it.count() {
		return TypeNull, errAt(sjerr.CodeIncompleteArrayOrObject, int64(it.n))
	}
	switch it.byteAt(pos) {
	case '{':
		return TypeObject, nil
	case '[':
		return TypeArray, nil
	case '"':
		return TypeString, nil
	case 't', 'f':
		return TypeBool, nil
	case 'n':
		return TypeNull, nil
	default:
		return TypeNumber, nil
	}
}

// countArrayAt counts the array elements at index pos, matching
// Array.CountElements.
func (it *iterator) countArrayAt(pos int) (int, error) {
	total := it.count()
	maxDepth := int(it.maxDepth & depthMask)
	p := pos + 1
	n := 0
	for {
		if p >= total {
			return 0, errAt(sjerr.CodeIncompleteArrayOrObject, int64(it.n))
		}
		c := it.byteAt(p)
		if c == ']' {
			return n, nil
		}
		if c == ',' {
			p++
			continue
		}
		if c == '"' {
			if p+1 >= total {
				return 0, errAt(sjerr.CodeUnclosedString, int64(it.n))
			}
			p += 2
			n++
			continue
		}
		if c != '{' && c != '[' {
			p++
			n++
			continue
		}
		depth := 1
		p++
		for uint(p) < uint(total) {
			if depth > maxDepth {
				return 0, it.dead(sjerr.CodeDepth, int64(it.at(p)))
			}
			switch it.byteAt(p) {
			case '"':
				p += 2
			case '{', '[':
				depth++
				p++
			case '}', ']':
				depth--
				p++
				if depth == 0 {
					goto containerDone
				}
			default:
				p++
			}
		}
		return 0, it.dead(sjerr.CodeIncompleteArrayOrObject, int64(it.n))
	containerDone:
		n++
	}
}

// decodeStringAt decodes the string token starting at index pos, matching
// Value.decodeStringToken.
func (it *iterator) decodeStringAt(pos int) (string, error) {
	if pos >= it.count() {
		return "", errAt(sjerr.CodeIncompleteArrayOrObject, int64(it.n))
	}
	if it.byteAt(pos) != '"' {
		return "", staticError(sjerr.CodeIncorrectType)
	}
	if pos+1 >= it.count() {
		return "", errAt(sjerr.CodeUnclosedString, int64(it.n))
	}
	start := it.at(pos)
	end := it.at(pos+1) + 1
	body := it.b[start+1 : end-1]
	if len(body) < 16 {
		if !hasBackslash(body) {
			return string(body), nil
		}
	} else if bytes.IndexByte(body, '\\') < 0 {
		return string(body), nil
	}
	it.scratch = it.scratch[:0]
	out, err := unescapeString(it.b, start, end, it.scratch)
	if err != nil {
		return "", err
	}
	it.scratch = out
	return string(out), nil
}

// bytesToStringView converts a slice to a string without copying. The slice
// backing array must never be modified after the string is created.
func bytesToStringView(b []byte) string {
	if len(b) == 0 {
		return ""
	}
	return unsafe.String(&b[0], len(b))
}

// decodeStringAppendAt appends the decoded string token bytes at index pos to
// dst and returns the updated buffer and a string viewing the appended bytes.
func (it *iterator) decodeStringAppendAt(pos int, dst []byte) ([]byte, string, error) {
	if pos >= it.count() {
		return dst, "", errAt(sjerr.CodeIncompleteArrayOrObject, int64(it.n))
	}
	if it.byteAt(pos) != '"' {
		return dst, "", staticError(sjerr.CodeIncorrectType)
	}
	if pos+1 >= it.count() {
		return dst, "", errAt(sjerr.CodeUnclosedString, int64(it.n))
	}
	start := it.at(pos)
	end := it.at(pos+1) + 1
	bodyStart := start + 1
	bodyLen := end - 1 - bodyStart
	if bodyLen <= 8 {
		if bodyStart+8 <= len(it.b) {
			w := binary.LittleEndian.Uint64(it.b[bodyStart : bodyStart+8])
			if eqMaskBytes(w&lowByteMask[bodyLen], '\\') == 0 {
				base := len(dst)
				if cap(dst)-base >= 8 {
					dst = dst[:base+8]
					binary.LittleEndian.PutUint64(dst[base:base+8], w)
					dst = dst[:base+bodyLen]
				} else {
					dst = append(dst, it.b[bodyStart:bodyStart+bodyLen]...)
				}
				return dst, bytesToStringView(dst[base:]), nil
			}
		} else if !hasBackslash(it.b[bodyStart : bodyStart+bodyLen]) {
			base := len(dst)
			dst = append(dst, it.b[bodyStart:bodyStart+bodyLen]...)
			return dst, bytesToStringView(dst[base:]), nil
		}
	} else if !hasBackslashAt(it.b, bodyStart, bodyLen) {
		base := len(dst)
		dst = append(dst, it.b[bodyStart:bodyStart+bodyLen]...)
		return dst, bytesToStringView(dst[base:]), nil
	}
	base := len(dst)
	out, err := unescapeString(it.b, start, end, dst)
	if err != nil {
		return dst, "", err
	}
	return out, bytesToStringView(out[base:]), nil
}

func (it *iterator) decodeStringBytesAt(pos int) ([]byte, error) {
	if pos >= it.count() {
		return nil, errAt(sjerr.CodeIncompleteArrayOrObject, int64(it.n))
	}
	if it.byteAt(pos) != '"' {
		return nil, staticError(sjerr.CodeIncorrectType)
	}
	if pos+1 >= it.count() {
		return nil, errAt(sjerr.CodeUnclosedString, int64(it.n))
	}
	start := it.at(pos)
	end := it.at(pos+1) + 1
	body := it.b[start+1 : end-1]
	if bytes.IndexByte(body, '\\') < 0 {
		return body, nil
	}
	it.scratch = it.scratch[:0]
	out, err := unescapeString(it.b, start, end, it.scratch)
	if err != nil {
		return nil, err
	}
	it.scratch = out
	return out, nil
}

// stringAt decodes the string value at index pos and returns the next index
// position.
func (it *iterator) stringAt(pos int) (string, int, error) {
	if pos >= it.count() || it.byteAt(pos) != '"' {
		return "", 0, staticError(sjerr.CodeIncorrectType)
	}
	s, err := it.decodeStringAt(pos)
	if err != nil {
		return "", 0, err
	}
	return s, pos + 2, nil
}

// boolAt decodes the bool value at index pos.
func (it *iterator) boolAt(pos int) (bool, int, error) {
	if pos >= it.count() {
		return false, 0, errAt(sjerr.CodeIncompleteArrayOrObject, int64(it.n))
	}
	start := it.at(pos)
	switch it.byteAt(pos) {
	case 't':
		if start+4 > it.n || binary.LittleEndian.Uint32(it.b[start:]) != 0x65757274 {
			return false, 0, staticError(sjerr.CodeIncorrectType)
		}
		if end := start + 4; end < it.n && !isStructuralOrWhitespace(it.b[end]) {
			return false, 0, staticError(sjerr.CodeIncorrectType)
		}
		return true, pos + 1, nil
	case 'f':
		if start+5 > it.n || binary.LittleEndian.Uint32(it.b[start:]) != 0x736c6166 ||
			it.b[start+4] != 'e' {
			return false, 0, staticError(sjerr.CodeIncorrectType)
		}
		if end := start + 5; end < it.n && !isStructuralOrWhitespace(it.b[end]) {
			return false, 0, staticError(sjerr.CodeIncorrectType)
		}
		return false, pos + 1, nil
	}
	return false, 0, staticError(sjerr.CodeIncorrectType)
}

// int64At decodes the integer value at index pos, rejecting floats like
// Value.Int64.
func (it *iterator) int64At(pos int) (int64, int, error) {
	if pos >= it.count() {
		return 0, 0, errAt(sjerr.CodeIncompleteArrayOrObject, int64(it.n))
	}
	c := it.byteAt(pos)
	if c != '-' && (c < '0' || c > '9') {
		return 0, 0, staticError(sjerr.CodeIncorrectType)
	}
	start := it.at(pos)
	if v, ok := parseInt64Fast(it.b, start, it.n); ok {
		return v, pos + 1, nil
	}
	_, num, err := parseDOMNumber(it.b, start, it.n)
	if err != nil {
		if publicCode(err) == sjerr.CodeBigint {
			return 0, 0, errAt(sjerr.CodeNumberOutOfRange, int64(start))
		}
		// Keep exact error precedence for malformed or out-of-range float
		// tokens through the accessor path.
		n, ferr := (Value{it: it, start: pos, depth: it.depth}).Int64()
		return n, 0, ferr
	}
	switch num.Kind {
	case NumInt64:
		return num.I64, pos + 1, nil
	case NumUint64:
		if num.U64 > math.MaxInt64 {
			return 0, 0, staticError(sjerr.CodeIncorrectType)
		}
		return int64(num.U64), pos + 1, nil
	}
	return 0, 0, errAt(sjerr.CodeIncorrectType, int64(start))
}

// uint64At decodes the unsigned integer value at index pos, rejecting floats
// like Value.Uint64.
func (it *iterator) uint64At(pos int) (uint64, int, error) {
	if pos >= it.count() {
		return 0, 0, errAt(sjerr.CodeIncompleteArrayOrObject, int64(it.n))
	}
	c := it.byteAt(pos)
	if c == '-' || c < '0' || c > '9' {
		return 0, 0, staticError(sjerr.CodeIncorrectType)
	}
	start := it.at(pos)
	if v, _, ok := parseUint64EndFast(it.b, start, it.n); ok {
		return v, pos + 1, nil
	}
	_, num, err := parseDOMNumber(it.b, start, it.n)
	if err != nil {
		if publicCode(err) == sjerr.CodeBigint {
			return 0, 0, errAt(sjerr.CodeNumberOutOfRange, int64(start))
		}
		n, ferr := (Value{it: it, start: pos, depth: it.depth}).Uint64()
		return n, 0, ferr
	}
	switch num.Kind {
	case NumUint64:
		return num.U64, pos + 1, nil
	case NumInt64:
		if num.I64 < 0 {
			return 0, 0, staticError(sjerr.CodeIncorrectType)
		}
		return uint64(num.I64), pos + 1, nil
	}
	return 0, 0, errAt(sjerr.CodeIncorrectType, int64(start))
}

// float64At decodes the numeric value at index pos as float64, matching
// Value.Float64.
func (it *iterator) float64At(pos int) (float64, int, error) {
	if pos >= it.count() {
		return 0, 0, errAt(sjerr.CodeIncompleteArrayOrObject, int64(it.n))
	}
	c := it.byteAt(pos)
	if c != '-' && (c < '0' || c > '9') {
		return 0, 0, staticError(sjerr.CodeIncorrectType)
	}
	start := it.at(pos)
	if v, _, ok := parseFloat64EndFast(it.b, start, it.n); ok {
		return v, pos + 1, nil
	}
	_, num, err := parseDOMNumber(it.b, start, it.n)
	if err != nil {
		if publicCode(err) == sjerr.CodeBigint {
			return 0, 0, errAt(sjerr.CodeNumberOutOfRange, int64(start))
		}
		f, ferr := (Value{it: it, start: pos, depth: it.depth}).Float64()
		return f, 0, ferr
	}
	return num.Float64(), pos + 1, nil
}

// decodeContext holds per-call type metadata. Keeping it local avoids
// global mutable state and shared locks. Small decode plans live inline in
// the context so a typical Decode call does not allocate a plan map or a
// heap plan per type.
const (
	decodeInlinePlans  = 2
	decodeInlineFields = 3
)

type decodePlanStore struct {
	plans      [decodeInlinePlans]decodePlan
	planCount  int
	extraPlans []*decodePlan
	// rootOutType caches the last decoded root slice pointer type and its
	// element plan so repeated Decode calls skip reflect.Type traversal and
	// plan lookup.
	rootOutType   reflect.Type
	rootTypeWord  unsafe.Pointer
	rootSliceType reflect.Type
	rootElemPlan  *decodePlan
	rootDirect    bool
}

type decodeContext struct {
	plans     *decodePlanStore
	arena     []byte
	arenaHint int
}

// stringAt decodes a string token into the per-call byte arena. Strings made
// during one Decode call share the arena backing array, so a slice or struct
// with many strings allocates a few growing buffers instead of one allocation
// per string. The arena bytes are never modified after a string views them.
func (c *decodeContext) stringAt(it *iterator, pos int) (string, error) {
	if pos >= it.count() {
		return "", errAt(sjerr.CodeIncompleteArrayOrObject, int64(it.n))
	}
	if it.byteAt(pos) != '"' {
		return "", staticError(sjerr.CodeIncorrectType)
	}
	if c.arena == nil && c.arenaHint > 0 {
		c.arena = make([]byte, 0, c.arenaHint)
	}
	var s string
	var err error
	c.arena, s, err = it.decodeStringAppendAt(pos, c.arena)
	return s, err
}

type decodeFieldPlan struct {
	name     string
	nameLen  int
	nameWord uint64
	index    int
	offset   uintptr
	typ      reflect.Type
	kind     reflect.Kind
	bits     int
	direct   bool
	keySafe  bool
}

type decodePlan struct {
	t            reflect.Type
	size         uintptr
	kind         reflect.Kind
	custom       bool
	isRawString  bool
	isRawMessage bool
	// fields is only allocated when the struct has more than
	// decodeInlineFields exported fields; otherwise inlineFields holds them.
	fields       []decodeFieldPlan
	inlineFields [decodeInlineFields]decodeFieldPlan
	numFields    int
	fieldByName  map[string]int
	allDirect    bool
	hasDirectStr bool
	rawFloatFast bool
	// canonicalDirect marks small direct structs whose fields are all safe
	// short ASCII keys of kind string or float64, so the canonical-order
	// indexed decoder can try its tight loop without failing mid-element.
	canonicalDirect bool
	noPointers      bool
	// smallArrayTypes caches the typed backing-array types used by the
	// direct struct decoder for small root arrays. Caching avoids both the
	// extra reflect.MakeSlice header allocation and repeated ArrayOf lookups.
	smallArrayTypes [decodeSmallSliceArrayMax + 1]reflect.Type
	// combinedSliceArenaTypes caches single-allocation backing types for small
	// direct structs with string fields: an array of elements followed by a
	// pointer-free byte tail that holds the copied string bytes. The GC pointer
	// map for the combined allocation covers only the element array.
	combinedSliceArenaTypes [decodeSmallSliceArrayMax + 1]reflect.Type
}

func (p *decodePlan) planFields() []decodeFieldPlan {
	if p.fields != nil {
		return p.fields
	}
	return p.inlineFields[:p.numFields]
}

// planFor returns a handle to the cached plan for t. Returning an index rather
// than a pointer into the store keeps the decode context on the caller's stack
// when the caller uses the plan locally.
func (s *decodePlanStore) planFor(t reflect.Type) int {
	for i := 0; i < s.planCount; i++ {
		if s.plans[i].t == t {
			return i
		}
	}
	for i, p := range s.extraPlans {
		if p.t == t {
			return len(s.plans) + i
		}
	}
	if s.planCount < len(s.plans) {
		id := s.planCount
		s.planCount++
		buildDecodePlan(&s.plans[id], t)
		return id
	}
	extra := new(decodePlan)
	buildDecodePlan(extra, t)
	s.extraPlans = append(s.extraPlans, extra)
	return len(s.plans) + len(s.extraPlans) - 1
}

func (c *decodeContext) planFor(t reflect.Type) int {
	return c.plans.planFor(t)
}

func typeHasPointers(t reflect.Type) bool {
	switch t.Kind() {
	case reflect.Bool, reflect.Int, reflect.Int8, reflect.Int16, reflect.Int32, reflect.Int64,
		reflect.Uint, reflect.Uint8, reflect.Uint16, reflect.Uint32,
		reflect.Uint64, reflect.Uintptr, reflect.Float32, reflect.Float64:
		return false
	case reflect.Array:
		return t.Len() > 0 && typeHasPointers(t.Elem())
	case reflect.Struct:
		for field := range t.Fields() {
			if typeHasPointers(field.Type) {
				return true
			}
		}
		return false
	}
	return true
}

func buildDecodePlan(p *decodePlan, t reflect.Type) {
	*p = decodePlan{
		t:            t,
		size:         t.Size(),
		kind:         t.Kind(),
		isRawString:  t == rawStringType,
		isRawMessage: t == rawMsgType,
		noPointers:   !typeHasPointers(t),
	}
	if t.PkgPath() != "" && reflect.PointerTo(t).Implements(unmarshalerTy) {
		p.custom = true
	}
	if p.kind != reflect.Struct {
		return
	}
	p.allDirect = true
	for i := 0; i < t.NumField(); i++ {
		f := t.Field(i)
		if f.PkgPath != "" {
			continue
		}
		name := f.Name
		if tag, ok := f.Tag.Lookup("json"); ok {
			if tag == "-" {
				continue
			}
			if n, _, _ := strings.Cut(tag, ","); n != "" {
				name = n
			}
		}
		fp := decodeFieldPlan{
			name:    name,
			nameLen: len(name),
			index:   i,
			offset:  f.Offset,
			typ:     f.Type,
			kind:    f.Type.Kind(),
		}
		if fp.nameLen > 0 && fp.nameLen <= 8 {
			var nw uint64
			safe := true
			for k := 0; k < fp.nameLen; k++ {
				c := name[k]
				nw |= uint64(c) << (8 * uint(k))
				if c < 0x20 || c >= 0x80 || c == '"' || c == '\\' {
					safe = false
				}
			}
			fp.nameWord = nw
			fp.keySafe = safe
		}
		switch fp.kind {
		case reflect.Int, reflect.Int8, reflect.Int16, reflect.Int32, reflect.Int64,
			reflect.Uint, reflect.Uint8, reflect.Uint16, reflect.Uint32,
			reflect.Uint64, reflect.Uintptr, reflect.Float32, reflect.Float64:
			fp.bits = f.Type.Bits()
		}
		fieldCustom := f.Type.PkgPath() != "" && reflect.PointerTo(f.Type).Implements(unmarshalerTy)
		switch fp.kind {
		case reflect.Bool, reflect.String, reflect.Float64,
			reflect.Int, reflect.Int8, reflect.Int16, reflect.Int32, reflect.Int64,
			reflect.Uint, reflect.Uint8, reflect.Uint16, reflect.Uint32,
			reflect.Uint64, reflect.Uintptr:
			fp.direct = !fieldCustom
		}
		if !fp.direct {
			p.allDirect = false
		}
		if fp.direct && fp.kind == reflect.String {
			p.hasDirectStr = true
		}
		if p.numFields < len(p.inlineFields) {
			p.inlineFields[p.numFields] = fp
		} else {
			if p.fields == nil {
				p.fields = make([]decodeFieldPlan, 0, t.NumField())
				p.fields = append(p.fields, p.inlineFields[:]...)
			}
			p.fields = append(p.fields, fp)
		}
		p.numFields++
	}
	if p.numFields > 8 {
		p.fieldByName = make(map[string]int, p.numFields)
		for i, f := range p.planFields() {
			p.fieldByName[f.name] = i
		}
	}
	if p.allDirect && p.numFields > 0 && p.numFields <= 8 {
		p.rawFloatFast = true
		p.canonicalDirect = true
		for _, f := range p.planFields() {
			if !f.keySafe {
				p.rawFloatFast = false
				p.canonicalDirect = false
				break
			}
			if f.kind != reflect.Float64 {
				p.rawFloatFast = false
			}
			if f.kind != reflect.Float64 && f.kind != reflect.String {
				p.canonicalDirect = false
			}
		}
	}
}

func (c *decodeContext) planAt(id int) *decodePlan {
	s := c.plans
	if id < len(s.plans) {
		return &s.plans[id]
	}
	return s.extraPlans[id-len(s.plans)]
}

func (it *iterator) decodePlanStore() *decodePlanStore {
	if it.decodeCache == nil {
		it.decodeCache = new(decodePlanStore)
	}
	return it.decodeCache
}

func equalStringBytes(s string, b []byte) bool {
	if len(s) != len(b) {
		return false
	}
	for i := range b {
		if s[i] != b[i] {
			return false
		}
	}
	return true
}

// parseInt64Fast parses a plain JSON integer token whose bytes remain in
// bounds. It rejects anything unusual so the caller can use the full parser
// for exact error results.
func parseInt64Fast(b []byte, start, n int) (int64, bool) {
	v, _, ok := parseInt64EndFast(b, start, n)
	return v, ok
}

func parseInt64EndFast(b []byte, start, n int) (int64, int, bool) {
	j := start
	neg := false
	if b[j] == '-' {
		neg = true
		j++
	}
	if j >= n {
		return 0, 0, false
	}
	var mag uint64
	c := b[j]
	switch {
	case c == '0':

		j++
		if j < n && b[j] >= '0' && b[j] <= '9' {
			return 0, 0, false
		}
	case c >= '1' && c <= '9':

		digits := 0
		for j < n {
			d := b[j]
			if d < '0' || d > '9' {
				break
			}
			if digits >= 19 {
				return 0, 0, false
			}
			mag = mag*10 + uint64(d-'0')
			digits++
			j++
		}
	default:

		return 0, 0, false
	}
	if j < n && !numberTerminators[b[j]] {
		return 0, 0, false
	}
	if neg {
		if mag > 1<<63 {
			return 0, 0, false
		}
		if mag == 1<<63 {
			return math.MinInt64, j, true
		}
		return -int64(mag), j, true
	}
	if mag > math.MaxInt64 {
		return 0, 0, false
	}
	return int64(mag), j, true
}

// parseFloat64Fast parses a finite decimal token (optional fraction, no
// exponent) on Clinger's exact fast path. Any other token returns false so
// the full parser handles it with exact rounding and errors.
func parseFloat64Fast(b []byte, start, n int) (float64, bool) {
	v, _, ok := parseFloat64EndFast(b, start, n)
	return v, ok
}

func parseFloat64EndFast(b []byte, start, n int) (float64, int, bool) {
	if f, next, ok := parseFloat3x2(b, start, n); ok {
		return f, next, true
	}
	j := start
	neg := false
	if b[j] == '-' {
		neg = true
		j++
	}
	if j >= n {
		return 0, 0, false
	}
	var w uint64
	c := b[j]
	switch {
	case c == '0':

		j++
		if j < n && b[j] >= '0' && b[j] <= '9' {
			return 0, 0, false
		}
		if j >= n || b[j] != '.' {
			return parseFloat64EndSlow(b, start, n)
		}
	case c >= '1' && c <= '9':

		digits := 0
		for j < n {
			d := b[j] - '0'
			if d > 9 {
				break
			}
			if digits >= 15 {
				return parseFloat64EndSlow(b, start, n)
			}
			w = w*10 + uint64(d)
			digits++
			j++
		}
		if j >= n || b[j] != '.' {
			return parseFloat64EndSlow(b, start, n)
		}
	default:

		return 0, 0, false
	}
	j++
	if j >= n || b[j] < '0' || b[j] > '9' {
		return 0, 0, false
	}
	frac := 0
	const maxW = uint64(1<<53 - 1)
	for j < n {
		d := b[j] - '0'
		if d > 9 {
			break
		}
		frac++
		if frac > 22 {
			return 0, 0, false
		}
		if w > maxW/10 {
			return parseFloat64EndSlow(b, start, n)
		}
		w = w*10 + uint64(d)
		if w > maxW {
			return parseFloat64EndSlow(b, start, n)
		}
		j++
	}
	if j < n && !numberTerminators[b[j]] {
		return 0, 0, false
	}
	if w == 0 {
		if neg {
			return math.Copysign(0, -1), j, true
		}
		return 0, j, true
	}
	f := float64(w) / powerOfTen[frac]
	if neg {
		f = -f
	}
	return f, j, true
}

func parseFloat64EndSlow(b []byte, start, n int) (float64, int, bool) {
	j := start
	neg := false
	if b[j] == '-' {
		neg = true
		j++
	}
	if j >= n {
		return 0, 0, false
	}
	var w uint64
	sig := 0
	c := b[j]
	switch {
	case c == '0':

		j++
		if j < n && b[j] >= '0' && b[j] <= '9' {
			return 0, 0, false
		}
	case c >= '1' && c <= '9':

		for j < n {
			d := b[j]
			if d < '0' || d > '9' {
				break
			}
			if sig >= 16 {
				return 0, 0, false
			}
			w = w*10 + uint64(d-'0')
			sig++
			j++
		}
		if w > 1<<53-1 {
			return 0, 0, false
		}
	default:

		return 0, 0, false
	}
	if j < n && b[j] == '.' {
		j++
		fracStart := j
		frac := 0
		for j < n {
			d := b[j]
			if d < '0' || d > '9' {
				break
			}
			frac++
			if frac > 22 {
				return 0, 0, false
			}
			if w != 0 || d != '0' {
				if sig >= 16 {
					return 0, 0, false
				}
				w = w*10 + uint64(d-'0')
				sig++
				if w > 1<<53-1 {
					return 0, 0, false
				}
			}
			j++
		}
		if j == fracStart {
			return 0, 0, false
		}
		if j < n && !numberTerminators[b[j]] {
			return 0, 0, false
		}
		if w == 0 {
			if neg {
				return math.Copysign(0, -1), j, true
			}
			return 0, j, true
		}
		f := float64(w) / powerOfTen[frac]
		if neg {
			f = -f
		}
		return f, j, true
	}
	if j < n && !numberTerminators[b[j]] {
		return 0, 0, false
	}
	if w == 0 {
		return 0, j, true
	}
	f := float64(w)
	if neg {
		f = -f
	}
	return f, j, true
}

func hasBackslash(b []byte) bool {
	return slices.Contains(b, byte('\\'))
}

func overflowIntBits(n int64, bits int) bool {
	if bits >= 64 {
		return false
	}
	limit := int64(1) << (bits - 1)
	return n < -limit || n > limit-1
}

func overflowUintBits(n uint64, bits int) bool {
	if bits >= 64 {
		return false
	}
	return n >= uint64(1)<<bits
}

// decodeValueAt decodes the value at index pos into rv and returns the index
// position just past the value. The traversal visits each structural index
// once, avoiding a separate skip pass for container elements.
func decodeValueAt(it *iterator, pos int, rv reflect.Value, ctx *decodeContext) (int, error) {
	it.pos = pos
	plan := ctx.planAt(ctx.planFor(rv.Type()))
	if plan.custom && rv.CanAddr() {
		if u, ok := reflect.TypeAssert[JSONValueUnmarshaler](rv.Addr()); ok {
			if err := u.UnmarshalJSONValue(Value{it: it, start: pos, depth: it.depth}); err != nil {
				return 0, err
			}
			return skipIndexAt(it, pos)
		}
	}
	if plan.isRawString {
		raw, err := (Value{it: it, start: pos, depth: it.depth}).Raw()
		if err != nil {
			return 0, err
		}
		rv.SetBytes([]byte(raw))
		return skipIndexAt(it, pos)
	}
	if plan.isRawMessage {
		raw, err := (Value{it: it, start: pos, depth: it.depth}).RawJSON()
		if err != nil {
			return 0, err
		}
		rv.SetBytes(raw)
		return skipIndexAt(it, pos)
	}
	t, err := it.valueTypeAt(pos)
	if err != nil {
		return 0, err
	}
	if t == TypeNull {
		rv.SetZero()
		return pos + 1, nil
	}
	switch plan.kind {
	case reflect.Pointer:
		pv := reflect.New(rv.Type().Elem())
		next, err := decodeValueAt(it, pos, pv.Elem(), ctx)
		if err != nil {
			return 0, err
		}
		*(*unsafe.Pointer)(rv.Addr().UnsafePointer()) = pv.UnsafePointer()
		return next, nil
	case reflect.Interface:
		g, err := decodeGeneric(Value{it: it, start: pos, depth: it.depth})
		if err != nil {
			return 0, err
		}
		switch {
		case rv.Type().NumMethod() == 0:
			if g == nil {
				*(*any)(rv.Addr().UnsafePointer()) = nil
			} else {
				*(*any)(rv.Addr().UnsafePointer()) = g
			}
		case g == nil:
			rv.SetZero()
		case reflect.TypeOf(g).AssignableTo(rv.Type()):
			setDecodeNonEmptyInterface(rv, g)
		default:
			return 0, staticError(sjerr.CodeIncorrectType)
		}
		return skipIndexAt(it, pos)
	case reflect.String:
		s, err := ctx.stringAt(it, pos)
		if err != nil {
			return 0, err
		}
		rv.SetString(s)
		return pos + 2, nil
	case reflect.Bool:
		b, next, err := it.boolAt(pos)
		if err != nil {
			return 0, err
		}
		rv.SetBool(b)
		return next, nil
	case reflect.Int, reflect.Int8, reflect.Int16, reflect.Int32, reflect.Int64:
		n, next, err := it.int64At(pos)
		if err != nil {
			return 0, err
		}
		if rv.OverflowInt(n) {
			return 0, staticError(sjerr.CodeNumberOutOfRange)
		}
		rv.SetInt(n)
		return next, nil
	case reflect.Uint,
		reflect.Uint8,
		reflect.Uint16,
		reflect.Uint32,
		reflect.Uint64,
		reflect.Uintptr:
		n, next, err := it.uint64At(pos)
		if err != nil {
			return 0, err
		}
		if rv.OverflowUint(n) {
			return 0, staticError(sjerr.CodeNumberOutOfRange)
		}
		rv.SetUint(n)
		return next, nil
	case reflect.Float32, reflect.Float64:
		f, next, err := it.float64At(pos)
		if err != nil {
			return 0, err
		}
		if rv.OverflowFloat(f) {
			return 0, staticError(sjerr.CodeNumberOutOfRange)
		}
		rv.SetFloat(f)
		return next, nil
	case reflect.Slice:
		if rv.Type().Elem().Kind() == reflect.Uint8 {
			s, next, err := it.stringAt(pos)
			if err != nil {
				return 0, err
			}
			rv.SetBytes([]byte(s))
			return next, nil
		}
		return decodeSliceAt(it, pos, rv, ctx)
	case reflect.Map:
		if rv.Type().Key().Kind() != reflect.String {
			return 0, staticError(sjerr.CodeIncorrectType)
		}
		return decodeMapAt(it, pos, rv, ctx)
	case reflect.Struct:
		return decodeStructAt(it, pos, rv, ctx)
	}
	return 0, staticError(sjerr.CodeIncorrectType)
}

func skipIndexAt(it *iterator, pos int) (int, error) {
	return (Value{it: it}).skipValue(pos)
}

func arrayNextValuePos(it *iterator, p *int) (bool, error) {
	count := it.count()
	if *p >= count {
		return false, errAt(sjerr.CodeIncompleteArrayOrObject, int64(it.n))
	}
	if it.byteAt(*p) == ']' {
		return false, nil
	}
	if it.byteAt(*p) == ',' {
		*p++
		if *p < count && it.byteAt(*p) == ']' {
			return false, nil
		}
	}
	if *p >= count {
		return false, errAt(sjerr.CodeIncompleteArrayOrObject, int64(it.n))
	}
	return true, nil
}

func decodeSliceAt(it *iterator, pos int, rv reflect.Value, ctx *decodeContext) (int, error) {
	if pos >= it.count() || it.byteAt(pos) != '[' {
		return 0, staticError(sjerr.CodeIncorrectType)
	}
	if pos+1 >= it.count() {
		return 0, errAt(sjerr.CodeIncompleteArrayOrObject, int64(it.n))
	}
	elemType := rv.Type().Elem()
	elemPlan := ctx.planAt(ctx.planFor(elemType))
	directStruct := elemPlan.kind == reflect.Struct && !elemPlan.custom && !elemPlan.isRawString &&
		!elemPlan.isRawMessage
	if directStruct && pos == 0 {
		sliceType := rv.Type()
		hdr := (*decodeSliceHeader)(rv.Addr().UnsafePointer())
		if elemPlan.allDirect && !elemPlan.hasDirectStr {
			if elemPlan.rawFloatFast && it.n > 32 {
				if decodeDirectFloatStructArrayRaw(it, pos, sliceType, elemPlan, hdr) {
					return it.idxLen, nil
				}
			} else if decodeDirectStructArrayRaw(it, pos, sliceType, elemPlan, hdr) {
				return it.idxLen, nil
			}
		}
		return decodeDirectStructSlice(it, pos, sliceType, elemPlan, hdr, ctx)
	}
	count, err := it.countArrayAt(pos)
	if err != nil {
		return 0, err
	}
	totalSize := elemPlan.size
	var sliceBase unsafe.Pointer
	if directStruct {
		sliceBase = allocDecodeSliceBacking(rv.Type(), elemPlan, count)
		p := pos + 1
		i := 0
		for {
			ok, err := arrayNextValuePos(it, &p)
			if err != nil {
				return 0, err
			}
			if !ok {
				break
			}
			if i >= count {
				return 0, errAt(sjerr.CodeTape, int64(it.at(p)))
			}
			if it.byteAt(p) == 'n' {
				p++
				i++
				continue
			}
			elemBase := unsafe.Add(sliceBase, uintptr(i)*totalSize)
			next, err := decodeStructPtrAt(it, p, elemBase, elemPlan, ctx)
			if err != nil {
				setDecodeSliceHeader(rv, sliceBase, i, i)
				return 0, err
			}
			p = next
			i++
		}
		if i != count {
			return 0, errAt(sjerr.CodeTape, int64(it.at(p)))
		}
		setDecodeSliceHeader(rv, sliceBase, count, count)
		return p + 1, nil
	}
	// C++ deserializes into the existing container: elements append to a
	// non-empty slice, and elements decoded before an error stay there.
	oldLen := rv.Len()
	out := rv
	need := oldLen + count
	switch {
	case need == 0:
		out = reflect.MakeSlice(rv.Type(), 0, 0)
	case need <= rv.Cap():
		out = rv.Slice(0, need)
	default:
		out = reflect.MakeSlice(rv.Type(), need, max(need, 2*rv.Cap()))
		reflect.Copy(out, rv)
	}
	p := pos + 1
	i := 0
	for {
		ok, err := arrayNextValuePos(it, &p)
		if err != nil {
			rv.Set(out.Slice(0, oldLen+i))
			return 0, err
		}
		if !ok {
			break
		}
		if i >= count {
			rv.Set(out.Slice(0, oldLen+i))
			return 0, errAt(sjerr.CodeTape, int64(it.at(p)))
		}
		next, err := decodeValueAt(it, p, out.Index(oldLen+i), ctx)
		if err != nil {
			rv.Set(out.Slice(0, oldLen+i))
			return 0, err
		}
		p = next
		i++
	}
	if i != count {
		rv.Set(out.Slice(0, oldLen+i))
		return 0, errAt(sjerr.CodeTape, int64(it.at(p)))
	}
	rv.Set(out)
	return p + 1, nil
}

func decodeMapAt(it *iterator, pos int, rv reflect.Value, ctx *decodeContext) (int, error) {
	if pos >= it.count() || it.byteAt(pos) != '{' {
		return 0, staticError(sjerr.CodeIncorrectType)
	}
	if pos+1 >= it.count() {
		return 0, errAt(sjerr.CodeIncompleteArrayOrObject, int64(it.n))
	}
	out := reflect.MakeMapWithSize(rv.Type(), 8)
	elem := reflect.New(rv.Type().Elem()).Elem()
	keyType := rv.Type().Key()
	keyIsString := keyType == reflect.TypeFor[string]()
	p := pos + 1
	for {
		keyStart, valPos, more, err := objectNextFieldPos(it, &p)
		if err != nil {
			rv.Set(out)
			return 0, err
		}
		if !more {
			rv.Set(out)
			return p + 1, nil
		}
		keyBytes, err := it.decodeStringBytesAt(keyStart)
		if err != nil {
			rv.Set(out)
			return 0, err
		}
		key := string(keyBytes)
		elem.SetZero()
		next, err := decodeValueAt(it, valPos, elem, ctx)
		if err != nil {
			rv.Set(out)
			return 0, err
		}
		kv := reflect.ValueOf(key)
		if !keyIsString {
			kv = kv.Convert(keyType)
		}
		out.SetMapIndex(kv, elem)
		p = next
	}
}

// objectNextFieldPos advances through object member indexes, matching the
// Object.Next cursor checks. It returns the key index position and value
// index position.
func objectNextFieldPos(it *iterator, p *int) (int, int, bool, error) {
	count := it.count()
	if *p >= count {
		return -1, -1, false, errAt(sjerr.CodeIncompleteArrayOrObject, int64(it.n))
	}
	if it.byteAt(*p) == '}' {
		return -1, -1, false, nil
	}
	if it.byteAt(*p) == ',' {
		*p++
		if *p < count && it.byteAt(*p) == '}' {
			return -1, -1, false, nil
		}
	}
	if *p >= count || it.byteAt(*p) != '"' {
		return -1, -1, false, errAt(sjerr.CodeTape, int64(it.at(*p)))
	}
	if *p+1 >= count {
		return -1, -1, false, errAt(sjerr.CodeIncompleteArrayOrObject, int64(it.n))
	}
	keyPos := *p
	valPos := *p + 3
	if *p+2 >= count || valPos >= count {
		return -1, -1, false, errAt(sjerr.CodeIncompleteArrayOrObject, int64(it.n))
	}
	if it.byteAt(*p+2) != ':' {
		return -1, -1, false, errAt(sjerr.CodeTape, int64(it.at(*p)))
	}
	return keyPos, valPos, true, nil
}

func decodeStructAt(it *iterator, pos int, rv reflect.Value, ctx *decodeContext) (int, error) {
	plan := ctx.planAt(ctx.planFor(rv.Type()))
	return decodeStructPtrAt(it, pos, rv.Addr().UnsafePointer(), plan, ctx)
}

// setDecodeNonEmptyInterface converts g to the target non-empty interface
// type in a temporary slot and copies the two interface words. Keeping the
// reflect.Value.Set call on the temporary slot prevents the caller's target
// from escaping to the heap.
func setDecodeNonEmptyInterface(rv reflect.Value, g any) {
	tmp := reflect.New(rv.Type()).Elem()
	tmp.Set(reflect.ValueOf(g))
	src := (*[2]unsafe.Pointer)(tmp.Addr().UnsafePointer())
	dst := (*[2]unsafe.Pointer)(rv.Addr().UnsafePointer())
	dst[0] = src[0]
	dst[1] = src[1]
}

func decodeStructPtrAt(
	it *iterator,
	pos int,
	base unsafe.Pointer,
	plan *decodePlan,
	ctx *decodeContext,
) (int, error) {
	b := it.b
	total := it.count()
	n := it.n
	fields := plan.planFields()
	if pos >= total || it.byteAt(pos) != '{' {
		return 0, staticError(sjerr.CodeIncorrectType)
	}
	if pos+1 >= total {
		return 0, errAt(sjerr.CodeIncompleteArrayOrObject, int64(n))
	}
	p := pos + 1
	for {
		if p >= total {
			return 0, errAt(sjerr.CodeIncompleteArrayOrObject, int64(n))
		}
		if it.byteAt(p) == '}' {
			return p + 1, nil
		}
		if it.byteAt(p) == ',' {
			p++
			if p < total && it.byteAt(p) == '}' {
				return p + 1, nil
			}
		}
		if p >= total || it.byteAt(p) != '"' {
			return 0, errAt(sjerr.CodeTape, int64(it.at(p)))
		}
		keyPos := p
		valPos := p + 3
		if valPos >= total {
			return 0, errAt(sjerr.CodeIncompleteArrayOrObject, int64(n))
		}
		if it.byteAt(p+2) != ':' {
			return 0, errAt(sjerr.CodeTape, int64(it.at(p)))
		}
		rawStart := it.at(keyPos) + 1
		rawEnd := it.at(keyPos + 1)
		keyLen := rawEnd - rawStart
		field := -1
		if len(fields) <= 8 && keyLen <= 8 && rawStart+8 <= len(b) {
			w := binary.LittleEndian.Uint64(b[rawStart:rawStart+8]) & lowByteMask[keyLen]
			for fi := range fields {
				if fields[fi].nameLen == keyLen && fields[fi].nameWord == w {
					field = fi
					break
				}
			}
		} else {
			keyBytes := b[rawStart:rawEnd]
			if len(fields) <= 8 {
				for fi := range fields {
					if equalStringBytes(fields[fi].name, keyBytes) {
						field = fi
						break
					}
				}
			} else if fi, ok := plan.fieldByName[string(keyBytes)]; ok {
				field = fi
			}
		}
		if field < 0 {
			keyBytes := b[rawStart:rawEnd]
			if hasBackslash(keyBytes) {
				var err error
				keyBytes, err = it.decodeStringBytesAt(keyPos)
				if err != nil {
					return 0, err
				}
				if len(fields) <= 8 {
					for fi := range fields {
						if equalStringBytes(fields[fi].name, keyBytes) {
							field = fi
							break
						}
					}
				} else if fi, ok := plan.fieldByName[string(keyBytes)]; ok {
					field = fi
				}
			}
		}
		if field < 0 {
			next, err := skipIndexAt(it, valPos)
			if err != nil {
				return 0, err
			}
			p = next
			continue
		}
		fp := &fields[field]
		if fp.direct {
			valStart := it.at(valPos)
			c := b[valStart]
			dst := unsafe.Add(base, fp.offset)
			if c == 'n' {
				zeroDirectField(dst, fp)
				p = valPos + 1
				continue
			}
			switch fp.kind {
			case reflect.Float64:
				if c == '-' || (c >= '0' && c <= '9') {
					if valStart+8 <= len(b) {
						w := binary.LittleEndian.Uint64(b[valStart : valStart+8])
						if f, _, ok := parseFloatWordSmall(w); ok {
							*(*float64)(dst) = f
							p = valPos + 1
							continue
						}
					}
					if f, _, ok := parseFloat3x2(b, valStart, n); ok {
						*(*float64)(dst) = f
						p = valPos + 1
						continue
					}
					if f, ok := parseFloat64Fast(b, valStart, n); ok {
						*(*float64)(dst) = f
						p = valPos + 1
						continue
					}
				}
			case reflect.String:
				if c == '"' {
					if valPos+1 < total {
						open := it.at(valPos)
						closing := it.at(valPos + 1)
						bodyStart := open + 1
						bodyLen := closing - bodyStart
						if bodyLen >= 0 && bodyLen <= 32 && bodyStart+bodyLen+8 <= len(b) {
							if ctx.arena == nil && ctx.arenaHint > 0 {
								ctx.arena = make([]byte, 0, ctx.arenaHint)
							}
							base := len(ctx.arena)
							if cap(ctx.arena)-base >= bodyLen+8 {
								buf := ctx.arena[:base+bodyLen+8]
								hasBs := false
								for off := 0; off < bodyLen; off += 8 {
									w := binary.LittleEndian.Uint64(
										b[bodyStart+off : bodyStart+off+8],
									)
									mask := ^uint64(0)
									if rem := bodyLen - off; rem < 8 {
										mask = lowByteMask[rem]
									}
									if eqMaskBytes(w&mask, '\\') != 0 {
										hasBs = true
										break
									}
									binary.LittleEndian.PutUint64(buf[base+off:base+off+8], w)
								}
								if !hasBs {
									ctx.arena = buf[:base+bodyLen]
									*(*string)(dst) = bytesToStringView(ctx.arena[base:])
									p = valPos + 2
									continue
								}
							}
						}
					}
					s, err := ctx.stringAt(it, valPos)
					if err != nil {
						return 0, err
					}
					*(*string)(dst) = s
					p = valPos + 2
					continue
				}
			case reflect.Bool:
				if c == 't' || c == 'f' {
					bv, next, err := it.boolAt(valPos)
					if err != nil {
						return 0, err
					}
					*(*bool)(dst) = bv
					p = next
					continue
				}
			case reflect.Int, reflect.Int8, reflect.Int16, reflect.Int32, reflect.Int64:
				if c == '-' || (c >= '0' && c <= '9') {
					if v, ok := parseInt64Fast(b, valStart, n); ok && !overflowIntBits(v, fp.bits) {
						setDirectInt(dst, fp.bits, v)
						p = valPos + 1
						continue
					}
				}
			}
			next, err := decodeDirectFieldAt(it, valPos, base, fp)
			if err != nil {
				return 0, err
			}
			p = next
			continue
		}
		fieldVal := reflect.NewAt(fp.typ, unsafe.Add(base, fp.offset)).Elem()
		next, err := decodeValueAt(it, valPos, fieldVal, ctx)
		if err != nil {
			return 0, err
		}
		p = next
	}
}

func zeroDirectField(dst unsafe.Pointer, fp *decodeFieldPlan) {
	switch fp.kind {
	case reflect.Bool:
		*(*bool)(dst) = false
	case reflect.String:
		*(*string)(dst) = ""
	case reflect.Float64:
		*(*float64)(dst) = 0
	case reflect.Int, reflect.Int8, reflect.Int16, reflect.Int32, reflect.Int64:
		setDirectInt(dst, fp.bits, 0)
	case reflect.Uint,
		reflect.Uint8,
		reflect.Uint16,
		reflect.Uint32,
		reflect.Uint64,
		reflect.Uintptr:
		setDirectUint(dst, fp.bits, 0)
	}
}

func setDirectInt(dst unsafe.Pointer, bits int, n int64) {
	switch bits {
	case 8:
		*(*int8)(dst) = int8(n)
	case 16:
		*(*int16)(dst) = int16(n)
	case 32:
		*(*int32)(dst) = int32(n)
	default:
		*(*int64)(dst) = n
	}
}

func setDirectUint(dst unsafe.Pointer, bits int, n uint64) {
	switch bits {
	case 8:
		*(*uint8)(dst) = uint8(n)
	case 16:
		*(*uint16)(dst) = uint16(n)
	case 32:
		*(*uint32)(dst) = uint32(n)
	default:
		*(*uint64)(dst) = n
	}
}

func decodeDirectFieldAt(
	it *iterator,
	valPos int,
	base unsafe.Pointer,
	fp *decodeFieldPlan,
) (int, error) {
	if valPos >= it.count() {
		return 0, errAt(sjerr.CodeIncompleteArrayOrObject, int64(it.n))
	}
	dst := unsafe.Add(base, fp.offset)
	if it.byteAt(valPos) == 'n' {
		zeroDirectField(dst, fp)
		return valPos + 1, nil
	}
	switch fp.kind {
	case reflect.Bool:
		b, next, err := it.boolAt(valPos)
		if err != nil {
			return 0, err
		}
		*(*bool)(dst) = b
		return next, nil
	case reflect.String:
		s, next, err := it.stringAt(valPos)
		if err != nil {
			return 0, err
		}
		*(*string)(dst) = s
		return next, nil
	case reflect.Float64:
		f, next, err := it.float64At(valPos)
		if err != nil {
			return 0, err
		}
		*(*float64)(dst) = f
		return next, nil
	case reflect.Int, reflect.Int8, reflect.Int16, reflect.Int32, reflect.Int64:
		n, next, err := it.int64At(valPos)
		if err != nil {
			return 0, err
		}
		if overflowIntBits(n, fp.bits) {
			return 0, staticError(sjerr.CodeNumberOutOfRange)
		}
		setDirectInt(dst, fp.bits, n)
		return next, nil
	case reflect.Uint,
		reflect.Uint8,
		reflect.Uint16,
		reflect.Uint32,
		reflect.Uint64,
		reflect.Uintptr:
		n, next, err := it.uint64At(valPos)
		if err != nil {
			return 0, err
		}
		if overflowUintBits(n, fp.bits) {
			return 0, staticError(sjerr.CodeNumberOutOfRange)
		}
		setDirectUint(dst, fp.bits, n)
		return next, nil
	}
	return 0, staticError(sjerr.CodeIncorrectType)
}

func int64ElemAt(it *iterator, pos int) (int64, int, error) {
	t, err := it.valueTypeAt(pos)
	if err != nil {
		return 0, 0, err
	}
	if t == TypeNull {
		return 0, pos + 1, nil
	}
	return it.int64At(pos)
}

func uint64ElemAt(it *iterator, pos int) (uint64, int, error) {
	t, err := it.valueTypeAt(pos)
	if err != nil {
		return 0, 0, err
	}
	if t == TypeNull {
		return 0, pos + 1, nil
	}
	return it.uint64At(pos)
}

func float64ElemAt(it *iterator, pos int) (float64, int, error) {
	t, err := it.valueTypeAt(pos)
	if err != nil {
		return 0, 0, err
	}
	if t == TypeNull {
		return 0, pos + 1, nil
	}
	return it.float64At(pos)
}

func boolElemAt(it *iterator, pos int) (bool, int, error) {
	t, err := it.valueTypeAt(pos)
	if err != nil {
		return false, 0, err
	}
	if t == TypeNull {
		return false, pos + 1, nil
	}
	return it.boolAt(pos)
}

func stringElemAt(it *iterator, pos int) (string, int, error) {
	t, err := it.valueTypeAt(pos)
	if err != nil {
		return "", 0, err
	}
	if t == TypeNull {
		return "", pos + 1, nil
	}
	return it.stringAt(pos)
}

func decodeBoolInto(v Value, dst *bool) error {
	if v.start == 0 {
		switch v.it.scalarKind {
		case scalarTrue:
			*dst = true
			return nil
		case scalarFalse:
			*dst = false
			return nil
		}
	}
	b, _, err := boolElemAt(v.it, v.start)
	if err != nil {
		return err
	}
	*dst = b
	return nil
}

func decodeStringInto(v Value, dst *string) error {
	it := v.it
	pos := v.start
	if pos >= it.count() {
		return errAt(sjerr.CodeIncompleteArrayOrObject, int64(it.n))
	}
	if it.byteAt(pos) == 'n' {
		*dst = ""
		return nil
	}
	if it.byteAt(pos) != '"' {
		return staticError(sjerr.CodeIncorrectType)
	}
	if pos+1 >= it.count() {
		return errAt(sjerr.CodeUnclosedString, int64(it.n))
	}
	start := it.at(pos)
	end := it.at(pos+1) + 1
	bodyStart := start + 1
	bodyLen := end - 1 - bodyStart
	body := it.b[bodyStart : bodyStart+bodyLen]
	if bodyLen <= 16 && bodyStart+8 <= len(it.b) {
		hasSlash := false
		if bodyLen <= 8 {
			w := binary.LittleEndian.Uint64(it.b[bodyStart : bodyStart+8])
			hasSlash = eqMaskBytes(w&lowByteMask[bodyLen], '\\') != 0
		} else {
			w0 := binary.LittleEndian.Uint64(it.b[bodyStart : bodyStart+8])
			w1 := binary.LittleEndian.Uint64(it.b[bodyStart+8 : bodyStart+16])
			hasSlash = eqMaskBytes(w0, '\\') != 0 ||
				eqMaskBytes(w1&lowByteMask[bodyLen-8], '\\') != 0
		}
		if !hasSlash {
			*dst = string(body)
			return nil
		}
	} else if bytes.IndexByte(body, '\\') < 0 {
		*dst = string(body)
		return nil
	}
	it.scratch = it.scratch[:0]
	out, err := unescapeString(it.b, start, end, it.scratch)
	if err != nil {
		return err
	}
	it.scratch = out
	*dst = string(out)
	return nil
}

func decodeIntInto(v Value, dst *int64, bits int) error {
	if v.start == 0 && v.it.scalarKind == scalarInt64 {
		n := int64(v.it.scalarVal)
		if !overflowIntBits(n, bits) {
			*dst = n
			return nil
		}
	}
	n, _, err := int64ElemAt(v.it, v.start)
	if err != nil {
		return err
	}
	if overflowIntBits(n, bits) {
		return staticError(sjerr.CodeNumberOutOfRange)
	}
	*dst = n
	return nil
}

func decodeUintInto(v Value, dst *uint64, bits int) error {
	if v.start == 0 {
		switch v.it.scalarKind {
		case scalarUint64:
			n := v.it.scalarVal
			if !overflowUintBits(n, bits) {
				*dst = n
				return nil
			}
		case scalarInt64:
			if n := int64(v.it.scalarVal); n >= 0 {
				u := uint64(n)
				if !overflowUintBits(u, bits) {
					*dst = u
					return nil
				}
			}
		}
	}
	n, _, err := uint64ElemAt(v.it, v.start)
	if err != nil {
		return err
	}
	if overflowUintBits(n, bits) {
		return staticError(sjerr.CodeNumberOutOfRange)
	}
	*dst = n
	return nil
}

func decodeFloatInto(v Value, dst *float64) error {
	if v.start == 0 {
		switch v.it.scalarKind {
		case scalarFloat64:
			*dst = math.Float64frombits(v.it.scalarVal)
			return nil
		case scalarInt64:
			*dst = float64(int64(v.it.scalarVal))
			return nil
		case scalarUint64:
			*dst = float64(v.it.scalarVal)
			return nil
		}
	}
	f, _, err := float64ElemAt(v.it, v.start)
	if err != nil {
		return err
	}
	*dst = f
	return nil
}

func decodeInt64ArrayAt(it *iterator, pos int) ([]int64, int, error) {
	if pos >= it.count() || it.byteAt(pos) != '[' {
		return nil, 0, staticError(sjerr.CodeIncorrectType)
	}
	if pos+1 >= it.count() {
		return nil, 0, errAt(sjerr.CodeIncompleteArrayOrObject, int64(it.n))
	}
	count, err := it.countArrayAt(pos)
	if err != nil {
		return nil, 0, err
	}
	out := make([]int64, count)
	b := it.b
	total := it.count()
	n := it.n
	p := pos + 1
	first := true
	for i := range count {
		if !first {
			// After a scalar value the next index entry is a comma or close.
			if p >= total {
				return nil, 0, errAt(sjerr.CodeIncompleteArrayOrObject, int64(n))
			}
			if it.byteAt(p) != ',' {
				return nil, 0, errAt(sjerr.CodeTape, int64(it.at(p)))
			}
			p++
		}
		first = false
		if p >= total {
			return nil, 0, errAt(sjerr.CodeIncompleteArrayOrObject, int64(n))
		}
		if it.byteAt(p) == ']' {
			return nil, 0, errAt(sjerr.CodeTape, int64(it.at(p)))
		}
		start := it.at(p)
		c := b[start]
		if c == 'n' {
			out[i] = 0
			p++
			continue
		}
		if c == '-' || (c >= '0' && c <= '9') {
			if v, ok := parseInt64Fast(b, start, n); ok {
				out[i] = v
				p++
				continue
			}
		}
		v, next, err := int64ElemAt(it, p)
		if err != nil {
			return nil, 0, err
		}
		out[i] = v
		p = next
	}
	ok, err := arrayNextValuePos(it, &p)
	if err != nil {
		return nil, 0, err
	}
	if ok {
		return nil, 0, errAt(sjerr.CodeTape, int64(it.at(p)))
	}
	return out, p + 1, nil
}

func decodeInt64SliceInto(v Value, dst *[]int64) error {
	if v.start == 0 {
		if out, derr, ok := directParseInt64Array(v.it.b[:v.it.n]); ok {
			if derr != nil {
				return derr
			}
			*dst = out
			return nil
		}
	}
	t, err := v.it.valueTypeAt(v.start)
	if err != nil {
		return err
	}
	if t == TypeNull {
		*dst = nil
		return nil
	}
	out, _, err := decodeInt64ArrayAt(v.it, v.start)
	if err != nil {
		return err
	}
	*dst = out
	return nil
}

func decodeFloat64ArrayAt(it *iterator, pos int) ([]float64, int, error) {
	if pos >= it.count() || it.byteAt(pos) != '[' {
		return nil, 0, staticError(sjerr.CodeIncorrectType)
	}
	if pos+1 >= it.count() {
		return nil, 0, errAt(sjerr.CodeIncompleteArrayOrObject, int64(it.n))
	}
	count, err := it.countArrayAt(pos)
	if err != nil {
		return nil, 0, err
	}
	out := make([]float64, count)
	b := it.b
	total := it.count()
	n := it.n
	p := pos + 1
	first := true
	for i := range count {
		if !first {
			if p >= total {
				return nil, 0, errAt(sjerr.CodeIncompleteArrayOrObject, int64(n))
			}
			if it.byteAt(p) == ',' {
				p++
			}
		}
		first = false
		if p >= total {
			return nil, 0, errAt(sjerr.CodeIncompleteArrayOrObject, int64(n))
		}
		if it.byteAt(p) == ']' {
			return nil, 0, errAt(sjerr.CodeTape, int64(it.at(p)))
		}
		start := it.at(p)
		c := b[start]
		if c == 'n' {
			out[i] = 0
			p++
			continue
		}
		if c == '-' || (c >= '0' && c <= '9') {
			if f, ok := parseFloat64Fast(b, start, n); ok {
				out[i] = f
				p++
				continue
			}
		}
		f, next, err := float64ElemAt(it, p)
		if err != nil {
			return nil, 0, err
		}
		out[i] = f
		p = next
	}
	ok, err := arrayNextValuePos(it, &p)
	if err != nil {
		return nil, 0, err
	}
	if ok {
		return nil, 0, errAt(sjerr.CodeTape, int64(it.at(p)))
	}
	return out, p + 1, nil
}

func decodeFloat64SliceInto(v Value, dst *[]float64) error {
	if v.start == 0 {
		if out, derr, ok := directParseFloat64Array(v.it.b[:v.it.n]); ok {
			if derr != nil {
				return derr
			}
			*dst = out
			return nil
		}
	}
	t, err := v.it.valueTypeAt(v.start)
	if err != nil {
		return err
	}
	if t == TypeNull {
		*dst = nil
		return nil
	}
	out, _, err := decodeFloat64ArrayAt(v.it, v.start)
	if err != nil {
		return err
	}
	*dst = out
	return nil
}

// decodeStringArrayRootFast decodes a root flat string array from the
// structural index. It uses the fixed index layout (two quote offsets and a
// separator per element) to size the output without a count pass, copies
// unescaped bodies into one exact-sized arena, and checks only the backslash
// mask per string. Any shape mismatch returns ok false so the general path
// preserves exact errors.
func decodeStringArrayRootFast(it *iterator, pos int) ([]string, int, bool) {
	b := it.b
	idx := it.idx
	idxBase := it.base
	total := it.count()
	if pos != 0 || total < 2 || b[idx[pos]-idxBase] != '[' {
		return nil, 0, false
	}
	rem := total - 1
	if rem == 1 {
		if b[idx[1]-idxBase] != ']' {
			return nil, 0, false
		}
		return make([]string, 0), pos + 2, true
	}
	if rem <= 0 || rem%3 != 0 {
		return nil, 0, false
	}
	count := rem / 3
	out := make([]string, count)
	arenaCap := it.n - (3*count + 1)
	arenaCap = max(arenaCap, 0)
	noSlash := false
	if arenaCap > count*16 {
		noSlash = bytes.IndexByte(b[:it.n], '\\') < 0
	}
	arena := make([]byte, 0, arenaCap+8)
	ap := unsafe.Pointer(unsafe.SliceData(arena))
	p := 1
	for i := range count {
		if p >= total {
			return nil, 0, false
		}
		open := int(idx[p] - idxBase)
		if open < 0 || open >= len(b) || b[open] != '"' {
			return nil, 0, false
		}
		if p+1 >= total {
			return nil, 0, false
		}
		closing := int(idx[p+1] - idxBase)
		if closing <= open || closing >= len(b) || b[closing] != '"' {
			return nil, 0, false
		}
		base := len(arena)
		bodyStart := open + 1
		bodyLen := closing - bodyStart
		switch {
		case bodyLen <= 8:

			if bodyStart+8 > len(b) {
				return nil, 0, false
			}
			w := binary.LittleEndian.Uint64(b[bodyStart : bodyStart+8])
			if !noSlash && eqMaskBytes(w&lowByteMask[bodyLen], '\\') != 0 {
				var err error
				arena, err = unescapeString(b, open, closing+1, arena)
				if err != nil {
					return nil, 0, false
				}
				ap = unsafe.Pointer(unsafe.SliceData(arena))
			} else {
				arena = arena[:base+8]
				binary.LittleEndian.PutUint64(arena[base:base+8], w)
				arena = arena[:base+bodyLen]
			}
		case noSlash || !hasBackslashAt(b, bodyStart, bodyLen):

			arena = append(arena, b[bodyStart:closing]...)
			ap = unsafe.Pointer(unsafe.SliceData(arena))
		default:

			var err error
			arena, err = unescapeString(b, open, closing+1, arena)
			if err != nil {
				return nil, 0, false
			}
			ap = unsafe.Pointer(unsafe.SliceData(arena))
		}
		decodedLen := len(arena) - base
		if decodedLen == 0 {
			out[i] = ""
		} else {
			out[i] = unsafe.String((*byte)(unsafe.Add(ap, uintptr(base))), decodedLen)
		}
		p += 2
		if i+1 < count {
			if p >= total || b[idx[p]-idxBase] != ',' {
				return nil, 0, false
			}
			p++
		} else {
			if p >= total {
				return nil, 0, false
			}
			c := b[idx[p]-idxBase]
			if c == ']' {
				return out, p + 1, true
			}
			if c == ',' && p+1 < total && b[idx[p+1]-idxBase] == ']' {
				return out, p + 2, true
			}
			return nil, 0, false
		}
	}
	return out, p + 1, true
}

func decodeStringArrayAt(it *iterator, pos int) ([]string, int, error) {
	if pos >= it.count() || it.byteAt(pos) != '[' {
		return nil, 0, staticError(sjerr.CodeIncorrectType)
	}
	if pos+1 >= it.count() {
		return nil, 0, errAt(sjerr.CodeIncompleteArrayOrObject, int64(it.n))
	}
	if pos == 0 {
		if out, end, ok := decodeStringArrayRootFast(it, pos); ok {
			return out, end, nil
		}
	}
	count, err := it.countArrayAt(pos)
	if err != nil {
		return nil, 0, err
	}
	out := make([]string, count)
	b := it.b
	total := it.count()
	n := it.n
	p := pos + 1
	partial := func(i int) []string { return out[:i] }
	first := true
	arenaHint := count * 8
	if arenaHint <= 0 {
		arenaHint = 0
	} else if arenaHint > it.n {
		arenaHint = it.n
	}
	arena := make([]byte, 0, arenaHint)
	for i := range count {
		if !first {
			if p >= total {
				return partial(i), 0, errAt(sjerr.CodeIncompleteArrayOrObject, int64(n))
			}
			if it.byteAt(p) == ',' {
				p++
			}
		}
		first = false
		if p >= total {
			return partial(i), 0, errAt(sjerr.CodeIncompleteArrayOrObject, int64(n))
		}
		if it.byteAt(p) == ']' {
			return partial(i), 0, errAt(sjerr.CodeTape, int64(it.at(p)))
		}
		bytePos := it.at(p)
		c := b[bytePos]
		if c == 'n' {
			out[i] = ""
			p++
			continue
		}
		if c == '"' {
			var s string
			var err error
			arena, s, err = it.decodeStringAppendAt(p, arena)
			if err != nil {
				return partial(i), 0, err
			}
			out[i] = s
			p += 2
			continue
		}
		s, next, err := stringElemAt(it, p)
		if err != nil {
			return partial(i), 0, err
		}
		out[i] = s
		p = next
	}
	ok, err := arrayNextValuePos(it, &p)
	if err != nil {
		return partial(count), 0, err
	}
	if ok {
		return partial(count), 0, errAt(sjerr.CodeTape, int64(it.at(p)))
	}
	return out, p + 1, nil
}

func decodeStringSliceInto(v Value, dst *[]string) error {
	if v.start == 0 {
		if out, end, ok := decodeStringArrayRootFast(v.it, v.start); ok {
			_ = end
			*dst = out
			return nil
		}
	}
	t, err := v.it.valueTypeAt(v.start)
	if err != nil {
		return err
	}
	if t == TypeNull {
		*dst = nil
		return nil
	}
	out, _, err := decodeStringArrayAt(v.it, v.start)
	*dst = out
	return err
}

func decodeInt64MatrixArrayAt(it *iterator, pos int) ([][]int64, int, error) {
	if pos >= it.count() || it.byteAt(pos) != '[' {
		return nil, 0, staticError(sjerr.CodeIncorrectType)
	}
	if pos+1 >= it.count() {
		return nil, 0, errAt(sjerr.CodeIncompleteArrayOrObject, int64(it.n))
	}
	count, err := it.countArrayAt(pos)
	if err != nil {
		return nil, 0, err
	}
	out := make([][]int64, count)
	p := pos + 1
	for i := range count {
		ok, err := arrayNextValuePos(it, &p)
		if err != nil {
			return nil, 0, err
		}
		if !ok {
			return nil, 0, errAt(sjerr.CodeTape, int64(it.at(p)))
		}
		t, err := it.valueTypeAt(p)
		if err != nil {
			return nil, 0, err
		}
		if t == TypeNull {
			out[i] = nil
			p++
			continue
		}
		row, next, err := decodeInt64ArrayAt(it, p)
		if err != nil {
			return nil, 0, err
		}
		out[i] = row
		p = next
	}
	ok, err := arrayNextValuePos(it, &p)
	if err != nil {
		return nil, 0, err
	}
	if ok {
		return nil, 0, errAt(sjerr.CodeTape, int64(it.at(p)))
	}
	return out, p + 1, nil
}

func decodeInt64MatrixInto(v Value, dst *[][]int64) error {
	if v.start == 0 {
		if out, ok := directParseInt64Matrix(v.it.b[:v.it.n]); ok {
			*dst = out
			return nil
		}
	}
	t, err := v.it.valueTypeAt(v.start)
	if err != nil {
		return err
	}
	if t == TypeNull {
		*dst = nil
		return nil
	}
	out, _, err := decodeInt64MatrixArrayAt(v.it, v.start)
	if err != nil {
		return err
	}
	*dst = out
	return nil
}

const (
	stringBytePlain     = 1
	stringByteQuote     = 2
	stringByteBackslash = 3
	stringByteHigh      = 4
)

// stringByteClass classifies a byte inside a JSON string body: plain ASCII,
// quote, backslash, non-ASCII, or control (zero, rejected separately).
var stringByteClass = func() (t [256]byte) {
	for i := range 256 {
		switch {
		case i < 0x20:
			t[i] = 0
		case i == '"':
			t[i] = stringByteQuote
		case i == '\\':
			t[i] = stringByteBackslash
		case i >= 0x80:
			t[i] = stringByteHigh
		default:
			t[i] = stringBytePlain
		}
	}
	return t
}()
