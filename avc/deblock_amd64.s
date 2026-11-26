//go:build amd64 && !noasm

#include "textflag.h"

DATA tcSpread<>+0x00(SB)/8, $0x0100010001000100
DATA tcSpread<>+0x08(SB)/8, $0x0302030203020302
DATA tcSpread<>+0x10(SB)/8, $0x0504050405040504
DATA tcSpread<>+0x18(SB)/8, $0x0706070607060706
GLOBL tcSpread<>(SB), RODATA|NOPTR, $32

#define SETUP \
	MOVL         alpha+24(FP), AX  \
	MOVL         AX, X6            \
	VPBROADCASTW X6, Y6            \
	MOVL         beta+28(FP), AX   \
	MOVL         AX, X7            \
	VPBROADCASTW X7, Y7            \
	VPBROADCASTQ tc0+16(FP), Y8    \
	VPSHUFB      tcSpread<>(SB), Y8, Y8

#define FILTER \
	VPSUBW   Y3, Y2, Y9                         \
	VPABSW   Y9, Y9                             \
	VPCMPGTW Y9, Y6, Y9                         \
	VPSUBW   Y2, Y1, Y12                        \
	VPABSW   Y12, Y12                           \
	VPCMPGTW Y12, Y7, Y12                       \
	VPAND    Y12, Y9, Y9                        \
	VPSUBW   Y3, Y4, Y12                        \
	VPABSW   Y12, Y12                           \
	VPCMPGTW Y12, Y7, Y12                       \
	VPAND    Y12, Y9, Y9                        \
	VPCMPEQW Y15, Y15, Y15                      \
	VPCMPGTW Y15, Y8, Y12                       \
	VPAND    Y12, Y9, Y9                        \
	VPSUBW   Y2, Y0, Y10                        \
	VPABSW   Y10, Y10                           \
	VPCMPGTW Y10, Y7, Y10                       \
	VPSUBW   Y3, Y5, Y11                        \
	VPABSW   Y11, Y11                           \
	VPCMPGTW Y11, Y7, Y11                       \
	VPSRLW $15, Y15, Y6 \
	VPXOR  Y7, Y7, Y7 \
	VPSUBW Y10, Y8, Y12                         \
	VPSUBW Y11, Y12, Y12 \
	VPSUBW  Y2, Y3, Y13                         \
	VPSLLW  $2, Y13, Y13                        \
	VPSUBW  Y4, Y1, Y14                         \
	VPADDW  Y14, Y13, Y13                       \
	VPSLLW  $2, Y6, Y14                         \
	VPADDW  Y14, Y13, Y13                       \
	VPSRAW  $3, Y13, Y13                        \
	VPMINSW Y12, Y13, Y13                       \
	VPSUBW  Y12, Y7, Y14                        \
	VPMAXSW Y14, Y13, Y13 \
	VPADDW Y3, Y2, Y14                          \
	VPADDW Y6, Y14, Y14                         \
	VPSRAW $1, Y14, Y14 \
	VPSUBW Y8, Y7, Y15 \
	VPADDW    Y14, Y0, Y12                      \
	VPSLLW    $1, Y1, Y0                        \
	VPSUBW    Y0, Y12, Y12                      \
	VPSRAW    $1, Y12, Y12                      \
	VPMINSW   Y8, Y12, Y12                      \
	VPMAXSW   Y15, Y12, Y12                     \
	VPADDW    Y1, Y12, Y12                      \
	VPAND     Y9, Y10, Y10                      \
	VPBLENDVB Y10, Y12, Y1, Y1                  \
	VPADDW    Y14, Y5, Y12                      \
	VPSLLW    $1, Y4, Y5                        \
	VPSUBW    Y5, Y12, Y12                      \
	VPSRAW    $1, Y12, Y12                      \
	VPMINSW   Y8, Y12, Y12                      \
	VPMAXSW   Y15, Y12, Y12                     \
	VPADDW    Y4, Y12, Y12                      \
	VPAND     Y9, Y11, Y11                      \
	VPBLENDVB Y11, Y12, Y4, Y4                  \
	VPADDW    Y13, Y2, Y12                      \
	VPBLENDVB Y9, Y12, Y2, Y2                   \
	VPSUBW    Y13, Y3, Y12                      \
	VPBLENDVB Y9, Y12, Y3, Y3                  


// func deblockLumaRowAVX2(pix *uint8, stride int, tc0 uint64, alpha, beta int32)
//
// The bS below four filter of 8.7.2.3 over the sixteen samples of one edge
// between rows, with one tc0 per 4x4 group and -1 for a group to leave alone.
TEXT ·deblockLumaRowAVX2(SB), NOSPLIT, $0-32
	MOVQ pix+0(FP), DI
	MOVQ stride+8(FP), SI

	MOVQ DI, R8
	SUBQ SI, R8            // p0
	MOVQ R8, R9
	SUBQ SI, R9            // p1
	MOVQ R9, R10
	SUBQ SI, R10           // p2

	LEAQ (DI)(SI*1), R11   // q1
	LEAQ (DI)(SI*2), R12   // q2

	VPMOVZXBW (R10), Y0
	VPMOVZXBW (R9), Y1
	VPMOVZXBW (R8), Y2
	VPMOVZXBW (DI), Y3
	VPMOVZXBW (R11), Y4
	VPMOVZXBW (R12), Y5

	SETUP

	FILTER

	VPACKUSWB Y1, Y1, Y1
	VPERMQ    $0xd8, Y1, Y1
	VMOVDQU   X1, (R9)

	VPACKUSWB Y2, Y2, Y2
	VPERMQ    $0xd8, Y2, Y2
	VMOVDQU   X2, (R8)

	VPACKUSWB Y3, Y3, Y3
	VPERMQ    $0xd8, Y3, Y3
	VMOVDQU   X3, (DI)

	VPACKUSWB Y4, Y4, Y4
	VPERMQ    $0xd8, Y4, Y4
	VMOVDQU   X4, (R11)

	VZEROUPPER
	RET

// func deblockLumaColAVX2(pix *uint8, stride int, tc0 uint64, alpha, beta int32)
//
// The same filter over an edge between columns. The eight samples of a line
// lie along a row and the sixteen lines down a column, so they are transposed
// in and the four that change transposed back out.
TEXT ·deblockLumaColAVX2(SB), NOSPLIT, $0-32
	MOVQ pix+0(FP), DI
	MOVQ stride+8(FP), SI

	LEAQ -4(DI), DX

	MOVQ (DX), X0
	MOVQ (DX)(SI*1), X1
	LEAQ (DX)(SI*2), AX
	MOVQ (AX), X2
	MOVQ (AX)(SI*1), X3
	LEAQ (AX)(SI*2), AX
	MOVQ (AX), X4
	MOVQ (AX)(SI*1), X5
	LEAQ (AX)(SI*2), AX
	MOVQ (AX), X6
	MOVQ (AX)(SI*1), X7
	LEAQ (AX)(SI*2), AX

	PUNPCKLBW X1, X0
	PUNPCKLBW X3, X2
	PUNPCKLBW X5, X4
	PUNPCKLBW X7, X6

	MOVOU     X0, X1
	PUNPCKLWL X2, X0
	PUNPCKHWL X2, X1
	MOVOU     X4, X5
	PUNPCKLWL X6, X4
	PUNPCKHWL X6, X5

	MOVOU     X0, X12
	PUNPCKLLQ X4, X12
	MOVOU     X0, X13
	PUNPCKHLQ X4, X13
	MOVOU     X1, X14
	PUNPCKLLQ X5, X14
	MOVOU     X1, X15
	PUNPCKHLQ X5, X15

	MOVQ (AX), X0
	MOVQ (AX)(SI*1), X1
	LEAQ (AX)(SI*2), AX
	MOVQ (AX), X2
	MOVQ (AX)(SI*1), X3
	LEAQ (AX)(SI*2), AX
	MOVQ (AX), X4
	MOVQ (AX)(SI*1), X5
	LEAQ (AX)(SI*2), AX
	MOVQ (AX), X6
	MOVQ (AX)(SI*1), X7

	PUNPCKLBW X1, X0
	PUNPCKLBW X3, X2
	PUNPCKLBW X5, X4
	PUNPCKLBW X7, X6

	MOVOU     X0, X1
	PUNPCKLWL X2, X0
	PUNPCKHWL X2, X1
	MOVOU     X4, X5
	PUNPCKLWL X6, X4
	PUNPCKHWL X6, X5

	MOVOU     X0, X2
	PUNPCKLLQ X4, X0
	PUNPCKHLQ X4, X2
	MOVOU     X1, X3
	PUNPCKLLQ X5, X1
	PUNPCKHLQ X5, X3

	MOVOU      X12, X8
	PUNPCKHQDQ X0, X8
	MOVOU      X13, X9
	PUNPCKLQDQ X2, X9
	MOVOU      X13, X10
	PUNPCKHQDQ X2, X10
	MOVOU      X14, X11
	PUNPCKLQDQ X1, X11
	MOVOU      X14, X12
	PUNPCKHQDQ X1, X12
	MOVOU      X15, X13
	PUNPCKLQDQ X3, X13

	VPMOVZXBW X8, Y0
	VPMOVZXBW X9, Y1
	VPMOVZXBW X10, Y2
	VPMOVZXBW X11, Y3
	VPMOVZXBW X12, Y4
	VPMOVZXBW X13, Y5

	SETUP

	FILTER

	VPACKUSWB Y1, Y1, Y1
	VPERMQ    $0xd8, Y1, Y1
	VPACKUSWB Y2, Y2, Y2
	VPERMQ    $0xd8, Y2, Y2
	VPACKUSWB Y3, Y3, Y3
	VPERMQ    $0xd8, Y3, Y3
	VPACKUSWB Y4, Y4, Y4
	VPERMQ    $0xd8, Y4, Y4

	VZEROUPPER

	MOVOU     X1, X5
	PUNPCKLBW X2, X5
	MOVOU     X1, X6
	PUNPCKHBW X2, X6
	MOVOU     X3, X7
	PUNPCKLBW X4, X7
	MOVOU     X3, X8
	PUNPCKHBW X4, X8

	MOVOU     X5, X0
	PUNPCKLWL X7, X0
	MOVOU     X5, X1
	PUNPCKHWL X7, X1
	MOVOU     X6, X2
	PUNPCKLWL X8, X2
	MOVOU     X6, X3
	PUNPCKHWL X8, X3

	LEAQ -2(DI), DX

	MOVL   X0, (DX)
	PSRLDQ $4, X0
	MOVL   X0, (DX)(SI*1)
	PSRLDQ $4, X0
	LEAQ   (DX)(SI*2), DX
	MOVL   X0, (DX)
	PSRLDQ $4, X0
	MOVL   X0, (DX)(SI*1)
	LEAQ   (DX)(SI*2), DX

	MOVL   X1, (DX)
	PSRLDQ $4, X1
	MOVL   X1, (DX)(SI*1)
	PSRLDQ $4, X1
	LEAQ   (DX)(SI*2), DX
	MOVL   X1, (DX)
	PSRLDQ $4, X1
	MOVL   X1, (DX)(SI*1)
	LEAQ   (DX)(SI*2), DX

	MOVL   X2, (DX)
	PSRLDQ $4, X2
	MOVL   X2, (DX)(SI*1)
	PSRLDQ $4, X2
	LEAQ   (DX)(SI*2), DX
	MOVL   X2, (DX)
	PSRLDQ $4, X2
	MOVL   X2, (DX)(SI*1)
	LEAQ   (DX)(SI*2), DX

	MOVL   X3, (DX)
	PSRLDQ $4, X3
	MOVL   X3, (DX)(SI*1)
	PSRLDQ $4, X3
	LEAQ   (DX)(SI*2), DX
	MOVL   X3, (DX)
	PSRLDQ $4, X3
	MOVL   X3, (DX)(SI*1)

	RET

DATA tcPairs<>+0x00(SB)/8, $0x0302030201000100
DATA tcPairs<>+0x08(SB)/8, $0x0706070605040504
GLOBL tcPairs<>(SB), RODATA|NOPTR, $16

DATA transp4<>+0x00(SB)/8, $0x0d0905010c080400
DATA transp4<>+0x08(SB)/8, $0x0f0b07030e0a0602
GLOBL transp4<>(SB), RODATA|NOPTR, $16

// CHROMA is 8.7.2.3 for chroma over eight lines. X0 to X3 hold p1, p0, q0 and
// q1, and X1 and X2 come back filtered; X4 is alpha, X5 beta and X6 the tc of
// each group, -1 to leave a group alone and -2 for bS four.
#define CHROMA \
	VPSUBW    X2, X1, X7    \
	VPABSW    X7, X7        \
	VPCMPGTW  X7, X4, X7    \
	VPSUBW    X1, X0, X8    \
	VPABSW    X8, X8        \
	VPCMPGTW  X8, X5, X8    \
	VPAND     X8, X7, X7    \
	VPSUBW    X2, X3, X8    \
	VPABSW    X8, X8        \
	VPCMPGTW  X8, X5, X8    \
	VPAND     X8, X7, X7    \
	VPCMPEQW  X9, X9, X9    \
	VPCMPGTW  X9, X6, X10   \
	VPADDW    X9, X9, X11   \
	VPCMPEQW  X11, X6, X11  \
	VPAND     X7, X10, X10  \
	VPAND     X7, X11, X11  \
	VPSRLW    $15, X9, X14  \
	VPSUBW    X1, X2, X12   \
	VPSLLW    $2, X12, X12  \
	VPSUBW    X3, X0, X13   \
	VPADDW    X13, X12, X12 \
	VPSLLW    $2, X14, X15  \
	VPADDW    X15, X12, X12 \
	VPSRAW    $3, X12, X12  \
	VPMINSW   X6, X12, X12  \
	VPXOR     X15, X15, X15 \
	VPSUBW    X6, X15, X13  \
	VPMAXSW   X13, X12, X12 \
	VPADDW    X12, X1, X13  \
	VPSUBW    X12, X2, X12  \
	VPSLLW    $1, X14, X4   \
	VPSLLW    $1, X0, X15   \
	VPADDW    X1, X15, X15  \
	VPADDW    X3, X15, X15  \
	VPADDW    X4, X15, X15  \
	VPSRAW    $2, X15, X15  \
	VPSLLW    $1, X3, X5    \
	VPADDW    X2, X5, X5    \
	VPADDW    X0, X5, X5    \
	VPADDW    X4, X5, X5    \
	VPSRAW    $2, X5, X5    \
	VPBLENDVB X10, X13, X1, X1 \
	VPBLENDVB X11, X15, X1, X1 \
	VPBLENDVB X10, X12, X2, X2 \
	VPBLENDVB X11, X5, X2, X2

#define CHROMASETUP \
	MOVL         alpha+24(FP), AX \
	MOVL         AX, X4           \
	VPBROADCASTW X4, X4           \
	MOVL         beta+28(FP), AX  \
	MOVL         AX, X5           \
	VPBROADCASTW X5, X5           \
	VPBROADCASTQ tc+16(FP), X6    \
	VPSHUFB      tcPairs<>(SB), X6, X6

// func deblockChromaRowAVX2(pix *uint8, stride int, tc uint64, alpha, beta int32)
//
// 8.7.2.3 for chroma over the eight samples of one edge between rows.
TEXT ·deblockChromaRowAVX2(SB), NOSPLIT, $0-32
	MOVQ pix+0(FP), DI
	MOVQ stride+8(FP), SI

	MOVQ DI, R8
	SUBQ SI, R8
	MOVQ R8, R9
	SUBQ SI, R9

	LEAQ (DI)(SI*1), R10

	VPMOVZXBW (R9), X0
	VPMOVZXBW (R8), X1
	VPMOVZXBW (DI), X2
	VPMOVZXBW (R10), X3

	CHROMASETUP

	CHROMA

	VPACKUSWB X1, X1, X1
	MOVQ      X1, (R8)
	VPACKUSWB X2, X2, X2
	MOVQ      X2, (DI)

	RET

// func deblockChromaColAVX2(pix *uint8, stride int, tc uint64, alpha, beta int32)
//
// The same over an edge between columns, where the four samples of a line lie
// along a row.
TEXT ·deblockChromaColAVX2(SB), NOSPLIT, $0-32
	MOVQ pix+0(FP), DI
	MOVQ stride+8(FP), SI

	LEAQ -2(DI), DX

	MOVL      (DX), X0
	MOVL      (DX)(SI*1), X1
	PUNPCKLLQ X1, X0
	LEAQ      (DX)(SI*2), AX
	MOVL      (AX), X2
	MOVL      (AX)(SI*1), X3
	PUNPCKLLQ X3, X2
	PUNPCKLQDQ X2, X0
	LEAQ      (AX)(SI*2), AX

	MOVL      (AX), X1
	MOVL      (AX)(SI*1), X2
	PUNPCKLLQ X2, X1
	LEAQ      (AX)(SI*2), AX
	MOVL      (AX), X3
	MOVL      (AX)(SI*1), X7
	PUNPCKLLQ X7, X3
	PUNPCKLQDQ X3, X1

	VPSHUFB transp4<>(SB), X0, X0
	VPSHUFB transp4<>(SB), X1, X1

	MOVOU     X0, X2
	PUNPCKLLQ X1, X2
	PUNPCKHLQ X1, X0

	VPMOVZXBW X2, X8
	PSRLDQ    $8, X2
	VPMOVZXBW X2, X9
	VPMOVZXBW X0, X10
	PSRLDQ    $8, X0
	VPMOVZXBW X0, X11

	MOVOU X8, X0
	MOVOU X9, X1
	MOVOU X10, X2
	MOVOU X11, X3

	CHROMASETUP

	CHROMA

	VPACKUSWB X0, X0, X0
	VPACKUSWB X1, X1, X1
	VPACKUSWB X2, X2, X2
	VPACKUSWB X3, X3, X3

	PUNPCKLBW X1, X0
	PUNPCKLBW X3, X2

	MOVOU     X0, X4
	PUNPCKLWL X2, X4
	PUNPCKHWL X2, X0

	LEAQ -2(DI), DX

	MOVL   X4, (DX)
	PSRLDQ $4, X4
	MOVL   X4, (DX)(SI*1)
	PSRLDQ $4, X4
	LEAQ   (DX)(SI*2), DX
	MOVL   X4, (DX)
	PSRLDQ $4, X4
	MOVL   X4, (DX)(SI*1)
	LEAQ   (DX)(SI*2), DX

	MOVL   X0, (DX)
	PSRLDQ $4, X0
	MOVL   X0, (DX)(SI*1)
	PSRLDQ $4, X0
	LEAQ   (DX)(SI*2), DX
	MOVL   X0, (DX)
	PSRLDQ $4, X0
	MOVL   X0, (DX)(SI*1)

	RET

DATA wtwo<>+0x00(SB)/8, $0x0002000200020002
DATA wtwo<>+0x08(SB)/8, $0x0002000200020002
DATA wtwo<>+0x10(SB)/8, $0x0002000200020002
DATA wtwo<>+0x18(SB)/8, $0x0002000200020002
GLOBL wtwo<>(SB), RODATA|NOPTR, $32

DATA wfour<>+0x00(SB)/8, $0x0004000400040004
DATA wfour<>+0x08(SB)/8, $0x0004000400040004
DATA wfour<>+0x10(SB)/8, $0x0004000400040004
DATA wfour<>+0x18(SB)/8, $0x0004000400040004
GLOBL wfour<>(SB), RODATA|NOPTR, $32

// STRONG is the bS four filter of 8.7.2.3 over sixteen lines. Y0 to Y7 hold p3
// to q3 and Y1 to Y6 come back filtered; Y8 is alpha and Y9 beta, and both are
// spent.
#define STRONG \
	VPSUBW    Y4, Y3, Y10                \
	VPABSW    Y10, Y10                   \
	VPCMPGTW  Y10, Y8, Y11               \
	VPSRAW    $2, Y8, Y12                \
	VPADDW    wtwo<>(SB), Y12, Y12       \
	VPCMPGTW  Y10, Y12, Y12              \
	VPSUBW    Y3, Y2, Y10                \
	VPABSW    Y10, Y10                   \
	VPCMPGTW  Y10, Y9, Y10               \
	VPAND     Y10, Y11, Y11              \
	VPSUBW    Y4, Y5, Y10                \
	VPABSW    Y10, Y10                   \
	VPCMPGTW  Y10, Y9, Y10               \
	VPAND     Y10, Y11, Y11              \
	VPAND     Y11, Y12, Y12              \
	VPSUBW    Y3, Y1, Y10                \
	VPABSW    Y10, Y10                   \
	VPCMPGTW  Y10, Y9, Y10               \
	VPAND     Y12, Y10, Y10              \
	VPSUBW    Y4, Y6, Y15                \
	VPABSW    Y15, Y15                   \
	VPCMPGTW  Y15, Y9, Y15               \
	VPAND     Y12, Y15, Y15              \
	VPADDW    Y3, Y2, Y8                 \
	VPADDW    Y4, Y8, Y8                 \
	VPADDW    Y4, Y5, Y9                 \
	VPADDW    Y3, Y9, Y9                 \
	VPADDW    Y8, Y8, Y12                \
	VPADDW    Y1, Y12, Y12               \
	VPADDW    Y5, Y12, Y12               \
	VPADDW    wfour<>(SB), Y12, Y12      \
	VPSRAW    $3, Y12, Y12               \
	VPSLLW    $1, Y2, Y13                \
	VPADDW    Y3, Y13, Y13               \
	VPADDW    Y5, Y13, Y13               \
	VPADDW    wtwo<>(SB), Y13, Y13       \
	VPSRAW    $2, Y13, Y13               \
	VPBLENDVB Y10, Y12, Y13, Y12         \
	VPBLENDVB Y11, Y12, Y3, Y12          \
	VPADDW    Y9, Y9, Y13                \
	VPADDW    Y6, Y13, Y13               \
	VPADDW    Y2, Y13, Y13               \
	VPADDW    wfour<>(SB), Y13, Y13      \
	VPSRAW    $3, Y13, Y13               \
	VPSLLW    $1, Y5, Y14                \
	VPADDW    Y4, Y14, Y14               \
	VPADDW    Y2, Y14, Y14               \
	VPADDW    wtwo<>(SB), Y14, Y14       \
	VPSRAW    $2, Y14, Y14               \
	VPBLENDVB Y15, Y13, Y14, Y13         \
	VPBLENDVB Y11, Y13, Y4, Y13          \
	VPADDW    Y1, Y8, Y14                \
	VPADDW    wtwo<>(SB), Y14, Y14       \
	VPSRAW    $2, Y14, Y14               \
	VPBLENDVB Y10, Y14, Y2, Y2           \
	VPADDW    Y6, Y9, Y14                \
	VPADDW    wtwo<>(SB), Y14, Y14       \
	VPSRAW    $2, Y14, Y14               \
	VPBLENDVB Y15, Y14, Y5, Y5           \
	VPSLLW    $1, Y0, Y14                \
	VPADDW    Y1, Y14, Y14               \
	VPADDW    Y1, Y14, Y14               \
	VPADDW    Y1, Y14, Y14               \
	VPADDW    Y8, Y14, Y14               \
	VPADDW    wfour<>(SB), Y14, Y14      \
	VPSRAW    $3, Y14, Y14               \
	VPBLENDVB Y10, Y14, Y1, Y1           \
	VPSLLW    $1, Y7, Y14                \
	VPADDW    Y6, Y14, Y14               \
	VPADDW    Y6, Y14, Y14               \
	VPADDW    Y6, Y14, Y14               \
	VPADDW    Y9, Y14, Y14               \
	VPADDW    wfour<>(SB), Y14, Y14      \
	VPSRAW    $3, Y14, Y14               \
	VPBLENDVB Y15, Y14, Y6, Y6           \
	VMOVDQU   Y12, Y3                    \
	VMOVDQU   Y13, Y4

#define STRONGSETUP \
	MOVL         alpha+16(FP), AX \
	MOVL         AX, X8           \
	VPBROADCASTW X8, Y8           \
	MOVL         beta+20(FP), AX  \
	MOVL         AX, X9           \
	VPBROADCASTW X9, Y9

#define PACKSTORE(Y, X, addr) \
	VPACKUSWB Y, Y, Y   \
	VPERMQ    $0xd8, Y, Y \
	VMOVDQU   X, addr

// func deblockLumaRowStrongAVX2(pix *uint8, stride int, alpha, beta int32)
//
// The bS four filter of 8.7.2.3 over the sixteen samples of one edge between
// rows.
TEXT ·deblockLumaRowStrongAVX2(SB), NOSPLIT, $0-24
	MOVQ pix+0(FP), DI
	MOVQ stride+8(FP), SI

	MOVQ DI, R8
	SUBQ SI, R8
	MOVQ R8, R9
	SUBQ SI, R9
	MOVQ R9, R10
	SUBQ SI, R10
	MOVQ R10, R11
	SUBQ SI, R11

	LEAQ (DI)(SI*1), R12
	LEAQ (DI)(SI*2), R13
	LEAQ (R13)(SI*1), R14

	VPMOVZXBW (R11), Y0
	VPMOVZXBW (R10), Y1
	VPMOVZXBW (R9), Y2
	VPMOVZXBW (R8), Y3
	VPMOVZXBW (DI), Y4
	VPMOVZXBW (R12), Y5
	VPMOVZXBW (R13), Y6
	VPMOVZXBW (R14), Y7

	STRONGSETUP

	STRONG

	PACKSTORE(Y1, X1, (R10))
	PACKSTORE(Y2, X2, (R9))
	PACKSTORE(Y3, X3, (R8))
	PACKSTORE(Y4, X4, (DI))
	PACKSTORE(Y5, X5, (R12))
	PACKSTORE(Y6, X6, (R13))

	VZEROUPPER
	RET

#define ROW2(V, addr0, addr1) \
	MOVQ       V, addr0 \
	PUNPCKHQDQ V, V     \
	MOVQ       V, addr1

// func deblockLumaColStrongAVX2(pix *uint8, stride int, alpha, beta int32)
//
// The bS four filter over an edge between columns, with all eight samples of a
// line transposed in and back out; p3 and q3 go back unchanged.
TEXT ·deblockLumaColStrongAVX2(SB), NOSPLIT, $0-24
	MOVQ pix+0(FP), DI
	MOVQ stride+8(FP), SI

	LEAQ -4(DI), DX

	MOVQ (DX), X0
	MOVQ (DX)(SI*1), X1
	LEAQ (DX)(SI*2), AX
	MOVQ (AX), X2
	MOVQ (AX)(SI*1), X3
	LEAQ (AX)(SI*2), AX
	MOVQ (AX), X4
	MOVQ (AX)(SI*1), X5
	LEAQ (AX)(SI*2), AX
	MOVQ (AX), X6
	MOVQ (AX)(SI*1), X7
	LEAQ (AX)(SI*2), AX

	PUNPCKLBW X1, X0
	PUNPCKLBW X3, X2
	PUNPCKLBW X5, X4
	PUNPCKLBW X7, X6

	MOVOU     X0, X1
	PUNPCKLWL X2, X0
	PUNPCKHWL X2, X1
	MOVOU     X4, X5
	PUNPCKLWL X6, X4
	PUNPCKHWL X6, X5

	MOVOU     X0, X12
	PUNPCKLLQ X4, X12
	MOVOU     X0, X13
	PUNPCKHLQ X4, X13
	MOVOU     X1, X14
	PUNPCKLLQ X5, X14
	MOVOU     X1, X15
	PUNPCKHLQ X5, X15

	MOVQ (AX), X0
	MOVQ (AX)(SI*1), X1
	LEAQ (AX)(SI*2), AX
	MOVQ (AX), X2
	MOVQ (AX)(SI*1), X3
	LEAQ (AX)(SI*2), AX
	MOVQ (AX), X4
	MOVQ (AX)(SI*1), X5
	LEAQ (AX)(SI*2), AX
	MOVQ (AX), X6
	MOVQ (AX)(SI*1), X7

	PUNPCKLBW X1, X0
	PUNPCKLBW X3, X2
	PUNPCKLBW X5, X4
	PUNPCKLBW X7, X6

	MOVOU     X0, X1
	PUNPCKLWL X2, X0
	PUNPCKHWL X2, X1
	MOVOU     X4, X5
	PUNPCKLWL X6, X4
	PUNPCKHWL X6, X5

	MOVOU     X0, X2
	PUNPCKLLQ X4, X0
	PUNPCKHLQ X4, X2
	MOVOU     X1, X3
	PUNPCKLLQ X5, X1
	PUNPCKHLQ X5, X3

	MOVOU      X12, X8
	PUNPCKLQDQ X0, X8
	MOVOU      X12, X9
	PUNPCKHQDQ X0, X9
	MOVOU      X13, X10
	PUNPCKLQDQ X2, X10
	MOVOU      X13, X11
	PUNPCKHQDQ X2, X11
	MOVOU      X14, X12
	PUNPCKLQDQ X1, X12
	MOVOU      X14, X13
	PUNPCKHQDQ X1, X13
	MOVOU      X15, X14
	PUNPCKLQDQ X3, X14
	PUNPCKHQDQ X3, X15

	VPMOVZXBW X8, Y0
	VPMOVZXBW X9, Y1
	VPMOVZXBW X10, Y2
	VPMOVZXBW X11, Y3
	VPMOVZXBW X12, Y4
	VPMOVZXBW X13, Y5
	VPMOVZXBW X14, Y6
	VPMOVZXBW X15, Y7

	STRONGSETUP

	STRONG

	VPACKUSWB Y0, Y0, Y0
	VPERMQ    $0xd8, Y0, Y0
	VPACKUSWB Y1, Y1, Y1
	VPERMQ    $0xd8, Y1, Y1
	VPACKUSWB Y2, Y2, Y2
	VPERMQ    $0xd8, Y2, Y2
	VPACKUSWB Y3, Y3, Y3
	VPERMQ    $0xd8, Y3, Y3
	VPACKUSWB Y4, Y4, Y4
	VPERMQ    $0xd8, Y4, Y4
	VPACKUSWB Y5, Y5, Y5
	VPERMQ    $0xd8, Y5, Y5
	VPACKUSWB Y6, Y6, Y6
	VPERMQ    $0xd8, Y6, Y6
	VPACKUSWB Y7, Y7, Y7
	VPERMQ    $0xd8, Y7, Y7

	VZEROUPPER

	MOVOU     X0, X8
	PUNPCKLBW X1, X8
	MOVOU     X2, X9
	PUNPCKLBW X3, X9
	MOVOU     X4, X10
	PUNPCKLBW X5, X10
	MOVOU     X6, X11
	PUNPCKLBW X7, X11

	MOVOU     X8, X12
	PUNPCKLWL X9, X12
	MOVOU     X8, X13
	PUNPCKHWL X9, X13
	MOVOU     X10, X14
	PUNPCKLWL X11, X14
	MOVOU     X10, X15
	PUNPCKHWL X11, X15

	MOVOU     X12, X8
	PUNPCKLLQ X14, X8
	MOVOU     X12, X9
	PUNPCKHLQ X14, X9
	MOVOU     X13, X10
	PUNPCKLLQ X15, X10
	MOVOU     X13, X11
	PUNPCKHLQ X15, X11

	LEAQ -4(DI), DX

	ROW2(X8, (DX), (DX)(SI*1))
	LEAQ (DX)(SI*2), DX
	ROW2(X9, (DX), (DX)(SI*1))
	LEAQ (DX)(SI*2), DX
	ROW2(X10, (DX), (DX)(SI*1))
	LEAQ (DX)(SI*2), DX
	ROW2(X11, (DX), (DX)(SI*1))
	LEAQ (DX)(SI*2), DX

	MOVOU     X0, X8
	PUNPCKHBW X1, X8
	MOVOU     X2, X9
	PUNPCKHBW X3, X9
	MOVOU     X4, X10
	PUNPCKHBW X5, X10
	MOVOU     X6, X11
	PUNPCKHBW X7, X11

	MOVOU     X8, X12
	PUNPCKLWL X9, X12
	MOVOU     X8, X13
	PUNPCKHWL X9, X13
	MOVOU     X10, X14
	PUNPCKLWL X11, X14
	MOVOU     X10, X15
	PUNPCKHWL X11, X15

	MOVOU     X12, X8
	PUNPCKLLQ X14, X8
	MOVOU     X12, X9
	PUNPCKHLQ X14, X9
	MOVOU     X13, X10
	PUNPCKLLQ X15, X10
	MOVOU     X13, X11
	PUNPCKHLQ X15, X11

	ROW2(X8, (DX), (DX)(SI*1))
	LEAQ (DX)(SI*2), DX
	ROW2(X9, (DX), (DX)(SI*1))
	LEAQ (DX)(SI*2), DX
	ROW2(X10, (DX), (DX)(SI*1))
	LEAQ (DX)(SI*2), DX
	ROW2(X11, (DX), (DX)(SI*1))

	RET

// func deblockLuma16RowAVX2(pix *uint16, stride int, tc0 uint64, alpha, beta, maxVal int32)
TEXT ·deblockLuma16RowAVX2(SB), NOSPLIT, $0-36
	MOVQ pix+0(FP), DI
	MOVQ stride+8(FP), SI
	SHLQ $1, SI

	MOVQ DI, R8
	SUBQ SI, R8
	MOVQ R8, R9
	SUBQ SI, R9
	MOVQ R9, R10
	SUBQ SI, R10

	LEAQ (DI)(SI*1), R11
	LEAQ (DI)(SI*2), R12

	VMOVDQU (R10), Y0
	VMOVDQU (R9), Y1
	VMOVDQU (R8), Y2
	VMOVDQU (DI), Y3
	VMOVDQU (R11), Y4
	VMOVDQU (R12), Y5

	SETUP

	FILTER

	MOVL         maxVal+32(FP), AX
	MOVL         AX, X13
	VPBROADCASTW X13, Y13
	VPXOR        Y14, Y14, Y14

	VPMAXSW Y14, Y2, Y2
	VPMINSW Y13, Y2, Y2
	VPMAXSW Y14, Y3, Y3
	VPMINSW Y13, Y3, Y3

	VMOVDQU Y1, (R9)
	VMOVDQU Y2, (R8)
	VMOVDQU Y3, (DI)
	VMOVDQU Y4, (R11)

	VZEROUPPER
	RET

#define LOAD8LINES \
	MOVOU (AX), X0          \
	MOVOU (AX)(SI*1), X1    \
	LEAQ  (AX)(SI*2), AX    \
	MOVOU (AX), X2          \
	MOVOU (AX)(SI*1), X3    \
	LEAQ  (AX)(SI*2), AX    \
	MOVOU (AX), X4          \
	MOVOU (AX)(SI*1), X5    \
	LEAQ  (AX)(SI*2), AX    \
	MOVOU (AX), X6          \
	MOVOU (AX)(SI*1), X7    \
	LEAQ  (AX)(SI*2), AX

#define WORDS8X8 \
	VPUNPCKHWD X1, X0, X14  \
	VPUNPCKLWD X1, X0, X0   \
	VPUNPCKHWD X3, X2, X1   \
	VPUNPCKLWD X3, X2, X2   \
	VPUNPCKHWD X5, X4, X3   \
	VPUNPCKLWD X5, X4, X4   \
	VPUNPCKHWD X7, X6, X5   \
	VPUNPCKLWD X7, X6, X6   \
	VPUNPCKHDQ X2, X0, X7   \
	VPUNPCKLDQ X2, X0, X0   \
	VPUNPCKHDQ X1, X14, X2  \
	VPUNPCKLDQ X1, X14, X14 \
	VPUNPCKHDQ X6, X4, X1   \
	VPUNPCKLDQ X6, X4, X4   \
	VPUNPCKHDQ X5, X3, X6   \
	VPUNPCKLDQ X5, X3, X3

// func deblockLuma16ColAVX2(pix *uint16, stride int, tc0 uint64, alpha, beta, maxVal int32)
TEXT ·deblockLuma16ColAVX2(SB), NOSPLIT, $0-36
	MOVQ pix+0(FP), DI
	MOVQ stride+8(FP), SI
	SHLQ $1, SI

	LEAQ -8(DI), AX

	LOAD8LINES
	WORDS8X8

	VPUNPCKHQDQ X4, X0, X8
	VPUNPCKLQDQ X1, X7, X9
	VPUNPCKHQDQ X1, X7, X10
	VPUNPCKLQDQ X3, X14, X11
	VPUNPCKHQDQ X3, X14, X12
	VPUNPCKLQDQ X6, X2, X13

	LOAD8LINES
	WORDS8X8

	VPUNPCKHQDQ X4, X0, X5
	VPUNPCKLQDQ X1, X7, X15
	VPUNPCKHQDQ X1, X7, X1
	VPUNPCKLQDQ X3, X14, X7
	VPUNPCKHQDQ X3, X14, X3
	VPUNPCKLQDQ X6, X2, X2

	VINSERTI128 $1, X5, Y8, Y0
	VINSERTI128 $1, X2, Y13, Y5
	VINSERTI128 $1, X1, Y10, Y2
	VINSERTI128 $1, X15, Y9, Y1
	VINSERTI128 $1, X3, Y12, Y4
	VINSERTI128 $1, X7, Y11, Y3

	SETUP

	FILTER

	MOVL         maxVal+32(FP), AX
	MOVL         AX, X13
	VPBROADCASTW X13, Y13
	VPXOR        Y14, Y14, Y14

	VPMAXSW Y14, Y2, Y2
	VPMINSW Y13, Y2, Y2
	VPMAXSW Y14, Y3, Y3
	VPMINSW Y13, Y3, Y3

	VPUNPCKLWD Y2, Y1, Y6
	VPUNPCKHWD Y2, Y1, Y7
	VPUNPCKLWD Y4, Y3, Y8
	VPUNPCKHWD Y4, Y3, Y9
	VPUNPCKLDQ Y8, Y6, Y10
	VPUNPCKHDQ Y8, Y6, Y11
	VPUNPCKLDQ Y9, Y7, Y12
	VPUNPCKHDQ Y9, Y7, Y13

	VEXTRACTI128 $1, Y10, X0
	VEXTRACTI128 $1, Y11, X1
	VEXTRACTI128 $1, Y12, X2
	VEXTRACTI128 $1, Y13, X3

	VZEROUPPER

	LEAQ -4(DI), AX

	MOVQ   X10, (AX)
	MOVHPS X10, (AX)(SI*1)
	LEAQ   (AX)(SI*2), AX
	MOVQ   X11, (AX)
	MOVHPS X11, (AX)(SI*1)
	LEAQ   (AX)(SI*2), AX
	MOVQ   X12, (AX)
	MOVHPS X12, (AX)(SI*1)
	LEAQ   (AX)(SI*2), AX
	MOVQ   X13, (AX)
	MOVHPS X13, (AX)(SI*1)
	LEAQ   (AX)(SI*2), AX

	MOVQ   X0, (AX)
	MOVHPS X0, (AX)(SI*1)
	LEAQ   (AX)(SI*2), AX
	MOVQ   X1, (AX)
	MOVHPS X1, (AX)(SI*1)
	LEAQ   (AX)(SI*2), AX
	MOVQ   X2, (AX)
	MOVHPS X2, (AX)(SI*1)
	LEAQ   (AX)(SI*2), AX
	MOVQ   X3, (AX)
	MOVHPS X3, (AX)(SI*1)

	RET

// func deblockLuma16RowStrongAVX2(pix *uint16, stride int, alpha, beta int32)
TEXT ·deblockLuma16RowStrongAVX2(SB), NOSPLIT, $0-24
	MOVQ pix+0(FP), DI
	MOVQ stride+8(FP), SI
	SHLQ $1, SI

	MOVQ DI, R8
	SUBQ SI, R8
	MOVQ R8, R9
	SUBQ SI, R9
	MOVQ R9, R10
	SUBQ SI, R10
	MOVQ R10, R11
	SUBQ SI, R11

	LEAQ (DI)(SI*1), R12
	LEAQ (DI)(SI*2), R13
	LEAQ (R13)(SI*1), R14

	VMOVDQU (R11), Y0
	VMOVDQU (R10), Y1
	VMOVDQU (R9), Y2
	VMOVDQU (R8), Y3
	VMOVDQU (DI), Y4
	VMOVDQU (R12), Y5
	VMOVDQU (R13), Y6
	VMOVDQU (R14), Y7

	STRONGSETUP

	STRONG

	VMOVDQU Y1, (R10)
	VMOVDQU Y2, (R9)
	VMOVDQU Y3, (R8)
	VMOVDQU Y4, (DI)
	VMOVDQU Y5, (R12)
	VMOVDQU Y6, (R13)

	VZEROUPPER
	RET

#define WORDS8X8Y \
	VPUNPCKLWD  Y1, Y0, Y8   \
	VPUNPCKHWD  Y1, Y0, Y9   \
	VPUNPCKLWD  Y3, Y2, Y10  \
	VPUNPCKHWD  Y3, Y2, Y11  \
	VPUNPCKLWD  Y5, Y4, Y12  \
	VPUNPCKHWD  Y5, Y4, Y13  \
	VPUNPCKLWD  Y7, Y6, Y14  \
	VPUNPCKHWD  Y7, Y6, Y15  \
	VPUNPCKLDQ  Y10, Y8, Y0  \
	VPUNPCKHDQ  Y10, Y8, Y1  \
	VPUNPCKLDQ  Y11, Y9, Y2  \
	VPUNPCKHDQ  Y11, Y9, Y3  \
	VPUNPCKLDQ  Y14, Y12, Y4 \
	VPUNPCKHDQ  Y14, Y12, Y5 \
	VPUNPCKLDQ  Y15, Y13, Y6 \
	VPUNPCKHDQ  Y15, Y13, Y7 \
	VPUNPCKLQDQ Y4, Y0, Y8   \
	VPUNPCKHQDQ Y4, Y0, Y9   \
	VPUNPCKLQDQ Y5, Y1, Y10  \
	VPUNPCKHQDQ Y5, Y1, Y11  \
	VPUNPCKLQDQ Y6, Y2, Y12  \
	VPUNPCKHQDQ Y6, Y2, Y13  \
	VPUNPCKLQDQ Y7, Y3, Y14  \
	VPUNPCKHQDQ Y7, Y3, Y15  \
	VMOVDQU     Y8, Y0       \
	VMOVDQU     Y9, Y1       \
	VMOVDQU     Y10, Y2      \
	VMOVDQU     Y11, Y3      \
	VMOVDQU     Y12, Y4      \
	VMOVDQU     Y13, Y5      \
	VMOVDQU     Y14, Y6      \
	VMOVDQU     Y15, Y7

#define LOADLINE(addr, X, Y) \
	VMOVDQU     (addr), X                \
	VINSERTI128 $1, (addr)(R8*1), Y, Y

#define STORELINE(X, Y, addr) \
	VMOVDQU      X, (addr)               \
	VEXTRACTI128 $1, Y, (addr)(R8*1)

// func deblockLuma16ColStrongAVX2(pix *uint16, stride int, alpha, beta int32)
TEXT ·deblockLuma16ColStrongAVX2(SB), NOSPLIT, $0-24
	MOVQ pix+0(FP), DI
	MOVQ stride+8(FP), SI
	SHLQ $1, SI

	LEAQ -8(DI), DX
	MOVQ SI, R8
	SHLQ $3, R8

	MOVQ DX, AX
	LOADLINE(AX, X0, Y0)
	ADDQ SI, AX
	LOADLINE(AX, X1, Y1)
	ADDQ SI, AX
	LOADLINE(AX, X2, Y2)
	ADDQ SI, AX
	LOADLINE(AX, X3, Y3)
	ADDQ SI, AX
	LOADLINE(AX, X4, Y4)
	ADDQ SI, AX
	LOADLINE(AX, X5, Y5)
	ADDQ SI, AX
	LOADLINE(AX, X6, Y6)
	ADDQ SI, AX
	LOADLINE(AX, X7, Y7)

	WORDS8X8Y

	STRONGSETUP

	STRONG

	WORDS8X8Y

	MOVQ DX, AX
	STORELINE(X0, Y0, AX)
	ADDQ SI, AX
	STORELINE(X1, Y1, AX)
	ADDQ SI, AX
	STORELINE(X2, Y2, AX)
	ADDQ SI, AX
	STORELINE(X3, Y3, AX)
	ADDQ SI, AX
	STORELINE(X4, Y4, AX)
	ADDQ SI, AX
	STORELINE(X5, Y5, AX)
	ADDQ SI, AX
	STORELINE(X6, Y6, AX)
	ADDQ SI, AX
	STORELINE(X7, Y7, AX)

	VZEROUPPER
	RET

#define CLIPC16 \
	MOVL         R11, X7           \
	VPBROADCASTW X7, X7            \
	VPXOR        X8, X8, X8        \
	VPMAXSW      X8, X1, X1        \
	VPMINSW      X7, X1, X1        \
	VPMAXSW      X8, X2, X2        \
	VPMINSW      X7, X2, X2

// func deblockChroma16RowAVX2(pix *uint16, stride int, tc uint64, alpha, beta, maxVal int32)
TEXT ·deblockChroma16RowAVX2(SB), NOSPLIT, $0-36
	MOVQ pix+0(FP), DI
	MOVQ stride+8(FP), SI
	SHLQ $1, SI

	MOVQ DI, R8
	SUBQ SI, R8
	MOVQ R8, R9
	SUBQ SI, R9

	LEAQ (DI)(SI*1), R10

	MOVOU (R9), X0
	MOVOU (R8), X1
	MOVOU (DI), X2
	MOVOU (R10), X3

	CHROMASETUP

	CHROMA

	MOVL maxVal+32(FP), R11

	CLIPC16

	MOVOU X1, (R8)
	MOVOU X2, (DI)

	RET

// func deblockChroma16ColAVX2(pix *uint16, stride int, tc uint64, alpha, beta, maxVal int32)
TEXT ·deblockChroma16ColAVX2(SB), NOSPLIT, $0-36
	MOVQ pix+0(FP), DI
	MOVQ stride+8(FP), SI
	SHLQ $1, SI

	LEAQ -4(DI), DX

	MOVQ DX, AX
	MOVQ (AX), X8
	MOVQ (AX)(SI*1), X9
	LEAQ (AX)(SI*2), AX
	MOVQ (AX), X10
	MOVQ (AX)(SI*1), X11
	LEAQ (AX)(SI*2), AX
	MOVQ (AX), X12
	MOVQ (AX)(SI*1), X13
	LEAQ (AX)(SI*2), AX
	MOVQ (AX), X14
	MOVQ (AX)(SI*1), X15

	VPUNPCKLWD X9, X8, X0
	VPUNPCKLWD X11, X10, X1
	VPUNPCKLWD X13, X12, X2
	VPUNPCKLWD X15, X14, X3

	VPUNPCKLDQ X1, X0, X8
	VPUNPCKHDQ X1, X0, X9
	VPUNPCKLDQ X3, X2, X10
	VPUNPCKHDQ X3, X2, X11

	VPUNPCKLQDQ X10, X8, X0
	VPUNPCKHQDQ X10, X8, X1
	VPUNPCKLQDQ X11, X9, X2
	VPUNPCKHQDQ X11, X9, X3

	CHROMASETUP

	CHROMA

	MOVL maxVal+32(FP), R11

	CLIPC16

	VPUNPCKLWD X1, X0, X8
	VPUNPCKHWD X1, X0, X9
	VPUNPCKLWD X3, X2, X10
	VPUNPCKHWD X3, X2, X11

	VPUNPCKLDQ X10, X8, X12
	VPUNPCKHDQ X10, X8, X13
	VPUNPCKLDQ X11, X9, X14
	VPUNPCKHDQ X11, X9, X15

	MOVQ   X12, (DX)
	MOVHPS X12, (DX)(SI*1)
	LEAQ   (DX)(SI*2), DX
	MOVQ   X13, (DX)
	MOVHPS X13, (DX)(SI*1)
	LEAQ   (DX)(SI*2), DX
	MOVQ   X14, (DX)
	MOVHPS X14, (DX)(SI*1)
	LEAQ   (DX)(SI*2), DX
	MOVQ   X15, (DX)
	MOVHPS X15, (DX)(SI*1)

	RET
