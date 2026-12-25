package layout

import (
	"github.com/tim-riep/pdx/areatree"
)

// colSlot is a part of the flow on a page: the entries from to to in a
// column with top edge y, both relative to the region body.
type colSlot struct {
	from, to   int
	x, y, w, h areatree.Length
	notes      areatree.Length // height of the footnotes cited in it
	fits       bool
	avail      areatree.Length
}

// pageFill is the content of one page of a sequence.
type pageFill struct {
	slots []colSlot
	// end is the index of the break or len(items), next the first entry of the
	// following page.
	end, next int
	// notes are the entries of the footnotes on the page, rest those that
	// continue on the next page.
	notes, rest []item
}

// overflows reports content that is taller than its column.
func (f *pageFill) overflows() bool {
	for _, s := range f.slots {
		if s.h > s.avail {
			return true
		}
	}
	return false
}

// tallest returns the height of the tallest column.
func (f *pageFill) tallest() areatree.Length {
	var h areatree.Length
	for _, s := range f.slots {
		h = max(h, s.h)
	}
	return h
}

// done reports whether nothing of the flow is left after the page.
func (f *pageFill) done(items []item) bool { return f.end >= len(items) && len(f.rest) == 0 }

// markRuns sets runEnd for all entries.
func markRuns(items []item) {
	end := len(items)
	for i := len(items) - 1; i >= 0; i-- {
		if i+1 < len(items) && items[i].span != items[i+1].span {
			end = i + 1
		}
		items[i].runEnd = end
	}
}

// fill distributes the content from pos over the region body of a page.
//
// Content with the same span forms a run. Runs stand below each other, a run
// that does not span fills the columns one after the other and is balanced if
// a spanning one follows (XSL 1.1 7.21.4). The footnotes cited on the page
// stand at its bottom below all columns.
func (s *sequence) fill(m *master, items []item, pos int) (*pageFill, error) {
	sep, err := s.separatorHeight(m)
	if err != nil {
		return nil, err
	}
	var noteErr error
	height := func(notes []*footnote) (whole, start areatree.Length) {
		for _, n := range notes {
			if err := s.layoutNote(n, m); err != nil && noteErr == nil {
				noteErr = err
			}
			// A long footnote may continue on the next page, its beginning stays
			// with the citation.
			if n.h > m.body.H/2 {
				start = whole + n.first
			} else {
				start = whole + n.h
			}
			whole += n.h
		}
		return whole, start
	}
	room := noteRoom{total: m.body.H, sep: sep, height: height}
	carry := s.carry
	if len(carry) > 0 {
		c := breakColumn(carry, 0, m.body.H-sep, nil)
		if c.end < len(carry) {
			// The footnotes of the previous page fill this one completely.
			return &pageFill{end: pos, next: pos, notes: carry[:c.end], rest: carry[c.end+1:]}, nil
		}
		room.base = c.height
	}

	limit := len(items)
	var f *pageFill
	for {
		var need areatree.Length
		var back int
		f, need, back = s.fillOnce(m, items, pos, limit, room)
		if noteErr != nil {
			return nil, noteErr
		}
		if back > 0 {
			limit = back
			continue
		}
		// A footnote cited in a later column takes space from the earlier ones.
		clash := false
		for _, sl := range f.slots {
			clash = clash || sl.y+sl.h+need > m.body.H
		}
		if !clash || need <= room.floor || len(f.slots) < 2 {
			break
		}
		room.floor = need
	}
	if len(carry) > 0 && len(f.slots) > 0 && !f.slots[0].fits {
		return &pageFill{end: pos, next: pos, notes: carry}, nil
	}

	queue := append([]item(nil), carry...)
	var bottom areatree.Length
	for _, sl := range f.slots {
		bottom = max(bottom, sl.y+sl.h)
		for _, it := range items[sl.from:sl.to] {
			for _, n := range it.notes {
				if len(queue) > 0 && len(n.items) > 0 {
					queue = append(queue, item{kind: itPenalty})
				}
				queue = append(queue, n.items...)
			}
		}
	}
	if len(queue) > 0 {
		c := breakColumn(queue, 0, max(m.body.H-bottom-sep, 0), nil)
		switch {
		case c.end >= len(queue) && (c.fits || bottom == 0):
			f.notes = queue
		case c.fits || bottom == 0:
			f.notes, f.rest = queue[:c.end], queue[c.end+1:]
		default:
			f.rest = queue
		}
	}
	if m.align != "before" {
		free := m.body.H - bottom
		if len(f.notes) > 0 {
			free -= sep + contentHeight(f.notes)
		}
		for i := range f.slots {
			f.slots[i].y += alignOffset(m.align, free)
		}
	}
	return f, nil
}

// fillOnce fills the page up to limit. need is the height of its footnotes.
// back is a new limit if a keep binds the last run to the one that no longer
// fits.
func (s *sequence) fillOnce(m *master, items []item, pos, limit int, room noteRoom) (f *pageFill, need areatree.Length, back int) {
	f = &pageFill{end: limit, next: limit}
	stop := func(at int) {
		f.end, f.next = at, min(at+1, limit)
	}
	var y areatree.Length
	p := pos
	for {
		first, ok := nextBox(items[:limit], p)
		if !ok {
			break
		}
		b := min(first.runEnd, limit)
		run := items[:b]
		n, w := 1, m.body.W
		if m.cols > 1 && !first.span {
			n, w = m.cols, m.colW
		}
		r := room
		r.total -= y
		avail := m.body.H - y
		c := fillColumns(run, p, n, avail, r)
		if p > pos && !c.slots[0].fits {
			// The run starts on the next page. If a keep binds it to the previous
			// one, the page breaks at the best point before.
			stop(p - 1)
			if best := betterBreak(items, pos, p-1); best > 0 {
				return nil, 0, best
			}
			break
		}
		// A keep may have moved the spanning content to the next page.
		_, more := nextBox(items[:first.runEnd], b)
		if n > 1 && c.done && (!more && first.runEnd < len(items) || items[b-1].balance) {
			c = balance(run, p, n, avail, r, c)
		}
		for i, sl := range c.slots {
			sl.y, sl.w, sl.avail = y, w, avail
			sl.x = areatree.Length(i) * (m.colW + m.gap)
			f.slots = append(f.slots, sl)
		}
		y += c.height
		room.base = c.base
		if !c.done {
			stop(c.end)
			if it := items[c.end]; it.penalty > it.colPen {
				// A keep within the page forbids the break after the last column.
				if best := betterBreak(items, pos, c.end); best > 0 {
					return nil, 0, best
				}
			}
			break
		}
		if b >= limit {
			stop(limit)
			break
		}
		if items[b].kind == itPenalty && items[b].penalty <= penaltyForced && items[b].brk != "column" {
			stop(b)
			break
		}
		p = b
		for p < limit && items[p].kind == itPenalty {
			p++
		}
	}
	if room.base > 0 {
		need = room.base + room.sep
	}
	return f, need, 0
}

// betterBreak returns the last of the best break points before at if at is
// bound by a stronger keep, otherwise 0.
func betterBreak(items []item, pos, at int) int {
	best := 0
	if items[at].penalty <= 0 {
		return 0
	}
	for i, seen := pos, false; i < at; i++ {
		switch it := items[i]; it.kind {
		case itBox:
			seen = true
		case itPenalty:
			if seen && it.penalty < items[at].penalty && (best == 0 || it.penalty <= items[best].penalty) {
				best = i
			}
		}
	}
	return best
}

// columnSet is a run laid out in columns.
type columnSet struct {
	slots  []colSlot
	height areatree.Length // height of the tallest column
	base   areatree.Length // height of the footnotes including the previous ones
	done   bool            // the run is complete
	end    int             // break point if not
	fits   bool
}

// fillColumns fills up to n columns of height avail with the run from p.
func fillColumns(run []item, p, n int, avail areatree.Length, room noteRoom) columnSet {
	c := columnSet{fits: true}
	for k := 0; k < n; k++ {
		room.between = n > 1
		col := breakColumn(run, p, avail, &room)
		c.slots = append(c.slots, colSlot{from: p, to: col.end, h: col.height, notes: col.notes, fits: col.fits})
		c.height = max(c.height, col.height)
		c.fits = c.fits && col.fits
		room.base += col.notes
		c.end = col.end
		if col.end >= len(run) {
			c.done = true
			break
		}
		if it := run[col.end]; it.penalty <= penaltyForced && it.brk != "column" {
			break
		}
		p = col.end + 1
	}
	c.base = room.base
	return c
}

// balance looks for the lowest height at which the run still fits into its
// columns. full is the run without balancing.
func balance(run []item, p, n int, avail areatree.Length, room noteRoom, full columnSet) columnSet {
	best := full
	for lo, hi := areatree.Length(0), full.height; hi-lo > areatree.Pt/100; {
		mid := lo + (hi-lo)/2
		if c := fillColumns(run, p, n, mid, room); c.done && c.fits {
			best, hi = c, mid
		} else {
			lo = mid
		}
	}
	// The remaining columns are balanced among themselves, the content is
	// spread as evenly as possible.
	if n > 2 && len(best.slots) > 1 {
		first := best.slots[0]
		sub := room
		sub.base += first.notes
		rest := best
		rest.slots = best.slots[1:]
		rest = balance(run, rest.slots[0].from, n-1, best.height, sub, rest)
		best.slots = append([]colSlot{first}, rest.slots...)
		best.base = rest.base
	}
	return best
}
