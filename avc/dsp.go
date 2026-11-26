package avc

// mcCopy8Asm is the integer-position case of 8.4.2.2.1 for eight-bit samples.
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

// mcTapHAsm and mcTapVAsm are the six-tap half-sample filter of 8.4.2.2.1,
// averaged with the integer sample at avg when that is not negative.
var (
	mcTapHAsm func(dst *uint8, dstStride int, src *uint8, srcStride, w, h, avg int)
	mcTapVAsm func(dst *uint8, dstStride int, src *uint8, srcStride, w, h, avg int)
)

// mcDiagAsm is the diagonal quarter-sample positions of 8.4.2.2.1.
var mcDiagAsm func(dst *uint8, dstStride int, src *uint8, srcStride, w, h, dx, dy int)

// mcTapHVAsm is the centre position of 8.4.2.2.1, averaged with part when the
// position beside the centre asks for it.
var mcTapHVAsm func(dst *uint8, dstStride int, src *uint8, srcStride int,
	inter *int16, part *uint8, w, h int)

// mcChromaAsm is the bilinear eighth-sample filter of 8.4.2.2.2 and
// mcLinearAsm is the case where one fraction is zero.
var (
	mcChromaAsm func(dst *uint8, dstStride int, src *uint8, srcStride, w, h, fx, fy int)
	mcLinearAsm func(dst *uint8, dstStride int, src *uint8, srcStride, step, w, h, f int)
)

// combineAvgAsm is the bi-prediction of 8.4.2.3 where the weights are equal
// and the offsets zero, over two packed predictions.
var combineAvgAsm func(dst *uint8, dstStride int, a, b *uint8, w, h int)

// significanceAsm is the significant_coeff_flag and last_significant_coeff_flag
// loop of 9.3.2.3.
var significanceAsm func(c *cabac, sig *[64]uint8, sigBase, lastBase int,
	sigTab, lastTab *[63]uint8, maxCoeff int) int

// deblockLumaRowAsm and deblockLumaColAsm are the bS below four filter of
// 8.7.2.3 over one edge, between rows and between columns.
var (
	deblockLumaRowAsm func(pix *uint8, stride int, tc0 uint64, alpha, beta int32)
	deblockLumaColAsm func(pix *uint8, stride int, tc0 uint64, alpha, beta int32)
)

// deblockChromaRowAsm and deblockChromaColAsm are 8.7.2.3 for chroma over one
// edge, between rows and between columns.
var (
	deblockChromaRowAsm func(pix *uint8, stride int, tc uint64, alpha, beta int32)
	deblockChromaColAsm func(pix *uint8, stride int, tc uint64, alpha, beta int32)
)

// deblockLumaRowStrongAsm and deblockLumaColStrongAsm are the bS four filter
// of 8.7.2.3 over one edge, between rows and between columns.
var (
	deblockLumaRowStrongAsm func(pix *uint8, stride int, alpha, beta int32)
	deblockLumaColStrongAsm func(pix *uint8, stride int, alpha, beta int32)
)

func init() { dspInit() }
