//go:build amd64 && !noasm

#include "textflag.h"

#define wW0    0
#define wW1    4
#define wO0    8
#define wO1    12
#define wLogWD 16

// SAMPLES weights the eight predictions at (SI) and (DX) into the low eight
// bytes of X2. Interleaving the two as sixteen-bit pairs turns
// a*w0 + b*w1 into one VPMADDWD, whose thirty-two bit lanes cannot overflow
// the way sixteen-bit ones would.
#define SAMPLES                  \
	VPMOVZXBW  (SI), X0      \
	VPMOVZXBW  (DX), X1      \
	VPUNPCKLWD X1, X0, X2    \
	VPUNPCKHWD X1, X0, X3    \
	VPMADDWD   X8, X2, X2    \
	VPMADDWD   X8, X3, X3    \
	VPADDD     X9, X2, X2    \
	VPADDD     X9, X3, X3    \
	VPSRAD     X11, X2, X2   \
	VPSRAD     X11, X3, X3   \
	VPADDD     X10, X2, X2   \
	VPADDD     X10, X3, X3   \
	VPACKSSDW  X3, X2, X2    \
	VPACKUSWB  X2, X2, X2

// func combineWeight8AVX2(dst *uint8, dstStride int, a, b *uint8, w, h int, wt *biWeight)
//
// The bi-prediction of 8.4.2.3 where the weights are not equal, which is
// (a*w0 + b*w1 + 1<<logWD) >> (logWD+1), offset and clipped. The two
// predictions are packed w apart, so eight samples cover four rows at w two
// and two at w four. w is 2, 4, 8 or 16 and the samples are eight bit.
TEXT ·combineWeight8AVX2(SB), NOSPLIT, $0-56
	MOVQ dst+0(FP), DI
	MOVQ dstStride+8(FP), R10
	MOVQ a+16(FP), SI
	MOVQ b+24(FP), DX
	MOVQ w+32(FP), R8
	MOVQ h+40(FP), R9
	MOVQ wt+48(FP), R11

	MOVL         wW0(R11), AX
	MOVL         wW1(R11), CX
	ANDL         $0xffff, AX
	SHLL         $16, CX
	ORL          CX, AX
	MOVL         AX, X8
	VPBROADCASTD X8, X8

	MOVL         wLogWD(R11), CX
	MOVL         $1, AX
	SHLL         CX, AX
	MOVL         AX, X9
	VPBROADCASTD X9, X9

	INCL CX
	MOVL CX, X11

	MOVL         wO0(R11), AX
	ADDL         wO1(R11), AX
	INCL         AX
	SARL         $1, AX
	MOVL         AX, X10
	VPBROADCASTD X10, X10

	CMPQ R8, $16
	JEQ  v16
	CMPQ R8, $8
	JEQ  v8
	CMPQ R8, $4
	JEQ  v4

v2:
	CMPQ R9, $4
	JLT  v2pair

	SAMPLES

	VPEXTRW $0, X2, AX
	MOVW    AX, (DI)
	ADDQ    R10, DI
	VPEXTRW $1, X2, AX
	MOVW    AX, (DI)
	ADDQ    R10, DI
	VPEXTRW $2, X2, AX
	MOVW    AX, (DI)
	ADDQ    R10, DI
	VPEXTRW $3, X2, AX
	MOVW    AX, (DI)
	ADDQ    R10, DI

	ADDQ $8, SI
	ADDQ $8, DX
	SUBQ $4, R9
	JNZ  v2

	VZEROUPPER
	RET

v2pair:
	SAMPLES

	VPEXTRW $0, X2, AX
	MOVW    AX, (DI)
	ADDQ    R10, DI
	VPEXTRW $1, X2, AX
	MOVW    AX, (DI)

	VZEROUPPER
	RET

v4:
	SAMPLES

	VMOVD   X2, (DI)
	ADDQ    R10, DI
	VPEXTRD $1, X2, AX
	MOVL    AX, (DI)
	ADDQ    R10, DI

	ADDQ $8, SI
	ADDQ $8, DX
	SUBQ $2, R9
	JNZ  v4

	VZEROUPPER
	RET

v8:
	SAMPLES

	VMOVQ X2, (DI)

	ADDQ $8, SI
	ADDQ $8, DX
	ADDQ R10, DI
	DECQ R9
	JNZ  v8

	VZEROUPPER
	RET

v16:
	SAMPLES
	VMOVQ X2, (DI)

	ADDQ $8, SI
	ADDQ $8, DX

	SAMPLES
	VMOVQ X2, 8(DI)

	ADDQ $8, SI
	ADDQ $8, DX
	ADDQ R10, DI
	DECQ R9
	JNZ  v16

	VZEROUPPER
	RET

#define wMax   20

#define SAMPLES16(R0, R1, R2, R3, W, RND, SH, OFF, MAX) \
	VMOVDQU    (SI), R0      \
	VMOVDQU    (DX), R1      \
	VPUNPCKLWD R1, R0, R2    \
	VPUNPCKHWD R1, R0, R3    \
	VPMADDWD   W, R2, R2     \
	VPMADDWD   W, R3, R3     \
	VPADDD     RND, R2, R2   \
	VPADDD     RND, R3, R3   \
	VPSRAD     SH, R2, R2    \
	VPSRAD     SH, R3, R3    \
	VPADDD     OFF, R2, R2   \
	VPADDD     OFF, R3, R3   \
	VPACKUSDW  R3, R2, R2    \
	VPMINUW    MAX, R2, R2

// func combineWeight16AVX2(dst *uint16, dstStride int, a, b *uint16, w, h int, wt *biWeight)
TEXT ·combineWeight16AVX2(SB), NOSPLIT, $0-56
	MOVQ dst+0(FP), DI
	MOVQ dstStride+8(FP), R10
	SHLQ $1, R10
	MOVQ a+16(FP), SI
	MOVQ b+24(FP), DX
	MOVQ w+32(FP), R8
	MOVQ h+40(FP), R9
	MOVQ wt+48(FP), R11

	MOVL         wW0(R11), AX
	MOVL         wW1(R11), CX
	ANDL         $0xffff, AX
	SHLL         $16, CX
	ORL          CX, AX
	MOVL         AX, X8
	VPBROADCASTD X8, Y8

	MOVL         wLogWD(R11), CX
	MOVL         $1, AX
	SHLL         CX, AX
	MOVL         AX, X9
	VPBROADCASTD X9, Y9

	INCL CX
	MOVL CX, X11

	MOVL         wO0(R11), AX
	ADDL         wO1(R11), AX
	INCL         AX
	SARL         $1, AX
	MOVL         AX, X10
	VPBROADCASTD X10, Y10

	MOVL         wMax(R11), AX
	MOVL         AX, X12
	VPBROADCASTW X12, Y12

	CMPQ R8, $16
	JEQ  w16
	CMPQ R8, $8
	JEQ  w8
	CMPQ R8, $4
	JEQ  w4

w2:
	SAMPLES16(X0, X1, X2, X3, X8, X9, X11, X10, X12)

	VMOVD   X2, (DI)
	ADDQ    R10, DI
	VPEXTRD $1, X2, AX
	MOVL    AX, (DI)
	ADDQ    R10, DI

	CMPQ R9, $2
	JEQ  w2done

	VPEXTRD $2, X2, AX
	MOVL    AX, (DI)
	ADDQ    R10, DI
	VPEXTRD $3, X2, AX
	MOVL    AX, (DI)
	ADDQ    R10, DI

	ADDQ $16, SI
	ADDQ $16, DX
	SUBQ $4, R9
	JNZ  w2

w2done:
	VZEROUPPER
	RET

w4:
	SAMPLES16(X0, X1, X2, X3, X8, X9, X11, X10, X12)

	VMOVQ   X2, (DI)
	ADDQ    R10, DI
	VMOVHPS X2, (DI)
	ADDQ    R10, DI

	ADDQ $16, SI
	ADDQ $16, DX
	SUBQ $2, R9
	JNZ  w4

	VZEROUPPER
	RET

w8:
	SAMPLES16(X0, X1, X2, X3, X8, X9, X11, X10, X12)

	VMOVDQU X2, (DI)

	ADDQ $16, SI
	ADDQ $16, DX
	ADDQ R10, DI
	DECQ R9
	JNZ  w8

	VZEROUPPER
	RET

w16:
	SAMPLES16(Y0, Y1, Y2, Y3, Y8, Y9, X11, Y10, Y12)

	VMOVDQU Y2, (DI)

	ADDQ $32, SI
	ADDQ $32, DX
	ADDQ R10, DI
	DECQ R9
	JNZ  w16

	VZEROUPPER
	RET
