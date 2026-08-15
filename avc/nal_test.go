package avc

import (
	"bytes"
	"testing"
)

func TestParseNAL(t *testing.T) {
	nal, ok := ParseNAL([]byte{0x67, 0x42, 0x00})
	if !ok {
		t.Fatal("ParseNAL failed")
	}

	if nal.Type != NALSPS {
		t.Errorf("Type = %d, want %d", nal.Type, NALSPS)
	}

	if nal.RefIDC != 3 {
		t.Errorf("RefIDC = %d, want 3", nal.RefIDC)
	}

	if !bytes.Equal(nal.RBSP, []byte{0x42, 0x00}) {
		t.Errorf("RBSP = %x", nal.RBSP)
	}

	if _, ok := ParseNAL([]byte{0xE7}); ok {
		t.Error("forbidden_zero_bit accepted")
	}

	if _, ok := ParseNAL(nil); ok {
		t.Error("empty unit accepted")
	}
}

func TestUnescape(t *testing.T) {
	tests := []struct {
		in, want []byte
	}{
		{[]byte{0x01, 0x02, 0x03, 0x04}, []byte{0x01, 0x02, 0x03, 0x04}},
		{[]byte{0x00, 0x00, 0x03, 0x01}, []byte{0x00, 0x00, 0x01}},
		{[]byte{0x00, 0x00, 0x03, 0x00, 0x00, 0x03, 0x02}, []byte{0x00, 0x00, 0x00, 0x00, 0x02}},
		{[]byte{0x00, 0x00, 0x03}, []byte{0x00, 0x00}},
		{[]byte{0x00, 0x00, 0x03, 0x03}, []byte{0x00, 0x00, 0x03}},
	}

	for _, tt := range tests {
		if got := unescape(tt.in); !bytes.Equal(got, tt.want) {
			t.Errorf("unescape(%x) = %x, want %x", tt.in, got, tt.want)
		}
	}
}

func TestUnescapeAliasesWhenClean(t *testing.T) {
	in := []byte{0x01, 0x02, 0x04}

	if got := unescape(in); &got[0] != &in[0] {
		t.Error("a payload with no emulation prevention was copied")
	}
}

func TestSplitAnnexB(t *testing.T) {
	data := []byte{
		0x00, 0x00, 0x00, 0x01, 0x67, 0xAA,
		0x00, 0x00, 0x01, 0x68, 0xBB, 0xCC,
		0x00, 0x00, 0x00, 0x01, 0x65, 0xDD,
	}

	nals := SplitAnnexB(data)
	if len(nals) != 3 {
		t.Fatalf("got %d units, want 3", len(nals))
	}

	want := []struct {
		typ  NALType
		rbsp []byte
	}{
		{NALSPS, []byte{0xAA}},
		{NALPPS, []byte{0xBB, 0xCC}},
		{NALSliceIDR, []byte{0xDD}},
	}

	for i, w := range want {
		if nals[i].Type != w.typ {
			t.Errorf("unit %d type = %d, want %d", i, nals[i].Type, w.typ)
		}

		if !bytes.Equal(nals[i].RBSP, w.rbsp) {
			t.Errorf("unit %d rbsp = %x, want %x", i, nals[i].RBSP, w.rbsp)
		}
	}
}

func TestSplitAnnexBTrailingZeros(t *testing.T) {
	data := []byte{
		0x00, 0x00, 0x01, 0x67, 0xAA, 0x00, 0x00,
		0x00, 0x00, 0x01, 0x68, 0xBB,
	}

	nals := SplitAnnexB(data)
	if len(nals) != 2 {
		t.Fatalf("got %d units, want 2", len(nals))
	}

	if !bytes.Equal(nals[0].RBSP, []byte{0xAA}) {
		t.Errorf("rbsp = %x, want aa", nals[0].RBSP)
	}
}

func TestSplitAnnexBNoStartCode(t *testing.T) {
	if n := SplitAnnexB([]byte{0x67, 0x42, 0x00}); len(n) != 0 {
		t.Errorf("got %d units from a stream with no start code", len(n))
	}
}

func TestSplitAVCC(t *testing.T) {
	data := []byte{
		0x00, 0x00, 0x00, 0x02, 0x67, 0xAA,
		0x00, 0x00, 0x00, 0x03, 0x68, 0xBB, 0xCC,
	}

	nals := SplitAVCC(data, 4)
	if len(nals) != 2 {
		t.Fatalf("got %d units, want 2", len(nals))
	}

	if nals[0].Type != NALSPS || nals[1].Type != NALPPS {
		t.Errorf("types = %d %d", nals[0].Type, nals[1].Type)
	}

	if !bytes.Equal(nals[1].RBSP, []byte{0xBB, 0xCC}) {
		t.Errorf("rbsp = %x", nals[1].RBSP)
	}
}

func TestSplitAVCCTruncated(t *testing.T) {
	data := []byte{0x00, 0x00, 0x00, 0x08, 0x67, 0xAA}

	if n := SplitAVCC(data, 4); len(n) != 0 {
		t.Errorf("got %d units from a truncated stream", len(n))
	}

	if n := SplitAVCC(data, 0); len(n) != 0 {
		t.Errorf("got %d units with lengthSize 0", len(n))
	}

	if n := SplitAVCC(data, 5); len(n) != 0 {
		t.Errorf("got %d units with lengthSize 5", len(n))
	}
}

func TestNALTypeIsVCL(t *testing.T) {
	for _, typ := range []NALType{NALSlice, NALSliceDataA, NALSliceDataC, NALSliceIDR} {
		if !typ.IsVCL() {
			t.Errorf("%d is not VCL", typ)
		}
	}

	for _, typ := range []NALType{NALUnspecified, NALSEI, NALSPS, NALPPS, NALAUD, NALSliceExt} {
		if typ.IsVCL() {
			t.Errorf("%d is VCL", typ)
		}
	}
}
