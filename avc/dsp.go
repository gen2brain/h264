package avc

// mcCopy8Asm is the integer-position case of 8.4.2.2.1 for eight-bit samples.
var mcCopy8Asm func(dst []uint8, dstStride int, src []uint8, srcStride, w, h int)

// deblockLumaRowAsm and deblockLumaColAsm are the bS below four filter of
// 8.7.2.3 over one edge, between rows and between columns.
var (
	deblockLumaRowAsm func(pix []uint8, off, stride int, tc0 uint64, alpha, beta int32)
	deblockLumaColAsm func(pix []uint8, off, stride int, tc0 uint64, alpha, beta int32)
)

// deblockChromaRowAsm and deblockChromaColAsm are 8.7.2.3 for chroma over one
// edge, between rows and between columns.
var (
	deblockChromaRowAsm func(pix []uint8, off, stride int, tc uint64, alpha, beta int32)
	deblockChromaColAsm func(pix []uint8, off, stride int, tc uint64, alpha, beta int32)
)

// deblockLumaRowStrongAsm and deblockLumaColStrongAsm are the bS four filter
// of 8.7.2.3 over one edge, between rows and between columns.
var (
	deblockLumaRowStrongAsm func(pix []uint8, off, stride int, alpha, beta int32)
	deblockLumaColStrongAsm func(pix []uint8, off, stride int, alpha, beta int32)
)

func init() { dspInit() }
