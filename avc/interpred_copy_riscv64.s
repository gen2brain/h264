//go:build riscv64 && riscv64.rva23u64 && !noasm

#include "textflag.h"

// func mcCopy8RVV(dst *uint8, dstStride int, src *uint8, srcStride, w, h int)
//
// The integer-position case of 8.4.2.2.1. w is at most 16.
TEXT ·mcCopy8RVV(SB), NOSPLIT, $0-48
	MOV dst+0(FP), X10
	MOV dstStride+8(FP), X11
	MOV src+16(FP), X12
	MOV srcStride+24(FP), X13
	MOV w+32(FP), X14
	MOV h+40(FP), X15

	VSETVLI X14, E8, M1, TA, MA, X16

rows:
	VLE8V (X12), V1
	VSE8V V1, (X10)

	ADD  X11, X10
	ADD  X13, X12
	ADD  $-1, X15
	BNEZ X15, rows

	RET

// func mcCopy16RVV(dst *uint16, dstStride int, src *uint16, srcStride, w, h int)
TEXT ·mcCopy16RVV(SB), NOSPLIT, $0-48
	MOV dst+0(FP), X10
	MOV dstStride+8(FP), X11
	MOV src+16(FP), X12
	MOV srcStride+24(FP), X13
	MOV w+32(FP), X14
	MOV h+40(FP), X15

	SLLI $1, X11
	SLLI $1, X13

	VSETVLI X14, E16, M2, TA, MA, X16

rows16:
	VLE16V (X12), V2
	VSE16V V2, (X10)

	ADD  X11, X10
	ADD  X13, X12
	ADD  $-1, X15
	BNEZ X15, rows16

	RET
