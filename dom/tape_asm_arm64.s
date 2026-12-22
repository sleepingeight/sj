#include "textflag.h"

// DOM tape emitter for clean documents. Mirrors the Go builder's
// tape format for the cases it covers; anything irregular bails
// with status 1 and the Go builder redoes the parse with exact
// error behavior. Floats and escaped strings are recorded for a
// Go post-pass. Status 2 requests larger float/escape scratch.
//
// func asmBuildTape(s *asmBuildState)
// Registers: R0 state, R1 pos, R2 tapeLen, R3 numsLen, R4 strsLen,
// R7 depth, R8 stack byte offset, R9 frame temp, R10 idxPtr,
// R11 bPtr, R12 tapePtr, R13 numsPtr, R14 strsPtr, R15 stackPtr,
// R19 limit, R21 n, R23 tokStart, R24 c, R25-R27 temps.
// R5/R6/R16/R17/R20/R22 are scratch in hot paths; float/escape
// counters and pointers live in the state struct and are loaded
// only on those rare records.
// Frames are 32 bytes at R15+R8: +0 kind, +8 at, +16 count, +24 afterComma.

#define ST_BPTR      0
#define ST_IDXPTR    8
#define ST_TAPEPTR   16
#define ST_NUMSPTR   24
#define ST_STRSPTR   32
#define ST_STACKPTR  40
#define ST_FLOATPTR  48
#define ST_ESCPTR    56
#define ST_TERMPTR   64
#define ST_LIMIT     72
#define ST_MAXDEPTH  80
#define ST_N         88
#define ST_POS       96
#define ST_TAPELEN   104
#define ST_NUMSLEN   112
#define ST_STRSLEN   120
#define ST_NFLOAT    128
#define ST_NESC      136
#define ST_STATUS    144
#define ST_TAPECAP   152
#define ST_NUMSCAP   160
#define ST_STRSCAP   168
#define ST_FLOATCAP  176
#define ST_ESCCAP    184
#define ST_STACKCAP  192
#define ST_SCRATCH   200
#define ST_SCRATCH2  208
#define ST_DEPTH     216
#define ST_STACKOFF  224
#define ST_STATE22   232
#define ST_FULLLIMIT 240
#define ST_FIRSTARR  248
#define ST_POWBASE   256
#define ST_BASE      264

TEXT ·asmBuildTape(SB), NOSPLIT, $0-8
	MOVD s+0(FP), R0
	MOVD ST_BPTR(R0), R11
	MOVD ST_IDXPTR(R0), R10
	MOVD ST_TAPEPTR(R0), R12
	MOVD ST_NUMSPTR(R0), R13
	MOVD ST_STRSPTR(R0), R14
	MOVD ST_STACKPTR(R0), R8
	MOVD ST_LIMIT(R0), R19
	MOVD ST_N(R0), R21
	MOVD $0, R1
	MOVD $0, R2
	MOVD $0, R3
	MOVD $0, R4
	MOVD $0, R7
	MOVD ZR, ST_NESC(R0)
	MOVD $·emitterConsts(SB), R22
	MOVD $0x0600000000000000, R6
	VMOVI $92, V0.B16

	CMP R19, R1
	BHS asmBail
	MOVW (R10)(R1<<2), R23
	MOVD ST_BASE(R0), R5
	SUB R5, R23, R23
	MOVBU (R11)(R23), R24
asmDispatch:
	CMP $'"', R24
	BEQ asmStringVal
	SUB $48, R24, R27
	CMP $9, R27
	BLS asmNumber
	CMP $'[', R24
	BEQ asmArrStart
	CMP $'{', R24
	BEQ asmObjStart
	CMP $'t', R24
	BEQ asmAtom
	CMP $'f', R24
	BEQ asmAtom
	CMP $'n', R24
	BEQ asmAtom
	CMP $'-', R24
	BEQ asmNumber
	B asmBail


asmObjStart:
	MOVD ST_STACKCAP(R0), R9
	CMP R9, R7
	BHS asmBail
	CBZ R7, asmObjStartMarkDone
	MOVD $1, R9
	MOVD R9, -8(R8)
asmObjStartMarkDone:
	MOVD $0x0800000000000000, R25
	MOVD R25, (R12)(R2<<3)
	MOVD R2, R26
	ADD $1, R2, R2
	MOVD R8, R9
	MOVD $123, R25
	MOVB R25, (R9)
	MOVD R26, 8(R9)
	MOVD $0, R25
	MOVD R25, 16(R9)
	ADD $32, R8, R8
	ADD $1, R7, R7
	ADD $1, R1, R1
	B asmKeyEntry

asmArrStart:
	MOVD ST_STACKCAP(R0), R9
	CMP R9, R7
	BHS asmBail
	CBZ R7, asmArrStartMarkDone
	MOVD $1, R9
	MOVD R9, -8(R8)
asmArrStartMarkDone:
	MOVD $0x0700000000000000, R25
	MOVD R25, (R12)(R2<<3)
	MOVD R2, R26
	ADD $1, R2, R2
	MOVD R8, R9
	MOVD $91, R25
	MOVB R25, (R9)
	MOVD R26, 8(R9)
	MOVD $0, R25
	MOVD R25, 16(R9)
	MOVD R25, 24(R9)
	ADD $32, R8, R8
	ADD $1, R7, R7
	ADD $1, R1, R1
	CMP R19, R1
	BHS asmBail
	MOVW (R10)(R1<<2), R23
	MOVD ST_BASE(R0), R5
	SUB R5, R23, R23
	MOVBU (R11)(R23), R24
	CMP $']', R24
	BNE asmDispatch
	ADD $1, R1, R1
	B asmCloseArrFirst


asmStringVal:
	MOVD R23, R5
	ADD $1, R5, R5
	ADD R11, R5, R26
	MOVD R1, R27
	ADD $1, R27, R27
	MOVW (R10)(R27<<2), R9
	MOVD ST_BASE(R0), R27
	SUB R27, R9, R9
	SUB R5, R9, R27
	MOVW R27, (R14)(R4)
	MOVD R4, R25
	ADD R4, R14, R5
	ADD $4, R5, R5
	MOVD R27, R9
	CMP $1, R9
	BNE asmStrShortNotOneV
	MOVBU (R26), R20
	MOVB R20, (R5)
	CMP $92, R20
	CSET EQ, R24
	ADD $1, R5, R5
	MOVB $0, (R5)
	B asmStrCellV
asmStrShortNotOneV:
	CMP $8, R9
	BHI asmStrShort16V
	ADD $8, R26, R20
	ADD R11, R21, R27
	CMP R27, R20
	BHI asmStrShortSlowV
	MOVD (R26), R20
	MOVD R20, (R5)
	MOVD 232(R22), R27
	EOR R27, R20, R20
	MOVD 240(R22), R27
	SUB R27, R20, R27
	MVN R20, R17
	AND R17, R27, R27
	MOVD 16(R22), R17
	AND R17, R27, R27
	MOVD R27, R24
	ADD R5, R9, R5
	MOVB $0, (R5)
	B asmStrCellV
asmStrShort16V:
	CMP $16, R9
	BHS asmStrLongV
	ADD $16, R26, R20
	ADD R11, R21, R27
	CMP R27, R20
	BHI asmStrShortSlowV
	VLD1 (R26), [V10.B16]
	VST1 [V10.B16], (R5)
	VCMEQ V0.B16, V10.B16, V11.B16
	ADD R5, R9, R5
	VADDV V11.B16, V12
	VMOV V12.D[0], R24
	MOVB $0, (R5)
	B asmStrCellV
asmStrShortSlowV:
	VMOVI $0, V12.B16
	MOVD $0, R24
	B asmStrTailV
asmStrLongV:
	CMP $32, R9
	BLO asmStrMedV
	VMOVI $0, V12.B16
	MOVD $0, R24
	CMP $64, R9
	BLO asmStrChunkLoopV
asmStrLoop64V:
	VLD1.P 64(R26), [V3.B16, V4.B16, V5.B16, V6.B16]
	VST1.P [V3.B16, V4.B16, V5.B16, V6.B16], 64(R5)
	VCMEQ V0.B16, V3.B16, V11.B16
	VORR V12.B16, V11.B16, V12.B16
	VCMEQ V0.B16, V4.B16, V11.B16
	VORR V12.B16, V11.B16, V12.B16
	VCMEQ V0.B16, V5.B16, V11.B16
	VORR V12.B16, V11.B16, V12.B16
	VCMEQ V0.B16, V6.B16, V11.B16
	VORR V12.B16, V11.B16, V12.B16
	SUB $64, R9, R9
	CMP $64, R9
	BHS asmStrLoop64V
asmStrChunkLoopV:
	CMP $16, R9
	BHI asmStrChunkV
	MOVD R26, R27
	ADD R9, R27, R27
	SUB $16, R27, R27
	VLD1 (R27), [V10.B16]
	MOVD R5, R27
	ADD R9, R27, R27
	SUB $16, R27, R27
	VST1 [V10.B16], (R27)
	VCMEQ V0.B16, V10.B16, V11.B16
	VORR V12.B16, V11.B16, V12.B16
	ADD R5, R9, R5
	B asmStrDoneV
asmStrChunkV:
	VLD1 (R26), [V10.B16]
	VST1 [V10.B16], (R5)
	VCMEQ V0.B16, V10.B16, V11.B16
	VORR V12.B16, V11.B16, V12.B16
	ADD $16, R26, R26
	ADD $16, R5, R5
	SUB $16, R9, R9
	B asmStrChunkLoopV
asmStrMedV:
	CMP $16, R9
	BNE asmStrMed17to31V
	VLD1 (R26), [V10.B16]
	VST1 [V10.B16], (R5)
	VCMEQ V0.B16, V10.B16, V12.B16
	MOVD $0, R24
	ADD R9, R5, R5
	B asmStrDoneV
asmStrMed17to31V:
	VLD1 (R26), [V10.B16]
	MOVD R26, R27
	ADD R9, R27, R27
	SUB $16, R27, R27
	VLD1 (R27), [V11.B16]
	VST1 [V10.B16], (R5)
	MOVD R5, R27
	ADD R9, R27, R27
	SUB $16, R27, R27
	VST1 [V11.B16], (R27)
	VCMEQ V0.B16, V10.B16, V12.B16
	VCMEQ V0.B16, V11.B16, V11.B16
	VORR V11.B16, V12.B16, V12.B16
	MOVD $0, R24
	ADD R5, R9, R5
	B asmStrDoneV
asmStrTailV:
	CBZ R9, asmStrDoneV
	VMOVI $1, V13.B16
	VMOVI $128, V14.B16
	MOVD R9, ST_SCRATCH2(R0)
	CMP $8, R9
	BLO asmStrTailSmallV
	MOVD (R26), R27
	MOVD R27, (R5)
	VMOV V0.D[0], R16
	EOR R16, R27, R16
	MVN R16, R9
	VMOV V13.D[0], R27
	SUB R27, R16, R16
	AND R9, R16, R16
	VMOV V14.D[0], R9
	AND R9, R16, R16
	ORR R16, R24, R24
	MOVD ST_SCRATCH2(R0), R9
	ADD R26, R9, R16
	MOVD -8(R16), R27
	ADD R5, R9, R16
	MOVD R27, -8(R16)
	VMOV V0.D[0], R16
	EOR R16, R27, R16
	MVN R16, R9
	VMOV V13.D[0], R27
	SUB R27, R16, R16
	AND R9, R16, R16
	VMOV V14.D[0], R9
	AND R9, R16, R16
	ORR R16, R24, R24
	MOVD ST_SCRATCH2(R0), R9
	ADD R5, R9, R5
	B asmStrDoneV
asmStrTailSmallV:
	CMP $4, R9
	BLO asmStrBytesV
	BNE asmStrTail5to7V
	MOVW (R26), R27
	MOVW R27, (R5)
	VMOV V0.D[0], R16
	EOR R16, R27, R16
	MOVD $0xffffffff, R27
	AND R27, R16, R16
	MVN R16, R9
	VMOV V13.D[0], R27
	SUB R27, R16, R16
	AND R9, R16, R16
	MOVD $0x80808080, R9
	AND R9, R16, R16
	ORR R16, R24, R24
	ADD $4, R5, R5
	B asmStrDoneV
asmStrTail5to7V:
	MOVW (R26), R27
	MOVW R27, (R5)
	VMOV V0.D[0], R16
	EOR R16, R27, R16
	MOVD $0xffffffff, R27
	AND R27, R16, R16
	MVN R16, R9
	VMOV V13.D[0], R27
	SUB R27, R16, R16
	AND R9, R16, R16
	MOVD $0x80808080, R9
	AND R9, R16, R16
	ORR R16, R24, R24
	MOVD ST_SCRATCH2(R0), R9
	ADD R26, R9, R16
	MOVW -4(R16), R27
	ADD R5, R9, R16
	MOVW R27, -4(R16)
	VMOV V0.D[0], R16
	EOR R16, R27, R16
	MOVD $0xffffffff, R27
	AND R27, R16, R16
	MVN R16, R9
	VMOV V13.D[0], R27
	SUB R27, R16, R16
	AND R9, R16, R16
	MOVD $0x80808080, R9
	AND R9, R16, R16
	ORR R16, R24, R24
	MOVD ST_SCRATCH2(R0), R9
	ADD R5, R9, R5
	B asmStrDoneV
asmStrBytesV:
	CBZ R9, asmStrDoneV
	MOVBU (R26), R27
	MOVB R27, (R5)
	CMP $92, R27
	BNE asmStrTailNextV
	MOVD $1, R24
asmStrTailNextV:
	ADD $1, R26, R26
	ADD $1, R5, R5
	SUB $1, R9, R9
	B asmStrBytesV
asmStrDoneV:
	MOVB $0, (R5)
	VMOV V12.D[0], R26
	VMOV V12.D[1], R9
	ORR R9, R26, R26
	ORR R24, R26, R24
asmStrCellV:
	MOVD R6, R26
	ORR R25, R26, R26
	MOVD R26, (R12)(R2<<3)
	MOVD R2, R25
	ADD $1, R2, R2
	SUB R14, R5, R4
	ADD $1, R4, R4
	ADD $2, R1, R1
	CBZ R24, asmValDone
	// record escape: (cellIdx=R25, tokStart=R23, tokEnd=idx[pos-1]+1)
	MOVD ST_NESC(R0), R20
	MOVD ST_ESCCAP(R0), R9
	CMP R9, R20
	BHS asmStatus2
	MOVD R20, R9
	LSL $1, R9, R9
	ADD R20, R9, R9
	LSL $3, R9, R9
	MOVD ST_ESCPTR(R0), R17
	ADD R17, R9, R9
	MOVD R25, (R9)
	MOVD R23, 8(R9)
	MOVD R1, R26
	SUB $1, R26, R26
	MOVW (R10)(R26<<2), R26
	MOVD ST_BASE(R0), R27
	SUB R27, R26, R26
	ADD $1, R26, R26
	MOVD R26, 16(R9)
	ADD $1, R20, R20
	MOVD R20, ST_NESC(R0)
asmValDone:
	CBZ R7, asmRootDone
	SUB $32, R8, R9
	MOVD 16(R9), R26
	ADD $1, R26, R26
	MOVD R26, 16(R9)
	// fall through: R9 = parent frame pointer
asmAfterValue:
	CMP R19, R1
	BHS asmBail
	MOVBU (R9), R25
	MOVW (R10)(R1<<2), R23
	MOVD ST_BASE(R0), R5
	SUB R5, R23, R23
	MOVBU (R11)(R23), R24
	CMP $'{', R25
	BNE asmAfterArr
	ADD $1, R1, R26
	MOVW (R10)(R26<<2), R20
	SUB R5, R20, R20
	MOVBU (R11)(R20), R27
	CMP $'}', R24
	BEQ asmCloseObjAfter
	CMP $',', R24
	BNE asmBail
	ADD $1, R1, R1
	CMP R19, R1
	BHS asmBail
	MOVD R20, R23
	MOVD R27, R24
	B asmKeyCheck
asmAfterArr:
	// Prefetch the next structural index and byte; the array
	// separator is a comma in the common case.
	ADD $1, R1, R26
	MOVW (R10)(R26<<2), R20
	SUB R5, R20, R20
	MOVBU (R11)(R20), R27
	CMP $']', R24
	BEQ asmCloseArrAfter
	CMP $',', R24
	BNE asmBail
	ADD $1, R1, R1
	CMP R19, R1
	BHS asmBail
	MOVD R20, R23
	MOVD R27, R24
	B asmDispatch
asmRootDone:
	CMP R19, R1
	BNE asmBail
	B asmDone

asmAtom:
	// Only the token bytes need to be loaded; requiring a full 8-byte
	// word would bail on atoms near the end of short documents.
	ADD $4, R23, R26
	CMP R21, R26
	BHI asmBail
	MOVW (R11)(R23), R9
	CMP $'t', R24
	BNE asmAtomF
	MOVD $0x65757274, R25
	CMP R25, R9
	BNE asmBail
	MOVD $0x0200000000000000, R25
	MOVD $4, R26
	B asmAtomTrail
asmAtomF:
	CMP $'f', R24
	BNE asmAtomN
	ADD $5, R23, R27
	CMP R21, R27
	BHI asmBail
	MOVD $0x736c6166, R25
	CMP R25, R9
	BNE asmBail
	ADD $4, R23, R27
	MOVBU (R11)(R27), R9
	CMP $'e', R9
	BNE asmBail
	MOVD $0x0100000000000000, R25
	MOVD $5, R26
	B asmAtomTrail
asmAtomN:
	MOVD $0x6c6c756e, R25
	CMP R25, R9
	BNE asmBail
	MOVD $0, R25
	MOVD $4, R26
asmAtomTrail:
	ADD R23, R26, R26
	CMP R21, R26
	BHS asmAtomEmit
	MOVBU (R11)(R26), R24
	CMP $' ', R24
	BEQ asmAtomEmit
	CMP $9, R24
	BEQ asmAtomEmit
	CMP $10, R24
	BEQ asmAtomEmit
	CMP $13, R24
	BEQ asmAtomEmit
	CMP $'[', R24
	BEQ asmAtomEmit
	CMP $']', R24
	BEQ asmAtomEmit
	CMP $'{', R24
	BEQ asmAtomEmit
	CMP $'}', R24
	BEQ asmAtomEmit
	CMP $',', R24
	BEQ asmAtomEmit
	CMP $':', R24
	BEQ asmAtomEmit
	B asmBail
asmAtomEmit:
	MOVD R25, (R12)(R2<<3)
	ADD $1, R2, R2
	ADD $1, R1, R1
	B asmValDone


	asmNumber:
	MOVD R1, R20
	ADD $1, R20, R20
	MOVW (R10)(R20<<2), R15
	MOVD ST_BASE(R0), R27
	SUB R27, R15, R15
	MOVD R23, R26
	MOVD $0, R9
	MOVBU (R26)(R11), R27
	CMP $'-', R27
	BNE asmNumInt
	MOVD $1, R9
	ADD $1, R26, R26
asmNumInt:
	CMP R21, R26
	BHS asmBail
	MOVBU (R11)(R26), R27
	CMP $'0', R27
	BEQ asmNumZero
	// Scalar prefix handles short integer parts and float integer parts
	// without SWAR setup; long runs switch to 8/4-digit chunks.
	SUB $'0', R27, R24
	CMP $9, R24
	BHI asmBail
	MOVD R24, R25
	ADD $1, R26, R26
	CMP R15, R26
	BHS asmNumAfterInt
	MOVBU (R11)(R26), R27
	SUB $'0', R27, R24
	CMP $9, R24
	BHI asmNumAfterIntLoaded
	ADD R25<<2, R25, R25
	ADD R25, R25, R25
	ADD R24, R25, R25
	ADD $1, R26, R26
	CMP R15, R26
	BHS asmNumAfterInt
	MOVBU (R11)(R26), R27
	SUB $'0', R27, R24
	CMP $9, R24
	BHI asmNumAfterIntLoaded
	ADD R25<<2, R25, R25
	ADD R25, R25, R25
	ADD R24, R25, R25
	ADD $1, R26, R26
	CMP R15, R26
	BHS asmNumAfterInt
	MOVBU (R11)(R26), R27
	SUB $'0', R27, R24
	CMP $9, R24
	BHI asmNumAfterIntLoaded
	ADD R25<<2, R25, R25
	ADD R25, R25, R25
	ADD R24, R25, R25
	ADD $1, R26, R26
	CMP R15, R26
	BHS asmNumAfterInt
	MOVBU (R11)(R26), R27
	SUB $'0', R27, R24
	CMP $9, R24
	BHI asmNumAfterIntLoaded
	// At least five integer digits: use SWAR chunks.
asmNumLong:
	CMP R15, R26
	BHS asmNumAfterInt
	ADD $8, R26, R24
	CMP R24, R15
	BHI asmNumLong4
	MOVD (R11)(R26), R27
	MOVD 0(R22), R20
	SUB R20, R27, R24
	MOVD 8(R22), R20
	ADD R20, R27, R27
	ORR R24, R27, R27
	MOVD 16(R22), R20
	AND R20, R27, R27
	CBNZ R27, asmNumLong4
	// parse8swar(R24) -> R27, parallel multiply form
	LSR $8, R24, R20
	ADD R24<<2, R24, R27
	ADD R27, R27, R27
	ADD R20, R27, R27
	MOVD 128(R22), R20
	AND R20, R27, R24
	LSR $16, R27, R27
	AND R20, R27, R27
	MOVD 136(R22), R20
	MUL R20, R24, R24
	MOVD 144(R22), R20
	MUL R20, R27, R27
	ADD R27, R24, R24
	LSR $32, R24, R27
	MOVD $184467440736, R20
	CMP R20, R25
	BHI asmBail
	MOVD $100000000, R20
	MUL R20, R25, R25
	ADD R27, R25, R25
	ADD $8, R26, R26
	B asmNumLong
asmNumLong4:
	ADD $4, R26, R24
	CMP R24, R15
	BLO asmNumDigit
	MOVW (R11)(R26), R27
	MOVD 0(R22), R20
	SUB R20, R27, R24
	MOVD 104(R22), R20
	ADD R20, R27, R27
	ORR R27, R24, R27
	MOVD 16(R22), R20
	AND R20, R27, R27
	CBNZ R27, asmNumDigit
	MOVD 48(R22), R20
	MUL R20, R24, R27
	LSR $8, R27, R27
	MOVD 32(R22), R20
	AND R20, R27, R27
	MOVD 56(R22), R20
	MUL R20, R27, R27
	LSR $16, R27, R27
	AND $0xffff, R27, R27
	MOVD $1844674407370955, R20
	CMP R20, R25
	BHI asmBail
	MOVD $10000, R20
	MUL R20, R25, R25
	ADD R27, R25, R25
	ADD $4, R26, R26
	B asmNumLong
asmNumDigit:
	CMP R15, R26
	BHS asmNumAfterInt
	MOVBU (R11)(R26), R27
	SUB $'0', R27, R27
	CMP $9, R27
	BHI asmNumAfterInt
	MOVD $1844674407370955160, R20
	CMP R20, R25
	BHI asmBail
	ADD R25<<2, R25, R25
	ADD R25, R25, R25
	ADD R27, R25, R25
	ADD $1, R26, R26
	B asmNumDigit
asmNumZero:
	MOVD $0, R25
	ADD $1, R26, R26
asmNumAfterInt:
	CMP R15, R26
	BHS asmNumIntDone
	MOVBU (R26)(R11), R27
asmNumAfterIntLoaded:
	CMP $'.', R27
	BEQ asmFloat
	CMP $'e', R27
	BEQ asmFloat
	CMP $'E', R27
	BEQ asmFloat
	MOVD ST_TERMPTR(R0), R24
	MOVBU (R24)(R27), R27
	CBZ R27, asmBail
	B asmNumEmitInt
asmNumIntDone:
	// terminator check at R26
	CMP R15, R26
	BHS asmNumEmitInt
	MOVBU (R26)(R11), R27
	MOVD ST_TERMPTR(R0), R24
	MOVBU (R24)(R27), R27
	CBZ R27, asmBail
asmNumEmitInt:
	// R9 = neg flag (still live), R25 = mag
	CBZ R9, asmNumPos
	MOVD $0x8000000000000000, R26
	CMP R26, R25
	BHI asmBail
	NEG R25, R27
	MOVD $0x0300000000000000, R26
	B asmNumStore
asmNumPos:
	MOVD R25, R27
	MOVD $0x7fffffffffffffff, R26
	CMP R26, R25
	BLS asmNumTagInt
	MOVD $0x0400000000000000, R26
	B asmNumStore
asmNumTagInt:
	MOVD $0x0300000000000000, R26
asmNumStore:
	MOVD R27, (R13)(R3<<3)
	ORR R3, R26, R26
	MOVD R26, (R12)(R2<<3)
	ADD $1, R3, R3
	ADD $1, R2, R2
	ADD $1, R1, R1
	B asmValDone

asmFloat:
	MOVD ST_POWBASE(R0), R16
	VMOV R16, V18.D[0]
	MOVD $·pow10Exact(SB), R16
	VMOV R16, V19.D[0]
	MOVD R25, R5                 // w = integer magnitude
	CMP $0, R5
	BNE asmFloatNonZero
	CMP $'.', R27
	BNE asmFloatZeroInt
	// Fast path for 0.<1..8 digits> with a JSON terminator after the
	// fraction. Near the end of input or for other shapes, fall back
	// to the general path without consuming the token.
	ADD $1, R26, R24             // fraction start
	ADD $8, R24, R20
	CMP R21, R20
	BHI asmFloatZeroInt
	MOVBU (R11)(R24), R20
	SUB $'0', R20, R20
	CMP $9, R20
	BHI asmFloatZeroInt
	MOVD (R11)(R24), R16
	MOVD 0(R22), R20
	SUB R20, R16, R17
	MOVD 8(R22), R20
	ADD R20, R16, R20
	ORR R20, R17, R17
	MOVD 16(R22), R20
	AND R20, R17, R17
	RBIT R17, R20
	CLZ R20, R20
	LSR $3, R20, R20             // fraction digit count 1..8
	CBZ R20, asmFloatZeroInt
	CMP $8, R20
	BNE asmFloatZeroCntOK
	ADD $8, R24, R17
	CMP R21, R17
	BHS asmFloatZeroCntOK
	MOVBU (R11)(R17), R17
	SUB $'0', R17, R17
	CMP $9, R17
	BLS asmFloatZeroInt
asmFloatZeroCntOK:
	MOVD R20, R23                // k digits
	ADD R24, R20, R17            // token end candidate
	CMP R21, R17
	BHS asmFloatZeroTermOK
	MOVBU (R11)(R17), R17
	MOVD ST_TERMPTR(R0), R20
	MOVBU (R20)(R17), R17
	CBZ R17, asmFloatZeroInt
asmFloatZeroTermOK:
	NEG R23, R20
	LSL $3, R20, R20
	LSL R20, R16, R16
	MOVD 24(R22), R20
	AND R20, R16, R16
	// parse8swar(R16) -> R25, parallel multiply form
	LSR $8, R16, R20
	ADD R16<<2, R16, R27
	ADD R27, R27, R27
	ADD R20, R27, R27
	MOVD 128(R22), R20
	AND R20, R27, R16
	LSR $16, R27, R27
	AND R20, R27, R27
	MOVD 136(R22), R20
	MUL R20, R16, R16
	MOVD 144(R22), R20
	MUL R20, R27, R27
	ADD R27, R16, R16
	LSR $32, R16, R25
	UCVTFD R25, F6
	VMOV V19.D[0], R20
	MOVD (R20)(R23<<3), R16
	FMOVD R16, F7
	FDIVD F7, F6, F6
	FMOVD F6, R24
	B asmElSign
asmFloatNonZero:
	// intLen = cursor - (tokStart + neg); >19 digits falls back to Go.
	MOVD R23, R24
	ADD R9, R24, R24
	SUB R24, R26, R6             // nsig = intLen
	CMP $19, R6
	BHI asmBail
	B asmFloatHaveNsig
asmFloatZeroInt:
	MOVD $0, R6                  // integer part "0": leading zero, nsig 0
asmFloatHaveNsig:
	MOVD $0, R17                 // fracDigits
	ADD $160, R22, R16           // pow10 table base in emitterConsts
	CMP $'.', R27
	BNE asmFloatExpDone
	ADD $1, R26, R26
	CMP R15, R26
	BHS asmBail
	MOVBU (R11)(R26), R24
	CMP $'0', R24
	BLO asmBail
	CMP $'9', R24
	BHI asmBail
asmFloatFracLoop:
	// Eight-digit fraction chunk fast path: when at least eight bytes
	// remain to the token end and the next eight are all digits, the
	// count and variable shift are known.
	ADD $8, R26, R20
	CMP R20, R15
	BLO asmFracVariable
	CMP $11, R6
	BHI asmFracVariable
	MOVD (R11)(R26), R24
	MOVD 0(R22), R20
	SUB R20, R24, R20
	MOVD 8(R22), R25
	ADD R25, R24, R24
	ORR R20, R24, R24
	MOVD 16(R22), R25
	AND R25, R24, R24
	CBNZ R24, asmFracVariable
	// parse8swar(R20) -> R27, parallel multiply form
	LSR $8, R20, R24
	ADD R20<<2, R20, R27
	ADD R27, R27, R27
	ADD R24, R27, R27
	MOVD 128(R22), R24
	AND R24, R27, R20
	LSR $16, R27, R27
	AND R24, R27, R27
	MOVD 136(R22), R24
	MUL R24, R20, R20
	MOVD 144(R22), R24
	MUL R24, R27, R27
	ADD R27, R20, R20
	LSR $32, R20, R27
	MOVD 224(R22), R24
	MUL R24, R5, R5
	ADD R27, R5, R5
	ADD $8, R6, R6
	ADD $8, R17, R17
	ADD $8, R26, R26
	CMP R15, R26
	BHS asmFloatExpDone
	B asmFloatFracLoop
asmFracVariable:
	// Fast variable-length fraction chunk: read up to eight bytes, count the
	// leading digit run with a SWAR non-digit mask, and convert that many
	// digits with one shifted parse8swar. Near the end of the input, use the
	// byte-wise fallback so the load never leaves the logical buffer.
	ADD $8, R26, R20
	CMP R21, R20
	BHI asmFracSlowLoop
	MOVD (R11)(R26), R24
	MOVD 0(R22), R20
	SUB R20, R24, R20
	MOVD 8(R22), R25
	ADD R25, R24, R25
	ORR R20, R25, R25
	MOVD 16(R22), R20
	AND R20, R25, R27
	RBIT R27, R27
	CLZ R27, R27
	LSR $3, R27, R27
	CBZ R27, asmFloatExpDone
	MOVD R27, R23                // k digits
	ADD R6, R27, R20
	CMP $19, R20
	BHI asmBail
	NEG R27, R20
	LSL $3, R20, R20
	LSL R20, R24, R24
	MOVD 24(R22), R20
	AND R20, R24, R24
	// parse8swar(R24) -> R25, parallel multiply form
	LSR $8, R24, R20
	ADD R24<<2, R24, R27
	ADD R27, R27, R27
	ADD R20, R27, R27
	MOVD 128(R22), R20
	AND R20, R27, R24
	LSR $16, R27, R27
	AND R20, R27, R27
	MOVD 136(R22), R20
	MUL R20, R24, R24
	MOVD 144(R22), R20
	MUL R20, R27, R27
	ADD R27, R24, R24
	LSR $32, R24, R25
	MOVD (R16)(R23<<3), R20
	MUL R20, R5, R5
	ADD R25, R5, R5
	ADD R23, R6, R6
	ADD R23, R17, R17
	ADD R23, R26, R26
	CMP R15, R26
	BHS asmFloatExpDone
	B asmFloatFracLoop
asmFracSlowLoop:
	CMP R15, R26
	BHS asmFloatExpDone
	MOVBU (R11)(R26), R27
	SUB $'0', R27, R27
	CMP $9, R27
	BHI asmFloatExpDone
	CMP $19, R6
	BHS asmBail
	ADD R5<<2, R5, R5
	ADD R5, R5, R5
	ADD R27, R5, R5
	ADD $1, R6, R6
	ADD $1, R17, R17
	ADD $1, R26, R26
	CMP R15, R26
	BHS asmFloatExpDone
	B asmFracSlowLoop
asmFloatExpDone:
	MOVD $0, R27                 // exp = 0
	CMP R15, R26
	BHS asmFloatTerm
	MOVBU (R11)(R26), R24
	CMP $'e', R24
	BEQ asmFloatExpStart
	CMP $'E', R24
	BNE asmFloatTerm
	B asmFloatExpStart
asmFloatExp:
	CMP R15, R26
	BHS asmFloatTerm
	MOVBU (R11)(R26), R27
	CMP $'e', R27
	BEQ asmFloatExpStart
	CMP $'E', R27
	BNE asmFloatTermNoExp
asmFloatExpStart:
	ADD $1, R26, R26
	CMP R15, R26
	BHS asmBail
	MOVD $1, R24                 // esign
	MOVBU (R11)(R26), R27
	CMP $'+', R27
	BEQ asmFloatExpSign
	CMP $'-', R27
	BNE asmFloatExpDigits
	MOVD $-1, R24
asmFloatExpSign:
	ADD $1, R26, R26
asmFloatExpDigits:
	CMP R15, R26
	BHS asmBail
	MOVBU (R11)(R26), R27
	CMP $'0', R27
	BLO asmBail
	CMP $'9', R27
	BHI asmBail
	MOVD $0, R25                 // e
asmFloatExpLoop:
	CMP R15, R26
	BHS asmFloatExpApply
	MOVBU (R11)(R26), R27
	CMP $'0', R27
	BLO asmFloatExpApply
	CMP $'9', R27
	BHI asmFloatExpApply
	MOVD $10000, R20
	CMP R20, R25
	BHS asmFloatExpSkip
	MOVD $10, R20
	MUL R20, R25, R25
	SUB $'0', R27, R27
	ADD R27, R25, R25
asmFloatExpSkip:
	ADD $1, R26, R26
	B asmFloatExpLoop
asmFloatExpApply:
	MUL R24, R25, R27            // exp = esign * e
	B asmFloatTerm
asmFloatTermNoExp:
	MOVD $0, R27
asmFloatTerm:
	CMP R15, R26
	BHS asmFloatRec
	MOVBU (R11)(R26), R24
	MOVD ST_TERMPTR(R0), R25
	MOVBU (R25)(R24), R24
	CBZ R24, asmBail
asmFloatRec:
	// p = exp - fracDigits + (nsig > 19 ? nsig-19 : 0)
	SUB R17, R27, R27
	CMP $19, R6
	BLS asmElPRange
	MOVD $19, R20
	SUB R20, R6, R20
	ADD R20, R27, R27
asmElPRange:
	CBZ R5, asmElZero
	// Exact fast path: w < 2^53 and |p| <= 22 make both operands
	// of one IEEE multiply/divide exact, so the single rounding
	// is the correctly rounded decimal.
	MOVD $9007199254740992, R20
	CMP R20, R5
	BHS asmElRangeSlow
	CMP $22, R27
	BGT asmElRangeSlow
	CMN $22, R27
	BLT asmElRangeSlow
	CMP $0, R27
	BLT asmElFastDiv
	MOVD R27, R20
	VMOV V19.D[0], R24
	MOVD (R24)(R20<<3), R16
	UCVTFD R5, F6
	FMOVD R16, F7
	FMULD F7, F6, F6
	FMOVD F6, R24
	B asmElSign
asmElFastDiv:
	NEG R27, R20
	VMOV V19.D[0], R24
	MOVD (R24)(R20<<3), R16
	UCVTFD R5, F6
	FMOVD R16, F7
	FDIVD F7, F6, F6
	FMOVD F6, R24
	B asmElSign
asmElOutOfRange:
	CMP $0, R27
	BLT asmElZero
	B asmBail
asmElRangeSlow:
	CMP $308, R27
	BGT asmElOutOfRange
	CMN $342, R27
	BLT asmElOutOfRange
	// exponent = ((152170+65536)*p >> 16) + 1087
	MOVD 120(R22), R20
	MUL R20, R27, R24
	ASR $16, R24, R24
	ADD $1087, R24, R24
	// lz = CLZ(w); w <<= lz (lz kept in R17)
	CLZ R5, R17
	LSL R17, R5, R5
	// table lookup: powBase is pre-offset by +342*16
	VMOV V18.D[0], R25
	ADD R27<<4, R25, R16
	MOVD (R16), R20
	MUL R20, R5, R25           // low
	UMULH R20, R5, R23         // high
	AND $0x1ff, R23, R20
	CMP $0x1ff, R20
	BNE asmElNoRefine
	MOVD 8(R16), R20
	UMULH R20, R5, R20         // secondHigh
	ADD R20, R25, R25
	CMP R20, R25
	BHS asmElNoRefine
	ADD $1, R23, R23
asmElNoRefine:
	// upperbit = upper >> 63; mantissa = upper >> (upperbit+9)
	LSR $63, R23, R26
	ADD $9, R26, R20
	LSR R20, R23, R16          // mantissa
	// lz += 1 ^ upperbit
	ADD $1, R17, R17
	SUB R26, R17, R17
	SUB R17, R24, R24          // realExponent
	CMP $0, R24
	BGT asmElNormal
	// subnormal or zero: shift = 1 - realExponent
	MOVD $1, R20
	SUB R24, R20, R20
	CMP $64, R20
	BHS asmElZero
	LSR R20, R16, R16
	AND $1, R16, R17
	ADD R17, R16, R16
	LSR $1, R16, R16
	MOVD $0, R24
	MOVD $0x0010000000000000, R17
	CMP R17, R16
	BLO asmElSubNoCarry
	MOVD $1, R24
asmElSubNoCarry:
	LSL $52, R24, R24
	MOVD $0x0010000000000000, R17
	MVN R17, R17
	AND R17, R16, R16
	ORR R16, R24, R24
	B asmElSign
asmElNormal:
	// tie to even for tiny powers
	CMP $1, R25
	BHI asmElNoTie
	MOVD $-4, R17
	CMP R17, R27
	BLT asmElNoTie
	MOVD $23, R17
	CMP R17, R27
	BGT asmElNoTie
	AND $3, R16, R17
	CMP $1, R17
	BNE asmElNoTie
	ADD $9, R26, R17
	LSL R17, R16, R17
	CMP R23, R17
	BNE asmElNoTie
	MOVD $-2, R17
	AND R17, R16, R16
asmElNoTie:
	AND $1, R16, R17
	ADD R17, R16, R16
	LSR $1, R16, R16
	LSR $53, R16, R17
	ADD R17, R24, R24
	CMP $2046, R24
	BGT asmBail
	LSL $52, R24, R24
	MOVD 112(R22), R17
	AND R17, R16, R16
	ORR R16, R24, R24
	B asmElSign
asmElZero:
	MOVD $0, R24
asmElSign:
	LSL $63, R9, R16
	ORR R16, R24, R24
	// emit float nums cell + tape cell
	MOVD R24, (R13)(R3<<3)
	MOVD $0x0500000000000000, R26
	ORR R3, R26, R26
	MOVD R26, (R12)(R2<<3)
	MOVD $0x0600000000000000, R6
	ADD $1, R3, R3
	ADD $1, R2, R2
	ADD $1, R1, R1
	B asmValDone

asmKeyEntry:
	CMP R19, R1
	BHS asmBail
	MOVW (R10)(R1<<2), R23
	MOVD ST_BASE(R0), R5
	SUB R5, R23, R23
	MOVBU (R11)(R23), R24
asmKeyLoaded:
	CMP $'}', R24
	BNE asmKeyCheck
	MOVD 16(R9), R25
	CBNZ R25, asmBail
	ADD $1, R1, R1
	B asmCloseObjKey
asmKeyCheck:
	CMP $'"', R24
	BNE asmBail
	MOVD R23, R5
	ADD $1, R5, R5
	ADD R11, R5, R26
	MOVD R1, R27
	ADD $1, R27, R27
	MOVW (R10)(R27<<2), R9
	MOVD ST_BASE(R0), R27
	SUB R27, R9, R9
	SUB R5, R9, R27
	MOVW R27, (R14)(R4)
	MOVD R4, R25
	ADD R4, R14, R5
	ADD $4, R5, R5
	MOVD R27, R24
	CMP $1, R24
	BNE asmStrShortNotOneK
	MOVBU (R26), R20
	MOVB R20, (R5)
	CMP $92, R20
	CSET EQ, R24
	ADD $1, R5, R5
	MOVB $0, (R5)
	B asmStrCellK
asmStrShortNotOneK:
	CMP $8, R24
	BHI asmStrShort16K
	ADD $8, R26, R20
	ADD R11, R21, R16
	CMP R16, R20
	BHI asmStrShortSlowK
	MOVD (R26), R20
	MOVD R20, (R5)
	MOVD 232(R22), R27
	EOR R27, R20, R20
	MOVD 240(R22), R27
	SUB R27, R20, R27
	MVN R20, R17
	AND R17, R27, R27
	MOVD 16(R22), R17
	AND R17, R27, R27
	ADD R5, R24, R9
	MOVD R27, R24
	MOVD R9, R5
	MOVB $0, (R5)
	B asmStrCellK
asmStrShort16K:
	CMP $16, R24
	BHS asmStrLongK
	ADD $16, R26, R20
	ADD R11, R21, R16
	CMP R16, R20
	BHI asmStrShortSlowK
	VLD1 (R26), [V10.B16]
	VST1 [V10.B16], (R5)
	VCMEQ V0.B16, V10.B16, V11.B16
	ADD R5, R27, R5
	VADDV V11.B16, V12
	VMOV V12.D[0], R24
	MOVB $0, (R5)
	B asmStrCellK
asmStrShortSlowK:
	VMOVI $0, V12.B16
	MOVD $0, R27
	B asmStrTailK
asmStrLongK:
	CMP $32, R24
	BLO asmStrMedK
	VMOVI $0, V12.B16
	MOVD $0, R27
	CMP $64, R24
	BLO asmStrChunkLoopK
asmStrLoop64K:
	VLD1.P 64(R26), [V3.B16, V4.B16, V5.B16, V6.B16]
	VST1.P [V3.B16, V4.B16, V5.B16, V6.B16], 64(R5)
	VCMEQ V0.B16, V3.B16, V11.B16
	VORR V12.B16, V11.B16, V12.B16
	VCMEQ V0.B16, V4.B16, V11.B16
	VORR V12.B16, V11.B16, V12.B16
	VCMEQ V0.B16, V5.B16, V11.B16
	VORR V12.B16, V11.B16, V12.B16
	VCMEQ V0.B16, V6.B16, V11.B16
	VORR V12.B16, V11.B16, V12.B16
	SUB $64, R24, R24
	CMP $64, R24
	BHS asmStrLoop64K
asmStrChunkLoopK:
	CMP $16, R24
	BHI asmStrChunkK
	MOVD R26, R9
	ADD R24, R9, R9
	SUB $16, R9, R9
	VLD1 (R9), [V10.B16]
	MOVD R5, R9
	ADD R24, R9, R9
	SUB $16, R9, R9
	VST1 [V10.B16], (R9)
	VCMEQ V0.B16, V10.B16, V11.B16
	VORR V12.B16, V11.B16, V12.B16
	ADD R5, R24, R5
	B asmStrDoneK
asmStrChunkK:
	VLD1 (R26), [V10.B16]
	VST1 [V10.B16], (R5)
	VCMEQ V0.B16, V10.B16, V11.B16
	VORR V12.B16, V11.B16, V12.B16
	ADD $16, R26, R26
	ADD $16, R5, R5
	SUB $16, R24, R24
	B asmStrChunkLoopK
asmStrMedK:
	CMP $16, R24
	BNE asmStrMed17to31K
	VLD1 (R26), [V10.B16]
	VST1 [V10.B16], (R5)
	VCMEQ V0.B16, V10.B16, V12.B16
	MOVD $0, R27
	ADD R24, R5, R5
	B asmStrDoneK
asmStrMed17to31K:
	VLD1 (R26), [V10.B16]
	MOVD R26, R9
	ADD R24, R9, R9
	SUB $16, R9, R9
	VLD1 (R9), [V11.B16]
	VST1 [V10.B16], (R5)
	MOVD R5, R9
	ADD R24, R9, R9
	SUB $16, R9, R9
	VST1 [V11.B16], (R9)
	VCMEQ V0.B16, V10.B16, V12.B16
	VCMEQ V0.B16, V11.B16, V11.B16
	VORR V11.B16, V12.B16, V12.B16
	MOVD $0, R27
	ADD R5, R24, R5
	B asmStrDoneK
asmStrTailK:
	CBZ R24, asmStrDoneK
	VMOVI $1, V13.B16
	VMOVI $128, V14.B16
	MOVD R24, ST_SCRATCH2(R0)
	CMP $8, R24
	BLO asmStrTailSmallK
	MOVD (R26), R9
	MOVD R9, (R5)
	VMOV V0.D[0], R17
	EOR R17, R9, R17
	MVN R17, R9
	VMOV V13.D[0], R24
	SUB R24, R17, R17
	AND R9, R17, R17
	VMOV V14.D[0], R9
	AND R9, R17, R17
	ORR R17, R27, R27
	MOVD ST_SCRATCH2(R0), R24
	ADD R26, R24, R9
	MOVD -8(R9), R9
	ADD R5, R24, R17
	MOVD R9, -8(R17)
	VMOV V0.D[0], R17
	EOR R17, R9, R17
	MVN R17, R9
	VMOV V13.D[0], R24
	SUB R24, R17, R17
	AND R9, R17, R17
	VMOV V14.D[0], R9
	AND R9, R17, R17
	ORR R17, R27, R27
	MOVD ST_SCRATCH2(R0), R24
	ADD R5, R24, R5
	B asmStrDoneK
asmStrTailSmallK:
	CMP $4, R24
	BLO asmStrBytesK
	BNE asmStrTail5to7K
	MOVW (R26), R9
	MOVW R9, (R5)
	VMOV V0.D[0], R17
	EOR R17, R9, R17
	MOVD $0xffffffff, R9
	AND R9, R17, R17
	MVN R17, R9
	VMOV V13.D[0], R24
	SUB R24, R9, R9
	AND R9, R17, R17
	MOVD $0x80808080, R9
	AND R9, R17, R17
	ORR R17, R27, R27
	ADD $4, R5, R5
	B asmStrDoneK
asmStrTail5to7K:
	MOVW (R26), R9
	MOVW R9, (R5)
	VMOV V0.D[0], R17
	EOR R17, R9, R17
	MOVD $0xffffffff, R9
	AND R9, R17, R17
	MVN R17, R9
	VMOV V13.D[0], R24
	SUB R24, R17, R17
	AND R9, R17, R17
	MOVD $0x80808080, R9
	AND R9, R17, R17
	ORR R17, R27, R27
	MOVD ST_SCRATCH2(R0), R24
	ADD R26, R24, R9
	MOVW -4(R9), R9
	ADD R5, R24, R17
	MOVW R9, -4(R17)
	VMOV V0.D[0], R17
	EOR R17, R9, R17
	MOVD $0xffffffff, R9
	AND R9, R17, R17
	MVN R17, R9
	VMOV V13.D[0], R24
	SUB R24, R17, R17
	AND R9, R17, R17
	MOVD $0x80808080, R9
	AND R9, R17, R17
	ORR R17, R27, R27
	MOVD ST_SCRATCH2(R0), R24
	ADD R5, R24, R5
	B asmStrDoneK
asmStrBytesK:
	CBZ R24, asmStrDoneK
	MOVBU (R26), R17
	MOVB R17, (R5)
	CMP $92, R17
	BNE asmStrTailNextK
	MOVD $1, R27
asmStrTailNextK:
	ADD $1, R26, R26
	ADD $1, R5, R5
	SUB $1, R24, R24
	B asmStrBytesK
asmStrDoneK:
	MOVB $0, (R5)
	VMOV V12.D[0], R24
	VMOV V12.D[1], R26
	ORR R26, R24, R24
	ORR R27, R24, R24
asmStrCellK:
	MOVD R6, R26
	ORR R25, R26, R26
	MOVD R26, (R12)(R2<<3)
	MOVD R2, R25
	ADD $1, R2, R2
	SUB R14, R5, R4
	ADD $1, R4, R4
	ADD $2, R1, R1
	CBZ R24, asmKeyColon
	MOVD ST_NESC(R0), R20
	MOVD ST_ESCCAP(R0), R9
	CMP R9, R20
	BHS asmStatus2
	MOVD R20, R9
	LSL $1, R9, R9
	ADD R20, R9, R9
	LSL $3, R9, R9
	MOVD ST_ESCPTR(R0), R17
	ADD R17, R9, R9
	MOVD R25, (R9)
	MOVD R23, 8(R9)
	MOVD R1, R26
	SUB $1, R26, R26
	MOVW (R10)(R26<<2), R26
	MOVD ST_BASE(R0), R27
	SUB R27, R26, R26
	ADD $1, R26, R26
	MOVD R26, 16(R9)
	ADD $1, R20, R20
	MOVD R20, ST_NESC(R0)
asmKeyColon:
	CMP R19, R1
	BHS asmBail
	MOVW (R10)(R1<<2), R23
	MOVD ST_BASE(R0), R5
	SUB R5, R23, R23
	ADD $1, R1, R26
	MOVW (R10)(R26<<2), R20
	SUB R5, R20, R20
	MOVBU (R11)(R23), R24
	MOVBU (R11)(R20), R27
	CMP $':', R24
	BNE asmBail
	ADD $1, R1, R1
	CMP R19, R1
	BHS asmBail
	MOVD R20, R23
	MOVD R27, R24
	B asmDispatch

asmCloseObjKey:
	SUB $32, R8, R8
	MOVD R8, R9
	MOVD 8(R9), R25
	MOVD 16(R9), R26
	MOVD $0xffffff, R27
	CMP R27, R26
	BLS asmCloseObjKeyCount
	MOVD R27, R26
asmCloseObjKeyCount:
	LSL $32, R26, R26
	MOVD $0x0800000000000000, R27
	ORR R26, R27, R26
	ADD $1, R2, R27
	ORR R27, R26, R26
	MOVD R26, (R12)(R25<<3)
	MOVD $0x0a00000000000000, R9
	ORR R25, R9, R9
	MOVD R9, (R12)(R2<<3)
	ADD $1, R2, R2
	SUB $1, R7, R7
	CBZ R7, asmRootDone
	SUB $32, R8, R9
	MOVD 16(R9), R26
	ADD $1, R26, R26
	MOVD R26, 16(R9)
	B asmAfterValue

asmCloseObjAfter:
	ADD $1, R1, R1
	SUB $32, R8, R8
	MOVD R8, R9
	MOVD 8(R9), R25
	MOVD 16(R9), R26
	MOVD $0xffffff, R27
	CMP R27, R26
	BLS asmCloseObjAfterCount
	MOVD R27, R26
asmCloseObjAfterCount:
	LSL $32, R26, R26
	MOVD $0x0800000000000000, R27
	ORR R26, R27, R26
	ADD $1, R2, R27
	ORR R27, R26, R26
	MOVD R26, (R12)(R25<<3)
	MOVD $0x0a00000000000000, R9
	ORR R25, R9, R9
	MOVD R9, (R12)(R2<<3)
	ADD $1, R2, R2
	SUB $1, R7, R7
	CBZ R7, asmRootDone
	SUB $32, R8, R9
	MOVD 16(R9), R26
	ADD $1, R26, R26
	MOVD R26, 16(R9)
	B asmAfterValue

asmCloseArrFirst:
	SUB $32, R8, R8
	MOVD R8, R9
	MOVD 8(R9), R25
	MOVD 16(R9), R26
	MOVD $0xffffff, R27
	CMP R27, R26
	BLS asmCloseArrFirstCount
	MOVD R27, R26
asmCloseArrFirstCount:
	LSL $32, R26, R26
	MOVD $0x0700000000000000, R27
	ORR R26, R27, R26
	ADD $1, R2, R27
	ORR R27, R26, R26
	MOVD R26, (R12)(R25<<3)
	MOVD $0x0900000000000000, R9
	ORR R25, R9, R9
	MOVD 24(R8), R27
	CMP $0, R27
	BNE asmCloseArrFirstNoFlat
	MOVD $0x0000000100000000, R27
	ORR R27, R9, R9
asmCloseArrFirstNoFlat:
	MOVD R9, (R12)(R2<<3)
	ADD $1, R2, R2
	SUB $1, R7, R7
	CBZ R7, asmRootDone
	SUB $32, R8, R9
	MOVD 16(R9), R26
	ADD $1, R26, R26
	MOVD R26, 16(R9)
	B asmAfterValue

asmCloseArrAfter:
	ADD $1, R1, R1
	SUB $32, R8, R8
	MOVD R8, R9
	MOVD 8(R9), R25
	MOVD 16(R9), R26
	MOVD $0xffffff, R27
	CMP R27, R26
	BLS asmCloseArrAfterCount
	MOVD R27, R26
asmCloseArrAfterCount:
	LSL $32, R26, R26
	MOVD $0x0700000000000000, R27
	ORR R26, R27, R26
	ADD $1, R2, R27
	ORR R27, R26, R26
	MOVD R26, (R12)(R25<<3)
	MOVD $0x0900000000000000, R9
	ORR R25, R9, R9
	MOVD 24(R8), R27
	CMP $0, R27
	BNE asmCloseArrAfterNoFlat
	MOVD $0x0000000100000000, R27
	ORR R27, R9, R9
asmCloseArrAfterNoFlat:
	MOVD R9, (R12)(R2<<3)
	ADD $1, R2, R2
	SUB $1, R7, R7
	CBZ R7, asmRootDone
	SUB $32, R8, R9
	MOVD 16(R9), R26
	ADD $1, R26, R26
	MOVD R26, 16(R9)
	B asmAfterValue

asmStatus2:
	MOVD $2, R26
	MOVD R26, ST_STATUS(R0)
	B asmStoreOut
asmBail:
	MOVD $1, R26
	MOVD R26, ST_STATUS(R0)
	B asmStoreOut
asmDone:
	MOVD $0, R26
	MOVD R26, ST_STATUS(R0)
asmStoreOut:
	MOVD R1, ST_POS(R0)
	MOVD R2, ST_TAPELEN(R0)
	MOVD R3, ST_NUMSLEN(R0)
	MOVD R4, ST_STRSLEN(R0)
	MOVD R7, ST_DEPTH(R0)
	RET

DATA ·emitterConsts+0(SB)/8, $0x3030303030303030
DATA ·emitterConsts+8(SB)/8, $0x4646464646464646
DATA ·emitterConsts+16(SB)/8, $0x8080808080808080
DATA ·emitterConsts+24(SB)/8, $0x0f0f0f0f0f0f0f0f
DATA ·emitterConsts+32(SB)/8, $0x00ff00ff00ff00ff
DATA ·emitterConsts+40(SB)/8, $0x0000ffff0000ffff
DATA ·emitterConsts+48(SB)/8, $2561
DATA ·emitterConsts+56(SB)/8, $6553601
DATA ·emitterConsts+64(SB)/8, $42949672960001
DATA ·emitterConsts+72(SB)/8, $0xf0f0f0f0f0f0f0f0
DATA ·emitterConsts+80(SB)/8, $0x0606060606060606
DATA ·emitterConsts+88(SB)/8, $0x3333333333333333
DATA ·emitterConsts+96(SB)/8, $0x0000000033333333
DATA ·emitterConsts+104(SB)/8, $0x7676767676767676
DATA ·emitterConsts+112(SB)/8, $0x000fffffffffffff
DATA ·emitterConsts+120(SB)/8, $217706
DATA ·emitterConsts+128(SB)/8, $0x000000FF000000FF
DATA ·emitterConsts+136(SB)/8, $0x000F424000000064
DATA ·emitterConsts+144(SB)/8, $0x0000271000000001
DATA ·emitterConsts+160(SB)/8, $1
DATA ·emitterConsts+168(SB)/8, $10
DATA ·emitterConsts+176(SB)/8, $100
DATA ·emitterConsts+184(SB)/8, $1000
DATA ·emitterConsts+192(SB)/8, $10000
DATA ·emitterConsts+200(SB)/8, $100000
DATA ·emitterConsts+208(SB)/8, $1000000
DATA ·emitterConsts+216(SB)/8, $10000000
DATA ·emitterConsts+224(SB)/8, $100000000
DATA ·emitterConsts+232(SB)/8, $0x5c5c5c5c5c5c5c5c
DATA ·emitterConsts+240(SB)/8, $0x0101010101010101
GLOBL ·emitterConsts(SB), RODATA|NOPTR, $256
DATA ·pow10Exact+0(SB)/8, $0x3ff0000000000000
DATA ·pow10Exact+8(SB)/8, $0x4024000000000000
DATA ·pow10Exact+16(SB)/8, $0x4059000000000000
DATA ·pow10Exact+24(SB)/8, $0x408f400000000000
DATA ·pow10Exact+32(SB)/8, $0x40c3880000000000
DATA ·pow10Exact+40(SB)/8, $0x40f86a0000000000
DATA ·pow10Exact+48(SB)/8, $0x412e848000000000
DATA ·pow10Exact+56(SB)/8, $0x416312d000000000
DATA ·pow10Exact+64(SB)/8, $0x4197d78400000000
DATA ·pow10Exact+72(SB)/8, $0x41cdcd6500000000
DATA ·pow10Exact+80(SB)/8, $0x4202a05f20000000
DATA ·pow10Exact+88(SB)/8, $0x42374876e8000000
DATA ·pow10Exact+96(SB)/8, $0x426d1a94a2000000
DATA ·pow10Exact+104(SB)/8, $0x42a2309ce5400000
DATA ·pow10Exact+112(SB)/8, $0x42d6bcc41e900000
DATA ·pow10Exact+120(SB)/8, $0x430c6bf526340000
DATA ·pow10Exact+128(SB)/8, $0x4341c37937e08000
DATA ·pow10Exact+136(SB)/8, $0x4376345785d8a000
DATA ·pow10Exact+144(SB)/8, $0x43abc16d674ec800
DATA ·pow10Exact+152(SB)/8, $0x43e158e460913d00
DATA ·pow10Exact+160(SB)/8, $0x4415af1d78b58c40
DATA ·pow10Exact+168(SB)/8, $0x444b1ae4d6e2ef50
DATA ·pow10Exact+176(SB)/8, $0x4480f0cf064dd592
GLOBL ·pow10Exact(SB), RODATA|NOPTR, $184
