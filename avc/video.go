package avc

import (
	"bytes"
	"io"
	"slices"
	"time"
)

// Samples is a track of AVC samples, length-prefixed with an avcC configuration or Annex B without one.
type Samples interface {
	Len() int
	SampleTime(i int) (pts time.Duration, key bool)
	SampleData(i int, buf []byte) (data, config []byte, err error)
}

// Video decodes a track of samples into pictures in display order.
type Video struct {
	// Decoder decodes the samples. Set its options before the first Next.
	Decoder Decoder

	src    Samples
	next   int
	buf    []byte
	config []byte
	length int
	pts    []time.Duration
	out    []*Picture
	done   bool
	err    error

	sps map[uint32]*SPS
	pps map[uint32]*PPS

	pending  bool
	bottom   bool
	frameNum uint32
	planes   uint8

	seeking bool
	from    time.Duration
}

// NewVideo prepares s for decoding; it fails unless the first sample with data has an AVC configuration or is Annex B.
func NewVideo(s Samples) (*Video, error) {
	if s.Len() == 0 {
		return nil, errUnsupportedf("not an AVC track")
	}

	var (
		data, config []byte
		err          error
	)

	for i := 0; i < s.Len() && len(data) == 0; i++ {
		if data, config, err = s.SampleData(i, nil); err != nil {
			return nil, err
		}
	}

	if _, err := ParseConfig(config); err != nil && !annexB(config) && !annexB(data) {
		return nil, errUnsupportedf("not an AVC track")
	}

	return &Video{src: s, sps: map[uint32]*SPS{}, pps: map[uint32]*PPS{}}, nil
}

// Seek makes Next continue with the first picture at or after t.
func (v *Video) Seek(t time.Duration) error {
	n := v.src.Len()
	key, first := -1, -1

	for i := range n {
		at, isKey := v.src.SampleTime(i)
		if !isKey {
			continue
		}

		if first < 0 {
			first = i
		}

		if at <= t {
			key = i
		}
	}

	if key < 0 {
		key = max(first, 0)
	}

	for _, p := range v.out {
		p.Release()
	}

	v.Decoder.Reset()

	v.next = key
	v.config = nil
	v.out = v.out[:0]
	v.pts = v.pts[:0]
	v.done = false
	v.err = nil
	v.pending, v.bottom, v.frameNum, v.planes = false, false, 0, 0
	v.from = t
	v.seeking = true

	return nil
}

// Next is the next picture and its presentation time; io.EOF after the last.
func (v *Video) Next() (*Picture, time.Duration, error) {
	for {
		p, at, err := v.take()
		if err != nil || !v.seeking || at >= v.from {
			v.seeking = false

			return p, at, err
		}

		p.Release()
	}
}

func (v *Video) take() (*Picture, time.Duration, error) {
	if v.err != nil {
		return nil, 0, v.err
	}

	for len(v.out) == 0 {
		if v.done {
			return nil, 0, io.EOF
		}

		if v.next == v.src.Len() {
			v.out = v.Decoder.Flush()
			v.done = true

			continue
		}

		v.next++

		if err := v.feed(v.next - 1); err != nil {
			v.err = err

			return nil, 0, err
		}
	}

	if len(v.pts) == 0 {
		v.err = errInvalidf("a picture that no sample starts")

		return nil, 0, v.err
	}

	p := v.out[0]
	v.out = v.out[1:]

	pts := v.pts[0]
	v.pts = v.pts[1:]

	return p, pts, nil
}

func (v *Video) feed(i int) error {
	data, config, err := v.src.SampleData(i, v.buf)
	if err != nil {
		return err
	}

	v.buf = data

	if len(data) == 0 {
		return nil
	}

	if v.config == nil || !bytes.Equal(config, v.config) {
		var sets []NALUnit

		if c, err := ParseConfig(config); err == nil {
			for _, set := range slices.Concat(c.SPS, c.PPS) {
				if nal, ok := ParseNAL(set); ok {
					sets = append(sets, nal)
				}
			}

			v.length = c.LengthSize
		} else if annexB(config) {
			sets = SplitAnnexB(config)
			v.length = 0
		} else if annexB(data) {
			v.length = 0
		} else {
			return errUnsupportedf("sample %d has no AVC configuration", i)
		}

		for _, nal := range sets {
			if err := v.decode(nal); err != nil {
				return err
			}
		}

		v.config = append(v.config[:0], config...)
	}

	started := false

	if v.length == 0 {
		for _, nal := range SplitAnnexB(data) {
			if nal.Type.IsVCL() && v.startsPicture(nal) {
				started = true
			}

			if err := v.decode(nal); err != nil {
				return err
			}
		}
	}

	for b := data; v.length > 0 && len(b) > 0; {
		if len(b) < v.length {
			return errInvalidf("sample %d ends inside a NAL unit length", i)
		}

		var n uint64
		for _, c := range b[:v.length] {
			n = n<<8 | uint64(c)
		}

		b = b[v.length:]
		if n > uint64(len(b)) {
			return errInvalidf("sample %d has a NAL unit of %d bytes in %d", i, n, len(b))
		}

		nal, ok := ParseNAL(b[:n])
		b = b[n:]

		if !ok {
			continue
		}

		if nal.Type.IsVCL() && v.startsPicture(nal) {
			started = true
		}

		if err := v.decode(nal); err != nil {
			return err
		}
	}

	if started {
		pts, _ := v.src.SampleTime(i)
		k, _ := slices.BinarySearch(v.pts, pts)
		v.pts = slices.Insert(v.pts, k, pts)
	}

	return nil
}

func annexB(b []byte) bool {
	return bytes.HasPrefix(b, []byte{0, 0, 1}) || bytes.HasPrefix(b, []byte{0, 0, 0, 1})
}

func (v *Video) decode(nal NALUnit) error {
	switch nal.Type {
	case NALSPS:
		if s, err := ParseSPS(nal.RBSP); err == nil {
			v.sps[s.ID] = s
		}
	case NALPPS:
		if sps := v.sps[peekUE(nal.RBSP, 1)]; sps != nil {
			if p, err := ParsePPS(nal.RBSP, sps); err == nil {
				v.pps[p.ID] = p
			}
		}
	}

	pics, err := v.Decoder.DecodeNAL(nal)
	v.out = append(v.out, pics...)

	return err
}

func (v *Video) startsPicture(nal NALUnit) bool {
	if peekUE(nal.RBSP, 0) != 0 {
		return false
	}

	pps := v.pps[peekUE(nal.RBSP, 2)]
	if pps == nil {
		return true
	}

	sps := v.sps[pps.SPSID]
	if sps == nil {
		return true
	}

	h, err := ParseSliceHeader(nal.RBSP, nal, sps, pps)
	if err != nil {
		return true
	}

	if h.RedundantPicCnt > 0 {
		return false
	}

	if sps.SeparateColorPlane && h.ColorPlaneID < 3 {
		plane := uint8(1) << h.ColorPlaneID

		if v.planes != 0 && v.planes&plane == 0 {
			v.planes |= plane

			return false
		}

		v.planes = plane
	}

	idr := nal.Type == NALSliceIDR

	if h.FieldPic && v.pending && !idr && v.bottom != h.BottomField && v.frameNum == h.FrameNum {
		v.pending = false

		return false
	}

	v.pending = h.FieldPic
	v.bottom = h.BottomField
	v.frameNum = h.FrameNum

	return true
}

func peekUE(b []byte, skip int) uint32 {
	pos := 0

	read := func() uint32 {
		zeros := 0

		for pos < len(b)*8 && b[pos/8]>>(7-pos%8)&1 == 0 {
			zeros++
			pos++
		}

		pos++

		if zeros > 31 {
			return 0
		}

		var v uint32

		for range zeros {
			if pos < len(b)*8 {
				v = v<<1 | uint32(b[pos/8]>>(7-pos%8)&1)
			} else {
				v <<= 1
			}

			pos++
		}

		return v + (1 << zeros) - 1
	}

	for range skip {
		read()
	}

	return read()
}
