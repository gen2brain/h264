package avc

import (
	"math/rand/v2"
	"testing"
)

// mcSizes is every partition size 8.4.2.2 can ask a kernel for.
var mcSizes = [][2]int{
	{2, 2}, {2, 4}, {4, 2}, {4, 4}, {4, 8}, {8, 4}, {8, 8},
	{8, 16}, {16, 8}, {16, 16}, {16, 4}, {4, 16}, {8, 2}, {2, 8},
}

func TestCombineWeights(t *testing.T) {
	rng := rand.New(rand.NewPCG(5, 6))

	var a, b [256]uint8

	for i := range a {
		a[i] = uint8(rng.UintN(256))
		b[i] = uint8(rng.UintN(256))
	}

	// 8.4.2.3.2 written out per sample.
	ref := func(x, y int32, w0, w1, o0, o1 int32, logWD uint32) int32 {
		v := (x*w0 + y*w1 + 1<<logWD) >> (logWD + 1)

		return clip1(v+(o0+o1+1)>>1, 255)
	}

	const (
		w      = 8
		h      = 4
		stride = 21
	)

	for _, logWD := range []uint32{0, 1, 5, 7} {
		for _, w0 := range []int32{-128, -1, 0, 1, 16, 1 << logWD, 64, 127} {
			for _, w1 := range []int32{w0, 1 << logWD, -w0, 3} {
				for _, o := range []int32{0, 1, -1, 127, -128} {
					got := make([]uint8, stride*h+16)

					wt := biWeight{w0: w0, w1: w1, o0: o, o1: o, logWD: logWD, maxVal: 255}

					combine(got, stride, &a, &b, w, h, &wt)

					for j := range h {
						for i := range w {
							want := ref(int32(a[j*w+i]), int32(b[j*w+i]), w0, w1, o, o, logWD)

							if int32(got[j*stride+i]) != want {
								t.Fatalf("w0=%d w1=%d o=%d denom=%d at %d,%d: %d, want %d",
									w0, w1, o, logWD, i, j, got[j*stride+i], want)
							}
						}
					}
				}
			}
		}
	}
}

func TestMcCopyAsm(t *testing.T) {
	k := mcCopy8Asm
	if k == nil {
		t.Skip("no kernel compiled in")
	}

	rng := rand.New(rand.NewPCG(1, 2))

	const (
		stride    = 40
		srcStride = 37
	)

	src := make([]uint8, srcStride*48)
	for i := range src {
		src[i] = uint8(rng.UintN(256))
	}

	for _, s := range mcSizes {
		w, h := s[0], s[1]

		for _, off := range []int{0, 1, 7, stride + 3} {
			want := make([]uint8, stride*48)
			got := make([]uint8, stride*48)

			for i := range want {
				want[i] = 0xa5
				got[i] = 0xa5
			}

			mcCopy(want, off, stride, src, 5, srcStride, w, h)
			k(&got[off], stride, &src[5], srcStride, w, h)

			for i := range want {
				if want[i] != got[i] {
					t.Fatalf("%dx%d at %d: byte %d is %d, want %d",
						w, h, off, i, got[i], want[i])
				}
			}
		}
	}
}

// tapSizes is every luma partition size 8.4.2.2.1 can ask a tap kernel for.
var tapSizes = [][2]int{
	{4, 4}, {4, 8}, {8, 4}, {8, 8}, {8, 16}, {16, 8}, {16, 16}, {4, 16}, {16, 4},
}

// tapSource fills a reference with the pattern kind, the extremes chosen to
// drive the six-tap past both ends of the range so the saturation is covered.
func tapSource(dst []uint8, kind int, rng *rand.Rand) {
	for i := range dst {
		switch kind {
		case 0:
			dst[i] = uint8(rng.UintN(256))
		case 1:
			dst[i] = uint8(255 * (i % 2))
		case 2:
			dst[i] = uint8(255 * ((i / 3) % 2))
		case 3:
			if i%5 == 0 {
				dst[i] = 255
			} else {
				dst[i] = 0
			}
		default:
			dst[i] = 255 - uint8(255*(i%2))
		}
	}
}

func TestMcTapHAsm(t *testing.T) {
	if mcTapHAsm == nil {
		t.Skip("no kernel compiled in")
	}

	rng := rand.New(rand.NewPCG(9, 10))

	const (
		stride    = 40
		srcStride = 37
		srcOff    = 3*srcStride + 5
	)

	src := make([]uint8, srcStride*48)

	for kind := range 5 {
		tapSource(src, kind, rng)

		for _, s := range tapSizes {
			w, h := s[0], s[1]

			for _, avg := range []int{-1, 0, 1} {
				for _, off := range []int{0, 1, stride + 3} {
					want := make([]uint8, stride*48)
					got := make([]uint8, stride*48)

					for i := range want {
						want[i] = 0xa5
						got[i] = 0xa5
					}

					mcTapH(want, off, stride, src, srcOff, srcStride, w, h, avg, 255)
					mcTapHAsm(&got[off], stride, &src[srcOff], srcStride, w, h, avg)

					for i := range want {
						if want[i] != got[i] {
							t.Fatalf("kind %d %dx%d avg %d off %d: byte %d is %d, want %d",
								kind, w, h, avg, off, i, got[i], want[i])
						}
					}
				}
			}
		}
	}
}

func TestMcTapVAsm(t *testing.T) {
	if mcTapVAsm == nil {
		t.Skip("no kernel compiled in")
	}

	rng := rand.New(rand.NewPCG(11, 12))

	const (
		stride    = 40
		srcStride = 37
		srcOff    = 3*srcStride + 5
	)

	src := make([]uint8, srcStride*48)

	for kind := range 5 {
		tapSource(src, kind, rng)

		for _, s := range tapSizes {
			w, h := s[0], s[1]

			for _, avg := range []int{-1, 0, 1} {
				for _, off := range []int{0, 1, stride + 3} {
					want := make([]uint8, stride*48)
					got := make([]uint8, stride*48)

					for i := range want {
						want[i] = 0xa5
						got[i] = 0xa5
					}

					mcTapV(want, off, stride, src, srcOff, srcStride, w, h, avg, 255)
					mcTapVAsm(&got[off], stride, &src[srcOff], srcStride, w, h, avg)

					for i := range want {
						if want[i] != got[i] {
							t.Fatalf("kind %d %dx%d avg %d off %d: byte %d is %d, want %d",
								kind, w, h, avg, off, i, got[i], want[i])
						}
					}
				}
			}
		}
	}
}

func TestMcDiagAsm(t *testing.T) {
	if mcDiagAsm == nil {
		t.Skip("no kernel compiled in")
	}

	rng := rand.New(rand.NewPCG(13, 14))

	const (
		stride    = 40
		srcStride = 37
		srcOff    = 3*srcStride + 5
	)

	src := make([]uint8, srcStride*48)

	for kind := range 5 {
		tapSource(src, kind, rng)

		for _, s := range tapSizes {
			w, h := s[0], s[1]

			for _, fx := range []int{1, 3} {
				for _, fy := range []int{1, 3} {
					for _, off := range []int{0, 1, stride + 3} {
						want := make([]uint8, stride*48)
						got := make([]uint8, stride*48)

						for i := range want {
							want[i] = 0xa5
							got[i] = 0xa5
						}

						mcDiag(want, off, stride, src, srcOff, srcStride, w, h, fx, fy, 255)
						mcDiagAsm(&got[off], stride, &src[srcOff], srcStride, w, h, fx>>1, fy>>1)

						for i := range want {
							if want[i] != got[i] {
								t.Fatalf("kind %d %dx%d fx %d fy %d off %d: byte %d is %d, want %d",
									kind, w, h, fx, fy, off, i, got[i], want[i])
							}
						}
					}
				}
			}
		}
	}
}

func TestMcTapHVAsm(t *testing.T) {
	if mcTapHVAsm == nil {
		t.Skip("no kernel compiled in")
	}

	rng := rand.New(rand.NewPCG(15, 16))

	const (
		stride    = 40
		srcStride = 37
		srcOff    = 3*srcStride + 5
	)

	src := make([]uint8, srcStride*48)

	var sc mcScratch

	for kind := range 5 {
		tapSource(src, kind, rng)

		for _, s := range tapSizes {
			w, h := s[0], s[1]

			for _, fx := range []int{1, 2, 3} {
				for _, fy := range []int{1, 2, 3} {
					if fx != 2 && fy != 2 {
						continue
					}

					for _, off := range []int{0, 1, stride + 3} {
						want := make([]uint8, stride*48)
						got := make([]uint8, stride*48)

						for i := range want {
							want[i] = 0xa5
							got[i] = 0xa5
						}

						mcTapHV(want, off, stride, src, srcOff, srcStride, w, h, fx, fy, 255)

						var part *uint8

						switch {
						case fx == 2 && fy == 2:
						case fx == 2:
							part = &sc.part[0]
							mcTapHAsm(part, w, &src[srcOff+(fy>>1)*srcStride], srcStride, w, h, -1)
						default:
							part = &sc.part[0]
							mcTapVAsm(part, w, &src[srcOff+(fx>>1)], srcStride, w, h, -1)
						}

						mcTapHVAsm(&got[off], stride, &src[srcOff], srcStride, &sc.inter[0], part, w, h)

						for i := range want {
							if want[i] != got[i] {
								t.Fatalf("kind %d %dx%d fx %d fy %d off %d: byte %d is %d, want %d",
									kind, w, h, fx, fy, off, i, got[i], want[i])
							}
						}
					}
				}
			}
		}
	}
}

// chromaSizes is every chroma block size 8.4.2.2.2 can ask a kernel for.
var chromaSizes = [][2]int{
	{2, 2}, {2, 4}, {4, 2}, {4, 4}, {4, 8}, {8, 4}, {8, 8}, {2, 8}, {8, 2},
}

func TestMcChromaAsm(t *testing.T) {
	if mcChromaAsm == nil || mcLinearAsm == nil {
		t.Skip("no kernel compiled in")
	}

	rng := rand.New(rand.NewPCG(17, 18))

	const (
		stride    = 40
		srcStride = 37
		srcOff    = 3*srcStride + 5
	)

	src := make([]uint8, srcStride*48)

	for kind := range 5 {
		tapSource(src, kind, rng)

		for _, s := range chromaSizes {
			w, h := s[0], s[1]

			for fy := range 8 {
				for fx := range 8 {
					if fx == 0 && fy == 0 {
						continue
					}

					for _, off := range []int{0, 1, stride + 3} {
						want := make([]uint8, stride*48)
						got := make([]uint8, stride*48)

						for i := range want {
							want[i] = 0xa5
							got[i] = 0xa5
						}

						switch {
						case fy == 0:
							mcLinear(want, off, stride, src, srcOff, srcStride, 1, w, h, fx)
							mcLinearAsm(&got[off], stride, &src[srcOff], srcStride, 1, w, h, fx)
						case fx == 0:
							mcLinear(want, off, stride, src, srcOff, srcStride, srcStride, w, h, fy)
							mcLinearAsm(&got[off], stride, &src[srcOff], srcStride, srcStride, w, h, fy)
						default:
							mcChroma(want, off, stride, src, srcOff, srcStride, w, h, fx, fy)
							mcChromaAsm(&got[off], stride, &src[srcOff], srcStride, w, h, fx, fy)
						}

						for i := range want {
							if want[i] != got[i] {
								t.Fatalf("kind %d %dx%d fx %d fy %d off %d: byte %d is %d, want %d",
									kind, w, h, fx, fy, off, i, got[i], want[i])
							}
						}
					}
				}
			}
		}
	}
}

func TestCombineAvgAsm(t *testing.T) {
	if combineAvgAsm == nil {
		t.Skip("no kernel compiled in")
	}

	rng := rand.New(rand.NewPCG(19, 20))

	const stride = 40

	a := make([]uint8, 16*16)
	b := make([]uint8, 16*16)

	sizes := [][2]int{
		{16, 16}, {16, 8}, {8, 16}, {8, 8}, {8, 4}, {4, 8}, {4, 4}, {4, 2}, {2, 4}, {2, 2},
	}

	for kind := range 5 {
		tapSource(a, kind, rng)
		tapSource(b, 4-kind, rng)

		for _, s := range sizes {
			w, h := s[0], s[1]

			for _, off := range []int{0, 1, stride + 3} {
				want := make([]uint8, stride*48)
				got := make([]uint8, stride*48)

				for i := range want {
					want[i] = 0xa5
					got[i] = 0xa5
				}

				combineAvg(want, off, stride, a, b, w, h)
				combineAvgAsm(&got[off], stride, &a[0], &b[0], w, h)

				for i := range want {
					if want[i] != got[i] {
						t.Fatalf("kind %d %dx%d off %d: byte %d is %d, want %d",
							kind, w, h, off, i, got[i], want[i])
					}
				}
			}
		}
	}
}

func TestWideInterPrediction(t *testing.T) {
	rng := rand.New(rand.NewPCG(21, 22))
	const (
		stride = 29
		width  = 23
		height = 21
	)
	ref8 := make([]uint8, stride*height)
	ref16 := make([]uint16, stride*height)
	for i := range ref8 {
		ref8[i] = uint8(rng.UintN(256))
		ref16[i] = uint16(ref8[i])
	}

	for _, s := range tapSizes {
		w, h := s[0], s[1]
		for fy := range 4 {
			for fx := range 4 {
				got8 := make([]uint8, stride*height)
				got16 := make([]uint16, stride*height)
				var sc8, sc16 mcScratch
				predLuma(&sc8, got8, stride+1, stride, ref8, stride, width, height, -1, height-h, fx, fy, w, h, 255)
				predLumaWide(&sc16, got16, stride+1, stride, ref16, stride, width, height, -1, height-h, fx, fy, w, h, 255)
				for i := range got8 {
					if uint16(got8[i]) != got16[i] {
						t.Fatalf("luma %dx%d %d,%d at %d: %d, want %d", w, h, fx, fy, i, got16[i], got8[i])
					}
				}
			}
		}
	}

	for _, s := range chromaSizes {
		w, h := s[0], s[1]
		for fy := range 8 {
			for fx := range 8 {
				got8 := make([]uint8, stride*height)
				got16 := make([]uint16, stride*height)
				p8 := mcPart{src: ref8, refStride: stride, picW: width, picH: height, x: -1, y: height - h, fx: fx, fy: fy, w: w, h: h}
				p16 := mcPart16{src: ref16, refStride: stride, picW: width, picH: height, x: -1, y: height - h, fx: fx, fy: fy, w: w, h: h}
				var sc8, sc16 mcScratch
				predChroma(&sc8, got8, stride+1, stride, &p8)
				predChromaWide(&sc16, got16, stride+1, stride, &p16)
				for i := range got8 {
					if uint16(got8[i]) != got16[i] {
						t.Fatalf("chroma %dx%d %d,%d at %d: %d, want %d", w, h, fx, fy, i, got16[i], got8[i])
					}
				}
			}
		}
	}

	var a8, b8 [256]uint8
	var a16, b16 [256]uint16
	for i := range a8 {
		a8[i], b8[i] = uint8(rng.UintN(256)), uint8(rng.UintN(256))
		a16[i], b16[i] = uint16(a8[i]), uint16(b8[i])
	}
	wt := biWeight{w0: -23, w1: 47, o0: -12, o1: 29, logWD: 5, maxVal: 255}
	got8 := make([]uint8, stride*height)
	got16 := make([]uint16, stride*height)
	combine(got8, stride, &a8, &b8, 16, 16, &wt)
	combineWide(got16, stride, &a16, &b16, 16, 16, &wt)
	for i := range got8 {
		if uint16(got8[i]) != got16[i] {
			t.Fatalf("combine at %d: %d, want %d", i, got16[i], got8[i])
		}
	}

	for i := range a16 {
		a16[i], b16[i] = uint16(rng.UintN(1024)), uint16(rng.UintN(1024))
	}
	wt = biWeight{w0: -23, w1: 47, o0: -12, o1: 29, logWD: 5, maxVal: 1023}
	combineWide(got16, stride, &a16, &b16, 16, 16, &wt)
	for y := range 16 {
		for x := range 16 {
			i := y*16 + x
			want := clip1(((int32(a16[i])*wt.w0+int32(b16[i])*wt.w1+32)>>6)+((wt.o0+wt.o1+1)>>1), 1023)
			if int32(got16[y*stride+x]) != want {
				t.Fatalf("wide combine at %d,%d: %d, want %d", x, y, got16[y*stride+x], want)
			}
		}
	}
}

// combineWeightGo is 8.4.2.3 written out, the reference the kernel must match.
func combineWeightGo(dst []uint8, off, stride int, a, b []uint8, w, h int, wt *biWeight) {
	round := int32(1) << wt.logWD
	offset := (wt.o0 + wt.o1 + 1) >> 1
	shift := wt.logWD + 1

	for j := range h {
		for i := range w {
			v := (int32(a[j*w+i])*wt.w0 + int32(b[j*w+i])*wt.w1 + round) >> shift
			dst[off+j*stride+i] = uint8(clip1(v+offset, wt.maxVal))
		}
	}
}

func TestCombineWeightAsm(t *testing.T) {
	var (
		probe = biWeight{w0: 1, w1: 1, maxVal: 255}
		flat  [256]uint8
		out   [64]uint8
	)

	if !combineWeight(&out[0], 8, &flat[0], &flat[0], 8, 8, &probe) {
		t.Skip("no kernel compiled in")
	}

	rng := rand.New(rand.NewPCG(21, 22))

	const stride = 40

	a := make([]uint8, 16*16)
	b := make([]uint8, 16*16)

	sizes := [][2]int{
		{16, 16}, {16, 8}, {8, 16}, {8, 8}, {8, 4}, {4, 8}, {4, 4}, {4, 2}, {2, 4}, {2, 2},
	}

	for kind := range 5 {
		tapSource(a, kind, rng)
		tapSource(b, 4-kind, rng)

		for _, logWD := range []uint32{0, 1, 5, 7} {
			for _, w0 := range []int32{-128, -1, 0, 1, 16, 1 << logWD, 64, 127} {
				for _, w1 := range []int32{w0, 1 << logWD, -w0, 3, 127, -128} {
					for _, o := range []int32{0, 1, -1, 127, -128} {
						wt := biWeight{
							w0: w0, w1: w1, o0: o, o1: o/2 - 3,
							logWD: logWD, maxVal: 255,
						}

						for _, s := range sizes {
							w, h := s[0], s[1]

							want := make([]uint8, stride*48)
							got := make([]uint8, stride*48)

							for i := range want {
								want[i] = 0xa5
								got[i] = 0xa5
							}

							combineWeightGo(want, 0, stride, a, b, w, h, &wt)
							combineWeight(&got[0], stride, &a[0], &b[0], w, h, &wt)

							for i := range want {
								if want[i] != got[i] {
									t.Fatalf("kind %d %dx%d w0 %d w1 %d o %d denom %d: byte %d is %d, want %d",
										kind, w, h, w0, w1, o, logWD, i, got[i], want[i])
								}
							}
						}
					}
				}
			}
		}
	}
}

func TestMcChroma16Asm(t *testing.T) {
	if mcChroma16Asm == nil || mcLinear16Asm == nil {
		t.Skip("no kernel compiled in")
	}

	rng := rand.New(rand.NewPCG(25, 26))

	const (
		stride    = 40
		srcStride = 37
		srcOff    = 3*srcStride + 5
	)

	src := make([]uint16, srcStride*48)

	sizes := append([][2]int{{8, 16}, {4, 16}}, chromaSizes...)

	for _, depth := range []int{9, 12, 14} {
		for kind := range 5 {
			tapSource16(src, kind, uint16(1<<depth-1), rng)

			for _, s := range sizes {
				w, h := s[0], s[1]

				for fy := range 8 {
					for fx := range 8 {
						if fx == 0 && fy == 0 {
							continue
						}

						for _, off := range []int{0, 1, stride + 3} {
							want := make([]uint16, stride*48)
							got := make([]uint16, stride*48)

							for i := range want {
								want[i] = 0xa5a5
								got[i] = 0xa5a5
							}

							switch {
							case fy == 0:
								mcLinearWide(want, off, stride, src, srcOff, srcStride, 1, w, h, fx)
								mcLinear16Asm(&got[off], stride, &src[srcOff], srcStride, 1, w, h, fx)
							case fx == 0:
								mcLinearWide(want, off, stride, src, srcOff, srcStride, srcStride, w, h, fy)
								mcLinear16Asm(&got[off], stride, &src[srcOff], srcStride, srcStride, w, h, fy)
							default:
								mcChromaWide(want, off, stride, src, srcOff, srcStride, w, h, fx, fy)
								mcChroma16Asm(&got[off], stride, &src[srcOff], srcStride, w, h, fx, fy)
							}

							for i := range want {
								if want[i] != got[i] {
									t.Fatalf("%d-bit kind %d %dx%d fx %d fy %d off %d: sample %d is %d, want %d",
										depth, kind, w, h, fx, fy, off, i, got[i], want[i])
								}
							}
						}
					}
				}
			}
		}
	}
}

func TestCombineWeight16Asm(t *testing.T) {
	var (
		probe = biWeight{w0: 1, w1: 1, maxVal: 1023}
		flat  [256]uint16
		out   [64]uint16
	)

	if !combineWeight16(&out[0], 8, &flat[0], &flat[0], 8, 8, &probe) {
		t.Skip("no kernel compiled in")
	}

	rng := rand.New(rand.NewPCG(23, 24))

	const stride = 40

	var a, b [256]uint16

	sizes := [][2]int{
		{16, 16}, {16, 8}, {8, 16}, {8, 8}, {8, 4}, {4, 8}, {4, 4}, {4, 2}, {2, 4}, {2, 2}, {2, 8}, {16, 4},
	}

	for _, depth := range []int{9, 12, 14} {
		maxVal := int32(1)<<depth - 1
		shift := depth - 8

		for kind := range 5 {
			tapSource16(a[:], kind, uint16(maxVal), rng)
			tapSource16(b[:], 4-kind, uint16(maxVal), rng)

			for _, logWD := range []uint32{0, 1, 5, 7} {
				for _, w0 := range []int32{-128, -64, -1, 0, 1, 1 << logWD, 64, 127, 192} {
					for _, w1 := range []int32{w0, 1 << logWD, -w0, 3, 127, -128} {
						for _, o := range []int32{0, 1, -1, 127, -128} {
							wt := biWeight{
								w0: w0, w1: w1, o0: o << shift, o1: (o/2 - 3) << shift,
								logWD: logWD, maxVal: maxVal,
							}

							for _, s := range sizes {
								w, h := s[0], s[1]

								want := make([]uint16, stride*48)
								got := make([]uint16, stride*48)

								for i := range want {
									want[i] = 0xa5a5
									got[i] = 0xa5a5
								}

								round := int32(1) << logWD

								for j := range h {
									for i := range w {
										v := (int32(a[j*w+i])*w0 + int32(b[j*w+i])*w1 + round) >> (logWD + 1)
										want[j*stride+i] = uint16(clip1(v+(wt.o0+wt.o1+1)>>1, maxVal))
									}
								}

								combineWeight16(&got[0], stride, &a[0], &b[0], w, h, &wt)

								for i := range want {
									if want[i] != got[i] {
										t.Fatalf("%d-bit kind %d %dx%d w0 %d w1 %d o %d denom %d: sample %d is %d, want %d",
											depth, kind, w, h, w0, w1, o, logWD, i, got[i], want[i])
									}
								}
							}
						}
					}
				}
			}
		}
	}
}

func TestMcCopy16Asm(t *testing.T) {
	k := mcCopy16Asm
	if k == nil {
		t.Skip("no kernel compiled in")
	}

	rng := rand.New(rand.NewPCG(5, 6))

	const (
		stride    = 40
		srcStride = 37
	)

	src := make([]uint16, srcStride*48)
	for i := range src {
		src[i] = uint16(rng.UintN(1 << 16))
	}

	for _, s := range mcSizes {
		w, h := s[0], s[1]

		for _, off := range []int{0, 1, 7, stride + 3} {
			want := make([]uint16, stride*48)
			got := make([]uint16, stride*48)

			for i := range want {
				want[i] = 0xa5a5
				got[i] = 0xa5a5
			}

			mcCopy(want, off, stride, src, 5, srcStride, w, h)
			k(&got[off], stride, &src[5], srcStride, w, h)

			for i := range want {
				if want[i] != got[i] {
					t.Fatalf("%dx%d at %d: sample %d is %d, want %d", w, h, off, i, got[i], want[i])
				}
			}
		}
	}
}

func TestCombineAvg16Asm(t *testing.T) {
	k := combineAvg16Asm
	if k == nil {
		t.Skip("no kernel compiled in")
	}

	rng := rand.New(rand.NewPCG(7, 8))

	const stride = 40

	for _, s := range mcSizes {
		w, h := s[0], s[1]

		for range 50 {
			var a, b [256]uint16

			for i := range a {
				a[i] = uint16(rng.UintN(1 << 16))
				b[i] = uint16(rng.UintN(1 << 16))
			}

			want := make([]uint16, stride*20)
			got := make([]uint16, stride*20)

			for i := range want {
				want[i] = 0xa5a5
				got[i] = 0xa5a5
			}

			for j := range h {
				for i := range w {
					want[stride+3+j*stride+i] = uint16((uint32(a[j*w+i]) + uint32(b[j*w+i]) + 1) >> 1)
				}
			}

			k(&got[stride+3], stride, &a[0], &b[0], w, h)

			for i := range want {
				if want[i] != got[i] {
					t.Fatalf("%dx%d: sample %d is %d, want %d", w, h, i, got[i], want[i])
				}
			}
		}
	}
}

func tapSource16(dst []uint16, kind int, maxVal uint16, rng *rand.Rand) {
	for i := range dst {
		switch kind {
		case 0:
			dst[i] = uint16(rng.UintN(uint(maxVal) + 1))
		case 1:
			dst[i] = maxVal * uint16(i%2)
		case 2:
			dst[i] = maxVal * uint16((i/3)%2)
		case 3:
			if i%5 == 0 {
				dst[i] = maxVal
			} else {
				dst[i] = 0
			}
		default:
			dst[i] = maxVal - maxVal*uint16(i%2)
		}
	}
}

func TestMcTap16Asm(t *testing.T) {
	if mcTapH16Asm == nil {
		t.Skip("no kernel compiled in")
	}

	rng := rand.New(rand.NewPCG(17, 18))

	const (
		stride    = 40
		srcStride = 37
		srcOff    = 3*srcStride + 5
	)

	src := make([]uint16, srcStride*48)

	var sc mcScratch

	for depth := 9; depth <= 14; depth++ {
		maxVal := int32(1)<<depth - 1

		for kind := range 5 {
			tapSource16(src, kind, uint16(maxVal), rng)

			for _, s := range tapSizes {
				w, h := s[0], s[1]

				for fx := range 4 {
					for fy := range 4 {
						if fx == 0 && fy == 0 {
							continue
						}

						for _, off := range []int{0, 1, stride + 3} {
							want := make([]uint16, stride*48)
							got := make([]uint16, stride*48)

							for i := range want {
								want[i] = 0xa5a5
								got[i] = 0xa5a5
							}

							switch {
							case fy == 0:
								mcTapHWide(want, off, stride, src, srcOff, srcStride, w, h, avgPos(fx), maxVal)
								mcTapH16Asm(&got[off], stride, &src[srcOff], srcStride, w, h, avgPos(fx), int(maxVal))
							case fx == 0:
								mcTapVWide(want, off, stride, src, srcOff, srcStride, w, h, avgPos(fy), maxVal)
								mcTapV16Asm(&got[off], stride, &src[srcOff], srcStride, w, h, avgPos(fy), int(maxVal))
							case fx == 2 || fy == 2:
								mcTapHVWide(want, off, stride, src, srcOff, srcStride, w, h, fx, fy, maxVal)

								var part *uint16

								switch {
								case fx == 2 && fy == 2:
								case fx == 2:
									part = &sc.part16[0]
									mcTapH16Asm(part, w, &src[srcOff+(fy>>1)*srcStride], srcStride, w, h, -1, int(maxVal))
								default:
									part = &sc.part16[0]
									mcTapV16Asm(part, w, &src[srcOff+(fx>>1)], srcStride, w, h, -1, int(maxVal))
								}

								mcTapHV16Asm(&got[off], stride, &src[srcOff], srcStride, &sc.inter32[0], part, w, h, int(maxVal))
							default:
								mcDiagWide(want, off, stride, src, srcOff, srcStride, w, h, fx, fy, maxVal)
								mcDiag16Asm(&got[off], stride, &src[srcOff], srcStride, w, h, fx>>1, fy>>1, int(maxVal))
							}

							for i := range want {
								if want[i] != got[i] {
									t.Fatalf("%d-bit kind %d %dx%d fx %d fy %d off %d: sample %d is %d, want %d",
										depth, kind, w, h, fx, fy, off, i, got[i], want[i])
								}
							}
						}
					}
				}
			}
		}
	}
}
