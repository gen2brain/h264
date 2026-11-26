//go:build amd64 && !noasm

#include "textflag.h"

#define TRANSPOSE4 \
	VPUNPCKLDQ  X1, X0, X4 \
	VPUNPCKHDQ  X1, X0, X5 \
	VPUNPCKLDQ  X3, X2, X6 \
	VPUNPCKHDQ  X3, X2, X7 \
	VPUNPCKLQDQ X6, X4, X0 \
	VPUNPCKHQDQ X6, X4, X1 \
	VPUNPCKLQDQ X7, X5, X2 \
	VPUNPCKHQDQ X7, X5, X3

#define IDCT1D \
	VPADDD X2, X0, X4 \
	VPSUBD X2, X0, X5 \
	VPSRAD $1, X1, X6 \
	VPSUBD X3, X6, X6 \
	VPSRAD $1, X3, X7 \
	VPADDD X7, X1, X7 \
	VPADDD X7, X4, X0 \
	VPADDD X6, X5, X1 \
	VPSUBD X6, X5, X2 \
	VPSUBD X7, X4, X3

#define IDCT4 \
	VMOVDQU 0(DX), X0        \
	VMOVDQU 16(DX), X1       \
	VMOVDQU 32(DX), X2       \
	VMOVDQU 48(DX), X3       \
	TRANSPOSE4               \
	IDCT1D                   \
	TRANSPOSE4               \
	IDCT1D                   \
	MOVL         $32, AX     \
	VMOVD        AX, X8      \
	VPBROADCASTD X8, X8      \
	VPADDD       X8, X0, X0  \
	VPADDD       X8, X1, X1  \
	VPADDD       X8, X2, X2  \
	VPADDD       X8, X3, X3  \
	VPSRAD       $6, X0, X0  \
	VPSRAD       $6, X1, X1  \
	VPSRAD       $6, X2, X2  \
	VPSRAD       $6, X3, X3

// func idctAdd8AVX2(dst *uint8, stride int, b *[16]int32)
TEXT ·idctAdd8AVX2(SB), NOSPLIT, $0-24
	MOVQ dst+0(FP), DI
	MOVQ stride+8(FP), SI
	MOVQ b+16(FP), DX

	IDCT4

	LEAQ      (DI)(SI*2), CX
	VPMOVZXBD (DI), X4
	VPMOVZXBD (DI)(SI*1), X5
	VPMOVZXBD (CX), X6
	VPMOVZXBD (CX)(SI*1), X7

	VPADDD X4, X0, X0
	VPADDD X5, X1, X1
	VPADDD X6, X2, X2
	VPADDD X7, X3, X3

	VPACKSSDW X1, X0, X0
	VPACKSSDW X3, X2, X2
	VPACKUSWB X2, X0, X0

	VMOVD   X0, (DI)
	VPEXTRD $1, X0, AX
	MOVL    AX, (DI)(SI*1)
	VPEXTRD $2, X0, AX
	MOVL    AX, (CX)
	VPEXTRD $3, X0, AX
	MOVL    AX, (CX)(SI*1)

	RET

// func idctAdd16AVX2(dst *uint16, stride int, b *[16]int32, maxVal int)
TEXT ·idctAdd16AVX2(SB), NOSPLIT, $0-32
	MOVQ dst+0(FP), DI
	MOVQ stride+8(FP), SI
	SHLQ $1, SI
	MOVQ b+16(FP), DX

	IDCT4

	LEAQ      (DI)(SI*2), CX
	VPMOVZXWD (DI), X4
	VPMOVZXWD (DI)(SI*1), X5
	VPMOVZXWD (CX), X6
	VPMOVZXWD (CX)(SI*1), X7

	VPADDD X4, X0, X0
	VPADDD X5, X1, X1
	VPADDD X6, X2, X2
	VPADDD X7, X3, X3

	MOVQ         maxVal+24(FP), AX
	VMOVD        AX, X9
	VPBROADCASTW X9, X9

	VPACKUSDW X1, X0, X0
	VPACKUSDW X3, X2, X2
	VPMINUW   X9, X0, X0
	VPMINUW   X9, X2, X2

	VMOVQ   X0, (DI)
	VMOVHPS X0, (DI)(SI*1)
	VMOVQ   X2, (CX)
	VMOVHPS X2, (CX)(SI*1)

	RET
