package photo

import (
	"bytes"
	"image"
	_ "image/jpeg"
	"os"
	"sync"

	"github.com/disintegration/imaging"
	"github.com/rwcarlsen/goexif/exif"
)

const thumbDim = 320 // 2x the on-screen size so HiDPI stays crisp

type thumbEntry struct {
	img   image.Image
	sharp bool // made from the decoded photo rather than the tiny EXIF thumbnail
}

// ThumbLoader produces filmstrip thumbnails. Most camera JPEGs embed a small
// thumbnail in their EXIF data, which loads instantly; it is replaced with a
// sharper one once the full preview has been decoded anyway.
type ThumbLoader struct {
	mu    sync.Mutex
	items map[string]*thumbEntry // nil value means a load is in flight
	slots chan struct{}
}

func NewThumbLoader() *ThumbLoader {
	return &ThumbLoader{items: map[string]*thumbEntry{}, slots: make(chan struct{}, 2)}
}

// Get returns the thumbnail for path if it is ready. Otherwise it returns nil
// and starts loading it, calling onReady from another goroutine when done.
func (t *ThumbLoader) Get(path string, onReady func()) image.Image {
	t.mu.Lock()
	defer t.mu.Unlock()
	if e, ok := t.items[path]; ok {
		if e == nil {
			return nil
		}
		return e.img
	}
	t.items[path] = nil
	go func() {
		t.slots <- struct{}{}
		img, sharp := loadThumb(path)
		<-t.slots
		t.mu.Lock()
		if e := t.items[path]; e == nil && img != nil {
			t.items[path] = &thumbEntry{img: img, sharp: sharp}
		}
		t.mu.Unlock()
		onReady()
	}()
	return nil
}

// Upgrade replaces a blurry EXIF thumbnail with one made from preview. It
// reports whether anything changed.
func (t *ThumbLoader) Upgrade(path string, preview image.Image) bool {
	t.mu.Lock()
	e := t.items[path]
	t.mu.Unlock()
	if e != nil && e.sharp {
		return false
	}
	img := imaging.Fit(preview, thumbDim, thumbDim, imaging.Linear)
	t.mu.Lock()
	t.items[path] = &thumbEntry{img: img, sharp: true}
	t.mu.Unlock()
	return true
}

func loadThumb(path string) (image.Image, bool) {
	if img := exifThumb(path); img != nil {
		return img, false
	}
	img, err := imaging.Open(path, imaging.AutoOrientation(true))
	if err != nil {
		return nil, false
	}
	return imaging.Fit(img, thumbDim, thumbDim, imaging.Linear), true
}

func exifThumb(path string) image.Image {
	f, err := os.Open(path)
	if err != nil {
		return nil
	}
	defer f.Close()
	x, err := exif.Decode(f)
	if err != nil {
		return nil
	}
	data, err := x.JpegThumbnail()
	if err != nil {
		return nil
	}
	img, _, err := image.Decode(bytes.NewReader(data))
	if err != nil {
		return nil
	}
	orientation := 1
	if tag, err := x.Get(exif.Orientation); err == nil {
		orientation, _ = tag.Int(0)
	}
	return orient(img, orientation)
}

// orient applies an EXIF orientation value (imaging rotates counter-clockwise).
func orient(img image.Image, o int) image.Image {
	switch o {
	case 2:
		return imaging.FlipH(img)
	case 3:
		return imaging.Rotate180(img)
	case 4:
		return imaging.FlipV(img)
	case 5:
		return imaging.Transpose(img)
	case 6:
		return imaging.Rotate270(img)
	case 7:
		return imaging.Transverse(img)
	case 8:
		return imaging.Rotate90(img)
	}
	return img
}
