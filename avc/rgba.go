package avc

import (
	"image"
	"math"
)

type rgbMatrix struct {
	y, rv, gu, gv, bu, k int32

	yOff int32
	kind uint8
}

const (
	matrixYCbCr = iota
	matrixGBR
	matrixYCgCo
)

func newRGBMatrix(kr, kb float64, full bool) rgbMatrix {
	sy, sc, yOff := 255.0/219, 255.0/224, int32(16)
	if full {
		sy, sc, yOff = 1, 1, 0
	}

	kg := 1 - kr - kb
	fix := func(v float64) int32 { return int32(math.Round(v * 65536)) }

	m := rgbMatrix{
		y:    fix(sy),
		rv:   fix(sc * 2 * (1 - kr)),
		gu:   fix(-sc * 2 * (1 - kb) * kb / kg),
		gv:   fix(-sc * 2 * (1 - kr) * kr / kg),
		bu:   fix(sc * 2 * (1 - kb)),
		yOff: yOff,
	}

	m.k = 1<<15 - m.yOff*m.y

	return m
}

func (p *Picture) rgbMatrix() rgbMatrix {
	c := p.Color

	var kr, kb float64

	switch c.Matrix {
	case 0, 8:
		m := newRGBMatrix(0.299, 0.114, c.FullRange)

		m.kind = matrixGBR
		if c.Matrix == 8 {
			m.kind = matrixYCgCo
		}

		m.rv = int32(math.Round(65536 * 255.0 / 224))
		if c.FullRange {
			m.rv = 65536
		}

		return m
	case 1:
		kr, kb = 0.2126, 0.0722
	case 4:
		kr, kb = 0.30, 0.11
	case 5, 6:
		kr, kb = 0.299, 0.114
	case 7:
		kr, kb = 0.212, 0.087
	case 9, 10:
		kr, kb = 0.2627, 0.0593
	default:
		kr, kb = 0.299, 0.114
		if p.CropW > 1024 || p.CropH > 576 {
			kr, kb = 0.2126, 0.0722
		}
	}

	return newRGBMatrix(kr, kb, c.FullRange)
}

func clampByte(v int32) uint8 {
	return uint8(min(max(v, 0), 255))
}

func (m *rgbMatrix) pixel(px []uint8, y, cb, cr int32) {
	switch m.kind {
	case matrixGBR:
		px[0] = clampByte((cr*m.y + m.k) >> 16)
		px[1] = clampByte((y*m.y + m.k) >> 16)
		px[2] = clampByte((cb*m.y + m.k) >> 16)
	case matrixYCgCo:
		yy := y*m.y - m.yOff*m.y
		cg := (cb - 128) * m.rv
		co := (cr - 128) * m.rv
		t := yy - cg
		px[0] = clampByte((t + co + 1<<15) >> 16)
		px[1] = clampByte((yy + cg + 1<<15) >> 16)
		px[2] = clampByte((t - co + 1<<15) >> 16)
	default:
		yy := y*m.y + m.k
		cb -= 128
		cr -= 128
		px[0] = clampByte((yy + m.rv*cr) >> 16)
		px[1] = clampByte((yy + m.gu*cb + m.gv*cr) >> 16)
		px[2] = clampByte((yy + m.bu*cb) >> 16)
	}

	px[3] = 0xff
}

func (m *rgbMatrix) row(dst, y, cb, cr []uint8, half bool) {
	n := len(y)

	i := 0
	if m.kind == matrixYCbCr {
		i = rgbaRow(dst, y, cb, cr, m, half)
	}

	for ; i < n; i++ {
		c := i
		if half {
			c = i / 2
		}

		m.pixel(dst[4*i:4*i+4], int32(y[i]), int32(cb[c]), int32(cr[c]))
	}
}

func (m *rgbMatrix) pixel16(px []uint8, y, cb, cr int64, shift, shiftC uint) {
	s := max(shift, shiftC)

	y <<= s - shift
	cb <<= s - shiftC
	cr <<= s - shiftC

	if m.kind != matrixYCbCr {
		down := func(v int64) int32 {
			if s == 0 {
				return int32(v)
			}

			return int32((v + 1<<(s-1)) >> s)
		}

		m.pixel(px, down(y), down(cb), down(cr))

		return
	}

	yy := (y-int64(m.yOff)<<s)*int64(m.y) + 1<<(15+s)
	cb -= 128 << s
	cr -= 128 << s

	px[0] = clampByte(int32((yy + int64(m.rv)*cr) >> (16 + s)))
	px[1] = clampByte(int32((yy + int64(m.gu)*cb + int64(m.gv)*cr) >> (16 + s)))
	px[2] = clampByte(int32((yy + int64(m.bu)*cb) >> (16 + s)))
	px[3] = 0xff
}

func (m *rgbMatrix) row16(dst []uint8, y, cb, cr []uint16, shift, shiftC, hs uint) {
	if m.kind != matrixYCbCr || shift != shiftC || shift > 4 {
		for i := range y {
			c := i >> hs
			m.pixel16(dst[4*i:4*i+4], int64(y[i]), int64(cb[c]), int64(cr[c]), shift, shiftC)
		}

		return
	}

	s := 16 + shift
	k := int32(1)<<(s-1) - m.yOff<<shift*m.y
	mid := int32(128) << shift

	for i := range y {
		c := i >> hs

		yy := int32(y[i])*m.y + k
		u, v := int32(cb[c])-mid, int32(cr[c])-mid

		px := dst[4*i : 4*i+4 : 4*i+4]
		px[0] = clampByte((yy + m.rv*v) >> s)
		px[1] = clampByte((yy + m.gu*u + m.gv*v) >> s)
		px[2] = clampByte((yy + m.bu*u) >> s)
		px[3] = 0xff
	}
}

// ToRGBA converts the visible picture, the cropping rectangle, into dst at
// dst.Rect.Min using the matrix and range in Color. A matrix the stream leaves
// unspecified is taken as BT.709 above 1024x576 and BT.601 otherwise. Rows and
// columns beyond either rectangle are left alone.
func (p *Picture) ToRGBA(dst *image.RGBA) {
	w, h := min(p.CropW, dst.Rect.Dx()), min(p.CropH, dst.Rect.Dy())
	if w <= 0 || h <= 0 {
		return
	}

	m := p.rgbMatrix()

	sx, sy := 1, 1
	if p.WidthC != 0 {
		sx, sy = p.Width/p.WidthC, p.Height/p.HeightC
	}

	cx0 := p.CropX / sx
	cw := (p.CropX+w-1)/sx - cx0 + 1

	var grey []uint8
	var grey16 []uint16

	if p.WidthC == 0 {
		if p.Y16 != nil {
			grey16 = make([]uint16, w)
			for i := range grey16 {
				grey16[i] = 1 << (p.BitDepth - 1)
			}
		} else {
			grey = make([]uint8, w)
			for i := range grey {
				grey[i] = 128
			}
		}

		cw = w
	}

	half := sx == 2

	for r := range h {
		ly := p.CropY + r
		cy := ly / sy

		out := dst.Pix[r*dst.Stride:][:w*4]

		if p.Y16 == nil {
			y := p.Y[ly*p.StrideY+p.CropX:][:w]

			cb, cr := grey, grey
			if p.WidthC != 0 {
				cb = p.Cb[cy*p.StrideC+cx0:][:cw]
				cr = p.Cr[cy*p.StrideC+cx0:][:cw]
			}

			m.row(out, y, cb, cr, half)

			continue
		}

		y := p.Y16[ly*p.StrideY+p.CropX:][:w]

		cb, cr := grey16, grey16
		if p.WidthC != 0 {
			cb = p.Cb16[cy*p.StrideC+cx0:][:cw]
			cr = p.Cr16[cy*p.StrideC+cx0:][:cw]
		}

		shift, shiftC := uint(p.BitDepth-8), uint(p.BitDepthC-8)
		if p.WidthC == 0 {
			shiftC = shift
		}

		hs := uint(0)
		if half {
			hs = 1
		}

		m.row16(out, y, cb, cr, shift, shiftC, hs)
	}
}
