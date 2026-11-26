package avc

var normAdjust4x4 = [6][3]int32{
	{10, 13, 16},
	{11, 14, 18},
	{13, 16, 20},
	{14, 18, 23},
	{16, 20, 25},
	{18, 23, 29},
}

var normAdjust8x8 = [6][6]int32{
	{20, 18, 32, 19, 25, 24},
	{22, 19, 35, 21, 28, 26},
	{26, 23, 42, 24, 33, 31},
	{28, 25, 45, 26, 35, 33},
	{32, 28, 51, 30, 40, 38},
	{36, 32, 58, 34, 46, 43},
}

var cat8x8 = [16]uint8{0, 3, 4, 3, 3, 1, 5, 1, 4, 5, 2, 5, 3, 1, 5, 1}

var qpcTable = [52]int32{
	0, 1, 2, 3, 4, 5, 6, 7, 8, 9, 10, 11, 12, 13, 14, 15, 16, 17,
	18, 19, 20, 21, 22, 23, 24, 25, 26, 27, 28, 29, 29, 30, 31, 32,
	32, 33, 34, 34, 35, 35, 36, 36, 37, 37, 37, 38, 38, 38, 39, 39,
	39, 39,
}

// chromaQP is QPc of Table 8-15, which 8.7.2.2 wants without QpBdOffsetC and
// 8.5.8 wants with it.
func chromaQP(qpY, offset, bdOffsetC int32) int32 {
	qpi := clip3(-bdOffsetC, 51, qpY+offset)
	if qpi < 0 {
		return qpi
	}

	return qpcTable[qpi]
}

// levelScale holds the products of 8.5.9 in raster order.
type levelScale struct {
	l4 [6][6][16]int32
	l8 [6][6][64]int32
}

func (l *levelScale) build(s *scalingLists) {
	for list := range 6 {
		var w [16]int32

		for k, v := range s.l4[list] {
			w[zigzag4x4[k]] = int32(v)
		}

		for m := range 6 {
			for i := range 16 {
				cat := i/4&1 + i&1
				l.l4[list][m][i] = normAdjust4x4[m][cat] * w[i]
			}
		}
	}

	for list := range 6 {
		var w [64]int32

		for k, v := range s.l8[list] {
			w[zigzag8x8[k]] = int32(v)
		}

		for m := range 6 {
			for i := range 64 {
				cat := cat8x8[i/8%4*4+i%4]
				l.l8[list][m][i] = normAdjust8x8[m][cat] * w[i]
			}
		}
	}
}

func dequant4x4(block *[16]int32, scale *[16]int32, qp int32) {
	per := qp / 6

	if per >= 4 {
		sh := uint32(per - 4)

		for i := range block {
			block[i] = block[i] * scale[i] << sh
		}

		return
	}

	sh := uint32(4 - per)
	round := int32(1) << (3 - per)

	for i := range block {
		block[i] = (block[i]*scale[i] + round) >> sh
	}
}

func dequant8x8(block *[64]int32, scale *[64]int32, qp int32) {
	per := qp / 6

	if per >= 6 {
		sh := uint32(per - 6)

		for i := range block {
			block[i] = block[i] * scale[i] << sh
		}

		return
	}

	sh := uint32(6 - per)
	round := int32(1) << (5 - per)

	for i := range block {
		block[i] = (block[i]*scale[i] + round) >> sh
	}
}

func dequantLumaDC(dc *[16]int32, scaleDC, qp int32) {
	per := qp / 6

	if per >= 6 {
		sh := uint32(per - 6)

		for i := range dc {
			dc[i] = dc[i] * scaleDC << sh
		}

		return
	}

	sh := uint32(6 - per)
	round := int32(1) << (5 - per)

	for i := range dc {
		dc[i] = (dc[i]*scaleDC + round) >> sh
	}
}

func dequantChromaDC(dc []int32, scaleDC, qp, shift int32) {
	per := qp / 6

	for i := range dc {
		dc[i] = dc[i] * scaleDC << per >> shift
	}
}

// idctAdd4x4 is 8.5.12.2 with the sample construction of 8.5.13 folded into
// its second pass, so the block is not written out and read back between them.
func idctAdd4x4[P pixel](dst []P, off, stride int, b *[16]int32, maxVal int32) {
	switch d := any(dst).(type) {
	case []uint8:
		_ = d[off+3*stride+3]

		if idctAdd8(&d[off], stride, b) {
			return
		}
	case []uint16:
		_ = d[off+3*stride+3]

		if idctAdd16(&d[off], stride, b, int(maxVal)) {
			return
		}
	}

	idctAdd4x4Go(dst, off, stride, b, maxVal)
}

func idctAdd4x4Go[P pixel](dst []P, off, stride int, b *[16]int32, maxVal int32) {
	b[0] += 32

	for i := 0; i < 16; i += 4 {
		z0 := b[i] + b[i+2]
		z1 := b[i] - b[i+2]
		z2 := b[i+1]>>1 - b[i+3]
		z3 := b[i+1] + b[i+3]>>1

		b[i] = z0 + z3
		b[i+1] = z1 + z2
		b[i+2] = z1 - z2
		b[i+3] = z0 - z3
	}

	for j := range 4 {
		z0 := b[j] + b[8+j]
		z1 := b[j] - b[8+j]
		z2 := b[4+j]>>1 - b[12+j]
		z3 := b[4+j] + b[12+j]>>1

		o := off + j

		dst[o] = P(clip1(int32(dst[o])+(z0+z3)>>6, maxVal))
		o += stride
		dst[o] = P(clip1(int32(dst[o])+(z1+z2)>>6, maxVal))
		o += stride
		dst[o] = P(clip1(int32(dst[o])+(z1-z2)>>6, maxVal))
		o += stride
		dst[o] = P(clip1(int32(dst[o])+(z0-z3)>>6, maxVal))
	}
}

func acZero(b *[16]int32) bool {
	return b[1]|b[2]|b[3]|b[4]|b[5]|b[6]|b[7]|b[8]|b[9]|b[10]|b[11]|b[12]|b[13]|b[14]|b[15] == 0
}

func dcAdd4x4[P pixel](dst []P, off, stride int, dc, maxVal int32) {
	v := (dc + 32) >> 6
	if v == 0 {
		return
	}

	for range 4 {
		row := dst[off : off+4]

		for x := range row {
			row[x] = P(clip1(int32(row[x])+v, maxVal))
		}

		off += stride
	}
}

func idct8Butterfly(x0, x1, x2, x3, x4, x5, x6, x7 int32) (b0, b1, b2, b3, b4, b5, b6, b7 int32) {
	a0 := x0 + x4
	a2 := x0 - x4
	a4 := x2>>1 - x6
	a6 := x6>>1 + x2

	b0 = a0 + a6
	b2 = a2 + a4
	b4 = a2 - a4
	b6 = a0 - a6

	a1 := -x3 + x5 - x7 - x7>>1
	a3 := x1 + x7 - x3 - x3>>1
	a5 := -x1 + x7 + x5 + x5>>1
	a7 := x3 + x5 + x1 + x1>>1

	b1 = a7>>2 + a1
	b3 = a3 + a5>>2
	b5 = a3>>2 - a5
	b7 = a7 - a1>>2

	return b0, b1, b2, b3, b4, b5, b6, b7
}

func idct8x8(b *[64]int32) {
	b[0] += 32

	for i := 0; i < 64; i += 8 {
		b0, b1, b2, b3, b4, b5, b6, b7 := idct8Butterfly(
			b[i], b[i+1], b[i+2], b[i+3], b[i+4], b[i+5], b[i+6], b[i+7])

		b[i] = b0 + b7
		b[i+1] = b2 + b5
		b[i+2] = b4 + b3
		b[i+3] = b6 + b1
		b[i+4] = b6 - b1
		b[i+5] = b4 - b3
		b[i+6] = b2 - b5
		b[i+7] = b0 - b7
	}

	for i := range 8 {
		b0, b1, b2, b3, b4, b5, b6, b7 := idct8Butterfly(
			b[i], b[i+8], b[i+16], b[i+24], b[i+32], b[i+40], b[i+48], b[i+56])

		b[i] = (b0 + b7) >> 6
		b[i+8] = (b2 + b5) >> 6
		b[i+16] = (b4 + b3) >> 6
		b[i+24] = (b6 + b1) >> 6
		b[i+32] = (b6 - b1) >> 6
		b[i+40] = (b4 - b3) >> 6
		b[i+48] = (b2 - b5) >> 6
		b[i+56] = (b0 - b7) >> 6
	}
}

func hadamard4x4(dc *[16]int32) {
	for i := 0; i < 16; i += 4 {
		a := dc[i] + dc[i+1] + dc[i+2] + dc[i+3]
		b := dc[i] + dc[i+1] - dc[i+2] - dc[i+3]
		c := dc[i] - dc[i+1] - dc[i+2] + dc[i+3]
		d := dc[i] - dc[i+1] + dc[i+2] - dc[i+3]

		dc[i], dc[i+1], dc[i+2], dc[i+3] = a, b, c, d
	}

	for j := range 4 {
		a := dc[j] + dc[4+j] + dc[8+j] + dc[12+j]
		b := dc[j] + dc[4+j] - dc[8+j] - dc[12+j]
		c := dc[j] - dc[4+j] - dc[8+j] + dc[12+j]
		d := dc[j] - dc[4+j] + dc[8+j] - dc[12+j]

		dc[j], dc[4+j], dc[8+j], dc[12+j] = a, b, c, d
	}
}

// hadamard2x4 is the chroma DC transform of 8.5.11.1 at 4:2:2, over a 2 wide
// by 4 tall array in raster order.
func hadamard2x4(dc []int32) {
	for j := range 2 {
		c0, c1, c2, c3 := dc[j], dc[2+j], dc[4+j], dc[6+j]

		dc[j] = c0 + c1 + c2 + c3
		dc[2+j] = c0 + c1 - c2 - c3
		dc[4+j] = c0 - c1 - c2 + c3
		dc[6+j] = c0 - c1 + c2 - c3
	}

	for i := range 4 {
		a, b := dc[i*2], dc[i*2+1]

		dc[i*2], dc[i*2+1] = a+b, a-b
	}
}

func hadamard2x2(dc []int32) {
	a := dc[0] + dc[1] + dc[2] + dc[3]
	b := dc[0] - dc[1] + dc[2] - dc[3]
	c := dc[0] + dc[1] - dc[2] - dc[3]
	d := dc[0] - dc[1] - dc[2] + dc[3]

	dc[0], dc[1], dc[2], dc[3] = a, b, c, d
}
