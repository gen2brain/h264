package avc

// bReader is the entropy-coder-specific half of 7.3.5.1 and 7.3.5.2.
type bReader struct {
	refIdx func(x, y, curBlk, numRef, list int) int8
	mvd    func(x, y, w, h, curBlk, list int) [2]int16
	subTyp func(i int) (uint8, error)
}

func bMbShape(t uint32) (typ uint8, parts []partition, modes [2]int) {
	switch {
	case t == 0:
		return mbTypeBDirect, nil, modes
	case t <= 3:
		return mbTypeB16x16, mbParts[mbTypeP16x16], [2]int{int(t) - 1, -1}
	case t == 22:
		return mbTypeB8x8, nil, modes
	}

	k := int(t) - 4
	modes = bPredPairs[k/2]

	if k%2 == 0 {
		return mbTypeB16x8, mbParts[mbTypeP16x8], modes
	}

	return mbTypeB8x16, mbParts[mbTypeP8x16], modes
}

func usesList(mode, list int) bool {
	return mode == predBi || mode == list
}

func (d *Decoder) decodeBPred(addr int32, mb *mbInfo, n *neighbors, h *SliceHeader, r bReader) error {
	if mb.typ == mbTypeBDirect {
		if d.directSpatialMV {
			d.directSpatial(addr, n, 0, 0, 16, 16)
		} else {
			d.directTemporal(addr, 0, 0, 16, 16)
		}

		return nil
	}

	d.clearMV(addr, 0, 0, 16, 16)

	if mb.typ == mbTypeB8x8 {
		return d.decodeBSubPred(addr, mb, n, h, r)
	}

	parts := mbParts[mbTypeP16x16]

	switch mb.typ {
	case mbTypeB16x8:
		parts = mbParts[mbTypeP16x8]
	case mbTypeB8x16:
		parts = mbParts[mbTypeP8x16]
	}

	numRef := [2]int{d.numRefIdx(h, 0), d.numRefIdx(h, 1)}

	var (
		refIdx [2][2]int8
		mvd    [2][2][2]int16
	)

	for i := range parts {
		refIdx[i] = [2]int8{-1, -1}
	}

	for list := range 2 {
		for i, p := range parts {
			if !usesList(mb.bModes[i], list) {
				continue
			}

			blk := int(blk4x4Idx[p.y/4][p.x/4])

			refIdx[i][list] = r.refIdx(p.x, p.y, blk, numRef[list], list)
			if int(refIdx[i][list]) >= numRef[list] {
				return errInvalidf("ref_idx_l%d %d of %d", list, refIdx[i][list], numRef[list])
			}

			d.storeRefIdx(addr, p.x, p.y, p.w, p.h, list, refIdx[i][list])
		}
	}

	for list := range 2 {
		for i, p := range parts {
			if !usesList(mb.bModes[i], list) {
				continue
			}

			blk := int(blk4x4Idx[p.y/4][p.x/4])
			mvd[i][list] = r.mvd(p.x, p.y, p.w, p.h, blk, list)
		}
	}

	for i, p := range parts {
		blk := int(blk4x4Idx[p.y/4][p.x/4])

		var m mvInfo

		m.refIdx = refIdx[i]

		for list := range 2 {
			if !usesList(mb.bModes[i], list) {
				continue
			}

			pred := d.predMV(n, addr, p.x, p.y, p.w, p.h, refIdx[i][list], blk, list)

			m.mv[list] = [2]int16{pred[0] + mvd[i][list][0], pred[1] + mvd[i][list][1]}
			m.ref[list] = d.refIdent(refIdx[i][list], list)

			d.storeMV(addr, p.x, p.y, p.w, p.h, list, m.mv[list], refIdx[i][list], m.ref[list])
		}

		d.predictPart(addr, p.x, p.y, p.w, p.h, m)
	}

	return nil
}

func (d *Decoder) decodeBSubPred(addr int32, mb *mbInfo, n *neighbors, h *SliceHeader, r bReader) error {
	numRef := [2]int{d.numRefIdx(h, 0), d.numRefIdx(h, 1)}

	var refIdx [4][2]int8

	for i := range 4 {
		t, err := r.subTyp(i)
		if err != nil {
			return err
		}

		mb.subTypes[i] = t
		refIdx[i] = [2]int8{-1, -1}
	}

	// A direct sub-block's reference index is derived.
	for i := range 4 {
		if bSubMode[mb.subTypes[i]] != predDirect {
			continue
		}

		ox, oy := int(blk8x8X[i]), int(blk8x8Y[i])

		if d.directSpatialMV {
			d.directSpatial(addr, n, ox, oy, 8, 8)
		} else {
			d.directTemporal(addr, ox, oy, 8, 8)
		}
	}

	for list := range 2 {
		for i := range 4 {
			mode := bSubMode[mb.subTypes[i]]
			if mode == predDirect || !usesList(mode, list) {
				continue
			}

			x, y := int(blk8x8X[i]), int(blk8x8Y[i])
			blk := int(blk4x4Idx[y/4][x/4])

			refIdx[i][list] = r.refIdx(x, y, blk, numRef[list], list)
			if int(refIdx[i][list]) >= numRef[list] {
				return errInvalidf("ref_idx_l%d %d of %d", list, refIdx[i][list], numRef[list])
			}

			d.storeRefIdx(addr, x, y, 8, 8, list, refIdx[i][list])
		}
	}

	var mvd [4][4][2][2]int16

	for list := range 2 {
		for i := range 4 {
			mode := bSubMode[mb.subTypes[i]]
			if mode == predDirect || !usesList(mode, list) {
				continue
			}

			ox, oy := int(blk8x8X[i]), int(blk8x8Y[i])

			for k, p := range subParts[bSubShape[mb.subTypes[i]]] {
				x, y := ox+p.x, oy+p.y
				blk := int(blk4x4Idx[y/4][x/4])

				mvd[i][k][list] = r.mvd(x, y, p.w, p.h, blk, list)
			}
		}
	}

	for i := range 4 {
		ox, oy := int(blk8x8X[i]), int(blk8x8Y[i])
		mode := bSubMode[mb.subTypes[i]]

		if mode == predDirect {
			continue
		}

		for k, p := range subParts[bSubShape[mb.subTypes[i]]] {
			x, y := ox+p.x, oy+p.y
			blk := int(blk4x4Idx[y/4][x/4])

			var m mvInfo

			m.refIdx = refIdx[i]

			for list := range 2 {
				if !usesList(mode, list) {
					continue
				}

				pred := d.predMV(n, addr, x, y, p.w, p.h, refIdx[i][list], blk, list)

				m.mv[list] = [2]int16{pred[0] + mvd[i][k][list][0], pred[1] + mvd[i][k][list][1]}
				m.ref[list] = d.refIdent(refIdx[i][list], list)

				d.storeMV(addr, x, y, p.w, p.h, list, m.mv[list], refIdx[i][list], m.ref[list])
			}

			d.predictPart(addr, x, y, p.w, p.h, m)
		}
	}

	return nil
}

// noSmallPartsB is noSubMbPartSizeLessThan8x8Flag for a B macroblock.
func (d *Decoder) noSmallPartsB(mb *mbInfo) bool {
	if mb.typ == mbTypeBDirect {
		return d.direct8x8
	}

	if mb.typ != mbTypeB8x8 {
		return true
	}

	for _, t := range mb.subTypes {
		if bSubMode[t] == predDirect {
			if !d.direct8x8 {
				return false
			}

			continue
		}

		if bSubShape[t] != 0 {
			return false
		}
	}

	return true
}
