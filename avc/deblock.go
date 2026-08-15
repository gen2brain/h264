package avc

type edgeParams struct {
	alphaY, betaY int32
	alphaC, betaC int32
	indexAY       int
	indexAC       int
}

func (d *Decoder) filterParams(qpP, qpQ int32, h *sliceParams, chromaOff int32) edgeParams {
	var e edgeParams

	qav := (qpP + qpQ + 1) >> 1

	ia := clip3(0, 51, qav+h.alphaOffset)
	ib := clip3(0, 51, qav+h.betaOffset)

	e.indexAY = int(ia)
	e.alphaY = int32(alphaTable[ia])
	e.betaY = int32(betaTable[ib])

	qc := (chromaQP(qpP, chromaOff) + chromaQP(qpQ, chromaOff) + 1) >> 1

	ica := clip3(0, 51, qc+h.alphaOffset)
	icb := clip3(0, 51, qc+h.betaOffset)

	e.indexAC = int(ica)
	e.alphaC = int32(alphaTable[ica])
	e.betaC = int32(betaTable[icb])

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
func motionStrength(p, q mvInfo, vlimit int32) int32 {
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

func filterLumaNormal(ps []uint8, pOff, pStep int, qs []uint8, qOff, qStep int, bS int32, e *edgeParams) {
	p0 := int32(ps[pOff])
	p1 := int32(ps[pOff+pStep])
	p2 := int32(ps[pOff+2*pStep])
	q0 := int32(qs[qOff])
	q1 := int32(qs[qOff+qStep])
	q2 := int32(qs[qOff+2*qStep])

	if abs32(p0-q0) >= e.alphaY || abs32(p1-p0) >= e.betaY || abs32(q1-q0) >= e.betaY {
		return
	}

	tc0 := int32(tc0Table[e.indexAY][bS-1])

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

	ps[pOff] = uint8(clip1(p0+delta, 255))
	qs[qOff] = uint8(clip1(q0-delta, 255))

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

	tc := int32(tc0Table[e.indexAC][bS-1]) + 1

	delta := clip3(-tc, tc, (((q0-p0)<<2)+(p1-q1)+4)>>3)

	ps[pOff] = uint8(clip1(p0+delta, 255))
	qs[qOff] = uint8(clip1(q0-delta, 255))
}

func (d *Decoder) deblockPicture(slices []sliceParams) {
	for addr := range d.mbWidth * d.mbHeight {
		sp := &slices[d.mbs[addr].sliceID]
		if sp.disableIDC == 1 {
			continue
		}

		d.deblockMB(addr, sp)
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

	filterLumaNormal(pl.pic.Y, pOff, pStep, ql.pic.Y, qOff, qStep, bS, e)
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

	pOff := (pl.y/2+py)*pl.pic.StrideC + pl.x/2 + px
	qOff := (ql.y/2+qy)*ql.pic.StrideC + ql.x/2 + qx

	filterChroma(pPlane, pOff, pStep, qPlane, qOff, qStep, bS, e)
}

func (d *Decoder) edgeParamsFor(pAddr, qAddr int32, sp *sliceParams, comp int) edgeParams {
	off := sp.chromaOff[0]
	if comp == 1 {
		off = sp.chromaOff[1]
	}

	return d.filterParams(int32(d.mbs[pAddr].qpY), int32(d.mbs[qAddr].qpY), sp, off)
}

func (d *Decoder) deblockMB(addr int32, sp *sliceParams) {
	mb := &d.mbs[addr]
	lay := d.layout(addr)

	n := d.neighborsFor(addr, true)

	step8x8 := mb.trans8x8
	chroma := d.cur.WidthC != 0

	// Every internal edge has this macroblock on both sides, so its filter
	// parameters are the same for all of them.
	inner := [3]edgeParams{
		d.edgeParamsFor(addr, addr, sp, 0),
		d.edgeParamsFor(addr, addr, sp, 0),
		d.edgeParamsFor(addr, addr, sp, 1),
	}

	for _, edge := range []int{0, 4, 8, 12} {
		if step8x8 && edge%8 != 0 {
			continue
		}

		// The strength and the filter parameters change with the 4x4 block, not
		// with the line, and only a mixed pair puts two macroblocks along one
		// group of four.
		split := edge == 0 && d.mbaff && n.pa != mbUnavailable && d.pairField(n.pa) != mb.field

		for g := range 4 {
			step := 4
			if split {
				step = 1
			}

			for y := g * 4; y < g*4+4; y += step {
				pAddr, pLay, px, py := addr, lay, edge-1, y

				if edge == 0 {
					a, _, yW := d.loc(&n, -1, y, 16, 16)
					if a == mbUnavailable || d.deblockAcross(sp, addr, a) {
						continue
					}

					pAddr, pLay, px, py = a, d.layout(a), 15, yW
				}

				pBlk := blk4x4Idx[py/4][px/4]
				qBlk := blk4x4Idx[y/4][edge/4]

				bS := d.boundaryStrength(pAddr, addr, &d.mbs[pAddr], mb, pBlk, qBlk, edge == 0, true)
				if bS == 0 {
					continue
				}

				e := &inner[0]
				if edge == 0 {
					p := d.edgeParamsFor(pAddr, addr, sp, 0)
					e = &p
				}

				for k := range step {
					d.lumaLine(pLay, px, py+k, lay, edge, y+k, true, bS, e)
				}
			}
		}

		if edge%8 != 0 || !chroma {
			continue
		}

		ce := edge / 2

		for _, comp := range []int{0, 1} {
			step := 2
			if split {
				step = 1
			}

			for i := 0; i < 8; i += step {
				pAddr, pLay, px, py := addr, lay, ce-1, i

				if edge == 0 {
					a, _, yW := d.loc(&n, -1, i, 8, 8)
					if a == mbUnavailable || d.deblockAcross(sp, addr, a) {
						continue
					}

					pAddr, pLay, px, py = a, d.layout(a), 7, yW
				}

				pBlk := blk4x4Idx[py*2/4][px*2/4]
				qBlk := blk4x4Idx[i*2/4][edge/4]

				bS := d.boundaryStrength(pAddr, addr, &d.mbs[pAddr], mb, pBlk, qBlk, edge == 0, true)
				if bS == 0 {
					continue
				}

				e := &inner[1+comp]
				if edge == 0 {
					p := d.edgeParamsFor(pAddr, addr, sp, comp)
					e = &p
				}

				for k := range step {
					d.chromaLine(pLay, px, py+k, lay, ce, i+k, comp, true, bS, e)
				}
			}
		}
	}

	d.deblockHorizontal(addr, mb, lay, &n, sp, &inner, step8x8, chroma)
}

func (d *Decoder) deblockHorizontal(addr int32, mb *mbInfo, lay mbLayout, n *neighbors,
	sp *sliceParams, inner *[3]edgeParams, step8x8, chroma bool,
) {
	for _, edge := range []int{0, 4, 8, 12} {
		if step8x8 && edge%8 != 0 {
			continue
		}

		if edge == 0 {
			d.deblockTopEdge(addr, mb, lay, n, sp, chroma)

			continue
		}

		e := &inner[0]

		for x := 0; x < 16; x += 4 {
			pBlk := blk4x4Idx[edge/4-1][x/4]
			qBlk := blk4x4Idx[edge/4][x/4]

			bS := d.boundaryStrength(addr, addr, mb, mb, pBlk, qBlk, false, false)
			if bS == 0 {
				continue
			}

			for k := range 4 {
				d.lumaLine(lay, x+k, edge-1, lay, x+k, edge, false, bS, e)
			}
		}

		if edge != 8 || !chroma {
			continue
		}

		for _, comp := range []int{0, 1} {
			ce := &inner[1+comp]

			for x := 0; x < 8; x += 2 {
				pBlk := blk4x4Idx[1][x*2/4]
				qBlk := blk4x4Idx[2][x*2/4]

				bS := d.boundaryStrength(addr, addr, mb, mb, pBlk, qBlk, false, false)
				if bS == 0 {
					continue
				}

				for k := range 2 {
					d.chromaLine(lay, x+k, 3, lay, x+k, 4, comp, false, bS, ce)
				}
			}
		}
	}
}

// deblockTopEdge is the macroblock edge of 8.7.1.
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

	a, _, _ := d.loc(n, 0, -1, 16, 16)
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
	e := d.edgeParamsFor(pAddr, addr, sp, 0)

	for x := 0; x < 16; x += 4 {
		pBlk := blk4x4Idx[3][x/4]
		qBlk := blk4x4Idx[0][x/4]

		bS := d.boundaryStrength(pAddr, addr, &d.mbs[pAddr], mb, pBlk, qBlk, true, false)
		if bS == 0 {
			continue
		}

		for k := range 4 {
			d.lumaLine(pLay, x+k, 15, qLay, x+k, 0, false, bS, &e)
		}
	}

	if !chroma {
		return
	}

	for _, comp := range []int{0, 1} {
		ce := d.edgeParamsFor(pAddr, addr, sp, comp)

		for x := 0; x < 8; x += 2 {
			pBlk := blk4x4Idx[3][x*2/4]
			qBlk := blk4x4Idx[0][x*2/4]

			bS := d.boundaryStrength(pAddr, addr, &d.mbs[pAddr], mb, pBlk, qBlk, true, false)
			if bS == 0 {
				continue
			}

			for k := range 2 {
				d.chromaLine(pLay, x+k, 7, qLay, x+k, 0, comp, false, bS, &ce)
			}
		}
	}
}
