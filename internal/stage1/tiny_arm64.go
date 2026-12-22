//go:build arm64

package stage1

import (
	"math/bits"

	"github.com/sleepingeight/sj/internal/sjerr"
)

//go:noescape
func scanTinyBlock64ARM(
	src *byte,
	n uintptr,
	dst *uint32,
	state, base uintptr,
) (written, flags, ok uintptr)

//go:noescape
func scanTinyBlock32ARM(
	src *byte,
	n uintptr,
	dst *uint32,
	state uintptr,
) (written, flags, ok uintptr)

func archScanTinyBlock(
	b []byte,
	n int,
	dst []uint32,
	state int,
	base uint32,
) (int, int, bool) {
	if n <= 0 || n > 64 || len(dst) < n+10 {
		return 0, 0, false
	}
	if base == 0 && n <= 32 {
		if len(b) < 32 {
			return 0, 0, false
		}
		w, f, ok := scanTinyBlock32ARM(
			&b[0],
			uintptr(n),
			&dst[0],
			uintptr(state),
		)
		return int(w), int(f), ok != 0
	}
	if len(b) < 64 {
		return 0, 0, false
	}
	w, f, ok := scanTinyBlock64ARM(
		&b[0],
		uintptr(n),
		&dst[0],
		uintptr(state),
		uintptr(base),
	)
	return int(w), int(f), ok != 0
}

var tinyEmitPos0 = makeTinyEmitPos(0)
var tinyEmitPos8 = makeTinyEmitPos(8)
var tinyEmitPos16 = makeTinyEmitPos(16)
var tinyEmitPos24 = makeTinyEmitPos(24)

var tinyEmitCount = func() (t [256]uint8) {
	for m := range 256 {
		t[m] = uint8(bits.OnesCount8(uint8(m)))
	}
	return
}()

// The ARM64 tiny scanners address these symbols directly from assembly.
var (
	_ = tinyEmitPos0
	_ = tinyEmitPos8
	_ = tinyEmitPos16
	_ = tinyEmitPos24
	_ = tinyEmitCount
	_ = makeTinyEmitPos
)

func makeTinyEmitPos(base uint32) (t [256][8]uint32) {
	for m := range 256 {
		k := 0
		for i := range 8 {
			if m&(1<<uint(i)) != 0 {
				t[m][k] = base + uint32(i)
				k++
			}
		}
	}
	return
}

func tryTinyIndexes(
	b []byte,
	n int,
	indexes []uint32,
) (idx []uint32, saw, handled bool, err error) {
	if n <= 0 || n > 128 || (b[0] != '{' && b[0] != '[') || cap(indexes) < n+10 {
		return nil, false, false, nil
	}
	work := indexes[:n+10]
	var written, flags int
	var ok bool
	if n > 64 {
		written, flags, ok = archScanTinyBlock(b, 64, work, 0, 0)
		if !ok {
			return nil, false, false, nil
		}
		var w2, f2 int
		w2, f2, ok = archScanTinyBlock(b[64:], n-64, work[written:], flags, 64)
		written += w2
		flags = f2
	} else {
		written, flags, ok = archScanTinyBlock(b, n, work, 0, 0)
	}
	if !ok || written == 0 {
		return nil, false, false, nil
	}
	idx = work[:written]
	if flags&1 != 0 {
		return idx, false, true, sjerr.At(sjerr.CodeUnclosedString, int64(n))
	}
	idx = append(idx, uint32(n), uint32(n))
	return idx, false, true, nil
}
