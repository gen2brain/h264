//go:build riscv64 && riscv64.rva23u64 && !noasm

#include "textflag.h"

// func combineAvg8RVV(dst *uint8, dstStride int, a, b *uint8, w, h int)
//
// The bi-prediction of 8.4.2.3 where the weights are equal and the offsets
// zero, which is (a+b+1)>>1. The two predictions are packed w apart, so the
// average runs over the whole block and only the stores go row by row.
TEXT ·combineAvg8RVV(SB), NOSPLIT, $0-48
	MOV dst+0(FP), X10
	MOV dstStride+8(FP), X11
	MOV a+16(FP), X12
	MOV b+24(FP), X13
	MOV w+32(FP), X14
	MOV h+40(FP), X15

rows:
	MOV X10, X7
	MOV X14, X31

chunk:
	VSETVLI X31, E16, M1, TA, MA, X28

	VLE8V    (X12), V16
	VZEXTVF2 V16, V1
	VLE8V    (X13), V16
	VZEXTVF2 V16, V2

	VADDVV V2, V1, V8
	VADDVI $1, V8, V8
	VSRLVI $1, V8, V8

	VSETVLI   X28, E8, MF2, TA, MA, X29
	VNCLIPUWI $0, V8, V9
	VSE8V     V9, (X7)

	ADD X28, X12
	ADD X28, X13
	ADD X28, X7

	SUB  X28, X31
	BNEZ X31, chunk

	ADD  X11, X10
	ADD  $-1, X15
	BNEZ X15, rows

	RET

// func combineAvg16RVV(dst *uint16, dstStride int, a, b *uint16, w, h int)
TEXT ·combineAvg16RVV(SB), NOSPLIT, $0-48
	MOV dst+0(FP), X10
	MOV dstStride+8(FP), X11
	MOV a+16(FP), X12
	MOV b+24(FP), X13
	MOV w+32(FP), X14
	MOV h+40(FP), X15

	SLLI $1, X11

rows16:
	MOV X10, X7
	MOV X14, X31

chunk16:
	VSETVLI X31, E32, M2, TA, MA, X28

	VLE16V   (X12), V16
	VZEXTVF2 V16, V2
	VLE16V   (X13), V16
	VZEXTVF2 V16, V4

	VADDVV V4, V2, V8
	VADDVI $1, V8, V8
	VSRLVI $1, V8, V8

	VSETVLI   X28, E16, M1, TA, MA, X29
	VNCLIPUWI $0, V8, V10
	VSE16V    V10, (X7)

	SLLI $1, X28, X5
	ADD  X5, X12
	ADD  X5, X13
	ADD  X5, X7

	SUB  X28, X31
	BNEZ X31, chunk16

	ADD  X11, X10
	ADD  $-1, X15
	BNEZ X15, rows16

	RET
