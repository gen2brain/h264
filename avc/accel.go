package avc

// Accelerator decodes the slice data of pictures in place of the decoder.
type Accelerator interface {
	// NewSurface returns the memory for a picture of the sequence.
	NewSurface(s *SPS) (any, error)
	// FreeSurface takes back a surface nothing needs any more. It may be called from any goroutine.
	FreeSurface(surface any)
	// Begin starts a picture or a field.
	Begin(p *AccelPicture) error
	// Slice adds one slice, whose memory is valid during the call.
	Slice(s *AccelSlice) error
	// End completes the picture or the field. Flush and Reset do not return its error.
	End() error
}

// AccelRef is a reference picture.
type AccelRef struct {
	// Surface is nil for a picture that is missing.
	Surface any
	// FrameIdx is frame_num, or the long term index.
	FrameIdx int
	// POC is the order count of the top and bottom field.
	POC [2]int
	// Used tells which fields are references.
	Used [2]bool
	// Long is set for a long term reference.
	Long bool
	// Field is 0 or 1 for an entry that is the top or bottom field, -1 for a frame.
	Field int
}

// AccelPicture describes a picture or a field to decode.
type AccelPicture struct {
	SPS *SPS
	PPS *PPS

	// SPSData and PPSData are the parameter sets as in the stream.
	SPSData, PPSData []byte

	Surface any

	FrameNum int
	POC      [2]int

	Field, Bottom, Second bool
	MBAFF                 bool
	Reference             bool

	// Scaling4x4 and Scaling8x8 are the scaling lists in zigzag order.
	Scaling4x4 [6][16]uint8
	Scaling8x8 [6][64]uint8

	Refs []AccelRef
}

// AccelWeights are the prediction weights of one list entry.
type AccelWeights struct {
	LumaWeight, LumaOffset     int
	ChromaWeight, ChromaOffset [2]int
}

// AccelSlice is one slice.
type AccelSlice struct {
	Header *SliceHeader

	// Data is the NAL unit as in the stream, and HeaderBits the size of its header without emulation prevention.
	Data       []byte
	HeaderBits int

	List    [2][]AccelRef
	Weights [2][]AccelWeights
}

func accelRef(r refPic) AccelRef {
	a := AccelRef{Field: r.parity, Long: r.status == refLongTerm, FrameIdx: int(r.frameNum)}

	if a.Long {
		a.FrameIdx = int(r.longIdx)
	}

	if r.frame != nil {
		a.Surface = r.frame.Surface
	}

	for i, f := range r.fields {
		a.POC[i] = int(f.poc)
		a.Used[i] = f.status != refUnused
	}

	return a
}

func accelWeights(w []predWeight) []AccelWeights {
	out := make([]AccelWeights, len(w))

	for i, v := range w {
		out[i] = AccelWeights{
			LumaWeight: int(v.lumaWeight), LumaOffset: int(v.lumaOffset),
			ChromaWeight: [2]int{int(v.chromaWeight[0]), int(v.chromaWeight[1])},
			ChromaOffset: [2]int{int(v.chromaOffset[0]), int(v.chromaOffset[1])},
		}
	}

	return out
}

func (d *Decoder) accelBegin(pps *PPS) error {
	p := &AccelPicture{
		SPS: d.activeSPS, PPS: pps, SPSData: d.activeSPS.raw, PPSData: pps.raw, Surface: d.curFrame.Surface,
		FrameNum: int(d.curHeader.FrameNum), POC: [2]int{int(d.pocTop), int(d.pocBot)},
		Field: d.fieldPic, Bottom: d.fieldPic && d.bottom == parBot, Second: d.secondField,
		MBAFF: d.mbaff, Reference: d.curRef,
		Scaling4x4: pps.Scaling.l4, Scaling8x8: pps.Scaling.l8,
	}

	if d.secondField {
		p.POC[1-d.bottom] = d.curFrame.pocs[1-d.bottom]
	}

	for i := range d.buf.entries {
		e := &d.buf.entries[i]
		if !e.marked() {
			continue
		}

		r := refPic{frame: e.pic, frameNum: e.frameNum, longIdx: e.longIdx, parity: parFrame, fields: e.field, status: refShortTerm}
		if e.has(refLongTerm) {
			r.status = refLongTerm
		}

		p.Refs = append(p.Refs, accelRef(r))
	}

	return d.Accel.Begin(p)
}

func (d *Decoder) accelSlice(nal NALUnit, h *SliceHeader, pps *PPS) error {
	if len(nal.Raw) == 0 {
		return errInvalidf("NAL unit without its bytes")
	}

	s := &AccelSlice{
		Header: h, Data: nal.Raw, HeaderBits: h.headerBits,
		Weights: [2][]AccelWeights{accelWeights(h.WeightL0), accelWeights(h.WeightL1)},
	}

	for i, n := range []uint32{h.NumRefIdxL0ActiveMinus1 + 1, h.NumRefIdxL1ActiveMinus1 + 1} {
		l := d.listScratch[i]

		for _, r := range l[:min(len(l), int(n))] {
			s.List[i] = append(s.List[i], accelRef(r))
		}
	}

	return d.Accel.Slice(s)
}
