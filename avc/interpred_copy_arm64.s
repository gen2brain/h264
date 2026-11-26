//go:build arm64 && !noasm

#include "textflag.h"

// func mcCopy8NEON(dst *uint8, dstStride int, src *uint8, srcStride, w, h int)
//
// The integer-position case of 8.4.2.2.1. w is 2, 4, 8 or 16.
TEXT ·mcCopy8NEON(SB), NOSPLIT, $0-48
	MOVD dst+0(FP), R0
	MOVD dstStride+8(FP), R1
	MOVD src+16(FP), R2
	MOVD srcStride+24(FP), R3
	MOVD w+32(FP), R4
	MOVD h+40(FP), R5

	CMP $16, R4
	BEQ w16
	CMP $8, R4
	BEQ w8
	CMP $4, R4
	BEQ w4

w2:
	MOVHU (R2), R6
	MOVH  R6, (R0)

	ADD  R3, R2
	ADD  R1, R0
	SUB  $1, R5
	CBNZ R5, w2

	RET

w4:
	MOVWU (R2), R6
	MOVW  R6, (R0)

	ADD  R3, R2
	ADD  R1, R0
	SUB  $1, R5
	CBNZ R5, w4

	RET

w8:
	MOVD (R2), R6
	MOVD R6, (R0)

	ADD  R3, R2
	ADD  R1, R0
	SUB  $1, R5
	CBNZ R5, w8

	RET

w16:
	CMP $2, R5
	BLT w16one

	ADD R2, R3, R6
	ADD R0, R1, R7

	VLD1 (R2), [V0.B16]
	VLD1 (R6), [V1.B16]
	VST1 [V0.B16], (R0)
	VST1 [V1.B16], (R7)

	ADD  R3, R6, R2
	ADD  R1, R7, R0
	SUB  $2, R5
	CBNZ R5, w16

	RET

w16one:
	VLD1 (R2), [V0.B16]
	VST1 [V0.B16], (R0)

	RET

// func mcCopy16NEON(dst *uint16, dstStride int, src *uint16, srcStride, w, h int)
TEXT ·mcCopy16NEON(SB), NOSPLIT, $0-48
	MOVD dst+0(FP), R0
	MOVD dstStride+8(FP), R1
	MOVD src+16(FP), R2
	MOVD srcStride+24(FP), R3
	MOVD w+32(FP), R4
	MOVD h+40(FP), R5

	LSL $1, R1
	LSL $1, R3

	CMP $16, R4
	BEQ c16
	CMP $8, R4
	BEQ c8
	CMP $4, R4
	BEQ c4

c2:
	MOVWU (R2), R6
	MOVW  R6, (R0)

	ADD  R3, R2
	ADD  R1, R0
	SUB  $1, R5
	CBNZ R5, c2

	RET

c4:
	MOVD (R2), R6
	MOVD R6, (R0)

	ADD  R3, R2
	ADD  R1, R0
	SUB  $1, R5
	CBNZ R5, c4

	RET

c8:
	VLD1 (R2), [V0.B16]
	VST1 [V0.B16], (R0)

	ADD  R3, R2
	ADD  R1, R0
	SUB  $1, R5
	CBNZ R5, c8

	RET

c16:
	VLD1 (R2), [V0.B16, V1.B16]
	VST1 [V0.B16, V1.B16], (R0)

	ADD  R3, R2
	ADD  R1, R0
	SUB  $1, R5
	CBNZ R5, c16

	RET
