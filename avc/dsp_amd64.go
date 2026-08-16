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

func dspInit() {
	mcCopy8Asm = func(dst []uint8, dstStride int, src []uint8, srcStride, w, h int) {
		mcCopy8SSE(&dst[0], dstStride, &src[0], srcStride, w, h)
	}

	if !hasAVX2 {
		return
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
