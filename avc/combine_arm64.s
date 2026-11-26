//go:build arm64 && !noasm

#include "textflag.h"

#define URHADD16B(Vd, Vn, Vm) WORD $(0x6e201400 | ((Vm) << 16) | ((Vn) << 5) | (Vd))

// func combineAvg8NEON(dst *uint8, dstStride int, a, b *uint8, w, h int)
//
// The bi-prediction of 8.4.2.3 where the weights are equal and the offsets
// zero, which is (a+b+1)>>1 and so exactly URHADD. The two predictions are
// packed w apart, so one sixteen byte average covers four rows at w four and
// two at w eight. w is 2, 4, 8 or 16 and h is even.
TEXT ·combineAvg8NEON(SB), NOSPLIT, $0-48
	MOVD dst+0(FP), R0
	MOVD dstStride+8(FP), R1
	MOVD a+16(FP), R2
	MOVD b+24(FP), R3
	MOVD w+32(FP), R4
	MOVD h+40(FP), R5

	CMP $16, R4
	BEQ v16
	CMP $8, R4
	BEQ v8
	CMP $4, R4
	BEQ v4

v2:
	CMP $4, R5
	BLT v2pair

	FMOVD (R2), F0
	FMOVD (R3), F1
	URHADD16B(0, 0, 1)

	VMOV V0.H[0], R9
	MOVH R9, (R0)
	ADD  R1, R0
	VMOV V0.H[1], R9
	MOVH R9, (R0)
	ADD  R1, R0
	VMOV V0.H[2], R9
	MOVH R9, (R0)
	ADD  R1, R0
	VMOV V0.H[3], R9
	MOVH R9, (R0)
	ADD  R1, R0

	ADD  $8, R2
	ADD  $8, R3
	SUB  $4, R5
	CBNZ R5, v2

	RET

v2pair:
	FMOVS (R2), F0
	FMOVS (R3), F1
	URHADD16B(0, 0, 1)

	VMOV V0.H[0], R9
	MOVH R9, (R0)
	ADD  R1, R0
	VMOV V0.H[1], R9
	MOVH R9, (R0)

	RET

v4:
	CMP $4, R5
	BLT v4pair

	VLD1 (R2), [V0.B16]
	VLD1 (R3), [V1.B16]
	URHADD16B(0, 0, 1)

	VMOV V0.S[0], R9
	MOVW R9, (R0)
	ADD  R1, R0
	VMOV V0.S[1], R9
	MOVW R9, (R0)
	ADD  R1, R0
	VMOV V0.S[2], R9
	MOVW R9, (R0)
	ADD  R1, R0
	VMOV V0.S[3], R9
	MOVW R9, (R0)
	ADD  R1, R0

	ADD  $16, R2
	ADD  $16, R3
	SUB  $4, R5
	CBNZ R5, v4

	RET

v4pair:
	FMOVD (R2), F0
	FMOVD (R3), F1
	URHADD16B(0, 0, 1)

	VMOV V0.S[0], R9
	MOVW R9, (R0)
	ADD  R1, R0
	VMOV V0.S[1], R9
	MOVW R9, (R0)

	RET

v8:
	VLD1 (R2), [V0.B16]
	VLD1 (R3), [V1.B16]
	URHADD16B(0, 0, 1)

	VMOV V0.D[0], R9
	MOVD R9, (R0)
	ADD  R1, R0
	VMOV V0.D[1], R9
	MOVD R9, (R0)
	ADD  R1, R0

	ADD  $16, R2
	ADD  $16, R3
	SUB  $2, R5
	CBNZ R5, v8

	RET

v16:
	VLD1 (R2), [V0.B16]
	VLD1 (R3), [V1.B16]
	URHADD16B(0, 0, 1)
	VST1 [V0.B16], (R0)

	ADD  $16, R2
	ADD  $16, R3
	ADD  R1, R0
	SUB  $1, R5
	CBNZ R5, v16

	RET

#define URHADD8H(Vd, Vn, Vm) WORD $(0x6e601400 | ((Vm) << 16) | ((Vn) << 5) | (Vd))
#define URHADD4H(Vd, Vn, Vm) WORD $(0x2e601400 | ((Vm) << 16) | ((Vn) << 5) | (Vd))

// func combineAvg16NEON(dst *uint16, dstStride int, a, b *uint16, w, h int)
TEXT ·combineAvg16NEON(SB), NOSPLIT, $0-48
	MOVD dst+0(FP), R0
	MOVD dstStride+8(FP), R1
	MOVD a+16(FP), R2
	MOVD b+24(FP), R3
	MOVD w+32(FP), R4
	MOVD h+40(FP), R5

	LSL $1, R1

	CMP $16, R4
	BEQ a16
	CMP $8, R4
	BEQ a8
	CMP $4, R4
	BEQ a4

a2:
	FMOVS (R2), F0
	FMOVS (R3), F1
	URHADD4H(0, 0, 1)
	FMOVS F0, (R0)

	ADD  $4, R2
	ADD  $4, R3
	ADD  R1, R0
	SUB  $1, R5
	CBNZ R5, a2

	RET

a4:
	FMOVD (R2), F0
	FMOVD (R3), F1
	URHADD4H(0, 0, 1)
	FMOVD F0, (R0)

	ADD  $8, R2
	ADD  $8, R3
	ADD  R1, R0
	SUB  $1, R5
	CBNZ R5, a4

	RET

a8:
	VLD1 (R2), [V0.B16]
	VLD1 (R3), [V1.B16]
	URHADD8H(0, 0, 1)
	VST1 [V0.B16], (R0)

	ADD  $16, R2
	ADD  $16, R3
	ADD  R1, R0
	SUB  $1, R5
	CBNZ R5, a8

	RET

a16:
	VLD1 (R2), [V0.B16, V1.B16]
	VLD1 (R3), [V2.B16, V3.B16]
	URHADD8H(0, 0, 2)
	URHADD8H(1, 1, 3)
	VST1 [V0.B16, V1.B16], (R0)

	ADD  $32, R2
	ADD  $32, R3
	ADD  R1, R0
	SUB  $1, R5
	CBNZ R5, a16

	RET
