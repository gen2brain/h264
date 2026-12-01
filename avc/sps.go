package avc

import "time"

type hrdParameters struct {
	cpbCntMinus1 uint32
	bitRateScale uint8
	cpbSizeScale uint8

	bitRateValueMinus1 []uint32
	cpbSizeValueMinus1 []uint32
	cbrFlag            []bool

	initialCPBRemovalDelayLengthMinus1 uint8
	cpbRemovalDelayLengthMinus1        uint8
	dpbOutputDelayLengthMinus1         uint8
	timeOffsetLength                   uint8
}

type vuiParameters struct {
	aspectRatioInfoPresent bool
	aspectRatioIDC         uint8
	sarWidth               uint16
	sarHeight              uint16

	overscanInfoPresent     bool
	overscanAppropriate     bool
	videoSignalTypePresent  bool
	videoFormat             uint8
	videoFullRange          bool
	colorDescriptionPresent bool
	colorPrimaries          uint8
	transferCharacteristics uint8
	matrixCoefficients      uint8

	chromaLocInfoPresent      bool
	chromaSampleLocTypeTop    uint32
	chromaSampleLocTypeBottom uint32

	timingInfoPresent bool
	numUnitsInTick    uint32
	timeScale         uint32
	fixedFrameRate    bool

	nalHRDPresent bool
	vclHRDPresent bool
	nalHRD        hrdParameters
	vclHRD        hrdParameters
	lowDelayHRD   bool

	picStructPresent bool

	bitstreamRestriction           bool
	motionVectorsOverPicBoundaries bool
	maxBytesPerPicDenom            uint32
	maxBitsPerMBDenom              uint32
	log2MaxMVLengthHorizontal      uint32
	log2MaxMVLengthVertical        uint32
	maxNumReorderFrames            uint32
	maxDecFrameBuffering           uint32
}

// SPS is a sequence parameter set, 7.3.2.1.
type SPS struct {
	ProfileIDC    uint8
	ConstraintSet uint8
	LevelIDC      uint8
	ID            uint32

	ChromaFormatIDC             uint32
	SeparateColorPlane          bool
	BitDepthLumaMinus8          uint32
	BitDepthChromaMinus8        uint32
	QpprimeYZeroTransformBypass bool
	SeqScalingMatrixPresent     bool
	Scaling                     scalingLists

	Log2MaxFrameNumMinus4 uint32
	PicOrderCntType       uint32

	Log2MaxPicOrderCntLsbMinus4 uint32
	DeltaPicOrderAlwaysZero     bool
	OffsetForNonRefPic          int32
	OffsetForTopToBottomField   int32
	OffsetForRefFrame           []int32

	MaxNumRefFrames           uint32
	GapsInFrameNumAllowed     bool
	PicWidthInMbsMinus1       uint32
	PicHeightInMapUnitsMinus1 uint32
	FrameMbsOnly              bool
	MbAdaptiveFrameField      bool
	Direct8x8Inference        bool

	FrameCropping bool
	CropLeft      uint32
	CropRight     uint32
	CropTop       uint32
	CropBottom    uint32

	VUIPresent bool
	VUI        vuiParameters

	raw []byte
}

// ChromaArrayType is the variable of 7.4.2.1.1.
func (s *SPS) ChromaArrayType() uint32 {
	if s.SeparateColorPlane {
		return 0
	}

	return s.ChromaFormatIDC
}

// SubWidthC and SubHeightC are Table 6-1.
func (s *SPS) SubWidthC() uint32 {
	if s.ChromaArrayType() == 3 {
		return 1
	}

	return 2
}

func (s *SPS) SubHeightC() uint32 {
	if s.ChromaArrayType() == 1 {
		return 2
	}

	return 1
}

// MbWidthC and MbHeightC are the chroma macroblock dimensions of 6.2.
func (s *SPS) MbWidthC() uint32 {
	if s.ChromaArrayType() == 0 {
		return 0
	}

	return 16 / s.SubWidthC()
}

func (s *SPS) MbHeightC() uint32 {
	if s.ChromaArrayType() == 0 {
		return 0
	}

	return 16 / s.SubHeightC()
}

// BitDepthY and BitDepthC are the luma and chroma bit depths.
func (s *SPS) BitDepthY() uint32 { return 8 + s.BitDepthLumaMinus8 }
func (s *SPS) BitDepthC() uint32 { return 8 + s.BitDepthChromaMinus8 }

// QpBdOffsetY and QpBdOffsetC are the quantiser range extensions of 7.4.2.1.1.
func (s *SPS) QpBdOffsetY() int32 { return int32(6 * s.BitDepthLumaMinus8) }
func (s *SPS) QpBdOffsetC() int32 { return int32(6 * s.BitDepthChromaMinus8) }

// PicWidthInMbs and PicHeightInMapUnits are the coded dimensions in
// macroblocks and map units.
func (s *SPS) PicWidthInMbs() uint32 { return s.PicWidthInMbsMinus1 + 1 }

func (s *SPS) PicHeightInMapUnits() uint32 { return s.PicHeightInMapUnitsMinus1 + 1 }

// FrameHeightInMbs is 7-18.
func (s *SPS) FrameHeightInMbs() uint32 {
	if s.FrameMbsOnly {
		return s.PicHeightInMapUnits()
	}

	return 2 * s.PicHeightInMapUnits()
}

// MaxFrameNum and MaxPicOrderCntLsb are the wrap points of frame_num and
// pic_order_cnt_lsb.
func (s *SPS) MaxFrameNum() uint32 { return 1 << (s.Log2MaxFrameNumMinus4 + 4) }

func (s *SPS) MaxPicOrderCntLsb() uint32 { return 1 << (s.Log2MaxPicOrderCntLsbMinus4 + 4) }

func (s *SPS) cropUnits() (x, y uint32) {
	x, y = 1, 1

	if s.ChromaArrayType() != 0 {
		x, y = s.SubWidthC(), s.SubHeightC()
	}

	if !s.FrameMbsOnly {
		y *= 2
	}

	return x, y
}

// Width and Height are the coded dimensions, cropped per 7.4.2.1.1.
func (s *SPS) Width() int {
	w := s.PicWidthInMbs() * 16

	if s.FrameCropping {
		unit, _ := s.cropUnits()
		w -= unit * (s.CropLeft + s.CropRight)
	}

	return int(w)
}

func (s *SPS) Height() int {
	h := s.FrameHeightInMbs() * 16

	if s.FrameCropping {
		_, unit := s.cropUnits()
		h -= unit * (s.CropTop + s.CropBottom)
	}

	return int(h)
}

func highProfile(profileIDC uint8) bool {
	switch profileIDC {
	case 100, 110, 122, 244, 44, 83, 86, 118, 128, 138, 139, 134, 135:
		return true
	}

	return false
}

// ParseSPS parses a sequence parameter set from its RBSP.
func ParseSPS(rbsp []byte) (*SPS, error) {
	var c getBits

	c.init(rbsp)

	s := &SPS{
		ChromaFormatIDC: 1,
		Scaling:         flatScalingLists(),
	}

	s.ProfileIDC = uint8(c.bits(8))
	s.ConstraintSet = uint8(c.bits(6))
	c.skip(2)
	s.LevelIDC = uint8(c.bits(8))
	s.ID = c.ue()

	if s.ID > 31 {
		return nil, errInvalidf("seq_parameter_set_id %d", s.ID)
	}

	if highProfile(s.ProfileIDC) {
		s.ChromaFormatIDC = c.ue()
		if s.ChromaFormatIDC > 3 {
			return nil, errInvalidf("chroma_format_idc %d", s.ChromaFormatIDC)
		}

		if s.ChromaFormatIDC == 3 {
			s.SeparateColorPlane = c.bit() != 0
		}

		s.BitDepthLumaMinus8 = c.ue()
		s.BitDepthChromaMinus8 = c.ue()

		if s.BitDepthLumaMinus8 > 6 || s.BitDepthChromaMinus8 > 6 {
			return nil, errInvalidf("bit depth %d/%d", s.BitDepthY(), s.BitDepthC())
		}

		s.QpprimeYZeroTransformBypass = c.bit() != 0
		s.SeqScalingMatrixPresent = c.bit() != 0

		if s.SeqScalingMatrixPresent {
			count := 8
			if s.ChromaFormatIDC == 3 {
				count = 12
			}

			scalingMatrix(&c, &s.Scaling, count, fallbackA())
		}
	}

	s.Log2MaxFrameNumMinus4 = c.ue()
	if s.Log2MaxFrameNumMinus4 > 12 {
		return nil, errInvalidf("log2_max_frame_num_minus4 %d", s.Log2MaxFrameNumMinus4)
	}

	s.PicOrderCntType = c.ue()

	switch s.PicOrderCntType {
	case 0:
		s.Log2MaxPicOrderCntLsbMinus4 = c.ue()
		if s.Log2MaxPicOrderCntLsbMinus4 > 12 {
			return nil, errInvalidf("log2_max_pic_order_cnt_lsb_minus4 %d", s.Log2MaxPicOrderCntLsbMinus4)
		}
	case 1:
		s.DeltaPicOrderAlwaysZero = c.bit() != 0
		s.OffsetForNonRefPic = c.se()
		s.OffsetForTopToBottomField = c.se()

		n := c.ue()
		if n > 255 {
			return nil, errInvalidf("num_ref_frames_in_pic_order_cnt_cycle %d", n)
		}

		s.OffsetForRefFrame = make([]int32, n)
		for i := range s.OffsetForRefFrame {
			s.OffsetForRefFrame[i] = c.se()
		}
	case 2:
	default:
		return nil, errInvalidf("pic_order_cnt_type %d", s.PicOrderCntType)
	}

	s.MaxNumRefFrames = c.ue()
	if s.MaxNumRefFrames > 16 {
		return nil, errInvalidf("max_num_ref_frames %d", s.MaxNumRefFrames)
	}

	s.GapsInFrameNumAllowed = c.bit() != 0
	s.PicWidthInMbsMinus1 = c.ue()
	s.PicHeightInMapUnitsMinus1 = c.ue()
	s.FrameMbsOnly = c.bit() != 0

	if !s.FrameMbsOnly {
		s.MbAdaptiveFrameField = c.bit() != 0
	}

	s.Direct8x8Inference = c.bit() != 0

	s.FrameCropping = c.bit() != 0
	if s.FrameCropping {
		s.CropLeft = c.ue()
		s.CropRight = c.ue()
		s.CropTop = c.ue()
		s.CropBottom = c.ue()
	}

	s.VUIPresent = c.bit() != 0
	if s.VUIPresent {
		parseVUI(&c, &s.VUI)
	}

	if c.err {
		return nil, errInvalidf("truncated sequence parameter set")
	}

	if err := s.validate(); err != nil {
		return nil, err
	}

	return s, nil
}

func (s *SPS) validate() error {
	const maxMbs = 36864

	w, h := s.PicWidthInMbs(), s.FrameHeightInMbs()

	if w == 0 || h == 0 || w > 4*maxMbs || h > 4*maxMbs || uint64(w)*uint64(h) > 16*maxMbs {
		return errInvalidf("picture %dx%d macroblocks", w, h)
	}

	if s.FrameCropping {
		unitX, unitY := s.cropUnits()

		if uint64(unitX)*(uint64(s.CropLeft)+uint64(s.CropRight)) >= uint64(w)*16 ||
			uint64(unitY)*(uint64(s.CropTop)+uint64(s.CropBottom)) >= uint64(h)*16 {
			return errInvalidf("cropping %d,%d,%d,%d leaves nothing of %dx%d macroblocks",
				s.CropLeft, s.CropRight, s.CropTop, s.CropBottom, w, h)
		}
	}

	return nil
}

// Color is the video signal type of E.2.1, as code points of Table E-3 to E-5.
type Color struct {
	FullRange bool
	Primaries uint8
	Transfer  uint8
	Matrix    uint8
}

// MaxDecFrameBuffering is the size of the decoded picture buffer in frames.
func (s *SPS) MaxDecFrameBuffering() int {
	if s.VUIPresent && s.VUI.bitstreamRestriction {
		return min(max(int(s.VUI.maxDecFrameBuffering), 1), 16)
	}

	var mbs int

	switch s.LevelIDC {
	case 9:
		mbs = 396
	case 10:
		mbs = 396
	case 11:
		mbs = 900
		if s.ConstraintSet&0x10 != 0 && s.ProfileIDC != 100 && s.ProfileIDC != 110 && s.ProfileIDC != 122 && s.ProfileIDC != 244 {
			mbs = 396
		}
	case 12, 13, 20:
		mbs = 2376
	case 21:
		mbs = 4752
	case 22, 30:
		mbs = 8100
	case 31:
		mbs = 18000
	case 32:
		mbs = 20480
	case 40, 41:
		mbs = 32768
	case 42:
		mbs = 34816
	case 50:
		mbs = 110400
	case 51, 52:
		mbs = 184320
	case 60, 61, 62:
		mbs = 696320
	default:
		return 16
	}

	return min(max(mbs/int(s.PicWidthInMbs()*s.FrameHeightInMbs()), 1), 16)
}

// Color is the color description the sequence signals.
func (s *SPS) Color() Color {
	c := Color{Primaries: 2, Transfer: 2, Matrix: 2}

	if !s.VUIPresent || !s.VUI.videoSignalTypePresent {
		return c
	}

	c.FullRange = s.VUI.videoFullRange

	if s.VUI.colorDescriptionPresent {
		c.Primaries = s.VUI.colorPrimaries
		c.Transfer = s.VUI.transferCharacteristics
		c.Matrix = s.VUI.matrixCoefficients
	}

	return c
}

var sampleAspects = [17][2]int{
	{0, 0}, {1, 1}, {12, 11}, {10, 11}, {16, 11}, {40, 33}, {24, 11}, {20, 11}, {32, 11},
	{80, 33}, {18, 11}, {15, 11}, {64, 33}, {160, 99}, {4, 3}, {3, 2}, {2, 1},
}

// SAR is the sample aspect ratio of Table E-1, 0:0 when unspecified.
func (s *SPS) SAR() (w, h int) {
	v := &s.VUI

	switch {
	case !s.VUIPresent || !v.aspectRatioInfoPresent:
		return 0, 0
	case v.aspectRatioIDC == 255:
		if v.sarWidth == 0 || v.sarHeight == 0 {
			return 0, 0
		}

		return int(v.sarWidth), int(v.sarHeight)
	case int(v.aspectRatioIDC) < len(sampleAspects):
		a := sampleAspects[v.aspectRatioIDC]

		return a[0], a[1]
	}

	return 0, 0
}

// FrameDuration is two ticks of the VUI timing, 0 when the stream has none.
func (s *SPS) FrameDuration() time.Duration {
	v := &s.VUI
	if !s.VUIPresent || !v.timingInfoPresent || v.numUnitsInTick == 0 || v.timeScale == 0 {
		return 0
	}

	return time.Duration(2 * uint64(v.numUnitsInTick) * uint64(time.Second) / uint64(v.timeScale))
}

func parseVUI(c *getBits, v *vuiParameters) {
	v.aspectRatioInfoPresent = c.bit() != 0
	if v.aspectRatioInfoPresent {
		v.aspectRatioIDC = uint8(c.bits(8))

		if v.aspectRatioIDC == 255 {
			v.sarWidth = uint16(c.bits(16))
			v.sarHeight = uint16(c.bits(16))
		}
	}

	v.overscanInfoPresent = c.bit() != 0
	if v.overscanInfoPresent {
		v.overscanAppropriate = c.bit() != 0
	}

	v.videoSignalTypePresent = c.bit() != 0
	if v.videoSignalTypePresent {
		v.videoFormat = uint8(c.bits(3))
		v.videoFullRange = c.bit() != 0

		v.colorDescriptionPresent = c.bit() != 0
		if v.colorDescriptionPresent {
			v.colorPrimaries = uint8(c.bits(8))
			v.transferCharacteristics = uint8(c.bits(8))
			v.matrixCoefficients = uint8(c.bits(8))
		}
	}

	v.chromaLocInfoPresent = c.bit() != 0
	if v.chromaLocInfoPresent {
		v.chromaSampleLocTypeTop = c.ue()
		v.chromaSampleLocTypeBottom = c.ue()
	}

	v.timingInfoPresent = c.bit() != 0
	if v.timingInfoPresent {
		v.numUnitsInTick = c.bits(32)
		v.timeScale = c.bits(32)
		v.fixedFrameRate = c.bit() != 0
	}

	v.nalHRDPresent = c.bit() != 0
	if v.nalHRDPresent {
		parseHRD(c, &v.nalHRD)
	}

	v.vclHRDPresent = c.bit() != 0
	if v.vclHRDPresent {
		parseHRD(c, &v.vclHRD)
	}

	if v.nalHRDPresent || v.vclHRDPresent {
		v.lowDelayHRD = c.bit() != 0
	}

	v.picStructPresent = c.bit() != 0

	v.bitstreamRestriction = c.bit() != 0
	if v.bitstreamRestriction {
		v.motionVectorsOverPicBoundaries = c.bit() != 0
		v.maxBytesPerPicDenom = c.ue()
		v.maxBitsPerMBDenom = c.ue()
		v.log2MaxMVLengthHorizontal = c.ue()
		v.log2MaxMVLengthVertical = c.ue()
		v.maxNumReorderFrames = c.ue()
		v.maxDecFrameBuffering = c.ue()
	}
}

func parseHRD(c *getBits, h *hrdParameters) {
	h.cpbCntMinus1 = c.ue()
	if h.cpbCntMinus1 > 31 {
		c.err = true

		return
	}

	h.bitRateScale = uint8(c.bits(4))
	h.cpbSizeScale = uint8(c.bits(4))

	n := int(h.cpbCntMinus1) + 1
	h.bitRateValueMinus1 = make([]uint32, n)
	h.cpbSizeValueMinus1 = make([]uint32, n)
	h.cbrFlag = make([]bool, n)

	for i := range n {
		h.bitRateValueMinus1[i] = c.ue()
		h.cpbSizeValueMinus1[i] = c.ue()
		h.cbrFlag[i] = c.bit() != 0
	}

	h.initialCPBRemovalDelayLengthMinus1 = uint8(c.bits(5))
	h.cpbRemovalDelayLengthMinus1 = uint8(c.bits(5))
	h.dpbOutputDelayLengthMinus1 = uint8(c.bits(5))
	h.timeOffsetLength = uint8(c.bits(5))
}
