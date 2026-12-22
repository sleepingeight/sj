#include "textflag.h"

// decodeSimpleEscapesARM decodes JSON simple one-byte escapes from
// the raw token body src[0:rawLen] into dst, which must have at
// least rawLen bytes of capacity. Chunks without backslashes copy
// 16 bytes directly; chunks with backslashes are compacted by
// dropping the backslash bytes with the minify VTBL tables (two
// 8-byte halves), then each escaped character is translated through
// simpleEscapeTable at its compacted position. A backslash in the
// last byte of a 16-byte chunk (the escaped character sits in the
// next chunk) or a trailing partial chunk uses the scalar loop.
// Returns (decodedLen, ok); ok is 0 when a \u escape or an unknown
// escape is found, in which case the caller decodes from scratch
// with the Go unescaper.
//
// func decodeSimpleEscapesARM(src *byte, rawLen uintptr, dst *byte) (decodedLen uintptr, ok uintptr)
TEXT ·decodeSimpleEscapesARM(SB), NOSPLIT, $0-40
	MOVD src+0(FP), R0
	MOVD rawLen+8(FP), R1
	MOVD dst+16(FP), R2
	MOVD R2, R8
	MOVD $·simpleEscapeTable(SB), R3
	MOVD $·popcount8(SB), R9
	MOVD $·minifyCompactTable(SB), R13
	VMOVI $92, V0.B16
	VMOVI $8, V13.B16
	MOVD $·escBitWeights16(SB), R4
	VLD1 (R4), [V12.B16]
	CBZ R1, escDone

escChunkLoop:
	CMP $16, R1
	BLO escTail
	VLD1 (R0), [V10.B16]
	VCMEQ V0.B16, V10.B16, V11.B16
	VAND V12.B16, V11.B16, V11.B16
	VADDP V11.B16, V11.B16, V11.B16
	VADDP V11.B16, V11.B16, V11.B16
	VADDP V11.B16, V11.B16, V11.B16
	VMOV V11.H[0], R4
	CBZ R4, escPlainChunk

	// Backslash at byte 15 escapes the first byte of the next chunk:
	// handle this chunk with the scalar loop.
	AND $0x8000, R4, R5
	CBNZ R5, escScalarChunk

	// Compute actual escape backslashes E (alternating within
	// backslash runs, same bit trick as the C++ json_escape_scanner;
	// incoming escape carry is 0 inside a string body).
	// E = ((((M<<1)|odd) - M) ^ odd) & M.
	MOVD R4, R5             // potential = M
	LSL $1, R5, R6          // maybe = M<<1
	MOVD $0xaaaaaaaaaaaaaaaa, R7
	ORR R7, R6, R6
	SUB R5, R6, R6          // ((maybe|odd) - potential)
	EOR R7, R6, R6          // escapeAndTerminalCode
	AND R6, R5, R5          // E = e & M
	AND $0xffff, R5, R5

	// Compact both 8-byte halves with minifyCompactTable[E], which
	// keeps the bytes whose drop-mask bit is zero.
	AND $0xff, R5, R6       // E_lo
	LSR $8, R5, R10         // E_hi
	ADD R6<<3, R13, R12
	VLD1 (R12), [V6.B8]
	VTBL V6.B16, [V10.B16], V7.B16
	MOVD R2, R16            // dstBase
	VST1 [V7.B8], (R2)
	ADD R10<<3, R13, R12
	VLD1 (R12), [V8.B8]
	VADD V13.B16, V8.B16, V8.B16
	VTBL V8.B16, [V10.B16], V9.B16
	MOVBU (R9)(R6), R7      // popcount E_lo
	MOVD $8, R14
	SUB R7, R14, R7         // count_lo = 8 - popcount
	ADD R2, R7, R12
	VST1 [V9.B8], (R12)
	MOVBU (R9)(R10), R11    // popcount E_hi
	MOVD $8, R14
	SUB R11, R14, R10       // count_hi

	// Translate the escaped characters. For each set bit p of E the
	// escaped character is src[p+1]; after compaction its output
	// index is (p+1) - pc where pc counts E bits up to p.
	MOVD $0, R17
escTransLoop:
	CBZ R5, escTransDone
	RBIT R5, R12
	CLZ R12, R12            // p
	SUB $1, R5, R4
	AND R4, R5, R5          // clear bit p
	ADD $1, R17, R17        // pc
	ADD $1, R12, R14        // p+1
	ADD R0, R14, R15
	MOVBU (R15), R15
	MOVBU (R3)(R15), R15
	CBZ R15, escFail
	SUB R17, R14, R14       // p+1-pc
	ADD R16, R14, R4
	MOVB R15, (R4)
	B escTransLoop
escTransDone:
	ADD R7, R10, R14        // count_lo + count_hi
	ADD R14, R2, R2
	ADD $16, R0, R0
	SUB $16, R1, R1
	B escChunkLoop

escPlainChunk:
	VST1 [V10.B16], (R2)
	ADD $16, R0, R0
	ADD $16, R2, R2
	SUB $16, R1, R1
	B escChunkLoop

escScalarChunk:
	MOVD $16, R7
	B escDirtyLoop

escDirtyLoop:
	CBZ R7, escChunkLoop
	MOVBU (R0), R4
	ADD $1, R0, R0
	SUB $1, R1, R1
	SUB $1, R7, R7
	CMP $92, R4
	BEQ escDirtyEscape
	MOVB R4, (R2)
	ADD $1, R2, R2
	B escDirtyLoop

escDirtyEscape:
	CBZ R1, escFail
	MOVBU (R0), R4
	ADD $1, R0, R0
	SUB $1, R1, R1
	MOVD $0, R6
	CMP R6, R7
	BEQ escDirtyEscNoDec
	SUB $1, R7, R7
escDirtyEscNoDec:
	MOVBU (R3)(R4), R5
	CBZ R5, escFail
	MOVB R5, (R2)
	ADD $1, R2, R2
	B escDirtyLoop

escTail:
	CBZ R1, escDone
	MOVBU (R0), R4
	ADD $1, R0, R0
	SUB $1, R1, R1
	CMP $92, R4
	BEQ escTailEscape
	MOVB R4, (R2)
	ADD $1, R2, R2
	B escTail

escTailEscape:
	CBZ R1, escFail
	MOVBU (R0), R4
	ADD $1, R0, R0
	SUB $1, R1, R1
	MOVBU (R3)(R4), R5
	CBZ R5, escFail
	MOVB R5, (R2)
	ADD $1, R2, R2
	B escTail

escDone:
	SUB R8, R2, R2
	MOVD R2, decodedLen+24(FP)
	MOVD $1, R6
	MOVD R6, ok+32(FP)
	RET

escFail:
	MOVD $0, R6
	MOVD R6, decodedLen+24(FP)
	MOVD R6, ok+32(FP)
	RET

DATA ·escBitWeights16+0(SB)/8, $0x8040201008040201
DATA ·escBitWeights16+8(SB)/8, $0x8040201008040201
GLOBL ·escBitWeights16(SB), RODATA|NOPTR, $16

// minifyCompactTable[drop] lists the ascending byte offsets of the zero
// bits of the 8-bit drop mask, padded with zeros. It matches
// simdjson's thintable_epi8.
DATA ·minifyCompactTable+0(SB)/8, $0x0706050403020100
DATA ·minifyCompactTable+8(SB)/8, $0x0007060504030201
DATA ·minifyCompactTable+16(SB)/8, $0x0007060504030200
DATA ·minifyCompactTable+24(SB)/8, $0x0000070605040302
DATA ·minifyCompactTable+32(SB)/8, $0x0007060504030100
DATA ·minifyCompactTable+40(SB)/8, $0x0000070605040301
DATA ·minifyCompactTable+48(SB)/8, $0x0000070605040300
DATA ·minifyCompactTable+56(SB)/8, $0x0000000706050403
DATA ·minifyCompactTable+64(SB)/8, $0x0007060504020100
DATA ·minifyCompactTable+72(SB)/8, $0x0000070605040201
DATA ·minifyCompactTable+80(SB)/8, $0x0000070605040200
DATA ·minifyCompactTable+88(SB)/8, $0x0000000706050402
DATA ·minifyCompactTable+96(SB)/8, $0x0000070605040100
DATA ·minifyCompactTable+104(SB)/8, $0x0000000706050401
DATA ·minifyCompactTable+112(SB)/8, $0x0000000706050400
DATA ·minifyCompactTable+120(SB)/8, $0x0000000007060504
DATA ·minifyCompactTable+128(SB)/8, $0x0007060503020100
DATA ·minifyCompactTable+136(SB)/8, $0x0000070605030201
DATA ·minifyCompactTable+144(SB)/8, $0x0000070605030200
DATA ·minifyCompactTable+152(SB)/8, $0x0000000706050302
DATA ·minifyCompactTable+160(SB)/8, $0x0000070605030100
DATA ·minifyCompactTable+168(SB)/8, $0x0000000706050301
DATA ·minifyCompactTable+176(SB)/8, $0x0000000706050300
DATA ·minifyCompactTable+184(SB)/8, $0x0000000007060503
DATA ·minifyCompactTable+192(SB)/8, $0x0000070605020100
DATA ·minifyCompactTable+200(SB)/8, $0x0000000706050201
DATA ·minifyCompactTable+208(SB)/8, $0x0000000706050200
DATA ·minifyCompactTable+216(SB)/8, $0x0000000007060502
DATA ·minifyCompactTable+224(SB)/8, $0x0000000706050100
DATA ·minifyCompactTable+232(SB)/8, $0x0000000007060501
DATA ·minifyCompactTable+240(SB)/8, $0x0000000007060500
DATA ·minifyCompactTable+248(SB)/8, $0x0000000000070605
DATA ·minifyCompactTable+256(SB)/8, $0x0007060403020100
DATA ·minifyCompactTable+264(SB)/8, $0x0000070604030201
DATA ·minifyCompactTable+272(SB)/8, $0x0000070604030200
DATA ·minifyCompactTable+280(SB)/8, $0x0000000706040302
DATA ·minifyCompactTable+288(SB)/8, $0x0000070604030100
DATA ·minifyCompactTable+296(SB)/8, $0x0000000706040301
DATA ·minifyCompactTable+304(SB)/8, $0x0000000706040300
DATA ·minifyCompactTable+312(SB)/8, $0x0000000007060403
DATA ·minifyCompactTable+320(SB)/8, $0x0000070604020100
DATA ·minifyCompactTable+328(SB)/8, $0x0000000706040201
DATA ·minifyCompactTable+336(SB)/8, $0x0000000706040200
DATA ·minifyCompactTable+344(SB)/8, $0x0000000007060402
DATA ·minifyCompactTable+352(SB)/8, $0x0000000706040100
DATA ·minifyCompactTable+360(SB)/8, $0x0000000007060401
DATA ·minifyCompactTable+368(SB)/8, $0x0000000007060400
DATA ·minifyCompactTable+376(SB)/8, $0x0000000000070604
DATA ·minifyCompactTable+384(SB)/8, $0x0000070603020100
DATA ·minifyCompactTable+392(SB)/8, $0x0000000706030201
DATA ·minifyCompactTable+400(SB)/8, $0x0000000706030200
DATA ·minifyCompactTable+408(SB)/8, $0x0000000007060302
DATA ·minifyCompactTable+416(SB)/8, $0x0000000706030100
DATA ·minifyCompactTable+424(SB)/8, $0x0000000007060301
DATA ·minifyCompactTable+432(SB)/8, $0x0000000007060300
DATA ·minifyCompactTable+440(SB)/8, $0x0000000000070603
DATA ·minifyCompactTable+448(SB)/8, $0x0000000706020100
DATA ·minifyCompactTable+456(SB)/8, $0x0000000007060201
DATA ·minifyCompactTable+464(SB)/8, $0x0000000007060200
DATA ·minifyCompactTable+472(SB)/8, $0x0000000000070602
DATA ·minifyCompactTable+480(SB)/8, $0x0000000007060100
DATA ·minifyCompactTable+488(SB)/8, $0x0000000000070601
DATA ·minifyCompactTable+496(SB)/8, $0x0000000000070600
DATA ·minifyCompactTable+504(SB)/8, $0x0000000000000706
DATA ·minifyCompactTable+512(SB)/8, $0x0007050403020100
DATA ·minifyCompactTable+520(SB)/8, $0x0000070504030201
DATA ·minifyCompactTable+528(SB)/8, $0x0000070504030200
DATA ·minifyCompactTable+536(SB)/8, $0x0000000705040302
DATA ·minifyCompactTable+544(SB)/8, $0x0000070504030100
DATA ·minifyCompactTable+552(SB)/8, $0x0000000705040301
DATA ·minifyCompactTable+560(SB)/8, $0x0000000705040300
DATA ·minifyCompactTable+568(SB)/8, $0x0000000007050403
DATA ·minifyCompactTable+576(SB)/8, $0x0000070504020100
DATA ·minifyCompactTable+584(SB)/8, $0x0000000705040201
DATA ·minifyCompactTable+592(SB)/8, $0x0000000705040200
DATA ·minifyCompactTable+600(SB)/8, $0x0000000007050402
DATA ·minifyCompactTable+608(SB)/8, $0x0000000705040100
DATA ·minifyCompactTable+616(SB)/8, $0x0000000007050401
DATA ·minifyCompactTable+624(SB)/8, $0x0000000007050400
DATA ·minifyCompactTable+632(SB)/8, $0x0000000000070504
DATA ·minifyCompactTable+640(SB)/8, $0x0000070503020100
DATA ·minifyCompactTable+648(SB)/8, $0x0000000705030201
DATA ·minifyCompactTable+656(SB)/8, $0x0000000705030200
DATA ·minifyCompactTable+664(SB)/8, $0x0000000007050302
DATA ·minifyCompactTable+672(SB)/8, $0x0000000705030100
DATA ·minifyCompactTable+680(SB)/8, $0x0000000007050301
DATA ·minifyCompactTable+688(SB)/8, $0x0000000007050300
DATA ·minifyCompactTable+696(SB)/8, $0x0000000000070503
DATA ·minifyCompactTable+704(SB)/8, $0x0000000705020100
DATA ·minifyCompactTable+712(SB)/8, $0x0000000007050201
DATA ·minifyCompactTable+720(SB)/8, $0x0000000007050200
DATA ·minifyCompactTable+728(SB)/8, $0x0000000000070502
DATA ·minifyCompactTable+736(SB)/8, $0x0000000007050100
DATA ·minifyCompactTable+744(SB)/8, $0x0000000000070501
DATA ·minifyCompactTable+752(SB)/8, $0x0000000000070500
DATA ·minifyCompactTable+760(SB)/8, $0x0000000000000705
DATA ·minifyCompactTable+768(SB)/8, $0x0000070403020100
DATA ·minifyCompactTable+776(SB)/8, $0x0000000704030201
DATA ·minifyCompactTable+784(SB)/8, $0x0000000704030200
DATA ·minifyCompactTable+792(SB)/8, $0x0000000007040302
DATA ·minifyCompactTable+800(SB)/8, $0x0000000704030100
DATA ·minifyCompactTable+808(SB)/8, $0x0000000007040301
DATA ·minifyCompactTable+816(SB)/8, $0x0000000007040300
DATA ·minifyCompactTable+824(SB)/8, $0x0000000000070403
DATA ·minifyCompactTable+832(SB)/8, $0x0000000704020100
DATA ·minifyCompactTable+840(SB)/8, $0x0000000007040201
DATA ·minifyCompactTable+848(SB)/8, $0x0000000007040200
DATA ·minifyCompactTable+856(SB)/8, $0x0000000000070402
DATA ·minifyCompactTable+864(SB)/8, $0x0000000007040100
DATA ·minifyCompactTable+872(SB)/8, $0x0000000000070401
DATA ·minifyCompactTable+880(SB)/8, $0x0000000000070400
DATA ·minifyCompactTable+888(SB)/8, $0x0000000000000704
DATA ·minifyCompactTable+896(SB)/8, $0x0000000703020100
DATA ·minifyCompactTable+904(SB)/8, $0x0000000007030201
DATA ·minifyCompactTable+912(SB)/8, $0x0000000007030200
DATA ·minifyCompactTable+920(SB)/8, $0x0000000000070302
DATA ·minifyCompactTable+928(SB)/8, $0x0000000007030100
DATA ·minifyCompactTable+936(SB)/8, $0x0000000000070301
DATA ·minifyCompactTable+944(SB)/8, $0x0000000000070300
DATA ·minifyCompactTable+952(SB)/8, $0x0000000000000703
DATA ·minifyCompactTable+960(SB)/8, $0x0000000007020100
DATA ·minifyCompactTable+968(SB)/8, $0x0000000000070201
DATA ·minifyCompactTable+976(SB)/8, $0x0000000000070200
DATA ·minifyCompactTable+984(SB)/8, $0x0000000000000702
DATA ·minifyCompactTable+992(SB)/8, $0x0000000000070100
DATA ·minifyCompactTable+1000(SB)/8, $0x0000000000000701
DATA ·minifyCompactTable+1008(SB)/8, $0x0000000000000700
DATA ·minifyCompactTable+1016(SB)/8, $0x0000000000000007
DATA ·minifyCompactTable+1024(SB)/8, $0x0006050403020100
DATA ·minifyCompactTable+1032(SB)/8, $0x0000060504030201
DATA ·minifyCompactTable+1040(SB)/8, $0x0000060504030200
DATA ·minifyCompactTable+1048(SB)/8, $0x0000000605040302
DATA ·minifyCompactTable+1056(SB)/8, $0x0000060504030100
DATA ·minifyCompactTable+1064(SB)/8, $0x0000000605040301
DATA ·minifyCompactTable+1072(SB)/8, $0x0000000605040300
DATA ·minifyCompactTable+1080(SB)/8, $0x0000000006050403
DATA ·minifyCompactTable+1088(SB)/8, $0x0000060504020100
DATA ·minifyCompactTable+1096(SB)/8, $0x0000000605040201
DATA ·minifyCompactTable+1104(SB)/8, $0x0000000605040200
DATA ·minifyCompactTable+1112(SB)/8, $0x0000000006050402
DATA ·minifyCompactTable+1120(SB)/8, $0x0000000605040100
DATA ·minifyCompactTable+1128(SB)/8, $0x0000000006050401
DATA ·minifyCompactTable+1136(SB)/8, $0x0000000006050400
DATA ·minifyCompactTable+1144(SB)/8, $0x0000000000060504
DATA ·minifyCompactTable+1152(SB)/8, $0x0000060503020100
DATA ·minifyCompactTable+1160(SB)/8, $0x0000000605030201
DATA ·minifyCompactTable+1168(SB)/8, $0x0000000605030200
DATA ·minifyCompactTable+1176(SB)/8, $0x0000000006050302
DATA ·minifyCompactTable+1184(SB)/8, $0x0000000605030100
DATA ·minifyCompactTable+1192(SB)/8, $0x0000000006050301
DATA ·minifyCompactTable+1200(SB)/8, $0x0000000006050300
DATA ·minifyCompactTable+1208(SB)/8, $0x0000000000060503
DATA ·minifyCompactTable+1216(SB)/8, $0x0000000605020100
DATA ·minifyCompactTable+1224(SB)/8, $0x0000000006050201
DATA ·minifyCompactTable+1232(SB)/8, $0x0000000006050200
DATA ·minifyCompactTable+1240(SB)/8, $0x0000000000060502
DATA ·minifyCompactTable+1248(SB)/8, $0x0000000006050100
DATA ·minifyCompactTable+1256(SB)/8, $0x0000000000060501
DATA ·minifyCompactTable+1264(SB)/8, $0x0000000000060500
DATA ·minifyCompactTable+1272(SB)/8, $0x0000000000000605
DATA ·minifyCompactTable+1280(SB)/8, $0x0000060403020100
DATA ·minifyCompactTable+1288(SB)/8, $0x0000000604030201
DATA ·minifyCompactTable+1296(SB)/8, $0x0000000604030200
DATA ·minifyCompactTable+1304(SB)/8, $0x0000000006040302
DATA ·minifyCompactTable+1312(SB)/8, $0x0000000604030100
DATA ·minifyCompactTable+1320(SB)/8, $0x0000000006040301
DATA ·minifyCompactTable+1328(SB)/8, $0x0000000006040300
DATA ·minifyCompactTable+1336(SB)/8, $0x0000000000060403
DATA ·minifyCompactTable+1344(SB)/8, $0x0000000604020100
DATA ·minifyCompactTable+1352(SB)/8, $0x0000000006040201
DATA ·minifyCompactTable+1360(SB)/8, $0x0000000006040200
DATA ·minifyCompactTable+1368(SB)/8, $0x0000000000060402
DATA ·minifyCompactTable+1376(SB)/8, $0x0000000006040100
DATA ·minifyCompactTable+1384(SB)/8, $0x0000000000060401
DATA ·minifyCompactTable+1392(SB)/8, $0x0000000000060400
DATA ·minifyCompactTable+1400(SB)/8, $0x0000000000000604
DATA ·minifyCompactTable+1408(SB)/8, $0x0000000603020100
DATA ·minifyCompactTable+1416(SB)/8, $0x0000000006030201
DATA ·minifyCompactTable+1424(SB)/8, $0x0000000006030200
DATA ·minifyCompactTable+1432(SB)/8, $0x0000000000060302
DATA ·minifyCompactTable+1440(SB)/8, $0x0000000006030100
DATA ·minifyCompactTable+1448(SB)/8, $0x0000000000060301
DATA ·minifyCompactTable+1456(SB)/8, $0x0000000000060300
DATA ·minifyCompactTable+1464(SB)/8, $0x0000000000000603
DATA ·minifyCompactTable+1472(SB)/8, $0x0000000006020100
DATA ·minifyCompactTable+1480(SB)/8, $0x0000000000060201
DATA ·minifyCompactTable+1488(SB)/8, $0x0000000000060200
DATA ·minifyCompactTable+1496(SB)/8, $0x0000000000000602
DATA ·minifyCompactTable+1504(SB)/8, $0x0000000000060100
DATA ·minifyCompactTable+1512(SB)/8, $0x0000000000000601
DATA ·minifyCompactTable+1520(SB)/8, $0x0000000000000600
DATA ·minifyCompactTable+1528(SB)/8, $0x0000000000000006
DATA ·minifyCompactTable+1536(SB)/8, $0x0000050403020100
DATA ·minifyCompactTable+1544(SB)/8, $0x0000000504030201
DATA ·minifyCompactTable+1552(SB)/8, $0x0000000504030200
DATA ·minifyCompactTable+1560(SB)/8, $0x0000000005040302
DATA ·minifyCompactTable+1568(SB)/8, $0x0000000504030100
DATA ·minifyCompactTable+1576(SB)/8, $0x0000000005040301
DATA ·minifyCompactTable+1584(SB)/8, $0x0000000005040300
DATA ·minifyCompactTable+1592(SB)/8, $0x0000000000050403
DATA ·minifyCompactTable+1600(SB)/8, $0x0000000504020100
DATA ·minifyCompactTable+1608(SB)/8, $0x0000000005040201
DATA ·minifyCompactTable+1616(SB)/8, $0x0000000005040200
DATA ·minifyCompactTable+1624(SB)/8, $0x0000000000050402
DATA ·minifyCompactTable+1632(SB)/8, $0x0000000005040100
DATA ·minifyCompactTable+1640(SB)/8, $0x0000000000050401
DATA ·minifyCompactTable+1648(SB)/8, $0x0000000000050400
DATA ·minifyCompactTable+1656(SB)/8, $0x0000000000000504
DATA ·minifyCompactTable+1664(SB)/8, $0x0000000503020100
DATA ·minifyCompactTable+1672(SB)/8, $0x0000000005030201
DATA ·minifyCompactTable+1680(SB)/8, $0x0000000005030200
DATA ·minifyCompactTable+1688(SB)/8, $0x0000000000050302
DATA ·minifyCompactTable+1696(SB)/8, $0x0000000005030100
DATA ·minifyCompactTable+1704(SB)/8, $0x0000000000050301
DATA ·minifyCompactTable+1712(SB)/8, $0x0000000000050300
DATA ·minifyCompactTable+1720(SB)/8, $0x0000000000000503
DATA ·minifyCompactTable+1728(SB)/8, $0x0000000005020100
DATA ·minifyCompactTable+1736(SB)/8, $0x0000000000050201
DATA ·minifyCompactTable+1744(SB)/8, $0x0000000000050200
DATA ·minifyCompactTable+1752(SB)/8, $0x0000000000000502
DATA ·minifyCompactTable+1760(SB)/8, $0x0000000000050100
DATA ·minifyCompactTable+1768(SB)/8, $0x0000000000000501
DATA ·minifyCompactTable+1776(SB)/8, $0x0000000000000500
DATA ·minifyCompactTable+1784(SB)/8, $0x0000000000000005
DATA ·minifyCompactTable+1792(SB)/8, $0x0000000403020100
DATA ·minifyCompactTable+1800(SB)/8, $0x0000000004030201
DATA ·minifyCompactTable+1808(SB)/8, $0x0000000004030200
DATA ·minifyCompactTable+1816(SB)/8, $0x0000000000040302
DATA ·minifyCompactTable+1824(SB)/8, $0x0000000004030100
DATA ·minifyCompactTable+1832(SB)/8, $0x0000000000040301
DATA ·minifyCompactTable+1840(SB)/8, $0x0000000000040300
DATA ·minifyCompactTable+1848(SB)/8, $0x0000000000000403
DATA ·minifyCompactTable+1856(SB)/8, $0x0000000004020100
DATA ·minifyCompactTable+1864(SB)/8, $0x0000000000040201
DATA ·minifyCompactTable+1872(SB)/8, $0x0000000000040200
DATA ·minifyCompactTable+1880(SB)/8, $0x0000000000000402
DATA ·minifyCompactTable+1888(SB)/8, $0x0000000000040100
DATA ·minifyCompactTable+1896(SB)/8, $0x0000000000000401
DATA ·minifyCompactTable+1904(SB)/8, $0x0000000000000400
DATA ·minifyCompactTable+1912(SB)/8, $0x0000000000000004
DATA ·minifyCompactTable+1920(SB)/8, $0x0000000003020100
DATA ·minifyCompactTable+1928(SB)/8, $0x0000000000030201
DATA ·minifyCompactTable+1936(SB)/8, $0x0000000000030200
DATA ·minifyCompactTable+1944(SB)/8, $0x0000000000000302
DATA ·minifyCompactTable+1952(SB)/8, $0x0000000000030100
DATA ·minifyCompactTable+1960(SB)/8, $0x0000000000000301
DATA ·minifyCompactTable+1968(SB)/8, $0x0000000000000300
DATA ·minifyCompactTable+1976(SB)/8, $0x0000000000000003
DATA ·minifyCompactTable+1984(SB)/8, $0x0000000000020100
DATA ·minifyCompactTable+1992(SB)/8, $0x0000000000000201
DATA ·minifyCompactTable+2000(SB)/8, $0x0000000000000200
DATA ·minifyCompactTable+2008(SB)/8, $0x0000000000000002
DATA ·minifyCompactTable+2016(SB)/8, $0x0000000000000100
DATA ·minifyCompactTable+2024(SB)/8, $0x0000000000000001
DATA ·minifyCompactTable+2032(SB)/8, $0x0000000000000000
DATA ·minifyCompactTable+2040(SB)/8, $0x0000000000000000
GLOBL ·minifyCompactTable(SB), RODATA|NOPTR, $2048
