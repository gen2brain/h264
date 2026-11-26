package avc

import (
	"runtime"
	"sync"
	"sync/atomic"
)

// progress is how much of a picture a later one may read. rows counts the luma
// rows of the frame that 8.7 has finished, one count per field parity, so that
// a picture coded as two fields publishes each of them on its own.
type progress struct {
	rows [2]atomic.Int64

	decoded [2]atomic.Int64

	mu   sync.Mutex
	cond *sync.Cond

	bad bool
}

const progressDone = 1 << 30

func newProgress() *progress {
	p := &progress{}
	p.cond = sync.NewCond(&p.mu)

	return p
}

// publish records that every row below rows is final for one parity, or for
// both when the picture is coded as a frame.
func (p *progress) publish(parity, rows int) {
	p.raise(&p.rows, parity, rows)
}

func (p *progress) publishDecoded(parity, rows int) {
	p.raise(&p.decoded, parity, rows)
}

func (p *progress) raise(c *[2]atomic.Int64, parity, rows int) {
	p.mu.Lock()

	switch parity {
	case parFrame:
		raise(&c[0], rows)
		raise(&c[1], rows)
	default:
		raise(&c[parity], rows)
	}

	p.mu.Unlock()
	p.cond.Broadcast()
}

func raise(c *atomic.Int64, rows int) {
	if int64(rows) > c.Load() {
		c.Store(int64(rows))
	}
}

// fail releases everything waiting on a picture that will never arrive.
func (p *progress) fail() {
	p.mu.Lock()
	p.bad = true
	p.mu.Unlock()

	p.cond.Broadcast()
}

// await blocks until one parity has reached rows, reporting false when the
// picture failed and the rows will never come.
func (p *progress) await(slot, rows int) bool {
	return p.awaitOn(&p.rows[slot], rows)
}

func (p *progress) awaitDecoded(slot, rows int) bool {
	return p.awaitOn(&p.decoded[slot], rows)
}

func (p *progress) awaitOn(c *atomic.Int64, rows int) bool {
	if c.Load() >= int64(rows) {
		return true
	}

	p.mu.Lock()
	defer p.mu.Unlock()

	for c.Load() < int64(rows) && !p.bad {
		p.cond.Wait()
	}

	return !p.bad
}

// waitRef blocks until a reference has filtered every row 8.4.2.2 is about to
// read: the partition's own rows moved by the vector, plus the three the
// six-tap filter reaches past them. Edge extension clamps the read to the
// picture, so nothing has to be waited for beyond it.
func (d *Decoder) waitRef(r *refPic, y, h int, mvy int16) {
	if d.waiting {
		d.awaitRef(r, y, h, mvy)
	}
}

func (d *Decoder) awaitRef(r *refPic, y, h int, mvy int16) {
	if r.pic == nil || r.pic.prog == nil {
		return
	}

	rows := max(d.lay.y+y+h+int(mvy>>2)+3, 2)

	if r.parity != parFrame {
		rows *= 2
	}

	rows = d.clampRows(rows)

	if r.parity != parFrame {
		if !r.pic.prog.await(r.parity, rows) {
			d.badRef = true
		}

		return
	}

	for slot := range 2 {
		if !r.pic.prog.await(slot, rows) {
			d.badRef = true
		}
	}
}

type frameBufs struct {
	planeState [3]planeLayer
	mbPos      []mbPoint
	jobs       []sliceJob
}

func (d *Decoder) takeBufs() {
	if d.planeState[0].mbs != nil {
		return
	}

	d.mu.Lock()

	if n := len(d.freeBufs); n > 0 {
		b := d.freeBufs[n-1]
		d.freeBufs = d.freeBufs[:n-1]
		d.mu.Unlock()

		d.planeState, d.mbPos, d.jobs = b.planeState, b.mbPos, b.jobs

		return
	}

	d.mu.Unlock()

	d.planeState, d.mbPos, d.jobs = [3]planeLayer{}, nil, nil
}

func (d *Decoder) dropBufs() frameBufs {
	b := frameBufs{planeState: d.planeState, mbPos: d.mbPos, jobs: d.jobs}

	d.planeState, d.mbPos, d.jobs = [3]planeLayer{}, nil, nil
	d.mbs, d.mvd, d.slices = nil, nil, nil

	return b
}

func (s *stream) putBufs(b frameBufs) {
	for i := range b.jobs {
		b.jobs[i].sps, b.jobs[i].pps = nil, nil
		b.jobs[i].col = colocated{}
		b.jobs[i].h = SliceHeader{}
		clear(b.jobs[i].list)
		clear(b.jobs[i].list1)
	}

	s.mu.Lock()

	if len(s.freeBufs) < 8 {
		s.freeBufs = append(s.freeBufs, b)
	}

	s.mu.Unlock()
}

func (d *Decoder) clampRows(rows int) int {
	return min(rows, int(d.frameMbHeight)*16)
}

func (d *Decoder) waitCol(addr int32) {
	if !d.waiting || d.col.pic == nil || d.col.pic.prog == nil {
		return
	}

	if d.col.pic == d.cur {
		return
	}

	p := d.col.pic.prog

	rows := d.clampRows(d.frameRow(addr, 15) + 17)

	parity := d.col.parity
	if d.col.pic.fieldCoded && d.mbaff && d.mbs[addr].field {
		parity = int(addr % 2)
	}

	if parity != parFrame {
		if !p.awaitDecoded(parity, rows) {
			d.badRef = true
		}

		return
	}

	for slot := range 2 {
		if !p.awaitDecoded(slot, rows) {
			d.badRef = true
		}
	}
}

// workers is how many pictures may decode at once. Zero means GOMAXPROCS.
func (d *Decoder) workers() int {
	if d.Threads == 0 {
		return runtime.GOMAXPROCS(0)
	}

	return max(d.Threads, 1)
}

func (d *Decoder) decodeFrame() error {
	err := d.runSlices()

	d.fillMissing()

	if err == nil && !d.noDeblock {
		d.filterRest()
	}

	if err == nil && d.badRef {
		err = errInvalidf("a reference picture failed to decode")
	}

	if p := d.curFrame.prog; p != nil && err == nil {
		parity := parFrame
		if d.fieldPic {
			parity = d.bottom
		}

		p.publishDecoded(parity, progressDone)
		p.publish(parity, progressDone)
	}

	return err
}

func (d *Decoder) dispatch() error {
	if !d.deferSlices {
		return d.decodeFrame()
	}

	d.holdRefs()

	w := d.takeWorker()
	*w = *d
	w.bufs = d.dropBufs()

	d.sem <- struct{}{}
	d.wg.Add(1)

	go func() {
		defer d.wg.Done()
		defer func() { <-d.sem }()

		if err := w.decodeFrame(); err != nil {
			w.curFrame.prog.fail()
			w.stream.setFailed(err)
		}

		w.releaseRefs()
		w.stream.putBufs(w.bufs)
		w.stream.putWorker(w)
	}()

	return nil
}

func (s *stream) takeWorker() *Decoder {
	s.mu.Lock()
	defer s.mu.Unlock()

	if n := len(s.workers); n > 0 {
		w := s.workers[n-1]
		s.workers = s.workers[:n-1]

		return w
	}

	return new(Decoder)
}

func (s *stream) putWorker(w *Decoder) {
	*w = Decoder{}

	s.mu.Lock()

	if len(s.workers) < 16 {
		s.workers = append(s.workers, w)
	}

	s.mu.Unlock()
}

func (s *stream) setFailed(err error) {
	s.mu.Lock()

	if s.failed == nil {
		s.failed = err
	}

	s.mu.Unlock()
}

func (s *stream) takeFailed() error {
	s.mu.Lock()
	defer s.mu.Unlock()

	err := s.failed
	s.failed = nil

	return err
}

func (d *Decoder) holdRefs() {
	for i := range d.jobs {
		j := &d.jobs[i]

		for _, r := range j.list {
			r.frame.acquire()
		}

		for _, r := range j.list1 {
			r.frame.acquire()
		}
	}
}

func (d *Decoder) releaseRefs() {
	for i := range d.bufs.jobs {
		j := &d.bufs.jobs[i]

		for _, r := range j.list {
			r.frame.release()
		}

		for _, r := range j.list1 {
			r.frame.release()
		}
	}
}

func (d *Decoder) awaitPicture(p *Picture) {
	if p == nil || p.prog == nil {
		return
	}

	for slot := range 2 {
		p.prog.await(slot, progressDone)
	}
}
