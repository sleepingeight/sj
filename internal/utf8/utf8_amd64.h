// Lookup4 UTF-8 chunk checks shared by the standalone validators in
// utf8_amd64.s and the fused stage-1 scanner in stage1_amd64.s.
//
// Each macro validates one contiguous chunk against the preceding bytes and
// ORs the chunk's error bytes into err. The caller supplies the lookup table
// registers and scratch registers, so both paths use the same algorithm and
// state transitions without sharing a fixed register layout.
//
// Register conventions for cur and prev are read-only, tables t1..t3 are
// read-only, and err is updated in place. Bytes shifted by one, two, and
// three positions supply the lookup4 cross-byte checks.

// Westmere: one 16-byte chunk (SSE4.2/SSSE3).
// cur, prev, err, t1, t2, t3 are fixed; a, b, d, f are scratch.
#define UTF8_CHECK_W(cur, prev, err, t1, t2, t3, a, b, d, f) \
	MOVOA cur, f; \
	PALIGNR $15, prev, f; \
	MOVOA cur, b; \
	PALIGNR $14, prev, b; \
	MOVOA cur, d; \
	PALIGNR $13, prev, d; \
	PSUBUSB ·utf8AMD6460(SB), b; \
	PSUBUSB ·utf8AMD6470(SB), d; \
	POR d, b; \
	PAND ·utf8AMD6480(SB), b; \
	MOVOA f, a; \
	PSRLW $4, a; \
	PAND ·utf8AMD640F(SB), a; \
	MOVOA t1, d; \
	PSHUFB a, d; \
	PAND ·utf8AMD640F(SB), f; \
	MOVOA t2, a; \
	PSHUFB f, a; \
	PAND d, a; \
	MOVOA cur, f; \
	PSRLW $4, f; \
	PAND ·utf8AMD640F(SB), f; \
	MOVOA t3, d; \
	PSHUFB f, d; \
	PAND d, a; \
	PXOR b, a; \
	POR a, err

// Haswell: one 32-byte chunk (AVX2). The cross-lane align keeps the previous
// 16-byte lane in the high lane of prev, matching VPERM2I128 $0x21.
// cur, prev, err, t1, t2, t3 are fixed; a, b, d, f, g are scratch.
#define UTF8_CHECK_H(cur, prev, err, t1, t2, t3, a, b, d, f, g) \
	VPERM2I128 $0x21, cur, prev, a; \
	VPALIGNR $15, a, cur, f; \
	VPALIGNR $14, a, cur, b; \
	VPALIGNR $13, a, cur, d; \
	VPSRLW $4, f, a; \
	VPAND ·utf8AMD640F(SB), a, a; \
	VPSHUFB a, t1, g; \
	VPAND ·utf8AMD640F(SB), f, a; \
	VPSHUFB a, t2, f; \
	VPAND g, f, g; \
	VPSRLW $4, cur, a; \
	VPAND ·utf8AMD640F(SB), a, a; \
	VPSHUFB a, t3, f; \
	VPAND f, g, g; \
	VPSUBUSB ·utf8AMD6460(SB), b, b; \
	VPSUBUSB ·utf8AMD6470(SB), d, d; \
	VPOR d, b, b; \
	VPAND ·utf8AMD6480(SB), b, b; \
	VPXOR b, g, g; \
	VPOR g, err, err

// Icelake: one 64-byte chunk (AVX-512BW). cur, prev, err, t1, t2, t3 are
// fixed; al holds the cross-lane align, s1..s3 the shifted chunks, ctrl and
// r1/r2 the nibble lookups.
#define UTF8_CHECK_I(cur, prev, err, t1, t2, t3, al, s1, s2, s3, ctrl, r1, r2) \
	VALIGNQ $6, prev, cur, al; \
	VPALIGNR $15, al, cur, s1; \
	VPALIGNR $14, al, cur, s2; \
	VPALIGNR $13, al, cur, s3; \
	VPSRLW $4, s1, ctrl; \
	VPANDQ ·utf8AMD640F(SB), ctrl, ctrl; \
	VPSHUFB ctrl, t1, r1; \
	VPANDQ ·utf8AMD640F(SB), s1, ctrl; \
	VPSHUFB ctrl, t2, r2; \
	VPANDQ r1, r2, r2; \
	VPSRLW $4, cur, ctrl; \
	VPANDQ ·utf8AMD640F(SB), ctrl, ctrl; \
	VPSHUFB ctrl, t3, r1; \
	VPANDQ r1, r2, r2; \
	VPSUBUSB ·utf8AMD6460(SB), s2, s2; \
	VPSUBUSB ·utf8AMD6470(SB), s3, s3; \
	VPORQ s3, s2, s2; \
	VPANDQ ·utf8AMD6480(SB), s2, s2; \
	VPXORQ r2, s2, s2; \
	VPORQ s2, err, err
