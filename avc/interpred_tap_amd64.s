//go:build amd64 && !noasm

#include "textflag.h"

DATA tapc16<>+0(SB)/8, $0x0010001000100010
DATA tapc16<>+8(SB)/8, $0x0010001000100010
DATA tapc16<>+16(SB)/8, $0x0010001000100010
DATA tapc16<>+24(SB)/8, $0x0010001000100010
GLOBL tapc16<>(SB), RODATA|NOPTR, $32

DATA tapc5<>+0(SB)/8, $0x0005000500050005
DATA tapc5<>+8(SB)/8, $0x0005000500050005
DATA tapc5<>+16(SB)/8, $0x0005000500050005
DATA tapc5<>+24(SB)/8, $0x0005000500050005
GLOBL tapc5<>(SB), RODATA|NOPTR, $32

// TAP6 leaves the six-tap sum of 8.4.2.2.1 in dst, from the six zero-extended
// rows a to f, using tmp. a-5b+20c+20d-5e+f is (a+f) + 5*(4*(c+d) - (b+e)).
#define TAP6(dst, a, b, c, d, e, f, tmp, c5) \
	VPADDW c, d, dst      \
	VPSLLW $2, dst, dst   \
	VPADDW b, e, tmp      \
	VPSUBW tmp, dst, dst  \
	VPMULLW c5, dst, dst  \
	VPADDW a, f, tmp      \
	VPADDW tmp, dst, dst

// TAP6D is TAP6 over thirty-two bit lanes, for the second pass of the centre
// position where the intermediates no longer fit in sixteen bits.
#define TAP6D(dst, a, b, c, d, e, f, tmp, c5) \
	VPADDD c, d, dst      \
	VPSLLD $2, dst, dst   \
	VPADDD b, e, tmp      \
	VPSUBD tmp, dst, dst  \
	VPMULLD c5, dst, dst  \
	VPADDD a, f, tmp      \
	VPADDD tmp, dst, dst

// PACK8 turns eight thirty-two bit lanes into eight clipped samples in the low
// half of dst.
#define PACK8(dst) \
	VPACKSSDW dst, dst, dst \
	VPERMQ    $0x08, dst, dst \
	VPACKUSWB dst, dst, dst

// ROUND turns a six-tap sum into a clipped sample, (v+16)>>5 saturated.
#define ROUND(v, c16) \
	VPADDW c16, v, v \
	VPSRAW $5, v, v

// func mcTapH8AVX2(dst *uint8, dstStride int, src *uint8, srcStride, w, h, avg int)
//
// The horizontal six-tap of 8.4.2.2.1 over a w by h block, averaged with the
// integer sample at avg when that is not negative. w is 4, 8 or 16.
TEXT ·mcTapH8AVX2(SB), NOSPLIT, $0-56
	MOVQ dst+0(FP), DI
	MOVQ dstStride+8(FP), R10
	MOVQ src+16(FP), SI
	MOVQ srcStride+24(FP), R11
	MOVQ w+32(FP), R8
	MOVQ h+40(FP), R9
	MOVQ avg+48(FP), DX

	VMOVDQU tapc16<>(SB), Y15
	VMOVDQU tapc5<>(SB), Y14

	CMPQ R8, $16
	JEQ  h16
	CMPQ R8, $8
	JEQ  h8

	// A four wide block is only guaranteed src[-2] to src[w+2], so its rows
	// are loaded four bytes at a time rather than eight.
h4loop:
	VMOVD -2(SI), X0
	VMOVD -1(SI), X1
	VMOVD (SI), X2
	VMOVD 1(SI), X3
	VMOVD 2(SI), X4
	VMOVD 3(SI), X5

	VPMOVZXBW X0, X0
	VPMOVZXBW X1, X1
	VPMOVZXBW X2, X2
	VPMOVZXBW X3, X3
	VPMOVZXBW X4, X4
	VPMOVZXBW X5, X5

	TAP6(X6, X0, X1, X2, X3, X4, X5, X7, X14)
	ROUND(X6, X15)
	VPACKUSWB X6, X6, X6

	CMPQ DX, $0
	JLT  h4store

	VMOVD (SI)(DX*1), X8
	VPAVGB X8, X6, X6

h4store:
	VMOVD X6, (DI)

	ADDQ R11, SI
	ADDQ R10, DI
	DECQ R9
	JNZ  h4loop

	VZEROUPPER
	RET

h8:
	VPMOVZXBW -2(SI), X0
	VPMOVZXBW -1(SI), X1
	VPMOVZXBW (SI), X2
	VPMOVZXBW 1(SI), X3
	VPMOVZXBW 2(SI), X4
	VPMOVZXBW 3(SI), X5

	TAP6(X6, X0, X1, X2, X3, X4, X5, X7, X14)
	ROUND(X6, X15)
	VPACKUSWB X6, X6, X6

	CMPQ DX, $0
	JLT  h8store

	VMOVQ (SI)(DX*1), X8
	VPAVGB X8, X6, X6

h8store:
	VMOVQ X6, (DI)

	ADDQ R11, SI
	ADDQ R10, DI
	DECQ R9
	JNZ  h8

	VZEROUPPER
	RET

h16:
	VPMOVZXBW -2(SI), Y0
	VPMOVZXBW -1(SI), Y1
	VPMOVZXBW (SI), Y2
	VPMOVZXBW 1(SI), Y3
	VPMOVZXBW 2(SI), Y4
	VPMOVZXBW 3(SI), Y5

	TAP6(Y6, Y0, Y1, Y2, Y3, Y4, Y5, Y7, Y14)
	ROUND(Y6, Y15)
	VPACKUSWB Y6, Y6, Y6
	VPERMQ    $0xd8, Y6, Y6

	CMPQ DX, $0
	JLT  h16store

	VMOVDQU (SI)(DX*1), X8
	VPAVGB  X8, X6, X6

h16store:
	VMOVDQU X6, (DI)

	ADDQ R11, SI
	ADDQ R10, DI
	DECQ R9
	JNZ  h16

	VZEROUPPER
	RET

// func mcTapV8AVX2(dst *uint8, dstStride int, src *uint8, srcStride, w, h, avg int)
//
// The vertical six-tap of 8.4.2.2.1 over a w by h block, averaged with the
// integer sample avg rows away when that is not negative. w is 4, 8 or 16.
TEXT ·mcTapV8AVX2(SB), NOSPLIT, $0-56
	MOVQ dst+0(FP), DI
	MOVQ dstStride+8(FP), R10
	MOVQ src+16(FP), SI
	MOVQ srcStride+24(FP), R11
	MOVQ w+32(FP), R8
	MOVQ h+40(FP), R9
	MOVQ avg+48(FP), DX

	VMOVDQU tapc16<>(SB), Y15
	VMOVDQU tapc5<>(SB), Y14

	MOVQ SI, CX
	MOVQ CX, BX
	SUBQ R11, BX
	MOVQ BX, AX
	SUBQ R11, AX
	LEAQ (CX)(R11*1), R12
	LEAQ (R12)(R11*1), R13
	LEAQ (R13)(R11*1), R14

	MOVQ  DX, R15
	IMULQ R11, R15
	ADDQ  CX, R15

	CMPQ R8, $16
	JEQ  v16
	CMPQ R8, $8
	JEQ  v8

	// A four wide block is only guaranteed its own w samples, so its rows are
	// loaded four bytes at a time rather than eight.
v4:
	VMOVD (AX), X0
	VMOVD (BX), X1
	VMOVD (CX), X2
	VMOVD (R12), X3
	VMOVD (R13), X4
	VMOVD (R14), X5

	VPMOVZXBW X0, X0
	VPMOVZXBW X1, X1
	VPMOVZXBW X2, X2
	VPMOVZXBW X3, X3
	VPMOVZXBW X4, X4
	VPMOVZXBW X5, X5

	TAP6(X6, X0, X1, X2, X3, X4, X5, X7, X14)
	ROUND(X6, X15)
	VPACKUSWB X6, X6, X6

	CMPQ DX, $0
	JLT  v4store

	VMOVD  (R15), X8
	VPAVGB X8, X6, X6

v4store:
	VMOVD X6, (DI)

	ADDQ R11, AX
	ADDQ R11, BX
	ADDQ R11, CX
	ADDQ R11, R12
	ADDQ R11, R13
	ADDQ R11, R14
	ADDQ R11, R15
	ADDQ R10, DI
	DECQ R9
	JNZ  v4

	VZEROUPPER
	RET

v8:
	VPMOVZXBW (AX), X0
	VPMOVZXBW (BX), X1
	VPMOVZXBW (CX), X2
	VPMOVZXBW (R12), X3
	VPMOVZXBW (R13), X4
	VPMOVZXBW (R14), X5

	TAP6(X6, X0, X1, X2, X3, X4, X5, X7, X14)
	ROUND(X6, X15)
	VPACKUSWB X6, X6, X6

	CMPQ DX, $0
	JLT  v8store

	VMOVQ  (R15), X8
	VPAVGB X8, X6, X6

v8store:
	VMOVQ X6, (DI)

	ADDQ R11, AX
	ADDQ R11, BX
	ADDQ R11, CX
	ADDQ R11, R12
	ADDQ R11, R13
	ADDQ R11, R14
	ADDQ R11, R15
	ADDQ R10, DI
	DECQ R9
	JNZ  v8

	VZEROUPPER
	RET

v16:
	VPMOVZXBW (AX), Y0
	VPMOVZXBW (BX), Y1
	VPMOVZXBW (CX), Y2
	VPMOVZXBW (R12), Y3
	VPMOVZXBW (R13), Y4
	VPMOVZXBW (R14), Y5

	TAP6(Y6, Y0, Y1, Y2, Y3, Y4, Y5, Y7, Y14)
	ROUND(Y6, Y15)
	VPACKUSWB Y6, Y6, Y6
	VPERMQ    $0xd8, Y6, Y6

	CMPQ DX, $0
	JLT  v16store

	VMOVDQU (R15), X8
	VPAVGB  X8, X6, X6

v16store:
	VMOVDQU X6, (DI)

	ADDQ R11, AX
	ADDQ R11, BX
	ADDQ R11, CX
	ADDQ R11, R12
	ADDQ R11, R13
	ADDQ R11, R14
	ADDQ R11, R15
	ADDQ R10, DI
	DECQ R9
	JNZ  v16

	VZEROUPPER
	RET

// func mcDiag8AVX2(dst *uint8, dstStride int, src *uint8, srcStride, w, h, dx, dy int)
//
// The diagonal quarter-sample positions of 8.4.2.2.1, the horizontal half
// sample of the row dy below averaged with the vertical half sample of the
// column dx across. w is 4, 8 or 16.
TEXT ·mcDiag8AVX2(SB), NOSPLIT, $0-64
	MOVQ dst+0(FP), DI
	MOVQ dstStride+8(FP), R10
	MOVQ src+16(FP), SI
	MOVQ srcStride+24(FP), R11
	MOVQ w+32(FP), R8
	MOVQ h+40(FP), R9

	VMOVDQU tapc16<>(SB), Y15
	VMOVDQU tapc5<>(SB), Y14

	MOVQ  dy+56(FP), R15
	IMULQ R11, R15
	LEAQ  (SI)(R15*1), BX

	MOVQ dx+48(FP), R15
	LEAQ (SI)(R15*1), DX

	MOVQ DX, CX
	SUBQ R11, CX
	MOVQ CX, AX
	SUBQ R11, AX
	LEAQ (DX)(R11*1), R12
	LEAQ (R12)(R11*1), R13
	LEAQ (R13)(R11*1), R14

	CMPQ R8, $16
	JEQ  d16
	CMPQ R8, $8
	JEQ  d8

	// A four wide block is only guaranteed src[-2] to src[w+2] either way, so
	// its rows are loaded four bytes at a time rather than eight.
d4:
	VMOVD -2(BX), X0
	VMOVD -1(BX), X1
	VMOVD (BX), X2
	VMOVD 1(BX), X3
	VMOVD 2(BX), X4
	VMOVD 3(BX), X5

	VPMOVZXBW X0, X0
	VPMOVZXBW X1, X1
	VPMOVZXBW X2, X2
	VPMOVZXBW X3, X3
	VPMOVZXBW X4, X4
	VPMOVZXBW X5, X5

	TAP6(X6, X0, X1, X2, X3, X4, X5, X8, X14)
	ROUND(X6, X15)
	VPACKUSWB X6, X6, X6

	VMOVD (AX), X0
	VMOVD (CX), X1
	VMOVD (DX), X2
	VMOVD (R12), X3
	VMOVD (R13), X4
	VMOVD (R14), X5

	VPMOVZXBW X0, X0
	VPMOVZXBW X1, X1
	VPMOVZXBW X2, X2
	VPMOVZXBW X3, X3
	VPMOVZXBW X4, X4
	VPMOVZXBW X5, X5

	TAP6(X7, X0, X1, X2, X3, X4, X5, X8, X14)
	ROUND(X7, X15)
	VPACKUSWB X7, X7, X7

	VPAVGB X7, X6, X6
	VMOVD  X6, (DI)

	ADDQ R11, AX
	ADDQ R11, BX
	ADDQ R11, CX
	ADDQ R11, DX
	ADDQ R11, R12
	ADDQ R11, R13
	ADDQ R11, R14
	ADDQ R10, DI
	DECQ R9
	JNZ  d4

	VZEROUPPER
	RET

d8:
	VPMOVZXBW -2(BX), X0
	VPMOVZXBW -1(BX), X1
	VPMOVZXBW (BX), X2
	VPMOVZXBW 1(BX), X3
	VPMOVZXBW 2(BX), X4
	VPMOVZXBW 3(BX), X5

	TAP6(X6, X0, X1, X2, X3, X4, X5, X8, X14)
	ROUND(X6, X15)
	VPACKUSWB X6, X6, X6

	VPMOVZXBW (AX), X0
	VPMOVZXBW (CX), X1
	VPMOVZXBW (DX), X2
	VPMOVZXBW (R12), X3
	VPMOVZXBW (R13), X4
	VPMOVZXBW (R14), X5

	TAP6(X7, X0, X1, X2, X3, X4, X5, X8, X14)
	ROUND(X7, X15)
	VPACKUSWB X7, X7, X7

	VPAVGB X7, X6, X6
	VMOVQ  X6, (DI)

	ADDQ R11, AX
	ADDQ R11, BX
	ADDQ R11, CX
	ADDQ R11, DX
	ADDQ R11, R12
	ADDQ R11, R13
	ADDQ R11, R14
	ADDQ R10, DI
	DECQ R9
	JNZ  d8

	VZEROUPPER
	RET

d16:
	VPMOVZXBW -2(BX), Y0
	VPMOVZXBW -1(BX), Y1
	VPMOVZXBW (BX), Y2
	VPMOVZXBW 1(BX), Y3
	VPMOVZXBW 2(BX), Y4
	VPMOVZXBW 3(BX), Y5

	TAP6(Y6, Y0, Y1, Y2, Y3, Y4, Y5, Y8, Y14)
	ROUND(Y6, Y15)
	VPACKUSWB Y6, Y6, Y6
	VPERMQ    $0xd8, Y6, Y6

	VPMOVZXBW (AX), Y0
	VPMOVZXBW (CX), Y1
	VPMOVZXBW (DX), Y2
	VPMOVZXBW (R12), Y3
	VPMOVZXBW (R13), Y4
	VPMOVZXBW (R14), Y5

	TAP6(Y7, Y0, Y1, Y2, Y3, Y4, Y5, Y8, Y14)
	ROUND(Y7, Y15)
	VPACKUSWB Y7, Y7, Y7
	VPERMQ    $0xd8, Y7, Y7

	VPAVGB  X7, X6, X6
	VMOVDQU X6, (DI)

	ADDQ R11, AX
	ADDQ R11, BX
	ADDQ R11, CX
	ADDQ R11, DX
	ADDQ R11, R12
	ADDQ R11, R13
	ADDQ R11, R14
	ADDQ R10, DI
	DECQ R9
	JNZ  d16

	VZEROUPPER
	RET

DATA tapc512<>+0(SB)/8, $0x0000020000000200
DATA tapc512<>+8(SB)/8, $0x0000020000000200
DATA tapc512<>+16(SB)/8, $0x0000020000000200
DATA tapc512<>+24(SB)/8, $0x0000020000000200
GLOBL tapc512<>(SB), RODATA|NOPTR, $32

DATA tapd5<>+0(SB)/8, $0x0000000500000005
DATA tapd5<>+8(SB)/8, $0x0000000500000005
DATA tapd5<>+16(SB)/8, $0x0000000500000005
DATA tapd5<>+24(SB)/8, $0x0000000500000005
GLOBL tapd5<>(SB), RODATA|NOPTR, $32

// func mcTapHV8AVX2(dst *uint8, dstStride int, src *uint8, srcStride int, inter *int16, avg *uint8, w, h int)
//
// The centre position of 8.4.2.2.1. The horizontal six-tap of every row lands
// unrounded in inter, whose rows are a fixed sixteen samples apart, and the
// vertical six-tap of those needs thirty-two bits. avg is the half sample the
// four positions beside the centre average with, or nil at the centre itself.
// w is 4, 8 or 16.
TEXT ·mcTapHV8AVX2(SB), NOSPLIT, $0-64
	MOVQ dst+0(FP), DI
	MOVQ dstStride+8(FP), R10
	MOVQ src+16(FP), SI
	MOVQ srcStride+24(FP), R11
	MOVQ inter+32(FP), BX
	MOVQ w+48(FP), R8
	MOVQ h+56(FP), R9

	VMOVDQU tapc5<>(SB), Y14

	// The first pass runs from two rows above the block to two below it.
	MOVQ SI, AX
	SUBQ R11, AX
	SUBQ R11, AX

	MOVQ R9, CX
	ADDQ $5, CX

	MOVQ BX, DX

	CMPQ R8, $16
	JEQ  p16
	CMPQ R8, $8
	JEQ  p8

p4:
	VMOVD -2(AX), X0
	VMOVD -1(AX), X1
	VMOVD (AX), X2
	VMOVD 1(AX), X3
	VMOVD 2(AX), X4
	VMOVD 3(AX), X5

	VPMOVZXBW X0, X0
	VPMOVZXBW X1, X1
	VPMOVZXBW X2, X2
	VPMOVZXBW X3, X3
	VPMOVZXBW X4, X4
	VPMOVZXBW X5, X5

	TAP6(X6, X0, X1, X2, X3, X4, X5, X7, X14)
	VMOVQ X6, (DX)

	ADDQ R11, AX
	ADDQ $32, DX
	DECQ CX
	JNZ  p4

	JMP second

p8:
	VPMOVZXBW -2(AX), X0
	VPMOVZXBW -1(AX), X1
	VPMOVZXBW (AX), X2
	VPMOVZXBW 1(AX), X3
	VPMOVZXBW 2(AX), X4
	VPMOVZXBW 3(AX), X5

	TAP6(X6, X0, X1, X2, X3, X4, X5, X7, X14)
	VMOVDQU X6, (DX)

	ADDQ R11, AX
	ADDQ $32, DX
	DECQ CX
	JNZ  p8

	JMP second

p16:
	VPMOVZXBW -2(AX), Y0
	VPMOVZXBW -1(AX), Y1
	VPMOVZXBW (AX), Y2
	VPMOVZXBW 1(AX), Y3
	VPMOVZXBW 2(AX), Y4
	VPMOVZXBW 3(AX), Y5

	TAP6(Y6, Y0, Y1, Y2, Y3, Y4, Y5, Y7, Y14)
	VMOVDQU Y6, (DX)

	ADDQ R11, AX
	ADDQ $32, DX
	DECQ CX
	JNZ  p16

second:
	VMOVDQU tapc512<>(SB), Y15
	VMOVDQU tapd5<>(SB), Y14

	MOVQ avg+40(FP), R13
	MOVQ BX, DX

rowloop:
	MOVQ DX, AX
	MOVQ R8, CX
	MOVQ DI, R12
	MOVQ R13, R14

colloop:
	VPMOVSXWD (AX), Y0
	VPMOVSXWD 32(AX), Y1
	VPMOVSXWD 64(AX), Y2
	VPMOVSXWD 96(AX), Y3
	VPMOVSXWD 128(AX), Y4
	VPMOVSXWD 160(AX), Y5

	TAP6D(Y6, Y0, Y1, Y2, Y3, Y4, Y5, Y7, Y14)
	VPADDD Y15, Y6, Y6
	VPSRAD $10, Y6, Y6
	PACK8(Y6)

	CMPQ R13, $0
	JEQ  colstore

	CMPQ  CX, $4
	JEQ   colavg4
	VMOVQ (R14), X8
	JMP   colavg

colavg4:
	VMOVD (R14), X8

colavg:
	VPAVGB X8, X6, X6

colstore:
	CMPQ CX, $4
	JEQ  col4

	VMOVQ X6, (R12)

	ADDQ $16, AX
	ADDQ $8, R12
	ADDQ $8, R14
	SUBQ $8, CX
	JNZ  colloop

	JMP rowdone

col4:
	VMOVD X6, (R12)

rowdone:
	ADDQ $32, DX
	ADDQ R10, DI

	CMPQ R13, $0
	JEQ  rownext

	ADDQ R8, R13

rownext:
	DECQ R9
	JNZ  rowloop

	VZEROUPPER
	RET
