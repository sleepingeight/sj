//go:build amd64

package stage1

import (
	"bytes"
	"math/bits"
	"math/rand"
	"slices"
	"strings"
	"testing"
	stdutf8 "unicode/utf8"
	"unsafe"

	"github.com/sleepingeight/sj/internal/simd"
	"github.com/sleepingeight/sj/internal/sjerr"
)

func supportedX86Tiers() []simd.X86Tier {
	var tiers []simd.X86Tier
	if simd.CurrentX86Tier() >= simd.X86TierWestmere &&
		simd.X86Supports(simd.X86TierWestmere) {
		tiers = append(tiers, simd.X86TierWestmere)
	}
	if simd.CurrentX86Tier() >= simd.X86TierHaswell &&
		simd.X86Supports(simd.X86TierHaswell) {
		tiers = append(tiers, simd.X86TierHaswell)
	}
	if simd.CurrentX86Tier() >= simd.X86TierIcelake &&
		simd.X86Supports(simd.X86TierIcelake) {
		tiers = append(tiers, simd.X86TierIcelake)
	}
	return tiers
}

func TestX86ClassifierDifferential(t *testing.T) {
	rng := rand.New(rand.NewSource(0x86c1))
	alphabet := []byte("ab \t\n\r{}[],:\"\\019\x00\x1f\x7f\x80\xff")
	check := func(block []byte) {
		t.Helper()
		want := computeBlockMasksPortable(block)
		if got := computeBlockMasks(block); got != want {
			t.Fatalf("dispatch masks differ: got %+v want %+v", got, want)
		}
		for _, tier := range supportedX86Tiers() {
			var got PackedBlockMasks
			switch tier {
			case simd.X86TierIcelake:
				classifyBlock64PackedAVX512(&block[0], &got)
			case simd.X86TierHaswell:
				classifyBlock64PackedAVX2(&block[0], &got)
			default:
				classifyBlock64PackedSSE(&block[0], &got)
			}
			if got != want {
				t.Fatalf("tier %d masks differ: got %+v want %+v", tier, got, want)
			}
		}
	}
	for trial := range 500 {
		block := make([]byte, 64)
		for i := range block {
			if trial%2 == 0 {
				block[i] = byte(rng.Intn(256))
			} else {
				block[i] = alphabet[rng.Intn(len(alphabet))]
			}
		}
		check(block)
	}
	for value := range 256 {
		block := make([]byte, 64)
		for i := range block {
			block[i] = byte(value)
		}
		check(block)
	}
}

func runX86ScanTier(
	tier simd.X86Tier,
	src []byte,
	blocks, state, base int,
	braces []uint64,
) (int, int, int, []uint32) {
	dst := make([]uint32, blocks*64)
	var bp *uint64
	if len(braces) > 0 {
		bp = &braces[0]
	}
	consumed, written, newState := scanCleanBlocks64X86(
		&src[base], &dst[0], uintptr(blocks), uintptr(state),
		uintptr(base), nil, bp, uintptr(tier),
	)
	return int(consumed), int(written), int(newState), dst[:written]
}

func x86CleanReference(
	src []byte,
	blocks, state, base int,
	braces []uint64,
) (int, int, int, []uint32) {
	inString := state&1 != 0
	prevScalar := state&2 != 0
	escaped := state&8 != 0
	sawBackslash := false
	var idx []uint32
	consumed := 0
	for b := range blocks {
		block := src[base+b*64 : base+(b+1)*64]
		m := computeBlockMasksPortable(block)
		incoming := uint64(0)
		if escaped {
			incoming = 1
		}
		escapedMask, _, outgoing := ComputeEscapeMasks(m.Backslashes, incoming)
		unescapedQuotes := m.Quotes &^ escapedMask
		inside := unescapedQuotes
		inside ^= inside << 1
		inside ^= inside << 2
		inside ^= inside << 4
		inside ^= inside << 8
		inside ^= inside << 16
		inside ^= inside << 32
		insideBefore := inside ^ unescapedQuotes
		if inString {
			insideBefore = ^insideBefore
		}
		outside := ^insideBefore
		if m.Controls&(insideBefore|^m.Whitespace) != 0 ||
			m.Backslashes&outside != 0 {
			break
		}
		scalar := outside &^ (unescapedQuotes | m.Whitespace | m.Operators)
		starts := scalar &^ (scalar << 1)
		if prevScalar {
			starts &^= 1
		}
		structural := unescapedQuotes | (m.Operators & outside) | starts
		var braceMask uint64
		for op := m.Operators & outside; op != 0; op &= op - 1 {
			bit := bits.TrailingZeros64(op)
			if block[bit] > 64 {
				braceMask |= uint64(1) << uint(bit)
			}
		}
		if braces != nil && 2*consumed+1 < len(braces) {
			braces[2*consumed] = structural
			braces[2*consumed+1] = braceMask
		}
		for rest := structural; rest != 0; rest &= rest - 1 {
			bit := bits.TrailingZeros64(rest)
			idx = append(idx, uint32(base+b*64+bit))
		}
		if m.Backslashes != 0 {
			sawBackslash = true
		}
		if bits.OnesCount64(unescapedQuotes)&1 != 0 {
			inString = !inString
		}
		prevScalar = scalar&(uint64(1)<<63) != 0
		escaped = outgoing != 0
		consumed++
	}
	newState := 0
	if inString {
		newState |= 1
	}
	if prevScalar {
		newState |= 2
	}
	if escaped {
		newState |= 8
	}
	if sawBackslash {
		newState |= 16
	}
	return consumed, len(idx), newState, idx
}

func TestX86ScanCleanBlocksMatchesReference(t *testing.T) {
	tiers := supportedX86Tiers()
	if len(tiers) == 0 {
		t.Skip("no x86 SIMD tier")
	}
	rng := rand.New(rand.NewSource(0x5101))
	alphabet := []byte("abcXYZ019 \t\n\r{}[],:\"\\")
	for trial := range 1200 {
		blocks := 1 + rng.Intn(4)
		base := rng.Intn(16)
		src := make([]byte, base+blocks*64)
		for i := range src {
			src[i] = alphabet[rng.Intn(len(alphabet))]
		}
		if trial%5 == 0 {
			for i := base; i < len(src); i++ {
				if rng.Intn(97) == 0 {
					src[i] = byte(rng.Intn(0x20))
				}
			}
		}
		state := 0
		if rng.Intn(2) == 0 {
			state |= 1
		}
		if rng.Intn(2) == 0 {
			state |= 2
		}
		if rng.Intn(4) == 0 {
			state |= 8
		}
		var braces []uint64
		if trial%2 == 0 {
			braces = make([]uint64, 2*blocks)
		}
		refBraces := make([]uint64, len(braces))
		wantConsumed, wantWritten, wantState, wantIdx :=
			x86CleanReference(src, blocks, state, base, refBraces)
		for _, tier := range tiers {
			trialBraces := make([]uint64, len(braces))
			consumed, written, newState, idx :=
				runX86ScanTier(tier, src, blocks, state, base, trialBraces)
			if consumed != wantConsumed || written != wantWritten ||
				newState != wantState {
				t.Fatalf(
					"trial %d tier %d: result=(%d,%d,%#x), want (%d,%d,%#x)",
					trial, tier, consumed, written, newState,
					wantConsumed, wantWritten, wantState,
				)
			}
			if !slices.Equal(idx, wantIdx) {
				t.Fatalf("trial %d tier %d: indexes = %v, want %v",
					trial, tier, idx, wantIdx)
			}
			if !slices.Equal(trialBraces, refBraces) {
				t.Fatalf("trial %d tier %d: braces = %v, want %v",
					trial, tier, trialBraces, refBraces)
			}
		}
	}
}

func TestX86ValidateBlockFusedUTF8(t *testing.T) {
	tiers := supportedX86Tiers()
	if len(tiers) == 0 {
		t.Skip("no x86 SIMD tier")
	}
	rng := rand.New(rand.NewSource(0xf08))
	for trial := range 500 {
		blocks := 1 + rng.Intn(3)
		raw := make([]byte, blocks*64+64)
		for i := range raw {
			raw[i] = 'a'
		}
		for i := 0; i < blocks*64; i++ {
			switch rng.Intn(8) {
			case 0:
				raw[i] = byte(rng.Intn(256))
			case 1:
				raw[i] = byte(0x80 + rng.Intn(0x80))
			default:
				raw[i] = byte('a' + rng.Intn(26))
			}
		}
		// Ensure the trailing ASCII block is clean and complete.
		for i := blocks * 64; i < len(raw); i++ {
			raw[i] = ' '
		}
		wantErr := !stdutf8.Valid(raw)
		for _, tier := range tiers {
			var vs [6]uint64
			for b := range blocks {
				validateBlock64X86(&raw[b*64], &vs[0], uintptr(tier))
			}
			validateBlock64X86(&raw[blocks*64], &vs[0], uintptr(tier))
			gotErr := vs[2]|vs[3] != 0
			if gotErr != wantErr {
				t.Fatalf("trial %d tier %d: utf8 err=%v want=%v", trial, tier, gotErr, wantErr)
			}
			if vs[4]|vs[5] != 0 {
				t.Fatalf("trial %d tier %d: trailing ASCII left incomplete state", trial, tier)
			}
		}
	}
}

func TestX86StreamChunkFusedUTF8(t *testing.T) {
	if len(supportedX86Tiers()) == 0 {
		t.Skip("no x86 SIMD tier")
	}
	rng := rand.New(rand.NewSource(0x57ea))
	for trial := range 200 {
		n := 192 + rng.Intn(300)
		b := make([]byte, n)
		for i := range b {
			b[i] = ' '
		}
		copy(b, bytes.Repeat([]byte(`{"a":"xxxx"}`+"\n"), n/13+1))
		for i := range b {
			if b[i] == 'x' && rng.Intn(3) == 0 {
				b[i] = byte(0x80 + rng.Intn(0x80))
			}
		}
		if trial%3 == 0 && n > 4 {
			off := rng.Intn(n - 2)
			if b[off] != '"' && b[off] != '\n' {
				b[off] = 0xc0
				b[off+1] = 0x80
			}
		}
		indexes := make([]uint32, 0, n)
		braces := make([]uint64, 2*(n/64+2))
		var out StreamChunkScan
		ScanStreamChunk(b, indexes, braces, &out)
		if !out.OK {
			continue
		}
		scanned := out.PrefixLen + out.Blocks*StreamChunkBlockSize
		if want := !stdutf8.Valid(b[:scanned]); out.UTF8Err != want {
			t.Fatalf("trial %d: UTF8Err=%v want=%v", trial, out.UTF8Err, want)
		}
	}
}

func TestX86ClassifierExhaustiveBytes(t *testing.T) {
	tiers := supportedX86Tiers()
	if len(tiers) == 0 {
		t.Skip("no x86 SIMD tier")
	}
	for _, tier := range tiers {
		classify := func(block []byte) PackedBlockMasks {
			var got PackedBlockMasks
			switch tier {
			case simd.X86TierIcelake:
				classifyBlock64PackedAVX512(&block[0], &got)
			case simd.X86TierHaswell:
				classifyBlock64PackedAVX2(&block[0], &got)
			default:
				classifyBlock64PackedSSE(&block[0], &got)
			}
			return got
		}
		for value := range 256 {
			var block [64]byte
			for i := range block {
				block[i] = byte(value)
			}
			if got, want := classify(block[:]), computeBlockMasksPortable(block[:]); got != want {
				t.Fatalf("tier %d fill %d: got %+v want %+v", tier, value, got, want)
			}
			for pos := range block {
				block = [64]byte{}
				block[pos] = byte(value)
				if got, want := classify(
					block[:],
				), computeBlockMasksPortable(
					block[:],
				); got != want {
					t.Fatalf("tier %d one-hot pos=%d value=%d: got %+v want %+v",
						tier, pos, value, got, want)
				}
			}
		}
	}
}

func TestX86ValidateBlock64IncompleteCarry(t *testing.T) {
	tiers := supportedX86Tiers()
	if len(tiers) == 0 {
		t.Skip("no x86 SIMD tier")
	}
	for _, tier := range tiers {
		head := bytes.Repeat([]byte{'a'}, 128)
		head[127] = 0xE2
		var vs [6]uint64
		validateBlock64X86(&head[0], &vs[0], uintptr(tier))
		validateBlock64X86(&head[64], &vs[0], uintptr(tier))
		if vs[2]|vs[3] != 0 {
			t.Fatalf("tier %d: trailing lead set error immediately", tier)
		}
		if vs[4]|vs[5] == 0 {
			t.Fatalf("tier %d: trailing lead did not set incomplete state", tier)
		}
		tail := bytes.Repeat([]byte{' '}, 64)
		validateBlock64X86(&tail[0], &vs[0], uintptr(tier))
		if vs[2]|vs[3] == 0 {
			t.Fatalf("tier %d: ASCII block after incomplete lead did not set error", tier)
		}

		valid := bytes.Repeat([]byte{'a'}, 128)
		valid[63] = 0xC3
		valid[64] = 0xA9
		var v2 [6]uint64
		validateBlock64X86(&valid[0], &v2[0], uintptr(tier))
		if v2[2]|v2[3] != 0 {
			t.Fatalf("tier %d: first half of split rune failed", tier)
		}
		if v2[4]|v2[5] == 0 {
			t.Fatalf("tier %d: expected incomplete state after lead byte", tier)
		}
		validateBlock64X86(&valid[64], &v2[0], uintptr(tier))
		if v2[2]|v2[3] != 0 || v2[4]|v2[5] != 0 {
			t.Fatalf("tier %d: continuation across block boundary rejected", tier)
		}
	}
}

func TestX86ValidateBlock64ZeroPaddedTail(t *testing.T) {
	tiers := supportedX86Tiers()
	if len(tiers) == 0 {
		t.Skip("no x86 SIMD tier")
	}
	cases := [][]byte{
		[]byte("hello"),
		{0xC3, 0xA9},
		{0xC3},
		{0xE2, 0x82},
		{0xE2, 0x82, 0xAC},
		{0xF0, 0x9F, 0x98, 0x80},
		{0xF0, 0x9F, 0x98},
		{0x80},
		{0xC0, 0x80},
		{0xED, 0xA0, 0x80},
		{0xF4, 0x90, 0x80, 0x80},
	}
	for _, c := range cases {
		var block [64]byte
		copy(block[:], c)
		want := stdutf8.Valid(block[:])
		for _, tier := range tiers {
			var vs [6]uint64
			validateBlock64X86(&block[0], &vs[0], uintptr(tier))
			if got := vs[2]|vs[3] == 0; got != want {
				t.Fatalf("tail %q tier %d: valid=%v want=%v", c, tier, got, want)
			}
		}
	}
}

func TestX86ScanCleanBlocksFusedUTF8(t *testing.T) {
	tiers := supportedX86Tiers()
	if len(tiers) == 0 {
		t.Skip("no x86 SIMD tier")
	}
	rng := rand.New(rand.NewSource(0xf08))
	alphabet := []byte{
		'a', ' ', '0', '[', ']', '{', '}', ',', ':',
		0x80, 0x8f, 0x9f, 0xa0, 0xbf,
		0xc0, 0xc1, 0xc2, 0xdf,
		0xe0, 0xe1, 0xed, 0xee, 0xef,
		0xf0, 0xf1, 0xf4, 0xf5, 0xfe, 0xff,
	}
	for trial := range 600 {
		payloadBlocks := 1 + rng.Intn(4)
		split := 1 + rng.Intn(payloadBlocks)
		base := rng.Intn(16)
		totalBlocks := payloadBlocks + 1
		raw := make([]byte, base+totalBlocks*64)
		for i := range raw {
			raw[i] = byte(rng.Intn(0x20))
		}
		for i := range payloadBlocks * 64 {
			if trial%4 == 0 {
				raw[base+i] = byte(rng.Intn(256))
				if raw[base+i] < 0x20 || raw[base+i] == '"' || raw[base+i] == '\\' {
					raw[base+i] = 'a'
				}
			} else {
				raw[base+i] = alphabet[rng.Intn(len(alphabet))]
			}
		}
		end := base + payloadBlocks*64
		for i := end; i < end+64; i++ {
			raw[i] = ' '
		}
		state := 1
		wantErr := !stdutf8.Valid(raw[base : end+64])
		var firstVS [6]uint64
		var firstConsumed, firstWritten, firstState int
		var firstIdx []uint32
		for ti, tier := range tiers {
			var vs [6]uint64
			var consumed, written, newState int
			var idx []uint32
			if payloadBlocks > 1 && split < totalBlocks {
				var vs1 [6]uint64
				c1, w1, state1, idx1 := runX86FusedTier(tier, raw, split, state, base, &vs1)
				if c1 != split {
					t.Fatalf("trial %d tier %d: first call consumed %d want %d",
						trial, tier, c1, split)
				}
				rest := vs1
				c2, w2, _, idx2 := runX86FusedTier(
					tier, raw, totalBlocks-split, state1, base+split*64, &rest,
				)
				if c2 != totalBlocks-split {
					t.Fatalf("trial %d tier %d: second call consumed %d want %d",
						trial, tier, c2, totalBlocks-split)
				}
				consumed = c1 + c2
				written = w1 + w2
				idx = append(append([]uint32(nil), idx1...), idx2...)
				vs = rest
			} else {
				consumed, written, newState, idx = runX86FusedTier(
					tier, raw, totalBlocks, state, base, &vs,
				)
				if consumed != totalBlocks {
					t.Fatalf(
						"trial %d tier %d: consumed %d want %d",
						trial,
						tier,
						consumed,
						totalBlocks,
					)
				}
			}
			if gotErr := newState&4 != 0; gotErr != wantErr {
				t.Fatalf("trial %d tier %d: state error=%v want=%v", trial, tier, gotErr, wantErr)
			}
			if gotErr := vs[2]|vs[3] != 0; gotErr != wantErr {
				t.Fatalf("trial %d tier %d: vstate error=%v want=%v", trial, tier, gotErr, wantErr)
			}
			if vs[4]|vs[5] != 0 {
				t.Fatalf("trial %d tier %d: incomplete state %#x/%#x after ASCII block",
					trial, tier, vs[4], vs[5])
			}
			if ti == 0 {
				firstVS, firstConsumed, firstWritten, firstState, firstIdx =
					vs, consumed, written, newState, idx
				continue
			}
			if vs != firstVS || consumed != firstConsumed ||
				written != firstWritten || newState != firstState ||
				!slices.Equal(idx, firstIdx) {
				t.Fatalf("trial %d tier %d differs from tier %d", trial, tier, tiers[0])
			}
		}
	}
}

func runX86FusedTier(
	tier simd.X86Tier,
	src []byte,
	blocks, state, base int,
	vstate *[6]uint64,
) (int, int, int, []uint32) {
	dst := make([]uint32, blocks*64)
	var vs *uint64
	if vstate != nil {
		vs = &vstate[0]
	}
	consumed, written, newState := scanCleanBlocks64X86(
		&src[base], &dst[0], uintptr(blocks), uintptr(state),
		uintptr(base), vs, nil, uintptr(tier),
	)
	return int(consumed), int(written), int(newState), dst[:written]
}

func TestX86ScanCleanBlocksSawBackslashAndCarryRestore(t *testing.T) {
	tiers := supportedX86Tiers()
	if len(tiers) == 0 {
		t.Skip("no x86 SIMD tier")
	}
	for _, tier := range tiers {
		// A committed clean block containing a backslash sets bit 16.
		clean := bytes.Repeat([]byte{' '}, 64)
		copy(clean, `{"a":"x\\y"}`)
		dst := make([]uint32, 64)
		consumed, _, state := scanCleanBlocks64X86(
			&clean[0], &dst[0], 1, 0, 0, nil, nil, uintptr(tier),
		)
		if consumed != 1 {
			t.Fatalf("tier %d: clean consumed = %d, want 1", tier, consumed)
		}
		if state&16 == 0 {
			t.Fatalf("tier %d: clean block with backslash missed bit 16 (state=%#x)",
				tier, state)
		}

		// A clean block followed by a dirty block with a trailing outside
		// backslash must not leak that block's escape carry or sawBackslash.
		src := bytes.Repeat([]byte{' '}, 128)
		copy(src, `{"a":1}`)
		src[127] = '\\'
		dst = make([]uint32, 128)
		consumed, _, state = scanCleanBlocks64X86(
			&src[0], &dst[0], 2, 0, 0, nil, nil, uintptr(tier),
		)
		if consumed != 1 {
			t.Fatalf("tier %d: dirty stop consumed = %d, want 1", tier, consumed)
		}
		if state&(8|16) != 0 {
			t.Fatalf("tier %d: dirty block leaked state %#x", tier, state)
		}

		// Incoming escaped=1 must survive a dirty block that has no backslash.
		control := bytes.Repeat([]byte{' '}, 64)
		control[0] = 0x01
		consumed, _, state = scanCleanBlocks64X86(
			&control[0], &dst[0], 1, 8, 0, nil, nil, uintptr(tier),
		)
		if consumed != 0 || state&8 == 0 {
			t.Fatalf("tier %d: control stop result=(%d,%#x), want consumed 0 and bit 8",
				tier, consumed, state)
		}
	}
}

func TestX86ValidateBlockHighBytePositions(t *testing.T) {
	tiers := supportedX86Tiers()
	if len(tiers) == 0 {
		t.Skip("no x86 SIMD tier")
	}
	positions := []int{7, 8, 9, 31, 32, 62, 63}
	for _, tier := range tiers {
		for _, pos := range positions {
			bad := bytes.Repeat([]byte{'a'}, 64)
			bad[pos] = 0xFF
			var vs [6]uint64
			validateBlock64X86(&bad[0], &vs[0], uintptr(tier))
			if pos == 63 {
				if vs[2]|vs[3] != 0 {
					t.Fatalf("tier %d: trailing 0xFF set error immediately", tier)
				}
				if vs[4]|vs[5] == 0 {
					t.Fatalf("tier %d: trailing 0xFF missed incomplete state", tier)
				}
				tail := bytes.Repeat([]byte{' '}, 64)
				validateBlock64X86(&tail[0], &vs[0], uintptr(tier))
				if vs[2]|vs[3] == 0 {
					t.Fatalf("tier %d: ASCII block after 0xFF did not set error", tier)
				}
			} else if vs[2]|vs[3] == 0 {
				t.Fatalf("tier %d pos %d: invalid byte missed", tier, pos)
			}

			lead := bytes.Repeat([]byte{'a'}, 64)
			lead[pos] = 0xC3
			vs = [6]uint64{}
			validateBlock64X86(&lead[0], &vs[0], uintptr(tier))
			if pos == 63 {
				if vs[2]|vs[3] != 0 {
					t.Fatalf("tier %d: lone lead set error immediately", tier)
				}
				if vs[4]|vs[5] == 0 {
					t.Fatalf("tier %d pos %d: lone lead missed incomplete state",
						tier, pos)
				}
			} else {
				lead[pos+1] = 0xA9
				vs = [6]uint64{}
				validateBlock64X86(&lead[0], &vs[0], uintptr(tier))
				if vs[2]|vs[3] != 0 || vs[4]|vs[5] != 0 {
					t.Fatalf("tier %d pos %d: valid rune reported error/incomplete",
						tier, pos)
				}
			}
		}
	}
}

func TestX86ValidateBlockInvalidTierNoOp(t *testing.T) {
	block := bytes.Repeat([]byte{0xFF}, 64)
	var vs [6]uint64
	vs[0] = 0x1122334455667788
	vs[4] = 0x99aabbccddeeff00
	want := vs
	validateBlock64X86(&block[0], &vs[0], 0)
	validateBlock64X86(&block[0], &vs[0], 99)
	if vs != want {
		t.Fatalf("invalid tier modified vstate: got %v want %v", vs, want)
	}
}

func TestX86ScanCleanBlocksInvalidTierNoOp(t *testing.T) {
	src := bytes.Repeat([]byte(`{"a":1}`), 10)
	dst := make([]uint32, 64)
	consumed, written, state := scanCleanBlocks64X86(
		&src[0], &dst[0], 1, 3, 0, nil, nil, 0,
	)
	if consumed != 0 || written != 0 || state != 3 {
		t.Fatalf("invalid tier result=(%d,%d,%#x), want (0,0,3)",
			consumed, written, state)
	}
}

func TestX86BackslashScannerMatchesPortable(t *testing.T) {
	if len(supportedX86Tiers()) == 0 {
		t.Skip("no x86 SIMD tier")
	}
	longEsc := `{"s":"` + string(bytes.Repeat([]byte("a"), 64)) + `\n"}`
	clean := []byte(strings.Repeat(" ", 64))
	copy(clean, `{"a":1}`)
	dirty := []byte(`"a"` + strings.Repeat(" ", 60) + `\` + `"x"`)
	docs := [][]byte{
		[]byte(longEsc),
		[]byte(`{"s":"` + string(bytes.Repeat([]byte("a"), 60)) + `\n"}`),
		append(append(clean, dirty...), ' '),
		[]byte(`{"a":"ok","b":"` + string(bytes.Repeat([]byte(`\n`), 40)) + `"}`),
	}
	for i, doc := range docs {
		for _, capHint := range []int{0, len(doc) * 2} {
			scratch := make([]uint32, 0, capHint)
			got, gotSaw, gotErr := ScanIndexesWithBackslash(doc, len(doc), scratch)
			want, wantSaw, wantErr := scanIndexesWithBackslashPortable(
				doc, len(doc), make([]uint32, 0, capHint),
			)
			if gotSaw != wantSaw || !slices.Equal(got, want) ||
				sjerrCode(gotErr) != sjerrCode(wantErr) {
				t.Fatalf("doc %d cap %d: got=(%v,%v,%v) want=(%v,%v,%v)",
					i, capHint, got, gotSaw, gotErr, want, wantSaw, wantErr)
			}
		}
	}
}

func TestX86StreamChunkPrefixSplitRune(t *testing.T) {
	if len(supportedX86Tiers()) == 0 {
		t.Skip("no x86 SIMD tier")
	}
	const prefix = 56
	const n = prefix + StreamChunkBlockSize
	alloc := make([]byte, n+64)
	current := uintptr(unsafe.Pointer(&alloc[0])) & 63
	shift := int((uintptr(8) - current + 64) & 63)
	b := alloc[shift : shift+n]
	if got := int((64 - (uintptr(unsafe.Pointer(&b[0])) & 63)) & 63); got != prefix {
		t.Fatalf("pointer setup prefix = %d, want %d", got, prefix)
	}
	runes := [][]byte{
		{0xC3, 0xA9},
		{0xE2, 0x82, 0xAC},
		{0xF0, 0x9F, 0x98, 0x80},
	}
	for _, runeBytes := range runes {
		for split := 1; split < len(runeBytes); split++ {
			for i := range b {
				b[i] = ' '
			}
			start := prefix - split
			copy(b[start:], runeBytes)
			indexes := make([]uint32, 0, n)
			braces := make([]uint64, 2*(n/StreamChunkBlockSize+2))
			var out StreamChunkScan
			ScanStreamChunk(b, indexes, braces, &out)
			if out.PrefixLen != prefix || !out.OK || out.Blocks != 1 {
				t.Fatalf("rune % x split %d: meta=(prefix=%d ok=%v blocks=%d)",
					runeBytes, split, out.PrefixLen, out.OK, out.Blocks)
			}
			scanned := out.PrefixLen + out.Blocks*StreamChunkBlockSize
			if want := !stdutf8.Valid(b[:scanned]); out.UTF8Err != want {
				t.Fatalf("rune % x split %d: UTF8Err=%v want=%v",
					runeBytes, split, out.UTF8Err, want)
			}
		}
	}
	// An incomplete rune whose first byte is in the prefix must not be
	// accepted when the first block byte is ASCII.
	for i := range b {
		b[i] = ' '
	}
	b[prefix-1] = 0xC3
	indexes := make([]uint32, 0, n)
	braces := make([]uint64, 2*(n/StreamChunkBlockSize+2))
	var out StreamChunkScan
	ScanStreamChunk(b, indexes, braces, &out)
	if !out.OK || !out.UTF8Err {
		t.Fatalf("truncated prefix rune: ok=%v utf8Err=%v, want true/true",
			out.OK, out.UTF8Err)
	}
}

func sjerrCode(err error) sjerr.Code { return sjerr.CodeOf(err) }
