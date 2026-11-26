package avc

import (
	"errors"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"testing"
)

// corpusStreams reads every bitstream under BENCH_CORPUS that this decoder
// accepts. One clip is not a measurement: the fractional-position mix alone
// varies by an order of magnitude between two streams of the same corpus, so a
// kernel is judged against the whole set rather than against a favourite.
func corpusStreams(b *testing.B) ([][]byte, int64) {
	b.Helper()

	root := os.Getenv("BENCH_CORPUS")
	if root == "" {
		b.Skip("set BENCH_CORPUS")
	}

	var paths []string

	err := filepath.WalkDir(root, func(path string, d os.DirEntry, err error) error {
		if err != nil || d.IsDir() {
			return nil
		}

		switch strings.ToLower(filepath.Ext(path)) {
		case ".264", ".h264", ".jsv", ".26l", ".avc":
			paths = append(paths, path)
		}

		return nil
	})
	if err != nil {
		b.Fatal(err)
	}

	sort.Strings(paths)

	var (
		streams [][]byte
		pixels  int64
	)

	for _, path := range paths {
		data, err := os.ReadFile(path)
		if err != nil {
			continue
		}

		n, err := benchPixels(data)
		if err != nil || n == 0 {
			continue
		}

		streams = append(streams, data)
		pixels += n
	}

	if len(streams) == 0 {
		b.Skip("no decodable streams in BENCH_CORPUS")
	}

	return streams, pixels
}

// benchPixels decodes one stream and reports its luma sample count, or an
// error for a stream this decoder refuses or cannot read.
func benchPixels(data []byte) (n int64, err error) {
	defer func() {
		if r := recover(); r != nil {
			err = errors.New("panic")
		}
	}()

	var d Decoder

	for _, nal := range SplitAnnexB(data) {
		out, err := d.DecodeNAL(nal)
		if err != nil {
			return 0, err
		}

		for _, p := range out {
			n += int64(p.Width * p.Height)
			p.Release()
		}
	}

	for _, p := range d.Flush() {
		n += int64(p.Width * p.Height)
		p.Release()
	}

	return n, nil
}

// BenchmarkCorpus is the measurement a SIMD change is judged by.
func BenchmarkCorpus(b *testing.B) {
	streams, pixels := corpusStreams(b)

	b.Logf("%d streams, %.1f Mpixel per pass", len(streams), float64(pixels)/1e6)

	b.Run("serial", func(b *testing.B) { benchCorpus(b, streams, pixels, 1) })
	b.Run("threaded", func(b *testing.B) { benchCorpus(b, streams, pixels, 0) })
}

func benchCorpus(b *testing.B, streams [][]byte, pixels int64, threads int) {
	var done int64

	b.ReportAllocs()
	b.ResetTimer()

	for b.Loop() {
		for _, data := range streams {
			d := Decoder{Threads: threads}

			for _, nal := range SplitAnnexB(data) {
				out, _ := d.DecodeNAL(nal)
				for _, p := range out {
					p.Release()
				}
			}

			for _, p := range d.Flush() {
				p.Release()
			}
		}

		done += pixels
	}

	b.StopTimer()

	if n := b.Elapsed().Seconds(); n > 0 {
		b.ReportMetric(float64(done)/n/1e6, "Mpixel/s")
	}
}

func benchStream(b *testing.B, name string) {
	b.Helper()

	data, err := os.ReadFile(filepath.Join("testdata", name))
	if err != nil {
		b.Skip(err)
	}

	benchData(b, data)
}

func BenchmarkStream(b *testing.B) {
	path := os.Getenv("BENCH_STREAM")
	if path == "" {
		b.Skip("set BENCH_STREAM")
	}

	data, err := os.ReadFile(path)
	if err != nil {
		b.Fatal(err)
	}

	benchData(b, data)
}

func benchData(b *testing.B, data []byte) {
	b.Helper()

	nals := SplitAnnexB(data)

	var pixels int64

	b.ReportAllocs()
	b.ResetTimer()

	for b.Loop() {
		d := Decoder{Threads: 1}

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
			k(&dst[0], stride, &src[0], stride, w, h)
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
			k(&dst[0], stride, &src[off], stride, w, h, 1)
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
