//go:build noasm || (!amd64 && !arm64 && !(riscv64 && riscv64.rva23u64))

package avc

func dspInit() {}

func residualBlock(c *cabac, dst *int32, scan *uint8, sigBase, lastBase int,
	sigTab, lastTab *[63]uint8, maxCoeff, absBase, gt1 int) bool {
	return false
}

func coeffLevel(c *cabac, dst *int32, scan *uint8, sig *[64]uint8, numCoeff, absBase, gt1 int) bool {
	return false
}
