#include "textflag.h"

// func noEscapePtr(p unsafe.Pointer) unsafe.Pointer
TEXT ·noEscapePtr(SB), NOSPLIT, $0-16
	MOVQ p+0(FP), AX
	MOVQ AX, ret+8(FP)
	RET
