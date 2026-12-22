//go:build amd64

#include "textflag.h"

// func x86CPUID(eax, ecx uint32) (eaxOut, ebxOut, ecxOut, edxOut uint32)
TEXT ·x86CPUID(SB), NOSPLIT, $0-24
	MOVL eax+0(FP), AX
	MOVL ecx+4(FP), CX
	CPUID
	MOVL AX, eaxOut+8(FP)
	MOVL BX, ebxOut+12(FP)
	MOVL CX, ecxOut+16(FP)
	MOVL DX, edxOut+20(FP)
	RET

// func x86XGETBV() (eaxOut, edxOut uint32)
TEXT ·x86XGETBV(SB), NOSPLIT, $0-8
	XORL CX, CX
	BYTE $0x0F
	BYTE $0x01
	BYTE $0xD0
	MOVL AX, eaxOut+0(FP)
	MOVL DX, edxOut+4(FP)
	RET
