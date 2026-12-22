#include "textflag.h"

// ARM64 stage-1 classifier, clean-block scanner, tiny scanners, and brace check.
// func classifyBlock64PackedARM(src *byte, dst *packedBlockMasks)
//
// Classifies 64 bytes as five packed uint64 masks in 16-byte chunks.
// Bit i of a mask classifies byte i of the block. A predicate lane
// holds 0xff for a match. AND with repeated weights 1,2,4,...,128
// turns it into its bit value, and three pairwise adds
// (VADDP .B16) pack the 16 lanes into one uint16 in lane H0.
// This is the ARM64 movemask sequence used by the C++ kernel.
// It needs only baseline NEON: no SVE, crypto or AVX extension.
TEXT ·classifyBlock64PackedARM(SB), NOSPLIT, $0-16
	MOVD src+0(FP), R0
	MOVD dst+8(FP), R1
	VMOVI $34, V0.B16
	VMOVI $92, V1.B16
	VMOVI $32, V2.B16
	VMOVI $32, V12.B16
	VMOVI $91, V6.B16
	VMOVI $93, V7.B16
	VMOVI $44, V10.B16
	VMOVI $58, V11.B16
	VMOVI $223, V15.B16
	MOVD $·bitWeights(SB), R3
	VLD1 (R3), [V14.B16]
	MOVD $·wsTable(SB), R3
	VLD1 (R3), [V13.B16]
	VLD1.P (R0), [V28.B16]
	VLD1.P (R0), [V29.B16]
	VLD1.P (R0), [V30.B16]
	VLD1.P (R0), [V31.B16]
	// Quotes -> R5
	VCMEQ V0.B16, V28.B16, V17.B16
	VAND V14.B16, V17.B16, V17.B16
	VCMEQ V0.B16, V29.B16, V18.B16
	VAND V14.B16, V18.B16, V18.B16
	VCMEQ V0.B16, V30.B16, V19.B16
	VAND V14.B16, V19.B16, V19.B16
	VCMEQ V0.B16, V31.B16, V20.B16
	VAND V14.B16, V20.B16, V20.B16
	VADDP V18.B16, V17.B16, V21.B16
	VADDP V20.B16, V19.B16, V22.B16
	VADDP V22.B16, V21.B16, V21.B16
	VADDP V21.B16, V21.B16, V21.B16
	VMOV V21.D[0], R5
	// Backslashes -> R6
	VCMEQ V1.B16, V28.B16, V17.B16
	VAND V14.B16, V17.B16, V17.B16
	VCMEQ V1.B16, V29.B16, V18.B16
	VAND V14.B16, V18.B16, V18.B16
	VCMEQ V1.B16, V30.B16, V19.B16
	VAND V14.B16, V19.B16, V19.B16
	VCMEQ V1.B16, V31.B16, V20.B16
	VAND V14.B16, V20.B16, V20.B16
	VADDP V18.B16, V17.B16, V21.B16
	VADDP V20.B16, V19.B16, V22.B16
	VADDP V22.B16, V21.B16, V21.B16
	VADDP V21.B16, V21.B16, V21.B16
	VMOV V21.D[0], R6
	// Whitespace -> R7
	VCMEQ V2.B16, V28.B16, V17.B16
	VTBX V28.B16, [V13.B16], V17.B16
	VAND V14.B16, V17.B16, V17.B16
	VCMEQ V2.B16, V29.B16, V18.B16
	VTBX V29.B16, [V13.B16], V18.B16
	VAND V14.B16, V18.B16, V18.B16
	VCMEQ V2.B16, V30.B16, V19.B16
	VTBX V30.B16, [V13.B16], V19.B16
	VAND V14.B16, V19.B16, V19.B16
	VCMEQ V2.B16, V31.B16, V20.B16
	VTBX V31.B16, [V13.B16], V20.B16
	VAND V14.B16, V20.B16, V20.B16
	VADDP V18.B16, V17.B16, V21.B16
	VADDP V20.B16, V19.B16, V22.B16
	VADDP V22.B16, V21.B16, V21.B16
	VADDP V21.B16, V21.B16, V21.B16
	VMOV V21.D[0], R7
	// Structural operators -> R8
	VAND V15.B16, V28.B16, V23.B16
	VCMEQ V6.B16, V23.B16, V24.B16
	VCMEQ V7.B16, V23.B16, V17.B16
	VORR V17.B16, V24.B16, V17.B16
	VCMEQ V10.B16, V28.B16, V24.B16
	VORR V17.B16, V24.B16, V17.B16
	VCMEQ V11.B16, V28.B16, V24.B16
	VORR V17.B16, V24.B16, V17.B16
	VAND V14.B16, V17.B16, V17.B16
	VAND V15.B16, V29.B16, V23.B16
	VCMEQ V6.B16, V23.B16, V24.B16
	VCMEQ V7.B16, V23.B16, V18.B16
	VORR V18.B16, V24.B16, V18.B16
	VCMEQ V10.B16, V29.B16, V24.B16
	VORR V18.B16, V24.B16, V18.B16
	VCMEQ V11.B16, V29.B16, V24.B16
	VORR V18.B16, V24.B16, V18.B16
	VAND V14.B16, V18.B16, V18.B16
	VAND V15.B16, V30.B16, V23.B16
	VCMEQ V6.B16, V23.B16, V24.B16
	VCMEQ V7.B16, V23.B16, V19.B16
	VORR V19.B16, V24.B16, V19.B16
	VCMEQ V10.B16, V30.B16, V24.B16
	VORR V19.B16, V24.B16, V19.B16
	VCMEQ V11.B16, V30.B16, V24.B16
	VORR V19.B16, V24.B16, V19.B16
	VAND V14.B16, V19.B16, V19.B16
	VAND V15.B16, V31.B16, V23.B16
	VCMEQ V6.B16, V23.B16, V24.B16
	VCMEQ V7.B16, V23.B16, V20.B16
	VORR V20.B16, V24.B16, V20.B16
	VCMEQ V10.B16, V31.B16, V24.B16
	VORR V20.B16, V24.B16, V20.B16
	VCMEQ V11.B16, V31.B16, V24.B16
	VORR V20.B16, V24.B16, V20.B16
	VAND V14.B16, V20.B16, V20.B16
	VADDP V18.B16, V17.B16, V21.B16
	VADDP V20.B16, V19.B16, V22.B16
	VADDP V22.B16, V21.B16, V21.B16
	VADDP V21.B16, V21.B16, V21.B16
	VMOV V21.D[0], R8
	// Controls -> R9
	VCMHI V28.B16, V12.B16, V17.B16
	VAND V14.B16, V17.B16, V17.B16
	VCMHI V29.B16, V12.B16, V18.B16
	VAND V14.B16, V18.B16, V18.B16
	VCMHI V30.B16, V12.B16, V19.B16
	VAND V14.B16, V19.B16, V19.B16
	VCMHI V31.B16, V12.B16, V20.B16
	VAND V14.B16, V20.B16, V20.B16
	VADDP V18.B16, V17.B16, V21.B16
	VADDP V20.B16, V19.B16, V22.B16
	VADDP V22.B16, V21.B16, V21.B16
	VADDP V21.B16, V21.B16, V21.B16
	VMOV V21.D[0], R9
	MOVD R5, 0(R1)
	MOVD R6, 8(R1)
	MOVD R7, 16(R1)
	MOVD R8, 24(R1)
	MOVD R9, 32(R1)
	RET

DATA ·bitWeights+0(SB)/8, $0x8040201008040201
DATA ·bitWeights+8(SB)/8, $0x8040201008040201
GLOBL ·bitWeights(SB), RODATA|NOPTR, $16

// Operator lookup table indexed by (byte+3)>>4, as in the C++ ARM64
// classifier, except entry 0 is 00 not FF: entry 0 covers bytes
// 0x00-0x0C and the wrapped 0xFD-0xFF, and 00 matches only NUL,
// which the control check always bails on before emission. FF
// would falsely match byte 0xFF outside strings. Bytes are:
// 00 00 ',' ':' 00 '[' ']' '{' '}' 00...
DATA ·opTable+0(SB)/8, $0x7B5D5B003A2C0000
DATA ·opTable+8(SB)/8, $0x000000000000007D
GLOBL ·opTable(SB), RODATA|NOPTR, $16

// Whitespace lookup table for TBX classification: 0xFF at 9 (tab),
// 10 (newline), and 13 (carriage return). Space is handled by the
// preserved compare lane, as in the C++ ARM64 classifier.
DATA ·wsTable+0(SB)/8, $0x0000000000000000
DATA ·wsTable+8(SB)/8, $0x0000FF0000FFFF00
GLOBL ·wsTable(SB), RODATA|NOPTR, $16


// func scanCleanBlocks64ARM(src *byte, dst *uint32, blocks, state, base uintptr,
//     vstate *uint64, braceOut *uint64) (consumed, written, newState uintptr)
//
// This leaf fuses the packed classifier with quote-state calculation and
// direct index stores. Each block is fully classified and checked before
// the first output write. The caller limits blocks by available output
// capacity at 64 uint32 slots per block. When braceOut is non-nil, each
// committed block also stores two uint64 values: the block's structural
// mask and the mask of brace characters outside strings.
TEXT ·scanCleanBlocks64ARM(SB), NOSPLIT, $0-80
	MOVD src+0(FP), R0
	MOVD dst+8(FP), R1
	MOVD R1, R11
	MOVD blocks+16(FP), R2
	MOVD state+24(FP), R10
	MOVD base+32(FP), R15
	MOVD $·bitWeights(SB), R3
	VLD1 (R3), [V14.B16]
	VMOVI $34, V0.B16
	VMOVI $92, V1.B16
	VMOVI $32, V2.B16
	VMOVI $3, V25.B16
	MOVD $·utf8B1High(SB), R3
	VLD1 (R3), [V3.B16]
	MOVD $·utf8B1Low(SB), R3
	VLD1 (R3), [V4.B16]
	MOVD $·utf8B2High(SB), R3
	VLD1 (R3), [V5.B16]
	MOVD $·utf8IncompleteMax(SB), R3
	VLD1 (R3), [V6.B16]
	VMOVI $15, V7.B16
	VMOVI $96, V8.B16
	VMOVI $112, V10.B16
	VMOVI $128, V11.B16
	VMOVI $0, V27.B16
	VMOVI $0, V12.B16
	VMOVI $0, V15.B16
	MOVD $·opTable(SB), R3
	VLD1 (R3), [V26.B16]
	MOVD $·wsTable(SB), R3
	VLD1 (R3), [V13.B16]
	AND $1, R10, R13
	NEG R13, R13
	LSR $1, R10, R14
	AND $1, R14, R14
	LSR $3, R10, R16
	AND $1, R16, R16
	MOVD braceOut+48(FP), R10
	CBZ R10, asmNoBraceTable
	VMOVI $63, V9.B16
asmNoBraceTable:
	MOVD vstate+40(FP), R25
	CBZ R25, asmNoVLoad
	MOVD R25, R3
	VLD1 (R3), [V27.B16]
	ADD $16, R3, R3
	VLD1 (R3), [V12.B16]
	ADD $16, R3, R3
	VLD1 (R3), [V15.B16]
asmNoVLoad:
	MOVD $0, R17
	MOVD $0, R4
	CBZ R2, cleanReturn
	SUB $64, R15
	MOVD $0, R19

cleanBlock:
	MOVD R0, R12
	VLD1.P 64(R12), [V28.B16, V29.B16, V30.B16, V31.B16]
	// Classify each mask over the four 16-byte chunks, then pack the
	// four chunk predicates into one 64-bit mask with a pairwise-add
	// tree in vector registers. This needs one vector-to-GPR transfer
	// per mask instead of one per chunk.
	// Quotes -> R5
	VCMEQ V0.B16, V28.B16, V17.B16
	VAND V14.B16, V17.B16, V17.B16
	VCMEQ V0.B16, V29.B16, V18.B16
	VAND V14.B16, V18.B16, V18.B16
	VCMEQ V0.B16, V30.B16, V19.B16
	VAND V14.B16, V19.B16, V19.B16
	VCMEQ V0.B16, V31.B16, V20.B16
	VAND V14.B16, V20.B16, V20.B16
	VADDP V18.B16, V17.B16, V21.B16
	VADDP V20.B16, V19.B16, V22.B16
	VADDP V22.B16, V21.B16, V21.B16
	VADDP V21.B16, V21.B16, V21.B16
	VMOV V21.D[0], R5
	// Backslashes -> R6 (always: escapes affect quote pairing and
	// the cross-block carry). Test each chunk first and pack the
	// bit mask only when a backslash is present; clean blocks skip
	// the four weight masks and pairwise-add tree.
	VCMEQ V1.B16, V28.B16, V17.B16
	VCMEQ V1.B16, V29.B16, V18.B16
	VCMEQ V1.B16, V30.B16, V19.B16
	VCMEQ V1.B16, V31.B16, V20.B16
	VORR V18.B16, V17.B16, V21.B16
	VORR V20.B16, V19.B16, V22.B16
	VORR V22.B16, V21.B16, V21.B16
	VUMAXV V21.B16, V22
	VMOV V22.D[0], R6
	AND $0x80, R6, R6
	CBZ R6, cleanNoBackslash
	VAND V14.B16, V17.B16, V17.B16
	VAND V14.B16, V18.B16, V18.B16
	VAND V14.B16, V19.B16, V19.B16
	VAND V14.B16, V20.B16, V20.B16
	VADDP V18.B16, V17.B16, V21.B16
	VADDP V20.B16, V19.B16, V22.B16
	VADDP V22.B16, V21.B16, V21.B16
	VADDP V21.B16, V21.B16, V21.B16
	VMOV V21.D[0], R6
	CBNZ R6, cleanEscapes
cleanNoBackslash:
	// No backslashes: escaped is the incoming carry bit0 only.
	MOVD $0, R24
	CBZ R16, cleanQuoteCheck
	MOVD $-2, R20
	AND R20, R5, R5
	B cleanQuoteCheck
cleanEscapes:
	MOVD $1, R4
	MOVD R6, R20
	MVN R16, R27
	AND R27, R20, R20          // potentialEscape
	LSL $1, R20, R22           // maybeEscaped
	MOVD $0xaaaaaaaaaaaaaaaa, R21
	ORR R21, R22, R22
	SUB R20, R22, R22
	EOR R21, R22, R22          // escapeAndTerminalCode
	ORR R6, R16, R23
	EOR R22, R23, R23          // escaped
	AND R22, R6, R24
	LSR $63, R24, R24          // new carry
	MVN R23, R20
	AND R5, R20, R5            // unescaped quotes
cleanQuoteCheck:
	CBZ R5, cleanNoQuotes
cleanWs:
	// Whitespace -> R7
	VCMEQ V2.B16, V28.B16, V17.B16
	VTBX V28.B16, [V13.B16], V17.B16
	VAND V14.B16, V17.B16, V17.B16
	VCMEQ V2.B16, V29.B16, V18.B16
	VTBX V29.B16, [V13.B16], V18.B16
	VAND V14.B16, V18.B16, V18.B16
	VCMEQ V2.B16, V30.B16, V19.B16
	VTBX V30.B16, [V13.B16], V19.B16
	VAND V14.B16, V19.B16, V19.B16
	VCMEQ V2.B16, V31.B16, V20.B16
	VTBX V31.B16, [V13.B16], V20.B16
	VAND V14.B16, V20.B16, V20.B16
	VADDP V18.B16, V17.B16, V21.B16
	VADDP V20.B16, V19.B16, V22.B16
	VADDP V22.B16, V21.B16, V21.B16
	VADDP V21.B16, V21.B16, V21.B16
	VMOV V21.D[0], R7
	// Structural operators -> R8
	VADD V25.B16, V28.B16, V23.B16
	VUSHR $4, V23.B16, V23.B16
	VTBL V23.B16, [V26.B16], V24.B16
	VCMEQ V24.B16, V28.B16, V17.B16
	VAND V14.B16, V17.B16, V17.B16
	VADD V25.B16, V29.B16, V23.B16
	VUSHR $4, V23.B16, V23.B16
	VTBL V23.B16, [V26.B16], V24.B16
	VCMEQ V24.B16, V29.B16, V18.B16
	VAND V14.B16, V18.B16, V18.B16
	VADD V25.B16, V30.B16, V23.B16
	VUSHR $4, V23.B16, V23.B16
	VTBL V23.B16, [V26.B16], V24.B16
	VCMEQ V24.B16, V30.B16, V19.B16
	VAND V14.B16, V19.B16, V19.B16
	VADD V25.B16, V31.B16, V23.B16
	VUSHR $4, V23.B16, V23.B16
	VTBL V23.B16, [V26.B16], V24.B16
	VCMEQ V24.B16, V31.B16, V20.B16
	VAND V14.B16, V20.B16, V20.B16
	VADDP V18.B16, V17.B16, V21.B16
	VADDP V20.B16, V19.B16, V22.B16
	VADDP V22.B16, V21.B16, V21.B16
	VADDP V21.B16, V21.B16, V21.B16
	VMOV V21.D[0], R8
cleanControls:
	// Controls -> R9
	VCMHI V28.B16, V2.B16, V17.B16
	VAND V14.B16, V17.B16, V17.B16
	VCMHI V29.B16, V2.B16, V18.B16
	VAND V14.B16, V18.B16, V18.B16
	VCMHI V30.B16, V2.B16, V19.B16
	VAND V14.B16, V19.B16, V19.B16
	VCMHI V31.B16, V2.B16, V20.B16
	VAND V14.B16, V20.B16, V20.B16
	VADDP V18.B16, V17.B16, V21.B16
	VADDP V20.B16, V19.B16, V22.B16
	VADDP V22.B16, V21.B16, V21.B16
	VADDP V21.B16, V21.B16, V21.B16
	VMOV V21.D[0], R9
	// Flush the previous block's pending mask at its base. R15 holds
	// the previous block base here and the current base afterwards.
	CBZ R19, cleanNoPending
cleanFlush:
	LSR $32, R19, R21
	CBZ R21, cleanFlushOrig
	MOVD R19, R20
	LSL $32, R20, R20
	LSR $32, R20, R20
	CBZ R20, cleanFlushHiSetup
cleanFlushLo:
	RBIT R20, R26
	CLZ R26, R3
	ADD R15, R3, R3
	MOVW.P R3, 4(R1)
	SUB $1, R20, R26
	AND R26, R20, R20
	CBNZ R20, cleanFlushLo
cleanFlushHiSetup:
	ADD $32, R15, R12
cleanFlushHiLoop:
	RBIT R21, R26
	CLZ R26, R3
	ADD R12, R3, R3
	MOVW.P R3, 4(R1)
	SUB $1, R21, R26
	AND R26, R21, R21
	CBNZ R21, cleanFlushHiLoop
	MOVD $0, R19
	B cleanNoPending
cleanFlushOrig:
	RBIT R19, R26
	CLZ R26, R3
	ADD R15, R3, R3
	MOVW.P R3, 4(R1)
	SUB $1, R19, R26
	AND R26, R19, R19
	CBNZ R19, cleanFlushOrig
cleanNoPending:
	ADD $64, R15
	ADD $64, R0
	CBZ R5, cleanNoQuoteScalar

	// Inclusive quote prefix XOR. Shifted-operand EOR folds each
	// shift into the XOR, halving the dependent chain versus
	// separate LSL+EOR pairs.
	EOR R5<<1, R5, R20
	EOR R20<<2, R20, R20
	EOR R20<<4, R20, R20
	EOR R20<<8, R20, R20
	EOR R20<<16, R20, R20
	EOR R20<<32, R20, R20
	LSR $63, R20, R27

	// inside-before incorporates the incoming string state.
cleanPrefixTail:
	EOR R5, R20
	EOR R13, R20
	MVN R7, R21
	ORR R20, R21
	AND R9, R21, R21
	CBNZ R21, cleanFlushReturn
	MVN R20, R22
	AND R6, R22, R21
	CBNZ R21, cleanFlushReturn
	MOVD R24, R16
	NEG R27, R21
	EOR R21, R13, R13
	// scalar = outside & ~(quotes | whitespace | operators). The old
	// in-string bit in the OR chain was redundant: outside bit 0 is
	// already 0 whenever the incoming state is in-string.
	ORR R5, R7, R21
	ORR R8, R21, R21
	MVN R21, R21
	AND R22, R21, R23
	// starts = scalar & ~(scalar << 1), with cross-block scalar carry.
	LSL $1, R23, R21
	MVN R21, R21
	AND R23, R21, R24
	CBZ R14, cleanNoScalarCarry
	LSR $1, R24, R21
	LSL $1, R21, R24
cleanNoScalarCarry:
	// emit = quotes | (operators & outside) | starts, held pending
	// in R19 and flushed at the next block's flush point (or at exit).
	AND R22, R8, R19
	ORR R5, R19
	ORR R24, R19
	LSR $63, R23, R14
	B cleanValidate

cleanNoQuoteScalar:
	CBNZ R13, cleanInsideSkip
	B cleanPrefixTail
cleanInsideSkip:
	CBNZ R9, cleanFlushReturn
	MOVD $0, R14
	MOVD R24, R16
	B cleanValidate

cleanNoQuotes:
	MOVD $0, R20
	MOVD $0, R27
	CBZ R13, cleanWs
	MOVD $0, R7
	MOVD $0, R8
	B cleanControls

cleanValidate:
	CBZ R25, cleanBlockDone
	VORR V28.B16, V29.B16, V20.B16
	VORR V30.B16, V31.B16, V21.B16
	VORR V21.B16, V20.B16, V20.B16
	VUMAXV V20.B16, V21
	VMOV V21.D[0], R3
	AND $0x80, R3, R3
	CBZ R3, asmUtf8Ascii
	VEXT $15, V28.B16, V27.B16, V17.B16
	VUSHR $4, V17.B16, V18.B16
	VTBL V18.B16, [V3.B16], V18.B16
	VAND V7.B16, V17.B16, V19.B16
	VTBL V19.B16, [V4.B16], V19.B16
	VUSHR $4, V28.B16, V20.B16
	VTBL V20.B16, [V5.B16], V20.B16
	VAND V19.B16, V18.B16, V24.B16
	VAND V20.B16, V24.B16, V24.B16
	VEXT $14, V28.B16, V27.B16, V21.B16
	VEXT $13, V28.B16, V27.B16, V22.B16
	VUQSUB V8.B16, V21.B16, V23.B16
	VUQSUB V10.B16, V22.B16, V21.B16
	VORR V21.B16, V23.B16, V23.B16
	VAND V11.B16, V23.B16, V23.B16
	VEOR V23.B16, V24.B16, V23.B16
	VORR V23.B16, V12.B16, V12.B16
	VEXT $15, V29.B16, V28.B16, V17.B16
	VUSHR $4, V17.B16, V18.B16
	VTBL V18.B16, [V3.B16], V18.B16
	VAND V7.B16, V17.B16, V19.B16
	VTBL V19.B16, [V4.B16], V19.B16
	VUSHR $4, V29.B16, V20.B16
	VTBL V20.B16, [V5.B16], V20.B16
	VAND V19.B16, V18.B16, V24.B16
	VAND V20.B16, V24.B16, V24.B16
	VEXT $14, V29.B16, V28.B16, V21.B16
	VEXT $13, V29.B16, V28.B16, V22.B16
	VUQSUB V8.B16, V21.B16, V23.B16
	VUQSUB V10.B16, V22.B16, V21.B16
	VORR V21.B16, V23.B16, V23.B16
	VAND V11.B16, V23.B16, V23.B16
	VEOR V23.B16, V24.B16, V23.B16
	VORR V23.B16, V12.B16, V12.B16
	VEXT $15, V30.B16, V29.B16, V17.B16
	VUSHR $4, V17.B16, V18.B16
	VTBL V18.B16, [V3.B16], V18.B16
	VAND V7.B16, V17.B16, V19.B16
	VTBL V19.B16, [V4.B16], V19.B16
	VUSHR $4, V30.B16, V20.B16
	VTBL V20.B16, [V5.B16], V20.B16
	VAND V19.B16, V18.B16, V24.B16
	VAND V20.B16, V24.B16, V24.B16
	VEXT $14, V30.B16, V29.B16, V21.B16
	VEXT $13, V30.B16, V29.B16, V22.B16
	VUQSUB V8.B16, V21.B16, V23.B16
	VUQSUB V10.B16, V22.B16, V21.B16
	VORR V21.B16, V23.B16, V23.B16
	VAND V11.B16, V23.B16, V23.B16
	VEOR V23.B16, V24.B16, V23.B16
	VORR V23.B16, V12.B16, V12.B16
	VEXT $15, V31.B16, V30.B16, V17.B16
	VUSHR $4, V17.B16, V18.B16
	VTBL V18.B16, [V3.B16], V18.B16
	VAND V7.B16, V17.B16, V19.B16
	VTBL V19.B16, [V4.B16], V19.B16
	VUSHR $4, V31.B16, V20.B16
	VTBL V20.B16, [V5.B16], V20.B16
	VAND V19.B16, V18.B16, V24.B16
	VAND V20.B16, V24.B16, V24.B16
	VEXT $14, V31.B16, V30.B16, V21.B16
	VEXT $13, V31.B16, V30.B16, V22.B16
	VUQSUB V8.B16, V21.B16, V23.B16
	VUQSUB V10.B16, V22.B16, V21.B16
	VORR V21.B16, V23.B16, V23.B16
	VAND V11.B16, V23.B16, V23.B16
	VEOR V23.B16, V24.B16, V23.B16
	VORR V23.B16, V12.B16, V12.B16
	VMOV V31.B16, V27.B16
	VCMHI V6.B16, V31.B16, V15.B16
	B asmValidatorDone
asmUtf8Ascii:
	VORR V15.B16, V12.B16, V12.B16
	VMOV V31.B16, V27.B16
asmValidatorDone:
	B cleanBlockDone
cleanBlockDone:
	CBZ R10, cleanBraceDone
	// Emit the packed structural and brace masks for this block. Among the
	// structural operators, only { } [ ] have byte value >= 64, and R22
	// removes braces inside strings.
	VCMHI V9.B16, V28.B16, V17.B16
	VAND V14.B16, V17.B16, V17.B16
	VCMHI V9.B16, V29.B16, V18.B16
	VAND V14.B16, V18.B16, V18.B16
	VCMHI V9.B16, V30.B16, V19.B16
	VAND V14.B16, V19.B16, V19.B16
	VCMHI V9.B16, V31.B16, V20.B16
	VAND V14.B16, V20.B16, V20.B16
	VADDP V18.B16, V17.B16, V21.B16
	VADDP V20.B16, V19.B16, V23.B16
	VADDP V23.B16, V21.B16, V21.B16
	VADDP V21.B16, V21.B16, V21.B16
	VMOV V21.D[0], R3
	AND R8, R3, R3
	AND R22, R3, R3
	LSL $4, R17, R20
	ADD R10, R20, R20
	MOVD R19, 0(R20)
	MOVD R3, 8(R20)
cleanBraceDone:
	ADD $1, R17
	SUB $1, R2
	CBNZ R2, cleanBlock

cleanFlushReturn:
	CBZ R19, cleanReturn
	LSR $32, R19, R21
	CBZ R21, cleanFlushReturnOrig
	MOVD R19, R20
	LSL $32, R20, R20
	LSR $32, R20, R20
	CBZ R20, cleanFlushReturnHiSetup
cleanFlushReturnLo:
	RBIT R20, R26
	CLZ R26, R3
	ADD R15, R3, R3
	MOVW.P R3, 4(R1)
	SUB $1, R20, R26
	AND R26, R20, R20
	CBNZ R20, cleanFlushReturnLo
cleanFlushReturnHiSetup:
	ADD $32, R15, R12
cleanFlushReturnHiLoop:
	RBIT R21, R26
	CLZ R26, R3
	ADD R12, R3, R3
	MOVW.P R3, 4(R1)
	SUB $1, R21, R26
	AND R26, R21, R21
	CBNZ R21, cleanFlushReturnHiLoop
	MOVD $0, R19
	B cleanReturn
cleanFlushReturnOrig:
	RBIT R19, R26
	CLZ R26, R3
	ADD R15, R3, R3
	MOVW.P R3, 4(R1)
	SUB $1, R19, R26
	AND R26, R19, R19
	CBNZ R19, cleanFlushReturnOrig

cleanReturn:
	CBZ R25, asmNoVStore
	MOVD R25, R3
	VST1 [V27.B16], (R3)
	ADD $16, R3, R3
	VST1 [V12.B16], (R3)
	ADD $16, R3, R3
	VST1 [V15.B16], (R3)
asmNoVStore:
	MOVD R17, consumed+56(FP)
	AND $1, R13, R27
	LSL $1, R14, R21
	ORR R21, R27
	LSL $3, R16, R21
	AND $8, R21, R21
	ORR R21, R27
	LSL $4, R4, R21
	ORR R21, R27
	CBZ R25, asmNoUtf8Err
	VMOV V12.D[0], R3
	VMOV V12.D[1], R26
	ORR R26, R3, R3
	CBZ R3, asmNoUtf8Err
	MOVD $4, R3
	ORR R3, R27, R27
asmNoUtf8Err:
	MOVD R27, newState+72(FP)
	SUB R11, R1, R16
	LSR $2, R16, R16
	MOVD R16, written+64(FP)
	RET

// validateBlock64 validates one 64-byte block at src (which may
// be a zero-padded tail copy), carrying lookup4 state (prev1,
// error accumulator, prev-incomplete) in vstate[0..5] across calls:
// vstate[0:2]=prev1, vstate[2:4]=error, vstate[4:6]=prevIncomplete.
// Split sequences across blocks are handled by that carried state,
// exactly as in the fused leaf check.
//
// func scanTinyBlock64ARM(src *byte, n uintptr, dst *uint32, state, base uintptr)
//     (written uintptr, flags uintptr, ok uintptr)
//
// Scans one ASCII document of at most 64 bytes (src has 64 readable
// bytes) without escapes or control bytes. State bit 0 is inString and
// bit 1 is prevScalar. It writes structural indexes to dst and returns
// flags with bit 0 for the outgoing inString state and bit 1 for
// prevScalar. Any non-ASCII byte, backslash, or bad control byte clears
// ok so the caller uses the full byte-wise path.
TEXT ·scanTinyBlock64ARM(SB), NOSPLIT, $0-64
	MOVD src+0(FP), R0
	MOVD n+8(FP), R1
	MOVD dst+16(FP), R2
	MOVD state+24(FP), R3
	VLD1.P 64(R0), [V28.B16, V29.B16, V30.B16, V31.B16]
	// Reject non-ASCII input.
	VORR V28.B16, V29.B16, V20.B16
	VORR V30.B16, V31.B16, V21.B16
	VORR V21.B16, V20.B16, V20.B16
	VUMAXV V20.B16, V21
	VMOV V21.D[0], R4
	AND $0x80, R4, R4
	CBNZ R4, tinyFallback
	// Reject any backslash.
	VMOVI $92, V1.B16
	VCMEQ V1.B16, V28.B16, V17.B16
	VCMEQ V1.B16, V29.B16, V18.B16
	VORR V18.B16, V17.B16, V17.B16
	VCMEQ V1.B16, V30.B16, V18.B16
	VORR V18.B16, V17.B16, V17.B16
	VCMEQ V1.B16, V31.B16, V18.B16
	VORR V18.B16, V17.B16, V17.B16
	VUMAXV V17.B16, V18
	VMOV V18.D[0], R4
	CBNZ R4, tinyFallback
	VMOVI $34, V0.B16
	VMOVI $32, V2.B16
	VMOVI $3, V25.B16
	MOVD $·bitWeights(SB), R4
	VLD1 (R4), [V14.B16]
	MOVD $·wsTable(SB), R4
	VLD1 (R4), [V13.B16]
	MOVD $·opTable(SB), R4
	VLD1 (R4), [V26.B16]
	// Quotes -> R5
	VCMEQ V0.B16, V28.B16, V17.B16
	VAND V14.B16, V17.B16, V17.B16
	VCMEQ V0.B16, V29.B16, V18.B16
	VAND V14.B16, V18.B16, V18.B16
	VCMEQ V0.B16, V30.B16, V19.B16
	VAND V14.B16, V19.B16, V19.B16
	VCMEQ V0.B16, V31.B16, V20.B16
	VAND V14.B16, V20.B16, V20.B16
	VADDP V18.B16, V17.B16, V21.B16
	VADDP V20.B16, V19.B16, V22.B16
	VADDP V22.B16, V21.B16, V21.B16
	VADDP V21.B16, V21.B16, V21.B16
	VMOV V21.D[0], R5
	// Whitespace -> R7
	VCMEQ V2.B16, V28.B16, V17.B16
	VTBX V28.B16, [V13.B16], V17.B16
	VAND V14.B16, V17.B16, V17.B16
	VCMEQ V2.B16, V29.B16, V18.B16
	VTBX V29.B16, [V13.B16], V18.B16
	VAND V14.B16, V18.B16, V18.B16
	VCMEQ V2.B16, V30.B16, V19.B16
	VTBX V30.B16, [V13.B16], V19.B16
	VAND V14.B16, V19.B16, V19.B16
	VCMEQ V2.B16, V31.B16, V20.B16
	VTBX V31.B16, [V13.B16], V20.B16
	VAND V14.B16, V20.B16, V20.B16
	VADDP V18.B16, V17.B16, V21.B16
	VADDP V20.B16, V19.B16, V22.B16
	VADDP V22.B16, V21.B16, V21.B16
	VADDP V21.B16, V21.B16, V21.B16
	VMOV V21.D[0], R7
	// Structural operators -> R8
	VADD V25.B16, V28.B16, V23.B16
	VUSHR $4, V23.B16, V23.B16
	VTBL V23.B16, [V26.B16], V24.B16
	VCMEQ V24.B16, V28.B16, V17.B16
	VAND V14.B16, V17.B16, V17.B16
	VADD V25.B16, V29.B16, V23.B16
	VUSHR $4, V23.B16, V23.B16
	VTBL V23.B16, [V26.B16], V24.B16
	VCMEQ V24.B16, V29.B16, V18.B16
	VAND V14.B16, V18.B16, V18.B16
	VADD V25.B16, V30.B16, V23.B16
	VUSHR $4, V23.B16, V23.B16
	VTBL V23.B16, [V26.B16], V24.B16
	VCMEQ V24.B16, V30.B16, V19.B16
	VAND V14.B16, V19.B16, V19.B16
	VADD V25.B16, V31.B16, V23.B16
	VUSHR $4, V23.B16, V23.B16
	VTBL V23.B16, [V26.B16], V24.B16
	VCMEQ V24.B16, V31.B16, V20.B16
	VAND V14.B16, V20.B16, V20.B16
	VADDP V18.B16, V17.B16, V21.B16
	VADDP V20.B16, V19.B16, V22.B16
	VADDP V22.B16, V21.B16, V21.B16
	VADDP V21.B16, V21.B16, V21.B16
	VMOV V21.D[0], R8
	// Controls -> R9
	VCMHI V28.B16, V2.B16, V17.B16
	VAND V14.B16, V17.B16, V17.B16
	VCMHI V29.B16, V2.B16, V18.B16
	VAND V14.B16, V18.B16, V18.B16
	VCMHI V30.B16, V2.B16, V19.B16
	VAND V14.B16, V19.B16, V19.B16
	VCMHI V31.B16, V2.B16, V20.B16
	VAND V14.B16, V20.B16, V20.B16
	VADDP V18.B16, V17.B16, V21.B16
	VADDP V20.B16, V19.B16, V22.B16
	VADDP V22.B16, V21.B16, V21.B16
	VADDP V21.B16, V21.B16, V21.B16
	VMOV V21.D[0], R9
	// Valid prefix mask.
	CMP $64, R1
	BNE tinyNot64
	MOVD $-1, R4
	B tinyMaskDone
tinyNot64:
	MOVD $1, R6
	LSL R1, R6, R6
	SUB $1, R6, R4
tinyMaskDone:
	AND R4, R5, R5
	AND R4, R7, R7
	AND R4, R8, R8
	AND R4, R9, R9
	// Quote prefix parity and inside string mask.
	MOVD R5, R10
	EOR R5<<1, R5, R10
	EOR R10<<2, R10, R10
	EOR R10<<4, R10, R10
	EOR R10<<8, R10, R10
	EOR R10<<16, R10, R10
	EOR R10<<32, R10, R10
	MOVD R10, R11
	EOR R5, R11, R11
	AND $1, R3, R6
	CBZ R6, tinyNotInString
	MVN R11, R11
tinyNotInString:
	AND R4, R11, R11
	MVN R11, R12
	AND R4, R12, R12
	// Reject bad control bytes.
	MVN R7, R13
	ORR R11, R13, R13
	AND R9, R13, R13
	CBNZ R13, tinyFallback
	// Scalar starts.
	ORR R5, R7, R15
	ORR R8, R15, R15
	MVN R15, R15
	AND R12, R15, R14
	LSL $1, R14, R15
	MVN R15, R15
	AND R14, R15, R15
	AND $2, R3, R16
	CBZ R16, tinyNoPrev
	AND $-2, R15, R15
tinyNoPrev:
	// Emit quotes, outside operators, and scalar starts.
	AND R12, R8, R19
	ORR R5, R19, R19
	ORR R15, R19, R19
	MOVD base+32(FP), R21
	MOVD $0, R6
	CBZ R19, tinyEmitDone
tinyEmitLoop:
	RBIT R19, R20
	CLZ R20, R20
	ADD R21, R20, R22
	MOVW R22, (R2)
	ADD $4, R2, R2
	ADD $1, R6, R6
	SUB $1, R19, R20
	AND R20, R19, R19
	CBNZ R19, tinyEmitLoop
tinyEmitDone:
	// Outgoing inString is incoming state XOR quote parity.
	LSR $63, R10, R16
	AND $1, R3, R17
	EOR R16, R17, R17
	// Outgoing prevScalar is the last valid scalar bit.
	SUB $1, R1, R16
	MOVD $1, R21
	LSL R16, R21, R21
	AND R14, R21, R21
	CBZ R21, tinyPrevZero
	ORR $2, R17, R17
tinyPrevZero:
	MOVD R17, R7
	MOVD R6, written+40(FP)
	MOVD R7, flags+48(FP)
	MOVD $1, R8
	MOVD R8, ok+56(FP)
	RET
tinyFallback:
	MOVD ZR, written+40(FP)
	MOVD ZR, flags+48(FP)
	MOVD ZR, ok+56(FP)
	RET

// func scanTinyBlock32ARM(src *byte, n uintptr, dst *uint32, state uintptr)
//     (written uintptr, flags uintptr, ok uintptr)
//
// Two-vector variant of scanTinyBlock64ARM for documents of at most 32
// bytes. It loads the same padded block but classifies only the first two
// 16-byte vectors, then reuses the same packing and prefix logic.
TEXT ·scanTinyBlock32ARM(SB), NOSPLIT, $0-56
	MOVD src+0(FP), R0
	MOVD n+8(FP), R1
	MOVD dst+16(FP), R2
	MOVD state+24(FP), R3
	CMP $16, R1
	BLS tiny16Path
	VLD1.P 32(R0), [V28.B16, V29.B16]
	// Reject non-ASCII input.
	VORR V28.B16, V29.B16, V20.B16
	VUMAXV V20.B16, V21
	VMOV V21.D[0], R4
	AND $0x80, R4, R4
	CBNZ R4, t32Fallback
	// Reject any backslash.
	VMOVI $92, V1.B16
	VCMEQ V1.B16, V28.B16, V17.B16
	VCMEQ V1.B16, V29.B16, V18.B16
	VORR V18.B16, V17.B16, V17.B16
	VUMAXV V17.B16, V18
	VMOV V18.D[0], R4
	CBNZ R4, t32Fallback
	VEOR V22.B16, V22.B16, V22.B16
	VMOVI $34, V0.B16
	VMOVI $32, V2.B16
	VMOVI $3, V25.B16
	MOVD $·bitWeights(SB), R4
	VLD1 (R4), [V14.B16]
	MOVD $·wsTable(SB), R4
	VLD1 (R4), [V13.B16]
	MOVD $·opTable(SB), R4
	VLD1 (R4), [V26.B16]
	// Quotes -> R5
	VCMEQ V0.B16, V28.B16, V17.B16
	VAND V14.B16, V17.B16, V17.B16
	VCMEQ V0.B16, V29.B16, V18.B16
	VAND V14.B16, V18.B16, V18.B16
	VADDP V18.B16, V17.B16, V21.B16
	VADDP V22.B16, V21.B16, V21.B16
	VADDP V21.B16, V21.B16, V21.B16
	VMOV V21.D[0], R5
	// Whitespace -> R7
	VCMEQ V2.B16, V28.B16, V17.B16
	VTBX V28.B16, [V13.B16], V17.B16
	VAND V14.B16, V17.B16, V17.B16
	VCMEQ V2.B16, V29.B16, V18.B16
	VTBX V29.B16, [V13.B16], V18.B16
	VAND V14.B16, V18.B16, V18.B16
	VADDP V18.B16, V17.B16, V21.B16
	VADDP V22.B16, V21.B16, V21.B16
	VADDP V21.B16, V21.B16, V21.B16
	VMOV V21.D[0], R7
	// Structural operators -> R8
	VADD V25.B16, V28.B16, V23.B16
	VUSHR $4, V23.B16, V23.B16
	VTBL V23.B16, [V26.B16], V24.B16
	VCMEQ V24.B16, V28.B16, V17.B16
	VAND V14.B16, V17.B16, V17.B16
	VADD V25.B16, V29.B16, V23.B16
	VUSHR $4, V23.B16, V23.B16
	VTBL V23.B16, [V26.B16], V24.B16
	VCMEQ V24.B16, V29.B16, V18.B16
	VAND V14.B16, V18.B16, V18.B16
	VADDP V18.B16, V17.B16, V21.B16
	VADDP V22.B16, V21.B16, V21.B16
	VADDP V21.B16, V21.B16, V21.B16
	VMOV V21.D[0], R8
	// Controls -> R9
	VCMHI V28.B16, V2.B16, V17.B16
	VAND V14.B16, V17.B16, V17.B16
	VCMHI V29.B16, V2.B16, V18.B16
	VAND V14.B16, V18.B16, V18.B16
	VADDP V18.B16, V17.B16, V21.B16
	VADDP V22.B16, V21.B16, V21.B16
	VADDP V21.B16, V21.B16, V21.B16
	VMOV V21.D[0], R9
	// Valid prefix mask for up to 32 bytes.
	MOVD $1, R6
	LSL R1, R6, R6
	SUB $1, R6, R4
	AND R4, R5, R5
	AND R4, R7, R7
	AND R4, R8, R8
	AND R4, R9, R9
	// Quote prefix parity and inside string mask.
	MOVD R5, R10
	EOR R5<<1, R5, R10
	EOR R10<<2, R10, R10
	EOR R10<<4, R10, R10
	EOR R10<<8, R10, R10
	EOR R10<<16, R10, R10
	MOVD R10, R11
	EOR R5, R11, R11
	AND $1, R3, R6
	CBZ R6, t32NotInString
	MVN R11, R11
t32NotInString:
	AND R4, R11, R11
	MVN R11, R12
	AND R4, R12, R12
	// Reject bad control bytes.
	MVN R7, R13
	ORR R11, R13, R13
	AND R9, R13, R13
	CBNZ R13, t32Fallback
	// Scalar starts.
	ORR R5, R7, R15
	ORR R8, R15, R15
	MVN R15, R15
	AND R12, R15, R14
	LSL $1, R14, R15
	MVN R15, R15
	AND R14, R15, R15
	AND $2, R3, R16
	CBZ R16, t32NoPrev
	AND $-2, R15, R15
t32NoPrev:
	// Emit quotes, outside operators, and scalar starts.
	AND R12, R8, R19
	ORR R5, R19, R19
	ORR R15, R19, R19
	MOVD $0, R6
	CBZ R19, t32EmitDone
	MOVD $·tinyEmitCount(SB), R21
	AND $0xff, R19, R22
	CBZ R22, t32Skip0
	MOVD $·tinyEmitPos0(SB), R20
	ADD R22<<5, R20, R20
	VLD1 (R20), [V3.B16]
	ADD $16, R20, R20
	VLD1 (R20), [V4.B16]
	VST1 [V3.B16], (R2)
	ADD $16, R2, R20
	VST1 [V4.B16], (R20)
	MOVBU (R21)(R22), R23
	ADD R23<<2, R2, R2
	ADD R23, R6, R6
t32Skip0:
	UBFX $8, R19, $8, R22
	CBZ R22, t32Skip1
	MOVD $·tinyEmitPos8(SB), R20
	ADD R22<<5, R20, R20
	VLD1 (R20), [V3.B16]
	ADD $16, R20, R20
	VLD1 (R20), [V4.B16]
	VST1 [V3.B16], (R2)
	ADD $16, R2, R20
	VST1 [V4.B16], (R20)
	MOVBU (R21)(R22), R23
	ADD R23<<2, R2, R2
	ADD R23, R6, R6
t32Skip1:
	UBFX $16, R19, $8, R22
	CBZ R22, t32Skip2
	MOVD $·tinyEmitPos16(SB), R20
	ADD R22<<5, R20, R20
	VLD1 (R20), [V3.B16]
	ADD $16, R20, R20
	VLD1 (R20), [V4.B16]
	VST1 [V3.B16], (R2)
	ADD $16, R2, R20
	VST1 [V4.B16], (R20)
	MOVBU (R21)(R22), R23
	ADD R23<<2, R2, R2
	ADD R23, R6, R6
t32Skip2:
	UBFX $24, R19, $8, R22
	CBZ R22, t32Skip3
	MOVD $·tinyEmitPos24(SB), R20
	ADD R22<<5, R20, R20
	VLD1 (R20), [V3.B16]
	ADD $16, R20, R20
	VLD1 (R20), [V4.B16]
	VST1 [V3.B16], (R2)
	ADD $16, R2, R20
	VST1 [V4.B16], (R20)
	MOVBU (R21)(R22), R23
	ADD R23<<2, R2, R2
	ADD R23, R6, R6
t32Skip3:
t32EmitDone:
	// Outgoing inString is incoming state XOR quote parity.
	LSR $31, R10, R16
	AND $1, R16, R16
	AND $1, R3, R17
	EOR R16, R17, R17
	// Outgoing prevScalar is the last valid scalar bit.
	SUB $1, R1, R16
	MOVD $1, R21
	LSL R16, R21, R21
	AND R14, R21, R21
	CBZ R21, t32PrevZero
	ORR $2, R17, R17
t32PrevZero:
	MOVD R17, R7
	MOVD R6, written+32(FP)
	MOVD R7, flags+40(FP)
	MOVD $1, R8
	MOVD R8, ok+48(FP)
	RET
tiny16Path:
	VLD1 (R0), [V28.B16]
	// Reject non-ASCII input.
	VUMAXV V28.B16, V21
	VMOV V21.D[0], R4
	AND $0x80, R4, R4
	CBNZ R4, t16Fallback
	// Reject any backslash.
	VMOVI $92, V1.B16
	VCMEQ V1.B16, V28.B16, V17.B16
	VUMAXV V17.B16, V18
	VMOV V18.D[0], R4
	CBNZ R4, t16Fallback
	VEOR V22.B16, V22.B16, V22.B16
	VMOVI $34, V0.B16
	VMOVI $32, V2.B16
	VMOVI $3, V25.B16
	MOVD $·bitWeights(SB), R4
	VLD1 (R4), [V14.B16]
	MOVD $·wsTable(SB), R4
	VLD1 (R4), [V13.B16]
	MOVD $·opTable(SB), R4
	VLD1 (R4), [V26.B16]
	// Quotes -> R5
	VCMEQ V0.B16, V28.B16, V17.B16
	VAND V14.B16, V17.B16, V17.B16
	VADDP V22.B16, V17.B16, V21.B16
	VADDP V22.B16, V21.B16, V21.B16
	VADDP V21.B16, V21.B16, V21.B16
	VMOV V21.D[0], R5
	// Whitespace -> R7
	VCMEQ V2.B16, V28.B16, V17.B16
	VTBX V28.B16, [V13.B16], V17.B16
	VAND V14.B16, V17.B16, V17.B16
	VADDP V22.B16, V17.B16, V21.B16
	VADDP V22.B16, V21.B16, V21.B16
	VADDP V21.B16, V21.B16, V21.B16
	VMOV V21.D[0], R7
	// Structural operators -> R8
	VADD V25.B16, V28.B16, V23.B16
	VUSHR $4, V23.B16, V23.B16
	VTBL V23.B16, [V26.B16], V24.B16
	VCMEQ V24.B16, V28.B16, V17.B16
	VAND V14.B16, V17.B16, V17.B16
	VADDP V22.B16, V17.B16, V21.B16
	VADDP V22.B16, V21.B16, V21.B16
	VADDP V21.B16, V21.B16, V21.B16
	VMOV V21.D[0], R8
	// Controls -> R9
	VCMHI V28.B16, V2.B16, V17.B16
	VAND V14.B16, V17.B16, V17.B16
	VADDP V22.B16, V17.B16, V21.B16
	VADDP V22.B16, V21.B16, V21.B16
	VADDP V21.B16, V21.B16, V21.B16
	VMOV V21.D[0], R9
	// Valid prefix mask for up to 16 bytes.
	MOVD $1, R6
	LSL R1, R6, R6
	SUB $1, R6, R4
	AND R4, R5, R5
	AND R4, R7, R7
	AND R4, R8, R8
	AND R4, R9, R9
	// Quote prefix parity and inside string mask.
	MOVD R5, R10
	EOR R5<<1, R5, R10
	EOR R10<<2, R10, R10
	EOR R10<<4, R10, R10
	EOR R10<<8, R10, R10
	MOVD R10, R11
	EOR R5, R11, R11
	AND $1, R3, R6
	CBZ R6, t16NotInString
	MVN R11, R11
t16NotInString:
	AND R4, R11, R11
	MVN R11, R12
	AND R4, R12, R12
	// Reject bad control bytes.
	MVN R7, R13
	ORR R11, R13, R13
	AND R9, R13, R13
	CBNZ R13, t16Fallback
	// Scalar starts.
	ORR R5, R7, R15
	ORR R8, R15, R15
	MVN R15, R15
	AND R12, R15, R14
	LSL $1, R14, R15
	MVN R15, R15
	AND R14, R15, R15
	AND $2, R3, R16
	CBZ R16, t16NoPrev
	AND $-2, R15, R15
t16NoPrev:
	// Emit quotes, outside operators, and scalar starts.
	AND R12, R8, R19
	ORR R5, R19, R19
	ORR R15, R19, R19
	MOVD $0, R6
	CBZ R19, t16EmitDone
	MOVD $·tinyEmitCount(SB), R21
	AND $0xff, R19, R22
	CBZ R22, t16Skip0
	MOVD $·tinyEmitPos0(SB), R20
	ADD R22<<5, R20, R20
	VLD1 (R20), [V3.B16]
	ADD $16, R20, R20
	VLD1 (R20), [V4.B16]
	VST1 [V3.B16], (R2)
	ADD $16, R2, R20
	VST1 [V4.B16], (R20)
	MOVBU (R21)(R22), R23
	ADD R23<<2, R2, R2
	ADD R23, R6, R6
t16Skip0:
	UBFX $8, R19, $8, R22
	CBZ R22, t16Skip1
	MOVD $·tinyEmitPos8(SB), R20
	ADD R22<<5, R20, R20
	VLD1 (R20), [V3.B16]
	ADD $16, R20, R20
	VLD1 (R20), [V4.B16]
	VST1 [V3.B16], (R2)
	ADD $16, R2, R20
	VST1 [V4.B16], (R20)
	MOVBU (R21)(R22), R23
	ADD R23<<2, R2, R2
	ADD R23, R6, R6
t16Skip1:
t16EmitDone:
	// Outgoing inString is incoming state XOR quote parity.
	LSR $15, R10, R16
	AND $1, R16, R16
	AND $1, R3, R17
	EOR R16, R17, R17
	// Outgoing prevScalar is the last valid scalar bit.
	SUB $1, R1, R16
	MOVD $1, R21
	LSL R16, R21, R21
	AND R14, R21, R21
	CBZ R21, t16PrevZero
	ORR $2, R17, R17
t16PrevZero:
	MOVD R17, R7
	MOVD R6, written+32(FP)
	MOVD R7, flags+40(FP)
	MOVD $1, R8
	MOVD R8, ok+48(FP)
	RET
t16Fallback:
	MOVD ZR, written+32(FP)
	MOVD ZR, flags+40(FP)
	MOVD ZR, ok+48(FP)
	RET
t32Fallback:
	MOVD ZR, written+32(FP)
	MOVD ZR, flags+40(FP)
	MOVD ZR, ok+48(FP)
	RET

// func checkBraces64ARM(braces *uint64, src *byte, blocks, maxDepth uintptr) (ok uintptr)
//
// Validates that the braces reported in braces[2*i+1] are properly nested,
// type matched, and no deeper than maxDepth. It does not modify the input.
TEXT ·checkBraces64ARM(SB), NOSPLIT, $0-40
	MOVD braces+0(FP), R0
	MOVD src+8(FP), R1
	MOVD blocks+16(FP), R2
	MOVD maxDepth+24(FP), R3
	MOVD $0, R4 // opener type stack, bit depth-1
	MOVD $0, R5 // depth
	CBZ R2, cbDone
cbBlock:
	MOVD 8(R0), R7
	CBZ R7, cbNextBlock
cbBit:
	RBIT R7, R8
	CLZ R8, R8
	SUB $1, R7, R12
	AND R12, R7, R7
	MOVBU (R1)(R8), R9
	AND $2, R9, R10
	CBZ R10, cbClose
	ADD $1, R5, R5
	SUB R3, R5, R12
	CMP $0, R12
	BGT cbFail
	CMP $64, R5
	BHI cbFail
	LSR $5, R9, R10
	AND $1, R10, R10
	LSL $1, R4, R4
	ORR R10, R4, R4
	B cbNextBit
cbClose:
	CBZ R5, cbFail
	LSR $5, R9, R10
	AND $1, R10, R10
	AND $1, R4, R11
	SUB R10, R11, R12
	CMP $0, R12
	BNE cbFail
	LSR $1, R4, R4
	SUB $1, R5, R5
cbNextBit:
	CBNZ R7, cbBit
cbNextBlock:
	ADD $64, R1, R1
	ADD $16, R0, R0
	SUB $1, R2, R2
	CBNZ R2, cbBlock
cbDone:
	CBNZ R5, cbFail
	MOVD $1, R12
	MOVD R12, ret+32(FP)
	RET
cbFail:
	MOVD ZR, ret+32(FP)
	RET

// UTF-8 lookup4 constants shared with the fused clean-block validation path.
DATA ·utf8B1High+0(SB)/8, $0x0202020202020202
DATA ·utf8B1High+8(SB)/8, $0x4915012180808080
GLOBL ·utf8B1High(SB), RODATA|NOPTR, $16
DATA ·utf8B1Low+0(SB)/8, $0xCBCBCB8B8383A3E7
DATA ·utf8B1Low+8(SB)/8, $0xCBCBDBCBCBCBCBCB
GLOBL ·utf8B1Low(SB), RODATA|NOPTR, $16
DATA ·utf8B2High+0(SB)/8, $0x0101010101010101
DATA ·utf8B2High+8(SB)/8, $0x01010101BABAAEE6
GLOBL ·utf8B2High(SB), RODATA|NOPTR, $16
DATA ·utf8IncompleteMax+0(SB)/8, $0xFFFFFFFFFFFFFFFF
DATA ·utf8IncompleteMax+8(SB)/8, $0xBFDFEFFFFFFFFFFF
GLOBL ·utf8IncompleteMax(SB), RODATA|NOPTR, $16
