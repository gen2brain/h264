//go:build arm64 && !noasm

#include "textflag.h"

#define SMAX8H(Vd, Vn, Vm)  WORD $(0x4e606400 | ((Vm) << 16) | ((Vn) << 5) | (Vd))
#define SMIN8H(Vd, Vn, Vm)  WORD $(0x4e606c00 | ((Vm) << 16) | ((Vn) << 5) | (Vd))
#define CMGT8H(Vd, Vn, Vm)  WORD $(0x4e603400 | ((Vm) << 16) | ((Vn) << 5) | (Vd))
#define ABS8H(Vd, Vn)       WORD $(0x4e60b800 | ((Vn) << 5) | (Vd))
#define NEG8H(Vd, Vn)       WORD $(0x6e60b800 | ((Vn) << 5) | (Vd))
#define SSHR1_8H(Vd, Vn)    WORD $(0x4f1f0400 | ((Vn) << 5) | (Vd))
#define SSHR3_8H(Vd, Vn)    WORD $(0x4f1d0400 | ((Vn) << 5) | (Vd))
#define SQXTUN8B(Vd, Vn)    WORD $(0x2e212800 | ((Vn) << 5) | (Vd))

#define FILTER \
	VSUB V3.H8, V2.H8, V9.H8      \
	ABS8H(9, 9)                   \
	CMGT8H(9, 6, 9)               \
	VSUB V2.H8, V1.H8, V20.H8     \
	ABS8H(20, 20)                 \
	CMGT8H(20, 7, 20)             \
	VAND V20.B16, V9.B16, V9.B16  \
	VSUB V3.H8, V4.H8, V20.H8     \
	ABS8H(20, 20)                 \
	CMGT8H(20, 7, 20)             \
	VAND V20.B16, V9.B16, V9.B16  \
	CMGT8H(20, 8, 22)             \
	VAND V20.B16, V9.B16, V9.B16  \
	VSUB V2.H8, V0.H8, V10.H8     \
	ABS8H(10, 10)                 \
	CMGT8H(10, 7, 10)             \
	VSUB V3.H8, V5.H8, V11.H8     \
	ABS8H(11, 11)                 \
	CMGT8H(11, 7, 11)             \
	VSUB V10.H8, V8.H8, V12.H8    \
	VSUB V11.H8, V12.H8, V12.H8   \
	VSUB V2.H8, V3.H8, V13.H8     \
	VSHL $2, V13.H8, V13.H8       \
	VSUB V4.H8, V1.H8, V20.H8     \
	VADD V20.H8, V13.H8, V13.H8   \
	VADD V23.H8, V13.H8, V13.H8   \
	SSHR3_8H(13, 13)              \
	SMIN8H(13, 13, 12)            \
	NEG8H(20, 12)                 \
	SMAX8H(13, 13, 20)            \
	VADD V3.H8, V2.H8, V14.H8     \
	VADD V19.H8, V14.H8, V14.H8   \
	SSHR1_8H(14, 14)              \
	NEG8H(15, 8)                  \
	VADD V14.H8, V0.H8, V20.H8    \
	VSHL $1, V1.H8, V21.H8        \
	VSUB V21.H8, V20.H8, V20.H8   \
	SSHR1_8H(20, 20)              \
	SMIN8H(20, 20, 8)             \
	SMAX8H(20, 20, 15)            \
	VADD V1.H8, V20.H8, V20.H8    \
	VAND V9.B16, V10.B16, V10.B16 \
	VBSL V1.B16, V20.B16, V10.B16 \
	VADD V14.H8, V5.H8, V20.H8    \
	VSHL $1, V4.H8, V21.H8        \
	VSUB V21.H8, V20.H8, V20.H8   \
	SSHR1_8H(20, 20)              \
	SMIN8H(20, 20, 8)             \
	SMAX8H(20, 20, 15)            \
	VADD V4.H8, V20.H8, V20.H8    \
	VAND V9.B16, V11.B16, V11.B16 \
	VBSL V4.B16, V20.B16, V11.B16 \
	VADD V13.H8, V2.H8, V21.H8    \
	VMOV V9.B16, V20.B16          \
	VBSL V2.B16, V21.B16, V20.B16 \
	VSUB V13.H8, V3.H8, V21.H8    \
	VBSL V3.B16, V21.B16, V9.B16 

// func deblockLumaRowNEON(pix *uint8, stride int, tc0 uint64, alpha, beta int32)
//
// The bS below four filter of 8.7.2.3 over the sixteen samples of one edge
// between rows, eight at a time.
TEXT ·deblockLumaRowNEON(SB), NOSPLIT, $0-32
	MOVD pix+0(FP), R0
	MOVD stride+8(FP), R1
	MOVD tc0+16(FP), R2
	MOVW alpha+24(FP), R3
	MOVW beta+28(FP), R4

	SUB R1, R0, R8       // p0
	SUB R1, R8, R9       // p1
	SUB R1, R9, R10      // p2
	ADD R1, R0, R11      // q1
	ADD R1, R11, R12     // q2

	VDUP R3, V6.H8
	VDUP R4, V7.H8

	AND  $0xffff, R2, R5
	VDUP R5, V20.H8
	LSR  $16, R2, R5
	VDUP R5, V21.H8
	VEXT $8, V21.B16, V20.B16, V16.B16

	LSR  $32, R2, R5
	VDUP R5, V20.H8
	LSR  $48, R2, R5
	VDUP R5, V21.H8
	VEXT $8, V21.B16, V20.B16, V17.B16

	MOVD $1, R5
	VDUP R5, V19.H8
	MOVD $4, R5
	VDUP R5, V23.H8
	MOVD $-1, R5
	VDUP R5, V22.H8

	VMOV V16.B16, V8.B16
	MOVD $2, R7

half:
	VLD1 (R10), [V0.B8]
	VLD1 (R9), [V1.B8]
	VLD1 (R8), [V2.B8]
	VLD1 (R0), [V3.B8]
	VLD1 (R11), [V4.B8]
	VLD1 (R12), [V5.B8]

	VUXTL V0.B8, V0.H8
	VUXTL V1.B8, V1.H8
	VUXTL V2.B8, V2.H8
	VUXTL V3.B8, V3.H8
	VUXTL V4.B8, V4.H8
	VUXTL V5.B8, V5.H8

	FILTER

	SQXTUN8B(10, 10)
	VST1 [V10.B8], (R9)
	SQXTUN8B(20, 20)
	VST1 [V20.B8], (R8)
	SQXTUN8B(9, 9)
	VST1 [V9.B8], (R0)
	SQXTUN8B(11, 11)
	VST1 [V11.B8], (R11)

	ADD $8, R0
	ADD $8, R8
	ADD $8, R9
	ADD $8, R10
	ADD $8, R11
	ADD $8, R12

	VMOV V17.B16, V8.B16

	SUB  $1, R7
	CBNZ R7, half

	RET

// func deblockLumaColNEON(pix *uint8, stride int, tc0 uint64, alpha, beta int32)
//
// The same filter over an edge between columns, eight lines at a time, with
// the samples of a line transposed in and the four that change back out.
TEXT ·deblockLumaColNEON(SB), NOSPLIT, $0-32
	MOVD pix+0(FP), R0
	MOVD stride+8(FP), R1
	MOVD tc0+16(FP), R2
	MOVW alpha+24(FP), R3
	MOVW beta+28(FP), R4

	VDUP R3, V6.H8
	VDUP R4, V7.H8

	AND  $0xffff, R2, R5
	VDUP R5, V20.H8
	LSR  $16, R2, R5
	VDUP R5, V21.H8
	VEXT $8, V21.B16, V20.B16, V16.B16

	LSR  $32, R2, R5
	VDUP R5, V20.H8
	LSR  $48, R2, R5
	VDUP R5, V21.H8
	VEXT $8, V21.B16, V20.B16, V17.B16

	MOVD $1, R5
	VDUP R5, V19.H8
	MOVD $4, R5
	VDUP R5, V23.H8
	MOVD $-1, R5
	VDUP R5, V22.H8

	VMOV V16.B16, V8.B16
	MOVD $2, R7

	SUB $4, R0, R6

lines:
	MOVD  R6, R5
	FMOVD (R5), F24
	ADD   R1, R5
	FMOVD (R5), F25
	ADD   R1, R5
	FMOVD (R5), F26
	ADD   R1, R5
	FMOVD (R5), F27
	ADD   R1, R5
	FMOVD (R5), F28
	ADD   R1, R5
	FMOVD (R5), F29
	ADD   R1, R5
	FMOVD (R5), F30
	ADD   R1, R5
	FMOVD (R5), F31

	VZIP1 V25.B16, V24.B16, V0.B16
	VZIP1 V27.B16, V26.B16, V1.B16
	VZIP1 V29.B16, V28.B16, V2.B16
	VZIP1 V31.B16, V30.B16, V3.B16

	VZIP1 V1.H8, V0.H8, V4.H8
	VZIP2 V1.H8, V0.H8, V5.H8
	VZIP1 V3.H8, V2.H8, V24.H8
	VZIP2 V3.H8, V2.H8, V25.H8

	VZIP1 V24.S4, V4.S4, V26.S4
	VZIP2 V24.S4, V4.S4, V27.S4
	VZIP1 V25.S4, V5.S4, V28.S4
	VZIP2 V25.S4, V5.S4, V29.S4

	VEXT  $8, V26.B16, V26.B16, V0.B16
	VUXTL V0.B8, V0.H8
	VUXTL V27.B8, V1.H8
	VEXT  $8, V27.B16, V27.B16, V2.B16
	VUXTL V2.B8, V2.H8
	VUXTL V28.B8, V3.H8
	VEXT  $8, V28.B16, V28.B16, V4.B16
	VUXTL V4.B8, V4.H8
	VUXTL V29.B8, V5.H8

	FILTER

	SQXTUN8B(10, 10)
	SQXTUN8B(20, 20)
	SQXTUN8B(9, 9)
	SQXTUN8B(11, 11)

	VZIP1 V20.B16, V10.B16, V24.B16
	VZIP1 V11.B16, V9.B16, V25.B16
	VZIP1 V25.H8, V24.H8, V26.H8
	VZIP2 V25.H8, V24.H8, V27.H8

	ADD $2, R6, R5

	VMOV V26.S[0], R8
	MOVW R8, (R5)
	ADD  R1, R5
	VMOV V26.S[1], R8
	MOVW R8, (R5)
	ADD  R1, R5
	VMOV V26.S[2], R8
	MOVW R8, (R5)
	ADD  R1, R5
	VMOV V26.S[3], R8
	MOVW R8, (R5)
	ADD  R1, R5

	VMOV V27.S[0], R8
	MOVW R8, (R5)
	ADD  R1, R5
	VMOV V27.S[1], R8
	MOVW R8, (R5)
	ADD  R1, R5
	VMOV V27.S[2], R8
	MOVW R8, (R5)
	ADD  R1, R5
	VMOV V27.S[3], R8
	MOVW R8, (R5)

	LSL $3, R1, R5
	ADD R5, R6

	VMOV V17.B16, V8.B16

	SUB  $1, R7
	CBNZ R7, lines

	RET

#define SSHR2_8H(Vd, Vn) WORD $(0x4f1e0400 | ((Vn) << 5) | (Vd))

DATA chromaT<>+0x00(SB)/8, $0x0d0905010c080400
DATA chromaT<>+0x08(SB)/8, $0x0f0b07030e0a0602
GLOBL chromaT<>(SB), RODATA|NOPTR, $16

#define CHROMASETUP \
	VDUP  R3, V4.H8              \
	VDUP  R4, V5.H8              \
	VMOV  R2, V6.D[0]            \
	VZIP1 V6.H4, V6.H4, V10.H4   \
	VZIP2 V6.H4, V6.H4, V11.H4   \
	VZIP1 V11.D2, V10.D2, V6.D2  \
	MOVD  $2, R5                 \
	VDUP  R5, V17.H8             \
	MOVD  $4, R5                 \
	VDUP  R5, V18.H8             \
	MOVD  $-1, R5                \
	VDUP  R5, V19.H8             \
	MOVD  $-2, R5                \
	VDUP  R5, V20.H8

#define CHROMA \
	VSUB  V2.H8, V1.H8, V7.H8      \
	ABS8H(7, 7)                    \
	CMGT8H(7, 4, 7)                \
	VSUB  V1.H8, V0.H8, V10.H8     \
	ABS8H(10, 10)                  \
	CMGT8H(10, 5, 10)              \
	VAND  V10.B16, V7.B16, V7.B16  \
	VSUB  V2.H8, V3.H8, V10.H8     \
	ABS8H(10, 10)                  \
	CMGT8H(10, 5, 10)              \
	VAND  V10.B16, V7.B16, V7.B16  \
	CMGT8H(8, 6, 19)               \
	VAND  V7.B16, V8.B16, V8.B16   \
	VCMEQ V20.H8, V6.H8, V9.H8     \
	VAND  V7.B16, V9.B16, V9.B16   \
	VSUB  V1.H8, V2.H8, V11.H8     \
	VSHL  $2, V11.H8, V11.H8       \
	VSUB  V3.H8, V0.H8, V12.H8     \
	VADD  V12.H8, V11.H8, V11.H8   \
	VADD  V18.H8, V11.H8, V11.H8   \
	SSHR3_8H(11, 11)               \
	SMIN8H(11, 11, 6)              \
	NEG8H(12, 6)                   \
	SMAX8H(11, 11, 12)             \
	VADD  V11.H8, V1.H8, V12.H8    \
	VSUB  V11.H8, V2.H8, V13.H8    \
	VSHL  $1, V0.H8, V14.H8        \
	VADD  V1.H8, V14.H8, V14.H8    \
	VADD  V3.H8, V14.H8, V14.H8    \
	VADD  V17.H8, V14.H8, V14.H8   \
	SSHR2_8H(14, 14)               \
	VSHL  $1, V3.H8, V15.H8        \
	VADD  V2.H8, V15.H8, V15.H8    \
	VADD  V0.H8, V15.H8, V15.H8    \
	VADD  V17.H8, V15.H8, V15.H8   \
	SSHR2_8H(15, 15)               \
	VMOV  V8.B16, V10.B16          \
	VBSL  V1.B16, V12.B16, V10.B16 \
	VMOV  V9.B16, V11.B16          \
	VBSL  V10.B16, V14.B16, V11.B16 \
	VMOV  V8.B16, V12.B16          \
	VBSL  V2.B16, V13.B16, V12.B16 \
	VMOV  V9.B16, V13.B16          \
	VBSL  V12.B16, V15.B16, V13.B16 \
	VMOV  V11.B16, V1.B16          \
	VMOV  V13.B16, V2.B16

// func deblockChromaRowNEON(pix *uint8, stride int, tc uint64, alpha, beta int32)
//
// 8.7.2.3 for chroma over the eight samples of one edge between rows.
TEXT ·deblockChromaRowNEON(SB), NOSPLIT, $0-32
	MOVD pix+0(FP), R0
	MOVD stride+8(FP), R1
	MOVD tc+16(FP), R2
	MOVW alpha+24(FP), R3
	MOVW beta+28(FP), R4

	SUB R1, R0, R8
	SUB R1, R8, R9
	ADD R1, R0, R10

	FMOVD (R9), F0
	FMOVD (R8), F1
	FMOVD (R0), F2
	FMOVD (R10), F3

	VUXTL V0.B8, V0.H8
	VUXTL V1.B8, V1.H8
	VUXTL V2.B8, V2.H8
	VUXTL V3.B8, V3.H8

	CHROMASETUP

	CHROMA

	SQXTUN8B(1, 1)
	FMOVD F1, (R8)
	SQXTUN8B(2, 2)
	FMOVD F2, (R0)

	RET

// func deblockChromaColNEON(pix *uint8, stride int, tc uint64, alpha, beta int32)
//
// The same over an edge between columns, where the four samples of a line lie
// along a row.
TEXT ·deblockChromaColNEON(SB), NOSPLIT, $0-32
	MOVD pix+0(FP), R0
	MOVD stride+8(FP), R1
	MOVD tc+16(FP), R2
	MOVW alpha+24(FP), R3
	MOVW beta+28(FP), R4

	SUB $2, R0, R6
	MOVD R6, R5

	MOVWU (R5), R7
	VMOV  R7, V0.S[0]
	ADD   R1, R5
	MOVWU (R5), R7
	VMOV  R7, V0.S[1]
	ADD   R1, R5
	MOVWU (R5), R7
	VMOV  R7, V0.S[2]
	ADD   R1, R5
	MOVWU (R5), R7
	VMOV  R7, V0.S[3]
	ADD   R1, R5

	MOVWU (R5), R7
	VMOV  R7, V1.S[0]
	ADD   R1, R5
	MOVWU (R5), R7
	VMOV  R7, V1.S[1]
	ADD   R1, R5
	MOVWU (R5), R7
	VMOV  R7, V1.S[2]
	ADD   R1, R5
	MOVWU (R5), R7
	VMOV  R7, V1.S[3]

	MOVD $chromaT<>(SB), R11
	VLD1 (R11), [V21.B16]

	VTBL V21.B16, [V0.B16], V0.B16
	VTBL V21.B16, [V1.B16], V1.B16

	VZIP1 V1.S4, V0.S4, V2.S4
	VZIP2 V1.S4, V0.S4, V3.S4

	VEXT  $8, V2.B16, V2.B16, V10.B16
	VEXT  $8, V3.B16, V3.B16, V11.B16
	VUXTL V2.B8, V0.H8
	VUXTL V10.B8, V1.H8
	VUXTL V3.B8, V2.H8
	VUXTL V11.B8, V3.H8

	CHROMASETUP

	CHROMA

	SQXTUN8B(0, 0)
	SQXTUN8B(1, 1)
	SQXTUN8B(2, 2)
	SQXTUN8B(3, 3)

	VZIP1 V1.B16, V0.B16, V10.B16
	VZIP1 V3.B16, V2.B16, V11.B16
	VZIP1 V11.H8, V10.H8, V12.H8
	VZIP2 V11.H8, V10.H8, V13.H8

	MOVD R6, R5

	VMOV V12.S[0], R7
	MOVW R7, (R5)
	ADD  R1, R5
	VMOV V12.S[1], R7
	MOVW R7, (R5)
	ADD  R1, R5
	VMOV V12.S[2], R7
	MOVW R7, (R5)
	ADD  R1, R5
	VMOV V12.S[3], R7
	MOVW R7, (R5)
	ADD  R1, R5

	VMOV V13.S[0], R7
	MOVW R7, (R5)
	ADD  R1, R5
	VMOV V13.S[1], R7
	MOVW R7, (R5)
	ADD  R1, R5
	VMOV V13.S[2], R7
	MOVW R7, (R5)
	ADD  R1, R5
	VMOV V13.S[3], R7
	MOVW R7, (R5)

	RET

#define STRONG \
	VSUB  V4.H8, V3.H8, V10.H8      \
	ABS8H(10, 10)                   \
	CMGT8H(11, 8, 10)               \
	SSHR2_8H(12, 8)                 \
	VADD  V17.H8, V12.H8, V12.H8    \
	CMGT8H(12, 12, 10)              \
	VSUB  V3.H8, V2.H8, V10.H8      \
	ABS8H(10, 10)                   \
	CMGT8H(10, 9, 10)               \
	VAND  V10.B16, V11.B16, V11.B16 \
	VSUB  V4.H8, V5.H8, V10.H8      \
	ABS8H(10, 10)                   \
	CMGT8H(10, 9, 10)               \
	VAND  V10.B16, V11.B16, V11.B16 \
	VAND  V11.B16, V12.B16, V12.B16 \
	VSUB  V3.H8, V1.H8, V10.H8      \
	ABS8H(10, 10)                   \
	CMGT8H(10, 9, 10)               \
	VAND  V12.B16, V10.B16, V10.B16 \
	VSUB  V4.H8, V6.H8, V15.H8      \
	ABS8H(15, 15)                   \
	CMGT8H(15, 9, 15)               \
	VAND  V12.B16, V15.B16, V15.B16 \
	VADD  V3.H8, V2.H8, V21.H8      \
	VADD  V4.H8, V21.H8, V21.H8     \
	VADD  V4.H8, V5.H8, V22.H8      \
	VADD  V3.H8, V22.H8, V22.H8     \
	VADD  V21.H8, V21.H8, V23.H8    \
	VADD  V1.H8, V23.H8, V23.H8     \
	VADD  V5.H8, V23.H8, V23.H8     \
	VADD  V18.H8, V23.H8, V23.H8    \
	SSHR3_8H(23, 23)                \
	VSHL  $1, V2.H8, V24.H8         \
	VADD  V3.H8, V24.H8, V24.H8     \
	VADD  V5.H8, V24.H8, V24.H8     \
	VADD  V17.H8, V24.H8, V24.H8    \
	SSHR2_8H(24, 24)                \
	VMOV  V10.B16, V25.B16          \
	VBSL  V24.B16, V23.B16, V25.B16 \
	VMOV  V11.B16, V26.B16          \
	VBSL  V3.B16, V25.B16, V26.B16  \
	VADD  V22.H8, V22.H8, V23.H8    \
	VADD  V6.H8, V23.H8, V23.H8     \
	VADD  V2.H8, V23.H8, V23.H8     \
	VADD  V18.H8, V23.H8, V23.H8    \
	SSHR3_8H(23, 23)                \
	VSHL  $1, V5.H8, V24.H8         \
	VADD  V4.H8, V24.H8, V24.H8     \
	VADD  V2.H8, V24.H8, V24.H8     \
	VADD  V17.H8, V24.H8, V24.H8    \
	SSHR2_8H(24, 24)                \
	VMOV  V15.B16, V25.B16          \
	VBSL  V24.B16, V23.B16, V25.B16 \
	VMOV  V11.B16, V27.B16          \
	VBSL  V4.B16, V25.B16, V27.B16  \
	VADD  V1.H8, V21.H8, V23.H8     \
	VADD  V17.H8, V23.H8, V23.H8    \
	SSHR2_8H(23, 23)                \
	VMOV  V10.B16, V25.B16          \
	VBSL  V2.B16, V23.B16, V25.B16  \
	VMOV  V25.B16, V2.B16           \
	VADD  V6.H8, V22.H8, V23.H8     \
	VADD  V17.H8, V23.H8, V23.H8    \
	SSHR2_8H(23, 23)                \
	VMOV  V15.B16, V25.B16          \
	VBSL  V5.B16, V23.B16, V25.B16  \
	VMOV  V25.B16, V5.B16           \
	VSHL  $1, V0.H8, V23.H8         \
	VADD  V1.H8, V23.H8, V23.H8     \
	VADD  V1.H8, V23.H8, V23.H8     \
	VADD  V1.H8, V23.H8, V23.H8     \
	VADD  V21.H8, V23.H8, V23.H8    \
	VADD  V18.H8, V23.H8, V23.H8    \
	SSHR3_8H(23, 23)                \
	VMOV  V10.B16, V25.B16          \
	VBSL  V1.B16, V23.B16, V25.B16  \
	VMOV  V25.B16, V1.B16           \
	VSHL  $1, V7.H8, V23.H8         \
	VADD  V6.H8, V23.H8, V23.H8     \
	VADD  V6.H8, V23.H8, V23.H8     \
	VADD  V6.H8, V23.H8, V23.H8     \
	VADD  V22.H8, V23.H8, V23.H8    \
	VADD  V18.H8, V23.H8, V23.H8    \
	SSHR3_8H(23, 23)                \
	VMOV  V15.B16, V25.B16          \
	VBSL  V6.B16, V23.B16, V25.B16  \
	VMOV  V25.B16, V6.B16           \
	VMOV  V26.B16, V3.B16           \
	VMOV  V27.B16, V4.B16

#define STRONGSETUP \
	VDUP R3, V8.H8  \
	VDUP R4, V9.H8  \
	MOVD $2, R5     \
	VDUP R5, V17.H8 \
	MOVD $4, R5     \
	VDUP R5, V18.H8

// func deblockLumaRowStrongNEON(pix *uint8, stride int, alpha, beta int32)
//
// The bS four filter of 8.7.2.3 over one edge between rows, eight at a time.
TEXT ·deblockLumaRowStrongNEON(SB), NOSPLIT, $0-24
	MOVD pix+0(FP), R0
	MOVD stride+8(FP), R1
	MOVW alpha+16(FP), R3
	MOVW beta+20(FP), R4

	SUB R1, R0, R8
	SUB R1, R8, R9
	SUB R1, R9, R10
	SUB R1, R10, R11
	ADD R1, R0, R12
	ADD R1, R12, R13
	ADD R1, R13, R14

	STRONGSETUP

	MOVD $2, R7

shalf:
	FMOVD (R11), F0
	FMOVD (R10), F1
	FMOVD (R9), F2
	FMOVD (R8), F3
	FMOVD (R0), F4
	FMOVD (R12), F5
	FMOVD (R13), F6
	FMOVD (R14), F7

	VUXTL V0.B8, V0.H8
	VUXTL V1.B8, V1.H8
	VUXTL V2.B8, V2.H8
	VUXTL V3.B8, V3.H8
	VUXTL V4.B8, V4.H8
	VUXTL V5.B8, V5.H8
	VUXTL V6.B8, V6.H8
	VUXTL V7.B8, V7.H8

	STRONG

	SQXTUN8B(1, 1)
	FMOVD F1, (R10)
	SQXTUN8B(2, 2)
	FMOVD F2, (R9)
	SQXTUN8B(3, 3)
	FMOVD F3, (R8)
	SQXTUN8B(4, 4)
	FMOVD F4, (R0)
	SQXTUN8B(5, 5)
	FMOVD F5, (R12)
	SQXTUN8B(6, 6)
	FMOVD F6, (R13)

	ADD $8, R0
	ADD $8, R8
	ADD $8, R9
	ADD $8, R10
	ADD $8, R11
	ADD $8, R12
	ADD $8, R13
	ADD $8, R14

	SUB  $1, R7
	CBNZ R7, shalf

	RET

// func deblockLumaColStrongNEON(pix *uint8, stride int, alpha, beta int32)
//
// The same over an edge between columns, with the eight samples of a line
// transposed in and back out.
TEXT ·deblockLumaColStrongNEON(SB), NOSPLIT, $0-24
	MOVD pix+0(FP), R0
	MOVD stride+8(FP), R1
	MOVW alpha+16(FP), R3
	MOVW beta+20(FP), R4

	STRONGSETUP

	SUB $4, R0, R6
	MOVD $2, R7

slines:
	MOVD  R6, R5
	FMOVD (R5), F24
	ADD   R1, R5
	FMOVD (R5), F25
	ADD   R1, R5
	FMOVD (R5), F26
	ADD   R1, R5
	FMOVD (R5), F27
	ADD   R1, R5
	FMOVD (R5), F28
	ADD   R1, R5
	FMOVD (R5), F29
	ADD   R1, R5
	FMOVD (R5), F30
	ADD   R1, R5
	FMOVD (R5), F31

	VZIP1 V25.B16, V24.B16, V0.B16
	VZIP1 V27.B16, V26.B16, V1.B16
	VZIP1 V29.B16, V28.B16, V2.B16
	VZIP1 V31.B16, V30.B16, V3.B16

	VZIP1 V1.H8, V0.H8, V4.H8
	VZIP2 V1.H8, V0.H8, V5.H8
	VZIP1 V3.H8, V2.H8, V24.H8
	VZIP2 V3.H8, V2.H8, V25.H8

	VZIP1 V24.S4, V4.S4, V26.S4
	VZIP2 V24.S4, V4.S4, V27.S4
	VZIP1 V25.S4, V5.S4, V28.S4
	VZIP2 V25.S4, V5.S4, V29.S4

	VEXT  $8, V26.B16, V26.B16, V30.B16
	VEXT  $8, V27.B16, V27.B16, V31.B16
	VUXTL V26.B8, V0.H8
	VUXTL V30.B8, V1.H8
	VUXTL V27.B8, V2.H8
	VUXTL V31.B8, V3.H8
	VEXT  $8, V28.B16, V28.B16, V30.B16
	VEXT  $8, V29.B16, V29.B16, V31.B16
	VUXTL V28.B8, V4.H8
	VUXTL V30.B8, V5.H8
	VUXTL V29.B8, V6.H8
	VUXTL V31.B8, V7.H8

	STRONG

	SQXTUN8B(0, 0)
	SQXTUN8B(1, 1)
	SQXTUN8B(2, 2)
	SQXTUN8B(3, 3)
	SQXTUN8B(4, 4)
	SQXTUN8B(5, 5)
	SQXTUN8B(6, 6)
	SQXTUN8B(7, 7)

	VZIP1 V1.B16, V0.B16, V24.B16
	VZIP1 V3.B16, V2.B16, V25.B16
	VZIP1 V5.B16, V4.B16, V26.B16
	VZIP1 V7.B16, V6.B16, V27.B16

	VZIP1 V25.H8, V24.H8, V28.H8
	VZIP2 V25.H8, V24.H8, V29.H8
	VZIP1 V27.H8, V26.H8, V30.H8
	VZIP2 V27.H8, V26.H8, V31.H8

	VZIP1 V30.S4, V28.S4, V24.S4
	VZIP2 V30.S4, V28.S4, V25.S4
	VZIP1 V31.S4, V29.S4, V26.S4
	VZIP2 V31.S4, V29.S4, V27.S4

	MOVD  R6, R5
	FMOVD F24, (R5)
	ADD   R1, R5
	VEXT  $8, V24.B16, V24.B16, V28.B16
	FMOVD F28, (R5)
	ADD   R1, R5
	FMOVD F25, (R5)
	ADD   R1, R5
	VEXT  $8, V25.B16, V25.B16, V28.B16
	FMOVD F28, (R5)
	ADD   R1, R5
	FMOVD F26, (R5)
	ADD   R1, R5
	VEXT  $8, V26.B16, V26.B16, V28.B16
	FMOVD F28, (R5)
	ADD   R1, R5
	FMOVD F27, (R5)
	ADD   R1, R5
	VEXT  $8, V27.B16, V27.B16, V28.B16
	FMOVD F28, (R5)

	LSL $3, R1, R5
	ADD R5, R6

	SUB  $1, R7
	CBNZ R7, slines

	RET

// func deblockLuma16RowNEON(pix *uint16, stride int, tc0 uint64, alpha, beta, maxVal int32)
TEXT ·deblockLuma16RowNEON(SB), NOSPLIT, $0-36
	MOVD pix+0(FP), R0
	MOVD stride+8(FP), R1
	MOVD tc0+16(FP), R2
	MOVW alpha+24(FP), R3
	MOVW beta+28(FP), R4
	MOVW maxVal+32(FP), R6

	LSL $1, R1

	SUB R1, R0, R8
	SUB R1, R8, R9
	SUB R1, R9, R10
	ADD R1, R0, R11
	ADD R1, R11, R12

	VDUP R3, V6.H8
	VDUP R4, V7.H8
	VDUP R6, V25.H8
	VEOR V24.B16, V24.B16, V24.B16

	AND  $0xffff, R2, R5
	VDUP R5, V20.H8
	LSR  $16, R2, R5
	VDUP R5, V21.H8
	VEXT $8, V21.B16, V20.B16, V16.B16

	LSR  $32, R2, R5
	VDUP R5, V20.H8
	LSR  $48, R2, R5
	VDUP R5, V21.H8
	VEXT $8, V21.B16, V20.B16, V17.B16

	MOVD $1, R5
	VDUP R5, V19.H8
	MOVD $4, R5
	VDUP R5, V23.H8
	MOVD $-1, R5
	VDUP R5, V22.H8

	VMOV V16.B16, V8.B16
	MOVD $2, R7

half16:
	VLD1 (R10), [V0.H8]
	VLD1 (R9), [V1.H8]
	VLD1 (R8), [V2.H8]
	VLD1 (R0), [V3.H8]
	VLD1 (R11), [V4.H8]
	VLD1 (R12), [V5.H8]

	FILTER

	SMAX8H(20, 20, 24)
	SMIN8H(20, 20, 25)
	SMAX8H(9, 9, 24)
	SMIN8H(9, 9, 25)

	VST1 [V10.H8], (R9)
	VST1 [V20.H8], (R8)
	VST1 [V9.H8], (R0)
	VST1 [V11.H8], (R11)

	ADD $16, R0
	ADD $16, R8
	ADD $16, R9
	ADD $16, R10
	ADD $16, R11
	ADD $16, R12

	VMOV V17.B16, V8.B16

	SUB  $1, R7
	CBNZ R7, half16

	RET

// func deblockLuma16ColNEON(pix *uint16, stride int, tc0 uint64, alpha, beta, maxVal int32)
TEXT ·deblockLuma16ColNEON(SB), NOSPLIT, $0-36
	MOVD pix+0(FP), R0
	MOVD stride+8(FP), R1
	MOVD tc0+16(FP), R2
	MOVW alpha+24(FP), R3
	MOVW beta+28(FP), R4
	MOVW maxVal+32(FP), R9

	LSL $1, R1

	VDUP R3, V6.H8
	VDUP R4, V7.H8

	AND  $0xffff, R2, R5
	VDUP R5, V20.H8
	LSR  $16, R2, R5
	VDUP R5, V21.H8
	VEXT $8, V21.B16, V20.B16, V16.B16

	LSR  $32, R2, R5
	VDUP R5, V20.H8
	LSR  $48, R2, R5
	VDUP R5, V21.H8
	VEXT $8, V21.B16, V20.B16, V17.B16

	MOVD $1, R5
	VDUP R5, V19.H8
	MOVD $4, R5
	VDUP R5, V23.H8
	MOVD $-1, R5
	VDUP R5, V22.H8

	VMOV V16.B16, V8.B16
	MOVD $2, R7

	SUB $8, R0, R6

cols16:
	MOVD R6, R5
	VLD1 (R5), [V24.H8]
	ADD  R1, R5
	VLD1 (R5), [V25.H8]
	ADD  R1, R5
	VLD1 (R5), [V26.H8]
	ADD  R1, R5
	VLD1 (R5), [V27.H8]
	ADD  R1, R5
	VLD1 (R5), [V28.H8]
	ADD  R1, R5
	VLD1 (R5), [V29.H8]
	ADD  R1, R5
	VLD1 (R5), [V30.H8]
	ADD  R1, R5
	VLD1 (R5), [V31.H8]

	VZIP1 V25.H8, V24.H8, V0.H8
	VZIP2 V25.H8, V24.H8, V1.H8
	VZIP1 V27.H8, V26.H8, V2.H8
	VZIP2 V27.H8, V26.H8, V3.H8
	VZIP1 V29.H8, V28.H8, V4.H8
	VZIP2 V29.H8, V28.H8, V5.H8
	VZIP1 V31.H8, V30.H8, V9.H8
	VZIP2 V31.H8, V30.H8, V10.H8

	VZIP1 V2.S4, V0.S4, V24.S4
	VZIP2 V2.S4, V0.S4, V25.S4
	VZIP1 V3.S4, V1.S4, V26.S4
	VZIP2 V3.S4, V1.S4, V27.S4
	VZIP1 V9.S4, V4.S4, V28.S4
	VZIP2 V9.S4, V4.S4, V29.S4
	VZIP1 V10.S4, V5.S4, V30.S4
	VZIP2 V10.S4, V5.S4, V31.S4

	VZIP2 V28.D2, V24.D2, V0.D2
	VZIP1 V29.D2, V25.D2, V1.D2
	VZIP2 V29.D2, V25.D2, V2.D2
	VZIP1 V30.D2, V26.D2, V3.D2
	VZIP2 V30.D2, V26.D2, V4.D2
	VZIP1 V31.D2, V27.D2, V5.D2

	VDUP R9, V25.H8
	VEOR V24.B16, V24.B16, V24.B16

	FILTER

	SMAX8H(20, 20, 24)
	SMIN8H(20, 20, 25)
	SMAX8H(9, 9, 24)
	SMIN8H(9, 9, 25)

	VZIP1 V20.H8, V10.H8, V26.H8
	VZIP2 V20.H8, V10.H8, V27.H8
	VZIP1 V11.H8, V9.H8, V28.H8
	VZIP2 V11.H8, V9.H8, V29.H8

	VZIP1 V28.S4, V26.S4, V0.S4
	VZIP2 V28.S4, V26.S4, V1.S4
	VZIP1 V29.S4, V27.S4, V2.S4
	VZIP2 V29.S4, V27.S4, V3.S4

	ADD $4, R6, R5

	VMOV V0.D[0], R8
	MOVD R8, (R5)
	ADD  R1, R5
	VMOV V0.D[1], R8
	MOVD R8, (R5)
	ADD  R1, R5
	VMOV V1.D[0], R8
	MOVD R8, (R5)
	ADD  R1, R5
	VMOV V1.D[1], R8
	MOVD R8, (R5)
	ADD  R1, R5
	VMOV V2.D[0], R8
	MOVD R8, (R5)
	ADD  R1, R5
	VMOV V2.D[1], R8
	MOVD R8, (R5)
	ADD  R1, R5
	VMOV V3.D[0], R8
	MOVD R8, (R5)
	ADD  R1, R5
	VMOV V3.D[1], R8
	MOVD R8, (R5)

	LSL $3, R1, R5
	ADD R5, R6

	VMOV V17.B16, V8.B16

	SUB  $1, R7
	CBNZ R7, cols16

	RET

// func deblockLuma16RowStrongNEON(pix *uint16, stride int, alpha, beta int32)
TEXT ·deblockLuma16RowStrongNEON(SB), NOSPLIT, $0-24
	MOVD pix+0(FP), R0
	MOVD stride+8(FP), R1
	MOVW alpha+16(FP), R3
	MOVW beta+20(FP), R4

	LSL $1, R1

	SUB R1, R0, R8
	SUB R1, R8, R9
	SUB R1, R9, R10
	SUB R1, R10, R11
	ADD R1, R0, R12
	ADD R1, R12, R13
	ADD R1, R13, R14

	STRONGSETUP

	MOVD $2, R7

shalf16:
	VLD1 (R11), [V0.H8]
	VLD1 (R10), [V1.H8]
	VLD1 (R9), [V2.H8]
	VLD1 (R8), [V3.H8]
	VLD1 (R0), [V4.H8]
	VLD1 (R12), [V5.H8]
	VLD1 (R13), [V6.H8]
	VLD1 (R14), [V7.H8]

	STRONG

	VST1 [V1.H8], (R10)
	VST1 [V2.H8], (R9)
	VST1 [V3.H8], (R8)
	VST1 [V4.H8], (R0)
	VST1 [V5.H8], (R12)
	VST1 [V6.H8], (R13)

	ADD $16, R0
	ADD $16, R8
	ADD $16, R9
	ADD $16, R10
	ADD $16, R11
	ADD $16, R12
	ADD $16, R13
	ADD $16, R14

	SUB  $1, R7
	CBNZ R7, shalf16

	RET

#define TRANS8IN \
	VZIP1 V25.H8, V24.H8, V0.H8 \
	VZIP2 V25.H8, V24.H8, V1.H8 \
	VZIP1 V27.H8, V26.H8, V2.H8 \
	VZIP2 V27.H8, V26.H8, V3.H8 \
	VZIP1 V29.H8, V28.H8, V4.H8 \
	VZIP2 V29.H8, V28.H8, V5.H8 \
	VZIP1 V31.H8, V30.H8, V6.H8 \
	VZIP2 V31.H8, V30.H8, V7.H8 \
	VZIP1 V2.S4, V0.S4, V24.S4  \
	VZIP2 V2.S4, V0.S4, V25.S4  \
	VZIP1 V3.S4, V1.S4, V26.S4  \
	VZIP2 V3.S4, V1.S4, V27.S4  \
	VZIP1 V6.S4, V4.S4, V28.S4  \
	VZIP2 V6.S4, V4.S4, V29.S4  \
	VZIP1 V7.S4, V5.S4, V30.S4  \
	VZIP2 V7.S4, V5.S4, V31.S4  \
	VZIP1 V28.D2, V24.D2, V0.D2 \
	VZIP2 V28.D2, V24.D2, V1.D2 \
	VZIP1 V29.D2, V25.D2, V2.D2 \
	VZIP2 V29.D2, V25.D2, V3.D2 \
	VZIP1 V30.D2, V26.D2, V4.D2 \
	VZIP2 V30.D2, V26.D2, V5.D2 \
	VZIP1 V31.D2, V27.D2, V6.D2 \
	VZIP2 V31.D2, V27.D2, V7.D2

#define TRANS8OUT \
	VZIP1 V1.H8, V0.H8, V24.H8  \
	VZIP2 V1.H8, V0.H8, V25.H8  \
	VZIP1 V3.H8, V2.H8, V26.H8  \
	VZIP2 V3.H8, V2.H8, V27.H8  \
	VZIP1 V5.H8, V4.H8, V28.H8  \
	VZIP2 V5.H8, V4.H8, V29.H8  \
	VZIP1 V7.H8, V6.H8, V30.H8  \
	VZIP2 V7.H8, V6.H8, V31.H8  \
	VZIP1 V26.S4, V24.S4, V0.S4 \
	VZIP2 V26.S4, V24.S4, V1.S4 \
	VZIP1 V27.S4, V25.S4, V2.S4 \
	VZIP2 V27.S4, V25.S4, V3.S4 \
	VZIP1 V30.S4, V28.S4, V4.S4 \
	VZIP2 V30.S4, V28.S4, V5.S4 \
	VZIP1 V31.S4, V29.S4, V6.S4 \
	VZIP2 V31.S4, V29.S4, V7.S4 \
	VZIP1 V4.D2, V0.D2, V24.D2  \
	VZIP2 V4.D2, V0.D2, V25.D2  \
	VZIP1 V5.D2, V1.D2, V26.D2  \
	VZIP2 V5.D2, V1.D2, V27.D2  \
	VZIP1 V6.D2, V2.D2, V28.D2  \
	VZIP2 V6.D2, V2.D2, V29.D2  \
	VZIP1 V7.D2, V3.D2, V30.D2  \
	VZIP2 V7.D2, V3.D2, V31.D2

// func deblockLuma16ColStrongNEON(pix *uint16, stride int, alpha, beta int32)
TEXT ·deblockLuma16ColStrongNEON(SB), NOSPLIT, $0-24
	MOVD pix+0(FP), R0
	MOVD stride+8(FP), R1
	MOVW alpha+16(FP), R3
	MOVW beta+20(FP), R4

	LSL $1, R1

	STRONGSETUP

	SUB  $8, R0, R6
	MOVD $2, R7

slines16:
	MOVD R6, R5
	VLD1 (R5), [V24.H8]
	ADD  R1, R5
	VLD1 (R5), [V25.H8]
	ADD  R1, R5
	VLD1 (R5), [V26.H8]
	ADD  R1, R5
	VLD1 (R5), [V27.H8]
	ADD  R1, R5
	VLD1 (R5), [V28.H8]
	ADD  R1, R5
	VLD1 (R5), [V29.H8]
	ADD  R1, R5
	VLD1 (R5), [V30.H8]
	ADD  R1, R5
	VLD1 (R5), [V31.H8]

	TRANS8IN

	STRONG

	TRANS8OUT

	MOVD R6, R5
	VST1 [V24.H8], (R5)
	ADD  R1, R5
	VST1 [V25.H8], (R5)
	ADD  R1, R5
	VST1 [V26.H8], (R5)
	ADD  R1, R5
	VST1 [V27.H8], (R5)
	ADD  R1, R5
	VST1 [V28.H8], (R5)
	ADD  R1, R5
	VST1 [V29.H8], (R5)
	ADD  R1, R5
	VST1 [V30.H8], (R5)
	ADD  R1, R5
	VST1 [V31.H8], (R5)

	LSL $3, R1, R5
	ADD R5, R6

	SUB  $1, R7
	CBNZ R7, slines16

	RET
