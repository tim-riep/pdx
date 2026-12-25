package layout

import "github.com/tim-riep/pdx/areatree"

// breakPage chooses the end of the page that starts at start. It returns the
// index of the chosen penalty or len(items) if the rest fits.
//
// Among all penalties up to which the content fits in avail, the one with
// the lowest cost wins, on a tie the latest. Keeps with integer
// strength are thus relaxed in ascending strength (XSL 1.1
// 4.8). If there are only forbidden points, the content overflows the
// page, a keep with always is never broken. If even the first box does
// not fit, the page breaks at the first allowed point after it.
func breakPage(items []item, start int, avail areatree.Length) int {
	return breakColumn(items, start, avail, nil).end
}

// noteRoom limits a column by the footnotes of its page. The footnotes stand
// at the bottom of the page, below all columns.
type noteRoom struct {
	// between is set if the break is one between the columns of a page.
	between bool
	// total is the height from the top of the column to the bottom of the page.
	total areatree.Length
	// sep is the height of the footnote separator, base the height of the
	// footnotes that already belong to the page. At least floor is reserved.
	sep, base, floor areatree.Length
	// height returns the height of footnotes and the least height with which
	// they can start on the page.
	height func([]*footnote) (whole, start areatree.Length)
}

func (r *noteRoom) need(own areatree.Length) areatree.Length {
	n := r.base + own
	if n > 0 {
		n += r.sep
	}
	return max(n, r.floor)
}

// column is the result of breakColumn.
type column struct {
	end    int             // index of the break point
	height areatree.Length // height of the content
	notes  areatree.Length // height of the footnotes cited in it
	fits   bool            // the content and its footnotes fit
}

// contentHeight returns the height of entries that stand together on a page.
func contentHeight(items []item) areatree.Length {
	return breakColumn(items, 0, 1<<40, nil).height
}

// breakColumn is breakPage for one column of a page with footnotes.
func breakColumn(items []item, start int, avail areatree.Length, room *noteRoom) column {
	// notes is the height of the footnotes. The last ones only need the space
	// for their beginning, everything after their citation makes room for the
	// rest of them.
	var h, notes, whole areatree.Length
	seenBox := false
	bestPen := 0
	best := column{end: -1}
	// tight is the first allowed point at which only the repeated footer does
	// not fit.
	tight := column{end: -1}
	fits := func(h areatree.Length) bool {
		return h <= avail && (room == nil || h+room.need(notes) <= room.total)
	}
	var last *item
	for i := start; i < len(items); i++ {
		it := items[i]
		switch it.kind {
		case itBox:
			if !seenBox {
				// If the page starts in the body of a table, the
				// repeated header stands above it.
				if r := it.row; r != nil && r.tbl != nil && r.sec == secBody && !r.tbl.omitHeader &&
					!(r == r.tbl.firstBody && it.slice == 0) {
					h += r.tbl.headerH
				}
			}
			h += it.h
			seenBox = true
			last = &items[i]
			if room != nil && len(it.notes) > 0 {
				all, start := room.height(it.notes)
				notes, whole = whole+start, whole+all
			} else if room != nil {
				notes = whole
			}
			if best.end >= 0 && !fits(h) {
				return best
			}
		case itGlue:
			if seenBox {
				h += it.h
			} else {
				h += it.keep
			}
		case itPenalty:
			if !seenBox {
				continue
			}
			penalty := it.penalty
			if room != nil && room.between {
				penalty = it.colPen
			}
			// If the page breaks in the body of a table, the footer stands below it.
			var reserve areatree.Length
			if last != nil && last.row != nil {
				if t := last.row.tbl; t != nil && last.row.sec == secBody && !t.omitFooter && t.continuesAfter(last.row, last.slice) {
					reserve = t.footerH
				}
			}
			here := column{end: i, height: h + reserve, notes: notes, fits: fits(h + reserve)}
			if penalty <= penaltyForced {
				return here
			}
			// If the content does not fit, the break is made at the next allowed
			// point. A keep with always is preserved, the content then
			// overflows the page (XSL 1.1 4.8: keeps must be satisfied
			// as long as no break or stronger keep conflicts with them).
			if !fits(h) && penalty < penaltyInf {
				if tight.end >= 0 {
					return tight
				}
				return here
			}
			if !here.fits {
				if penalty < penaltyInf && tight.end < 0 {
					tight = here
				}
				continue
			}
			if penalty >= penaltyInf {
				continue // forbidden point
			}
			if best.end < 0 || penalty <= bestPen {
				best, bestPen = here, penalty
			}
		}
	}
	if tight.end >= 0 && best.end < 0 && !fits(h) {
		return tight
	}
	return column{end: len(items), height: h, notes: notes, fits: fits(h)}
}
