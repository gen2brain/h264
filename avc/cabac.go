package avc

// cabacTables is Table 9-44 indexed by the whole state byte and Table 9-45 by
// that byte and the decoded bin, beside the renormalisation count of 9.3.3.2.2
// indexed by a whole codIRange. The three sit in one object so that assembly
// reaches them from one base.
type cabacTables struct {
	lpsRange  [128][4]uint8
	stateNext [256]uint8
	normShift [512]uint8
	level1    [8]uint8
	levelGt1  [2][8]uint8
	levelNext [2][8]uint8
}

var cabacTab cabacTables

func init() {
	for r := 1; r < len(cabacTab.normShift); r++ {
		for v := r; v < 256; v <<= 1 {
			cabacTab.normShift[r]++
		}
	}

	for s := range 128 {
		pStateIdx, valMPS := uint8(s>>1), uint8(s&1)

		lps := valMPS
		if pStateIdx == 0 {
			lps = 1 - valMPS
		}

		cabacTab.stateNext[s<<1] = transIdxMPS[pStateIdx]<<1 | valMPS
		cabacTab.stateNext[s<<1|1] = transIdxLPS[pStateIdx]<<1 | lps
		cabacTab.lpsRange[s] = rangeTabLPS[pStateIdx]
	}

	cabacTab.level1 = coeffAbsLevel1Ctx
	cabacTab.levelGt1 = coeffAbsLevelGt1Ctx
	cabacTab.levelNext = levelTransition
}

type cabac struct {
	state [1024]uint8

	codIRange  uint32
	codIOffset uint32

	data []byte
	pos  int
	err  bool
}

func (c *cabac) initContexts(initType int, sliceQPY int32) {
	qp := clip3(0, 51, sliceQPY)

	for i := range c.state {
		m, n := int32(cabacInit[initType][i][0]), int32(cabacInit[initType][i][1])

		pre := clip3(1, 126, ((m*qp)>>4)+n)

		if pre <= 63 {
			c.state[i] = uint8(63-pre) << 1
		} else {
			c.state[i] = uint8(pre-64)<<1 | 1
		}
	}
}

func (c *cabac) init(data []byte) {
	c.data = data
	c.pos = 0
	c.err = false

	c.codIRange = 510
	c.codIOffset = c.bits(9)
}

func (c *cabac) bit() uint32 {
	i := c.pos >> 3
	if i >= len(c.data) {
		c.err = true
		c.pos++

		return 0
	}

	b := uint32(c.data[i]>>(7-c.pos&7)) & 1
	c.pos++

	return b
}

func (c *cabac) bits(n int) uint32 {
	var v uint32

	for range n {
		v = v<<1 | c.bit()
	}

	return v
}

// pcmAlign and restart bracket the raw samples of an I_PCM macroblock.
func (c *cabac) pcmAlign() {
	if n := c.pos & 7; n != 0 {
		c.pos += 8 - n
	}
}

func (c *cabac) restart() {
	c.codIRange = 510
	c.codIOffset = c.bits(9)
}

func (c *cabac) renorm() {
	for c.codIRange < 256 {
		c.codIRange <<= 1
		c.codIOffset = c.codIOffset<<1 | c.bit()
	}
}

func (c *cabac) decision(ctxIdx int) uint32 {
	s := c.state[ctxIdx]

	lps := uint32(cabacTab.lpsRange[s][c.codIRange>>6&3])
	c.codIRange -= lps

	if c.codIOffset >= c.codIRange {
		c.codIOffset -= c.codIRange
		c.codIRange = lps
		c.state[ctxIdx] = cabacTab.stateNext[int(s)<<1|1]

		c.renorm()

		return uint32(^s & 1)
	}

	c.state[ctxIdx] = cabacTab.stateNext[int(s)<<1]

	c.renorm()

	return uint32(s & 1)
}

func (c *cabac) bypass() uint32 {
	c.codIOffset = c.codIOffset<<1 | c.bit()

	if c.codIOffset >= c.codIRange {
		c.codIOffset -= c.codIRange

		return 1
	}

	return 0
}

func (c *cabac) terminate() uint32 {
	c.codIRange -= 2

	if c.codIOffset >= c.codIRange {
		return 1
	}

	c.renorm()

	return 0
}

func clip3(lo, hi, v int32) int32 {
	if v < lo {
		return lo
	}

	if v > hi {
		return hi
	}

	return v
}
