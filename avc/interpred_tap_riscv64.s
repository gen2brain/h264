//go:build riscv64 && riscv64.rva23u64 && !noasm

#include "textflag.h"

// TAP6 leaves the six-tap sum of 8.4.2.2.1 in V8, from the widened rows V1 to
// V6, using V7. a-5b+20c+20d-5e+f is (a+f) + 5*(4*(c+d) - (b+e)).
#define TAP6 \
	VADDVV  V4, V3, V8  \
	VSLLVI  $2, V8, V8  \
	VADDVV  V5, V2, V7  \
	VSUBVV  V7, V8, V8  \
	VSLLVI  $2, V8, V7  \
	VADDVV  V7, V8, V8  \
	VADDVV  V6, V1, V7  \
	VADDVV  V7, V8, V8

// ROUND turns the six-tap sum in V8 into a clipped sample still sixteen bits
// wide, (v+16)>>5 held to zero and 255 because vnclipu reads its source as
// unsigned and would carry a negative one to 255.
#define ROUND \
	MOV     $16, X25    \
	VADDVX  X25, V8, V8 \
	VSRAVI  $5, V8, V8  \
	VMAXVX  X0, V8, V8  \
	MOV     $255, X25   \
	VMINVX  X25, V8, V8

// func mcTapH8RVV(dst *uint8, dstStride int, src *uint8, srcStride, w, h, avg int)
//
// The horizontal six-tap of 8.4.2.2.1 over a w by h block, averaged with the
// integer sample at avg when that is not negative. w is 4, 8 or 16.
TEXT ·mcTapH8RVV(SB), NOSPLIT, $0-56
	MOV dst+0(FP), X10
	MOV dstStride+8(FP), X11
	MOV src+16(FP), X12
	MOV srcStride+24(FP), X13
	MOV w+32(FP), X14
	MOV h+40(FP), X15
	MOV avg+48(FP), X16

rows:
	ADD  $-2, X12, X17
	ADD  $-1, X12, X18
	MOV  X12, X19
	ADD  $1, X12, X20
	ADD  $2, X12, X21
	ADD  $3, X12, X22
	ADD  X16, X12, X23

	MOV X10, X24
	MOV X14, X31

chunk:
	VSETVLI X31, E16, M1, TA, MA, X28

	VLE8V    (X17), V16
	VZEXTVF2 V16, V1
	VLE8V    (X18), V16
	VZEXTVF2 V16, V2
	VLE8V    (X19), V16
	VZEXTVF2 V16, V3
	VLE8V    (X20), V16
	VZEXTVF2 V16, V4
	VLE8V    (X21), V16
	VZEXTVF2 V16, V5
	VLE8V    (X22), V16
	VZEXTVF2 V16, V6

	TAP6
	ROUND

	BLTZ X16, store

	VLE8V    (X23), V16
	VZEXTVF2 V16, V9
	VADDVV   V9, V8, V8
	VADDVI   $1, V8, V8
	VSRLVI   $1, V8, V8

store:
	VSETVLI   X28, E8, MF2, TA, MA, X29
	VNCLIPUWI $0, V8, V7
	VSE8V     V7, (X24)

	ADD X28, X17
	ADD X28, X18
	ADD X28, X19
	ADD X28, X20
	ADD X28, X21
	ADD X28, X22
	ADD X28, X23
	ADD X28, X24

	SUB  X28, X31
	BNEZ X31, chunk

	ADD  X13, X12
	ADD  X11, X10
	ADD  $-1, X15
	BNEZ X15, rows

	RET

// func mcTapV8RVV(dst *uint8, dstStride int, src *uint8, srcStride, w, h, avg int)
//
// The vertical six-tap of 8.4.2.2.1 over a w by h block, averaged with the
// integer sample avg rows away when that is not negative. w is 4, 8 or 16.
TEXT ·mcTapV8RVV(SB), NOSPLIT, $0-56
	MOV dst+0(FP), X10
	MOV dstStride+8(FP), X11
	MOV src+16(FP), X12
	MOV srcStride+24(FP), X13
	MOV w+32(FP), X14
	MOV h+40(FP), X15
	MOV avg+48(FP), X16

	ADD  X13, X13, X6
	ADD  X13, X6, X5
	MUL  X13, X16, X7

vrows:
	SUB X6, X12, X17
	SUB X13, X12, X18
	MOV X12, X19
	ADD X13, X12, X20
	ADD X6, X12, X21
	ADD X5, X12, X22
	ADD X7, X12, X23

	MOV X10, X24
	MOV X14, X31

vchunk:
	VSETVLI X31, E16, M1, TA, MA, X28

	VLE8V    (X17), V16
	VZEXTVF2 V16, V1
	VLE8V    (X18), V16
	VZEXTVF2 V16, V2
	VLE8V    (X19), V16
	VZEXTVF2 V16, V3
	VLE8V    (X20), V16
	VZEXTVF2 V16, V4
	VLE8V    (X21), V16
	VZEXTVF2 V16, V5
	VLE8V    (X22), V16
	VZEXTVF2 V16, V6

	TAP6
	ROUND

	BLTZ X16, vstore

	VLE8V    (X23), V16
	VZEXTVF2 V16, V9
	VADDVV   V9, V8, V8
	VADDVI   $1, V8, V8
	VSRLVI   $1, V8, V8

vstore:
	VSETVLI   X28, E8, MF2, TA, MA, X29
	VNCLIPUWI $0, V8, V7
	VSE8V     V7, (X24)

	ADD X28, X17
	ADD X28, X18
	ADD X28, X19
	ADD X28, X20
	ADD X28, X21
	ADD X28, X22
	ADD X28, X23
	ADD X28, X24

	SUB  X28, X31
	BNEZ X31, vchunk

	ADD  X13, X12
	ADD  X11, X10
	ADD  $-1, X15
	BNEZ X15, vrows

	RET

// func mcDiag8RVV(dst *uint8, dstStride int, src *uint8, srcStride, w, h, dx, dy int)
//
// The diagonal quarter-sample positions of 8.4.2.2.1, the horizontal half
// sample of the row dy below averaged with the vertical half sample of the
// column dx across. Each tap is derived from its base into X26 rather than
// held in a register of its own, which ROUND would need back. w is 4, 8 or 16.
TEXT ·mcDiag8RVV(SB), NOSPLIT, $0-64
	MOV dst+0(FP), X10
	MOV dstStride+8(FP), X11
	MOV src+16(FP), X12
	MOV srcStride+24(FP), X13
	MOV w+32(FP), X14
	MOV h+40(FP), X15
	MOV dx+48(FP), X16
	MOV dy+56(FP), X7

	ADD X13, X13, X6
	ADD X13, X6, X5

	MUL X13, X7, X7
	ADD X12, X7, X7

	ADD X12, X16, X16

grows:
	MOV X7, X17
	MOV X16, X18
	MOV X10, X19
	MOV X14, X31

gchunk:
	VSETVLI X31, E16, M1, TA, MA, X28

	ADD      $-2, X17, X26
	VLE8V    (X26), V16
	VZEXTVF2 V16, V1
	ADD      $-1, X17, X26
	VLE8V    (X26), V16
	VZEXTVF2 V16, V2
	VLE8V    (X17), V16
	VZEXTVF2 V16, V3
	ADD      $1, X17, X26
	VLE8V    (X26), V16
	VZEXTVF2 V16, V4
	ADD      $2, X17, X26
	VLE8V    (X26), V16
	VZEXTVF2 V16, V5
	ADD      $3, X17, X26
	VLE8V    (X26), V16
	VZEXTVF2 V16, V6

	TAP6
	ROUND
	VMVVV V8, V10

	SUB      X6, X18, X26
	VLE8V    (X26), V16
	VZEXTVF2 V16, V1
	SUB      X13, X18, X26
	VLE8V    (X26), V16
	VZEXTVF2 V16, V2
	VLE8V    (X18), V16
	VZEXTVF2 V16, V3
	ADD      X13, X18, X26
	VLE8V    (X26), V16
	VZEXTVF2 V16, V4
	ADD      X6, X18, X26
	VLE8V    (X26), V16
	VZEXTVF2 V16, V5
	ADD      X5, X18, X26
	VLE8V    (X26), V16
	VZEXTVF2 V16, V6

	TAP6
	ROUND

	VADDVV V10, V8, V8
	VADDVI $1, V8, V8
	VSRLVI $1, V8, V8

	VSETVLI   X28, E8, MF2, TA, MA, X29
	VNCLIPUWI $0, V8, V7
	VSE8V     V7, (X19)

	ADD X28, X17
	ADD X28, X18
	ADD X28, X19

	SUB  X28, X31
	BNEZ X31, gchunk

	ADD  X13, X16
	ADD  X13, X7
	ADD  X11, X10
	ADD  $-1, X15
	BNEZ X15, grows

	RET

// TAP6W is TAP6 over thirty-two bit lanes, for the second pass of the centre
// position where the intermediates no longer fit in sixteen bits.
#define TAP6W \
	VADDVV  V4, V3, V8  \
	VSLLVI  $2, V8, V8  \
	VADDVV  V5, V2, V7  \
	VSUBVV  V7, V8, V8  \
	VSLLVI  $2, V8, V7  \
	VADDVV  V7, V8, V8  \
	VADDVV  V6, V1, V7  \
	VADDVV  V7, V8, V8

// func mcTapHV8RVV(dst *uint8, dstStride int, src *uint8, srcStride int, inter *int16, avg *uint8, w, h int)
//
// The centre position of 8.4.2.2.1. The horizontal six-tap of every row lands
// unrounded in inter, whose rows are a fixed sixteen samples apart, and the
// vertical six-tap of those needs thirty-two bits. avg is the half sample the
// four positions beside the centre average with, or nil at the centre itself.
// w is 4, 8 or 16.
TEXT ·mcTapHV8RVV(SB), NOSPLIT, $0-64
	MOV dst+0(FP), X10
	MOV dstStride+8(FP), X11
	MOV src+16(FP), X12
	MOV srcStride+24(FP), X13
	MOV inter+32(FP), X14
	MOV avg+40(FP), X15
	MOV w+48(FP), X16
	MOV h+56(FP), X17

	ADD X13, X13, X26
	SUB X26, X12, X12

	ADD  $5, X17, X5
	MOV  X14, X24

qpass:
	MOV X12, X18
	MOV X24, X19
	MOV X16, X31

qchunk:
	VSETVLI X31, E16, M1, TA, MA, X28

	ADD      $-2, X18, X26
	VLE8V    (X26), V16
	VZEXTVF2 V16, V1
	ADD      $-1, X18, X26
	VLE8V    (X26), V16
	VZEXTVF2 V16, V2
	VLE8V    (X18), V16
	VZEXTVF2 V16, V3
	ADD      $1, X18, X26
	VLE8V    (X26), V16
	VZEXTVF2 V16, V4
	ADD      $2, X18, X26
	VLE8V    (X26), V16
	VZEXTVF2 V16, V5
	ADD      $3, X18, X26
	VLE8V    (X26), V16
	VZEXTVF2 V16, V6

	TAP6
	VSE16V V8, (X19)

	ADD X28, X18
	SLL $1, X28, X26
	ADD X26, X19

	SUB  X28, X31
	BNEZ X31, qchunk

	ADD  X13, X12
	ADD  $32, X24
	ADD  $-1, X5
	BNEZ X5, qpass

	MOV X14, X6

qrows:
	MOV X6, X7
	MOV X10, X8
	MOV X15, X9
	MOV X16, X31

qcols:
	VSETVLI X31, E32, M1, TA, MA, X28

	VLE16V   (X7), V16
	VSEXTVF2 V16, V1
	ADD      $32, X7, X26
	VLE16V   (X26), V16
	VSEXTVF2 V16, V2
	ADD      $64, X7, X26
	VLE16V   (X26), V16
	VSEXTVF2 V16, V3
	ADD      $96, X7, X26
	VLE16V   (X26), V16
	VSEXTVF2 V16, V4
	ADD      $128, X7, X26
	VLE16V   (X26), V16
	VSEXTVF2 V16, V5
	ADD      $160, X7, X26
	VLE16V   (X26), V16
	VSEXTVF2 V16, V6

	TAP6W

	MOV    $512, X25
	VADDVX X25, V8, V8
	VSRAVI $10, V8, V8
	VMAXVX X0, V8, V8
	MOV    $255, X25
	VMINVX X25, V8, V8

	VSETVLI   X28, E16, MF2, TA, MA, X29
	VNCLIPUWI $0, V8, V9

	BEQZ X15, qnarrow

	VLE8V    (X9), V16
	VZEXTVF2 V16, V11
	VADDVV   V11, V9, V9
	VADDVI   $1, V9, V9
	VSRLVI   $1, V9, V9

qnarrow:
	VSETVLI   X28, E8, MF4, TA, MA, X29
	VNCLIPUWI $0, V9, V10
	VSE8V     V10, (X8)

	SLL $1, X28, X26
	ADD X26, X7
	ADD X28, X8
	ADD X28, X9

	SUB  X28, X31
	BNEZ X31, qcols

	ADD  $32, X6
	ADD  X11, X10

	BEQZ X15, qnext
	ADD  X16, X15

qnext:
	ADD  $-1, X17
	BNEZ X17, qrows

	RET

#define TAP6M2 \
	VADDVV V8, V6, V14   \
	VSLLVI $2, V14, V14  \
	VADDVV V10, V4, V16  \
	VSUBVV V16, V14, V14 \
	VSLLVI $2, V14, V16  \
	VADDVV V16, V14, V14 \
	VADDVV V12, V2, V16  \
	VADDVV V16, V14, V14

#define ROUND16 \
	MOV    $16, X25      \
	VADDVX X25, V14, V14 \
	VSRAVI $5, V14, V14  \
	VMAXVX X0, V14, V14  \
	VMINVX X30, V14, V14

#define AVG16(addr) \
	VLE16V    (addr), V20   \
	VZEXTVF2  V20, V18      \
	VADDVV    V18, V14, V14 \
	VADDVI    $1, V14, V14  \
	VSRLVI    $1, V14, V14

#define STORE16(addr) \
	VSETVLI   X28, E16, M1, TA, MA, X29 \
	VNCLIPUWI $0, V14, V20              \
	VSE16V    V20, (addr)

#define HLOAD16(base) \
	ADD      $-4, base, X26 \
	VLE16V   (X26), V20     \
	VZEXTVF2 V20, V2        \
	ADD      $-2, base, X26 \
	VLE16V   (X26), V20     \
	VZEXTVF2 V20, V4        \
	VLE16V   (base), V20    \
	VZEXTVF2 V20, V6        \
	ADD      $2, base, X26  \
	VLE16V   (X26), V20     \
	VZEXTVF2 V20, V8        \
	ADD      $4, base, X26  \
	VLE16V   (X26), V20     \
	VZEXTVF2 V20, V10       \
	ADD      $6, base, X26  \
	VLE16V   (X26), V20     \
	VZEXTVF2 V20, V12

#define VLOAD16(base) \
	SUB      X6, base, X26  \
	VLE16V   (X26), V20     \
	VZEXTVF2 V20, V2        \
	SUB      X13, base, X26 \
	VLE16V   (X26), V20     \
	VZEXTVF2 V20, V4        \
	VLE16V   (base), V20    \
	VZEXTVF2 V20, V6        \
	ADD      X13, base, X26 \
	VLE16V   (X26), V20     \
	VZEXTVF2 V20, V8        \
	ADD      X6, base, X26  \
	VLE16V   (X26), V20     \
	VZEXTVF2 V20, V10       \
	ADD      X5, base, X26  \
	VLE16V   (X26), V20     \
	VZEXTVF2 V20, V12

// func mcTapH16RVV(dst *uint16, dstStride int, src *uint16, srcStride, w, h, avg, maxVal int)
TEXT ·mcTapH16RVV(SB), NOSPLIT, $0-64
	MOV dst+0(FP), X10
	MOV dstStride+8(FP), X11
	MOV src+16(FP), X12
	MOV srcStride+24(FP), X13
	MOV w+32(FP), X14
	MOV h+40(FP), X15
	MOV avg+48(FP), X16
	MOV maxVal+56(FP), X30

	SLLI $1, X11
	SLLI $1, X13
	SLLI $1, X16

hrows16:
	MOV X12, X18
	ADD X16, X12, X23
	MOV X10, X24
	MOV X14, X31

hchunk16:
	VSETVLI X31, E32, M2, TA, MA, X28

	HLOAD16(X18)
	TAP6M2
	ROUND16

	BLTZ X16, hstore16
	AVG16(X23)

hstore16:
	STORE16(X24)

	SLLI $1, X28, X26
	ADD  X26, X18
	ADD  X26, X23
	ADD  X26, X24

	SUB  X28, X31
	BNEZ X31, hchunk16

	ADD  X13, X12
	ADD  X11, X10
	ADD  $-1, X15
	BNEZ X15, hrows16

	RET

// func mcTapV16RVV(dst *uint16, dstStride int, src *uint16, srcStride, w, h, avg, maxVal int)
TEXT ·mcTapV16RVV(SB), NOSPLIT, $0-64
	MOV dst+0(FP), X10
	MOV dstStride+8(FP), X11
	MOV src+16(FP), X12
	MOV srcStride+24(FP), X13
	MOV w+32(FP), X14
	MOV h+40(FP), X15
	MOV avg+48(FP), X16
	MOV maxVal+56(FP), X30

	SLLI $1, X11
	SLLI $1, X13
	ADD  X13, X13, X6
	ADD  X13, X6, X5
	MUL  X13, X16, X7

vrows16:
	MOV X12, X18
	ADD X7, X12, X23
	MOV X10, X24
	MOV X14, X31

vchunk16:
	VSETVLI X31, E32, M2, TA, MA, X28

	VLOAD16(X18)
	TAP6M2
	ROUND16

	BLTZ X16, vstore16
	AVG16(X23)

vstore16:
	STORE16(X24)

	SLLI $1, X28, X26
	ADD  X26, X18
	ADD  X26, X23
	ADD  X26, X24

	SUB  X28, X31
	BNEZ X31, vchunk16

	ADD  X13, X12
	ADD  X11, X10
	ADD  $-1, X15
	BNEZ X15, vrows16

	RET

// func mcDiag16RVV(dst *uint16, dstStride int, src *uint16, srcStride, w, h, dx, dy, maxVal int)
TEXT ·mcDiag16RVV(SB), NOSPLIT, $0-72
	MOV dst+0(FP), X10
	MOV dstStride+8(FP), X11
	MOV src+16(FP), X12
	MOV srcStride+24(FP), X13
	MOV w+32(FP), X14
	MOV h+40(FP), X15
	MOV dx+48(FP), X16
	MOV dy+56(FP), X17
	MOV maxVal+64(FP), X30

	SLLI $1, X11
	SLLI $1, X13
	ADD  X13, X13, X6
	ADD  X13, X6, X5

	MUL  X13, X17, X17
	ADD  X12, X17, X8
	SLLI $1, X16
	ADD  X12, X16, X9

drows16:
	MOV X8, X18
	MOV X9, X19
	MOV X10, X24
	MOV X14, X31

dchunk16:
	VSETVLI X31, E32, M2, TA, MA, X28

	HLOAD16(X18)
	TAP6M2
	ROUND16
	VMVVV V14, V24

	VLOAD16(X19)
	TAP6M2
	ROUND16

	VADDVV V24, V14, V14
	VADDVI $1, V14, V14
	VSRLVI $1, V14, V14

	STORE16(X24)

	SLLI $1, X28, X26
	ADD  X26, X18
	ADD  X26, X19
	ADD  X26, X24

	SUB  X28, X31
	BNEZ X31, dchunk16

	ADD  X13, X8
	ADD  X13, X9
	ADD  X11, X10
	ADD  $-1, X15
	BNEZ X15, drows16

	RET

// func mcTapHV16RVV(dst *uint16, dstStride int, src *uint16, srcStride int, inter *int32, avg *uint16, w, h, maxVal int)
TEXT ·mcTapHV16RVV(SB), NOSPLIT, $0-72
	MOV dst+0(FP), X10
	MOV dstStride+8(FP), X11
	MOV src+16(FP), X12
	MOV srcStride+24(FP), X13
	MOV inter+32(FP), X14
	MOV avg+40(FP), X15
	MOV w+48(FP), X16
	MOV h+56(FP), X17
	MOV maxVal+64(FP), X30

	SLLI $1, X11
	SLLI $1, X13
	SUB  X13, X12
	SUB  X13, X12

	ADD $5, X17, X5
	MOV X14, X24

pass16:
	MOV X12, X18
	MOV X24, X19
	MOV X16, X31

pchunk16:
	VSETVLI X31, E32, M2, TA, MA, X28

	HLOAD16(X18)
	TAP6M2
	VSE32V V14, (X19)

	SLLI $1, X28, X26
	ADD  X26, X18
	SLLI $2, X28, X26
	ADD  X26, X19

	SUB  X28, X31
	BNEZ X31, pchunk16

	ADD  X13, X12
	ADD  $64, X24
	ADD  $-1, X5
	BNEZ X5, pass16

	MOV X14, X6

qrows16:
	MOV X6, X7
	MOV X10, X8
	MOV X15, X9
	MOV X16, X31

qcols16:
	VSETVLI X31, E32, M2, TA, MA, X28

	VLE32V (X7), V2
	ADD    $64, X7, X26
	VLE32V (X26), V4
	ADD    $128, X7, X26
	VLE32V (X26), V6
	ADD    $192, X7, X26
	VLE32V (X26), V8
	ADD    $256, X7, X26
	VLE32V (X26), V10
	ADD    $320, X7, X26
	VLE32V (X26), V12

	TAP6M2

	MOV    $512, X25
	VADDVX X25, V14, V14
	VSRAVI $10, V14, V14
	VMAXVX X0, V14, V14
	VMINVX X30, V14, V14

	BEQZ X15, qstore16
	AVG16(X9)

qstore16:
	STORE16(X8)

	SLLI $2, X28, X26
	ADD  X26, X7
	SLLI $1, X28, X26
	ADD  X26, X8
	ADD  X26, X9

	SUB  X28, X31
	BNEZ X31, qcols16

	ADD  $64, X6
	ADD  X11, X10

	BEQZ X15, qnext16
	SLLI $1, X16, X26
	ADD  X26, X15

qnext16:
	ADD  $-1, X17
	BNEZ X17, qrows16

	RET
