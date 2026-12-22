#include "textflag.h"

// minifyCompress64 packs the bytes of src[0:64] whose corresponding bit
// in drop is zero into dst in order, using NEON table lookups. It is the
// ARM64 compress kernel used by minify, following the C++ simdjson
// compress_halves design: each 16-byte chunk is pruned twice, once for
// the low 8-byte mask and once for the high 8-byte mask, and the two
// 8-byte results are stored at their prefix-sum offsets. Every store
// starts at an offset no larger than its input byte offset, so the 64
// stores fit inside the 64-byte output budget of the block.
//
//	func minifyCompress64(dst []byte, src []byte, drop uint64) uintptr
TEXT ·minifyCompress64ARM(SB), NOSPLIT, $0-64
	MOVD dst+0(FP), R1
	MOVD src+24(FP), R0
	MOVD drop+48(FP), R2

	// Load the 64-byte block as four 16-byte vectors.
	VLD1.P (R0), [V0.B16]
	VLD1.P (R0), [V1.B16]
	VLD1.P (R0), [V2.B16]
	VLD1.P (R0), [V3.B16]

	// Count kept bytes in each 8-byte group. V4.D[1] is ignored.
	MVN R2, R3
	VDUP R3, V4.D2
	VCNT V4.B8, V4.B8
	VMOV V4.D[0], R4
	// Prefix sums of the eight group counts fit in one byte each.
	MOVD $0x0101010101010101, R5
	MUL R4, R5, R4

	MOVD $·minifyCompactTable(SB), R13
	VMOVI $8, V15.B16

	// Chunk 0, low half: output offset 0.
	AND $0xff, R2, R12
	ADD R12<<3, R13, R12
	LSR $8, R2, R2
	VLD1 (R12), [V6.B8]
	VTBL V6.B16, [V0.B16], V7.B16
	VST1 [V7.B8], (R1)

	// Chunk 0, high half: output offset byte 0.
	AND $0xff, R2, R12
	ADD R12<<3, R13, R12
	LSR $8, R2, R2
	VLD1 (R12), [V8.B8]
	VADD V15.B16, V8.B16, V8.B16
	VTBL V8.B16, [V0.B16], V9.B16
	AND $0xff, R4, R6
	ADD R1, R6, R6
	VST1 [V9.B8], (R6)

	// Chunk 1, low half: output offset byte 1.
	AND $0xff, R2, R12
	ADD R12<<3, R13, R12
	LSR $8, R2, R2
	VLD1 (R12), [V6.B8]
	VTBL V6.B16, [V1.B16], V7.B16
	LSR $8, R4, R6
	AND $0xff, R6, R6
	ADD R1, R6, R6
	VST1 [V7.B8], (R6)

	// Chunk 1, high half: output offset byte 2.
	AND $0xff, R2, R12
	ADD R12<<3, R13, R12
	LSR $8, R2, R2
	VLD1 (R12), [V8.B8]
	VADD V15.B16, V8.B16, V8.B16
	VTBL V8.B16, [V1.B16], V9.B16
	LSR $16, R4, R6
	AND $0xff, R6, R6
	ADD R1, R6, R6
	VST1 [V9.B8], (R6)

	// Chunk 2, low half: output offset byte 3.
	AND $0xff, R2, R12
	ADD R12<<3, R13, R12
	LSR $8, R2, R2
	VLD1 (R12), [V6.B8]
	VTBL V6.B16, [V2.B16], V7.B16
	LSR $24, R4, R6
	AND $0xff, R6, R6
	ADD R1, R6, R6
	VST1 [V7.B8], (R6)

	// Chunk 2, high half: output offset byte 4.
	AND $0xff, R2, R12
	ADD R12<<3, R13, R12
	LSR $8, R2, R2
	VLD1 (R12), [V8.B8]
	VADD V15.B16, V8.B16, V8.B16
	VTBL V8.B16, [V2.B16], V9.B16
	LSR $32, R4, R6
	AND $0xff, R6, R6
	ADD R1, R6, R6
	VST1 [V9.B8], (R6)

	// Chunk 3, low half: output offset byte 5.
	AND $0xff, R2, R12
	ADD R12<<3, R13, R12
	LSR $8, R2, R2
	VLD1 (R12), [V6.B8]
	VTBL V6.B16, [V3.B16], V7.B16
	LSR $40, R4, R6
	AND $0xff, R6, R6
	ADD R1, R6, R6
	VST1 [V7.B8], (R6)

	// Chunk 3, high half: output offset byte 6.
	AND $0xff, R2, R12
	ADD R12<<3, R13, R12
	VLD1 (R12), [V8.B8]
	VADD V15.B16, V8.B16, V8.B16
	VTBL V8.B16, [V3.B16], V9.B16
	LSR $48, R4, R6
	AND $0xff, R6, R6
	ADD R1, R6, R6
	VST1 [V9.B8], (R6)

	// Total kept bytes are byte 7 of the prefix sums.
	LSR $56, R4, R6
	MOVD R6, ret+56(FP)
	RET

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

// minifyBlocks64 minifies complete 64-byte blocks at src
// into dst. State bit 0 is inString, bit 1 is the incoming escaped
// carry; newState uses the same layout. Only quotes, backslashes and
// whitespace are classified. The caller guarantees dst has at least
// blocks*64 bytes of capacity past dst and that writes never pass
// the corresponding source block end.
//
//	func minifyBlocks64(src *byte, dst *byte, blocks uintptr, state uintptr) (written uintptr, newState uintptr)
TEXT ·minifyBlocks64(SB), NOSPLIT, $0-48
	MOVD src+0(FP), R0
	MOVD dst+8(FP), R1
	MOVD blocks+16(FP), R2
	MOVD state+24(FP), R10
	MOVD $0, R11
	AND $1, R10, R13
	NEG R13, R13
	LSR $1, R10, R14
	AND $1, R14, R16
	MOVD $·bitWeights(SB), R3
	VLD1 (R3), [V14.B16]
	MOVD $·wsTable(SB), R3
	VLD1 (R3), [V13.B16]
	MOVD $·minifyCompactTable(SB), R15
	VMOVI $34, V0.B16
	VMOVI $92, V1.B16
	VMOVI $32, V2.B16
	VMOVI $8, V16.B16
	CBZ R2, minReturn

minBlock:
	VLD1.P (R0), [V28.B16]
	VLD1.P (R0), [V29.B16]
	VLD1.P (R0), [V30.B16]
	VLD1.P (R0), [V31.B16]
	// Quotes -> R5. Most JSON blocks contain a quote, so pack directly
	// instead of gating the mask reduction behind a zero test.
	VCMEQ V0.B16, V28.B16, V17.B16
	VCMEQ V0.B16, V29.B16, V18.B16
	VCMEQ V0.B16, V30.B16, V19.B16
	VCMEQ V0.B16, V31.B16, V20.B16
	VAND V14.B16, V17.B16, V17.B16
	VAND V14.B16, V18.B16, V18.B16
	VAND V14.B16, V19.B16, V19.B16
	VAND V14.B16, V20.B16, V20.B16
	VADDP V18.B16, V17.B16, V21.B16
	VADDP V20.B16, V19.B16, V22.B16
	VADDP V22.B16, V21.B16, V21.B16
	VADDP V21.B16, V21.B16, V21.B16
	VMOV V21.D[0], R5
	// Backslashes -> R6. Most blocks contain none: gate the
	// AND/ADDP packing behind a vector zero test.
	VCMEQ V1.B16, V28.B16, V17.B16
	VCMEQ V1.B16, V29.B16, V18.B16
	VCMEQ V1.B16, V30.B16, V19.B16
	VCMEQ V1.B16, V31.B16, V20.B16
	VORR V17.B16, V19.B16, V21.B16
	VORR V18.B16, V20.B16, V22.B16
	VORR V22.B16, V21.B16, V21.B16
	VADDV V21.B16, V22
	VMOV V22.D[0], R12
	CBZ R12, minBsZero
	VAND V14.B16, V17.B16, V17.B16
	VAND V14.B16, V18.B16, V18.B16
	VAND V14.B16, V19.B16, V19.B16
	VAND V14.B16, V20.B16, V20.B16
	VADDP V18.B16, V17.B16, V21.B16
	VADDP V20.B16, V19.B16, V22.B16
	VADDP V22.B16, V21.B16, V21.B16
	VADDP V21.B16, V21.B16, V21.B16
	VMOV V21.D[0], R6
	B minBsDone
minBsZero:
	MOVD $0, R6
minBsDone:
	// Escape masks (branchless, as in scanCleanBlocks64ARM).
	CBNZ R6, minEscapes
	MOVD $0, R24
	CBZ R16, minQuoteCheck
	MOVD $-2, R20
	AND R20, R5, R5
	B minQuoteCheck
minEscapes:
	MOVD R6, R20
	MVN R16, R27
	AND R27, R20, R20
	LSL $1, R20, R22
	MOVD $0xaaaaaaaaaaaaaaaa, R21
	ORR R21, R22, R22
	SUB R20, R22, R22
	EOR R21, R22, R22
	ORR R6, R16, R23
	EOR R22, R23, R23
	AND R22, R6, R24
	LSR $63, R24, R24
	MVN R23, R20
	AND R5, R20, R5
minQuoteCheck:
	CBZ R5, minNoQuotes
	EOR R5<<1, R5, R20
	EOR R20<<2, R20, R20
	EOR R20<<4, R20, R20
	EOR R20<<8, R20, R20
	EOR R20<<16, R20, R20
	EOR R20<<32, R20, R20
	LSR $63, R20, R27
	EOR R5, R20
	EOR R13, R20
	NEG R27, R21
	EOR R21, R13, R13
	B minDrop
minNoQuotes:
	MOVD R13, R20
minDrop:
	MOVD R24, R16
	MVN R20, R21
	CBZ R21, minStoreAll
	// Whitespace -> R7 (only when some byte is outside a string).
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
	AND R7, R21, R21
	CBZ R21, minStoreAll
	MVN R21, R12
	CBZ R12, minNext
	// Compress bytes whose drop bit in R21 is zero, from V28-V31.
	MVN R21, R3
	VDUP R3, V4.D2
	VCNT V4.B8, V4.B8
	VMOV V4.D[0], R4
	MOVD $0x0101010101010101, R5
	MUL R4, R5, R4
	// Chunk 0, low half: output offset 0.
	UBFX $0, R21, $8, R12
	ADD R12<<3, R15, R12
	VLD1 (R12), [V6.B8]
	VTBL V6.B16, [V28.B16], V7.B16
	VST1 [V7.B8], (R1)
	// Chunk 0, high half.
	UBFX $8, R21, $8, R12
	ADD R12<<3, R15, R12
	VLD1 (R12), [V8.B8]
	VADD V16.B16, V8.B16, V8.B16
	VTBL V8.B16, [V28.B16], V9.B16
	AND $0xff, R4, R6
	ADD R1, R6, R6
	VST1 [V9.B8], (R6)
	// Chunk 1, low half.
	UBFX $16, R21, $8, R12
	ADD R12<<3, R15, R12
	VLD1 (R12), [V6.B8]
	VTBL V6.B16, [V29.B16], V7.B16
	UBFX $8, R4, $8, R6
	ADD R1, R6, R6
	VST1 [V7.B8], (R6)
	// Chunk 1, high half.
	UBFX $24, R21, $8, R12
	ADD R12<<3, R15, R12
	VLD1 (R12), [V8.B8]
	VADD V16.B16, V8.B16, V8.B16
	VTBL V8.B16, [V29.B16], V9.B16
	UBFX $16, R4, $8, R6
	ADD R1, R6, R6
	VST1 [V9.B8], (R6)
	// Chunk 2, low half.
	UBFX $32, R21, $8, R12
	ADD R12<<3, R15, R12
	VLD1 (R12), [V6.B8]
	VTBL V6.B16, [V30.B16], V7.B16
	UBFX $24, R4, $8, R6
	ADD R1, R6, R6
	VST1 [V7.B8], (R6)
	// Chunk 2, high half.
	UBFX $40, R21, $8, R12
	ADD R12<<3, R15, R12
	VLD1 (R12), [V8.B8]
	VADD V16.B16, V8.B16, V8.B16
	VTBL V8.B16, [V30.B16], V9.B16
	UBFX $32, R4, $8, R6
	ADD R1, R6, R6
	VST1 [V9.B8], (R6)
	// Chunk 3, low half.
	UBFX $48, R21, $8, R12
	ADD R12<<3, R15, R12
	VLD1 (R12), [V6.B8]
	VTBL V6.B16, [V31.B16], V7.B16
	UBFX $40, R4, $8, R6
	ADD R1, R6, R6
	VST1 [V7.B8], (R6)
	// Chunk 3, high half.
	UBFX $56, R21, $8, R12
	ADD R12<<3, R15, R12
	VLD1 (R12), [V8.B8]
	VADD V16.B16, V8.B16, V8.B16
	VTBL V8.B16, [V31.B16], V9.B16
	UBFX $48, R4, $8, R6
	ADD R1, R6, R6
	VST1 [V9.B8], (R6)
	UBFX $56, R4, $8, R6
	ADD R1, R6, R1
	ADD R11, R6, R11
	B minNext
minStoreAll:
	VST1.P [V28.B16], (R1)
	VST1.P [V29.B16], (R1)
	VST1.P [V30.B16], (R1)
	VST1 [V31.B16], (R1)
	ADD $16, R1, R1
	ADD $64, R11, R11
minNext:
	SUB $1, R2, R2
	CBNZ R2, minBlock
minReturn:
	MOVD R11, written+32(FP)
	AND $1, R13, R3
	MOVD R16, R4
	LSL $1, R4, R4
	ORR R4, R3, R3
	MOVD R3, newState+40(FP)
	RET

// Classifier constants used by the block minifier (shared layout with the
// stage-1 ARM64 classifier).
DATA ·bitWeights+0(SB)/8, $0x8040201008040201
DATA ·bitWeights+8(SB)/8, $0x8040201008040201
GLOBL ·bitWeights(SB), RODATA|NOPTR, $16
DATA ·wsTable+0(SB)/8, $0x0000000000000000
DATA ·wsTable+8(SB)/8, $0x0000FF0000FFFF00
GLOBL ·wsTable(SB), RODATA|NOPTR, $16
