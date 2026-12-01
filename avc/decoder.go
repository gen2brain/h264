/*
Package avc decodes an H.264/AVC bitstream.

[Decoder.DecodeNAL] takes one NAL unit at a time and returns the pictures that
are ready, which is not the same as the pictures it just decoded: a stream that
codes out of display order is held back and released by picture order count.
[Decoder.Flush] drains what is left at the end.

	var d avc.Decoder

	for _, nal := range avc.SplitAnnexB(data) {
		pics, err := d.DecodeNAL(nal)
		if err != nil {
			return err
		}

		for _, p := range pics {
			p.Release()
		}
	}

[SplitAnnexB] frames a start-code delimited stream and [SplitAVCC] the
length-prefixed one carried inside MP4 and MKV. [ParseSPS], [ParsePPS] and
[ParseSliceHeader] read the parameter sets and slice headers on their own, for
a caller that wants the structure of a stream rather than its pictures.

# Pictures

A [Picture] holds its planes as either 8-bit or 16-bit samples, in Y/Cb/Cr or
Y16/Cb16/Cr16, chosen by the bit depth of the sequence. Strides are in samples.
Width and Height stay as decoded because prediction reads the whole plane;
CropX, CropY, CropW and CropH are what a caller should display.

An interlaced sequence is decoded into frames. A picture coded as two fields is
returned once both of them have arrived, and a picture coded with macroblock
pairs is returned whole, so a caller sees frames either way.

[Picture.Release] hands the planes back to the decoder to be reused by a later
picture. It is optional, since a picture that is never released is collected
like any other value, but it keeps a long sequence from allocating a fresh set
of planes per frame. Reading the planes afterwards is a mistake; releasing twice
is not.

# Errors

[ErrInvalid] means the bitstream is malformed. [ErrUnsupported] means it is
valid and declares a coding tool this decoder does not implement, which is
refused rather than decoded into a picture that merely looks plausible. Those
tools are the lossless transform bypass, SI and SP slices, slice groups, data
partitioning, and the multiview and scalable extensions.

# Limits

[Decoder.SizeLimit] bounds the luma sample count a sequence parameter set may
allocate, so that a malformed stream cannot ask for an unbounded picture. Zero
selects 2^25 samples.

# Threading

[Decoder.Threads] bounds the pictures decoded at once. Zero means GOMAXPROCS
and one decodes serially. Each picture decodes on a goroutine of its own while
the next one is parsed, and waits only for the rows of its references it reads.

Decoding ahead costs latency: [Decoder.DecodeNAL] holds back up to Threads-1
more pictures than the stream's reorder depth, and an error in a picture decoded
in the background is returned by a later call. A caller that needs each picture
the moment it is complete sets Threads to one.
*/
package avc

import (
	"errors"
	"fmt"
	"slices"
	"sync"
)

var (
	ErrInvalid     = errors.New("avc: invalid bitstream")
	ErrUnsupported = errors.New("avc: unsupported feature")
)

func errInvalidf(format string, a ...any) error {
	return fmt.Errorf("%w: %s", ErrInvalid, fmt.Sprintf(format, a...))
}

func errUnsupportedf(format string, a ...any) error {
	return fmt.Errorf("%w: %s", ErrUnsupported, fmt.Sprintf(format, a...))
}

const (
	mbTypeI4x4 = iota
	mbTypeI8x8
	mbTypeI16x16
	mbTypePCM
	mbTypeP16x16
	mbTypeP16x8
	mbTypeP8x16
	mbTypeP8x8
	mbTypePSkip
	mbTypeB16x16
	mbTypeB16x8
	mbTypeB8x16
	mbTypeB8x8
	mbTypeBSkip
	mbTypeBDirect
)

type mbInfo struct {
	sliceID uint16

	typ   uint8
	intra bool

	qpY int8

	cbpLuma   uint8
	cbpChroma uint8

	i16Mode    uint8
	chromaMode uint8

	trans8x8 bool
	p8x8ref0 bool
	skipped  bool
	field    bool

	cbfDC uint8

	subTypes [4]uint8
	bModes   [2]int

	i4Modes [16]int8
	nz      [48]uint8

	done bool
}

func (m *mbInfo) coded(blk uint8) bool {
	if !m.trans8x8 {
		return m.nz[blk] != 0
	}

	b := blk / 4 * 4

	return m.nz[b]|m.nz[b+1]|m.nz[b+2]|m.nz[b+3] != 0
}

func (m *mbInfo) isInterB() bool {
	return m.typ >= mbTypeB16x16
}

func (d *Decoder) noSmallParts(m *mbInfo) bool {
	if m.isInterB() {
		return d.noSmallPartsB(m)
	}

	if m.typ != mbTypeP8x8 {
		return true
	}

	for _, t := range m.subTypes {
		if t != 0 {
			return false
		}
	}

	return true
}

type planeLayer struct {
	mbs     []mbInfo
	mvd     []int16
	slices  []sliceParams
	sliceID uint16
	prefix  int32
}

const noSlice = 0

type sliceKey struct {
	frameNum, ppsID, idrPicID, pocLsb uint32
	deltaBottom                       int32
	delta                             [2]int32
	pocType                           uint32
	field, bottom, refZero, idr       bool
}

func keyOf(h *SliceHeader, nal NALUnit, sps *SPS) sliceKey {
	return sliceKey{
		frameNum: h.FrameNum, ppsID: h.PPSID, idrPicID: h.IDRPicID, pocLsb: h.PicOrderCntLsb,
		deltaBottom: h.DeltaPicOrderCntBottom, delta: h.DeltaPicOrderCnt, pocType: sps.PicOrderCntType,
		field: h.FieldPic, bottom: h.BottomField, refZero: nal.RefIDC == 0, idr: nal.Type == NALSliceIDR,
	}
}

func (k sliceKey) firstOfPicture(p sliceKey) bool {
	switch {
	case k.frameNum != p.frameNum, k.ppsID != p.ppsID, k.field != p.field, k.bottom != p.bottom,
		k.refZero != p.refZero, k.idr != p.idr, k.idr && k.idrPicID != p.idrPicID:
		return true
	case k.pocType == 0:
		return k.pocLsb != p.pocLsb || k.deltaBottom != p.deltaBottom
	case k.pocType == 1:
		return k.delta != p.delta
	}

	return false
}

const defaultSizeLimit = 1 << 25

// Decoder decodes a stream one NAL unit at a time.
type Decoder struct {
	// SizeLimit bounds the luma sample count a sequence parameter set may
	// allocate. Zero selects 2^25.
	SizeLimit int

	// Threads bounds the pictures decoded at once: zero is GOMAXPROCS, one is serial.
	Threads int

	// Accel decodes the slices when it is set. Set it before the first NAL unit.
	Accel Accelerator

	noDeblock bool

	*stream
	frameDecoder
}

type stream struct {
	sps map[uint32]*SPS
	pps map[uint32]*PPS

	last     sliceKey
	haveLast bool

	shape     seqShape
	haveShape bool

	pending       *Picture
	pendingParity int
	pendingNum    int32

	buf dpb

	reorder []*Picture
	ready   []*Picture

	pool picPool

	out []*Picture

	mu       sync.Mutex
	freeBufs []frameBufs
	workers  []*Decoder
	sem      chan struct{}
	wg       sync.WaitGroup
	failed   error
}

type frameDecoder struct {
	activeSPS *SPS
	activePPS *PPS

	builtSPS *SPS
	builtPPS *PPS

	chromaArrayType       uint32
	subWidthC, subHeightC int
	subWShift, subHShift  uint
	chromaDCShift         uint
	mvShiftC              uint
	mvFracC               int16
	mvStepC               int
	mbWidthC, mbHeightC   int
	chromaBlocks          int

	mbPlanes int

	maxY, maxC           int32
	bdOffsetY, bdOffsetC int32
	shiftY, shiftC       uint32

	scale levelScale

	mbWidth, mbHeight int32
	frameMbHeight     int32

	mbaff    bool
	curField bool
	mbParity int

	mbCol, mbRow int32
	lay          mbLayout
	mbs          []mbInfo
	mvs          []mvInfo
	mvd          []int16

	separate   bool
	plane      int
	planesSeen uint8
	planeState [3]planeLayer

	prevQpDelta bool

	scan4x4 *[16]uint8
	scan8x8 *[64]uint8
	mbField int
	mvLimit int32

	cur     *Picture
	curPOC  int32
	curRef  bool
	sliceID uint16
	slices  []sliceParams

	curFrame    *Picture
	fieldPic    bool
	bottom      int
	secondField bool

	pocTop int32
	pocBot int32

	list  []refPic
	list1 []refPic

	listScratch [2][]refPic

	constrainedIntra bool

	col             colocated
	colShort        bool
	direct8x8       bool
	directSpatialMV bool

	weighted    bool
	bipredIDC   uint8
	weightL0    []predWeight
	weightL1    []predWeight
	lumaDenom   uint32
	chromaDenom uint32

	implicit [3][32][32]int16

	curHeader SliceHeader

	mc      mcScratch
	mcTmp   [16 * 16]uint8
	mcB0    [16 * 16]uint8
	mcB1    [16 * 16]uint8
	mcTmp16 [16 * 16]uint16
	mcB016  [16 * 16]uint16
	mcB116  [16 * 16]uint16

	sig [64]uint8

	mbPos []mbPoint

	cb getBits
	ca cabac

	jobs        []sliceJob
	ranJobs     int
	deferSlices bool

	filtered   int32
	filterStep int32
	decoded    int32
	rowStep    int32
	nextRow    int32

	waiting bool

	inner    [2]edgeParams
	innerSet bool

	prefix    int32
	doneNext  int32
	mbStarted int32

	bufs frameBufs
}

type sliceJob struct {
	nalType NALType
	refIDC  uint8

	data []byte
	buf  []byte

	h   SliceHeader
	sps *SPS
	pps *PPS

	plane   int
	sliceID uint16

	list  []refPic
	list1 []refPic

	col      colocated
	colShort bool
}

func (d *Decoder) init() {
	if d.stream == nil {
		d.stream = &stream{sps: map[uint32]*SPS{}, pps: map[uint32]*PPS{}}
	}

}

// DecodeNAL feeds one NAL unit and returns the pictures it completes, in display order, in a
// slice the next call reuses. An error leaves the decoder usable, and pictures may come with it.
func (d *Decoder) DecodeNAL(nal NALUnit) ([]*Picture, error) {
	d.init()

	d.out = d.out[:0]

	switch nal.Type {
	case NALSPS:
		s, err := ParseSPS(nal.RBSP)
		if err != nil {
			return nil, err
		}

		s.raw = slices.Clone(nal.Raw)
		d.sps[s.ID] = s

		return nil, nil
	case NALPPS:
		p, err := ParsePPS(nal.RBSP, d.sps[peekPPSSeqID(nal.RBSP)])
		if err != nil {
			return nil, err
		}

		p.raw = slices.Clone(nal.Raw)
		d.pps[p.ID] = p

		return nil, nil
	case NALSlice, NALSliceIDR:
		err := d.decodeSlice(nal)

		if failed := d.takeFailed(); err == nil {
			err = failed
		}

		d.deliver(false)

		return d.out, err
	case NALSliceDataA, NALSliceDataB, NALSliceDataC:
		return nil, errUnsupportedf("data partitioning")
	default:
		return nil, nil
	}
}

// Flush returns the pictures the decoder is still holding.
func (d *Decoder) Flush() []*Picture {
	d.init()

	d.out = d.out[:0]

	_ = d.finishPicture()

	d.dropPending()
	d.drain()
	d.deliver(true)

	d.wg.Wait()

	return d.out
}

// Reset drops held pictures and references; parameter sets are kept.
func (d *Decoder) Reset() {
	for _, p := range d.Flush() {
		p.Release()
	}

	d.buf.reset()
	d.takeFailed()
}

func peekPPSSeqID(rbsp []byte) uint32 {
	var c getBits

	c.init(rbsp)
	c.ue()

	return c.ue()
}

func peekSlicePicID(rbsp []byte) uint32 {
	var c getBits

	c.init(rbsp)
	c.ue()
	c.ue()

	return c.ue()
}

type seqShape struct {
	mbWidth, mbHeight    uint32
	chromaFormat         uint32
	bitDepthY, bitDepthC uint32
	separate, interlaced bool
}

func shapeOf(s *SPS) seqShape {
	return seqShape{
		mbWidth:      s.PicWidthInMbs(),
		mbHeight:     s.FrameHeightInMbs(),
		chromaFormat: s.ChromaFormatIDC,
		bitDepthY:    s.BitDepthY(),
		bitDepthC:    s.BitDepthC(),
		separate:     s.SeparateColorPlane,
		interlaced:   !s.FrameMbsOnly,
	}
}

func (d *Decoder) activate(s *SPS, p *PPS) error {
	if d.builtSPS == s && d.builtPPS == p {
		d.activeSPS, d.activePPS = s, p

		return nil
	}

	if err := d.refuse(s, p); err != nil {
		return err
	}

	limit := d.SizeLimit
	if limit <= 0 {
		limit = defaultSizeLimit
	}

	w, h := int(s.PicWidthInMbs()), int(s.FrameHeightInMbs())
	if w*h*256 > limit {
		return errInvalidf("picture of %d samples exceeds the size limit", w*h*256)
	}

	d.activeSPS, d.activePPS = s, p
	d.builtSPS, d.builtPPS = s, p
	d.shape, d.haveShape = shapeOf(s), true
	d.chromaArrayType = s.ChromaArrayType()
	d.subWidthC, d.subHeightC = int(s.SubWidthC()), int(s.SubHeightC())
	d.subWShift, d.subHShift = uint(d.subWidthC-1), uint(d.subHeightC-1)
	d.mvShiftC = uint(1 + d.subHeightC)
	d.mvFracC = int16(4*d.subHeightC - 1)
	d.mvStepC = 8 / (4 * d.subHeightC)
	d.mbWidthC, d.mbHeightC = int(s.MbWidthC()), int(s.MbHeightC())
	d.chromaBlocks = d.mbWidthC * d.mbHeightC / 16

	d.mbPlanes = 1
	if d.chromaArrayType == 3 {
		d.mbPlanes = 3
	}

	d.chromaDCShift = 2 - (d.subWShift + d.subHShift)
	d.maxY = 1<<s.BitDepthY() - 1
	d.maxC = 1<<s.BitDepthC() - 1
	d.bdOffsetY = 6 * int32(s.BitDepthLumaMinus8)
	d.bdOffsetC = 6 * int32(s.BitDepthChromaMinus8)
	d.shiftY = uint32(s.BitDepthLumaMinus8)
	d.shiftC = uint32(s.BitDepthChromaMinus8)
	d.mbWidth = int32(w)
	d.frameMbHeight = int32(h)

	d.separate = s.SeparateColorPlane

	d.buf.maxRefFrames = max(int(s.MaxNumRefFrames), 1)

	d.scale.build(&p.Scaling)
	d.constrainedIntra = p.ConstrainedIntraPred

	return nil
}

func (d *Decoder) refuse(s *SPS, p *PPS) error {
	switch {
	case s.QpprimeYZeroTransformBypass:
		return errUnsupportedf("qpprime_y_zero_transform_bypass_flag")
	case p.NumSliceGroupsMinus1 > 0:
		return errUnsupportedf("slice groups")
	}

	return nil
}

func (d *Decoder) decodeSlice(nal NALUnit) error {
	pps := d.pps[peekSlicePicID(nal.RBSP)]
	if pps == nil {
		return errInvalidf("slice names an unknown picture parameter set")
	}

	sps := d.sps[pps.SPSID]
	if sps == nil {
		return errInvalidf("picture parameter set names an unknown sequence parameter set")
	}

	h, err := ParseSliceHeader(nal.RBSP, nal, sps, pps)
	if err != nil {
		return err
	}

	switch h.SliceType {
	case SliceI, SliceP, SliceB:
	default:
		return errUnsupportedf("%s slices", sliceTypeName(h.SliceType))
	}

	if err := d.refuse(sps, pps); err != nil {
		return err
	}

	if h.RedundantPicCnt > 0 {
		return nil
	}

	idr := nal.Type == NALSliceIDR

	key := keyOf(h, nal, sps)

	start := d.cur == nil || !d.haveLast || key.firstOfPicture(d.last)
	if !start && h.FirstMbInSlice == 0 && sps.SeparateColorPlane {
		start = d.planesSeen&(1<<h.ColorPlaneID) != 0
	}

	reshaped := d.haveShape && shapeOf(sps) != d.shape

	if !start && reshaped {
		return errInvalidf("sequence parameters changed inside a picture")
	}

	d.last, d.haveLast = key, true

	if start {
		if err := d.finishPicture(); err != nil {
			return err
		}

		if idr || reshaped {
			d.dropPending()
			d.drain()
			d.buf.reset()
		}

		if err := d.activate(sps, pps); err != nil {
			return err
		}

		if !idr && sps.GapsInFrameNumAllowed {
			d.buf.fillFrameNumGap(int32(h.FrameNum), int32(sps.MaxFrameNum()))
		}

		if err := d.startPicture(sps, h, idr, nal.RefIDC); err != nil {
			return err
		}

		if d.Accel != nil {
			if err := d.accelBegin(pps); err != nil {
				d.curFrame.release()
				d.cur, d.curFrame = nil, nil

				return err
			}
		}
	}

	if d.cur == nil {
		return errInvalidf("slice before the first picture")
	}

	d.selectPlane(int(h.ColorPlaneID))

	if h.SliceType != SliceI {
		maxPicNum := int32(sps.MaxFrameNum())
		currPicNum := int32(h.FrameNum)

		if d.fieldPic {
			maxPicNum *= 2
			currPicNum = 2*currPicNum + 1
		}

		d.buf.updatePicNums(int32(h.FrameNum), int32(sps.MaxFrameNum()), d.fieldPic, d.bottom)

		var err error

		l0, l1 := &d.listScratch[0], &d.listScratch[1]

		if h.SliceType == SliceB {
			*l0, *l1 = d.buf.buildListB(*l0, *l1, d.curPOC, d.fieldPic, d.bottom)
		} else {
			*l0 = d.buf.buildListP(*l0, d.fieldPic, d.bottom)
			*l1 = (*l1)[:0]
		}

		*l0, err = d.buf.modifyList(*l0, h.RefPicListModL0,
			int(h.NumRefIdxL0ActiveMinus1)+1, currPicNum, maxPicNum, d.fieldPic, d.bottom)
		if err != nil {
			return err
		}

		d.planeList(*l0)

		if h.SliceType == SliceB {
			*l1, err = d.buf.modifyList(*l1, h.RefPicListModL1,
				int(h.NumRefIdxL1ActiveMinus1)+1, currPicNum, maxPicNum, d.fieldPic, d.bottom)
			if err != nil {
				return err
			}

			d.planeList(*l1)

			if len(*l1) == 0 || (*l1)[0].pic == nil {
				return errInvalidf("B slice with no backward reference")
			}

			d.setColocated((*l1)[0])
		}

		if len(*l0) == 0 {
			return errInvalidf("inter slice with no reference pictures")
		}
	} else {
		d.listScratch[0] = d.listScratch[0][:0]
		d.listScratch[1] = d.listScratch[1][:0]
	}

	if d.Accel != nil {
		return d.accelSlice(nal, h, pps)
	}

	if len(d.slices) >= 1<<16-1 {
		return errUnsupportedf("more than %d slices in a picture", 1<<16-1)
	}

	d.sliceID = uint16(len(d.slices)) + 1
	d.slices = append(d.slices, sliceParams{
		disableIDC:  h.DisableDeblockingFilterIDC,
		alphaOffset: h.SliceAlphaC0OffsetDiv2 * 2,
		betaOffset:  h.SliceBetaOffsetDiv2 * 2,
		chromaOff:   [2]int32{pps.ChromaQpIndexOffset, pps.SecondChromaQpIndexOffset},
	})

	d.savePlane()
	d.queueSlice(nal, h, sps, pps)

	if d.deferSlices {
		return nil
	}

	return d.runSlices()
}

func (d *Decoder) queueSlice(nal NALUnit, h *SliceHeader, sps *SPS, pps *PPS) {
	n := len(d.jobs)

	if n < cap(d.jobs) {
		d.jobs = d.jobs[:n+1]
	} else {
		d.jobs = append(d.jobs, sliceJob{})
	}

	j := &d.jobs[n]

	list, list1, buf := j.list[:0], j.list1[:0], j.buf[:0]

	*j = sliceJob{
		nalType:  nal.Type,
		refIDC:   nal.RefIDC,
		data:     nal.RBSP,
		buf:      buf,
		h:        *h,
		sps:      sps,
		pps:      pps,
		plane:    d.plane,
		sliceID:  d.sliceID,
		col:      d.col,
		colShort: d.colShort,
		list:     append(list, d.listScratch[0]...),
		list1:    append(list1, d.listScratch[1]...),
	}

	if d.deferSlices {
		j.buf = append(j.buf, nal.RBSP...)
		j.data = j.buf
	}
}

func (d *Decoder) runSlices() error {
	var first error

	for d.ranJobs < len(d.jobs) {
		j := &d.jobs[d.ranJobs]
		d.ranJobs++

		nal := NALUnit{Type: j.nalType, RefIDC: j.refIDC, RBSP: j.data}

		d.applySlice(j)

		var err error

		if j.pps.EntropyCodingMode {
			err = d.decodeSliceDataCABAC(nal, &j.h)
		} else {
			err = d.decodeSliceDataCAVLC(nal, &j.h)
		}

		d.savePlane()

		if err != nil {
			d.zeroStarted()

			if first == nil {
				first = err
			}
		}
	}

	return first
}

func (d *Decoder) applySlice(j *sliceJob) {
	d.selectPlane(j.plane)

	d.sliceID = j.sliceID
	d.mbStarted = -1

	d.doneNext = int32(j.h.FirstMbInSlice)
	if d.mbaff {
		d.doneNext *= 2
	}
	d.list, d.list1 = j.list, j.list1
	d.col, d.colShort = j.col, j.colShort

	d.activeSPS, d.activePPS = j.sps, j.pps
	d.constrainedIntra = j.pps.ConstrainedIntraPred

	if j.h.SliceType == SliceI {
		return
	}

	if j.h.SliceType == SliceB {
		d.direct8x8 = j.sps.Direct8x8Inference
		d.directSpatialMV = j.h.DirectSpatialMvPred
		d.bipredIDC = j.pps.WeightedBipredIDC
		d.weighted = j.pps.WeightedBipredIDC == 1
	} else {
		d.bipredIDC = 0
		d.weighted = j.pps.WeightedPred
	}

	d.weightL0, d.weightL1 = j.h.WeightL0, j.h.WeightL1
	d.lumaDenom, d.chromaDenom = j.h.LumaLog2WeightDenom, j.h.ChromaLog2WeightDenom

	if d.bipredIDC == 2 {
		d.implicit = [3][32][32]int16{}
	}
}

func (d *Decoder) filterRow(addr int32) {
	if d.doneNext == d.prefix {
		d.prefix = max(d.prefix, addr)
	} else {
		for k := d.doneNext; k < addr; k++ {
			d.mbs[k].done = true
		}
	}

	d.doneNext = max(d.doneNext, addr)

	total := d.mbWidth * d.mbHeight
	for d.prefix < total && d.mbs[d.prefix].done {
		d.prefix++
	}

	addr = d.prefix

	if addr < d.nextRow {
		return
	}

	d.nextRow = addr + d.rowStep
	d.decoded = addr

	d.publishDecoded()

	end := addr - d.filterStep - 1

	if end-d.filtered < d.filterStep {
		return
	}

	d.deblockRange(d.slices, d.filtered, end)
	d.filtered = end

	d.publish()
}

func (d *Decoder) publish() {
	if p := d.curFrame.prog; p != nil {
		parity, rows := d.frameRows(d.filtered)

		margin := 3
		if d.mbaff || d.fieldPic {
			margin = 6
		}

		p.publish(parity, max(rows-margin, 0))
	}
}

func (d *Decoder) publishDecoded() {
	if p := d.curFrame.prog; p != nil {
		parity, rows := d.frameRows(d.decoded)
		p.publishDecoded(parity, rows)
	}
}

func (d *Decoder) frameRows(addr int32) (int, int) {
	rows := int(addr/d.rowStep) * 16
	if d.mbaff {
		rows *= 2
	}

	if !d.fieldPic {
		return parFrame, rows
	}

	return d.bottom, 2 * rows
}

func (d *Decoder) filterRest() {
	if d.separate || d.mbPlanes > 1 {
		d.deblockPlanes()

		return
	}

	if end := d.mbWidth * d.mbHeight; end > d.filtered {
		d.deblockRange(d.slices, d.filtered, end)
		d.filtered = end
	}
}

func (d *Decoder) deblockPlanes() {
	if d.separate {
		for i := range d.planeState {
			if len(d.planeState[i].slices) == 0 {
				continue
			}

			d.selectPlane(i)
			d.deblockPicture(d.slices)
		}

		return
	}

	if len(d.slices) == 0 {
		return
	}

	if d.mbPlanes == 1 {
		d.deblockPicture(d.slices)

		return
	}

	cur := d.cur

	for plane := range d.mbPlanes {
		d.plane, d.cur = plane, cur.plane(plane)

		d.deblockPicture(d.slices)
	}

	d.plane, d.cur = 0, cur
}

func (d *Decoder) planeList(l []refPic) {
	if !d.separate {
		return
	}

	for i := range l {
		if l[i].pic != nil {
			l[i].pic = l[i].pic.plane(d.plane)
		}
	}
}

func (d *Decoder) selectPlane(id int) {
	if d.planeState[d.plane].mbs != nil {
		d.planeState[d.plane].prefix = d.prefix
	}

	l := &d.planeState[id]

	d.plane = id
	d.planesSeen |= 1 << id
	d.prefix = l.prefix

	d.mbs, d.mvd = l.mbs, l.mvd
	d.slices, d.sliceID = l.slices, l.sliceID

	d.cur = d.curFrame
	if d.separate {
		d.cur = d.curFrame.plane(id)
	}

	if d.fieldPic {
		d.cur = d.cur.field(d.bottom)
	}

	d.mvs = d.cur.col
}

func (d *Decoder) savePlane() {
	l := &d.planeState[d.plane]

	l.slices, l.sliceID = d.slices, d.sliceID
}

func sliceTypeName(t SliceType) string {
	switch t {
	case SliceP:
		return "P"
	case SliceB:
		return "B"
	case SliceSP:
		return "SP"
	case SliceSI:
		return "SI"
	}

	return "I"
}

func (d *Decoder) useFieldMB(field bool) {
	d.curField = field

	if d.fieldPic || field {
		d.scan4x4, d.scan8x8, d.mbField, d.mvLimit = &zigzag4x4Field, &zigzag8x8Field, 1, 2

		return
	}

	d.scan4x4, d.scan8x8, d.mbField, d.mvLimit = &zigzag4x4, &zigzag8x8, 0, 4
}

func (d *Decoder) sizeBufs() {
	d.takeBufs()

	planes := 1
	if d.separate {
		planes = 3
	}

	n := int(d.mbWidth * d.frameMbHeight)

	for i := range d.planeState[:planes] {
		l := &d.planeState[i]

		if cap(l.mbs) < n {
			l.mbs = make([]mbInfo, n)
			l.mvd = make([]int16, n*64)
		} else {
			l.mbs = l.mbs[:n]
			l.mvd = l.mvd[:n*64]
		}
	}

	if cap(d.mbPos) < n {
		d.mbPos = make([]mbPoint, n)
	} else {
		d.mbPos = d.mbPos[:n]
	}

	w := int(d.mbWidth)
	for i := range d.mbPos {
		d.mbPos[i] = mbPoint{col: int32(i % w), row: int32(i / w)}
	}
}

func (d *Decoder) startPicture(s *SPS, h *SliceHeader, idr bool, refIDC uint8) error {
	if d.Accel == nil {
		d.sizeBufs()
	}

	d.fieldPic = h.FieldPic

	d.bottom = parTop
	if h.BottomField {
		d.bottom = parBot
	}

	d.secondField = d.fieldPic && d.pending != nil && !idr &&
		d.pendingParity != d.bottom && d.pendingNum == int32(h.FrameNum)

	switch {
	case d.secondField:
		d.curFrame = d.pending
		d.pending = nil
	default:
		d.dropPending()
		d.curFrame = d.newPicture(s)

		if d.Accel != nil {
			surface, err := d.Accel.NewSurface(s)
			if err != nil {
				d.curFrame = nil

				return err
			}

			d.curFrame.Surface = surface
		}
	}

	d.mbaff = h.MbaffFrame(s)
	d.curFrame.pairCoded = d.mbaff
	d.useFieldMB(false)

	d.mbHeight = d.frameMbHeight

	if d.fieldPic {
		d.mbHeight /= 2
		d.curFrame.fieldCoded = true
	}

	d.deferSlices = d.workers() > 1 && d.Accel == nil
	d.waiting = d.deferSlices

	if d.deferSlices {
		if cap(d.sem) != d.workers() {
			d.wg.Wait()
			d.sem = make(chan struct{}, d.workers())
		}

		if d.curFrame.prog == nil {
			d.curFrame.prog = newProgress()
			d.curFrame.buildViews()
		}
	}

	d.cur = d.curFrame
	if d.fieldPic {
		d.cur = d.curFrame.field(d.bottom)
	}

	d.planesSeen = 0
	d.jobs, d.ranJobs, d.filtered = d.jobs[:0], 0, 0

	d.rowStep = d.mbWidth
	if d.mbaff {
		d.rowStep *= 2
	}

	d.decoded, d.nextRow = 0, d.rowStep

	d.filterStep = d.rowStep
	if d.noDeblock || d.separate || d.mbPlanes > 1 {
		d.filterStep = d.mbWidth * d.mbHeight
	}

	planes := 1
	if d.separate {
		planes = 3
	}

	for i := range d.planeState[:planes] {
		l := &d.planeState[i]

		l.slices, l.sliceID, l.prefix = l.slices[:0], 0, 0

		clear(l.mbs)
		clear(l.mvd)
	}

	d.prefix = 0
	d.mbStarted = -1

	d.selectPlane(0)

	top, bot := d.buf.poc(s, h, idr, refIDC)
	d.pocTop, d.pocBot = top, bot

	switch {
	case !d.fieldPic:
		d.curPOC = min(top, bot)
	case d.bottom == parBot:
		d.curPOC = bot
	default:
		d.curPOC = top
	}

	d.cur.POC = int(d.curPOC)

	if d.secondField {
		d.curFrame.POC = min(d.curFrame.POC, int(d.curPOC))
	} else {
		d.curFrame.POC = int(d.curPOC)
	}

	if !d.fieldPic || d.bottom == parTop {
		d.curFrame.pocs[0] = int(top)
	}

	if !d.fieldPic || d.bottom == parBot {
		d.curFrame.pocs[1] = int(bot)
	}

	d.curRef = refIDC != 0
	d.curHeader = *h

	return nil
}

func (d *Decoder) dropPending() {
	if d.pending == nil {
		return
	}

	if d.Accel == nil {
		d.pending.zeroField(1 - d.pendingParity)
	}

	if p := d.pending.prog; p != nil {
		p.publishDecoded(1-d.pendingParity, progressDone)
		p.publish(1-d.pendingParity, progressDone)
	}

	d.reorder = append(d.reorder, d.pending)
	d.pending = nil

	for len(d.reorder) > d.holdBack() {
		d.bump()
	}
}

func (d *Decoder) finishPicture() error {
	if d.cur == nil {
		return nil
	}

	var err error

	if d.Accel != nil {
		err = d.Accel.End()
	} else {
		err = d.dispatch()
	}

	pic := d.cur
	d.cur = nil

	h := &d.curHeader
	s := d.activeSPS

	mmco5 := false

	if h.AdaptiveRefPicMarking {
		for _, m := range h.MMCO {
			if m.op == 5 {
				mmco5 = true

				break
			}
		}
	}

	frame := d.curFrame
	d.curFrame = nil

	if mmco5 {
		pic.POC = 0
		frame.POC = 0
		d.curPOC = 0
		d.pocTop, d.pocBot = 0, 0
		frame.pocs = [2]int{}
	}

	fieldPic, bottom := d.fieldPic, d.bottom

	frameNum := int32(h.FrameNum)
	if mmco5 {
		frameNum = 0
	}

	currPicNum := frameNum
	if fieldPic {
		currPicNum = 2*frameNum + 1
	}

	d.buf.updatePicNums(frameNum, int32(s.MaxFrameNum()), fieldPic, bottom)

	if d.curRef {
		d.markCurrent(h, frame, frameNum, currPicNum, fieldPic, bottom)
		d.buf.prevRefFrameNum = frameNum
	}

	if mmco5 {
		d.buf.prevPocMsb, d.buf.prevPocLsb = 0, 0
		d.buf.prevFrameNumOffset, d.buf.prevFrameNum = 0, 0
		d.buf.prevRefFrameNum = 0

		d.drain()
	}

	if fieldPic && !d.secondField {
		d.pending = frame
		d.pendingParity = bottom
		d.pendingNum = frameNum

		return err
	}

	d.reorder = append(d.reorder, frame)

	for len(d.reorder) > d.holdBack() {
		d.bump()
	}

	return err
}

func (d *Decoder) markCurrent(h *SliceHeader, frame *Picture,
	frameNum, currPicNum int32, fieldPic bool, bottom int,
) {
	var (
		cur   *dpbEntry
		local dpbEntry
		held  bool
	)

	if d.secondField {
		cur = d.buf.find(frame)
	}

	if cur == nil {
		d.buf.nextID++

		local = dpbEntry{
			pic:          frame,
			id:           d.buf.nextID,
			frameNum:     frameNum,
			frameNumWrap: frameNum,
			paired:       !fieldPic || d.secondField,
		}
		cur = &local
	} else {
		held = true
		cur.paired = true
	}

	switch {
	case h.AdaptiveRefPicMarking:
		d.buf.markMMCO(h.MMCO, currPicNum, fieldPic, bottom, cur, bottom)
	case held && cur.field[1-bottom].status == refShortTerm:
	default:
		d.buf.slidingWindow()
	}

	if cur.field[bottom].status != refLongTerm {
		status := refShortTerm

		if h.LongTermReference {
			status = refLongTerm
			cur.longIdx = 0
		}

		cur.mark(status, fieldPic, bottom)
	}

	if fieldPic {
		cur.field[bottom].poc = d.curPOC
	} else {
		cur.field[parTop].poc = d.pocTop
		cur.field[parBot].poc = d.pocBot
	}

	if !held {
		if !cur.marked() {
			return
		}

		frame.acquire()
		d.buf.entries = append(d.buf.entries, *cur)
	}

	d.buf.trim(cur.id)
	d.buf.sweep()
}

func (d *Decoder) maxReorder() int {
	if s := d.activeSPS; s != nil && s.VUIPresent && s.VUI.bitstreamRestriction {
		return int(min(s.VUI.maxNumReorderFrames, 16))
	}

	return 16
}

func (d *Decoder) holdBack() int {
	return d.maxReorder()
}

func (d *Decoder) bump() {
	if len(d.reorder) == 0 {
		return
	}

	k := 0
	for i := range d.reorder {
		if d.reorder[i].POC < d.reorder[k].POC {
			k = i
		}
	}

	pic := d.reorder[k]
	d.reorder = append(d.reorder[:k], d.reorder[k+1:]...)

	d.ready = append(d.ready, pic)
}

func (d *Decoder) deliver(wait bool) {
	n := 0

	for _, p := range d.ready {
		if !wait && !p.complete() {
			break
		}

		d.awaitPicture(p)
		d.out = append(d.out, p)
		n++
	}

	k := copy(d.ready, d.ready[n:])
	clear(d.ready[k:])
	d.ready = d.ready[:k]
}

func (d *Decoder) drain() {
	for len(d.reorder) > 0 {
		d.bump()
	}
}

func (d *Decoder) fillMissing() {
	total := d.mbWidth * d.mbHeight
	if d.separate || d.prefix >= total {
		return
	}

	for addr := d.prefix; addr < total; addr++ {
		if d.mbs[addr].sliceID != noSlice {
			continue
		}

		field := false

		if d.mbaff {
			if p := addr ^ 1; d.mbs[p].sliceID != noSlice {
				field = d.mbs[p].field
			}

			d.curFrame.colField[addr] = field
		}

		l := d.layoutField(addr, field)
		zeroRect(l.pic, l.x, l.y, 16, 16, d.subWShift, d.subHShift)
		clear(d.mvs[addr*16 : addr*16+16])
	}
}

func (d *Decoder) zeroStarted() {
	addr := d.mbStarted
	if d.separate || addr < 0 || addr >= d.mbWidth*d.mbHeight {
		return
	}

	l := d.layout(addr)
	zeroRect(l.pic, l.x, l.y, 16, 16, d.subWShift, d.subHShift)
	clear(d.mvs[addr*16 : addr*16+16])
}

func (d *Decoder) zeroPart(x, y, w, h int) {
	zeroRect(d.lay.pic, d.lay.x+x, d.lay.y+y, w, h, d.subWShift, d.subHShift)
}
