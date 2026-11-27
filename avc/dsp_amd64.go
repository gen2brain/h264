//go:build amd64 && !noasm

package avc

var hasAVX2 = cpuidAVX2()

func cpuidAVX2() bool

//go:noescape
func deblockLumaRowAVX2(pix *uint8, stride int, tc0 uint64, alpha, beta int32)

//go:noescape
func mcChroma16AVX2(dst *uint16, dstStride int, src *uint16, srcStride, w, h, fx, fy int)

//go:noescape
func mcLinear16AVX2(dst *uint16, dstStride int, src *uint16, srcStride, step, w, h, f int)

//go:noescape
func mcTapH16AVX2(dst *uint16, dstStride int, src *uint16, srcStride, w, h, avg, maxVal int)

//go:noescape
func mcTapV16AVX2(dst *uint16, dstStride int, src *uint16, srcStride, w, h, avg, maxVal int)

//go:noescape
func mcDiag16AVX2(dst *uint16, dstStride int, src *uint16, srcStride, w, h, dx, dy, maxVal int)

//go:noescape
func mcTapHV16AVX2(dst *uint16, dstStride int, src *uint16, srcStride int, inter *int32, avg *uint16, w, h, maxVal int)

//go:noescape
func deblockLuma16RowAVX2(pix *uint16, stride int, tc0 uint64, alpha, beta, maxVal int32)

//go:noescape
func deblockLuma16ColAVX2(pix *uint16, stride int, tc0 uint64, alpha, beta, maxVal int32)

//go:noescape
func deblockLuma16RowStrongAVX2(pix *uint16, stride int, alpha, beta int32)

//go:noescape
func deblockLuma16ColStrongAVX2(pix *uint16, stride int, alpha, beta int32)

//go:noescape
func deblockChroma16RowAVX2(pix *uint16, stride int, tc uint64, alpha, beta, maxVal int32)

//go:noescape
func deblockChroma16ColAVX2(pix *uint16, stride int, tc uint64, alpha, beta, maxVal int32)

//go:noescape
func deblockLumaColAVX2(pix *uint8, stride int, tc0 uint64, alpha, beta int32)

//go:noescape
func deblockLumaRowStrongAVX2(pix *uint8, stride int, alpha, beta int32)

//go:noescape
func deblockLumaColStrongAVX2(pix *uint8, stride int, alpha, beta int32)

//go:noescape
func deblockChromaRowAVX2(pix *uint8, stride int, tc uint64, alpha, beta int32)

//go:noescape
func deblockChromaColAVX2(pix *uint8, stride int, tc uint64, alpha, beta int32)

//go:noescape
func mcCopy8SSE(dst *uint8, dstStride int, src *uint8, srcStride, w, h int)

//go:noescape
func mcCopy16SSE(dst *uint16, dstStride int, src *uint16, srcStride, w, h int)

//go:noescape
func mcTapH8AVX2(dst *uint8, dstStride int, src *uint8, srcStride, w, h, avg int)

//go:noescape
func mcTapV8AVX2(dst *uint8, dstStride int, src *uint8, srcStride, w, h, avg int)

//go:noescape
func mcDiag8AVX2(dst *uint8, dstStride int, src *uint8, srcStride, w, h, dx, dy int)

//go:noescape
func mcTapHV8AVX2(dst *uint8, dstStride int, src *uint8, srcStride int, inter *int16, avg *uint8, w, h int)

//go:noescape
func mcChroma8AVX2(dst *uint8, dstStride int, src *uint8, srcStride, w, h, fx, fy int)

//go:noescape
func mcLinear8AVX2(dst *uint8, dstStride int, src *uint8, srcStride, step, w, h, f int)

//go:noescape
func combineAvg8AVX2(dst *uint8, dstStride int, a, b *uint8, w, h int)

//go:noescape
func combineAvg16SSE(dst *uint16, dstStride int, a, b *uint16, w, h int)

//go:noescape
func significanceAMD64(c *cabac, sig *[64]uint8, sigBase, lastBase int,
	sigTab, lastTab *[63]uint8, maxCoeff int) int

//go:noescape
func coeffLevelAMD64(c *cabac, dst *int32, scan *uint8, sig *[64]uint8,
	numCoeff, absBase, gt1 int)

//go:noescape
func residualBlockAsmAMD64(c *cabac, dst *int32, scan *uint8, sigBase, lastBase int,
	sigTab, lastTab *[63]uint8, maxCoeff, absBase, gt1 int)

func residualBlock(c *cabac, dst *int32, scan *uint8, sigBase, lastBase int,
	sigTab, lastTab *[63]uint8, maxCoeff, absBase, gt1 int) bool {
	if len(c.data)-c.pos/8 < 8 {
		return false
	}

	residualBlockAsmAMD64(c, dst, scan, sigBase, lastBase, sigTab, lastTab, maxCoeff, absBase, gt1)
	return true
}

func coeffLevel(c *cabac, dst *int32, scan *uint8, sig *[64]uint8, numCoeff, absBase, gt1 int) bool {
	coeffLevelAMD64(c, dst, scan, sig, numCoeff, absBase, gt1)

	return true
}

//go:noescape
func combineWeight8AVX2(dst *uint8, dstStride int, a, b *uint8, w, h int, wt *biWeight)

func combineWeight(dst *uint8, dstStride int, a, b *uint8, w, h int, wt *biWeight) bool {
	if !hasAVX2 {
		return false
	}

	combineWeight8AVX2(dst, dstStride, a, b, w, h, wt)

	return true
}

//go:noescape
func combineWeight16AVX2(dst *uint16, dstStride int, a, b *uint16, w, h int, wt *biWeight)

func combineWeight16(dst *uint16, dstStride int, a, b *uint16, w, h int, wt *biWeight) bool {
	if !hasAVX2 {
		return false
	}

	combineWeight16AVX2(dst, dstStride, a, b, w, h, wt)

	return true
}

//go:noescape
func idctAdd8AVX2(dst *uint8, stride int, b *[16]int32)

//go:noescape
func idctAdd16AVX2(dst *uint16, stride int, b *[16]int32, maxVal int)

func idctAdd8(dst *uint8, stride int, b *[16]int32) bool {
	if !hasAVX2 {
		return false
	}

	idctAdd8AVX2(dst, stride, b)

	return true
}

func idctAdd16(dst *uint16, stride int, b *[16]int32, maxVal int) bool {
	if !hasAVX2 {
		return false
	}

	idctAdd16AVX2(dst, stride, b, maxVal)

	return true
}

func dspInit() {
	significanceAsm = significanceAMD64
	mcCopy8Asm = mcCopy8SSE
	mcCopy16Asm = mcCopy16SSE
	combineAvg16Asm = combineAvg16SSE

	if !hasAVX2 {
		return
	}

	mcTapHAsm = mcTapH8AVX2
	mcTapVAsm = mcTapV8AVX2
	mcDiagAsm = mcDiag8AVX2
	mcTapHVAsm = mcTapHV8AVX2

	mcTapH16Asm = mcTapH16AVX2
	mcTapV16Asm = mcTapV16AVX2
	mcDiag16Asm = mcDiag16AVX2
	mcTapHV16Asm = mcTapHV16AVX2

	mcChromaAsm = mcChroma8AVX2
	mcLinearAsm = mcLinear8AVX2
	mcChroma16Asm = mcChroma16AVX2
	mcLinear16Asm = mcLinear16AVX2

	combineAvgAsm = combineAvg8AVX2

	deblockLumaRowAsm = deblockLumaRowAVX2
	deblockLuma16RowAsm = deblockLuma16RowAVX2
	deblockLuma16ColAsm = deblockLuma16ColAVX2
	deblockLuma16RowStrongAsm = deblockLuma16RowStrongAVX2
	deblockLuma16ColStrongAsm = deblockLuma16ColStrongAVX2
	deblockChroma16RowAsm = deblockChroma16RowAVX2
	deblockChroma16ColAsm = deblockChroma16ColAVX2
	deblockLumaColAsm = deblockLumaColAVX2

	deblockLumaRowStrongAsm = deblockLumaRowStrongAVX2
	deblockLumaColStrongAsm = deblockLumaColStrongAVX2

	deblockChromaRowAsm = deblockChromaRowAVX2
	deblockChromaColAsm = deblockChromaColAVX2
}

//go:noescape
func rgbaRowAVX2(dst, y, cb, cr *uint8, n int, m *rgbMatrix)

//go:noescape
func rgba2RowAVX2(dst, y, cb, cr *uint8, n int, m *rgbMatrix)

func rgbaRow(dst, y, cb, cr []uint8, m *rgbMatrix, half bool) int {
	n := len(y) &^ 15
	if !hasAVX2 || n == 0 {
		return 0
	}

	_ = dst[4*n-1]

	if half {
		_, _ = cb[n/2-1], cr[n/2-1]
		rgba2RowAVX2(&dst[0], &y[0], &cb[0], &cr[0], n, m)
	} else {
		_, _ = cb[n-1], cr[n-1]
		rgbaRowAVX2(&dst[0], &y[0], &cb[0], &cr[0], n, m)
	}

	return n
}
