// Package builder provides incremental JSON construction and typed
// marshalling.
package builder

import (
	"slices"

	"github.com/sleepingeight/sj"
)

var errBuilderState = sj.ErrorAt(sj.CodeTape, -1)

// Builder incrementally writes JSON. The zero value is ready to use. State
// errors, such as unbalanced containers, are reported by Bytes and String.
//
// Typical use:
//
//	var b builder.Builder
//	b.StartObject()
//	// write members with the append methods
//	b.EndObject()
//	out, err := b.String()
type Builder struct {
	buf   []byte
	stack []builderCtx
	top   builderCtx
	depth int
	err   error
}

type builderCtx struct {
	isObject   bool
	count      int
	pendingKey bool
}

// Reset clears the builder for reuse while keeping its buffer capacity. The
// current context is only read while depth is nonzero and is initialized when
// a container starts.
func (b *Builder) Reset() {
	b.buf = b.buf[:0]
	b.stack = b.stack[:0]
	b.depth = 0
	b.err = nil
}

// growBuf reserves n more bytes in b.buf. It is kept out of line so the
// hot append paths do not inline slice growth. A fresh builder reserves 1024
// bytes and later growth doubles capacity, following C++ string_builder.
//
//go:noinline
func (b *Builder) growBuf(n int) {
	need := len(b.buf) + n
	target := max(cap(b.buf)*2, 1024, need)
	b.buf = slices.Grow(b.buf, target-len(b.buf))
}

func (b *Builder) fail() {
	if b.err == nil {
		b.err = errBuilderState
	}
}

// failRange reports an impossible range overflow without inlining the
// allocation path into the range writers.
//
//go:noinline
func (b *Builder) failRange() {
	b.fail()
}

// beforeValue handles commas and key state before a value token.
func (b *Builder) beforeValue() {
	if b.depth == 0 {
		return
	}
	if b.top.isObject {
		if !b.top.pendingKey {
			b.fail()
			return
		}
		b.top.pendingKey = false
		return
	}
	if b.top.count > 0 {
		b.buf = append(b.buf, ',')
	}
	b.top.count++
}

// pushCtx starts a new container, saving the current one when nested.
func (b *Builder) pushCtx(top builderCtx) {
	if b.depth > 0 {
		b.stack = append(b.stack, b.top)
	}
	b.depth++
	b.top = top
}

// popCtx closes the current container and restores its parent.
func (b *Builder) popCtx() {
	b.depth--
	if b.depth > 0 {
		n := len(b.stack) - 1
		b.top = b.stack[n]
		b.stack = b.stack[:n]
	} else {
		b.top = builderCtx{}
	}
}

// StartObject opens an object value.
func (b *Builder) StartObject() *Builder {
	b.beforeValue()
	b.buf = append(b.buf, '{')
	b.pushCtx(builderCtx{isObject: true})
	return b
}

// StartArray opens an array value.
func (b *Builder) StartArray() *Builder {
	b.beforeValue()
	b.buf = append(b.buf, '[')
	b.pushCtx(builderCtx{})
	return b
}

// EndObject closes the current object.
func (b *Builder) EndObject() *Builder {
	if b.depth == 0 || !b.top.isObject {
		b.fail()
		return b
	}
	if b.top.pendingKey {
		b.fail()
		return b
	}
	b.popCtx()
	b.buf = append(b.buf, '}')
	return b
}

// EndArray closes the current array.
func (b *Builder) EndArray() *Builder {
	if b.depth == 0 || b.top.isObject {
		b.fail()
		return b
	}
	b.popCtx()
	b.buf = append(b.buf, ']')
	return b
}

// Bytes returns the written JSON. The result borrows the builder buffer and
// stays valid only until the next write or Reset; copy it to keep it longer.
// An unbalanced or invalid builder state returns a TAPE_ERROR.
func (b *Builder) Bytes() ([]byte, error) {
	if b.err != nil {
		return nil, b.err
	}
	if b.depth != 0 {
		return nil, errBuilderState
	}
	return b.buf, nil
}

// String returns a copy of the written JSON as a string. It returns the same
// errors as Bytes.
func (b *Builder) String() (string, error) {
	bs, err := b.Bytes()
	if err != nil {
		return "", err
	}
	return string(bs), nil
}
