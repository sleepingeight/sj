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
	// path is the full index sequence for fields that embedded structs promote.
	// It is nil for ordinary top-level fields.
	path    []int
	offset  uintptr
	typ     reflect.Type
	kind    reflect.Kind
	bits    int
	direct  bool
	keySafe bool
	// quoted marks a field with the encoding/json `,string` tag option.
	quoted bool
	// caseStrict marks a field with the `,case:strict` tag option. The option
	// excludes the field from case-insensitive name matching.
	caseStrict bool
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
}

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
	if p.numFields > 8 {
		size := 16
		for size < p.numFields*2 {
			size <<= 1
		}
		p.fieldSlots = make([]decodeFieldSlot, size)
		p.fieldMask = uint64(size - 1)
		for i, f := range p.planFields() {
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
	if len(fullIndex) != 1 {
		fp.path = fullIndex
		fp.offset = 0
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

// lookupFoldedField resolves a key by case-insensitive comparison. It
// prefers the first field in declaration order, exactly as encoding/json
// does.
func lookupFoldedField(fields []decodeFieldPlan, key []byte) int {
	for i := range fields {
		if !fields[i].caseStrict && foldedNameEqual(fields[i].name, key) {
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
