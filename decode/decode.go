// Package decode implements the decoder behind package json. It does typed
// decode from bytes with UnmarshalJSON and from streams with NewDecoder and
// Decoder. It provides the raw JSON token types RawMessage and RawString, and
// the JSON validation of ValidJSON.
package decode

import (
	"encoding"
	"encoding/binary"
	"encoding/json"
	"math"
	"math/bits"
	"reflect"
	"unsafe"

	"github.com/sleepingeight/sj"
	"github.com/sleepingeight/sj/internal/number"
)

// Tuning limits shared by the fast paths. Each constant states the invariant
// that it encodes.
const (
	// tinyDocMax is the largest document the tiny-document fast paths handle.
	tinyDocMax = 64
	// tinyDocPadLen is the minimum padded buffer length for the SWAR readers of
	// the tiny-document fast paths. Padded input buffers are at least this long.
	tinyDocPadLen = 64
	// maxDirectFields caps the field count of a struct that uses the direct
	// canonical or raw-float root struct-slice decoders. The stream fast plan
	// has the same cap.
	maxDirectFields = 8
	// rawFloatMinInput is the shortest input that uses the raw float struct-array
	// decoder. Shorter inputs use the generic direct decoder.
	rawFloatMinInput = 32
	// anyArenaSingleChunk is the largest input whose string bytes are decoded
	// into one arena chunk sized from the input length.
	anyArenaSingleChunk = 65536
)

const (
	scalarNone uint8 = iota
	scalarFalse
	scalarTrue
	scalarInt64
	scalarUint64
	scalarFloat64
	scalarNull
	scalarString
)

// RawMessage is a raw JSON value. It is an alias of sj.RawMessage. It
// therefore matches the type that encode.Marshal emits verbatim.
type RawMessage = sj.RawMessage

var (
	rawStringType     = reflect.TypeFor[RawString]()
	rawMsgType        = reflect.TypeFor[RawMessage]()
	unmarshalJSONTy   = reflect.TypeFor[json.Unmarshaler]()
	stdNumberType     = reflect.TypeFor[json.Number]()
	textUnmarshalerTy = reflect.TypeFor[encoding.TextUnmarshaler]()
)

// efaceDataPtr returns the data word of an interface value.
func efaceDataPtr(i any) unsafe.Pointer {
	return (*[2]unsafe.Pointer)(unsafe.Pointer(&i))[1]
}

// efaceTypeWord returns the concrete-type word of an interface value.
func efaceTypeWord(i any) unsafe.Pointer {
	return (*[2]unsafe.Pointer)(unsafe.Pointer(&i))[0]
}

// decodeArenaHint sizes the per-decode string arena. Tiny documents cap the
// hint at 32 bytes. A single small struct with short strings then fits in one
// small allocation class.
func decodeArenaHint(n int) int {
	hint := n/2 + 16
	if n <= tinyDocMax && hint > 32 {
		hint = 32
	}
	return hint
}

// rootDirectStructSlice resolves the decode plan, slice type, and header of a
// root slice target with an element type that uses the direct struct
// decoders. ok is false for any other target, for nil output pointers, and
// when the element plan is not direct.
func rootDirectStructSlice(v jsonValue, out any) (
	store *decodePlanStore,
	sliceType reflect.Type,
	elemPlan *decodePlan,
	hdr *decodeSliceHeader,
	ok bool,
) {
	if v.start != 0 || v.it == nil {
		return nil, nil, nil, nil, false
	}
	if store := v.it.decodeCache; store != nil && store.rootTypeWord != nil &&
		store.rootDirect && efaceTypeWord(out) == store.rootTypeWord {
		data := efaceDataPtr(out)
		if data == nil {
			return nil, nil, nil, nil, false
		}
		return store, store.rootSliceType, store.rootElemPlan,
			(*decodeSliceHeader)(data), true
	}
	outType := reflect.TypeOf(out)
	if outType == nil || outType.Kind() != reflect.Pointer {
		return nil, nil, nil, nil, false
	}
	data := noEscapePtr(efaceDataPtr(out))
	if data == nil {
		return nil, nil, nil, nil, false
	}
	sliceType = outType.Elem()
	if sliceType.Kind() != reflect.Slice {
		return nil, nil, nil, nil, false
	}
	store = v.it.decodePlanStore()
	if store.rootOutType != outType {
		store.rootOutType = outType
		store.rootTypeWord = noEscapePtr(efaceTypeWord(out))
		store.rootSliceType = sliceType
		store.rootElemPlan = nil
		store.rootDirect = false
		if elemType := sliceType.Elem(); elemType.Kind() != reflect.Uint8 {
			ctxPlans := decodeContext{plans: store}
			plan := ctxPlans.plan(elemType)
			if plan.kind == reflect.Struct && !plan.custom &&
				!plan.isRawString && !plan.isRawMessage {
				store.rootElemPlan = plan
				store.rootDirect = true
			}
		}
	}
	if !store.rootDirect {
		return nil, nil, nil, nil, false
	}
	return store, sliceType, store.rootElemPlan, (*decodeSliceHeader)(data), true
}

// tryDecodeRootStructSliceValidating runs the root direct-struct-slice
// decoders that check JSON grammar during decode. It reports true only after
// a complete decode. Decode and Get then skip the separate Validate walk. Any
// shape that the decoders decline returns false. The general path then
// preserves the exact errors.
func tryDecodeRootStructSliceValidating(v jsonValue, out any) bool {
	if v.start != 0 || v.it == nil || v.it.count() == 0 || v.it.byteAt(0) != '[' {
		return false
	}
	store, sliceType, elemPlan, hdr, ok := rootDirectStructSlice(v, out)
	if !ok || hdr.length != 0 || hdr.capacity != 0 || int(v.it.maxDepth&depthMask) < 2 {
		return false
	}
	ctx := decodeContext{
		plans:     store,
		arenaHint: decodeArenaHint(v.it.n),
		depth:     2,
	}
	if elemPlan.canonicalDirect && v.it.base == 0 {
		capCount := countDirectBraces(v.it.b[:v.it.n])
		if _, ok := decodeDirectStructCanonicalSlice(
			v.it,
			sliceType,
			elemPlan,
			hdr,
			&ctx,
			capCount,
		); ok {
			return true
		}
	}
	if elemPlan.allDirect && !elemPlan.hasDirectStr {
		if elemPlan.rawFloatFast && v.it.n > rawFloatMinInput {
			if decodeDirectFloatStructArrayRaw(v.it, sliceType, elemPlan, hdr) {
				return true
			}
		} else if decodeDirectStructArrayRaw(v.it, sliceType, elemPlan, hdr) {
			return true
		}
	}
	return false
}

// UnmarshalJSON parses b and decodes into out, a non-nil pointer, with
// encoding/json semantics for untyped numeric values. Numbers decoded into
// interface targets become float64. This includes negative zero and values
// that do not fit in int64 or uint64. Concrete typed targets keep the Decode
// behavior. The fast paths are the same as Decode. They decode only concrete
// targets, so jsonNumbers does not affect their results.
func UnmarshalJSON(b []byte, out any) error {
	return unmarshalJSON(b, out, false)
}

// UnmarshalJSONFast is UnmarshalJSON without whole-document UTF-8 validation.
// It accepts invalid UTF-8 byte sequences inside JSON strings and preserves
// them verbatim in decoded strings. JSON grammar, escape syntax, nesting
// limits, and all type checks and error values otherwise match UnmarshalJSON.
func UnmarshalJSONFast(b []byte, out any) error {
	return unmarshalJSON(b, out, true)
}

func unmarshalJSON(b []byte, out any, rawUTF8 bool) error {
	if len(b) >= 3 && b[0] == 0xef && b[1] == 0xbb && b[2] == 0xbf {
		// encoding/json rejects a leading UTF-8 BOM. Decoding must not strip it.
		return errAt(sj.CodeSyntax, 0)
	}
	if handled, err := decodeRootRawFast(b, out, rawUTF8); handled {
		return err
	}
	p := borrowParser()
	p.rawUTF8 = rawUTF8
	if tryOptimisticUnmarshal(b, out, p) {
		releaseParser(p)
		return nil
	}
	v, err := p.iterate(b)
	if err != nil {
		releaseParser(p)
		return err
	}
	if v.it == nil {
		releaseParser(p)
		return errAt(sj.CodeIncomplete, 0)
	}
	savedDepth := v.it.depth
	if handled, err := decodeStrictBuiltinSlice(v, out); handled {
		v.it.depth = savedDepth
		releaseParser(p)
		return err
	}
	if tryDecodeRootStructSliceValidating(v, out) {
		v.it.depth = savedDepth
		releaseParser(p)
		return nil
	}
	if tryDecodeRootAnyValidating(v, out) {
		v.it.depth = savedDepth
		releaseParser(p)
		return nil
	}
	src := b
	// encoding/json validates JSON syntax first. It accepts numbers that overflow
	// float64 and lone surrogate escapes until a target rejects them. The
	// grammar walk over the structural indexes checks structure, literals, and
	// nesting. The code validates number syntax and string escapes as the
	// decoder consumes or skips each token. Root raw targets receive the bytes
	// verbatim, so they keep the full token-validation walk.
	var rootEnd, strBytes int
	if rootRawTarget(out) {
		// The raw hook receives the whole root value, so no array length is
		// needed and the walk skips the recording work.
		v.it.noArrMeta = true
		rootEnd, _, strBytes, err = validateSyntaxRoot(v)
		v.it.noArrMeta = false
	} else {
		rootEnd, _, strBytes, err = validateSyntaxRootGrammar(v)
	}
	if err != nil {
		err = grammarErrorWithPrecedence(v, err)
		v.it.depth = savedDepth
		releaseParser(p)
		return err
	}
	if handled, err := decodeRootRawHook(v, out, src, rootEnd); handled {
		v.it.depth = savedDepth
		releaseParser(p)
		return err
	}
	hint := 0
	if strBytes > 0 {
		hint = strBytes + 16
	}
	err = decodeValidatedMode(v, out, src, hint)
	v.it.depth = savedDepth
	releaseParser(p)
	return err
}

// grammarErrorWithPrecedence returns the error from a full token-validation
// walk when the strict walk reports one. Otherwise it returns the original
// grammar error. encoding/json validates number syntax and string escapes
// before it reports structural grammar errors. The stricter walk therefore
// takes precedence.
func grammarErrorWithPrecedence(v jsonValue, err error) error {
	if verr := v.Validate(); verr != nil {
		return verr
	}
	return err
}

// rootRawTarget reports whether UnmarshalJSON hands the raw root bytes to a
// hook, such as RawMessage, RawString, or a json.Unmarshaler like
// jsontext.Value. Such a target needs the full token-validation pre-pass.
func rootRawTarget(out any) bool {
	switch out.(type) {
	case *RawMessage, *RawString:
		return true
	case json.Unmarshaler:
		return true
	}
	return false
}

// decodeValidatedMode is the fast-path decoder. It decodes with
// encoding/json semantics for numbers in interface targets and copies raw
// bytes out of recycled parser buffers. Each error that leaves this function
// has the public *sj.Error type.
func decodeValidatedMode(
	v jsonValue,
	out any,
	src []byte,
	arenaHint int,
) error {
	// encoding/json treats null as a no-op for concrete scalar targets.
	nullNoop := isNullValueAt(v.it, v.start)
	if h := builtinTargetFor(out); h != nil {
		return h.decode(v, efaceDataPtr(out), nullNoop)
	}
	// Root slices of direct structs write the slice header of the caller
	// directly. This avoids reflect.Value construction and dispatch on the hot
	// small path.
	if store, sliceType, elemPlan, hdr, ok := rootDirectStructSlice(v, out); ok &&
		v.it.count() > 0 && v.it.byteAt(0) == '[' &&
		hdr.length == 0 && hdr.capacity == 0 {
		ctx := decodeContext{
			plans:       store,
			arenaHint:   arenaHint,
			jsonNumbers: true,
			strict:      true,
			copyRaw:     true,
			src:         src,
			depth:       2,
		}
		if elemPlan.canonicalDirect && v.it.base == 0 {
			capCount := countDirectBraces(v.it.b[:v.it.n])
			if _, ok := decodeDirectStructCanonicalSlice(
				v.it,
				sliceType,
				elemPlan,
				hdr,
				&ctx,
				capCount,
			); ok {
				return nil
			}
			_, err := decodeDirectStructSliceGeneric(
				v.it,
				0,
				sliceType,
				elemPlan,
				hdr,
				&ctx,
				capCount,
			)
			return err
		}
		if elemPlan.allDirect && !elemPlan.hasDirectStr {
			if elemPlan.rawFloatFast && v.it.n > rawFloatMinInput {
				if decodeDirectFloatStructArrayRaw(v.it, sliceType, elemPlan, hdr) {
					return nil
				}
			} else if decodeDirectStructArrayRaw(v.it, sliceType, elemPlan, hdr) {
				return nil
			}
		}
		_, err := decodeDirectStructSlice(v.it, 0, sliceType, elemPlan, hdr, &ctx)
		return err
	}
	outType := reflect.TypeOf(out)
	if outType == nil || outType.Kind() != reflect.Pointer {
		return sj.ErrorAt(sj.CodeIncorrectType, -1)
	}
	data := noEscapePtr(efaceDataPtr(out))
	if data == nil {
		return sj.ErrorAt(sj.CodeIncorrectType, -1)
	}
	rv := reflect.NewAt(outType.Elem(), data)
	ctx := decodeContext{
		plans:       v.it.decodePlanStore(),
		arenaHint:   arenaHint,
		jsonNumbers: true,
		strict:      true,
		copyRaw:     true,
		src:         src,
		depth:       1,
	}
	_, err := decodeValueAt(v.it, v.start, rv.Elem(), &ctx)
	return err
}

// strictNullAtom checks the null literal at start in b[:n] with the same
// delimiter rule as the document validator.
func strictNullAtom(b []byte, n, start int) error {
	if k, _ := atomKindAt(b, start, n); k != scalarNull {
		return errAt(sj.CodeLiteral, int64(start))
	}
	if e := start + 4; e < n && !isJSONSpaceOrDelimiter(b[e]) {
		return errAt(sj.CodeLiteral, int64(start))
	}
	return nil
}

// strictDelimits reports whether the raw byte at q is the array delimiter
// that must follow a parsed element. It skips JSON whitespace. A false result
// sends the whole array to the generic path. Grammar errors then keep their
// exact codes.
func strictDelimits(b []byte, n, q int) bool {
	for q < n && isJSONSpace(b[q]) {
		q++
	}
	return q < n && (b[q] == ',' || b[q] == ']')
}

// decodeInt64SWAR parses a short JSON integer token that starts at b[start]
// with one 8-byte SWAR digit check. It declines tokens longer than seven
// digits, tokens with a leading zero, and tokens near the end of the input.
// parseInt64EndFast then keeps the exact syntax and overflow handling.
func decodeInt64SWAR(b []byte, start, n int) (int64, int, bool) {
	if start >= n {
		return 0, 0, false
	}
	c := b[start]
	neg := int(((uint32(c) ^ 45) - 1) >> 31)
	if neg == 0 && (c < '0' || c > '9') {
		return 0, 0, false
	}
	p := start + neg
	if p+8 > n {
		return 0, 0, false
	}
	chunk := binary.LittleEndian.Uint64(b[p:])
	non := number.MarkNonDigits(chunk)
	if non == 0 {
		return 0, 0, false
	}
	cnt := int(bits.TrailingZeros64(non) >> 3)
	if cnt == 0 || cnt > 7 || (chunk&0xff == '0' && cnt > 1) {
		return 0, 0, false
	}
	pos := p + cnt
	if !number.NumberTerminators[b[pos]] {
		return 0, 0, false
	}
	mag := number.Digits8SWAR(chunk << (64 - 8*uint(cnt)))
	if neg != 0 {
		if mag > 1<<63 {
			return 0, 0, false
		}
		if mag == 1<<63 {
			return math.MinInt64, pos, true
		}
		return -int64(mag), pos, true
	}
	if mag > math.MaxInt64 {
		return 0, 0, false
	}
	return int64(mag), pos, true
}

// strictRootInt64Slice decodes a root array of int64 values in one pass. It
// checks the grammar that jsonValue.Validate covers: separators, null atoms,
// number syntax, and trailing content. handled is false when the input needs
// the generic validating decoder.
func strictRootInt64Slice(it *iterator) ([]int64, bool, error) {
	total := it.idxLen
	n := it.n
	b := it.b
	if it.err != sj.CodeOK || total == 0 {
		return nil, false, nil
	}
	idx := it.idx
	base := it.base
	if b[int(idx[0]-base)] != '[' {
		return nil, false, nil
	}
	if 1 > int(it.maxDepth&depthMask) {
		return nil, false, nil
	}
	p := 1
	if p >= total {
		return nil, true, errAt(sj.CodeIncomplete, int64(n))
	}
	if b[int(idx[p]-base)] == ']' {
		p++
		if p < total {
			return nil, true, errAt(sj.CodeTrailingContent, int64(int(idx[p]-base)))
		}
		return []int64{}, true, nil
	}
	// Each element occupies at least one structural index entry. A comma entry
	// separates each pair of elements. total/2 therefore covers the largest
	// array that the loop can accept.
	out := make([]int64, total/2)
	k := 0
	for {
		if p >= total {
			return nil, true, errAt(sj.CodeIncomplete, int64(n))
		}
		start := int(idx[p] - base)
		c := b[start]
		switch {
		case c == 'n':
			if err := strictNullAtom(b, n, start); err != nil {
				return nil, true, err
			}
			out[k] = 0
			k++
			p++
		case c == '-' || (c >= '0' && c <= '9'):
			if v, next, ok := decodeInt64SWAR(b, start, n); ok {
				if next < n && b[next] == ',' && p+1 < total &&
					int(idx[p+1]-base) == next {
					out[k] = v
					k++
					p += 2
					continue
				}
				if !strictDelimits(b, n, next) {
					return nil, false, nil
				}
				out[k] = v
				k++
				p++
			} else if v, next, ok := parseInt64EndFast(b, start, n); ok {
				if !strictDelimits(b, n, next) {
					return nil, false, nil
				}
				out[k] = v
				k++
				p++
			} else {
				end, code, off := number.ScanNumberStatus(b, start, n)
				if code != sj.CodeOK {
					return nil, true, errAt(code, off)
				}
				if err := validateNumberValue(b, start, end); err != nil {
					return nil, true, err
				}
				v, np, err := int64ElemAt(it, p)
				if err != nil {
					return nil, true, err
				}
				out[k] = v
				k++
				p = np
			}
		default:
			return nil, false, nil
		}
		if p >= total {
			return nil, true, errAt(sj.CodeIncomplete, int64(n))
		}
		switch b[int(idx[p]-base)] {
		case ']':
			p++
			if p < total {
				return nil, true, errAt(sj.CodeTrailingContent, int64(int(idx[p]-base)))
			}
			return out[:k], true, nil
		case ',':
			p++
			if p >= total || b[int(idx[p]-base)] == ']' {
				off := n
				if p < total {
					off = int(idx[p] - base)
				}
				return nil, true, errAt(sj.CodeSyntax, int64(off))
			}
		default:
			return nil, true, errAt(sj.CodeSyntax, int64(int(idx[p]-base)))
		}
	}
}

// strictRootFloat64Slice is strictRootInt64Slice for float64 elements.
func strictRootFloat64Slice(it *iterator) ([]float64, bool, error) {
	total := it.idxLen
	n := it.n
	b := it.b
	if it.err != sj.CodeOK || total == 0 {
		return nil, false, nil
	}
	idx := it.idx
	base := it.base
	if b[int(idx[0]-base)] != '[' {
		return nil, false, nil
	}
	if 1 > int(it.maxDepth&depthMask) {
		return nil, false, nil
	}
	p := 1
	if p >= total {
		return nil, true, errAt(sj.CodeIncomplete, int64(n))
	}
	if b[int(idx[p]-base)] == ']' {
		p++
		if p < total {
			return nil, true, errAt(sj.CodeTrailingContent, int64(int(idx[p]-base)))
		}
		return []float64{}, true, nil
	}
	out := make([]float64, total/2)
	k := 0
	for {
		if p >= total {
			return nil, true, errAt(sj.CodeIncomplete, int64(n))
		}
		start := int(idx[p] - base)
		c := b[start]
		switch {
		case c == 'n':
			if err := strictNullAtom(b, n, start); err != nil {
				return nil, true, err
			}
			out[k] = 0
			k++
			p++
		case c == '-' || (c >= '0' && c <= '9'):
			if v, next, ok := parseFloatFast(b, start, n); ok {
				if next < n && b[next] == ',' && p+1 < total &&
					int(idx[p+1]-base) == next {
					out[k] = v
					k++
					p += 2
					continue
				}
				if !strictDelimits(b, n, next) {
					return nil, false, nil
				}
				out[k] = v
				k++
				p++
			} else {
				end, code, off := number.ScanNumberStatus(b, start, n)
				if code != sj.CodeOK {
					return nil, true, errAt(code, off)
				}
				if err := validateNumberValue(b, start, end); err != nil {
					return nil, true, err
				}
				v, np, err := float64ElemAt(it, p)
				if err != nil {
					return nil, true, err
				}
				out[k] = v
				k++
				p = np
			}
		default:
			return nil, false, nil
		}
		if p >= total {
			return nil, true, errAt(sj.CodeIncomplete, int64(n))
		}
		switch b[int(idx[p]-base)] {
		case ']':
			p++
			if p < total {
				return nil, true, errAt(sj.CodeTrailingContent, int64(int(idx[p]-base)))
			}
			return out[:k], true, nil
		case ',':
			p++
			if p >= total || b[int(idx[p]-base)] == ']' {
				off := n
				if p < total {
					off = int(idx[p] - base)
				}
				return nil, true, errAt(sj.CodeSyntax, int64(off))
			}
		default:
			return nil, true, errAt(sj.CodeSyntax, int64(int(idx[p]-base)))
		}
	}
}

// strictRootStringSlice uses the flat string-array decoder for root arrays of
// strings. It adds the trailing-comma and trailing-content checks.
func strictRootStringSlice(it *iterator) ([]string, bool, error) {
	total := it.count()
	if it.err != sj.CodeOK || total == 0 || it.byteAt(0) != '[' {
		return nil, false, nil
	}
	if 1 > int(it.maxDepth&depthMask) {
		return nil, false, nil
	}
	out, end, ok := decodeStringArrayRootFast(it, 0)
	if !ok || end < 1 || end > total {
		return nil, false, nil
	}
	if end >= 2 && it.byteAt(end-2) == ',' {
		return nil, true, errAt(sj.CodeSyntax, int64(it.at(end-1)))
	}
	if end < total {
		return nil, true, errAt(sj.CodeTrailingContent, int64(it.at(end)))
	}
	return out, true, nil
}

func markDecodeError(v jsonValue, err error) {
	if err != nil && sj.CodeOf(err).IsFatal() && v.it != nil {
		v.it.markDead()
	}
}

// builtinTargetHandler describes one built-in root target type. It holds the
// validated-mode decoder for the data word, and optionally the strict root
// decoder that validates during decode.
type builtinTargetHandler struct {
	typeWord unsafe.Pointer
	decode   func(v jsonValue, data unsafe.Pointer, nullNoop bool) error
	strict   func(v jsonValue, data unsafe.Pointer) (bool, error)
}

var builtinTargets = [...]builtinTargetHandler{
	{typeWord: efaceTypeWord(any((*bool)(nil))), decode: builtinDecodeBool},
	{typeWord: efaceTypeWord(any((*string)(nil))), decode: builtinDecodeString},
	{typeWord: efaceTypeWord(any((*int64)(nil))), decode: builtinDecodeInt64},
	{typeWord: efaceTypeWord(any((*uint64)(nil))), decode: builtinDecodeUint64},
	{typeWord: efaceTypeWord(any((*float64)(nil))), decode: builtinDecodeFloat64},
	{
		typeWord: efaceTypeWord(any((*[]int64)(nil))),
		decode:   builtinDecodeInt64Slice,
		strict:   builtinStrictInt64Slice,
	},
	{
		typeWord: efaceTypeWord(any((*[]float64)(nil))),
		decode:   builtinDecodeFloat64Slice,
		strict:   builtinStrictFloat64Slice,
	},
	{
		typeWord: efaceTypeWord(any((*[]string)(nil))),
		decode:   builtinDecodeStringSlice,
		strict:   builtinStrictStringSlice,
	},
	{
		typeWord: efaceTypeWord(any((*[][]int64)(nil))),
		decode:   builtinDecodeInt64Matrix,
	},
}

// builtinTargetFor returns the handler for the dynamic type of out, or nil
// when out is not a built-in target.
func builtinTargetFor(out any) *builtinTargetHandler {
	tw := efaceTypeWord(out)
	if tw == nil {
		return nil
	}
	for i := range builtinTargets {
		if builtinTargets[i].typeWord == tw {
			return &builtinTargets[i]
		}
	}
	return nil
}

func builtinDecodeBool(v jsonValue, data unsafe.Pointer, nullNoop bool) error {
	if data == nil {
		return sj.ErrorAt(sj.CodeIncorrectType, -1)
	}
	if nullNoop {
		return nil
	}
	return decodeBoolInto(v, (*bool)(data))
}

func builtinDecodeString(v jsonValue, data unsafe.Pointer, nullNoop bool) error {
	if data == nil {
		return sj.ErrorAt(sj.CodeIncorrectType, -1)
	}
	if nullNoop {
		return nil
	}
	return decodeStringInto(v, (*string)(data))
}

func builtinDecodeInt64(v jsonValue, data unsafe.Pointer, nullNoop bool) error {
	if data == nil {
		return sj.ErrorAt(sj.CodeIncorrectType, -1)
	}
	if nullNoop {
		return nil
	}
	return decodeIntInto(v, (*int64)(data))
}

func builtinDecodeUint64(v jsonValue, data unsafe.Pointer, nullNoop bool) error {
	if data == nil {
		return sj.ErrorAt(sj.CodeIncorrectType, -1)
	}
	if nullNoop {
		return nil
	}
	return decodeUintInto(v, (*uint64)(data))
}

func builtinDecodeFloat64(v jsonValue, data unsafe.Pointer, nullNoop bool) error {
	if data == nil {
		return sj.ErrorAt(sj.CodeIncorrectType, -1)
	}
	if nullNoop {
		return nil
	}
	return decodeFloatInto(v, (*float64)(data))
}

func builtinDecodeInt64Slice(v jsonValue, data unsafe.Pointer, _ bool) error {
	if data == nil {
		return sj.ErrorAt(sj.CodeIncorrectType, -1)
	}
	return decodeInt64SliceInto(v, (*[]int64)(data))
}

func builtinDecodeFloat64Slice(v jsonValue, data unsafe.Pointer, _ bool) error {
	if data == nil {
		return sj.ErrorAt(sj.CodeIncorrectType, -1)
	}
	return decodeFloat64SliceInto(v, (*[]float64)(data))
}

func builtinDecodeStringSlice(v jsonValue, data unsafe.Pointer, _ bool) error {
	if data == nil {
		return sj.ErrorAt(sj.CodeIncorrectType, -1)
	}
	return decodeStringSliceInto(v, (*[]string)(data))
}

func builtinDecodeInt64Matrix(v jsonValue, data unsafe.Pointer, _ bool) error {
	if data == nil {
		return sj.ErrorAt(sj.CodeIncorrectType, -1)
	}
	return decodeInt64MatrixInto(v, (*[][]int64)(data))
}

func builtinStrictInt64Slice(v jsonValue, data unsafe.Pointer) (bool, error) {
	if data == nil {
		return false, nil
	}
	p := (*[]int64)(data)
	res, handled, err := strictRootInt64Slice(v.it)
	if handled {
		if err == nil {
			*p = res
		}
		markDecodeError(v, err)
	}
	return handled, err
}

func builtinStrictFloat64Slice(v jsonValue, data unsafe.Pointer) (bool, error) {
	if data == nil {
		return false, nil
	}
	p := (*[]float64)(data)
	res, handled, err := strictRootFloat64Slice(v.it)
	if handled {
		if err == nil {
			*p = res
		}
		markDecodeError(v, err)
	}
	return handled, err
}

func builtinStrictStringSlice(v jsonValue, data unsafe.Pointer) (bool, error) {
	if data == nil {
		return false, nil
	}
	p := (*[]string)(data)
	res, handled, err := strictRootStringSlice(v.it)
	if handled {
		if err == nil {
			*p = res
		}
		markDecodeError(v, err)
	}
	return handled, err
}

// decodeStrictBuiltinSlice assigns a root built-in slice target from the
// strict decoders. Those decoders validate during decode.
func decodeStrictBuiltinSlice(v jsonValue, out any) (bool, error) {
	if v.start != 0 || v.it == nil || v.it.err != sj.CodeOK {
		return false, nil
	}
	h := builtinTargetFor(out)
	if h == nil || h.strict == nil {
		return false, nil
	}
	return h.strict(v, efaceDataPtr(out))
}

// isNullValueAt reports whether the value at index pos is the JSON literal
// null. Only structural index positions are valid inputs.
func isNullValueAt(it *iterator, pos int) bool {
	if it == nil || pos < 0 || pos >= it.count() {
		return false
	}
	if pos == 0 && it.scalarKind != scalarNone {
		return it.scalarKind == scalarNull
	}
	return it.byteAt(pos) == 'n'
}

// errAt returns the shared error for code and offset, or nil for CodeOK.
func errAt(code sj.Code, offset int64) error {
	if code == sj.CodeOK {
		return nil
	}
	return sj.ErrorAt(code, offset)
}

var errIO = sj.ErrorAt(sj.CodeIO, -1)

// noEscapePtr returns p unchanged. The compiler does not mark the result as
// escaping at the call site.
func noEscapePtr(p unsafe.Pointer) unsafe.Pointer { return p }
