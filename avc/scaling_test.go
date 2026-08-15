package avc

import (
	"math/rand/v2"
	"testing"
)

func specScalingList(deltas []int32, size int) (list []uint8, useDefault bool) {
	list = make([]uint8, size)
	lastScale, nextScale := int32(8), int32(8)

	for j := range size {
		if nextScale != 0 {
			deltaScale := deltas[j]
			nextScale = (lastScale + deltaScale + 256) % 256
			useDefault = j == 0 && nextScale == 0
		}

		if nextScale == 0 {
			list[j] = uint8(lastScale)
		} else {
			list[j] = uint8(nextScale)
		}

		lastScale = int32(list[j])
	}

	return list, useDefault
}

func TestScalingListAgainstSpec(t *testing.T) {
	r := rand.New(rand.NewPCG(7, 11))

	for _, size := range []int{16, 64} {
		for range 2048 {
			deltas := make([]int32, size)

			var w bitWriter

			for j := range size {
				deltas[j] = int32(r.IntN(256)) - 128
				w.se(deltas[j])
			}

			w.stop()

			want, wantDefault := specScalingList(deltas, size)

			var c getBits

			c.init(w.buf)

			got := make([]uint8, size)
			gotDefault := scalingList(&c, got)

			if gotDefault != wantDefault {
				t.Fatalf("size %d: useDefault %v, want %v", size, gotDefault, wantDefault)
			}

			if wantDefault {
				continue
			}

			for j := range size {
				if got[j] != want[j] {
					t.Fatalf("size %d: list[%d] = %d, want %d", size, j, got[j], want[j])
				}
			}
		}
	}
}

func TestScalingListUseDefault(t *testing.T) {
	var first bitWriter

	first.se(-8)

	var w bitWriter

	w.se(-8)
	w.se(5)
	w.stop()

	var c getBits

	c.init(w.buf)

	list := make([]uint8, 16)
	if !scalingList(&c, list) {
		t.Fatal("useDefaultScalingMatrixFlag not reported")
	}

	if c.pos() != first.nbit {
		t.Errorf("consumed %d bits, want %d", c.pos(), first.nbit)
	}
}

func TestScalingListHoldsLastScale(t *testing.T) {
	var w bitWriter

	w.se(10)
	w.se(-18)
	w.stop()

	var c getBits

	c.init(w.buf)

	list := make([]uint8, 16)
	if scalingList(&c, list) {
		t.Fatal("useDefaultScalingMatrixFlag reported for a later zero")
	}

	if list[0] != 18 {
		t.Fatalf("list[0] = %d, want 18", list[0])
	}

	for j := 1; j < 16; j++ {
		if list[j] != 18 {
			t.Fatalf("list[%d] = %d, want 18", j, list[j])
		}
	}
}

func TestScalingMatrixFallbackA(t *testing.T) {
	var w bitWriter

	for range 8 {
		w.bit(0)
	}

	w.stop()

	var c getBits

	c.init(w.buf)

	s := flatScalingLists()
	scalingMatrix(&c, &s, 8, fallbackA())

	want := [][]uint8{
		default4x4Intra[:], default4x4Intra[:], default4x4Intra[:],
		default4x4Inter[:], default4x4Inter[:], default4x4Inter[:],
	}

	for i, w := range want {
		for j := range 16 {
			if s.l4[i][j] != w[j] {
				t.Fatalf("4x4 list %d entry %d = %d, want %d", i, j, s.l4[i][j], w[j])
			}
		}
	}

	for j := range 64 {
		if s.l8[0][j] != default8x8Intra[j] {
			t.Fatalf("8x8 intra entry %d = %d, want %d", j, s.l8[0][j], default8x8Intra[j])
		}

		if s.l8[1][j] != default8x8Inter[j] {
			t.Fatalf("8x8 inter entry %d = %d, want %d", j, s.l8[1][j], default8x8Inter[j])
		}
	}
}

func TestScalingMatrixFallbackB(t *testing.T) {
	seq := flatScalingLists()

	for j := range 16 {
		seq.l4[0][j] = 20
		seq.l4[3][j] = 21
	}

	for j := range 64 {
		seq.l8[0][j] = 22
		seq.l8[1][j] = 23
	}

	var w bitWriter

	for range 8 {
		w.bit(0)
	}

	w.stop()

	var c getBits

	c.init(w.buf)

	s := flatScalingLists()
	scalingMatrix(&c, &s, 8, fallbackB(&seq))

	for _, tc := range []struct {
		got  []uint8
		want uint8
	}{
		{s.l4[0][:], 20}, {s.l4[1][:], 20}, {s.l4[2][:], 20},
		{s.l4[3][:], 21}, {s.l4[4][:], 21}, {s.l4[5][:], 21},
		{s.l8[0][:], 22}, {s.l8[1][:], 23},
	} {
		for j, v := range tc.got {
			if v != tc.want {
				t.Fatalf("entry %d = %d, want %d", j, v, tc.want)
			}
		}
	}
}

func TestScalingMatrix444Fallback(t *testing.T) {
	var w bitWriter

	for range 12 {
		w.bit(0)
	}

	w.stop()

	var c getBits

	c.init(w.buf)

	s := flatScalingLists()
	scalingMatrix(&c, &s, 12, fallbackA())

	for _, k := range []int{2, 4} {
		for j := range 64 {
			if s.l8[k][j] != default8x8Intra[j] {
				t.Fatalf("8x8 list %d entry %d = %d, want the intra default %d",
					k, j, s.l8[k][j], default8x8Intra[j])
			}
		}
	}

	for _, k := range []int{3, 5} {
		for j := range 64 {
			if s.l8[k][j] != default8x8Inter[j] {
				t.Fatalf("8x8 list %d entry %d = %d, want the inter default %d",
					k, j, s.l8[k][j], default8x8Inter[j])
			}
		}
	}
}

func TestDefaultScalingListsSymmetric(t *testing.T) {
	check := func(name string, list []uint8, scan []uint8, n int) {
		var raster [64]uint8

		for k, pos := range scan {
			raster[pos] = list[k]
		}

		for y := range n {
			for x := range n {
				if raster[y*n+x] != raster[x*n+y] {
					t.Errorf("%s: [%d][%d] = %d, [%d][%d] = %d",
						name, y, x, raster[y*n+x], x, y, raster[x*n+y])
				}
			}
		}
	}

	check("4x4 intra", default4x4Intra[:], zigzag4x4[:], 4)
	check("4x4 inter", default4x4Inter[:], zigzag4x4[:], 4)
	check("8x8 intra", default8x8Intra[:], zigzag8x8[:], 8)
	check("8x8 inter", default8x8Inter[:], zigzag8x8[:], 8)
}

func TestScansArePermutations(t *testing.T) {
	for _, tc := range []struct {
		name string
		scan []uint8
	}{
		{"zigzag4x4", zigzag4x4[:]},
		{"zigzag8x8", zigzag8x8[:]},
	} {
		seen := make([]bool, len(tc.scan))

		for i, pos := range tc.scan {
			if int(pos) >= len(tc.scan) {
				t.Fatalf("%s[%d] = %d, out of range", tc.name, i, pos)
			}

			if seen[pos] {
				t.Fatalf("%s visits %d twice", tc.name, pos)
			}

			seen[pos] = true
		}
	}
}
