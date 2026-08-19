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
