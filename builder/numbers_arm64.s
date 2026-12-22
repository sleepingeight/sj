#include "textflag.h"

// ARM64 leaf appenders for Builder.AppendInt64 and AppendUint64.
// The common path (depth 0, enough capacity) formats directly into the
// builder buffer; container state and growth tail-branch to the Go
// implementations. Builder.buf layout: ptr +0, len +8, cap +16;
// depth at +72.

// func appendInt64ARM(b *Builder, v int64)
TEXT ·appendInt64ARM(SB), NOSPLIT, $0-16
	MOVD b+0(FP), R0
	MOVD v+8(FP), R1
	MOVD 72(R0), R2
	CBNZ R2, i_fallback
	MOVD 8(R0), R3
	MOVD 16(R0), R4
	SUB R3, R4, R5
	CMP $25, R5
	BLT i_fallback
	MOVD (R0), R6
	MOVD $45, R9
	MOVB R9, (R6)(R3)
	LSR $63, R1, R9
	ADD R3, R9, R7
	ASR $63, R1, R9
	EOR R9, R1, R8
	SUB R9, R8, R8
	// Common write of decimal u (R8) at base R6 + p R7.
	CMP $100, R8
	BHS i_ge100
	MOVD $·numberTableBases(SB), R9
	MOVD (R9), R9
	MOVHU (R9)(R8<<1), R11
	MOVH R11, (R6)(R7)
	CMP $10, R8
	CINC HS, R7, R7
	ADD $1, R7, R7
	MOVD R7, 8(R0)
	RET
i_ge100:
	MOVD $·numberTableBases(SB), R25
	MOVD 8(R25), R25
	CMP $100000000, R8
	BHS i_big
	CMP $10000, R8
	BHS i_small_five8
	CMP $1000, R8
	CSET LO, R12
	CMP $100, R8
	CINC LO, R12, R12
	CMP $10, R8
	CINC LO, R12, R12
	MOVD $4, R16
	SUB R12, R16, R16
	ADD R8<<2, R25, R9
	ADD R12, R9, R9
	MOVWU (R9), R14
	MOVW R14, (R6)(R7)
	ADD R16, R7, R7
	MOVD R7, 8(R0)
	RET
i_small_five8:
	MOVD $109951163, R22
	MOVD $10000, R26
	MUL R8, R22, R11
	LSR $40, R11, R11
	MSUB R26, R8, R11, R15
	CMP $1000, R11
	CSET LO, R12
	CMP $100, R11
	CINC LO, R12, R12
	CMP $10, R11
	CINC LO, R12, R12
	MOVD $4, R16
	SUB R12, R16, R16
	ADD R11<<2, R25, R9
	ADD R12, R9, R9
	MOVWU (R9), R14
	MOVW R14, (R6)(R7)
	ADD R16, R7, R7
	ADD R15<<2, R25, R9
	MOVWU (R9), R11
	MOVW R11, (R6)(R7)
	ADD $4, R7, R7
	MOVD R7, 8(R0)
	RET
i_big:
	// Preload the constants used by 9-20 digit paths.
	MOVD $·intFormatConsts(SB), R9
	LDP (R9), (R24, R23)
	LDP 16(R9), (R22, R26)
	UMULH R24, R8, R10
	LSR $26, R10, R10
	MSUB R23, R8, R10, R13
	CMP R23, R10
	BHS i_top
	CMP R26, R10
	BHS i_big_five8
	CMP $1000, R10
	CSET LO, R12
	CMP $100, R10
	CINC LO, R12, R12
	CMP $10, R10
	CINC LO, R12, R12
	MOVD $4, R16
	SUB R12, R16, R16
	ADD R10<<2, R25, R9
	ADD R12, R9, R9
	MOVWU (R9), R14
	MOVW R14, (R6)(R7)
	ADD R16, R7, R7
	B i_write_low
	// Keep the 13-16 digit path aligned across link layouts.
	PCALIGN $32
i_big_five8:
	MUL R10, R22, R11
	LSR $40, R11, R11
	MSUB R26, R10, R11, R15
	CMP $1000, R11
	CSET LO, R12
	CMP $100, R11
	CINC LO, R12, R12
	CMP $10, R11
	CINC LO, R12, R12
	MOVD $4, R16
	SUB R12, R16, R16
	ADD R11<<2, R25, R9
	ADD R12, R9, R9
	MOVWU (R9), R14
	MOVW R14, (R6)(R7)
	ADD R16, R7, R7
	ADD R15<<2, R25, R9
	MOVWU (R9), R11
	MOVW R11, (R6)(R7)
	ADD $4, R7, R7
	B i_write_low
i_top:
	UMULH R24, R10, R14
	LSR $26, R14, R16
	MSUB R23, R10, R16, R10
	CMP $1000, R16
	CSET LO, R12
	CMP $100, R16
	CINC LO, R12, R12
	CMP $10, R16
	CINC LO, R12, R12
	MOVD $4, R17
	SUB R12, R17, R17
	ADD R16<<2, R25, R9
	ADD R12, R9, R9
	MOVWU (R9), R14
	MOVW R14, (R6)(R7)
	ADD R17, R7, R7
	MUL R10, R22, R11
	LSR $40, R11, R11
	MSUB R26, R10, R11, R14
	ADD R11<<2, R25, R9
	MOVWU (R9), R12
	ADD R14<<2, R25, R9
	MOVWU (R9), R14
	ORR R14<<32, R12, R12
	MOVD R12, (R6)(R7)
	ADD $8, R7, R7
i_write_low:
	MUL R13, R22, R11
	LSR $40, R11, R11
	MSUB R26, R13, R11, R14
	ADD R11<<2, R25, R9
	MOVWU (R9), R12
	ADD R14<<2, R25, R9
	MOVWU (R9), R14
	ORR R14<<32, R12, R12
	MOVD R12, (R6)(R7)
	ADD $8, R7, R7
	MOVD R7, 8(R0)
	RET
i_fallback:
	B ·appendInt64Fallback(SB)

// func appendUint64ARM(b *Builder, v uint64)
TEXT ·appendUint64ARM(SB), NOSPLIT, $0-16
	MOVD b+0(FP), R0
	MOVD v+8(FP), R1
	MOVD 72(R0), R2
	CBNZ R2, u_fallback
	MOVD 8(R0), R3
	MOVD 16(R0), R4
	SUB R3, R4, R5
	CMP $24, R5
	BLT u_fallback
	MOVD (R0), R6
	MOVD R1, R8
	MOVD R3, R7
	// Common write of decimal u (R8) at base R6 + p R7.
	CMP $100, R8
	BHS u_ge100
	MOVD $·numberTableBases(SB), R9
	MOVD (R9), R9
	MOVHU (R9)(R8<<1), R11
	MOVH R11, (R6)(R7)
	CMP $10, R8
	CINC HS, R7, R7
	ADD $1, R7, R7
	MOVD R7, 8(R0)
	RET
u_ge100:
	MOVD $·numberTableBases(SB), R25
	MOVD 8(R25), R25
	CMP $100000000, R8
	BHS u_big
	CMP $10000, R8
	BHS u_small_five8
	CMP $1000, R8
	CSET LO, R12
	CMP $100, R8
	CINC LO, R12, R12
	CMP $10, R8
	CINC LO, R12, R12
	MOVD $4, R16
	SUB R12, R16, R16
	ADD R8<<2, R25, R9
	ADD R12, R9, R9
	MOVWU (R9), R14
	MOVW R14, (R6)(R7)
	ADD R16, R7, R7
	MOVD R7, 8(R0)
	RET
u_small_five8:
	MOVD $109951163, R22
	MOVD $10000, R26
	MUL R8, R22, R11
	LSR $40, R11, R11
	MSUB R26, R8, R11, R15
	CMP $1000, R11
	CSET LO, R12
	CMP $100, R11
	CINC LO, R12, R12
	CMP $10, R11
	CINC LO, R12, R12
	MOVD $4, R16
	SUB R12, R16, R16
	ADD R11<<2, R25, R9
	ADD R12, R9, R9
	MOVWU (R9), R14
	MOVW R14, (R6)(R7)
	ADD R16, R7, R7
	ADD R15<<2, R25, R9
	MOVWU (R9), R11
	MOVW R11, (R6)(R7)
	ADD $4, R7, R7
	MOVD R7, 8(R0)
	RET
u_big:
	// Preload the constants used by 9-20 digit paths.
	MOVD $·intFormatConsts(SB), R9
	LDP (R9), (R24, R23)
	LDP 16(R9), (R22, R26)
	UMULH R24, R8, R10
	LSR $26, R10, R10
	MSUB R23, R8, R10, R13
	CMP R23, R10
	BHS u_top
	CMP R26, R10
	BHS u_big_five8
	CMP $1000, R10
	CSET LO, R12
	CMP $100, R10
	CINC LO, R12, R12
	CMP $10, R10
	CINC LO, R12, R12
	MOVD $4, R16
	SUB R12, R16, R16
	ADD R10<<2, R25, R9
	ADD R12, R9, R9
	MOVWU (R9), R14
	MOVW R14, (R6)(R7)
	ADD R16, R7, R7
	B u_write_low
u_big_five8:
	MUL R10, R22, R11
	LSR $40, R11, R11
	MSUB R26, R10, R11, R15
	CMP $1000, R11
	CSET LO, R12
	CMP $100, R11
	CINC LO, R12, R12
	CMP $10, R11
	CINC LO, R12, R12
	MOVD $4, R16
	SUB R12, R16, R16
	ADD R11<<2, R25, R9
	ADD R12, R9, R9
	MOVWU (R9), R14
	MOVW R14, (R6)(R7)
	ADD R16, R7, R7
	ADD R15<<2, R25, R9
	MOVWU (R9), R11
	MOVW R11, (R6)(R7)
	ADD $4, R7, R7
	B u_write_low
u_top:
	UMULH R24, R10, R14
	LSR $26, R14, R16
	MSUB R23, R10, R16, R10
	CMP $1000, R16
	CSET LO, R12
	CMP $100, R16
	CINC LO, R12, R12
	CMP $10, R16
	CINC LO, R12, R12
	MOVD $4, R17
	SUB R12, R17, R17
	ADD R16<<2, R25, R9
	ADD R12, R9, R9
	MOVWU (R9), R14
	MOVW R14, (R6)(R7)
	ADD R17, R7, R7
	MUL R10, R22, R11
	LSR $40, R11, R11
	MSUB R26, R10, R11, R14
	ADD R11<<2, R25, R9
	MOVWU (R9), R12
	ADD R14<<2, R25, R9
	MOVWU (R9), R14
	ORR R14<<32, R12, R12
	MOVD R12, (R6)(R7)
	ADD $8, R7, R7
u_write_low:
	MUL R13, R22, R11
	LSR $40, R11, R11
	MSUB R26, R13, R11, R14
	ADD R11<<2, R25, R9
	MOVWU (R9), R12
	ADD R14<<2, R25, R9
	MOVWU (R9), R14
	ORR R14<<32, R12, R12
	MOVD R12, (R6)(R7)
	ADD $8, R7, R7
	MOVD R7, 8(R0)
	RET
u_fallback:
	B ·appendUint64Fallback(SB)

DATA ·intFormatConsts+0(SB)/8, $0xabcc77118461cefd
DATA ·intFormatConsts+8(SB)/8, $100000000
DATA ·intFormatConsts+16(SB)/8, $109951163
DATA ·intFormatConsts+24(SB)/8, $10000
GLOBL ·intFormatConsts(SB), RODATA|NOPTR, $32
