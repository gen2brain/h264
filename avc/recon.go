package avc

// mbLayout is where a macroblock's samples sit.
type mbLayout struct {
	pic  *Picture
	x, y int
}

func (d *Decoder) startMB(addr int32) {
	d.lay = d.layout(addr)

	d.mbParity = 0
	if d.mbaff {
		d.mbParity = int(addr % 2)
	}
}

func (d *Decoder) layout(addr int32) mbLayout {
	w := d.mbWidth

	if !d.mbaff {
		return mbLayout{pic: d.cur, x: int(addr%w) * 16, y: int(addr/w) * 16}
	}

	pair := addr / 2
	col, row := int(pair%w), int(pair/w)
	parity := int(addr % 2)

	if d.mbs[addr].field {
		return mbLayout{pic: d.cur.field(parity), x: col * 16, y: row * 16}
	}

	return mbLayout{pic: d.cur, x: col * 16, y: row*32 + parity*16}
}

// intraAvailable is the sample availability of 8.3.1.2.
func (d *Decoder) intraAvailable(n *neighbors, xN, yN, curBlk, maxW, maxH int) bool {
	a, xW, yW := d.loc(n, xN, yN, maxW, maxH)

	switch a {
	case mbUnavailable:
		return false
	case curMb:
		return int(blk4x4Idx[yW*4/maxH][xW*4/maxW]) < curBlk
	}

	return !d.constrainedIntra || d.mbs[a].intra
}

func (d *Decoder) mbIntraAvailable(a int32) bool {
	return a != mbUnavailable && (!d.constrainedIntra || d.mbs[a].intra)
}

func (d *Decoder) lumaAt(n *neighbors, xN, yN int) int32 {
	a, xW, yW := d.loc(n, xN, yN, 16, 16)
	if a == curMb {
		a = n.addr
	}

	l := d.layout(a)

	return int32(l.pic.Y[(l.y+yW)*l.pic.StrideY+l.x+xW])
}

func (d *Decoder) chromaAt(n *neighbors, xN, yN, comp, w, h int) int32 {
	a, xW, yW := d.loc(n, xN, yN, w, h)
	if a == curMb {
		a = n.addr
	}

	l := d.layout(a)

	plane := l.pic.Cb
	if comp == 1 {
		plane = l.pic.Cr
	}

	return int32(plane[(l.y/2+yW)*l.pic.StrideC+l.x/2+xW])
}

func (d *Decoder) lumaRefs4x4(n *neighbors, bx, by, blk, size int) refSamples {
	var r refSamples

	r.haveLeft = d.intraAvailable(n, bx-1, by, blk, 16, 16)
	r.haveTop = d.intraAvailable(n, bx, by-1, blk, 16, 16)
	r.haveCorner = d.intraAvailable(n, bx-1, by-1, blk, 16, 16)

	if r.haveTop {
		for i := range size {
			r.top[i] = d.lumaAt(n, bx+i, by-1)
		}

		got := size

		for i := range size {
			if d.intraAvailable(n, bx+size+i, by-1, blk, 16, 16) {
				r.top[size+i] = d.lumaAt(n, bx+size+i, by-1)
				got++
			} else {
				r.top[size+i] = r.top[size-1]
			}
		}

		r.haveTopRt = got > size
	}

	if r.haveLeft {
		for i := range size {
			r.left[i] = d.lumaAt(n, bx-1, by+i)
		}
	}

	if r.haveCorner {
		r.corner = d.lumaAt(n, bx-1, by-1)
	}

	return r
}

func (d *Decoder) reconstruct(n *neighbors, addr int32, mb *mbInfo, res *mbResidual) {
	lay := d.lay
	px, py := lay.x, lay.y

	qpY := int32(mb.qpY)

	switch mb.typ {
	case mbTypePCM:
		return
	case mbTypeI16x16:
		d.reconI16x16(n, lay, mb, res, qpY)
	case mbTypeI8x8:
		d.reconI8x8(n, lay, mb, res, qpY)
	case mbTypeI4x4:
		d.reconI4x4(n, lay, mb, res, qpY)
	default:
		d.reconInter(addr, mb, res, px, py, qpY)
		d.reconChromaResidual(addr, mb, res, px, py, qpY)

		return
	}

	d.reconChroma(n, lay, mb, res, qpY)
}

func (d *Decoder) reconI4x4(n *neighbors, lay mbLayout, mb *mbInfo, res *mbResidual, qpY int32) {
	p := lay.pic
	scale := &d.scale.l4[0][qpY%6]

	for blk := range 16 {
		bx, by := int(blk4x4X[blk]), int(blk4x4Y[blk])
		x, y := lay.x+bx, lay.y+by

		r := d.lumaRefs4x4(n, bx, by, blk, 4)

		off := y*p.StrideY + x
		predIntra4x4(p.Y, off, p.StrideY, int(mb.i4Modes[blk]), &r, 255)

		if mb.cbpLuma&(1<<(blk/4)) == 0 {
			continue
		}

		b := res.luma[blk]

		dequant4x4(&b, scale, qpY)
		idct4x4(&b)
		addResidual4x4(p.Y, off, p.StrideY, &b, 255)
	}
}

func (d *Decoder) reconI8x8(n *neighbors, lay mbLayout, mb *mbInfo, res *mbResidual, qpY int32) {
	p := lay.pic
	scale := &d.scale.l8[0][qpY%6]

	for blk8 := range 4 {
		bx, by := int(blk8x8X[blk8]), int(blk8x8Y[blk8])
		x, y := lay.x+bx, lay.y+by

		r := d.lumaRefs8x8(n, bx, by, blk8)

		off := y*p.StrideY + x
		predIntra8x8(p.Y, off, p.StrideY, int(mb.i4Modes[blk8*4]), &r, 255)

		if mb.cbpLuma&(1<<blk8) == 0 {
			continue
		}

		b := res.luma8x8[blk8]

		dequant8x8(&b, scale, qpY)
		idct8x8(&b)
		addResidual8x8(p.Y, off, p.StrideY, &b, 255)
	}
}

func (d *Decoder) lumaRefs8x8(n *neighbors, bx, by, blk8 int) refSamples {
	var r refSamples

	first := blk8 * 4

	r.haveLeft = d.intraAvailable(n, bx-1, by, first, 16, 16)
	r.haveTop = d.intraAvailable(n, bx, by-1, first, 16, 16)
	r.haveCorner = d.intraAvailable(n, bx-1, by-1, first, 16, 16)

	if r.haveTop {
		for i := range 8 {
			r.top[i] = d.lumaAt(n, bx+i, by-1)
		}

		for i := range 8 {
			if d.intraAvailable(n, bx+8+i, by-1, first, 16, 16) {
				r.top[8+i] = d.lumaAt(n, bx+8+i, by-1)
			} else {
				r.top[8+i] = r.top[7]
			}
		}
	}

	if r.haveLeft {
		for i := range 8 {
			r.left[i] = d.lumaAt(n, bx-1, by+i)
		}
	}

	if r.haveCorner {
		r.corner = d.lumaAt(n, bx-1, by-1)
	}

	return r
}

func (d *Decoder) reconI16x16(n *neighbors, lay mbLayout, mb *mbInfo, res *mbResidual, qpY int32) {
	p := lay.pic
	px, py := lay.x, lay.y

	var r refSamples

	r.haveLeft = d.mbIntraAvailable(n.a)
	r.haveTop = d.mbIntraAvailable(n.b)
	r.haveCorner = d.mbIntraAvailable(n.d)

	if r.haveTop {
		for i := range 16 {
			r.top[i] = d.lumaAt(n, i, -1)
		}
	}

	if r.haveLeft {
		for i := range 16 {
			r.left[i] = d.lumaAt(n, -1, i)
		}
	}

	if r.haveCorner {
		r.corner = d.lumaAt(n, -1, -1)
	}

	off := py*p.StrideY + px
	predIntra16x16(p.Y, off, p.StrideY, int(mb.i16Mode), &r, 255)

	dc := res.lumaDC

	hadamard4x4(&dc)
	dequantLumaDC(&dc, d.scale.l4[0][qpY%6][0], qpY)

	scale := &d.scale.l4[0][qpY%6]

	for blk := range 16 {
		b := res.luma[blk]

		if mb.cbpLuma != 0 {
			dequant4x4AC(&b, scale, qpY)
		}

		b[0] = dc[int(blk4x4Y[blk])/4*4+int(blk4x4X[blk])/4]

		idct4x4(&b)

		x := px + int(blk4x4X[blk])
		y := py + int(blk4x4Y[blk])

		addResidual4x4(p.Y, y*p.StrideY+x, p.StrideY, &b, 255)
	}
}

func (d *Decoder) reconChroma(n *neighbors, lay mbLayout, mb *mbInfo, res *mbResidual, qpY int32) {
	p := lay.pic

	if p.WidthC == 0 {
		return
	}

	w, h := 8, 8
	cx, cy := lay.x/2, lay.y/2

	pps := d.activePPS

	for comp := range 2 {
		plane := p.Cb
		offset := pps.ChromaQpIndexOffset

		if comp == 1 {
			plane = p.Cr
			offset = pps.SecondChromaQpIndexOffset
		}

		var r refSamples

		r.haveLeft = d.mbIntraAvailable(n.a)
		r.haveTop = d.mbIntraAvailable(n.b)
		r.haveCorner = d.mbIntraAvailable(n.d)

		if r.haveTop {
			for i := range w {
				r.top[i] = d.chromaAt(n, i, -1, comp, w, h)
			}
		}

		if r.haveLeft {
			for i := range h {
				r.left[i] = d.chromaAt(n, -1, i, comp, w, h)
			}
		}

		if r.haveCorner {
			r.corner = d.chromaAt(n, -1, -1, comp, w, h)
		}

		predIntraChroma(plane, cy*p.StrideC+cx, p.StrideC, int(mb.chromaMode), &r,
			w, h, 1, 255)

		if mb.cbpChroma == 0 {
			continue
		}

		qpC := chromaQP(qpY, offset)
		scale := &d.scale.l4[1+comp][qpC%6]

		dc := res.chromaDC[comp][:4]

		hadamard2x2(dc)
		dequantChromaDC(dc, d.scale.l4[1+comp][qpC%6][0], qpC)

		for blk := range 4 {
			b := res.chroma[comp][blk]

			if mb.cbpChroma == 2 {
				dequant4x4AC(&b, scale, qpC)
			}

			b[0] = dc[blk]

			idct4x4(&b)

			x := cx + blk%2*4
			y := cy + blk/2*4

			addResidual4x4(plane, y*p.StrideC+x, p.StrideC, &b, 255)
		}
	}
}

func dequant4x4AC(block *[16]int32, scale *[16]int32, qp int32) {
	per := qp / 6

	if per >= 4 {
		sh := uint32(per - 4)

		for i := 1; i < 16; i++ {
			block[i] = block[i] * scale[i] << sh
		}

		return
	}

	sh := uint32(4 - per)
	round := int32(1) << (3 - per)

	for i := 1; i < 16; i++ {
		block[i] = (block[i]*scale[i] + round) >> sh
	}
}

func addResidual4x4[P pixel](dst []P, off, stride int, b *[16]int32, maxVal int32) {
	for y := range 4 {
		row := dst[off+y*stride:]

		for x := range 4 {
			row[x] = P(clip1(int32(row[x])+b[y*4+x], maxVal))
		}
	}
}

func addResidual8x8[P pixel](dst []P, off, stride int, b *[64]int32, maxVal int32) {
	for y := range 8 {
		row := dst[off+y*stride:]

		for x := range 8 {
			row[x] = P(clip1(int32(row[x])+b[y*8+x], maxVal))
		}
	}
}

func (d *Decoder) predictLuma(dst *[16 * 16]int32, addr int32, x, y, w, h int, mv [2]int16, refIdx int8, list int) {
	ref := d.refPicture(list, refIdx)
	if ref == nil {
		return
	}

	px := d.lay.x + x
	py := d.lay.y + y

	predLuma(dst[:], w, ref.Y, ref.StrideY, ref.Width, ref.Height,
		px+int(mv[0]>>2), py+int(mv[1]>>2), int(mv[0]&3), int(mv[1]&3), w, h)
}

func (d *Decoder) predictChroma(dst *[16 * 16]int32, addr int32, x, y, w, h int, mv [2]int16, refIdx int8, list, comp int) {
	ref := d.refPicture(list, refIdx)
	if ref == nil {
		return
	}

	px := d.lay.x + x
	py := d.lay.y + y

	src := ref.Cb
	if comp == 1 {
		src = ref.Cr
	}

	mvy := mv[1] + d.chromaFieldOffset(list, refIdx)

	predChroma(dst[:], w/2, src, ref.StrideC, ref.WidthC, ref.HeightC,
		px/2+int(mv[0]>>3), py/2+int(mvy>>3), int(mv[0]&7), int(mvy&7), w/2, h/2)
}

// chromaFieldOffset is 8.4.1.4.
func (d *Decoder) chromaFieldOffset(list int, idx int8) int16 {
	parity := d.bottom

	switch {
	case d.mbaff && d.curField:
		parity = d.mbParity
	case !d.fieldPic:
		return 0
	}

	r := d.refEntry(list, idx)
	if r.pic == nil || r.parity == parFrame || r.parity == parity {
		return 0
	}

	if parity == parBot {
		return 2
	}

	return -2
}

func (d *Decoder) motionCompensate(addr int32, x, y, w, h int, mv [2]int16, refIdx int8, list int, accumulate bool) {
	ref := d.refPicture(list, refIdx)
	if ref == nil {
		return
	}

	cur := d.lay.pic

	px := d.lay.x + x
	py := d.lay.y + y

	var tmp [16 * 16]int32

	d.predictLuma(&tmp, addr, x, y, w, h, mv, refIdx, list)

	weights := d.weightsFor(list)

	if weights != nil && int(refIdx) < len(weights) {
		wt := &weights[refIdx]
		applyWeight(tmp[:], w, w, h, wt.lumaWeight, wt.lumaOffset, d.lumaDenom)
	}

	writeBlock(cur.Y, py*cur.StrideY+px, cur.StrideY, tmp[:], w, w, h, 255)

	if cur.WidthC == 0 {
		return
	}

	cw, ch := w/2, h/2
	cxp, cyp := px/2, py/2

	for comp := range 2 {
		d.predictChroma(&tmp, addr, x, y, w, h, mv, refIdx, list, comp)

		if weights != nil && int(refIdx) < len(weights) {
			wt := &weights[refIdx]
			applyWeight(tmp[:], cw, cw, ch, wt.chromaWeight[comp], wt.chromaOffset[comp], d.chromaDenom)
		}

		dst := cur.Cb
		if comp == 1 {
			dst = cur.Cr
		}

		writeBlock(dst, cyp*cur.StrideC+cxp, cur.StrideC, tmp[:], cw, cw, ch, 255)
	}
}

func (d *Decoder) weightsFor(list int) []predWeight {
	if !d.weighted {
		return nil
	}

	if list == 1 {
		return d.weightL1
	}

	return d.weightL0
}

func (d *Decoder) reconInter(addr int32, mb *mbInfo, res *mbResidual, px, py int, qpY int32) {
	p := d.lay.pic
	scale := &d.scale.l4[3][qpY%6]
	scale8 := &d.scale.l8[1][qpY%6]

	for blk8 := range 4 {
		if mb.cbpLuma&(1<<blk8) == 0 {
			continue
		}

		if mb.trans8x8 {
			b := res.luma8x8[blk8]

			dequant8x8(&b, scale8, qpY)
			idct8x8(&b)

			x := px + int(blk8x8X[blk8])
			y := py + int(blk8x8Y[blk8])

			addResidual8x8(p.Y, y*p.StrideY+x, p.StrideY, &b, 255)

			continue
		}

		for k := range 4 {
			blk := blk8*4 + k

			b := res.luma[blk]

			dequant4x4(&b, scale, qpY)
			idct4x4(&b)

			x := px + int(blk4x4X[blk])
			y := py + int(blk4x4Y[blk])

			addResidual4x4(p.Y, y*p.StrideY+x, p.StrideY, &b, 255)
		}
	}
}

func (d *Decoder) reconChromaResidual(addr int32, mb *mbInfo, res *mbResidual, px, py int, qpY int32) {
	p := d.lay.pic

	if p.WidthC == 0 || mb.cbpChroma == 0 {
		return
	}

	cx, cy := px/2, py/2
	pps := d.activePPS

	for comp := range 2 {
		plane := p.Cb
		offset := pps.ChromaQpIndexOffset

		if comp == 1 {
			plane = p.Cr
			offset = pps.SecondChromaQpIndexOffset
		}

		qpC := chromaQP(qpY, offset)
		scale := &d.scale.l4[4+comp][qpC%6]

		dc := res.chromaDC[comp][:4]

		hadamard2x2(dc)
		dequantChromaDC(dc, d.scale.l4[4+comp][qpC%6][0], qpC)

		for blk := range 4 {
			b := res.chroma[comp][blk]

			if mb.cbpChroma == 2 {
				dequant4x4AC(&b, scale, qpC)
			}

			b[0] = dc[blk]

			idct4x4(&b)

			addResidual4x4(plane, (cy+blk/2*4)*p.StrideC+cx+blk%2*4, p.StrideC, &b, 255)
		}
	}
}

// applyWeight is the explicit weighted sample prediction of 8.4.2.3.2.
func applyWeight(b []int32, stride, w, h int, weight, offset int32, denom uint32) {
	for j := range h {
		row := b[j*stride:]

		for i := range w {
			if denom >= 1 {
				row[i] = (row[i]*weight + 1<<(denom-1)) >> denom
			} else {
				row[i] = row[i] * weight
			}

			row[i] += offset
		}
	}
}
