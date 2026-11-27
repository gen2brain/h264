//go:build arm64 && !noasm

#include "textflag.h"

#define RGB_MUL4S(m, n, d) WORD $(0x4EA09C00 | ((m) << 16) | ((n) << 5) | (d))
#define RGB_SQXTUN8B(n, d) WORD $(0x2E212800 | ((n) << 5) | (d))
#define RGB_SSHR4S(k, n, d) WORD $(0x4F000400 | ((64 - (k)) << 16) | ((n) << 5) | (d))
#define RGB_UQXTN2_8H(n, d) WORD $(0x6E614800 | ((n) << 5) | (d))
#define RGB_UQXTN4H(n, d) WORD $(0x2E614800 | ((n) << 5) | (d))

#define SETUP \
	MOVD  dst+0(FP), R0;  \
	MOVD  y+8(FP), R1;    \
	MOVD  cb+16(FP), R2;  \
	MOVD  cr+24(FP), R3;  \
	MOVD  n+32(FP), R4;   \
	MOVD  m+40(FP), R7;   \
	MOVW  0(R7), R5;      \
	VDUP  R5, V22.S4;     \
	MOVW  4(R7), R5;      \
	VDUP  R5, V16.S4;     \
	MOVW  8(R7), R5;      \
	VDUP  R5, V17.S4;     \
	MOVW  12(R7), R5;     \
	VDUP  R5, V18.S4;     \
	MOVW  16(R7), R5;     \
	VDUP  R5, V19.S4;     \
	MOVW  20(R7), R5;     \
	VDUP  R5, V23.S4;     \
	MOVD  $128, R5;       \
	VDUP  R5, V20.S4;     \
	VMOVI $255, V21.B16

#define LOAD_C1 \
	VLD1.P 8(R2), [V1.B8]; \
	VLD1.P 8(R3), [V2.B8]

#define LOAD_C2 \
	FMOVS (R2), F1;               \
	ADD   $4, R2;                 \
	VZIP1 V1.B16, V1.B16, V1.B16; \
	FMOVS (R3), F2;               \
	ADD   $4, R3;                 \
	VZIP1 V2.B16, V2.B16, V2.B16

#define NARROW(a, b, d) \
	RGB_SSHR4S(16, a, a); \
	RGB_SSHR4S(16, b, b); \
	RGB_UQXTN4H(a, 13);   \
	RGB_UQXTN2_8H(b, 13); \
	RGB_SQXTUN8B(13, d)

#define CONVERT \
	VUXTL  V0.B8, V6.H8;           \
	VUXTL  V6.H4, V4.S4;           \
	VUXTL2 V6.H8, V5.S4;           \
	RGB_MUL4S(22, 4, 4);           \
	RGB_MUL4S(22, 5, 5);           \
	VADD   V23.S4, V4.S4, V4.S4;   \
	VADD   V23.S4, V5.S4, V5.S4;   \
	VUXTL  V1.B8, V6.H8;           \
	VUXTL  V6.H4, V7.S4;           \
	VUXTL2 V6.H8, V8.S4;           \
	VSUB   V20.S4, V7.S4, V7.S4;   \
	VSUB   V20.S4, V8.S4, V8.S4;   \
	VUXTL  V2.B8, V6.H8;           \
	VUXTL  V6.H4, V9.S4;           \
	VUXTL2 V6.H8, V10.S4;          \
	VSUB   V20.S4, V9.S4, V9.S4;   \
	VSUB   V20.S4, V10.S4, V10.S4; \
	RGB_MUL4S(16, 9, 11);          \
	RGB_MUL4S(16, 10, 12);         \
	VADD   V4.S4, V11.S4, V11.S4;  \
	VADD   V5.S4, V12.S4, V12.S4;  \
	NARROW(11, 12, 0);             \
	RGB_MUL4S(19, 7, 11);          \
	RGB_MUL4S(19, 8, 12);          \
	VADD   V4.S4, V11.S4, V11.S4;  \
	VADD   V5.S4, V12.S4, V12.S4;  \
	NARROW(11, 12, 2);             \
	RGB_MUL4S(17, 7, 11);          \
	RGB_MUL4S(17, 8, 12);          \
	RGB_MUL4S(18, 9, 13);          \
	RGB_MUL4S(18, 10, 14);         \
	VADD   V11.S4, V4.S4, V15.S4;  \
	VADD   V13.S4, V15.S4, V15.S4; \
	VADD   V12.S4, V5.S4, V11.S4;  \
	VADD   V14.S4, V11.S4, V11.S4; \
	NARROW(15, 11, 1)

#define KERNEL(LOADC, loop) \
	SETUP;                 \
loop:                      \
	VLD1.P 8(R1), [V0.B8]; \
	LOADC;                 \
	CONVERT;               \
	VMOV   V21.B16, V3.B16; \
	VST4.P [V0.B8, V1.B8, V2.B8, V3.B8], 32(R0); \
	SUBS $8, R4;           \
	BNE  loop;             \
	RET

// func rgbaRowNEON(dst, y, cb, cr *uint8, n int, m *rgbMatrix)
TEXT ·rgbaRowNEON(SB), NOSPLIT, $0-48
	KERNEL(LOAD_C1, rgbaRowNEONloop)

// func rgba2RowNEON(dst, y, cb, cr *uint8, n int, m *rgbMatrix)
TEXT ·rgba2RowNEON(SB), NOSPLIT, $0-48
	KERNEL(LOAD_C2, rgba2RowNEONloop)
