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
func BenchmarkDecodeB(b *testing.B)       { benchStream(b, "b_cabac.264") }
func BenchmarkDecodeCAVLC(b *testing.B)   { benchStream(b, "p_cavlc.264") }
func BenchmarkDecodeMbaff(b *testing.B)   { benchStream(b, "cabac_mbaff_bands_p.264") }
func BenchmarkDecode320x240(b *testing.B) { benchStream(b, "realworld_320x240.264") }
func BenchmarkDecode720p(b *testing.B)    { benchStream(b, "realworld_720p.264") }
