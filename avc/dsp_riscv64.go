//go:build riscv64 && riscv64.rva23u64 && !noasm

package avc

//go:noescape
func deblockLumaRowRVV(pix *uint8, stride int, tc0 uint64, alpha, beta int32)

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

func dspInit() {
	mcCopy8Asm = func(dst []uint8, dstStride int, src []uint8, srcStride, w, h int) {
		mcCopy8RVV(&dst[0], dstStride, &src[0], srcStride, w, h)
	}

	deblockLumaRowAsm = func(pix []uint8, off, stride int, tc0 uint64, alpha, beta int32) {
		deblockLumaRowRVV(&pix[off], stride, tc0, alpha, beta)
	}

	deblockLumaColAsm = func(pix []uint8, off, stride int, tc0 uint64, alpha, beta int32) {
		deblockLumaColRVV(&pix[off], stride, tc0, alpha, beta)
	}

	deblockLumaRowStrongAsm = func(pix []uint8, off, stride int, alpha, beta int32) {
		deblockLumaRowStrongRVV(&pix[off], stride, alpha, beta)
	}

	deblockLumaColStrongAsm = func(pix []uint8, off, stride int, alpha, beta int32) {
		deblockLumaColStrongRVV(&pix[off], stride, alpha, beta)
	}

	deblockChromaRowAsm = func(pix []uint8, off, stride int, tc uint64, alpha, beta int32) {
		deblockChromaRowRVV(&pix[off], stride, tc, alpha, beta)
	}

	deblockChromaColAsm = func(pix []uint8, off, stride int, tc uint64, alpha, beta int32) {
		deblockChromaColRVV(&pix[off], stride, tc, alpha, beta)
	}
}
