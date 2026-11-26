//go:build riscv64 && riscv64.rva23u64 && !noasm

#include "textflag.h"

#define IDCT1D \
	VADDVV V3, V1, V5 \
	VSUBVV V3, V1, V6 \
	VSRAVI $1, V2, V7 \
	VSUBVV V4, V7, V7 \
	VSRAVI $1, V4, V8 \
	VADDVV V8, V2, V8 \
	VADDVV V8, V5, V1 \
	VADDVV V7, V6, V2 \
	VSUBVV V7, V6, V3 \
	VSUBVV V8, V5, V4

#define IDCT4 \
	MOV     $4, X5                         \
	VSETVLI X5, E32, M1, TA, MA, X0        \
	MOV     $16, X6                        \
	VLSE32V (X12), X6, V1                  \
	ADD     $4, X12, X7                    \
	VLSE32V (X7), X6, V2                   \
	ADD     $8, X12, X7                    \
	VLSE32V (X7), X6, V3                   \
	ADD     $12, X12, X7                   \
	VLSE32V (X7), X6, V4                   \
	IDCT1D                                 \
	VSSE32V V1, X6, (X12)                  \
	ADD     $4, X12, X7                    \
	VSSE32V V2, X6, (X7)                   \
	ADD     $8, X12, X7                    \
	VSSE32V V3, X6, (X7)                   \
	ADD     $12, X12, X7                   \
	VSSE32V V4, X6, (X7)                   \
	VLE32V  (X12), V1                      \
	ADD     $16, X12, X7                   \
	VLE32V  (X7), V2                       \
	ADD     $32, X12, X7                   \
	VLE32V  (X7), V3                       \
	ADD     $48, X12, X7                   \
	VLE32V  (X7), V4                       \
	IDCT1D                                 \
	MOV     $32, X7                        \
	VADDVX  X7, V1, V1                     \
	VADDVX  X7, V2, V2                     \
	VADDVX  X7, V3, V3                     \
	VADDVX  X7, V4, V4                     \
	VSRAVI  $6, V1, V1                     \
	VSRAVI  $6, V2, V2                     \
	VSRAVI  $6, V3, V3                     \
	VSRAVI  $6, V4, V4

#define ROW8(v) \
	VSETVLI   X5, E32, M1, TA, MA, X0 \
	VLE8V     (X10), V16              \
	VZEXTVF4  V16, V17                \
	VADDVV    V17, v, v               \
	VMAXVX    X0, v, v                \
	VMINVX    X13, v, v               \
	VSETVLI   X5, E16, MF2, TA, MA, X0 \
	VNSRLWI   $0, v, V18              \
	VSETVLI   X5, E8, MF4, TA, MA, X0 \
	VNSRLWI   $0, V18, V19            \
	VSE8V     V19, (X10)              \
	ADD       X11, X10

#define ROW16(v) \
	VSETVLI   X5, E32, M1, TA, MA, X0 \
	VLE16V    (X10), V16              \
	VZEXTVF2  V16, V17                \
	VADDVV    V17, v, v               \
	VMAXVX    X0, v, v                \
	VMINVX    X13, v, v               \
	VSETVLI   X5, E16, MF2, TA, MA, X0 \
	VNSRLWI   $0, v, V18              \
	VSE16V    V18, (X10)              \
	ADD       X11, X10

// func idctAdd8RVV(dst *uint8, stride int, b *[16]int32)
TEXT ·idctAdd8RVV(SB), NOSPLIT, $0-24
	MOV dst+0(FP), X10
	MOV stride+8(FP), X11
	MOV b+16(FP), X12
	MOV $255, X13

	IDCT4

	ROW8(V1)
	ROW8(V2)
	ROW8(V3)
	ROW8(V4)

	RET

// func idctAdd16RVV(dst *uint16, stride int, b *[16]int32, maxVal int)
TEXT ·idctAdd16RVV(SB), NOSPLIT, $0-32
	MOV dst+0(FP), X10
	MOV stride+8(FP), X11
	MOV b+16(FP), X12
	MOV maxVal+24(FP), X13

	SLLI $1, X11

	IDCT4

	ROW16(V1)
	ROW16(V2)
	ROW16(V3)
	ROW16(V4)

	RET
