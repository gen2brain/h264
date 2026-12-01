package avc

// PPS is a picture parameter set, 7.3.2.2.
type PPS struct {
	ID    uint32
	SPSID uint32

	EntropyCodingMode                 bool
	BottomFieldPicOrderInFramePresent bool

	NumSliceGroupsMinus1       uint32
	SliceGroupMapType          uint32
	RunLengthMinus1            []uint32
	TopLeft                    []uint32
	BottomRight                []uint32
	SliceGroupChangeDirection  bool
	SliceGroupChangeRateMinus1 uint32
	SliceGroupID               []uint32

	NumRefIdxL0DefaultActiveMinus1 uint32
	NumRefIdxL1DefaultActiveMinus1 uint32

	WeightedPred      bool
	WeightedBipredIDC uint8

	PicInitQpMinus26    int32
	PicInitQsMinus26    int32
	ChromaQpIndexOffset int32

	DeblockingFilterControlPresent bool
	ConstrainedIntraPred           bool
	RedundantPicCntPresent         bool

	Transform8x8Mode          bool
	PicScalingMatrixPresent   bool
	SecondChromaQpIndexOffset int32

	Scaling scalingLists

	hasExt bool
	raw    []byte
}

// ParsePPS parses a picture parameter set from its RBSP.
func ParsePPS(rbsp []byte, sps *SPS) (*PPS, error) {
	var c getBits

	c.init(rbsp)

	p := &PPS{Scaling: flatScalingLists()}

	p.ID = c.ue()
	p.SPSID = c.ue()

	if p.ID > 255 || p.SPSID > 31 {
		return nil, errInvalidf("pic_parameter_set_id %d, seq_parameter_set_id %d", p.ID, p.SPSID)
	}

	p.EntropyCodingMode = c.bit() != 0
	p.BottomFieldPicOrderInFramePresent = c.bit() != 0

	p.NumSliceGroupsMinus1 = c.ue()
	if p.NumSliceGroupsMinus1 > 7 {
		return nil, errInvalidf("num_slice_groups_minus1 %d", p.NumSliceGroupsMinus1)
	}

	if p.NumSliceGroupsMinus1 > 0 {
		if err := p.parseSliceGroupMap(&c); err != nil {
			return nil, err
		}
	}

	p.NumRefIdxL0DefaultActiveMinus1 = c.ue()
	p.NumRefIdxL1DefaultActiveMinus1 = c.ue()

	if p.NumRefIdxL0DefaultActiveMinus1 > 31 || p.NumRefIdxL1DefaultActiveMinus1 > 31 {
		return nil, errInvalidf("num_ref_idx_default_active_minus1 %d/%d",
			p.NumRefIdxL0DefaultActiveMinus1, p.NumRefIdxL1DefaultActiveMinus1)
	}

	p.WeightedPred = c.bit() != 0
	p.WeightedBipredIDC = uint8(c.bits(2))

	p.PicInitQpMinus26 = c.se()
	p.PicInitQsMinus26 = c.se()
	p.ChromaQpIndexOffset = c.se()
	p.SecondChromaQpIndexOffset = p.ChromaQpIndexOffset

	p.DeblockingFilterControlPresent = c.bit() != 0
	p.ConstrainedIntraPred = c.bit() != 0
	p.RedundantPicCntPresent = c.bit() != 0

	chroma := uint32(1)
	seqMatrix := false

	if sps != nil {
		chroma = sps.ChromaFormatIDC
		seqMatrix = sps.SeqScalingMatrixPresent
		p.Scaling = sps.Scaling
		p.Scaling.present = [12]bool{}
	}

	p.hasExt = c.moreRBSPData()

	if p.hasExt {
		p.Transform8x8Mode = c.bit() != 0
		p.PicScalingMatrixPresent = c.bit() != 0

		if p.PicScalingMatrixPresent {
			count := 6
			if p.Transform8x8Mode {
				if chroma == 3 {
					count += 6
				} else {
					count += 2
				}
			}

			fb := fallbackA()
			if seqMatrix {
				fb = fallbackB(&sps.Scaling)
			}

			scalingMatrix(&c, &p.Scaling, count, fb)
		}

		p.SecondChromaQpIndexOffset = c.se()
	}

	if c.err {
		return nil, errInvalidf("truncated picture parameter set")
	}

	if p.ChromaQpIndexOffset < -12 || p.ChromaQpIndexOffset > 12 ||
		p.SecondChromaQpIndexOffset < -12 || p.SecondChromaQpIndexOffset > 12 {
		return nil, errInvalidf("chroma_qp_index_offset %d/%d",
			p.ChromaQpIndexOffset, p.SecondChromaQpIndexOffset)
	}

	return p, nil
}

func (p *PPS) parseSliceGroupMap(c *getBits) error {
	p.SliceGroupMapType = c.ue()

	switch p.SliceGroupMapType {
	case 0:
		p.RunLengthMinus1 = make([]uint32, p.NumSliceGroupsMinus1+1)
		for i := range p.RunLengthMinus1 {
			p.RunLengthMinus1[i] = c.ue()
		}
	case 1:
	case 2:
		p.TopLeft = make([]uint32, p.NumSliceGroupsMinus1)
		p.BottomRight = make([]uint32, p.NumSliceGroupsMinus1)

		for i := range p.TopLeft {
			p.TopLeft[i] = c.ue()
			p.BottomRight[i] = c.ue()
		}
	case 3, 4, 5:
		p.SliceGroupChangeDirection = c.bit() != 0
		p.SliceGroupChangeRateMinus1 = c.ue()
	case 6:
		n := c.ue()

		width := 0
		for 1<<width < int(p.NumSliceGroupsMinus1)+1 {
			width++
		}

		if n > 1<<22 || (int(n)+1)*width > len(c.data)*8-c.pos() {
			return errInvalidf("pic_size_in_map_units_minus1 %d", n)
		}

		p.SliceGroupID = make([]uint32, n+1)
		for i := range p.SliceGroupID {
			p.SliceGroupID[i] = c.bits(width)
		}
	default:
		return errInvalidf("slice_group_map_type %d", p.SliceGroupMapType)
	}

	return nil
}
