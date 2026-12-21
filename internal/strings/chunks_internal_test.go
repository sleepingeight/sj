package strings

import (
	"math/rand"
	"testing"
)

func expectedChunkMasks(src []byte) stringChunkMasks {
	var want stringChunkMasks
	for i, c := range src {
		bit := uint64(1) << uint(i)
		if c == '\\' {
			want.backslashes |= bit
		}
		if c < 0x20 {
			want.controls |= bit
		}
	}
	return want
}

func TestCopyAndFind32MasksAndBounds(t *testing.T) {
	check := func(src []byte, label string) {
		t.Helper()

		srcGuard := make([]byte, 34)
		srcGuard[0], srcGuard[33] = 0xa5, 0x5a
		copy(srcGuard[1:33], src)
		dst := make([]byte, 34)
		for i := range dst {
			dst[i] = 0xcc
		}

		got := copyAndFind32(srcGuard[1:33], dst[1:33])
		want := expectedChunkMasks(src)
		if got != want {
			t.Fatalf("%s: masks = %#v, want %#v", label, got, want)
		}
		if string(dst[1:33]) != string(src) {
			t.Fatalf("%s: copied % x, want % x", label, dst[1:33], src)
		}
		if dst[0] != 0xcc || dst[33] != 0xcc {
			t.Fatalf("%s: wrote outside destination: %#x %#x", label, dst[0], dst[33])
		}
		if srcGuard[0] != 0xa5 || srcGuard[33] != 0x5a {
			t.Fatalf("%s: changed source guards", label)
		}
	}

	for value := range 256 {
		for pos := range 32 {
			src := make([]byte, 32)
			for i := range src {
				src[i] = 'a'
			}
			src[pos] = byte(value)
			check(src, "one-hot byte")
		}
	}

	rng := rand.New(rand.NewSource(0x32c0ffee))
	for range 1000 {
		src := make([]byte, 32)
		for i := range src {
			src[i] = byte(rng.Intn(256))
		}
		check(src, "random")
	}
}

func TestCopyAndFind64MasksAndBounds(t *testing.T) {
	check := func(src []byte, label string) {
		t.Helper()

		srcGuard := make([]byte, 66)
		srcGuard[0], srcGuard[65] = 0xa5, 0x5a
		copy(srcGuard[1:65], src)
		dst := make([]byte, 66)
		for i := range dst {
			dst[i] = 0xcc
		}

		got, scanned := copyAndFind64(srcGuard[1:65], dst[1:65])
		want := expectedChunkMasks(src)
		wantScanned := 64
		if (want.backslashes|want.controls)&0xffffffff != 0 {
			wantScanned = 32
		}
		if scanned != wantScanned {
			t.Fatalf("%s: scanned %d bytes, want %d", label, scanned, wantScanned)
		}
		if scanned < 64 {
			want.backslashes &= 0xffffffff
			want.controls &= 0xffffffff
		}
		if got != want {
			t.Fatalf("%s: masks = %#v, want %#v", label, got, want)
		}
		if string(dst[1:1+scanned]) != string(src[:scanned]) {
			t.Fatalf("%s: copied % x, want % x", label, dst[1:1+scanned], src[:scanned])
		}
		if dst[0] != 0xcc || dst[1+scanned] != 0xcc {
			t.Fatalf("%s: wrote outside scanned destination: %#x %#x",
				label, dst[0], dst[1+scanned])
		}
		if srcGuard[0] != 0xa5 || srcGuard[65] != 0x5a {
			t.Fatalf("%s: changed source guards", label)
		}
	}

	for value := range 256 {
		for pos := range 64 {
			src := make([]byte, 64)
			for i := range src {
				src[i] = 'a'
			}
			src[pos] = byte(value)
			check(src, "one-hot byte")
		}
	}

	rng := rand.New(rand.NewSource(0x64c0ffee))
	for range 1000 {
		src := make([]byte, 64)
		for i := range src {
			src[i] = byte(rng.Intn(256))
		}
		check(src, "random")
	}
}
