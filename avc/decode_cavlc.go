package avc

import "math/bits"

type vlcTable struct {
	bits int
	lut  []uint16
}

func buildVLC(lens, codes []uint8, values []uint8, maxBits int) vlcTable {
	t := vlcTable{bits: maxBits, lut: make([]uint16, 1<<maxBits)}

	for i, l := range lens {
		if l == 0 || int(l) > maxBits {
			continue
		}

		pad := maxBits - int(l)
		base := int(codes[i]) << pad

		for j := range 1 << pad {
			t.lut[base+j] = uint16(values[i])<<5 | uint16(l)
		}
	}

	return t
}

var (
	coeffTokenVLC     [4]vlcTable
	tokenVLC          [19]*vlcTable
	chromaDCTokenVLC  vlcTable
	chroma422DCVLC    vlcTable
	totalZerosVLC     [16]vlcTable
	chromaDCZerosVLC  [3]vlcTable
	chroma422ZerosVLC [7]vlcTable
	runBeforeVLC      [7]vlcTable
)

func init() {
	tokenValues := func(n int) []uint8 {
		v := make([]uint8, n*4)
		for i := range v {
			v[i] = uint8(i)
		}

		return v
	}

	for nc := range 4 {
		var lens, codes []uint8

		for tc := range 17 {
			for t1 := range 4 {
				lens = append(lens, coeffTokenLen[nc][tc][t1])
				codes = append(codes, coeffTokenBits[nc][tc][t1])
			}
		}

		maxBits := 0
		for _, l := range lens {
			if int(l) > maxBits {
				maxBits = int(l)
			}
		}

		coeffTokenVLC[nc] = buildVLC(lens, codes, tokenValues(17), maxBits)
	}

	chromaDCTokenVLC = buildFlat(chromaDCTokenLen[:], chromaDCTokenBits[:], tokenValues(5))
	chroma422DCVLC = buildFlat(chroma422DCTokenLen[:], chroma422DCTokenBits[:], tokenValues(9))

	tokenVLC[0], tokenVLC[1] = &chroma422DCVLC, &chromaDCTokenVLC

	for nC := range 17 {
		switch {
		case nC < 2:
			tokenVLC[nC+2] = &coeffTokenVLC[0]
		case nC < 4:
			tokenVLC[nC+2] = &coeffTokenVLC[1]
		case nC < 8:
			tokenVLC[nC+2] = &coeffTokenVLC[2]
		default:
			tokenVLC[nC+2] = &coeffTokenVLC[3]
		}
	}

	for i := range 15 {
		totalZerosVLC[i+1] = buildRow(totalZerosLen[i][:], totalZerosBits[i][:])
	}

	for i := range 3 {
		chromaDCZerosVLC[i] = buildRow(chromaDCTotalZerosLen[i][:], chromaDCTotalZerosBits[i][:])
	}

	for i := range 7 {
		chroma422ZerosVLC[i] = buildRow(chroma422TotalZerosLen[i][:], chroma422TotalZerosBits[i][:])
	}

	for i := range 7 {
		runBeforeVLC[i] = buildRow(runLen[i][:], runBits[i][:])
	}
}

func buildFlat(lens, codes [][4]uint8, values []uint8) vlcTable {
	var l, c []uint8

	for tc := range lens {
		for t1 := range 4 {
			l = append(l, lens[tc][t1])
			c = append(c, codes[tc][t1])
		}
	}

	maxBits := 0
	for _, x := range l {
		if int(x) > maxBits {
			maxBits = int(x)
		}
	}

	return buildVLC(l, c, values, maxBits)
}

func buildRow(lens, codes []uint8) vlcTable {
	values := make([]uint8, len(lens))
	for i := range values {
		values[i] = uint8(i)
	}

	maxBits := 0

	for _, l := range lens {
		if int(l) > maxBits {
			maxBits = int(l)
		}
	}

	return buildVLC(lens, codes, values, maxBits)
}

type coeffBlock struct {
	level [64]int32
	total int
}

func (d *Decoder) residualBlockCAVLC(c *getBits, b *coeffBlock, nC, maxCoeff int) error {
	clear(b.level[:maxCoeff])

	if c.bitsLeft < 32 {
		c.refill()
	}

	state, left := c.state, c.bitsLeft

	t := tokenVLC[nC+2]

	e := t.lut[state>>(64-uint(t.bits))]
	if e == 0 {
		return errInvalidf("coeff_token")
	}

	state <<= e & 31
	left -= int(e & 31)

	totalCoeff, trailingOnes := int(e>>7), int(e>>5&3)

	b.total = totalCoeff

	if totalCoeff == 0 {
		c.state, c.bitsLeft = state, left

		if left < 0 {
			c.err = true
		}

		return nil
	}

	var level [16]int32

	for i := range trailingOnes {
		level[i] = 1 - 2*int32(state>>63)
		state <<= 1
	}

	left -= trailingOnes

	suffixLength := 0
	if totalCoeff > 10 && trailingOnes < 3 {
		suffixLength = 1
	}

	for i := trailingOnes; i < totalCoeff; i++ {
		if left < 32 {
			c.state, c.bitsLeft = state, left
			c.refill()
			state, left = c.state, c.bitsLeft
		}

		var code int32

		prefix := bits.LeadingZeros64(state)

		if prefix <= 15 {
			state <<= uint(prefix) + 1
			left -= prefix + 1

			suffixSize := suffixLength

			switch {
			case prefix == 14 && suffixLength == 0:
				suffixSize = 4
			case prefix == 15:
				suffixSize = 12
			}

			code = int32(prefix) << suffixLength

			if suffixSize > 0 {
				code += int32(state >> (64 - uint(suffixSize)))
				state <<= uint(suffixSize)
				left -= suffixSize
			}

			if prefix == 15 && suffixLength == 0 {
				code += 15
			}
		} else {
			c.state, c.bitsLeft = state, left

			prefix = c.zeros(32)

			if c.err {
				return errInvalidf("level_prefix")
			}

			code = 15<<suffixLength + int32(c.bits(prefix-3)) + 1<<(prefix-3) - 4096

			if suffixLength == 0 {
				code += 15
			}

			state, left = c.state, c.bitsLeft
		}

		if i == trailingOnes && trailingOnes < 3 {
			code += 2
		}

		if code&1 == 0 {
			level[i] = (code + 2) >> 1
		} else {
			level[i] = (-code - 1) >> 1
		}

		if suffixLength == 0 {
			suffixLength = 1
		}

		if abs32(level[i]) > 3<<(suffixLength-1) && suffixLength < 6 {
			suffixLength++
		}
	}

	if left < 32 {
		c.state, c.bitsLeft = state, left
		c.refill()
		state, left = c.state, c.bitsLeft
	}

	zerosLeft := 0

	if totalCoeff < maxCoeff {
		switch {
		case nC == -1:
			t = &chromaDCZerosVLC[totalCoeff-1]
		case nC == -2:
			t = &chroma422ZerosVLC[totalCoeff-1]
		default:
			t = &totalZerosVLC[totalCoeff]
		}

		e := t.lut[state>>(64-uint(t.bits))]
		if e == 0 {
			return errInvalidf("total_zeros")
		}

		state <<= e & 31
		left -= int(e & 31)
		zerosLeft = int(e >> 5)
	}

	pos := zerosLeft + totalCoeff - 1

	if pos >= maxCoeff {
		return errInvalidf("coefficient position %d in a block of %d", pos, maxCoeff)
	}

	for i := range totalCoeff - 1 {
		b.level[pos] = level[i]
		pos--

		if zerosLeft == 0 {
			continue
		}

		if left < 16 {
			c.state, c.bitsLeft = state, left
			c.refill()
			state, left = c.state, c.bitsLeft
		}

		t := &runBeforeVLC[min(zerosLeft, 7)-1]

		e := t.lut[state>>(64-uint(t.bits))]
		if e == 0 {
			return errInvalidf("run_before")
		}

		state <<= e & 31
		left -= int(e & 31)

		r := int(e >> 5)
		if r > zerosLeft {
			return errInvalidf("run_before %d with %d zeros left", r, zerosLeft)
		}

		zerosLeft -= r
		pos -= r
	}

	b.level[pos] = level[totalCoeff-1]

	c.state, c.bitsLeft = state, left

	if left < 0 {
		c.err = true
	}

	if c.err {
		return errInvalidf("truncated residual block")
	}

	return nil
}

func abs32(v int32) int32 {
	if v < 0 {
		return -v
	}

	return v
}

type planeResidual struct {
	dc   [16]int32
	blk  [16][16]int32
	blk8 [4][64]int32
}

type mbResidual struct {
	luma     planeResidual
	chromaDC [2][8]int32
	chroma   [2][8][16]int32

	ext *[2]planeResidual
}

func (r *mbResidual) plane(i int) *planeResidual {
	if i == 0 {
		return &r.luma
	}

	return &r.ext[i-1]
}

func (r *mbResidual) reset() {
	ext := r.ext

	*r = mbResidual{ext: ext}

	if ext != nil {
		*ext = [2]planeResidual{}
	}
}

func (d *Decoder) decodeSliceDataCAVLC(nal NALUnit, h *SliceHeader) error {
	c := &d.cb

	c.init(nal.RBSP)
	c.skip(h.headerBits)

	qpY := 26 + d.activePPS.PicInitQpMinus26 + h.SliceQpDelta
	if qpY < -d.bdOffsetY || qpY > 51 {
		return errInvalidf("slice quantiser %d", qpY)
	}

	addr := int32(h.FirstMbInSlice)
	if d.mbaff {
		addr *= 2
	}

	total := d.mbWidth * d.mbHeight

	var res mbResidual

	if d.mbPlanes > 1 {
		res.ext = new([2]planeResidual)
	}

	skipTop := int32(-1)
	prevSkipped := false

	for {
		if h.SliceType != SliceI {
			run := c.ue()
			if int64(run) > int64(total) {
				return errInvalidf("mb_skip_run %d", run)
			}

			for range run {
				if addr >= total {
					return errInvalidf("skipped macroblock %d past the end of the picture", addr)
				}

				if d.mbs[addr].sliceID != noSlice {
					return errInvalidf("macroblock %d in two slices", addr)
				}

				if d.mbaff && addr%2 == 0 {
					skipTop = addr
					addr++

					continue
				}

				if skipTop >= 0 {
					d.useFieldMB(d.inferField(skipTop))
					d.decodeSkipPair(skipTop, h, qpY)

					skipTop = -1
				}

				d.decodeSkip(addr, h, qpY, nil)
				d.mbs[addr].skipped = true

				addr++

				d.filterRow(addr)
			}

			prevSkipped = run > 0

			if run > 0 && !c.moreRBSPData() {
				if skipTop >= 0 {
					d.useFieldMB(d.inferField(skipTop))
					d.decodeSkipPair(skipTop, h, qpY)
				}

				return nil
			}
		}

		if addr >= total {
			return errInvalidf("macroblock %d past the end of the picture", addr)
		}

		if d.mbs[addr].sliceID != noSlice {
			return errInvalidf("macroblock %d in two slices", addr)
		}

		if d.mbaff && (addr%2 == 0 || prevSkipped) {
			d.useFieldMB(c.bit() != 0)
		}

		if skipTop >= 0 {
			d.decodeSkipPair(skipTop, h, qpY)

			skipTop = -1
		}

		if err := d.decodeMacroblock(c, h, addr, &qpY, &res); err != nil {
			return err
		}

		addr++
		prevSkipped = false

		if !d.mbaff || addr%2 == 0 {
			d.filterRow(addr)
		}

		if !c.moreRBSPData() {
			return nil
		}
	}
}

func (d *Decoder) decodeSkip(addr int32, h *SliceHeader, qpY int32, known *neighbors) {
	d.mbs[addr].sliceID = d.sliceID
	d.mbs[addr].field = d.curField
	d.startMB(addr)

	if h.SliceType == SliceB {
		d.decodeBSkip(addr, &d.mbs[addr], qpY, known)

		return
	}

	d.decodePSkip(addr, &d.mbs[addr], qpY, known)
}

func (d *Decoder) inferField(addr int32) bool {
	d.mbs[addr].sliceID = d.sliceID

	pair := addr / 2
	w := d.mbWidth

	if d.mbPos[pair].col != 0 {
		if a := d.available(addr, (pair-1)*2); a != mbUnavailable {
			return d.mbs[a].field
		}
	}

	if pair >= w {
		if b := d.available(addr, (pair-w)*2); b != mbUnavailable {
			return d.mbs[b].field
		}
	}

	return false
}

func (d *Decoder) decodeMacroblock(c *getBits, h *SliceHeader, addr int32, qpY *int32, res *mbResidual) error {
	mb := &d.mbs[addr]

	*mb = mbInfo{sliceID: d.sliceID, field: d.curField}

	d.startMB(addr)

	n := d.mbNeighbors(addr)

	t := c.ue()

	if h.SliceType == SliceB {
		if t < 23 {
			typ, _, modes := bMbShape(t)

			mb.typ = typ
			mb.bModes = modes

			r := bReader{
				refIdx: func(x, y, curBlk, numRef, list int) int8 {
					if numRef <= 1 {
						return 0
					}

					return int8(c.te(uint32(numRef - 1)))
				},
				mvd: func(x, y, w, h, curBlk, list int) [2]int16 {
					return [2]int16{int16(c.se()), int16(c.se())}
				},
				subTyp: func(i int) (uint8, error) {
					v := c.ue()
					if v > 12 {
						return 0, errInvalidf("sub_mb_type %d", v)
					}

					return uint8(v), nil
				},
			}

			if err := d.decodeBPred(addr, mb, &n, h, r); err != nil {
				return err
			}
		} else {
			t -= 23
		}
	}

	if h.SliceType == SliceP && t < 5 {
		switch t {
		case 0:
			mb.typ = mbTypeP16x16
		case 1:
			mb.typ = mbTypeP16x8
		case 2:
			mb.typ = mbTypeP8x16
		case 3:
			mb.typ = mbTypeP8x8
		case 4:
			mb.typ = mbTypeP8x8
			mb.p8x8ref0 = true
		}

		if err := d.decodeInterPred(c, h, addr, mb, &n); err != nil {
			return err
		}
	} else if !mb.isInterB() {
		if h.SliceType == SliceP {
			t -= 5
		}

		if t > 25 {
			return errInvalidf("mb_type %d", t)
		}

		mb.intra = true

		switch {
		case t == 0:
			mb.typ = mbTypeI4x4
		case t == 25:
			mb.typ = mbTypePCM
		default:
			mb.typ = mbTypeI16x16

			n := t - 1
			mb.i16Mode = uint8(n % 4)

			if d.chromaArrayType == 1 || d.chromaArrayType == 2 {
				mb.cbpChroma = uint8(n / 4 % 3)
			}

			if n >= 12 {
				mb.cbpLuma = 15
			}
		}

		d.clearMV(addr, 0, 0, 16, 16)

		if mb.typ == mbTypePCM {
			return d.decodePCM(c, addr, mb, qpY)
		}

		if mb.typ == mbTypeI4x4 && d.activePPS.Transform8x8Mode {
			if c.bit() != 0 {
				mb.typ = mbTypeI8x8
				mb.trans8x8 = true
			}
		}

		if err := d.decodeIntraPredModes(c, addr, mb, &n); err != nil {
			return err
		}
	}

	if mb.typ != mbTypeI16x16 {
		v := c.ue()

		if d.chromaArrayType == 0 || d.chromaArrayType == 3 {
			if v > 15 {
				return errInvalidf("coded_block_pattern %d", v)
			}

			if mb.intra {
				mb.cbpLuma = golombToIntraCBPNoChroma[v]
			} else {
				mb.cbpLuma = golombToInterCBPNoChroma[v]
			}
		} else {
			if v > 47 {
				return errInvalidf("coded_block_pattern %d", v)
			}

			var cbp uint8

			if mb.intra {
				cbp = golombToIntraCBP[v]
			} else {
				cbp = golombToInterCBP[v]
			}

			mb.cbpLuma, mb.cbpChroma = cbp&15, cbp>>4

			if mb.cbpChroma > 2 {
				return errInvalidf("coded_block_pattern chroma %d", mb.cbpChroma)
			}
		}

		if !mb.intra && mb.cbpLuma != 0 && d.activePPS.Transform8x8Mode && d.noSmallParts(mb) {
			if c.bit() != 0 {
				mb.trans8x8 = true
			}
		}
	}

	if mb.cbpLuma != 0 || mb.cbpChroma != 0 || mb.typ == mbTypeI16x16 {
		delta := c.se()
		if delta < -26 || delta > 25 {
			return errInvalidf("mb_qp_delta %d", delta)
		}

		*qpY = (*qpY+delta+52+2*d.bdOffsetY)%(52+d.bdOffsetY) - d.bdOffsetY
	}

	mb.qpY = int8(*qpY)

	if err := d.decodeResidual(c, addr, mb, res, &n); err != nil {
		return err
	}

	d.reconstruct(&n, addr, mb, res)

	return nil
}

func (d *Decoder) decodeIntraPredModes(c *getBits, addr int32, mb *mbInfo, n *neighbors) error {
	switch mb.typ {
	case mbTypeI4x4:
		for blk := range 16 {
			mb.i4Modes[blk] = int8(d.intraPredMode(c, n, addr, mb, blk))
		}
	case mbTypeI8x8:
		for blk8 := range 4 {
			m := int8(d.intraPredMode8x8(c, n, addr, mb, blk8))

			for k := range 4 {
				mb.i4Modes[blk8*4+k] = m
			}
		}
	}

	if d.chromaArrayType == 1 || d.chromaArrayType == 2 {
		v := c.ue()
		if v > 3 {
			return errInvalidf("intra_chroma_pred_mode %d", v)
		}

		mb.chromaMode = uint8(v)
	}

	if c.err {
		return errInvalidf("truncated macroblock prediction")
	}

	return nil
}

func (d *Decoder) predIntraMode(n *neighbors, addr int32, blk int) int {
	x, y := int(blk4x4X[blk]), int(blk4x4Y[blk])

	lookup := func(xN, yN int) (mode int, avail, inter bool) {
		a, b := d.lumaBlockNeighbor(n, xN, yN)
		if a == mbUnavailable {
			return 0, false, false
		}

		if a == curMb {
			a = addr
		}

		m := &d.mbs[a]

		if !m.intra {
			return i4DC, true, true
		}

		if m.typ == mbTypeI16x16 || m.typ == mbTypePCM {
			return i4DC, true, false
		}

		return int(m.i4Modes[b]), true, false
	}

	ma, okA, interA := lookup(x-1, y)
	mb, okB, interB := lookup(x, y-1)

	if !okA || !okB || (d.constrainedIntra && (interA || interB)) {
		return i4DC
	}

	return min(ma, mb)
}

func (d *Decoder) intraPredMode(c *getBits, n *neighbors, addr int32, mb *mbInfo, blk int) int {
	pred := d.predIntraMode(n, addr, blk)

	if c.bit() != 0 {
		return pred
	}

	rem := int(c.bits(3))
	if rem < pred {
		return rem
	}

	return rem + 1
}

func (d *Decoder) intraPredMode8x8(c *getBits, n *neighbors, addr int32, mb *mbInfo, blk8 int) int {
	pred := d.predIntraMode(n, addr, blk8*4)

	if c.bit() != 0 {
		return pred
	}

	rem := int(c.bits(3))
	if rem < pred {
		return rem
	}

	return rem + 1
}

func (d *Decoder) decodePCM(c *getBits, addr int32, mb *mbInfo, qpY *int32) error {
	c.byteAlign()

	p := d.lay.pic
	px, py := d.lay.x, d.lay.y

	bdY, bdC := int(d.activeSPS.BitDepthY()), int(d.activeSPS.BitDepthC())

	if p.Y16 != nil {
		for y := range 16 {
			row := p.Y16[(py+y)*p.StrideY+px:]

			for x := range 16 {
				row[x] = uint16(c.bits(bdY))
			}
		}
	} else {
		for y := range 16 {
			row := p.Y[(py+y)*p.StrideY+px:]

			for x := range 16 {
				row[x] = uint8(c.bits(bdY))
			}
		}
	}

	wc, hc := d.mbWidthC, d.mbHeightC
	cx, cy := d.chromaOrigin(d.lay)

	if p.Y16 != nil {
		for _, plane := range [][]uint16{p.Cb16, p.Cr16} {
			for y := range hc {
				row := plane[(cy+y)*p.StrideC+cx:]

				for x := range wc {
					row[x] = uint16(c.bits(bdC))
				}
			}
		}
	} else {
		for _, plane := range [][]uint8{p.Cb, p.Cr} {
			for y := range hc {
				row := plane[(cy+y)*p.StrideC+cx:]

				for x := range wc {
					row[x] = uint8(c.bits(bdC))
				}
			}
		}
	}

	for i := range mb.nz {
		mb.nz[i] = 16
	}

	mb.cbpLuma = 15

	if d.chromaArrayType == 1 || d.chromaArrayType == 2 {
		mb.cbpChroma = 2
	}

	if c.err {
		return errInvalidf("truncated pcm macroblock")
	}

	return nil
}

func (d *Decoder) blockNC(n *neighbors, addr int32, x, y, comp int) int {
	na := d.neighborNZ(n, addr, x-1, y, comp)
	nb := d.neighborNZ(n, addr, x, y-1, comp)

	switch {
	case na >= 0 && nb >= 0:
		return (na + nb + 1) >> 1
	case na >= 0:
		return na
	case nb >= 0:
		return nb
	}

	return 0
}

func (d *Decoder) neighborNZ(n *neighbors, addr int32, xN, yN, comp int) int {
	luma := comp == 0 || d.chromaArrayType == 3

	if xN >= 0 && yN >= 0 {
		blk := yN/4*(d.mbWidthC/4) + xN/4
		if luma {
			blk = int(blk4x4Idx[yN/4][xN/4])
		}

		return int(d.mbs[addr].nz[comp*16+blk])
	}

	var (
		a   int32
		blk uint8
	)

	if luma {
		a, blk = d.lumaBlockNeighbor(n, xN, yN)
	} else {
		a, blk = d.chromaBlockNeighbor(n, xN, yN, d.mbWidthC, d.mbHeightC)
	}

	if a == mbUnavailable {
		return -1
	}

	if a == curMb {
		a = addr
	}

	m := &d.mbs[a]

	if m.typ == mbTypePCM {
		return 16
	}

	return int(m.nz[comp*16+int(blk)])
}

func (d *Decoder) residualPlaneCAVLC(c *getBits, n *neighbors, addr int32,
	mb *mbInfo, res *planeResidual, comp int,
) error {
	var b coeffBlock

	if mb.typ == mbTypeI16x16 {
		nC := d.blockNC(n, addr, 0, 0, comp)

		if err := d.residualBlockCAVLC(c, &b, nC, 16); err != nil {
			return err
		}

		for k := range 16 {
			res.dc[d.scan4x4[k]] = b.level[k]
		}
	}

	for blk8 := range 4 {
		if mb.cbpLuma&(1<<blk8) == 0 {
			continue
		}

		for k := range 4 {
			blk := blk8*4 + k
			x, y := int(blk4x4X[blk]), int(blk4x4Y[blk])

			nC := d.blockNC(n, addr, x, y, comp)

			maxCoeff, start := 16, 0
			if mb.typ == mbTypeI16x16 {
				maxCoeff, start = 15, 1
			}

			if err := d.residualBlockCAVLC(c, &b, nC, maxCoeff); err != nil {
				return err
			}

			mb.nz[comp*16+blk] = uint8(b.total)

			if b.total == 0 {
				continue
			}

			if mb.trans8x8 {
				for i := range 16 {
					res.blk8[blk8][d.scan8x8[4*i+k]] = b.level[i]
				}

				continue
			}

			for i := range maxCoeff {
				res.blk[blk][d.scan4x4[start+i]] = b.level[i]
			}
		}
	}

	return nil
}

func (d *Decoder) decodeResidual(c *getBits, addr int32, mb *mbInfo, res *mbResidual, n *neighbors) error {
	var b coeffBlock

	res.reset()

	for comp := range d.mbPlanes {
		if err := d.residualPlaneCAVLC(c, n, addr, mb, res.plane(comp), comp); err != nil {
			return err
		}
	}

	if mb.cbpChroma == 0 {
		if c.err {
			return errInvalidf("truncated residual")
		}

		return nil
	}

	nCDC := -1
	if d.chromaArrayType == 2 {
		nCDC = -2
	}

	scan := d.chromaDCScan()

	for comp := range 2 {
		if err := d.residualBlockCAVLC(c, &b, nCDC, d.chromaBlocks); err != nil {
			return err
		}

		for i := range d.chromaBlocks {
			res.chromaDC[comp][scan[i]] = b.level[i]
		}
	}

	if mb.cbpChroma == 2 {
		for comp := range 2 {
			for blk := range d.chromaBlocks {
				x, y := blk%2*4, blk/2*4

				nC := d.blockNC(n, addr, x, y, comp+1)

				if err := d.residualBlockCAVLC(c, &b, nC, 15); err != nil {
					return err
				}

				mb.nz[16+comp*16+blk] = uint8(b.total)

				if b.total == 0 {
					continue
				}

				for i := range 15 {
					res.chroma[comp][blk][d.scan4x4[1+i]] = b.level[i]
				}
			}
		}
	}

	if c.err {
		return errInvalidf("truncated residual")
	}

	return nil
}

type partition struct {
	x, y, w, h int
}

var mbParts = map[uint8][]partition{
	mbTypeP16x16: {{0, 0, 16, 16}},
	mbTypeP16x8:  {{0, 0, 16, 8}, {0, 8, 16, 8}},
	mbTypeP8x16:  {{0, 0, 8, 16}, {8, 0, 8, 16}},
}

var subParts = [4][]partition{
	{{0, 0, 8, 8}},
	{{0, 0, 8, 4}, {0, 4, 8, 4}},
	{{0, 0, 4, 8}, {4, 0, 4, 8}},
	{{0, 0, 4, 4}, {4, 0, 4, 4}, {0, 4, 4, 4}, {4, 4, 4, 4}},
}

func (d *Decoder) storeMV(addr int32, x, y, w, h, list int, mv [2]int16, refIdx int8, ref int32) {
	if w >= 8 && h >= 8 {
		for j := y; j < y+h; j += 8 {
			for i := x; i < x+w; i += 8 {
				q := d.mvs[int(addr)*16+j/8*8+i/8*4:][:4]

				for k := range q {
					q[k].mv[list] = mv
					q[k].refIdx[list] = refIdx
					q[k].ref[list] = ref
				}
			}
		}

		return
	}

	for j := y; j < y+h; j += 4 {
		for i := x; i < x+w; i += 4 {
			blk := blk4x4Idx[j/4][i/4]
			m := &d.mvs[int(addr)*16+int(blk)]
			m.mv[list] = mv
			m.refIdx[list] = refIdx
			m.ref[list] = ref
		}
	}
}

func (d *Decoder) clearMV(addr int32, x, y, w, h int) {
	if w >= 8 && h >= 8 {
		for j := y; j < y+h; j += 8 {
			for i := x; i < x+w; i += 8 {
				q := d.mvs[int(addr)*16+j/8*8+i/8*4:][:4]

				for k := range q {
					q[k] = mvInfo{refIdx: [2]int8{-1, -1}}
				}
			}
		}

		return
	}

	for j := y; j < y+h; j += 4 {
		for i := x; i < x+w; i += 4 {
			blk := blk4x4Idx[j/4][i/4]
			d.mvs[int(addr)*16+int(blk)] = mvInfo{refIdx: [2]int8{-1, -1}}
		}
	}
}

func (d *Decoder) storeRefIdx(addr int32, x, y, w, h, list int, refIdx int8) {
	if w >= 8 && h >= 8 {
		for j := y; j < y+h; j += 8 {
			for i := x; i < x+w; i += 8 {
				q := d.mvs[int(addr)*16+j/8*8+i/8*4:][:4]

				for k := range q {
					q[k].refIdx[list] = refIdx
				}
			}
		}

		return
	}

	for j := y; j < y+h; j += 4 {
		for i := x; i < x+w; i += 4 {
			blk := blk4x4Idx[j/4][i/4]
			d.mvs[int(addr)*16+int(blk)].refIdx[list] = refIdx
		}
	}
}

func (d *Decoder) refIdent(idx int8, list int) int32 {
	if d.mbaff && d.curField {
		var tmp refPic

		return d.refEntry(&tmp, list, idx).ident()
	}

	l := d.refList(list)
	if int(idx) < 0 || int(idx) >= len(l) {
		return 0
	}

	r := &l[idx]
	if r.id == 0 {
		return 0
	}

	return r.id*4 + int32(r.parity) + 2
}

func (d *Decoder) refPOC(idx int8, list int) int32 {
	var tmp refPic

	return d.refEntry(&tmp, list, idx).poc
}

func (d *Decoder) decodePSkip(addr int32, mb *mbInfo, qpY int32, known *neighbors) {
	*mb = mbInfo{sliceID: d.sliceID, typ: mbTypePSkip, qpY: int8(qpY), field: d.curField}

	n := d.neighborsOr(known, addr)
	mv := d.skipMV(&n, addr)

	d.clearMV(addr, 0, 0, 16, 16)
	d.storeMV(addr, 0, 0, 16, 16, 0, mv, 0, d.refIdent(0, 0))
	var tmp refPic

	d.motionCompensate(d.refEntry(&tmp, 0, 0), 0, 0, 16, 16, mv, 0, 0)
}

func (d *Decoder) decodeInterPred(c *getBits, h *SliceHeader, addr int32, mb *mbInfo, n *neighbors) error {
	numRef := d.numRefIdx(h, 0)

	if mb.typ == mbTypeP8x8 {
		return d.decodeSubPred(c, addr, mb, n, numRef)
	}

	parts := mbParts[mb.typ]

	d.clearMV(addr, 0, 0, 16, 16)

	refIdx := make([]int8, len(parts))

	for i := range parts {
		if numRef > 1 {
			v := c.te(uint32(numRef - 1))
			if int(v) >= numRef {
				return errInvalidf("ref_idx_l0 %d of %d", v, numRef)
			}

			refIdx[i] = int8(v)
		}
	}

	for i, p := range parts {
		blk := int(blk4x4Idx[p.y/4][p.x/4])

		pred := d.predMV(n, addr, p.x, p.y, p.w, p.h, refIdx[i], blk, 0)

		mv := [2]int16{pred[0] + int16(c.se()), pred[1] + int16(c.se())}

		d.storeMV(addr, p.x, p.y, p.w, p.h, 0, mv, refIdx[i], d.refIdent(refIdx[i], 0))
		var tmp refPic

		d.motionCompensate(d.refEntry(&tmp, 0, refIdx[i]), p.x, p.y, p.w, p.h, mv, refIdx[i], 0)
	}

	if c.err {
		return errInvalidf("truncated macroblock prediction")
	}

	return nil
}

func (d *Decoder) decodeSubPred(c *getBits, addr int32, mb *mbInfo, n *neighbors, numRef int) error {
	d.clearMV(addr, 0, 0, 16, 16)

	var sub [4]uint8

	for i := range 4 {
		v := c.ue()
		if v > 3 {
			return errInvalidf("sub_mb_type %d", v)
		}

		sub[i] = uint8(v)
		mb.subTypes[i] = uint8(v)
	}

	var refIdx [4]int8

	for i := range 4 {
		if numRef > 1 && !mb.p8x8ref0 {
			v := c.te(uint32(numRef - 1))
			if int(v) >= numRef {
				return errInvalidf("ref_idx_l0 %d of %d", v, numRef)
			}

			refIdx[i] = int8(v)
		}
	}

	for i := range 4 {
		ox, oy := int(blk8x8X[i]), int(blk8x8Y[i])

		for _, p := range subParts[sub[i]] {
			x, y := ox+p.x, oy+p.y
			blk := int(blk4x4Idx[y/4][x/4])

			pred := d.predMV(n, addr, x, y, p.w, p.h, refIdx[i], blk, 0)

			mv := [2]int16{pred[0] + int16(c.se()), pred[1] + int16(c.se())}

			d.storeMV(addr, x, y, p.w, p.h, 0, mv, refIdx[i], d.refIdent(refIdx[i], 0))
			var tmp refPic

			d.motionCompensate(d.refEntry(&tmp, 0, refIdx[i]), x, y, p.w, p.h, mv, refIdx[i], 0)
		}
	}

	if c.err {
		return errInvalidf("truncated sub-macroblock prediction")
	}

	return nil
}
