//go:build amd64 && !noasm

#include "textflag.h"

DATA rgbC128<>+0(SB)/4, $128
GLOBL rgbC128<>(SB), RODATA|NOPTR, $4

#define SETUP \
	MOVQ         dst+0(FP), DI;   \
	MOVQ         y+8(FP), SI;     \
	MOVQ         cb+16(FP), R9;   \
	MOVQ         cr+24(FP), R10;  \
	MOVQ         n+32(FP), CX;    \
	MOVQ         m+40(FP), R11;   \
	VPBROADCASTD 0(R11), Y9;      \
	VPBROADCASTD 4(R11), Y10;     \
	VPBROADCASTD 8(R11), Y11;     \
	VPBROADCASTD 12(R11), Y12;    \
	VPBROADCASTD 16(R11), Y13;    \
	VPBROADCASTD 20(R11), Y15;    \
	VPBROADCASTD rgbC128<>(SB), Y14

#define LOAD_Y \
	VPMOVZXBD (SI), Y0; \
	VPMOVZXBD 8(SI), Y1

#define LOAD_C1 \
	VPMOVZXBD (R9), Y2;  \
	VPMOVZXBD 8(R9), Y3; \
	VPMOVZXBD (R10), Y4; \
	VPMOVZXBD 8(R10), Y5

#define LOAD_C2 \
	VMOVQ      (R9), X2;   \
	VPUNPCKLBW X2, X2, X2; \
	VPSRLDQ    $8, X2, X3; \
	VPMOVZXBD  X3, Y3;     \
	VPMOVZXBD  X2, Y2;     \
	VMOVQ      (R10), X4;  \
	VPUNPCKLBW X4, X4, X4; \
	VPSRLDQ    $8, X4, X5; \
	VPMOVZXBD  X5, Y5;     \
	VPMOVZXBD  X4, Y4

#define CONVERT \
	VPMULLD      Y9, Y0, Y0;    \
	VPADDD       Y15, Y0, Y0;   \
	VPMULLD      Y9, Y1, Y1;    \
	VPADDD       Y15, Y1, Y1;   \
	VPSUBD       Y14, Y2, Y2;   \
	VPSUBD       Y14, Y3, Y3;   \
	VPSUBD       Y14, Y4, Y4;   \
	VPSUBD       Y14, Y5, Y5;   \
	VPMULLD      Y10, Y4, Y6;   \
	VPADDD       Y0, Y6, Y6;    \
	VPMULLD      Y10, Y5, Y7;   \
	VPADDD       Y1, Y7, Y7;    \
	VPSRAD       $16, Y6, Y6;   \
	VPSRAD       $16, Y7, Y7;   \
	VPACKSSDW    Y7, Y6, Y6;    \
	VPMULLD      Y13, Y2, Y7;   \
	VPADDD       Y0, Y7, Y7;    \
	VPMULLD      Y13, Y3, Y8;   \
	VPADDD       Y1, Y8, Y8;    \
	VPSRAD       $16, Y7, Y7;   \
	VPSRAD       $16, Y8, Y8;   \
	VPACKSSDW    Y8, Y7, Y7;    \
	VPMULLD      Y11, Y2, Y8;   \
	VPADDD       Y8, Y0, Y0;    \
	VPMULLD      Y12, Y4, Y8;   \
	VPADDD       Y8, Y0, Y0;    \
	VPMULLD      Y11, Y3, Y8;   \
	VPADDD       Y8, Y1, Y1;    \
	VPMULLD      Y12, Y5, Y8;   \
	VPADDD       Y8, Y1, Y1;    \
	VPSRAD       $16, Y0, Y0;   \
	VPSRAD       $16, Y1, Y1;   \
	VPACKSSDW    Y1, Y0, Y0;    \
	VPERMQ       $0xD8, Y6, Y6; \
	VPERMQ       $0xD8, Y7, Y7; \
	VPERMQ       $0xD8, Y0, Y0; \
	VEXTRACTI128 $1, Y6, X2;    \
	VPACKUSWB    X2, X6, X6;    \
	VEXTRACTI128 $1, Y7, X3;    \
	VPACKUSWB    X3, X7, X7;    \
	VEXTRACTI128 $1, Y0, X4;    \
	VPACKUSWB    X4, X0, X0

#define STORE \
	VPCMPEQB   X1, X1, X1;  \
	VPUNPCKLBW X0, X6, X2;  \
	VPUNPCKHBW X0, X6, X3;  \
	VPUNPCKLBW X1, X7, X4;  \
	VPUNPCKHBW X1, X7, X5;  \
	VPUNPCKLWD X4, X2, X8;  \
	VPUNPCKHWD X4, X2, X2;  \
	VPUNPCKLWD X5, X3, X4;  \
	VPUNPCKHWD X5, X3, X3;  \
	VMOVDQU    X8, (DI);    \
	VMOVDQU    X2, 16(DI);  \
	VMOVDQU    X4, 32(DI);  \
	VMOVDQU    X3, 48(DI)

#define KERNEL(LOADC, CSTEP, loop) \
	SETUP;            \
loop:                 \
	LOAD_Y;           \
	LOADC;            \
	CONVERT;          \
	STORE;            \
	ADDQ $16, SI;     \
	ADDQ $CSTEP, R9;  \
	ADDQ $CSTEP, R10; \
	ADDQ $64, DI;     \
	SUBQ $16, CX;     \
	JNZ  loop;        \
	VZEROUPPER;       \
	RET

// func rgbaRowAVX2(dst, y, cb, cr *uint8, n int, m *rgbMatrix)
TEXT ·rgbaRowAVX2(SB), NOSPLIT, $0-48
	KERNEL(LOAD_C1, 16, rgbaRowAVX2loop)

// func rgba2RowAVX2(dst, y, cb, cr *uint8, n int, m *rgbMatrix)
TEXT ·rgba2RowAVX2(SB), NOSPLIT, $0-48
	KERNEL(LOAD_C2, 8, rgba2RowAVX2loop)
