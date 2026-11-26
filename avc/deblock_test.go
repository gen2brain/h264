package avc

import (
	"math/rand/v2"
	"testing"
)

func TestDeblockChromaAsm(t *testing.T) {
	if deblockChromaRowAsm == nil {
		t.Skip("no kernel compiled in")
	}

	t.Run("row", func(t *testing.T) { testDeblockChroma(t, false) })
	t.Run("col", func(t *testing.T) { testDeblockChroma(t, true) })
}

func testDeblockChroma(t *testing.T, column bool) {
	t.Helper()

	k, pStep, step := deblockChromaRowAsm, -48, 1
	if column {
		k, pStep, step = deblockChromaColAsm, -1, 48
	}

	rng := rand.New(rand.NewPCG(9, 10))

	const (
		stride = 48
		rows   = 24
		off    = 5*stride + 6
	)

	for _, spread := range []int{2, 8, 40, 255} {
		for _, idx := range []int{16, 22, 30, 39, 47, 51} {
			e := edgeParams{
				alphaC:  int32(alphaTable[idx]),
				betaC:   int32(betaTable[idx]),
				indexAC: idx,
				maxY:    255,
				maxC:    255,
			}

			for _, bs := range [][4]int32{
				{0, 0, 0, 0}, {1, 0, 2, 3}, {3, 3, 3, 3}, {4, 4, 4, 4},
				{2, 0, 0, 1}, {0, 3, 0, 2}, {4, 0, 4, 0},
			} {
				base := make([]uint8, stride*rows)
				for i := range base {
					base[i] = uint8(128 + rng.IntN(2*spread+1) - spread)
				}

				want := make([]uint8, len(base))
				got := make([]uint8, len(base))

				copy(want, base)
				copy(got, base)

				b := bs

				filterChromaEdgeGo(want, off, pStep, step, &b, &e)
				k(&got[off], stride, chromaStrengths(&b, &e), e.alphaC, e.betaC)

				for i := range want {
					if want[i] != got[i] {
						t.Fatalf("spread %d index %d bs %v: byte %d is %d, want %d",
							spread, idx, bs, i, got[i], want[i])
					}
				}
			}
		}
	}
}

func TestDeblockLumaAsm(t *testing.T) {
	if deblockLumaRowAsm == nil {
		t.Skip("no kernel compiled in")
	}

	t.Run("row", func(t *testing.T) { testDeblockLuma(t, false) })
	t.Run("col", func(t *testing.T) { testDeblockLuma(t, true) })
}

func TestDeblockWideFilters(t *testing.T) {
	e := edgeParams{alphaY: 1020, betaY: 1020, alphaC: 1020, betaC: 1020, indexAY: 51, indexAC: 51, maxY: 500, maxC: 500, shiftY: 2, shiftC: 2}
	p := []uint16{0, 0, 0, 0, 499, 0, 0, 0, 0}
	q := []uint16{0, 0, 0, 0, 900, 1023, 1023, 1023, 1023}
	filterLumaNormal16(p, 4, -1, q, 4, 1, 255, &e)
	if p[4] != 500 || q[4] >= 900 {
		t.Fatalf("luma clipping: %d %d", p[4], q[4])
	}
	p = []uint16{100, 100, 100, 100, 100, 100, 100, 100, 100}
	q = []uint16{100, 100, 100, 100, 100, 100, 100, 100, 100}
	filterLumaStrong16(p, 4, -1, q, 4, 1, &e)
	if p[4] != 100 || q[4] != 100 {
		t.Fatal("strong luma changed a flat edge")
	}
	c := []uint16{0, 0, 1, 1023, 1023, 1023}
	filterChroma16(c, 2, -1, c, 3, 1, 1, &e)
	if c[2] > 1023 || c[3] > 1023 {
		t.Fatal("chroma clipping")
	}
	e.alphaY = 1
	p = []uint16{100, 100, 100, 100, 100}
	q = []uint16{104, 104, 104, 104, 104}
	filterLumaNormal16(p, 4, -1, q, 0, 1, 255, &e)
	if p[4] != 100 || q[0] != 104 {
		t.Fatal("luma threshold")
	}
}

func testDeblockLuma(t *testing.T, column bool) {
	t.Helper()

	k, pStep, step := deblockLumaRowAsm, -48, 1
	if column {
		k, pStep, step = deblockLumaColAsm, -1, 48
	}

	if k == nil {
		t.Skip("no kernel compiled in")
	}

	rng := rand.New(rand.NewPCG(7, 8))

	const (
		stride = 48
		rows   = 24
		off    = 5*stride + 6
	)

	for _, spread := range []int{2, 8, 40, 255} {
		for _, idx := range []int{16, 22, 30, 39, 47, 51} {
			e := edgeParams{
				alphaY:  int32(alphaTable[idx]),
				betaY:   int32(betaTable[idx]),
				indexAY: idx,
				maxY:    255,
				maxC:    255,
			}

			for _, bs := range [][4]int32{
				{0, 0, 0, 0}, {1, 0, 2, 3}, {3, 3, 3, 3}, {1, 1, 1, 1},
				{2, 0, 0, 1}, {0, 3, 0, 2}, {3, 2, 1, 0}, {4, 4, 4, 4},
			} {
				base := make([]uint8, stride*rows)
				for i := range base {
					base[i] = uint8(128 + rng.IntN(2*spread+1) - spread)
				}

				want := make([]uint8, len(base))
				got := make([]uint8, len(base))

				copy(want, base)
				copy(got, base)

				b := bs

				filterLumaEdgeGo(want, off, pStep, step, &b, &e)

				var tc uint64

				for g, bS := range b {
					v := uint64(0xffff)
					if bS != 0 && bS != 4 {
						v = uint64(tc0Table[idx][bS-1])
					}

					tc |= v << (16 * g)
				}

				if b[0] == 4 {
					s := deblockLumaRowStrongAsm
					if column {
						s = deblockLumaColStrongAsm
					}

					if s == nil {
						continue
					}

					s(&got[off], stride, e.alphaY, e.betaY)
				} else {
					k(&got[off], stride, tc, e.alphaY, e.betaY)
				}

				for i := range want {
					if want[i] != got[i] {
						t.Fatalf("spread %d index %d bs %v: byte %d is %d, want %d",
							spread, idx, bs, i, got[i], want[i])
					}
				}
			}
		}
	}
}

func testDeblockChroma16(t *testing.T, column bool) {
	t.Helper()

	k, pStep, step := deblockChroma16RowAsm, -48, 1
	if column {
		k, pStep, step = deblockChroma16ColAsm, -1, 48
	}

	if k == nil {
		t.Skip("no kernel compiled in")
	}

	rng := rand.New(rand.NewPCG(11, 12))

	const (
		stride = 48
		rows   = 24
		off    = 5*stride + 6
	)

	for depth := 9; depth <= 12; depth++ {
		shift := uint32(depth - 8)
		maxVal := int32(1)<<depth - 1

		for _, center := range []int{1 << (depth - 1), 0, int(maxVal)} {
			for _, spread := range []int{2, 8, 40, 255, 1 << depth} {
				for _, idx := range []int{16, 20, 24, 30, 36, 39, 44, 47, 51} {
					e := edgeParams{
						alphaC:  int32(alphaTable[idx]) << shift,
						betaC:   int32(betaTable[idx]) << shift,
						indexAC: idx,
						shiftC:  shift,
						maxC:    maxVal,
					}

					for _, bs := range [][4]int32{
						{0, 0, 0, 0}, {1, 0, 2, 3}, {3, 3, 3, 3}, {4, 4, 4, 4},
						{2, 0, 0, 1}, {0, 3, 0, 2}, {4, 0, 4, 0}, {3, 2, 1, 0},
					} {
						base := make([]uint16, stride*rows)
						for i := range base {
							base[i] = uint16(clip3(0, maxVal, int32(center+rng.IntN(2*spread+1)-spread)))
						}

						want := append([]uint16(nil), base...)
						got := append([]uint16(nil), base...)

						b := bs

						filterChromaEdge16Go(want, off, pStep, step, &b, &e)
						k(&got[off], stride, chromaStrengths(&b, &e), e.alphaC, e.betaC, e.maxC)

						for i := range want {
							if want[i] != got[i] {
								t.Fatalf("%d-bit, center %d, spread %d, index %d, bS %v: sample %d is %d, want %d",
									depth, center, spread, idx, bs, i, got[i], want[i])
							}
						}
					}
				}
			}
		}
	}
}

func TestDeblockChroma16Asm(t *testing.T) {
	t.Run("row", func(t *testing.T) { testDeblockChroma16(t, false) })
	t.Run("col", func(t *testing.T) { testDeblockChroma16(t, true) })
}

func TestDeblockLuma16Asm(t *testing.T) {
	t.Run("row", func(t *testing.T) { testDeblockLuma16(t, false) })
	t.Run("col", func(t *testing.T) { testDeblockLuma16(t, true) })
}

func testDeblockLuma16(t *testing.T, column bool) {
	t.Helper()

	k, pStep, step := deblockLuma16RowAsm, -48, 1
	if column {
		k, pStep, step = deblockLuma16ColAsm, -1, 48
	}

	if k == nil {
		t.Skip("no kernel compiled in")
	}

	rng := rand.New(rand.NewPCG(9, 10))

	const (
		stride = 48
		rows   = 24
		off    = 5*stride + 6
	)

	for depth := 9; depth <= 12; depth++ {
		shift := uint32(depth - 8)
		maxVal := int32(1)<<depth - 1

		for _, center := range []int{1 << (depth - 1), 0, int(maxVal)} {
			for _, spread := range []int{2, 8, 40, 255, 1 << depth} {
				for _, idx := range []int{16, 20, 24, 30, 36, 39, 44, 47, 51} {
					e := edgeParams{
						alphaY:  int32(alphaTable[idx]) << shift,
						betaY:   int32(betaTable[idx]) << shift,
						indexAY: idx,
						shiftY:  shift,
						maxY:    maxVal,
					}

					for _, bs := range [][4]int32{
						{0, 0, 0, 0}, {1, 0, 2, 3}, {3, 3, 3, 3}, {1, 1, 1, 1},
						{2, 0, 0, 1}, {0, 3, 0, 2}, {3, 2, 1, 0}, {2, 2, 2, 2}, {4, 4, 4, 4},
					} {
						base := make([]uint16, stride*rows)
						for i := range base {
							base[i] = uint16(clip3(0, maxVal, int32(center+rng.IntN(2*spread+1)-spread)))
						}

						want := append([]uint16(nil), base...)
						got := append([]uint16(nil), base...)

						var tc uint64

						for g, bS := range bs {
							v := uint64(0xffff)

							o := off + 4*g*step

							switch bS {
							case 0:
							case 4:
								for range 4 {
									filterLumaStrong16(want, o+pStep, pStep, want, o, -pStep, &e)
									o += step
								}
							default:
								t0 := int32(tc0Table[idx][bS-1]) << shift
								v = uint64(t0)

								for range 4 {
									filterLumaNormal16(want, o+pStep, pStep, want, o, -pStep, t0, &e)
									o += step
								}
							}

							tc |= v << (16 * g)
						}

						if bs[0] == 4 {
							s := deblockLuma16RowStrongAsm
							if column {
								s = deblockLuma16ColStrongAsm
							}

							if s == nil {
								continue
							}

							s(&got[off], stride, e.alphaY, e.betaY)
						} else {
							k(&got[off], stride, tc, e.alphaY, e.betaY, e.maxY)
						}

						for i := range want {
							if want[i] != got[i] {
								t.Fatalf("%d-bit, center %d, spread %d, index %d, bS %v: sample %d is %d, want %d",
									depth, center, spread, idx, bs, i, got[i], want[i])
							}
						}
					}
				}
			}
		}
	}
}
