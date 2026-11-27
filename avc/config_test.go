package avc

import (
	"bytes"
	"errors"
	"testing"
)

func TestParseConfig(t *testing.T) {
	sps := []byte{0x67, 0x64, 0x00, 0x1f, 0xac}
	pps := []byte{0x68, 0xee, 0x3c, 0x80}

	record := []byte{1, 0x64, 0x00, 0x1f, 0xff, 0xe1, 0, byte(len(sps))}
	record = append(record, sps...)
	record = append(record, 1, 0, byte(len(pps)))
	record = append(record, pps...)

	c, err := ParseConfig(append(record, 0xfd, 0xf8, 0xf8, 0))
	if err != nil {
		t.Fatal(err)
	}

	if c.Profile != 0x64 || c.Level != 0x1f || c.LengthSize != 4 || len(c.SPS) != 1 || len(c.PPS) != 1 ||
		!bytes.Equal(c.SPS[0], sps) || !bytes.Equal(c.PPS[0], pps) {
		t.Fatalf("parsed %+v", c)
	}

	for n := range len(record) {
		if _, err := ParseConfig(record[:n]); !errors.Is(err, ErrInvalid) {
			t.Errorf("truncated to %d bytes: %v", n, err)
		}
	}

	bad := append([]byte(nil), record...)
	bad[0] = 2

	if _, err := ParseConfig(bad); !errors.Is(err, ErrInvalid) {
		t.Errorf("version 2: %v", err)
	}

	bad[0], bad[4] = 1, 0xfe

	if _, err := ParseConfig(bad); !errors.Is(err, ErrInvalid) {
		t.Errorf("3-byte lengths: %v", err)
	}

	empty, err := ParseConfig([]byte{1, 0x42, 0, 0x1e, 0xfc, 0xe0, 0})
	if err != nil || len(empty.SPS) != 0 || len(empty.PPS) != 0 || empty.LengthSize != 1 {
		t.Errorf("a record without parameter sets: %+v, %v", empty, err)
	}
}
