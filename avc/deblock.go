package avc

type edgeParams struct {
	alphaY, betaY int32
	alphaC, betaC int32
	indexAY       int
	indexAC       int

	shiftY, shiftC uint32
	maxY, maxC     int32
}

func (d *Decoder) filterParams(qpP, qpQ int32, h *sliceParams, chromaOff int32) edgeParams {
	var e edgeParams

	qav := (qpP + qpQ + 1) >> 1

	ia := clip3(0, 51, qav+h.alphaOffset)
	ib := clip3(0, 51, qav+h.betaOffset)

	e.shiftY, e.shiftC = d.shiftY, d.shiftC
	e.maxY, e.maxC = d.maxY, d.maxC

	e.indexAY = int(ia)
	e.alphaY = int32(alphaTable[ia]) << d.shiftY
	e.betaY = int32(betaTable[ib]) << d.shiftY

	qc := (chromaQP(qpP, chromaOff, d.bdOffsetC) + chromaQP(qpQ, chromaOff, d.bdOffsetC) + 1) >> 1

	ica := clip3(0, 51, qc+h.alphaOffset)
	icb := clip3(0, 51, qc+h.betaOffset)

	e.indexAC = int(ica)
	e.alphaC = int32(alphaTable[ica]) << d.shiftC
	e.betaC = int32(betaTable[icb]) << d.shiftC

	return e
}

type sliceParams struct {
	disableIDC  uint32
	alphaOffset int32
	betaOffset  int32
	chromaOff   [2]int32
}

// boundaryStrength is 8.7.2.1.
func (d *Decoder) boundaryStrength(pAddr, qAddr int32, p, q *mbInfo, pBlk, qBlk uint8,
	mbEdge, vertical bool,
) int32 {
	frames := !d.fieldPic && !p.field && !q.field

	if p.intra || q.intra {
		if mbEdge && (vertical || frames) {
			return 4
		}

		return 3
	}

	if p.coded(pBlk) || q.coded(qBlk) {
		return 2
	}

	// mixedModeEdgeFlag: the two sides count their vectors in different units.
	if d.mbaff && p.field != q.field {
		return 1
	}

	limit := int32(4)
	if !frames {
		limit = 2
	}

	return motionStrength(d.mvAt(pAddr, pBlk), d.mvAt(qAddr, qBlk), limit)
}

// motionStrength is the last clause of 8.7.2.1.
func motionStrength(p, q *mvInfo, vlimit int32) int32 {
	if p.equal(q) {
		return 0
	}

	np, nq := 0, 0

	for l := range 2 {
		if p.refIdx[l] >= 0 {
			np++
		}

		if q.refIdx[l] >= 0 {
			nq++
		}
	}

	if np != nq {
		return 1
	}

	if np == 0 {
		return 0
	}

	if np == 1 {
		pl, ql := 0, 0
		if p.refIdx[1] >= 0 {
			pl = 1
		}

		if q.refIdx[1] >= 0 {
			ql = 1
		}

		if p.ref[pl] != q.ref[ql] || far(p.mv[pl], q.mv[ql], vlimit) {
			return 1
		}

		return 0
	}

	straight := p.ref[0] == q.ref[0] && p.ref[1] == q.ref[1]
	crossed := p.ref[0] == q.ref[1] && p.ref[1] == q.ref[0]

	if !straight && !crossed {
		return 1
	}

	if p.ref[0] != p.ref[1] {
		if straight {
			if far(p.mv[0], q.mv[0], vlimit) || far(p.mv[1], q.mv[1], vlimit) {
				return 1
			}

			return 0
		}

		if far(p.mv[0], q.mv[1], vlimit) || far(p.mv[1], q.mv[0], vlimit) {
			return 1
		}

		return 0
	}

	if (far(p.mv[0], q.mv[0], vlimit) || far(p.mv[1], q.mv[1], vlimit)) &&
		(far(p.mv[0], q.mv[1], vlimit) || far(p.mv[1], q.mv[0], vlimit)) {
		return 1
	}

	return 0
}

func far(a, b [2]int16, vlimit int32) bool {
	return abs32(int32(a[0])-int32(b[0])) >= 4 || abs32(int32(a[1])-int32(b[1])) >= vlimit
}

func filterLumaNormal(ps []uint8, pOff, pStep int, qs []uint8, qOff, qStep int, tc0 int32, e *edgeParams) {
	p0 := int32(ps[pOff])
	p1 := int32(ps[pOff+pStep])
	p2 := int32(ps[pOff+2*pStep])
	q0 := int32(qs[qOff])
	q1 := int32(qs[qOff+qStep])
	q2 := int32(qs[qOff+2*qStep])

	if abs32(p0-q0) >= e.alphaY || abs32(p1-p0) >= e.betaY || abs32(q1-q0) >= e.betaY {
		return
	}

	ap := abs32(p2 - p0)
	aq := abs32(q2 - q0)

	tc := tc0

	if ap < e.betaY {
		tc++
	}

	if aq < e.betaY {
		tc++
	}

	delta := clip3(-tc, tc, (((q0-p0)<<2)+(p1-q1)+4)>>3)

	ps[pOff] = uint8(clip1(p0+delta, e.maxY))
	qs[qOff] = uint8(clip1(q0-delta, e.maxY))

	if ap < e.betaY {
		ps[pOff+pStep] = uint8(p1 + clip3(-tc0, tc0, (p2+((p0+q0+1)>>1)-(p1<<1))>>1))
	}

	if aq < e.betaY {
		qs[qOff+qStep] = uint8(q1 + clip3(-tc0, tc0, (q2+((p0+q0+1)>>1)-(q1<<1))>>1))
	}
}

func filterLumaStrong(ps []uint8, pOff, pStep int, qs []uint8, qOff, qStep int, e *edgeParams) {
	p0 := int32(ps[pOff])
	p1 := int32(ps[pOff+pStep])
	p2 := int32(ps[pOff+2*pStep])
	p3 := int32(ps[pOff+3*pStep])
	q0 := int32(qs[qOff])
	q1 := int32(qs[qOff+qStep])
	q2 := int32(qs[qOff+2*qStep])
	q3 := int32(qs[qOff+3*qStep])

	if abs32(p0-q0) >= e.alphaY || abs32(p1-p0) >= e.betaY || abs32(q1-q0) >= e.betaY {
		return
	}

	small := abs32(p0-q0) < (e.alphaY>>2)+2

	if abs32(p2-p0) < e.betaY && small {
		ps[pOff] = uint8((p2 + 2*p1 + 2*p0 + 2*q0 + q1 + 4) >> 3)
		ps[pOff+pStep] = uint8((p2 + p1 + p0 + q0 + 2) >> 2)
		ps[pOff+2*pStep] = uint8((2*p3 + 3*p2 + p1 + p0 + q0 + 4) >> 3)
	} else {
		ps[pOff] = uint8((2*p1 + p0 + q1 + 2) >> 2)
	}

	if abs32(q2-q0) < e.betaY && small {
		qs[qOff] = uint8((q2 + 2*q1 + 2*q0 + 2*p0 + p1 + 4) >> 3)
		qs[qOff+qStep] = uint8((q2 + q1 + q0 + p0 + 2) >> 2)
		qs[qOff+2*qStep] = uint8((2*q3 + 3*q2 + q1 + q0 + p0 + 4) >> 3)
	} else {
		qs[qOff] = uint8((2*q1 + q0 + p1 + 2) >> 2)
	}
}

func filterChroma(ps []uint8, pOff, pStep int, qs []uint8, qOff, qStep int, bS int32, e *edgeParams) {
	p0 := int32(ps[pOff])
	p1 := int32(ps[pOff+pStep])
	q0 := int32(qs[qOff])
	q1 := int32(qs[qOff+qStep])

	if abs32(p0-q0) >= e.alphaC || abs32(p1-p0) >= e.betaC || abs32(q1-q0) >= e.betaC {
		return
	}

	if bS == 4 {
		ps[pOff] = uint8((2*p1 + p0 + q1 + 2) >> 2)
		qs[qOff] = uint8((2*q1 + q0 + p1 + 2) >> 2)

		return
	}

	tc := int32(tc0Table[e.indexAC][bS-1])<<e.shiftC + 1

	delta := clip3(-tc, tc, (((q0-p0)<<2)+(p1-q1)+4)>>3)

	ps[pOff] = uint8(clip1(p0+delta, e.maxC))
	qs[qOff] = uint8(clip1(q0-delta, e.maxC))
}

// filterLumaEdge filters the sixteen lines of one luma edge.
func filterLumaEdge(pix []uint8, off, pStep, step int, bs *[4]int32, e *edgeParams) {
	if e.alphaY == 0 {
		return
	}

	k, stride := deblockLumaRowAsm, -pStep
	if step != 1 {
		k, stride = deblockLumaColAsm, step
	}

	if k != nil {
		tc, strong := rowStrengths(bs, e)

		if !strong {
			k(&pix[off], stride, tc, e.alphaY, e.betaY)

			return
		}

		s := deblockLumaRowStrongAsm
		if step != 1 {
			s = deblockLumaColStrongAsm
		}

		if s != nil {
			s(&pix[off], stride, e.alphaY, e.betaY)

			return
		}
	}

	filterLumaEdgeGo(pix, off, pStep, step, bs, e)
}

// rowStrengths packs the four groups' tc0 for the kernel, with -1 for a group
// to leave alone, and reports an edge the kernel does not take.
func rowStrengths(bs *[4]int32, e *edgeParams) (uint64, bool) {
	var tc uint64

	strong := false

	for g, bS := range bs {
		t := uint64(0xffff)

		switch {
		case bS == 4:
			strong = true
		case bS != 0:
			t = uint64(int32(tc0Table[e.indexAY][bS-1]) << e.shiftY)
		}

		tc |= t << (16 * g)
	}

	return tc, strong
}

func filterLumaEdgeGo(pix []uint8, off, pStep, step int, bs *[4]int32, e *edgeParams) {
	for g, bS := range bs {
		if bS == 0 {
			continue
		}

		o := off + 4*g*step

		if bS == 4 {
			for range 4 {
				filterLumaStrong(pix, o+pStep, pStep, pix, o, -pStep, e)

				o += step
			}

			continue
		}

		tc0 := int32(tc0Table[e.indexAY][bS-1]) << e.shiftY

		for range 4 {
			filterLumaNormal(pix, o+pStep, pStep, pix, o, -pStep, tc0, e)

			o += step
		}
	}
}

// chromaStrengths packs the tc of each group, -1 for a group to leave alone
// and -2 for bS four.
func chromaStrengths(bs *[4]int32, e *edgeParams) uint64 {
	var tc uint64

	for g, bS := range bs {
		v := uint64(0xffff)

		switch {
		case bS == 4:
			v = 0xfffe
		case bS != 0:
			v = uint64(int32(tc0Table[e.indexAC][bS-1])<<e.shiftC + 1)
		}

		tc |= v << (16 * g)
	}

	return tc
}

// filterChromaEdge is filterLumaEdge for the eight lines of a chroma edge.
func filterChromaEdge(pix []uint8, off, pStep, step int, bs *[4]int32, e *edgeParams) {
	if e.alphaC == 0 {
		return
	}

	if k := deblockChromaRowAsm; k != nil {
		stride := -pStep
		if step != 1 {
			k = deblockChromaColAsm
			stride = step
		}

		k(&pix[off], stride, chromaStrengths(bs, e), e.alphaC, e.betaC)

		return
	}

	filterChromaEdgeGo(pix, off, pStep, step, bs, e)
}

func filterChromaEdgeGo(pix []uint8, off, pStep, step int, bs *[4]int32, e *edgeParams) {
	for g, bS := range bs {
		if bS == 0 {
			continue
		}

		o := off + 2*g*step

		for range 2 {
			filterChroma(pix, o+pStep, pStep, pix, o, -pStep, bS, e)

			o += step
		}
	}
}

// filterLumaLine is one line of a luma edge.
func filterLumaLine(ps []uint8, pOff, pStep int, qs []uint8, qOff, qStep int,
	bS int32, e *edgeParams,
) {
	if bS == 4 {
		filterLumaStrong(ps, pOff, pStep, qs, qOff, qStep, e)

		return
	}

	filterLumaNormal(ps, pOff, pStep, qs, qOff, qStep, int32(tc0Table[e.indexAY][bS-1])<<e.shiftY, e)
}

func (d *Decoder) deblockPicture(slices []sliceParams) {
	d.deblockRange(slices, 0, d.mbWidth*d.mbHeight)
}

// deblockRange filters the macroblocks of [first, end).
func (d *Decoder) deblockRange(slices []sliceParams, first, end int32) {
	if d.cur.Y16 != nil && d.mbaff {
		for addr := first; addr < end; addr++ {
			if d.mbs[addr].sliceID == noSlice {
				continue
			}

			sp := &slices[d.mbs[addr].sliceID-1]
			if sp.disableIDC != 1 {
				d.deblockMB16(addr, sp)
			}
		}

		return
	}

	for addr := first; addr < end; addr++ {
		if d.mbs[addr].sliceID == noSlice {
			continue
		}

		sp := &slices[d.mbs[addr].sliceID-1]
		if sp.disableIDC == 1 {
			continue
		}

		d.deblockMB(addr, sp)
	}
}

func filterLumaNormal16(ps []uint16, pOff, pStep int, qs []uint16, qOff, qStep int, tc0 int32, e *edgeParams) {
	p0 := int32(ps[pOff])
	p1 := int32(ps[pOff+pStep])
	p2 := int32(ps[pOff+2*pStep])
	q0 := int32(qs[qOff])
	q1 := int32(qs[qOff+qStep])
	q2 := int32(qs[qOff+2*qStep])
	if abs32(p0-q0) >= e.alphaY || abs32(p1-p0) >= e.betaY || abs32(q1-q0) >= e.betaY {
		return
	}
	ap := abs32(p2 - p0)
	aq := abs32(q2 - q0)
	tc := tc0
	if ap < e.betaY {
		tc++
	}
	if aq < e.betaY {
		tc++
	}
	delta := clip3(-tc, tc, (((q0-p0)<<2)+(p1-q1)+4)>>3)
	ps[pOff] = uint16(clip1(p0+delta, e.maxY))
	qs[qOff] = uint16(clip1(q0-delta, e.maxY))
	if ap < e.betaY {
		ps[pOff+pStep] = uint16(p1 + clip3(-tc0, tc0, (p2+((p0+q0+1)>>1)-(p1<<1))>>1))
	}
	if aq < e.betaY {
		qs[qOff+qStep] = uint16(q1 + clip3(-tc0, tc0, (q2+((p0+q0+1)>>1)-(q1<<1))>>1))
	}
}

func filterLumaStrong16(ps []uint16, pOff, pStep int, qs []uint16, qOff, qStep int, e *edgeParams) {
	p0 := int32(ps[pOff])
	p1 := int32(ps[pOff+pStep])
	p2 := int32(ps[pOff+2*pStep])
	p3 := int32(ps[pOff+3*pStep])
	q0 := int32(qs[qOff])
	q1 := int32(qs[qOff+qStep])
	q2 := int32(qs[qOff+2*qStep])
	q3 := int32(qs[qOff+3*qStep])
	if abs32(p0-q0) >= e.alphaY || abs32(p1-p0) >= e.betaY || abs32(q1-q0) >= e.betaY {
		return
	}
	small := abs32(p0-q0) < (e.alphaY>>2)+2
	if abs32(p2-p0) < e.betaY && small {
		ps[pOff] = uint16((p2 + 2*p1 + 2*p0 + 2*q0 + q1 + 4) >> 3)
		ps[pOff+pStep] = uint16((p2 + p1 + p0 + q0 + 2) >> 2)
		ps[pOff+2*pStep] = uint16((2*p3 + 3*p2 + p1 + p0 + q0 + 4) >> 3)
	} else {
		ps[pOff] = uint16((2*p1 + p0 + q1 + 2) >> 2)
	}
	if abs32(q2-q0) < e.betaY && small {
		qs[qOff] = uint16((q2 + 2*q1 + 2*q0 + 2*p0 + p1 + 4) >> 3)
		qs[qOff+qStep] = uint16((q2 + q1 + q0 + p0 + 2) >> 2)
		qs[qOff+2*qStep] = uint16((2*q3 + 3*q2 + q1 + q0 + p0 + 4) >> 3)
	} else {
		qs[qOff] = uint16((2*q1 + q0 + p1 + 2) >> 2)
	}
}

func filterChroma16(ps []uint16, pOff, pStep int, qs []uint16, qOff, qStep int, bS int32, e *edgeParams) {
	p0 := int32(ps[pOff])
	p1 := int32(ps[pOff+pStep])
	q0 := int32(qs[qOff])
	q1 := int32(qs[qOff+qStep])
	if abs32(p0-q0) >= e.alphaC || abs32(p1-p0) >= e.betaC || abs32(q1-q0) >= e.betaC {
		return
	}
	if bS == 4 {
		ps[pOff] = uint16((2*p1 + p0 + q1 + 2) >> 2)
		qs[qOff] = uint16((2*q1 + q0 + p1 + 2) >> 2)
		return
	}
	tc := int32(tc0Table[e.indexAC][bS-1])<<e.shiftC + 1
	delta := clip3(-tc, tc, (((q0-p0)<<2)+(p1-q1)+4)>>3)
	ps[pOff] = uint16(clip1(p0+delta, e.maxC))
	qs[qOff] = uint16(clip1(q0-delta, e.maxC))
}

func filterLumaEdge16(pix []uint16, off, pStep, step int, bs *[4]int32, e *edgeParams) {
	if e.alphaY == 0 {
		return
	}

	k, stride := deblockLuma16RowAsm, -pStep
	if step != 1 {
		k, stride = deblockLuma16ColAsm, step
	}

	if k != nil && e.maxY <= 4095 {
		tc, strong := rowStrengths(bs, e)

		if !strong {
			k(&pix[off], stride, tc, e.alphaY, e.betaY, e.maxY)

			return
		}

		s := deblockLuma16RowStrongAsm
		if step != 1 {
			s = deblockLuma16ColStrongAsm
		}

		if s != nil {
			s(&pix[off], stride, e.alphaY, e.betaY)

			return
		}
	}
	for g, bS := range bs {
		if bS == 0 {
			continue
		}
		o := off + 4*g*step
		for range 4 {
			if bS == 4 {
				filterLumaStrong16(pix, o+pStep, pStep, pix, o, -pStep, e)
			} else {
				filterLumaNormal16(pix, o+pStep, pStep, pix, o, -pStep, int32(tc0Table[e.indexAY][bS-1])<<e.shiftY, e)
			}
			o += step
		}
	}
}

func filterChromaEdge16(pix []uint16, off, pStep, step int, bs *[4]int32, e *edgeParams) {
	if e.alphaC == 0 {
		return
	}

	k, stride := deblockChroma16RowAsm, -pStep
	if step != 1 {
		k, stride = deblockChroma16ColAsm, step
	}

	if k != nil && e.maxC <= 4095 {
		k(&pix[off], stride, chromaStrengths(bs, e), e.alphaC, e.betaC, e.maxC)

		return
	}

	filterChromaEdge16Go(pix, off, pStep, step, bs, e)
}

func filterChromaEdge16Go(pix []uint16, off, pStep, step int, bs *[4]int32, e *edgeParams) {
	for g, bS := range bs {
		if bS != 0 {
			o := off + 2*g*step
			for range 2 {
				filterChroma16(pix, o+pStep, pStep, pix, o, -pStep, bS, e)
				o += step
			}
		}
	}
}

func (d *Decoder) lumaLine16(pl mbLayout, px, py int, ql mbLayout, qx, qy int, vertical bool, bS int32, e *edgeParams) {
	ps, qs := -1, 1
	if !vertical {
		ps, qs = -pl.pic.StrideY, ql.pic.StrideY
	}
	po := (pl.y+py)*pl.pic.StrideY + pl.x + px
	qo := (ql.y+qy)*ql.pic.StrideY + ql.x + qx
	if bS == 4 {
		filterLumaStrong16(pl.pic.Y16, po, ps, ql.pic.Y16, qo, qs, e)
	} else {
		filterLumaNormal16(pl.pic.Y16, po, ps, ql.pic.Y16, qo, qs, int32(tc0Table[e.indexAY][bS-1])<<e.shiftY, e)
	}
}

func (d *Decoder) chromaLine16(pl mbLayout, px, py int, ql mbLayout, qx, qy, comp int, vertical bool, bS int32, e *edgeParams) {
	pp, qp := pl.pic.Cb16, ql.pic.Cb16
	if comp == 1 {
		pp, qp = pl.pic.Cr16, ql.pic.Cr16
	}
	ps, qs := -1, 1
	if !vertical {
		ps, qs = -pl.pic.StrideC, ql.pic.StrideC
	}
	pcx, pcy := d.chromaOrigin(pl)
	qcx, qcy := d.chromaOrigin(ql)
	filterChroma16(pp, (pcy+py)*pl.pic.StrideC+pcx+px, ps, qp, (qcy+qy)*ql.pic.StrideC+qcx+qx, qs, bS, e)
}

func (d *Decoder) deblockMB16(addr int32, sp *sliceParams) {
	mb, lay, n := &d.mbs[addr], d.layout(addr), d.neighborsFor(addr, true)
	e := [2]edgeParams{d.edgeParamsFor(addr, addr, sp, 0), d.edgeParamsFor(addr, addr, sp, 1)}
	chroma := d.cur.WidthC != 0
	d.deblockLeftEdge16(addr, mb, lay, &n, sp, chroma)
	d.deblockInner16(addr, mb, lay, &e, chroma, true)
	d.deblockTopEdge16(addr, mb, lay, &n, sp, chroma)
	d.deblockInner16(addr, mb, lay, &e, chroma, false)
}

func (d *Decoder) deblockInner16(addr int32, mb *mbInfo, lay mbLayout, e *[2]edgeParams, chroma, vertical bool) {
	if mb.cbpLuma == 0 && uniformMotion(mb) {
		return
	}
	p := lay.pic
	lp, ll := -1, p.StrideY
	cp, cl := -1, p.StrideC
	if !vertical {
		lp, ll = -p.StrideY, 1
		cp, cl = -p.StrideC, 1
	}
	base := lay.y*p.StrideY + lay.x
	cx, cy := d.chromaOrigin(lay)
	cbase := cy*p.StrideC + cx
	shift := d.subWShift
	if !vertical {
		shift = d.subHShift
	}
	for edge := 4; edge <= 12; edge += 4 {
		luma, ce := !mb.trans8x8 || edge == 8, chroma && edge&(4<<shift-1) == 0
		if !luma && !ce {
			continue
		}
		var bs [4]int32
		var any int32
		for g := range 4 {
			pb, qb := blk4x4Idx[g][edge/4-1], blk4x4Idx[g][edge/4]
			if !vertical {
				pb, qb = blk4x4Idx[edge/4-1][g], blk4x4Idx[edge/4][g]
			}
			bs[g] = d.boundaryStrength(addr, addr, mb, mb, pb, qb, false, vertical)
			any |= bs[g]
		}
		if any == 0 {
			continue
		}
		if luma {
			o := base + edge
			if !vertical {
				o = base + edge*p.StrideY
			}
			filterLumaEdge16(p.Y16, o, lp, ll, &bs, &e[0])
		}
		if ce {
			o := cbase + edge>>shift
			if !vertical {
				o = cbase + (edge>>shift)*p.StrideC
			}
			for comp := range 2 {
				plane := p.Cb16
				if comp == 1 {
					plane = p.Cr16
				}
				d.filterChromaMbEdge16(plane, o, cp, cl, &bs, &e[comp], vertical)
			}
		}
	}
}

func (d *Decoder) filterChromaMbEdge16(pix []uint16, off, pStep, step int, bs *[4]int32, e *edgeParams, vertical bool) {
	if !vertical || d.subHeightC == 2 {
		filterChromaEdge16(pix, off, pStep, step, bs, e)
		return
	}
	for half := range 2 {
		h := [4]int32{bs[2*half], bs[2*half], bs[2*half+1], bs[2*half+1]}
		filterChromaEdge16(pix, off+half*8*step, pStep, step, &h, e)
	}
}

func (d *Decoder) deblockLeftEdge16(addr int32, mb *mbInfo, lay mbLayout, n *neighbors, sp *sliceParams, chroma bool) {
	for y := range 16 {
		a, _, yw := d.loc(n, -1, y, 16, 16)
		if a == mbUnavailable || d.deblockAcross(sp, addr, a) {
			continue
		}
		b := d.boundaryStrength(a, addr, &d.mbs[a], mb, blk4x4Idx[yw/4][3], blk4x4Idx[y/4][0], true, true)
		if b != 0 {
			e := d.edgeParamsFor(a, addr, sp, 0)
			d.lumaLine16(d.layout(a), 15, yw, lay, 0, y, true, b, &e)
		}
	}
	if !chroma {
		return
	}
	for comp := range 2 {
		for y := range d.mbHeightC {
			a, _, yw := d.loc(n, -1, y, d.mbWidthC, d.mbHeightC)
			if a == mbUnavailable || d.deblockAcross(sp, addr, a) {
				continue
			}
			b := d.boundaryStrength(a, addr, &d.mbs[a], mb, blk4x4Idx[yw>>(2-d.subHShift)][3], blk4x4Idx[y>>(2-d.subHShift)][0], true, true)
			if b != 0 {
				e := d.edgeParamsFor(a, addr, sp, comp)
				d.chromaLine16(d.layout(a), d.mbWidthC-1, yw, lay, 0, y, comp, true, b, &e)
			}
		}
	}
}

func (d *Decoder) deblockTopEdge16(addr int32, mb *mbInfo, lay mbLayout, n *neighbors, sp *sliceParams, chroma bool) {
	if d.mbaff && !mb.field && addr%2 == 0 && n.pb != mbUnavailable && d.pairField(n.pb) {
		for k := range 2 {
			a := d.availableIn(n, addr, n.pb+int32(k))
			if a != mbUnavailable && !d.deblockAcross(sp, addr, a) {
				d.deblockAgainst16(addr, mb, a, d.layout(a), mbLayout{pic: d.cur.field(k), x: lay.x, y: lay.y / 2}, sp, chroma)
			}
		}
		return
	}
	a, _, _ := d.loc(n, 0, -1, 16, 16)
	if a == mbUnavailable || d.deblockAcross(sp, addr, a) {
		return
	}
	pl := d.layout(a)
	if d.mbaff && mb.field {
		pl = mbLayout{pic: d.cur.field(int(addr % 2)), x: lay.x, y: lay.y - 16}
	}
	d.deblockAgainst16(addr, mb, a, pl, lay, sp, chroma)
}

func (d *Decoder) deblockAgainst16(addr int32, mb *mbInfo, pa int32, pl, ql mbLayout, sp *sliceParams, chroma bool) {
	pmb := &d.mbs[pa]
	e := [2]edgeParams{d.edgeParamsFor(pa, addr, sp, 0), d.edgeParamsFor(pa, addr, sp, 1)}
	for x := range 16 {
		b := d.boundaryStrength(pa, addr, pmb, mb, blk4x4Idx[3][x/4], blk4x4Idx[0][x/4], true, false)
		if b != 0 {
			d.lumaLine16(pl, x, 15, ql, x, 0, false, b, &e[0])
		}
	}
	if !chroma {
		return
	}
	for comp := range 2 {
		for x := range d.mbWidthC {
			b := d.boundaryStrength(pa, addr, pmb, mb, blk4x4Idx[3][x>>(2-d.subWShift)], blk4x4Idx[0][x>>(2-d.subWShift)], true, false)
			if b != 0 {
				d.chromaLine16(pl, x, d.mbHeightC-1, ql, x, 0, comp, false, b, &e[comp])
			}
		}
	}
}

func (d *Decoder) deblockAcross(sp *sliceParams, addr, a int32) bool {
	return sp.disableIDC == 2 && d.mbs[a].sliceID != d.mbs[addr].sliceID
}

// lumaLine filters one line of a luma edge.
func (d *Decoder) lumaLine(pl mbLayout, px, py int, ql mbLayout, qx, qy int,
	vertical bool, bS int32, e *edgeParams,
) {
	pStep, qStep := -1, 1
	if !vertical {
		pStep, qStep = -pl.pic.StrideY, ql.pic.StrideY
	}

	pOff := (pl.y+py)*pl.pic.StrideY + pl.x + px
	qOff := (ql.y+qy)*ql.pic.StrideY + ql.x + qx

	if bS == 4 {
		filterLumaStrong(pl.pic.Y, pOff, pStep, ql.pic.Y, qOff, qStep, e)

		return
	}

	filterLumaNormal(pl.pic.Y, pOff, pStep, ql.pic.Y, qOff, qStep,
		int32(tc0Table[e.indexAY][bS-1])<<e.shiftY, e)
}

func (d *Decoder) chromaLine(pl mbLayout, px, py int, ql mbLayout, qx, qy, comp int,
	vertical bool, bS int32, e *edgeParams,
) {
	pPlane, qPlane := pl.pic.Cb, ql.pic.Cb
	if comp == 1 {
		pPlane, qPlane = pl.pic.Cr, ql.pic.Cr
	}

	pStep, qStep := -1, 1
	if !vertical {
		pStep, qStep = -pl.pic.StrideC, ql.pic.StrideC
	}

	pcx, pcy := d.chromaOrigin(pl)
	qcx, qcy := d.chromaOrigin(ql)

	pOff := (pcy+py)*pl.pic.StrideC + pcx + px
	qOff := (qcy+qy)*ql.pic.StrideC + qcx + qx

	filterChroma(pPlane, pOff, pStep, qPlane, qOff, qStep, bS, e)
}

// edgeParamsFor is 8.7.2. Only a 4:4:4 chroma plane takes the luma filter of
// 8.7.2.3 at the chroma quantiser; a separately coded plane is monochrome.
func (d *Decoder) edgeParamsFor(pAddr, qAddr int32, sp *sliceParams, comp int) edgeParams {
	chroma := d.mbPlanes > 1 && d.plane > 0
	if chroma {
		comp = d.plane - 1
	}

	e := d.filterParams(int32(d.mbs[pAddr].qpY), int32(d.mbs[qAddr].qpY), sp, sp.chromaOff[comp])

	if chroma {
		e.alphaY, e.betaY, e.indexAY = e.alphaC, e.betaC, e.indexAC
		e.shiftY, e.maxY = e.shiftC, e.maxC
	}

	return e
}

func (d *Decoder) deblockMB(addr int32, sp *sliceParams) {
	if !d.mbaff {
		d.deblockMBFrame(addr, sp)

		return
	}

	mb := &d.mbs[addr]
	lay := d.layout(addr)

	n := d.deblockNeighbors(addr)

	d.innerSet = false

	chroma := d.cur.WidthC != 0

	coded := codedMask(mb)

	var st innerBS

	d.innerStrengths(&st, addr, mb, coded, chroma)

	d.deblockLeftEdge(addr, mb, lay, &n, sp, chroma)
	d.deblockInner(addr, mb, lay, sp, &st, chroma, true)
	d.deblockTopEdge(addr, mb, lay, &n, sp, chroma)
	d.deblockInner(addr, mb, lay, sp, &st, chroma, false)
}

func (d *Decoder) deblockMBFrame(addr int32, sp *sliceParams) {
	mb := &d.mbs[addr]
	pic := d.cur
	pos := d.mbPos[addr]
	lay := mbLayout{pic: pic, x: int(pos.col) * 16, y: int(pos.row) * 16}

	d.innerSet = false

	chroma := pic.WidthC != 0
	coded := codedMask(mb)

	qBase := lay.y*pic.StrideY + lay.x
	cx, cy := d.chromaOrigin(lay)
	qc := cy*pic.StrideC + cx

	if pos.col != 0 && !d.deblockAcross(sp, addr, addr-1) {
		var bs [4]int32

		if any := d.edgeStrengths(&bs, addr-1, addr, mb, coded, true); any != 0 {
			e := d.edgePair(addr-1, addr, sp)

			lumaEdge(pic, qBase, -1, pic.StrideY, &bs, &e[0])

			if chroma {
				d.chromaEdges(pic, qc, -1, pic.StrideC, &bs, &e, true)
			}
		}
	}

	var st innerBS

	d.innerStrengths(&st, addr, mb, coded, chroma)

	d.deblockInner(addr, mb, lay, sp, &st, chroma, true)

	if addr >= d.mbWidth && !d.deblockAcross(sp, addr, addr-d.mbWidth) {
		var bs [4]int32

		if any := d.edgeStrengths(&bs, addr-d.mbWidth, addr, mb, coded, false); any != 0 {
			e := d.edgePair(addr-d.mbWidth, addr, sp)

			lumaEdge(pic, qBase, -pic.StrideY, 1, &bs, &e[0])

			if chroma {
				d.chromaEdges(pic, qc, -pic.StrideC, 1, &bs, &e, false)
			}
		}
	}

	d.deblockInner(addr, mb, lay, sp, &st, chroma, false)
}

func (d *Decoder) edgeStrengths(bs *[4]int32, pAddr, qAddr int32, q *mbInfo, coded uint16, vertical bool) int32 {
	p := &d.mbs[pAddr]
	frames := !d.fieldPic && !p.field && !q.field

	if p.intra || q.intra {
		v := int32(4)
		if !vertical && !frames {
			v = 3
		}

		*bs = [4]int32{v, v, v, v}

		return v
	}

	limit := int32(4)
	if !frames {
		limit = 2
	}

	var any int32

	for g := range 4 {
		pBlk, qBit := blk4x4Idx[g][3], g*4
		if !vertical {
			pBlk, qBit = blk4x4Idx[3][g], g
		}

		qBlk := blk4x4Idx[qBit/4][qBit%4]

		switch {
		case coded>>qBit&1 != 0 || p.coded(pBlk):
			bs[g] = 2
		default:
			bs[g] = motionStrength(d.mvAt(pAddr, pBlk), d.mvAt(qAddr, qBlk), limit)
		}

		any |= bs[g]
	}

	return any
}

func codedMask(mb *mbInfo) uint16 {
	var coded uint16

	if mb.intra || mb.cbpLuma == 0 {
		return 0
	}

	for y := range 4 {
		for x := range 4 {
			if mb.coded(blk4x4Idx[y][x]) {
				coded |= 1 << (y*4 + x)
			}
		}
	}

	return coded
}

func (d *Decoder) deblockNeighbors(addr int32) neighbors {
	if d.mbaff {
		return d.neighborsFor(addr, true)
	}

	n := neighbors{
		deblock: true,
		a:       mbUnavailable, b: mbUnavailable, c: mbUnavailable, d: mbUnavailable,
		pa: mbUnavailable, pb: mbUnavailable, pc: mbUnavailable, pd: mbUnavailable,
		addr: addr,
	}

	if d.mbPos[addr].col != 0 {
		n.a = addr - 1
	}

	if addr >= d.mbWidth {
		n.b = addr - d.mbWidth
	}

	return n
}

func (d *Decoder) innerParams(addr int32, sp *sliceParams) *[2]edgeParams {
	if !d.innerSet {
		d.inner = [2]edgeParams{d.edgeParamsFor(addr, addr, sp, 0), d.edgeParamsFor(addr, addr, sp, 1)}
		d.innerSet = true
	}

	return &d.inner
}

func (d *Decoder) edgePair(pAddr, qAddr int32, sp *sliceParams) [2]edgeParams {
	if d.mbs[pAddr].qpY == d.mbs[qAddr].qpY {
		return *d.innerParams(qAddr, sp)
	}

	return [2]edgeParams{d.edgeParamsFor(pAddr, qAddr, sp, 0), d.edgeParamsFor(pAddr, qAddr, sp, 1)}
}

func (d *Decoder) motionEdges(mb *mbInfo) (v, h uint8) {
	switch mb.typ {
	case mbTypePSkip, mbTypeP16x16, mbTypeB16x16:
		return 0, 0
	case mbTypeP16x8, mbTypeB16x8:
		return 0, 2
	case mbTypeP8x16, mbTypeB8x16:
		return 2, 0
	case mbTypeBSkip, mbTypeBDirect:
		if d.direct8x8 {
			return 2, 2
		}
	case mbTypeP8x8:
		for _, t := range mb.subTypes {
			if t != 0 {
				return 7, 7
			}
		}

		return 2, 2
	case mbTypeB8x8:
		for _, t := range mb.subTypes {
			if t == 0 && !d.direct8x8 || t != 0 && bSubShape[t] != 0 {
				return 7, 7
			}
		}

		return 2, 2
	}

	return 7, 7
}

// uniformMotion reports a macroblock coded as one inter partition.
func uniformMotion(mb *mbInfo) bool {
	switch mb.typ {
	case mbTypePSkip, mbTypeP16x16, mbTypeB16x16:
		return true
	}

	return false
}

type innerBS struct {
	bs  [2][3][4]int32
	any [2][3]bool
}

func (d *Decoder) innerStrengths(st *innerBS, addr int32, mb *mbInfo, coded uint16, chroma bool) {
	*st = innerBS{}

	for dir := range 2 {
		shift := d.subWShift
		if dir == 1 {
			shift = d.subHShift
		}

		for e := range 3 {
			edge := 4 * (e + 1)
			if mb.trans8x8 && edge != 8 && !(chroma && edge&(4<<shift-1) == 0) {
				continue
			}

			st.any[dir][e] = true
		}
	}

	if mb.intra {
		for dir := range 2 {
			for e := range 3 {
				if st.any[dir][e] {
					st.bs[dir][e] = [4]int32{3, 3, 3, 3}
				}
			}
		}

		return
	}

	mv, mh := d.motionEdges(mb)

	limit := int32(4)
	if d.fieldPic || mb.field {
		limit = 2
	}

	for e := range 3 {
		vm := coded>>e | coded>>(e+1)
		hm := (coded>>(4*e) | coded>>(4*e+4)) & 15

		for dir, masked := range [2]uint16{vm & 0x1111, hm} {
			if !st.any[dir][e] {
				continue
			}

			motion := mv
			if dir == 1 {
				motion = mh
			}

			if masked == 0 && motion>>e&1 == 0 {
				st.any[dir][e] = false

				continue
			}

			bs := &st.bs[dir][e]

			var any int32

			for g := range 4 {
				bit := uint(4 * g)
				if dir == 1 {
					bit = uint(g)
				}

				switch {
				case masked>>bit&1 != 0:
					bs[g] = 2
				case motion>>e&1 == 0:
				default:
					pRow, pCol, qRow, qCol := g, e, g, e+1
					if dir == 1 {
						pRow, pCol, qRow, qCol = e, g, e+1, g
					}

					bs[g] = motionStrength(d.mvAt(addr, blk4x4Idx[pRow][pCol]), d.mvAt(addr, blk4x4Idx[qRow][qCol]), limit)
				}

				any |= bs[g]
			}

			st.any[dir][e] = any != 0
		}
	}
}

// deblockInner filters the internal edges of 8.7.1.
func (d *Decoder) deblockInner(addr int32, mb *mbInfo, lay mbLayout, sp *sliceParams, st *innerBS,
	chroma, vertical bool,
) {
	dir := 0
	if !vertical {
		dir = 1
	}

	if !st.any[dir][0] && !st.any[dir][1] && !st.any[dir][2] {
		return
	}

	p := lay.pic

	lp, lline := -1, p.StrideY
	cp, cline := -1, p.StrideC

	if !vertical {
		lp, lline = -p.StrideY, 1
		cp, cline = -p.StrideC, 1
	}

	base := lay.y*p.StrideY + lay.x
	lcx, lcy := d.chromaOrigin(lay)
	cbase := lcy*p.StrideC + lcx

	shift := d.subWShift
	if !vertical {
		shift = d.subHShift
	}

	e := d.innerParams(addr, sp)

	for k := range 3 {
		if !st.any[dir][k] {
			continue
		}

		edge := 4 * (k + 1)
		bs := &st.bs[dir][k]

		if !mb.trans8x8 || edge == 8 {
			o := base + edge
			if !vertical {
				o = base + edge*p.StrideY
			}

			lumaEdge(p, o, lp, lline, bs, &e[0])
		}

		if !chroma || edge&(4<<shift-1) != 0 {
			continue
		}

		co := cbase + edge>>shift
		if !vertical {
			co = cbase + (edge>>shift)*p.StrideC
		}

		d.chromaEdges(p, co, cp, cline, bs, e, vertical)
	}
}

func lumaEdge(p *Picture, off, pStep, step int, bs *[4]int32, e *edgeParams) {
	if p.Y16 != nil {
		filterLumaEdge16(p.Y16, off, pStep, step, bs, e)

		return
	}

	filterLumaEdge(p.Y, off, pStep, step, bs, e)
}

func (d *Decoder) chromaEdges(p *Picture, off, pStep, step int, bs *[4]int32, e *[2]edgeParams, vertical bool) {
	if p.Y16 != nil {
		d.filterChromaMbEdge16(p.Cb16, off, pStep, step, bs, &e[0], vertical)
		d.filterChromaMbEdge16(p.Cr16, off, pStep, step, bs, &e[1], vertical)

		return
	}

	d.filterChromaMbEdge(p.Cb, off, pStep, step, bs, &e[0], vertical)
	d.filterChromaMbEdge(p.Cr, off, pStep, step, bs, &e[1], vertical)
}

// filterChromaMbEdge is filterChromaEdge over a whole macroblock edge, which
// at 4:2:2 runs twice the length its four strength groups were derived for.
func (d *Decoder) filterChromaMbEdge(pix []uint8, off, pStep, step int, bs *[4]int32,
	e *edgeParams, vertical bool,
) {
	if !vertical || d.subHeightC == 2 {
		filterChromaEdge(pix, off, pStep, step, bs, e)

		return
	}

	for half := range 2 {
		h := [4]int32{bs[2*half], bs[2*half], bs[2*half+1], bs[2*half+1]}

		filterChromaEdge(pix, off+half*8*step, pStep, step, &h, e)
	}
}

// deblockLeftEdge is the vertical macroblock edge of 8.7.1.
func (d *Decoder) deblockLeftEdge(addr int32, mb *mbInfo, lay mbLayout, n *neighbors,
	sp *sliceParams, chroma bool,
) {
	if d.mbaff && n.pa != mbUnavailable && d.pairField(n.pa) != mb.field {
		d.deblockLeftSplit(addr, mb, lay, n, sp, chroma)

		return
	}

	a := n.a
	if d.mbaff {
		a, _, _ = d.loc(n, -1, 0, 16, 16)
	}

	if a == mbUnavailable || d.deblockAcross(sp, addr, a) {
		return
	}

	pLay := d.layout(a)

	q, pp := lay.pic, pLay.pic
	pmb := &d.mbs[a]

	qBase := lay.y*q.StrideY + lay.x
	pBase := pLay.y*pp.StrideY + pLay.x + 15

	qcx, qcy := d.chromaOrigin(lay)
	pcx, pcy := d.chromaOrigin(pLay)

	qc := qcy*q.StrideC + qcx
	pc := pcy*pp.StrideC + pcx + d.mbWidthC - 1

	var bs [4]int32

	var any int32

	for g := range 4 {
		bs[g] = d.boundaryStrength(a, addr, pmb, mb, blk4x4Idx[g][3], blk4x4Idx[g][0], true, true)
		any |= bs[g]
	}

	if any == 0 {
		return
	}

	e := d.edgePair(a, addr, sp)

	if pp != q || pBase != qBase-1 || pc != qc-1 {
		d.deblockLeftLines(&bs, pLay, lay, &e, chroma)

		return
	}

	filterLumaEdge(q.Y, qBase, -1, q.StrideY, &bs, &e[0])

	if !chroma {
		return
	}

	for comp := range 2 {
		plane := q.Cb
		if comp == 1 {
			plane = q.Cr
		}

		d.filterChromaMbEdge(plane, qc, -1, q.StrideC, &bs, &e[comp], true)
	}
}

// deblockLeftLines is the left edge where the two sides do not share a plane.
func (d *Decoder) deblockLeftLines(bs *[4]int32, pLay, qLay mbLayout, e *[2]edgeParams,
	chroma bool,
) {
	pp, q := pLay.pic, qLay.pic

	pBase := pLay.y*pp.StrideY + pLay.x + 15
	qBase := qLay.y*q.StrideY + qLay.x

	pcx, pcy := d.chromaOrigin(pLay)
	qcx, qcy := d.chromaOrigin(qLay)

	pc := pcy*pp.StrideC + pcx + d.mbWidthC - 1
	qc := qcy*q.StrideC + qcx

	for g, bS := range bs {
		if bS == 0 {
			continue
		}

		for k := range 4 {
			y := 4*g + k
			filterLumaLine(pp.Y, pBase+y*pp.StrideY, -1, q.Y, qBase+y*q.StrideY, 1, bS, &e[0])
		}

		if !chroma {
			continue
		}

		for comp := range 2 {
			pl, ql := pp.Cb, q.Cb
			if comp == 1 {
				pl, ql = pp.Cr, q.Cr
			}

			lines := 4 >> d.subHShift

			for k := range lines {
				y := lines*g + k
				filterChroma(pl, pc+y*pp.StrideC, -1, ql, qc+y*q.StrideC, 1, bS, &e[comp])
			}
		}
	}
}

// deblockLeftSplit is the left edge of a mixed macroblock pair.
func (d *Decoder) deblockLeftSplit(addr int32, mb *mbInfo, lay mbLayout, n *neighbors,
	sp *sliceParams, chroma bool,
) {
	for y := range 16 {
		a, _, yW := d.loc(n, -1, y, 16, 16)
		if a == mbUnavailable || d.deblockAcross(sp, addr, a) {
			continue
		}

		bS := d.boundaryStrength(a, addr, &d.mbs[a], mb, blk4x4Idx[yW/4][3], blk4x4Idx[y/4][0],
			true, true)
		if bS == 0 {
			continue
		}

		e := d.edgeParamsFor(a, addr, sp, 0)

		d.lumaLine(d.layout(a), 15, yW, lay, 0, y, true, bS, &e)
	}

	if !chroma {
		return
	}

	for comp := range 2 {
		for i := range d.mbHeightC {
			a, _, yW := d.loc(n, -1, i, d.mbWidthC, d.mbHeightC)
			if a == mbUnavailable || d.deblockAcross(sp, addr, a) {
				continue
			}

			bS := d.boundaryStrength(a, addr, &d.mbs[a], mb, blk4x4Idx[yW>>(2-d.subHShift)][3],
				blk4x4Idx[i>>(2-d.subHShift)][0], true, true)
			if bS == 0 {
				continue
			}

			e := d.edgeParamsFor(a, addr, sp, comp)

			d.chromaLine(d.layout(a), d.mbWidthC-1, yW, lay, 0, i, comp, true, bS, &e)
		}
	}
}

// deblockTopEdge is the horizontal macroblock edge of 8.7.1.
func (d *Decoder) deblockTopEdge(addr int32, mb *mbInfo, lay mbLayout, n *neighbors,
	sp *sliceParams, chroma bool,
) {
	if d.mbaff && !mb.field && addr%2 == 0 && n.pb != mbUnavailable && d.pairField(n.pb) {
		for k := range 2 {
			a := d.availableIn(n, addr, n.pb+int32(k))
			if a == mbUnavailable || d.deblockAcross(sp, addr, a) {
				continue
			}

			pLay := d.layout(a)
			qLay := mbLayout{pic: d.cur.field(k), x: lay.x, y: lay.y / 2}

			d.deblockAgainst(addr, mb, a, pLay, qLay, sp, chroma)
		}

		return
	}

	a := n.b
	if d.mbaff {
		a, _, _ = d.loc(n, 0, -1, 16, 16)
	}

	if a == mbUnavailable || d.deblockAcross(sp, addr, a) {
		return
	}

	pLay := d.layout(a)

	// A field macroblock filters its top edge in field lines.
	if d.mbaff && mb.field {
		pLay = mbLayout{pic: d.cur.field(int(addr % 2)), x: lay.x, y: lay.y - 16}
	}

	d.deblockAgainst(addr, mb, a, pLay, lay, sp, chroma)
}

func (d *Decoder) deblockAgainst(addr int32, mb *mbInfo, pAddr int32, pLay, qLay mbLayout,
	sp *sliceParams, chroma bool,
) {
	pp, q := pLay.pic, qLay.pic
	pmb := &d.mbs[pAddr]

	pBase := (pLay.y+15)*pp.StrideY + pLay.x
	qBase := qLay.y*q.StrideY + qLay.x

	pcx, pcy := d.chromaOrigin(pLay)
	qcx, qcy := d.chromaOrigin(qLay)

	pc := (pcy+d.mbHeightC-1)*pp.StrideC + pcx
	qc := qcy*q.StrideC + qcx

	var bs [4]int32

	var any int32

	for g := range 4 {
		bs[g] = d.boundaryStrength(pAddr, addr, pmb, mb, blk4x4Idx[3][g], blk4x4Idx[0][g],
			true, false)
		any |= bs[g]
	}

	if any == 0 {
		return
	}

	e := d.edgePair(pAddr, addr, sp)

	if pp == q {
		filterLumaEdge(q.Y, qBase, -q.StrideY, 1, &bs, &e[0])

		if chroma {
			for comp := range 2 {
				plane := q.Cb
				if comp == 1 {
					plane = q.Cr
				}

				filterChromaEdge(plane, qc, -q.StrideC, 1, &bs, &e[comp])
			}
		}

		return
	}

	for g := range 4 {
		if bs[g] == 0 {
			continue
		}

		for k := range 4 {
			x := 4*g + k
			filterLumaLine(pp.Y, pBase+x, -pp.StrideY, q.Y, qBase+x, q.StrideY, bs[g], &e[0])
		}

		if !chroma {
			continue
		}

		for comp := range 2 {
			pl, ql := pp.Cb, q.Cb
			if comp == 1 {
				pl, ql = pp.Cr, q.Cr
			}

			for k := range 2 {
				x := 2*g + k
				filterChroma(pl, pc+x, -pp.StrideC, ql, qc+x, q.StrideC, bs[g], &e[comp])
			}
		}
	}
}
