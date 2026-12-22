//go:build arm64

package strings

import (
	"bytes"
	"encoding/json"
	"math/rand"
	"slices"
	"strings"
	"testing"
)

func TestARMEscapePlainRunDifferential(t *testing.T) {
	rng := rand.New(rand.NewSource(0x45ca9e))
	for trial := range 2000 {
		n := rng.Intn(300)
		src := make([]byte, n)
		for i := range src {
			switch rng.Intn(4) {
			case 0:
				src[i] = byte(rng.Intn(256))
			case 1:
				special := []byte{'"', '\\', 'a', 0x00, 0x1f}
				src[i] = special[rng.Intn(len(special))]
			default:
				src[i] = byte('a' + rng.Intn(26))
			}
		}
		dst := bytes.Repeat([]byte{0xcc}, n+32)
		wantDst := bytes.Repeat([]byte{0xcc}, n+32)
		got := escapePlainRun(src, dst)
		want := escapePlainRunPortable(src, wantDst)
		if got != want {
			t.Fatalf("trial %d len %d: copied %d, want %d", trial, n, got, want)
		}
		if !bytes.Equal(dst[:n+16], wantDst[:n+16]) {
			t.Fatalf("trial %d len %d: destination differs", trial, n)
		}
	}
}

func TestARMStringChunkKernelsDifferential(t *testing.T) {
	rng := rand.New(rand.NewSource(0x51a9))
	for trial := range 1000 {
		src := make([]byte, 64)
		for i := range src {
			src[i] = byte(rng.Intn(256))
		}
		if trial%2 == 1 {
			// Also exercise dense plain/control patterns.
			for i := range src {
				if rng.Intn(3) == 0 {
					src[i] = byte('a' + rng.Intn(26))
				}
			}
		}
		dst := bytes.Repeat([]byte{0xcc}, 64)
		refDst := bytes.Repeat([]byte{0xcc}, 64)
		got32 := copyAndFind32(src[:32], dst[:32])
		want32 := copyAndFind32Portable(src[:32], refDst[:32])
		if got32 != want32 || !bytes.Equal(dst[:32], refDst[:32]) {
			t.Fatalf("trial %d: copyAndFind32 mismatch got=%+v want=%+v", trial, got32, want32)
		}
		for i := range 64 {
			dst[i] = 0xcc
			refDst[i] = 0xcc
		}
		got64, scanned := copyAndFind64(src, dst)
		want64, wantScanned := copyAndFind64Portable(src, refDst)
		if got64 != want64 || scanned != wantScanned {
			t.Fatalf("trial %d: copyAndFind64 mismatch got=(%+v,%d) want=(%+v,%d)",
				trial, got64, scanned, want64, wantScanned)
		}
		if !bytes.Equal(dst, refDst) {
			t.Fatalf("trial %d: copyAndFind64 destination mismatch", trial)
		}
	}
}

func TestARMPlainLongArray(t *testing.T) {
	cases := [][]string{
		{""},
		{"a", "bc", "def"},
		{strings.Repeat("x", 16), strings.Repeat("y", 31), strings.Repeat("z", 32)},
		{strings.Repeat("plain-", 20), "short", strings.Repeat("q", 100)},
	}
	for _, values := range cases {
		want, err := json.Marshal(values)
		if err != nil {
			t.Fatal(err)
		}
		prefix := []byte("prefix")
		buf := bytes.Repeat([]byte{0xcc}, len(prefix)+len(want)+64)
		copy(buf, prefix)
		dst := buf[:len(prefix)]
		got, ok := TryPlainLongArray(dst, values, len(dst))
		if !ok {
			t.Fatalf("TryPlainLongArray(%q) failed", values)
		}
		wantAll := append(append([]byte(nil), prefix...), want...)
		if !bytes.Equal(got, wantAll) {
			t.Fatalf("TryPlainLongArray(%q) = %q, want %q", values, got, wantAll)
		}
		if !slices.Equal(buf[len(got):], bytes.Repeat([]byte{0xcc}, 64)) {
			t.Fatalf("TryPlainLongArray(%q) wrote past output", values)
		}
	}
	if _, ok := TryPlainLongArray(make([]byte, 16), nil, 0); ok {
		t.Fatal("empty values unexpectedly succeeded")
	}
	for _, values := range [][]string{{`a"b`}, {`a\b`}, {"a\nb"}} {
		dst := make([]byte, 64)
		if _, ok := TryPlainLongArray(dst, values, 0); ok {
			t.Fatalf("escaped values %q unexpectedly succeeded", values)
		}
	}
}
