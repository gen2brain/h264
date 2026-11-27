package mp4

import (
	"io"
	"slices"
	"time"

	"github.com/gen2brain/h264/avc"
)

// AVCConfig is an AVC decoder configuration record, ISO/IEC 14496-15 5.3.2.1.
type AVCConfig struct {
	Profile, Compatibility, Level uint8

	// LengthSize is the size in bytes of the length before each NAL unit of a
	// sample.
	LengthSize int

	// SPS and PPS are the parameter set NAL units, each with its header byte.
	SPS, PPS [][]byte
}

func parseAVCC(b []byte) (*AVCConfig, error) {
	r := &reader{b: b}

	if r.u8() != 1 {
		return nil, errInvalidf("avcC version")
	}

	c := &AVCConfig{Profile: r.u8(), Compatibility: r.u8(), Level: r.u8()}
	c.LengthSize = int(r.u8()&3) + 1

	sets := func(n int) [][]byte {
		var out [][]byte

		for range n {
			size := int(r.u16())

			b := r.bytes(size)
			if b == nil {
				return nil
			}

			out = append(out, b)
		}

		return out
	}

	c.SPS = sets(int(r.u8() & 31))
	c.PPS = sets(int(r.u8()))

	if r.err || c.LengthSize == 3 {
		return nil, errInvalidf("bad avcC")
	}

	return c, nil
}

// Video decodes an AVC track into pictures in display order, each with its
// presentation time.
type Video struct {
	// Decoder decodes the samples. Set its options before the first Next.
	Decoder avc.Decoder

	track *Track
	next  int
	entry int
	buf   []byte
	pts   []int64
	out   []*avc.Picture
	done  bool
	err   error

	sps map[uint32]*avc.SPS
	pps map[uint32]*avc.PPS

	pending  bool
	bottom   bool
	frameNum uint32
	planes   uint8

	seeking bool
	from    time.Duration
}

// NewVideo prepares the AVC track t for decoding.
func NewVideo(t *Track) (*Video, error) {
	if t == nil || len(t.Entries) == 0 || t.Entries[0].AVC == nil {
		return nil, errUnsupportedf("not an AVC track")
	}

	return &Video{
		track: t,
		entry: -1,
		sps:   map[uint32]*avc.SPS{},
		pps:   map[uint32]*avc.PPS{},
	}, nil
}

// Seek makes Next continue with the first picture at or after t.
func (v *Video) Seek(t time.Duration) error {
	n := v.track.Len()
	if n == 0 {
		return errInvalidf("track %d has no samples", v.track.ID)
	}

	key, first := -1, -1

	for i := range n {
		s := v.track.Info(i)
		if !s.Key {
			continue
		}

		if first < 0 {
			first = i
		}

		if v.track.Time(s.PTS) <= t {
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
	v.entry = -1
	v.out = v.out[:0]
	v.pts = v.pts[:0]
	v.done = false
	v.err = nil
	v.pending, v.bottom, v.frameNum, v.planes = false, false, 0, 0
	v.from = t
	v.seeking = true

	return nil
}

// Track is the track being decoded.
func (v *Video) Track() *Track {
	return v.track
}

// Next is the next picture in display order and its presentation time. It
// returns io.EOF after the last one; after an error it returns that error.
func (v *Video) Next() (*avc.Picture, time.Duration, error) {
	for {
		p, at, err := v.take()
		if err != nil || !v.seeking || at >= v.from {
			v.seeking = false

			return p, at, err
		}

		p.Release()
	}
}

func (v *Video) take() (*avc.Picture, time.Duration, error) {
	if v.err != nil {
		return nil, 0, v.err
	}

	for len(v.out) == 0 {
		if v.done {
			return nil, 0, io.EOF
		}

		if v.next == v.track.Len() {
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
		v.err = errInvalidf("a picture that no sample of track %d starts", v.track.ID)

		return nil, 0, v.err
	}

	p := v.out[0]
	v.out = v.out[1:]

	pts := v.pts[0]
	v.pts = v.pts[1:]

	return p, v.track.Time(pts), nil
}

func (v *Video) feed(i int) error {
	s, err := v.track.ReadSample(i, v.buf)
	if err != nil {
		return err
	}

	v.buf = s.Data

	e := &v.track.Entries[s.Entry]
	if e.AVC == nil {
		return errUnsupportedf("sample %d is described as %s", i, e.Codec)
	}

	if s.Entry != v.entry {
		for _, set := range slices.Concat(e.AVC.SPS, e.AVC.PPS) {
			if nal, ok := avc.ParseNAL(set); ok {
				if err := v.decode(nal); err != nil {
					return err
				}
			}
		}

		v.entry = s.Entry
	}

	started := false

	for b := s.Data; len(b) > 0; {
		if len(b) < e.AVC.LengthSize {
			return errInvalidf("sample %d ends inside a NAL unit length", i)
		}

		var n uint64
		for _, c := range b[:e.AVC.LengthSize] {
			n = n<<8 | uint64(c)
		}

		b = b[e.AVC.LengthSize:]
		if n > uint64(len(b)) {
			return errInvalidf("sample %d has a NAL unit of %d bytes in %d", i, n, len(b))
		}

		nal, ok := avc.ParseNAL(b[:n])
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
		pts := s.PTS
		k, _ := slices.BinarySearch(v.pts, pts)
		v.pts = slices.Insert(v.pts, k, pts)
	}

	return nil
}

func (v *Video) decode(nal avc.NALUnit) error {
	switch nal.Type {
	case avc.NALSPS:
		if s, err := avc.ParseSPS(nal.RBSP); err == nil {
			v.sps[s.ID] = s
		}
	case avc.NALPPS:
		if sps := v.sps[peekUE(nal.RBSP, 1)]; sps != nil {
			if p, err := avc.ParsePPS(nal.RBSP, sps); err == nil {
				v.pps[p.ID] = p
			}
		}
	}

	pics, err := v.Decoder.DecodeNAL(nal)
	v.out = append(v.out, pics...)

	return err
}

func (v *Video) startsPicture(nal avc.NALUnit) bool {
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

	h, err := avc.ParseSliceHeader(nal.RBSP, nal, sps, pps)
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

	idr := nal.Type == avc.NALSliceIDR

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
