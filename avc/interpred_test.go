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

	a := make([]uint8, 16*16)
	b := make([]uint8, 16*16)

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

					combine(got, 0, stride, a, b, w, h, w0, w1, o, o, logWD, 255)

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
			k(got[off:], stride, src[5:], srcStride, w, h)

			for i := range want {
				if want[i] != got[i] {
					t.Fatalf("%dx%d at %d: byte %d is %d, want %d",
						w, h, off, i, got[i], want[i])
				}
			}
		}
	}
}
