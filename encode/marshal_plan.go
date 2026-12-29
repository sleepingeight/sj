package encode

import (
	"bytes"
	"encoding/binary"
	"reflect"
	"runtime"
	"slices"
	"sync"
	"sync/atomic"
	"time"
	"unsafe"

	"github.com/sleepingeight/sj/internal/structfields"
)

type marshalTypeSet struct {
	rawJSON reflect.Type
	json    reflect.Type
	time    reflect.Type
	timePtr reflect.Type
	number  reflect.Type
}

var marshalTypes atomic.Pointer[marshalTypeSet]

func loadMarshalTypes() *marshalTypeSet {
	if ts := marshalTypes.Load(); ts != nil {
		return ts
	}
	ts := &marshalTypeSet{
		rawJSON: reflect.TypeFor[rawJSONMarshaler](),
		json:    reflect.TypeFor[jsonMarshaler](),
		time:    reflect.TypeFor[time.Time](),
		timePtr: reflect.TypeFor[*time.Time](),
		number:  stdNumberType,
	}
	if marshalTypes.CompareAndSwap(nil, ts) {
		return ts
	}
	return marshalTypes.Load()
}

const (
	sliceFastBytes uint8 = iota + 1
	sliceFastPrimitive
)

// marshalOp is the resolved encoding action for a marshalPlan. The code
// computes it once per type so the encoder dispatches with a single switch.
type marshalOp uint8

const (
	opPointer marshalOp = iota + 1
	opInterface
	opRaw
	opNumber
	opTime
	opTimePtr
	opHook
	opText
	opBool
	opString
	opInt
	opUint
	opFloat32
	opFloat64
	opSlice
	opArray
	opMap
	opStruct
)

// marshalPlan caches the reflection work for the encoding of a Go type: hook
// and text-marshaler presence, pre-encoded struct member names, and element plans.
type marshalPlan struct {
	typ  reflect.Type
	kind reflect.Kind
	// typePtr holds the runtime type descriptor address of typ, which keys the
	// direct-mapped plan cache.
	typePtr uintptr

	rawType   bool
	isNumber  bool
	isTime    bool
	isTimePtr bool

	valueRaw  bool
	valueJSON bool
	addrRaw   bool
	addrJSON  bool
	valueText bool
	addrText  bool

	fields []marshalField

	elemPlan      *marshalPlan
	sliceFast     uint8
	sliceElemKind reflect.Kind
	arrayFast     bool
	arrayElemKind reflect.Kind
	sliceElemSize uintptr
	arrayElemSize uintptr
	arrayLen      int

	mapSupported bool
	mapKeyKind   reflect.Kind
	mapKeyText   bool
	mapKeyType   reflect.Type
	mapElemType  reflect.Type
	mapKeySize   uintptr
	mapElemSize  uintptr

	direct   bool
	hasPath  bool
	maxBytes int

	// ifaceNonEmpty marks an interface type with methods. Such a value opens with
	// an itab word, not a type word. The encoder therefore recovers the dynamic
	// value through reflection and does not read an eface header.
	ifaceNonEmpty bool

	op     marshalOp
	baseOp marshalOp

	// pureState caches whether the encoder can run user code for this plan: 0 is
	// unknown, 1 pure, 2 impure.
	pureState atomic.Uint32
}

// planPathStep is one field offset along a promoted field path. deref marks
// an embedded pointer that the code must dereference and skip when nil.
// Field option bits used by the struct loop.
const (
	fieldOmitEmpty uint8 = 1 << iota
	fieldOmitZero
	// fieldSlow marks a field the struct loop writes through the generic
	// path: its key has no inline two-word form or its value is quoted.
	fieldSlow
)

type planPathStep struct {
	offset uintptr
	deref  bool
}

type marshalField struct {
	// The fields the write path reads come first so that a single cache line
	// holds the preloaded key words, the value plan, the field offset, the
	// resolved op, and the option flags. The key slices and the promoted-field
	// path stay off that line.
	//
	// keyWord0 through keyWord3 hold keyComma as four little-endian words padded
	// with zeros past its end.
	keyWord0 uint64
	keyWord1 uint64
	keyWord2 uint64
	keyWord3 uint64
	// plan describes how to encode the field value.
	plan *marshalPlan
	// offset is the byte offset of the field within its struct.
	offset uintptr
	// op is plan.op copied here, so the struct loop dispatches on the field
	// without first loading the plan.
	op marshalOp
	// opts holds the field option bits. Zero is the common plain field: the
	// struct loop then skips every option test and writes the key words.
	opts uint8
	// keyWordLen is the byte length of keyComma when its bytes equal the plain
	// and raw key forms and fit in four words; zero asks the caller to use the
	// pre-encoded key slice path.
	keyWordLen uint8
	// omitEmpty, omitZero, quoted, and quoteKind hold the field options.
	omitEmpty bool
	omitZero  bool
	quoted    bool
	quoteKind reflect.Kind
	quotePtr  bool
	zeroMode  zeroMode
	// keyComma is the pre-encoded `,"name":` with HTML escaping enabled. The
	// first field uses keyComma[1:] to omit the comma at the start.
	keyComma []byte
	// keyCommaPlain is the pre-encoded key when HTML escaping is off and its
	// bytes differ from keyComma. A nil value means keyComma serves both.
	keyCommaPlain []byte
	// keyCommaRaw is the pre-encoded key with only JSON syntax escape. MarshalFast
	// uses it when it differs from keyCommaPlain and keyComma. A nil value means
	// keyCommaPlain or keyComma already is the raw form.
	keyCommaRaw []byte
	// path is non-nil for fields promoted from embedded structs.
	path []planPathStep
}

// keyFor returns the pre-encoded `,"name":` key for the value of escapeHTML.
func (f *marshalField) keyFor(escapeHTML bool) []byte {
	if !escapeHTML && f.keyCommaPlain != nil {
		return f.keyCommaPlain
	}
	return f.keyComma
}

// keyForRaw returns the pre-encoded key with only JSON syntax escaping.
func (f *marshalField) keyForRaw() []byte {
	if f.keyCommaRaw != nil {
		return f.keyCommaRaw
	}
	if f.keyCommaPlain != nil {
		return f.keyCommaPlain
	}
	return f.keyComma
}

// keyField returns the pre-encoded `,"name":` key for o's string mode.
func (o *marshalOut) keyField(f *marshalField) []byte {
	if o.fastStrings {
		return f.keyForRaw()
	}
	return f.keyFor(o.escapeHTML)
}

var marshalPlanCache sync.Map // map[reflect.Type]*marshalPlan

// planFastCache is a direct-mapped cache in front of marshalPlanCache. The
// runtime type descriptor address keys each slot; the common repeated type
// hits without a map hash or interface boxing.
const planFastCacheSize = 1024

var planFastCache [planFastCacheSize]atomic.Pointer[marshalPlan]

func planFastIndex(ptr uintptr) uintptr {
	return (ptr>>4 ^ ptr>>14) & (planFastCacheSize - 1)
}

func marshalPlanFor(t reflect.Type) *marshalPlan {
	tp := uintptr((*efaceHeader)(unsafe.Pointer(&t)).data)
	slot := &planFastCache[planFastIndex(tp)]
	if p := slot.Load(); p != nil && p.typePtr == tp {
		return p
	}
	return marshalPlanSlow(t, slot)
}

//go:noinline
func marshalPlanSlow(t reflect.Type, slot *atomic.Pointer[marshalPlan]) *marshalPlan {
	if p, ok := marshalPlanCache.Load(t); ok {
		mp := p.(*marshalPlan)
		slot.Store(mp)
		return mp
	}
	seen := make(map[reflect.Type]*marshalPlan)
	p := buildMarshalPlan(t, seen)
	for typ, bp := range seen {
		bp.typePtr = uintptr((*efaceHeader)(unsafe.Pointer(&typ)).data)
		marshalPlanCache.LoadOrStore(typ, bp)
	}
	slot.Store(p)
	return p
}

// buildFieldPath resolves the byte offsets and pointer dereferences from
// root t to the field at index.
func buildFieldPath(root reflect.Type, index []int) []planPathStep {
	steps := make([]planPathStep, 0, len(index))
	cur := root
	for k, idx := range index {
		for cur.Kind() == reflect.Pointer {
			cur = cur.Elem()
		}
		sf := cur.Field(idx)
		step := planPathStep{offset: sf.Offset}
		if k < len(index)-1 && sf.Type.Kind() == reflect.Pointer {
			step.deref = true
		}
		steps = append(steps, step)
		cur = sf.Type
	}
	return steps
}

func buildMarshalPlan(t reflect.Type, seen map[reflect.Type]*marshalPlan) *marshalPlan {
	if p, ok := seen[t]; ok {
		return p
	}
	types := loadMarshalTypes()
	p := &marshalPlan{
		typ:      t,
		kind:     t.Kind(),
		typePtr:  uintptr((*efaceHeader)(unsafe.Pointer(&t)).data),
		direct:   typeIsDirectIface(t),
		maxBytes: -1,
	}
	seen[t] = p
	p.rawType = t == rawMessageType || t == rawStringType ||
		(t.Kind() == reflect.Slice && t.Elem().Kind() == reflect.Uint8 &&
			t.PkgPath() == "github.com/go-json-experiment/json/jsontext" &&
			t.Name() == "Value")
	p.isNumber = t == types.number
	p.isTime = t == types.time
	p.isTimePtr = t == types.timePtr
	if p.rawType || p.isNumber || p.isTime || p.isTimePtr {
		resolveMarshalOp(p)
		return p
	}
	if t.Kind() == reflect.Interface {
		p.ifaceNonEmpty = t.NumMethod() > 0
	}
	if t.Kind() != reflect.Interface {
		p.valueRaw = t.Implements(types.rawJSON)
		p.valueJSON = t.Implements(types.json)
		p.valueText = t.Implements(textMarshalerType)
		if t.Kind() != reflect.Pointer {
			pt := reflect.PointerTo(t)
			p.addrRaw = pt.Implements(types.rawJSON)
			p.addrJSON = pt.Implements(types.json)
			p.addrText = pt.Implements(textMarshalerType)
		}
	}
	// A struct that embeds time.Time by value at offset 0 and inherits
	// MarshalJSON from it (a compiler-generated wrapper method) encodes to
	// the same bytes as the embedded time.Time. Write it through the time
	// path so no per-value []byte allocation and MarshalJSON call is needed.
	if p.valueJSON && !p.valueRaw && t.Kind() == reflect.Struct &&
		embeddedTime(t, types.time, types.json) {
		p.isTime = true
	} else if p.valueJSON && !p.valueRaw && t.Kind() == reflect.Pointer &&
		t.Elem().Kind() == reflect.Struct &&
		embeddedTimePtr(t, types.time, types.json) {
		p.isTimePtr = true
	}
	switch t.Kind() {
	case reflect.Struct:
		fields := make([]marshalField, 0, t.NumField())
		for _, rf := range structfields.Collect(t) {
			key := append(appendJSONStringString(nil, rf.Name, true), ':')
			keyPlain := append(appendJSONStringString(nil, rf.Name, false), ':')
			keyRaw := append(appendJSONStringRawString(nil, rf.Name), ':')
			fp := buildMarshalPlan(rf.StructField.Type, seen)
			path := buildFieldPath(t, rf.Index)
			mf := marshalField{
				omitEmpty: rf.OmitEmpty,
				omitZero:  rf.OmitZero,
				quoted:    rf.Quoted,
				plan:      fp,
				op:        fp.op,
			}
			if rf.OmitZero {
				mf.zeroMode = zeroModeOf(rf.StructField.Type)
			}
			mf.keyComma = append([]byte{','}, key...)
			if !bytes.Equal(keyPlain, key) {
				mf.keyCommaPlain = append([]byte{','}, keyPlain...)
			}
			if !bytes.Equal(keyRaw, keyPlain) {
				mf.keyCommaRaw = append([]byte{','}, keyRaw...)
			}
			var kw [32]byte
			copy(kw[:], mf.keyComma)
			mf.keyWord0 = binary.LittleEndian.Uint64(kw[:8])
			mf.keyWord1 = binary.LittleEndian.Uint64(kw[8:16])
			mf.keyWord2 = binary.LittleEndian.Uint64(kw[16:24])
			mf.keyWord3 = binary.LittleEndian.Uint64(kw[24:])
			if len(mf.keyComma) <= 32 && mf.keyCommaPlain == nil &&
				mf.keyCommaRaw == nil {
				mf.keyWordLen = uint8(len(mf.keyComma))
			}
			if rf.OmitEmpty {
				mf.opts |= fieldOmitEmpty
			}
			if rf.OmitZero {
				mf.opts |= fieldOmitZero
			}
			if rf.Quoted || mf.keyWordLen == 0 {
				mf.opts |= fieldSlow
			}
			if len(path) == 1 && !path[0].deref {
				mf.offset = path[0].offset
			} else {
				mf.path = path
				p.hasPath = true
			}
			if rf.Quoted {
				mf.quoteKind, mf.quotePtr = quotedFastKind(fp)
			}
			fields = append(fields, mf)
		}
		p.fields = fields
	case reflect.Pointer:
		p.elemPlan = buildMarshalPlan(t.Elem(), seen)
	case reflect.Slice:
		elem := t.Elem()
		p.elemPlan = buildMarshalPlan(elem, seen)
		p.sliceElemSize = elem.Size()
		if elem.Kind() == reflect.Uint8 && !byteElemHooked(elem, types) {
			p.sliceFast = sliceFastBytes
		} else if elem.PkgPath() == "" && isPrimitiveMarshalKind(elem.Kind()) {
			p.sliceFast = sliceFastPrimitive
			p.sliceElemKind = elem.Kind()
		}
	case reflect.Array:
		elem := t.Elem()
		p.elemPlan = buildMarshalPlan(elem, seen)
		p.arrayElemSize = elem.Size()
		p.arrayLen = t.Len()
		if elem.PkgPath() == "" && isPrimitiveMarshalKind(elem.Kind()) {
			p.arrayFast = true
			p.arrayElemKind = elem.Kind()
		}
	case reflect.Map:
		key := t.Key()
		p.elemPlan = buildMarshalPlan(t.Elem(), seen)
		p.mapSupported = isSupportedMapKey(key)
		p.mapKeyKind = key.Kind()
		p.mapKeyText = key.Kind() != reflect.String && key.Implements(textMarshalerType)
		p.mapKeyType = key
		p.mapElemType = t.Elem()
		p.mapKeySize = key.Size()
		p.mapElemSize = t.Elem().Size()
	}
	resolveMarshalOp(p)
	p.maxBytes = computeMaxBytes(p)
	return p
}

// computeMaxBytes returns an upper bound on the encoded size of a plan in
// bytes. It returns -1 when the value can encode arbitrary length output:
// strings, slices, maps, hooks, or promoted fields. The encoder uses it to
// reserve scratch space once per struct.
func computeMaxBytes(p *marshalPlan) int {
	if p.hasPath {
		return -1
	}
	switch p.op {
	case opBool:
		return 5
	case opInt:
		return 21
	case opUint:
		return 21
	case opFloat64:
		return 32
	case opFloat32:
		return 24
	case opStruct:
		total := 2
		for i := range p.fields {
			f := &p.fields[i]
			if f.quoted || f.plan == nil || f.plan.maxBytes < 0 {
				return -1
			}
			total += len(f.keyComma) + f.plan.maxBytes
		}
		return total
	default:
		return -1
	}
}

// resolveMarshalOp picks the encoder action for p after the code knows the
// element plans and hook flags.
func resolveMarshalOp(p *marshalPlan) {
	if p.rawType {
		p.op = opRaw
		return
	}
	if p.isNumber {
		p.op = opNumber
		return
	}
	if p.isTime {
		p.op = opTime
		return
	}
	if p.isTimePtr {
		p.op = opTimePtr
		return
	}
	if p.kind == reflect.Interface {
		p.op = opInterface
		return
	}
	var base marshalOp
	switch p.kind {
	case reflect.Pointer:
		base = opPointer
	case reflect.Bool:
		base = opBool
	case reflect.String:
		base = opString
	case reflect.Int, reflect.Int8, reflect.Int16, reflect.Int32, reflect.Int64:
		base = opInt
	case reflect.Uint, reflect.Uint8, reflect.Uint16, reflect.Uint32,
		reflect.Uint64, reflect.Uintptr:
		base = opUint
	case reflect.Float32:
		base = opFloat32
	case reflect.Float64:
		base = opFloat64
	case reflect.Slice:
		base = opSlice
	case reflect.Array:
		base = opArray
	case reflect.Map:
		base = opMap
	case reflect.Struct:
		base = opStruct
	}
	p.baseOp = base
	if p.valueRaw || p.valueJSON || p.addrRaw || p.addrJSON {
		p.op = opHook
		return
	}
	if p.valueText || p.addrText {
		p.op = opText
		return
	}
	p.op = base
}

// byteElemHooked reports whether a slice of byte elements encodes through
// element hooks instead of the base64 byte-slice form. This matches the
// encoding/json check on the element pointer type.
func byteElemHooked(elem reflect.Type, types *marshalTypeSet) bool {
	pt := reflect.PointerTo(elem)
	return pt.Implements(types.rawJSON) || pt.Implements(types.json) ||
		pt.Implements(textMarshalerType)
}

// embeddedTime reports whether t is a struct that embeds time.Time by value
// at offset 0, has no other embedded field that provides MarshalJSON, and
// gets its MarshalJSON method from the promotion wrapper of time.Time.
func embeddedTime(t, timeType, jsonType reflect.Type) bool {
	if t.Kind() != reflect.Struct {
		return false
	}
	found := false
	for f := range t.Fields() {
		if !f.Anonymous {
			continue
		}
		if f.Type == timeType {
			if f.Offset != 0 {
				return false
			}
			found = true
			continue
		}
		if embeddedProvidesJSON(f.Type, jsonType) {
			return false
		}
	}
	if !found {
		return false
	}
	return methodAutogenerated(t)
}

// embeddedTimePtr is embeddedTime for a pointer to a struct type whose
// MarshalJSON method is the promotion wrapper.
func embeddedTimePtr(t, timeType, jsonType reflect.Type) bool {
	if t.Kind() != reflect.Pointer || !embeddedTime(t.Elem(), timeType, jsonType) {
		return false
	}
	return methodAutogenerated(t)
}

func embeddedProvidesJSON(ft, jsonType reflect.Type) bool {
	if ft.Implements(jsonType) {
		return true
	}
	return ft.Kind() != reflect.Interface && reflect.PointerTo(ft).Implements(jsonType)
}

// methodAutogenerated reports whether the MarshalJSON method of t is a
// compiler-generated promotion wrapper.
func methodAutogenerated(t reflect.Type) bool {
	m, ok := t.MethodByName("MarshalJSON")
	if !ok {
		return false
	}
	fn := runtime.FuncForPC(m.Func.Pointer())
	if fn == nil {
		return false
	}
	file, _ := fn.FileLine(fn.Entry())
	return file == "<autogenerated>"
}

// typeIsDirectIface reports whether the representation of t is a single
// pointer word stored directly in an interface data word. This is the
// IsDirectIface rule of the compiler.
func typeIsDirectIface(t reflect.Type) bool {
	ptrSize := unsafe.Sizeof(uintptr(0))
	switch t.Kind() {
	case reflect.Pointer, reflect.Map, reflect.Chan, reflect.Func,
		reflect.UnsafePointer:
		return true
	case reflect.Struct:
		if t.Size() != ptrSize {
			return false
		}
		found := false
		for field := range t.Fields() {
			ft := field.Type
			if ft.Size() == 0 {
				continue
			}
			if !typeIsDirectIface(ft) {
				return false
			}
			found = true
		}
		return found
	case reflect.Array:
		return t.Size() == ptrSize && t.Len() > 0 &&
			typeIsDirectIface(t.Elem())
	}
	return false
}

// quotedFastKind returns the scalar kind that a `,string` field can encode
// without reflection. It follows one unnamed pointer level. Zero means the
// field uses the reflective quoted path.
func quotedFastKind(p *marshalPlan) (reflect.Kind, bool) {
	if p.isNumber {
		return 0, false
	}
	if p.kind == reflect.Pointer {
		if p.typ.Name() != "" || p.elemPlan == nil {
			return 0, false
		}
		if p.valueRaw || p.valueJSON || p.addrRaw || p.addrJSON ||
			p.valueText || p.addrText {
			return 0, false
		}
		ep := p.elemPlan
		if ep.isNumber || ep.kind == reflect.Pointer || ep.kind == reflect.Interface ||
			ep.valueRaw || ep.valueJSON || ep.addrRaw || ep.addrJSON ||
			ep.valueText || ep.addrText {
			return 0, false
		}
		switch ep.kind {
		case reflect.Bool, reflect.String,
			reflect.Int, reflect.Int8, reflect.Int16, reflect.Int32, reflect.Int64,
			reflect.Uint, reflect.Uint8, reflect.Uint16, reflect.Uint32,
			reflect.Uint64, reflect.Uintptr, reflect.Float32, reflect.Float64:
			return ep.kind, true
		}
		return 0, false
	}
	if p.valueRaw || p.valueJSON || p.addrRaw || p.addrJSON ||
		p.valueText || p.addrText {
		return 0, false
	}
	switch p.kind {
	case reflect.Bool, reflect.String,
		reflect.Int, reflect.Int8, reflect.Int16, reflect.Int32, reflect.Int64,
		reflect.Uint, reflect.Uint8, reflect.Uint16, reflect.Uint32,
		reflect.Uint64, reflect.Uintptr, reflect.Float32, reflect.Float64:
		return p.kind, false
	}
	return 0, false
}

// growBytes grows dst to make room for n more bytes. A fresh buffer reserves
// 64 bytes, and later growth targets double the capacity. slices.Grow keeps
// the growslice path of the runtime, which copies the current data and clears
// only the unused tail.
//
//go:noinline
func growBytes(dst []byte, n int) []byte {
	need := len(dst) + n
	target := max(cap(dst)*2, 64, need)
	return slices.Grow(dst, target-len(dst))
}

func hookOfValue(rv reflect.Value, raw, js bool) ([]byte, bool, error) {
	if raw {
		if h, ok := reflect.TypeAssert[rawJSONMarshaler](rv); ok {
			b, err := h.RawJSON()
			return b, true, err
		}
	}
	if js {
		if h, ok := reflect.TypeAssert[jsonMarshaler](rv); ok {
			b, err := h.MarshalJSON()
			return b, true, err
		}
	}
	return nil, false, nil
}
