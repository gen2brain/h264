//go:build amd64 && !noasm

#include "textflag.h"

// func combineAvg8AVX2(dst *uint8, dstStride int, a, b *uint8, w, h int)
//
// The bi-prediction of 8.4.2.3 where the weights are equal and the offsets
// zero, which is (a+b+1)>>1 and so exactly VPAVGB. The two predictions are
// packed w apart, so one sixteen byte average covers four rows at w four and
// two at w eight. w is 2, 4, 8 or 16 and h is even.
TEXT ·combineAvg8AVX2(SB), NOSPLIT, $0-48
	MOVQ dst+0(FP), DI
	MOVQ dstStride+8(FP), R10
	MOVQ a+16(FP), SI
	MOVQ b+24(FP), DX
	MOVQ w+32(FP), R8
	MOVQ h+40(FP), R9

	CMPQ R8, $16
	JEQ  v16
	CMPQ R8, $8
	JEQ  v8
	CMPQ R8, $4
	JEQ  v4

v2:
	CMPQ R9, $4
	JLT  v2pair

	VMOVQ  (SI), X0
	VMOVQ  (DX), X1
	VPAVGB X1, X0, X0

	VPEXTRW $0, X0, AX
	MOVW    AX, (DI)
	ADDQ    R10, DI
	VPEXTRW $1, X0, AX
	MOVW    AX, (DI)
	ADDQ    R10, DI
	VPEXTRW $2, X0, AX
	MOVW    AX, (DI)
	ADDQ    R10, DI
	VPEXTRW $3, X0, AX
	MOVW    AX, (DI)
	ADDQ    R10, DI

	ADDQ $8, SI
	ADDQ $8, DX
	SUBQ $4, R9
	JNZ  v2

	VZEROUPPER
	RET

v2pair:
	VMOVD  (SI), X0
	VMOVD  (DX), X1
	VPAVGB X1, X0, X0

	VPEXTRW $0, X0, AX
	MOVW    AX, (DI)
	ADDQ    R10, DI
	VPEXTRW $1, X0, AX
	MOVW    AX, (DI)

	VZEROUPPER
	RET

v4:
	CMPQ R9, $4
	JLT  v4pair

	VMOVDQU (SI), X0
	VMOVDQU (DX), X1
	VPAVGB  X1, X0, X0

	VMOVD   X0, (DI)
	ADDQ    R10, DI
	VPEXTRD $1, X0, AX
	MOVL    AX, (DI)
	ADDQ    R10, DI
	VPEXTRD $2, X0, AX
	MOVL    AX, (DI)
	ADDQ    R10, DI
	VPEXTRD $3, X0, AX
	MOVL    AX, (DI)
	ADDQ    R10, DI

	ADDQ $16, SI
	ADDQ $16, DX
	SUBQ $4, R9
	JNZ  v4

	VZEROUPPER
	RET

v4pair:
	VMOVQ  (SI), X0
	VMOVQ  (DX), X1
	VPAVGB X1, X0, X0

	VMOVD   X0, (DI)
	ADDQ    R10, DI
	VPEXTRD $1, X0, AX
	MOVL    AX, (DI)

	VZEROUPPER
	RET

v8:
	VMOVDQU (SI), X0
	VMOVDQU (DX), X1
	VPAVGB  X1, X0, X0

	VMOVQ   X0, (DI)
	ADDQ    R10, DI
	VPEXTRQ $1, X0, AX
	MOVQ    AX, (DI)
	ADDQ    R10, DI

	ADDQ $16, SI
	ADDQ $16, DX
	SUBQ $2, R9
	JNZ  v8

	VZEROUPPER
	RET

v16:
	VMOVDQU (SI), X0
	VMOVDQU (DX), X1
	VPAVGB  X1, X0, X0
	VMOVDQU X0, (DI)

	ADDQ $16, SI
	ADDQ $16, DX
	ADDQ R10, DI
	DECQ R9
	JNZ  v16

	VZEROUPPER
	RET

// func combineAvg16SSE(dst *uint16, dstStride int, a, b *uint16, w, h int)
TEXT ·combineAvg16SSE(SB), NOSPLIT, $0-48
	MOVQ dst+0(FP), DI
	MOVQ dstStride+8(FP), R10
	MOVQ a+16(FP), SI
	MOVQ b+24(FP), DX
	MOVQ w+32(FP), R8
	MOVQ h+40(FP), R9

	SHLQ $1, R10

	CMPQ R8, $16
	JEQ  a16
	CMPQ R8, $8
	JEQ  a8
	CMPQ R8, $4
	JEQ  a4

a2:
	MOVL  (SI), X0
	MOVL  (DX), X1
	PAVGW X1, X0
	MOVL  X0, (DI)

	ADDQ $4, SI
	ADDQ $4, DX
	ADDQ R10, DI
	DECQ R9
	JNZ  a2

	RET

a4:
	MOVQ  (SI), X0
	MOVQ  (DX), X1
	PAVGW X1, X0
	MOVQ  X0, (DI)

	ADDQ $8, SI
	ADDQ $8, DX
	ADDQ R10, DI
	DECQ R9
	JNZ  a4

	RET

a8:
	MOVOU (SI), X0
	MOVOU (DX), X1
	PAVGW X1, X0
	MOVOU X0, (DI)

	ADDQ $16, SI
	ADDQ $16, DX
	ADDQ R10, DI
	DECQ R9
	JNZ  a8

	RET

a16:
	MOVOU (SI), X0
	MOVOU 16(SI), X2
	MOVOU (DX), X1
	MOVOU 16(DX), X3
	PAVGW X1, X0
	PAVGW X3, X2
	MOVOU X0, (DI)
	MOVOU X2, 16(DI)

	ADDQ $32, SI
	ADDQ $32, DX
	ADDQ R10, DI
	DECQ R9
	JNZ  a16

	RET
