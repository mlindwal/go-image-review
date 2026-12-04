// Package photo decodes photos, makes thumbnails and reads their EXIF data.
package photo

import (
	"fmt"
	"image"
	"math"
	"os"
	"runtime"
	"strings"
	"sync"

	"github.com/disintegration/imaging"
	"github.com/rwcarlsen/goexif/exif"
)

// Result is a decoded photo, or the error that prevented decoding it.
type Result struct {
	Img  image.Image
	Info Info
	Err  error
}

// Info is the EXIF data shown in the dock, already formatted.
type Info struct {
	Date     string   // "Sat 25 Oct 2026, 11:02"
	Gear     string   // "X-T5 · XF35mmF1.4 R"
	Exposure []string // "1/250s", "f/5.6", "ISO 200", "35mm"
}

type cacheEntry struct {
	ready chan struct{}
	res   Result
}

// Loader decodes images in the background and keeps the most recent ones in
// a small LRU cache, so stepping through a folder feels instant.
type Loader struct {
	maxDim   int // downscale to fit this box; 0 keeps full resolution
	capacity int

	mu    sync.Mutex
	items map[string]*cacheEntry
	lru   []string // least recently used first
}

// decodeSlots limits concurrent decodes across all loaders; a 24MP JPEG is
// expensive and holding an arrow key would otherwise start dozens at once.
var decodeSlots = make(chan struct{}, max(2, runtime.NumCPU()/2))

func NewLoader(maxDim, capacity int) *Loader {
	return &Loader{maxDim: maxDim, capacity: capacity, items: map[string]*cacheEntry{}}
}

// Get blocks until path is decoded.
func (l *Loader) Get(path string) Result {
	e := l.entry(path)
	<-e.ready
	return e.res
}

// Prefetch starts decoding path without waiting for it.
func (l *Loader) Prefetch(path string) {
	l.entry(path)
}

func (l *Loader) entry(path string) *cacheEntry {
	l.mu.Lock()
	defer l.mu.Unlock()

	if e, ok := l.items[path]; ok {
		for i, p := range l.lru {
			if p == path {
				l.lru = append(append(l.lru[:i:i], l.lru[i+1:]...), path)
				break
			}
		}
		return e
	}

	e := &cacheEntry{ready: make(chan struct{})}
	l.items[path] = e
	l.lru = append(l.lru, path)
	for len(l.lru) > l.capacity {
		delete(l.items, l.lru[0])
		l.lru = l.lru[1:]
	}
	go func() {
		decodeSlots <- struct{}{}
		e.res = decode(path, l.maxDim)
		<-decodeSlots
		close(e.ready)
	}()
	return e
}

func decode(path string, maxDim int) Result {
	img, err := imaging.Open(path, imaging.AutoOrientation(true))
	if err != nil {
		return Result{Err: err}
	}
	if b := img.Bounds(); maxDim > 0 && (b.Dx() > maxDim || b.Dy() > maxDim) {
		img = imaging.Fit(img, maxDim, maxDim, imaging.Linear)
	}
	return Result{Img: img, Info: exifSummary(path)}
}

func exifSummary(path string) Info {
	var info Info
	f, err := os.Open(path)
	if err != nil {
		return info
	}
	defer f.Close()
	x, err := exif.Decode(f)
	if err != nil {
		return info
	}

	if t, err := x.DateTime(); err == nil {
		info.Date = t.Format("Mon 2 Jan 2006, 15:04")
	}
	var gear []string
	for _, field := range []exif.FieldName{exif.Model, exif.LensModel} {
		if s := exifString(x, field); s != "" {
			gear = append(gear, s)
		}
	}
	info.Gear = strings.Join(gear, "  ·  ")

	if v := exifRat(x, exif.ExposureTime); v > 0 {
		if v >= 1 {
			info.Exposure = append(info.Exposure, fmt.Sprintf("%gs", v))
		} else {
			info.Exposure = append(info.Exposure, fmt.Sprintf("1/%gs", math.Round(1/v)))
		}
	}
	if v := exifRat(x, exif.FNumber); v > 0 {
		info.Exposure = append(info.Exposure, fmt.Sprintf("f/%g", math.Round(v*10)/10))
	}
	if t, err := x.Get(exif.ISOSpeedRatings); err == nil {
		if iso, err := t.Int(0); err == nil {
			info.Exposure = append(info.Exposure, fmt.Sprintf("ISO %d", iso))
		}
	}
	if v := exifRat(x, exif.FocalLength); v > 0 {
		info.Exposure = append(info.Exposure, fmt.Sprintf("%gmm", math.Round(v)))
	}
	return info
}

func exifString(x *exif.Exif, field exif.FieldName) string {
	t, err := x.Get(field)
	if err != nil {
		return ""
	}
	s, err := t.StringVal()
	if err != nil {
		return ""
	}
	return strings.TrimSpace(strings.TrimRight(s, "\x00"))
}

func exifRat(x *exif.Exif, field exif.FieldName) float64 {
	t, err := x.Get(field)
	if err != nil {
		return 0
	}
	num, den, err := t.Rat2(0)
	if err != nil || den == 0 {
		return 0
	}
	return float64(num) / float64(den)
}
