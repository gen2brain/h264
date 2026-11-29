package avc

import (
	"bytes"
	"crypto/md5"
	"encoding/binary"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"math/rand/v2"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"sort"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/gen2brain/demux/avi"
	"github.com/gen2brain/demux/flv"
	"github.com/gen2brain/demux/mkv"
	"github.com/gen2brain/demux/mp4"
)

func videoFiles(t testing.TB, ext string) []string {
	t.Helper()

	files, err := filepath.Glob(filepath.Join("testdata", "video", "*"+ext))
	if err != nil || len(files) == 0 {
		t.Fatal("no testdata files")
	}

	sort.Strings(files)

	return files
}

func openMP4(t testing.TB, path string) *mp4.File {
	t.Helper()

	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}

	f, err := mp4.Open(bytes.NewReader(data), int64(len(data)))
	if err != nil {
		t.Fatalf("%s: %v", path, err)
	}

	return f
}

func openMKV(t testing.TB, path string) *mkv.File {
	t.Helper()

	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}

	f, err := mkv.Open(bytes.NewReader(data), int64(len(data)))
	if err != nil {
		t.Fatalf("%s: %v", path, err)
	}

	return f
}

func openAVI(t testing.TB, path string) *avi.File {
	t.Helper()

	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}

	f, err := avi.Open(bytes.NewReader(data), int64(len(data)))
	if err != nil {
		t.Fatalf("%s: %v", path, err)
	}

	return f
}

func openFLV(t testing.TB, path string) *flv.File {
	t.Helper()

	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}

	f, err := flv.Open(bytes.NewReader(data), int64(len(data)))
	if err != nil {
		t.Fatalf("%s: %v", path, err)
	}

	return f
}

func shownPlanes(p *Picture) []byte {
	var out []byte

	for y := range p.CropH {
		o := (p.CropY+y)*p.StrideY + p.CropX
		out = append(out, p.Y[o:o+p.CropW]...)
	}

	for _, plane := range [][]uint8{p.Cb, p.Cr} {
		for y := range p.CropH / 2 {
			o := (p.CropY/2+y)*p.StrideC + p.CropX/2
			out = append(out, plane[o:o+p.CropW/2]...)
		}
	}

	return out
}

func videoFrameLines(t testing.TB, s Samples) []string {
	t.Helper()

	v, err := NewVideo(s)
	if err != nil {
		t.Fatal(err)
	}

	var lines []string

	for {
		p, pts, err := v.Next()
		if err == io.EOF {
			break
		}

		if err != nil {
			t.Fatal(err)
		}

		sum := md5.Sum(shownPlanes(p))
		lines = append(lines, fmt.Sprintf("%d,%s", pts.Nanoseconds(), hex.EncodeToString(sum[:])))
	}

	return lines
}

func ffmpegFrameLines(t *testing.T, path string, at func(int64) time.Duration) []string {
	t.Helper()

	pts, err := exec.Command("ffprobe", "-v", "error", "-select_streams", "v", "-show_entries",
		"frame=pts", "-of", "csv=p=0", path).Output()
	if err != nil {
		t.Fatal(err)
	}

	sums, err := exec.Command("ffmpeg", "-v", "error", "-i", path, "-map", "0:v", "-f", "framemd5", "-").Output()
	if err != nil {
		t.Fatal(err)
	}

	var times []int64

	for line := range strings.Lines(string(pts)) {
		v, err := strconv.ParseInt(strings.Trim(strings.TrimSpace(line), ","), 10, 64)
		if err != nil {
			t.Fatalf("ffprobe frame pts %q", line)
		}

		times = append(times, v)
	}

	var lines []string

	for line := range strings.Lines(string(sums)) {
		if strings.HasPrefix(line, "#") {
			continue
		}

		fields := strings.Split(line, ",")
		k := len(lines)

		if k >= len(times) {
			t.Fatalf("%s: more frames than frame timestamps", path)
		}

		d := at(times[k])
		lines = append(lines, fmt.Sprintf("%d,%s", d.Nanoseconds(), strings.TrimSpace(fields[len(fields)-1])))
	}

	return lines
}

func frameGolden(t *testing.T, path string) ([]string, bool) {
	t.Helper()

	b, err := os.ReadFile(strings.TrimSuffix(path, filepath.Ext(path)) + ".frames")
	if errors.Is(err, os.ErrNotExist) {
		return nil, false
	}

	if err != nil {
		t.Fatal(err)
	}

	return strings.Split(strings.TrimSpace(string(b)), "\n"), true
}

func compareFrameLines(t *testing.T, got, want []string) {
	t.Helper()

	if len(got) != len(want) {
		t.Errorf("%d frames, want %d", len(got), len(want))
	}

	for i := range min(len(got), len(want)) {
		if got[i] != want[i] {
			t.Errorf("frame %d: %s, want %s", i, got[i], want[i])

			return
		}
	}
}

func TestVideoFrames(t *testing.T) {
	for _, path := range videoFiles(t, ".mp4") {
		want, ok := frameGolden(t, path)
		if !ok {
			continue
		}

		t.Run(filepath.Base(path), func(t *testing.T) {
			compareFrameLines(t, videoFrameLines(t, openMP4(t, path).Video()), want)
		})
	}
}

func TestVideoAgainstFFmpeg(t *testing.T) {
	if _, err := exec.LookPath("ffmpeg"); err != nil {
		t.Skip("ffmpeg not on PATH")
	}

	update := os.Getenv("VIDEO_UPDATE") != ""

	for _, path := range videoFiles(t, ".mp4") {
		if filepath.Base(path) == "paff.mp4" {
			continue
		}

		t.Run(filepath.Base(path), func(t *testing.T) {
			track := openMP4(t, path).Video()

			frames := ffmpegFrameLines(t, path, track.Time)
			compareFrameLines(t, videoFrameLines(t, track), frames)

			if !update || t.Failed() {
				return
			}

			if err := os.WriteFile(strings.TrimSuffix(path, ".mp4")+".frames", []byte(strings.Join(frames, "\n")+"\n"), 0o644); err != nil {
				t.Fatal(err)
			}
		})
	}
}

func TestVideoFLV(t *testing.T) {
	path := filepath.Join("testdata", "video", "closed.flv")
	track := openFLV(t, path).Video()

	if _, err := exec.LookPath("ffmpeg"); err == nil {
		ms := func(v int64) time.Duration { return time.Duration(v) * time.Millisecond }
		frames := ffmpegFrameLines(t, path, ms)
		compareFrameLines(t, videoFrameLines(t, track), frames)

		if os.Getenv("VIDEO_UPDATE") != "" && !t.Failed() {
			if err := os.WriteFile(strings.TrimSuffix(path, ".flv")+".frames", []byte(strings.Join(frames, "\n")+"\n"), 0o644); err != nil {
				t.Fatal(err)
			}
		}
	}

	want, ok := frameGolden(t, path)
	if !ok {
		t.Fatal("no frames golden")
	}

	compareFrameLines(t, videoFrameLines(t, track), want)
	seekAll(t, track)
}

type annexBSamples struct {
	data   [][]byte
	keys   []bool
	config []byte
}

func (a *annexBSamples) Len() int { return len(a.data) }

func (a *annexBSamples) SampleTime(i int) (time.Duration, bool) {
	return time.Duration(i) * 40 * time.Millisecond, a.keys[i]
}

func (a *annexBSamples) SampleData(i int, buf []byte) ([]byte, []byte, error) {
	return a.data[i], a.config, nil
}

func splitPictures(t *testing.T, data []byte, inConfig bool) *annexBSamples {
	t.Helper()

	a := &annexBSamples{}

	var pending []byte

	for _, nal := range rawNALs(data) {
		typ := NALType(nal[0] & 31)

		if inConfig && (typ == NALSPS || typ == NALPPS) {
			a.config = append(append(a.config, 0, 0, 0, 1), nal...)

			continue
		}

		pending = append(append(pending, 0, 0, 1), nal...)

		if typ.IsVCL() {
			a.data = append(a.data, pending)
			a.keys = append(a.keys, typ == NALSliceIDR)
			pending = nil
		}
	}

	return a
}

func TestVideoAnnexB(t *testing.T) {
	data, err := os.ReadFile(filepath.Join("testdata", "b_pyramid.264"))
	if err != nil {
		t.Fatal(err)
	}

	want := annexBPictures(t, "b_pyramid.264")

	for _, inConfig := range []bool{false, true} {
		s := splitPictures(t, data, inConfig)
		if len(s.data) != len(want) {
			t.Fatalf("%d samples for %d pictures: the seed must have one slice per picture", len(s.data), len(want))
		}

		times, _ := decodeCounted(t, s, want)

		for i := range times {
			if times[i] != time.Duration(i)*40*time.Millisecond {
				t.Fatalf("parameter sets in the config %v: times %v", inConfig, times)
			}
		}

		seekAll(t, s)
	}

	gaps := splitPictures(t, data, false)
	for _, at := range []int{0, 5} {
		gaps.data = slices.Insert(gaps.data, at, []byte{})
		gaps.keys = slices.Insert(gaps.keys, at, false)
	}

	decodeCounted(t, gaps, want)

	avi := openAVI(t, filepath.Join("testdata", "video", "annexb.avi")).Video()
	decodeCounted(t, avi, want)
	seekAll(t, avi)

	if _, err := NewVideo(&annexBSamples{data: [][]byte{{1, 2, 3}}, keys: []bool{true}}); !errors.Is(err, ErrUnsupported) {
		t.Errorf("a sample that is neither Annex B nor configured: %v", err)
	}
}

type countedSamples struct {
	Samples
	times, reads int
}

func (c *countedSamples) SampleTime(i int) (time.Duration, bool) {
	c.times++

	return c.Samples.SampleTime(i)
}

func (c *countedSamples) SampleData(i int, buf []byte) ([]byte, []byte, error) {
	c.reads++

	return c.Samples.SampleData(i, buf)
}

func annexBPictures(t *testing.T, name string) [][]byte {
	t.Helper()

	data, err := os.ReadFile(filepath.Join("testdata", name))
	if err != nil {
		t.Fatal(err)
	}

	var d Decoder

	var pics [][]byte

	for _, nal := range SplitAnnexB(data) {
		out, err := d.DecodeNAL(nal)
		if err != nil {
			t.Fatal(err)
		}

		for _, p := range out {
			pics = append(pics, shownPlanes(p))
		}
	}

	for _, p := range d.Flush() {
		pics = append(pics, shownPlanes(p))
	}

	return pics
}

func decodeCounted(t *testing.T, s Samples, want [][]byte) ([]time.Duration, *countedSamples) {
	t.Helper()

	counted := &countedSamples{Samples: s}

	v, err := NewVideo(counted)
	if err != nil {
		t.Fatal(err)
	}

	var times []time.Duration

	for {
		p, pts, err := v.Next()
		if err == io.EOF {
			break
		}

		if err != nil {
			t.Fatal(err)
		}

		if n := len(times); n >= len(want) || !bytes.Equal(shownPlanes(p), want[n]) {
			t.Fatalf("picture %d differs from the elementary stream", n)
		}

		times = append(times, pts)
	}

	if len(times) != len(want) || counted.times != len(times) {
		t.Fatalf("%d pictures of %d, %d presentation times taken", len(times), len(want), counted.times)
	}

	return times, counted
}

func TestVideoFieldSamples(t *testing.T) {
	track := openMP4(t, filepath.Join("testdata", "video", "paff.mp4")).Video()

	if n := track.Len(); n != 7 {
		t.Fatalf("%d samples, want one per field or frame, 7", n)
	}

	times, _ := decodeCounted(t, track, annexBPictures(t, "paff_mbaff_b.264"))

	for i := 1; i < len(times); i++ {
		if times[i] <= times[i-1] {
			t.Errorf("presentation times %v are not increasing", times)

			break
		}
	}
}

func TestVideoStickyError(t *testing.T) {
	data, err := os.ReadFile(filepath.Join("testdata", "video", "progressive.mp4"))
	if err != nil {
		t.Fatal(err)
	}

	f, err := mp4.Open(bytes.NewReader(data), int64(len(data)))
	if err != nil {
		t.Fatal(err)
	}

	s := f.Video().Info(3)
	copy(data[s.Offset:], []byte{0x7f, 0xff, 0xff, 0xff})

	counted := &countedSamples{Samples: f.Video()}

	v, err := NewVideo(counted)
	if err != nil {
		t.Fatal(err)
	}

	var first error

	for range 64 {
		if _, _, err := v.Next(); err != nil {
			first = err

			break
		}
	}

	if !errors.Is(first, ErrInvalid) {
		t.Fatalf("a corrupt NAL length: %v", first)
	}

	reads := counted.reads

	if _, _, err := v.Next(); err != first || counted.reads != reads {
		t.Errorf("after an error Next returned %v and read %d more samples", err, counted.reads-reads)
	}
}

func box(typ string, parts ...[]byte) []byte {
	payload := bytes.Join(parts, nil)

	b := binary.BigEndian.AppendUint32(nil, uint32(8+len(payload)))

	return append(append(b, typ...), payload...)
}

func u32s(v ...uint32) []byte {
	var b []byte
	for _, x := range v {
		b = binary.BigEndian.AppendUint32(b, x)
	}

	return b
}

func u16s(v ...uint16) []byte {
	var b []byte
	for _, x := range v {
		b = binary.BigEndian.AppendUint16(b, x)
	}

	return b
}

func visualEntry(typ string, children ...[]byte) []byte {
	head := append(make([]byte, 6), u16s(1)...)
	head = append(head, make([]byte, 16)...)
	head = append(head, u16s(64, 48)...)
	head = append(head, make([]byte, 50)...)

	return box(typ, append(head, bytes.Join(children, nil)...))
}

func selfDref() []byte {
	return box("dref", u32s(0, 1), box("url ", u32s(1)))
}

func movie(entries [][]byte, tables ...[]byte) []byte {
	return box("moov",
		box("mvhd", u32s(0, 0, 0, 1000, 0)),
		box("trak",
			box("tkhd", u32s(0, 0, 0, 1)),
			box("mdia",
				box("mdhd", u32s(0, 0, 0, 1000, 0), u16s(0, 0)),
				box("hdlr", u32s(0, 0), []byte("vide")),
				box("minf",
					box("dinf", selfDref()),
					box("stbl", append([][]byte{box("stsd", u32s(0, uint32(len(entries))), bytes.Join(entries, nil))}, tables...)...)))))
}

func openMP4Bytes(t *testing.T, b []byte) *mp4.File {
	t.Helper()

	f, err := mp4.Open(bytes.NewReader(b), int64(len(b)))
	if err != nil {
		t.Fatal(err)
	}

	return f
}

func rawNALs(data []byte) [][]byte {
	var nals [][]byte

	start := -1

	for i := 0; i+2 < len(data); i++ {
		if data[i] != 0 || data[i+1] != 0 || data[i+2] != 1 {
			continue
		}

		if start >= 0 {
			end := i
			for end > start && data[end-1] == 0 {
				end--
			}

			nals = append(nals, data[start:end])
		}

		start = i + 3
		i += 2
	}

	if start >= 0 {
		nals = append(nals, data[start:])
	}

	return nals
}

func avcFile(t *testing.T, path string, groups [][]int, entries int) []byte {
	t.Helper()

	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}

	var sps, pps []byte

	var slices [][]byte

	var pending []byte

	for _, n := range rawNALs(data) {
		switch n[0] & 31 {
		case 7:
			if sps == nil {
				sps = n
			}
		case 8:
			if pps == nil {
				pps = n
			}
		}

		pending = append(binary.BigEndian.AppendUint32(pending, uint32(len(n))), n...)

		if t := n[0] & 31; t == 1 || t == 5 {
			slices = append(slices, pending)
			pending = nil
		}
	}

	avcc := append([]byte{1, sps[1], sps[2], sps[3], 0xff, 0xe1}, u16s(uint16(len(sps)))...)
	avcc = append(append(avcc, sps...), 1)
	avcc = append(append(avcc, u16s(uint16(len(pps)))...), pps...)

	var media, sizes, stsc []byte

	for i, g := range groups {
		var s []byte
		for _, k := range g {
			s = append(s, slices[k]...)
		}

		media = append(media, s...)
		sizes = append(sizes, u32s(uint32(len(s)))...)
		stsc = append(stsc, u32s(uint32(i+1), 1, uint32(i%entries+1))...)
	}

	var stsd [][]byte
	for range entries {
		stsd = append(stsd, visualEntry("avc1", box("avcC", avcc)))
	}

	build := func(at uint32) []byte {
		var chunks []byte

		off := at
		for _, g := range groups {
			chunks = append(chunks, u32s(off)...)

			for _, k := range g {
				off += uint32(len(slices[k]))
			}
		}

		return movie(stsd,
			box("stts", u32s(0, 1, uint32(len(groups)), 40)),
			box("stsc", u32s(0, uint32(len(groups))), stsc),
			box("stsz", u32s(0, 0, uint32(len(groups))), sizes),
			box("stco", u32s(0, uint32(len(groups))), chunks))
	}

	at := uint32(len(build(0)) + 8)

	return append(build(at), box("mdat", media)...)
}

func TestVideoFieldLayouts(t *testing.T) {
	want := annexBPictures(t, "paff_mbaff_b.264")

	cases := []struct {
		name    string
		groups  [][]int
		entries int
	}{
		{"a sample per field", [][]int{{0}, {1}, {2}, {3}, {4}, {5}, {6}}, 1},
		{"a sample per frame", [][]int{{0}, {1, 2}, {3, 4}, {5}, {6}}, 1},
		{"alternating sample entries", [][]int{{0}, {1, 2}, {3, 4}, {5}, {6}}, 2},
	}

	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			f := openMP4Bytes(t, avcFile(t, filepath.Join("testdata", "paff_mbaff_b.264"), c.groups, c.entries))
			decodeCounted(t, f.Video(), want)
		})
	}
}

func TestVideoRedundantSlices(t *testing.T) {
	want := annexBPictures(t, "p_cavlc.264")

	var groups [][]int
	for i := range len(want) {
		groups = append(groups, []int{2 * i, 2*i + 1})
	}

	f := openMP4Bytes(t, avcFile(t, filepath.Join("testdata", "video", "redundant_cavlc.264"), groups, 1))
	decodeCounted(t, f.Video(), want)
}

func TestVideoRefusals(t *testing.T) {
	tables := [][]byte{
		box("stts", u32s(0, 1, 1, 40)),
		box("stsc", u32s(0, 1, 1, 1, 1)),
		box("stsz", u32s(0, 4, 1)),
		box("stco", u32s(0, 1, 8)),
	}

	enc := openMP4Bytes(t, append(box("mdat", []byte("data")), movie([][]byte{visualEntry("encv", box("avcC", []byte{1, 100, 0, 30, 0xff, 0xe0, 0}))}, tables...)...))

	if _, err := NewVideo(enc.Video()); !errors.Is(err, mp4.ErrUnsupported) {
		t.Errorf("decoding an encrypted entry: %v", err)
	}

	bad := openMP4Bytes(t, append(box("mdat", []byte("data")), movie([][]byte{visualEntry("avc1", box("avcC", []byte{2}))}, tables...)...))

	if _, err := NewVideo(bad.Video()); !errors.Is(err, ErrUnsupported) {
		t.Errorf("decoding with a bad avcC: %v", err)
	}

	w := openMKV(t, filepath.Join("testdata", "video", "opus.webm"))

	if _, err := NewVideo(w.Video()); !errors.Is(err, ErrUnsupported) {
		t.Errorf("decoding a file without video: %v", err)
	}

	if _, err := NewVideo(w.Tracks[0]); !errors.Is(err, ErrUnsupported) {
		t.Errorf("decoding an Opus track: %v", err)
	}
}

type shownPicture struct {
	at  time.Duration
	sum [16]byte
}

func linearPictures(t *testing.T, s Samples, threads int) []shownPicture {
	t.Helper()

	v, err := NewVideo(s)
	if err != nil {
		t.Fatal(err)
	}

	v.Decoder.Threads = threads

	var out []shownPicture

	for {
		p, at, err := v.Next()
		if err == io.EOF {
			return out
		}

		if err != nil {
			t.Fatal(err)
		}

		out = append(out, shownPicture{at, md5.Sum(shownPlanes(p))})
		p.Release()
	}
}

func seekAll(t *testing.T, track Samples) {
	t.Helper()

	for _, threads := range []int{1, 4} {
		all := linearPictures(t, track, threads)

		targets := []time.Duration{all[0].at - time.Second, all[len(all)-1].at + time.Second}

		for i, p := range all {
			targets = append(targets, p.at, p.at+time.Millisecond)

			if i > 0 {
				targets = append(targets, (all[i-1].at+p.at)/2)
			}
		}

		rng := rand.New(rand.NewPCG(uint64(len(all)), uint64(threads)))
		rng.Shuffle(len(targets), func(i, j int) { targets[i], targets[j] = targets[j], targets[i] })

		v, err := NewVideo(track)
		if err != nil {
			t.Fatal(err)
		}

		v.Decoder.Threads = threads

		for _, at := range targets {
			if err := v.Seek(at); err != nil {
				t.Fatal(err)
			}

			from := sort.Search(len(all), func(i int) bool { return all[i].at >= at })

			for k := from; k < min(from+3, len(all)); k++ {
				p, got, err := v.Next()
				if err != nil {
					t.Fatalf("%d threads, seek to %v, picture %d: %v", threads, at, k-from, err)
				}

				if got != all[k].at {
					t.Fatalf("%d threads, seek to %v: picture at %v, want %v", threads, at, got, all[k].at)
				}

				if sum := md5.Sum(shownPlanes(p)); sum != all[k].sum {
					t.Fatalf("%d threads, seek to %v: picture at %v differs from a decode from the start", threads, at, got)
				}

				p.Release()
			}

			if from == len(all) {
				if _, _, err := v.Next(); err != io.EOF {
					t.Fatalf("%d threads, seek past the end to %v: %v, want io.EOF", threads, at, err)
				}
			}
		}
	}
}

func TestVideoSeek(t *testing.T) {
	for _, path := range videoFiles(t, ".mp4") {
		t.Run(filepath.Base(path), func(t *testing.T) {
			seekAll(t, openMP4(t, path).Video())
		})
	}

	for _, name := range []string{"progressive.mkv", "seek_open.mkv", "audio_video.mkv", "paff.mkv"} {
		t.Run(name, func(t *testing.T) {
			seekAll(t, openMKV(t, filepath.Join("testdata", "video", name)).Video())
		})
	}
}

func TestVideoMKVMatchesMP4(t *testing.T) {
	sources := map[string]string{
		"progressive.mkv": "progressive.mp4",
		"live.mkv":        "progressive.mp4",
		"paff.mkv":        "paff.mp4",
		"seek_open.mkv":   "seek_open.mp4",
		"audio_video.mkv": "seek_closed.mp4",
	}

	for name, source := range sources {
		t.Run(name, func(t *testing.T) {
			m := openMP4(t, filepath.Join("testdata", "video", source)).Video()
			f := openMKV(t, filepath.Join("testdata", "video", name)).Video()

			for _, threads := range []int{1, 4} {
				want := linearPictures(t, m, threads)
				got := linearPictures(t, f, threads)

				if len(got) != len(want) || len(got) == 0 {
					t.Fatalf("%d threads: %d pictures, want %d", threads, len(got), len(want))
				}

				for i := range got {
					if got[i].sum != want[i].sum || got[i].at-got[0].at != want[i].at-want[0].at {
						t.Fatalf("%d threads, picture %d: at %v, want %v from the first, or different", threads, i,
							got[i].at-got[0].at, want[i].at-want[0].at)
					}
				}
			}
		})
	}
}

func exerciseVideo(data []byte) {
	var tracks []Samples

	if f, err := mp4.Open(bytes.NewReader(data), int64(len(data))); err == nil && f.Video() != nil {
		tracks = append(tracks, f.Video())
	}

	if f, err := mkv.Open(bytes.NewReader(data), int64(len(data))); err == nil && f.Video() != nil {
		tracks = append(tracks, f.Video())
	}

	if f, err := flv.Open(bytes.NewReader(data), int64(len(data))); err == nil && f.Video() != nil {
		tracks = append(tracks, f.Video())
	}

	for _, s := range tracks {
		v, err := NewVideo(s)
		if err != nil {
			continue
		}

		v.Decoder.Threads = 1

		for range 64 {
			if _, _, err := v.Next(); err != nil {
				break
			}
		}
	}
}

func TestVideoTruncated(t *testing.T) {
	for _, path := range slices.Concat(videoFiles(t, ".mp4"), videoFiles(t, ".mkv"), videoFiles(t, ".flv")) {
		data, err := os.ReadFile(path)
		if err != nil {
			t.Fatal(err)
		}

		for n := 0; n < len(data); n += 37 {
			exerciseVideo(data[:n])
		}
	}
}

func FuzzVideo(f *testing.F) {
	for _, path := range slices.Concat(videoFiles(f, ".mp4"), videoFiles(f, ".mkv"), videoFiles(f, ".flv")) {
		data, err := os.ReadFile(path)
		if err != nil {
			f.Fatal(err)
		}

		f.Add(data)
	}

	f.Fuzz(func(t *testing.T, data []byte) {
		exerciseVideo(data)
	})
}
