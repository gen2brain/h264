//go:build riscv64 && riscv64.rva23u64 && !noasm

#include "textflag.h"

// func mcChroma8RVV(dst *uint8, dstStride int, src *uint8, srcStride, w, h, fx, fy int)
//
// The bilinear eighth-sample filter of 8.4.2.2.2 where neither fraction is
// zero. The four weights sum to 64, so 255*64 is the most a lane reaches and
// sixteen bits hold it. w is 2, 4 or 8.
TEXT ·mcChroma8RVV(SB), NOSPLIT, $0-64
	MOV dst+0(FP), X10
	MOV dstStride+8(FP), X11
	MOV src+16(FP), X12
	MOV srcStride+24(FP), X13
	MOV w+32(FP), X14
	MOV h+40(FP), X15
	MOV fx+48(FP), X16
	MOV fy+56(FP), X17

	SUB X16, X0, X18
	ADD $8, X18, X18
	SUB X17, X0, X19
	ADD $8, X19, X19

	MUL X18, X19, X20
	MUL X16, X19, X21
	MUL X18, X17, X22
	MUL X16, X17, X23

	ADD X13, X12, X24

crows:
	MOV X12, X5
	MOV X24, X6
	MOV X10, X7
	MOV X14, X31

cchunk:
	VSETVLI X31, E16, M1, TA, MA, X28

	VLE8V    (X5), V16
	VZEXTVF2 V16, V1
	ADD      $1, X5, X26
	VLE8V    (X26), V16
	VZEXTVF2 V16, V2
	VLE8V    (X6), V16
	VZEXTVF2 V16, V3
	ADD      $1, X6, X26
	VLE8V    (X26), V16
	VZEXTVF2 V16, V4

	VMULVX  X20, V1, V8
	VMACCVX V2, X21, V8
	VMACCVX V3, X22, V8
	VMACCVX V4, X23, V8

	MOV     $32, X25
	VADDVX  X25, V8, V8
	VSRLVI  $6, V8, V8

	VSETVLI   X28, E8, MF2, TA, MA, X29
	VNCLIPUWI $0, V8, V9
	VSE8V     V9, (X7)

	ADD X28, X5
	ADD X28, X6
	ADD X28, X7

	SUB  X28, X31
	BNEZ X31, cchunk

	ADD  X13, X12
	ADD  X13, X24
	ADD  X11, X10
	ADD  $-1, X15
	BNEZ X15, crows

	RET

// func mcLinear8RVV(dst *uint8, dstStride int, src *uint8, srcStride, step, w, h, f int)
//
// The eighth-sample filter of 8.4.2.2.2 where one fraction is zero, step
// selecting the axis. w is 2, 4 or 8.
TEXT ·mcLinear8RVV(SB), NOSPLIT, $0-64
	MOV dst+0(FP), X10
	MOV dstStride+8(FP), X11
	MOV src+16(FP), X12
	MOV srcStride+24(FP), X13
	MOV step+32(FP), X24
	MOV w+40(FP), X14
	MOV h+48(FP), X15
	MOV f+56(FP), X16

	SUB X16, X0, X18
	ADD $8, X18, X18

	ADD X24, X12, X24

lrows:
	MOV X12, X5
	MOV X24, X6
	MOV X10, X7
	MOV X14, X31

lchunk:
	VSETVLI X31, E16, M1, TA, MA, X28

	VLE8V    (X5), V16
	VZEXTVF2 V16, V1
	VLE8V    (X6), V16
	VZEXTVF2 V16, V2

	VMULVX  X18, V1, V8
	VMACCVX V2, X16, V8

	MOV     $4, X25
	VADDVX  X25, V8, V8
	VSRLVI  $3, V8, V8

	VSETVLI   X28, E8, MF2, TA, MA, X29
	VNCLIPUWI $0, V8, V9
	VSE8V     V9, (X7)

	ADD X28, X5
	ADD X28, X6
	ADD X28, X7

	SUB  X28, X31
	BNEZ X31, lchunk

	ADD  X13, X12
	ADD  X13, X24
	ADD  X11, X10
	ADD  $-1, X15
	BNEZ X15, lrows

	RET

// func mcChroma16RVV(dst *uint16, dstStride int, src *uint16, srcStride, w, h, fx, fy int)
TEXT ·mcChroma16RVV(SB), NOSPLIT, $0-64
	MOV dst+0(FP), X10
	MOV dstStride+8(FP), X11
	MOV src+16(FP), X12
	MOV srcStride+24(FP), X13
	MOV w+32(FP), X14
	MOV h+40(FP), X15
	MOV fx+48(FP), X16
	MOV fy+56(FP), X17

	SLLI $1, X11
	SLLI $1, X13

	SUB X16, X0, X18
	ADD $8, X18, X18
	SUB X17, X0, X19
	ADD $8, X19, X19

	MUL X18, X19, X20
	MUL X16, X19, X21
	MUL X18, X17, X22
	MUL X16, X17, X23

	ADD X13, X12, X24

krows:
	MOV X12, X5
	MOV X24, X6
	MOV X10, X7
	MOV X14, X31

kchunk:
	VSETVLI X31, E32, M2, TA, MA, X28

	VLE16V   (X5), V16
	VZEXTVF2 V16, V2
	ADD      $2, X5, X26
	VLE16V   (X26), V16
	VZEXTVF2 V16, V4
	VLE16V   (X6), V16
	VZEXTVF2 V16, V6
	ADD      $2, X6, X26
	VLE16V   (X26), V16
	VZEXTVF2 V16, V8

	VMULVX  X20, V2, V10
	VMACCVX V4, X21, V10
	VMACCVX V6, X22, V10
	VMACCVX V8, X23, V10

	MOV    $32, X25
	VADDVX X25, V10, V10
	VSRLVI $6, V10, V10

	VSETVLI X28, E16, M1, TA, MA, X29
	VNSRLWI $0, V10, V12
	VSE16V  V12, (X7)

	SLLI $1, X28, X26
	ADD  X26, X5
	ADD  X26, X6
	ADD  X26, X7

	SUB  X28, X31
	BNEZ X31, kchunk

	ADD  X13, X12
	ADD  X13, X24
	ADD  X11, X10
	ADD  $-1, X15
	BNEZ X15, krows

	RET

// func mcLinear16RVV(dst *uint16, dstStride int, src *uint16, srcStride, step, w, h, f int)
TEXT ·mcLinear16RVV(SB), NOSPLIT, $0-64
	MOV dst+0(FP), X10
	MOV dstStride+8(FP), X11
	MOV src+16(FP), X12
	MOV srcStride+24(FP), X13
	MOV step+32(FP), X24
	MOV w+40(FP), X14
	MOV h+48(FP), X15
	MOV f+56(FP), X16

	SLLI $1, X11
	SLLI $1, X13
	SLLI $1, X24

	SUB X16, X0, X18
	ADD $8, X18, X18

	ADD X12, X24, X24

mrows:
	MOV X12, X5
	MOV X24, X6
	MOV X10, X7
	MOV X14, X31

mchunk:
	VSETVLI X31, E32, M2, TA, MA, X28

	VLE16V   (X5), V16
	VZEXTVF2 V16, V2
	VLE16V   (X6), V16
	VZEXTVF2 V16, V4

	VMULVX  X18, V2, V10
	VMACCVX V4, X16, V10

	MOV    $4, X25
	VADDVX X25, V10, V10
	VSRLVI $3, V10, V10

	VSETVLI X28, E16, M1, TA, MA, X29
	VNSRLWI $0, V10, V12
	VSE16V  V12, (X7)

	SLLI $1, X28, X26
	ADD  X26, X5
	ADD  X26, X6
	ADD  X26, X7

	SUB  X28, X31
	BNEZ X31, mchunk

	ADD  X13, X12
	ADD  X13, X24
	ADD  X11, X10
	ADD  $-1, X15
	BNEZ X15, mrows

	RET
