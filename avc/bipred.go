package avc

const (
	predL0 = iota
	predL1
	predBi
	predDirect
)

var bPredPairs = [9][2]int{
	{predL0, predL0}, {predL1, predL1}, {predL0, predL1}, {predL1, predL0},
	{predL0, predBi}, {predL1, predBi}, {predBi, predL0}, {predBi, predL1},
	{predBi, predBi},
}

var bSubShape = [13]int{3, 0, 0, 0, 1, 2, 1, 2, 1, 2, 3, 3, 3}

var bSubMode = [13]int{
	predDirect, predL0, predL1, predBi,
	predL0, predL0, predL1, predL1, predBi, predBi,
	predL0, predL1, predBi,
}

func minPositive(a, b int8) int8 {
	if a < 0 {
		return b
	}

	if b < 0 {
		return a
	}

	return min(a, b)
}

func (d *Decoder) refList(list int) []refPic {
	if list == 1 {
		return d.list1
	}

	return d.list
}

// refEntry is 8.4.2.1. A field macroblock of a pair predicts from a field of
// the frame the list names, which is built in tmp; every other case addresses
// the list itself.
func (d *Decoder) refEntry(tmp *refPic, list int, idx int8) *refPic {
	l := d.refList(list)

	if !d.mbaff || !d.curField {
		if int(idx) < 0 || int(idx) >= len(l) {
			*tmp = refPic{}

			return tmp
		}

		return &l[idx]
	}

	i := int(idx) / 2
	if i < 0 || i >= len(l) || l[i].id == 0 {
		*tmp = refPic{}

		return tmp
	}

	parity := d.mbParity
	if idx%2 == 1 {
		parity = 1 - parity
	}

	*tmp = l[i].asField(parity, d.mbParity)

	return tmp
}

// numRefIdx is 7.4.5.1.
func (d *Decoder) numRefIdx(h *SliceHeader, list int) int {
	n := int(h.NumRefIdxL0ActiveMinus1) + 1
	if list == 1 {
		n = int(h.NumRefIdxL1ActiveMinus1) + 1
	}

	if d.mbaff && d.curField {
		n *= 2
	}

	return n
}

func (d *Decoder) refListLen(list int) int {
	n := len(d.refList(list))
	if d.mbaff && d.curField {
		n *= 2
	}

	return n
}

// predictPart runs the prediction of 8.4.2 for one partition.
func (d *Decoder) predictPart(addr int32, x, y, w, h int, m mvInfo) {
	if d.lay.pic.Y16 != nil {
		d.predictPartWide(addr, x, y, w, h, m)
		return
	}
	d.predictPart8(addr, x, y, w, h, m)
}

func (d *Decoder) predictPart8(addr int32, x, y, w, h int, m mvInfo) {
	cur := d.lay.pic

	px := d.lay.x + x
	py := d.lay.y + y

	var e0, e1 refPic

	r0 := d.refEntry(&e0, 0, m.refIdx[0])
	r1 := d.refEntry(&e1, 1, m.refIdx[1])

	have0 := m.refIdx[0] >= 0 && r0.pic != nil
	have1 := m.refIdx[1] >= 0 && r1.pic != nil

	if !have0 && !have1 {
		d.zeroPart(x, y, w, h)

		return
	}

	if have0 != have1 {
		list, r := 0, r0
		if have1 {
			list, r = 1, r1
		}

		d.motionCompensate(r, x, y, w, h, m.mv[list], m.refIdx[list], list)

		return
	}

	d.waitRef(r0, y, h, m.mv[0][1])
	d.waitRef(r1, y, h, m.mv[1][1])

	b0, b1 := &d.mcB0, &d.mcB1

	d.predictLuma(r0, b0[:], 0, w, x, y, w, h, m.mv[0])
	d.predictLuma(r1, b1[:], 0, w, x, y, w, h, m.mv[1])

	var wt biWeight

	d.biWeights(&wt, m.refIdx[0], m.refIdx[1])

	combine(cur.Y[py*cur.StrideY+px:], cur.StrideY, b0, b1, w, h, &wt)

	if cur.WidthC == 0 {
		return
	}

	var wc [2]biWeight

	d.biWeightsChroma(&wc, m.refIdx[0], m.refIdx[1])

	if d.chromaArrayType == 3 {
		for comp := range 2 {
			d.predictLuma444(r0, b0[:], w, x, y, w, h, m.mv[0], comp)
			d.predictLuma444(r1, b1[:], w, x, y, w, h, m.mv[1], comp)

			dst := cur.Cb
			if comp == 1 {
				dst = cur.Cr
			}

			combine(dst[py*cur.StrideC+px:], cur.StrideC, b0, b1, w, h, &wc[comp])
		}

		return
	}

	cw, ch := w>>d.subWShift, h>>d.subHShift
	cxp, cyp := px>>d.subWShift, py>>d.subHShift

	var g0, g1 mcPart

	d.chromaGeom(&g0, r0, cxp, cyp, cw, ch, m.mv[0])
	d.chromaGeom(&g1, r1, cxp, cyp, cw, ch, m.mv[1])

	for comp := range 2 {
		g0.src, g1.src = r0.pic.Cb, r1.pic.Cb
		if comp == 1 {
			g0.src, g1.src = r0.pic.Cr, r1.pic.Cr
		}

		predChroma(&d.mc, b0[:], 0, cw, &g0)
		predChroma(&d.mc, b1[:], 0, cw, &g1)

		dst := cur.Cb
		if comp == 1 {
			dst = cur.Cr
		}

		combine(dst[cyp*cur.StrideC+cxp:], cur.StrideC, b0, b1, cw, ch, &wc[comp])
	}
}

func (d *Decoder) predictPartWide(addr int32, x, y, w, h int, m mvInfo) {
	cur := d.lay.pic
	px, py := d.lay.x+x, d.lay.y+y
	var e0, e1 refPic
	r0 := d.refEntry(&e0, 0, m.refIdx[0])
	r1 := d.refEntry(&e1, 1, m.refIdx[1])
	have0 := m.refIdx[0] >= 0 && r0.pic != nil
	have1 := m.refIdx[1] >= 0 && r1.pic != nil
	if !have0 && !have1 {
		d.zeroPart(x, y, w, h)
		return
	}
	if have0 != have1 {
		list, r := 0, r0
		if have1 {
			list, r = 1, r1
		}
		d.motionCompensate(r, x, y, w, h, m.mv[list], m.refIdx[list], list)
		return
	}
	d.waitRef(r0, y, h, m.mv[0][1])
	d.waitRef(r1, y, h, m.mv[1][1])

	b0, b1 := &d.mcB016, &d.mcB116
	d.predictLumaWide(r0, b0[:], 0, w, x, y, w, h, m.mv[0])
	d.predictLumaWide(r1, b1[:], 0, w, x, y, w, h, m.mv[1])
	var wt biWeight
	d.biWeights(&wt, m.refIdx[0], m.refIdx[1])
	combineWide(cur.Y16[py*cur.StrideY+px:], cur.StrideY, b0, b1, w, h, &wt)
	if cur.WidthC == 0 {
		return
	}
	var wc [2]biWeight
	d.biWeightsChroma(&wc, m.refIdx[0], m.refIdx[1])
	if d.chromaArrayType == 3 {
		for comp := range 2 {
			d.predictLuma444Wide(r0, b0[:], w, x, y, w, h, m.mv[0], comp)
			d.predictLuma444Wide(r1, b1[:], w, x, y, w, h, m.mv[1], comp)
			dst := cur.Cb16
			if comp == 1 {
				dst = cur.Cr16
			}
			combineWide(dst[py*cur.StrideC+px:], cur.StrideC, b0, b1, w, h, &wc[comp])
		}
		return
	}
	cw, ch := w>>d.subWShift, h>>d.subHShift
	cxp, cyp := px>>d.subWShift, py>>d.subHShift
	var g0, g1 mcPart16
	d.chromaGeomWide(&g0, r0, cxp, cyp, cw, ch, m.mv[0])
	d.chromaGeomWide(&g1, r1, cxp, cyp, cw, ch, m.mv[1])
	for comp := range 2 {
		g0.src, g1.src = r0.pic.Cb16, r1.pic.Cb16
		if comp == 1 {
			g0.src, g1.src = r0.pic.Cr16, r1.pic.Cr16
		}
		predChromaWide(&d.mc, b0[:], 0, cw, &g0)
		predChromaWide(&d.mc, b1[:], 0, cw, &g1)
		dst := cur.Cb16
		if comp == 1 {
			dst = cur.Cr16
		}
		combineWide(dst[cyp*cur.StrideC+cxp:], cur.StrideC, b0, b1, cw, ch, &wc[comp])
	}
}

// biWeights is 8.4.2.3.1.
func (d *Decoder) biWeights(wt *biWeight, r0, r1 int8) {
	*wt = biWeight{w0: 1, w1: 1, maxVal: d.maxY}

	switch d.bipredIDC {
	case 1:
		if int(r0) < len(d.weightL0) && int(r1) < len(d.weightL1) {
			a, b := &d.weightL0[r0], &d.weightL1[r1]

			wt.w0, wt.w1 = a.lumaWeight, b.lumaWeight
			wt.o0, wt.o1 = a.lumaOffset, b.lumaOffset
			wt.logWD = d.lumaDenom
		}
	case 2:
		d.implicitWeights(wt, r0, r1)
	}
}

// biWeightsChroma is 8.4.2.3.1 for both chroma components, which the implicit
// and default modes weight alike and only the explicit one separates.
func (d *Decoder) biWeightsChroma(wt *[2]biWeight, r0, r1 int8) {
	wt[0] = biWeight{w0: 1, w1: 1, maxVal: d.maxC}

	switch d.bipredIDC {
	case 1:
		if int(r0) < len(d.weightL0) && int(r1) < len(d.weightL1) {
			a, b := &d.weightL0[r0], &d.weightL1[r1]

			wt[1] = wt[0]

			for comp := range wt {
				wt[comp].w0, wt[comp].w1 = a.chromaWeight[comp], b.chromaWeight[comp]
				wt[comp].o0, wt[comp].o1 = a.chromaOffset[comp], b.chromaOffset[comp]
				wt[comp].logWD = d.chromaDenom
			}

			return
		}
	case 2:
		d.implicitWeights(&wt[0], r0, r1)
	}

	wt[1] = wt[0]
}

const implicitBias = 1000

// implicitWeights is the implicit mode of 8.4.2.3.1.
func (d *Decoder) implicitWeights(wt *biWeight, r0, r1 int8) {
	wt.o0, wt.o1, wt.logWD = 0, 0, 5

	if r0 < 0 || r0 >= 32 || r1 < 0 || r1 >= 32 {
		wt.w0, wt.w1 = 32, 32

		return
	}

	m := 0
	if d.mbaff && d.curField {
		m = 1 + d.mbParity
	}

	v := d.implicit[m][r0][r1]
	if v == 0 {
		v = int16(d.deriveImplicit(r0, r1) + implicitBias)
		d.implicit[m][r0][r1] = v
	}

	w1 := int32(v) - implicitBias

	wt.w0, wt.w1 = 64-w1, w1
}

func (d *Decoder) deriveImplicit(r0, r1 int8) int32 {
	var ea, eb refPic

	a, b := d.refEntry(&ea, 0, r0), d.refEntry(&eb, 1, r1)
	if a.pic == nil || b.pic == nil {
		return 32
	}

	if a.status == refLongTerm || b.status == refLongTerm {
		return 32
	}

	curPOC := d.curPOC
	if d.mbaff && d.curField {
		curPOC = d.pocTop
		if d.mbParity == parBot {
			curPOC = d.pocBot
		}
	}

	td := clip3(-128, 127, b.poc-a.poc)
	if td == 0 {
		return 32
	}

	tb := clip3(-128, 127, curPOC-a.poc)
	tx := (16384 + abs32(td)/2) / td
	dsf := clip3(-1024, 1023, (tb*tx+32)>>6)

	if dsf>>2 < -64 || dsf>>2 > 128 {
		return 32
	}

	return dsf >> 2
}

// distScaleFactor is the vector scaling of 8.4.1.2.3.
func distScaleFactor(curPOC, poc0, poc1 int32) (int32, bool) {
	td := clip3(-128, 127, poc1-poc0)
	if td == 0 {
		return 0, false
	}

	tb := clip3(-128, 127, curPOC-poc0)
	tx := (16384 + abs32(td)/2) / td

	return clip3(-1024, 1023, (tb*tx+32)>>6), true
}
