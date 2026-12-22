//go:build amd64

package stage1_test

import (
	"bytes"
	"runtime"
	"slices"
	"testing"
	"unsafe"

	"github.com/sleepingeight/sj/internal/simd"
	"github.com/sleepingeight/sj/internal/stage1"
)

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
	if runtime.GOARCH == "amd64" && simd.CurrentX86Tier() == simd.X86TierFallback {
		t.Skip("x86 fallback tier uses the portable stream scanner")
	}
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
