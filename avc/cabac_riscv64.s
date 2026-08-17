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
#define tLEVEL1 1280
#define tGT1 1288
#define tLEVELNEXT 1304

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

TEXT ·coeffLevelRISCV64(SB), NOSPLIT, $0-56
	MOV c+0(FP), X10
	MOV dst+8(FP), X11
	MOV scan+16(FP), X12
	MOV sig+24(FP), X13
	MOV numCoeff+32(FP), X23
	ADD $-1, X23
	MOV absBase+40(FP), X24
	MOV gt1+48(FP), X25

	MOV $·cabacTab(SB), X18
	ADD $tNEXT, X18, X19
	ADD $tNORM, X18, X21

	MOVWU cRANGE(X10), X14
	MOVWU cOFFSET(X10), X15
	MOV cPOS(X10), X20
	MOV $0, X16
	MOV $0, X17
	MOV $0, X22

coeffloop:
	BLT X23, X0, coeffdone
	ADD X13, X23, X5
	MOVBU (X5), X5
	BEQZ X5, coeffnext
	MOV $16, X5
	BLTU X17, X5, coefffirstrefill

coefffirst:
	MOV $0, X26
	ADD $tLEVEL1, X18, X5
	ADD X5, X22, X5
	MOVBU (X5), X5
	ADD X24, X5, X5
	DECISION(coefffirstlps, coefffirstren)
	BEQZ X28, coeffzero

	MOV $1, X26
	SLLI $3, X25, X5
	ADD X22, X5, X5
	ADD $tGT1, X18, X6
	ADD X6, X5, X5
	MOVBU (X5), X5
	ADD X24, X5, X5

coeffgreater:
	MOV $14, X6
	BGE X26, X6, coeffeg
	MOV $16, X6
	BLTU X17, X6, coeffgreaterrefill

coeffgreaterbin:
	SLLI $3, X25, X5
	ADD X22, X5, X5
	ADD $tGT1, X18, X6
	ADD X6, X5, X5
	MOVBU (X5), X5
	ADD X24, X5, X5
	DECISION(coeffgreaterlps, coeffgreaterren)
	BEQZ X28, coeffpositive
	ADD $1, X26
	JMP coeffgreater

coeffeg:
	MOV $0, X30

coeffegunary:
	MOV $3, X8
	JMP coeffbypass

coeffegunaryafter:
	BEQZ X28, coeffegsuffix
	MOV $1, X5
	SLL X30, X5, X5
	ADD X5, X26
	ADD $1, X30
	MOV $30, X5
	BGT X30, X5, coeffegoverflow
	JMP coeffegunary

coeffegsuffix:
	BEQZ X30, coeffpositive
	ADD $-1, X30
	MOV $4, X8
	JMP coeffbypass

coeffegsuffixafter:
	SLL X30, X28, X28
	ADD X28, X26
	JMP coeffegsuffix

coeffegoverflow:
	MOV $1, X5
	MOVB X5, cERR(X10)

coeffpositive:
	ADD $tLEVELNEXT+8, X18, X5
	ADD X5, X22, X5
	MOVBU (X5), X22
	JMP coeffsign

coeffzero:
	ADD $tLEVELNEXT, X18, X5
	ADD X5, X22, X5
	MOVBU (X5), X22

coeffsign:
	MOV $5, X8
	JMP coeffbypass

coeffsignafter:
	ADD $1, X26
	BEQZ X28, coeffstore
	NEG X26, X26

coeffstore:
	ADD X12, X23, X5
	MOVBU (X5), X5
	SLLI $2, X5, X5
	ADD X11, X5, X5
	MOVW X26, (X5)

coeffnext:
	ADD $-1, X23
	JMP coeffloop

coeffdone:
	MOVW X14, cRANGE(X10)
	MOVW X15, cOFFSET(X10)
	SUB X17, X20, X5
	MOV X5, cPOS(X10)
	MOV cDLEN(X10), X6
	SLLI $3, X6, X6
	BGE X6, X5, coeffreturn
	MOV $1, X7
	MOVB X7, cERR(X10)

coeffreturn:
	RET

coefffirstrefill:
	MOV $1, X8
	JMP coeffrefill

coeffgreaterrefill:
	MOV $2, X8
	JMP coeffrefill

coeffbypass:
	BNEZ X17, coeffbypassready
	JMP coeffrefill

coeffbypassready:
	SRLI $63, X16, X28
	SLLI $1, X16, X16
	ADD $-1, X17
	SLLI $1, X15, X15
	OR X28, X15, X15
	BLTU X15, X14, coeffbypasszero
	SUB X14, X15, X15
	MOV $1, X28
	JMP coeffbypassreturn

coeffbypasszero:
	MOV $0, X28

coeffbypassreturn:
	MOV $3, X5
	BEQ X8, X5, coeffegunaryafter
	MOV $4, X5
	BEQ X8, X5, coeffegsuffixafter
	JMP coeffsignafter

coeffrefill:
	SRLI $3, X20, X5
	MOV cDLEN(X10), X6
	SUB X5, X6, X7
	MOV $8, X28
	BLT X7, X28, coefftail

	MOV cDATA(X10), X29
	ADD X5, X29, X29
	MOV (X29), X29
	REV8 X29, X29
	JMP coeffhave

coefftail:
	MOV cDATA(X10), X7
	ADD X5, X7, X7
	MOV cDATA(X10), X29
	ADD X29, X6, X6
	MOV $0, X29
	MOV $8, X28

coefftailbyte:
	SLLI $8, X29, X29
	BGE X7, X6, coefftailpad
	MOVBU (X7), X5
	OR X5, X29, X29
	ADD $1, X7

coefftailpad:
	ADD $-1, X28
	BNEZ X28, coefftailbyte

coeffhave:
	ANDI $7, X20, X5
	SLL X5, X29, X29
	MOV $64, X6
	SUB X5, X6, X6
	MOV $64, X7
	SUB X17, X7, X7
	BGE X7, X6, coefftake
	MOV X7, X6

coefftake:
	SRL X17, X29, X29
	OR X29, X16, X16
	ADD X6, X17
	ADD X6, X20
	MOV $1, X5
	BEQ X8, X5, coefffirst
	MOV $2, X5
	BEQ X8, X5, coeffgreaterbin
	JMP coeffbypassready

TEXT ·residualBlockAsmRISCV64(SB), NOSPLIT, $0-80
	MOV c+0(FP), X10
	MOV dst+8(FP), X11
	MOV scan+16(FP), X12
	MOV sigTab+40(FP), X13
	MOV lastTab+48(FP), X24
	MOV sigBase+24(FP), X25
	MOV lastBase+32(FP), X26

	MOV $·cabacTab(SB), X18
	ADD $tNEXT, X18, X19
	ADD $tNORM, X18, X21

	MOVWU cRANGE(X10), X14
	MOVWU cOFFSET(X10), X15
	MOV cPOS(X10), X20
	MOV $0, X16
	MOV $0, X17
	MOV $0, X22
	MOV $0, X9

residualsigloop:
	MOV $16, X5
	BLTU X17, X5, residualsigrefill

residualsigback:
	MOV maxCoeff+56(FP), X23
	ADD $-1, X23
	BGE X22, X23, residualsigfull

	ADD X13, X22, X5
	MOVBU (X5), X5
	ADD X25, X5
	DECISION(residualsiglps, residualsigren)
	BEQZ X28, residualsignext

	MOV $1, X5
	SLL X22, X5, X5
	OR X5, X9, X9
	ADD X24, X22, X5
	MOVBU (X5), X5
	ADD X26, X5
	DECISION(residuallastlps, residuallastren)
	BNEZ X28, residualsighit

residualsignext:
	ADD $1, X22
	JMP residualsigloop

residualsighit:
	ADD $1, X22
	JMP residualsigdone

residualsigfull:
	MOV maxCoeff+56(FP), X22

residualsigdone:
	ADD $-1, X22, X5
	MOV $1, X6
	SLL X5, X6, X6
	OR X6, X9, X9
	ADD $-1, X22, X23
	MOV absBase+64(FP), X24
	MOV gt1+72(FP), X25
	MOV $0, X22

residualcoeffloop:
	BLT X23, X0, residualcoeffdone
	MOV $1, X5
	SLL X23, X5, X5
	AND X9, X5, X5
	BEQZ X5, residualcoeffnext
	MOV $16, X5
	BGE X17, X5, residualcoefffirst
	MOV $1, X8
	JMP residualrefill

residualcoefffirst:
	MOV $0, X26
	ADD $tLEVEL1, X18, X5
	ADD X5, X22, X5
	MOVBU (X5), X5
	ADD X24, X5
	DECISION(residualfirstlps, residualfirstren)
	BEQZ X28, residualcoeffzero

	MOV $1, X26

residualcoeffgreater:
	MOV $14, X6
	BGE X26, X6, residualcoeffeg
	MOV $16, X6
	BGE X17, X6, residualcoeffgreaterbin
	MOV $2, X8
	JMP residualrefill

residualcoeffgreaterbin:
	SLLI $3, X25, X5
	ADD X22, X5, X5
	ADD $tGT1, X18, X6
	ADD X6, X5, X5
	MOVBU (X5), X5
	ADD X24, X5, X5
	DECISION(residualgreaterlps, residualgreaterren)
	BEQZ X28, residualcoeffpositive
	ADD $1, X26
	JMP residualcoeffgreater

residualcoeffeg:
	MOV $0, X30

residualcoeffegunary:
	MOV $3, X8
	JMP residualcoeffbypass

residualcoeffegunaryafter:
	BEQZ X28, residualcoeffegsuffix
	MOV $1, X5
	SLL X30, X5, X5
	ADD X5, X26
	ADD $1, X30
	MOV $30, X5
	BGT X30, X5, residualcoeffegoverflow
	JMP residualcoeffegunary

residualcoeffegsuffix:
	BEQZ X30, residualcoeffpositive
	ADD $-1, X30
	MOV $4, X8
	JMP residualcoeffbypass

residualcoeffegsuffixafter:
	SLL X30, X28, X28
	ADD X28, X26
	JMP residualcoeffegsuffix

residualcoeffegoverflow:
	MOV $1, X5
	MOVB X5, cERR(X10)

residualcoeffpositive:
	ADD $tLEVELNEXT+8, X18, X5
	ADD X5, X22, X5
	MOVBU (X5), X22
	JMP residualcoeffsign

residualcoeffzero:
	ADD $tLEVELNEXT, X18, X5
	ADD X5, X22, X5
	MOVBU (X5), X22

residualcoeffsign:
	MOV $5, X8
	JMP residualcoeffbypass

residualcoeffsignafter:
	ADD $1, X26
	BEQZ X28, residualcoeffstore
	NEG X26, X26

residualcoeffstore:
	ADD X12, X23, X5
	MOVBU (X5), X5
	SLLI $2, X5, X5
	ADD X11, X5, X5
	MOVW X26, (X5)

residualcoeffnext:
	ADD $-1, X23
	JMP residualcoeffloop

residualcoeffdone:
	MOVW X14, cRANGE(X10)
	MOVW X15, cOFFSET(X10)
	SUB X17, X20, X5
	MOV X5, cPOS(X10)
	MOV cDLEN(X10), X6
	SLLI $3, X6, X6
	BGE X6, X5, residualreturn
	MOV $1, X7
	MOVB X7, cERR(X10)

residualreturn:
	RET

residualcoeffbypass:
	BNEZ X17, residualcoeffbypassready
	JMP residualrefill

residualcoeffbypassready:
	SRLI $63, X16, X28
	SLLI $1, X16, X16
	ADD $-1, X17
	SLLI $1, X15, X15
	OR X28, X15, X15
	BLTU X15, X14, residualcoeffbypasszero
	SUB X14, X15, X15
	MOV $1, X28
	JMP residualcoeffbypassreturn

residualcoeffbypasszero:
	MOV $0, X28

residualcoeffbypassreturn:
	MOV $3, X5
	BEQ X8, X5, residualcoeffegunaryafter
	MOV $4, X5
	BEQ X8, X5, residualcoeffegsuffixafter
	JMP residualcoeffsignafter

residualsigrefill:
	MOV $0, X8

residualrefill:
	SRLI $3, X20, X5
	MOV cDLEN(X10), X6
	SUB X5, X6, X7
	MOV $8, X28
	BLT X7, X28, residualtail

	MOV cDATA(X10), X29
	ADD X5, X29, X29
	MOV (X29), X29
	REV8 X29, X29
	JMP residualhave

residualtail:
	MOV cDATA(X10), X29
	MOV $0, X29
	MOV $8, X28

residualtailbyte:
	SLLI $8, X29, X29
	BGE X5, X6, residualtailpad
	MOV cDATA(X10), X7
	ADD X5, X7, X7
	MOVBU (X7), X7
	OR X7, X29, X29

residualtailpad:
	ADD $1, X5
	ADD $-1, X28
	BNEZ X28, residualtailbyte

residualhave:
	ANDI $7, X20, X5
	SLL X5, X29, X29
	MOV $64, X6
	SUB X5, X6, X6
	MOV $64, X7
	SUB X17, X7, X7
	BGE X7, X6, residualtake
	MOV X7, X6

residualtake:
	SRL X17, X29, X29
	OR X29, X16, X16
	ADD X6, X17
	ADD X6, X20
	BEQZ X8, residualsigback
	MOV $1, X5
	BEQ X8, X5, residualcoefffirst
	MOV $2, X5
	BEQ X8, X5, residualcoeffgreaterbin
	JMP residualcoeffbypassready
