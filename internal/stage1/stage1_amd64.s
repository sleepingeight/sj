#include "textflag.h"
#include "utf8_amd64.h"

// C++: src/{westmere,haswell,icelake}.cpp, include/simdjson/{westmere,haswell,icelake}/
// simd.h and bitmask.h (x86-64 stage-1 classification and clean-block scanner).

// SSE4.2/SSSE3 classification of one 16-byte chunk at off(R13).
// Uses constants X0=whitespace table, X1=operator table, X2=0xE0, X3=zero,
// X4=quotes, X5=backslashes, X6=0x20, and scratch X8..X10. X11 accumulates
// the OR of the raw block chunks for the fused UTF-8 ASCII check.
// Accumulates 64-bit masks into R8 (quotes), AX (backslashes), CX
// (whitespace), SI (controls), DX (operators). DI is a scratch mask
// register.
#define SSE_CLASS_CHUNK(off, sh) \
	MOVOU off(R13), X8; \
	POR X8, X11; \
	MOVOU X8, X9; \
	PCMPEQB X4, X9; \
	PMOVMSKB X9, DI; \
	SHLQ $sh, DI; \
	ORQ DI, R8; \
	MOVOU X8, X9; \
	PCMPEQB X5, X9; \
	PMOVMSKB X9, DI; \
	SHLQ $sh, DI; \
	ORQ DI, AX; \
	MOVOU X0, X10; \
	PSHUFB X8, X10; \
	PCMPEQB X8, X10; \
	PMOVMSKB X10, DI; \
	SHLQ $sh, DI; \
	ORQ DI, CX; \
	MOVOU X8, X9; \
	PAND X2, X9; \
	PCMPEQB X3, X9; \
	PMOVMSKB X9, DI; \
	SHLQ $sh, DI; \
	ORQ DI, SI; \
	MOVOU X8, X9; \
	POR X6, X9; \
	MOVOU X1, X10; \
	PSHUFB X8, X10; \
	PCMPEQB X10, X9; \
	PMOVMSKB X9, DI; \
	SHLQ $sh, DI; \
	ORQ DI, DX

// AVX2 classification of one 32-byte chunk at off(R13).
// Uses constants Y0=whitespace table, Y1=operator table, Y2=0xE0, Y3=zero,
// Y4=quotes, Y5=backslashes, Y6=0x20, and scratch Y8..Y10. Y11 accumulates
// the OR of the raw block chunks for the fused UTF-8 ASCII check.
// Accumulates into the same GPR set as SSE_CLASS_CHUNK.
#define AVX2_CLASS_CHUNK(off, sh) \
	VMOVDQU off(R13), Y8; \
	VPOR Y8, Y11, Y11; \
	VPCMPEQB Y4, Y8, Y9; \
	VPMOVMSKB Y9, DI; \
	SHLQ $sh, DI; \
	ORQ DI, R8; \
	VPCMPEQB Y5, Y8, Y9; \
	VPMOVMSKB Y9, DI; \
	SHLQ $sh, DI; \
	ORQ DI, AX; \
	VPSHUFB Y8, Y0, Y9; \
	VPCMPEQB Y8, Y9, Y9; \
	VPMOVMSKB Y9, DI; \
	SHLQ $sh, DI; \
	ORQ DI, CX; \
	VPAND Y2, Y8, Y9; \
	VPCMPEQB Y3, Y9, Y9; \
	VPMOVMSKB Y9, DI; \
	SHLQ $sh, DI; \
	ORQ DI, SI; \
	VPOR Y6, Y8, Y9; \
	VPSHUFB Y8, Y1, Y10; \
	VPCMPEQB Y10, Y9, Y9; \
	VPMOVMSKB Y9, DI; \
	SHLQ $sh, DI; \
	ORQ DI, DX

// AVX2 classifier variants for the clean-block loop. They skip the
// backslash comparison so the loop can test for any backslash in the block
// with a vector OR and VPTEST, and only build the backslash bit mask when
// one is present. Raw block chunks are preserved in Y11 (low) and Y8 (high).
#define AVX2_CLASS_CHUNK_SET_NOBS(off) \
	VMOVDQU off(R13), Y11; \
	VPCMPEQB Y4, Y11, Y9; \
	VPMOVMSKB Y9, R8; \
	VPSHUFB Y11, Y0, Y9; \
	VPCMPEQB Y11, Y9, Y9; \
	VPMOVMSKB Y9, CX; \
	VPAND Y2, Y11, Y9; \
	VPCMPEQB Y3, Y9, Y9; \
	VPMOVMSKB Y9, SI; \
	VPOR Y6, Y11, Y9; \
	VPSHUFB Y11, Y1, Y10; \
	VPCMPEQB Y10, Y9, Y9; \
	VPMOVMSKB Y9, DX

#define AVX2_CLASS_CHUNK_NOBS(off, sh) \
	VMOVDQU off(R13), Y8; \
	VPCMPEQB Y4, Y8, Y9; \
	VPMOVMSKB Y9, DI; \
	SHLQ $sh, DI; \
	ORQ DI, R8; \
	VPSHUFB Y8, Y0, Y9; \
	VPCMPEQB Y8, Y9, Y9; \
	VPMOVMSKB Y9, DI; \
	SHLQ $sh, DI; \
	ORQ DI, CX; \
	VPAND Y2, Y8, Y9; \
	VPCMPEQB Y3, Y9, Y9; \
	VPMOVMSKB Y9, DI; \
	SHLQ $sh, DI; \
	ORQ DI, SI; \
	VPOR Y6, Y8, Y9; \
	VPSHUFB Y8, Y1, Y10; \
	VPCMPEQB Y10, Y9, Y9; \
	VPMOVMSKB Y9, DI; \
	SHLQ $sh, DI; \
	ORQ DI, DX

// First-chunk variants write the mask accumulators directly instead of
// clearing them and shifting by zero.
#define SSE_CLASS_CHUNK_SET(off) \
	MOVOU off(R13), X11; \
	MOVOU X11, X9; \
	PCMPEQB X4, X9; \
	PMOVMSKB X9, R8; \
	MOVOU X11, X9; \
	PCMPEQB X5, X9; \
	PMOVMSKB X9, AX; \
	MOVOU X0, X10; \
	PSHUFB X11, X10; \
	PCMPEQB X11, X10; \
	PMOVMSKB X10, CX; \
	MOVOU X11, X9; \
	PAND X2, X9; \
	PCMPEQB X3, X9; \
	PMOVMSKB X9, SI; \
	MOVOU X11, X9; \
	POR X6, X9; \
	MOVOU X1, X10; \
	PSHUFB X11, X10; \
	PCMPEQB X10, X9; \
	PMOVMSKB X9, DX

#define AVX2_CLASS_CHUNK_SET(off) \
	VMOVDQU off(R13), Y11; \
	VPCMPEQB Y4, Y11, Y9; \
	VPMOVMSKB Y9, R8; \
	VPCMPEQB Y5, Y11, Y9; \
	VPMOVMSKB Y9, AX; \
	VPSHUFB Y11, Y0, Y9; \
	VPCMPEQB Y11, Y9, Y9; \
	VPMOVMSKB Y9, CX; \
	VPAND Y2, Y11, Y9; \
	VPCMPEQB Y3, Y9, Y9; \
	VPMOVMSKB Y9, SI; \
	VPOR Y6, Y11, Y9; \
	VPSHUFB Y11, Y1, Y10; \
	VPCMPEQB Y10, Y9, Y9; \
	VPMOVMSKB Y9, DX

// Shared AVX2 clean-block loop pieces for the four validation and brace modes.
#define AVX2_CLASSIFY_BLOCK(HAVE_BS) \
	AVX2_CLASS_CHUNK_SET_NOBS(0); \
	AVX2_CLASS_CHUNK_NOBS(32, 32); \
	VPCMPEQB Y5, Y11, Y9; \
	VPCMPEQB Y5, Y8, Y10; \
	VPOR Y10, Y9, Y10; \
	VPTEST Y10, Y10; \
	JNZ HAVE_BS

// Quote prefix XOR and the outside mask (R10 inside, R11 outside).
#define AVX2_QUOTES_PREFIX \
	VMOVQ R8, X8; \
	PCLMULQDQ $0, ·onesVec16(SB), X8; \
	VMOVQ X8, R10; \
	XORQ R8, R10; \
	XORQ 8(SP), R10; \
	MOVQ R10, R11; \
	NOTQ R11

#define AVX2_ERROR_CONTROLS \
	ANDNQ CX, R10, DI; \
	NOTQ DI; \
	ANDQ SI, DI; \
	MOVQ AX, SI; \
	ANDQ R11, SI; \
	ORQ SI, DI; \
	JNZ returnRestoreCarry; \
	ORQ AX, 96(SP)

#define AVX2_ERROR_FULL \
	ANDNQ CX, R10, DI; \
	NOTQ DI; \
	ANDQ SI, DI; \
	MOVQ AX, SI; \
	ANDQ R11, SI; \
	ORQ SI, DI; \
	JNZ returnRestoreCarry; \
	ORQ AX, 96(SP)

// Compute the next state and the structural mask for a block when the
// caller does not record brace masks. R8 is unescaped quotes, DX is the
// operator mask on entry and the structural mask on exit.
#define AVX2_SCALAR_NOBRACE \
	XORQ R8, R10; \
	SARQ $63, R10; \
	MOVQ R10, 8(SP); \
	MOVQ R8, AX; \
	ORQ CX, AX; \
	ORQ DX, AX; \
	ANDNQ R11, AX, AX; \
	MOVQ AX, DI; \
	SHLQ $1, DI; \
	ANDNQ AX, DI, DI; \
	ANDQ 16(SP), DI; \
	SHRQ $63, AX; \
	NOTQ AX; \
	MOVQ AX, 16(SP); \
	ANDQ R11, DX; \
	ORQ R8, DX; \
	ORQ DI, DX

// Same output plus the two-word brace record. The brace mask is derived
// from the operator mask before DX becomes the structural mask.
#define AVX2_SCALAR_BRACE \
	XORQ R8, R10; \
	SARQ $63, R10; \
	MOVQ R10, 8(SP); \
	MOVQ R8, AX; \
	ORQ CX, AX; \
	ORQ DX, AX; \
	ANDNQ R11, AX, AX; \
	MOVQ AX, DI; \
	SHLQ $1, DI; \
	ANDNQ AX, DI, DI; \
	ANDQ 16(SP), DI; \
	SHRQ $63, AX; \
	NOTQ AX; \
	MOVQ AX, 16(SP); \
	VMOVDQU (R13), Y8; \
	VPSHUFB Y8, Y13, Y10; \
	VPMOVMSKB Y10, SI; \
	VMOVDQU 32(R13), Y8; \
	VPSHUFB Y8, Y13, Y10; \
	VPMOVMSKB Y10, AX; \
	SHLQ $32, AX; \
	ORQ AX, SI; \
	ANDQ DX, SI; \
	ANDQ R11, SI; \
	ANDQ R11, DX; \
	ORQ R8, DX; \
	ORQ DI, DX; \
	MOVQ 24(SP), AX; \
	MOVQ DX, 0(AX); \
	MOVQ SI, 8(AX); \
	ADDQ $16, AX; \
	MOVQ AX, 24(SP)

#define AVX2_UTF8_CHECK(NONASCII, ASC_ERR) \
	VPTEST Y11, Y12; \
	JNZ NONASCII; \
	BTRQ $1, R14; \
	JCS ASC_ERR

// func classifyBlock64PackedSSE(src *byte, dst *packedBlockMasks)
TEXT ·classifyBlock64PackedSSE(SB), NOSPLIT, $0-16
	MOVQ src+0(FP), R13
	MOVQ dst+8(FP), R12
	MOVQ $·wsTable16(SB), AX
	MOVOU (AX), X0
	MOVQ $·opTable16(SB), AX
	MOVOU (AX), X1
	MOVQ $·e0Vec16(SB), AX
	MOVOU (AX), X2
	PXOR X3, X3
	MOVQ $·quoteVec16(SB), AX
	MOVOU (AX), X4
	MOVQ $·backslashVec16(SB), AX
	MOVOU (AX), X5
	MOVQ $·spaceVec16(SB), AX
	MOVOU (AX), X6
	SSE_CLASS_CHUNK_SET(0)
	SSE_CLASS_CHUNK(16, 16)
	SSE_CLASS_CHUNK(32, 32)
	SSE_CLASS_CHUNK(48, 48)
	MOVQ SI, DI
	NOTQ DI
	ANDQ DI, DX
	MOVQ R8, 0(R12)
	MOVQ AX, 8(R12)
	MOVQ CX, 16(R12)
	MOVQ DX, 24(R12)
	MOVQ SI, 32(R12)
	RET

// func classifyBlock64PackedAVX2(src *byte, dst *packedBlockMasks)
TEXT ·classifyBlock64PackedAVX2(SB), NOSPLIT, $0-16
	MOVQ src+0(FP), R13
	MOVQ dst+8(FP), R12
	MOVQ $·wsTable32(SB), AX
	VMOVDQU (AX), Y0
	MOVQ $·opTable32(SB), AX
	VMOVDQU (AX), Y1
	MOVQ $·e0Vec32(SB), AX
	VMOVDQU (AX), Y2
	VPXOR Y3, Y3, Y3
	MOVQ $·quoteVec32(SB), AX
	VMOVDQU (AX), Y4
	MOVQ $·backslashVec32(SB), AX
	VMOVDQU (AX), Y5
	MOVQ $·spaceVec32(SB), AX
	VMOVDQU (AX), Y6
	AVX2_CLASS_CHUNK_SET(0)
	AVX2_CLASS_CHUNK(32, 32)
	MOVQ SI, DI
	NOTQ DI
	ANDQ DI, DX
	MOVQ R8, 0(R12)
	MOVQ AX, 8(R12)
	MOVQ CX, 16(R12)
	MOVQ DX, 24(R12)
	MOVQ SI, 32(R12)
	VZEROUPPER
	RET

// func classifyBlock64PackedAVX512(src *byte, dst *packedBlockMasks)
TEXT ·classifyBlock64PackedAVX512(SB), NOSPLIT, $0-16
	MOVQ src+0(FP), R13
	MOVQ dst+8(FP), R12
	MOVQ $·wsTable64(SB), AX
	VMOVDQU64 (AX), Z0
	MOVQ $·opTable64(SB), AX
	VMOVDQU64 (AX), Z1
	MOVQ $·e0Vec64(SB), AX
	VMOVDQU64 (AX), Z2
	VPXORD Z3, Z3, Z3
	MOVQ $·quoteVec64(SB), AX
	VMOVDQU64 (AX), Z4
	MOVQ $·backslashVec64(SB), AX
	VMOVDQU64 (AX), Z5
	MOVQ $·spaceVec64(SB), AX
	VMOVDQU64 (AX), Z6
	VMOVDQU64 (R13), Z8
	VPCMPEQB Z4, Z8, K1
	KMOVQ K1, R8
	VPCMPEQB Z5, Z8, K2
	KMOVQ K2, AX
	VPSHUFB Z8, Z0, Z9
	VPCMPEQB Z8, Z9, K3
	KMOVQ K3, CX
	VPANDD Z2, Z8, Z9
	VPCMPEQB Z3, Z9, K4
	KMOVQ K4, SI
	VPORD Z6, Z8, Z9
	VPSHUFB Z8, Z1, Z10
	VPCMPEQB Z10, Z9, K5
	KMOVQ K5, DX
	MOVQ SI, DI
	NOTQ DI
	ANDQ DI, DX
	MOVQ R8, 0(R12)
	MOVQ AX, 8(R12)
	MOVQ CX, 16(R12)
	MOVQ DX, 24(R12)
	MOVQ SI, 32(R12)
	VZEROUPPER
	RET

// Tier values other than 1 (Westmere), 2 (Haswell), and 3 (Icelake) return
// without consuming blocks so an invalid tier can never execute AVX-512 on an
// unsupported CPU.
//
// func scanCleanBlocks64X86(src *byte, dst *uint32, blocks, state, base uintptr, vstate *uint64, braceOut *uint64, tier uintptr) (consumed, written, newState uintptr)
//
// When vstate is non-nil the leaf also validates each committed block with
// the lookup4 check, carrying prev1, error, and prev-incomplete in
// vstate[0..5]. newState bit 2 (value 4) reports whether the UTF-8 error
// accumulator is non-zero, and bit 4 (value 16) reports a backslash in a
// committed block. Escape carry and backslash flags from a stopped block are
// not committed.
//
// Local frame layout:
//   8(SP)  inString mask (0 or -1)
//  16(SP)  prevScalar allow mask (all ones unless bit 0 of a scalar start must clear)
//  24(SP)  current braceOut pointer
//  48(SP)  initial dst pointer
//  56(SP)  tier
//  80(SP)  vstate pointer (0 when UTF-8 validation is disabled)
//  88(SP)  escape carry saved at the start of the current block
//  96(SP)  OR of backslash masks from committed blocks
//
// R13 is the current source pointer, BX the destination pointer, R12 the
// remaining block count, and R15 the current structural base offset. R14 is
// a flag word: bit 0 is the sticky UTF-8 error, bit 1 the previous-incomplete
// flag. R9 caches the committed escape carry and 88(SP) preserves the incoming
// carry for a block that fails before commit. 96(SP) accumulates backslash bits
// from committed blocks so newState can report sawBackslash. Classification
// leaves quotes in R8, whitespace in CX, operators in DX, and controls in SI.
// The SSE and AVX-512 loops also build the backslash mask in AX; the AVX2 loops
// test backslashes in vectors and build AX only when a block contains one. The
// AVX2 loops reuse SI for the brace mask when recording brace output.
//
// Each tier has its own block loop so the hot path has no per-block tier
// dispatch. The AVX2 loops are also split by UTF-8 validation and brace
// output mode. Cold handlers live outside the hot loop bodies.

// Emit up to 12 structural indexes unconditionally, then loop for any
// remaining set bits. Writes beyond the actual mask count stay inside this
// block's 64-entry destination budget and are overwritten or omitted by the
// returned count. Uses BMI1/BMI2.
#define EMIT_INDEXES_BMI_12(done, rem) \
	TESTQ DX, DX; \
	JZ done; \
	POPCNTQ DX, DI; \
	TZCNTQ DX, AX; \
	ADDQ R15, AX; \
	MOVL AX, 0(BX); \
	BLSRQ DX, DX; \
	TZCNTQ DX, AX; \
	ADDQ R15, AX; \
	MOVL AX, 4(BX); \
	BLSRQ DX, DX; \
	TZCNTQ DX, AX; \
	ADDQ R15, AX; \
	MOVL AX, 8(BX); \
	BLSRQ DX, DX; \
	TZCNTQ DX, AX; \
	ADDQ R15, AX; \
	MOVL AX, 12(BX); \
	BLSRQ DX, DX; \
	TZCNTQ DX, AX; \
	ADDQ R15, AX; \
	MOVL AX, 16(BX); \
	BLSRQ DX, DX; \
	TZCNTQ DX, AX; \
	ADDQ R15, AX; \
	MOVL AX, 20(BX); \
	BLSRQ DX, DX; \
	TZCNTQ DX, AX; \
	ADDQ R15, AX; \
	MOVL AX, 24(BX); \
	BLSRQ DX, DX; \
	TZCNTQ DX, AX; \
	ADDQ R15, AX; \
	MOVL AX, 28(BX); \
	BLSRQ DX, DX; \
	TZCNTQ DX, AX; \
	ADDQ R15, AX; \
	MOVL AX, 32(BX); \
	BLSRQ DX, DX; \
	TZCNTQ DX, AX; \
	ADDQ R15, AX; \
	MOVL AX, 36(BX); \
	BLSRQ DX, DX; \
	TZCNTQ DX, AX; \
	ADDQ R15, AX; \
	MOVL AX, 40(BX); \
	BLSRQ DX, DX; \
	TZCNTQ DX, AX; \
	ADDQ R15, AX; \
	MOVL AX, 44(BX); \
	BLSRQ DX, DX; \
	JNZ rem; \
	LEAQ (BX)(DI*4), BX

// Westmere variant without BMI1 (BSF plus a scalar clear-lowest-bit).
#define EMIT_INDEXES_W_12(done, rem) \
	TESTQ DX, DX; \
	JZ done; \
	POPCNTQ DX, DI; \
	BSFQ DX, AX; \
	ADDQ R15, AX; \
	MOVL AX, 0(BX); \
	LEAQ -1(DX), R10; \
	ANDQ R10, DX; \
	BSFQ DX, AX; \
	ADDQ R15, AX; \
	MOVL AX, 4(BX); \
	LEAQ -1(DX), R10; \
	ANDQ R10, DX; \
	BSFQ DX, AX; \
	ADDQ R15, AX; \
	MOVL AX, 8(BX); \
	LEAQ -1(DX), R10; \
	ANDQ R10, DX; \
	BSFQ DX, AX; \
	ADDQ R15, AX; \
	MOVL AX, 12(BX); \
	LEAQ -1(DX), R10; \
	ANDQ R10, DX; \
	BSFQ DX, AX; \
	ADDQ R15, AX; \
	MOVL AX, 16(BX); \
	LEAQ -1(DX), R10; \
	ANDQ R10, DX; \
	BSFQ DX, AX; \
	ADDQ R15, AX; \
	MOVL AX, 20(BX); \
	LEAQ -1(DX), R10; \
	ANDQ R10, DX; \
	BSFQ DX, AX; \
	ADDQ R15, AX; \
	MOVL AX, 24(BX); \
	LEAQ -1(DX), R10; \
	ANDQ R10, DX; \
	BSFQ DX, AX; \
	ADDQ R15, AX; \
	MOVL AX, 28(BX); \
	LEAQ -1(DX), R10; \
	ANDQ R10, DX; \
	BSFQ DX, AX; \
	ADDQ R15, AX; \
	MOVL AX, 32(BX); \
	LEAQ -1(DX), R10; \
	ANDQ R10, DX; \
	BSFQ DX, AX; \
	ADDQ R15, AX; \
	MOVL AX, 36(BX); \
	LEAQ -1(DX), R10; \
	ANDQ R10, DX; \
	BSFQ DX, AX; \
	ADDQ R15, AX; \
	MOVL AX, 40(BX); \
	LEAQ -1(DX), R10; \
	ANDQ R10, DX; \
	BSFQ DX, AX; \
	ADDQ R15, AX; \
	MOVL AX, 44(BX); \
	LEAQ -1(DX), R10; \
	ANDQ R10, DX; \
	JNZ rem; \
	LEAQ (BX)(DI*4), BX

// Branchless escape mask update. R9 is the incoming escape carry (0 or 1),
// AX the backslash mask, and R8 the unescaped quote mask on entry and exit.
// R9 receives the outgoing carry.
#define ESCAPE_HANDLE \
	MOVQ R9, DI; \
	NOTQ DI; \
	MOVQ AX, R10; \
	ANDQ DI, R10; \
	MOVQ R10, R11; \
	SHLQ $1, R11; \
	MOVQ $0xaaaaaaaaaaaaaaaa, DI; \
	ORQ R11, DI; \
	SUBQ R10, DI; \
	MOVQ $0xaaaaaaaaaaaaaaaa, R11; \
	XORQ R11, DI; \
	MOVQ AX, R11; \
	ORQ R9, R11; \
	XORQ DI, R11; \
	NOTQ R11; \
	ANDQ R11, R8; \
	ANDQ AX, DI; \
	SHRQ $63, DI; \
	MOVQ DI, R9

// BMI1 variant of the escape mask update for Haswell and Icelake tiers.
#define ESCAPE_HANDLE_BMI \
	ANDNQ AX, R9, R10; \
	MOVQ $0xaaaaaaaaaaaaaaaa, R11; \
	MOVQ R10, DI; \
	SHLQ $1, DI; \
	ORQ R11, DI; \
	SUBQ R10, DI; \
	XORQ R11, DI; \
	MOVQ AX, R11; \
	ORQ R9, R11; \
	XORQ DI, R11; \
	ANDNQ R8, R11, R8; \
	ANDQ AX, DI; \
	SHRQ $63, DI; \
	MOVQ DI, R9

TEXT ·scanCleanBlocks64X86(SB), NOSPLIT, $112-88
	MOVQ src+0(FP), R13
	MOVQ dst+8(FP), BX
	MOVQ BX, 48(SP)
	MOVQ blocks+16(FP), R12
	MOVQ base+32(FP), R15
	MOVQ braceOut+48(FP), AX
	MOVQ AX, 24(SP)
	MOVQ tier+56(FP), AX
	MOVQ AX, 56(SP)
	MOVQ vstate+40(FP), AX
	MOVQ AX, 80(SP)
	XORQ R14, R14
	TESTQ AX, AX
	JZ noVStateInit
	MOVQ 16(AX), CX
	ORQ 24(AX), CX
	TESTQ CX, CX
	JZ vStateErrLoaded
	ORQ $1, R14
vStateErrLoaded:
	MOVQ 32(AX), CX
	ORQ 40(AX), CX
	TESTQ CX, CX
	JZ noVStateInit
	ORQ $2, R14
noVStateInit:

	MOVQ state+24(FP), R8
	MOVQ R8, AX
	ANDQ $1, AX
	NEGQ AX
	MOVQ AX, 8(SP)
	MOVQ R8, AX
	SHRQ $1, AX
	ANDQ $1, AX
	NOTQ AX
	MOVQ AX, 16(SP)
	MOVQ R8, AX
	SHRQ $3, AX
	ANDQ $1, AX
	MOVQ AX, R9
	MOVQ $0, 96(SP)

	TESTQ R12, R12
	JZ returnLabel

	MOVQ 56(SP), AX
	CMPQ AX, $1
	JEQ initSSE
	CMPQ AX, $2
	JEQ initAVX2
	CMPQ AX, $3
	JEQ initAVX512
	JMP returnLabel

initSSE:
	MOVQ $·wsTable16(SB), AX
	MOVOU (AX), X0
	MOVQ $·opTable16(SB), AX
	MOVOU (AX), X1
	MOVQ $·e0Vec16(SB), AX
	MOVOU (AX), X2
	PXOR X3, X3
	MOVQ $·quoteVec16(SB), AX
	MOVOU (AX), X4
	MOVQ $·backslashVec16(SB), AX
	MOVOU (AX), X5
	MOVQ $·spaceVec16(SB), AX
	MOVOU (AX), X6
	MOVQ 80(SP), AX
	TESTQ AX, AX
	JZ sseNoUtf8Tables
	MOVOU ·utf8AMD64B1High(SB), X7
	MOVOU ·utf8AMD64B1Low(SB), X14
	MOVOU ·utf8AMD64B2High(SB), X15
sseNoUtf8Tables:

loopSSE:
	MOVQ R9, 88(SP)
	SSE_CLASS_CHUNK_SET(0)
	SSE_CLASS_CHUNK(16, 16)
	SSE_CLASS_CHUNK(32, 32)
	SSE_CLASS_CHUNK(48, 48)
	MOVQ AX, DI
	ORQ R9, DI
	JNZ haveEscSSE
afterEscSSE:
	TESTQ R8, R8
	JZ noQuotesSSE
	MOVQ R8, X12
	PCLMULQDQ $0, ·onesVec16(SB), X12
	MOVQ X12, R10
	XORQ R8, R10
	XORQ 8(SP), R10
	MOVQ R10, R11
	NOTQ R11
afterPrefixSSE:
	MOVQ CX, DI
	NOTQ DI
	ORQ R10, DI
	ANDQ SI, DI
	MOVQ AX, SI
	ANDQ R11, SI
	ORQ SI, DI
	JNZ returnRestoreCarry
	ORQ AX, 96(SP)
	MOVQ DX, SI
	MOVQ R10, DI
	XORQ R8, DI
	SARQ $63, DI
	MOVQ R8, AX
	ORQ CX, AX
	ORQ SI, AX
	NOTQ AX
	ANDQ R11, AX
	MOVQ AX, R10
	SHLQ $1, R10
	NOTQ R10
	ANDQ AX, R10
	ANDQ 16(SP), R10
	ANDQ R11, DX
	ORQ R8, DX
	ORQ R10, DX
	MOVQ AX, R10
	SHRQ $63, R10
	NOTQ R10
	MOVQ DI, 8(SP)
	MOVQ R10, 16(SP)
	CMPQ 80(SP), $0
	JEQ afterUtf8SSE
	PMOVMSKB X11, AX
	TESTL AX, AX
	JNZ utf8SSENonASCII
	BTRQ $1, R14
	JCS utf8SSEAsciiErr
afterUtf8SSE:
	CMPQ 24(SP), $0
	JEQ noBraceStoreSSE
	MOVOU (R13), X8
	MOVOU ·braceTable16(SB), X9
	PSHUFB X8, X9
	PMOVMSKB X9, AX
	MOVQ AX, DI
	MOVOU 16(R13), X8
	MOVOU ·braceTable16(SB), X9
	PSHUFB X8, X9
	PMOVMSKB X9, AX
	SHLQ $16, AX
	ORQ AX, DI
	MOVOU 32(R13), X8
	MOVOU ·braceTable16(SB), X9
	PSHUFB X8, X9
	PMOVMSKB X9, AX
	SHLQ $32, AX
	ORQ AX, DI
	MOVOU 48(R13), X8
	MOVOU ·braceTable16(SB), X9
	PSHUFB X8, X9
	PMOVMSKB X9, AX
	SHLQ $48, AX
	ORQ AX, DI
	ANDQ SI, DI
	ANDQ R11, DI
	MOVQ 24(SP), AX
	MOVQ DX, 0(AX)
	MOVQ DI, 8(AX)
	ADDQ $16, AX
	MOVQ AX, 24(SP)
noBraceStoreSSE:
	EMIT_INDEXES_W_12(emitDoneSSE, emitRemSSE)
emitDoneSSE:
	ADDQ $64, R13
	ADDQ $64, R15
	SUBQ $1, R12
	JNZ loopSSE
	JMP returnLabel

initAVX2:
	MOVQ $·wsTable32(SB), AX
	VMOVDQU (AX), Y0
	MOVQ $·opTable32(SB), AX
	VMOVDQU (AX), Y1
	MOVQ $·e0Vec32(SB), AX
	VMOVDQU (AX), Y2
	VPXOR Y3, Y3, Y3
	MOVQ $·quoteVec32(SB), AX
	VMOVDQU (AX), Y4
	MOVQ $·backslashVec32(SB), AX
	VMOVDQU (AX), Y5
	MOVQ $·spaceVec32(SB), AX
	VMOVDQU (AX), Y6
	VMOVDQU ·braceTable32(SB), Y13
	VMOVDQU ·highBits32(SB), Y12
	MOVQ 80(SP), AX
	TESTQ AX, AX
	JZ avx2NoUtf8Tables
	VMOVDQU ·utf8AMD64B1High(SB), Y7
	VMOVDQU ·utf8AMD64B1Low(SB), Y14
	VMOVDQU ·utf8AMD64B2High(SB), Y15
avx2NoUtf8Tables:
	MOVQ 80(SP), AX
	MOVQ 24(SP), CX
	TESTQ AX, AX
	JZ avx2DispatchNoVal
	CMPQ CX, $0
	JEQ loopAVX2_VNB
	JMP loopAVX2_VB
avx2DispatchNoVal:
	CMPQ CX, $0
	JEQ loopAVX2_NNB
	JMP loopAVX2_NB

// AVX2 VNB: UTF-8 validated, no brace output
loopAVX2_VNB:
	MOVQ R9, 88(SP)
	AVX2_CLASSIFY_BLOCK(haveBSAVX2_VNB)
	VPOR Y8, Y11, Y11
	TESTQ R9, R9
	JNZ haveEscZeroAVX2_VNB
	TESTQ R8, R8
	JZ noQuotesAVX2_VNB
	AVX2_QUOTES_PREFIX
afterPrefixAVX2_VNB:
	AVX2_ERROR_CONTROLS
afterErrorAVX2_VNB:
	AVX2_SCALAR_NOBRACE
	AVX2_UTF8_CHECK(utf8AVX2NonASCII_VNB, utf8AVX2AsciiErr_VNB)
afterUtf8AVX2_VNB:
	EMIT_INDEXES_BMI_12(emitDoneAVX2_VNB, emitRemAVX2_VNB)
emitDoneAVX2_VNB:
	ADDQ $64, R13
	ADDQ $64, R15
	SUBQ $1, R12
	JNZ loopAVX2_VNB
	JMP returnLabel

// AVX2 VB: UTF-8 validated, brace output
loopAVX2_VB:
	MOVQ R9, 88(SP)
	AVX2_CLASSIFY_BLOCK(haveBSAVX2_VB)
	VPOR Y8, Y11, Y11
	TESTQ R9, R9
	JNZ haveEscZeroAVX2_VB
	TESTQ R8, R8
	JZ noQuotesAVX2_VB
	AVX2_QUOTES_PREFIX
afterPrefixAVX2_VB:
	AVX2_ERROR_CONTROLS
afterErrorAVX2_VB:
	AVX2_SCALAR_BRACE
	AVX2_UTF8_CHECK(utf8AVX2NonASCII_VB, utf8AVX2AsciiErr_VB)
afterUtf8AVX2_VB:
	EMIT_INDEXES_BMI_12(emitDoneAVX2_VB, emitRemAVX2_VB)
emitDoneAVX2_VB:
	ADDQ $64, R13
	ADDQ $64, R15
	SUBQ $1, R12
	JNZ loopAVX2_VB
	JMP returnLabel

// AVX2 NNB: no UTF-8 validation, no brace output
loopAVX2_NNB:
	MOVQ R9, 88(SP)
	AVX2_CLASSIFY_BLOCK(haveBSAVX2_NNB)
	TESTQ R9, R9
	JNZ haveEscZeroAVX2_NNB
	TESTQ R8, R8
	JZ noQuotesAVX2_NNB
	AVX2_QUOTES_PREFIX
afterPrefixAVX2_NNB:
	AVX2_ERROR_CONTROLS
afterErrorAVX2_NNB:
	AVX2_SCALAR_NOBRACE
	EMIT_INDEXES_BMI_12(emitDoneAVX2_NNB, emitRemAVX2_NNB)
emitDoneAVX2_NNB:
	ADDQ $64, R13
	ADDQ $64, R15
	SUBQ $1, R12
	JNZ loopAVX2_NNB
	JMP returnLabel

// AVX2 NB: no UTF-8 validation, brace output
loopAVX2_NB:
	MOVQ R9, 88(SP)
	AVX2_CLASSIFY_BLOCK(haveBSAVX2_NB)
	TESTQ R9, R9
	JNZ haveEscZeroAVX2_NB
	TESTQ R8, R8
	JZ noQuotesAVX2_NB
	AVX2_QUOTES_PREFIX
afterPrefixAVX2_NB:
	AVX2_ERROR_CONTROLS
afterErrorAVX2_NB:
	AVX2_SCALAR_BRACE
	EMIT_INDEXES_BMI_12(emitDoneAVX2_NB, emitRemAVX2_NB)
emitDoneAVX2_NB:
	ADDQ $64, R13
	ADDQ $64, R15
	SUBQ $1, R12
	JNZ loopAVX2_NB
	JMP returnLabel

noQuotesAVX2_VNB:
	MOVQ 8(SP), R10
	MOVQ R10, R11
	NOTQ R11
	JMP afterPrefixAVX2_VNB

haveBSAVX2_VNB:
	VPCMPEQB Y5, Y8, Y10
	VPMOVMSKB Y9, AX
	VPMOVMSKB Y10, DI
	SHLQ $32, DI
	ORQ DI, AX
	VPOR Y8, Y11, Y11
haveEscMasksAVX2_VNB:
	ESCAPE_HANDLE_BMI
	TESTQ R8, R8
	JZ noQuotesEscAVX2_VNB
	AVX2_QUOTES_PREFIX
afterEscPrefixAVX2_VNB:
	AVX2_ERROR_FULL
	JMP afterErrorAVX2_VNB
noQuotesEscAVX2_VNB:
	MOVQ 8(SP), R10
	MOVQ R10, R11
	NOTQ R11
	JMP afterEscPrefixAVX2_VNB
haveEscZeroAVX2_VNB:
	XORQ AX, AX
	VPOR Y8, Y11, Y11
	JMP haveEscMasksAVX2_VNB

utf8AVX2AsciiErr_VNB:
	ORQ $1, R14
	JMP afterUtf8AVX2_VNB
utf8AVX2NonASCII_VNB:
	MOVQ blocks+16(FP), AX
	CMPQ AX, R12
	JNE utf8AVX2PrevFromBlock_VNB
	MOVQ 80(SP), AX
	VMOVDQU (AX), X9
	JMP utf8AVX2PrevReady_VNB
utf8AVX2PrevFromBlock_VNB:
	VMOVDQU -16(R13), X9
utf8AVX2PrevReady_VNB:
	VPERM2I128 $0x00, Y9, Y9, Y9
	VMOVDQU 0(R13), Y8
	VPXOR Y10, Y10, Y10
	UTF8_CHECK_H(Y8, Y9, Y10, Y7, Y14, Y15, Y11, Y12, Y13, Y2, Y6)
	VMOVDQU 32(R13), Y9
	UTF8_CHECK_H(Y9, Y8, Y10, Y7, Y14, Y15, Y11, Y12, Y13, Y2, Y6)
	VMOVDQU ·e0Vec32(SB), Y2
	VMOVDQU ·spaceVec32(SB), Y6
	VMOVDQU ·braceTable32(SB), Y13
	VMOVDQU ·highBits32(SB), Y12
	VPTEST Y10, Y10
	JZ utf8AVX2NoErr_VNB
	ORQ $1, R14
utf8AVX2NoErr_VNB:
	VMOVDQU 48(R13), X10
	VMOVDQU ·utf8AMD64Max+48(SB), X11
	VPSUBUSB X11, X10, X10
	VPTEST X10, X10
	JZ utf8AVX2Inc0_VNB
	ORQ $2, R14
	JMP afterUtf8AVX2_VNB
utf8AVX2Inc0_VNB:
	BTRQ $1, R14
	JMP afterUtf8AVX2_VNB

emitRemAVX2_VNB:
	TZCNTQ DX, AX
	ADDQ R15, AX
	MOVL AX, 48(BX)
	BLSRQ DX, DX
	TZCNTQ DX, AX
	ADDQ R15, AX
	MOVL AX, 52(BX)
	BLSRQ DX, DX
	TZCNTQ DX, AX
	ADDQ R15, AX
	MOVL AX, 56(BX)
	BLSRQ DX, DX
	TZCNTQ DX, AX
	ADDQ R15, AX
	MOVL AX, 60(BX)
	BLSRQ DX, DX
	TZCNTQ DX, AX
	ADDQ R15, AX
	MOVL AX, 64(BX)
	BLSRQ DX, DX
	TZCNTQ DX, AX
	ADDQ R15, AX
	MOVL AX, 68(BX)
	BLSRQ DX, DX
	TZCNTQ DX, AX
	ADDQ R15, AX
	MOVL AX, 72(BX)
	BLSRQ DX, DX
	TZCNTQ DX, AX
	ADDQ R15, AX
	MOVL AX, 76(BX)
	BLSRQ DX, DX
	JZ emitRemDoneAVX2_VNB
	LEAQ 80(BX), R10
emitRemLoopAVX2_VNB:
	TZCNTQ DX, AX
	ADDQ R15, AX
	MOVL AX, (R10)
	ADDQ $4, R10
	BLSRQ DX, DX
	JNZ emitRemLoopAVX2_VNB
emitRemDoneAVX2_VNB:
	LEAQ (BX)(DI*4), BX
	JMP emitDoneAVX2_VNB

noQuotesAVX2_VB:
	MOVQ 8(SP), R10
	MOVQ R10, R11
	NOTQ R11
	JMP afterPrefixAVX2_VB

haveBSAVX2_VB:
	VPCMPEQB Y5, Y8, Y10
	VPMOVMSKB Y9, AX
	VPMOVMSKB Y10, DI
	SHLQ $32, DI
	ORQ DI, AX
	VPOR Y8, Y11, Y11
haveEscMasksAVX2_VB:
	ESCAPE_HANDLE_BMI
	TESTQ R8, R8
	JZ noQuotesEscAVX2_VB
	AVX2_QUOTES_PREFIX
afterEscPrefixAVX2_VB:
	AVX2_ERROR_FULL
	JMP afterErrorAVX2_VB
noQuotesEscAVX2_VB:
	MOVQ 8(SP), R10
	MOVQ R10, R11
	NOTQ R11
	JMP afterEscPrefixAVX2_VB
haveEscZeroAVX2_VB:
	XORQ AX, AX
	VPOR Y8, Y11, Y11
	JMP haveEscMasksAVX2_VB

utf8AVX2AsciiErr_VB:
	ORQ $1, R14
	JMP afterUtf8AVX2_VB
utf8AVX2NonASCII_VB:
	MOVQ blocks+16(FP), AX
	CMPQ AX, R12
	JNE utf8AVX2PrevFromBlock_VB
	MOVQ 80(SP), AX
	VMOVDQU (AX), X9
	JMP utf8AVX2PrevReady_VB
utf8AVX2PrevFromBlock_VB:
	VMOVDQU -16(R13), X9
utf8AVX2PrevReady_VB:
	VPERM2I128 $0x00, Y9, Y9, Y9
	VMOVDQU 0(R13), Y8
	VPXOR Y10, Y10, Y10
	UTF8_CHECK_H(Y8, Y9, Y10, Y7, Y14, Y15, Y11, Y12, Y13, Y2, Y6)
	VMOVDQU 32(R13), Y9
	UTF8_CHECK_H(Y9, Y8, Y10, Y7, Y14, Y15, Y11, Y12, Y13, Y2, Y6)
	VMOVDQU ·e0Vec32(SB), Y2
	VMOVDQU ·spaceVec32(SB), Y6
	VMOVDQU ·braceTable32(SB), Y13
	VMOVDQU ·highBits32(SB), Y12
	VPTEST Y10, Y10
	JZ utf8AVX2NoErr_VB
	ORQ $1, R14
utf8AVX2NoErr_VB:
	VMOVDQU 48(R13), X10
	VMOVDQU ·utf8AMD64Max+48(SB), X11
	VPSUBUSB X11, X10, X10
	VPTEST X10, X10
	JZ utf8AVX2Inc0_VB
	ORQ $2, R14
	JMP afterUtf8AVX2_VB
utf8AVX2Inc0_VB:
	BTRQ $1, R14
	JMP afterUtf8AVX2_VB

emitRemAVX2_VB:
	TZCNTQ DX, AX
	ADDQ R15, AX
	MOVL AX, 48(BX)
	BLSRQ DX, DX
	TZCNTQ DX, AX
	ADDQ R15, AX
	MOVL AX, 52(BX)
	BLSRQ DX, DX
	TZCNTQ DX, AX
	ADDQ R15, AX
	MOVL AX, 56(BX)
	BLSRQ DX, DX
	TZCNTQ DX, AX
	ADDQ R15, AX
	MOVL AX, 60(BX)
	BLSRQ DX, DX
	TZCNTQ DX, AX
	ADDQ R15, AX
	MOVL AX, 64(BX)
	BLSRQ DX, DX
	TZCNTQ DX, AX
	ADDQ R15, AX
	MOVL AX, 68(BX)
	BLSRQ DX, DX
	TZCNTQ DX, AX
	ADDQ R15, AX
	MOVL AX, 72(BX)
	BLSRQ DX, DX
	TZCNTQ DX, AX
	ADDQ R15, AX
	MOVL AX, 76(BX)
	BLSRQ DX, DX
	JZ emitRemDoneAVX2_VB
	LEAQ 80(BX), R10
emitRemLoopAVX2_VB:
	TZCNTQ DX, AX
	ADDQ R15, AX
	MOVL AX, (R10)
	ADDQ $4, R10
	BLSRQ DX, DX
	JNZ emitRemLoopAVX2_VB
emitRemDoneAVX2_VB:
	LEAQ (BX)(DI*4), BX
	JMP emitDoneAVX2_VB

noQuotesAVX2_NNB:
	MOVQ 8(SP), R10
	MOVQ R10, R11
	NOTQ R11
	JMP afterPrefixAVX2_NNB

haveBSAVX2_NNB:
	VPCMPEQB Y5, Y8, Y10
	VPMOVMSKB Y9, AX
	VPMOVMSKB Y10, DI
	SHLQ $32, DI
	ORQ DI, AX
haveEscMasksAVX2_NNB:
	ESCAPE_HANDLE_BMI
	TESTQ R8, R8
	JZ noQuotesEscAVX2_NNB
	AVX2_QUOTES_PREFIX
afterEscPrefixAVX2_NNB:
	AVX2_ERROR_FULL
	JMP afterErrorAVX2_NNB
noQuotesEscAVX2_NNB:
	MOVQ 8(SP), R10
	MOVQ R10, R11
	NOTQ R11
	JMP afterEscPrefixAVX2_NNB
haveEscZeroAVX2_NNB:
	XORQ AX, AX
	JMP haveEscMasksAVX2_NNB

emitRemAVX2_NNB:
	TZCNTQ DX, AX
	ADDQ R15, AX
	MOVL AX, 48(BX)
	BLSRQ DX, DX
	TZCNTQ DX, AX
	ADDQ R15, AX
	MOVL AX, 52(BX)
	BLSRQ DX, DX
	TZCNTQ DX, AX
	ADDQ R15, AX
	MOVL AX, 56(BX)
	BLSRQ DX, DX
	TZCNTQ DX, AX
	ADDQ R15, AX
	MOVL AX, 60(BX)
	BLSRQ DX, DX
	TZCNTQ DX, AX
	ADDQ R15, AX
	MOVL AX, 64(BX)
	BLSRQ DX, DX
	TZCNTQ DX, AX
	ADDQ R15, AX
	MOVL AX, 68(BX)
	BLSRQ DX, DX
	TZCNTQ DX, AX
	ADDQ R15, AX
	MOVL AX, 72(BX)
	BLSRQ DX, DX
	TZCNTQ DX, AX
	ADDQ R15, AX
	MOVL AX, 76(BX)
	BLSRQ DX, DX
	JZ emitRemDoneAVX2_NNB
	LEAQ 80(BX), R10
emitRemLoopAVX2_NNB:
	TZCNTQ DX, AX
	ADDQ R15, AX
	MOVL AX, (R10)
	ADDQ $4, R10
	BLSRQ DX, DX
	JNZ emitRemLoopAVX2_NNB
emitRemDoneAVX2_NNB:
	LEAQ (BX)(DI*4), BX
	JMP emitDoneAVX2_NNB

noQuotesAVX2_NB:
	MOVQ 8(SP), R10
	MOVQ R10, R11
	NOTQ R11
	JMP afterPrefixAVX2_NB

haveBSAVX2_NB:
	VPCMPEQB Y5, Y8, Y10
	VPMOVMSKB Y9, AX
	VPMOVMSKB Y10, DI
	SHLQ $32, DI
	ORQ DI, AX
haveEscMasksAVX2_NB:
	ESCAPE_HANDLE_BMI
	TESTQ R8, R8
	JZ noQuotesEscAVX2_NB
	AVX2_QUOTES_PREFIX
afterEscPrefixAVX2_NB:
	AVX2_ERROR_FULL
	JMP afterErrorAVX2_NB
noQuotesEscAVX2_NB:
	MOVQ 8(SP), R10
	MOVQ R10, R11
	NOTQ R11
	JMP afterEscPrefixAVX2_NB
haveEscZeroAVX2_NB:
	XORQ AX, AX
	JMP haveEscMasksAVX2_NB

emitRemAVX2_NB:
	TZCNTQ DX, AX
	ADDQ R15, AX
	MOVL AX, 48(BX)
	BLSRQ DX, DX
	TZCNTQ DX, AX
	ADDQ R15, AX
	MOVL AX, 52(BX)
	BLSRQ DX, DX
	TZCNTQ DX, AX
	ADDQ R15, AX
	MOVL AX, 56(BX)
	BLSRQ DX, DX
	TZCNTQ DX, AX
	ADDQ R15, AX
	MOVL AX, 60(BX)
	BLSRQ DX, DX
	TZCNTQ DX, AX
	ADDQ R15, AX
	MOVL AX, 64(BX)
	BLSRQ DX, DX
	TZCNTQ DX, AX
	ADDQ R15, AX
	MOVL AX, 68(BX)
	BLSRQ DX, DX
	TZCNTQ DX, AX
	ADDQ R15, AX
	MOVL AX, 72(BX)
	BLSRQ DX, DX
	TZCNTQ DX, AX
	ADDQ R15, AX
	MOVL AX, 76(BX)
	BLSRQ DX, DX
	JZ emitRemDoneAVX2_NB
	LEAQ 80(BX), R10
emitRemLoopAVX2_NB:
	TZCNTQ DX, AX
	ADDQ R15, AX
	MOVL AX, (R10)
	ADDQ $4, R10
	BLSRQ DX, DX
	JNZ emitRemLoopAVX2_NB
emitRemDoneAVX2_NB:
	LEAQ (BX)(DI*4), BX
	JMP emitDoneAVX2_NB

initAVX512:
	MOVQ $·wsTable64(SB), AX
	VMOVDQU64 (AX), Z0
	MOVQ $·opTable64(SB), AX
	VMOVDQU64 (AX), Z1
	MOVQ $·e0Vec64(SB), AX
	VMOVDQU64 (AX), Z2
	VPXORD Z3, Z3, Z3
	MOVQ $·quoteVec64(SB), AX
	VMOVDQU64 (AX), Z4
	MOVQ $·backslashVec64(SB), AX
	VMOVDQU64 (AX), Z5
	MOVQ $·spaceVec64(SB), AX
	VMOVDQU64 (AX), Z6
	MOVQ $·braceTable64(SB), AX
	VMOVDQU64 (AX), Z7
	MOVQ 80(SP), AX
	TESTQ AX, AX
	JZ avx512NoUtf8Tables
	VMOVDQU8 ·utf8AMD64B1High(SB), Z28
	VMOVDQU8 ·utf8AMD64B1Low(SB), Z29
	VMOVDQU8 ·utf8AMD64B2High(SB), Z30
avx512NoUtf8Tables:

loopAVX512:
	MOVQ R9, 88(SP)
	VMOVDQU64 (R13), Z8
	VPCMPEQB Z4, Z8, K1
	KMOVQ K1, R8
	VPCMPEQB Z5, Z8, K2
	KMOVQ K2, AX
	VPSHUFB Z8, Z0, Z9
	VPCMPEQB Z8, Z9, K3
	KMOVQ K3, CX
	VPANDD Z2, Z8, Z9
	VPCMPEQB Z3, Z9, K4
	KMOVQ K4, SI
	VPORD Z6, Z8, Z9
	VPSHUFB Z8, Z1, Z10
	VPCMPEQB Z10, Z9, K5
	KMOVQ K5, DX
	MOVQ AX, DI
	ORQ R9, DI
	JNZ haveEscAVX512
afterEscAVX512:
	TESTQ R8, R8
	JZ noQuotesAVX512
	VMOVQ R8, X12
	PCLMULQDQ $0, ·onesVec16(SB), X12
	VMOVQ X12, R10
	XORQ R8, R10
	XORQ 8(SP), R10
	MOVQ R10, R11
	NOTQ R11
afterPrefixAVX512:
	ANDNQ CX, R10, DI
	NOTQ DI
	ANDQ SI, DI
	MOVQ AX, SI
	ANDQ R11, SI
	ORQ SI, DI
	JNZ returnRestoreCarry
	ORQ AX, 96(SP)
	MOVQ DX, SI
	MOVQ R10, DI
	XORQ R8, DI
	SARQ $63, DI
	MOVQ R8, AX
	ORQ CX, AX
	ORQ SI, AX
	ANDNQ R11, AX, AX
	MOVQ AX, R10
	SHLQ $1, R10
	ANDNQ AX, R10, R10
	ANDQ 16(SP), R10
	ANDQ R11, DX
	ORQ R8, DX
	ORQ R10, DX
	MOVQ AX, R10
	SHRQ $63, R10
	NOTQ R10
	MOVQ DI, 8(SP)
	MOVQ R10, 16(SP)
	CMPQ 80(SP), $0
	JEQ afterUtf8AVX512
	VPMOVB2M Z8, K6
	KORTESTQ K6, K6
	JNZ utf8AVX512NonASCII
	BTRQ $1, R14
	JCS utf8AVX512AsciiErr
afterUtf8AVX512:
	CMPQ 24(SP), $0
	JEQ noBraceStoreAVX512
	VMOVDQU64 (R13), Z8
	VPSHUFB Z8, Z7, Z10
	VPMOVB2M Z10, K1
	KMOVQ K1, DI
	ANDQ SI, DI
	ANDQ R11, DI
	MOVQ 24(SP), AX
	MOVQ DX, 0(AX)
	MOVQ DI, 8(AX)
	ADDQ $16, AX
	MOVQ AX, 24(SP)
noBraceStoreAVX512:
	EMIT_INDEXES_BMI_12(emitDoneAVX512, emitRemAVX512)
emitDoneAVX512:
	ADDQ $64, R13
	ADDQ $64, R15
	SUBQ $1, R12
	JNZ loopAVX512
	JMP returnLabel

returnRestoreCarry:
	MOVQ 88(SP), R9
returnLabel:
	MOVQ blocks+16(FP), AX
	SUBQ R12, AX
	MOVQ AX, consumed+64(FP)
	MOVQ AX, R10
	MOVQ BX, AX
	SUBQ 48(SP), AX
	SHRQ $2, AX
	MOVQ AX, written+72(FP)
	MOVQ 8(SP), AX
	ANDQ $1, AX
	MOVQ 16(SP), CX
	NOTQ CX
	ANDQ $1, CX
	SHLQ $1, CX
	ORQ CX, AX
	MOVQ R9, CX
	SHLQ $3, CX
	ORQ CX, AX
	MOVQ 96(SP), CX
	TESTQ CX, CX
	JZ noSawBackslash
	ORQ $16, AX
noSawBackslash:
	CMPQ 56(SP), $2
	JLT noVZEROUPPER
	VZEROUPPER
noVZEROUPPER:
	MOVQ 80(SP), DI
	TESTQ DI, DI
	JZ noVStateStore
	TESTQ $1, R14
	JZ noUtf8ErrBit
	ORQ $4, AX
noUtf8ErrBit:
	TESTQ R10, R10
	JZ noVStateStore
	MOVOU -16(R13), X0
	MOVOU X0, 0(DI)
	MOVOU ·utf8AMD64Max+48(SB), X1
	PSUBUSB X1, X0
	MOVOU X0, 32(DI)
	TESTQ $1, R14
	JZ storeZeroUtf8Err
	MOVQ $-1, 16(DI)
	MOVQ $-1, 24(DI)
	JMP noVStateStore
storeZeroUtf8Err:
	MOVQ $0, 16(DI)
	MOVQ $0, 24(DI)
noVStateStore:
	MOVQ AX, newState+80(FP)
	RET

// Cold block handlers for scanCleanBlocks64X86.

noQuotesSSE:
	MOVQ 8(SP), R10
	MOVQ R10, R11
	NOTQ R11
	JMP afterPrefixSSE
haveEscSSE:
	ESCAPE_HANDLE
	JMP afterEscSSE
noQuotesAVX512:
	MOVQ 8(SP), R10
	MOVQ R10, R11
	NOTQ R11
	JMP afterPrefixAVX512
haveEscAVX512:
	ESCAPE_HANDLE_BMI
	JMP afterEscAVX512


utf8SSEAsciiErr:
	ORQ $1, R14
	JMP afterUtf8SSE

utf8SSENonASCII:
	MOVQ blocks+16(FP), AX
	CMPQ AX, R12
	JNE utf8SSEPrevFromBlock
	MOVQ 80(SP), AX
	MOVOU (AX), X9
	JMP utf8SSEPrevReady
utf8SSEPrevFromBlock:
	MOVOU -16(R13), X9
utf8SSEPrevReady:
	PXOR X10, X10
	MOVOU 0(R13), X8
	UTF8_CHECK_W(X8, X9, X10, X7, X14, X15, X11, X12, X13, X2)
	MOVOU 16(R13), X9
	UTF8_CHECK_W(X9, X8, X10, X7, X14, X15, X11, X12, X13, X2)
	MOVOU 32(R13), X8
	UTF8_CHECK_W(X8, X9, X10, X7, X14, X15, X11, X12, X13, X2)
	MOVOU 48(R13), X9
	UTF8_CHECK_W(X9, X8, X10, X7, X14, X15, X11, X12, X13, X2)
	MOVOU ·e0Vec16(SB), X2
	PTEST X10, X10
	JZ utf8SSENoErr
	ORQ $1, R14
utf8SSENoErr:
	MOVOU 48(R13), X8
	MOVOU ·utf8AMD64Max+48(SB), X9
	PSUBUSB X9, X8
	PTEST X8, X8
	JZ utf8SSEInc0
	ORQ $2, R14
	JMP afterUtf8SSE
utf8SSEInc0:
	BTRQ $1, R14
	JMP afterUtf8SSE


utf8AVX512AsciiErr:
	ORQ $1, R14
	JMP afterUtf8AVX512

utf8AVX512NonASCII:
	MOVQ blocks+16(FP), AX
	CMPQ AX, R12
	JNE utf8AVX512PrevFromBlock
	MOVQ 80(SP), AX
	VMOVDQU8 (AX), X27
	JMP utf8AVX512PrevReady
utf8AVX512PrevFromBlock:
	VMOVDQU8 -16(R13), X27
utf8AVX512PrevReady:
	VSHUFI32X4 $0, Z27, Z27, Z27
	VPXORQ Z26, Z26, Z26
	UTF8_CHECK_I(Z8, Z27, Z26, Z28, Z29, Z30, Z11, Z12, Z13, Z14, Z15, Z16, Z17)
	VPTESTMB Z26, Z26, K6
	KORTESTQ K6, K6
	JZ utf8AVX512NoErr
	ORQ $1, R14
utf8AVX512NoErr:
	VMOVDQU8 48(R13), X11
	VMOVDQU8 ·utf8AMD64Max+48(SB), X12
	VPSUBUSB X12, X11, X11
	VPTEST X11, X11
	JZ utf8AVX512Inc0
	ORQ $2, R14
	JMP afterUtf8AVX512
utf8AVX512Inc0:
	BTRQ $1, R14
	JMP afterUtf8AVX512

emitRemSSE:
	LEAQ 48(BX), R10
emitRemLoopSSE:
	BSFQ DX, AX
	ADDQ R15, AX
	MOVL AX, (R10)
	ADDQ $4, R10
	LEAQ -1(DX), AX
	ANDQ AX, DX
	JNZ emitRemLoopSSE
	LEAQ (BX)(DI*4), BX
	JMP emitDoneSSE


emitRemAVX512:
	TZCNTQ DX, AX
	ADDQ R15, AX
	MOVL AX, 48(BX)
	BLSRQ DX, DX
	TZCNTQ DX, AX
	ADDQ R15, AX
	MOVL AX, 52(BX)
	BLSRQ DX, DX
	TZCNTQ DX, AX
	ADDQ R15, AX
	MOVL AX, 56(BX)
	BLSRQ DX, DX
	TZCNTQ DX, AX
	ADDQ R15, AX
	MOVL AX, 60(BX)
	BLSRQ DX, DX
	TZCNTQ DX, AX
	ADDQ R15, AX
	MOVL AX, 64(BX)
	BLSRQ DX, DX
	TZCNTQ DX, AX
	ADDQ R15, AX
	MOVL AX, 68(BX)
	BLSRQ DX, DX
	TZCNTQ DX, AX
	ADDQ R15, AX
	MOVL AX, 72(BX)
	BLSRQ DX, DX
	TZCNTQ DX, AX
	ADDQ R15, AX
	MOVL AX, 76(BX)
	BLSRQ DX, DX
	JZ emitRemDoneAVX512
	LEAQ 80(BX), R10
emitRemLoopAVX512:
	TZCNTQ DX, AX
	ADDQ R15, AX
	MOVL AX, (R10)
	ADDQ $4, R10
	BLSRQ DX, DX
	JNZ emitRemLoopAVX512
emitRemDoneAVX512:
	LEAQ (BX)(DI*4), BX
	JMP emitDoneAVX512

// func validateBlock64X86(src *byte, vstate *uint64, tier uintptr)
//
// Validates one 64-byte block against the lookup4 state in vstate[0..5]:
// vstate[0:2] = prev1, vstate[2:4] = error, vstate[4:6] = prev-incomplete.
// Pure-ASCII blocks only propagate a previous incomplete sequence into the
// error vector and refresh prev1/incomplete. The error vector is stored as a
// canonical non-zero marker because only its non-zero state is carried.
//
// Local frame layout:
//   0(SP)  error flag (0/1)
//   8(SP)  previous incomplete flag (0/1)
TEXT ·validateBlock64X86(SB), NOSPLIT, $16-24
	MOVQ src+0(FP), SI
	MOVQ vstate+8(FP), R8
	MOVQ 16(R8), AX
	ORQ 24(R8), AX
	MOVQ $0, 0(SP)
	TESTQ AX, AX
	JZ vbErrLoaded
	MOVQ $1, 0(SP)
vbErrLoaded:
	MOVQ 32(R8), AX
	ORQ 40(R8), AX
	MOVQ $0, 8(SP)
	TESTQ AX, AX
	JZ vbIncLoaded
	MOVQ $1, 8(SP)
vbIncLoaded:
	MOVQ tier+16(FP), AX
	CMPQ AX, $1
	JEQ vbWestmere
	CMPQ AX, $2
	JEQ vbHaswell
	CMPQ AX, $3
	JEQ vbIcelake
	RET

vbASCII:
	MOVQ 8(SP), AX
	TESTQ AX, AX
	JZ vbStore
	MOVQ $1, 0(SP)
	JMP vbStore

vbWestmere:
	MOVOU 0(SI), X8
	MOVOU 16(SI), X9
	POR X9, X8
	MOVOU 32(SI), X9
	POR X9, X8
	MOVOU 48(SI), X9
	POR X9, X8
	PMOVMSKB X8, AX
	TESTL AX, AX
	JZ vbASCII
	MOVOU ·utf8AMD64B1High(SB), X0
	MOVOU ·utf8AMD64B1Low(SB), X1
	MOVOU ·utf8AMD64B2High(SB), X2
	MOVOU (R8), X4
	PXOR X3, X3
	MOVOU 0(SI), X6
	UTF8_CHECK_W(X6, X4, X3, X0, X1, X2, X10, X11, X12, X13)
	MOVOU 16(SI), X7
	UTF8_CHECK_W(X7, X6, X3, X0, X1, X2, X10, X11, X12, X13)
	MOVOU 32(SI), X8
	UTF8_CHECK_W(X8, X7, X3, X0, X1, X2, X10, X11, X12, X13)
	MOVOU 48(SI), X9
	UTF8_CHECK_W(X9, X8, X3, X0, X1, X2, X10, X11, X12, X13)
	PTEST X3, X3
	JZ vbStore
	MOVQ $1, 0(SP)
	JMP vbStore

vbHaswell:
	VMOVDQU 0(SI), Y6
	VMOVDQU 32(SI), Y7
	VPOR Y7, Y6, Y8
	VPMOVMSKB Y8, AX
	TESTL AX, AX
	JZ vbASCII
	VMOVDQU ·utf8AMD64B1High(SB), Y0
	VMOVDQU ·utf8AMD64B1Low(SB), Y1
	VMOVDQU ·utf8AMD64B2High(SB), Y2
	VMOVDQU (R8), X4
	VPERM2I128 $0x00, Y4, Y4, Y4
	VPXOR Y3, Y3, Y3
	VMOVDQU 0(SI), Y6
	UTF8_CHECK_H(Y6, Y4, Y3, Y0, Y1, Y2, Y8, Y9, Y10, Y11, Y12)
	VMOVDQU 32(SI), Y7
	UTF8_CHECK_H(Y7, Y6, Y3, Y0, Y1, Y2, Y8, Y9, Y10, Y11, Y12)
	VPTEST Y3, Y3
	JZ vbStore
	MOVQ $1, 0(SP)
	JMP vbStore

vbIcelake:
	VMOVDQU8 0(SI), Z6
	VPMOVB2M Z6, K1
	KORTESTQ K1, K1
	JNZ vbINonASCII
	JMP vbASCII
vbINonASCII:
	VMOVDQU8 ·utf8AMD64B1High(SB), Z0
	VMOVDQU8 ·utf8AMD64B1Low(SB), Z1
	VMOVDQU8 ·utf8AMD64B2High(SB), Z2
	VMOVDQU8 (R8), X4
	VSHUFI32X4 $0, Z4, Z4, Z4
	VPXORQ Z3, Z3, Z3
	UTF8_CHECK_I(Z6, Z4, Z3, Z0, Z1, Z2, Z7, Z8, Z9, Z10, Z11, Z12, Z13)
	VPTESTMB Z3, Z3, K1
	KORTESTQ K1, K1
	JZ vbStore
	MOVQ $1, 0(SP)
	JMP vbStore

vbStore:
	MOVQ tier+16(FP), AX
	CMPQ AX, $2
	JLT vbNoVZ
	VZEROUPPER
vbNoVZ:
	MOVOU 48(SI), X0
	MOVOU X0, 0(R8)
	MOVOU ·utf8AMD64Max+48(SB), X1
	PSUBUSB X1, X0
	MOVOU X0, 32(R8)
	MOVQ 0(SP), AX
	TESTQ AX, AX
	JZ vbClearErr
	MOVQ $-1, 16(R8)
	MOVQ $-1, 24(R8)
	RET
vbClearErr:
	MOVQ $0, 16(R8)
	MOVQ $0, 24(R8)
	RET

DATA ·onesVec16+0(SB)/8, $0xffffffffffffffff
DATA ·onesVec16+8(SB)/8, $0xffffffffffffffff
GLOBL ·onesVec16(SB), RODATA|NOPTR, $16

DATA ·highBits32+0(SB)/8, $0x8080808080808080
DATA ·highBits32+8(SB)/8, $0x8080808080808080
DATA ·highBits32+16(SB)/8, $0x8080808080808080
DATA ·highBits32+24(SB)/8, $0x8080808080808080
GLOBL ·highBits32(SB), RODATA|NOPTR, $32

DATA ·wsTable16+0(SB)/8, $0x0271641164646420
DATA ·wsTable16+8(SB)/8, $0x64640d64700a0964
GLOBL ·wsTable16(SB), RODATA|NOPTR, $16

DATA ·opTable16+0(SB)/8, $0x0000000000000000
DATA ·opTable16+8(SB)/8, $0x00007d2c7b3a0000
GLOBL ·opTable16(SB), RODATA|NOPTR, $16

DATA ·braceTable16+0(SB)/8, $0x0000000000000000
DATA ·braceTable16+8(SB)/8, $0x0000800080000000
GLOBL ·braceTable16(SB), RODATA|NOPTR, $16

DATA ·e0Vec16+0(SB)/8, $0xe0e0e0e0e0e0e0e0
DATA ·e0Vec16+8(SB)/8, $0xe0e0e0e0e0e0e0e0
GLOBL ·e0Vec16(SB), RODATA|NOPTR, $16

DATA ·quoteVec16+0(SB)/8, $0x2222222222222222
DATA ·quoteVec16+8(SB)/8, $0x2222222222222222
GLOBL ·quoteVec16(SB), RODATA|NOPTR, $16

DATA ·backslashVec16+0(SB)/8, $0x5c5c5c5c5c5c5c5c
DATA ·backslashVec16+8(SB)/8, $0x5c5c5c5c5c5c5c5c
GLOBL ·backslashVec16(SB), RODATA|NOPTR, $16

DATA ·spaceVec16+0(SB)/8, $0x2020202020202020
DATA ·spaceVec16+8(SB)/8, $0x2020202020202020
GLOBL ·spaceVec16(SB), RODATA|NOPTR, $16

DATA ·wsTable32+0(SB)/8, $0x0271641164646420
DATA ·wsTable32+8(SB)/8, $0x64640d64700a0964
DATA ·wsTable32+16(SB)/8, $0x0271641164646420
DATA ·wsTable32+24(SB)/8, $0x64640d64700a0964
GLOBL ·wsTable32(SB), RODATA|NOPTR, $32

DATA ·opTable32+0(SB)/8, $0x0000000000000000
DATA ·opTable32+8(SB)/8, $0x00007d2c7b3a0000
DATA ·opTable32+16(SB)/8, $0x0000000000000000
DATA ·opTable32+24(SB)/8, $0x00007d2c7b3a0000
GLOBL ·opTable32(SB), RODATA|NOPTR, $32

DATA ·braceTable32+0(SB)/8, $0x0000000000000000
DATA ·braceTable32+8(SB)/8, $0x0000800080000000
DATA ·braceTable32+16(SB)/8, $0x0000000000000000
DATA ·braceTable32+24(SB)/8, $0x0000800080000000
GLOBL ·braceTable32(SB), RODATA|NOPTR, $32

DATA ·e0Vec32+0(SB)/8, $0xe0e0e0e0e0e0e0e0
DATA ·e0Vec32+8(SB)/8, $0xe0e0e0e0e0e0e0e0
DATA ·e0Vec32+16(SB)/8, $0xe0e0e0e0e0e0e0e0
DATA ·e0Vec32+24(SB)/8, $0xe0e0e0e0e0e0e0e0
GLOBL ·e0Vec32(SB), RODATA|NOPTR, $32

DATA ·quoteVec32+0(SB)/8, $0x2222222222222222
DATA ·quoteVec32+8(SB)/8, $0x2222222222222222
DATA ·quoteVec32+16(SB)/8, $0x2222222222222222
DATA ·quoteVec32+24(SB)/8, $0x2222222222222222
GLOBL ·quoteVec32(SB), RODATA|NOPTR, $32

DATA ·backslashVec32+0(SB)/8, $0x5c5c5c5c5c5c5c5c
DATA ·backslashVec32+8(SB)/8, $0x5c5c5c5c5c5c5c5c
DATA ·backslashVec32+16(SB)/8, $0x5c5c5c5c5c5c5c5c
DATA ·backslashVec32+24(SB)/8, $0x5c5c5c5c5c5c5c5c
GLOBL ·backslashVec32(SB), RODATA|NOPTR, $32

DATA ·spaceVec32+0(SB)/8, $0x2020202020202020
DATA ·spaceVec32+8(SB)/8, $0x2020202020202020
DATA ·spaceVec32+16(SB)/8, $0x2020202020202020
DATA ·spaceVec32+24(SB)/8, $0x2020202020202020
GLOBL ·spaceVec32(SB), RODATA|NOPTR, $32

DATA ·wsTable64+0(SB)/8, $0x0271641164646420
DATA ·wsTable64+8(SB)/8, $0x64640d64700a0964
DATA ·wsTable64+16(SB)/8, $0x0271641164646420
DATA ·wsTable64+24(SB)/8, $0x64640d64700a0964
DATA ·wsTable64+32(SB)/8, $0x0271641164646420
DATA ·wsTable64+40(SB)/8, $0x64640d64700a0964
DATA ·wsTable64+48(SB)/8, $0x0271641164646420
DATA ·wsTable64+56(SB)/8, $0x64640d64700a0964
GLOBL ·wsTable64(SB), RODATA|NOPTR, $64

DATA ·opTable64+0(SB)/8, $0x0000000000000000
DATA ·opTable64+8(SB)/8, $0x00007d2c7b3a0000
DATA ·opTable64+16(SB)/8, $0x0000000000000000
DATA ·opTable64+24(SB)/8, $0x00007d2c7b3a0000
DATA ·opTable64+32(SB)/8, $0x0000000000000000
DATA ·opTable64+40(SB)/8, $0x00007d2c7b3a0000
DATA ·opTable64+48(SB)/8, $0x0000000000000000
DATA ·opTable64+56(SB)/8, $0x00007d2c7b3a0000
GLOBL ·opTable64(SB), RODATA|NOPTR, $64

DATA ·braceTable64+0(SB)/8, $0x0000000000000000
DATA ·braceTable64+8(SB)/8, $0x0000800080000000
DATA ·braceTable64+16(SB)/8, $0x0000000000000000
DATA ·braceTable64+24(SB)/8, $0x0000800080000000
DATA ·braceTable64+32(SB)/8, $0x0000000000000000
DATA ·braceTable64+40(SB)/8, $0x0000800080000000
DATA ·braceTable64+48(SB)/8, $0x0000000000000000
DATA ·braceTable64+56(SB)/8, $0x0000800080000000
GLOBL ·braceTable64(SB), RODATA|NOPTR, $64

DATA ·e0Vec64+0(SB)/8, $0xe0e0e0e0e0e0e0e0
DATA ·e0Vec64+8(SB)/8, $0xe0e0e0e0e0e0e0e0
DATA ·e0Vec64+16(SB)/8, $0xe0e0e0e0e0e0e0e0
DATA ·e0Vec64+24(SB)/8, $0xe0e0e0e0e0e0e0e0
DATA ·e0Vec64+32(SB)/8, $0xe0e0e0e0e0e0e0e0
DATA ·e0Vec64+40(SB)/8, $0xe0e0e0e0e0e0e0e0
DATA ·e0Vec64+48(SB)/8, $0xe0e0e0e0e0e0e0e0
DATA ·e0Vec64+56(SB)/8, $0xe0e0e0e0e0e0e0e0
GLOBL ·e0Vec64(SB), RODATA|NOPTR, $64

DATA ·quoteVec64+0(SB)/8, $0x2222222222222222
DATA ·quoteVec64+8(SB)/8, $0x2222222222222222
DATA ·quoteVec64+16(SB)/8, $0x2222222222222222
DATA ·quoteVec64+24(SB)/8, $0x2222222222222222
DATA ·quoteVec64+32(SB)/8, $0x2222222222222222
DATA ·quoteVec64+40(SB)/8, $0x2222222222222222
DATA ·quoteVec64+48(SB)/8, $0x2222222222222222
DATA ·quoteVec64+56(SB)/8, $0x2222222222222222
GLOBL ·quoteVec64(SB), RODATA|NOPTR, $64

DATA ·backslashVec64+0(SB)/8, $0x5c5c5c5c5c5c5c5c
DATA ·backslashVec64+8(SB)/8, $0x5c5c5c5c5c5c5c5c
DATA ·backslashVec64+16(SB)/8, $0x5c5c5c5c5c5c5c5c
DATA ·backslashVec64+24(SB)/8, $0x5c5c5c5c5c5c5c5c
DATA ·backslashVec64+32(SB)/8, $0x5c5c5c5c5c5c5c5c
DATA ·backslashVec64+40(SB)/8, $0x5c5c5c5c5c5c5c5c
DATA ·backslashVec64+48(SB)/8, $0x5c5c5c5c5c5c5c5c
DATA ·backslashVec64+56(SB)/8, $0x5c5c5c5c5c5c5c5c
GLOBL ·backslashVec64(SB), RODATA|NOPTR, $64

DATA ·spaceVec64+0(SB)/8, $0x2020202020202020
DATA ·spaceVec64+8(SB)/8, $0x2020202020202020
DATA ·spaceVec64+16(SB)/8, $0x2020202020202020
DATA ·spaceVec64+24(SB)/8, $0x2020202020202020
DATA ·spaceVec64+32(SB)/8, $0x2020202020202020
DATA ·spaceVec64+40(SB)/8, $0x2020202020202020
DATA ·spaceVec64+48(SB)/8, $0x2020202020202020
DATA ·spaceVec64+56(SB)/8, $0x2020202020202020
GLOBL ·spaceVec64(SB), RODATA|NOPTR, $64
