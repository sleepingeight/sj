//go:build amd64

package minify

import (
	"bytes"
	"math/rand"
	"testing"

	"github.com/sleepingeight/sj/internal/simd"
	"github.com/sleepingeight/sj/internal/sjerr"
	"github.com/sleepingeight/sj/internal/stage1"
)

type x86MinifyCompressFunc func(dst []byte, src []byte, drop uint64) uintptr

type x86MinifyBlocksFunc func(
	src *byte, dst *byte, blocks uintptr, state uintptr,
) (uintptr, uintptr)

type x86MinifyTier struct {
	name     string
	tier     simd.X86Tier
	compress x86MinifyCompressFunc
	blocks   x86MinifyBlocksFunc
}

func x86MinifyTiers() []x86MinifyTier {
	return []x86MinifyTier{
		{"westmere", simd.X86TierWestmere, minifyCompress64Westmere, minifyBlocks64Westmere},
		{"haswell", simd.X86TierHaswell, minifyCompress64Haswell, minifyBlocks64Haswell},
		{"icelake", simd.X86TierIcelake, minifyCompress64Icelake, minifyBlocks64Icelake},
	}
}

func minifyCompressReference(dst []byte, src []byte, drop uint64) uintptr {
	n := uintptr(0)
	for i := range 64 {
		if drop&(uint64(1)<<uint(i)) == 0 {
			dst[n] = src[i]
			n++
		}
	}
	return n
}

func minifyBlocksReference(src []byte, blocks int, state uintptr) ([]byte, uintptr) {
	out := make([]byte, 0, blocks*64)
	inString := state&1 != 0
	escaped := state&2 != 0
	for b := range blocks {
		block := src[b*64 : (b+1)*64]
		m := stage1.ComputeBlockMasks(block)
		incoming := uint64(0)
		if escaped {
			incoming = 1
		}
		escapedMask, escape, _ := stage1.ComputeEscapeMasks(m.Backslashes, incoming)
		realQuotes := m.Quotes &^ escapedMask
		inside := realQuotes
		inside ^= inside << 1
		inside ^= inside << 2
		inside ^= inside << 4
		inside ^= inside << 8
		inside ^= inside << 16
		inside ^= inside << 32
		parity := inside >> 63
		insideBefore := inside ^ realQuotes
		if inString {
			insideBefore = ^insideBefore
		}
		drop := m.Whitespace &^ insideBefore
		for i := range 64 {
			if drop&(uint64(1)<<uint(i)) == 0 {
				out = append(out, block[i])
			}
		}
		if parity != 0 {
			inString = !inString
		}
		escaped = escape>>63 != 0
	}
	var newState uintptr
	if inString {
		newState |= 1
	}
	if escaped {
		newState |= 2
	}
	return out, newState
}

func TestMinifyCompress64DirectTiers(t *testing.T) {
	block := make([]byte, 64)
	for i := range block {
		block[i] = byte(i*37 + 11)
	}
	masks := []uint64{0, ^uint64(0), 1, uint64(1) << 63}
	for b := range 64 {
		masks = append(masks, uint64(1)<<uint(b), ^(uint64(1) << uint(b)))
	}
	rng := rand.New(rand.NewSource(7))
	for range 1000 {
		masks = append(masks, rng.Uint64())
	}
	check := func(t *testing.T, name string, fn x86MinifyCompressFunc) {
		t.Helper()
		for _, drop := range masks {
			want := make([]byte, 64)
			wantN := minifyCompressReference(want, block, drop)
			buf := bytes.Repeat([]byte{0xa5}, 72)
			n := fn(buf[:64], block, drop)
			if n != wantN {
				t.Fatalf("%s drop %#016x: count = %d, want %d", name, drop, n, wantN)
			}
			if !bytes.Equal(buf[:n], want[:n]) {
				t.Fatalf("%s drop %#016x: got % x, want % x", name, drop, buf[:n], want[:n])
			}
			if !bytes.Equal(buf[64:], bytes.Repeat([]byte{0xa5}, 8)) {
				t.Fatalf("%s drop %#016x: wrote past 64 bytes", name, drop)
			}
		}
	}
	check(t, "scalar", minifyCompress64Portable)
	for _, tier := range x86MinifyTiers() {
		if !simd.X86Supports(tier.tier) {
			t.Logf("skipping %s minifyCompress64: tier unsupported on this host", tier.name)
			continue
		}
		t.Run(tier.name, func(t *testing.T) {
			check(t, tier.name, tier.compress)
		})
	}
}

func TestMinifyBlocks64DirectTiers(t *testing.T) {
	alphabet := []byte{'"', '\\', ' ', '\t', '\n', '\r', 'a', '{', '}', ',', 0x00, 0xff}
	rng := rand.New(rand.NewSource(11))
	makeInput := func(blocks int, mode int) []byte {
		if blocks == 0 {
			return nil
		}
		src := make([]byte, blocks*64)
		switch mode {
		case 0:
			for i := range src {
				src[i] = 'a'
			}
		case 1:
			for i := range src {
				src[i] = ' '
			}
		case 2:
			for i := range src {
				src[i] = '"'
			}
		case 3:
			for i := range src {
				src[i] = '\\'
			}
		case 4:
			// Structured runs that cross block boundaries.
			pattern := []byte(` {"a b": "c\\\"d\t", "e": [ 1, 2 ]} `)
			for i := range src {
				src[i] = pattern[i%len(pattern)]
			}
		case 5:
			for i := range src {
				src[i] = alphabet[rng.Intn(len(alphabet))]
			}
		case 6:
			for i := range src {
				src[i] = byte(rng.Intn(256))
			}
		case 7:
			// Dense punctuation with quotes at every position shift.
			pattern := []byte(`"a\"b\\" c`)
			for i := range src {
				src[i] = pattern[(i*7+int(i/64))%len(pattern)]
			}
		case 8:
			// Long backslash runs ending at and across block edges.
			for b := range blocks {
				base := b * 64
				for i := range 64 {
					src[base+i] = '\\'
				}
				for i := 0; i < 64 && base+i < len(src); i++ {
					if i >= 58 || (b+i)%5 == 0 {
						src[base+i] = byte(alphabet[rng.Intn(len(alphabet))])
					}
				}
			}
		}
		return src
	}
	check := func(t *testing.T, name string, fn x86MinifyBlocksFunc) {
		t.Helper()
		for _, blocks := range []int{0, 1, 2, 3, 5} {
			for mode := 0; mode <= 8; mode++ {
				src := makeInput(blocks, mode)
				for _, state := range []uintptr{0, 1, 2, 3} {
					var wantOut []byte
					var wantState uintptr
					if blocks == 0 {
						wantOut, wantState = nil, state&3
					} else {
						wantOut, wantState = minifyBlocksReference(src, blocks, state)
					}
					buf := bytes.Repeat([]byte{0xa5}, blocks*64+64)
					var gotN, gotState uintptr
					if blocks == 0 {
						gotN, gotState = fn(nil, nil, 0, state)
					} else {
						gotN, gotState = fn(&src[0], &buf[0], uintptr(blocks), state)
					}
					if gotState != wantState {
						t.Fatalf(
							"%s blocks %d mode %d state %d: state = %d, want %d",
							name,
							blocks,
							mode,
							state,
							gotState,
							wantState,
						)
					}
					if gotN != uintptr(len(wantOut)) {
						t.Fatalf(
							"%s blocks %d mode %d state %d: written = %d, want %d",
							name,
							blocks,
							mode,
							state,
							gotN,
							len(wantOut),
						)
					}
					if !bytes.Equal(buf[:gotN], wantOut) {
						t.Fatalf(
							"%s blocks %d mode %d state %d: output mismatch\ngot  %q\nwant %q",
							name,
							blocks,
							mode,
							state,
							buf[:gotN],
							wantOut,
						)
					}
					if blocks > 0 && !bytes.Equal(buf[blocks*64:], bytes.Repeat([]byte{0xa5}, 64)) {
						t.Fatalf(
							"%s blocks %d mode %d state %d: wrote past output budget",
							name,
							blocks,
							mode,
							state,
						)
					}
				}
			}
		}
	}
	check(t, "scalar", minifyBlocks64Scalar)
	for _, tier := range x86MinifyTiers() {
		if !simd.X86Supports(tier.tier) {
			t.Logf("skipping %s minifyBlocks64: tier unsupported on this host", tier.name)
			continue
		}
		t.Run(tier.name, func(t *testing.T) {
			check(t, tier.name, tier.blocks)
		})
	}
}

func TestMinifyLargeUnclosedStrings(t *testing.T) {
	cases := []string{
		`"` + string(bytes.Repeat([]byte("a"), 300)),
		string(bytes.Repeat([]byte(" "), 70)) + `"` + string(bytes.Repeat([]byte("x"), 140)),
		string(bytes.Repeat([]byte("\\"), 64)) + `"` + string(bytes.Repeat([]byte("y"), 130)),
		`"` + string(bytes.Repeat([]byte(`\"`), 100)),
	}
	for _, in := range cases {
		got, err := Minify(nil, []byte(in))
		if err == nil {
			t.Fatalf(
				"Minify(%q...) succeeded with %q, want unclosed string",
				in[:min(len(in), 20)],
				got,
			)
		}
		if sjerr.CodeOf(err) != sjerr.CodeUnclosedString {
			t.Fatalf("Minify error = %v, want CodeUnclosedString", err)
		}
		if len(got) != 0 {
			t.Fatalf("Minify unclosed = %q, want empty output", got)
		}
	}
}
