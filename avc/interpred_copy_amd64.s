//go:build amd64 && !noasm

#include "textflag.h"

// func mcCopy8SSE(dst *uint8, dstStride int, src *uint8, srcStride, w, h int)
//
// The integer-position case of 8.4.2.2.1. w is 2, 4, 8 or 16.
TEXT ·mcCopy8SSE(SB), NOSPLIT, $0-48
	MOVQ dst+0(FP), DI
	MOVQ dstStride+8(FP), R10
	MOVQ src+16(FP), SI
	MOVQ srcStride+24(FP), R11
	MOVQ w+32(FP), R8
	MOVQ h+40(FP), R9

	CMPQ R8, $16
	JEQ  w16
	CMPQ R8, $8
	JEQ  w8
	CMPQ R8, $4
	JEQ  w4

w2:
	MOVW (SI), AX
	MOVW AX, (DI)

	ADDQ R11, SI
	ADDQ R10, DI
	DECQ R9
	JNZ  w2

	RET

w4:
	MOVL (SI), AX
	MOVL AX, (DI)

	ADDQ R11, SI
	ADDQ R10, DI
	DECQ R9
	JNZ  w4

	RET

w8:
	MOVQ (SI), AX
	MOVQ AX, (DI)

	ADDQ R11, SI
	ADDQ R10, DI
	DECQ R9
	JNZ  w8

	RET

w16:
	CMPQ R9, $2
	JLT  w16one

	MOVOU (SI), X0
	MOVOU (SI)(R11*1), X1
	MOVOU X0, (DI)
	MOVOU X1, (DI)(R10*1)

	LEAQ (SI)(R11*2), SI
	LEAQ (DI)(R10*2), DI
	SUBQ $2, R9
	JNZ  w16

	RET

w16one:
	MOVOU (SI), X0
	MOVOU X0, (DI)

	RET

// func mcCopy16SSE(dst *uint16, dstStride int, src *uint16, srcStride, w, h int)
TEXT ·mcCopy16SSE(SB), NOSPLIT, $0-48
	MOVQ dst+0(FP), DI
	MOVQ dstStride+8(FP), R10
	MOVQ src+16(FP), SI
	MOVQ srcStride+24(FP), R11
	MOVQ w+32(FP), R8
	MOVQ h+40(FP), R9

	SHLQ $1, R10
	SHLQ $1, R11

	CMPQ R8, $16
	JEQ  c16
	CMPQ R8, $8
	JEQ  c8
	CMPQ R8, $4
	JEQ  c4

c2:
	MOVL (SI), AX
	MOVL AX, (DI)

	ADDQ R11, SI
	ADDQ R10, DI
	DECQ R9
	JNZ  c2

	RET

c4:
	MOVQ (SI), AX
	MOVQ AX, (DI)

	ADDQ R11, SI
	ADDQ R10, DI
	DECQ R9
	JNZ  c4

	RET

c8:
	MOVOU (SI), X0
	MOVOU X0, (DI)

	ADDQ R11, SI
	ADDQ R10, DI
	DECQ R9
	JNZ  c8

	RET

c16:
	MOVOU (SI), X0
	MOVOU 16(SI), X1
	MOVOU X0, (DI)
	MOVOU X1, 16(DI)

	ADDQ R11, SI
	ADDQ R10, DI
	DECQ R9
	JNZ  c16

	RET
