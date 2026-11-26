//go:build riscv64 && riscv64.rva23u64 && !noasm

#include "textflag.h"

// func combineWeight8RVV(dst *uint8, dstStride int, a, b *uint8, w, h int, wt *biWeight)
//
// The bi-prediction of 8.4.2.3 where the weights are not equal, which is
// (a*w0 + b*w1 + 1<<logWD) >> (logWD+1), offset and clipped. The products are
// taken to thirty-two bits, which sixteen would overflow, so the narrowing
// back to samples takes two steps.
TEXT ·combineWeight8RVV(SB), NOSPLIT, $0-56
	MOV dst+0(FP), X10
	MOV dstStride+8(FP), X11
	MOV a+16(FP), X12
	MOV b+24(FP), X13
	MOV w+32(FP), X14
	MOV h+40(FP), X15
	MOV wt+48(FP), X16

	MOVW 0(X16), X5
	MOVW 4(X16), X6

	MOVWU 16(X16), X8
	MOV   $1, X7
	SLL   X8, X7, X7
	ADD   $1, X8

	MOVW 8(X16), X9
	MOVW 12(X16), X17
	ADD  X17, X9
	ADD  $1, X9
	SRA  $1, X9, X9

	MOV $255, X17

rows:
	MOV X10, X18
	MOV X14, X31

chunk:
	VSETVLI X31, E32, M1, TA, MA, X28

	VLE8V    (X12), V16
	VZEXTVF4 V16, V1
	VLE8V    (X13), V16
	VZEXTVF4 V16, V2

	VMULVX  X5, V1, V4
	VMACCVX V2, X6, V4
	VADDVX  X7, V4, V4
	VSRAVX  X8, V4, V4
	VADDVX  X9, V4, V4
	VMAXVX  X0, V4, V4
	VMINVX  X17, V4, V4

	VSETVLI  X28, E16, MF2, TA, MA, X29
	VNSRLWI  $0, V4, V5
	VSETVLI  X28, E8, MF4, TA, MA, X30
	VNSRLWI  $0, V5, V6
	VSE8V    V6, (X18)

	ADD X28, X12
	ADD X28, X13
	ADD X28, X18

	SUB  X28, X31
	BNEZ X31, chunk

	ADD  X11, X10
	ADD  $-1, X15
	BNEZ X15, rows

	RET

// func combineWeight16RVV(dst *uint16, dstStride int, a, b *uint16, w, h int, wt *biWeight)
TEXT ·combineWeight16RVV(SB), NOSPLIT, $0-56
	MOV dst+0(FP), X10
	MOV dstStride+8(FP), X11
	MOV a+16(FP), X12
	MOV b+24(FP), X13
	MOV w+32(FP), X14
	MOV h+40(FP), X15
	MOV wt+48(FP), X16

	SLLI $1, X11

	MOVW 0(X16), X5
	MOVW 4(X16), X6

	MOVWU 16(X16), X8
	MOV   $1, X7
	SLL   X8, X7, X7
	ADD   $1, X8

	MOVW 8(X16), X9
	MOVW 12(X16), X17
	ADD  X17, X9
	ADD  $1, X9
	SRA  $1, X9, X9

	MOVW 20(X16), X17

rows16:
	MOV X10, X18
	MOV X14, X31

chunk16:
	VSETVLI X31, E32, M2, TA, MA, X28

	VLE16V   (X12), V16
	VZEXTVF2 V16, V2
	VLE16V   (X13), V16
	VZEXTVF2 V16, V4

	VMULVX  X5, V2, V8
	VMACCVX V4, X6, V8
	VADDVX  X7, V8, V8
	VSRAVX  X8, V8, V8
	VADDVX  X9, V8, V8
	VMAXVX  X0, V8, V8
	VMINVX  X17, V8, V8

	VSETVLI X28, E16, M1, TA, MA, X29
	VNSRLWI $0, V8, V12
	VSE16V  V12, (X18)

	SLLI $1, X28, X26
	ADD  X26, X12
	ADD  X26, X13
	ADD  X26, X18

	SUB  X28, X31
	BNEZ X31, chunk16

	ADD  X11, X10
	ADD  $-1, X15
	BNEZ X15, rows16

	RET
