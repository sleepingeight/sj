package decode

// Optimistic single-pass typed decoder.
//
// The canonical pipeline scans the document into a structural index, walks
// the index for grammar validation, and then decodes from the index. For
// plain struct and struct-slice targets this file instead decodes directly
// from the input bytes in one pass: it checks grammar, literals, number
// grammar, escape syntax, nesting depth, UTF-8, and trailing content as it
// consumes tokens.
//
// Any malformed token, unsupported type, or unexpected shape returns false.
// The target is never changed unless the whole document decoded cleanly.
// The caller then runs the canonical pipeline from scratch, so every error
// keeps the exact type, message, offset, and precedence of the canonical
// decoder. The optimistic path therefore only has to match the canonical
// success results bit for bit.

import (
	"encoding/binary"
	"encoding/json"
	"math/bits"
	"reflect"
	"strconv"
	"unicode/utf8"
	"unsafe"

	sjstrings "github.com/sleepingeight/sj/internal/strings"
	"github.com/sleepingeight/sj/internal/structfields"
	sjutf8 "github.com/sleepingeight/sj/internal/utf8"
)

// Optimistic root kinds.
const (
	optimisticRootNone uint8 = iota
	optimisticRootStruct
	optimisticRootSlice
	optimisticRootAny
	optimisticRootMap
)

var optimisticStringType = reflect.TypeFor[string]()

func optimisticScalarKindOK(kind reflect.Kind) bool {
	switch kind {
	case reflect.Bool, reflect.String, reflect.Float64,
		reflect.Int, reflect.Int8, reflect.Int16, reflect.Int32, reflect.Int64,
		reflect.Uint, reflect.Uint8, reflect.Uint16, reflect.Uint32,
		reflect.Uint64, reflect.Uintptr:
		return true
	}
	return false
}

// optimisticPlainNoPlan reports whether values of type t decode with no
// custom hook, raw type, json.Number, or text unmarshaler involved. It avoids
// the plan cache so that plan construction can call it freely.
func optimisticPlainNoPlan(t reflect.Type) bool {
	if t == stdNumberType || t == rawStringType || t == rawMsgType {
		return false
	}
	if t.Kind() == reflect.Interface || t.Kind() == reflect.Map ||
		t.Kind() == reflect.Func || t.Kind() == reflect.Chan ||
		t.Kind() == reflect.UnsafePointer {
		return false
	}
	if t.PkgPath() != "" && reflect.PointerTo(t).Implements(unmarshalJSONTy) {
		return false
	}
	if t.Implements(unmarshalJSONTy) || t.Implements(textUnmarshalerTy) {
		return false
	}
	pt := reflect.PointerTo(t)
	return !pt.Implements(unmarshalJSONTy) && !pt.Implements(textUnmarshalerTy)
}

// optimisticContainerType reports whether t is a struct the optimistic decoder
// can walk field by field (no promoted or contradictory fields).
func optimisticContainerType(t reflect.Type, seen map[reflect.Type]bool) bool {
	if t.Kind() != reflect.Struct || !optimisticPlainNoPlan(t) {
		return false
	}
	if seen[t] {
		return true
	}
	seen[t] = true
	for _, f := range structfields.Collect(t) {
		if len(f.Index) < 2 {
			continue
		}
		// A promoted field that must allocate a nil pointer to an unexported
		// embedded struct is an error in encoding/json; leave those structs
		// to the canonical decoder.
		ft := t
		for i, idx := range f.Index {
			sf := ft.Field(idx)
			if i < len(f.Index)-1 && sf.Type.Kind() == reflect.Pointer && !sf.IsExported() {
				return false
			}
			ft = sf.Type
			for ft.Kind() == reflect.Pointer {
				ft = ft.Elem()
			}
		}
	}
	return true
}

// optimisticSliceElemOK reports whether slice elements of type elem decode
// directly in decodeSlice.
func optimisticSliceElemOK(elem reflect.Type, seen map[reflect.Type]bool) bool {
	if elem.Kind() == reflect.Interface {
		return elem.NumMethod() == 0
	}
	if !optimisticPlainNoPlan(elem) {
		return false
	}
	switch elem.Kind() {
	case reflect.Struct:
		return optimisticContainerType(elem, seen)
	case reflect.Pointer:
		e2 := elem.Elem()
		if !optimisticPlainNoPlan(e2) {
			return false
		}
		if e2.Kind() == reflect.Struct {
			return optimisticContainerType(e2, seen)
		}
		return optimisticScalarKindOK(e2.Kind()) && e2.Kind() != reflect.Bool
	case reflect.Array:
		return optimisticArrayOK(elem, seen)
	case reflect.Slice:
		if elem.Elem().Kind() == reflect.Uint8 {
			return false
		}
		return optimisticScalarOrArrayOK(elem.Elem(), seen)
	default:
		return optimisticScalarKindOK(elem.Kind())
	}
}

// optimisticScalarOrArrayOK reports whether t is a scalar, a fixed-size array
// of allowed elements, or a slice of allowed elements.
func optimisticScalarOrArrayOK(t reflect.Type, seen map[reflect.Type]bool) bool {
	if !optimisticPlainNoPlan(t) {
		return false
	}
	switch t.Kind() {
	case reflect.Array:
		return optimisticArrayOK(t, seen)
	case reflect.Slice:
		if t.Elem().Kind() == reflect.Uint8 {
			return false
		}
		return optimisticScalarOrArrayOK(t.Elem(), seen)
	default:
		return optimisticScalarKindOK(t.Kind())
	}
}

// optimisticArrayOK reports whether values of array type t decode directly in
// decodeArray. Only arrays of scalars, nested arrays, and slices of allowed
// elements qualify.
func optimisticArrayOK(t reflect.Type, seen map[reflect.Type]bool) bool {
	if t.Kind() != reflect.Array || t.Len() == 0 || seen[t] {
		return false
	}
	if !optimisticPlainNoPlan(t) {
		return false
	}
	seen[t] = true
	return optimisticScalarOrArrayOK(t.Elem(), seen)
}

// optimisticFieldMode computes once, during plan build, how the optimistic
// decoder handles a field: direct, direct hook, raw message, quoted wrapper, or
// full canonical delegation on the raw span.
func optimisticFieldMode(fp *decodeFieldPlan) obFieldMode {
	if fp.quoted {
		return obModeQuoted
	}
	if fp.typ == rawMsgType {
		return obModeRawMessage
	}
	if fp.hook {
		if fp.kind == reflect.Pointer {
			return obModeHookPtr
		}
		return obModeHook
	}
	seen := map[reflect.Type]bool{}
	switch fp.kind {
	case reflect.Bool, reflect.String, reflect.Float64,
		reflect.Int, reflect.Int8, reflect.Int16, reflect.Int32, reflect.Int64,
		reflect.Uint, reflect.Uint8, reflect.Uint16, reflect.Uint32,
		reflect.Uint64, reflect.Uintptr:
		if !fp.direct || !optimisticPlainNoPlan(fp.typ) {
			return obModeDelegate
		}
		return obModeDirect
	case reflect.Struct:
		if !optimisticPlainNoPlan(fp.typ) || !optimisticContainerType(fp.typ, seen) {
			return obModeDelegate
		}
		return obModeDirect
	case reflect.Pointer:
		elem := fp.typ.Elem()
		if !optimisticPlainNoPlan(fp.typ) {
			return obModeDelegate
		}
		if elem.Kind() == reflect.Struct {
			if !optimisticContainerType(elem, seen) {
				return obModeDelegate
			}
			return obModeDirect
		}
		if optimisticScalarKindOK(elem.Kind()) {
			return obModeDirect
		}
		return obModeDelegate
	case reflect.Slice:
		elem := fp.typ.Elem()
		if !optimisticPlainNoPlan(fp.typ) {
			return obModeDelegate
		}
		if elem.Kind() == reflect.Uint8 {
			return obModeDelegate
		}
		if elem.Kind() == reflect.Slice || elem.Kind() == reflect.Array {
			if optimisticScalarOrArrayOK(elem, seen) {
				return obModeDirect
			}
			return obModeDelegate
		}
		if optimisticSliceElemOK(elem, seen) {
			return obModeDirect
		}
		return obModeDelegate
	case reflect.Array:
		if optimisticArrayOK(fp.typ, seen) {
			return obModeDirect
		}
		return obModeDelegate
	case reflect.Map:
		if optimisticMapTypeOK(fp.typ, seen) {
			return obModeDirect
		}
		return obModeDelegate
	case reflect.Interface:
		if fp.emptyInterface {
			return obModeDirect
		}
		return obModeDelegate
	}
	return obModeDelegate
}

// optimisticMapTypeOK reports whether the optimistic decoder decodes a map of
// type t directly. Only maps with plain string keys and directly decodable
// values qualify.
func optimisticMapTypeOK(t reflect.Type, seen map[reflect.Type]bool) bool {
	if t.Kind() != reflect.Map {
		return false
	}
	switch mapKeyKindOf(t.Key()) {
	case mapKeyString:
		if t.Key() != optimisticStringType {
			return false
		}
	case mapKeyInt, mapKeyUint:
	default:
		return false
	}
	if seen[t] {
		return true
	}
	seen[t] = true
	return optimisticMapElemOK(t.Elem(), seen)
}

func optimisticMapElemOK(elem reflect.Type, seen map[reflect.Type]bool) bool {
	if elem.Kind() == reflect.Interface {
		return elem.NumMethod() == 0
	}
	if !optimisticPlainNoPlan(elem) {
		return false
	}
	switch elem.Kind() {
	case reflect.Bool, reflect.String, reflect.Float64,
		reflect.Int, reflect.Int8, reflect.Int16, reflect.Int32, reflect.Int64,
		reflect.Uint, reflect.Uint8, reflect.Uint16, reflect.Uint32,
		reflect.Uint64, reflect.Uintptr:
		return true
	case reflect.Struct:
		return optimisticContainerType(elem, seen)
	case reflect.Pointer:
		e2 := elem.Elem()
		if !optimisticPlainNoPlan(e2) {
			return false
		}
		if e2.Kind() == reflect.Struct {
			return optimisticContainerType(e2, seen)
		}
		return optimisticScalarKindOK(e2.Kind())
	case reflect.Map:
		return optimisticMapTypeOK(elem, seen)
	case reflect.Interface:
		return elem.NumMethod() == 0
	case reflect.Slice:
		et := elem.Elem()
		if et.Kind() == reflect.Uint8 {
			return false
		}
		if et.Kind() == reflect.Slice || et.Kind() == reflect.Array {
			return optimisticScalarOrArrayOK(et, seen)
		}
		return optimisticSliceElemOK(et, seen)
	case reflect.Array:
		return optimisticArrayOK(elem, seen)
	}
	return false
}

// optimisticAllStrings reports whether t is a flat struct whose every field is
// a plain string. The canonical direct decoder already handles those with a
// single arena, so routing them here only adds overhead.
func optimisticAllStrings(t reflect.Type) bool {
	fields := planTemplateFor(t).planFields()
	if len(fields) == 0 {
		return false
	}
	for i := range fields {
		if fields[i].kind != reflect.String {
			return false
		}
	}
	return true
}

// obCursor is the byte cursor of the optimistic decoder.
type obCursor struct {
	b           []byte
	n           int
	i           int
	depth       int
	maxDepth    int
	rawUTF8     bool
	utf8Checked bool
	utf8OK      bool
	arena       []byte
	arenaUsed   int
}

// fastStringScan scans a JSON string body starting at b[i], just past the
// opening quote. It mirrors fastStringEnd and also reports whether the body
// holds an escape sequence.
func fastStringScan(b []byte, i int) (next int, hasHigh, hasEsc, ok bool) {
	n := len(b)
	p := unsafe.Pointer(unsafe.SliceData(b))
	var highOR uint64
	for {
		// Most keys and short strings end within a few eight-byte lanes.
		// Scan lane by lane before falling into the wide block ladder.
		for step := 0; step < 4 && i+8 <= n; step++ {
			w := *(*uint64)(unsafe.Add(p, i))
			highOR |= w
			m := fastASCIIMask(w)
			if m != 0 {
				k := int(bits.TrailingZeros64(m) >> 3)
				switch b[i+k] {
				case '"':
					return i + k + 1, hasHigh || highOR&swarHighs != 0, hasEsc, true
				case '\\':
					hasEsc = true
					i += k + 1
					goto escape
				default:
					return 0, false, false, false
				}
			}
			i += 8
		}
		for i+32 <= n {
			w0 := *(*uint64)(unsafe.Add(p, i))
			w1 := *(*uint64)(unsafe.Add(p, i+8))
			w2 := *(*uint64)(unsafe.Add(p, i+16))
			w3 := *(*uint64)(unsafe.Add(p, i+24))
			highOR |= (w0 | w1) | (w2 | w3)
			m0 := fastASCIIMask(w0)
			m1 := fastASCIIMask(w1)
			m2 := fastASCIIMask(w2)
			m3 := fastASCIIMask(w3)
			if m0|m1|m2|m3 == 0 {
				i += 32
				continue
			}
			var k int
			switch {
			case m0 != 0:
				k = int(bits.TrailingZeros64(m0) >> 3)
			case m1 != 0:
				k = 8 + int(bits.TrailingZeros64(m1)>>3)
			case m2 != 0:
				k = 16 + int(bits.TrailingZeros64(m2)>>3)
			default:
				k = 24 + int(bits.TrailingZeros64(m3)>>3)
			}
			switch b[i+k] {
			case '"':
				return i + k + 1, hasHigh || highOR&swarHighs != 0, hasEsc, true
			case '\\':
				hasEsc = true
				i += k + 1
				goto escape
			default:
				return 0, false, false, false
			}
		}
		for i+8 <= n {
			w := *(*uint64)(unsafe.Add(p, i))
			highOR |= w
			sp := fastASCIIMask(w)
			if sp == 0 {
				i += 8
				continue
			}
			k := int(bits.TrailingZeros64(sp) >> 3)
			switch b[i+k] {
			case '"':
				return i + k + 1, hasHigh || highOR&swarHighs != 0, hasEsc, true
			case '\\':
				hasEsc = true
				i += k + 1
				goto escape
			default:
				return 0, false, false, false
			}
		}
		hasHigh = hasHigh || highOR&swarHighs != 0
		highOR = 0
		for i < n {
			c := b[i]
			switch {
			case c == '"':
				return i + 1, hasHigh, hasEsc, true
			case c == '\\':
				hasEsc = true
				i++
				goto escape
			case c < 0x20:
				return 0, false, false, false
			default:
				if c >= 0x80 {
					hasHigh = true
				}
				i++
			}
		}
		return 0, false, false, false
	escape:
		if i >= n {
			return 0, false, false, false
		}
		switch b[i] {
		case '"', '\\', '/', 'b', 'f', 'n', 'r', 't':
			i++
		case 'u':
			if i+4 >= n || !validJSONHexByte[b[i+1]] ||
				!validJSONHexByte[b[i+2]] || !validJSONHexByte[b[i+3]] ||
				!validJSONHexByte[b[i+4]] {
				return 0, false, false, false
			}
			i += 5
		default:
			return 0, false, false, false
		}
	}
}

// wsByteTable marks the four JSON whitespace bytes with a nonzero entry.
var wsByteTable = func() [256]uint8 {
	var t [256]uint8
	for _, ch := range [...]byte{' ', '\t', '\n', '\r'} {
		t[ch] = 1
	}
	return t
}()

// wsAt skips JSON whitespace from i and returns the index of the first byte
// that is not JSON whitespace.
func (c *obCursor) wsAt(i int) int {
	b := c.b
	n := c.n
	if i >= n || b[i] > ' ' {
		return i
	}
	bt := &wsByteTable
	for i < n {
		if b[i] != ' ' {
			if bt[b[i]] == 0 {
				return i
			}
			i++
			continue
		}
		for i+8 <= n && binary.LittleEndian.Uint64(b[i:]) == 0x2020202020202020 {
			i += 8
		}
		for i < n && b[i] == ' ' {
			i++
		}
	}
	return i
}

func (c *obCursor) skipWS() {
	if c.i < c.n && c.b[c.i] <= ' ' {
		c.i = c.wsAt(c.i)
	}
}

// ensureArena reserves at least need bytes of capacity in the current string
// arena chunk. When the current chunk is too small it starts a new chunk.
// Bytes already handed out as strings stay reachable through those strings,
// so old chunks are never copied or modified.
func (c *obCursor) ensureArena(need int) {
	if cap(c.arena)-len(c.arena) >= need {
		return
	}
	var target int
	if prev := cap(c.arena); prev > 0 {
		target = prev * 2
		// Project the total decoded string bytes from the consumed prefix of
		// the input. Documents whose decoded strings dominate grow close to
		// their final size; skip-heavy documents keep small chunks.
		if pos := c.i; pos > 0 && pos < c.n {
			est := int(int64(c.arenaUsed) * int64(c.n) / int64(pos))
			rest := est - c.arenaUsed
			// Decoded string bytes cannot exceed the remaining input bytes.
			if maxRest := c.n - pos; rest > maxRest {
				rest = maxRest
			}
			if rest > 0 {
				target = rest
			}
			if lo := max(prev/2, 256); target < lo {
				target = lo
			}
		}
	} else if c.n <= 256 {
		// A tiny document can be mostly string bytes. Sizing the first chunk
		// to the input avoids a second chunk when strings dominate.
		target = c.n
	} else {
		target = min(max(c.n/2, 64), 4096)
	}
	target = max(target, 32)
	if target > 32768 && target != need {
		target = 32768
	}
	if target < need {
		target = need
	}
	c.arena = make([]byte, 0, target)
}

// arenaString copies body into the per-call string arena and returns a string
// view over the copy. The copy never aliases the input bytes, matching the
// copy semantics of encoding/json.
func (c *obCursor) arenaString(body []byte) string {
	n := len(body)
	if n == 0 {
		return ""
	}
	if cap(c.arena)-len(c.arena) < n {
		c.ensureArena(n)
	}
	base := len(c.arena)
	c.arena = c.arena[:base+n]
	copy(c.arena[base:], body)
	c.arenaUsed += n
	return bytesToStringView(c.arena[base : base+n])
}

// validStringUTF8 validates the UTF-8 of a string token that holds a byte
// with the high bit set. For short documents it validates the whole input
// once, matching the canonical scanner's strategy; for larger documents it
// validates each non-ASCII string body on its own.
func (c *obCursor) validStringUTF8Slow(start, next int) bool {
	if c.n <= rootFastWholeDocUTF8 {
		if !c.utf8Checked {
			c.utf8Checked = true
			c.utf8OK = sjutf8.ValidPrefix(c.b, c.n)
		}
		return c.utf8OK
	}
	return sjutf8.ValidPrefix(c.b[start+1:], next-start-2)
}

// parseStringToken scans a string token whose opening quote is at c.i. It
// validates escape syntax, control bytes, and UTF-8, and advances the cursor
// past the closing quote. It returns the token boundaries.
func (c *obCursor) parseStringToken() (start, next int, hasEsc, ok bool) {
	start = c.i
	if start >= c.n || c.b[start] != '"' {
		return 0, 0, false, false
	}
	var hasHigh bool
	next, hasHigh, hasEsc, ok = fastStringScan(c.b, start+1)
	if !ok {
		return 0, 0, false, false
	}
	if hasHigh && !c.rawUTF8 && !c.validStringUTF8Slow(start, next) {
		return 0, 0, false, false
	}
	c.i = next
	return start, next, hasEsc, true
}

// decodeStringValue decodes a string token at c.i. It copies the decoded
// bytes into the per-call arena.
func (c *obCursor) decodeStringValue() (string, bool) {
	// Short unescaped strings end inside the first eight bytes of the body.
	i := c.i
	if i+9 <= c.n && c.b[i] == '"' {
		w := *(*uint64)(unsafe.Pointer(&c.b[i+1]))
		if m := fastASCIIMask(w); m != 0 {
			k := int(bits.TrailingZeros64(m) >> 3)
			if c.b[i+1+k] == '"' {
				next := i + k + 2
				if w&swarHighs != 0 && !c.rawUTF8 && !c.validStringUTF8Slow(i, next) {
					return "", false
				}
				c.i = next
				if k == 0 {
					return "", true
				}
				return c.arenaString(c.b[i+1 : i+1+k]), true
			}
		}
	}
	start, next, hasEsc, ok := c.parseStringToken()
	if !ok {
		return "", false
	}
	bodyStart := start + 1
	bodyEnd := next - 1
	bodyLen := bodyEnd - bodyStart
	if bodyLen == 0 {
		return "", true
	}
	if !hasEsc {
		return c.arenaString(c.b[bodyStart:bodyEnd]), true
	}
	rawLen := next - start
	c.ensureArena(rawLen)
	base := len(c.arena)
	out, err := sjstrings.UnescapeString(c.b, start, next, c.arena)
	if err != nil {
		return "", false
	}
	c.arena = out
	c.arenaUsed += len(out) - base
	return bytesToStringView(out[base:]), true
}

// slowKeyWord packs the first eight bytes of key into a little-endian word.
// It is used for escaped keys, whose decoded bytes live in a fresh slice.
func slowKeyWord(key []byte) uint64 {
	var word uint64
	for i := 0; i < min(len(key), 8); i++ {
		word |= uint64(key[i]) << (8 * uint(i))
	}
	return word
}

// parseKeyBytes scans an object key string at c.i and returns its decoded
// bytes and the little-endian word of its first up-to-eight bytes. The bytes
// view the input when the key has no escape.
func (c *obCursor) parseKeyBytes() ([]byte, uint64, bool) {
	// Short unescaped keys end inside the first eight bytes of the body.
	i := c.i
	if i+9 <= c.n && c.b[i] == '"' {
		w := *(*uint64)(unsafe.Pointer(&c.b[i+1]))
		if m := fastASCIIMask(w); m != 0 {
			k := int(bits.TrailingZeros64(m) >> 3)
			if c.b[i+1+k] == '"' {
				next := i + k + 2
				if w&swarHighs != 0 && !c.rawUTF8 && !c.validStringUTF8Slow(i, next) {
					return nil, 0, false
				}
				c.i = next
				if k == 0 {
					return c.b[i+1 : i+1], 0, true
				}
				return c.b[i+1 : i+1+k], w & lowByteMask[k], true
			}
		}
	}
	start, next, hasEsc, ok := c.parseStringToken()
	if !ok {
		return nil, 0, false
	}
	bodyStart := start + 1
	bodyEnd := next - 1
	if !hasEsc {
		keyLen := bodyEnd - bodyStart
		var word uint64
		if keyLen >= 8 {
			word = *(*uint64)(unsafe.Pointer(&c.b[bodyStart]))
		} else if keyLen > 0 {
			if bodyStart+8 <= c.n {
				word = *(*uint64)(unsafe.Pointer(&c.b[bodyStart])) & lowByteMask[keyLen]
			} else {
				for i := range keyLen {
					word |= uint64(c.b[bodyStart+i]) << (8 * uint(i))
				}
			}
		}
		return c.b[bodyStart:bodyEnd], word, true
	}
	out, err := sjstrings.UnescapeString(c.b, start, next, nil)
	if err != nil {
		return nil, 0, false
	}
	return out, slowKeyWord(out), true
}

// lookupKey resolves a decoded key to a field index, or -1. keyWord holds the
// little-endian bytes of the key's first up-to-eight bytes. It tries the
// expected field first, then an exact match, then a case-insensitive match,
// matching the canonical decoder.
func lookupKey(
	plan *decodePlan,
	fields []decodeFieldPlan,
	key []byte,
	word uint64,
	expect int,
) int {
	nfields := len(fields)
	keyLen := len(key)
	if expect < nfields {
		ef := &fields[expect]
		if ef.nameLen == keyLen {
			prefix := ef.nameWord
			if keyLen > 8 {
				prefix = ef.namePrefix
			}
			if prefix == word && (keyLen <= 8 || equalStringBytes(ef.name, key)) {
				return expect
			}
		}
	}
	if keyLen <= 8 {
		if nfields <= 8 {
			for fi := range fields {
				f := &fields[fi]
				if f.nameLen == keyLen && f.nameWord == word {
					return fi
				}
			}
			fw, ok := foldedKeyWord(word, keyLen)
			if !ok {
				return plan.lookupFolded(key)
			}
			for fi := range fields {
				f := &fields[fi]
				if !f.caseStrict && f.foldASCII && f.nameLen == keyLen && f.foldWord == fw {
					return fi
				}
			}
			return -1
		}
		if fi := plan.lookupFieldWord(word, keyLen); fi >= 0 {
			return fi
		}
		fw, ok := foldedKeyWord(word, keyLen)
		if !ok {
			return plan.lookupFolded(key)
		}
		return plan.lookupFoldedWord(fw, keyLen)
	}
	if nfields <= 8 {
		for fi := range fields {
			if equalStringBytes(fields[fi].name, key) {
				return fi
			}
		}
	} else if fi := plan.lookupField(key); fi >= 0 {
		return fi
	}
	return plan.lookupFolded(key)
}

// matchExpectedKey reports whether the JSON key token at c.i matches the
// expected field's name exactly. On a match it returns the index just past
// the closing quote. It lets the common ordered-key case avoid scanning and
// hashing the key; case-folded matches go through lookupKey, which mirrors the
// canonical precedence of exact names over folded ones.
func (c *obCursor) matchExpectedKey(ef *decodeFieldPlan) (int, bool) {
	if !ef.keyRaw || ef.nameLen == 0 || c.i >= c.n || c.b[c.i] != '"' {
		return 0, false
	}
	start := c.i + 1
	if ef.nameLen <= 8 && start+8 <= c.n {
		w := *(*uint64)(unsafe.Pointer(&c.b[start]))
		if ef.nameLen < 8 {
			want := ef.nameWord | uint64('"')<<(8*uint(ef.nameLen))
			if w&lowByteMask[ef.nameLen+1] == want {
				return start + ef.nameLen + 1, true
			}
		} else if w == ef.nameWord && start+9 <= c.n && c.b[start+8] == '"' {
			return start + 9, true
		}
	}
	end := start + ef.nameLen
	if end >= c.n || c.b[end] != '"' {
		return 0, false
	}
	key := c.b[start:end]
	if equalStringBytes(ef.name, key) {
		return end + 1, true
	}
	if ef.foldMatch {
		if start+8 <= c.n {
			w := *(*uint64)(unsafe.Pointer(&c.b[start])) & lowByteMask[ef.nameLen]
			if w&swarHighs == 0 && asciiFoldWord(w) == ef.foldWord {
				return end + 1, true
			}
		} else {
			var w uint64
			ok := true
			for k := 0; k < ef.nameLen; k++ {
				ch := c.b[start+k]
				if ch >= utf8.RuneSelf {
					ok = false
					break
				}
				w |= uint64(ch) << (8 * uint(k))
			}
			if ok && asciiFoldWord(w) == ef.foldWord {
				return end + 1, true
			}
		}
	}
	return 0, false
}

func (c *obCursor) consumeLiteral(lit string) bool {
	if c.i+len(lit) > c.n || string(c.b[c.i:c.i+len(lit)]) != lit {
		return false
	}
	end := c.i + len(lit)
	if end < c.n && !isJSONSpaceOrDelimiter(c.b[end]) {
		return false
	}
	c.i = end
	return true
}

func (c *obCursor) consumeNull() bool {
	return c.consumeLiteral("null")
}

// skipStringAt scans and validates a string token whose opening quote is at
// start, and returns the index just past the closing quote.
func (c *obCursor) skipStringAt(start int) int {
	if start >= c.n || c.b[start] != '"' {
		return -1
	}
	i := start + 1
	if i+8 <= c.n {
		w := *(*uint64)(unsafe.Pointer(&c.b[i]))
		if m := fastASCIIMask(w); m != 0 {
			k := int(bits.TrailingZeros64(m) >> 3)
			switch c.b[i+k] {
			case '"':
				next := i + k + 1
				if w&swarHighs != 0 && !c.rawUTF8 && !c.validStringUTF8Slow(start, next) {
					return -1
				}
				return next
			case '\\':
			default:
				return -1
			}
		}
	}
	next, hasHigh, _, ok := fastStringScan(c.b, start+1)
	if !ok {
		return -1
	}
	if hasHigh && !c.rawUTF8 && !c.validStringUTF8Slow(start, next) {
		return -1
	}
	return next
}

// skipValue validates and skips one JSON value at c.i.
func (c *obCursor) skipValue() bool {
	b := c.b
	n := c.n
	i := c.i
	if i >= n {
		return false
	}
	if b[i] <= ' ' {
		i = c.wsAt(i)
		if i >= n {
			return false
		}
	}
	// Most skipped values are scalars. Handle them without setting up the
	// container stack.
	switch b[i] {
	case '"':
		next := c.skipStringAt(i)
		if next < 0 {
			return false
		}
		c.i = next
		return true
	case 't':
		if i+4 > n || string(b[i:i+4]) != "true" {
			return false
		}
		c.i = i + 4
		return true
	case 'f':
		if i+5 > n || string(b[i:i+5]) != "false" {
			return false
		}
		c.i = i + 5
		return true
	case 'n':
		if i+4 > n || string(b[i:i+4]) != "null" {
			return false
		}
		c.i = i + 4
		return true
	case '{', '[':
	default:
		ch := b[i]
		if ch != '-' && (ch < '0' || ch > '9') {
			return false
		}
		next, ok := validJSONNumber(b, i)
		if !ok {
			return false
		}
		c.i = next
		return true
	}
	local := 0
	maxLocal := c.maxDepth - c.depth
	var stackBits uint64
	var stackExtra []uint8
parseValue:
	if i < n && b[i] <= ' ' {
		i = c.wsAt(i)
	}
	if i >= n {
		return false
	}
	ch := b[i]
	switch ch {
	case '{':
		if local >= maxLocal {
			return false
		}
		local++
		if local <= 64 {
			stackBits &^= 1 << uint(local-1)
		} else {
			stackExtra = validStackSet(stackExtra, local, false)
		}
		i++
		if i < n && b[i] <= ' ' {
			i = c.wsAt(i)
		}
		if i >= n {
			return false
		}
		if b[i] == '}' {
			local--
			i++
			goto afterValue
		}
		if b[i] != '"' {
			return false
		}
		if i = c.skipStringAt(i); i < 0 {
			return false
		}
		if i < n && b[i] <= ' ' {
			i = c.wsAt(i)
		}
		if i >= n || b[i] != ':' {
			return false
		}
		i++
		goto parseValue
	case '[':
		if local >= maxLocal {
			return false
		}
		local++
		if local <= 64 {
			stackBits |= 1 << uint(local-1)
		} else {
			stackExtra = validStackSet(stackExtra, local, true)
		}
		i++
		if i < n && b[i] <= ' ' {
			i = c.wsAt(i)
		}
		if i >= n {
			return false
		}
		if b[i] == ']' {
			local--
			i++
			goto afterValue
		}
		goto parseValue
	case '"':
		if i = c.skipStringAt(i); i < 0 {
			return false
		}
	case 't':
		if i+4 > n || string(b[i:i+4]) != "true" {
			return false
		}
		i += 4
	case 'f':
		if i+5 > n || string(b[i:i+5]) != "false" {
			return false
		}
		i += 5
	case 'n':
		if i+4 > n || string(b[i:i+4]) != "null" {
			return false
		}
		i += 4
	default:
		if ch != '-' && (ch < '0' || ch > '9') {
			return false
		}
		next, ok := validJSONNumber(b, i)
		if !ok {
			return false
		}
		i = next
	}
afterValue:
	if local == 0 {
		c.i = i
		return true
	}
	if i < n && b[i] <= ' ' {
		i = c.wsAt(i)
	}
	if i >= n {
		return false
	}
	var isArr bool
	if local <= 64 {
		isArr = stackBits&(1<<uint(local-1)) != 0
	} else {
		isArr = validStackIsArray(stackExtra, local)
	}
	ch = b[i]
	if isArr {
		switch ch {
		case ',':
			i++
			goto parseValue
		case ']':
			local--
			i++
			goto afterValue
		}
		return false
	}
	switch ch {
	case ',':
		i++
		if i < n && b[i] <= ' ' {
			i = c.wsAt(i)
		}
		if i >= n || b[i] != '"' {
			return false
		}
		if i = c.skipStringAt(i); i < 0 {
			return false
		}
		if i < n && b[i] <= ' ' {
			i = c.wsAt(i)
		}
		if i >= n || b[i] != ':' {
			return false
		}
		i++
		goto parseValue
	case '}':
		local--
		i++
		goto afterValue
	}
	return false
}

// delegateField decodes one field with the canonical pipeline on the raw span
// of its value. Any error makes the whole optimistic attempt fail so that the
// caller reruns the canonical pipeline over the full document and produces the
// exact canonical error and target state.
func (c *obCursor) delegateField(dst unsafe.Pointer, fp *decodeFieldPlan) bool {
	start := c.i
	if !c.skipValue() {
		return false
	}
	raw := c.b[start:c.i]
	target := reflect.NewAt(fp.typ, dst).Interface()
	return unmarshalJSON(raw, target, c.rawUTF8) == nil
}

// decodeHookField decodes a value whose type implements json.Unmarshaler by
// calling the hook directly on the raw value span. A hook error fails the
// optimistic attempt without changing the result: the caller zeroes the target
// and the canonical pipeline reruns and reports the exact error.
func (c *obCursor) decodeHookField(dst unsafe.Pointer, fp *decodeFieldPlan) bool {
	start := c.i
	if !c.skipValue() {
		return false
	}
	raw := c.b[start:c.i:c.i]
	u, ok := reflect.TypeAssert[json.Unmarshaler](reflect.NewAt(fp.typ, dst))
	if !ok {
		return false
	}
	return u.UnmarshalJSON(raw) == nil
}

// decodeHookPtrField decodes a pointer field whose pointer type implements
// json.Unmarshaler. Null clears the pointer without a call, as encoding/json
// does; otherwise the hook runs on the allocated element.
func (c *obCursor) decodeHookPtrField(
	dst unsafe.Pointer,
	fp *decodeFieldPlan,
	ctx *decodeContext,
) bool {
	if c.i >= c.n {
		return false
	}
	if c.b[c.i] == 'n' {
		if !c.consumeNull() {
			return false
		}
		*(*unsafe.Pointer)(dst) = nil
		return true
	}
	start := c.i
	if !c.skipValue() {
		return false
	}
	raw := c.b[start:c.i:c.i]
	elem := fp.typ.Elem()
	p := *(*unsafe.Pointer)(dst)
	if p == nil {
		p = allocPointerTarget(ctx, elem)
		if p == nil {
			return false
		}
		*(*unsafe.Pointer)(dst) = p
	}
	u, ok := reflect.TypeAssert[json.Unmarshaler](reflect.NewAt(elem, p))
	if !ok {
		return false
	}
	return u.UnmarshalJSON(raw) == nil
}

// decodeRawMsgField copies the raw value span into a RawMessage field.
func (c *obCursor) decodeRawMsgField(dst unsafe.Pointer) bool {
	start := c.i
	if !c.skipValue() {
		return false
	}
	raw := c.b[start:c.i]
	*(*[]byte)(dst) = append([]byte(nil), raw...)
	return true
}

// decodeAnyField decodes the value at the cursor into an empty interface
// using encoding/json untyped semantics: numbers become float64, objects
// become map[string]any, arrays become []any. Strings and boxed values come
// from the per-call arenas.
func (c *obCursor) decodeAnyField(dst unsafe.Pointer, ctx *decodeContext) bool {
	v, ok := c.decodeAnyValue(ctx)
	if !ok {
		return false
	}
	*(*any)(dst) = v
	return true
}

func (c *obCursor) decodeAnyValue(ctx *decodeContext) (any, bool) {
	if c.i >= c.n {
		return nil, false
	}
	switch c.b[c.i] {
	case 'n':
		if !c.consumeNull() {
			return nil, false
		}
		return nil, true
	case 't':
		if !c.consumeLiteral("true") {
			return nil, false
		}
		return true, true
	case 'f':
		if !c.consumeLiteral("false") {
			return nil, false
		}
		return false, true
	case '"':
		s, ok := c.decodeStringValue()
		if !ok {
			return nil, false
		}
		return ctx.boxString(s), true
	case '[':
		return c.decodeAnyArray(ctx)
	case '{':
		return c.decodeAnyObject(ctx)
	default:
		ch := c.b[c.i]
		if ch != '-' && (ch < '0' || ch > '9') {
			return nil, false
		}
		f, next, ok := parseFloatFast(c.b, c.i, c.n)
		if !ok {
			return nil, false
		}
		c.i = next
		return ctx.boxFloat64(f), true
	}
}

func (c *obCursor) decodeAnyArray(ctx *decodeContext) (any, bool) {
	if c.depth >= c.maxDepth {
		return nil, false
	}
	c.depth++
	c.i++
	c.skipWS()
	if c.i >= c.n {
		c.depth--
		return nil, false
	}
	if c.b[c.i] == ']' {
		c.i++
		c.depth--
		return emptyAnySliceValue, true
	}
	// Small arrays accumulate in a stack buffer and are copied to an
	// exactly-sized arena backing once the closing bracket is reached. This
	// avoids over-allocating arena capacity for short arrays.
	const anyScratchCap = 16
	var scratch [anyScratchCap]any
	inScratch := c.depth <= 64
	var out []any
	if !inScratch {
		out = ctx.newAnyBacking(4)
	}
	n := 0
	for {
		if inScratch && n == anyScratchCap {
			out = ctx.newAnyBacking(anyScratchCap * 2)
			out = out[:anyScratchCap]
			copy(out, scratch[:])
			inScratch = false
		} else if !inScratch && n == cap(out) {
			grown := ctx.newAnyBacking(cap(out) * 2)
			grown = grown[:n]
			copy(grown, out)
			out = grown
		}
		v, ok := c.decodeAnyValue(ctx)
		if !ok {
			c.depth--
			return nil, false
		}
		if inScratch {
			scratch[n] = v
		} else {
			out = out[:n+1]
			out[n] = v
		}
		n++
		c.skipWS()
		if c.i >= c.n {
			c.depth--
			return nil, false
		}
		switch c.b[c.i] {
		case ',':
			c.i++
			c.skipWS()
			continue
		case ']':
			c.i++
			c.depth--
			if inScratch {
				out = ctx.newAnyBacking(n)
				out = out[:n]
				copy(out, scratch[:n])
			}
			return ctx.boxSliceAny(out[:n]), true
		default:
			c.depth--
			return nil, false
		}
	}
}

func (c *obCursor) decodeAnyObject(ctx *decodeContext) (any, bool) {
	if c.depth >= c.maxDepth {
		return nil, false
	}
	c.depth++
	c.i++
	c.skipWS()
	if c.i >= c.n {
		c.depth--
		return nil, false
	}
	if c.b[c.i] == '}' {
		c.i++
		c.depth--
		return map[string]any{}, true
	}
	var kbuf [64]string
	var vbuf [64]any
	n := 0
	var out map[string]any
	for {
		if c.i >= c.n || c.b[c.i] != '"' {
			c.depth--
			return nil, false
		}
		keyBytes, _, ok := c.parseKeyBytes()
		if !ok {
			c.depth--
			return nil, false
		}
		key := c.arenaString(keyBytes)
		c.skipWS()
		if c.i >= c.n || c.b[c.i] != ':' {
			c.depth--
			return nil, false
		}
		c.i++
		c.skipWS()
		v, ok := c.decodeAnyValue(ctx)
		if !ok {
			c.depth--
			return nil, false
		}
		if n < len(kbuf) && out == nil {
			kbuf[n] = key
			vbuf[n] = v
			n++
		} else {
			if out == nil {
				out = make(map[string]any, len(kbuf)+8)
				for i := range n {
					out[kbuf[i]] = vbuf[i]
				}
			}
			out[key] = v
		}
		c.skipWS()
		if c.i >= c.n {
			c.depth--
			return nil, false
		}
		switch c.b[c.i] {
		case ',':
			c.i++
			c.skipWS()
			continue
		case '}':
			c.i++
			c.depth--
			if out == nil {
				out = make(map[string]any, n)
				for i := range n {
					out[kbuf[i]] = vbuf[i]
				}
			}
			return out, true
		default:
			c.depth--
			return nil, false
		}
	}
}

// decodeMapField decodes an object into a map with plain string keys and
// directly decodable values. A non-nil map keeps its existing entries, as in
// encoding/json's merge semantics for repeated keys.
func (c *obCursor) decodeMapField(
	dst unsafe.Pointer,
	mapType reflect.Type,
	ctx *decodeContext,
) bool {
	if c.i >= c.n || c.b[c.i] != '{' {
		return false
	}
	if c.depth >= c.maxDepth {
		return false
	}
	mv := reflect.NewAt(mapType, dst).Elem()
	if mv.IsNil() {
		mv.Set(reflect.MakeMap(mapType))
	}
	keyType := mapType.Key()
	keyKind := mapKeyKindOf(keyType)
	// Integer-key maps need a reusable reflect.Value of the key type. It
	// lives in the per-call typed arena, so the map pays no heap allocation.
	var keyVal reflect.Value
	var keyPtr unsafe.Pointer
	if keyKind == mapKeyInt || keyKind == mapKeyUint {
		if kp := ctx.allocTypedBacking(ctx.plan(keyType), 1); kp != nil {
			keyVal = reflect.NewAt(keyType, kp).Elem()
			keyPtr = kp
		} else {
			kv := reflect.New(keyType).Elem()
			keyVal = kv
			keyPtr = kv.Addr().UnsafePointer()
		}
	}
	c.depth++
	c.i++
	c.skipWS()
	if c.i >= c.n {
		c.depth--
		return false
	}
	if c.b[c.i] == '}' {
		c.i++
		c.depth--
		return true
	}
	valType := mapType.Elem()
	vplan := ctx.plan(valType)
	for {
		if c.i >= c.n || c.b[c.i] != '"' {
			c.depth--
			return false
		}
		keyBytes, _, ok := c.parseKeyBytes()
		if !ok {
			c.depth--
			return false
		}
		var key reflect.Value
		switch keyKind {
		case mapKeyString:
			key = reflect.ValueOf(string(keyBytes))
		case mapKeyInt:
			n, ok := parseMapKeyInt(keyBytes, keyType.Bits(), keyPtr)
			if !ok {
				c.depth--
				return false
			}
			_ = n
			key = keyVal
		case mapKeyUint:
			_, ok := parseMapKeyUint(keyBytes, keyType.Bits(), keyPtr)
			if !ok {
				c.depth--
				return false
			}
			key = keyVal
		default:
			c.depth--
			return false
		}
		c.skipWS()
		if c.i >= c.n || c.b[c.i] != ':' {
			c.depth--
			return false
		}
		c.i++
		c.skipWS()
		tmp := ctx.allocTypedBacking(vplan, 1)
		if tmp == nil {
			if vplan.size == 0 {
				tmp = reflect.New(valType).UnsafePointer()
			} else {
				c.depth--
				return false
			}
		}
		if !c.decodeMapValueInto(tmp, valType, ctx) {
			c.depth--
			return false
		}
		mv.SetMapIndex(key, reflect.NewAt(valType, tmp).Elem())
		c.skipWS()
		if c.i >= c.n {
			c.depth--
			return false
		}
		switch c.b[c.i] {
		case ',':
			c.i++
			c.skipWS()
			continue
		case '}':
			c.i++
			c.depth--
			return true
		default:
			c.depth--
			return false
		}
	}
}

// decodeMapValueInto decodes one map element into a zeroed temp target.
func (c *obCursor) decodeMapValueInto(
	dst unsafe.Pointer,
	typ reflect.Type,
	ctx *decodeContext,
) bool {
	if c.i >= c.n {
		return false
	}
	if c.b[c.i] == 'n' {
		if !c.consumeNull() {
			return false
		}
		switch typ.Kind() {
		case reflect.Pointer:
			*(*unsafe.Pointer)(dst) = nil
		case reflect.Slice:
			*(*decodeSliceHeader)(dst) = decodeSliceHeader{}
		case reflect.Map:
			*(*unsafe.Pointer)(dst) = nil
		case reflect.Interface:
			*(*any)(dst) = nil
		}
		return true
	}
	switch typ.Kind() {
	case reflect.Bool, reflect.String, reflect.Float64,
		reflect.Int, reflect.Int8, reflect.Int16, reflect.Int32, reflect.Int64,
		reflect.Uint, reflect.Uint8, reflect.Uint16, reflect.Uint32,
		reflect.Uint64, reflect.Uintptr:
		return c.decodeScalarInto(dst, typ.Kind(), scalarTypeBits(typ))
	case reflect.Struct:
		return c.decodeStructValue(dst, ctx.plan(typ), ctx)
	case reflect.Pointer:
		return c.decodePointer(dst, typ, ctx)
	case reflect.Slice:
		return c.decodeSlice(dst, typ, ctx)
	case reflect.Array:
		return c.decodeArray(dst, typ, ctx)
	case reflect.Map:
		return c.decodeMapField(dst, typ, ctx)
	case reflect.Interface:
		if typ.NumMethod() != 0 {
			return false
		}
		return c.decodeAnyField(dst, ctx)
	}
	return false
}

// delegateQuoted decodes a scalar field with the `,string` tag option. The
// outer JSON value must be null or a string whose unescaped content is the
// JSON encoding of the scalar. Errors fall back to the canonical decoder.
func (c *obCursor) delegateQuoted(dst unsafe.Pointer, fp *decodeFieldPlan) bool {
	if c.i >= c.n {
		return false
	}
	if c.b[c.i] == 'n' {
		// encoding/json leaves concrete scalar fields unchanged for null.
		return c.consumeNull()
	}
	content, ok := c.decodeStringValue()
	if !ok {
		return false
	}
	if content == "" {
		return false
	}
	if content == "null" {
		zeroDirectField(dst, fp)
		return true
	}
	switch fp.kind {
	case reflect.Bool:
		switch content {
		case "true":
			*(*bool)(dst) = true
			return true
		case "false":
			*(*bool)(dst) = false
			return true
		}
		return false
	case reflect.String:
		s, err := unquoteQuotedContent(content)
		if err != nil {
			return false
		}
		*(*string)(dst) = s
		return true
	case reflect.Int, reflect.Int8, reflect.Int16, reflect.Int32, reflect.Int64:
		n, err := strconv.ParseInt(content, 10, 64)
		if err != nil || overflowIntBits(n, fp.bits) {
			return false
		}
		setDirectInt(dst, fp.bits, n)
		return true
	case reflect.Uint, reflect.Uint8, reflect.Uint16, reflect.Uint32,
		reflect.Uint64, reflect.Uintptr:
		n, err := strconv.ParseUint(content, 10, 64)
		if err != nil || overflowUintBits(n, fp.bits) {
			return false
		}
		setDirectUint(dst, fp.bits, n)
		return true
	case reflect.Float64:
		f, err := strconv.ParseFloat(content, 64)
		if err != nil {
			return false
		}
		*(*float64)(dst) = f
		return true
	}
	return false
}

// decodeScalarInto decodes a non-null scalar token into dst. kind is the
// target kind and bits its integer or float bit width.
func (c *obCursor) decodeScalarInto(dst unsafe.Pointer, kind reflect.Kind, bits int) bool {
	if c.i >= c.n {
		return false
	}
	ch := c.b[c.i]
	switch kind {
	case reflect.Bool:
		if ch == 't' {
			if !c.consumeLiteral("true") {
				return false
			}
			*(*bool)(dst) = true
			return true
		}
		if ch == 'f' {
			if !c.consumeLiteral("false") {
				return false
			}
			*(*bool)(dst) = false
			return true
		}
		return false
	case reflect.String:
		s, ok := c.decodeStringValue()
		if !ok {
			return false
		}
		*(*string)(dst) = s
		return true
	case reflect.Int, reflect.Int8, reflect.Int16, reflect.Int32, reflect.Int64:
		if ch != '-' && (ch < '0' || ch > '9') {
			return false
		}
		v, next, ok := parseInt64EndFast(c.b, c.i, c.n)
		if !ok || overflowIntBits(v, bits) {
			return false
		}
		c.i = next
		setDirectInt(dst, bits, v)
		return true
	case reflect.Uint, reflect.Uint8, reflect.Uint16, reflect.Uint32,
		reflect.Uint64, reflect.Uintptr:
		if ch < '0' || ch > '9' {
			return false
		}
		v, next, ok := parseUint64EndFast(c.b, c.i, c.n)
		if !ok || overflowUintBits(v, bits) {
			return false
		}
		c.i = next
		setDirectUint(dst, bits, v)
		return true
	case reflect.Float64:
		if ch != '-' && (ch < '0' || ch > '9') {
			return false
		}
		f, next, ok := parseFloatFast(c.b, c.i, c.n)
		if !ok {
			return false
		}
		c.i = next
		*(*float64)(dst) = f
		return true
	}
	return false
}

// decodeStructValue decodes an object into the struct at base. The cursor is
// at the opening brace.
// resolveFieldTarget returns the address of fp's destination inside base. A
// field promoted from an embedded struct follows fp.path and allocates nil
// embedded pointers on the way, as encoding/json does.
func resolveFieldTarget(
	base unsafe.Pointer,
	plan *decodePlan,
	fp *decodeFieldPlan,
	ctx *decodeContext,
) (unsafe.Pointer, bool) {
	p := base
	t := plan.t
	for i, idx := range fp.path {
		f := t.Field(idx)
		p = unsafe.Add(p, f.Offset)
		t = f.Type
		if i == len(fp.path)-1 {
			break
		}
		if t.Kind() == reflect.Pointer {
			ptr := *(*unsafe.Pointer)(p)
			if ptr == nil {
				np := ctx.allocTypedBacking(ctx.plan(t.Elem()), 1)
				if np == nil {
					return nil, false
				}
				*(*unsafe.Pointer)(p) = np
				ptr = np
			}
			p = ptr
			t = t.Elem()
		}
	}
	return p, true
}

func (c *obCursor) decodeStructValue(
	base unsafe.Pointer,
	plan *decodePlan,
	ctx *decodeContext,
) bool {
	if c.i >= c.n || c.b[c.i] != '{' {
		return false
	}
	if c.depth >= c.maxDepth {
		return false
	}
	c.depth++
	c.i++
	c.skipWS()
	if c.i < c.n && c.b[c.i] == '}' {
		c.i++
		c.depth--
		return true
	}
	fields := plan.planFields()
	nfields := len(fields)
	expect := 0
	for {
		if c.i >= c.n || c.b[c.i] != '"' {
			c.depth--
			return false
		}
		field := -1
		if expect < nfields {
			if next, matched := c.matchExpectedKey(&fields[expect]); matched {
				field = expect
				c.i = next
			}
		}
		if field < 0 {
			key, word, ok := c.parseKeyBytes()
			if !ok {
				c.depth--
				return false
			}
			field = lookupKey(plan, fields, key, word, expect)
		}
		c.skipWS()
		if c.i >= c.n || c.b[c.i] != ':' {
			c.depth--
			return false
		}
		c.i++
		c.skipWS()
		if field < 0 {
			if !c.skipValue() {
				c.depth--
				return false
			}
		} else {
			fp := &fields[field]
			if field+1 < nfields {
				expect = field + 1
			} else {
				expect = 0
			}
			dst := unsafe.Add(base, fp.offset)
			if fp.path != nil {
				var ok bool
				dst, ok = resolveFieldTarget(base, plan, fp, ctx)
				if !ok {
					c.depth--
					return false
				}
			}
			if !c.decodeField(dst, fp, ctx) {
				c.depth--
				return false
			}
		}
		c.skipWS()
		if c.i >= c.n {
			c.depth--
			return false
		}
		switch c.b[c.i] {
		case ',':
			c.i++
			c.skipWS()
			continue
		case '}':
			c.i++
			c.depth--
			return true
		default:
			c.depth--
			return false
		}
	}
}

// decodeField decodes the value of one struct field into dst.
func (c *obCursor) decodeField(dst unsafe.Pointer, fp *decodeFieldPlan, ctx *decodeContext) bool {
	if c.i >= c.n {
		return false
	}
	switch fp.obMode {
	case obModeDirect:
	case obModeHook:
		return c.decodeHookField(dst, fp)
	case obModeHookPtr:
		return c.decodeHookPtrField(dst, fp, ctx)
	case obModeRawMessage:
		return c.decodeRawMsgField(dst)
	case obModeQuoted:
		return c.delegateQuoted(dst, fp)
	default:
		return c.delegateField(dst, fp)
	}
	if c.b[c.i] == 'n' {
		if !c.consumeNull() {
			return false
		}
		switch fp.kind {
		case reflect.Pointer:
			*(*unsafe.Pointer)(dst) = nil
		case reflect.Slice:
			*(*decodeSliceHeader)(dst) = decodeSliceHeader{}
		case reflect.Map:
			*(*unsafe.Pointer)(dst) = nil
		case reflect.Interface:
			*(*any)(dst) = nil
		}
		// Scalar and struct fields keep their current value for null, as in
		// encoding/json.
		return true
	}
	switch fp.kind {
	case reflect.Bool, reflect.String, reflect.Float64,
		reflect.Int, reflect.Int8, reflect.Int16, reflect.Int32, reflect.Int64,
		reflect.Uint, reflect.Uint8, reflect.Uint16, reflect.Uint32,
		reflect.Uint64, reflect.Uintptr:
		return c.decodeScalarInto(dst, fp.kind, fp.bits)
	case reflect.Struct:
		child := ctx.plan(fp.typ)
		return c.decodeStructValue(dst, child, ctx)
	case reflect.Pointer:
		return c.decodePointer(dst, fp.typ, ctx)
	case reflect.Slice:
		return c.decodeSlice(dst, fp.typ, ctx)
	case reflect.Array:
		return c.decodeArray(dst, fp.typ, ctx)
	case reflect.Map:
		return c.decodeMapField(dst, fp.typ, ctx)
	case reflect.Interface:
		if !fp.emptyInterface {
			return false
		}
		return c.decodeAnyField(dst, ctx)
	}
	return false
}

// allocPointerTarget allocates a zeroed target of elem's plan.
func allocPointerTarget(ctx *decodeContext, elem reflect.Type) unsafe.Pointer {
	ep := ctx.plan(elem)
	if p := ctx.allocTypedBacking(ep, 1); p != nil {
		return p
	}
	if ep.size == 0 {
		return reflect.New(elem).UnsafePointer()
	}
	return nil
}

// decodePointer decodes a pointer target at dst. The cursor is at the value.
func (c *obCursor) decodePointer(
	dst unsafe.Pointer,
	ptrType reflect.Type,
	ctx *decodeContext,
) bool {
	if c.i >= c.n {
		return false
	}
	if c.b[c.i] == 'n' {
		if !c.consumeNull() {
			return false
		}
		*(*unsafe.Pointer)(dst) = nil
		return true
	}
	elem := ptrType.Elem()
	p := *(*unsafe.Pointer)(dst)
	if p == nil {
		p = allocPointerTarget(ctx, elem)
		if p == nil {
			return false
		}
		*(*unsafe.Pointer)(dst) = p
	}
	if elem.Kind() == reflect.Struct {
		ep := ctx.plan(elem)
		return c.decodeStructValue(p, ep, ctx)
	}
	bits := scalarTypeBits(elem)
	return c.decodeScalarInto(p, elem.Kind(), bits)
}

// scalarTypeBits returns the bit width of a scalar element type.
func scalarTypeBits(elem reflect.Type) int {
	switch elem.Kind() {
	case reflect.Int, reflect.Int8, reflect.Int16, reflect.Int32, reflect.Int64,
		reflect.Uint, reflect.Uint8, reflect.Uint16, reflect.Uint32,
		reflect.Uint64, reflect.Uintptr, reflect.Float64:
		return elem.Bits()
	}
	return 0
}

// copySliceElems copies n elements of a slice of sliceType from src to dst.
// The slice headers live on the stack for the duration of the reflect call,
// so growing a slice with pointer elements allocates only the new backing.
func copySliceElems(
	sliceType reflect.Type,
	dst unsafe.Pointer,
	dstCap int,
	src unsafe.Pointer,
	n int,
) {
	var dh, sh decodeSliceHeader
	dh.data = dst
	dh.length = n
	dh.capacity = dstCap
	sh.data = src
	sh.length = n
	sh.capacity = n
	reflect.Copy(
		reflect.NewAt(sliceType, unsafe.Pointer(&dh)).Elem(),
		reflect.NewAt(sliceType, unsafe.Pointer(&sh)).Elem(),
	)
}

// parseMapKeyInt parses including-sign decimal key bytes into the integer
// kind of keyType and stores the result at dst. It rejects values that do not
// fit, which makes the caller fall back to the canonical decoder for the exact
// error.
func parseMapKeyInt(key []byte, bits int, dst unsafe.Pointer) (int64, bool) {
	n, err := strconv.ParseInt(string(key), 10, bits)
	if err != nil {
		return 0, false
	}
	switch bits {
	case 8:
		*(*int8)(dst) = int8(n)
	case 16:
		*(*int16)(dst) = int16(n)
	case 32:
		*(*int32)(dst) = int32(n)
	case 64:
		*(*int64)(dst) = n
	default:
		*(*int)(dst) = int(n)
	}
	return n, true
}

func parseMapKeyUint(key []byte, bits int, dst unsafe.Pointer) (uint64, bool) {
	n, err := strconv.ParseUint(string(key), 10, bits)
	if err != nil {
		return 0, false
	}
	switch bits {
	case 8:
		*(*uint8)(dst) = uint8(n)
	case 16:
		*(*uint16)(dst) = uint16(n)
	case 32:
		*(*uint32)(dst) = uint32(n)
	case 64:
		*(*uint64)(dst) = n
	default:
		*(*uint)(dst) = uint(n)
	}
	return n, true
}

// decodeArray decodes a JSON array into a fixed-size Go array at dst. Like
// encoding/json, missing elements stay zero and extra elements are validated
// and discarded. The array is cleared first because a duplicate key can
// decode into a slot that holds an earlier value.
func (c *obCursor) decodeArray(
	dst unsafe.Pointer,
	arrType reflect.Type,
	ctx *decodeContext,
) bool {
	if c.i >= c.n || c.b[c.i] != '[' {
		return false
	}
	if c.depth >= c.maxDepth {
		return false
	}
	if size := arrType.Size(); size > 0 {
		clear(unsafe.Slice((*byte)(dst), size))
	}
	c.depth++
	c.i++
	c.skipWS()
	n := arrType.Len()
	elemType := arrType.Elem()
	elemKind := elemType.Kind()
	elemSize := elemType.Size()
	bits := scalarTypeBits(elemType)
	idx := 0
	if c.i < c.n && c.b[c.i] == ']' {
		c.i++
		c.depth--
		return true
	}
	for {
		if c.i >= c.n {
			c.depth--
			return false
		}
		if idx < n {
			elemPtr := unsafe.Add(dst, uintptr(idx)*elemSize)
			if c.b[c.i] == 'n' {
				if !c.consumeNull() {
					c.depth--
					return false
				}
			} else {
				switch elemKind {
				case reflect.Array:
					if !c.decodeArray(elemPtr, elemType, ctx) {
						c.depth--
						return false
					}
				case reflect.Slice:
					if !c.decodeSlice(elemPtr, elemType, ctx) {
						c.depth--
						return false
					}
				case reflect.Bool, reflect.String, reflect.Float64,
					reflect.Int, reflect.Int8, reflect.Int16, reflect.Int32, reflect.Int64,
					reflect.Uint, reflect.Uint8, reflect.Uint16, reflect.Uint32,
					reflect.Uint64, reflect.Uintptr:
					if !c.decodeScalarInto(elemPtr, elemKind, bits) {
						c.depth--
						return false
					}
				default:
					c.depth--
					return false
				}
			}
		} else if !c.skipValue() {
			c.depth--
			return false
		}
		idx++
		c.skipWS()
		if c.i >= c.n {
			c.depth--
			return false
		}
		switch c.b[c.i] {
		case ',':
			c.i++
			c.skipWS()
			continue
		case ']':
			c.i++
			c.depth--
			return true
		default:
			c.depth--
			return false
		}
	}
}

// countArrayElems scans the JSON array whose first element byte is at i and
// returns its top-level element count. It skips strings and escaped bytes and
// returns false on any unterminated or mismatched structure, so the caller
// falls back to the canonical decoder. The count is only an allocation hint;
// the decode loop still grows the backing if a malformed document reports too
// few.
func countArrayElems(b []byte, i int, n int) (int, bool) {
	if i >= n {
		return 0, false
	}
	if b[i] == ']' {
		return 0, true
	}
	count := 1
	depth := 0
	for i < n {
		c := b[i]
		if c == '"' {
			i++
			for i < n {
				ch := b[i]
				if ch == '"' {
					i++
					break
				}
				if ch == '\\' {
					i += 2
					continue
				}
				i++
			}
			if i >= n {
				return 0, false
			}
			continue
		}
		switch c {
		case '{', '[':
			depth++
		case '}', ']':
			if depth == 0 {
				if c == ']' {
					return count, true
				}
				return 0, false
			}
			depth--
		case ',':
			if depth == 0 {
				count++
			}
		}
		i++
	}
	return 0, false
}

// decodeSlice decodes an array into a slice target at dst. The cursor is at
// the opening bracket. Backings come from the per-call arena so a slice field
// usually allocates nothing on the heap. Any previous header in dst came
// from an earlier duplicate key in the same object and is replaced, matching
// encoding/json's overwrite semantics for arrays.
func (c *obCursor) decodeSlice(
	dst unsafe.Pointer,
	sliceType reflect.Type,
	ctx *decodeContext,
) bool {
	if c.i >= c.n || c.b[c.i] != '[' {
		return false
	}
	if c.depth >= c.maxDepth {
		return false
	}
	hdr := (*decodeSliceHeader)(dst)
	c.depth++
	c.i++
	c.skipWS()
	if c.i < c.n && c.b[c.i] == ']' {
		c.i++
		c.depth--
		setDecodeSliceHeaderPtr(hdr, unsafe.Pointer(&decodeEmptySliceBase), 0, 0)
		return true
	}
	elemType := sliceType.Elem()
	elemKind := elemType.Kind()
	capacity := 4
	switch elemKind {
	case reflect.Bool, reflect.String, reflect.Float64,
		reflect.Int, reflect.Int8, reflect.Int16, reflect.Int32, reflect.Int64,
		reflect.Uint, reflect.Uint8, reflect.Uint16, reflect.Uint32,
		reflect.Uint64, reflect.Uintptr:
		n, ok := countArrayElems(c.b, c.i, c.n)
		if !ok {
			c.depth--
			return false
		}
		capacity = max(n, 1)
	}
	elemPlan := ctx.plan(elemType)
	elemSize := elemType.Size()
	elemHasPtr := !elemPlan.noPointers
	bits := scalarTypeBits(elemType)
	var base unsafe.Pointer
	var zeroBacking reflect.Value
	if elemSize > 0 {
		base = ctx.allocTypedBacking(elemPlan, capacity)
	}
	if base == nil {
		zeroBacking = reflect.MakeSlice(sliceType, capacity, capacity)
		base = zeroBacking.UnsafePointer()
	}
	n := 0
	for {
		if n == capacity {
			newCap := capacity * 4
			var newBase unsafe.Pointer
			if elemSize > 0 {
				newBase = ctx.allocTypedBacking(elemPlan, newCap)
			}
			if newBase == nil {
				grown := reflect.MakeSlice(sliceType, newCap, newCap)
				newBase = grown.UnsafePointer()
				zeroBacking = grown
			}
			if n > 0 {
				if elemHasPtr {
					copySliceElems(sliceType, newBase, newCap, base, n)
				} else {
					copy(
						unsafe.Slice((*byte)(newBase), n*int(elemSize)),
						unsafe.Slice((*byte)(base), n*int(elemSize)),
					)
				}
			}
			base = newBase
			capacity = newCap
		}
		elemPtr := unsafe.Add(base, uintptr(n)*elemSize)
		if c.i >= c.n {
			c.depth--
			return false
		}
		if c.b[c.i] == 'n' {
			if !c.consumeNull() {
				c.depth--
				return false
			}
			// A null element leaves a zero value: pointers clear to nil and
			// scalars and structs stay zero.
			if elemKind == reflect.Pointer {
				*(*unsafe.Pointer)(elemPtr) = nil
			}
		} else {
			switch elemKind {
			case reflect.Struct:
				ep := ctx.plan(elemType)
				if !c.decodeStructValue(elemPtr, ep, ctx) {
					c.depth--
					return false
				}
			case reflect.Pointer:
				if !c.decodePointer(elemPtr, elemType, ctx) {
					c.depth--
					return false
				}
			case reflect.Interface:
				if elemType.NumMethod() != 0 || !c.decodeAnyField(elemPtr, ctx) {
					c.depth--
					return false
				}
			case reflect.Slice:
				if !c.decodeSlice(elemPtr, elemType, ctx) {
					c.depth--
					return false
				}
			case reflect.Array:
				if !c.decodeArray(elemPtr, elemType, ctx) {
					c.depth--
					return false
				}
			case reflect.Bool, reflect.String, reflect.Float64,
				reflect.Int, reflect.Int8, reflect.Int16, reflect.Int32, reflect.Int64,
				reflect.Uint, reflect.Uint8, reflect.Uint16, reflect.Uint32,
				reflect.Uint64, reflect.Uintptr:
				if !c.decodeScalarInto(elemPtr, elemKind, bits) {
					c.depth--
					return false
				}
			default:
				c.depth--
				return false
			}
		}
		n++
		c.skipWS()
		if c.i >= c.n {
			c.depth--
			return false
		}
		switch c.b[c.i] {
		case ',':
			c.i++
			c.skipWS()
			continue
		case ']':
			c.i++
			setDecodeSliceHeaderPtr(hdr, base, n, capacity)
			c.depth--
			// Keep zeroBacking reachable until the header has been written.
			_ = zeroBacking
			return true
		default:
			c.depth--
			return false
		}
	}
}

// allZeroBytes reports whether size bytes at p are all zero. A Go zero value
// has an all-zero representation, so a true result proves the value is zero;
// string padding with a nonzero byte can only cause a false negative, which
// falls back to the canonical pipeline.
func allZeroBytes(p unsafe.Pointer, size uintptr) bool {
	var off uintptr
	for ; off+8 <= size; off += 8 {
		if *(*uint64)(unsafe.Add(p, off)) != 0 {
			return false
		}
	}
	for ; off < size; off++ {
		if *(*byte)(unsafe.Add(p, off)) != 0 {
			return false
		}
	}
	return true
}

// tryOptimisticUnmarshal decodes b into out in one pass when out is a pointer
// to a supported plain struct or slice of structs. It reports true only after
// a complete decode. On false the target is unchanged and the caller runs the
// canonical pipeline.
func tryOptimisticUnmarshal(b []byte, out any, p *parser) bool {
	outType := reflect.TypeOf(out)
	if outType == nil || outType.Kind() != reflect.Pointer {
		return false
	}
	data := noEscapePtr(efaceDataPtr(out))
	if data == nil {
		return false
	}
	store := p.it.decodePlanStore()
	tw := noEscapePtr(efaceTypeWord(out))
	if store.optimisticWord != tw {
		store.optimisticWord = tw
		store.optimisticKind = optimisticRootNone
		store.optimisticPlan = nil
		store.optimisticSliceType = nil
		elem := outType.Elem()
		ctxPlans := decodeContext{plans: store}
		switch elem.Kind() {
		case reflect.Struct:
			if optimisticContainerType(elem, make(map[reflect.Type]bool, 8)) &&
				!optimisticAllStrings(elem) {
				store.optimisticKind = optimisticRootStruct
				store.optimisticPlan = ctxPlans.plan(elem)
			}
		case reflect.Slice:
			et := elem.Elem()
			okSlice := false
			switch et.Kind() {
			case reflect.Struct:
				okSlice = optimisticContainerType(et, make(map[reflect.Type]bool, 8))
			case reflect.Pointer:
				okSlice = et.Elem().Kind() == reflect.Struct &&
					optimisticContainerType(et.Elem(), make(map[reflect.Type]bool, 8))
			}
			if okSlice {
				store.optimisticKind = optimisticRootSlice
				store.optimisticSliceType = elem
				store.optimisticPlan = ctxPlans.plan(et)
			}
		case reflect.Interface:
			if elem.NumMethod() == 0 {
				store.optimisticKind = optimisticRootAny
			}
		case reflect.Map:
			if optimisticMapTypeOK(elem, make(map[reflect.Type]bool, 8)) {
				store.optimisticKind = optimisticRootMap
			}
		}
	}
	kind := store.optimisticKind
	if kind == optimisticRootNone {
		return false
	}
	c := obCursor{
		b:        b,
		n:        len(b),
		maxDepth: defaultMaxDepth,
		rawUTF8:  p.rawUTF8,
	}
	c.skipWS()
	if c.i >= c.n {
		return false
	}
	target := reflect.NewAt(outType.Elem(), data).Elem()
	switch kind {
	case optimisticRootStruct:
		if c.b[c.i] != '{' {
			return false
		}
		// Only an all-zero target takes this path. A pre-populated target has
		// merge semantics, and a failed optimistic attempt must not lose the
		// caller's existing values, so those cases use the canonical pipeline.
		if !allZeroBytes(data, outType.Elem().Size()) {
			return false
		}
	case optimisticRootSlice:
		if c.b[c.i] != '[' {
			return false
		}
		hdr := (*decodeSliceHeader)(data)
		if hdr.length != 0 || hdr.capacity != 0 || hdr.data != nil {
			return false
		}
	case optimisticRootAny:
		if !target.IsZero() {
			return false
		}
	case optimisticRootMap:
		if c.b[c.i] != '{' {
			return false
		}
		if !target.IsZero() {
			return false
		}
	}
	for i := 0; i < store.optimisticArenaN && i < len(store.optimisticArenas); i++ {
		store.optimisticArenas[i] = typedArenaEntry{}
	}
	store.optimisticArenaN = 0
	ctx := decodeContext{
		plans:       store,
		arenaHint:   decodeArenaHint(len(b)),
		jsonNumbers: true,
		strict:      true,
		copyRaw:     true,
		src:         b,
		typedArenas: store.optimisticArenas[:0],
	}
	ok := false
	switch kind {
	case optimisticRootStruct:
		ok = c.decodeStructValue(data, store.optimisticPlan, &ctx)
	case optimisticRootSlice:
		ok = c.decodeSlice(data, store.optimisticSliceType, &ctx)
	case optimisticRootAny:
		ok = c.decodeAnyField(data, &ctx)
	case optimisticRootMap:
		ok = c.decodeMapField(data, outType.Elem(), &ctx)
	}
	store.optimisticArenaN = min(len(ctx.typedArenas), len(store.optimisticArenas))
	if ok {
		c.skipWS()
		ok = c.i == c.n
	}
	if !ok {
		// The target started all zero. Restore that exact state before the
		// caller runs the canonical pipeline.
		target.SetZero()
		return false
	}
	return true
}
