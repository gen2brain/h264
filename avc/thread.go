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
	p.mu.Lock()

	switch parity {
	case parFrame:
		p.raise(0, rows)
		p.raise(1, rows)
	default:
		p.raise(parity, rows)
	}

	p.mu.Unlock()
	p.cond.Broadcast()
}

func (p *progress) raise(slot, rows int) {
	if int64(rows) > p.rows[slot].Load() {
		p.rows[slot].Store(int64(rows))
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
	if p.rows[slot].Load() >= int64(rows) {
		return true
	}

	p.mu.Lock()
	defer p.mu.Unlock()

	for p.rows[slot].Load() < int64(rows) && !p.bad {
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

	rows := d.lay.y + y + h + int(mvy>>2) + 3

	if r.parity != parFrame {
		if !r.pic.prog.await(r.parity, 2*rows) {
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

// workers is how many pictures may decode at once. Zero means GOMAXPROCS.
func (d *Decoder) workers() int {
	if d.Threads == 0 {
		return runtime.GOMAXPROCS(0)
	}

	return max(d.Threads, 1)
}
