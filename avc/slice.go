package avc

// SliceType is the slice_type of 7.4.3, reduced modulo 5.
type SliceType uint8

const (
	SliceP SliceType = iota
	SliceB
	SliceI
	SliceSP
	SliceSI
)

// IsIntra and IsInter classify a slice type.
func (t SliceType) IsIntra() bool { return t == SliceI || t == SliceSI }

func (t SliceType) IsInter() bool { return t == SliceP || t == SliceB || t == SliceSP }

type refPicListModification struct {
	idc uint32
	val uint32
}

type predWeight struct {
	lumaWeight int32
	lumaOffset int32

	chromaWeight [2]int32
	chromaOffset [2]int32
}

type mmco struct {
	op uint32

	differenceOfPicNumsMinus1 uint32
	longTermPicNum            uint32
	longTermFrameIdx          uint32
	maxLongTermFrameIdxPlus1  uint32
}

// SliceHeader is a slice header, 7.3.3.
type SliceHeader struct {
	FirstMbInSlice uint32
	SliceType      SliceType
	AllSameType    bool
	PPSID          uint32
	ColourPlaneID  uint32

	FrameNum    uint32
	FieldPic    bool
	BottomField bool

	IDRPicID uint32

	PicOrderCntLsb         uint32
	DeltaPicOrderCntBottom int32
	DeltaPicOrderCnt       [2]int32

	RedundantPicCnt uint32

	DirectSpatialMvPred bool

	NumRefIdxActiveOverride bool
	NumRefIdxL0ActiveMinus1 uint32
	NumRefIdxL1ActiveMinus1 uint32

	RefPicListModL0 []refPicListModification
	RefPicListModL1 []refPicListModification

	LumaLog2WeightDenom   uint32
	ChromaLog2WeightDenom uint32
	WeightL0              []predWeight
	WeightL1              []predWeight

	NoOutputOfPriorPics   bool
	LongTermReference     bool
	AdaptiveRefPicMarking bool
	MMCO                  []mmco

	CabacInitIDC uint32
	SliceQpDelta int32

	SpForSwitch  bool
	SliceQsDelta int32

	DisableDeblockingFilterIDC uint32
	SliceAlphaC0OffsetDiv2     int32
	SliceBetaOffsetDiv2        int32

	SliceGroupChangeCycle uint32

	headerBits int
}

// MbaffFrame is MbaffFrameFlag of 7-25.
func (h *SliceHeader) MbaffFrame(s *SPS) bool {
	return s.MbAdaptiveFrameField && !h.FieldPic
}

// ParseSliceHeader parses a slice header from the RBSP of a coded slice NAL.
func ParseSliceHeader(rbsp []byte, nal NALUnit, sps *SPS, pps *PPS) (*SliceHeader, error) {
	var c getBits

	c.init(rbsp)

	h := &SliceHeader{}

	h.FirstMbInSlice = c.ue()

	st := c.ue()
	if st > 9 {
		return nil, errInvalidf("slice_type %d", st)
	}

	h.AllSameType = st >= 5
	h.SliceType = SliceType(st % 5)

	h.PPSID = c.ue()

	if h.PPSID != pps.ID {
		return nil, errInvalidf("slice names picture parameter set %d, given %d", h.PPSID, pps.ID)
	}

	if sps.SeparateColourPlane {
		h.ColourPlaneID = c.bits(2)

		if h.ColourPlaneID > 2 {
			return nil, errInvalidf("colour_plane_id %d", h.ColourPlaneID)
		}
	}

	h.FrameNum = c.bits(int(sps.Log2MaxFrameNumMinus4) + 4)

	if !sps.FrameMbsOnly {
		h.FieldPic = c.bit() != 0
		if h.FieldPic {
			h.BottomField = c.bit() != 0
		}
	}

	idr := nal.Type == NALSliceIDR
	if idr {
		h.IDRPicID = c.ue()
	}

	switch sps.PicOrderCntType {
	case 0:
		h.PicOrderCntLsb = c.bits(int(sps.Log2MaxPicOrderCntLsbMinus4) + 4)

		if pps.BottomFieldPicOrderInFramePresent && !h.FieldPic {
			h.DeltaPicOrderCntBottom = c.se()
		}
	case 1:
		if !sps.DeltaPicOrderAlwaysZero {
			h.DeltaPicOrderCnt[0] = c.se()

			if pps.BottomFieldPicOrderInFramePresent && !h.FieldPic {
				h.DeltaPicOrderCnt[1] = c.se()
			}
		}
	}

	if pps.RedundantPicCntPresent {
		h.RedundantPicCnt = c.ue()
	}

	if h.SliceType == SliceB {
		h.DirectSpatialMvPred = c.bit() != 0
	}

	h.NumRefIdxL0ActiveMinus1 = pps.NumRefIdxL0DefaultActiveMinus1
	h.NumRefIdxL1ActiveMinus1 = pps.NumRefIdxL1DefaultActiveMinus1

	if h.SliceType.IsInter() {
		h.NumRefIdxActiveOverride = c.bit() != 0

		if h.NumRefIdxActiveOverride {
			h.NumRefIdxL0ActiveMinus1 = c.ue()

			if h.SliceType == SliceB {
				h.NumRefIdxL1ActiveMinus1 = c.ue()
			}
		}
	}

	max := uint32(31)
	if !h.FieldPic {
		max = 15
	}

	if h.NumRefIdxL0ActiveMinus1 > max || h.NumRefIdxL1ActiveMinus1 > max {
		return nil, errInvalidf("num_ref_idx_active_minus1 %d/%d",
			h.NumRefIdxL0ActiveMinus1, h.NumRefIdxL1ActiveMinus1)
	}

	if nal.Type == NALSliceExt || nal.Type == NALSliceExtDepth {
		return nil, errUnsupportedf("multiview slice extension")
	}

	if err := h.parseRefPicListModification(&c); err != nil {
		return nil, err
	}

	if (pps.WeightedPred && (h.SliceType == SliceP || h.SliceType == SliceSP)) ||
		(pps.WeightedBipredIDC == 1 && h.SliceType == SliceB) {
		h.parsePredWeightTable(&c, sps)
	}

	if nal.RefIDC != 0 {
		if err := h.parseDecRefPicMarking(&c, idr); err != nil {
			return nil, err
		}
	}

	if pps.EntropyCodingMode && !h.SliceType.IsIntra() {
		h.CabacInitIDC = c.ue()

		if h.CabacInitIDC > 2 {
			return nil, errInvalidf("cabac_init_idc %d", h.CabacInitIDC)
		}
	}

	h.SliceQpDelta = c.se()

	if h.SliceType == SliceSP || h.SliceType == SliceSI {
		if h.SliceType == SliceSP {
			h.SpForSwitch = c.bit() != 0
		}

		h.SliceQsDelta = c.se()
	}

	if pps.DeblockingFilterControlPresent {
		h.DisableDeblockingFilterIDC = c.ue()

		if h.DisableDeblockingFilterIDC > 2 {
			return nil, errInvalidf("disable_deblocking_filter_idc %d", h.DisableDeblockingFilterIDC)
		}

		if h.DisableDeblockingFilterIDC != 1 {
			h.SliceAlphaC0OffsetDiv2 = c.se()
			h.SliceBetaOffsetDiv2 = c.se()
		}
	}

	if pps.NumSliceGroupsMinus1 > 0 && pps.SliceGroupMapType >= 3 && pps.SliceGroupMapType <= 5 {
		units := sps.PicHeightInMapUnits() * sps.PicWidthInMbs()
		rate := pps.SliceGroupChangeRateMinus1 + 1

		n := 0
		for 1<<n < int(units/rate+1) {
			n++
		}

		h.SliceGroupChangeCycle = c.bits(n)
	}

	if c.err {
		return nil, errInvalidf("truncated slice header")
	}

	h.headerBits = c.pos()

	return h, nil
}

func (h *SliceHeader) parseRefPicListModification(c *getBits) error {
	read := func() ([]refPicListModification, error) {
		if c.bit() == 0 {
			return nil, nil
		}

		var mods []refPicListModification

		for {
			idc := c.ue()
			if idc == 3 {
				return mods, nil
			}

			if idc > 3 {
				return nil, errInvalidf("modification_of_pic_nums_idc %d", idc)
			}

			mods = append(mods, refPicListModification{idc: idc, val: c.ue()})

			if len(mods) > 64 || c.err {
				return nil, errInvalidf("runaway reference list modification")
			}
		}
	}

	if !h.SliceType.IsIntra() {
		mods, err := read()
		if err != nil {
			return err
		}

		h.RefPicListModL0 = mods
	}

	if h.SliceType == SliceB {
		mods, err := read()
		if err != nil {
			return err
		}

		h.RefPicListModL1 = mods
	}

	return nil
}

func (h *SliceHeader) parsePredWeightTable(c *getBits, sps *SPS) {
	h.LumaLog2WeightDenom = c.ue()

	chroma := sps.ChromaArrayType() != 0
	if chroma {
		h.ChromaLog2WeightDenom = c.ue()
	}

	// 8.4.2.3.2 scales the offsets by the bit depth.
	shiftY := uint32(sps.BitDepthLumaMinus8)
	shiftC := uint32(sps.BitDepthChromaMinus8)

	read := func(n int) []predWeight {
		w := make([]predWeight, n)

		for i := range w {
			w[i].lumaWeight = 1 << h.LumaLog2WeightDenom
			w[i].chromaWeight[0] = 1 << h.ChromaLog2WeightDenom
			w[i].chromaWeight[1] = w[i].chromaWeight[0]

			if c.bit() != 0 {
				w[i].lumaWeight = c.se()
				w[i].lumaOffset = c.se() << shiftY
			}

			if chroma && c.bit() != 0 {
				for j := range 2 {
					w[i].chromaWeight[j] = c.se()
					w[i].chromaOffset[j] = c.se() << shiftC
				}
			}

			if c.err {
				return w
			}
		}

		return w
	}

	h.WeightL0 = read(int(h.NumRefIdxL0ActiveMinus1) + 1)

	if h.SliceType == SliceB {
		h.WeightL1 = read(int(h.NumRefIdxL1ActiveMinus1) + 1)
	}
}

func (h *SliceHeader) parseDecRefPicMarking(c *getBits, idr bool) error {
	if idr {
		h.NoOutputOfPriorPics = c.bit() != 0
		h.LongTermReference = c.bit() != 0

		return nil
	}

	h.AdaptiveRefPicMarking = c.bit() != 0
	if !h.AdaptiveRefPicMarking {
		return nil
	}

	for {
		var m mmco

		m.op = c.ue()

		switch m.op {
		case 0:
			return nil
		case 1, 3:
			m.differenceOfPicNumsMinus1 = c.ue()
		case 2:
			m.longTermPicNum = c.ue()
		case 4:
			m.maxLongTermFrameIdxPlus1 = c.ue()
		case 5:
		case 6:
		default:
			return errInvalidf("memory_management_control_operation %d", m.op)
		}

		if m.op == 3 || m.op == 6 {
			m.longTermFrameIdx = c.ue()
		}

		h.MMCO = append(h.MMCO, m)

		if len(h.MMCO) > 64 || c.err {
			return errInvalidf("runaway reference picture marking")
		}
	}
}
