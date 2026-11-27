package avc

import "encoding/binary"

// Config is an AVC decoder configuration record, ISO/IEC 14496-15 5.3.2.1.
type Config struct {
	Profile, Compatibility, Level uint8

	// LengthSize is the size in bytes of the length before each NAL unit of a sample.
	LengthSize int

	// SPS and PPS are the parameter set NAL units, each with its header byte.
	SPS, PPS [][]byte
}

// ParseConfig parses an avcC record, as MP4 and Matroska carry it.
func ParseConfig(b []byte) (*Config, error) {
	if len(b) < 6 || b[0] != 1 {
		return nil, errInvalidf("bad AVC configuration record")
	}

	c := &Config{Profile: b[1], Compatibility: b[2], Level: b[3], LengthSize: int(b[4]&3) + 1}
	if c.LengthSize == 3 {
		return nil, errInvalidf("bad AVC configuration record")
	}

	b = b[5:]

	sets := func(n int) ([][]byte, bool) {
		var out [][]byte

		for range n {
			if len(b) < 2 {
				return nil, false
			}

			size := int(binary.BigEndian.Uint16(b))
			if len(b) < 2+size {
				return nil, false
			}

			out = append(out, b[2:2+size])
			b = b[2+size:]
		}

		return out, true
	}

	var ok bool

	n := int(b[0] & 31)
	b = b[1:]

	if c.SPS, ok = sets(n); !ok || len(b) == 0 {
		return nil, errInvalidf("bad AVC configuration record")
	}

	n = int(b[0])
	b = b[1:]

	if c.PPS, ok = sets(n); !ok {
		return nil, errInvalidf("bad AVC configuration record")
	}

	return c, nil
}
