package avc

// mvInfo is the motion of one 4x4 block in both directions.
type mvInfo struct {
	mv     [2][2]int16
	refIdx [2]int8
	ref    [2]int32
}

func (m *mvInfo) equal(o *mvInfo) bool {
	return m.mv[0] == o.mv[0] && m.mv[1] == o.mv[1] && m.refIdx == o.refIdx && m.ref == o.ref
}

func median(a, b, c int16) int16 {
	return a + b + c - min(a, min(b, c)) - max(a, max(b, c))
}

func (d *Decoder) mvAt(addr int32, blk uint8) *mvInfo {
	return &d.mvs[int(addr)*16+int(blk)]
}

func noRef() mvInfo {
	return mvInfo{refIdx: [2]int8{-1, -1}}
}

// mvNeighbor is 8.4.1.3.2 for one neighbouring location.
func (d *Decoder) mvNeighbor(m *mvInfo, n *neighbors, addr int32, xN, yN, curBlk int) bool {
	if uint(xN) < 16 && uint(yN) < 16 {
		blk := blk4x4Idx[yN/4][xN/4]
		if int(blk) >= curBlk {
			*m = noRef()

			return false
		}

		*m = *d.mvAt(addr, blk)

		return true
	}

	a, blk := d.lumaBlockNeighbor(n, xN, yN)
	if a == mbUnavailable {
		*m = noRef()

		return false
	}

	if a == curMb {
		if int(blk) >= curBlk {
			*m = noRef()

			return false
		}

		a = addr
	}

	if d.mbs[a].intra {
		*m = noRef()

		return true
	}

	*m = *d.mvAt(a, blk)

	if d.mbaff && d.mbs[a].field != n.field {
		for l := range 2 {
			if m.refIdx[l] < 0 {
				continue
			}

			if n.field {
				m.mv[l][1] /= 2
				m.refIdx[l] *= 2
			} else {
				m.mv[l][1] *= 2
				m.refIdx[l] /= 2
			}
		}
	}

	return true
}

// predMV is 8.4.1.3 for a partition of partW by partH at (x.
func (d *Decoder) predMV(n *neighbors, addr int32, x, y, partW, partH int, refIdx int8, curBlk, list int) [2]int16 {
	var na, nb, nc mvInfo

	okA := d.mvNeighbor(&na, n, addr, x-1, y, curBlk)
	okB := d.mvNeighbor(&nb, n, addr, x, y-1, curBlk)

	okC := d.mvNeighbor(&nc, n, addr, x+partW, y-1, curBlk)
	if !okC {
		okC = d.mvNeighbor(&nc, n, addr, x-1, y-1, curBlk)
	}

	if !okB && !okC && okA {
		nb, nc = na, na
	}

	if partW == 16 && partH == 8 {
		if y == 0 && nb.refIdx[list] == refIdx {
			return nb.mv[list]
		}

		if y != 0 && na.refIdx[list] == refIdx {
			return na.mv[list]
		}
	}

	if partW == 8 && partH == 16 {
		if x == 0 && na.refIdx[list] == refIdx {
			return na.mv[list]
		}

		if x != 0 && nc.refIdx[list] == refIdx {
			return nc.mv[list]
		}
	}

	return medianMV(&na, &nb, &nc, refIdx, list)
}

func medianMV(na, nb, nc *mvInfo, refIdx int8, list int) [2]int16 {
	matches := 0

	var only *mvInfo

	if na.refIdx[list] == refIdx {
		matches++
		only = na
	}

	if nb.refIdx[list] == refIdx {
		matches++
		only = nb
	}

	if nc.refIdx[list] == refIdx {
		matches++
		only = nc
	}

	if matches == 1 {
		return only.mv[list]
	}

	return [2]int16{
		median(na.mv[list][0], nb.mv[list][0], nc.mv[list][0]),
		median(na.mv[list][1], nb.mv[list][1], nc.mv[list][1]),
	}
}

// skipMV is 8.4.1.1.
func (d *Decoder) skipMV(n *neighbors, addr int32) [2]int16 {
	var na, nb mvInfo

	okA := d.mvNeighbor(&na, n, addr, -1, 0, 0)
	okB := d.mvNeighbor(&nb, n, addr, 0, -1, 0)

	if !okA || !okB {
		return [2]int16{}
	}

	if na.refIdx[0] == 0 && na.mv[0] == [2]int16{} {
		return [2]int16{}
	}

	if nb.refIdx[0] == 0 && nb.mv[0] == [2]int16{} {
		return [2]int16{}
	}

	var nc mvInfo

	if !d.mvNeighbor(&nc, n, addr, 16, -1, 0) {
		d.mvNeighbor(&nc, n, addr, -1, -1, 0)
	}

	return medianMV(&na, &nb, &nc, 0, 0)
}
