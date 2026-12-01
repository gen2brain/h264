package avc

import (
	"bytes"
	"io"
)

// NALType is the nal_unit_type field of a NAL unit header, Table 7-1.
type NALType uint8

const (
	NALUnspecified NALType = iota
	NALSlice
	NALSliceDataA
	NALSliceDataB
	NALSliceDataC
	NALSliceIDR
	NALSEI
	NALSPS
	NALPPS
	NALAUD
	NALEOSeq
	NALEOStream
	NALFiller
	NALSPSExt
	NALPrefix
	NALSubsetSPS
	NALDepthParams
)

const (
	NALAuxSlice NALType = iota + 19
	NALSliceExt
	NALSliceExtDepth
)

// IsVCL reports whether the unit carries coded slice data.
func (t NALType) IsVCL() bool {
	return t >= NALSlice && t <= NALSliceIDR
}

// NALUnit is one parsed NAL unit.
type NALUnit struct {
	Type   NALType
	RefIDC uint8
	RBSP   []byte

	// Raw is the unit as it was in the stream, with its header byte.
	Raw []byte
}

// ParseNAL parses a single NAL unit with a one-byte header and no framing.
func ParseNAL(data []byte) (NALUnit, bool) {
	if len(data) < 1 || data[0]&0x80 != 0 {
		return NALUnit{}, false
	}

	return NALUnit{
		Type:   NALType(data[0] & 0x1f),
		RefIDC: data[0] >> 5 & 0x03,
		RBSP:   unescape(data[1:]),
		Raw:    data,
	}, true
}

// SplitAnnexB splits a start-code delimited byte stream into NAL units.
func SplitAnnexB(data []byte) []NALUnit {
	var nals []NALUnit

	i, _, ok := startCode(data, 0)
	if !ok {
		return nals
	}

	for i < len(data) {
		next, scStart, found := startCode(data, i)

		end := len(data)
		if found {
			end = scStart
			for end > i && data[end-1] == 0 {
				end--
			}
		}

		if nal, ok := ParseNAL(data[i:end]); ok {
			nals = append(nals, nal)
		}

		if !found {
			break
		}

		i = next
	}

	return nals
}

// SplitAVCC splits length-prefixed NAL units, as framed inside avcC.
func SplitAVCC(data []byte, lengthSize int) []NALUnit {
	var nals []NALUnit

	if lengthSize < 1 || lengthSize > 4 {
		return nals
	}

	for i := 0; i+lengthSize <= len(data); {
		n := 0
		for j := range lengthSize {
			n = n<<8 | int(data[i+j])
		}

		i += lengthSize
		if n == 0 || i+n > len(data) {
			break
		}

		if nal, ok := ParseNAL(data[i : i+n]); ok {
			nals = append(nals, nal)
		}

		i += n
	}

	return nals
}

func startCode(data []byte, off int) (next, start int, ok bool) {
	for i := off; i+2 < len(data); i++ {
		if data[i] != 0 || data[i+1] != 0 {
			continue
		}

		if data[i+2] == 1 {
			return i + 3, i, true
		}

		if i+3 < len(data) && data[i+2] == 0 && data[i+3] == 1 {
			return i + 4, i, true
		}
	}

	return 0, 0, false
}

func unescape(data []byte) []byte {
	if !bytes.Contains(data, []byte{0, 0, 3}) {
		return data
	}

	return unescapeTo(make([]byte, 0, len(data)), data)
}

func unescapeTo(rbsp, data []byte) []byte {
	rbsp = rbsp[:0]

	for i := 0; i < len(data); {
		if i+2 < len(data) && data[i] == 0 && data[i+1] == 0 && data[i+2] == 3 {
			rbsp = append(rbsp, 0, 0)
			i += 3

			continue
		}

		rbsp = append(rbsp, data[i])
		i++
	}

	return rbsp
}

const maxNALSize = 1 << 26

// NALReader reads NAL units from an Annex B byte stream.
type NALReader struct {
	r     io.Reader
	buf   []byte
	start int
	scan  int
	found bool
	err   error
	rbsp  []byte
	limit int
}

// NewNALReader reads from r, holding about one NAL unit in memory.
func NewNALReader(r io.Reader) *NALReader {
	return &NALReader{r: r, limit: maxNALSize}
}

func (r *NALReader) fill() bool {
	if r.err != nil {
		return false
	}

	if r.start > 0 && r.start >= len(r.buf)/2 {
		n := copy(r.buf, r.buf[r.start:])
		r.buf = r.buf[:n]
		r.scan -= r.start
		r.start = 0
	}

	if len(r.buf) == cap(r.buf) {
		r.buf = append(r.buf, make([]byte, max(4096, len(r.buf)))...)[:len(r.buf)]
	}

	n, err := r.r.Read(r.buf[len(r.buf):cap(r.buf)])
	r.buf = r.buf[:len(r.buf)+n]

	if err != nil {
		r.err = err
	}

	return n > 0 || err == nil
}

// Next is the next NAL unit, valid until the next call; io.EOF after the last.
func (r *NALReader) Next() (NALUnit, error) {
	for !r.found {
		next, _, ok := startCode(r.buf, r.scan)
		if ok {
			r.start, r.scan, r.found = next, next, true

			break
		}

		r.scan = max(len(r.buf)-2, 0)
		r.start = r.scan

		if !r.fill() {
			return NALUnit{}, r.final()
		}
	}

	for {
		next, sc, ok := startCode(r.buf, r.scan)

		if !ok && len(r.buf)-r.start > r.limit {
			r.found = false
			r.scan = max(len(r.buf)-2, r.start)

			return NALUnit{}, errInvalidf("NAL unit of more than %d bytes", r.limit)
		}

		if !ok {
			r.scan = max(len(r.buf)-2, r.start)

			if r.fill() {
				continue
			}
		}

		end := len(r.buf)
		if ok {
			end = sc
			for end > r.start && r.buf[end-1] == 0 {
				end--
			}
		}

		data := r.buf[r.start:end]

		if ok {
			r.start, r.scan = next, next
		} else {
			r.start, r.scan, r.found = len(r.buf), len(r.buf), false
		}

		if len(data) == 0 || data[0]&0x80 != 0 {
			if !ok {
				return NALUnit{}, r.final()
			}

			continue
		}

		rbsp := data[1:]
		if bytes.Contains(rbsp, []byte{0, 0, 3}) {
			r.rbsp = unescapeTo(r.rbsp, rbsp)
			rbsp = r.rbsp
		}

		return NALUnit{Type: NALType(data[0] & 0x1f), RefIDC: data[0] >> 5 & 0x03, RBSP: rbsp, Raw: data}, nil
	}
}

func (r *NALReader) final() error {
	if r.err == io.EOF || r.err == nil {
		return io.EOF
	}

	return r.err
}
