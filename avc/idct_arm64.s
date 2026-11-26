//go:build arm64 && !noasm

#include "textflag.h"

#define SSHR1_4S(Vd, Vn)      WORD $(0x4f3f0400 | ((Vn) << 5) | (Vd))
#define SRSHR6_4S(Vd, Vn)     WORD $(0x4f3a2400 | ((Vn) << 5) | (Vd))
#define SQXTN4H(Vd, Vn)       WORD $(0x0e614800 | ((Vn) << 5) | (Vd))
#define SQXTN2_8H(Vd, Vn)     WORD $(0x4e614800 | ((Vn) << 5) | (Vd))
#define SQXTUN8B(Vd, Vn)      WORD $(0x2e212800 | ((Vn) << 5) | (Vd))
#define SQXTUN2_16B(Vd, Vn)   WORD $(0x6e212800 | ((Vn) << 5) | (Vd))
#define SQXTUN4H(Vd, Vn)      WORD $(0x2e612800 | ((Vn) << 5) | (Vd))
#define SQXTUN2_8H(Vd, Vn)    WORD $(0x6e612800 | ((Vn) << 5) | (Vd))
#define UMIN8H(Vd, Vn, Vm)    WORD $(0x6e606c00 | ((Vm) << 16) | ((Vn) << 5) | (Vd))

#define TRANSPOSE4 \
	VZIP1 V1.S4, V0.S4, V4.S4 \
	VZIP2 V1.S4, V0.S4, V5.S4 \
	VZIP1 V3.S4, V2.S4, V6.S4 \
	VZIP2 V3.S4, V2.S4, V7.S4 \
	VZIP1 V6.D2, V4.D2, V0.D2 \
	VZIP2 V6.D2, V4.D2, V1.D2 \
	VZIP1 V7.D2, V5.D2, V2.D2 \
	VZIP2 V7.D2, V5.D2, V3.D2

#define IDCT1D \
	VADD V2.S4, V0.S4, V4.S4 \
	VSUB V2.S4, V0.S4, V5.S4 \
	SSHR1_4S(6, 1)           \
	VSUB V3.S4, V6.S4, V6.S4 \
	SSHR1_4S(7, 3)           \
	VADD V7.S4, V1.S4, V7.S4 \
	VADD V7.S4, V4.S4, V0.S4 \
	VADD V6.S4, V5.S4, V1.S4 \
	VSUB V6.S4, V5.S4, V2.S4 \
	VSUB V7.S4, V4.S4, V3.S4

#define IDCT4 \
	VLD1 (R2), [V0.S4, V1.S4, V2.S4, V3.S4] \
	TRANSPOSE4                              \
	IDCT1D                                  \
	TRANSPOSE4                              \
	IDCT1D                                  \
	SRSHR6_4S(0, 0)                         \
	SRSHR6_4S(1, 1)                         \
	SRSHR6_4S(2, 2)                         \
	SRSHR6_4S(3, 3)

// func idctAdd8NEON(dst *uint8, stride int, b *[16]int32)
TEXT ·idctAdd8NEON(SB), NOSPLIT, $0-24
	MOVD dst+0(FP), R0
	MOVD stride+8(FP), R1
	MOVD b+16(FP), R2

	IDCT4

	ADD R1, R0, R3
	ADD R1, R3, R4
	ADD R1, R4, R5

	FMOVS (R0), F4
	FMOVS (R3), F5
	FMOVS (R4), F6
	FMOVS (R5), F7

	VUXTL V4.B8, V4.H8
	VUXTL V5.B8, V5.H8
	VUXTL V6.B8, V6.H8
	VUXTL V7.B8, V7.H8
	VUXTL V4.H4, V4.S4
	VUXTL V5.H4, V5.S4
	VUXTL V6.H4, V6.S4
	VUXTL V7.H4, V7.S4

	VADD V4.S4, V0.S4, V0.S4
	VADD V5.S4, V1.S4, V1.S4
	VADD V6.S4, V2.S4, V2.S4
	VADD V7.S4, V3.S4, V3.S4

	SQXTN4H(16, 0)
	SQXTN2_8H(16, 1)
	SQXTN4H(17, 2)
	SQXTN2_8H(17, 3)
	SQXTUN8B(18, 16)
	SQXTUN2_16B(18, 17)

	VMOV V18.S[0], R6
	MOVW R6, (R0)
	VMOV V18.S[1], R6
	MOVW R6, (R3)
	VMOV V18.S[2], R6
	MOVW R6, (R4)
	VMOV V18.S[3], R6
	MOVW R6, (R5)

	RET

// func idctAdd16NEON(dst *uint16, stride int, b *[16]int32, maxVal int)
TEXT ·idctAdd16NEON(SB), NOSPLIT, $0-32
	MOVD dst+0(FP), R0
	MOVD stride+8(FP), R1
	MOVD b+16(FP), R2
	MOVD maxVal+24(FP), R7

	LSL $1, R1

	IDCT4

	ADD R1, R0, R3
	ADD R1, R3, R4
	ADD R1, R4, R5

	FMOVD (R0), F4
	FMOVD (R3), F5
	FMOVD (R4), F6
	FMOVD (R5), F7

	VUXTL V4.H4, V4.S4
	VUXTL V5.H4, V5.S4
	VUXTL V6.H4, V6.S4
	VUXTL V7.H4, V7.S4

	VADD V4.S4, V0.S4, V0.S4
	VADD V5.S4, V1.S4, V1.S4
	VADD V6.S4, V2.S4, V2.S4
	VADD V7.S4, V3.S4, V3.S4

	VDUP R7, V19.H8

	SQXTUN4H(16, 0)
	SQXTUN2_8H(16, 1)
	SQXTUN4H(17, 2)
	SQXTUN2_8H(17, 3)
	UMIN8H(16, 16, 19)
	UMIN8H(17, 17, 19)

	VMOV V16.D[0], R6
	MOVD R6, (R0)
	VMOV V16.D[1], R6
	MOVD R6, (R3)
	VMOV V17.D[0], R6
	MOVD R6, (R4)
	VMOV V17.D[1], R6
	MOVD R6, (R5)

	RET
