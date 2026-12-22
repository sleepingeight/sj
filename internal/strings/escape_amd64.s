#include "textflag.h"

// escapePlainWestmereASM / escapePlainHaswellASM / escapePlainIcelakeASM
// copy plain bytes from src[0:n] to dst until the first byte that needs
// escaping ('"', '\\', or a control byte below 0x20) or n is exhausted, and
// return the number of plain bytes copied. The caller guarantees dst has
// room for n+16 bytes. Each kernel processes complete 16/32/64-byte chunks,
// then handles the remaining bytes (under one vector) byte by byte, so it
// never reads or writes outside the source range.

// func escapePlainWestmereASM(src *byte, dst *byte, n uintptr) uintptr
TEXT ·escapePlainWestmereASM(SB), NOSPLIT, $0-32
	MOVQ src+0(FP), R8
	MOVQ dst+8(FP), R9
	MOVQ n+16(FP), R10
	XORQ R11, R11
	TESTQ R10, R10
	JZ westRet
	MOVOU ·x86VecQuote(SB), X0
	MOVOU ·x86VecBackslash(SB), X1
	MOVOU ·x86VecE0(SB), X2
	PXOR X3, X3

westLoop:
	CMPQ R10, $16
	JLT westTail
	MOVOU (R8), X4
	MOVOU X4, X5
	PCMPEQB X0, X5
	MOVOU X4, X6
	PCMPEQB X1, X6
	POR X6, X5
	MOVOU X4, X7
	PAND X2, X7
	PCMPEQB X3, X7
	POR X7, X5
	PMOVMSKB X5, AX
	TESTL AX, AX
	JNZ westFound
	MOVOU X4, (R9)
	ADDQ $16, R8
	ADDQ $16, R9
	ADDQ $16, R11
	SUBQ $16, R10
	JMP westLoop

westFound:
	BSFL AX, AX
	MOVOU X4, (R9)
	ADDQ AX, R11
	JMP westRet

westTail:
	TESTQ R10, R10
	JZ westRet
	MOVBLZX (R8), AX
	CMPL AX, $92
	JEQ westRet
	CMPL AX, $34
	JEQ westRet
	CMPL AX, $32
	JLT westRet
	MOVB AX, (R9)
	INCQ R8
	INCQ R9
	INCQ R11
	DECQ R10
	JMP westTail

westRet:
	MOVQ R11, ret+24(FP)
	RET

// func escapePlainHaswellASM(src *byte, dst *byte, n uintptr) uintptr
TEXT ·escapePlainHaswellASM(SB), NOSPLIT, $0-32
	MOVQ src+0(FP), R8
	MOVQ dst+8(FP), R9
	MOVQ n+16(FP), R10
	XORQ R11, R11
	TESTQ R10, R10
	JZ hasRet
	VMOVDQU ·x86VecQuote(SB), Y0
	VMOVDQU ·x86VecBackslash(SB), Y1
	VMOVDQU ·x86VecE0(SB), Y2
	VPXOR Y3, Y3, Y3

hasLoop:
	CMPQ R10, $32
	JLT hasTail16
	VMOVDQU (R8), Y4
	VPCMPEQB Y0, Y4, Y5
	VPCMPEQB Y1, Y4, Y6
	VPOR Y5, Y6, Y5
	VPAND Y2, Y4, Y7
	VPCMPEQB Y3, Y7, Y7
	VPOR Y5, Y7, Y5
	VPMOVMSKB Y5, AX
	TESTL AX, AX
	JNZ hasFound
	VMOVDQU Y4, (R9)
	ADDQ $32, R8
	ADDQ $32, R9
	ADDQ $32, R11
	SUBQ $32, R10
	JMP hasLoop

hasFound:
	BSFL AX, AX
	VMOVDQU Y4, (R9)
	ADDQ AX, R11
	JMP hasRet

hasTail16:
	CMPQ R10, $16
	JLT hasTail
	VMOVDQU (R8), X4
	VPCMPEQB X0, X4, X5
	VPCMPEQB X1, X4, X6
	VPOR X5, X6, X5
	VPAND X2, X4, X7
	VPCMPEQB X3, X7, X7
	VPOR X5, X7, X5
	VPMOVMSKB X5, AX
	TESTL AX, AX
	JNZ hasFound16
	VMOVDQU X4, (R9)
	ADDQ $16, R8
	ADDQ $16, R9
	ADDQ $16, R11
	SUBQ $16, R10
	JMP hasTail

hasFound16:
	BSFL AX, AX
	VMOVDQU X4, (R9)
	ADDQ AX, R11
	JMP hasRet

hasTail:
	TESTQ R10, R10
	JZ hasRet
	MOVBLZX (R8), AX
	CMPL AX, $92
	JEQ hasRet
	CMPL AX, $34
	JEQ hasRet
	CMPL AX, $32
	JLT hasRet
	MOVB AX, (R9)
	INCQ R8
	INCQ R9
	INCQ R11
	DECQ R10
	JMP hasTail

hasRet:
	VZEROUPPER
	MOVQ R11, ret+24(FP)
	RET

// func escapePlainIcelakeASM(src *byte, dst *byte, n uintptr) uintptr
TEXT ·escapePlainIcelakeASM(SB), NOSPLIT, $0-32
	MOVQ src+0(FP), R8
	MOVQ dst+8(FP), R9
	MOVQ n+16(FP), R10
	XORQ R11, R11
	TESTQ R10, R10
	JZ iceRet
	VMOVDQU64 ·x86VecQuote(SB), Z0
	VMOVDQU64 ·x86VecBackslash(SB), Z1
	VMOVDQU64 ·x86VecE0(SB), Z2
	VPXORQ Z3, Z3, Z3

iceLoop:
	CMPQ R10, $64
	JLT iceTail16
	VMOVDQU64 (R8), Z4
	VPCMPEQB Z0, Z4, K1
	VPCMPEQB Z1, Z4, K2
	KORQ K1, K2, K4
	VPANDQ Z2, Z4, Z5
	VPCMPEQB Z3, Z5, K3
	KORQ K4, K3, K4
	KMOVQ K4, AX
	TESTQ AX, AX
	JNZ iceFound
	VMOVDQU64 Z4, (R9)
	ADDQ $64, R8
	ADDQ $64, R9
	ADDQ $64, R11
	SUBQ $64, R10
	JMP iceLoop

iceFound:
	BSFQ AX, AX
	VMOVDQU64 Z4, (R9)
	ADDQ AX, R11
	JMP iceRet

iceTail16:
	CMPQ R10, $16
	JLT iceTail
	VMOVDQU (R8), X4
	VPCMPEQB X0, X4, X5
	VPCMPEQB X1, X4, X6
	VPOR X5, X6, X5
	VPAND X2, X4, X7
	VPCMPEQB X3, X7, X7
	VPOR X5, X7, X5
	VPMOVMSKB X5, AX
	TESTL AX, AX
	JNZ iceFound16
	VMOVDQU X4, (R9)
	ADDQ $16, R8
	ADDQ $16, R9
	ADDQ $16, R11
	SUBQ $16, R10
	JMP iceTail16

iceFound16:
	BSFL AX, AX
	VMOVDQU X4, (R9)
	ADDQ AX, R11
	JMP iceRet

iceTail:
	TESTQ R10, R10
	JZ iceRet
	MOVBLZX (R8), AX
	CMPL AX, $92
	JEQ iceRet
	CMPL AX, $34
	JEQ iceRet
	CMPL AX, $32
	JLT iceRet
	MOVB AX, (R9)
	INCQ R8
	INCQ R9
	INCQ R11
	DECQ R10
	JMP iceTail

iceRet:
	VZEROUPPER
	MOVQ R11, ret+24(FP)
	RET
