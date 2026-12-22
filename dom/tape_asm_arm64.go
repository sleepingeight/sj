//go:build arm64

package dom

// Go-only optimized DOM tape emitter; C++ equivalent is src/generic/stage2/tape_builder.h.

import (
	"encoding/binary"
	"unsafe"

	"github.com/sleepingeight/sj/internal/number"
	sjstrings "github.com/sleepingeight/sj/internal/strings"
)

// asmBuildState is the shared state for asmBuildTape. Field order
// must match the offsets in dom_asm_arm64.s; a test pins them.
type asmBuildState struct {
	bPtr      *byte
	idxPtr    *uint32
	tapePtr   *uint64
	numsPtr   *uint64
	strsPtr   *byte
	stackPtr  *uint64
	floatsPtr *uint64
	escsPtr   *uint64
	termPtr   *byte
	limit     int
	maxDepth  int
	n         int
	pos       int
	tapeLen   int
	numsLen   int
	strsLen   int
	nFloat    int
	nEsc      int
	status    int
	tapeCap   int
	numsCap   int
	strsCap   int
	floatsCap int
	escsCap   int
	stackCap  int
	scratch   int
	scratch2  int
	depth     int
	stackOff  int
	state22   int
	fullLimit int
	firstArr  int
	powBase   uintptr
	base      int
}

// asmSession carries one asm build across chunk calls. The asm
// state struct fields pos/tapeLen/numsLen/strsLen/nFloat/nEsc/
// depth/stackOff/state22 persist between runChunk calls, which is
// what makes chunked (pipelined) emission possible; buffers are
// sized once by newASMSession.
type asmSession struct {
	st       asmBuildState
	tapeFull []uint64
	numsFull []uint64
	strsFull []byte
	stack    []uint64
	escs     []uint64
	ready    bool
	// validN, validCapHint, and validMaxDepth record the largest document
	// shape whose buffer requirements have been verified against the current
	// session buffers.
	validN        int
	validCapHint  int
	validMaxDepth int
}

func (p *Parser) initASMSession(s *asmSession, b []byte, n int, capHint int, base int) {
	tapeNeed := capHint + 2
	numsNeed := n/2 + 1
	strsNeed := 5*(n/3) + 8
	maxDepth := p.MaxNestingDepth()
	stackCap := min(maxDepth, 65536)
	if bound := n/2 + 2; bound < stackCap {
		stackCap = bound
	}
	if stackCap < 1 {
		stackCap = 1
	}
	scratchEntries := min(max(capHint, 1), 4096)
	escLen := 3 * scratchEntries
	if s.ready && cap(p.doc.tape) >= tapeNeed && cap(p.doc.nums) >= numsNeed &&
		cap(p.doc.strs) >= strsNeed && cap(p.asmStack) >= 4*stackCap &&
		cap(p.asmEscs) >= escLen &&
		unsafe.SliceData(p.doc.tape) == unsafe.SliceData(s.tapeFull) &&
		unsafe.SliceData(p.doc.nums) == unsafe.SliceData(s.numsFull) &&
		unsafe.SliceData(p.doc.strs) == unsafe.SliceData(s.strsFull) &&
		unsafe.SliceData(p.asmStack) == unsafe.SliceData(s.stack) &&
		unsafe.SliceData(p.asmEscs) == unsafe.SliceData(s.escs) {
		s.tapeFull = p.doc.tape[:cap(p.doc.tape)]
		s.numsFull = p.doc.nums[:cap(p.doc.nums)]
		s.strsFull = p.doc.strs[:cap(p.doc.strs)]
		s.stack = p.asmStack[:4*stackCap]
		s.escs = p.asmEscs[:cap(p.asmEscs)]
		st := &s.st
		st.bPtr = &b[0]
		st.tapePtr = &s.tapeFull[0]
		st.numsPtr = &s.numsFull[0]
		st.strsPtr = &s.strsFull[0]
		st.stackPtr = &s.stack[0]
		st.escsPtr = &s.escs[0]
		st.tapeCap = cap(s.tapeFull)
		st.numsCap = cap(s.numsFull)
		st.strsCap = cap(s.strsFull)
		st.escsCap = len(s.escs) / 3
		st.maxDepth = maxDepth
		st.n = n
		st.stackCap = stackCap
		st.base = base
		if n > s.validN || capHint > s.validCapHint || maxDepth > s.validMaxDepth {
			s.validN, s.validCapHint, s.validMaxDepth = n, capHint, maxDepth
		}
		return
	}
	tape := p.doc.tape[:0]
	if cap(tape) < capHint+2 {
		tape = make([]uint64, 0, capHint+2)
	}
	nums := p.doc.nums[:0]
	if cap(nums) < numsNeed {
		nums = make([]uint64, 0, numsNeed)
	}
	strs := p.doc.strs[:0]
	if cap(strs) < strsNeed {
		strs = make([]byte, 0, strsNeed)
	}
	stack := p.asmStack
	if cap(stack) < 4*stackCap {
		stack = make([]uint64, 4*stackCap)
	}
	stack = stack[:4*stackCap]
	escs := p.asmEscs
	if cap(escs) < escLen {
		escs = make([]uint64, escLen)
	} else {
		escs = escs[:cap(escs)]
	}
	p.asmEscs, p.asmStack = escs, stack
	s.tapeFull = tape[:cap(tape)]
	s.numsFull = nums[:cap(nums)]
	s.strsFull = strs[:cap(strs)]
	s.stack = stack
	s.escs = escs
	st := &s.st
	st.bPtr = &b[0]
	st.tapePtr = &s.tapeFull[0]
	st.numsPtr = &s.numsFull[0]
	st.strsPtr = &s.strsFull[0]
	st.stackPtr = &s.stack[0]
	st.escsPtr = &s.escs[0]
	st.termPtr = (*byte)(unsafe.Pointer(&number.NumberTerminators[0]))
	st.maxDepth = maxDepth
	st.powBase = uintptr(unsafe.Add(unsafe.Pointer(&number.PowerOfFive128[0]), 342*16))
	st.n = n
	st.tapeCap = cap(s.tapeFull)
	st.numsCap = cap(s.numsFull)
	st.strsCap = cap(s.strsFull)
	st.escsCap = len(s.escs) / 3
	st.stackCap = stackCap
	st.base = base
	s.reset()
	if asmResetsOwnState {
		st.scratch = 0
	} else {
		// scratch records how much tail padding is readable past n.
		switch {
		case len(b) >= n+32:
			st.scratch = 2
		case len(b) >= n+16:
			st.scratch = 1
		default:
			st.scratch = 0
		}
	}
	st.scratch2 = 0
	s.ready = true
	s.validN, s.validCapHint, s.validMaxDepth = n, capHint, maxDepth
}

// runChunk runs the emitter over idx[:limit]; fullLimit is the
// final index count (sentinels excluded) or pipelineInfLimit while
// more chunks may follow. Returns the asm status: 0 done, 1 bail,
// 2 scratch full, 3 suspended at limit.
func (s *asmSession) runChunk(idxBase *uint32, limit int, fullLimit int) int {
	s.st.idxPtr = idxBase
	s.st.limit = limit
	s.st.fullLimit = fullLimit
	asmBuildTape(&s.st)
	return s.st.status
}

func (s *asmSession) reset() {
	s.st.pos, s.st.tapeLen, s.st.numsLen, s.st.strsLen = 0, 0, 0, 0
	s.st.nFloat, s.st.nEsc = 0, 0
	s.st.depth, s.st.stackOff, s.st.state22, s.st.firstArr = 0, 0, 0, 0
	s.st.status = 0
}

func (p *Parser) growSessionScratch(s *asmSession) {
	s.escs = growTriples(s.escs)
	s.st.escsPtr = &s.escs[0]
	s.st.escsCap = len(s.escs) / 3
	p.asmEscs = s.escs
}

// finish decodes escaped strings in place over the raw string arena copies.
// Each string keeps the raw-copy slot size assigned by the emitter, so decoded
// bytes occupy a prefix of that slot and any trailing slot bytes after the NUL
// remain as reserved slack. This layout differs from the dense Go builder arena
// only in unused bytes; tape offsets and decoded values match.
func (s *asmSession) finish(p *Parser, b []byte) (Element, bool, error) {
	tapeRes := s.tapeFull[:s.st.tapeLen]
	numsRes := s.numsFull[:s.st.numsLen]
	strsRes := s.strsFull[:s.st.strsLen]
	escs := s.escs
	eLim := s.st.nEsc * 3
	for e3 := 0; e3 < eLim; e3 += 3 {
		cellIdx := int(escs[e3])
		ts := int(escs[e3+1])
		te := int(escs[e3+2])
		cellOff := int(tapeRes[cellIdx] & tapePayloadMask)
		// The emitter already copied the raw escaped body into the arena.
		// Decode it in place when the escapes are simple or BMP \u runs;
		// otherwise append the general decode and patch the tape cell.
		if cellOff+4 <= len(strsRes) {
			rawLen := int(binary.LittleEndian.Uint32(strsRes[cellOff:]))
			if cellOff+4+rawLen <= len(strsRes) {
				raw := strsRes[cellOff+4 : cellOff+4+rawLen]
				if n, ok := sjstrings.DecodeBodyInPlace(raw); ok {
					binary.LittleEndian.PutUint32(strsRes[cellOff:], uint32(n))
					strsRes[cellOff+4+n] = 0
					continue
				}
				if n, ok := sjstrings.DecodeSimpleEscapesFast(b, ts, te, raw); ok {
					binary.LittleEndian.PutUint32(strsRes[cellOff:], uint32(n))
					strsRes[cellOff+4+n] = 0
					continue
				}
			}
		}
		off := len(strsRes)
		strsRes = append(strsRes, 0, 0, 0, 0)
		var err error
		strsRes, err = sjstrings.UnescapeString(b, ts, te, strsRes)
		if err != nil {
			return Element{}, true, publicError(err)
		}
		l := len(strsRes) - off - 4
		binary.LittleEndian.PutUint32(strsRes[off:], uint32(l))
		strsRes = append(strsRes, 0)
		tapeRes[cellIdx] = tapeRes[cellIdx]&^tapePayloadMask | uint64(off)
	}
	if !p.doc.setStorageReuse(tapeRes, numsRes, strsRes) {
		p.doc.setStorage(tapeRes, numsRes, strsRes)
	}
	return Element{doc: &p.doc, pos: 0}, true, nil
}

// asmResetsOwnState reports whether the arch assembly resets per-document
// emitter counters at entry.
const asmResetsOwnState = true

//go:noescape
func asmBuildTape(s *asmBuildState)

// tryArchTape attempts the ARM64 asm tape emitter for a clean document.
// handled=false means the emitter bailed and the Go builder must redo the
// parse from scratch. Post-pass float/escape errors are returned handled with
// the exact Go-path error, in document order.
func (p *Parser) tryArchTape(b []byte, n int, idx []uint32) (Element, bool, error) {
	if n <= 128 || len(idx) < 3 {
		return Element{}, false, nil
	}
	return p.tryArchTapeRange(b, n, idx, 0, len(idx)-2)
}

// tryArchTapeView runs the emitter over a stream document's shared index
// slice without rebasing it; base is subtracted from each index load.
func (p *Parser) tryArchTapeView(
	b []byte,
	n int,
	idx []uint32,
	base uint32,
) (Element, bool, error) {
	return p.tryArchTapeRange(b, n, idx, base, len(idx))
}

func (p *Parser) tryArchTapeRange(
	b []byte,
	n int,
	idx []uint32,
	base uint32,
	limit int,
) (Element, bool, error) {
	if limit < 1 {
		return Element{}, false, nil
	}
	s := &p.asmSess
	p.initASMSession(s, b, n, limit+2, int(base))
	idxBase := &idx[0]
	for attempt := range 8 {
		status := s.runChunk(idxBase, limit, limit)
		if status == 1 || status == 3 {
			return Element{}, false, nil
		}
		if status == 2 {
			if attempt == 7 {
				return Element{}, false, nil
			}
			p.growSessionScratch(s)
			s.reset()
			continue
		}
		if s.st.nEsc == 0 {
			tapeRes := s.tapeFull[:s.st.tapeLen]
			numsRes := s.numsFull[:s.st.numsLen]
			strsRes := s.strsFull[:s.st.strsLen]
			if !p.doc.setStorageReuse(tapeRes, numsRes, strsRes) {
				p.doc.setStorage(tapeRes, numsRes, strsRes)
			}
			return Element{doc: &p.doc, pos: 0}, true, nil
		}
		return s.finish(p, b)
	}
	return Element{}, false, nil
}

func growTriples(s []uint64) []uint64 {
	n := make([]uint64, len(s)*2)
	copy(n, s)
	return n
}
