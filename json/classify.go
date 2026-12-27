package json

import (
	"bytes"
	"encoding"
	stdjson "encoding/json"
	"encoding/json/jsontext"
	"errors"
	"io"
	"reflect"
	"slices"
	"strconv"
	"strings"

	sj "github.com/sleepingeight/sj"
	"github.com/sleepingeight/sj/decode"
	"github.com/sleepingeight/sj/encode"
)

// validJSONNumber reports whether s matches the JSON number grammar.
func validJSONNumber(s string) bool {
	i := 0
	if i < len(s) && s[i] == '-' {
		i++
	}
	if i >= len(s) {
		return false
	}
	switch {
	case s[i] == '0':
		i++
	case s[i] >= '1' && s[i] <= '9':
		i++
		for i < len(s) && s[i] >= '0' && s[i] <= '9' {
			i++
		}
	default:
		return false
	}
	if i < len(s) && s[i] == '.' {
		i++
		if i >= len(s) || s[i] < '0' || s[i] > '9' {
			return false
		}
		for i < len(s) && s[i] >= '0' && s[i] <= '9' {
			i++
		}
	}
	if i < len(s) && (s[i] == 'e' || s[i] == 'E') {
		i++
		if i < len(s) && (s[i] == '+' || s[i] == '-') {
			i++
		}
		if i >= len(s) || s[i] < '0' || s[i] > '9' {
			return false
		}
		for i < len(s) && s[i] >= '0' && s[i] <= '9' {
			i++
		}
	}
	return i == len(s)
}

// classifyOptions selects how classifyError runs encoding/json again on a
// decode failure.
type classifyOptions struct {
	base       int64 // adds to the reported offset
	stream     bool  // use a streaming decoder, not Unmarshal
	mirrorHook bool  // classify targets with a hook by a hook-free mirror
	shadow     bool  // copy interface slots from the live target v
}

// classifyError runs encoding/json over data against a fresh target shaped
// like v. It returns the mapped classification error, or nil when
// classification is declined or encoding/json accepts the input. It runs only
// on the failure path, so successful decodes pay nothing. It skips targets
// with custom unmarshal hooks unless mirrorHook is set. With mirrorHook, it
// classifies them against a hook-free mirror and does not invoke user code
// twice. With shadow, the target holds fresh pointers in the interface slots
// where v holds pointers. Then encoding/json follows the same indirect path as
// the SJ decoder and reports the same kind, type, struct, and field context.
// With stream, a truncated value reports io.ErrUnexpectedEOF.
func classifyError(
	cause *sj.Error,
	data []byte,
	v any,
	opt classifyOptions,
) error {
	t := targetElemType(v)
	if t == nil {
		return nil
	}
	var serr error
	if typeHasCustomUnmarshal(t, make(map[reflect.Type]bool)) {
		if !opt.mirrorHook {
			return nil
		}
		serr = stdClassifyMirrored(data, t)
	} else {
		tmp := reflect.New(t)
		if opt.shadow {
			if rv := reflect.ValueOf(v); rv.Kind() == reflect.Pointer && !rv.IsNil() &&
				containsInterfaceSlot(t) {
				if shadow, ok := shadowClassifyTarget(rv.Elem(), 0); ok {
					tmp.Elem().Set(shadow)
				}
			}
		}
		if opt.stream {
			serr = stdjson.NewDecoder(bytes.NewReader(data)).Decode(tmp.Interface())
		} else {
			serr = stdjson.Unmarshal(data, tmp.Interface())
		}
	}
	if serr == nil {
		return nil
	}
	if errors.Is(serr, io.ErrUnexpectedEOF) {
		return io.ErrUnexpectedEOF
	}
	if opt.base != 0 {
		switch e := serr.(type) {
		case *stdjson.SyntaxError:
			cp := *e
			cp.Offset += opt.base
			serr = &cp
		case *stdjson.UnmarshalTypeError:
			cp := *e
			cp.Offset += opt.base
			serr = &cp
		}
	}
	return mapStdClassified(serr, cause)
}

// stdClassifyMirrored classifies a failure whose target type reaches an
// unmarshal hook. A direct encoding/json run on that target would call user
// code a second time, so this function uses a hook-free mirror instead. In the
// mirror, fields with an unmarshal hook type become any, which accepts every
// JSON value. The other fields keep their names, tags, and types.
// The mirror error reports the same kind, field path, and offset for each
// failure outside a hook field. Failures from user hooks never reach this
// function, and the function returns nil when the type cannot be mirrored.
func stdClassifyMirrored(data []byte, t reflect.Type) error {
	mirror, ok := hookFreeMirror(t, 0, make(map[reflect.Type]bool))
	if !ok {
		return nil
	}
	tmp := reflect.New(mirror)
	serr := stdjson.Unmarshal(data, tmp.Interface())
	if ute, ok := serr.(*stdjson.UnmarshalTypeError); ok && ute.Struct == "" {
		// The mirror types are anonymous; restore the original struct name
		// encoding/json would report for a top-level struct target.
		base := t
		for base.Kind() == reflect.Pointer {
			base = base.Elem()
		}
		if base.Kind() == reflect.Struct && base.Name() != "" {
			cp := *ute
			cp.Struct = base.Name()
			serr = &cp
		}
	}
	return serr
}

// mirrorTypeMaxDepth bounds the type walks that build encoding/json
// classification mirrors. Each hookFreeMirror level can construct a fresh
// anonymous type with reflect.StructOf, reflect.MapOf, reflect.SliceOf, or
// reflect.ArrayOf. Thus the walk stops at a fixed depth, and classification
// falls back to the engine error. The shadow walk in
// containsInterfaceSlotDepth and shadowClassifyTarget reads types from the
// live values and does not build types. It stops at half this depth.
const (
	mirrorTypeMaxDepth     = 32
	shadowClassifyMaxDepth = mirrorTypeMaxDepth / 2
)

var emptyInterfaceType = reflect.TypeFor[any]()

// hookFreeMirror returns a type with the same JSON field names, tags, and
// plain kinds as t. In the result, any type that implements an unmarshal hook
// becomes any. A type already in the mirror, such as a recursive type, also
// maps to any. The function does not mirror anonymous embedded fields or kinds
// that JSON does not support, and reports false for them.
func hookFreeMirror(
	t reflect.Type,
	depth int,
	active map[reflect.Type]bool,
) (mirror reflect.Type, ok bool) {
	if t == nil || depth > mirrorTypeMaxDepth {
		return nil, false
	}
	if typeHasUnmarshalHook(t) || active[t] {
		return emptyInterfaceType, true
	}
	switch t.Kind() {
	case reflect.Pointer:
		active[t] = true
		elem, ok := hookFreeMirror(t.Elem(), depth+1, active)
		delete(active, t)
		if !ok {
			return nil, false
		}
		return reflect.PointerTo(elem), true
	case reflect.Slice:
		active[t] = true
		elem, ok := hookFreeMirror(t.Elem(), depth+1, active)
		delete(active, t)
		if !ok {
			return nil, false
		}
		return reflect.SliceOf(elem), true
	case reflect.Array:
		active[t] = true
		elem, ok := hookFreeMirror(t.Elem(), depth+1, active)
		delete(active, t)
		if !ok {
			return nil, false
		}
		return reflect.ArrayOf(t.Len(), elem), true
	case reflect.Map:
		active[t] = true
		key, ok := hookFreeMirror(t.Key(), depth+1, active)
		if ok {
			var elem reflect.Type
			elem, ok = hookFreeMirror(t.Elem(), depth+1, active)
			delete(active, t)
			if ok {
				return mirroredMapOf(key, elem)
			}
		} else {
			delete(active, t)
		}
		return nil, false
	case reflect.Interface:
		// Fields declared as interfaces accept whatever the dynamic decode of
		// the engine accepts. any keeps the mirror permissive for them.
		return emptyInterfaceType, true
	case reflect.Struct:
		active[t] = true
		var cands []mirrorFieldCandidate
		ok := collectMirrorFields(t, depth+1, active, &cands)
		delete(active, t)
		if !ok {
			return nil, false
		}
		return mirroredStructOf(mirrorStructFields(cands))
	case reflect.Bool, reflect.String,
		reflect.Int, reflect.Int8, reflect.Int16, reflect.Int32, reflect.Int64,
		reflect.Uint, reflect.Uint8, reflect.Uint16, reflect.Uint32,
		reflect.Uint64, reflect.Uintptr, reflect.Float32, reflect.Float64:
		return t, true
	default:
		return nil, false
	}
}

// mirrorFieldCandidate is one promoted JSON field of a mirrored struct.
type mirrorFieldCandidate struct {
	jsonName string
	typ      reflect.Type
	depth    int
}

// collectMirrorFields gathers the JSON fields of struct type t. It flattens
// anonymous embedded structs in the same way that encoding/json promotes
// their fields.
func collectMirrorFields(t reflect.Type, depth int, active map[reflect.Type]bool,
	out *[]mirrorFieldCandidate) bool {
	if depth > mirrorTypeMaxDepth {
		return false
	}
	for f := range t.Fields() {
		if f.Anonymous {
			ft := f.Type
			for ft.Kind() == reflect.Pointer {
				ft = ft.Elem()
			}
			if ft.Kind() != reflect.Struct || typeHasUnmarshalHook(f.Type) {
				return false
			}
			if !collectMirrorFields(ft, depth+1, active, out) {
				return false
			}
			continue
		}
		if !f.IsExported() {
			continue
		}
		name, _, _ := strings.Cut(f.Tag.Get("json"), ",")
		if name == "-" {
			continue
		}
		if name == "" {
			name = f.Name
		}
		mt, ok := hookFreeMirror(f.Type, depth+1, active)
		if !ok {
			return false
		}
		*out = append(*out, mirrorFieldCandidate{jsonName: name, typ: mt, depth: depth})
	}
	return true
}

// mirrorStructFields resolves promoted field conflicts as encoding/json
// documents them. The shallowest field wins, and the function drops
// equal-depth conflicts. It renames fields by position so reflect.StructOf
// accepts them. The json tag keeps the resolved name.
func mirrorStructFields(cands []mirrorFieldCandidate) []reflect.StructField {
	byName := make(map[string][]mirrorFieldCandidate, len(cands))
	for _, c := range cands {
		byName[c.jsonName] = append(byName[c.jsonName], c)
	}
	names := make([]string, 0, len(byName))
	for name := range byName {
		names = append(names, name)
	}
	slices.Sort(names)
	fields := make([]reflect.StructField, 0, len(names))
	for i, name := range names {
		group := byName[name]
		best, bestDepth, tied := group[0], group[0].depth, false
		for _, c := range group[1:] {
			switch {
			case c.depth < bestDepth:
				best, bestDepth, tied = c, c.depth, false
			case c.depth == bestDepth:
				tied = true
			}
		}
		if tied {
			continue
		}
		fields = append(fields, reflect.StructField{
			Name: "F" + strconv.Itoa(i),
			Type: best.typ,
			Tag:  reflect.StructTag(`json:"` + name + `"`),
		})
	}
	return fields
}

// mirroredStructOf builds a struct type. It reports false when reflect rejects
// the field set.
func mirroredStructOf(fields []reflect.StructField) (rt reflect.Type, ok bool) {
	defer func() {
		if recover() != nil {
			rt, ok = nil, false
		}
	}()
	return reflect.StructOf(fields), true
}

// mirroredMapOf builds a map type. It reports false when reflect rejects the
// key type.
func mirroredMapOf(key, elem reflect.Type) (rt reflect.Type, ok bool) {
	defer func() {
		if recover() != nil {
			rt, ok = nil, false
		}
	}()
	return reflect.MapOf(key, elem), true
}

// stdNumberType is encoding/json.Number. It has a jsontext unmarshal hook in
// Go 1.27 and is standard-library code. Thus classification can run it again
// on a fresh target to get the exact encoding/json error.
var stdNumberType = reflect.TypeFor[stdjson.Number]()

// isStdNumber reports whether t is encoding/json.Number or a pointer to it.
func isStdNumber(t reflect.Type) bool {
	return t == stdNumberType ||
		(t != nil && t.Kind() == reflect.Pointer && t.Elem() == stdNumberType)
}

// typeHasUnmarshalHook reports whether t, as a value or through its pointer,
// implements one of the encoding/json unmarshal hooks.
func typeHasUnmarshalHook(t reflect.Type) bool {
	if t == nil || isStdNumber(t) {
		return false
	}
	pt := t
	if t.Kind() != reflect.Pointer {
		pt = reflect.PointerTo(t)
	}
	return pt.Implements(stdJSONUnmarshalerType) ||
		pt.Implements(textTextUnmarshalerType) ||
		pt.Implements(stdJSONUnmarshalerFromType)
}

// containsInterfaceSlot reports whether t has an interface slot that code can
// reach through exported struct fields, pointers, slices, arrays, or maps.
func containsInterfaceSlot(t reflect.Type) bool {
	return containsInterfaceSlotDepth(t, 0)
}

func containsInterfaceSlotDepth(t reflect.Type, depth int) bool {
	if t == nil || depth > shadowClassifyMaxDepth {
		return false
	}
	switch t.Kind() {
	case reflect.Interface:
		return true
	case reflect.Pointer, reflect.Slice, reflect.Array:
		return containsInterfaceSlotDepth(t.Elem(), depth+1)
	case reflect.Map:
		return containsInterfaceSlotDepth(t.Key(), depth+1) ||
			containsInterfaceSlotDepth(t.Elem(), depth+1)
	case reflect.Struct:
		for f := range t.Fields() {
			if f.PkgPath != "" {
				continue
			}
			if containsInterfaceSlotDepth(f.Type, depth+1) {
				return true
			}
		}
	}
	return false
}

// shadowClassifyTarget mirrors v as a freshly decoded value would see it.
// Scalars and containers of plain values become their zero values. An
// interface that holds a non-nil pointer keeps that pointer type with a fresh
// zero pointee and a mirrored pointee. If the mirror cannot be built, the
// function reports false and the caller classifies against a zero target.
func shadowClassifyTarget(v reflect.Value, depth int) (reflect.Value, bool) {
	if depth > shadowClassifyMaxDepth || !v.IsValid() {
		return reflect.Value{}, false
	}
	t := v.Type()
	switch t.Kind() {
	case reflect.Interface:
		if v.IsNil() {
			return reflect.Zero(t), true
		}
		e := v.Elem()
		if e.Kind() == reflect.Pointer && e.IsNil() {
			return reflect.Zero(t), true
		}
		sh, ok := shadowClassifyTarget(e, depth+1)
		if !ok {
			return reflect.Value{}, false
		}
		out := reflect.New(t).Elem()
		if !sh.Type().AssignableTo(t) && !sh.Type().Implements(t) {
			return reflect.Value{}, false
		}
		out.Set(sh)
		return out, true
	case reflect.Pointer:
		if v.IsNil() {
			return reflect.Zero(t), true
		}
		ptr := reflect.New(t.Elem())
		if shadow, ok := shadowClassifyTarget(v.Elem(), depth+1); ok {
			ptr.Elem().Set(shadow)
		}
		return ptr, true
	case reflect.Struct:
		out := reflect.New(t).Elem()
		for i := range t.NumField() {
			f := t.Field(i)
			if f.PkgPath != "" || !containsInterfaceSlot(f.Type) {
				continue
			}
			if sh, ok := shadowClassifyTarget(v.Field(i), depth+1); ok {
				out.Field(i).Set(sh)
			}
		}
		return out, true
	case reflect.Slice:
		if v.IsNil() {
			return reflect.Zero(t), true
		}
		out := reflect.MakeSlice(t, v.Len(), v.Len())
		for i := range v.Len() {
			sh, ok := shadowClassifyTarget(v.Index(i), depth+1)
			if !ok {
				return reflect.Value{}, false
			}
			out.Index(i).Set(sh)
		}
		return out, true
	case reflect.Array:
		out := reflect.New(t).Elem()
		for i := range v.Len() {
			if sh, ok := shadowClassifyTarget(v.Index(i), depth+1); ok {
				out.Index(i).Set(sh)
			}
		}
		return out, true
	case reflect.Map:
		if v.IsNil() {
			return reflect.Zero(t), true
		}
		keyHasSlot := containsInterfaceSlot(t.Key())
		elemHasSlot := containsInterfaceSlot(t.Elem())
		out := reflect.MakeMapWithSize(t, v.Len())
		iter := v.MapRange()
		for iter.Next() {
			key := iter.Key()
			if keyHasSlot {
				shk, ok := shadowClassifyTarget(key, depth+1)
				if !ok {
					return reflect.Value{}, false
				}
				key = shk
			}
			var val reflect.Value
			if elemHasSlot {
				shv, ok := shadowClassifyTarget(iter.Value(), depth+1)
				if !ok {
					return reflect.Value{}, false
				}
				val = shv
			} else {
				val = reflect.Zero(t.Elem())
			}
			out.SetMapIndex(key, val)
		}
		return out, true
	default:
		return reflect.Zero(t), true
	}
}

var (
	stdJSONUnmarshalerType     = reflect.TypeFor[stdjson.Unmarshaler]()
	textTextUnmarshalerType    = reflect.TypeFor[encoding.TextUnmarshaler]()
	stdJSONUnmarshalerFromType = reflect.TypeFor[interface {
		UnmarshalJSONFrom(dec *jsontext.Decoder) error
	}]()
)

// typeHasCustomUnmarshal reports whether t or a type reachable from it
// implements one of the encoding/json unmarshal hooks.
func typeHasCustomUnmarshal(t reflect.Type, seen map[reflect.Type]bool) bool {
	if t == nil || seen[t] || isStdNumber(t) {
		return false
	}
	seen[t] = true
	pt := t
	if t.Kind() != reflect.Pointer {
		pt = reflect.PointerTo(t)
	}
	if pt.Implements(stdJSONUnmarshalerType) || pt.Implements(textTextUnmarshalerType) ||
		pt.Implements(stdJSONUnmarshalerFromType) {
		return true
	}
	if t.Kind() == reflect.Pointer {
		return typeHasCustomUnmarshal(t.Elem(), seen)
	}
	switch t.Kind() {
	case reflect.Struct:
		for f := range t.Fields() {
			if !f.IsExported() && f.PkgPath != "" {
				continue
			}
			if typeHasCustomUnmarshal(f.Type, seen) {
				return true
			}
		}
	case reflect.Slice, reflect.Array:
		return typeHasCustomUnmarshal(t.Elem(), seen)
	case reflect.Map:
		return typeHasCustomUnmarshal(t.Key(), seen) || typeHasCustomUnmarshal(t.Elem(), seen)
	}
	return false
}

// mapStdClassified attaches the engine cause to an encoding/json
// classification error and returns it.
func mapStdClassified(err error, cause *sj.Error) error {
	switch e := err.(type) {
	case *stdjson.SyntaxError:
		return wrapSjError(e, cause)
	case *stdjson.UnmarshalTypeError:
		cp := *e
		return wrapSjError(&cp, cause)
	}
	return nil
}

// stdSyntaxError returns an encoding/json SyntaxError for the input that
// causes the failure. encoding/json does not export a constructor for its
// syntax messages. Thus the function calls Unmarshal on data when data is
// available. Otherwise it calls Unmarshal on a minimal fragment that the
// engine code selects and keeps the engine offset.
func stdSyntaxError(data []byte, se *sj.Error) *stdjson.SyntaxError {
	if len(data) > 0 {
		var tmp any
		if serr := stdjson.Unmarshal(data, &tmp); serr != nil {
			if syn, ok := serr.(*stdjson.SyntaxError); ok {
				return syn
			}
		}
	}
	frag := "x"
	if se != nil && (se.Code == sj.CodeIncomplete || se.Code == sj.CodeUnclosedString) {
		frag = `"`
	}
	var tmp any
	if serr := stdjson.Unmarshal([]byte(frag), &tmp); serr != nil {
		if syn, ok := serr.(*stdjson.SyntaxError); ok {
			if se != nil {
				syn.Offset = max(se.Offset, 0)
			}
			return syn
		}
	}
	syn := &stdjson.SyntaxError{}
	if se != nil {
		syn.Offset = max(se.Offset, 0)
	}
	return syn
}

// sjCause returns the first *sj.Error in err's error tree, if any.
func sjCause(err error) *sj.Error {
	if se, ok := err.(*sj.Error); ok {
		return se
	}
	if se, ok := asSjError(err); ok {
		return se
	}
	return nil
}

// mapUnmarshalError maps an SJ error to the encoding/json error type that
// best describes it. Target validation errors take precedence.
func mapUnmarshalError(err error, data []byte, v any) error {
	if err == nil {
		return nil
	}
	if inv := invalidUnmarshalTarget(v); inv != nil {
		return inv
	}
	if ok, mapped := hookSemanticError(err, v); ok {
		return mapped
	}
	var cause *sj.Error
	bse, isBSE := errors.AsType[*decode.ByteSliceError](err)
	if !isBSE {
		se, ok := err.(*sj.Error)
		if !ok {
			se, ok = asSjError(err)
		}
		if !ok {
			return err
		}
		cause = se
	}
	if data != nil {
		opt := classifyOptions{mirrorHook: true, shadow: true}
		if mapped := classifyError(cause, data, v, opt); mapped != nil {
			return mapped
		}
	}
	if isBSE {
		typ := bse.Type
		if typ == nil {
			typ = targetElemType(v)
		}
		return &stdjson.UnmarshalTypeError{
			Value:  "string",
			Type:   typ,
			Offset: bse.Offset,
			Err:    bse.Corrupt,
		}
	}
	se := cause
	switch se.Code {
	case sj.CodeIncorrectType, sj.CodeNumberOutOfRange, sj.CodeNumber,
		sj.CodeLiteral, sj.CodeNumberOverflow:
		if len(data) > 0 && !validErrorToken(data, se.Offset, se.Code) {
			syn := stdSyntaxError(data, se)
			syn.Offset = errorTokenEnd(data, se.Offset)
			return wrapSjError(syn, se)
		}
		val, off := describeValueAt(data, se.Offset)
		if val == "" && se.Code == sj.CodeIncorrectType {
			val = "value"
		}
		typ := targetElemType(v)
		if typ != nil && typ.Kind() == reflect.Interface && typ.NumMethod() == 0 &&
			isNumberCode(se.Code) {
			typ = reflect.TypeFor[float64]()
		}
		return wrapSjError(&stdjson.UnmarshalTypeError{
			Value:  val,
			Type:   typ,
			Offset: off,
		}, se)
	case sj.CodeUnknownField:
		return err
	default:
		return wrapSjError(stdSyntaxError(data, se), se)
	}
}

// validErrorToken reports whether the JSON token at off is syntactically
// valid for the error code that se reports. The engine uses codes such as
// NUMBER_ERROR for malformed tokens and for values that do not fit a Go type.
// Thus the token text decides whether the error is a syntax error or a type
// error.
func validErrorToken(data []byte, off int64, code sj.Code) bool {
	if len(data) == 0 {
		return code == sj.CodeIncorrectType
	}
	if code == sj.CodeIncorrectType {
		return true
	}
	// The engine reports an offset of -1 when it does not know the location of
	// the problem. Some paths report the offset directly after the token. Recover
	// the token from the position that the offset points to.
	start := max(int(off), 0)
	for start < len(data) && isJSONSpace(data[start]) {
		start++
	}
	if start >= len(data) {
		end := len(data)
		for end > 0 && isJSONSpace(data[end-1]) {
			end--
		}
		start = end
		for start > 0 && !isJSONSpace(data[start-1]) &&
			data[start-1] != ',' && data[start-1] != ']' &&
			data[start-1] != '}' && data[start-1] != ':' {
			start--
		}
	}
	if start >= len(data) {
		return code == sj.CodeIncorrectType
	}
	switch code {
	case sj.CodeNumber, sj.CodeNumberOutOfRange, sj.CodeNumberOverflow:
		end := tokenEnd(data, start)
		return validJSONNumber(string(data[start:end]))
	case sj.CodeLiteral:
		var lit string
		switch data[start] {
		case 't':
			lit = "true"
		case 'f':
			lit = "false"
		case 'n':
			lit = "null"
		default:
			return false
		}
		return hasExactToken(data, start, lit)
	}
	return true
}

func hasExactToken(data []byte, start int, tok string) bool {
	end := tokenEnd(data, start)
	return end-start == len(tok) && string(data[start:end]) == tok
}

func tokenEnd(data []byte, start int) int {
	i := start
	for i < len(data) && !isJSONSpace(data[i]) &&
		data[i] != ',' && data[i] != ']' && data[i] != '}' && data[i] != ':' {
		i++
	}
	return i
}

func errorTokenEnd(data []byte, off int64) int64 {
	start := max(int(off), 0)
	for start < len(data) && isJSONSpace(data[start]) {
		start++
	}
	if start >= len(data) {
		return int64(len(data))
	}
	return int64(tokenEnd(data, start))
}

func isNumberCode(c sj.Code) bool {
	return c == sj.CodeNumberOutOfRange || c == sj.CodeNumber ||
		c == sj.CodeLiteral || c == sj.CodeNumberOverflow
}

func asSjError(err error) (*sj.Error, bool) {
	type unwrapper interface{ Unwrap() error }
	for e := err; e != nil; {
		if se, ok := e.(*sj.Error); ok {
			return se, true
		}
		u, ok := e.(unwrapper)
		if !ok {
			return nil, false
		}
		e = u.Unwrap()
	}
	return nil, false
}

func invalidUnmarshalTarget(v any) *stdjson.InvalidUnmarshalError {
	if v == nil {
		return &stdjson.InvalidUnmarshalError{}
	}
	rv := reflect.ValueOf(v)
	if !rv.IsValid() {
		return &stdjson.InvalidUnmarshalError{}
	}
	if rv.Kind() != reflect.Pointer {
		return &stdjson.InvalidUnmarshalError{Type: rv.Type()}
	}
	if rv.IsNil() {
		return &stdjson.InvalidUnmarshalError{Type: rv.Type()}
	}
	return nil
}

func targetElemType(v any) reflect.Type {
	t := reflect.TypeOf(v)
	if t != nil && t.Kind() == reflect.Pointer {
		return t.Elem()
	}
	return t
}

// describeValueAt returns the encoding/json UnmarshalTypeError Value name and
// the end offset of the JSON value at or after byte offset off.
func describeValueAt(data []byte, off int64) (string, int64) {
	if len(data) == 0 {
		return "", 0
	}
	start := min(max(int(off), 0), len(data))
	for start < len(data) && isJSONSpace(data[start]) {
		start++
	}
	if start >= len(data) {
		// Fall back to the first value of the document.
		start = 0
		for start < len(data) && isJSONSpace(data[start]) {
			start++
		}
	}
	end := scanJSONValueEnd(data, start)
	val := ""
	if start < len(data) {
		switch data[start] {
		case '"':
			val = "string"
		case '{':
			val = "object"
		case '[':
			val = "array"
		case 't', 'f':
			val = "bool"
		case 'n':
			val = "null"
		default:
			val = "number " + string(bytes.TrimSpace(data[start:end]))
		}
	}
	if end == 0 {
		end = len(bytes.TrimSpace(data))
	}
	return val, int64(end)
}

func isJSONSpace(c byte) bool {
	return c == ' ' || c == '\t' || c == '\n' || c == '\r'
}

// scanJSONValueEnd finds the end position of the JSON value that starts at
// start. If the value is incomplete, it returns len(data).
func scanJSONValueEnd(data []byte, start int) int {
	if start >= len(data) {
		return start
	}
	switch data[start] {
	case '"':
		i := start + 1
		for i < len(data) {
			c := data[i]
			if c == '\\' {
				i += 2
				continue
			}
			i++
			if c == '"' {
				return i
			}
		}
		return len(data)
	case '{', '[':
		depth := 0
		i := start
		for i < len(data) {
			c := data[i]
			switch c {
			case '"':
				i++
				for i < len(data) {
					if data[i] == '\\' {
						i += 2
						continue
					}
					if data[i] == '"' {
						i++
						break
					}
					i++
				}
				continue
			case '{', '[':
				depth++
			case '}', ']':
				depth--
				if depth == 0 {
					return i + 1
				}
			}
			i++
		}
		return len(data)
	default:
		i := start
		for i < len(data) && !isJSONSpace(data[i]) &&
			data[i] != ',' && data[i] != ']' && data[i] != '}' {
			i++
		}
		return i
	}
}

// mapMarshalError maps an encoder error to the encoding/json error type that
// matches it.
func mapMarshalError(err error, v any) error {
	if err == nil {
		return nil
	}
	if _, ok := err.(*stdjson.MarshalerError); ok {
		return err
	}
	if ne, ok := errors.AsType[*encode.NumberLiteralError](err); ok {
		// encoding/json reports an invalid Number through its own
		// MarshalerError. The message names MarshalJSONTo and *json.Number.
		if _, merr := stdjson.Marshal(stdjson.Number(ne.Literal)); merr != nil {
			return merr
		}
		return err
	}
	if fe, ok := errors.AsType[*encode.NonFiniteFloatError](err); ok {
		f, bits := fe.Value()
		var rv reflect.Value
		if bits == 32 {
			rv = reflect.ValueOf(float32(f))
		} else {
			rv = reflect.ValueOf(f)
		}
		return &stdjson.UnsupportedValueError{
			Value: rv,
			Str:   strconv.FormatFloat(f, 'g', -1, bits),
		}
	}
	if se, ok := asSjError(err); ok {
		if se.Code == sj.CodeIncorrectType {
			t := reflect.TypeOf(v)
			if isUnsupportedMarshalType(t) {
				return &stdjson.UnsupportedTypeError{Type: t}
			}
		}
		return err
	}
	return &stdjson.MarshalerError{Type: reflect.TypeOf(v), Err: err}
}

func isUnsupportedMarshalType(t reflect.Type) bool {
	if t == nil {
		return false
	}
	for t.Kind() == reflect.Pointer {
		t = t.Elem()
	}
	switch t.Kind() {
	case reflect.Func, reflect.Chan, reflect.Complex64, reflect.Complex128,
		reflect.UnsafePointer:
		return true
	case reflect.Map:
		key := t.Key()
		switch key.Kind() {
		case reflect.String,
			reflect.Int, reflect.Int8, reflect.Int16, reflect.Int32, reflect.Int64,
			reflect.Uint, reflect.Uint8, reflect.Uint16, reflect.Uint32,
			reflect.Uint64, reflect.Uintptr:
			return false
		}
		return !key.Implements(reflect.TypeFor[interface {
			MarshalText() ([]byte, error)
		}]())
	}
	return false
}
