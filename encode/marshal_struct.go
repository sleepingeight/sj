package encode

import (
	"math"
	"reflect"
	"unsafe"

	"github.com/sleepingeight/sj/internal/number"
)

// fieldBase resolves the base pointer of a struct field and walks promoted
// embedded paths. It reports false when an embedded pointer on the path is
// nil, and the encoder then omits the field.
func fieldBase(base unsafe.Pointer, f *marshalField) (unsafe.Pointer, bool) {
	if f.path == nil {
		return unsafe.Add(base, f.offset), true
	}
	p := base
	for i := range f.path {
		st := &f.path[i]
		p = unsafe.Add(p, st.offset)
		if st.deref {
			p = *(*unsafe.Pointer)(p)
			if p == nil {
				return nil, false
			}
		}
	}
	return p, true
}

// appendStructAt encodes a bounded struct into a reserved buffer and changes
// the comma at the start of the first key to a '{' byte. It reports the first
// non-finite float field, which JSON cannot represent.
func appendStructAt(dst unsafe.Pointer, n int, base unsafe.Pointer,
	p *marshalPlan, stream bool, escapeHTML bool, fastStrings bool) (int, *NonFiniteFloatError) {
	start := n
	fields := p.fields
	for i := range fields {
		f := &fields[i]
		fbase := unsafe.Add(base, f.offset)
		if (f.omitEmpty && isEmptyField(f.plan, fbase)) ||
			(f.omitZero && isZeroField(f, fbase)) {
			continue
		}
		key := f.keyFor(escapeHTML)
		if fastStrings {
			key = f.keyForRaw()
		}
		if l := len(key); stream && l <= 16 && f.keyCommaPlain == nil &&
			f.keyCommaRaw == nil {
			// Keys up to 16 bytes store from two preloaded words. These words write past
			// the logical end by at most 15 bytes, which the write after them overwrites.
			number.PutLittle64(unsafe.Add(dst, n), f.keyWord0)
			number.PutLittle64(unsafe.Add(dst, n+8), f.keyWord1)
			n += l
		} else {
			n = appendKeyAt(dst, n, key)
		}
		fp := f.plan
		switch fp.op {
		case opBool:
			n = appendBoolAt(dst, n, *(*bool)(fbase))
		case opInt:
			n = appendIntAt(dst, n, loadSigned(fbase, fp.kind))
		case opUint:
			n = appendUintAt(dst, n, loadUnsigned(fbase, fp.kind))
		case opFloat64:
			v := *(*float64)(fbase)
			if nonFiniteFloat64(v) {
				return 0, float64Error(v)
			}
			n = appendFloat64At(dst, n, v)
		case opFloat32:
			v := *(*float32)(fbase)
			if nonFiniteFloat32(v) {
				return 0, float32Error(v)
			}
			n = appendFloat32At(dst, n, v)
		case opStruct:
			var bad *NonFiniteFloatError
			n, bad = appendStructAt(dst, n, fbase, fp, stream, escapeHTML, fastStrings)
			if bad != nil {
				return 0, bad
			}
		}
	}
	if n > start {
		*(*byte)(unsafe.Add(dst, start)) = '{'
		*(*byte)(unsafe.Add(dst, n)) = '}'
		return n + 1, nil
	}
	*(*byte)(unsafe.Add(dst, start)) = '{'
	*(*byte)(unsafe.Add(dst, start+1)) = '}'
	return start + 2, nil
}

// putKeyWords writes the preloaded key words at base+n. The caller
// guarantees 32 writable bytes there; at most keyWordLen of them are part of
// the key.
func (f *marshalField) putKeyWords(dst unsafe.Pointer, n int) {
	number.PutLittle64(unsafe.Add(dst, n), f.keyWord0)
	number.PutLittle64(unsafe.Add(dst, n+8), f.keyWord1)
	if f.keyWordLen > 16 {
		number.PutLittle64(unsafe.Add(dst, n+16), f.keyWord2)
		number.PutLittle64(unsafe.Add(dst, n+24), f.keyWord3)
	}
}

// encStructBounded encodes a struct whose maximum encoded size is known. It
// reserves room once so no buffer flush or growth can occur in the middle of
// the struct. The sep flag prefixes a comma for slice and array elements.
func (o *marshalOut) encStructBounded(base unsafe.Pointer, p *marshalPlan, sep bool) {
	need := p.maxBytes + 48
	if sep {
		need++
	}
	if !o.ensureSlack(need) {
		return
	}
	dst := unsafe.Pointer(unsafe.SliceData(o.buf))
	n := len(o.buf)
	if sep {
		*(*byte)(unsafe.Add(dst, n)) = ','
		n++
	}
	n, bad := appendStructAt(dst, n, base, p, o.w != nil, o.escapeHTML, o.fastStrings)
	if bad != nil {
		o.fail(bad)
		return
	}
	o.buf = o.buf[:n]
}

// encStructPromoted handles structs with fields promoted from embedded
// structs. The code resolves each field address through the promotion path.
func (o *marshalOut) encStructPromoted(base unsafe.Pointer, p *marshalPlan, addrOK bool) {
	fields := p.fields
	if o.w != nil {
		o.writeByte('{')
		wrote := false
		for i := range fields {
			f := &fields[i]
			fbase, ok := fieldBase(base, f)
			if !ok {
				continue
			}
			if (f.omitEmpty && isEmptyField(f.plan, fbase)) ||
				(f.omitZero && isZeroField(f, fbase)) {
				continue
			}
			key := o.keyField(f)
			if wrote {
				o.writeKey(key)
			} else {
				o.writeKey(key[1:])
				wrote = true
			}
			o.encStructField(f, fbase, addrOK)
			if o.err != nil {
				return
			}
		}
		o.writeByte('}')
		return
	}
	start := len(o.buf)
	for i := range fields {
		f := &fields[i]
		fbase, ok := fieldBase(base, f)
		if !ok {
			continue
		}
		if (f.omitEmpty && isEmptyField(f.plan, fbase)) ||
			(f.omitZero && isZeroField(f, fbase)) {
			continue
		}
		o.writeKey(o.keyField(f))
		if o.err != nil {
			return
		}
		o.encStructField(f, fbase, addrOK)
		if o.err != nil {
			return
		}
	}
	if len(o.buf) > start {
		*(*byte)(unsafe.Add(unsafe.Pointer(unsafe.SliceData(o.buf)), start)) = '{'
		o.writeByte('}')
		return
	}
	o.writeByte('{')
	o.writeByte('}')
}

// encStructField encodes one struct field value after the code writes its key.
func (o *marshalOut) encStructField(f *marshalField, fbase unsafe.Pointer, addrOK bool) {
	if f.quoted {
		if f.quoteKind != 0 {
			o.encQuotedFast(f, fbase)
		} else {
			o.encQuotedReflect(f, fbase)
		}
		return
	}
	fp := f.plan
	switch fp.op {
	case opString:
		o.writeString(*(*string)(fbase))
	case opBool:
		o.writeBool(*(*bool)(fbase))
	case opInt:
		o.writeInt(loadSigned(fbase, fp.kind))
	case opUint:
		o.writeUint(loadUnsigned(fbase, fp.kind))
	case opFloat64:
		o.writeFloat64(*(*float64)(fbase))
	case opFloat32:
		o.writeFloat32(*(*float32)(fbase))
	case opStruct:
		o.encStruct(fbase, fp, addrOK)
	case opSlice:
		o.encSlice(fbase, fp)
	case opPointer:
		ptr := *(*unsafe.Pointer)(fbase)
		if ptr == nil {
			o.writeNull()
		} else {
			o.encPlan(fp.elemPlan, ptr, true)
		}
	case opInterface:
		o.encIface(fp, fbase)
	default:
		o.encPlan(fp, fbase, addrOK)
	}
}

func (o *marshalOut) encStruct(base unsafe.Pointer, p *marshalPlan, addrOK bool) {
	if p.hasPath {
		o.encStructPromoted(base, p, addrOK)
		return
	}
	if p.maxBytes >= 0 {
		o.encStructBounded(base, p, false)
		return
	}
	fields := p.fields
	if o.w != nil {
		// Stream mode: a buffer flush may reset o.buf in the middle of a struct, so
		// the code writes the '{' byte at the start.
		o.writeByte('{')
		wrote := false
		for i := range fields {
			f := &fields[i]
			fbase := unsafe.Add(base, f.offset)
			if (f.omitEmpty && isEmptyField(f.plan, fbase)) ||
				(f.omitZero && isZeroField(f, fbase)) {
				continue
			}
			key := o.keyField(f)
			if wrote {
				o.writeKey(key)
			} else {
				o.writeKey(key[1:])
				wrote = true
			}
			o.encStructField(f, fbase, addrOK)
			if o.err != nil {
				return
			}
		}
		o.writeByte('}')
		return
	}
	start := len(o.buf)
	dst := unsafe.Pointer(unsafe.SliceData(o.buf))
	n := start
	for i := range fields {
		f := &fields[i]
		fbase := unsafe.Add(base, f.offset)
		opts := f.opts
		if opts != 0 {
			if opts&fieldOmitEmpty != 0 {
				fp := f.plan
				if fp.kind == reflect.Pointer || fp.kind == reflect.Interface {
					if *(*unsafe.Pointer)(fbase) == nil {
						continue
					}
				} else if isEmptyField(fp, fbase) {
					continue
				}
			}
			if opts&fieldOmitZero != 0 && isZeroField(f, fbase) {
				continue
			}
			if opts&fieldSlow != 0 {
				key := o.keyField(f)
				need := len(key)
				if cap(o.buf)-n < need {
					o.buf = o.buf[:n]
					if !o.ensureSlack(need) {
						return
					}
					n = len(o.buf)
					dst = unsafe.Pointer(unsafe.SliceData(o.buf))
				}
				n = appendKeyAt(dst, n, key)
				o.buf = o.buf[:n]
				o.encStructField(f, fbase, addrOK)
				if o.err != nil {
					return
				}
				n = len(o.buf)
				dst = unsafe.Pointer(unsafe.SliceData(o.buf))
				continue
			}
		}
		fp := f.plan
		// One capacity check covers the four key words (32 bytes) and a scalar
		// value. n advances by keyWordLen, so the bytes between keyWordLen and
		// 32 are overwritten by the value or left past the final length.
		need := 32
		switch f.op {
		case opString:
			s := *(*string)(fbase)
			if len(s) <= 32 {
				need += len(s) + 2
				if cap(o.buf)-n < need {
					o.buf = o.buf[:n]
					if !o.ensureSlack(need) {
						return
					}
					n = len(o.buf)
					dst = unsafe.Pointer(unsafe.SliceData(o.buf))
				}
				f.putKeyWords(dst, n)
				n += int(f.keyWordLen)
				if end := appendStringPlainAt(dst, n, s); end >= 0 {
					n = end
					continue
				}
				o.buf = o.buf[:n]
				o.writeString(s)
			} else {
				if cap(o.buf)-n < need {
					o.buf = o.buf[:n]
					if !o.ensureSlack(need) {
						return
					}
					n = len(o.buf)
					dst = unsafe.Pointer(unsafe.SliceData(o.buf))
				}
				f.putKeyWords(dst, n)
				n += int(f.keyWordLen)
				o.buf = o.buf[:n]
				o.writeString(s)
			}
		case opBool:
			need += 8
			if cap(o.buf)-n < need {
				o.buf = o.buf[:n]
				if !o.ensureSlack(need) {
					return
				}
				n = len(o.buf)
				dst = unsafe.Pointer(unsafe.SliceData(o.buf))
			}
			f.putKeyWords(dst, n)
			n += int(f.keyWordLen)
			n = appendBoolAt(dst, n, *(*bool)(fbase))
			continue
		case opInt:
			need += 24
			if cap(o.buf)-n < need {
				o.buf = o.buf[:n]
				if !o.ensureSlack(need) {
					return
				}
				n = len(o.buf)
				dst = unsafe.Pointer(unsafe.SliceData(o.buf))
			}
			f.putKeyWords(dst, n)
			n += int(f.keyWordLen)
			n = appendIntAt(dst, n, loadSigned(fbase, fp.kind))
			continue
		case opUint:
			need += 24
			if cap(o.buf)-n < need {
				o.buf = o.buf[:n]
				if !o.ensureSlack(need) {
					return
				}
				n = len(o.buf)
				dst = unsafe.Pointer(unsafe.SliceData(o.buf))
			}
			f.putKeyWords(dst, n)
			n += int(f.keyWordLen)
			n = appendUintAt(dst, n, loadUnsigned(fbase, fp.kind))
			continue
		case opFloat64:
			v := *(*float64)(fbase)
			if nonFiniteFloat64(v) {
				o.fail(float64Error(v))
				return
			}
			need += number.FloatWriteSlack
			if cap(o.buf)-n < need {
				o.buf = o.buf[:n]
				if !o.ensureSlack(need) {
					return
				}
				n = len(o.buf)
				dst = unsafe.Pointer(unsafe.SliceData(o.buf))
			}
			f.putKeyWords(dst, n)
			n += int(f.keyWordLen)
			n = appendFloat64At(dst, n, v)
			continue
		case opFloat32:
			v := *(*float32)(fbase)
			if nonFiniteFloat32(v) {
				o.fail(float32Error(v))
				return
			}
			need += number.FloatWriteSlack
			if cap(o.buf)-n < need {
				o.buf = o.buf[:n]
				if !o.ensureSlack(need) {
					return
				}
				n = len(o.buf)
				dst = unsafe.Pointer(unsafe.SliceData(o.buf))
			}
			f.putKeyWords(dst, n)
			n += int(f.keyWordLen)
			n = appendFloat32At(dst, n, v)
			continue
		case opStruct:
			if cap(o.buf)-n < need {
				o.buf = o.buf[:n]
				if !o.ensureSlack(need) {
					return
				}
				n = len(o.buf)
				dst = unsafe.Pointer(unsafe.SliceData(o.buf))
			}
			f.putKeyWords(dst, n)
			n += int(f.keyWordLen)
			o.buf = o.buf[:n]
			o.encStruct(fbase, fp, addrOK)
		case opSlice:
			if cap(o.buf)-n < need {
				o.buf = o.buf[:n]
				if !o.ensureSlack(need) {
					return
				}
				n = len(o.buf)
				dst = unsafe.Pointer(unsafe.SliceData(o.buf))
			}
			f.putKeyWords(dst, n)
			n += int(f.keyWordLen)
			o.buf = o.buf[:n]
			o.encSlice(fbase, fp)
		case opPointer:
			ptr := *(*unsafe.Pointer)(fbase)
			if ptr == nil {
				need += 4
				if cap(o.buf)-n < need {
					o.buf = o.buf[:n]
					if !o.ensureSlack(need) {
						return
					}
					n = len(o.buf)
					dst = unsafe.Pointer(unsafe.SliceData(o.buf))
				}
				f.putKeyWords(dst, n)
				n += int(f.keyWordLen)
				number.PutLittle32(unsafe.Add(dst, n), 0x6c6c756e)
				n += 4
				continue
			}
			ep := fp.elemPlan
			if ep.op == opString {
				s := *(*string)(ptr)
				if len(s) <= 32 {
					need += len(s) + 2
					if cap(o.buf)-n < need {
						o.buf = o.buf[:n]
						if !o.ensureSlack(need) {
							return
						}
						n = len(o.buf)
						dst = unsafe.Pointer(unsafe.SliceData(o.buf))
					}
					f.putKeyWords(dst, n)
					n += int(f.keyWordLen)
					if end := appendStringPlainAt(dst, n, s); end >= 0 {
						n = end
						continue
					}
					o.buf = o.buf[:n]
					o.writeString(s)
					break
				}
			}
			if cap(o.buf)-n < need {
				o.buf = o.buf[:n]
				if !o.ensureSlack(need) {
					return
				}
				n = len(o.buf)
				dst = unsafe.Pointer(unsafe.SliceData(o.buf))
			}
			f.putKeyWords(dst, n)
			n += int(f.keyWordLen)
			o.buf = o.buf[:n]
			switch ep.op {
			case opString:
				o.writeString(*(*string)(ptr))
			case opInt:
				o.writeInt(loadSigned(ptr, ep.kind))
			case opUint:
				o.writeUint(loadUnsigned(ptr, ep.kind))
			case opBool:
				o.writeBool(*(*bool)(ptr))
			case opStruct:
				o.encStruct(ptr, ep, true)
			case opSlice:
				o.encSlice(ptr, ep)
			default:
				o.encPlan(ep, ptr, true)
			}
		case opInterface:
			// A nil interface, empty or not, encodes as null.
			isNil := *(*unsafe.Pointer)(fbase) == nil
			if isNil {
				need += 4
			}
			if cap(o.buf)-n < need {
				o.buf = o.buf[:n]
				if !o.ensureSlack(need) {
					return
				}
				n = len(o.buf)
				dst = unsafe.Pointer(unsafe.SliceData(o.buf))
			}
			f.putKeyWords(dst, n)
			n += int(f.keyWordLen)
			if isNil {
				number.PutLittle32(unsafe.Add(dst, n), 0x6c6c756e)
				n += 4
				continue
			}
			o.buf = o.buf[:n]
			o.encIface(fp, fbase)
		default:
			key := o.keyField(f)
			need = len(key)
			if cap(o.buf)-n < need {
				o.buf = o.buf[:n]
				if !o.ensureSlack(need) {
					return
				}
				n = len(o.buf)
				dst = unsafe.Pointer(unsafe.SliceData(o.buf))
			}
			n = appendKeyAt(dst, n, key)
			o.buf = o.buf[:n]
			o.encPlan(fp, fbase, addrOK)
		}
		if o.err != nil {
			return
		}
		n = len(o.buf)
		dst = unsafe.Pointer(unsafe.SliceData(o.buf))
	}
	if n > start {
		if cap(o.buf) < n+1 {
			o.buf = o.buf[:n]
			if !o.reserve(1) {
				return
			}
			dst = unsafe.Pointer(unsafe.SliceData(o.buf))
		}
		*(*byte)(unsafe.Add(dst, start)) = '{'
		*(*byte)(unsafe.Add(dst, n)) = '}'
		o.buf = o.buf[:n+1]
		return
	}
	o.buf = o.buf[:n]
	if cap(o.buf)-n < 2 {
		if !o.reserve(2) {
			return
		}
	}
	bb := unsafe.Add(unsafe.Pointer(unsafe.SliceData(o.buf)), n)
	*(*byte)(bb) = '{'
	*(*byte)(unsafe.Add(bb, 1)) = '}'
	o.buf = o.buf[:n+2]
}

func isEmptyField(p *marshalPlan, base unsafe.Pointer) bool {
	switch p.kind {
	case reflect.Array:
		return p.arrayLen == 0
	case reflect.Map:
		m := *(*unsafe.Pointer)(base)
		if m == nil {
			return true
		}
		if stringAnyMapFast {
			return (*runtimeMapHeader)(m).used == 0
		}
		rv := reflect.NewAt(p.typ, base).Elem()
		return rv.Len() == 0
	case reflect.Slice:
		return (*sliceHeader)(base).len == 0
	case reflect.String:
		return *(*string)(base) == ""
	case reflect.Bool:
		return !*(*bool)(base)
	case reflect.Int:
		return *(*int)(base) == 0
	case reflect.Int8:
		return *(*int8)(base) == 0
	case reflect.Int16:
		return *(*int16)(base) == 0
	case reflect.Int32:
		return *(*int32)(base) == 0
	case reflect.Int64:
		return *(*int64)(base) == 0
	case reflect.Uint:
		return *(*uint)(base) == 0
	case reflect.Uint8:
		return *(*uint8)(base) == 0
	case reflect.Uint16:
		return *(*uint16)(base) == 0
	case reflect.Uint32:
		return *(*uint32)(base) == 0
	case reflect.Uint64:
		return *(*uint64)(base) == 0
	case reflect.Uintptr:
		return *(*uintptr)(base) == 0
	case reflect.Float32:
		return *(*float32)(base) == 0
	case reflect.Float64:
		return *(*float64)(base) == 0
	case reflect.Interface:
		return *(*unsafe.Pointer)(base) == nil
	case reflect.Pointer:
		return *(*unsafe.Pointer)(base) == nil
	}
	return false
}

// isZeroer matches encoding/json's IsZero method contract for the `omitzero`
// tag option.
type isZeroer interface {
	IsZero() bool
}

var isZeroerType = reflect.TypeFor[isZeroer]()

// zeroMode selects how the `omitzero` test reaches a type's IsZero method.
type zeroMode uint8

const (
	// zeroModeReflect uses reflect.Value.IsZero semantics.
	zeroModeReflect zeroMode = iota
	// zeroModeIface applies to interface types that implement isZeroer.
	zeroModeIface
	// zeroModePointer applies to pointer types that implement isZeroer.
	zeroModePointer
	// zeroModeValue applies to types that implement isZeroer.
	zeroModeValue
	// zeroModeAddr applies to types whose pointer receiver implements isZeroer.
	zeroModeAddr
)

// zeroModeOf picks the IsZero dispatch for one field type. It uses the same
// order as encoding/json.
func zeroModeOf(t reflect.Type) zeroMode {
	switch {
	case t.Kind() == reflect.Interface && t.Implements(isZeroerType):
		return zeroModeIface
	case t.Kind() == reflect.Pointer && t.Implements(isZeroerType):
		return zeroModePointer
	case t.Implements(isZeroerType):
		return zeroModeValue
	case reflect.PointerTo(t).Implements(isZeroerType):
		return zeroModeAddr
	default:
		return zeroModeReflect
	}
}

// isZeroField reports whether a field with the `omitzero` option holds its
// zero value. It calls a field type's IsZero method when one applies and falls
// back to reflect.Value.IsZero otherwise.
func isZeroField(f *marshalField, base unsafe.Pointer) bool {
	rv := reflect.NewAt(f.plan.typ, base).Elem()
	switch f.zeroMode {
	case zeroModeIface:
		// Do not call IsZero on a nil interface or on an interface that holds a nil
		// pointer.
		if rv.IsNil() {
			return true
		}
		elem := rv.Elem()
		if elem.Kind() == reflect.Pointer && elem.IsNil() {
			return true
		}
		return rv.Interface().(isZeroer).IsZero()
	case zeroModePointer:
		return rv.IsNil() || rv.Interface().(isZeroer).IsZero()
	case zeroModeValue:
		return rv.Interface().(isZeroer).IsZero()
	case zeroModeAddr:
		return rv.Addr().Interface().(isZeroer).IsZero()
	default:
		return rv.IsZero()
	}
}

func (o *marshalOut) encQuotedFast(f *marshalField, base unsafe.Pointer) {
	ptr := base
	if f.quotePtr {
		ptr = *(*unsafe.Pointer)(base)
		if ptr == nil {
			o.writeNull()
			return
		}
	}
	switch f.quoteKind {
	case reflect.String:
		s := *(*string)(ptr)
		var tmp [64]byte
		if o.fastStrings {
			inner := appendJSONStringRawString(tmp[:0], s)
			if !o.reserve(len(inner) + 2) {
				return
			}
			o.buf = appendJSONStringRaw(o.buf, inner)
			return
		}
		inner := appendJSONStringString(tmp[:0], s, o.escapeHTML)
		if !o.reserve(len(inner) + 2) {
			return
		}
		o.buf = appendJSONString(o.buf, inner, o.escapeHTML)
	case reflect.Bool:
		if *(*bool)(ptr) {
			if !o.reserve(6) {
				return
			}
			o.buf = append(o.buf, `"true"`...)
		} else {
			if !o.reserve(7) {
				return
			}
			o.buf = append(o.buf, `"false"`...)
		}
	case reflect.Float32:
		o.writeQuotedFloat(float64(*(*float32)(ptr)), true)
	case reflect.Float64:
		o.writeQuotedFloat(*(*float64)(ptr), false)
	default:
		o.writeQuotedInt(f.quoteKind, ptr)
	}
}

func (o *marshalOut) writeQuotedFloat(v float64, is32 bool) {
	if math.IsNaN(v) || math.IsInf(v, 0) {
		if is32 {
			o.fail(float32Error(float32(v)))
		} else {
			o.fail(float64Error(v))
		}
		return
	}
	if !o.reserve(number.FloatWriteSlack + 2) {
		return
	}
	o.buf = append(o.buf, '"')
	if is32 {
		o.buf = number.AppendFloat32Decimal(o.buf, float32(v))
	} else {
		o.buf = number.AppendFloat64Decimal(o.buf, v)
	}
	o.buf = append(o.buf, '"')
}

func (o *marshalOut) writeQuotedInt(kind reflect.Kind, ptr unsafe.Pointer) {
	if !o.reserve(27) {
		return
	}
	o.buf = append(o.buf, '"')
	switch kind {
	case reflect.Int:
		o.buf = number.AppendIntDecimal(o.buf, int64(*(*int)(ptr)))
	case reflect.Int8:
		o.buf = number.AppendIntDecimal(o.buf, int64(*(*int8)(ptr)))
	case reflect.Int16:
		o.buf = number.AppendIntDecimal(o.buf, int64(*(*int16)(ptr)))
	case reflect.Int32:
		o.buf = number.AppendIntDecimal(o.buf, int64(*(*int32)(ptr)))
	case reflect.Int64:
		o.buf = number.AppendIntDecimal(o.buf, *(*int64)(ptr))
	case reflect.Uint:
		o.buf = number.AppendUintDecimal(o.buf, uint64(*(*uint)(ptr)))
	case reflect.Uint8:
		o.buf = number.AppendUintDecimal(o.buf, uint64(*(*uint8)(ptr)))
	case reflect.Uint16:
		o.buf = number.AppendUintDecimal(o.buf, uint64(*(*uint16)(ptr)))
	case reflect.Uint32:
		o.buf = number.AppendUintDecimal(o.buf, uint64(*(*uint32)(ptr)))
	case reflect.Uint64:
		o.buf = number.AppendUintDecimal(o.buf, *(*uint64)(ptr))
	case reflect.Uintptr:
		o.buf = number.AppendUintDecimal(o.buf, uint64(*(*uintptr)(ptr)))
	}
	o.buf = append(o.buf, '"')
}

func (o *marshalOut) encQuotedReflect(f *marshalField, base unsafe.Pointer) {
	if !o.reserve(128) {
		return
	}
	rv := reflect.NewAt(f.plan.typ, base).Elem()
	out, err := marshalQuotedValue(o.buf, rv, o.escapeHTML, o.fastStrings)
	o.buf = out
	if err != nil {
		o.fail(err)
	}
}
