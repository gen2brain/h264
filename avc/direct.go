package avc

const (
	colOneToOne = iota
	colFrmToFld
	colFldToFrm
)

// colocated is the macroblock mapping of 8.4.1.2.1, Table 8-8.
type colocated struct {
	pic  *Picture
	base int
	mode int
}

func (d *Decoder) setColocated(r refPic) {
	d.col = colocated{}
	d.colShort = r.status == refShortTerm

	e := r.frame
	if e == nil || e.pic == nil {
		return
	}

	frame := e.pic
	half := len(frame.col) / 2

	switch {
	case d.fieldPic && frame.fieldCoded:
		d.col = colocated{pic: frame, base: r.parity * half, mode: colOneToOne}
	case d.fieldPic:
		d.col = colocated{pic: frame, mode: colFrmToFld}
	case frame.fieldCoded:
		p := parTop
		if abs32(e.field[parBot].poc-d.curPOC) < abs32(e.field[parTop].poc-d.curPOC) {
			p = parBot
		}

		d.col = colocated{pic: frame, base: p * half, mode: colFldToFrm}
	default:
		d.col = colocated{pic: frame, mode: colOneToOne}
	}
}

func (d *Decoder) colBlock(x, y int) (mvInfo, bool) {
	c := &d.col
	if c.pic == nil || c.pic.col == nil {
		return mvInfo{}, false
	}

	if d.direct8x8 {
		x, y = x/8*12, y/8*12
	}

	w := int32(c.pic.colW)
	mbx, mby := d.mbCol, d.mbRow

	var mbAddr int32

	yM := y

	switch c.mode {
	case colFrmToFld:
		mbAddr = 2*w*mby + mbx + w*int32(y/8)
		yM = 2 * y % 16
	case colFldToFrm:
		mbAddr = w*(mby/2) + mbx
		yM = 8*int(mby%2) + 4*(y/8)
	default:
		mbAddr = mby*w + mbx
	}

	i := c.base + int(mbAddr)*16 + int(blk4x4Idx[yM/4][x/4])
	if i < 0 || i+1 > len(c.pic.col) {
		return mvInfo{}, false
	}

	return c.pic.col[i], true
}

// spatialDirectBase is the macroblock-level part of 8.4.1.2.2.
func (d *Decoder) spatialDirectBase(n *neighbors, addr int32) (refIdx [2]int8, mv [2][2]int16, zero bool) {
	var na, nb, nc mvInfo

	d.mvNeighbor(&na, n, addr, -1, 0, 0)
	d.mvNeighbor(&nb, n, addr, 0, -1, 0)

	okC := d.mvNeighbor(&nc, n, addr, 16, -1, 0)
	if !okC {
		d.mvNeighbor(&nc, n, addr, -1, -1, 0)
	}

	for l := range 2 {
		refIdx[l] = minPositive(na.refIdx[l], minPositive(nb.refIdx[l], nc.refIdx[l]))
	}

	if refIdx[0] < 0 && refIdx[1] < 0 {
		refIdx[0], refIdx[1] = 0, 0
		zero = true

		return refIdx, mv, zero
	}

	for l := range 2 {
		if refIdx[l] >= 0 {
			mv[l] = d.predMV(n, addr, 0, 0, 16, 16, refIdx[l], 0, l)
		}
	}

	return refIdx, mv, zero
}

func (d *Decoder) colZero(addr int32, x, y int) bool {
	if !d.colShort {
		return false
	}

	c, ok := d.colBlock(x, y)
	if !ok {
		return false
	}

	l := 0
	if c.refIdx[0] < 0 {
		l = 1
	}

	if c.refIdx[l] != 0 {
		return false
	}

	return c.mv[l][0] >= -1 && c.mv[l][0] <= 1 && c.mv[l][1] >= -1 && c.mv[l][1] <= 1
}

// directSpatial is 8.4.1.2.2 applied over one region of the macroblock.
func (d *Decoder) directSpatial(addr int32, n *neighbors, x, y, w, h int) {
	refIdx, mv, zero := d.spatialDirectBase(n, addr)

	for j := y; j < y+h; j += 4 {
		for i := x; i < x+w; i += 4 {
			m := mvInfo{refIdx: refIdx}

			if !zero {
				m.mv = mv

				if d.colZero(addr, i, j) {
					for l := range 2 {
						if refIdx[l] == 0 {
							m.mv[l] = [2]int16{}
						}
					}
				}
			}

			for l := range 2 {
				m.ref[l] = d.refIdent(m.refIdx[l], l)
			}

			d.mvs[int(addr)*16+int(blk4x4Idx[j/4][i/4])] = m

			d.predictPart(addr, i, j, 4, 4, m)
		}
	}
}

// directTemporal is 8.4.1.2.3.
func (d *Decoder) directTemporal(addr int32, x, y, w, h int) {
	step := 4
	if d.direct8x8 {
		step = 8
	}

	for j := y; j < y+h; j += step {
		for i := x; i < x+w; i += step {
			m := d.temporalAt(addr, i, j)

			for jj := j; jj < j+step; jj += 4 {
				for ii := i; ii < i+step; ii += 4 {
					d.mvs[int(addr)*16+int(blk4x4Idx[jj/4][ii/4])] = m
				}
			}

			d.predictPart(addr, i, j, step, step, m)
		}
	}
}

func (d *Decoder) temporalAt(addr int32, x, y int) mvInfo {
	m := mvInfo{refIdx: [2]int8{0, 0}}

	c, ok := d.colBlock(x, y)
	if !ok {
		m.ref[0] = d.refIdent(0, 0)
		m.ref[1] = d.refIdent(0, 1)

		return m
	}

	l := 0
	if c.refIdx[0] < 0 {
		l = 1
	}

	if c.refIdx[l] < 0 {
		m.ref[0] = d.refIdent(0, 0)
		m.ref[1] = d.refIdent(0, 1)

		return m
	}

	mvCol := c.mv[l]

	switch d.col.mode {
	case colFrmToFld:
		mvCol[1] /= 2
	case colFldToFrm:
		mvCol[1] *= 2
	}

	m.refIdx[0] = d.listIndexOf(0, c.ref[l])
	if m.refIdx[0] < 0 {
		m.refIdx[0] = 0
	}

	m.ref[0] = d.refIdent(m.refIdx[0], 0)
	m.ref[1] = d.refIdent(0, 1)

	var tmp refPic

	if d.refEntry(&tmp, 0, m.refIdx[0]).status == refLongTerm {
		m.mv[0] = mvCol

		return m
	}

	dsf, ok := distScaleFactor(d.curPOC, d.refPOC(m.refIdx[0], 0), d.refPOC(0, 1))
	if !ok {
		m.mv[0] = mvCol

		return m
	}

	m.mv[0] = [2]int16{
		int16((dsf*int32(mvCol[0]) + 128) >> 8),
		int16((dsf*int32(mvCol[1]) + 128) >> 8),
	}

	m.mv[1] = [2]int16{m.mv[0][0] - mvCol[0], m.mv[0][1] - mvCol[1]}

	return m
}

// listIndexOf is MapColToList0 of 8.4.1.2.3.
func (d *Decoder) listIndexOf(list int, ref int32) int8 {
	frame := identFrame(ref)

	var tmp refPic

	for i := range d.refListLen(list) {
		e := d.refEntry(&tmp, list, int8(i))
		if e.frame == nil || e.pic == nil {
			continue
		}

		switch d.col.mode {
		case colFrmToFld:
			if e.frame.id == frame && e.parity == d.bottom {
				return int8(i)
			}
		case colFldToFrm:
			if e.frame.id == frame {
				return int8(i)
			}
		default:
			if e.ident() == ref {
				return int8(i)
			}
		}
	}

	return -1
}

func (d *Decoder) decodeBSkip(addr int32, mb *mbInfo, qpY int32) {
	*mb = mbInfo{sliceID: d.sliceID, typ: mbTypeBSkip, qpY: int8(qpY), field: d.curField}

	n := d.mbNeighbors(addr)

	d.clearMV(addr, 0, 0, 16, 16)

	if d.directSpatialMV {
		d.directSpatial(addr, &n, 0, 0, 16, 16)

		return
	}

	d.directTemporal(addr, 0, 0, 16, 16)
}
