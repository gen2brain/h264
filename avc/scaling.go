package avc

var (
	default4x4Intra = [16]uint8{6, 13, 13, 20, 20, 20, 28, 28, 28, 28, 32, 32, 32, 37, 37, 42}
	default4x4Inter = [16]uint8{10, 14, 14, 20, 20, 20, 24, 24, 24, 24, 27, 27, 27, 30, 30, 34}

	default8x8Intra = [64]uint8{
		6, 10, 10, 13, 11, 13, 16, 16,
		16, 16, 18, 18, 18, 18, 18, 23,
		23, 23, 23, 23, 23, 25, 25, 25,
		25, 25, 25, 25, 27, 27, 27, 27,
		27, 27, 27, 27, 29, 29, 29, 29,
		29, 29, 29, 31, 31, 31, 31, 31,
		31, 33, 33, 33, 33, 33, 36, 36,
		36, 36, 38, 38, 38, 40, 40, 42,
	}

	default8x8Inter = [64]uint8{
		9, 13, 13, 15, 13, 15, 17, 17,
		17, 17, 19, 19, 19, 19, 19, 21,
		21, 21, 21, 21, 21, 22, 22, 22,
		22, 22, 22, 22, 24, 24, 24, 24,
		24, 24, 24, 24, 25, 25, 25, 25,
		25, 25, 25, 27, 27, 27, 27, 27,
		27, 28, 28, 28, 28, 28, 30, 30,
		30, 30, 32, 32, 32, 33, 33, 35,
	}
)

type scalingLists struct {
	l4 [6][16]uint8
	l8 [6][64]uint8

	present [12]bool
}

func flatScalingLists() scalingLists {
	var s scalingLists

	for i := range s.l4 {
		for j := range s.l4[i] {
			s.l4[i][j] = 16
		}
	}

	for i := range s.l8 {
		for j := range s.l8[i] {
			s.l8[i][j] = 16
		}
	}

	return s
}

func scalingList(c *getBits, list []uint8) bool {
	last, next := int32(8), int32(8)

	for j := range list {
		if next != 0 {
			delta := c.se()
			next = (last + delta + 256) % 256

			if j == 0 && next == 0 {
				for k := j; k < len(list); k++ {
					list[k] = 0
				}

				return true
			}
		}

		if next == 0 {
			list[j] = uint8(last)
		} else {
			list[j] = uint8(next)
		}

		last = int32(list[j])
	}

	return false
}

func scalingMatrix(c *getBits, s *scalingLists, count int, fallback [4][]uint8) {
	for i := range count {
		present := c.bit() != 0
		s.present[i] = present

		if i < 6 {
			list := s.l4[i][:]

			def := default4x4Intra[:]
			if i >= 3 {
				def = default4x4Inter[:]
			}

			switch {
			case present:
				if scalingList(c, list) {
					copy(list, def)
				}
			case i == 0:
				copy(list, fallback[0])
			case i == 3:
				copy(list, fallback[1])
			default:
				copy(list, s.l4[i-1][:])
			}

			continue
		}

		k := i - 6
		list := s.l8[k][:]

		def := default8x8Intra[:]
		if k&1 != 0 {
			def = default8x8Inter[:]
		}

		switch {
		case present:
			if scalingList(c, list) {
				copy(list, def)
			}
		case k == 0:
			copy(list, fallback[2])
		case k == 1:
			copy(list, fallback[3])
		default:
			copy(list, s.l8[k-2][:])
		}
	}
}

func fallbackA() [4][]uint8 {
	return [4][]uint8{
		default4x4Intra[:],
		default4x4Inter[:],
		default8x8Intra[:],
		default8x8Inter[:],
	}
}

func fallbackB(s *scalingLists) [4][]uint8 {
	return [4][]uint8{
		s.l4[0][:],
		s.l4[3][:],
		s.l8[0][:],
		s.l8[1][:],
	}
}
