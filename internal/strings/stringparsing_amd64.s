#include "textflag.h"

// ---------------------------------------------------------------------------
// Shared byte-broadcast constants for the x86 string kernels (64 bytes each,
// so SSE, AVX2, and AVX-512 loads can all read from the same symbols).
// ---------------------------------------------------------------------------

DATA ·x86VecQuote+0(SB)/8, $0x2222222222222222
DATA ·x86VecQuote+8(SB)/8, $0x2222222222222222
DATA ·x86VecQuote+16(SB)/8, $0x2222222222222222
DATA ·x86VecQuote+24(SB)/8, $0x2222222222222222
DATA ·x86VecQuote+32(SB)/8, $0x2222222222222222
DATA ·x86VecQuote+40(SB)/8, $0x2222222222222222
DATA ·x86VecQuote+48(SB)/8, $0x2222222222222222
DATA ·x86VecQuote+56(SB)/8, $0x2222222222222222
GLOBL ·x86VecQuote(SB), RODATA|NOPTR, $64

DATA ·x86VecBackslash+0(SB)/8, $0x5c5c5c5c5c5c5c5c
DATA ·x86VecBackslash+8(SB)/8, $0x5c5c5c5c5c5c5c5c
DATA ·x86VecBackslash+16(SB)/8, $0x5c5c5c5c5c5c5c5c
DATA ·x86VecBackslash+24(SB)/8, $0x5c5c5c5c5c5c5c5c
DATA ·x86VecBackslash+32(SB)/8, $0x5c5c5c5c5c5c5c5c
DATA ·x86VecBackslash+40(SB)/8, $0x5c5c5c5c5c5c5c5c
DATA ·x86VecBackslash+48(SB)/8, $0x5c5c5c5c5c5c5c5c
DATA ·x86VecBackslash+56(SB)/8, $0x5c5c5c5c5c5c5c5c
GLOBL ·x86VecBackslash(SB), RODATA|NOPTR, $64

DATA ·x86VecE0+0(SB)/8, $0xe0e0e0e0e0e0e0e0
DATA ·x86VecE0+8(SB)/8, $0xe0e0e0e0e0e0e0e0
DATA ·x86VecE0+16(SB)/8, $0xe0e0e0e0e0e0e0e0
DATA ·x86VecE0+24(SB)/8, $0xe0e0e0e0e0e0e0e0
DATA ·x86VecE0+32(SB)/8, $0xe0e0e0e0e0e0e0e0
DATA ·x86VecE0+40(SB)/8, $0xe0e0e0e0e0e0e0e0
DATA ·x86VecE0+48(SB)/8, $0xe0e0e0e0e0e0e0e0
DATA ·x86VecE0+56(SB)/8, $0xe0e0e0e0e0e0e0e0
GLOBL ·x86VecE0(SB), RODATA|NOPTR, $64

// ---------------------------------------------------------------------------
// Westmere (SSE4.2) copyAndFind32/copyAndFind64.
// Control bytes are bytes < 0x20, equivalently bytes whose top three bits
// are zero: ((b & 0xE0) == 0).
// ---------------------------------------------------------------------------

// func copyAndFind32WestmereASM(src *byte, dst *byte, out *stringChunkMasks)
TEXT ·copyAndFind32WestmereASM(SB), NOSPLIT, $0-24
	MOVQ src+0(FP), R8
	MOVQ dst+8(FP), R9
	MOVQ out+16(FP), R10
	MOVOU (R8), X0
	MOVOU 16(R8), X1
	MOVOU X0, (R9)
	MOVOU X1, 16(R9)
	MOVOU ·x86VecBackslash(SB), X2
	MOVOU ·x86VecE0(SB), X3
	PXOR X6, X6

	MOVOU X0, X4
	PCMPEQB X2, X4
	PMOVMSKB X4, AX
	MOVOU X1, X5
	PCMPEQB X2, X5
	PMOVMSKB X5, DI
	SHLQ $16, DI
	ORQ DI, AX

	PAND X3, X0
	PCMPEQB X6, X0
	PMOVMSKB X0, BX
	PAND X3, X1
	PCMPEQB X6, X1
	PMOVMSKB X1, DI
	SHLQ $16, DI
	ORQ DI, BX

	MOVQ AX, 0(R10)
	MOVQ BX, 8(R10)
	RET

// func copyAndFind64WestmereASM(src *byte, dst *byte, out *stringChunkMasks) int
TEXT ·copyAndFind64WestmereASM(SB), NOSPLIT, $0-32
	MOVQ src+0(FP), R8
	MOVQ dst+8(FP), R9
	MOVQ out+16(FP), R10
	MOVOU (R8), X0
	MOVOU 16(R8), X1
	MOVOU X0, (R9)
	MOVOU X1, 16(R9)
	MOVOU ·x86VecBackslash(SB), X2
	MOVOU ·x86VecE0(SB), X3
	PXOR X6, X6

	MOVOU X0, X4
	PCMPEQB X2, X4
	PMOVMSKB X4, AX
	MOVOU X1, X5
	PCMPEQB X2, X5
	PMOVMSKB X5, DI
	SHLQ $16, DI
	ORQ DI, AX

	PAND X3, X0
	PCMPEQB X6, X0
	PMOVMSKB X0, BX
	PAND X3, X1
	PCMPEQB X6, X1
	PMOVMSKB X1, DI
	SHLQ $16, DI
	ORQ DI, BX

	MOVQ AX, DI
	ORQ BX, DI
	TESTQ DI, DI
	JNZ firstHalf

	MOVOU 32(R8), X0
	MOVOU 48(R8), X1
	MOVOU X0, 32(R9)
	MOVOU X1, 48(R9)
	MOVOU X0, X4
	PCMPEQB X2, X4
	PMOVMSKB X4, DI
	MOVOU X1, X5
	PCMPEQB X2, X5
	PMOVMSKB X5, SI
	SHLQ $16, SI
	ORQ SI, DI
	SHLQ $32, DI
	ORQ DI, AX

	PAND X3, X0
	PCMPEQB X6, X0
	PMOVMSKB X0, DI
	PAND X3, X1
	PCMPEQB X6, X1
	PMOVMSKB X1, SI
	SHLQ $16, SI
	ORQ SI, DI
	SHLQ $32, DI
	ORQ DI, BX

	MOVQ AX, 0(R10)
	MOVQ BX, 8(R10)
	MOVQ $64, AX
	MOVQ AX, ret+24(FP)
	RET

firstHalf:
	MOVQ AX, 0(R10)
	MOVQ BX, 8(R10)
	MOVQ $32, AX
	MOVQ AX, ret+24(FP)
	RET

// ---------------------------------------------------------------------------
// Haswell (AVX2) copyAndFind32/copyAndFind64.
// ---------------------------------------------------------------------------

// func copyAndFind32HaswellASM(src *byte, dst *byte, out *stringChunkMasks)
TEXT ·copyAndFind32HaswellASM(SB), NOSPLIT, $0-24
	MOVQ src+0(FP), R8
	MOVQ dst+8(FP), R9
	MOVQ out+16(FP), R10
	VMOVDQU (R8), Y0
	VMOVDQU Y0, (R9)
	VMOVDQU ·x86VecBackslash(SB), Y1
	VMOVDQU ·x86VecE0(SB), Y2
	VPXOR Y3, Y3, Y3
	VPCMPEQB Y1, Y0, Y4
	VPMOVMSKB Y4, AX
	VPAND Y2, Y0, Y5
	VPCMPEQB Y3, Y5, Y5
	VPMOVMSKB Y5, BX
	VZEROUPPER
	MOVQ AX, 0(R10)
	MOVQ BX, 8(R10)
	RET

// func copyAndFind64HaswellASM(src *byte, dst *byte, out *stringChunkMasks) int
TEXT ·copyAndFind64HaswellASM(SB), NOSPLIT, $0-32
	MOVQ src+0(FP), R8
	MOVQ dst+8(FP), R9
	MOVQ out+16(FP), R10
	VMOVDQU (R8), Y0
	VMOVDQU Y0, (R9)
	VMOVDQU ·x86VecBackslash(SB), Y1
	VMOVDQU ·x86VecE0(SB), Y2
	VPXOR Y3, Y3, Y3
	VPCMPEQB Y1, Y0, Y4
	VPMOVMSKB Y4, AX
	VPAND Y2, Y0, Y5
	VPCMPEQB Y3, Y5, Y5
	VPMOVMSKB Y5, BX
	MOVQ AX, DI
	ORQ BX, DI
	TESTQ DI, DI
	JNZ haswellFirst

	VMOVDQU 32(R8), Y0
	VMOVDQU Y0, 32(R9)
	VPCMPEQB Y1, Y0, Y4
	VPMOVMSKB Y4, CX
	SHLQ $32, CX
	ORQ CX, AX
	VPAND Y2, Y0, Y5
	VPCMPEQB Y3, Y5, Y5
	VPMOVMSKB Y5, DX
	SHLQ $32, DX
	ORQ DX, BX
	VZEROUPPER
	MOVQ AX, 0(R10)
	MOVQ BX, 8(R10)
	MOVQ $64, AX
	MOVQ AX, ret+24(FP)
	RET

haswellFirst:
	VZEROUPPER
	MOVQ AX, 0(R10)
	MOVQ BX, 8(R10)
	MOVQ $32, AX
	MOVQ AX, ret+24(FP)
	RET

// ---------------------------------------------------------------------------
// Icelake (AVX-512VL/BW) copyAndFind32/copyAndFind64. The 32-byte form is
// used for both halves of the 64-byte scan so a first-half event never
// writes the second half of the destination.
// ---------------------------------------------------------------------------

// func copyAndFind32IcelakeASM(src *byte, dst *byte, out *stringChunkMasks)
TEXT ·copyAndFind32IcelakeASM(SB), NOSPLIT, $0-24
	MOVQ src+0(FP), R8
	MOVQ dst+8(FP), R9
	MOVQ out+16(FP), R10
	VMOVDQU64 (R8), Y0
	VMOVDQU64 Y0, (R9)
	VMOVDQU64 ·x86VecBackslash(SB), Y1
	VMOVDQU64 ·x86VecE0(SB), Y2
	VPXORQ Y3, Y3, Y3
	VPCMPEQB Y1, Y0, K1
	VPANDQ Y2, Y0, Y5
	VPCMPEQB Y3, Y5, K2
	KMOVD K1, AX
	KMOVD K2, BX
	VZEROUPPER
	MOVQ AX, 0(R10)
	MOVQ BX, 8(R10)
	RET

// func copyAndFind64IcelakeASM(src *byte, dst *byte, out *stringChunkMasks) int
TEXT ·copyAndFind64IcelakeASM(SB), NOSPLIT, $0-32
	MOVQ src+0(FP), R8
	MOVQ dst+8(FP), R9
	MOVQ out+16(FP), R10
	VMOVDQU64 (R8), Y0
	VMOVDQU64 Y0, (R9)
	VMOVDQU64 ·x86VecBackslash(SB), Y1
	VMOVDQU64 ·x86VecE0(SB), Y2
	VPXORQ Y3, Y3, Y3
	VPCMPEQB Y1, Y0, K1
	VPANDQ Y2, Y0, Y5
	VPCMPEQB Y3, Y5, K2
	KMOVD K1, AX
	KMOVD K2, BX
	MOVQ AX, DI
	ORQ BX, DI
	TESTQ DI, DI
	JNZ icelakeFirst

	VMOVDQU64 32(R8), Y0
	VMOVDQU64 Y0, 32(R9)
	VPCMPEQB Y1, Y0, K1
	VPANDQ Y2, Y0, Y5
	VPCMPEQB Y3, Y5, K2
	KMOVD K1, CX
	SHLQ $32, CX
	ORQ CX, AX
	KMOVD K2, DX
	SHLQ $32, DX
	ORQ DX, BX
	VZEROUPPER
	MOVQ AX, 0(R10)
	MOVQ BX, 8(R10)
	MOVQ $64, AX
	MOVQ AX, ret+24(FP)
	RET

icelakeFirst:
	VZEROUPPER
	MOVQ AX, 0(R10)
	MOVQ BX, 8(R10)
	MOVQ $32, AX
	MOVQ AX, ret+24(FP)
	RET

// ---------------------------------------------------------------------------
// decodeBodyInPlace: mode 0 = Westmere (SSE 16-byte scan), mode 1 = Haswell
// (AVX2 32-byte scan), mode 2 = Icelake (AVX-512 64-byte scan). The scalar
// escape decoder is shared. It decodes simple escapes and BMP/UTF-16
// \uXXXX escapes, and bails (status != 0) on controls, invalid hex, lone
// surrogates, or truncated escapes.
// ---------------------------------------------------------------------------

// func decodeBodyInPlaceX86ASM(src *byte, rawLen int, mode int) (int, int)
TEXT ·decodeBodyInPlaceX86ASM(SB), NOSPLIT, $0-40
	MOVQ src+0(FP), R8
	MOVQ rawLen+8(FP), AX
	LEAQ (R8)(AX*1), R11
	MOVQ R8, R9
	MOVQ R8, R10
	MOVQ $·simpleEscapeTable(SB), R13
	MOVQ $·hexDecode32(SB), R14
	MOVQ mode+16(FP), R15
	CMPQ R15, $1
	JEQ dbDispatch32
	CMPQ R15, $2
	JEQ dbDispatch64
	JMP dbDispatch16

dbDispatch16:
	MOVOU ·x86VecBackslash(SB), X5
	MOVOU ·x86VecE0(SB), X6
	PXOR X7, X7
	JMP dbLoop16

dbDispatch32:
	VMOVDQU ·x86VecBackslash(SB), Y5
	VMOVDQU ·x86VecE0(SB), Y6
	VPXOR Y7, Y7, Y7
	JMP dbLoop32

dbDispatch64:
	VMOVDQU64 ·x86VecBackslash(SB), Z5
	VMOVDQU64 ·x86VecE0(SB), Z6
	VPXORQ Z7, Z7, Z7
	JMP dbLoop64

dbLoop16:
	MOVQ R11, AX
	SUBQ R10, AX
	CMPQ AX, $16
	JLT dbScalarTop
	MOVOU (R10), X0
	MOVOU X0, X1
	PCMPEQB X5, X1
	MOVOU X0, X2
	PAND X6, X2
	PCMPEQB X7, X2
	POR X2, X1
	PMOVMSKB X1, AX
	TESTL AX, AX
	JNZ dbScalarTop
	MOVOU X0, (R9)
	ADDQ $16, R10
	ADDQ $16, R9
	JMP dbLoop16

dbLoop32:
	MOVQ R11, AX
	SUBQ R10, AX
	CMPQ AX, $32
	JLT dbScalarTop
	VMOVDQU (R10), Y0
	VPCMPEQB Y5, Y0, Y1
	VPAND Y6, Y0, Y2
	VPCMPEQB Y7, Y2, Y2
	VPOR Y1, Y2, Y1
	VPMOVMSKB Y1, AX
	TESTL AX, AX
	JNZ dbScalarTop
	VMOVDQU Y0, (R9)
	ADDQ $32, R10
	ADDQ $32, R9
	JMP dbLoop32

dbLoop64:
	MOVQ R11, AX
	SUBQ R10, AX
	CMPQ AX, $64
	JLT dbScalarTop
	VMOVDQU64 (R10), Z0
	VPCMPEQB Z5, Z0, K1
	VPANDQ Z6, Z0, Z2
	VPCMPEQB Z7, Z2, K2
	KORQ K1, K2, K3
	KMOVQ K3, AX
	TESTQ AX, AX
	JNZ dbScalarTop
	VMOVDQU64 Z0, (R9)
	ADDQ $64, R10
	ADDQ $64, R9
	JMP dbLoop64

dbResume:
	CMPQ R15, $0
	JEQ dbLoop16
	CMPQ R15, $1
	JEQ dbLoop32
	JMP dbLoop64

dbScalarTop:
	CMPQ R10, R11
	JGE dbDone
	MOVBLZX (R10), AX
	CMPL AX, $92
	JEQ dbEscape
	CMPL AX, $32
	JLT dbBail
	MOVB AX, (R9)
	INCQ R10
	INCQ R9
	JMP dbResume

dbEscape:
	MOVQ R11, AX
	SUBQ R10, AX
	CMPQ AX, $6
	JLT dbTrySimple
	MOVBLZX 1(R10), AX
	CMPL AX, $117
	JNE dbTrySimple

dbUnicodeLoop:
	MOVBLZX 2(R10), BX
	MOVBLZX 3(R10), CX
	MOVBLZX 4(R10), DX
	MOVBLZX 5(R10), SI
	SHLL $2, BX
	MOVL (R14)(BX*1), BX
	SHLL $2, CX
	MOVL 1024(R14)(CX*1), CX
	ORL CX, BX
	SHLL $2, DX
	MOVL 2048(R14)(DX*1), DX
	ORL DX, BX
	SHLL $2, SI
	MOVL 3072(R14)(SI*1), SI
	ORL SI, BX
	CMPL BX, $0xFFFF
	JHI dbBail
	MOVL BX, AX
	ANDL $0xF800, AX
	CMPL AX, $0xD800
	JEQ dbSurrogate
	CMPL BX, $0x800
	JLT dbSmallCP
	MOVL BX, AX
	SHRL $12, AX
	ADDL $224, AX
	MOVB AX, (R9)
	MOVL BX, AX
	SHRL $6, AX
	ANDL $0x3F, AX
	ADDL $128, AX
	MOVB AX, 1(R9)
	MOVL BX, AX
	ANDL $0x3F, AX
	ADDL $128, AX
	MOVB AX, 2(R9)
	ADDQ $3, R9
	ADDQ $6, R10
	JMP dbUnicodeNextCheck

dbSmallCP:
	CMPL BX, $0x80
	JGE dbTwoByteCP
	MOVB BX, (R9)
	INCQ R9
	ADDQ $6, R10
	JMP dbUnicodeNextCheck

dbTwoByteCP:
	MOVL BX, AX
	SHRL $6, AX
	ADDL $192, AX
	MOVB AX, (R9)
	MOVL BX, AX
	ANDL $0x3F, AX
	ADDL $128, AX
	MOVB AX, 1(R9)
	ADDQ $2, R9
	ADDQ $6, R10
	JMP dbUnicodeNextCheck

dbSurrogate:
	CMPL BX, $0xDBFF
	JGT dbBail
	MOVQ R11, AX
	SUBQ R10, AX
	CMPQ AX, $12
	JLT dbBail
	MOVBLZX 6(R10), AX
	CMPL AX, $92
	JNE dbBail
	MOVBLZX 7(R10), AX
	CMPL AX, $117
	JNE dbBail
	MOVBLZX 8(R10), AX
	MOVBLZX 9(R10), CX
	MOVBLZX 10(R10), DX
	MOVBLZX 11(R10), SI
	SHLL $2, AX
	MOVL (R14)(AX*1), AX
	SHLL $2, CX
	MOVL 1024(R14)(CX*1), CX
	ORL CX, AX
	SHLL $2, DX
	MOVL 2048(R14)(DX*1), DX
	ORL DX, AX
	SHLL $2, SI
	MOVL 3072(R14)(SI*1), SI
	ORL SI, AX
	SUBL $0xDC00, AX
	CMPL AX, $0x3FF
	JHI dbBail
	SUBL $0xD800, BX
	SHLL $10, BX
	ADDL AX, BX
	ADDL $0x10000, BX
	MOVL BX, AX
	SHRL $18, AX
	ADDL $240, AX
	MOVB AX, (R9)
	MOVL BX, AX
	SHRL $12, AX
	ANDL $0x3F, AX
	ADDL $128, AX
	MOVB AX, 1(R9)
	MOVL BX, AX
	SHRL $6, AX
	ANDL $0x3F, AX
	ADDL $128, AX
	MOVB AX, 2(R9)
	MOVL BX, AX
	ANDL $0x3F, AX
	ADDL $128, AX
	MOVB AX, 3(R9)
	ADDQ $4, R9
	ADDQ $12, R10
	JMP dbUnicodeNextCheck

dbUnicodeNextCheck:
	MOVQ R11, AX
	SUBQ R10, AX
	CMPQ AX, $6
	JLT dbAfterEscape
	MOVBLZX (R10), AX
	CMPL AX, $92
	JNE dbAfterEscape
	MOVBLZX 1(R10), AX
	CMPL AX, $117
	JEQ dbUnicodeLoop

dbAfterEscape:
	JMP dbScalarTop

dbTrySimple:
	LEAQ 1(R10), AX
	CMPQ AX, R11
	JGE dbBail
	MOVBLZX 1(R10), AX
	MOVBLZX (R13)(AX*1), AX
	TESTL AX, AX
	JZ dbBail
	MOVB AX, (R9)
	INCQ R9
	ADDQ $2, R10
	JMP dbResume

dbDone:
	MOVQ R9, AX
	SUBQ R8, AX
	MOVQ AX, ret+24(FP)
	MOVQ $0, BX
	MOVQ BX, ret1+32(FP)
	JMP dbVZero

dbBail:
	MOVQ $0, AX
	MOVQ AX, ret+24(FP)
	MOVQ $1, BX
	MOVQ BX, ret1+32(FP)

dbVZero:
	CMPQ R15, $0
	JEQ dbRet
	VZEROUPPER
dbRet:
	RET

// ---------------------------------------------------------------------------
// decodeUnicodeRun: decodes runs of \uXXXX escapes that yield three-byte
// UTF-8 or surrogate-pair four-byte UTF-8. The table is hexDecode32
// (four rows of 256 uint32, row stride 1024 bytes). Status codes match the
// arm64 kernel: 0 done, 1 bail to the Go slow path at the failing escape,
// 2 output capacity reached.
// ---------------------------------------------------------------------------

// func decodeUnicodeRunX86ASM(b *byte, i int, last int, dst *byte, n int, cap int, tab *uint32) (int, int, int)
TEXT ·decodeUnicodeRunX86ASM(SB), NOSPLIT, $0-80
	MOVQ b+0(FP), R8
	MOVQ i+8(FP), R9
	MOVQ last+16(FP), R10
	MOVQ dst+24(FP), R11
	MOVQ n+32(FP), R12
	MOVQ cap+40(FP), R13
	MOVQ tab+48(FP), R14

urLoop:
	LEAQ 1(R9), AX
	CMPQ AX, R10
	JGE urDone
	MOVBLZX (R8)(R9*1), AX
	CMPL AX, $92
	JNE urDone
	MOVBLZX 1(R8)(R9*1), AX
	CMPL AX, $117
	JNE urDone
	LEAQ 6(R9), AX
	CMPQ AX, R10
	JGT urBail
	LEAQ 4(R12), AX
	CMPQ AX, R13
	JHI urFull

	MOVBLZX 2(R8)(R9*1), BX
	MOVBLZX 3(R8)(R9*1), CX
	MOVBLZX 4(R8)(R9*1), DX
	MOVBLZX 5(R8)(R9*1), DI
	SHLL $2, BX
	MOVL (R14)(BX*1), BX
	SHLL $2, CX
	MOVL 1024(R14)(CX*1), CX
	ORL CX, BX
	SHLL $2, DX
	MOVL 2048(R14)(DX*1), DX
	ORL DX, BX
	SHLL $2, DI
	MOVL 3072(R14)(DI*1), DI
	ORL DI, BX
	MOVL BX, AX
	CMPL AX, $0xFFFF
	JHI urBail
	CMPL AX, $0x800
	JLT urBail
	CMPL AX, $0xD800
	JLT ur3byte
	CMPL AX, $0xDFFF
	JGT ur3byte
	CMPL AX, $0xDBFF
	JGT urBail

	// High surrogate: require a following \u low surrogate.
	LEAQ 12(R9), DI
	CMPQ DI, R10
	JGT urBail
	MOVBLZX 6(R8)(R9*1), DI
	CMPL DI, $92
	JNE urBail
	MOVBLZX 7(R8)(R9*1), DI
	CMPL DI, $117
	JNE urBail

	MOVBLZX 8(R8)(R9*1), BX
	MOVBLZX 9(R8)(R9*1), CX
	MOVBLZX 10(R8)(R9*1), DX
	MOVBLZX 11(R8)(R9*1), DI
	SHLL $2, BX
	MOVL (R14)(BX*1), BX
	SHLL $2, CX
	MOVL 1024(R14)(CX*1), CX
	ORL CX, BX
	SHLL $2, DX
	MOVL 2048(R14)(DX*1), DX
	ORL DX, BX
	SHLL $2, DI
	MOVL 3072(R14)(DI*1), DI
	ORL DI, BX
	CMPL BX, $0xFFFF
	JHI urBail
	CMPL BX, $0xDC00
	JLT urBail
	CMPL BX, $0xDFFF
	JGT urBail

	SUBL $0xD800, AX
	SHLL $10, AX
	SUBL $0xDC00, BX
	ADDL BX, AX
	ADDL $0x10000, AX
	MOVL AX, BX
	SHRL $18, BX
	ADDL $240, BX
	MOVB BX, (R11)(R12*1)
	MOVL AX, BX
	SHRL $12, BX
	ANDL $0x3F, BX
	ADDL $128, BX
	MOVB BX, 1(R11)(R12*1)
	MOVL AX, BX
	SHRL $6, BX
	ANDL $0x3F, BX
	ADDL $128, BX
	MOVB BX, 2(R11)(R12*1)
	MOVL AX, BX
	ANDL $0x3F, BX
	ADDL $128, BX
	MOVB BX, 3(R11)(R12*1)
	ADDQ $4, R12
	ADDQ $12, R9
	JMP urLoop

ur3byte:
	MOVL AX, BX
	SHRL $12, BX
	ADDL $224, BX
	MOVB BX, (R11)(R12*1)
	MOVL AX, BX
	SHRL $6, BX
	ANDL $0x3F, BX
	ADDL $128, BX
	MOVB BX, 1(R11)(R12*1)
	MOVL AX, BX
	ANDL $0x3F, BX
	ADDL $128, BX
	MOVB BX, 2(R11)(R12*1)
	ADDQ $3, R12
	ADDQ $6, R9
	JMP urLoop

urDone:
	MOVQ $0, AX
	JMP urRet
urFull:
	MOVQ $2, AX
	JMP urRet
urBail:
	MOVQ $1, AX
urRet:
	MOVQ R12, ret+56(FP)
	MOVQ R9, ret1+64(FP)
	MOVQ AX, ret2+72(FP)
	RET
