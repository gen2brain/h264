package avc

import (
	"math/rand/v2"
	"testing"
)

func TestGetBits(t *testing.T) {
	var c getBits

	c.init([]byte{0b10100011, 0b11000000})

	reads := []struct {
		n    int
		want uint32
	}{
		{4, 0b1010},
		{4, 0b0011},
		{2, 0b11},
	}

	for _, r := range reads {
		if got := c.bits(r.n); got != r.want {
			t.Fatalf("bits(%d) = %b, want %b", r.n, got, r.want)
		}
	}

	if c.err {
		t.Error("err set")
	}
}

func TestUE(t *testing.T) {
	c := getBits{}
	c.init([]byte{0xA6, 0x40})

	for want := range uint32(4) {
		if got := c.ue(); got != want {
			t.Fatalf("ue = %d, want %d", got, want)
		}
	}
}

func TestSE(t *testing.T) {
	c := getBits{}
	c.init([]byte{0xA6, 0x42, 0x80})

	for _, want := range []int32{0, 1, -1, 2, -2} {
		if got := c.se(); got != want {
			t.Fatalf("se = %d, want %d", got, want)
		}
	}
}

func TestExpGolombAgainstSpec(t *testing.T) {
	r := rand.New(rand.NewPCG(1, 2))

	for range 4096 {
		v := r.Uint32N(1 << 20)

		var w bitWriter
		w.ue(v)
		w.stop()

		c := getBits{}
		c.init(w.buf)

		if got := c.ue(); got != v {
			t.Fatalf("ue round trip: %d != %d", got, v)
		}

		s := int32(v) - int32(1<<19)

		w = bitWriter{}
		w.se(s)
		w.stop()

		c.init(w.buf)

		if got := c.se(); got != s {
			t.Fatalf("se round trip: %d != %d", got, s)
		}
	}
}

func TestTE(t *testing.T) {
	var w bitWriter
	w.bit(0)
	w.bit(1)
	w.stop()

	c := getBits{}
	c.init(w.buf)

	if got := c.te(1); got != 1 {
		t.Errorf("te(1) with bit 0 = %d, want 1", got)
	}

	if got := c.te(1); got != 0 {
		t.Errorf("te(1) with bit 1 = %d, want 0", got)
	}

	w = bitWriter{}
	w.ue(5)
	w.stop()

	c.init(w.buf)

	if got := c.te(7); got != 5 {
		t.Errorf("te(7) = %d, want 5", got)
	}
}

func TestPeekDoesNotConsume(t *testing.T) {
	c := getBits{}
	c.init([]byte{0xDE, 0xAD, 0xBE, 0xEF})

	for _, n := range []int{1, 3, 8, 16, 24, 32} {
		c.init([]byte{0xDE, 0xAD, 0xBE, 0xEF})

		peeked := c.peek(n)
		if c.pos() != 0 {
			t.Fatalf("peek(%d) advanced to %d", n, c.pos())
		}

		if got := c.bits(n); got != peeked {
			t.Fatalf("peek(%d) = %x, bits = %x", n, peeked, got)
		}
	}
}

func TestOverreadSetsErr(t *testing.T) {
	c := getBits{}
	c.init([]byte{0xFF})

	if got := c.bits(8); got != 0xFF {
		t.Fatalf("bits(8) = %x", got)
	}

	if c.err {
		t.Fatal("err set after reading exactly the data")
	}

	c.bits(8)

	if !c.err {
		t.Error("err not set after reading past the data")
	}
}

func TestMoreRBSPData(t *testing.T) {
	tests := []struct {
		data []byte
		read int
		want bool
	}{
		{[]byte{0x80}, 0, false},
		{[]byte{0xC0}, 0, true},
		{[]byte{0xC0}, 1, false},
		{[]byte{0xFF, 0x80}, 4, true},
		{[]byte{0xFF, 0x80}, 8, false},
		{[]byte{0x81, 0x00, 0x00}, 0, true},
		{[]byte{}, 0, false},
	}

	for _, tt := range tests {
		c := getBits{}
		c.init(tt.data)
		c.skip(tt.read)

		if got := c.moreRBSPData(); got != tt.want {
			t.Errorf("moreRBSPData(%x, after %d bits) = %v, want %v", tt.data, tt.read, got, tt.want)
		}
	}
}

func TestByteAlign(t *testing.T) {
	c := getBits{}
	c.init([]byte{0xFF, 0xFF, 0xFF})

	for _, n := range []int{1, 3, 7, 8, 9} {
		c.init([]byte{0xFF, 0xFF, 0xFF})
		c.skip(n)
		c.byteAlign()

		if c.pos()&7 != 0 {
			t.Errorf("after %d bits, byteAlign left pos %d", n, c.pos())
		}

		if want := (n + 7) / 8 * 8; c.pos() != want {
			t.Errorf("after %d bits, byteAlign gave pos %d, want %d", n, c.pos(), want)
		}
	}
}

type bitWriter struct {
	buf  []byte
	nbit int
}

func (w *bitWriter) bit(b uint32) {
	if w.nbit%8 == 0 {
		w.buf = append(w.buf, 0)
	}

	if b != 0 {
		w.buf[w.nbit/8] |= 1 << (7 - w.nbit%8)
	}

	w.nbit++
}

func (w *bitWriter) bits(v uint32, n int) {
	for i := n - 1; i >= 0; i-- {
		w.bit(v >> i & 1)
	}
}

func (w *bitWriter) ue(v uint32) {
	n := 0
	for 1<<(n+1)-1 <= v {
		n++
	}

	w.bits(0, n)
	w.bits(v+1, n+1)
}

func (w *bitWriter) se(v int32) {
	if v > 0 {
		w.ue(uint32(2*v - 1))

		return
	}

	w.ue(uint32(-2 * v))
}

func (w *bitWriter) stop() {
	w.bit(1)

	for w.nbit%8 != 0 {
		w.bit(0)
	}
}
