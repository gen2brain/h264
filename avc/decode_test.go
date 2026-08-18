package avc

import (
	"bytes"
	"crypto/md5"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"sort"
	"strings"
	"testing"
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

// rawPixFmt names the FFmpeg rawvideo format that planarYUV writes.
func rawPixFmt(p *Picture) string {
	name := [4]string{"gray", "yuv420p", "yuv422p", "yuv444p"}[p.ChromaFormat]

	if p.BitDepth > 8 {
		return fmt.Sprintf("%s%dle", name, p.BitDepth)
	}

	return name
}

// planarAs writes the picture in the layout a conformance manifest declares.
// A monochrome vector is reconstructed into 4:2:0 with neutral chroma, which
// is what the reference file holds.
func planarAs(p *Picture, format string) []byte {
	out := planarYUV(p)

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

func decodeStreamAs(data []byte, format string) (out []byte, pixFmt string, err error) {
	defer func() {
		if r := recover(); r != nil {
			err = fmt.Errorf("panic: %v", r)
		}
	}()

	var d Decoder

	add := func(p *Picture) {
		if pixFmt == "" {
			pixFmt = rawPixFmt(p)
		}

		out = append(out, planarAs(p, format)...)
	}

	for _, nal := range SplitAnnexB(data) {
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

// ffmpegYUV is the reference reconstruction, with the loop filter left on or
// off to match what this decoder has implemented.
func ffmpegYUV(t *testing.T, path, pixFmt string, deblock bool) []byte {
	t.Helper()

	args := []string{"-hide_banner", "-loglevel", "error"}
	if !deblock {
		args = append(args, "-skip_loop_filter", "all")
	}

	args = append(args, "-i", path)

	// FFmpeg reconstructs a monochrome stream into 4:2:0 with neutral chroma,
	// and asking swscale for gray rescales the luma to full range. Taking the
	// plane leaves the samples alone.
	if strings.HasPrefix(pixFmt, "gray") {
		args = append(args, "-vf", "extractplanes=y")
	}

	args = append(args, "-f", "rawvideo", "-pix_fmt", pixFmt, "-")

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
			// The fuzz regressions this corpus ships are malformed by
			// construction; refusing them is the correct outcome.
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

// knownWrong holds the streams that decode without erroring and do not match
// FFmpeg's reconstruction. All three reproduce the ITU reference MD5 exactly,
// which TestConformance checks and which is the stronger oracle;
// docs/STATUS.md says what is understood about them.
var knownWrong = map[string]bool{
	"CVSE2_Sony_B.jsv":     true,
	"CVSE3_Sony_H.jsv":     true,
	"CVSEFDFT3_Sony_E.jsv": true,
}

const (
	intraBaseline       = 340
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

func seedStreams(t *testing.T) []string {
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

// seedDigests reads the recorded outputs, so the corpus is a gate even where
// FFmpeg is not installed.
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

// TestSeedCorpus decodes every stream in testdata and checks it against the
// recorded digest. A stream named refuse_* is there to prove the refusal.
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

func TestNeighborCache(t *testing.T) {
	var cached, mbaff int

	for _, path := range seedStreams(t) {
		name := filepath.Base(path)

		if strings.HasPrefix(name, "refuse_") {
			continue
		}

		t.Run(name, func(t *testing.T) {
			data, err := os.ReadFile(path)
			if err != nil {
				t.Fatal(err)
			}

			var d Decoder
			seen := 0

			d.cache.check = func(d *Decoder, addr int32) {
				seen++
				cached++
				if d.mbaff {
					mbaff++
				}

				if d.cache.n.addr != addr || d.cache.n.field != d.mbs[addr].field {
					t.Fatalf("macroblock %d cache built before final state", addr)
				}

				for y := -1; y <= 3; y++ {
					for x := -1; x <= 5; x++ {
						wantAddr, wantBlk := d.lumaBlockNeighbor(&d.cache.n, x*4, y*4)
						if wantAddr == curMb {
							wantAddr = addr
						}

						got := d.cache.loc[cacheIndex(x, y)]
						if got.addr != wantAddr || got.blk != wantBlk {
							t.Fatalf("macroblock %d scan8 (%d, %d): got (%d, %d), want (%d, %d)",
								addr, x, y, got.addr, got.blk, wantAddr, wantBlk)
						}
					}
				}
			}

			for _, nal := range SplitAnnexB(data) {
				if _, err := d.DecodeNAL(nal); err != nil {
					t.Fatalf("decode: %v", err)
				}
			}

			d.Flush()

			if seen == 0 {
				t.Fatal("no macroblocks cached")
			}
		})
	}

	if cached == 0 {
		t.Fatal("no macroblocks cached")
	}

	if mbaff == 0 {
		t.Fatal("no MBAFF macroblocks cached")
	}

	t.Logf("cached=%d mbaff=%d", cached, mbaff)
}

// TestSeedAgainstFFmpeg is what earns the digests in testdata/streams.md5.
// Setting SEED_UPDATE rewrites them from the streams that match.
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
