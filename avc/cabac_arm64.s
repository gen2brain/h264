//go:build arm64 && !noasm

#include "textflag.h"

#define cRANGE  1024
#define cOFFSET 1028
#define cDATA   1032
#define cDLEN   1040
#define cPOS    1056
#define cERR    1064

#define tNEXT 512
#define tNORM 768

// DECISION is 9.3.3.2.1 for the context in R12, leaving the bin in R14. R4 is
// codIRange, R5 is codIOffset, R6 the reservoir and R7 the bits left in it.
#define DECISION(LPS, REN)             \
	ADD   R12, R0, R12             \
	MOVBU (R12), R14               \
	LSR   $6, R4, R13              \
	AND   $3, R13                  \
	LSL   $2, R14, R15             \
	ORR   R13, R15                 \
	MOVBU (R8)(R15), R15           \
	SUB   R15, R4                  \
	CMP   R4, R5                   \
	BHS   LPS                      \
	ADD   R14<<1, R19, R13         \
	MOVBU (R13), R13               \
	MOVB  R13, (R12)               \
	AND   $1, R14                  \
	B     REN                      \
LPS:                                   \
	SUB   R4, R5                   \
	MOVD  R15, R4                  \
	ADD   R14<<1, R19, R13         \
	MOVBU 1(R13), R13              \
	MOVB  R13, (R12)               \
	MVN   R14, R14                 \
	AND   $1, R14                  \
REN:                                   \
	MOVBU (R21)(R4), R13           \
	LSL   R13, R4, R4              \
	SUB   R13, R7                  \
	LSL   R13, R5, R5              \
	MOVD  $63, R15                 \
	SUB   R13, R15, R15            \
	LSR   R15, R6, R15             \
	LSR   $1, R15, R15             \
	ORR   R15, R5                  \
	LSL   R13, R6, R6

// func significanceARM64(c *cabac, sig *[64]uint8, sigBase, lastBase int, sigTab, lastTab *[63]uint8, maxCoeff int) int
//
// The significant_coeff_flag and last_significant_coeff_flag loop of 9.3.2.3.
// The reservoir holds the stream ahead of the decoder, so renormalising takes
// its bits from a register rather than one at a time from the slice.
TEXT ·significanceARM64(SB), NOSPLIT, $0-64
	MOVD c+0(FP), R0
	MOVD sig+8(FP), R1
	MOVD sigTab+32(FP), R2
	MOVD lastTab+40(FP), R3
	MOVD sigBase+16(FP), R22
	MOVD lastBase+24(FP), R23
	MOVD maxCoeff+48(FP), R10
	SUB  $1, R10

	MOVD $·cabacTab(SB), R8
	ADD  $tNEXT, R8, R19
	ADD  $tNORM, R8, R21

	MOVWU cRANGE(R0), R4
	MOVWU cOFFSET(R0), R5
	MOVD  cPOS(R0), R11

	MOVD $0, R6
	MOVD $0, R7
	MOVD $0, R9

loop:
	CMP $16, R7
	BLT refill

back:
	CMP R10, R9
	BGE full

	MOVBU (R2)(R9), R12
	ADD   R22, R12
	DECISION(sigLPS, sigREN)

	MOVB R14, (R1)(R9)
	CBZ  R14, next

	MOVBU (R3)(R9), R12
	ADD   R23, R12
	DECISION(lastLPS, lastREN)

	CBNZ R14, hit

next:
	ADD $1, R9
	B   loop

hit:
	ADD  $1, R9
	MOVD R9, R10
	B    done

full:
	MOVD maxCoeff+48(FP), R10

done:
	SUB  $1, R10, R12
	MOVD $1, R13
	MOVB R13, (R1)(R12)

	MOVW R4, cRANGE(R0)
	MOVW R5, cOFFSET(R0)

	SUB  R7, R11, R12
	MOVD R12, cPOS(R0)

	MOVD cDLEN(R0), R13
	LSL  $3, R13
	CMP  R13, R12
	BLE  noerr
	MOVD $1, R13
	MOVB R13, cERR(R0)

noerr:
	MOVD R10, ret+56(FP)
	RET

refill:
	LSR  $3, R11, R12
	MOVD cDLEN(R0), R13
	SUB  R12, R13, R14
	CMP  $8, R14
	BLT  tail

	MOVD cDATA(R0), R15
	ADD  R12, R15
	MOVD (R15), R15
	REV  R15, R15
	B    have

tail:
	MOVD cDATA(R0), R24
	MOVD $0, R15
	MOVD $8, R25

tailbyte:
	LSL $8, R15
	CMP R13, R12
	BGE tailpad

	MOVBU (R24)(R12), R14
	ORR   R14, R15

tailpad:
	ADD  $1, R12
	SUB  $1, R25
	CBNZ R25, tailbyte

have:
	AND  $7, R11, R12
	LSL  R12, R15, R15
	MOVD $64, R13
	SUB  R12, R13, R13

	MOVD $64, R14
	SUB  R7, R14, R14
	CMP  R14, R13
	BLE  take

	MOVD R14, R13

take:
	LSR R7, R15, R15
	ORR R15, R6
	ADD R13, R7
	ADD R13, R11
	B   back
