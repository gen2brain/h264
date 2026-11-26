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

// mcInterior reports a block that reads only samples inside the picture.
func mcInterior(x, y, w, h, picW, picH int) bool {
	return x >= 0 && y >= 0 && x+w <= picW && y+h <= picH
}

func tap6(a, b, c, d, e, f int32) int32 {
	return a - 5*b + 20*c + 20*d - 5*e + f
}

// mcScratch is the padded block and the two-dimensional intermediate of
// 8.4.2.2.1. The decoder owns it so that neither escapes into a kernel call.
type mcScratch struct {
	pad     [21 * 21]uint8
	cpad    [17 * 17]uint8
	inter   [21 * 16]int16
	part    [16 * 16]uint8
	pad16   [21 * 21]uint16
	cpad16  [17 * 17]uint16
	part16  [16 * 16]uint16
	inter32 [21 * 16]int32
}

// emulate is the sample repetition of 8.4.2.2.1.
func emulate[P pixel](dst []P, dstStride int, src []P, srcStride, picW, picH, x, y, w, h int) {
	for j := range h {
		o := j * dstStride
		row := dst[o : o+w]
		s := clampCoord(y+j, picH) * srcStride

		for i := range w {
			row[i] = src[s+clampCoord(x+i, picW)]
		}
	}
}

// predLuma is 8.4.2.2.1.
func predLuma(sc *mcScratch, dst []uint8, off, stride int, ref []uint8, refStride, picW, picH,
	x, y, fx, fy, w, h int, maxVal int32,
) {
	var lx, rx, ly, ry int

	if fx != 0 {
		lx, rx = 2, 3
	}

	if fy != 0 {
		ly, ry = 2, 3
	}

	src, srcOff, srcStride := ref, y*refStride+x, refStride

	if !mcInterior(x-lx, y-ly, w+lx+rx, h+ly+ry, picW, picH) {
		bw := w + lx + rx

		emulate(sc.pad[:], bw, ref, refStride, picW, picH, x-lx, y-ly, bw, h+ly+ry)

		src, srcOff, srcStride = sc.pad[:], ly*bw+lx, bw
	}

	switch {
	case fx == 0 && fy == 0:
		if mcCopy8Asm != nil {
			mcCopy8Asm(&dst[off], stride, &src[srcOff], srcStride, w, h)

			return
		}

		mcCopy(dst, off, stride, src, srcOff, srcStride, w, h)
	case fy == 0:
		if mcTapHAsm != nil && maxVal == 255 {
			mcTapHAsm(&dst[off], stride, &src[srcOff], srcStride, w, h, avgPos(fx))

			return
		}

		mcTapH(dst, off, stride, src, srcOff, srcStride, w, h, avgPos(fx), maxVal)
	case fx == 0:
		if mcTapVAsm != nil && maxVal == 255 {
			mcTapVAsm(&dst[off], stride, &src[srcOff], srcStride, w, h, avgPos(fy))

			return
		}

		mcTapV(dst, off, stride, src, srcOff, srcStride, w, h, avgPos(fy), maxVal)
	case fx == 2 || fy == 2:
		if mcTapHVAsm != nil && maxVal == 255 {
			// The four positions beside the centre average it with a half
			// sample the one dimensional kernels already produce.
			var part *uint8

			switch {
			case fx == 2 && fy == 2:
			case fx == 2:
				part = &sc.part[0]
				mcTapHAsm(part, w, &src[srcOff+(fy>>1)*srcStride], srcStride, w, h, -1)
			default:
				part = &sc.part[0]
				mcTapVAsm(part, w, &src[srcOff+(fx>>1)], srcStride, w, h, -1)
			}

			mcTapHVAsm(&dst[off], stride, &src[srcOff], srcStride, &sc.inter[0], part, w, h)

			return
		}

		mcTapHV(dst, off, stride, src, srcOff, srcStride, w, h, fx, fy, maxVal)
	default:
		if mcDiagAsm != nil && maxVal == 255 {
			mcDiagAsm(&dst[off], stride, &src[srcOff], srcStride, w, h, fx>>1, fy>>1)

			return
		}

		mcDiag(dst, off, stride, src, srcOff, srcStride, w, h, fx, fy, maxVal)
	}
}

func predLumaWide(sc *mcScratch, dst []uint16, off, stride int, ref []uint16, refStride, picW, picH,
	x, y, fx, fy, w, h int, maxVal int32,
) {
	var lx, rx, ly, ry int
	if fx != 0 {
		lx, rx = 2, 3
	}
	if fy != 0 {
		ly, ry = 2, 3
	}

	src, srcOff, srcStride := ref, y*refStride+x, refStride
	if !mcInterior(x-lx, y-ly, w+lx+rx, h+ly+ry, picW, picH) {
		bw := w + lx + rx
		emulate(sc.pad16[:], bw, ref, refStride, picW, picH, x-lx, y-ly, bw, h+ly+ry)
		src, srcOff, srcStride = sc.pad16[:], ly*bw+lx, bw
	}

	switch {
	case fx == 0 && fy == 0:
		if mcCopy16Asm != nil {
			mcCopy16Asm(&dst[off], stride, &src[srcOff], srcStride, w, h)

			return
		}

		mcCopy(dst, off, stride, src, srcOff, srcStride, w, h)
	case fy == 0:
		if mcTapH16Asm != nil {
			mcTapH16Asm(&dst[off], stride, &src[srcOff], srcStride, w, h, avgPos(fx), int(maxVal))

			return
		}

		mcTapHWide(dst, off, stride, src, srcOff, srcStride, w, h, avgPos(fx), maxVal)
	case fx == 0:
		if mcTapV16Asm != nil {
			mcTapV16Asm(&dst[off], stride, &src[srcOff], srcStride, w, h, avgPos(fy), int(maxVal))

			return
		}

		mcTapVWide(dst, off, stride, src, srcOff, srcStride, w, h, avgPos(fy), maxVal)
	case fx == 2 || fy == 2:
		if mcTapHV16Asm != nil {
			var part *uint16

			switch {
			case fx == 2 && fy == 2:
			case fx == 2:
				part = &sc.part16[0]
				mcTapH16Asm(part, w, &src[srcOff+(fy>>1)*srcStride], srcStride, w, h, -1, int(maxVal))
			default:
				part = &sc.part16[0]
				mcTapV16Asm(part, w, &src[srcOff+(fx>>1)], srcStride, w, h, -1, int(maxVal))
			}

			mcTapHV16Asm(&dst[off], stride, &src[srcOff], srcStride, &sc.inter32[0], part, w, h, int(maxVal))

			return
		}

		mcTapHVWide(dst, off, stride, src, srcOff, srcStride, w, h, fx, fy, maxVal)
	default:
		if mcDiag16Asm != nil {
			mcDiag16Asm(&dst[off], stride, &src[srcOff], srcStride, w, h, fx>>1, fy>>1, int(maxVal))

			return
		}

		mcDiagWide(dst, off, stride, src, srcOff, srcStride, w, h, fx, fy, maxVal)
	}
}

func avgPos(f int) int {
	if f == 2 {
		return -1
	}

	return f >> 1
}

func mcCopy[P pixel](dst []P, off, stride int, src []P, srcOff, srcStride, w, h int) {
	for j := range h {
		o := off + j*stride
		s := srcOff + j*srcStride

		copy(dst[o:o+w], src[s:s+w])
	}
}

// mcTapH and mcTapV are the six-tap half-sample filter of 8.4.2.2.1.
func mcTapH(dst []uint8, off, stride int, src []uint8, srcOff, srcStride, w, h, avg int,
	maxVal int32,
) {
	for j := range h {
		o := off + j*stride
		row := dst[o : o+w]
		s := srcOff + j*srcStride

		for i := range w {
			k := s + i

			v := clip1((tap6(int32(src[k-2]), int32(src[k-1]), int32(src[k]),
				int32(src[k+1]), int32(src[k+2]), int32(src[k+3]))+16)>>5, maxVal)

			if avg >= 0 {
				v = (v + int32(src[k+avg]) + 1) >> 1
			}

			row[i] = uint8(v)
		}
	}
}

func mcTapV(dst []uint8, off, stride int, src []uint8, srcOff, srcStride, w, h, avg int,
	maxVal int32,
) {
	s2 := 2 * srcStride
	s3 := 3 * srcStride

	for j := range h {
		o := off + j*stride
		row := dst[o : o+w]
		s := srcOff + j*srcStride

		for i := range w {
			k := s + i

			v := clip1((tap6(int32(src[k-s2]), int32(src[k-srcStride]), int32(src[k]),
				int32(src[k+srcStride]), int32(src[k+s2]), int32(src[k+s3]))+16)>>5, maxVal)

			if avg >= 0 {
				v = (v + int32(src[k+avg*srcStride]) + 1) >> 1
			}

			row[i] = uint8(v)
		}
	}
}

// mcDiag is the diagonal quarter-sample positions of 8.4.2.2.1.
func mcDiag(dst []uint8, off, stride int, src []uint8, srcOff, srcStride, w, h, fx, fy int,
	maxVal int32,
) {
	dx, dy := fx>>1, fy>>1

	s2 := 2 * srcStride
	s3 := 3 * srcStride

	for j := range h {
		o := off + j*stride
		row := dst[o : o+w]

		a := srcOff + (j+dy)*srcStride
		b := srcOff + j*srcStride + dx

		for i := range w {
			k, m := a+i, b+i

			hor := clip1((tap6(int32(src[k-2]), int32(src[k-1]), int32(src[k]),
				int32(src[k+1]), int32(src[k+2]), int32(src[k+3]))+16)>>5, maxVal)

			ver := clip1((tap6(int32(src[m-s2]), int32(src[m-srcStride]), int32(src[m]),
				int32(src[m+srcStride]), int32(src[m+s2]), int32(src[m+s3]))+16)>>5, maxVal)

			row[i] = uint8((hor + ver + 1) >> 1)
		}
	}
}

// mcTapHV is the centre position of 8.4.2.2.1.
func mcTapHV(dst []uint8, off, stride int, src []uint8, srcOff, srcStride, w, h, fx, fy int,
	maxVal int32,
) {
	var inter [21 * 16]int32

	for j := range h + 5 {
		o := j * w
		row := inter[o : o+w]
		s := srcOff + (j-2)*srcStride

		for i := range w {
			k := s + i

			row[i] = tap6(int32(src[k-2]), int32(src[k-1]), int32(src[k]),
				int32(src[k+1]), int32(src[k+2]), int32(src[k+3]))
		}
	}

	s2 := 2 * srcStride
	s3 := 3 * srcStride

	var mid [16]int32

	for j := range h {
		p := j * w

		for i := range w {
			k := p + i

			mid[i] = clip1((tap6(inter[k], inter[k+w], inter[k+2*w], inter[k+3*w],
				inter[k+4*w], inter[k+5*w])+512)>>10, maxVal)
		}

		o := off + j*stride
		row := dst[o : o+w]

		switch {
		case fx == 2 && fy == 2:
			for i := range w {
				row[i] = uint8(mid[i])
			}
		case fx == 2:
			q := (j + 2 + (fy >> 1)) * w

			for i := range w {
				hor := clip1((inter[q+i]+16)>>5, maxVal)
				row[i] = uint8((hor + mid[i] + 1) >> 1)
			}
		default:
			b := srcOff + j*srcStride + (fx >> 1)

			for i := range w {
				m := b + i

				ver := clip1((tap6(int32(src[m-s2]), int32(src[m-srcStride]), int32(src[m]),
					int32(src[m+srcStride]), int32(src[m+s2]), int32(src[m+s3]))+16)>>5, maxVal)

				row[i] = uint8((ver + mid[i] + 1) >> 1)
			}
		}
	}
}

func mcTapHWide(dst []uint16, off, stride int, src []uint16, srcOff, srcStride, w, h, avg int, maxVal int32) {
	for j := range h {
		for i := range w {
			k := srcOff + j*srcStride + i
			v := clip1((tap6(int32(src[k-2]), int32(src[k-1]), int32(src[k]), int32(src[k+1]), int32(src[k+2]), int32(src[k+3]))+16)>>5, maxVal)
			if avg >= 0 {
				v = (v + int32(src[k+avg]) + 1) >> 1
			}
			dst[off+j*stride+i] = uint16(v)
		}
	}
}

func mcTapVWide(dst []uint16, off, stride int, src []uint16, srcOff, srcStride, w, h, avg int, maxVal int32) {
	for j := range h {
		for i := range w {
			k := srcOff + j*srcStride + i
			v := clip1((tap6(int32(src[k-2*srcStride]), int32(src[k-srcStride]), int32(src[k]), int32(src[k+srcStride]), int32(src[k+2*srcStride]), int32(src[k+3*srcStride]))+16)>>5, maxVal)
			if avg >= 0 {
				v = (v + int32(src[k+avg*srcStride]) + 1) >> 1
			}
			dst[off+j*stride+i] = uint16(v)
		}
	}
}

func mcDiagWide(dst []uint16, off, stride int, src []uint16, srcOff, srcStride, w, h, fx, fy int, maxVal int32) {
	dx, dy := fx>>1, fy>>1
	for j := range h {
		for i := range w {
			k := srcOff + (j+dy)*srcStride + i
			m := srcOff + j*srcStride + dx + i
			h := clip1((tap6(int32(src[k-2]), int32(src[k-1]), int32(src[k]), int32(src[k+1]), int32(src[k+2]), int32(src[k+3]))+16)>>5, maxVal)
			v := clip1((tap6(int32(src[m-2*srcStride]), int32(src[m-srcStride]), int32(src[m]), int32(src[m+srcStride]), int32(src[m+2*srcStride]), int32(src[m+3*srcStride]))+16)>>5, maxVal)
			dst[off+j*stride+i] = uint16((h + v + 1) >> 1)
		}
	}
}

func mcTapHVWide(dst []uint16, off, stride int, src []uint16, srcOff, srcStride, w, h, fx, fy int, maxVal int32) {
	var inter [21 * 16]int32
	for j := range h + 5 {
		for i := range w {
			k := srcOff + (j-2)*srcStride + i
			inter[j*w+i] = tap6(int32(src[k-2]), int32(src[k-1]), int32(src[k]), int32(src[k+1]), int32(src[k+2]), int32(src[k+3]))
		}
	}
	for j := range h {
		for i := range w {
			k := j*w + i
			mid := clip1((tap6(inter[k], inter[k+w], inter[k+2*w], inter[k+3*w], inter[k+4*w], inter[k+5*w])+512)>>10, maxVal)
			v := mid
			if fx == 2 && fy != 2 {
				v = (clip1((inter[(j+2+(fy>>1))*w+i]+16)>>5, maxVal) + mid + 1) >> 1
			} else if fx != 2 {
				m := srcOff + j*srcStride + (fx >> 1) + i
				ver := clip1((tap6(int32(src[m-2*srcStride]), int32(src[m-srcStride]), int32(src[m]), int32(src[m+srcStride]), int32(src[m+2*srcStride]), int32(src[m+3*srcStride]))+16)>>5, maxVal)
				v = (ver + mid + 1) >> 1
			}
			dst[off+j*stride+i] = uint16(v)
		}
	}
}

// mcPart is everything 8.4.2.2 needs about the source. It is passed by pointer
// because the argument list otherwise runs past the registers Go has for it,
// and these are the two most called functions in the decoder.
type mcPart struct {
	src        []uint8
	refStride  int
	picW, picH int
	x, y       int
	fx, fy     int
	w, h       int
}

type mcPart16 struct {
	src        []uint16
	refStride  int
	picW, picH int
	x, y       int
	fx, fy     int
	w, h       int
}

// predChroma is 8.4.2.2.2.
func predChroma(sc *mcScratch, dst []uint8, off, stride int, p *mcPart) {
	ref, refStride, picW, picH := p.src, p.refStride, p.picW, p.picH
	x, y, fx, fy, w, h := p.x, p.y, p.fx, p.fy, p.w, p.h

	var rx, ry int

	if fx != 0 {
		rx = 1
	}

	if fy != 0 {
		ry = 1
	}

	src, srcOff, srcStride := ref, y*refStride+x, refStride

	if !mcInterior(x, y, w+rx, h+ry, picW, picH) {
		bw := w + rx

		emulate(sc.cpad[:], bw, ref, refStride, picW, picH, x, y, bw, h+ry)

		src, srcOff, srcStride = sc.cpad[:], 0, bw
	}

	switch {
	case fx == 0 && fy == 0:
		if mcCopy8Asm != nil {
			mcCopy8Asm(&dst[off], stride, &src[srcOff], srcStride, w, h)

			return
		}

		mcCopy(dst, off, stride, src, srcOff, srcStride, w, h)
	case fy == 0:
		if mcLinearAsm != nil {
			mcLinearAsm(&dst[off], stride, &src[srcOff], srcStride, 1, w, h, fx)

			return
		}

		mcLinear(dst, off, stride, src, srcOff, srcStride, 1, w, h, fx)
	case fx == 0:
		if mcLinearAsm != nil {
			mcLinearAsm(&dst[off], stride, &src[srcOff], srcStride, srcStride, w, h, fy)

			return
		}

		mcLinear(dst, off, stride, src, srcOff, srcStride, srcStride, w, h, fy)
	default:
		if mcChromaAsm != nil {
			mcChromaAsm(&dst[off], stride, &src[srcOff], srcStride, w, h, fx, fy)

			return
		}

		mcChroma(dst, off, stride, src, srcOff, srcStride, w, h, fx, fy)
	}
}

func predChromaWide(sc *mcScratch, dst []uint16, off, stride int, p *mcPart16) {
	ref, refStride, picW, picH := p.src, p.refStride, p.picW, p.picH
	x, y, fx, fy, w, h := p.x, p.y, p.fx, p.fy, p.w, p.h
	rx, ry := 0, 0
	if fx != 0 {
		rx = 1
	}
	if fy != 0 {
		ry = 1
	}
	src, srcOff, srcStride := ref, y*refStride+x, refStride
	if !mcInterior(x, y, w+rx, h+ry, picW, picH) {
		bw := w + rx
		emulate(sc.cpad16[:], bw, ref, refStride, picW, picH, x, y, bw, h+ry)
		src, srcOff, srcStride = sc.cpad16[:], 0, bw
	}
	switch {
	case fx == 0 && fy == 0:
		if mcCopy16Asm != nil {
			mcCopy16Asm(&dst[off], stride, &src[srcOff], srcStride, w, h)

			return
		}

		mcCopy(dst, off, stride, src, srcOff, srcStride, w, h)
	case fy == 0:
		if mcLinear16Asm != nil {
			mcLinear16Asm(&dst[off], stride, &src[srcOff], srcStride, 1, w, h, fx)

			return
		}

		mcLinearWide(dst, off, stride, src, srcOff, srcStride, 1, w, h, fx)
	case fx == 0:
		if mcLinear16Asm != nil {
			mcLinear16Asm(&dst[off], stride, &src[srcOff], srcStride, srcStride, w, h, fy)

			return
		}

		mcLinearWide(dst, off, stride, src, srcOff, srcStride, srcStride, w, h, fy)
	default:
		if mcChroma16Asm != nil {
			mcChroma16Asm(&dst[off], stride, &src[srcOff], srcStride, w, h, fx, fy)

			return
		}

		mcChromaWide(dst, off, stride, src, srcOff, srcStride, w, h, fx, fy)
	}
}

// mcLinear is 8.4.2.2.2 where one fraction is zero, step selecting the axis.
func mcLinear(dst []uint8, off, stride int, src []uint8, srcOff, srcStride, step, w, h, f int) {
	a0, a1 := int32(8-f), int32(f)

	for j := range h {
		o := off + j*stride
		row := dst[o : o+w]
		s := srcOff + j*srcStride

		for i := range w {
			row[i] = uint8((a0*int32(src[s+i]) + a1*int32(src[s+i+step]) + 4) >> 3)
		}
	}
}

func mcChroma(dst []uint8, off, stride int, src []uint8, srcOff, srcStride, w, h, fx, fy int) {
	a0 := int32((8 - fx) * (8 - fy))
	a1 := int32(fx * (8 - fy))
	a2 := int32((8 - fx) * fy)
	a3 := int32(fx * fy)

	for j := range h {
		o := off + j*stride
		row := dst[o : o+w]

		s0 := srcOff + j*srcStride
		s1 := s0 + srcStride

		for i := range w {
			row[i] = uint8((a0*int32(src[s0+i]) + a1*int32(src[s0+i+1]) +
				a2*int32(src[s1+i]) + a3*int32(src[s1+i+1]) + 32) >> 6)
		}
	}
}

func mcLinearWide(dst []uint16, off, stride int, src []uint16, srcOff, srcStride, step, w, h, f int) {
	for j := range h {
		for i := range w {
			k := srcOff + j*srcStride + i
			dst[off+j*stride+i] = uint16(((8-f)*int(src[k]) + f*int(src[k+step]) + 4) >> 3)
		}
	}
}

func mcChromaWide(dst []uint16, off, stride int, src []uint16, srcOff, srcStride, w, h, fx, fy int) {
	a0, a1, a2, a3 := (8-fx)*(8-fy), fx*(8-fy), (8-fx)*fy, fx*fy
	for j := range h {
		for i := range w {
			k := srcOff + j*srcStride + i
			dst[off+j*stride+i] = uint16((a0*int(src[k]) + a1*int(src[k+1]) + a2*int(src[k+srcStride]) + a3*int(src[k+srcStride+1]) + 32) >> 6)
		}
	}
}

// applyWeight is the explicit weighted sample prediction of 8.4.2.3.2.
func applyWeight[P pixel](dst []P, off, stride int, src []P, w, h int,
	weight, offset int32, denom uint32, maxVal int32,
) {
	for j := range h {
		o := off + j*stride
		row := dst[o : o+w]
		in := src[j*w : j*w+w]

		for i := range row {
			v := int32(in[i]) * weight

			if denom >= 1 {
				v = (v + 1<<(denom-1)) >> denom
			}

			row[i] = P(clip1(v+offset, maxVal))
		}
	}
}

// combineAvg is combine where the weights are equal and the offsets zero.
func combineAvg(dst []uint8, off, stride int, a, b []uint8, w, h int) {
	for j := range h {
		o := off + j*stride
		row := dst[o : o+w]

		ra := a[j*w : j*w+w]
		rb := b[j*w : j*w+w]

		for i := range row {
			row[i] = uint8((int32(ra[i]) + int32(rb[i]) + 1) >> 1)
		}
	}
}

func combineAvgWide(dst []uint16, stride int, a, b *[256]uint16, w, h int) {
	if combineAvg16Asm != nil {
		combineAvg16Asm(&dst[0], stride, &a[0], &b[0], w, h)

		return
	}

	for j := range h {
		row := dst[j*stride : j*stride+w]
		ra := a[j*w : j*w+w]
		rb := b[j*w : j*w+w]

		for i := range row {
			row[i] = uint16((uint32(ra[i]) + uint32(rb[i]) + 1) >> 1)
		}
	}
}

// biWeight is the weighting 8.4.2.3 gives a bi-predicted partition.
type biWeight struct {
	w0, w1, o0, o1 int32
	logWD          uint32
	maxVal         int32
}

// combine is the bi-prediction of 8.4.2.3, over two packed predictions.
func combine(dst []uint8, stride int, a, b *[256]uint8, w, h int, wt *biWeight) {
	round := int32(1) << wt.logWD
	offset := (wt.o0 + wt.o1 + 1) >> 1

	shift := wt.logWD + 1

	if wt.w0 == 1<<wt.logWD && wt.w1 == wt.w0 && offset == 0 {
		if combineAvgAsm != nil {
			combineAvgAsm(&dst[0], stride, &a[0], &b[0], w, h)

			return
		}

		combineAvg(dst, 0, stride, a[:], b[:], w, h)

		return
	}

	if wt.maxVal == 255 && combineWeight(&dst[0], stride, &a[0], &b[0], w, h, wt) {
		return
	}

	for j := range h {
		o := j * stride
		row := dst[o : o+w]

		ra := a[j*w : j*w+w]
		rb := b[j*w : j*w+w]

		for i := range row {
			v := (int32(ra[i])*wt.w0 + int32(rb[i])*wt.w1 + round) >> shift
			row[i] = uint8(clip1(v+offset, wt.maxVal))
		}
	}
}

func combineWide(dst []uint16, stride int, a, b *[256]uint16, w, h int, wt *biWeight) {
	round := int32(1) << wt.logWD
	offset := (wt.o0 + wt.o1 + 1) >> 1
	shift := wt.logWD + 1

	if wt.w0 == round && wt.w1 == round && offset == 0 {
		combineAvgWide(dst, stride, a, b, w, h)

		return
	}

	if combineWeight16(&dst[0], stride, &a[0], &b[0], w, h, wt) {
		return
	}

	for j := range h {
		for i := range w {
			v := (int32(a[j*w+i])*wt.w0 + int32(b[j*w+i])*wt.w1 + round) >> shift
			dst[j*stride+i] = uint16(clip1(v+offset, wt.maxVal))
		}
	}
}
