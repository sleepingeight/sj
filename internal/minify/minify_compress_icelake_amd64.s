//go:build amd64

#include "textflag.h"

// Icelake (AVX-512F/BW/VBMI/VBMI2) minify compress kernels. Each
// 64-byte block is classified with 512-bit compares and compressed with
// VPCOMPRESSB under a 64-bit opmask.

// func minifyCompress64Icelake(dst []byte, src []byte, drop uint64) uintptr
TEXT ·minifyCompress64Icelake(SB), NOSPLIT, $0-64
	MOVQ dst+0(FP), DI
	MOVQ src+24(FP), SI
	MOVQ drop+48(FP), DX
	VMOVDQU64 (SI), Z0
	MOVQ DX, AX
	NOTQ AX
	KMOVQ AX, K1
	VPCOMPRESSB.Z Z0, K1, Z5
	VMOVDQU64 Z5, (DI)
	POPCNTQ AX, AX
	VZEROUPPER
	MOVQ AX, ret+56(FP)
	RET

// func minifyBlocks64Icelake(src *byte, dst *byte, blocks uintptr, state uintptr) (written uintptr, newState uintptr)
TEXT ·minifyBlocks64Icelake(SB), NOSPLIT, $0-48
	MOVQ src+0(FP), SI
	MOVQ dst+8(FP), DI
	MOVQ blocks+16(FP), R12
	MOVQ state+24(FP), AX
	MOVQ AX, R10
	ANDQ $1, R10
	NEGQ R10
	SHRQ $1, AX
	ANDQ $1, AX
	MOVQ AX, R11
	XORQ R13, R13
	TESTQ R12, R12
	JZ icBlocksReturn
	VMOVDQU64 ·minifyQuoteZ(SB), Z1
	VMOVDQU64 ·minifyBackslashZ(SB), Z2
	VMOVDQU64 ·minifyWSZ(SB), Z3

icBlocksLoop:
	VMOVDQU64 (SI), Z0
	VPCMPEQB Z1, Z0, K1
	KMOVQ K1, AX
	VPCMPEQB Z2, Z0, K2
	KMOVQ K2, BX
	VPSHUFB Z0, Z3, Z4
	VPCMPEQB Z4, Z0, K3
	KMOVQ K3, CX

	// Escape handling and real-quote mask.
	TESTQ BX, BX
	JZ icNoBackslash
	MOVQ R11, R15
	MOVQ BX, DX
	MOVQ R15, R8
	NOTQ R8
	ANDQ R8, DX
	MOVQ DX, R8
	SHLQ $1, R8
	MOVQ $0xaaaaaaaaaaaaaaaa, R9
	ORQ R9, R8
	SUBQ DX, R8
	XORQ R9, R8
	MOVQ R8, R9
	ANDQ BX, R9
	SHRQ $63, R9
	ORQ R15, BX
	XORQ R8, BX
	NOTQ BX
	ANDQ BX, AX
	MOVQ R9, R11
	JMP icQuotes
icNoBackslash:
	MOVQ R11, R15
	NOTQ R15
	ANDQ R15, AX
	XORQ R11, R11

icQuotes:
	TESTQ AX, AX
	JZ icNoQuotes
	MOVQ AX, DX
	MOVQ DX, R8
	SHLQ $1, R8
	XORQ R8, DX
	MOVQ DX, R8
	SHLQ $2, R8
	XORQ R8, DX
	MOVQ DX, R8
	SHLQ $4, R8
	XORQ R8, DX
	MOVQ DX, R8
	SHLQ $8, R8
	XORQ R8, DX
	MOVQ DX, R8
	SHLQ $16, R8
	XORQ R8, DX
	MOVQ DX, R8
	SHLQ $32, R8
	XORQ R8, DX
	XORQ R10, DX
	MOVQ DX, R10
	SARQ $63, R10
	XORQ AX, DX
	NOTQ DX
	ANDQ CX, DX
	JMP icDrop
icNoQuotes:
	MOVQ R10, R8
	NOTQ R8
	MOVQ CX, DX
	ANDQ R8, DX

icDrop:
	TESTQ DX, DX
	JZ icStoreAll
	CMPQ DX, $-1
	JE icNext
	MOVQ DX, AX
	NOTQ AX
	KMOVQ AX, K1
	VPCOMPRESSB.Z Z0, K1, Z5
	VMOVDQU64 Z5, (DI)
	POPCNTQ DX, AX
	MOVQ $64, R15
	SUBQ AX, R15
	ADDQ R15, DI
	ADDQ R15, R13
	JMP icNext

icStoreAll:
	VMOVDQU64 Z0, (DI)
	ADDQ $64, DI
	ADDQ $64, R13

icNext:
	ADDQ $64, SI
	SUBQ $1, R12
	JNZ icBlocksLoop

icBlocksReturn:
	VZEROUPPER
	MOVQ R13, written+32(FP)
	MOVQ R10, AX
	ANDQ $1, AX
	MOVQ R11, BX
	SHLQ $1, BX
	ORQ BX, AX
	MOVQ AX, newState+40(FP)
	RET
