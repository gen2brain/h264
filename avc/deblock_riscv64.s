//go:build riscv64 && riscv64.rva23u64 && !noasm

#include "textflag.h"

#define TCSPREAD \
	VIDV      V15                \
	VADDVX    X26, V15, V15      \
	VSRLVI    $2, V15, V15       \
	VMVVX     X21, V7            \
	MOV       $0, X25            \
	VMSGTVX   X25, V15, V0       \
	VMERGEVXM X22, V7, V0, V7    \
	MOV       $1, X25            \
	VMSGTVX   X25, V15, V0       \
	VMERGEVXM X23, V7, V0, V7    \
	MOV       $2, X25            \
	VMSGTVX   X25, V15, V0       \
	VMERGEVXM X24, V7, V0, V7

#define FILTER \
	VSUBVV    V4, V3, V17        \
	VRSUBVX   X0, V17, V21       \
	VMAXVV    V21, V17, V17      \
	VMSLTVX   X13, V17, V8       \
	VSUBVV    V3, V2, V17        \
	VRSUBVX   X0, V17, V21       \
	VMAXVV    V21, V17, V17      \
	VMSLTVX   X14, V17, V0       \
	VMANDMM   V0, V8, V8         \
	VSUBVV    V4, V5, V17        \
	VRSUBVX   X0, V17, V21       \
	VMAXVV    V21, V17, V17      \
	VMSLTVX   X14, V17, V0       \
	VMANDMM   V0, V8, V8         \
	MOV       $-1, X25           \
	VMSGTVX   X25, V7, V0        \
	VMANDMM   V0, V8, V8         \
	VSUBVV    V3, V1, V17        \
	VRSUBVX   X0, V17, V21       \
	VMAXVV    V21, V17, V17      \
	VMSLTVX   X14, V17, V9       \
	VSUBVV    V4, V6, V17        \
	VRSUBVX   X0, V17, V21       \
	VMAXVV    V21, V17, V17      \
	VMSLTVX   X14, V17, V10      \
	VMVVV     V7, V11            \
	VMANDMM   V9, V9, V0         \
	VADDVI    $1, V11, V0, V11   \
	VMANDMM   V10, V10, V0       \
	VADDVI    $1, V11, V0, V11   \
	VSUBVV    V3, V4, V12        \
	VSLLVI    $2, V12, V12       \
	VSUBVV    V5, V2, V17        \
	VADDVV    V17, V12, V12      \
	VADDVI    $4, V12, V12       \
	VSRAVI    $3, V12, V12       \
	VMINVV    V11, V12, V12      \
	VRSUBVX   X0, V11, V17       \
	VMAXVV    V17, V12, V12      \
	VADDVV    V4, V3, V13        \
	VADDVI    $1, V13, V13       \
	VSRAVI    $1, V13, V13       \
	VRSUBVX   X0, V7, V18        \
	VADDVV    V13, V1, V17       \
	VSLLVI    $1, V2, V21        \
	VSUBVV    V21, V17, V17      \
	VSRAVI    $1, V17, V17       \
	VMINVV    V7, V17, V17       \
	VMAXVV    V18, V17, V17      \
	VADDVV    V2, V17, V17       \
	VMANDMM   V9, V8, V0         \
	VMERGEVVM V17, V2, V0, V2    \
	VADDVV    V13, V6, V17       \
	VSLLVI    $1, V5, V21        \
	VSUBVV    V21, V17, V17      \
	VSRAVI    $1, V17, V17       \
	VMINVV    V7, V17, V17       \
	VMAXVV    V18, V17, V17      \
	VADDVV    V5, V17, V17       \
	VMANDMM   V10, V8, V0        \
	VMERGEVVM V17, V5, V0, V5    \
	VMANDMM   V8, V8, V0         \
	VADDVV    V12, V3, V17       \
	VMERGEVVM V17, V3, V0, V3    \
	VSUBVV    V12, V4, V17       \
	VMERGEVVM V17, V4, V0, V4    \
	VMAXVX    X0, V3, V3         \
	VMINVX    X30, V3, V3        \
	VMAXVX    X0, V4, V4         \
	VMINVX    X30, V4, V4

#define UNPACK \
	SLLI $48, X12, X21  \
	SRAI $48, X21, X21  \
	SRLI $16, X12, X22  \
	SLLI $48, X22, X22  \
	SRAI $48, X22, X22  \
	SRLI $32, X12, X23  \
	SLLI $48, X23, X23  \
	SRAI $48, X23, X23  \
	SRAI $48, X12, X24

// func deblockLumaRowRVV(pix *uint8, stride int, tc0 uint64, alpha, beta int32)
//
// The bS below four filter of 8.7.2.3 over the sixteen samples of one edge
// between rows, whatever vector length the board has.
TEXT ·deblockLumaRowRVV(SB), NOSPLIT, $0-32
	MOV  pix+0(FP), X10
	MOV  stride+8(FP), X11
	MOV  tc0+16(FP), X12
	MOVW alpha+24(FP), X13
	MOVW beta+28(FP), X14

	SUB X11, X10, X16
	SUB X11, X16, X17
	SUB X11, X17, X18
	ADD X11, X10, X19
	ADD X11, X19, X20

	UNPACK

	MOV $255, X30
	MOV $16, X31
	MOV $0, X26

rows:
	VSETVLI X31, E16, M1, TA, MA, X28

	TCSPREAD

	VLE8V    (X18), V16
	VZEXTVF2 V16, V1
	VLE8V    (X17), V16
	VZEXTVF2 V16, V2
	VLE8V    (X16), V16
	VZEXTVF2 V16, V3
	VLE8V    (X10), V16
	VZEXTVF2 V16, V4
	VLE8V    (X19), V16
	VZEXTVF2 V16, V5
	VLE8V    (X20), V16
	VZEXTVF2 V16, V6

	FILTER

	VSETVLI X28, E8, MF2, TA, MA, X29

	VNCLIPUWI $0, V2, V21
	VSE8V     V21, (X17)
	VNCLIPUWI $0, V3, V21
	VSE8V     V21, (X16)
	VNCLIPUWI $0, V4, V21
	VSE8V     V21, (X10)
	VNCLIPUWI $0, V5, V21
	VSE8V     V21, (X19)

	ADD X28, X10
	ADD X28, X16
	ADD X28, X17
	ADD X28, X18
	ADD X28, X19
	ADD X28, X20
	ADD X28, X26

	SUB  X28, X31
	BNEZ X31, rows

	RET

// func deblockLumaColRVV(pix *uint8, stride int, tc0 uint64, alpha, beta int32)
//
// The same filter over an edge between columns, where one lane is one line and
// the samples of a line lie along a row.
TEXT ·deblockLumaColRVV(SB), NOSPLIT, $0-32
	MOV  pix+0(FP), X10
	MOV  stride+8(FP), X11
	MOV  tc0+16(FP), X12
	MOVW alpha+24(FP), X13
	MOVW beta+28(FP), X14

	ADD $-1, X10, X16
	ADD $-2, X10, X17
	ADD $-3, X10, X18
	ADD $1, X10, X19
	ADD $2, X10, X20

	UNPACK

	MOV $255, X30
	MOV $16, X31
	MOV $0, X26

cols:
	VSETVLI X31, E16, M1, TA, MA, X28

	TCSPREAD

	VLSE8V   (X18), X11, V16
	VZEXTVF2 V16, V1
	VLSE8V   (X17), X11, V16
	VZEXTVF2 V16, V2
	VLSE8V   (X16), X11, V16
	VZEXTVF2 V16, V3
	VLSE8V   (X10), X11, V16
	VZEXTVF2 V16, V4
	VLSE8V   (X19), X11, V16
	VZEXTVF2 V16, V5
	VLSE8V   (X20), X11, V16
	VZEXTVF2 V16, V6

	FILTER

	VSETVLI X28, E8, MF2, TA, MA, X29

	VNCLIPUWI $0, V2, V21
	VSSE8V    V21, X11, (X17)
	VNCLIPUWI $0, V3, V21
	VSSE8V    V21, X11, (X16)
	VNCLIPUWI $0, V4, V21
	VSSE8V    V21, X11, (X10)
	VNCLIPUWI $0, V5, V21
	VSSE8V    V21, X11, (X19)

	MUL X28, X11, X29

	ADD X29, X10
	ADD X29, X16
	ADD X29, X17
	ADD X29, X18
	ADD X29, X19
	ADD X29, X20
	ADD X28, X26

	SUB  X28, X31
	BNEZ X31, cols

	RET

#define CTCSPREAD \
	VIDV      V15                \
	VADDVX    X26, V15, V15      \
	VSRLVI    $1, V15, V15       \
	VMVVX     X21, V7            \
	MOV       $0, X25            \
	VMSGTVX   X25, V15, V0       \
	VMERGEVXM X22, V7, V0, V7    \
	MOV       $1, X25            \
	VMSGTVX   X25, V15, V0       \
	VMERGEVXM X23, V7, V0, V7    \
	MOV       $2, X25            \
	VMSGTVX   X25, V15, V0       \
	VMERGEVXM X24, V7, V0, V7

#define CHROMA \
	VSUBVV    V4, V3, V17        \
	VRSUBVX   X0, V17, V21       \
	VMAXVV    V21, V17, V17      \
	VMSLTVX   X13, V17, V8       \
	VSUBVV    V3, V2, V17        \
	VRSUBVX   X0, V17, V21       \
	VMAXVV    V21, V17, V17      \
	VMSLTVX   X14, V17, V0       \
	VMANDMM   V0, V8, V8         \
	VSUBVV    V4, V5, V17        \
	VRSUBVX   X0, V17, V21       \
	VMAXVV    V21, V17, V17      \
	VMSLTVX   X14, V17, V0       \
	VMANDMM   V0, V8, V8         \
	MOV       $-1, X25           \
	VMSGTVX   X25, V7, V9        \
	VMANDMM   V8, V9, V9         \
	MOV       $-2, X25           \
	VMSEQVX   X25, V7, V10       \
	VMANDMM   V8, V10, V10       \
	VSUBVV    V3, V4, V12        \
	VSLLVI    $2, V12, V12       \
	VSUBVV    V5, V2, V17        \
	VADDVV    V17, V12, V12      \
	VADDVI    $4, V12, V12       \
	VSRAVI    $3, V12, V12       \
	VMINVV    V7, V12, V12       \
	VRSUBVX   X0, V7, V17        \
	VMAXVV    V17, V12, V12      \
	VADDVV    V12, V3, V13       \
	VSUBVV    V12, V4, V14       \
	VSLLVI    $1, V2, V17        \
	VADDVV    V3, V17, V17       \
	VADDVV    V5, V17, V17       \
	VADDVI    $2, V17, V17       \
	VSRAVI    $2, V17, V17       \
	VSLLVI    $1, V5, V18        \
	VADDVV    V4, V18, V18       \
	VADDVV    V2, V18, V18       \
	VADDVI    $2, V18, V18       \
	VSRAVI    $2, V18, V18       \
	VMANDMM   V9, V9, V0         \
	VMERGEVVM V13, V3, V0, V3    \
	VMERGEVVM V14, V4, V0, V4    \
	VMANDMM   V10, V10, V0       \
	VMERGEVVM V17, V3, V0, V3    \
	VMERGEVVM V18, V4, V0, V4    \
	VMAXVX    X0, V3, V3         \
	VMINVX    X30, V3, V3        \
	VMAXVX    X0, V4, V4         \
	VMINVX    X30, V4, V4

// func deblockChromaRowRVV(pix *uint8, stride int, tc uint64, alpha, beta int32)
//
// 8.7.2.3 for chroma over the eight samples of one edge between rows.
TEXT ·deblockChromaRowRVV(SB), NOSPLIT, $0-32
	MOV  pix+0(FP), X10
	MOV  stride+8(FP), X11
	MOV  tc+16(FP), X12
	MOVW alpha+24(FP), X13
	MOVW beta+28(FP), X14

	SUB X11, X10, X16
	SUB X11, X16, X17
	ADD X11, X10, X19

	UNPACK

	MOV $255, X30
	MOV $8, X31
	MOV $0, X26

crows:
	VSETVLI X31, E16, M1, TA, MA, X28

	CTCSPREAD

	VLE8V    (X17), V16
	VZEXTVF2 V16, V2
	VLE8V    (X16), V16
	VZEXTVF2 V16, V3
	VLE8V    (X10), V16
	VZEXTVF2 V16, V4
	VLE8V    (X19), V16
	VZEXTVF2 V16, V5

	CHROMA

	VSETVLI X28, E8, MF2, TA, MA, X29

	VNCLIPUWI $0, V3, V21
	VSE8V     V21, (X16)
	VNCLIPUWI $0, V4, V21
	VSE8V     V21, (X10)

	ADD X28, X10
	ADD X28, X16
	ADD X28, X17
	ADD X28, X19
	ADD X28, X26

	SUB  X28, X31
	BNEZ X31, crows

	RET

// func deblockChromaColRVV(pix *uint8, stride int, tc uint64, alpha, beta int32)
//
// The same over an edge between columns.
TEXT ·deblockChromaColRVV(SB), NOSPLIT, $0-32
	MOV  pix+0(FP), X10
	MOV  stride+8(FP), X11
	MOV  tc+16(FP), X12
	MOVW alpha+24(FP), X13
	MOVW beta+28(FP), X14

	ADD $-1, X10, X16
	ADD $-2, X10, X17
	ADD $1, X10, X19

	UNPACK

	MOV $255, X30
	MOV $8, X31
	MOV $0, X26

ccols:
	VSETVLI X31, E16, M1, TA, MA, X28

	CTCSPREAD

	VLSE8V   (X17), X11, V16
	VZEXTVF2 V16, V2
	VLSE8V   (X16), X11, V16
	VZEXTVF2 V16, V3
	VLSE8V   (X10), X11, V16
	VZEXTVF2 V16, V4
	VLSE8V   (X19), X11, V16
	VZEXTVF2 V16, V5

	CHROMA

	VSETVLI X28, E8, MF2, TA, MA, X29

	VNCLIPUWI $0, V3, V21
	VSSE8V    V21, X11, (X16)
	VNCLIPUWI $0, V4, V21
	VSSE8V    V21, X11, (X10)

	MUL X28, X11, X29

	ADD X29, X10
	ADD X29, X16
	ADD X29, X17
	ADD X29, X19
	ADD X28, X26

	SUB  X28, X31
	BNEZ X31, ccols

	RET

#define STRONG \
	VSUBVV    V5, V4, V17        \
	VRSUBVX   X0, V17, V21       \
	VMAXVV    V21, V17, V17      \
	VMSLTVX   X13, V17, V9       \
	SRAI      $2, X13, X25       \
	ADDI      $2, X25, X25       \
	VMSLTVX   X25, V17, V12      \
	VSUBVV    V4, V3, V17        \
	VRSUBVX   X0, V17, V21       \
	VMAXVV    V21, V17, V17      \
	VMSLTVX   X14, V17, V0       \
	VMANDMM   V0, V9, V9         \
	VSUBVV    V5, V6, V17        \
	VRSUBVX   X0, V17, V21       \
	VMAXVV    V21, V17, V17      \
	VMSLTVX   X14, V17, V0       \
	VMANDMM   V0, V9, V9         \
	VMANDMM   V9, V12, V12       \
	VSUBVV    V4, V2, V17        \
	VRSUBVX   X0, V17, V21       \
	VMAXVV    V21, V17, V17      \
	VMSLTVX   X14, V17, V10      \
	VMANDMM   V12, V10, V10      \
	VSUBVV    V5, V7, V17        \
	VRSUBVX   X0, V17, V21       \
	VMAXVV    V21, V17, V17      \
	VMSLTVX   X14, V17, V11      \
	VMANDMM   V12, V11, V11      \
	VADDVV    V4, V3, V13        \
	VADDVV    V5, V13, V13       \
	VADDVV    V5, V6, V14        \
	VADDVV    V4, V14, V14       \
	VADDVV    V13, V13, V17      \
	VADDVV    V2, V17, V17       \
	VADDVV    V6, V17, V17       \
	VADDVI    $4, V17, V17       \
	VSRAVI    $3, V17, V17       \
	VSLLVI    $1, V3, V18        \
	VADDVV    V4, V18, V18       \
	VADDVV    V6, V18, V18       \
	VADDVI    $2, V18, V18       \
	VSRAVI    $2, V18, V18       \
	VMANDMM   V10, V10, V0       \
	VMERGEVVM V17, V18, V0, V17  \
	VMANDMM   V9, V9, V0         \
	VMERGEVVM V17, V4, V0, V19   \
	VADDVV    V14, V14, V17      \
	VADDVV    V7, V17, V17       \
	VADDVV    V3, V17, V17       \
	VADDVI    $4, V17, V17       \
	VSRAVI    $3, V17, V17       \
	VSLLVI    $1, V6, V18        \
	VADDVV    V5, V18, V18       \
	VADDVV    V3, V18, V18       \
	VADDVI    $2, V18, V18       \
	VSRAVI    $2, V18, V18       \
	VMANDMM   V11, V11, V0       \
	VMERGEVVM V17, V18, V0, V17  \
	VMANDMM   V9, V9, V0         \
	VMERGEVVM V17, V5, V0, V20   \
	VADDVV    V2, V13, V17       \
	VADDVI    $2, V17, V17       \
	VSRAVI    $2, V17, V17       \
	VMANDMM   V10, V10, V0       \
	VMERGEVVM V17, V3, V0, V3    \
	VADDVV    V7, V14, V17       \
	VADDVI    $2, V17, V17       \
	VSRAVI    $2, V17, V17       \
	VMANDMM   V11, V11, V0       \
	VMERGEVVM V17, V6, V0, V6    \
	VSLLVI    $1, V1, V17        \
	VADDVV    V2, V17, V17       \
	VADDVV    V2, V17, V17       \
	VADDVV    V2, V17, V17       \
	VADDVV    V13, V17, V17      \
	VADDVI    $4, V17, V17       \
	VSRAVI    $3, V17, V17       \
	VMANDMM   V10, V10, V0       \
	VMERGEVVM V17, V2, V0, V2    \
	VSLLVI    $1, V8, V17        \
	VADDVV    V7, V17, V17       \
	VADDVV    V7, V17, V17       \
	VADDVV    V7, V17, V17       \
	VADDVV    V14, V17, V17      \
	VADDVI    $4, V17, V17       \
	VSRAVI    $3, V17, V17       \
	VMANDMM   V11, V11, V0       \
	VMERGEVVM V17, V7, V0, V7    \
	VMVVV     V19, V4            \
	VMVVV     V20, V5

// func deblockLumaRowStrongRVV(pix *uint8, stride int, alpha, beta int32)
//
// The bS four filter of 8.7.2.3 over one edge between rows.
TEXT ·deblockLumaRowStrongRVV(SB), NOSPLIT, $0-24
	MOV  pix+0(FP), X10
	MOV  stride+8(FP), X11
	MOVW alpha+16(FP), X13
	MOVW beta+20(FP), X14

	SUB X11, X10, X16
	SUB X11, X16, X17
	SUB X11, X17, X18
	SUB X11, X18, X19
	ADD X11, X10, X20
	ADD X11, X20, X21
	ADD X11, X21, X22

	MOV $16, X31

srows:
	VSETVLI X31, E16, M1, TA, MA, X28

	VLE8V    (X19), V16
	VZEXTVF2 V16, V1
	VLE8V    (X18), V16
	VZEXTVF2 V16, V2
	VLE8V    (X17), V16
	VZEXTVF2 V16, V3
	VLE8V    (X16), V16
	VZEXTVF2 V16, V4
	VLE8V    (X10), V16
	VZEXTVF2 V16, V5
	VLE8V    (X20), V16
	VZEXTVF2 V16, V6
	VLE8V    (X21), V16
	VZEXTVF2 V16, V7
	VLE8V    (X22), V16
	VZEXTVF2 V16, V8

	STRONG

	VSETVLI X28, E8, MF2, TA, MA, X29

	VNCLIPUWI $0, V2, V21
	VSE8V     V21, (X18)
	VNCLIPUWI $0, V3, V21
	VSE8V     V21, (X17)
	VNCLIPUWI $0, V4, V21
	VSE8V     V21, (X16)
	VNCLIPUWI $0, V5, V21
	VSE8V     V21, (X10)
	VNCLIPUWI $0, V6, V21
	VSE8V     V21, (X20)
	VNCLIPUWI $0, V7, V21
	VSE8V     V21, (X21)

	ADD X28, X10
	ADD X28, X16
	ADD X28, X17
	ADD X28, X18
	ADD X28, X19
	ADD X28, X20
	ADD X28, X21
	ADD X28, X22

	SUB  X28, X31
	BNEZ X31, srows

	RET

// func deblockLumaColStrongRVV(pix *uint8, stride int, alpha, beta int32)
//
// The same over an edge between columns.
TEXT ·deblockLumaColStrongRVV(SB), NOSPLIT, $0-24
	MOV  pix+0(FP), X10
	MOV  stride+8(FP), X11
	MOVW alpha+16(FP), X13
	MOVW beta+20(FP), X14

	ADD $-1, X10, X16
	ADD $-2, X10, X17
	ADD $-3, X10, X18
	ADD $-4, X10, X19
	ADD $1, X10, X20
	ADD $2, X10, X21
	ADD $3, X10, X22

	MOV $16, X31

scols:
	VSETVLI X31, E16, M1, TA, MA, X28

	VLSE8V   (X19), X11, V16
	VZEXTVF2 V16, V1
	VLSE8V   (X18), X11, V16
	VZEXTVF2 V16, V2
	VLSE8V   (X17), X11, V16
	VZEXTVF2 V16, V3
	VLSE8V   (X16), X11, V16
	VZEXTVF2 V16, V4
	VLSE8V   (X10), X11, V16
	VZEXTVF2 V16, V5
	VLSE8V   (X20), X11, V16
	VZEXTVF2 V16, V6
	VLSE8V   (X21), X11, V16
	VZEXTVF2 V16, V7
	VLSE8V   (X22), X11, V16
	VZEXTVF2 V16, V8

	STRONG

	VSETVLI X28, E8, MF2, TA, MA, X29

	VNCLIPUWI $0, V2, V21
	VSSE8V    V21, X11, (X18)
	VNCLIPUWI $0, V3, V21
	VSSE8V    V21, X11, (X17)
	VNCLIPUWI $0, V4, V21
	VSSE8V    V21, X11, (X16)
	VNCLIPUWI $0, V5, V21
	VSSE8V    V21, X11, (X10)
	VNCLIPUWI $0, V6, V21
	VSSE8V    V21, X11, (X20)
	VNCLIPUWI $0, V7, V21
	VSSE8V    V21, X11, (X21)

	MUL X28, X11, X29

	ADD X29, X10
	ADD X29, X16
	ADD X29, X17
	ADD X29, X18
	ADD X29, X19
	ADD X29, X20
	ADD X29, X21
	ADD X29, X22

	SUB  X28, X31
	BNEZ X31, scols

	RET

// func deblockLuma16RowRVV(pix *uint16, stride int, tc0 uint64, alpha, beta, maxVal int32)
TEXT ·deblockLuma16RowRVV(SB), NOSPLIT, $0-36
	MOV  pix+0(FP), X10
	MOV  stride+8(FP), X11
	MOV  tc0+16(FP), X12
	MOVW alpha+24(FP), X13
	MOVW beta+28(FP), X14
	MOVW maxVal+32(FP), X30

	SLLI $1, X11

	SUB X11, X10, X16
	SUB X11, X16, X17
	SUB X11, X17, X18
	ADD X11, X10, X19
	ADD X11, X19, X20

	UNPACK

	MOV $16, X31
	MOV $0, X26

rows16:
	VSETVLI X31, E16, M1, TA, MA, X28

	TCSPREAD

	VLE16V (X18), V1
	VLE16V (X17), V2
	VLE16V (X16), V3
	VLE16V (X10), V4
	VLE16V (X19), V5
	VLE16V (X20), V6

	FILTER

	VSE16V V2, (X17)
	VSE16V V3, (X16)
	VSE16V V4, (X10)
	VSE16V V5, (X19)

	SLLI $1, X28, X5
	ADD  X5, X10
	ADD  X5, X16
	ADD  X5, X17
	ADD  X5, X18
	ADD  X5, X19
	ADD  X5, X20
	ADD  X28, X26

	SUB  X28, X31
	BNEZ X31, rows16

	RET

// func deblockLuma16ColRVV(pix *uint16, stride int, tc0 uint64, alpha, beta, maxVal int32)
TEXT ·deblockLuma16ColRVV(SB), NOSPLIT, $0-36
	MOV  pix+0(FP), X10
	MOV  stride+8(FP), X11
	MOV  tc0+16(FP), X12
	MOVW alpha+24(FP), X13
	MOVW beta+28(FP), X14
	MOVW maxVal+32(FP), X30

	SLLI $1, X11

	ADD $-2, X10, X16
	ADD $-4, X10, X17
	ADD $-6, X10, X18
	ADD $2, X10, X19
	ADD $4, X10, X20

	UNPACK

	MOV $16, X31
	MOV $0, X26

cols16:
	VSETVLI X31, E16, M1, TA, MA, X28

	TCSPREAD

	VLSE16V (X18), X11, V1
	VLSE16V (X17), X11, V2
	VLSE16V (X16), X11, V3
	VLSE16V (X10), X11, V4
	VLSE16V (X19), X11, V5
	VLSE16V (X20), X11, V6

	FILTER

	VSSE16V V2, X11, (X17)
	VSSE16V V3, X11, (X16)
	VSSE16V V4, X11, (X10)
	VSSE16V V5, X11, (X19)

	MUL X28, X11, X29

	ADD X29, X10
	ADD X29, X16
	ADD X29, X17
	ADD X29, X18
	ADD X29, X19
	ADD X29, X20
	ADD X28, X26

	SUB  X28, X31
	BNEZ X31, cols16

	RET

// func deblockLuma16RowStrongRVV(pix *uint16, stride int, alpha, beta int32)
TEXT ·deblockLuma16RowStrongRVV(SB), NOSPLIT, $0-24
	MOV  pix+0(FP), X10
	MOV  stride+8(FP), X11
	MOVW alpha+16(FP), X13
	MOVW beta+20(FP), X14

	SLLI $1, X11

	SUB X11, X10, X16
	SUB X11, X16, X17
	SUB X11, X17, X18
	SUB X11, X18, X19
	ADD X11, X10, X20
	ADD X11, X20, X21
	ADD X11, X21, X22

	MOV $16, X31

srows16:
	VSETVLI X31, E16, M1, TA, MA, X28

	VLE16V (X19), V1
	VLE16V (X18), V2
	VLE16V (X17), V3
	VLE16V (X16), V4
	VLE16V (X10), V5
	VLE16V (X20), V6
	VLE16V (X21), V7
	VLE16V (X22), V8

	STRONG

	VSE16V V2, (X18)
	VSE16V V3, (X17)
	VSE16V V4, (X16)
	VSE16V V5, (X10)
	VSE16V V6, (X20)
	VSE16V V7, (X21)

	SLLI $1, X28, X5
	ADD  X5, X10
	ADD  X5, X16
	ADD  X5, X17
	ADD  X5, X18
	ADD  X5, X19
	ADD  X5, X20
	ADD  X5, X21
	ADD  X5, X22

	SUB  X28, X31
	BNEZ X31, srows16

	RET

// func deblockLuma16ColStrongRVV(pix *uint16, stride int, alpha, beta int32)
TEXT ·deblockLuma16ColStrongRVV(SB), NOSPLIT, $0-24
	MOV  pix+0(FP), X10
	MOV  stride+8(FP), X11
	MOVW alpha+16(FP), X13
	MOVW beta+20(FP), X14

	SLLI $1, X11

	ADD $-2, X10, X16
	ADD $-4, X10, X17
	ADD $-6, X10, X18
	ADD $-8, X10, X19
	ADD $2, X10, X20
	ADD $4, X10, X21
	ADD $6, X10, X22

	MOV $16, X31

scols16:
	VSETVLI X31, E16, M1, TA, MA, X28

	VLSE16V (X19), X11, V1
	VLSE16V (X18), X11, V2
	VLSE16V (X17), X11, V3
	VLSE16V (X16), X11, V4
	VLSE16V (X10), X11, V5
	VLSE16V (X20), X11, V6
	VLSE16V (X21), X11, V7
	VLSE16V (X22), X11, V8

	STRONG

	VSSE16V V2, X11, (X18)
	VSSE16V V3, X11, (X17)
	VSSE16V V4, X11, (X16)
	VSSE16V V5, X11, (X10)
	VSSE16V V6, X11, (X20)
	VSSE16V V7, X11, (X21)

	MUL X28, X11, X29

	ADD X29, X10
	ADD X29, X16
	ADD X29, X17
	ADD X29, X18
	ADD X29, X19
	ADD X29, X20
	ADD X29, X21
	ADD X29, X22

	SUB  X28, X31
	BNEZ X31, scols16

	RET

// func deblockChroma16RowRVV(pix *uint16, stride int, tc uint64, alpha, beta, maxVal int32)
TEXT ·deblockChroma16RowRVV(SB), NOSPLIT, $0-36
	MOV  pix+0(FP), X10
	MOV  stride+8(FP), X11
	MOV  tc+16(FP), X12
	MOVW alpha+24(FP), X13
	MOVW beta+28(FP), X14
	MOVW maxVal+32(FP), X30

	SLLI $1, X11

	SUB X11, X10, X16
	SUB X11, X16, X17
	ADD X11, X10, X19

	UNPACK

	MOV $8, X31
	MOV $0, X26

crows16:
	VSETVLI X31, E16, M1, TA, MA, X28

	CTCSPREAD

	VLE16V (X17), V2
	VLE16V (X16), V3
	VLE16V (X10), V4
	VLE16V (X19), V5

	CHROMA

	VSE16V V3, (X16)
	VSE16V V4, (X10)

	SLLI $1, X28, X5
	ADD  X5, X10
	ADD  X5, X16
	ADD  X5, X17
	ADD  X5, X19
	ADD  X28, X26

	SUB  X28, X31
	BNEZ X31, crows16

	RET

// func deblockChroma16ColRVV(pix *uint16, stride int, tc uint64, alpha, beta, maxVal int32)
TEXT ·deblockChroma16ColRVV(SB), NOSPLIT, $0-36
	MOV  pix+0(FP), X10
	MOV  stride+8(FP), X11
	MOV  tc+16(FP), X12
	MOVW alpha+24(FP), X13
	MOVW beta+28(FP), X14
	MOVW maxVal+32(FP), X30

	SLLI $1, X11

	ADD $-2, X10, X16
	ADD $-4, X10, X17
	ADD $2, X10, X19

	UNPACK

	MOV $8, X31
	MOV $0, X26

ccols16:
	VSETVLI X31, E16, M1, TA, MA, X28

	CTCSPREAD

	VLSE16V (X17), X11, V2
	VLSE16V (X16), X11, V3
	VLSE16V (X10), X11, V4
	VLSE16V (X19), X11, V5

	CHROMA

	VSSE16V V3, X11, (X16)
	VSSE16V V4, X11, (X10)

	MUL X28, X11, X29

	ADD X29, X10
	ADD X29, X16
	ADD X29, X17
	ADD X29, X19
	ADD X28, X26

	SUB  X28, X31
	BNEZ X31, ccols16

	RET
