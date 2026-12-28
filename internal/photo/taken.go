package photo

import (
	"os"
	"time"

	"github.com/rwcarlsen/goexif/exif"
)

// TakenAt returns when the photo was taken: its EXIF capture time, or the
// file's modification time when it has none. ok is false if neither can be
// read.
func TakenAt(path string) (t time.Time, ok bool) {
	if f, err := os.Open(path); err == nil {
		x, err := exif.Decode(f)
		f.Close()
		if err == nil {
			if t, err := x.DateTime(); err == nil {
				return t, true
			}
		}
	}
	if info, err := os.Stat(path); err == nil {
		return info.ModTime(), true
	}
	return time.Time{}, false
}
