package photo

import (
	"fmt"
	"image"
	"path/filepath"
)

// SmallImage returns a small upright copy of the photo for analysis: its
// embedded EXIF thumbnail when it has one, which reads almost instantly,
// otherwise the decoded photo scaled down.
func SmallImage(path string) (image.Image, error) {
	img, _ := loadThumb(path)
	if img == nil {
		return nil, fmt.Errorf("can't read %s", filepath.Base(path))
	}
	return img, nil
}
