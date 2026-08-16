//go:build arm64 && !noasm

#include "textflag.h"

#define UMULL8H(Vd, Vn, Vm)   WORD $(0x2e20c000 | ((Vm) << 16) | ((Vn) << 5) | (Vd))
#define UMLAL8H(Vd, Vn, Vm)   WORD $(0x2e208000 | ((Vm) << 16) | ((Vn) << 5) | (Vd))
#define UQRSHRN6_8B(Vd, Vn)   WORD $(0x2f0a9c00 | ((Vn) << 5) | (Vd))
#define UQRSHRN3_8B(Vd, Vn)   WORD $(0x2f0d9c00 | ((Vn) << 5) | (Vd))

// func mcChroma8NEON(dst *uint8, dstStride int, src *uint8, srcStride, w, h, fx, fy int)
//
// The bilinear eighth-sample filter of 8.4.2.2.2 where neither fraction is
// zero. The four weights sum to 64, so 255*64 is the most a lane reaches and
// the sixteen bit accumulator of UMLAL holds it. w is 2, 4 or 8.
TEXT ·mcChroma8NEON(SB), NOSPLIT, $0-64
	MOVD dst+0(FP), R0
	MOVD dstStride+8(FP), R1
	MOVD src+16(FP), R2
	MOVD srcStride+24(FP), R3
	MOVD w+32(FP), R4
	MOVD h+40(FP), R5
	MOVD fx+48(FP), R6
	MOVD fy+56(FP), R7

	SUB R6, ZR, R9
	ADD $8, R9
	SUB R7, ZR, R10
	ADD $8, R10

	MUL  R9, R10, R11
	VDUP R11, V16.B8
	MUL  R6, R10, R11
	VDUP R11, V17.B8
	MUL  R9, R7, R11
	VDUP R11, V18.B8
	MUL  R6, R7, R11
	VDUP R11, V19.B8

	ADD R3, R2, R8

	CMP $8, R4
	BEQ c8row
	CMP $4, R4
	BEQ c4row

c2row:
	MOVHU (R2), R9
	VMOV  R9, V0.H[0]
	ADD   $1, R2, R12
	MOVHU (R12), R9
	VMOV  R9, V1.H[0]
	MOVHU (R8), R9
	VMOV  R9, V2.H[0]
	ADD   $1, R8, R12
	MOVHU (R12), R9
	VMOV  R9, V3.H[0]

	UMULL8H(6, 0, 16)
	UMLAL8H(6, 1, 17)
	UMLAL8H(6, 2, 18)
	UMLAL8H(6, 3, 19)
	UQRSHRN6_8B(6, 6)

	VMOV V6.H[0], R9
	MOVH R9, (R0)

	ADD  R3, R2
	ADD  R3, R8
	ADD  R1, R0
	SUB  $1, R5
	CBNZ R5, c2row

	RET

c4row:
	FMOVS (R2), F0
	ADD   $1, R2, R12
	FMOVS (R12), F1
	FMOVS (R8), F2
	ADD   $1, R8, R12
	FMOVS (R12), F3

	UMULL8H(6, 0, 16)
	UMLAL8H(6, 1, 17)
	UMLAL8H(6, 2, 18)
	UMLAL8H(6, 3, 19)
	UQRSHRN6_8B(6, 6)

	FMOVS F6, (R0)

	ADD  R3, R2
	ADD  R3, R8
	ADD  R1, R0
	SUB  $1, R5
	CBNZ R5, c4row

	RET

c8row:
	VLD1 (R2), [V0.B8]
	ADD  $1, R2, R12
	VLD1 (R12), [V1.B8]
	VLD1 (R8), [V2.B8]
	ADD  $1, R8, R12
	VLD1 (R12), [V3.B8]

	UMULL8H(6, 0, 16)
	UMLAL8H(6, 1, 17)
	UMLAL8H(6, 2, 18)
	UMLAL8H(6, 3, 19)
	UQRSHRN6_8B(6, 6)

	VST1 [V6.B8], (R0)

	ADD  R3, R2
	ADD  R3, R8
	ADD  R1, R0
	SUB  $1, R5
	CBNZ R5, c8row

	RET

// func mcLinear8NEON(dst *uint8, dstStride int, src *uint8, srcStride, step, w, h, f int)
//
// The eighth-sample filter of 8.4.2.2.2 where one fraction is zero, step
// selecting the axis. w is 2, 4 or 8.
TEXT ·mcLinear8NEON(SB), NOSPLIT, $0-64
	MOVD dst+0(FP), R0
	MOVD dstStride+8(FP), R1
	MOVD src+16(FP), R2
	MOVD srcStride+24(FP), R3
	MOVD step+32(FP), R8
	MOVD w+40(FP), R4
	MOVD h+48(FP), R5
	MOVD f+56(FP), R6

	SUB R6, ZR, R9
	ADD $8, R9

	VDUP R9, V16.B8
	VDUP R6, V17.B8

	ADD R8, R2, R8

	CMP $8, R4
	BEQ l8row
	CMP $4, R4
	BEQ l4row

l2row:
	MOVHU (R2), R9
	VMOV  R9, V0.H[0]
	MOVHU (R8), R9
	VMOV  R9, V1.H[0]

	UMULL8H(6, 0, 16)
	UMLAL8H(6, 1, 17)
	UQRSHRN3_8B(6, 6)

	VMOV V6.H[0], R9
	MOVH R9, (R0)

	ADD  R3, R2
	ADD  R3, R8
	ADD  R1, R0
	SUB  $1, R5
	CBNZ R5, l2row

	RET

l4row:
	FMOVS (R2), F0
	FMOVS (R8), F1

	UMULL8H(6, 0, 16)
	UMLAL8H(6, 1, 17)
	UQRSHRN3_8B(6, 6)

	FMOVS F6, (R0)

	ADD  R3, R2
	ADD  R3, R8
	ADD  R1, R0
	SUB  $1, R5
	CBNZ R5, l4row

	RET

l8row:
	VLD1 (R2), [V0.B8]
	VLD1 (R8), [V1.B8]

	UMULL8H(6, 0, 16)
	UMLAL8H(6, 1, 17)
	UQRSHRN3_8B(6, 6)

	VST1 [V6.B8], (R0)

	ADD  R3, R2
	ADD  R3, R8
	ADD  R1, R0
	SUB  $1, R5
	CBNZ R5, l8row

	RET
