package avc

// mbPoint is a macroblock's column and row, tabulated for the whole picture so
// that addressing one costs no division.
type mbPoint struct {
	col, row int32
}

// mbLayout is where a macroblock's samples sit.
type mbLayout struct {
	pic  *Picture
	x, y int
}

func (d *Decoder) startMB(addr int32) {
	d.mbStarted = addr
	d.lay = d.layout(addr)
	if d.mbaff {
		d.curFrame.colField[addr] = d.mbs[addr].field
	}

	d.mbParity = 0

	if d.mbaff {
		d.mbParity = int(addr % 2)

		p := d.mbPos[addr/2]
		d.mbCol, d.mbRow = p.col, 2*p.row+addr%2

		return
	}

	d.mbCol, d.mbRow = d.mbPos[addr].col, d.mbPos[addr].row
}

func (d *Decoder) layout(addr int32) mbLayout {
	return d.layoutField(addr, d.mbs[addr].field)
}

func (d *Decoder) layoutField(addr int32, field bool) mbLayout {
	if !d.mbaff {
		p := d.mbPos[addr]

		return mbLayout{pic: d.cur, x: int(p.col) * 16, y: int(p.row) * 16}
	}

	pair := addr / 2
	col, row := int(d.mbPos[pair].col), int(d.mbPos[pair].row)
	parity := int(addr % 2)

	if field {
		return mbLayout{pic: d.cur.field(parity), x: col * 16, y: row * 16}
	}

	return mbLayout{pic: d.cur, x: col * 16, y: row*32 + parity*16}
}

// chromaOrigin is the macroblock's top-left chroma sample.
func (d *Decoder) chromaOrigin(l mbLayout) (int, int) {
	return l.x >> d.subWShift, l.y >> d.subHShift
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

func (d *Decoder) lumaIntraAvailable(n *neighbors, xN, yN, curBlk int) bool {
	a, xW, yW := d.loc(n, xN, yN, 16, 16)

	switch a {
	case mbUnavailable:
		return false
	case curMb:
		return int(blk4x4Idx[yW>>2][xW>>2]) < curBlk
	}

	return !d.constrainedIntra || d.mbs[a].intra
}

func (d *Decoder) mbIntraAvailable(a int32) bool {
	return a != mbUnavailable && (!d.constrainedIntra || d.mbs[a].intra)
}

// leftIntra is the availability of 8.3.1.2 for the left column, one bit per
// row of h. constrained_intra_pred can leave a macroblock pair with one intra
// macroblock and one inter, and Table 6-4 then draws the rows of the left
// column from both of them.
func (d *Decoder) leftIntra(n *neighbors, h int) uint32 {
	full := uint32(1)<<h - 1

	if !d.mbaff || n.field == d.pairField(n.pa) {
		if d.mbIntraAvailable(n.a) {
			return full
		}

		return 0
	}

	if n.pa == mbUnavailable {
		return 0
	}

	var avail [2]bool

	for k := range avail {
		mb := d.availableIn(n, n.addr, n.pa+int32(k))
		avail[k] = mb != mbUnavailable && d.mbIntraAvailable(mb)
	}

	switch {
	case avail[0] && avail[1]:
		return full
	case !avail[0] && !avail[1]:
		return 0
	}

	// A frame macroblock takes alternate rows from the pair beside it, a
	// field macroblock one half of it.
	var bits uint32

	for y := range h {
		k := y & 1
		if n.field {
			k = y / (h / 2)
		}

		if avail[k] {
			bits |= 1 << y
		}
	}

	return bits
}

func (d *Decoder) lumaAt(n *neighbors, xN, yN int) int32 {
	a, xW, yW := d.loc(n, xN, yN, 16, 16)
	if a == curMb {
		a = n.addr
	}

	l := d.layout(a)

	off := (l.y+yW)*l.pic.StrideY + l.x + xW
	if l.pic.Y16 != nil {
		return int32(l.pic.Y16[off])
	}

	return int32(l.pic.Y[off])
}

func (d *Decoder) chromaAt(n *neighbors, xN, yN, comp, w, h int) int32 {
	a, xW, yW := d.loc(n, xN, yN, w, h)
	if a == curMb {
		a = n.addr
	}

	l := d.layout(a)

	cx, cy := d.chromaOrigin(l)
	off := (cy+yW)*l.pic.StrideC + cx + xW
	if l.pic.Y16 != nil {
		plane := l.pic.Cb16
		if comp == 1 {
			plane = l.pic.Cr16
		}

		return int32(plane[off])
	}

	plane := l.pic.Cb
	if comp == 1 {
		plane = l.pic.Cr
	}

	return int32(plane[off])
}

func (d *Decoder) lumaRun(n *neighbors, xN, yN, count int, vertical bool, out []int32) {
	if vertical && d.mbaff && xN < 0 && d.pairField(n.pa) != n.field {
		for i := range count {
			out[i] = d.lumaAt(n, xN, yN+i)
		}

		return
	}

	a, xW, yW := d.loc(n, xN, yN, 16, 16)
	if a == curMb {
		a = n.addr
	}

	l := d.layout(a)
	p := l.pic

	off := (l.y+yW)*p.StrideY + l.x + xW

	step := 1
	if vertical {
		step = p.StrideY
	}

	for i := range count {
		if p.Y16 != nil {
			out[i] = int32(p.Y16[off])
		} else {
			out[i] = int32(p.Y[off])
		}
		off += step
	}
}

func (d *Decoder) chromaRun(n *neighbors, xN, yN, count, comp, w, h int, vertical bool, out []int32) {
	if vertical && d.mbaff && xN < 0 && d.pairField(n.pa) != n.field {
		for i := range count {
			out[i] = d.chromaAt(n, xN, yN+i, comp, w, h)
		}

		return
	}

	a, xW, yW := d.loc(n, xN, yN, w, h)
	if a == curMb {
		a = n.addr
	}

	l := d.layout(a)
	p := l.pic

	cx, cy := d.chromaOrigin(l)

	off := (cy+yW)*p.StrideC + cx + xW

	step := 1
	if vertical {
		step = p.StrideC
	}

	for i := range count {
		if p.Y16 != nil {
			plane := p.Cb16
			if comp == 1 {
				plane = p.Cr16
			}
			out[i] = int32(plane[off])
		} else {
			plane := p.Cb
			if comp == 1 {
				plane = p.Cr
			}
			out[i] = int32(plane[off])
		}
		off += step
	}
}

// lumaRefs is the reference sample derivation of 8.3.1.2 and 8.3.2.2.
func (d *Decoder) lumaRefs(n *neighbors, bx, by, blk, size int, left uint32) refSamples {
	var r refSamples

	// Every row of the block's left edge has to be available, and under
	// constrained_intra_pred an MBAFF pair can supply only some of them.
	r.haveLeft = d.lumaIntraAvailable(n, bx-1, by, blk)
	if bx == 0 {
		r.haveLeft = left>>by&(1<<size-1) == 1<<size-1
	}

	r.haveTop = d.lumaIntraAvailable(n, bx, by-1, blk)
	r.haveCorner = d.lumaIntraAvailable(n, bx-1, by-1, blk)

	if r.haveTop {
		d.lumaRun(n, bx, by-1, size, false, r.top[:])

		for i := 0; i < size; i += 4 {
			if d.lumaIntraAvailable(n, bx+size+i, by-1, blk) {
				d.lumaRun(n, bx+size+i, by-1, 4, false, r.top[size+i:])

				continue
			}

			for k := range 4 {
				r.top[size+i+k] = r.top[size-1]
			}
		}
	}

	if r.haveLeft {
		d.lumaRun(n, bx-1, by, size, true, r.left[:])
	}

	if r.haveCorner {
		r.corner = d.lumaAt(n, bx-1, by-1)
	}

	return r
}

func (d *Decoder) reconstruct(n *neighbors, addr int32, mb *mbInfo, res *mbResidual) {
	lay := d.lay
	if lay.pic.Y16 != nil {
		reconstruct(d, n, addr, lay, mb, res, lay.pic.Y16, lay.pic.Cb16, lay.pic.Cr16)
	} else {
		reconstruct(d, n, addr, lay, mb, res, lay.pic.Y, lay.pic.Cb, lay.pic.Cr)
	}
}

func reconstruct[P pixel](d *Decoder, n *neighbors, addr int32, lay mbLayout, mb *mbInfo, res *mbResidual, y, cb, cr []P) {
	if mb.typ == mbTypePCM {
		return
	}

	qpY := int32(mb.qpY)

	base, cur := d.plane, d.cur
	samples := [3][]P{y, cb, cr}

	for comp := range d.mbPlanes {
		d.plane = base + comp

		l, qp, maxVal := lay, qpY+d.bdOffsetY, d.maxY

		// 8.3.4.5 predicts Cb and Cr with the luma process.
		if comp > 0 {
			d.cur = cur.plane(comp)
			l, qp, maxVal = d.layout(addr), d.planeQP(qpY, comp), d.maxC
		}

		reconPlane(d, n, addr, l, mb, res.plane(comp), comp, qp, maxVal, samples[comp])
	}

	d.plane, d.cur = base, cur

	if d.mbPlanes > 1 {
		return
	}

	switch mb.typ {
	case mbTypeI16x16, mbTypeI8x8, mbTypeI4x4:
		reconChroma(d, n, lay, mb, res, qpY, cb, cr)
	default:
		reconChromaResidual(d, addr, mb, res, lay.x, lay.y, qpY, cb, cr)
	}
}

// planeQP is QP'C of 8.5.8 for the Cb and Cr planes of a 4:4:4 macroblock.
func (d *Decoder) planeQP(qpY int32, comp int) int32 {
	offset := d.activePPS.ChromaQpIndexOffset
	if comp == 2 {
		offset = d.activePPS.SecondChromaQpIndexOffset
	}

	return chromaQP(qpY, offset, d.bdOffsetC) + d.bdOffsetC
}

func reconPlane[P pixel](d *Decoder, n *neighbors, addr int32, lay mbLayout,
	mb *mbInfo, res *planeResidual, comp int, qp, maxVal int32, y []P,
) {
	switch mb.typ {
	case mbTypeI16x16:
		reconI16x16(d, n, lay, mb, res, qp, maxVal, y)
	case mbTypeI8x8:
		reconI8x8(d, n, lay, mb, res, qp, maxVal, y)
	case mbTypeI4x4:
		reconI4x4(d, n, lay, mb, res, qp, maxVal, y)
	default:
		reconInter(d, lay, mb, res, comp, qp, maxVal, y)
	}
}

func reconI4x4[P pixel](d *Decoder, n *neighbors, lay mbLayout, mb *mbInfo, res *planeResidual, qpY, maxVal int32, y []P) {
	p := lay.pic
	scale := &d.scale.l4[d.plane][qpY%6]
	left := d.leftIntra(n, 16)

	for blk := range 16 {
		bx, by := int(blk4x4X[blk]), int(blk4x4Y[blk])
		x, sy := lay.x+bx, lay.y+by

		r := d.lumaRefs(n, bx, by, blk, 4, left)

		off := sy*p.StrideY + x
		predIntra4x4(y, off, p.StrideY, int(mb.i4Modes[blk]), &r, maxVal)

		if mb.cbpLuma&(1<<(blk/4)) == 0 {
			continue
		}

		b := res.blk[blk]

		dequant4x4(&b, scale, qpY)
		idctAdd4x4(y, off, p.StrideY, &b, maxVal)
	}
}

func reconI8x8[P pixel](d *Decoder, n *neighbors, lay mbLayout, mb *mbInfo, res *planeResidual, qpY, maxVal int32, y []P) {
	p := lay.pic
	scale := &d.scale.l8[2*d.plane][qpY%6]
	left := d.leftIntra(n, 16)

	for blk8 := range 4 {
		bx, by := int(blk8x8X[blk8]), int(blk8x8Y[blk8])
		x, sy := lay.x+bx, lay.y+by

		r := d.lumaRefs(n, bx, by, blk8*4, 8, left)

		off := sy*p.StrideY + x
		predIntra8x8(y, off, p.StrideY, int(mb.i4Modes[blk8*4]), &r, maxVal)

		if mb.cbpLuma&(1<<blk8) == 0 {
			continue
		}

		b := res.blk8[blk8]

		dequant8x8(&b, scale, qpY)
		idct8x8(&b)
		addResidual8x8(y, off, p.StrideY, &b, maxVal)
	}
}

func reconI16x16[P pixel](d *Decoder, n *neighbors, lay mbLayout, mb *mbInfo, res *planeResidual, qpY, maxVal int32, y []P) {
	p := lay.pic
	px, py := lay.x, lay.y

	var r refSamples

	r.haveLeft = d.leftIntra(n, 16) == 1<<16-1
	r.haveTop = d.mbIntraAvailable(n.b)
	r.haveCorner = d.mbIntraAvailable(n.d)

	if r.haveTop {
		d.lumaRun(n, 0, -1, 16, false, r.top[:])
	}

	if r.haveLeft {
		d.lumaRun(n, -1, 0, 16, true, r.left[:])
	}

	if r.haveCorner {
		r.corner = d.lumaAt(n, -1, -1)
	}

	off := py*p.StrideY + px
	predIntra16x16(y, off, p.StrideY, int(mb.i16Mode), &r, maxVal)

	dc := res.dc

	hadamard4x4(&dc)
	dequantLumaDC(&dc, d.scale.l4[d.plane][qpY%6][0], qpY)

	scale := &d.scale.l4[d.plane][qpY%6]

	for blk := range 16 {
		b := res.blk[blk]

		if mb.cbpLuma != 0 {
			dequant4x4AC(&b, scale, qpY)
		}

		b[0] = dc[int(blk4x4Y[blk])/4*4+int(blk4x4X[blk])/4]

		x := px + int(blk4x4X[blk])
		sy := py + int(blk4x4Y[blk])

		idctAdd4x4(y, sy*p.StrideY+x, p.StrideY, &b, maxVal)
	}
}

// chromaDCTransform is 8.5.11, whose 4:2:2 form quantises the DC at QP'c + 3.
func (d *Decoder) chromaDCTransform(dc []int32, list int, qpC int32) {
	if d.chromaArrayType == 2 {
		qp := qpC + 3

		hadamard2x4(dc)
		dequantChromaDC(dc, d.scale.l4[list][qp%6][0], qp, 6)

		return
	}

	hadamard2x2(dc)
	dequantChromaDC(dc, d.scale.l4[list][qpC%6][0], qpC, 5)
}

func reconChroma[P pixel](d *Decoder, n *neighbors, lay mbLayout, mb *mbInfo, res *mbResidual, qpY int32, cb, cr []P) {
	p := lay.pic

	if p.WidthC == 0 {
		return
	}

	w, h := d.mbWidthC, d.mbHeightC
	cx, cy := d.chromaOrigin(lay)

	pps := d.activePPS

	for comp := range 2 {
		plane := cb
		offset := pps.ChromaQpIndexOffset

		if comp == 1 {
			plane = cr
			offset = pps.SecondChromaQpIndexOffset
		}

		var r refSamples

		// A neighbour that exists is read; whether 8.3.4 may predict from it
		// is the separate question constrained_intra_pred asks.
		if n.b != mbUnavailable {
			d.chromaRun(n, 0, -1, w, comp, w, h, false, r.top[:])
		}

		if n.a != mbUnavailable {
			d.chromaRun(n, -1, 0, h, comp, w, h, true, r.left[:])
		}

		if n.d != mbUnavailable {
			r.corner = d.chromaAt(n, -1, -1, comp, w, h)
		}

		r.haveTop = d.mbIntraAvailable(n.b)
		r.haveCorner = d.mbIntraAvailable(n.d)
		r.leftBits = d.leftIntra(n, h)
		r.haveLeft = r.leftBits == uint32(1)<<h-1

		predIntraChroma(plane, cy*p.StrideC+cx, p.StrideC, int(mb.chromaMode), &r,
			w, h, d.chromaArrayType, d.maxC)

		if mb.cbpChroma == 0 {
			continue
		}

		qpC := chromaQP(qpY, offset, d.bdOffsetC) + d.bdOffsetC
		scale := &d.scale.l4[1+comp][qpC%6]

		d.chromaDCTransform(res.chromaDC[comp][:d.chromaBlocks], 1+comp, qpC)

		dc := res.chromaDC[comp][:]

		for blk := range d.chromaBlocks {
			b := res.chroma[comp][blk]

			if mb.cbpChroma == 2 {
				dequant4x4AC(&b, scale, qpC)
			}

			b[0] = dc[blk]

			x := cx + blk%2*4
			y := cy + blk/2*4

			idctAdd4x4(plane, y*p.StrideC+x, p.StrideC, &b, d.maxC)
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

func addResidual8x8[P pixel](dst []P, off, stride int, b *[64]int32, maxVal int32) {
	for y := range 8 {
		o := off + y*stride
		row := dst[o : o+8]
		res := b[y*8 : y*8+8]

		for x := range row {
			row[x] = P(clip1(int32(row[x])+res[x], maxVal))
		}
	}
}

func (d *Decoder) predictLuma(r *refPic, dst []uint8, off, stride, x, y, w, h int, mv [2]int16) {
	ref := r.pic
	if ref == nil {
		return
	}

	sx := d.lay.x + x + int(mv[0]>>2)
	sy := d.lay.y + y + int(mv[1]>>2)

	fx, fy := int(mv[0]&3), int(mv[1]&3)

	predLuma(&d.mc, dst, off, stride, ref.Y, ref.StrideY, ref.Width, ref.Height,
		sx, sy, fx, fy, w, h, d.maxY)
}

// predictLuma444 interpolates one chroma plane of a 4:4:4 picture by 8.4.2.2.1.
func (d *Decoder) predictLuma444(r *refPic, dst []uint8, stride, x, y, w, h int, mv [2]int16, comp int) {
	ref := r.pic
	if ref == nil {
		return
	}

	src := ref.Cb
	if comp == 1 {
		src = ref.Cr
	}

	sx := d.lay.x + x + int(mv[0]>>2)
	sy := d.lay.y + y + int(mv[1]>>2)

	predLuma(&d.mc, dst, 0, stride, src, ref.StrideC, ref.WidthC, ref.HeightC,
		sx, sy, int(mv[0]&3), int(mv[1]&3), w, h, d.maxC)
}

func (d *Decoder) predictLuma444Wide(r *refPic, dst []uint16, stride, x, y, w, h int, mv [2]int16, comp int) {
	ref := r.pic
	if ref == nil {
		return
	}
	src := ref.Cb16
	if comp == 1 {
		src = ref.Cr16
	}
	sx := d.lay.x + x + int(mv[0]>>2)
	sy := d.lay.y + y + int(mv[1]>>2)
	predLumaWide(&d.mc, dst, 0, stride, src, ref.StrideC, ref.WidthC, ref.HeightC, sx, sy, int(mv[0]&3), int(mv[1]&3), w, h, d.maxC)
}

func (d *Decoder) predictLumaWide(r *refPic, dst []uint16, off, stride, x, y, w, h int, mv [2]int16) {
	ref := r.pic
	if ref == nil {
		return
	}
	sx := d.lay.x + x + int(mv[0]>>2)
	sy := d.lay.y + y + int(mv[1]>>2)
	predLumaWide(&d.mc, dst, off, stride, ref.Y16, ref.StrideY, ref.Width, ref.Height, sx, sy, int(mv[0]&3), int(mv[1]&3), w, h, d.maxY)
}

// chromaGeom fills in where a partition reads from in a chroma plane, which
// both planes share and so is derived once per partition.
func (d *Decoder) chromaGeom(p *mcPart, r *refPic, cx, cy, w, h int, mv [2]int16) {
	ref := r.pic

	mvy := mv[1]
	if d.chromaArrayType == 1 {
		mvy += d.chromaFieldOffset(r)
	}

	// 8.4.1.4 leaves the vector in luma units, so a vertically unsubsampled
	// chroma plane reads it at quarter-sample precision, not eighth.
	p.refStride, p.picW, p.picH = ref.StrideC, ref.WidthC, ref.HeightC
	p.x = cx + int(mv[0]>>3)
	p.y = cy + int(mvy>>d.mvShiftC)
	p.fx = int(mv[0] & 7)
	p.fy = int(mvy&d.mvFracC) * d.mvStepC
	p.w, p.h = w, h
}

func (d *Decoder) chromaGeomWide(p *mcPart16, r *refPic, cx, cy, w, h int, mv [2]int16) {
	ref := r.pic
	mvy := mv[1]
	if d.chromaArrayType == 1 {
		mvy += d.chromaFieldOffset(r)
	}
	p.refStride, p.picW, p.picH = ref.StrideC, ref.WidthC, ref.HeightC
	p.x, p.y = cx+int(mv[0]>>3), cy+int(mvy>>d.mvShiftC)
	p.fx, p.fy = int(mv[0]&7), int(mvy&d.mvFracC)*d.mvStepC
	p.w, p.h = w, h
}

func (d *Decoder) predictChroma(r *refPic, dst []uint8, off, stride int, p *mcPart, comp int) {
	ref := r.pic
	if ref == nil {
		return
	}

	p.src = ref.Cb
	if comp == 1 {
		p.src = ref.Cr
	}

	predChroma(&d.mc, dst, off, stride, p)
}

func (d *Decoder) predictChromaWide(r *refPic, dst []uint16, off, stride int, p *mcPart16, comp int) {
	ref := r.pic
	if ref == nil {
		return
	}
	p.src = ref.Cb16
	if comp == 1 {
		p.src = ref.Cr16
	}
	predChromaWide(&d.mc, dst, off, stride, p)
}

// chromaFieldOffset is 8.4.1.4.
func (d *Decoder) chromaFieldOffset(r *refPic) int16 {
	parity := d.bottom

	switch {
	case d.mbaff && d.curField:
		parity = d.mbParity
	case !d.fieldPic:
		return 0
	}

	if r.pic == nil || r.parity == parFrame || r.parity == parity {
		return 0
	}

	if parity == parBot {
		return 2
	}

	return -2
}

func (d *Decoder) motionCompensate(r *refPic, x, y, w, h int, mv [2]int16, refIdx int8, list int) {
	d.waitRef(r, y, h, mv[1])

	if d.lay.pic.Y16 != nil {
		d.motionCompensateWide(r, x, y, w, h, mv, refIdx, list)
		return
	}
	d.motionCompensate8(r, x, y, w, h, mv, refIdx, list)
}

func (d *Decoder) motionCompensate8(r *refPic, x, y, w, h int, mv [2]int16, refIdx int8, list int) {
	cur := d.lay.pic
	if r.pic == nil {
		d.zeroPart(x, y, w, h)

		return
	}

	px := d.lay.x + x
	py := d.lay.y + y

	var wt *predWeight

	if weights := d.weightsFor(list); weights != nil && int(refIdx) < len(weights) {
		wt = &weights[refIdx]
	}

	if mcCopy8Asm != nil && d.plainWeights(wt) && d.copyPart(r, x, y, w, h, mv) {
		return
	}

	if wt == nil || identityWeight(wt.lumaWeight, wt.lumaOffset, d.lumaDenom) {
		d.predictLuma(r, cur.Y, py*cur.StrideY+px, cur.StrideY, x, y, w, h, mv)
	} else {
		tmp := &d.mcTmp

		d.predictLuma(r, tmp[:], 0, w, x, y, w, h, mv)
		applyWeight(cur.Y, py*cur.StrideY+px, cur.StrideY, tmp[:], w, h,
			wt.lumaWeight, wt.lumaOffset, d.lumaDenom, d.maxY)
	}

	if cur.WidthC == 0 {
		return
	}

	if d.chromaArrayType == 3 {
		d.motionCompensate444(r, cur, px, py, x, y, w, h, mv, wt)

		return
	}

	cw, ch := w>>d.subWShift, h>>d.subHShift
	cxp, cyp := px>>d.subWShift, py>>d.subHShift

	var g mcPart

	d.chromaGeom(&g, r, cxp, cyp, cw, ch, mv)

	for comp := range 2 {
		dst := cur.Cb
		if comp == 1 {
			dst = cur.Cr
		}

		if wt == nil || identityWeight(wt.chromaWeight[comp], wt.chromaOffset[comp], d.chromaDenom) {
			d.predictChroma(r, dst, cyp*cur.StrideC+cxp, cur.StrideC, &g, comp)

			continue
		}

		tmp := &d.mcTmp

		d.predictChroma(r, tmp[:], 0, cw, &g, comp)
		applyWeight(dst, cyp*cur.StrideC+cxp, cur.StrideC, tmp[:], cw, ch,
			wt.chromaWeight[comp], wt.chromaOffset[comp], d.chromaDenom, d.maxC)
	}
}

// motionCompensate444 is 8.4.2.2 for ChromaArrayType 3, where each chroma plane
// is interpolated by the luma process of 8.4.2.2.1 at the luma vector.
func (d *Decoder) motionCompensate444(r *refPic, cur *Picture, px, py, x, y, w, h int,
	mv [2]int16, wt *predWeight,
) {
	ref := r.pic

	sx := px + int(mv[0]>>2)
	sy := py + int(mv[1]>>2)

	fx, fy := int(mv[0]&3), int(mv[1]&3)

	for comp := range 2 {
		src, dst := ref.Cb, cur.Cb
		if comp == 1 {
			src, dst = ref.Cr, cur.Cr
		}

		if wt == nil || identityWeight(wt.chromaWeight[comp], wt.chromaOffset[comp], d.chromaDenom) {
			predLuma(&d.mc, dst, py*cur.StrideC+px, cur.StrideC, src, ref.StrideC,
				ref.WidthC, ref.HeightC, sx, sy, fx, fy, w, h, d.maxC)

			continue
		}

		tmp := &d.mcTmp

		predLuma(&d.mc, tmp[:], 0, w, src, ref.StrideC, ref.WidthC, ref.HeightC,
			sx, sy, fx, fy, w, h, d.maxC)
		applyWeight(dst, py*cur.StrideC+px, cur.StrideC, tmp[:], w, h,
			wt.chromaWeight[comp], wt.chromaOffset[comp], d.chromaDenom, d.maxC)
	}
}

func (d *Decoder) motionCompensateWide(r *refPic, x, y, w, h int, mv [2]int16, refIdx int8, list int) {
	cur := d.lay.pic
	if r.pic == nil {
		d.zeroPart(x, y, w, h)
		return
	}
	px, py := d.lay.x+x, d.lay.y+y
	var wt *predWeight
	if weights := d.weightsFor(list); weights != nil && int(refIdx) < len(weights) {
		wt = &weights[refIdx]
	}
	if wt == nil || identityWeight(wt.lumaWeight, wt.lumaOffset, d.lumaDenom) {
		d.predictLumaWide(r, cur.Y16, py*cur.StrideY+px, cur.StrideY, x, y, w, h, mv)
	} else {
		d.predictLumaWide(r, d.mcTmp16[:], 0, w, x, y, w, h, mv)
		applyWeight(cur.Y16, py*cur.StrideY+px, cur.StrideY, d.mcTmp16[:], w, h, wt.lumaWeight, wt.lumaOffset, d.lumaDenom, d.maxY)
	}
	if cur.WidthC == 0 {
		return
	}
	if d.chromaArrayType == 3 {
		d.motionCompensate444Wide(r, cur, px, py, w, h, mv, wt)
		return
	}
	cw, ch := w>>d.subWShift, h>>d.subHShift
	cxp, cyp := px>>d.subWShift, py>>d.subHShift
	var g mcPart16
	d.chromaGeomWide(&g, r, cxp, cyp, cw, ch, mv)
	for comp := range 2 {
		dst := cur.Cb16
		if comp == 1 {
			dst = cur.Cr16
		}
		if wt == nil || identityWeight(wt.chromaWeight[comp], wt.chromaOffset[comp], d.chromaDenom) {
			d.predictChromaWide(r, dst, cyp*cur.StrideC+cxp, cur.StrideC, &g, comp)
		} else {
			d.predictChromaWide(r, d.mcTmp16[:], 0, cw, &g, comp)
			applyWeight(dst, cyp*cur.StrideC+cxp, cur.StrideC, d.mcTmp16[:], cw, ch, wt.chromaWeight[comp], wt.chromaOffset[comp], d.chromaDenom, d.maxC)
		}
	}
}

func (d *Decoder) motionCompensate444Wide(r *refPic, cur *Picture, px, py, w, h int,
	mv [2]int16, wt *predWeight,
) {
	ref := r.pic
	sx, sy := px+int(mv[0]>>2), py+int(mv[1]>>2)
	fx, fy := int(mv[0]&3), int(mv[1]&3)
	for comp := range 2 {
		src, dst := ref.Cb16, cur.Cb16
		if comp == 1 {
			src, dst = ref.Cr16, cur.Cr16
		}
		if wt == nil || identityWeight(wt.chromaWeight[comp], wt.chromaOffset[comp], d.chromaDenom) {
			predLumaWide(&d.mc, dst, py*cur.StrideC+px, cur.StrideC, src, ref.StrideC, ref.WidthC, ref.HeightC, sx, sy, fx, fy, w, h, d.maxC)
			continue
		}
		predLumaWide(&d.mc, d.mcTmp16[:], 0, w, src, ref.StrideC, ref.WidthC, ref.HeightC, sx, sy, fx, fy, w, h, d.maxC)
		applyWeight(dst, py*cur.StrideC+px, cur.StrideC, d.mcTmp16[:], w, h, wt.chromaWeight[comp], wt.chromaOffset[comp], d.chromaDenom, d.maxC)
	}
}

func (d *Decoder) plainWeights(wt *predWeight) bool {
	return wt == nil || (identityWeight(wt.lumaWeight, wt.lumaOffset, d.lumaDenom) &&
		identityWeight(wt.chromaWeight[0], wt.chromaOffset[0], d.chromaDenom) &&
		identityWeight(wt.chromaWeight[1], wt.chromaOffset[1], d.chromaDenom))
}

func (d *Decoder) copyPart(r *refPic, x, y, w, h int, mv [2]int16) bool {
	if mv[0]&3 != 0 || mv[1]&3 != 0 {
		return false
	}

	ref, cur := r.pic, d.lay.pic

	px := d.lay.x + x
	py := d.lay.y + y

	sx := px + int(mv[0]>>2)
	sy := py + int(mv[1]>>2)

	if !mcInterior(sx, sy, w, h, ref.Width, ref.Height) {
		return false
	}

	if cur.WidthC != 0 {
		cw, ch := w, h
		cpx, cpy, csx, csy := px, py, sx, sy

		if d.chromaArrayType != 3 {
			mvy := mv[1]
			if d.chromaArrayType == 1 {
				mvy += d.chromaFieldOffset(r)
			}

			if mv[0]&7 != 0 || mvy&d.mvFracC != 0 {
				return false
			}

			cw, ch = w>>d.subWShift, h>>d.subHShift
			cpx, cpy = px>>d.subWShift, py>>d.subHShift

			csx = cpx + int(mv[0]>>3)
			csy = cpy + int(mvy>>d.mvShiftC)
		}

		if !mcInterior(csx, csy, cw, ch, ref.WidthC, ref.HeightC) {
			return false
		}

		mcCopy8Asm(&cur.Cb[cpy*cur.StrideC+cpx], cur.StrideC,
			&ref.Cb[csy*ref.StrideC+csx], ref.StrideC, cw, ch)
		mcCopy8Asm(&cur.Cr[cpy*cur.StrideC+cpx], cur.StrideC,
			&ref.Cr[csy*ref.StrideC+csx], ref.StrideC, cw, ch)
	}

	mcCopy8Asm(&cur.Y[py*cur.StrideY+px], cur.StrideY, &ref.Y[sy*ref.StrideY+sx], ref.StrideY, w, h)

	return true
}

// identityWeight reports a weight that 8.4.2.3.2 leaves every sample unchanged.
func identityWeight(weight, offset int32, denom uint32) bool {
	return offset == 0 && weight == 1<<denom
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

func reconInter[P pixel](d *Decoder, lay mbLayout, mb *mbInfo, res *planeResidual, comp int, qpY, maxVal int32, y []P) {
	p := lay.pic
	px, py := lay.x, lay.y
	scale := &d.scale.l4[3+d.plane][qpY%6]
	scale8 := &d.scale.l8[1+2*d.plane][qpY%6]

	for blk8 := range 4 {
		if mb.cbpLuma&(1<<blk8) == 0 {
			continue
		}

		if mb.trans8x8 {
			b := res.blk8[blk8]

			dequant8x8(&b, scale8, qpY)
			idct8x8(&b)

			x := px + int(blk8x8X[blk8])
			sy := py + int(blk8x8Y[blk8])

			addResidual8x8(y, sy*p.StrideY+x, p.StrideY, &b, maxVal)

			continue
		}

		for k := range 4 {
			blk := blk8*4 + k

			nz := mb.nz[comp*16+blk]
			if nz == 0 {
				continue
			}

			b := res.blk[blk]

			dequant4x4(&b, scale, qpY)
			x := px + int(blk4x4X[blk])
			sy := py + int(blk4x4Y[blk])

			if acZero(&res.blk[blk]) {
				dcAdd4x4(y, sy*p.StrideY+x, p.StrideY, b[0], maxVal)

				continue
			}

			idctAdd4x4(y, sy*p.StrideY+x, p.StrideY, &b, maxVal)
		}
	}
}

func reconChromaResidual[P pixel](d *Decoder, addr int32, mb *mbInfo, res *mbResidual, px, py int, qpY int32, cb, cr []P) {
	p := d.lay.pic

	if p.WidthC == 0 || mb.cbpChroma == 0 {
		return
	}

	cx, cy := d.chromaOrigin(d.lay)
	pps := d.activePPS

	for comp := range 2 {
		plane := cb
		offset := pps.ChromaQpIndexOffset

		if comp == 1 {
			plane = cr
			offset = pps.SecondChromaQpIndexOffset
		}

		qpC := chromaQP(qpY, offset, d.bdOffsetC) + d.bdOffsetC
		scale := &d.scale.l4[4+comp][qpC%6]

		d.chromaDCTransform(res.chromaDC[comp][:d.chromaBlocks], 4+comp, qpC)

		dc := res.chromaDC[comp][:]

		for blk := range d.chromaBlocks {
			off := (cy+blk/2*4)*p.StrideC + cx + blk%2*4

			if mb.cbpChroma != 2 || mb.nz[16+comp*16+blk] == 0 {
				dcAdd4x4(plane, off, p.StrideC, dc[blk], d.maxC)

				continue
			}

			b := res.chroma[comp][blk]

			dequant4x4AC(&b, scale, qpC)

			b[0] = dc[blk]

			idctAdd4x4(plane, off, p.StrideC, &b, d.maxC)
		}
	}
}
