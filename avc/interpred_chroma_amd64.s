//go:build amd64 && !noasm

#include "textflag.h"

// SPREAD broadcasts the pair of eighth-sample weights lo and hi as bytes, so
// that VPMADDUBSW multiplies each sample pair by them and sums into a word.
// The four weights of 8.4.2.2.2 sum to 64, so 255*64 is the most a lane can
// reach and the signed sixteen bit accumulator cannot overflow.
#define SPREAD(lo, hi, dst) \
	SHLQ       $8, hi     \
	ORQ        hi, lo     \
	MOVQ       lo, X0     \
	VPBROADCASTW X0, dst

// func mcChroma8AVX2(dst *uint8, dstStride int, src *uint8, srcStride, w, h, fx, fy int)
//
// The bilinear eighth-sample filter of 8.4.2.2.2 where neither fraction is
// zero. w is 2, 4 or 8.
TEXT ·mcChroma8AVX2(SB), NOSPLIT, $0-64
	MOVQ dst+0(FP), DI
	MOVQ dstStride+8(FP), R10
	MOVQ src+16(FP), SI
	MOVQ srcStride+24(FP), R11
	MOVQ w+32(FP), R8
	MOVQ h+40(FP), R9
	MOVQ fx+48(FP), AX
	MOVQ fy+56(FP), BX

	MOVQ $8, CX
	SUBQ AX, CX
	MOVQ $8, DX
	SUBQ BX, DX

	// The row weights are (8-fx)(8-fy), fx(8-fy) and (8-fx)fy, fx*fy.
	MOVQ CX, R12
	IMULQ DX, R12
	MOVQ AX, R13
	IMULQ DX, R13
	SPREAD(R12, R13, Y13)

	MOVQ CX, R12
	IMULQ BX, R12
	MOVQ AX, R13
	IMULQ BX, R13
	SPREAD(R12, R13, Y12)

	MOVQ $32, R12
	MOVQ R12, X0
	VPBROADCASTW X0, Y11

	LEAQ (SI)(R11*1), R14

	CMPQ R8, $8
	JEQ  c8
	CMPQ R8, $4
	JEQ  c4

c2:
	MOVWLZX (SI), R12
	MOVQ    R12, X0
	MOVWLZX 1(SI), R12
	MOVQ    R12, X1
	MOVWLZX (R14), R12
	MOVQ    R12, X2
	MOVWLZX 1(R14), R12
	MOVQ    R12, X3

	JMP filter

c4:
	VMOVD (SI), X0
	VMOVD 1(SI), X1
	VMOVD (R14), X2
	VMOVD 1(R14), X3

	JMP filter

c8:
	VMOVQ (SI), X0
	VMOVQ 1(SI), X1
	VMOVQ (R14), X2
	VMOVQ 1(R14), X3

filter:
	VPUNPCKLBW X1, X0, X0
	VPUNPCKLBW X3, X2, X2

	VPMADDUBSW X13, X0, X0
	VPMADDUBSW X12, X2, X2

	VPADDW X2, X0, X0
	VPADDW X11, X0, X0
	VPSRLW $6, X0, X0

	VPACKUSWB X0, X0, X0

	CMPQ R8, $8
	JEQ  store8
	CMPQ R8, $4
	JEQ  store4

	VPEXTRW $0, X0, R12
	MOVW    R12, (DI)

	JMP next

store4:
	VMOVD X0, (DI)

	JMP next

store8:
	VMOVQ X0, (DI)

next:
	ADDQ R11, SI
	ADDQ R11, R14
	ADDQ R10, DI
	DECQ R9
	JNZ  reload

	VZEROUPPER
	RET

reload:
	CMPQ R8, $8
	JEQ  c8
	CMPQ R8, $4
	JEQ  c4

	JMP c2

// func mcLinear8AVX2(dst *uint8, dstStride int, src *uint8, srcStride, step, w, h, f int)
//
// The eighth-sample filter of 8.4.2.2.2 where one fraction is zero, step
// selecting the axis. w is 2, 4 or 8.
TEXT ·mcLinear8AVX2(SB), NOSPLIT, $0-64
	MOVQ dst+0(FP), DI
	MOVQ dstStride+8(FP), R10
	MOVQ src+16(FP), SI
	MOVQ srcStride+24(FP), R11
	MOVQ step+32(FP), R14
	MOVQ w+40(FP), R8
	MOVQ h+48(FP), R9
	MOVQ f+56(FP), AX

	MOVQ $8, CX
	SUBQ AX, CX

	SPREAD(CX, AX, Y13)

	MOVQ $4, R12
	MOVQ R12, X0
	VPBROADCASTW X0, Y11

	LEAQ (SI)(R14*1), R14

	CMPQ R8, $8
	JEQ  l8
	CMPQ R8, $4
	JEQ  l4

l2:
	MOVWLZX (SI), R12
	MOVQ    R12, X0
	MOVWLZX (R14), R12
	MOVQ    R12, X1

	JMP lfilter

l4:
	VMOVD (SI), X0
	VMOVD (R14), X1

	JMP lfilter

l8:
	VMOVQ (SI), X0
	VMOVQ (R14), X1

lfilter:
	VPUNPCKLBW X1, X0, X0

	VPMADDUBSW X13, X0, X0

	VPADDW X11, X0, X0
	VPSRLW $3, X0, X0

	VPACKUSWB X0, X0, X0

	CMPQ R8, $8
	JEQ  lstore8
	CMPQ R8, $4
	JEQ  lstore4

	VPEXTRW $0, X0, R12
	MOVW    R12, (DI)

	JMP lnext

lstore4:
	VMOVD X0, (DI)

	JMP lnext

lstore8:
	VMOVQ X0, (DI)

lnext:
	ADDQ R11, SI
	ADDQ R11, R14
	ADDQ R10, DI
	DECQ R9
	JNZ  lreload

	VZEROUPPER
	RET

lreload:
	CMPQ R8, $8
	JEQ  l8
	CMPQ R8, $4
	JEQ  l4

	JMP l2

#define WPAIR(lo, hi, dst) \
	SHLQ         $16, hi \
	ORQ          hi, lo  \
	MOVQ         lo, X0  \
	VPBROADCASTD X0, dst

#define MADD2(a, b, w, lo, hi) \
	VPUNPCKLWD b, a, lo \
	VPUNPCKHWD b, a, hi \
	VPMADDWD   w, lo, lo \
	VPMADDWD   w, hi, hi

// func mcChroma16AVX2(dst *uint16, dstStride int, src *uint16, srcStride, w, h, fx, fy int)
TEXT ·mcChroma16AVX2(SB), NOSPLIT, $0-64
	MOVQ dst+0(FP), DI
	MOVQ dstStride+8(FP), R10
	SHLQ $1, R10
	MOVQ src+16(FP), SI
	MOVQ srcStride+24(FP), R11
	SHLQ $1, R11
	MOVQ w+32(FP), R8
	MOVQ h+40(FP), R9
	MOVQ fx+48(FP), AX
	MOVQ fy+56(FP), BX

	MOVQ $8, CX
	SUBQ AX, CX
	MOVQ $8, DX
	SUBQ BX, DX

	MOVQ  CX, R12
	IMULQ DX, R12
	MOVQ  AX, R13
	IMULQ DX, R13
	WPAIR(R12, R13, X13)

	MOVQ  CX, R12
	IMULQ BX, R12
	MOVQ  AX, R13
	IMULQ BX, R13
	WPAIR(R12, R13, X12)

	MOVQ         $32, R12
	MOVQ         R12, X0
	VPBROADCASTD X0, X11

	LEAQ (SI)(R11*1), R14

	CMPQ R8, $8
	JEQ  k8
	CMPQ R8, $4
	JEQ  k4

k2:
	VMOVD (SI), X0
	VMOVD 2(SI), X1
	VMOVD (R14), X2
	VMOVD 2(R14), X3
	JMP   kfilter

k4:
	VMOVQ (SI), X0
	VMOVQ 2(SI), X1
	VMOVQ (R14), X2
	VMOVQ 2(R14), X3
	JMP   kfilter

k8:
	VMOVDQU (SI), X0
	VMOVDQU 2(SI), X1
	VMOVDQU (R14), X2
	VMOVDQU 2(R14), X3

kfilter:
	MADD2(X0, X1, X13, X4, X5)
	MADD2(X2, X3, X12, X6, X7)

	VPADDD    X6, X4, X4
	VPADDD    X7, X5, X5
	VPADDD    X11, X4, X4
	VPADDD    X11, X5, X5
	VPSRLD    $6, X4, X4
	VPSRLD    $6, X5, X5
	VPACKUSDW X5, X4, X4

	CMPQ R8, $8
	JEQ  kstore8
	CMPQ R8, $4
	JEQ  kstore4

	VMOVD X4, (DI)
	JMP   knext

kstore4:
	VMOVQ X4, (DI)
	JMP   knext

kstore8:
	VMOVDQU X4, (DI)

knext:
	ADDQ R11, SI
	ADDQ R11, R14
	ADDQ R10, DI
	DECQ R9
	JZ   kdone

	CMPQ R8, $8
	JEQ  k8
	CMPQ R8, $4
	JEQ  k4
	JMP  k2

kdone:
	RET

// func mcLinear16AVX2(dst *uint16, dstStride int, src *uint16, srcStride, step, w, h, f int)
TEXT ·mcLinear16AVX2(SB), NOSPLIT, $0-64
	MOVQ dst+0(FP), DI
	MOVQ dstStride+8(FP), R10
	SHLQ $1, R10
	MOVQ src+16(FP), SI
	MOVQ srcStride+24(FP), R11
	SHLQ $1, R11
	MOVQ step+32(FP), R14
	MOVQ w+40(FP), R8
	MOVQ h+48(FP), R9
	MOVQ f+56(FP), AX

	MOVQ $8, CX
	SUBQ AX, CX
	WPAIR(CX, AX, X13)

	MOVQ         $4, R12
	MOVQ         R12, X0
	VPBROADCASTD X0, X11

	LEAQ (SI)(R14*2), R14

	CMPQ R8, $8
	JEQ  m8
	CMPQ R8, $4
	JEQ  m4

m2:
	VMOVD (SI), X0
	VMOVD (R14), X1
	JMP   mfilter

m4:
	VMOVQ (SI), X0
	VMOVQ (R14), X1
	JMP   mfilter

m8:
	VMOVDQU (SI), X0
	VMOVDQU (R14), X1

mfilter:
	MADD2(X0, X1, X13, X4, X5)

	VPADDD    X11, X4, X4
	VPADDD    X11, X5, X5
	VPSRLD    $3, X4, X4
	VPSRLD    $3, X5, X5
	VPACKUSDW X5, X4, X4

	CMPQ R8, $8
	JEQ  mstore8
	CMPQ R8, $4
	JEQ  mstore4

	VMOVD X4, (DI)
	JMP   mnext

mstore4:
	VMOVQ X4, (DI)
	JMP   mnext

mstore8:
	VMOVDQU X4, (DI)

mnext:
	ADDQ R11, SI
	ADDQ R11, R14
	ADDQ R10, DI
	DECQ R9
	JZ   mdone

	CMPQ R8, $8
	JEQ  m8
	CMPQ R8, $4
	JEQ  m4
	JMP  m2

mdone:
	RET
