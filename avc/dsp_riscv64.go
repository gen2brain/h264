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
func significanceRISCV64(c *cabac, sig *[64]uint8, sigBase, lastBase int,
	sigTab, lastTab *[63]uint8, maxCoeff int) int

func dspInit() {
	significanceAsm = significanceRISCV64

	mcCopy8Asm = mcCopy8RVV

	mcTapHAsm = mcTapH8RVV
	mcTapVAsm = mcTapV8RVV
	mcDiagAsm = mcDiag8RVV
	mcTapHVAsm = mcTapHV8RVV

	mcChromaAsm = mcChroma8RVV
	mcLinearAsm = mcLinear8RVV

	combineAvgAsm = combineAvg8RVV

	deblockLumaRowAsm = deblockLumaRowRVV
	deblockLumaColAsm = deblockLumaColRVV

	deblockLumaRowStrongAsm = deblockLumaRowStrongRVV
	deblockLumaColStrongAsm = deblockLumaColStrongRVV

	deblockChromaRowAsm = deblockChromaRowRVV
	deblockChromaColAsm = deblockChromaColRVV
}
