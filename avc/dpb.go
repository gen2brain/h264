package avc

import "slices"

const (
	refUnused = iota
	refShortTerm
	refLongTerm
)

const (
	parFrame = -1
	parTop   = 0
	parBot   = 1
)

type fieldRef struct {
	status int
	poc    int32
	picNum int32
}

type dpbEntry struct {
	pic *Picture

	id int32

	frameNum     int32
	frameNumWrap int32
	longIdx      int32

	field [2]fieldRef

	nonExisting bool
	paired      bool
}

func (e *dpbEntry) marked() bool {
	return e.field[0].status != refUnused || e.field[1].status != refUnused
}

func (e *dpbEntry) has(status int) bool {
	return e.field[0].status == status || e.field[1].status == status
}

func (e *dpbEntry) frameStatus() int {
	if e.field[0].status == e.field[1].status && e.paired {
		return e.field[0].status
	}

	return refUnused
}

func (e *dpbEntry) framePOC() int32 {
	switch {
	case e.field[0].status == refUnused:
		return e.field[1].poc
	case e.field[1].status == refUnused:
		return e.field[0].poc
	}

	return min(e.field[0].poc, e.field[1].poc)
}

type refPic struct {
	pic *Picture

	frame *Picture

	id int32

	poc      int32
	picNum   int32
	frameNum int32
	longIdx  int32
	longNum  int32
	status   int
	parity   int

	fields [2]fieldRef
}

func (r refPic) asField(p, bottom int) refPic {
	longNum := 2 * r.longIdx
	if p == bottom {
		longNum++
	}

	var pic *Picture
	if r.frame != nil {
		pic = r.frame.field(p)
	}

	return refPic{
		pic:     pic,
		frame:   r.frame,
		id:      r.id,
		poc:     r.fields[p].poc,
		picNum:  r.fields[p].picNum,
		longIdx: r.longIdx,
		longNum: longNum,
		status:  r.fields[p].status,
		parity:  p,
	}
}

func (r refPic) ident() int32 {
	if r.id == 0 {
		return 0
	}

	return r.id*4 + int32(r.parity) + 2
}

func identFrame(v int32) int32 { return v / 4 }

func (r refPic) same(o refPic) bool {
	return r.id == o.id && r.parity == o.parity
}

func frameRef(e *dpbEntry) refPic {
	r := refPic{
		pic:   e.pic,
		frame: e.pic,
		id:    e.id,

		poc:      e.framePOC(),
		picNum:   e.frameNumWrap,
		frameNum: e.frameNum,
		longIdx:  e.longIdx,
		longNum:  e.longIdx,
		status:   e.frameStatus(),
		parity:   parFrame,

		fields: e.field,
	}

	return r
}

func fieldRefPic(e *dpbEntry, p, bottom int) refPic {
	var pic *Picture

	if e.pic != nil {
		pic = e.pic.field(p)
	}

	longNum := 2 * e.longIdx
	if p == bottom {
		longNum++
	}

	return refPic{
		pic:   pic,
		frame: e.pic,
		id:    e.id,

		poc:      e.field[p].poc,
		picNum:   e.field[p].picNum,
		frameNum: e.frameNum,
		longIdx:  e.longIdx,
		longNum:  longNum,
		status:   e.field[p].status,
		parity:   p,

		fields: e.field,
	}
}

type dpb struct {
	entries []dpbEntry
	nextID  int32

	maxRefFrames int
	maxLongIdx   int32

	prevPocMsb int32
	prevPocLsb int32

	prevFrameNumOffset int32
	prevFrameNum       int32
	prevRefFrameNum    int32

	pick [4][]*dpbEntry
	alt  [2][]refPic
}

func (b *dpb) reset() {
	for i := range b.entries {
		b.entries[i].pic.release()
	}

	b.entries = b.entries[:0]
	b.maxLongIdx = -1
	b.nextID = 0
	b.prevPocMsb, b.prevPocLsb = 0, 0
	b.prevFrameNumOffset, b.prevFrameNum = 0, 0
	b.prevRefFrameNum = 0
}

func (b *dpb) fillFrameNumGap(frameNum, maxFrameNum int32) {
	if frameNum == b.prevRefFrameNum || frameNum == (b.prevRefFrameNum+1)%maxFrameNum {
		return
	}

	unused := (b.prevRefFrameNum + 1) % maxFrameNum

	for n := int32(0); unused != frameNum && n < maxFrameNum; n++ {
		b.updatePicNums(unused, maxFrameNum, false, parTop)
		b.slidingWindow()

		b.nextID++

		e := dpbEntry{
			id:           b.nextID,
			frameNum:     unused,
			frameNumWrap: unused,
			nonExisting:  true,
			paired:       true,
		}

		e.field[0] = fieldRef{status: refShortTerm, picNum: unused}
		e.field[1] = fieldRef{status: refShortTerm, picNum: unused}

		b.entries = append(b.entries, e)

		b.prevRefFrameNum = unused
		unused = (unused + 1) % maxFrameNum
	}
}

func (b *dpb) poc(s *SPS, h *SliceHeader, idr bool, refIDC uint8) (top, bot int32) {
	if idr {
		b.prevPocMsb, b.prevPocLsb = 0, 0
		b.prevFrameNumOffset, b.prevFrameNum = 0, 0
	}

	switch s.PicOrderCntType {
	case 0:
		maxLsb := int32(s.MaxPicOrderCntLsb())
		lsb := int32(h.PicOrderCntLsb)

		var msb int32

		switch {
		case lsb < b.prevPocLsb && b.prevPocLsb-lsb >= maxLsb/2:
			msb = b.prevPocMsb + maxLsb
		case lsb > b.prevPocLsb && lsb-b.prevPocLsb > maxLsb/2:
			msb = b.prevPocMsb - maxLsb
		default:
			msb = b.prevPocMsb
		}

		if refIDC != 0 {
			b.prevPocMsb, b.prevPocLsb = msb, lsb
		}

		if h.FieldPic && h.BottomField {
			return 0, msb + lsb
		}

		top = msb + lsb

		return top, top + h.DeltaPicOrderCntBottom
	case 1:
		return b.pocType1(s, h, idr, refIDC)
	}

	return b.pocType2(s, h, idr, refIDC)
}

func (b *dpb) frameNumOffset(s *SPS, h *SliceHeader, idr bool) int32 {
	maxFrameNum := int32(s.MaxFrameNum())
	frameNum := int32(h.FrameNum)

	var offset int32

	switch {
	case idr:
		offset = 0
	case b.prevFrameNum > frameNum:
		offset = b.prevFrameNumOffset + maxFrameNum
	default:
		offset = b.prevFrameNumOffset
	}

	return offset
}

func (b *dpb) pocType1(s *SPS, h *SliceHeader, idr bool, refIDC uint8) (top, bot int32) {
	offset := b.frameNumOffset(s, h, idr)
	frameNum := int32(h.FrameNum)

	cycle := int32(len(s.OffsetForRefFrame))

	var expected int32

	if cycle != 0 {
		absFrameNum := offset + frameNum
		if refIDC == 0 && absFrameNum > 0 {
			absFrameNum--
		}

		if absFrameNum > 0 {
			cycleCnt := (absFrameNum - 1) / cycle
			inCycle := (absFrameNum - 1) % cycle

			var sum int32
			for _, v := range s.OffsetForRefFrame {
				sum += v
			}

			expected = cycleCnt * sum

			for i := int32(0); i <= inCycle; i++ {
				expected += s.OffsetForRefFrame[i]
			}
		}

		if refIDC == 0 {
			expected += s.OffsetForNonRefPic
		}
	}

	b.prevFrameNumOffset, b.prevFrameNum = offset, frameNum

	if h.FieldPic && h.BottomField {
		return 0, expected + s.OffsetForTopToBottomField + h.DeltaPicOrderCnt[0]
	}

	top = expected + h.DeltaPicOrderCnt[0]

	return top, top + s.OffsetForTopToBottomField + h.DeltaPicOrderCnt[1]
}

func (b *dpb) pocType2(s *SPS, h *SliceHeader, idr bool, refIDC uint8) (top, bot int32) {
	offset := b.frameNumOffset(s, h, idr)
	frameNum := int32(h.FrameNum)

	b.prevFrameNumOffset, b.prevFrameNum = offset, frameNum

	var poc int32

	switch {
	case idr:
		poc = 0
	case refIDC == 0:
		poc = 2*(offset+frameNum) - 1
	default:
		poc = 2 * (offset + frameNum)
	}

	if h.FieldPic && h.BottomField {
		return 0, poc
	}

	return poc, poc
}

func (b *dpb) updatePicNums(frameNum, maxFrameNum int32, fieldPic bool, bottom int) {
	for i := range b.entries {
		e := &b.entries[i]

		if !e.has(refShortTerm) {
			continue
		}

		if e.frameNum > frameNum {
			e.frameNumWrap = e.frameNum - maxFrameNum
		} else {
			e.frameNumWrap = e.frameNum
		}

		for p := range 2 {
			if !fieldPic {
				e.field[p].picNum = e.frameNumWrap

				continue
			}

			e.field[p].picNum = 2 * e.frameNumWrap
			if p == bottom {
				e.field[p].picNum++
			}
		}
	}
}

func (b *dpb) collect(slot int, want func(*dpbEntry) bool) []*dpbEntry {
	out := b.pick[slot][:0]

	for i := range b.entries {
		if want(&b.entries[i]) {
			out = append(out, &b.entries[i])
		}
	}

	b.pick[slot] = out

	return out
}

func (b *dpb) join(first, second []*dpbEntry) []*dpbEntry {
	b.pick[3] = append(append(b.pick[3][:0], first...), second...)

	return b.pick[3]
}

func (b *dpb) alternate(list []refPic, frames []*dpbEntry, status, bottom int) []refPic {
	same, opp := b.alt[0][:0], b.alt[1][:0]

	for _, e := range frames {
		if e.field[bottom].status == status {
			same = append(same, fieldRefPic(e, bottom, bottom))
		}

		if e.field[1-bottom].status == status {
			opp = append(opp, fieldRefPic(e, 1-bottom, bottom))
		}
	}

	for i := 0; i < len(same) || i < len(opp); i++ {
		if i < len(same) {
			list = append(list, same[i])
		}

		if i < len(opp) {
			list = append(list, opp[i])
		}
	}

	b.alt[0], b.alt[1] = same, opp

	return list
}

func (b *dpb) buildListP(list []refPic, fieldPic bool, bottom int) []refPic {
	list = list[:0]

	if !fieldPic {
		short := b.collect(0, func(e *dpbEntry) bool { return e.frameStatus() == refShortTerm })
		sortBy(short, func(a, c *dpbEntry) bool { return a.frameNumWrap > c.frameNumWrap })

		for _, e := range short {
			list = append(list, frameRef(e))
		}

		long := b.collect(1, func(e *dpbEntry) bool { return e.frameStatus() == refLongTerm })
		sortBy(long, func(a, c *dpbEntry) bool { return a.longIdx < c.longIdx })

		for _, e := range long {
			list = append(list, frameRef(e))
		}

		return list
	}

	short := b.collect(0, func(e *dpbEntry) bool { return e.has(refShortTerm) })
	sortBy(short, func(a, c *dpbEntry) bool { return a.frameNumWrap > c.frameNumWrap })

	list = b.alternate(list, short, refShortTerm, bottom)

	long := b.collect(1, func(e *dpbEntry) bool { return e.has(refLongTerm) })
	sortBy(long, func(a, c *dpbEntry) bool { return a.longIdx < c.longIdx })

	return b.alternate(list, long, refLongTerm, bottom)
}

func (b *dpb) buildListB(l0, l1 []refPic, poc int32, fieldPic bool, bottom int) ([]refPic, []refPic) {
	l0, l1 = l0[:0], l1[:0]

	before := b.collect(0, func(e *dpbEntry) bool {
		if fieldPic {
			return e.has(refShortTerm) && e.framePOC() <= poc
		}

		return e.frameStatus() == refShortTerm && e.framePOC() <= poc
	})

	after := b.collect(1, func(e *dpbEntry) bool {
		if fieldPic {
			return e.has(refShortTerm) && e.framePOC() > poc
		}

		return e.frameStatus() == refShortTerm && e.framePOC() > poc
	})

	long := b.collect(2, func(e *dpbEntry) bool {
		if fieldPic {
			return e.has(refLongTerm)
		}

		return e.frameStatus() == refLongTerm
	})

	sortBy(before, func(a, c *dpbEntry) bool { return a.framePOC() > c.framePOC() })
	sortBy(after, func(a, c *dpbEntry) bool { return a.framePOC() < c.framePOC() })
	sortBy(long, func(a, c *dpbEntry) bool { return a.longIdx < c.longIdx })

	if !fieldPic {
		for _, e := range b.join(before, after) {
			l0 = append(l0, frameRef(e))
		}

		for _, e := range b.join(after, before) {
			l1 = append(l1, frameRef(e))
		}

		for _, e := range long {
			l0 = append(l0, frameRef(e))
			l1 = append(l1, frameRef(e))
		}
	} else {
		l0 = b.alternate(l0, b.join(before, after), refShortTerm, bottom)
		l1 = b.alternate(l1, b.join(after, before), refShortTerm, bottom)

		l0 = b.alternate(l0, long, refLongTerm, bottom)
		l1 = b.alternate(l1, long, refLongTerm, bottom)
	}

	if len(l1) > 1 && sameList(l0, l1) {
		l1[0], l1[1] = l1[1], l1[0]
	}

	return l0, l1
}

func (b *dpb) modifyList(list []refPic, mods []refPicListModification, num int,
	currPicNum, maxPicNum int32, fieldPic bool, bottom int,
) ([]refPic, error) {
	if len(mods) == 0 {
		return list, nil
	}

	for len(list) < num {
		list = append(list, refPic{})
	}

	list = list[:num]

	pred := currPicNum
	refIdx := 0

	for _, m := range mods {
		if refIdx >= num {
			return list, errInvalidf("more than %d reference list modifications", num)
		}

		switch m.idc {
		case 0, 1:
			diff := int32(m.val) + 1

			var noWrap int32

			if m.idc == 0 {
				noWrap = pred - diff
				if noWrap < 0 {
					noWrap += maxPicNum
				}
			} else {
				noWrap = pred + diff
				if noWrap >= maxPicNum {
					noWrap -= maxPicNum
				}
			}

			pred = noWrap

			picNum := noWrap
			if picNum > currPicNum {
				picNum -= maxPicNum
			}

			e, ok := b.findShortTerm(picNum, fieldPic, bottom)
			if !ok {
				return list, errInvalidf("reference list names missing picture %d", picNum)
			}

			list = insertRef(list, e, &refIdx, num)
		case 2:
			e, ok := b.findLongTerm(int32(m.val), fieldPic, bottom)
			if !ok {
				return list, errInvalidf("reference list names missing long term picture %d", m.val)
			}

			list = insertRef(list, e, &refIdx, num)
		}
	}

	return list, nil
}

func insertRef(list []refPic, e refPic, refIdx *int, num int) []refPic {
	list = append(list, refPic{})
	copy(list[*refIdx+1:], list[*refIdx:])
	list[*refIdx] = e
	*refIdx++

	n := *refIdx

	for i := *refIdx; i < len(list); i++ {
		if list[i].id != 0 && !list[i].same(e) {
			list[n] = list[i]
			n++
		}
	}

	return list[:num]
}

func (b *dpb) findShortTerm(picNum int32, fieldPic bool, bottom int) (refPic, bool) {
	for i := range b.entries {
		e := &b.entries[i]

		if !fieldPic {
			if e.frameStatus() == refShortTerm && e.frameNumWrap == picNum {
				return frameRef(e), true
			}

			continue
		}

		for p := range 2 {
			if e.field[p].status == refShortTerm && e.field[p].picNum == picNum {
				return fieldRefPic(e, p, bottom), true
			}
		}
	}

	return refPic{}, false
}

func (b *dpb) findLongTerm(num int32, fieldPic bool, bottom int) (refPic, bool) {
	for i := range b.entries {
		e := &b.entries[i]

		if !fieldPic {
			if e.frameStatus() == refLongTerm && e.longIdx == num {
				return frameRef(e), true
			}

			continue
		}

		for p := range 2 {
			if e.field[p].status != refLongTerm {
				continue
			}

			r := fieldRefPic(e, p, bottom)
			if r.longNum == num {
				return r, true
			}
		}
	}

	return refPic{}, false
}

func (b *dpb) slidingWindow() {
	n := 0

	for i := range b.entries {
		if b.entries[i].marked() {
			n++
		}
	}

	for n >= b.maxRefFrames && n > 0 {
		oldest := -1

		for i := range b.entries {
			if !b.entries[i].has(refShortTerm) || b.entries[i].has(refLongTerm) {
				continue
			}

			if oldest < 0 || b.entries[i].frameNumWrap < b.entries[oldest].frameNumWrap {
				oldest = i
			}
		}

		if oldest < 0 {
			return
		}

		b.entries[oldest].field[0].status = refUnused
		b.entries[oldest].field[1].status = refUnused
		b.drop(oldest)

		n--
	}
}

func (b *dpb) drop(i int) {
	if b.entries[i].marked() {
		return
	}

	b.entries[i].pic.release()
	b.entries = append(b.entries[:i], b.entries[i+1:]...)
}

func (b *dpb) trim(keep int32) {
	for {
		n, victim := 0, -1

		for i := range b.entries {
			e := &b.entries[i]
			if !e.marked() {
				continue
			}

			n++

			if e.id == keep {
				continue
			}

			if victim < 0 {
				victim = i

				continue
			}

			v := &b.entries[victim]

			switch short, vShort := !e.has(refLongTerm), !v.has(refLongTerm); {
			case short != vShort:
				if short {
					victim = i
				}
			case short && e.frameNumWrap < v.frameNumWrap, !short && e.id < v.id:
				victim = i
			}
		}

		if n <= b.maxRefFrames || victim < 0 {
			return
		}

		b.entries[victim].mark(refUnused, false, 0)
	}
}

func (b *dpb) sweep() {
	for i := range slices.Backward(b.entries) {
		b.drop(i)
	}
}

func (b *dpb) unmarkShortTerm(picNum int32, fieldPic bool, bottom int) {
	for i := range b.entries {
		e := &b.entries[i]

		if !fieldPic {
			if e.frameStatus() == refShortTerm && e.frameNumWrap == picNum {
				e.field[0].status = refUnused
				e.field[1].status = refUnused
			}

			continue
		}

		for p := range 2 {
			if e.field[p].status == refShortTerm && e.field[p].picNum == picNum {
				e.field[p].status = refUnused
			}
		}
	}
}

func (b *dpb) unmarkLongTerm(num int32, fieldPic bool, bottom int) {
	for i := range b.entries {
		e := &b.entries[i]

		if !fieldPic {
			if e.frameStatus() == refLongTerm && e.longIdx == num {
				e.field[0].status = refUnused
				e.field[1].status = refUnused
			}

			continue
		}

		for p := range 2 {
			if e.field[p].status != refLongTerm {
				continue
			}

			if fieldRefPic(e, p, bottom).longNum == num {
				e.field[p].status = refUnused
			}
		}
	}
}

func (b *dpb) unmarkLongIdx(idx int32, keep *dpbEntry) {
	for i := range b.entries {
		e := &b.entries[i]

		if e == keep || !e.has(refLongTerm) || e.longIdx != idx {
			continue
		}

		e.field[0].status = refUnused
		e.field[1].status = refUnused
	}
}

func (b *dpb) find(pic *Picture) *dpbEntry {
	for i := range b.entries {
		if b.entries[i].pic == pic {
			return &b.entries[i]
		}
	}

	return nil
}

func (b *dpb) locateShortTerm(picNum int32, fieldPic bool) (*dpbEntry, int) {
	for i := range b.entries {
		e := &b.entries[i]

		if !fieldPic {
			if e.frameStatus() == refShortTerm && e.frameNumWrap == picNum {
				return e, parTop
			}

			continue
		}

		for p := range 2 {
			if e.field[p].status == refShortTerm && e.field[p].picNum == picNum {
				return e, p
			}
		}
	}

	return nil, 0
}

func (e *dpbEntry) mark(status int, fieldPic bool, parity int) {
	if fieldPic {
		e.field[parity].status = status

		return
	}

	e.field[0].status = status
	e.field[1].status = status
}

func (b *dpb) markMMCO(ops []mmco, currPicNum int32, fieldPic bool, bottom int,
	cur *dpbEntry, curPar int,
) {
	for _, m := range ops {
		switch m.op {
		case 1:
			b.unmarkShortTerm(currPicNum-int32(m.differenceOfPicNumsMinus1)-1, fieldPic, bottom)
		case 2:
			b.unmarkLongTerm(int32(m.longTermPicNum), fieldPic, bottom)
		case 3:
			picNum := currPicNum - int32(m.differenceOfPicNumsMinus1) - 1
			idx := int32(m.longTermFrameIdx)

			e, p := b.locateShortTerm(picNum, fieldPic)
			if e == nil {
				break
			}

			b.unmarkLongIdx(idx, e)

			e.mark(refLongTerm, fieldPic, p)
			e.longIdx = idx
		case 4:
			b.maxLongIdx = int32(m.maxLongTermFrameIdxPlus1) - 1

			for i := range b.entries {
				e := &b.entries[i]
				if e.has(refLongTerm) && e.longIdx > b.maxLongIdx {
					e.mark(refUnused, false, 0)
				}
			}
		case 5:
			for i := range b.entries {
				b.entries[i].mark(refUnused, false, 0)
			}

			b.maxLongIdx = -1
		case 6:
			idx := int32(m.longTermFrameIdx)

			b.unmarkLongIdx(idx, cur)

			cur.mark(refLongTerm, fieldPic, curPar)
			cur.longIdx = idx
		}
	}
}

func sortBy(v []*dpbEntry, less func(a, b *dpbEntry) bool) {
	for i := 1; i < len(v); i++ {
		for j := i; j > 0 && less(v[j], v[j-1]); j-- {
			v[j], v[j-1] = v[j-1], v[j]
		}
	}
}

func sameList(a, b []refPic) bool {
	if len(a) != len(b) {
		return false
	}

	for i := range a {
		if !a[i].same(b[i]) {
			return false
		}
	}

	return true
}
