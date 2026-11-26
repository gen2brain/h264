package avc

var mcCopy8Asm func(dst *uint8, dstStride int, src *uint8, srcStride, w, h int)

var mcCopy16Asm func(dst *uint16, dstStride int, src *uint16, srcStride, w, h int)

var combineAvg16Asm func(dst *uint16, dstStride int, a, b *uint16, w, h int)

var (
	mcTapH16Asm  func(dst *uint16, dstStride int, src *uint16, srcStride, w, h, avg, maxVal int)
	mcTapV16Asm  func(dst *uint16, dstStride int, src *uint16, srcStride, w, h, avg, maxVal int)
	mcDiag16Asm  func(dst *uint16, dstStride int, src *uint16, srcStride, w, h, dx, dy, maxVal int)
	mcTapHV16Asm func(dst *uint16, dstStride int, src *uint16, srcStride int, inter *int32, avg *uint16, w, h, maxVal int)
)

var (
	mcChroma16Asm func(dst *uint16, dstStride int, src *uint16, srcStride, w, h, fx, fy int)
	mcLinear16Asm func(dst *uint16, dstStride int, src *uint16, srcStride, step, w, h, f int)
)

var deblockLuma16RowAsm func(pix *uint16, stride int, tc0 uint64, alpha, beta, maxVal int32)

var deblockLuma16ColAsm func(pix *uint16, stride int, tc0 uint64, alpha, beta, maxVal int32)

var deblockLuma16RowStrongAsm func(pix *uint16, stride int, alpha, beta int32)

var deblockLuma16ColStrongAsm func(pix *uint16, stride int, alpha, beta int32)

var deblockChroma16RowAsm func(pix *uint16, stride int, tc uint64, alpha, beta, maxVal int32)

var deblockChroma16ColAsm func(pix *uint16, stride int, tc uint64, alpha, beta, maxVal int32)

var (
	mcTapHAsm func(dst *uint8, dstStride int, src *uint8, srcStride, w, h, avg int)
	mcTapVAsm func(dst *uint8, dstStride int, src *uint8, srcStride, w, h, avg int)
)

var mcDiagAsm func(dst *uint8, dstStride int, src *uint8, srcStride, w, h, dx, dy int)

var mcTapHVAsm func(dst *uint8, dstStride int, src *uint8, srcStride int,
	inter *int16, part *uint8, w, h int)

var (
	mcChromaAsm func(dst *uint8, dstStride int, src *uint8, srcStride, w, h, fx, fy int)
	mcLinearAsm func(dst *uint8, dstStride int, src *uint8, srcStride, step, w, h, f int)
)

var combineAvgAsm func(dst *uint8, dstStride int, a, b *uint8, w, h int)

var significanceAsm func(c *cabac, sig *[64]uint8, sigBase, lastBase int,
	sigTab, lastTab *[63]uint8, maxCoeff int) int

var (
	deblockLumaRowAsm func(pix *uint8, stride int, tc0 uint64, alpha, beta int32)
	deblockLumaColAsm func(pix *uint8, stride int, tc0 uint64, alpha, beta int32)
)

var (
	deblockChromaRowAsm func(pix *uint8, stride int, tc uint64, alpha, beta int32)
	deblockChromaColAsm func(pix *uint8, stride int, tc uint64, alpha, beta int32)
)

var (
	deblockLumaRowStrongAsm func(pix *uint8, stride int, alpha, beta int32)
	deblockLumaColStrongAsm func(pix *uint8, stride int, alpha, beta int32)
)

func init() { dspInit() }
