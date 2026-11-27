package avc

import (
	"bytes"
	"fmt"
	"image"
	"image/color"
	"math"
	"os"
	"os/exec"
	"path/filepath"
	"testing"
)

func testMatrices() map[string]rgbMatrix {
	out := map[string]rgbMatrix{}

	for _, c := range []struct {
		name   string
		kr, kb float64
	}{{"601", 0.299, 0.114}, {"709", 0.2126, 0.0722}, {"2020", 0.2627, 0.0593}} {
		out[c.name+" limited"] = newRGBMatrix(c.kr, c.kb, false)
		out[c.name+" full"] = newRGBMatrix(c.kr, c.kb, true)
	}

	return out
}

func TestRGBARowExhaustive(t *testing.T) {
	if testing.Short() {
		t.Skip("2^24 samples per matrix")
	}

	const n = 1 << 12

	y := make([]uint8, n)
	cb := make([]uint8, n)
	cr := make([]uint8, n)
	got := make([]uint8, 4*n)
	want := make([]uint8, 4*n)

	for name, m := range testMatrices() {
		for _, half := range []bool{false, true} {
			for block := range 1 << 24 / n {
				for i := range n {
					v := block*n + i

					y[i] = uint8(v)
					cb[i], cr[i] = uint8(v>>8), uint8(v>>16)

					if half {
						c := (block*n + i/2*2) ^ i&1
						cb[i/2], cr[i/2] = uint8(c>>8), uint8(c>>16)
					}
				}

				done := rgbaRow(got, y, cb, cr, &m, half)
				if done == 0 {
					t.Skipf("no row kernel on this machine")
				}

				for i := range done {
					c := i
					if half {
						c = i / 2
					}

					m.pixel(want[4*i:4*i+4], int32(y[i]), int32(cb[c]), int32(cr[c]))
				}

				if !bytes.Equal(got[:4*done], want[:4*done]) {
					for i := range done {
						if !bytes.Equal(got[4*i:4*i+4], want[4*i:4*i+4]) {
							t.Fatalf("%s half %v, y %d cb %d cr %d: %v, want %v", name, half,
								y[i], cb[i], cr[i], got[4*i:4*i+4], want[4*i:4*i+4])
						}
					}
				}
			}
		}
	}
}

func TestRGBARowLengths(t *testing.T) {
	m := newRGBMatrix(0.2126, 0.0722, false)

	for n := 1; n <= 70; n++ {
		y := make([]uint8, n)
		cb := make([]uint8, n)
		cr := make([]uint8, n)

		for i := range n {
			y[i], cb[i], cr[i] = uint8(37*i+11), uint8(91*i+5), uint8(53*i+200)
		}

		for _, half := range []bool{false, true} {
			got := make([]uint8, 4*n+8)
			want := make([]uint8, 4*n+8)

			m.row(got, y, cb, cr, half)

			for i := range n {
				c := i
				if half {
					c = i / 2
				}

				m.pixel(want[4*i:4*i+4], int32(y[i]), int32(cb[c]), int32(cr[c]))
			}

			if !bytes.Equal(got, want) {
				t.Fatalf("n %d half %v: %v, want %v", n, half, got, want)
			}
		}
	}
}

func TestToRGBAAgainstFFmpeg(t *testing.T) {
	if _, err := exec.LookPath("ffmpeg"); err != nil {
		t.Skip("ffmpeg not on PATH")
	}

	for _, c := range []struct {
		name  string
		limit int
	}{
		{"p_cabac.264", 3}, {"i422_inter.264", 3}, {"i444_inter.264", 1},
		{"crop_130x98.264", 3}, {"color_full_709.264", 3},
	} {
		path := filepath.Join("testdata", c.name)

		want, err := exec.Command("ffmpeg", "-v", "error", "-i", path, "-sws_flags", "neighbor+accurate_rnd",
			"-f", "rawvideo", "-pix_fmt", "rgba", "-").Output()
		if err != nil {
			t.Fatalf("%s: ffmpeg: %v", c.name, err)
		}

		got, err := toRGBAStream(path)
		if err != nil {
			t.Fatal(err)
		}

		if len(got) != len(want) {
			t.Fatalf("%s: %d bytes, ffmpeg %d", c.name, len(got), len(want))
		}

		worst := 0

		for i := range got {
			worst = max(worst, int(got[i])-int(want[i]), int(want[i])-int(got[i]))
		}

		if worst > c.limit {
			t.Errorf("%s: off by up to %d, want at most %d", c.name, worst, c.limit)
		}
	}
}

func toRGBAStream(path string) ([]byte, error) {
	pics, err := decodeFileForRGBA(path)
	if err != nil {
		return nil, err
	}

	var out []byte

	for _, p := range pics {
		img := image.NewRGBA(image.Rect(0, 0, p.CropW, p.CropH))
		p.ToRGBA(img)
		out = append(out, img.Pix...)
	}

	return out, nil
}

func decodeFileForRGBA(path string) ([]*Picture, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}

	d := Decoder{Threads: 1}

	var pics []*Picture

	for _, n := range SplitAnnexB(data) {
		out, err := d.DecodeNAL(n)
		if err != nil {
			return nil, fmt.Errorf("%s: %w", path, err)
		}

		pics = append(pics, out...)
	}

	return append(pics, d.Flush()...), nil
}

func TestToRGBAHighBitDepth(t *testing.T) {
	for _, depth := range []int{9, 10, 12, 14} {
		for _, full := range []bool{false, true} {
			const w, h = 64, 4

			p := &Picture{
				Width: w, Height: h, CropW: w, CropH: h,
				ChromaFormat: 3, BitDepth: depth, BitDepthC: depth,
				Color:   Color{FullRange: full, Primaries: 1, Transfer: 1, Matrix: 1},
				Y16:     make([]uint16, w*h),
				Cb16:    make([]uint16, w*h),
				Cr16:    make([]uint16, w*h),
				StrideY: w, StrideC: w, WidthC: w, HeightC: h,
			}

			maxV := 1<<depth - 1

			for i := range p.Y16 {
				p.Y16[i] = uint16(i * 7919 % (maxV + 1))
				p.Cb16[i] = uint16(i * 104729 % (maxV + 1))
				p.Cr16[i] = uint16(i * 1299709 % (maxV + 1))
			}

			img := image.NewRGBA(image.Rect(0, 0, w, h))
			p.ToRGBA(img)

			scale := float64(int(1) << (depth - 8))
			kr, kb := 0.2126, 0.0722
			kg := 1 - kr - kb

			for i := range p.Y16 {
				y, cb, cr := float64(p.Y16[i])/scale, float64(p.Cb16[i])/scale-128, float64(p.Cr16[i])/scale-128

				sy, sc := 255.0/219, 255.0/224
				if full {
					sy, sc = 1, 1
				} else {
					y -= 16
				}

				y *= sy
				want := [3]float64{
					y + sc*2*(1-kr)*cr,
					y - sc*2*(1-kb)*kb/kg*cb - sc*2*(1-kr)*kr/kg*cr,
					y + sc*2*(1-kb)*cb,
				}

				for c, v := range want {
					v = math.Round(min(max(v, 0), 255))
					if d := math.Abs(float64(img.Pix[4*i+c]) - v); d > 1 {
						t.Fatalf("%d-bit full %v, sample %d (%d %d %d): channel %d is %d, want %v", depth, full, i,
							p.Y16[i], p.Cb16[i], p.Cr16[i], c, img.Pix[4*i+c], v)
					}
				}
			}
		}
	}
}

func BenchmarkToRGBA(b *testing.B) {
	for _, c := range []struct {
		name   string
		format int
		depth  int
	}{{"420", 1, 8}, {"422", 2, 8}, {"444", 3, 8}, {"420-10bit", 1, 10}} {
		b.Run(c.name, func(b *testing.B) {
			const w, h = 1920, 1080

			wc, hc := w/2, h/2
			switch c.format {
			case 2:
				hc = h
			case 3:
				wc, hc = w, h
			}

			p := &Picture{
				Width: w, Height: h, CropW: w, CropH: h, ChromaFormat: c.format,
				BitDepth: c.depth, BitDepthC: c.depth, Color: Color{Primaries: 1, Transfer: 1, Matrix: 1},
				StrideY: w, StrideC: wc, WidthC: wc, HeightC: hc,
			}

			if c.depth > 8 {
				p.Y16, p.Cb16, p.Cr16 = make([]uint16, w*h), make([]uint16, wc*hc), make([]uint16, wc*hc)
			} else {
				p.Y, p.Cb, p.Cr = make([]uint8, w*h), make([]uint8, wc*hc), make([]uint8, wc*hc)
				for i := range p.Y {
					p.Y[i] = uint8(i)
				}
			}

			img := image.NewRGBA(image.Rect(0, 0, w, h))

			b.SetBytes(w * h)

			for b.Loop() {
				p.ToRGBA(img)
			}
		})
	}
}

func TestToRGBAOtherMatrices(t *testing.T) {
	cases := []struct {
		color     Color
		y, cb, cr uint8
		r, g, b   uint8
	}{
		{Color{Matrix: 0, FullRange: true}, 10, 20, 30, 30, 10, 20},
		{Color{Matrix: 0}, 16, 235, 126, 128, 0, 255},
		{Color{Matrix: 8, FullRange: true}, 100, 138, 118, 80, 110, 100},
		{Color{Matrix: 8}, 16, 128, 128, 0, 0, 0},
		{Color{Matrix: 8}, 235, 128, 128, 255, 255, 255},
	}

	for _, c := range cases {
		p := &Picture{
			Width: 1, Height: 1, CropW: 1, CropH: 1, ChromaFormat: 3, BitDepth: 8, BitDepthC: 8,
			Color: c.color, Y: []uint8{c.y}, Cb: []uint8{c.cb}, Cr: []uint8{c.cr},
			StrideY: 1, StrideC: 1, WidthC: 1, HeightC: 1,
		}

		img := image.NewRGBA(image.Rect(0, 0, 1, 1))
		p.ToRGBA(img)

		if got := [3]uint8(img.Pix[:3]); got != [3]uint8{c.r, c.g, c.b} {
			t.Errorf("%+v, %d %d %d: %v, want %d %d %d", c.color, c.y, c.cb, c.cr, got, c.r, c.g, c.b)
		}
	}
}

func TestToRGBASubImage(t *testing.T) {
	pics, err := decodeFileForRGBA(filepath.Join("testdata", "crop_130x98.264"))
	if err != nil {
		t.Fatal(err)
	}

	p := pics[0]

	whole := image.NewRGBA(image.Rect(0, 0, p.CropW, p.CropH))
	p.ToRGBA(whole)

	canvas := image.NewRGBA(image.Rect(-3, -2, p.CropW+10, p.CropH+7))
	for i := range canvas.Pix {
		canvas.Pix[i] = 0x5a
	}

	at := image.Rect(5, 4, 5+p.CropW, 4+p.CropH)
	p.ToRGBA(canvas.SubImage(at).(*image.RGBA))

	for y := canvas.Rect.Min.Y; y < canvas.Rect.Max.Y; y++ {
		for x := canvas.Rect.Min.X; x < canvas.Rect.Max.X; x++ {
			got := canvas.RGBAAt(x, y)

			want := color.RGBA{0x5a, 0x5a, 0x5a, 0x5a}
			if image.Pt(x, y).In(at) {
				want = whole.RGBAAt(x-at.Min.X, y-at.Min.Y)
			}

			if got != want {
				t.Fatalf("pixel %d,%d is %v, want %v", x, y, got, want)
			}
		}
	}
}
