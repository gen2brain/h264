package avc

import (
	"bytes"
	"errors"
	"io"
	"math/rand/v2"
	"os"
	"slices"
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

type chunkReader struct {
	data []byte
	rng  *rand.Rand
	max  int
}

func (c *chunkReader) Read(p []byte) (int, error) {
	if len(c.data) == 0 {
		return 0, io.EOF
	}

	n := min(len(p), len(c.data), 1+c.rng.IntN(c.max))
	copy(p, c.data[:n])
	c.data = c.data[n:]

	return n, nil
}

func readAllNALs(t testing.TB, r *NALReader) []NALUnit {
	var out []NALUnit

	for {
		nal, err := r.Next()
		if err == io.EOF {
			return out
		}

		if err != nil {
			t.Fatalf("NAL %d: %v", len(out), err)
		}

		nal.RBSP = append([]byte(nil), nal.RBSP...)
		out = append(out, nal)
	}
}

func sameNALs(a, b []NALUnit) bool {
	if len(a) != len(b) {
		return false
	}

	for i := range a {
		if a[i].Type != b[i].Type || a[i].RefIDC != b[i].RefIDC || !bytes.Equal(a[i].RBSP, b[i].RBSP) {
			return false
		}
	}

	return true
}

func TestNALReaderMatchesSplit(t *testing.T) {
	rng := rand.New(rand.NewPCG(41, 42))

	var streams [][]byte

	for _, path := range seedStreams(t) {
		data, err := os.ReadFile(path)
		if err != nil {
			t.Fatal(err)
		}

		streams = append(streams, data)
	}

	streams = append(streams,
		nil, []byte{0, 0}, []byte{0, 0, 1}, []byte{0, 0, 0, 1, 0x67}, []byte{1, 2, 3, 0, 0, 1, 0x65, 0, 0, 3, 1, 0, 0},
		[]byte{0, 0, 1, 0x80, 1, 0, 0, 1, 0x41, 0, 0, 0, 0, 1, 0x41, 7, 0, 0, 1})

	for range 200 {
		b := make([]byte, rng.IntN(400))
		for i := range b {
			b[i] = []byte{0, 0, 0, 1, 3, byte(rng.UintN(256))}[rng.IntN(6)]
		}

		streams = append(streams, b)
	}

	for i, data := range streams {
		want := SplitAnnexB(data)

		for _, chunk := range []int{1, 2, 3, 7, 64, 1 << 20} {
			r := NewNALReader(&chunkReader{data: data, rng: rng, max: chunk})

			if got := readAllNALs(t, r); !sameNALs(got, want) {
				t.Fatalf("stream %d, reads of up to %d bytes: %d units, want %d, or different contents", i, chunk, len(got), len(want))
			}
		}
	}
}

func TestNALReaderLimit(t *testing.T) {
	big := append([]byte{0, 0, 1, 0x65}, bytes.Repeat([]byte{0x55}, 5000)...)
	data := slices.Concat([]byte{0, 0, 1, 0x67, 1, 2}, big, []byte{0, 0, 1, 0x68, 3, 4}, big[:8], []byte{0, 0, 1, 0x06, 9})

	r := NewNALReader(&chunkReader{data: data, rng: rand.New(rand.NewPCG(1, 1)), max: 512})
	r.limit = 1000

	var kinds []NALType

	errs := 0

	for {
		nal, err := r.Next()
		if err == io.EOF {
			break
		}

		if err != nil {
			if !errors.Is(err, ErrInvalid) {
				t.Fatal(err)
			}

			errs++

			continue
		}

		kinds = append(kinds, nal.Type)
	}

	if want := []NALType{NALSPS, NALPPS, NALSliceIDR, NALSEI}; errs != 1 || !slices.Equal(kinds, want) {
		t.Fatalf("%d errors and units %v, want 1 error and %v", errs, kinds, want)
	}

	if cap(r.buf) > 8*1024 {
		t.Fatalf("buffer grew to %d bytes", cap(r.buf))
	}
}

func FuzzNALReader(f *testing.F) {
	for _, path := range seedStreams(f)[:8] {
		data, err := os.ReadFile(path)
		if err != nil {
			f.Fatal(err)
		}

		f.Add(data, uint8(7))
	}

	f.Fuzz(func(t *testing.T, data []byte, chunk uint8) {
		r := NewNALReader(&chunkReader{data: data, rng: rand.New(rand.NewPCG(uint64(chunk), 1)), max: int(chunk) + 1})

		if got, want := readAllNALs(t, r), SplitAnnexB(data); !sameNALs(got, want) {
			t.Fatalf("%d units, want %d, or different contents", len(got), len(want))
		}
	})
}

func TestNALReaderDecodes(t *testing.T) {
	rng := rand.New(rand.NewPCG(43, 44))

	for _, path := range seedStreams(t) {
		data, err := os.ReadFile(path)
		if err != nil {
			t.Fatal(err)
		}

		want := decodePastErrors(SplitAnnexB(data), 1, false)

		for _, threads := range []int{1, 4} {
			r := NewNALReader(&chunkReader{data: data, rng: rng, max: 97})
			d := Decoder{Threads: threads}

			var got []byte

			for {
				nal, err := r.Next()
				if err == io.EOF {
					break
				}

				if err != nil {
					t.Fatal(err)
				}

				pics, _ := d.DecodeNAL(nal)
				for _, p := range pics {
					got = append(got, planarAs(p, "")...)
				}
			}

			for _, p := range d.Flush() {
				got = append(got, planarAs(p, "")...)
			}

			if !bytes.Equal(got, want) {
				t.Fatalf("%s, %d threads: decoding from the reader differs at byte %d", path, threads, firstDiff(got, want))
			}
		}
	}
}
