//go:build riscv64 && riscv64.rva23u64 && !noasm

package avc

func residualBlock(c *cabac, dst *int32, scan *uint8, sigBase, lastBase int,
	sigTab, lastTab *[63]uint8, maxCoeff, absBase, gt1 int) bool {
	if len(c.data)-c.pos/8 < 8 {
		return false
	}

	residualBlockAsmRISCV64(c, dst, scan, sigBase, lastBase, sigTab, lastTab, maxCoeff, absBase, gt1)
	return true
}

//go:noescape
func deblockLumaRowRVV(pix *uint8, stride int, tc0 uint64, alpha, beta int32)

//go:noescape
func deblockLuma16RowRVV(pix *uint16, stride int, tc0 uint64, alpha, beta, maxVal int32)

//go:noescape
func deblockLuma16ColRVV(pix *uint16, stride int, tc0 uint64, alpha, beta, maxVal int32)

//go:noescape
func deblockLuma16RowStrongRVV(pix *uint16, stride int, alpha, beta int32)

//go:noescape
func deblockLuma16ColStrongRVV(pix *uint16, stride int, alpha, beta int32)

//go:noescape
func deblockChroma16RowRVV(pix *uint16, stride int, tc uint64, alpha, beta, maxVal int32)

//go:noescape
func deblockChroma16ColRVV(pix *uint16, stride int, tc uint64, alpha, beta, maxVal int32)

//go:noescape
func deblockLumaColRVV(pix *uint8, stride int, tc0 uint64, alpha, beta int32)

//go:noescape
func deblockLumaRowStrongRVV(pix *uint8, stride int, alpha, beta int32)

//go:noescape
func deblockLumaColStrongRVV(pix *uint8, stride int, alpha, beta int32)

//go:noescape
func deblockChromaRowRVV(pix *uint8, stride int, tc uint64, alpha, beta int32)

//go:noescape
func deblockChromaColRVV(pix *uint8, stride int, tc uint64, alpha, beta int32)

//go:noescape
func mcCopy8RVV(dst *uint8, dstStride int, src *uint8, srcStride, w, h int)

//go:noescape
func mcCopy16RVV(dst *uint16, dstStride int, src *uint16, srcStride, w, h int)

//go:noescape
func mcChroma16RVV(dst *uint16, dstStride int, src *uint16, srcStride, w, h, fx, fy int)

//go:noescape
func mcLinear16RVV(dst *uint16, dstStride int, src *uint16, srcStride, step, w, h, f int)

//go:noescape
func mcTapH16RVV(dst *uint16, dstStride int, src *uint16, srcStride, w, h, avg, maxVal int)

//go:noescape
func mcTapV16RVV(dst *uint16, dstStride int, src *uint16, srcStride, w, h, avg, maxVal int)

//go:noescape
func mcDiag16RVV(dst *uint16, dstStride int, src *uint16, srcStride, w, h, dx, dy, maxVal int)

//go:noescape
func mcTapHV16RVV(dst *uint16, dstStride int, src *uint16, srcStride int, inter *int32, avg *uint16, w, h, maxVal int)

//go:noescape
func mcTapH8RVV(dst *uint8, dstStride int, src *uint8, srcStride, w, h, avg int)

//go:noescape
func mcTapV8RVV(dst *uint8, dstStride int, src *uint8, srcStride, w, h, avg int)

//go:noescape
func mcDiag8RVV(dst *uint8, dstStride int, src *uint8, srcStride, w, h, dx, dy int)

//go:noescape
func mcTapHV8RVV(dst *uint8, dstStride int, src *uint8, srcStride int, inter *int16, avg *uint8, w, h int)

//go:noescape
func mcChroma8RVV(dst *uint8, dstStride int, src *uint8, srcStride, w, h, fx, fy int)

//go:noescape
func mcLinear8RVV(dst *uint8, dstStride int, src *uint8, srcStride, step, w, h, f int)

//go:noescape
func combineAvg8RVV(dst *uint8, dstStride int, a, b *uint8, w, h int)

//go:noescape
func combineAvg16RVV(dst *uint16, dstStride int, a, b *uint16, w, h int)

//go:noescape
func significanceRISCV64(c *cabac, sig *[64]uint8, sigBase, lastBase int,
	sigTab, lastTab *[63]uint8, maxCoeff int) int

//go:noescape
func coeffLevelRISCV64(c *cabac, dst *int32, scan *uint8, sig *[64]uint8,
	numCoeff, absBase, gt1 int)

//go:noescape
func residualBlockAsmRISCV64(c *cabac, dst *int32, scan *uint8, sigBase, lastBase int,
	sigTab, lastTab *[63]uint8, maxCoeff, absBase, gt1 int)

//go:noescape
func combineWeight8RVV(dst *uint8, dstStride int, a, b *uint8, w, h int, wt *biWeight)

func combineWeight(dst *uint8, dstStride int, a, b *uint8, w, h int, wt *biWeight) bool {
	combineWeight8RVV(dst, dstStride, a, b, w, h, wt)

	return true
}

//go:noescape
func combineWeight16RVV(dst *uint16, dstStride int, a, b *uint16, w, h int, wt *biWeight)

//go:noescape
func idctAdd8RVV(dst *uint8, stride int, b *[16]int32)

//go:noescape
func idctAdd16RVV(dst *uint16, stride int, b *[16]int32, maxVal int)

func idctAdd8(dst *uint8, stride int, b *[16]int32) bool {
	idctAdd8RVV(dst, stride, b)

	return true
}

func idctAdd16(dst *uint16, stride int, b *[16]int32, maxVal int) bool {
	idctAdd16RVV(dst, stride, b, maxVal)

	return true
}

func combineWeight16(dst *uint16, dstStride int, a, b *uint16, w, h int, wt *biWeight) bool {
	combineWeight16RVV(dst, dstStride, a, b, w, h, wt)

	return true
}

func coeffLevel(c *cabac, dst *int32, scan *uint8, sig *[64]uint8, numCoeff, absBase, gt1 int) bool {
	coeffLevelRISCV64(c, dst, scan, sig, numCoeff, absBase, gt1)

	return true
}

func dspInit() {
	significanceAsm = significanceRISCV64

	mcCopy8Asm = mcCopy8RVV
	mcCopy16Asm = mcCopy16RVV

	mcTapHAsm = mcTapH8RVV
	mcTapVAsm = mcTapV8RVV
	mcDiagAsm = mcDiag8RVV
	mcTapHVAsm = mcTapHV8RVV
	mcTapH16Asm = mcTapH16RVV
	mcTapV16Asm = mcTapV16RVV
	mcDiag16Asm = mcDiag16RVV
	mcTapHV16Asm = mcTapHV16RVV
	mcChroma16Asm = mcChroma16RVV
	mcLinear16Asm = mcLinear16RVV

	mcChromaAsm = mcChroma8RVV
	mcLinearAsm = mcLinear8RVV

	combineAvgAsm = combineAvg8RVV
	combineAvg16Asm = combineAvg16RVV

	deblockLumaRowAsm = deblockLumaRowRVV
	deblockLuma16RowAsm = deblockLuma16RowRVV
	deblockLuma16ColAsm = deblockLuma16ColRVV
	deblockLuma16RowStrongAsm = deblockLuma16RowStrongRVV
	deblockLuma16ColStrongAsm = deblockLuma16ColStrongRVV
	deblockChroma16RowAsm = deblockChroma16RowRVV
	deblockChroma16ColAsm = deblockChroma16ColRVV
	deblockLumaColAsm = deblockLumaColRVV

	deblockLumaRowStrongAsm = deblockLumaRowStrongRVV
	deblockLumaColStrongAsm = deblockLumaColStrongRVV

	deblockChromaRowAsm = deblockChromaRowRVV
	deblockChromaColAsm = deblockChromaColRVV
}

//go:noescape
func rgbaRowRVV(dst, y, cb, cr *uint8, n int, m *rgbMatrix)

//go:noescape
func rgba2RowRVV(dst, y, cb, cr *uint8, n int, m *rgbMatrix)

func rgbaRow(dst, y, cb, cr []uint8, m *rgbMatrix, half bool) int {
	n := len(y)
	if n == 0 {
		return 0
	}

	_ = dst[4*n-1]

	if half {
		_, _ = cb[(n-1)/2], cr[(n-1)/2]
		rgba2RowRVV(&dst[0], &y[0], &cb[0], &cr[0], n, m)
	} else {
		_, _ = cb[n-1], cr[n-1]
		rgbaRowRVV(&dst[0], &y[0], &cb[0], &cr[0], n, m)
	}

	return n
}
