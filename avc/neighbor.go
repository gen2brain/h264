package avc

var blk4x4X = [16]uint8{0, 4, 0, 4, 8, 12, 8, 12, 0, 4, 0, 4, 8, 12, 8, 12}

var blk4x4Y = [16]uint8{0, 0, 4, 4, 0, 0, 4, 4, 8, 8, 12, 12, 8, 8, 12, 12}

var blk4x4Idx [4][4]uint8

var blk8x8X = [4]uint8{0, 8, 0, 8}

var blk8x8Y = [4]uint8{0, 0, 8, 8}

func init() {
	for i := range 16 {
		blk4x4Idx[blk4x4Y[i]/4][blk4x4X[i]/4] = uint8(i)
	}
}

const (
	mbUnavailable = -1
	curMb         = -2
)

type neighbors struct {
	a, b, c, d int32

	// pa to pd are the top macroblock of each neighbouring pair.
	pa, pb, pc, pd int32

	mbaff   bool
	field   bool
	bottom  int
	addr    int32
	deblock bool
}

type cacheLoc struct {
	addr int32
	blk  uint8
}

type mbCache struct {
	n     neighbors
	loc   [40]cacheLoc
	check func(*Decoder, int32)
}


func cacheIndex(x, y int) int {
	return (y+1)*8 + x + 1
}

func (d *Decoder) cacheNeighbors(addr int32) {
	c := &d.cache
	c.n = d.mbNeighbors(addr)

	for i := range c.loc {
		c.loc[i].addr = mbUnavailable
	}

	for y := -1; y <= 3; y++ {
		for x := -1; x <= 5; x++ {
			a, blk := d.lumaBlockNeighbor(&c.n, x*4, y*4)
			if a == curMb {
				a = addr
			}
			c.loc[cacheIndex(x, y)] = cacheLoc{addr: a, blk: blk}
		}
	}

	if c.check != nil {
		c.check(d, addr)
	}
}

func (d *Decoder) mbNeighbors(addr int32) neighbors {
	return d.neighborsFor(addr, false)
}

func (d *Decoder) neighborsFor(addr int32, deblock bool) neighbors {
	w := d.mbWidth

	n := neighbors{
		deblock: deblock,
		a:       mbUnavailable, b: mbUnavailable, c: mbUnavailable, d: mbUnavailable,
		pa: mbUnavailable, pb: mbUnavailable, pc: mbUnavailable, pd: mbUnavailable,
		addr: addr,
	}

	if !d.mbaff {
		col := d.mbPos[addr].col
		left := col != 0
		right := col != w-1

		if left {
			n.a = d.availableIn(&n, addr, addr-1)
		}

		n.b = d.availableIn(&n, addr, addr-w)

		if right {
			n.c = d.availableIn(&n, addr, addr-w+1)
		}

		if left {
			n.d = d.availableIn(&n, addr, addr-w-1)
		}

		return n
	}

	n.mbaff = true
	n.bottom = int(addr % 2)
	n.field = d.mbs[addr].field

	pair := addr / 2
	col, row := d.mbPos[pair].col, d.mbPos[pair].row

	if col > 0 {
		n.pa = (pair - 1) * 2
	}

	if row > 0 {
		n.pb = (pair - w) * 2

		if col > 0 {
			n.pd = (pair - w - 1) * 2
		}

		if col < w-1 {
			n.pc = (pair - w + 1) * 2
		}
	}

	n.a, _, _ = d.loc(&n, -1, 0, 16, 16)
	n.b, _, _ = d.loc(&n, 0, -1, 16, 16)
	n.c, _, _ = d.loc(&n, 16, -1, 16, 16)
	n.d, _, _ = d.loc(&n, -1, -1, 16, 16)

	return n
}

func (d *Decoder) available(cur, a int32) int32 {
	if a < 0 || a >= cur {
		return mbUnavailable
	}

	if d.mbs[a].sliceID != d.mbs[cur].sliceID {
		return mbUnavailable
	}

	return a
}

// availableIn is 6.4.8, with the slice test dropped for the loop filter.
func (d *Decoder) availableIn(n *neighbors, cur, a int32) int32 {
	if a < 0 || a >= cur {
		return mbUnavailable
	}

	if !n.deblock && d.mbs[a].sliceID != d.mbs[cur].sliceID {
		return mbUnavailable
	}

	return a
}

// wrap reduces a neighbouring coordinate into its macroblock.
func wrap(v, n int) int {
	return (v + n) & (n - 1)
}

// loc is 6.4.12 for a location relative to the current macroblock.
func (d *Decoder) loc(n *neighbors, xN, yN, maxW, maxH int) (mbAddr int32, xW, yW int) {
	if n.mbaff {
		return d.locMbaff(n, xN, yN, maxW, maxH)
	}

	switch {
	case xN < 0 && yN < 0:
		mbAddr = n.d
	case xN < 0 && yN < maxH:
		mbAddr = n.a
	case xN < 0:
		return mbUnavailable, 0, 0
	case xN < maxW && yN < 0:
		mbAddr = n.b
	case xN < maxW && yN < maxH:
		mbAddr = curMb
	case xN < maxW:
		return mbUnavailable, 0, 0
	case yN < 0:
		mbAddr = n.c
	default:
		return mbUnavailable, 0, 0
	}

	return mbAddr, wrap(xN, maxW), wrap(yN, maxH)
}

func (d *Decoder) pairField(pair int32) bool {
	return pair != mbUnavailable && d.mbs[pair].field
}

func (d *Decoder) locResolve(n *neighbors, mb int32, xN, yM, maxW, maxH int) (int32, int, int) {
	mb = d.availableIn(n, n.addr, mb)
	if mb == mbUnavailable {
		return mbUnavailable, 0, 0
	}

	return mb, wrap(xN, maxW), wrap(yM, maxH)
}

// locMbaff is Table 6-4.
func (d *Decoder) locMbaff(n *neighbors, xN, yN, maxW, maxH int) (int32, int, int) {
	switch {
	case xN >= 0 && xN < maxW && yN >= 0 && yN < maxH:
		return curMb, xN, yN
	case yN >= maxH, xN >= maxW && yN >= 0:
		return mbUnavailable, 0, 0
	}

	row := yN + n.bottom*maxH
	if n.field {
		row = 2*yN + n.bottom
	}

	var pair int32

	switch {
	case yN >= 0:
		pair = n.pa
	case row >= 0:
		switch {
		case xN < 0:
			pair = n.pa
		case xN >= maxW:
			return mbUnavailable, 0, 0
		default:
			pair = n.addr / 2 * 2
		}
	default:
		row += 2 * maxH

		switch {
		case xN < 0:
			pair = n.pd
		case xN >= maxW:
			pair = n.pc
		default:
			pair = n.pb
		}
	}

	if pair == mbUnavailable {
		return mbUnavailable, 0, 0
	}

	if d.pairField(pair) {
		return d.locResolve(n, pair+int32(row&1), xN, row>>1, maxW, maxH)
	}

	var lower int32
	if row >= maxH {
		lower = 1
	}

	return d.locResolve(n, pair+lower, xN, row&(maxH-1), maxW, maxH)
}

// lumaBlockNeighbor is 6.4.11.4.
func (d *Decoder) lumaBlockNeighbor(n *neighbors, xN, yN int) (mbAddr int32, blk uint8) {
	mbAddr, xW, yW := d.loc(n, xN, yN, 16, 16)
	if mbAddr == mbUnavailable {
		return mbUnavailable, 0
	}

	return mbAddr, blk4x4Idx[yW/4][xW/4]
}

// chromaBlockNeighbor is 6.4.11.5 for a chroma block of mbW by mbH samples.
func (d *Decoder) chromaBlockNeighbor(n *neighbors, xN, yN, mbW, mbH int) (mbAddr int32, blk uint8) {
	mbAddr, xW, yW := d.loc(n, xN, yN, mbW, mbH)
	if mbAddr == mbUnavailable {
		return mbUnavailable, 0
	}

	return mbAddr, uint8(yW/4*(mbW/4) + xW/4)
}
