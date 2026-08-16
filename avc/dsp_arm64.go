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

func dspInit() {
	mcCopy8Asm = func(dst []uint8, dstStride int, src []uint8, srcStride, w, h int) {
		mcCopy8NEON(&dst[0], dstStride, &src[0], srcStride, w, h)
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
