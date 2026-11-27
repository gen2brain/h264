//go:build noasm || (!amd64 && !arm64 && !(riscv64 && riscv64.rva23u64))

package avc

func dspInit() {}

func residualBlock(c *cabac, dst *int32, scan *uint8, sigBase, lastBase int,
	sigTab, lastTab *[63]uint8, maxCoeff, absBase, gt1 int) bool {
	return false
}

func combineWeight(dst *uint8, dstStride int, a, b *uint8, w, h int, wt *biWeight) bool {
	return false
}

func idctAdd8(dst *uint8, stride int, b *[16]int32) bool {
	return false
}

func idctAdd16(dst *uint16, stride int, b *[16]int32, maxVal int) bool {
	return false
}

func combineWeight16(dst *uint16, dstStride int, a, b *uint16, w, h int, wt *biWeight) bool {
	return false
}

func coeffLevel(c *cabac, dst *int32, scan *uint8, sig *[64]uint8, numCoeff, absBase, gt1 int) bool {
	return false
}

func rgbaRow(dst, y, cb, cr []uint8, m *rgbMatrix, half bool) int {
	return 0
}
