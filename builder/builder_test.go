package builder

import (
	"errors"
	"strings"
	"testing"
	"unsafe"

	"github.com/sleepingeight/sj"
)

func TestBuilderEmptyAndContainers(t *testing.T) {
	var empty Builder
	if bs, err := empty.Bytes(); err != nil || len(bs) != 0 {
		t.Fatalf("zero Bytes() = %q, %v; want empty, nil", bs, err)
	}
	if s, err := empty.String(); err != nil || s != "" {
		t.Fatalf("zero String() = %q, %v; want empty, nil", s, err)
	}

	cases := []struct {
		name string
		run  func(*Builder)
		want string
	}{
		{"object", func(b *Builder) { b.StartObject().EndObject() }, `{}`},
		{"array", func(b *Builder) { b.StartArray().EndArray() }, `[]`},
		{
			"array children",
			func(b *Builder) {
				b.StartArray()
				b.StartObject().EndObject()
				b.StartArray().EndArray()
				b.EndArray()
			},
			`[{},[]]`,
		},
		{
			"nested arrays",
			func(b *Builder) {
				b.StartArray().StartArray().StartArray().EndArray().EndArray().EndArray()
			},
			`[[[]]]`,
		},
		{
			"context restore",
			func(b *Builder) {
				b.StartArray()
				b.StartObject().EndObject()
				b.StartArray().StartArray().EndArray().EndArray()
				b.StartObject().EndObject()
				b.EndArray()
			},
			`[{},[[]],{}]`,
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			var b Builder
			tc.run(&b)
			got, err := b.String()
			if err != nil {
				t.Fatalf("String(): %v", err)
			}
			if got != tc.want {
				t.Fatalf("String() = %q, want %q", got, tc.want)
			}
			bs, err := b.Bytes()
			if err != nil {
				t.Fatalf("Bytes(): %v", err)
			}
			if string(bs) != tc.want {
				t.Fatalf("Bytes() = %q, want %q", bs, tc.want)
			}
		})
	}

	const depth = 128
	var b Builder
	for range depth {
		b.StartArray()
	}
	for range depth {
		b.EndArray()
	}
	want := strings.Repeat("[", depth) + strings.Repeat("]", depth)
	if got, err := b.String(); err != nil || got != want {
		t.Fatalf("deep nesting err=%v len=%d want len=%d", err, len(got), len(want))
	}
}

func requireBuilderError(t *testing.T, name string, err error) {
	t.Helper()
	if err == nil {
		t.Fatalf("%s: want error, got nil", name)
	}
	if sj.CodeOf(err) != sj.CodeTape {
		t.Fatalf("%s: code=%v, want TAPE_ERROR (%v)", name, sj.CodeOf(err), err)
	}
	if !errors.Is(err, sj.ErrInvalidJSON) {
		t.Fatalf("%s: error %v does not match ErrInvalidJSON", name, err)
	}
	if e, ok := errors.AsType[*sj.Error](err); !ok || e.Code != sj.CodeTape {
		t.Fatalf("%s: error %v is not public *sj.Error", name, err)
	}
}

func TestBuilderContainerStateErrors(t *testing.T) {
	cases := []struct {
		name string
		run  func(*Builder)
	}{
		{"end object at root", func(b *Builder) { b.EndObject() }},
		{"end array at root", func(b *Builder) { b.EndArray() }},
		{"unclosed object", func(b *Builder) { b.StartObject() }},
		{"unclosed array", func(b *Builder) { b.StartArray() }},
		{"object closed by array", func(b *Builder) { b.StartObject().EndArray() }},
		{"array closed by object", func(b *Builder) { b.StartArray().EndObject() }},
		{"array value without object key", func(b *Builder) { b.StartObject().StartArray() }},
		{"object value without object key", func(b *Builder) { b.StartObject().StartObject() }},
		{
			"unclosed nested",
			func(b *Builder) { b.StartArray().StartObject().EndObject().StartArray() },
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			var b Builder
			tc.run(&b)
			bs, err := b.Bytes()
			if err == nil || bs != nil {
				t.Fatalf("Bytes() = %q, %v; want nil error result", bs, err)
			}
			requireBuilderError(t, "Bytes", err)
			s, err := b.String()
			if err == nil || s != "" {
				t.Fatalf("String() = %q, %v; want empty error result", s, err)
			}
			requireBuilderError(t, "String", err)

			// The error state persists until Reset clears it.
			b.Reset()
			b.StartArray().EndArray()
			got, err := b.String()
			if err != nil || got != "[]" {
				t.Fatalf("after Reset String() = %q, %v; want []", got, err)
			}
		})
	}
}

func TestBuilderResetAndReuse(t *testing.T) {
	var b Builder
	const depth = 256
	for range depth {
		b.StartArray()
	}
	for range depth {
		b.EndArray()
	}
	first, err := b.Bytes()
	if err != nil {
		t.Fatal(err)
	}
	capBefore := cap(b.buf)
	if capBefore == 0 {
		t.Fatal("builder buffer was not allocated")
	}
	ptrBefore := unsafe.Pointer(&first[0])

	b.Reset()
	if len(b.buf) != 0 || len(b.stack) != 0 || b.depth != 0 || b.err != nil {
		t.Fatalf("Reset left state: len=%d stack=%d depth=%d err=%v",
			len(b.buf), len(b.stack), b.depth, b.err)
	}
	if bs, err := b.Bytes(); err != nil || len(bs) != 0 {
		t.Fatalf("Bytes() after Reset = %q, %v", bs, err)
	}
	if cap(b.buf) != capBefore {
		t.Fatalf("Reset changed capacity %d -> %d", capBefore, cap(b.buf))
	}
	b.StartArray().EndArray()
	second, err := b.Bytes()
	if err != nil || string(second) != "[]" {
		t.Fatalf("after Reset Bytes() = %q, %v", second, err)
	}
	if cap(b.buf) > capBefore {
		t.Fatalf("reuse grew capacity from %d to %d", capBefore, cap(b.buf))
	}
	if unsafe.Pointer(&second[0]) != ptrBefore {
		t.Fatal("Reset did not reuse the existing buffer")
	}

	// Reset also clears a partially open container and an error state.
	b.StartArray().StartObject()
	b.Reset()
	b.StartObject().EndObject()
	if got, err := b.String(); err != nil || got != "{}" {
		t.Fatalf("String() after resetting open state = %q, %v", got, err)
	}
}

func TestBuilderBytesBorrowStringCopies(t *testing.T) {
	var b Builder
	b.StartArray().EndArray()
	bs, err := b.Bytes()
	if err != nil {
		t.Fatal(err)
	}
	s, err := b.String()
	if err != nil {
		t.Fatal(err)
	}
	b.Reset()
	b.StartObject().EndObject()
	if s != "[]" {
		t.Fatalf("String result changed after builder reuse: %q", s)
	}
	if string(bs) != "{}" {
		t.Fatalf("Bytes result did not borrow buffer: %q", bs)
	}
}
