package minify

import (
	"bytes"
	"math/rand"
	"testing"
)

func TestMinifyCompress64Masks(t *testing.T) {
	block := make([]byte, 64)
	for i := range block {
		block[i] = byte(i*37 + 11)
	}
	check := func(drop uint64) {
		t.Helper()
		var want []byte
		for i := range 64 {
			if drop&(uint64(1)<<uint(i)) == 0 {
				want = append(want, block[i])
			}
		}
		buf := bytes.Repeat([]byte{0xa5}, 72)
		n := minifyCompress64(buf[:64], block, drop)
		if int(n) != len(want) {
			t.Fatalf("drop %#016x: count = %d, want %d", drop, n, len(want))
		}
		if !bytes.Equal(buf[:n], want) {
			t.Fatalf("drop %#016x: got % x, want % x", drop, buf[:n], want)
		}
		if !bytes.Equal(buf[64:], bytes.Repeat([]byte{0xa5}, 8)) {
			t.Fatalf("drop %#016x: wrote past 64 bytes", drop)
		}
	}
	check(0)
	check(^uint64(0))
	check(1)
	check(uint64(1) << 63)
	for b := range 64 {
		check(uint64(1) << uint(b))
		check(^(uint64(1) << uint(b)))
	}
	rng := rand.New(rand.NewSource(1))
	for range 1000 {
		check(rng.Uint64())
	}
}
