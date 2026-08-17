//go:build amd64 && !noasm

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

// DECISION is 9.3.3.2.1 for the context in AX, leaving the bin in R14. BX is
// codIRange, DX is codIOffset, R8 the reservoir, R9 the bits left in it and
// R10 the table base. Which of the two intervals the offset lands in decides
// nothing by branching: the borrow out of the subtraction is the bin.
#define DECISION()                            \
	MOVBLZX (DI)(AX*1), R14               \
	MOVQ    AX, R15                       \
	MOVL    BX, CX                        \
	SHRL    $6, CX                        \
	ANDL    $3, CX                        \
	MOVL    R14, AX                       \
	SHLL    $2, AX                        \
	ORL     CX, AX                        \
	MOVBLZX (R10)(AX*1), AX               \
	SUBL    AX, BX                        \
	MOVL    DX, CX                        \
	SUBL    BX, CX                        \
	CMOVLCC CX, DX                        \
	CMOVLCC AX, BX                        \
	SBBL    CX, CX                        \
	INCL    CX                            \
	LEAL    (CX)(R14*2), AX               \
	XORL    CX, R14                       \
	ANDL    $1, R14                       \
	MOVBLZX tNEXT(R10)(AX*1), CX          \
	MOVB    CX, (DI)(R15*1)               \
	MOVBLZX tNORM(R10)(BX*1), CX          \
	SHLL    CX, BX                        \
	SUBQ    CX, R9                        \
	SHLL    CX, DX                        \
	MOVL    $63, AX                       \
	SUBL    CX, AX                        \
	MOVL    CX, R15                       \
	MOVL    AX, CX                        \
	MOVQ    R8, AX                        \
	SHRQ    CX, AX                        \
	SHRQ    $1, AX                        \
	ORL     AX, DX                        \
	MOVL    R15, CX                       \
	SHLQ    CX, R8

// func significanceAMD64(c *cabac, sig *[64]uint8, sigBase, lastBase int, sigTab, lastTab *[63]uint8, maxCoeff int) int
//
// The significant_coeff_flag and last_significant_coeff_flag loop of 9.3.2.3.
// The reservoir holds the stream ahead of the decoder, so renormalising takes
// its bits from a register rather than one at a time from the slice.
TEXT ·significanceAMD64(SB), NOSPLIT, $16-64
	MOVQ c+0(FP), DI
	MOVQ sig+8(FP), SI
	MOVQ sigTab+32(FP), R11
	MOVQ maxCoeff+48(FP), R13
	DECQ R13
	LEAQ ·cabacTab(SB), R10

	MOVL cRANGE(DI), BX
	MOVL cOFFSET(DI), DX
	MOVQ cPOS(DI), AX
	MOVQ AX, 0(SP)

	XORQ R8, R8
	XORQ R9, R9
	XORQ R12, R12

loop:
	CMPQ R9, $16
	JLT  refill

back:
	CMPQ R12, R13
	JGE  full

	MOVBLZX (R11)(R12*1), AX
	ADDQ    sigBase+16(FP), AX
	DECISION()

	MOVB  R14, (SI)(R12*1)
	TESTL R14, R14
	JZ    next

	MOVQ    lastTab+40(FP), AX
	MOVBLZX (AX)(R12*1), AX
	ADDQ    lastBase+24(FP), AX
	DECISION()

	TESTL R14, R14
	JNZ   hit

next:
	INCQ R12
	JMP  loop

hit:
	INCQ R12
	MOVQ R12, R13
	JMP  done

full:
	MOVQ maxCoeff+48(FP), R13

done:
	MOVQ R13, AX
	DECQ AX
	MOVB $1, (SI)(AX*1)

	MOVL BX, cRANGE(DI)
	MOVL DX, cOFFSET(DI)

	MOVQ 0(SP), AX
	SUBQ R9, AX
	MOVQ AX, cPOS(DI)

	MOVQ cDLEN(DI), CX
	SHLQ $3, CX
	CMPQ AX, CX
	JLE  noerr
	MOVB $1, cERR(DI)

noerr:
	MOVQ R13, ret+56(FP)
	RET

refill:
	MOVQ 0(SP), CX
	SHRQ $3, CX
	MOVQ cDLEN(DI), R14
	MOVQ R14, R15
	SUBQ CX, R15
	CMPQ R15, $8
	JLT  tail

	MOVQ   cDATA(DI), R15
	MOVQ   (R15)(CX*1), R15
	BSWAPQ R15
	JMP    have

tail:
	MOVQ DX, 8(SP)
	MOVQ cDATA(DI), DX
	XORQ R15, R15
	MOVQ $8, AX

tailbyte:
	SHLQ $8, R15
	CMPQ CX, R14
	JGE  tailpad
	ORB  (DX)(CX*1), R15

tailpad:
	INCQ CX
	DECQ AX
	JNZ  tailbyte

	MOVQ 8(SP), DX

have:
	MOVQ 0(SP), CX
	ANDQ $7, CX
	SHLQ CX, R15
	MOVQ $64, AX
	SUBQ CX, AX

	MOVQ $64, CX
	SUBQ R9, CX
	CMPQ AX, CX
	JLE  take

	MOVQ CX, AX

take:
	MOVQ R9, CX
	SHRQ CX, R15
	ORQ  R15, R8
	ADDQ AX, R9
	ADDQ AX, 0(SP)
	JMP  back

TEXT ·coeffLevelAMD64(SB), NOSPLIT, $80-56
	MOVQ c+0(FP), DI
	MOVQ dst+8(FP), SI
	MOVQ scan+16(FP), R11
	MOVQ sig+24(FP), R12
	MOVQ numCoeff+32(FP), R13
	DECQ R13
	LEAQ ·cabacTab(SB), R10

	MOVL cRANGE(DI), BX
	MOVL cOFFSET(DI), DX
	MOVQ cPOS(DI), AX
	MOVQ AX, 0(SP)
	MOVQ absBase+40(FP), AX
	MOVQ AX, 16(SP)
	MOVQ gt1+48(FP), AX
	MOVQ AX, 24(SP)

	XORQ R8, R8
	XORQ R9, R9
	XORQ AX, AX
	MOVQ AX, 8(SP)

coeffloop:
	CMPQ R13, $0
	JL   coeffdone
	CMPB (R12)(R13*1), $0
	JE   coeffnext
	CMPQ R9, $16
	JGE  coefffirst
	MOVQ $1, 56(SP)
	JMP  coeffrefill

coefffirst:
	MOVQ $0, 32(SP)
	MOVQ 8(SP), AX
	MOVBLZX tLEVEL1(R10)(AX*1), AX
	ADDQ 16(SP), AX
	DECISION()
	TESTL R14, R14
	JZ    coeffzero

	MOVQ $1, 32(SP)
	MOVQ 24(SP), AX
	SHLQ $3, AX
	ADDQ 8(SP), AX
	MOVBLZX tGT1(R10)(AX*1), AX
	ADDQ 16(SP), AX
	MOVQ AX, 40(SP)

coeffgreater:
	CMPQ 32(SP), $14
	JGE  coeffeg
	CMPQ R9, $16
	JGE  coeffgreaterbin
	MOVQ $2, 56(SP)
	JMP  coeffrefill

coeffgreaterbin:
	MOVQ 40(SP), AX
	DECISION()
	TESTL R14, R14
	JZ    coeffpositive
	INCQ 32(SP)
	JMP  coeffgreater

coeffeg:
	MOVQ $0, 48(SP)

coeffegunary:
	MOVQ $1, 72(SP)
	JMP  coeffbypass

coeffegunaryafter:
	TESTQ AX, AX
	JZ    coeffegsuffix
	MOVQ 48(SP), CX
	MOVQ $1, R14
	SHLQ CL, R14
	ADDQ R14, 32(SP)
	INCQ 48(SP)
	CMPQ 48(SP), $30
	JG   coeffegoverflow
	JMP  coeffegunary

coeffegsuffix:
	MOVQ 48(SP), CX
	TESTQ CX, CX
	JZ    coeffpositive
	DECQ CX
	MOVQ CX, 48(SP)
	MOVQ $2, 72(SP)
	JMP  coeffbypass

coeffegsuffixafter:
	MOVQ 48(SP), CX
	SHLQ CL, AX
	ADDQ AX, 32(SP)
	JMP  coeffegsuffix

coeffegoverflow:
	MOVB $1, cERR(DI)

coeffpositive:
	MOVQ 8(SP), AX
	MOVBLZX tLEVELNEXT+8(R10)(AX*1), AX
	MOVQ AX, 8(SP)
	JMP  coeffsign

coeffzero:
	MOVQ 8(SP), AX
	MOVBLZX tLEVELNEXT(R10)(AX*1), AX
	MOVQ AX, 8(SP)

coeffsign:
	MOVQ $3, 72(SP)
	JMP  coeffbypass

coeffsignafter:
	MOVQ AX, CX
	MOVQ 32(SP), AX
	INCQ AX
	TESTQ CX, CX
	JZ    coeffstore
	NEGQ  AX

coeffstore:
	MOVBLZX (R11)(R13*1), R14
	MOVL AX, (SI)(R14*4)

coeffnext:
	DECQ R13
	JMP  coeffloop

coeffdone:
	MOVL BX, cRANGE(DI)
	MOVL DX, cOFFSET(DI)
	MOVQ 0(SP), AX
	SUBQ R9, AX
	MOVQ AX, cPOS(DI)
	MOVQ cDLEN(DI), CX
	SHLQ $3, CX
	CMPQ AX, CX
	JLE  coeffreturn
	MOVB $1, cERR(DI)

coeffreturn:
	RET

coeffbypass:
	CMPQ R9, $0
	JNE  coeffbypassready
	MOVQ $3, 56(SP)
	JMP  coeffrefill

coeffbypassready:
	MOVQ R8, AX
	SHRQ $63, AX
	SHLQ $1, R8
	DECQ R9
	SHLL $1, DX
	ORL  AX, DX
	CMPL DX, BX
	JB   coeffbypasszero
	SUBL BX, DX
	MOVQ $1, AX
	JMP  coeffbypassreturn

coeffbypasszero:
	XORQ AX, AX

coeffbypassreturn:
	MOVQ 72(SP), CX
	CMPQ CX, $1
	JE   coeffegunaryafter
	CMPQ CX, $2
	JE   coeffegsuffixafter
	JMP  coeffsignafter

coeffrefill:
	MOVQ 0(SP), CX
	SHRQ $3, CX
	MOVQ cDLEN(DI), R14
	MOVQ R14, R15
	SUBQ CX, R15
	CMPQ R15, $8
	JLT  coefftail

	MOVQ   cDATA(DI), R15
	MOVQ   (R15)(CX*1), R15
	BSWAPQ R15
	JMP    coeffhave

coefftail:
	MOVQ DX, 64(SP)
	MOVQ cDATA(DI), DX
	XORQ R15, R15
	MOVQ $8, AX

coefftailbyte:
	SHLQ $8, R15
	CMPQ CX, R14
	JGE  coefftailpad
	ORB  (DX)(CX*1), R15

coefftailpad:
	INCQ CX
	DECQ AX
	JNZ  coefftailbyte
	MOVQ 64(SP), DX

coeffhave:
	MOVQ 0(SP), CX
	ANDQ $7, CX
	SHLQ CX, R15
	MOVQ $64, AX
	SUBQ CX, AX

	MOVQ $64, CX
	SUBQ R9, CX
	CMPQ AX, CX
	JLE  coefftake
	MOVQ CX, AX

coefftake:
	MOVQ R9, CX
	SHRQ CX, R15
	ORQ  R15, R8
	ADDQ AX, R9
	ADDQ AX, 0(SP)
	MOVQ 56(SP), AX
	CMPQ AX, $1
	JE   coefffirst
	CMPQ AX, $2
	JE   coeffgreaterbin
	JMP  coeffbypassready
