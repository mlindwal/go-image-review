// Package dupes finds photos that look alike: several shots of the same
// moment (bursts, retakes) and identical copies of one file. It compares
// small perceptual fingerprints of the pictures, which tolerate the tiny
// changes between burst frames but not a different scene, and only groups
// photos taken close together in time, so that two unrelated shots of an
// empty sky hours apart are not called duplicates.
package dupes

import (
	"bytes"
	"image"
	"io"
	"math/bits"
	"os"
	"sort"
	"time"
)

// Hash is a perceptual fingerprint of a picture: a horizontal and a vertical
// difference hash of a heavily shrunk greyscale copy.
type Hash [2]uint64

// Distance is the number of differing bits between two hashes, 0 to 128.
func Distance(a, b Hash) int {
	return bits.OnesCount64(a[0]^b[0]) + bits.OnesCount64(a[1]^b[1])
}

const (
	// MaxDistance is how far apart two hashes may be for the photos to
	// count as the same shot. Burst frames are usually within a few bits;
	// different scenes are typically 40 or more apart.
	MaxDistance = 14
	// Window is how close in time two photos must be taken to be grouped.
	Window = 2 * time.Minute
	// maxDistanceUndated is the stricter limit between photos without a
	// capture time, where the time window can't help. They are not
	// compared with dated photos at all.
	maxDistanceUndated = 6
)

// HashImage fingerprints img. Dark bars around the picture, which camera
// thumbnails often have, are cut off first so they don't make every photo
// look alike.
func HashImage(img image.Image) Hash {
	g := trimBars(grey(img))
	var h Hash
	// Horizontal: compare each cell with its right neighbour on a 9x8 grid.
	cells := g.shrink(9, 8)
	for y := 0; y < 8; y++ {
		for x := 0; x < 8; x++ {
			h[0] <<= 1
			if cells[y*9+x] < cells[y*9+x+1] {
				h[0] |= 1
			}
		}
	}
	// Vertical: compare each cell with the one below on an 8x9 grid.
	cells = g.shrink(8, 9)
	for y := 0; y < 8; y++ {
		for x := 0; x < 8; x++ {
			h[1] <<= 1
			if cells[y*8+x] < cells[(y+1)*8+x] {
				h[1] |= 1
			}
		}
	}
	return h
}

// greyImage is a picture's luminance, 0-255, row by row.
type greyImage struct {
	w, h int
	pix  []float64
}

func grey(img image.Image) greyImage {
	b := img.Bounds()
	g := greyImage{w: b.Dx(), h: b.Dy(), pix: make([]float64, b.Dx()*b.Dy())}
	for y := 0; y < g.h; y++ {
		for x := 0; x < g.w; x++ {
			r, gr, bl, _ := img.At(b.Min.X+x, b.Min.Y+y).RGBA()
			g.pix[y*g.w+x] = (0.299*float64(r) + 0.587*float64(gr) + 0.114*float64(bl)) / 257
		}
	}
	return g
}

// trimBars cuts off uniform dark rows and columns at the edges (letterbox
// bars), taking at most a quarter from each side.
func trimBars(g greyImage) greyImage {
	dark := func(n int, at func(i int) float64) bool {
		sum, lo, hi := 0.0, 255.0, 0.0
		for i := 0; i < n; i++ {
			v := at(i)
			sum += v
			lo, hi = min(lo, v), max(hi, v)
		}
		return n > 0 && sum/float64(n) < 20 && hi-lo < 24
	}
	row := func(y int) bool { return dark(g.w, func(i int) float64 { return g.pix[y*g.w+i] }) }
	col := func(x int) bool { return dark(g.h, func(i int) float64 { return g.pix[i*g.w+x] }) }

	top, bottom, left, right := 0, g.h, 0, g.w
	for top < g.h/4 && row(top) {
		top++
	}
	for bottom > g.h*3/4 && row(bottom-1) {
		bottom--
	}
	for left < g.w/4 && col(left) {
		left++
	}
	for right > g.w*3/4 && col(right-1) {
		right--
	}
	if top == 0 && left == 0 && bottom == g.h && right == g.w {
		return g
	}
	out := greyImage{w: right - left, h: bottom - top}
	out.pix = make([]float64, out.w*out.h)
	for y := 0; y < out.h; y++ {
		copy(out.pix[y*out.w:(y+1)*out.w], g.pix[(top+y)*g.w+left:(top+y)*g.w+right])
	}
	return out
}

// shrink averages the picture down to w by h cells.
func (g greyImage) shrink(w, h int) []float64 {
	out := make([]float64, w*h)
	if g.w == 0 || g.h == 0 {
		return out
	}
	for cy := 0; cy < h; cy++ {
		y0, y1 := cy*g.h/h, max((cy+1)*g.h/h, cy*g.h/h+1)
		for cx := 0; cx < w; cx++ {
			x0, x1 := cx*g.w/w, max((cx+1)*g.w/w, cx*g.w/w+1)
			sum := 0.0
			for y := y0; y < min(y1, g.h); y++ {
				for x := x0; x < min(x1, g.w); x++ {
					sum += g.pix[y*g.w+x]
				}
			}
			out[cy*w+cx] = sum / float64((min(y1, g.h)-y0)*(min(x1, g.w)-x0))
		}
	}
	return out
}

// Item is one photo to compare.
type Item struct {
	Hash  Hash
	Taken time.Time // capture time; zero if unknown
	Size  int64     // file size in bytes
}

// Set is a group of photos that look alike.
type Set struct {
	Members []int // indices into the items, in capture order
	Copies  []int // the members that are byte-for-byte copies of another member
}

// Group finds the sets of items that look alike. identical reports whether
// two items' files have exactly the same contents; it is only asked about
// pairs whose pictures and file sizes already match, so it is rarely called.
// Sets come in order of their first photo's capture time.
func Group(items []Item, identical func(i, j int) bool) []Set {
	n := len(items)
	parent := make([]int, n)
	for i := range parent {
		parent[i] = i
	}
	find := func(i int) int {
		for parent[i] != i {
			parent[i] = parent[parent[i]]
			i = parent[i]
		}
		return i
	}
	copies := map[int]bool{} // items with an identical copy
	link := func(i, j int) {
		d := Distance(items[i].Hash, items[j].Hash)
		if d == 0 && items[i].Size == items[j].Size && identical != nil && identical(i, j) {
			copies[i], copies[j] = true, true
			parent[find(i)] = find(j)
			return
		}
		limit := MaxDistance
		if items[i].Taken.IsZero() || items[j].Taken.IsZero() {
			limit = maxDistanceUndated
		}
		if d <= limit {
			parent[find(i)] = find(j)
		}
	}

	order := make([]int, n)
	for i := range order {
		order[i] = i
	}
	sort.SliceStable(order, func(a, b int) bool { return items[order[a]].Taken.Before(items[order[b]].Taken) })
	for a, i := range order {
		for _, j := range order[a+1:] {
			// Undated photos sort first and are only compared with each
			// other (one could otherwise bridge shots hours apart); dated
			// ones with those taken within the window.
			if items[i].Taken.IsZero() != items[j].Taken.IsZero() {
				break
			}
			if !items[i].Taken.IsZero() && items[j].Taken.Sub(items[i].Taken) > Window {
				break
			}
			link(i, j)
		}
	}

	byRoot := map[int][]int{}
	for _, i := range order {
		r := find(i)
		byRoot[r] = append(byRoot[r], i)
	}
	var sets []Set
	for _, i := range order {
		members := byRoot[find(i)]
		if len(members) < 2 || members[0] != i {
			continue
		}
		s := Set{Members: members}
		for _, m := range members {
			if copies[m] {
				s.Copies = append(s.Copies, m)
			}
		}
		sets = append(sets, s)
	}
	return sets
}

// SameFile reports whether two files have exactly the same contents.
func SameFile(a, b string) bool {
	fa, err := os.Open(a)
	if err != nil {
		return false
	}
	defer fa.Close()
	fb, err := os.Open(b)
	if err != nil {
		return false
	}
	defer fb.Close()
	ba, bb := make([]byte, 64<<10), make([]byte, 64<<10)
	for {
		na, erra := io.ReadFull(fa, ba)
		nb, errb := io.ReadFull(fb, bb)
		if na != nb || !bytes.Equal(ba[:na], bb[:nb]) {
			return false
		}
		if erra != nil || errb != nil {
			// Both ended at the same point, or one failed to read.
			return (erra == io.EOF || erra == io.ErrUnexpectedEOF) && erra == errb
		}
	}
}
