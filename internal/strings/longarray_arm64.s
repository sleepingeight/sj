#include "textflag.h"

// appendPlainQuotedStringsARM writes a JSON array of quoted plain strings.
// Each string header is {data pointer, length}; the caller guarantees every
// length is at least 33 and that dst has room for the unescaped array. Two
// 16-byte chunks are checked and copied per iteration, then one chunk and a
// scalar tail. Any byte needing escaping returns -1.
//
// func appendPlainQuotedStringsARM(dst *byte, values *string, count int) int
// Align the entry so the chunk loop's fetch alignment does not depend on
// the link layout of earlier functions.
TEXT ·appendPlainQuotedStringsARM(SB), NOSPLIT, $0-32
	PCALIGN $64
	MOVD dst+0(FP), R0
	MOVD R0, R10
	MOVD values+8(FP), R1
	MOVD count+16(FP), R2
	VMOVI $34, V0.B16
	VMOVI $92, V1.B16
	VMOVI $32, V2.B16
	MOVD $91, R6
	MOVB R6, (R0)
	ADD $1, R0, R0
elementLoop:
	MOVD 0(R1), R3
	MOVD 8(R1), R4
	ADD $16, R1, R1
	MOVD $34, R6
	MOVB R6, (R0)
	ADD $1, R0, R0
	ADD R3, R4, R4
chunkLoop32:
	SUB R3, R4, R6
	CMP $32, R6
	BLO tailCheck16
	VLD1.P 32(R3), [V16.B16, V17.B16]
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
	VMOV V23.H[0], R6
	CBNZ R6, fail
	VST1.P [V16.B16, V17.B16], 32(R0)
	B chunkLoop32
tailCheck16:
	SUB R3, R4, R6
	CMP $16, R6
	BLO tailBytes
	VLD1 (R3), [V16.B16]
	VCMEQ V0.B16, V16.B16, V18.B16
	VCMEQ V1.B16, V16.B16, V19.B16
	VCMHI V16.B16, V2.B16, V20.B16
	VORR V18.B16, V19.B16, V18.B16
	VORR V18.B16, V20.B16, V20.B16
	VUMAXV V20.B16, V23
	VMOV V23.H[0], R6
	CBNZ R6, fail
	VST1 [V16.B16], (R0)
	ADD $16, R3, R3
	ADD $16, R0, R0
tailBytes:
	SUB R3, R4, R6
	CBZ R6, tailDone
	MOVBU (R3), R6
	CMP $92, R6
	BEQ fail
	CMP $34, R6
	BEQ fail
	CMP $32, R6
	BLO fail
	MOVB R6, (R0)
	ADD $1, R3, R3
	ADD $1, R0, R0
	B tailBytes
tailDone:
	MOVD $34, R6
	MOVB R6, (R0)
	ADD $1, R0, R0
	SUB $1, R2, R2
	CBZ R2, allDone
	MOVD $44, R6
	MOVB R6, (R0)
	ADD $1, R0, R0
	B elementLoop
allDone:
	MOVD $93, R6
	MOVB R6, (R0)
	ADD $1, R0, R0
	SUB R10, R0, R6
	MOVD R6, ret+24(FP)
	RET
fail:
	MOVD $-1, R6
	MOVD R6, ret+24(FP)
	RET
