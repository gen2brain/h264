package avc

import "bytes"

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

	rbsp := make([]byte, 0, len(data))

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
