//go:build riscv64 && riscv64.rva23u64 && !noasm

#include "textflag.h"

#define cRANGE  1024
#define cOFFSET 1028
#define cDATA   1032
#define cDLEN   1040
#define cPOS    1056
#define cERR    1064

#define tNEXT 512
#define tNORM 768

// DECISION is 9.3.3.2.1 for the context in X5, leaving the bin in X28. X14 is
// codIRange, X15 is codIOffset, X16 the reservoir and X17 the bits left in it.
#define DECISION(LPS, REN)    \
	ADD   X10, X5, X6     \
	MOVBU (X6), X28       \
	SRLI  $6, X14, X7     \
	ANDI  $3, X7, X7      \
	SLLI  $2, X28, X29    \
	OR    X7, X29, X29    \
	ADD   X18, X29, X29   \
	MOVBU (X29), X29      \
	SUB   X29, X14, X14   \
	BGEU  X15, X14, LPS   \
	SLLI  $1, X28, X7     \
	ADD   X19, X7, X7     \
	MOVBU (X7), X7        \
	MOVB  X7, (X6)        \
	ANDI  $1, X28, X28    \
	JMP   REN             \
LPS:                          \
	SUB   X14, X15, X15   \
	MOV   X29, X14        \
	SLLI  $1, X28, X7     \
	ADD   X19, X7, X7     \
	MOVBU 1(X7), X7       \
	MOVB  X7, (X6)        \
	XORI  $1, X28, X28    \
	ANDI  $1, X28, X28    \
REN:                          \
	ADD   X21, X14, X7    \
	MOVBU (X7), X7        \
	SLL   X7, X14, X14    \
	SUB   X7, X17, X17    \
	SLL   X7, X15, X15    \
	MOV   $63, X29        \
	SUB   X7, X29, X29    \
	SRL   X29, X16, X29   \
	SRLI  $1, X29, X29    \
	OR    X29, X15, X15   \
	SLL   X7, X16, X16

// func significanceRISCV64(c *cabac, sig *[64]uint8, sigBase, lastBase int, sigTab, lastTab *[63]uint8, maxCoeff int) int
//
// The significant_coeff_flag and last_significant_coeff_flag loop of 9.3.2.3.
// The reservoir holds the stream ahead of the decoder, so renormalising takes
// its bits from a register rather than one at a time from the slice.
TEXT ·significanceRISCV64(SB), NOSPLIT, $0-64
	MOV c+0(FP), X10
	MOV sig+8(FP), X11
	MOV sigBase+16(FP), X25
	MOV lastBase+24(FP), X26
	MOV sigTab+32(FP), X12
	MOV lastTab+40(FP), X13
	MOV maxCoeff+48(FP), X23
	ADD $-1, X23

	MOV $·cabacTab(SB), X18
	ADD $tNEXT, X18, X19
	ADD $tNORM, X18, X21

	MOVWU cRANGE(X10), X14
	MOVWU cOFFSET(X10), X15
	MOV   cPOS(X10), X24

	MOV $0, X16
	MOV $0, X17
	MOV $0, X22

loop:
	MOV  $16, X5
	BLTU X17, X5, refill

back:
	BGE X22, X23, full

	ADD   X12, X22, X5
	MOVBU (X5), X5
	ADD   X25, X5
	DECISION(sigLPS, sigREN)

	ADD  X11, X22, X5
	MOVB X28, (X5)
	BEQZ X28, next

	ADD   X13, X22, X5
	MOVBU (X5), X5
	ADD   X26, X5
	DECISION(lastLPS, lastREN)

	BNEZ X28, hit

next:
	ADD $1, X22
	JMP loop

hit:
	ADD $1, X22
	MOV X22, X23
	JMP done

full:
	MOV maxCoeff+48(FP), X23

done:
	ADD  $-1, X23, X5
	ADD  X11, X5, X5
	MOV  $1, X6
	MOVB X6, (X5)

	MOVW X14, cRANGE(X10)
	MOVW X15, cOFFSET(X10)

	SUB X17, X24, X5
	MOV X5, cPOS(X10)

	MOV  cDLEN(X10), X6
	SLLI $3, X6, X6
	BGE  X6, X5, noerr

	MOV  $1, X7
	MOVB X7, cERR(X10)

noerr:
	MOV X23, ret+56(FP)
	RET

refill:
	SRLI $3, X24, X5
	MOV  cDLEN(X10), X6
	SUB  X5, X6, X7
	MOV  $8, X28
	BLT  X7, X28, tail

	MOV  cDATA(X10), X29
	ADD  X5, X29, X29
	MOV  (X29), X29
	REV8 X29, X29
	JMP  have

tail:
	MOV cDATA(X10), X30
	MOV $0, X29
	MOV $8, X28

tailbyte:
	SLLI $8, X29, X29
	BGE  X5, X6, tailpad

	ADD   X30, X5, X7
	MOVBU (X7), X7
	OR    X7, X29, X29

tailpad:
	ADD  $1, X5
	ADD  $-1, X28
	BNEZ X28, tailbyte

have:
	ANDI $7, X24, X5
	SLL  X5, X29, X29
	MOV  $64, X6
	SUB  X5, X6, X6

	MOV $64, X7
	SUB X17, X7, X7
	BGE X7, X6, take

	MOV X7, X6

take:
	SRL X17, X29, X29
	OR  X29, X16, X16
	ADD X6, X17
	ADD X6, X24
	JMP back
