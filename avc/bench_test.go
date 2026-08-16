package avc

import (
	"os"
	"path/filepath"
	"testing"
)

func benchStream(b *testing.B, name string) {
	b.Helper()

	data, err := os.ReadFile(filepath.Join("testdata", name))
	if err != nil {
		b.Skip(err)
	}

	nals := SplitAnnexB(data)

	var pixels int64

	b.ReportAllocs()
	b.ResetTimer()

	for b.Loop() {
		var d Decoder

		for _, nal := range nals {
			out, err := d.DecodeNAL(nal)
			if err != nil {
				b.Fatal(err)
			}

			for _, p := range out {
				pixels += int64(p.Width * p.Height)
				p.Release()
			}
		}

		for _, p := range d.Flush() {
			pixels += int64(p.Width * p.Height)
			p.Release()
		}
	}

	b.StopTimer()

	if n := b.Elapsed().Seconds(); n > 0 {
		b.ReportMetric(float64(pixels)/n/1e6, "Mpixel/s")
	}
}

func BenchmarkDecodeIntra(b *testing.B)   { benchStream(b, "intra_cabac_qp26.264") }
func BenchmarkDecodeP(b *testing.B)       { benchStream(b, "p_cabac.264") }
func BenchmarkDecodeB(b *testing.B)       { benchStream(b, "b_temporal.264") }
func BenchmarkDecodeCAVLC(b *testing.B)   { benchStream(b, "p_cavlc.264") }
func BenchmarkDecodeMbaff(b *testing.B)   { benchStream(b, "cabac_mbaff_bands_p.264") }
func BenchmarkDecode320x240(b *testing.B) { benchStream(b, "realworld_320x240.264") }
func BenchmarkDecode720p(b *testing.B)    { benchStream(b, "realworld_720p.264") }

func benchMcCopy(b *testing.B, w, h int, asm bool) {
	b.Helper()

	k := mcCopy8Asm
	if asm && k == nil {
		b.Skip("no kernel compiled in")
	}

	const stride = 1280

	src := make([]uint8, stride*32)
	dst := make([]uint8, stride*32)

	b.SetBytes(int64(w * h))
	b.ResetTimer()

	for b.Loop() {
		if asm {
			k(dst, stride, src, stride, w, h)
		} else {
			mcCopy(dst, 0, stride, src, 0, stride, w, h)
		}
	}
}

func BenchmarkMcCopy16x16Go(b *testing.B)  { benchMcCopy(b, 16, 16, false) }
func BenchmarkMcCopy16x16Asm(b *testing.B) { benchMcCopy(b, 16, 16, true) }
func BenchmarkMcCopy8x8Go(b *testing.B)    { benchMcCopy(b, 8, 8, false) }
func BenchmarkMcCopy8x8Asm(b *testing.B)   { benchMcCopy(b, 8, 8, true) }
func BenchmarkMcCopy4x4Go(b *testing.B)    { benchMcCopy(b, 4, 4, false) }
func BenchmarkMcCopy4x4Asm(b *testing.B)   { benchMcCopy(b, 4, 4, true) }

func benchMcTap(b *testing.B, vertical bool, w, h int, asm bool) {
	b.Helper()

	k := mcTapHAsm
	if vertical {
		k = mcTapVAsm
	}

	if asm && k == nil {
		b.Skip("no kernel compiled in")
	}

	const stride = 1280

	src := make([]uint8, stride*32)
	dst := make([]uint8, stride*32)

	for i := range src {
		src[i] = uint8(i * 7)
	}

	off := 4*stride + 8

	b.SetBytes(int64(w * h))
	b.ResetTimer()

	for b.Loop() {
		switch {
		case asm:
			k(dst, 0, stride, src, off, stride, w, h, 1)
		case vertical:
			mcTapV(dst, 0, stride, src, off, stride, w, h, 1, 255)
		default:
			mcTapH(dst, 0, stride, src, off, stride, w, h, 1, 255)
		}
	}
}

func BenchmarkMcTapH16x16Go(b *testing.B)  { benchMcTap(b, false, 16, 16, false) }
func BenchmarkMcTapH16x16Asm(b *testing.B) { benchMcTap(b, false, 16, 16, true) }
func BenchmarkMcTapH8x8Go(b *testing.B)    { benchMcTap(b, false, 8, 8, false) }
func BenchmarkMcTapH8x8Asm(b *testing.B)   { benchMcTap(b, false, 8, 8, true) }
func BenchmarkMcTapH4x4Go(b *testing.B)    { benchMcTap(b, false, 4, 4, false) }
func BenchmarkMcTapH4x4Asm(b *testing.B)   { benchMcTap(b, false, 4, 4, true) }

func BenchmarkMcTapV16x16Go(b *testing.B)  { benchMcTap(b, true, 16, 16, false) }
func BenchmarkMcTapV16x16Asm(b *testing.B) { benchMcTap(b, true, 16, 16, true) }
func BenchmarkMcTapV8x8Go(b *testing.B)    { benchMcTap(b, true, 8, 8, false) }
func BenchmarkMcTapV8x8Asm(b *testing.B)   { benchMcTap(b, true, 8, 8, true) }
func BenchmarkMcTapV4x4Go(b *testing.B)    { benchMcTap(b, true, 4, 4, false) }
func BenchmarkMcTapV4x4Asm(b *testing.B)   { benchMcTap(b, true, 4, 4, true) }
