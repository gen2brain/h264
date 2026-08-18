package avc

const (
	i4Vertical = iota
	i4Horizontal
	i4DC
	i4DiagDownLeft
	i4DiagDownRight
	i4VerticalRight
	i4HorizontalDown
	i4VerticalLeft
	i4HorizontalUp
)

const (
	i16Vertical = iota
	i16Horizontal
	i16DC
	i16Plane
)

const (
	chromaDC = iota
	chromaHorizontal
	chromaVertical
	chromaPlane
)

func clip1(v, maxVal int32) int32 {
	if v < 0 {
		return 0
	}

	if v > maxVal {
		return maxVal
	}

	return v
}

// leftAt and topAt are the reference samples of 8.3.1.2 with p[-1,-1] reached
// through either edge.
func (r *refSamples) leftAt(i int) int32 {
	if i < 0 {
		return r.corner
	}

	return r.left[i]
}

func (r *refSamples) topAt(i int) int32 {
	if i < 0 {
		return r.corner
	}

	return r.top[i]
}

type refSamples struct {
	top    [17]int32
	left   [17]int32
	corner int32

	haveTop    bool
	haveLeft   bool
	haveCorner bool

	// leftBits is the availability of the left column row by row, which the
	// chroma DC of 8.3.4.1 reads per block.
	leftBits uint32
}

// leftGroup reports the four left samples from y as available.
func (r *refSamples) leftGroup(y int) bool {
	return r.leftBits>>y&15 == 15
}

func predIntra4x4[P pixel](dst []P, off, stride int, mode int, r *refSamples, maxVal int32) {
	switch mode {
	case i4Vertical:
		for y := range 4 {
			o := off + y*stride
			row := dst[o : o+4]

			for x := range row {
				row[x] = P(r.topAt(x))
			}
		}
	case i4Horizontal:
		for y := range 4 {
			o := off + y*stride
			row := dst[o : o+4]

			for x := range row {
				row[x] = P(r.leftAt(y))
			}
		}
	case i4DC:
		var dc int32

		switch {
		case r.haveTop && r.haveLeft:
			dc = (r.topAt(0) + r.topAt(1) + r.topAt(2) + r.topAt(3) + r.leftAt(0) + r.leftAt(1) + r.leftAt(2) + r.leftAt(3) + 4) >> 3
		case r.haveLeft:
			dc = (r.leftAt(0) + r.leftAt(1) + r.leftAt(2) + r.leftAt(3) + 2) >> 2
		case r.haveTop:
			dc = (r.topAt(0) + r.topAt(1) + r.topAt(2) + r.topAt(3) + 2) >> 2
		default:
			dc = (maxVal + 1) >> 1
		}

		for y := range 4 {
			o := off + y*stride
			row := dst[o : o+4]

			for x := range row {
				row[x] = P(dc)
			}
		}
	case i4DiagDownLeft:
		for y := range 4 {
			o := off + y*stride
			row := dst[o : o+4]

			for x := range row {
				if x == 3 && y == 3 {
					row[x] = P((r.topAt(6) + 3*r.topAt(7) + 2) >> 2)
				} else {
					row[x] = P((r.topAt(x+y) + 2*r.topAt(x+y+1) + r.topAt(x+y+2) + 2) >> 2)
				}
			}
		}
	case i4DiagDownRight:
		for y := range 4 {
			o := off + y*stride
			row := dst[o : o+4]

			for x := range row {
				switch {
				case x > y:
					row[x] = P((r.topAt(x-y-2) + 2*r.topAt(x-y-1) + r.topAt(x-y) + 2) >> 2)
				case x < y:
					row[x] = P((r.leftAt(y-x-2) + 2*r.leftAt(y-x-1) + r.leftAt(y-x) + 2) >> 2)
				default:
					row[x] = P((r.topAt(0) + 2*r.corner + r.leftAt(0) + 2) >> 2)
				}
			}
		}
	case i4VerticalRight:
		for y := range 4 {
			o := off + y*stride
			row := dst[o : o+4]

			for x := range row {
				z := 2*x - y

				switch {
				case z >= 0 && z&1 == 0:
					row[x] = P((r.topAt(x-(y>>1)-1) + r.topAt(x-(y>>1)) + 1) >> 1)
				case z >= 0:
					row[x] = P((r.topAt(x-(y>>1)-2) + 2*r.topAt(x-(y>>1)-1) + r.topAt(x-(y>>1)) + 2) >> 2)
				case z == -1:
					row[x] = P((r.leftAt(0) + 2*r.corner + r.topAt(0) + 2) >> 2)
				default:
					row[x] = P((r.leftAt(y-1) + 2*r.leftAt(y-2) + r.leftAt(y-3) + 2) >> 2)
				}
			}
		}
	case i4HorizontalDown:
		for y := range 4 {
			o := off + y*stride
			row := dst[o : o+4]

			for x := range row {
				z := 2*y - x

				switch {
				case z >= 0 && z&1 == 0:
					row[x] = P((r.leftAt(y-(x>>1)-1) + r.leftAt(y-(x>>1)) + 1) >> 1)
				case z >= 0:
					row[x] = P((r.leftAt(y-(x>>1)-2) + 2*r.leftAt(y-(x>>1)-1) + r.leftAt(y-(x>>1)) + 2) >> 2)
				case z == -1:
					row[x] = P((r.leftAt(0) + 2*r.corner + r.topAt(0) + 2) >> 2)
				default:
					row[x] = P((r.topAt(x-1) + 2*r.topAt(x-2) + r.topAt(x-3) + 2) >> 2)
				}
			}
		}
	case i4VerticalLeft:
		for y := range 4 {
			o := off + y*stride
			row := dst[o : o+4]

			for x := range row {
				if y&1 == 0 {
					row[x] = P((r.topAt(x+(y>>1)) + r.topAt(x+(y>>1)+1) + 1) >> 1)
				} else {
					row[x] = P((r.topAt(x+(y>>1)) + 2*r.topAt(x+(y>>1)+1) + r.topAt(x+(y>>1)+2) + 2) >> 2)
				}
			}
		}
	case i4HorizontalUp:
		for y := range 4 {
			o := off + y*stride
			row := dst[o : o+4]

			for x := range row {
				z := x + 2*y

				switch {
				case z < 5 && z&1 == 0:
					row[x] = P((r.leftAt(y+(x>>1)) + r.leftAt(y+(x>>1)+1) + 1) >> 1)
				case z < 5:
					row[x] = P((r.leftAt(y+(x>>1)) + 2*r.leftAt(y+(x>>1)+1) + r.leftAt(y+(x>>1)+2) + 2) >> 2)
				case z == 5:
					row[x] = P((r.leftAt(2) + 3*r.leftAt(3) + 2) >> 2)
				default:
					row[x] = P(r.leftAt(3))
				}
			}
		}
	}
}

func filterIntra8x8(r *refSamples) refSamples {
	f := *r
	t, l := &r.top, &r.left

	if r.haveTop {
		if r.haveCorner {
			f.top[0] = (r.corner + 2*t[0] + t[1] + 2) >> 2
		} else {
			f.top[0] = (3*t[0] + t[1] + 2) >> 2
		}

		for x := 1; x < 15; x++ {
			f.top[x] = (t[x-1] + 2*t[x] + t[x+1] + 2) >> 2
		}

		f.top[15] = (t[14] + 3*t[15] + 2) >> 2
	}

	if r.haveCorner {
		switch {
		case r.haveTop && r.haveLeft:
			f.corner = (t[0] + 2*r.corner + l[0] + 2) >> 2
		case r.haveTop:
			f.corner = (3*r.corner + t[0] + 2) >> 2
		case r.haveLeft:
			f.corner = (3*r.corner + l[0] + 2) >> 2
		}
	}

	if r.haveLeft {
		if r.haveCorner {
			f.left[0] = (r.corner + 2*l[0] + l[1] + 2) >> 2
		} else {
			f.left[0] = (3*l[0] + l[1] + 2) >> 2
		}

		for y := 1; y < 7; y++ {
			f.left[y] = (l[y-1] + 2*l[y] + l[y+1] + 2) >> 2
		}

		f.left[7] = (l[6] + 3*l[7] + 2) >> 2
	}

	return f
}

func predIntra8x8[P pixel](dst []P, off, stride int, mode int, raw *refSamples, maxVal int32) {
	r := filterIntra8x8(raw)
	switch mode {
	case i4Vertical:
		for y := range 8 {
			o := off + y*stride
			row := dst[o : o+8]

			for x := range row {
				row[x] = P(r.topAt(x))
			}
		}
	case i4Horizontal:
		for y := range 8 {
			o := off + y*stride
			row := dst[o : o+8]

			for x := range row {
				row[x] = P(r.leftAt(y))
			}
		}
	case i4DC:
		var dc int32

		switch {
		case r.haveTop && r.haveLeft:
			for i := range 8 {
				dc += r.topAt(i) + r.leftAt(i)
			}

			dc = (dc + 8) >> 4
		case r.haveLeft:
			for i := range 8 {
				dc += r.leftAt(i)
			}

			dc = (dc + 4) >> 3
		case r.haveTop:
			for i := range 8 {
				dc += r.topAt(i)
			}

			dc = (dc + 4) >> 3
		default:
			dc = (maxVal + 1) >> 1
		}

		for y := range 8 {
			o := off + y*stride
			row := dst[o : o+8]

			for x := range row {
				row[x] = P(dc)
			}
		}
	case i4DiagDownLeft:
		for y := range 8 {
			o := off + y*stride
			row := dst[o : o+8]

			for x := range row {
				if x == 7 && y == 7 {
					row[x] = P((r.topAt(14) + 3*r.topAt(15) + 2) >> 2)
				} else {
					row[x] = P((r.topAt(x+y) + 2*r.topAt(x+y+1) + r.topAt(x+y+2) + 2) >> 2)
				}
			}
		}
	case i4DiagDownRight:
		for y := range 8 {
			o := off + y*stride
			row := dst[o : o+8]

			for x := range row {
				switch {
				case x > y:
					row[x] = P((r.topAt(x-y-2) + 2*r.topAt(x-y-1) + r.topAt(x-y) + 2) >> 2)
				case x < y:
					row[x] = P((r.leftAt(y-x-2) + 2*r.leftAt(y-x-1) + r.leftAt(y-x) + 2) >> 2)
				default:
					row[x] = P((r.topAt(0) + 2*r.corner + r.leftAt(0) + 2) >> 2)
				}
			}
		}
	case i4VerticalRight:
		for y := range 8 {
			o := off + y*stride
			row := dst[o : o+8]

			for x := range row {
				z := 2*x - y

				switch {
				case z >= 0 && z&1 == 0:
					row[x] = P((r.topAt(x-(y>>1)-1) + r.topAt(x-(y>>1)) + 1) >> 1)
				case z >= 0:
					row[x] = P((r.topAt(x-(y>>1)-2) + 2*r.topAt(x-(y>>1)-1) + r.topAt(x-(y>>1)) + 2) >> 2)
				case z == -1:
					row[x] = P((r.leftAt(0) + 2*r.corner + r.topAt(0) + 2) >> 2)
				default:
					row[x] = P((r.leftAt(y-2*x-1) + 2*r.leftAt(y-2*x-2) + r.leftAt(y-2*x-3) + 2) >> 2)
				}
			}
		}
	case i4HorizontalDown:
		for y := range 8 {
			o := off + y*stride
			row := dst[o : o+8]

			for x := range row {
				z := 2*y - x

				switch {
				case z >= 0 && z&1 == 0:
					row[x] = P((r.leftAt(y-(x>>1)-1) + r.leftAt(y-(x>>1)) + 1) >> 1)
				case z >= 0:
					row[x] = P((r.leftAt(y-(x>>1)-2) + 2*r.leftAt(y-(x>>1)-1) + r.leftAt(y-(x>>1)) + 2) >> 2)
				case z == -1:
					row[x] = P((r.leftAt(0) + 2*r.corner + r.topAt(0) + 2) >> 2)
				default:
					row[x] = P((r.topAt(x-2*y-1) + 2*r.topAt(x-2*y-2) + r.topAt(x-2*y-3) + 2) >> 2)
				}
			}
		}
	case i4VerticalLeft:
		for y := range 8 {
			o := off + y*stride
			row := dst[o : o+8]

			for x := range row {
				if y&1 == 0 {
					row[x] = P((r.topAt(x+(y>>1)) + r.topAt(x+(y>>1)+1) + 1) >> 1)
				} else {
					row[x] = P((r.topAt(x+(y>>1)) + 2*r.topAt(x+(y>>1)+1) + r.topAt(x+(y>>1)+2) + 2) >> 2)
				}
			}
		}
	case i4HorizontalUp:
		for y := range 8 {
			o := off + y*stride
			row := dst[o : o+8]

			for x := range row {
				z := x + 2*y

				switch {
				case z < 13 && z&1 == 0:
					row[x] = P((r.leftAt(y+(x>>1)) + r.leftAt(y+(x>>1)+1) + 1) >> 1)
				case z < 13:
					row[x] = P((r.leftAt(y+(x>>1)) + 2*r.leftAt(y+(x>>1)+1) + r.leftAt(y+(x>>1)+2) + 2) >> 2)
				case z == 13:
					row[x] = P((r.leftAt(6) + 3*r.leftAt(7) + 2) >> 2)
				default:
					row[x] = P(r.leftAt(7))
				}
			}
		}
	}
}

func predIntra16x16[P pixel](dst []P, off, stride int, mode int, r *refSamples, maxVal int32) {
	switch mode {
	case i16Vertical:
		for y := range 16 {
			o := off + y*stride
			row := dst[o : o+16]

			for x := range row {
				row[x] = P(r.topAt(x))
			}
		}
	case i16Horizontal:
		for y := range 16 {
			v := P(r.leftAt(y))

			o := off + y*stride
			row := dst[o : o+16]

			for x := range row {
				row[x] = v
			}
		}
	case i16DC:
		var dc int32

		switch {
		case r.haveTop && r.haveLeft:
			for i := range 16 {
				dc += r.topAt(i) + r.leftAt(i)
			}

			dc = (dc + 16) >> 5
		case r.haveLeft:
			for i := range 16 {
				dc += r.leftAt(i)
			}

			dc = (dc + 8) >> 4
		case r.haveTop:
			for i := range 16 {
				dc += r.topAt(i)
			}

			dc = (dc + 8) >> 4
		default:
			dc = (maxVal + 1) >> 1
		}

		v := P(dc)

		for y := range 16 {
			o := off + y*stride
			row := dst[o : o+16]

			for x := range row {
				row[x] = v
			}
		}
	case i16Plane:
		var h, v int32

		for i := range 8 {
			h += int32(i+1) * (r.topAt(8+i) - r.topAt(6-i))
			v += int32(i+1) * (r.leftAt(8+i) - r.leftAt(6-i))
		}

		a := 16 * (r.leftAt(15) + r.topAt(15))
		b := (5*h + 32) >> 6
		cc := (5*v + 32) >> 6

		for y := range 16 {
			o := off + y*stride
			row := dst[o : o+16]

			base := a + cc*int32(y-7) + 16

			for x := range row {
				row[x] = P(clip1((base+b*int32(x-7))>>5, maxVal))
			}
		}
	}
}

func predIntraChroma[P pixel](dst []P, off, stride int, mode int, r *refSamples,
	w, h int, chromaArrayType uint32, maxVal int32,
) {
	switch mode {
	case chromaDC:
		for y0 := 0; y0 < h; y0 += 4 {
			for x0 := 0; x0 < w; x0 += 4 {
				var sumT, sumL int32

				for i := range 4 {
					sumT += r.topAt(x0 + i)
					sumL += r.leftAt(y0 + i)
				}

				var dc int32

				useBoth := (x0 == 0 && y0 == 0) || (x0 > 0 && y0 > 0)
				left := r.leftGroup(y0)

				switch {
				case useBoth && r.haveTop && left:
					dc = (sumT + sumL + 4) >> 3
				case useBoth && left:
					dc = (sumL + 2) >> 2
				case useBoth && r.haveTop:
					dc = (sumT + 2) >> 2
				case x0 > 0 && r.haveTop:
					dc = (sumT + 2) >> 2
				case x0 > 0 && left:
					dc = (sumL + 2) >> 2
				case y0 > 0 && left:
					dc = (sumL + 2) >> 2
				case y0 > 0 && r.haveTop:
					dc = (sumT + 2) >> 2
				default:
					dc = (maxVal + 1) >> 1
				}

				v := P(dc)

				for y := y0; y < y0+4; y++ {
					o := off + y*stride + x0
					row := dst[o : o+4]

					for x := range row {
						row[x] = v
					}
				}
			}
		}
	case chromaHorizontal:
		for y := range h {
			v := P(r.leftAt(y))

			o := off + y*stride
			row := dst[o : o+w]

			for x := range row {
				row[x] = v
			}
		}
	case chromaVertical:
		for y := range h {
			o := off + y*stride
			row := dst[o : o+w]

			for x := range row {
				row[x] = P(r.topAt(x))
			}
		}
	case chromaPlane:
		xCF, yCF := 0, 0

		if chromaArrayType == 3 {
			xCF = 4
		}

		if chromaArrayType != 1 {
			yCF = 4
		}

		var hh, vv int32

		for i := range 4 + xCF {
			hh += int32(i+1) * (r.topAt(4+xCF+i) - r.topAt(2+xCF-i))
		}

		for i := range 4 + yCF {
			vv += int32(i+1) * (r.leftAt(4+yCF+i) - r.leftAt(2+yCF-i))
		}

		a := 16 * (r.leftAt(h-1) + r.topAt(w-1))

		bm, cm := int32(34), int32(34)
		if chromaArrayType == 3 {
			bm = 5
		}

		if chromaArrayType != 1 {
			cm = 5
		}

		b := (bm*hh + 32) >> 6
		cc := (cm*vv + 32) >> 6

		for y := range h {
			o := off + y*stride
			row := dst[o : o+w]

			base := a + cc*int32(y-3-yCF) + 16

			for x := range row {
				row[x] = P(clip1((base+b*int32(x-3-xCF))>>5, maxVal))
			}
		}
	}
}
