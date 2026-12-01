package avc

import (
	"sync"
	"sync/atomic"
)

type pixel interface{ ~uint8 | ~uint16 }

// Picture is one decoded picture. Planes hold either 8-bit or 16-bit samples
// depending on the bit depth, with Stride in samples.
type Picture struct {
	// Width and Height are the coded size, a multiple of 16.
	Width, Height int

	// CropX, CropY, CropW and CropH are the cropping rectangle of 7.4.2.1.1.
	CropX, CropY int
	CropW, CropH int

	// ChromaFormat is 0 for monochrome, 1 for 4:2:0, 2 for 4:2:2 and 3 for 4:4:4.
	ChromaFormat int

	// BitDepth and BitDepthC are the luma and chroma bit depths; above 8 the samples are in
	// Y16, Cb16 and Cr16.
	BitDepth  int
	BitDepthC int

	// POC is the picture order count.
	POC int

	// Color is the color description of the sequence the picture belongs to.
	Color Color

	// SARWidth and SARHeight are the sample aspect ratio, 0:0 when unspecified.
	SARWidth, SARHeight int

	Y, Cb, Cr       []uint8
	Y16, Cb16, Cr16 []uint16

	// Surface is the accelerator's memory, which holds the picture instead of the planes.
	Surface any

	StrideY, StrideC int
	WidthC, HeightC  int

	col      []mvInfo
	colW     int
	colField []bool

	fieldCoded bool

	pairCoded bool

	fields [2]*Picture
	views  [3]*Picture

	separate bool

	pool *picPool

	refs int32

	prog *progress

	accel Accelerator
	pocs  [2]int
}

func (p *Picture) plane(id int) *Picture {
	if v := p.views[id]; v != nil {
		return v
	}

	v := new(Picture)
	*v = *p

	v.pool, v.refs = nil, 0
	v.fields = [2]*Picture{}
	v.views = [3]*Picture{}

	switch id {
	case 1:
		v.Y, v.Y16 = p.Cb, p.Cb16
	case 2:
		v.Y, v.Y16 = p.Cr, p.Cr16
	}

	v.StrideY = p.StrideC
	v.WidthC, v.HeightC = 0, 0

	if p.separate {
		third := len(p.col) / 3
		v.col = p.col[id*third:][:third]
	}

	p.views[id] = v

	return v
}

func (p *Picture) buildViews() {
	planes := p.separate || p.ChromaFormat == 3

	if planes {
		for id := range p.views {
			v := p.plane(id)
			v.prog = p.prog

			v.field(parTop).prog = p.prog
			v.field(parBot).prog = p.prog
		}
	}

	for par := range 2 {
		f := p.field(par)
		f.prog = p.prog

		if planes {
			for id := range f.views {
				f.plane(id).prog = p.prog
			}
		}
	}
}

func (p *Picture) field(bottom int) *Picture {
	if f := p.fields[bottom]; f != nil {
		return f
	}

	f := new(Picture)
	*f = *p

	f.pool, f.refs = nil, 0
	f.fields = [2]*Picture{}
	f.views = [3]*Picture{}

	f.Height = p.Height / 2
	f.HeightC = p.HeightC / 2
	f.CropH = p.CropH / 2
	f.CropY = p.CropY / 2

	f.StrideY = p.StrideY * 2
	f.StrideC = p.StrideC * 2

	if p.accel != nil {
		p.fields[bottom] = f

		return f
	}

	if p.Y16 != nil {
		f.Y16 = p.Y16[bottom*p.StrideY:]
		f.Cb16 = p.Cb16[bottom*p.StrideC:]
		f.Cr16 = p.Cr16[bottom*p.StrideC:]
	} else {
		f.Y = p.Y[bottom*p.StrideY:]
		f.Cb = p.Cb[bottom*p.StrideC:]
		f.Cr = p.Cr[bottom*p.StrideC:]
	}

	half := len(p.col) / 2
	f.col = p.col[bottom*half:][:half]
	f.colField = p.colField[bottom*len(p.colField)/2:][:len(p.colField)/2]

	p.fields[bottom] = f

	return f
}

// Release hands the picture's memory back to the decoder that produced it, to
// be reused by a later picture. It is optional: one that is never released is
// collected as any other value would be. Reading the planes afterwards is a
// mistake; releasing twice is not, and does nothing.
func (p *Picture) Release() {
	p.release()
}

func (p *Picture) acquire() {
	if p != nil {
		atomic.AddInt32(&p.refs, 1)
	}
}

func (p *Picture) release() {
	if p == nil || atomic.LoadInt32(&p.refs) == 0 {
		return
	}

	if atomic.AddInt32(&p.refs, -1) > 0 {
		return
	}

	if p.accel != nil {
		p.accel.FreeSurface(p.Surface)
		p.Surface = nil
		p.views = [3]*Picture{}
		p.fields = [2]*Picture{}

		return
	}

	b := picBufs{
		y: p.Y, cb: p.Cb, cr: p.Cr,
		y16: p.Y16, cb16: p.Cb16, cr16: p.Cr16,
		col:      p.col,
		colField: p.colField,
	}

	pool := p.pool
	p.pool = nil

	p.Y, p.Cb, p.Cr = nil, nil, nil
	p.Y16, p.Cb16, p.Cr16 = nil, nil, nil
	p.col = nil
	p.colField = nil
	p.views = [3]*Picture{}
	p.fields = [2]*Picture{}

	pool.put(p.geom(), b)
}

type picGeom struct {
	strideY, height  int
	strideC, heightC int
	blocks           int
	wide             bool
}

func (p *Picture) colPlanes() int {
	if p.separate {
		return 3
	}

	return 1
}

func (p *Picture) geom() picGeom {
	return picGeom{
		strideY: p.StrideY, height: p.Height,
		strideC: p.StrideC, heightC: p.HeightC,
		blocks: p.Width / 16 * (p.Height / 16) * 16 * p.colPlanes(),
		wide:   p.BitDepth > 8 || p.BitDepthC > 8,
	}
}

type picBufs struct {
	y, cb, cr       []uint8
	y16, cb16, cr16 []uint16
	col             []mvInfo
	colField        []bool
}

type picPool struct {
	mu   sync.Mutex
	geom picGeom
	free []picBufs
}

func (p *picPool) put(g picGeom, b picBufs) {
	if p == nil {
		return
	}

	p.mu.Lock()
	defer p.mu.Unlock()

	if g != p.geom || len(p.free) >= 32 {
		return
	}

	p.free = append(p.free, b)
}

func (p *picPool) get(g picGeom, zero bool) picBufs {
	p.mu.Lock()
	defer p.mu.Unlock()

	if p.geom != g {
		p.geom = g
		p.free = p.free[:0]
	}

	if n := len(p.free); n > 0 {
		b := p.free[n-1]
		p.free = p.free[:n-1]

		if zero {
			clear(b.y)
			clear(b.cb)
			clear(b.cr)
			clear(b.y16)
			clear(b.cb16)
			clear(b.cr16)
			clear(b.col)
			clear(b.colField)
		}

		return b
	}

	if g.wide {
		return picBufs{
			y16:      make([]uint16, g.strideY*g.height),
			cb16:     make([]uint16, g.strideC*g.heightC),
			cr16:     make([]uint16, g.strideC*g.heightC),
			col:      make([]mvInfo, g.blocks),
			colField: make([]bool, g.blocks/16),
		}
	}

	return picBufs{
		y:        make([]uint8, g.strideY*g.height),
		cb:       make([]uint8, g.strideC*g.heightC),
		cr:       make([]uint8, g.strideC*g.heightC),
		col:      make([]mvInfo, g.blocks),
		colField: make([]bool, g.blocks/16),
	}
}

func (d *Decoder) newPicture(s *SPS) *Picture {
	w := int(s.PicWidthInMbs()) * 16
	h := int(s.FrameHeightInMbs()) * 16

	wc, hc := 0, 0

	switch {
	case s.SeparateColorPlane:
		wc, hc = w, h
	case s.ChromaArrayType() != 0:
		wc = w / int(s.SubWidthC())
		hc = h / int(s.SubHeightC())
	}

	p := &Picture{
		Width: w, Height: h,
		CropW: s.Width(), CropH: s.Height(),
		ChromaFormat: int(s.ChromaArrayType()),
		Color:        s.Color(),
		BitDepth:     int(s.BitDepthY()),
		BitDepthC:    int(s.BitDepthC()),
		StrideY:      w,
		StrideC:      wc,
		WidthC:       wc,
		HeightC:      hc,
		pool:         &d.pool,
		separate:     s.SeparateColorPlane,
	}

	p.refs = 1
	p.SARWidth, p.SARHeight = s.SAR()

	if s.FrameCropping {
		unitX, unitY := s.cropUnits()

		p.CropX = int(unitX * s.CropLeft)
		p.CropY = int(unitY * s.CropTop)
	}

	if d.Accel != nil {
		p.accel = d.Accel

		return p
	}

	b := d.pool.get(p.geom(), s.SeparateColorPlane)

	p.Y, p.Cb, p.Cr = b.y, b.cb, b.cr
	p.Y16, p.Cb16, p.Cr16 = b.y16, b.cb16, b.cr16
	p.col, p.colW, p.colField = b.col, w/16, b.colField

	return p
}

func zeroRect(q *Picture, x, y, w, h int, subW, subH uint) {
	for r := range h {
		o := (y+r)*q.StrideY + x

		if q.Y16 != nil {
			clear(q.Y16[o : o+w])
		} else {
			clear(q.Y[o : o+w])
		}
	}

	if q.WidthC == 0 {
		return
	}

	cx, cy, cw, ch := x>>subW, y>>subH, w>>subW, h>>subH

	for r := range ch {
		o := (cy+r)*q.StrideC + cx

		if q.Y16 != nil {
			clear(q.Cb16[o : o+cw])
			clear(q.Cr16[o : o+cw])
		} else {
			clear(q.Cb[o : o+cw])
			clear(q.Cr[o : o+cw])
		}
	}
}

func (p *Picture) zeroField(bottom int) {
	f := p.field(bottom)

	for r := range f.Height {
		o := r * f.StrideY

		if f.Y16 != nil {
			clear(f.Y16[o : o+f.Width])
		} else {
			clear(f.Y[o : o+f.Width])
		}
	}

	for r := range f.HeightC {
		o := r * f.StrideC

		if f.Y16 != nil {
			clear(f.Cb16[o : o+f.WidthC])
			clear(f.Cr16[o : o+f.WidthC])
		} else {
			clear(f.Cb[o : o+f.WidthC])
			clear(f.Cr[o : o+f.WidthC])
		}
	}

	clear(f.col)
	clear(f.colField)
}
