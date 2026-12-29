package decode

import (
	"bytes"
	"encoding/binary"
	"reflect"
	"unicode"
	"unicode/utf8"
	"unsafe"

	"github.com/sleepingeight/sj/internal/structfields"
)

// decodeContext holds type metadata for one call. Local state avoids global
// mutable state and shared locks. Small decode plans live inline in the
// context, so a typical Decode call needs no plan map allocation and no heap
// plan allocation per type.
const (
	decodeInlinePlans  = 2
	decodeInlineFields = 3
)

type decodePlanStore struct {
	plans      [decodeInlinePlans]decodePlan
	planCount  int
	extraPlans []*decodePlan
	// rootOutType caches the last decoded root slice pointer type and its
	// element plan. Repeated Decode calls then skip reflect.Type traversal and
	// plan lookup.
	rootOutType   reflect.Type
	rootTypeWord  unsafe.Pointer
	rootSliceType reflect.Type
	rootElemPlan  *decodePlan
	rootDirect    bool
	// planCache is a small direct-mapped lookup table with type word keys. Plan
	// ids do not change after assignment. A hit therefore returns directly and
	// does not scan the plan list of the store again for each nested value.
	planCacheKeys [64]unsafe.Pointer
	planCacheIDs  [64]int
	// Optimistic single-pass decode cache for the last root output type.
	optimisticWord      unsafe.Pointer
	optimisticKind      uint8
	optimisticPlan      *decodePlan
	optimisticSliceType reflect.Type
	// optimisticArenas backs the typed slice/pointer arena of an in-flight
	// optimistic call so that the scratch array does not escape per call.
	optimisticArenas [8]typedArenaEntry
	optimisticArenaN int
}

type decodeContext struct {
	plans     *decodePlanStore
	arena     []byte
	arenaHint int
	// jsonNumbers selects encoding/json semantics for numbers decoded into
	// interface targets: float64 and not the decode Number kinds.
	jsonNumbers bool
	// strict marks the encoding/json-compatible UnmarshalJSON decode. In this
	// mode, the code must validate token syntax for values that the decoder
	// skips when the grammar pre-pass does not cover it. Examples are unknown
	// fields, extra elements, and raw hooks.
	strict bool
	// copyRaw is set when the document bytes live in a recycled parser buffer.
	// Raw targets and standard UnmarshalJSON hooks must then receive copied
	// bytes, not a slice into that buffer.
	copyRaw bool
	// src holds the caller-owned input bytes for UnmarshalJSON after the code
	// removes the optional UTF-8 BOM. The offsets match it.b. When src is set,
	// UnmarshalJSON hooks receive a slice of src and not a copy of the recycled
	// parser buffer. This behavior matches encoding/json borrow semantics.
	src []byte
	// depth is the nesting depth of the value that the decoder is decoding. It
	// builds jsonValue handles for hooks and does not scan the document
	// again.
	depth int
	// typedArenas and byteArena share slice backings and pointer targets within
	// one decode call. For more details, see decode_arena.go.
	typedArenas []typedArenaEntry
	byteArena   []byte
	byteUsed    int
	byteChunk   int
	// Interface boxing arenas. For more details, see decode_interface_arena.go.
	stringBoxes boxArena[stringBox]
	sliceBoxes  boxArena[sliceAnyBox]
	floatBoxes  boxArena[float64]
	intBoxes    boxArena[int64]
	uintBoxes   boxArena[uint64]
	anySliceR   []any
	anyChunk    int
}

type decodeFieldPlan struct {
	name     string
	nameLen  int
	nameWord uint64
	// namePrefix holds the first up to eight bytes of the field name for
	// names longer than eight bytes, so lookupKey can reject a non-matching
	// key without hashing it.
	namePrefix uint64
	// path is the full index sequence for fields that embedded structs promote.
	// It is nil for ordinary top-level fields.
	path    []int
	offset  uintptr
	typ     reflect.Type
	kind    reflect.Kind
	bits    int
	direct  bool
	keySafe bool
	// keyRaw marks a field whose JSON name is printable ASCII without quote
	// or backslash, so raw input key bytes can be compared to the name
	// directly without scanning for escapes.
	keyRaw bool
	// quoted marks a field with the encoding/json `,string` tag option.
	quoted bool
	// caseStrict marks a field with the `,case:strict` tag option. The option
	// excludes the field from case-insensitive name matching.
	caseStrict bool
	// foldASCII marks a field whose name is ASCII. foldWord is then the first
	// eight bytes of the ASCII case-folded name, zero padded. The folded hash
	// table of the plan and the linear fallback compare these words.
	foldASCII bool
	foldWord  uint64
	// foldMatch marks a field with a raw ASCII name of at most eight bytes
	// whose folded name is unique among the plan's fields. matchExpectedKey can
	// then accept a case-insensitive key for it directly, because no other
	// field's exact name can shadow the folded match.
	foldMatch bool
	// Precomputed dispatch facts. decodeStructPtrAtBody runs once per field of
	// each decoded element. The plan build therefore resolves the
	// reflect.Type.Elem/Kind calls, the nested-float chain probe, and the map key
	// classification in advance.
	elemStruct     bool         // slice element kind is struct
	elemFloatND    bool         // slice chain ends in float64 (nested float decoder)
	sliceElem      reflect.Type // slice element type
	ptrStruct      bool         // pointer element kind is struct
	ptrElem        reflect.Type // pointer element type when ptrStruct
	mapKeyKind     mapKeyKind   // map key classification
	emptyInterface bool         // interface with no methods (any)
	// hook marks a field whose type decodes through a json.Unmarshaler method
	// (encoding/json's custom-hook contract).
	hook bool
	// obMode selects how the optimistic single-pass decoder handles this field.
	obMode obFieldMode
}

// obFieldMode selects how the optimistic single-pass decoder decodes one
// field.
type obFieldMode uint8

const (
	// obModeDirect decodes the field with the obCursor field switch.
	obModeDirect obFieldMode = iota
	// obModeHook calls a json.Unmarshaler directly on the raw value span.
	obModeHook
	// obModeHookPtr is obModeHook for a pointer field whose pointer type
	// implements json.Unmarshaler: null clears the pointer without a call.
	obModeHookPtr
	// obModeRawMessage copies the raw value span into a RawMessage field.
	obModeRawMessage
	// obModeQuoted decodes a `,string` tagged field through a wrapper struct.
	obModeQuoted
	// obModeDelegate decodes the field through the canonical pipeline on its
	// raw value span.
	obModeDelegate
)

// decodeFieldSlot is one open-addressing entry with a JSON field name key.
// field is the index into the fields of the plan plus one. Zero marks an
// empty slot.
type decodeFieldSlot struct {
	word    uint64
	nameLen uint32
	field   uint32
}

type decodePlan struct {
	t            reflect.Type
	tWord        unsafe.Pointer
	size         uintptr
	kind         reflect.Kind
	custom       bool
	isNumber     bool
	isRawString  bool
	isRawMessage bool
	// fields is allocated only when the struct has more than
	// decodeInlineFields exported fields. Otherwise inlineFields holds them.
	fields       []decodeFieldPlan
	inlineFields [decodeInlineFields]decodeFieldPlan
	numFields    int
	fieldSlots   []decodeFieldSlot
	fieldMask    uint64
	// foldSlots maps the ASCII case-folded field name to a field index. It
	// exists for the same structs as fieldSlots. foldIncomplete marks a plan
	// with a non-ASCII field name; folded lookups then use the linear scan.
	foldSlots      []decodeFieldSlot
	foldMask       uint64
	foldIncomplete bool
	// foldFirstLo and foldFirstHi hold one bit per possible folded first byte
	// of a field name that can match by case-insensitive comparison. A key
	// whose first byte folds to a value without a bit set cannot match any
	// field. Both are all ones while foldIncomplete is set.
	foldFirstLo uint64
	foldFirstHi uint64
	// minNameLen and maxNameLen bound the byte length of field names. ASCII
	// folding preserves byte length, so an ASCII key outside this range can
	// match only when a non-ASCII field name exists (foldIncomplete).
	minNameLen   int
	maxNameLen   int
	allDirect    bool
	hasDirectStr bool
	rawFloatFast bool
	// hasPromoted marks structs that have fields promoted from embedded structs.
	hasPromoted bool
	// canonicalDirect marks small direct structs with fields that are all safe
	// short ASCII keys of kind string or float64. The canonical-order indexed
	// decoder can then try its tight loop and not fail in the middle of an
	// element.
	canonicalDirect bool
	noPointers      bool
	// smallArrayTypes caches the typed backing-array types that the direct
	// struct decoder uses for small root arrays. The cache avoids both the
	// extra reflect.MakeSlice header allocation and repeated ArrayOf lookups.
	smallArrayTypes [decodeSmallSliceArrayMax + 1]reflect.Type
	// combinedSliceArenaTypes caches backing types with one allocation for small
	// direct structs with string fields. Each backing has an element array
	// followed by a pointer-free byte tail that holds the copied string bytes.
	// The GC pointer map for the combined allocation covers only the element
	// array.
	combinedSliceArenaTypes [decodeSmallSliceArrayMax + 1]reflect.Type
	// align is t.Align(). The code uses it to align carved pointer-free
	// backings.
	align uintptr
	// arenaChunkTypes caches [count]t array types for arena chunks.
	arenaChunkTypes map[int]reflect.Type
}

// fieldNameWord packs up to the first eight name bytes into a word.
func fieldNameWord(name string) uint64 {
	var w uint64
	n := min(len(name), 8)
	for i := range n {
		w |= uint64(name[i]) << (8 * uint(i))
	}
	return w
}

func fieldNameHashString(name string) uint64 {
	return fieldNameHashBytes([]byte(name))
}

func fieldNameHashBytes(b []byte) uint64 {
	h := uint64(0xcbf29ce484222325)
	for len(b) >= 8 {
		w := binary.LittleEndian.Uint64(b)
		h = (h ^ w) * 0x100000001b3
		b = b[8:]
	}
	if len(b) > 0 {
		var w uint64
		for i, c := range b {
			w |= uint64(c) << (8 * uint(i))
		}
		h = (h ^ w) * 0x100000001b3
	}
	h ^= h >> 33
	h *= 0xff51afd7ed558ccd
	h ^= h >> 33
	return h
}

// lookupField resolves a raw JSON key to a field index, or -1.
func (p *decodePlan) lookupField(key []byte) int {
	slots := p.fieldSlots
	if len(slots) == 0 {
		return -1
	}
	keyLen := len(key)
	mask := p.fieldMask
	slot := fieldNameHashBytes(key) & mask
	var word uint64
	if keyLen >= 8 {
		word = binary.LittleEndian.Uint64(key)
	} else {
		for i, c := range key {
			word |= uint64(c) << (8 * uint(i))
		}
	}
	for {
		s := &slots[slot]
		if s.field == 0 {
			return -1
		}
		if int(s.nameLen) == keyLen && s.word == word {
			field := int(s.field) - 1
			if keyLen <= 8 || equalStringBytes(p.planFields()[field].name, key) {
				return field
			}
		}
		slot = (slot + 1) & mask
	}
}

// lookupFieldWord resolves a key of up to eight bytes whose packed bytes are
// word. It hashes the packed word directly, matching fieldNameHashBytes.
func (p *decodePlan) lookupFieldWord(word uint64, keyLen int) int {
	slots := p.fieldSlots
	if len(slots) == 0 {
		return -1
	}
	h := (uint64(0xcbf29ce484222325) ^ word) * 0x100000001b3
	h ^= h >> 33
	h *= 0xff51afd7ed558ccd
	h ^= h >> 33
	mask := p.fieldMask
	for slot := h & mask; ; slot = (slot + 1) & mask {
		s := &slots[slot]
		if s.field == 0 {
			return -1
		}
		if int(s.nameLen) == keyLen && s.word == word {
			return int(s.field) - 1
		}
	}
}

func (p *decodePlan) planFields() []decodeFieldPlan {
	if p.fields != nil {
		return p.fields
	}
	return p.inlineFields[:p.numFields]
}

// planFor returns a handle to the cached plan for t. It returns an index and
// not a pointer into the store. The decode context then stays on the stack of
// the caller when the caller uses the plan locally.
func (s *decodePlanStore) planFor(t reflect.Type) int {
	tw := typeWordOf(t)
	if tw == nil {
		return 0
	}
	slot := (uintptr(tw) >> 4) & 63
	if s.planCacheKeys[slot] == tw {
		return s.planCacheIDs[slot]
	}
	id := -1
	for i := 0; i < s.planCount; i++ {
		if s.plans[i].tWord == tw {
			id = i
			break
		}
	}
	if id < 0 {
		for i, p := range s.extraPlans {
			if p.tWord == tw {
				id = len(s.plans) + i
				break
			}
		}
	}
	if id < 0 {
		tmpl := planTemplateFor(t)
		if s.planCount < len(s.plans) {
			id = s.planCount
			s.planCount++
			s.plans[id] = *tmpl
		} else {
			extra := new(decodePlan)
			*extra = *tmpl
			s.extraPlans = append(s.extraPlans, extra)
			id = len(s.plans) + len(s.extraPlans) - 1
		}
	}
	s.planCacheKeys[slot] = tw
	s.planCacheIDs[slot] = id
	return id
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
		tWord:        typeWordOf(t),
		size:         t.Size(),
		kind:         t.Kind(),
		isNumber:     t == stdNumberType,
		isRawString:  t == rawStringType,
		isRawMessage: t == rawMsgType,
		noPointers:   !typeHasPointers(t),
		align:        uintptr(t.Align()),
	}
	if t.PkgPath() != "" && reflect.PointerTo(t).Implements(unmarshalJSONTy) {
		p.custom = true
	}
	if p.kind != reflect.Struct {
		return
	}
	p.allDirect = true
	for _, f := range structfields.Collect(t) {
		fp := makeDecodeFieldPlan(f)
		if len(fp.path) > 1 {
			p.hasPromoted = true
			fp.direct = false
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
	if p.numFields > 0 {
		fields := p.planFields()
		allFoldASCII := true
		for i := range fields {
			if !fields[i].foldASCII {
				allFoldASCII = false
				break
			}
		}
		if allFoldASCII {
			for i := range fields {
				f := &fields[i]
				if f.caseStrict || !f.foldASCII || !f.keyRaw || f.nameLen == 0 || f.nameLen > 8 {
					continue
				}
				unique := true
				for j := range fields {
					if j == i {
						continue
					}
					if fields[j].nameLen == f.nameLen && fields[j].foldWord == f.foldWord {
						unique = false
						break
					}
				}
				f.foldMatch = unique
			}
		}
		var lo, hi uint64
		incomplete := false
		p.minNameLen = len(fields[0].name)
		p.maxNameLen = p.minNameLen
		for i := range fields {
			f := &fields[i]
			if l := len(f.name); l < p.minNameLen {
				p.minNameLen = l
			} else if l > p.maxNameLen {
				p.maxNameLen = l
			}
			if f.caseStrict {
				continue
			}
			if !f.foldASCII || f.nameLen == 0 {
				incomplete = true
				continue
			}
			c := f.name[0]
			if 'a' <= c && c <= 'z' {
				c -= 'a' - 'A'
			}
			if c < 64 {
				lo |= 1 << uint(c)
			} else {
				hi |= 1 << uint(c-64)
			}
		}
		if incomplete {
			p.foldIncomplete = true
			lo, hi = ^uint64(0), ^uint64(0)
		}
		p.foldFirstLo = lo
		p.foldFirstHi = hi
	}
	if p.numFields > 8 {
		size := 16
		for size < p.numFields*2 {
			size <<= 1
		}
		p.fieldSlots = make([]decodeFieldSlot, size)
		p.fieldMask = uint64(size - 1)
		fields := p.planFields()
		for i, f := range fields {
			h := fieldNameHashString(f.name)
			slot := h & p.fieldMask
			for p.fieldSlots[slot].field != 0 {
				slot = (slot + 1) & p.fieldMask
			}
			p.fieldSlots[slot] = decodeFieldSlot{
				word:    fieldNameWord(f.name),
				nameLen: uint32(len(f.name)),
				field:   uint32(i + 1),
			}
		}
		foldSlots := make([]decodeFieldSlot, size)
		foldMask := uint64(size - 1)
		anyFold := false
		for i := range fields {
			f := &fields[i]
			if f.caseStrict {
				continue
			}
			if !f.foldASCII {
				p.foldIncomplete = true
				continue
			}
			anyFold = true
			folded := foldPlanName([]byte(f.name))
			h := fieldNameHashBytes(folded)
			slot := h & foldMask
			dup := false
			for foldSlots[slot].field != 0 {
				ex := int(foldSlots[slot].field) - 1
				if foldSlots[slot].nameLen == uint32(f.nameLen) &&
					foldSlots[slot].word == f.foldWord &&
					(f.nameLen <= 8 ||
						bytes.Equal(foldPlanName([]byte(fields[ex].name)), folded)) {
					dup = true
					break
				}
				slot = (slot + 1) & foldMask
			}
			if !dup {
				foldSlots[slot] = decodeFieldSlot{
					word:    f.foldWord,
					nameLen: uint32(f.nameLen),
					field:   uint32(i + 1),
				}
			}
		}
		if anyFold && !p.foldIncomplete {
			p.foldSlots = foldSlots
			p.foldMask = foldMask
		}
	}
	if p.allDirect && p.numFields > 0 && p.numFields <= maxDirectFields {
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

// makeDecodeFieldPlan builds the plan entry for one leaf struct field.
func makeDecodeFieldPlan(f structfields.Field) decodeFieldPlan {
	sf, name, fullIndex := f.StructField, f.Name, f.Index
	fieldCustom := fieldImplementsJSONHook(sf.Type)
	isNumberField := sf.Type == stdNumberType
	quoted := !fieldCustom && f.Quoted
	fp := decodeFieldPlan{
		name:       name,
		nameLen:    len(name),
		offset:     sf.Offset,
		typ:        sf.Type,
		kind:       sf.Type.Kind(),
		quoted:     quoted,
		caseStrict: f.CaseStrict,
	}
	if fieldCustom && !isNumberField && sf.Type != rawMsgType && sf.Type != rawStringType {
		fp.hook = true
	}
	if len(fullIndex) != 1 {
		fp.path = fullIndex
		fp.offset = 0
	}
	if fp.nameLen > 8 {
		fp.namePrefix = fieldNameWord(name)
	}
	if fp.nameLen > 0 {
		ascii := true
		raw := true
		for k := 0; k < fp.nameLen; k++ {
			c := name[k]
			if c >= utf8.RuneSelf {
				ascii = false
				raw = false
				break
			}
			if c < 0x20 || c == '"' || c == '\\' {
				raw = false
			}
		}
		fp.keyRaw = raw
		if ascii {
			fp.foldASCII = true
			var fw uint64
			for k := 0; k < fp.nameLen && k < 8; k++ {
				c := name[k]
				if 'a' <= c && c <= 'z' {
					c -= 'a' - 'A'
				}
				fw |= uint64(c) << (8 * uint(k))
			}
			fp.foldWord = fw
		}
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
		fp.bits = sf.Type.Bits()
	}
	switch fp.kind {
	case reflect.Pointer:
		if et := sf.Type.Elem(); et.Kind() == reflect.Struct {
			fp.ptrStruct = true
			fp.ptrElem = et
		}
	case reflect.Slice:
		et := sf.Type.Elem()
		fp.sliceElem = et
		fp.elemStruct = et.Kind() == reflect.Struct
		fp.elemFloatND = nestedFloatSliceType(sf.Type)
	case reflect.Map:
		fp.mapKeyKind = mapKeyKindOf(sf.Type.Key())
	case reflect.Interface:
		fp.emptyInterface = sf.Type.NumMethod() == 0
	}
	if len(fullIndex) == 1 {
		switch fp.kind {
		case reflect.Bool, reflect.String, reflect.Float64,
			reflect.Int, reflect.Int8, reflect.Int16, reflect.Int32, reflect.Int64,
			reflect.Uint, reflect.Uint8, reflect.Uint16, reflect.Uint32,
			reflect.Uint64, reflect.Uintptr:
			fp.direct = !fieldCustom && !isNumberField && !quoted
		}
	}
	fp.obMode = optimisticFieldMode(&fp)
	return fp
}

// foldPlanName returns the canonical case-folded form of a JSON field name.
// It is identical to foldName in encoding/json. ASCII bytes fold to upper
// case. Multi-byte runes fold through unicode.SimpleFold.
func foldPlanName(in []byte) []byte {
	var arr [32]byte
	return appendFoldPlanName(arr[:0], in)
}

func appendFoldPlanName(out, in []byte) []byte {
	for i := 0; i < len(in); {
		if c := in[i]; c < utf8.RuneSelf {
			if 'a' <= c && c <= 'z' {
				c -= 'a' - 'A'
			}
			out = append(out, c)
			i++
			continue
		}
		r, n := utf8.DecodeRune(in[i:])
		out = utf8.AppendRune(out, foldPlanRune(r))
		i += n
	}
	return out
}

func foldPlanRune(r rune) rune {
	for {
		r2 := unicode.SimpleFold(r)
		if r2 <= r {
			return r2
		}
		r = r2
	}
}

// foldedNameEqual reports whether foldName(name) == foldName(key).
func foldedNameEqual(name string, key []byte) bool {
	a := []byte(name)
	for i, j := 0, 0; ; i, j = i+1, j+1 {
		if i >= len(a) || j >= len(key) {
			return i >= len(a) && j >= len(key)
		}
		ca, cb := a[i], key[j]
		if ca < utf8.RuneSelf && cb < utf8.RuneSelf {
			if ca != cb {
				if 'a' <= ca && ca <= 'z' {
					ca -= 'a' - 'A'
				}
				if 'a' <= cb && cb <= 'z' {
					cb -= 'a' - 'A'
				}
				if ca != cb {
					return false
				}
			}
			continue
		}
		// Fall back to full foldName comparison for non-ASCII bytes.
		return bytes.Equal(foldPlanName(a), foldPlanName(key))
	}
}

// asciiFoldWord upper-cases every ASCII letter byte in w in parallel. Bytes
// outside 'a'..'z' pass through unchanged. The caller guarantees that every
// byte is ASCII (its high bit is clear).
//
// The comparisons set the high bit of each byte lane whose value reaches the
// subtrahend. The caller's high bits stay set in the minuend, so no lane
// borrows into the next one and every flag belongs to its own byte.
func asciiFoldWord(w uint64) uint64 {
	x := w | swarHighs
	geA := (x - 0x6161616161616161) & swarHighs
	geBrace := (x - 0x7b7b7b7b7b7b7b7b) & swarHighs
	return w ^ ((geA & ^geBrace) >> 2)
}

// foldedKeyWord packs the ASCII case-folded form of the key bytes that w
// holds. ok is false for a key that is not ASCII, or for a key of more than
// eight bytes, and the caller then resolves the key from its bytes.
func foldedKeyWord(w uint64, keyLen int) (uint64, bool) {
	if keyLen <= 0 || keyLen > 8 {
		return 0, false
	}
	w &= lowByteMask[keyLen]
	if w&swarHighs != 0 {
		return 0, false
	}
	return asciiFoldWord(w), true
}

// asciiWord packs the first up-to-eight bytes of key into a little-endian
// word. ok is false when a byte is not ASCII.
func asciiWord(key []byte) (uint64, bool) {
	var w uint64
	for i, c := range key {
		if c >= utf8.RuneSelf {
			return 0, false
		}
		w |= uint64(c) << (8 * uint(i))
	}
	return w, true
}

// lookupFoldedField resolves a key by case-insensitive comparison. It
// prefers the first field in declaration order, exactly as encoding/json
// does.
func lookupFoldedField(fields []decodeFieldPlan, key []byte) int {
	keyLen := len(key)
	w, ascii := asciiWord(key)
	if !ascii {
		for i := range fields {
			if !fields[i].caseStrict && foldedNameEqual(fields[i].name, key) {
				return i
			}
		}
		return -1
	}
	if keyLen <= 8 {
		fw := asciiFoldWord(w) & lowByteMask[keyLen]
		for i := range fields {
			f := &fields[i]
			if f.caseStrict {
				continue
			}
			if !f.foldASCII {
				if foldedNameEqual(f.name, key) {
					return i
				}
				continue
			}
			if f.nameLen == keyLen && f.foldWord == fw {
				return i
			}
		}
		return -1
	}
	first := asciiFoldWord(w)
	for i := range fields {
		f := &fields[i]
		if f.caseStrict {
			continue
		}
		if !f.foldASCII {
			if foldedNameEqual(f.name, key) {
				return i
			}
			continue
		}
		if f.nameLen == keyLen && f.foldWord == first &&
			foldedNameEqual(f.name, key) {
			return i
		}
	}
	return -1
}

// mayFoldKey reports whether a key with these bytes can match some field by
// case-insensitive comparison. A non-ASCII first byte may fold to an ASCII
// letter, so it passes and takes the general path.
func (p *decodePlan) mayFoldKey(key []byte) bool {
	if len(key) == 0 {
		return true
	}
	c := key[0]
	if c >= utf8.RuneSelf {
		return true
	}
	if 'a' <= c && c <= 'z' {
		c -= 'a' - 'A'
	}
	if c < 64 {
		return p.foldFirstLo&(1<<uint(c)) != 0
	}
	return p.foldFirstHi&(1<<uint(c-64)) != 0
}

// lookupFolded resolves a key by case-insensitive comparison through the
// plan's folded hash table. It falls back to the linear scan for structs with
// non-ASCII field names or for a non-ASCII key.
func (p *decodePlan) lookupFolded(key []byte) int {
	if !p.foldIncomplete && (len(key) < p.minNameLen || len(key) > p.maxNameLen) {
		ascii := true
		for _, c := range key {
			if c >= utf8.RuneSelf {
				ascii = false
				break
			}
		}
		if ascii {
			return -1
		}
	}
	if !p.mayFoldKey(key) {
		return -1
	}
	slots := p.foldSlots
	if slots == nil || p.foldIncomplete {
		return lookupFoldedField(p.planFields(), key)
	}
	fields := p.planFields()
	keyLen := len(key)
	if keyLen == 0 {
		return lookupFoldedField(fields, key)
	}
	var firstWord uint64
	var hash uint64
	if keyLen <= 8 {
		w, ok := asciiWord(key)
		if !ok {
			return lookupFoldedField(fields, key)
		}
		firstWord = asciiFoldWord(w)
		h := (uint64(0xcbf29ce484222325) ^ firstWord) * 0x100000001b3
		h ^= h >> 33
		h *= 0xff51afd7ed558ccd
		h ^= h >> 33
		hash = h
	} else {
		for _, c := range key {
			if c >= utf8.RuneSelf {
				return lookupFoldedField(fields, key)
			}
		}
		h := uint64(0xcbf29ce484222325)
		b := key
		for len(b) >= 8 {
			w := asciiFoldWord(binary.LittleEndian.Uint64(b))
			if len(b) == keyLen {
				firstWord = w
			}
			h = (h ^ w) * 0x100000001b3
			b = b[8:]
		}
		if len(b) > 0 {
			var w uint64
			for i, c := range b {
				w |= uint64(c) << (8 * uint(i))
			}
			h = (h ^ asciiFoldWord(w)) * 0x100000001b3
		}
		h ^= h >> 33
		h *= 0xff51afd7ed558ccd
		h ^= h >> 33
		hash = h
	}
	mask := p.foldMask
	slot := hash & mask
	for {
		s := &slots[slot]
		if s.field == 0 {
			return -1
		}
		if int(s.nameLen) == keyLen && s.word == firstWord {
			field := int(s.field) - 1
			if keyLen <= 8 || foldedNameEqual(fields[field].name, key) {
				return field
			}
		}
		slot = (slot + 1) & mask
	}
}

// lookupFoldedWord resolves a key of up to eight ASCII bytes whose packed
// case-folded form is fw. It answers from the folded hash table when the plan
// has one, and otherwise scans the fields. It returns -1 when no field
// matches.
func (p *decodePlan) lookupFoldedWord(fw uint64, keyLen int) int {
	if !p.foldIncomplete && (keyLen < p.minNameLen || keyLen > p.maxNameLen) {
		return -1
	}
	if keyLen > 0 && byte(fw) < utf8.RuneSelf {
		c := byte(fw)
		if 'a' <= c && c <= 'z' {
			c -= 'a' - 'A'
		}
		if c < 64 {
			if p.foldFirstLo&(1<<uint(c)) == 0 {
				return -1
			}
		} else if p.foldFirstHi&(1<<uint(c-64)) == 0 {
			return -1
		}
	}
	fields := p.planFields()
	if slots := p.foldSlots; slots != nil {
		h := (uint64(0xcbf29ce484222325) ^ fw) * 0x100000001b3
		h ^= h >> 33
		h *= 0xff51afd7ed558ccd
		h ^= h >> 33
		mask := p.foldMask
		for slot := h & mask; ; slot = (slot + 1) & mask {
			s := &slots[slot]
			if s.field == 0 {
				return -1
			}
			if int(s.nameLen) == keyLen && s.word == fw {
				return int(s.field) - 1
			}
		}
	}
	for i := range fields {
		f := &fields[i]
		// A field name with a non-ASCII byte cannot equal an ASCII key, so it
		// needs no comparison here.
		if !f.caseStrict && f.foldASCII && f.nameLen == keyLen && f.foldWord == fw {
			return i
		}
	}
	return -1
}

func (c *decodeContext) planAt(id int) *decodePlan {
	s := c.plans
	if id < len(s.plans) {
		return &s.plans[id]
	}
	return s.extraPlans[id-len(s.plans)]
}

// plan returns the cached plan for t.
func (c *decodeContext) plan(t reflect.Type) *decodePlan {
	return c.planAt(c.planFor(t))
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
	if len(b) == 0 {
		return true
	}
	return unsafe.String(unsafe.SliceData(b), len(b)) == s
}
