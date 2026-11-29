## h264
[![Status](https://github.com/gen2brain/h264/actions/workflows/test.yml/badge.svg)](https://github.com/gen2brain/h264/actions)
[![Go Reference](https://pkg.go.dev/badge/github.com/gen2brain/h264.svg)](https://pkg.go.dev/github.com/gen2brain/h264)

[H.264/AVC](https://en.wikipedia.org/wiki/Advanced_Video_Coding) video decoder in pure Go. No CGo, no dependencies.

### Usage

Decode a raw H.264 stream:

```go
var d avc.Decoder

for _, nal := range avc.SplitAnnexB(data) {
    pics, err := d.DecodeNAL(nal)
    ...
}

pics := d.Flush()
```

Decode the video track of an MP4, Matroska or FLV file, opened with [demux](https://github.com/gen2brain/demux):

```go
f, err := mp4.Open(r, size) // or mkv.Open, flv.Open
v, err := avc.NewVideo(f.Video())

for {
    pic, pts, err := v.Next()
    ...
}
```

Pictures come back in display order.

### Supported

- Baseline, Main and High profiles
- CAVLC and CABAC, I, P and B slices
- 4:0:0, 4:2:0, 4:2:2 and 4:4:4, 8 to 14 bits
- Interlaced video, PAFF and MBAFF

### License

MIT, see [LICENSE](LICENSE). The decoder is a port of [rust_h264](https://github.com/roticv/rust_h264).

This is an implementation of a decoder and gives you no rights to the H.264 patents. Distributing or using it may require a licence from the patent holders.
