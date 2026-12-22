#include "textflag.h"

// escapePlainARM copies plain (non-special) bytes from src[0:n] to
// dst until the first byte that needs escaping (quote, backslash,
// or control < 0x20) or n is exhausted, and returns the count
// copied. It copies only bytes before the first special byte and never
// reads or writes outside the complete chunks within n. Two 16-byte
// chunks are processed per iteration while at least 32 bytes remain,
// then one final chunk when at least 16 remain; a Go wrapper handles
// shorter tails and inputs below 16 bytes.
//
// func escapePlainARM(src *byte, dst *byte, n uintptr) uintptr
TEXT ·escapePlainARM(SB), NOSPLIT, $0-32
	MOVD src+0(FP), R0
	MOVD dst+8(FP), R1
	MOVD n+16(FP), R2
	ADD R2, R0, R2
	VMOVI $34, V0.B16
	VMOVI $92, V1.B16
	VMOVI $32, V2.B16
	MOVD $0, R3
loop32:
	SUB R0, R2, R4
	CMP $32, R4
	BLO tail16
	MOVD R0, R6
	VLD1.P 32(R0), [V16.B16, V17.B16]
	VCMEQ V0.B16, V16.B16, V18.B16
	VCMEQ V1.B16, V16.B16, V19.B16
	VCMHI V16.B16, V2.B16, V20.B16
	VORR V18.B16, V19.B16, V18.B16
	VORR V18.B16, V20.B16, V20.B16
	VCMEQ V0.B16, V17.B16, V18.B16
	VCMEQ V1.B16, V17.B16, V19.B16
	VCMHI V17.B16, V2.B16, V22.B16
	VORR V18.B16, V19.B16, V18.B16
	VORR V18.B16, V22.B16, V22.B16
	VORR V20.B16, V22.B16, V21.B16
	VUMAXV V21.B16, V23
	VMOV V23.H[0], R4
	CBZ R4, plainBoth
	VUMAXV V20.B16, V23
	VMOV V23.H[0], R4
	CBNZ R4, specialFirst
	MOVD $16, R5
	B specialMask
specialFirst:
	VMOV V20.B16, V22.B16
	MOVD $0, R5
	B specialMask
plainBoth:
	VST1.P [V16.B16, V17.B16], 32(R1)
	ADD $32, R3, R3
	B loop32
tail16:
	SUB R0, R2, R4
	CMP $16, R4
	BLO done
	MOVD R0, R6
	VLD1 (R0), [V16.B16]
	VCMEQ V0.B16, V16.B16, V18.B16
	VCMEQ V1.B16, V16.B16, V19.B16
	VCMHI V16.B16, V2.B16, V20.B16
	VORR V18.B16, V19.B16, V18.B16
	VORR V18.B16, V20.B16, V20.B16
	VUMAXV V20.B16, V23
	VMOV V23.H[0], R4
	CBZ R4, tailPlain
	VMOV V20.B16, V22.B16
	MOVD $0, R5
specialMask:
	MOVD $·bitWeights(SB), R4
	VLD1 (R4), [V14.B16]
	VAND V14.B16, V22.B16, V22.B16
	VADDP V22.B16, V22.B16, V22.B16
	VADDP V22.B16, V22.B16, V22.B16
	VADDP V22.B16, V22.B16, V22.B16
	VMOV V22.H[0], R4
	RBIT R4, R4
	CLZ R4, R4
	ADD R5, R4, R4
	// Copy only the plain prefix before the special byte. The chunk start
	// is in R6 and the destination chunk start is still in R1.
	MOVD R4, R8
	MOVD R6, R7
specialCopy:
	CBZ R8, specialCopyDone
	MOVBU (R7), R9
	MOVB R9, (R1)
	ADD $1, R7, R7
	ADD $1, R1, R1
	SUB $1, R8, R8
	B specialCopy
specialCopyDone:
	ADD R4, R3, R3
	MOVD R3, ret+24(FP)
	RET
tailPlain:
	VST1 [V16.B16], (R1)
	ADD $16, R3, R3
done:
	MOVD R3, ret+24(FP)
	RET

DATA ·bitWeights+0(SB)/8, $0x8040201008040201
DATA ·bitWeights+8(SB)/8, $0x8040201008040201
GLOBL ·bitWeights(SB), RODATA|NOPTR, $16
