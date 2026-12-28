package ui

import (
	"fmt"
	"path/filepath"
	"sort"
	"time"

	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/widget"

	"github.com/mlindwal/go-image-review/internal/library"
	"github.com/mlindwal/go-image-review/internal/photo"
)

// The filmstrip can be narrowed to a range of ratings and sorted by file
// name, capture date or rating. The sort order is remembered between
// sessions; the rating filter starts afresh with each folder so photos never
// seem to have gone missing.

type sortMode int

const (
	sortName sortMode = iota
	sortNewest
	sortOldest
	sortBest
	sortWorst
)

var sortModes = []struct {
	mode  sortMode
	key   string // stored in the preferences
	menu  string
	label string // on the button
}{
	{sortName, "name", "File name", "Name"},
	{sortNewest, "newest", "Capture date, newest first", "Newest"},
	{sortOldest, "oldest", "Capture date, oldest first", "Oldest"},
	{sortBest, "best", "Rating, highest first", "Best"},
	{sortWorst, "worst", "Rating, lowest first", "Lowest"},
}

const prefSort = "sortOrder"

func loadSortMode() sortMode {
	key := fyne.CurrentApp().Preferences().String(prefSort)
	for _, s := range sortModes {
		if s.key == key {
			return s.mode
		}
	}
	return sortName
}

// sortLabel is the sort button's text for m.
func sortLabel(m sortMode) string {
	for _, s := range sortModes {
		if s.mode == m {
			return s.label
		}
	}
	return sortModes[0].label
}

func (r *reviewer) setSort(m sortMode) {
	r.win.Canvas().Unfocus() // keep the keyboard shortcuts working
	r.sort = m
	for _, s := range sortModes {
		if s.mode == m {
			fyne.CurrentApp().Preferences().SetString(prefSort, s.key)
		}
	}
	r.sortBtn.SetText(sortLabel(m))
	r.rebuildView(r.current(), false)
}

func (r *reviewer) showSortMenu() {
	var items []*fyne.MenuItem
	for i, s := range sortModes {
		mode := s.mode
		item := fyne.NewMenuItem(s.menu, func() { r.setSort(mode) })
		item.Checked = mode == r.sort
		if i == 1 || i == 3 {
			items = append(items, fyne.NewMenuItemSeparator())
		}
		items = append(items, item)
	}
	pos := fyne.CurrentApp().Driver().AbsolutePositionForObject(r.sortBtn)
	widget.ShowPopUpMenuAtPosition(fyne.NewMenu("", items...), r.win.Canvas(),
		pos.AddXY(0, r.sortBtn.Size().Height+4))
}

// inRatingRange reports whether p passes the rating filter. Unrated photos
// are left out while a maximum is set: "2 stars or less" means photos
// someone rated poorly, not the ones nobody has rated yet.
func (r *reviewer) inRatingRange(p *library.Photo) bool {
	if p.Rating < r.minStars {
		return false
	}
	return r.maxStars == 0 || (p.Rating >= 1 && p.Rating <= r.maxStars)
}

// setRatingRange shows only photos rated from lo to hi stars; 0 means no
// limit at that end.
func (r *reviewer) setRatingRange(lo, hi int) {
	r.minStars, r.maxStars = lo, hi
	r.updateRatingControls()
	if r.lib != nil {
		r.updateCounts()
		r.rebuildView(r.current(), false)
	}
}

// ratingRangeText describes the rating filter in a sentence, e.g. "3 stars
// or more" or "2–3 stars".
func ratingRangeText(lo, hi int) string {
	switch {
	case hi == 0:
		return fmt.Sprintf("%d star%s or more", lo, plural(lo))
	case lo <= 1:
		return fmt.Sprintf("%d star%s or less", hi, plural(hi))
	case lo == hi:
		return fmt.Sprintf("%d star%s", lo, plural(lo))
	}
	return fmt.Sprintf("%d–%d stars", lo, hi)
}

// The rating filter is a row of stars with a ≥ / ≤ switch in front: click a
// star to show photos rated at least (or at most) that many stars, click it
// again to show them all, and click the symbol to switch between at least
// and at most, keeping the stars chosen.

// setRatingStars is the star row: n stars as a minimum or maximum, by mode.
func (r *reviewer) setRatingStars(n int) {
	if r.ratingAtMost {
		r.setRatingRange(0, n)
	} else {
		r.setRatingRange(n, 0)
	}
}

// toggleRatingMode is the ≥ / ≤ switch.
func (r *reviewer) toggleRatingMode() {
	r.win.Canvas().Unfocus() // keep the keyboard shortcuts working
	n := max(r.minStars, r.maxStars)
	r.ratingAtMost = !r.ratingAtMost
	r.setRatingStars(n)
}

// updateRatingControls shows the filter on the switch and the star row; the
// switch is tinted while a filter is on.
func (r *reviewer) updateRatingControls() {
	b := r.ratingModeBtn
	b.Text, b.Kind = "≥", btnQuiet
	if r.ratingAtMost {
		b.Text = "≤"
	}
	if r.minStars > 0 || r.maxStars > 0 {
		b.Kind = btnTintAI
	}
	b.Refresh()
	r.ratingBar.SetRating(max(r.minStars, r.maxStars))
}

// sortView puts r.view in the chosen order. Photos start in file name order,
// and the sort is stable, so ties (a burst in the same second, equal
// ratings) stay in file name order.
func (r *reviewer) sortView() {
	if r.filter == showSimilar {
		// Keep each group together, in capture order.
		sort.SliceStable(r.view, func(i, j int) bool {
			a, b := r.similar[r.view[i]], r.similar[r.view[j]]
			return a.group < b.group || a.group == b.group && a.pos < b.pos
		})
		return
	}
	var less func(a, b *library.Photo) bool
	switch r.sort {
	case sortNewest, sortOldest:
		if !r.datesReady() {
			return // file name order until the dates are in
		}
		newest := r.sort == sortNewest
		less = func(a, b *library.Photo) bool {
			if newest {
				return r.dates[a].After(r.dates[b])
			}
			return r.dates[a].Before(r.dates[b])
		}
	case sortBest:
		less = func(a, b *library.Photo) bool { return a.Rating > b.Rating }
	case sortWorst:
		less = func(a, b *library.Photo) bool { return a.Rating < b.Rating }
	default:
		return
	}
	sort.SliceStable(r.view, func(i, j int) bool { return less(r.view[i], r.view[j]) })
}

// datesReady reports whether the capture dates of the open folder are known,
// starting to read them in the background if not.
func (r *reviewer) datesReady() bool {
	if r.datesLib == r.lib {
		return r.dates != nil
	}
	lib := r.lib
	r.datesLib, r.dates = lib, nil
	photos := append([]*library.Photo(nil), lib.Photos...)
	go func() {
		dates := make(map[*library.Photo]time.Time, len(photos))
		for _, p := range photos {
			dates[p], _ = photo.TakenAt(filepath.Join(lib.Dir, p.Name))
		}
		fyne.Do(func() {
			if r.datesLib != lib {
				return // another folder was opened meanwhile
			}
			r.dates = dates
			if r.sort == sortNewest || r.sort == sortOldest {
				r.rebuildView(r.current(), false)
			}
		})
	}()
	return false
}
