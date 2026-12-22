package builder

import (
	"unsafe"

	"github.com/sleepingeight/sj/internal/number"
	"github.com/sleepingeight/sj/internal/stage1"
)

// Key writes an object key. It must be called inside an object,
// before the member value.
func (b *Builder) Key(k string) *Builder {
	if b.depth == 0 || !b.top.isObject {
		b.fail()
		return b
	}
	if b.top.pendingKey {
		b.fail()
		return b
	}
	l := len(k)
	need := l + 4
	if cap(b.buf)-len(b.buf) < need {
		b.growBuf(need)
	}
	base := unsafe.Pointer(unsafe.SliceData(b.buf))
	p := len(b.buf)
	if b.top.count > 0 {
		*(*byte)(unsafe.Add(base, p)) = ','
		p++
	}
	b.top.count++
	if l <= 16 {
		plain := true
		q := unsafe.Add(base, p)
		*(*byte)(q) = '"'
		q = unsafe.Add(q, 1)
		switch {
		case l == 0:
		case l >= 8:
			src := unsafe.Pointer(unsafe.StringData(k))
			w0 := number.LoadLittle64(src)
			w1 := number.LoadLittle64(unsafe.Add(src, l-8))
			if stage1.HasEscapeWord(w0)|stage1.HasEscapeWord(w1) == 0 {
				number.PutLittle64(q, w0)
				number.PutLittle64(unsafe.Add(q, l-8), w1)
			} else {
				plain = false
			}
		case l >= 4:
			src := unsafe.Pointer(unsafe.StringData(k))
			l0 := number.LoadLittle32(src)
			l1 := number.LoadLittle32(unsafe.Add(src, l-4))
			if stage1.HasEscapeWord(uint64(l0)|uint64(l1)<<32) == 0 {
				number.PutLittle32(q, l0)
				number.PutLittle32(unsafe.Add(q, l-4), l1)
			} else {
				plain = false
			}
		default:
			src := unsafe.Pointer(unsafe.StringData(k))
			for i := range l {
				c := *(*byte)(unsafe.Add(src, i))
				if c == '"' || c == '\\' || c < 0x20 {
					plain = false
					break
				}
				*(*byte)(unsafe.Add(q, i)) = c
			}
		}
		if plain {
			*(*byte)(unsafe.Add(q, l)) = '"'
			*(*byte)(unsafe.Add(base, p+l+2)) = ':'
			b.buf = b.buf[:p+l+3]
			b.top.pendingKey = true
			return b
		}
	}
	b.buf = b.buf[:p]
	b.buf = appendJSONStringString(b.buf, k)
	b.buf = append(b.buf, ':')
	b.top.pendingKey = true
	return b
}

// AppendComma appends a raw comma, like C++ string_builder::append_comma.
// It does not change container state.
func (b *Builder) AppendComma() *Builder {
	b.buf = append(b.buf, ',')
	return b
}

// AppendByte writes one raw byte as a value, like C++ append(char).
func (b *Builder) AppendByte(v byte) *Builder {
	b.beforeValue()
	b.buf = append(b.buf, v)
	return b
}

// AppendBool writes a bool value.
func (b *Builder) AppendBool(v bool) *Builder {
	b.beforeValue()
	if v {
		b.buf = append(b.buf, "true"...)
	} else {
		b.buf = append(b.buf, "false"...)
	}
	return b
}

// AppendString writes an escaped string value.
func (b *Builder) AppendString(v string) *Builder {
	b.beforeValue()
	l := len(v)
	if cap(b.buf)-len(b.buf) < l+2 {
		b.growBuf(l + 2)
	}
	p := len(b.buf)
	base := unsafe.Pointer(unsafe.SliceData(b.buf))
	if l <= 16 {
		q := unsafe.Add(base, p)
		*(*byte)(q) = '"'
		q = unsafe.Add(q, 1)
		plain := true
		switch {
		case l == 0:
		case l >= 8:
			src := unsafe.Pointer(unsafe.StringData(v))
			w0 := number.LoadLittle64(src)
			w1 := number.LoadLittle64(unsafe.Add(src, l-8))
			if stage1.HasEscapeWord(w0)|stage1.HasEscapeWord(w1) == 0 {
				number.PutLittle64(q, w0)
				number.PutLittle64(unsafe.Add(q, l-8), w1)
			} else {
				plain = false
			}
		case l >= 4:
			src := unsafe.Pointer(unsafe.StringData(v))
			l0 := number.LoadLittle32(src)
			l1 := number.LoadLittle32(unsafe.Add(src, l-4))
			if stage1.HasEscapeWord(uint64(l0)|uint64(l1)<<32) == 0 {
				number.PutLittle32(q, l0)
				number.PutLittle32(unsafe.Add(q, l-4), l1)
			} else {
				plain = false
			}
		default:
			src := unsafe.Pointer(unsafe.StringData(v))
			for i := range l {
				c := *(*byte)(unsafe.Add(src, i))
				if c == '"' || c == '\\' || c < 0x20 {
					plain = false
					break
				}
				*(*byte)(unsafe.Add(q, i)) = c
			}
		}
		if plain {
			*(*byte)(unsafe.Add(q, l)) = '"'
			b.buf = b.buf[:p+l+2]
			return b
		}
	}
	b.buf = b.buf[:p]
	b.buf = appendJSONStringString(b.buf, v)
	return b
}

// AppendRaw writes raw JSON bytes as a value.
func (b *Builder) AppendRaw(v []byte) *Builder {
	b.beforeValue()
	b.buf = append(b.buf, v...)
	return b
}

// AppendKeyValue writes a key-value pair, like C++
// append_key_value: the key is escaped and quoted, then the value
// (nil, bool, string, integer, uint, float32/64, or raw []byte) is
// appended. Unsupported value types put the builder in its error
// state, reported by String and Bytes.
func (b *Builder) AppendKeyValue(key string, value any) *Builder {
	b.Key(key)
	switch v := value.(type) {
	case nil:
		return b.AppendNull()
	case bool:
		return b.AppendBool(v)
	case string:
		return b.AppendString(v)
	case int64:
		return b.AppendInt64(v)
	case int:
		return b.AppendInt(v)
	case uint64:
		return b.AppendUint64(v)
	case uint:
		return b.AppendUint(v)
	case float64:
		return b.AppendFloat64(v)
	case float32:
		return b.AppendFloat32(v)
	case []byte:
		return b.AppendRaw(v)
	default:
		b.fail()
		return b
	}
}

// AppendNull writes a null value.
func (b *Builder) AppendNull() *Builder {
	b.beforeValue()
	b.buf = append(b.buf, "null"...)
	return b
}
