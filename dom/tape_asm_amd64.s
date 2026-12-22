#include "textflag.h"

// AMD64 (Haswell AVX2) DOM tape emitter for clean documents. Mirrors
// the Go builder's tape format for the cases it covers; anything
// irregular bails with status 1 and the Go builder redoes the parse
// with exact error behavior. Floats that miss the exact fast path
// and escaped strings are recorded for a Go post-pass. Status 2
// requests larger float/escape scratch.
//
// func asmBuildTapeAVX2(s *asmBuildState)
// Registers:
//   AX  state
//   BX  pos
//   CX  tapeLen (low byte CL also used as scratch shift count)
//   DI  depth
//   BP  next frame slot (frame for current container is at BP-32)
//   R8  idxPtr
//   R9  bPtr
//   R10 tapePtr
//   R13 limit (temporarily reused as scratch in number/float paths)
//   DX, SI, R11, R12, R14, R15 temps
// XMM4..X15 hold state across the walk: X4 numsLen, X5 numsPtr,
// X6 base, X7 limit, X8 n, X9 termPtr, X10 current container count,
// X11 count increment, X14 strsPtr, X15 strsLen. X0 is the backslash
// vector and X1..X3 are temporaries.
// Frames are 32 bytes: +0 kind, +8 at, +16 saved count on push,
// +24 flat/child flag.
// numsLen and strsLen live in the state struct and are loaded only
// in the number and string paths.
// All vector/scalar-float instructions use VEX encodings so the
// function never mixes legacy SSE with dirty upper YMM state.

#define ST_BPTR      0
#define ST_IDXPTR    8
#define ST_TAPEPTR   16
#define ST_NUMSPTR   24
#define ST_STRSPTR   32
#define ST_STACKPTR  40
#define ST_ESCPTR    48
#define ST_TERMPTR   56
#define ST_LIMIT     64
#define ST_MAXDEPTH  72
#define ST_N         80
#define ST_POS       88
#define ST_TAPELEN   96
#define ST_NUMSLEN   104
#define ST_STRSLEN   112
#define ST_NFLOAT    120
#define ST_NESC      128
#define ST_STATUS    136
#define ST_TAPECAP   144
#define ST_NUMSCAP   152
#define ST_STRSCAP   160
#define ST_ESCCAP    168
#define ST_STACKCAP  176
#define ST_SCRATCH   184
#define ST_SCRATCH2  192
#define ST_DEPTH     200
#define ST_STACKOFF  208
#define ST_STATE22   216
#define ST_FULLLIMIT 224
#define ST_FIRSTARR  232
#define ST_POWBASE   240
#define ST_BASE      248

TEXT ·asmBuildTapeAVX2(SB), NOSPLIT, $128-8
	MOVQ s+0(FP), AX
	MOVQ ST_BPTR(AX), R9
	MOVQ ST_IDXPTR(AX), R8
	MOVQ ST_TAPEPTR(AX), R10
	MOVQ ST_STACKPTR(AX), BP
	MOVQ ST_POS(AX), BX
	MOVQ ST_TAPELEN(AX), CX
	MOVQ ST_DEPTH(AX), DI
	VMOVQ ST_NUMSLEN(AX), X4
	VMOVQ ST_NUMSPTR(AX), X5
	VMOVQ ST_BASE(AX), X6
	VMOVQ ST_LIMIT(AX), X7
	VMOVQ ST_N(AX), X8
	VMOVQ ST_TERMPTR(AX), X9
	VMOVQ ST_STRSLEN(AX), X15
	VMOVQ ST_STRSPTR(AX), X14
	VMOVQ X7, R13
	VMOVDQU ·domVecBackslash(SB), Y0
	VMOVDQU ·domOneQ(SB), X11

	CMPQ BX, R13
	JAE asmBail
	MOVL (R8)(BX*4), R14
	VMOVQ X6, DX
	SUBQ DX, R14
	MOVBLZX (R9)(R14*1), R15

asmDispatch:
	CMPQ R15, $34
	JE asmStringVal
	LEAQ -48(R15), DX
	CMPQ DX, $9
	JBE asmNumberPos
	CMPQ R15, $45
	JE asmNumberNeg
	CMPQ R15, $91
	JE asmArrStart
	CMPQ R15, $123
	JE asmObjStart
	JMP asmAtom

asmObjStart:
	MOVQ ST_STACKCAP(AX), DX
	CMPQ DI, DX
	JAE asmBail
	TESTQ DI, DI
	JZ asmObjStartMarkDone
	MOVQ $1, -8(BP)
	VMOVQ X10, -16(BP)
asmObjStartMarkDone:
	MOVQ $0x0800000000000000, DX
	MOVQ DX, (R10)(CX*8)
	MOVQ CX, R14
	INCQ CX
	MOVB $123, (BP)
	MOVQ R14, 8(BP)
	MOVQ $0, 24(BP)
	ADDQ $32, BP
	INCQ DI
	VPXOR X10, X10, X10
	INCQ BX
	JMP asmKeyEntry

asmArrStart:
	MOVQ ST_STACKCAP(AX), DX
	CMPQ DI, DX
	JAE asmBail
	TESTQ DI, DI
	JZ asmArrStartMarkDone
	MOVQ $1, -8(BP)
	VMOVQ X10, -16(BP)
asmArrStartMarkDone:
	MOVQ $0x0700000000000000, DX
	MOVQ DX, (R10)(CX*8)
	MOVQ CX, R14
	INCQ CX
	MOVB $91, (BP)
	MOVQ R14, 8(BP)
	MOVQ $0, 24(BP)
	ADDQ $32, BP
	INCQ DI
	VPXOR X10, X10, X10
	INCQ BX
	CMPQ BX, R13
	JAE asmBail
	MOVL (R8)(BX*4), R14
	VMOVQ X6, DX
	SUBQ DX, R14
	MOVBLZX (R9)(R14*1), R15
	CMPQ R15, $93
	JNE asmDispatch
	INCQ BX
	JMP asmCloseArrApply

asmStringVal:
	MOVQ $0, 32(SP)
	JMP asmStringCommon

asmStringCommon:
	MOVL 4(R8)(BX*4), R11
	VMOVQ X6, DX
	SUBQ DX, R11
	LEAQ -1(R11), R15
	SUBQ R14, R15
	LEAQ 1(R9)(R14*1), SI
	LEAQ (R9)(R11*1), R14
	VMOVQ X15, R11
	MOVQ R11, 0(SP)
	VMOVQ X14, R12
	LEAQ 4(R12)(R11*1), R12
	TESTQ R15, R15
	JZ asmStrFinishPtr
	CMPQ R15, $16
	JB asmStrShort
	CMPQ R15, $32
	JB asmStrMed
	MOVQ R15, R11
asmStrLoop32:
	CMPQ R11, $32
	JB asmStrAfter32
	VMOVDQU (SI), Y1
	VMOVDQU Y1, (R12)
	VPCMPEQB Y0, Y1, Y2
	VPMOVMSKB Y2, DX
	TESTL DX, DX
	JNZ asmStrCatch32
	ADDQ $32, SI
	ADDQ $32, R12
	SUBQ $32, R11
	JMP asmStrLoop32
asmStrCatch32:
	TZCNTQ DX, DX
	ADDQ DX, SI
	ADDQ DX, R12
	JMP asmEscLoop
asmStrAfter32:
	TESTQ R11, R11
	JZ asmStrFinish
	CMPQ R11, $16
	JBE asmStrTail16
	VMOVDQU (SI), X1
	VMOVDQU X1, (R12)
	VPCMPEQB X0, X1, X2
	VPMOVMSKB X2, DX
	TESTL DX, DX
	JNZ asmStrCatch16
	ADDQ $16, SI
	ADDQ $16, R12
	SUBQ $16, R11
asmStrTail16:
	VMOVDQU -16(SI)(R11*1), X1
	VMOVDQU X1, -16(R12)(R11*1)
	VPCMPEQB X0, X1, X2
	VPMOVMSKB X2, DX
	TESTL DX, DX
	JNZ asmStrCatchTail
	JMP asmStrFinish
asmStrCatch16:
	TZCNTQ DX, DX
	ADDQ DX, SI
	ADDQ DX, R12
	JMP asmEscLoop
asmStrCatchTail:
	TZCNTQ DX, DX
	ADDQ R11, DX
	SUBQ $16, DX
	ADDQ DX, SI
	ADDQ DX, R12
	JMP asmEscLoop
asmStrShort:
	CMPQ ST_SCRATCH(AX), $0
	JNE asmStrShortLoad
	VMOVQ X8, R11
	ADDQ R9, R11
	SUBQ SI, R11
	CMPQ R11, $16
	JB asmStrShortSlow
asmStrShortLoad:
	VMOVDQU (SI), X1
	VMOVDQU X1, (R12)
	VPCMPEQB X0, X1, X2
	VPMOVMSKB X2, DX
	TESTL DX, DX
	JZ asmStrFinishPtr
	TZCNTQ DX, DX
	CMPQ DX, R15
	JAE asmStrFinishPtr
	ADDQ DX, SI
	ADDQ DX, R12
	JMP asmEscLoop
asmStrMed:
	CMPQ ST_SCRATCH(AX), $2
	JB asmStrMedSlow
	VMOVDQU (SI), Y1
	VMOVDQU Y1, (R12)
	VPCMPEQB Y0, Y1, Y2
	VPMOVMSKB Y2, DX
	TZCNTQ DX, DX
	CMPQ DX, R15
	JAE asmStrFinishPtr
	ADDQ DX, SI
	ADDQ DX, R12
	JMP asmEscLoop
asmStrMedSlow:
	VMOVDQU (SI), X1
	VMOVDQU X1, (R12)
	VPCMPEQB X0, X1, X2
	VPMOVMSKB X2, DX
	TESTL DX, DX
	JNZ asmStrCatch16
	MOVQ R15, R11
	SUBQ $16, R11
	VMOVDQU (SI)(R11*1), X1
	VMOVDQU X1, (R12)(R11*1)
	VPCMPEQB X0, X1, X2
	VPMOVMSKB X2, DX
	TESTL DX, DX
	JNZ asmStrCatchMedTail
	JMP asmStrFinishPtr
asmStrCatchMedTail:
	TZCNTQ DX, DX
	ADDQ R11, DX
	ADDQ DX, SI
	ADDQ DX, R12
	JMP asmEscLoop
asmStrShortSlow:
	MOVQ R15, R11
asmStrShortSlowLoop:
	TESTQ R11, R11
	JZ asmStrFinish
	MOVBLZX (SI), DX
	CMPQ DX, $92
	JE asmEscLoop
	MOVB DX, (R12)
	INCQ SI
	INCQ R12
	DECQ R11
	JMP asmStrShortSlowLoop
asmStrFinishPtr:
	MOVL R15, -4(R12)
	MOVB $0, (R12)(R15*1)
	MOVQ 0(SP), R11
	LEAQ 5(R11)(R15*1), R11
	VMOVQ R11, X15
	MOVQ $0x0600000000000000, R11
	ORQ 0(SP), R11
	MOVQ R11, (R10)(CX*8)
	INCQ CX
	ADDQ $2, BX
	CMPQ 32(SP), $0
	JNE asmKeyColon
	JMP asmValDone

asmStrFinish:
	VMOVQ X14, R11
	ADDQ 0(SP), R11
	MOVL R15, (R11)
	MOVB $0, 4(R11)(R15*1)
	MOVQ 0(SP), R11
	LEAQ 5(R11)(R15*1), R11
	VMOVQ R11, X15
	MOVQ $0x0600000000000000, R11
	ORQ 0(SP), R11
	MOVQ R11, (R10)(CX*8)
	INCQ CX
	ADDQ $2, BX
	CMPQ 32(SP), $0
	JNE asmKeyColon
	JMP asmValDone

asmEscLoop:
	CMPQ SI, R14
	JAE asmEscDone
	MOVBLZX (SI), DX
	CMPQ DX, $92
	JE asmEscBackslash
	LEAQ 8(SI), R15
	CMPQ R15, R14
	JA asmEscOne
	VMOVQ (SI), X1
	VPCMPEQB X0, X1, X2
	VPMOVMSKB X2, R15
	TESTQ R15, R15
	JNZ asmEscMasked
	MOVQ (SI), DX
	MOVQ DX, (R12)
	ADDQ $8, SI
	ADDQ $8, R12
	JMP asmEscLoop
asmEscMasked:
	TZCNTQ R15, R15
	VMOVQ X1, DX
	MOVQ DX, (R12)
	ADDQ R15, SI
	ADDQ R15, R12
	JMP asmEscBackslash
asmEscOne:
	MOVB DX, (R12)
	INCQ SI
	INCQ R12
	JMP asmEscLoop
asmEscBackslash:
	INCQ SI
	CMPQ SI, R14
	JAE asmBail
	MOVBLZX (SI), DX
	CMPQ DX, $117
	JE asmEscUnicode
	LEAQ ·simpleEscapeDecode(SB), R11
	MOVBLZX (R11)(DX*1), DX
	TESTQ DX, DX
	JZ asmBail
	MOVB DX, (R12)
	INCQ SI
	INCQ R12
	JMP asmEscLoop
asmEscUnicode:
	LEAQ 5(SI), R11
	CMPQ R11, R14
	JA asmBail
	INCQ SI
asmEscUnicodeHex:
	// Fast path: decode four adjacent BMP escapes with AVX2.
	LEAQ 22(SI), R15
	CMPQ R15, R14
	JA asmEscUnicodeSingle
	CMPW 4(SI), $0x755c
	JNE asmEscUnicodeSingle
	CMPW 10(SI), $0x755c
	JNE asmEscUnicodeSingle
	CMPW 16(SI), $0x755c
	JNE asmEscUnicodeSingle
	VMOVDQU (SI), X1
	VINSERTI128 $1, 6(SI), Y1, Y1
	VPSHUFB ·domUnicodeShuffleY(SB), Y1, Y2
	// Convert packed hex digits to 4 codepoints (32-bit lanes).
	VPCMPGTB ·domUniCmp39(SB), Y2, Y1
	VPAND ·domUniAnd0F(SB), Y2, Y3
	VPAND ·domUniAnd09(SB), Y1, Y12
	VPADDB Y12, Y3, Y3
	VPMADDUBSW ·domUniHexWeightY(SB), Y3, Y3
	VPMADDWD ·domUniCombineWeightY(SB), Y3, Y3
	// Validate the 16 hex digits (bytes 0..7 of each lane).
	VPCMPGTB ·domUniCmp2F(SB), Y2, Y12
	VPANDN Y12, Y1, Y12
	VPOR ·domUniOr20(SB), Y2, Y13
	VPCMPGTB ·domUniCmp60(SB), Y13, Y1
	VPCMPGTB ·domUniCmp66(SB), Y13, Y13
	VPANDN Y1, Y13, Y1
	VPOR Y12, Y1, Y1
	VPMOVMSKB Y1, R15
	ANDL $0x00ff00ff, R15
	CMPL R15, $0x00ff00ff
	JNE asmEscUnicodeSingle
	// Require all four codepoints in 0x800..0xffff excluding surrogates.
	VPCMPGTD ·domUniCmp7FFD(SB), Y3, Y12
	VPADDD ·domUniBiasD(SB), Y3, Y13
	VPCMPGTD ·domUniThreshD(SB), Y13, Y13
	VPAND Y13, Y12, Y12
	VPMOVMSKB Y12, R15
	CMPL R15, $0x00ff00ff
	JNE asmEscUnicodeSingle
	// Encode each codepoint as three UTF-8 bytes in its 32-bit lane.
	VPSRLD $12, Y3, Y1
	VPSLLD $2, Y3, Y12
	VPAND ·domUniMask3F00D(SB), Y12, Y12
	VPSLLD $16, Y3, Y13
	VPAND ·domUniMask3F0000D(SB), Y13, Y13
	VPOR Y12, Y1, Y1
	VPOR Y13, Y1, Y1
	VPOR ·domUniBaseD(SB), Y1, Y1
	VPSHUFB ·domUniPackY(SB), Y1, Y1
	VMOVQ X1, R11
	MOVQ R11, (R12)
	VEXTRACTI128 $1, Y1, X2
	VMOVQ X2, R15
	MOVQ R15, 6(R12)
	ADDQ $12, R12
	ADDQ $22, SI
	JMP asmEscUnicodeNext
asmEscUnicodeSingle:
	LEAQ ·hexDecode32(SB), R15
	MOVBLZX 0(SI), DX
	MOVL 0(R15)(DX*4), R11
	MOVBLZX 1(SI), DX
	ORL 1024(R15)(DX*4), R11
	MOVBLZX 2(SI), DX
	ORL 2048(R15)(DX*4), R11
	MOVBLZX 3(SI), DX
	ORL 3072(R15)(DX*4), R11
	CMPL R11, $0xffff
	JA asmBail
	ADDQ $4, SI
	CMPL R11, $0x800
	JB asmEscEncSmall
	LEAL -0xd800(R11), DX
	CMPL DX, $0x7ff
	JBE asmEscSurrogate
	MOVL R11, DX
	SHRL $12, DX
	ORL $0xe0, DX
	MOVL R11, R15
	SHRL $6, R15
	ANDL $0x3f, R15
	ORL $0x80, R15
	SHLL $8, R15
	ORL R15, DX
	ANDL $0x3f, R11
	ORL $0x80, R11
	SHLL $16, R11
	ORL R11, DX
	MOVL DX, (R12)
	ADDQ $3, R12
	JMP asmEscUnicodeNext
asmEscEncSmall:
	CMPL R11, $0x80
	JB asmEscEnc1
	MOVL R11, DX
	SHRL $6, DX
	ORL $0xc0, DX
	MOVL R11, R15
	ANDL $0x3f, R15
	ORL $0x80, R15
	SHLL $8, R15
	ORL R15, DX
	MOVW DX, (R12)
	ADDQ $2, R12
	JMP asmEscUnicodeNext
asmEscEnc1:
	MOVB R11, (R12)
	INCQ R12
	JMP asmEscUnicodeNext
asmEscSurrogate:
	CMPL R11, $0xdbff
	JA asmBail
	LEAQ 6(SI), R15
	CMPQ R15, R14
	JA asmBail
	CMPW (SI), $0x755c
	JNE asmBail
	ADDQ $2, SI
	MOVQ R11, 48(SP)
	LEAQ ·hexDecode32(SB), R15
	MOVBLZX 0(SI), DX
	MOVL 0(R15)(DX*4), R11
	MOVBLZX 1(SI), DX
	ORL 1024(R15)(DX*4), R11
	MOVBLZX 2(SI), DX
	ORL 2048(R15)(DX*4), R11
	MOVBLZX 3(SI), DX
	ORL 3072(R15)(DX*4), R11
	CMPL R11, $0xffff
	JA asmBail
	ADDQ $4, SI
	MOVQ R11, DX
	CMPQ DX, $0xdc00
	JB asmBail
	CMPQ DX, $0xdfff
	JA asmBail
	MOVQ 48(SP), R11
	SUBQ $0xd800, R11
	SHLQ $10, R11
	SUBQ $0xdc00, DX
	ADDQ DX, R11
	ADDQ $0x10000, R11
	MOVL R11, DX
	SHRL $18, DX
	ORL $0xf0, DX
	MOVL R11, R15
	SHRL $12, R15
	ANDL $0x3f, R15
	ORL $0x80, R15
	SHLL $8, R15
	ORL R15, DX
	MOVL R11, R15
	SHRL $6, R15
	ANDL $0x3f, R15
	ORL $0x80, R15
	SHLL $16, R15
	ORL R15, DX
	ANDL $0x3f, R11
	ORL $0x80, R11
	SHLL $24, R11
	ORL R11, DX
	MOVL DX, (R12)
	ADDQ $4, R12
	JMP asmEscUnicodeNext
asmEscUnicodeNext:
	LEAQ 6(SI), R15
	CMPQ R15, R14
	JA asmEscLoop
	CMPW (SI), $0x755c
	JNE asmEscLoop
	ADDQ $2, SI
	JMP asmEscUnicodeHex
asmEscDone:
	VMOVQ X14, R11
	ADDQ 0(SP), R11
	ADDQ $4, R11
	MOVQ R12, R15
	SUBQ R11, R15
	JMP asmStrFinish

asmAtom:
	VMOVQ X8, DX
	LEAQ 4(R14), SI
	CMPQ SI, DX
	JA asmBail
	MOVL (R9)(R14*1), SI
	CMPQ R15, $116
	JNE asmAtomF
	CMPQ SI, $0x65757274
	JNE asmBail
	MOVQ $0x0200000000000000, R11
	LEAQ 4(R14), R12
	JMP asmAtomTrail
asmAtomF:
	CMPQ R15, $102
	JNE asmAtomN
	CMPQ SI, $0x736c6166
	JNE asmBail
	LEAQ 5(R14), SI
	CMPQ SI, DX
	JA asmBail
	MOVBLZX 4(R9)(R14*1), SI
	CMPQ SI, $101
	JNE asmBail
	MOVQ $0x0100000000000000, R11
	LEAQ 5(R14), R12
	JMP asmAtomTrail
asmAtomN:
	CMPQ SI, $0x6c6c756e
	JNE asmBail
	XORQ R11, R11
	LEAQ 4(R14), R12
asmAtomTrail:
	CMPQ R12, DX
	JAE asmAtomEmit
	MOVBLZX (R9)(R12*1), R12
	CMPQ R12, $48
	JB asmAtomEmit
	CMPQ R12, $57
	JBE asmBail
	CMPQ R12, $97
	JB asmAtomCheckUpper
	CMPQ R12, $122
	JBE asmBail
	JMP asmAtomEmit
asmAtomCheckUpper:
	CMPQ R12, $65
	JB asmAtomEmit
	CMPQ R12, $90
	JBE asmBail
asmAtomEmit:
	MOVQ R11, (R10)(CX*8)
	INCQ CX
	INCQ BX
	JMP asmValDone

asmNumberPos:
	MOVQ R14, 0(SP)
	XORQ R12, R12
	MOVQ R14, SI
	VMOVQ X8, R15
	JMP asmNumIntDigit
asmNumberNeg:
	MOVQ R14, 0(SP)
	MOVQ $1, R12
	LEAQ 1(R14), SI
	VMOVQ X8, R15
	CMPQ SI, R15
	JAE asmBail
	MOVBLZX (R9)(SI*1), DX
	SUBQ $48, DX
	CMPQ DX, $9
	JA asmBail
asmNumIntDigit:
	CMPQ DX, $0
	JE asmNumZero
	LEAQ 1(SI), R14
	CMPQ R14, R15
	JAE asmNumSingleEnd
	MOVBLZX 1(R9)(SI*1), R14
	MOVQ R14, R13
	SUBQ $48, R13
	CMPQ R13, $9
	JBE asmNumIntSWAR
	MOVQ DX, R11
	INCQ SI
	JMP asmNumAfterIntLoaded
asmNumSingleEnd:
	MOVQ DX, R11
	JMP asmNumEmitInt
asmNumIntSWAR:
	// SWAR digit-run path: load eight bytes and locate the first
	// non-digit. Short integers are common, so the common 1..7 digit
	// case converts the leading digits in one branch-free block.
	MOVQ SI, R11
	ADDQ $8, R11
	CMPQ R11, R15
	JA asmNumScalarFirst
	MOVQ (R9)(SI*1), R11
	MOVQ R11, DX
	ADDQ ·domSwar46(SB), DX
	MOVQ R11, R13
	SUBQ ·domSwar30(SB), R13
	ORQ R13, DX
	ANDQ ·domSwar80(SB), DX
	TESTQ DX, DX
	JNZ asmNumIntPartial
	VMOVQ R11, X1
	VPSUBB ·domAscii0(SB), X1, X1
	VPMADDUBSW ·domMul110(SB), X1, X1
	VPMADDWD ·domMul1100(SB), X1, X1
	VPACKUSDW X1, X1, X1
	VPMADDWD ·domMul110000(SB), X1, X1
	VMOVD X1, R11
	ADDQ $8, SI
	JMP asmNumIntMore
asmNumIntPartial:
	TZCNTQ DX, DX
	SHRQ $3, DX
	CMPQ DX, $2
	JE asmNumIntTwo
	CMPQ DX, $3
	JE asmNumIntThree
	CMPQ DX, $4
	JE asmNumIntFour
	MOVQ DX, R14
	SHLQ $3, DX
	MOVQ $64, R13
	SUBQ DX, R13
	SHLXQ R13, R11, R11
	ADDQ R14, SI
	ANDQ ·domSwar0F(SB), R11
	IMULQ ·domSwar2561(SB), R11
	SHRQ $8, R11
	ANDQ ·domSwar00FF(SB), R11
	IMULQ ·domSwar6553601(SB), R11
	SHRQ $16, R11
	ANDQ ·domSwar0000FFFF(SB), R11
	IMULQ ·domSwar42949672960001(SB), R11
	SHRQ $32, R11
	JMP asmNumAfterInt
asmNumIntThree:
	MOVL R11, R13
	ANDL $0xff, R13
	LEAL (R13)(R13*4), R13
	ADDL R13, R13
	MOVL R11, R14
	SHRL $8, R14
	ANDL $0xff, R14
	ADDL R14, R13
	LEAL (R13)(R13*4), R13
	ADDL R13, R13
	SHRL $16, R11
	ANDL $0xff, R11
	ADDL R11, R13
	SUBL $5328, R13
	MOVQ R13, R11
	ADDQ $3, SI
	JMP asmNumAfterInt
asmNumIntFour:
	MOVL R11, R13
	SUBL $0x30303030, R13
	MOVL R13, R14
	SHRL $8, R14
	LEAL (R13)(R13*4), R13
	ADDL R13, R13
	ADDL R14, R13
	ANDL $0x00ff00ff, R13
	MOVL $0x00640001, R14
	IMULL R14, R13
	SHRL $16, R13
	ANDL $0xffff, R13
	MOVQ R13, R11
	ADDQ $4, SI
	JMP asmNumAfterInt
asmNumIntTwo:
	MOVQ R11, R13
	SHRQ $8, R13
	ANDQ $0xff, R13
	ANDQ $0xff, R11
	LEAQ (R11)(R11*4), R11
	ADDQ R11, R11
	ADDQ R13, R11
	SUBQ $528, R11
	ADDQ $2, SI
	JMP asmNumAfterInt
asmNumIntMore:
	CMPQ SI, R15
	JAE asmNumAfterInt
	MOVQ SI, R14
	ADDQ $8, R14
	CMPQ R14, R15
	JA asmNumIntScalarCont
	MOVQ (R9)(SI*1), R14
	MOVQ R14, DX
	ADDQ ·domSwar46(SB), DX
	MOVQ R14, R13
	SUBQ ·domSwar30(SB), R13
	ORQ R13, DX
	ANDQ ·domSwar80(SB), DX
	TESTQ DX, DX
	JNZ asmNumIntScalarCont
	VMOVQ R14, X1
	VPSUBB ·domAscii0(SB), X1, X1
	VPMADDUBSW ·domMul110(SB), X1, X1
	VPMADDWD ·domMul1100(SB), X1, X1
	VPACKUSDW X1, X1, X1
	VPMADDWD ·domMul110000(SB), X1, X1
	VMOVD X1, R14
	MOVQ $184467440737, R13
	CMPQ R11, R13
	JA asmBail
	MOVQ $100000000, R13
	IMULQ R13, R11
	ADDQ R14, R11
	JCS asmBail
	ADDQ $8, SI
	JMP asmNumIntMore
asmNumScalarFirst:
	MOVQ DX, R11
	INCQ SI
asmNumIntScalarCont:
	MOVQ $1844674407370955161, R13
asmNumIntLoop:
	CMPQ SI, R15
	JAE asmNumAfterInt
	MOVBLZX (R9)(SI*1), R14
	MOVQ R14, DX
	SUBQ $48, DX
	CMPQ DX, $9
	JA asmNumAfterIntLoaded
	CMPQ R11, R13
	JA asmBail
	JB asmNumNoCap
	CMPQ DX, $5
	JA asmBail
asmNumNoCap:
	LEAQ (R11)(R11*4), R11
	ADDQ R11, R11
	ADDQ DX, R11
	INCQ SI
	JMP asmNumIntLoop
asmNumZero:
	XORQ R11, R11
	INCQ SI
asmNumAfterInt:
	CMPQ SI, R15
	JAE asmNumIntDone
	MOVBLZX (R9)(SI*1), R14
asmNumAfterIntLoaded:
	CMPQ R14, $46
	JE asmFloat
	CMPQ R14, $101
	JE asmFloat
	CMPQ R14, $69
	JE asmFloat
	VMOVQ X9, DX
	MOVBLZX (DX)(R14*1), DX
	TESTQ DX, DX
	JZ asmBail
	JMP asmNumEmitInt
asmNumIntDone:
asmNumEmitInt:
	TESTQ R12, R12
	JZ asmNumPos
	MOVQ $0x8000000000000000, R13
	CMPQ R11, R13
	JA asmBail
	MOVQ R11, DX
	NEGQ DX
	MOVQ $0x0300000000000000, R14
	JMP asmNumStore
asmNumPos:
	MOVQ R11, DX
	MOVQ $0x7fffffffffffffff, R13
	CMPQ R11, R13
	JBE asmNumPosInt
	MOVQ $0x0400000000000000, R14
	JMP asmNumStore
asmNumPosInt:
	MOVQ $0x0300000000000000, R14
asmNumStore:
	VMOVQ X4, R13
	VMOVQ X5, R12
	MOVQ DX, (R12)(R13*8)
	ORQ R13, R14
	MOVQ R14, (R10)(CX*8)
	INCQ R13
	VMOVQ R13, X4
	INCQ CX
	INCQ BX
	VMOVQ X7, R13
	JMP asmValDone

asmFloat:
	MOVQ R12, 88(SP)
	MOVQ 0(SP), DX
	ADDQ R12, DX
	MOVQ SI, R14
	SUBQ DX, R14
	CMPQ R11, $0
	JNE asmFloatHaveIntNsig
	XORQ R14, R14
	JMP asmFloatSetNsig
asmFloatHaveIntNsig:
	CMPQ R14, $19
	JA asmBail
asmFloatSetNsig:
	MOVBLZX (R9)(SI*1), DX
	CMPQ DX, $46
	JNE asmFloatNoDotExp
	INCQ SI
	MOVQ SI, 48(SP)
	TESTQ R14, R14
	JNZ asmFracLoop
asmFloatSkipZeros:
	CMPQ SI, R15
	JAE asmFracDone
	MOVBLZX (R9)(SI*1), DX
	CMPQ DX, $48
	JNE asmFloatAfterZeros
	INCQ SI
	JMP asmFloatSkipZeros
asmFloatAfterZeros:
	MOVQ DX, R13
	SUBQ $48, R13
	CMPQ R13, $9
	JA asmFracDone
	JMP asmFracLoop
asmFracLoop:
	CMPQ SI, R15
	JAE asmFracDone
	CMPQ R14, $11
	JA asmFracChunk4Check
	LEAQ 8(SI), R13
	CMPQ R13, R15
	JA asmFracChunk4Check
	MOVQ (R9)(SI*1), DX
	MOVQ DX, R13
	ADDQ ·domSwar46(SB), R13
	MOVQ DX, R12
	SUBQ ·domSwar30(SB), R12
	ORQ R12, R13
	ANDQ ·domSwar80(SB), R13
	TESTQ R13, R13
	JNZ asmFracSWARPartial
	VMOVQ DX, X1
	VPSUBB ·domAscii0(SB), X1, X1
	VPMADDUBSW ·domMul110(SB), X1, X1
	VPMADDWD ·domMul1100(SB), X1, X1
	VPACKUSDW X1, X1, X1
	VPMADDWD ·domMul110000(SB), X1, X1
	VMOVD X1, DX
	MOVQ $100000000, R12
	IMULQ R12, R11
	ADDQ DX, R11
	ADDQ $8, SI
	ADDQ $8, R14
	JMP asmFracLoop
asmFracSWARPartial:
	TZCNTQ R13, R13
	SHRQ $3, R13
	TESTQ R13, R13
	JZ asmFracDone
	MOVQ R13, R12
	SHLQ $3, R12
	NEGQ R12
	ADDQ $64, R12
	SHLXQ R12, DX, DX
	ANDQ ·domSwar0F(SB), DX
	IMULQ ·domSwar2561(SB), DX
	SHRQ $8, DX
	ANDQ ·domSwar00FF(SB), DX
	IMULQ ·domSwar6553601(SB), DX
	SHRQ $16, DX
	ANDQ ·domSwar0000FFFF(SB), DX
	IMULQ ·domSwar42949672960001(SB), DX
	SHRQ $32, DX
	LEAQ ·domPow10(SB), R12
	MOVQ (R12)(R13*8), R12
	IMULQ R12, R11
	ADDQ DX, R11
	ADDQ R13, SI
	ADDQ R13, R14
	JMP asmFracDone
asmFracChunk4Check:
	CMPQ R14, $15
	JA asmFracByte
	LEAQ 4(SI), R13
	CMPQ R13, R15
	JA asmFracByte
	MOVL (R9)(SI*1), DX
	MOVL DX, R13
	ADDL $0x46464646, R13
	MOVL DX, R12
	SUBL $0x30303030, R12
	ORL R12, R13
	TESTL $0x80808080, R13
	JNZ asmFracByte
	SUBL $0x30303030, DX
	MOVL DX, R13
	SHRL $8, R13
	LEAL (DX)(DX*4), R12
	ADDL R12, R12
	ADDL R13, R12
	ANDL $0x00ff00ff, R12
	MOVL $0x00640001, R13
	IMULL R13, R12
	SHRL $16, R12
	MOVL R12, R13
	ANDL $0xffff, R13
	MOVQ $10000, R12
	IMULQ R12, R11
	ADDQ R13, R11
	ADDQ $4, SI
	ADDQ $4, R14
	JMP asmFracLoop
asmFracByte:
	MOVBLZX (R9)(SI*1), DX
asmFracDigitLoaded:
	MOVQ DX, R13
	SUBQ $48, R13
	CMPQ R13, $9
	JA asmFracDone
	CMPQ R14, $19
	JAE asmFracDrop
	LEAQ (R11)(R11*4), R11
	ADDQ R11, R11
	ADDQ R13, R11
	INCQ R14
	INCQ SI
	JMP asmFracLoop
asmFracDrop:
	CMPQ R14, $19
	JNE asmFracDropInit
	MOVQ $0, 24(SP)
asmFracDropInit:
	TESTQ R13, R13
	JZ asmFracDropZero
	MOVQ $1, 24(SP)
asmFracDropZero:
	INCQ R14
	INCQ SI
	JMP asmFracLoop
asmFracDone:
	MOVQ SI, DX
	SUBQ 48(SP), DX
	TESTQ DX, DX
	JZ asmBail
	CMPQ SI, R15
	JAE asmFloatNoExp
	MOVBLZX (R9)(SI*1), R13
	CMPQ R13, $101
	JE asmFloatExpSetup
	CMPQ R13, $69
	JE asmFloatExpSetup
	VMOVQ X9, R12
	MOVBLZX (R12)(R13*1), R12
	TESTQ R12, R12
	JZ asmBail
	JMP asmFloatNoExp

asmFloatNoDotExp:
	XORQ DX, DX
asmFloatExpSetup:
	MOVQ R14, 16(SP)
	MOVQ DX, 8(SP)
	CMPQ R14, $19
	JA asmFloatExpStart
	MOVQ $0, 24(SP)
asmFloatExpStart:
	INCQ SI
	CMPQ SI, R15
	JAE asmBail
	MOVQ $1, R14
	MOVBLZX (R9)(SI*1), DX
	CMPQ DX, $43
	JE asmFloatExpSign
	CMPQ DX, $45
	JNE asmFloatExpFirst
	MOVQ $-1, R14
	JMP asmFloatExpSign
asmFloatExpSign:
	INCQ SI
asmFloatExpFirst:
	CMPQ SI, R15
	JAE asmBail
	MOVBLZX (R9)(SI*1), DX
	MOVQ DX, R13
	SUBQ $48, R13
	CMPQ R13, $9
	JA asmBail
	XORQ R13, R13
asmFloatExpLoop:
	MOVBLZX (R9)(SI*1), DX
	SUBQ $48, DX
	CMPQ R13, $10000
	JAE asmFloatExpSkip
	LEAQ (R13)(R13*4), R13
	ADDQ R13, R13
	ADDQ DX, R13
asmFloatExpSkip:
	INCQ SI
	CMPQ SI, R15
	JAE asmFloatExpDone
	MOVBLZX (R9)(SI*1), DX
	SUBQ $48, DX
	CMPQ DX, $9
	JBE asmFloatExpLoop
asmFloatExpDone:
	CMPQ R14, $0
	JGE asmFloatExpStore
	NEGQ R13
asmFloatExpStore:
	MOVQ R13, 32(SP)
	CMPQ SI, R15
	JAE asmFloatReady
	MOVBLZX (R9)(SI*1), R14
	VMOVQ X9, DX
	MOVBLZX (DX)(R14*1), DX
	TESTQ DX, DX
	JZ asmBail
	JMP asmFloatReady

	// Common decimal finish: exponent-free, at most 19 significant
	// digits and no truncation, so the state stays in registers.
asmFloatNoExp:
	CMPQ R14, $19
	JA asmFloatNoExpGeneric
	MOVQ DX, R13
	NEGQ R13
	TESTQ R11, R11
	JNZ asmFloatNoExpNZ
	XORQ DX, DX
	MOVQ 88(SP), R12
	TESTQ R12, R12
	JZ asmFloatEmitValue
	MOVQ $0x8000000000000000, DX
	JMP asmFloatEmitValue
asmFloatNoExpNZ:
	MOVQ $9007199254740991, R12
	CMPQ R11, R12
	JA asmFloatNoExpSlow
	CMPQ R13, $22
	JG asmFloatNoExpSlow
	MOVQ $-22, R12
	CMPQ R13, R12
	JL asmFloatNoExpSlow
	VCVTSI2SDQ R11, X3, X3
	CMPQ R13, $0
	JL asmFloatNoExpDiv
	LEAQ ·pow10Exact(SB), R12
	VMULSD (R12)(R13*8), X3, X3
	JMP asmFloatNoExpSign
asmFloatNoExpDiv:
	MOVQ R13, R12
	NEGQ R12
	LEAQ ·pow10Exact(SB), R13
	VDIVSD (R13)(R12*8), X3, X3
asmFloatNoExpSign:
	VMOVQ X3, DX
	MOVQ 88(SP), R12
	TESTQ R12, R12
	JZ asmFloatEmitValue
	MOVQ $0x8000000000000000, R12
	ORQ R12, DX
	JMP asmFloatEmitValue
asmFloatNoExpSlow:
	MOVQ $0, 24(SP)
	MOVQ R13, R14
	JMP asmFloatSlow
asmFloatNoExpGeneric:
	MOVQ DX, 8(SP)
	MOVQ R14, 16(SP)
	MOVQ $0, 32(SP)
	JMP asmFloatReady
asmFloatReady:
	MOVQ 32(SP), R14
	SUBQ 8(SP), R14
	MOVQ 16(SP), DX
	CMPQ DX, $19
	JLE asmFloatPHave
	SUBQ $19, DX
	ADDQ DX, R14
asmFloatPHave:
	TESTQ R11, R11
	JNZ asmFloatNonzero
	XORQ DX, DX
	MOVQ 88(SP), R12
	TESTQ R12, R12
	JZ asmFloatEmitValue
	MOVQ $0x8000000000000000, DX
	JMP asmFloatEmitValue
asmFloatNonzero:
	MOVQ 24(SP), R13
	TESTQ R13, R13
	JNZ asmFloatSlow
	MOVQ $9007199254740991, R13
	CMPQ R11, R13
	JA asmFloatSlow
	CMPQ R14, $22
	JG asmFloatSlow
	MOVQ $-22, DX
	CMPQ R14, DX
	JL asmFloatSlow
	VCVTSI2SDQ R11, X3, X3
	CMPQ R14, $0
	JL asmFloatDiv
	LEAQ ·pow10Exact(SB), R13
	VMULSD (R13)(R14*8), X3, X3
	JMP asmFloatFinSign
asmFloatDiv:
	MOVQ R14, DX
	NEGQ DX
	LEAQ ·pow10Exact(SB), R13
	VDIVSD (R13)(DX*8), X3, X3
asmFloatFinSign:
	VMOVQ X3, DX
	MOVQ 88(SP), R12
	TESTQ R12, R12
	JZ asmFloatEmitValue
	MOVQ $0x8000000000000000, R13
	ORQ R13, DX
asmFloatEmitValue:
	VMOVQ X4, R14
	VMOVQ X5, R13
	MOVQ DX, (R13)(R14*8)
	MOVQ $0x0500000000000000, R13
	ORQ R14, R13
	MOVQ R13, (R10)(CX*8)
	INCQ R14
	VMOVQ R14, X4
	INCQ CX
	INCQ BX
	VMOVQ X7, R13
	JMP asmValDone
asmFloatSlow:
	MOVQ $0, 32(SP)
	CMPQ 24(SP), $0
	JNE asmFloatSlowTrunc
	CMPQ R14, $308
	JG asmBail
	MOVQ $-342, DX
	CMPQ R14, DX
	JL asmFloatPowerZero
	MOVQ $217706, DX
	IMULQ R14, DX
	SARQ $16, DX
	ADDQ $1087, DX
	MOVQ DX, 48(SP)
	LZCNTQ R11, DX
	SHLXQ DX, R11, R11
	MOVQ DX, 8(SP)
	MOVQ R14, DX
	SHLQ $4, DX
	ADDQ ST_POWBASE(AX), DX
	MOVQ DX, R13
	MOVQ 0(R13), DX
	MULXQ R11, R12, R15
	MOVQ R15, DX
	ANDQ $0x1ff, DX
	CMPQ DX, $0x1ff
	JNE asmElFastNoRefine
	MOVQ 8(R13), DX
	MULXQ R11, SI, DX
	ADDQ DX, R12
	CMPQ DX, R12
	JBE asmElFastNoRefine
	INCQ R15
asmElFastNoRefine:
	MOVQ R15, DX
	SHRQ $63, DX
	MOVQ 8(SP), SI
	INCQ SI
	SUBQ DX, SI
	MOVQ DX, R11
	ADDQ $9, R11
	SHRXQ R11, R15, R13
	MOVQ 48(SP), R11
	SUBQ SI, R11
	MOVQ R11, SI
	JMP asmElCheckRealExp
asmFloatSlowTrunc:
	MOVQ R14, 8(SP)
	MOVQ R11, 16(SP)
	CMPQ R14, $308
	JG asmBail
	MOVQ $-342, DX
	CMPQ R14, DX
	JL asmFloatPowerZero
asmElComputeAgain:
	MOVQ 16(SP), R11
	MOVQ 8(SP), R14
	MOVQ $217706, DX
	IMULQ R14, DX
	SARQ $16, DX
	ADDQ $1087, DX
	MOVQ DX, 48(SP)
	LZCNTQ R11, R14
	SHLXQ R14, R11, R11
	MOVQ 8(SP), DX
	SHLQ $4, DX
	ADDQ ST_POWBASE(AX), DX
	MOVQ DX, R13
	MOVQ 0(R13), DX
	MULXQ R11, R12, R15
	MOVQ R15, DX
	ANDQ $0x1ff, DX
	CMPQ DX, $0x1ff
	JNE asmElNoRefine
	MOVQ 8(R13), DX
	MULXQ R11, SI, DX
	ADDQ DX, R12
	CMPQ DX, R12
	JBE asmElNoRefine
	INCQ R15
asmElNoRefine:
	MOVQ R15, DX
	SHRQ $63, DX
	MOVQ DX, SI
	ADDQ $9, SI
	SHRXQ SI, R15, R13
	INCQ R14
	SUBQ DX, R14
	MOVQ 48(SP), SI
	SUBQ R14, SI
	MOVQ 8(SP), R14
asmElCheckRealExp:
	CMPQ SI, $0
	JLE asmElSubnormal
	CMPQ R12, $1
	JA asmElNoTie
	CMPQ R14, $-4
	JL asmElNoTie
	CMPQ R14, $23
	JG asmElNoTie
	MOVQ R13, R14
	ANDQ $3, R14
	CMPQ R14, $1
	JNE asmElNoTie
	MOVQ DX, R14
	ADDQ $9, R14
	SHLXQ R14, R13, R14
	CMPQ R14, R15
	JNE asmElNoTie
	ANDQ $-2, R13
asmElNoTie:
	MOVQ R13, R14
	ANDQ $1, R14
	ADDQ R14, R13
	SHRQ $1, R13
	MOVQ R13, R14
	SHRQ $53, R14
	ADDQ R14, SI
	CMPQ SI, $2046
	JG asmBail
	MOVQ $0x000fffffffffffff, R14
	ANDQ R14, R13
	SHLQ $52, SI
	ORQ R13, SI
	JMP asmElGotResult
asmElSubnormal:
	MOVQ $1, DX
	SUBQ SI, DX
	CMPQ DX, $64
	JAE asmElZeroBits
	SHRXQ DX, R13, R13
	MOVQ R13, R14
	ANDQ $1, R14
	ADDQ R14, R13
	SHRQ $1, R13
	XORQ SI, SI
	MOVQ $0x0010000000000000, R14
	CMPQ R13, R14
	JB asmElSubNoCarry
	MOVQ $1, SI
asmElSubNoCarry:
	SHLQ $52, SI
	MOVQ $0x000fffffffffffff, R14
	ANDQ R14, R13
	ORQ R13, SI
	JMP asmElGotResult
asmElZeroBits:
	XORQ SI, SI
asmElGotResult:
	MOVQ 32(SP), DX
	TESTQ DX, DX
	JNZ asmElSecond
	MOVQ SI, 40(SP)
	MOVQ 24(SP), DX
	TESTQ DX, DX
	JZ asmElEmitResult
	INCQ 16(SP)
	MOVQ $1, 32(SP)
	JMP asmElComputeAgain
asmElSecond:
	CMPQ SI, 40(SP)
	JNE asmBail
	MOVQ 40(SP), SI
asmElEmitResult:
	MOVQ 88(SP), DX
	TESTQ DX, DX
	JZ asmElNoSign
	MOVQ $0x8000000000000000, DX
	ORQ DX, SI
asmElNoSign:
	MOVQ SI, DX
	JMP asmFloatEmitValue
asmFloatPowerZero:
	XORQ DX, DX
	MOVQ 88(SP), R14
	TESTQ R14, R14
	JZ asmFloatEmitValue
	MOVQ $0x8000000000000000, DX
	JMP asmFloatEmitValue

asmKeyEntry:
	CMPQ BX, R13
	JAE asmBail
	MOVL (R8)(BX*4), R14
	VMOVQ X6, DX
	SUBQ DX, R14
	CMPB (R9)(R14*1), $34
	JE asmKeyFound
	CMPB (R9)(R14*1), $125
	JNE asmBail
	VMOVQ X10, DX
	TESTQ DX, DX
	JNZ asmBail
	INCQ BX
	JMP asmCloseObjApply
asmKeyFound:
	MOVQ $1, 32(SP)
	JMP asmStringCommon

asmKeyColon:
	LEAQ 1(BX), R11
	CMPQ R11, R13
	JAE asmBail
	MOVL (R8)(BX*4), R14
	VMOVQ X6, DX
	SUBQ DX, R14
	CMPB (R9)(R14*1), $58
	JNE asmBail
	MOVL 4(R8)(BX*4), R14
	SUBQ DX, R14
	INCQ BX
	MOVBLZX (R9)(R14*1), R15
	JMP asmDispatch

asmValDone:
	TESTQ DI, DI
	JZ asmRootDone
	VPADDQ X11, X10, X10

asmAfterValue:
	LEAQ 1(BX), R11
	CMPQ R11, R13
	JAE asmAfterValueEdge
	MOVL (R8)(BX*4), R15
	VMOVQ X6, DX
	SUBQ DX, R15
	CMPB -32(BP), $123
	JNE asmAfterArr
	CMPB (R9)(R15*1), $44
	JNE asmAfterObjClose
	MOVL 4(R8)(BX*4), R14
	SUBQ DX, R14
	CMPB (R9)(R14*1), $34
	JNE asmBail
	MOVQ $1, 32(SP)
	INCQ BX
	JMP asmStringCommon
asmAfterObjClose:
	CMPB (R9)(R15*1), $125
	JNE asmBail
	INCQ BX
	JMP asmCloseObjApply
asmAfterArr:
	MOVBLZX (R9)(R15*1), R11
	MOVL 4(R8)(BX*4), R12
	SUBQ DX, R12
	CMPQ R11, $93
	JE asmAfterArrClose
	CMPQ R11, $44
	JNE asmBail
	INCQ BX
	MOVQ R12, R14
	MOVBLZX (R9)(R12*1), R15
	JMP asmDispatch
asmAfterArrClose:
	INCQ BX
	JMP asmCloseArrApply
asmAfterValueEdge:
	CMPQ BX, R13
	JAE asmBail
	MOVL (R8)(BX*4), R15
	VMOVQ X6, DX
	SUBQ DX, R15
	CMPB -32(BP), $123
	JNE asmAfterArrEdge
	CMPB (R9)(R15*1), $125
	JNE asmBail
	INCQ BX
	JMP asmCloseObjApply
asmAfterArrEdge:
	CMPB (R9)(R15*1), $93
	JNE asmBail
	INCQ BX
	JMP asmCloseArrApply

asmCloseObjAfter:
	INCQ BX
	JMP asmCloseObjApply
asmCloseObjApply:
	VMOVQ X10, SI
	SUBQ $32, BP
	MOVQ 8(BP), DX
	MOVQ $0xffffff, R11
	CMPQ SI, R11
	JBE asmCloseObjCount
	MOVQ R11, SI
asmCloseObjCount:
	SHLQ $32, SI
	MOVQ $0x0800000000000000, R11
	ORQ SI, R11
	LEAQ 1(CX), R14
	ORQ R14, R11
	MOVQ R11, (R10)(DX*8)
	MOVQ $0x0a00000000000000, R14
	ORQ DX, R14
	MOVQ R14, (R10)(CX*8)
	INCQ CX
	DECQ DI
	TESTQ DI, DI
	JZ asmRootDone
	VMOVQ -16(BP), X10
	VPADDQ X11, X10, X10
	JMP asmAfterValue

asmCloseArrAfter:
	INCQ BX
	JMP asmCloseArrApply
asmCloseArrApply:
	VMOVQ X10, SI
	SUBQ $32, BP
	MOVQ 8(BP), DX
	MOVQ $0xffffff, R11
	CMPQ SI, R11
	JBE asmCloseArrCount
	MOVQ R11, SI
asmCloseArrCount:
	SHLQ $32, SI
	MOVQ $0x0700000000000000, R11
	ORQ SI, R11
	LEAQ 1(CX), R14
	ORQ R14, R11
	MOVQ R11, (R10)(DX*8)
	MOVQ $0x0900000000000000, R14
	ORQ DX, R14
	MOVQ 24(BP), R11
	TESTQ R11, R11
	JNZ asmCloseArrNoFlat
	MOVQ $0x0000000100000000, R11
	ORQ R11, R14
asmCloseArrNoFlat:
	MOVQ R14, (R10)(CX*8)
	INCQ CX
	DECQ DI
	TESTQ DI, DI
	JZ asmRootDone
	VMOVQ -16(BP), X10
	VPADDQ X11, X10, X10
	JMP asmAfterValue

asmRootDone:
	CMPQ BX, R13
	JNE asmBail
	JMP asmDone
asmStatus2:
	MOVQ $2, DX
	MOVQ DX, ST_STATUS(AX)
	JMP asmStoreOut
asmBail:
	MOVQ $1, DX
	MOVQ DX, ST_STATUS(AX)
	JMP asmStoreOut
asmDone:
	MOVQ $0, DX
	MOVQ DX, ST_STATUS(AX)
asmStoreOut:
	MOVQ BX, ST_POS(AX)
	MOVQ CX, ST_TAPELEN(AX)
	MOVQ DI, ST_DEPTH(AX)
	VMOVQ X4, ST_NUMSLEN(AX)
	VMOVQ X15, ST_STRSLEN(AX)
	VZEROUPPER
	RET

DATA ·domVecBackslash+0(SB)/8, $0x5c5c5c5c5c5c5c5c
DATA ·domVecBackslash+8(SB)/8, $0x5c5c5c5c5c5c5c5c
DATA ·domVecBackslash+16(SB)/8, $0x5c5c5c5c5c5c5c5c
DATA ·domVecBackslash+24(SB)/8, $0x5c5c5c5c5c5c5c5c
GLOBL ·domVecBackslash(SB), RODATA|NOPTR, $32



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

DATA ·domSwar0F+0(SB)/8, $0x0f0f0f0f0f0f0f0f
GLOBL ·domSwar0F(SB), RODATA|NOPTR, $8
DATA ·domSwar00FF+0(SB)/8, $0x00ff00ff00ff00ff
GLOBL ·domSwar00FF(SB), RODATA|NOPTR, $8
DATA ·domSwar0000FFFF+0(SB)/8, $0x0000ffff0000ffff
GLOBL ·domSwar0000FFFF(SB), RODATA|NOPTR, $8
DATA ·domSwar2561+0(SB)/8, $2561
GLOBL ·domSwar2561(SB), RODATA|NOPTR, $8
DATA ·domSwar6553601+0(SB)/8, $6553601
GLOBL ·domSwar6553601(SB), RODATA|NOPTR, $8
DATA ·domSwar42949672960001+0(SB)/8, $42949672960001
GLOBL ·domSwar42949672960001(SB), RODATA|NOPTR, $8
DATA ·domSwar46+0(SB)/8, $0x4646464646464646
GLOBL ·domSwar46(SB), RODATA|NOPTR, $8
DATA ·domSwar30+0(SB)/8, $0x3030303030303030
GLOBL ·domSwar30(SB), RODATA|NOPTR, $8
DATA ·domSwar80+0(SB)/8, $0x8080808080808080
GLOBL ·domSwar80(SB), RODATA|NOPTR, $8

DATA ·domPow10+0(SB)/8, $1
DATA ·domPow10+8(SB)/8, $10
DATA ·domPow10+16(SB)/8, $100
DATA ·domPow10+24(SB)/8, $1000
DATA ·domPow10+32(SB)/8, $10000
DATA ·domPow10+40(SB)/8, $100000
DATA ·domPow10+48(SB)/8, $1000000
DATA ·domPow10+56(SB)/8, $10000000
GLOBL ·domPow10(SB), RODATA|NOPTR, $64

DATA ·domAscii0+0(SB)/8, $0x3030303030303030
DATA ·domAscii0+8(SB)/8, $0x3030303030303030
GLOBL ·domAscii0(SB), RODATA|NOPTR, $16
DATA ·domMul110+0(SB)/8, $0x010a010a010a010a
DATA ·domMul110+8(SB)/8, $0x010a010a010a010a
GLOBL ·domMul110(SB), RODATA|NOPTR, $16
DATA ·domMul1100+0(SB)/8, $0x0001006400010064
DATA ·domMul1100+8(SB)/8, $0x0001006400010064
GLOBL ·domMul1100(SB), RODATA|NOPTR, $16
DATA ·domMul110000+0(SB)/8, $0x0001271000012710
DATA ·domMul110000+8(SB)/8, $0x0001271000012710
GLOBL ·domMul110000(SB), RODATA|NOPTR, $16

DATA ·domOneQ+0(SB)/8, $1
DATA ·domOneQ+8(SB)/8, $0
GLOBL ·domOneQ(SB), RODATA|NOPTR, $16

DATA ·domUnicodeShuffleY+0(SB)/8, $0x908070603020100
DATA ·domUnicodeShuffleY+8(SB)/8, $0x8080808080808080
DATA ·domUnicodeShuffleY+16(SB)/8, $0xf0e0d0c09080706
DATA ·domUnicodeShuffleY+24(SB)/8, $0x8080808080808080
GLOBL ·domUnicodeShuffleY(SB), RODATA|NOPTR, $32
DATA ·domUniCmp39+0(SB)/8, $0x3939393939393939
DATA ·domUniCmp39+8(SB)/8, $0x3939393939393939
DATA ·domUniCmp39+16(SB)/8, $0x3939393939393939
DATA ·domUniCmp39+24(SB)/8, $0x3939393939393939
GLOBL ·domUniCmp39(SB), RODATA|NOPTR, $32
DATA ·domUniCmp2F+0(SB)/8, $0x2f2f2f2f2f2f2f2f
DATA ·domUniCmp2F+8(SB)/8, $0x2f2f2f2f2f2f2f2f
DATA ·domUniCmp2F+16(SB)/8, $0x2f2f2f2f2f2f2f2f
DATA ·domUniCmp2F+24(SB)/8, $0x2f2f2f2f2f2f2f2f
GLOBL ·domUniCmp2F(SB), RODATA|NOPTR, $32
DATA ·domUniOr20+0(SB)/8, $0x2020202020202020
DATA ·domUniOr20+8(SB)/8, $0x2020202020202020
DATA ·domUniOr20+16(SB)/8, $0x2020202020202020
DATA ·domUniOr20+24(SB)/8, $0x2020202020202020
GLOBL ·domUniOr20(SB), RODATA|NOPTR, $32
DATA ·domUniAnd0F+0(SB)/8, $0xf0f0f0f0f0f0f0f
DATA ·domUniAnd0F+8(SB)/8, $0xf0f0f0f0f0f0f0f
DATA ·domUniAnd0F+16(SB)/8, $0xf0f0f0f0f0f0f0f
DATA ·domUniAnd0F+24(SB)/8, $0xf0f0f0f0f0f0f0f
GLOBL ·domUniAnd0F(SB), RODATA|NOPTR, $32
DATA ·domUniCmp60+0(SB)/8, $0x6060606060606060
DATA ·domUniCmp60+8(SB)/8, $0x6060606060606060
DATA ·domUniCmp60+16(SB)/8, $0x6060606060606060
DATA ·domUniCmp60+24(SB)/8, $0x6060606060606060
GLOBL ·domUniCmp60(SB), RODATA|NOPTR, $32
DATA ·domUniCmp66+0(SB)/8, $0x6666666666666666
DATA ·domUniCmp66+8(SB)/8, $0x6666666666666666
DATA ·domUniCmp66+16(SB)/8, $0x6666666666666666
DATA ·domUniCmp66+24(SB)/8, $0x6666666666666666
GLOBL ·domUniCmp66(SB), RODATA|NOPTR, $32
DATA ·domUniAnd09+0(SB)/8, $0x909090909090909
DATA ·domUniAnd09+8(SB)/8, $0x909090909090909
DATA ·domUniAnd09+16(SB)/8, $0x909090909090909
DATA ·domUniAnd09+24(SB)/8, $0x909090909090909
GLOBL ·domUniAnd09(SB), RODATA|NOPTR, $32
DATA ·domUniHexWeightY+0(SB)/8, $0x110011001100110
DATA ·domUniHexWeightY+8(SB)/8, $0x110011001100110
DATA ·domUniHexWeightY+16(SB)/8, $0x110011001100110
DATA ·domUniHexWeightY+24(SB)/8, $0x110011001100110
GLOBL ·domUniHexWeightY(SB), RODATA|NOPTR, $32
DATA ·domUniCombineWeightY+0(SB)/8, $0x1010000010100
DATA ·domUniCombineWeightY+8(SB)/8, $0x1010000010100
DATA ·domUniCombineWeightY+16(SB)/8, $0x1010000010100
DATA ·domUniCombineWeightY+24(SB)/8, $0x1010000010100
GLOBL ·domUniCombineWeightY(SB), RODATA|NOPTR, $32
DATA ·domUniCmp7FFD+0(SB)/8, $0x7ff000007ff
DATA ·domUniCmp7FFD+8(SB)/8, $0x7ff000007ff
DATA ·domUniCmp7FFD+16(SB)/8, $0x7ff000007ff
DATA ·domUniCmp7FFD+24(SB)/8, $0x7ff000007ff
GLOBL ·domUniCmp7FFD(SB), RODATA|NOPTR, $32
DATA ·domUniBiasD+0(SB)/8, $0x7fff28007fff2800
DATA ·domUniBiasD+8(SB)/8, $0x7fff28007fff2800
DATA ·domUniBiasD+16(SB)/8, $0x7fff28007fff2800
DATA ·domUniBiasD+24(SB)/8, $0x7fff28007fff2800
GLOBL ·domUniBiasD(SB), RODATA|NOPTR, $32
DATA ·domUniThreshD+0(SB)/8, $0x800007ff800007ff
DATA ·domUniThreshD+8(SB)/8, $0x800007ff800007ff
DATA ·domUniThreshD+16(SB)/8, $0x800007ff800007ff
DATA ·domUniThreshD+24(SB)/8, $0x800007ff800007ff
GLOBL ·domUniThreshD(SB), RODATA|NOPTR, $32
DATA ·domUniMask3F00D+0(SB)/8, $0x3f0000003f00
DATA ·domUniMask3F00D+8(SB)/8, $0x3f0000003f00
DATA ·domUniMask3F00D+16(SB)/8, $0x3f0000003f00
DATA ·domUniMask3F00D+24(SB)/8, $0x3f0000003f00
GLOBL ·domUniMask3F00D(SB), RODATA|NOPTR, $32
DATA ·domUniMask3F0000D+0(SB)/8, $0x3f0000003f0000
DATA ·domUniMask3F0000D+8(SB)/8, $0x3f0000003f0000
DATA ·domUniMask3F0000D+16(SB)/8, $0x3f0000003f0000
DATA ·domUniMask3F0000D+24(SB)/8, $0x3f0000003f0000
GLOBL ·domUniMask3F0000D(SB), RODATA|NOPTR, $32
DATA ·domUniBaseD+0(SB)/8, $0x8080e0008080e0
DATA ·domUniBaseD+8(SB)/8, $0x8080e0008080e0
DATA ·domUniBaseD+16(SB)/8, $0x8080e0008080e0
DATA ·domUniBaseD+24(SB)/8, $0x8080e0008080e0
GLOBL ·domUniBaseD(SB), RODATA|NOPTR, $32
DATA ·domUniPackY+0(SB)/8, $0x8080060504020100
DATA ·domUniPackY+8(SB)/8, $0x8080808080808080
DATA ·domUniPackY+16(SB)/8, $0x8080060504020100
DATA ·domUniPackY+24(SB)/8, $0x8080808080808080
GLOBL ·domUniPackY(SB), RODATA|NOPTR, $32
