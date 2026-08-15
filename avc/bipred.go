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

// refEntry is 8.4.2.1.
func (d *Decoder) refEntry(list int, idx int8) refPic {
	l := d.refList(list)

	if !d.mbaff || !d.curField {
		if int(idx) < 0 || int(idx) >= len(l) {
			return refPic{}
		}

		return l[idx]
	}

	i := int(idx) / 2
	if i < 0 || i >= len(l) || l[i].frame == nil {
		return refPic{}
	}

	parity := d.mbParity
	if idx%2 == 1 {
		parity = 1 - parity
	}

	return fieldRefPic(l[i].frame, parity, d.mbParity)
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

func (d *Decoder) refPicture(list int, idx int8) *Picture {
	return d.refEntry(list, idx).pic
}

// predictPart runs the prediction of 8.4.2 for one partition.
func (d *Decoder) predictPart(addr int32, x, y, w, h int, m mvInfo) {
	cur := d.lay.pic

	px := d.lay.x + x
	py := d.lay.y + y

	have0 := m.refIdx[0] >= 0 && d.refPicture(0, m.refIdx[0]) != nil
	have1 := m.refIdx[1] >= 0 && d.refPicture(1, m.refIdx[1]) != nil

	if !have0 && !have1 {
		return
	}

	if have0 != have1 {
		list := 0
		if have1 {
			list = 1
		}

		d.motionCompensate(addr, x, y, w, h, m.mv[list], m.refIdx[list], list, false)

		return
	}

	var b0, b1 [16 * 16]int32

	d.predictLuma(&b0, addr, x, y, w, h, m.mv[0], m.refIdx[0], 0)
	d.predictLuma(&b1, addr, x, y, w, h, m.mv[1], m.refIdx[1], 1)

	w0, w1, o0, o1, logWD := d.biWeights(m.refIdx[0], m.refIdx[1], false)

	combine(b0[:], b1[:], w, w, h, w0, w1, o0, o1, logWD)

	writeBlock(cur.Y, py*cur.StrideY+px, cur.StrideY, b0[:], w, w, h, 255)

	if cur.WidthC == 0 {
		return
	}

	cw, ch := w/2, h/2
	cxp, cyp := px/2, py/2

	for comp := range 2 {
		d.predictChroma(&b0, addr, x, y, w, h, m.mv[0], m.refIdx[0], 0, comp)
		d.predictChroma(&b1, addr, x, y, w, h, m.mv[1], m.refIdx[1], 1, comp)

		w0, w1, o0, o1, logWD = d.biWeightsChroma(m.refIdx[0], m.refIdx[1], comp)

		combine(b0[:], b1[:], cw, cw, ch, w0, w1, o0, o1, logWD)

		dst := cur.Cb
		if comp == 1 {
			dst = cur.Cr
		}

		writeBlock(dst, cyp*cur.StrideC+cxp, cur.StrideC, b0[:], cw, cw, ch, 255)
	}
}

func combine(a, b []int32, stride, w, h int, w0, w1, o0, o1 int32, logWD uint32) {
	for j := range h {
		ra, rb := a[j*stride:], b[j*stride:]

		for i := range w {
			ra[i] = (ra[i]*w0 + rb[i]*w1 + 1<<logWD) >> (logWD + 1)
			ra[i] += (o0 + o1 + 1) >> 1
		}
	}
}

// biWeights is 8.4.2.3.1.
func (d *Decoder) biWeights(r0, r1 int8, chroma bool) (w0, w1, o0, o1 int32, logWD uint32) {
	switch d.bipredIDC {
	case 1:
		if int(r0) < len(d.weightL0) && int(r1) < len(d.weightL1) {
			a, b := &d.weightL0[r0], &d.weightL1[r1]

			return a.lumaWeight, b.lumaWeight, a.lumaOffset, b.lumaOffset, d.lumaDenom
		}
	case 2:
		return d.implicitWeights(r0, r1)
	}

	return 1, 1, 0, 0, 0
}

func (d *Decoder) biWeightsChroma(r0, r1 int8, comp int) (w0, w1, o0, o1 int32, logWD uint32) {
	switch d.bipredIDC {
	case 1:
		if int(r0) < len(d.weightL0) && int(r1) < len(d.weightL1) {
			a, b := &d.weightL0[r0], &d.weightL1[r1]

			return a.chromaWeight[comp], b.chromaWeight[comp],
				a.chromaOffset[comp], b.chromaOffset[comp], d.chromaDenom
		}
	case 2:
		return d.implicitWeights(r0, r1)
	}

	return 1, 1, 0, 0, 0
}

func (d *Decoder) implicitWeights(r0, r1 int8) (w0, w1, o0, o1 int32, logWD uint32) {
	a, b := d.refEntry(0, r0), d.refEntry(1, r1)
	if a.pic == nil || b.pic == nil {
		return 32, 32, 0, 0, 5
	}

	e0, e1 := &a, &b

	if e0.status == refLongTerm || e1.status == refLongTerm {
		return 32, 32, 0, 0, 5
	}

	td := clip3(-128, 127, e1.poc-e0.poc)
	if td == 0 {
		return 32, 32, 0, 0, 5
	}

	tb := clip3(-128, 127, d.curPOC-e0.poc)
	tx := (16384 + abs32(td)/2) / td
	dsf := clip3(-1024, 1023, (tb*tx+32)>>6)

	if dsf>>2 < -64 || dsf>>2 > 128 {
		return 32, 32, 0, 0, 5
	}

	w1 = dsf >> 2

	return 64 - w1, w1, 0, 0, 5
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
