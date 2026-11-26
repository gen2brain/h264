package avc

const (
	colOneToOne = iota
	colFrmToFld
	colFldToFrm
)

// colocated is the picture 8.4.1.2.1 reads motion from, and which of its
// fields a frame macroblock reads.
type colocated struct {
	pic    *Picture
	base   int
	parity int
}

func (d *Decoder) setColocated(r refPic) {
	d.col = colocated{}
	d.colShort = r.status == refShortTerm

	if r.id == 0 || r.frame == nil {
		return
	}

	frame := r.frame

	if d.separate {
		frame = frame.plane(d.plane)
	}

	parity := r.parity

	// A frame reads whichever field of a two-field picture its own count is
	// nearer, and the bottom when they are equally near.
	if !d.fieldPic && (frame.fieldCoded || frame.pairCoded) {
		parity = parBot
		if abs32(r.fields[parTop].poc-d.curPOC) < abs32(r.fields[parBot].poc-d.curPOC) {
			parity = parTop
		}
	}

	d.col = colocated{pic: frame, parity: parity}

	if frame.fieldCoded {
		d.col.base = parity * (len(frame.col) / 2)
	}
}

// fieldMB reports a macroblock coded as a field, which is every macroblock of
// a field picture and the pairs an MBAFF frame codes that way.
func (d *Decoder) fieldMB(addr int32) bool {
	return d.fieldPic || d.mbaff && d.mbs[addr].field
}

// frameRow is the luma row of the frame that row y of the current macroblock
// holds. Two pictures of different structure are compared there.
func (d *Decoder) frameRow(addr int32, y int) int {
	switch {
	case d.fieldPic:
		return 32*int(d.mbRow) + d.bottom + 2*y
	case !d.mbaff:
		return 16*int(d.mbRow) + y
	case d.mbs[addr].field:
		return 32*(int(d.mbRow)/2) + int(addr%2) + 2*y
	}

	return 32*(int(d.mbRow)/2) + 16*int(addr%2) + y
}

// colFieldMB reports the co-located macroblock at frame row fr as one coded as
// a field.
func (d *Decoder) colFieldMB(fr int) bool {
	c := &d.col

	switch {
	case c.pic.fieldCoded:
		return true
	case !c.pic.pairCoded:
		return false
	}

	return c.pic.colField[2*(int32(fr/32)*int32(c.pic.colW)+d.mbCol)]
}

// colMode is vertMvScale of Table 8-8: the two pictures agree, or one of them
// counts rows twice as fast as the other.
func (d *Decoder) colMode(addr int32) int {
	if d.col.pic == nil {
		return colOneToOne
	}

	cur := d.fieldMB(addr)

	col := d.colFieldMB(d.frameRow(addr, 0))
	if cur == col {
		return colOneToOne
	}

	if cur {
		return colFrmToFld
	}

	return colFldToFrm
}

// colBlock is the co-located block of 8.4.1.2.1 and Table 8-8, derived by
// taking the block to a frame row and reading whatever the other picture put
// there.
func (d *Decoder) colBlock(addr int32, x, y int) (mvInfo, bool) {
	c := &d.col
	if c.pic == nil || c.pic.col == nil {
		return mvInfo{}, false
	}

	if d.direct8x8 {
		x, y = x/8*12, y/8*12
	}

	w := int32(c.pic.colW)
	fr := d.frameRow(addr, y)

	var (
		mbAddr int32
		yM     int
		base   = c.base
	)

	switch {
	case c.pic.fieldCoded:
		// A field macroblock predicts from the field of the same parity; a
		// frame macroblock from whichever field the slice chose.
		if d.mbaff && d.mbs[addr].field {
			base = int(addr%2) * (len(c.pic.col) / 2)
		}

		fy := fr / 2
		mbAddr = int32(fy/16)*w + d.mbCol
		yM = fy % 16
	case c.pic.pairCoded:
		pair := int32(fr/32)*w + d.mbCol

		if c.pic.colField[2*pair] {
			par := c.parity
			if d.fieldMB(addr) {
				par = d.curParity(addr)
			}

			mbAddr = 2*pair + int32(par)
			yM = fr % 32 / 2
		} else {
			mbAddr = 2*pair + int32(fr%32/16)
			yM = fr % 16
		}
	default:
		mbAddr = int32(fr/16)*w + d.mbCol
		yM = fr % 16
	}

	i := base + int(mbAddr)*16 + int(blk4x4Idx[yM/4][x/4])
	if i < 0 || i >= len(c.pic.col) {
		return mvInfo{}, false
	}

	return c.pic.col[i], true
}

// curParity is the field the current macroblock belongs to.
func (d *Decoder) curParity(addr int32) int {
	if d.fieldPic {
		return d.bottom
	}

	return int(addr % 2)
}

// spatialDirectBase is the macroblock-level part of 8.4.1.2.2.
func (d *Decoder) spatialDirectBase(n *neighbors, addr int32) (refIdx [2]int8, mv [2][2]int16, zero bool) {
	var na, nb, nc mvInfo

	okA := d.mvNeighbor(&na, n, addr, -1, 0, 0)
	okB := d.mvNeighbor(&nb, n, addr, 0, -1, 0)

	okC := d.mvNeighbor(&nc, n, addr, 16, -1, 0)
	if !okC {
		okC = d.mvNeighbor(&nc, n, addr, -1, -1, 0)
	}

	for l := range 2 {
		refIdx[l] = minPositive(na.refIdx[l], minPositive(nb.refIdx[l], nc.refIdx[l]))
	}

	if refIdx[0] < 0 && refIdx[1] < 0 {
		refIdx[0], refIdx[1] = 0, 0
		zero = true

		return refIdx, mv, zero
	}

	pb, pc := &nb, &nc
	if !okB && !okC && okA {
		pb, pc = &na, &na
	}

	for l := range 2 {
		if refIdx[l] >= 0 {
			mv[l] = medianMV(&na, pb, pc, refIdx[l], l)
		}
	}

	return refIdx, mv, zero
}

func (d *Decoder) colZero(addr int32, x, y int) bool {
	if !d.colShort {
		return false
	}

	c, ok := d.colBlock(addr, x, y)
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
	d.waitCol(addr)

	refIdx, mv, zero := d.spatialDirectBase(n, addr)

	// direct_8x8_inference_flag makes colZero read the corner of each 8x8, so
	// the four blocks of one share a vector and are predicted together.
	step := 4
	if d.direct8x8 {
		step = 8
	}

	merge := step == 8 && w == 16 && h == 16

	var parts [4]mvInfo

	for j := y; j < y+h; j += step {
		for i := x; i < x+w; i += step {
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

			for jj := j; jj < j+step; jj += 4 {
				for ii := i; ii < i+step; ii += 4 {
					d.mvs[int(addr)*16+int(blk4x4Idx[jj/4][ii/4])] = m
				}
			}

			if merge {
				parts[(j-y)/8*2+(i-x)/8] = m

				continue
			}

			d.predictPart(addr, i, j, step, step, m)
		}
	}

	if merge {
		d.predictQuads(addr, x, y, &parts)
	}
}

func (d *Decoder) predictQuads(addr int32, x, y int, p *[4]mvInfo) {
	switch {
	case p[0].equal(&p[1]) && p[0].equal(&p[2]) && p[0].equal(&p[3]):
		d.predictPart(addr, x, y, 16, 16, p[0])
	case p[0].equal(&p[1]) && p[2].equal(&p[3]):
		d.predictPart(addr, x, y, 16, 8, p[0])
		d.predictPart(addr, x, y+8, 16, 8, p[2])
	case p[0].equal(&p[2]) && p[1].equal(&p[3]):
		d.predictPart(addr, x, y, 8, 16, p[0])
		d.predictPart(addr, x+8, y, 8, 16, p[1])
	default:
		for k := range 4 {
			d.predictPart(addr, x+k%2*8, y+k/2*8, 8, 8, p[k])
		}
	}
}

// directTemporal is 8.4.1.2.3.
func (d *Decoder) directTemporal(addr int32, x, y, w, h int) {
	d.waitCol(addr)

	step := 4
	if d.direct8x8 {
		step = 8
	}

	merge := step == 8 && w == 16 && h == 16

	var parts [4]mvInfo

	for j := y; j < y+h; j += step {
		for i := x; i < x+w; i += step {
			m := d.temporalAt(addr, i, j)

			for jj := j; jj < j+step; jj += 4 {
				for ii := i; ii < i+step; ii += 4 {
					d.mvs[int(addr)*16+int(blk4x4Idx[jj/4][ii/4])] = m
				}
			}

			if merge {
				parts[(j-y)/8*2+(i-x)/8] = m

				continue
			}

			d.predictPart(addr, i, j, step, step, m)
		}
	}

	if merge {
		d.predictQuads(addr, x, y, &parts)
	}
}

func (d *Decoder) temporalAt(addr int32, x, y int) mvInfo {
	m := mvInfo{refIdx: [2]int8{0, 0}}

	c, ok := d.colBlock(addr, x, y)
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

	switch d.colMode(addr) {
	case colFrmToFld:
		mvCol[1] /= 2
	case colFldToFrm:
		mvCol[1] *= 2
	}

	m.refIdx[0] = d.listIndexOf(addr, 0, c.ref[l])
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

	curPOC := d.curPOC
	colPOC := d.refPOC(0, 1)
	if d.mbaff && d.mbs[addr].field {
		if d.mbParity == parBot {
			curPOC = d.pocBot
		} else {
			curPOC = d.pocTop
		}
	}
	dsf, ok := distScaleFactor(curPOC, d.refPOC(m.refIdx[0], 0), colPOC)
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
func (d *Decoder) listIndexOf(addr int32, list int, ref int32) int8 {
	frame := identFrame(ref)

	// The parity a Frm_To_Fld entry must match is the current field's: the
	// picture's for a field picture, the macroblock's for a field pair.
	parity := d.bottom
	if d.mbaff {
		parity = d.mbParity
	}

	var tmp refPic

	for i := range d.refListLen(list) {
		e := d.refEntry(&tmp, list, int8(i))
		if e.id == 0 || e.pic == nil {
			continue
		}

		switch d.colMode(addr) {
		case colFrmToFld:
			if e.id == frame && e.parity == parity {
				return int8(i)
			}
		case colFldToFrm:
			if e.id == frame {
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
