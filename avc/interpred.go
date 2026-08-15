package avc

func clampCoord(v, n int) int {
	if v < 0 {
		return 0
	}

	if v >= n {
		return n - 1
	}

	return v
}

func tap6(a, b, c, d, e, f int32) int32 {
	return a - 5*b + 20*c + 20*d - 5*e + f
}

// predLuma is 8.4.2.2.1.
func predLuma(dst []int32, dstStride int, ref []uint8, stride, picW, picH, x, y, fx, fy, w, h int) {
	var ext [21 + 5][21 + 5]int32

	for j := range h + 5 {
		sy := clampCoord(y-2+j, picH)

		for i := range w + 5 {
			ext[j][i] = int32(ref[sy*stride+clampCoord(x-2+i, picW)])
		}
	}

	if fx == 0 && fy == 0 {
		for j := range h {
			for i := range w {
				dst[j*dstStride+i] = ext[j+2][i+2]
			}
		}

		return
	}

	var b1 [21 + 5][21]int32

	for j := range h + 5 {
		for i := range w {
			b1[j][i] = tap6(ext[j][i], ext[j][i+1], ext[j][i+2], ext[j][i+3], ext[j][i+4], ext[j][i+5])
		}
	}

	var h1 [21][21 + 5]int32

	for j := range h {
		for i := range w + 5 {
			h1[j][i] = tap6(ext[j][i], ext[j+1][i], ext[j+2][i], ext[j+3][i], ext[j+4][i], ext[j+5][i])
		}
	}

	half := func(v int32) int32 { return clip1((v+16)>>5, 255) }

	for j := range h {
		for i := range w {
			g := ext[j+2][i+2]
			hh := ext[j+2][i+3]
			m := ext[j+3][i+2]

			bb := half(b1[j+2][i])
			ss := half(b1[j+3][i])
			hv := half(h1[j][i+2])
			mv := half(h1[j][i+3])

			var jj int32

			if fx == 2 || fy == 2 {
				j1 := tap6(b1[j][i], b1[j+1][i], b1[j+2][i], b1[j+3][i], b1[j+4][i], b1[j+5][i])
				jj = clip1((j1+512)>>10, 255)
			}

			var v int32

			switch fy*4 + fx {
			case 0:
				v = g
			case 1:
				v = (g + bb + 1) >> 1
			case 2:
				v = bb
			case 3:
				v = (hh + bb + 1) >> 1
			case 4:
				v = (g + hv + 1) >> 1
			case 5:
				v = (bb + hv + 1) >> 1
			case 6:
				v = (bb + jj + 1) >> 1
			case 7:
				v = (bb + mv + 1) >> 1
			case 8:
				v = hv
			case 9:
				v = (hv + jj + 1) >> 1
			case 10:
				v = jj
			case 11:
				v = (jj + mv + 1) >> 1
			case 12:
				v = (m + hv + 1) >> 1
			case 13:
				v = (hv + ss + 1) >> 1
			case 14:
				v = (jj + ss + 1) >> 1
			case 15:
				v = (mv + ss + 1) >> 1
			}

			dst[j*dstStride+i] = v
		}
	}
}

// predChroma is 8.4.2.2.2.
func predChroma(dst []int32, dstStride int, ref []uint8, stride, picW, picH, x, y, fx, fy, w, h int) {
	for j := range h {
		y0 := clampCoord(y+j, picH)
		y1 := clampCoord(y+j+1, picH)

		for i := range w {
			x0 := clampCoord(x+i, picW)
			x1 := clampCoord(x+i+1, picW)

			a := int32(ref[y0*stride+x0])
			b := int32(ref[y0*stride+x1])
			c := int32(ref[y1*stride+x0])
			d := int32(ref[y1*stride+x1])

			dst[j*dstStride+i] = (int32(8-fx)*int32(8-fy)*a + int32(fx)*int32(8-fy)*b +
				int32(8-fx)*int32(fy)*c + int32(fx)*int32(fy)*d + 32) >> 6
		}
	}
}

func writeBlock(dst []uint8, off, stride int, src []int32, srcStride, w, h int, maxVal int32) {
	for j := range h {
		row := dst[off+j*stride:]

		for i := range w {
			row[i] = uint8(clip1(src[j*srcStride+i], maxVal))
		}
	}
}
