//go:build arm64 && !noasm

package avc

//go:noescape
func deblockLumaRowNEON(pix *uint8, stride int, tc0 uint64, alpha, beta int32)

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
func significanceARM64(c *cabac, sig *[64]uint8, sigBase, lastBase int,
	sigTab, lastTab *[63]uint8, maxCoeff int) int

func dspInit() {
	significanceAsm = significanceARM64

	mcCopy8Asm = func(dst []uint8, dstStride int, src []uint8, srcStride, w, h int) {
		mcCopy8NEON(&dst[0], dstStride, &src[0], srcStride, w, h)
	}

	mcTapHAsm = func(dst []uint8, dstOff, dstStride int, src []uint8, srcOff, srcStride, w, h, avg int) {
		mcTapH8NEON(&dst[dstOff], dstStride, &src[srcOff], srcStride, w, h, avg)
	}

	mcTapVAsm = func(dst []uint8, dstOff, dstStride int, src []uint8, srcOff, srcStride, w, h, avg int) {
		mcTapV8NEON(&dst[dstOff], dstStride, &src[srcOff], srcStride, w, h, avg)
	}

	mcDiagAsm = func(dst []uint8, dstOff, dstStride int, src []uint8, srcOff, srcStride, w, h, dx, dy int) {
		mcDiag8NEON(&dst[dstOff], dstStride, &src[srcOff], srcStride, w, h, dx, dy)
	}

	mcTapHVAsm = func(dst []uint8, dstOff, dstStride int, src []uint8, srcOff, srcStride int,
		inter []int16, part []uint8, w, h int,
	) {
		var p *uint8
		if part != nil {
			p = &part[0]
		}

		mcTapHV8NEON(&dst[dstOff], dstStride, &src[srcOff], srcStride, &inter[0], p, w, h)
	}

	mcChromaAsm = func(dst []uint8, dstOff, dstStride int, src []uint8, srcOff, srcStride, w, h, fx, fy int) {
		mcChroma8NEON(&dst[dstOff], dstStride, &src[srcOff], srcStride, w, h, fx, fy)
	}

	mcLinearAsm = func(dst []uint8, dstOff, dstStride int, src []uint8, srcOff, srcStride, step, w, h, f int) {
		mcLinear8NEON(&dst[dstOff], dstStride, &src[srcOff], srcStride, step, w, h, f)
	}

	combineAvgAsm = func(dst []uint8, off, stride int, a, b []uint8, w, h int) {
		combineAvg8NEON(&dst[off], stride, &a[0], &b[0], w, h)
	}

	deblockLumaRowAsm = func(pix []uint8, off, stride int, tc0 uint64, alpha, beta int32) {
		deblockLumaRowNEON(&pix[off], stride, tc0, alpha, beta)
	}

	deblockLumaColAsm = func(pix []uint8, off, stride int, tc0 uint64, alpha, beta int32) {
		deblockLumaColNEON(&pix[off], stride, tc0, alpha, beta)
	}

	deblockLumaRowStrongAsm = func(pix []uint8, off, stride int, alpha, beta int32) {
		deblockLumaRowStrongNEON(&pix[off], stride, alpha, beta)
	}

	deblockLumaColStrongAsm = func(pix []uint8, off, stride int, alpha, beta int32) {
		deblockLumaColStrongNEON(&pix[off], stride, alpha, beta)
	}

	deblockChromaRowAsm = func(pix []uint8, off, stride int, tc uint64, alpha, beta int32) {
		deblockChromaRowNEON(&pix[off], stride, tc, alpha, beta)
	}

	deblockChromaColAsm = func(pix []uint8, off, stride int, tc uint64, alpha, beta int32) {
		deblockChromaColNEON(&pix[off], stride, tc, alpha, beta)
	}
}
