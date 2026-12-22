//go:build amd64

package strings

import (
	"bytes"
	"math/rand"
	"testing"

	"github.com/sleepingeight/sj/internal/simd"
)

func x86TestTiers(t *testing.T) []simd.X86Tier {
	t.Helper()
	return []simd.X86Tier{
		simd.X86TierFallback,
		simd.X86TierWestmere,
		simd.X86TierHaswell,
		simd.X86TierIcelake,
	}
}

func requireX86Tier(t *testing.T, tier simd.X86Tier) {
	t.Helper()
	if !simd.X86Supports(tier) {
		t.Skipf("CPU does not support x86 tier %d", tier)
	}
}

func TestX86TierCopyAndFind32(t *testing.T) {
	check := func(t *testing.T, tier simd.X86Tier, src []byte) {
		want := expectedChunkMasks(src[:32])
		srcGuard := append([]byte{0xa5}, src[:32]...)
		srcGuard = append(srcGuard, 0x5a)
		dst := make([]byte, 34)
		for i := range dst {
			dst[i] = 0xcc
		}
		got := copyAndFind32AtTier(srcGuard[1:33], dst[1:33], tier)
		if got != want {
			t.Fatalf("tier %d masks for % x: got %#v, want %#v", tier, src[:32], got, want)
		}
		if string(dst[1:33]) != string(src[:32]) {
			t.Fatalf("tier %d copied % x, want % x", tier, dst[1:33], src[:32])
		}
		if dst[0] != 0xcc || dst[33] != 0xcc {
			t.Fatalf(
				"tier %d wrote outside exact 32-byte destination: guards %#x %#x",
				tier,
				dst[0],
				dst[33],
			)
		}
		if srcGuard[0] != 0xa5 || srcGuard[33] != 0x5a {
			t.Fatalf("tier %d changed source guards", tier)
		}
	}
	for _, tier := range x86TestTiers(t) {
		t.Run(tierName(tier), func(t *testing.T) {
			requireX86Tier(t, tier)
			for value := range 256 {
				for pos := range 32 {
					src := bytes.Repeat([]byte{'a'}, 32)
					src[pos] = byte(value)
					check(t, tier, src)
				}
			}
			rng := rand.New(rand.NewSource(0x32c0ffee))
			for range 4000 {
				src := make([]byte, 32)
				rng.Read(src)
				check(t, tier, src)
			}
		})
	}
}

func TestX86TierCopyAndFind64(t *testing.T) {
	check := func(t *testing.T, tier simd.X86Tier, src []byte) {
		want := expectedChunkMasks(src[:64])
		srcGuard := append([]byte{0xa5}, src[:64]...)
		srcGuard = append(srcGuard, 0x5a)
		dst := make([]byte, 66)
		for i := range dst {
			dst[i] = 0xcc
		}
		got, scanned := copyAndFind64AtTier(srcGuard[1:65], dst[1:65], tier)
		wantScanned := 64
		if (want.backslashes|want.controls)&0xffffffff != 0 {
			wantScanned = 32
		}
		if scanned != wantScanned {
			t.Fatalf("tier %d scanned %d bytes, want %d", tier, scanned, wantScanned)
		}
		if scanned < 64 {
			want.backslashes &= 0xffffffff
			want.controls &= 0xffffffff
		}
		if got != want {
			t.Fatalf("tier %d masks for % x: got %#v, want %#v", tier, src[:64], got, want)
		}
		if string(dst[1:1+scanned]) != string(src[:scanned]) {
			t.Fatalf("tier %d copied % x, want % x", tier, dst[1:1+scanned], src[:scanned])
		}
		if dst[0] != 0xcc || dst[1+scanned] != 0xcc {
			t.Fatalf(
				"tier %d wrote outside scanned destination: guards %#x %#x",
				tier,
				dst[0],
				dst[1+scanned],
			)
		}
		if srcGuard[0] != 0xa5 || srcGuard[65] != 0x5a {
			t.Fatalf("tier %d changed source guards", tier)
		}
	}
	for _, tier := range x86TestTiers(t) {
		t.Run(tierName(tier), func(t *testing.T) {
			requireX86Tier(t, tier)
			for value := range 256 {
				for pos := range 64 {
					src := bytes.Repeat([]byte{'a'}, 64)
					src[pos] = byte(value)
					check(t, tier, src)
				}
			}
			rng := rand.New(rand.NewSource(0x64c0ffee))
			for range 4000 {
				src := make([]byte, 64)
				rng.Read(src)
				check(t, tier, src)
			}
		})
	}
}

func tierName(tier simd.X86Tier) string {
	switch tier {
	case simd.X86TierFallback:
		return "fallback"
	case simd.X86TierWestmere:
		return "westmere"
	case simd.X86TierHaswell:
		return "haswell"
	case simd.X86TierIcelake:
		return "icelake"
	default:
		return "unknown"
	}
}

func TestX86TierEscapePlainRun(t *testing.T) {
	check := func(t *testing.T, tier simd.X86Tier, src []byte) {
		dst := make([]byte, len(src)+16)
		for i := range dst {
			dst[i] = 0xcc
		}
		got := escapePlainRunAtTier(src, dst, tier)
		want := escapePlainRunPortable(src, make([]byte, len(src)+16))
		if got != want {
			t.Fatalf("tier %d escapePlainRun(%q) = %d, want %d", tier, src, got, want)
		}
		if got > 0 && !bytes.Equal(dst[:got], src[:got]) {
			t.Fatalf("tier %d escapePlainRun copied %q, want %q", tier, dst[:got], src[:got])
		}
		// Bytes after the returned count are never part of the result.
		for i := got; i < len(dst); i++ {
			if dst[i] != 0xcc {
				// A speculative vector store may touch bytes within src.
				if i >= len(src) {
					t.Fatalf("tier %d wrote past plain source length at %d", tier, i)
				}
			}
		}
	}
	rng := rand.New(rand.NewSource(0xec5a9e))
	for _, tier := range x86TestTiers(t) {
		t.Run(tierName(tier), func(t *testing.T) {
			requireX86Tier(t, tier)
			for n := 0; n <= 200; n++ {
				check(t, tier, bytes.Repeat([]byte{'a'}, n))
				for _, pos := range []int{0, n / 2, n - 1} {
					if pos < 0 || pos >= n {
						continue
					}
					for _, sp := range []byte{'"', '\\', 0, 1, 0x1f, 0x20, 0x7f, 0xff} {
						src := bytes.Repeat([]byte{'a'}, n)
						src[pos] = sp
						check(t, tier, src)
					}
				}
			}
			for range 3000 {
				n := rng.Intn(256)
				src := make([]byte, n)
				for i := range src {
					if rng.Intn(8) == 0 {
						src[i] = byte(rng.Intn(256))
					} else {
						src[i] = byte('a' + rng.Intn(26))
					}
				}
				check(t, tier, src)
			}
		})
	}
}

func refDecodeUnicodeRun(b []byte, i, last int, dst []byte, n, cap int) (int, int, int) {
	for {
		if i+1 >= last || b[i] != '\\' || b[i+1] != 'u' {
			return n, i, 0
		}
		if i+6 > last || n+4 > cap {
			if i+6 > last {
				return n, i, 1
			}
			return n, i, 2
		}
		cp := hexDecode32[0][b[i+2]] | hexDecode32[1][b[i+3]] |
			hexDecode32[2][b[i+4]] | hexDecode32[3][b[i+5]]
		if cp > 0xFFFF || cp < 0x800 {
			return n, i, 1
		}
		if cp >= 0xD800 && cp <= 0xDFFF {
			if cp > 0xDBFF || i+12 > last {
				return n, i, 1
			}
			if b[i+6] != '\\' || b[i+7] != 'u' {
				return n, i, 1
			}
			lo := hexDecode32[0][b[i+8]] | hexDecode32[1][b[i+9]] |
				hexDecode32[2][b[i+10]] | hexDecode32[3][b[i+11]]
			if lo > 0xFFFF || lo < 0xDC00 || lo > 0xDFFF {
				return n, i, 1
			}
			cp = 0x10000 + ((cp - 0xD800) << 10) + (lo - 0xDC00)
			dst[n] = 0xF0 | byte(cp>>18)
			dst[n+1] = 0x80 | byte((cp>>12)&0x3F)
			dst[n+2] = 0x80 | byte((cp>>6)&0x3F)
			dst[n+3] = 0x80 | byte(cp&0x3F)
			n += 4
			i += 12
			continue
		}
		dst[n] = 0xE0 | byte(cp>>12)
		dst[n+1] = 0x80 | byte((cp>>6)&0x3F)
		dst[n+2] = 0x80 | byte(cp&0x3F)
		n += 3
		i += 6
	}
}

func TestX86TierDecodeUnicodeRun(t *testing.T) {
	check := func(t *testing.T, tier simd.X86Tier, src []byte, i, last, n, cap int) {
		if len(src) == 0 {
			src = []byte{0}
		}
		if i > len(src) {
			i = len(src)
		}
		if last > len(src) {
			last = len(src)
		}
		if last > len(src) {
			last = len(src)
		}
		backingLen := cap
		if backingLen == 0 {
			backingLen = 1
		}
		gotBuf := bytes.Repeat([]byte{0xcc}, backingLen)
		gotN, gotI, gotSt := decodeUnicodeRunAtTier(
			&src[0],
			i,
			last,
			&gotBuf[0],
			n,
			cap,
			&hexDecode32[0][0],
			tier,
		)
		if tier == simd.X86TierFallback {
			if gotN != n || gotI != i || gotSt != 1 {
				t.Fatalf(
					"fallback decodeUnicodeRun i=%d last=%d n=%d cap=%d: "+
						"got (%d,%d,%d), want (%d,%d,1)",
					i,
					last,
					n,
					cap,
					gotN,
					gotI,
					gotSt,
					n,
					i,
				)
			}
			return
		}
		wantBuf := bytes.Repeat([]byte{0xcc}, backingLen)
		wantN, wantI, wantSt := refDecodeUnicodeRun(src, i, last, wantBuf, n, cap)
		if gotSt != wantSt || gotN != wantN || gotI != wantI {
			t.Fatalf("tier %d i=%d last=%d n=%d cap=%d src=%q: got (%d,%d,%d), want (%d,%d,%d)",
				tier, i, last, n, cap, src, gotN, gotI, gotSt, wantN, wantI, wantSt)
		}
		if !bytes.Equal(gotBuf, wantBuf) {
			t.Fatalf("tier %d i=%d last=%d n=%d cap=%d src=%q: dst % x, want % x",
				tier, i, last, n, cap, src, gotBuf, wantBuf)
		}
	}
	rng := rand.New(rand.NewSource(0x0d0e0f))
	hex := []byte("0123456789abcdefABCDEFgG")
	genEscape := func() []byte {
		out := []byte(`\u`)
		for range 4 {
			out = append(out, hex[rng.Intn(len(hex))])
		}
		return out
	}
	for _, tier := range x86TestTiers(t) {
		t.Run(tierName(tier), func(t *testing.T) {
			requireX86Tier(t, tier)
			base := []byte(`\u0800\u20ac\ud83d\ude00\u0041\u0000\uD800\uDC00`)
			for i := 0; i <= len(base); i++ {
				for _, last := range []int{len(base), i, i + 1, i + 5, i + 6, i + 11, i + 12} {
					last = min(max(last, 0), len(base))
					for _, cap := range []int{0, 1, 2, 3, 4, 7, 12, 32} {
						for _, n := range []int{0, 0, min(max(cap-3, 0), cap)} {
							check(t, tier, base, i, last, n, cap)
						}
					}
				}
			}
			for range 4000 {
				var body []byte
				if rng.Intn(3) == 0 {
					body = append(body, byte(rng.Intn(256)))
				}
				for k := 0; k < rng.Intn(6); k++ {
					switch rng.Intn(5) {
					case 0:
						body = append(body, genEscape()...)
					case 1:
						body = append(body, []byte(`\ud83d\ude00`)...)
					case 2:
						body = append(body, []byte(`\ud800`)...)
					case 3:
						body = append(body, []byte(`\n`)...)
					default:
						cp := 0x800 + rng.Intn(0xF800)
						body = append(body, '\\', 'u',
							"0123456789abcdef"[byte(cp>>12)&15],
							"0123456789abcdef"[byte(cp>>8)&15],
							"0123456789abcdef"[byte(cp>>4)&15],
							"0123456789abcdef"[byte(cp)&15])
					}
				}
				if len(body) == 0 {
					body = append(body, 'x')
				}
				i := rng.Intn(len(body) + 1)
				last := i + rng.Intn(len(body)-i+1)
				cap := rng.Intn(48)
				n := 0
				if cap > 0 {
					n = rng.Intn(cap + 1)
				}
				check(t, tier, body, i, last, n, cap)
			}
		})
	}
}

func TestX86TierDecodeBodyInPlace(t *testing.T) {
	check := func(t *testing.T, tier simd.X86Tier, raw []byte) {
		token := append([]byte{'"'}, raw...)
		token = append(token, '"')
		want, err := UnescapeString(token, 0, len(token), nil)
		gotRaw := append([]byte(nil), raw...)
		n, ok := decodeBodyInPlaceAtTier(gotRaw, tier)
		if tier == simd.X86TierFallback {
			if ok {
				t.Fatalf("fallback decodeBodyInPlace(%q) unexpectedly succeeded", raw)
			}
			return
		}
		if err != nil {
			if ok {
				t.Fatalf(
					"tier %d decodeBodyInPlace(%q) succeeded, reference error %v",
					tier,
					raw,
					err,
				)
			}
			return
		}
		if !ok {
			t.Fatalf("tier %d decodeBodyInPlace(%q) failed, want %q", tier, raw, want)
		}
		if n != len(want) || !bytes.Equal(gotRaw[:n], want) {
			t.Fatalf(
				"tier %d decodeBodyInPlace(%q) = %q (%d), want %q (%d)",
				tier,
				raw,
				gotRaw[:n],
				n,
				want,
				len(want),
			)
		}
	}
	for _, tier := range x86TestTiers(t) {
		t.Run(tierName(tier), func(t *testing.T) {
			requireX86Tier(t, tier)
			cases := [][]byte{
				{},
				[]byte("plain"),
				[]byte(`a\nb`),
				[]byte(`\"\\\/\b\f\n\r\t`),
				[]byte(`\u0041\u00e9\u20ac`),
				[]byte(`\ud83d\ude00`),
				[]byte(`x\uD800`),
				[]byte(`x\uDC00`),
				[]byte(`\q`),
				[]byte(`abc\`),
				[]byte("a\x01b"),
				[]byte("a\x7fb"),
				[]byte("a\xffb"),
				[]byte(`\u0800`),
				[]byte(`\u07ff`),
				[]byte(`\u0080`),
				[]byte(`\u0000`),
				[]byte(`\uFFFF`),
				[]byte(`\uD7FF\uE000`),
				[]byte(`\ud83d\u0041`),
				[]byte(`\u12g4`),
			}
			for _, tc := range cases {
				check(t, tier, tc)
			}
			for n := 0; n <= 150; n++ {
				plain := bytes.Repeat([]byte{'p'}, n)
				check(t, tier, plain)
				for _, pos := range []int{0, 15, 16, 31, 32, 63, 64, n - 1} {
					if pos < 0 || pos > n {
						continue
					}
					raw := make([]byte, 0, len(plain)+len(`\n\u20ac`))
					raw = append(raw, plain[:pos]...)
					raw = append(raw, `\n\u20ac`...)
					raw = append(raw, plain[pos:]...)
					check(t, tier, raw)
				}
			}
			rng := rand.New(rand.NewSource(0xb0d1e5))
			pieces := [][]byte{
				[]byte("plain"), []byte(`\n`), []byte(`\\`), []byte(`\u0041`), []byte(`\u00e9`),
				[]byte(`\u20ac`), []byte(`\ud83d\ude00`), []byte(`\u0800`), []byte(`\u07ff`),
				[]byte(`\uD800`), []byte(`\uDC00`), []byte(`\q`), []byte(`\u12g4`),
				[]byte("\x01"), []byte("é"), []byte(`\`),
			}
			for range 4000 {
				var raw []byte
				for k := 0; k < rng.Intn(12); k++ {
					raw = append(raw, pieces[rng.Intn(len(pieces))]...)
				}
				check(t, tier, raw)
			}
		})
	}
}
