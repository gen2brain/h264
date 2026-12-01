package avc

import (
	"bytes"
	"crypto/md5"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"math/rand/v2"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"sort"
	"strings"
	"testing"
	"time"
)

func planarYUV(p *Picture) []byte {
	out := make([]byte, 0, p.CropW*p.CropH*3/2)

	if p.Y16 != nil {
		for y := range p.CropH {
			row := p.Y16[(p.CropY+y)*p.StrideY+p.CropX:]
			out = appendPlane16(out, row[:p.CropW])
		}

		if p.WidthC == 0 {
			return out
		}

		sx, sy := p.Width/p.WidthC, p.Height/p.HeightC
		cw, ch := p.CropW/sx, p.CropH/sy
		cx, cy := p.CropX/sx, p.CropY/sy

		for _, plane := range [][]uint16{p.Cb16, p.Cr16} {
			for y := range ch {
				row := plane[(cy+y)*p.StrideC+cx:]
				out = appendPlane16(out, row[:cw])
			}
		}

		return out
	}

	for y := range p.CropH {
		row := p.Y[(p.CropY+y)*p.StrideY+p.CropX:]
		out = append(out, row[:p.CropW]...)
	}

	if p.WidthC == 0 {
		return out
	}

	sx, sy := p.Width/p.WidthC, p.Height/p.HeightC
	cw, ch := p.CropW/sx, p.CropH/sy
	cx, cy := p.CropX/sx, p.CropY/sy

	for _, plane := range [][]uint8{p.Cb, p.Cr} {
		for y := range ch {
			row := plane[(cy+y)*p.StrideC+cx:]
			out = append(out, row[:cw]...)
		}
	}

	return out
}

func appendPlane16(out []byte, plane []uint16) []byte {
	for _, v := range plane {
		out = append(out, byte(v), byte(v>>8))
	}

	return out
}

func TestPlanarYUV16(t *testing.T) {
	p := &Picture{
		Width: 4, Height: 2,
		CropX: 1, CropY: 0, CropW: 2, CropH: 2,
		ChromaFormat: 1,
		BitDepth:     10,
		BitDepthC:    10,
		StrideY:      4,
		StrideC:      2,
		WidthC:       2,
		HeightC:      1,
		Y16:          []uint16{1, 2, 3, 4, 5, 6, 7, 8},
		Cb16:         []uint16{9, 10},
		Cr16:         []uint16{11, 12},
	}

	want := []byte{2, 0, 3, 0, 6, 0, 7, 0, 9, 0, 11, 0}
	if got := planarYUV(p); !bytes.Equal(got, want) {
		t.Fatalf("planarYUV() = %v, want %v", got, want)
	}
}

func rawPixFmt(p *Picture) string {
	name := [4]string{"gray", "yuv420p", "yuv422p", "yuv444p"}[p.ChromaFormat]

	if p.BitDepth > 8 {
		return fmt.Sprintf("%s%dle", name, p.BitDepth)
	}

	return name
}

func planarAs(p *Picture, format string) []byte {
	out := planarYUV(p)

	if strings.HasPrefix(format, "gbrp") && p.WidthC != 0 {
		n := len(out) / 3

		return append(append(append([]byte{}, out[2*n:]...), out[:n]...), out[n:2*n]...)
	}

	if p.WidthC != 0 || format == "" || strings.HasPrefix(format, "gray") {
		return out
	}

	sx, sy := 2, 2

	switch {
	case strings.HasPrefix(format, "yuv422"):
		sy = 1
	case strings.HasPrefix(format, "yuv444"):
		sx, sy = 1, 1
	}

	neutralSample := byte(0x80)
	if p.Y16 != nil {
		neutralSample = byte(1 << (p.BitDepthC - 1))
	}

	neutral := bytes.Repeat([]byte{neutralSample}, (p.CropW/sx)*(p.CropH/sy))
	if p.Y16 != nil {
		neutral = make([]byte, 0, 2*(p.CropW/sx)*(p.CropH/sy))
		for range (p.CropW / sx) * (p.CropH / sy) {
			neutral = append(neutral, neutralSample, byte(1<<(p.BitDepthC-9)))
		}
	}

	return append(out, append(neutral, neutral...)...)
}

func decodeStream(data []byte) ([]byte, error) {
	out, _, err := decodeStreamFmt(data)

	return out, err
}

func decodeStreamFmt(data []byte) ([]byte, string, error) {
	return decodeStreamAs(data, "")
}

func decodeStreamAs(data []byte, format string) ([]byte, string, error) {
	return decodeStreamWith(data, format, 0)
}

func decodeStreamWith(data []byte, format string, threads int) ([]byte, string, error) {
	return decodeNALsWith(SplitAnnexB(data), format, threads)
}

func decodeNALsWith(nals []NALUnit, format string, threads int) ([]byte, string, error) {
	return decodeNALsReleasing(nals, format, threads, false)
}

func decodeNALsReleasing(nals []NALUnit, format string, threads int, release bool) (out []byte, pixFmt string, err error) {
	defer func() {
		if r := recover(); r != nil {
			err = fmt.Errorf("panic: %v", r)
		}
	}()

	d := Decoder{Threads: threads}

	add := func(p *Picture) {
		if pixFmt == "" {
			pixFmt = rawPixFmt(p)
		}

		out = append(out, planarAs(p, format)...)

		if release {
			p.Release()
		}
	}

	for _, nal := range nals {
		pics, err := d.DecodeNAL(nal)
		if err != nil {
			return out, pixFmt, err
		}

		for _, p := range pics {
			add(p)
		}
	}

	for _, p := range d.Flush() {
		add(p)
	}

	return out, pixFmt, nil
}

func ffmpegYUV(t *testing.T, path, pixFmt string, deblock bool) []byte {
	t.Helper()

	args := []string{"-hide_banner", "-loglevel", "error"}
	if !deblock {
		args = append(args, "-skip_loop_filter", "all")
	}

	args = append(args, "-i", path)

	if strings.HasPrefix(pixFmt, "gray") {
		args = append(args, "-vf", "extractplanes=y")
	}

	args = append(args, "-f", "rawvideo")

	if !strings.HasPrefix(pixFmt, "yuv444") {
		args = append(args, "-pix_fmt", pixFmt)
	}

	args = append(args, "-")

	var stdout bytes.Buffer

	cmd := exec.Command("ffmpeg", args...)
	cmd.Stdout = &stdout

	if err := cmd.Run(); err != nil {
		return nil
	}

	return stdout.Bytes()
}

func firstDiff(a, b []byte) int {
	n := min(len(a), len(b))

	for i := range n {
		if a[i] != b[i] {
			return i
		}
	}

	if len(a) != len(b) {
		return n
	}

	return -1
}

func TestDecodeIntraCAVLC(t *testing.T) {
	if _, err := exec.LookPath("ffmpeg"); err != nil {
		t.Skip("ffmpeg not on PATH")
	}

	streams := traceStreams(t)

	var exact, wrong, refused, broken, known int

	var failing []string

	errs := map[string]int{}

	for _, path := range streams {
		data, err := os.ReadFile(path)
		if err != nil {
			continue
		}

		got, pixFmt, err := decodeStreamFmt(data)

		switch {
		case errors.Is(err, ErrUnsupported):
			refused++

			continue
		case err != nil:
			if !strings.HasPrefix(filepath.Base(path), "decode_annex_b_") {
				broken++

				errs[err.Error()]++
				failing = append(failing, filepath.Base(path)+" (error)")
			}

			continue
		}

		if len(got) == 0 {
			refused++

			continue
		}

		want := ffmpegYUV(t, path, pixFmt, true)
		if len(want) == 0 {
			continue
		}

		if len(want) > len(got) {
			want = want[:len(got)]
		}

		switch i := firstDiff(got, want); {
		case i < 0:
			exact++
		case knownWrong[filepath.Base(path)]:
			known++
		default:
			wrong++

			failing = append(failing, fmt.Sprintf("%s (first differs at %d of %d)",
				filepath.Base(path), i, len(got)))
		}
	}

	sort.Strings(failing)

	t.Logf("exact=%d wrong=%d known=%d error=%d refused=%d", exact, wrong, known, broken, refused)

	for k, n := range errs {
		t.Logf("  %3d x %s", n, k)
	}

	for _, f := range failing {
		t.Logf("  not yet: %s", f)
	}

	if wrong > 0 {
		t.Errorf("%d streams decode but do not match", wrong)
	}

	if broken > intraErrorAllowance {
		t.Errorf("%d streams fail to decode, allowance is %d", broken, intraErrorAllowance)
	}

	if exact < intraBaseline {
		t.Errorf("%d streams decode exactly, baseline is %d", exact, intraBaseline)
	}
}

var knownWrong = map[string]bool{
	"CVSE2_Sony_B.jsv":     true,
	"CVSE3_Sony_H.jsv":     true,
	"CVSEFDFT3_Sony_E.jsv": true,
}

const (
	intraBaseline       = 351
	intraErrorAllowance = 0
)

func TestConformance(t *testing.T) {
	if testing.Short() {
		t.Skip("conformance corpus is large")
	}

	root := os.Getenv("CONFORMANCE_DIR")
	if root == "" {
		t.Skip("set CONFORMANCE_DIR")
	}

	for _, s := range conformanceSuites {
		t.Run(s.name, func(t *testing.T) {
			runConformance(t, s, strings.Split(root, ":"))
		})
	}
}

type conformanceSuite struct {
	name     string
	baseline int
}

var conformanceSuites = []conformanceSuite{
	{"JVT-AVC_V1", 130},
	{"JVT-FR-EXT", 69},
	{"JVT-Professional_profiles", 35},
}

type conformanceVector struct {
	Name   string `json:"name"`
	Input  string `json:"input_file"`
	Format string `json:"output_format"`
	Result string `json:"result"`
}

func runConformance(t *testing.T, s conformanceSuite, roots []string) {
	t.Helper()

	vectors, dir := conformanceVectors(t, s, roots)
	if len(vectors) == 0 {
		t.Skipf("no %s corpus in CONFORMANCE_DIR", s.name)
	}

	var exact, wrong, refused, broken, absent int

	var passing, failing []string

	errs := map[string]int{}

	for _, v := range vectors {
		data, err := os.ReadFile(filepath.Join(dir, v.Name, v.Input))
		if err != nil {
			absent++

			continue
		}

		out, _, err := decodeStreamAs(data, v.Format)

		switch {
		case errors.Is(err, ErrUnsupported):
			refused++
			errs[err.Error()]++
			failing = append(failing, v.Name+" (refused)")
		case err != nil:
			broken++

			errs[err.Error()]++
			failing = append(failing, v.Name+" (error)")
		case hex.EncodeToString(hashOf(out)) == v.Result:
			exact++

			passing = append(passing, v.Name)
		default:
			wrong++

			failing = append(failing, v.Name)
		}
	}

	sort.Strings(passing)
	sort.Strings(failing)

	t.Logf("%s: exact=%d wrong=%d error=%d refused=%d absent=%d",
		s.name, exact, wrong, broken, refused, absent)

	for k, n := range errs {
		t.Logf("  %3d x %s", n, k)
	}

	if len(passing) > 0 {
		t.Logf("  exact: %v", passing)
	}

	for _, f := range failing {
		t.Logf("  not yet: %s", f)
	}

	if wrong > 0 {
		t.Errorf("%s: %d vectors decode but do not match", s.name, wrong)
	}

	if exact < s.baseline {
		t.Errorf("%s regressed: %d exact, baseline is %d", s.name, exact, s.baseline)
	}
}

func hashOf(b []byte) []byte {
	h := md5.Sum(b)

	return h[:]
}

func conformanceVectors(t *testing.T, s conformanceSuite, roots []string) ([]conformanceVector, string) {
	t.Helper()

	for _, root := range roots {
		dir := filepath.Join(root, "conformance", s.name)
		if _, err := os.Stat(dir); err != nil {
			dir = filepath.Join(root, s.name)

			if _, err := os.Stat(dir); err != nil {
				continue
			}
		}

		for _, m := range []string{
			filepath.Join(root, "conformance", "h.264", s.name+".json"),
			filepath.Join(root, "fluster", "test_suites", "h.264", s.name+".json"),
			filepath.Join(root, "h.264", s.name+".json"),
		} {
			b, err := os.ReadFile(m)
			if err != nil {
				continue
			}

			var suite struct {
				Vectors []conformanceVector `json:"test_vectors"`
			}

			if err := json.Unmarshal(b, &suite); err != nil {
				t.Fatal(err)
			}

			return suite.Vectors, dir
		}
	}

	return nil, ""
}

func seedStreams(t testing.TB) []string {
	t.Helper()

	files, err := filepath.Glob(filepath.Join("testdata", "*.264"))
	if err != nil {
		t.Fatal(err)
	}

	if len(files) == 0 {
		t.Skip("no testdata streams")
	}

	sort.Strings(files)

	return files
}

func seedDigests(t *testing.T) map[string]string {
	t.Helper()

	b, err := os.ReadFile(filepath.Join("testdata", "streams.md5"))
	if err != nil {
		t.Fatal(err)
	}

	want := map[string]string{}

	for line := range strings.Lines(string(b)) {
		if f := strings.Fields(line); len(f) == 2 {
			want[f[1]] = f[0]
		}
	}

	return want
}

func TestSeedCorpus(t *testing.T) {
	want := seedDigests(t)

	for _, path := range seedStreams(t) {
		name := filepath.Base(path)

		t.Run(name, func(t *testing.T) {
			data, err := os.ReadFile(path)
			if err != nil {
				t.Fatal(err)
			}

			out, err := decodeStream(data)

			if strings.HasPrefix(name, "refuse_") {
				if !errors.Is(err, ErrUnsupported) {
					t.Fatalf("decoded, want ErrUnsupported: %v", err)
				}

				return
			}

			if err != nil {
				t.Fatalf("decode: %v", err)
			}

			if len(out) == 0 {
				t.Fatal("no output")
			}

			sum, ok := want[name]
			if !ok {
				t.Fatalf("no digest in testdata/streams.md5")
			}

			if got := hex.EncodeToString(hashOf(out)); got != sum {
				t.Errorf("md5 %s, want %s", got, sum)
			}
		})
	}
}

func TestUnpairedField(t *testing.T) {
	data, err := os.ReadFile(filepath.Join("testdata", "paff_mbaff_b.264"))
	if err != nil {
		t.Fatal(err)
	}

	var nals []NALUnit

	slices := 0

	for _, n := range SplitAnnexB(data) {
		if n.Type.IsVCL() {
			slices++
			if slices == 5 {
				continue
			}
		}

		nals = append(nals, n)
	}

	serial, _, serr := decodeNALsWith(nals, "", 1)
	if serr != nil {
		t.Fatal(serr)
	}

	done := make(chan []byte, 1)

	go func() {
		out, _, _ := decodeNALsWith(nals, "", 4)
		done <- out
	}()

	select {
	case out := <-done:
		if !bytes.Equal(out, serial) {
			t.Fatalf("output differs from serial at byte %d", firstDiff(out, serial))
		}
	case <-time.After(30 * time.Second):
		t.Fatal("a frame with one field never completes")
	}
}

func TestSeedThreads(t *testing.T) {
	for _, path := range seedStreams(t) {
		name := filepath.Base(path)

		t.Run(name, func(t *testing.T) {
			data, err := os.ReadFile(path)
			if err != nil {
				t.Fatal(err)
			}

			serial, _, serr := decodeStreamWith(data, "", 1)

			for _, n := range []int{2, 4, 8} {
				out, _, err := decodeStreamWith(data, "", n)

				if (err == nil) != (serr == nil) {
					t.Fatalf("%d threads: error %v, serial %v", n, err, serr)
				}

				if !bytes.Equal(out, serial) {
					t.Fatalf("%d threads: output differs from serial at byte %d", n, firstDiff(out, serial))
				}
			}
		})
	}
}

func damagedStreams(t *testing.T, path string) [][]NALUnit {
	t.Helper()

	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}

	nals := SplitAnnexB(data)

	var slices []int

	for i, n := range nals {
		if n.Type == NALSlice || n.Type == NALSliceIDR {
			slices = append(slices, i)
		}
	}

	cases := [][]NALUnit{nals}

	for _, k := range []int{1, len(slices) / 2, len(slices) - 2} {
		if k <= 0 || k >= len(slices) {
			continue
		}

		cut := append(append([]NALUnit(nil), nals[:slices[k]]...), nals[slices[k]+1:]...)
		cases = append(cases, cut)
	}

	if k := len(slices) / 2; k > 0 {
		cut := append([]NALUnit(nil), nals...)
		cut[slices[k]].RBSP = cut[slices[k]].RBSP[:len(cut[slices[k]].RBSP)*2/3]
		cases = append(cases, cut)

		for _, at := range []int{3, 2} {
			for _, k := range []int{1, len(slices) / 2, len(slices) - 1} {
				bad := append([]NALUnit(nil), nals...)
				rbsp := append([]byte(nil), bad[slices[k]].RBSP...)

				for i := len(rbsp) / at; i < len(rbsp)/at+16 && i < len(rbsp); i++ {
					rbsp[i] = 0xff
				}

				bad[slices[k]].RBSP = rbsp
				cases = append(cases, bad)
			}
		}
	}

	return cases
}

func TestSeedLostSlices(t *testing.T) {
	for _, path := range seedStreams(t) {
		t.Run(filepath.Base(path), func(t *testing.T) {
			for c, stream := range damagedStreams(t, path) {
				serial := decodePastErrors(stream, 1, false)

				for _, threads := range []int{2, 4} {
					done := make(chan []byte)

					go func() {
						done <- decodePastErrors(stream, threads, false)
					}()

					select {
					case out := <-done:
						if !bytes.Equal(out, serial) {
							t.Fatalf("case %d, %d threads: output differs from serial at byte %d", c, threads, firstDiff(out, serial))
						}
					case <-time.After(30 * time.Second):
						t.Fatalf("case %d, %d threads: decode did not finish", c, threads)
					}
				}
			}
		})
	}
}

func TestSeedReuse(t *testing.T) {
	for _, path := range seedStreams(t) {
		t.Run(filepath.Base(path), func(t *testing.T) {
			for c, stream := range damagedStreams(t, path) {
				for _, threads := range []int{1, 4} {
					fresh := decodePastErrors(stream, threads, false)
					reused := decodePastErrors(stream, threads, true)

					if !bytes.Equal(fresh, reused) {
						t.Fatalf("case %d, %d threads: reused buffers differ at byte %d", c, threads, firstDiff(reused, fresh))
					}
				}
			}
		})
	}
}

func decodePastErrors(nals []NALUnit, threads int, release bool) []byte {
	d := Decoder{Threads: threads}

	var out []byte

	add := func(p *Picture) {
		out = append(out, planarAs(p, "")...)

		if release {
			p.Release()
		}
	}

	for _, nal := range nals {
		pics, _ := d.DecodeNAL(nal)

		for _, p := range pics {
			add(p)
		}
	}

	for _, p := range d.Flush() {
		add(p)
	}

	return out
}

func TestSeedAgainstFFmpeg(t *testing.T) {
	if _, err := exec.LookPath("ffmpeg"); err != nil {
		t.Skip("ffmpeg not on PATH")
	}

	var lines []string

	for _, path := range seedStreams(t) {
		name := filepath.Base(path)

		if strings.HasPrefix(name, "refuse_") {
			continue
		}

		data, err := os.ReadFile(path)
		if err != nil {
			t.Fatal(err)
		}

		got, pixFmt, err := decodeStreamFmt(data)
		if err != nil {
			t.Errorf("%s: decode: %v", name, err)

			continue
		}

		want := ffmpegYUV(t, path, pixFmt, true)
		if len(want) == 0 {
			t.Errorf("%s: ffmpeg produced nothing", name)

			continue
		}

		if len(want) > len(got) {
			want = want[:len(got)]
		}

		if i := firstDiff(got, want); i >= 0 {
			t.Errorf("%s: differs from FFmpeg at %d of %d", name, i, len(got))

			continue
		}

		lines = append(lines, fmt.Sprintf("%s  %s", hex.EncodeToString(hashOf(got)), name))
	}

	if os.Getenv("SEED_UPDATE") == "" {
		return
	}

	if err := os.WriteFile(filepath.Join("testdata", "streams.md5"),
		[]byte(strings.Join(lines, "\n")+"\n"), 0o644); err != nil {
		t.Fatal(err)
	}

	t.Logf("wrote %d digests", len(lines))
}

type rbspBits struct {
	b   []byte
	pos int
}

func (r *rbspBits) bit() uint32 {
	v := uint32(r.b[r.pos/8]>>(7-r.pos%8)) & 1
	r.pos++

	return v
}

func (r *rbspBits) bits(n int) {
	r.pos += n
}

func (r *rbspBits) ue() uint32 {
	zeros := 0
	for r.bit() == 0 {
		zeros++
	}

	var v uint32
	for range zeros {
		v = v<<1 | r.bit()
	}

	return v + 1<<zeros - 1
}

func rbspEnd(b []byte) int {
	for i := len(b)*8 - 1; i >= 0; i-- {
		if b[i/8]>>(7-i%8)&1 != 0 {
			return i
		}
	}

	return 0
}

func spliceBits(b []byte, at int, insert []uint8, flip bool) []byte {
	end := rbspEnd(b)

	var out []uint8
	for i := range end {
		out = append(out, b[i/8]>>(7-i%8)&1)
	}

	if flip {
		out[at] = 1
	}

	out = append(out[:at], append(append([]uint8{}, insert...), out[at:]...)...)
	out = append(out, 1)

	for len(out)%8 != 0 {
		out = append(out, 0)
	}

	rbsp := make([]byte, len(out)/8)
	for i, v := range out {
		rbsp[i/8] |= v << (7 - i%8)
	}

	return rbsp
}

func escapeRBSP(rbsp []byte) []byte {
	var out []byte

	zeros := 0

	for _, c := range rbsp {
		if zeros >= 2 && c <= 3 {
			out = append(out, 3)
			zeros = 0
		}

		out = append(out, c)

		if c == 0 {
			zeros++
		} else {
			zeros = 0
		}
	}

	return out
}

func redundantStream(t *testing.T, data []byte) []byte {
	t.Helper()

	var (
		sps *SPS
		out []byte
	)

	emit := func(n NALUnit, rbsp []byte) {
		out = append(out, 0, 0, 0, 1, n.RefIDC<<5|byte(n.Type))
		out = append(out, escapeRBSP(rbsp)...)
	}

	for _, n := range SplitAnnexB(data) {
		switch n.Type {
		case NALSPS:
			s, err := ParseSPS(n.RBSP)
			if err != nil {
				t.Fatal(err)
			}

			sps = s

			emit(n, n.RBSP)
		case NALPPS:
			r := &rbspBits{b: n.RBSP}
			r.ue()
			r.ue()
			r.bits(2)

			if r.ue() != 0 {
				t.Fatal("slice groups")
			}

			r.ue()
			r.ue()
			r.bits(3)
			r.ue()
			r.ue()
			r.ue()
			r.bits(2)

			emit(n, spliceBits(n.RBSP, r.pos, nil, true))
		case NALSlice, NALSliceIDR:
			if sps == nil || sps.PicOrderCntType != 2 || !sps.FrameMbsOnly || sps.SeparateColorPlane {
				t.Fatal("the seed has to be progressive with POC type 2")
			}

			r := &rbspBits{b: n.RBSP}
			r.ue()
			r.ue()
			r.ue()
			r.bits(int(sps.Log2MaxFrameNumMinus4) + 4)

			if n.Type == NALSliceIDR {
				r.ue()
			}

			emit(n, spliceBits(n.RBSP, r.pos, []uint8{1}, false))
			emit(n, spliceBits(n.RBSP, r.pos, []uint8{0, 1, 0}, false))
		default:
			emit(n, n.RBSP)
		}
	}

	return out
}

func TestCABACAlignmentZeroBits(t *testing.T) {
	data, err := os.ReadFile(filepath.Join("testdata", "p_cabac.264"))
	if err != nil {
		t.Fatal(err)
	}

	var (
		sps     *SPS
		pps     *PPS
		stream  []byte
		cleared int
	)

	for _, n := range SplitAnnexB(data) {
		rbsp := n.RBSP

		switch {
		case n.Type == NALSPS:
			sps, err = ParseSPS(n.RBSP)
		case n.Type == NALPPS:
			pps, err = ParsePPS(n.RBSP, sps)
		case n.Type.IsVCL():
			var h *SliceHeader

			if h, err = ParseSliceHeader(n.RBSP, n, sps, pps); err == nil {
				rbsp = bytes.Clone(n.RBSP)

				for b := h.headerBits; b&7 != 0; b++ {
					rbsp[b/8] &^= 1 << (7 - b%8)
					cleared++
				}
			}
		}

		if err != nil {
			t.Fatal(err)
		}

		stream = append(stream, 0, 0, 0, 1, n.RefIDC<<5|byte(n.Type))
		stream = append(stream, escapeRBSP(rbsp)...)
	}

	if cleared == 0 {
		t.Fatal("no slice has cabac_alignment_one_bit")
	}

	want, _, err := decodeStreamWith(data, "", 1)
	if err != nil {
		t.Fatal(err)
	}

	for _, threads := range []int{1, 4} {
		got, _, err := decodeStreamWith(stream, "", threads)
		if err != nil {
			t.Fatalf("%d threads: %v", threads, err)
		}

		if !bytes.Equal(got, want) {
			t.Fatalf("%d threads: zero alignment bits changed the output at byte %d", threads, firstDiff(got, want))
		}
	}
}

func TestRedundantSlices(t *testing.T) {
	data, err := os.ReadFile(filepath.Join("testdata", "p_cavlc.264"))
	if err != nil {
		t.Fatal(err)
	}

	stream := redundantStream(t, data)

	var (
		sps    *SPS
		pps    *PPS
		counts [2]int
	)

	for _, n := range SplitAnnexB(stream) {
		var err error

		switch {
		case n.Type == NALSPS:
			sps, err = ParseSPS(n.RBSP)
		case n.Type == NALPPS:
			pps, err = ParsePPS(n.RBSP, sps)
			if err == nil && !pps.RedundantPicCntPresent {
				t.Fatal("the rewritten PPS does not signal redundant_pic_cnt")
			}
		case n.Type.IsVCL():
			var h *SliceHeader

			h, err = ParseSliceHeader(n.RBSP, n, sps, pps)
			if err == nil && h.RedundantPicCnt < 2 {
				counts[h.RedundantPicCnt]++
			}
		}

		if err != nil {
			t.Fatal(err)
		}
	}

	if counts[0] == 0 || counts[0] != counts[1] {
		t.Fatalf("%d primary and %d redundant slices", counts[0], counts[1])
	}

	want, _, err := decodeStreamWith(data, "", 1)
	if err != nil {
		t.Fatal(err)
	}

	for _, threads := range []int{1, 4} {
		got, _, err := decodeStreamWith(stream, "", threads)
		if err != nil {
			t.Fatalf("%d threads: %v", threads, err)
		}

		if !bytes.Equal(got, want) {
			t.Fatalf("%d threads: redundant slices changed the output at byte %d", threads, firstDiff(got, want))
		}
	}

	if os.Getenv("SEED_UPDATE") != "" {
		if err := os.WriteFile(filepath.Join("testdata", "video", "redundant_cavlc.264"), stream, 0o644); err != nil {
			t.Fatal(err)
		}
	}
}

func TestDCAdd(t *testing.T) {
	rng := rand.New(rand.NewPCG(1, 2))

	for _, maxVal := range []int32{255, 1023, 16383} {
		for dc := int32(-1 << 17); dc < 1<<17; dc += 7 {
			var a, b [8 * 4]uint16

			for i := range a {
				a[i] = uint16(rng.IntN(int(maxVal) + 1))
			}

			b = a

			blk := [16]int32{dc}

			idctAdd4x4(a[:], 2, 8, &blk, maxVal)
			dcAdd4x4(b[:], 2, 8, dc, maxVal)

			if a != b {
				t.Fatalf("dc %d max %d: %v, want %v", dc, maxVal, b, a)
			}

			if maxVal == 255 {
				var c, e [8 * 4]uint8

				for i := range c {
					c[i] = uint8(a[i] & 255)
				}

				e = c
				blk = [16]int32{dc}

				idctAdd4x4(c[:], 2, 8, &blk, 255)
				dcAdd4x4(e[:], 2, 8, dc, 255)

				if c != e {
					t.Fatalf("8-bit dc %d: %v, want %v", dc, e, c)
				}
			}
		}
	}
}

func TestIdctAddAsm(t *testing.T) {
	var probe [64]uint16

	if !idctAdd16(&probe[0], 8, &[16]int32{}, 1023) {
		t.Skip("no kernel compiled in")
	}

	rng := rand.New(rand.NewPCG(27, 28))

	const (
		stride = 11
		off    = 2*stride + 3
	)

	for _, bits := range []int{3, 6, 9, 12, 15, 18, 24, 31} {
		for range 3000 {
			var c [16]int32

			for i := range c {
				c[i] = int32(rng.Int64N(1<<bits) - 1<<(bits-1))
			}

			if rng.IntN(4) == 0 {
				for i := range c {
					if rng.IntN(3) != 0 {
						c[i] = 0
					}
				}
			}

			for _, maxVal := range []int32{255, 511, 1023, 4095, 16383} {
				want := make([]uint16, stride*8)
				for i := range want {
					want[i] = uint16(rng.IntN(int(maxVal) + 1))
				}

				got := append([]uint16(nil), want...)

				b0, b1 := c, c

				idctAdd4x4Go(want, off, stride, &b0, maxVal)
				idctAdd16(&got[off], stride, &b1, int(maxVal))

				for i := range want {
					if want[i] != got[i] {
						t.Fatalf("%d bits max %d %v: sample %d is %d, want %d", bits, maxVal, c, i, got[i], want[i])
					}
				}

				if maxVal != 255 {
					continue
				}

				want8 := make([]uint8, len(want))
				for i := range want8 {
					want8[i] = uint8(rng.IntN(256))
				}

				got8 := append([]uint8(nil), want8...)

				b0, b1 = c, c

				idctAdd4x4Go(want8, off, stride, &b0, 255)
				idctAdd8(&got8[off], stride, &b1)

				for i := range want8 {
					if want8[i] != got8[i] {
						t.Fatalf("8-bit %d bits %v: byte %d is %d, want %d", bits, c, i, got8[i], want8[i])
					}
				}
			}
		}
	}
}

func TestArbitrarySliceOrder(t *testing.T) {
	data, err := os.ReadFile(filepath.Join("testdata", "slices4_cavlc.264"))
	if err != nil {
		t.Fatal(err)
	}

	nals := SplitAnnexB(data)

	var (
		reversed []NALUnit
		picture  []NALUnit
	)

	flush := func() {
		for _, p := range slices.Backward(picture) {
			reversed = append(reversed, p)
		}

		picture = nil
	}

	slices := 0

	for _, n := range nals {
		if !n.Type.IsVCL() {
			flush()

			reversed = append(reversed, n)

			continue
		}

		var c getBits

		c.init(n.RBSP)

		if c.ue() == 0 {
			flush()
		}

		picture = append(picture, n)
		slices++
	}

	flush()

	if slices < 8 {
		t.Fatalf("%d slices, the seed is meant to carry several a picture", slices)
	}

	for _, threads := range []int{1, 4} {
		want, _, err := decodeNALsWith(nals, "", threads)
		if err != nil {
			t.Fatal(err)
		}

		got, _, err := decodeNALsWith(reversed, "", threads)
		if err != nil {
			t.Fatalf("%d threads: %v", threads, err)
		}

		if !bytes.Equal(got, want) {
			t.Fatalf("%d threads: slices out of order change the output at byte %d", threads, firstDiff(got, want))
		}
	}
}

func residualBlockCAVLCRef(c *getBits, b *coeffBlock, nC, maxCoeff int) bool {
	read := func(t *vlcTable) (int, bool) {
		e := t.lut[c.peek(t.bits)]
		if e == 0 {
			return 0, false
		}

		c.bits(int(e & 31))

		return int(e >> 5), true
	}

	clear(b.level[:maxCoeff])

	v, ok := read(tokenVLC[nC+2])
	if !ok {
		return false
	}

	totalCoeff, trailingOnes := v>>2, v&3
	b.total = totalCoeff

	if totalCoeff == 0 {
		return !c.err
	}

	if totalCoeff > maxCoeff {
		return false
	}

	var level [16]int32

	suffixLength := 0
	if totalCoeff > 10 && trailingOnes < 3 {
		suffixLength = 1
	}

	for i := range totalCoeff {
		if i < trailingOnes {
			level[i] = 1 - 2*int32(c.bit())

			continue
		}

		prefix := c.zeros(32)

		suffixSize := suffixLength

		switch {
		case prefix == 14 && suffixLength == 0:
			suffixSize = 4
		case prefix >= 15:
			suffixSize = prefix - 3
		}

		if suffixSize > 30 || c.err {
			return false
		}

		code := int32(min(15, prefix)) << suffixLength

		if suffixSize > 0 {
			code += int32(c.bits(suffixSize))
		}

		if prefix >= 15 && suffixLength == 0 {
			code += 15
		}

		if prefix >= 16 {
			code += 1<<(prefix-3) - 4096
		}

		if i == trailingOnes && trailingOnes < 3 {
			code += 2
		}

		if code&1 == 0 {
			level[i] = (code + 2) >> 1
		} else {
			level[i] = (-code - 1) >> 1
		}

		if suffixLength == 0 {
			suffixLength = 1
		}

		if abs32(level[i]) > 3<<(suffixLength-1) && suffixLength < 6 {
			suffixLength++
		}
	}

	zerosLeft := 0

	if totalCoeff < maxCoeff {
		t := &totalZerosVLC[totalCoeff]

		switch nC {
		case -1:
			t = &chromaDCZerosVLC[totalCoeff-1]
		case -2:
			t = &chroma422ZerosVLC[totalCoeff-1]
		}

		if zerosLeft, ok = read(t); !ok {
			return false
		}
	}

	var run [16]int

	for i := range totalCoeff - 1 {
		if zerosLeft > 0 {
			r, ok := read(&runBeforeVLC[min(zerosLeft, 7)-1])
			if !ok || r > zerosLeft {
				return false
			}

			run[i] = r
			zerosLeft -= r
		}
	}

	run[totalCoeff-1] = zerosLeft

	pos := -1

	for i := totalCoeff - 1; i >= 0; i-- {
		pos += run[i] + 1

		if pos >= maxCoeff {
			return false
		}

		b.level[pos] = level[i]
	}

	return !c.err
}

func TestResidualBlockCAVLC(t *testing.T) {
	rng := rand.New(rand.NewPCG(33, 34))

	var d Decoder

	blocks := 0

	for round := range 4000 {
		data := make([]byte, 1+rng.IntN(120))

		bias := rng.IntN(6)
		for i := range data {
			data[i] = byte(rng.UintN(256))

			for range bias {
				data[i] &= byte(rng.UintN(256))
			}

			if bias == 5 {
				data[i] = ^data[i]
			}
		}

		if round%2 == 0 {
			clear(data)

			for i := 0; i < len(data)*8; {
				i += rng.IntN(1 + rng.IntN(16))

				for range 1 + rng.IntN(1+rng.IntN(6)) {
					if i < len(data)*8 && rng.IntN(4) != 0 {
						data[i>>3] |= 0x80 >> (i & 7)
					}

					i++
				}
			}
		}

		var got, want getBits

		got.init(data)
		want.init(data)

		for start := 0; start < len(data)*8; {
			nC, maxCoeff := rng.IntN(19)-2, 15+rng.IntN(2)

			switch nC {
			case -1:
				maxCoeff = 4
			case -2:
				maxCoeff = 8
			}

			var gb, wb coeffBlock

			ok := residualBlockCAVLCRef(&want, &wb, nC, maxCoeff)
			err := d.residualBlockCAVLC(&got, &gb, nC, maxCoeff)

			if ok != (err == nil) {
				t.Fatalf("round %d at bit %d, nC %d: error %v, reference ok %v", round, start, nC, err, ok)
			}

			if !ok {
				start += 1 + rng.IntN(7)

				got.init(data)
				got.skip(start)
				want.init(data)
				want.skip(start)

				continue
			}

			if gb != wb || got.pos() != want.pos() {
				t.Fatalf("round %d, nC %d, maxCoeff %d: block %v at bit %d, want %v at bit %d",
					round, nC, maxCoeff, gb.level[:maxCoeff], got.pos(), wb.level[:maxCoeff], want.pos())
			}

			start = want.pos()
			blocks++
		}
	}

	if blocks < 50000 {
		t.Fatalf("only %d blocks decoded", blocks)
	}
}

func TestRepeatedSlice(t *testing.T) {
	files, err := filepath.Glob(filepath.Join("testdata", "slices4*.264"))
	if err != nil || len(files) == 0 {
		t.Fatalf("no multi-slice streams: %v", err)
	}

	for _, path := range files {
		t.Run(filepath.Base(path), func(t *testing.T) {
			data, err := os.ReadFile(path)
			if err != nil {
				t.Fatal(err)
			}

			nals := SplitAnnexB(data)
			want := decodePastErrors(nals, 1, false)

			var slices []int

			for i, n := range nals {
				if n.Type.IsVCL() {
					slices = append(slices, i)
				}
			}

			for _, k := range []int{0, 1, len(slices)/2 + 1, len(slices) - 1} {
				at := slices[k]

				stream := append(append(append([]NALUnit(nil), nals[:at+1]...), nals[at]), nals[at+1:]...)

				d := Decoder{Threads: 1}

				for i, n := range stream {
					_, err := d.DecodeNAL(n)

					if repeated := i == at+1; repeated != errors.Is(err, ErrInvalid) {
						t.Fatalf("slice %d repeated, NAL %d: %v", k, i, err)
					}
				}

				for _, threads := range []int{1, 4} {
					if got := decodePastErrors(stream, threads, false); !bytes.Equal(got, want) {
						t.Fatalf("slice %d repeated, %d threads: output differs at byte %d", k, threads, firstDiff(got, want))
					}
				}
			}
		})
	}
}

func fuzzDecode(data []byte, threads int) []byte {
	d := Decoder{Threads: threads, SizeLimit: 1 << 18}

	sum := md5.New()
	pics := 0

	add := func(list []*Picture) {
		for _, p := range list {
			if pics < 64 {
				sum.Write(planarAs(p, ""))
			}

			pics++

			p.Release()
		}
	}

	for _, nal := range SplitAnnexB(data) {
		list, _ := d.DecodeNAL(nal)
		add(list)
	}

	add(d.Flush())

	return sum.Sum(nil)
}

func FuzzDecode(f *testing.F) {
	for _, path := range seedStreams(f) {
		data, err := os.ReadFile(path)
		if err != nil {
			f.Fatal(err)
		}

		f.Add(data)
	}

	for _, pair := range [][2]string{
		{"p_cavlc.264", "i422_inter.264"},
		{"i444_inter.264", "p_cabac.264"},
		{"gray_inter.264", "mbaff_frame_p.264"},
		{"paff_mbaff_b.264", "deep_10bit.264"},
	} {
		var joined []byte

		for _, name := range pair {
			data, err := os.ReadFile(filepath.Join("testdata", name))
			if err != nil {
				f.Fatal(err)
			}

			joined = append(joined, data...)
		}

		f.Add(joined)
	}

	f.Fuzz(func(t *testing.T, data []byte) {
		serial := fuzzDecode(data, 1)

		done := make(chan []byte, 1)

		go func() {
			done <- fuzzDecode(data, 4)
		}()

		select {
		case threaded := <-done:
			if !bytes.Equal(threaded, serial) {
				t.Fatal("threaded output differs from serial")
			}
		case <-time.After(20 * time.Second):
			t.Fatal("threaded decode did not finish")
		}
	})
}

func TestReorderDepthBounded(t *testing.T) {
	for _, n := range []uint32{0, 3, 16, 17, 1 << 31, 1<<32 - 1} {
		s := &SPS{VUIPresent: true}
		s.VUI.bitstreamRestriction = true
		s.VUI.maxNumReorderFrames = n

		var d Decoder

		d.activeSPS = s

		if got, want := d.holdBack(), int(min(n, 16)); got != want {
			t.Errorf("max_num_reorder_frames %d: holding back %d pictures, want %d", n, got, want)
		}
	}
}

func TestReferenceCapacity(t *testing.T) {
	entry := func(id, frameNum int32, status int) dpbEntry {
		e := dpbEntry{id: id, frameNumWrap: frameNum, longIdx: id}
		e.mark(status, false, 0)

		return e
	}

	ids := func(b *dpb) []int32 {
		var out []int32

		for i := range b.entries {
			out = append(out, b.entries[i].id)
		}

		return out
	}

	cases := []struct {
		name    string
		entries []dpbEntry
		keep    int32
		want    []int32
	}{
		{"within capacity", []dpbEntry{entry(1, 4, refShortTerm), entry(2, 5, refLongTerm)}, 2, []int32{1, 2}},
		{"oldest short-term goes first", []dpbEntry{
			entry(1, 9, refShortTerm), entry(2, 3, refShortTerm), entry(3, 0, refLongTerm), entry(4, 10, refShortTerm),
		}, 4, []int32{3, 4}},
		{"then the oldest long-term", []dpbEntry{
			entry(1, 0, refLongTerm), entry(2, 0, refLongTerm), entry(3, 0, refLongTerm), entry(4, 0, refLongTerm),
		}, 4, []int32{3, 4}},
		{"the current picture stays", []dpbEntry{
			entry(1, 0, refShortTerm), entry(2, 7, refShortTerm), entry(3, 8, refShortTerm),
		}, 1, []int32{1, 3}},
	}

	for _, c := range cases {
		b := dpb{entries: c.entries, maxRefFrames: 2}

		b.trim(c.keep)
		b.sweep()

		if got := ids(&b); !slices.Equal(got, c.want) {
			t.Errorf("%s: entries %v, want %v", c.name, got, c.want)
		}
	}
}

func TestSequenceChangeDropsReferences(t *testing.T) {
	pairs := [][2]string{
		{"p_cavlc.264", "i422_inter.264"},
		{"i422_inter.264", "p_cabac.264"},
		{"i444_inter.264", "p_cavlc.264"},
		{"p_cabac.264", "i444_inter.264"},
		{"gray_inter.264", "p_cavlc.264"},
		{"p_cabac.264", "gray_inter.264"},
		{"deep_10bit.264", "p_cabac.264"},
		{"mbaff_frame_p.264", "p_cabac.264"},
	}

	for _, pair := range pairs {
		t.Run(pair[0]+"+"+pair[1], func(t *testing.T) {
			var streams [2][]NALUnit

			for i, name := range pair {
				data, err := os.ReadFile(filepath.Join("testdata", name))
				if err != nil {
					t.Fatal(err)
				}

				streams[i] = SplitAnnexB(data)
			}

			var (
				spliced []NALUnit
				inter   int
				sps     *SPS
			)

			for _, n := range streams[0] {
				spliced = append(spliced, n)

				if n.Type == NALSlice {
					break
				}
			}

			from := len(spliced)

			for _, n := range streams[1] {
				switch n.Type {
				case NALSPS:
					var err error

					if sps, err = ParseSPS(n.RBSP); err != nil {
						t.Fatal(err)
					}
				case NALPPS:
				case NALSlice:
					inter++
				default:
					continue
				}

				spliced = append(spliced, n)
			}

			if inter == 0 {
				t.Fatal("the second stream has no inter slices")
			}

			for _, threads := range []int{1, 4} {
				d := Decoder{Threads: threads}

				started := 0

				for i, n := range spliced {
					_, err := d.DecodeNAL(n)

					if i < from || n.Type != NALSlice {
						continue
					}

					if threads == 1 && i == from+2 && !errors.Is(err, ErrInvalid) {
						t.Fatalf("the first slice of the new sequence found references: %v", err)
					}

					fits := func(p *Picture) bool {
						return p.Width == int(sps.PicWidthInMbs())*16 && p.Height == int(sps.FrameHeightInMbs())*16 &&
							p.BitDepth == int(sps.BitDepthY()) && p.ChromaFormat == int(sps.ChromaArrayType())
					}

					if d.curFrame == nil || !fits(d.curFrame) {
						continue
					}

					started++

					for k := range d.buf.entries {
						p := d.buf.entries[k].pic
						if p == nil {
							continue
						}

						if !fits(p) {
							t.Fatalf("NAL %d: a %dx%d reference, format %d at %d bits, survives the sequence change",
								i, p.Width, p.Height, p.ChromaFormat, p.BitDepth)
						}
					}
				}

				d.Flush()

				if started == 0 {
					t.Fatalf("%d threads: no picture of the new sequence was started", threads)
				}
			}

			if a, b := decodePastErrors(spliced, 1, false), decodePastErrors(spliced, 4, false); !bytes.Equal(a, b) {
				t.Fatalf("threaded output differs from serial at byte %d", firstDiff(b, a))
			}
		})
	}
}

func TestSequenceChangeInsidePicture(t *testing.T) {
	for _, name := range []string{"slices4.264", "slices4_cavlc.264"} {
		data, err := os.ReadFile(filepath.Join("testdata", name))
		if err != nil {
			t.Fatal(err)
		}

		nals := SplitAnnexB(data)
		first := slices.IndexFunc(nals, func(n NALUnit) bool { return n.Type.IsVCL() })

		for _, threads := range []int{1, 4} {
			d := Decoder{Threads: threads}

			for i, n := range nals {
				if i == first+1 {
					for id, s := range d.sps {
						wider := *s
						wider.PicWidthInMbsMinus1++

						d.sps[id] = &wider
					}
				}

				_, err := d.DecodeNAL(n)

				if i == first+1 && !errors.Is(err, ErrInvalid) {
					t.Fatalf("%s, %d threads: a slice under new sequence parameters continued the picture: %v", name, threads, err)
				}
			}

			d.Flush()
		}
	}
}

func TestReset(t *testing.T) {
	for _, name := range []string{"slices4_cavlc.264", "b_pyramid.264", "paff_mbaff_b.264"} {
		path := filepath.Join("testdata", name)

		data, err := os.ReadFile(path)
		if err != nil {
			t.Fatal(err)
		}

		nals := SplitAnnexB(data)
		want := decodePastErrors(nals, 1, false)

		for c, damaged := range damagedStreams(t, path) {
			for _, threads := range []int{1, 4} {
				d := Decoder{Threads: threads}

				for _, n := range damaged[:len(damaged)*2/3] {
					d.DecodeNAL(n)
				}

				d.Reset()

				var got []byte

				for i, n := range nals {
					pics, err := d.DecodeNAL(n)
					if err != nil {
						t.Fatalf("%s case %d, %d threads, NAL %d after Reset: %v", name, c, threads, i, err)
					}

					for _, p := range pics {
						got = append(got, planarAs(p, "")...)
					}
				}

				for _, p := range d.Flush() {
					got = append(got, planarAs(p, "")...)
				}

				if !bytes.Equal(got, want) {
					t.Fatalf("%s case %d, %d threads: output after Reset differs from a fresh decoder at byte %d",
						name, c, threads, firstDiff(got, want))
				}
			}
		}
	}
}

var errAccel = errors.New("accelerator")

type fakeSurface struct {
	id    int
	freed bool
}

type fakeAccel struct {
	t *testing.T

	failAt int
	calls  int
	live   int
	ids    int

	open    bool
	pending *fakeSurface
	pocs    map[*fakeSurface][2]int
	missing int
	refs    int

	pictures []*AccelPicture
	slices   [][]byte
}

func (a *fakeAccel) step() error {
	a.calls++

	if a.calls == a.failAt {
		return errAccel
	}

	return nil
}

func (a *fakeAccel) NewSurface(*SPS) (any, error) {
	if err := a.step(); err != nil {
		return nil, err
	}

	a.ids++
	a.live++

	return &fakeSurface{id: a.ids}, nil
}

func (a *fakeAccel) FreeSurface(surface any) {
	s, ok := surface.(*fakeSurface)
	if !ok || s.freed {
		a.t.Errorf("freed %v", surface)

		return
	}

	s.freed = true
	a.live--
}

func (a *fakeAccel) checkRefs(refs []AccelRef) {
	for _, r := range refs {
		s, ok := r.Surface.(*fakeSurface)
		if !ok {
			a.missing++

			continue
		}

		a.refs++

		if s.freed {
			a.t.Errorf("reference to freed surface %d", s.id)
		}

		for i, used := range r.Used {
			if want := a.pocs[s]; used && want != [2]int{} && r.POC != [2]int{} && r.POC[i] != want[i] {
				a.t.Errorf("surface %d field %d: order count %d, want %d", s.id, i, r.POC[i], want[i])
			}
		}
	}
}

func btoi(b bool) int {
	if b {
		return 1
	}

	return 0
}

func (a *fakeAccel) Begin(p *AccelPicture) error {
	if err := a.step(); err != nil {
		return err
	}

	if a.open {
		a.t.Error("picture inside a picture")
	}

	s, ok := p.Surface.(*fakeSurface)
	if !ok || s.freed {
		a.t.Errorf("picture into %v", p.Surface)
	}

	if len(p.SPSData) == 0 || p.SPSData[0]&0x1f != 7 || len(p.PPSData) == 0 || p.PPSData[0]&0x1f != 8 {
		a.t.Errorf("parameter sets %x %x", p.SPSData, p.PPSData)
	}

	switch {
	case p.Second && (a.pending == nil || a.pending != s):
		a.t.Error("second field without its first")
	case p.Field && !p.Second:
		a.pending = s
	}

	a.checkRefs(p.Refs)

	if a.pocs == nil {
		a.pocs = map[*fakeSurface][2]int{}
	}

	poc := a.pocs[s]
	if p.Second {
		if i := 1 - btoi(p.Bottom); p.POC[i] != poc[i] {
			a.t.Errorf("surface %d: first field's order count %d, want %d", s.id, p.POC[i], poc[i])
		}
	}

	if !p.Field || !p.Bottom {
		poc[0] = p.POC[0]
	}

	if !p.Field || p.Bottom {
		poc[1] = p.POC[1]
	}

	a.pocs[s] = poc

	a.open = true
	a.pictures = append(a.pictures, p)

	return nil
}

func (a *fakeAccel) Slice(s *AccelSlice) error {
	if err := a.step(); err != nil {
		return err
	}

	if !a.open {
		a.t.Error("slice outside a picture")
	}

	a.checkRefs(s.List[0])
	a.checkRefs(s.List[1])

	a.slices = append(a.slices, bytes.Clone(s.Data))

	return nil
}

func (a *fakeAccel) End() error {
	a.open = false

	return a.step()
}

func accelDecode(d *Decoder, data []byte) (pocs []int, err error) {
	add := func(pics []*Picture) {
		for _, p := range pics {
			pocs = append(pocs, p.POC)
			p.Release()
		}
	}

	for _, nal := range SplitAnnexB(data) {
		pics, e := d.DecodeNAL(nal)
		add(pics)

		if err == nil {
			err = e
		}
	}

	add(d.Flush())
	d.Reset()

	return pocs, err
}

func TestAccelerator(t *testing.T) {
	fields, refs := 0, 0

	for _, path := range seedStreams(t) {
		data, err := os.ReadFile(path)
		if err != nil {
			t.Fatal(err)
		}

		want, err := accelDecode(&Decoder{Threads: 1}, data)
		if err != nil {
			continue
		}

		for _, threads := range []int{1, 4} {
			a := &fakeAccel{t: t}

			got, err := accelDecode(&Decoder{Threads: threads, Accel: a}, data)
			if err != nil {
				t.Fatalf("%s: %v", path, err)
			}

			if !slices.Equal(got, want) {
				t.Errorf("%s: pictures %v, want %v", path, got, want)
			}

			if a.live != 0 {
				t.Errorf("%s: %d surfaces left", path, a.live)
			}

			refs += a.refs

			if a.missing != 0 {
				t.Errorf("%s: %d references without a surface", path, a.missing)
			}

			var units [][]byte

			for _, nal := range SplitAnnexB(data) {
				if nal.Type == NALSlice || nal.Type == NALSliceIDR {
					units = append(units, nal.Raw)

					if nal.Raw[0]&0x1f != byte(nal.Type) || !bytes.Equal(unescape(nal.Raw[1:]), nal.RBSP) {
						t.Errorf("%s: raw bytes of another unit", path)
					}
				}
			}

			if !slices.EqualFunc(a.slices, units, bytes.Equal) {
				t.Errorf("%s: %d slices, want %d, or other bytes", path, len(a.slices), len(units))
			}

			for _, p := range a.pictures {
				if p.Field {
					fields++
				}
			}
		}
	}

	if fields == 0 || refs == 0 {
		t.Errorf("%d fields and %d references in all streams", fields, refs)
	}
}

func TestAcceleratorErrors(t *testing.T) {
	for _, path := range seedStreams(t) {
		data, err := os.ReadFile(path)
		if err != nil {
			t.Fatal(err)
		}

		for k := 1; k <= 60; k++ {
			a := &fakeAccel{t: t, failAt: k}

			_, err := accelDecode(&Decoder{Accel: a}, data)

			if a.calls < k {
				break
			}

			if err != nil && !errors.Is(err, errAccel) && !errors.Is(err, ErrInvalid) && !errors.Is(err, ErrUnsupported) {
				t.Errorf("%s: call %d: %v", path, k, err)
			}

			if a.live != 0 {
				t.Errorf("%s: call %d: %d surfaces left", path, k, a.live)
			}
		}
	}
}

func TestAcceleratorDamage(t *testing.T) {
	rng := rand.New(rand.NewPCG(71, 72))

	for _, path := range seedStreams(t) {
		data, err := os.ReadFile(path)
		if err != nil {
			t.Fatal(err)
		}

		for range 20 {
			bad := bytes.Clone(data)

			for range 1 + rng.IntN(8) {
				bad[rng.IntN(len(bad))] ^= 1 << rng.IntN(8)
			}

			a := &fakeAccel{t: t}

			_, _ = accelDecode(&Decoder{Accel: a, SizeLimit: 1 << 22}, bad)

			if a.live != 0 {
				t.Errorf("%s: %d surfaces left", path, a.live)
			}
		}
	}
}
