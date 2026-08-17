package avc

import (
	"math/rand/v2"
	"testing"
	"unsafe"
)

type cabacEncoder struct {
	pStateIdx [1024]int32
	valMPS    [1024]int32

	codILow         uint32
	codIRange       uint32
	firstBitFlag    bool
	bitsOutstanding int

	buf  []byte
	nbit int
}

func (e *cabacEncoder) initContexts(initType int, sliceQPY int32) {
	qp := sliceQPY
	if qp < 0 {
		qp = 0
	}

	if qp > 51 {
		qp = 51
	}

	for i := range 1024 {
		m, n := int32(cabacInit[initType][i][0]), int32(cabacInit[initType][i][1])

		pre := ((m * qp) >> 4) + n
		if pre < 1 {
			pre = 1
		}

		if pre > 126 {
			pre = 126
		}

		if pre <= 63 {
			e.pStateIdx[i] = 63 - pre
			e.valMPS[i] = 0
		} else {
			e.pStateIdx[i] = pre - 64
			e.valMPS[i] = 1
		}
	}
}

func (e *cabacEncoder) init() {
	e.codILow = 0
	e.codIRange = 510
	e.firstBitFlag = true
	e.bitsOutstanding = 0
}

func (e *cabacEncoder) writeBit(b uint32) {
	if e.nbit%8 == 0 {
		e.buf = append(e.buf, 0)
	}

	if b != 0 {
		e.buf[e.nbit/8] |= 1 << (7 - e.nbit%8)
	}

	e.nbit++
}

func (e *cabacEncoder) putBit(b uint32) {
	if e.firstBitFlag {
		e.firstBitFlag = false
	} else {
		e.writeBit(b)
	}

	for e.bitsOutstanding > 0 {
		e.writeBit(1 - b)
		e.bitsOutstanding--
	}
}

func (e *cabacEncoder) renorm() {
	for e.codIRange < 256 {
		switch {
		case e.codILow < 256:
			e.putBit(0)
		case e.codILow >= 512:
			e.codILow -= 512
			e.putBit(1)
		default:
			e.codILow -= 256
			e.bitsOutstanding++
		}

		e.codIRange <<= 1
		e.codILow <<= 1
	}
}

func (e *cabacEncoder) decision(ctxIdx int, binVal uint32) {
	q := e.codIRange >> 6 & 3
	lps := uint32(rangeTabLPS[e.pStateIdx[ctxIdx]][q])

	e.codIRange -= lps

	if binVal != uint32(e.valMPS[ctxIdx]) {
		e.codILow += e.codIRange
		e.codIRange = lps

		if e.pStateIdx[ctxIdx] == 0 {
			e.valMPS[ctxIdx] = 1 - e.valMPS[ctxIdx]
		}

		e.pStateIdx[ctxIdx] = int32(transIdxLPS[e.pStateIdx[ctxIdx]])
	} else {
		e.pStateIdx[ctxIdx] = int32(transIdxMPS[e.pStateIdx[ctxIdx]])
	}

	e.renorm()
}

func (e *cabacEncoder) bypass(binVal uint32) {
	e.codILow <<= 1

	if binVal != 0 {
		e.codILow += e.codIRange
	}

	switch {
	case e.codILow >= 1024:
		e.putBit(1)
		e.codILow -= 1024
	case e.codILow < 512:
		e.putBit(0)
	default:
		e.codILow -= 512
		e.bitsOutstanding++
	}
}

func (e *cabacEncoder) terminate(binVal uint32) {
	e.codIRange -= 2

	if binVal != 0 {
		e.codILow += e.codIRange
		e.flush()

		return
	}

	e.renorm()
}

func (e *cabacEncoder) flush() {
	e.codIRange = 2
	e.renorm()
	e.putBit(e.codILow >> 9 & 1)
	e.writeBit(e.codILow >> 8 & 1)
	e.writeBit(1)

	for e.nbit%8 != 0 {
		e.writeBit(0)
	}
}

type binOp struct {
	kind   int
	ctxIdx int
	val    uint32
}

const (
	opDecision = iota
	opBypass
	opTerminate
)

func TestCABACRoundTrip(t *testing.T) {
	r := rand.New(rand.NewPCG(3, 5))

	for initType := range 4 {
		for _, qp := range []int32{0, 7, 18, 26, 33, 40, 51} {
			for range 24 {
				ops := make([]binOp, 1+r.IntN(400))

				for i := range ops {
					switch r.IntN(16) {
					case 0:
						ops[i] = binOp{kind: opBypass, val: uint32(r.IntN(2))}
					case 1:
						ops[i] = binOp{kind: opTerminate}
					default:
						ops[i] = binOp{
							kind:   opDecision,
							ctxIdx: r.IntN(1024),
							val:    uint32(r.IntN(2)),
						}
					}
				}

				roundTrip(t, initType, qp, ops)
			}
		}
	}
}

func roundTrip(t *testing.T, initType int, qp int32, ops []binOp) {
	t.Helper()

	var e cabacEncoder

	e.initContexts(initType, qp)
	e.init()

	for _, op := range ops {
		switch op.kind {
		case opDecision:
			e.decision(op.ctxIdx, op.val)
		case opBypass:
			e.bypass(op.val)
		case opTerminate:
			e.terminate(0)
		}
	}

	e.terminate(1)

	var c cabac

	c.initContexts(initType, qp)
	c.init(e.buf)

	for i, op := range ops {
		var got uint32

		switch op.kind {
		case opDecision:
			got = c.decision(op.ctxIdx)
		case opBypass:
			got = c.bypass()
		case opTerminate:
			got = c.terminate()
		}

		if got != op.val {
			t.Fatalf("initType %d qp %d: bin %d of %d decoded %d, encoded %d",
				initType, qp, i, len(ops), got, op.val)
		}
	}

	if c.terminate() != 1 {
		t.Fatalf("initType %d qp %d: end of slice not signalled", initType, qp)
	}

	if c.err {
		t.Fatalf("initType %d qp %d: decoder ran past the end", initType, qp)
	}
}

func TestInitState(t *testing.T) {
	var c cabac

	for initType := range 4 {
		for qp := int32(0); qp <= 51; qp++ {
			c.initContexts(initType, qp)

			for i := range 1024 {
				m, n := int32(cabacInit[initType][i][0]), int32(cabacInit[initType][i][1])

				pre := ((m * qp) >> 4) + n
				if pre < 1 {
					pre = 1
				}

				if pre > 126 {
					pre = 126
				}

				var pState, valMPS int32

				if pre <= 63 {
					pState, valMPS = 63-pre, 0
				} else {
					pState, valMPS = pre-64, 1
				}

				want := uint8(pState)<<1 | uint8(valMPS)
				if c.state[i] != want {
					t.Fatalf("initType %d qp %d ctx %d: state %d, want %d (preCtxState %d)",
						initType, qp, i, c.state[i], want, pre)
				}
			}
		}
	}
}

// TestCABACLayout guards the offsets the cabac_*.s files hold as constants.
func TestCABACLayout(t *testing.T) {
	var (
		c cabac
		p cabacTables
	)

	if unsafe.Sizeof(c.pos) != 8 {
		t.Skip("the assembly is 64-bit only")
	}

	for _, f := range []struct {
		name string
		got  uintptr
		want uintptr
	}{
		{"cabac.state", unsafe.Offsetof(c.state), 0},
		{"cabac.codIRange", unsafe.Offsetof(c.codIRange), 1024},
		{"cabac.codIOffset", unsafe.Offsetof(c.codIOffset), 1028},
		{"cabac.data", unsafe.Offsetof(c.data), 1032},
		{"cabac.pos", unsafe.Offsetof(c.pos), 1056},
		{"cabac.err", unsafe.Offsetof(c.err), 1064},
		{"cabacTables.lpsRange", unsafe.Offsetof(p.lpsRange), 0},
		{"cabacTables.stateNext", unsafe.Offsetof(p.stateNext), 512},
		{"cabacTables.normShift", unsafe.Offsetof(p.normShift), 768},
	} {
		if f.got != f.want {
			t.Errorf("%s is at %d, the assembly reads %d", f.name, f.got, f.want)
		}
	}
}

// sigBlock is one significance map, as the category that carries it.
type sigBlock struct {
	cat      int
	field    int
	maxCoeff int
	sigTab   *[63]uint8
	lastTab  *[63]uint8
}

func sigBlocks() []sigBlock {
	var blocks []sigBlock

	for field := range 2 {
		blocks = append(blocks,
			sigBlock{0, field, 16, &coeffInc, &coeffInc},
			sigBlock{1, field, 15, &coeffInc, &coeffInc},
			sigBlock{2, field, 16, &coeffInc, &coeffInc},
			sigBlock{3, field, 4, &chromaDCInc[0], &chromaDCInc[0]},
			sigBlock{3, field, 8, &chromaDCInc[1], &chromaDCInc[1]},
			sigBlock{4, field, 15, &coeffInc, &coeffInc},
			sigBlock{5, field, 64, &sigCoeffOffset8x8[field], &lastCoeffOffset8x8},
		)
	}

	return blocks
}

// encodeSignificance writes the bins 9.3.2.3 reads for the given map.
func encodeSignificance(e *cabacEncoder, b sigBlock, sig []uint8, numCoeff int) {
	sigBase := int(sigCoeffOffset[b.field][b.cat])
	lastBase := int(lastCoeffOffset[b.field][b.cat])

	for i := 0; i < numCoeff-1; i++ {
		e.decision(sigBase+int(b.sigTab[i]), uint32(sig[i]))

		if sig[i] != 0 {
			e.decision(lastBase+int(b.lastTab[i]), 0)
		}
	}

	if numCoeff < b.maxCoeff {
		e.decision(sigBase+int(b.sigTab[numCoeff-1]), 1)
		e.decision(lastBase+int(b.lastTab[numCoeff-1]), 1)
	}
}

func TestSignificanceASM(t *testing.T) {
	if significanceAsm == nil {
		t.Skip("built without assembly")
	}

	r := rand.New(rand.NewPCG(17, 23))

	for _, b := range sigBlocks() {
		for _, qp := range []int32{0, 12, 26, 39, 51} {
			for range 64 {
				var (
					sig      [64]uint8
					numCoeff = 1 + r.IntN(b.maxCoeff)
				)

				for i := range numCoeff - 1 {
					sig[i] = uint8(r.IntN(2))
				}

				sig[numCoeff-1] = 1

				var e cabacEncoder

				e.initContexts(0, qp)
				e.init()
				encodeSignificance(&e, b, sig[:], numCoeff)
				e.terminate(1)

				for _, n := range []int{len(e.buf), len(e.buf) / 2, 2, 1, 0} {
					if n > len(e.buf) {
						continue
					}

					checkSignificance(t, b, qp, e.buf[:n])
				}
			}
		}
	}
}

func checkSignificance(t *testing.T, b sigBlock, qp int32, data []byte) {
	t.Helper()

	sigBase := int(sigCoeffOffset[b.field][b.cat])
	lastBase := int(lastCoeffOffset[b.field][b.cat])

	var start cabac

	start.initContexts(0, qp)
	start.init(data)

	var (
		want, got cabac
		wantSig   [64]uint8
		gotSig    [64]uint8
	)

	want = start
	got = start

	wantN := want.significance(&wantSig, sigBase, lastBase, b.sigTab, b.lastTab, b.maxCoeff)
	gotN := significanceAsm(&got, &gotSig, sigBase, lastBase, b.sigTab, b.lastTab, b.maxCoeff)

	at := func(format string, args ...any) {
		t.Helper()
		t.Fatalf("cat %d field %d qp %d over %d bytes: "+format,
			append([]any{b.cat, b.field, qp, len(data)}, args...)...)
	}

	switch {
	case gotN != wantN:
		at("numCoeff %d, want %d", gotN, wantN)
	case gotSig != wantSig:
		at("map %v, want %v", gotSig, wantSig)
	case got.codIRange != want.codIRange:
		at("codIRange %d, want %d", got.codIRange, want.codIRange)
	case got.codIOffset != want.codIOffset:
		at("codIOffset %d, want %d", got.codIOffset, want.codIOffset)
	case got.pos != want.pos:
		at("pos %d, want %d", got.pos, want.pos)
	case got.err != want.err:
		at("err %v, want %v", got.err, want.err)
	case got.state != want.state:
		at("context states differ")
	}
}

func encodeBypassEGk(e *cabacEncoder, v int32) {
	k := 0
	for v >= 1<<k {
		e.bypass(1)
		v -= 1 << k
		k++
	}

	e.bypass(0)

	for k > 0 {
		k--
		e.bypass(uint32(v >> k & 1))
	}
}

func encodeLevels(e *cabacEncoder, cat, gt1 int, sig *[64]uint8, numCoeff int, levels *[64]int32) {
	absBase := int(coeffAbsLevelOffset[cat])
	node := 0

	for i := numCoeff - 1; i >= 0; i-- {
		if sig[i] == 0 {
			continue
		}

		m := levels[i]
		if m < 0 {
			m = -m
		}
		m--

		first := uint32(0)
		if m != 0 {
			first = 1
		}
		e.decision(absBase+int(coeffAbsLevel1Ctx[node]), first)

		if first != 0 {
			ctx := absBase + int(coeffAbsLevelGt1Ctx[gt1][node])
			v := int32(1)
			for v < 14 && v < m {
				e.decision(ctx, 1)
				v++
			}
			if v < 14 {
				e.decision(ctx, 0)
			} else {
				encodeBypassEGk(e, m-v)
			}
		}

		node = int(levelTransition[first][node])

		if levels[i] < 0 {
			e.bypass(1)
		} else {
			e.bypass(0)
		}
	}
}

func decodeLevels(c *cabac, dst *[64]int32, scan *[64]uint8, sig *[64]uint8, numCoeff, absBase, gt1 int) {
	node := 0

	for i := numCoeff - 1; i >= 0; i-- {
		if sig[i] == 0 {
			continue
		}

		m := int32(0)
		if c.decision(absBase+int(coeffAbsLevel1Ctx[node])) != 0 {
			m = 1
			ctx := absBase + int(coeffAbsLevelGt1Ctx[gt1][node])

			for m < 14 && c.decision(ctx) != 0 {
				m++
			}

			if m == 14 {
				m += bypassEGk(c, 0)
			}

			node = int(levelTransition[1][node])
		} else {
			node = int(levelTransition[0][node])
		}

		v := m + 1
		if c.bypass() != 0 {
			v = -v
		}

		dst[scan[i]] = v
	}
}

func decodeResidualSequential(c *cabac, dst *[64]int32, scan *[64]uint8, b sigBlock) int {
	var sig [64]uint8

	sigBase := int(sigCoeffOffset[b.field][b.cat])
	lastBase := int(lastCoeffOffset[b.field][b.cat])
	numCoeff := c.significance(&sig, sigBase, lastBase, b.sigTab, b.lastTab, b.maxCoeff)
	gt1 := 0
	if b.cat == 3 {
		gt1 = 1
	}

	decodeLevels(c, dst, scan, &sig, numCoeff, int(coeffAbsLevelOffset[b.cat]), gt1)

	return numCoeff
}

func decodeResidualFused(c *cabac, dst *[64]int32, scan *[64]uint8, b sigBlock) int {
	var sig [64]uint8

	sigBase := int(sigCoeffOffset[b.field][b.cat])
	lastBase := int(lastCoeffOffset[b.field][b.cat])
	numCoeff := b.maxCoeff

	for i := 0; i < numCoeff-1; i++ {
		v := c.decision(sigBase + int(b.sigTab[i]))
		sig[i] = uint8(v)
		if v != 0 && c.decision(lastBase+int(b.lastTab[i])) != 0 {
			numCoeff = i + 1
		}
	}

	sig[numCoeff-1] = 1
	absBase := int(coeffAbsLevelOffset[b.cat])
	gt1 := 0
	if b.cat == 3 {
		gt1 = 1
	}
	node := 0

	for i := numCoeff - 1; i >= 0; i-- {
		if sig[i] == 0 {
			continue
		}

		m := int32(0)
		if c.decision(absBase+int(coeffAbsLevel1Ctx[node])) != 0 {
			m = 1
			ctx := absBase + int(coeffAbsLevelGt1Ctx[gt1][node])
			for m < 14 && c.decision(ctx) != 0 {
				m++
			}
			if m == 14 {
				m += bypassEGk(c, 0)
			}
			node = int(levelTransition[1][node])
		} else {
			node = int(levelTransition[0][node])
		}

		v := m + 1
		if c.bypass() != 0 {
			v = -v
		}
		dst[scan[i]] = v
	}

	return numCoeff
}

func residualScan(b sigBlock, permute bool, r *rand.Rand) [64]uint8 {
	var scan [64]uint8

	switch b.cat {
	case 1, 4:
		copy(scan[:], zigzag4x4[1:])
	case 3:
		if b.maxCoeff == 4 {
			copy(scan[:], chroma420DCScan[:])
		} else {
			copy(scan[:], chroma422DCScan[:])
		}
	case 5:
		copy(scan[:], zigzag8x8[:])
	default:
		copy(scan[:], zigzag4x4[:])
	}

	if permute {
		r.Shuffle(b.maxCoeff, func(i, j int) { scan[i], scan[j] = scan[j], scan[i] })
	}

	return scan
}

func replayResidualPrefix(c *cabac, ops []binOp) {
	for _, op := range ops {
		if op.kind == opDecision {
			c.decision(op.ctxIdx)
		} else {
			c.bypass()
		}
	}
}

func TestResidualCABACScalarFused(t *testing.T) {
	r := rand.New(rand.NewPCG(41, 43))
	magnitudes := [...]int32{1, 2, 3, 14, 15, 16, 127, 2048}
	b := sigBlocks()[0]

	for _, tc := range []struct {
		name  string
		level int32
	}{
		{"m13", 14},
		{"m14", 15},
	} {
		var (
			sig    [64]uint8
			levels [64]int32
		)
		sig[0] = 1
		levels[0] = tc.level
		scan := residualScan(b, false, r)

		var e cabacEncoder
		e.initContexts(0, 26)
		e.init()
		encodeSignificance(&e, b, sig[:], 1)
		encodeLevels(&e, b.cat, 0, &sig, 1, &levels)
		e.terminate(1)
		data := append(append([]byte(nil), e.buf...), make([]byte, 16)...)

		var start cabac
		start.initContexts(0, 26)
		start.init(data)
		want, got := start, start
		var wantDst, gotDst [64]int32
		wantN := decodeResidualFused(&want, &wantDst, &scan, b)
		gotN := wantN
		fused := residualBlock(&got, &gotDst[0], &scan[0], int(sigCoeffOffset[b.field][b.cat]), int(lastCoeffOffset[b.field][b.cat]), b.sigTab, b.lastTab, b.maxCoeff, int(coeffAbsLevelOffset[b.cat]), 0)
		if significanceAsm != nil && !fused {
			t.Fatalf("%s: fused residual path was not selected", tc.name)
		}
		if !fused {
			gotN = decodeResidualFused(&got, &gotDst, &scan, b)
		}
		if want.codIRange == 0 || want.codIOffset == 0 || want.codIRange == want.codIOffset {
			t.Fatalf("%s: trivial final range/offset %d/%d", tc.name, want.codIRange, want.codIOffset)
		}
		if gotN != wantN || gotDst != wantDst || got.codIRange != want.codIRange ||
			got.codIOffset != want.codIOffset || got.pos != want.pos || got.err != want.err || got.state != want.state {
			t.Fatalf("%s: numCoeff %d/%d dst %v/%v range %d/%d offset %d/%d pos %d/%d err %v/%v state %v",
				tc.name, gotN, wantN, gotDst, wantDst, got.codIRange, want.codIRange,
				got.codIOffset, want.codIOffset, got.pos, want.pos, got.err, want.err, got.state != want.state)
		}
	}

	for _, b := range sigBlocks() {
		for _, qp := range []int32{0, 26, 51} {
			for permute := range 2 {
				for range 24 {
					var (
						sig    [64]uint8
						levels [64]int32
					)
					numCoeff := 1 + r.IntN(b.maxCoeff)
					for i := range numCoeff {
						if i == numCoeff-1 || r.IntN(3) == 0 {
							sig[i] = 1
							v := magnitudes[r.IntN(len(magnitudes))]
							if r.IntN(2) != 0 {
								v = -v
							}
							levels[i] = v
						}
					}

					scan := residualScan(b, permute != 0, r)
					ops := make([]binOp, 1+r.IntN(32))
					for i := range ops {
						if r.IntN(4) == 0 {
							ops[i] = binOp{kind: opBypass, val: uint32(r.IntN(2))}
						} else {
							ops[i] = binOp{kind: opDecision, ctxIdx: r.IntN(1024), val: uint32(r.IntN(2))}
						}
					}

					initType := r.IntN(4)
					var e cabacEncoder
					e.initContexts(initType, qp)
					e.init()
					for _, op := range ops {
						if op.kind == opDecision {
							e.decision(op.ctxIdx, op.val)
						} else {
							e.bypass(op.val)
						}
					}
					encodeSignificance(&e, b, sig[:], numCoeff)
					gt1 := 0
					if b.cat == 3 {
						gt1 = 1
					}
					encodeLevels(&e, b.cat, gt1, &sig, numCoeff, &levels)
					e.terminate(1)

					for _, n := range []int{len(e.buf), len(e.buf) / 2, 1, 0} {
						var start cabac
						start.initContexts(initType, qp)
						start.init(e.buf[:n])
						replayResidualPrefix(&start, ops)

						want, got := start, start
						var wantDst, gotDst [64]int32
						for i := range wantDst {
							wantDst[i] = int32(-4096 - i)
							gotDst[i] = wantDst[i]
						}

						wantN := decodeResidualFused(&want, &wantDst, &scan, b)
						gotN := wantN
						gt1 := 0
						if b.cat == 3 {
							gt1 = 1
						}
						if !residualBlock(&got, &gotDst[0], &scan[0], int(sigCoeffOffset[b.field][b.cat]), int(lastCoeffOffset[b.field][b.cat]), b.sigTab, b.lastTab, b.maxCoeff, int(coeffAbsLevelOffset[b.cat]), gt1) {
							gotN = decodeResidualFused(&got, &gotDst, &scan, b)
						}
						if gotN != wantN || gotDst != wantDst || got.codIRange != want.codIRange ||
							got.codIOffset != want.codIOffset || got.pos != want.pos || got.err != want.err || got.state != want.state {
							t.Fatalf("cat %d field %d qp %d init %d permute %t over %d bytes: numCoeff %d/%d dst %v/%v range %d/%d offset %d/%d pos %d/%d err %v/%v state %v",
								b.cat, b.field, qp, initType, permute != 0, n, gotN, wantN, gotDst, wantDst,
								got.codIRange, want.codIRange, got.codIOffset, want.codIOffset, got.pos, want.pos,
								got.err, want.err, got.state != want.state)
						}

						if n == len(e.buf) && !want.err {
							var expected [64]int32
							for i := range expected {
								expected[i] = int32(-4096 - i)
							}
							for i := range numCoeff {
								if sig[i] != 0 {
									expected[scan[i]] = levels[i]
								}
							}
							if gotDst != expected {
								t.Fatalf("cat %d field %d qp %d init %d permute %t: dst %v, want %v", b.cat, b.field, qp, initType, permute != 0, gotDst, expected)
							}
						}
					}
				}
			}
		}
	}
}

func TestCoeffLevelASM(t *testing.T) {
	r := rand.New(rand.NewPCG(31, 37))
	var scan [64]uint8
	for i := range scan {
		scan[i] = uint8(i)
	}

	for _, cat := range []int{0, 1, 2, 3, 4, 5} {
		maxCoeff := 16
		if cat == 3 {
			maxCoeff = 8
		}
		if cat == 5 {
			maxCoeff = 64
		}

		for _, qp := range []int32{0, 26, 51} {
			for range 32 {
				var (
					sig    [64]uint8
					levels [64]int32
				)
				numCoeff := 1 + r.IntN(maxCoeff)

				for i := range numCoeff {
					if i == numCoeff-1 || r.IntN(3) == 0 {
						sig[i] = 1
						v := int32(1 + r.IntN(2048))
						if r.IntN(2) != 0 {
							v = -v
						}
						levels[i] = v
					}
				}

				var e cabacEncoder
				e.initContexts(0, qp)
				e.init()
				ops := make([]binOp, 1+r.IntN(32))
				for i := range ops {
					ops[i] = binOp{kind: opDecision, ctxIdx: r.IntN(1024), val: uint32(r.IntN(2))}
					if r.IntN(4) == 0 {
						ops[i] = binOp{kind: opBypass, val: uint32(r.IntN(2))}
					}
					if ops[i].kind == opDecision {
						e.decision(ops[i].ctxIdx, ops[i].val)
					} else {
						e.bypass(ops[i].val)
					}
				}
				gt1 := 0
				if cat == 3 {
					gt1 = 1
				}
				encodeLevels(&e, cat, gt1, &sig, numCoeff, &levels)
				e.terminate(1)

				for _, n := range []int{len(e.buf), len(e.buf) / 2} {
					if n < 8 || n > len(e.buf) {
						continue
					}

					var start cabac
					start.initContexts(0, qp)
					start.init(e.buf[:n])
					for _, op := range ops {
						if op.kind == opDecision {
							start.decision(op.ctxIdx)
						} else {
							start.bypass()
						}
					}
					want, got := start, start
					var wantDst, gotDst [64]int32
					absBase := int(coeffAbsLevelOffset[cat])
					decodeLevels(&want, &wantDst, &scan, &sig, numCoeff, absBase, gt1)
					if want.err {
						continue
					}
					if !coeffLevel(&got, &gotDst[0], &scan[0], &sig, numCoeff, absBase, gt1) {
						t.Skip("built without assembly")
					}

					if gotDst != wantDst || got.codIRange != want.codIRange || got.codIOffset != want.codIOffset ||
						got.pos != want.pos || got.err != want.err || got.state != want.state {
						t.Fatalf("cat %d qp %d over %d bytes: dst %v want %v range %d/%d offset %d/%d pos %d/%d err %v/%v state %v sig %v levels %v",
							cat, qp, n, gotDst, wantDst, got.codIRange, want.codIRange, got.codIOffset,
							want.codIOffset, got.pos, want.pos, got.err, want.err, got.state != want.state, sig, levels)
					}
				}
			}
		}
	}
}

func TestInitStateClipsQP(t *testing.T) {
	var lo, hi, at0, at51 cabac

	lo.initContexts(0, -12)
	at0.initContexts(0, 0)
	hi.initContexts(0, 87)
	at51.initContexts(0, 51)

	if lo.state != at0.state {
		t.Error("a negative slice quantiser did not clip to 0")
	}

	if hi.state != at51.state {
		t.Error("a slice quantiser above 51 did not clip to 51")
	}
}
