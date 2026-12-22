package stage1_test

import (
	"bytes"
	"math/rand"
	"runtime"
	"slices"
	"strconv"
	"strings"
	"testing"
	stdutf8 "unicode/utf8"
	"unsafe"

	"github.com/sleepingeight/sj"
	"github.com/sleepingeight/sj/internal/stage1"
)

func streamChunkReference(b []byte) ([]uint32, []uint64, bool) {
	blocks := len(b) / stage1.StreamChunkBlockSize
	if blocks == 0 {
		return nil, nil, false
	}
	scanned := blocks * stage1.StreamChunkBlockSize
	indexes, err := scanIndexesReference(b[:scanned], scanned)
	if err != nil {
		if sj.CodeOf(err) != sj.CodeUnclosedString {
			return nil, nil, false
		}
	} else {
		indexes = indexes[:len(indexes)-2]
	}
	masks := make([]uint64, 2*blocks)
	for _, pos := range indexes {
		block := int(pos) / stage1.StreamChunkBlockSize
		bit := uint64(1) << (pos % stage1.StreamChunkBlockSize)
		masks[2*block] |= bit
		switch b[pos] {
		case '{', '}', '[', ']':
			masks[2*block+1] |= bit
		}
	}
	return indexes, masks, true
}

func expectedStreamChunkPrefix(b []byte) int {
	n := len(b)
	if n == 0 || runtime.GOARCH != "arm64" {
		return 0
	}
	prefix := min(int((64-(uintptr(unsafe.Pointer(&b[0]))&63))&63), n)
	if n >= 64 && n-prefix < 64 {
		prefix = 0
	}
	return prefix
}

func streamChunkWindowReference(
	b []byte,
	prefix, blocks int,
) ([]uint32, []uint64, bool) {
	if blocks <= 0 {
		return nil, nil, false
	}
	scannedLen := prefix + blocks*stage1.StreamChunkBlockSize
	if scannedLen > len(b) {
		return nil, nil, false
	}
	indexes, err := scanIndexesReference(b[:scannedLen], scannedLen)
	if err != nil {
		if sj.CodeOf(err) != sj.CodeUnclosedString {
			return nil, nil, false
		}
	} else {
		indexes = indexes[:len(indexes)-2]
	}
	masks := make([]uint64, 2*blocks)
	for _, pos := range indexes {
		if int(pos) < prefix {
			continue
		}
		rel := int(pos) - prefix
		block := rel / stage1.StreamChunkBlockSize
		bit := uint64(1) << uint(rel%stage1.StreamChunkBlockSize)
		masks[2*block] |= bit
		switch b[pos] {
		case '{', '}', '[', ']':
			masks[2*block+1] |= bit
		}
	}
	return indexes, masks, true
}

func checkStreamChunkPrefix(
	t *testing.T,
	name string,
	b []byte,
	prefix int,
	wantIndexes []uint32,
	out *stage1.StreamChunkScan,
) {
	t.Helper()
	prefixEntries := 0
	prefixBraces := 0
	for entry, pos := range wantIndexes {
		if int(pos) >= prefix {
			break
		}
		prefixEntries++
		switch b[pos] {
		case '{', '[', '}', ']':
			if prefixBraces >= len(out.PrefixBraces) {
				t.Fatalf("%s: too many prefix braces", name)
			}
			want := stage1.StreamChunkBrace{Pos: pos, Entry: uint32(entry)}
			if out.PrefixBraces[prefixBraces] != want {
				t.Fatalf(
					"%s: PrefixBraces[%d] = %+v, want %+v",
					name,
					prefixBraces,
					out.PrefixBraces[prefixBraces],
					want,
				)
			}
			prefixBraces++
		}
	}
	if out.PrefixEntries != prefixEntries || out.PrefixBraceCount != prefixBraces {
		t.Fatalf(
			"%s: prefix entries/braces = (%d, %d), want (%d, %d)",
			name,
			out.PrefixEntries,
			out.PrefixBraceCount,
			prefixEntries,
			prefixBraces,
		)
	}
}

func checkStreamChunk(t *testing.T, name string, b []byte) {
	t.Helper()
	prefixWant := expectedStreamChunkPrefix(b)
	blocksWindow := 0
	if len(b) >= prefixWant+stage1.StreamChunkBlockSize {
		blocksWindow = (len(b) - prefixWant) / stage1.StreamChunkBlockSize
	}
	braces := make([]uint64, 2*blocksWindow+2)
	indexes := make([]uint32, 0, len(b))
	var out stage1.StreamChunkScan
	stage1.ScanStreamChunk(b, indexes, braces, &out)
	if out.PrefixLen != prefixWant {
		t.Fatalf("%s: PrefixLen = %d, want %d", name, out.PrefixLen, prefixWant)
	}
	if blocksWindow == 0 {
		if out.OK {
			t.Fatalf("%s: OK = true with no complete block", name)
		}
		if len(out.Indexes) != 0 || out.PrefixEntries != 0 || out.PrefixBraceCount != 0 {
			t.Fatalf(
				"%s: no-block failure metadata = (%v, %d, %d), want empty",
				name,
				out.Indexes,
				out.PrefixEntries,
				out.PrefixBraceCount,
			)
		}
		return
	}
	wantIndexes, wantMasks, wantOK := streamChunkWindowReference(
		b,
		prefixWant,
		blocksWindow,
	)
	if out.OK != wantOK {
		t.Fatalf("%s: OK = %v, want %v", name, out.OK, wantOK)
	}
	if !wantOK {
		if out.UTF8Err {
			t.Fatalf("%s: UTF8Err = true on failure", name)
		}
		if out.Blocks > blocksWindow {
			t.Fatalf("%s: Blocks = %d, want <= %d", name, out.Blocks, blocksWindow)
		}
		if out.Blocks == 0 {
			if len(out.Indexes) != 0 || out.PrefixEntries != 0 ||
				out.PrefixBraceCount != 0 {
				t.Fatalf(
					"%s: zero-block failure metadata = (%v, %d, %d), want empty",
					name,
					out.Indexes,
					out.PrefixEntries,
					out.PrefixBraceCount,
				)
			}
			return
		}
		failIdx, failMasks, ok := streamChunkWindowReference(
			b,
			prefixWant,
			out.Blocks,
		)
		if !ok {
			t.Fatalf("%s: failure blocks %d do not reference cleanly",
				name, out.Blocks)
		}
		if !slices.Equal(out.Indexes, failIdx) {
			t.Fatalf("%s: failure Indexes = %v, want %v", name, out.Indexes, failIdx)
		}
		if !slices.Equal(braces[:2*out.Blocks], failMasks) {
			t.Fatalf("%s: failure masks = %v, want %v",
				name, braces[:2*out.Blocks], failMasks)
		}
		checkStreamChunkPrefix(t, name, b, prefixWant, failIdx, &out)
		return
	}
	if out.Blocks != blocksWindow {
		t.Fatalf("%s: Blocks = %d, want %d", name, out.Blocks, blocksWindow)
	}
	if !slices.Equal(out.Indexes, wantIndexes) {
		t.Fatalf("%s: Indexes = %v, want %v", name, out.Indexes, wantIndexes)
	}
	if !slices.Equal(braces[:2*blocksWindow], wantMasks) {
		t.Fatalf("%s: masks = %v, want %v", name, braces[:2*blocksWindow], wantMasks)
	}
	checkStreamChunkPrefix(t, name, b, prefixWant, wantIndexes, &out)
	scanned := prefixWant + blocksWindow*stage1.StreamChunkBlockSize
	if wantUTF8Err := !stdutf8.Valid(b[:scanned]); out.UTF8Err != wantUTF8Err {
		t.Fatalf("%s: UTF8Err = %v, want %v", name, out.UTF8Err, wantUTF8Err)
	}
}

func streamChunkPointerMod(data []byte, modulo uintptr) []byte {
	buf := make([]byte, len(data)+64)
	current := uintptr(unsafe.Pointer(&buf[0])) & 63
	shift := int((modulo - current + 64) & 63)
	dst := buf[shift : shift+len(data)]
	copy(dst, data)
	if uintptr(unsafe.Pointer(&dst[0]))&63 != modulo {
		panic("failed to position stream chunk pointer")
	}
	return dst
}

func TestScanStreamChunkPrefixFailureInvariants(t *testing.T) {
	const prefix = 56
	const modulo = 64 - prefix
	checkFailure := func(name string, b []byte, braces []uint64) stage1.StreamChunkScan {
		t.Helper()
		indexes := make([]uint32, 0, len(b))
		var out stage1.StreamChunkScan
		stage1.ScanStreamChunk(b, indexes, braces, &out)
		if out.OK {
			t.Fatalf("%s: OK = true on failure input", name)
		}
		if out.PrefixLen != prefix || out.Blocks != 0 || len(out.Indexes) != 0 ||
			out.PrefixEntries != 0 || out.PrefixBraceCount != 0 || out.UTF8Err {
			t.Fatalf(
				"%s: failure metadata = (prefix=%d blocks=%d idx=%v "+
					"prefixEntries=%d prefixBraces=%d utf8Err=%v)",
				name,
				out.PrefixLen,
				out.Blocks,
				out.Indexes,
				out.PrefixEntries,
				out.PrefixBraceCount,
				out.UTF8Err,
			)
		}
		return out
	}

	prefixControl := bytes.Repeat([]byte(" "), 120)
	prefixControl[5] = 0x01
	checkFailure("prefix control", streamChunkPointerMod(prefixControl, modulo),
		make([]uint64, 2))

	shortBraces := bytes.Repeat([]byte(" "), 120)
	b := streamChunkPointerMod(shortBraces, modulo)
	var out stage1.StreamChunkScan
	allocs := testing.AllocsPerRun(100, func() {
		stage1.ScanStreamChunk(b, nil, make([]uint64, 1), &out)
	})
	if allocs != 0 {
		t.Fatalf("short-braces misaligned failure allocations = %.2f, want 0", allocs)
	}
	checkFailure("short braces", b, make([]uint64, 1))

	firstBlockControl := bytes.Repeat([]byte(" "), 120)
	copy(firstBlockControl, `{"a":`)
	firstBlockControl[60] = 0x01
	checkFailure("first aligned block control",
		streamChunkPointerMod(firstBlockControl, modulo), make([]uint64, 2))

	secondBlockControl := bytes.Repeat([]byte(" "), 184)
	copy(secondBlockControl, `{"a":`)
	copy(secondBlockControl[prefix:], `{"ok":1}`)
	secondBlockControl[prefix+64+5] = 0x01
	b = streamChunkPointerMod(secondBlockControl, modulo)
	braces := make([]uint64, 4)
	indexes := make([]uint32, 0, len(b))
	stage1.ScanStreamChunk(b, indexes, braces, &out)
	if out.OK || out.Blocks != 1 || out.PrefixLen != prefix {
		t.Fatalf("second-block failure: OK=%v Blocks=%d PrefixLen=%d",
			out.OK, out.Blocks, out.PrefixLen)
	}
	wantIdx, wantMasks, ok := streamChunkWindowReference(b, prefix, 1)
	if !ok {
		t.Fatal("second-block failure reference window failed")
	}
	if !slices.Equal(out.Indexes, wantIdx) ||
		!slices.Equal(braces[:2], wantMasks) {
		t.Fatalf("second-block failure indexes/masks = (%v, %v), want (%v, %v)",
			out.Indexes, braces[:2], wantIdx, wantMasks)
	}
	checkStreamChunkPrefix(t, "second-block failure", b, prefix, wantIdx, &out)
}

func alignedStreamChunkBytes(b []byte) []byte {
	buf := make([]byte, len(b)+64)
	offset := int((64 - (uintptr(unsafe.Pointer(&buf[0])) & 63)) & 63)
	copy(buf[offset:], b)
	return buf[offset : offset+len(b)]
}

func TestScanStreamChunkShortAndCapacity(t *testing.T) {
	for _, n := range []int{0, 1, 63} {
		indexes := make([]uint32, 0, 8)
		var out stage1.StreamChunkScan
		stage1.ScanStreamChunk(bytes.Repeat([]byte(" "), n), indexes, make([]uint64, 2), &out)
		if out.OK {
			t.Fatalf("len %d: OK = true, want false", n)
		}
		if len(out.Indexes) != 0 || out.Blocks != 0 {
			t.Fatalf("len %d: result = (%v, %d), want empty", n, out.Indexes, out.Blocks)
		}
	}

	input := bytes.Repeat([]byte(`{"a":1}`+"\n"), 30)
	indexes := make([]uint32, 0, len(input))
	var out stage1.StreamChunkScan
	stage1.ScanStreamChunk(input, indexes, make([]uint64, 3), &out)
	if out.OK {
		t.Fatal("undersized braces capacity: OK = true, want false")
	}
}

func TestScanStreamChunkBlocksAndMasks(t *testing.T) {
	input := []byte(strings.Repeat(`{"a":[1,"x",true]}`, 12) + "\n" + `{"tail":`)
	checkStreamChunk(t, "repeated objects and tail", input)
}

func TestScanStreamChunkEscapesAndBackslashFallback(t *testing.T) {
	tests := []struct {
		name  string
		input []byte
	}{
		{
			name: "escaped quote across block boundary",
			input: []byte(`["` + strings.Repeat("a", 61) + `\"b",1]` +
				strings.Repeat(" ", 80) + `{"k":"v"}`),
		},
		{
			name: "backslash pair across block boundary",
			input: []byte(`["` + strings.Repeat("a", 61) + `\\"` +
				strings.Repeat(" ", 80)),
		},
		{
			name: "odd backslash run ending at block boundary",
			input: append(
				[]byte("\""+strings.Repeat("\\", 63)+"\"\""),
				bytes.Repeat([]byte(" "), 80)...,
			),
		},
		{
			name: "backslash runs inside string",
			input: []byte(`["` + strings.Repeat(`\\`, 40) + `\"` +
				strings.Repeat("x", 40) + `"]`),
		},
		{
			name: "outside backslash forces byte block",
			input: []byte(`\ ` + strings.Repeat(`{"a":"`+`\"`+`"} `, 8) +
				`\` + strings.Repeat(" ", 70) + `[1,2]`),
		},
		{
			name: "scalar spanning block boundary",
			input: append(
				append(bytes.Repeat([]byte(" "), 63), []byte("12345")...),
				bytes.Repeat([]byte(" "), 100)...,
			),
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			checkStreamChunk(t, tt.name, tt.input)
		})
	}
}

func TestScanStreamChunkControlsAndUTF8(t *testing.T) {
	valid := bytes.Repeat([]byte(" \t\n\r"), 32)
	copy(valid, `{"a":1}`)
	checkStreamChunk(t, "whitespace controls allowed", valid)

	outsideControl := bytes.Repeat([]byte(" "), 64)
	outsideControl[20] = 0x01
	checkStreamChunk(t, "outside control", outsideControl)

	insideControl := bytes.Repeat([]byte(" "), 64)
	insideControl[0] = '"'
	insideControl[20] = '\t'
	checkStreamChunk(t, "inside string control", insideControl)

	tailControl := append(bytes.Repeat([]byte(" "), 64), 0x01)
	checkStreamChunk(t, "control in trailing partial block", tailControl)

	validUTF8 := make([]byte, 128)
	copy(validUTF8, `"aaaa`)
	validUTF8[63] = 0xc3
	validUTF8[64] = 0xa9
	validUTF8[65] = '"'
	checkStreamChunk(t, "valid UTF-8 crossing block boundary", validUTF8)

	invalidUTF8 := append([]byte(nil), validUTF8...)
	invalidUTF8[40] = 0x80
	checkStreamChunk(t, "invalid UTF-8 in completed block", invalidUTF8)

	tailInvalid := append(bytes.Repeat([]byte(" "), 64), 0xc0)
	checkStreamChunk(t, "invalid UTF-8 in trailing partial block", tailInvalid)
}

func TestScanStreamChunkRandomDifferential(t *testing.T) {
	rng := rand.New(rand.NewSource(0x5743))
	alphabet := []byte("{}[],:\"\\abcdef0123 \t\n\r\x80\xc3\xa9\xff")
	for trial := range 600 {
		n := rng.Intn(400)
		b := make([]byte, n)
		for i := range b {
			b[i] = alphabet[rng.Intn(len(alphabet))]
		}
		checkStreamChunk(t, "trial "+strconv.Itoa(trial), b)
	}

	controlAlphabet := append(slices.Clone(alphabet), 0x01, 0x1f)
	for trial := range 200 {
		n := rng.Intn(400)
		b := make([]byte, n)
		for i := range b {
			b[i] = controlAlphabet[rng.Intn(len(controlAlphabet))]
		}
		checkStreamChunk(t, "control trial "+strconv.Itoa(trial), b)
	}
}

func TestScanStreamChunkFailureInvariants(t *testing.T) {
	block0 := bytes.Repeat([]byte(" "), stage1.StreamChunkBlockSize)
	copy(block0, `{"a":1}`)
	rawInput := append(
		slices.Clone(block0),
		bytes.Repeat([]byte(" "), stage1.StreamChunkBlockSize)...)
	rawInput[stage1.StreamChunkBlockSize+10] = 0x01
	input := alignedStreamChunkBytes(rawInput)

	braces := []uint64{
		0xaaaa, 0xbbbb,
		0xcccc, 0xdddd,
	}
	var out stage1.StreamChunkScan
	stage1.ScanStreamChunk(input, nil, braces, &out)
	if out.OK {
		t.Fatal("second-block control: OK = true, want false")
	}
	wantIndexes, wantMasks, wantOK := streamChunkReference(block0)
	if !wantOK {
		t.Fatal("first block reference failed")
	}
	if out.Blocks != 1 {
		t.Fatalf("Blocks = %d, want 1", out.Blocks)
	}
	if !slices.Equal(out.Indexes, wantIndexes) {
		t.Fatalf("Indexes = %v, want %v", out.Indexes, wantIndexes)
	}
	if !slices.Equal(braces[:2], wantMasks[:2]) {
		t.Fatalf("first masks = %v, want %v", braces[:2], wantMasks[:2])
	}
	if braces[2] != 0xcccc || braces[3] != 0xdddd {
		t.Fatalf("failed block wrote masks: %v", braces[2:4])
	}
	if out.UTF8Err {
		t.Fatal("UTF8Err = true on failure, want false")
	}

	firstBlockControl := bytes.Repeat([]byte(" "), stage1.StreamChunkBlockSize)
	firstBlockControl[10] = 0x01
	firstBlockControl = alignedStreamChunkBytes(firstBlockControl)
	failureBraces := []uint64{0xeeee, 0xffff, 0x1111, 0x2222}
	stage1.ScanStreamChunk(firstBlockControl, nil, failureBraces, &out)
	if out.OK || out.Blocks != 0 || len(out.Indexes) != 0 {
		t.Fatalf(
			"first-block failure = (OK=%v, Blocks=%d, Indexes=%v), want empty failure",
			out.OK,
			out.Blocks,
			out.Indexes,
		)
	}
	if !slices.Equal(failureBraces, []uint64{0xeeee, 0xffff, 0x1111, 0x2222}) {
		t.Fatalf("failure modified braces: %v", failureBraces)
	}
	if out.UTF8Err {
		t.Fatal("UTF8Err = true on first-block failure, want false")
	}
}

func TestScanStreamChunkReuseAndGrowth(t *testing.T) {
	longInput := alignedStreamChunkBytes([]byte(strings.Repeat(`{"a":[1,"text",true]}`, 40)))
	blocks := len(longInput) / stage1.StreamChunkBlockSize
	longBraces := make([]uint64, 2*blocks)
	scratch := make([]uint32, 1, len(longInput)+8)
	backing := &scratch[0]
	var out stage1.StreamChunkScan

	stage1.ScanStreamChunk(longInput, scratch[:0], longBraces, &out)
	if !out.OK {
		t.Fatal("long scan failed")
	}
	if len(out.Indexes) == 0 || &out.Indexes[0] != backing {
		t.Fatal("scan did not reuse sufficiently sized indexes capacity")
	}
	if cap(out.Indexes) != cap(scratch) {
		t.Fatalf("capacity = %d, want %d", cap(out.Indexes), cap(scratch))
	}
	longIndexes := slices.Clone(out.Indexes)

	shortRaw := bytes.Repeat([]byte(" "), stage1.StreamChunkBlockSize)
	copy(shortRaw, `{"a":1}`)
	shortInput := alignedStreamChunkBytes(shortRaw)
	shortBraces := []uint64{0x1111, 0x2222, 0x3333, 0x4444}
	staleDest := out.Indexes
	stage1.ScanStreamChunk(shortInput, staleDest, shortBraces, &out)
	wantShort, wantShortMasks, wantOK := streamChunkReference(shortInput)
	if !wantOK {
		t.Fatal("short reference failed")
	}
	if !out.OK || out.Blocks != 1 {
		t.Fatalf("short scan = (OK=%v, Blocks=%d), want (true, 1)", out.OK, out.Blocks)
	}
	if !slices.Equal(out.Indexes, wantShort) {
		t.Fatalf("short Indexes = %v, want %v", out.Indexes, wantShort)
	}
	if len(out.Indexes) >= len(longIndexes) {
		t.Fatalf("short Indexes length = %d, want < %d", len(out.Indexes), len(longIndexes))
	}
	if &out.Indexes[0] != backing {
		t.Fatal("short scan did not reuse indexes backing array")
	}
	if !slices.Equal(shortBraces[:2], wantShortMasks) {
		t.Fatalf("short masks = %v, want %v", shortBraces[:2], wantShortMasks)
	}
	if !slices.Equal(shortBraces[2:], []uint64{0x3333, 0x4444}) {
		t.Fatalf("short scan changed extra braces: %v", shortBraces)
	}
	stage1.ScanStreamChunk(shortInput, out.Indexes, shortBraces, &out)
	if !out.OK || !slices.Equal(out.Indexes, wantShort) || &out.Indexes[0] != backing {
		t.Fatal("nonzero-length destination reuse reappeared stale entries")
	}

	var nilOut stage1.StreamChunkScan
	stage1.ScanStreamChunk(longInput, nil, longBraces, &nilOut)
	if !nilOut.OK || !slices.Equal(nilOut.Indexes, longIndexes) {
		t.Fatal("nil indexes destination scan mismatch")
	}
	small := make([]uint32, 0, 1)
	stage1.ScanStreamChunk(longInput, small, longBraces, &nilOut)
	if !nilOut.OK || !slices.Equal(nilOut.Indexes, longIndexes) {
		t.Fatal("growth scan mismatch")
	}
}

var _streamChunkSink stage1.StreamChunkScan

func TestScanStreamChunkAllocations(t *testing.T) {
	input := alignedStreamChunkBytes([]byte(strings.Repeat(`{"a":[1,"text",true]}`, 40)))
	blocks := len(input) / stage1.StreamChunkBlockSize
	indexes := make([]uint32, 0, len(input))
	braces := make([]uint64, 2*blocks)
	var out stage1.StreamChunkScan

	allocs := testing.AllocsPerRun(100, func() {
		stage1.ScanStreamChunk(input, indexes, braces, &out)
		_streamChunkSink = out
	})
	if allocs != 0 {
		t.Fatalf("ScanStreamChunk allocations = %.2f, want 0", allocs)
	}
	if !out.OK {
		t.Fatal("ScanStreamChunk failed on complete input")
	}

	failureRaw := bytes.Repeat([]byte(" "), stage1.StreamChunkBlockSize)
	failureRaw[12] = 0x01
	failureInput := alignedStreamChunkBytes(failureRaw)
	failureBraces := make([]uint64, 2)
	failureAllocs := testing.AllocsPerRun(100, func() {
		stage1.ScanStreamChunk(failureInput, nil, failureBraces, &out)
		_streamChunkSink = out
	})
	if failureAllocs != 0 {
		t.Fatalf("failed ScanStreamChunk allocations = %.2f, want 0", failureAllocs)
	}
}
