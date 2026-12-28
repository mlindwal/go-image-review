package ui

import (
	"fmt"
	"os"
	"path/filepath"
	"sync"

	"fyne.io/fyne/v2"

	"github.com/mlindwal/go-image-review/internal/dupes"
	"github.com/mlindwal/go-image-review/internal/library"
	"github.com/mlindwal/go-image-review/internal/photo"
)

// Similar photos (bursts and retakes of one moment) and identical copies are
// found in the background whenever a folder opens, using the dupes package.
// They are only flagged: a badge on the thumbnail, a chip in the dock and
// the Similar filter, which lists each group together. Nothing is marked or
// moved.

// similarity is what a photo's group looks like.
type similarity struct {
	group int  // 1-based, in capture order
	pos   int  // 1-based position in the group, in capture order
	size  int  // photos in the group
	copy  bool // byte-for-byte the same file as another photo in the group
}

// findSimilar starts looking for similar photos in the open folder.
func (r *reviewer) findSimilar() {
	lib := r.lib
	r.similar, r.similarLib = nil, lib
	photos := append([]*library.Photo(nil), lib.Photos...)
	go func() {
		type result struct {
			item dupes.Item
			ok   bool
		}
		results := make([]result, len(photos))
		var wg sync.WaitGroup
		slots := make(chan struct{}, 4)
		for i, p := range photos {
			wg.Add(1)
			slots <- struct{}{}
			go func() {
				defer func() { <-slots; wg.Done() }()
				path := filepath.Join(lib.Dir, p.Name)
				img, err := photo.SmallImage(path)
				if err != nil {
					return // can't be compared; never grouped
				}
				it := dupes.Item{Hash: dupes.HashImage(img)}
				it.Taken, _ = photo.TakenAt(path)
				if info, err := os.Stat(path); err == nil {
					it.Size = info.Size()
				}
				results[i] = result{it, true}
			}()
		}
		wg.Wait()

		var items []dupes.Item
		var which []*library.Photo // items[k] is which[k]
		for i, res := range results {
			if res.ok {
				items = append(items, res.item)
				which = append(which, photos[i])
			}
		}
		sets := dupes.Group(items, func(i, j int) bool {
			return dupes.SameFile(filepath.Join(lib.Dir, which[i].Name), filepath.Join(lib.Dir, which[j].Name))
		})
		found := map[*library.Photo]similarity{}
		for g, s := range sets {
			copies := map[int]bool{}
			for _, k := range s.Copies {
				copies[k] = true
			}
			for n, k := range s.Members {
				found[which[k]] = similarity{group: g + 1, pos: n + 1, size: len(s.Members), copy: copies[k]}
			}
		}
		fyne.Do(func() {
			if r.similarLib != lib {
				return // another folder was opened meanwhile
			}
			r.similar = found
			r.similarFound(len(sets))
		})
	}()
}

// similarFound shows the results once they are in.
func (r *reviewer) similarFound(groups int) {
	r.updateCounts()
	if r.filter == showSimilar {
		r.rebuildView(r.current(), false)
	} else {
		r.list.Refresh()
	}
	if p := r.current(); p != nil {
		r.updateDock(p)
	}
	if groups > 0 {
		in := len(r.similar)
		r.toast.show(fmt.Sprintf("Found %d group%s of similar photos (%d photos): see the Similar filter",
			groups, plural(groups), in))
	}
}

// similarChip is the dock's note on p's group, or nil.
func (r *reviewer) similarChip(p *library.Photo) fyne.CanvasObject {
	s, ok := r.similar[p]
	switch {
	case !ok:
		return nil
	case s.copy:
		return panel(text("IDENTICAL COPY", colOnColour, 9, true), colReject, 4, 1, 5)
	}
	return chip(fmt.Sprintf("%d OF %d SIMILAR", s.pos, s.size))
}
