//go:build arm64 && !noasm

#include "textflag.h"

#define SSHR5_8H(Vd, Vn)       WORD $(0x4f1b0400 | ((Vn) << 5) | (Vd))
#define SQXTUN8B(Vd, Vn)       WORD $(0x2e212800 | ((Vn) << 5) | (Vd))
#define URHADD8B(Vd, Vn, Vm)   WORD $(0x2e201400 | ((Vm) << 16) | ((Vn) << 5) | (Vd))
#define SXTL4S(Vd, Vn)         WORD $(0x0f10a400 | ((Vn) << 5) | (Vd))
#define SXTL2_4S(Vd, Vn)       WORD $(0x4f10a400 | ((Vn) << 5) | (Vd))
#define SQRSHRUN10_4H(Vd, Vn)  WORD $(0x2f168c00 | ((Vn) << 5) | (Vd))
#define SQRSHRUN10_2_8H(Vd, Vn) WORD $(0x6f168c00 | ((Vn) << 5) | (Vd))
#define UQXTN8B(Vd, Vn)        WORD $(0x2e214800 | ((Vn) << 5) | (Vd))

// TAP6S is TAP6 over four thirty-two bit lanes, for the second pass of the
// centre position where the intermediates no longer fit in sixteen bits.
#define TAP6S \
	VADD V21.S4, V20.S4, V24.S4 \
	VSHL $2, V24.S4, V24.S4     \
	VADD V22.S4, V19.S4, V25.S4 \
	VSUB V25.S4, V24.S4, V24.S4 \
	VSHL $2, V24.S4, V25.S4     \
	VADD V25.S4, V24.S4, V24.S4 \
	VADD V23.S4, V18.S4, V25.S4 \
	VADD V25.S4, V24.S4, V24.S4

// WIDEN sign extends the six intermediate rows in V0 to V5 into V18 to V23.
#define WIDEN_LO \
	SXTL4S(18, 0) \
	SXTL4S(19, 1) \
	SXTL4S(20, 2) \
	SXTL4S(21, 3) \
	SXTL4S(22, 4) \
	SXTL4S(23, 5)

#define WIDEN_HI \
	SXTL2_4S(18, 0) \
	SXTL2_4S(19, 1) \
	SXTL2_4S(20, 2) \
	SXTL2_4S(21, 3) \
	SXTL2_4S(22, 4) \
	SXTL2_4S(23, 5)

// TAP6 leaves the six-tap sum of 8.4.2.2.1 in V6, from the widened rows V0 to
// V5, using V7. a-5b+20c+20d-5e+f is (a+f) + 5*(4*(c+d) - (b+e)).
#define TAP6 \
	VADD V3.H8, V2.H8, V6.H8 \
	VSHL $2, V6.H8, V6.H8    \
	VADD V4.H8, V1.H8, V7.H8 \
	VSUB V7.H8, V6.H8, V6.H8 \
	VSHL $2, V6.H8, V7.H8    \
	VADD V7.H8, V6.H8, V6.H8 \
	VADD V5.H8, V0.H8, V7.H8 \
	VADD V7.H8, V6.H8, V6.H8

// ROUND turns the six-tap sum in V6 into eight clipped samples, (v+16)>>5
// saturated into the low half.
#define ROUND \
	VADD V16.H8, V6.H8, V6.H8 \
	SSHR5_8H(6, 6)            \
	SQXTUN8B(6, 6)

// TAPS points R7 to R12 at the six taps of the row at R2, and R13 at the
// integer sample the quarter-sample average of Table 8-12 uses.
#define TAPS \
	SUB  $2, R2, R7  \
	SUB  $1, R2, R8  \
	MOVD R2, R9      \
	ADD  $1, R2, R10 \
	ADD  $2, R2, R11 \
	ADD  $3, R2, R12 \
	ADD  R6, R2, R13

// ROWS is TAPS with the taps a row apart rather than a sample apart, R21
// holding the stride and R22 twice it.
#define ROWS \
	SUB  R22, R2, R7 \
	SUB  R21, R2, R8 \
	MOVD R2, R9      \
	ADD  R21, R2, R10 \
	ADD  R22, R2, R11 \
	ADD  R23, R2, R12 \
	ADD  R24, R2, R13

// func mcTapH8NEON(dst *uint8, dstStride int, src *uint8, srcStride, w, h, avg int)
//
// The horizontal six-tap of 8.4.2.2.1 over a w by h block, averaged with the
// integer sample at avg when that is not negative. w is 4, 8 or 16.
TEXT ·mcTapH8NEON(SB), NOSPLIT, $0-56
	MOVD dst+0(FP), R0
	MOVD dstStride+8(FP), R1
	MOVD src+16(FP), R2
	MOVD srcStride+24(FP), R3
	MOVD w+32(FP), R4
	MOVD h+40(FP), R5
	MOVD avg+48(FP), R6

	MOVD $16, R19
	VDUP R19, V16.H8

	CMP $4, R4
	BEQ w4rows

w8rows:
	TAPS

	MOVD R0, R20
	LSR  $3, R4, R14

w8chunk:
	VLD1 (R7), [V0.B8]
	VLD1 (R8), [V1.B8]
	VLD1 (R9), [V2.B8]
	VLD1 (R10), [V3.B8]
	VLD1 (R11), [V4.B8]
	VLD1 (R12), [V5.B8]

	VUXTL V0.B8, V0.H8
	VUXTL V1.B8, V1.H8
	VUXTL V2.B8, V2.H8
	VUXTL V3.B8, V3.H8
	VUXTL V4.B8, V4.H8
	VUXTL V5.B8, V5.H8

	TAP6
	ROUND

	CMP  $0, R6
	BLT  w8store
	VLD1 (R13), [V8.B8]
	URHADD8B(6, 6, 8)

w8store:
	VST1 [V6.B8], (R20)

	ADD $8, R7
	ADD $8, R8
	ADD $8, R9
	ADD $8, R10
	ADD $8, R11
	ADD $8, R12
	ADD $8, R13
	ADD $8, R20

	SUB  $1, R14
	CBNZ R14, w8chunk

	ADD  R3, R2
	ADD  R1, R0
	SUB  $1, R5
	CBNZ R5, w8rows

	RET

	// A four wide block is only guaranteed src[-2] to src[w+2], so its rows
	// are loaded four bytes at a time rather than eight.
w4rows:
	TAPS

	FMOVS (R7), F0
	FMOVS (R8), F1
	FMOVS (R9), F2
	FMOVS (R10), F3
	FMOVS (R11), F4
	FMOVS (R12), F5

	VUXTL V0.B8, V0.H8
	VUXTL V1.B8, V1.H8
	VUXTL V2.B8, V2.H8
	VUXTL V3.B8, V3.H8
	VUXTL V4.B8, V4.H8
	VUXTL V5.B8, V5.H8

	TAP6
	ROUND

	CMP   $0, R6
	BLT   w4store
	FMOVS (R13), F8
	URHADD8B(6, 6, 8)

w4store:
	FMOVS F6, (R0)

	ADD  R3, R2
	ADD  R1, R0
	SUB  $1, R5
	CBNZ R5, w4rows

	RET

// func mcTapV8NEON(dst *uint8, dstStride int, src *uint8, srcStride, w, h, avg int)
//
// The vertical six-tap of 8.4.2.2.1 over a w by h block, averaged with the
// integer sample avg rows away when that is not negative. w is 4, 8 or 16.
TEXT ·mcTapV8NEON(SB), NOSPLIT, $0-56
	MOVD dst+0(FP), R0
	MOVD dstStride+8(FP), R1
	MOVD src+16(FP), R2
	MOVD srcStride+24(FP), R3
	MOVD w+32(FP), R4
	MOVD h+40(FP), R5
	MOVD avg+48(FP), R6

	MOVD $16, R19
	VDUP R19, V16.H8

	MOVD R3, R21
	ADD  R3, R3, R22
	ADD  R3, R22, R23
	MUL  R3, R6, R24

	CMP $4, R4
	BEQ v4rows

v8rows:
	ROWS

	MOVD R0, R20
	LSR  $3, R4, R14

v8chunk:
	VLD1 (R7), [V0.B8]
	VLD1 (R8), [V1.B8]
	VLD1 (R9), [V2.B8]
	VLD1 (R10), [V3.B8]
	VLD1 (R11), [V4.B8]
	VLD1 (R12), [V5.B8]

	VUXTL V0.B8, V0.H8
	VUXTL V1.B8, V1.H8
	VUXTL V2.B8, V2.H8
	VUXTL V3.B8, V3.H8
	VUXTL V4.B8, V4.H8
	VUXTL V5.B8, V5.H8

	TAP6
	ROUND

	CMP  $0, R6
	BLT  v8store
	VLD1 (R13), [V8.B8]
	URHADD8B(6, 6, 8)

v8store:
	VST1 [V6.B8], (R20)

	ADD $8, R7
	ADD $8, R8
	ADD $8, R9
	ADD $8, R10
	ADD $8, R11
	ADD $8, R12
	ADD $8, R13
	ADD $8, R20

	SUB  $1, R14
	CBNZ R14, v8chunk

	ADD  R3, R2
	ADD  R1, R0
	SUB  $1, R5
	CBNZ R5, v8rows

	RET

	// A four wide block is only guaranteed its own w samples, so its rows are
	// loaded four bytes at a time rather than eight.
v4rows:
	ROWS

	FMOVS (R7), F0
	FMOVS (R8), F1
	FMOVS (R9), F2
	FMOVS (R10), F3
	FMOVS (R11), F4
	FMOVS (R12), F5

	VUXTL V0.B8, V0.H8
	VUXTL V1.B8, V1.H8
	VUXTL V2.B8, V2.H8
	VUXTL V3.B8, V3.H8
	VUXTL V4.B8, V4.H8
	VUXTL V5.B8, V5.H8

	TAP6
	ROUND

	CMP   $0, R6
	BLT   v4store
	FMOVS (R13), F8
	URHADD8B(6, 6, 8)

v4store:
	FMOVS F6, (R0)

	ADD  R3, R2
	ADD  R1, R0
	SUB  $1, R5
	CBNZ R5, v4rows

	RET

// func mcDiag8NEON(dst *uint8, dstStride int, src *uint8, srcStride, w, h, dx, dy int)
//
// The diagonal quarter-sample positions of 8.4.2.2.1, the horizontal half
// sample of the row dy below averaged with the vertical half sample of the
// column dx across. w is 4, 8 or 16.
TEXT ·mcDiag8NEON(SB), NOSPLIT, $0-64
	MOVD dst+0(FP), R0
	MOVD dstStride+8(FP), R1
	MOVD src+16(FP), R2
	MOVD srcStride+24(FP), R3
	MOVD w+32(FP), R4
	MOVD h+40(FP), R5
	MOVD dx+48(FP), R25
	MOVD dy+56(FP), R26

	MOVD $16, R19
	VDUP R19, V16.H8

	MOVD R3, R21
	ADD  R3, R3, R22
	ADD  R3, R22, R23

	MUL R3, R26, R26
	ADD R26, R2, R26

	ADD R25, R2, R25

	CMP $4, R4
	BEQ g4rows

g8rows:
	SUB $2, R26, R7
	SUB $1, R26, R8
	MOVD R26, R9
	ADD $1, R26, R10
	ADD $2, R26, R11
	ADD $3, R26, R12

	SUB R22, R25, R13
	SUB R21, R25, R14
	MOVD R25, R15
	ADD R21, R25, R16
	ADD R22, R25, R17
	ADD R23, R25, R6

	MOVD R0, R20
	LSR  $3, R4, R24

g8chunk:
	VLD1 (R7), [V0.B8]
	VLD1 (R8), [V1.B8]
	VLD1 (R9), [V2.B8]
	VLD1 (R10), [V3.B8]
	VLD1 (R11), [V4.B8]
	VLD1 (R12), [V5.B8]

	VUXTL V0.B8, V0.H8
	VUXTL V1.B8, V1.H8
	VUXTL V2.B8, V2.H8
	VUXTL V3.B8, V3.H8
	VUXTL V4.B8, V4.H8
	VUXTL V5.B8, V5.H8

	TAP6
	ROUND
	VMOV V6.B16, V17.B16

	VLD1 (R13), [V0.B8]
	VLD1 (R14), [V1.B8]
	VLD1 (R15), [V2.B8]
	VLD1 (R16), [V3.B8]
	VLD1 (R17), [V4.B8]
	VLD1 (R6), [V5.B8]

	VUXTL V0.B8, V0.H8
	VUXTL V1.B8, V1.H8
	VUXTL V2.B8, V2.H8
	VUXTL V3.B8, V3.H8
	VUXTL V4.B8, V4.H8
	VUXTL V5.B8, V5.H8

	TAP6
	ROUND

	URHADD8B(6, 6, 17)
	VST1 [V6.B8], (R20)

	ADD $8, R7
	ADD $8, R8
	ADD $8, R9
	ADD $8, R10
	ADD $8, R11
	ADD $8, R12
	ADD $8, R13
	ADD $8, R14
	ADD $8, R15
	ADD $8, R16
	ADD $8, R17
	ADD $8, R6
	ADD $8, R20

	SUB  $1, R24
	CBNZ R24, g8chunk

	ADD  R3, R25
	ADD  R3, R26
	ADD  R1, R0
	SUB  $1, R5
	CBNZ R5, g8rows

	RET

	// A four wide block is only guaranteed src[-2] to src[w+2] either way, so
	// its rows are loaded four bytes at a time rather than eight.
g4rows:
	SUB $2, R26, R7
	SUB $1, R26, R8
	MOVD R26, R9
	ADD $1, R26, R10
	ADD $2, R26, R11
	ADD $3, R26, R12

	SUB R22, R25, R13
	SUB R21, R25, R14
	MOVD R25, R15
	ADD R21, R25, R16
	ADD R22, R25, R17
	ADD R23, R25, R6

	FMOVS (R7), F0
	FMOVS (R8), F1
	FMOVS (R9), F2
	FMOVS (R10), F3
	FMOVS (R11), F4
	FMOVS (R12), F5

	VUXTL V0.B8, V0.H8
	VUXTL V1.B8, V1.H8
	VUXTL V2.B8, V2.H8
	VUXTL V3.B8, V3.H8
	VUXTL V4.B8, V4.H8
	VUXTL V5.B8, V5.H8

	TAP6
	ROUND
	VMOV V6.B16, V17.B16

	FMOVS (R13), F0
	FMOVS (R14), F1
	FMOVS (R15), F2
	FMOVS (R16), F3
	FMOVS (R17), F4
	FMOVS (R6), F5

	VUXTL V0.B8, V0.H8
	VUXTL V1.B8, V1.H8
	VUXTL V2.B8, V2.H8
	VUXTL V3.B8, V3.H8
	VUXTL V4.B8, V4.H8
	VUXTL V5.B8, V5.H8

	TAP6
	ROUND

	URHADD8B(6, 6, 17)
	FMOVS F6, (R0)

	ADD  R3, R25
	ADD  R3, R26
	ADD  R1, R0
	SUB  $1, R5
	CBNZ R5, g4rows

	RET

// func mcTapHV8NEON(dst *uint8, dstStride int, src *uint8, srcStride int, inter *int16, avg *uint8, w, h int)
//
// The centre position of 8.4.2.2.1. The horizontal six-tap of every row lands
// unrounded in inter, whose rows are a fixed sixteen samples apart, and the
// vertical six-tap of those needs thirty-two bits. avg is the half sample the
// four positions beside the centre average with, or nil at the centre itself.
// w is 4, 8 or 16.
TEXT ·mcTapHV8NEON(SB), NOSPLIT, $0-64
	MOVD dst+0(FP), R0
	MOVD dstStride+8(FP), R1
	MOVD src+16(FP), R2
	MOVD srcStride+24(FP), R3
	MOVD inter+32(FP), R4
	MOVD avg+40(FP), R5
	MOVD w+48(FP), R6
	MOVD h+56(FP), R25

	MOVD $16, R19
	VDUP R19, V16.H8

	SUB R3, R2, R26
	SUB R3, R26, R26

	ADD  $5, R25, R24
	MOVD R4, R23

	CMP $4, R6
	BEQ q4pass

q8pass:
	SUB $2, R26, R7
	SUB $1, R26, R8
	MOVD R26, R9
	ADD $1, R26, R10
	ADD $2, R26, R11
	ADD $3, R26, R12

	MOVD R23, R20
	LSR  $3, R6, R14

q8chunk:
	VLD1 (R7), [V0.B8]
	VLD1 (R8), [V1.B8]
	VLD1 (R9), [V2.B8]
	VLD1 (R10), [V3.B8]
	VLD1 (R11), [V4.B8]
	VLD1 (R12), [V5.B8]

	VUXTL V0.B8, V0.H8
	VUXTL V1.B8, V1.H8
	VUXTL V2.B8, V2.H8
	VUXTL V3.B8, V3.H8
	VUXTL V4.B8, V4.H8
	VUXTL V5.B8, V5.H8

	TAP6
	VST1 [V6.H8], (R20)

	ADD $8, R7
	ADD $8, R8
	ADD $8, R9
	ADD $8, R10
	ADD $8, R11
	ADD $8, R12
	ADD $16, R20

	SUB  $1, R14
	CBNZ R14, q8chunk

	ADD  R3, R26
	ADD  $32, R23
	SUB  $1, R24
	CBNZ R24, q8pass

	JMP second

q4pass:
	SUB $2, R26, R7
	SUB $1, R26, R8
	MOVD R26, R9
	ADD $1, R26, R10
	ADD $2, R26, R11
	ADD $3, R26, R12

	FMOVS (R7), F0
	FMOVS (R8), F1
	FMOVS (R9), F2
	FMOVS (R10), F3
	FMOVS (R11), F4
	FMOVS (R12), F5

	VUXTL V0.B8, V0.H8
	VUXTL V1.B8, V1.H8
	VUXTL V2.B8, V2.H8
	VUXTL V3.B8, V3.H8
	VUXTL V4.B8, V4.H8
	VUXTL V5.B8, V5.H8

	TAP6
	FMOVD F6, (R23)

	ADD  R3, R26
	ADD  $32, R23
	SUB  $1, R24
	CBNZ R24, q4pass

second:
	MOVD R4, R23

q2rows:
	MOVD R23, R17
	MOVD R0, R20
	MOVD R5, R13
	MOVD R6, R14

q2cols:
	VLD1 (R17), [V0.H8]
	ADD  $32, R17, R19
	VLD1 (R19), [V1.H8]
	ADD  $64, R17, R19
	VLD1 (R19), [V2.H8]
	ADD  $96, R17, R19
	VLD1 (R19), [V3.H8]
	ADD  $128, R17, R19
	VLD1 (R19), [V4.H8]
	ADD  $160, R17, R19
	VLD1 (R19), [V5.H8]

	WIDEN_LO
	TAP6S
	VMOV V24.B16, V26.B16

	WIDEN_HI
	TAP6S

	SQRSHRUN10_4H(27, 26)
	SQRSHRUN10_2_8H(27, 24)
	UQXTN8B(27, 27)

	CBZ R5, q2store

	CMP   $4, R14
	BEQ   q2avg4
	VLD1  (R13), [V8.B8]
	JMP   q2avg

q2avg4:
	FMOVS (R13), F8

q2avg:
	URHADD8B(27, 27, 8)

q2store:
	CMP   $4, R14
	BEQ   q2store4
	VST1  [V27.B8], (R20)

	ADD $16, R17
	ADD $8, R20
	ADD $8, R13
	SUB $8, R14
	CBNZ R14, q2cols

	JMP q2rowdone

q2store4:
	FMOVS F27, (R20)

q2rowdone:
	ADD  $32, R23
	ADD  R1, R0

	CBZ  R5, q2next
	ADD  R6, R5

q2next:
	SUB  $1, R25
	CBNZ R25, q2rows

	RET

#define UADDL4S(Vd, Vn, Vm)    WORD $(0x2e600000 | ((Vm) << 16) | ((Vn) << 5) | (Vd))
#define UADDL2_4S(Vd, Vn, Vm)  WORD $(0x6e600000 | ((Vm) << 16) | ((Vn) << 5) | (Vd))
#define SQRSHRUN5_4H(Vd, Vn)   WORD $(0x2f1b8c00 | ((Vn) << 5) | (Vd))
#define SQRSHRUN5_2_8H(Vd, Vn) WORD $(0x6f1b8c00 | ((Vn) << 5) | (Vd))
#define UMIN8H(Vd, Vn, Vm)     WORD $(0x6e606c00 | ((Vm) << 16) | ((Vn) << 5) | (Vd))
#define URHADD8H(Vd, Vn, Vm)   WORD $(0x6e601400 | ((Vm) << 16) | ((Vn) << 5) | (Vd))

#define SUM16 \
	VSHL $2, V20.S4, V24.S4     \
	VSUB V21.S4, V24.S4, V24.S4 \
	VSHL $2, V24.S4, V25.S4     \
	VADD V25.S4, V24.S4, V24.S4 \
	VADD V22.S4, V24.S4, V24.S4

#define SUM16LO \
	UADDL4S(20, 2, 3) \
	UADDL4S(21, 1, 4) \
	UADDL4S(22, 0, 5) \
	SUM16

#define SUM16HI \
	UADDL2_4S(20, 2, 3) \
	UADDL2_4S(21, 1, 4) \
	UADDL2_4S(22, 0, 5) \
	SUM16

#define TAP16(Vd) \
	SUM16LO               \
	SQRSHRUN5_4H(Vd, 24)  \
	SUM16HI               \
	SQRSHRUN5_2_8H(Vd, 24) \
	UMIN8H(Vd, Vd, 17)

#define TAP16S(Vd) \
	SUM16LO              \
	SQRSHRUN5_4H(Vd, 24) \
	UMIN8H(Vd, Vd, 17)

#define TAPS16 \
	SUB  $4, R2, R7  \
	SUB  $2, R2, R8  \
	MOVD R2, R9      \
	ADD  $2, R2, R10 \
	ADD  $4, R2, R11 \
	ADD  $6, R2, R12 \
	ADD  R6, R2, R13

#define LOAD16 \
	VLD1 (R7), [V0.H8]  \
	VLD1 (R8), [V1.H8]  \
	VLD1 (R9), [V2.H8]  \
	VLD1 (R10), [V3.H8] \
	VLD1 (R11), [V4.H8] \
	VLD1 (R12), [V5.H8]

#define LOAD16S \
	FMOVD (R7), F0  \
	FMOVD (R8), F1  \
	FMOVD (R9), F2  \
	FMOVD (R10), F3 \
	FMOVD (R11), F4 \
	FMOVD (R12), F5

#define STRIDES16 \
	LSL  $1, R3, R21  \
	ADD  R21, R21, R22 \
	ADD  R21, R22, R23

// func mcTapH16NEON(dst *uint16, dstStride int, src *uint16, srcStride, w, h, avg, maxVal int)
TEXT ·mcTapH16NEON(SB), NOSPLIT, $0-64
	MOVD dst+0(FP), R0
	MOVD dstStride+8(FP), R1
	MOVD src+16(FP), R2
	MOVD srcStride+24(FP), R3
	MOVD w+32(FP), R4
	MOVD h+40(FP), R5
	MOVD avg+48(FP), R6
	MOVD maxVal+56(FP), R19

	LSL $1, R1
	LSL $1, R3
	LSL $1, R6

	VDUP R19, V17.H8

	CMP $4, R4
	BEQ hw4rows

hw8rows:
	TAPS16

	MOVD R0, R20
	LSR  $3, R4, R14

hw8chunk:
	LOAD16
	TAP16(6)

	CMP  $0, R6
	BLT  hw8store
	VLD1 (R13), [V8.H8]
	URHADD8H(6, 6, 8)

hw8store:
	VST1 [V6.H8], (R20)

	ADD $16, R7
	ADD $16, R8
	ADD $16, R9
	ADD $16, R10
	ADD $16, R11
	ADD $16, R12
	ADD $16, R13
	ADD $16, R20

	SUB  $1, R14
	CBNZ R14, hw8chunk

	ADD  R3, R2
	ADD  R1, R0
	SUB  $1, R5
	CBNZ R5, hw8rows

	RET

hw4rows:
	TAPS16
	LOAD16S
	TAP16S(6)

	CMP   $0, R6
	BLT   hw4store
	FMOVD (R13), F8
	URHADD8H(6, 6, 8)

hw4store:
	FMOVD F6, (R0)

	ADD  R3, R2
	ADD  R1, R0
	SUB  $1, R5
	CBNZ R5, hw4rows

	RET

// func mcTapV16NEON(dst *uint16, dstStride int, src *uint16, srcStride, w, h, avg, maxVal int)
TEXT ·mcTapV16NEON(SB), NOSPLIT, $0-64
	MOVD dst+0(FP), R0
	MOVD dstStride+8(FP), R1
	MOVD src+16(FP), R2
	MOVD srcStride+24(FP), R3
	MOVD w+32(FP), R4
	MOVD h+40(FP), R5
	MOVD avg+48(FP), R6
	MOVD maxVal+56(FP), R19

	LSL $1, R1
	STRIDES16
	MOVD R21, R3

	MUL R21, R6, R24

	VDUP R19, V17.H8

	CMP $4, R4
	BEQ vw4rows

vw8rows:
	ROWS

	MOVD R0, R20
	LSR  $3, R4, R14

vw8chunk:
	LOAD16
	TAP16(6)

	CMP  $0, R6
	BLT  vw8store
	VLD1 (R13), [V8.H8]
	URHADD8H(6, 6, 8)

vw8store:
	VST1 [V6.H8], (R20)

	ADD $16, R7
	ADD $16, R8
	ADD $16, R9
	ADD $16, R10
	ADD $16, R11
	ADD $16, R12
	ADD $16, R13
	ADD $16, R20

	SUB  $1, R14
	CBNZ R14, vw8chunk

	ADD  R3, R2
	ADD  R1, R0
	SUB  $1, R5
	CBNZ R5, vw8rows

	RET

vw4rows:
	ROWS
	LOAD16S
	TAP16S(6)

	CMP   $0, R6
	BLT   vw4store
	FMOVD (R13), F8
	URHADD8H(6, 6, 8)

vw4store:
	FMOVD F6, (R0)

	ADD  R3, R2
	ADD  R1, R0
	SUB  $1, R5
	CBNZ R5, vw4rows

	RET

// func mcDiag16NEON(dst *uint16, dstStride int, src *uint16, srcStride, w, h, dx, dy, maxVal int)
TEXT ·mcDiag16NEON(SB), NOSPLIT, $0-72
	MOVD dst+0(FP), R0
	MOVD dstStride+8(FP), R1
	MOVD src+16(FP), R15
	MOVD srcStride+24(FP), R3
	MOVD w+32(FP), R4
	MOVD h+40(FP), R5
	MOVD dx+48(FP), R25
	MOVD dy+56(FP), R6
	MOVD maxVal+64(FP), R19

	LSL $1, R1
	STRIDES16
	MOVD R21, R3

	MUL  R21, R6, R6
	LSL  $1, R25
	ADD  R15, R25, R25
	ADD  R6, R15, R15
	MOVD $0, R6
	MOVD $0, R24

	VDUP R19, V17.H8

	CMP $4, R4
	BEQ dw4rows

dw8rows:
	MOVD $0, R14

dw8chunk:
	ADD R14, R15, R2
	TAPS16
	LOAD16
	TAP16(6)

	ADD R14, R25, R2
	ROWS
	LOAD16
	TAP16(9)

	URHADD8H(6, 6, 9)
	ADD  R14, R0, R20
	VST1 [V6.H8], (R20)

	ADD $16, R14
	CMP R4<<1, R14
	BNE dw8chunk

	ADD  R3, R25
	ADD  R3, R15
	ADD  R1, R0
	SUB  $1, R5
	CBNZ R5, dw8rows

	RET

dw4rows:
	MOVD R15, R2
	TAPS16
	LOAD16S
	TAP16S(6)

	MOVD R25, R2
	ROWS
	LOAD16S
	TAP16S(9)

	URHADD8H(6, 6, 9)
	FMOVD F6, (R0)

	ADD  R3, R25
	ADD  R3, R15
	ADD  R1, R0
	SUB  $1, R5
	CBNZ R5, dw4rows

	RET

#define ROWS32 \
	MOVD R7, R8              \
	VLD1 (R8), [V18.S4]      \
	ADD  $64, R8             \
	VLD1 (R8), [V19.S4]      \
	ADD  $64, R8             \
	VLD1 (R8), [V20.S4]      \
	ADD  $64, R8             \
	VLD1 (R8), [V21.S4]      \
	ADD  $64, R8             \
	VLD1 (R8), [V22.S4]      \
	ADD  $64, R8             \
	VLD1 (R8), [V23.S4]

// func mcTapHV16NEON(dst *uint16, dstStride int, src *uint16, srcStride int, inter *int32, avg *uint16, w, h, maxVal int)
TEXT ·mcTapHV16NEON(SB), NOSPLIT, $0-72
	MOVD dst+0(FP), R0
	MOVD dstStride+8(FP), R1
	MOVD src+16(FP), R2
	MOVD srcStride+24(FP), R3
	MOVD inter+32(FP), R15
	MOVD avg+40(FP), R22
	MOVD w+48(FP), R4
	MOVD h+56(FP), R5
	MOVD maxVal+64(FP), R19

	LSL $1, R1
	LSL $1, R3
	MOVD $0, R6

	VDUP R19, V17.H8

	SUB R3, R2
	SUB R3, R2
	ADD $5, R5, R25
	MOVD R15, R23

	CMP $4, R4
	BEQ hv4p1

hv8p1:
	MOVD $0, R14

hv8p1chunk:
	ADD R14, R2
	TAPS16
	SUB R14, R2
	LOAD16

	SUM16LO
	ADD  R14<<1, R23, R20
	VST1 [V24.S4], (R20)
	SUM16HI
	ADD  $16, R20
	VST1 [V24.S4], (R20)

	ADD $16, R14
	CMP R4<<1, R14
	BNE hv8p1chunk

	ADD  R3, R2
	ADD  $64, R23
	SUB  $1, R25
	CBNZ R25, hv8p1

	B hvp2

hv4p1:
	TAPS16
	LOAD16S
	SUM16LO
	VST1 [V24.S4], (R23)

	ADD  R3, R2
	ADD  $64, R23
	SUB  $1, R25
	CBNZ R25, hv4p1

	CMP $4, R4
	BEQ hv4p2

hvp2:
	LSL $1, R4, R24

hv8p2:
	MOVD $0, R14

hv8p2chunk:
	ADD R14<<1, R15, R7
	ROWS32
	TAP6S
	SQRSHRUN10_4H(6, 24)
	ADD $16, R7
	ROWS32
	TAP6S
	SQRSHRUN10_2_8H(6, 24)
	UMIN8H(6, 6, 17)

	CBZ  R22, hv8store
	ADD  R14, R22, R20
	VLD1 (R20), [V8.H8]
	URHADD8H(6, 6, 8)

hv8store:
	ADD  R14, R0, R20
	VST1 [V6.H8], (R20)

	ADD $16, R14
	CMP R14, R24
	BNE hv8p2chunk

	CBZ R22, hv8next
	ADD R24, R22

hv8next:
	ADD  $64, R15
	ADD  R1, R0
	SUB  $1, R5
	CBNZ R5, hv8p2

	RET

hv4p2:
	MOVD R15, R7
	ROWS32
	TAP6S
	SQRSHRUN10_4H(6, 24)
	UMIN8H(6, 6, 17)

	CBZ   R22, hv4store
	FMOVD (R22), F8
	URHADD8H(6, 6, 8)
	ADD   $8, R22

hv4store:
	FMOVD F6, (R0)

	ADD  $64, R15
	ADD  R1, R0
	SUB  $1, R5
	CBNZ R5, hv4p2

	RET
