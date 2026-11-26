package avc

import (
	"encoding/binary"
	"math/bits"
)

type getBits struct {
	state    uint64
	bitsLeft int
	err      bool
	index    int
	data     []byte
}

func (c *getBits) init(data []byte) {
	*c = getBits{data: data}
}

func (c *getBits) refill() {
	if c.index+8 <= len(c.data) && c.bitsLeft >= 0 {
		c.state |= binary.BigEndian.Uint64(c.data[c.index:]) >> uint(c.bitsLeft)
		n := (63 - c.bitsLeft) >> 3
		c.index += n
		c.bitsLeft += n << 3

		return
	}

	for c.bitsLeft <= 56 && c.index < len(c.data) {
		c.state |= uint64(c.data[c.index]) << uint(56-c.bitsLeft)
		c.index++
		c.bitsLeft += 8
	}
}

func (c *getBits) bit() uint32 {
	if c.bitsLeft == 0 {
		c.refill()
	}

	state := c.state
	c.bitsLeft--
	c.state = state << 1

	if c.bitsLeft < 0 {
		c.err = true
	}

	return uint32(state >> 63)
}

func (c *getBits) bits(n int) uint32 {
	if n == 0 {
		return 0
	}

	if uint32(n) > uint32(c.bitsLeft) {
		c.refill()
	}

	state := c.state
	c.bitsLeft -= n
	c.state = state << n

	if c.bitsLeft < 0 {
		c.err = true
	}

	return uint32(state >> (64 - n))
}

func (c *getBits) zeros(limit int) int {
	n := 0

	for {
		if c.bitsLeft <= 0 {
			c.refill()

			if c.bitsLeft <= 0 {
				c.err = true

				return 0
			}
		}

		z := bits.LeadingZeros64(c.state)

		if z >= c.bitsLeft {
			n += c.bitsLeft
			c.state, c.bitsLeft = 0, 0

			if n > limit {
				c.err = true

				return 0
			}

			continue
		}

		n += z

		if n > limit {
			c.err = true

			return 0
		}

		c.state <<= uint(z) + 1
		c.bitsLeft -= z + 1

		return n
	}
}

func (c *getBits) peek(n int) uint32 {
	if n == 0 {
		return 0
	}

	if uint32(n) > uint32(c.bitsLeft) {
		c.refill()
	}

	return uint32(c.state >> (64 - n))
}

func (c *getBits) skip(n int) {
	for n > 32 {
		c.bits(32)
		n -= 32
	}

	c.bits(n)
}

func (c *getBits) ue() uint32 {
	if c.bitsLeft < 32 {
		c.refill()
	}

	if z := bits.LeadingZeros64(c.state); 2*z < c.bitsLeft {
		v := uint32(c.state>>(63-2*uint(z))) - 1
		c.state <<= 2*uint(z) + 1
		c.bitsLeft -= 2*z + 1

		return v
	}

	n := c.zeros(31)
	if n == 0 {
		return 0
	}

	return 1<<n - 1 + c.bits(n)
}

func (c *getBits) se() int32 {
	v := c.ue()
	k := int32((v + 1) / 2)

	if v&1 == 0 {
		return -k
	}

	return k
}

func (c *getBits) te(max uint32) uint32 {
	if max > 1 {
		return c.ue()
	}

	return 1 - c.bit()
}

func (c *getBits) pos() int {
	return c.index*8 - c.bitsLeft
}

func (c *getBits) byteAlign() {
	if n := c.pos() & 7; n != 0 {
		c.bits(8 - n)
	}
}

func (c *getBits) moreRBSPData() bool {
	p := c.pos()
	byteOff, bitOff := p>>3, p&7

	if byteOff >= len(c.data) {
		return false
	}

	last := len(c.data)
	for last > byteOff && c.data[last-1] == 0 {
		last--
	}

	if last <= byteOff {
		return false
	}

	if byteOff < last-1 {
		return true
	}

	return bitOff < 7-bits.TrailingZeros8(c.data[byteOff])
}
