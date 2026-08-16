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
