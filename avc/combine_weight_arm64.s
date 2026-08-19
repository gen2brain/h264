//go:build arm64 && !noasm

#include "textflag.h"

#define SMULL4S(Vd, Vn, Vm)   WORD $(0x0e60c000 | ((Vm) << 16) | ((Vn) << 5) | (Vd))
#define SMULL2_4S(Vd, Vn, Vm) WORD $(0x4e60c000 | ((Vm) << 16) | ((Vn) << 5) | (Vd))
#define SMLAL4S(Vd, Vn, Vm)   WORD $(0x0e608000 | ((Vm) << 16) | ((Vn) << 5) | (Vd))
#define SMLAL2_4S(Vd, Vn, Vm) WORD $(0x4e608000 | ((Vm) << 16) | ((Vn) << 5) | (Vd))
#define SSHL4S(Vd, Vn, Vm)    WORD $(0x4ea04400 | ((Vm) << 16) | ((Vn) << 5) | (Vd))
#define SQXTN4H(Vd, Vn)       WORD $(0x0e614800 | ((Vn) << 5) | (Vd))
#define SQXTN2_8H(Vd, Vn)     WORD $(0x4e614800 | ((Vn) << 5) | (Vd))
#define SQXTUN8B(Vd, Vn)      WORD $(0x2e212800 | ((Vn) << 5) | (Vd))

// SAMPLES weights the eight predictions at (R2) and (R3) into V6.B8. The
// products are taken to thirty-two bits, which sixteen would overflow.
#define SAMPLES               \
	VLD1  (R2), [V0.B8];  \
	VLD1  (R3), [V1.B8];  \
	VUXTL V0.B8, V0.H8;   \
	VUXTL V1.B8, V1.H8;   \
	SMULL4S(4, 0, 16);    \
	SMLAL4S(4, 1, 17);    \
	SMULL2_4S(5, 0, 16);  \
	SMLAL2_4S(5, 1, 17);  \
	VADD  V18.S4, V4.S4, V4.S4; \
	VADD  V18.S4, V5.S4, V5.S4; \
	SSHL4S(4, 4, 19);     \
	SSHL4S(5, 5, 19);     \
	VADD  V20.S4, V4.S4, V4.S4; \
	VADD  V20.S4, V5.S4, V5.S4; \
	SQXTN4H(6, 4);        \
	SQXTN2_8H(6, 5);      \
	SQXTUN8B(6, 6)

// func combineWeight8NEON(dst *uint8, dstStride int, a, b *uint8, w, h int, wt *biWeight)
//
// The bi-prediction of 8.4.2.3 where the weights are not equal, which is
// (a*w0 + b*w1 + 1<<logWD) >> (logWD+1), offset and clipped. The two
// predictions are packed w apart, so eight samples cover four rows at w two
// and two at w four. w is 2, 4, 8 or 16 and the samples are eight bit.
TEXT ·combineWeight8NEON(SB), NOSPLIT, $0-56
	MOVD dst+0(FP), R0
	MOVD dstStride+8(FP), R1
	MOVD a+16(FP), R2
	MOVD b+24(FP), R3
	MOVD w+32(FP), R4
	MOVD h+40(FP), R5
	MOVD wt+48(FP), R6

	MOVW 0(R6), R7
	VDUP R7, V16.H8
	MOVW 4(R6), R7
	VDUP R7, V17.H8

	MOVW  16(R6), R8
	MOVD  $1, R7
	LSL   R8, R7, R7
	VDUP  R7, V18.S4
	ADD   $1, R8
	NEG   R8, R8
	VDUP  R8, V19.S4

	MOVW 8(R6), R7
	MOVW 12(R6), R9
	ADD  R9, R7
	ADD  $1, R7
	ASR  $1, R7
	VDUP R7, V20.S4

	CMP $16, R4
	BEQ v16
	CMP $8, R4
	BEQ v8
	CMP $4, R4
	BEQ v4

v2:
	CMP $4, R5
	BLT v2pair

	SAMPLES

	VMOV V6.H[0], R9
	MOVH R9, (R0)
	ADD  R1, R0
	VMOV V6.H[1], R9
	MOVH R9, (R0)
	ADD  R1, R0
	VMOV V6.H[2], R9
	MOVH R9, (R0)
	ADD  R1, R0
	VMOV V6.H[3], R9
	MOVH R9, (R0)
	ADD  R1, R0

	ADD  $8, R2
	ADD  $8, R3
	SUB  $4, R5
	CBNZ R5, v2

	RET

v2pair:
	SAMPLES

	VMOV V6.H[0], R9
	MOVH R9, (R0)
	ADD  R1, R0
	VMOV V6.H[1], R9
	MOVH R9, (R0)

	RET

v4:
	SAMPLES

	VMOV V6.S[0], R9
	MOVW R9, (R0)
	ADD  R1, R0
	VMOV V6.S[1], R9
	MOVW R9, (R0)
	ADD  R1, R0

	ADD  $8, R2
	ADD  $8, R3
	SUB  $2, R5
	CBNZ R5, v4

	RET

v8:
	SAMPLES

	VMOV V6.D[0], R9
	MOVD R9, (R0)

	ADD  $8, R2
	ADD  $8, R3
	ADD  R1, R0
	SUB  $1, R5
	CBNZ R5, v8

	RET

v16:
	SAMPLES
	VMOV V6.D[0], R9
	MOVD R9, (R0)

	ADD $8, R2
	ADD $8, R3

	SAMPLES
	VMOV V6.D[0], R9
	MOVD R9, 8(R0)

	ADD  $8, R2
	ADD  $8, R3
	ADD  R1, R0
	SUB  $1, R5
	CBNZ R5, v16

	RET
