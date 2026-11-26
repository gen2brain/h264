package avc

const (
	ctxMbTypeI        = 3
	ctxMbSkipP        = 11
	ctxMbTypeP        = 14
	ctxMbTypePIntra   = 17
	ctxSubMbTypeP     = 21
	ctxMbSkipB        = 24
	ctxMbTypeB        = 27
	ctxMbTypeBIntra   = 32
	ctxMbField        = 70
	ctxSubMbTypeB     = 36
	ctxMvdX           = 40
	ctxMvdY           = 47
	ctxRefIdx         = 54
	ctxMbQpDelta      = 60
	ctxChromaPredMode = 64
	ctxPrevIntraMode  = 68
	ctxRemIntraMode   = 69
	ctxCBPLuma        = 73
	ctxCBPChroma      = 77
	ctxEndOfSlice     = 276
	ctxTransform8x8   = 399
)

// cbfCtxBase is Table 9-34's ctxIdxOffset plus Table 9-40's block category
// offset, for each of the fourteen categories of Table 9-42.
var cbfCtxBase = [14]int{
	85, 89, 93, 97, 101,
	1012,
	460, 464, 468, 1016,
	472, 476, 480, 1020,
}

// planeBlockCat is Table 9-42 read by colour plane: the DC, the Intra_16x16 AC,
// the 4x4 and the 8x8 category of each of the three planes.
var planeBlockCat = [3][4]int{
	{0, 1, 2, 5},
	{6, 7, 8, 9},
	{10, 11, 12, 13},
}

func (d *Decoder) decodeSliceDataCABAC(nal NALUnit, h *SliceHeader) error {
	c := &d.cb

	c.init(nal.RBSP)
	c.skip(h.headerBits)

	for c.pos()&7 != 0 {
		if c.bit() != 1 {
			return errInvalidf("cabac_alignment_one_bit")
		}
	}

	qpY := 26 + d.activePPS.PicInitQpMinus26 + h.SliceQpDelta
	if qpY < -d.bdOffsetY || qpY > 51 {
		return errInvalidf("slice quantiser %d", qpY)
	}

	initType := 0
	if h.SliceType != SliceI {
		initType = int(h.CabacInitIDC) + 1
	}

	ca := &d.ca

	ca.initContexts(initType, qpY)
	ca.init(nal.RBSP[c.pos()/8:])

	addr := int32(h.FirstMbInSlice)
	if d.mbaff {
		addr *= 2
	}

	total := d.mbWidth * d.mbHeight

	var res mbResidual

	if d.mbPlanes > 1 {
		res.ext = new([2]planeResidual)
	}

	d.prevQpDelta = false

	skipTop := int32(-1)
	prevSkipped := false

	for {
		if addr >= total {
			return errInvalidf("macroblock %d past the end of the picture", addr)
		}

		if d.mbaff && addr%2 == 0 {
			d.useFieldMB(d.inferField(addr))
		}

		skipped := false

		d.mbs[addr] = mbInfo{sliceID: d.sliceID, field: d.curField}

		var known *neighbors

		if h.SliceType != SliceI {
			n := d.mbNeighbors(addr)

			if !d.mbaff {
				known = &n
			}

			base := ctxMbSkipP
			if h.SliceType == SliceB {
				base = ctxMbSkipB
			}

			skipped = ca.decision(base+d.skipFlagInc(&n)) != 0
		}

		if skipped {
			d.mbs[addr].skipped = true
			d.mbs[addr].typ = mbTypePSkip

			if h.SliceType == SliceB {
				d.mbs[addr].typ = mbTypeBSkip
			}

			d.prevQpDelta = false

			if d.mbaff && addr%2 == 0 {
				skipTop = addr
			} else {
				if skipTop >= 0 {
					d.decodeSkipPair(skipTop, h, qpY)

					skipTop = -1
				}

				d.decodeSkip(addr, h, qpY, known)
				d.mbs[addr].skipped = true
			}
		} else {
			if d.mbaff && (addr%2 == 0 || prevSkipped) {
				d.useFieldMB(ca.decision(ctxMbField+d.fieldFlagInc(addr)) != 0)
				d.mbs[addr].field = d.curField
			}

			if skipTop >= 0 {
				d.decodeSkipPair(skipTop, h, qpY)

				skipTop = -1
			}

			if err := d.decodeMacroblockCABAC(ca, h, addr, &qpY, &res, known); err != nil {
				return err
			}
		}

		if ca.err {
			return errInvalidf("truncated slice data")
		}

		prevSkipped = skipped

		if !d.mbaff || addr%2 == 1 {
			d.filterRow(addr + 1)

			if ca.terminate() != 0 {
				return nil
			}
		}

		addr++
	}
}

// decodeSkipPair reconstructs a skipped top macroblock of a known pair.
func (d *Decoder) decodeSkipPair(addr int32, h *SliceHeader, qpY int32) {
	d.mbs[addr].field = d.curField

	d.decodeSkip(addr, h, qpY, nil)
	d.mbs[addr].skipped = true
}

func (d *Decoder) skipFlagInc(n *neighbors) int {
	inc := 0

	if n.a != mbUnavailable && !d.mbs[n.a].skipped {
		inc++
	}

	if n.b != mbUnavailable && !d.mbs[n.b].skipped {
		inc++
	}

	return inc
}

func (d *Decoder) decodeMacroblockCABAC(ca *cabac, h *SliceHeader, addr int32, qpY *int32, res *mbResidual, known *neighbors) error {
	mb := &d.mbs[addr]

	d.startMB(addr)

	n := d.neighborsOr(known, addr)

	intra := h.SliceType == SliceI

	if h.SliceType == SliceB {
		t, isIntra := d.bMbTypeCABAC(ca, &n)

		if !isIntra {
			typ, _, modes := bMbShape(t)

			mb.typ = typ
			mb.bModes = modes

			r := d.bReaderCABAC(ca, &n, addr)

			if err := d.decodeBPred(addr, mb, &n, h, r); err != nil {
				return err
			}
		} else {
			intra = true

			if err := d.decodeIntraTypeCABAC(ca, addr, mb, &n, ctxMbTypeBIntra); err != nil {
				return err
			}
		}
	} else if !intra {
		if ca.decision(ctxMbTypeP+0) == 0 {
			b1 := ca.decision(ctxMbTypeP + 1)

			var b2 uint32

			if b1 == 0 {
				b2 = ca.decision(ctxMbTypeP + 2)

				if b2 == 0 {
					mb.typ = mbTypeP16x16
				} else {
					mb.typ = mbTypeP8x8
				}
			} else {
				b2 = ca.decision(ctxMbTypeP + 3)

				if b2 == 0 {
					mb.typ = mbTypeP8x16
				} else {
					mb.typ = mbTypeP16x8
				}
			}

			if err := d.decodeInterPredCABAC(ca, h, addr, mb, &n); err != nil {
				return err
			}
		} else {
			intra = true

			if err := d.decodeIntraTypeCABAC(ca, addr, mb, &n, ctxMbTypePIntra); err != nil {
				return err
			}
		}
	} else {
		if err := d.decodeIntraTypeCABAC(ca, addr, mb, &n, ctxMbTypeI); err != nil {
			return err
		}
	}

	if intra {
		d.clearMV(addr, 0, 0, 16, 16)
	}

	if mb.typ == mbTypePCM {
		return d.decodePCMCABAC(ca, addr, mb, qpY)
	}

	if intra {
		if mb.typ == mbTypeI4x4 && d.activePPS.Transform8x8Mode {
			if ca.decision(ctxTransform8x8+d.transformFlagInc(&n)) != 0 {
				mb.typ = mbTypeI8x8
				mb.trans8x8 = true
			}
		}

		if err := d.decodeIntraPredModesCABAC(ca, addr, mb, &n); err != nil {
			return err
		}
	}

	if mb.typ != mbTypeI16x16 {
		mb.cbpLuma = uint8(d.decodeCBPLuma(ca, addr, &n))

		if d.chromaArrayType == 1 || d.chromaArrayType == 2 {
			mb.cbpChroma = uint8(d.decodeCBPChroma(ca, &n))
		}

		if !intra && mb.cbpLuma != 0 && d.activePPS.Transform8x8Mode && d.noSmallParts(mb) {
			if ca.decision(ctxTransform8x8+d.transformFlagInc(&n)) != 0 {
				mb.trans8x8 = true
			}
		}
	}

	if mb.cbpLuma != 0 || mb.cbpChroma != 0 || mb.typ == mbTypeI16x16 {
		delta, err := d.decodeQpDelta(ca)
		if err != nil {
			return err
		}

		*qpY = (*qpY+delta+52+2*d.bdOffsetY)%(52+d.bdOffsetY) - d.bdOffsetY
		d.prevQpDelta = delta != 0
	} else {
		d.prevQpDelta = false
	}

	mb.qpY = int8(*qpY)

	if err := d.decodeResidualCABAC(ca, addr, mb, &n, res); err != nil {
		return err
	}

	d.reconstruct(&n, addr, mb, res)

	return nil
}

func (d *Decoder) decodeIntraTypeCABAC(ca *cabac, addr int32, mb *mbInfo, n *neighbors, base int) error {
	mb.intra = true

	inc := 0

	if base == ctxMbTypeI {
		if n.a != mbUnavailable && d.mbs[n.a].intra && d.mbs[n.a].typ != mbTypeI4x4 && d.mbs[n.a].typ != mbTypeI8x8 {
			inc++
		}

		if n.b != mbUnavailable && d.mbs[n.b].intra && d.mbs[n.b].typ != mbTypeI4x4 && d.mbs[n.b].typ != mbTypeI8x8 {
			inc++
		}
	}

	if ca.decision(base+inc) == 0 {
		mb.typ = mbTypeI4x4

		return nil
	}

	if ca.terminate() != 0 {
		mb.typ = mbTypePCM

		return nil
	}

	inc16 := [5]int{3, 4, 5, 6, 7}
	if base != ctxMbTypeI {
		inc16 = [5]int{1, 2, 2, 3, 3}
	}

	mb.typ = mbTypeI16x16

	cbpLuma := ca.decision(base + inc16[0])

	var cbpChroma uint32

	if ca.decision(base+inc16[1]) != 0 {
		cbpChroma = 1

		if ca.decision(base+inc16[2]) != 0 {
			cbpChroma = 2
		}
	}

	p1 := ca.decision(base + inc16[3])
	p0 := ca.decision(base + inc16[4])

	mb.i16Mode = uint8(p1*2 + p0)

	if d.chromaArrayType == 1 || d.chromaArrayType == 2 {
		mb.cbpChroma = uint8(cbpChroma)
	}

	if cbpLuma != 0 {
		mb.cbpLuma = 15
	}

	return nil
}

func (d *Decoder) transformFlagInc(n *neighbors) int {
	inc := 0

	if n.a != mbUnavailable && d.mbs[n.a].trans8x8 {
		inc++
	}

	if n.b != mbUnavailable && d.mbs[n.b].trans8x8 {
		inc++
	}

	return inc
}

func (d *Decoder) decodeIntraPredModesCABAC(ca *cabac, addr int32, mb *mbInfo, n *neighbors) error {
	switch mb.typ {
	case mbTypeI4x4:
		for blk := range 16 {
			mb.i4Modes[blk] = int8(d.intraModeCABAC(ca, n, addr, blk))
		}
	case mbTypeI8x8:
		for blk8 := range 4 {
			m := int8(d.intraModeCABAC(ca, n, addr, blk8*4))

			for k := range 4 {
				mb.i4Modes[blk8*4+k] = m
			}
		}
	}

	if d.chromaArrayType != 1 && d.chromaArrayType != 2 {
		return nil
	}

	inc := 0

	if d.chromaModeNonZero(n.a) {
		inc++
	}

	if d.chromaModeNonZero(n.b) {
		inc++
	}

	v := uint32(0)

	if ca.decision(ctxChromaPredMode+inc) != 0 {
		v = 1

		if ca.decision(ctxChromaPredMode+3) != 0 {
			v = 2

			if ca.decision(ctxChromaPredMode+3) != 0 {
				v = 3
			}
		}
	}

	mb.chromaMode = uint8(v)

	return nil
}

func (d *Decoder) chromaModeNonZero(a int32) bool {
	if a == mbUnavailable {
		return false
	}

	m := &d.mbs[a]

	return m.intra && m.typ != mbTypePCM && m.chromaMode != 0
}

func (d *Decoder) intraModeCABAC(ca *cabac, n *neighbors, addr int32, blk int) int {
	pred := d.predIntraMode(n, addr, blk)

	if ca.decision(ctxPrevIntraMode) != 0 {
		return pred
	}

	rem := int(ca.decision(ctxRemIntraMode))
	rem |= int(ca.decision(ctxRemIntraMode)) << 1
	rem |= int(ca.decision(ctxRemIntraMode)) << 2

	if rem < pred {
		return rem
	}

	return rem + 1
}

func (d *Decoder) decodeCBPLuma(ca *cabac, addr int32, n *neighbors) int {
	cbp := 0

	for b8 := range 4 {
		x, y := int(blk8x8X[b8]), int(blk8x8Y[b8])

		condA := d.cbpLumaCond(n, addr, x-1, y, cbp)
		condB := d.cbpLumaCond(n, addr, x, y-1, cbp)

		inc := 0
		if !condA {
			inc++
		}

		if !condB {
			inc += 2
		}

		if ca.decision(ctxCBPLuma+inc) != 0 {
			cbp |= 1 << b8
		}
	}

	return cbp
}

// cbpLumaCond reports whether the neighbouring 8x8 block carries coefficients.
func (d *Decoder) cbpLumaCond(n *neighbors, addr int32, xN, yN, cbp int) bool {
	a, blk := d.lumaBlockNeighbor(n, xN, yN)
	if a == mbUnavailable {
		return true
	}

	b8 := int(blk) / 4

	if a == curMb {
		return cbp&(1<<b8) != 0
	}

	m := &d.mbs[a]

	if m.typ == mbTypePCM {
		return true
	}

	if m.skipped {
		return false
	}

	return m.cbpLuma&(1<<b8) != 0
}

func (d *Decoder) decodeCBPChroma(ca *cabac, n *neighbors) int {
	condA := d.cbpChromaCond(n.a, 1)
	condB := d.cbpChromaCond(n.b, 1)

	inc := 0
	if condA {
		inc++
	}

	if condB {
		inc += 2
	}

	if ca.decision(ctxCBPChroma+inc) == 0 {
		return 0
	}

	condA = d.cbpChromaCond(n.a, 2)
	condB = d.cbpChromaCond(n.b, 2)

	inc = 4
	if condA {
		inc++
	}

	if condB {
		inc += 2
	}

	if ca.decision(ctxCBPChroma+inc) != 0 {
		return 2
	}

	return 1
}

func (d *Decoder) cbpChromaCond(a int32, want uint8) bool {
	if a == mbUnavailable {
		return false
	}

	m := &d.mbs[a]

	if m.typ == mbTypePCM {
		return true
	}

	if m.skipped {
		return false
	}

	if want == 2 {
		return m.cbpChroma == 2
	}

	return m.cbpChroma != 0
}

func (d *Decoder) decodeQpDelta(ca *cabac) (int32, error) {
	inc := 0
	if d.prevQpDelta {
		inc = 1
	}

	if ca.decision(ctxMbQpDelta+inc) == 0 {
		return 0, nil
	}

	k := uint32(1)

	if ca.decision(ctxMbQpDelta+2) != 0 {
		k++

		for ca.decision(ctxMbQpDelta+3) != 0 {
			k++

			if k > 88 {
				return 0, errInvalidf("mb_qp_delta")
			}
		}
	}

	v := int32((k + 1) / 2)
	if k&1 == 0 {
		v = -v
	}

	return v, nil
}

func (d *Decoder) decodePCMCABAC(ca *cabac, addr int32, mb *mbInfo, qpY *int32) error {
	p := d.lay.pic
	px, py := d.lay.x, d.lay.y

	ca.pcmAlign()

	bdY, bdC := int(d.activeSPS.BitDepthY()), int(d.activeSPS.BitDepthC())

	if p.Y16 != nil {
		for y := range 16 {
			row := p.Y16[(py+y)*p.StrideY+px:]

			for x := range 16 {
				row[x] = uint16(ca.bits(bdY))
			}
		}
	} else {
		for y := range 16 {
			row := p.Y[(py+y)*p.StrideY+px:]

			for x := range 16 {
				row[x] = uint8(ca.bits(bdY))
			}
		}
	}

	if p.WidthC != 0 {
		cx, cy := d.chromaOrigin(d.lay)

		if p.Y16 != nil {
			for _, plane := range [][]uint16{p.Cb16, p.Cr16} {
				for y := range d.mbHeightC {
					row := plane[(cy+y)*p.StrideC+cx:]

					for x := range d.mbWidthC {
						row[x] = uint16(ca.bits(bdC))
					}
				}
			}
		} else {
			for _, plane := range [][]uint8{p.Cb, p.Cr} {
				for y := range d.mbHeightC {
					row := plane[(cy+y)*p.StrideC+cx:]

					for x := range d.mbWidthC {
						row[x] = uint8(ca.bits(bdC))
					}
				}
			}
		}
	}

	ca.restart()

	for i := range mb.nz {
		mb.nz[i] = 16
	}

	mb.cbfDC = 7
	mb.cbpLuma = 15
	d.prevQpDelta = false

	if d.chromaArrayType == 1 || d.chromaArrayType == 2 {
		mb.cbpChroma = 2
	}

	if ca.err {
		return errInvalidf("truncated pcm macroblock")
	}

	return nil
}

func (d *Decoder) refIdxCABAC(ca *cabac, n *neighbors, addr int32, x, y, curBlk, numRef, list int) int8 {
	if numRef <= 1 {
		return 0
	}

	cond := func(xN, yN int) int {
		a, blk := d.lumaBlockNeighbor(n, xN, yN)
		if a == mbUnavailable {
			return 0
		}

		if a == curMb {
			if int(blk) >= curBlk {
				return 0
			}

			a = addr
		}

		if d.mbs[a].intra || d.mbs[a].skipped || d.directPart(a, blk) {
			return 0
		}

		limit := int8(0)
		if d.mbaff && !n.field && d.mbs[a].field {
			limit = 1
		}

		if d.mvAt(a, blk).refIdx[list] <= limit {
			return 0
		}

		return 1
	}

	inc := cond(x-1, y) + 2*cond(x, y-1)

	if ca.decision(ctxRefIdx+inc) == 0 {
		return 0
	}

	if ca.decision(ctxRefIdx+4) == 0 {
		return 1
	}

	v := int8(2)

	for v < 32 && ca.decision(ctxRefIdx+5) != 0 {
		v++
	}

	return v
}

func bypassEGk(ca *cabac, k int) int32 {
	var v int32

	for ca.bypass() != 0 {
		v += 1 << k
		k++

		if k > 30 {
			ca.err = true

			return v
		}
	}

	for k > 0 {
		k--
		v += int32(ca.bypass()) << k
	}

	return v
}

func (d *Decoder) mvdCABAC(ca *cabac, n *neighbors, addr int32, x, y, curBlk, comp, list int) int16 {
	sum := d.mvdSum(n, addr, x-1, y, curBlk, comp, list) + d.mvdSum(n, addr, x, y-1, curBlk, comp, list)

	inc := 0

	switch {
	case sum > 32:
		inc = 2
	case sum > 2:
		inc = 1
	}

	base := ctxMvdX
	if comp == 1 {
		base = ctxMvdY
	}

	if ca.decision(base+inc) == 0 {
		return 0
	}

	m := int32(1)

	for m < 9 && ca.decision(base+min(int(m)+2, 6)) != 0 {
		m++
	}

	if m == 9 {
		m += bypassEGk(ca, 3)
	}

	if ca.bypass() != 0 {
		return int16(-m)
	}

	return int16(m)
}

// directPart is predModeEqualFlagN of 9.3.3.1.1.6 for the direct modes.
func (d *Decoder) directPart(a int32, blk uint8) bool {
	switch m := &d.mbs[a]; m.typ {
	case mbTypeBSkip, mbTypeBDirect:
		return true
	case mbTypeB8x8:
		return bSubMode[m.subTypes[blk>>2]] == predDirect
	}

	return false
}

func (d *Decoder) mvdSum(n *neighbors, addr int32, xN, yN, curBlk, comp, list int) int32 {
	a, blk := d.lumaBlockNeighbor(n, xN, yN)
	if a == mbUnavailable {
		return 0
	}

	if a == curMb {
		if int(blk) >= curBlk {
			return 0
		}

		a = addr
	}

	if d.mbs[a].intra || d.mbs[a].skipped {
		return 0
	}

	v := abs32(int32(d.mvd[int(a)*64+int(blk)*4+list*2+comp]))

	if comp == 1 && d.mbaff && d.mbs[a].field != n.field {
		if n.field {
			v /= 2
		} else {
			v *= 2
		}
	}

	return v
}

func (d *Decoder) storeMVD(addr int32, x, y, w, h, list int, mvd [2]int16) {
	for j := y; j < y+h; j += 4 {
		for i := x; i < x+w; i += 4 {
			blk := blk4x4Idx[j/4][i/4]
			d.mvd[int(addr)*64+int(blk)*4+list*2] = mvd[0]
			d.mvd[int(addr)*64+int(blk)*4+list*2+1] = mvd[1]
		}
	}
}

func (d *Decoder) decodeInterPredCABAC(ca *cabac, h *SliceHeader, addr int32, mb *mbInfo, n *neighbors) error {
	numRef := d.numRefIdx(h, 0)

	if mb.typ == mbTypeP8x8 {
		return d.decodeSubPredCABAC(ca, addr, mb, n, numRef)
	}

	parts := mbParts[mb.typ]

	d.clearMV(addr, 0, 0, 16, 16)

	refIdx := make([]int8, len(parts))

	for i, p := range parts {
		blk := int(blk4x4Idx[p.y/4][p.x/4])
		refIdx[i] = d.refIdxCABAC(ca, n, addr, p.x, p.y, blk, numRef, 0)

		if int(refIdx[i]) >= numRef {
			return errInvalidf("ref_idx_l0 %d of %d", refIdx[i], numRef)
		}

		d.storeRefIdx(addr, p.x, p.y, p.w, p.h, 0, refIdx[i])
	}

	for i, p := range parts {
		blk := int(blk4x4Idx[p.y/4][p.x/4])

		var mvd [2]int16

		mvd[0] = d.mvdCABAC(ca, n, addr, p.x, p.y, blk, 0, 0)
		mvd[1] = d.mvdCABAC(ca, n, addr, p.x, p.y, blk, 1, 0)

		d.storeMVD(addr, p.x, p.y, p.w, p.h, 0, mvd)

		pred := d.predMV(n, addr, p.x, p.y, p.w, p.h, refIdx[i], blk, 0)
		mv := [2]int16{pred[0] + mvd[0], pred[1] + mvd[1]}

		d.storeMV(addr, p.x, p.y, p.w, p.h, 0, mv, refIdx[i], d.refIdent(refIdx[i], 0))
		var tmp refPic

		d.motionCompensate(d.refEntry(&tmp, 0, refIdx[i]), p.x, p.y, p.w, p.h, mv, refIdx[i], 0)
	}

	return nil
}

func (d *Decoder) decodeSubPredCABAC(ca *cabac, addr int32, mb *mbInfo, n *neighbors, numRef int) error {
	d.clearMV(addr, 0, 0, 16, 16)

	for i := range 4 {
		var t uint8

		if ca.decision(ctxSubMbTypeP+0) == 0 {
			if ca.decision(ctxSubMbTypeP+1) == 0 {
				t = 1
			} else if ca.decision(ctxSubMbTypeP+2) != 0 {
				t = 2
			} else {
				t = 3
			}
		}

		mb.subTypes[i] = t
	}

	var refIdx [4]int8

	for i := range 4 {
		if mb.p8x8ref0 {
			continue
		}

		x, y := int(blk8x8X[i]), int(blk8x8Y[i])
		blk := int(blk4x4Idx[y/4][x/4])

		refIdx[i] = d.refIdxCABAC(ca, n, addr, x, y, blk, numRef, 0)

		if int(refIdx[i]) >= numRef {
			return errInvalidf("ref_idx_l0 %d of %d", refIdx[i], numRef)
		}

		d.storeRefIdx(addr, x, y, 8, 8, 0, refIdx[i])
	}

	for i := range 4 {
		ox, oy := int(blk8x8X[i]), int(blk8x8Y[i])

		for _, p := range subParts[mb.subTypes[i]] {
			x, y := ox+p.x, oy+p.y
			blk := int(blk4x4Idx[y/4][x/4])

			var mvd [2]int16

			mvd[0] = d.mvdCABAC(ca, n, addr, x, y, blk, 0, 0)
			mvd[1] = d.mvdCABAC(ca, n, addr, x, y, blk, 1, 0)

			d.storeMVD(addr, x, y, p.w, p.h, 0, mvd)

			pred := d.predMV(n, addr, x, y, p.w, p.h, refIdx[i], blk, 0)
			mv := [2]int16{pred[0] + mvd[0], pred[1] + mvd[1]}

			d.storeMV(addr, x, y, p.w, p.h, 0, mv, refIdx[i], d.refIdent(refIdx[i], 0))
			var tmp refPic

			d.motionCompensate(d.refEntry(&tmp, 0, refIdx[i]), x, y, p.w, p.h, mv, refIdx[i], 0)
		}
	}

	return nil
}

func (d *Decoder) cbfCond(a int32, curIntra bool, get func(*mbInfo) bool) int {
	if a == mbUnavailable {
		if curIntra {
			return 1
		}

		return 0
	}

	m := &d.mbs[a]

	if m.typ == mbTypePCM {
		return 1
	}

	if m.skipped {
		return 0
	}

	if get(m) {
		return 1
	}

	return 0
}

func (d *Decoder) cbfIncLuma(n *neighbors, mb *mbInfo, x, y, comp int) int {
	return d.cbfLuma(n, mb, x-1, y, comp, false) + 2*d.cbfLuma(n, mb, x, y-1, comp, false)
}

func (d *Decoder) cbfLuma(n *neighbors, mb *mbInfo, xN, yN, comp int, trans8x8 bool) int {
	var (
		a   int32
		blk uint8
	)

	if xN >= 0 && yN >= 0 {
		a, blk = curMb, blk4x4Idx[yN/4][xN/4]
	} else {
		a, blk = d.lumaBlockNeighbor(n, xN, yN)
	}

	i := comp*16 + int(blk)

	if a == curMb {
		if mb.nz[i] != 0 {
			return 1
		}

		return 0
	}

	if trans8x8 {
		return d.cbfCond(a, mb.intra, func(m *mbInfo) bool { return m.trans8x8 && m.nz[i] != 0 })
	}

	return d.cbfCond(a, mb.intra, func(m *mbInfo) bool { return m.nz[i] != 0 })
}

// cbfInc8x8 is 9.3.3.1.1.9 for categories 5, 9 and 13, whose neighbour carries
// a transform block only if it too took the 8x8 transform.
func (d *Decoder) cbfInc8x8(n *neighbors, mb *mbInfo, blk8, comp int) int {
	x, y := int(blk8x8X[blk8]), int(blk8x8Y[blk8])

	return d.cbfLuma(n, mb, x-1, y, comp, true) + 2*d.cbfLuma(n, mb, x, y-1, comp, true)
}

func (d *Decoder) cbfIncChroma(n *neighbors, addr int32, mb *mbInfo, x, y, comp int) int {
	return d.cbfChroma(n, mb, x-1, y, comp) + 2*d.cbfChroma(n, mb, x, y-1, comp)
}

func (d *Decoder) cbfChroma(n *neighbors, mb *mbInfo, xN, yN, comp int) int {
	var (
		a   int32
		blk uint8
	)

	if xN >= 0 && yN >= 0 {
		a, blk = curMb, uint8(yN/4*(d.mbWidthC/4)+xN/4)
	} else {
		a, blk = d.chromaBlockNeighbor(n, xN, yN, d.mbWidthC, d.mbHeightC)
	}

	i := 16 + comp*16 + int(blk)

	if a == curMb {
		if mb.nz[i] != 0 {
			return 1
		}

		return 0
	}

	return d.cbfCond(a, mb.intra, func(m *mbInfo) bool { return m.nz[i] != 0 })
}

func (d *Decoder) cbfIncDC(n *neighbors, mb *mbInfo, bit uint8, i16 bool) int {
	get := func(a int32) int {
		if a != mbUnavailable && i16 && d.mbs[a].typ != mbTypeI16x16 && d.mbs[a].typ != mbTypePCM {
			return 0
		}

		return d.cbfCond(a, mb.intra, func(m *mbInfo) bool { return m.cbfDC&bit != 0 })
	}

	return get(n.a) + 2*get(n.b)
}

// chroma420DCScan is the identity; chroma422DCScan is the 2x4 inverse scan of
// 8.5.11.1.
var (
	chroma420DCScan = [4]uint8{0, 1, 2, 3}
	chroma422DCScan = [8]uint8{0, 2, 1, 4, 6, 3, 5, 7}
)

func (d *Decoder) chromaDCScan() []uint8 {
	if d.chromaArrayType == 2 {
		return chroma422DCScan[:]
	}

	return chroma420DCScan[:]
}

// coeffInc and chromaDCInc are the ctxIdxInc of 9.3.3.1.3 for the scans whose
// increment is the scanning position itself, chromaDCInc indexed by the shift
// that turns that position into Min(i/NumC8x8, 2).
var (
	coeffInc    [63]uint8
	chromaDCInc [3][63]uint8
)

func init() {
	for i := range coeffInc {
		coeffInc[i] = uint8(i)

		for s := range chromaDCInc {
			chromaDCInc[s][i] = uint8(min(i>>s, 2))
		}
	}
}

// significance is the significant_coeff_flag and last_significant_coeff_flag
// loop of 9.3.2.3, returning the number of coefficients the block carries.
func (c *cabac) significance(sig *[64]uint8, sigBase, lastBase int, sigTab, lastTab *[63]uint8,
	maxCoeff int,
) int {
	numCoeff := maxCoeff

	for i := 0; i < numCoeff-1; i++ {
		b := c.decision(sigBase + int(sigTab[i]))
		sig[i] = uint8(b)

		if b != 0 && c.decision(lastBase+int(lastTab[i])) != 0 {
			numCoeff = i + 1
		}
	}

	sig[numCoeff-1] = 1

	return numCoeff
}

// residualCABAC is 9.3.2.3.
func (d *Decoder) residualCABAC(ca *cabac, dst []int32, scan []uint8, cat, maxCoeff int) {
	sigBase := int(sigCoeffOffset[d.mbField][cat])
	lastBase := int(lastCoeffOffset[d.mbField][cat])

	sigTab, lastTab := &coeffInc, &coeffInc

	switch cat {
	case 5, 9, 13:
		sigTab, lastTab = &sigCoeffOffset8x8[d.mbField], &lastCoeffOffset8x8
	case 3:
		sigTab = &chromaDCInc[d.chromaDCShift]
		lastTab = sigTab
	}

	absBase := int(coeffAbsLevelOffset[cat])

	gt1 := 0
	if cat == 3 {
		gt1 = 1
	}

	if residualBlock(ca, &dst[0], &scan[0], sigBase, lastBase, sigTab, lastTab, maxCoeff, absBase, gt1) {
		return
	}

	sig := &d.sig

	var numCoeff int
	if significanceAsm != nil {
		numCoeff = significanceAsm(ca, sig, sigBase, lastBase, sigTab, lastTab, maxCoeff)
	} else {
		numCoeff = ca.significance(sig, sigBase, lastBase, sigTab, lastTab, maxCoeff)
	}

	if len(ca.data)-ca.pos/8 >= 8 && coeffLevel(ca, &dst[0], &scan[0], sig, numCoeff, absBase, gt1) {
		return
	}

	node := 0

	for i := numCoeff - 1; i >= 0; i-- {
		if sig[i] == 0 {
			continue
		}

		m := int32(0)

		if ca.decision(absBase+int(coeffAbsLevel1Ctx[node])) != 0 {
			m = 1
			ctx := absBase + int(coeffAbsLevelGt1Ctx[gt1][node])

			for m < 14 && ca.decision(ctx) != 0 {
				m++
			}

			if m == 14 {
				m += bypassEGk(ca, 0)
			}

			node = int(levelTransition[1][node])
		} else {
			node = int(levelTransition[0][node])
		}

		v := m + 1
		if ca.bypass() != 0 {
			v = -v
		}

		dst[scan[i]] = v
	}
}

// residualPlaneCABAC is residual_luma of 7.3.5.3.1, which ChromaArrayType 3
// runs for Cb and Cr as well.
func (d *Decoder) residualPlaneCABAC(ca *cabac, mb *mbInfo, n *neighbors,
	res *planeResidual, comp int,
) {
	cats := &planeBlockCat[comp]

	if mb.typ == mbTypeI16x16 {
		if ca.decision(cbfCtxBase[cats[0]]+d.cbfIncDC(n, mb, 1<<comp, true)) != 0 {
			mb.cbfDC |= 1 << comp

			d.residualCABAC(ca, res.dc[:], d.scan4x4[:], cats[0], 16)
		}
	}

	for blk8 := range 4 {
		if mb.cbpLuma&(1<<blk8) == 0 {
			continue
		}

		if mb.trans8x8 {
			// 7.3.5.3.3 sends this only when ChromaArrayType is 3.
			if d.chromaArrayType == 3 &&
				ca.decision(cbfCtxBase[cats[3]]+d.cbfInc8x8(n, mb, blk8, comp)) == 0 {
				continue
			}

			d.residualCABAC(ca, res.blk8[blk8][:], d.scan8x8[:], cats[3], 64)

			for k := range 4 {
				mb.nz[comp*16+blk8*4+k] = 1
			}

			continue
		}

		for k := range 4 {
			blk := blk8*4 + k
			x, y := int(blk4x4X[blk]), int(blk4x4Y[blk])

			cat, maxCoeff, start := cats[2], 16, 0
			if mb.typ == mbTypeI16x16 {
				cat, maxCoeff, start = cats[1], 15, 1
			}

			if ca.decision(cbfCtxBase[cat]+d.cbfIncLuma(n, mb, x, y, comp)) == 0 {
				continue
			}

			mb.nz[comp*16+blk] = 1

			d.residualCABAC(ca, res.blk[blk][:], d.scan4x4[start:], cat, maxCoeff)
		}
	}
}

func (d *Decoder) decodeResidualCABAC(ca *cabac, addr int32, mb *mbInfo, n *neighbors, res *mbResidual) error {
	res.reset()

	for comp := range d.mbPlanes {
		d.residualPlaneCABAC(ca, mb, n, res.plane(comp), comp)
	}

	if mb.cbpChroma == 0 {
		if ca.err {
			return errInvalidf("truncated residual")
		}

		return nil
	}

	for comp := range 2 {
		if ca.decision(cbfCtxBase[3]+d.cbfIncDC(n, mb, 2<<comp, false)) == 0 {
			continue
		}

		mb.cbfDC |= 2 << comp

		d.residualCABAC(ca, res.chromaDC[comp][:], d.chromaDCScan(), 3, d.chromaBlocks)
	}

	if mb.cbpChroma == 2 {
		for comp := range 2 {
			for blk := range d.chromaBlocks {
				x, y := blk%2*4, blk/2*4

				if ca.decision(cbfCtxBase[4]+d.cbfIncChroma(n, addr, mb, x, y, comp)) == 0 {
					continue
				}

				mb.nz[16+comp*16+blk] = 1

				d.residualCABAC(ca, res.chroma[comp][blk][:], d.scan4x4[1:], 4, 15)
			}
		}
	}

	if ca.err {
		return errInvalidf("truncated residual")
	}

	return nil
}

// bMbTypeCABAC is the B slice branch of Table 9-37.
func (d *Decoder) bMbTypeCABAC(ca *cabac, n *neighbors) (uint32, bool) {
	inc := 0

	if n.a != mbUnavailable && !d.mbs[n.a].skipped && d.mbs[n.a].typ != mbTypeBDirect {
		inc++
	}

	if n.b != mbUnavailable && !d.mbs[n.b].skipped && d.mbs[n.b].typ != mbTypeBDirect {
		inc++
	}

	if ca.decision(ctxMbTypeB+inc) == 0 {
		return 0, false
	}

	if ca.decision(ctxMbTypeB+3) == 0 {
		return 1 + ca.decision(ctxMbTypeB+5), false
	}

	bits := ca.decision(ctxMbTypeB+4) << 3
	bits += ca.decision(ctxMbTypeB+5) << 2
	bits += ca.decision(ctxMbTypeB+5) << 1
	bits += ca.decision(ctxMbTypeB + 5)

	switch {
	case bits < 8:
		return bits + 3, false
	case bits == 13:
		return 0, true
	case bits == 14:
		return 11, false
	case bits == 15:
		return 22, false
	}

	bits = bits<<1 + ca.decision(ctxMbTypeB+5)

	return bits - 4, false
}

// bSubTypeCABAC is the B slice branch of Table 9-38.
func (d *Decoder) bSubTypeCABAC(ca *cabac) uint8 {
	if ca.decision(ctxSubMbTypeB+0) == 0 {
		return 0
	}

	if ca.decision(ctxSubMbTypeB+1) == 0 {
		return uint8(1 + ca.decision(ctxSubMbTypeB+3))
	}

	t := uint32(3)

	if ca.decision(ctxSubMbTypeB+2) != 0 {
		if ca.decision(ctxSubMbTypeB+3) != 0 {
			return uint8(11 + ca.decision(ctxSubMbTypeB+3))
		}

		t += 4
	}

	t += 2 * ca.decision(ctxSubMbTypeB+3)
	t += ca.decision(ctxSubMbTypeB + 3)

	return uint8(t)
}

func (d *Decoder) bReaderCABAC(ca *cabac, n *neighbors, addr int32) bReader {
	return bReader{
		refIdx: func(x, y, curBlk, numRef, list int) int8 {
			return d.refIdxCABAC(ca, n, addr, x, y, curBlk, numRef, list)
		},
		mvd: func(x, y, w, h, curBlk, list int) [2]int16 {
			var v [2]int16

			v[0] = d.mvdCABAC(ca, n, addr, x, y, curBlk, 0, list)
			v[1] = d.mvdCABAC(ca, n, addr, x, y, curBlk, 1, list)

			d.storeMVD(addr, x, y, w, h, list, v)

			return v
		},
		subTyp: func(i int) (uint8, error) {
			return d.bSubTypeCABAC(ca), nil
		},
	}
}

func (d *Decoder) fieldFlagInc(addr int32) int {
	inc := 0
	pair := addr / 2
	w := d.mbWidth

	if d.mbPos[pair].col != 0 {
		if a := d.available(addr, (pair-1)*2); a != mbUnavailable && d.mbs[a].field {
			inc++
		}
	}

	if pair >= w {
		if b := d.available(addr, (pair-w)*2); b != mbUnavailable && d.mbs[b].field {
			inc++
		}
	}

	return inc
}
