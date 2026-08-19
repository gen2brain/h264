## h264
[![Status](https://github.com/gen2brain/h264/actions/workflows/test.yml/badge.svg)](https://github.com/gen2brain/h264/actions)
[![Go Reference](https://pkg.go.dev/badge/github.com/gen2brain/h264.svg)](https://pkg.go.dev/github.com/gen2brain/h264)

[H.264/AVC](https://en.wikipedia.org/wiki/Advanced_Video_Coding) video decoder in pure Go.

No CGo, no dependencies.

### Decoding

```go
d := avc.Decoder{}

for _, nal := range avc.SplitAnnexB(data) {
    pics, err := d.DecodeNAL(nal)
    ...
}
```

`SplitAVCC` handles the length-prefixed framing used inside MP4 and MKV. Pictures come back in
display order.

### Supported

Monochrome, 4:2:0, 4:2:2 and 4:4:4 at 8 to 14 bits, including separately coded colour planes.
Baseline through High 4:4:4 Predictive, CAVLC and CABAC, I/P/B slices, all partition shapes,
spatial and temporal direct, weighted and implicit bi-prediction, long-term references, MMCO, all
three POC types, 8x8 transform, scaling lists, PCM, constrained intra, multiple slices,
deblocking, PAFF and MBAFF.

### License

MIT, in [LICENSE](LICENSE). The decoder is a port of the pure-Rust
[rust_h264](https://github.com/roticv/rust_h264) decoder and carries its notice.

This project is an implementation of a decoder. It gives you no special rights on the H.264
patents. H.264 is covered by patents held by a pool and by unpooled holders; if you distribute
or use this software you may need a licence from them.
