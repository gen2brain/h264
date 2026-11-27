//go:build arm64 && !noasm

package avc

func residualBlock(c *cabac, dst *int32, scan *uint8, sigBase, lastBase int,
	sigTab, lastTab *[63]uint8, maxCoeff, absBase, gt1 int) bool {
	if len(c.data)-c.pos/8 < 8 {
		return false
	}

	residualBlockAsmARM64(c, dst, scan, sigBase, lastBase, sigTab, lastTab, maxCoeff, absBase, gt1)
	return true
}

//go:noescape
func deblockLumaRowNEON(pix *uint8, stride int, tc0 uint64, alpha, beta int32)

//go:noescape
func deblockLuma16RowNEON(pix *uint16, stride int, tc0 uint64, alpha, beta, maxVal int32)

//go:noescape
func deblockLuma16ColNEON(pix *uint16, stride int, tc0 uint64, alpha, beta, maxVal int32)

//go:noescape
func deblockLuma16RowStrongNEON(pix *uint16, stride int, alpha, beta int32)

//go:noescape
func deblockLuma16ColStrongNEON(pix *uint16, stride int, alpha, beta int32)

//go:noescape
func deblockChroma16RowNEON(pix *uint16, stride int, tc uint64, alpha, beta, maxVal int32)

//go:noescape
func deblockChroma16ColNEON(pix *uint16, stride int, tc uint64, alpha, beta, maxVal int32)

//go:noescape
func deblockLumaColNEON(pix *uint8, stride int, tc0 uint64, alpha, beta int32)

//go:noescape
func deblockLumaRowStrongNEON(pix *uint8, stride int, alpha, beta int32)

//go:noescape
func deblockLumaColStrongNEON(pix *uint8, stride int, alpha, beta int32)

//go:noescape
func deblockChromaRowNEON(pix *uint8, stride int, tc uint64, alpha, beta int32)

//go:noescape
func deblockChromaColNEON(pix *uint8, stride int, tc uint64, alpha, beta int32)

//go:noescape
func mcCopy8NEON(dst *uint8, dstStride int, src *uint8, srcStride, w, h int)

//go:noescape
func mcCopy16NEON(dst *uint16, dstStride int, src *uint16, srcStride, w, h int)

//go:noescape
func mcChroma16NEON(dst *uint16, dstStride int, src *uint16, srcStride, w, h, fx, fy int)

//go:noescape
func mcLinear16NEON(dst *uint16, dstStride int, src *uint16, srcStride, step, w, h, f int)

//go:noescape
func mcTapH16NEON(dst *uint16, dstStride int, src *uint16, srcStride, w, h, avg, maxVal int)

//go:noescape
func mcTapV16NEON(dst *uint16, dstStride int, src *uint16, srcStride, w, h, avg, maxVal int)

//go:noescape
func mcDiag16NEON(dst *uint16, dstStride int, src *uint16, srcStride, w, h, dx, dy, maxVal int)

//go:noescape
func mcTapHV16NEON(dst *uint16, dstStride int, src *uint16, srcStride int, inter *int32, avg *uint16, w, h, maxVal int)

//go:noescape
func mcTapH8NEON(dst *uint8, dstStride int, src *uint8, srcStride, w, h, avg int)

//go:noescape
func mcTapV8NEON(dst *uint8, dstStride int, src *uint8, srcStride, w, h, avg int)

//go:noescape
func mcDiag8NEON(dst *uint8, dstStride int, src *uint8, srcStride, w, h, dx, dy int)

//go:noescape
func mcTapHV8NEON(dst *uint8, dstStride int, src *uint8, srcStride int, inter *int16, avg *uint8, w, h int)

//go:noescape
func mcChroma8NEON(dst *uint8, dstStride int, src *uint8, srcStride, w, h, fx, fy int)

//go:noescape
func mcLinear8NEON(dst *uint8, dstStride int, src *uint8, srcStride, step, w, h, f int)

//go:noescape
func combineAvg8NEON(dst *uint8, dstStride int, a, b *uint8, w, h int)

//go:noescape
func combineAvg16NEON(dst *uint16, dstStride int, a, b *uint16, w, h int)

//go:noescape
func significanceARM64(c *cabac, sig *[64]uint8, sigBase, lastBase int,
	sigTab, lastTab *[63]uint8, maxCoeff int) int

//go:noescape
func coeffLevelARM64(c *cabac, dst *int32, scan *uint8, sig *[64]uint8,
	numCoeff, absBase, gt1 int)

//go:noescape
func residualBlockAsmARM64(c *cabac, dst *int32, scan *uint8, sigBase, lastBase int,
	sigTab, lastTab *[63]uint8, maxCoeff, absBase, gt1 int)

//go:noescape
func combineWeight8NEON(dst *uint8, dstStride int, a, b *uint8, w, h int, wt *biWeight)

func combineWeight(dst *uint8, dstStride int, a, b *uint8, w, h int, wt *biWeight) bool {
	combineWeight8NEON(dst, dstStride, a, b, w, h, wt)

	return true
}

//go:noescape
func combineWeight16NEON(dst *uint16, dstStride int, a, b *uint16, w, h int, wt *biWeight)

//go:noescape
func idctAdd8NEON(dst *uint8, stride int, b *[16]int32)

//go:noescape
func idctAdd16NEON(dst *uint16, stride int, b *[16]int32, maxVal int)

func idctAdd8(dst *uint8, stride int, b *[16]int32) bool {
	idctAdd8NEON(dst, stride, b)

	return true
}

func idctAdd16(dst *uint16, stride int, b *[16]int32, maxVal int) bool {
	idctAdd16NEON(dst, stride, b, maxVal)

	return true
}

func combineWeight16(dst *uint16, dstStride int, a, b *uint16, w, h int, wt *biWeight) bool {
	combineWeight16NEON(dst, dstStride, a, b, w, h, wt)

	return true
}

func coeffLevel(c *cabac, dst *int32, scan *uint8, sig *[64]uint8, numCoeff, absBase, gt1 int) bool {
	coeffLevelARM64(c, dst, scan, sig, numCoeff, absBase, gt1)

	return true
}

func dspInit() {
	significanceAsm = significanceARM64

	mcCopy8Asm = mcCopy8NEON
	mcCopy16Asm = mcCopy16NEON

	mcTapHAsm = mcTapH8NEON
	mcTapVAsm = mcTapV8NEON
	mcDiagAsm = mcDiag8NEON
	mcTapHVAsm = mcTapHV8NEON
	mcTapH16Asm = mcTapH16NEON
	mcTapV16Asm = mcTapV16NEON
	mcDiag16Asm = mcDiag16NEON
	mcTapHV16Asm = mcTapHV16NEON
	mcChroma16Asm = mcChroma16NEON
	mcLinear16Asm = mcLinear16NEON

	mcChromaAsm = mcChroma8NEON
	mcLinearAsm = mcLinear8NEON

	combineAvgAsm = combineAvg8NEON
	combineAvg16Asm = combineAvg16NEON

	deblockLumaRowAsm = deblockLumaRowNEON
	deblockLuma16RowAsm = deblockLuma16RowNEON
	deblockLuma16ColAsm = deblockLuma16ColNEON
	deblockLuma16RowStrongAsm = deblockLuma16RowStrongNEON
	deblockLuma16ColStrongAsm = deblockLuma16ColStrongNEON
	deblockChroma16RowAsm = deblockChroma16RowNEON
	deblockChroma16ColAsm = deblockChroma16ColNEON
	deblockLumaColAsm = deblockLumaColNEON

	deblockLumaRowStrongAsm = deblockLumaRowStrongNEON
	deblockLumaColStrongAsm = deblockLumaColStrongNEON

	deblockChromaRowAsm = deblockChromaRowNEON
	deblockChromaColAsm = deblockChromaColNEON
}

//go:noescape
func rgbaRowNEON(dst, y, cb, cr *uint8, n int, m *rgbMatrix)

//go:noescape
func rgba2RowNEON(dst, y, cb, cr *uint8, n int, m *rgbMatrix)

func rgbaRow(dst, y, cb, cr []uint8, m *rgbMatrix, half bool) int {
	n := len(y) &^ 7
	if n == 0 {
		return 0
	}

	_ = dst[4*n-1]

	if half {
		_, _ = cb[n/2-1], cr[n/2-1]
		rgba2RowNEON(&dst[0], &y[0], &cb[0], &cr[0], n, m)
	} else {
		_, _ = cb[n-1], cr[n-1]
		rgbaRowNEON(&dst[0], &y[0], &cb[0], &cr[0], n, m)
	}

	return n
}
