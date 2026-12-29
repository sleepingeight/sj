package decode

import (
	"bytes"
	"encoding/binary"
	"math"
	"unsafe"

	"github.com/sleepingeight/sj"

	"github.com/sleepingeight/sj/internal/scan"
	sjstrings "github.com/sleepingeight/sj/internal/strings"
)

func int64ElemAt(it *iterator, pos int) (int64, int, error) {
	t, err := it.valueTypeAt(pos)
	if err != nil {
		return 0, 0, err
	}
	if t == jsonTypeNull {
		return 0, pos + 1, nil
	}
	return it.int64At(pos)
}

func uint64ElemAt(it *iterator, pos int) (uint64, int, error) {
	t, err := it.valueTypeAt(pos)
	if err != nil {
		return 0, 0, err
	}
	if t == jsonTypeNull {
		return 0, pos + 1, nil
	}
	return it.uint64At(pos)
}

func float64ElemAt(it *iterator, pos int) (float64, int, error) {
	t, err := it.valueTypeAt(pos)
	if err != nil {
		return 0, 0, err
	}
	if t == jsonTypeNull {
		return 0, pos + 1, nil
	}
	return it.float64At(pos)
}

func boolElemAt(it *iterator, pos int) (bool, int, error) {
	t, err := it.valueTypeAt(pos)
	if err != nil {
		return false, 0, err
	}
	if t == jsonTypeNull {
		return false, pos + 1, nil
	}
	return it.boolAt(pos)
}

func stringElemAt(it *iterator, pos int) (string, int, error) {
	t, err := it.valueTypeAt(pos)
	if err != nil {
		return "", 0, err
	}
	if t == jsonTypeNull {
		return "", pos + 1, nil
	}
	return it.stringAt(pos)
}

func decodeBoolInto(v jsonValue, dst *bool) error {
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

func decodeStringInto(v jsonValue, dst *string) error {
	it := v.it
	pos := v.start
	if pos >= it.count() {
		return errAt(sj.CodeIncomplete, int64(it.n))
	}
	if it.byteAt(pos) == 'n' {
		*dst = ""
		return nil
	}
	if it.byteAt(pos) != '"' {
		return sj.ErrorAt(sj.CodeIncorrectType, -1)
	}
	if pos+1 >= it.count() {
		return errAt(sj.CodeUnclosedString, int64(it.n))
	}
	start := it.at(pos)
	end := it.at(pos+1) + 1
	bodyStart := start + 1
	bodyLen := end - 1 - bodyStart
	if it.noBackslash {
		*dst = it.fixString(string(it.b[bodyStart : bodyStart+bodyLen]))
		return nil
	}
	body := it.b[bodyStart : bodyStart+bodyLen]
	if bodyLen <= 16 && bodyStart+8 <= len(it.b) {
		hasSlash := false
		if bodyLen <= 8 {
			w := binary.LittleEndian.Uint64(it.b[bodyStart : bodyStart+8])
			hasSlash = scan.EqMaskBytes(w&lowByteMask[bodyLen], '\\') != 0
		} else {
			w0 := binary.LittleEndian.Uint64(it.b[bodyStart : bodyStart+8])
			w1 := binary.LittleEndian.Uint64(it.b[bodyStart+8 : bodyStart+16])
			hasSlash = scan.EqMaskBytes(w0, '\\') != 0 ||
				scan.EqMaskBytes(w1&lowByteMask[bodyLen-8], '\\') != 0
		}
		if !hasSlash {
			*dst = it.fixString(string(body))
			return nil
		}
	} else if bytes.IndexByte(body, '\\') < 0 {
		*dst = it.fixString(string(body))
		return nil
	}
	it.scratch = it.scratch[:0]
	out, err := sjstrings.UnescapeString(it.b, start, end, it.scratch)
	if err != nil {
		return err
	}
	it.scratch = out
	*dst = it.fixString(string(out))
	return nil
}

func decodeIntInto(v jsonValue, dst *int64) error {
	if v.start == 0 && v.it.scalarKind == scalarInt64 {
		*dst = int64(v.it.scalarVal)
		return nil
	}
	n, _, err := int64ElemAt(v.it, v.start)
	if err != nil {
		return err
	}
	*dst = n
	return nil
}

func decodeUintInto(v jsonValue, dst *uint64) error {
	if v.start == 0 {
		switch v.it.scalarKind {
		case scalarUint64:
			*dst = v.it.scalarVal
			return nil
		case scalarInt64:
			if n := int64(v.it.scalarVal); n >= 0 {
				*dst = uint64(n)
				return nil
			}
		}
	}
	n, _, err := uint64ElemAt(v.it, v.start)
	if err != nil {
		return err
	}
	*dst = n
	return nil
}

func decodeFloatInto(v jsonValue, dst *float64) error {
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
		return nil, 0, sj.ErrorAt(sj.CodeIncorrectType, -1)
	}
	if pos+1 >= it.count() {
		return nil, 0, errAt(sj.CodeIncomplete, int64(it.n))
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
				return nil, 0, errAt(sj.CodeIncomplete, int64(n))
			}
			if it.byteAt(p) != ',' {
				return nil, 0, errAt(sj.CodeSyntax, int64(it.at(p)))
			}
			p++
		}
		first = false
		if p >= total {
			return nil, 0, errAt(sj.CodeIncomplete, int64(n))
		}
		if it.byteAt(p) == ']' {
			return nil, 0, errAt(sj.CodeSyntax, int64(it.at(p)))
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
		return nil, 0, errAt(sj.CodeSyntax, int64(it.at(p)))
	}
	return out, p + 1, nil
}

func decodeInt64SliceInto(v jsonValue, dst *[]int64) error {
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
	if t == jsonTypeNull {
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
		return nil, 0, sj.ErrorAt(sj.CodeIncorrectType, -1)
	}
	if pos+1 >= it.count() {
		return nil, 0, errAt(sj.CodeIncomplete, int64(it.n))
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
				return nil, 0, errAt(sj.CodeIncomplete, int64(n))
			}
			if it.byteAt(p) == ',' {
				p++
			}
		}
		first = false
		if p >= total {
			return nil, 0, errAt(sj.CodeIncomplete, int64(n))
		}
		if it.byteAt(p) == ']' {
			return nil, 0, errAt(sj.CodeSyntax, int64(it.at(p)))
		}
		start := it.at(p)
		c := b[start]
		if c == 'n' {
			out[i] = 0
			p++
			continue
		}
		if c == '-' || (c >= '0' && c <= '9') {
			if f, ok := parseFloatVal(b, start, n); ok {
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
		return nil, 0, errAt(sj.CodeSyntax, int64(it.at(p)))
	}
	return out, p + 1, nil
}

func decodeFloat64SliceInto(v jsonValue, dst *[]float64) error {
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
	if t == jsonTypeNull {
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
// structural index. The fixed index layout holds two quote offsets and one
// separator per element. It uses this layout to size the output without a
// count pass. It copies unescaped bodies into one exact-sized arena and
// checks only the backslash mask per string. Any shape mismatch returns ok
// false so the general path preserves the exact errors.
func decodeStringArrayRootFast(it *iterator, pos int) ([]string, int, bool) {
	if it.fixUTF8 {
		// Invalid UTF-8 bytes need replacement in each string. The general
		// path materializes each string through decodeStringAppendAt, which
		// sanitizes. The plain arenas below copy raw bytes verbatim.
		return nil, 0, false
	}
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
	if it.noBackslash {
		if it.n >= 17*count {
			return decodeStringArrayRootPlain(it, b, idx, idxBase, total, count)
		}
		return decodeStringArrayRootPlainBodies(it, b, idx, idxBase, total, count)
	}
	out := make([]string, count)
	arenaCap := it.n - (3*count + 1)
	arenaCap = max(arenaCap, 0)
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
			if scan.EqMaskBytes(w&lowByteMask[bodyLen], '\\') != 0 {
				var err error
				arena, err = sjstrings.UnescapeString(b, open, closing+1, arena)
				if err != nil {
					return nil, 0, false
				}
				ap = unsafe.Pointer(unsafe.SliceData(arena))
			} else {
				arena = arena[:base+8]
				binary.LittleEndian.PutUint64(arena[base:base+8], w)
				arena = arena[:base+bodyLen]
			}
		case !hasBackslashAt(b, bodyStart, bodyLen):

			arena = append(arena, b[bodyStart:closing]...)
			ap = unsafe.Pointer(unsafe.SliceData(arena))
		default:

			var err error
			arena, err = sjstrings.UnescapeString(b, open, closing+1, arena)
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

// decodeStringArrayRootPlainBodies decodes a root flat string array with no
// backslash in the document and a short average string body. It copies only
// the string bodies into one exact-sized arena. Its allocation volume then
// matches the per-string path, and it checks no per-string escapes.
func decodeStringArrayRootPlainBodies(
	it *iterator,
	b []byte,
	idx []uint32,
	idxBase uint32,
	total, count int,
) ([]string, int, bool) {
	n := it.n
	arenaCap := n - (3*count + 1)
	if arenaCap < 0 {
		return nil, 0, false
	}
	arena := make([]byte, arenaCap+8)
	ap := unsafe.Pointer(unsafe.SliceData(arena))
	out := make([]string, count)
	base := 0
	p := 1
	for i := range count {
		if p+1 >= total {
			return nil, 0, false
		}
		open := int(idx[p] - idxBase)
		closing := int(idx[p+1] - idxBase)
		if open < 0 || closing <= open || closing >= n ||
			b[open] != '"' || b[closing] != '"' {
			return nil, 0, false
		}
		bodyStart := open + 1
		bodyLen := closing - bodyStart
		if base+bodyLen > arenaCap {
			return nil, 0, false
		}
		if bodyLen == 0 {
			out[i] = ""
		} else {
			dst := unsafe.Add(ap, uintptr(base))
			switch {
			case bodyLen <= 8:
				if bodyStart+8 > len(b) {
					return nil, 0, false
				}
				w := binary.LittleEndian.Uint64(b[bodyStart : bodyStart+8])
				*(*uint64)(dst) = w
			case bodyLen <= 16:
				if bodyStart+16 > len(b) {
					return nil, 0, false
				}
				w0 := binary.LittleEndian.Uint64(b[bodyStart : bodyStart+8])
				w1 := binary.LittleEndian.Uint64(b[bodyStart+8 : bodyStart+16])
				*(*uint64)(dst) = w0
				*(*uint64)(unsafe.Add(dst, 8)) = w1
			default:
				copy(arena[base:base+bodyLen], b[bodyStart:closing])
			}
			out[i] = unsafe.String((*byte)(dst), bodyLen)
			base += bodyLen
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

// decodeStringArrayRootPlain decodes a root flat string array with no
// backslash in the document. It copies the input bytes once and points every
// result string into that copy. It then needs no per-string escape or copy
// work.
func decodeStringArrayRootPlain(
	it *iterator,
	b []byte,
	idx []uint32,
	idxBase uint32,
	total, count int,
) ([]string, int, bool) {
	n := it.n
	arena := make([]byte, n)
	copy(arena, b[:n])
	out := make([]string, count)
	ap := unsafe.Pointer(unsafe.SliceData(arena))
	p := 1
	for i := range count {
		if p+1 >= total {
			return nil, 0, false
		}
		open := int(idx[p] - idxBase)
		closing := int(idx[p+1] - idxBase)
		if open < 0 || closing <= open || closing >= n ||
			b[open] != '"' || b[closing] != '"' {
			return nil, 0, false
		}
		bodyStart := open + 1
		bodyLen := closing - bodyStart
		if bodyLen == 0 {
			out[i] = ""
		} else {
			out[i] = unsafe.String(
				(*byte)(unsafe.Add(ap, uintptr(bodyStart))), bodyLen,
			)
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
		return nil, 0, sj.ErrorAt(sj.CodeIncorrectType, -1)
	}
	if pos+1 >= it.count() {
		return nil, 0, errAt(sj.CodeIncomplete, int64(it.n))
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
				return partial(i), 0, errAt(sj.CodeIncomplete, int64(n))
			}
			if it.byteAt(p) == ',' {
				p++
			}
		}
		first = false
		if p >= total {
			return partial(i), 0, errAt(sj.CodeIncomplete, int64(n))
		}
		if it.byteAt(p) == ']' {
			return partial(i), 0, errAt(sj.CodeSyntax, int64(it.at(p)))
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
		return partial(count), 0, errAt(sj.CodeSyntax, int64(it.at(p)))
	}
	return out, p + 1, nil
}

func decodeStringSliceInto(v jsonValue, dst *[]string) error {
	if v.start == 0 {
		if out, _, ok := decodeStringArrayRootFast(v.it, v.start); ok {
			*dst = out
			return nil
		}
	}
	t, err := v.it.valueTypeAt(v.start)
	if err != nil {
		return err
	}
	if t == jsonTypeNull {
		*dst = nil
		return nil
	}
	out, _, err := decodeStringArrayAt(v.it, v.start)
	*dst = out
	return err
}

func decodeInt64MatrixArrayAt(it *iterator, pos int) ([][]int64, int, error) {
	if pos >= it.count() || it.byteAt(pos) != '[' {
		return nil, 0, sj.ErrorAt(sj.CodeIncorrectType, -1)
	}
	if pos+1 >= it.count() {
		return nil, 0, errAt(sj.CodeIncomplete, int64(it.n))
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
			return nil, 0, errAt(sj.CodeSyntax, int64(it.at(p)))
		}
		t, err := it.valueTypeAt(p)
		if err != nil {
			return nil, 0, err
		}
		if t == jsonTypeNull {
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
		return nil, 0, errAt(sj.CodeSyntax, int64(it.at(p)))
	}
	return out, p + 1, nil
}

func decodeInt64MatrixInto(v jsonValue, dst *[][]int64) error {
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
	if t == jsonTypeNull {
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

// stringByteClass classifies a byte inside a JSON string body. The classes
// are plain ASCII, quote, backslash, non-ASCII, and control. The decoder
// rejects zero separately.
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
