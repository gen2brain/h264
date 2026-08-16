//go:build amd64 && !noasm

package avc

var hasAVX2 = cpuidAVX2()

func cpuidAVX2() bool

//go:noescape
func deblockLumaRowAVX2(pix *uint8, stride int, tc0 uint64, alpha, beta int32)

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
func significanceAMD64(c *cabac, sig *[64]uint8, sigBase, lastBase int,
	sigTab, lastTab *[63]uint8, maxCoeff int) int

func dspInit() {
	significanceAsm = significanceAMD64

	mcCopy8Asm = func(dst []uint8, dstStride int, src []uint8, srcStride, w, h int) {
		mcCopy8SSE(&dst[0], dstStride, &src[0], srcStride, w, h)
	}

	if !hasAVX2 {
		return
	}

	mcTapHAsm = func(dst []uint8, dstOff, dstStride int, src []uint8, srcOff, srcStride, w, h, avg int) {
		mcTapH8AVX2(&dst[dstOff], dstStride, &src[srcOff], srcStride, w, h, avg)
	}

	mcTapVAsm = func(dst []uint8, dstOff, dstStride int, src []uint8, srcOff, srcStride, w, h, avg int) {
		mcTapV8AVX2(&dst[dstOff], dstStride, &src[srcOff], srcStride, w, h, avg)
	}

	mcDiagAsm = func(dst []uint8, dstOff, dstStride int, src []uint8, srcOff, srcStride, w, h, dx, dy int) {
		mcDiag8AVX2(&dst[dstOff], dstStride, &src[srcOff], srcStride, w, h, dx, dy)
	}

	mcTapHVAsm = func(dst []uint8, dstOff, dstStride int, src []uint8, srcOff, srcStride int,
		inter []int16, part []uint8, w, h int,
	) {
		var p *uint8
		if part != nil {
			p = &part[0]
		}

		mcTapHV8AVX2(&dst[dstOff], dstStride, &src[srcOff], srcStride, &inter[0], p, w, h)
	}

	mcChromaAsm = func(dst []uint8, dstOff, dstStride int, src []uint8, srcOff, srcStride, w, h, fx, fy int) {
		mcChroma8AVX2(&dst[dstOff], dstStride, &src[srcOff], srcStride, w, h, fx, fy)
	}

	mcLinearAsm = func(dst []uint8, dstOff, dstStride int, src []uint8, srcOff, srcStride, step, w, h, f int) {
		mcLinear8AVX2(&dst[dstOff], dstStride, &src[srcOff], srcStride, step, w, h, f)
	}

	combineAvgAsm = func(dst []uint8, off, stride int, a, b []uint8, w, h int) {
		combineAvg8AVX2(&dst[off], stride, &a[0], &b[0], w, h)
	}

	deblockLumaRowAsm = func(pix []uint8, off, stride int, tc0 uint64, alpha, beta int32) {
		deblockLumaRowAVX2(&pix[off], stride, tc0, alpha, beta)
	}

	deblockLumaColAsm = func(pix []uint8, off, stride int, tc0 uint64, alpha, beta int32) {
		deblockLumaColAVX2(&pix[off], stride, tc0, alpha, beta)
	}

	deblockLumaRowStrongAsm = func(pix []uint8, off, stride int, alpha, beta int32) {
		deblockLumaRowStrongAVX2(&pix[off], stride, alpha, beta)
	}

	deblockLumaColStrongAsm = func(pix []uint8, off, stride int, alpha, beta int32) {
		deblockLumaColStrongAVX2(&pix[off], stride, alpha, beta)
	}

	deblockChromaRowAsm = func(pix []uint8, off, stride int, tc uint64, alpha, beta int32) {
		deblockChromaRowAVX2(&pix[off], stride, tc, alpha, beta)
	}

	deblockChromaColAsm = func(pix []uint8, off, stride int, tc uint64, alpha, beta int32) {
		deblockChromaColAVX2(&pix[off], stride, tc, alpha, beta)
	}
}
